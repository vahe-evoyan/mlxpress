package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var errCancelled = errors.New("download cancelled")

type tailBuf struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuf) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 8192 {
		t.b = t.b[len(t.b)-8192:]
	}
	return len(p), nil
}

func (t *tailBuf) Reset() {
	t.mu.Lock()
	t.b = nil
	t.mu.Unlock()
}

// LastLine returns the last meaningful line of output (tqdm uses \r).
func (t *tailBuf) LastLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.ReplaceAll(string(t.b), "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

// Download runs `hf download <repo>` into the shared Hugging Face cache,
// retrying transient failures. Every attempt resumes: files that finished
// are kept by hf.
type Download struct {
	ID          string
	Total       int64
	Start       time.Time
	StartBytes  int64
	MaxAttempts int
	// OnRetry is called (from a background goroutine) before each retry.
	OnRetry func(attempt int, err error)

	mu        sync.Mutex
	cmd       *exec.Cmd
	base      int64 // complete bytes on disk when the current attempt began
	attempt   int
	cancelled bool
	samples   []sample
	out       *tailBuf
	done      chan error
}

func startDownload(id string, total int64) (*Download, error) {
	if hfBin() == "" {
		return nil, fmt.Errorf("hf CLI not found (expected in the mlx-lm uv tool or on PATH)")
	}
	d := &Download{ID: id, Total: total, Start: time.Now(), MaxAttempts: 6, out: &tailBuf{}, done: make(chan error, 1)}
	d.StartBytes, _ = blobStats(id)
	if err := d.launch(); err != nil {
		return nil, err
	}
	go d.loop()
	return d, nil
}

func (d *Download) launch() error {
	cmd := exec.Command(hfBin(), "download", d.ID)
	cmd.Env = append(os.Environ(), "HF_HUB_OFFLINE=0")
	d.out.Reset()
	cmd.Stdout = d.out
	cmd.Stderr = d.out
	// own process group: terminal keys don't reach it, and we can stop it cleanly
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	base, _ := blobStats(d.ID)
	if err := cmd.Start(); err != nil {
		return err
	}
	d.mu.Lock()
	d.cmd, d.base = cmd, base
	d.attempt++
	d.mu.Unlock()
	return nil
}

func (d *Download) loop() {
	for {
		d.mu.Lock()
		cmd := d.cmd
		d.mu.Unlock()
		err := cmd.Wait()
		if err == nil {
			d.done <- nil
			return
		}
		if d.IsCancelled() {
			d.done <- errCancelled
			return
		}
		err = fmt.Errorf("hf download failed: %s", d.out.LastLine())
		if d.Attempt() >= d.MaxAttempts {
			d.done <- err
			return
		}
		if d.OnRetry != nil {
			d.OnRetry(d.Attempt()+1, err)
		}
		// back off, but notice a cancel while waiting
		for i := 0; i < 5*d.Attempt(); i++ {
			if d.IsCancelled() {
				d.done <- errCancelled
				return
			}
			time.Sleep(time.Second)
		}
		if err := d.launch(); err != nil {
			d.done <- err
			return
		}
	}
}

func (d *Download) Attempt() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.attempt
}

func (d *Download) IsCancelled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cancelled
}

// Wait blocks until the download finishes, fails for good, or is cancelled
// (errCancelled). Call it once.
func (d *Download) Wait() error { return <-d.done }

func (d *Download) Cancel() {
	d.mu.Lock()
	d.cancelled = true
	cmd := d.cmd
	d.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		pid := cmd.Process.Pid
		_ = syscall.Kill(-pid, syscall.SIGINT)
		go func() {
			time.Sleep(5 * time.Second)
			if cmd.ProcessState == nil {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}()
	}
}

var xetBytesRe = regexp.MustCompile(`observed bytes sent so far = (\d+)`)

// xetBytes reads how many bytes the hf_xet engine in process pid has
// received so far. Xet keeps data in memory and writes each file at the
// end, so file sizes on disk don't show progress; its log does.
func xetBytes(pid int) int64 {
	logs, _ := filepath.Glob(filepath.Join(hfHome(), "xet", "logs", fmt.Sprintf("xet_*_%d.log", pid)))
	var best int64
	for _, p := range logs {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		if st, err := f.Stat(); err == nil && st.Size() > 1<<16 {
			_, _ = f.Seek(st.Size()-1<<16, io.SeekStart)
		}
		b, _ := io.ReadAll(f)
		f.Close()
		if m := xetBytesRe.FindAllSubmatch(b, -1); len(m) > 0 {
			if n, err := strconv.ParseInt(string(m[len(m)-1][1]), 10, 64); err == nil && n > best {
				best = n
			}
		}
	}
	return best
}

type sample struct {
	t time.Time
	b int64
}

// Progress returns bytes done (estimated) and speed over the last ~30s.
func (d *Download) Progress() (int64, float64) {
	done, _ := blobStats(d.ID)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cmd != nil && d.cmd.Process != nil {
		done = max(done, d.base+xetBytes(d.cmd.Process.Pid))
	}
	if d.Total > 0 {
		done = min(done, d.Total)
	}
	now := time.Now()
	d.samples = append(d.samples, sample{now, done})
	for len(d.samples) > 2 && now.Sub(d.samples[0].t) > 30*time.Second {
		d.samples = d.samples[1:]
	}
	first := d.samples[0]
	if now.Sub(d.Start) < 30*time.Second {
		first = sample{d.Start, d.StartBytes}
	}
	var speed float64
	if dt := now.Sub(first.t).Seconds(); dt > 0 {
		speed = max(0, float64(done-first.b)/dt)
	}
	return done, speed
}

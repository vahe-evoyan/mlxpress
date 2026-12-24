package engine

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

var ErrCancelled = errors.New("download cancelled")

const MaxAttempts = 6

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
	ID         string
	Total      int64
	Start      time.Time
	StartBytes int64
	mu         sync.Mutex
	cmd        *exec.Cmd
	base       int64 // complete bytes on disk when the current attempt began
	attempt    int
	cancelled  chan struct{}
	samples    []sample
	out        *tailBuf
	done       chan error
}

func StartDownload(id string, total int64, onRetry func(int, error)) (*Download, error) {
	if hfBin() == "" {
		return nil, fmt.Errorf("hf CLI not found (expected in the mlx-lm uv tool or on PATH)")
	}
	d := &Download{
		ID: id, Total: total, Start: time.Now(),
		cancelled: make(chan struct{}),
		out:       &tailBuf{},
		done:      make(chan error, 1),
	}
	d.StartBytes, _ = BlobStats(id)
	if err := d.launch(); err != nil {
		return nil, err
	}
	go d.loop(onRetry)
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
	base, _ := BlobStats(d.ID)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.IsCancelled() {
		return ErrCancelled
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	d.cmd, d.base = cmd, base
	d.attempt++
	return nil
}

func (d *Download) loop(onRetry func(int, error)) {
	for {
		d.mu.Lock()
		cmd := d.cmd
		d.mu.Unlock()
		err := cmd.Wait()
		d.mu.Lock()
		d.cmd = nil
		d.mu.Unlock()
		if d.IsCancelled() {
			d.done <- ErrCancelled
			return
		}
		if err == nil {
			d.done <- nil
			return
		}
		err = fmt.Errorf("hf download failed: %s", d.out.LastLine())
		if d.Attempt() >= MaxAttempts {
			d.done <- err
			return
		}
		if onRetry != nil {
			onRetry(d.Attempt()+1, err)
		}
		select {
		case <-d.cancelled:
			d.done <- ErrCancelled
			return
		case <-time.After(5 * time.Second * time.Duration(d.Attempt())):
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
	select {
	case <-d.cancelled:
		return true
	default:
		return false
	}
}

// Done delivers the final result to callers that also handle progress or signals.
func (d *Download) Done() <-chan error { return d.done }

// Wait blocks until the download finishes, fails for good, or is cancelled
// (ErrCancelled). Call it once.
func (d *Download) Wait() error { return <-d.done }

func (d *Download) Cancel() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.IsCancelled() {
		return
	}
	close(d.cancelled)
	cmd := d.cmd
	if cmd == nil {
		return
	}
	pid := cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGINT)
	time.AfterFunc(5*time.Second, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.cmd == cmd {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	})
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
	done, _ := BlobStats(d.ID)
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

package engine

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mlxpress/internal/testenv"
)

func TestCancelOnRetry(t *testing.T) {
	testenv.FakeHF(t, "echo 'connection lost' >&2\nexit 1")
	retry := make(chan error, 1)
	onRetry := func(attempt int, err error) {
		if attempt != 2 {
			t.Errorf("first retry attempt = %d", attempt)
		}
		retry <- err
	}
	d, err := StartDownload("org/model", 100, onRetry)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Cancel()
	select {
	case err := <-retry:
		if !strings.Contains(err.Error(), "connection lost") {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing retry")
	}
	d.Cancel()
	if err := d.Wait(); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelled download returned %v", err)
	}
}

func TestXetBytesForCurrentProcess(t *testing.T) {
	h := testenv.NewHub(t)
	t.Setenv("HF_HOME", h.Dir)
	logs := filepath.Join(h.Dir, "xet", "logs")
	h.Write(filepath.Join(logs, "xet_a_31.log"), "observed bytes sent so far = 100\nobserved bytes sent so far = 200")
	h.Write(filepath.Join(logs, "xet_b_31.log"), "observed bytes sent so far = 150")
	h.Write(filepath.Join(logs, "xet_a_131.log"), "observed bytes sent so far = 999")
	if got := xetBytes(31); got != 200 {
		t.Fatalf("received %d bytes, want 200", got)
	}
}

func TestDownloadProgressAndCompletion(t *testing.T) {
	h := testenv.FakeHF(t, `test "$1" = download && test "$2" = org/model && test "$HF_HUB_OFFLINE" = 0`)
	h.Repo("org/model", map[string]string{"model.safetensors": "123456"})
	d, err := StartDownload("org/model", 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Wait(); err != nil {
		t.Fatal(err)
	}
	done, speed := d.Progress()
	if d.StartBytes != 6 || done != 5 || speed != 0 || d.Attempt() != 1 {
		t.Fatalf("resume = %d, progress = %d, speed = %f, attempts = %d", d.StartBytes, done, speed, d.Attempt())
	}
}

func TestCancelActiveDownload(t *testing.T) {
	testenv.FakeHF(t, "exec sleep 30")
	d, err := StartDownload("org/model", 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Cancel()
	d.Cancel()
	if err := d.Wait(); !errors.Is(err, ErrCancelled) {
		t.Fatalf("after cancellation got %v", err)
	}
}

func TestDownloadOutputTail(t *testing.T) {
	var out tailBuf
	_, _ = out.Write([]byte(strings.Repeat("x", 9000) + "\rprogress\r  network error  \n\n"))
	if len(out.b) > 8192 || out.LastLine() != "network error" {
		t.Fatalf("buffer has %d bytes, last line %q", len(out.b), out.LastLine())
	}
	out.Reset()
	if out.LastLine() != "" {
		t.Fatal("stale output left after retry")
	}
}

func TestTailBuf(t *testing.T) {
	var b tailBuf
	if got := b.LastLine(); got != "" {
		t.Errorf("empty LastLine = %q", got)
	}
	_, _ = b.Write([]byte("first\n 10%|█ \r 55%|█████ \r\n\n"))
	if got := b.LastLine(); got != "55%|█████" {
		t.Errorf("LastLine = %q", got)
	}
	big := make([]byte, 10_000)
	for i := range big {
		big[i] = 'x'
	}
	_, _ = b.Write(big)
	if len(b.b) != 8192 {
		t.Errorf("buffer kept %d bytes, want 8192", len(b.b))
	}
	b.Reset()
	if got := b.LastLine(); got != "" {
		t.Errorf("LastLine after Reset = %q", got)
	}
}

func TestXetBytesLive(t *testing.T) {
	pid, _ := strconv.Atoi(os.Getenv("XET_PID"))
	if pid == 0 {
		t.Skip("set XET_PID")
	}
	t.Logf("xet bytes for %d: %d", pid, xetBytes(pid))
}

func TestXetBytesIgnoresStaleAndInvalidCounts(t *testing.T) {
	h := testenv.NewHub(t)
	t.Setenv("HF_HOME", h.Dir)
	logs := filepath.Join(h.Dir, "xet", "logs")
	const prefix = "observed bytes sent so far = "
	h.Write(filepath.Join(logs, "xet_old_31.log"), prefix+"200\n"+strings.Repeat(".", 65537))
	h.Write(filepath.Join(logs, "xet_overflow_31.log"), prefix+"99999999999999999999999999999")
	h.Write(filepath.Join(logs, "xet_empty_31.log"), "resuming")
	if got := xetBytes(31); got != 0 {
		t.Fatalf("counted %d bytes from stale or malformed logs", got)
	}
	h.Write(filepath.Join(logs, "xet_active_31.log"), strings.Repeat(".", 65537)+prefix+"250")
	if got := xetBytes(31); got != 250 {
		t.Fatalf("missed recent progress in a long log: %d", got)
	}
}

func TestProgressIncludesInMemoryBytesOnResume(t *testing.T) {
	h := testenv.NewHub(t)
	t.Setenv("HF_HOME", h.Dir)
	h.Write(filepath.Join(h.Dir, "xet", "logs", "xet_run_31.log"), "observed bytes sent so far = 120")
	h.Repo("org/test", map[string]string{"config.json": "{}"})
	now := time.Now()
	d := Download{
		ID: "org/test", Start: now.Add(-10 * time.Second), StartBytes: 20, base: 20,
		cmd:     &exec.Cmd{Process: &os.Process{Pid: 31}},
		samples: []sample{{now.Add(-2 * time.Second), 130}},
	}
	done, speed := d.Progress()
	// A new transfer uses the full time since resume, even with a recent sample.
	if done != 140 || speed < 10 || speed > 12 {
		t.Fatalf("got %d bytes at %f B/s, want 140 at about 12 B/s", done, speed)
	}
}

func TestProgressUsesRecentSamples(t *testing.T) {
	h := testenv.NewHub(t)
	h.Repo("org/test", map[string]string{"file": strings.Repeat("x", 300)})
	now := time.Now()
	for _, tc := range []struct {
		name               string
		history            []sample
		minSpeed, maxSpeed float64
	}{
		{"discard old readings", []sample{{now.Add(-60 * time.Second), 0}, {now.Add(-20 * time.Second), 100}, {now.Add(-5 * time.Second), 280}}, 9, 10},
		{"keep only previous reading", []sample{{now.Add(-40 * time.Second), 100}}, 4, 5},
		{"clock moved backwards", []sample{{now.Add(time.Minute), 100}}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Download{ID: "org/test", Start: now.Add(-2 * time.Minute), samples: tc.history}
			done, speed := d.Progress()
			if done != 300 || speed < tc.minSpeed || speed > tc.maxSpeed {
				t.Fatalf("got %d bytes at %f B/s, want 300 at %v to %v B/s", done, speed, tc.minSpeed, tc.maxSpeed)
			}
		})
	}
}

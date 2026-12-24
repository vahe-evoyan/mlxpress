package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeHF(t *testing.T, script string) {
	t.Helper()
	h := newHub(t)
	t.Setenv("HOME", h.dir)
	t.Setenv("HF_HOME", h.dir)
	t.Setenv("PATH", "/bin:/usr/bin")
	path := uvToolBin("hf")
	h.write(path, "#!/bin/sh\n"+script)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCancelOnRetry(t *testing.T) {
	fakeHF(t, "echo 'connection lost' >&2\nexit 1")
	retry := make(chan error, 1)
	onRetry := func(attempt int, err error) {
		if attempt != 2 {
			t.Errorf("first retry attempt = %d", attempt)
		}
		retry <- err
	}
	d, err := startDownload("org/model", 100, onRetry)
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
	if err := d.Wait(); !errors.Is(err, errCancelled) {
		t.Fatalf("cancelled download returned %v", err)
	}
}

func TestXetBytesForCurrentProcess(t *testing.T) {
	h := newHub(t)
	t.Setenv("HF_HOME", h.dir)
	logs := filepath.Join(h.dir, "xet", "logs")
	h.write(filepath.Join(logs, "xet_a_31.log"), "observed bytes sent so far = 100\nobserved bytes sent so far = 200")
	h.write(filepath.Join(logs, "xet_b_31.log"), "observed bytes sent so far = 150")
	h.write(filepath.Join(logs, "xet_a_131.log"), "observed bytes sent so far = 999")
	if got := xetBytes(31); got != 200 {
		t.Fatalf("received %d bytes, want 200", got)
	}
}

func TestDownloadProgressAndCompletion(t *testing.T) {
	fakeHF(t, `test "$1" = download && test "$2" = org/model && test "$HF_HUB_OFFLINE" = 0`)
	h := fakeHub{t, hubDir()}
	h.repo("org/model", map[string]string{"model.safetensors": "123456"})
	d, err := startDownload("org/model", 5, nil)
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
	fakeHF(t, "exec sleep 30")
	d, err := startDownload("org/model", 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Cancel()
	d.Cancel()
	if err := d.Wait(); !errors.Is(err, errCancelled) {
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

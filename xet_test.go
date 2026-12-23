package main

import (
	"os"
	"strconv"
	"testing"
)

func TestXetBytesLive(t *testing.T) {
	pid, _ := strconv.Atoi(os.Getenv("XET_PID"))
	if pid == 0 {
		t.Skip("set XET_PID")
	}
	t.Logf("xet bytes for %d: %s", pid, fmtBytes(xetBytes(pid)))
}

func TestEsc(t *testing.T) {
	if got := esc("mlx-community/Qwen3.6-35B"); got != `mlx-community/Qwen3\.6-35B` {
		t.Fatal(got)
	}
}

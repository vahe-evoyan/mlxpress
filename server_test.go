package main

import (
	"os"
	"path/filepath"
	"testing"
)

const testPlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
  <key>Label</key><string>com.local.mlx-lm-server</string>
  <key>ProgramArguments</key>
  <array>
    <string>/x/mlx_lm.server</string>
    <string>--model</string>
    <string> mlx-community/Qwen3.6-35B-A3B-4bit </string>
    <string>--host</string>
    <string>0.0.0.0</string>
    <string>--port</string>
    <string>9000</string>
  </array>
  <key>StandardErrorPath</key>
  <string>/tmp/mlx.log</string>
</dict>
</plist>`

func withPlist(t *testing.T, content string) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	if content == "" {
		return
	}
	p := filepath.Join(h, "Library", "LaunchAgents", "com.local.mlx-lm-server.plist")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlistReaders(t *testing.T) {
	withPlist(t, testPlist)
	if got := serverDefaultModel(); got != "mlx-community/Qwen3.6-35B-A3B-4bit" {
		t.Errorf("serverDefaultModel = %q", got)
	}
	if got := plistArg("--port"); got != "9000" {
		t.Errorf("--port = %q", got)
	}
	if got := plistArg("--missing"); got != "" {
		t.Errorf("--missing = %q", got)
	}
	if got := plistKey("StandardErrorPath"); got != "/tmp/mlx.log" {
		t.Errorf("StandardErrorPath = %q", got)
	}
	if got := plistKey("Nope"); got != "" {
		t.Errorf("Nope = %q", got)
	}
	// 0.0.0.0 is a bind address, not one to connect to
	if got := serverURL(); got != "http://127.0.0.1:9000" {
		t.Errorf("serverURL = %q", got)
	}
}

func TestServerURLDefaults(t *testing.T) {
	withPlist(t, "")
	if got := serverURL(); got != "http://127.0.0.1:8090" {
		t.Errorf("serverURL without plist = %q", got)
	}
	if got := serverDefaultModel(); got != "" {
		t.Errorf("serverDefaultModel without plist = %q", got)
	}
	withPlist(t, `<string>--host</string><string>10.0.0.2</string>`)
	if got := serverURL(); got != "http://10.0.0.2:8090" {
		t.Errorf("serverURL custom host = %q", got)
	}
}

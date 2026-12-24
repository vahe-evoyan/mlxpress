package main

import (
	"os"
	"path/filepath"
	"strings"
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

// The only executable on PATH is a local launchctl recorder. Never send a
// bootstrap or bootout to the developer's login session.
func fakeLaunchctl(t *testing.T, loaded bool) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("LOADED", "no")
	if loaded {
		t.Setenv("LOADED", "yes")
	}
	logPath := filepath.Join(dir, "calls")
	t.Setenv("CALLS", logPath)
	const script = `#!/bin/sh
if [ "$1" = print ]; then
    [ "$LOADED" = yes ]
    exit $?
fi
echo "$*" >> "$CALLS"
`
	if err := os.WriteFile(filepath.Join(dir, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return logPath
}

func TestServerActions(t *testing.T) {
	target := launchdTarget()
	service := target + "/" + launchdLabel
	for _, tc := range []struct {
		name, action string
		loaded       bool
		want         string
	}{
		{"start unloaded", "start", false, "bootstrap " + target + " "},
		{"start loaded", "start", true, "kickstart " + service},
		{"stop unloaded", "stop", false, ""},
		{"stop loaded", "stop", true, "bootout " + service},
		{"restart unloaded", "restart", false, "bootstrap " + target + " "},
		{"restart loaded", "restart", true, "bootout " + service + "\nbootstrap " + target + " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withPlist(t, testPlist)
			logPath := fakeLaunchctl(t, tc.loaded)
			runJSON(t, "server", tc.action)
			if tc.want == "" {
				if fileExists(logPath) {
					t.Fatal("stop must be idempotent")
				}
				return
			}
			want := tc.want
			if strings.Contains(want, "bootstrap") {
				want += plistPath()
			}
			if got := readFile(t, logPath); got != want+"\n" {
				t.Fatalf("actions = %q, want %q", got, want)
			}
		})
	}
}

func TestSetDefaultRestartsOnlyForCompleteModel(t *testing.T) {
	withPlist(t, testPlist)
	logPath := fakeLaunchctl(t, true)
	h := newHub(t)
	h.repo("org/partial", map[string]string{"config.json": "{}"})
	if err := setDefaultModel("org/partial"); err == nil || fileExists(logPath) || readFile(t, plistPath()) != testPlist {
		t.Fatal("partial model must be rejected before any change")
	}
	const id = "org/model.v2"
	h.repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weights"})
	runJSON(t, "set-default", id)
	if serverDefaultModel() != id || readFile(t, plistPath()+".bak") != testPlist || plistArg("--port") != "9000" {
		t.Fatal("default, backup, or existing port was lost")
	}
	want := "bootout " + launchdTarget() + "/" + launchdLabel + "\nbootstrap " + launchdTarget() + " " + plistPath() + "\n"
	if got := readFile(t, logPath); got != want {
		t.Fatalf("restart = %q, want %q", got, want)
	}
}

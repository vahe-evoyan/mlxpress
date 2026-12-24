package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mlxpress/internal/engine"
	"mlxpress/internal/testenv"
)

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
	target := "gui/" + strconv.Itoa(os.Getuid())
	service := target + "/com.local.mlx-lm-server"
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
			plist := testenv.WithPlist(t, testenv.Plist)
			logPath := fakeLaunchctl(t, tc.loaded)
			runJSON(t, "server", tc.action)
			if tc.want == "" {
				if exists(logPath) {
					t.Fatal("stop must be idempotent")
				}
				return
			}
			want := tc.want
			if strings.Contains(want, "bootstrap") {
				want += plist
			}
			if got := testenv.ReadFile(t, logPath); got != want+"\n" {
				t.Fatalf("actions = %q, want %q", got, want)
			}
		})
	}
}

func TestSetDefaultRestartsOnlyForCompleteModel(t *testing.T) {
	plist := testenv.WithPlist(t, testenv.Plist)
	logPath := fakeLaunchctl(t, true)
	h := testenv.NewHub(t)
	h.Repo("org/partial", map[string]string{"config.json": "{}"})
	if err := engine.SetDefaultModel("org/partial"); err == nil {
		t.Fatal("accepted a partial model")
	}
	if exists(logPath) || testenv.ReadFile(t, plist) != testenv.Plist {
		t.Fatal("partial model must be rejected before any change")
	}
	const id = "org/model.v2"
	h.Repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weights"})
	runJSON(t, "set-default", id)
	if engine.ServerDefaultModel() != id || engine.ServerURL() != "http://127.0.0.1:9000" {
		t.Fatal("default or existing port was lost")
	}
	if testenv.ReadFile(t, plist+".bak") != testenv.Plist {
		t.Fatal("backup does not match the original plist")
	}
	target := "gui/" + strconv.Itoa(os.Getuid())
	want := "bootout " + target + "/com.local.mlx-lm-server" + "\nbootstrap " + target + " " + plist + "\n"
	if got := testenv.ReadFile(t, logPath); got != want {
		t.Fatalf("restart = %q, want %q", got, want)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

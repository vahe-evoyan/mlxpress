// Package testenv builds isolated MLXpress homes, caches and tool fixtures.
package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hub is a throwaway Hugging Face cache in the layout `hf download` writes:
// hub/models--org--name/{blobs,refs/main,snapshots/<sha>/...}.
type Hub struct {
	t   *testing.T
	Dir string
}

func NewHub(t *testing.T) *Hub {
	t.Helper()
	d := t.TempDir()
	t.Setenv("HF_HUB_CACHE", d)
	t.Setenv("MLXPRESS_PYTHON", filepath.Join(d, "no-python")) // no installed runtime
	return &Hub{t, d}
}

func (h *Hub) Write(p, s string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// Repo creates a snapshot whose files are symlinks to blobs.
func (h *Hub) Repo(id string, files map[string]string) string {
	h.t.Helper()
	base := filepath.Join(h.Dir, "models--"+strings.ReplaceAll(id, "/", "--"))
	h.Write(filepath.Join(base, "refs", "main"), "abc123\n")
	snap := filepath.Join(base, "snapshots", "abc123")
	for name, content := range files {
		blob := filepath.Join(base, "blobs", "sha-"+strings.ReplaceAll(name, "/", "_"))
		h.Write(blob, content)
		link := filepath.Join(snap, name)
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.Symlink(blob, link); err != nil {
			h.t.Fatal(err)
		}
	}
	return base
}

const Plist = `<?xml version="1.0" encoding="UTF-8"?>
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

// WithPlist sets up an isolated home and returns its launch agent path.
func WithPlist(t *testing.T, content string) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	p := filepath.Join(h, "Library", "LaunchAgents", "com.local.mlx-lm-server.plist")
	if content == "" {
		return p
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// WithOpenCode points the engine at a temporary opencode.json.
func WithOpenCode(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "opencode", "opencode.json")
	t.Setenv("MLXPRESS_OPENCODE_CONFIG", p)
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func ReadFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const Dotted = "mlx-community/Qwen3.6-35B-A3B-4bit"

func FakeHF(t *testing.T, script string) *Hub {
	t.Helper()
	h := NewHub(t)
	t.Setenv("HOME", h.Dir)
	t.Setenv("HF_HOME", h.Dir)
	t.Setenv("PATH", "/bin:/usr/bin")
	path := filepath.Join(h.Dir, ".local", "share", "uv", "tools", "mlx-lm", "bin", "hf")
	h.Write(path, "#!/bin/sh\n"+script)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

package engine

import (
	"testing"

	"mlxpress/internal/testenv"
)

func TestPlistReaders(t *testing.T) {
	testenv.WithPlist(t, testenv.Plist)
	if got := ServerDefaultModel(); got != "mlx-community/Qwen3.6-35B-A3B-4bit" {
		t.Errorf("ServerDefaultModel = %q", got)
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
	if got := ServerURL(); got != "http://127.0.0.1:9000" {
		t.Errorf("ServerURL = %q", got)
	}
}

func TestServerURLDefaults(t *testing.T) {
	testenv.WithPlist(t, "")
	if got := ServerURL(); got != "http://127.0.0.1:8090" {
		t.Errorf("ServerURL without plist = %q", got)
	}
	if got := ServerDefaultModel(); got != "" {
		t.Errorf("ServerDefaultModel without plist = %q", got)
	}
	testenv.WithPlist(t, `<string>--host</string><string>10.0.0.2</string>`)
	if got := ServerURL(); got != "http://10.0.0.2:8090" {
		t.Errorf("ServerURL custom host = %q", got)
	}
}

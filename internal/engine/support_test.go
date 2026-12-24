package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFitFor(t *testing.T) {
	const ram = 100
	cases := []struct {
		size, ram int64
		want      string
	}{
		{0, ram, "unknown"},
		{10, 0, "unknown"},
		{60, ram, "ok"}, // exactly 0.6 is still ok
		{61, ram, "tight"},
		{85, ram, "tight"}, // exactly 0.85 is still tight
		{86, ram, "no"},
	}
	for _, c := range cases {
		if got := FitFor(c.size, c.ram); got != c.want {
			t.Errorf("FitFor(%d, %d) = %q, want %q", c.size, c.ram, got, c.want)
		}
	}
}

func TestSupportProbe(t *testing.T) {
	dir := setupEnv(t)
	python := filepath.Join(dir, "python")
	t.Setenv("MLXPRESS_PYTHON", python)
	if got := CheckSupport(""); got.Known || !strings.Contains(got.Msg, "architecture unknown") {
		t.Fatalf("missing architecture = %+v", got)
	}
	if got := CheckSupport("chat"); got.Known || !strings.Contains(got.Msg, "could not run") {
		t.Fatalf("missing runtime = %+v", got)
	}
	const probe = `#!/bin/sh
case "$3" in
chat) echo "ok 1.2.3" ;;
audio) echo "missing 1.2.3" ;;
*) echo "unknown" ;;
esac
`
	if err := os.WriteFile(python, []byte(probe), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		arch      string
		known, ok bool
		message   string
	}{
		{"chat", true, true, "supported by installed mlx-lm 1.2.3"},
		{"audio", true, false, "NOT supported by installed mlx-lm 1.2.3 (audio)"},
		{"other", false, false, "unexpected output"},
	} {
		got := CheckSupport(tc.arch)
		if got.Known != tc.known || got.OK != tc.ok || !strings.Contains(got.Msg, tc.message) {
			t.Errorf("%s: %+v", tc.arch, got)
		}
	}
}

func TestHFBinFallsBackToPath(t *testing.T) {
	dir := setupEnv(t)
	t.Setenv("PATH", dir)
	p := filepath.Join(dir, "hf")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := hfBin(); got != p {
		t.Fatalf("hf = %q, want %q", got, p)
	}
}

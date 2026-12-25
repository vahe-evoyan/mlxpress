package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mlxpress/internal/testenv"
)

// fakeUV writes a uv stand-in that "installs" mlx-lm the way `uv tool install`
// lays it out, and records its arguments and UV_TOOL_DIR.
func fakeUV(t *testing.T, metal string) (uv, argsLog string) {
	t.Helper()
	d := t.TempDir()
	uv = filepath.Join(d, "uv")
	argsLog = filepath.Join(d, "args")
	script := `#!/bin/sh
echo "$@ UV_TOOL_DIR=$UV_TOOL_DIR" >> "` + argsLog + `"
bin="$UV_TOOL_DIR/mlx-lm/bin"
mkdir -p "$bin" "$UV_TOOL_DIR/mlx-lm/lib/python3.12/site-packages/mlx_lm-0.99.1.dist-info"
printf '#!/bin/sh\necho ` + metal + `\n' > "$bin/python"
printf '#!/bin/sh\n' > "$bin/hf"
printf '#!/bin/sh\n' > "$bin/mlx_lm.server"
chmod +x "$bin/python" "$bin/hf" "$bin/mlx_lm.server"
echo "Installed 18 executables"
`
	if err := os.WriteFile(uv, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return uv, argsLog
}

func setupEnv(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("MLXPRESS_PYTHON", "")
	t.Setenv("MLXPRESS_OPENCODE_CONFIG", filepath.Join(h, "no-opencode.json"))
	return h
}

func collect(t *testing.T) (*[]SetupEvent, func(SetupEvent)) {
	var ev []SetupEvent
	return &ev, func(e SetupEvent) { ev = append(ev, e) }
}

func stepState(ev []SetupEvent, step string) string {
	s := ""
	for _, e := range ev {
		if e.Event == "step" && e.Step == step {
			s = e.State
		}
	}
	return s
}

func TestSetupStateFreshMac(t *testing.T) {
	setupEnv(t)
	t.Setenv("MLXPRESS_UV", "/nonexistent/uv")
	s := CheckSetup()
	if s.Ready || s.UV != "" || s.MLXLm != "" || s.HF || s.Server || s.OpenCode {
		t.Fatalf("fresh Mac should have nothing: %+v", s)
	}
	if got := strings.Join(s.Missing, ","); got != "mlx-lm,hf,mlx_lm.server" {
		t.Fatalf("missing = %q", got)
	}
}

func TestFindUVHomebrewLocation(t *testing.T) {
	h := setupEnv(t)
	t.Setenv("MLXPRESS_UV", "")
	p := filepath.Join(h, ".local", "bin", "uv")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/opt/homebrew/bin/uv"); err == nil {
		t.Skip("a real Homebrew uv shadows the candidate under test")
	}
	if got := findUV(); got != "" {
		t.Fatalf("non-executable file found as uv: %q", got)
	}
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findUV(); got != p {
		t.Fatalf("findUV = %q, want %q", got, p)
	}
}

func TestSetupWithoutUVFails(t *testing.T) {
	setupEnv(t)
	t.Setenv("MLXPRESS_UV", "/nonexistent/uv")
	ev, emit := collect(t)
	err := RunSetup(emit)
	if err == nil || !strings.Contains(err.Error(), "brew install uv") {
		t.Fatalf("err = %v", err)
	}
	if stepState(*ev, "uv") != "failed" {
		t.Fatalf("events = %+v", *ev)
	}
}

func TestSetupInstallsMLXLm(t *testing.T) {
	h := setupEnv(t)
	uv, argsLog := fakeUV(t, "True")
	t.Setenv("MLXPRESS_UV", uv)
	ev, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatal(err)
	}
	args := testenv.ReadFile(t, argsLog)
	want := "tool install --python 3.12 mlx-lm UV_TOOL_DIR=" + filepath.Join(h, ".local", "share", "uv", "tools")
	if strings.TrimSpace(args) != want {
		t.Fatalf("uv called with %q, want %q", args, want)
	}
	for step, state := range map[string]string{"uv": "ok", "mlx-lm": "ok", "metal": "ok", "opencode": "skipped"} {
		if got := stepState(*ev, step); got != state {
			t.Errorf("step %s = %q, want %q", step, got, state)
		}
	}
	last := (*ev)[len(*ev)-1]
	if last.Event != "done" || last.Setup == nil || !last.Setup.Ready || last.Setup.MLXLm != "0.99.1" {
		t.Fatalf("last event = %+v", last)
	}
	logged := false
	for _, e := range *ev {
		logged = logged || (e.Event == "log" && e.Message == "Installed 18 executables")
	}
	if !logged {
		t.Fatal("uv output was not streamed as log events")
	}
}

func TestSetupSkipsWorkingInstall(t *testing.T) {
	setupEnv(t)
	uv, argsLog := fakeUV(t, "True")
	t.Setenv("MLXPRESS_UV", uv)
	_, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(argsLog); err != nil {
		t.Fatal(err)
	}
	ev, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(argsLog); err == nil {
		t.Fatal("setup ran uv again on a working install")
	}
	if stepState(*ev, "mlx-lm") != "skipped" {
		t.Fatalf("events = %+v", *ev)
	}
}

func TestSetupRepairsBrokenInstall(t *testing.T) {
	h := setupEnv(t)
	uv, argsLog := fakeUV(t, "True")
	t.Setenv("MLXPRESS_UV", uv)
	// an interrupted install: the tool dir exists, its python does not
	if err := os.MkdirAll(filepath.Join(h, ".local", "share", "uv", "tools", "mlx-lm"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(testenv.ReadFile(t, argsLog), "--reinstall mlx-lm") {
		t.Fatalf("broken install not rebuilt: %s", testenv.ReadFile(t, argsLog))
	}
}

func TestSetupReportsMissingMetal(t *testing.T) {
	setupEnv(t)
	uv, _ := fakeUV(t, "False")
	t.Setenv("MLXPRESS_UV", uv)
	ev, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatalf("no GPU must not fail setup: %v", err)
	}
	if stepState(*ev, "metal") != "failed" {
		t.Fatalf("events = %+v", *ev)
	}
}

func TestEnsurePlistCreatesServerAgent(t *testing.T) {
	h := setupEnv(t)
	if _, err := ensurePlist("mlx-community/Qwen3-0.6B-4bit"); err == nil {
		t.Fatal("plist created without mlx_lm.server installed")
	}
	uv, _ := fakeUV(t, "True")
	t.Setenv("MLXPRESS_UV", uv)
	_, emit := collect(t)
	if err := RunSetup(emit); err != nil {
		t.Fatal(err)
	}
	created, err := ensurePlist("mlx-community/Qwen3-0.6B-4bit")
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if got := ServerDefaultModel(); got != "mlx-community/Qwen3-0.6B-4bit" {
		t.Fatalf("default model = %q", got)
	}
	if got := ServerURL(); got != "http://127.0.0.1:8090" {
		t.Fatalf("server URL = %q", got)
	}
	if got, want := plistArg("--model"), "mlx-community/Qwen3-0.6B-4bit"; got != want {
		t.Fatalf("--model = %q", got)
	}
	if got, want := plistKey("StandardOutPath"), filepath.Join(h, "Library", "Logs", "mlx-lm-server.log"); got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
	if !strings.Contains(testenv.ReadFile(t, plistPath()), filepath.Join(h, ".local", "share", "uv", "tools", "mlx-lm", "bin", "mlx_lm.server")) {
		t.Fatal("plist does not run the uv tool's mlx_lm.server")
	}
	if out, err := exec.Command("plutil", "-lint", plistPath()).CombinedOutput(); err != nil {
		t.Fatalf("generated plist is invalid: %s", out)
	}
	// a second call leaves the existing plist alone
	if created, err := ensurePlist("other/model"); err != nil || created || ServerDefaultModel() != "mlx-community/Qwen3-0.6B-4bit" {
		t.Fatalf("existing plist changed: created=%v err=%v", created, err)
	}
}

func TestSetupDetectsOpenCodeWithoutExecutable(t *testing.T) {
	setupEnv(t)
	testenv.WithOpenCode(t, "{}")
	if !CheckSetup().OpenCode {
		t.Fatal("existing config should count even without an opencode binary on PATH")
	}
}

func TestRunLoggedReportsFinalDiagnostic(t *testing.T) {
	ev, emit := collect(t)
	err := runLogged(emit, "/bin/sh", []string{"-c", "printf 'one\\ntwo\\nthree\\nfour\\nfive\\nsix\\n'; echo '  failed to install  ' >&2; exit 1"})
	if err == nil || !strings.HasSuffix(err.Error(), ": failed to install") {
		t.Fatalf("missing failure diagnostic: %v", err)
	}
	if len(*ev) != 7 || (*ev)[0].Message != "one" || (*ev)[6].Message != "failed to install" {
		t.Fatalf("log events = %+v", *ev)
	}
	if err := runLogged(emit, "/bin/sh", []string{"-c", "exit 2"}); err == nil || err.Error() != "exit status 2" {
		t.Fatalf("silent failure = %v", err)
	}
}

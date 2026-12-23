package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// First-run setup: everything a fresh Mac needs before MLXpress can pull and
// serve models. uv comes from Homebrew (the cask depends on it); setup uses it
// to install the latest released mlx-lm as a uv tool, where the engine already
// looks for python, hf and mlx_lm.server.

// mlxPythonVersion is the Python uv installs mlx-lm with. uv downloads it if the
// Mac has none, so neither Xcode nor a system Python is needed.
const mlxPythonVersion = "3.12"

func uvToolDir() string { return filepath.Join(home(), ".local", "share", "uv", "tools") }

// findUV locates uv. Apps started from Finder don't inherit the shell's PATH,
// so the usual install locations are checked explicitly.
func findUV() string {
	if p := os.Getenv("MLXPRESS_UV"); p != "" {
		if isExecutable(p) {
			return p
		}
		return ""
	}
	if p, err := exec.LookPath("uv"); err == nil {
		return p
	}
	for _, p := range []string{
		"/opt/homebrew/bin/uv",
		"/usr/local/bin/uv",
		filepath.Join(home(), ".local", "bin", "uv"),
		filepath.Join(home(), ".cargo", "bin", "uv"),
	} {
		if isExecutable(p) {
			return p
		}
	}
	return ""
}

func isExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// SetupState is what first-run setup checks. It only looks at files, so it is
// cheap enough for every status poll.
type SetupState struct {
	Ready    bool     `json:"ready"`
	UV       string   `json:"uv"`
	MLXLm    string   `json:"mlx_lm"`
	HF       bool     `json:"hf"`
	Server   bool     `json:"server"`
	OpenCode bool     `json:"opencode"`
	Missing  []string `json:"missing"`
}

func setupState() SetupState {
	s := SetupState{
		UV:     findUV(),
		HF:     hfBin() != "",
		Server: isExecutable(uvToolBin("mlx_lm.server")),
	}
	if isExecutable(mlxPython()) {
		s.MLXLm = mlxVersion()
	}
	_, err := os.Stat(ocPath())
	_, lookErr := exec.LookPath("opencode")
	s.OpenCode = err == nil || lookErr == nil
	if s.MLXLm == "" {
		s.Missing = append(s.Missing, "mlx-lm")
	}
	if !s.HF {
		s.Missing = append(s.Missing, "hf")
	}
	if !s.Server {
		s.Missing = append(s.Missing, "mlx_lm.server")
	}
	s.Ready = len(s.Missing) == 0
	if s.Missing == nil {
		s.Missing = []string{}
	}
	return s
}

// SetupEvent is one line of `setup --json` output.
type SetupEvent struct {
	Event   string      `json:"event"` // step, log, done, error
	Step    string      `json:"step,omitempty"`
	State   string      `json:"state,omitempty"` // running, ok, skipped, failed
	Message string      `json:"message,omitempty"`
	Error   string      `json:"error,omitempty"`
	Setup   *SetupState `json:"setup,omitempty"`
}

var errNoUV = errors.New("uv is not installed. Install it with `brew install uv` and run setup again")

// runSetup installs whatever is missing and reports progress through emit.
// It never upgrades or reinstalls a working mlx-lm.
func runSetup(emit func(SetupEvent)) error {
	step := func(name, state, msg string) {
		emit(SetupEvent{Event: "step", Step: name, State: state, Message: msg})
	}
	s := setupState()
	if s.Ready {
		step("mlx-lm", "skipped", "mlx-lm "+s.MLXLm+" is already installed")
	} else {
		step("uv", "running", "Looking for uv")
		uv := findUV()
		if uv == "" {
			step("uv", "failed", errNoUV.Error())
			return errNoUV
		}
		step("uv", "ok", uv)

		step("mlx-lm", "running", "Installing the latest mlx-lm release (Python "+mlxPythonVersion+")")
		args := []string{"tool", "install", "--python", mlxPythonVersion}
		if _, err := os.Stat(filepath.Join(uvToolDir(), "mlx-lm")); err == nil {
			// a broken earlier install: rebuild it rather than fail on "already installed"
			args = append(args, "--reinstall")
		}
		args = append(args, "mlx-lm")
		if err := runLogged(emit, uv, args, "UV_TOOL_DIR="+uvToolDir()); err != nil {
			step("mlx-lm", "failed", err.Error())
			return fmt.Errorf("installing mlx-lm: %w", err)
		}
		s = setupState()
		if !s.Ready {
			err := fmt.Errorf("mlx-lm installed, but %s is missing", strings.Join(s.Missing, ", "))
			step("mlx-lm", "failed", err.Error())
			return err
		}
		step("mlx-lm", "ok", "mlx-lm "+s.MLXLm)
	}

	step("metal", "running", "Checking the GPU")
	out, err := exec.Command(mlxPython(), "-c", "import mlx.core as mx; print(mx.metal.is_available())").Output()
	switch {
	case err != nil:
		step("metal", "failed", "mlx could not start: "+err.Error())
	case strings.TrimSpace(string(out)) == "True":
		step("metal", "ok", "Metal GPU available")
	default:
		step("metal", "failed", "mlx sees no Metal GPU; models will not run on this Mac")
	}

	if s.OpenCode {
		step("opencode", "ok", "OpenCode found; pulled models are registered in "+ocPath())
	} else {
		step("opencode", "skipped", "OpenCode not found; models are served at "+serverURL()+" only")
	}
	final := setupState()
	emit(SetupEvent{Event: "done", Setup: &final})
	return nil
}

// runLogged runs a command and streams its output lines as log events.
func runLogged(emit func(SetupEvent), name string, args []string, env ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	var tail []string
	go func() {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			tail = append(tail, line)
			if len(tail) > 5 {
				tail = tail[1:]
			}
			emit(SetupEvent{Event: "log", Message: line})
		}
		close(done)
	}()
	err := cmd.Wait()
	_ = pw.Close()
	<-done
	if err != nil && len(tail) > 0 {
		return fmt.Errorf("%w: %s", err, tail[len(tail)-1])
	}
	return err
}

func cliSetup(checkOnly bool) {
	if checkOnly {
		s := setupState()
		if jsonOut {
			emit(s)
			return
		}
		if s.Ready {
			fmt.Println("Ready: mlx-lm", s.MLXLm)
		} else {
			fmt.Println("Missing:", strings.Join(s.Missing, ", "), "- run `mlxpress setup`")
		}
		return
	}
	err := runSetup(func(e SetupEvent) {
		if jsonOut {
			emit(e)
			return
		}
		switch e.Event {
		case "step":
			if e.State != "running" {
				fmt.Printf("%-8s %-8s %s\n", e.Step, e.State, e.Message)
			}
		case "log":
			fmt.Println("  " + e.Message)
		case "done":
			fmt.Println("Setup complete.")
		}
	})
	if err != nil {
		if jsonOut {
			emit(SetupEvent{Event: "error", Error: err.Error()})
			os.Exit(1)
		}
		fail(err)
	}
}

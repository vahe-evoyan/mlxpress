// Package cli implements the mlxpress commands and interactive terminal UI.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"mlxpress/internal/engine"
)

const usage = `mlxpress - run local MLX models and use them from OpenCode

Usage:
  mlxpress                       open the terminal UI
  mlxpress setup                 install mlx-lm (via uv) on a new Mac; safe to rerun
                                 (--check only reports what is missing)
  mlxpress status                server state, default model, mlx-lm version
  mlxpress search <query>        search MLX models on Hugging Face
  mlxpress info <repo>           size, architecture, mlx-lm support, memory fit
  mlxpress pull <repo>           download (with retries) and register in OpenCode
                                 (--no-register to skip registration)
  mlxpress list                  downloaded models
  mlxpress add <repo>            register a downloaded model in OpenCode
  mlxpress remove <repo>         unregister from OpenCode (keeps files)
  mlxpress delete <repo>         delete from disk and OpenCode
  mlxpress set-default <repo>    make it the MLX server's default model (restarts it)
  mlxpress server start|stop|restart
  mlxpress test <repo>           chat + tool-call smoke test through the server

Add --json to any command for machine-readable output (pull streams events).

Env: HF_HOME / HF_HUB_CACHE, HF_TOKEN, MLXPRESS_OPENCODE_CONFIG, MLXPRESS_PYTHON,
     MLXPRESS_UV
`

type command struct {
	stdout  io.Writer
	jsonOut bool
}

// Run dispatches the CLI arguments or opens the interactive UI.
func Run(argv []string, version string) {
	command{stdout: os.Stdout}.run(argv, version)
}

func (cmd command) run(argv []string, version string) {
	var args []string
	noRegister := false
	for _, a := range argv {
		switch a {
		case "--json":
			cmd.jsonOut = true
		case "--no-register":
			noRegister = true
		default:
			args = append(args, a)
		}
	}
	if len(args) == 0 {
		p := tea.NewProgram(newModel(), tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			cmd.fail(err)
		}
		return
	}
	need := func(n int) {
		if len(args) < n+1 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}
	switch args[0] {
	case "setup":
		cmd.setup(len(args) > 1 && args[1] == "--check")
	case "status":
		cmd.status(version)
	case "search":
		cmd.search(strings.Join(args[1:], " "))
	case "info":
		need(1)
		cmd.info(args[1])
	case "pull":
		need(1)
		cmd.pull(args[1], !noRegister)
	case "list", "ls":
		cmd.list()
	case "add":
		need(1)
		msg, err := engine.RegisterLocal(args[1])
		cmd.check(err)
		cmd.ok(msg)
	case "remove", "rm":
		need(1)
		removed, err := engine.Unregister(args[1])
		cmd.check(err)
		if removed {
			cmd.ok("Removed " + args[1] + " from OpenCode")
		} else {
			cmd.ok(args[1] + " was not in OpenCode")
		}
	case "delete":
		need(1)
		cmd.check(engine.DeleteModel(args[1]))
		_, _ = engine.Unregister(args[1])
		cmd.ok("Deleted " + args[1])
	case "set-default":
		need(1)
		cmd.check(engine.SetDefaultModel(args[1]))
		cmd.ok(args[1] + " is now the server default (server restarted)")
	case "server":
		need(1)
		switch args[1] {
		case "start":
			cmd.check(engine.ServerStart())
		case "stop":
			cmd.check(engine.ServerStop())
		case "restart":
			cmd.check(engine.ServerRestart())
		default:
			cmd.fail(fmt.Errorf("unknown server action %q", args[1]))
		}
		cmd.ok("Server " + args[1] + " requested")
	case "test":
		need(1)
		cmd.test(args[1])
	case "version", "--version":
		if cmd.jsonOut {
			cmd.emit(map[string]string{"version": version})
		} else {
			cmd.println("mlxpress", version)
		}
	default:
		cmd.printf("%s", usage)
	}
}

// Keep output on the caller's writer, including streamed progress events.
func (cmd command) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.stdout, format, args...)
}

func (cmd command) println(args ...any) {
	_, _ = fmt.Fprintln(cmd.stdout, args...)
}

func (cmd command) emit(v any) {
	_ = json.NewEncoder(cmd.stdout).Encode(v)
}

func (cmd command) ok(msg string) {
	if cmd.jsonOut {
		cmd.emit(map[string]any{"ok": true, "message": msg})
	} else {
		cmd.println(msg)
	}
}

func (cmd command) fail(err error) {
	if cmd.jsonOut {
		cmd.emit(map[string]any{"ok": false, "error": err.Error()})
	} else {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	os.Exit(1)
}

func (cmd command) check(err error) {
	if err != nil {
		cmd.fail(err)
	}
}

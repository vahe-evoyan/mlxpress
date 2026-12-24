package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.2.0"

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

var jsonOut bool

func main() {
	var args []string
	noRegister := false
	for _, a := range os.Args[1:] {
		switch a {
		case "--json":
			jsonOut = true
		case "--no-register":
			noRegister = true
		default:
			args = append(args, a)
		}
	}
	if len(args) == 0 {
		p := tea.NewProgram(newModel(), tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			fail(err)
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
		cliSetup(len(args) > 1 && args[1] == "--check")
	case "status":
		cliStatus()
	case "search":
		cliSearch(strings.Join(args[1:], " "))
	case "info":
		need(1)
		cliInfo(args[1])
	case "pull":
		need(1)
		cliPull(args[1], !noRegister)
	case "list", "ls":
		cliList()
	case "add":
		need(1)
		msg, err := registerLocal(args[1])
		check(err)
		ok(msg)
	case "remove", "rm":
		need(1)
		removed, err := ocRemove(args[1])
		check(err)
		if removed {
			ok("Removed " + args[1] + " from OpenCode")
		} else {
			ok(args[1] + " was not in OpenCode")
		}
	case "delete":
		need(1)
		check(deleteModel(args[1]))
		_, _ = ocRemove(args[1])
		ok("Deleted " + args[1])
	case "set-default":
		need(1)
		check(setDefaultModel(args[1]))
		ok(args[1] + " is now the server default (server restarted)")
	case "server":
		need(1)
		switch args[1] {
		case "start":
			check(serverStart())
		case "stop":
			check(serverStop())
		case "restart":
			check(serverRestart())
		default:
			fail(fmt.Errorf("unknown server action %q", args[1]))
		}
		ok("Server " + args[1] + " requested")
	case "test":
		need(1)
		cliTest(args[1])
	case "version", "--version":
		if jsonOut {
			emit(map[string]string{"version": version})
		} else {
			fmt.Println("mlxpress", version)
		}
	default:
		fmt.Print(usage)
	}
}

// --- output helpers ---

func emit(v any) {
	_ = json.NewEncoder(os.Stdout).Encode(v)
}

func ok(msg string) {
	if jsonOut {
		emit(map[string]any{"ok": true, "message": msg})
	} else {
		fmt.Println(msg)
	}
}

func fail(err error) {
	if jsonOut {
		emit(map[string]any{"ok": false, "error": err.Error()})
	} else {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	os.Exit(1)
}

func check(err error) {
	if err != nil {
		fail(err)
	}
}

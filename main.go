package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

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
		if args[1] == serverDefaultModel() {
			fail(fmt.Errorf("%s is the MLX server's default model; set another default first", args[1]))
		}
		if _, ok := isLocal(args[1]); !ok {
			fail(fmt.Errorf("%s is not downloaded", args[1]))
		}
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

// --- commands ---

type statusJSON struct {
	ServerUp       bool   `json:"server_up"`
	ServerLoaded   bool   `json:"server_loaded"`
	ServerURL      string `json:"server_url"`
	DefaultModel   string `json:"default_model"`
	MLXVersion     string `json:"mlx_lm_version"`
	RAM            int64  `json:"ram"`
	DiskFree       int64  `json:"disk_free"`
	HubDir         string `json:"hub_dir"`
	OpenCodeConfig string `json:"opencode_config"`
	PlistPath      string `json:"plist_path"`
	LogPath        string `json:"log_path"`
	Version        string `json:"version"`
	SetupReady     bool   `json:"setup_ready"`
}

func cliStatus() {
	s := statusJSON{
		ServerUp: serverUp(), ServerLoaded: launchdLoaded(), ServerURL: serverURL(),
		DefaultModel: serverDefaultModel(), MLXVersion: mlxVersion(), RAM: totalRAM(),
		DiskFree: freeDisk(), HubDir: hubDir(), OpenCodeConfig: ocPath(), Version: version,
		PlistPath: plistPath(), LogPath: plistKey("StandardOutPath"),
		SetupReady: setupState().Ready,
	}
	if jsonOut {
		emit(s)
		return
	}
	state := "stopped"
	if s.ServerUp {
		state = "running"
	} else if s.ServerLoaded {
		state = "starting / not responding"
	}
	fmt.Printf("server:   %s (%s)\ndefault:  %s\nmlx-lm:   %s\nRAM:      %s\ndisk free: %s\n",
		state, s.ServerURL, orDash(s.DefaultModel), orDash(s.MLXVersion), fmtBytes(s.RAM), fmtBytes(s.DiskFree))
}

type searchJSON struct {
	ID           string `json:"id"`
	Downloads    int    `json:"downloads"`
	Likes        int    `json:"likes"`
	LastModified string `json:"last_modified"`
	Gated        bool   `json:"gated"`
	Local        bool   `json:"local"`
	Partial      bool   `json:"partial"`
	InOpenCode   bool   `json:"in_opencode"`
}

func cliSearch(q string) {
	res, err := searchModels(q, true)
	check(err)
	if jsonOut {
		reg := ocRegistered()
		out := make([]searchJSON, 0, len(res))
		for _, m := range res {
			lm, local := isLocal(m.ID)
			out = append(out, searchJSON{m.ID, m.Downloads, m.Likes, m.LastModified, isGated(m.Gated), local, local && lm.Partial, reg[m.ID]})
		}
		emit(out)
		return
	}
	for _, m := range res {
		fmt.Printf("%-60s %8s  %s\n", m.ID, fmtCount(m.Downloads), dateOnly(m.LastModified))
	}
}

type infoJSON struct {
	ID            string `json:"id"`
	Size          int64  `json:"size"`
	Files         int    `json:"files"`
	LastModified  string `json:"last_modified"`
	Gated         bool   `json:"gated"`
	ModelType     string `json:"model_type"`
	Context       int    `json:"context"`
	Bits          int    `json:"bits"`
	SupportKnown  bool   `json:"support_known"`
	Supported     bool   `json:"supported"`
	SupportMsg    string `json:"support_msg"`
	Fit           string `json:"fit"` // ok | tight | no | unknown
	RAM           int64  `json:"ram"`
	Local         bool   `json:"local"`
	Partial       bool   `json:"partial"`
	LocalSize     int64  `json:"local_size"`
	InOpenCode    bool   `json:"in_opencode"`
	ServerDefault bool   `json:"server_default"`
	URL           string `json:"url"`
}

func fitFor(size, ram int64) string {
	if size <= 0 || ram <= 0 {
		return "unknown"
	}
	switch r := float64(size) / float64(ram); {
	case r > 0.85:
		return "no"
	case r > 0.6:
		return "tight"
	}
	return "ok"
}

func cliInfo(id string) {
	d, err := modelDetail(id)
	if err != nil && !jsonOut {
		fail(err)
	}
	var a ArchInfo
	if c, e := remoteConfig(id); e == nil {
		a = archFromConfig(c)
	} else {
		a = archFromConfig(localConfig(id))
	}
	sup := checkSupport(a.ModelType)
	j := infoJSON{ID: id, ModelType: a.ModelType, Context: a.Context, Bits: a.Bits,
		SupportKnown: sup.Known, Supported: sup.OK, SupportMsg: sup.Msg, RAM: totalRAM(),
		InOpenCode: ocRegistered()[id], ServerDefault: serverDefaultModel() == id, URL: hfBase + "/" + id}
	if d != nil {
		j.Size, j.Files, j.LastModified, j.Gated = d.TotalSize(), len(d.Siblings), d.LastModified, isGated(d.Gated)
	}
	j.Fit = fitFor(j.Size, j.RAM)
	if lm, local := isLocal(id); local {
		j.Local, j.Partial, j.LocalSize = true, lm.Partial, lm.Size
	}
	if jsonOut {
		if d == nil && err != nil {
			fail(err)
		}
		emit(j)
		return
	}
	fmt.Printf("%s\n  size:         %s (%d files)\n  architecture: %s\n  quantization: %s\n  context:      %s\n  mlx-lm:       %s\n  memory fit:   %s\n",
		id, fmtBytes(j.Size), j.Files, orDash(a.ModelType), bitsStr(a.Bits), ctxStr(a.Context), sup.Msg, j.Fit)
	if j.Gated {
		fmt.Println("  gated:        accept the terms on huggingface.co and run `hf auth login`")
	}
}

type listJSON struct {
	ID            string `json:"id"`
	Size          int64  `json:"size"`
	Partial       bool   `json:"partial"`
	InOpenCode    bool   `json:"in_opencode"`
	ServerDefault bool   `json:"server_default"`
}

func cliList() {
	ms, err := scanLocal()
	check(err)
	reg := ocRegistered()
	def := serverDefaultModel()
	if jsonOut {
		out := make([]listJSON, 0, len(ms))
		for _, m := range ms {
			out = append(out, listJSON{m.ID, m.Size, m.Partial, reg[m.ID], m.ID == def})
		}
		emit(out)
		return
	}
	for _, m := range ms {
		var flags []string
		if m.Partial {
			flags = append(flags, "partial")
		}
		if reg[m.ID] {
			flags = append(flags, "opencode")
		}
		if m.ID == def {
			flags = append(flags, "server-default")
		}
		fmt.Printf("%-60s %9s  %s\n", m.ID, fmtBytes(m.Size), strings.Join(flags, ","))
	}
}

type pullEvent struct {
	Event   string  `json:"event"` // start | progress | retry | done | cancelled | error
	ID      string  `json:"id"`
	Done    int64   `json:"done,omitempty"`
	Total   int64   `json:"total,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	Attempt int     `json:"attempt,omitempty"`
	Message string  `json:"message,omitempty"`
	Error   string  `json:"error,omitempty"`
}

func cliPull(id string, register bool) {
	pullFail := func(err error) {
		if jsonOut {
			emit(pullEvent{Event: "error", ID: id, Error: err.Error()})
			os.Exit(1)
		}
		fail(err)
	}
	d, err := modelDetail(id)
	if err != nil {
		pullFail(err)
	}
	total := d.TotalSize()
	have, _ := blobStats(id)
	if free := freeDisk(); free >= 0 && total-have > free {
		pullFail(fmt.Errorf("need %s, only %s free", fmtBytes(total-have), fmtBytes(free)))
	}
	dl, err := startDownload(id, total)
	if err != nil {
		pullFail(err)
	}
	dl.OnRetry = func(attempt int, err error) {
		if jsonOut {
			emit(pullEvent{Event: "retry", ID: id, Attempt: attempt, Error: err.Error()})
		} else {
			fmt.Printf("  %v — retrying (attempt %d/%d)\n", err, attempt, dl.MaxAttempts)
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- dl.Wait() }()

	interval := 10 * time.Second
	if jsonOut {
		interval = time.Second
		emit(pullEvent{Event: "start", ID: id, Done: dl.StartBytes, Total: total})
	} else {
		fmt.Printf("Downloading %s (%s)\n", id, fmtBytes(total))
	}
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for {
		select {
		case <-sig:
			dl.Cancel()
			<-done //nolint:errcheck // cancelled on purpose; its error is expected
			if jsonOut {
				emit(pullEvent{Event: "cancelled", ID: id})
			} else {
				fmt.Println("\nCancelled. Partial files kept; run pull again to resume.")
			}
			os.Exit(130)
		case err := <-done:
			if errors.Is(err, errCancelled) {
				os.Exit(130)
			}
			if err != nil {
				pullFail(err)
			}
			msg := "Download complete."
			if register {
				m, err := registerLocal(id)
				if err != nil {
					pullFail(fmt.Errorf("downloaded, but OpenCode registration failed: %w", err))
				}
				msg = m
			}
			if jsonOut {
				emit(pullEvent{Event: "done", ID: id, Done: total, Total: total, Message: msg})
			} else {
				fmt.Println("Download complete.")
				fmt.Println(msg)
			}
			return
		case <-tk.C:
			b, speed := dl.Progress()
			if jsonOut {
				emit(pullEvent{Event: "progress", ID: id, Done: b, Total: total, Speed: speed})
			} else {
				fmt.Printf("  %s / %s  %s  %s/s  ETA %s\n", fmtBytes(b), fmtBytes(total), pct(b, total), fmtBytes(int64(speed)), eta(total-b, speed))
			}
		}
	}
}

func cliTest(id string) {
	if !jsonOut {
		fmt.Printf("Testing %s through %s (the first request may take a while to load the model)…\n", id, serverURL())
	}
	r := testModel(id)
	if jsonOut {
		emit(r)
	} else {
		mark := func(b bool) string {
			if b {
				return "✓"
			}
			return "✗"
		}
		fmt.Printf("  chat:      %s %q\n  tool call: %s\n  reasoning: %v\n  time:      %.0fs\n", mark(r.ChatOK), trunc(r.Reply, 80), mark(r.ToolOK), r.Reasoning, r.Seconds)
		if r.Error != "" {
			fmt.Println("  problem:  ", r.Error)
		}
	}
	if !r.OK {
		os.Exit(1)
	}
}

// --- formatting ---

func fmtBytes(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0f kB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d B", n)
}

func fmtCount(n int) string {
	switch {
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func pct(a, b int64) string {
	if b <= 0 {
		return "?"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(min(a, b))/float64(b))
}

func eta(left int64, speed float64) string {
	if speed <= 0 || left <= 0 {
		return "--"
	}
	d := time.Duration(float64(left)/speed) * time.Second
	if d > time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func dateOnly(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func bitsStr(b int) string {
	if b == 0 {
		return "-"
	}
	return fmt.Sprintf("%d-bit", b)
}

func ctxStr(c int) string {
	if c == 0 {
		return "-"
	}
	if c > maxContext {
		return fmt.Sprintf("%d (OpenCode limit capped at %d)", c, maxContext)
	}
	return fmt.Sprint(c)
}

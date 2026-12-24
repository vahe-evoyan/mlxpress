package cli

import (
	"os"
	"strings"

	"mlxpress/internal/engine"
)

func (cmd command) status(version string) {
	s := engine.CurrentStatus(version)
	if cmd.jsonOut {
		cmd.emit(s)
		return
	}
	state := "stopped"
	if s.ServerUp {
		state = "running"
	} else if s.ServerLoaded {
		state = "starting / not responding"
	}
	cmd.printf("server:   %s (%s)\ndefault:  %s\nmlx-lm:   %s\nRAM:      %s\ndisk free: %s\n",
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

func (cmd command) search(q string) {
	res, err := engine.SearchModels(q, true)
	cmd.check(err)
	if cmd.jsonOut {
		reg := engine.Registered()
		out := make([]searchJSON, 0, len(res))
		for _, m := range res {
			lm, local := engine.IsLocal(m.ID)
			out = append(out, searchJSON{m.ID, m.Downloads, m.Likes, m.LastModified, engine.IsGated(m.Gated), local, local && lm.Partial, reg[m.ID]})
		}
		cmd.emit(out)
		return
	}
	for _, m := range res {
		cmd.printf("%-60s %8s  %s\n", m.ID, fmtCount(m.Downloads), dateOnly(m.LastModified))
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

func (cmd command) info(id string) {
	d, err := engine.ModelDetail(id)
	if err != nil && !cmd.jsonOut {
		cmd.fail(err)
	}
	var a engine.ArchInfo
	if c, e := engine.RemoteConfig(id); e == nil {
		a = engine.ArchFromConfig(c)
	} else {
		a = engine.ArchFromConfig(engine.LocalConfig(id))
	}
	sup := engine.CheckSupport(a.ModelType)
	j := infoJSON{ID: id, ModelType: a.ModelType, Context: a.Context, Bits: a.Bits,
		SupportKnown: sup.Known, Supported: sup.OK, SupportMsg: sup.Msg, RAM: engine.TotalRAM(),
		InOpenCode: engine.Registered()[id], ServerDefault: engine.ServerDefaultModel() == id, URL: engine.HFBase + "/" + id}
	if d != nil {
		j.Size, j.Files, j.LastModified, j.Gated = d.TotalSize(), len(d.Siblings), d.LastModified, engine.IsGated(d.Gated)
	}
	j.Fit = engine.FitFor(j.Size, j.RAM)
	if lm, local := engine.IsLocal(id); local {
		j.Local, j.Partial, j.LocalSize = true, lm.Partial, lm.Size
	}
	if cmd.jsonOut {
		if d == nil && err != nil {
			cmd.fail(err)
		}
		cmd.emit(j)
		return
	}
	cmd.printf("%s\n  size:         %s (%d files)\n  architecture: %s\n  quantization: %s\n  context:      %s\n  mlx-lm:       %s\n  memory fit:   %s\n",
		id, fmtBytes(j.Size), j.Files, orDash(a.ModelType), bitsStr(a.Bits), ctxStr(a.Context), sup.Msg, j.Fit)
	if j.Gated {
		cmd.println("  gated:        accept the terms on huggingface.co and run `hf auth login`")
	}
}

type listJSON struct {
	ID            string `json:"id"`
	Size          int64  `json:"size"`
	Partial       bool   `json:"partial"`
	InOpenCode    bool   `json:"in_opencode"`
	ServerDefault bool   `json:"server_default"`
}

func (cmd command) list() {
	ms, err := engine.ScanLocal()
	cmd.check(err)
	reg := engine.Registered()
	def := engine.ServerDefaultModel()
	if cmd.jsonOut {
		out := make([]listJSON, 0, len(ms))
		for _, m := range ms {
			out = append(out, listJSON{m.ID, m.Size, m.Partial, reg[m.ID], m.ID == def})
		}
		cmd.emit(out)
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
		cmd.printf("%-60s %9s  %s\n", m.ID, fmtBytes(m.Size), strings.Join(flags, ","))
	}
}

func (cmd command) test(id string) {
	if !cmd.jsonOut {
		cmd.printf("Testing %s through %s (the first request may take a while to load the model)…\n", id, engine.ServerURL())
	}
	r := engine.TestModel(id)
	if cmd.jsonOut {
		cmd.emit(r)
	} else {
		mark := func(b bool) string {
			if b {
				return "✓"
			}
			return "✗"
		}
		cmd.printf("  chat:      %s %q\n  tool call: %s\n  reasoning: %v\n  time:      %.0fs\n", mark(r.ChatOK), trunc(r.Reply, 80), mark(r.ToolOK), r.Reasoning, r.Seconds)
		if r.Error != "" {
			cmd.println("  problem:  ", r.Error)
		}
	}
	if !r.OK {
		os.Exit(1)
	}
}

func (cmd command) setup(checkOnly bool) {
	if checkOnly {
		s := engine.CheckSetup()
		if cmd.jsonOut {
			cmd.emit(s)
			return
		}
		if s.Ready {
			cmd.println("Ready: mlx-lm", s.MLXLm)
		} else {
			cmd.println("Missing:", strings.Join(s.Missing, ", "), "- run `mlxpress setup`")
		}
		return
	}
	err := engine.RunSetup(func(e engine.SetupEvent) {
		if cmd.jsonOut {
			cmd.emit(e)
			return
		}
		switch e.Event {
		case "step":
			if e.State != "running" {
				cmd.printf("%-8s %-8s %s\n", e.Step, e.State, e.Message)
			}
		case "log":
			cmd.println("  " + e.Message)
		case "done":
			cmd.println("Setup complete.")
		}
	})
	if err != nil {
		if cmd.jsonOut {
			cmd.emit(engine.SetupEvent{Event: "error", Error: err.Error()})
			os.Exit(1)
		}
		cmd.fail(err)
	}
}

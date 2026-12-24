package main

import (
	"fmt"
	"os"
	"strings"
)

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

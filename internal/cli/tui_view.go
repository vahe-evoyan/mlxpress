package cli

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mlxpress/internal/engine"
)

var (
	sTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	sTabOn = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")).Underline(true)
	sTab   = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	sSel   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	sDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	sOK    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	sWarn  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	sErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	sBold  = lipgloss.NewStyle().Bold(true)
)

func trunc(s string, n int) string {
	if n <= 1 || lipgloss.Width(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) > n-1 {
		r = r[:n-1]
	}
	return string(r) + "…"
}

func pad(s string, n int) string {
	s = trunc(s, n)
	if w := lipgloss.Width(s); w < n {
		s += strings.Repeat(" ", n-w)
	}
	return s
}

func (m model) listHeight() int {
	h := m.h - 10
	if m.dl != nil {
		h -= 2
	}
	return max(3, h)
}

func window(cursor, n, height int) (int, int) {
	start := 0
	if cursor >= height {
		start = cursor - height + 1
	}
	return start, min(n, start+height)
}

func (m model) View() string {
	if m.w == 0 {
		return "loading…"
	}
	var b strings.Builder

	tab := func(label string, on bool) string {
		if on {
			return sTabOn.Render(label)
		}
		return sTab.Render(label)
	}
	onSearch := m.scr == scrSearch || (m.scr == scrDetail && m.det != nil && m.det.from == scrSearch)
	b.WriteString(sTitle.Render("mlxpress") + "  " + tab("1 Search HF", onSearch) + "  " + tab("2 Local models", !onSearch))
	b.WriteString(sDim.Render(fmt.Sprintf("   disk free %s · RAM %s", fmtBytes(engine.FreeDisk()), fmtBytes(m.ram))) + "\n\n")

	switch m.scr {
	case scrSearch:
		b.WriteString(m.viewSearch())
	case scrLocal:
		b.WriteString(m.viewLocal())
	case scrDetail:
		b.WriteString(m.viewDetail())
	}

	// footer
	b.WriteString("\n")
	if m.dl != nil {
		frac := 0.0
		if m.dl.Total > 0 {
			frac = min(1, float64(m.dlBytes)/float64(m.dl.Total))
		}
		fmt.Fprintf(&b, "%s %s %s %s / %s  %s/s  ETA %s\n",
			m.spin.View(), sBold.Render(trunc(m.dl.ID, 40)), m.bar.ViewAs(frac),
			fmtBytes(m.dlBytes), fmtBytes(m.dl.Total), fmtBytes(int64(m.dlSpeed)), eta(m.dl.Total-m.dlBytes, m.dlSpeed))
	}
	if m.confirm != nil {
		b.WriteString(sWarn.Render(m.confirm.prompt) + sBold.Render(" [y/N]") + "\n")
	} else if m.status != "" {
		st := sOK
		if m.statusErr {
			st = sErr
		}
		b.WriteString(st.Render(trunc(m.status, m.w-1)) + "\n")
	} else {
		b.WriteString("\n")
	}
	b.WriteString(sDim.Render(m.help()))
	return b.String()
}

func (m model) help() string {
	common := "tab switch · q quit"
	if m.dl != nil {
		common = "c stop download · " + common
	}
	switch m.scr {
	case scrSearch:
		if m.input.Focused() {
			return "enter search · esc/↓ results · ctrl+c quit"
		}
		mode := "m show all repos"
		if !m.mlxOnly {
			mode = "m MLX only"
		}
		return "↑↓ move · enter details · / search · " + mode + " · " + common
	case scrLocal:
		return "↑↓ move · enter details · a add to OpenCode · r remove from OpenCode · x delete · R refresh · " + common
	case scrDetail:
		return "d download · a add to OpenCode · o open on HF · esc back · " + common
	}
	return common
}

func (m model) viewSearch() string {
	var b strings.Builder
	filter := sOK.Render("MLX only")
	if !m.mlxOnly {
		filter = sWarn.Render("all repos")
	}
	b.WriteString(m.input.View() + "  " + filter + "\n\n")
	if m.searching {
		return b.String() + m.spin.View() + " searching Hugging Face…\n"
	}
	if m.searchErr != nil {
		return b.String() + sErr.Render(m.searchErr.Error()) + "\n"
	}
	if len(m.results) == 0 {
		return b.String() + sDim.Render("no results") + "\n"
	}
	longest := 0
	for _, r := range m.results {
		longest = max(longest, len(r.ID))
	}
	idw := max(20, min(longest+2, m.w-44))
	b.WriteString(sDim.Render(pad("  repo", idw+2)+pad("downloads", 11)+pad("updated", 12)+"local") + "\n")
	start, end := window(m.cursor, len(m.results), m.listHeight())
	for i := start; i < end; i++ {
		r := m.results[i]
		flag := ""
		if lm, ok := engine.IsLocal(r.ID); ok {
			if lm.Partial {
				flag = sWarn.Render("partial")
			} else {
				flag = sOK.Render("✓")
			}
			if m.registered[r.ID] {
				flag += sOK.Render(" OC")
			}
		}
		line := pad(r.ID, idw) + "  " + pad(fmtCount(r.Downloads), 11) + pad(dateOnly(r.LastModified), 12)
		if i == m.cursor && !m.input.Focused() {
			b.WriteString(sSel.Render("▸ "+line) + flag + "\n")
		} else {
			b.WriteString("  " + line + flag + "\n")
		}
	}
	return b.String()
}

func (m model) viewLocal() string {
	var b strings.Builder
	b.WriteString(sDim.Render("Hugging Face cache: "+engine.HubDir()) + "\n\n")
	if len(m.local) == 0 {
		return b.String() + sDim.Render("no models downloaded yet") + "\n"
	}
	longest := 0
	for _, lm := range m.local {
		longest = max(longest, len(lm.ID))
	}
	idw := max(20, min(longest+2, m.w-50))
	start, end := window(m.lcursor, len(m.local), m.listHeight())
	for i := start; i < end; i++ {
		lm := m.local[i]
		var flags []string
		if lm.Partial {
			flags = append(flags, sWarn.Render("partial"))
		}
		if m.registered[lm.ID] {
			flags = append(flags, sOK.Render("OpenCode ✓"))
		}
		if lm.ID == m.serverDef {
			flags = append(flags, sWarn.Render("★ server default"))
		}
		line := pad(lm.ID, idw) + "  " + pad(fmtBytes(lm.Size), 10)
		if i == m.lcursor {
			b.WriteString(sSel.Render("▸ "+line) + strings.Join(flags, " ") + "\n")
		} else {
			b.WriteString("  " + line + strings.Join(flags, " ") + "\n")
		}
	}
	return b.String()
}

func (m model) viewDetail() string {
	d := m.det
	var b strings.Builder
	b.WriteString(sBold.Render(d.id) + "\n" + sDim.Render(engine.HFBase+"/"+d.id) + "\n\n")
	if d.loading {
		return b.String() + m.spin.View() + " loading…\n"
	}
	row := func(k, v string) { b.WriteString(sDim.Render(pad(k, 16)) + v + "\n") }

	var total int64
	if d.err != nil {
		row("Hugging Face", sErr.Render(d.err.Error()))
	} else {
		total = d.info.TotalSize()
		row("Size", fmt.Sprintf("%s (%d files)", fmtBytes(total), len(d.info.Siblings)))
		row("Updated", dateOnly(d.info.LastModified))
		if engine.IsGated(d.info.Gated) {
			row("Gated", sWarn.Render("accept the terms on huggingface.co, then `hf auth login`"))
		}
	}
	row("Architecture", orDash(d.arch.ModelType))
	row("Quantization", bitsStr(d.arch.Bits))
	row("Context", ctxStr(d.arch.Context))
	switch {
	case d.support == nil && d.arch.ModelType != "":
		row("MLX-LM", m.spin.View()+" checking…")
	case d.support == nil:
		row("MLX-LM", sDim.Render("unknown"))
	case d.support.OK:
		row("MLX-LM", sOK.Render("✓ "+d.support.Msg))
	case d.support.Known:
		row("MLX-LM", sErr.Render("✗ "+d.support.Msg)+sDim.Render(" — upgrade mlx-lm before serving it"))
	default:
		row("MLX-LM", sWarn.Render(d.support.Msg))
	}
	if total > 0 && m.ram > 0 {
		ratio := float64(total) / float64(m.ram)
		msg := fmt.Sprintf("weights ≈ %s of %s RAM (%.0f%%)", fmtBytes(total), fmtBytes(m.ram), 100*ratio)
		switch engine.FitFor(total, m.ram) {
		case "no":
			row("Memory", sErr.Render(msg+" — will not fit"))
		case "tight":
			row("Memory", sWarn.Render(msg+" — tight; only one model loaded at a time, keep context modest"))
		default:
			row("Memory", sOK.Render(msg))
		}
	}
	if lm, ok := engine.IsLocal(d.id); ok {
		if lm.Partial {
			row("Local", sWarn.Render(fmt.Sprintf("partial, %s on disk (d resumes)", fmtBytes(lm.Size))))
		} else {
			row("Local", sOK.Render("downloaded, "+fmtBytes(lm.Size)))
		}
	} else {
		row("Local", sDim.Render("not downloaded"))
	}
	if m.registered[d.id] {
		row("OpenCode", sOK.Render("registered"))
	} else {
		row("OpenCode", sDim.Render("not registered"))
	}
	if d.id == m.serverDef {
		row("MLX server", sWarn.Render("★ default model"))
	}
	return b.String()
}

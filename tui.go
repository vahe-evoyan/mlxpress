package main

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	scrSearch screen = iota
	scrLocal
	scrDetail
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

type detailState struct {
	id      string
	from    screen
	loading bool
	err     error
	info    *HFDetail
	arch    ArchInfo
	support *Support
}

type confirmState struct {
	prompt string
	yes    func() tea.Cmd
}

type model struct {
	scr  screen
	w, h int

	input     textinput.Model
	mlxOnly   bool
	results   []HFModel
	cursor    int
	searching bool
	searchErr error

	local      []LocalModel
	lcursor    int
	registered map[string]bool
	serverDef  string

	det     *detailState
	support map[string]Support

	dl      *Download
	dlBytes int64
	dlSpeed float64

	confirm   *confirmState
	status    string
	statusErr bool

	spin spinner.Model
	bar  progress.Model
	ram  int64
}

// --- messages ---

type searchMsg struct {
	res []HFModel
	err error
}
type detailMsg struct {
	id   string
	info *HFDetail
	arch ArchInfo
	err  error
}
type supportMsg struct {
	modelType string
	s         Support
}
type localMsg struct {
	models []LocalModel
	reg    map[string]bool
	def    string
	err    error
}
type tickMsg struct {
	d     *Download
	done  int64
	speed float64
}
type dlDoneMsg struct {
	id        string
	err       error
	cancelled bool
}
type statusMsg struct {
	text string
	err  bool
}

func newModel() model {
	ti := textinput.New()
	ti.Placeholder = "e.g. qwen4 coder 4bit"
	ti.Prompt = "🔎 "
	ti.CharLimit = 120
	ti.Focus()
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	return model{
		input:      ti,
		mlxOnly:    true,
		searching:  true,
		registered: map[string]bool{},
		support:    map[string]Support{},
		spin:       sp,
		bar:        progress.New(progress.WithDefaultGradient(), progress.WithoutPercentage(), progress.WithWidth(40)),
		ram:        totalRAM(),
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spin.Tick, loadLocal(), doSearch("", true))
}

// --- commands ---

func doSearch(q string, mlx bool) tea.Cmd {
	return func() tea.Msg {
		r, err := searchModels(q, mlx)
		return searchMsg{r, err}
	}
}

func loadDetail(id string) tea.Cmd {
	return func() tea.Msg {
		d, err := modelDetail(id)
		var a ArchInfo
		if err == nil {
			if c, e := remoteConfig(id); e == nil {
				a = archFromConfig(c)
			}
		}
		if a.ModelType == "" { // fall back to local copy (offline / gated)
			a = archFromConfig(localConfig(id))
		}
		return detailMsg{id, d, a, err}
	}
}

func loadSupport(mt string) tea.Cmd {
	return func() tea.Msg { return supportMsg{mt, checkSupport(mt)} }
}

func loadLocal() tea.Cmd {
	return func() tea.Msg {
		ms, err := scanLocal()
		return localMsg{ms, ocRegistered(), serverDefaultModel(), err}
	}
}

func tick(d *Download) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		done, speed := d.Progress() // runs off the UI goroutine
		return tickMsg{d, done, speed}
	})
}

func waitDl(d *Download) tea.Cmd {
	return func() tea.Msg {
		err := d.Wait()
		return dlDoneMsg{d.ID, err, d.IsCancelled()}
	}
}

func setStatus(text string, isErr bool) tea.Cmd {
	return func() tea.Msg { return statusMsg{text, isErr} }
}

// --- update ---

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.bar.Width = max(10, min(50, msg.Width-60))
		m.input.Width = max(20, msg.Width-30)
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case searchMsg:
		m.searching = false
		m.results, m.searchErr = msg.res, msg.err
		m.cursor = 0
	case detailMsg:
		if m.det != nil && m.det.id == msg.id {
			m.det.loading = false
			m.det.info, m.det.err, m.det.arch = msg.info, msg.err, msg.arch
			if mt := msg.arch.ModelType; mt != "" {
				if s, ok := m.support[mt]; ok {
					m.det.support = &s
				} else {
					return m, loadSupport(mt)
				}
			}
		}
	case supportMsg:
		m.support[msg.modelType] = msg.s
		if m.det != nil && m.det.arch.ModelType == msg.modelType {
			s := msg.s
			m.det.support = &s
		}
	case localMsg:
		m.local, m.registered, m.serverDef = msg.models, msg.reg, msg.def
		if msg.err != nil {
			m.status, m.statusErr = msg.err.Error(), true
		}
		m.lcursor = max(0, min(m.lcursor, len(m.local)-1))
	case statusMsg:
		m.status, m.statusErr = msg.text, msg.err
	case tickMsg:
		if m.dl == nil || m.dl != msg.d {
			return m, nil
		}
		m.dlBytes, m.dlSpeed = msg.done, msg.speed
		return m, tick(m.dl)
	case dlDoneMsg:
		m.dl = nil
		switch {
		case msg.cancelled:
			m.status, m.statusErr = "Download of "+msg.id+" stopped. Partial files kept; download again to resume.", false
		case msg.err != nil:
			m.status, m.statusErr = msg.err.Error(), true
		default:
			text, err := registerLocal(msg.id)
			if err != nil {
				m.status, m.statusErr = "Downloaded, but OpenCode registration failed: "+err.Error(), true
			} else {
				m.status, m.statusErr = "✓ Downloaded. "+text, strings.Contains(text, "⚠")
			}
		}
		return m, loadLocal()
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) quit() (tea.Model, tea.Cmd) {
	if m.dl != nil {
		d := m.dl
		m.confirm = &confirmState{
			prompt: "A download is running. Stop it and quit? (it resumes next time)",
			yes:    func() tea.Cmd { d.Cancel(); return tea.Quit },
		}
		return m, nil
	}
	return m, tea.Quit
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if m.confirm != nil {
		switch k {
		case "y", "Y":
			c := m.confirm
			m.confirm = nil
			return m, c.yes()
		case "n", "N", "esc", "q":
			m.confirm = nil
		}
		return m, nil
	}
	if k == "ctrl+c" {
		return m.quit()
	}

	// search box has focus
	if m.scr == scrSearch && m.input.Focused() {
		switch k {
		case "enter":
			m.input.Blur()
			m.searching = true
			return m, doSearch(strings.TrimSpace(m.input.Value()), m.mlxOnly)
		case "esc", "down", "tab":
			m.input.Blur()
			if k == "tab" {
				m.scr = scrLocal
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	switch k {
	case "q":
		return m.quit()
	case "tab":
		if m.scr == scrSearch {
			m.scr = scrLocal
		} else {
			m.scr = scrSearch
		}
		return m, nil
	case "1":
		m.scr = scrSearch
		return m, nil
	case "2":
		m.scr = scrLocal
		return m, loadLocal()
	case "c":
		if m.dl != nil {
			d := m.dl
			m.confirm = &confirmState{
				prompt: "Stop downloading " + d.ID + "? (partial files are kept)",
				yes:    func() tea.Cmd { d.Cancel(); return nil },
			}
		}
		return m, nil
	}

	switch m.scr {
	case scrSearch:
		switch k {
		case "/", "s":
			m.input.Focus()
			return m, textinput.Blink
		case "up", "k":
			if m.cursor == 0 {
				m.input.Focus()
				return m, textinput.Blink
			}
			m.cursor--
		case "down", "j":
			m.cursor = min(m.cursor+1, max(0, len(m.results)-1))
		case "m":
			m.mlxOnly = !m.mlxOnly
			m.searching = true
			return m, doSearch(strings.TrimSpace(m.input.Value()), m.mlxOnly)
		case "enter", "right", "l":
			if len(m.results) > 0 {
				return m.openDetail(m.results[m.cursor].ID)
			}
		}
	case scrLocal:
		if len(m.local) == 0 {
			return m, nil
		}
		cur := m.local[m.lcursor]
		switch k {
		case "up", "k":
			m.lcursor = max(0, m.lcursor-1)
		case "down", "j":
			m.lcursor = min(len(m.local)-1, m.lcursor+1)
		case "enter", "right", "l":
			return m.openDetail(cur.ID)
		case "a":
			return m, tea.Sequence(addCmd(cur.ID), loadLocal())
		case "r":
			return m, tea.Sequence(removeCmd(cur.ID), loadLocal())
		case "x":
			return m.confirmDelete(cur)
		case "R":
			return m, loadLocal()
		}
	case scrDetail:
		d := m.det
		switch k {
		case "esc", "left", "h", "backspace":
			m.scr = d.from
			m.det = nil
			return m, loadLocal()
		case "d":
			if d.info == nil {
				return m, nil
			}
			return m.beginDownload(d.id, d.info.TotalSize())
		case "a":
			return m, tea.Sequence(addCmd(d.id), loadLocal())
		case "o":
			_ = exec.Command("open", hfBase+"/"+d.id).Start()
		}
	}
	return m, nil
}

func addCmd(id string) tea.Cmd {
	return func() tea.Msg {
		text, err := registerLocal(id)
		if err != nil {
			return statusMsg{err.Error(), true}
		}
		return statusMsg{text, strings.Contains(text, "⚠")}
	}
}

func removeCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ok, err := ocRemove(id)
		switch {
		case err != nil:
			return statusMsg{err.Error(), true}
		case ok:
			return statusMsg{"Removed " + id + " from OpenCode (files kept)", false}
		}
		return statusMsg{id + " was not in OpenCode", false}
	}
}

func (m model) confirmDelete(lm LocalModel) (tea.Model, tea.Cmd) {
	if m.dl != nil && m.dl.ID == lm.ID {
		return m, setStatus("Stop the download first (c)", true)
	}
	prompt := fmt.Sprintf("Delete %s (%s) from disk and OpenCode?", lm.ID, fmtBytes(lm.Size))
	if lm.ID == m.serverDef {
		prompt = "⚠ This is the MLX server's default model; the server will fail to start without it. " + prompt
	}
	id := lm.ID
	m.confirm = &confirmState{prompt: prompt, yes: func() tea.Cmd {
		return tea.Sequence(func() tea.Msg {
			if err := deleteModel(id); err != nil {
				return statusMsg{err.Error(), true}
			}
			_, _ = ocRemove(id)
			return statusMsg{"Deleted " + id, false}
		}, loadLocal())
	}}
	return m, nil
}

func (m model) openDetail(id string) (tea.Model, tea.Cmd) {
	m.det = &detailState{id: id, from: m.scr, loading: true}
	m.scr = scrDetail
	return m, loadDetail(id)
}

func (m model) beginDownload(id string, total int64) (tea.Model, tea.Cmd) {
	if m.dl != nil {
		return m, setStatus("Already downloading "+m.dl.ID+" — one at a time", true)
	}
	if lm, ok := isLocal(id); ok && !lm.Partial && lm.Size >= total {
		return m, setStatus(id+" is already downloaded (press a to add it to OpenCode)", false)
	}
	have, _ := blobStats(id)
	if free := freeDisk(); free >= 0 && total-have > free {
		return m, setStatus(fmt.Sprintf("Not enough disk: need %s, %s free", fmtBytes(total-have), fmtBytes(free)), true)
	}
	d, err := startDownload(id, total)
	if err != nil {
		return m, setStatus(err.Error(), true)
	}
	m.dl = d
	m.dlSpeed, m.dlBytes = 0, d.StartBytes
	m.status, m.statusErr = "Downloading "+id+" …", false
	return m, tea.Batch(tick(d), waitDl(d))
}

// --- view ---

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
	b.WriteString(sDim.Render(fmt.Sprintf("   disk free %s · RAM %s", fmtBytes(freeDisk()), fmtBytes(m.ram))) + "\n\n")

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
		b.WriteString(fmt.Sprintf("%s %s %s %s / %s  %s/s  ETA %s\n",
			m.spin.View(), sBold.Render(trunc(m.dl.ID, 40)), m.bar.ViewAs(frac),
			fmtBytes(m.dlBytes), fmtBytes(m.dl.Total), fmtBytes(int64(m.dlSpeed)), eta(m.dl.Total-m.dlBytes, m.dlSpeed)))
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
		if lm, ok := isLocal(r.ID); ok {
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
	b.WriteString(sDim.Render("Hugging Face cache: "+hubDir()) + "\n\n")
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
	b.WriteString(sBold.Render(d.id) + "\n" + sDim.Render(hfBase+"/"+d.id) + "\n\n")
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
		if isGated(d.info.Gated) {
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
		switch {
		case ratio > 0.85:
			row("Memory", sErr.Render(msg+" — will not fit"))
		case ratio > 0.6:
			row("Memory", sWarn.Render(msg+" — tight; only one model loaded at a time, keep context modest"))
		default:
			row("Memory", sOK.Render(msg))
		}
	}
	if lm, ok := isLocal(d.id); ok {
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

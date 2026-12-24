package cli

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"mlxpress/internal/engine"
)

type screen int

const (
	scrSearch screen = iota
	scrLocal
	scrDetail
)

type detailState struct {
	id      string
	from    screen
	loading bool
	err     error
	info    *engine.HFDetail
	arch    engine.ArchInfo
	support *engine.Support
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
	results   []engine.HFModel
	cursor    int
	searching bool
	searchErr error

	local      []engine.LocalModel
	lcursor    int
	registered map[string]bool
	serverDef  string

	det     *detailState
	support map[string]engine.Support

	dl      *engine.Download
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
	res []engine.HFModel
	err error
}
type detailMsg struct {
	id   string
	info *engine.HFDetail
	arch engine.ArchInfo
	err  error
}
type supportMsg struct {
	modelType string
	s         engine.Support
}
type localMsg struct {
	models []engine.LocalModel
	reg    map[string]bool
	def    string
	err    error
}
type tickMsg struct {
	d     *engine.Download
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
		support:    map[string]engine.Support{},
		spin:       sp,
		bar:        progress.New(progress.WithDefaultGradient(), progress.WithoutPercentage(), progress.WithWidth(40)),
		ram:        engine.TotalRAM(),
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spin.Tick, loadLocal(), doSearch("", true))
}

// --- commands ---

func doSearch(q string, mlx bool) tea.Cmd {
	return func() tea.Msg {
		r, err := engine.SearchModels(q, mlx)
		return searchMsg{r, err}
	}
}

func loadDetail(id string) tea.Cmd {
	return func() tea.Msg {
		d, err := engine.ModelDetail(id)
		var a engine.ArchInfo
		if err == nil {
			if c, e := engine.RemoteConfig(id); e == nil {
				a = engine.ArchFromConfig(c)
			}
		}
		if a.ModelType == "" { // fall back to local copy (offline / gated)
			a = engine.ArchFromConfig(engine.LocalConfig(id))
		}
		return detailMsg{id, d, a, err}
	}
}

func loadSupport(mt string) tea.Cmd {
	return func() tea.Msg { return supportMsg{mt, engine.CheckSupport(mt)} }
}

func loadLocal() tea.Cmd {
	return func() tea.Msg {
		ms, err := engine.ScanLocal()
		return localMsg{ms, engine.Registered(), engine.ServerDefaultModel(), err}
	}
}

func tick(d *engine.Download) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		done, speed := d.Progress() // runs off the UI goroutine
		return tickMsg{d, done, speed}
	})
}

func waitDl(d *engine.Download) tea.Cmd {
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
			text, err := engine.RegisterLocal(msg.id)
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
			_ = exec.Command("open", engine.HFBase+"/"+d.id).Start()
		}
	}
	return m, nil
}

func addCmd(id string) tea.Cmd {
	return func() tea.Msg {
		text, err := engine.RegisterLocal(id)
		if err != nil {
			return statusMsg{err.Error(), true}
		}
		return statusMsg{text, strings.Contains(text, "⚠")}
	}
}

func removeCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ok, err := engine.Unregister(id)
		switch {
		case err != nil:
			return statusMsg{err.Error(), true}
		case ok:
			return statusMsg{"Removed " + id + " from OpenCode (files kept)", false}
		}
		return statusMsg{id + " was not in OpenCode", false}
	}
}

func (m model) confirmDelete(lm engine.LocalModel) (tea.Model, tea.Cmd) {
	if m.dl != nil && m.dl.ID == lm.ID {
		return m, setStatus("Stop the download first (c)", true)
	}
	prompt := fmt.Sprintf("Delete %s (%s) from disk and OpenCode?", lm.ID, fmtBytes(lm.Size))
	if engine.IsServerDefault(lm.ID) {
		return m, setStatus("Set another server default before deleting "+lm.ID, true)
	}
	id := lm.ID
	m.confirm = &confirmState{prompt: prompt, yes: func() tea.Cmd {
		return tea.Sequence(func() tea.Msg {
			if err := engine.DeleteModel(id); err != nil {
				return statusMsg{err.Error(), true}
			}
			_, _ = engine.Unregister(id)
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
	if lm, ok := engine.IsLocal(id); ok && !lm.Partial && lm.Size >= total {
		return m, setStatus(id+" is already downloaded (press a to add it to OpenCode)", false)
	}
	have, _ := engine.BlobStats(id)
	if free := engine.FreeDisk(); free >= 0 && total-have > free {
		return m, setStatus(fmt.Sprintf("Not enough disk: need %s, %s free", fmtBytes(total-have), fmtBytes(free)), true)
	}
	d, err := engine.StartDownload(id, total, nil)
	if err != nil {
		return m, setStatus(err.Error(), true)
	}
	m.dl = d
	m.dlSpeed, m.dlBytes = 0, d.StartBytes
	m.status, m.statusErr = "Downloading "+id+" …", false
	return m, tea.Batch(tick(d), waitDl(d))
}

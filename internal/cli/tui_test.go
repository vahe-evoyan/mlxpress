package cli

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mlxpress/internal/engine"
	"mlxpress/internal/testenv"
)

func update(t *testing.T, m *model, msg tea.Msg) tea.Cmd {
	t.Helper()
	next, cmd := m.Update(msg)
	*m = next.(model)
	return cmd
}

func press(t *testing.T, m *model, key string) tea.Cmd {
	t.Helper()
	return update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

func expectView(t *testing.T, m model, parts ...string) {
	t.Helper()
	view := m.View()
	for _, part := range parts {
		if !strings.Contains(view, part) {
			t.Errorf("missing %q in %s", part, view)
		}
	}
}

func TestSearchToDetailsAndBack(t *testing.T) {
	testenv.NewHub(t)
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 120, Height: 26})
	expectView(t, m, "searching Hugging Face")
	update(t, &m, searchMsg{err: errors.New("offline")})
	expectView(t, m, "offline")
	update(t, &m, searchMsg{})
	expectView(t, m, "no results")
	update(t, &m, searchMsg{res: []engine.HFModel{{ID: "org/one"}, {ID: testenv.Dotted}}})
	update(t, &m, tea.KeyMsg{Type: tea.KeyDown})
	press(t, &m, "j")
	press(t, &m, "j")
	expectView(t, m, "▸ "+testenv.Dotted)
	update(t, &m, tea.KeyMsg{Type: tea.KeyEnter})
	expectView(t, m, testenv.Dotted, "loading")
	update(t, &m, detailMsg{id: "org/one", err: errors.New("stale")})
	expectView(t, m, "loading")
	m.ram = 100
	info := &engine.HFDetail{Gated: "auto", Siblings: []engine.HFSibling{{Size: 70}}}
	update(t, &m, detailMsg{id: testenv.Dotted, info: info, arch: engine.ArchInfo{ModelType: "qwen", Bits: 4}})
	expectView(t, m, "hf auth login", "4-bit", "tight", "checking", "not downloaded")
	update(t, &m, supportMsg{modelType: "qwen", s: engine.Support{Known: true, OK: true, Msg: "compatible"}})
	expectView(t, m, "compatible")
	update(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	expectView(t, m, "▸ "+testenv.Dotted)
	press(t, &m, "m")
	expectView(t, m, "all repos", "searching")
}

func TestLocalNavigationAndDeleteGuards(t *testing.T) {
	testenv.WithPlist(t, testenv.Plist)
	testenv.WithOpenCode(t, "")
	h := testenv.NewHub(t)
	h.Repo(testenv.Dotted, map[string]string{"config.json": "{}", "model.safetensors": "123"})
	h.Repo("org/partial", map[string]string{"config.json": "{}"})
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 100, Height: 24})
	update(t, &m, tea.KeyMsg{Type: tea.KeyTab})
	expectView(t, m, "no models downloaded")
	update(t, &m, loadLocal()())
	expectView(t, m, "server default", "partial")
	cmd := press(t, &m, "x")
	if cmd == nil || m.confirm != nil {
		t.Fatal("the server default should be blocked before confirmation")
	}
	update(t, &m, cmd())
	expectView(t, m, "Set another server default")
	press(t, &m, "j")
	press(t, &m, "x")
	expectView(t, m, "Delete org/partial", "[y/N]")
	press(t, &m, "n")
	if _, exists := engine.IsLocal("org/partial"); m.confirm != nil || !exists {
		t.Fatal("declining a deletion must keep the repo")
	}
	m.dl = &engine.Download{ID: "org/partial", Total: 100}
	update(t, &m, tickMsg{d: m.dl, done: 50, speed: 5})
	update(t, &m, tickMsg{d: &engine.Download{}, done: 80})
	expectView(t, m, "50 B / 100 B", "5 B/s")
	cmd = press(t, &m, "x")
	update(t, &m, cmd())
	expectView(t, m, "Stop the download first")
	press(t, &m, "q")
	expectView(t, m, "Stop it and quit?")
	press(t, &m, "n")
	press(t, &m, "c")
	expectView(t, m, "Stop downloading")
	update(t, &m, tea.KeyMsg{Type: tea.KeyEsc})
	update(t, &m, dlDoneMsg{id: "org/partial", cancelled: true})
	expectView(t, m, "Partial files kept")
	update(t, &m, localMsg{})
	if m.lcursor != 0 || m.dl != nil {
		t.Fatal("cursor or download state survived refresh")
	}
}

func TestDownloadRegistersAndUnregisters(t *testing.T) {
	testenv.WithPlist(t, "")
	testenv.WithOpenCode(t, "")
	h := testenv.NewHub(t)
	h.Repo(testenv.Dotted, map[string]string{"config.json": "{}", "model.safetensors": "123"})
	m := newModel()
	reload := update(t, &m, dlDoneMsg{id: testenv.Dotted})
	update(t, &m, reload())
	if !m.registered[testenv.Dotted] || m.statusErr {
		t.Fatal(m.status)
	}
	update(t, &m, removeCmd(testenv.Dotted)())
	if _, downloaded := engine.IsLocal(testenv.Dotted); m.statusErr || engine.Registered()[testenv.Dotted] || !downloaded {
		t.Fatal(m.status)
	}
	update(t, &m, addCmd("org/missing")())
	if !m.statusErr || !strings.Contains(m.status, "not fully downloaded") {
		t.Fatal(m.status)
	}
}

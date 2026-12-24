package cli

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mlxpress/internal/engine"
	"mlxpress/internal/testenv"
)

func TestWindowReservesDownloadSpace(t *testing.T) {
	testenv.NewHub(t)
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 90, Height: 22})
	if m.bar.Width != 30 || m.input.Width != 60 || m.listHeight() != 12 {
		t.Fatalf("bar=%d input=%d rows=%d", m.bar.Width, m.input.Width, m.listHeight())
	}

	m.dl = &engine.Download{ID: "org/model", Total: 200}
	m.dlBytes, m.dlSpeed = 50, 5
	if got := m.listHeight(); got != 10 {
		t.Fatalf("download should leave 10 rows, got %d", got)
	}
	expectView(t, m, m.bar.ViewAs(0.25), "ETA 0m30s")
	update(t, &m, tea.KeyMsg{Type: tea.KeyDown})
	expectView(t, m, "c stop download")
	m.dl.Total = 0
	expectView(t, m, m.bar.ViewAs(0), "ETA --")
	m.dl = nil
	m.status = strings.Repeat("z", 100)
	expectView(t, m, strings.Repeat("z", 88)+"…")
	if strings.Contains(m.help(), "stop download") {
		t.Fatal("stop shortcut shown without a download")
	}
}

func TestSelectedTabFollowsDetailOrigin(t *testing.T) {
	testenv.NewHub(t)
	// Make the selected tab observable on a terminal without color.
	original := sTabOn
	t.Cleanup(func() { sTabOn = original })
	sTabOn = original.Transform(func(label string) string { return "[" + label + "]" })
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 100, Height: 26})
	expectView(t, m, "[1 Search HF]")
	update(t, &m, tea.KeyMsg{Type: tea.KeyDown})
	if press(t, &m, "l") != nil {
		t.Fatal("should ignore detail requests without results")
	}
	update(t, &m, searchMsg{res: []engine.HFModel{{ID: "org/chat"}}})
	press(t, &m, "l")
	expectView(t, m, "[1 Search HF]", "loading")
	press(t, &m, "h")
	press(t, &m, "2")
	update(t, &m, localMsg{models: []engine.LocalModel{{ID: "org/chat"}, {ID: "org/other"}}})
	press(t, &m, "j")
	expectView(t, m, "▸ org/other")
	press(t, &m, "k")
	expectView(t, m, "[2 Local models]", "▸ org/chat")
	press(t, &m, "l")
	expectView(t, m, "[2 Local models]", "loading")
}

func TestSearchAndLocalColumns(t *testing.T) {
	testenv.NewHub(t)
	const id = "org/long-model-identifier-123456789"
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 70, Height: 22})
	update(t, &m, searchMsg{res: []engine.HFModel{{ID: id, Downloads: 123}, {ID: "org/other"}}})
	if strings.Contains(m.viewSearch(), "▸") {
		t.Fatal("search field focus should hide row selection")
	}
	update(t, &m, tea.KeyMsg{Type: tea.KeyDown})
	expectView(t, m, "▸ "+id[:25]+"…  123", "  org/other")
	update(t, &m, tea.WindowSizeMsg{Width: 120, Height: 22})
	expectView(t, m, id+"    123", "  repo"+strings.Repeat(" ", len(id)-2)+"downloads")
	press(t, &m, "2")
	update(t, &m, localMsg{models: []engine.LocalModel{{ID: id, Size: 500}}, reg: map[string]bool{id: true}, def: id})
	expectView(t, m, "▸ "+id+"    500 B", "OpenCode ✓", "★ server default")
	update(t, &m, tea.WindowSizeMsg{Width: 74, Height: 22})
	expectView(t, m, id[:23]+"…  500 B")
}

func TestDetailMemoryAndSupport(t *testing.T) {
	testenv.NewHub(t)
	m := newModel()
	update(t, &m, tea.WindowSizeMsg{Width: 100, Height: 26})
	m.ram = 100
	m.scr = scrDetail
	m.serverDef = "org/chat"
	m.det = &detailState{id: m.serverDef}
	m.support["chat"] = engine.Support{Known: true, OK: true, Msg: "cached support"}
	info := &engine.HFDetail{Siblings: []engine.HFSibling{{Size: 40}}}
	if cmd := update(t, &m, detailMsg{id: m.serverDef, info: info, arch: engine.ArchInfo{ModelType: "chat"}}); cmd != nil {
		t.Fatal("cached architecture triggered another support probe")
	}
	update(t, &m, supportMsg{modelType: "unrelated", s: engine.Support{Msg: "stale"}})
	expectView(t, m, "cached support", "40 B of 100 B RAM (40%)", "★ default model")
	m.ram = 0
	if strings.Contains(m.viewDetail(), "weights ≈") {
		t.Fatal("estimated fit without RAM size")
	}
	m.ram = 100
	m.det.info = &engine.HFDetail{}
	if strings.Contains(m.viewDetail(), "weights ≈") {
		t.Fatal("estimated fit without model size")
	}
	m.det.id = "org/other"
	if strings.Contains(m.viewDetail(), "★ default model") {
		t.Fatal("wrong default model")
	}
}

package engine

import (
	"os"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"mlxpress/internal/testenv"
)

func TestOcAddCreatesProviderInMissingFile(t *testing.T) {
	p := testenv.WithOpenCode(t, "")
	added, err := ocAdd(testenv.Dotted, ocModel{Name: "Qwen", ToolCall: true, Limit: ocLimit{Context: 4096, Output: 512}})
	if err != nil || !added {
		t.Fatalf("ocAdd = %v, %v", added, err)
	}
	b := testenv.ReadFile(t, p)
	if got := gjson.Get(b, "provider.mlx.options.baseURL").String(); got != ocBaseURL {
		t.Errorf("baseURL = %q", got)
	}
	if got := gjson.Get(b, "provider.mlx.npm").String(); got != "@ai-sdk/openai-compatible" {
		t.Errorf("npm = %q", got)
	}
	m := gjson.Get(b, "provider.mlx.models."+esc(testenv.Dotted))
	if !m.Exists() {
		t.Fatalf("model missing; dots in the id must not be read as a path:\n%s", b)
	}
	if m.Get("limit.context").Int() != 4096 || !m.Get("tool_call").Bool() {
		t.Errorf("model = %s", m.Raw)
	}
	if _, err := os.Stat(p + ".bak"); !os.IsNotExist(err) {
		t.Errorf("no backup expected for a new file, stat err = %v", err)
	}
	if !Registered()[testenv.Dotted] {
		t.Errorf("Registered missing %s", testenv.Dotted)
	}
}

func TestOcAddKeepsOtherConfigAndBacksUp(t *testing.T) {
	orig := `{"$schema":"https://opencode.ai/config.json","theme":"x","provider":{"other":{"name":"o"},"mlx":{"name":"keep me","models":{"a/b":{"name":"b"}}}}}`
	p := testenv.WithOpenCode(t, orig)
	added, err := ocAdd("c/d", ocModel{Name: "d"})
	if err != nil || !added {
		t.Fatalf("ocAdd = %v, %v", added, err)
	}
	b := testenv.ReadFile(t, p)
	for path, want := range map[string]string{
		"theme":                        "x",
		"provider.other.name":          "o",
		"provider.mlx.name":            "keep me",
		"provider.mlx.models.a/b.name": "b",
		"provider.mlx.models.c/d.name": "d",
	} {
		if got := gjson.Get(b, path).String(); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if got := testenv.ReadFile(t, p+".bak"); got != orig {
		t.Errorf("backup = %q, want the original file", got)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind")
	}
	if !strings.Contains(b, "\n  ") {
		t.Errorf("output is not pretty-printed with two spaces:\n%s", b)
	}
}

func TestOcAddExistingIsNoop(t *testing.T) {
	orig := `{"provider":{"mlx":{"models":{"a/b":{"name":"old"}}}}}`
	p := testenv.WithOpenCode(t, orig)
	added, err := ocAdd("a/b", ocModel{Name: "new"})
	if err != nil || added {
		t.Fatalf("ocAdd = %v, %v; want false, nil", added, err)
	}
	if got := testenv.ReadFile(t, p); got != orig {
		t.Errorf("file rewritten: %s", got)
	}
}

func TestOcRemove(t *testing.T) {
	p := testenv.WithOpenCode(t, `{"provider":{"mlx":{"models":{"a/b.c":{"name":"x"},"keep/me":{"name":"y"}}}}}`)
	removed, err := Unregister("a/b.c")
	if err != nil || !removed {
		t.Fatalf("Unregister = %v, %v", removed, err)
	}
	reg := Registered()
	if reg["a/b.c"] || !reg["keep/me"] || len(reg) != 1 {
		t.Errorf("registered after remove = %v", reg)
	}
	removed, err = Unregister("a/b.c")
	if err != nil || removed {
		t.Errorf("second Unregister = %v, %v; want false, nil", removed, err)
	}
	_ = p
}

func TestOcRejectsJSONC(t *testing.T) {
	p := testenv.WithOpenCode(t, "{\n  // comment\n  \"theme\": \"x\"\n}")
	if _, err := ocAdd("a/b", ocModel{}); err == nil || !strings.Contains(err.Error(), "not plain JSON") {
		t.Errorf("ocAdd on JSONC err = %v", err)
	}
	if _, err := Unregister("a/b"); err == nil {
		t.Errorf("Unregister on JSONC should fail")
	}
	if got := len(Registered()); got != 0 {
		t.Errorf("Registered on JSONC = %d entries", got)
	}
	if !strings.Contains(testenv.ReadFile(t, p), "// comment") {
		t.Errorf("JSONC file was modified")
	}
}

func TestEscSpecialChars(t *testing.T) {
	cases := map[string]string{
		"a/b":     "a/b",
		"a.b":     `a\.b`,
		`a\b`:     `a\\b`,
		"a*b?c":   `a\*b\?c`,
		"a|b#c@d": `a\|b\#c\@d`,
	}
	for in, want := range cases {
		if got := esc(in); got != want {
			t.Errorf("esc(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOcPathDefault(t *testing.T) {
	t.Setenv("MLXPRESS_OPENCODE_CONFIG", "")
	t.Setenv("HOME", "/h")
	if got := ocPath(); got != "/h/.config/opencode/opencode.json" {
		t.Errorf("ocPath = %q", got)
	}
}

func TestEsc(t *testing.T) {
	if got := esc("mlx-community/Qwen3.6-35B"); got != `mlx-community/Qwen3\.6-35B` {
		t.Fatal(got)
	}
}

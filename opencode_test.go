package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// withOpenCode points the engine at a temporary opencode.json.
func withOpenCode(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "opencode", "opencode.json")
	t.Setenv("MLXPRESS_OPENCODE_CONFIG", p)
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const dotted = "mlx-community/Qwen3.6-35B-A3B-4bit"

func TestOcAddCreatesProviderInMissingFile(t *testing.T) {
	p := withOpenCode(t, "")
	added, err := ocAdd(dotted, ocModel{Name: "Qwen", ToolCall: true, Limit: ocLimit{Context: 4096, Output: 512}})
	if err != nil || !added {
		t.Fatalf("ocAdd = %v, %v", added, err)
	}
	b := readFile(t, p)
	if got := gjson.Get(b, "provider.mlx.options.baseURL").String(); got != ocBaseURL {
		t.Errorf("baseURL = %q", got)
	}
	if got := gjson.Get(b, "provider.mlx.npm").String(); got != "@ai-sdk/openai-compatible" {
		t.Errorf("npm = %q", got)
	}
	m := gjson.Get(b, "provider.mlx.models."+esc(dotted))
	if !m.Exists() {
		t.Fatalf("model missing; dots in the id must not be read as a path:\n%s", b)
	}
	if m.Get("limit.context").Int() != 4096 || !m.Get("tool_call").Bool() {
		t.Errorf("model = %s", m.Raw)
	}
	if _, err := os.Stat(p + ".bak"); !os.IsNotExist(err) {
		t.Errorf("no backup expected for a new file, stat err = %v", err)
	}
	if !ocRegistered()[dotted] {
		t.Errorf("ocRegistered missing %s", dotted)
	}
}

func TestOcAddKeepsOtherConfigAndBacksUp(t *testing.T) {
	orig := `{"$schema":"https://opencode.ai/config.json","theme":"x","provider":{"other":{"name":"o"},"mlx":{"name":"keep me","models":{"a/b":{"name":"b"}}}}}`
	p := withOpenCode(t, orig)
	added, err := ocAdd("c/d", ocModel{Name: "d"})
	if err != nil || !added {
		t.Fatalf("ocAdd = %v, %v", added, err)
	}
	b := readFile(t, p)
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
	if got := readFile(t, p+".bak"); got != orig {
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
	p := withOpenCode(t, orig)
	added, err := ocAdd("a/b", ocModel{Name: "new"})
	if err != nil || added {
		t.Fatalf("ocAdd = %v, %v; want false, nil", added, err)
	}
	if got := readFile(t, p); got != orig {
		t.Errorf("file rewritten: %s", got)
	}
}

func TestOcRemove(t *testing.T) {
	p := withOpenCode(t, `{"provider":{"mlx":{"models":{"a/b.c":{"name":"x"},"keep/me":{"name":"y"}}}}}`)
	removed, err := ocRemove("a/b.c")
	if err != nil || !removed {
		t.Fatalf("ocRemove = %v, %v", removed, err)
	}
	reg := ocRegistered()
	if reg["a/b.c"] || !reg["keep/me"] || len(reg) != 1 {
		t.Errorf("registered after remove = %v", reg)
	}
	removed, err = ocRemove("a/b.c")
	if err != nil || removed {
		t.Errorf("second ocRemove = %v, %v; want false, nil", removed, err)
	}
	_ = p
}

func TestOcRejectsJSONC(t *testing.T) {
	p := withOpenCode(t, "{\n  // comment\n  \"theme\": \"x\"\n}")
	if _, err := ocAdd("a/b", ocModel{}); err == nil || !strings.Contains(err.Error(), "not plain JSON") {
		t.Errorf("ocAdd on JSONC err = %v", err)
	}
	if _, err := ocRemove("a/b"); err == nil {
		t.Errorf("ocRemove on JSONC should fail")
	}
	if got := len(ocRegistered()); got != 0 {
		t.Errorf("ocRegistered on JSONC = %d entries", got)
	}
	if !strings.Contains(readFile(t, p), "// comment") {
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

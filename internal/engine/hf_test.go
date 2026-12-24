package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestIsGated(t *testing.T) {
	cases := []struct {
		in   any
		want bool
	}{
		{nil, false},
		{false, false},
		{true, true},
		{"", false},
		{"false", false},
		{"auto", true},
		{"manual", true},
		{1.0, false},
	}
	for _, c := range cases {
		if got := IsGated(c.in); got != c.want {
			t.Errorf("IsGated(%#v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTotalSize(t *testing.T) {
	d := HFDetail{Siblings: []HFSibling{{Size: 10}, {Size: 0}, {Size: 32}}}
	if got := d.TotalSize(); got != 42 {
		t.Errorf("TotalSize = %d, want 42", got)
	}
	if got := (&HFDetail{}).TotalSize(); got != 0 {
		t.Errorf("empty TotalSize = %d", got)
	}
}

func cfg(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestArchFromConfig(t *testing.T) {
	cases := []struct {
		name string
		cfg  string
		want ArchInfo
	}{
		{"nil", `null`, ArchInfo{}},
		{"plain", `{"model_type":"qwen3","max_position_embeddings":40960,"quantization":{"bits":4}}`,
			ArchInfo{ModelType: "qwen3", Context: 40960, Bits: 4}},
		{"quantization_config", `{"model_type":"llama","quantization_config":{"bits":8}}`,
			ArchInfo{ModelType: "llama", Bits: 8}},
		{"first quantization key wins", `{"quantization":{"bits":4},"quantization_config":{"bits":8}}`,
			ArchInfo{Bits: 4}},
		{"multimodal text_config fallback", `{"model_type":"","text_config":{"model_type":"qwen3_moe","max_position_embeddings":262144}}`,
			ArchInfo{ModelType: "qwen3_moe", Context: 262144}},
		{"top level beats text_config", `{"model_type":"gemma3","max_position_embeddings":8192,"text_config":{"model_type":"gemma3_text","max_position_embeddings":131072}}`,
			ArchInfo{ModelType: "gemma3", Context: 8192}},
		{"wrong types ignored", `{"model_type":7,"max_position_embeddings":"big"}`, ArchInfo{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ArchFromConfig(cfg(t, c.cfg)); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTokenPrecedence(t *testing.T) {
	t.Setenv("HF_HOME", t.TempDir())
	t.Setenv("HF_TOKEN", "fixture")
	if err := os.WriteFile(filepath.Join(hfHome(), "token"), []byte(" file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hfToken() != "fixture" {
		t.Fatal("environment token must take precedence")
	}
	t.Setenv("HF_TOKEN", "")
	if hfToken() != "file-token" {
		t.Fatal("missing trimmed file token")
	}
}

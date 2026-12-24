package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/pretty"
	"github.com/tidwall/sjson"
)

const (
	ocProvider = "mlx"
	ocBaseURL  = "http://127.0.0.1:8090/v1"
	MaxContext = 131072 // cap: KV cache for 1M tokens will not fit in RAM
	outputCap  = 16384
)

func ocPath() string {
	if p := os.Getenv("MLXPRESS_OPENCODE_CONFIG"); p != "" {
		return p
	}
	return filepath.Join(home(), ".config", "opencode", "opencode.json")
}

// esc escapes a key for gjson/sjson paths.
func esc(k string) string {
	r := strings.NewReplacer(`\`, `\\`, ".", `\.`, "*", `\*`, "?", `\?`, "|", `\|`, "#", `\#`, "@", `\@`)
	return r.Replace(k)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func ocRead() ([]byte, error) {
	b, err := os.ReadFile(ocPath())
	if os.IsNotExist(err) {
		return []byte(`{"$schema": "https://opencode.ai/config.json"}`), nil
	}
	if err != nil {
		return nil, err
	}
	if !gjson.ValidBytes(b) {
		return nil, fmt.Errorf("%s is not plain JSON (comments?); edit it by hand", ocPath())
	}
	return b, nil
}

func ocWrite(b []byte) error {
	b = pretty.PrettyOptions(b, &pretty.Options{Indent: "  ", Width: 1})
	p := ocPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if old, err := os.ReadFile(p); err == nil {
		_ = os.WriteFile(p+".bak", old, 0o644)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func ocModelsPath() string { return "provider." + ocProvider + ".models" }

// Registered returns the set of model ids configured under the mlx provider.
func Registered() map[string]bool {
	out := map[string]bool{}
	b, err := ocRead()
	if err != nil {
		return out
	}
	gjson.GetBytes(b, ocModelsPath()).ForEach(func(k, _ gjson.Result) bool {
		out[k.String()] = true
		return true
	})
	return out
}

type ocLimit struct {
	Context int `json:"context"`
	Output  int `json:"output"`
}

type ocModel struct {
	Name      string  `json:"name"`
	ToolCall  bool    `json:"tool_call"`
	Reasoning bool    `json:"reasoning"`
	Limit     ocLimit `json:"limit"`
}

type ocProviderCfg struct {
	NPM     string            `json:"npm"`
	Name    string            `json:"name"`
	Options map[string]string `json:"options"`
	Models  map[string]any    `json:"models"`
}

// ocAdd registers a model; returns false if it was already present.
func ocAdd(id string, m ocModel) (bool, error) {
	b, err := ocRead()
	if err != nil {
		return false, err
	}
	if !gjson.GetBytes(b, "provider."+ocProvider).Exists() {
		raw, _ := json.Marshal(ocProviderCfg{
			NPM:     "@ai-sdk/openai-compatible",
			Name:    "MLX-LM (local)",
			Options: map[string]string{"baseURL": ocBaseURL},
			Models:  map[string]any{},
		})
		if b, err = sjson.SetRawBytes(b, "provider."+ocProvider, raw); err != nil {
			return false, err
		}
	}
	key := ocModelsPath() + "." + esc(id)
	if gjson.GetBytes(b, key).Exists() {
		return false, nil
	}
	raw, _ := json.Marshal(m)
	if b, err = sjson.SetRawBytes(b, key, raw); err != nil {
		return false, err
	}
	return true, ocWrite(b)
}

// Unregister unregisters a model; returns false if it was not present.
func Unregister(id string) (bool, error) {
	b, err := ocRead()
	if err != nil {
		return false, err
	}
	key := ocModelsPath() + "." + esc(id)
	if !gjson.GetBytes(b, key).Exists() {
		return false, nil
	}
	if b, err = sjson.DeleteBytes(b, key); err != nil {
		return false, err
	}
	return true, ocWrite(b)
}

// RegisterLocal adds a downloaded model to OpenCode using its local config.
func RegisterLocal(id string) (string, error) {
	lm, ok := IsLocal(id)
	if !ok || lm.Partial {
		return "", fmt.Errorf("%s is not fully downloaded", id)
	}
	arch := ArchFromConfig(LocalConfig(id))
	ctx := arch.Context
	if ctx <= 0 {
		ctx = 32768
	}
	if ctx > MaxContext {
		ctx = MaxContext
	}
	short := id[strings.LastIndex(id, "/")+1:]
	added, err := ocAdd(id, ocModel{
		Name:      short + " (MLX, local)",
		ToolCall:  true,
		Reasoning: localReasoning(id),
		Limit:     ocLimit{Context: ctx, Output: outputCap},
	})
	if err != nil {
		return "", err
	}
	msg := "Added " + id + " to OpenCode (restart OpenCode to see it)"
	if !added {
		msg = id + " is already in OpenCode"
	}
	if s := CheckSupport(arch.ModelType); s.Known && !s.OK {
		msg += " ⚠ " + s.Msg
	}
	return msg, nil
}

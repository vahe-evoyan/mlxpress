package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const HFBase = "https://huggingface.co"

var httpClient = &http.Client{Timeout: 30 * time.Second}

// HFModel is one row of the Hugging Face model search API.
type HFModel struct {
	ID           string `json:"id"`
	Downloads    int    `json:"downloads"`
	Likes        int    `json:"likes"`
	LastModified string `json:"lastModified"`
	Gated        any    `json:"gated"`
	PipelineTag  string `json:"pipeline_tag"`
}

// chatPipelines are the Hugging Face tasks a chat/coding client can use.
var chatPipelines = map[string]bool{"": true, "text-generation": true, "image-text-to-text": true, "any-to-any": true}

type HFSibling struct {
	RFilename string `json:"rfilename"`
	Size      int64  `json:"size"`
}

// HFDetail is the per-repo info (with blob sizes).
type HFDetail struct {
	ID           string      `json:"id"`
	Sha          string      `json:"sha"`
	LastModified string      `json:"lastModified"`
	Gated        any         `json:"gated"`
	Siblings     []HFSibling `json:"siblings"`
}

func (d *HFDetail) TotalSize() int64 {
	var t int64
	for _, s := range d.Siblings {
		t += s.Size
	}
	return t
}

func IsGated(g any) bool {
	switch v := g.(type) {
	case bool:
		return v
	case string:
		return v != "" && v != "false"
	}
	return false
}

func hfToken() string {
	if t := os.Getenv("HF_TOKEN"); t != "" {
		return t
	}
	if b, err := os.ReadFile(filepath.Join(hfHome(), "token")); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ""
}

func hfGet(path string, v any) error {
	req, err := http.NewRequest("GET", HFBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mlxpress/0.1")
	if t := hfToken(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func SearchModels(q string, mlxOnly bool) ([]HFModel, error) {
	v := url.Values{}
	if q != "" {
		v.Set("search", q)
	}
	v.Set("sort", "downloads")
	v.Set("direction", "-1")
	v.Set("limit", "120")
	if mlxOnly {
		v.Set("filter", "mlx")
	}
	for _, e := range []string{"downloads", "likes", "lastModified", "gated", "pipeline_tag"} {
		v.Add("expand[]", e)
	}
	var all []HFModel
	if err := hfGet("/api/models?"+v.Encode(), &all); err != nil {
		return nil, err
	}
	// drop speech, image-generation, embedding… models: OpenCode can't use them
	out := all[:0]
	for _, m := range all {
		if chatPipelines[m.PipelineTag] && len(out) < 60 {
			out = append(out, m)
		}
	}
	return out, nil
}

func ModelDetail(id string) (*HFDetail, error) {
	var d HFDetail
	if err := hfGet("/api/models/"+id+"?blobs=true", &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func RemoteConfig(id string) (map[string]any, error) {
	var c map[string]any
	err := hfGet("/"+id+"/resolve/main/config.json", &c)
	return c, err
}

// ArchInfo is what we care about from a model's config.json.
type ArchInfo struct {
	ModelType string
	Context   int
	Bits      int
}

func num(v any) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

func ArchFromConfig(c map[string]any) ArchInfo {
	var a ArchInfo
	if c == nil {
		return a
	}
	a.ModelType, _ = c["model_type"].(string)
	a.Context = num(c["max_position_embeddings"])
	if tc, ok := c["text_config"].(map[string]any); ok {
		if a.Context == 0 {
			a.Context = num(tc["max_position_embeddings"])
		}
		if a.ModelType == "" {
			a.ModelType, _ = tc["model_type"].(string)
		}
	}
	for _, k := range []string{"quantization", "quantization_config"} {
		if q, ok := c[k].(map[string]any); ok && a.Bits == 0 {
			a.Bits = num(q["bits"])
		}
	}
	return a
}

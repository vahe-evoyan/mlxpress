package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// fakeHub is a throwaway Hugging Face cache in the layout `hf download` writes:
// hub/models--org--name/{blobs,refs/main,snapshots/<sha>/...}.
type fakeHub struct {
	t   *testing.T
	dir string
}

func newHub(t *testing.T) *fakeHub {
	t.Helper()
	d := t.TempDir()
	t.Setenv("HF_HUB_CACHE", d)
	t.Setenv("MLXPRESS_PYTHON", filepath.Join(d, "no-python")) // checkSupport: unknown
	return &fakeHub{t, d}
}

func (h *fakeHub) write(p, s string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// repo creates a repo whose snapshot holds files; each file is a blob symlink.
func (h *fakeHub) repo(id string, files map[string]string) string {
	h.t.Helper()
	base := repoDir(id)
	h.write(filepath.Join(base, "refs", "main"), "abc123\n")
	snap := filepath.Join(base, "snapshots", "abc123")
	for name, content := range files {
		blob := filepath.Join(base, "blobs", "sha-"+strings.ReplaceAll(name, "/", "_"))
		h.write(blob, content)
		link := filepath.Join(snap, name)
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.Symlink(blob, link); err != nil {
			h.t.Fatal(err)
		}
	}
	return base
}

func TestScanLocalEmptyAndMissing(t *testing.T) {
	t.Setenv("HF_HUB_CACHE", filepath.Join(t.TempDir(), "nope"))
	got, err := scanLocal()
	if err != nil || got != nil {
		t.Errorf("missing hub = %v, %v", got, err)
	}
}

func TestScanLocalCompleteAndPartial(t *testing.T) {
	h := newHub(t)
	h.repo("org/Zeta", map[string]string{"config.json": `{}`, "model.safetensors": "1234"})
	h.repo("org/alpha", map[string]string{
		"config.json":                  `{"model_type":"qwen3"}`,
		"model.safetensors.index.json": `{"weight_map":{"a":"model-1.safetensors","b":"model-2.safetensors"}}`,
		"model-1.safetensors":          "12",
	})
	// an in-flight download
	h.write(filepath.Join(repoDir("org/beta"), "blobs", "x.incomplete"), "123")
	// not a model repo
	h.write(filepath.Join(h.dir, "datasets--org--d", "x"), "")
	h.write(filepath.Join(h.dir, ".locks", "x"), "")

	got, err := scanLocal()
	if err != nil {
		t.Fatal(err)
	}
	want := []LocalModel{
		{ID: "org/alpha", Size: int64(len(`{"model_type":"qwen3"}`) + len(`{"weight_map":{"a":"model-1.safetensors","b":"model-2.safetensors"}}`) + 2), Partial: true},
		{ID: "org/beta", Size: 3, Partial: true},
		{ID: "org/Zeta", Size: 6, Partial: false},
	}
	if len(got) != len(want) {
		t.Fatalf("scanLocal = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSnapshotCompleteShardedIndex(t *testing.T) {
	h := newHub(t)
	h.repo("org/m", map[string]string{
		"config.json":                  `{}`,
		"model.safetensors.index.json": `{"weight_map":{"a":"model-1.safetensors","b":"model-1.safetensors","c":"model-2.safetensors"}}`,
		"model-1.safetensors":          "1",
		"model-2.safetensors":          "2",
	})
	if !snapshotComplete("org/m") {
		t.Error("complete sharded repo reported incomplete")
	}
	if snapshotComplete("org/missing") {
		t.Error("missing repo reported complete")
	}
}

func TestSnapshotDirWithoutRef(t *testing.T) {
	h := newHub(t)
	h.write(filepath.Join(repoDir("org/m"), "snapshots", "deadbeef", "config.json"), "{}")
	if got := snapshotDir("org/m"); filepath.Base(got) != "deadbeef" {
		t.Errorf("snapshotDir = %q", got)
	}
	if got := snapshotDir("org/none"); got != "" {
		t.Errorf("snapshotDir(none) = %q", got)
	}
}

func TestLocalReasoning(t *testing.T) {
	h := newHub(t)
	h.repo("org/think", map[string]string{"chat_template.jinja": "{% if enable_thinking %}..."})
	h.repo("org/tok", map[string]string{"tokenizer_config.json": `{"chat_template":"<think>{{x}}</think>"}`})
	h.repo("org/plain", map[string]string{
		"tokenizer_config.json": `{"chat_template":"{{x}}","added_tokens_decoder":{"1":{"content":"<think>"}}}`,
	})
	for id, want := range map[string]bool{"org/think": true, "org/tok": true, "org/plain": false, "org/none": false} {
		if got := localReasoning(id); got != want {
			t.Errorf("localReasoning(%s) = %v, want %v", id, got, want)
		}
	}
}

func TestDeleteModelKeepsSharedBlobs(t *testing.T) {
	withPlist(t, "")
	h := newHub(t)
	shared := filepath.Join(h.dir, "blobs")
	h.write(filepath.Join(shared, "only-a"), "a")
	h.write(filepath.Join(shared, "both"), "ab")
	link := func(id, blob string) {
		dir := filepath.Join(repoDir(id), "blobs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(shared, blob), filepath.Join(dir, blob)); err != nil {
			t.Fatal(err)
		}
	}
	link("org/a", "only-a")
	link("org/a", "both")
	link("org/b", "both")
	outside := filepath.Join(t.TempDir(), "outside")
	h.write(outside, "x")
	if err := os.Symlink(outside, filepath.Join(repoDir("org/a"), "blobs", "outside")); err != nil {
		t.Fatal(err)
	}

	if err := deleteModel("org/a"); err != nil {
		t.Fatal(err)
	}
	if fileExists(repoDir("org/a")) {
		t.Error("repo dir still exists")
	}
	if fileExists(filepath.Join(shared, "only-a")) {
		t.Error("unshared blob not removed")
	}
	if !fileExists(filepath.Join(shared, "both")) {
		t.Error("blob still used by org/b was removed")
	}
	if !fileExists(outside) {
		t.Error("file outside hub/blobs was removed")
	}
}

func TestRegisterLocal(t *testing.T) {
	h := newHub(t)
	p := withOpenCode(t, "")
	h.repo("org/Big-Model", map[string]string{
		"config.json":         `{"model_type":"qwen3","max_position_embeddings":1048576}`,
		"chat_template.jinja": "<think>",
		"model.safetensors":   "w",
	})
	h.repo("org/small", map[string]string{"config.json": `{}`, "model.safetensors": "w"})
	h.write(filepath.Join(repoDir("org/partial"), "blobs", "x.incomplete"), "")

	msg, err := registerLocal("org/Big-Model")
	if err != nil || !strings.HasPrefix(msg, "Added org/Big-Model") {
		t.Fatalf("registerLocal = %q, %v", msg, err)
	}
	m := gjson.Get(readFile(t, p), "provider.mlx.models.org/Big-Model")
	if m.Get("name").String() != "Big-Model (MLX, local)" || m.Get("limit.context").Int() != maxContext ||
		m.Get("limit.output").Int() != outputCap || !m.Get("reasoning").Bool() || !m.Get("tool_call").Bool() {
		t.Errorf("registered = %s", m.Raw)
	}

	if msg, _ := registerLocal("org/Big-Model"); !strings.Contains(msg, "already in OpenCode") {
		t.Errorf("second register = %q", msg)
	}
	if _, err := registerLocal("org/small"); err != nil {
		t.Fatal(err)
	}
	s := gjson.Get(readFile(t, p), "provider.mlx.models.org/small")
	if s.Get("limit.context").Int() != 32768 || s.Get("reasoning").Bool() {
		t.Errorf("default context / reasoning wrong: %s", s.Raw)
	}
	for _, id := range []string{"org/partial", "org/absent"} {
		if _, err := registerLocal(id); err == nil {
			t.Errorf("registerLocal(%s) should fail", id)
		}
	}
}

func TestSnapshotRequiresUsableWeights(t *testing.T) {
	for _, tc := range []struct {
		name       string
		index      string
		brokenLink bool
	}{
		{name: "empty index", index: `{"weight_map":{}}`},
		{name: "invalid index with one shard", index: `{"weight_map":`},
		{name: "broken single file", brokenLink: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHub(t)
			const id = "org/incomplete"
			files := map[string]string{"config.json": "{}", "model.safetensors": "weight"}
			if tc.index != "" {
				files["model.safetensors.index.json"] = tc.index
			}
			base := h.repo(id, files)
			if tc.brokenLink {
				if err := os.Remove(filepath.Join(base, "blobs", "sha-model.safetensors")); err != nil {
					t.Fatal(err)
				}
			}
			if snapshotComplete(id) {
				t.Fatal("incomplete weights reported ready")
			}
		})
	}
}

func TestDeleteProtectsServerDefault(t *testing.T) {
	withPlist(t, testPlist)
	h := newHub(t)
	id := serverDefaultModel()
	base := h.repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weight"})
	if err := deleteModel(id); err == nil || !fileExists(base) {
		t.Fatal("the engine must preserve the server default")
	}
}

func TestResumeIgnoresOnlySupersededPartials(t *testing.T) {
	h := newHub(t)
	const id = "org/resumed"
	base := h.repo(id, map[string]string{"config.json": "{}", "model.safetensors": "1234"})
	blobs := filepath.Join(base, "blobs")
	// A cancelled Xet transfer leaves <hash>.<nonce>.incomplete even after
	// the next hf download has linked the finished blob into the repo.
	h.write(filepath.Join(blobs, "sha-model.safetensors.cdb5aee9.incomplete"), "")
	h.write(filepath.Join(blobs, "sha-model.safetensors.incomplete"), "12")
	if got := localModel(id); got.Partial || got.Size != 6 {
		t.Errorf("resumed model = %+v, want complete and 6 bytes", got)
	}
	h.write(filepath.Join(blobs, "other.12345678.incomplete"), "abc")
	if got := localModel(id); !got.Partial || got.Size != 9 {
		t.Errorf("unrelated partial = %+v, want partial and 9 bytes", got)
	}
}

func TestDeleteProtectsDefaultCacheAliases(t *testing.T) {
	withPlist(t, testPlist)
	h := newHub(t)
	id := serverDefaultModel()
	base := h.repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weight"})
	alias := strings.ReplaceAll(id, "/", "--")
	if err := deleteModel(alias); err == nil || !fileExists(base) {
		t.Fatal("an alias must not bypass default protection")
	}
}

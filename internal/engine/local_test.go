package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"mlxpress/internal/testenv"
)

func TestScanLocalEmptyAndMissing(t *testing.T) {
	t.Setenv("HF_HUB_CACHE", filepath.Join(t.TempDir(), "nope"))
	got, err := ScanLocal()
	if err != nil || got != nil {
		t.Errorf("missing hub = %v, %v", got, err)
	}
}

func TestScanLocalCompleteAndPartial(t *testing.T) {
	h := testenv.NewHub(t)
	h.Repo("org/Zeta", map[string]string{"config.json": `{}`, "model.safetensors": "1234"})
	h.Repo("org/alpha", map[string]string{
		"config.json":                  `{"model_type":"qwen3"}`,
		"model.safetensors.index.json": `{"weight_map":{"a":"model-1.safetensors","b":"model-2.safetensors"}}`,
		"model-1.safetensors":          "12",
	})
	// an in-flight download
	h.Write(filepath.Join(repoDir("org/beta"), "blobs", "x.incomplete"), "123")
	// not a model repo
	h.Write(filepath.Join(h.Dir, "datasets--org--d", "x"), "")
	h.Write(filepath.Join(h.Dir, ".locks", "x"), "")

	got, err := ScanLocal()
	if err != nil {
		t.Fatal(err)
	}
	want := []LocalModel{
		{ID: "org/alpha", Size: int64(len(`{"model_type":"qwen3"}`) + len(`{"weight_map":{"a":"model-1.safetensors","b":"model-2.safetensors"}}`) + 2), Partial: true},
		{ID: "org/beta", Size: 3, Partial: true},
		{ID: "org/Zeta", Size: 6, Partial: false},
	}
	if len(got) != len(want) {
		t.Fatalf("ScanLocal = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSnapshotCompleteShardedIndex(t *testing.T) {
	h := testenv.NewHub(t)
	h.Repo("org/m", map[string]string{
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
	h := testenv.NewHub(t)
	h.Write(filepath.Join(repoDir("org/m"), "snapshots", "deadbeef", "config.json"), "{}")
	if got := snapshotDir("org/m"); filepath.Base(got) != "deadbeef" {
		t.Errorf("snapshotDir = %q", got)
	}
	if got := snapshotDir("org/none"); got != "" {
		t.Errorf("snapshotDir(none) = %q", got)
	}
}

func TestLocalReasoning(t *testing.T) {
	h := testenv.NewHub(t)
	h.Repo("org/think", map[string]string{"chat_template.jinja": "{% if enable_thinking %}..."})
	h.Repo("org/tok", map[string]string{"tokenizer_config.json": `{"chat_template":"<think>{{x}}</think>"}`})
	h.Repo("org/plain", map[string]string{
		"tokenizer_config.json": `{"chat_template":"{{x}}","added_tokens_decoder":{"1":{"content":"<think>"}}}`,
	})
	for id, want := range map[string]bool{"org/think": true, "org/tok": true, "org/plain": false, "org/none": false} {
		if got := localReasoning(id); got != want {
			t.Errorf("localReasoning(%s) = %v, want %v", id, got, want)
		}
	}
}

func TestDeleteModelKeepsSharedBlobs(t *testing.T) {
	testenv.WithPlist(t, "")
	h := testenv.NewHub(t)
	shared := filepath.Join(h.Dir, "blobs")
	h.Write(filepath.Join(shared, "only-a"), "a")
	h.Write(filepath.Join(shared, "both"), "ab")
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
	h.Write(outside, "x")
	if err := os.Symlink(outside, filepath.Join(repoDir("org/a"), "blobs", "outside")); err != nil {
		t.Fatal(err)
	}

	if err := DeleteModel("org/a"); err != nil {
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
	h := testenv.NewHub(t)
	p := testenv.WithOpenCode(t, "")
	h.Repo("org/Big-Model", map[string]string{
		"config.json":         `{"model_type":"qwen3","max_position_embeddings":1048576}`,
		"chat_template.jinja": "<think>",
		"model.safetensors":   "w",
	})
	h.Repo("org/small", map[string]string{"config.json": `{}`, "model.safetensors": "w"})
	h.Write(filepath.Join(repoDir("org/partial"), "blobs", "x.incomplete"), "")

	msg, err := RegisterLocal("org/Big-Model")
	if err != nil || !strings.HasPrefix(msg, "Added org/Big-Model") {
		t.Fatalf("RegisterLocal = %q, %v", msg, err)
	}
	m := gjson.Get(testenv.ReadFile(t, p), "provider.mlx.models.org/Big-Model")
	if m.Get("name").String() != "Big-Model (MLX, local)" || m.Get("limit.context").Int() != MaxContext ||
		m.Get("limit.output").Int() != outputCap || !m.Get("reasoning").Bool() || !m.Get("tool_call").Bool() {
		t.Errorf("registered = %s", m.Raw)
	}

	if msg, _ := RegisterLocal("org/Big-Model"); !strings.Contains(msg, "already in OpenCode") {
		t.Errorf("second register = %q", msg)
	}
	if _, err := RegisterLocal("org/small"); err != nil {
		t.Fatal(err)
	}
	s := gjson.Get(testenv.ReadFile(t, p), "provider.mlx.models.org/small")
	if s.Get("limit.context").Int() != 32768 || s.Get("reasoning").Bool() {
		t.Errorf("default context / reasoning wrong: %s", s.Raw)
	}
	for _, id := range []string{"org/partial", "org/absent"} {
		if _, err := RegisterLocal(id); err == nil {
			t.Errorf("RegisterLocal(%s) should fail", id)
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
			h := testenv.NewHub(t)
			const id = "org/incomplete"
			files := map[string]string{"config.json": "{}", "model.safetensors": "weight"}
			if tc.index != "" {
				files["model.safetensors.index.json"] = tc.index
			}
			base := h.Repo(id, files)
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
	testenv.WithPlist(t, testenv.Plist)
	h := testenv.NewHub(t)
	id := ServerDefaultModel()
	base := h.Repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weight"})
	if err := DeleteModel(id); err == nil || !fileExists(base) {
		t.Fatal("the engine must preserve the server default")
	}
}

func TestResumeIgnoresOnlySupersededPartials(t *testing.T) {
	h := testenv.NewHub(t)
	const id = "org/resumed"
	base := h.Repo(id, map[string]string{"config.json": "{}", "model.safetensors": "1234"})
	blobs := filepath.Join(base, "blobs")
	// A cancelled Xet transfer leaves <hash>.<nonce>.incomplete even after
	// the next hf download has linked the finished blob into the repo.
	h.Write(filepath.Join(blobs, "sha-model.safetensors.cdb5aee9.incomplete"), "")
	h.Write(filepath.Join(blobs, "sha-model.safetensors.incomplete"), "12")
	if got := localModel(id); got.Partial || got.Size != 6 {
		t.Errorf("resumed model = %+v, want complete and 6 bytes", got)
	}
	h.Write(filepath.Join(blobs, "other.12345678.incomplete"), "abc")
	if got := localModel(id); !got.Partial || got.Size != 9 {
		t.Errorf("unrelated partial = %+v, want partial and 9 bytes", got)
	}
}

func TestDeleteProtectsDefaultCacheAliases(t *testing.T) {
	testenv.WithPlist(t, testenv.Plist)
	h := testenv.NewHub(t)
	id := ServerDefaultModel()
	base := h.Repo(id, map[string]string{"config.json": "{}", "model.safetensors": "weight"})
	alias := strings.ReplaceAll(id, "/", "--")
	if err := DeleteModel(alias); err == nil || !fileExists(base) {
		t.Fatal("an alias must not bypass default protection")
	}
}

func TestDefaultProtectionWithMissingCache(t *testing.T) {
	testenv.WithPlist(t, testenv.Plist)
	h := testenv.NewHub(t)
	if !IsServerDefault(testenv.Dotted) {
		t.Fatal("the configured default must be protected even before its first download")
	}
	h.Repo("org/other", map[string]string{"model.safetensors": "123"})
	if IsServerDefault("org/other") {
		t.Fatal("unrelated cache mistaken for the missing default")
	}
	h.Repo(testenv.Dotted, map[string]string{"config.json": "{}"})
	if IsServerDefault("org/other") {
		t.Fatal("unrelated models must remain removable when the default is cached")
	}
	if snapshotComplete("org/other") {
		t.Fatal("weights without config.json should be incomplete")
	}
}

func TestBlobStatsIgnoresDirectories(t *testing.T) {
	h := testenv.NewHub(t)
	h.Write(filepath.Join(repoDir("org/test"), "blobs", "temp", "chunk"), "ignored")
	if size, partial := BlobStats("org/test"); size != 0 || partial {
		t.Fatalf("got %d, partial=%v for a blobs directory containing no files", size, partial)
	}
}

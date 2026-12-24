package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

func hfHome() string {
	if h := os.Getenv("HF_HOME"); h != "" {
		return h
	}
	return filepath.Join(home(), ".cache", "huggingface")
}

func HubDir() string {
	if h := os.Getenv("HF_HUB_CACHE"); h != "" {
		return h
	}
	return filepath.Join(hfHome(), "hub")
}

func repoDir(id string) string {
	return filepath.Join(HubDir(), "models--"+strings.ReplaceAll(id, "/", "--"))
}

// LocalModel is a model repo found in the Hugging Face cache.
type LocalModel struct {
	ID      string
	Size    int64
	Partial bool
}

func BlobStats(id string) (size int64, partial bool) {
	dir := filepath.Join(repoDir(id), "blobs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, false
	}
	for _, e := range entries {
		// newer hf versions store blobs in a shared, content-addressed
		// hub/blobs/ and symlink them from the repo: Stat follows links
		info, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if stem, incomplete := strings.CutSuffix(e.Name(), ".incomplete"); incomplete {
			// Xet can leave <hash>.<nonce>.incomplete after a successful
			// resume. Count only the final blob if it now resolves.
			hash := strings.TrimSuffix(stem, filepath.Ext(stem))
			if regularFile(filepath.Join(dir, stem)) || (hash != stem && regularFile(filepath.Join(dir, hash))) {
				continue
			}
			partial = true
		}
		size += info.Size()
	}
	return size, partial
}

// blobTargets returns the resolved shared-store paths a repo links to.
func blobTargets(id string) []string {
	dir := filepath.Join(repoDir(id), "blobs")
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.Type()&os.ModeSymlink == 0 {
			continue
		}
		if t, err := filepath.EvalSymlinks(p); err == nil {
			out = append(out, t)
		}
	}
	return out
}

// Distinct spellings can refer to one cache directory on macOS.
func IsServerDefault(id string) bool {
	def := ServerDefaultModel()
	if def == "" {
		return false
	}
	if id == def {
		return true
	}
	target, err := os.Stat(repoDir(id))
	if err != nil {
		return false
	}
	current, err := os.Stat(repoDir(def))
	return err == nil && os.SameFile(target, current)
}

// DeleteModel removes a repo from the cache, including shared blobs that
// no other repo links to.
func DeleteModel(id string) error {
	if IsServerDefault(id) {
		return fmt.Errorf("%s is the MLX server's default model; set another default first", id)
	}
	if _, ok := IsLocal(id); !ok {
		return fmt.Errorf("%s is not downloaded", id)
	}
	mine := blobTargets(id)
	used := map[string]bool{}
	others, err := ScanLocal()
	if err != nil {
		return err
	}
	for _, o := range others {
		if o.ID == id {
			continue
		}
		for _, t := range blobTargets(o.ID) {
			used[t] = true
		}
	}
	if err := os.RemoveAll(repoDir(id)); err != nil {
		return err
	}
	// blobTargets are fully resolved, so resolve the prefix too (a symlinked
	// cache path would otherwise never match and orphaned blobs would leak)
	shared := filepath.Join(HubDir(), "blobs")
	if r, err := filepath.EvalSymlinks(shared); err == nil {
		shared = r
	}
	shared += string(os.PathSeparator)
	for _, t := range mine {
		if !used[t] && strings.HasPrefix(t, shared) {
			_ = os.Remove(t)
		}
	}
	return nil
}

func snapshotDir(id string) string {
	base := repoDir(id)
	if ref, err := os.ReadFile(filepath.Join(base, "refs", "main")); err == nil {
		return filepath.Join(base, "snapshots", strings.TrimSpace(string(ref)))
	}
	entries, _ := os.ReadDir(filepath.Join(base, "snapshots"))
	for _, e := range entries {
		if e.IsDir() {
			return filepath.Join(base, "snapshots", e.Name())
		}
	}
	return ""
}

func ScanLocal() ([]LocalModel, error) {
	entries, err := os.ReadDir(HubDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []LocalModel
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, "models--") {
			continue
		}
		id := strings.Replace(strings.TrimPrefix(name, "models--"), "--", "/", 1)
		out = append(out, localModel(id))
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID) })
	return out, nil
}

func IsLocal(id string) (LocalModel, bool) {
	if _, err := os.Stat(repoDir(id)); err != nil {
		return LocalModel{}, false
	}
	return localModel(id), true
}

func localModel(id string) LocalModel {
	size, partial := BlobStats(id)
	return LocalModel{ID: id, Size: size, Partial: partial || !snapshotComplete(id)}
}

// snapshotComplete checks that config.json and every weight file listed in
// the safetensors index are present (symlinks resolve).
func snapshotComplete(id string) bool {
	snap := snapshotDir(id)
	if snap == "" || !regularFile(filepath.Join(snap, "config.json")) {
		return false
	}
	var idx struct {
		WeightMap map[string]string `json:"weight_map"`
	}
	index := filepath.Join(snap, "model.safetensors.index.json")
	if _, err := os.Lstat(index); os.IsNotExist(err) {
		// Only a missing index indicates a single-file model.
		weights, _ := filepath.Glob(filepath.Join(snap, "*.safetensors"))
		for _, path := range weights {
			if regularFile(path) {
				return true
			}
		}
		return false
	}
	if err := readJSON(index, &idx); err != nil || len(idx.WeightMap) == 0 {
		return false
	}
	for _, name := range idx.WeightMap {
		if !regularFile(filepath.Join(snap, name)) {
			return false
		}
	}
	return true
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func LocalConfig(id string) map[string]any {
	snap := snapshotDir(id)
	if snap == "" {
		return nil
	}
	var c map[string]any
	if err := readJSON(filepath.Join(snap, "config.json"), &c); err != nil {
		return nil
	}
	return c
}

// localReasoning guesses whether the model emits thinking traces.
func localReasoning(id string) bool {
	snap := snapshotDir(id)
	tpl := ""
	if b, err := os.ReadFile(filepath.Join(snap, "chat_template.jinja")); err == nil {
		tpl = string(b)
	} else {
		// only the template itself; added_tokens lists <think> even for non-thinking models
		var tc struct {
			ChatTemplate any `json:"chat_template"`
		}
		if readJSON(filepath.Join(snap, "tokenizer_config.json"), &tc) == nil {
			tpl = fmt.Sprint(tc.ChatTemplate)
		}
	}
	for _, marker := range []string{"<think>", "enable_thinking", "to=self", "reasoning_content", "reasoning_effort"} {
		if strings.Contains(tpl, marker) {
			return true
		}
	}
	return false
}

// --- system ---

func FreeDisk() int64 {
	var st syscall.Statfs_t
	dir := HubDir()
	for dir != "/" {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		dir = filepath.Dir(dir)
	}
	if err := syscall.Statfs(dir, &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

func TotalRAM() int64 {
	v, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return int64(v)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

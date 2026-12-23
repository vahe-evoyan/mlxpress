package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

func hubDir() string {
	if h := os.Getenv("HF_HUB_CACHE"); h != "" {
		return h
	}
	return filepath.Join(hfHome(), "hub")
}

func repoDir(id string) string {
	return filepath.Join(hubDir(), "models--"+strings.ReplaceAll(id, "/", "--"))
}

// LocalModel is a model repo found in the Hugging Face cache.
type LocalModel struct {
	ID      string
	Size    int64
	Partial bool
}

func blobStats(id string) (size int64, partial bool) {
	entries, err := os.ReadDir(filepath.Join(repoDir(id), "blobs"))
	if err != nil {
		return 0, false
	}
	for _, e := range entries {
		// newer hf versions store blobs in a shared, content-addressed
		// hub/blobs/ and symlink them from the repo: Stat follows links
		info, err := os.Stat(filepath.Join(repoDir(id), "blobs", e.Name()))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".incomplete") {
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

// deleteModel removes a repo from the cache, including shared blobs that
// no other repo links to.
func deleteModel(id string) error {
	mine := blobTargets(id)
	used := map[string]bool{}
	others, _ := scanLocal()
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
	shared := filepath.Join(hubDir(), "blobs")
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

func scanLocal() ([]LocalModel, error) {
	entries, err := os.ReadDir(hubDir())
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

func isLocal(id string) (LocalModel, bool) {
	if _, err := os.Stat(repoDir(id)); err != nil {
		return LocalModel{}, false
	}
	return localModel(id), true
}

func localModel(id string) LocalModel {
	size, partial := blobStats(id)
	return LocalModel{ID: id, Size: size, Partial: partial || !snapshotComplete(id)}
}

// snapshotComplete checks that config.json and every weight file listed in
// the safetensors index are present (symlinks resolve).
func snapshotComplete(id string) bool {
	snap := snapshotDir(id)
	if snap == "" || !fileExists(filepath.Join(snap, "config.json")) {
		return false
	}
	var idx struct {
		WeightMap map[string]string `json:"weight_map"`
	}
	if readJSON(filepath.Join(snap, "model.safetensors.index.json"), &idx) == nil {
		for _, f := range idx.WeightMap {
			if !fileExists(filepath.Join(snap, f)) {
				return false
			}
		}
		return true
	}
	// single-file models
	m, _ := filepath.Glob(filepath.Join(snap, "*.safetensors"))
	return len(m) > 0
}

func localConfig(id string) map[string]any {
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

// --- mlx-lm installation ---

func uvToolBin(name string) string {
	return filepath.Join(home(), ".local", "share", "uv", "tools", "mlx-lm", "bin", name)
}

func mlxPython() string {
	if p := os.Getenv("MLXPRESS_PYTHON"); p != "" {
		return p
	}
	return uvToolBin("python")
}

func hfBin() string {
	if p := uvToolBin("hf"); fileExists(p) {
		return p
	}
	if p, err := exec.LookPath("hf"); err == nil {
		return p
	}
	return ""
}

const supportScript = `
import sys, importlib
try:
    from mlx_lm.utils import MODEL_REMAPPING
except Exception:
    MODEL_REMAPPING = {}
import mlx_lm
t = MODEL_REMAPPING.get(sys.argv[1], sys.argv[1])
try:
    importlib.import_module("mlx_lm.models." + t)
    print("ok", mlx_lm.__version__)
except ImportError:
    print("missing", mlx_lm.__version__)
`

// Support describes whether the installed mlx-lm can load an architecture.
type Support struct {
	Known   bool // false if we could not determine
	OK      bool
	Version string
	Msg     string
}

func checkSupport(modelType string) Support {
	if modelType == "" {
		return Support{Msg: "architecture unknown (no config.json)"}
	}
	out, err := exec.Command(mlxPython(), "-c", supportScript, modelType).Output()
	if err != nil {
		return Support{Msg: "could not run mlx-lm python: " + err.Error()}
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return Support{Msg: "unexpected output: " + string(out)}
	}
	s := Support{Known: true, OK: f[0] == "ok", Version: f[1]}
	if s.OK {
		s.Msg = "supported by installed mlx-lm " + s.Version
	} else {
		s.Msg = "NOT supported by installed mlx-lm " + s.Version + " (" + modelType + ")"
	}
	return s
}

// --- launchd server ---

func plistPath() string {
	return filepath.Join(home(), "Library", "LaunchAgents", "com.local.mlx-lm-server.plist")
}

var modelArgRe = regexp.MustCompile(`<string>--model</string>\s*<string>([^<]+)</string>`)

func serverDefaultModel() string {
	b, err := os.ReadFile(plistPath())
	if err != nil {
		return ""
	}
	if m := modelArgRe.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

// --- system ---

func freeDisk() int64 {
	var st syscall.Statfs_t
	dir := hubDir()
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

func totalRAM() int64 {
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

package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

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

func CheckSupport(modelType string) Support {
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

func FitFor(size, ram int64) string {
	if size <= 0 || ram <= 0 {
		return "unknown"
	}
	switch r := float64(size) / float64(ram); {
	case r > 0.85:
		return "no"
	case r > 0.6:
		return "tight"
	}
	return "ok"
}

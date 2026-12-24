// Package engine manages local MLX models, OpenCode registration and the model server.
package engine

// Status is the engine state consumed by the app and CLI.
type Status struct {
	ServerUp       bool   `json:"server_up"`
	ServerLoaded   bool   `json:"server_loaded"`
	ServerURL      string `json:"server_url"`
	DefaultModel   string `json:"default_model"`
	MLXVersion     string `json:"mlx_lm_version"`
	RAM            int64  `json:"ram"`
	DiskFree       int64  `json:"disk_free"`
	HubDir         string `json:"hub_dir"`
	OpenCodeConfig string `json:"opencode_config"`
	PlistPath      string `json:"plist_path"`
	LogPath        string `json:"log_path"`
	Version        string `json:"version"`
	SetupReady     bool   `json:"setup_ready"`
}

// CurrentStatus collects runtime and installation state.
func CurrentStatus(version string) Status {
	return Status{
		ServerUp:       serverUp(),
		ServerLoaded:   launchdLoaded(),
		ServerURL:      ServerURL(),
		DefaultModel:   ServerDefaultModel(),
		MLXVersion:     mlxVersion(),
		RAM:            TotalRAM(),
		DiskFree:       FreeDisk(),
		HubDir:         HubDir(),
		OpenCodeConfig: ocPath(),
		PlistPath:      plistPath(),
		LogPath:        plistKey("StandardOutPath"),
		Version:        version,
		SetupReady:     CheckSetup().Ready,
	}
}

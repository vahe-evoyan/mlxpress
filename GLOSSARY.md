# Glossary

Domain language for MLXpress. Use these words in code, PRs and UI copy.

| Term | Meaning |
|---|---|
| **Engine** | The Go binary (`mlxpress`). It owns all logic. The app bundles it as `mlxpress-cli` and calls it with `--json`. |
| **App** | The SwiftUI menu bar app `MLXpress.app`. It is a UI over the engine. |
| **Menu bar extra** | The beaded "M" in the macOS menu bar. Dimmed when the server is stopped, a download arrow while a pull runs. |
| **Library** | The app pane listing models in the HF cache (the *local* models). The TUI calls it the Local screen. |
| **Discover** | The app pane that searches Hugging Face. The TUI calls it the Search screen. |
| **Server** | The `mlx_lm.server` process run by the launchd agent `com.local.mlx-lm-server` on `127.0.0.1:8090`. It also names the app pane that controls it. |
| **Server default** | The `--model` argument in the launchd plist. Changing it restarts the server. Other models load lazily on first request. |
| **Repo / model id** | A Hugging Face repo id such as `mlx-community/Qwen3.6-35B-A3B-4bit`. Dots are literal, so escape them in gjson paths (`esc`). |
| **HF cache** | `~/.cache/huggingface/hub` (or `HF_HUB_CACHE`). Each repo lives in `models--org--name/` with `blobs/`, `refs/main` and `snapshots/<sha>/`. |
| **Pull** | Download a repo with `hf download` and register it by default. The app also tests it. It can be resumed, and partial files are kept. |
| **Partial** | A repo with unfinished blobs, missing config or unavailable weights. A leftover partial marker is ignored when its completed blob resolves. |
| **Register** | Add a model under `provider.mlx.models` in OpenCode's `opencode.json`. It sets `tool_call`, `reasoning` and a context limit capped at 131072. |
| **Support check** | Importing `mlx_lm.models.<model_type>` with the installed mlx-lm to tell whether it can load the architecture. |
| **Fit** | The model size against RAM: `ok` up to 60%, `tight` up to 85%, then `no`. |
| **Test (model)** | A chat round trip and a tool-call round trip through the server (`mlxpress test`). |
| **Door** | Whether a change can be rolled back (two-way) or not (one-way). Deleting downloads and rewriting user config are one-way. |

# Library

## Sub-features

- **rows:** the repo name, org · size, an avatar with initials, and badges: **Default** (the server default), **OpenCode** (registered), **Incomplete** (partial).
- **Available in OpenCode toggle:** registers or unregisters the model.
- **Test:** a chat and tool-call smoke test through the server, which shows its duration.
- **`…` menu:** Set as Server Default, Resume Download (partial), Open on Hugging Face, Show in Finder, Copy Model ID, Delete….
- **delete:** a confirmation dialog, "Removes the files from disk and the model from OpenCode."
- **empty state:** "No models yet" with a **Discover Models** button.
- **header:** "N models · total size".

## How to get to it (user POV)

The sidebar → Library. This is the default pane.

## Driving it

- Compare the rows with `mlxpress-cli list --json`. The counts, sizes, `partial`, `in_opencode` and `server_default` must match.
- Toggle: after flipping it, `jq '.provider.mlx.models | keys' ~/.config/opencode/opencode.json`.
- Test: watch the server log or the result text. It needs the server up.
- Empty state: point the app at an empty cache. That is only possible by relaunching it with `HF_HUB_CACHE` set to a temp dir: `HF_HUB_CACHE=$(mktemp -d) ~/Applications/MLXpress.app/Contents/MacOS/MLXpress`.

## Gotchas

- **Delete is a one-way door.** Only delete a tiny model you pulled for the test, such as `mlx-community/SmolLM-135M-Instruct-4bit`.
- **Set as Server Default** restarts the server. Restore the original default afterwards.
- Known issue: a row that shows the "In Library" tag in Discover wraps its date.

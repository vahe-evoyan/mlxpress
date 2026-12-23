# OpenCode registration

## Sub-features

- **add:** `provider.mlx` is created if missing (npm `@ai-sdk/openai-compatible`, baseURL `http://127.0.0.1:8090/v1`). The model goes under `provider.mlx.models["<repo>"]` with `name`, `tool_call: true`, `reasoning` (detected from the chat template), and `limit.context` (≤ 131072) / `limit.output` (16384).
- **remove:** deletes the model key only.
- **safety:** a `.bak` of the previous file, an atomic write via `.tmp`, and a refusal to touch JSONC (files with comments).

## How to get to it (user POV)

The Library toggle **Available in OpenCode**, or the automatic registration after a download.

## Driving it

```bash
cp ~/.config/opencode/opencode.json "$TMP/oc.json"      # backup first
jq '.provider.mlx.models | keys' ~/.config/opencode/opencode.json
# ... flip the toggle in the app ...
cmp "$TMP/oc.json" ~/.config/opencode/opencode.json     # after restoring
```

Engine against temporary state, which doesn't touch the user's file: `MLXPRESS_OPENCODE_CONFIG=$(mktemp -d)/oc.json mlxpress-cli add <repo> --json`.

## Gotchas

- Repo ids contain dots, so a gjson path must use `esc`. A test covers it; keep it green.
- OpenCode reads its config at startup. Restart OpenCode before checking the model picker.

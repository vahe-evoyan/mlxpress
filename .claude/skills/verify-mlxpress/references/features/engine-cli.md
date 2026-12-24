# Engine CLI and TUI

## Sub-features

- **commands:** `status`, `search`, `info`, `pull [--no-register]`, `list`, `add`, `remove`, `delete`, `set-default`, `server start|stop|restart`, `test`, `version`.
- **`--json`:** a machine-readable result for each command. This is the contract with the app. `pull --json` streams events.
- **TUI:** `mlxpress` with no arguments. It has the screens Search (1), Local (2) and Detail. The keys are listed in the README.
- **env overrides:** `HF_HOME` / `HF_HUB_CACHE`, `HF_TOKEN`, `MLXPRESS_OPENCODE_CONFIG`, `MLXPRESS_PYTHON`.

## How to get to it (user POV)

`~/.local/bin/mlxpress`, or the bundled `~/Applications/MLXpress.app/Contents/MacOS/mlxpress-cli`.

## Driving it

- Unit level: `go test ./...` (`scripts/verify.sh`).
- Contract level: run the command with `--json` and validate it with `jq -e`. Field renames break the app silently: `app/Sources/MLXpress/EngineModels.swift` decodes these keys into `Decodable` structs with `.convertFromSnakeCase`, so check those structs before renaming or removing a field.
- TUI: run it in a terminal pane and read the screen (for example with `rex` pane output).

## Gotchas

- The app runs the *bundled* copy. `go run .` doesn't change what the app sees until you run `scripts/build-app.sh --install`.
- `delete` is a one-way door.

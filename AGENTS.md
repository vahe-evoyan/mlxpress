# MLXpress: agent guide

MLXpress runs local LLMs on Apple silicon. It downloads MLX models from Hugging Face, serves them with `mlx_lm.server` under launchd, and registers them in OpenCode. It ships as two pieces:

- **Engine**: a Go CLI and TUI (`mlxpress`, built from the repo root). It holds all the logic and speaks JSON with `--json`.
- **App**: a SwiftUI menu bar app (`app/`, macOS 26+). It is a thin UI that shells out to the engine bundled as `Contents/MacOS/mlxpress-cli`.

Words like *library*, *pull*, *register* and *server default* have exact meanings here: see [GLOSSARY.md](GLOSSARY.md).

## Layout

```text
main.go             entry point and version used by the app build and release scripts
internal/cli/       argument parsing, JSON output, formatting and Bubble Tea UI
  run.go            dispatch and output helpers
  commands.go       command handlers
  pull.go           pull lifecycle, signals and streamed JSON events
  format.go         text and number formatting
  tui.go            Bubble Tea state updates and commands
  tui_view.go       search, local and detail rendering
internal/engine/    model and server operations shared by the CLI and TUI
  hf.go             Hugging Face API and model configuration
  download.go       hf subprocess, progress, cancellation and resume
  local.go          cache scan, completeness and deletion
  support.go        mlx-lm support, tool paths and memory fit
  setup.go          uv discovery, mlx-lm installation and Metal check
  opencode.go       OpenCode provider registration
  server.go         launchd control, plist readers and chat smoke test
  status.go         runtime and installation status
internal/testenv/   isolated test fixtures shared by both packages
app/                SwiftPM menu bar app
site/               GitHub Pages landing page
scripts/            verification, app builds, notarization and mutation testing
.claude/skills/     project skills (see below)
```

## Commands

| What | Command |
|---|---|
| Full local gate (what CI runs) | `scripts/verify.sh` |
| Same, plus Swift formatting, tests and app bundle | `scripts/verify.sh --app` |
| Build and install the app and CLI | `scripts/build-app.sh --install` |
| One test | `go test -run TestOcAdd -v ./...` |
| Mutation testing (releases only) | `scripts/mutation.sh` |

The app build needs full Xcode, not just the Command Line Tools: `build-app.sh` sets `DEVELOPER_DIR`.

## Hard rules

- **Never touch the user's real state from tests or experiments.** The real state is `~/.config/opencode/opencode.json`, `~/Library/LaunchAgents/com.local.mlx-lm-server.plist` and `~/.cache/huggingface/hub`. Tests point the engine elsewhere with `MLXPRESS_OPENCODE_CONFIG`, `HF_HUB_CACHE`, `HOME`, `MLXPRESS_PYTHON` and `MLXPRESS_UV`. If a manual check must use real state, back it up first and restore it byte for byte.
- **Deleting a model is a one-way door.** Downloads are tens of GB. Never run `delete` or `x` on a model you didn't create for the test.
- **Engine first.** Logic goes in Go behind a `--json` command. Swift only renders it and calls the engine.
- **No mlx-lm from unreleased branches.** Wait for official releases of mlx-lm and of model families.

## Verification bar

These are adapted from [pstack](https://github.com/cursor/plugins/tree/main/pstack). The principles live in `.claude/skills/principle-*`.

1. **Prove it works** on the real artifact, not on "it compiles". For engine changes that means a test plus a real CLI run. For app changes it means driving the running app (skill `verify-mlxpress`) and capturing a screenshot.
2. **Fix root causes.** Reproduce the problem first. Don't hide it with a nil-check or a widened sleep.
3. **Red, then green.** For a bug with a cheap test path, commit the failing test before the fix (skill `tdd`).
4. **Small verifiable units.** Each commit builds and passes `scripts/verify.sh` on its own.

Before declaring done, run `scripts/verify.sh`, and add `--app` if anything under `app/` changed. For a risky diff, run the skill `interrogate` for an adversarial multi-model review.

## Pull requests

Write every PR body with the skill `pr`: **Summary** (a diagram or diff-sketch, not prose), **Evidence** (before and after), **Merge Danger** (door and blast radius). The `pr-body` workflow fails a PR that is missing any of these sections. Keep PRs small, and stack them when the work spans several units.

## Releases

Run the skill `release`. Releases are Developer ID signed and notarized by `.github/workflows/release.yml` on a tag push, and ship through the Homebrew cask in `vahe-evoyan/homebrew-tap`. Mutation testing (`.github/workflows/mutation.yml`, run by hand) is part of every release and runs only then. It is too slow and noisy for PR CI.

## Skills

| Skill | Use when |
|---|---|
| `pr` | writing or updating a PR body |
| `verify-mlxpress` | proving a change in the running app or CLI; has the feature map |
| `tdd` | fixing a bug with a cheap local test path |
| `interrogate` | adversarial multi-model review of a diff |
| `release` | cutting a version (includes mutation testing) |
| `principle-prove-it-works`, `principle-fix-root-causes`, `principle-sequence-verifiable-units` | the verification principles above, in full |

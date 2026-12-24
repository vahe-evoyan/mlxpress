<p align="center">
  <img src="site/assets/icon.png" width="128" height="128" alt="MLXpress icon">
</p>

<h1 align="center">MLXpress</h1>

<p align="center">
  Local LLMs on your Mac, one click away.<br>
  Find MLX models on Hugging Face, download them, serve them with <code>mlx-lm</code> and use them from OpenCode.
</p>

<p align="center">
  <a href="https://github.com/vahe-evoyan/mlxpress/actions/workflows/ci.yml"><img src="https://github.com/vahe-evoyan/mlxpress/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/vahe-evoyan/mlxpress/actions/workflows/ci.yml"><img src="https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fvahe-evoyan%2Fmlxpress%2Fbadges%2Fcoverage.json" alt="Coverage"></a>
  <a href="https://github.com/vahe-evoyan/mlxpress/releases/latest"><img src="https://img.shields.io/github/v/release/vahe-evoyan/mlxpress?label=release" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/macOS-26%2B%20%C2%B7%20Apple%20silicon-black?logo=apple" alt="macOS 26+ on Apple silicon">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

<p align="center">
  <a href="https://vahe-evoyan.github.io/mlxpress/">Website</a> ·
  <a href="#install">Install</a> ·
  <a href="#use">Use</a> ·
  <a href="docs/walkthrough.md">Video walkthrough</a> ·
  <a href="#development">Development</a>
</p>

MLXpress has two parts:

- **The app**: a menu bar app (`app/`, SwiftUI) to discover, download and test models, and to run the `mlx_lm.server` launchd agent at `http://127.0.0.1:8090/v1`.
- **The engine**: `mlxpress`, a Go CLI and terminal UI that does the work. The app calls it with `--json`, and you can use it on its own.

## Install

```sh
brew install --cask vahe-evoyan/tap/mlxpress
```

This installs the notarized app, the `mlxpress` CLI and [uv](https://github.com/astral-sh/uv). Open MLXpress and click **Set Up MLXpress**: it installs the latest released mlx-lm as a uv tool, with no administrator password. On the command line, `mlxpress setup` does the same.

Requires a Mac with Apple silicon and macOS 26 or later.

## Use

Follow the [illustrated walkthrough](docs/walkthrough.md) or watch the VM recordings of [first launch](docs/media/setup.mp4), [download and resume](docs/media/journey.mp4) and [OpenCode registration and testing](docs/media/library.mp4).

```sh
mlxpress setup                # first run: install mlx-lm with uv (safe to rerun)
mlxpress                      # TUI: 1 = search Hugging Face, 2 = local models
mlxpress search qwen4 4bit    # search MLX repos
mlxpress info <repo>          # size, architecture, mlx-lm support, context
mlxpress pull <repo>          # download + register in OpenCode
mlxpress list                 # downloaded models and registration state
mlxpress add <repo>           # register a model already on disk
mlxpress remove <repo>        # unregister while keeping files
mlxpress set-default <repo>   # create or restart the server with this model
mlxpress status               # endpoint, runtime and default model
mlxpress test <repo> --json   # check chat and tool calling
```

TUI keys:

| Screen | Keys |
|---|---|
| Search | `/` search, `m` switch between MLX-only and all repos, `enter` details |
| Details | `d` download, `a` add to OpenCode, `o` open the repo on Hugging Face |
| Local | `a` add to OpenCode, `r` remove from OpenCode, `x` delete from disk |
| Anywhere | `c` stop the current download |

## How it works

- **Downloads** run `hf download <repo>` using the `hf` that comes with the `mlx-lm` uv tool. Files go into the standard Hugging Face cache, so `mlx_lm.server` finds them even with `HF_HUB_OFFLINE=1`. Stopping a download keeps partial files, and pulling the same repo again resumes it.
- **Progress** is the size of the repo's blobs on disk compared with the total size the Hugging Face API reports.
- **Compatibility check:** for each repo, the tool reads `model_type` from its `config.json` and tries to import `mlx_lm.models.<type>` with the installed mlx-lm, using mlx-lm's own name remapping. It warns when the architecture isn't supported yet.
- **OpenCode registration** adds the model under `provider.mlx.models` in `~/.config/opencode/opencode.json`:
  - `tool_call` is set to true.
  - `reasoning` is set to true if the chat template mentions `<think>` or `enable_thinking`.
  - The context limit is the model's own, capped at 131072. The output limit is 16384.
  - Existing settings and key order are kept, and the previous file is saved as `opencode.json.bak`.
  - Restart OpenCode to see the new model.
- **Deleting** a model also removes its shared blobs in `hub/blobs/`, unless another repo links to them.
- **Switching models** doesn't need a server restart: `mlx_lm.server` loads whichever downloaded model a request names, one at a time. `mlxpress set-default <repo>` (or the app's Server pane) changes the model it loads at start. On a fresh Mac, the first `set-default` creates the launchd agent `~/Library/LaunchAgents/com.local.mlx-lm-server.plist`.

## Build

```sh
go build -ldflags="-s -w" -o mlxpress . && cp mlxpress ~/.local/bin/
```

Environment variables: `HF_HOME`, `HF_HUB_CACHE`, `HF_TOKEN`, `MLXPRESS_OPENCODE_CONFIG`, `MLXPRESS_PYTHON`, `MLXPRESS_UV`.

## Development

Build or run the CLI from the repository root with `go build .` or `go run .`. [main.go](main.go) passes the arguments and version to [internal/cli](internal/cli), which handles the commands, JSON output and terminal UI. [internal/engine](internal/engine) manages models, OpenCode and the server.

The [SwiftUI app](app) calls the bundled CLI. Run `scripts/build-app.sh --install` to build and install both. See [AGENTS.md](AGENTS.md) for the file map and verification guide.

```sh
scripts/verify.sh          # gofmt, golangci-lint, vet, race tests, agent-config lint (= CI)
scripts/verify.sh --app    # plus Swift formatting, tests and signed app bundle
scripts/mutation.sh        # mutation testing (Gremlins): release-time only
```

The app checks require full Xcode. The Swift formatter uses four spaces and a 120-column target from [app/.swift-format](app/.swift-format). Run `xcrun swift-format format --in-place --recursive app/Sources app/Tests` to apply it with Xcode selected.

Go tests live alongside the code they exercise. [internal/testenv](internal/testenv) provides shared temporary caches, configuration files and tool fixtures. Verification measures coverage across packages so CLI tests count toward the engine code they execute. View per-function Go coverage with `go tool cover -func=dist/coverage.out` after verification.

CI (`.github/workflows`):

- `ci` runs on every PR and every push to main: the engine gate and app bundle build on the Xcode 27 macOS runner. The bundle is uploaded as an artifact. On main it also publishes the coverage badge to the `badges` branch.
- `release` runs on a `vX.Y.Z` tag: Developer ID signing, notarization and the GitHub release. The [Homebrew cask](https://github.com/vahe-evoyan/homebrew-tap) follows it.
- `pages` deploys the website in `site/`.
- `pr-body` checks that PR descriptions follow the `pr` skill template (Summary / Evidence / Merge Danger).
- `mutation` is run by hand once per release: `gh workflow run mutation.yml`.

Project skills for coding agents are in `.claude/skills/`: `pr`, `verify-mlxpress`, `tdd`, `interrogate`, `release`, and three verification principles. `pr` is adapted from [Matt Pocock's skills](https://github.com/mattpocock/skills). The verification set is adapted from poteto's [pstack](https://github.com/cursor/plugins/tree/main/pstack) and [verification-skill-example](https://github.com/poteto/verification-skill-example). All three are MIT licensed.

## License

MLXpress is released under the [MIT License](LICENSE). The vendored agent skills keep their own MIT licenses: [`.claude/skills/LICENSE-mattpocock-skills`](.claude/skills/LICENSE-mattpocock-skills) and [`.claude/skills/LICENSE-pstack`](.claude/skills/LICENSE-pstack).

MLXpress is not affiliated with Apple or Hugging Face. Models you download keep their own licenses; check each model card.

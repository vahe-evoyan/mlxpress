# First-run setup

## Sub-features

- **welcome screen:** replaces the main window while `status --json` reports `setup_ready: false`. Steps: uv, MLX-LM, Metal GPU, OpenCode.
- **Set Up MLXpress:** runs `mlxpress-cli setup --json` and shows each step live, with the last uv output line under the list.
- **failure states:** no uv → "Try Again" plus a copyable `brew install uv`; no Metal GPU → a caution line, setup still finishes.
- **Get Started:** leaves the welcome screen for the library.
- **server plist:** the first `set-default` on a fresh Mac writes `~/Library/LaunchAgents/com.local.mlx-lm-server.plist` (127.0.0.1:8090).

## How to get to it (user POV)

Open MLXpress on a Mac without mlx-lm. On a Mac that already has it, the screen never shows.

## Driving it

- Never on your real home: point the app at an empty one. `HOME=$TMP/home MLXPRESS_SNAPSHOT=$TMP/welcome.png dist/MLXpress.app/Contents/MacOS/MLXpress` renders the welcome screen.
- Real install without touching your setup: `HOME=$TMP/home mlxpress-cli setup`, then `setup --check` must print `Ready`. About 20 s and a few hundred MB on a warm network.
- The full experience belongs in a clean VM (terminal-mac): install from the Homebrew tap, open the app, click **Set Up MLXpress**, pull a tiny model (`mlx-community/Qwen3-0.6B-4bit`), set it as default, Test.

## Gotchas

- An app opened from Finder has no shell PATH; the engine looks for uv in `/opt/homebrew/bin`, `/usr/local/bin`, `~/.local/bin` and `~/.cargo/bin`.
- Setup never upgrades a working mlx-lm. A tool dir without a working python is rebuilt with `--reinstall`.
- MLX in a macOS VM may report no Metal GPU; that is the "no GPU" path, not a setup bug.

# MLXpress feature map

A behavior-level inventory. Agents use it to decide what to drive and what evidence counts. Humans use it as the regression checklist.

## Baseline preconditions

- `scripts/doctor.sh` is clean: the installed app matches the current build.
- The server state is known (`curl -s -o /dev/null -w '%{http_code}' 127.0.0.1:8090/v1/models`).
- `opencode.json` and the launchd plist are backed up before any write path is exercised.
- The main window is open via the menu bar extra → **Open MLXpress…**.

## Full sweep

Walk top to bottom for a broad regression, then finish with [journeys](journeys.md).

- [setup](setup.md): First-run welcome screen, `mlxpress setup`, the first server plist.
- [menu-bar](menu-bar.md): The menu bar extra, its icon states and menu items.
- [window-chrome](window-chrome.md): The main window, sidebar navigation, Cmd+Tab and Dock behavior, app icon.
- [library](library.md): Downloaded models: rows, badges, the OpenCode toggle, Test, the `…` menu, delete.
- [discover](discover.md): Hugging Face search, the inspector, fit and support, download.
- [downloads](downloads.md): The download bar, progress, stop and resume, a second-download alert, partial repos.
- [server](server.md): Server pane and status menu: start, stop, restart, default model.
- [opencode](opencode.md): Registration side effects in `opencode.json`.
- [engine-cli](engine-cli.md): The `mlxpress` CLI, `--json` contract, the TUI.
- [journeys](journeys.md): Multi-surface flows end to end.

## Entry contract

Every feature file uses the same four H2s:

1. `Sub-features`
2. `How to get to it (user POV)`
3. `Driving it`
4. `Gotchas`

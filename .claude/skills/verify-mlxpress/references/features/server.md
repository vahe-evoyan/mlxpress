# Server

## Sub-features

- **status:** Running or Stopped, the default model, the mlx-lm version, the URL (`127.0.0.1:8090`).
- **controls:** Start, Stop, Restart in the pane, the toolbar status menu, and the menu bar extra.
- **Default Model menu:** "Changing it restarts the server."
- **models list:** models available to the server.

## How to get to it (user POV)

The sidebar → Server, or the toolbar status menu, or the menu bar extra.

## Driving it

- Liveness: `curl -s 127.0.0.1:8090/v1/models`. After a restart, the process start time must change: `ps -o lstart= -p $(pgrep -f mlx_lm.server)`.
- launchd: `launchctl print gui/$UID/com.local.mlx-lm-server | grep state`.
- Engine: `mlxpress-cli status --json`, `server start|stop|restart --json`, `set-default <repo> --json`.

## Gotchas

- Every bootout and bootstrap posts a macOS "Background Activity" notification. This is a known issue.
- Models load lazily. The first chat after a restart is slow, so don't mistake that for a hang.
- Restore the original default model and running state when done.

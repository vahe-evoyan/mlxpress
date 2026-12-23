# Downloads

## Sub-features

- **start:** **Download** in the Discover inspector, or **Resume Download** on a partial Library row.
- **progress:** a floating bar "↓ name — N% · speed/s", the menu bar arrow, and progress in the menu.
- **stop:** **Stop Download**. Partial files are kept, and the next pull resumes.
- **second download:** the alert "Download anyway?" when another download is running.
- **post-download:** registered in OpenCode and tested automatically.

## How to get to it (user POV)

Discover → a result → **Download**. Watch the bar and the menu bar extra.

## Driving it

- Use a tiny repo (SmolLM-135M 4-bit, about 80 MB) so the whole path runs in seconds.
- Progress source: the blob bytes under `models--org--name/blobs/` compared with the HF total.
- Stop and resume: stop at about 30%, check the `.incomplete` blobs, resume, and check `snapshotComplete` with `mlxpress-cli list --json` (`partial: false`).
- Engine equivalent: `mlxpress-cli pull <repo> --json` streams events, and SIGINT emits `cancelled`.

## Gotchas

- Known issue: the floating download bar can cover the last list rows.
- `hf` comes from the mlx-lm uv tool. If it's missing, the pull fails fast; verify that error message.
- Delete the test repo afterwards (it's yours).

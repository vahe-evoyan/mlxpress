# Discover

## Sub-features

- **search:** the toolbar search field queries Hugging Face (MLX repos). The empty state reads "Find an MLX model that fits this Mac…".
- **results:** downloads, likes, date, size, an **In your library** marker, and a gated lock ("accept the terms on Hugging Face first").
- **inspector:** size and file count, architecture, context, quantization, the mlx-lm support check, memory fit (ok / tight / no), **Download** and **Open on Hugging Face**.
- **checking state:** "Checking size and compatibility…".

## How to get to it (user POV)

The sidebar → Discover, type a query, and select a result.

## Driving it

- Set the search text through accessibility: `set value of text field 1 of group 2 of toolbar 1 of window 1`, then confirm.
- Cross-check with `mlxpress-cli search <q> --json` and `mlxpress-cli info <repo> --json`, which return the same fields the inspector shows.

## Gotchas

- Needs network. With no network, verify the error state instead and say so.
- Known issues: the inspector keeps the previous selection after a new search; non-MLX repos can appear; unquantized models show "—" for quantization; memory is in decimal GB (macOS reports binary GB).

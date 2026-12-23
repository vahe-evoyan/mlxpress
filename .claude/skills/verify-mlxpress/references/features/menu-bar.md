# Menu bar extra

## Sub-features

- **icon:** a template beaded "M" from `Assets.xcassets/MenuBarIcon`. Full opacity when the server is up, 40% when it is down, the SF Symbol `arrow.down.circle` while a download runs.
- **menu:** the server status line, the default model, download progress with **Stop Download**, **Open MLXpress…**, server **Start / Stop / Restart**, **Quit MLXpress**.

## How to get to it (user POV)

Click the "M" in the menu bar. On a crowded bar it may sit in the overflow, or behind the notch.

## Driving it

- System Events: `menu bar 2` of process `MLXpress` holds the extra. Read the item titles from its menu.
- Icon state: shoot the menu bar region with `screencapture -R`, then compare the up and down states by stopping the server (`mlxpress-cli server stop --json`) and starting it again.

## Gotchas

- The icon is a template, so macOS tints it. Don't compare colors between light and dark menu bars.
- A crowded menu bar hides the extra. That is an open issue, not a regression.

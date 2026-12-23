# Window chrome

## Sub-features

- **activation policy:** `.regular` while the window is open, so the app shows in Cmd+Tab and the Dock. It returns to `.accessory` (a UI element) after the window closes.
- **sidebar:** Library (with a badge count), Discover, Server. The detail column has `.id(pane)` so it re-renders when the pane changes.
- **footer:** the server status card, "Server running" plus the default model.
- **toolbar:** refresh, and the status menu (Running / Stopped).
- **app icon:** `Assets.xcassets/AppIcon` compiled by `actool` into `Assets.car` and `AppIcon.icns`.

## How to get to it (user POV)

Menu bar extra → **Open MLXpress…**. Switch panes from the sidebar. Cmd+Tab back to the app.

## Driving it

- Sidebar rows ignore accessibility press actions. Use a real click (CGEvent or the GUI driver's click).
- Activation policy: `lsappinfo info -only ApplicationType MLXpress` reads `Foreground` while the window is open and `UIElement` after it closes.
- Icon: `assetutil --info ~/Applications/MLXpress.app/Contents/Resources/Assets.car` lists 10 AppIcon renditions and the MenuBarIcon template.

## Gotchas

- Regression to watch: `NavigationLink(value:)` without a `navigationDestination` doesn't redraw the detail column. Keep the `.tag(p)` and `.id(pane)` pattern.
- The Dock caches icons; `killall Dock` refreshes it.

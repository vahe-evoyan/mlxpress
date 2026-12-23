# MLXpress icon kit (H5 Liquid)

Hand-off for the Claude session updating the MLXpress Xcode project. MLXpress is a native macOS app that wraps `mlx_lm`. This kit replaces the app icon and adds a menu bar (status item) icon.

## Getting the files

- With the artifact tools: call `list_files` on this artifact, then `read_file` with `paths` for everything under `AppIcon.appiconset/` and `MenuBarIcon.imageset/`. The PNGs are binary, so save them byte for byte.
- Without them: ask the user for `MLXpress-icons.zip`, which the artifact page's Download button saves (same folders, same names, inside one `MLXpress-icons/` folder).

Do not resize, recompress, re-round or rename the PNGs. The file names are referenced from each `Contents.json`.

## What to install

| Folder | Goes to | Purpose |
| --- | --- | --- |
| `AppIcon.appiconset/` | the app target's `Assets.xcassets/` | App icon, all 10 macOS slots |
| `MenuBarIcon.imageset/` | the same `Assets.xcassets/` | Menu bar icon, template image |

Everything else (`Source/`, `Extras/`) is optional and should not be added to the app target.

## Steps

1. Find the asset catalog: `find . -name "*.xcassets" -not -path "*/build/*"`.
2. Replace the existing `AppIcon.appiconset` folder with the one from this kit (delete the old folder's contents first so no stale PNGs remain). If the project's icon set has another name, keep that name and check the build setting `ASSETCATALOG_COMPILER_APPICON_NAME` matches it.
3. If the project contains an Icon Composer file (`AppIcon.icon` or any `*.icon`), Xcode 26 uses it instead of the asset catalog icon. Remove it from the target, or the new icon will not show.
4. Copy `MenuBarIcon.imageset` into the same asset catalog. Asset catalogs are folder references, so no `project.pbxproj` edit is needed for either folder.
5. Point the menu bar item at the new asset (see below). Replace any SF Symbol or old image currently used there.
6. Build, then check the result (see Verify).

## Menu bar code

The image set is already marked as a template image, so macOS colours it for light and dark menu bars and for the highlighted state. Do not apply `.renderingMode(.original)` or a fixed colour.

SwiftUI:

```swift
MenuBarExtra {
    MenuBarContent()
} label: {
    Image("MenuBarIcon")
}
```

AppKit:

```swift
let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
let image = NSImage(named: "MenuBarIcon")
image?.isTemplate = true
statusItem.button?.image = image
statusItem.button?.setAccessibilityLabel("MLXpress")
```

The glyph is drawn on an 18 x 18 pt canvas, the usual size for a status item. Do not set a larger frame on it.

## Verify

- `xcodebuild -scheme <scheme> build` finishes with no `actool` warnings about the app icon (missing sizes, wrong dimensions, unassigned children).
- In the built app: `Contents/Resources/Assets.car` exists and `Info.plist` has `CFBundleIconName` = `AppIcon` (or the project's icon set name).
- The Dock and Finder show the new icon. If the old one is still shown, it is the icon cache: `killall Dock; killall Finder`.
- The menu bar icon is visible in both light and dark menu bars and inverts when the menu is open.

## File reference

App icon (`AppIcon.appiconset/`, idiom `mac`):

| File | Pixels | Slot |
| --- | --- | --- |
| `icon_16x16.png` | 16 | 16pt @1x |
| `icon_16x16_2x.png` | 32 | 16pt @2x |
| `icon_32x32.png` | 32 | 32pt @1x |
| `icon_32x32_2x.png` | 64 | 32pt @2x |
| `icon_128x128.png` | 128 | 128pt @1x |
| `icon_128x128_2x.png` | 256 | 128pt @2x |
| `icon_256x256.png` | 256 | 256pt @1x |
| `icon_256x256_2x.png` | 512 | 256pt @2x |
| `icon_512x512.png` | 512 | 512pt @1x |
| `icon_512x512_2x.png` | 1024 | 512pt @2x |

Menu bar (`MenuBarIcon.imageset/`, template): `MenuBarIcon.png` 18 px, `MenuBarIcon_2x.png` 36 px, `MenuBarIcon_3x.png` 54 px. Black with alpha, transparent background.

Optional:

- `Source/AppIcon-master.svg`: the 1024 master. It uses SVG filters and masks, so render it in a browser engine, not in Xcode.
- `Source/AppIcon-small-sizes.svg`: the simplified drawing used for the 16 and 32 px files.
- `Source/MenuBarIcon-vector.svg`: the menu bar glyph as a plain vector path, 18 x 18. Usable as a single-scale vector asset or as an in-app logo.
- `Extras/IconComposer/`: two full-bleed 1024 px transparent layers (`1-liquid-m.png` on top of `2-droplets.png`) for building a layered icon in Apple's Icon Composer later. Background fill for that: `#F6F6F2`.

## Design notes

- The app icon PNGs already include the standard macOS shape: an 824 px continuous-corner rounded square centred on the 1024 px canvas, with the drop shadow baked in. Do not add a mask, padding or shadow in code or in the asset catalog.
- The 16 and 32 px files are a simplified drawing: the M is larger and the droplets are removed so it stays readable.
- macOS has no dark or tinted app icon slots in an asset catalog; those need an Icon Composer file. That is out of scope here.
- Colours: background `#F6F6F2`; M gradient `#6A47FF` to `#E0489A` to `#FF6A2B`. If the app wants an accent colour, `#6A47FF` is the one to use.

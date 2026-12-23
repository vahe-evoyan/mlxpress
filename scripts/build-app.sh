#!/bin/bash
# Builds dist/MLXpress.app (Swift menu bar app + bundled Go engine).
# Usage: scripts/build-app.sh [--install]   (--install copies to ~/Applications
#        and the CLI to ~/.local/bin/mlxpress)
# Signing: ad-hoc by default. For a release, set
#   SIGN_IDENTITY="Developer ID Application: Name (TEAMID)"
# to sign with the hardened runtime and a secure timestamp (needed for
# notarization, see scripts/notarize.sh).
set -euo pipefail
# SwiftUI macros need the full Xcode toolchain, not just Command Line Tools
[ -d /Applications/Xcode.app ] && export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
cd "$(dirname "$0")/.."
VERSION=$(sed -n 's/^const version = "\(.*\)"/\1/p' main.go)
APP=dist/MLXpress.app

echo "→ engine (go)"
mkdir -p dist
go build -ldflags="-s -w" -o dist/mlxpress .

echo "→ app (swift)"
(cd app && swift build -c release --arch arm64 2>&1 | grep -vE '^\[[0-9]+/[0-9]+\]' || true)
BIN=$(cd app && swift build -c release --arch arm64 --show-bin-path)/MLXpress
[ -x "$BIN" ] || { echo "swift build failed"; exit 1; }

echo "→ bundle"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$BIN" "$APP/Contents/MacOS/MLXpress"
# different name: the default APFS volume is case-insensitive
cp dist/mlxpress "$APP/Contents/MacOS/mlxpress-cli"
# Asset catalog (icon kit in app/Assets.xcassets) -> Assets.car + AppIcon.icns
ACTOOL_LOG=$(xcrun actool app/Assets.xcassets --compile "$APP/Contents/Resources" \
  --platform macosx --minimum-deployment-target 26.0 --app-icon AppIcon \
  --output-partial-info-plist dist/assets-partial.plist --output-format human-readable-text 2>&1)
if echo "$ACTOOL_LOG" | grep -qiE "warning|error"; then echo "$ACTOOL_LOG"; fi
[ -f "$APP/Contents/Resources/Assets.car" ] || { echo "actool failed"; exit 1; }
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>MLXpress</string>
  <key>CFBundleDisplayName</key><string>MLXpress</string>
  <key>CFBundleIdentifier</key><string>org.evoyan.mlxpress</string>
  <key>CFBundleExecutable</key><string>MLXpress</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>CFBundleVersion</key><string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key><string>26.0</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundleIconName</key><string>AppIcon</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
SIGN_IDENTITY=${SIGN_IDENTITY:--}
SIGN_OPTS=()
if [ "$SIGN_IDENTITY" != "-" ]; then SIGN_OPTS=(--options runtime --timestamp); fi
# inside out: the engine first, then the app that seals it
codesign --force --sign "$SIGN_IDENTITY" ${SIGN_OPTS[@]+"${SIGN_OPTS[@]}"} "$APP/Contents/MacOS/mlxpress-cli"
codesign --force --sign "$SIGN_IDENTITY" ${SIGN_OPTS[@]+"${SIGN_OPTS[@]}"} "$APP"
codesign --verify --deep --strict "$APP"
echo "✓ $APP ($VERSION, signed: $SIGN_IDENTITY)"

if [ "${1:-}" = "--install" ]; then
  mkdir -p ~/Applications ~/.local/bin
  pkill -x MLXpress 2>/dev/null && sleep 1 || true
  rm -rf ~/Applications/MLXpress.app
  cp -R "$APP" ~/Applications/
  # replace, don't overwrite in place: a running copy keeps its old inode
  cp dist/mlxpress ~/.local/bin/mlxpress.new && mv -f ~/.local/bin/mlxpress.new ~/.local/bin/mlxpress
  echo "✓ installed ~/Applications/MLXpress.app and ~/.local/bin/mlxpress"
fi

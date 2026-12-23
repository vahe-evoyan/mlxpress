#!/bin/bash
# Notarizes and staples a Developer ID signed dist/MLXpress.app, then writes the
# release archive dist/MLXpress-<version>.zip and its .sha256.
#
# Credentials, one of:
#   NOTARY_PROFILE=<name>   a profile saved with `xcrun notarytool store-credentials`
#   NOTARY_KEY_PATH=<AuthKey_XXXX.p8> NOTARY_KEY_ID=<key id> NOTARY_ISSUER_ID=<issuer uuid>
#                           an App Store Connect API key (what CI uses)
set -euo pipefail
cd "$(dirname "$0")/.."
APP=${1:-dist/MLXpress.app}
fail() { echo "notarize: $*" >&2; exit 1; }

[ -d "$APP" ] || fail "$APP not found; run SIGN_IDENTITY=... scripts/build-app.sh first"
VERSION=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$APP/Contents/Info.plist")
SIG=$(codesign -dvv "$APP" 2>&1)
grep -q '^Authority=Developer ID Application' <<<"$SIG" || fail "$APP is not signed with a Developer ID Application certificate"
grep -q 'flags=.*runtime' <<<"$SIG" || fail "$APP is not signed with the hardened runtime"
codesign --verify --deep --strict "$APP"

if [ -n "${NOTARY_PROFILE:-}" ]; then
  CREDS=(--keychain-profile "$NOTARY_PROFILE")
elif [ -n "${NOTARY_KEY_PATH:-}" ] && [ -n "${NOTARY_KEY_ID:-}" ] && [ -n "${NOTARY_ISSUER_ID:-}" ]; then
  CREDS=(--key "$NOTARY_KEY_PATH" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER_ID")
else
  fail "set NOTARY_PROFILE, or NOTARY_KEY_PATH + NOTARY_KEY_ID + NOTARY_ISSUER_ID"
fi

ZIP=dist/MLXpress-$VERSION.zip
SUBMIT=$(mktemp -d)/MLXpress.zip
trap 'rm -rf "$(dirname "$SUBMIT")"' EXIT
ditto -c -k --keepParent "$APP" "$SUBMIT"

echo "→ notarizing MLXpress $VERSION (usually a few minutes)"
xcrun notarytool submit "$SUBMIT" "${CREDS[@]}" --wait --output-format json > dist/notary.json || true
STATUS=$(plutil -extract status raw -o - dist/notary.json 2>/dev/null || echo unknown)
if [ "$STATUS" != "Accepted" ]; then
  ID=$(plutil -extract id raw -o - dist/notary.json 2>/dev/null || true)
  [ -n "$ID" ] && xcrun notarytool log "$ID" "${CREDS[@]}" >&2 || cat dist/notary.json >&2
  fail "notarization status: $STATUS"
fi

echo "→ stapling"
xcrun stapler staple "$APP"
xcrun stapler validate "$APP"
spctl --assess --type execute -vv "$APP"

rm -f "$ZIP"
ditto -c -k --keepParent "$APP" "$ZIP"
(cd dist && shasum -a 256 "$(basename "$ZIP")" > "$(basename "$ZIP").sha256")
echo "✓ $ZIP ($(cut -d' ' -f1 "$ZIP.sha256"))"

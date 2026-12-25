#!/bin/bash
# The local verification gate. CI runs the same steps (.github/workflows/ci.yml),
# so green here should mean green there.
#
#   scripts/verify.sh          engine: gofmt, lint, vet, tests (race), agent config
#   scripts/verify.sh --app    also build the menu bar app bundle (needs Xcode)
#
# Tests never touch the real ~/.config/opencode, launchd agent or HF cache:
# they point the engine at temp dirs via HOME, HF_HUB_CACHE and
# MLXPRESS_OPENCODE_CONFIG.
set -euo pipefail
cd "$(dirname "$0")/.."

step() { printf '\n→ %s\n' "$*"; }

step "gofmt"
unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "needs gofmt:"; echo "$unformatted"; exit 1; }

step "go vet"
go vet ./...

step "golangci-lint"
if command -v golangci-lint >/dev/null; then
  golangci-lint run ./...
else
  echo "skipped: golangci-lint not installed (CI runs it; brew install golangci-lint)"
fi

step "go test -race"
# Count engine paths exercised by CLI tests and exclude shared test fixtures.
coverpkgs=$(go list ./... | grep -v '/internal/testenv$' | paste -sd, -)
mkdir -p dist && go test -race -count=1 -coverpkg="$coverpkgs" -coverprofile=dist/coverage.out ./... 2>&1 | tail -n 20
go tool cover -func=dist/coverage.out | tail -n 1

step "agent config"
scripts/check-agent-config.sh

step "site previews and discovery"
python3 scripts/check-site.py

step "actionlint"
if command -v actionlint >/dev/null; then actionlint; else echo "skipped: actionlint not installed (CI runs it)"; fi

if [ "${1:-}" = "--app" ]; then
  step "Swift formatting and tests"
  [ -d /Applications/Xcode.app ] && export DEVELOPER_DIR=${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}
  xcrun swift-format lint --strict --recursive app/Sources app/Tests
  swift test --package-path app

  step "app bundle"
  scripts/build-app.sh
fi

printf '\n✓ verify passed\n'

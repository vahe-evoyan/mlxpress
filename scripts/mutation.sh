#!/bin/bash
# Mutation testing for the Go engine with Gremlins (https://gremlins.dev).
# Slow and noisy by design, so it is NOT part of verify.sh or PR CI: run it
# before every release (the `mutation` workflow does the same on GitHub).
#
#   scripts/mutation.sh               full run, HTML report in dist/mutation.html
#   scripts/mutation.sh --diff main   only code changed since main
#
# Thresholds are floors, not targets: raise them when the numbers go up.
set -euo pipefail
cd "$(dirname "$0")/.."
GREMLINS_VERSION=${GREMLINS_VERSION:-v0.10.1}
EFFICACY=${EFFICACY:-85}
COVERAGE=${COVERAGE:-35}

if ! command -v gremlins >/dev/null; then
  echo "→ installing gremlins $GREMLINS_VERSION"
  go install "github.com/go-gremlins/gremlins/cmd/gremlins@$GREMLINS_VERSION"
  PATH="$(go env GOPATH)/bin:$PATH"
fi

mkdir -p dist
gremlins unleash \
  --threshold-efficacy "$EFFICACY" \
  --threshold-mutant-coverage "$COVERAGE" \
  --output dist/mutation.html \
  "$@"
echo "report: dist/mutation.html"

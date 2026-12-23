#!/bin/bash
# Is the thing you are about to verify the thing you just built?
# Reports: installed vs freshly built app binary, running process, engine
# version, server health. Exits 1 on a stale or missing install.
set -uo pipefail
cd "$(git rev-parse --show-toplevel)"
APP=~/Applications/MLXpress.app
rc=0
say() { printf '%-10s %s\n' "$1" "$2"; }

if [ -d "$APP" ]; then
  inst=$(shasum -a 256 "$APP/Contents/MacOS/MLXpress" | cut -c1-12)
  say app "installed $(defaults read "$APP/Contents/Info" CFBundleShortVersionString 2>/dev/null) ($inst)"
  if [ -f dist/MLXpress.app/Contents/MacOS/MLXpress ]; then
    built=$(shasum -a 256 dist/MLXpress.app/Contents/MacOS/MLXpress | cut -c1-12)
    if [ "$inst" != "$built" ]; then
      say STALE "dist/ build ($built) differs from installed; run scripts/build-app.sh --install"; rc=1
    fi
    newer=$(find app/Sources app/Assets.xcassets -newer dist/MLXpress.app/Contents/MacOS/MLXpress -type f | head -n 1)
    [ -z "$newer" ] || { say STALE "sources changed since last build ($newer)"; rc=1; }
  fi
else
  say MISSING "$APP; run scripts/build-app.sh --install"; rc=1
fi

pid=$(pgrep -x MLXpress | head -n 1)
if [ -n "$pid" ]; then
  say running "pid $pid since $(ps -o lstart= -p "$pid")"
  exe=$(ps -o comm= -p "$pid")
  case "$exe" in "$HOME/Applications/"*) ;; *) say WARN "running copy is $exe, not ~/Applications";; esac
else
  say running "no (open -a $APP)"
fi

cli="$APP/Contents/MacOS/mlxpress-cli"
[ -x "$cli" ] && say engine "$("$cli" version 2>/dev/null)"
if curl -s -m 2 -o /dev/null -w '%{http_code}' http://127.0.0.1:8090/v1/models | grep -q 200; then
  say server "up on :8090"
else
  say server "down"
fi
exit $rc

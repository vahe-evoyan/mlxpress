#!/bin/bash
# Screenshot the MLXpress main window (not the whole screen: other windows
# can hold private content). Usage: shot.sh <out.png> [window-title]
set -euo pipefail
out=${1:?usage: shot.sh <out.png> [title]}
title=${2:-}
id=$(swift - "$title" <<'SWIFT' 2>/dev/null
import CoreGraphics
let want = CommandLine.arguments.count > 1 ? CommandLine.arguments[1] : ""
let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
for w in list where (w[kCGWindowOwnerName as String] as? String) == "MLXpress" && (w[kCGWindowLayer as String] as? Int) == 0 {
    let name = w[kCGWindowName as String] as? String ?? ""
    if want.isEmpty || name.contains(want) { print(w[kCGWindowNumber as String]!); break }
}
SWIFT
)
[ -n "$id" ] || { echo "no MLXpress window on screen (open it from the menu bar extra)"; exit 1; }
screencapture -o -x -l"$id" "$out"
echo "$out (window $id)"

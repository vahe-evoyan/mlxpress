---
name: verify-mlxpress
description: "Prove an MLXpress change works in the real artifact: the installed menu bar app, the bundled engine CLI, the launchd server and opencode.json. Use before declaring an app or engine change done, for PR evidence (screenshots, CLI output), or for a regression sweep. Has the feature map of every surface and the gotchas of driving it."
---

# Verify MLXpress

The layout comes from poteto's [verification-skill-example](https://github.com/poteto/verification-skill-example): launch, doctor, drive, prove, clean up, plus a behavior-level feature map. The proof bar comes from pstack's prove-it-works principle (skill `principle-prove-it-works`).

## 1. Build and doctor

```bash
scripts/verify.sh --app                              # tests + bundle
scripts/build-app.sh --install                       # replace ~/Applications/MLXpress.app, relaunch needed
open ~/Applications/MLXpress.app
.claude/skills/verify-mlxpress/scripts/doctor.sh     # exit 1 = stale or missing install
```

Run `doctor.sh` before every capture. A screenshot of a stale build is not evidence. It compares the installed binary with `dist/`, flags sources newer than the build, and reports the running process, engine version and server health.

## 2. Pick the surface

Match the change to one or more files under [references/features/](references/features/README.md) and read only those. Each file answers the same four questions: what exists, how a user reaches it, how to drive it, and what lies.

## 3. Drive

Use the user path: menu bar extra → **Open MLXpress…** → sidebar pane → control. Drivers, best first:

1. **A GUI driver MCP or skill** (cua-driver, computer-use), if the session has one. Act on accessibility elements, not on pixels.
2. **Real clicks** (CGEvent) for SwiftUI controls that ignore accessibility press actions. The sidebar rows are the known case.
3. **`osascript` / System Events** to *read* the accessibility tree, and to set text field values (`set value of text field 1 of group 2 of toolbar 1 of window 1`). Synthetic keystrokes need Accessibility permission for the host terminal. If they're denied, don't retry: use one of the other routes and say what was blocked.
4. **The engine directly**, for state checks: `~/Applications/MLXpress.app/Contents/MacOS/mlxpress-cli <cmd> --json`. This is the same binary the app calls.

## 4. Prove

- **Screenshot only the app window:** `.claude/skills/verify-mlxpress/scripts/shot.sh out.png`. Never capture the full screen: other windows may hold private content, and full-screen shots must not be published.
- **Recordings:** `screencapture -v -V <secs> -R x,y,w,h out.mov`, launched with `nohup … & disown` so it outlives the shell. Show the trigger and the stable end state in the same recording.
- **Verify side effects, not only pixels:** `jq` the `opencode.json`, `curl -s 127.0.0.1:8090/v1/models`, the process start time after a restart, the blobs on disk, `lsappinfo info -only ApplicationType MLXpress`.
- Exercise every entry point the feature file lists, plus the success, cancel, error, empty and persistence paths the change can affect.
- If a path is unreachable (no network, no Accessibility permission, a 20 GB download), name it, say what blocks it, and cover the closest real path.

## 5. Clean up

- Restore every piece of user state you changed, byte for byte. Back it up first: `cp ~/.config/opencode/opencode.json "$TMP/"` and the launchd plist, then `cmp` both afterwards.
- Remove only the test models you pulled yourself. Never delete a model the user owns.
- Leave the server in the state you found it, and the app installed from the current build.

## Proof bar

Captures that only show "look, it opens" don't count. A proof drives the production user path and shows the result a skeptical reviewer would accept. Put it in the PR's **Evidence** section (skill `pr`).

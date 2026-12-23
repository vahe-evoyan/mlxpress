---
name: principle-fix-root-causes
description: "Apply when debugging. Trace each symptom to its root cause and fix it there; reproduce first, ask why until you reach it, resist nil-check guards that silence crashes."
---

# Fix Root Causes

When debugging, do not paper over symptoms. Trace every problem to its root cause and fix it there.

**Why:** Symptom fixes accumulate. Each workaround makes the system harder to reason about, and the real bug remains. Root-cause fixes are slower upfront but reduce total debugging time.

**Pattern:**
- Reproduce first (if you can't reproduce it, you can't verify your fix)
- Ask "why" until you hit the root cause
- Resist the urge to add guards (adding a nil check to silence a crash is a symptom fix)
- Check for the pattern, not just the instance (grep for the same pattern, fix all instances)
- When stuck, instrument. Don't guess (add logging, read the actual error)

**Restart bugs: suspect state before code**

Code doesn't change between runs. State does. When something "fails after restart," suspect stale persistent state first: config files, caches, lock files, serialized state. If clearing a state file restores behavior, prioritize state validation as the fix.

## In MLXpress

Adapted from [pstack](https://github.com/cursor/plugins/tree/main/pstack) (MIT, see `../LICENSE-pstack`).

State that breaks things across runs, so suspect it first:

- **launchd**: a stale agent (`launchctl print gui/$UID/com.local.mlx-lm-server`) or a plist edited without a bootout and bootstrap.
- **HF cache**: `.incomplete` blobs, a `refs/main` that points at a missing snapshot, and symlinks into the shared `hub/blobs/`. Remember that macOS `/var` is a symlink to `/private/var`.
- **opencode.json**: JSONC comments (the engine refuses them), a stale `.bak`, or OpenCode not restarted.
- **mlx-lm**: the uv tool's Python version, and an architecture that the installed mlx-lm doesn't support yet.
- **App**: a stale `~/Applications/MLXpress.app`, because `build-app.sh` without `--install` only builds `dist/`. Also the icon cache, which `killall Dock` refreshes.

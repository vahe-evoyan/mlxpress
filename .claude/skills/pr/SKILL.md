---
name: pr
description: "Use when writing or updating a pull request body for MLXpress (gh pr create / gh pr edit)."
metadata:
  credits:
    skill: pr
    author: Matt Pocock
    url: "https://github.com/mattpocock/skills/tree/main/skills/engineering/pr"
---

Use this template for the PR body. It matches `.github/pull_request_template.md`, and the `pr-body` workflow fails a PR whose body is missing any of the headings, the **Door** value, or the **Blast Radius** value.

```markdown
## Summary

<diagram, diff-sketch, or tree>

## Evidence

- **Before:** <screenshot/output/failing test run>
  **After:** <screenshot/output/passing test run>

## Merge Danger

**Door:** <one-way or two-way>

<optional: description>

**Blast Radius:** <one-word description>

<optional: potential ramifications of merge>
```

Open it with `gh pr create --body-file <file>`, never with an inline `--body` string, because backticks and `$` would be mangled by the shell.

## Sections

Skip all preambles and keep the prose brief. Use the domain language from [GLOSSARY.md](../../../GLOSSARY.md): *engine*, *app*, *library*, *pull*, *register*, *server default*, *HF cache*.

### Summary

Pick the smallest view that makes the key point clear.

- Show logic as pseudocode:

```text
pull(repo)
  if snapshot complete
    skip download
  hf download repo        # resumable, keeps partial files
  register in OpenCode
  test chat + tool call
```

- Show runtime control flow as a call tree. Cross the app → engine boundary explicitly, because it is a process boundary:

```text
LibraryView.delete (app/Sources/MLXpress/LibraryView.swift)
  Engine.run(["delete", id])        # spawns mlxpress-cli --json
    engine.DeleteModel              # internal/engine/local.go
      blobTargets
      os.RemoveAll(repoDir)
    engine.Unregister               # internal/engine/opencode.go
```

- Show UI structure as a view tree, including state and module boundaries that matter:

```text
<MainView> NavigationSplitView
  sidebar: List(selection: $pane)  Library | Discover | Server
  detail:  .id(pane)
    <LibraryView state:>
      <DownloadBar>                 floating, while state.download != nil
```

- Show file responsibility or a broad refactor as a shallow file tree:

```text
.
├── internal/engine/
│   ├── local.go      # HF cache scan, completeness and deletion
│   └── opencode.go   # opencode.json registration
└── app/Sources/MLXpress/
    └── Engine.swift  # runs the bundled CLI with --json
```

- Show component interaction with Mermaid:

```mermaid
sequenceDiagram
    participant App as MLXpress.app
    participant CLI as mlxpress-cli
    participant HF as Hugging Face
    participant OC as opencode.json
    App->>CLI: pull <repo> --json
    CLI->>HF: hf download
    CLI-->>App: progress events (JSON lines)
    CLI->>OC: register model
    CLI-->>App: done
```

- Use `diff` when the point is what changes and the surrounding shape already exists. Match the diff shape to the topic:

```diff
 engine.DeleteModel
   blobTargets(id)                 # resolved symlink targets
-  shared := HubDir()/blobs/
+  shared := EvalSymlinks(HubDir()/blobs)/
   remove targets under shared not used by other repos
```

```diff
 .claude/skills/
+├── pr/
+├── verify-mlxpress/
 └── tdd/
```

- Show the whole block when most of it is new, or when leaving out context would hide ownership or order.

#### Guidance

Place each visual next to the short text it supports. Keep only the calls, files, props, states and boundaries the reviewer needs. You might use one of these or several, but rarely all. Don't overwhelm the reader.

### Evidence

Show concrete evidence that the change works, as a before and after.

- **Screenshots are S-tier** for anything under `app/`. Drive the running app with the `verify-mlxpress` skill and attach the window or menu bar capture. Upload images by dragging them into the PR on GitHub, or link the CI artifact.
- **Execution evidence is A-tier.** For engine changes, show the test that failed before and passes after. Write it as pseudocode or as a `go test -run` line with its output. Then add a real CLI run against temp state, for example `MLXPRESS_OPENCODE_CONFIG=$(mktemp) go run . add <repo> --json`.
- **Paste the tail of `scripts/verify.sh`**, which shows the coverage line and `✓ verify passed`.
- If a path can't be exercised, such as a real 20 GB download, name it and say what you ran instead.

### Merge Danger

**Door.** A two-way door can be walked back cheaply; a one-way door can't. In MLXpress, these are one-way:

- anything that deletes from the HF cache (downloads are tens of GB)
- rewrites of the user's `opencode.json` or launchd plist without a backup
- a change in the on-disk formats or paths the engine reads, such as the plist location or provider keys

**Blast Radius.** Say who or what breaks if this is wrong, in one word, then optionally describe it. Typical values here:

- `engine`: CLI and TUI behavior, plus the app, since it calls the engine
- `app`: UI only
- `opencode`: models vanish from or misconfigure in OpenCode
- `server`: the launchd agent won't start, or serves the wrong default model
- `cache`: models re-download or leak disk
- `ci`: workflows only
- `none`: docs or agent config

---
name: interrogate
description: "Use for \"interrogate\", \"adversarial review\", \"multi-model review\", \"challenge this\", \"stress test this code\", \"find blind spots\", or \"tear this apart\". Several reviewers on different models challenge a diff from independent angles; the lead filters their findings into a verdict."
---

# Interrogate

Adapted from [pstack](https://github.com/cursor/plugins/tree/main/pstack) by Lauren Tan (MIT, see `../LICENSE-pstack`). The difference: pstack spreads reviewers across vendors in Cursor. Here they are the Claude models that the Agent tool's `model` parameter offers.

Spawn one read-only reviewer per model to adversarially review a change. Every reviewer gets the same prompt and rubric. The adversarial signal comes from model diversity, not from assigned personas. Agreement across models is the strongest signal. A finding from one model alone is worth reading but carries less weight.

The deliverable is a synthesized verdict. Do NOT apply changes automatically.

## Step 1: Scope

- If the user points at files or a diff, review that.
- On a branch, review `git diff main...HEAD`.
- Add the context reviewers need to judge the diff: the callers of changed functions, and the matching `*_test.go`.

## Step 2: Intent

Write one paragraph on what the change is trying to do. Draw it from the user's message, the commits, the PR body and the code. Reviewers challenge the execution, not the intent. If the intent is unclear, ask.

## Step 3: Spawn reviewers

In a single message, launch three `general-purpose` agents with different `model` values. Use `opus`, `sonnet` and `fable` by default; swap in `haiku` for a cheap pass on small diffs. Tell each one it is read-only.

Build each prompt from `references/reviewer-prompt.md`, filling in:

1. the intent
2. the diff or file contents
3. `references/rubric.md`
4. `references/code-quality-review.md`
5. the MLXpress lens below

### MLXpress lens

Add this to the rubric:

- Can the change write to the user's real `opencode.json`, launchd plist or HF cache from a test or a dry run?
- Does it make a one-way door (a delete, a config rewrite) easier to trigger by accident?
- Did logic land in Swift that belongs in the engine behind `--json`?
- Is the escaping of ids with dots or special characters in gjson paths (`esc`) preserved?
- Do server or launchd changes still work when the agent isn't loaded?

## Step 4: Synthesize

Parse all findings. Merge duplicates, noting which models raised each one. Mark consensus (two or more models) and disagreements.

## Step 5: Lead judgment

Read `references/lead-judgment.md`. You have context the reviewers lack, so use it. Put every finding in one bucket:

- **Act on**: real correctness, security or maintainability problems given the goal.
- **Consider**: legitimate, but the cost of fixing is unclear.
- **Noted**: valid but low impact now.
- **Dismissed**: wrong, nitpicky or missing context, with one line on why.

For each finding, list the models that raised it and a one-line rationale.

## Output

```markdown
### Intent
> ...

### Reviewers
- opus: N findings
- sonnet: N findings
- fable: N findings

### Act On
### Consider
### Noted
### Dismissed
### Agreement Map
```

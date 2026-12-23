#!/bin/bash
# Checks a PR body (stdin) against the `pr` skill template:
# Summary / Evidence / Merge Danger, a Door of one-way|two-way, a one-word
# Blast Radius, and no unfilled <placeholders> from the template.
#   gh pr view 12 --json body -q .body | scripts/check-pr-body.sh
set -uo pipefail
body=$(tr -d "\r")  # GitHub web edits use CRLF
fail=0
miss() { echo "✗ $*"; fail=1; }

for h in '## Summary' '## Evidence' '## Merge Danger'; do
  grep -qxF "$h" <<<"$body" || miss "missing heading: $h"
done
grep -qiE '^\*\*Door:\*\* *(one-way|two-way)\b' <<<"$body" || miss 'Door must be "**Door:** one-way" or "**Door:** two-way"'
grep -qE '^\*\*Blast Radius:\*\* *`?[A-Za-z]' <<<"$body" || miss 'Blast Radius needs a value, e.g. "**Blast Radius:** engine"'
grep -qiE '\*\*(Before|After):\*\* *[^<[:space:]]' <<<"$body" || miss 'Evidence needs a filled-in Before/After'
for p in '<diagram, diff-sketch, or tree>' '<screenshot/output/failing test run>' \
         '<screenshot/output/passing test run>' '<one-way or two-way>' '<one-word description>'; do
  grep -qF "$p" <<<"$body" && miss "template placeholder left in: $p"
done

if [ $fail = 0 ]; then echo "✓ PR body follows the pr skill template"; else
  echo; echo "See .claude/skills/pr/SKILL.md"; fi
exit $fail

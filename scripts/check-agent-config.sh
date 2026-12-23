#!/bin/bash
# Lints the agent configuration so skills can't silently rot:
#  - every .claude/skills/*/SKILL.md has front matter with `name` matching its
#    directory and a non-empty `description`
#  - every relative markdown link in AGENTS.md, GLOSSARY.md and the skills
#    points at a file that exists
#  - every workflow and script a skill tells an agent to run exists
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
err() { echo "✗ $*"; fail=1; }

[ -f AGENTS.md ] || err "AGENTS.md missing"
grep -qx '@AGENTS.md' CLAUDE.md 2>/dev/null || err "CLAUDE.md must import @AGENTS.md"

for d in .claude/skills/*/; do
  [ -f "$d/SKILL.md" ] || err "$d has no SKILL.md"
done

for f in .claude/skills/*/SKILL.md; do
  dir=$(basename "$(dirname "$f")")
  [ "$(head -n 1 "$f")" = "---" ] || { err "$f: no front matter"; continue; }
  fm=$(awk 'NR==1{next} /^---$/{exit} {print}' "$f")
  name=$(printf '%s\n' "$fm" | sed -n 's/^name: *//p' | tr -d '"')
  desc=$(printf '%s\n' "$fm" | sed -n 's/^description: *//p')
  [ "$name" = "$dir" ] || err "$f: name '$name' != directory '$dir'"
  [ -n "$desc" ] || err "$f: empty description"
done

# relative links: [text](path) or [text](path#anchor), skipping URLs and anchors
while IFS= read -r f; do
  base=$(dirname "$f")
  while IFS= read -r link; do
    case "$link" in http*|mailto:*|"") continue ;; esac
    [ -e "$base/$link" ] || err "$f: broken link $link"
  done < <(grep -oE '\]\([^)#[:space:]]+(#[^)]*)?\)' "$f" | sed -E 's/^\]\(//; s/\)$//; s/#.*$//')
done < <(find AGENTS.md GLOSSARY.md .claude/skills -name '*.md' 2>/dev/null)

# commands the skills promise
for s in scripts/verify.sh scripts/build-app.sh scripts/mutation.sh scripts/check-agent-config.sh \
         .github/workflows/ci.yml .github/workflows/mutation.yml .github/workflows/pr-body.yml \
         .github/workflows/release.yml scripts/notarize.sh \
         .github/pull_request_template.md; do
  [ -e "$s" ] || err "missing $s"
done

[ $fail = 0 ] && echo "agent config ok ($(ls -d .claude/skills/*/ | wc -l | tr -d ' ') skills)"
exit $fail

---
name: release
description: "Use when cutting an MLXpress release (bumping the version, tagging, publishing a GitHub release). Includes the mutation-testing gate, which runs only at release time."
---

# Release

Mutation testing is slow and noisy, so it doesn't run on PRs. It runs here, once per release, by hand. A release without a mutation run is incomplete.

## Steps

1. **Start clean on main.** Run `git switch main && git pull`. CI must be green on `HEAD`: `gh run list --branch main --limit 3`.
2. **Bump the version** in `main.go` (`const version = "X.Y.Z"`). The app's `CFBundleShortVersionString` is read from it at build time. Open a PR for the bump (skill `pr`; Door: two-way, Blast Radius: none).
3. **Run the mutation gate on the bump branch:**

   ```bash
   gh workflow run mutation.yml --ref <branch>
   gh run watch "$(gh run list --workflow mutation.yml --limit 1 --json databaseId -q '.[0].databaseId')"
   ```

   If you can't reach GitHub, run it locally with `scripts/mutation.sh`; it has the same thresholds and writes the report to `dist/mutation.html`.

4. **Read the result.** The job summary shows test efficacy, mutator coverage and the lived mutants. The HTML report is the `mutation-report` artifact.
   - **Below threshold** (the workflow fails): the tests regressed. Fix them before releasing (skill `tdd`). Don't lower the threshold to get green.
   - **LIVED mutants in code this release touched:** either kill them with a focused test, or note in the PR that they are equivalent mutants (for example `len(s) >= 10` vs `> 10` in `dateOnly`).
   - **Numbers went up:** raise the floors in `.github/workflows/mutation.yml` and `scripts/mutation.sh` in the same PR, so the ratchet holds.
5. **Merge, tag and publish:**

   ```bash
   git switch main && git pull
   git tag -a vX.Y.Z -m "MLXpress X.Y.Z" && git push origin vX.Y.Z
   gh release create vX.Y.Z --generate-notes \
     --notes "Mutation: efficacy N% · coverage M% (run <url>)"
   ```

   Put the mutation numbers in the release notes so the trend is visible across releases.

6. **Smoke-test the installed build** with `scripts/build-app.sh --install`, then the `verify-mlxpress` doctor plus [journeys](../verify-mlxpress/references/features/journeys.md) items 1 and 4.

## Current floors

These are the floors at the first run on 2026-12-23, when the run scored efficacy 89% (131 of 147) and coverage 36%:

| Metric | Floor |
|---|---|
| Test efficacy (killed / covered mutants) | 85% |
| Mutator coverage (covered / all mutants) | 35% |

Coverage is low by design: the TUI, network, launchd and download code isn't unit tested. That code is covered by `verify-mlxpress`.

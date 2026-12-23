---
name: release
description: "Use when cutting an MLXpress release (bumping the version, tagging, publishing a GitHub release, bumping the Homebrew cask). Includes the mutation-testing gate, which runs only at release time, and Developer ID signing and notarization."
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
5. **Merge and tag.** Pushing the tag starts `.github/workflows/release.yml`. It builds the app, signs it with the Developer ID certificate, notarizes and staples it, and publishes `MLXpress-X.Y.Z.zip` with its `.sha256` on a GitHub release. The tag message leads the release notes, so put the mutation numbers there:

   ```bash
   git switch main && git pull
   git tag -a vX.Y.Z -m "Mutation: efficacy N% · coverage M% (run <url>)" && git push origin vX.Y.Z
   gh run watch "$(gh run list --workflow release.yml --limit 1 --json databaseId -q '.[0].databaseId')"
   ```

   If notarization fails, the job prints Apple's log. Fix the cause and push a new patch tag; never re-point a published tag.

6. **Bump the Homebrew cask.** The tap's daily autobump opens the PR in `vahe-evoyan/homebrew-tap`; to do it now:

   ```bash
   gh workflow run autobump.yml -R vahe-evoyan/homebrew-tap
   ```

   Check that the PR's `brew test-bot` passes, then the user merges it. For the very first release, the cask doesn't exist on `main` yet: the branch `add-mlxpress` has it with a placeholder sha256. Put in the real version and `sha256` from the release's `.sha256`, then open that PR.

7. **Smoke-test the installed build.** In a clean VM (terminal-mac), run `brew install --cask vahe-evoyan/tap/mlxpress` and walk the [setup](../verify-mlxpress/references/features/setup.md) flow. On your own Mac, run `brew upgrade --cask mlxpress`, then the `verify-mlxpress` doctor plus [journeys](../verify-mlxpress/references/features/journeys.md) items 1 and 4.

## Signing setup (once)

The release workflow needs five repository secrets (`gh secret set NAME -R vahe-evoyan/mlxpress`):

| Secret | What it is |
|---|---|
| `MACOS_CERT_P12` | base64 of the **Developer ID Application** certificate and key, exported from Keychain Access as .p12 (`base64 -i cert.p12`) |
| `MACOS_CERT_PASSWORD` | the password chosen at export |
| `NOTARY_KEY` | base64 of an App Store Connect API key `AuthKey_XXXX.p8` (Users and Access → Integrations → Team Keys, role Developer) |
| `NOTARY_KEY_ID` | that key's ID |
| `NOTARY_ISSUER_ID` | the issuer ID shown above the keys list |

Check the setup without publishing: `gh workflow run release.yml` (manual runs keep the notarized zip as an artifact).

Locally: `SIGN_IDENTITY="Developer ID Application: …" scripts/build-app.sh`, then `NOTARY_PROFILE=<profile> scripts/notarize.sh`. Create the profile once with `xcrun notarytool store-credentials`.

Homebrew quarantines cask downloads, so an unsigned or unnotarized MLXpress would be blocked by Gatekeeper. Never ship a cask build that hasn't gone through `notarize.sh`.

## Current floors

These are the floors at the first run on 2026-12-23, when the run scored efficacy 89% (131 of 147) and coverage 36%:

| Metric | Floor |
|---|---|
| Test efficacy (killed / covered mutants) | 85% |
| Mutator coverage (covered / all mutants) | 35% |

Coverage is low by design: the TUI, network, launchd and download code isn't unit tested. That code is covered by `verify-mlxpress`.

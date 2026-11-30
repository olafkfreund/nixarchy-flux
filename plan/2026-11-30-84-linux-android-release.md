---
status: approved
issue: 84
spec: spec/2026-11-30-84-linux-android-release.md
coders:
  1: codex # Workflow conditions and Android task order need coordinated changes.
  2: codex # Change the release job graph and assembly together.
  3: codex # Align published artifact claims with the workflow.
reviewers:
  - agy # Review the draft against the approved release design.
  - agy # Review the complete diff independently of the Codex implementer.
files:
  - .github/workflows/build.yml
  - .github/workflows/release.yml
  - README.md
  - docs/releasing.md
  - docs/macos.md
  - docs/ios.md
  - docs/windows.md
  - plan/2026-11-30-84-linux-android-release.md
dependencies: []
---

# Linux and Android tagged releases

Stable release runs build and validate the Arch package and Android app. The release contains the Arch package and optional debug-symbol package, AUR recipe archive, signed Android APK, certificate report, SHA-256 manifest, and manifest signature. Keep the existing asset names, APK certificate and digest checks, and protected signing jobs. This change prepares v0.20.0. Tagging and publication require explicit authorization.

## Steps

1. **Restrict the reusable build to the release platforms.** In `.github/workflows/build.yml:16-25,100-158,161-233`, use the existing tag input to gate both Apple jobs off for tagged calls. Keep the existing iOS input and caller behavior. Preserve Arch and Android validation on both event paths. For tagged calls, run debug unit tests, lint, and debug APK build first, then the release APK build in a separate Gradle invocation. Match the PR checks' `--no-build-cache` isolation. Retain existing regular push and manual triggers and the regular Android invocation. Verify with `actionlint` and inspect the caller and both event paths against the final conditions. Check the tagged Gradle steps against `.github/workflows/check-android.yml` for command order, cache isolation, and the ABI checks after both APK builds.
2. **Restrict release assembly and publication.** In `.github/workflows/release.yml:194-329`, remove the iOS and Windows release jobs and their dependencies, artifact downloads, copy commands, and checksum patterns. Keep the Arch and AUR downloads and the verified APK and certificate report. Require the primary package and APK before emitting checksums, including when a debug-symbol package is present. Keep tag validation, the unsigned APK build and digest, APK alignment and certificate verification, signing, and release upload permissions as written. Verify with `actionlint`. Compare the `version`, `apk`, `apk-sign`, `sign`, and `publish` job bodies with `origin/master` and confirm that the `files` job depends on `version`, `build`, and `apk-sign`. Extract the actual **Prepare release files** Bash block, confirm it contains Bash variables, and supply `VERSION=0.20.0` and an isolated `GITHUB_OUTPUT`. Run it in temporary directories with and without a synthetic debug-symbol package. Verify `SHA256SUMS` with `sha256sum --check --strict`. Compare the manifest and staged filenames with `omarchy-flux-0.20.0-1-x86_64.pkg.tar.zst`, the optional debug-symbol package, `flux-android-0.20.0.apk`, `omarchy-flux-0.20.0-aur.tar.gz`, and `android-certificate.txt`. The staging directory also contains `SHA256SUMS`. Check that missing primary package or APK input fails before a checksum output is emitted. Use only fixtures, with no tag, signing credentials, or upload.
3. **Align the distribution guides.** Update release descriptions in `README.md:130-140` and `docs/releasing.md:9-18,277-322,337-354`. Update `docs/macos.md:42-51`, `docs/ios.md:72-85`, and `docs/windows.md:12-38` where they direct users to stable release assets. Point readers to the documented source build or CI artifact where one exists, and keep the platform-specific development instructions. Verify release-asset names against the assembly fixture and check that the edited guides no longer promise tagged Apple or Windows downloads.

## Tests

- `actionlint .github/workflows/build.yml .github/workflows/release.yml` and `git diff --check`.
- `python3 -I -m unittest discover -s scripts -p 'test_prepare_aur.py'` for the release package generator.
- `go test ./internal/release ./scripts/signsums` for updater asset names, checksums, and signature handling.
- Run the Bash assembly fixture in step 2 with `bash -e`, matching the default Linux shell invocation for the `files` job. [GitHub Actions shell defaults](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idstepsshell)
- After an authorized tag and the existing signing approvals, inspect the artifact list and verify `SHA256SUMS.sig`, all downloaded hashes, and the APK certificate as documented in `docs/releasing.md`.

## Rollback

Revert the workflow and guide changes through a PR before tagging. For an already published release, follow the existing tagged release procedure under explicit authorization and keep the signed assets consistent with their checksum manifest.

## Deviations

None yet.

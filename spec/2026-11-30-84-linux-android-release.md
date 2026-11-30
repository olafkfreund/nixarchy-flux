---
status: approved
issue: 84
intent: intent/2026-11-30-84-linux-android-release.md
---

# Linux and Android release workflow

## Design

Use the tag input in `.github/workflows/build.yml` to keep the macOS and iOS jobs out of tagged release runs. Keep the Arch and Android validation jobs on the tagged path. Run Android debug tests, lint, and the debug build before the separate release build in that path, using the invocation pattern verified by the Android PR workflow.

Remove the iOS and Windows release jobs and their dependencies from `.github/workflows/release.yml`. Assemble the Arch package, any Arch debug-symbol package, the AUR recipe archive, the signed Android APK, and the certificate report. Use the existing SHA-256 manifest, signing job, asset names, and release environment. The first release uses the existing pinned Android certificate and release public key.

Describe the published assets and available build paths in the release and installation documentation. Scope workflow edits to the tagged release path. Regular platform development builds retain their current triggers.

## Alternatives rejected

A separate release workflow would duplicate the tag validation, package builds, and signing flow. Building Windows and Apple assets and dropping them at upload would still run the platform jobs.

## Risks

Removing a job or download without updating its caller, artifact assembly, or checksum list can stop publication. Changing the package names or signature format can break the updater. Keep the current unsigned APK digest check, APK alignment and certificate verification, and both protected signing jobs.

## Verification

Run `actionlint` on both workflows. Check the job conditions for a tagged run and a regular build. Exercise release assembly with fixture artifacts and verify that every packaged file is listed in `SHA256SUMS`, with the Linux and Android asset names the updater expects. Run the package generator and release signature tests against fixtures. The signed release can be verified after an authorized tag and the existing release-environment approvals.

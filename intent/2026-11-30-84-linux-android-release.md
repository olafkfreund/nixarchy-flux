---
status: approved
issue: 84
author: olafkfreund
---

# Linux and Android release for v0.20.0

## Problem

The tagged release builds and ships Windows, macOS, and iOS artifacts. We can verify the Linux and Android deliverables for the first fork release.

## Proposed outcome

The tagged release runs the Linux and Android release jobs and publishes the tested Linux package, signed Android APK, AUR recipe archive, Android certificate details, and signed SHA-256 manifest. Flux can verify the release through its existing update checks.

## Affected users and systems

Flux users on Linux and Android, the fork's GitHub release workflow, and release maintainers.

## Constraints

The workflow change is scoped to tagged release packaging. Keep the existing APK certificate check, checksum signature, and release-environment approvals. Regular platform development workflows are outside this task. Tagging and publication require explicit authorization.

## Open questions

None.

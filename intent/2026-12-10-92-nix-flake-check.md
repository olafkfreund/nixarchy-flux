---
status: draft
issue: 92
author: olafkfreund
---

# Intent: Build the Nix flake in pull request CI

## Problem

No CI workflow builds the Nix flake. `check-linux.yml` builds and tests the
Go code and the QML views on Ubuntu, and `build.yml` builds the Arch
package and the APK, but nothing runs `nix build` or the flake's `checks`
(`nix/checks.nix`).

The Nix package runs the Go tests in the build sandbox, which differs
from Ubuntu: there is no network, no git, no real `HOME`, and the parent
folders of the build folder fail the approval key-file safety checks. So
v0.20.3 passed CI but failed `nix build`: four approval tests from #86
could not read a safe key file. It was found only when the NixOS config
was updated, and it needed a new tag (#91, v0.20.4).

The NixOS config (`olafkfreund/nixos_config`) installs Flux from this
flake's `master`, so a Nix break on `master` blocks every update of p620
and razer.

## Proposed outcome

- **O1.** A pull request that changes the Go code, `nix/`, `flake.nix`,
  `flake.lock` or the QML views builds `flux-core` and `flux` with Nix
  (which runs the Go tests in the sandbox) and runs the flake's `checks`
  for `x86_64-linux`, and fails when any of them fails.
- **O2.** A pull request that changes only other files (Android, website,
  docs) does not start the Nix job.
- **O3.** The check catches the v0.20.3 break: run against `nix/package.nix`
  without the #91 skips, it fails.

## Affected users and systems

Pull requests to `olafkfreund/nixarchy-flux`. One new or changed workflow
under `.github/workflows/`. No change to the code, the packages, the
release workflow or the NixOS config.

## Constraints

- Pin each action to a full commit SHA with its version in a comment, as
  the other workflows do (`docs/releasing.md`); Dependabot updates them.
- `permissions: contents: read`, `persist-credentials: false`, no secrets.
- Only `x86_64-linux`; `aarch64-linux` stays unbuilt in CI.
- Keep the run time reasonable: a binary cache for nixpkgs paths is fine,
  but no write access to a cache.

## Open questions

- Should `nix flake check` also run on pushes to `master` (and before a
  release tag), or only on pull requests? Recommendation: pull requests
  only, as `check-linux.yml` does, since `master` takes changes only
  through pull requests.

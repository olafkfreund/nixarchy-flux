---
status: approved
issue: 92
intent: intent/2026-12-10-92-nix-flake-check.md
---

# Spec: Build the Nix flake in pull request CI

## Design

A new workflow `.github/workflows/check-nix.yml`, `name: Nix PR checks`,
next to `check-linux.yml` and `check-android.yml`, with one job `nix` on
`ubuntu-latest`:

```yaml
on:
  pull_request:
    paths:
      - 'go.mod'
      - 'go.sum'
      - 'cmd/**'
      - 'internal/**'
      - 'scripts/**'
      - 'browser/**'
      - 'gui/omarchy/**'
      - 'gui/qml/**'
      - 'dist/**'
      - 'LICENSE'
      - 'nix/**'
      - 'flake.nix'
      - 'flake.lock'
      - '.github/workflows/check-nix.yml'

permissions:
  contents: read

jobs:
  nix:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@<same SHA as check-linux.yml> # v7.0.1
        with:
          persist-credentials: false
      - uses: cachix/install-nix-action@382a9ed9481c7c1f94f68b72ef105b3417c73877 # v32.1.0
      - name: Build the packages and run the flake checks
        run: nix flake check -L
```

- The path list is the package's `fs.unions` in `nix/package.nix:22-32`
  (the files the Nix build reads) plus the Nix files and the workflow
  itself. A change outside it cannot change the Nix build, so it starts no
  job (O2).
- `nix flake check` builds every `checks.x86_64-linux` output of
  `nix/checks.nix`: `flux-core` (with the Go tests in the sandbox and the
  `checkFlags` skips), `flux-gui`, `flux`, `default`, `nixos-module`,
  `hm-module`, `browser-extension` and `ldflags` (O1). Without
  `--all-systems` it checks only the runner's system and skips
  `aarch64-linux`.
- `install-nix-action` installs Nix with flakes enabled and uses
  `cache.nixos.org`; no cache is written, and no token or secret is used.
  The action is pinned to the commit of v32.1.0
  (`gh api repos/cachix/install-nix-action/git/ref/tags/v32.1.0`), and
  Dependabot's `github-actions` entry already covers the new file.
- `docs/releasing.md`'s workflow map gets a row for `check-nix.yml`, and
  `docs/development.md` names `nix flake check` as the local check for Nix
  changes, if it does not already.

## Alternatives rejected

- **Add a Nix step to `check-linux.yml`:** its path filter lacks `nix/**`
  and the flake files, and one slow step would hold up the Go and Qt
  results.
- **`nix build .#flux` only:** misses `flux-gui` alone, the NixOS and Home
  Manager module checks and the ldflags check that `nix/checks.nix`
  already defines.
- **Run on pushes to `master` and tags:** owner decision: pull requests
  only.
- **DeterminateSystems/nix-installer-action or a Cachix cache:** the cachix
  installer is small and common; a write cache needs a secret and is not
  needed for one build per PR.

## Risks

- **Run time:** the first run downloads Qt and Go from `cache.nixos.org`
  and builds Flux with its Go tests (`internal/core` takes about 40 s in
  the sandbox). Expected a few minutes; no cache between runs.
- **Sandbox-only flakes:** a test that is flaky only in the sandbox would
  now fail PRs. That is the point of the check; it would be skipped in
  `checkFlags` with a `shortcut:` note, as the existing ones are.
- **GitHub runner without KVM:** none of the checks are VM tests
  (`nix/checks.nix` uses `runCommand` and module evaluation only).

## Verification

- O1: the PR that adds the workflow changes `.github/workflows/check-nix.yml`,
  so the `nix` job runs on it and passes; its log shows `flux-core`'s
  `go test` lines and each check built.
- O2: a docs-only PR (or the earlier `android/**`-only PR #89 after this
  merges) lists no `nix` check; the path list is checked against
  `nix/package.nix:22-32`.
- O3: on the PR branch, a temporary commit restores `nix/package.nix`'s
  `checkFlags` from before #91; the `nix` job fails on
  `TestHelperPrintsTheReason`. The commit is then reverted on the branch
  and the job passes again. Locally,
  `nix flake check -L 'git+file:.?ref=refs/tags/v0.20.3'` also fails.

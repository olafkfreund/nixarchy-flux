---
status: approved
issue: 92
spec: spec/2026-12-10-92-nix-flake-check.md
tiers:
  1: "light — one new workflow file (~35 lines), checked by its own run on the PR and actionlint"
  2: "light — documentation: one bullet and one command in development.md, one row in releasing.md"
  3: "light — a temporary commit and its revert on the PR branch; the check is the job's red then green run"
reviewers:
  - codex (diff): "diff reviewer from a provider other than the implementer (Claude); no plan review because every step is light with a check"
files:
  - plan/2026-12-10-92-nix-flake-check.md
  - .github/workflows/check-nix.yml
  - docs/development.md
  - docs/releasing.md
  - nix/package.nix   # step 3 only: a temporary commit, reverted in the same PR
dependencies:
  - .github/workflows/check-nix.yml   # adds cachix/install-nix-action (uses: line)
---

# Plan: Build the Nix flake in pull request CI

Branch `ci/92-nix-flake-check` (worktree
`/home/olafkfreund/Source/GitHub/nixarchy-flux-92`), from `origin/master`.
The manager does all steps in this session, in order.

Approved decisions (from the spec):

- New workflow `.github/workflows/check-nix.yml`, `name: Nix PR checks`,
  job `nix` on `ubuntu-latest`, trigger `pull_request` only (owner
  decision), with these paths: `go.mod`, `go.sum`, `cmd/**`,
  `internal/**`, `scripts/**`, `browser/**`, `gui/omarchy/**`,
  `gui/qml/**`, `dist/**`, `LICENSE` (the `fs.unions` of
  `nix/package.nix:22-32`), plus `nix/**`, `flake.nix`, `flake.lock` and
  the workflow itself.
- `permissions: contents: read`; `actions/checkout` at the same SHA as
  `check-linux.yml` (`3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`)
  with `persist-credentials: false`;
  `cachix/install-nix-action@382a9ed9481c7c1f94f68b72ef105b3417c73877 # v32.1.0`;
  no secrets, no cache writes.
- One step: `nix flake check -L` (builds every `checks.x86_64-linux`
  output: `flux-core` with the sandboxed Go tests, `flux-gui`, `flux`,
  `default`, `nixos-module`, `hm-module`, `browser-extension`, `ldflags`;
  other systems are skipped).
- Docs: `docs/development.md` lists the new check under **Pull request
  checks** and names `nix flake check` as the local check for Nix changes;
  `docs/releasing.md`'s workflow map gets a `check-nix.yml` row.

Repo traps:

- Each `uses:` is a full commit SHA with its version in a comment
  (`docs/releasing.md`); Dependabot's `github-actions` entry covers the
  new file.
- Commit messages end with the session's attribution lines.

## Done when

| Outcome | Proven by | When |
|---|---|---|
| O1 a PR that changes the Go code, `nix/`, the flake files or the QML views builds `flux-core` and `flux` with Nix and runs the flake's checks, and fails when any fails | the `nix` job passes on this PR (it changes the workflow) and its log shows the `flux-core` `go test` lines and each check | pre-merge |
| O2 a PR that changes only other files does not start the Nix job | the `paths` list equals `nix/package.nix:22-32` plus the Nix files and the workflow (diff check); after merge, the next docs-only or `android/**`-only PR lists no `nix` check | post-merge |
| O3 the check catches the v0.20.3 break | step 3: the job fails on `TestHelperPrintsTheReason` with #91's skips removed, then passes after the revert; locally `nix flake check -L 'git+file:.?ref=refs/tags/v0.20.3'` fails | pre-merge |

## Steps

1. Add `.github/workflows/check-nix.yml` as decided → verify `actionlint
   .github/workflows/check-nix.yml` (or `nix run nixpkgs#actionlint --`)
   prints nothing; the `paths` entries compared by eye with
   `nix/package.nix:22-32`; after the push, the `nix` job runs on the PR
   and passes.
   Deps: none
   Traps: SHA pins with version comments.
2. `docs/development.md`: a bullet under `## Pull request checks` for the
   Nix PR checks, and under `## Package and workflow checks` the command
   `nix flake check -L` for Nix changes; `docs/releasing.md`: a
   `check-nix.yml` row in `## Workflow map` → verify `git diff --stat`
   shows only these two docs files, and the links resolve
   (`ls .github/workflows/check-nix.yml`).
   Deps: 1
   Traps: none
3. O3 proof on the PR: a commit that restores `nix/package.nix`'s
   `checkFlags` without #91's four test names; push; the `nix` job fails
   on `TestHelperPrintsTheReason`; then `git revert` it and push; the job
   passes → verify both run results with `gh run view` (record the run
   IDs); `git diff origin/master -- nix/package.nix` is empty at the end.
   Locally, `nix flake check -L 'git+file:.?ref=refs/tags/v0.20.3'` fails
   on the same test.
   Deps: 1
   Traps: the revert must be in the PR before merge; the temporary commit
   never lands on `master` alone (merge commit, not squash, keeps both;
   the net diff is empty).

## Post-merge

1. On the next PR that changes only `android/**` or docs, confirm no `nix`
   check is listed (`gh pr checks <n>`), and tick O2 on #92.

## Tests

- `actionlint .github/workflows/check-nix.yml` → no output.
- The `nix` job on the PR → red with the temporary commit, green after
  the revert.

## Rollback

Delete `.github/workflows/check-nix.yml` and revert the docs lines.
Nothing else depends on the workflow.

## Deviations

- Step 1 (diff review codex-diff r1 F1): the spec's path list followed
  only `flux-core`'s fileset (`nix/package.nix:22-32`); `flux-gui` has its
  own (`nix/package.nix:133-139`) with `gui/app`. The workflow adds
  `gui/app/**`, and `docs/development.md` names the Qt app sources.

## Evidence

- 1: `actionlint .github/workflows/check-nix.yml` → no output (exit 0); paths = `nix/package.nix:22-32` fileset (go.mod, go.sum, cmd, internal, scripts, browser, gui/omarchy, gui/qml, dist, LICENSE) plus nix/**, flake.nix, flake.lock and the workflow
- 2: `git diff --stat` → docs/development.md and docs/releasing.md only; `ls .github/workflows/check-nix.yml` → present (link target)
- 3 red: `gh run view 48561175697` (on 08898b8, #91 skips dropped) → failure: `--- FAIL: TestHelperPrintsTheReason`, `TestHelperPrintsNothingForSilentRows`, `TestHelperPrintsNothingWhenTheCallerStopsEarly`, `TestHelperPrintsTheTimeoutAtItsDeadline`
- 3: `git diff origin/master -- nix/package.nix | wc -l` → 0 after the revert 9aafac4
- 3: `nix flake check -L 'git+file:.?ref=refs/tags/v0.20.3'` → fails: `flux-core> --- FAIL: TestHelperPrintsTheReason`
- O3: `gh run view 48561175697` → failure on TestHelperPrintsTheReason with the #91 skips dropped
- O1: `gh run view 48560589248` (f037ed5) → success; log shows `flux-core> ok flux/internal/approve`, `ok flux/internal/core` and every `checks.x86_64-linux` derivation (flux-core, flux-gui, flux, default, ldflags, nixos-module, hm-module, browser-extension)
- 3: `gh run view 48563174976` (on the revert 9aafac4) → success
- 1: `gh run view 48563469168` (on e3cf527, with gui/app/**) → success

## Review triage

- codex-diff r1: 2 findings
- codex-diff r1 F1 [blocker] the paths miss `gui/app/**`, which flux-gui builds (nix/package.nix:133-139) => fixed (check-nix.yml paths, Deviations)
- codex-diff r1 F2 the evidence lacks the red run, the green run after the revert and the local v0.20.3 check => fixed (Evidence 3 red, 3, O3; green after the revert recorded below)

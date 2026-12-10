---
status: draft
issue: 86
spec: spec/2026-12-10-86-upstream-security-dnd.md
tiers:
  1: "light — 2 code files, about 30 lines, with a new unit test"
  2: "light — 1-line call fix plus a test and a doc line, existing test file"
  3: "heavy — approval (PAM) status and helper output; security-adjacent, Nix rules must survive the port"
reviewers:
  - codex (plan): "plan reviewer under agent-team mode; step 3 is heavy"
  - codex (diff): "diff reviewer from a provider other than the implementer (Claude)"
files:
  - plan/2026-12-10-86-upstream-security-dnd.md
  - internal/core/linklog.go
  - internal/core/linklog_test.go
  - internal/core/daemon.go
  - internal/desktop/dnd.go
  - internal/desktop/dnd_test.go
  - docs/features.md
  - internal/approve/helper.go
  - internal/approve/helper_test.go
  - internal/approve/reason.go
  - internal/approve/reason_test.go
  - cmd/flux/approve.go
  - cmd/flux/approve_test.go
  - cmd/flux/doctor.go
  - docs/approvals.md
  - docs/approve.md
dependencies: []
---

# Plan: Sync upstream IPC hardening, Omarchy isDnd and the approval fallback reason

Branch `sync/86-upstream-security-dnd`, from `origin/master`. Upstream is
`upstream` = `bjarneo/flux`. All steps are done by the manager in this
session, in order. No step is handed off: each is small and they are
sequential.

Approved decisions carried from the spec:

- O1 (IPC send buffer cap) is already in the fork (`2ca5aa1`,
  `internal/ipc/ipc.go:187-216`). No change to `internal/ipc`.
- From upstream `57e71f4` take only `internal/core/linklog.go`, its test and
  the two call sites. Do not take `herdrCoreNote` or the `doctor.go`,
  `ipc.go`, `ipc_test.go` or docs hunks of that commit. The fork's doctor
  already checks herdr-core (`cmd/flux/doctor.go:187-202`).
- For DnD, change `dndState` to `isDnd`. Do not re-add the
  `notifications.json` fallback that upstream `f719b33` keeps.
- Port `bc13430` (fallback reason). Keep every Nix rule of the fork's
  `flux-cli approve status`.

## Done when

| Outcome | Proven by | When |
|---|---|---|
| O1 fluxd caps the IPC send buffer and drops a stuck client | `go test ./internal/ipc` passes, unchanged code | pre-merge |
| O2 doctor prints the herdr-core line and fluxd logs link events | `go test ./internal/core -run 'Link'` passes, and `flux-cli doctor` prints the herdr-core line here | pre-merge |
| O3 fluxd reads Omarchy DnD on and off | `go test ./internal/desktop` passes, and the manual DnD check in Tests | pre-merge |
| O4 flux approve prints the reason of a password fallback | `go test ./cmd/flux ./internal/approve` passes, with the Nix case | pre-merge |
| O5 Go tests, vet and Qt view tests pass | `make test vet test-gui` passes | pre-merge |

## Steps

1. Link log lines with the device ID (O2).
   - `git checkout upstream/master -- internal/core/linklog.go internal/core/linklog_test.go`
     (both are new files that only `57e71f4` touches; confirm with
     `git log --format=%h upstream/master -- internal/core/linklog.go` →
     one commit).
   - `internal/core/daemon.go:1015`: `d.logf("link up: %s (%s) paired=%v", name, ip, paired)`
     → `d.logf("%s", linkUpLine(name, dev.ID, ip, paired))`. Confirm that
     `dev` is in scope there; if it is not, use the ID variable the
     function has and record it under Deviations.
   - `internal/core/daemon.go:1138`: `d.logf("link down: %s: %v", name, err)`
     → `d.logf("%s", linkDownLine(name, dev.ID, err))`. Keep the
     `if current { d.motionLinkDown(dev.ID) }` block above it.
   - Verify: `go test ./internal/core -run 'Link|Peer'`.
   Deps: none
   Traps: nothing in the repository parses the old lines (grep done at
   planning: only `session_test.go:628` has the text, in a sanitizer test
   that does not depend on the format). Keep device state in `fluxd`.

2. Read Omarchy DnD with isDnd (O3).
   - `internal/desktop/dnd.go:61`: `"dndState"` → `"isDnd"`.
   - `internal/desktop/dnd.go:108-110`: the `omarchyDND` comment names
     `notifications dndState`; change it to `notifications isDnd`.
   - To make the call testable without a shell: add a package variable
     `omarchyDndArgs = []string{"notifications", "isDnd"}` used at line 61,
     and in `internal/desktop/dnd_test.go` add
     `TestOmarchyDNDCall` that asserts the slice is
     `[notifications isDnd]`. shortcut: this pins the argument, not the
     shell's answer; the manual check in Tests covers the shell.
   - `docs/features.md`: apply the one-line DnD wording from `f719b33`
     (`git show f719b33 -- docs/features.md`), without its mention of
     `notifications.json`.
   - Verify: `go test ./internal/desktop`.
   Deps: none
   Traps: `isDnd` prints "on" or "off" like the old call, so `omarchyDND`
   stays as it is. Do not touch `Set` (`setDnd` works).

3. Approval fallback reason (O4).
   - `git cherry-pick -x bc13430`. The helper files
     (`internal/approve/helper.go`, `helper_test.go`, `reason.go`,
     `reason_test.go`), `cmd/flux/approve_test.go`, `cmd/flux/doctor.go`
     and `docs/approvals.md` apply cleanly. Two files conflict.
   - `cmd/flux/approve.go:260-283` conflict. Resolve to:
     - a new `func serviceUnsupported(s string) error` that holds the
       fork's rule: on Nix, polkit-1 returns
       `errors.New("polkit-1 is not supported on Nix")` and other services
       return nil; elsewhere it returns `checkServices([]string{s})`;
     - upstream's `serviceLine(s string, uses bool, unsupported error)`
       gets a 4th parameter `nix bool`. Its last line is the fork's hint:
       on Nix, `"%s does not ask the phone. To turn it on, set services.flux.approve.services in NixOS."`,
       elsewhere upstream's `sudo flux-cli approve enable` hint;
     - the status loop prints
       `serviceLine(s, pam.Uses(s), serviceUnsupported(s), nixBuild())`.
   - `cmd/flux/doctor.go` (clean hunk from `bc13430`): change its
     `checkServices([]string{"polkit-1"})` to
     `serviceUnsupported("polkit-1")`. Without this, a Nix build checks
     the Arch `/usr/lib` helper paths and prints a wrong "not installed"
     line. `approveDoctor` calls `serviceLine` with `nixBuild()`.
   - `cmd/flux/approve_test.go`: update upstream's `serviceLine` calls to
     pass `false`, and add one case with `nix = true` that expects the
     NixOS hint, and one that `approveDoctor` prints the
     "not supported on Nix" note for an enrolled user without the helper
     in its PAM file.
   - `docs/approve.md:409-465` conflict: keep the fork's text, and add
     upstream's new section with the reason table. Where it says
     `sudo flux-cli approve enable`, add the NixOS option as the fork's text
     does.
   - Verify: `go test ./cmd/flux ./internal/approve`, and
     `go build -ldflags "-X main.packager=nix" ./cmd/flux` builds.
   Deps: none
   Traps: read `docs/approve.md` before resolving. The helper must still
   fall back to the password in every row; the reason line is printed
   before the prompt and must not block or change the PAM return code.
   Do not change `internal/approve` beyond the cherry-pick. The 4 silent
   rows of upstream (no key file, sshd, another user, a stopped PAM
   caller) stay silent.

## Post-merge

None. The PR closes #86 with `Closes #86`.

## Tests

```bash
make test vet
make test-gui
go test ./internal/core ./internal/desktop ./internal/approve ./cmd/flux ./internal/ipc
```

Manual DnD check on this nixarchy machine, with the branch's `fluxd`
running and a paired phone, or with `flux-cli status` showing DnD:

```bash
omarchy-shell notifications setDnd on   # DnD shows on within ~2 s
omarchy-shell notifications setDnd off  # DnD shows off within ~2 s
```

Manual approval check: `flux-cli approve status` on this machine prints the
NixOS hint lines as before, and `flux-cli doctor` prints no wrong polkit-1
"not installed" line.

## Rollback

Revert the merge commit of the PR. No config, data or protocol changes.

## Deviations

None yet.

## Evidence

## Review triage

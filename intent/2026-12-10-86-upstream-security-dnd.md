---
status: approved
issue: 86
author: olafkfreund
---

# Intent: Sync upstream IPC hardening, Omarchy isDnd and the approval fallback reason

## Problem

Upstream `bjarneo/flux` is 81 commits ahead of our fork (tag v0.20.2, last
common commit f6ed4ac of 2026-11-09). A full merge conflicts in 27 files,
mostly in the Android Chats rework that we have not decided to take. A few
upstream changes apply to code we already ship on Linux:

- `57e71f4`: the IPC send buffer of `fluxd` has no cap, so a slow or stuck
  local client can grow its memory without bound. Upstream caps it, logs each
  link event, and adds a herdr-core line to `flux-cli doctor`.
- `f719b33` (#158): `fluxd` does not read Do Not Disturb from the Omarchy
  shell's `isDnd`, so DnD on a nixarchy desktop is not seen.
- `bc13430`: when a fingerprint approval falls back to the password, the user
  is not told why.

The two Android security fixes (`3ed01e5` notification answer checks,
`49dea5f` fingerprint prompt once) harden features we do not have
(`AgentAnswerActivity` and `ApproveAtOnce`, added in upstream WP3 and WP6).
They do not apply to the fork today.

## Proposed outcome

- **O1.** `fluxd` caps the send buffer for each IPC client, and a client that
  goes over the cap is dropped instead of growing the daemon's memory.
- **O2.** `flux-cli doctor` prints a herdr-core line when herdr-core is
  installed, and `fluxd` logs link events.
- **O3.** With Do Not Disturb on in the Omarchy shell, `fluxd` reports DnD as
  on, and as off when the shell turns it off.
- **O4.** When an approval falls back to the password, `flux approve` prints
  the reason.
- **O5.** The Go tests, `go vet` and the Qt view tests pass on the branch.

## Affected users and systems

Linux users of `fluxd`, `flux-cli` and `flux approve` (PAM) on nixarchy and
Omarchy desktops. Files: `internal/ipc`, `internal/core` (daemon, dnd,
linklog), `internal/desktop/dnd.go`, `internal/approve`, `cmd/flux`
(approve, doctor) and the matching docs. Android, Windows, macOS and iOS are
not touched.

## Constraints

- Keep our fork's changes. Each upstream commit is ported by cherry-pick,
  and conflicts are resolved toward our code.
- `internal/approve` is approval code: read `docs/approve.md` first. The
  change must not weaken the PAM path, and the fallback to the password must
  stay.
- Keep device state and network operations in `fluxd`.
- Do not change the CI workflows here. They belong to #84.

## Open questions

1. Do we want upstream's Android agent notification answer (WP3) and
   fingerprint-at-once (WP6) features? If yes, that is a separate task, and
   their security fixes `3ed01e5` and `49dea5f` must come with them.
2. The rest of the upstream changes (Android Chats/Settings rework, Qt
   device cards, CI action bumps) need their own decision later. This
   intent leaves them out.

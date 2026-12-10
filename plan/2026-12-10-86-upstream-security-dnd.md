---
status: approved
issue: 86
spec: spec/2026-12-10-86-upstream-security-dnd.md
tiers:
  1: "standard — 3 Go files, a new test, and 2 doc examples; over the light size"
  2: "light — 1-line call fix, a fake-shell test in the existing test file and a doc line"
  3: "heavy — approval (PAM) helper output and status; security-adjacent, Nix rules must survive, one fix on top of upstream"
  4: "light — 1 new test in ipc_test.go, no code change"
reviewers:
  - codex (plan): "plan reviewer under agent-team mode; step 3 is heavy"
  - codex (diff): "diff reviewer from a provider other than the implementer (Claude)"
files:
  - plan/2026-12-10-86-upstream-security-dnd.md
  - spec/2026-12-10-86-upstream-security-dnd.md   # O1/O4 verification corrected after plan review
  - internal/core/linklog.go
  - internal/core/linklog_test.go
  - internal/core/daemon.go
  - docs/tailscale.md
  - docs/zerotier.md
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
  - internal/ipc/ipc_test.go
dependencies: []
---

# Plan: Sync upstream IPC hardening, Omarchy isDnd and the approval fallback reason

Branch `sync/86-upstream-security-dnd`, from `origin/master`. Upstream is
`upstream` = `bjarneo/flux`. The manager does all steps in this session, in
order. No step is handed off: each is small and they are sequential.

Approved decisions carried from the spec:

- O1 (IPC send buffer cap) is already in the fork (`2ca5aa1`,
  `internal/ipc/ipc.go:187-216`). No change to `ipc.go`. Add only upstream's
  test, because the fork has no test that reads the buffer size.
- From upstream `57e71f4` take `internal/core/linklog.go`, its test, the two
  call sites and the test above. Do not take `herdrCoreNote` or the
  `doctor.go`, `ipc.go` or docs hunks of that commit. The fork's doctor
  already checks herdr-core (`cmd/flux/doctor.go:187-202`).
- For DnD, change `dndState` to `isDnd`. Do not re-add the
  `notifications.json` fallback that upstream `f719b33` keeps.
- Port `bc13430` (fallback reason). Keep every Nix rule of the fork's
  `flux-cli approve status`.

## Done when

| Outcome | Proven by | When |
|---|---|---|
| O1 fluxd caps the IPC send buffer and drops a stuck client | `go test ./internal/ipc -run 'WriterCapsSendBuffer\|SlowClient'` passes | pre-merge |
| O2 doctor prints the herdr-core line and fluxd logs link events | `go test ./internal/core -run LinkLines` passes, both daemon log sites call the formatters, and the branch `flux-cli doctor` prints the herdr-core version line while herdr-core runs | pre-merge |
| O3 fluxd reads Omarchy DnD on and off | `go test ./internal/desktop -run DNDShellCall` passes, and the manual DnD check in Tests | pre-merge |
| O4 flux approve prints the reason of a password fallback | `go test ./cmd/flux ./internal/approve` passes, with the Nix cases and the early-cancel case | pre-merge |
| O5 Go tests, vet and Qt view tests pass | `make test vet` and `make test-gui` with a Nix `QMLTESTRUNNER` pass | pre-merge |

## Steps

1. Link log lines with the device ID (O2).
   - Take the files pinned to the commit:
     `git checkout 57e71f4 -- internal/core/linklog.go internal/core/linklog_test.go`.
   - `internal/core/daemon.go:1015` (`dev` is declared at line 951):
     `d.logf("link up: %s (%s) paired=%v", name, ip, paired)`
     → `d.logf("%s", linkUpLine(name, dev.ID, ip, paired))`.
   - `internal/core/daemon.go:1138` (`dev` is the parameter of `receive`,
     line 1109): `d.logf("link down: %s: %v", name, err)`
     → `d.logf("%s", linkDownLine(name, dev.ID, err))`. Keep the
     `if current { d.motionLinkDown(dev.ID) }` block above it.
   - `docs/tailscale.md:129` and `docs/zerotier.md:129`: update the example
     line to the new format, `link up: Pixel 8 (<id>) <ip> paired=true`.
     The video scene `marketing/video/scenes/tailscale/desk.js:55-56` is
     left as it is (a recorded example, not a parser).
   - Verify: `go test ./internal/core -run 'LinkLines|Peer'`, and
     `grep -n 'linkUpLine\|linkDownLine' internal/core/daemon.go` → 2 lines.
   Deps: none
   Traps: nothing parses the old lines (only `session_test.go:628` has the
   text, in a sanitizer test that does not depend on the format).

2. Read Omarchy DnD with isDnd (O3).
   - `internal/desktop/dnd.go:61`: `"dndState"` → `"isDnd"`.
   - `internal/desktop/dnd.go:108`: the `omarchyDND` comment names
     `notifications dndState`; change it to `notifications isDnd`.
   - `internal/desktop/dnd_test.go`: add upstream's `fakeShell` helper and
     `TestDNDShellCall` from `f719b33` (`internal/desktop/dnd_test.go:78-103`
     there), without the `statePath` field (the fork's `DND` has none) and
     without `TestDNDShellCallFallback`. The fake shell checks the real
     arguments and answers `on`, then `off`, through `DND.Get()`.
   - `docs/features.md`: apply the one-line DnD wording from `f719b33`
     (`git show f719b33 -- docs/features.md`), without its mention of
     `notifications.json`.
   - Verify: `go test ./internal/desktop -run 'DND'`. Red first: run the new
     test before the one-word fix, and it must fail.
   Deps: none
   Traps: `isDnd` prints "on" or "off" like the old call, so `omarchyDND`
   stays as it is. Do not touch `Set` (`setDnd` works).

3. Approval fallback reason (O4).
   - `git cherry-pick -x bc13430`. The helper files
     (`internal/approve/helper.go`, `helper_test.go`, `reason.go`,
     `reason_test.go`), `cmd/flux/approve_test.go`, `cmd/flux/doctor.go`
     and `docs/approvals.md` apply cleanly. `cmd/flux/approve.go` and
     `docs/approve.md` conflict (confirmed with `git merge-tree`).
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
   - `internal/approve/helper.go` (fix on top of upstream): after
     `c.call("approve.request", ...)` fails, return `quiet(ErrTimeout)`
     when `ctx.Err()` is `context.Canceled` and `ErrTimeout` when it is a
     deadline, before `startReason(err)`, as the `approve.wait` branch
     does. Upstream maps a PAM caller that stops while the first request is
     open to the "fluxd does not answer" reason. Add to
     `internal/approve/reason_test.go` a case that cancels the context
     while the fake fluxd holds `approve.request`, and assert an error exit
     and no reason line. Record this as a deviation from upstream in the PR.
   - `cmd/flux/approve_test.go`: update upstream's `serviceLine` calls to
     pass `false`. Add tests that set `packager = "nix"` (restore it with
     `t.Cleanup`): `serviceUnsupported("polkit-1")` returns the Nix error,
     `serviceUnsupported("sudo")` returns nil, `serviceLine` with `nix`
     gives the NixOS hint, and `approveDoctor`, fed
     `serviceUnsupported("polkit-1")`, prints the "not supported on Nix"
     note for an enrolled user without the helper in its PAM file.
   - `docs/approve.md:409-465` conflict: keep the fork's text, including
     the fingerprint retry wording at line 420, and add upstream's new
     section with the reason table. Where it says
     `sudo flux-cli approve enable`, add the NixOS option as the fork's text
     does.
   - Verify: `go test ./cmd/flux ./internal/approve`;
     `go build -ldflags "-X main.packager=nix" -o "$SCRATCH/flux-nix" ./cmd/flux`
     and `"$SCRATCH/flux-nix" approve status` and `"$SCRATCH/flux-nix" doctor`
     (the branch binary, not the installed `flux-cli`); Android approval
     tests: `cd android && ./gradlew testDebugUnitTest --tests '*Approve*'`.
     Red first: the early-cancel test fails on the plain cherry-pick.
   Deps: none
   Traps: read `docs/approve.md` before resolving. The helper must still
   fall back to the password in every row; the reason line is printed
   before the prompt and must not block or change the PAM return code.
   The rows of no key file, sshd, another user and a stopped PAM caller
   stay silent.

4. Test the IPC send buffer cap (O1).
   - `internal/ipc/ipc_test.go`: add upstream's `TestWriterCapsSendBuffer`
     (`git show 57e71f4 -- internal/ipc/ipc_test.go`) after the fork's
     motion tests. Keep the fork's `motionHandler` and its tests.
   - Verify: `go test ./internal/ipc -run 'WriterCapsSendBuffer|SlowClient'`.
   Deps: none
   Traps: the kernel doubles the requested size; the upstream test allows
   for that. No change to `ipc.go`.

## Post-merge

None. The PR closes #86 with `Closes #86`.

## Tests

```bash
make test vet
QMLTESTRUNNER="$(nix build --no-link --print-out-paths nixpkgs#qt6.qtdeclarative)/bin/qmltestrunner" make test-gui
go test ./internal/core ./internal/desktop ./internal/approve ./cmd/flux ./internal/ipc
(cd android && ./gradlew testDebugUnitTest --tests '*Approve*')
```

The Makefile's default `/usr/lib/qt6/bin/qmltestrunner` does not exist on
this NixOS host; if the `nix build` path above has no `qmltestrunner`, use
the repository's dev shell and record the command under Evidence.

Manual DnD check on this nixarchy machine: note the current setting, run
the branch `fluxd` with `SyncDnd` on and a paired phone that accepts
`flux.dnd`, wait for the first poll, then:

```bash
omarchy-shell notifications setDnd on    # journal: "Do Not Disturb is on on this computer" within ~2 s
omarchy-shell notifications setDnd off   # journal: "... is off on this computer" within ~2 s
```

Wait for each line before the next toggle, then restore the noted setting.

## Rollback

Revert the merge commit of the PR. No config, data or protocol changes.

## Deviations

- Step 3: the Android approval tests (`./gradlew testDebugUnitTest --tests '*Approve*'`) could not run here: no Android SDK on this host ("SDK location not found"). Step 3 changes no Android file; CI's Android job runs them.
- Tests: the manual DnD check did not restart the user's running `fluxd` with a phone. A throwaway test (deleted after the run) called the branch `DND.Set` and `DND.Get` against the real Omarchy shell on this host and restored the original state (off). The `fluxd` poll-to-phone path is unchanged by this plan.
- Tests: `make test-gui` needs `QML_IMPORT_PATH` and `QT_PLUGIN_PATH` from the Nix `qtdeclarative` besides `QMLTESTRUNNER` on this host.
- Step 3 (after diff review): two more fixes on top of upstream bc13430 in `internal/approve`, beyond the one the plan named. `Run` prints no reason when the PAM caller cancelled, at any step (a failed `dial` after cancel printed "fluxd does not answer"); a helper deadline still prints the timeout line. fluxd's `unsupported` (a connected phone without approvals) gets its own fixed line, "Update Flux on the phone to approve.", instead of "not paired or not connected"; a row is added to the table in `docs/approve.md`. The cancel tests now cancel when the fake fluxd gets the target call, not after a 200 ms sleep.

## Evidence

- 1: `go test ./internal/core -run 'LinkLines|Peer'` → ok flux/internal/core
- 1: `grep -n 'linkUpLine\|linkDownLine' internal/core/daemon.go` → 1015, 1138
- O2: internal/core/linklog_test.go
- 2 red: `go test ./internal/desktop -run DNDShellCall` (before the fix) → FAIL dnd_test.go:50: isDnd on: got false, false
- 2: `go test ./internal/desktop` → ok flux/internal/desktop
- O3: `go test ./internal/desktop -run DNDShellCall` → ok
- 3 red: `go test ./internal/approve -run CallerStopsEarly` (plain cherry-pick of bc13430) → FAIL reason_test.go:219: Reason gives "fluxd does not answer, so the phone cannot get the request. Run: flux-cli doctor"
- 3: `go test ./internal/approve ./cmd/flux` → ok flux/internal/approve, ok flux/cmd/flux
- 3: `flux-nix approve status` (branch build, packager=nix) → "sudo does not ask the phone. To turn it on, set services.flux.approve.services in NixOS." and "polkit-1 cannot ask the phone: polkit-1 is not supported on Nix"
- 3: `flux-nix doctor` → "- polkit-1 cannot ask the phone: polkit-1 is not supported on Nix", no "not installed" line
- O4: internal/approve/reason_test.go
- 3 red: `go test ./internal/approve -run 'PrintsTheReason|CallerStopsBeforeFluxd'` (before the review fixes) → FAIL phone_without_approvals: output "The phone is not paired or not connected.", and CallerStopsBeforeFluxd printed "fluxd does not answer ..."
- 3: `go test -race -count=3 ./internal/approve` → ok flux/internal/approve
- O5: `make test vet` (after the review fixes) → exit 0
- 4: `go test ./internal/ipc -run 'WriterCapsSendBuffer|SlowClient' -v` → PASS TestSlowClientDoesNotBlock, PASS TestWriterCapsSendBuffer
- 4: mutation `sendBuffer = 4 << 20` → FAIL ipc_test.go:520: send buffer is 8388608 bytes, want 131072 or less (reverted)
- O1: `go test ./internal/ipc` → ok flux/internal/ipc
- O3: live `DND.Set`/`DND.Get` against omarchy-shell → "set on -> Get() on=true ok=true", "set off -> Get() on=false ok=true", restored to off
- O5: `make test vet` → exit 0, no FAIL
- O5: `QML_IMPORT_PATH=<qtdeclarative>/lib/qt-6/qml QT_PLUGIN_PATH=<qtdeclarative>/lib/qt-6/plugins QMLTESTRUNNER=<qtdeclarative>/bin/qmltestrunner make test-gui` → Totals: 99 passed, 0 failed
- O2: `flux-nix doctor` → "✓ herdr-core 0.1.21 runs, so the phone can show the agents of the herdr app"

## Review triage

- codex-plan r1: 7 findings
- codex-plan r1 F1 [blocker] spec O4 check required a reason for a missing key file, but upstream keeps that row silent => fixed (spec Verification O4 corrected, spec back to draft)
- codex-plan r1 F2 [blocker] stopped PAM caller during approve.request yields the "fluxd does not answer" reason => fixed (step 3 helper fix and early-cancel test)
- codex-plan r1 F3 [blocker] O1 check cannot establish the buffer cap, no Buffer test in the fork => fixed (step 4 adds TestWriterCapsSendBuffer)
- codex-plan r1 F4 [blocker] O3 slice test does not exercise DND.Get, manual check underspecified => fixed (step 2 fake-shell TestDNDShellCall, manual check rewritten)
- codex-plan r1 F5 manual Nix checks use the installed CLI, doctor test fed a literal error => fixed (step 3 builds to an explicit path, tests use packager=nix and serviceUnsupported)
- codex-plan r1 F6 Android approval tests missing, Qt runner path is Arch-only => fixed (step 3 verify and Tests)
- codex-plan r1 F7 step 1 undercounts files and misses doc examples => fixed (step 1 tier standard, docs/tailscale.md and docs/zerotier.md added)
- codex-diff r1: 5 findings
- codex-diff r1 F1 cancel before the first RPC (failed dial) still prints "fluxd does not answer" => fixed (Run print guard on context.Canceled, TestHelperPrintsNothingWhenTheCallerStopsBeforeFluxd)
- codex-diff r1 F2 fluxd "unsupported" (phone without approvals) mapped to "not paired or not connected" => fixed (reasonUpdate, test row, docs/approve.md row)
- codex-diff r1 F3 Android approval tests not run, and the Android PR check does not trigger for this diff => deferred: #86 owner accepted; no android/ or internal/proto/ change, and the Build workflow on the master push runs :app:testDebugUnitTest (a manual dispatch would also run the macOS and iOS jobs)
- codex-diff r1 F4 O3 checked by DND.Set/Get on the real shell, not through the branch daemon and a phone => rejected: owner accepted the live DND.Set/Get check on this host; fluxd's poll path is unchanged and a daemon run would restart the owner's fluxd
- codex-diff r1 F5 cancel tests used a 200 ms sleep to pick the RPC in flight => fixed (fake fluxd seen channel; both cancel tests cancel on the target call)

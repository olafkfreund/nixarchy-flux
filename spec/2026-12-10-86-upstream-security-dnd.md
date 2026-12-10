---
status: approved
issue: 86
intent: intent/2026-12-10-86-upstream-security-dnd.md
---

# Spec: Sync upstream IPC hardening, Omarchy isDnd and the approval fallback reason

## Findings that shape the design

A trial cherry-pick of each upstream commit onto `origin/master` (74322e2)
conflicts in every commit. Reading the conflicts showed:

| Upstream | Already in the fork | Still missing |
|---|---|---|
| `57e71f4` IPC send buffer cap | Yes: `2ca5aa1`, `internal/ipc/ipc.go:189-216`, the same 64 KiB, and `writeTimeout` (5 s, line 187) drops a client that reads nothing | Nothing |
| `57e71f4` link event log | Yes: `internal/core/daemon.go:1015` and `:1138` log link up and down | The device ID in both lines, and no `: <nil>` when a link closes without an error |
| `57e71f4` herdr-core in doctor | Yes, and more: `cmd/flux/doctor.go:187-202` connects to herdr-core and prints its version | Nothing. Upstream's `herdrCoreNote` says "Flux reads only the herdr server", which is false for the fork |
| `f719b33` isDnd | No. `internal/desktop/dnd.go:59` calls `omarchy-shell notifications dndState` | The call. On this machine `dndState` prints "Function not found." and `isDnd` prints `off`, so the fork reports DnD as unknown on every poll |
| `bc13430` fallback reason | No | The helper's reason line, `serviceLine`, the polkit-1 doctor line and the docs |

So O1 is already true, and O2 needs only the log line format.

## Design

1. **Link log lines (O2).** Add `internal/core/linklog.go` with `linkUpLine`
   and `linkDownLine`, and its test, from `57e71f4`. Use them at
   `daemon.go:1015` and `:1138`. Keep the fork's `d.motionLinkDown(dev.ID)`
   call before the down line. Leave `ipc.go`, `ipc_test.go`, `doctor.go`
   and the `57e71f4` docs alone.
2. **isDnd (O3).** In `internal/desktop/dnd.go:59`, change `dndState` to
   `isDnd`, and fix the `omarchyDND` comment (line 111). The output stays
   "on" or "off", so `omarchyDND` does not change. Add a test that records
   the arguments through `dndCommand` (if the test file already has a fake)
   or a comment-level check of the argument. The `docs/features.md` line
   from `f719b33` comes along.
3. **Fallback reason (O4).** Cherry-pick `bc13430`. Its helper files
   (`internal/approve/helper.go`, `reason.go` and their tests) apply
   cleanly. Resolve `cmd/flux/approve.go` by adding the fork's Nix rules to
   upstream's `serviceLine` as a `nix bool` parameter:
   - polkit-1 on Nix is "not supported on Nix", as now;
   - on Nix, `checkServices` is skipped, as now;
   - the "turn it on" hint names `services.flux.approve.services` on Nix and
     `sudo flux-cli approve enable` elsewhere, as now.
   `approveDoctor` passes the same flag. Port upstream's `approve_test.go`
   cases and add one Nix case. In `docs/approve.md`, keep the fork's text
   and add upstream's new reason table.

## Alternatives rejected

- **Merge `upstream/master`.** 27 conflicting files, most in the Android
  Chats rework that the intent leaves out.
- **Take upstream's whole `getOmarchy` with the `notifications.json`
  fallback.** The fork removed that file reader in `08c714d`, and nixarchy
  ships an Omarchy shell that answers `isDnd`. Re-adding about 60 lines for
  older shells we do not ship is not needed.
- **Take `herdrCoreNote`.** Its message is wrong for the fork, which already
  follows herdr-core as the `herdr-app` session.
- **Cherry-pick `57e71f4` whole.** Its only missing part is the log format.

## Risks

- The approval status text on Nix could change by mistake. This is covered
  by the Nix test case in step 3. Only `flux-cli approve status` and
  `flux-cli doctor` output change. The PAM path does not.
- An Omarchy shell older than `isDnd` reports DnD as unknown. The fork
  already does that today with `dndState`, so nothing gets worse.
- Journal readers that parse `link down: <name>: <err>` see a new format.
  Nothing in the repository parses it (to be confirmed with grep in the plan).

## Verification

- O1: no change to `ipc.go`. Add upstream's `TestWriterCapsSendBuffer`
  (it reads `SO_SNDBUF` after `newWriter`), so the cap from `2ca5aa1` has a
  test; the existing `TestSlowClientDoesNotBlock` covers the dropped client.
- O2: `go test ./internal/core -run Link` passes, and `flux-cli doctor`
  still prints the herdr-core line when herdr-core runs.
- O3: `go test ./internal/desktop` passes. On this machine,
  `omarchy-shell notifications setDnd on` makes `fluxd` report DnD on within
  one poll (2 s), and `setDnd off` makes it report off.
- O4: `go test ./cmd/flux ./internal/approve` passes, including the Nix
  `serviceLine` case. The helper prints the reason before the password
  prompt when fluxd refuses or does not answer the request, and prints
  nothing when there is no key file, for sshd, for another user, or when
  the PAM caller stops (also while the first request is still open).
- O5: `go vet ./...`, `go test ./...` and the Qt view tests from
  `docs/development.md` pass.

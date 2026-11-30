---
status: approved
issue: 82
spec: spec/2026-11-30-82-flux-reliability.md
coders:
  1: codex
  2: codex
  3: codex
  4: manager
  5: codex
  6: manager
reviewers:
  - agy
  - codex
---

# Flux reliability and companion implementation

Preserve trusted delivery and on-disk state, ship existing call controls through supported surfaces, and add focused PR tests. Windows and Apple work is excluded.

## Steps

1. `cmd/fluxd/main.go`, `internal/ipc/ipc.go`, and daemon regression tests. Claim singleton ownership before startup changes shared state. Check both concurrent startup and normal restart. This is a prerequisite for safe outbox cleanup. Reuse stale-part cleanup for the download directory so isolated profiles sharing it keep each other's fresh partials.
2. `internal/core/outbox.go`, `storage.go`, `resume.go`, and matching tests. Preserve unmatched queue snapshots privately through repeated restarts and prevent automatic activation after a new pairing. Preserve explicit unpair cleanup. Isolate unreadable records, reclaim only identifiable orphan payloads, and cap final archive names. Journal the candidate and verified file identity before publishing without replacing an existing file. Reconcile interruption using that identity and the expected digest. Test recovery, a competing destination, and retry.
3. `internal/core/clipboard.go`, `clipboard_test.go`, `share.go`, `daemon.go`, `telephony.go`, and `telephony_test.go`. Recheck current clipboard policy on queued sync writes while retaining generic text sharing. Keep media paused until all active calls finish, preserving the existing conservative disconnect behavior. Check worker ordering, reliable link-drop cleanup, and two phones with fake media.
4. `cmd/flux/`, Android call packets and reconnect reporting, `internal/core/api.go`, `device.go`, shared QML, standalone Qt, and call documentation. Add CLI and incoming-call controls using existing IPC and Android capability. Carry actual call permission as optional `actionsAllowed` in call state, retain older peers, and show observed state. A reconnect sends the current call through the same ordered reporting path. Display capability and permission cues in existing UI. Add a Qt file picker fallback when the helper is absent. Run CLI, offscreen QML and Android checks. Verify live handset transitions where available.
5. `.github/workflows/`, test fixtures and `docs/development.md`. Add focused PR gates for Linux Go and Qt plus existing Android checks for relevant paths. Build Android debug and release separately without reused task outputs because a hosted run with both variants in one invocation reported JVM linkage errors. Remove hard-coded system tool paths in NixOS tests. Run the full Go suite and QML checks. The assigned reviewer checks workflow scope and release isolation.
6. `browser/`, `docs/browser.md` and the release guide as needed. Package Firefox with its existing extension ID and document permanent signed installation. Keep temporary installation for development. Prepare artifact and signature verification for the fork's first release. Record any signing access or physical-device verification that cannot be performed.

Windows and Apple code, test workflows, and distribution are outside this change. Bluetooth LE remains deferred.

## Tests

Run `make build-go test vet`, the QML suite with the installed Qt runner, the existing Android unit/lint/build commands with an SDK, and browser packaging. Verify new cases with the focused tests added in the matching steps. Use temporary XDG paths for daemon tests.

## Rollback

Revert code by step. Preserve original and recovered transfer files when rolling back. Recovery changes must keep the existing on-disk records readable or retain unresolved records separately without sending them automatically.

## Deviations

- Step 2 also updates `docs/workflows.md` with recovery instructions for held outbox snapshots.
- Step 5 also updates `README.md` to describe the new PR checks. Android debug tests and release packaging run separately after a hosted combined run reported JVM linkage errors.
- Step 6 verification used a staged Linux install, the release checksum and signature tests, and Firefox lint and archive checks. Physical Android call checks, a Mozilla-signed Firefox XPI, and verification of a published fork release remain pending. The fork release requires a merged commit and the existing release-environment approval. A signed XPI requires access to the Mozilla add-on ID.

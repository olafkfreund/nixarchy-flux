---
status: approved
issue: 82
intent: intent/2026-11-30-82-flux-reliability.md
---

# Flux reliability and companion design

## Design

Reserve the daemon instance before startup can touch persistent state. Keep unresolved outbox records and their snapshots private across restarts. A damaged or missing trust store cannot cause a saved job to auto-send after a fresh pairing. Preserve explicit unpair cleanup. Isolate malformed records, reclaim only identifiable orphan payloads after claiming ownership, and fit the archive extension within the wire name limit. Recover interrupted receive publication using the existing transfer identity, expected digest, and reserved destination.

Check the per-device clipboard policy when a queued sync write executes. Preserve explicit generic text sharing. Track one media pause over all active phone calls. Use the existing call IPC, device capabilities, and current call ID for CLI and desktop actions. Keep asynchronous handset state authoritative and show no success before the observed outcome. Expose permission or connection requirements in existing device UI. Add a native Qt chooser when the Omarchy helper is unavailable and retain the existing shared backend contract.

Add fast Linux PR checks and run the existing Android build and tests on relevant PR paths. Repair local fixture dependencies for NixOS under #79. Use the existing release jobs and signature verification for a clean install smoke test. Support persistent Firefox use through a signed packaged extension and keep temporary loading for local development.

## Alternatives rejected

A new queue database adds a migration where existing records can support recovery. Introducing a new phone protocol for call actions duplicates an existing method. Running the entire release matrix on every change uses the minutes the existing workflow is designed to save.

## Risks

A restarted process could publish or discard a file twice if its durable record and filesystem operation disagree. Issuing an action and observing a call transition are separate events. OS permissions and hardware constrain verification. Windows and Apple changes are excluded. Signing and publication require existing release and browser distribution access.

## Verification

Add narrow regression tests for duplicate startup, trust and outbox recovery, interrupted publication, long names, permission revocation, and overlapping calls. Run Go build, race tests and vet, offscreen QML, Android checks where the SDK is available, and browser package checks. Verify handset outcomes and signed distribution in their target environments.

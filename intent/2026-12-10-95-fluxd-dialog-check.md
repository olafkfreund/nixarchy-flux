---
status: approved
issue: 95
author: olafkfreund
---

# Intent: Check the dialog in fluxd before typing an answer

## Problem

Flux for Android answers a blocked agent from the dock in its thread and,
since #89, from its notification. Before it sends, the phone reads the
pane, works out the dialog (question, lines, choices) and its ID, and
sends only when the ID is the one the user saw.

`fluxd` then types what it gets (`internal/core/herdr.go`, the `keys` and
`prompt` kinds of `handleHerdr`) without looking at the pane. Between the
phone's read and the typing there is a gap: the read's round trip, the
phone's checks and the send's round trip. If someone answers on the
computer in that gap, and the agent asks its next question, the phone's
keys answer that next question. A "1" meant for "Run the tests?" can
become "Yes" to "Delete the branch?".

All dialog parsing (`findChoices`, `findMenuChoices`, `agentAsk`,
`parseDialog`, `dialogId`) exists only in Kotlin. `fluxd` has no notion of
a dialog.

## Proposed outcome

- **O1.** When the agent's dialog changed between the phone's read and the
  send, `fluxd` types nothing and the phone gets an error it shows as
  "The question changed. Pick again." (dock) or opens the thread with that
  line (notification).
- **O2.** When the dialog did not change, an answer from the dock or the
  notification still goes through, with no extra wait a user notices
  (one more pane read in `fluxd`, no extra round trip).
- **O3.** Phone and `fluxd` derive the same dialog ID from the same pane
  text, proven by shared test vectors that both test suites run.
- **O4.** A phone that sends no dialog ID and a `fluxd` that does not know
  the field keep working together as today, in both directions (an older
  phone with a newer computer, a newer phone with an older computer).

## Affected users and systems

- `fluxd` (`internal/core/herdr.go`), on every computer with
  `herdr_control = true`.
- Flux for Android: `Herdr.kt` (`sendKeys`, `sendPrompt`),
  `AgentDialogs.kt`, `AgentAnswerActivity.kt`, the dock in
  `AgentScreens.kt`.
- The Flux protocol (`docs/` protocol notes for `flux.herdr`).
- iOS and macOS clients only if they send `keys` or `prompt` answers;
  they keep working without the field (O4).

## Constraints

- Must not type into a pane on a mismatch: fail closed.
- Must not add a round trip to the answer path.
- The check runs in the same `fluxd` step that types, so nothing between
  the check and the typing can change the pane unseen by `fluxd`, as far
  as herdr allows.
- No secrets or pane text in logs beyond what `fluxd` logs today.
- Keep device state and network operations in `fluxd` (AGENTS.md).
- Android is verified in CI only (no local SDK).

## Open questions

1. Where the parser lives: port the dialog parser to Go and share test
   vectors (fluxd checks the ID itself), or have the phone send a digest
   of the raw pane lines it read and `fluxd` compare that digest with a
   fresh read (no parser in Go, but any new output line, even a spinner,
   counts as a change). The spec will compare both.
2. For an older phone that sends no ID: keep today's behaviour for all
   answers (recommended, O4), or refuse unchecked answers that come from
   a notification.
3. Scope: only the notification answers, or the dock answers too
   (recommended: both, they share `sendKeys` and `sendPrompt`).

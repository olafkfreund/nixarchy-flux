---
status: approved
issue: 89
author: olafkfreund
---

# Intent: Answer an agent from its notification on Android

## Problem

On the fork's Android app, a blocked herdr agent posts a notification, but
the user cannot answer it there: they must open Flux, find the thread and
pick the choice. For a short question ("1. Yes / 2. No") that is several
taps for one answer.

Upstream `bjarneo/flux` added this in its phase 1 (WP3: `608546a`,
`ea8bb86`) and later fixed a security gap in it (`3ed01e5`: the answer path
did not match its documented checks). Issue #86 left it out because the
fork did not have the feature. A trial cherry-pick onto `master` conflicts
in `AgentScreens.kt` (1 line), and in `AgentAnswerActivity.kt` and
`docs/herdr.md` where upstream's text moved between the commits.

Upstream's WP6 (open the fingerprint check at once, `6b21af5`, with its fix
`49dea5f`) is not ported: the fork already has its own Fingerprint first
(#68), a per-computer switch that opens the prompt from a tap. The owner
decided to keep that design (2026-12-10).

## Proposed outcome

- **O1.** With Agent control on, the notification of a blocked agent shows
  the question, with 1 action per choice for 2 or 3 numbered choices, a
  **Reply** action for a question without numbered choices, and no action
  for 4 or more choices or with Agent control off.
- **O2.** Flux sends an answer from the notification only after the phone
  is unlocked (Android 12+), and only when the agent still shows the same
  question (same dialog ID). Otherwise it sends nothing and opens the
  thread with "The question changed. Pick again." A closed link or a read
  over 3 seconds also sends nothing and opens the thread.
- **O3.** On Android 10 and 11, a notification action opens the thread and
  sends nothing by itself.
- **O4.** The Android unit tests (including the ported `AgentDialogsTest`
  and `AgentNoticeTest`), lint and the debug build pass in CI, and the Go
  tests still pass.

## Affected users and systems

Flux for Android users who use herdr agents. Files under
`android/app/src/main` (manifest, `core/`, `ui/`) and their tests,
`docs/herdr.md`. No change to the approval code, `ApproveActivity`, Fingerprint first,
`fluxd`, the protocol (`internal/proto`), the desktop apps or iOS.

## Constraints

- The security fix `3ed01e5` comes in the same change as the feature,
  never without it.
- Do not port WP6 (`6b21af5`, `49dea5f`); keep the fork's Fingerprint first.
- Keep the fork's Android screens; do not take upstream's Chats/Settings
  rework (WP5, WP9, WP15-18) to make the port apply.
- This host has no Android SDK. The Android checks run in CI (the Android
  PR check runs on changes under `android/**`).

## Open questions

None. The placement of the WP6 switch no longer applies.

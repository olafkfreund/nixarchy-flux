---
status: approved
issue: 89
author: olafkfreund
---

# Intent: Answer an agent from its notification, and open the fingerprint check at once, on Android

## Problem

On the fork's Android app, a blocked herdr agent posts a notification, but
the user cannot answer it there: they must open Flux, find the thread and
pick the choice. For a short question ("1. Yes / 2. No") that is several
taps for one answer.

For a sudo approval, the phone shows the Approve screen and the user taps
Approve before the fingerprint prompt opens. Users who always approve with
the fingerprint ask for the prompt to open straight away.

Upstream `bjarneo/flux` added both in its phase 1 (WP3: `608546a`,
`ea8bb86`; WP6: `6b21af5`), and later fixed a security gap in each
(`3ed01e5`: the answer path did not match its documented checks;
`49dea5f`: the fingerprint prompt could open more than once for one
request). Issue #86 left them out because the fork did not have the
features. A trial cherry-pick onto `master` conflicts in `AgentScreens.kt`
(1 line) for WP3, and in `FluxCore.kt`, `Model.kt`, `ApproveActivity.kt`,
`ComputersScreen.kt` and `docs/approve.md` for WP6.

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
- **O4.** A switch "Open the fingerprint check at once", off by default
  and only on Android 12+, opens the fingerprint prompt over the Approve
  screen when a sudo request arrives.
- **O5.** The fingerprint prompt opens at most once for each request, also
  when the Approve screen is shown again for the same request.
- **O6.** The Android unit tests (including the ported `AgentDialogsTest`,
  `AgentNoticeTest` and `ApproveAtOnceTest`), lint and the debug build
  pass in CI, and the Go tests still pass.

## Affected users and systems

Flux for Android users who use herdr agents or sudo approvals. Files under
`android/app/src/main` (manifest, `core/`, `ui/`) and their tests,
`docs/herdr.md`, `docs/approve.md`, `docs/approvals.md`. No change to
`fluxd`, the protocol (`internal/proto`), the desktop apps or iOS.

## Constraints

- Read `docs/approve.md` before the WP6 change; the switch must not skip
  the strong-biometric check or approve without a fingerprint.
- The security fixes `3ed01e5` and `49dea5f` come in the same change as
  their features, never without them.
- Keep the fork's Android screens; do not take upstream's Chats/Settings
  rework (WP5, WP9, WP15-18) to make the port apply.
- This host has no Android SDK. The Android checks run in CI (the Android
  PR check runs on changes under `android/**`).

## Open questions

1. Upstream puts the switch in the Computers screen (`ComputersScreen.kt`,
   under the Access card). Keep that place in the fork, or put it
   elsewhere?

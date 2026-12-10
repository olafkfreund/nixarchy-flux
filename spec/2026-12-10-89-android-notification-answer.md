---
status: approved
issue: 89
intent: intent/2026-12-10-89-android-notification-answer.md
---

# Spec: Answer an agent from its notification on Android

## Design

Port upstream `bjarneo/flux` WP3 as three cherry-picks in upstream's
order: `608546a` (feature), `3ed01e5` (security fix: the answer path
matches the documented checks) and `ea8bb86` (send after the lock screen
dismiss, which builds on `3ed01e5`'s `replyMatches`). Use
`git cherry-pick -x` so each commit names its source; each pick applies
only its own hunks to the fork's files. The three commits
land in one PR; `3ed01e5` is never merged without the other two.

What the port brings (all under `android/app/src/`):

- `main/java/org/omarchy/flux/core/AgentDialogs.kt` (new): parses the pane
  output of a blocked agent into a dialog (question, numbered choices, an ID
  from the question text), keeps a book of dialog reads by request number,
  and holds `QuestionChanged`, the line the thread shows when an answer
  found a new question.
- `core/AgentNotice.kt` (new): builds the notification content from the
  agent, the dialog, the Agent control setting and the SDK level: 1 action
  per choice for 2 or 3 choices, **Reply** for a question without choices,
  no action for 4 or more choices or with Agent control off. Below Android
  12, the actions open the thread only.
- `core/Android.kt`: `showAgent` takes the notice and an `onlyIfShown` flag,
  so the second post (with the question) never brings back a notification
  the user dismissed.
- `core/Herdr.kt`: `readDialog` sends a herdr `read` of the pane with its own
  request number, and the answer goes to `AgentDialogs`, never to the screen
  of the pane. A cleared alert forgets the dialog. `showBlocked` posts the
  notification at once as before, then reads the dialog and posts it again
  with the question when the agent is still blocked.
- `ui/AgentAnswerActivity.kt` (new): an invisible, non-exported activity
  (`Theme.Flux.Invisible`, already in the fork's `themes.xml`) that the
  actions start. On Android 12+ it asks the keyguard to dismiss first, then
  reads the pane again and sends the choice (`HerdrSync.sendKeys`) or the
  reply (`HerdrSync.sendPrompt`) only when the dialog ID is unchanged.
  When the read finds a different dialog, it sends nothing and opens the
  thread with `MainActivity.EXTRA_CHANGED`, which shows "The question
  changed. Pick again." When the link is closed, the read takes over
  3 seconds or the unlock is cancelled, it sends nothing and opens the
  thread without that line (upstream: `changed = d != null`).
- `ui/MainActivity.kt`: reads `EXTRA_CHANGED`, and the debug pages
  `notify:agent*` (`core/DebugAgentNotice.kt`, debug builds only) and
  `agent:<pane>@changed` for screenshots.
- `main/AndroidManifest.xml`: declares `AgentAnswerActivity`
  (`exported="false"`, `noHistory`, own task affinity).
- Tests: `test/.../core/AgentDialogsTest.kt`, `AgentNoticeTest.kt` (new,
  with the 3ed01e5 cases) and the `HerdrTest.kt` additions.
- `docs/herdr.md`: the Android section that describes the notification
  answer and its checks.

Conflict resolutions (from the trial cherry-pick on `master`):

- `ui/AgentScreens.kt`: upstream's context line uses its link-state code
  (WP4), which the fork lacks. Keep the fork's line and add only
  `QuestionChangedNote(d.id, agent.pane)`.
- `ui/AgentAnswerActivity.kt` and `docs/herdr.md`: upstream's text moved
  between the commits. After the last pick (before the hardening below),
  `AgentAnswerActivity.kt`, `AgentNotice.kt` and `AgentDialogs.kt` equal
  their blobs at `ea8bb86` (checked with `git diff ea8bb86 -- <file>`; at
  review time these equal `upstream/master`). `AgentAnswerActivity`
  uses only `FluxCore.locked`, `FluxCore.device` and
  `HerdrSync.sendKeys`/`sendPrompt`, which the fork has.
- `docs/herdr.md`: the picks edit upstream text that came from `666f722`
  (WP8 docs), which the fork lacks. Instead of their hunks, the fork's
  **Notifications** section gets upstream's notification-answer passage
  as it reads at `ea8bb86` (the actions, the checks before a send, the
  changed-question line, Android 10/11). The fork's other text stays.

### Hardening on top of upstream

The diff review of the port (Codex, PR #93) found gaps in upstream's answer
path. The fork fixes them in its own commits after the picks, so the
upstream picks stay readable. Each fix fails closed: when Flux cannot be
sure, it sends nothing and the notification stays (or the thread opens).

- **H1. Bind an action to its dialog** (`core/Android.kt`
  `agentAction`): the answer intent's identifier includes the dialog ID,
  so a repost for a new question makes a new `PendingIntent` instead of
  rewriting the extras of the old one (`FLAG_UPDATE_CURRENT`). A tap on
  an old action keeps the old ID and fails the check.
- **H2. No Reply without an identifiable question** (`core/AgentNotice.kt`,
  `core/AgentDialogs.kt` `replyMatches`): a dialog with no choices and an
  empty question gets no Reply action, and `replyMatches` requires a
  non-empty question. Prompts without a question line otherwise all get
  the same ID.
- **H3. Check the lock again just before sending**
  (`ui/AgentAnswerActivity.kt`): on Android 12+, if the keyguard is locked
  when the read returns, Flux sends nothing.
- **H4. Late answers do not count** (`DialogBook`): the wait records a
  deadline from `io.now()` when it starts; an output that arrives after
  it gives null, even when the timer has not run yet.
- **H5. Only a numbered read authorizes an answer** (`DialogBook.onOutput`):
  an output without the read's request number no longer matches the
  wait. The fork's `fluxd` returns the number on every read
  (`internal/core/herdr.go:1084`), so a phone paired to it loses nothing.
- **H6. Never verify against the review diff** (`DialogBook.peek`,
  `onScreenOutput`): a shared screen read counts only when its view is
  `ansi`; when the open screen shows the review diff, the read gives null
  and the thread opens.
- **H7. One answer per dialog** (`AgentDialogs`): an answer claims
  device, pane and dialog ID before its read; a second tap while it runs
  sends nothing. The claim ends when the answer ends.
- **H8. The notification goes when the agent moves on**
  (`AgentAnswerActivity.done`): Flux no longer removes the notification
  when the send is only queued. The existing clear on a status change
  (`AgentAlert.Clear`) removes it once the agent stops waiting; a send
  that fails leaves it, so the user can try again.
- **H9. The changed line only for a changed question**
  (`AgentAnswerActivity`): the thread shows "The question changed. Pick
  again." only when the read found a dialog with a different ID, not
  when the agent stopped waiting or replies were turned off. A pure
  function `changedQuestion(d, dialogId)` decides it.
- **H10. Debug samples cannot reach a real pane**
  (`core/DebugAgentNotice.kt`): the sample notifications use a device ID
  that no paired computer has, so their actions send nothing (the app
  opens, without a thread, since the ID is not paired).

Not fixed here: an answer typed on the desktop between the phone's read
and its send. The in-app dock has the same gap, and closing it needs
`fluxd` to check the dialog before it types (a new protocol field and a
dialog parser in Go). It goes to a new issue for both paths.

Nothing changes in the approval code, `ApproveActivity`, Fingerprint first
(#68), `fluxd`, `internal/proto`, the desktop apps or iOS. The herdr `read`
the port sends already exists in `fluxd`.

## Alternatives rejected

- **Port WP3 without `3ed01e5`:** the intent forbids it; the earlier answer
  path did not do the checks the docs describe.
- **Write the feature anew for the fork:** more code and review for the
  same behaviour; the cherry-picks conflict in one line.
- **Take upstream's Chats/Settings rework so the picks apply cleanly:** out
  of scope (WP5, WP9, WP15-18) and changes the fork's screens.
- **Port WP6 (open the fingerprint check at once):** dropped by the owner;
  the fork keeps Fingerprint first.
- **Merge the port as upstream has it and fix later:** the answer path
  types into a terminal whose agent can run commands; the gaps H1-H7 can
  send an answer to a question the user did not see.
- **Close the desktop-answer race in this issue:** needs `fluxd` and
  protocol changes for both the dock and the notification; separate issue.
- **Disable the answer when `fluxd` cannot check the dialog:** that is
  every `fluxd` today, so it would drop the feature.

## Risks

- **No local Android SDK:** nothing compiles until CI. A missing symbol in
  the fork (for example, something from WP4) shows up as a CI failure. The
  Android PR check (`check-android.yml`) runs unit tests, lint and the debug
  build on `android/**`.
- **Answer sent to the wrong question:** the dialog-ID check and the fresh
  read before sending guard this; `AgentDialogsTest` and `AgentNoticeTest`
  cover parsing and the 3ed01e5 cases. Device behaviour (keyguard dismiss,
  notification actions) is not testable in CI.
- **Phone without the new app, desktop with new fluxd:** no change, since
  the feature is on the phone only.
- **Android 10/11:** actions only open the thread (O3), so no answer is
  sent without unlock there either.
- **Hardening drifts from upstream:** later upstream fixes no longer apply
  cleanly to these three files. The hardening commits are separate and
  each names its finding, so a later sync can compare.
- **H8:** the notification stays a few seconds after a sent answer, until
  the status update clears it.

## Verification

- O1: `AgentNoticeTest` (actions for 2-3 choices, Reply, none for 4+ or
  control off) in the Android unit tests in CI. After merge the owner can
  see them on the debug APK's sample pages `notify:agent`,
  `notify:agent-reply`, `notify:agent-four`, `notify:agent-readonly`
  (debug builds only; their actions find no computer and open the thread).
- O2 (post-merge: the unlock and the send are device behaviour no CI job
  can observe): before merge, `AgentDialogsTest` (`aChangedDialogSendsNothing`,
  `aTimeoutSendsNothing`, `anUnreachableComputerGivesNull`,
  `sameIdSendsTheKeysOfTheNewRead`) and `AgentNoticeTest`
  (`replySendsOnlyForTheDialogOfTheNotice`, from `3ed01e5`); code check that
  `AgentAnswerActivity` equals its blob at `ea8bb86`. After merge, the
  owner installs the debug APK from `master`'s Build run on a paired
  Android 12+ phone with a live blocked agent and checks: no input while
  locked; input after unlock; nothing sent and the thread opens when the
  unlock is cancelled; the changed-question line when the question
  changed first. Issue #89 stays open until then.
- Hardening: new unit tests in CI: `AgentDialogsTest` for H4 (an output
  after the deadline gives null with the timer not run), H5 (an output
  without the request number does not finish the wait), H6 (a diff view
  screen output gives null), H7 (a second claim of the same dialog fails
  until the first ends); `AgentNoticeTest` for H2 (no Reply for an empty
  question; `replyMatches` false for it) and H9 (`changedQuestion`). H1,
  H3, H8 and H10 are Android framework calls with no JVM test: code
  review, and the owner's device check after merge (an old action after
  a new question; lock during the read; a failed send keeps the
  notification; a sample action sends nothing).
- O3: `AgentNoticeTest.androidTenAndElevenOpenTheThread`. Unlock before
  sending (O2) has no unit test; it is the owner's device check.
- O4: `check-android.yml` passes on the PR (unit tests, lint, debug build);
  `go test ./...` passes locally.

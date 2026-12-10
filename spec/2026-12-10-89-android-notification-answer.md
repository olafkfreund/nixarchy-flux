---
status: approved
issue: 89
intent: intent/2026-12-10-89-android-notification-answer.md
---

# Spec: Answer an agent from its notification on Android

## Design

Port upstream `bjarneo/flux` WP3 as three cherry-picks in order:
`608546a` (feature), `ea8bb86` (send after the lock screen dismiss) and
`3ed01e5` (security fix: the answer path matches the documented checks).
Use `git cherry-pick -x` so each commit names its source. The three commits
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
  When the dialog changed, the link is closed or the read takes over
  3 seconds, it sends nothing and opens the thread with
  `MainActivity.EXTRA_CHANGED`.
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
  between the commits. After the last pick, `AgentAnswerActivity.kt`,
  `AgentNotice.kt` and `AgentDialogs.kt` must equal `upstream/master`
  (checked with `git diff upstream/master -- <file>`). `AgentAnswerActivity`
  uses only `FluxCore.locked`, `FluxCore.device` and
  `HerdrSync.sendKeys`/`sendPrompt`, which the fork has. `docs/herdr.md`
  takes upstream's Android paragraphs into the fork's section and keeps the
  fork's other text.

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

## Verification

- O1: `AgentNoticeTest` (actions for 2-3 choices, Reply, none for 4+ or
  control off) in the Android unit tests in CI; device check by the owner
  with the debug page `notify:agent`, `notify:agent-reply`,
  `notify:agent-four`, `notify:agent-readonly`.
- O2: `AgentDialogsTest` (`aChangedDialogSendsNothing`,
  `aTimeoutSendsNothing`, `anUnreachableComputerGivesNull`,
  `sameIdSendsTheKeysOfTheNewRead`) and `AgentNoticeTest`
  (`replySendsOnlyForTheDialogOfTheNotice`, from `3ed01e5`); code check that
  `AgentAnswerActivity` equals `upstream/master`; device check by the owner
  on Android 12+ (answer from the lock screen sends only after unlock).
- O3: `AgentNoticeTest.androidTenAndElevenOpenTheThread`. Unlock before
  sending (O2) has no unit test; it is the owner's device check.
- O4: `check-android.yml` passes on the PR (unit tests, lint, debug build);
  `go test ./...` passes locally.

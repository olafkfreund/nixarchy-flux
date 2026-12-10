---
status: approved
issue: 89
spec: spec/2026-12-10-89-android-notification-answer.md
tiers:
  1: "light — merge master into a docs-only branch, checked by go test"
  2: "heavy — answer path that types keys into an agent's terminal; no local compile (no Android SDK)"
  3: "heavy — the security fix of the answer path (3ed01e5); must land with steps 2 and 4"
  4: "heavy — changes when the answer is sent (after the keyguard dismiss); device behaviour"
  5: "light — documentation transplant into one section of docs/herdr.md"
  6: "light — push and PR; the check is CI's check-android.yml and go test"
  7: "heavy — DialogBook read authorization (H4 deadline, H5 numbered reads, H6 no diff view); security"
  8: "heavy — one answer per dialog (H7); concurrency"
  9: "heavy — Reply only for an identifiable question (H2) and the changed-line rule (H9); security"
  10: "heavy — answer activity: lock re-check (H3), keep the notification (H8), claim (H7), changed line (H9); no JVM test"
  11: "heavy — action identity per dialog (H1) and debug samples off real panes (H10); no JVM test"
  12: "light — docs/herdr.md wording for H2, H5 and H8"
  13: "light — file the issue for the desktop-answer race; no code"
  14: "light — push, CI, diff review round 2"
reviewers:
  - codex (plan): "plan reviewer under agent-team mode; steps 2-4 are heavy"
  - codex (diff): "diff reviewer from a provider other than the implementer (Claude)"
files:
  - plan/2026-12-10-89-android-notification-answer.md
  - intent/2026-12-10-89-android-notification-answer.md   # the task's intent, renamed when WP6 was dropped
  - spec/2026-12-10-89-android-notification-answer.md   # pick order, changed line, docs and O2 timing after plan review
  - android/app/src/main/AndroidManifest.xml
  - android/app/src/main/java/org/omarchy/flux/core/AgentDialogs.kt
  - android/app/src/main/java/org/omarchy/flux/core/AgentNotice.kt
  - android/app/src/main/java/org/omarchy/flux/core/Android.kt
  - android/app/src/main/java/org/omarchy/flux/core/DebugAgentNotice.kt
  - android/app/src/main/java/org/omarchy/flux/core/Herdr.kt
  - android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt
  - android/app/src/main/java/org/omarchy/flux/ui/AgentScreens.kt
  - android/app/src/main/java/org/omarchy/flux/ui/MainActivity.kt
  - android/app/src/test/java/org/omarchy/flux/core/AgentDialogsTest.kt
  - android/app/src/test/java/org/omarchy/flux/core/AgentNoticeTest.kt
  - android/app/src/test/java/org/omarchy/flux/core/HerdrTest.kt
  - docs/herdr.md
  - spec/2026-12-10-89-android-notification-answer.md   # hardening H1-H10 after diff review r1
dependencies: []
---

# Plan: Answer an agent from its notification on Android

Revision 2 (after diff review r1 on PR #93): steps 1-6 are done; steps
7-14 add the fork's hardening H1-H10 from the approved spec.

Branch `feat/89-android-notification-answer-approve-at-once` (the name is
from before WP6 was dropped; kept so the approval commits stay on it).
Upstream is the remote `upstream` = `bjarneo/flux`. The manager does all
steps in this session, in order; no step is handed off (each depends on
the one before, and none compiles locally).

Approved decisions (from the spec):

- Port upstream WP3 as `git cherry-pick -x` of `608546a`, `3ed01e5`,
  `ea8bb86`, in upstream's order (`3ed01e5` is an ancestor of `ea8bb86`,
  whose activity calls `3ed01e5`'s `replyMatches`), in one PR. `3ed01e5`
  never lands alone. Each pick applies only its own hunks to the fork's
  files; no whole-file replacement of a file the fork already has.
- Do not port WP6 (`6b21af5`, `49dea5f`). Do not take upstream's
  Chats/Settings rework (WP5, WP9, WP15-18) or WP4. No change to the
  approval code, `ApproveActivity`, Fingerprint first (#68), `fluxd`,
  `internal/proto`, the desktop apps or iOS.
- `AgentScreens.kt` conflict: keep the fork's line (upstream's uses WP4
  `takeNoTaps`, which the fork lacks) and add only
  `QuestionChangedNote(d.id, agent.pane)`.
- After the last pick, `AgentAnswerActivity.kt`, `AgentNotice.kt` and
  `AgentDialogs.kt` equal their blobs at `ea8bb86` (pinned; they equal
  `upstream/master` at review time).
- The changed-question line shows only when the read found a different
  dialog. A closed link, a read over 3 s or a cancelled unlock send
  nothing and open the thread without the line (upstream
  `changed = d != null`).
- `docs/herdr.md`: the fork lacks upstream's WP8 text (`666f722`) that the
  picks edit. The fork's **Notifications** section gets upstream's
  notification-answer passage as it reads at `ea8bb86`; the rest of the
  fork's file stays.
- Hardening (spec "Hardening on top of upstream"), each in its own commit
  after the picks, each failing closed:
  H1 the answer intent's identifier includes the dialog ID;
  H2 no Reply for a dialog with no choices and an empty question, and
  `replyMatches` requires a non-empty question;
  H3 on Android 12+ the keyguard is checked again just before a send;
  H4 a wait has a deadline from `io.now()`, and an output after it gives
  null even before the timer runs;
  H5 `onOutput` matches only an output with the wait's request number;
  H6 a shared screen read counts only in the `ansi` view, and an open
  screen in the diff view gives null;
  H7 one answer per device, pane and dialog ID at a time;
  H8 the activity no longer cancels the notification after a send;
  `AgentAlert.Clear` removes it when the agent stops waiting;
  H9 `changedQuestion(d, id) = d != null && d.id != id` decides the
  changed line;
  H10 debug samples post for a device ID no computer has.
  Not fixed here: a desktop answer between the phone's read and its send
  (new issue, step 13).
- No Android SDK on this host: Android verification is CI's
  `check-android.yml` (unit tests, lint, debug and release builds) on the
  PR. Unlock-before-send is device behaviour: the owner checks it after
  merge with the debug APK from `master`'s Build run; #89 stays open
  until then (PR says `Refs #89`).

Repo traps:

- `git rerere` is on and holds a resolution for `AgentScreens.kt` from the
  trial pick. Check what it staged; do not trust it blind.
- `AGENTS.md`: keep device state and network operations in `fluxd` (the
  port only uses the existing herdr `read` and send paths).
- Commit messages end with the session's attribution lines.

## Done when

| Outcome | Proven by | When |
|---|---|---|
| O1 notification shows the question with 1 action per choice (2-3), Reply without choices, none for 4+ or control off | `AgentNoticeTest` in `check-android.yml` on the PR | pre-merge |
| O2 sends only after unlock and only for the same dialog ID; a changed question opens the thread with the changed line; a closed link or a slow read sends nothing | before merge: `AgentDialogsTest` (`aChangedDialogSendsNothing`, `aTimeoutSendsNothing`, `anUnreachableComputerGivesNull`, `sameIdSendsTheKeysOfTheNewRead`), `AgentNoticeTest.replySendsOnlyForTheDialogOfTheNotice` and the 3 files equal to `ea8bb86` at the end of the port (b9119ae), before the hardening; checked at the phone's read (the desktop-answer race is step 13's issue); after merge: the owner's device check (Post-merge 1) | post-merge |
| O3 on Android 10 and 11 the actions open the thread only | `AgentNoticeTest.androidTenAndElevenOpenTheThread` in CI | pre-merge |
| O4 Android unit tests, lint and debug build pass in CI; Go tests pass | `check-android.yml` green on the PR; `go test ./...` locally | pre-merge |

## Steps

1. Merge `origin/master` into the branch (it holds only the intent, spec
   and plan commits; master gained #88, #90, #91). A merge, not a rebase,
   so the pushed approval commits keep their SHAs → verify
   `git log --oneline --no-merges origin/master..HEAD` shows only #89 docs
   commits, and `go test ./...` passes.
   Deps: none
   Traps: none
2. `git cherry-pick -x 608546a`. Resolve `ui/AgentScreens.kt` as decided.
   In existing fork files (`AndroidManifest.xml`, `Android.kt`, `Herdr.kt`,
   `MainActivity.kt`, `HerdrTest.kt`) keep the fork's content and apply only
   the commit's hunks; new files come as the commit has them. Leave
   `docs/herdr.md` to step 5 → verify `git grep -n '^<<<<<<<'` finds
   nothing; `grep -n QuestionChangedNote
   android/app/src/main/java/org/omarchy/flux/ui/AgentScreens.kt` shows the
   call and `grep -n takeNoTaps` on it finds nothing; for each existing
   file, `git diff HEAD~1 HEAD -- <file>` has only `+`/`-` lines that are
   in `git show 608546a -- <file>` (the fork's Fingerprint first code in
   `MainActivity.kt`, e.g. around `origin/master:MainActivity.kt:590`,
   and the Bluetooth code in `Android.kt` are untouched); every symbol the
   new code uses from the fork exists (`git grep` for
   `Theme.Flux.Invisible`, `NOTIFY_PAGE`, `object HerdrSync`, `fun locked`,
   `fun device`).
   Deps: 1
   Traps: rerere's staged resolution; WP4 symbols must not leak in.
3. `git cherry-pick -x 3ed01e5` (security fix): same hunk-only rule;
   `docs/herdr.md` hunks are dropped here and covered by step 5 → verify
   `git grep -n '^<<<<<<<'` finds nothing, `git grep -n "fun replyMatches"`
   finds it in `AgentDialogs.kt`, and `git diff 3ed01e5 --
   android/app/src/main/java/org/omarchy/flux/core/AgentNotice.kt
   android/app/src/main/java/org/omarchy/flux/core/AgentDialogs.kt
   android/app/src/test/java/org/omarchy/flux/core/AgentNoticeTest.kt`
   is empty.
   Deps: 2
   Traps: none
4. `git cherry-pick -x ea8bb86` (send after the keyguard dismiss); its
   `docs/herdr.md` hunk is dropped for step 5 → verify `git diff ea8bb86 --
   android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt
   android/app/src/main/java/org/omarchy/flux/core/AgentNotice.kt
   android/app/src/main/java/org/omarchy/flux/core/AgentDialogs.kt`
   is empty, `git grep -n '^<<<<<<<'` finds nothing, and `go test ./...`
   passes.
   Deps: 3
   Traps: the red check before this step: the same `git diff` is not empty.
5. `docs/herdr.md`: under the fork's `## Notifications`, add upstream's
   notification-answer passage as it reads at
   `git show ea8bb86:docs/herdr.md` (actions per choice, Reply, the checks
   before a send including unlock first, the changed-question line,
   Android 10/11), worded for the fork's screens (no WP5 Chats/Settings
   names that the fork lacks) → verify `git diff HEAD~1 -- docs/herdr.md`
   only adds lines inside `## Notifications`, and the passage names
   unlock, the same question, the 3 s read and the changed line.
   Deps: 4
   Traps: no upstream text about WP4 link state or WP6.
6. Push the branch and open the PR (`Refs #89`) linking intent, spec and
   plan; wait for `check-android.yml` → verify the `android` check passes
   (unit tests incl. `AgentDialogsTest` and `AgentNoticeTest`, lint, debug
   and release builds).
   Deps: 5
   Traps: a transient Maven failure (seen on #87) is rerun once; a second
   failure is a real failure.

7. `core/AgentDialogs.kt` `DialogBook` and `core/Herdr.kt` `onOutput`
   (H4, H5, H6):
   - H4: `DialogIo` gets `elapsed(): Long` (production
     `SystemClock.elapsedRealtime()`, monotonic; `now()` stays the wall
     clock for `AgentDialog.at`). `Wait` gets `deadline = io.elapsed() + timeoutMs`
     set in `peek`. `finish` with an output gives null when
     `io.elapsed() > wait.deadline`, before it posts the callbacks.
   - H5, own read: `onOutput` matches only `out.request == wait.request`
     (an output without a number no longer matches).
   - H5, shared screen read: `HerdrSync.onOutput` still lets an
     unnumbered output update the screen (`HerdrReadRequest.accepts`
     keeps the older-peer path), but passes the output to the book only
     when `expected != null && out.request == expected.id`;
     `onScreenOutput` otherwise leaves the wait pending (its deadline or
     a numbered output settles it).
   - H6: `DialogIo.screenView(deviceId, pane): String?` returns the view
     of the active screen request (`readRequests[key]?.view`, not the
     displayed output's view). `peek` finishes with null when the screen
     is open and that view is not `ansi`; `onScreenOutput` finishes the
     wait with null for an output whose view is not `ansi`.
   `AgentDialogsTest`: the fake `Io` gets an advanceable `elapsed` and
   `screenView`. New tests: `aLateAnswerBeforeTheTimerSendsNothing` (the
   clock passes the deadline, the timer has not run, the output arrives:
   null); `anAnswerWithoutTheRequestNumberIsNotUsed` (replaces
   `anOlderComputerAnswersWithNoRequestNumber`);
   `anUnnumberedScreenOutputLeavesTheWaitPending` then a numbered output
   completes it; `aDiffScreenGivesNoDialog` (active request `diff` while
   the displayed output is still `ansi`); `aDiffOutputOfTheScreenGivesNull`
   → verify by reading each test against the code; CI `testDebugUnitTest`
   in step 14.
   Deps: 6
   Traps: the fork's `fluxd` returns `request` (`internal/core/herdr.go:1084`);
   the fake `Io` runs `post` inline, production on `FluxCore.scheduler`.
8. `core/AgentDialogs.kt` (H7): `DialogBook.claim(deviceId, pane, id): Long?`
   returns a token, or null while the same key is claimed;
   `release(token)` frees only that token's claim; `forget(deviceId, pane)`
   (called on `AgentAlert.Clear`) also drops the pane's claims.
   Semantics: an attempt that sends keeps its claim until the agent stops
   waiting (so a second tap after a queued send cannot send again); an
   attempt that ends without sending (relock, mismatch, failed read,
   empty Reply, a send that fails at once) releases it, so a retry works.
   Tests: `aSecondClaimOfTheSameDialogFails`,
   `aReleasedClaimCanBeClaimedAgain`, `aReleaseOfAnotherTokenKeepsTheClaim`,
   `forgetDropsTheClaimsOfThePane` → verify by the tests; CI in step 14.
   Deps: 7
   Traps: none
9. `core/AgentNotice.kt`, `core/AgentDialogs.kt` (H2, H9): in
   `agentNotice`, the `n == 0` branch adds Reply only when
   `dialog.question.isNotEmpty()`; `replyMatches` adds
   `d.question.isNotEmpty()`; new
   `fun changedQuestion(d: AgentDialog?, id: String, ready: Boolean) = ready && d != null && d.id != id`.
   `AgentNoticeTest`: `noQuestionLineGivesNoReply`,
   `replyDoesNotMatchAnEmptyQuestion`, `changedQuestionOnlyForADifferentId`,
   `changedQuestionNotWhenTheAgentMovedOn` (different ID, ready false)
   → verify by the tests; CI in step 14.
   Deps: 6
   Traps: the existing `noChoicesGiveReply` uses a question ending in
   "?", so it still holds; check it.
10. `ui/AgentAnswerActivity.kt` (H3, H7, H8, H9):
    - H7: `proceed` takes `AgentDialogs.claim(device, pane, dialogId)`;
      when it is null, it opens the thread with `changed = false` and
      sends nothing. Every exit without a send releases the token; a send
      keeps it (step 8 semantics). `done` releases it when the send
      failed at once.
    - H3: just before `HerdrSync.sendKeys` and `sendPrompt`, on SDK >=
      `ANSWER_SDK`, `getSystemService(KeyguardManager::class.java)?.isDeviceLocked != false`
      → send nothing, release, finish (the notification stays).
    - H8: neither `done` nor `openThread` calls `Android.cancelAgent`;
      `AgentAlert.Clear` removes the notification when the agent stops
      waiting.
    - H9: every `changed = d != null` and the `changed = true` in
      `sendChoice` become `changedQuestion(d, dialogId, ready(device, pane))`;
      the choice `onChanged` path checks `ready` too.
    → verify by code review against H3, H7, H8, H9:
    `git grep -n cancelAgent -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt`
    exits 1 (no match; exit 2 would be an error), and
    `git grep -n -e "changed = d != null" -e "changed = true" -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt`
    exits 1; CI lint and build in step 14; device check post-merge.
    Deps: 8, 9
    Traps: callbacks run on `FluxCore.scheduler`; `finish()` goes through
    `runOnUiThread` as `done` does.
11. `core/Android.kt` `agentAction` (H1):
    `.setIdentifier("$deviceId|$pane|${a.kind}|${a.key}|$dialogId")`;
    `core/DebugAgentNotice.kt` (H10): `show(context, computer, kind)` posts
    for `const val SAMPLE_DEVICE = "flux-sample"` (not a valid device ID,
    so no computer matches; `MainActivity` drops the `deviceId` argument).
    A sample action sends nothing: the answer activity finds no device and
    opens the app, which does not open a thread for an unpaired ID.
    → verify `git grep -n setIdentifier -- android/app/src/main/java/org/omarchy/flux/core/Android.kt`
    shows `$dialogId`; CI build in step 14.
    Deps: 6
    Traps: `minSdk = 29`, so `Intent.setIdentifier` (API 29) is available.
12. `docs/herdr.md` `### Answer from the notification`: no Reply for a
    question without a question line; the notification stays until the
    agent stops waiting (a failed send leaves it); a second tap after a
    sent answer opens the thread; a computer whose `fluxd` sends no request
    numbers gets no answer from a notification; Flux checks the question
    when it reads, so an answer typed on the computer in the moment
    between the read and the send is not caught (link to the step 13
    issue) → verify `git diff -- docs/herdr.md` stays inside that section.
    Deps: 10, 11, 13
    Traps: none
13. File a new issue: "Check the dialog in fluxd before typing an answer",
    for the dock and the notification: the phone sends the dialog ID it
    saw, `fluxd` reads the pane and types only when it matches, at the
    point that applies the input → verify the issue URL in Evidence.
    Deps: none
    Traps: no secrets or private data in the issue.
14. Push; `check-android.yml` passes (unit tests incl. the new ones, lint,
    debug and release builds); then a fresh Codex diff review (r2) of
    `git diff origin/master...HEAD` → verify the CI result and the review
    triage. Also for #92's O2: `gh pr checks 93` lists no `nix` check (the
    PR changes `android/`, `docs/`, `intent/`, `plan/` and `spec/`, none
    in `check-nix.yml`'s paths).
    Deps: 7-13
    Traps: a transient Maven failure is rerun once.

## Post-merge

1. The owner installs the debug APK from `master`'s Build run on a paired
   Android 12+ phone with a live blocked agent and checks: no input while
   the phone is locked; the input after unlock; nothing sent and the
   thread opens when the unlock is cancelled; the changed-question line
   when the question changed before the answer; a tap on an old action
   after a new question sends nothing (H1); locking the phone during the
   read sends nothing (H3); a failed send leaves the notification (H8);
   a second tap after a sent answer opens the thread (H7); a sample action
   from `notify:agent*` sends nothing (H10). H1 has no reliable manual
   check (it needs the old PendingIntent after a repost); code review
   covers it. The sample
   pages show the notification layouts. Then O2 is ticked on
   #89 and the issue closes.

## Tests

- `go test ./...` → ok (no Go change expected).
- CI `check-android.yml` → `./gradlew :app:testDebugUnitTest :app:lintDebug
  :app:assembleDebug` and `:app:assembleRelease` pass.

## Rollback

Revert the merge commit of the PR. The feature is phone-only; no `fluxd`,
protocol or data change, so an older or newer desktop is unaffected.

## Deviations

- Step 5: upstream's passage says **Agent control**; the fork has no such
  label, so the text says "replies are on for the computer
  (`herdr_control = true`)", the fork's term in `## Answer an agent`.
- Steps 7, 8 and 10 (diff review codex-diff r2): an answer re-checks that
  it still holds its claim just before the send (`DialogBook.holds`), so a
  `forget` during the read stops it; `peek` always asks an open screen
  for a fresh read instead of joining an older one (its read can wait
  15 s); a free-text dialog ID also takes the last 12 output lines, so a
  question line still on screen above a new prompt does not give the
  same ID; `AgentAlert.Finished` also forgets the pane's dialog and
  claims, not only `Clear`. Tests: `forgetEndsAClaimThatWaitsForItsRead`,
  `aStaleQuestionOnScreenDoesNotMatchANewPrompt`, and
  `anOpenScreenSharesItsRead` now expects the fresh screen read.
- Step 7 (diff review codex-diff r3): `DialogIo.readScreen` registers the
  number of the screen read it sent under the core lock, and the wait
  settles only on that number, not on an older screen read still in
  flight; `forget` also ends the pane's read in flight with null, so a
  tap after the agent asked again starts its own read
  (`HerdrSync.screenRequest`). Tests: `anOlderScreenReadDoesNotSettleTheWait`,
  `forgetEndsTheReadInFlight`.

## Evidence

- 1: `git log --oneline --no-merges origin/master..HEAD` → only #89 intent/spec/plan commits; `go test ./...` → ok (exit 0)
- 2: `git grep -n '^<<<<<<<'` → nothing; `grep -c takeNoTaps AgentScreens.kt` → 0; AgentScreens adds only `QuestionChangedNote(d.id, agent.pane)`
- 2: per-file `+`/`-` lines of AndroidManifest.xml, Android.kt, Herdr.kt, MainActivity.kt, HerdrTest.kt → same as `git show 608546a` for each
- 2: `git grep` → FluxCore.device/locked/scheduler/init, HerdrSync.read/sendKeys/sendPrompt (same signatures as ea8bb86), MainActivity.ACTION_OPEN_AGENT/EXTRA_DEVICE/EXTRA_PANE, Theme.Flux.Invisible exist
- 2 red: `git grep -n QuestionChangedNote origin/master -- android` → nothing (the note is missing before the pick)
- 3: `git grep -n '^<<<<<<<'` → nothing; `git grep -n "fun replyMatches"` → AgentDialogs.kt:207; `git diff --cached --stat 3ed01e5 -- AgentNotice.kt AgentDialogs.kt AgentNoticeTest.kt` → empty; Android.kt and AgentAnswerActivity.kt hunks → same as `git show 3ed01e5`; docs/herdr.md hunk dropped (conflicted on WP8 text) for step 5
- 3 red: `git grep -n "fun replyMatches" be462fc -- android` → nothing (the check is missing before the fix)
- 4: `git diff --stat ea8bb86 -- AgentAnswerActivity.kt AgentNotice.kt AgentDialogs.kt` → empty (also empty against upstream/master); `git grep -n '^<<<<<<<'` → nothing; `go test ./...` → ok (exit 0); docs/herdr.md hunk dropped for step 5
- 4 red: `git diff --stat ea8bb86 -- AgentAnswerActivity.kt AgentNotice.kt AgentDialogs.kt` before the pick → 1 file changed, 5 insertions(+), 19 deletions(-)
- 5: `git diff -U0 docs/herdr.md` → one hunk `@@ -277,0 +278,26 @@`, 26 added lines at the end of `## Notifications` (new `### Answer from the notification`); names unlock first, the same question, the 3 s read and the changed line; `grep` → READ_ONLY = "Read only", ACTION_LABEL_MAX = 24, DIALOG_READ_TIMEOUT_MS = 3_000L match the text
- 6: `gh pr checks 93` → android pass 12m8s (run 48552349452: testDebugUnitTest, lintDebug, assembleDebug, assembleRelease, ABI checks)
- O1: `gh pr checks 93` → android pass (AgentNoticeTest in testDebugUnitTest)
- O2: `gh pr checks 93` → android pass (AgentDialogsTest, AgentNoticeTest); device check open (post-merge)
- O3: `gh pr checks 93` → android pass (AgentNoticeTest.androidTenAndElevenOpenTheThread)
- O4: `gh pr checks 93` → android pass; `go test ./...` → ok
- 7: AgentDialogs.kt: `Wait.deadline` from `io.elapsed()` (SystemClock.elapsedRealtime), `finish` drops an output past it; `onOutput` requires `out.request == wait.request`; `onScreenOutput(deviceId, out, screenRequest)` settles only on the screen's number and gives null for a non-ansi view; `peek` gives null when `screenView` is not ansi; Herdr.kt passes `expected?.id` and adds `HerdrSync.screenView`. Tests: anAnswerWithoutTheRequestNumberIsNotUsed, aLateAnswerBeforeTheTimerSendsNothing, anAnswerAtTheTimeLimitCounts, anUnnumberedScreenOutputLeavesTheWaitPending, aDiffScreenGivesNoDialog, aDiffOutputOfTheScreenGivesNull (CI in step 14)
- 7 red: `git show b9119ae:android/app/src/test/java/org/omarchy/flux/core/AgentDialogsTest.kt | grep -n 'request = null)))'` → `assertTrue(book.onOutput("d", out(three, request = null)))` (an unnumbered output authorized an answer)
- 8: AgentDialogs.kt: `DialogBook.claim(deviceId, pane, id): Long?`, `release(token)` (removes only that token), `forget` drops the pane's claims; `AgentDialogs.claim`/`release` forward. Tests: aSecondClaimOfTheSameDialogFails, aReleasedClaimCanBeClaimedAgain, aReleaseOfAnotherTokenKeepsTheClaim, forgetDropsTheClaimsOfThePane (CI in step 14)
- 8 red: `git grep -n "fun claim" b9119ae -- android` → nothing (no guard against a second answer before the fix)
- 9: AgentNotice.kt: Reply only when `n == 0 && dialog.question.isNotEmpty()`; AgentDialogs.kt: `replyMatches` requires a question, new `changedQuestion(d, id, ready)`. Tests: noQuestionLineGivesNoReply, replyDoesNotMatchAnEmptyQuestion, changedQuestionOnlyForADifferentId, changedQuestionNotWhenTheAgentMovedOn; existing Reply tests use questions ending in "?" (lines 41, 53, 76) (CI in step 14)
- 9 red: `git show b9119ae:android/app/src/main/java/org/omarchy/flux/core/AgentNotice.kt | grep -n "n == 0 ->"` → the Reply branch had no question check
- 10: AgentAnswerActivity.kt: `proceed` claims (null → open thread, no send); `lockedNow()` before `sendKeys` and `sendPrompt` → `stop()` (release, finish, no send); `done` and `openThread` no longer cancel the notification; `openThread` and `stop` release the claim, a send keeps it; `changedQuestion(d, dialogId, ready)` on every changed path
- 10: `git grep -n cancelAgent -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt` → exit 1 (no match); `git grep -n -e "changed = d != null" -e "changed = true" -- <same file>` → exit 1
- 10 red: `git grep -n cancelAgent b9119ae -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt` → 2 matches (the notification went on a queued send and on every thread open)
- 11: `git grep -n setIdentifier -- android/app/src/main/java/org/omarchy/flux/core/Android.kt` → `460: .setIdentifier("$deviceId|$pane|${a.kind}|${a.key}|$dialogId")`; DebugAgentNotice.kt posts for `SAMPLE_DEVICE = "flux-sample"`, `show(context, computer, kind)`; MainActivity.kt:503 drops `d.id`
- 11 red: `git show b9119ae:android/app/src/main/java/org/omarchy/flux/core/Android.kt | grep -n 'setIdentifier("$deviceId|$pane|${a.kind}|${a.key}")'` → the identity had no dialog ID
- 13: `gh issue create` → https://github.com/olafkfreund/nixarchy-flux/issues/95 (Check the dialog in fluxd before typing an answer)
- 12: `git diff -U0 docs/herdr.md` → hunks at 287 and 299-307, inside `### Answer from the notification` (278) before `## Home screen widget` (313): no Reply without a question line, numbered reads only, lock re-check, the read-time limit with a link to #95, one answer per question, the notification stays until the agent stops waiting
- 14: `go test ./...` → ok (exit 0); `gh run view 48581753395` (on 844309d) → success: testDebugUnitTest (incl. the new AgentDialogsTest and AgentNoticeTest cases), lintDebug, assembleDebug, assembleRelease, ABI checks; `gh pr checks 93` → only `android`, no `nix` check (#92 O2)

- 14: `gh run view 48584934963` (on 602bc61) → success

## Review triage

- codex-diff r4: 1 finding
- codex-diff r4 F1 a wait forgotten between its install and its screen read can replace a newer wait's screen request, so the newer tap times out => rejected: it fails closed (the tap opens the thread and sends nothing), needs forget to land inside a few microseconds of a tap, and a fix would put the book monitor inside the core lock

- codex-diff r3: 2 findings
- codex-diff r3 F1 [blocker] an older screen read answering before the fresh one is registered settles the wait => fixed (Deviations: the wait keeps its own screen request number)
- codex-diff r3 F2 [blocker] forget leaves the read in flight, so a new claim can join the old question's read => fixed (Deviations: forget ends the wait with null)

- codex-diff r2: 6 findings
- codex-diff r2 F1 [blocker] a forget during the read leaves the old attempt able to send next to a new claim => fixed (Deviations: `holds(token)` before the send)
- codex-diff r2 F2 [blocker] a free-text question line still on screen gives a new prompt the old dialog ID => fixed (Deviations: free-text ID takes the last 12 lines)
- codex-diff r2 F3 [blocker] a tap that joins an older screen read gets a fresh 3 s limit => fixed (Deviations: always a fresh screen read)
- codex-diff r2 F4 a later rejection of the send does not release the claim => rejected: the notification stays and a second tap opens the thread, where the answer can be sent again; docs/herdr.md says so; tying claims to send request numbers is not worth the code for a retry the thread already gives
- codex-diff r2 F5 a pane that stopped waiting without AgentAlert.Clear keeps its claim => fixed (Deviations: Finished also forgets); the reconnect case with a fresh Idle or Done pane still keeps it, which fails closed (the notification opens the thread)
- codex-diff r2 F6 the intent file is missing from files: => fixed (files: lists the intent)

- codex-plan r2: 9 findings
- codex-plan r2 F1 [blocker] step 7 leaves the shared screen read open to unnumbered output => fixed (step 7: numbered screen output only)
- codex-plan r2 F2 [blocker] steps 8 and 10 release the claim while the first send is outstanding => fixed (step 8: a sending attempt keeps its claim until the agent stops waiting; token-owned release)
- codex-plan r2 F3 the deadline uses the wall clock => fixed (step 7: elapsed monotonic clock, advanceable fake)
- codex-plan r2 F4 openThread still cancels the notification => fixed (step 10: no cancel in the activity)
- codex-plan r2 F5 O2 promises more than the phone can check => fixed (Done when O2 and step 12 bound it to the read; step 13 issue)
- codex-plan r2 F6 the displayed view can differ from the requested view => fixed (step 7: active request view; diff settles null)
- codex-plan r2 F7 a different ID does not mean the agent still waits => fixed (step 9: changedQuestion takes ready)
- codex-plan r2 F8 the sample's promised thread cannot open => fixed (step 11 says what happens; spec sentence corrected)
- codex-plan r2 F9 several checks cannot prove their claim => fixed (pinned b9119ae, full grep paths with exit codes, H1 by code review, step 14 wording)

- codex-diff r1: 11 findings
- codex-diff r1 F1 [blocker] the action's PendingIntent identity omits the dialog ID, so FLAG_UPDATE_CURRENT can rebind an old tap to a new question => fixed (step 11, H1)
- codex-diff r1 F2 [blocker] a desktop answer between the phone's read and its send can receive the phone's answer => deferred: new issue (step 13)
- codex-diff r1 F3 [blocker] free-text prompts without a question line share one dialog ID => fixed (step 9, H2)
- codex-diff r1 F4 [blocker] the keyguard is not checked again after the read => fixed (step 10, H3)
- codex-diff r1 F5 [blocker] the 3 s limit depends on timer order => fixed (step 7, H4)
- codex-diff r1 F6 [blocker] an output without a request number authorizes an answer => fixed (step 7, H5)
- codex-diff r1 F7 [blocker] the review diff of an open screen can verify an answer => fixed (step 7, H6)
- codex-diff r1 F8 [blocker] two taps can send twice => fixed (steps 8 and 10, H7)
- codex-diff r1 F9 a queued send removes the notification before it succeeds => fixed (step 10, H8)
- codex-diff r1 F10 the changed line shows when the agent merely stopped waiting => fixed (steps 9 and 10, H9)
- codex-diff r1 F11 debug samples post for a real paired device and pane => fixed (step 11, H10)

- codex-plan r1: 5 findings
- codex-plan r1 F1 [blocker] the changed-question line for a timeout or closed link conflicts with upstream's `changed = d != null` => fixed (spec and plan: the line shows only for a changed dialog)
- codex-plan r1 F2 [blocker] O2's unlock check is device behaviour no pre-merge check observes => fixed (O2 is post-merge with the owner's device check; #89 stays open)
- codex-plan r1 F3 pick order reverses upstream's dependency (3ed01e5 is an ancestor of ea8bb86) => fixed (order 608546a, 3ed01e5, ea8bb86; files pinned to ea8bb86)
- codex-plan r1 F4 "take the other files as upstream has them" could overwrite fork code => fixed (hunk-only rule with a per-file diff check)
- codex-plan r1 F5 the docs hunks edit WP8 text the fork lacks => fixed (step 5 transplants the passage at ea8bb86 into the fork's Notifications section)

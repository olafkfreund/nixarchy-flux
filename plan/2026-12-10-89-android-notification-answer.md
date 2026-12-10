---
status: draft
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
| O2 sends only after unlock and only for the same dialog ID; a changed question opens the thread with the changed line; a closed link or a slow read sends nothing | before merge: `AgentDialogsTest` (`aChangedDialogSendsNothing`, `aTimeoutSendsNothing`, `anUnreachableComputerGivesNull`, `sameIdSendsTheKeysOfTheNewRead`), `AgentNoticeTest.replySendsOnlyForTheDialogOfTheNotice` and the 3 files equal to `ea8bb86`; after merge: the owner's device check (Post-merge 1) | post-merge |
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

7. `core/AgentDialogs.kt` `DialogBook` (H4, H5, H6): `Wait` gets
   `deadline = io.now() + timeoutMs` set in `peek`; `finish` parses an
   output only when `io.now() <= wait.deadline`, else gives null.
   `onOutput`: `if (out.request != request) return false` (an output
   without a number no longer matches). `DialogIo` gets
   `screenView(deviceId, pane): String?` (the open screen's
   `herdrOutput.view`); `peek` finishes with null when the screen is open
   in a view other than `ansi`; `onScreenOutput` ignores an output whose
   `view` is not `ansi`. `AgentDialogsTest`: the fake `Io` gets
   `screenView`; new tests `aLateAnswerBeforeTheTimerSendsNothing`,
   `anAnswerWithoutTheRequestNumberIsNotUsed` (replaces
   `anOlderComputerAnswersWithNoRequestNumber`, which expected the old
   behaviour), `aDiffScreenGivesNoDialog`,
   `aDiffOutputOfTheScreenIsNotUsed` → verify by reading the tests against
   the code; CI `testDebugUnitTest` in step 14.
   Deps: 6
   Traps: the fork's `fluxd` returns `request` (`internal/core/herdr.go:1084`);
   `io.now()` is the fake clock in tests.
8. `core/AgentDialogs.kt` (H7): `DialogBook.claim(deviceId, pane, id): Boolean`
   (false while the same key is claimed) and `release(deviceId, pane, id)`,
   both `@Synchronized`; `AgentDialogs.claim`/`release` forward to the book.
   Test `aSecondClaimOfTheSameDialogFailsUntilReleased` → verify by the
   test; CI in step 14.
   Deps: 7
   Traps: none
9. `core/AgentNotice.kt`, `core/AgentDialogs.kt` (H2, H9): in
   `agentNotice`, the `n == 0` branch adds Reply only when
   `dialog.question.isNotEmpty()`; `replyMatches` adds
   `d.question.isNotEmpty()`; new `fun changedQuestion(d: AgentDialog?, id: String) = d != null && d.id != id`
   in `AgentDialogs.kt`. `AgentNoticeTest`: `noQuestionLineGivesNoReply`,
   `replyDoesNotMatchAnEmptyQuestion`, `changedQuestionOnlyForADifferentId`
   → verify by the tests; CI in step 14.
   Deps: 6
   Traps: existing `noChoicesGiveReply` uses a question with "?", so it
   still holds; check it.
10. `ui/AgentAnswerActivity.kt` (H3, H7, H8, H9): `proceed` claims the
    dialog (`AgentDialogs.claim`) and finishes without sending when the
    claim fails; every end of an answer (`done`, `openThread`) releases
    it. Before `HerdrSync.sendKeys` and `sendPrompt`, on SDK >=
    `ANSWER_SDK`, `getSystemService(KeyguardManager::class.java)?.isDeviceLocked != false`
    → send nothing and finish (the notification stays). `done` no longer
    calls `Android.cancelAgent`. Every `changed = d != null` and the
    `changed = true` in `sendChoice` become `changedQuestion(d, dialogId)`
    (`sendChoice` gets `dialogId`). → verify by code review against H3,
    H7, H8, H9 (`git grep -n "cancelAgent" AgentAnswerActivity.kt` finds
    nothing; `git grep -n "changed = d != null\|changed = true"` finds
    nothing); CI lint and build in step 14; device check post-merge.
    Deps: 8, 9
    Traps: callbacks run on `FluxCore.scheduler`; `finish()` goes through
    `runOnUiThread` as `done` does.
11. `core/Android.kt` `agentAction` (H1): `.setIdentifier("$deviceId|$pane|${a.kind}|${a.key}|$dialogId")`;
    `core/DebugAgentNotice.kt` (H10): `show` posts for
    `const val SAMPLE_DEVICE = "flux-sample"` instead of the `deviceId`
    it gets (the parameter stays for the computer name) → verify by code
    review (`git grep -n setIdentifier Android.kt` shows `$dialogId`); CI
    build in step 14; device check post-merge.
    Deps: 6
    Traps: `minSdk = 29`, so `Intent.setIdentifier` (API 29) is available.
12. `docs/herdr.md` `### Answer from the notification`: a question without
    a question line gets no Reply; the notification stays until the agent
    stops waiting (a failed send leaves it); a computer whose `fluxd`
    sends no request numbers gets no answer from a notification; a second
    tap while an answer runs sends nothing → verify `git diff -- docs/herdr.md`
    stays inside that section.
    Deps: 10, 11
    Traps: none
13. File a new issue: "Check the dialog in fluxd before typing an answer",
    covering the dock and the notification (the desktop-answer race) →
    verify the issue URL in Evidence.
    Deps: none
    Traps: no secrets or private data in the issue.
14. Push; `check-android.yml` passes (unit tests incl. the new ones, lint,
    debug and release builds); `gh pr checks 93` lists no `nix` check
    (this is #92's O2: an `android/**`-only PR); then a fresh Codex diff
    review (r2) of `git diff origin/master...HEAD` → verify the CI result
    and the review triage.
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
   a sample action from `notify:agent*` sends nothing (H10). The sample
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

## Review triage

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

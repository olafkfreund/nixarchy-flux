---
status: draft
issue: 89
spec: spec/2026-12-10-89-android-notification-answer.md
tiers:
  1: "light — merge master into a docs-only branch, checked by go test"
  2: "heavy — answer path that types keys into an agent's terminal; no local compile (no Android SDK)"
  3: "heavy — changes when the answer is sent (after the keyguard dismiss); device behaviour"
  4: "heavy — the security fix of the answer path (3ed01e5); must land with steps 2-3"
  5: "light — push and PR; the check is CI's check-android.yml and go test"
reviewers:
  - codex (plan): "plan reviewer under agent-team mode; steps 2-4 are heavy"
  - codex (diff): "diff reviewer from a provider other than the implementer (Claude)"
files:
  - plan/2026-12-10-89-android-notification-answer.md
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
dependencies: []
---

# Plan: Answer an agent from its notification on Android

Branch `feat/89-android-notification-answer-approve-at-once` (the name is
from before WP6 was dropped; kept so the approval commits stay on it).
Upstream is the remote `upstream` = `bjarneo/flux`. The manager does all
steps in this session, in order; no step is handed off (each depends on
the one before, and none compiles locally).

Approved decisions (from the spec):

- Port upstream WP3 as `git cherry-pick -x` of `608546a`, `ea8bb86`,
  `3ed01e5`, in that order, in one PR. `3ed01e5` never lands alone.
- Do not port WP6 (`6b21af5`, `49dea5f`). Do not take upstream's
  Chats/Settings rework (WP5, WP9, WP15-18). No change to the approval
  code, `ApproveActivity`, Fingerprint first (#68), `fluxd`,
  `internal/proto`, the desktop apps or iOS.
- `AgentScreens.kt` conflict: keep the fork's line (upstream's uses WP4
  link-state code the fork lacks) and add only
  `QuestionChangedNote(d.id, agent.pane)`.
- After the last pick, `AgentAnswerActivity.kt`, `AgentNotice.kt` and
  `AgentDialogs.kt` equal `upstream/master`. `docs/herdr.md` takes
  upstream's Android paragraphs about the notification answer and keeps
  the fork's other text.
- No Android SDK on this host: Android verification is CI's
  `check-android.yml` (unit tests, lint, debug and release builds) on the PR.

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
| O2 sends only after unlock and only for the same dialog ID; otherwise opens the thread with the changed line | `AgentDialogsTest` (`aChangedDialogSendsNothing`, `aTimeoutSendsNothing`, `anUnreachableComputerGivesNull`, `sameIdSendsTheKeysOfTheNewRead`) and `AgentNoticeTest.replySendsOnlyForTheDialogOfTheNotice` in CI; the 3 files equal `upstream/master` | pre-merge |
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
2. `git cherry-pick -x 608546a`. Resolve `ui/AgentScreens.kt` as decided
   (fork's line plus `QuestionChangedNote(d.id, agent.pane)`); take the
   other files as upstream has them → verify `git diff --check HEAD~1`,
   no `<<<<<<<` in the tree (`git grep -n '^<<<<<<<'` finds nothing),
   `grep -n QuestionChangedNote android/app/src/main/java/org/omarchy/flux/ui/AgentScreens.kt`
   shows the call, and every symbol the new code uses from the fork exists
   (`git grep` for `Theme.Flux.Invisible`, `NOTIFY_PAGE`, `HerdrSync`,
   `fun locked`, `fun device`).
   Deps: 1
   Traps: rerere's staged resolution; WP4 symbols must not leak in.
3. `git cherry-pick -x ea8bb86` (send after the keyguard dismiss). Resolve
   `AgentAnswerActivity.kt` to upstream's version at `ea8bb86`
   (`git checkout ea8bb86 -- <file>`) and `docs/herdr.md` by placing the
   upstream paragraph in the fork's Android section → verify
   `git diff ea8bb86 -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt`
   is empty and `git grep -n '^<<<<<<<'` finds nothing.
   Deps: 2
   Traps: none
4. `git cherry-pick -x 3ed01e5` (security fix) → verify
   `git diff upstream/master -- android/app/src/main/java/org/omarchy/flux/ui/AgentAnswerActivity.kt android/app/src/main/java/org/omarchy/flux/core/AgentNotice.kt android/app/src/main/java/org/omarchy/flux/core/AgentDialogs.kt`
   is empty (if `upstream/master` changed a file after `3ed01e5`, take that
   version and record it under Deviations), `docs/herdr.md` describes the
   checks of `3ed01e5`, and `go test ./...` passes.
   Deps: 3
   Traps: the red check before this step: the same `git diff` is not empty.
5. Push the branch and open the PR linking intent, spec and plan; wait for
   `check-android.yml` → verify the `android` check passes (unit tests incl.
   `AgentDialogsTest` and `AgentNoticeTest`, lint, debug and release builds).
   Deps: 4
   Traps: a transient Maven failure (seen on #87) is rerun once; a second
   failure is a real failure.

## Post-merge

1. The owner installs the debug or next release APK and checks on a phone
   with Android 12+: the sample pages `notify:agent`, `notify:agent-reply`,
   `notify:agent-four`, `notify:agent-readonly`; an answer from the lock
   screen sends only after unlock; a changed question opens the thread
   with "The question changed. Pick again."

## Tests

- `go test ./...` → ok (no Go change expected).
- CI `check-android.yml` → `./gradlew :app:testDebugUnitTest :app:lintDebug
  :app:assembleDebug` and `:app:assembleRelease` pass.

## Rollback

Revert the merge commit of the PR. The feature is phone-only; no `fluxd`,
protocol or data change, so an older or newer desktop is unaffected.

## Deviations

None yet.

## Evidence

## Review triage

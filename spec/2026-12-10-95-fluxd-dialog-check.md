---
status: draft
issue: 95
intent: intent/2026-12-10-95-fluxd-dialog-check.md
---

# Spec: Check the dialog in fluxd before typing an answer

## Design

`fluxd` stamps every pane read it sends with a digest of the exact text it
sent. When the phone answers a dialog, it echoes the digest of the read it
checked, with that read's line count and format. Before it types, `fluxd`
reads the pane again with the same line count and format, digests that
text the same way, and types only when the two digests are equal. Nothing
parses a dialog in Go, and only `fluxd` ever computes a digest, so phone
and computer cannot disagree about how to compute it.

The phone keeps its own dialog-ID check (#89). The two checks chain: the
user saw dialog X, the phone's fresh read shows dialog X with digest D,
and `fluxd` types only while the pane still gives D.

```mermaid
sequenceDiagram
  participant P as Phone
  participant F as fluxd
  participant H as herdr
  P->>F: read (lines, format)
  F->>H: read pane
  F-->>P: output + digest D
  Note over P: dialog ID matches what the user saw
  P->>F: keys / prompt + seen D (lines, format)
  F->>H: read pane again
  alt digest equals D
    F->>H: send keys / input
    F-->>P: sent
  else digest differs
    F-->>P: sent, code "changed"
  end
```

### fluxd (`internal/core/`)

- `readHerdr` (`herdr.go:1190`): when it sets `reply["text"]`
  (`herdr.go:1228`), it also sets `reply["digest"]`. The digest is the
  first 16 hex characters of SHA-256 over the sent text, the truncated
  flag and the format, so a read in another format or one that was cut
  never matches. One helper, `herdrDigest(text string, truncated, ansi bool) string`,
  computes it for both uses.
- `handleHerdr` (`herdr.go:851`): the body gains `Seen string json:"seen"`.
  `Lines` and `Format` already exist in the body and are reused.
- `herdrKeys` and `herdrPrompt` (`herdr_control.go:87`, `:123`) gain a
  `seen` argument (and the read's lines and format). When `seen` is not
  empty, inside the `herdrReply` callback and before any herdr send call,
  `fluxd` reads the pane with the same calls `readHerdr` uses
  (`readAgentOutput`, same lines and format) and compares digests. On a
  mismatch, or when the read fails, it returns the new refusal
  `errHerdrChanged = herdrRefusal("The question changed. Pick again.")`,
  and `herdrReply` sets `reply["code"] = "changed"` the way it sets
  `"blocked"` (`herdr_control.go:244`). No keys or text are typed.
- An empty `seen` keeps today's behaviour (O4: older phones, the iOS and
  macOS clients, and ordinary prompts to a working agent).
- `herdrInput` (terminals) and `close` are unchanged.
- The log line does not gain pane text. It says "the question changed"
  on a refusal.

### Android

- `HerdrOutput` (`HerdrModel.kt:169`) gains `digest: String?`, parsed
  from the output packet; `AgentDialog` keeps the digest of the read it
  was parsed from (`parseDialog`, `AgentDialogs.kt`), plus that read's
  line count and format.
- `HerdrSync.sendKeys` and `sendPrompt` (`Herdr.kt:563`, `:642`) take an
  optional `seen` (digest, lines, format) and add `"seen"`, `"lines"`,
  `"format"` to the packet when given.
- Callers that answer a dialog pass it:
  - `AgentAnswerActivity.sendChoice` and the Reply path: the digest of the
    read that `verify` or `peek` just checked (not the notification's
    first read).
  - The dock in `AgentScreens.kt`: the digest of the screen output whose
    choices the user tapped, and for a typed answer to a free-text
    question the digest of the output that showed it.
- A `sent` packet with `code == "changed"`: the dock shows the existing
  `QuestionChanged` line; a notification answer releases its claim and
  the next tap opens the thread with the changed line, as for any other
  failed send (#89 behaviour).
- A computer whose outputs carry no `digest` is an older `fluxd`: the
  phone sends no `seen` and behaves as today (O4).

### Docs

- `docs/herdr.md`, `### Answer from the notification` and the dock
  section: replace the "not caught" paragraph that links #95 with one
  sentence: the computer checks the screen again just before it types.
  State the remaining limit (see Risks).
- The protocol notes for `flux.herdr` in `docs/herdr.md`: the `digest` field of `output`,
  the `seen` field of `keys` and `prompt`, and the `changed` code of
  `sent`.

### Scope decisions (from the intent's open questions)

1. Digest echo in `fluxd`, not a Go port of the dialog parser (see
   Alternatives).
2. Older phones without `seen` keep today's behaviour (recommended in the
   intent).
3. Both the dock and the notification answers send `seen`.

### Intent outcome O3

O3 asks that phone and `fluxd` derive the same dialog ID, proven by shared
test vectors. In this design the phone derives nothing: it echoes the
value `fluxd` gave it, so agreement holds by construction. O3 is proven by
a Go test that the same text, flag and format give the same digest and a
changed one does not, and a Kotlin test that the phone sends back the
digest of the read it checked, byte for byte. No cross-language vectors
are needed. If you want O3 reworded to match, the intent goes back for
re-approval; otherwise the spec reads it this way.

## Alternatives rejected

- **Port the dialog parser to Go** (`findChoices`, `findMenuChoices`,
  `agentAsk`, `opencodeAsk`, `parseDialog`, `dialogId`, plus the ANSI
  styling that `findMenuChoices` needs): several hundred lines in a second
  language that must stay in step with the Kotlin one forever. Each agent
  UI change would need two parser fixes and new shared vectors. The
  digest gives the same safety without it.
- **Phone digests normalised pane text**: the phone parses ANSI into
  `TermLine`s, and `fluxd` would have to normalise identically (wide
  characters, trailing spaces, styles). Any drift refuses every answer.
  Letting `fluxd` hash its own raw text avoids that.
- **Phone sends the expected dialog text back**: the same normalisation
  problem, and pane text travels a second time.
- **A compare-and-send in herdr**: herdr has no such call; out of scope
  for this repo.

## Risks

- **False "question changed"**: the digest covers the whole read (40
  lines for the notification, the screen's line count for the dock). If
  an agent redraws something while it waits for a choice, such as a timer
  or a spinner, every answer from the phone is refused. It fails closed;
  the user answers on the computer. The post-merge check covers Claude
  Code, Codex and opencode dialogs; if one redraws, a follow-up can hash
  only the last lines.
- **Remaining gap**: between `fluxd`'s second read and herdr's send there
  are still a few milliseconds, against seconds today. Only herdr could
  close it.
- **One more pane read per answer**: a local herdr call, tens of
  milliseconds; no extra round trip to the phone (O2).
- **Mixed versions**: covered by O4 in both directions; a newer `fluxd`
  ignores nothing it needs, an older `fluxd` ignores `seen` as an unknown
  JSON field (it decodes into a struct).
- Hosts: every computer running `fluxd` with `herdr_control = true`
  (p620, razer after a version bump and deploy); p510 only with the
  owner's OK.

## Verification

- O1: Go tests in `internal/core/herdr_test.go`, with its existing fake herdr: `keys` and `prompt`
  with a `seen` that no longer matches the pane send nothing and return
  `code: "changed"`; a failed second read also sends nothing. Kotlin
  tests: a `sent` packet with `code: "changed"` shows the changed line
  (dock) and releases the claim (notification).
- O2: Go test: a matching `seen` sends the keys or text exactly as today
  and adds one read call; the Android unit tests of #89 still pass
  unchanged; post-merge device check that an answer from the dock and
  from the notification goes through on Claude Code, Codex and opencode.
- O3: Go test that `herdrDigest` is stable for equal input and differs
  for a changed text, truncated flag or format; Kotlin test that the
  packet from `sendKeys`/`sendPrompt` carries the digest, lines and
  format of the checked read unchanged.
- O4: Go test that `keys` and `prompt` without `seen` behave as today;
  Kotlin test that an output with no `digest` gives a send packet with no
  `seen`; the existing `go test ./...` and Android suites pass.

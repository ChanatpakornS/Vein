---
id: VEIN-100
title: Send a text through LINE's Messaging API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 2)
acs: [AC-47]
deferred: []
depends_on: [VEIN-099]
status: done
---

# VEIN-100 — Send a text through LINE's Messaging API

## Goal

The one seam to LINE (D4), behind an interface, with the fake every later test uses. Nothing calls it yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 2 of plan 9 | AC-47 → Task 3 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 2.

- **`line.Messenger`** pushes one text to one LINE user with a channel
  access token and a retry key. `line.MessagingClient` is LINE's push API
  (`POST https://api.line.me/v2/bot/message/push`, the notice's ID in
  `X-Line-Retry-Key`); it cuts a text to LINE's 5,000 characters, refuses
  a malformed user ID before sending, and says whether a failure is worth
  trying again: 429, 5xx and network errors are `ErrPushFailed`, any other
  refusal `ErrPushRefused`, and 409 (already accepted under that retry
  key) is a success. No error carries the token.
- **`linetest.Messenger`** records each push and fails those its `Fail`
  says. Tests run the real client only against an `httptest` server.

## Implementation

### Round 1

VEIN-100 is done in one commit on `claude/project-thread-56v07j`. The full check suite passed before I committed. I did not push.

**Commits:** `c7d3ca8` VEIN-100 feat: send a text through LINE's Messaging API (with the Co-Authored-By and Claude-Session trailers)

**Files:**
- /home/user/Vein/src/server/internal/line/messaging.go (new)
- /home/user/Vein/src/server/internal/line/linetest/linetest.go (new)
- /home/user/Vein/src/server/internal/line/messaging_test.go (new)
- /home/user/Vein/src/server/internal/line/login.go (package doc comment only)

**Checks** (all run this round from src/server, with Postgres up at 127.0.0.1:55432):
- Before the code existed, `go test -count=1 ./internal/line/...` → exit 1. It failed at setup because the `linetest` package did not exist yet, as the plan expects.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. Every package passed, including `internal/line`.
- These tests cover AC-47:
  - `TestAC47APushSendsOneTextMessage`
  - `TestAC47ALongTextIsCutToLINEsLimit`
  - `TestAC47PushErrorsSayWhetherToTryAgain`, which has 8 subtests named `AC-47/...`

  `TestLinetestMessengerRecordsPushes` also passes; it tests the fake and does not cover an AC.
- Every test uses `httptest` only. Nothing calls LINE's real API.

**Plan deviations:** None. The plan's code went in word for word. The plan uses `userIDFormat` and `or()`, and both are still in `login.go` with the same meaning. VEIN-098 and VEIN-099 changed other files, none in `internal/line`. The hook did not inject the Go standards because the files were written through Bash, so I read `.claude/skills/go-standards/SKILL.md` myself first.

**Not done:** None. Nothing calls the Messenger yet; Task 3 (VEIN-101) wires it in. I left `docs/ticket/VEIN-100-...md` alone: it was already modified in the working tree, and I did not commit it.


### Round 2

I fixed all three Blocking items and all five Ride along items in one commit. Every QA case still passes, so nothing is held: no change is uncommitted and I did not write `vein100_held.diff`.

**Commits:** `8d42f2a` VEIN-100 fix: refuse unsendable tokens and retry keys, never follow redirects, cut text by UTF-16 units (with the Co-Authored-By and Claude-Session trailers). Not pushed.

**Files:**
- /home/user/Vein/src/server/internal/line/messaging.go
- /home/user/Vein/src/server/internal/line/http.go (new)
- /home/user/Vein/src/server/internal/line/login.go
- /home/user/Vein/src/server/internal/line/messaging_test.go

**Checks** (run this round from src/server, with Postgres up at 127.0.0.1:55432):
- First, `go test -count=1 ./internal/line/` with the new tests and no code change → FAIL, for the expected reasons:
  - no 408 retry;
  - no token or retry-key checks;
  - the context error was not exposed;
  - redirects were followed;
  - emoji were cut at 5000 characters instead of 5000 UTF-16 units.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. All packages pass, including `internal/line` and the whole of QA's `messaging_ac47_qa_test.go`.
- Every test uses `httptest` or an in-memory transport. Nothing calls LINE's real API.

**Feedback addressed:**
- **Blocking 1 (unsendable token, context):**
  - `Push` now refuses an empty token, or one with any byte outside printable ASCII (`0x21`–`0x7e`), as `ErrPushRefused` before LINE is asked. The error says only `push: token: ...`, never the token.
  - When the context is done, `Push` returns `fmt.Errorf("push: %w: %w", ErrPushFailed, ctx.Err())`. `errors.Is` matches both `context.Canceled` and `ErrPushFailed`.
  - That keeps both QA cases passing without changes:
    - "a cancelled push is tried again without the token" still gets `ErrPushFailed`.
    - "a token that cannot be sent is not echoed in the error" now gets `ErrPushRefused`. The test only asks for a non-nil error without the token.
  - New tests: `TestAC47PushRefusesWhatLINECannotTake` (empty token, CR/LF, a NUL byte, a space, a non-ASCII byte) and `TestAC47PushHonoursTheContext`.
- **Blocking 2 (retry key):** the retry key must be a dashed UUID (hex in either case), checked by `retryKeyFormat`. Anything else is refused as `ErrPushRefused` before sending. Tests cover an empty key, a key that is not a UUID, a UUID followed by CR/LF, and a UUID without dashes; an upper-case UUID is sent.
- **Blocking 3 (redirects, 408):**
  - `Push` copies the client, default or the caller's, and sets `CheckRedirect` to return `http.ErrUseLastResponse`. A 3xx is therefore never followed and becomes `ErrPushRefused`, and the caller's client is left unchanged.
  - 408 is now `ErrPushFailed`.
  - New tests: table rows for 408, 301, 307 and 308, and `TestAC47PushDoesNotFollowARedirect`. A real 307 points at a second fake server, which gets no push, both with the default client and with a caller's client.
- **Review 2 (cutting text):** `truncateUTF16` cuts at a character boundary by UTF-16 units. A text of at most 5000 bytes is returned as it is, with no allocation. New test `TestAC47ALongTextIsCutByUTF16Units` covers 5000 astral emoji, one emoji that would cross the limit and is left out, 2500 emoji sent whole, and Thai.
- **Review 5 (shared client):** new `http.go` holds one shared `defaultHTTP` client (10-second timeout) and the helper `httpClient(c)`. Both login.go and messaging.go use them. Both `HTTP` field docs now say a client you pass in must set its own Timeout.
- **Review 6:** the drain comment now reads "drained best-effort, capped at 64 KiB".
- **Review 7:** the package doc now says the Messenger is something "the notifier, internal/notify, is to use". The plan names `internal/notify`.
- **Review 8 (test fake and gaps):**
  - `fakeLINE` now records under a `sync.Mutex`.
  - The 409 row, and every other status row, now checks that LINE got exactly one request.
  - The other gaps are covered by the tests listed above.

**Plan deviations:**
- `fakeLINE` still returns `*[]pushRequest`, because QA's file reads it as `(*got)[...]` and I may not edit that file. The mutex guards the server's writes. Tests read the record only after their pushes return, and the HTTP round trip orders those reads after the writes.
- The token check is stricter than "invalid header bytes": it also refuses spaces and non-ASCII. LINE channel access tokens are printable ASCII.

**Held change:** None.

**Not done:** The review asked to check LINE's own counting rule against its docs. I did not, because nothing may call or depend on LINE here. Cutting by UTF-16 units is safe either way, since a text never has more characters than UTF-16 units. `docs/ticket/VEIN-100-...md` was already modified in the working tree; I left it alone and did not commit it.

## QA

### Round 1

**Verdict:** PASS

I found nothing blocking. The developer's tests already covered the main path, so my new tests check the limits the ticket names. All of them pass against `c7d3ca8` and I changed no production code.

**Commands** (Postgres was already running at 127.0.0.1:55432):
- `gofmt -l .` (from src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0. All packages pass, and a `-v` run shows 0 `--- SKIP`.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-100 --check --list-tests` → exit 0
- Leftover check: `psql postgres://vein:…@127.0.0.1:55432/vein_test` querying `pg_roles` and `pg_database` for `vein\_scratch\_%` → exit 0, no rows. I used the admin URL from testdb.go because `-U postgres` asks for a password.

**Tests added:** `TestAC47QAPushBoundaries` (15 subtests) and `TestAC47QALinetestMessengerConcurrent`, in /home/user/Vein/src/server/internal/line/messaging_ac47_qa_test.go, commit `34fbbf7`. They use `httptest` or an in-memory `RoundTripper` only, so nothing reaches LINE.

| AC | Tests | Result |
|---|---|---|
| AC-47 one text per push, with token, retry key, JSON and recipient | `TestAC47APushSendsOneTextMessage` | pass |
| AC-47 text cut to 5,000 characters, never mid-character | `TestAC47ALongTextIsCutToLINEsLimit`, `TestAC47QAPushBoundaries/AC-47/a text of exactly 5000 characters is sent whole`, `.../a text of 5001 characters is cut to 5000`, `.../a short text is sent whole` | pass |
| AC-47 409 counts as sent | `TestAC47PushErrorsSayWhetherToTryAgain/AC-47/a retry LINE already took is sent` | pass |
| AC-47 429, 5xx and network errors give `ErrPushFailed` | `.../a rate limit is tried again`, `.../LINE's failure is tried again` (500), `.../LINE out of reach is tried again`, `TestAC47QAPushBoundaries/AC-47/any 5xx is tried again (502)` and `(503)`, `.../a cancelled push is tried again without the token` | pass |
| AC-47 any other refusal gives `ErrPushRefused` (and not both errors) | `.../a malformed request is refused` (400), `.../a token LINE does not accept is refused` (401), `.../a user who cannot be reached is refused` (403), `TestAC47QAPushBoundaries/AC-47/any other refusal is refused (404)` and `(413)` | pass |
| AC-47 a malformed user ID is refused before LINE is called | `.../a malformed user ID is refused before LINE is asked`, plus 5 QA cases: empty, upper-case hex, 31 and 33 hex digits, a `C…` group ID | pass |
| AC-47 an empty endpoint uses `POST https://api.line.me/v2/bot/message/push` | `TestAC47QAPushBoundaries/AC-47/an empty endpoint pushes to LINE's push API` | pass |
| AC-47 no error carries the token | the token checks in each error subtest, plus `.../a token that cannot be sent is not echoed in the error` (a CR/LF token) | pass |
| AC-47 `linetest.Messenger` records each push, failed ones too, and is safe from many goroutines | `TestLinetestMessengerRecordsPushes`, `TestAC47QALinetestMessengerConcurrent` | pass |

AC-47 as a whole (the event table, in-app and LINE notices) is deferred to Task 3 and later tickets, as the ticket's table says. This ticket covers only the Messaging API seam.

**Regressions:** None

**Coverage check:** `Check: PASS`. Summary: pass 1, partial 0, untracked 0, deferred 0, fail 0, skipped 0, missing 0, not started 0. AC-47 has 234 passing tests across its tickets, and all 28 `internal/line` tests listed pass.

**Line coverage** (reported, not a gate):
- `internal/line`: 84.1%
- `internal/line/linetest`: 0.0% in-package. It has no tests of its own; `internal/line`'s tests exercise it.

**Notes** (none block the verdict):
- Only 200 and 409 count as success; any other 2xx would come back as `ErrPushRefused`. LINE's push API answers 200, so this does not break anything the ticket asks for.
- A token that is not a valid header value is reported as `ErrPushFailed` (a network-type error), without the token. The ticket does not say which error that case should give.
- `docs/ticket/VEIN-100-send-a-text-through-lines-messaging.md` was already modified in the working tree before I started, and I did not touch or commit it. Nothing was pushed.


## Feedback

### Round 1

QA verdict: PASS (34fbbf7 adds `TestAC47QAPushBoundaries` with 15 subtests, and a concurrency test for the fake). The code review found 8 items: 3 block this ticket and 5 ride along.

**Blocking**
1. Review 1: every `client.Do` error is counted as retryable. A stored token with invalid header bytes, or an empty token, would be retried forever, and a cancelled context reads as a LINE failure. Refuse an empty token, or one with invalid header bytes, as `ErrPushRefused` before sending, without the token in the error. Return the context's error when the context is done.
2. Review 3: `retryKey` is never validated. An empty key silently loses the no-double-send guarantee, and a malformed one becomes a permanent 400. Validate it as a UUID up front and refuse it with `ErrPushRefused`.
3. Review 4: a 307 or 308 redirect re-sends the POST, Authorization header included, to the redirect target, which can leak the bearer token to another host. Set `CheckRedirect` to return `http.ErrUseLastResponse`, so a redirect becomes a refusal. Count 408 as retryable.

**Ride along**
- Review 2: cut text by UTF-16 units, which is never longer than the code-point count, so astral emoji cannot push a message past LINE's limit. Skip the allocation for short texts, and test with astral emoji.
- Review 5: share one default HTTP client helper, with its 10-second timeout, between messaging.go and login.go. Document that a custom client must set its own timeout.
- Review 6: reword the drain comment to "drained best-effort, capped at 64 KiB".
- Review 7: the package doc names `internal/push`. The notifier is `internal/notify`, and nothing uses the Messenger yet.
- Review 8: guard `got` in messaging_test.go with a mutex, and add test rows for 408, 3xx, a bad token, a cancelled context and astral emoji.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's file passes unchanged, so QA was not re-run. The orchestrator checked commit `8d42f2a`:
- `gofmt -l .` printed nothing, and `go vet ./internal/line/...` passed.
- `go test -race -count=1 ./internal/line/...` passed.
- The developer's full run passed.
- The VEIN-100 coverage check passes.

For the story review: LINE's own counting rule for its 5,000-character limit was not checked. Text is cut by UTF-16 units, which is safe whichever rule LINE uses.

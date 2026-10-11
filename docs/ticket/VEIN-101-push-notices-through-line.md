---
id: VEIN-101
title: Push notices through LINE
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 3)
acs: [AC-47, AC-48, AC-10, AC-11, AC-58]
deferred: []
depends_on: [VEIN-100]
status: done
---

# VEIN-101 — Push notices through LINE

## Goal

The notifier (D3 to D6): every notice LINE carries reaches the person's linked LINE, through their organisation's own Official Account, with a link to the vein.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-48 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-10 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-11 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-58 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 3.

- **`notify.PushOrg`** works one organisation in three steps, never holding
  a transaction over HTTP: a short transaction settles what cannot be sent
  (no channel: `no_channel`; no link: `unlinked`, so the notice stays in
  the app, AC-10; older than a day or out of tries: `failed`) and claims a
  batch (`sending`, `FOR UPDATE SKIP LOCKED`); the pushes go out; a
  transaction per notice records `sent`, a retry at 1, 5, 15 or 60
  minutes, or `failed`. A claim no one reports back on is claimed again
  after 5 minutes.
- **`text.go`** writes each kind's message in the organisation's language
  (AC-11), dates in the Buddhist era in Thai, with a link to
  `https://<slug>.<base domain>/shifts/detail?id=…` or, for a roster, the
  roster's month. A rejection's reason goes to the taker alone.
- **`notify.Round` and `notify.Start`**: a loop in `vein-api serve` every
  `VEIN_NOTIFY_INTERVAL` (30 s) visits the organisations
  `orgs_with_notice_work` lists, each on its own. It pushes only with
  `VEIN_LINE_PUSH=on` (D6); otherwise the notices wait in the app. The
  tests and `serve`'s own tests run with the notifier off.

- **Carried from VEIN-099 review 5:** `push_tries` is capped at 10 by a CHECK. The claim must move a row to `failed` before an 11th try, or exclude rows at the limit, so a claim never trips the CHECK and rolls back the notifier's transaction. Test it.

## Implementation

### Round 1

The notifier is built and committed, and every check passed. The push_tries cap from VEIN-099's review is handled and has its own tests.

**Commits:** `7f48d6c` VEIN-101 feat: push notices through LINE

**Files:**
- /home/user/Vein/src/server/internal/notify/notify.go (new)
- /home/user/Vein/src/server/internal/notify/push.go (new)
- /home/user/Vein/src/server/internal/notify/text.go (new)
- /home/user/Vein/src/server/internal/notify/fixture_test.go (new)
- /home/user/Vein/src/server/internal/notify/push_test.go (new)
- /home/user/Vein/src/server/internal/notify/text_internal_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/notify_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/main_test.go
- /home/user/Vein/src/server/cmd/vein-api/main_acceptance_test.go
- /home/user/Vein/src/server/README.md

**Checks** (run in src/server, Postgres on 127.0.0.1:55432):
- Red step: `go test -count=1 ./internal/notify ./cmd/vein-api` → build failed with the plan's expected errors (`undefined: about`, `messageText` and so on).
- `gofmt -l .` → printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. Every package passed, including internal/notify, cmd/vein-api, internal/db and internal/httpapi. I ran it twice before committing and got no failures either time.

**Plan deviations:**
- **Push-state constants:** `push.go` and the tests use `notice.PushPending`, `PushSending`, `PushSent`, `PushUnlinked`, `PushNoChannel` and `PushFailed` instead of string literals. Inside the SQL, the states are now passed as parameters:
  - `settle` takes the state as `$2`, so its own conditions now start at `$3`;
  - the claim passes `PushSending` as a parameter;
  - `record` passes `pushed_at` as a nullable parameter. The plan used `CASE WHEN $3 = 'sent'`.
  - The `due` condition is built from the constants.
- **push_tries cap (VEIN-099 review 5):**
  - Notices that are out of tries are moved to `failed` before the claim, as in the plan.
  - As a second guard, the claim's subquery also skips any row with `n.push_tries >= MaxTries` (`AND n.push_tries < $5`). MaxTries is 5 and the CHECK allows up to 10, so a claim can never trip the CHECK and roll back the notifier's transaction.
  - New tests: "AC-47/a notice out of tries fails without tripping the tries cap" covers a pending notice at 10, a pending notice at MaxTries, and a lapsed `sending` claim at 10. Each must end `failed` with no push, no error and push_tries unchanged. "AC-47/the last try LINE does not take fails rather than retries" covers the last try. I added a `fixture.tries` helper for them.
- **Changes since 6d52adc:** the plan's diffs for main.go, main_test.go, main_acceptance_test.go and the README applied cleanly to 5dab736. Nothing else needed changing:
  - `MessagingClient{}` is still what `VEIN_LINE_PUSH=on` returns.
  - The notifier only ever produces UUID retry keys (the notice IDs) and real channel tokens.
  - Its cancellation handling already copes with `ErrPushFailed` wrapping `ctx.Err()`, because the claim lapses and is retaken after 5 minutes.
- **Safety:** nothing calls LINE's real API. The tests use `linetest.Messenger`, `VEIN_LINE_PUSH` is off unless set, and the tests run with `VEIN_NOTIFY_INTERVAL=0`.

**Not done:** I did not edit or commit the ticket file, `docs/ticket/VEIN-101-push-notices-through-line.md`. It already had uncommitted changes when I started, so I assumed the orchestrator made them. I did not run `ac_coverage.py`, which is QA's gate.


### Round 2

I fixed all five Blocking items and both Ride along items in one commit. Every Blocking item has a test that I watched fail first. Nothing was held back: every QA test passes unchanged, including `TestAC47QAARoundCutShortLosesNothing`, so there is no held diff.

**Commits:** `79670dc` VEIN-101 fix: recover per organisation, record each outcome on its own past shutdown, read the clock per claim and record, refuse a missing AppURL

**Files:**
- /home/user/Vein/src/server/internal/notify/notify.go
- /home/user/Vein/src/server/internal/notify/push.go
- /home/user/Vein/src/server/internal/notify/push_robust_test.go (new)
- /home/user/Vein/src/server/internal/notify/export_test.go (new; it exposes `RecordEach` to the tests only)

**Checks** (from src/server, Postgres up on 127.0.0.1:55432, all run this round):
- Red step: `go test -count=1 ./internal/notify -run 'Panicking|Shutdown|LongRound|OneRecord|NoAppURL'` failed for the expected reasons:
  - the panic propagated;
  - `record ... begin: context canceled`;
  - a push was sent under a lapsed claim, and `pushed_at` was the round's start;
  - the record error was nil and the good notice stayed `sending`;
  - nil-pointer panic in `claim`.
- `gofmt -l .` → printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok, including internal/notify and cmd/vein-api.

**Feedback addressed:**
- **Blocking 1 (panic stops the whole round)** → Round now calls `pushOrgSafe` for each organisation. It recovers a panic and turns it into that organisation's error, `push organisation <id> panicked: <v>\n<debug.Stack()>`, and Round goes on to the next organisation. Start logs that error, so the stack reaches the log. `roundOnce` keeps its own recover for a panic in `due`, now with the stack too.
  - Test: `TestAC58APanickingOrganisationLeavesTheOthersPushed`. A's push panics, B's notice is still sent, and the error names A's ID, the panic value and the stack.
- **Blocking 2 (outcomes lost on shutdown)** → `recordEach` records with `context.WithTimeout(context.WithoutCancel(ctx), 10s)`, and returns at once when nothing was sent.
  - A push that fails after ctx has ended is not recorded. Whether LINE took it is unknown, so it stays claimed and is retaken after `claimFor` with the same retry key. This is why the QA cut-short test still passes: its only push fails during the cancellation.
  - Tests: `TestAC47AShutdownRecordsWhatLINETook`. In the first subtest the push succeeds and then ctx is cancelled: it is recorded `sent`, the unsent notice stays `sending`, and there is no error. In the second the push fails while ctx is cancelled: the notice stays `sending` with `push_tries` at 1.
- **Blocking 3 (one `now` for the whole round)** → the internal `round` and `pushOrg` take a clock. Start passes its clock, which is read for the due list, each organisation's claim, and each notice's record.
  - Test: `TestAC47ALongRoundClaimsWithTheTimeOfTheClaim` runs Start with a fake clock where each push takes 6 minutes. No push is sent under a claim that has lapsed. `pushed_at` for A is t0+6m and for B is t0+12m.
- **Blocking 4 (one transaction for every outcome)** → each outcome is now recorded in its own `db.InOrg` transaction. `record` returns the new state, and the counts go up only after that transaction commits. A failure for one notice is collected and the loop carries on. All failures come back through `errors.Join`, and Start logs them.
  - Test: `TestAC47OneRecordFailingLeavesTheOthersRecorded` records a malformed ID and then a real claimed notice. The error names the bad ID, the real notice ends `sent`, and the count is `Pushed{Sent:1}`.
- **Blocking 5 (nil `AppURL` panics)** → added `notify.ErrNoAppURL`. Round returns it before visiting any organisation, and PushOrg returns it before the claim transaction, so nothing is settled.
  - Test: `TestAC47NoAppURLIsRefused`. Both Round and PushOrg return `ErrNoAppURL`. Ann's and Ben's notices both stay `pending`, so the settle step did not run either, and nothing is pushed.
- **Review 5 (ride along)** → `Done` is removed. `Pushed` now has `add`, and Round and Start return and log `Pushed`. QA's `done.Sent` still compiles.
- **Review 6 (ride along)** → the join in `digestShifts` is now `JOIN shifts s ON s.org_id = current_org_id() AND s.id = d.id`. The existing digest tests and the QA test pass.

**Plan deviations:**
- The exported `Round(ctx, pool, cfg, now, orgs)` and `PushOrg(..., now)` keep their signatures, because QA's tests call them; they now use a clock fixed at `now`. Only Start uses the real clock, through the unexported `round` and `pushOrg`. The review suggested changing Round to take a clock; I did not, so that QA's file needs no change.
- Start still only logs errors while ctx is live, as before. As a result, a record failure that happens during shutdown is not logged.

**Not done:** No held change; /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein101_held.diff was not created. I did not edit the ticket file, which still has the orchestrator's uncommitted changes. Nothing calls LINE's real API: every test uses `linetest.Messenger`. I did not push.

## QA

### Round 1

**Verdict:** PASS

The full suite passes, no test was skipped, and the coverage check passes. I added 9 acceptance tests and every one passes. I found nothing that blocks the ticket.

**Commands:** (all run from `src/server` unless noted; Postgres was already up on 127.0.0.1:55432)
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok. This is your command with `-cover` added.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -run QA -v ./internal/notify/` → exit 0
- (repo root) `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-101 --check --list-tests` → exit 0
- Leftover check: `psql postgres://vein:…@127.0.0.1:55432/vein_test -c "SELECT … pg_roles / pg_database LIKE 'vein\_scratch\_%'"` → exit 0, no rows. The first two attempts as OS user `postgres` failed on a password prompt, so I ran it as the test admin role.

**Tests added:** commit `6ef1a75` ("VEIN-101 test: acceptance tests for AC-47, AC-10, AC-58"), with the requested trailers. All are in `/home/user/Vein/src/server/internal/notify/push_qa_acceptance_test.go` (package `notify_test`):
- `TestAC47QARetriesFollowTheSchedule`: retries at 1, 5, 15 and 60 minutes. Nothing is sent one second early; the 5th try fails.
- `TestAC47QAADayOldIsTheLimit`: a notice is sent at 24 h minus 1 s; at exactly 24 h it fails unsent.
- `TestAC47QAARoundPushesOneHundredOldestFirst`: with 101 notices, the first round sends 100 and the newest goes in the next round.
- `TestAC47QAPushesAtOnceSendEachNoticeOnce`: 4 pushes running at once send each of 40 notices exactly once.
- `TestAC47QAARoundCutShortLosesNothing`: after a cancelled round, the claim holds for 5 minutes, then the notices are taken again and sent with the same retry key.
- `TestAC10QAWithoutLINETheNoticeIsListedInTheApp`: in one round a linked person is sent the notice and an unlinked one is not. The unlinked person's notice shows up through `notice.List`, unread.
- `TestAC58QAEachOrganisationPushesWithItsOwnChannel`: a round over A leaves B's notice pending. B's push uses B's own token and B's subdomain.
- `TestAC58QAADigestNeverNamesAnotherOrganisationsShift`: an A digest whose payload names B's shift does not show it.
- `TestAC58QAOneOrganisationsFailureLeavesTheOthersDone`: a malformed organisation ID makes `Round` return an error, and the valid organisation's notice is still sent.

No real LINE API is called: every push goes to `linetest.Messenger`. `VEIN_LINE_PUSH` was never set.

| AC | Tests | Result |
|---|---|---|
| AC-47 | `TestAC47ANoticeReachesLINEWithALinkToTheVein`, `TestAC47AFailedPushIsTriedAgain/*` (including the tries-cap cases from VEIN-099 review 5), `TestAC47ARejectionTellsTheTakerWhy`, `TestAC47APublishedRosterLeadsToTheRoster`, `TestAC47TheNotifierRunsUntilStopped`, `TestAC47EveryKindLINECarriesHasWords/*`, `TestAC47LINEPushIsOffUnlessTurnedOn`, `TestAC47QA*` (5 tests) | pass |
| AC-48 | `TestAC48AWithdrawalIsNeverPushed`, `TestAC47EveryKindLINECarriesHasWords/AC-48/a_withdrawal_has_no_words`, plus the VEIN-099 queue tests | pass |
| AC-10 | `TestAC10WithoutLINETheNoticeStaysInTheApp/*`, `TestAC10QAWithoutLINETheNoticeIsListedInTheApp`, plus the existing banner tests (web) | pass |
| AC-11 | `TestAC11TheMessageIsInTheOrganisationsLanguage`, `TestAC11DatesInThaiAndEnglish`; Thai Buddhist-era text is also checked by the AC-47 message tests | pass |
| AC-58 | `TestAC58TheNotifierKeepsOrganisationsApart`, `TestAC58QAEachOrganisationPushesWithItsOwnChannel/*`, `TestAC58QAADigestNeverNamesAnotherOrganisationsShift`, `TestAC58QAOneOrganisationsFailureLeavesTheOthersDone` | pass |

**Regressions:** None

**Coverage check:** `Summary: pass 5 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0` / `Check: PASS`

**Line coverage** (reported, not a gate):
- internal/notify 88.1%
- cmd/vein-api 98.1%
- internal/line 85.5%
- internal/notice 82.9%
- internal/db 90.5%
- internal/httpapi 86.8%
- internal/trade 80.4%
- internal/org 94.0%
- internal/people 91.3%
- internal/rules 92.6%
- internal/roster 83.5%
- internal/rbac 74.8%
- internal/testdb 74.3%
- internal/line/linetest 0.0% (a test fake)
- the remaining packages are between 80.6% and 100%

**Notes:**
- Overrides (AC-48) have no notice kind of their own. That matches plan decision D2: the approval's LINE message does not mention the override, and it shows in the audit log. No test checks that the approval message leaves the override out.
- The AC-10 banner is web code that earlier tickets cover, and it passes.
- The 5,000-character limit is applied in `line.MessagingClient` and tested in `internal/line`.
- The ticket file `/home/user/Vein/docs/ticket/VEIN-101-push-notices-through-line.md` still has the uncommitted changes it had before I started. I did not touch it.


## Feedback

### Round 1

QA verdict: PASS (6ef1a75 adds 9 acceptance tests). The code review found 7 items: 5 block this ticket and 2 ride along.

**Blocking**
1. Review 1: the panic recovery wraps the whole round. One organisation that panics every round stops pushes for every organisation after it, and the stack is lost. Recover per organisation, turn the panic into that organisation's error, log the stack, and continue.
2. Review 2: on shutdown, `record` runs with the cancelled context, so the outcomes of pushes LINE already took are lost. Those notices are claimed again and burn tries, and the last one is marked `failed` although LINE has it. Record with `context.WithoutCancel` and a short timeout, and skip the record when there are no results.
3. Review 3: one `now` from the start of the round is used for every organisation's claim deadline, retry time and `pushed_at`. A long round can claim with a deadline already past, so another round re-claims the notices mid-send. Read the clock per organisation for the claim, and again for the record.
4. Review 4: every outcome is written in one transaction. One failing UPDATE rolls back all of a batch's outcomes, including notices already sent. Record each notice on its own, either with a savepoint per notice or with InOrg per notice. Log and continue on a per-row error.
5. Review 7: a nil `AppURL` with a Messenger panics inside the claim transaction on every round. Refuse it up front with an error.

**Ride along**
- Review 5: drop `Done`, which only wraps `Pushed`, and give `Pushed` the `add` method.
- Review 6: add `org_id` to the `digestShifts` join on `shifts`, as every other join in the file has, rather than relying on row-level security alone.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's file passes unchanged, so QA was not re-run. The orchestrator checked commit `79670dc`:
- `gofmt -l .` printed nothing, and `go vet` passed on `./internal/notify` and `./cmd/vein-api`.
- `go test -race -count=1 ./internal/notify/ ./cmd/vein-api/` passed.
- The VEIN-101 coverage check passes.
- The developer's full run had every package ok.

For the story review:
- A record failure during shutdown is not logged.
- A push that fails while the round is cancelled is left claimed, and is retaken after 5 minutes with the same retry key.

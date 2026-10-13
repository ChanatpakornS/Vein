---
id: VEIN-102
title: Remind 12 hours before the cutoff
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 4)
acs: [AC-47]
deferred: []
depends_on: [VEIN-101]
status: done
---

# VEIN-102 — Remind 12 hours before the cutoff

## Goal

The reminder (D7): 12 hours before a listing's cutoff, whoever its trade waits on is told once, in the app and through LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 4 of plan 9 | AC-47 in the browser → Task 10 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 4.

- **`trade.RemindDue`** finds the open and pending listings of published
  rosters whose cutoff is 12 hours away or less and not reached, that wait
  on someone: an open release with an active request waits on its holder
  to pick; a pending release on the approvers it is routed to; an open
  vacancy with an active request on the approvers its requesters are
  routed to. It locks each (`SKIP LOCKED`), sends `trade.reminder`, and
  stamps `reminded_at`, so each listing is reminded about once.
- **`notify`**'s round gives the reminders and then pushes them, in one
  transaction per organisation; a failed reminder does not stop the
  pushes.

## Implementation

### Round 1

**Commits:** `9a12284` VEIN-102 feat: remind 12 hours before the cutoff

**Files:**
- /home/user/Vein/src/server/internal/trade/remind.go (new)
- /home/user/Vein/src/server/internal/trade/remind_test.go (new)
- /home/user/Vein/src/server/internal/notify/notify.go
- /home/user/Vein/src/server/internal/notify/push.go
- /home/user/Vein/src/server/internal/notify/export_test.go
- /home/user/Vein/src/server/internal/notify/remind_test.go (new)
- /home/user/Vein/src/server/internal/notify/fixture_test.go

**Checks** (run from src/server, all in this round):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok, including trade, notify, notice and db

Before the code existed, the new tests failed for the reason the plan expects: `d.Reminded undefined (type notify.Pushed ...)` and `undefined: trade.RemindDue`.

**Plan deviations:**
- **Where `Reminded` lives:** I added `Reminded int` to `notify.Pushed`, and `Pushed.add` now sums it. I did not bring back `Done`. This keeps `Round`'s signature and QA's `notify.Pushed{...}` comparisons unchanged. A plain push always leaves `Reminded` at 0. `Start` now logs `"reminded"`.
- **Per-organisation work:** the plan's `orgRound` became `orgRound(ctx, pool, orgID, cfg, clock)`, built on the current code. It calls a new `remindOrgSafe` and then the existing `pushOrgSafe`, and returns both errors joined.
  - `remindOrgSafe` runs `trade.RemindDue` in one `db.InOrg` transaction at `clock()`. It turns a panic into an error that carries its stack and the organisation ID, and returns 0 reminded when it fails.
  - So a failed or panicking reminder still lets the push go ahead, and per-organisation recovery and the clock read per organisation are kept.
  - The `ErrNoAppURL` check at the top of `round` stays as it was.
- **Extra regression test:** the design note says "a failed reminder does not stop the pushes", and the plan had no test for it.
  - I added a package variable `remindDue = trade.RemindDue` in notify.go, and a `FailReminders(t, fn)` helper in export_test.go that replaces it until the test ends.
  - The new test, `TestAC47AFailedReminderLeavesThePushToGoAhead`, has two subtests: `AC-47/an error` and `AC-47/a panic`.
- **Small fixes to the plan's text:** the extracted `remind.go` lost its stray code-fence line, and one long log line in `Start` was rewrapped. `trade/remind.go` and the two plan tests are otherwise the plan's code as written. Every helper they use exists at HEAD (`Route`, `unique`, `nonEmpty`, `scanListing`, `rbac.HoldersOf`, `notice.KindTradeReminder`, `listings.reminded_at`).
- I edited the Go files through Bash and loaded the go-standards skill myself first, since Bash edits skip the hook.

**Not done:** None. No QA files were touched, nothing was held back (no held diff), and nothing calls LINE's real API: the tests use `linetest.Messenger`. The working tree still has the orchestrator's change to docs/ticket/VEIN-102-remind-12-hours-before-the-cutoff.md, which I left alone and did not commit.


### Round 2

All five Blocking items and the Ride along item are fixed in one commit. Each Blocking item has a test, gofmt, vet and the full test suite pass, and no change was held back.

**Commits:** `cf9027a` VEIN-102 fix: recheck, lock the shift and isolate each listing's reminder (has the requested Co-Authored-By and Claude-Session trailers)

**Files:**
- /home/user/Vein/src/server/internal/trade/remind.go
- /home/user/Vein/src/server/internal/trade/remind_test.go
- /home/user/Vein/src/server/internal/trade/remind_internal_test.go (new)
- /home/user/Vein/src/server/internal/trade/export_test.go
- /home/user/Vein/src/server/internal/notify/notify.go
- /home/user/Vein/src/server/internal/notify/export_test.go
- /home/user/Vein/src/server/internal/notify/remind_test.go

**Checks** (run from src/server in this round, Postgres up at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok (linetest has no test files). The QA tests in `remind_qa_acceptance_test.go` and `push_qa_acceptance_test.go` pass unchanged.

To check each new trade test, I temporarily put back the old behaviour in its code and saw the test fail, then restored the fixed code:
- Stamping with an empty audience: the empty-audience test failed.
- The old narrow recheck under the lock: the recheck test failed.
- Aborting the loop on a listing's error: the failed-listing test failed.
- An unlocked shift read: the shift-lock test failed, because `RemindDue` returned without waiting for the lock.
- Rolling back on `ErrNotReminded` in notify: the notify test failed.

**Feedback addressed:**
1. **Stamp when no one is told** → `remind` now stamps `reminded_at` only when `notice.About` actually told at least one person, and only then reports it reminded. This also covers recipients who are inactive.
   - Test: `TestAC47AReminderThatTellsNoOneIsNotUsedUp`. A pending release routed to no approvers is not stamped and no one is told; the next `RemindDue` reminds Pat.
2. **One listing's error rolls back the organisation** → each listing now runs in `db.InSavepoint`. A failed listing is undone on its own, its error is collected, and the loop carries on.
   - When some listings fail, `RemindDue` returns the count of reminders that stand and an error wrapping the new `trade.ErrNotReminded`. If the context ended, the savepoint rollback fails, so it stops and returns a plain error.
   - In notify, `remindOrgSafe` commits on `ErrNotReminded`, returns the partial count and reports the error. Any other error still rolls back and counts 0.
   - Tests: `TestAC47AFailedListingLeavesTheOthersReminded` in trade, and `TestAC47RemindersGivenBeforeAFailedListingArePushed` in notify. The second uses a new `FailSomeReminders` test helper.
3. **Only part of the predicate rechecked under the lock** → the candidate query's full condition is now one shared SQL fragment, `due` (state, `reminded_at`, published roster, window, live request). The lock query rechecks it through `EXISTS (... AND l.id = $3 AND s.id = $4) FOR UPDATE SKIP LOCKED`.
   - Test: `TestAC47AReminderChecksTheListingIsStillDueUnderTheLock`. A listing whose request was withdrawn, and one outside the window, are passed straight to `remind`; neither is reminded or stamped.
4. **Listing locked before the shift** → the candidate query now also returns the shift ID, and `remind` calls `roster.LockShift` before locking the listing. The shift's unit and holder come from that locked row. There is no `org.LockOrg`.
   - Test: `TestAC47AReminderWaitsForTheShiftAndRemindsItsHolder`. Another transaction holds the shift's lock and hands the shift from Ann to Dee; `RemindDue` waits for it and reminds Dee, not Ann.
5. **The `default` branch also took a pending vacancy** → a vacancy can never be pending; there are two guards:
   - In `trade/state.go`, `transitions[KindVacancy]` has only `Open`, and its pick is the approval (`EventApprove` goes straight to `Approved`).
   - Migration 0019 has the CHECK constraint `listings_vacancy_check` (`kind = 'release' OR (... state <> 'pending')`).

   The routing now lives in a new pure function, `audience`, with three explicit cases: open release, pending release and open vacancy. Any other kind and state pair is an error, and so is a pending release with no picked request. Requesters of an open vacancy are now read as `state = 'active'` only.
   - Test: `TestAC47OnlyAListingThatWaitsOnSomeoneHasAnAudience` in the new internal test file.

**Ride along (Review 6)** → one generic deferred helper, `recovered[T any](what string, result *T, err *error)`, now replaces the three copies in `remindOrgSafe`, `pushOrgSafe` and `roundOnce`. Every caller now zeroes its result after a panic. For `pushOrgSafe` that matches what it already returned, because its named result was never assigned before a panic. The existing panic tests cover it; I added no new test.

**Plan deviations:**
- `remind` now takes the shift ID too: `remind(ctx, tx, tree, holders, listingID, shiftID, now)`.
- A new internal `remindDue(ctx, tx, now, one)` sits behind `RemindDue`, so tests can make one listing fail.
- New test-only exports in trade's export_test.go: `RemindOne` and `RemindDueFailing`.
- `trade.ErrNotReminded` is a new exported sentinel.

**Held change:** none. I edited no QA file and wrote no held diff.

**Not done:** None.
- Nothing calls LINE's real API; the notify tests use `linetest.Messenger`.
- I did not push.
- The orchestrator's edit to docs/ticket/VEIN-102-remind-12-hours-before-the-cutoff.md is still uncommitted and untouched.

## QA

### Round 1

**Verdict:** PASS

The full suite, vet and gofmt are clean, the coverage check passes, no test was skipped, and no scratch roles or databases were left behind. I added six acceptance tests and all of them pass.

**Commands:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -count=1 -v ./... | grep -- '--- SKIP'` → no skipped tests
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-102 --check --list-tests` → exit 0
- Leftover check: `psql postgres://vein:vein@localhost:55432/vein_test -c "count of pg_roles / pg_database LIKE 'vein_scratch_%'"` → exit 0, 0 roles and 0 databases. Connecting as the `postgres` user failed because it needs a password, so I ran the check as the admin role the tests use.

**Tests added:** these tests are in `/home/user/Vein/src/server/internal/trade/remind_qa_acceptance_test.go`, commit `f363ce0` (`VEIN-102 test: acceptance tests for AC-47`, with the requested trailers):
- `TestAC47QAReminderWindowBoundaries`
- `TestAC47QAAnotherOrganisationsListingIsNotReminded`
- `TestAC47QANothingPendingNoReminder`
- `TestAC47QAPendingTradeRemindsTheRoutedApproversNotTheTaker`
- `TestAC47QAVacancyRemindsEveryRequestersApprovers`
- `TestAC47QALockedListingIsSkippedAndRemindedNextRound`

| AC | Tests | Result |
|---|---|---|
| AC-47 (the 12h row: opens exactly 12h before the cutoff, none earlier) | developer: `TestAC47TwelveHoursBeforeTheCutoff.../AC-47/more than 12 hours...`, `.../12 hours before the cutoff the holder is reminded to pick`; QA: `TestAC47QAReminderWindowBoundaries/AC-47/a minute before the 12 hours no one is reminded` | pass |
| AC-47 (still reminded up to the cutoff; none at the cutoff) | QA: `TestAC47QAReminderWindowBoundaries/AC-47/a minute before the cutoff the holder is still reminded`; developer: `TestAC47NoReminderAtOrAfterTheCutoff` | pass |
| AC-47 (who is reminded: holder, routed approvers, vacancy approvers) | developer: `.../a pending trade's approvers are reminded to decide`, `.../a vacancy's approvers are reminded to pick`; QA: `TestAC47QAPendingTradeRemindsTheRoutedApproversNotTheTaker` (the picked taker Pat is excluded, so the reminder goes up to Sam), `TestAC47QAVacancyRemindsEveryRequestersApprovers` (Pat and Sam, once each) | pass |
| AC-47 (only while an action is pending) | developer: `.../a listing no one asked for waits on no one`; QA: `TestAC47QANothingPendingNoReminder/AC-47/a cancelled release...`, `.../an open release whose request was withdrawn...` | pass |
| AC-47 (reminded once) | developer: `.../a listing is reminded about once`, plus the second round in `TestAC47TheNotifierRemindsAndPushesTheReminder`; QA: `TestAC47QALockedListingIsSkippedAndRemindedNextRound` (a locked listing is skipped without waiting, and the next round reminds about it) | pass |
| AC-47 (another organisation's data) | QA: `TestAC47QAAnotherOrganisationsListingIsNotReminded` | pass |
| AC-47 (in-app and through LINE, with a link to the detail page) | developer: `TestAC47TheNotifierRemindsAndPushesTheReminder` (uses linetest.Messenger, link `/shifts/detail?id=`); the trade tests read the in-app notices | pass |
| AC-47 (a failed reminder does not stop the push) | developer: `TestAC47AFailedReminderLeavesThePushToGoAhead/AC-47/an error`, `/AC-47/a panic` | pass |

AC-47 in the browser is deferred to plan 9, Task 10, as the ticket says.

**Blocking findings:** None.
**Regressions:** None.
**Coverage check:** `Check: PASS`

**Line coverage** (reported only, not a gate):

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 86.8% |
| line | 85.5% |
| line/linetest | 0.0% |
| names | 100.0% |
| notice | 82.9% |
| notify | 89.8% |
| org | 94.0% |
| people | 91.3% |
| rbac | 74.8% |
| roster | 83.5% |
| rosterimport | 90.1% |
| rules | 92.6% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.9% |
| track | 95.2% |
| trade | 80.2% |

I did not push, add packages, or change production code or docs. The orchestrator's uncommitted edit to `docs/ticket/VEIN-102-remind-12-hours-before-the-cutoff.md` is still in the working tree, untouched.


## Feedback

### Round 1

QA verdict: PASS (f363ce0 adds 6 acceptance tests). The code review found 6 items: 5 block this ticket and 1 rides along.

**Blocking**
1. Review 1: `remind` stamps `reminded_at` even when nobody was told. That happens when the audience is empty, for example a vacancy whose only requester withdrew, or a route with no approvers. The listing then loses its one reminder for good. Do not stamp when the audience is empty, and test it.
2. Review 2: one listing that errors aborts the loop, and the whole organisation's reminder transaction rolls back. Reminders already given are undone and sent again, and the bad listing blocks every later one on every tick. Run each listing in a savepoint, collect its error and carry on, and keep the count of the listings that did commit.
3. Review 3: under the lock, only `state` and `reminded_at` are checked again. A withdrawal or roster change between the two queries gets a stale reminder and a stamp. Check the candidate query's full predicate again under the lock: the window, the published roster and the live request.
4. Review 4: `remind` locks the listing before the shift and reads the shift unlocked, against the order in state.go (shift, then listing). A concurrent hand-over can then remind the old holder. Lock the shift with `roster.LockShift` before the listing.
5. Review 5: the `default` branch also takes a pending vacancy, which would remind the approvers of requesters who were not picked. Make each kind and state case explicit. A pending vacancy goes only to the picked requester's approvers, if that state exists, and any other pair is an error.

**Ride along**
- Review 6: the recover-and-stack wrapper is now written three times in notify.go, and the copies have already drifted. Share one deferred helper.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's files pass unchanged, so QA was not re-run. The orchestrator checked commit `cf9027a`:
- `gofmt -l .` printed nothing, and `go vet` passed on `./internal/trade` and `./internal/notify`.
- `go test -race -count=1 ./internal/trade/ ./internal/notify/` passed.
- The VEIN-102 coverage check passes.
- The developer's full run had every package ok.

For the story review:
- A vacancy can never be pending. The state machine and the CHECK `listings_vacancy_check` both prevent it.
- A reminder is stamped only when at least one person was told.

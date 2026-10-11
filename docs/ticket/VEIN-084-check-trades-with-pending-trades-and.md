---
id: VEIN-084
title: Check trades with pending trades and counts
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 3)
acs: [AC-42, AC-45, AC-59]
deferred: []
depends_on: [VEIN-083]
status: done
---

# VEIN-084 — Check trades with pending trades and counts

## Goal

Plan 7 left trading to count trades (its D9 and D14). This task counts them and makes many checks cheap.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-42 | Task 3 of plan 8 | Open for me → Task 12 |
| AC-45 | Task 3 of plan 8 | Open for me → Task 12 |
| AC-59 | Task 3 of plan 8 | Open for me → Task 12 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 3.

- **`rules.Checker`** reads once what checks share: the unit tree, the
  zone and the cutoff, each person, each track's rules, each shift, and
  each taker's published schedule, read with a month's margin so the
  checks of neighbouring days find it read (AC-59). `rules.Check` is now a
  `Checker` of its own, so Plan 7's callers do not change.
- **`rules.Request.Adds`** are shifts the taker is taking in trades still
  pending; they join the taker's schedule as if held (D5).
- **`trade.Trades`** counts a person's trades in a range, approved or
  pending, given or taken, other than one listing; vacancies and
  reassignments are not trades (D7). **`trade.PendingTakes`** lists the
  shifts of listings whose picked request is the person's.
- **`checker`** (unexported) fills `TakerTrades`, `HolderTrades` and
  `Adds` for an action's check, for the shift's month.

## Implementation

### Round 1

VEIN-084 is implemented as plan 8 Task 3 sets it out, with no changes, and committed. All checks pass.

**Commits:** `efe6527` VEIN-084 feat: check trades with pending trades and counts

**Files:**
- /home/user/Vein/src/server/internal/rules/check.go (modified)
- /home/user/Vein/src/server/internal/rules/checker_test.go (new)
- /home/user/Vein/src/server/internal/trade/check.go (new)
- /home/user/Vein/src/server/internal/trade/check_test.go (new)
- /home/user/Vein/src/server/internal/trade/export_test.go (new)

**What changed:**
- In `rules`: added `Checker`, `NewChecker`, `Preload`, `Tree`, `Zone` and `CutoffHours`, plus `Request.Adds`. `rules.Check` now runs its own `Checker`, so Plan 7's callers and tests did not change.
- In `trade`: added `Trades`, `PendingTakes` and the unexported `checker` / `newChecker`.

**Test-first:**
- Before the code existed, `go vet ./internal/rules ./internal/trade` failed for the reasons the plan expects: `with.Adds undefined` and `undefined: newChecker`.
- After the code, each new test passed:
  - `TestAC42PendingTradesCountInTheTakersSchedule` (3 subtests)
  - `TestAC59ACheckerReadsWhatChecksShareOnce`
  - `TestAC45TradesAreCountedGivenAndTaken` (7 subtests)
  - `TestAC42AnActionsCheckCountsTradesAndPendingTakes`

**Checks** (from `src/server`, against Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- A count of `vein_scratch_%` roles and databases in `pg_roles` / `pg_database` → 0 roles, 0 databases
- No web files changed, so I did not run the web checks.

**Plan deviations:** None.
- The plan's `rules/check.go` diff, written against 9c073d7, applied cleanly to the current file with `git apply`.
- VEIN-082's `trade.ErrUnknownKind` and VEIN-083's `Route` / `route` split are in `trade/state.go` and `trade/route.go`, which this task does not touch, so nothing needed adapting.
- The fixtures the tests use (`newTrading`, `addRun`, `newFixture`, `shift`, `in`, `at`, `bangkok`) and the identifiers the code calls (`roster.MonthAt`, `roster.GetShift`, `trade.KindVacancy`, `trade.Pending`) all exist as the plan assumes.
- Decided default 1 (D7) is applied: vacancies and reassignments are not counted as trades.

**Not done:** Nothing within the ticket's scope. The unexported `trade.newChecker` and `checker` are used only by the tests' `CheckFor` for now. The later Plan 8 tasks, from Task 4 on, call them from the actions, as the plan intends.


### Round 2

I fixed blocking findings 1–3 and ride-along 4 in one commit. The full Go suite passes, QA's tests included. None of the fixes contradicted QA's assertions, so I held nothing back and did not write `vein084_held.diff`.

**Commits:** `73844b4` VEIN-084 fix: validate listing IDs, reset checker caches, list only published pending takes

**Files:**
- /home/user/Vein/src/server/internal/trade/check.go
- /home/user/Vein/src/server/internal/rules/check.go
- /home/user/Vein/src/server/internal/trade/check_reset_test.go (new)
- /home/user/Vein/src/server/internal/trade/check_test.go
- /home/user/Vein/src/server/internal/trade/export_test.go
- /home/user/Vein/src/server/internal/rules/checker_test.go

**Checks** (from `src/server`, Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- `check_qa_acceptance_test.go` is unchanged since 84261d9 (checked with `git diff --quiet`).

**Test-first:** I wrote the tests first and added empty `Reset`/`reset` stubs so they would compile. Every new test then failed for the reason it targets:
- The non-UUID listing ID gave SQLSTATE 22P02, then 25P02 (transaction aborted).
- The checks after a write read stale data: trades stayed at 1, rest passed, and there was no `ErrOwnShift`.
- The unpublished pending take was still listed, and the taker's check failed with "not found".
- The same check with the IDs in upper case took 3 more reads.

After the fixes, all of them pass.

**Feedback addressed:**
1. **Unvalidated `exceptID`** → a new helper, `listingParam`, runs `db.CheckID` before the query. `Trades` and `PendingTakes` both use it, so a non-UUID listing ID returns an error wrapping `db.ErrNotFound` and the transaction stays usable. Test: `TestAC45AListingIDThatIsNoUUIDIsNotFound` covers `Trades`, `PendingTakes` and an action's check, and confirms the transaction still works after each.
2. **Stale caches** → I added `func (c *Checker) Reset()` in `rules`. It clears persons, track rules, shifts and schedules, and keeps the tree, zone and cutoff. I added `func (c *checker) reset()` in `trade`, which clears counts and pending takes and then calls `rules.Checker.Reset`. Both type docs now say the cached reads hold only until the transaction's first write, and to call reset after each write. Tests:
   - `TestAC42AResetCheckerReadsTheShiftsAndSchedulesAgain` (rules): after a reset, a newly held shift shows up in the schedule and a change of holder gives `ErrOwnShift`.
   - `TestAC42AResetCheckerSeesTheTransactionsWrites` (trade): after a pending trade is written in the same transaction and the checker is reset, trades read 2, rest fails at 480, and a change of holder gives `ErrOwnShift`.
3. **One unreadable pending take aborts every check** → `PendingTakes` now joins `shifts` and the published `rosters`, so a shift whose roster is not published is never an Add. I left the `rules.Checker.Check` behaviour as it was: an Add that is not found still returns `ErrNotFound`, because the existing test "AC-42/a pending trade of a Draft's shift is not found" asserts that. Test: `TestAC42APendingTakeOfAnUnpublishedShiftIsNotAnAdd`. The pending night is on 30 Nov and its roster is put back to draft. `PendingTakes` then returns none, and Cat's check of a 1 Dec afternoon shift returns a report with rest passing.
4. **Cache keys** → the count key and the pending-takes key both lowercase the listing ID. Test: `TestAC59AListingIDInAnyCaseIsReadOnce` repeats a check with the IDs in upper case and asserts it takes 0 more reads.

**Plan deviations:**
- The exported and unexported signatures are unchanged; the only additions are `Reset` and `reset`.
- I split the body of the `tradeRaw` test helper into `tradeIn(ctx, tx, …)`, so the reset test can write a trade inside its own transaction.
- I added test-only exports in `export_test.go`: `Checker`, `NewCheckerFor`, `Check` and `Reset`.
- `rules.Checker.Reset` also clears persons and track rules, which the review did not ask for, to be safe. On a checker that has not been reset, the AC-59 read count does not change.

**Not done:** Calling `reset` after each decision write belongs to VEIN-087, as the ticket says. Nothing calls `reset` outside tests yet. I did not push.

## QA

### Round 1

**Verdict:** PASS

The ticket meets AC-42, AC-45 and AC-59 for Task 3 of plan 8. I found no blocking defects. I added 6 acceptance tests and they pass. The full Go suite passes with no skipped tests, and the coverage check passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-084 --check --list-tests` → exit 0
- Count of leftover `vein_scratch_%` roles and databases in `pg_roles` / `pg_database` → 0 roles, 0 databases

**Tests added:** 6 tests in `/home/user/Vein/src/server/internal/trade/check_qa_acceptance_test.go` (package `trade_test`, black-box), commit `84261d9`:
- `TestAC45QAOnlyApprovedAndPendingReleasesAreTrades`
- `TestAC45QATradeQuotaMonthIsTheOrganisationsZone`
- `TestAC45QATradeQuotaExactLimit`
- `TestAC42QAThePendingTradeBeingDecidedCountsOnce`
- `TestAC45QATypeQuotaCountsPendingTakesOfTheMonth`
- `TestAC42QAAnotherOrganisationSeesNoTrades`

| AC | Tests | Result |
|---|---|---|
| AC-42 | `TestAC42PendingTradesCountInTheTakersSchedule` (3 subtests, developer's) | pass |
| AC-42 | `TestAC42AnActionsCheckCountsTradesAndPendingTakes` (developer's) | pass |
| AC-42 | `TestAC42QAThePendingTradeBeingDecidedCountsOnce`: checking the pending listing itself gives taker 1, holder 1, no overlap | pass |
| AC-42 | `TestAC42QAAnotherOrganisationSeesNoTrades`: another org's transaction sees 0 trades and no pending takes | pass |
| AC-42 | `TestAC45QAOnlyApprovedAndPendingReleasesAreTrades/AC-42/none of them is a pending take` | pass |
| AC-45 | `TestAC45TradesAreCountedGivenAndTaken` (7 subtests, developer's) | pass |
| AC-45 | `TestAC45QAOnlyApprovedAndPendingReleasesAreTrades`: a reassignment, a rejected, a cancelled, an expired and an open-with-request listing count for neither the taker nor the holder (D7) | pass |
| AC-45 | `TestAC45QATradeQuotaMonthIsTheOrganisationsZone`: a trade at 00:30 Bangkok on 1 Dec (30 Nov in UTC) counts in December, not November | pass |
| AC-45 | `TestAC45QATradeQuotaExactLimit`: limit 2 with 2 trades passes; 3 trades (given, pending taken, this one) fails | pass |
| AC-45 | `TestAC45QATypeQuotaCountsPendingTakesOfTheMonth`: a pending ช take on 5 Nov counts; a pending take on 1 Dec does not (actual 2) | pass |
| AC-59 | `TestAC59ACheckerReadsWhatChecksShareOnce` (developer's): 30 checks give the same reports as `Check`, within len+12 reads | pass |

**Regressions:** None

**Coverage check:** `Check: PASS` (pass 3 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage:** `trade` 88.6%, `rules` 92.6%. The other packages: vein-api 98.1, audit 83.3, auth 84.3, db 90.5, eligibility 96.1, httpapi 87.9, line 81.8, names 100, notice 74.3, org 94.0, people 91.3, rbac 74.8, roster 84.5, rosterimport 90.1, sheet 80.6, shifttype 86.4, staffimport 100, testdb 74.2, track 95.2.

**Not blocking:**
- Shifts the taker is giving away in a pending release still count in their own schedule. Only pending takes are added. This is what plan D5 says, so I did not treat it as a defect. It is stricter than a literal reading of "the taker's whole schedule after the trade", and the product owner may want to confirm it.
- The trades and pending-take counts are only reachable through the test helper `CheckFor` for now; the actions start using them from Task 4.
- AC-59's under-1-second load target for Open for me is not tested here. The ticket hands it to Task 12, and the 5,000-staff scale is open question 10.

I committed only the test file; nothing was pushed and no packages were added.


## Feedback

### Round 1

QA verdict: PASS (84261d9). QA's 6 tests include the org-zone month boundary, which covers review finding 5. The code review raised 5 findings, and 3 of them are blocking.

**Blocking**
1. Review 1: `exceptID` is never validated. A non-UUID listing ID raises 22P02 and aborts the transaction. Check it with `db.CheckID` in both `Trades` and `PendingTakes`.
2. Review 2: the checker caches are never reset, so a check that runs after a write in the same transaction reads stale holders, schedules and counts. Do two things:
   - Document that the caches are valid only until the first write.
   - Add `reset()` on `trade.checker` and `Reset()` on `rules.Checker`.

   Test both.
3. Review 3: one unreadable pending-take shift aborts every check for that taker with `ErrNotFound`. Two examples are a Draft shift and one from another organisation. Join published rosters in `PendingTakes` so that such a shift never becomes an Add, and test it.

**Ride-along**
4. Review 4: lowercase `exceptID` and `listingID` in the cache keys.

**Carried**
- To VEIN-087: call the checker's reset after each decision write, if a later check in the same transaction reuses the checker.

**Non-blocking, recorded for the story review**
- A shift the taker is giving away in a pending release still counts in their own schedule. This follows D5, but the product owner may want to confirm it.

### Round 2 verification

- Commit 73844b4 fixes the three blocking items and the ride-along. QA's file is unchanged since 84261d9.
- `gofmt -l .` printed nothing, `go vet ./...` was clean, and `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 21 packages. No scratch roles or databases were left.
- Coverage `--ticket VEIN-084 --check`: Check: PASS.
- Done in round 2. Calling reset after decision writes is carried to VEIN-087.

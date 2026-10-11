---
id: VEIN-092
title: Decide trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 11)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55, AC-58]
deferred: []
depends_on: [VEIN-091]
status: done
---

# VEIN-092 — Decide trades over the API

## Goal

Seven `permitted` routes for approvers (D3, D16, D17).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-32 | Task 11 of plan 8 | Screens → Task 14 |
| AC-33 | Task 11 of plan 8 | Screens → Task 14 |
| AC-36 | Task 11 of plan 8 | Screens → Task 14 |
| AC-37 | Task 11 of plan 8 | Screens → Task 14 |
| AC-38 | Task 11 of plan 8 | Screens → Task 14 |
| AC-39 | Task 11 of plan 8 | Screens → Task 14 |
| AC-40 | Task 11 of plan 8 | Screens → Task 14 |
| AC-55 | Task 11 of plan 8 | Screens → Task 14 |
| AC-58 | Task 11 of plan 8 | Screens → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 11.

- `GET /approvals` (`trade.Queue`): the queue, soonest first, under
  `trade.approve` anywhere.
- `GET /listings/{id}/decision`, `POST /listings/{id}/approve` and
  `POST /listings/{id}/reject`, under `trade.approve` at the shift's
  unit. The decision rechecks every live request and says whether the
  caller may override; a party gets `approver_conflict`.
- `POST /units/{id}/vacancies` under `vacancy.post` at the unit.
- `GET /shifts/{id}/candidates` and `POST /shifts/{id}/reassign` under
  `shift.reassign` at the shift's unit; the access check runs before the
  body is validated.
- New error codes: `approver_conflict`, `expired` (committed, D8),
  `override_required`, `override_not_allowed`, `roster_not_published`,
  `shift_type_not_here`, `not_urgent`, `shift_started`.
- The 403 sweep gains a case for each route, with a listing to aim at
  (`rbacOrg.listing`).

- Carried from VEIN-087 review 7 and QA: Approve and Reject do not check authority. The handler checks the approver holds Approve Trade at the shift's unit (is among the routed approvers) and is active, and sets `MayOverride` only for a holder of Rule Override (AC-33, AC-37). Test both at the handler.

- Carried from VEIN-087 review 1: use `trade.KeepsWrites(err)` to commit the transaction before reporting an error that carries writes (expiry, AC-53 declines).

- Carried from VEIN-088 review 5: read the shift (`roster.GetShift`) to authorise Approve Trade and Rule Override at its unit before calling Candidates or Reassign. On ErrNotEligible, ErrBlocked, ErrOverrideRequired and ErrOverrideNotAllowed return the report from the error path too.

## Implementation

### Round 1

All seven approver routes are in, every check below passed, and no QA test needed to change.

**Commits:** `a175bfb` VEIN-092 feat: decide trades over the API

**Files:**
- New:
  - /home/user/Vein/src/server/internal/httpapi/decisions.go
  - /home/user/Vein/src/server/internal/httpapi/decisions_test.go
  - /home/user/Vein/src/server/internal/trade/queue.go
- Modified:
  - /home/user/Vein/src/server/internal/httpapi/errors.go
  - /home/user/Vein/src/server/internal/httpapi/routes.go
  - /home/user/Vein/src/server/internal/httpapi/trades.go
  - /home/user/Vein/src/server/internal/httpapi/openapi.json
  - /home/user/Vein/src/server/internal/httpapi/admin_qa_helpers_test.go (adds the `rbacOrg.listing` helper)
  - /home/user/Vein/src/server/internal/httpapi/vein023_acceptance_test.go (the 403 sweep gains the seven routes)
  - /home/user/Vein/src/web/src/api/schema.ts (regenerated with `pnpm gen:api`)
  - /home/user/Vein/src/web/src/i18n/en.json
  - /home/user/Vein/src/web/src/i18n/th.json

**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok (run again after the last test was added)
- `vein_scratch_%` roles and databases left → 0 and 0
- `cd src/web && pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0
- `pnpm build` → exit 0
- `ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --ticket VEIN-092 --run --check` → pass 9, fail 0, Check: PASS
- Mutation check: I turned off the routed-approver check and made `mayOverride` always true. The AC-33/34, AC-37 and AC-40 handler tests then failed, so they do test both. The code was restored afterwards.

**Plan deviations:**
- **Who may decide (carried note from VEIN-087 review 7):** approve, reject and the decision view check three things in order:
  1. Trade.approve at the shift's unit, before the body is read (403 `forbidden`). A shift whose roster is not published then answers 404.
  2. Not a party to the trade (403 `approver_conflict`). The party is the holder and the taker: the picked requester for a release, the named request's requester for a vacancy.
  3. Active (409 `person_inactive`), and among the routed approvers from `trade.Approvers` (403 `forbidden` otherwise).
- **Consequence of the routed check:** an Org Admin, or an approver above the nearest level that has one, now gets 403 on these routes. Their approvals queue is empty.
- **The active check cannot be reached over HTTP**, because a deactivated person loses their session. `TestAC33AnInactiveApproverDoesNotDecide` tests it by building a `call` directly, with grants read before the deactivation.
- **MayOverride:** set only when the caller holds rule.override at the shift's unit. Approve, the decision view, candidates and reassign all use it. A Rule Override grant at another unit does not count, and a test covers that.
- **Keeping writes on a refusal** (`keepsApproval` and `keepsRejection`, unit-tested):
  - Approve commits only after ErrExpired, ErrNotEligible, ErrBlocked, ErrOverrideRequired, ErrOverrideNotAllowed or ErrReasonRequired, each also gated by `trade.KeepsWrites`.
  - Reject commits only after ErrExpired.
  - Reassign and PostVacancy never commit on a refusal; all of their refusals come before any write.
- **Report on errors:** the new `withDecisionReport` adds the report on not_eligible, trade_blocked, override_required, override_not_allowed and reason_required. VEIN-091's `withReport` still adds it only for ErrBlocked; both now share a `reportOn` helper. Approve returns no report with ErrNotEligible, so that error carries none on approve; reassign's does.
- **Candidates and reassign are authorised under shift.reassign**, the route's permission (D16), not trade.approve. The handler reads the shift with `roster.GetShift` and authorises at its unit, before the body and before Candidates or Reassign run. The carried note said "authorise Approve Trade"; I read that as the route's approver authority.
- **Current signatures:** `trade.Candidates(ctx, tx, approverID, shiftID, now)` is used.
- **Vacancy posting:** a missing `date` now answers 400 `bad_request`, as a missing `shiftTypeId` does.
- **Error codes:** the 8 new codes all map, with Thai and English texts. `shift_type_not_here` already had texts. `TestDecisionRefusalsAnswerWithTheirCodes` checks that every trade error these routes can return maps to a code, not 500.
- **Wording:** the `override_required` text is worded for both approve and reassign: "choose to override and give a reason".
- **Tests beyond the plan:** routed approver, approver conflict, inactive approver, Rule Override at the shift's unit (approve and reassign), the report on each refusal, reject after the cutoff keeping the expiry, a shift that has started, the vacancy in the queue, `roster_not_published`, and AC-38 block at approval.

**Not done:**
- Reassign maps ErrNotEligible (a person out of reach) to `not_eligible`, as the plan says. The existing text for that code reads "This request is no longer eligible and has been declined.", which is wrong for a reassignment. A separate code is a follow-up for Task 14's screens.
- `GET /approvals` reads people and requests once per listing; it is fine for now.


### Round 2

The flaky suite came from an older people test, not from this ticket's code. It is fixed, and the full suite then passed five runs in a row. All four blocking items and the five ride-along items are fixed. No QA test had to change.

**Commits:**
- `3caa364` VEIN-092 fix: run the 0011 migration tests on a scratch database
- `7ccf9cd` VEIN-092 fix: route vacancy decisions per request, 404 a foreign request, lock before authorising

**Files:**
- Changed:
  - /home/user/Vein/src/server/internal/testdb/testdb.go
  - /home/user/Vein/src/server/internal/testdb/testdb_test.go
  - /home/user/Vein/src/server/internal/people/staffid_test.go
  - /home/user/Vein/src/server/internal/httpapi/decisions.go
  - /home/user/Vein/src/server/internal/httpapi/decisions_test.go
  - /home/user/Vein/src/server/internal/httpapi/openapi.json
  - /home/user/Vein/src/server/internal/trade/queue.go
  - /home/user/Vein/src/server/internal/trade/decide.go
  - /home/user/Vein/src/server/internal/trade/reassign.go
  - /home/user/Vein/src/web/src/api/schema.ts (regenerated)
  - /home/user/Vein/src/web/src/i18n/en.json
  - /home/user/Vein/src/web/src/i18n/th.json
- New: /home/user/Vein/src/server/internal/httpapi/decisions_round2_test.go

**Checks** (all run this round, on the committed tree):
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` five runs in a row (fix1 to fix5) → exit 0 each, 21 of 21 packages ok. httpapi took 137–144s; before the fix it took 155–157s.
- During those five runs, the lock monitor recorded no wait on `persons` and no 0011 statement. The only waits over 2s were inside a `vein_scratch_` database's own pg_class lock test.
- `ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-092 --check` → exit 0, pass 9, fail 0, Check: PASS. Its own full `go test` run passed too.
- `vein_scratch_%` roles and databases left → 0 and 0
- `cd src/web && pnpm gen:api` → exit 0
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (653 of 653 passed)
- `pnpm build` → exit 0

**Feedback addressed:**
- **Blocking 1, flaky suite:**
  - Root cause: I sampled `pg_stat_activity` and `pg_blocking_pids` every 0.5s during a full run at head and at base ffad6c7. The longest lock waits, up to 13.8s, were all behind one statement: the text of migration 0011.
  - That statement comes from `TestAC05TheCaseMigrationRefusesCaseDuplicates` and `TestAC05TheCaseMigrationLocksPersonsBeforeItsCheck` (VEIN-028, internal/people). They drop `persons.staff_id_key` on the shared `vein_test` database and re-run 0011 in a transaction they roll back.
  - The shared `persons` table now has 4.24M rows and grows by about 13k each run. So 0011's rewrite and unique-index build holds `persons` ACCESS EXCLUSIVE for about 15s, three times per run.
  - A session lookup joins `persons`. I timed a lookup-shaped query while that test held the lock: it waited 14.5s, which is right at the 15s `requestTimeout` in api.go and gives the 503s QA saw.
  - Base showed the same blockers, and httpapi took about the same time there (155.5s against 157s). So this ticket's code is not the cause, and its tests hold no long locks.
  - Fix: a new `testdb.Scratch(t)` gives a test a migrated database of its own, dropped when the test ends; `TestScratchIsAMigratedDatabaseDroppedAtTheEnd` covers it. Both people tests now run there with the same assertions. They take 0.3s instead of about 15s each.
- **Blocking 2, vacancy routing:**
  - `trade.Queue` now routes each active request of a vacancy on its own, leaving out that request's requester, as approve does.
  - The new `routedRequests` makes the decision view show only the requests routed to the caller. A caller who made every active request gets 403 `approver_conflict`; anyone else not routed gets 403 `forbidden`.
  - Test: `TestAC33AC34AVacancyIsRoutedPerRequest`.
- **Blocking 3, reassign leak:** a `not_eligible` refusal on reassign now carries only the eligibility checks the person fails (`failedEligibility`). Test: `TestAC40AReassignmentOutOfReachCarriesOnlyTheFailedEligibility`.
- **Blocking 4, request of another listing:** `takerOf` checks that the request belongs to the listing and answers 404 `not_found` before any check of who may decide. Test: `TestAC33ARequestOfAnotherListingIsNotFound` (approve and reject on a vacancy, reject on a release).
- **Review 4, lock first:** approve and reject now call `lockAndRegrant` first. It takes `org.LockOrg`, then reads the grants and the tree again. Test: `TestAC33ADecisionIsAuthorisedUnderTheOrganisationsLock`. A unit move holds the lock, the decision request waits behind it, and once the move commits the decision answers 403 and the listing stays pending. Before the fix it answered 200.
- **Review 5, unpublished rosters:** the queue joins `rosters` and keeps only published ones. Test: `TestAC33TheQueueLeavesOutAListingOfADraftRoster`.
- **Review 6, kept writes:**
  - `keepsApproval` is deleted; approve uses `trade.KeepsWrites`. Its unit test now checks `trade.KeepsWrites` against the same cases.
  - Every write in `Approve` after the hand-over now goes through `rollbackOnly`. That function's message prefix now comes from the caller, so Reassign passes `"reassign: …"`.
- **Review 9, texts:** I reworded `approver_conflict` and `not_eligible` in English and Thai so they also fit a reassignment.
- **Review 10, openapi:** the approvals, decision, approve, reject and reassign summaries now match the code:
  - the routed-approver 403
  - the 404 for a request, which comes before the party check
  - the empty queue or 403 for callers above the nearest level
  - the lock taken first
  - what `not_eligible`'s report holds

  `/approvals` cannot return 409 `person_inactive`, so I did not add it.

**Plan deviations:**
- The flakiness fix changes the test files of an earlier ticket (internal/people/staffid_test.go, VEIN-028) and adds a helper to internal/testdb. Both are dev files, not QA's.
- Role assign and unassign do not take `LockOrg`. So `lockAndRegrant` fully closes the race against unit-tree edits, but only narrows it for grant changes, through the re-read.
- For a vacancy, the decision view checks that the caller is active before the party check. For a release the party check still comes first. The openapi text records both orders.

**Not done:**
- The shared `vein_test` database is never cleaned (5.1 GB, 4.24M persons), so every test that scans a shared table gets slower each run. Resetting it, or cleaning up after tests, is a follow-up outside this ticket.
- Not-taken reviews 7 and 8 were left alone, as instructed.

## QA

### Round 2

**Verdict:** PASS

Round 2 fixes the round-1 problem: the full Go suite passed 4 of 4 runs at head, where it failed 2 of 5 in round 1. All nine ACs in scope pass, no test was skipped, and the coverage check passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...`, runs 1–3 → exit 0, exit 0, exit 0. All 21 packages ok each time, 0 `--- SKIP`; httpapi took 142.6s, 142.4s and 137.4s.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` (run 4) → exit 0
- `cd src/web && pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (653 tests, 653 passed, 0 failed, 0 skipped)
- `pnpm build` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-092 --check --list-tests` → exit 0
- `vein_scratch_%` roles and databases left → 0 and 0

**Tests added in round 2:** `TestAC58QAAnotherOrganisationsRequestIsNotFoundOnADecision` (subtests for approve and reject), in `/home/user/Vein/src/server/internal/httpapi/decisions_qa_acceptance_test.go`, commit `5b38b7c`. It names another organisation's request on this organisation's listing: both calls answer 404 `not_found`, and both organisations' listings stay pending. My round-1 tests (commit `1324537`) are unchanged and all pass.

| AC | Tests | Result |
|---|---|---|
| AC-32 | `TestAC32AC40AC55...OverTheAPI/AC-32/*`, `TestAC32QAAVacancyTakesTheMinimumRankGiven` | pass |
| AC-33 | `TestAC33AC34OnlyARoutedApproverDecides/*`, `TestAC33AC34AVacancyIsRoutedPerRequest/*`, `TestAC33ARequestOfAnotherListingIsNotFound/*`, `TestAC33ADecisionIsAuthorisedUnderTheOrganisationsLock/*`, `TestAC33TheQueueLeavesOutAListingOfADraftRoster`, `TestAC33AnInactiveApproverDoesNotDecide` | pass |
| AC-34 (not in the ticket's list; tested for the routing question) | `TestAC34QANoEligibleApproverLeftGoesToTheOrgAdmins/*`, `TestAC33AC34AVacancyIsRoutedPerRequest/AC-34/*` | pass |
| AC-36 | `TestAC33AC39DecideTradesOverTheAPI/AC-36/*`, `TestAC36QAApprovalDeclinesTheOthersAndSavesTheResults/*` | pass |
| AC-37 | `TestAC37OnlyARuleOverrideHolderOverrides/*`, `TestAC37QAAnOverrideIsRecordedInTheAuditLog/*` | pass |
| AC-38 | `TestAC38ABlockRefusesTheApprovalWithTheReport` | pass |
| AC-39 | `TestAC33AC39.../AC-39/*`, `TestAC39QARejectionKeepsTheOtherRequestsActive/*` | pass |
| AC-40 | `TestAC40ReassignmentChecksAuthorityAndOverride/*`, `TestAC40AReassignmentOutOfReachCarriesOnlyTheFailedEligibility`, `TestAC40QAABlockFailureNeedsRuleOverrideToReassign/*` | pass |
| AC-55 | `TestAC32AC40AC55.../AC-55/*`, `TestAC55ARejectionAfterTheCutoffExpiresTheListing` | pass |
| AC-58 | `TestAC58QADecisionRoutesStayInTheirOrganisation/*`, `TestAC58QAAnotherOrganisationsRequestIsNotFoundOnADecision/*`, the 403 sweep | pass |

**Round-2 changes checked against the ACs:**
- **Vacancy routing per request (queue and decision view).** Each active request is routed leaving out its own requester, so a nearest-level approver's own request goes up to the next level, as AC-33 and AC-34 say. `TestAC33AC34AVacancyIsRoutedPerRequest` proves this for the queue, the decision view and approve.
- **Queue leaves out unpublished rosters.** This matches the decision view, which answers 404 for those listings; `TestAC33TheQueueLeavesOutAListingOfADraftRoster` proves it.
- **Request of another listing answers 404, before any access check.** The developer's test covers another listing in the same organisation; my new test covers another organisation's request (AC-58).
- **Reassign's `not_eligible` report.** It now carries only the failed eligibility checks, so no schedule results leak about a person out of reach. AC-40 still holds: the candidates list shows rule results, and Block needs Rule Override (my round-1 test still passes). `TestAC40AReassignmentOutOfReachCarriesOnlyTheFailedEligibility` proves it.
- **Organisation lock and fresh grants before authorising approve and reject.** `TestAC33ADecisionIsAuthorisedUnderTheOrganisationsLock` proves it.
- **Approve now keeps writes only through `trade.KeepsWrites`, with its writes after the hand-over going through `rollbackOnly`.** The developer's unit table is unchanged except for the function it calls; no case was removed or loosened.
- **The flaky 503s.** The developer's cause holds up: the 0011 migration tests now run on a database of their own (`testdb.Scratch`). That commit, 3caa364, also changes `internal/testdb/testdb.go`, a test helper that is not a `_test.go` file. I reviewed it but did not change it.
- **The routed-approver restriction** still matches AC-33 and AC-34: the nearest level that has an eligible approver decides, and the Org Admins decide only when no eligible approver is left at any level.

**Blocking findings:** None.

**Regressions:** None.

**Coverage check:** `Check: PASS` (Summary: pass 9 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage** (from run 4): httpapi 86.8%, trade 80.2%.

I changed no production code and pushed nothing. My only round-2 commit is `5b38b7c`, which holds just my test file.

## Feedback

### Round 1

QA verdict: FAIL (1324537, 7 tests, 25 subtests). All nine ACs pass, but the full Go suite failed 2 of 5 runs at a175bfb with 503 timeouts in roster-import tests, while 3 runs at the base passed. The code review found 10 items: 3 block this ticket, 5 ride along, and 2 are not taken.

**Blocking**
1. QA: the full suite is flaky. `TestAC13AnImportSavesTheValidContentAsADraft` and `TestAC16AReImportNeverOverwritesATradedShift` answered 503 (`look up session: timeout: context deadline exceeded`), apparently the 2-second request timeout in `internal/httpapi/server.go` under parallel load. Find the root cause: check whether anything in this ticket (new queries, locks, the 403 sweep's added routes, heavier fixtures) adds load or holds a lock a session lookup waits on, and fix that. If the cause is only test load, make the tests robust within this ticket's scope without skipping or disabling any test, and show five clean full runs.
2. Review 1: the approvals queue routes a vacancy without excluding any requester, but approve routes per request, so the queue and the decision view disagree with approve. An approver who requested a vacancy sees it, and the Org Admin it falls through to (AC-34) never does. Route a vacancy once per active request, excluding that requester; show the listing if any route reaches the caller; and have the decision view return only the requests the caller is routed for. Test it.
3. Review 2: reassign's `not_eligible` refusal copies the whole rule report for any person in the organisation, including people outside the caller's reach, into the error params. On that refusal attach only the eligibility results. Test it.
4. Review 3: `takerOf` does not check that the named request belongs to the listing, so a request of another listing answers 403 instead of the documented 404. Check it and answer 404 `not_found`. Test it.

**Ride along**
- Review 4: take `org.LockOrg` before reading the caller's grants and routing in approve and reject, so a revoked grant committed in between cannot let a decision through.
- Review 5: the approvals queue leaves out listings on an unpublished roster, which the decision view answers 404 for.
- Review 6: approve keeps writes through `trade.KeepsWrites` directly (delete `keepsApproval`), and Approve's writes after the hand-over go through `rollbackOnly`, as Reassign's do.
- Review 9: reword `approver_conflict` and `not_eligible` so they read correctly for a reassignment too, or give reassign its own codes, with Thai and English texts.
- Review 10: bring the openapi.json summaries for reject, approve, `/approvals` and `/decision` in line with the code (the routed-approver 403, the order of the 404, the empty queue above the nearest level).

**Not taken**
- Review 7 (several queries per listing in the approvals queue, no paging): recorded for later.
- Review 8 (404 versus 403 tells a caller with no grant whether an ID exists): IDs are UUIDs and the order is documented; recorded.

### Round 2

Verified by the orchestrator at `7ccf9cd`, with QA's round-2 report above (PASS, `5b38b7c`). All four blocking items and the five ride-along items are fixed, with tests.

- The flaky 503s came from the VEIN-028 people tests rerunning migration 0011 on the shared test database, which held `persons` exclusively for about 15 seconds. They now run on a database of their own (`testdb.Scratch`).
- `gofmt -l .` printed nothing, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed twice here (and five times for the developer, four for QA), all 21 packages ok
- In src/web, `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` and `build` all exit 0
- `ac_coverage.py --ticket VEIN-092 --check`: Check: PASS
- No `vein_scratch_%` roles or databases left

No blocking items remain. Recorded for the story review: role assign and unassign do not take the organisation lock, so re-reading grants under it only narrows that race; the shared `vein_test` database is never cleaned (about 4.2M persons rows) and slows every run a little more; reassign's refusals share `not_eligible` and `approver_conflict` with approval, with texts reworded for both.

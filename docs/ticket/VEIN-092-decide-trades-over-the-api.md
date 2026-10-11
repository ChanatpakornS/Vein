---
id: VEIN-092
title: Decide trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 11)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55, AC-58]
deferred: []
depends_on: [VEIN-091]
status: dev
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


## QA

### Round 1

**Verdict:** FAIL

All nine ACs in scope pass, and so do my 25 new acceptance tests. The verdict is FAIL because the full Go suite is flaky at head: it failed 2 of 5 full runs at a175bfb. Both failures were 503 timeouts in roster-import tests that this ticket does not touch.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` (run 1) → exit 1, `TestAC13AnImportSavesTheValidContentAsADraft` failed
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` (run 2) → exit 1, `TestAC16AReImportNeverOverwritesATradedShift` failed
- Same command, runs 3, 4 and 5 → exit 0 each
- `go test -race -count=1 ./internal/httpapi` (package alone) → exit 0
- `go test -race -count=3 -run TestAC13AnImportSavesTheValidContentAsADraft ./internal/httpapi` → exit 0
- Base ffad6c7 (temporary worktree), full `go test -race -count=1 ./...`, 3 runs → exit 0 each
- `cd src/web && pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (653 tests, 653 passed, 0 skipped)
- `pnpm build` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-092 --check --list-tests` → exit 0, Check: PASS. Its own `go test -json ./...` run passed.
- `vein_scratch_%` roles and databases left → 0 and 0

**Tests added:** 7 test functions with 25 subtests, in `/home/user/Vein/src/server/internal/httpapi/decisions_qa_acceptance_test.go`, commit `1324537`:
- `TestAC34QANoEligibleApproverLeftGoesToTheOrgAdmins`
- `TestAC36QAApprovalDeclinesTheOthersAndSavesTheResults`
- `TestAC39QARejectionKeepsTheOtherRequestsActive`
- `TestAC37QAAnOverrideIsRecordedInTheAuditLog`
- `TestAC40QAABlockFailureNeedsRuleOverrideToReassign`
- `TestAC32QAAVacancyTakesTheMinimumRankGiven`
- `TestAC58QADecisionRoutesStayInTheirOrganisation`

| AC | Tests | Result |
|---|---|---|
| AC-32 | `TestAC32AC40AC55...OverTheAPI/AC-32/*` (dev), `TestAC32QAAVacancyTakesTheMinimumRankGiven` (explicit minimum rank, missing type answers 400) | pass |
| AC-33 | `TestAC33AC34OnlyARoutedApproverDecides/AC-33/*`, `TestAC33AC39DecideTradesOverTheAPI/AC-33/*`, `TestAC33AnInactiveApproverDoesNotDecide` (dev) | pass |
| AC-34 (not in the ticket's list; tested because of the routing question) | `TestAC33AC34OnlyARoutedApproverDecides/AC-34/*` (dev), `TestAC34QANoEligibleApproverLeftGoesToTheOrgAdmins/AC-34/*` (the party gets approver_conflict; the Org Admin has it queued and approves it) | pass |
| AC-36 | `TestAC33AC39.../AC-36/*` (dev), `TestAC36QAApprovalDeclinesTheOthersAndSavesTheResults/AC-36/*` (the other request is declined; the decision row is saved with results) | pass |
| AC-37 | `TestAC37OnlyARuleOverrideHolderOverrides/AC-37/*` (dev), `TestAC37QAAnOverrideIsRecordedInTheAuditLog/AC-37/*` (a blank reason is refused; `listing.approved` audit has override=true and the reason; the decision row has override=true) | pass |
| AC-38 | `TestAC38ABlockRefusesTheApprovalWithTheReport` (dev) | pass |
| AC-39 | `TestAC33AC39.../AC-39/*` (dev), `TestAC39QARejectionKeepsTheOtherRequestsActive/AC-39/*` (no reason needed; the listing goes back to OPEN; the other request stays active and can be picked) | pass |
| AC-40 | `TestAC40ReassignmentChecksAuthorityAndOverride/AC-40/*`, `TestAC32AC40AC55.../AC-40/*` (dev), `TestAC40QAABlockFailureNeedsRuleOverrideToReassign/AC-40/*` (a Block failure needs override and Rule Override; Olive overrides it; `shift.reassigned` is audited) | pass |
| AC-55 | `TestAC32AC40AC55.../AC-55/*`, `TestAC55ARejectionAfterTheCutoffExpiresTheListing` (dev) | pass |
| AC-58 | `TestAC58QADecisionRoutesStayInTheirOrganisation/AC-58/*`: decision, approve, reject, vacancy, candidates and reassign of another organisation all answer 404 not_found for that organisation's admin and approver; its queue is empty; the listing stays pending. Also the dev's 403 sweep. | pass |

**Routed-approver restriction checked against the story (no conflict):** The story says the same thing as the code. AC-33 sends a trade to Approver holders "at the shift's unit or an ancestor, starting at the nearest level that has an eligible approver". AC-34 says a party cannot decide, and "if no eligible approver remains at any level, it goes to the Org Admins". So an Org Admin, or an approver above the nearest level, getting 403 while a nearer eligible approver exists is what the story asks for. The fallback works over HTTP: `TestAC34QANoEligibleApproverLeftGoesToTheOrgAdmins` makes the only approver the taker, and the Org Admin then has the trade in the queue and approves it.

**Blocking findings:**
1. Full suite is flaky (not this ticket's code). Expected: every full run of `go test -race -count=1 ./...` passes. Actual: 2 of 5 full runs at head failed; the package alone and the 3 base runs passed.
   - Run 1: `TestAC13AnImportSavesTheValidContentAsADraft` (roster_import_test.go:116), `POST .../rosters/2026-11/import = 503 unavailable`. The log shows `look up session: timeout: context deadline exceeded`, and the test took 16.2s.
   - Run 2: `TestAC16AReImportNeverOverwritesATradedShift` (roster_import_test.go:324), `POST /api/v1/session/code = 503 unavailable`.
   - Both look like the 2-second request timeout in `internal/httpapi/server.go:31` hitting under load when packages run in parallel. The httpapi package took about the same time at head and base (148–161s).
   - With 3 clean base runs I cannot rule out that head made it more likely, but nothing in the diff touches roster import or sessions.

**Regressions:** None tied to this ticket. The flaky roster-import tests are in finding 1.

**Coverage check:** `Check: PASS` (Summary: pass 9 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage** (from the `-cover` run): httpapi 87.0%, trade 80.4%, rbac 74.8%, roster 85.4%, rules 92.6%, org 94.0%, people 91.3%, auth 84.3%, db 90.5%, cmd/vein-api 98.2%.

Notes: I changed no production code and pushed nothing. The only commit is `1324537`, holding just the new test file; the temporary base worktree is removed.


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


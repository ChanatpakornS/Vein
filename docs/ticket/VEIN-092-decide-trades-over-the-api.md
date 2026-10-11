---
id: VEIN-092
title: Decide trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 11)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55, AC-58]
deferred: []
depends_on: [VEIN-091]
status: qa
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

Pending.

## Feedback

None yet.

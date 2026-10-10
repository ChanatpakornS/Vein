---
id: VEIN-092
title: Decide trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 11)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55, AC-58]
deferred: []
depends_on: [VEIN-091]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

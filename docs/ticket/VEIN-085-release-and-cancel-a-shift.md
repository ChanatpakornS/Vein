---
id: VEIN-085
title: Release and cancel a shift
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 4)
acs: [AC-26, AC-27, AC-30, AC-14]
deferred: []
depends_on: [VEIN-084]
status: todo
---

# VEIN-085 — Release and cancel a shift

## Goal

The first two actions, and the pattern every later one follows: lock the row, move the state through `trade.Next`, write the audit event and the notices, all in the caller's transaction.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-26 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-27 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-30 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-14 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 4.

- **`trade.Release`** lists a published shift for its holder before the
  cutoff (AC-26), once (AC-27), with an on-top amount and a reason as the
  shift's unit's toggles allow (D19). It refuses with `ErrNotHolder`,
  `ErrInactive`, `ErrCutoffPassed`, `ErrAlreadyListed`, `ErrOnTopOff`,
  `ErrInvalidOnTop`, `ErrReasonRequired` and `ErrInvalidReason`, in a
  savepoint so the transaction stays usable. A Draft's shift reads as
  missing (AC-14).
- **`trade.Cancel`** cancels an open or pending listing, declines its live
  requests and tells everyone involved (AC-30).
- **`notice.About`** tells people about a shift, once each, active ones
  only; the new kinds are `trade.*`, `shift.reassigned` and
  `shift.flagged`.
- **`trade.TogglesFor`** resolves a shift's toggles at its unit.

- Carried from VEIN-082 review 7: replace getListing's free-form SQL suffix with a typed flag for GetForUpdate.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

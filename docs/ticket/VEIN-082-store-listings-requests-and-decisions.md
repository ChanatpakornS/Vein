---
id: VEIN-082
title: Store listings, requests and decisions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 1)
acs: [AC-27, AC-52, AC-58]
deferred: []
depends_on: [VEIN-081]
status: todo
---

# VEIN-082 — Store listings, requests and decisions

## Goal

The tables and the one state machine every later task moves listings through (D1). No action exists yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-27 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |
| AC-52 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |
| AC-58 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 1.

- **Migration 0019** adds `listings`, `trade_requests` and
  `trade_decisions`, each by the tenancy rules, and lets a notice name a
  shift (`notifications.shift_id`, with the new kinds; D10). Its checks
  hold the invariants: `listings_one_active` (AC-27),
  `trade_requests_one_live` (AC-28), a picked request exactly while
  pending or approved, `closed_at` exactly when closed, a vacancy with no
  on-top amount, no reason and no pending state, and a reason on every
  override and reassignment.
- **Migration 0016's case 23** counted the notices' foreign keys; it now
  counts four.
- **`trade.Next(kind, state, event)`** is the state machine: an event the
  kind never allows is `ErrWrongKind`; any other move the state does not
  allow is `ErrAlreadyDecided`, since only another action can have moved
  the listing (AC-52).
- **`store.go`** reads a listing, a shift's active listing, a listing's
  requests and one request; another organisation's read as missing.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

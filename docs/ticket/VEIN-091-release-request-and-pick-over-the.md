---
id: VEIN-091
title: Release, request and pick over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 10)
acs: [AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52, AC-58]
deferred: []
depends_on: [VEIN-090]
status: todo
---

# VEIN-091 — Release, request and pick over the API

## Goal

Six `member` routes that check `trade.participate` themselves (D16).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-25 | Task 10 of plan 8 | Screen → Task 13 |
| AC-26 | Task 10 of plan 8 | Screen → Task 13 |
| AC-27 | Task 10 of plan 8 | Screen → Task 13 |
| AC-28 | Task 10 of plan 8 | Screen → Task 13 |
| AC-29 | Task 10 of plan 8 | Screen → Task 13 |
| AC-30 | Task 10 of plan 8 | Screen → Task 13 |
| AC-41 | Task 10 of plan 8 | Screen → Task 13 |
| AC-52 | Task 10 of plan 8 | Screen → Task 13 |
| AC-58 | Task 10 of plan 8 | Screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 10.

- `GET /shifts/{id}/trade`: a shift's trade panel for the caller: the
  cutoff, the toggles, the active listing, whether they may release or
  request, their own results (`trade.Preview`, AC-28) and request, and,
  for the holder, each request with its results (AC-29).
- `POST /shifts/{id}/release`, `POST /listings/{id}/cancel`,
  `POST /listings/{id}/requests`, `POST /listings/{id}/pick` and
  `POST /requests/{id}/withdraw`.
- A refusal that carries a report (`trade_blocked`) returns it in
  `params.report` (AC-41). A decline written by a recheck is kept although
  the call fails (`keepOnError`), as an expiry is.
- New error codes: `not_holder`, `not_requester`, `person_inactive`,
  `cutoff_passed`, `already_listed`, `on_top_off`, `on_top_invalid`,
  `reason_required`, `reason_invalid`, `own_shift`, `already_requested`,
  `rejected_before`, `trade_blocked`, `not_eligible`, `already_decided`,
  `wrong_kind`, each with Thai and English texts.

- Carried from VEIN-086 review 4: Pick and Review write AC-53 declines then return ErrNotEligible; confirm keepDeclines commits them for every such route and test it at the handler.

- Carried from VEIN-088 review 5: read the shift (`roster.GetShift`) to authorise at its unit before calling Candidates or Reassign. On ErrNotEligible, ErrBlocked, ErrOverrideRequired and ErrOverrideNotAllowed return the report from the error path too.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

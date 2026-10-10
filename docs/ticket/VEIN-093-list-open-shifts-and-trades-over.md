---
id: VEIN-093
title: List open shifts and trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 12)
acs: [AC-18, AC-19, AC-20, AC-21, AC-25, AC-59]
deferred: []
depends_on: [VEIN-092]
status: todo
---

# VEIN-093 — List open shifts and trades over the API

## Goal

The listing views learn about trades (D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-19 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-20 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-21 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-25 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-59 | Task 12 of plan 8 | Screens → Tasks 13, 15 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 12.

- **`trade.OpenFor`** is Open for me: the open listings of the person's
  track, not their own, whose unit is within reach of one of their units,
  eligible or not, each with their results and whether they may request
  it, for at most 42 days. One `rules.Checker` serves the whole range
  (AC-59: 98 listings of a 50-person ward's month in about 110 ms).
- **`trade.MineOf`** is a person's active listings, each with its live
  requests counted, and their live requests.
- `GET /open-shifts?from=&to=` and `GET /my-trades`, `member` routes.
- Every vein in the listing views carries its active listing
  (`listing`: kind, state, on-top), and its status reads `open` or
  `pending` while it has one (AC-20). A vein's history shows the trade
  actions with their state, on-top amount and reason (AC-21); the detail
  screen learns the three new fields' names. A notice names its shift
  (`shiftId`).

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

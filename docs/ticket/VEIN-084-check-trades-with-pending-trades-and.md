---
id: VEIN-084
title: Check trades with pending trades and counts
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 3)
acs: [AC-42, AC-45, AC-59]
deferred: []
depends_on: [VEIN-083]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

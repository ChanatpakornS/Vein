---
id: VEIN-077
title: Check a trade on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 5)
acs: [AC-42, AC-43]
deferred: []
depends_on: [VEIN-076]
status: todo
---

# VEIN-077 — Check a trade on PostgreSQL

## Goal

`rules.Check(ctx, tx, Request)` checks one trade from the database: the taker's published schedule in every unit and both parties' resolved settings. This is the seam Plan 8 calls.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-42 | Runs on the published schedule across units | Browse, request, pick and approve calls; pending trades → Plan 8 |
| AC-43 | Lock and stricter value applied to a trade | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `roster/schedule.go` adds `GetScheduled` and `ScheduleOf` (published shifts only); `Lookaround` 64 days; trade counts come from the caller; a taker who holds the shift gets ErrOwnShift; draft shifts do not count.
- Size M. The full steps and verified code are in the plan, Task 5.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

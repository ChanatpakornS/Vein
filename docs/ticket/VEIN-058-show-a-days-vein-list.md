---
id: VEIN-058
title: Show a day's vein list
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 6)
acs: [AC-20, AC-11, AC-57]
deferred: []
depends_on: [VEIN-057]
status: todo
---

# VEIN-058 — Show a day's vein list

## Goal

`/shifts?date=&tab=` has the tabs Mine and My unit's roster. Each row shows the badge, times, status, unit, and the holder or Vacancy.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-20 | See the plan, Task 6 | Open for me and on-top → Plan 8 |
| AC-11 | See the plan, Task 6 | — |
| AC-57 | See the plan, Task 6 | — |

## Design notes

- `useQueryParams` (`useSearchParams` with `router.replace`) is the one URL-state helper, and `useRosterParams` wraps it. `format.ts` gains `todayAt`, `addDays` and `formatLongDate`. `.claude/skills/typescript-standards/SKILL.md` drops nuqs (D10).
- Size M. The full steps and verified code are in the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

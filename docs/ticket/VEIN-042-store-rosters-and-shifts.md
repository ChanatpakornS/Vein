---
id: VEIN-042
title: Store rosters and shifts
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 1)
acs: [AC-13, AC-15, AC-57]
deferred: [AC-13, AC-15, AC-57]
depends_on: [VEIN-041]
status: dev
---

# VEIN-042 — Store rosters and shifts

## Goal

The database stores monthly rosters and their shifts per unit, with times worked out in the organisation's time zone (including shifts across midnight); overlapping shifts and shifts given to non-members are refused, and the minimum rank defaults to the holder's.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Shifts stored per roster with the checks the import uses (in part) | VEIN-044, VEIN-046 |
| AC-15 | The minimum rank defaults to the holder's (in part) | VEIN-049 |
| AC-57 | Shift times in the organisation's zone, across midnight (in part) | VEIN-048 |

## Design notes

- Migration 0015 adds `rosters` and `shifts` with RLS tenant policies and a SHA-256 pin.
- New `internal/roster` (roster.go, check.go, store.go); a shift type in use keeps its track (409 `shift_type_in_use`).
- `FirstOverlap` skips an entry only when `skipID` is set (bug fixed before it ships).
- `texts_test` checks every error code has English and Thai text.
- Full steps and verified code: the plan, Task 1.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

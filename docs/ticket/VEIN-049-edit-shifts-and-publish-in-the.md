---
id: VEIN-049
title: Edit shifts and publish in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 8)
acs: [AC-15, AC-14]
deferred: [AC-14]
depends_on: [VEIN-048]
status: todo
---

# VEIN-049 — Edit shifts and publish in the browser

## Goal

A Roster Manager adds, changes and removes shifts in the grid and publishes the Draft, with a clear message when the roster changed underneath them.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-15 | Finished: shift rank in the browser | Keeping it through trades, vacancies → Plan 8 |
| AC-14 | Publishing from the browser (in part) | VEIN-051 |

## Design notes

- `ShiftEditor` and `PublishBar` over the exported `useChange`.
- A note instead of a form that cannot succeed (e.g. a traded holder who is not a member).
- Minimum rank in shift titles.
- Full steps and verified code: the plan, Task 8.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

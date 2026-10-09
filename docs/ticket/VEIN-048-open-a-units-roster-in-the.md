---
id: VEIN-048
title: Open a unit's roster in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 7)
acs: [AC-57, AC-14]
deferred: [AC-14]
depends_on: [VEIN-047]
status: todo
---

# VEIN-048 — Open a unit's roster in the browser

## Goal

A member opens /roster, picks a unit and a month, and sees the roster in the organisation's zone with Buddhist-era years, whatever the browser's zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-57 | Finished: times in the organisation's zone in the browser | — |
| AC-14 | Members see published rosters (in part) | VEIN-051 |

## Design notes

- The session gains `units`; unit and month in the URL (nuqs only if the product owner approves the new dependency, otherwise `useSearchParams`).
- New `format.ts`, `api/roster.ts`, `RosterScreen`; Frame wide mode; home links to the roster.
- Current month in the organisation's zone; queries `gcTime: 0` (staff names).
- The grid scrolls in its own region so the page fits 360 px.
- Full steps and verified code: the plan, Task 7.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

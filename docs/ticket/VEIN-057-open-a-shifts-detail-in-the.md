---
id: VEIN-057
title: Open a shift's detail in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 5)
acs: [AC-21, AC-11, AC-57]
deferred: []
depends_on: [VEIN-056]
status: todo
---

# VEIN-057 — Open a shift's detail in the browser

## Goal

`/shifts/detail?id=` shows everything AC-21 lists for Stage 1, in Thai with Buddhist-era dates and the hospital's time zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | See the plan, Task 5 | On-top → Plan 8 |
| AC-11 | See the plan, Task 5 | — |
| AC-57 | See the plan, Task 5 | — |

## Design notes

- Adds `api/veins.ts`, `ShiftBadge` (an SVG fill, because the CSP forbids inline styles) and `ShiftTimes`. `NextDay` moves out of `RosterScreen`. The detail query keeps nothing after the screen closes (`gcTime: 0`).
- Size M. The full steps and verified code are in the plan, Task 5.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

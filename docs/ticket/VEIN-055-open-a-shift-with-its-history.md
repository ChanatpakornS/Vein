---
id: VEIN-055
title: Open a shift with its history over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 3)
acs: [AC-21]
deferred: []
depends_on: [VEIN-054]
status: todo
---

# VEIN-055 — Open a shift with its history over the API

## Goal

`GET /api/v1/shifts/{id}` returns the shift, its roster's status and its history, with names.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | See the plan, Task 3 | Screen → VEIN-057; on-top → Plan 8 |

## Design notes

- Migration 0017 indexes the audit log by target, and `audit.About` reads it back. Who sees a shift (`shiftAccess`): its holder sees a published shift; otherwise the roster's access rules apply; a Draft's shift is seen only by its Roster Managers; anyone else gets 404.
- Size M. The full steps and verified code are in the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-062
title: Prove the listing journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 10)
acs: [AC-10, AC-18, AC-19, AC-20, AC-21]
deferred: []
depends_on: [VEIN-061]
status: todo
---

# VEIN-062 — Prove the listing journey end to end

## Goal

One Go test drives the session's LINE flag, a Draft hidden from staff, publishing, the notice, my-shifts, unit-shifts, and the detail with its history, through the real server and database.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-10 | End to end | — |
| AC-18 | End to end | — |
| AC-19 | End to end | — |
| AC-20 | End to end | — |
| AC-21 | End to end | — |

## Design notes

- `cmd/vein-api/listing_journey_test.go` reuses Plan 4's journey helpers. The server README gains the routes.
- Size S. The full steps and verified code are in the plan, Task 10.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

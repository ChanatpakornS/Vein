---
id: VEIN-156
title: Share one set-up across the journeys
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 5)
acs: [AC-77, AC-78]
deferred: [AC-77, AC-78]
depends_on: [VEIN-155]
status: todo
---

# VEIN-156 — Share one set-up across the journeys

## Goal

The six developer journeys get their organisation, server, staff and sign-ins from `newJourney`/`setUp`, and run on a clock their test sets.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-77 | The developer journeys get their set-up from one shared helper; a set-up that finds no root unit fails with a message | VEIN-157 (the QA journeys) |
| AC-78 | The developer journeys take "now" from the clock the test sets | VEIN-158 (the month's end) |

## Design notes

- New `journey_setup_test.go`; `setUp` reads every page of the paged `GET /people` (`?limit=100`, following `next`) and fails listing the pages if someone is missing.
- `journeyPeople` gains `Next` and moves to `journey_setup_test.go`; AC-70's subtest becomes a `j.step` after the code sign-in.
- Full steps: the plan, Task 5.

## Implementation

## QA

## Feedback

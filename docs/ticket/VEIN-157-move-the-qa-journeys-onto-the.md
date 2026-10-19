---
id: VEIN-157
title: Move the QA journeys onto the shared set-up
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 6)
acs: [AC-77, AC-78]
deferred: [AC-78]
depends_on: [VEIN-156]
status: todo
---

# VEIN-157 — Move the QA journeys onto the shared set-up

## Goal

The four QA journeys use the shared set-up too, and a guard test fails any journey file that sets itself up.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-77 | No journey file keeps set-up code of its own (guarded) | — |
| AC-78 | The QA journeys take "now" from the clock the test sets | VEIN-158 (the month's end) |

## Design notes

- A `go/parser` guard in `journeys_test.go`.
- QA journey diffs are prescribed by the plan; the developer may apply exactly those edits to QA files and must list them.
- Full steps: the plan, Task 6.

## Implementation

## QA

## Feedback

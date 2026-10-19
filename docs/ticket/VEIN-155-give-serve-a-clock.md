---
id: VEIN-155
title: Give serve a clock
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 4)
acs: [AC-78]
deferred: [AC-78]
depends_on: [VEIN-154]
status: todo
---

# VEIN-155 — Give serve a clock

## Goal

`serveAt` gives the API, the cutoff sweep, the notifier and the anonymiser one clock that a test can set.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-78 | `serve` takes "now" from one clock a test sets | VEIN-156, VEIN-157, VEIN-158 (the journeys on it) |

## Design notes

- `main.go` and `startServeAt`; LINE Login stays on the wall clock.
- Full steps: the plan, Task 4.

## Implementation

## QA

## Feedback

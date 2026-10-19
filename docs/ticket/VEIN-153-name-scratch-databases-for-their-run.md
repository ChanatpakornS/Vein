---
id: VEIN-153
title: Name scratch databases for their run and drop what killed runs left
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 2)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-152]
status: todo
---

# VEIN-153 — Name scratch databases for their run and drop what killed runs left

## Goal

A killed run's databases and `vein_scratch_` roles are dropped by the next test binary to start, and never those of a live run.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-76 | Databases and `vein_scratch_*` roles left by a killed run are removed at the next start; a live run's are kept | VEIN-154 (CI and the README alike) |

## Design notes

- Each run holds an advisory lock on its ID; `dropLeftovers`, `testdb.ScratchName`.
- `openapp_test`, `main_test` and `pgtools_test` use the new names.
- Full steps: the plan, Task 2.

## Implementation

## QA

## Feedback

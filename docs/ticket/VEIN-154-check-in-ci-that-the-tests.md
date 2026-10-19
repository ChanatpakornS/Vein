---
id: VEIN-154
title: Check in CI that the tests leave nothing behind
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 3)
acs: [AC-76]
deferred: []
depends_on: [VEIN-153]
status: todo
---

# VEIN-154 — Check in CI that the tests leave nothing behind

## Goal

CI fails a run that leaves a test database, a scratch role, or a table in `vein_test`, and the two READMEs and CI describe the same set-up.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-76 | `vein_test` no longer grows; CI checks nothing is left behind; CI and `src/server/README.md` describe the same set-up | — |

## Design notes

- `dev/test-leftovers.sql`, run after VEIN-151's load step (the last test binary).
- `TestAC76CIAndTheREADMEDescribeTheSameTestDatabases` checks the README and CI agree, including the order after the load step.
- Full steps: the plan, Task 3.

## Implementation

## QA

## Feedback

---
id: VEIN-010
title: Run the eligibility scenarios on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 10)
acs: [AC-23, AC-24]
deferred: []
depends_on: [VEIN-003, VEIN-009]
status: todo
---

# VEIN-010 — Run the eligibility scenarios on PostgreSQL

## Goal

Acceptance tests store the AC-24 organisation through the real stores, load it back from PostgreSQL, and prove all 8 AC-24 scenarios and the AC-23 secondary-membership case.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-23 | A stored secondary membership is evaluated on its own | — |
| AC-24 | All 8 reference scenarios against PostgreSQL | — |

## Design notes

Test code only (`acceptance_test.go`), including the step that flips expectations to see the tests fail, then reverts.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

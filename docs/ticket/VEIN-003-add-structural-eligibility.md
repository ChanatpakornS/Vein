---
id: VEIN-003
title: Add structural eligibility
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 3)
acs: [AC-03, AC-22, AC-23, AC-24]
deferred: [AC-03, AC-22]
depends_on: [VEIN-002]
status: todo
---

# VEIN-003 — Add structural eligibility

## Goal

`eligibility.Evaluate` applies AC-22 checks 1–3, evaluates each membership on its own (AC-23), reports every failure with its limit and actual value, and passes all 8 AC-24 scenarios in memory.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-03 | Ranks compare only within the same track | VEIN-008 and VEIN-009 (stored); Plan 3 (admin UI) |
| AC-22 | Checks 1–3 (boundary, level, track and rank), each failure with limit and actual value | Plan 7 (check 4, the rule checks) |
| AC-23 | Each membership is evaluated on its own; any membership that allows is enough | — |
| AC-24 | All 8 reference scenarios, in memory | — |

## Design notes

`scenarios_test.go` is shared with VEIN-010. Plan 7 adds check 4 to the same `Result`. Failures carry IDs, not names; showing them to staff is AC-25 (Plan 8).

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

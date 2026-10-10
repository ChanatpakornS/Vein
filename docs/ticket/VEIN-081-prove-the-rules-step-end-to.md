---
id: VEIN-081
title: Prove the rules step end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 9)
acs: [AC-07, AC-43, AC-44]
deferred: []
depends_on: [VEIN-080]
status: todo
---

# VEIN-081 — Prove the rules step end to end

## Goal

The setup journey sets rules through the real vein-api server and database (Medicine defaults, a lock at Medicine refusing Ward 5 with 409, a Ward 5 value) and reads them back.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Plan 7's rules step | — |
| AC-43 | Through the real server | Trade journey → Plan 8 |
| AC-44 | Through the real server | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Only `setup_journey_test.go` changes: the tree step keeps Ward 5's ID and the old "Before Plan 7" comment goes.
- Size S. The full steps and verified code are in the plan, Task 9.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

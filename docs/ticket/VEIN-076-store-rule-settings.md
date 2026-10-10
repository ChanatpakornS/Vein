---
id: VEIN-076
title: Store rule settings
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 4)
acs: [AC-43, AC-44, AC-58]
deferred: []
depends_on: [VEIN-075]
status: todo
---

# VEIN-076 — Store rule settings

## Goal

Rule settings and each track's default profile are kept in PostgreSQL per organisation, validated and lockable.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Stored, inherited, locked | API and UI → VEIN-078 to VEIN-080 |
| AC-44 | A track starts from its defaults | Shown → VEIN-079 |
| AC-58 | Another organisation's settings are not found | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Migration 0018 (`rule_settings`, `tracks.rule_defaults`) with its pin and the `tenant_isolation` policy. `validate.go` holds the bounds. `Set` refuses a unit outside the tree (ErrNotFound) and a lock above (ErrLockedAbove); writes run in savepoints. The tenant guard test must stay green.
- Size M. The full steps and verified code are in the plan, Task 4.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

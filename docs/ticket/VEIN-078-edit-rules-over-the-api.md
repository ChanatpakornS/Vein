---
id: VEIN-078
title: Edit rules over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 6)
acs: [AC-43, AC-44, AC-06, AC-50, AC-58]
deferred: []
depends_on: [VEIN-077]
status: todo
---

# VEIN-078 — Edit rules over the API

## Goal

An Org Admin reads and changes a track's rules at a unit through four routes, with audit and contract.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Over the API | Browser → VEIN-079, VEIN-080 |
| AC-44 | Over the API | Browser → VEIN-079 |
| AC-06 | Scope of the new routes | — |
| AC-50 | Audit of the new routes | — |
| AC-58 | Tenancy of the new routes | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `GET /api/v1/rules`, `PUT /rules/{trackId}/defaults` (root only), `PUT` and `DELETE /rules/{trackId}/{unitId}/{rule}`. Errors 404, 422 `rule_*_invalid`, 409 `rule_locked`, texts in th and en. Audit `rule.set`, `rule.cleared`, `rule.defaults_changed`. openapi.json, the generated schema.ts and the 403 sweep cases.
- Size M. The full steps and verified code are in the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

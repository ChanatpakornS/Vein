---
id: VEIN-023
title: Check roles on every endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 11)
acs: [AC-06, AC-50, AC-58]
deferred: [AC-06, AC-50]
depends_on: [VEIN-022]
status: todo
---

# VEIN-023 — Check roles on every endpoint

## Goal

Role, assignment and invite endpoints, each authorised at its unit, checked for escalation and audited, plus proof that every route checks access.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | Role, assignment and invite endpoints authorised at their unit and checked for escalation | Plan 3 (admin screens) |
| AC-50 | Every role, assignment and invite change writes its event; refused changes record nothing | Plan 9 |
| AC-58 | Server permissions finished: another organisation's data reads as 404, a missing permission is 403, and a generic test over every route proves each checks access | — |

## Design notes

- From VEIN-020: removing an assignment needs the same escalation check as assigning: `CheckGrantable` with the role's permissions at the assignment's unit, before `Unassign`.
- From VEIN-019: `audit.Event` values are flat `map[string]string`; `role.created` joins its permissions, and `recordAssignment` passes `id`, `personId`, `unitId` and `role` fields instead of the nested `assignmentBody` (adapt the plan's tests that decode it).
- Each handler finds its target first, so another organisation's data reads as 404.
- Tests: a role-by-action matrix, a generic test over the route table, and audit checks.
- Full steps and verified code: the plan, Task 11.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-020
title: Store roles and check permissions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 8)
acs: [AC-06, AC-58]
deferred: [AC-06, AC-58]
depends_on: [VEIN-019]
status: todo
---

# VEIN-020 — Store roles and check permissions

## Goal

Built-in and custom roles, assignments at units covering their subtrees, and grants a server can check.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | The permission catalogue and five built-in roles; custom roles; an assignment at a unit covers its subtree; `CheckGrantable` stops escalation; the last active Org Admin at the root cannot be removed | Plan 3 (admin screens) |
| AC-58 | `roles` and `role_assignments` are tenant tables; another organisation's roles and assignments read as missing | VEIN-023 |

## Design notes

- Catalogue and built-in roles are Go constants in `internal/rbac`; `0009_rbac.sql` stores custom roles and assignments.
- `Unassign` locks Org Admin rows in ID order so concurrent removals cannot deadlock or remove the last one.
- Full steps and verified code: the plan, Task 8.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

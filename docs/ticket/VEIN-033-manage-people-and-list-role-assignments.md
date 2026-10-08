---
id: VEIN-033
title: Manage people and list role assignments
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 6)
acs: [AC-05, AC-06]
deferred: [AC-05, AC-06]
depends_on: [VEIN-032]
status: todo
---

# VEIN-033 — Manage people and list role assignments

## Goal

Admins list people, add and remove secondary units, and deactivate or reactivate people (ending their sessions), and the API lists role assignments.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | People are listed, given secondary units, deactivated and reactivated | VEIN-038 |
| AC-06 | Role assignments are listed; deactivating needs the same cover check as invites | VEIN-039 |

## Design notes

- Adds `people/manage.go`, `auth.EndSessions`, `rbac.ListAssignments`; deactivation uses the invite cover check, refactored into `checkCoversPerson`.
- The last Org Admin cannot be deactivated (409); a home membership cannot be removed (409).
- Full steps and verified code: the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

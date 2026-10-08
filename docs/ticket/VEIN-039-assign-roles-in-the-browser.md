---
id: VEIN-039
title: Assign roles in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 12)
acs: [AC-06]
deferred: []
depends_on: [VEIN-038]
status: todo
---

# VEIN-039 — Assign roles in the browser

## Goal

`/admin/roles` lists, gives and removes role assignments at units, and creates custom roles from catalogue permissions.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | Finished: roles assigned and custom roles created in the browser; the API decides escalation | — |

## Design notes

- `roleKey`/`roleOf` encode a RoleRef for a `<select>`; the person picker uses `GET /people`; the screen only shows the API's refusal.
- Full steps and verified code: the plan, Task 12.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

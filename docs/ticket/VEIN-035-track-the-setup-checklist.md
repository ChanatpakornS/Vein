---
id: VEIN-035
title: Track the setup checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 8)
acs: [AC-07]
deferred: [AC-07]
depends_on: [VEIN-034]
status: todo
---

# VEIN-035 — Track the setup checklist

## Goal

`GET /setup` and `PUT /setup/steps/{step}` record the seven steps, done or reopened, with audit events.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | The seven setup steps are recorded done or reopened, and audited | VEIN-036, VEIN-040, VEIN-041 |

## Design notes

- Migration 0014 adds `setup_steps`, one row per done step; reopening deletes it; marking again keeps the first time; an unknown step answers 404; needs `org.manage` at the root.
- Full steps and verified code: the plan, Task 8.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

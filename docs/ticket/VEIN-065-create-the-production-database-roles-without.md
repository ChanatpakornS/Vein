---
id: VEIN-065
title: Create the production database roles without a superuser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 2)
acs: [AC-58]
deferred: []
depends_on: [VEIN-064]
status: todo
---

# VEIN-065 — Create the production database roles without a superuser

## Goal

Migrations and the application roles work under a non-superuser owner, as a managed database requires. The tests also prove AC-58 for these roles.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | See the plan, Task 2 | — |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 2.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

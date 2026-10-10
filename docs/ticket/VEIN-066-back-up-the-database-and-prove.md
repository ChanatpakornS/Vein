---
id: VEIN-066
title: Back up the database and prove a restore
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 3)
acs: [AC-60]
deferred: []
depends_on: [VEIN-065]
status: todo
---

# VEIN-066 — Back up the database and prove a restore

## Goal

Back up the database, and prove that a restore brings it back.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-60 | See the plan, Task 3 | Nightly runs → VEIN-068; in-region copy → VEIN-070; the rest → VEIN-071 |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

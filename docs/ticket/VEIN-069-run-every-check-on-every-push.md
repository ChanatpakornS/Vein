---
id: VEIN-069
title: Run every check on every push
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 6)
acs: []
deferred: []
depends_on: [VEIN-068]
status: dev
---

# VEIN-069 — Run every check on every push

## Goal

CI runs every check on every push and builds the release that VEIN-072 installs.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| — | Enabler; no AC of its own | — |

## Design notes

- Needs a user answer: answered. csap approved the four GitHub Actions and the PostgreSQL apt repository on 2026-10-13 (plan questions 6, 7).
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size S. The full steps and verified code are in the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

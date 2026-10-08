---
id: VEIN-027
title: Write the READMEs and verify the plan
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 15)
acs: []
deferred: []
depends_on: [VEIN-026]
status: todo
---

# VEIN-027 — Write the READMEs and verify the plan

## Goal

The server and web READMEs describe Plan 2 as built, and the plan passes a cold run and `ac_coverage.py --plan … --results … --check`.

## Acceptance criteria in scope

None — enabler for closing Plan 2.

## Design notes

- The server README gains sign-in run instructions, the new packages and API rules for later endpoints; adds `src/web/README.md`.
- Cold run: the Go suite and every web check, then the coverage check with Vitest results.
- Full steps and verified code: the plan, Task 15.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

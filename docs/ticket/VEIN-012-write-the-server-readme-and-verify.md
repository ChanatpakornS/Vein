---
id: VEIN-012
title: Write the server README and verify the plan
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 12)
acs: []
deferred: []
depends_on: [VEIN-001, VEIN-002, VEIN-003, VEIN-004, VEIN-005, VEIN-006, VEIN-007, VEIN-008, VEIN-009, VEIN-010, VEIN-011]
status: todo
---

# VEIN-012 — Write the server README and verify the plan

## Goal

`src/server/README.md` documents running with or without Docker, the layout and the tenancy rules; the suite passes with `-race` from a cold `vein_test`, and `ac_coverage.py --plan ... --check` passes.

## Acceptance criteria in scope

None — enabler for the rest of Plan 1.

## Design notes

Enabler that closes Plan 1. The coverage step reads these ticket files' `acs` and `deferred`.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

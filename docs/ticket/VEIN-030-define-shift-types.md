---
id: VEIN-030
title: Define shift types
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 3)
acs: [AC-04]
deferred: [AC-04]
depends_on: [VEIN-029]
status: todo
---

# VEIN-030 — Define shift types

## Goal

Shift types (code, label, start, length, colour, track, optional unit) are stored, listed and changed over the API, and `Match` resolves a code at a unit.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-04 | Shift types are defined over the API and a code resolves at a unit | VEIN-037 (screens); Plan 4 roster import calls `Match` |

## Design notes

- Migration 0012 adds `shift_types` with minute-based times (a type may cross midnight); codes unique `NULLS NOT DISTINCT` per track and unit.
- New package `internal/shifttype`; routes GET, POST and PUT `/shift-types`; an organisation-wide type is authorised at the root; no delete.
- Full steps and verified code: the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

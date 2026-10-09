---
id: VEIN-047
title: Download the roster template
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 6)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-046]
status: todo
---

# VEIN-047 — Download the roster template

## Goal

A Roster Manager downloads an .xlsx template for a unit and month: one row per active member, and a Codes sheet listing shift codes.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | The template (in part) | VEIN-050 |

## Design notes

- `rosterimport.Template`; GET `…/template` answers `{fileName, file}`, written in `call.after`.
- Former members are not rows, so importing the template removes their untraded shifts; the preview lists those removals first (open question 8).
- Full steps and verified code: the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

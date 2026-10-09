---
id: VEIN-044
title: Read roster workbooks
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 3)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-043]
status: todo
---

# VEIN-044 — Read roster workbooks

## Goal

An uploaded .xlsx roster is read and matched to staff IDs and shift codes, with every problem reported by line and column.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Reading and matching a roster workbook, problems by line and column (in part) | VEIN-046, VEIN-050 |

## Design notes

- New `internal/sheet`, a workbook reader shared with the staff import (keep VEIN-031's bounds).
- `rosterimport.Read(r)`, `File.For(month)`, `Resolve`.
- A cell is read whole, then split on spaces, commas or "/" into at most three codes; a whole-number date cell is read as a staff ID.
- Full steps and verified code: the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-007
title: Add, rename and move units
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 7)
acs: [AC-01, AC-02, AC-58]
deferred: [AC-01, AC-02, AC-58]
depends_on: [VEIN-006]
status: todo
---

# VEIN-007 — Add, rename and move units

## Goal

`AddUnit`, `RenameUnit`, `MoveUnit` and `SetBoundary` work at any depth and refuse cycles, moving the root, unsetting the root's boundary, duplicate sibling names, and parents from another organisation.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Add, rename and move units at any depth, with cycle and root protection | Plan 3 (admin UI) |
| AC-02 | Mark and unmark boundaries; the root's boundary cannot be unset | Plan 3 (admin UI) |
| AC-58 | A parent from another organisation is not found | Plan 2 (HTTP 404, permissions) |

## Design notes

`internal/org/units.go`, no migration. `MoveUnit` locks the organisation row before checking the move against a freshly loaded tree; no test covers that concurrency protection.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

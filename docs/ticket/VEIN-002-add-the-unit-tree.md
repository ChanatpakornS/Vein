---
id: VEIN-002
title: Add the unit tree
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 2)
acs: [AC-01, AC-02]
deferred: [AC-01, AC-02]
depends_on: [VEIN-001]
status: todo
---

# VEIN-002 — Add the unit tree

## Goal

A pure, in-memory `org.Tree` that rejects trees without exactly one root, with unknown parents, or with cycles, and answers depth, nearest boundary (the root always counts as one), containment and move checks.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Any depth, exactly one root, one parent per unit; cycle and root-move checks, in memory | VEIN-006 and VEIN-007 (stored); Plan 3 (admin UI) |
| AC-02 | Nearest boundary at or above a unit; the root is always a boundary | VEIN-006 and VEIN-007 (stored); Plan 3 (admin UI) |

## Design notes

`internal/org/tree.go`, no I/O. Tests `TestAC01*` and `TestAC02*`. VEIN-003 uses the tree; VEIN-006 and VEIN-007 store and edit it.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

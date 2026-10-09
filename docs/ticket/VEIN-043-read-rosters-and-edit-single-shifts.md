---
id: VEIN-043
title: Read rosters and edit single shifts over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 2)
acs: [AC-13, AC-14, AC-15, AC-57]
deferred: [AC-13, AC-14, AC-15, AC-57]
depends_on: [VEIN-042]
status: todo
---

# VEIN-043 — Read rosters and edit single shifts over the API

## Goal

Members read a unit's roster for a month; a Roster Manager adds, changes and removes single shifts, checked by the same rules the import uses.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Single-shift edits checked like the import (in part) | VEIN-050 |
| AC-14 | Drafts visible to Roster Managers only (in part) | VEIN-051 |
| AC-15 | Shift rank on edits (in part) | VEIN-049 |
| AC-57 | The organisation's `timeZone` in responses (in part) | VEIN-048 |

## Design notes

- Routes: GET roster (member), POST shifts, PUT and DELETE `/shifts/{id}`; a 403 case per permitted route.
- `people.Members`; `GET /org` gains `timeZone`.
- `changeShift` and `removeShift` marked where Plan 8 cancels a listing (AC-17 → Plan 8).
- Audit per change, none for a no-op.
- Full steps and verified code: the plan, Task 2.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

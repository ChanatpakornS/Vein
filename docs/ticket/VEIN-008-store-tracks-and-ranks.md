---
id: VEIN-008
title: Store tracks and ranks
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 8)
acs: [AC-03, AC-58]
deferred: [AC-03, AC-58]
depends_on: [VEIN-006]
status: todo
---

# VEIN-008 — Store tracks and ranks

## Goal

`track.Create` stores a track with ranks ordered lowest to highest, and `List` returns the current organisation's tracks with their ranks; track names are unique per organisation, and other organisations' tracks are hidden.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-03 | A track with ordered ranks | VEIN-009; Plan 3 (rank editing) |
| AC-58 | Each organisation has its own tracks; another organisation's are hidden | Plan 2 (HTTP 404, permissions) |

## Design notes

`0003_tracks.sql`; `UNIQUE (track_id, id)` enables VEIN-009's rank-in-track foreign key. Editing and reordering ranks come in Plan 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-149
title: Page and search the People list
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 5)
acs: [AC-73]
deferred: [AC-73]
depends_on: [VEIN-148]
status: todo
---

# VEIN-149 — Page and search the People list

## Goal

The People list is paged and searched on the server, and the app's People screen and the Roles person picker use it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-73 | People are paged and searched on the server and in the app | VEIN-150 (role assignments) |

## Design notes

- `people.Page(ctx, tx, PageQuery{HomeUnits, Search, After, Limit})` reads `limit+1` by `(staff_id, id)`; `listPeople` answers `{"people": [...], "next"}` (`?limit=` 1–100, default 50; `?after=`; `?q=`).
- `unitsAllowing` (new in `pages.go`) limits to units where the caller has `people.manage`.
- Existing readers of `GET /people` change: three httpapi tests and nine `cmd/vein-api` journeys. Plan 4's journeys must adopt this shape.
- Web: infinite `usePeople(search)`, search form and "Show more"; Roles' picker becomes a 300 ms debounced find box (`lib/useDebounced.ts`). Full steps: the plan, Task 5.

## Implementation

## QA

## Feedback

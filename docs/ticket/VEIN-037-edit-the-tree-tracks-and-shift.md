---
id: VEIN-037
title: Edit the tree, tracks and shift types in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 10)
acs: [AC-01, AC-02, AC-03, AC-04]
deferred: []
depends_on: [VEIN-036]
status: qa
---

# VEIN-037 — Edit the tree, tracks and shift types in the browser

## Goal

The screens `/admin/units`, `/admin/tracks` and `/admin/shift-types` add and edit units (with boundaries), tracks with ordered ranks, and shift types.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Finished: the unit tree is built and edited in the browser | — |
| AC-02 | Finished: boundaries in the browser | — |
| AC-03 | Finished: tracks and ranks in the browser | — |
| AC-04 | Finished: shift types in the browser | Plan 4 (roster import uses `Match`) |

## Design notes

- A shared `UnitSelect` indents units by depth; unit edits send only changed fields.
- Colours drawn with an SVG `fill` because the CSP refuses inline styles; shared fixtures in `src/test/admin.ts`.
- Full steps and verified code: the plan, Task 10.

## Implementation

### Round 1

- **Commits:** `e610852` VEIN-037 feat: edit the unit tree, tracks and shift types in the browser
- **Files (src/web):** `src/components/UnitSelect.tsx`, `src/screens/UnitsScreen.tsx`, `TracksScreen.tsx`, `ShiftTypesScreen.tsx`, their tests, `src/test/admin.ts`, `app/(member)/admin/units|tracks|shift-types/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (123), `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-037 --check` PASS (AC-01 to AC-04).
- **Plan deviations:** the shift-type form empties after each addition (the plan's form kept its input); `UnitSelect` writes its non-breaking spaces as escapes; the existing `admin` text block was not moved.
- **Not done:** none. Notes: the tracks screen shows its add form when reading tracks fails; adding a shift type with no track sends an empty `trackId`, which the API refuses.

## QA

Pending.

## Feedback

None yet.

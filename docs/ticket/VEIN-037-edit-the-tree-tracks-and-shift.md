---
id: VEIN-037
title: Edit the tree, tracks and shift types in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 10)
acs: [AC-01, AC-02, AC-03, AC-04]
deferred: []
depends_on: [VEIN-036]
status: done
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

### Round 2

- **Commits:** `25d80ab` VEIN-037 fix: ask for a track before a shift type; empty states, focus on open, named action column
- **Files (src/web):** `src/components/useFocusOnOpen.ts` (new); `src/screens/ShiftTypesScreen.tsx`, `TracksScreen.tsx`, `UnitsScreen.tsx` and their tests; `src/i18n/en.json`, `th.json`
- **Fixes:** with no tracks the shift-types screen asks for a track first, with a link to the tracks screen; ride-alongs: the tracks screen's empty state, the edit form from the current list row, focus on open, a named action column.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (153), `build` pass; coverage `--ticket VEIN-037 --check` PASS. QA's tests unchanged.

## QA

### Round 1 — PASS

- **Commands:** `pnpm typecheck`, `lint`, `format:check`, `build` exit 0; `pnpm test:json` exit 0 (149 tests, 0 skipped); `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; coverage with Vitest results `--ticket VEIN-037 --check` PASS (AC-01 to AC-04); a Chromium run of the three screens against the real API, in Thai and English, with no CSP or page errors.
- **Tests added:** commit `1f4a5ea`, `src/web/src/screens/AdminStructure.qa.test.tsx` (26 tests against stateful fake APIs that apply the server's refusals).

| AC | Tests | Result |
|---|---|---|
| AC-01 | units at any depth under the parent picked; rename sends only the name; a move takes the subtree; a move under its own unit is refused; refusals, pending and read errors; Thai | pass |
| AC-02 | boundaries marked and unmarked; the root always a boundary; a new unit not a boundary | pass |
| AC-03 | tracks with ordered ranks; a single rank; refusals; pending; Thai | pass |
| AC-04 | types per track and unit or whole organisation, across midnight; edit and cancel; refusals incl. code length and uniqueness per track; pending; Thai | pass |

- **Notes:** the move picker still offers a unit's descendants (the API refuses with a clear message); a type ending at 00:00 shows no next-day mark; with no tracks the shift-type form sends an empty `trackId`.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `ShiftTypesScreen.tsx:121,133`: with no tracks (the checklist allows shift types before tracks), the form sends an empty `trackId` and the person reads only "Not found." Show a note with a link to the tracks screen instead of the form when there are no tracks, in both languages. (review; QA note)
- **Non-blocking** (ride along): an empty state on the tracks screen (`TracksScreen.tsx:22-34`); the shift-type edit form takes its values from the current list row, not a snapshot (`ShiftTypesScreen.tsx:22`); an edit form takes focus when it opens, and the empty table header gets an accessible name. Left: hiding a unit's descendants in the move picker (the API refuses with a clear message, and QA's test drives that refusal); a lost update when two admins edit one shift type; the 00:00 + 1440 display.

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (QA's tests unchanged): `pnpm typecheck` and `pnpm test:json` pass; coverage with Vitest results `--ticket VEIN-037 --check` PASS (AC-01 to AC-04 pass).
- **Blocking:** none.
- **Non-blocking** (left): the move picker offers a unit's descendants; a lost update when two admins edit one shift type; the 00:00 + 1440 display.


---
id: VEIN-050
title: Import a roster and download its template in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 9)
acs: [AC-13, AC-16]
deferred: []
depends_on: [VEIN-049]
status: qa
---

# VEIN-050 — Import a roster and download its template in the browser

## Goal

A Roster Manager downloads the template, uploads a filled workbook, reviews the preview (problems by line and column, protected shifts as conflicts) and applies it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Finished: import validation in the browser | — |
| AC-16 | Finished: re-import after publish in the browser | — |

## Design notes

- `RosterImport` and `browser.save`, with `browser.test.ts`.
- Applying sends the previewed revision, so a stale preview is refused.
- Full steps and verified code: the plan, Task 9.

## Implementation

### Round 1

- **Commits:** `a76c93a` VEIN-050 feat: import a roster and download its template in the browser
- **Files:** web `src/screens/RosterImport.tsx`, `RosterImport.test.tsx`, `src/browser.test.ts` (new); `src/browser.ts`, `api/roster.ts`, `components/ErrorMessage.tsx`, `en.json`, `th.json`, `screens/RosterScreen.tsx`; server `internal/httpapi/texts_test.go`
- **Checks:** server `gofmt`, `vet`, `go test -race -count=1 ./...` exit 0; web `gen:api`, `check:api`, `typecheck`, `lint`, `format:check`, `test:json` (431), `build` exit 0; coverage `--ticket VEIN-050 --check` PASS (AC-13 455, AC-16 20).
- **Plan deviations:** apply sends the preview's `planFingerprint` and `revision`; on `roster_stale`, or when the roster moved past the checked revision, a note replaces the import button; the button waits while the roster reloads. `useApplyImport` is a `useMutation` with `gcTime: 0` that reloads rosters on settle; preview and template are `gcTime: 0` and the template is reset once saved. `maxRosterFileBytes` leaves room for the JSON wrapper. Lists are keyed by position, with "…and N more". Preview order (default 8): removals first, former members marked; then traded and open shifts kept; then left-out rows and days (which keep their shifts); then additions. `roster_header_invalid` shows the expected value (`error.roster_header_invalid_empty` for an empty cell). `TestAC13EveryRosterProblemCodeHasATextInBothLanguages` (default 10) ties the 11 problem codes, the `RosterProblem` enum and both i18n files. `browser.test.ts` restores the object-URL functions. Extra tests: refused template download, every problem code in words, a stale refusal clears on a new file or month, an oversize file is never sent, viewers see no import.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-046
title: Import a roster with a preview
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 5)
acs: [AC-13, AC-16]
deferred: [AC-13, AC-16]
depends_on: [VEIN-045]
status: feedback
---

# VEIN-046 — Import a roster with a preview

## Goal

A Roster Manager uploads a workbook and sees a preview of changes and every problem; applying saves exactly what was previewed, and traded shifts and vacancies are never touched.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Import with problems by line and column (server side) | VEIN-050 |
| AC-16 | Re-import after publish protects traded shifts and vacancies (server side) | VEIN-050; trades that set `traded_at` → Plan 8 |

## Design notes

- `roster.PlanImport` and `Shift.Protected`.
- POST `/units/{id}/rosters/{month}/import {file, apply, revision}`; a bad header answers `roster_header_invalid` with column and expected value.
- File read before the transaction, refusals only after authorisation (as VEIN-032).
- Audit `roster.imported` plus one event per shift.
- Full steps and verified code: the plan, Task 5.

## Implementation

### Round 1

- **Commits:** `1aff673` VEIN-046 feat: import a roster with a preview
- **Files:** `internal/roster/import.go`, `import_test.go`, `internal/httpapi/roster_import.go`, `roster_import_test.go` (new); `internal/httpapi/errors.go`, `routes.go`, `openapi.json`, `vein023_acceptance_test.go`; `web/src/api/schema.ts` (regenerated), `web/src/i18n/en.json`, `th.json`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (19 packages); `pnpm gen:api`, `check:api`, `typecheck`, `test` (291), `format:check` exit 0; coverage `--ticket VEIN-046 --check` PASS (AC-13 328, AC-16 8).
- **Plan deviations:** a stale apply answers 409 `roster_stale`; `authorizeAnywhere` before `lockTree`, then `authorize(unit)`, then the file's read outcome, month and header (`TestAC13AnImportWithoutRosterManageAnywhereTakesNoLock`); absent or null `apply`, `revision` or `file` answers 400; a code repeated in one cell keeps the first and reports the second as `shift_overlap` (`TestAC13ACodeRepeatedInOneCellIsReportedNotRefused`); ids compare in any case; a missing unit returns `org.ErrUnknownUnit`; extra tests (a preview records no events, a stale apply records nothing, `month_invalid`, 401, an import waits on the lock then is refused stale, a file dropping a traded holder keeps the shift as a conflict, `Shift.Protected`). The unit tests use a fixed month, which `PlanImport` never compares with a clock.
- **Not done:** texts for the row problem codes (Task 9, VEIN-050); the AC-17 seam is a comment (Plan 8); the browser side (VEIN-050).

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (19 packages, 0 skipped); coverage `--ticket VEIN-046 --check` PASS (AC-13 381, AC-16 13).
- **Tests added:** commit `501ccc5`, `internal/httpapi/vein046_acceptance_test.go` over real HTTP with workbooks built in the tests: `TestAC13AnAppliedImportSavesExactlyWhatItsPreviewShowedOverHTTP`, `TestAC13ABadHeaderNamesItsColumnOverHTTP`, `TestAC13ADayPastAShortMonthIsReportedByColumnOverHTTP`, `TestAC13OnlyARosterManagerOfTheUnitMayImportOverHTTP`, `TestAC13AStaleImportIsRefusedAndWritesNothingOverHTTP`, `TestAC13AnImportUploadIsBoundedOverHTTP`, `TestAC13AnApplyReportsAnOverlapThatAroseElsewhereSinceThePreviewOverHTTP`, `TestAC16AReImportAfterPublishLeavesTradedShiftsAndVacanciesAloneOverHTTP`, `TestAC58AnImportNeverReachesAnotherOrganisationOverHTTP`.

| AC | Tests | Result |
|---|---|---|
| AC-13 | preview equals apply, problems by line and column, bad header, short month, who may import, stale apply, upload bounds | pass |
| AC-16 | `TestAC16AReImportAfterPublishLeavesTradedShiftsAndVacanciesAloneOverHTTP` | pass |
| AC-58 | `TestAC58AnImportNeverReachesAnotherOrganisationOverHTTP` | pass |

- **Line coverage:** roster 88.9%, httpapi 87.3%, rosterimport 98.1%.
- **Notes:** an apply after a shift was added for the same person in another unit's roster answers 200 and leaves the overlapping shift out (reported as `shift_overlap`); `cell_outside_template` has an empty column (VEIN-044's accepted behaviour).

## Feedback

### Round 1 — 2026-10-09

- **Decision (orchestrator):** an apply whose recomputed plan differs from its preview is refused 409 `roster_stale`, not saved in part (the story: applying saves exactly what was previewed). QA updates `TestAC13AnApplyReportsAnOverlapThatAroseElsewhereSinceThePreviewOverHTTP` to the decided behaviour.
- **Blocking:**
  1. `roster/import.go:63-74`: a cell or row with a problem is left out of `wanted`, so that person's existing shift on that day (or, for a row problem such as `holder_inactive` or `not_member`, the whole month) is removed on apply. Problem cells and rows must leave the current shifts alone (D3: left out and reported). (review)
  2. `httpapi/roster_import.go:185-188`: apply recomputes the plan from inputs that do not bump the roster's revision (other rosters' shifts, people, shift types), so it can save something other than the preview. The preview returns a plan fingerprint (sorted adds, removals, problems); apply requires it and answers 409 `roster_stale` when the recomputed one differs; `openapi.json` and `schema.ts` updated. (review; QA note 1)
- **Non-blocking** (ride along): index `PlanImport`'s matching and overlap loops by holder and slot (quadratic under the org lock for 5,000 people); cap `conflicts` at `maxChanges` with a count; dedupe holders case-insensitively with a set. Left: the 400 for a missing field comes before authorization (as publish); `cell_outside_template` has no column (VEIN-044).

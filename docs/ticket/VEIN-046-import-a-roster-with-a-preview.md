---
id: VEIN-046
title: Import a roster with a preview
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 5)
acs: [AC-13, AC-16]
deferred: [AC-13, AC-16]
depends_on: [VEIN-045]
status: qa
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

Pending.

## Feedback

None yet.

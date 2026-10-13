---
id: VEIN-032
title: Import people over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 5)
acs: [AC-05, AC-06]
deferred: [AC-05, AC-06]
depends_on: [VEIN-030, VEIN-031]
status: done
---

# VEIN-032 — Import people over the API

## Goal

`POST /people/import` creates or updates every person of a valid list in one request, or imports nothing and lists every problem.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | A valid list imports all at once; an invalid one imports nothing and lists every problem | VEIN-033, VEIN-038 |
| AC-06 | The import needs `people.manage` at every home it affects | VEIN-039 |

## Design notes

- The file is base64 inside JSON on the only route allowed 4 MiB (`route.maxBody`); `PlanImport` then `ApplyImport` write set-based in one savepoint.
- `audit.RecordAll` writes all events in one statement. An import never changes whether a person is active.
- Full steps and verified code: the plan, Task 5.

## Implementation

### Round 1

- **Commits:** `9dc3840` VEIN-032 feat: import people over the API
- **Files:** `internal/people/import.go`, `import_test.go` (new); `internal/audit/audit.go` (`RecordAll`), `recordall_test.go` (new); `internal/httpapi/people.go`, `people_test.go` (new), `api.go` (`route.maxBody`, `decode` takes a limit, `preparer` hook), `routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go` (one AC-58 target); `src/web/src/api/schema.ts` (regenerated)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-032 --check` PASS (AC-05, AC-06); `pnpm check:api`, `pnpm typecheck`, `pnpm test` (77) pass; 5,000 rows import in about 1.3 s over HTTP.
- **Plan deviations:** the workbook is read before the transaction by a `preparer` hook, and its error is reported only after `authorizeAnywhere` (so no permission still answers 403); the handler takes `c.lockTree()` before matching rows; extra tests for an inactive person staying inactive, a move out of the caller's scope being refused, and the first 200 problems; the openapi summary names the import refusals.
- **Not done:** none.

### Round 2

- **Commits:** `1ed53aa` VEIN-032 fix: refuse no-session uploads before reading, bound prepares, lock planned rows
- **Files:** `internal/httpapi/api.go`, `people.go`, `errors.go`, `prepare_test.go`, `errors_test.go` (new); `internal/people/import.go`, `import_test.go`, `import_internal_test.go` (new)
- **Fixes:** a preparer route answers 401 `no_session` without a session cookie before the body is decoded or prepared; at most 4 prepares run at once, and a request that ends while waiting answers 503; the `maxImportBytes` comment is corrected. Ride-alongs: `insertAll` errors when an id is missing; `PlanImport` locks with `FOR UPDATE OF p, m`; `already_member` (409) and `rank_not_in_track` (422) mapped.
- **Checks:** `gofmt`, `go vet`, `go test -race -count=1 ./...`, coverage `--ticket VEIN-032 --check` PASS.
- **Not done:** blocking item 2 conflicted with QA's `TestAC05QAAnImportIsAudited`; the developer declined to edit QA's test. QA updated it to the decided behaviour in `6459815`.

### Round 3

- **Commits:** `45f996f` VEIN-032 fix: record a move under the old home unit too
- **Files:** `internal/httpapi/people.go`, `people_test.go`
- **Fixes:** a move records `person.updated` under the new and the old home unit; a change in place records one event, an unchanged person none (`TestAC05AMoveIsAuditedUnderBothHomeUnits`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-032 --check` PASS. QA's tests unchanged since `6459815` and passing.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (15 packages, 0 skipped); coverage `--ticket VEIN-032 --check` PASS.
- **Tests added:** commit `5fa8ab1`, `internal/httpapi/vein032_acceptance_test.go` (real workbooks): `TestAC05QAAProblemAnywhereImportsNothing`, `TestAC05QAStaffIDsIgnoreCaseAndReimportIsIdempotent`, `TestAC05QAEachPersonHasExactlyOneHome`, `TestAC05QAAnImportNeverChangesActiveState`, `TestAC05QAAnImportIsAudited`, `TestAC05QAUnreadableAndOversizeUploads`, `TestAC06QAAnImportNeedsPeopleManage`, `TestAC06QAAnImportIsCheckedPerHomeUnit`, `TestAC06QAAnImportStaysInItsOrganisation`.

| AC | Tests | Result |
|---|---|---|
| AC-05 | the six `TestAC05QA*` tests and the developer's import tests in httpapi and people | pass |
| AC-06 | the three `TestAC06QA*` tests, `TestAC06AnImportIsCheckedAtEveryHomeUnit`, `TestAC06AnImportIsCheckedAtANewHomeUnit` | pass |

- **Line coverage:** httpapi 89.7%, people 94.4%, audit 83.3%, staffimport 92.3%; others unchanged.
- **Notes:** the workbook is parsed before the session is checked; unchanged rows need no permission (they affect nothing); a refused row shows that a staff ID exists elsewhere in the organisation.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `api.go:196-211`, `people.go:30-33`: the workbook is parsed before the session is looked up, so anonymous POSTs spend parse CPU and memory before their 401. Refuse a request with no session cookie before `prepare`, and bound concurrent `prepare` calls with a small semaphore that gives up when the request context ends. Fix the "3 MiB" comment (base64 plus the envelope). (review; QA note)
  2. `people.go:101-102`: a move is audited only under the new home unit, so the old unit's subtree never sees the person leave. On a move, also record the event scoped to the old home unit. (review)
- **Non-blocking** (ride along): `import.go:114-117` return a clear error when no id comes back for a staff ID instead of inserting `''`; `PlanImport` locks the rows it plans from (`FOR UPDATE OF p, m`); map `people.ErrAlreadyMember` (409 `already_member`) and `people.ErrRankNotInTrack` (422 `rank_not_in_track`) in `errors.go`. Left: unchanged rows are not authorised (they change nothing; QA agrees); a refused row reveals that a staff ID exists.

### Round 2 — 2026-10-08

- **Checked by the orchestrator:** QA updated `TestAC05QAAnImportIsAudited` in `6459815` to expect a move under both home units (3 events), after the developer declined to change QA's test.
- **Blocking:** item 2 (a move under the old home unit) still open; item 1 and the ride-alongs fixed.

### Round 3 — 2026-10-08

- **Checked by the orchestrator:** `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` on httpapi, people and audit ok, coverage `--ticket VEIN-032 --check` PASS (AC-05, AC-06 pass).
- **Blocking:** none.
- **Non-blocking** (left): unchanged rows are not authorised; a refused row reveals that a staff ID exists; a request with a stale cookie is still prepared before `run()` refuses it.


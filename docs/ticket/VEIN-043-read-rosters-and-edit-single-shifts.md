---
id: VEIN-043
title: Read rosters and edit single shifts over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 2)
acs: [AC-13, AC-14, AC-15, AC-57]
deferred: [AC-13, AC-14, AC-15, AC-57]
depends_on: [VEIN-042]
status: done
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

### Round 1

- **Commits:** `3c96c50` VEIN-043 feat: read rosters and edit single shifts over the API
- **Files:** `internal/httpapi/rosters.go`, `rosters_test.go`, `roster_fixture_test.go` (new); `internal/httpapi/errors.go`, `routes.go`, `openapi.json`, `admin_qa_helpers_test.go`, `vein023_acceptance_test.go`; `internal/people/manage.go`, `manage_test.go`; `cmd/vein-api/serve_api_test.go`; `web/src/api/schema.ts` (regenerated), `web/src/i18n/en.json`, `th.json`
- **Checks:** red step failed on compile as the plan expects; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (16 packages); `pnpm check:api`, `typecheck`, `test` (291), `format:check` exit 0; coverage `--ticket VEIN-043 --check` PASS (AC-13 187, AC-14 16, AC-15 170, AC-57 161).
- **Plan deviations:** add, change and remove call `roster.Touch(..., r.Revision)` (remove reads the roster after `lockTree`); 7 new codes with texts in both languages; the no-op check is `shiftUnchanged` (ids in any case, track compared) and records no event or revision; `isMember` compares unit ids in any case; `rbacOrg.shift` creates its type before its transaction; extra tests (a shift waits for another roster write before checking overlaps, upper-case ids, a refused change records no event, 404 on a removed shift, `month_invalid`, a `roster.view` holder elsewhere reads, offsets in times).
- **Not done:** a shift body without `holderId` or `shiftTypeId` answers 404 `not_found`, not 400, as the plan's code does.

### Round 2

- **Commits:** `3589d36` VEIN-043 fix: authorize shift edits before the org lock and answer 400 for bad body ids
- **Files:** `internal/httpapi/rosters.go`, `rosters_test.go`, `openapi.json`; `web/src/api/schema.ts` (regenerated)
- **Fixes:** (1) `changeShift` and `removeShift` call `c.authorizeAnywhere()` before `lockTree`; the per-unit check still follows the read (`TestAC14AShiftEditWithoutRosterManageAnywhereTakesNoLock`). (2) a missing or malformed `holderId` or `shiftTypeId`, or a malformed `minRankId` (the nil UUID too), answers 400 `bad_request`, checked after authorization (`TestAC13AShiftBodyWithAMissingOrMalformedIDIsABadRequest`).
- **Ride-alongs:** `publishedAt` in the organisation's zone (`TestAC57PublishedAtIsInTheOrganisationsTimeZone`); `recordRoster` returns `org.ErrUnknownUnit`; no shadowed `err` in `shiftLabel`; `openapi.json` summaries name their codes.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm gen:api`, `check:api`, `typecheck`, `format:check` exit 0; coverage `--ticket VEIN-043 --check` PASS. QA's tests unchanged.
- **Plan deviations:** a caller with `roster.manage` nowhere gets 403 rather than 404 on a shift id that does not exist.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (16 packages, 0 skipped); new tests `-count=3` exit 0; coverage `--ticket VEIN-043 --check` PASS (AC-13 201, AC-14 30, AC-15 172, AC-57 164).
- **Tests added:** commit `2a80dec`, `internal/httpapi/vein043_acceptance_test.go` (over real HTTP): `TestAC14RosterRoutesCheckTheCallersRoleOverHTTP`, `TestAC58RosterRoutesKeepOrganisationsApartOverHTTP`, `TestAC13SingleShiftEditsAreRefusedLikeTheImport`, `TestAC14SingleShiftEditsCountRevisionsAndAreAudited`, `TestAC57RosterTimesAreInTheOrganisationsTimeZone`, `TestAC13AChangeWaitsForAnotherRosterWriteBeforeItChecksOverlaps`.

| AC | Tests | Result |
|---|---|---|
| AC-13 | `TestAC13SingleShiftEditsAreRefusedLikeTheImport/*`, `TestAC13AChangeWaitsForAnotherRosterWriteBeforeItChecksOverlaps`, developer's `TestAC13AShiftIsCheckedBeforeItIsSaved/*` | pass |
| AC-14 | `TestAC14RosterRoutesCheckTheCallersRoleOverHTTP/*`, `TestAC14SingleShiftEditsCountRevisionsAndAreAudited/*`, developer's `TestAC14*` | pass |
| AC-15 | `.../AC-15/the minimum rank defaults to the holder's and the track is the type's` | pass |
| AC-57 | `TestAC57RosterTimesAreInTheOrganisationsTimeZone/*` (Bangkok, then Tokyo) | pass |

- **Line coverage:** httpapi 87.7%, roster 87.0%, people 91.3%.
- **Notes:** another organisation's rank as `minRankId` answers 422 `rank_not_in_track`, byte-identical to a rank that does not exist (no leak); a body without `holderId` or `shiftTypeId` answers 404 (the test requires a 4xx).

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `rosters.go:311,365`: `changeShift` and `removeShift` take the organisation-wide lock before any authorization, so any signed-in person without `roster.manage` can hold the lock that every structure, people and shift-type write waits on. Call `c.authorizeAnywhere()` before `lockTree`; keep the per-unit check after the read. (review)
  2. `rosters.go:232` `buildShift`: a missing or malformed `holderId`, `shiftTypeId` or `minRankId` answers 404 `not_found` because `db.CheckID` wraps `ErrNotFound`; answer 400 `bad_request` as `openapi.json` documents. (review; QA note; implementation Not done)
- **Non-blocking** (ride along): `publishedAt` in the organisation's zone like the shift times (`rosters.go:106`); `recordRoster` returns `org.ErrUnknownUnit` instead of ignoring the found flag (`:434`); no shadowed `err` in `shiftLabel` (`:401`); `changeShift`'s summary in `openapi.json` names its codes. Left: one `people.Get` per non-member holder on GET (measure first); another organisation's shift id answers 404 while one in another unit answers 403.

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (no QA rerun; QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./internal/httpapi/ ./internal/roster/` ok, coverage `--ticket VEIN-043 --check` PASS (AC-13, AC-14, AC-15, AC-57 pass).
- **Blocking:** none. Both round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): one `people.Get` per non-member holder on GET; another organisation's shift id answers 404 while one in another unit answers 403.

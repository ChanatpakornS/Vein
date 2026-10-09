---
id: VEIN-042
title: Store rosters and shifts
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 1)
acs: [AC-13, AC-15, AC-57]
deferred: [AC-13, AC-15, AC-57]
depends_on: [VEIN-041]
status: done
---

# VEIN-042 — Store rosters and shifts

## Goal

The database stores monthly rosters and their shifts per unit, with times worked out in the organisation's time zone (including shifts across midnight); overlapping shifts and shifts given to non-members are refused, and the minimum rank defaults to the holder's.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Shifts stored per roster with the checks the import uses (in part) | VEIN-044, VEIN-046 |
| AC-15 | The minimum rank defaults to the holder's (in part) | VEIN-049 |
| AC-57 | Shift times in the organisation's zone, across midnight (in part) | VEIN-048 |

## Design notes

- Migration 0015 adds `rosters` and `shifts` with RLS tenant policies and a SHA-256 pin.
- New `internal/roster` (roster.go, check.go, store.go); a shift type in use keeps its track (409 `shift_type_in_use`).
- `FirstOverlap` skips an entry only when `skipID` is set (bug fixed before it ships).
- `texts_test` checks every error code has English and Thai text.
- Full steps and verified code: the plan, Task 1.

## Implementation

### Round 1

- **Commits:** `52592f6` VEIN-042 feat: store rosters and shifts
- **Migration:** `0015_rosters.sql`, pin `582837d6…b858` (matches the plan).
- **Files:** `db/migrations/0015_rosters.sql`, `roster/roster.go`, `check.go`, `store.go`, `roster_test.go`, `store_test.go`, `httpapi/texts_test.go` (new); `db/migration_pins_test.go`, `httpapi/errors.go` (409 `shift_type_in_use`), `shifttypes_test.go`, `shifttype/shifttype.go` (`ErrTypeInUse`); `src/web/src/i18n/en.json`, `th.json`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (16 packages); coverage `--ticket VEIN-042 --check` PASS (AC-13, AC-15, AC-57); `pnpm check:api`, `typecheck`, `test` (291) pass.
- **Plan deviations:** an extra subtest proves the `FirstOverlap` fix (it fails with the old condition).
- **Not done:** none.

### Round 2

- **Commits:** `46a7541` VEIN-042 fix: elapsed-day shift limit, batch overlaps, stale rosters, case-insensitive IDs
- **Files:** `internal/db/migrations/0015_rosters.sql`, `migration_pins_test.go`; `internal/roster/roster.go`, `check.go`, `store.go`, `roster_test.go`, `store_test.go`; `internal/httpapi/errors.go`, `errors_test.go`; `internal/testdb/testdb.go`, `testdb_test.go`, `testdb_internal_test.go`; `internal/rbac/store_test.go`; `web/src/i18n/en.json`, `th.json`
- **Fixes:** (1) `shifts_times_check` uses `interval '24 hours'` (`TestAC57AShiftOfADayIsKeptOnTheDayTheClockGoesForward`, America/New_York, next spring-forward day from today). (2) `Add` refuses two overlapping shifts of one holder in one batch with `ErrOverlap` and writes none; `Add`/`Change` document D1's lock (`TestAC13AddRefusesABatchWithTwoOverlappingShiftsOfOneHolder`). (3) `skipID` and holder ids compared in any case. (4) `Touch(ctx, tx, id, revision)` refuses a stale revision with `ErrStaleRoster`, 409 `roster_stale`, texts in both languages. (5) `Build` lower-cases the roster's unit id; an unknown roster unit gives `org.ErrUnknownUnit` (`TestAC13IDsInUpperCaseNameTheSameShiftPersonAndUnit`). (6) the rbac deadlock flake came from the people tests' `ALTER TABLE persons` queueing between the two backends; new `testdb.WaitUntilWaitingOn` follows `pg_blocking_pids` through other backends, used by the developer's rbac waits.
- **Ride-alongs:** `roster.ErrRankNotInTrack` answers 422 `rank_not_in_track`; dates read with `to_char` (`TestDatesAreReadWhateverTheDateStyle`); the DST-gap comment corrected (a skipped local time reads before the change; length is elapsed time).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 twice; coverage `--ticket VEIN-042 --check` PASS (AC-13 165, AC-15 167, AC-57 156); `pnpm test` 291 passed; `pnpm typecheck` exit 0.
- **Plan deviations:** later handlers must call `roster.Touch(..., r.ID, r.Revision)`; the VEIN-043 `ErrRankNotInTrack` mapping is already done; the test database was recreated so the edited 0015 applies.
- **Not done:** QA's `rbac/store_qa_acceptance_test.go` waits still use `WaitUntilBlockedBy`; people tests run DDL on the shared persons table (follow-up).

## QA

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 twice (16 packages, 0 skipped); `go test -race -count=3 -p 4 ./internal/rbac/ ./internal/people/ ./internal/org/` exit 0; coverage `--ticket VEIN-042 --check` PASS.
- **Tests added:** commit `28d9a5e`: QA's rbac race tests use `testdb.WaitUntilWaitingOn`; `internal/roster/store_qa_round2_acceptance_test.go` (`TestAC13AC57QAABatchOverlapAcrossMidnightIsRefused`, `TestQATouchRefusesTheSecondOfTwoConcurrentChanges`). Round 1's tests (`8ea1014`, migration0015 cases 1–40 and roster QA tests) still pass.

| AC | Tests | Result |
|---|---|---|
| AC-13 | `TestAC13AC57QAABatchOverlapAcrossMidnightIsRefused/*`, `TestAC13AC57QAOverlapsAcrossMidnightAndTheMonthsEnd/AC-13/*`, `TestAC13QAAddWritesEveryShiftOrNone`, `TestAC13AC15AC57AC58Migration0015Cases/*`, `TestAC13AddRefusesABatchWithTwoOverlappingShiftsOfOneHolder/*`, `TestAC13IDsInUpperCaseNameTheSameShiftPersonAndUnit/*` | pass (169) |
| AC-15 | `TestAC15QAMinimumRankIsFixedWhenTheShiftIsSaved/*`, migration0015 cases 19, 20, 22, 23, `TestAC15RostersAndShiftsAreStored/*`, `TestAC15BuildChecksTheHolderAndTheType/*` | pass (167) |
| AC-57 | `TestAC13AC57QAOverlapsAcrossMidnightAndTheMonthsEnd/AC-57/*`, migration0015 case 11, `TestAC57ShiftTimesAreInTheOrganisationsTimeZone/*`, `TestAC57AShiftOfADayIsKeptOnTheDayTheClockGoesForward/*` | pass (160) |

- **Line coverage:** roster 87.0%, shifttype 86.4%, db 90.5%, httpapi 88.8%, rbac 79.2%, testdb 74.8%.
- **Notes:** `Add` checks in-batch overlaps before `db.CheckID`, so a malformed overlapping batch answers `ErrOverlap`; other packages' tests (`auth/store_concurrency_acceptance_test.go:70`, `org/units_test.go:726,812`) still use `WaitUntilBlockedBy` and could stall the same way if they lock `persons`. Round 1 INFO notes stand.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `0015_rosters.sql:77`: `ends_at <= starts_at + interval '1 day'` is calendar time in the session zone, so a 1440-minute type is refused on a spring-forward day; use `interval '24 hours'`, with a test in `America/New_York`. (review)
  2. `roster/store.go` `Add`: overlap is checked only against stored shifts, so two overlapping shifts for one holder in the same batch are both written; check the batch against itself and document on `Add`/`Change` that callers hold `lockTree` (decision D1 keeps the check in Go). (review)
  3. `roster/check.go:88`: `skipID` (and holder ids) compared case-sensitively, so an upper-case shift id in the URL overlaps itself; compare lower-cased. (review)
  4. `roster/store.go:145`: `Touch` bumps the revision without comparing it, so a stale preview silently overwrites; take the expected revision, refuse with `ErrStaleRoster` (409 `roster_stale`, texts in both languages). (review)
  5. `roster/check.go:57,64`: the roster's unit id is not lower-cased, so an upper-case id answers `not_member`/`type_not_at_unit`; an unknown roster unit is swallowed into `ErrTypeNotAtUnit` instead of `org.ErrUnknownUnit`. (review)
  6. `rbac TestAC06CheckNotLastOrgAdmin` deadlock subtest flakes under full-suite load; make it robust without depending on timing (no skip). (QA)
- **Non-blocking** (ride along): `roster.ErrRankNotInTrack` answers 500, reuse or map it; read dates with `to_char(..., 'YYYY-MM-DD')` instead of `::text`; reword the DST-gap comment in `roster.go` with the elapsed-time meaning. Left: membership checked on a snapshot (confirm `people` membership writes hold `lockTree`; Plan 4 callers take it); refusals for the other roster errors land with their routes (VEIN-043+); no DB overlap constraint (D1); no id-immutability triggers; published-to-draft not refused in SQL; no index for `shifts_min_rank_fk`.

### Round 2 — 2026-10-09

- **Checked by the orchestrator:** QA round 2 PASS; coverage `--ticket VEIN-042 --check` PASS (AC-13, AC-15, AC-57 pass).
- **Blocking:** none. All six round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): round 1's left items; in-batch overlap checked before id validation; other packages' `WaitUntilBlockedBy` waits and the people tests' DDL on the shared persons table (follow-up); later handlers pass `r.Revision` to `roster.Touch`.

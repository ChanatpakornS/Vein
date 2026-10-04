---
id: VEIN-008
title: Store tracks and ranks
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 8)
acs: [AC-03, AC-58]
deferred: [AC-03, AC-58]
depends_on: [VEIN-006]
status: done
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

`0003_tracks.sql`; `UNIQUE (org_id, track_id, id)` enables VEIN-009's rank-in-track foreign key (corrected from the plan's `(track_id, id)` in round 1). Editing and reordering ranks come in Plan 3.

## Implementation

### Round 1

- **Commits:** `5a47e8a` VEIN-008 refactor: share name cleaning and savepoints between stores; `d917710` VEIN-008 feat(track): store profession tracks with ordered ranks
- **Files:** `internal/db/migrations/0003_tracks.sql`; `internal/track/{track.go,track_test.go,schema_test.go,track_internal_test.go}`; new `internal/names` (`Clean`, `ErrEmpty`, `ErrInvalid`, `MaxLength`); `internal/db/savepoint.go` (`InSavepoint`, moved from org); `internal/org/{store.go,units.go,units_internal_test.go}` adopt them
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (track 95.2%, names 100%, org 97.7%, db 88.2%); `-count=3` exit 0; tenant guard green with `tracks` and `ranks`; coverage script PASS (AC-03 40, AC-58 284 tests)
- **Plan deviations:**
  1. Shared code: name cleaning in `internal/names`, savepoints in `db.InSavepoint`; `org.ErrEmptyName`, `ErrInvalidName`, `MaxNameLength` alias them, so `track.ErrEmptyName == org.ErrEmptyName` ("name is required"); new `track.ErrInvalidName`.
  2. Schema follows 0002: primary keys `(org_id, id)`; rank key `UNIQUE (org_id, track_id, id)` — VEIN-009's rank-in-track foreign key must be `(org_id, track_id, rank_id) REFERENCES ranks (org_id, track_id, id)`; level and name uniques include `org_id`; visible-character name checks and the 200-character cap; `ranks_level_check`.
  3. Triggers `tracks_id_immutable`, `ranks_id_immutable`, and `ranks_track_immutable` (a rank never moves to another track).
  4. `Create` inserts through `orgs WHERE id = current_org_id()` (no scope → `db.ErrNotFound`), writes all ranks in one statement in one savepoint, refuses duplicate rank names in Go, and maps every reachable constraint to a sentinel.
  5. `List` uses a LEFT JOIN, so a track with no ranks is still listed.
- **Not done:** the database does not require levels 1..n without gaps; `ranks_level_unique` is not deferrable (Plan 3 reordering); no ID-taking `track` function yet; the UUID check stays in org until VEIN-009 needs it.

### Round 2

- **Commits:** `3166ad5` VEIN-008 fix: keep a context error matchable after a failed savepoint rollback, and make the track tests able to fail
- **Checks:** context tests failed first ("conn closed"); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; coverage script PASS (AC-03 258, AC-58 350); `vein_test` recreated once; three mutations caught
- **Feedback addressed:** `db.InSavepoint` returns `roll back to savepoint after <write>: <ctx.Err()>: <rollback error>` (tested on fakes and on real waits through track and all four unit edits); the tests that could not fail now commit before checking or were corrected; `TestCreateRefusesAnInvalidName` runs on `noDatabaseTx`; levels from `eligibility.LowestRankLevel` (sent as an array); a Unicode test (Z, Cc, Cf) ties `tracks_name_check` to `names.Clean`; `tracks_org_id_fkey` named explicitly
- **Not done:** the Unicode test checks one direction; `ranks_org_id_fkey` keeps PostgreSQL's default name

### Round 3

- **Commits:** `6ce1cbc` VEIN-008 refactor(testdb): move the shared test-database helpers into testdb; `4be1501` VEIN-008 fix: prove unit names are refused before the database, assert stored ranks, and let each schema case prove its own commit
- **Checks:** tests only, no production code; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; schema subsets pass; coverage script PASS (AC-03 273, AC-58 351); the old name-rules test missed 4 of 6 cases with `names.Clean` removed, the new one catches all 6 for both add and rename
- **Plan deviations:** one-line aliases of the testdb helpers kept in `org` and `db` tests for QA's files; the ID-reuse schema case runs in its own organisation; the name-rules test no longer checks transaction usability on the refused path (the database is never reached)

## QA

### Round 1 — PASS

- **Inputs:** `sql-tester` case list for `0003_tracks.sql`.
- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` on track, org and db exit 0 (5220 pass, 0 skip); coverage script exit 0; the org test files from `3c9a4ea` pass against `d917710` (1021 pass); nine schema weakenings on a scratch database each caught by the new tests
- **Tests added:** `internal/track/track_acceptance_test.go`, commit `610fd55`: 14 functions, 265 subtests — name uniqueness; levels from 1 and unique per track (including integer bounds); a rank belongs to its track (every statement form); IDs never change; deleting a track deletes only its ranks; an organisation with tracks cannot be deleted; keys lead with `org_id`; names need a visible character and hold at most 200 characters (insert and rename, both tables); another organisation's IDs refused exactly as unused ones (14 statements, every error field); reusing them reveals nothing (committed); nothing written or seen without a scope; another organisation's tracks and ranks unreachable (committed, B intact); `org_id` defaults.

| AC | Tests | Result |
|---|---|---|
| AC-03 | developer's and QA's tests, 254 results | pass |
| AC-58 | 350 results | pass |

- **Coverage check:** PASS (both `partial`). **Line coverage:** db 88.2%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.7%, testdb 64.3%, track 95.2%.
- **Gaps reported:** level gaps and a lowest rank above 1 are accepted by the database; names of only U+00AD or U+200C–U+200F pass (and `names.Clean` keeps them); names are case-sensitive; the ticket's design note says `UNIQUE (track_id, id)` but the migration correctly has `(org_id, track_id, id)`.

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` on track, org, db exit 0 (5397 pass, 0 skip); QA's earlier files pass unchanged; coverage script exit 0; six mutations caught (round 1 `savepoint.go`, unmapped `tracks_org_id_fkey`, U+FEFF or length check removed from `names.Clean`, levels one too high, a refused Create leaving a track)
- **Tests added:** commit `e354d68`: `internal/track/track_round2_acceptance_test.go` — a Create whose context ends reports the context; a Create whose organisation is deleted meanwhile finds it not found; every name the database finds blank `Create` refuses itself (all code points checked: 29, all blank to `names.Clean`); ranks run upward from `LowestRankLevel`. `internal/org/units_context_acceptance_test.go` — an edit whose context ends reports the context wherever it waits.

| AC | Tests | Result |
|---|---|---|
| AC-03 | 273 results | pass |
| AC-58 | 351 results | pass |

- **Coverage check:** PASS (both `partial`). **Line coverage:** db 88.4%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.7%, testdb 64.3%, track 95.2%.

### Round 3 — PASS

- **Commands:** no production or QA file changed in `bcf6479..4be1501`; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (1943 pass, 0 skip); `-count=3` on track, org, db, testdb exit 0 (5436 pass); three `-shuffle=on` runs exit 0; 11 single-subtest and mixed schema subsets exit 0; coverage script exit 0; twelve breaks in scratch copies and throwaway databases each caught
- **Tests added:** `internal/testdb/testdb_qa_acceptance_test.go`, commit `4b7cfa3`: `WaitUntilBlocked` fails a test whose call did not wait for a lock; `BeginInOrg` takes its snapshot when it scopes the transaction (three isolation levels); `NoDatabaseTx` lets no other method return.

| AC | Tests | Result |
|---|---|---|
| AC-03 | 284 results | pass |
| AC-58 | 351 results | pass |

- **Coverage check:** PASS (both `partial`). **Line coverage:** db 88.4%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.7%, testdb 67.5%, track 95.2%.
- **Notes:** `testdb.BeginInOrg` does not check the organisation ID as `db.InOrg` does.

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `db.InSavepoint`: after a cancelled or expired context, pgx closes the connection and the rollback fails, so the error no longer matches `context.Canceled` or `context.DeadlineExceeded` (now shared by `org` and `track`). Keep `ctx.Err()` matchable next to the rollback error, never the write's error; test by cancelling during a write. (review; carried from VEIN-007 round 3 and removed from VEIN-013)
  2. Assertions that cannot fail: `schema_test.go`'s closing "B unchanged" check and `track_test.go`'s checks at the refused-`Create` sites read after rolled-back transactions or before commit; a test "a name another organisation uses is free" only checks two UUIDs differ; a `schema_test.go` case labelled "with its ranks re-pointed" re-points nothing. Fix or remove each. (review; tests passing for the wrong reason)
  3. `TestCreateRefusesAnInvalidName` cannot tell whether the name was refused in Go or by the database (both map to `ErrInvalidName`); run it on a transaction that fails if `Create` reaches the database. (review)
- **Non-blocking** (applied in round 2):
  - Use `eligibility.LowestRankLevel` for the first level (or assert it in a test), and make the schema test refuse `LowestRankLevel - 1` and accept `LowestRankLevel`.
  - Add a schema test that every code point the database check refuses as a whole name is one `names.Clean` trims.
  - Name the organisation foreign key `tracks_org_id_fkey` explicitly (0003 amended in place, `vein_test` recreated) and assert it exists.
- **Recorded for Plan 3** (rank editing): levels 1..n without gaps and a lowest rank of 1 (eligibility relies on it); a deferrable level unique for reordering; case-insensitive names. The extra invisible characters stay with VEIN-013.

### Round 2 — 2026-10-04

- **Blocking:**
  1. `org/units_test.go` `TestAC01UnitEditsApplyTheNameRules` claims names are refused before any statement runs, but four of its cases are refused by the database too (mapped to the same sentinels), so deleting `names.Clean` from `AddUnit`/`RenameUnit` would leave it green. Wrap only the call under test in a transaction that fails if it reaches the database, as the track test now does. (review; tests passing for the wrong reason)
  2. `track_test.go` compares two `gen_random_uuid()` values for the "Senior in both tracks" case; assert the stored names and levels instead. (review; same class as round 1 item 2)
- **Non-blocking** (applied in round 3):
  - `schema_test.go`: committed cases depend on each other and on source order, and the closing check fails under `-run` subsets; let each committing case prove its own commit and keep only the "B unchanged" check after the loop.
  - Move the test-database helpers repeated in `db`, `org` and `track` tests (`beginInOrg`, `backendPID`, lock-wait loop, `newID`, `inOrgRolledBack`, the no-database transaction wrapper) into `testdb`.

### Round 3 — 2026-10-04

- **Review:** no product defects; five test-support findings: testdb's "rolled back when the test ends" check cannot fail; `WaitUntilBlocked`'s 30-second bound runs its poll on `context.Background()`, so it can hang on a small pool; it accepts any lock wait, not the holder's (add `WaitUntilBlockedBy` with `pg_blocking_pids`); `BeginInOrg` accepts `""` and the nil UUID; the "end the context while the call waits" scaffold is repeated three times (move into testdb).
- **Decision** (orchestrator, under the M1 gate waiver): non-blocking for this ticket — none changes product behaviour. Carried into VEIN-009, which uses these helpers most.
- **Status:** done after three rounds.

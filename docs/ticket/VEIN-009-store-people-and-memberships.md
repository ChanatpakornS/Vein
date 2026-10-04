---
id: VEIN-009
title: Store people and memberships
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 9)
acs: [AC-03, AC-05, AC-58]
deferred: [AC-03, AC-05, AC-58]
depends_on: [VEIN-007, VEIN-008]
status: done
---

# VEIN-009 — Store people and memberships

## Goal

`people.Create` stores a person with one track, a rank in that track, and exactly one home membership; `AddSecondary` adds secondary memberships; `Get` returns the rank level and memberships, home first; other organisations' people, tracks and units read as not found.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-03 | Each person has exactly one track and one rank, and the rank belongs to the track | Plan 3 (track and rank admin) |
| AC-05 | A person with exactly one home membership, plus secondary memberships | Plan 3 (import, invites, deactivation) |
| AC-58 | Another organisation's people, tracks and units are not found | Plan 2 (HTTP 404, permissions) |

## Design notes

`0004_people.sql`: rank-in-track foreign key and one-home index; code in `internal/people`.

## Carried in from VEIN-008 (test support)

Apply alongside this ticket (VEIN-008 round 3 review, recorded there):
- `testdb.BeginInOrg` fails fast on `""` and the nil UUID, as `db.InOrg` does.
- `testdb.WaitUntilBlocked` polls under a 30-second deadline context; add `WaitUntilBlockedBy(t, pool, pid, holder, done)` using `pg_blocking_pids`, and use it where the holder is known.
- testdb's "rolled back when the test ends" self-test checks the backend is no longer `idle in transaction`.
- One `testdb.EndContextWhileBlocked` helper replaces the repeated cancel-while-blocked scaffold in `db`, `org` and `track` tests.

## Implementation

### Round 1

- **Commits:** `d81c068` VEIN-009 refactor(db): share the UUID check between stores; `f6824ab` VEIN-009 test(testdb): bound and target the lock waits, and share the ended-context scaffold; `6e702dc` VEIN-009 feat(people): store staff with track, rank and memberships
- **Files:** `internal/db/migrations/0004_people.sql`; `internal/db/ids.go` (`CheckID`, `ValidOrgID`); `internal/people/people.go` and tests (`people_test.go`, `fields_test.go`, `store_test.go`, `schema_test.go`, `isolation_test.go`, `people_internal_test.go`); testdb (`BeginInOrg` validation, deadline-bounded `WaitUntilBlocked`, `WaitUntilBlockedBy`, `EndContextWhileBlocked` and `ContextEnds`); `names.Trim` exported; org adopts `db.CheckID`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (people 95.4%); `-count=3` exit 0; coverage script PASS (AC-03 318, AC-05 78, AC-58 391); tenant guard green with `persons` and `memberships`; 12 of 13 Go mutations and all 13 schema mutations caught
- **Plan deviations:**
  1. Keys `persons_pkey (org_id, id)`, `persons_staff_id_unique (org_id, staff_id)`, `memberships_pkey (org_id, person_id, unit_id)`; rank-in-track `(org_id, track_id, rank_id) REFERENCES ranks (org_id, track_id, id)`; every foreign key composite and explicitly named; one-home index on `(org_id, person_id)`; `persons_id_immutable`; name cap.
  2. Exactly one home: deferred constraint trigger `persons_home_required` (fails closed if the transaction was re-scoped; names its tables with `public.`); `Create` writes person and home in one statement.
  3. Staff ID rule: trimmed like a name, at most 64 characters (`MaxStaffIDLength`), case-sensitive, unique per organisation; in Go (`CleanStaffID`) every character a visible letter, mark, number, punctuation or symbol; in the database the visible-character check, the cap and `persons_staff_id_one_word`.
  4. Errors: `ErrMissingField` kept; new `ErrInvalidName`, `ErrInvalidStaffID`; every reachable constraint maps to a sentinel.
  5. References checked in a fixed order (track, rank, home unit); inserts through the current organisation in `db.InSavepoint`; `Get` in one statement.
  6. The testdb items carried in from VEIN-008.
- **Not done:** QA's files kept their own scaffolds (updated by QA in `ec14280`); the database staff-ID check is looser than Go's; case-insensitive staff IDs and person editing are Plan 3.

### Round 2

- **Commits:** `1e2382b` VEIN-009 fix: refuse the nil UUID before the database, fail writes inside their savepoint, and pin the people trigger guards; `6c7e532` VEIN-009 refactor(testdb): share the error assertions and the dead-rollback transaction
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (people 95.4%, testdb 73.5%); `-count=3` exit 0; coverage script PASS (AC-03 324, AC-05 111, AC-58 401); `vein_test` recreated once
- **Feedback addressed:** `CheckID` and `ValidOrgID` share a nil-UUID refusal; org's malformed-ID lists run on `testdb.NoDatabaseTx`; people's query-failure test fails `Create` and `AddSecondary` inside their savepoint (55P03, transaction still commits); `TestAC05ATemporaryTableCannotStandInForPersonsOrMemberships` (three committing cases) and more switch-off vectors; subtests use their own `t`; `persons_staff_id_one_word` refuses the format characters; `SQLState`, `Violated`, `RowLevelSecurityRefused`, `DescribeError`, `NoDatabaseError`, `NewDeadRollbackTx` in testdb
- **Plan deviations:** org's old check had in fact accepted the nil UUID too (only `db.InOrg` refused it); `CheckID`'s error text is "malformed or nil ID"

### Round 3

- **Commits:** `668d322` VEIN-009 fix: fail track.Create inside its savepoint on a live lock timeout, render every PgError field, and accept only triggers that fire (test code and `testdb` only)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (testdb 73.8%); `-count=3` exit 0; coverage script PASS (AC-03 324, AC-05 111, AC-58 401)
- **Feedback addressed:** track's query-failure test replaces the ranks insert through `injectTx` with a `SELECT … FOR UPDATE` on a held row under `lock_timeout = '200ms'`, so `Create` fails with a live 55P03 inside its savepoint; it checks the error reads as no refusal, the transaction commits, and no Pharmacy row is left; the length test's write functions take the subtest's `t`; the people trigger check accepts only `tgenabled IN ('O','A')`; `DescribeError` renders the whole `PgError` with `%#v` and masks the ID in any letter case, and its test varies every field of the type
- **Plan deviations:** the ranks insert cannot be blocked from the schema alone (fresh track ID; locking `ranks` would stall other packages sharing the test database), hence the injected statement; `DescribeError` no longer lower-cases the description

## QA

### Round 1 — PASS

- **Inputs:** `sql-tester` case list for `0004_people.sql` (60 checks).
- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` on people, org, track, db, testdb exit 0; 0 skipped; coverage script exit 0
- **Tests added:** `internal/people/schema_acceptance_test.go`, commit `b53b6bb`: the home check runs at commit or under `SET CONSTRAINTS ALL IMMEDIATE`; deleting a person deletes only their memberships; the home check fails closed once the transaction leaves the organisation (no scope, or a missing organisation); the same membership cannot be stored twice; ranks and tracks no person has can be deleted; another organisation's IDs refused as unused ones in the other writes; outside an organisation people are invisible and unwritable; a person and their memberships take the transaction's organisation; a staff ID cannot change to a taken one; the database refuses blank staff IDs and names.
- **Also:** commit `ec14280` moves QA's earlier org and track files onto `testdb.EndContextWhileBlocked`, `WaitUntilBlockedBy` and the deadline-bounded waits.

| AC | Tests | Result |
|---|---|---|
| AC-03 | rank in track, reference order, deletes in use | pass |
| AC-05 | exactly one home (index and deferred check), commit-time firing, fail-closed, memberships | pass |
| AC-58 | another organisation's IDs read as unused ones; probing; no scope; defaults | pass |

- **Coverage check:** PASS (all three `partial`). **Line coverage:** db 88.5%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 71.2%, track 95.2%.
- **Reported, not pinned:** `db.CheckID` accepts the nil UUID (pinned by the developer's `ids_test.go`); the database accepts format characters in staff IDs (pinned by `schema_test.go`); staff IDs are case-sensitive; NFC/NFD look-alikes untested.

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0, 0 skipped; `-count=3` exit 0; coverage script exit 0; every round 2 item caught its break in scratch copies (nil UUID accepted, lock before the ID check, write errors read as duplicates, writes outside the savepoint, unqualified tables in the deferred check, app-owned trigger functions, the round 1 staff-ID check, weakened testdb helpers)
- **Tests added:** commit `874721a`: the staff-ID test also writes the newly refused format characters at the ends of each range; the fail-closed home test uses its subtest's `t`; two comments corrected.

| AC | Tests | Result |
|---|---|---|
| AC-03 | 324 results | pass |
| AC-05 | 111 results | pass |
| AC-58 | 401 results | pass |

- **Coverage check:** PASS (all three `partial`). **Line coverage:** db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.5%, track 95.2%.
- **Notes:** `track/schema_test.go`'s length test still passes the parent's `t`; `DescribeError`'s test checks only `Detail`; names (not staff IDs) of only format characters pass (VEIN-013).

### Round 3 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (2334 passed, 0 failed, 0 skipped); `-count=3` on people, org, track, db, testdb exit 0 (6633 passed); coverage script exit 0
- **Tests added:** none; no production file changed in `4db7bc4..668d322`.
- **Breaks caught (scratch copies):** the track query-failure test caught seven breaks of `Create` (write error read as or wrapped in a refusal, ignored, no savepoint, release instead of rollback, track row outside the savepoint, holder locking nothing), two of which the round 2 version missed; the length test now reports a fixture failure per subtest; the trigger check fails on `R` and `D` (throwaway database, dropped); `DescribeError`'s test caught all nine breaks tried. The six AC-58 same-error comparisons still pass under the stricter renderer.

| AC | Tests | Result |
|---|---|---|
| AC-03 | 324 results | pass |
| AC-05 | 111 results | pass |
| AC-58 | 401 results | pass |

- **Coverage check:** PASS (all three `partial`). **Line coverage:** db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Notes:** nothing checks that `DescribeError` quotes each string (`%v` would still pass); it describes the error's text, not what the error wraps, and `people/people_test.go:211` does not check `errUnused` for `db.ErrNotFound` separately.

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `db.CheckID` accepts the nil UUID, which org's old check refused; org's edits now take the organisation lock for a nil ID, and `org/store_test.go` still lists it as malformed. Refuse nil, shared with `ValidOrgID`. (review; regression)
  2. `people/store_test.go` `TestStoreReportsQueryFailuresAsThemselves` fails at `tx.Begin` with a cancelled context, so `Create` and `AddSecondary` never reach their write paths; make the write fail inside the savepoint (lock timeout, 55P03) and assert it is not a refusal and the transaction still commits. (review; test passing for the wrong reason)
  3. The migration's claim that a temporary table cannot stand in for `persons` or `memberships` has no test; add committing regression tests, and the missing switch-off vectors (`INHERITS`, `ENABLE REPLICA TRIGGER`, `ALTER FUNCTION … SET search_path`, `SET ROLE` owner). (review; untested security guard)
  4. `isolation_test.go` closures run in subtests call fixture helpers with the parent's `t`, which misreports a fixture failure; pass the subtest's `t`. (review; test correctness)
- **Non-blocking** (applied in round 2):
  - Extend `persons_staff_id_one_word` to the format characters (U+00AD, U+200C–U+200F, U+202A–U+202E, U+2060–U+2064, U+2066–U+206F), amending 0004 in place.
  - Move the assertion helpers repeated across org, track and people tests (`describeError`, `rowLevelSecurityRefused`, `noDatabaseError`, `sqlState`, `violated`, `deadRollbackTx`) into testdb (developer-owned copies only).
  - Remove org's now-unused `waitUntilBlocked` alias.
- **Recorded for Plan 3:** case-insensitive and normalised (NFC) staff IDs.

### Round 2 — 2026-10-04

- **Blocking** (all test code):
  1. `track/track_test.go` `TestStoreReportsQueryFailuresAsThemselves` fails `track.Create` at `tx.Begin` with a cancelled context, so its write path never runs (the track twin of round 1 item 2); fail the ranks insert with a non-refusal error and assert it is reported as itself, the transaction commits, and the half-written track is gone. (review)
  2. `track/schema_test.go` `TestTrackAndRankNamesHaveAMaximumLength` passes the parent's `t` into fixture helpers inside subtests. (review; QA)
  3. `people/schema_test.go`'s static trigger check accepts `tgenabled <> 'D'`, which includes replica-only `'R'`; accept only `'O'` and `'A'`. (review)
  4. `testdb.DescribeError` omits eight `PgError` fields that the AC-58 same-error comparisons rely on; render the whole error, and make its test fail when any field differs. (review; QA)

### Round 3 — 2026-10-04

- **Blocking:** none. QA PASS; the review found no test passing for the wrong reason today.
- **Non-blocking** (each a risk only after a later refactor):
  - `track/track_test.go:578`: the "half-written track is gone" assertion has no premise; count the injected calls and read the Pharmacy row through the savepoint before the lock, then assert both.
  - `testdb/assert_test.go:168`: nothing proves `DescribeError` leaves a second ID unmasked, so a version masking every UUID would pass and could hide a leaked org ID in `Detail`. Carried to VEIN-013 (AC-58).
  - `track/track_test.go`: the seven refusal sentinels are listed three times (lines 531, 587, 652); share one `notARefusal` helper, as `people/isolation_test.go` does.
- **Decision (gate waiver):** done in round 3 with the non-blocking items recorded for the story review.

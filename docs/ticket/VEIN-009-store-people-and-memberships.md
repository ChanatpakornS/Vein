---
id: VEIN-009
title: Store people and memberships
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 9)
acs: [AC-03, AC-05, AC-58]
deferred: [AC-03, AC-05, AC-58]
depends_on: [VEIN-007, VEIN-008]
status: feedback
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

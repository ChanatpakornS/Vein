---
id: VEIN-019
title: Write the audit log
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 7)
acs: [AC-50]
deferred: [AC-50]
depends_on: [VEIN-018]
status: done
---

# VEIN-019 — Write the audit log

## Goal

`audit.Record` appends events in the change's transaction to a log that no role can update, delete or truncate.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-50 | Write side: an event in the same transaction as its change; append-only for every role (`REVOKE UPDATE, DELETE` plus a trigger refusing `UPDATE`, `DELETE`, `TRUNCATE`); names copied into the event; before/after hold IDs and display names only | Plan 9 (viewer, approvers' scope); trade, override and roster events in Plans 4 and 8 |

## Design notes

- `0008_audit.sql` and `internal/audit/audit.go`; decision A5 (PDPA deletion anonymises the person's row in Plan 9).
- The guard gains `appendOnlyTables`; the README gains the append-only rule.
- Full steps and verified code: the plan, Task 7.

## Implementation

### Round 1

- **Commits:** `c024a8f` feat(audit): append-only audit log and its writer (prefixed `VEIN-019`)
- **Files:** `internal/db/migrations/0008_audit.sql` (new, matches the plan's pin), `internal/audit/audit.go`, `audit_test.go` (new); `internal/db/db_test.go`, `tenant_guard_test.go`, `migration_pins_test.go`; `src/server/README.md`
- **Checks:** red step failed as expected; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (11 packages); `TestAC50RecordWritesTheEvent` (4), `TestAC50EventsCannotBeChangedOrDeleted` (6: `vein_app` 42501 on UPDATE, DELETE, TRUNCATE; the owner 23514 from `audit_events_append_only`), guard cases `AC-50/*` (5), `TestRecordRefusals` (6).
- **Plan deviations:** `appendOnly` added to the current `guardLists`/`realGuardLists`, checked in `guardLeaks` with the existing `listed` helper, missing entries reported by the shared loop; `tenantLeaks` takes the lists as separate arguments; two extra guard cases (an append-only table that does not exist; one the app role cannot change passes); README text re-wrapped.
- **Not done:** an owner's UPDATE or DELETE that matches no rows succeeds without effect (row trigger, as designed); TRUNCATE is refused even on an empty table.

### Round 2

- **Commits:** `1402c7a` fix: type audit values as flat maps and guard the append-only triggers (prefixed `VEIN-019`)
- **Checks:** red step failed for the expected reasons (nil map stored JSON `null`, empty map `{}`, a person actor with a name accepted, 11 guard cases found no leak); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0.
- **Feedback addressed:** `Before` and `After` are `map[string]string`, nil or empty stores SQL NULL (`TestAC50EmptyValuesStoreNull`); the guard requires, per append-only table, enabled (not replica-only), unconditional BEFORE UPDATE and DELETE row triggers and a BEFORE TRUNCATE trigger, with 11 flagging cases and 2 passing ones on scratch tables; "actor or organisation: not found"; `ActorPerson` with a name refused. QA's test file unchanged.
- **Plan snippets now out of date:** Task 7's `audit.go`/`audit_test.go` (`any` values); Task 9 `track.created` (`map[string]any` with ranks); Task 11 `role.created` (permissions list) and `recordAssignment`/`assignmentBody` (nested struct as values) and its test decoding.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 before and after QA's tests (11 packages, 0 skipped); the 0008 SQL case script (one transaction, ROLLBACK) 102 checks pass (cases 54 and 58 skipped); coverage script `--ticket VEIN-019 --check` PASS (AC-50 partial, 26 tests; AC-58 pass).
- **Tests added:** commit `3c612bf`, `internal/audit/audit_qa_acceptance_test.go`: `TestAC50EventCommitsAndRollsBackWithItsChange` (3), `TestAC50EventsInOneTransactionKeepTheirOrder`, `TestAC50SystemActorIsRecordedByName`, `TestAC50APersonTheLogNamesCannotBeDeleted` (app role and owner), `TestAC58AuditEventsOfAnotherOrganisation` (3).
- **SQL case groups (0008):** defaults and nullability, checks, keys, composite foreign keys, row-level security, privileges, append-only trigger, deleting referenced rows: all pass. An unscoped insert without `org_id` is refused by row-level security (42501) before NOT NULL. `TRUNCATE persons CASCADE` reaches `audit_events` and is refused. Characterised only: a superuser with `session_replication_role = replica` bypasses the trigger.

| AC | Tests | Result |
|---|---|---|
| AC-50 (write side) | `TestAC50RecordWritesTheEvent/*` (4), `TestAC50EventCommitsAndRollsBackWithItsChange/*` (3), `TestAC50EventsCannotBeChangedOrDeleted/*` (6), `TestAC50APersonTheLogNamesCannotBeDeleted/*` (2), guard `AC-50/*` (5), and two more | pass |
| AC-58 | `TestRecordRefusals/AC-58/*` (2), `TestAC58AuditEventsOfAnotherOrganisation/AC-58/*` (3) | pass |

- **Line coverage:** cmd/vein-api 100.0%, audit 82.1%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 95.8%, people 95.4%, testdb 73.9%, track 95.2%.
- **Notes:** the before/after rule is a comment, not code (see Feedback 1); `Record` copies the actor's name as it stands in the transaction.

## Feedback

### Round 1 — 2026-10-08

- **Blocking** (review findings tagged "other"; made blocking by the orchestrator because a value written to the append-only log can never be removed, and VEIN-021 adds the first callers):
  1. `audit.go:63-64,104-111`: before and after accept `any`, so a caller can write an email, LINE ID or hash into a log that is never scrubbed (A5, AC-61). Type them as a flat `map[string]string` so each field is chosen by hand; an empty map stores SQL NULL (fixes the JSON `null` from a typed nil, `audit.go:139-147`). (review)
  2. `db_test.go:447-450`: the guard checks only the missing privileges, not the triggers; a migration dropping `audit_events_append_only` or `audit_events_no_truncate` would pass. Require, for each append-only table, an enabled BEFORE UPDATE OR DELETE row trigger and a BEFORE TRUNCATE trigger. (review)
- **Non-blocking:** ride along: the refusal for an unscoped transaction reads "actor or organisation: not found" (`audit.go:127-129`); `ActorPerson` with a `Name` is refused as `ErrInvalidEvent` (`audit.go:98`). Recorded only: a superuser with `session_replication_role = replica` bypasses the trigger (operator access, out of the app's reach).

### Round 2 — 2026-10-08

- **Blocking:** none. Focused check by the orchestrator: `gofmt`, `go vet`, `go test -race ./internal/audit/ ./internal/db/` and the coverage script's full run (`--ticket VEIN-019 --check`, PASS; AC-50 partial as planned) all clean.
- **Carried to VEIN-021 and VEIN-023:** audit values are flat `map[string]string`; flatten `track.created`'s ranks, `role.created`'s permissions and the role assignment values (`id`, `personId`, `unitId`, `role`).

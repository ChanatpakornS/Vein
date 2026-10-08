---
id: VEIN-019
title: Write the audit log
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 7)
acs: [AC-50]
deferred: [AC-50]
depends_on: [VEIN-018]
status: qa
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

## QA

Pending.

## Feedback

None yet.

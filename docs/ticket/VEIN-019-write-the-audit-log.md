---
id: VEIN-019
title: Write the audit log
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 7)
acs: [AC-50]
deferred: [AC-50]
depends_on: [VEIN-018]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

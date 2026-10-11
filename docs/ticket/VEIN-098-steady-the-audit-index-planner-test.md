---
id: VEIN-098
title: Steady the audit index planner test
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (open question 10; outside the plan's tasks)
acs: [AC-21]
deferred: []
depends_on: [VEIN-097]
status: todo
---

# VEIN-098 — Steady the audit index planner test

## Goal

`TestAC21Migration0017AuditTargetsIndex` case 3 passes on every run, whether `./internal/db` runs alone or alongside the other packages on the shared test database.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | Migration 0017's index is used by `audit.About`'s query, proved without depending on the shared database's statistics | — |

## Design notes

- Needs a user answer: No. The orchestrator added this ticket from plan 9's open question 10, so that later tickets' full-suite runs are not made red by a flaky test.
- Size S.

- **The failure.** In `src/server/internal/db/migration0017_qa_acceptance_test.go`, case 3 sometimes fails when `./internal/db` shares the database with packages running at the same time. The planner then picks a different index. The failure is the same at VEIN-097, and the test passes when run on its own.
- **The fix.** Make the plan deterministic. Either run `ANALYZE audit_events` inside the test's transaction before the `EXPLAIN`, or plan the query on the test's own populated copy, as case 4 does. Do not weaken what case 3 proves: the query must still be shown using `audit_events_target`. Do not skip the test.
- **Proof.** Run `go test -count=20 -run TestAC21Migration0017AuditTargetsIndex ./internal/db` alongside a full `go test ./...`, and report how many runs were green.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

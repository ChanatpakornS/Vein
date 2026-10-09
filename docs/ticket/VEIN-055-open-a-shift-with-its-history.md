---
id: VEIN-055
title: Open a shift with its history over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 3)
acs: [AC-21]
deferred: []
depends_on: [VEIN-054]
status: qa
---

# VEIN-055 — Open a shift with its history over the API

## Goal

`GET /api/v1/shifts/{id}` returns the shift, its roster's status and its history, with names.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | See the plan, Task 3 | Screen → VEIN-057; on-top → Plan 8 |

## Design notes

- Migration 0017 indexes the audit log by target, and `audit.About` reads it back. Who sees a shift (`shiftAccess`): its holder sees a published shift; otherwise the roster's access rules apply; a Draft's shift is seen only by its Roster Managers; anyone else gets 404.
- Size M. The full steps and verified code are in the plan, Task 3.

## Implementation

### Round 1

**Commit:** `4d53038` VEIN-055 feat: open a shift with its history

**Files:**
- `internal/audit/read.go` (new): `audit.About`
- `internal/audit/read_test.go` (new)
- migration `0017_audit_targets.sql`: index `audit_events_target` on `(org_id, target_type, target_id, occurred_at)`, pinned at `604bebd3…5be7`
- `internal/httpapi/veins.go`: `getShift`, `shiftAccess` and the detail bodies
- `internal/httpapi/veins_test.go`
- `internal/httpapi/routes.go`
- `internal/httpapi/openapi.json`
- `src/web/src/api/schema.ts`

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test -race ./...` passes.
- `gen:api`, `check:api` and `typecheck` pass.
- The coverage check for VEIN-055 passes, with 8 AC-21 tests.

**Deviations:** none.


## QA

Pending.

## Feedback

None yet.

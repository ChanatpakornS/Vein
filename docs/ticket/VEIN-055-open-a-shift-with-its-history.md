---
id: VEIN-055
title: Open a shift with its history over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 3)
acs: [AC-21]
deferred: []
depends_on: [VEIN-054]
status: done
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

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test ./...` passes, with none skipped.
- **Web:** `check:api` and `typecheck` pass, and `test:json` reports 487 passed.
- **Coverage:** the check for VEIN-055 reports PASS, with 31 passing AC-21 tests.
- **New QA tests:** QA added them in commit `5db18e7`.
  - **`db/migration0017_qa_acceptance_test.go`** covers sql-tester cases 1 to 4: the index's columns and order, a valid non-unique b-tree, `About`'s query using the index, and building the index over existing rows.
  - **`audit/vein055_qa_acceptance_test.go`** covers cases 5 to 10 as `vein_app` under row-level security:
    - order with an id tie-break;
    - NULL before and after shown as `{}`;
    - isolation in both directions;
    - unknown targets and target types giving nothing;
    - a malformed id.
  - **`httpapi/vein055_acceptance_test.go`** covers access, history and zone:
    - **AC-58:** a Draft's shift answers 404 for view-only rights, for its holder who is not a manager, and for a role-less member, while its Roster Manager and the Org Admin get 200. A published shift answers 200 for view-only rights and 404 for a non-member. Another organisation's id and malformed ids answer 404.
    - **AC-21:** a vacancy reports `vacancy` with no holder.
    - **AC-21 history (D5):** the history holds only the shift's own events and its roster's publishing. Imports and the other roster's publishing never appear. Holder changes name both people.
    - **AC-21 zone:** with Asia/Tokyo, the times and the history carry +09:00.
- **Note:** the history merges events with a stable sort on time only, so two events with the same timestamp keep the order they were read in.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `veins.go:197-209`: holders see the history from the Draft period. This is intended by decision D5 (item 2 in `docs/raw/2026-10-09-plan-5-open-questions-defaults.md`), and QA's tests pin it.
2. `veins.go:184-189`: a person who can't be found shows as an empty name, which reads like a vacancy. Fall back to the ID.
3. `veins.go:238`: the holder check has no `HolderID != ""` guard. A session always carries a validated person ID (`auth/store.go:224`), so this path is not realistic.
4. `"roster.published"` is a literal shared by the writer and the reader. Make it one constant.
5. `read.go:33`: `About` has no LIMIT.
6. `veins.go:184`: `people.Get` is used only to read the name.
7. From QA: events with the same timestamp are merged without an id tie-break.


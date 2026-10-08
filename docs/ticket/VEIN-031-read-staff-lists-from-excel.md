---
id: VEIN-031
title: Read staff lists from Excel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 4)
acs: [AC-05]
deferred: [AC-05]
depends_on: [VEIN-028]
status: qa
---

# VEIN-031 — Read staff lists from Excel

## Goal

`staffimport.Read` and `Resolve` turn an `.xlsx` list into people, or into every problem with its line and column.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | An Excel staff list is read and resolved, or every problem is reported with line and column | VEIN-032 (API), VEIN-038 (screen) |

## Design notes

- excelize v2.11.0 with 64 MiB unzip limits and at most 5,000 rows; a unit by name or by path such as `Medicine / Ward 5`.
- Repeated staff IDs judged with `StaffIDKey`. No database.
- Full steps and verified code: the plan, Task 4.

## Implementation

### Round 1

- **Commits:** `f8dee4f` VEIN-031 feat: read staff lists from Excel
- **Files:** `internal/staffimport/staffimport.go`, `staffimport_test.go` (new); `go.mod`, `go.sum` (excelize v2.11.0)
- **Checks:** red step failed with no non-test Go files; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (16 packages); coverage `--ticket VEIN-031 --check` PASS (AC-05).
- **Plan deviations:** none; rows keyed by `StaffIDKey(CleanStaffID(cell))`; go.mod and go.sum match the plan.
- **Not done:** API (VEIN-032) and screen (VEIN-038).

## QA

Pending.

## Feedback

None yet.

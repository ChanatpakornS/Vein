---
id: VEIN-054
title: List a day's shifts of the person's units over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 2)
acs: [AC-20]
deferred: []
depends_on: [VEIN-053]
status: qa
---

# VEIN-054 — List a day's shifts of the person's units over the API

## Goal

`GET /api/v1/unit-shifts?date=` returns every published shift of the caller's home and secondary units on that day.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-20 | See the plan, Task 2 | Screen → VEIN-058; Open for me and on-top → Plan 8 |

## Design notes

- `roster.OnDay` reads the caller's unit IDs. A person with no unit gets an empty list.
- Size S. The full steps and verified code are in the plan, Task 2.

## Implementation

### Round 1

**Commit:** `e1fdc52` VEIN-054 feat: list a day's shifts of the person's units

**Files:**
- `internal/roster/views.go`: adds `OnDay`
- `internal/roster/views_test.go`
- `internal/httpapi/veins.go`: adds `listUnitShifts`
- `internal/httpapi/veins_test.go`
- `internal/httpapi/routes.go`
- `internal/httpapi/openapi.json`
- `src/web/src/api/schema.ts`

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test -race ./...` passes.
- `gen:api`, `check:api` and `typecheck` pass.
- The coverage check for VEIN-054 passes, with 7 AC-20 tests.

**Deviations:** none.


## QA

Pending.

## Feedback

None yet.

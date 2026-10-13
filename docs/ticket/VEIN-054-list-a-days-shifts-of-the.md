---
id: VEIN-054
title: List a day's shifts of the person's units over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 2)
acs: [AC-20]
deferred: []
depends_on: [VEIN-053]
status: done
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

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test -race ./...` passes, with 0 skipped.
- **Web:** `check:api` and `typecheck` pass, and `test:json` reports 487 passed.
- **Coverage:** the check for VEIN-054 reports PASS, with 23 passing AC-20 tests.
- **New QA tests:** QA added them in `internal/httpapi/vein054_acceptance_test.go` (commit `fcd2675`):
  - **AC-58:** another organisation with the same names never leaks, and a session on another host or no session gets 401.
  - **AC-20 units:** home and secondary units are both listed, ordered by start time and then the holder's name.
  - **AC-20 parent and child units:** neither is included without membership.
  - **AC-20 Drafts:** a Draft in a secondary unit stays hidden while the home unit's roster is published.
  - **AC-20 nights:** a night that started the day before is not listed on the day it ends, including across a month end.
  - **AC-20 time zone:** with Asia/Tokyo the times carry +09:00, and the default organisation gets +07:00.
  - **AC-20 dates:** 15 malformed dates answer `date_invalid`, while the 2000 and 2099 limits and leap days are accepted.
  - **AC-20 no unit:** a person with no unit gets an empty list.


## Feedback

### Round 1

There are no findings, and QA passed.


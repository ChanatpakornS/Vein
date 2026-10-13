---
id: VEIN-053
title: List a person's own shifts over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 1)
acs: [AC-18, AC-19]
deferred: []
depends_on: [VEIN-052]
status: done
---

# VEIN-053 — List a person's own shifts over the API

## Goal

`GET /api/v1/my-shifts?from=&to=` returns the caller's shifts from published rosters, with the time zone, the holder's name and a Stage 1 status.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | See the plan, Task 1 | Screens → VEIN-059, VEIN-060 |
| AC-19 | See the plan, Task 1 | — |

## Design notes

- `roster.HeldBy`, `ParseDate` (`roster/views.go`), `httpapi/veins.go`. A range over 42 days, or one ending before it starts, is 422 `range_invalid`. The status is rostered, traded or vacancy.
- Size M. The full steps and verified code are in the plan, Task 1.

## Implementation

### Round 1

**Commit:** `1d11f80` VEIN-053 feat: list a person's own shifts

**Files:**
- `internal/roster/views.go` (new): `MaxRangeDays`, `ErrInvalidRange`, `ParseDate`, `Listed`, `HeldBy`
- `internal/roster/views_test.go` (new)
- `internal/httpapi/veins.go` and `veins_test.go` (new)
- `internal/httpapi/errors.go`: `range_invalid` answers 422 with `maxDays`
- `internal/httpapi/routes.go`
- `internal/httpapi/openapi.json`
- `src/web/src/api/schema.ts`
- the i18n files

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test -race ./...` passes.
- `gen:api`, `check:api` and `typecheck` pass.
- The coverage check for VEIN-053 passes: AC-18 has 12 passing tests and AC-19 has 4.

**Deviations:** none. The plan was applied verbatim.


## QA

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test -race ./...` passes, with 0 skipped.
- **Web:** `check:api` and `typecheck` pass, and `test:json` reports 487 passed.
- **Coverage:** the check for VEIN-053 reports PASS. AC-18 has 19 passing tests and AC-19 has 11.
- **New QA tests:** QA added them in `internal/httpapi/vein053_acceptance_test.go` (commit `271dd19`):
  - **AC-58:** the same staff ID and name in another organisation never leaks, and a session used on another host gets 401.
  - **AC-18:** an organisation in the Asia/Tokyo zone gets +09:00 times, and a night shift is listed on the day it starts.
  - **AC-19:** the range edges hold:
    - exactly 42 days, a single day, and the 2000 and 2099 limits are accepted;
    - 43 days and an end before the start answer `range_invalid`;
    - malformed dates answer `date_invalid`.
  - **AC-18:** a Draft in a second unit is hidden until it is published, and a traded shift reports `traded`.
- **Note:** `vacancy` can't appear in my-shifts. It is proved in VEIN-054 and VEIN-055.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `veins_test.go:72`: the developer's tests had no case at exactly 42 days. QA's `TestAC19MyShiftsRangeEdges` now covers it.
2. `veins.go:48-56`: `veinOf` checks `HolderID == ""` twice. Set the holder and the status in one branch.
3. `views.go:87`: the query binds the raw `from` and `to` strings rather than the parsed dates.
4. `views.go:25`: the `ErrInvalidRange` message states the valid condition rather than the error.


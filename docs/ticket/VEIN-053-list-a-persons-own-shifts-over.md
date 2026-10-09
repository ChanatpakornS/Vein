---
id: VEIN-053
title: List a person's own shifts over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 1)
acs: [AC-18, AC-19]
deferred: []
depends_on: [VEIN-052]
status: qa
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

Pending.

## Feedback

None yet.

---
id: VEIN-062
title: Prove the listing journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 10)
acs: [AC-10, AC-18, AC-19, AC-20, AC-21]
deferred: []
depends_on: [VEIN-061]
status: qa
---

# VEIN-062 — Prove the listing journey end to end

## Goal

One Go test drives the session's LINE flag, a Draft hidden from staff, publishing, the notice, my-shifts, unit-shifts, and the detail with its history, through the real server and database.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-10 | End to end | — |
| AC-18 | End to end | — |
| AC-19 | End to end | — |
| AC-20 | End to end | — |
| AC-21 | End to end | — |

## Design notes

- `cmd/vein-api/listing_journey_test.go` reuses Plan 4's journey helpers. The server README gains the routes.
- Size S. The full steps and verified code are in the plan, Task 10.

## Implementation

### Round 1

**Commit:** `3ed15f3` VEIN-062 feat: prove the listing journey end to end

**Files:** `src/server/cmd/vein-api/listing_journey_test.go` (new) and `src/server/README.md`, which gains the new routes.

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test -race ./...` passes.
- The journey test passed 3 runs out of 3. Making `listMyShifts` answer an empty list made the AC-18 subtest fail.
- The coverage check for VEIN-062 passes for AC-10, AC-18, AC-19, AC-20 and AC-21.

**Deviations:**
- **Unread first:** proved by publishing a second month, reading the newer notice, and checking the older unread one is listed first.
- **AC-18 and AC-19:** split into their own subtests. AC-19 also checks a reversed range answers 422.
- **Extra Draft checks:** the ward's day is empty for staff, and the Roster Manager can open the Draft's shift.
- **History:** its actors and the start time are checked.
- **Commit subject:** "feat", not the plan's "test".


## QA

Pending.

## Feedback

None yet.

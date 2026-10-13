---
id: VEIN-062
title: Prove the listing journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 10)
acs: [AC-10, AC-18, AC-19, AC-20, AC-21]
deferred: []
depends_on: [VEIN-061]
status: done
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

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test ./...` passes, with none skipped.
- **Stability:** the journey and QA's test each passed 3 runs out of 3 with `-race`.
- **Web:** `pnpm test:json` → 597 passed.
- **Coverage:** the check for VEIN-062 reports PASS for AC-10, AC-18, AC-19, AC-20 and AC-21.
- **Coverage for the plan:** `Check: FAIL`, because AC-12 is missing. AC-12 belongs only to VEIN-063, which waits on the Playwright decision. Every other plan AC passes, and none is partial.
- **New QA test:** QA added `TestAC18AC19AC20AC21QAListingJourneyBoundaries` (`cmd/vein-api/listing_journey_qa_acceptance_test.go`, commit `38a3589`), with every date counted from today in Bangkok.
  - **AC-18:** the next seven days from today, with the 7th day after excluded.
  - **AC-19:** a night sits on the calendar day it starts.
  - **AC-20:** each row has its holder, a vacancy, the type, times and status, and another ward's shifts are left out; a member of another ward sees only that ward's day.
  - **AC-21:**
    - the detail has every field, including type, end, track, minimum rank and status;
    - a traded shift says traded;
    - another ward's shift answers 404;
    - another organisation on the same server finds none of these shifts.
- **README:** the routes match `routes.go` and `openapi.json`.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The orchestrator corrected the README in `2bb79de`. It wrongly said a Draft's shifts "show only to those who manage its roster"; the lists leave them out, and only the detail opens for managers. It also gained the `roster.view` and `range_invalid` points QA noted.

The non-blocking findings in `listing_journey_test.go` are recorded for the story review:
1. `:295`: the closing 404 asks for a unit id, so it would pass for any unknown id. QA's test checks another ward's real shift.
2. `:121`: `[0]` on the units list panics if the list is empty.
3. `:258`: the inverted range checks only the 422 status, not the `range_invalid` code.
4. `:98-107`: after a soft `Errorf`, `step` skips the later subtests. This is intended.
5. The setup subtest is named `AC-01/AC-05/…`, so the coverage script counts it for those two ACs.


---
id: VEIN-052
title: Prove the roster journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 11)
acs: [AC-13, AC-14, AC-15, AC-16, AC-57]
deferred: []
depends_on: [VEIN-051]
status: done
---

# VEIN-052 — Prove the roster journey end to end

## Goal

One Go journey test drives template, import with problems, fixed import, edit, publish, a member's view and notice, and a re-import after publish with protected shifts, through the real HTTP stack.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | End to end | — |
| AC-14 | End to end | — |
| AC-15 | End to end | — |
| AC-16 | End to end | — |
| AC-57 | End to end | — |

## Design notes

- `cmd/vein-api/roster_journey_test.go`; each AC a subtest on its own `t`, no dates fixed to today.
- Both READMEs updated.
- Full steps and verified code: the plan, Task 11.

## Implementation

### Round 1

**Commit:** `1bd3c3c` VEIN-052 feat: prove the roster journey end to end

**Files:**
- `src/server/cmd/vein-api/roster_journey_test.go` (new)
- `src/server/README.md`
- `src/web/README.md`

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test ./...` passes, and so does the run with `-race`.
- The journey test passes 8 of 8 subtests. Breaking one expectation on purpose made the AC-16 subtest fail.
- The coverage check for VEIN-052 passes. AC-13, AC-14, AC-15, AC-16 and AC-57 all pass.

**Deviations:**
- A stale roster answers 409 `roster_stale`, and apply sends `revision` plus `planFingerprint`. An old preview is refused at an old revision and with another file's fingerprint.
- The AC-16 re-import has a traded shift (seeded through `testdb.InOrg`) and an unknown-code cell. Both protected shifts survive on their holders.
- There are extra checks:
  - `{}` bodies answer 400;
  - apply without `planFingerprint` answers 400;
  - the unread count drops to 0 after reading;
  - publishing at an old revision answers 409;
  - a member who is not a manager gets 403 when adding a shift;
  - `timeZone` is Asia/Bangkok;
  - staff IDs in another case still match.
- The web README says the unit and month go in the query string (read through `next/navigation`), not nuqs.
- The server README covers the preview and apply contract, held rows and cells, conflicts, and notices.
- The commit subject is "feat", not the plan's "test".


## QA

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test ./...` passes in all 19 packages, with 0 skipped.
- **Journey stability:** the journey test passed 3 runs out of 3 with `-race`.
- **Web:** `pnpm test:json` → 487 passed.
- **Coverage:** the check passes for both the ticket and the plan. AC-13, AC-14, AC-15, AC-16 and AC-57 pass.
- **New QA test:** QA added `TestAC13AC15AC16QARosterJourneyBoundaries` (`cmd/vein-api/roster_journey_qa_acceptance_test.go`, commit `b986813`). It covers:
  - **AC-13:** `shift_overlap` and `not_member` over HTTP, with the valid rows still saved as a Draft;
  - **AC-15:** imported shifts and shifts made by hand take the holder's rank, and the stored track is the shift type's;
  - **AC-16:** a re-import that gives a traded shift's slot another code lists it in `conflicts`, and the traded shift stays unchanged.
- **Scope:** AC-14 "can be traded" and AC-15 "the minimum rank does not change when the shift is traded" belong to Plan 8. The journeys simulate the trade in SQL.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings in `roster_journey_test.go` are recorded for the story review:

1. `:132`: a run that crosses month end in Bangkok could fail, loudly.
2. `:315`: the simulated trade's `UPDATE` doesn't check the rows affected.
3. `:153`: `[0]` on the units list panics if the list is empty.
4. `:304` and `:363`: the long `||` chains don't say which condition failed.
5. `:96`: the test name `TestAC14…` doesn't fit its scope, and one comment sentence is garbled.
6. `:301`: the `+07:00` offset is hard-coded rather than derived from `loc`.


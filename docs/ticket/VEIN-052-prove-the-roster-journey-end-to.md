---
id: VEIN-052
title: Prove the roster journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 11)
acs: [AC-13, AC-14, AC-15, AC-16, AC-57]
deferred: []
depends_on: [VEIN-051]
status: qa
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
- The web README describes `useRosterParams` on `next/navigation`, not nuqs.
- The server README covers the preview and apply contract, held rows and cells, conflicts, and notices.
- The commit subject is "feat", not the plan's "test".


## QA

Pending.

## Feedback

None yet.

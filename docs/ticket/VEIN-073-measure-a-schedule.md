---
id: VEIN-073
title: Measure a schedule
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 1)
acs: [AC-45, AC-46]
deferred: []
depends_on: [VEIN-072]
status: qa
---

# VEIN-073 — Measure a schedule

## Goal

A new package, `internal/rules`, measures any schedule: rest between duties, continuous duty, the most work in any 168-hour window, and calendar days in a row in the organisation's time zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-45 | Rest, continuous duty, rolling 168h windows and calendar days in a row | Quotas → VEIN-074; pending trades → Plan 8 |
| AC-46 | 11h00 of rest passes and 10h59 fails | Other rules → VEIN-074 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `measure.go` holds no settings. Shifts with a gap under 1h count as one duty; time two shifts share counts once.
- Only windows that start or end at a shift edge are measured. Days are counted from End minus 1ns, so a shift ending at midnight does not touch the next day.
- Size S. The full steps and verified code are in the plan, Task 1.

## Implementation

### Round 1

VEIN-073 is done and committed on `claude/project-thread-56v07j` (not pushed). Every check passed, and the known db flake did not show up.

**Commits:** `547cf0c` VEIN-073 feat: measure a schedule for the rule engine (with the two trailers you gave)

**Files:**
- /home/user/Vein/src/server/internal/rules/doc.go
- /home/user/Vein/src/server/internal/rules/measure.go
- /home/user/Vein/src/server/internal/rules/measure_test.go

**Checks:**
- Test first: `go test ./internal/rules` with only the test file in place → build failed with `no non-test Go files in …/internal/rules`, the failure the plan expects.
- `gofmt -l .` (src/server) → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. All 20 packages pass, including the new `internal/rules`. The two flaky db query-plan tests (0011 case 45, 0017 case 3) passed, so no rerun was needed.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py … --ticket VEIN-073 --check` → exit 0, Check: PASS. AC-45: 19 tests pass. AC-46: 3 tests pass.
- Database: Postgres was already running on 127.0.0.1:55432. A query afterwards found no `vein_scratch_%` roles or databases.

**Plan deviations:** None. The three files match Task 1's code exactly. On the first try my own copy step dropped a tab from each line of the test file, and `gofmt` caught it. I copied the file again exactly as the plan has it, and `gofmt` was clean. No packages were added; `go.mod` and `go.sum` did not change. No existing or QA file was touched.

**Not done:** None. The quotas and the other rules belong to VEIN-074, and pending trades to Plan 8, as the ticket says.


## QA

Pending.

## Feedback

None yet.

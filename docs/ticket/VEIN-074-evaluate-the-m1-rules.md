---
id: VEIN-074
title: Evaluate the M1 rules
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 2)
acs: [AC-41, AC-42, AC-44, AC-45, AC-46]
deferred: []
depends_on: [VEIN-073]
status: qa
---

# VEIN-074 — Evaluate the M1 rules

## Goal

The pure function `rules.Evaluate` checks a trade on the taker's whole schedule after the trade, plus the holder's trade quota, and returns each rule's result with its limit and actual value, plus a report (`Outcome`, `CanRequest`, `CanApprove(override)`).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-41 | What each severity does to a report | Refusing request, pick and approval, and the icons → Plan 8 |
| AC-42 | Taker's whole schedule after the trade; holder's quota; rule, limit, actual | Loading from the database → VEIN-077; calling it → Plan 8 |
| AC-44 | Both default columns (Nursing, Medicine) | Stored and shown → VEIN-076, VEIN-078, VEIN-079 |
| AC-45 | Quotas by calendar month; trade quota from given counts | Counting pending trades → Plan 8 |
| AC-46 | Every rule at its exact limit | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Order: eligibility (package eligibility), cutoff and overlap, the taker's six checks, then the holder. A check fails only where the trade adds to it. Exactly at the cutoff fails.
- Size M. The full steps and verified code are in the plan, Task 2.

## Implementation

### Round 1

`rules.Evaluate` is in and both checks pass. The plan's Task 2 code and tests still work with VEIN-073's round-2 measure.go: no test's expected value had to change. I added one new error case and one small behaviour fix, both listed under deviations.

**Commits:** `2200b8c` VEIN-074 feat: evaluate a trade against the M1 rules (not pushed)

**Files:**
- /home/user/Vein/src/server/internal/rules/rules.go (new, the plan's code as written)
- /home/user/Vein/src/server/internal/rules/evaluate.go (new, the plan's code plus the deviations below)
- /home/user/Vein/src/server/internal/rules/evaluate_test.go (new, the plan's tests plus two test functions)

**Checks:**
- `pg_isready -h 127.0.0.1 -p 55432` → accepting connections (no restart needed)
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok. The known db query-plan flake (0011 case 45, 0017 case 3) did not appear in either of my two full runs.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-074 --check` → exit 0, Check: PASS. AC-41: 5 tests, AC-42: 12, AC-44: 5, AC-45: 290, AC-46: 32, all passing.
- Test first: before the code existed, the tests failed to build on the missing names (`undefined: rules.Shift`, `rules.Rule`, `rules.Setting`, ...). I then flipped each `<`/`<=`/`>`/`>=` in evaluate.go one at a time (7 flips), and a test failed for each.

**Does the plan's Task 2 still hold with the changed measure.go?** Yes. I ran the plan's tests alone against the plan's code as written, and all passed. No expected value differs. For each of the three changes:
- **Spans that end at or before their start are ignored:** every span in the plan's tests has time, so nothing changes.
- **`s` is measured whether or not the schedule holds it:** `Evaluate` already passes the schedule with the shift added. measure.go adds `s` again, but time two spans share counts once, so the "traded shift already in the schedule counts once" test still gives 480 minutes.
- **A nil zone counts days in UTC:** every test sets `Zone: bangkok`, so nothing changes.

**Plan deviations:**
1. The first change exposed two gaps in the plan's `Evaluate`, which I closed with tests in `TestAC42ShiftsWithNoTime`:
   - **Overlap:** the plan's check still counted an inverted schedule shift that sits inside the traded shift as an overlap, which disagrees with measure.go ignoring such spans. The overlap check now skips them. I confirmed the test fails without this fix.
   - **Inverted traded shift:** a traded shift that ends at or before its start would have passed every check, because rest, duty, window and days all return their "nothing" values. `Evaluate` now returns a new exported error, `ErrInvalidShift`. This adds an exported name the plan does not have.
2. Doc comments:
   - `Input.Zone` now says a nil zone counts days in UTC.
   - `Party.Schedule` now says 64 days, which is what D9 says; the plan's code said 63.
3. I added `TestAC45QuotasCountTheCalendarMonthOfTheShiftsDate`, because the ticket's AC-45 part (quotas by calendar month) was only tested under AC-46 names. It checks that double shifts from the month before do not count, that a shift dated the 31st counts in its own month, and that the trade quota is the given count plus this trade. It passed on its first run because the plan's code already behaves this way. I checked that it catches a mutation that removes the month filter.

**Not done:** Nothing in scope is left. QA's files and measure.go are untouched, and no packages were added (go.mod and go.sum unchanged).


## QA

Pending.

## Feedback

None yet.

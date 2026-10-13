---
id: VEIN-073
title: Measure a schedule
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 1)
acs: [AC-45, AC-46]
deferred: []
depends_on: [VEIN-072]
status: done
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


### Round 2

Blocking items 1–2 and ride-alongs 3–6 are fixed and committed (not pushed). All checks pass, and QA's file was not touched and still passes. Nothing is held: no fix conflicted with QA's assertions, so I wrote no held diff. One deviation on item 6, explained below.

**Commits:** `cd16839` VEIN-073 fix: ignore empty and inverted spans, always measure s, nil zone is UTC (with both trailers)

**Files:**
- /home/user/Vein/src/server/internal/rules/measure.go
- /home/user/Vein/src/server/internal/rules/measure_test.go

**Checks:**
- Test first: the new tests failed on the old code for the expected reasons. The nil zone panicked with `missing Location in call to Time.In`. Zero-length and inverted spans gave rest that should not exist, bridged two duties, and counted a day at noon. A missing `s` changed the results.
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok. Postgres was already up on 127.0.0.1:55432.
- `ac_coverage.py … --ticket VEIN-073 --check` → exit 0, Check: PASS. AC-45: 286 tests pass. AC-46: 14 tests pass.

**Feedback addressed:**
1. **Zero-length and inverted spans** → a new `valid(s)` check (End after Start). `sorted` drops invalid spans, so `merge`, `Duties` and `MostInWindow` never see them. `days` returns nothing for them. An invalid `s` measures as nothing: `RestAround` gives 0, false; `DutyAround`, `MostInWindow` and `DaysInARow` give 0.
   - Regression test: `TestAC45EmptyAndInvertedSpansAreIgnored`. It covers `Duties`, a zero-length span that would join two shifts, invented rest, window time, a day at noon or midnight, and an invalid `s`.
2. **`s` missing from the schedule** → a helper `with(schedule, s)` appends `s` to `slices.Clip(schedule)`, so the caller's slice is never changed. All four measures use it. Adding `s` twice changes nothing, because shared time counts once and days are a set. The unreachable fallback in `DutyAround` now returns 0.
   - Regression test: `TestAC45ShiftMissingFromTheScheduleIsMeasuredAsIfIncluded`, 4 schedules compared with and without `s`.
3. **Nil zone** → `DaysInARow` treats nil as UTC, and its doc comment says so. Test: `AC-45/a nil zone counts days in UTC`.
4. **Weak tests** →
   - The shorter-rest test now has sides that differ (7h after, and a mirror case of 6h before).
   - The Bangkok test uses shifts on the 10th and 11th in Bangkok but the 9th and 11th in UTC. It expects 2 in Bangkok and 1 in UTC.
   - New `TestAC45DaysAndRestAcrossDaylightSaving` (America/New_York, 2026-03-08 and 2026-11-01): a 23h day and a 25h day each count as one day, nights across each change, runs across each change, and rest across each change measured as 11h of elapsed time.
5. **`merge` doc comment** → now says spans that touch stay separate at a gap of zero. The operator is unchanged.
6. **Window edge** → `TestAC45WindowEdgeBeforeTheShift`. See the deviation below.

**Plan deviations:**
- **Item 6 as written can't be tested.** A prior shift ending 1ns after "168h before `s` starts" still shares no window with `s`. Windows are half-open with nanosecond precision, so no window can hold both that shift's last moment and `s`'s first one. The result is the same as for the exact edge.
  - What I test instead: the shift ending exactly 168h before `s` starts is left out; ending exactly 168h before `s` ends is left out; ending 1ns after that gives 8h+1ns.
- **Docs changed:** the doc comments that said "schedule holds s" now say `s` counts whether or not the schedule holds it.
- Exported signatures, plan code paths and packages are unchanged.

**Not done:** None. I left the non-blocking items alone as asked: the `time.Time` map keys and the float day count in `DaysInARow`, and rounding to whole minutes.

## QA

### Round 1

**Verdict:** PASS

I checked the code against the story's AC-45 and AC-46, against plan Task 1 and against the open-question defaults. The committed `doc.go`, `measure.go` and `measure_test.go` match the plan's Task 1 code byte for byte. The full suite passes, no test is skipped, and the coverage check passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0 (printed nothing)
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0 (all 20 packages ok)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-073 --check --list-tests` → exit 0
- Postgres was already up on 127.0.0.1:55432. A query afterwards found no `vein_scratch_%` roles or databases.

**Tests added:** all in `/home/user/Vein/src/server/internal/rules/vein073_qa_acceptance_test.go` (package `rules_test`, standard library only, no production file touched, nothing pushed), commit `d6b51d8` "VEIN-073 test: acceptance tests for AC-45, AC-46" with both trailers.
- `TestAC46QARestToTheMinuteAround11Hours`: rest of 11h00, 10h59 and 11h01, measured before and after the shift. Also: the shorter side wins (10h59 after against 11h00 before), rest across the new year (night of Dec 31 into Jan 1), and rest measured from the end of a joined duty, at 11h00 and 10h59.
- `TestAC45QAContinuousDutyAndOverlap`:
  - a gap of 59m59s joins two shifts; a gap of exactly 1h is rest; shifts that touch are one duty
  - a chain of 30-minute gaps is one duty, from first start to last end
  - overlapping shifts, a shift inside another, and the same shift twice each count their time once, in `DutyAround`, `Duties` and `MostInWindow`
  - rest after an overlap runs from the later end
- `TestAC45QARolling168HourWindowEdges`:
  - a shift ending exactly 168h after another's start shares a window with it (16h); one starting exactly 168h later does not (8h); one starting 167h later is clipped by 1h (9h)
  - the best window can end at the shift's end, start at an earlier shift's start, or end at a later shift's end while clipping the shift
  - a 200h shift measures 168h
  - a heavy week elsewhere does not count
  - each case is also checked against an independent reference
- `TestAC45QAConsecutiveDaysInBangkok`:
  - midnight: a shift ending exactly at 00:00 does not touch the next day but joins a shift the next morning; a shift starting at 00:00 counts on that day only; one ending at 00:01 touches the next day
  - night shifts: seven nights touch eight days
  - month and year edges: a night across Nov 30 to Dec 1, day shifts across the month end, a night across Dec 31 to Jan 1, day shifts across the new year, the leap day of 2028, and a 31-day run from Dec 15 to Jan 14
  - zone: spans built in UTC are counted on Bangkok dates (17:00 UTC is Bangkok midnight)
  - a run that does not touch the shift is ignored
- `TestAC45QAEmptyAndSingleShiftSchedules`: `Duties` of nil or empty returns none. A schedule of one day shift, one night shift or one 24h shift from midnight has no rest (`ok=false`), and its duty and window equal the shift's length; it counts 1, 2 and 1 days.
- `TestAC45QAUnsortedInput`: 20 shuffles give the same results from every measure, and the caller's slice is not reordered.
- `TestAC45QAMeasuresAgreeWithBruteForce`: 60 random unsorted, overlapping schedules (fixed seed), placed across the new year, with 3 shifts checked in each. Every measure (`Duties`, `DutyAround`, `RestAround`, `MostInWindow`, `DaysInARow`) is compared with its own brute-force calculation: every window start on a 5-minute grid, and Bangkok dates marked minute by minute.

| AC | Tests | Result |
|---|---|---|
| AC-45 | Developer: `TestAC45RestAndContinuousDuty`, `TestAC45AnySevenDaysIsEveryRolling168HourWindow`, `TestAC45ConsecutiveDaysCountCalendarDaysWithShiftTime`. QA: `TestAC45QAContinuousDutyAndOverlap`, `TestAC45QARolling168HourWindowEdges`, `TestAC45QAConsecutiveDaysInBangkok`, `TestAC45QAEmptyAndSingleShiftSchedules`, `TestAC45QAUnsortedInput`, `TestAC45QAMeasuresAgreeWithBruteForce` (259 named tests in total) | pass |
| AC-46 | Developer: `TestAC46RestIsMeasuredToTheMinute`. QA: `TestAC46QARestToTheMinuteAround11Hours` (14 named tests in total) | pass |

The script credits the quota and trade-quota parts of AC-45, and the pass/fail against an actual 11h limit in AC-46, to both VEIN-073 and VEIN-074. VEIN-073 itself only proves the measured values, as the ticket says; the comparison against limits belongs to Task 2 and VEIN-074.

**Blocking findings:** None.

**Not defined by the story, plan or defaults (reported, not required, not asserted):** I checked these with a throwaway test file, which I then deleted.
1. **Shift missing from the schedule.** The functions are documented "schedule holds s", and Task 2 is expected to add the shift. If it is missing, the functions disagree:
   - `RestAround` → 0, false
   - `DutyAround` → the shift's length
   - `MostInWindow` → 0
   - `DaysInARow` → 1
2. **Zero-length shift (Start == End):** `Duties` returns 1 duty, `DutyAround` 0, `MostInWindow` 0, `DaysInARow` 1.
3. **End before Start:** `DutyAround` returns a negative length (-8h), `MostInWindow` 0, `DaysInARow` 1. Nothing rejects such a span.
4. **Precision:** results are exact durations with no rounding to the minute (a gap of 1h minus 1ns still joins two shifts). AC-46's "to the minute" comparison is left to the caller, whose limits are stored in whole minutes (plan D7).

**Regressions:** None.
**Coverage check:** `Check: PASS` (Summary: pass 2, partial 0, fail 0, skipped 0, missing 0)
**Line coverage (reported, not a gate):**

| Package | Coverage |
|---|---|
| internal/rules | 96.1% |
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 87.6% |
| line | 81.8% |
| names | 100% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 79.2% |
| roster | 90.0% |
| rosterimport | 90.1% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100% |
| testdb | 74.8% |
| track | 95.2% |


## Feedback

### Round 1

QA: PASS. Code review: `code-improver` over bdaf77c..547cf0c (notes kept outside the repo). Triage by the orchestrator:

**Blocking** (correctness, with a realistic path; QA's undefined-outcome probes 2 and 3 confirm 1):
1. `measure.go` `sorted`/`merge`/`days`: zero-length and inverted spans are measured. An inverted span gives a negative duty and overstated rest; a zero-length span counts as a day at noon but not at midnight, can bridge two shifts into one duty, and makes a phantom rest. Every rule built on these in VEIN-074 would then pass when it should fail. Fix: drop spans whose End is not after Start before measuring; an invalid `s` itself measures as nothing (no duty, no rest, no days).
2. `RestAround`, `DutyAround`, `MostInWindow`, `DaysInARow`: when `s` is not in the schedule they disagree silently (QA probe 1: no rest, the shift's own length, 0, 1), and a missed append in VEIN-074 would read as a pass. Fix: measure on the schedule with `s` added (idempotent, since overlapping time already counts once), so the result does not depend on the caller remembering.

**Ride-along:**
3. `DaysInARow`: a nil location panics. Fix: treat nil as UTC and say so in the doc comment.
4. `measure_test.go`: "the shorter rest of the two sides counts" has equal sides; make them differ (and add the mirror case). "The days are Bangkok's, not UTC's" also passes in UTC; use a shift that lands on different dates in the two zones, and add a DST-zone case (America/New_York around 2026-03-08 and 2026-11-01).
5. `merge`'s doc comment: with a gap of zero, touching spans stay separate (the code uses `<`); correct the comment, not the operator.
6. `measure_test.go`: a prior shift ending exactly 168h before `s` starts is excluded, and 1ns later is included.

**Non-blocking** (recorded): `DaysInARow` keys its map on `time.Time` and converts a float day count; correct today because every key is built in UTC. Results are exact durations; AC-46's whole-minute comparison is the caller's (QA observation 4).

### Round 2

Verified by the orchestrator on cd16839: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` every package ok (QA's file unedited and passing), and the coverage check for VEIN-073 passes (AC-45 and AC-46 pass). Checked that the plan's Task 2 `checks` passes the schedule after the trade, which already holds `s`, so measuring with `s` added changes nothing there. Blocking items 1 and 2 and ride-alongs 3 to 6 are fixed (item 6 tested at the edge that exists, as the developer explains). No blocking items remain.

---
id: VEIN-074
title: Evaluate the M1 rules
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 2)
acs: [AC-41, AC-42, AC-44, AC-45, AC-46]
deferred: []
depends_on: [VEIN-073]
status: done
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


### Round 2

I committed fixes 1, 2, 4 and 5 and all four ride-alongs. Fix 3 (Days) is written and tested, but I left it uncommitted: it contradicts one of QA's assertions. The committed HEAD passes every check.

**Commits:** `cb1b0e1` VEIN-074 fix: reject invalid settings and input, judge rest and duty only where the trade adds, count quotas by Start (not pushed)

**Files:**
- /home/user/Vein/src/server/internal/rules/evaluate.go
- /home/user/Vein/src/server/internal/rules/evaluate_test.go
- /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein074_held.diff (fix 3, held)

**Checks** (run on the tree that became `cb1b0e1`, from src/server):
- `pg_isready -h 127.0.0.1 -p 55432` → accepting connections
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok
- Test first: the new tests did not build until the two new errors existed. Once they did, each new test failed for the reason expected (wrong result, or no error) before its fix, and passes after it.
- With fix 3 in the working tree: `go test ./internal/rules/` → FAIL, only on QA's `TestAC42QAFailsOnlyWhereTheTradeAdds/AC-42/setup:_the_schedule_really_breaks_the_rules_where_it_is` (Days passes with Actual 9; QA wants a failure).

**Feedback addressed:**
1. **Invalid severity** → a new helper `setting()` runs where the missing-setting check was, for every taker check and for the holder's TradeQuota. It returns the new `ErrInvalidSetting` for an empty or unknown severity, and also for a negative or overflowing limit on a check that is not Off. Test: `TestAC41AnInvalidSeverityIsAnError`, with the severities `""`, `"maybe"` and `"Block"`.
2. **Rest** → `restAdded` judges each side of the duty that holds S. A side counts only when its gap is new, or shorter than the gap was without S. A failure needs a counted side under the limit. Actual is the shortest counted gap, or the shortest gap when no side counts. Test: `TestAC42RestCountsOnlyTheGapsTheTradeShortens` (4 cases).
3. **Days** → held. See Not done.
4. **Duty** → `dutyAdded` fails only when the duty that holds S is over the limit and is new, or longer than every duty it takes in from before S. Test: `TestAC42DutyFailsOnlyWhenTheTradeLengthensIt`, covering a shift inside a duty, one that lengthens it, and one that joins two duties.
5. **Quota month** → the type quota now takes each shift's day and month from its Start in the org zone, with a nil zone meaning UTC. Test: `TestAC45TheQuotaMonthComesFromTheStartInTheZone`, which includes a UTC-versus-Bangkok month edge.
- **Ride-alongs:**
  - A zero Now, a negative CutoffHours or an overflowing CutoffHours returns the new `ErrInvalidInput` (`TestAC42InvalidInputIsAnError`).
  - A traded shift with no ID now removes only identical shifts from the schedule, not every shift with no ID (`TestAC42AShiftWithNoIDDropsOnlyItself`).
  - typeQuotas skips shifts with no time (a subtest in the AC-45 test above).
  - The Party.Schedule comment now says published shifts only, with Plan 8 adding approved and pending trades (D9).

**Plan deviations:**
- I removed `Shift.Date`. Nothing outside the rules package uses it, so the quotas can only read Start and there is one source for every shift. The test helper `shift` in evaluate_test.go no longer sets it. QA's file is untouched.
- Two new exported errors: `ErrInvalidSetting` and `ErrInvalidInput`.
- measure.go is unchanged. The new with-and-without-S logic lives in evaluate.go, so `RestAround` and `DutyAround` keep VEIN-073's behaviour.

**Not done:**
- **Fix 3 (Days) is held, uncommitted, in the working tree and in vein074_held.diff.** It adds `newDay()`, so Days passes when every day of S was already worked, plus the test `TestAC42DaysPassWhenTheTradeAddsNoDay`. It contradicts QA's setup subtest in `TestAC42QAFailsOnlyWhereTheTradeAdds`. That subtest places a shift on day 5 at 16:30–19:00, inside a 9-day run, where day 5 is already worked. QA expects Days to fail there, but default 6 as the finding states it says Days must pass. So round 1's note that fixes 2–4 agree with that QA test is wrong for Days; fixes 2 and 4 do agree. Either QA's subtest has to drop or change its Days expectation, or the finding has to be withdrawn. Until then, the working tree fails that one QA subtest and HEAD is green.
- Nothing else is left. No packages were added, and nothing was pushed.

**Orchestrator note:** the held Days fix matched vein074_held.diff exactly and was committed as 666aed0, after QA changed its setup subtest in e676bcd.

## QA

### Round 1

**Verdict:** PASS

The full suite passes, nothing is skipped, and the coverage check passes. I found no blocking defects in the ticket's part of AC-41, AC-42, AC-44, AC-45 and AC-46.

**Commands:**
- `pg_isready -h 127.0.0.1 -p 55432` → accepting connections (no start needed)
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 20 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-074 --check` → exit 0. I did not re-run vitest; `vitest.json` is the file already on disk, written Oct 10 02:53.

**Tests added:** commit `693645a`, not pushed. File: `/home/user/Vein/src/server/internal/rules/vein074_qa_acceptance_test.go`. It adds 118 subtests, all passing, in these functions:
- `TestAC41QAEachSeverityOnEveryCheck`
- `TestAC41QAMixedSeverities`
- `TestAC42QAOrderAndEveryResultsRuleLimitAndActual`
- `TestAC46QAEveryRuleAtItsDefaultLimitInBothColumns`
- `TestAC45QAContinuousDutyGapThroughEvaluate`
- `TestAC42QAFailsOnlyWhereTheTradeAdds`
- `TestAC46QACutoffAtExactly24Hours`
- `TestAC42QAHolderGetsOnlyTheTradeQuota`
- `TestAC45QADoubleShiftsByCalendarMonth`

| AC | Tests | Result |
|---|---|---|
| AC-41 | `TestAC41QAEachSeverityOnEveryCheck/AC-41/<rule> at <severity>` (6 checks × Block, Override, Warn, Off); `TestAC41QAMixedSeverities/*`: Block+Override gives Block, Override+Warn gives Override, Warn only gives Warn; a holder's Block trade quota blocks; cutoff, overlap and eligibility are Block even with every check set to Warn; all passing gives Pass. Plus the developer's `TestAC41Severities` | pass |
| AC-42 | `TestAC42QAOrderAndEveryResultsRuleLimitAndActual/*`: the full result list in order, with each result's rule, side, severity, passed, measure, limit, actual and detail. `TestAC42QAFailsOnlyWhereTheTradeAdds/*` (default 6). `TestAC42QAHolderGetsOnlyTheTradeQuota/*` (default 4). Plus the developer's tests | pass |
| AC-44 | `TestAC46QAEveryRuleAtItsDefaultLimitInBothColumns/AC-46/{nursing,medicine}/*` checks each default limit and severity in both columns. Plus the developer's `TestAC44TheDefaultsOfANewOrganisation` | pass |
| AC-45 | `TestAC45QADoubleShiftsByCalendarMonth/*` (default 2). `TestAC45QAContinuousDutyGapThroughEvaluate/*`: a 59-minute gap joins two shifts into one duty, a 60-minute gap does not. Plus the developer's tests and VEIN-073's | pass |
| AC-46 | `TestAC46QAEveryRuleAtItsDefaultLimitInBothColumns/*`. `TestAC46QACutoffAtExactly24Hours/AC-46/{nursing,medicine}/*` (default 5). Plus the developer's `TestAC46EveryRuleAtItsExactLimit` | pass |

**What the tests showed:**
- **Severities:**

  | Severity | Outcome | CanRequest | CanApprove(false) | CanApprove(true) |
  |---|---|---|---|---|
  | Block | block | false | false | false |
  | Override | override | true | false | true |
  | Warn | warn | true | true | true |
  | Off | no result, pass | true | true | true |

  The story names no other severity. Eligibility, cutoff and overlap are always Block.
- **Order:** eligibility (one passing result, or one per failing check per membership), then cutoff, then overlap, then rest, duty, week, days, type quota, the taker's trade quota, and last the holder's trade quota. The other checks still run when eligibility fails.
- **Exact limits, both columns, at the limit and one minute or one count either side:**
  - Nursing: rest 660 min, duty 720, week 3600, days 7.
  - Medicine: rest 480 min, duty 1440, week 4800, days 7.
  - Both columns: ชบ 2, trade quota 4.
  - Minimums pass at the limit and fail at one below; maximums pass at the limit and fail at one above. Each result's Limit and Actual are as expected, and each severity matches AC-44.
- **Cutoff (default 5):** 24h01 left passes; 24h00, 23h59 and 0 left fail. The limit is "1440" minutes at Block, in both columns.
- **Fails only where the trade adds (default 6):** a schedule that already breaks rest, duty, the 7-day maximum, days in a row and the ชบ quota does not fail a trade far from those breaks. The same schedule does fail a trade that joins the bad stretch; for example, lengthening a 9-day run gives a failure at 10.
- **Holder (default 4):** a holder whose schedule breaks every rule, with all settings at Block, gets exactly one result, the trade quota. It is their given count plus one: 3 and 4 pass, 5 fails. With the holder's trade quota Off there is no holder result. A holder whose settings hold only a trade quota is not an error.
- **ชบ by calendar month (default 2):** double shifts in the month before or after do not count. A traded ช that completes a double counts. Two ช shifts on one day are not a double. A day with ช, บ and a second ช counts once.

**What happens where the story and defaults are silent:**
- **Rest with no other duty:** the result passes with `Actual == ""`, as the code's own comment says.
- **Shift code in no quota line:** a traded shift whose code is in no line (for example ด) gives no TypeQuota result at all, not a passing one.

**Not provable at this layer: draft shifts (default 7, D9).** `rules.Shift` has no status, so `Evaluate` counts every shift it is given and cannot exclude drafts. The VEIN-077 ticket owns this ("published shifts only ... draft shifts do not count"), so the default is untested until VEIN-077.

**Observation (not blocking):** the doc comment on `Party.Schedule` in `/home/user/Vein/src/server/internal/rules/evaluate.go` says the taker's shifts are "approved and pending". D9 says "Published shifts only ... Plan 8 adds approved and pending trades." The comment likely conflates shifts with trades; please clarify it.

**Blocking findings:** None.

**Regressions:** None.

**Coverage check:** `Check: PASS`. Per AC: AC-41 40 pass, AC-42 31 pass, AC-44 5 pass, AC-45 299 pass, AC-46 78 pass. Summary: 5 pass, 0 partial, 0 skipped, 0 missing. AC-44's count is only 5 because my two-column tests are named AC-46; they also check AC-44's defaults.

**Line coverage** (reported, not a gate):

| Package | Coverage |
|---|---|
| rules | 96.6% |
| eligibility | 96.1% |
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| httpapi | 87.6% |
| line | 81.8% |
| names | 100.0% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 79.2% |
| roster | 90.0% |
| rosterimport | 90.1% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.8% |
| track | 95.2% |


## Feedback

### Round 1

QA verdict: PASS (693645a, 118 subtests). Code review: 8 findings. Five block, because each one lets a breach through or fails a trade the decided defaults say must pass.

**Blocking**
1. An empty or unknown severity makes a failing check pass silently (`evaluate.go`, `rules.go`). Return an error for an invalid severity next to `ErrMissingSetting`, for the holder's TradeQuota too.
2. Rest fails on a breach the trade did not cause when S merges into a neighbouring duty. Judge each side with and without S, and count a side only when its gap is new or shorter. This is default 6.
3. Days fails when S adds no new working day. Pass when every day of S was already worked without S. This is default 6.
4. Duty fails when S fills a gap inside an existing duty without lengthening it. Fail only when the duty holding S is longer than it was without S, or is new. This is default 6.
5. The type-quota month comes from an unchecked `Date` string. Take the month from `Start` in the org zone, so there is one source for every shift.

**Ride-along**
6. Guard a negative CutoffHours, a zero Now and duration overflow.
7. `without(schedule, "")` drops every shift with an empty ID. Match by identity or reject an empty ID.
8. typeQuotas counts invalid spans. Skip them, as the overlap check does.
9. Clarify the `Party.Schedule` doc comment: published shifts only; Plan 8 adds approved and pending trades (D9).

**Non-blocking, recorded**
- Draft shifts (default 7) can only be proven in VEIN-077, which owns it.
- A shift code in no quota line gives no TypeQuota result. That matches the story, so it stays.

Fixes 2–4 only make a check pass where the trade adds nothing, so they agree with QA's `TestAC42QAFailsOnlyWhereTheTradeAdds`.

### Round 2 verification

- Commits: cb1b0e1 (fixes 1, 2, 4, 5 and the ride-alongs), e676bcd (QA's Days setup subtest), 666aed0 (fix 3, Days).
- Fix 3 conflicted with QA's setup subtest, which expected Days to fail for a trade on a day already worked. That subtest now leaves Days out. The next subtest still proves a Days failure at 10 for a trade that lengthens the run. The reading of default 6 is recorded in docs/raw/2026-10-10-plan-7-open-questions-defaults.md.
- `gofmt -l .`: printed nothing. `go vet ./...`: passed. `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...`: all 20 packages ok.
- Coverage `--ticket VEIN-074 --check`: pass 5, Check: PASS. No scratch roles or databases were left behind.
- Every blocking item is resolved, so the ticket is done in round 2.

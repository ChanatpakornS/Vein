---
id: VEIN-077
title: Check a trade on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 5)
acs: [AC-42, AC-43]
deferred: []
depends_on: [VEIN-076]
status: done
---

# VEIN-077 — Check a trade on PostgreSQL

## Goal

`rules.Check(ctx, tx, Request)` checks one trade from the database: the taker's published schedule in every unit and both parties' resolved settings. This is the seam Plan 8 calls.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-42 | Runs on the published schedule across units | Browse, request, pick and approve calls; pending trades → Plan 8 |
| AC-43 | Lock and stricter value applied to a trade | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `roster/schedule.go` adds `GetScheduled` and `ScheduleOf` (published shifts only); `Lookaround` 64 days; trade counts come from the caller; a taker who holds the shift gets ErrOwnShift; draft shifts do not count.
- Size M. The full steps and verified code are in the plan, Task 5.

## Implementation

### Round 1

VEIN-077 is in one commit and all checks pass. `rules.Check(ctx, tx, Request)` now reads the trade from PostgreSQL and passes it to `Evaluate`, adapted to the current rules API.

**Commits:** `825ff52` VEIN-077 feat: check a trade against the published schedule

**Files:**
- /home/user/Vein/src/server/internal/roster/schedule.go (new: `Scheduled`, `GetScheduled`, `ScheduleOf`)
- /home/user/Vein/src/server/internal/rules/check.go (new: `Lookaround` of 64 days, `ErrOwnShift`, `Request`, `Check`, `party`, `shiftOf`)
- /home/user/Vein/src/server/internal/rules/check_test.go (new: `TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule`, whose subtests are named AC-42/... and AC-43/..., and `TestAC58ACheckFindsNoOtherOrganisationsShiftOrPerson`)

**Checks:**
- Test first: `go test ./internal/rules` failed to build with `undefined: rules.Request` and `undefined: rules.Check`, as expected. Once written, the new tests pass (2 functions, 10 subtests).
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok
- Leftover check (psql as vein at 127.0.0.1:55432): no `vein_scratch_%` databases or roles left.

**Plan deviations:**
1. **No `Shift.Date`.** `rules.Shift` no longer has `Date`, so `check.go` drops `Date: s.Date` from the plan's code. A new helper, `shiftOf`, builds the rules shift from a `roster.Scheduled` for both the traded shift and the taker's schedule, without repeating the field list. The quotas take the day and month from `Start` in the org zone, which `Check` passes as `Input.Zone`. The `Request.TakerTrades`/`HolderTrades` comment now says "the calendar month the shift starts in, in the organisation's zone" instead of "of the shift's date".
2. **Doc comments only.** `Check`'s doc comment lists the errors it passes on, wrapped:
   - `ErrUnknownProfile` and `ErrInvalidSetting` from `Resolve`
   - `ErrInvalidInput` (zero Now) and `ErrInvalidSetting` from `Evaluate`
   - It also says `Check` only reads and takes no lock; locking stays in `Set` and `Clear`, which take `org.LockOrg` themselves.
   - It also says each check fails only where the trade adds to it. That is default 6 read per check, which `Evaluate` already does, so `Check` adds no logic for it.
   - `GetScheduled` and `ScheduleOf` document the `db.ErrNotFound` cases, including a non-UUID ID.
3. **Tests.** The test file is the plan's Step 1 code as written. It also has an AC-58 test, which the ticket's AC list (AC-42, AC-43) does not name. I kept it because the plan includes it.

**Not done:**
- The Check path never reads whether the taker is active. The plan does not include it either, so I left it for the trading flow (Plan 8) to decide.
- No test covers a vacancy, a shift with no holder, so no holder result. The plan has none, and the roster helpers the fixture uses always create a held shift.
- Nothing pushed.


### Round 2

All six Round 1 items are fixed in one commit, and every check passes. None of the fixes conflicts with QA's tests. `vein077_qa_acceptance_test.go` is unchanged, so nothing was held back and there is no held diff.

**Commits:** `c457511` VEIN-077 fix: validate the taker and Now first, and never call a vacancy the taker's own shift

**Files:**
- /home/user/Vein/src/server/internal/rules/check.go
- /home/user/Vein/src/server/internal/rules/check_test.go

**Checks** (run this round from `src/server`, against Postgres at 127.0.0.1:55432):
- Tests first: the new vacancy tests failed for the expected reasons. A vacancy with an empty taker returned `the person already holds the shift`. A zero Now with an unknown shift returned `not found` instead of `ErrInvalidInput`. Both pass after the fix.
- I checked that the two new pin tests can fail. With `Lookaround` set to 30 days, the 60-day test failed (Actual 61, want 121). With `Zone` forced to UTC, the midnight test failed on both days in a row (2, want 3) and the type quota (passed at 1). I restored both changes before running the full checks.
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok
- Leftover check (psql as `vein`, `vein_scratch_%` in `pg_database` and `pg_roles`) → exit 0, no rows

**Feedback addressed:**
1. **A vacancy with an empty taker returned `ErrOwnShift`.** `Check` now returns `ErrInvalidInput` for a zero Now and an error wrapping `db.ErrNotFound` for an empty or non-UUID `TakerID`, before any query. The own-shift test runs only when the shift has a holder (`s.HolderID != ""`). `rules` now imports `db`. New test `TestAC42ACheckOfAVacancyAndOfAMalformedRequest`:
   - a vacancy (`holder_id` set to NULL by the new `vacate` test helper) with `HolderTrades: 99` gives no Holder result and passes;
   - a vacancy with an empty `TakerID` gives `db.ErrNotFound`, not `ErrOwnShift`;
   - a non-UUID `TakerID` gives `db.ErrNotFound`;
   - a zero Now with an unknown shift gives `ErrInvalidInput`, which shows the Now check runs before the shift is read.
2. **A person with no home unit.** The schema forbids it, so I added no guard and wrote down why in `party`'s doc comment:
   - Migration 0004's deferred constraint trigger `persons_home_required` refuses, at commit, a person added without a home membership, and any membership change or delete that leaves one without.
   - `memberships_unit_fk` has no `ON DELETE`, so a unit with members cannot be deleted.
   - One gap is left: because the trigger is deferred, a transaction that removes a home membership and then calls `Check` before committing would still hit the old "unknown unit" error.
3. **Activity check.** The `Check` doc comment now says it does not read whether either party is active, and that trading (Plan 8) refuses the trade.
4. **`Lookaround` and time-zone pins.**
   - `TestAC42TheScheduleReachesSixtyDaysEitherSide`: Cat works every day from 11 September to 9 November and from 11 November to 9 January, all published. Days in a row must be 121. The new `addRun` helper builds these runs.
   - `TestAC42AShiftAfterMidnightCountsOnItsDayInTheOrganisationsZone`: the traded shift is a new 01:00 type "ร" on 1 December in Bangkok (18:00 on 30 November UTC). Days in a row must be 3, using Bangkok days. A type quota of ร at most 1, set at Surgery, must fail at 2, using the Bangkok month.
5. **Discarded errors.** All five `r, _ := f.check(...)` in `check_test.go` now fail the test on the error.
6. **Time zone.** No code changes `orgs.time_zone` after creation: `org.Insert` takes the column default, and `org.UpdateSettings` writes only the cutoff and the language. `shiftOf`'s doc comment now records this, why `Start` in the zone is used rather than `shift_date`, and that a feature making the zone editable must decide which one is authoritative. The database itself does not stop the zone being changed: `vein_app` has table-level UPDATE on `orgs` and nothing blocks the column.

**Plan deviations:**
- `rules` now imports `db` to validate `TakerID`.
- The `Check` doc comment no longer lists `ErrInvalidInput` among `Evaluate`'s errors, because `Check` now catches a zero Now itself.

**Not done:**
- No guard for the deferred home-unit gap described under item 2. The ticket asked for a guard only if the schema allows a person with no home unit, and it does not at commit.
- Nothing pushed, and no packages added.

## QA

### Round 1

**Verdict:** PASS

Both ACs pass. The full suite passes with no skipped tests, and the coverage check passes. Default 7 (draft shifts do not count) is now proven at the `rules.Check` layer, which VEIN-074's QA could not do.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0 (printed nothing)
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0 (all 20 packages ok)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-077 --check --list-tests` → exit 0
- Leftover check as `vein` at 127.0.0.1:55432, looking for `vein_scratch_%` databases and roles → none found

**Tests added:** in `/home/user/Vein/src/server/internal/rules/vein077_qa_acceptance_test.go`, commit `fbb515d`:
- `TestAC42QATakersScheduleSpansEveryUnit`
- `TestAC42QADraftShiftsDoNotCount`
- `TestAC42QAResultsAndQuotas`
- `TestAC43QAHolderSettingsTakeTheStricterUnit`

| AC | Tests | Result |
|---|---|---|
| AC-42 | Developer's tests: `TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule/AC-42/*` (7 subtests: pass with an empty schedule, Draft 1 Dec not counted, home-unit shift breaks rest, holder trade quota, cutoff, a Draft's shift is not found, ErrOwnShift) | pass |
| AC-42 | `TestAC42QATakersScheduleSpansEveryUnit/AC-42/a published shift in a secondary unit overlaps the trade` (a unit outside the shift's branch is counted) | pass |
| AC-42 (default 7) | `TestAC42QADraftShiftsDoNotCount/AC-42/*` (4 subtests: a Draft shift at the same time is no overlap; a Draft night ending an hour before does not break rest; Drafts add no days or duty; the outcome is Pass) | pass |
| AC-42 | `TestAC42QAResultsAndQuotas/AC-42/*` (every result has a rule, a limit and an actual value; the holder gets only the trade quota, per default 4, at 4 of 4; the taker's trade quota passes at 4 and fails at 5 with Override) | pass |
| AC-43 | Developer's tests: `TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule/AC-43/*` (3 subtests: home unit's stricter default, per-part stricter value, department lock) | pass |
| AC-43 | `TestAC43QAHolderSettingsTakeTheStricterUnit/AC-43/*` (taker gets the lower quota of their home unit; holder at home in the shift's unit gets that unit's quota) | pass |

**Regressions:** None

**Coverage check:** `Check: PASS` (AC-42: 72 pass, AC-43: 243 pass; skipped 0, fail 0)

**Line coverage:** (reported, not a gate)

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 87.6% |
| line | 81.8% |
| names | 100.0% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 79.2% |
| roster | 84.5% |
| rosterimport | 90.1% |
| rules | 94.2% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.8% |
| track | 95.2% |

`roster/schedule.go` has no tests in its own package. It is only exercised through `rules`, so the roster figure does not include it.

**Not blocking, for the orchestrator:**
- The developer's "Not done" items are still untested: no test covers a vacancy (a shift with no holder), and Check never reads whether the taker is active. The plan leaves both to Plan 8, and AC-42/AC-43 do not require them here.
- In the developer's fixture, Cat (home Ward 5B) passes eligibility for a Ward 5A shift. That belongs to AC-22, outside this ticket, so I did not test it.

Nothing pushed, no packages added, no production files edited.


## Feedback

### Round 1

QA verdict: PASS (fbb515d). Default 7 is proven at the `Check` layer. The code review raised 7 findings. Two are blocking, because they misreport the seam that Plan 8 calls.

**Blocking**
1. A vacancy with an empty `TakerID` returns `ErrOwnShift`. Validate `TakerID` and `Now` before any query, and run the own-shift test only when the shift has a holder. Add a test for a vacancy (`holder_id` NULL) that expects no Holder result, plus the empty-taker case.
2. A person with no home unit gets an opaque "unknown unit" error. If the schema allows it, add an explicit guard that returns a clear error. If the schema forbids it, record why no guard is needed.

**Ride-along**
3. The `Check` doc comment states that the caller checks whether each party is active. Plan 8 owns that guard.
4. Add a test that pins `Lookaround`: a published shift about 60 days away still counts. Add a test for a shift near midnight UTC, whose Bangkok day and month are the ones used.
5. In check_test.go, fail on the error instead of discarding it with `r, _ :=`.
6. Check whether an org's time zone can change after rosters exist. Then document the choice of `Start` in the zone over `shift_date`.

**Non-blocking, recorded**
- Eligibility of a secondary-unit taker belongs to AC-22, and QA left it out of scope.

### Round 2 verification

- Commit c457511 fixes both blocking items and all four ride-alongs. QA's file is unchanged since fbb515d.
- `gofmt -l .` printed nothing. `go vet ./...` was clean. `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 20 packages. No scratch roles or databases were left.
- Coverage `--ticket VEIN-077 --check`: pass 2, Check: PASS.
- Recorded for Plan 8: `Check` does not read whether a party is active. A home membership that is removed earlier in the same uncommitted transaction still gives "unknown unit". The org time zone is fixed only in code, not by the database.
- Done in round 2.

---
id: VEIN-077
title: Check a trade on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 5)
acs: [AC-42, AC-43]
deferred: []
depends_on: [VEIN-076]
status: qa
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


## QA

Pending.

## Feedback

None yet.

---
id: VEIN-084
title: Check trades with pending trades and counts
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 3)
acs: [AC-42, AC-45, AC-59]
deferred: []
depends_on: [VEIN-083]
status: qa
---

# VEIN-084 — Check trades with pending trades and counts

## Goal

Plan 7 left trading to count trades (its D9 and D14). This task counts them and makes many checks cheap.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-42 | Task 3 of plan 8 | Open for me → Task 12 |
| AC-45 | Task 3 of plan 8 | Open for me → Task 12 |
| AC-59 | Task 3 of plan 8 | Open for me → Task 12 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 3.

- **`rules.Checker`** reads once what checks share: the unit tree, the
  zone and the cutoff, each person, each track's rules, each shift, and
  each taker's published schedule, read with a month's margin so the
  checks of neighbouring days find it read (AC-59). `rules.Check` is now a
  `Checker` of its own, so Plan 7's callers do not change.
- **`rules.Request.Adds`** are shifts the taker is taking in trades still
  pending; they join the taker's schedule as if held (D5).
- **`trade.Trades`** counts a person's trades in a range, approved or
  pending, given or taken, other than one listing; vacancies and
  reassignments are not trades (D7). **`trade.PendingTakes`** lists the
  shifts of listings whose picked request is the person's.
- **`checker`** (unexported) fills `TakerTrades`, `HolderTrades` and
  `Adds` for an action's check, for the shift's month.

## Implementation

### Round 1

VEIN-084 is implemented as plan 8 Task 3 sets it out, with no changes, and committed. All checks pass.

**Commits:** `efe6527` VEIN-084 feat: check trades with pending trades and counts

**Files:**
- /home/user/Vein/src/server/internal/rules/check.go (modified)
- /home/user/Vein/src/server/internal/rules/checker_test.go (new)
- /home/user/Vein/src/server/internal/trade/check.go (new)
- /home/user/Vein/src/server/internal/trade/check_test.go (new)
- /home/user/Vein/src/server/internal/trade/export_test.go (new)

**What changed:**
- In `rules`: added `Checker`, `NewChecker`, `Preload`, `Tree`, `Zone` and `CutoffHours`, plus `Request.Adds`. `rules.Check` now runs its own `Checker`, so Plan 7's callers and tests did not change.
- In `trade`: added `Trades`, `PendingTakes` and the unexported `checker` / `newChecker`.

**Test-first:**
- Before the code existed, `go vet ./internal/rules ./internal/trade` failed for the reasons the plan expects: `with.Adds undefined` and `undefined: newChecker`.
- After the code, each new test passed:
  - `TestAC42PendingTradesCountInTheTakersSchedule` (3 subtests)
  - `TestAC59ACheckerReadsWhatChecksShareOnce`
  - `TestAC45TradesAreCountedGivenAndTaken` (7 subtests)
  - `TestAC42AnActionsCheckCountsTradesAndPendingTakes`

**Checks** (from `src/server`, against Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- A count of `vein_scratch_%` roles and databases in `pg_roles` / `pg_database` → 0 roles, 0 databases
- No web files changed, so I did not run the web checks.

**Plan deviations:** None.
- The plan's `rules/check.go` diff, written against 9c073d7, applied cleanly to the current file with `git apply`.
- VEIN-082's `trade.ErrUnknownKind` and VEIN-083's `Route` / `route` split are in `trade/state.go` and `trade/route.go`, which this task does not touch, so nothing needed adapting.
- The fixtures the tests use (`newTrading`, `addRun`, `newFixture`, `shift`, `in`, `at`, `bangkok`) and the identifiers the code calls (`roster.MonthAt`, `roster.GetShift`, `trade.KindVacancy`, `trade.Pending`) all exist as the plan assumes.
- Decided default 1 (D7) is applied: vacancies and reassignments are not counted as trades.

**Not done:** Nothing within the ticket's scope. The unexported `trade.newChecker` and `checker` are used only by the tests' `CheckFor` for now. The later Plan 8 tasks, from Task 4 on, call them from the actions, as the plan intends.


## QA

Pending.

## Feedback

None yet.

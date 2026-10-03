---
id: VEIN-003
title: Add structural eligibility
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 3)
acs: [AC-03, AC-22, AC-23, AC-24]
deferred: [AC-03, AC-22]
depends_on: [VEIN-002]
status: done
---

# VEIN-003 — Add structural eligibility

## Goal

`eligibility.Evaluate` applies AC-22 checks 1–3, evaluates each membership on its own (AC-23), reports every failure with its limit and actual value, and passes all 8 AC-24 scenarios in memory.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-03 | Ranks compare only within the same track | VEIN-008 and VEIN-009 (stored); Plan 3 (admin UI) |
| AC-22 | Checks 1–3 (boundary, level, track and rank), each failure with limit and actual value | Plan 7 (check 4, the rule checks) |
| AC-23 | Each membership is evaluated on its own; any membership that allows is enough | — |
| AC-24 | All 8 reference scenarios, in memory | — |

## Design notes

`scenarios_test.go` is shared with VEIN-010. Plan 7 adds check 4 to the same `Result`. Failures carry IDs, not names; showing them to staff is AC-25 (Plan 8).

## Implementation

### Round 1

- **Commits:** `3d9e7f3` VEIN-003 feat(eligibility): add structural eligibility checks with AC-24 scenarios
- **Files:** `internal/eligibility/eligibility.go`, `eligibility_test.go`, `scenarios_test.go` (the AC-24 fixture, shared with VEIN-010)
- **Checks:** failing test first (`no non-test Go files`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (eligibility 96.1%); coverage script PASS
- **Plan deviations** (each driven by a test that failed first):
  1. Every membership is looked up; failures are reported only when no membership reaches. The plan's loop stopped at the first reaching membership, so an unknown unit after it went unnoticed and the result depended on list order.
  2. A unit listed twice is evaluated once.
  3. New guards: `ErrNoTrack` for a blank track on either side; `ErrInvalidRank` with `LowestRankLevel = 1` for a rank level below 1 (Task 8 ranks start at 1). On any error, `Evaluate` returns the zero `Result`.
  4. VEIN-002's tree changes needed nothing here.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 before and after the added tests; 0 skipped; `go test -race -count=10 ./internal/eligibility/` exit 0; coverage script exit 0
- **Tests added:** `eligibility_acceptance_test.go`, commit `7124027`: AC-24 rows with the story's reasons, check 2 compares depth from the root (a shallower unit in another branch fails), check 1 uses the nearest boundary, every failing check reported together, ranks compare only within one track, memberships never combine.

| AC | Tests | Result |
|---|---|---|
| AC-03 (part) | `TestAC03RanksCompareOnlyWithinOneTrack/*`, `TestAC22EvaluateReportsEachFailure/AC-03/*`, `TestAC23AnyMembershipThatReachesIsEnough/AC-03/*` | pass |
| AC-22 checks 1–3, limit and actual | `TestAC22Check1UsesTheNearestBoundary/*`, `TestAC22Check2ComparesDepthFromTheRoot/*`, `TestAC22RankAtOrAboveTheMinimum/*`, `TestAC22EveryFailingCheckIsReported/*`, `TestAC22EvaluateReportsEachFailure/*` | pass |
| AC-23 | `TestAC23EachMembershipOnItsOwn/*`, `TestAC23AnyMembershipThatReachesIsEnough/*`, `TestAC23SecondaryMembershipAddsScope` | pass |
| AC-24 | `TestAC24ReferenceScenarios/*` (8 rows), `TestAC24RowsWithTheStoryReasons/*` (8 rows plus refusal reasons) | pass |

- **Coverage check:** PASS — AC-23 and AC-24 `pass`; AC-03 and AC-22 `partial` (deferred as planned). **Line coverage:** eligibility 96.1%, org 98.8%, httpapi 100.0%.

## Feedback

### Round 1 — 2026-10-03

- **Blocking:** none. Ticket done.
- **Non-blocking** (recorded for the story review):
  - The `CheckLevel` comment says "above the person's unit"; the code compares depth from the root. Reword it, and document what `Limit` and `Actual` hold per check (unit IDs, depths, rank levels) before AC-25 renders them (Plan 8). Raised by both QA and review.
  - Fold `TestEvaluateErrors` into the `TestEvaluateRejectsInputItCannotJudge` table (two unique rows); add a `mustEvaluate` helper.
  - Rename the track constants `nursing` and `medicine` to `nursingTrack` and `medicineTrack`; `medicine` is also a unit ID.
  - Add a `BenchmarkEvaluate` before Plan 8; split the per-person work into a per-request scope only if the benchmark shows it matters (AC-59).

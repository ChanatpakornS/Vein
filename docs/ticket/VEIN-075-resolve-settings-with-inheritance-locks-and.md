---
id: VEIN-075
title: Resolve settings with inheritance, locks and the stricter value
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 3)
acs: [AC-43]
deferred: []
depends_on: [VEIN-074]
status: feedback
---

# VEIN-075 — Resolve settings with inheritance, locks and the stricter value

## Goal

`Resolve` gives each rule's setting at a unit (the nearest row wins, the highest lock wins), and `ForParty` takes the stricter of the shift's unit and the home unit.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Resolution and the stricter value | Storing → VEIN-076 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Root-down walk over pure `org.Tree`. `Stricter` takes severity and limit each on its own (max for rest, min for the others, per-line min for type quotas). Off takes the other side whole. Toggles come from the shift's unit.
- Size S. The full steps and verified code are in the plan, Task 3.

## Implementation

### Round 1

**Commits:** `173955c` VEIN-075 feat: resolve rule settings through the unit tree
**Files:** /home/user/Vein/src/server/internal/rules/resolve.go, /home/user/Vein/src/server/internal/rules/resolve_test.go
**Checks:**
- `gofmt -l .` (in src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0, clean
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok (Postgres at 127.0.0.1:55432)
- First run of the new tests, before `resolve.go` existed → build failed with `undefined: rules.Row` and the other new names, which is the expected failure.

**Plan deviations:** I added one subtest beyond the plan's tests: `AC-43/a row of a rule that is not settable does not count`. It covers the plan's bullet that rows naming a rule that is not settable are ignored, which none of the plan's tests checked. Apart from that, `resolve.go` and the tests are the plan's Task 3 code as written. The plan's code matched the existing `rules` and `org.Tree` code, so nothing else needed changing.

**Not done:** None. Two notes for review:
- `severityRank` ranks a severity it does not know as stricter than Block, so a bad severity wins in `Stricter`. Rows are not checked yet, because storing rows is VEIN-076. `Evaluate` still rejects bad settings with `ErrInvalidSetting`, so a bad value stops the check rather than letting a trade through.
- When one side is Off, or a rule appears on one side only, `Stricter` passes that side's setting through as is, so its `Quotas` slice is shared with the input. Nothing that reads these settings changes them today.


## QA

### Round 1

**Verdict:** PASS

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0. All 20 packages ok, Postgres at 127.0.0.1:55432 was up.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-075 --check --list-tests` → exit 0

**Tests added:** 23 subtests, all passing, in `/home/user/Vein/src/server/internal/rules/vein075_qa_acceptance_test.go`, commit `7172cd7`. They are under three test functions:
- `TestAC43QAResolution`:
  - a lock on the shift's own unit
  - a locked middle unit beats an unlocked root row and a nearer row
  - a lock reaches a sibling unit
  - the order of the rows does not matter
  - the root unit itself resolves
  - each rule resolves on its own, including a lock on Days and a toggle
  - each call gets its own copy of the defaults
- `TestAC43QAForParty`:
  - shift unit and home unit the same gives the same result as `Resolve`
  - the stricter value applies whichever side holds it
  - a laxer locked value at the home unit does not loosen the shift unit's value
  - the stricter severity and the stricter limit are each taken on their own across the two units
  - an Off check at the home unit does not switch the shift unit's check off
  - toggles come from the shift's unit, tested in both directions
  - type-quota lines from both units are merged
  - an unknown shift unit or home unit returns `org.ErrUnknownUnit`
- `TestAC43QAStricter`:
  - every pair of severities, in both orders
  - Off against each severity takes the other side whole, in both orders
  - a type quota that is Off
  - equal values give the same value
  - quota codes match in any order, in both orders
  - `Stricter` does not change its inputs
  - a rule on one side only keeps its setting

| AC | Tests | Result |
|---|---|---|
| AC-43 (nearest wins, highest lock wins, defaults, rows off the path ignored) | `TestAC43TheNearestSettingWinsUnlessAnAncestorLockedIt/*` (developer, 13), `TestAC43QAResolution/AC-43/*` (QA, 7) | pass |
| AC-43 (stricter of shift unit and home unit, per the plan-7 default for question 3) | `TestAC43TheStricterValueApplies/*` (developer, 11), `TestAC43QAForParty/*` (QA, 9), `TestAC43QAStricter/*` (QA, 7) | pass |

The script counts 51 passing AC-43 test entries in total. That number includes the three parent test functions.

**Regressions:** None

**Coverage check:** `Check: PASS`. The summary line was: pass 1, partial 0, untracked 0, deferred 0, fail 0, skipped 0, missing 0, not started 0.

**Line coverage (reported, not a gate):**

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
| roster | 90.0% |
| rosterimport | 90.1% |
| rules | 98.5% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.2% |
| track | 95.2% |

**Notes, not blocking:**
- Both I and the developer labelled the unknown-unit subtests AC-58. They actually prove an unknown unit ID inside one org's tree. A different organisation's data is checked in the storage layer, which is VEIN-076.
- The developer flagged two things, and I left both untested because AC-43 does not reach them:
  - `severityRank` ranks an unknown severity as stricter than Block.
  - When one side is Off, the other side's `Quotas` slice is passed through as is, so the output shares it with the input.

  My "Stricter does not change its inputs" test covers only the merge path, where neither side is Off.


## Feedback

### Round 1

QA verdict: PASS (7172cd7, 23 subtests). The code review has 4 findings. Three are blocking, because each one turns bad stored data into a wrong answer, or into an error that cannot be traced.

**Blocking**
1. `Resolve` passes row settings through unchecked. An unknown severity outranks Block, and the error only appears at trade time, without the unit. Fix: validate each row that counts (a settable rule on the path) inside `Resolve`, and return `ErrInvalidSetting` naming the unit and the rule. Negative limits are handled the same way.
2. `Resolve` does not check the profile, so an unknown profile silently gets Nursing's defaults. Fix: reject it with an error.
3. `pathTo` ignores a missing parent. The walk then stops short of the root and skips the root's rows. Fix: return `org.ErrUnknownUnit`.

**Ride-along**
4. `Stricter` and `Resolve` hand the caller's `Quotas` and `Codes` slices back. Fix: clone them where a setting is passed through. Add tests showing that the inputs are left unchanged on the Off and one-side paths.

**Non-blocking, recorded**
- The unknown-unit subtests are labelled AC-58, but they prove an unknown unit inside one org. Cross-org isolation is proven in VEIN-076.


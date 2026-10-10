---
id: VEIN-075
title: Resolve settings with inheritance, locks and the stricter value
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 3)
acs: [AC-43]
deferred: []
depends_on: [VEIN-074]
status: qa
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

Pending.

## Feedback

None yet.

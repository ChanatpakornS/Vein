---
id: VEIN-081
title: Prove the rules step end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 9)
acs: [AC-07, AC-43, AC-44]
deferred: []
depends_on: [VEIN-080]
status: done
---

# VEIN-081 — Prove the rules step end to end

## Goal

The setup journey sets rules through the real vein-api server and database (Medicine defaults, a lock at Medicine refusing Ward 5 with 409, a Ward 5 value) and reads them back.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Plan 7's rules step | — |
| AC-43 | Through the real server | Trade journey → Plan 8 |
| AC-44 | Through the real server | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Only `setup_journey_test.go` changes: the tree step keeps Ward 5's ID and the old "Before Plan 7" comment goes.
- Size S. The full steps and verified code are in the plan, Task 9.

## Implementation

### Round 1

The setup journey now sets rules through the real vein-api server and database. All Go checks pass, and the change is committed but not pushed.

**Commits:** `346b6c3` VEIN-081 test: set rules in the setup journey
**Files:** /home/user/Vein/src/server/cmd/vein-api/setup_journey_test.go (the only file changed: 51 lines added, 5 removed)

**What the journey does now:**
- The tree step keeps Ward 5's ID, and the old "Before Plan 7" comment is gone.
- The rules step is `AC-07/AC-43/AC-44/the rules step`. It switches the track to the Medicine defaults and checks that Ward 5 reads 8 hours' rest.
- Medicine locks 10 hours' rest. Ward 5's own 9 hours is then refused with 409.
- Ward 5 sets 11 h 59 min of continuous duty at Override.
- Reading back: Ward 5 gets the locked rest from Medicine and its own duty, and Medicine still has the 24-hour duty default.
- Finally the step marks "rules" done.

**Checks:**
- Red run, with the plan's bodies exactly as written (no `locked` on the Ward 5 PUTs): exit 1. The Ward 5 rest PUT answered `422 {"error":{"code":"rule_field_invalid","params":{"field":"locked"}}}` instead of the expected 409, which confirms the VEIN-078 change.
- `go test -count=1 -v -run TestAC07AnOrgAdminCompletesTheSetupChecklist ./cmd/vein-api` (with `VEIN_TEST_REQUIRE_PG_TOOLS=1`) → exit 0. All 9 subtests pass, including `AC-07/AC-43/AC-44/the_rules_step`.
- `gofmt -l .` (in src/server) → printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok.
- psql query on 127.0.0.1:55432 for roles and databases named `vein_scratch_%` → no rows, so nothing was left behind.

**Plan deviations:**
1. Every rule PUT body includes `locked`, as VEIN-078 requires. The plan's Medicine rest body already had `"locked": true`, so it is unchanged. The Ward 5 rest body (expects 409) and the Ward 5 duty body (expects 200) now also send `"locked": false`. Without it the server answers 422 before it checks the lock, so the 409 assertion could never be reached.
2. The step's comment gained one sentence explaining this: "A rule change replaces the unit's whole row, so every body carries locked."
3. Plan Step 2 also runs the `pnpm` checks in `src/web`. I did not run them because this ticket changes no web files and you asked for the Go checks only.

Nothing else differs from the plan's diff. No packages were added.

**Not done:** None.


## QA

### Round 1

**Verdict:** PASS

All three ACs pass through the real vein-api server and test database, nothing failed or was skipped, and both coverage checks pass. No `vein_scratch_%` roles or databases were left behind.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 20 packages ok, 0 skipped
- `cd src/web && pnpm test:json` → exit 0, 653 of 653 passed, 0 failed, 0 pending or todo
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-081 --check --list-tests` → exit 0
- The same with `--plan docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md` in place of `--ticket` → exit 0
- psql on 127.0.0.1:55432 for roles and databases named `vein_scratch_%` → no rows

**Tests added:** `TestAC44AC43QA081TheRulesStepThroughTheRealServer`, with 4 subtests, in `/home/user/Vein/src/server/cmd/vein-api/vein081_qa_acceptance_test.go`, commit `c0599e5`. Nothing was pushed and no packages were added.

The developer's journey switches to the Medicine defaults before it reads any rule. So through the real server nothing showed what a new organisation sees when it first opens rules (Nursing). Nothing there showed either that a 409 refusal changes nothing, or that lifting a lock lets the nearest unit win again. These subtests cover those cases.

| AC | Tests | Result |
|---|---|---|
| AC-07 | `TestAC07AnOrgAdminCompletesTheSetupChecklist/AC-07/AC-43/AC-44/the_rules_step`; `TestAC44AC43QA081TheRulesStepThroughTheRealServer/AC-07/the_rules_step_is_marked_done_and_reopened`; plus the existing checklist tests (AC-07 has 191 tests, all passing) | pass |
| AC-43 | `TestAC07AnOrgAdminCompletesTheSetupChecklist/AC-07/AC-43/AC-44/the_rules_step` (Medicine's locked 600 refuses Ward 5 with 409; Ward 5's own duty of 719 at Override wins); `TestAC44AC43QA081.../AC-43/a_change_refused_under_a_lock_leaves_the_rule_as_it_was` (409 with `rule_locked`, and the rule reads back unchanged); `TestAC44AC43QA081.../AC-43/lifting_the_lock_lets_Ward_5's_own_value_win` (335 tests, all passing) | pass |
| AC-44 | `TestAC07AnOrgAdminCompletesTheSetupChecklist/AC-07/AC-43/AC-44/the_rules_step` (Medicine: rest 8h, duty 24h); `TestAC44AC43QA081.../AC-44/a_new_organisation's_rules_open_on_Nursing's_defaults,_at_the_root_and_at_a_ward` (rest 11h, duty 12h, 60h a week at Override, 7 days, trade quota 4 at Override, reason off, on-top on) (116 tests, all passing) | pass |

AC-43's other half (when the shift's unit and the taker's home unit resolve to different values, the stricter applies) goes to the trade journey in Plan 8, as the ticket says. AC-58 (another organisation's data) is not in this ticket's scope; `internal/httpapi` already covers it for rules.

**Regressions:** None

**Coverage check:**
- Ticket: `Check: PASS`. Summary: pass 3 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0
- Plan 7: `Check: PASS`. Summary: pass 10 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

**Line coverage (reported, not a gate):**

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 87.9% |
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


## Feedback

### Round 1

QA verdict: PASS (c0599e5). QA's subtests add Nursing on first open, a 409 that names `rule_locked` and changes nothing, and lifting the lock. The code review raised 4 findings on test strength. None of them is blocking, because QA's subtests already prove the strongest one:

- **Status code alone (finding 1):** the journey checks the 409 by status code only. QA's `a change refused under a lock leaves the rule as it was` asserts `rule_locked` and that the rule reads back unchanged.
- **Loose read-backs (findings 2 and 3):**
  - The Medicine rest row uses the default severity.
  - Medicine's duty does not check `From`.
  - The `from` tag is omitempty.

  All three are recorded and not taken.
- **Step order (finding 4):** the step relies on the earlier steps, as the file header already says.

Plan 7 coverage with `--plan`: pass 10, Check: PASS.

Done in round 1.


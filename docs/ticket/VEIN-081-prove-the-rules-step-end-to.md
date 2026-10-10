---
id: VEIN-081
title: Prove the rules step end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 9)
acs: [AC-07, AC-43, AC-44]
deferred: []
depends_on: [VEIN-080]
status: qa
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

Pending.

## Feedback

None yet.

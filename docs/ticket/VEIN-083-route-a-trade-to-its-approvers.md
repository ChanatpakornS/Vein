---
id: VEIN-083
title: Route a trade to its approvers
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 2)
acs: [AC-33, AC-34]
deferred: []
depends_on: [VEIN-082]
status: done
---

# VEIN-083 — Route a trade to its approvers

## Goal

Who decides a shift's trade (D2), as a pure function and a read.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-33 | Task 2 of plan 8 | Notices → Task 5; queue → Task 11 |
| AC-34 | Task 2 of plan 8 | Notices → Task 5; queue → Task 11 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 2.

- **`rbac.HoldersOf(ctx, tx, permission)`** returns every active person's
  assignment whose role holds the permission, by unit, then person, and
  whether it is an Org Admin's.
- **`trade.Route(tree, holders, unitID, exclude...)`** walks from the
  shift's unit to the root and returns the holders at the nearest level
  that has anyone left once the parties are excluded (AC-33, AC-34). An
  Org Admin's assignment makes no level; when no level has anyone, the Org
  Admins covering the unit decide.
- **`trade.Approvers`** is `Route` over `HoldersOf(trade.approve)`.

## Implementation

### Round 1

I implemented VEIN-083 test-first from plan 8, Task 2, and committed it. All checks pass, and no scratch roles or databases were left behind.

**Commits:** `879e985` VEIN-083 feat: route a trade to its approvers
**Files:**
- /home/user/Vein/src/server/internal/rbac/store.go (adds `rbac.Holder` and `rbac.HoldersOf` at the end)
- /home/user/Vein/src/server/internal/trade/route.go (new: `trade.Route`, `trade.Approvers`, `routeBy`, `unique`)
- /home/user/Vein/src/server/internal/trade/route_test.go (new: `TestAC33AC34ADecisionGoesToTheNearestApprovers`, whose subtests are named `AC-33/...` and `AC-34/...`, and `TestAC33ApproversAreReadFromTheRoleAssignments`, on PostgreSQL)

**Checks** (all run this round):
- Red step: `go vet ./internal/trade` → failed with `undefined: rbac.Holder`, as the plan expected.
- `go test -race -count=1 -run AC33 -v ./internal/trade` → exit 0. All 9 `Route` subtests pass, and the PostgreSQL test passes in 0.14s (it ran, it was not skipped).
- `cd src/server && gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok.
- Count of `vein_scratch_%` roles and databases in `pg_roles` and `pg_database` at 127.0.0.1:55432 → 0 roles, 0 databases.

**Plan deviations:** None. The test file, the `store.go` change and `route.go` are copied word for word from the plan. Because VEIN-082 round 2 changed `state.go` and `store.go` in the trade package, not the rbac package, the plan's `rbac/store.go` change still appends cleanly after `writeError`. No packages were added and nothing was pushed.

**Not done:** None. The decision notices (Task 5) and the approvals queue (Task 11) are deferred by the ticket.


### Round 2

I fixed both Round 1 items and committed once. All checks pass, and `Route` and `Approvers` keep their signatures.

**Commits:** `51f641b` VEIN-083 fix: return tree errors from Route other than an unknown unit
**Files:**
- /home/user/Vein/src/server/internal/trade/route.go
- /home/user/Vein/src/server/internal/trade/route_test.go
- /home/user/Vein/src/server/internal/trade/route_internal_test.go (new)

**Checks** (all run this round, from `src/server`, Postgres at 127.0.0.1:55432):
- Red step: the new tests failed for the expected reasons. The missing-parent case returned no error instead of `ErrInvalidTree`, and the other-tree-error case returned no error instead of that error.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok.
- `go test -race -count=1 -run AC33 -v ./internal/trade` → exit 0. The new test, both original developer tests and QA's test all pass.

**Feedback addressed:**
1. Blocking, `tree.Contains` errors and the ignored `ok`:
   - In the Org Admin fallback, `Route` now skips only `org.ErrUnknownUnit` (an Org Admin assignment at a unit the tree does not hold).
   - Any other error from `Contains` is returned, wrapped as `route: assignment of <person> at <unit>: %w`.
   - The parent lookup no longer ignores `ok`. A missing parent returns an error wrapping `org.ErrInvalidTree`. I used that rather than `ErrUnknownUnit` so callers don't mistake it for a bad unitID.
   - Tests:
     - New public subtest `AC-34/an Org Admin assignment at a unit the tree does not hold covers nothing` in `route_test.go`.
     - New `TestAC33RouteReportsATreeItCannotUse` in `route_internal_test.go`, with three subtests: a parent the tree does not hold is an error; an error other than an unknown unit is returned; an unknown unit is skipped.
2. Ride-along, docs: the doc comments on `Route` and `Approvers` now say that an empty result with a nil error means nobody can decide, and that the caller must refuse or flag the action rather than treat it as routed. The `Route` comment also describes the error behaviour.

**Plan deviations:**
- Neither of the blocking item's two error paths can happen through a real `*org.Tree`. `org.NewTree` rejects a unit whose parent is missing, and today `Contains` only fails with `ErrUnknownUnit`.
- To test them, `Route(*org.Tree, ...)` now passes its arguments straight to an unexported `route(unitTree, ...)`. `unitTree` is an unexported interface holding the two methods it uses, `Unit` and `Contains`. The internal test (`package trade`) uses a fake tree.
- The exported signatures are unchanged. No packages were added.

**Not done:** None. I did not touch `route_qa_acceptance_test.go`; the commit changes only the three files above. Making a pick fail when the route is empty is still carried to VEIN-086, as the feedback says. Nothing was pushed.

## QA

### Round 1

**Verdict:** PASS

Everything passed, including the 6 acceptance tests I added. No test was skipped (0 `--- SKIP` lines in `trade` and `rbac`), and no `vein_scratch_%` roles or databases are left (0 of each).

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-083 --check --list-tests` → exit 0
- `go test -count=1 -v ./internal/trade ./internal/rbac | grep -c -- '--- SKIP'` → 0
- Scratch leftovers at 127.0.0.1:55432 (`pg_roles` / `pg_database` like `vein_scratch_%`) → 0 / 0

**Tests added:** `TestAC33AC34QARoutingReadsOnlyThisOrgsActiveApprovers`, with 6 subtests, in `/home/user/Vein/src/server/internal/trade/route_qa_acceptance_test.go`, commit `4f32492`. They run on the test database and fill gaps the developer's tests left:
- Roles without `trade.approve` don't count: Staff, Roster Manager, Rule Override, and a custom role with only `roster.manage` and `roster.view`.
- `HoldersOf` lists exactly this organisation's approvers.
- Another organisation's approvers, and its Org Admins, are never chosen, not even as the fallback.
- When the shift's holder and the picked requester are both at the same ancestor level, both are left out and that level still decides through the person who remains.
- An inactive Org Admin is not the fallback.

| AC | Tests | Result |
|---|---|---|
| AC-33 | `TestAC33AC34ADecisionGoesToTheNearestApprovers/AC-33/*` (4 subtests: the shift's unit decides, nearest ancestor, Org Admin assignment makes no level, unknown unit is an error) | pass |
| AC-33 | `TestAC33ApproversAreReadFromTheRoleAssignments` (PostgreSQL: built-in and custom roles, a deactivated approver is skipped) | pass |
| AC-33 | `TestAC33AC34QARoutingReadsOnlyThisOrgsActiveApprovers/AC-33/a_role_without_trade.approve_makes_no_approver,_so_it_falls_to_the_Org_Admins`, `.../AC-33/HoldersOf_lists_only_this_org's_assignments_that_hold_the_permission`, `.../AC-33/another_organisation's_approvers_never_decide` | pass |
| AC-34 | `TestAC33AC34ADecisionGoesToTheNearestApprovers/AC-34/*` (5 subtests: a party is excluded and it goes up, a level with someone left keeps it, falls to the Org Admins over the unit, an Org Admin who is a party is excluded, nobody left gives an empty result) | pass |
| AC-34 | `TestAC33AC34QARoutingReadsOnlyThisOrgsActiveApprovers/AC-34/another_organisation's_Org_Admins_are_never_the_fallback`, `.../AC-34/the_holder_and_the_picked_requester_at_one_level_are_both_left_out`, `.../AC-34/an_inactive_Org_Admin_is_not_the_fallback` | pass |

The parts the ticket defers (the decision notices to Task 5, the approvals queue to Task 11) were not tested.

**Regressions:** None
**Coverage check:** Check: PASS
**Line coverage** (reported, not a gate):

| Package | Coverage |
|---|---|
| trade | 92.3% |
| rbac | 74.8% |
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 88.0% |
| line | 81.8% |
| names | 100.0% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| roster | 84.5% |
| rosterimport | 90.1% |
| rules | 94.2% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.8% |
| track | 95.2% |

Only my test file was committed. Nothing was pushed and no packages were added.


## Feedback

### Round 1

QA verdict: PASS (4f32492). QA's tests cover review findings 3 and 4: an inactive Org Admin, roles without `trade.approve`, and another organisation's approvers.

**Blocking**
1. Review 1: `Route` drops every error from `tree.Contains`. Skip only `org.ErrUnknownUnit`, which means an assignment at a unit the tree does not hold, and return any other error. Stop ignoring the `ok` from the tree lookup, and test it.

**Ride-along**
2. Review 2: document that an empty result from `Route` and `Approvers` means nobody can decide.

**Carried to VEIN-086**
- Review 2: when the decision route is empty, a pick must be refused with a clear error. An example is a sole Org Admin who is also the holder. It must not leave the listing pending with nobody told. The notice-only callers (home-unit approvers) may still accept an empty result.

### Round 2 verification

- Commit 51f641b fixes the blocking item and the ride-along. QA's file is unchanged since 4f32492.
- `gofmt -l .` printed nothing, `go vet ./...` was clean, and `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 21 packages. No scratch roles or databases were left.
- Coverage `--ticket VEIN-083 --check`: Check: PASS.
- Done in round 2. The empty-route refusal is carried to VEIN-086.

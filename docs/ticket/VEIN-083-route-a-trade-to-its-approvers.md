---
id: VEIN-083
title: Route a trade to its approvers
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 2)
acs: [AC-33, AC-34]
deferred: []
depends_on: [VEIN-082]
status: qa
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


## QA

Pending.

## Feedback

None yet.

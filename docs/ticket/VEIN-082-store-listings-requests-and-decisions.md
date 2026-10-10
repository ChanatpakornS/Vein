---
id: VEIN-082
title: Store listings, requests and decisions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 1)
acs: [AC-27, AC-52, AC-58]
deferred: []
depends_on: [VEIN-081]
status: qa
---

# VEIN-082 — Store listings, requests and decisions

## Goal

The tables and the one state machine every later task moves listings through (D1). No action exists yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-27 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |
| AC-52 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |
| AC-58 | Task 1 of plan 8 | AC-27 refusal → Task 4; AC-52 actions → Tasks 4–6 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 1.

- **Migration 0019** adds `listings`, `trade_requests` and
  `trade_decisions`, each by the tenancy rules, and lets a notice name a
  shift (`notifications.shift_id`, with the new kinds; D10). Its checks
  hold the invariants: `listings_one_active` (AC-27),
  `trade_requests_one_live` (AC-28), a picked request exactly while
  pending or approved, `closed_at` exactly when closed, a vacancy with no
  on-top amount, no reason and no pending state, and a reason on every
  override and reassignment.
- **Migration 0016's case 23** counted the notices' foreign keys; it now
  counts four.
- **`trade.Next(kind, state, event)`** is the state machine: an event the
  kind never allows is `ErrWrongKind`; any other move the state does not
  allow is `ErrAlreadyDecided`, since only another action can have moved
  the listing (AC-52).
- **`store.go`** reads a listing, a shift's active listing, a listing's
  requests and one request; another organisation's read as missing.

## Implementation

### Round 1

**Commits:** `8e80eb8` VEIN-082 feat: store listings, requests and decisions

**Files:**
- /home/user/Vein/src/server/internal/db/migrations/0019_trading.sql (new)
- /home/user/Vein/src/server/internal/db/migration_pins_test.go (adds the 0019 pin)
- /home/user/Vein/src/server/internal/db/testdata/migration0016_cases.sql (case 23 now expects four foreign keys)
- /home/user/Vein/src/server/internal/trade/state.go (new)
- /home/user/Vein/src/server/internal/trade/store.go (new)
- /home/user/Vein/src/server/internal/trade/fixture_test.go (new)
- /home/user/Vein/src/server/internal/trade/state_test.go (new)
- /home/user/Vein/src/server/internal/trade/store_test.go (new)

**Checks** (run from src/server in this round):
- Before the code existed, the tests failed for the expected reasons: `go vet ./internal/trade` gave "no non-test Go files", and `TestEmbeddedMigrationsMatchTheirPins` failed because 0019_trading.sql was pinned but not embedded.
- `sha256sum 0019_trading.sql` gives a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14, which equals the plan's pin.
- `gofmt -l .` → exit 0, no output.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. All 21 packages pass, including internal/trade and internal/db.
- In internal/trade, 66 tests and subtests passed, none skipped and none failed. They prove AC-27, AC-52 and AC-58, and the state table also covers AC-17, AC-28 to AC-32, AC-36, AC-39 and AC-56.
- Leftovers: querying pg_roles and pg_database for names like `vein_scratch_%` returned no rows.

**Plan deviations:** None. Every file was copied unchanged from the plan's Task 1. On the first copy I cut store.go one line short and lost its `package trade` line. vet caught it, I copied it again from the correct lines, and all the checks above were run again on the fixed file.

**Not done:** None. Nothing was pushed and no packages were added.


## QA

Pending.

## Feedback

None yet.

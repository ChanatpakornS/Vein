---
id: VEIN-007
title: Add, rename and move units
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 7)
acs: [AC-01, AC-02, AC-58]
deferred: [AC-01, AC-02, AC-58]
depends_on: [VEIN-006]
status: done
---

# VEIN-007 — Add, rename and move units

## Goal

`AddUnit`, `RenameUnit`, `MoveUnit` and `SetBoundary` work at any depth and refuse cycles, moving the root, unsetting the root's boundary, duplicate sibling names, and parents from another organisation.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Add, rename and move units at any depth, with cycle and root protection | Plan 3 (admin UI) |
| AC-02 | Mark and unmark boundaries; the root's boundary cannot be unset | Plan 3 (admin UI) |
| AC-58 | A parent from another organisation is not found | Plan 2 (HTTP 404, permissions) |

## Design notes

`internal/org/units.go`, no migration. `MoveUnit` locks the organisation row before checking the move against a freshly loaded tree; no test covers that concurrency protection.

## Implementation

### Round 1

- **Commits:** `a955bb7` VEIN-007 feat(org): add, rename and move units and set trading boundaries
- **Files:** `internal/org/units.go`, `units_test.go`, `units_internal_test.go`
- **Checks:** failing build first (`undefined: org.AddUnit`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (org 97.1%); `-count=3` exit 0; coverage script PASS (AC-01 233, AC-02 43, AC-58 212 tests); 20 mutations of `units.go` each caught
- **Plan deviations:**
  1. `MoveUnit` locks with `UPDATE orgs SET id = id WHERE id = current_org_id()` instead of `SELECT … FOR UPDATE`: under repeatable read or serializable the plan's lock let two concurrent moves store a cycle; now the later one fails with 40001 (read committed waits, then `ErrCycle`). Tested in `TestAC01ConcurrentMovesCannotFormACycle`.
  2. `AddUnit` inserts with `INSERT … SELECT … FROM units WHERE id = $1`, so no scope or a missing organisation gives `db.ErrNotFound` instead of raw 42501 or foreign-key errors.
  3. `AddUnit` and `RenameUnit` use `cleanName`, so `ErrEmptyName` and `ErrInvalidName` apply everywhere and names are never quoted.
  4. Malformed IDs return `db.ErrNotFound` without a query and without quoting; `MoveUnit` lower-cases IDs; `ErrMoveRoot` and `ErrCycle` get context.
  5. Constraint violations map to sentinels through `unitWriteError` (new `ErrImmutableID`); database detail is never passed on.
- **Not done:** the database still allows cycles below the root by plain SQL (`MoveUnit` is the guard); renaming the root does not rename `orgs.name`; database refusals abort the caller's transaction.

### Round 2

- **Commits:** `f866b2e` run unit writes in savepoints so refusals leave the transaction usable (also the three test fixes, `ErrImmutableID` removal, `checkUnitID`); `98d382f` take the organisation lock first in every unit edit (committed after QA's `d0c42a3` reordered one concurrency test that the new lock order made wait forever)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (org 97.6%); `-count=3` exit 0; coverage script PASS (AC-01 329, AC-02 60, AC-58 237); `TestUnitWriteRefusalsLeaveTheTransactionUsable` failed first with 25P02; `TestAC01AnEditThenAMoveCannotDeadlockWithAConcurrentMove` (27 subtests) failed first with 40P01
- **Plan deviations:** `MoveUnit` locks and reads outside the savepoint, writes inside it; a failed savepoint rollback is reported with the write's error
- **Not done:** a deadlock victim keeps its earlier locks until the caller ends the transaction; cycles below the root by plain SQL; root rename vs `orgs.name`

### Round 3

- **Commits:** `624be95` VEIN-007 fix: report a failed savepoint rollback as itself and fail only the write in the query-failure test
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (org 97.9%); `-count=3` exit 0; coverage script PASS; all 28 reachable messages of the four edits identical before and after the refactor; the new query-failure test fails on four broken variants that the old test passed
- **Plan deviations:** `lockOrg` returns `db.ErrNotFound` itself but callers keep their two messages; `AddUnit` keeps its own no-rows mapping (its insert is `QueryRow … RETURNING`)

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `go test -race -count=3 -cover ./internal/org/` exit 0 (1815 pass, 0 skip); coverage script exit 0
- **Tests added:** `internal/org/units_acceptance_test.go`, commit `95877ba`: refused moves leave the stored tree whole (26 cases, committed after each refusal); edits at any depth (200-deep chain, 40-deep by moves); renames and sibling names (including concurrent renames); name boundaries; boundaries after marks, unmarks and moves; another organisation's tree reveals nothing (15 cases, every error field); moves in different organisations do not wait for each other; concurrent moves that together form a cycle (9 isolation pairs, retry after 40001); 6 workers × 30 random concurrent moves per isolation level. Against weakened copies, no lock stores a cycle at read committed and the plan's `FOR UPDATE` lock fails at repeatable read and serializable.

| AC | Tests | Result |
|---|---|---|
| AC-01 | refused moves, any depth, renames, name boundaries, concurrent moves | pass |
| AC-02 | marks, unmarks and moves checked on a freshly loaded tree; root unmark refused | pass |
| AC-58 | edits naming another organisation's units read exactly like missing ones; per-organisation locking | pass |

- **Coverage check:** PASS (all `partial`). **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 97.1%, testdb 64.3%.
- **Notes:** names of only U+200D or U+3164 pass (VEIN-013); NFC and NFD forms of one name, and names differing only in case, are distinct siblings; renaming the root leaves `orgs.name`; database refusals (`ErrDuplicateName`, `ErrRootBoundary`) abort the caller's transaction, undocumented.

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `go test -race -count=3 -timeout 600s -cover ./internal/org/` exit 0 (2931 pass, 0 skip); coverage script exit 0
- **Tests changed:** `d0c42a3` — the concurrent-rename subtest commits its setup first and now also checks the refused transaction stays usable.
- **Tests added:** `internal/org/units_round2_acceptance_test.go`, commit `901774d`: refused writes undo only themselves (7 refusals × 3 isolation levels); a refused edit keeps the organisation lock; edits in one organisation take turns and never deadlock (288 cases: every pair of edit kinds, both orders, every isolation pair — round-1 code hit 18 real 40P01s); reads do not wait for an edit; edits in different organisations do not wait for each other; malformed IDs are not found without a query, a lock or a quote.

| AC | Tests | Result |
|---|---|---|
| AC-01 | 646 results | pass |
| AC-02 | 68 results | pass |
| AC-58 | 248 results | pass |

- **Coverage check:** PASS (all `partial`). **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 97.6%, testdb 64.3%.
- **Note:** `MoveUnit`'s doc says edits "never deadlock"; that holds only while each transaction stays in one organisation (a transaction re-scoped with `set_config` can deadlock; `db.InOrg` never re-scopes).

### Round 3 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (1432 pass, 0 skip); `-count=3 -timeout 600s` exit 0 (3063 pass); coverage script exit 0
- **Tests added:** `internal/org/units_round3_acceptance_test.go`, commit `5d88dbf`: a really failed savepoint rollback (closed connection) is not read as a duplicate name, the root-boundary refusal or not found; a write that fails for another reason (55P03) undoes only itself (4 edits × 3 isolation levels); an edit cancelled while its write waits is not a refusal. Seven mutants of `units.go` each caught; messages identical between `9003108` and `624be95` apart from the intended failed-rollback path.

| AC | Tests | Result |
|---|---|---|
| AC-01 | 671 results | pass |
| AC-02 | 75 results | pass |
| AC-58 | 263 results | pass |

- **Coverage check:** PASS (all `partial`). **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 97.9%, testdb 64.3%.
- **Notes:** an edit cancelled while it waits no longer matches `context.Canceled`; `db.InOrg` does not stop a caller's function from switching organisation (the doc's next sentence covers it); a failure taking the organisation lock itself aborts the transaction (taken outside the savepoint).

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `ErrDuplicateName` and `ErrRootBoundary` come from failing statements, which abort the caller's transaction (25P02), undocumented, while every other refusal leaves it usable. Run each write in a savepoint so a refused write rolls back only itself. (review; QA; error handling)
  2. A transaction that wrote a unit row (`RenameUnit`, `SetBoundary`, `AddUnit`) and then calls `MoveUnit` can deadlock (40P01) with a concurrent `MoveUnit`, because the organisation lock is taken after the unit row. Take the organisation lock first in every tree edit, so all edits in an organisation serialize on one row in one order. (review; concurrency)
  3. `TestAC58UnitEdits…` (B unchanged), `TestAC58UnitEditsOutsideAnOrganisationFindNoUnit` and `TestAC01MoveUnitKeepsOneTree` roll back before checking, so their "unchanged" assertions cannot fail; commit after the expected refusal, then check. (review; tests passing for the wrong reason)
- **Non-blocking** (applied in round 2):
  - `ErrImmutableID` can never be returned (no edit writes `units.id`); remove it and its mapping.
  - The malformed-ID guard is repeated at six sites; use one helper.
- **Recorded for Plan 3** (admin UI): whether sibling names compare case-insensitively and after Unicode normalisation (NFC vs NFD), and whether renaming the root renames the organisation.

### Round 2 — 2026-10-04

- **Blocking:**
  1. `inSavepoint`: when rolling back the savepoint fails, `errors.Join` keeps the write's error matchable, so a possibly dead transaction reads as a clean `ErrDuplicateName` or `db.ErrNotFound`. Return the rollback error with the write's error rendered as text only. (review; error handling)
  2. `TestUnitEditsReportQueryFailuresAsThemselves` now fails at the lock, so the savepoint and write paths are never exercised; a change reporting a write failure as `db.ErrNotFound` would pass. Make only the write fail (a second transaction holds `FOR UPDATE` on the unit, the edit runs with `SET LOCAL lock_timeout`) and assert 55P03, not `ErrNotFound`, with the transaction still usable. (review; test passing for the wrong reason)
- **Non-blocking** (applied in round 3):
  - "root's boundary cannot be unset" subtest checks after a rollback; use `commitAfter`.
  - Fold the zero-rows-means-not-found rule into `execUnitWrite` (and `lockOrg`) instead of repeating it at four sites.
  - Narrow `MoveUnit`'s "never deadlock" sentence to transactions that stay in one organisation.

### Round 3 — 2026-10-04

- **Review:** one finding — after a failed savepoint rollback caused by a cancelled or expired context, the error no longer matches `context.Canceled` or `context.DeadlineExceeded` (pgx closes the connection), so a future HTTP layer cannot tell a client disconnect from a server error. Fix: `errors.Join(rbErr, ctx.Err())` in the rollback-failure error, with a test. QA raised the same point.
- **Decision** (orchestrator, under the M1 gate waiver): non-blocking for this ticket — no current caller branches on context errors, and joining only `ctx.Err()` keeps the round 2 rule. Carried to Plan 2 with VEIN-013, before the HTTP layer maps errors.
- **Status:** done after three rounds.

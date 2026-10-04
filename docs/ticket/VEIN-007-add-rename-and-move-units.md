---
id: VEIN-007
title: Add, rename and move units
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 7)
acs: [AC-01, AC-02, AC-58]
deferred: [AC-01, AC-02, AC-58]
depends_on: [VEIN-006]
status: feedback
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

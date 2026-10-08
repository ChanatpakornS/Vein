---
id: VEIN-002
title: Add the unit tree
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 2)
acs: [AC-01, AC-02]
deferred: [AC-01, AC-02]
depends_on: [VEIN-001]
status: done
---

# VEIN-002 — Add the unit tree

## Goal

A pure, in-memory `org.Tree` that rejects trees without exactly one root, with unknown parents, or with cycles, and answers depth, nearest boundary (the root always counts as one), containment and move checks.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Any depth, exactly one root, one parent per unit; cycle and root-move checks, in memory | VEIN-006 and VEIN-007 (stored); Plan 3 (admin UI) |
| AC-02 | Nearest boundary at or above a unit; the root is always a boundary | VEIN-006 and VEIN-007 (stored); Plan 3 (admin UI) |

## Design notes

`internal/org/tree.go`, no I/O. Tests `TestAC01*` and `TestAC02*`. VEIN-003 uses the tree; VEIN-006 and VEIN-007 store and edit it.

## Implementation

### Round 1

- **Commits:** `2406331` VEIN-002 feat(org): add unit tree with depth, boundaries and move checks
- **Files:** `src/server/internal/org/tree.go`, `src/server/internal/org/tree_test.go`
- **Checks:** plan tests failed first with the predicted build error; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `tree.go` 98.8% line coverage
- **Plan deviations** (each driven by a test that failed first):
  1. `NewTree` rejects a blank unit ID.
  2. The root is stored with `Boundary: true` whatever the input says (AC-02); `NearestBoundary` still stops at the root.
  3. A nil or zero `Tree` acts as an empty tree (`ErrUnknownUnit`) instead of panicking.
  4. `CheckMove` checks both units exist before the root rule, so moving the root under an unknown parent is `ErrUnknownUnit`; moving it under a known unit is still `ErrMoveRoot`.
  5. `ErrMoveRoot` and `ErrCycle` carry quoted unit IDs and still match with `errors.Is`.
  6. Validation walks the input in order, so error messages are stable; depth computation is linear.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `go test -race -count=5 ./...` exit 0; 0 skipped; coverage script exit 0
- **Tests added:** `tree_acceptance_test.go`, commit `018ea2e`: lone-root tree, root is the unit without a parent, every cycle shape (including a 1,000-unit cycle and a tail into a cycle), move boundaries, nested boundaries, boundary at any depth, and property tests on random shuffled trees (seeds 1–5). Five broken variants of `tree.go` were all caught; two only by the new tests.

| AC | Tests | Result |
|---|---|---|
| AC-01 | `TestAC01*` (developer and QA), 60 results | pass |
| AC-02 | `TestAC02*` and `TestAC01TreeOfOnlyTheOrganisation/AC-02/*`, 25 results | pass |

- **Coverage check:** PASS; AC-01 and AC-02 `partial` (stored parts deferred to VEIN-006 and VEIN-007, UI to Plan 3). **Line coverage:** `internal/org` 98.8%, `internal/httpapi` 100.0%.
- **Note:** in memory, "the organisation is the root" can only be proven as "exactly one unit has no parent"; binding the root to the organisation is VEIN-006.

## Feedback

### Round 1 — 2026-10-03

- **Blocking:** none. Ticket done.
- **Non-blocking** (recorded for the story review):
  - `CheckMove` has an unreachable error branch after `Contains`; extract an unexported `within` helper both use. (dead code)
  - Add a `mustTree` test helper; merge the two tests that build the same two-unit root-boundary tree. (duplication)
  - The test case "blank id on a root with a child" builds a second root, not a child; delete it.
  - The package comment says the package stores the tree in PostgreSQL; true only from VEIN-006.

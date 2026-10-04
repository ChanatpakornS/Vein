---
id: VEIN-010
title: Run the eligibility scenarios on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 10)
acs: [AC-23, AC-24]
deferred: []
depends_on: [VEIN-003, VEIN-009]
status: qa
---

# VEIN-010 — Run the eligibility scenarios on PostgreSQL

## Goal

Acceptance tests store the AC-24 organisation through the real stores, load it back from PostgreSQL, and prove all 8 AC-24 scenarios and the AC-23 secondary-membership case.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-23 | A stored secondary membership is evaluated on its own | — |
| AC-24 | All 8 reference scenarios against PostgreSQL | — |

## Design notes

Test code only (`acceptance_test.go`), including the step that flips expectations to see the tests fail, then reverts.

## Implementation

### Round 1

- **Commits:** `1a309d5` VEIN-010 test(eligibility): run AC-23 and AC-24 scenarios against PostgreSQL
- **Files:** `internal/eligibility/acceptance_test.go` (new, test code only)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (eligibility 96.1%); `-run 'AgainstPostgres' -v` passes 8 AC-24 and 5 AC-23 subtests; coverage script PASS (AC-23 pass, 18 tests; AC-24 pass, 27 tests)
- **Vacuity step:** flipping Ann → Surgery to allowed failed only `TestAC24AgainstPostgres/Ann_books_surgery`, with exactly the `level` failure; dropping Eve's Medicine secondary failed the three secondary cases (a `boundary` failure, "person has no unit membership", and a missing boundary failure) while the two home-only cases still passed; both reverted before the commit.
- **Plan deviations:**
  1. Every planned API call matched the current stores.
  2. `evaluate` became `load`: it reads the tree and person back in one transaction and stops the test unless the root and all 6 AC-24 units match the stored IDs, parents, names and boundary marks, the person matches the stored record exactly, and `UnitIDs()` is the home followed by the secondaries; `rnShift` checks the shift unit is in the loaded tree; `Evaluate` runs outside the transaction.
  3. `addRN` returns the expected `people.Person`, confirmed by `people.Get`.
  4. Refused cases assert their exact failures (a `refusals` map); guards check 8 scenarios ran, 3 people were stored, and every refused case lists failures. The shared fixture in `scenarios_test.go` is reused unchanged.
  5. AC-23 has 5 cases, not 2: adds Eve's home alone (boundary), Eve's secondary alone (allowed), and Eve booking Surgery Department (refused: neither membership passes both checks on its own).
  6. The shift minimum uses the package constant `rnLevel` (2); the person comparison confirms the stored RN level equals it.
  7. Own `assertResult`, `levelFailure` and `boundaryFailure` helpers, independent of QA's `eligibility_acceptance_test.go`.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

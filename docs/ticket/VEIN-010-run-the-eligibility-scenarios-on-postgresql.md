---
id: VEIN-010
title: Run the eligibility scenarios on PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 10)
acs: [AC-23, AC-24]
deferred: []
depends_on: [VEIN-003, VEIN-009]
status: done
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

### Round 2

- **Commits:** `a5818b9` VEIN-010 fix: guard the AC-24 fixture size instead of counting subtests, and name the failing fixture in setup errors
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (testdb 74.5%); `-run 'TestAC24AgainstPostgres/AC-24/Ann_books_surgery'` exit 0 (failed with "ran 1 AC-24 scenarios" before the fix); `-race -count=3` on eligibility exit 0; coverage script PASS (AC-23 22 tests, AC-24 27 tests, all 8 `AC-24/…` subtests counted); scratch mutations (row dropped, blank name, wrong parent key, blank staff ID, duplicate secondary, short or reordered ladder) each fail with a message naming the fixture
- **Feedback addressed:** the `ran` counter is replaced by a `len(ac24Cases) == 8` check at the top of the test; every setup error wraps with `%w` and names the unit, person or key; `storeAC24Org` fails unless the ladder is exactly PN, RN at `rnLevel`, Senior RN; the self-comparing `len(stored)` guard is removed; AC-24 subtests are named `AC-24/<person> books <unit>`
- **Plan deviations:** the reviewer's old `-run` pattern now matches nothing, so the proof uses the prefixed name; the `CreateOrg`, read-back and `load` errors are wrapped too; secondaries are added in the given key order (the expected record is still sorted by ID, as `people.Get` returns it); the ladder guard compares with its own literal names

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `go test -count=1 -v ./...` 0 skipped, 0 failed; `-race -count=3` on eligibility exit 0; coverage script exit 0
- **Tests added:** commit `c61d33f`, `internal/eligibility/memberships_postgres_acceptance_test.go`, `TestAC23EverySecondaryMembershipAgainstPostgres`: a person with two stored secondaries, each alone allowing a shift no other membership allows. Added because a `people.get` keeping only the first secondary passed every eligibility test.
- **Breaks caught (scratch copies):** 22 production and 22 test-side mutations (boundary flags ignored on load, secondaries not stored or loaded, home-only evaluation, merged scopes, swapped shift units, wrong expected failures, shared-fixture flips), each failing for the reason claimed. Not caught: a shift sent to a different unit with the same allowed result; QA does not count it as a defect, since `rnShift` maps keys to IDs `load` has already checked.
- **Story match:** the 8 AC-24 rows, people, units, results and the story's refusal reasons match exactly (Ann → Surgery: level only; Cat and Dee → Ward 3A: boundary only).

| AC | Tests | Result |
|---|---|---|
| AC-23 | `TestAC23SecondaryMembershipAgainstPostgres` (5), `TestAC23EverySecondaryMembershipAgainstPostgres` (3, QA), in-memory tests | pass |
| AC-24 | `TestAC24AgainstPostgres` (8), in-memory tests | pass |

- **Coverage check:** PASS (AC-23 22 tests, AC-24 27 tests, 0 skipped). **Line coverage:** db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Notes:** the `ran != 8` guard fails the parent whenever `-run` selects some subtests; AC-24 subtest names lack an `AC-24/` prefix (still counted through the function name); unmarking Medicine as a boundary passes every AC-24 row (only the AC-23 cases catch it; the fixture matches the story).

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `go test -count=1 -v ./...` 2353 passed, 0 failed, 0 skipped; `-race -count=3` on eligibility exit 0; `-run 'TestAC24AgainstPostgres/AC-24/Ann_books_surgery'` exit 0 with only that subtest run; `-race -count=20` on QA's AC-23 test exit 0; coverage script exit 0
- **Tests changed:** commit `2c2f6b1` rewrites QA's `TestAC23EverySecondaryMembershipAgainstPostgres` on the developer's `addRN` and `load` (setup and load errors name the person or unit; stored and loaded records checked), drops the shadowing `medicine` local, and reuses `wantResult` with both failure lists sorted. This was the round 2 review's blocking finding, fixed by the file's owner.
- **Checked:** a dropped or added `ac24Cases` row fails even under a single-subtest `-run`; 11 forced setup failures each name the unit, person or key and still match the store's sentinel with `errors.Is`; short, empty, reordered and longer rank ladders fail cleanly; every mutation of QA's rewritten test failed in all 5 of 5 runs; 47 of 49 round 1 mutations still fail (the other two are the control and the accepted same-result shift gap).

| AC | Tests | Result |
|---|---|---|
| AC-23 | 22 tests, including 8 against PostgreSQL | pass |
| AC-24 | 27 tests, including 8 against PostgreSQL | pass |

- **Coverage check:** PASS (AC-23 22, AC-24 27, 0 skipped). **Line coverage:** db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Notes:** replacing an `ac24Cases` row with a copy of another keeps 8 rows and passes (the in-memory `TestAC24RowsWithTheStoryReasons` still covers every row); the developer's AC-23 subtests have no `AC-23/` prefix (still counted).

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `acceptance_test.go:225`: `ran` counts subtests entered, so `go test -run 'TestAC24AgainstPostgres/Ann_books_surgery'` fails the parent with "ran 1 AC-24 scenarios" although the subtest passed, and the counter would race under `t.Parallel()`. Assert `len(ac24Cases) == 8` before the loop and drop the counter. (review; QA)
  2. `acceptance_test.go:40, 44, 50, 94, 98, 102`: setup errors are returned bare, and the stores never quote names, so a failure cannot say which unit or person failed. Wrap each with the fixture key or name. (review; error handling)
- **Non-blocking** (ride along in round 2):
  - `acceptance_test.go:75, 90`: `s.nursing.Ranks[1]` is indexed unchecked; check once in `storeAC24Org` that the ladder is PN, RN at `rnLevel`, Senior RN.
  - `acceptance_test.go:211`: `len(stored) != 3` compares the fixture with itself and cannot fail; remove it.
  - Prefix the AC-24 subtest names with `AC-24/`. (QA)

### Round 2 — 2026-10-04

- **Blocking:** one, fixed in the same round. `memberships_postgres_acceptance_test.go` (QA's file) returned bare setup errors, the round 1 defect, and re-implemented `addRN` and `load` without their read-back checks; QA rewrote it on the shared helpers in `2c2f6b1` and re-ran its mutations. All round 1 fixes confirmed.
- **Non-blocking** (recorded for the story review):
  - `acceptance_test.go:145-148`: `wantRoot.Boundary: true` cannot fail, because `NewTree` always marks the root as a boundary; the root's stored mark is unchecked although the doc comment says every unit's mark is. No AC verdict depends on it (`Evaluate` treats the root as a boundary). Fix: compare `org.GetUnit`'s raw row for the root.
  - Shadowing and the third copy of the result check in QA's file: fixed in `2c2f6b1`.
  - A duplicated `ac24Cases` row keeps the count at 8 (QA); the developer's AC-23 subtests lack an `AC-23/` prefix.

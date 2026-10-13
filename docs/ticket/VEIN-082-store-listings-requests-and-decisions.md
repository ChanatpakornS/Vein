---
id: VEIN-082
title: Store listings, requests and decisions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 1)
acs: [AC-27, AC-52, AC-58]
deferred: []
depends_on: [VEIN-081]
status: done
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


### Round 2

Both Round 1 items are fixed and committed. `Next` now returns a new error, `ErrUnknownKind`, for a kind it does not know. `gofmt`, `go vet` and the full race test suite all pass.

**Commits:** `166f09d` VEIN-082 fix: report an unknown listing kind as ErrUnknownKind

**Files:**
- /home/user/Vein/src/server/internal/trade/state.go
- /home/user/Vein/src/server/internal/trade/state_test.go
- /home/user/Vein/src/server/internal/trade/store.go

**Checks** (run from src/server in this round, with Postgres at 127.0.0.1:55432 accepting connections):
- Before the fix, the new test failed for the expected reason: `go test -run TestAC52NextRefuses ./internal/trade` failed to build with "undefined: trade.ErrUnknownKind".
- `gofmt -l .` → exit 0, no output.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. All 21 packages pass, including internal/trade and internal/db.
- `go test -v -run 'TestAC52NextRefuses|TestListingStates' ./internal/trade` → 72 PASS lines, none failed or skipped.

**Feedback addressed:**
1. **Blocking (review 5): unknown kind.**
   - **Code:** `Next` now looks up `transitions[k]` first. If the kind is not there, it returns `fmt.Errorf("%w %q", ErrUnknownKind, k)`.
   - **New error:** `ErrUnknownKind` is exported next to `ErrAlreadyDecided` and `ErrWrongKind`, so callers can check it with `errors.Is`.
   - **Unchanged:** the signature `Next(k Kind, s State, e Event) (State, error)`. A known kind whose state does not allow the event still returns `ErrAlreadyDecided`, and a vacancy still returns `ErrWrongKind` for pick, reject or drop.
   - **Doc comment:** `Next`'s comment now names the new error.
   - **Regression test:** `TestAC52NextRefusesAnUnknownKind` in state_test.go. It runs the kinds `""`, `"swap"` and `"Release"` with pick, approve and cancel. It also passes a zero `trade.Listing`, which is the reviewer's failure path. Each case must give `ErrUnknownKind`, must not give `ErrAlreadyDecided`, and must return an empty state. The subtests are named `AC-52/...`.
2. **Ride-along (reviews 6 and 10): store.go doc comments.**
   - `Requests` now says that a missing or foreign listing gives an empty list, not `db.ErrNotFound`, so the caller should call `Get` first.
   - `ActiveFor` now says that false does not prove the shift exists in this organisation, so a caller that needs the shift must load it first.

**Plan deviations:**
- The plan's `Next` reported an unknown kind as `ErrAlreadyDecided`. This round adds `ErrUnknownKind`, as the Round 1 feedback asked.
- The review suggested a plain `fmt.Errorf("trade: unknown kind %q", k)`. I used a sentinel instead, so callers and tests can match it with `errors.Is`.
- An unknown state under a known kind still gives `ErrAlreadyDecided`. The feedback limits the new error to unknown kinds.

**Not done:** None. Migration 0019 and QA's three files are untouched. Nothing was pushed and no packages were added.

## QA

### Round 1

**Verdict:** PASS

The full suite passes with no skipped tests, the coverage check passes, and all 290 cases of the 0019 case list pass against the real schema.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, no output
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0 (all 21 packages ok)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-082 --check` → exit 0 (also run with `--list-tests`, exit 0)
- `go test -race -count=20 -run QA ./internal/trade` → exit 0 (checks the new concurrency test for flakiness)
- `psql -f migration0019_cases.sql` (the case list on its own) → exit 0, "PASS all 290 cases"
- Mutation check: a copy that drops `listings_one_active` and `listings_vacancy_check` inside its own rolled-back transaction → 15 cases FAIL. So the cases do detect a broken schema, and the real index is still in place afterwards.
- Leftovers: no `vein_scratch_%` roles, no `vein_scratch_%` databases, and no `c0190000-%` fixture orgs remain.

**Tests added** (commit `1f0e0ed`, "VEIN-082 test: acceptance tests for AC-27, AC-52, AC-58"):
- `/home/user/Vein/src/server/internal/db/testdata/migration0019_cases.sql`: the case list, copied from the scratchpad with the fixes below.
- `/home/user/Vein/src/server/internal/db/migration0019_qa_acceptance_test.go`: `TestAC27AC52AC58Migration0019Cases`, a runner in the style of 0018.
  - It runs as the schema owner in one transaction that ends in ROLLBACK, with one subtest per case.
  - Case ids repeat in this list (A2 has 4 rows, for example), so it checks each label once instead of each id once. It also checks the per-section counts (A31 B42 C30 D30 E35 F8 G30 H50 I34 = 290) and the final "PASS all 290 cases" line.
  - After the rollback it checks that no scope or role is left and that no fixture org remains.
- `/home/user/Vein/src/server/internal/trade/store_qa_acceptance_test.go`:
  - `TestAC58QAUnknownAndMalformedIDsAreNotFound`: unknown, malformed, empty, nil-UUID and injection-text IDs through `Get`, `GetRequest`, `ActiveFor` and `Requests`.
  - `TestAC27QAPendingListingIsTheActiveOne`:
    - `ActiveFor` returns a pending listing with every field.
    - A second listing beside a pending one is refused.
    - A shift that was never listed has no active listing.
    - `Requests` returns every request oldest first, closed ones included (that subtest is named AC-28).
  - `TestAC52QASimultaneousListingsOfOneShiftTheFirstWins`: two transactions list one shift at once. The second waits on the first and gets `listings_one_active` after the first commits.

**Fixes to the case list.** Every case passed as written, so none was wrong in its verdict. These fix labels and make checks stricter:
1. **C13, listings:** the label said "13 named constraints", but the list names 12 and expects 12. The label now says 12.
2. **C13, all three tables:** the query only counted the named constraints. It now returns `named/total`, expecting `12/12`, `8/8` and `13/13`, so an unexpected extra constraint fails the case. The labels now say "exactly its N named constraints and no other".
3. **C11:** the label "the 14 other indexes … plus the two above = 14" was muddled and its sub-counts were wrong. It is now "the 14 indexes 0019 names exist (listings 4, requests 3, decisions 6, notifications 1)". The query is unchanged.
4. **D6:** the label claimed to test the cascade and a request on a closed listing. The case only inserts a request for an unknown listing id (8a09). The label is now "D6 a listing id no row has (8a09; the cascade itself is F3)". The cascade is tested in F3.
5. **Header comment:** it said to run on a fresh, empty schema with psql. It now names the Go runner and notes that every row count is limited to the fixed `c0190000-` fixture IDs, so the shared `vein_test` database is fine. The psql line now uses `$VEIN_TEST_ADMIN_URL`.

| AC | Tests | Result |
|---|---|---|
| AC-27 | `TestAC27AC52AC58Migration0019Cases/AC-27/0019 case A8, C3–C6, C11 (one_active)` (13 cases); `TestAC27QAPendingListingIsTheActiveOne/AC-27/*` (3); `TestAC52QASimultaneousListingsOfOneShiftTheFirstWins/AC-27/the shift keeps the first listing alone`; developer's `TestAC27AShiftHasOneActiveListing/*` | pass |
| AC-52 | `TestAC27AC52AC58Migration0019Cases/AC-52/0019 case A3–A7, B5–B7, B9, C12, C13, D7` (41 cases); `TestAC52QASimultaneousListingsOfOneShiftTheFirstWins/AC-52/the second of two simultaneous listings is refused`; developer's `TestListingStates/AC-52/*` | pass |
| AC-58 | `TestAC27AC52AC58Migration0019Cases/AC-58/0019 case H*, I*` and the cross-org cases C1, C2, C7, D5, E7, E8, G6 (99 cases); `TestAC58QAUnknownAndMalformedIDsAreNotFound/AC-58/*` (5); developer's `TestAC58AnotherOrganisationsListingsAreNotFound` | pass |

The rest of the 290 cases are named after the ACs whose later actions will write those rows: AC-26, AC-28, AC-29, AC-36 and AC-17. All of them pass.

**Regressions:** None.
**Coverage check:** `Check: PASS` (Summary: pass 3 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)
**Line coverage** (reported, not a gate): internal/trade 90.9%, internal/db 90.5%. Others: cmd/vein-api 98.1, audit 83.3, auth 84.3, eligibility 96.1, httpapi 87.9, line 81.8, names 100.0, notice 74.3, org 94.0, people 91.3, rbac 79.2, roster 84.5, rosterimport 90.1, rules 94.2, sheet 80.6, shifttype 86.4, staffimport 100.0, testdb 74.8, track 95.2.

Only the three test files are in the commit. Nothing was pushed and no packages were added.


## Feedback

### Round 1

QA verdict: PASS (1f0e0ed). The 0019 case list has 290 cases, a mutation check shows that it catches a broken schema, and QA added a test for listings created at the same time. The code review raised 10 findings. One of them is blocking for this ticket. Most of the others concern actions that the plan builds in later tasks.

**Blocking**
1. Review 5: `Next` reports an unknown kind as `ErrAlreadyDecided` ("someone acted first"), which hides a programming error. Return a distinct error for an unknown kind, and test it.

**Ride-along**
2. Review 6 and 10: document that `Requests` gives none for a missing or foreign listing (call `Get` first), and that `ActiveFor` returning false does not prove the shift exists in this organisation.

**Carried to later tickets** (the plan already covers each one; check it there):
- Review 1, a stale approval after a re-pick → VEIN-087. `Approve` and `Reject` take the request ID the approver saw. Check that they compare it with `picked_request_id` under the listing lock.
- Review 2, a rejected person requesting again → VEIN-086 (`ErrRejectedBefore`).
- Review 4, a race between pick and withdraw → VEIN-086 (`Withdraw` under the listing lock, D20).
- Review 7, the free-form suffix → VEIN-085 uses it for `GetForUpdate`. A typed flag rides along there.
- Review 3, a decision's shift and taker not tied to its listing and request → VEIN-087 checks this in Go.
- Review 9, a declined request with no reason → VEIN-086 makes the reason a required argument of decline.

**Not taken**
- Review 3 and 9 as database constraints. Migration 0019 is pinned and the plan's later tasks were verified against it. The Go checks above cover both.
- Review 8, the untested constraints, is resolved by QA's 290 cases.

### Round 2 verification

- Commit 166f09d fixes the blocking item and the ride-along. Migration 0019 and QA's files are unchanged.
- `gofmt -l .` printed nothing, `go vet ./...` was clean, and `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 21 packages. No scratch roles or databases were left.
- Coverage `--ticket VEIN-082 --check`: Check: PASS.
- Done in round 2.

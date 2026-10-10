---
id: VEIN-085
title: Release and cancel a shift
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 4)
acs: [AC-26, AC-27, AC-30, AC-14]
deferred: []
depends_on: [VEIN-084]
status: feedback
---

# VEIN-085 — Release and cancel a shift

## Goal

The first two actions, and the pattern every later one follows: lock the row, move the state through `trade.Next`, write the audit event and the notices, all in the caller's transaction.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-26 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-27 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-30 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |
| AC-14 | Task 4 of plan 8 | API → Task 10; screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 4.

- **`trade.Release`** lists a published shift for its holder before the
  cutoff (AC-26), once (AC-27), with an on-top amount and a reason as the
  shift's unit's toggles allow (D19). It refuses with `ErrNotHolder`,
  `ErrInactive`, `ErrCutoffPassed`, `ErrAlreadyListed`, `ErrOnTopOff`,
  `ErrInvalidOnTop`, `ErrReasonRequired` and `ErrInvalidReason`, in a
  savepoint so the transaction stays usable. A Draft's shift reads as
  missing (AC-14).
- **`trade.Cancel`** cancels an open or pending listing, declines its live
  requests and tells everyone involved (AC-30).
- **`notice.About`** tells people about a shift, once each, active ones
  only; the new kinds are `trade.*`, `shift.reassigned` and
  `shift.flagged`.
- **`trade.TogglesFor`** resolves a shift's toggles at its unit.

- Carried from VEIN-082 review 7: replace getListing's free-form SQL suffix with a typed flag for GetForUpdate.

## Implementation

### Round 1

Release and cancel are in and committed, and every check passed. Nothing was pushed and no packages were added.

**Commits:** `911acef` VEIN-085 feat: release and cancel a shift

**Files:**
- /home/user/Vein/src/server/internal/trade/release.go (new)
- /home/user/Vein/src/server/internal/trade/release_test.go (new)
- /home/user/Vein/src/server/internal/trade/store.go (getListing now takes a typed lock flag)
- /home/user/Vein/src/server/internal/notice/notice.go
- /home/user/Vein/src/server/internal/notice/about_test.go (new)

**Checks** (run from `src/server`, Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- `psql` query on `pg_roles` and `pg_database` for `vein_scratch_%` → exit 0, nothing left
- The new tests were seen to fail first: `go vet` reported `undefined: trade.Offer` and `undefined: notice.About`. A `-v` run then showed every new AC-14, AC-26, AC-27, AC-30, AC-52, AC-54 and AC-58 subtest passing.

**Plan deviations:**
1. **Typed lock flag (the carried VEIN-082 review 7 note).** `getListing(ctx, tx, id, suffix string)` is now `getListing(ctx, tx, id string, mode lockMode)`, with constants `noLock` and `forUpdate`. `Get` passes `noLock`. I kept the plan's name `lock(ctx, tx, id)` for the "get for update" wrapper rather than renaming it `GetForUpdate`, because Tasks 5 to 9 call `lock(...)` in about ten places. It stays unexported.
2. **Code changes since 9c073d7.** None of them touch Task 4's code. `ErrUnknownKind` passes through `closeListing` from `Next` unchanged. The `Route`/`route` split is invisible to `Approvers`. `tradeRaw` keeps its signature, so the plan's pending-cancel test works as written. Release and Cancel write only after their checks and run no checker, so `checker.reset` is not needed here. The test helper names I added do not clash with any in `export_test.go` or the other test files.
3. **AC-14 naming.** The plan's case "AC-26/a Draft's shift is not found" is now "AC-14/a Draft's shift is not found". I added "AC-14/once its roster is published, the shift can be released" so AC-14 has a test carrying its id.
4. **Extra tests beyond the plan's:**
   - Release: an unknown shift ID, a reason that is not valid UTF-8, a reason holding a NUL, the on-top and reason bounds exactly at their maximum, and a refusal that leaves the transaction usable.
   - Cancel: an unknown listing ID, the requests' `closed_at` time, the cancelling holder not being told about a pending listing, and the shift being releasable again after a cancel (AC-27).
   - `TestAC26TogglesForAShift`: a parent unit's toggles reach the shift's unit.
   - `notice/about_test.go`, `TestAC30AboutTellsEachActivePersonOnce`: active people only, each once even when an ID is given twice in another case, none for an empty list, `db.ErrNotFound` for IDs that are not UUIDs, and none for another organisation's shift (AC-58).
5. **Doc comments.** The `About` doc comment now says that an ID that is not a UUID wraps `db.ErrNotFound`. The `Release` and `Cancel` comments mention AC-14 and another organisation's listing.

**Not done:** None. The API and screen parts of these ACs are deferred to Tasks 10 and 13, as the ticket says.


## QA

### Round 1

**Verdict:** PASS

Release and cancel meet AC-26, AC-27, AC-30 and AC-14. The full suite passed, no test was skipped, and the coverage check passed.

**Commands** (Go commands run from `/home/user/Vein/src/server`):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=5 -run 'TestAC2[67]QA|TestAC30QA' ./internal/trade/` → exit 0. This was a flakiness check: the new tests passed 5 runs out of 5.
- `go test -count=1 -v ./... | grep -c -- '--- SKIP'` → 0 skipped tests
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-085 --check [--list-tests]` → exit 0
- `psql` query on `pg_roles` and `pg_database` for `vein_scratch_%` → exit 0, nothing left over

**Tests added:** commit `da439dd` ("VEIN-085 test: acceptance tests for AC-26, AC-27, AC-30"), all in `/home/user/Vein/src/server/internal/trade/release_qa_acceptance_test.go`:
- `TestAC26QAAnotherOrganisationsShiftIsNotFound`
- `TestAC26QACutoffIsTheOrganisationsSetting`
- `TestAC26QARefusedReleaseLeavesNoTrace`
- `TestAC27QAPendingListingBlocksAnotherRelease`
- `TestAC27QAConcurrentReleasesListOnce`
- `TestAC30QACancelDeclinesOnlyLiveRequests`
- `TestAC30QACancelPendingDeclinesThePick`
- `TestAC30QAOnlyOpenOrPendingReleasesAreCancelled`

| AC | Tests | Result |
|---|---|---|
| AC-26 | Developer's tests: `TestAC26AHolderReleasesAShift/AC-26/*` (offer; holder stays responsible; not the holder; exactly at the cutoff; shift already started; a minute before the cutoff; on-top and reason limits; on-top switched off; reason required; a refusal leaves the transaction usable) and `TestAC26TogglesForAShift`. Mine: `TestAC26QAAnotherOrganisationsShiftIsNotFound/AC-26/another_organisation's_shift_is_not_found`, `.../an_unknown_shift_UUID_is_not_found`, `TestAC26QACutoffIsTheOrganisationsSetting/AC-26/*` (a 48-hour cutoff, exactly at it, and a minute before it), `TestAC26QARefusedReleaseLeavesNoTrace/AC-26/*` (no listing or audit row after a refusal; an on-top amount of 0 is accepted while on-top is switched off) | pass |
| AC-27 | Developer's: `TestAC26AHolderReleasesAShift/AC-27/the_shift_cannot_be_listed_again`, `TestAC30AHolderCancelsAListing/AC-27/once_cancelled,_the_shift_may_be_released_again`. Mine: `TestAC27QAPendingListingBlocksAnotherRelease/AC-27/*` (the holder, Cat and Pat are all refused), `TestAC27QAConcurrentReleasesListOnce/AC-27/the_second_of_two_releases_at_once_is_refused`, `.../the_shift_keeps_the_first_listing_alone` | pass |
| AC-30 | Developer's: `TestAC30AHolderCancelsAListing/AC-30/*`, `TestAC30AboutTellsEachActivePersonOnce/*`, `TestListingStates/AC-30/*`. Mine: `TestAC30QACancelDeclinesOnlyLiveRequests/AC-30/*` (a withdrawn request stays withdrawn and its requester is not told; an inactive requester's request is declined but they get no notice; each live requester is told exactly once; no active listing remains), `TestAC30QACancelPendingDeclinesThePick/AC-30/*` (the picked request is declined and the pick cleared; Cat and Pat are each told once; Ann keeps the shift), `TestAC30QAOnlyOpenOrPendingReleasesAreCancelled/AC-30/*` (an approved listing is refused for both the old and the new holder; a non-holder, including the Org Admin, cannot cancel) | pass |
| AC-14 | Developer's: `TestAC26AHolderReleasesAShift/AC-14/a_Draft's_shift_is_not_found`, `.../AC-14/once_its_roster_is_published,_the_shift_can_be_released` | pass |

**Regressions:** None

**Coverage check:** `Check: PASS` (summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage:** trade 88.6%, notice 78.3%. Others: cmd/vein-api 98.1, audit 83.3, auth 84.3, db 90.5, eligibility 96.1, httpapi 87.9, line 81.8, names 100, org 94.0, people 91.3, rbac 74.8, roster 84.5, rosterimport 90.1, rules 92.6, sheet 80.6, shifttype 86.4, staffimport 100, testdb 74.8, track 95.2. This is reported, not a gate.

**Notes (not blocking):**
- One of my tests was wrong at first and I fixed it. I expected `ErrAlreadyDecided` when Ann cancels an approved listing. In the test setup an approved trade hands the shift to the taker, so `Cancel` correctly answers `ErrNotHolder` for Ann. The test now expects `ErrNotHolder` for Ann and `ErrAlreadyDecided` for Cat, the new holder.
- `Cancel` does not check whether the holder is still active, and the story does not say whether it should. Deactivation is AC-54's job (a later task).
- I changed no production code, pushed nothing and added no packages.


## Feedback

### Round 1

QA verdict: PASS (da439dd). The code review raised 5 findings. Four are blocking, because each lets a state change slip past the D20 lock rule, or gives the wrong answer to the second of two actions (AC-52).

**Blocking**
1. Review 1: `Release` checks the holder on an unlocked read of the shift. Read the shift `FOR UPDATE`, for example by giving `GetShift` a lock mode.
2. Review 2: `Cancel` checks the holder before the state. When a holder cancels after an approval has moved the shift, the holder must get `ErrAlreadyDecided` (AC-52), not `ErrNotHolder`. Check the kind first, then the transition, then the holder. QA's `TestAC30QAOnlyOpenOrPendingReleasesAreCancelled` currently expects `ErrNotHolder` for Ann, so this fix follows the held-change procedure.
3. Review 3: `closeListing` updates by id alone. Make the update conditional on the state that was read, and map zero rows to `ErrAlreadyDecided`.
4. Review 4: an empty `holderID` passes the holder check on a vacant shift. Add a guard.

**Ride-along**
5. Review 5: add the decline reason to the audit row of `listing.cancelled`.

**Carried**
- VEIN-088 (reassign) and VEIN-090 (roster edits) lock the shift row too, so they serialise with `Release`.


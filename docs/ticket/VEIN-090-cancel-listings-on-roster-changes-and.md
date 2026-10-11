---
id: VEIN-090
title: Cancel listings on roster changes and deactivation
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 9)
acs: [AC-16, AC-17, AC-54]
deferred: []
depends_on: [VEIN-089]
status: dev
---

# VEIN-090 — Cancel listings on roster changes and deactivation

## Goal

Trades follow changes made elsewhere (D11, D14).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-16 | Task 9 of plan 8 | — |
| AC-17 | Task 9 of plan 8 | — |
| AC-54 | Task 9 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 9.

- **`trade.ShiftsChanged`** cancels the active listings of changed or
  removed shifts (reason `shift_changed`), declines their requests and
  tells everyone involved. The roster routes call it before changing or
  removing a shift, and a re-import before it removes shifts (AC-16,
  AC-17).
- **`trade.Deactivated`** withdraws the person's live requests
  (`requester_inactive`), cancels their listings (`holder_inactive`), and
  flags each future shift they hold to the nearest Roster Managers
  (`shift.flagged`, AC-54). `PUT /people/{id}/active` calls it when it
  deactivates.

- Carried from VEIN-085 review 1: lock the shift row (FOR UPDATE) before changing its holder or content, so the change serialises with Release.

- Carried from VEIN-087 review 2: lock in the order org, then shift, then listing.

- Carried from VEIN-087 review 9: a roster that goes back to Draft cancels its active and pending listings; otherwise Approve and Reject read the shift as missing and the listing can never be decided. Test it.

## Implementation

### Round 1

VEIN-090 is done and committed, and all checks passed. No QA acceptance file needed to change, so nothing is held back and there is no held diff.

**Commits:** `04be18e` VEIN-090 feat: cancel listings on roster changes and deactivation

**Files:**
- /home/user/Vein/src/server/internal/trade/changes.go (new)
  - `ShiftsChanged(ctx, tx, actorID, shiftIDs, now) (int, error)`
  - `BackToDraft(ctx, tx, actorID, rosterID, now) (int, error)`
  - `Deactivated(ctx, tx, actorID, personID, now) (Deactivation, error)` and the `Deactivation{Withdrawn, Cancelled, Flagged}` type
  - helpers `cancelActive`, `withdrawAll`, `cancelHeld`, `flagHeld`
- /home/user/Vein/src/server/internal/trade/changes_test.go (new)
- /home/user/Vein/src/server/internal/httpapi/trade_changes_test.go (new)
- /home/user/Vein/src/server/internal/trade/reassign.go: `expireFor` now calls a general `closeFor(ctx, tx, actor, l, s, e Event, reason, now)`. That function closes the listing through `closeListing` and records `request.declined` for each live request. Cancelling a listing reuses it.
- /home/user/Vein/src/server/internal/trade/request.go
  - `Withdraw` now hands its work to a new helper, `withdrawRequest(…, actor, l, s, r, reason, now)`, which `Deactivated` also uses. It closes the request, tells the holder or the vacancy's approvers, records `request.withdrawn` (with `reason` only when there is one, so Withdraw's audit record is unchanged), and calls `reopen` when the request was picked.
  - Added `DeclinedShiftChanged = "shift_changed"` and `DeclinedHolderInactive = "holder_inactive"`. The `DeclinedCancelled` comment now says AC-30 only.
- /home/user/Vein/src/server/internal/trade/state.go: the lock-order paragraph now covers ShiftsChanged, BackToDraft and Deactivated.
- /home/user/Vein/src/server/internal/trade/decide.go: the `KeepsWrites` doc now says ShiftsChanged, BackToDraft and Deactivated have no refusals that carry writes. The list of kept errors is unchanged.
- /home/user/Vein/src/server/internal/httpapi/rosters.go: `changeShift` and `removeShift` now lock the shift with `roster.LockShift` (FOR UPDATE) right after the org lock. They call `trade.ShiftsChanged` before `roster.Change` and `roster.Remove`. A change that changes nothing returns early and leaves the listing open.
- /home/user/Vein/src/server/internal/httpapi/roster_import.go: `writeImport` calls `trade.ShiftsChanged` on the removed shifts before `roster.Remove`.
- /home/user/Vein/src/server/internal/httpapi/people.go: `setPersonActive` calls `trade.Deactivated` when a deactivation actually changed the person.

**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- `vein_scratch_%` roles and databases left → 0 and 0
- Before the code was written: `go vet ./internal/trade` failed with `undefined: trade.ShiftsChanged`, and the three API tests failed on listings left open.

**Tests:**
- trade:
  - `TestAC17AChangeCancelsTheShiftsListing`: requests declined as `shift_changed`, Ann, Cat, Dee and Pat told, Oli not told, and the cancellation and each decline audited as Oli's.
  - `TestAC17RemovingAListedShiftTellsEveryoneFirst`
  - `TestAC17ARosterBackToDraftCancelsItsListings`: the carried note. Open and pending listings are cancelled, and another roster's listing stays open.
  - `TestAC17ShiftsChangedLocksTheShiftBeforeTheListing`
  - `TestAC54DeactivationSettlesThePersonsTrades`: the picked request is withdrawn with `requester_inactive` and Cat's listing reopens; Dee's request is declined with `holder_inactive`; only future shifts are flagged, to Rosa and not Oli; the holder is kept.
  - `TestAC54DeactivatedLocksTheShiftBeforeTheListing`
- httpapi:
  - `TestAC17EditingAListedShiftCancelsTheListing`
  - `TestAC17AnUnchangedShiftKeepsItsListing`
  - `TestAC54DeactivatingAPersonCancelsTheirListings` (also checks Rosa is flagged)
  - `TestAC17AReImportThatRemovesAListedShiftCancelsItsListing` (AC-16/AC-17)

**Plan deviations:**
1. **Lock order.** The plan's `ShiftsChanged` locked the listing without first locking the shift. It now takes `org.LockOrg`, then `roster.LockShift`, then the listing. `Deactivated` takes the org lock, then for each request or listing locks its shift, then the listing. It re-reads the request under the listing lock and re-checks the holder under the shift lock.
2. **Current signatures.** The plan's code used the old `unpick(ctx, tx, l)`, a hand-rolled withdraw and `closeListing` with no per-request audit. These became the shared `withdrawRequest` (which includes `reopen`) and `closeFor`.
3. **The plan's constant block moved.** The two new decline reasons live next to the other `Declined*` constants in request.go.
4. **Flag routing leaves the deactivated person out.** `flagHeld` routes `roster.manage` with the deactivated person excluded.
5. **Back to Draft.** The code has no path that unpublishes a roster; plan 4 left unpublishing out on purpose. So I added `trade.BackToDraft(ctx, tx, actorID, rosterID, now)`, which whatever puts a roster back to Draft must call first in the same transaction. The test calls it and then sets the status to draft in SQL. Nothing in the app calls it yet.
6. **One decline reason for both cases.** `BackToDraft` uses `shift_changed`, so the app does not need a new reason to translate.
7. **Extra changed files.** decide.go and state.go changed (docs only), and reassign.go and request.go changed (refactor). The plan does not list these four.

**Not done:**
- Nothing in the app calls `BackToDraft` yet; a future unpublish route or job must call it.
- The roster routes return any `ShiftsChanged` error as is and roll back. No new HTTP error mapping was needed.


## QA

### Round 1

**Verdict:** PASS

The full suite passes and no tests are skipped. The coverage check passes. All 9 acceptance tests I added pass, and none of them found a bug.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- `go test -count=1 -json ./internal/trade/ ./internal/httpapi/` → 0 skip events
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-090 --check --list-tests` → exit 0
- Leftover `vein_scratch_%` roles and databases → 0 and 0
- Postgres at 127.0.0.1:55432 was already running.

**Tests added:** commit `1158ac2` ("VEIN-090 test: acceptance tests for AC-16, AC-17, AC-54"). Only these two test files are in it.
- In /home/user/Vein/src/server/internal/trade/changes_qa_acceptance_test.go:
  - `TestAC17QAShiftsChangedLeavesClosedListingsAlone` (subtests for a cancelled listing, no second notice, an empty list)
  - `TestAC17QAChangingAListedVacancyTellsItsApprovers`
  - `TestAC17QAAnotherOrganisationsShiftIsNotFound`
  - `TestAC54QADeactivationWithdrawsAVacancyRequest`
  - `TestAC54QADeactivationLeavesClosedTradesAlone` (2 subtests)
- In /home/user/Vein/src/server/internal/httpapi/trade_changes_qa_acceptance_test.go:
  - `TestAC17QAEditingAListedShiftTellsTheRequester`
  - `TestAC17QARefusedChangeKeepsTheListing`
  - `TestAC16QAReImportThatKeepsAListedShiftKeepsItsListing`
  - `TestAC54QADeactivatingTwiceFlagsOnce` (with a reactivation subtest)

| AC | Tests | Result |
|---|---|---|
| AC-16 | Developer: `TestAC17AReImportThatRemovesAListedShiftCancelsItsListing`. QA: `TestAC16QAReImportThatKeepsAListedShiftKeepsItsListing` (a re-import that keeps the listed shift leaves the listing open and tells no one). Earlier tickets' AC-16 tests still pass. 37 tests in total. | pass |
| AC-17 | Developer: `TestAC17AChangeCancelsTheShiftsListing`, `TestAC17RemovingAListedShiftTellsEveryoneFirst`, `TestAC17ARosterBackToDraftCancelsItsListings`, `TestAC17ShiftsChangedLocksTheShiftBeforeTheListing`, `TestAC17EditingAListedShiftCancelsTheListing`, `TestAC17AnUnchangedShiftKeepsItsListing`. QA: the four AC-17 tests above. They show that an edit over the API declines the request as `shift_changed` and tells both the holder and the requester, but not the manager who made the edit. A refused edit (409 `shift_overlap`) leaves the listing open. A listing that is already closed, or a shift with no listing, is left alone. A vacancy's approver is told when it is cancelled. Another organisation's shift returns `db.ErrNotFound` and its listing stays open. 31 tests in total. | pass |
| AC-54 | Developer: `TestAC54DeactivationSettlesThePersonsTrades`, `TestAC54DeactivatedLocksTheShiftBeforeTheListing`, `TestAC54DeactivatingAPersonCancelsTheirListings`. QA: the AC-54 tests above. They show that a request for a vacancy is withdrawn with `requester_inactive`, the approver is told, and the vacancy stays open. Requests and listings that are already closed are not touched again. A person with nothing to settle gives an empty `Deactivation`. Deactivating someone twice over the API flags their shifts once, and reactivating flags nothing. 15 tests in total. | pass |

**Regressions:** None.
**Coverage check:** `Check: PASS` (pass 3 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)
**Line coverage** (from `-cover`, for information only): trade 82.3%, httpapi 87.7%, roster 85.4%, people 91.3%, notice 78.3%, cmd/vein-api 98.2%. Every other package is between 74.8% and 100%.

**Notes (not blocking):**
- `src/web/test-results/vitest.json` dates from Oct 10. I did not re-run Vitest, because this ticket changes no web code. The script read that file as it was.
- As the ticket's own notes say, nothing in the app calls `trade.BackToDraft` yet, because there is no unpublish route. So far only a direct test proves the carried note about a roster going back to Draft.


## Feedback

### Round 1

QA verdict: PASS (1158ac2, 9 tests). The code review found 7 items: 2 block this ticket, 2 ride along, and 3 are recorded.

**Blocking**
1. Review 1: the new shift-first paths can deadlock with listing-only actions. `roster.LockShift` takes `FOR UPDATE`, which conflicts with the `FOR KEY SHARE` that a notice insert's foreign key takes on the shift. So a Pick (or Cancel, Withdraw, MakeRequest) holding the listing and inserting a notice, against `ShiftsChanged` or `Deactivated` holding the shift and waiting for the listing, ends in a 40P01. Make `LockShift` take `FOR NO KEY UPDATE`, and prove it with a concurrent test (a listing-only action inserting a notice while the shift is held).
2. Review 2: the same cycle on the person row. `people.SetActive` locks the person `FOR UPDATE`, then `Deactivated` waits for a listing whose holder's action inserts a notice for that person. Use `FOR NO KEY UPDATE`.

**Ride along**
- Review 3: keep `trade.Deactivated`'s counts and put withdrawn, cancelled and flagged in the `person.deactivated` audit record's after state.
- Review 4: count a shift as flagged only when someone was told, and leave the acting admin out of the flag notice, as every other notice in this change does.

**Recorded, not taken**
- Review 5: `BackToDraft` has no caller because the app has no unpublish path; it stays, as the carried note asked. Whatever adds unpublish must call it first.
- Review 6: `removeShift` has no traded-shift guard, unlike import, and removing a traded shift cascades its `trade_decisions` rows, which lowers that month's trade quota count. This was already so before this ticket. Recorded for the story review.
- Review 7: after a removal, a `trade.cancelled` notice has no shift (`shift_id` set NULL by design in 0019), so the recipient sees no date, and a cancel because of a change looks like a holder's own cancel. Recorded for the story review and the notice screens.


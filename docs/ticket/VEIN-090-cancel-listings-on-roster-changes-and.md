---
id: VEIN-090
title: Cancel listings on roster changes and deactivation
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 9)
acs: [AC-16, AC-17, AC-54]
deferred: []
depends_on: [VEIN-089]
status: qa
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

Pending.

## Feedback

None yet.

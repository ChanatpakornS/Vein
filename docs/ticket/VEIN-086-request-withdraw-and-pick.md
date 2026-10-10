---
id: VEIN-086
title: Request, withdraw and pick
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 5)
acs: [AC-28, AC-29, AC-41, AC-52, AC-53]
deferred: []
depends_on: [VEIN-085]
status: qa
---

# VEIN-086 — Request, withdraw and pick

## Goal

The requester's and the holder's actions, each with the rules (D4).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-28 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-29 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-41 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-52 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-53 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 5.

- **`trade.MakeRequest`** checks the trade on the requester's schedule
  after it; a Block refuses with `ErrBlocked` and the report (AC-41). It
  refuses the holder (`ErrOwnShift`), an inactive person, a passed cutoff,
  a second live request (`ErrAlreadyRequested`, AC-28) and a person an
  approver rejected for the listing (`ErrRejectedBefore`, AC-39). The
  holder, or a vacancy's approvers, are told.
- **`trade.Withdraw`** withdraws a live request; a picked one's listing
  returns to open (AC-28).
- **`trade.Review`** returns the live requests with their results now, and
  first declines, with the reason, every request whose requester is no
  longer active or eligible (AC-53, D6). It writes, so it takes the lock.
- **`trade.Pick`** rechecks, then moves the listing to pending and tells
  the picked requester and the routed approvers (AC-29, AC-33). A request
  just declined returns `ErrNotEligible`; a Block, `ErrBlocked`.
- A pick racing a withdrawal: the second finds the state moved (AC-52).

- Carried from VEIN-082 reviews 2, 4 and 9: refuse a rejected requester (ErrRejectedBefore); withdraw under the listing lock so a pick/withdraw race leaves no pending listing with a withdrawn pick; decline requires a reason.

- Carried from VEIN-083 review 2: when Approvers for the decision is empty (e.g. the sole Org Admin is the holder), Pick refuses with a clear error instead of leaving the listing pending with nobody told.

## Implementation

### Round 1

All four review notes are in and tested, the checks below pass, and the work is in one commit.

**Commits:** `f85253d` VEIN-086 feat: request, withdraw and pick

**Files:**
- /home/user/Vein/src/server/internal/trade/request.go (new)
- /home/user/Vein/src/server/internal/trade/request_test.go (new)
- /home/user/Vein/src/server/internal/trade/release.go (changed)
- /home/user/Vein/src/server/internal/trade/export_test.go (changed)

**Checks** (run in `src/server`, Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok (trade 9.7s)
- Query of `pg_roles` and `pg_database` for `vein_scratch_%` → no rows, so nothing was left behind
- Mutation check: I removed each of three guards in turn (the empty-approvers check in Pick, the decline-reason check in closeRequest, and the re-read under the lock in Withdraw). Each time its test failed, and I restored the file afterwards.

**How each review note was handled:**
- **Rejected requester:** `ErrRejectedBefore` is implemented as the plan has it. `TestAC28ARejectedRequesterCannotRequestAgain` adds a rejected request directly in the table. Cat is then refused and Dee still gets in.
- **Withdraw under the listing lock:** Withdraw takes the lock, then reads the request again. `unpick` now changes the listing only if it is still pending with that picked request; otherwise it returns `ErrAlreadyDecided`.
  - The plan's race (withdraw first, then pick) still gives `ErrAlreadyDecided`.
  - New `TestAC52AWithdrawalAfterAPickReopensTheListing` runs the reverse: pick first, withdraw second. The withdrawal waits for the pick, then reopens the listing with nothing picked, and the request ends withdrawn.
- **Decline needs a reason:** `closeRequest` cleans the reason with `cleanReason` and refuses a decline with none (`ErrReasonRequired`). I added the same guard to `closeListing` in release.go, after its `Next` check. `TestAC53ADeclineNeedsAReason` tries an empty and a whitespace-only reason on both paths, through a new `trade.CloseRequest` test hook. Nothing changes in either case.
- **Nobody can decide:** new `ErrNoApprover`. Pick works out the approvers before it writes anything, and refuses when the list is empty. In `TestAC29APickNobodyCanDecideIsRefused`, Eve releases a Ward 3A shift and Oli, the sole Org Admin, requests it. Eve's pick is refused, the listing stays open, the request stays active and Oli is not told.
- **Also added:** `TestAC29APickRechecksTheRequest` covers the ticket bullets for `ErrBlocked`, with the report on a pick, and `ErrNotEligible`, where the decline stays committed.

**Plan deviations:**
1. **MakeRequest and Pick read the shift with `publishedShift`** instead of `roster.GetShift`, so a Draft's shift reads as missing. They do not lock the shift: D20 asks only for the listing lock here, and locking listing then shift would be the reverse of Release's order. Withdraw and Review keep `roster.GetShift`.
2. **Holder checks use `isHolder`** instead of `strings.EqualFold`, so an empty ID is never the holder. Withdraw also refuses an empty requester ID.
3. **Pick checks in the order kind and state, then holder,** matching VEIN-085's Cancel. A single `Next(…, EventPick)` call returns `ErrWrongKind` for a vacancy and `ErrAlreadyDecided` for a listing that has moved on. So the old holder picking after an approval gets `ErrAlreadyDecided`.
4. **Pick refuses with `ErrNoApprover` before the recheck.** The approvers are worked out up front, so that refusal writes nothing.
5. **`unpick` takes the picked request's ID** and changes the listing only if it is still pending with that request (see the lock note above).
6. **`recheck` calls `c.reset()` after each decline,** as VEIN-084's checker contract requires after a write. It records `request.declined` through `record()` instead of calling `audit.Record` directly; the fields are the same.
7. **The `request.withdrawn` audit "before" state is the real state** (`active` or `picked`), not the plan's literal `"live"`.
8. **release.go is changed, though the plan's file list names only request.go:**
   - `closeListing` now has the reason guard.
   - `Cancel` passes `DeclinedCancelled` instead of the literal `"listing_cancelled"`; the value is the same.
9. **Test changes from the plan:**
   - The plan's tests are kept word for word, including its AC-25, AC-26 and AC-54 subtest names.
   - export_test.go gains a `CloseRequest` hook so the decline-reason test can call `closeRequest`.

**Not done:** None. No packages added; nothing pushed.


## QA

Pending.

## Feedback

None yet.

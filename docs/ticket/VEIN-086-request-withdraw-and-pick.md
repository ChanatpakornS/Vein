---
id: VEIN-086
title: Request, withdraw and pick
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 5)
acs: [AC-28, AC-29, AC-41, AC-52, AC-53]
deferred: []
depends_on: [VEIN-085]
status: done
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


### Round 2

I fixed all three blocking items and committed them in one commit. None of the fixes conflicts with QA's tests: QA's file is untouched and passes, so nothing was held back and there is no held diff.

**Commits:** `9ffecbf` VEIN-086 fix: refuse undecidable vacancy requests, tell approvers on reopen, guard request state

**Files:**
- /home/user/Vein/src/server/internal/trade/request.go
- /home/user/Vein/src/server/internal/trade/state.go
- /home/user/Vein/src/server/internal/trade/export_test.go
- /home/user/Vein/src/server/internal/trade/request_round2_test.go (new)

**Checks** (run in `src/server`, this round):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok (trade 14.1s)
- Query of `pg_roles` and `pg_database` for `vein_scratch_%` → exit 0, no rows
- Each new test failed for the expected reason before its fix. I then removed each guard in turn: the empty-approver check in MakeRequest, the live-state guard in closeRequest, the active-state guard on the update to picked, and the reopen notice and audit record. Every removal made the new tests fail. `request.go` is back to the committed version.

**Feedback addressed:**
- **1. A vacancy request nobody can decide is accepted.** MakeRequest now works out a vacancy's approvers before the rule check and the insert, and returns `ErrNoApprover` when there are none.
  - Test: `TestAC28AVacancyRequestNobodyCanDecideIsRefused`. Oli requests a Ward 3A vacancy, gets `ErrNoApprover`, and no request row is stored.
- **2. No one is told when a pending listing reopens.** There is a new helper, `reopen(ctx, tx, actor, tree, l, s, r, kind)`. It calls `unpick`, tells the routed approvers (`Approvers(tree, s.UnitID, s.HolderID, r.RequesterID)`), and records `listing.reopened` with before `{state: pending, requestId}` and after `{state: open}`.
  - Withdraw uses it with `KindTradeWithdrawn` and the requester as actor. recheck uses it with `KindTradeDeclined` and actor `vein`.
  - Withdrawing a vacancy request now tells the vacancy's approvers instead of the empty holder.
  - Tests: `TestAC28APendingListingReopensWithItsApproversTold` covers withdraw, recheck decline, and an unpicked withdrawal that reopens nothing. `TestAC28AVacancyWithdrawalTellsTheApprovers` covers the vacancy case.
- **3. closeRequest and the update to picked have no state guard.**
  - closeRequest returns a wrapped `errNotClosed` for a target that is not a closed state; there is a new `RequestState.Closed()` in state.go.
  - Its UPDATE now has `AND state IN ('active','picked')`, and no rows maps to `ErrAlreadyDecided`.
  - The update to picked moved into `pickRequest`, with `AND state = 'active'` and a RowsAffected check that returns `ErrAlreadyDecided`.
  - Test: `TestAC52ARequestIsClosedOnlyWhileLive`. Rejecting a withdrawn request is refused, the request stays withdrawn, and Cat may still request again. Closing into active, picked or an unknown state is refused. Picking a withdrawn request is refused.

**Plan deviations:**
- `unpick` now returns `(State, error)`, so `reopen` can record the state it moved to. Only `reopen` calls it. The signatures you asked me to keep (lock, closeListing, closeRequest, publishedShift) are unchanged.
- In Withdraw and recheck, the request is now closed before the listing is reopened, so the audit order is `request.withdrawn` or `request.declined`, then `listing.reopened`. In recheck, `c.reset()` now runs after the reopen, which is the last write.
- There is no notice kind for "reopened", and adding one would need a migration. So approvers get the existing `trade.withdrawn` or `trade.declined` kind.
- export_test.go gains two hooks so the tests can reach the unexported code: `ErrNotClosed` (an alias of `errNotClosed`) and `PickRequest`.
- In MakeRequest, a vacancy with no approver returns `ErrNoApprover` before the rule check. A request that is both blocked and undecidable therefore gets `ErrNoApprover`, not `ErrBlocked` with the report. Pick does the same: it finds the approvers before the recheck.

**Not done:** Review 4 (Pick's declines and committing on error) was carried to VEIN-091, as instructed. No packages added; nothing pushed.

## QA

### Round 1

**Verdict:** PASS

Everything passed and nothing was skipped. The new test file passed 3 times in a row under `-race`, so I saw no flakiness. One of my own first assertions was wrong and I corrected it (see Notes).

**Commands** (run in `/home/user/Vein/src/server` unless marked):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=3 -run 'QA|AC52|AC28|AC29|AC53' ./internal/trade/` → exit 0 (flakiness check)
- From the repo root, `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-086 --check [--list-tests]` → exit 0
- Query of `pg_roles` and `pg_database` for `vein_scratch_%` → exit 0, no rows, so nothing was left behind

**Tests added:** commit `8b00208`, in `/home/user/Vein/src/server/internal/trade/request_qa_acceptance_test.go`. This is the only file in the commit. Nothing pushed, no packages added.
- `TestAC28QARequestRefusals`
- `TestAC28QAAnotherOrganisationsListingIsNotFound`
- `TestAC28QAWithdrawOnlyBeforeApproval`
- `TestAC28QAVacancyRequestTellsTheApprovers`
- `TestAC29QAPickRefusals`
- `TestAC41QABlockOnRecheckDoesNotDecline`
- `TestAC53QARankChangeDeclinesWithTheReason`
- `TestAC53QAInactivePickedRequesterReopensTheListing`
- `TestAC52QATwoPicksAtOnce`
- `TestAC52QATwoRequestsAtOnce`
- `TestAC52QAWithdrawalAfterADeclineIsAlreadyDecided`

| AC | Tests | Result |
|---|---|---|
| AC-28 | Developer: `TestAC28APersonRequestsAListing/*`, `TestAC28ARejectedRequesterCannotRequestAgain/*`. QA: `TestAC28QARequestRefusals/AC-28/an inactive person cannot request, and nothing is written`, `.../a pending listing takes no new request`, `TestAC28QAAnotherOrganisationsListingIsNotFound/*` (request, withdraw and pick from another org all give db.ErrNotFound and change nothing), `TestAC28QAWithdrawOnlyBeforeApproval/*` (empty ID, holder, approved request), `TestAC28QAVacancyRequestTellsTheApprovers` | pass (73 tests) |
| AC-29 | Developer: `TestAC29TheHolderPicksARequest/*` (✅/⚠️/🔶 with detail, pending, Sam and Pat told), `TestAC29APickNobodyCanDecideIsRefused`, `TestAC29APickRechecksTheRequest`. QA: `TestAC29QAPickRefusals/*` (another listing's request, withdrawn request, empty holder, after the cutoff; listing stays open and nobody is told) | pass (48 tests) |
| AC-41 | Developer: Block refuses the request (Eve) and the pick. QA: `TestAC41QABlockOnRecheckDoesNotDecline/*` (Block on recheck keeps the request live and undeclined; the blocked pick leaves the listing open; with the rule Off the rule is not checked and the pick goes through), `TestAC28QARequestRefusals/AC-41/a blocked request writes no request and tells the holder nothing` | pass (71 tests) |
| AC-52 | Developer: `TestAC52APickAndAWithdrawal`, `TestAC52AWithdrawalAfterAPickReopensTheListing/*`. QA: `TestAC52QATwoPicksAtOnce` (second gets ErrAlreadyDecided, first stands), `TestAC52QATwoRequestsAtOnce` (second gets ErrAlreadyRequested, one row), `TestAC52QAWithdrawalAfterADeclineIsAlreadyDecided` | pass (372 tests) |
| AC-53 | Developer: `TestAC53ARequestNoLongerEligibleIsDeclined/*` (boundary change), `TestAC53ADeclineNeedsAReason/*`, `TestAC29APickRechecksTheRequest/AC-53/...`. QA: `TestAC53QARankChangeDeclinesWithTheReason/*` (rank change gives not_eligible with closed_at; others stay live; audited; a second review does not decline or notify again), `TestAC53QAInactivePickedRequesterReopensTheListing` | pass (17 tests) |

**The four carried review items are each covered:**
1. **Rejected requester gets ErrRejectedBefore:** `TestAC28ARejectedRequesterCannotRequestAgain` covers it.
2. **Withdraw under the listing lock:** covered in three orders.
   - Withdraw first, then pick: `TestAC52APickAndAWithdrawal`.
   - Pick first, then withdraw, which reopens the listing with nothing picked: `TestAC52AWithdrawalAfterAPickReopensTheListing`.
   - QA's new order, a Review decline first, then a withdraw that gets ErrAlreadyDecided: `TestAC52QAWithdrawalAfterADeclineIsAlreadyDecided`.
3. **Decline requires a reason:** `TestAC53ADeclineNeedsAReason` tries empty and whitespace-only reasons on both closeRequest and closeListing.
4. **Empty approvers gives ErrNoApprover:** `TestAC29APickNobodyCanDecideIsRefused` shows the listing stays open, the request stays active and nobody is told.

**Decided default, question 2:** `TestAC41QABlockOnRecheckDoesNotDecline` confirms that only an inactive requester or an eligibility failure declines. A Block failure stays live with its result.

**Blocking findings:** None
**Regressions:** None
**Coverage check:** `Check: PASS` (pass 5 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)
**Line coverage** (reported, not a gate): trade 84.8%, cmd/vein-api 98.1%, httpapi 87.9%, rules 92.6%, roster 85.0%, notice 78.3%, people 91.3%, db 90.5%, org 94.0%, rbac 74.8%, eligibility 96.1%. Every other package is between 74.2% and 100%.

**Notes:**
- I first expected a deactivated requester whose picked request is declined to get a TradeDeclined notice. That assertion failed, but by design: `notice.About` tells active people only (`/home/user/Vein/src/server/internal/notice/notice.go:99-119`). I replaced it with a check that a `request.declined` audit row exists. AC-53 asks for "declined with the reason", which the test still checks.
- Not a blocker: a person whose earlier request was declined (for example as not eligible) may request the same listing again. The story is silent on this, so I did not test it.


## Feedback

### Round 1

QA verdict: PASS (8b00208, 11 tests). All four carried review items are covered. The code review found 4 issues, and 3 of them block this ticket.

**Blocking**
1. Review 1: a vacancy request that nobody can decide is accepted and nobody is told. `MakeRequest` must refuse it with `ErrNoApprover` before the insert, the same way `Pick` does.
2. Review 2: when a pending listing goes back to open (a withdrawal or a recheck decline of the picked request), the routed approvers are not told, and no listing event is recorded. Use one helper that notifies them and records `listing.reopened` (pending → open). Withdrawing a vacancy request should also tell its approvers.
3. Review 3: `closeRequest` has no state guard. Add `AND state IN ('active','picked')`, map no rows to `ErrAlreadyDecided`, and refuse a target state that is not closed. Guard the update that sets `picked` the same way.

**Carried**
- Review 4 goes to VEIN-091. Pick writes the AC-53 declines and then returns `ErrNotEligible`. The plan's `keepDeclines` in Task 10 commits despite that error. Check that it covers Pick and Review, and test that at the handler level.

**Non-blocking, recorded**
- A request declined as not eligible may be made again. The story says nothing about this.

### Round 2

Verified by the orchestrator at `9ffecbf`. All three blocking items are fixed, with tests, and QA's acceptance file is unchanged and passes.

- `gofmt -l .` printed nothing, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` all 21 packages ok
- `ac_coverage.py --ticket VEIN-086 --check`: pass 5, fail 0, Check: PASS
- No `vein_scratch_%` roles or databases left

No blocking items remain. Recorded for the story review: approvers of a reopened listing get the existing `trade.withdrawn` or `trade.declined` notice kind, since no "reopened" kind exists.

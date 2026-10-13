---
id: VEIN-087
title: Approve, override and reject
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 6)
acs: [AC-15, AC-35, AC-36, AC-37, AC-38, AC-39, AC-52, AC-55]
deferred: []
depends_on: [VEIN-086]
status: done
---

# VEIN-087 — Approve, override and reject

## Goal

The approver's decision (D3, D4, D8, D20).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-15 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-35 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-36 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-37 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-38 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-39 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-52 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-55 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 6.

- **`trade.Approve`** takes the organisation's lock, then the listing's,
  refuses a party (`ErrConflict`, AC-34) and a request that is not the
  picked one, rechecks (AC-36), and then:
  - a Block refuses with `ErrBlocked` (AC-38);
  - an Override needs `Decision.Override` (`ErrOverrideRequired`), the
    Rule Override permission (`ErrOverrideNotAllowed`) and a reason
    (AC-37);
  - a decision at or after the cutoff expires the listing and returns
    `ErrExpired` (AC-55).
  It hands the shift to the taker (`roster.Hand`, which keeps the track
  and minimum rank, AC-15), declines the other requests as taken, keeps
  the decision with its results, tells the parties, and sends an FYI to
  the taker's home approvers when the home differs (AC-35).
- **`trade.Reject`** rejects the picked request with an optional reason;
  the listing returns to open and the other requests stay (AC-39).
- A vacancy's approval is its pick (AC-32).

- Carried from VEIN-082 reviews 1 and 3: Approve and Reject compare the request ID the approver saw with picked_request_id under the listing lock; the decision's shift and taker are checked against the listing and request in Go.

- Carried from VEIN-084 review 2: if a check reuses the checker after a decision write in the same transaction, call its reset first.

## Implementation

### Round 1

**Commits:** `b4af0eb` VEIN-087 feat: approve, override and reject
**Files:**
- /home/user/Vein/src/server/internal/trade/decide.go (new)
- /home/user/Vein/src/server/internal/trade/decide_test.go (new)
- /home/user/Vein/src/server/internal/roster/store.go (adds `roster.Hand`)
- /home/user/Vein/src/server/internal/trade/export_test.go (adds `ErrMismatch` and `WriteDecision` test hooks)
- /home/user/Vein/src/server/internal/trade/request.go (doc comment on `reopen` only)

**Checks** (all run from src/server in this round):
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, 21 of 21 packages ok, no FAIL or SKIP.
- `vein_scratch_%` roles and databases left over → 0 and 0.

**Plan deviations:**
- **Lock order (VEIN-086 review note).** Approve takes `org.LockOrg`, then the shift, then the listing. It reads the listing unlocked first to learn its shift ID, which never changes, then calls `lockPublishedShift`, then `lock`. That is the order Release uses (shift, then listing), so the two cannot deadlock. Reject uses the same `decidable` path, so it locks in the same order. A regression test, `TestAC52ApproveLocksTheShiftBeforeTheListing`, holds the shift lock in one transaction and starts Approve in another. While Approve waits, the first transaction locks the listing with `FOR UPDATE NOWAIT`, and that succeeds.
- **Published shifts only.** `decidable` uses `lockPublishedShift` rather than the plan's `roster.GetShift`, so a shift in a Draft roster reads as missing, as it does in Release and Pick.
- **Request check (VEIN-082 carried note).** Under the listing lock, a release's request must equal `picked_request_id` and be in state picked; a vacancy's must be active. Otherwise the call returns `ErrAlreadyDecided`. A request that belongs to another listing returns `db.ErrNotFound`.
- **Decision check in Go (VEIN-082 carried note).** `writeDecision` now takes the listing, shift and request themselves. It takes the holder from the shift as it was before the hand-over and the taker from the request. It returns `errMismatch` and writes nothing when the shift is not the listing's or the request is another listing's (`TestWriteDecisionChecksItsParts`). It also sets `decided_at` to `now` instead of the database default, and returns a JSON error instead of ignoring it.
- **Listing updates are guarded.** Approve's update to approved has `AND state = <state read>` and returns `ErrAlreadyDecided` when no row changes. Reject uses the existing `unpick` (guarded) instead of the plan's raw UPDATE. The `reopen` doc comment now says Reject unpicks itself and records `listing.rejected`; before, it claimed every path back to open goes through `reopen`.
- **Who gets notices.**
  - Reject also tells the other approvers the pick was routed to, leaving out the one who rejected.
  - The AC-35 FYI leaves out the approver who decided, as well as the taker.
- **Checker reset (VEIN-084 note).** No `reset()` call was needed: Approve does not reuse the checker after any write. `recheck` already resets after each decline.
- **Tests beyond the plan's:**
  - Reject: a party gets `ErrConflict`; a request that is not the picked one gets `ErrAlreadyDecided`; a reject with no reason stores none.
  - AC-55: a Reject after the cutoff also expires the listing.
  - AC-52: an approval racing a rejection.
  - AC-53: an approval whose taker is no longer active gets `ErrNotEligible` and the listing reopens.
  - AC-35: a taker from the shift's own unit sends no FYI.
  - AC-32: the vacancy test uses the existing `f.vacancy` helper and also checks that the other request is declined as taken.

**Not done:** None. `roster.Hand` has no test of its own in the roster package; the trade tests cover it (AC-15, AC-36 and AC-32 check the holder, traded flag, rostered holder, track and minimum rank).


### Round 2

**Commits:** `069642d` VEIN-087 fix: keep-writes classifier, approval notices and audit, compare-and-set Hand
**Files:**
- /home/user/Vein/src/server/internal/roster/store.go
- /home/user/Vein/src/server/internal/roster/hand_test.go (new)
- /home/user/Vein/src/server/internal/trade/decide.go
- /home/user/Vein/src/server/internal/trade/decide_round2_test.go (new)
- /home/user/Vein/src/server/internal/trade/export_test.go
- /home/user/Vein/src/server/internal/trade/request.go (Pick doc comment only)
- /home/user/Vein/src/server/internal/trade/state.go (package doc only)

**Checks** (all run this round, from src/server):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages pass, including QA's decide and request acceptance tests, which are unchanged
- `psql` query for `vein_scratch_%` roles and databases → no rows, none left behind

**Plan deviations:**
- **Hand's signature:** it is now `roster.Hand(ctx, tx, id, fromID, holderID, at)`, where `fromID` is `""` for a vacant shift. On no rows it checks whether the shift exists: a missing shift returns db.ErrNotFound, and a changed holder returns a new `roster.ErrHolderChanged`. A new internal `trade.hand` maps ErrHolderChanged to ErrAlreadyDecided.
  - Approve cannot hit that mapping through the public API, because it holds the locks. So I test it through an `export_test.go` wrapper (`trade.Hand`) that is given a stale shift.
- **Who counts as "the other routed approvers":** I compute them the way Pick and MakeRequest routed the trade, `Approvers(s.UnitID, s.HolderID, r.RequesterID)`, then remove the decider.
  - Reject works differently: it passes the decider into the routing exclusion, so when Pat decides, routing falls through to Sam.
  - With my version, an approver the trade was never routed to is not told. The test pins this ("Pat approves: … no one else is told").
  - I left Reject as it is. It is outside this round's findings.
- **FYI exclusions:** the former holder is passed as a routing exclusion, as the review suggested. Because routing falls through to the next level, this can reach a higher unit's approver or an Org Admin. The routed approvers are filtered out of the result afterwards.
- **KeepsWrites:** it also returns true for refusals that come before any write, such as MakeRequest's ErrBlocked and Release's ErrReasonRequired, since committing then keeps nothing. Its doc comment explains this, and it is the one place that lists which errors carry writes. The Approve, `decidable` and Pick docs now point to it.

**Feedback addressed:**
- **Review 1 (errors returned after writes):**
  - Approve now runs `cleanReason` before `org.LockOrg` and `recheck`, and passes the cleaned reason to `overriding`.
  - New exported `KeepsWrites(err)` is true for ErrExpired, ErrNotEligible, ErrBlocked, ErrOverrideRequired, ErrOverrideNotAllowed and ErrReasonRequired, including when wrapped.
  - Tests: `TestAC55AC53KeepsWritesNamesTheRefusalsToCommit` (table), `TestAC37AnInvalidReasonWritesNothing` (failed before the fix: Dee was declined), `TestAC37ARefusedOverrideKeepsTheDeclines`.
- **Review 4 (other approvers not told):** after the parties' notice, Approve sends KindTradeApproved to the routed approvers minus the decider, for a release and a vacancy alike. Test: `TestAC36TheOtherApproversAreToldOfTheApproval`, which failed before the fix.
- **Review 5 (no audit for "taken" declines):** each request declined as taken now gets a `request.declined` record by the approver, with state going from its old state to declined and reason `listing_taken`. Test: `TestAC36ARequestDeclinedAsTakenIsAudited`, which failed before the fix.
- **Review 8 (Hand overwrote unconditionally):** Hand now only updates when `holder_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid`. Tests: `TestAC36HandComparesTheHolderItReplaces` in roster and `TestAC52AHolderChangedSinceTheCheckIsAlreadyDecided` in trade.
- **Review 2 (ride-along):** the trade package doc in `state.go` now has a lock-order paragraph: org, then shift, then listing. It also says a listing-first action reads the listing unlocked to find the shift.
- **Review 6 (ride-along):** the FYI leaves out `s.HolderID` and every routed approver. Test: `TestAC35TheFYILeavesOutTheHolderAndTheRoutedApprovers`, both subtests of which failed before the fix.
- **QA conflicts:** none. No QA assertion broke, so nothing is held back and no held diff was written.

**Not done:**
- The Carried items (reviews 3, 7 and 9, and review 2's sweep test), which belong to VEIN-088 to VEIN-092.
- Review 8's "path 2" (Hand to the current holder re-stamping `traded_at`) and "path 3" (no overlap check inside Hand) are not changed. The ticket asked only for compare-and-set.

## QA

### Round 1

**Verdict:** PASS

All eight ACs in the ticket are proven. The full suite passes with no skipped tests, the coverage check passes, and no scratch roles or databases remain.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, 21 of 21 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -count=1 -v ./... | grep -c -- "--- SKIP"` → 0 skips
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-087 --check --list-tests` → exit 0
- `vein_scratch_%` roles and databases left over → 0 and 0
- Postgres at 127.0.0.1:55432 was already running.

**Tests added:** 8 tests in `/home/user/Vein/src/server/internal/trade/decide_qa_acceptance_test.go`, commit `47505d8` ("VEIN-087 test: acceptance tests for AC-15, AC-36, AC-37, AC-38, AC-39, AC-52, AC-55"). Nothing was pushed, no production code was changed and no packages were added.
- `TestAC58QAAnotherOrganisationCannotDecide`: an approval or rejection made through another organisation gets `db.ErrNotFound`, and nothing changes.
- `TestAC55QAOneMinuteBeforeTheCutoffApproves`: an approval at 06:59, one minute before the cutoff, goes through.
- `TestAC36QAWarnFailureApprovesWithoutOverride`: a check that fails only at Warn still approves without an override, and the failure is saved with the decision.
- `TestAC37QAOverrideIsInTheAuditLog`: the audit log's `listing.approved` entry holds the override, the trimmed reason, and the holder before and after.
- `TestAC38QABlockShowsTheFailingCheck`: a rule tightened to Block after the pick refuses the approval, with or without an override. The returned report holds the failing Duty Block result, and the listing stays pending.
- `TestAC15QAMinimumRankStaysAfterASeniorTakesIt`: when a Senior RN takes an RN's shift, the shift keeps minimum rank RN and its track.
- `TestAC39QAInvalidReasonChangesNothing`: a reason of `MaxReason+1` characters gets `ErrInvalidReason` and changes nothing. A reason of exactly `MaxReason` is accepted.
- `TestAC52QAARejectionAfterAnApproval`: when a rejection races an approval that came first, it gets `ErrAlreadyDecided` and the approval stands.

| AC | Tests | Result |
|---|---|---|
| AC-15 | `TestAC36AnApproverApprovesATrade/AC-15/...`, `TestAC15QAMinimumRankStaysAfterASeniorTakesIt` | pass |
| AC-35 | `TestAC36AnApproverApprovesATrade/AC-35/...`, `TestAC35NoFYIForATakerOfTheSameUnit` | pass |
| AC-36 | `TestAC36AnApproverApprovesATrade/AC-36/*`, `TestAC36QAWarnFailureApprovesWithoutOverride`, `TestAC58QAAnotherOrganisationCannotDecide/AC-36/...`, `TestAC53AnApprovalRechecksThePick`, `TestAC32AVacancyRequestIsApproved` | pass |
| AC-37 | `TestAC37AC38OverridesAndBlocks/AC-37/*`, `TestAC37QAOverrideIsInTheAuditLog` | pass |
| AC-38 | `TestAC37AC38OverridesAndBlocks/AC-38/...`, `TestAC38QABlockShowsTheFailingCheck` | pass |
| AC-39 | `TestAC39AnApproverRejectsATrade/AC-39/*`, `TestAC39QAInvalidReasonChangesNothing`, `TestAC58QAAnotherOrganisationCannotDecide/AC-39/...` | pass |
| AC-52 | `TestAC52TwoApproversAtOnce`, `TestAC52AnApprovalAndARejectionAtOnce`, `TestAC52ApproveLocksTheShiftBeforeTheListing`, `TestAC36AnApproverApprovesATrade/AC-52/...`, `TestAC52QAARejectionAfterAnApproval` | pass |
| AC-55 | `TestAC55ADecisionAfterTheCutoffExpiresTheListing/AC-55/{approve,reject} at the cutoff`, `TestAC55QAOneMinuteBeforeTheCutoffApproves` | pass |

**Regressions:** None

**Coverage check:** `Check: PASS`

**Line coverage:** trade 83.2%, roster 81.9%, vein-api 98.1%, httpapi 87.9%, rules 92.6%, people 91.3%, org 94.0%, db 90.5%, audit 83.3%, notice 78.3%, rbac 74.8%. The remaining packages are between 74.2% and 100%.

**Not a finding, for the record:** two parts of these ACs depend on the caller, and the ticket defers both to the API (Task 11) and the screens (Task 14):
- `Decision.MayOverride` is set by the caller, so whether the approver really holds the Rule Override permission (AC-37) is not checked here.
- Approve and Reject do not check that the approver is one the listing was routed to (AC-33).

Both need covering when Task 11 is verified.


## Feedback

### Round 1

QA verdict: PASS (47505d8, 8 tests). The code review found 9 issues: 4 block this ticket, 2 ride along, and 3 are carried to later tickets.

**Blocking**
1. Review 1: errors returned after writes. Validate the reason (`cleanReason`) before `org.LockOrg` and `recheck`, so a bad reason writes nothing. Export one classifier, `KeepsWrites(err error) bool`, true for `ErrExpired` and `ErrNotEligible`, and document in one place which errors carry writes the caller must commit. Make Block and override refusals (`ErrBlocked`, `ErrOverrideRequired`, `ErrOverrideNotAllowed`, `ErrReasonRequired`) keep the recheck's AC-53 declines as well, and cover them in the classifier; test it.
2. Review 4: Approve does not tell the other routed approvers that the trade was decided. Tell them (leaving out the decider) with `KindTradeApproved`, for a release and a vacancy alike, as Reject does.
3. Review 5: the requests declined as taken on approval have no `request.declined` audit record. Record one per request, with the reason `taken`.
4. Review 8: `roster.Hand` is an unconditional UPDATE. Make it compare-and-set on the expected previous holder (`holder_id IS NOT DISTINCT FROM`), and return an error on no rows that Approve maps to `ErrAlreadyDecided`.

**Ride along**
- Review 2: add a "lock order: org, then shift, then listing" paragraph to the trade package doc or on `decidable`.
- Review 6: the AC-35 FYI leaves out the former holder and anyone already among the shift unit's routed approvers.

**Carried**
- Review 3 to VEIN-088: `writeDecision` must write an emergency reassignment (`outcome='reassigned'`, NULL listing and request IDs, reason required). Add outcome constants.
- Review 2 to VEIN-088, VEIN-089 and VEIN-090: follow the lock order org, then shift, then listing. Find the shift with an unlocked listing read, then lock the shift, then the listing. Test the sweep against Approve.
- Review 7 and QA's note to VEIN-092: the handler checks that the approver holds Approve Trade at the shift's unit (is among the routed approvers) and is active, and sets `MayOverride` only for a holder of Rule Override. Test both at the handler.
- Review 9 to VEIN-090: a roster that goes back to Draft cancels its active and pending listings, or they can never be decided.

### Round 2

Verified by the orchestrator at `069642d`. The four blocking items and both ride-along items are fixed, with tests, and QA's acceptance files are unchanged and pass.

- `gofmt -l .` printed nothing, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` all 21 packages ok
- `ac_coverage.py --ticket VEIN-087 --check`: pass 8, fail 0, Check: PASS
- No `vein_scratch_%` roles or databases left

No blocking items remain. Recorded for the story review: Reject tells approvers found by routing with the decider excluded (which can fall through to the next level), while Approve tells the approvers the trade was routed to, minus the decider. `roster.Hand` still re-stamps `traded_at` when handed to the current holder and does no overlap check of its own; the trade checks cover overlap.

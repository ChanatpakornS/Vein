---
id: VEIN-087
title: Approve, override and reject
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 6)
acs: [AC-15, AC-35, AC-36, AC-37, AC-38, AC-39, AC-52, AC-55]
deferred: []
depends_on: [VEIN-086]
status: qa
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


## QA

Pending.

## Feedback

None yet.

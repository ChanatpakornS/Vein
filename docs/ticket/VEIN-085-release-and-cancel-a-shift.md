---
id: VEIN-085
title: Release and cancel a shift
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 4)
acs: [AC-26, AC-27, AC-30, AC-14]
deferred: []
depends_on: [VEIN-084]
status: qa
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

Pending.

## Feedback

None yet.

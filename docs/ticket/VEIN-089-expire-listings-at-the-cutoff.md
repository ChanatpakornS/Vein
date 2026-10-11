---
id: VEIN-089
title: Expire listings at the cutoff
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 8)
acs: [AC-31, AC-56]
deferred: []
depends_on: [VEIN-088]
status: qa
---

# VEIN-089 — Expire listings at the cutoff

## Goal

Listings expire on time without anyone acting (D9).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-31 | Task 8 of plan 8 | LINE → Plan 9 |
| AC-56 | Task 8 of plan 8 | LINE → Plan 9 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 8.

- **Migration 0020** adds `orgs_with_due_listings(now) RETURNS uuid[]`,
  `SECURITY DEFINER`, executable by `vein_app` only: the organisations
  with an open or pending listing whose cutoff has come. It is the
  second reviewed definer, listed in `reviewedDefiners`; two tenant-guard
  cases that list the reviewed set use `reviewedWith`.
- **`trade.ExpireDue`** expires one organisation's due listings, skipping
  rows another transaction holds, declines their requests, and tells the
  holder, the requesters and, for a vacancy, its approvers (AC-31, AC-56).
- **`trade.Sweep`** runs it for each due organisation in its own
  transaction; **`trade.StartSweeper`** runs `Sweep` every `SweepEvery`
  (a minute) until its context ends. `vein-api serve` starts it and stops
  it on shutdown.

- Carried from VEIN-087 review 2: the expiry sweep locks in the order org, then shift, then listing (unlocked listing read to find the shift, then lock the shift, then the listing). Test the sweep racing Approve.

- Carried from VEIN-088 review 5: when Reassign or a decision got there first, closeListing returns ErrAlreadyDecided; the sweep skips that listing and carries on with the batch.

## Implementation

### Round 1

**Commits:** `3ef20c9` VEIN-089 feat: expire listings at the cutoff

**Files:**
- /home/user/Vein/src/server/internal/db/migrations/0020_trade_sweep.sql (new; copied from the plan exactly, and its SHA-256 matches the plan's pin `1d5eb67…`)
- /home/user/Vein/src/server/internal/trade/sweep.go (new: `SweepEvery`, `ExpireDue`, `expireIfDue`, `DueOrgs`, `Sweep`, `StartSweeper`)
- /home/user/Vein/src/server/internal/trade/sweep_test.go (new)
- /home/user/Vein/src/server/internal/trade/reassign.go (`expireFor` now takes an `audit.Actor` instead of an approver ID; `Reassign` passes `audit.Person(approverID)`)
- /home/user/Vein/src/server/cmd/vein-api/main.go (`serve` starts the sweeper, then stops it and waits for it before the pool closes)
- /home/user/Vein/src/server/README.md (the definer paragraph now lists both reviewed definers)
- /home/user/Vein/src/server/internal/db/db_test.go, migration_pins_test.go, tenant_guard_test.go (the `reviewedDefiners` entry, the pin, and the `reviewedWith` helper, all as the plan gives them)

**Checks:** all run in this round, from `src/server`:
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- Query for `vein_scratch_%` roles and databases → none left
- Test-first: before the code existed, `go vet` failed with `undefined: trade.ExpireDue` and the pin test failed on the missing 0020. I also broke the code on purpose twice to check the new tests catch it, then put it back:
  - Treating `ErrAlreadyDecided` as an error made the skip test fail.
  - Dropping `SKIP LOCKED` made the held-listing test fail on its lock timeout.

**Tests (AC-31, AC-56):**
- `TestAC31AC56ListingsExpireAtTheCutoff`: a pending release and a vacancy with no requests expire, and an open listing that is not yet due stays open. The holder keeps the shift. Both requests are declined with reason listing_expired. The holder, the requesters and Pat (for the pending trade and for the vacancy) are told. The audit has one `listing.expired` by system and one `request.declined` per request. A second sweep expires nothing.
- `TestAC31TheSweepRacingApprove`, with the approval first: the sweep waits on the organisation lock, then leaves the approved trade alone and expires the other due listing. Cat holds the shift.
- `TestAC31TheSweepRacingApprove`, with the sweep first: Approve waits, then gets `ErrAlreadyDecided`. Ann keeps the shift.
- `TestAC31TheSweepSkipsAListingADecisionExpiredFirst`: a Reject at the cutoff holds the shift and expires the listing. The sweep waits on that shift, then `closeListing` returns `ErrAlreadyDecided`. The sweep skips that listing, still expires the other one, and `listing.expired` is recorded only once.
- `TestAC31TheSweepSkipsAListingAnotherTransactionHolds`: a listing locked by another transaction is skipped without waiting, and the rest of the batch expires. The next sweep expires the skipped one.
- `TestAC31TheSweepExpiresEveryOrganisationsListings`: the plan's `DueOrgs` and `StartSweeper` test.

**Plan deviations:**
1. **Lock order.** The plan's `ExpireDue` used one `SELECT … FOR UPDATE SKIP LOCKED` over listings, which locks the listing before its shift. Following the carried note, it now:
   - takes `org.LockOrg`;
   - reads the due listings without a lock;
   - for each one, locks the shift with `roster.LockShift`, then re-checks the cutoff with `beforeCutoff`;
   - then locks the listing with `FOR UPDATE SKIP LOCKED`, so a listing another transaction holds is still skipped as D9 asks.
2. **Expiry goes through `expireFor`,** so it is not written twice. The helper now takes an `audit.Actor`, and Vein is the actor for the sweep. Because of this, each live request also gets a `request.declined` record, which the plan's version did not write.
3. **Audit check in the test.** The plan's test expected `listing.expired` to be the last audit action. With `expireFor`, the `request.declined` records come after it, so the test checks the `listing.expired` and `request.declined` records directly.
4. **`ErrAlreadyDecided` is skipped.** When `closeListing` returns it, the sweep moves on to the next listing in the batch instead of failing the transaction, per the VEIN-088 carried note.
5. **`Sweep` counts committed expiries only.** The plan added an organisation's count to the total even when its transaction rolled back.
6. **Extra test listing.** The main test has Dee request the listing as well as Cat, so the "every live request is declined" part is proven with more than one request.

**Not done:**
- `decidable` still expires a listing at the cutoff by calling `closeListing` directly, so that path writes no per-request `request.declined` records. Moving it onto `expireFor` would change VEIN-087's behaviour, so it is out of scope here; it would be a follow-up.
- Possible flaky test once the real date passes the fixtures' November 2026 cutoffs. `serve` now runs the sweeper on the real clock against the shared test database, and the trade tests' fixture shifts are in November 2026. After about 9 Nov 2026, a `cmd/vein-api` serve test running alongside the trade tests could expire their listings mid-test. A follow-up could let the serve tests turn the sweeper off or set its clock.
- The `StartSweeper` test sweeps every due organisation in the shared test database at its fixed clock. It is safe today because no trade test runs in parallel (`t.Parallel` is not used), but it does reach beyond its own fixture.


## QA

Pending.

## Feedback

None yet.

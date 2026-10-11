---
id: VEIN-089
title: Expire listings at the cutoff
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 8)
acs: [AC-31, AC-56]
deferred: []
depends_on: [VEIN-088]
status: done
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


### Round 2

All three blocking items and all three ride-along items are fixed in one commit. gofmt, vet and the full race suite pass. No QA file had to change, so nothing is held back and there is no `vein089_held.diff`.

**Commits:** `af3eec1` VEIN-089 fix: bound the sweep, keep it to its own scope in tests, survive failures

**Files:**
- /home/user/Vein/src/server/internal/trade/sweep.go
- /home/user/Vein/src/server/internal/trade/sweep_test.go
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/sweep_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/main_test.go (`envOf`)
- /home/user/Vein/src/server/cmd/vein-api/main_acceptance_test.go (`startMainChild`)
- /home/user/Vein/src/server/README.md

**Checks:** all run this round, from `src/server`:
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- Query for `vein_scratch_%` roles and databases → none left
- `git status` after the commit → clean; no QA file, testdata file or migration 0020 touched

**Red before green:**
- `TestAC31AListingThatFailsToExpireLeavesTheRestOfTheBatch` (reviews 2 and 3) hung on the held shift until its 15s context ran out.
- `TestAC31TheSweeperRecoversAPanicAndSweepsAgain` (review 4) crashed the test binary with `panic: the first sweep fails`.
- `TestAC31TheSweeperLogsTheCountWithAFailure` (review 4) logged only the error, not `count=1`.
- `TestAC31ServeSweepsOnceItListensUnlessTheSweeperIsOff/…VEIN_SWEEP_INTERVAL 0…` (review 1): the listing was expired.
- `TestServeRefusesABadSweepIntervalAtStartup` (review 1): serve tried to connect instead of refusing the bad value.
- Mutation check: with the savepoint removed, the batch test fails (both listings stay open). I then put the savepoint back.

**Feedback addressed:**
- **Review 1 (blocking): sweepers reach other tests' organisations.**
  - `trade.StartSweeper(ctx, pool, interval, clock, due trade.OrgLister, log)`: a nil `due` means `DueOrgs`. The trade sweeper tests pass `f.only`, which returns only the fixture's own organisation.
  - New `trade.SweepOrgs(ctx, pool, now, orgs)`. `Sweep` keeps its signature, which QA uses, and now calls `SweepOrgs` with `DueOrgs`.
  - `serve` reads `VEIN_SWEEP_INTERVAL` through `sweepInterval`: unset means 1m, `0` turns the sweep off, a bad or negative value is refused before connecting.
  - The sweeper starts only after `listen` succeeds, on both the plain path and the TLS path (`serveTLS` takes a `sweep` func).
  - `envOf` returns `"0"` for `VEIN_SWEEP_INTERVAL` unless the test sets it. `startMainChild` adds `VEIN_SWEEP_INTERVAL=0` before the test's own variables, and `vein064_qa_acceptance_test.go` goes through it.
  - The variable is in the README settings table.
  - `TestAC31ServeSweepsOnceItListensUnlessTheSweeperIsOff` runs on its own scratch database with a listing whose cutoff passed in January 2020. With `0` the listing stays open; on a taken address it stays open; with `10ms` it expires. `TestSweepIntervalIsReadFromVEIN_SWEEP_INTERVAL` covers the parsing.
- **Review 2 (blocking): one failing listing rolls back the batch.** Each listing now expires in its own `db.InSavepoint`. Failures are collected as `listing <id>: …`, and the loop carries on.
  - `ExpireDue` then returns the count with an error wrapping the new `ErrListingsFailed`.
  - `SweepOrgs` commits the organisation's transaction in that case and still reports the error.
  - Any other error still rolls the transaction back.
- **Review 4 (blocking): a panic kills the server, and the count is lost on error.** `sweepOnce` recovers a panic into the error `sweep panicked: …`. The sweeper logs the count whenever it is above zero, then logs the error.
- **Review 3 (ride-along): the sweep can stall on a held shift.** `ExpireDue` sets a 2s lock_timeout for its transaction. It uses `set_config('lock_timeout', $1, true)`, which is the same as `SET LOCAL`. A shift held past that fails just that listing, through the savepoint. The doc comment now says the organisation and shifts are waited for up to the timeout, and listings are skipped.
- **Review 5 (ride-along): `Sweep` keeps going after cancel.** `SweepOrgs` stops at the top of the organisation loop once ctx ends. `ExpireDue` also stops its listing loop.
- **Review 6 (ride-along): the sweeper test leaks its goroutine.** The sweeper tests register `stop(); wait()` with `t.Cleanup` right after `StartSweeper`.

**Plan deviations:**
- `ExpireDue` can now return a count together with an `ErrListingsFailed` error, and the caller should commit in that case. `SweepOrgs` is a new exported function.
- The "cannot listen" serve subtest is a regression guard, not a proven red: before the fix it only failed because the earlier subtest had already expired the listing. Starting the sweeper before a refused listen raced its own cancellation, so a clean red could not be forced.

**Not done:**
- The review's batching (`LIMIT 100`, a new transaction per batch) is recorded as non-blocking and is not done.
- `decidable` still expires at the cutoff without writing per-request `request.declined` records. It is recorded as non-blocking and left as it was.
- When a sweep panics, the count for that sweep is reported as 0, even if some organisations committed expiries before the panic.

## QA

### Round 1

**Verdict:** PASS

Everything passes. AC-31 and AC-56 are both proven: the full suite passed twice with no skips and no failures, and the coverage check says PASS.

**Commands:** (all from `/home/user/Vein/src/server` unless noted)
- `gofmt -l .` → exit 0, nothing listed
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok
- Second run, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -json ./...` → exit 0, 7921 tests pass, 0 skip, 0 fail (no flakiness between the two runs)
- From the repo root: `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-089 --check --list-tests` → exit 0
- Query for `vein_scratch_%` roles and databases, after both runs → 0 roles, 0 databases

**Tests added:** commit `0719cd7` ("VEIN-089 test: acceptance tests for AC-31, AC-56"), three files, no production code changed, nothing pushed.
- `/home/user/Vein/src/server/internal/db/testdata/migration0020_cases.sql`
  - This is the sql-tester script. It ran as written against the real schema with no fixes needed.
  - I added two vacancy-with-no-requests organisations for AC-56: one at the cutoff (due) and one a second before it (not due).
  - Every case label now starts with its AC id. There are 28 cases plus a total row.
- `/home/user/Vein/src/server/internal/db/migration0020_qa_acceptance_test.go` — `TestAC31AC56AC58Migration0020Cases`
  - It creates a fresh scratch database, migrates it with `db.Migrate`, and runs the script as the owner in one transaction that ends in ROLLBACK.
  - The fresh database is what makes the unfiltered empty-array case hold.
  - It follows the 0019 test's pattern: one subtest per case, a check that all 28 report exactly once, a total of 0 failures, and no fixtures and no `vein_app` role left after the ROLLBACK.
  - I checked it really fails: I flipped one expected value, the test failed on that case, and I restored the file.
- `/home/user/Vein/src/server/internal/trade/sweep_qa_acceptance_test.go`
  - `TestAC31AnOpenReleaseExpiresAtTheExactCutoff`
  - `TestAC31TheOrganisationsCutoffDecidesWhenAListingExpires`
  - `TestAC56AVacancyExpiresAtTheCutoffAndItsApproversAreTold`
  - `TestAC31TheSweepKeepsToEachOrganisationsOwnListings` — its fixtures are in January 2020, so `trade.Sweep` on the shared database touches no other test's November 2026 data.

| AC | Tests | Result |
|---|---|---|
| AC-31 | `TestAC31AnOpenReleaseExpiresAtTheExactCutoff/AC-31/{one second before the cutoff the open listing stays open, at the cutoff the open listing expires, the holder keeps the shift, the live request is declined and the withdrawn one is left alone, the holder and the live requester are each told once}` | pass |
| AC-31 | `TestAC31TheOrganisationsCutoffDecidesWhenAListingExpires/AC-31/{a 48-hour cutoff expires the listing two days before the shift, a 1-hour cutoff leaves the listing open a day before the shift}` | pass |
| AC-31 | `TestAC31TheSweepKeepsToEachOrganisationsOwnListings/{AC-58/one organisation's expiry leaves another's due listing open, AC-31/the due organisations are B, not A…, AC-31/the sweep expires B's due listing and leaves its later one}` | pass |
| AC-31 | `TestAC31AC56AC58Migration0020Cases/AC-31/0020 case 1–9, 12–15`: exact boundary, a second inside or outside, open and pending, approved/cancelled/expired not due, per-organisation cutoff of 1h and 48h, DISTINCT, empty array, NULL under STRICT | pass |
| AC-31 | Developer's tests: `TestAC31AC56ListingsExpireAtTheCutoff`, `TestAC31TheSweepRacingApprove` (both orders), `TestAC31TheSweepSkipsAListingADecisionExpiredFirst`, `TestAC31TheSweepSkipsAListingAnotherTransactionHolds`, `TestAC31TheSweepExpiresEveryOrganisationsListings` | pass |
| AC-56 | `TestAC56AVacancyExpiresAtTheCutoffAndItsApproversAreTold/AC-56/a vacancy with no requests expires and its approver is told`: the Ward 5B vacancy expires at the cutoff and not a second before; it stays vacant; Sam (the routed approver) is told once; Pat is not told; one `listing.expired` by system; no `request.declined` | pass |
| AC-56 | `…/AC-56/a vacancy with a request expires and tells the requester and the approver` | pass |
| AC-56 | `TestAC31AC56AC58Migration0020Cases/AC-56/0020 case 10, 11` | pass |
| AC-56 | Developer's `TestAC31AC56ListingsExpireAtTheCutoff` (Pat told about the Ward 5A vacancy) | pass |
| AC-58 (supporting) | `TestAC31AC56AC58Migration0020Cases/AC-58/0020 case 16–28`: RLS hides the fixture listings from `vein_app`; the function is SECURITY DEFINER, STRICT and STABLE; `search_path` is pinned; owner is the owner of orgs; returns `uuid[]`; no EXECUTE for PUBLIC; EXECUTE for `vein_app` only; it returns only IDs that exist | pass |

**Regressions:** None

**Coverage check:** `Check: PASS`. AC-31: 56 pass, AC-56: 37 pass, 0 skipped, 0 missing.

**Line coverage** (reported, not a gate):
- trade 83.2%, db 90.5%, cmd/vein-api 98.1%, httpapi 88.0%
- org 94.0%, people 91.3%, track 95.2%, rules 92.6%, rosterimport 90.1%
- roster 85.4%, auth 84.3%, audit 83.3%, line 81.8%, sheet 80.6%, shifttype 86.4%, eligibility 96.1%
- notice 78.3%, rbac 74.8%, testdb 74.2%, names 100%, staffimport 100%

**Not blocking, for your attention:**
1. The ticket's own "Not done" note: from about 9 Nov 2026, `serve` runs the sweeper on the real clock against the shared test database. A `cmd/vein-api` serve test running at the same time as the trade tests could then expire their November 2026 fixtures mid-test. Today that is a month away. Both full runs passed, but this needs a follow-up before then.
2. In the coverage report, `TestAC31AC56AC58Migration0020Cases` counts toward both AC-31 and AC-56 because its name carries both ids. That is the script's attribution by top-level name; the subtests carry the precise AC.


## Feedback

### Round 1

QA verdict: PASS (0719cd7: the 0020 SQL cases wired into the db tests, and 4 sweep tests). The code review found 7 issues: 3 block this ticket, 3 ride along, and 1 is already covered by QA.

**Blocking**
1. Review 1: sweepers in tests sweep every organisation in the shared test database. `serve` sweeps on the real clock, so from November 2026 a `cmd/vein-api` test can expire the trade tests' fixtures, and the `StartSweeper` test's fixed clock can already expire other organisations' due listings. Let `StartSweeper` take an organisation lister (`nil` means `DueOrgs`) and have the trade test pass its own organisation. Let `serve` read `VEIN_SWEEP_INTERVAL`, where `0` turns the sweeper off, and set `0` in the cmd/vein-api test environment helper (keep one test that shows the sweeper runs when it is on). Start the sweeper only after `listen` succeeds. Document the variable where the other server variables are documented.
2. Review 2: one failing listing rolls back its whole organisation's batch every minute, for ever. Run each listing's expiry in `db.InSavepoint`; on error, log it, collect it, carry on, and return the joined errors at the end. Test it.
3. Review 4: a panic in the sweeper goroutine kills the server, and a partial failure hides the expiry count. Recover a panic in each sweep into a logged error, and log the count whenever it is above zero, even when there is also an error. Test the recovery.

**Ride along**
- Review 3: `SET LOCAL lock_timeout = '2s'` at the start of each organisation's sweep transaction, so a shift held by another transaction is skipped (through the savepoint) until the next sweep instead of stalling everything behind the organisation lock. Correct the doc comment: shifts are waited for up to the timeout, listings are skipped.
- Review 5: `Sweep` stops at the top of its organisation loop once the context is cancelled.
- Review 6: the sweeper test registers its stop and wait with `t.Cleanup` right after `StartSweeper`.

**Covered already**
- Review 7 (exact cutoff boundary): QA's `TestAC31AnOpenReleaseExpiresAtTheExactCutoff` and the 0020 SQL cases cover it.

**Non-blocking, recorded**
- The sweep handles an organisation's whole due set in one transaction; after a long outage that is one large transaction. Batching is left for later.
- A decision at the cutoff (`decidable`) still expires through `closeListing` directly, so it writes no per-request `request.declined` rows, unlike the sweep and Reassign.

### Round 2

Verified by the orchestrator at `af3eec1`. All three blocking items and the three ride-along items are fixed, with tests.

- `gofmt -l .` printed nothing, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` all 21 packages ok
- `ac_coverage.py --ticket VEIN-089 --check`: pass 2, fail 0, Check: PASS
- No `vein_scratch_%` roles or databases left
- The round touched `cmd/vein-api/main_acceptance_test.go`, an earlier QA file, only in its `startMainChild` helper, to add `VEIN_SWEEP_INTERVAL=0` ahead of each test's own variables. No assertion changed, so the held-change procedure was not needed.

No blocking items remain. Recorded for the story review: when a sweep panics, that sweep's count is reported as 0 even if some organisations committed; batching an organisation's due set is left for later.

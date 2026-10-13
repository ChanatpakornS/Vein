---
id: VEIN-103
title: Send the daily digest
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 5)
acs: [AC-49]
deferred: []
depends_on: [VEIN-102]
status: done
---

# VEIN-103 — Send the daily digest

## Goal

The daily digest (D8): a person who opts in gets one message a day, at the time they choose (18:00 unless they change it), listing the new open shifts they can request.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-49 | Task 5 of plan 9 | AC-49 choosing it in the browser → Task 10 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 5.

- **`notice`**: `Subscribe`, `Unsubscribe`, `GetSubscription`;
  `LockDueDigests` locks the subscriptions due at a local date and time,
  and `DigestSent` records the day and what the digest covered.
- **`trade.DigestDue`** gives each due person, once per local day, a
  digest of the listings Open for me shows them as requestable that were
  listed since their last digest, or since they opted in, up to six weeks
  ahead. A person with nothing new, inactive, or without
  `trade.participate` gets none that day. It reads the database's clock,
  which stamps the listings, less a minute, so a listing committed late is
  in the next digest, never in none.
- **The notifier** gives the digests after the reminders, and pushes them.
- **`GET` and `PUT /api/v1/digest`** read and set the person's choice; a
  time that is not `HH:MM` is 422 `digest_time_invalid`. A digest in the
  app says how many shifts it names (`count`).

- **Carried from VEIN-099 review 6:** always set `last_sent_on` after evaluating a subscription, even when no digest is sent because nothing is new, so `orgs_with_notice_work` does not report the organisation on every tick for the rest of the day. Test it.

## Implementation

### Round 1

**Commits:** `3efb15e` VEIN-103 feat: send the daily digest

**Files:**
- New: /home/user/Vein/src/server/internal/notice/subscription.go, /home/user/Vein/src/server/internal/trade/digest.go, /home/user/Vein/src/server/internal/httpapi/digest.go
- New tests: /home/user/Vein/src/server/internal/trade/digest_test.go, /home/user/Vein/src/server/internal/notify/digest_test.go, /home/user/Vein/src/server/internal/httpapi/digest_test.go
- Changed: /home/user/Vein/src/server/internal/notify/notify.go, /home/user/Vein/src/server/internal/notify/push.go, /home/user/Vein/src/server/internal/notify/export_test.go, /home/user/Vein/src/server/internal/trade/export_test.go, /home/user/Vein/src/server/internal/httpapi/errors.go, /home/user/Vein/src/server/internal/httpapi/notices.go, /home/user/Vein/src/server/internal/httpapi/routes.go, /home/user/Vein/src/server/internal/httpapi/openapi.json, /home/user/Vein/src/server/README.md, /home/user/Vein/src/web/src/api/schema.ts (generated), /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json

**Checks** (all run this round, after the last code change):
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- `pnpm gen:api` → exit 0 (openapi.json changed, so schema.ts was regenerated)
- From src/web: `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` and `build` → each exit 0
- Ran the AC-49 tests with `-v`: all 9 top-level tests pass (4 in trade, 3 in notify, 2 in httpapi).
- Checked that the `last_sent_on` tests can fail: I temporarily skipped `DigestSent` when no digest is given. `TestAC49ThePersonWhoOptedInGetsOneDigestADay`, `TestAC49AnInactivePersonGetsNoDigestAndTheDayIsRecorded` and `TestAC49ADigestWithNothingNewIsDoneForTheDay` then failed. I restored the code before the final checks.

**Carried note from VEIN-099 (always set last_sent_on):** `trade.digest` calls `notice.DigestSent` for every subscription it looks at. That includes people with nothing new, people without `trade.participate`, and inactive people. Tests:
- trade: a subtest checks Cat, Dee and Eve all get `last_sent_on` = 2026-11-01. Cat's date moves to 11-02 on a day with nothing new. The inactive-person test checks the same thing.
- notify: `TestAC49ADigestWithNothingNewIsDoneForTheDay` checks that `DueOrgs` no longer reports the organisation after a round that gave no digests.

**Plan deviations:**
1. **No `Done` type.** The plan adds `Digests` to `notify.Done`, which no longer exists. `Digests` went on `Pushed` and its `add` instead. Start's log line now includes `"digests"`.
2. **Digests run in their own transaction.** The plan ran digests in the same transaction as reminders. Instead, `orgRound` now runs `remindOrgSafe`, then a new `digestOrgSafe`, then `pushOrgSafe`. `digestOrgSafe` has its own transaction, the `recovered` panic guard, and a `digestDue` variable that tests can replace. A failed or panicking digest therefore does not stop reminders or the push, and all errors are joined, as you asked. The new notify test covers both an error and a panic.
3. **Each person's digest runs in its own savepoint**, matching `trade.RemindDue`. `DigestDue` calls an injectable `digestDue(..., one digestFunc)`, which runs each person's `digest` in `db.InSavepoint`. If one person fails, only their digest is undone and their day is not recorded, so the next round retries them. The others' digests are kept, and the error wraps a new `trade.ErrNotDigested`, which `digestOrgSafe` commits and reports. To support this, the plan's `digestOf` arguments are now grouped in a `digestWindow` struct. There is a new test for this, `TestAC49AFailedDigestLeavesTheOthersToStand`, using a `DigestDueFailing` helper in export_test.go.
4. **httpapi count test uses two shifts.** The plan's `TestAC49ADigestNoticeCountsItsListings` passes the same shift ID twice and expects count 2. `notice.Digest` now removes duplicates, so I passed two different shifts.
5. **Small additions to the plan:**
   - The openapi kind enum also gains `trade.reminder`, which VEIN-102 had not added.
   - The README row for `internal/notify` now mentions reminders and digests.
   - The `DigestSent` doc comment explains why it records a day even when no digest was sent.

**Not done:** None. No QA files were touched, so nothing is held back. I left two files I did not change unstaged: `docs/ticket/VEIN-103-send-the-daily-digest.md` and `docs/ticket/VEIN-108-choose-the-digest-and-download-my.md`. No real LINE API is called; the tests use `linetest.Messenger`. Nothing was pushed and no packages were added.


### Round 2

I fixed and committed Blocking 1 and 3 and both Ride along items. **Blocking 2 is held**: it is written and tested but left uncommitted, because it breaks one QA acceptance test.

**Commits:** `9badb7b` VEIN-103 fix: spend a failed digest's day, require subscribed, pin "newly listed" (on top of f0cde4d, with both trailers; not pushed)

**Files (committed):**
- /home/user/Vein/src/server/internal/trade/digest.go
- /home/user/Vein/src/server/internal/trade/digest_test.go
- /home/user/Vein/src/server/internal/httpapi/digest.go
- /home/user/Vein/src/server/internal/httpapi/digest_test.go
- /home/user/Vein/src/server/internal/httpapi/routes.go
- /home/user/Vein/src/server/internal/httpapi/openapi.json
- /home/user/Vein/src/web/src/api/schema.ts (regenerated by `pnpm gen:api`)

**Checks** (run on the committed state, before committing):
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- `pnpm gen:api` → exit 0, schema.ts regenerated because openapi.json changed
- From src/web, each → exit 0: `format:check`, `lint`, `typecheck`, `check:api`, `test:json`, `build`
- With the held change applied: gofmt and vet are clean. `go test -race` on trade, notify, notice and httpapi has one failure, `TestAC49QAAnotherOrganisationIsUntouched`; the other three packages are ok.

**Feedback addressed:**
- **Blocking 1 (failed digest retried every tick)**, committed:
  - What changed: in `digestDue`, after a person's savepoint rolls back, the code now calls `notice.DigestSent(ctx, tx, d.PersonID, w.today, d.Since)`. That records the day but leaves the window where it was. If recording the day itself fails, the round returns an error and the transaction rolls back. The `ErrNotDigested` and `DigestDue` doc comments now say this.
  - Test: I updated `TestAC49AFailedDigestLeavesTheOthersToStand` with two subtests. Ann's `last_sent_on` is now 2026-11-01, and a second round the same day gives 0. The next day she gets Cat's shift, so the listing rolled into her next digest. Both subtests failed before the fix for the expected reason.
- **Blocking 2 (`opted_in_at` stamped with the database's `now()`)**: held, see below.
- **Blocking 3 (PUT body without `subscribed`)**, committed:
  - What changed: there is a new request type, `setDigestBody{Subscribed *bool; SendAt string}`, and the route now uses it. A missing or null `subscribed` returns 400 `bad_request`, the same pattern `readNotices` uses for a required field. Responses still use `digestBody`.
  - Test: a new subtest, "AC-49/a body without subscribed is refused, and opts no one out", sends both bodies, gets 400 for each, and checks the person is still opted in at 07:30.
- **Ride along 4 (opting out needs no valid `sendAt`)**, committed:
  - What changed: `sendAt` is checked only when `subscribed` is true.
  - openapi: the PUT now uses a new `SetDigest` schema, which requires only `subscribed`, sets `additionalProperties: false`, and documents `sendAt` as needed only to opt in. The PUT summary is updated. The `Digest` response schema is unchanged.
  - Test: a new subtest, "AC-49/opting out needs no time", sends `{"subscribed":false}` and `{"subscribed":false,"sendAt":"6pm"}`, and both return 200 opted out. In the existing refusal case `{SendAt:"6pm"}`, which only failed because opting out checked the time, `subscribed` is now true.
- **Ride along 5 (pin "newly listed")**, committed:
  - Test: `TestAC49ADigestListsOnlyNewlyListedNotNewlyRequestable`. A listing on 20 Nov is beyond the 42 days at a 15 Sep digest. It is not in the 1 Nov digest even though Cat can request it by then. A listing on 10 Nov made after the first digest is in it, so the test is not empty. The current code already behaves this way, so the test passed from the start, as expected for a pin.

**Held change (Blocking 2):**
- **Saved at:** /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein103_held.diff. The change is also left uncommitted in the working tree. git diff --stat for the working tree also lists the two ticket files that were already modified; the diff file excludes them.
- **What it does:**
  - /home/user/Vein/src/server/internal/notice/subscription.go: `Subscribe` inserts `opted_in_at` as `now()`, and its `now` parameter becomes `_ time.Time`.
  - /home/user/Vein/src/server/internal/trade/digest_test.go: new `TestAC49OptingInIsStampedByTheDatabaseClock`. It sets the app clock an hour ahead, checks that `opted_in_at = now()` in the same transaction, and checks that a listing made afterwards is in the first digest. It failed before the fix.
  - /home/user/Vein/src/server/internal/notify/digest_test.go: my own `TestAC49TheNotifierGivesAndPushesTheDigest` now moves `opted_in_at` back an hour, along with the listing's 2 minutes.
- **I kept the `now` parameter** (unused, as `_`) instead of removing it. Removing it would also stop the QA file from compiling, because it calls `Subscribe` with five arguments.

**QA test that needs a change:** `TestAC49QAAnotherOrganisationIsUntouched` in /home/user/Vein/src/server/internal/trade/digest_qa_acceptance_test.go, subtest "the other organisation's own round gives its subscriber their digest" (line 253: got 0, want 1).
- **Why it fails:** inside the other organisation's `testdb.InOrg` block, Zoe opts in and Bob's listing is released in the same transaction. The block then moves only `listings.created_at` back 2 minutes. `f.passes` cannot reach the other organisation (RLS), so it does not help. With `opted_in_at = now()`, the listing predates the opt-in and is not new. The test relied on the app clock's `time.Now().Add(-time.Hour)` being stored.
- **Change needed:** in that block, also run `UPDATE digest_subscriptions SET opted_in_at = opted_in_at - interval '1 hour'`, for example next to the existing `UPDATE listings ... - interval '2 minutes'`. The `qaDigestStaff` comment, "an hour before the test's database clock", would also no longer be literally true; its tests still pass because `f.passes` moves both stamps.
- **After QA updates it:** commit the held diff. Optionally, in a follow-up, remove the unused `now` parameter from `Subscribe` and its callers.

**Plan deviations:** None beyond the review's own fixes.

**Not done:**
- Blocking 2 is held, as described above.
- I did not touch the QA files or the two ticket files that were already modified (VEIN-103 and VEIN-108).
- No packages were added, and no real LINE API was called.

## QA

### Round 1

**Verdict:** PASS

**Commands:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -count=1 -json ./cmd/vein-api/` → exit 0, no tests skipped (this is the only package with `t.Skip` paths)
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (826 tests: 826 passed, 0 failed, 0 pending)
- `pnpm build` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-103 --check --list-tests` → exit 0
- Check for leftover `vein_scratch_%` roles and databases (psql as `vein` at 127.0.0.1:55432) → exit 0. Found 0 roles and 0 databases.

**Tests added:** These four tests are in `/home/user/Vein/src/server/internal/trade/digest_qa_acceptance_test.go`, commit `f0cde4d`:
- `TestAC49QADefaultTimeBoundaries`
- `TestAC49QAChangedTimeIsHonoured`
- `TestAC49QAVacanciesAreListedAndRequestedOnesAreNot`
- `TestAC49QAAnotherOrganisationIsUntouched`

| AC | Tests | Result |
|---|---|---|
| AC-49 | `TestAC49ThePersonWhoOptedInGetsOneDigestADay` (before the time; at 18:00, soonest first; may not trade; nothing bookable; day recorded for all; one a day; next day only new; last-minute listing waits; opted out gets none) | pass |
| AC-49 | `TestAC49AnInactivePersonGetsNoDigestAndTheDayIsRecorded`, `TestAC49AFailedDigestLeavesTheOthersToStand`, `TestAC49ThePersonChangesTheirDigestTime` (opt in, change, opt out, refuses 24:00/7:30/18:60/18:00:00/empty) | pass |
| AC-49 | `TestAC49QADefaultTimeBoundaries/AC-49/17:59 local is before the default time`, `.../18:00 local, read in UTC, is the default time` | pass |
| AC-49 | `TestAC49QAChangedTimeIsHonoured/AC-49/07:29 is before the chosen time`, `.../07:30 is the chosen time`, `.../moving the time later after today's digest gives no second one today` | pass |
| AC-49 | `TestAC49QAVacanciesAreListedAndRequestedOnesAreNot/AC-49/a vacancy is in the digest`, `.../a listing already requested is not` | pass |
| AC-49 | `TestAC49QAAnotherOrganisationIsUntouched/AC-49/the digest lists none of another organisation's listings`, `.../another organisation's subscriber is untouched`, `.../the other organisation's own round gives its subscriber their digest` | pass |
| AC-49 | `TestAC49TheNotifierGivesAndPushesTheDigest` (one LINE push through `linetest.Messenger`, with links; org no longer due afterwards), `TestAC49ADigestWithNothingNewIsDoneForTheDay` (the VEIN-099 review 6 `last_sent_on` carry-over), `TestAC49AFailedDigestLeavesRemindersAndPushesToGoAhead` (error and panic) | pass |
| AC-49 | `TestAC49APersonChoosesTheirDigestOverTheAPI` (GET/PUT, 422 `digest_time_invalid`, 401 without a session), `TestAC49ADigestNoticeCountsItsListings` | pass |

The existing tests did not cover these gaps, so the new tests check them:
- **Exact time boundaries:** 17:59 and 18:00, and 07:29 and 07:30.
- **Time zone:** the digest time is local to the organisation even when the clock is read in UTC.
- **Changing the time after today's digest:** no second digest that day, and the new time applies the next day.
- **Vacancies:** they appear in the digest (the AC says "listings and vacancies").
- **Already requested:** a listing the person has requested is left out.
- **Another organisation:** its listings and subscribers are untouched.

**Regressions:** None.
**Coverage check:** `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0` (AC-49 has 239 passing tests across VEIN-099, -103, -108 and -112).
**Line coverage:** This is reported only and does not decide the verdict:
- httpapi 86.8%
- notice 54.8%
- notify 90.1%
- trade 80.6%
- line/linetest 0.0%

Notes:
- I did not touch any production code or docs/ticket files.
- Two ticket files were already modified before I started and are still unstaged: `docs/ticket/VEIN-103-send-the-daily-digest.md` and `docs/ticket/VEIN-108-choose-the-digest-and-download-my.md`.
- Nothing was pushed, and no packages were added.
- No real LINE API was called.


## Feedback

### Round 1

QA verdict: PASS (f0cde4d adds 4 acceptance tests). The code review found 5 items: 3 block this ticket and 2 ride along.

**Blocking**
1. Review 1: a person whose digest keeps failing is retried on every tick, because their day is never recorded. The organisation then stays on the notifier's work list, and the same error is logged all day. After the savepoint rolls back, record the day but leave the window where it was, so the listings roll into the next digest.
2. Review 2: `opted_in_at` takes the app server's clock, but "new since" is compared with `listings.created_at`, which the database stamps. A skew between the two drops or repeats listings made around opt-in. Stamp `opted_in_at` with the database's `now()`.
3. Review 3: a PUT whose body has no `subscribed` field decodes as false and silently opts the person out. Make the field required, and refuse a body without it with a 4xx validation error.

**Ride along**
- Review 4: opting out should not need a valid `sendAt`. Validate `sendAt` only when subscribing; update openapi if the contract changes.
- Review 5: "new" means newly listed (`created_at`), as the ticket says. A listing that becomes requestable later never reaches a digest. Keep this reading and pin it with a test. It is recorded for the story review.

### Round 2 — verification

QA's round-1 verdict was PASS. Blocking 2 was held, because it broke `TestAC49QAAnotherOrganisationIsUntouched`. QA updated its own file in `2bce6c8`: the opt-in is moved back an hour, as the listing is. The orchestrator then:
- checked that the working-tree diff was identical to the held diff;
- ran `gofmt -l .`, `go vet ./...` and `go test -race -count=1 ./...`, with every package ok;
- committed the held change as `d44df80`.

The developer's web checks passed on `9badb7b`; the held change touches no web file. The VEIN-103 coverage check passes, and there are no leftover scratch databases or roles.

For the story review:
- A digest counts newly listed shifts only. A listing that becomes requestable later never reaches a digest, and a test pins this.
- `notice.Subscribe` keeps an unused `now` parameter.

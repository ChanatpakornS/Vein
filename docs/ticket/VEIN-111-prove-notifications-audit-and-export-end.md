---
id: VEIN-111
title: Prove notifications, audit and export end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 13)
acs: [AC-47, AC-50, AC-51, AC-61]
deferred: []
depends_on: [VEIN-110]
status: done
---

# VEIN-111 — Prove notifications, audit and export end to end

## Goal

One journey through the real `vein-api serve` and database: an Org Admin sets up a ward and connects LINE with test values; Malee and Nok are linked to LINE in the database (LINE Login is Plan 2's, tested with a fake LINE); a published roster and a trade's notices reach their LINE, a `linetest.Messenger` the test runs the notifier's round with, for its own organisation only; the Roster Manager exports the month with Nok holding Malee's morning; the approver reads the trade in the audit log; Malee downloads her data, leaves, and is erased, the audit log keeping her name. `serve`'s own notifier is off, as `envOf` leaves it: nothing here can reach LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 13 of plan 9 | — |
| AC-50 | Task 13 of plan 9 | — |
| AC-51 | Task 13 of plan 9 | — |
| AC-61 | Task 13 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 13.



## Implementation

### Round 1

The new end-to-end journey test passes on three runs in a row, and every module check passed. Nothing in it can reach LINE's real API.

**Commits:** `ed0f0ca` VEIN-111 test: prove notifications, audit and export end to end
**Files:** /home/user/Vein/src/server/cmd/vein-api/notify_journey_test.go
**Checks:**
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- `go test -race -count=1 -run TestAC47AC51AC61 ./cmd/vein-api/`, run 3 times → ok every time (about 2.8s each)
- Leftover check with `psql ... vein_scratch_%` → `0|0`

The test is `TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased`. Its steps run in order: AC-08 setup, AC-47 roster published, AC-47 trade notices, AC-51 export, AC-50 audit log, AC-61 data export and erasure. LINE stays safe in three ways:
- The test checks that `VEIN_NOTIFY_INTERVAL` is "0" and `VEIN_LINE_PUSH` is unset, as `envOf` leaves them.
- All delivery goes through `notify.Round` with a `linetest.Messenger`, for this organisation's ID only.
- Every credential is a test value.

**Plan deviations:**
1. The notifier result type is `notify.Pushed`, not the plan's `notify.Done`.
2. Erasure check: the plan wanted the string "Malee" gone from `/people/{id}/data` after erasure. That no longer holds, because the export now includes her audit-log actions, and those keep her name as their target. AC-61 says her data is "deleted except their name where the audit log references it", so the code is right and I changed the test. It now checks that:
   - her stored name, staff ID and LINE link are gone;
   - "Family" and her LINE user ID appear nowhere;
   - "Malee" appears only as many times as there are actions with her as the target.
3. Assertions I added beyond the plan:
   - The round counts are exact: 2 sent and 1 unlinked (Rosa) for the roster, 4 sent for the trade, and none failed, retrying or without a channel.
   - A second round pushes nothing twice.
   - Every push goes only to Malee's or Nok's LINE, with the test token.
   - The export file name ends in `.xlsx`, Nok's staff ID is in the holder column, and staff are refused the export (403).
   - The `?action=listing` filter returns only `listing.*` events.
   - Erasing an active person is refused with 409.
   - Nothing reaches Malee's old LINE after she is erased.
   - Each step fails at once if an ID it needs from an earlier step is empty (a `need` guard, as in `trade_journey_test.go`).

**Not done:** No QA test files were changed, so nothing is held for you. `docs/ticket/VEIN-111-...md` still has your uncommitted edit, which I left alone. Nothing was pushed.


### Round 2

All 3 Blocking and 3 Ride along items are fixed in the journey test, and every check passes. The stronger erasure check found no production defect, so production code is unchanged.

**Commits:** `8a78b9e` VEIN-111 test: make the journey's erasure, audit and LINE-safety checks able to fail
**Files:** /home/user/Vein/src/server/cmd/vein-api/notify_journey_test.go
**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0; every package ok (`internal/line/linetest` has no test files)
- `go test -race -count=3 -run 'TestAC47AC51AC61|TestAC47AC50QA' ./cmd/vein-api/`, run 3 times → ok each time, so 9 runs of each test. QA's `notify_journey_qa_test.go` is unchanged.
- Leftover check (`psql ... vein_scratch_%`) → `0|0`
- Proof that the Blocking 1 check can fail: I temporarily removed lines from `Erase` in `internal/pdpa/pdpa.go`, ran the journey, then restored the file from a backup (git shows it unmodified).
  - Without the `DELETE FROM notifications` line → FAIL: "Malee has 1 notices left after her erasure, want none".
  - Without that line and the `DELETE FROM line_links` line → FAIL on her data check, on the notices left, and on "Malee's old LINE got 1 more messages after her erasure, want none".

**Plan deviations:** None. The AC-61 step now also has Nok put the shift back up for trade (reason "Exam") and Malee request it, which Blocking 1 needs.

**Feedback addressed:**
- Blocking 1 (the check after erasure could not fail):
  - In the AC-61 step, Nok puts the traded morning up again, Malee requests it and Nok picks her request. No round runs after that.
  - The test asserts Malee has at least one notice waiting for LINE before her erasure, and none afterwards.
  - It then runs a round and asserts her old LINE got nothing.
  - A new helper, `pendingFor`, counts the notices waiting for LINE (`push_state = notice.PushPending`) with `testdb.InOrg`.
- Blocking 2 (the name checks could pass vacuously):
  - The test now fails if no action in her erased data names her (`inLog == 0`).
  - The `listing.released` response is decoded, and exactly one event must name Malee as actor. It must be on this shift (`target.id == shiftID`) and this listing (`after.listingId == listingID`). The release event's target is the shift, not the listing.
- Blocking 3 (the safety guard tested the test's own map, not serve): the `VEIN_LINE_PUSH` check is replaced by `linePush(envOf(env))`, which must return no messenger and no error. The `VEIN_NOTIFY_INTERVAL == "0"` check stays.
- Review 4: the trade-round check loops over `[]string{"N001","N002"}`. Each person's first message must carry the roster link, and the other two must link to the shift. A comment points to QA's test for who gets each notice.
- Review 5: the setup step reads `tradeCutoffHours` from `/api/v1/settings`. It fails at once if the 10th's 08:00 morning closes to trades within the next hour, as `trade_journey_test.go` does.
- Review 7: both the roster and shift links are now built with `appURL(slug)`.
- The AC-61 step's `need` guard now also requires `shiftID` and `listingID`.

**Not done:**
- Possible privacy issue for the story review, out of this ticket's scope: after erasure, Malee's `listing.released` audit event still has `"reason":"Family"` in its `after` map. The listing's own reason is cleared, but this copy in the audit log is not. AC-61 keeps only "their name where the audit log references it". The same AC also says audit events are kept for the life of the contract, so this may be intended. The test only checks her data export (`/people/{id}/data`), which no longer contains "Family". I did not change production code.
- `docs/ticket/VEIN-111-...md` still has your uncommitted edit, which I left alone. Nothing was pushed, and no packages were added.

## QA

### Round 1

**Verdict:** PASS

Every command passed, the AC coverage check passed and no test was skipped. The developer's journey test does prove the ticket's goal through the real serve and database, and nothing in it can reach LINE's real API. I found two places where it proves less than the story asks, and added a QA test for them (commit `29b002f`). It passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, run once before and once after my test was added; every package ok (`internal/line/linetest` has no test files)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0
- `go test -race -count=3 -run 'TestAC47AC50QA|TestAC47AC51AC61' ./cmd/vein-api/` → exit 0, so neither test was flaky over three runs
- `go test -count=1 -v ./...` → `--- SKIP` count is 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-111 --check [--list-tests]` → exit 0, run before and after my test
- Leftover check (`psql ... vein_scratch_%`) → exit 0, result `0|0`

**Tests added:**
- `TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped` in `/home/user/Vein/src/server/cmd/vein-api/notify_journey_qa_test.go`, commit `29b002f`, subject "VEIN-111 test: acceptance tests for AC-47, AC-50". It has these subtests:
  - `AC-47/setup:_...`
  - `AC-47/a_new_request_reaches_the_holder_alone`
  - `AC-47/a_pick_reaches_the_requester_in_LINE_and_the_routed_approver_in_the_app`
  - `AC-47/an_approval_reaches_the_holder_and_the_taker`
  - `AC-50/the_approval_is_logged_with_its_actor,_target_and_time`
  - `AC-50/the_Org_Admin_sees_the_organisation's_LINE_change;_the_ward's_approver_does_not`

**Why I added it:**
- **AC-47:** The developer's journey runs one notifier round after the whole trade. It checks only that Malee and Nok each got 3 messages, each with the link to the shift. A wrong recipient could go unnoticed: if Nok got "new request" and Malee got "picked", the counts would still match. It also never checks the in-app side. My test runs a round after each action and checks exactly who gets what, in LINE and in the app:
  - New request: Malee only.
  - Pick: Nok in LINE, and Rosa (the routed approver, with no LINE) in the app.
  - Approval: Malee and Nok, and not Rosa, who approved it.
- **AC-50:** The journey checks only the actions the approver sees. My test checks:
  - The approval event names Rosa as actor, with its target and time.
  - The Org Admin sees the organisation-level `org.line_connected` event, which is outside Rosa's ward, so Rosa does not see it.

**Judgement on the journey** (`/home/user/Vein/src/server/cmd/vein-api/notify_journey_test.go`, `TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased`):
- **Real serve and database:** It starts the real `serve` with `startServe(t, envOf(env))` on a test database from `testdb.New`, sets up through the HTTP API, and runs `notify.Round` against the same database. All 6 steps run in order, and none is skipped.
- **No path to LINE:**
  - `envOf` returns "0" for `VEIN_NOTIFY_INTERVAL`, `VEIN_SWEEP_INTERVAL` and `VEIN_ANONYMISE_INTERVAL` (main_test.go:920). With the interval at 0, `serve` never calls `notify.Start` (main.go:274).
  - `VEIN_LINE_PUSH` is unset, so `linePush` returns no messenger, and `MessagingClient` is only built for "on" (main.go:532). The test asserts both of these values.
  - Saving the LINE settings (`connectLine`) only writes to the database and the audit log; it makes no outbound call.
  - LINE Login is never run, because the links are written straight to the database with `line.Link`.
  - All delivery goes through `linetest.Messenger`, and `onlyLinked` checks every push goes to Malee's or Nok's test LINE ID with the test token.
  - Indirect check: if serve's own notifier were running, it would take the queued notices before the test's round, and the exact counts of 2 and 4 would fail.
- **"For its own organisation only":** this holds by construction, since the round is called with `[]string{orgID}` alone.

| AC | Tests | Result |
|---|---|---|
| AC-47 | `TestAC47AC51AC61.../AC-47/a_published_roster_reaches_Malee_and_Nok_in_LINE,_leading_to_the_roster` (2 sent, Rosa 1 unlinked, link to `/roster?month=`, nothing pushed twice) | pass |
| AC-47 | `TestAC47AC51AC61.../AC-47/the_trade's_notices_reach_LINE,_each_with_a_link_to_the_vein` | pass |
| AC-47 | `TestAC47AC50QA.../AC-47/a_new_request_reaches_the_holder_alone`, `.../a_pick_reaches_the_requester_in_LINE_and_the_routed_approver_in_the_app`, `.../an_approval_reaches_the_holder_and_the_taker` | pass |
| AC-50 | `TestAC47AC51AC61.../AC-50/the_approver_reads_the_trade_in_the_audit_log;_staff_may_not` (release and approval shown, filter returns only `listing.*`, staff get 403) | pass |
| AC-50 | `TestAC47AC50QA.../AC-50/the_approval_is_logged_with_its_actor,_target_and_time`, `.../AC-50/the_Org_Admin_sees_the_organisation's_LINE_change;_the_ward's_approver_does_not` | pass |
| AC-51 | `TestAC47AC51AC61.../AC-51/the_Roster_Manager_exports_the_month:_Nok_holds_Malee's_morning` (.xlsx file, row shows N002 Nok holding Malee's shift, marked traded; staff get 403) | pass |
| AC-61 | `TestAC47AC51AC61.../AC-61/Malee_downloads_her_data;_once_she_leaves,_it_is_erased_and_the_log_keeps_her_name` | pass |

AC-61 details:
- Her download (`/my-data`) holds her name, LINE ID and her listing's reason.
- Erasing her while she is active is refused with 409; once deactivated, she is erased.
- After erasure her stored name, staff ID and LINE link are gone, and "Family" and her LINE ID appear nowhere in her data.
- "Malee" appears only as often as the audit log names her, and the `listing.released` event still shows her name.
- Her old LINE gets nothing more after erasure.

Two minor notes on the developer's journey:
- Its trade round does not check how many notices stayed in the app only (the unlinked count). My test covers this.
- The developer changed the plan's erasure assertion: the plan wanted "Malee" gone everywhere from her data. The developer's reading is right: AC-61 keeps "their name where the audit log references it", and the test still bounds where her name may appear.

**Regressions:** None
**Coverage check:** `Check: PASS`. All four ACs pass: AC-47 381 tests, AC-50 162, AC-51 49, AC-61 189; none skipped, missing or failing.
**Line coverage** (from `-cover`; reported, not a gate):

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.1% |
| audit | 84.5% |
| auth | 84.3% |
| datefmt | 100% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 86.9% |
| line | 85.5% |
| line/linetest | 0% |
| names | 100% |
| notice | 54.8% |
| notify | 90.4% |
| org | 94.0% |
| pdpa | 84.4% |
| people | 90.9% |
| rbac | 75.0% |
| roster | 83.5% |
| rosterexport | 76.6% |
| rosterimport | 90.1% |
| rules | 92.6% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100% |
| testdb | 74.9% |
| track | 95.2% |
| trade | 80.6% |

I left your uncommitted edit to `docs/ticket/VEIN-111-prove-notifications-audit-and-export-end.md` alone, changed no production code, docs or tickets, added no packages, called no outside service, and pushed nothing.


## Feedback

### Round 1

QA verdict: PASS. `29b002f` adds `notify_journey_qa_test.go`, which runs a round after each trade action and checks exactly who is told, in LINE and in the app, and that the audit log is scoped. The code review found 8 items: 3 block this ticket, 3 ride along and 2 are not taken.

**Blocking**
1. Review 1: the check that nothing reaches Malee's old LINE after erasure cannot fail, because every notice for her was already sent. Before erasing, leave a notice for her unsent (an action that tells her, with no round after it), then erase, run a round, and assert nothing reaches her old LINE and her pending notices are gone.
2. Review 2: the "Malee appears only as often as the log names her" check passes when the log names her zero times, and the other half matches an exact byte string. Assert the count is above zero, and decode the audit events to compare the name field.
3. Review 3: the LINE-safety guards check `envOf` and the test's own map, not `serve`. Assert instead that `linePush(envOf(env))` returns no messenger and no error, which exercises the real code.

**Ride along**
- Review 4: check that each person's first trade-round message is the roster's and the rest lead to the shift, and range over a slice so failures come in a fixed order. QA's new test checks each notice's recipient.
- Review 5: fail fast if the chosen morning is too close to the trade cutoff, as trade_journey_test.go does.
- Review 7: build expected links with `appURL(slug)`.

**Not taken**
- Review 6: the journey scaffolding is repeated across five journey files. A shared helper is a refactor across files this ticket does not own. Recorded for the story review, with the earlier shared journey-helper note.
- Review 8: the shared test database keeps the journey's rows, as the other journeys do. Already recorded.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's file passes unchanged, so QA was not re-run. The orchestrator checked commit `8a78b9e`:
- `gofmt -l .` printed nothing, and `go vet` passed on `cmd/vein-api`.
- `go test -race -count=1` passed on `cmd/vein-api` and `pdpa`; the developer's full Go run and 9 runs of each journey passed.
- The VEIN-111 coverage check passes, and no scratch databases or roles were left.
- The developer showed the erasure check now fails when `Erase` stops deleting notices or the LINE link.

For the story review:
- After erasure, the person's `listing.released` audit event still holds the listing's reason (for example "Family") in its `after` values. AC-61 keeps only the name where the audit log references it, and also keeps audit events for the life of the contract, so whether a reason in the log must be blanked is a question for the story gate. Production code is unchanged.

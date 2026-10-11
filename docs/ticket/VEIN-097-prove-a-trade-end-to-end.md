---
id: VEIN-097
title: Prove a trade end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 16)
acs: [AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36]
deferred: []
depends_on: [VEIN-096]
status: done
---

# VEIN-097 — Prove a trade end to end

## Goal

One journey through the real `vein-api` server and database, as Plan 5's listing journey: an Org Admin sets up a ward and four people; a Roster Manager rosters and publishes Malee's morning; Malee offers it; Nok, an RN, finds it open for her and requests it, while Suda, a PN, sees it blocked and is refused; Malee's trades ask her to pick, and she picks Nok; the ward's approver approves from the queue, which Malee cannot open; Nok holds the shift, sees it in her own shifts, and both nurses have the `trade.approved` notice. Vitest checks the screens that send these calls.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 16 of plan 8 | — |
| AC-20 | Task 16 of plan 8 | — |
| AC-25 | Task 16 of plan 8 | — |
| AC-26 | Task 16 of plan 8 | — |
| AC-28 | Task 16 of plan 8 | — |
| AC-29 | Task 16 of plan 8 | — |
| AC-33 | Task 16 of plan 8 | — |
| AC-36 | Task 16 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 16.



## Implementation

### Round 1

The end-to-end trade journey is written and committed, and it runs against the real `vein-api` server and database. All checks pass. The test passed on its first run, because Tasks 1 to 15 had already built everything it uses. So it never failed first, as the plan expected. Every negative assertion (reason hidden, event absent) reads a field that another positive assertion in the test matches, so a wrong field name or decode path would make the test fail rather than pass silently.

**Commits:** `ca3413b` VEIN-097 test: trade a shift end to end

**Files:** /home/user/Vein/src/server/cmd/vein-api/trade_journey_test.go (new; `TestAC36ANurseTradesAShiftEndToEnd`, 8 ordered subtests named with AC ids: AC-05, AC-14, AC-26, AC-20/AC-25, AC-28, AC-18/AC-29, AC-33/AC-36, AC-36)

**Checks:**
- `go test ./cmd/vein-api -run TestAC36ANurseTradesAShiftEndToEnd -count=1 -v` → exit 0, all 8 steps pass
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` (src/web) → exit 0; 55 test files, 826 tests passed; build ok
- `vein_scratch_%` roles and databases left over → 0 and 0

**Plan deviations:** The plan's journey still holds against the current API. Every route, body and status code it uses is still correct, and it uses `testdb.New` with the default `VEIN_SWEEP_INTERVAL=0` from `envOf`. These are the additions for the rules added during Plan 8:
- **Reach answers 404:** a fifth nurse, Ploy (RN), is in Ward 9, set up as its own trading boundary. Her Open for me is empty. `GET /shifts/{id}`, `GET /shifts/{id}/trade` and `POST /listings/{id}/requests` all answer 404 to her.
- **Suda's refusal:** the test asserts the error code `trade_blocked` with a failed `eligibility` result in `params.report`, not just a 409.
- **Empty reports for non-participants:** Rosa (Roster Manager and approver, no `trade.participate`) sees the listing in Open for me with an empty report, and `canRequest` is false.
- **Who reads the reason:**
  - Malee (holder) sees "Family" in her release, her trade panel and `my-trades`.
  - Nok sees no reason before the pick and does see it once she is picked.
  - Suda never sees it.
  - Rosa, the routed approver, sees it in her queue.
- **Notices:** Malee gets `trade.requested`. Nok and Rosa get `trade.picked`. Malee and Nok get `trade.approved`.
- **`request.*` history:** Nok and Malee see `request.created` in the shift's history; Suda sees `listing.released` but no request event.
- **Routed approvers only:** the Org Admin's queue is empty and her approve answers 403. Malee's `GET /approvals` and approve both answer 403. Rosa opens the decision (200), and the approve returns `state: approved`. Her queue is empty afterwards.
- **Extra end-state checks:** Malee's 10th is empty after the trade, Suda's Open for me is empty, and the shift's history has `listing.approved`.

**Vitest:** No new Vitest was added. Existing tests already cover every screen that sends these calls:
- `/home/user/Vein/src/web/src/components/TradePanel.test.tsx`: AC-26 release, AC-28 request, AC-29 pick, AC-25 blocked.
- `/home/user/Vein/src/web/src/screens/OpenForMe.test.tsx`: AC-20 and AC-25 Open for me, AC-18 the dashboard's trades.
- `/home/user/Vein/src/web/src/screens/Approvals.test.tsx`: AC-33 the approvals queue, AC-36 approve.
- `OpenForMe.qa.test.tsx`: AC-18, approvals and `trade.approved`.

No QA test files were touched.

**Feedback addressed:** n/a (round 1)

**Not done:** None


### Round 2

Both blocking items and all six ride-along items (reviews 3, 4, 5, 6, 8, 9) are fixed in one commit, and all three checks pass. I changed only `trade_journey_test.go`. QA's file is untouched. The ticket doc still shows as modified in the working tree; that is your edit and I did not commit it.

**Commits:** `c5f3dcd` VEIN-097 fix: prove the trade journey's empty and zero-value checks (on claude/project-thread-56v07j, not pushed, with both trailers)

**Files:** /home/user/Vein/src/server/cmd/vein-api/trade_journey_test.go

**Checks** (run from src/server, Postgres up at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok (cmd/vein-api took 88s)

I also checked that the new assertions catch real failures:
- **Filtered run:** `-run 'TestAC36ANurseTradesAShiftEndToEnd/AC-28'` fails at once with "shiftID is empty: run the whole sequence, not one step". The three later steps each log a "skipping …" line.
- **Mutation:** I temporarily inverted the `Requested` check, and the AC-28 step went red. I restored the file before committing.

**Feedback addressed:**
- **Blocking 1 (review 1):**
  - In the AC-28 step, after Nok's 201, the test re-reads her Open for me. It asserts a single row for `shiftID` with `Requested` true and `CanRequest` false.
  - In the AC-18/AC-29 step, Malee's panel check now also asserts `p.Requests[0].State == "active"`.
- **Blocking 2 (review 2):**
  - In the AC-14 step, after publish, Malee's `my-shifts` for the 10th must hold exactly `shiftID`. Her empty 10th after the trade now means she gave the shift away, not that the query misses it.
  - Before Ploy's empty Open for me check, `GET /api/v1/session` must return 200 for her. Her empty list is then about reach, not access.
- **Review 3:** In the final step, neither Suda nor Ploy may have a `trade.approved` notice. Otherwise it fails with "a bystander was told of the approval".
- **Review 4:** `step` now logs `skipping %q: an earlier step failed`. A new `need(t, name, id, ...)` helper fails a step at once if an ID carried from an earlier step is empty. Every step after setup calls it with the IDs it uses. The doc comment says so.
- **Review 5:** The `/units` decode is guarded with `t.Fatalf("units = %s, want the root unit", raw)` instead of indexing `[0]`.
- **Review 6:** I did both forms you allowed:
  - **Cutoff:** the setup step reads `GET /api/v1/settings` `tradeCutoffHours`. It fails clearly unless the cutoff for the morning on the 10th (08:00 Bangkok) is still more than an hour away.
  - **Zone:** the roster step asserts `draft.TimeZone == "Asia/Bangkok"`.
- **Review 8:** The local `has` is gone; the test imports `slices` and uses `slices.Contains`.
- **Review 9:** After reading `/people`, the test fails clearly if N001, N002, N003, N004 or R001 is missing.
- **Review 7:** not taken, as instructed.

**Plan deviations:** None. Review 6 does not pin the cutoff; it reads it and asserts the date is clear of it. The small risk the review raised, a run that straddles Bangkok midnight on a month's last day, is not addressed.

**Not done:** The same unguarded `[0]` on `/units` is still in listing_journey_test.go:119-121. That file is outside this round's scope.

## QA

### Round 1

**Verdict:** PASS

The full Go and Vitest suites pass, nothing is skipped, and the coverage check passes for all 8 ACs. The developer's journey does run through the real `vein-api` server and database, and its assertions cannot pass vacuously. It does leave parts of several ACs unasserted, so I added a second journey through the real server to cover them. It passed on its first run. None of the gaps turned out to be a bug.

**Commands:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok, 0 skipped
- `pnpm test:json` (src/web) → exit 0, 826 of 826 passed, 0 pending or todo
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-097 --check --list-tests` → exit 0
- Leftover `vein_scratch_%` roles and databases → 0 and 0

**Tests added:** `TestAC36QATradeJourneyBoundaries`, which has 9 ordered subtests named with AC ids, in `/home/user/Vein/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go`, commit `5960f26`. It covers these parts the developer's journey leaves unasserted:
- **AC-20:** every field of an Open for me row: type, date, unit, holder (Malee), status, 300 baht on-top, and times of 08:00 for 8 hours in Bangkok.
- **AC-25:** every failing check has a limit and an actual value that differ, plus the eligibility check it names. This holds both in Open for me and in Suda's panel (`myReport` is block, `canRequest` is false).
- **AC-26:** a release with `onTop: 300`, after which Malee still holds the shift (detail and her own shifts on the 10th). A second release is refused with 409.
- **AC-28:**
  - Nok sees her passing results before she requests.
  - Her second request is refused with 409.
  - Her panel then shows her one active request, and Open for me marks the shift requested.
  - Lek withdraws his request (state `withdrawn`), and Kai cannot withdraw Nok's.
- **AC-29:** the holder's panel lists only live requests (Nok's and Kai's, not Lek's withdrawn one), each with its outcome and rule results. After the pick the shift is pending and still Malee's.
- **AC-33:** Vera, an approver at the root (not an Org Admin), gets an empty queue and no `trade.picked` notice, because Ward 5 has its own approver.
- **AC-36:**
  - The decision view shows Nok's request checked again.
  - After approval Nok holds the shift (`traded`) and Kai's other live request is `declined`.
  - Lek's request stays `withdrawn`.
  - The `trade_decisions` row reads: approved, by Rosa, Malee to Nok, with a non-empty results array. This is read through `testdb.InOrg`.

| AC | Tests | Result |
|---|---|---|
| AC-18 | `TestAC36ANurseTradesAShiftEndToEnd/AC-18/AC-29/Malee's_trades_ask_her_to_pick,_and_she_picks_Nok`; Vitest `OpenForMe.test.tsx` "AC-18 the dashboard's trades" | pass |
| AC-20 | `TestAC36ANurseTradesAShiftEndToEnd/AC-20/AC-25/...`; `TestAC36QATradeJourneyBoundaries/AC-20/Nok's_Open_for_me_row_shows_type,_times,_unit,_holder,_status_and_on-top`; Vitest `OpenForMe.test.tsx` "AC-20 and AC-25 Open for me" | pass |
| AC-25 | `TestAC36ANurseTradesAShiftEndToEnd/AC-20/AC-25/...`; `TestAC36QATradeJourneyBoundaries/AC-25/Suda's_list_and_panel_show_the_failing_check_with_its_limit_and_actual_value,_and_Request_disabled`; Vitest `TradePanel.test.tsx`, `OpenForMe.test.tsx` | pass |
| AC-26 | `TestAC36ANurseTradesAShiftEndToEnd/AC-26/Malee_offers_her_morning,_with_a_reason`; `TestAC36QATradeJourneyBoundaries/AC-26/Malee_releases_with_an_on-top_amount,_and_stays_responsible_for_the_shift`; Vitest `TradePanel.test.tsx` AC-26 | pass |
| AC-28 | `TestAC36ANurseTradesAShiftEndToEnd/AC-28/Nok_requests_it;_...`; `TestAC36QATradeJourneyBoundaries/AC-28/Nok_sees_her_results_before_confirming,_requests_once_only;_Lek_withdraws`; Vitest `TradePanel.test.tsx` AC-28 | pass |
| AC-29 | `TestAC36ANurseTradesAShiftEndToEnd/AC-18/AC-29/...`; `TestAC36QATradeJourneyBoundaries/AC-29/Malee_sees_each_live_request_with_its_outcome_and_results,_picks_Nok,_and_the_routed_approver_is_told`; Vitest `TradePanel.test.tsx` AC-29 | pass |
| AC-33 | `TestAC36ANurseTradesAShiftEndToEnd/AC-33/AC-36/the_ward's_approver_approves_from_the_queue`; `TestAC36QATradeJourneyBoundaries/AC-33/the_approver_at_the_root_is_not_routed_past_the_ward's_own`; Vitest `Approvals.test.tsx` AC-33 | pass |
| AC-36 | `TestAC36ANurseTradesAShiftEndToEnd/AC-36/Nok_holds_the_shift,_and_both_nurses_are_told`; `TestAC36QATradeJourneyBoundaries/AC-36/Rosa_approves:_Nok_holds_it,_Kai's_request_is_declined,_the_results_are_saved_with_the_decision`; Vitest `Approvals.test.tsx` AC-36 | pass |

**Judgement on the developer's journey** (`/home/user/Vein/src/server/cmd/vein-api/trade_journey_test.go`, commit `ca3413b`):
- **Real server:** it starts the real server with `startServe` against `testdb.New`, and every assertion goes over HTTP.
- **Not vacuous:** each negative check reads a field that a positive check in the same test also matches, so a wrong field name would make the test fail:
  - the empty `reason` for Nok and Suda, against "Family" for Malee and Rosa;
  - `request.created` missing from Suda's history, against present in Nok's and Malee's;
  - Rosa's empty results, against Suda's failing `eligibility` result.
- **Status codes:** they are exact (`expect` fails on any other status), and the step chain stops at the first failure.
- **Gaps (closed by my test):** it did not assert:
  - the AC-20 row fields or the on-top amount;
  - AC-25's limit and actual value, or that Request is disabled in Suda's panel;
  - AC-26 "holder stays responsible";
  - AC-28 "results before confirming", "at most one active request" and withdrawal;
  - AC-29's per-request outcome;
  - AC-36 "other requests declined" and "rule results saved with the decision". It had only one live request, so declining could not be seen.

**Vitest coverage of the screens:** it exists as the ticket claims, and it all passes:
- `/home/user/Vein/src/web/src/components/TradePanel.test.tsx` (AC-25, AC-26, AC-28, AC-29)
- `/home/user/Vein/src/web/src/screens/OpenForMe.test.tsx` (AC-18, AC-20, AC-25)
- `/home/user/Vein/src/web/src/screens/Approvals.test.tsx` (AC-33, AC-36)
- the QA files `OpenForMe.qa.test.tsx`, `TradePanel.qa.test.tsx` and `Approvals.qa.test.tsx`

**Regressions:** None

**Coverage check:** Summary: pass 8 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

**Line coverage:** cmd/vein-api 98.2%, audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 86.8%, line 81.8%, names 100.0%, notice 78.3%, org 94.0%, people 91.3%, rbac 74.8%, roster 83.5%, rosterimport 90.1%, rules 92.6%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.3%, track 95.2%, trade 80.4%.

No production code was changed, nothing was pushed, and no packages were added. The only file committed is the new test file.


## Feedback

### Round 1

QA verdict: PASS (5960f26 adds `TestAC36QATradeJourneyBoundaries`, 9 subtests). The code review found 9 items on `trade_journey_test.go`: 2 block this ticket, 6 ride along and 1 is not taken.

**Blocking**
1. Review 1: `Requested` is only asserted false, which is the zero value, and `Requests[].State` is never asserted. After Nok's 201, assert her Open for me row is `Requested` with `CanRequest` false, and assert the panel request's state is `active`.
2. Review 2: give the empty-means-absent checks positive proof. Assert Malee's 10th holds the shift before the trade, and that Ploy's session answers 200 before her empty Open for me.

**Ride along**
- Review 3: assert that bystanders (Suda, Ploy) get no `trade.approved` notice.
- Review 4: log a skipped step, and fail fast in a step that needs a carried ID that is empty.
- Review 5: guard the empty `/units` list with `Fatalf` instead of panicking on index 0.
- Review 6: make the cutoff and zone assumptions explicit. Either check the date is clear of the org's cutoff, or read the roster's zone back and assert `Asia/Bangkok`.
- Review 8: use `slices.Contains` in place of the local `has`.
- Review 9: after reading `/people`, fail clearly if an imported staff ID is missing.

**Not taken**
- Review 7: a shared journey-setup helper across the five journey files. That is a refactor of files this ticket does not own, so it is recorded for the story review.

### Round 2 — verification

QA's round-1 verdict was PASS, so QA was not re-run. The orchestrator checked commit `c5f3dcd`:
- `gofmt -l .` printed nothing, and `go vet ./cmd/vein-api/` passed.
- `go test -race -count=1 -run TestAC36 ./cmd/vein-api/` passed: 17 subtests, 8 from the developer's journey and 9 from QA's.
- The developer's full run had all 21 packages ok.
- The VEIN-097 coverage check passes, and there are no leftover `vein_scratch_%` roles or databases.

Carried to the story review:
- Review 7: a shared journey-setup helper.
- The unguarded `[0]` on `/units` in listing_journey_test.go.
- A run that straddles Bangkok midnight at month end.

---
id: VEIN-093
title: List open shifts and trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 12)
acs: [AC-18, AC-19, AC-20, AC-21, AC-25, AC-59]
deferred: []
depends_on: [VEIN-092]
status: done
---

# VEIN-093 — List open shifts and trades over the API

## Goal

The listing views learn about trades (D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-19 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-20 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-21 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-25 | Task 12 of plan 8 | Screens → Tasks 13, 15 |
| AC-59 | Task 12 of plan 8 | Screens → Tasks 13, 15 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 12.

- **`trade.OpenFor`** is Open for me: the open listings of the person's
  track, not their own, whose unit is within reach of one of their units,
  eligible or not, each with their results and whether they may request
  it, for at most 42 days. One `rules.Checker` serves the whole range
  (AC-59: 98 listings of a 50-person ward's month in about 110 ms).
- **`trade.MineOf`** is a person's active listings, each with its live
  requests counted, and their live requests.
- `GET /open-shifts?from=&to=` and `GET /my-trades`, `member` routes.
- Every vein in the listing views carries its active listing
  (`listing`: kind, state, on-top), and its status reads `open` or
  `pending` while it has one (AC-20). A vein's history shows the trade
  actions with their state, on-top amount and reason (AC-21); the detail
  screen learns the three new fields' names. A notice names its shift
  (`shiftId`).

## Implementation

### Round 1

**Commits:** `5409b79` VEIN-093 feat: list open shifts and trades over the API

**Files:**
- New: /home/user/Vein/src/server/internal/trade/open.go, /home/user/Vein/src/server/internal/trade/views.go, /home/user/Vein/src/server/internal/trade/open_test.go, /home/user/Vein/src/server/internal/httpapi/open.go, /home/user/Vein/src/server/internal/httpapi/open_test.go
- Changed: /home/user/Vein/src/server/internal/trade/request.go, /home/user/Vein/src/server/internal/trade/release.go, /home/user/Vein/src/server/internal/roster/views.go, /home/user/Vein/src/server/internal/audit/read.go, /home/user/Vein/src/server/internal/audit/read_test.go, /home/user/Vein/src/server/internal/httpapi/veins.go, /home/user/Vein/src/server/internal/httpapi/decisions.go, /home/user/Vein/src/server/internal/httpapi/notices.go, /home/user/Vein/src/server/internal/httpapi/trades.go, /home/user/Vein/src/server/internal/httpapi/routes.go, /home/user/Vein/src/server/internal/httpapi/openapi.json, /home/user/Vein/src/web/src/api/schema.ts (regenerated), /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json, /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx

**Checks (all run this round):**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- Leftover `vein_scratch_%` roles and databases → 0 and 0
- `cd src/web && pnpm gen:api` → exit 0
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm build` → exit 0
- `pnpm test` → exit 0, 653 passed
- AC-59 (non-race run): 98 listings with rule results in about 147 ms. It also passed the under-1s check in the race run.

**Plan deviations:**
1. **Refusals are shared with `Preview`.** `trade.Offered` has `Refused error` in place of the plan's `Rejected bool`. I split `requestable` into its reads plus a pure `refusal(...)` function (same order as before). `OpenFor` calls `refusal` with bulk reads, so it refuses exactly as `Preview`/`MakeRequest` do (holder, inactive, cutoff, rejected before, already requested). A test checks this listing by listing against `Preview`. `cutoffPassed` is now shared by `beforeCutoff` and `refusal`.
2. **Reach is decided in one place.** The plan's `reachOf`/`inside` became exported `trade.InReach`/`trade.ReachTree`. The httpapi `inReach` now just calls it, so Open for me and `tradeShift`/`seesShift` use the same reach rule.
3. **`roster.CheckRange` is new.** It holds the date-range check that `HeldBy` already did, and `HeldBy` and `OpenFor` both call it. `roster.ListedIn` is as the plan has it, and answers nil for no IDs.
4. **`MineOf` returns more and costs fewer queries.** It returns `[]MyListing{Listing, Shift, Requests}` and `[]MyRequest{Request, Listing, Shift}` in a fixed number of queries, instead of the plan's per-listing `GetShift`, `Requests` and `Get` calls. Live requests are counted in SQL. It keeps only shifts of published rosters, soonest first. `listMyTrades` is built on that.
5. **Who sees what:**
   - Open for me's listing (`VeinListing`: id, kind, state, onTop) never carries a reason. The report goes through `requesterReport`.
   - `canRequest` also needs `trade.participate`. Someone without it still sees the list, but every row says they cannot request. It is not a 403, because the dashboard calls this route for everyone.
   - In `/my-trades`, the holder's own listings get their reason through `seesReason`. A requester's entries show the listing without its reason.
6. **History reasons follow the existing reason rules, which contradicts the plan's own AC-21 test.** That test has a unit-mate (Cat) read "Family" before she is picked. In my version she can't. `state`, `onTop` and `reason` are now history fields, but a reason someone wrote (on `listing.released`, `listing.approved`, `listing.rejected` or `shift.reassigned`) shows only to:
   - its author;
   - for a release, whoever `seesReason` allows;
   - for a rejection, the rejected requester and the holder who released the shift;
   - for an approval or reassignment, the holders before and after.

   Vein's own codes (`listing_cancelled` and the like) show to everyone. To support this I added `ActorID` to `audit.Recorded`, read from `actor_person_id`, with its own test.
7. **Smaller changes:**
   - `listShift` (approvals, decisions, reassign) now shows the active listing and the open/pending status. `postVacancy` still uses `veinOf` as before.
   - The English label for the `state` history field is "State" (Thai "สถานะ"), not the plan's "Listing", because request events also carry a state.
   - `openapi.json` documents all of the above.

**Not done:**
- `GET /shifts/{id}` (vein detail) still uses `shiftAccess` only. A person who sees a listed shift from another unit within their boundary (Open for me, the trade panel) gets 404 on the shift's detail and history. AC-25 says "in Open for me or its detail", so the screen tasks (13/15) will likely hit this. Widening it would also expose that shift's history, so I left it for a decision.
- There is no dedicated test for the approval/reassignment reason branch (holders before and after); the release and rejection branches are tested over the API.


### Round 2

**Commits:** `c02c1b0` VEIN-093 fix: open a listed shift's detail within reach, hide others' requests in history, skip rule checks for non-traders

**Files:**
- /home/user/Vein/src/server/internal/httpapi/veins.go
- /home/user/Vein/src/server/internal/httpapi/trades.go
- /home/user/Vein/src/server/internal/httpapi/open.go
- /home/user/Vein/src/server/internal/httpapi/open_test.go
- /home/user/Vein/src/server/internal/httpapi/openapi.json
- /home/user/Vein/src/server/internal/trade/open.go
- /home/user/Vein/src/server/internal/trade/open_test.go
- /home/user/Vein/src/server/internal/trade/request.go
- /home/user/Vein/src/web/src/api/schema.ts (regenerated)
- /home/user/Vein/src/web/src/i18n/en.json
- /home/user/Vein/src/web/src/i18n/th.json
- /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx
- /home/user/Vein/src/web/src/screens/VeinDetailScreen.test.tsx

**Checks (all run this round):**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok. This includes QA's `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail`, which now passes.
- `cd src/web && pnpm gen:api` → exit 0
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` → exit 0
- `pnpm test` → exit 0, 654 passed
- `ac_coverage.py ... --ticket VEIN-093 --check` → exit 0, `Check: PASS`. All 6 ACs pass (AC-25 has 42 passing tests, AC-21 has 88).
- Leftover `vein_scratch_%` roles and databases → 0 and 0
- AC-59 (trade package, non-race run): 98 listings with rule results in about 106 ms. Round 1 took about 147 ms.

**Feedback addressed:**
- **Blocking 1 (QA AC-25 / review 5):** a shift with an active listing within the caller's reach now opens in `GET /shifts/{id}`.
  - `getShift` falls back to a new `seesListed` check when `shiftAccess` says not-found on a published shift. It returns the shift and its listing with an empty history.
  - The reach check is now one helper, `reaches`, used by `tradeShift`, `seesShift` and `getShift`.
  - New test `TestAC25AListedShiftWithinReachOpensWithoutItsHistory`:
    - Bea gets the detail with no history and no reason.
    - Dee still gets the history.
    - Cat's unlisted shift is 404 for Bea.
    - Once the listing is cancelled, the shift is 404 for Bea again.
- **Blocking 2 (review 1):** callers without `trade.participate` no longer get rule results.
  - New `trade.OpenUnchecked` returns the same listings without running the rules.
  - `Offered` has a new `Checked` field, and `CanRequest()` is false unless the rules ran.
  - `listOpenShifts` uses `OpenUnchecked` for these callers, so each report is empty (outcome pass, no results). openapi.json says so.
  - Tests: new `TestAC25OpenUncheckedListsWithoutResults` in the trade package, plus a stricter check in the "someone who does not trade" subtest of `TestAC18AC21TheListingViewsShowTrades`.
- **Blocking 3 (review 2):** history events about a request now show only to the people it concerns.
  - Who sees them: the requester, the shift's holder (the current one or the one who released it), and anyone holding `trade.approve` at the shift's unit.
  - The events are `request.created`, `request.withdrawn` and `request.declined`. Anyone else does not get them at all.
  - On other events, the requester's name as actor is blanked for anyone else. For example, `listing.reopened` after the picked requester withdraws.
  - openapi.json documents this in the route summary and the `actor` field.
  - New test `TestAC21TheHistoryShowsARequestOnlyToWhomItConcerns`: Ann (holder), the approver and Cat see Cat's request; Dee sees only her own; a trading unit-mate and an unprivileged member see none. `listing.picked` still shows Ann as actor.
- **Review 3:** Open for me checks each open listing as no listing (`""`), so trade counts and pending takes are read once per person and month. `MakeRequest` and `Preview` still pass the real listing ID.
- **Review 4:** the Open for me query now filters to the units within reach (`AND unit_id = ANY($5::uuid[])`). `InReach` still makes the final per-shift check.
- **Review 6:** the detail screen translates history `state` values and Vein's own reason codes (new `vein.states.*` and `vein.reasonCodes.*` keys in en and th). A reason someone wrote, on `listing.released`, `listing.approved`, `listing.rejected` or `shift.reassigned`, shows as written. An unknown value shows as it came. New Vitest case in `VeinDetailScreen.test.tsx`.
- **Review 7:** new test `TestAC21AnApproversReasonShowsToTheHoldersBeforeAndAfter` covers three cases:
  - Approval: the actor and the holders before and after see the reason; a unit-mate does not.
  - Vacancy approval with no holder before: the actor and the holder after see it; a unit-mate and a member do not.
  - Reassignment: the actor and the holders before and after see it; two unit-mates do not.
- **Review 8:** `var asked asked` in request.go is renamed to `seen`.
- **Review 9:** each unit's nearest boundary is now looked up once per Open for me call, through a small `boundaryCache` wrapper that `InReach` reads.

**Plan deviations:**
- A blanked actor name would have read as " changed this shift", so the detail screen now shows "Someone changed this shift" (new `vein.someone` key in en and th). Vein's own events still show the actor name the API sends.
- I left globals.css and the staff dashboard alone.

**Not done:** None. No QA file was edited, and no diff was held back.

## QA

### Round 2

**Verdict:** PASS. The full Go suite and all web checks pass, nothing was skipped, and the VEIN-093 coverage check passes. The AC-25 test that failed in round 1 now passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0; all 21 packages ok, 0 SKIP
- `cd src/web && pnpm format:check` / `lint` / `typecheck` / `check:api` / `test:json` / `build` → exit 0 each; vitest 654 total, 654 passed, 0 failed, 0 pending
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-093 --check --list-tests` → exit 0
- Leftover `vein_scratch_%` roles and databases → 0 and 0

**Tests added:**
- **Round 1**, commit `a3f928b`, unchanged, in `/home/user/Vein/src/server/internal/httpapi/open_qa_acceptance_test.go`:
  - `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail`
  - `TestAC25QAAnUnbookableShiftIsShownWithEveryFailingCheck`
  - `TestAC21QAHistoryShowsATradesStateAndOnTop`
  - `TestAC58QAAnotherOrganisationsListingIsNotInOpenForMe`
- **Round 2**, commit `853aa00`, `TestAC25QAOpenForMeReportsWhatPreviewReports` in `/home/user/Vein/src/server/internal/trade/open_qa_acceptance_test.go`.
  - Why: round 2 changed `OpenFor` to check each listing as if there were no listing (`c.check(..., "")` instead of the listing's ID). Nothing proved its results still equal `Preview`'s; the existing test compared only refusals.
  - What it does: Cat has 3 approved trades and 1 pending one in November, the pending one right before a listed afternoon. It asserts, listing by listing, that `OpenFor`'s results deep-equal `Preview`'s for Cat (3 listings), Dee (3) and Eve (0). It also asserts that Cat's trade quota and continuous-duty checks fail.

| AC | Tests | Result |
|---|---|---|
| AC-18 | `TestAC18AC21TheListingViewsShowTrades/AC-18/*`, `TestAC18MineOf/*` | pass (69) |
| AC-19 | `TestAC18AC21.../AC-19/*`, `TestAC20AC25OpenForMe/AC-19/*` | pass (47) |
| AC-20 | `TestAC18AC21.../AC-20/*`, `TestAC20AC25OpenForMe`, `TestAC20OpenForMeLeavesOutPendingAndOtherTracks`, `TestAC20ActiveForShifts` | pass (64) |
| AC-21 | `TestAC21QAHistoryShowsATradesStateAndOnTop/AC-21/*`, `TestAC21TheHistoryShowsARequestOnlyToWhomItConcerns`, `TestAC21AnApproversReasonShowsToTheHoldersBeforeAndAfter` | pass (88) |
| AC-25 | `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail/AC-25/its_detail_opens_for_Bea_at_Ward_5B`, `TestAC25QAAnUnbookableShiftIsShownWithEveryFailingCheck/*`, `TestAC25QAOpenForMeReportsWhatPreviewReports/*`, `TestAC25AListedShiftWithinReachOpensWithoutItsHistory/*`, `TestAC25OpenUncheckedListsWithoutResults` | pass (47) |
| AC-58 | `TestAC58QAAnotherOrganisationsListingIsNotInOpenForMe/AC-58/*` (another organisation's listed shift is 404 on both `/shifts/{id}` and `/trade`, and absent from Open for me and my trades) | pass |
| AC-59 | `TestAC59OpenForMeForAMonthTakesUnderASecond` | pass (3) |

**How the round-2 changes hold up against the story:**
- **`GET /shifts/{id}` for a listed shift within reach (AC-25):** it now opens for Bea in Ward 5B. Access is widened only for a published shift with an active listing within the caller's reach. An unlisted shift, or one whose listing was cancelled, is still 404. Stage 1's "another ward's shift is not found" test still passes.
- **Callers without `trade.participate`:** they get empty reports and nothing they can request from `/open-shifts`. This fits AC-25, because no Request button can be enabled for them.
- **`request.*` history events:** they show only to the requester, the holder and approvers at the shift's unit, with the requester's name blanked for anyone else. This fits AC-21 and AC-28, and is consistent with the trade panel.
- **Reach filter in `OpenFor`:** the SQL now only reads units within the caller's reach. That doesn't change what is listed (Eve beyond the boundary still sees 0), and AC-59 still passes.

**Non-blocking note:** someone who sees a shift only through Open for me (Bea) gets its detail with an empty history. AC-21 lists "history" without qualification, so this is a privacy choice the product owner may want to confirm. AC-25 itself only requires the detail with the checks, so I am not blocking on it.

**Regressions:** None.

**Coverage check:** `Check: PASS`

**Line coverage:** reported, not a gate.

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.2% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 86.8% |
| line | 81.8% |
| names | 100% |
| notice | 78.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 74.8% |
| roster | 83.5% |
| rosterimport | 90.1% |
| rules | 92.6% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100% |
| testdb | 74.9% |
| track | 95.2% |
| trade | 80.3% |

No production code was changed and nothing was pushed.

## Feedback

### Round 1

QA verdict: FAIL (a3f928b, 4 tests). A listed shift that a person in a sibling ward sees in Open for me answers 404 on its detail, and AC-25 says it is shown "in Open for me or its detail". The code review found 9 items: 2 more block this ticket and 6 ride along. QA's two judgements are taken: history reasons follow the reason rules (not the plan's AC-21 test), and the detail must load.

**Blocking**
1. QA and review 5: `GET /shifts/{id}` answers 404 for a listed shift within the caller's reach that `shiftAccess` does not grant. Decision: a shift with an active listing within the caller's reach (the same check `tradeShift` uses) returns the shift and its listing, with an empty history unless `shiftAccess` passes. An unlisted shift of another ward stays 404. QA's failing test `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail` must pass.
2. Review 1: `GET /open-shifts` returns rule reports to callers without `trade.participate`, and runs every rule for them. For a non-participant return an empty report and skip the checks; say so in openapi.json.
3. Review 2: the shift history shows other people's requests (`request.*` events with the requester's name and state, and the picked requester on `listing.picked`) to anyone who can open the shift, which contradicts the panel's rule that each person sees only their own request. Show those events, and the requester's name, only to the holder, that requester, and approvers at the shift's unit. Test it.

**Ride along**
- Review 3: Open for me checks each listing with its own ID as `exceptID`, which defeats the checker's cache; an open listing is in neither count, so check with `""` there and keep the real ID in `MakeRequest` and `Preview`.
- Review 4: filter the Open for me query to units inside the caller's nearest boundaries before loading, keeping `InReach` as the check.
- Review 6: translate history `state` values and Vein's own reason codes on the detail screen; show raw text only for a reason someone wrote.
- Review 7: test the approval and reassignment branch of `seesEventReason` (holders before and after and the actor see it; an unrelated unit-mate does not; a vacancy approval with no holder before).
- Review 8: rename `var asked asked` in request.go so it no longer shadows the type.
- Review 9: look up each unit's nearest boundary once per Open for me call instead of once per shift.

### Round 2

Verified by the orchestrator at `853aa00`, with QA's round-2 report above (PASS, `853aa00` adds a test that Open for me reports what Preview reports). The three blocking items and the six ride-along items are fixed, with tests, and QA's round-1 AC-25 test now passes.

- `gofmt -l .` printed nothing, `go vet ./...` exit 0; QA ran `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` (all 21 packages ok) and the web checks (all exit 0)
- `ac_coverage.py --ticket VEIN-093 --check` (with its own full Go run): Check: PASS
- No `vein_scratch_%` roles or databases left

No blocking items remain. Recorded for the story review: someone who sees a shift only through Open for me gets its detail with an empty history (AC-21 lists history without qualification, so the product owner may want to confirm this); history reasons follow the reason rules rather than the plan's AC-21 test.

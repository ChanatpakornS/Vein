---
id: VEIN-093
title: List open shifts and trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 12)
acs: [AC-18, AC-19, AC-20, AC-21, AC-25, AC-59]
deferred: []
depends_on: [VEIN-092]
status: dev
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


## QA

### Round 1

**Verdict:** FAIL. A shift that a person in a sibling ward sees in Open for me still answers 404 when they open its detail, and AC-25 says the shift must show "in Open for me or its detail".

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 1. All 21 packages pass except `internal/httpapi`, where only my new test `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail/AC-25/its_detail_opens_for_Bea_at_Ward_5B` fails. Nothing was skipped.
- `cd src/web && pnpm format:check` / `lint` / `typecheck` / `check:api` / `test:json` / `build` → exit 0 each. Vitest ran 653 tests: 653 passed, 0 failed, 0 pending.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-093 --check --list-tests` → exit 1
- Leftover `vein_scratch_%` roles and databases → 0 and 0

**Tests added:** 4 tests, in `/home/user/Vein/src/server/internal/httpapi/open_qa_acceptance_test.go`, commit `a3f928b`. No trade-package test was needed.
- `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail`
- `TestAC25QAAnUnbookableShiftIsShownWithEveryFailingCheck`
- `TestAC21QAHistoryShowsATradesStateAndOnTop`
- `TestAC58QAAnotherOrganisationsListingIsNotInOpenForMe`

| AC | Tests | Result |
|---|---|---|
| AC-18 | `TestAC18AC21TheListingViewsShowTrades/AC-18/*`, `TestAC18MineOf/*` | pass |
| AC-19 | `TestAC18AC21TheListingViewsShowTrades/AC-19/*`, `TestAC20AC25OpenForMe/AC-19/*` | pass |
| AC-20 | `TestAC18AC21TheListingViewsShowTrades/AC-20/*`, `TestAC20AC25OpenForMe`, `TestAC20OpenForMeLeavesOutPendingAndOtherTracks`, `TestAC20ActiveForShifts` | pass |
| AC-21 | `TestAC18AC21.../AC-21/*`, `TestAC21QAHistoryShowsATradesStateAndOnTop/AC-21/*` (state, on-top amount, Vein's own reason codes), `TestAC21AboutNamesTheActor` | pass |
| AC-25 | `TestAC25QAAnUnbookableShiftIsShownWithEveryFailingCheck/AC-25/*`, `TestAC20AC25OpenForMe/AC-25/*` | pass |
| AC-25 | `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail/AC-25/its_detail_opens_for_Bea_at_Ward_5B` | **fail** |
| AC-59 | `TestAC59OpenForMeForAMonthTakesUnderASecond` | pass |
| AC-58 | `TestAC58QAAnotherOrganisationsListingIsNotInOpenForMe/AC-58/*` | pass |

**Blocking findings:**
1. **AC-25** — the story says: "Given a shift inside a person's boundary that they cannot book, when it appears in Open for me **or its detail**, then it is greyed…".
   - **Expected:** a listed shift the person sees in Open for me opens in its detail. The detail screen needs `GET /shifts/{id}` for the shift itself (unit, date, times, holder, status, on-top amount). The trade panel's body has only `shiftId`.
   - **Actual:** I added Ward 5B under Surgery (AC-24's Cat/Ward 5A case) and Bea, with Staff at 5B.
     - `GET /open-shifts` lists Ann's Ward 5A listing for Bea.
     - `GET /shifts/{id}/trade` gives Bea her report.
     - `GET /shifts/{id}` → `404 {"error":{"code":"not_found"}}`, because `getShift` uses only `shiftAccess` (`veins.go:363`).
   - Dee is not affected: Staff at Surgery grants roster.view over Ward 5A.
   - Plan Task 13 shows a 404 as "missing" (plan line ~10788), and no later task widens the access. The ticket has `deferred: []`, so this gap belongs to this ticket.
   - The fix should widen access only for a shift with an active listing within the caller's reach, as `tradeShift` already does. The existing Stage 1 test "another ward's shift is not found" covers unlisted shifts, so it should keep passing.
   - Failing test: `TestAC25QAAShiftOfAnotherUnitInOpenForMeOpensItsDetail/AC-25/its_detail_opens_for_Bea_at_Ward_5B`.

**Judgements requested:**
- **(a) History reasons. Not a defect against the story.**
  - **What AC-21 requires:** the detail shows "unit path, date, type and times, track and minimum rank, holder, status, on-top amount and history". It requires the history and the on-top amount, but says nothing about who may read a free-text reason.
  - **What the story says about reasons elsewhere:** AC-47 sends a rejection reason to the taker and the holder only, and AC-50 limits audit events to Org Admins and approvers in scope. Neither gives a unit-mate the holder's personal release reason.
  - **What the plan's test expected:** its AC-21 test has Cat reading "Family" before she is picked. That is a plan-level expectation, and it contradicts the reason rule the trade panel already enforces (`seesReason`, introduced by the VEIN-091 fix). Showing the reason in history would leak what the panel hides.
  - **What the code does:** the history shows each trade event, its state and its on-top amount to anyone who sees the shift, and Vein's own codes such as `listing_cancelled` to everyone. Personal reasons show only to their author and the people the reason rules allow, which fits the story. My test `TestAC21QAHistoryShowsATradesStateAndOnTop` covers this, plus the developer's release and rejection cases.
  - **Not blocking:** the approval/reassignment branch of `seesEventReason` (holders before and after) is still untested, as the developer said.
- **(b) GET /shifts/{id} for a listed shift from another unit.** Yes, AC-25 requires the detail to load. "Appears in Open for me or its detail" assumes the detail exists for that person and shows the failing checks there. AC-47's notices also link to "the vein detail". This is blocking finding 1.

**Regressions:** None. Every failure is the new AC-25 test.

**Coverage check:** `Check: FAIL (VEIN-093 AC-25 fail)`. AC-18, AC-19, AC-20, AC-21 and AC-59 pass; AC-25 has 34 pass, 2 fail (the failing test and its subtest).

**Line coverage:** reported only, not a gate.
| Package | Coverage |
|---|---|
| cmd/vein-api | 98.2% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 86.6% |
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
| trade | 80.4% |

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


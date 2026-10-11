---
id: VEIN-093
title: List open shifts and trades over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 12)
acs: [AC-18, AC-19, AC-20, AC-21, AC-25, AC-59]
deferred: []
depends_on: [VEIN-092]
status: qa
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

Pending.

## Feedback

None yet.

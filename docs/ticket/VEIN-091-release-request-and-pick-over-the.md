---
id: VEIN-091
title: Release, request and pick over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 10)
acs: [AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52, AC-58]
deferred: []
depends_on: [VEIN-090]
status: dev
---

# VEIN-091 — Release, request and pick over the API

## Goal

Six `member` routes that check `trade.participate` themselves (D16).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-25 | Task 10 of plan 8 | Screen → Task 13 |
| AC-26 | Task 10 of plan 8 | Screen → Task 13 |
| AC-27 | Task 10 of plan 8 | Screen → Task 13 |
| AC-28 | Task 10 of plan 8 | Screen → Task 13 |
| AC-29 | Task 10 of plan 8 | Screen → Task 13 |
| AC-30 | Task 10 of plan 8 | Screen → Task 13 |
| AC-41 | Task 10 of plan 8 | Screen → Task 13 |
| AC-52 | Task 10 of plan 8 | Screen → Task 13 |
| AC-58 | Task 10 of plan 8 | Screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 10.

- `GET /shifts/{id}/trade`: a shift's trade panel for the caller: the
  cutoff, the toggles, the active listing, whether they may release or
  request, their own results (`trade.Preview`, AC-28) and request, and,
  for the holder, each request with its results (AC-29).
- `POST /shifts/{id}/release`, `POST /listings/{id}/cancel`,
  `POST /listings/{id}/requests`, `POST /listings/{id}/pick` and
  `POST /requests/{id}/withdraw`.
- A refusal that carries a report (`trade_blocked`) returns it in
  `params.report` (AC-41). A decline written by a recheck is kept although
  the call fails (`keepOnError`), as an expiry is.
- New error codes: `not_holder`, `not_requester`, `person_inactive`,
  `cutoff_passed`, `already_listed`, `on_top_off`, `on_top_invalid`,
  `reason_required`, `reason_invalid`, `own_shift`, `already_requested`,
  `rejected_before`, `trade_blocked`, `not_eligible`, `already_decided`,
  `wrong_kind`, each with Thai and English texts.

- Carried from VEIN-086 review 4: Pick and Review write AC-53 declines then return ErrNotEligible; confirm keepDeclines commits them for every such route and test it at the handler.

- Carried from VEIN-088 review 5: read the shift (`roster.GetShift`) to authorise at its unit before calling Candidates or Reassign. On ErrNotEligible, ErrBlocked, ErrOverrideRequired and ErrOverrideNotAllowed return the report from the error path too.

## Implementation

### Round 1

**Commits:** `877c8bc` VEIN-091 feat: release, request and pick over the API

**Files:**
- /home/user/Vein/src/server/internal/httpapi/trades.go (new)
- /home/user/Vein/src/server/internal/httpapi/trades_test.go (new)
- /home/user/Vein/src/server/internal/trade/preview.go (new)
- /home/user/Vein/src/server/internal/trade/preview_test.go (new)
- /home/user/Vein/src/server/internal/httpapi/errors.go
- /home/user/Vein/src/server/internal/httpapi/routes.go
- /home/user/Vein/src/server/internal/httpapi/openapi.json
- /home/user/Vein/src/web/src/api/schema.ts (regenerated with `pnpm gen:api`)
- /home/user/Vein/src/web/src/i18n/en.json
- /home/user/Vein/src/web/src/i18n/th.json

**Checks:** (all run this round)
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, 21 packages ok
- No `vein_scratch_%` roles or databases left (both counts 0)
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0
- `pnpm test` → exit 0
- I checked the red state: before the code existed, `go vet` failed with `undefined: tradeBody` and `undefined: trade.Preview`. I also commented out the `keepWrites` call for one run, and both keep-declines tests failed with the request still `active`.

**What the ticket asked for, and how it is met:**
- **Six routes.** `GET /shifts/{id}/trade`, `POST /shifts/{id}/release`, `POST /listings/{id}/cancel`, `POST /listings/{id}/requests`, `POST /listings/{id}/pick` and `POST /requests/{id}/withdraw`, all `member`, are in `routes.go` and `openapi.json`. The trade panel uses `trade.Preview` (AC-28), and for the holder it uses `trade.Review` with each request's results (AC-29).
- **Error codes.** All 16 new codes are mapped in `errors.go`, plus `rules.ErrOwnShift`, and each has Thai and English texts.
- **Carried note from VEIN-086 (declines kept on a refused pick).** `pickRequest` sets `keepOnError` through `trade.KeepsWrites`. Two handler tests in `TestAC53APickKeepsItsDeclinesWhenRefused` prove it:
  - a pick that answers `not_eligible` leaves the request declined (`not_eligible`) and committed;
  - a pick that answers `trade_blocked` with `params.report` leaves another requester's decline (`requester_inactive`) committed.
- **Review in the trade panel.** `TestAC53TheHoldersPanelDeclinesARequestNoLongerEligible` proves the GET commits the declines `Review` writes. `Review` itself returns no refusal, so it needs no keep-on-error handling.
- **Carried note from VEIN-088 (report on the error path).** `withReport(err, report)` puts the report into `params.report` and keeps any params the error already had. Request and pick use it for `ErrBlocked`. For `ErrNotEligible`, `trade.Pick` gives no report (the request was declined), so there is none to attach.
- **AC-58.** `TestAC58TradesStayInTheirOrganisation` shows all six routes answer 404 to another organisation's Staff. A person without `trade.participate` gets 403 `forbidden` on release and request.

**Plan deviations:**
1. **The contract file.** It is `src/server/internal/httpapi/openapi.json`, as the plan says, not `src/web/openapi.json` as the dispatch said. `pnpm gen:api` reads that file.
2. **Cancel and withdraw check `trade.participate`.** The plan's code checks it only on release, request and pick. I added it to cancel and withdraw to follow D16 and the ticket goal ("six routes that check trade.participate").
   - The GET does not refuse a caller without the permission. Instead, `canRelease` and `canRequest` are false for them, so the vein detail page still loads for, say, a Roster Manager who holds a shift.
3. **New error code `no_approver` (409).** `trade.ErrNoApprover`, which Pick and MakeRequest can return, was not in the plan's list and would otherwise have answered 500. It has Thai and English texts.
4. **`keepDeclines` became `keepWrites`.** It calls `trade.KeepsWrites` rather than the plan's local check for `ErrNotEligible`/`ErrExpired`.
5. **`trade.Preview` reads the shift through `publishedShift`.** The plan used `roster.GetShift`. With this, a Draft's shift reads as missing, as it does for the other actions.
6. **Extra tests beyond the plan.** On-top over the maximum gives `on_top_invalid` with `max`. Also covered: own shift, missing `requestId`, a second pick or cancel answering `already_decided`, and a non-holder cancel.
   - The plan's wording assumed `on_top_off`, but on-top is on by default for Nursing, so I tested `on_top_invalid` instead.

**Not done:**
- **Part of the VEIN-088 carried note belongs to Task 11 (the next ticket).** "Read the shift (`roster.GetShift`) to authorise at its unit before calling Candidates or Reassign" is about routes that are not in this ticket. The same goes for the report on `ErrOverrideRequired` and `ErrOverrideNotAllowed`, which only Approve and Reassign return. `withReport` and `keepWrites` are ready for those handlers.
- No QA test was changed, so nothing was held back and no diff was saved.


## QA

### Round 1

**Verdict:** PASS

The full Go and web suites pass with no skips, the coverage check passes, and none of the new acceptance tests found a bug. No production code was changed and nothing was pushed.

**Commands:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0
- `pnpm build` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-091 --check --list-tests` → exit 0
- Leftover `vein_scratch_%` roles and databases → 0 and 0

**Tests added:** commit `e9a365a`, all in `/home/user/Vein/src/server/internal/httpapi/trades_qa_acceptance_test.go`. The file is in package `httpapi`, so it can reuse the existing `trading` and `rostered` fixtures. It adds 9 test functions, 50 passing subtests in all:
- `TestAC26QAReleaseKeepsTheHolderAndTheOnTop`
- `TestAC26QAReleaseFollowsTheToggles`
- `TestAC26QAReleaseAndRequestStopAtTheCutoff`
- `TestAC26QADraftShiftHasNoTrade`
- `TestAC25QAThePanelShowsEveryFailingCheck`
- `TestAC28QAEachPersonSeesOnlyTheirOwnRequest`
- `TestAC29QASeveritiesAndThePick`
- `TestAC30QACancelDeclinesAndTellsEveryone`
- `TestAC52QAConflictingActionsOnOneListing`
- `TestAC58QATradePermissionsAndUnknownIDs`

| AC | Tests | Result |
|---|---|---|
| AC-25 | `TestAC25QAThePanelShowsEveryFailingCheck/*`: the panel shows duty failing at 1200 against a limit of 720, and eligibility failing with its limit and actual value; Request is unavailable; the request gets 409 `trade_blocked`. Also the developer's `TestAC41ABlockedRequestShowsItsChecks/AC-25/...` | pass |
| AC-26 | `TestAC26QAReleaseKeepsTheHolderAndTheOnTop/*`: on-top 500 is kept, an on-top of exactly the 100000 maximum is allowed, the holder stays the same after release. `TestAC26QAReleaseFollowsTheToggles/*`: 422 `reason_required` and 422 `on_top_off` once the toggles are flipped. `TestAC26QAReleaseAndRequestStopAtTheCutoff/*`: refused exactly at the cutoff (409 `cutoff_passed`), allowed one second before it. `TestAC26QADraftShiftHasNoTrade`: a Draft's shift answers 404. Also the developer's `TestAC26AC30ReleaseRequestPickOverTheAPI/AC-26/*` | pass |
| AC-27 | The developer's `TestAC26AC30ReleaseRequestPickOverTheAPI/AC-27/a_listed_shift_is_not_listed_again` (409 `already_listed`) | pass |
| AC-28 | `TestAC28QAEachPersonSeesOnlyTheirOwnRequest/*`: each requester sees only her own request; only the requester may withdraw; after a withdrawal it leaves the holder's list. `.../AC-28/at_the_cutoff_no_one_may_request`. Also the developer's AC-28 subtests (one live request, preview) | pass |
| AC-29 | `TestAC29QASeveritiesAndThePick/AC-41/{override,warn,off}`: the holder sees each request's outcome with limit and actual (480 of 60); the pick moves the listing to PENDING; a `trade.picked` notice goes to the requester and to the Surgery approver | pass |
| AC-30 | `TestAC30QACancelDeclinesAndTellsEveryone/{OPEN,PENDING}`: every active or picked request is declined; requesters, and the approver of a PENDING listing, get `trade.cancelled`; the holder keeps the shift | pass |
| AC-41 | `TestAC29QASeveritiesAndThePick/AC-41/*`: Override and Warn allow both request and pick, and Off is not checked. Block is covered by the developer's `TestAC41...` and `TestAC53APickKeepsItsDeclinesWhenRefused` | pass |
| AC-52 | `TestAC52QAConflictingActionsOnOneListing/*`: withdraw then pick → 409 `already_decided`, and the listing stays open; cancel then request → 409 `already_decided`. Also the developer's second-pick, second-withdraw and second-cancel subtests | pass |
| AC-58 | `TestAC58QATradePermissionsAndUnknownIDs/*`: no `trade.participate` → 403 on pick, cancel and withdraw; the panel gives no canRequest or canRelease to such a person; signed out → 401; unknown and malformed ids → 404 on all six routes; picking another organisation's request into this listing → 404, and the local request is unchanged. Also the developer's `TestAC58TradesStayInTheirOrganisation` | pass |

**Regressions:** None.

**Coverage check:** Check: PASS. Summary: pass 9 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0.

**Line coverage:** `internal/httpapi` 86.8%, `internal/trade` 82.5%. Every other package also passed.

Notes:
- The "refreshed view" part of AC-52 and the greyed-out display of AC-25 belong to the screen work in Task 13, as the ticket's AC table says, so they were not tested here.
- One thing to know for later tests: the cutoff test moves the clock forward by weeks, so it has to sign people in again after each jump. Their sessions run out over that gap and the API answers 401 `no_session`. This is expected behaviour, not a bug.


## Feedback

### Round 1

QA verdict: PASS (e9a365a, 10 tests, 50 subtests). The code review found 10 items: 3 block this ticket, 5 ride along, and 2 are not taken.

**Blocking**
1. Review 2: release, cancel, request, pick and withdraw skip the reach check the GET applies, so a member outside the shift's reach who holds a listing ID gets 403 or 409 answers (a state oracle, and their own rule results) where the GET answers 404. Answer 404 `not_found` on every mutating route for a shift or listing the caller cannot see, the same check `tradeShift` uses. Test it with a member outside reach.
2. Review 3: the panel shows the holder's free-text reason, and the holder's side of the rule results, to every member within reach. Return the reason only to the holder, the picked requester and the routed approvers; drop holder-side results from a non-holder's report unless AC-25 asks for them; skip `Preview` unless the caller participates, the listing is open and the cutoff has not passed. Test it with two requesters and an outsider.
3. Review 4: `withinReach` swallows the error from `tree.Contains`. Treat only `org.ErrUnknownUnit` as out of reach and return any other error.

**Ride along**
- Review 1 (partial): the GET writing AC-53 declines is plan decision D6 and stays. Say so on the route in openapi.json.
- Review 5: the pick handler keeps writes only for `ErrNotEligible` and `ErrBlocked`, not for everything `KeepsWrites` accepts.
- Review 6: `withReport` attaches a report only to `ErrBlocked`.
- Review 7: put the request checks (open, own shift, active, cutoff, rejected before, live request) in one trade function that both `MakeRequest` and the panel's `canRequest` use, so an inactive caller no longer sees canRequest true.
- Review 9: correct the pickRequest summary in openapi.json (the kind and state are checked before the holder; a malformed or unknown requestId is 404).

**Not taken**
- Review 1's read-only panel: D6 decides that the holder's review writes the declines, even on a GET.
- Review 8 (N+1 people reads on the holder panel): a listing has few requests; recorded for later.


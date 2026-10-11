---
id: VEIN-095
title: Decide trades in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 14)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55]
deferred: []
depends_on: [VEIN-094]
status: dev
---

# VEIN-095 — Decide trades in the browser

## Goal

Four screens for approvers, each a page under `(member)` (D18).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-32 | Task 14 of plan 8 | — |
| AC-33 | Task 14 of plan 8 | — |
| AC-36 | Task 14 of plan 8 | — |
| AC-37 | Task 14 of plan 8 | — |
| AC-38 | Task 14 of plan 8 | — |
| AC-39 | Task 14 of plan 8 | — |
| AC-40 | Task 14 of plan 8 | — |
| AC-55 | Task 14 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 14.

- **`/approvals`**: the queue, each trade with who gives and who takes it,
  each vacancy with its requests, leading to the decision; a person who
  approves nothing is told so and asks the API nothing.
- **`/approvals/decide?listing=…`**: the shift, and each request rechecked
  with its results. Approve where every check passes or warns; only
  "Approve with override" where a check fails at Override, enabled with
  the Rule Override permission and a reason (AC-37); no approval where one
  blocks (AC-38); Reject with an optional reason (AC-39). An expiry says
  so (AC-55).
- **`/vacancies/new`**: unit, date, type and minimum rank, by default the
  lowest (AC-32); posted, it opens the shift.
- **`/shifts/reassign?id=…`**: the candidates with their results, a
  required reason, and "Reassign with override" where a check fails
  (AC-40). Inside the cutoff, the trade panel leads a person who may
  reassign there; the panel reads the clock once, when it opens.

## Implementation

### Round 1

The four approver screens are built and committed. All six web checks were run this round and passed; no Go code was touched.

**Commits:** `6fd4362` VEIN-095 feat: decide trades in the app

**Files:**
- New pages:
  - /home/user/Vein/src/web/app/(member)/approvals/page.tsx
  - /home/user/Vein/src/web/app/(member)/approvals/decide/page.tsx
  - /home/user/Vein/src/web/app/(member)/shifts/reassign/page.tsx
  - /home/user/Vein/src/web/app/(member)/vacancies/new/page.tsx
- New screens:
  - /home/user/Vein/src/web/src/screens/ApprovalsScreen.tsx
  - /home/user/Vein/src/web/src/screens/DecisionScreen.tsx
  - /home/user/Vein/src/web/src/screens/ReassignScreen.tsx
  - /home/user/Vein/src/web/src/screens/VacancyScreen.tsx
- New test: /home/user/Vein/src/web/src/screens/Approvals.test.tsx (32 tests)
- Changed:
  - /home/user/Vein/src/web/src/api/trades.ts
  - /home/user/Vein/src/web/src/components/TradePanel.tsx
  - /home/user/Vein/src/web/src/components/TradePanel.test.tsx (3 AC-40 tests added)
  - /home/user/Vein/src/web/src/components/RuleReport.tsx
  - /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx
  - /home/user/Vein/src/web/src/i18n/en.json and th.json

**Checks** (in src/web):
- `pnpm format:check` → exit 0, clean
- `pnpm lint` → exit 0, no problems
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0, schema up to date
- `pnpm test:json` → exit 0, 743 passed
- `pnpm build` → exit 0; `/approvals`, `/approvals/decide`, `/shifts/reassign` and `/vacancies/new` are among the pages
- `ac_coverage.py --ticket VEIN-095` with the vitest results → all 8 ACs pass (AC-32, 33, 36, 37, 38, 39, 40, 55)

**Plan deviations:**
- **API changes since the plan:**
  - `RuleReport` now needs `names` (added by VEIN-094). The decision and reassign screens build it from units and tracks plus the shift's `trackId`.
  - The reassign screen also loads the shift with `useVein`, both for `names` and to show the shift and its holder.
  - Reassign treats an overlap, or a failed track/boundary/level eligibility check, as something no override can fix. It shows those with a hint and sends nothing, because the API refuses them with `trade_blocked` or `not_eligible`. A rank failure or a rule failure gets "Reassign with override".
  - Approve's 200 answer is a listing plus its report, as the API now returns.
- **Patterns carried over from VEIN-094:**
  - The decision and reassign mutations, their refusal and the success line live in the screen, not in the per-request part. So `already_decided` still shows when the reload finds the request gone (tested).
  - After success, focus moves to a `role=status` line. A second click while a decision is pending is ignored (tested).
  - "Approve with override" without the Rule Override permission uses `aria-disabled` with a hint (not the plan's `disabled`). The same goes for a reassignment that needs an override the person lacks, or one no override allows.
  - An override reason, or a reassign reason, that is missing or only spaces is asked for on the page without calling the API. Reasons are trimmed before sending.
  - The approvals screen waits for the session. The queue, units and shift types are only fetched for an approver, so a person who approves nothing triggers no queue, units or shift-types request.
- **Changes from the plan's wording:**
  - The override reason label is "Reason (needed to override)" rather than "Why you override the rule", because the same field also feeds Reject.
  - A vacancy's buttons name the requester ("Approve Dee") so its several requests can be told apart. Reject is offered only for a pending release.
  - Approve and Reject are only offered while the listing is waiting for a decision (pending release or open vacancy).
- **Narrower permission checks:**
  - The trade panel's reassign link checks `shift.reassign` at the shift's unit or a unit above it (new `holdsAt`), not at any unit.
  - The vacancy form lists only units where the person may post, and only shift types that apply at the chosen unit. Ranks are sorted by level; the lowest is the default and nothing is sent for it.
  - Query keys live in `tradeKeys` rather than a separate `decisionKeys`.
- **Additions:**
  - `RuleReport` takes an optional `theirs` flag (new `trade.theirCheck.*` texts). Without it, an approver would read "your rank is below…" about someone else's request.
  - The decision screen also shows the release's on-top amount and reason.
- **Tests:** written fresh from the plan's Step 1 and adjusted to the points above.
- All new strings are in both Thai and English. No packages were added, and globals.css and HomeScreen are untouched.

**Not done:**
- Nothing on the home screen links to `/approvals` yet. Plan Task 15 adds that link to the staff dashboard, which PR #7 is restyling, so I left HomeScreen alone. Until then, `/approvals` is reachable only by URL, and `/vacancies/new` only through `/approvals`.
- No QA test files were touched; there are none for this ticket yet.


## QA

### Round 1

**Verdict:** PASS

The full web suite passes (763 tests, none skipped, pending or todo), all six web checks exit 0, and the coverage check passes for all 8 ACs. I added 20 acceptance tests. All of them pass and none found a defect.

**Commands** (in src/web, then the coverage script from the repo root):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (52 files, 763 tests passed)
- `pnpm build` → exit 0; `/approvals`, `/approvals/decide`, `/shifts/reassign` and `/vacancies/new` are among the exported pages
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-095 --check --list-tests` → exit 0. This also ran `go test -json ./...` in src/server against Postgres at 127.0.0.1:55432, which was already up.

**Tests added:** 20 tests in /home/user/Vein/src/web/src/screens/Approvals.qa.test.tsx, commit `8f29f37`. No production code was touched and nothing was pushed.

| AC | Tests | Result |
|---|---|---|
| AC-32 | `AC-32/the default minimum rank is the track's lowest level, whatever order the ranks come in`; `AC-32/a person who may post nowhere is told so and offered no form`; plus the developer's 5 in Approvals.test.tsx | pass |
| AC-33 | `AC-33/a vacancy with one request reads in the singular and leads to its decision`; `AC-33/a person who may only post vacancies is told they approve nothing and is not asked for a queue`; plus the developer's 6 | pass |
| AC-36 | `AC-36/a listing already approved offers neither approval nor rejection`; `AC-36/an approval answered with the API's listing and report says who holds the shift`; plus the developer's 5 | pass |
| AC-37 | `AC-37/in a vacancy, a request at Override offers only approval with override, beside a plain approval of a passing one`; `AC-37/an override the API refuses for want of Rule Override says so`; plus the developer's 2 | pass |
| AC-38 | `AC-38/in a vacancy, a blocked request cannot be approved and shows why, while another can`; plus the developer's 3 | pass |
| AC-39 | `AC-39/a rejection reason stops at the API's 500 characters`; plus the developer's 2 | pass |
| AC-40 | 8 tests:<br>- every candidate is shown with their rule results before one is chosen<br>- a candidate with only warnings is reassigned without an override<br>- a reason is required even when every check passes, and stops at 500 characters<br>- an override the API refuses for want of Rule Override says so<br>- a shift with no one to choose from says so<br>- a reassign grant at another branch does not lead to reassigning this shift<br>- a reassign grant at the shift's own unit, its ID in capitals, leads to reassigning it<br>- a reassign grant at the organisation root covers the shift<br>Plus the developer's 7 in Approvals.test.tsx and 3 in TradePanel.test.tsx | pass |
| AC-55 | `AC-55/an override approval after the cutoff says the listing expired`; `AC-55/a listing found expired on opening offers no decision`; plus the developer's 2 | pass |

**Checked against the API contract** (src/server/internal/httpapi/openapi.json and the handlers behind it):
- **Request bodies:** what the screens send matches the contract.
  - Approve: `requestId`, `override` and `reason`, up to 500 characters.
  - Reject: `requestId` and an optional `reason`.
  - Reassign: `personId`, a required `reason` and `override`.
  - NewVacancy: `unitId` goes in the path. `minRankId` is left out for the default, which matches the server's `lowestRank`.
- **Responses:** the screens read Approvals, Decision, Candidates, Picked and PostedVacancy as the contract defines them.
- **Shift types:** the vacancy form offers a type only at its own unit or a unit below it. That is the same rule as the server's `tree.Contains` (`shift_type_not_here`).
- **Decision lists only live requests:** `trade.Review` leaves out declined ones, so the screen never offers Approve for a declined request.
- **Unoverridable reassignments:** the screen greys a candidate on an overlapping shift, or one out of reach, because the contract says no override fixes either.
- **Endpoints the screens read:** `/org`, `/units`, `/tracks` and `/shift-types` need no admin permission (`public` or `member` access), so an approver can load them.

**Missing link from the home screen:** this does not block the ticket. None of the ticket's 8 ACs asks for the home screen to lead to the approvals queue. That requirement is AC-18 ("if they hold Approver, the approvals queue"), which the plan gives to Task 15 and which is not in VEIN-095's AC table. Until Task 15 lands, `/approvals` is reachable only by typing the URL, and `/vacancies/new` only through `/approvals`.

**Blocking findings:** None.

**Regressions:** None. All 763 web tests pass, and the server tests the coverage script ran all report pass.

**Coverage check:** `Check: PASS`, with "Summary: pass 8 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0".

**Line coverage:** not measured. The web commands I was given do not produce line coverage. No Go code changed in this range, so I did not run `go vet` or `go test -race -cover` separately; the coverage script's `go test -json ./...` run passed.


## Feedback

### Round 1

QA verdict: PASS (8f29f37, 20 tests). The code review found 7 items: 1 blocks this ticket and 6 ride along. QA judged the missing home-screen link to `/approvals` outside this ticket: it is AC-18, which belongs to VEIN-096.

**Blocking**
1. Review 1: the decision page depends on the organisation query and never shows its error. If `GET /org` fails the page is blank with no message, and an unreadable time zone throws during render. Show the org error and require `isTimeZone(zone)` before rendering the body, as the reassign screen does. Test both.

**Ride along**
- Review 2: on the reassign screen each radio's label wraps the whole rule report, including its `<details>`. Keep only the name in the label and link the report with `aria-describedby`.
- Review 3: on a vacancy with several requests, name the requester in each reason field's label, and clear the "give a reason" alert as soon as the user types.
- Review 4: with a missing or malformed `id`, the reassign back link goes to another not-found page; link to the shift list instead. Add tests for a missing or malformed query id on the decide and reassign pages.
- Review 5: the vacancy form's missing-fields alert moves focus to the first empty field and marks the empty fields invalid.
- Review 6: the approvals queue waits for units and shift types before rendering rows, and keeps the "none" message tied to the queue alone.
- Review 7: `isResult` also checks that `detail`, `actual`, `limit` and `measure` are strings when present, without an `as` cast.


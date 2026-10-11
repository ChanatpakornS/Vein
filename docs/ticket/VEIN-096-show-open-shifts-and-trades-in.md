---
id: VEIN-096
title: Show open shifts and trades in the listing views
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 15)
acs: [AC-18, AC-19, AC-20, AC-25]
deferred: []
depends_on: [VEIN-095]
status: done
---

# VEIN-096 — Show open shifts and trades in the listing views

## Goal

Stage 2 of the listing views (D15). No layout is restyled (D18).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 15 of plan 8 | — |
| AC-19 | Task 15 of plan 8 | — |
| AC-20 | Task 15 of plan 8 | — |
| AC-25 | Task 15 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 15.

- **Vein list:** the tabs are Mine, Open for me and My unit's roster, in
  AC-20's order. Open for me lists the day's open shifts, each with the
  person's results, greyed when they cannot request it (AC-25), or "You
  have requested this shift". Every row shows a listing's on-top amount.
  VEIN-055's QA tests change with it: `?tab=open` is now a tab, and the
  tab list has three.
- **Calendar:** each day counts the open shifts the person can request,
  from one month's Open for me (AC-19).
- **Dashboard:** "Needs your action" (offered shifts with requests to
  pick), "Your trades" (other offered shifts and the person's requests),
  "Open shifts you can request" (the five soonest within six weeks), and,
  for an approver, a link to the approvals with how many wait (AC-18).
- **Notices:** each trade notice has its words and leads to its shift.
- The screen tests' `serve` answers the two new routes with nothing by
  default.

## Implementation

### Round 1

The open-shift and trade views are in place and committed. One QA test file still has to change: `VeinList.qa.test.tsx`. I left that edit uncommitted for you to apply, and until it lands two tests in that file fail on the committed tree. With the edit applied, every web check passes.

**Commits:** `f95b747` VEIN-096 feat: show open shifts and trades on the dashboard, calendar and vein list

**Files:**
- New: `/home/user/Vein/src/web/src/components/ApprovalsLink.tsx`, `/home/user/Vein/src/web/src/components/MyTrades.tsx`, `/home/user/Vein/src/web/src/components/OpenSoon.tsx`, `/home/user/Vein/src/web/src/screens/OpenForMe.test.tsx`
- Changed: `/home/user/Vein/src/web/src/api/notices.ts`, `/home/user/Vein/src/web/src/api/trades.ts`, `/home/user/Vein/src/web/src/api/veins.ts`, `/home/user/Vein/src/web/src/components/Notices.tsx`, `/home/user/Vein/src/web/src/components/VeinRow.tsx`, `/home/user/Vein/src/web/src/i18n/en.json`, `/home/user/Vein/src/web/src/i18n/th.json`, `/home/user/Vein/src/web/src/screens/CalendarScreen.tsx`, `/home/user/Vein/src/web/src/screens/HomeScreen.tsx`, `/home/user/Vein/src/web/src/screens/VeinListScreen.tsx`, `/home/user/Vein/src/web/src/test/session.ts`
- Not committed: `/home/user/Vein/src/web/src/screens/VeinList.qa.test.tsx`

**Checks:** all run this round in `src/web`, with the QA edit applied in the working tree:
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0, 54 files, 793 tests pass
- `pnpm build` → exit 0
- Without the QA edit, `pnpm vitest run` → 2 failures, both in `VeinList.qa.test.tsx`, as expected.
- No Go was touched, so I did not run the Go checks.

**Plan deviations:**
- **Rule results need names now.** `RuleReport` takes `names` (units, tracks, trackId) since VEIN-094. The Open for me rows load the tracks inside the open tab only, so existing vein-list tests that never serve `/tracks` still pass. The rows show a `role="status"` loading line until the tracks arrive.
- **People who don't trade.** The API now gives them an empty report and `canRequest: false`. Showing that report would read "✅ Every check passes", so the list shows results only when there are some. A shift the person can't request, with no blocking check to explain why, says "You cannot request this shift." (the existing `trade.cannotRequest` text). Both cases have tests.
- **Notice texts are nested.** The plan's flat keys like `"trade.requested"` would not work, because i18next splits keys on dots. They are nested as `notices.kinds.trade.*` and `notices.kinds.shift.*`.
- **Dashboard, kept small for PR #7.** Instead of building the approvals link inline in `HomeScreen`, I made a self-contained `ApprovalsLink` component. It waits for the session and asks nothing for a person without `trade.approve`. `HomeScreen` changes only by three imports, its header comment, and three mount lines after `NextWeek`. No restyle, and `globals.css` is untouched.
- **Your trades.** A request the holder has picked reads "The holder picked you; waiting for an approver.", not "You requested this shift.".
- **Small wording and structure changes:**
  - `MyTrades` shows one `role="status"` loading line, not one per section, so the existing dashboard loading tests still find a single "Loading…".
  - `useMyTrades` uses `gcTime: 0`.
  - The two query keys live under the existing `tradeKeys` rather than a separate `openKeys`.
  - The calendar label is built with a new `calendar.withOpen` key rather than string concatenation.
  - The Thai approvals link reads "รายการรออนุมัติ ({{count}} รายการ)", to match the existing title of the approvals screen.
- **Extra tests beyond the plan:**
  - the tab order
  - the on-top amount on the Mine tab
  - the non-trader case
  - a load error on Open for me
  - the Thai tab name and Thai approvals link
  - the calendar still showing the person's own shifts when open shifts fail to load
  - the empty states on the dashboard
  - the six-week date range on the dashboard
  - a trade notice whose shift is gone (no link)

**Feedback addressed:** n/a (round 1)

**Not done:**
- **The held QA change** in `VeinList.qa.test.tsx` is exactly the plan's diff. It is saved at `/tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein096_held.diff` and is still applied in the working tree. Three lines change:
  - line 91: `&tab=open` → `&tab=offers`, since `open` is now a real tab and the test is about an unknown tab falling back to Mine
  - line 98: `toHaveLength(2); // no Open for me in Stage 1` → `toHaveLength(3);`
  - the Thai tab list (around line 194) gains `'เปิดให้ฉัน',` between `'ของฉัน'` and `'ตารางเวรหน่วยของฉัน'`

  No other QA test needed changing; `Dashboard.qa.test.tsx` passes as it is.
- **Expected merge conflict with PR #7:** the three mount lines and three imports in `HomeScreen.tsx`.


### Round 2

I fixed both blocking items and all seven ride-along items and committed them in one commit. No QA test had to change, and every check below passes.

**Commits:** `1985218` VEIN-096 fix: guard dashboard sections, route picked notices to approvals

**Files:** all under `/home/user/Vein/src/web/src/`
- `components/MyTrades.tsx`, `components/OpenSoon.tsx`
- `components/ApprovalsLink.tsx`, `components/Notices.tsx`
- `api/notices.ts`, `api/trades.ts`
- `screens/CalendarScreen.tsx`
- `i18n/en.json`, `i18n/th.json`
- `screens/OpenForMe.test.tsx`

`HomeScreen.tsx` and `globals.css` are unchanged, and no QA file was edited.

**Checks:** all run this round in `src/web`
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0. The first run failed on a type error in my new test; I fixed it and reran.
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0: 55 files, 826 tests passed
- `pnpm build` → exit 0
- From the repo root, the `ac_coverage.py` command you gave (with `--ticket VEIN-096 --check`) → exit 0, `Check: PASS`: AC-18 has 92 tests, AC-19 55, AC-20 75, AC-25 76; all pass. Postgres was already up.

**Feedback addressed:**
- **Blocking 1 (review 1):** `MyTrades` now checks the `/my-trades` time zone with `isTimeZone`. If the browser cannot read it, both sections show the `roster.badZone` alert instead of crashing the dashboard. Test: "AC-18 says the time zone cannot be read when the trades come in one the browser cannot read". Before the fix it failed with a RangeError.
- **Blocking 2 (review 3):** no dashboard section is left as a bare heading any more.
  - `MyTrades`: both "Needs your action" and "Your trades" show their own loading, error or bad-zone line.
  - `OpenSoon`:
    - It says loading while the hospital is still loading.
    - It shows the error when the hospital fails to load, which is now part of its error.
    - It shows `roster.badZone` when the hospital's zone, or the zone in the `/open-shifts` answer, cannot be read. That second case was an unguarded crash of the same kind.
  - Tests (failing before the fix):
    - loading in each trades section
    - `/my-trades` failing, with an alert in each section
    - open shifts loading while the hospital is on its way
    - an unreadable hospital zone in the open-shifts section
    - an unreadable zone in the `/open-shifts` answer
- **Review 2:** a notice kind the app does not know shows `notices.other` instead of a raw key. Tested.
- **Review 4:** `/open-shifts`, `/my-trades` and `/approvals` now stay fresh for 30 seconds. Trade actions still reload them at once.
- **Review 5:** when `/approvals` fails, the link stays and an alert beside it says the count could not be loaded. New key `home.approvalsUnknown`: "The number of trades waiting could not be loaded." / "โหลดจำนวนรายการที่รออนุมัติไม่ได้". Tested in both languages.
- **Review 6:** on the calendar, an open-shifts error no longer hides the loading line for the person's own shifts. Tested.
- **Review 7:** for a person who holds `trade.approve`, a `trade.picked` notice leads to `/approvals`, with the link text "Open the approvals" / "เปิดรายการรออนุมัติ" (new key `notices.openApprovals`). Anyone else still goes to the shift. Tested for an approver in English and Thai, and for a non-approver.
- **Review 8:** the notice text is now in its own `<span id>`, and each notice link points to it with `aria-describedby`. Tested.
- **Review 9:** new tests check that after a request the dashboard and the calendar reload. On the dashboard, the open shift leaves the soonest list and "You requested this shift." appears under "Your trades". On the calendar, the "+1 open" count on that day disappears. The other gaps are covered by the tests above.

**Plan deviations:**
- `noticeLink(n, approver = false)` now takes an `approver` flag. `notices.ts` cannot import `holds` from `trades.ts`, because `trades.ts` already imports `notices.ts`. `notices.ts` also exports `approvalsPath`, which `ApprovalsLink` now uses.
- The approvals link now sits in a `<p>` together with its error note.
- The 30-second `staleTime` sits in the shared hooks, so it also applies to Open for me, the calendar and the approvals screen. Every trade action still reloads them.
- The error tests for `/my-trades` and `/approvals` use a 403. A 503 is retried by the app's query client, which only skips retries on 4xx.

**Not done:**
- I did not add a separate loop over all twelve notice kinds, because the QA test "Trade notices QA" in `OpenForMe.qa.test.tsx` already checks every kind's text in English and Thai.
- I did not measure how long a 42-day `/open-shifts` request takes on the server (review 4 asks for that); it needs a running API.

## QA

### Round 1

**Verdict:** PASS

The developer's work meets AC-18, AC-19, AC-20 and AC-25. All checks pass, no test is skipped, and the coverage check passes.

**The held edit to `VeinList.qa.test.tsx`:** it is correct. AC-20 names three tabs (Mine, Open for me, My unit's roster). `open` is now a real tab, so the unknown-tab case rightly moves to `&tab=offers`, which still falls back to Mine. The Thai tab list gains 'เปิดให้ฉัน'. All 13 tests in that file pass with it, so I committed only that file as `87e5fb0` "VEIN-096 test: the vein list has an Open for me tab".

**Commands** (in `src/web`, with both commits in place):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0: 55 files, 810 tests, all passed; 0 pending, 0 todo
- `pnpm build` → exit 0
- From the repo root: `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-096 --check --list-tests` → exit 0. Postgres was already up on 127.0.0.1:55432.

On the first run, lint, typecheck and build failed. The cause was three type and lint errors in my own new test file, not production code. I fixed them and the second run is clean.

**Tests added:** 17 tests in `/home/user/Vein/src/web/src/screens/OpenForMe.qa.test.tsx`, commit `5b33d61` "VEIN-096 test: acceptance tests for AC-18, AC-19, AC-20, AC-25". All pass. The names below are prefixed with their describe titles:
- AC-20 QA:
  - `AC-20/a vacancy row shows its type, times, unit, Vacancy and status, and no on-top when none is offered`
  - `AC-20/the unit roster tab shows a listing's on-top amount too`
  - `AC-20/choosing Open for me lists that day's open shifts, and the next day keeps the tab`
- AC-25 QA:
  - `AC-25/every failing check is shown with its limit and actual value, and the row is greyed` (rank, rest, and the holder's trade quota; a passing check is not listed)
  - `AC-25/a requestable shift with warnings is not greyed`
  - `AC-25/a shift the person has requested is greyed and says so`
- AC-19 QA:
  - `AC-19/a 31-day month asks for the whole month and counts only requestable shifts, by day` (blocked and already-requested shifts are not counted)
  - `AC-19/a day with the person's own shift and open shifts shows both`
  - `AC-19/February asks for its 28 days`
- AC-18 QA:
  - `AC-18/six weeks from today in the hospital's zone, not the browser's` (fake clock at 2026-10-31 18:30 UTC with the browser in New York; it asks for 2026-11-01 to 2026-12-12, and "All open shifts" links to `/shifts?date=2026-11-01&tab=open`)
  - `AC-18/the five soonest are the first five requestable, leaving out blocked and requested ones`
  - `AC-18/fewer than five requestable shows them all`
  - `AC-18/an approver at another unit is led to an empty queue, with none waiting`
  - `AC-18/a person who does not approve never asks for the approvals queue`
  - `AC-18/one request to pick reads in the singular`
- Trade notices QA, `en` and `th`: every trade and shift notice kind in the API's list has its own words and links to its shift.

| AC | Tests | Result |
|---|---|---|
| AC-18 | 6 `AC-18 QA` tests above, plus the developer's 7 in `OpenForMe.test.tsx` and the existing `Dashboard.qa.test.tsx` | pass (82 tests counted by the script) |
| AC-19 | 3 `AC-19 QA` tests above, plus the developer's 2 and the existing `Calendar.qa.test.tsx` | pass (52 tests) |
| AC-20 | 3 `AC-20 QA` tests above, `VeinList.qa.test.tsx` with the committed edit, plus the developer's 6 | pass (75 tests) |
| AC-25 | 3 `AC-25 QA` tests above, plus the developer's 2 | pass (76 tests) |

**Blocking findings:** None.

**Observation (not blocking):** AC-25 says "the Request button is disabled" in Open for me or the shift's page. The Open for me list has no Request button at all; requesting happens on the shift's page, which VEIN-095 covers. A shift that cannot be requested is greyed and its failing checks are listed. I take that as meeting the AC; the test checks that no Request button appears in the row.

**Regressions:** None.

**Coverage check:** `Check: PASS` (Summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage:** not measured; the web suite runs without `--coverage`, and no Go code was touched.

I did not push or change any production code. The working tree is clean apart from regenerated build and test output.


## Feedback

### Round 1

QA verdict: PASS (87e5fb0 commits the planned three-line edit to `VeinList.qa.test.tsx`; 5b33d61 adds 17 tests). The code review found 9 items: 2 block this ticket and 7 ride along.

**Blocking**
1. Review 1: `MyTrades` passes `/my-trades`' time zone to the rows without `isTimeZone`, so a zone the browser cannot read throws during render and takes the whole dashboard down. Guard it and show `roster.badZone` instead, as `NextWeek` and the vein rows do. Test it.
2. Review 3: some dashboard states show a heading with nothing under it. `OpenSoon` shows nothing while the org loads or when its zone is unreadable; "Your trades" has no loading or error line of its own. Show loading, the error or the bad-zone alert in each section. Test the failing `/my-trades` case.

**Ride along**
- Review 2: an unknown notice kind falls back to `notices.other` instead of showing a raw key. Test it.
- Review 4: give the dashboard's `/open-shifts`, `/my-trades` and `/approvals` queries a short `staleTime` so remounts and focus changes do not rerun the rules; actions still invalidate them.
- Review 5: when `/approvals` fails for an approver, say the count could not load beside the link.
- Review 6: on the calendar, an open-shifts error no longer hides the loading line of the person's own shifts.
- Review 7: for a person who holds `trade.approve`, a `trade.picked` notice leads to the approvals queue rather than the shift detail.
- Review 8: give each notice link an accessible description from its notice text, so several "Open the shift" links can be told apart.
- Review 9: add tests for a refresh after a trade action, `/approvals` failing, and the cases above.

### Round 2

Verified by the orchestrator at `1985218`. Both blocking items and the seven ride-along items are fixed, with tests, and QA's files are unchanged and pass.

- In src/web, `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` and `build` all exit 0
- `ac_coverage.py --ticket VEIN-096 --check`: Check: PASS
- No Go code changed

No blocking items remain. Recorded for the story review: the 42-day `/open-shifts` request on the dashboard has not been timed against a running API (AC-59 covers a month in the Go tests); `HomeScreen.tsx` gains three mounts that will need merging with the dashboard rebuild in PR #7.

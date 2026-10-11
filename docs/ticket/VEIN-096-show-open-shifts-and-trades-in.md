---
id: VEIN-096
title: Show open shifts and trades in the listing views
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 15)
acs: [AC-18, AC-19, AC-20, AC-25]
deferred: []
depends_on: [VEIN-095]
status: qa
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


## QA

Pending.

## Feedback

None yet.

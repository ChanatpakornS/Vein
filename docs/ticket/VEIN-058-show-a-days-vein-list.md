---
id: VEIN-058
title: Show a day's vein list
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 6)
acs: [AC-20, AC-11, AC-57]
deferred: []
depends_on: [VEIN-057]
status: done
---

# VEIN-058 — Show a day's vein list

## Goal

`/shifts?date=&tab=` has the tabs Mine and My unit's roster. Each row shows the badge, times, status, unit, and the holder or Vacancy.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-20 | See the plan, Task 6 | Open for me and on-top → Plan 8 |
| AC-11 | See the plan, Task 6 | — |
| AC-57 | See the plan, Task 6 | — |

## Design notes

- `useQueryParams` (`useSearchParams` with `router.replace`) is the one URL-state helper, and `useRosterParams` wraps it. `format.ts` gains `todayAt`, `addDays` and `formatLongDate`. `.claude/skills/typescript-standards/SKILL.md` drops nuqs (D10).
- Size M. The full steps and verified code are in the plan, Task 6.

## Implementation

### Round 1

**Commit:** `9c1d4a0` VEIN-058 feat: show a day's vein list

**Files:**
- New: `app/(member)/shifts/page.tsx`, `src/screens/VeinListScreen.tsx` and its test, `src/screens/useQueryParams.ts`, `src/components/VeinRow.tsx`.
- Changed:
  - `useRosterParams.ts` now wraps `useQueryParams`, with its tests unchanged;
  - `api/veins.ts` gains `useMyShifts` and `useUnitShifts` (`gcTime: 0`) and `dayLink`;
  - `i18n/format.ts` gains `isDate`, `todayAt`, `addDays` and `formatLongDate`, with their tests;
  - the i18n files;
  - `VeinDetailScreen.tsx` gains a link to the day's list;
  - `.claude/skills/typescript-standards/SKILL.md`: "through nuqs" becomes "through `useQueryParams`" (D10).

**Checks (developer):**
- gen:api, check:api, typecheck, lint, format:check and build pass.
- test:json reports 520 passed.
- The coverage check for VEIN-058 passes for AC-11, AC-20 and AC-57.

**Deviations:** `SKILL.md` got only the one-line replacement, not the plan's four-line rewrite.

### Round 2

**Commit:** `ac69173` VEIN-058 fix: say an unreadable org zone on the vein list, guard history dates

**Files:** `VeinListScreen.tsx`, `VeinDetailScreen.tsx` and their tests.

**B1:** with no `?date=` and an unreadable zone, the list now shows the `roster.badZone` alert, with the zone named, instead of a blank page. `loading` includes `org.isPending`. The new AC-57 test failed before the fix.

**Ride-along:** an unreadable history date now shows as it came. The new AC-21 test failed before the fix with a `RangeError`.

**Checks (developer):**
- typecheck, lint, format:check and build pass.
- test:json reports 535 passed.
- The coverage check for VEIN-058 passes.

## QA

### Round 1 — PASS

- **Web:** check:api, typecheck, lint and format:check pass. test:json reports 533 passed, 0 skipped.
- **Coverage:** the check for VEIN-058 reports PASS. AC-11 has 11 passing tests, AC-20 has 37 and AC-57 has 204.
- **New QA tests:** QA added 13 tests in `src/web/src/screens/VeinList.qa.test.tsx` (commit `78cfce8`):
  - **AC-20 URL:**
    - invalid dates and tabs fall back;
    - there are exactly two tabs;
    - the tab is kept across day moves;
    - the URL is replaced, not pushed;
    - the earliest day is enforced.
  - **AC-20 rows:** a traded shift and a vacancy are shown, each with its link; an unreadable unit roster gives an error; a night's detail links back to its start day.
  - **AC-11:** Thai text with Buddhist-era years.
  - **AC-57:** today is taken in a UTC+14 organisation zone while the browser is in New York, and a night crossing midnight is shown on its start day.
- **Chromium (59 of 59),** on a real build at 360px in th-TH, with the browser in New York and again in Kiritimati:
  - **Default day:** the list opens on Bangkok's today.
  - **Mine:** shows the member's own shift; her night from the day before is hidden.
  - **My unit's roster:** shows two mornings and a vacancy; another unit's shift and the night from the day before are hidden.
  - **Navigation:**
    - a row's detail and its link back work;
    - the day buttons move the date, and the next day shows a traded shift;
    - the tab moves into and out of the URL;
    - Back skips the day moves;
    - invalid values fall back;
    - a Draft month is empty.
  - **Layout and errors:** no horizontal scroll and no CSP or console errors.
  - **Roster screen after the `useQueryParams` refactor:** it keeps its month and unit in the URL without growing the history.
- **Notes (not blocking):**
  - At 360px the day buttons wrap to two lines; this belongs to AC-12.
  - An invalid `date` or `tab` stays in the URL until the next change.

### Round 2 — orchestrator verification

Run at `ac69173`:
- typecheck, lint, format:check → exit 0.
- test:json → 535 passed, 0 failed, 0 pending. QA's `VeinList.qa.test.tsx` and `VeinDetail.qa.test.tsx` pass unchanged.
- The coverage check for VEIN-058 → `Check: PASS` (pass 3 · fail 0 · skipped 0 · missing 0).

## Feedback

### Round 1

**Blocking:**
- **B1.** `VeinListScreen.tsx:28`: `/shifts` with no `?date=` and an organisation zone the browser cannot read renders a blank page with no message. `todayAt` returns `''`, so both queries are disabled and `roster.badZone` is never reached. Show `roster.badZone` in that case, and include `org.isPending` in `loading`.

**Ride-alongs for round 2:**
- `VeinDetailScreen.tsx:145`: guard `formatDate` with `isDate` and fall back to the raw value, because a malformed history date throws and blanks the screen.

**Non-blocking (left):**
1. `useQueryParams.ts:18`: the setter builds on the last render's query, so two calls in one tick lose one, and the hash is dropped. This is latent, because every caller makes one call.
2. `VeinListScreen.tsx:28`: an invalid `?date=` keeps the bad value in the URL.
3. The default day is not pinned, so a tab left open past midnight changes day on the next render.
4. `format.test.ts` has no DST-day test.

### Round 2

B1 is fixed and the ride-along is done, with no blocking items left. Round 1's non-blocking items 1 to 4 stay recorded for the story review.

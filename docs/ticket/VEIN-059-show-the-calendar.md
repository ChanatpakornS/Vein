---
id: VEIN-059
title: Show the calendar
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 7)
acs: [AC-19, AC-11, AC-57]
deferred: []
depends_on: [VEIN-058]
status: done
---

# VEIN-059 — Show the calendar

## Goal

`/calendar?month=` shows a month starting on Sunday, with each day's badges, and each day links to its vein list.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-19 | See the plan, Task 7 | Open-shift counts → Plan 8 |
| AC-11 | See the plan, Task 7 | — |
| AC-57 | See the plan, Task 7 | — |

## Design notes

- One `my-shifts` call per month. The default month is the current one in the organisation's zone. Today carries `aria-current`.
- Size M. The full steps and verified code are in the plan, Task 7.

## Implementation

### Round 1

**Commit:** `4768e5d` VEIN-059 feat: show the calendar

**Files:** `app/(member)/calendar/page.tsx`, `src/screens/CalendarScreen.tsx` and its test (all new), and a `calendar` section in the i18n files.

**Checks (developer):**
- gen:api (no change to the schema), check:api, typecheck, lint, format:check and build pass.
- test:json reports 542 passed.
- The coverage check for VEIN-059 passes for AC-11, AC-19 and AC-57.

**Deviations:** an unreadable zone is handled as VEIN-058's round 2 does.
- With no month in the URL, the screen shows the `roster.badZone` alert and makes no call.
- With a month in the URL, the grid shows with no day marked as today.
- `loading` includes `org.isPending`.
- Two AC-57 tests were added for these cases.


## QA

### Round 1 — PASS

- **Web:** check:api, typecheck, lint and format:check pass. test:json reports 574 passed, 0 skipped.
- **Coverage:** the check for VEIN-059 reports PASS. AC-11 has 17 passing tests, AC-19 has 34 and AC-57 has 220.
- **New QA tests:** QA added 32 tests in `src/web/src/screens/Calendar.qa.test.tsx` (commit `3808928`). They passed three runs in a row.
  - **AC-19 grid:** a Sunday-first grid for months starting on every weekday, Februaries of 4 and 5 weeks (including the 2028 and 2000 leap years), and months of 6 weeks.
  - **AC-19 contents:** every day's badges, with a night on its start day only, even across a month end; every day links to its list.
  - **AC-19 months:** month moves cross the year in both directions, with the URL replaced; there is no month outside the API's range; the month takes one my-shifts call.
  - **AC-57:** an invalid month falls back to the organisation's month; exactly one day is marked today; with the browser in Kiritimati or the zone set to Honolulu, the organisation's zone is used.
  - **AC-11:** a leap February in Thai with its Buddhist-era year.
- **Chromium (50 of 50),** on a real build at 360px in th-TH, with the browser in New York and again in Kiritimati:
  - only the hospital's today is marked;
  - the October grid starts on Sunday, with the right badges, and nights stay on their start day;
  - nothing from other people, other units or the Draft November appears;
  - one call per month;
  - month moves update the URL and the พ.ศ. heading without growing the history;
  - invalid months fall back;
  - a day link opens its list;
  - no horizontal scroll and no console or CSP errors.
- **Note:** an invalid `?month=` stays in the URL.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `CalendarScreen.test.tsx:75`: the developer's tests covered only a 5-week month. QA covered 4 and 6 weeks.
2. `CalendarScreen.tsx:124`: today is marked by a light background colour alone, which fails WCAG 1.4.1 and 1.4.11 for sighted users. Add a ring or a bold number. Worth raising for AC-12 in VEIN-063.
3. `:119`: the day link's `aria-label` replaces its visible text (WCAG 2.5.3).
4. `:89`: the loading text has no `role="status"`.
5. `:37`: "today" is not refreshed at midnight while the tab stays open.
6. `:113/:130`: the shift-type lookup runs twice, so the badge and the label could disagree for an unknown type.
7. `:150`: `weekdays()` builds an `Intl` formatter on every render, and its Sunday anchor is fragile.


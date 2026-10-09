---
id: VEIN-060
title: List the next seven days on the dashboard
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 8)
acs: [AC-18]
deferred: []
depends_on: [VEIN-059]
status: done
---

# VEIN-060 — List the next seven days on the dashboard

## Goal

The home screen lists the person's shifts from today to today + 6 in the organisation's zone, with a link to the calendar.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | See the plan, Task 8 | Trades, actions, open shifts and approvals → Plan 8 |

## Design notes

- Adds the `NextWeek` component. The `serve()` test helper answers the new endpoints by default.
- Size S. The full steps and verified code are in the plan, Task 8.

## Implementation

### Round 1

**Commit:** `d621b91` VEIN-060 feat: list the next seven days on the dashboard

**Files:**
- New: `src/components/NextWeek.tsx` and `src/screens/Dashboard.test.tsx`.
- Changed:
  - `HomeScreen.tsx` places `<NextWeek />` under the welcome;
  - `test/session.ts`: `serve()` answers my-shifts, units and shift-types with empty replies;
  - the i18n files.

**Checks (developer):**
- gen:api, check:api, typecheck, lint, format:check and build pass.
- test:json reports 578 passed, including the HomeScreen and Notices tests and QA's tests.
- The coverage check for VEIN-060 passes, with 23 AC-18 tests.

**Deviations:**
- An unreadable zone shows `roster.badZone` with the calendar link, and makes no request. This matches VEIN-058 and VEIN-059, and an AC-18 test was added for it.
- The section shows its own loading text.
- The test helper's `open()` takes `(shifts, replies?)`.


## QA

### Round 1 — PASS

- **Web:** check:api, typecheck, lint and format:check pass. test:json reports 587 passed, 0 skipped.
- **Coverage:** the check for VEIN-060 reports PASS, with 32 passing AC-18 tests.
- **New QA tests:** QA added 9 tests in `src/web/src/screens/Dashboard.qa.test.tsx` (commit `7dca70c`):
  - day 0 and day 6 are in, while day 7 and a night that started yesterday are out;
  - today is taken in Bangkok at 23:59:59 and at midnight, with the browser in New York, and with the browser a day ahead in Kiritimati;
  - the window crosses a month, and a year with Buddhist-era dates;
  - the empty state, in English and Thai;
  - each row links to its detail, and the section links to the calendar.
- **Chromium,** on a real build at 360px in th-TH, with the browser in New York while the hospital was already on the next day:
  - with the real clock the list shows exactly the hospital's 7 days, from one request;
  - with the clock fixed, the list crosses a month correctly and shows the empty state;
  - the calendar link and a row's link to its detail work;
  - the notices still list, mark read and link;
  - no horizontal scroll and no console or CSP errors.
- **Note:** the window itself is filtered by the server (`HeldBy`). No Go unit test leaves out a night that ends inside the range, but the browser run against the real server shows it works.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `NextWeek.tsx:21-31`: a failed load of the organisation leaves this section with no message of its own. The frame already reports it (`Frame.tsx:22-23`, `org.unavailable`). Adding `org.error` to the section's error chain is a one-line ride-along.
2. `Dashboard.test.tsx:41,61`: the fake time is hardcoded, while the expected dates come from the imported `month`.
3. `NextWeek.tsx:22`: `todayAt` runs on every render, and today is not refreshed at midnight.


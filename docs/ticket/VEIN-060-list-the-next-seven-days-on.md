---
id: VEIN-060
title: List the next seven days on the dashboard
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 8)
acs: [AC-18]
deferred: []
depends_on: [VEIN-059]
status: qa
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

Pending.

## Feedback

None yet.

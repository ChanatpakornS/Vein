---
id: VEIN-059
title: Show the calendar
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 7)
acs: [AC-19, AC-11, AC-57]
deferred: []
depends_on: [VEIN-058]
status: qa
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

Pending.

## Feedback

None yet.

---
id: VEIN-063
title: Check the staff screens on a 360 px phone
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 11)
acs: [AC-12, AC-11]
deferred: []
depends_on: [VEIN-062]
status: todo
---

# VEIN-063 — Check the staff screens on a 360 px phone

## Goal

Playwright shows that the dashboard, calendar, both list tabs and the detail fit 360 px with no sideways scrolling, and render Thai with พ.ศ. dates.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-12 | In a real browser at 360 px | — |
| AC-11 | In a real browser at 360 px | — |

## Design notes

- `e2e/export.ts` serves `out/` and mocks the API through `page.route`. Output goes to `test-results/e2e`, and the web README is updated. **Waits for the user's approval of `@playwright/test`** (plan open question 1).
- Size S. The full steps and verified code are in the plan, Task 11.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

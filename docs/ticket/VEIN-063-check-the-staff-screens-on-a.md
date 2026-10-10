---
id: VEIN-063
title: Check the staff screens on a 360 px phone
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 11)
acs: [AC-12, AC-11]
deferred: []
depends_on: [VEIN-062]
status: dev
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

### Blocked before round 1

This ticket needs `@playwright/test` 1.56.1 as a devDependency, a new package that only the user can approve (plan open question 1; `docs/raw/2026-10-09-plan-5-open-questions-defaults.md`, item 1). The user was asked on 2026-10-09 and **approved it on 2026-10-10**.

- **Approved:** run this ticket as planned.
- **Declined:** close this ticket as won't do. QA then checks the staff screens by hand at 360px, and AC-12 stays partial.


## QA

Pending.

## Feedback

None yet.

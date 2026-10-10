---
id: VEIN-063
title: Check the staff screens on a 360 px phone
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 11)
acs: [AC-12, AC-11]
deferred: []
depends_on: [VEIN-062]
status: qa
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

### Round 1

**Commit:** `8384f3c` VEIN-063 feat: check the staff screens on a 360 px phone

**Files:**
- New: `src/web/playwright.config.ts`, `e2e/export.ts` and `e2e/phone.spec.ts`.
- Changed: `package.json`, `pnpm-lock.yaml`, the web README, `VeinListScreen.tsx` and `CalendarScreen.tsx`.

**Package:** `@playwright/test` 1.56.1 is a devDependency, as the user approved. The lockfile adds `playwright` and `playwright-core` 1.56.1, plus the optional macOS `fsevents`, and `next` now lists `@playwright/test` as an optional peer. The tests use the pre-installed Chromium 1194 through `PLAYWRIGHT_BROWSERS_PATH`. `playwright install` was not run.

**Checks (developer):**
- typecheck, lint, format:check, build and check:api pass.
- test:json reports 597 passed.
- `pnpm test:e2e` reports 8 passed, and `vitest.json` survives the run.
- The coverage check for VEIN-063, with `vitest.json` and `playwright.json`, passes: AC-12 has 8 passing tests and AC-11 has 25.
- Widening the calendar to 600px made its check fail with a 256px overflow.

**Deviations:**
- **Three more AC-12 checks:**
  - the vein list's day buttons keep their labels on one line;
  - the calendar's month buttons keep their labels on one line;
  - the calendar marks today in bold.

  Each failed before the fixes below.
- **Screen fixes:**
  - the previous and next buttons get `shrink-0 whitespace-nowrap`, and the heading between them wraps instead;
  - the calendar's today gets `font-bold ring-2 ring-slate-800 ring-inset`, so it no longer relies on colour alone, which was VEIN-059's finding 2.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-063
title: Check the staff screens on a 360 px phone
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 11)
acs: [AC-12, AC-11]
deferred: []
depends_on: [VEIN-062]
status: done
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

### Round 2

**Commit:** `c9e4800` VEIN-063 fix: fit the day and month buttons at 320 px in English, and harden the e2e checks

**Files:** `VeinListScreen.tsx`, `CalendarScreen.tsx`, `e2e/export.ts` and `e2e/phone.spec.ts`.

**What changed:**
- **B1:** both navs are now a grid. On a phone the heading sits on the left and the two buttons stack on the right. From `sm` up they share one row. The DOM order and the accessible names are unchanged. A heading on its own line fails QA's check that the buttons stay clear of the heading. Eight new tests cover both screens at 320 and 360px in Thai and English, and three of them failed before the fix.
- **B2:** `serveExport` records unmocked API calls, and an afterEach in `phone.spec.ts` fails a test that made any. QA's spec makes none.
- **B3:** `settled()` waits for `document.fonts.ready` and then polls the overflow.
- **B4:** the checks now match exact mocked labels on the calendar, dashboard, both list tabs (including the vacancy) and the detail. The clock is fixed at 3 Nov 2026 in Bangkok.
- **Ride-along, path:** a path outside `out/` gets a 403.
- **Ride-along, errors:** only ENOENT counts as not found. A missing `out/index.html` fails with "run `pnpm build`".

**Checks (developer):**
- typecheck, lint, format:check and build pass.
- test:json reports 597 passed.
- test:e2e reports 42 passed, and the run with `--repeat-each=3` reports 126 passed.
- The coverage check for VEIN-063 passes.

## QA

### Round 1 — FAIL

- **Passing checks:**
  - typecheck, lint, format:check and build pass.
  - test:json reports 597 passed.
  - The Go suite passes.
- **Playwright:** `pnpm test:e2e` → 32 passed, 4 failed. The same 4 fail on every repeat (`--repeat-each=3`).
- **Coverage:** the check fails for the ticket (AC-12 and AC-11) and for the plan, where AC-11 fails through those same 4 tests.
- **New QA tests:** QA added 36 tests in `src/web/e2e/qa.spec.ts` (commit `d3907c3`), 18 each at 320 and 360px.
  - **Data:** long Thai and Latin unit, rank, person and hospital names, and a shift on every day.
  - **Fit:** nothing past the screen edge and no inner box scrolling sideways.
  - **Language and dates:** `lang="th"` and พ.ศ. dates, with no Gregorian year anywhere.
  - **Buttons:** the nav buttons are whole, on one line, at least 24px, and they work.
  - **Today:** bold and ringed, not colour alone.
  - **English:** each screen also checked in English.
- **Blocking:**
  1. **English calendar at 360px:** "Next month" spans 256–370px, so the page scrolls sideways by 10px. The cause is this ticket's `shrink-0 whitespace-nowrap` on the nav buttons: both labels plus the heading need about 354px, against 328px of content width. The same tests pass at the base commit `63f6340`.
  2. **English at 320px:** the calendar overflows by 50px, and the vein list's "Next day", on both tabs, spans 236–329px.
- **Weak spots in the developer's checks** (QA's spec covers them):
  - `overflow()` reads only the document's `scrollWidth`, so an inner box that scrolls sideways passes;
  - the today test checks only bold;
  - the dashboard test checks no date;
  - the unit-tab test checks neither the selected tab nor the vacancy.
- **Checks that held:** each check can fail, as shown in scratch worktrees. `vitest.json` survives the e2e run. The lockfile adds only the approved packages.

### Round 2 — orchestrator verification

Run at `c9e4800`, with `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers`:
- typecheck, lint, format:check → exit 0.
- test:json → exit 0.
- build → exit 0.
- `pnpm test:e2e` → 42 passed, including QA's 36 in `qa.spec.ts` at 320 and 360px, in Thai and English.
- `test-results` keeps `vitest.json`.
- The coverage check for VEIN-063, with `vitest.json` and `playwright.json` → `Check: PASS`.

## Feedback

### Round 1

**Blocking:**
- **B1 (QA):** with `shrink-0 whitespace-nowrap`, the nav buttons overflow in English: the calendar at 360px, and the calendar and both vein-list tabs at 320px. The nav must fit at 320px and 360px in both languages, with each label whole on one line.
- **B2:** `e2e/export.ts:37`: an unmocked API call answers 599 but fails no test, so a check can pass on an error state. Record the misses and assert there are none after each test.
- **B3:** `phone.spec.ts:149/:176`: overflow is read once, right after the first text shows, before fonts and layout settle. Wait for `document.fonts.ready` and poll.
- **B4:** `phone.spec.ts:137`: the calendar's check text is the single character `ด`, which a weekday label can match. Use an exact mocked label, and on the dashboard and detail assert that the mocked data rendered.

**Ride-alongs:**
- `export.ts:44`: resolve the path and keep it under `out/`, because `%2f` escapes after URL normalisation.
- `export.ts:50`: narrow the bare catch to ENOENT, and say "run pnpm build" when `out/` is missing.

**Non-blocking (left):**
- `export.ts:8`: the MIME table lacks `.map`, `.png`, `.webp`, `.woff` and `.webmanifest`.
- `phone.spec.ts:154`: `lines()` compares rect tops, which is fragile with Thai marks.
- `phone.spec.ts:173`: use `nth(i)` rather than the snapshot from `buttons.all()`.
- The developer's `overflow()` misses inner boxes that scroll sideways. QA covers it.

### Round 2

B1 to B4 and both ride-alongs are fixed, with no blocking items left. Still non-blocking and recorded for the story review:
- the MIME table in `export.ts` lacks `.map`, `.png`, `.webp`, `.woff` and `.webmanifest`;
- `lines()` compares rect tops;
- `qa.spec.ts` has no afterEach for missed calls;
- the hospital name in the header is cut off with an ellipsis on narrow screens;
- running `pnpm test:e2e` before `pnpm build` now fails with a clear message.

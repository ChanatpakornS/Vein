---
id: VEIN-057
title: Open a shift's detail in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 5)
acs: [AC-21, AC-11, AC-57]
deferred: []
depends_on: [VEIN-056]
status: done
---

# VEIN-057 — Open a shift's detail in the browser

## Goal

`/shifts/detail?id=` shows everything AC-21 lists for Stage 1, in Thai with Buddhist-era dates and the hospital's time zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | See the plan, Task 5 | On-top → Plan 8 |
| AC-11 | See the plan, Task 5 | — |
| AC-57 | See the plan, Task 5 | — |

## Design notes

- Adds `api/veins.ts`, `ShiftBadge` (an SVG fill, because the CSP forbids inline styles) and `ShiftTimes`. `NextDay` moves out of `RosterScreen`. The detail query keeps nothing after the screen closes (`gcTime: 0`).
- Size M. The full steps and verified code are in the plan, Task 5.

## Implementation

### Round 1

**Commit:** `540a457` VEIN-057 feat: open a shift's detail in the browser

**Files:**
- New: `app/(member)/shifts/detail/page.tsx`, `src/api/veins.ts`, `src/components/NextDay.tsx`, `ShiftBadge.tsx`, `ShiftTimes.tsx`, `src/screens/VeinDetailScreen.tsx` and its test, `src/test/veins.ts`.
- Changed: the i18n files gain a `vein` block, and `RosterScreen.tsx` now imports `NextDay`.

**Checks (developer):**
- gen:api, check:api, typecheck, lint, format:check and build pass.
- test:json reports 493 passed.
- The coverage check for VEIN-057 passes: AC-11 has 3 passing tests, AC-21 has 36 and AC-57 has 191.

**How the web rules are met:**
- The badge colour is an SVG fill, with no inline styles.
- The detail query uses `gcTime: 0` and runs only for an id that looks valid.
- The id is read with `useSearchParams` inside Suspense.

**Deviations:** none.


## QA

### Round 1 — PASS

- **Web:** check:api, typecheck, lint and format:check pass. test:json reports 511 passed, 0 skipped.
- **Coverage:** the check for VEIN-057 reports PASS. AC-11 has 5 passing tests, AC-21 has 46 and AC-57 has 197.
- **New QA tests:** QA added 18 tests in `src/web/src/screens/VeinDetail.qa.test.tsx` (commit `0becbc8`):
  - **AC-21:**
    - every Stage 1 fact is shown in Thai;
    - a traded shift shows as traded;
    - the badge colour is an SVG fill, with no `style` attribute anywhere;
    - an unknown type shows as `?`;
    - the history names who acted;
    - a missing id and a 404 show no facts;
    - a 500 is not reported as not found.
  - **AC-11:** Thai shows Buddhist-era years in the history, and English shows Gregorian years.
  - **AC-57:** with the browser in Auckland or Los Angeles, the screen keeps Bangkok dates and times, including a night with the next-day mark and a 23:30 history event. It uses the zone the API gives, and reports a zone it can't read.
- **Chromium,** on a real build served by vein-api, at 360px in th-TH, with the browser in New York and again in Auckland:
  - Bangkok times are shown, including a night of 20:00–08:00 marked "(วันถัดไป)", with พ.ศ. dates;
  - the unit path, the badge colour, and a named history with a holder change and the publishing;
  - a vacancy;
  - a Draft (for a member), an unknown id and a malformed id all show not found;
  - the manager sees the Draft;
  - there is no horizontal scroll and no console or CSP errors.
- **Note:** a 5xx is retried three times by the app-wide policy, so its error shows after about 7 seconds.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `veins.ts:51`: `veinLink` is not used yet, so nothing links to the screen. This is by design: VEIN-058's list links to it. `veinKeys.all` is unused.
2. `VeinDetailScreen.tsx:26`: a bad id still fetches the units, tracks and shift types, and the test "asks for nothing" checks only the shift request.
3. `VeinDetailScreen.tsx:88/140`: a change field the app doesn't know has no fallback. `valueOf` has no default, and the text would show the raw key. Plan 8 may add fields.
4. `VeinDetailScreen.test.tsx:56`: the history list is found by DOM order. Give it an accessible name.
5. The developer's tests have no `gcTime: 0` case. QA covered the 500 case.
6. `VeinDetailScreen.tsx:84`: the list uses `key={i}`, which is harmless for a read-only list.


---
id: VEIN-058
title: Show a day's vein list
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 6)
acs: [AC-20, AC-11, AC-57]
deferred: []
depends_on: [VEIN-057]
status: qa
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


## QA

Pending.

## Feedback

None yet.

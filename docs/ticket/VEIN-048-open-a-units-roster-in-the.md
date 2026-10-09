---
id: VEIN-048
title: Open a unit's roster in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 7)
acs: [AC-57, AC-14]
deferred: [AC-14]
depends_on: [VEIN-047]
status: feedback
---

# VEIN-048 — Open a unit's roster in the browser

## Goal

A member opens /roster, picks a unit and a month, and sees the roster in the organisation's zone with Buddhist-era years, whatever the browser's zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-57 | Finished: times in the organisation's zone in the browser | — |
| AC-14 | Members see published rosters (in part) | VEIN-051 |

## Design notes

- The session gains `units`; unit and month in the URL (nuqs only if the product owner approves the new dependency, otherwise `useSearchParams`).
- New `format.ts`, `api/roster.ts`, `RosterScreen`; Frame wide mode; home links to the roster.
- Current month in the organisation's zone; queries `gcTime: 0` (staff names).
- The grid scrolls in its own region so the page fits 360 px.
- Full steps and verified code: the plan, Task 7.

## Implementation

### Round 1

- **Commits:** `87a7aa5` VEIN-048 feat: open a unit's roster in the browser
- **Files:** server `internal/httpapi/routes.go` (session `units`, home first), `openapi.json`, `rosters_test.go`; web `app/(member)/roster/page.tsx`, `src/api/roster.ts`, `src/screens/useRosterParams.ts`, `RosterScreen.tsx`, `RosterScreen.test.tsx`, `src/i18n/format.ts`, `format.test.ts`, `components/Frame.tsx`, `HomeScreen.tsx`, `HomeScreen.test.tsx`, `en.json`, `th.json`, `src/test/navigation.ts`, `session.ts`, `roster.ts`, `zone.ts`, `src/api/schema.ts` (regenerated)
- **Checks:** server `gofmt`, `vet`, `go test -race -count=1 ./...` exit 0; web `gen:api`, `check:api`, `typecheck`, `lint`, `format:check`, `test:json` (308 tests), `build` (`/roster` exported) exit 0; coverage `--ticket VEIN-048 --check` PASS (AC-14, AC-57).
- **Plan deviations:** no nuqs (not approved): unit and month live in the URL through `useRosterParams` on `useSearchParams` and `router.replace`, inside `<Suspense>`; the plan's nuqs steps are skipped. The test stand-in for next/navigation re-renders on query-only moves. Fixture times carry the organisation's offset. The session's `units` uses `Person.UnitIDs()`. A `roster.noUnit` text for a person with no units. AC-57 tests run the browser in America/New_York; Buddhist-era years checked; the default month fakes only `Date`. `AdminPage`, `useFocusOnOpen`, `useLoadedSession` not used (reasons in the developer's output).
- **Not done:** the 360 px fit is not measured (jsdom has no layout); intermittent act() warnings from the unchanged PeopleScreen tests.

## QA

### Round 1 — PASS

- **Commands:** server `gofmt`, `vet`, `go test -race -count=1 -cover ./...` exit 0; web `typecheck`, `lint`, `format:check`, `test:json` (317 passed, 0 skipped) exit 0; roster, format and home tests rerun 3 times, 33/33; coverage `--ticket VEIN-048 --check` PASS (AC-14 183, AC-57 181); Chromium run on a built export ALL PASS.
- **Tests added:** commit `bc4a0e4`, `src/web/src/screens/Roster.qa.test.tsx` (AC-57 with the browser in Pacific/Auckland and America/New_York: the hospital's month, published date, times in English, a night across the month end, December to January in Buddhist-era years; AC-14: a manager's Draft, no roster yet, a member with no shifts, a wrong month in the URL).
- **Browser:** at 360 px no page overflow, the grid scrolls in its own region; 1280 px clean; times and Buddhist-era dates match the API's `+07:00`; unit and month survive reload and Back, month changes replace; members see published only, managers the Draft; 0 CSP errors (a favicon 404).

| AC | Tests | Result |
|---|---|---|
| AC-57 | `format.test.ts`, `RosterScreen.test.tsx` AC-57, `Roster.qa.test.tsx` AC-57, browser run | pass |
| AC-14 (part) | `TestAC14ADraftIsShownOnlyToRosterManagers`, `TestAC14TheSessionNamesThePersonsUnits`, `RosterScreen.test.tsx` AC-14, `Roster.qa.test.tsx` AC-14, browser run | pass |

- **Notes:** act() warnings from other screens' tests; `/roster` without a query writes the defaults to the URL only on the first change.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `RosterScreen.tsx:38`: the URL's unit is used unchecked, so an old or hand-edited link answers a 403/404 banner while the unit select shows another unit; accept it only when it is among the visible units, and query nothing until the units have loaded. (review)
  2. `RosterScreen.tsx:87`: errors from the organisation and session queries are not shown, and nothing shows while the organisation loads; include them and show loading. (review)
  3. `routes.go:137`: the session's `units` is not home-first when there is no home unit, and repeats the home unit when it is also secondary; skip duplicates and document the order. (review)
- **Non-blocking** (ride along): `monthAt` from `formatToParts`, and a bad zone does not blank the page; codes wait for the shift types instead of showing `?`; an overnight shift's end shows it is the next day; month buttons stop at the 2000–2099 bounds; an `sr-only` caption with the unit and month, and a Suspense fallback. Left: grouping cells with a map (measure first); the navigation stand-in's trailing slash.

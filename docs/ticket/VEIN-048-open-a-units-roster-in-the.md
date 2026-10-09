---
id: VEIN-048
title: Open a unit's roster in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 7)
acs: [AC-57, AC-14]
deferred: [AC-14]
depends_on: [VEIN-047]
status: qa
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

Pending.

## Feedback

None yet.

---
id: VEIN-149
title: Page and search the People list
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 5)
acs: [AC-73]
deferred: [AC-73]
depends_on: [VEIN-148]
status: qa
---

# VEIN-149 — Page and search the People list

## Goal

The People list is paged and searched on the server, and the app's People screen and the Roles person picker use it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-73 | People are paged and searched on the server and in the app | VEIN-150 (role assignments) |

## Design notes

- `people.Page(ctx, tx, PageQuery{HomeUnits, Search, After, Limit})` reads `limit+1` by `(staff_id, id)`; `listPeople` answers `{"people": [...], "next"}` (`?limit=` 1–100, default 50; `?after=`; `?q=`).
- `unitsAllowing` (new in `pages.go`) limits to units where the caller has `people.manage`.
- Existing readers of `GET /people` change: three httpapi tests and nine `cmd/vein-api` journeys. Plan 4's journeys must adopt this shape.
- Web: infinite `usePeople(search)`, search form and "Show more"; Roles' picker becomes a 300 ms debounced find box (`lib/useDebounced.ts`). Full steps: the plan, Task 5.

## Implementation

### Round 1 — 2026-10-19

Commit `54ae6aa` VEIN-149 feat(people): page and search the People list. Base `fa3fd56`.

- Server: `people.Page` / `PageQuery`; `GET /people` answers `{"people": [...], "next"}` with `?limit=`, `?after=`, `?q=` (name or staff ID); `unitsAllowing` in `pages.go`; OpenAPI; README API rule 8 names `call.unitsAllowing` again.
- Web: infinite `usePeople(search)`; People screen search form and "Show more"; Roles person picker is a find box debounced by 300 ms (`lib/useDebounced.ts`); i18n en/th; `schema.ts` regenerated.
- Tests: `TestAC73PeopleComeAPageAtATimeAndAreSearched`, `TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI`, AC-73 blocks in `PeopleScreen.test.tsx` and `RolesScreen.test.tsx`.
- Readers of `GET /people` updated as the plan prescribes, including QA files: `listing_journey_qa_acceptance_test.go`, `notify_journey_qa_test.go`, `roster_journey_qa_acceptance_test.go`, `trade_journey_qa_acceptance_test.go`, `pdpa_qa_acceptance_test.go`, `vein033_acceptance_test.go`, `People.qa.test.tsx`, `PersonData.acceptance.test.tsx`, `Roles.qa.test.tsx`. `e2e/phone.spec.ts` updated (type-checked and linted only; Playwright not run).
- Red first; gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (1,599) pass.
- Deviation: `pages.go`'s `unitsAllowing` added by hand (context changed in VEIN-148 round 2). `people.List` stays (still used by reassignment and roster import).

## QA

## Feedback

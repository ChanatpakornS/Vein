---
id: VEIN-149
title: Page and search the People list
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 5)
acs: [AC-73]
deferred: [AC-73]
depends_on: [VEIN-148]
status: done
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

### Round 2 — 2026-10-19

Commit `4c6245d` VEIN-149 fix: keep the role picker's find box and choice honest, refuse bad search text. Each new test failed on the round 1 code first.

- Feedback 1: the Roles find box sits outside the assign form; Enter gives no role.
- Feedback 2: the picker combines all loaded pages, keeps active people, and fetches on while none are active and a page follows (stops on error); API unchanged.
- Feedback 3: the find box stays mounted while a search loads or fails.
- Feedback 4: once a search is answered, a chosen person it no longer lists is cleared.
- Feedback 5: while a new search loads, People keeps the old rows, marks the table `aria-busy`, and hides "Show more" and the no-match text (the Roles picker does the same).
- Feedback 6: `q` is trimmed; a `q` or cursor staff ID with a NUL byte or invalid UTF-8 is a 400 (`isText`).
- gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (1,614) pass.

### Round 3 — 2026-10-19

Commit `ddbb36b` VEIN-149 fix: read on through every page with no active person, and do not take a failed page for an answer. Each new test failed first.

- Stall cause: mocked (and fast real) pages resolve before a render with `isFetchingNextPage` true, so the effect's dependencies never changed after page 2. The effect now keys on the last page's cursor and `isFetching`, fetching while `next` exists and nothing is in flight; an error stops it.
- `answered` requires `!people.isError`; `nobody` depends on `answered`. A failed page keeps the find box and shows the error.
- Ride-alongs: a chosen person is cleared only on an answered search; People shows the loading line when a new search loads over an empty list.
- Tests: "reads on through page after page with no active person until one appears", "a page that fails while reading on is no answer…", "keeps the chosen person while a search fails", "says it is loading while a new search loads over an empty list".
- Web format:check, lint, typecheck, check:api, vitest (1,624, including `RolesPicker.qa` 6/6) pass. No server change.

## QA

### Round 3 — 2026-10-19

**Verdict: PASS.** Both round 2 failures are fixed. Commit `ab35d42` added `RolesReadOn.qa.test.tsx` (6 tests: slow pages read once each and stop at the active person; 25 pages read once each then no-match; a search changed mid read-on; unmount mid read-on; a slow failing page stops the read-on and keeps the find box; with no search, all pages then "import people"). 71 AC-73 tests pass. Go suite 10,525 pass, 0 fail, 0 skip; web format, lint, typecheck, check:api pass; vitest 1,630 pass. Playwright not run.

Coverage (`--ticket VEIN-149 --check` with vitest results): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

Note for future tests: one long `act(async () => sleep)` holds React's re-render and effects until it ends; wait in short steps or with `findBy*`/`waitFor`.

### Round 2 — 2026-10-19

**Verdict: FAIL.** Commit `4d2c5b1` added `RolesPicker.qa.test.tsx` (6 tests) and a round 2 subtest of `TestAC73QAThePeopleListOverTheAPI` (bad text is a 400 for every caller, `q` trimmed). Go suite 10,525 pass; web format, lint, typecheck, check:api pass; vitest 1,618 pass, 2 fail:
- `AC-73/reads on through a search past pages with none active, then gives the role end to end`: with pages [inactive] → [inactive] → [active], the picker fetches only the second page and then shows "Loading…" forever (requests `[null, "c1"]`).
- `AC-73/a page that fails while reading on keeps the find box and does not say to import people`: when page 1 has no active person and the next page fails, `answered`/`nobody` treat the error as a complete answer, hide the find box and say "Import people first".

Items 1, 3 (on a first-page error), 4, 5 and 6 are verified fixed. Coverage (`--ticket VEIN-149 --check`): `Summary: pass 0 · partial 0 · untracked 0 · deferred 0 · fail 1 · skipped 0 · missing 0 · not started 0`, Check: FAIL.

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `55be2db` added `TestAC73QAPageBoundaries` (11 subtests, people), `TestAC73QAThePeopleListOverTheAPI` (11 subtests, httpapi: a ward manager does not see a sibling ward's people, 400s for bad limits and cursors, `%`, `_` and Thai matched literally, an erased person's old name and staff ID no longer find them), `PeopleSearch.qa.test.tsx` (5) and `RolesFind.qa.test.tsx` (4). 46 AC-73 tests pass. Go suite 10,522 pass, 0 fail, 0 skip; web format, lint, typecheck, check:api pass; vitest 1,608 pass. Playwright not run. The earlier tests edited for the new shape keep every assertion.

Coverage (`--ticket VEIN-149 --check` with vitest results): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS (AC-73 row: VEIN-149 (deferred), VEIN-150).

Notes: the test database orders punctuation in staff IDs by its collation, not bytes (the README calls `vein_test` C); paging is still correct because order and cursor use the same collation.

## Feedback

### Round 3 — 2026-10-19 (PASS)

Reviewed: `ddbb36b` (code-improver) and QA round 3. The read-on fetches once per cursor, stops when an active person appears, at the last page or on an error, does nothing after unmount and never fetches for an old search; a failed page keeps the find box with no "Import people first"; a role can only go to a person the current list shows; the People loading line is right.

**Blocking from the review:** none. One error-handling finding was judged non-blocking: after a read-on page fails, the picker shows the error but offers no retry; the user can change the search to try again.

**Non-blocking (for the story review):**
1. `web/src/features/roles/RolesScreen.tsx:220` add "Try again" next to a failed read-on page.
2. `RolesScreen.tsx:228` under React Strict Mode in development the effect can fetch one cursor twice; `fetchNextPage({ cancelRefetch: false })` avoids it.
3. `RolesScreen.tsx:220` the read-on has no cap: an organisation with many inactive people is read page after page; filtering active people on the server would remove the loop.
4. `web/src/features/people/PeopleScreen.tsx:50` an open person panel closes silently when a search drops the person and reopens when widened.
5. Still open from round 2: the picker is not marked busy, no hint when more than a page matches; from round 1: items 7–9.

Result: done in round 3. AC-73 People part pass; role assignments are VEIN-150.

### Round 2 — 2026-10-19

Reviewed: `4c6245d` (code-improver) and QA round 2. All six fixes are sound: the read-on effect ends (each fetch advances the cursor), cannot fire twice, stops on error and does nothing after unmount; the render-time clear converges in one render; the find box is labelled and outside the form; trimming precedes validation and `isText` covers what Postgres refuses in `text`.

**Blocking from the review:** none. One low correctness finding was judged non-blocking: the clear of a chosen person also fires on a failed search and while reading on past a page with no active person, so the choice can be dropped early. That fails safe (the user chooses again).

**Non-blocking (for the story review):**
1. `web/src/features/people/PeopleScreen.tsx:67` when the old list was empty and a new search loads, nothing on screen (or for screen readers) shows a search is running; show the loading line in that case.
2. `web/src/features/roles/RolesScreen.tsx:217` the picker hides its no-match text while loading but is not marked busy; the ticket's "does the same" overstates it.
3. `RolesScreen.tsx:218` the picker shows only the pages read so far (usually 50 people) with no hint that more match; add a "narrow your search" hint or "Show more".
4. `RolesScreen.tsx:233` gate the clear on an answered search (above).
5. Still open from round 1: items 7–9 (announcing results, search index and Unicode normal form, an erased person's anonymised name, refetching every cached search).

**Blocking from QA (for round 3):**
- The Roles picker's read-on stalls after one extra page: two pages in a row with no active person leave it on "Loading…" (`RolesScreen.tsx` ~220–226).
- A failed read-on page counts as an answer: the find box is hidden and "Import people first" shown (`answered`/`nobody` must not treat `isError` as complete).

### Round 1 — 2026-10-19

Reviewed: `54ae6aa` (code-improver) and QA round 1. Sound: the search uses `strpos(lower(..))`, so `%` and `_` are literal; the keyset `(staff_id, id)` matches the ORDER BY and stays valid across searches; `unitsAllowing` limits a unit manager to people homed in their units and an admin sees all; the search is part of the query key, so a slow old response cannot overwrite a newer search; `useDebounced` clears its timer.

**Blocking (for round 2):**
1. `web/src/features/roles/RolesScreen.tsx:263` the find box is inside the assign form, so Enter in it submits the form and assigns the role to the chosen person. Stop Enter submitting from the find box (or move it out of the form).
2. `RolesScreen.tsx:213` the picker filters active people from page 1 only; if page 1 has none active but later pages do, it says no one matches. Fetch on until active people appear, or filter active people on the server.
3. `web/src/features/roles/RolesScreen.tsx:243` when a new search errors, the whole form (find box included) unmounts and the user cannot change the search. Keep the find box mounted while the list loads or errors.
4. `RolesScreen.tsx:217` a chosen person hidden by a narrower search stays selected and reappears when widened; a role could be given to someone out of view. Clear the choice when the person leaves the list (or show the choice outside it).
5. `web/src/features/people/PeopleScreen.tsx:64`, `:136` with `reference.ts:62` while a new search loads, the old rows stay with the new search's wording ("No one matches '<new term>'" before it is searched) and "Show more" fetches under the new key. Treat `isPlaceholderData` as loading: hide the empty message and "Show more", mark the table busy.
6. `server/internal/httpapi/people.go:186`, `:192` a NUL byte or invalid UTF-8 in `q` or the cursor's staff ID reaches Postgres and likely answers 500. Refuse it as a 400. Ride along: trim `q` on the server.

**Non-blocking (for the story review):**
7. `PeopleScreen.tsx:196` and `RolesScreen.tsx:272` results and the no-match text are not announced (no `role="status"`); clearing the search box with its × does not reload the list.
8. `people/manage.go:104` the substring search cannot use an index (cost unmeasured; VEIN-151 times the People read). Thai names in a different Unicode normal form will not match. An erased person's anonymised name is still searchable while the UI shows "(erased)"; consider matching erased rows by staff ID only.
9. `web/src/features/people/api.ts:14` a change invalidates every cached search, refetching all loaded pages in sequence; consider `maxPages` or invalidating the active search only.


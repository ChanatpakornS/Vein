---
id: VEIN-038
title: Import and manage people in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 11)
acs: [AC-05]
deferred: []
depends_on: [VEIN-037]
status: done
---

# VEIN-038 — Import and manage people in the browser

## Goal

`/admin/people` imports an `.xlsx` file, shows counts or every problem, lists people, switches them off and on, manages secondary units and shows a one-time code once.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | Finished: import, list and manage people in the browser | — |

## Design notes

- `base64Of` encodes the file in chunks; the file input is not `required` (jsdom), the button stays disabled until a file is chosen.
- Full steps and verified code: the plan, Task 11.

## Implementation

### Round 1

- **Commits:** `1fc246f` VEIN-038 feat: import and manage people in the browser
- **Files (src/web):** `src/screens/PeopleScreen.tsx`, `PeopleScreen.test.tsx`, `app/(member)/admin/people/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (169), `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-038 --check` PASS (AC-05).
- **Plan deviations:** problems read through a type guard, with "…and N more" past the first 200; a file over 3,145,719 bytes (its base64 fits the 4 MiB request) is refused before sending; notes instead of the import form with no tracks and instead of the invite for a switched-off person; empty states; the person panel takes focus and forgets its code when closed; texts for every import and people error code in both languages.
- **Not done:** "Add a unit" hides only the home unit, not units the person is already in (a repeat answers `already_member`); focus does not return to the manage button when the panel closes.

### Round 2

- **Commits:** `15ef8fa` VEIN-038 fix: unreadable file, stale results, reload on refusal, latest error, code expiry
- **Files (src/web):** `src/api/admin.ts`, `src/screens/PeopleScreen.tsx`, `PeopleScreen.test.tsx`, `src/i18n/en.json`, `th.json`
- **Fixes:** a file that can no longer be read answers `file_unreadable`; a new file clears the last result; `useChange` invalidates on settle; the panel shows only the latest action's error; the code shows only while the person is active and the code unexpired; the invite mutation has `gcTime: 0`; `rank_not_in_track` has text. Ride-alongs: generic texts for unknown problem codes and columns; the size note rounds down (decimal MB); an unreadable expiry is left out.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (209), `build` pass; coverage `--ticket VEIN-038 --check` PASS. QA's tests unchanged.
- **Not done:** QA's tests used a fixed code expiry of 2026-10-12, which round 2 would hide after that date; QA made it relative to now in `be11cca`.

## QA

### Round 1 — PASS

- **Commands:** `pnpm typecheck`, `lint`, `format:check`, `build` exit 0; `pnpm test:json` exit 0 (198 tests, 0 skipped); `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; coverage with Vitest results `--ticket VEIN-038 --check` PASS (AC-05 412 tests); a Chromium run with real .xlsx files against the real API, 52 of 52 checks.
- **Tests added:** commit `499b44a`, `src/web/src/screens/People.qa.test.tsx` (29 tests against a stateful fake API).

| AC | Tests | Result |
|---|---|---|
| AC-05 | import counts, problems by line and column, past 200 problems, refused and oversized files, the list, switching off and on, the one-time code, secondary units, refusals in both languages, pending states; browser run with real workbooks, re-import, phone width, first sign-in with the code | pass |

- **Notes:** a new organisation already has a track, so the no-tracks note only shows in tests; a switch-off refusal stays until the next switch; a repeated staff ID is reported on the repeat line only; the code's expiry date uses the browser's locale (Buddhist-era dates are AC-11).

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `admin.ts:146`: a file changed or moved after it was picked fails `arrayBuffer()` and shows "Something went wrong" on every retry. Catch the read and answer `file_unreadable` ("choose the file again") in both languages. (review)
  2. `PeopleScreen.tsx:183`: choosing another file leaves the last file's problems or result on screen. Reset the import when the file changes. (review)
  3. `admin.ts:63`: a refused change does not refetch, so a stale list keeps offering actions that fail again. Invalidate on settle, not only on success. (review)
  4. `PeopleScreen.tsx:285`: the panel keeps an earlier action's error after a later one succeeds. Reset the panel's other actions before each one. (review)
  5. `PeopleScreen.tsx:300`: a one-time code stays shown after the person is switched off or after it expires. Show it only while the person is active and the code unexpired. (review)
  6. `admin.ts:164`: the code stays in the mutation cache for five minutes after the panel closes. Give the invite mutation `gcTime: 0`. (review)
  7. `en.json`, `th.json`: no text for `rank_not_in_track`, which the import can answer. Add it in both languages. (review)
- **Non-blocking** (ride along): unknown problem codes and columns fall back to a generic text, not the raw code; the size message rounds down; an unparsable expiry is left out. Left: "Add a unit" offers units the person is already in; focus does not return to the manage button; a repeated staff ID is reported on the repeat line only.

### Round 2 — 2026-10-09

- **Checked by the orchestrator:** QA's fixed expiry dates made relative in `be11cca` (checked with a clock past 2026-10-13); `pnpm typecheck` and `pnpm test:json` pass; coverage with Vitest results `--ticket VEIN-038 --check` PASS (AC-05 pass).
- **Blocking:** none.
- **Non-blocking** (left): "Add a unit" offers units the person is already in; focus does not return to the manage button; a repeated staff ID is reported on the repeat line only.


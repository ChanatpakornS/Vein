---
id: VEIN-050
title: Import a roster and download its template in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 9)
acs: [AC-13, AC-16]
deferred: []
depends_on: [VEIN-049]
status: done
---

# VEIN-050 — Import a roster and download its template in the browser

## Goal

A Roster Manager downloads the template, uploads a filled workbook, reviews the preview (problems by line and column, protected shifts as conflicts) and applies it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Finished: import validation in the browser | — |
| AC-16 | Finished: re-import after publish in the browser | — |

## Design notes

- `RosterImport` and `browser.save`, with `browser.test.ts`.
- Applying sends the previewed revision, so a stale preview is refused.
- Full steps and verified code: the plan, Task 9.

## Implementation

### Round 1

- **Commits:** `a76c93a` VEIN-050 feat: import a roster and download its template in the browser
- **Files:** web `src/screens/RosterImport.tsx`, `RosterImport.test.tsx`, `src/browser.test.ts` (new); `src/browser.ts`, `api/roster.ts`, `components/ErrorMessage.tsx`, `en.json`, `th.json`, `screens/RosterScreen.tsx`; server `internal/httpapi/texts_test.go`
- **Checks:** server `gofmt`, `vet`, `go test -race -count=1 ./...` exit 0; web `gen:api`, `check:api`, `typecheck`, `lint`, `format:check`, `test:json` (431), `build` exit 0; coverage `--ticket VEIN-050 --check` PASS (AC-13 455, AC-16 20).
- **Plan deviations:** apply sends the preview's `planFingerprint` and `revision`; on `roster_stale`, or when the roster moved past the checked revision, a note replaces the import button; the button waits while the roster reloads. `useApplyImport` is a `useMutation` with `gcTime: 0` that reloads rosters on settle; preview and template are `gcTime: 0` and the template is reset once saved. `maxRosterFileBytes` leaves room for the JSON wrapper. Lists are keyed by position, with "…and N more". Preview order (default 8): removals first, former members marked; then traded and open shifts kept; then left-out rows and days (which keep their shifts); then additions. `roster_header_invalid` shows the expected value (`error.roster_header_invalid_empty` for an empty cell). `TestAC13EveryRosterProblemCodeHasATextInBothLanguages` (default 10) ties the 11 problem codes, the `RosterProblem` enum and both i18n files. `browser.test.ts` restores the object-URL functions. Extra tests: refused template download, every problem code in words, a stale refusal clears on a new file or month, an oversize file is never sent, viewers see no import.
- **Not done:** none.

### Round 2

- **Commits:** `45f1543` VEIN-050 fix: save the template whatever happens, revoke its URL later, list former members' removals first
- **Files:** web `src/browser.ts`, `browser.test.ts`, `screens/RosterImport.tsx`, `RosterImport.test.tsx`, `components/ErrorMessage.tsx`, `en.json`, `th.json`; server `internal/httpapi/roster_import.go`, `roster_import_test.go`
- **Fixes:** (1) the template is fetched with `mutateAsync` and saved in `try/catch/finally`; `finally` always resets; a failed save shows `roster.templateNotSaved`; a unit or month change mid-request no longer drops the download. (2) `browser.save` revokes the URL in `finally` after 60 s (fake-timer tests, including a throwing `click()`).
- **Ride-alongs:** apply sends the previewed file; any revision mismatch asks for a new check, and a check of a later revision reloads the roster; oversize alert tied to the input, preview counts `aria-live="polite"`; server `removalsListed` puts former members' removals first before the 500 cap (`TestAC16TheRemovalsOfFormerMembersComeFirstBeforeTheCut`), writes unchanged; roster wording for `import_empty` and `import_too_large` through `ErrorMessage scope`, with a test of every import-route code in both languages; an unlisted holder reads "Unknown person".
- **Checks:** server `gofmt`, `vet`, `go test -race -count=1 ./...` exit 0; web `gen:api`, `check:api`, `typecheck`, `lint`, `format:check`, `test:json` (475), `build` exit 0; coverage PASS (AC-13 493, AC-16 30).
- **Not done:** "column E" and "whole row" wording, which QA's exact strings in `RosterImportAC.test.tsx` pin.

## QA

### Round 1 — PASS

- **Commands:** server `gofmt`, `vet`, `go test -race -count=1 -cover ./...` exit 0; web `typecheck`, `lint`, `format:check`, `test:json` (439, 0 skipped) exit 0; coverage `--ticket VEIN-050 --check` PASS; Chromium run 33 checks ALL PASS.
- **Tests added:** commit `4079021`, `src/web/src/screens/RosterImportAC.test.tsx` (every problem by line and column in en and th; the size limit; the template button; viewers; protected shifts as conflicts and apply with the preview's fingerprint and revision; a stale preview in Thai).
- **Browser:** template downloaded through the UI; a bad header (AG1 = 31) refused with its cell and expected value; the edited workbook previews its problems by line and column in Thai, applies exactly the 5 valid shifts; after publishing, a traded shift and a vacancy (set in SQL) are listed as the 2 conflicts on re-import at 360 px and stay byte-for-byte unchanged; a stale preview is refused and the import button removed; a viewer sees no import and gets 403; no overflow, no CSP errors.

| AC | Tests | Result |
|---|---|---|
| AC-13 | `RosterImport.test.tsx`, `browser.test.ts`, `RosterImportAC.test.tsx` AC-13, `TestAC13EveryRosterProblemCodeHasATextInBothLanguages`, browser run | pass |
| AC-16 | `RosterImport.test.tsx` AC-16, `RosterImportAC.test.tsx` AC-16, server AC-16 tests, browser run | pass |

- **Notes:** headless Chromium in this container saves a non-ASCII download name as `download` unless `LANG` is set (environment only).

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `RosterImport.tsx:98-105`: the template is saved in a per-call `onSuccess`, so a unit or month change during the request drops the download silently, and a throw from `browser.save` skips `template.reset()` (the staff-named file stays in memory) and shows nothing; save in `try/finally` that always resets, and show a failure. (review)
  2. `browser.ts:13-23`: the object URL is revoked after 0 ms, which some browsers read before the download starts, and it leaks if `click()` throws; revoke in `finally` after a delay, tested with fake timers. (review)
- **Non-blocking** (ride along): apply sends the file the preview was made from, and any revision mismatch asks for a new check; the oversize message is an alert tied to the input, and the preview counts a status; sort removals with former members first on the server before the 500 cap; roster wording for `import_empty` and `import_too_large`, and a test of the import route's error codes in both files; "column E" and "whole row" wording (keep QA's assertions passing); an unknown holder reads as unknown, not as a former member.

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (no QA rerun; QA's tests unchanged): web `typecheck` exit 0 and `test:json` 475 passed; `gofmt -l .` empty, `go vet ./internal/httpapi/` exit 0, httpapi AC-13 and AC-16 tests ok; coverage `--ticket VEIN-050 --check` PASS.
- **Blocking:** none. Both round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): "column E" and "whole row" wording in the problem list.

---
id: VEIN-110
title: Export the roster and a person's data, and erase, in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 12)
acs: [AC-51, AC-61]
deferred: []
depends_on: [VEIN-109]
status: done
---

# VEIN-110 — Export the roster and a person's data, and erase, in the browser

## Goal

The managers' side in the browser (D10 to D12, D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-51 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |
| AC-61 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 12.

- **The roster screen** offers a published month's export to its Roster
  Managers, in the reader's language (`RosterExport`); a Draft offers
  none.
- **The people screen's panel** (`PersonData`) downloads a person's data
  to hand them, and, once they are inactive, erases it after the admin
  ticks that erasing cannot be undone. The list shows an erased person as
  `(erased)`, with no Reactivate.

- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

### Round 1

The roster screen now offers a published month's Excel export, and the people panel can download a person's data and, once they are inactive, erase it. Every web check passes and the work is committed (not pushed). Two changes go beyond the plan's file list, both explained under Plan deviations: a one-word layout fix on the people screen, and a locale setting in the Playwright config.

**Commits:** `5f0bb52` VEIN-110 feat: export the roster and a person's data, and erase, in the browser

**Files:**
- /home/user/Vein/src/web/src/components/RosterExport.tsx (new)
- /home/user/Vein/src/web/src/components/PersonData.tsx (new)
- /home/user/Vein/src/web/src/components/RosterExport.test.tsx (new)
- /home/user/Vein/src/web/src/screens/PersonData.test.tsx (new)
- /home/user/Vein/src/web/src/api/roster.ts (`useRosterExport`)
- /home/user/Vein/src/web/src/api/admin.ts (`useErasePerson`)
- /home/user/Vein/src/web/src/screens/RosterScreen.tsx
- /home/user/Vein/src/web/src/screens/PeopleScreen.tsx
- /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json
- /home/user/Vein/src/web/e2e/phone.spec.ts (2 new 360 px Thai checks, mocked)
- /home/user/Vein/src/web/playwright.config.ts

**Checks** (all run in src/web, this round):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0, 62 files, 888 tests passed
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 46 passed (44 existing + 2 new)
- Go checks were not run: openapi.json did not change, so neither `gen:api` nor the Go checks were needed.

**Plan deviations:**
- **Checked against the current code:** the export route returns JSON with a file name and the file in base64 (not a binary download), so the existing `browser.save` works and no blob save helper was needed. `fetchPersonData`, `dataFileName` (Bangkok date) and `browser.saveText` are used as VEIN-108 left them.
- **Test fixture:** `PersonalData` now requires `decisions`, so the test fixture has `decisions: []`.
- **Test file content:** both test files differ from the plan's text in the ways below.
  - The plan's fixture exported at 2026-11-12T03:00Z; mine exports at 2026-11-11T17:30Z, so the test proves the file is named for the Bangkok date (12 Nov), not the UTC one.
  - The download test also checks that the saved JSON matches the data.
  - Added tests:
    - the export asks for `lang=en` or `th` to match the reader's language
    - a Thai reader gets the Thai file
    - an error when the file cannot be saved
    - an error when the data download is refused
    - an erased person shows as erased in Thai, with no Reactivate and no Erase button
    - the invite hint is gone for an erased person
- **Colours:** new code uses role classes only (`border-input bg-background`, `border-destructive text-destructive`, `text-muted-foreground`). The plan's `slate-400` and `red-700` were not used. globals.css only has `@import 'tailwindcss'` and defines no tokens, so these classes have no visual effect until PR #7 lands. VEIN-108 and 109 work the same way.
- **Existing colours I did not remove:** the Reactivate/Deactivate button keeps its original `border-slate-400`; it is only wrapped in `!p.erased`. `ErrorMessage` still uses `text-red-700`.
- **Erased names on the people screen:** an erased person's name is shown as the translated "(erased)" everywhere it appears — the list cell, the "Units and invite for …" label and the panel heading. That last one is a small addition beyond the plan.
- **Panel errors:** PersonData shows only the latest action's error. Starting a download clears an erase error, and starting an erase clears a download error. A save that throws also shows as an error.
- **Roster export reset:** RosterExport is keyed by unit and month, so its state resets when the reader switches either.
- **Existing layout bug, fixed:** the people table's hidden "actions" header label is absolutely positioned and escaped its scrolling wrapper, making the people page 614 px wide on a 360 px phone. The new e2e check found this. Adding `relative` to the wrapper fixes it (one class in PeopleScreen.tsx).
- **playwright.config.ts:** added `launchOptions.env` with `LANG`/`LC_ALL=C.UTF-8`. This sandbox runs under the C locale, and Chromium on Linux then saves any non-ASCII download name as "download". I confirmed this on a blank page with both headless and full Chromium, and it passes under UTF-8. The server names roster files after the unit (Thai), so the e2e check needs this. `test.use` cannot set launch options inside a describe group, so it has to be in the config.

**Not done:**
- **No QA test files changed;** nothing held back in the scratchpad.
- **AC-61 erasure in e2e:** the phone check opens the panel, ticks the confirmation and checks the data file's name, but does not tap Erase (the static mocks cannot change state). Erasing is covered by the unit tests.
- **Not committed:** `docs/ticket/VEIN-110-export-the-roster-and-a-persons.md`, the orchestrator's own edit.


### Round 2

Both blocking items and all 4 ride-along items are fixed and committed in `052c02f` (not pushed). Every web check passes, and QA's two test files pass without changes.

**Commits:** `052c02f` VEIN-110 fix: erase confirmation holds for one try, panel actions keep their own state, no double clicks

**Files:**
- /home/user/Vein/src/web/src/components/PersonData.tsx
- /home/user/Vein/src/web/src/components/RosterExport.tsx
- /home/user/Vein/src/web/src/screens/RosterScreen.tsx
- /home/user/Vein/src/web/src/screens/PersonData.test.tsx (6 new tests)
- /home/user/Vein/src/web/src/components/RosterExport.test.tsx (1 new test)

**Checks** (all run in src/web this round):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0, 64 files, 898/898 passed, 0 failed, 0 pending
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 46 passed

**Plan deviations:**
- **Where the download hook lives:** it is `useSavePersonData`, a local hook in PersonData.tsx, not in `api/account.ts`. Its mutation both fetches the data and saves the file, so it returns nothing and nothing is cached (`gcTime: 0`). This also means a failed save shows through the same error as a failed fetch. It stays in the component file so the api module doesn't import `browser`.
- **Colours:** the new code adds no colour classes. The erased status gained only `tabIndex={-1}`.

**Feedback addressed:**
- **Blocking 1 (the tick survives):**
  - **Fix:** the tick is cleared when an erase settles (`onSettled`), and whenever the person's active or erased state changes. That reset happens during render, by comparing with the state last seen.
  - **Regression tests:** "AC-61 a failed erasure asks for the confirmation again" and "AC-61 switching a person on and off again asks for the confirmation again". Both failed before the fix.
- **Blocking 2 (Erase resets the download):**
  - **Fix:** Erase no longer touches the download's state. A `latest` state now picks which action's error is shown, so the download stays disabled while it is in flight and a late download failure stays hidden.
  - **Regression test:** "AC-61 erasing neither frees Download mid-request nor shows its late failure". It failed before the fix.
- **Review 3 (download as a mutation):** the download is now a `useMutation`, so its pending and error state work like the erase's. Test: "AC-61 says when the data file could not be saved".
- **Review 4 (double clicks):**
  - **Fix:** export, download and erase each take a guard (a `useRef`) as soon as they are clicked, and release it when they settle.
  - **Tests:** "AC-51 a double click exports once" failed before the fix. "AC-61 a double click downloads and erases once" already passed before the fix, so it guards against regressions rather than proving this bug.
- **Review 6 (redundant key):** removed the inner `key` on `RosterExport` in RosterScreen.tsx. `RosterView` is still keyed by unit and month.
- **Review 7 (focus after erase):**
  - **Fix:** the erased status (`role="status"`, `tabIndex={-1}`) takes focus when it appears after an erasure. The flag is set on click and cleared on error, so it works whichever arrives first: the new data or the mutation callback. I used a ref instead of an effect because lint (`react-hooks/set-state-in-effect`) rejected an effect.
  - **Test:** "AC-61 after erasing, focus moves to the panel's erased status". It failed before the fix.

**Not done:**
- **QA files:** none changed, so nothing is held in the scratchpad.
- **Ticket file:** /home/user/Vein/docs/ticket/VEIN-110-export-the-roster-and-a-persons.md is still uncommitted and untouched, as instructed.
- **Reviews 5 and 8:** not taken, as the feedback recorded.

## QA

### Round 1

**Verdict:** PASS

The full web suite passes with no skipped or flaky tests, the AC coverage check exits 0, and my three new acceptance tests pass. They are committed in `62ed89d` (not pushed).

**Commands** (in /home/user/Vein/src/web unless noted):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0. 891/891 passed, 0 pending, 0 todo, 0 failed.
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0. 46 expected, 0 skipped, 0 unexpected, 0 flaky.
- From the repo root (Postgres was already up at 127.0.0.1:55432): `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --results src/web/test-results/playwright.json --ticket VEIN-110 --check --list-tests` → exit 0. It also runs `go test -json ./...` in src/server.

**Tests added** (commit `62ed89d`, "VEIN-110 test: acceptance tests for AC-51, AC-61"):
- `AC-51/a member viewing a published month is offered no export` in /home/user/Vein/src/web/src/components/RosterExport.acceptance.test.tsx
- `AC-61/unticking the confirmation disables Erase again and nothing is erased` in /home/user/Vein/src/web/src/screens/PersonData.acceptance.test.tsx
- `AC-61/an erased person is shown as (erased) everywhere, with no Reactivate or Erase` in the same file

**Why these were needed:**
- **Non-manager roster view:** the developer's tests covered a Draft, but not a member without `roster.manage` viewing a published month. The new test checks that no button appears and no export request is sent.
- **Unticking the confirmation:** nothing proved that Erase is disabled again after the box is unticked, or that pressing a disabled Erase sends no POST.
- **Erased person in English:** the existing test never opened an erased person's panel. The new test does, with the server still sending the real name. It checks the name never shows, the panel heading reads "(erased)", the erased status shows, and there is no Erase or Reactivate button.

| AC | Tests | Result |
|---|---|---|
| AC-51 | **Published month exported by its Roster Manager, in the reader's language:** `RosterExport.test.tsx` "AC-51 downloads the month as Excel, in the reader's language" (asks with `lang=en`) and "AC-51 asks a Thai reader's file in Thai" (`lang=th`) | pass |
| AC-51 | **None for a Draft:** "AC-51 offers no export of a Draft" | pass |
| AC-51 | **None for a non-manager:** `AC-51/a member viewing a published month is offered no export` (new) | pass |
| AC-51 | **Errors:** "AC-51 says why the export cannot be had" and "AC-51 says when the file could not be saved" | pass |
| AC-51 | **On a phone:** e2e `phone.spec.ts` "AC-12 a published roster's export fits a 360 px phone in Thai (AC-51)" checks the Thai download file name | pass |
| AC-51 | **Excel content (each shift's holder after approved trades):** server-side Go tests from VEIN-105, for example `TestAC51ARosterManagerExportsThePublishedMonth/AC-51/each_shift_with_its_holder_after_the_trade` and `TestAC51QA105OnlyAnApprovedTradeChangesTheHolder` | pass |
| AC-61 | **People panel data download:** `PersonData.test.tsx` "AC-61 downloads a person's data to hand them, named for the Bangkok day" (file name plus the JSON content) and "AC-61 says why a person's data cannot be had" | pass |
| AC-61 | **Download on a phone:** e2e "AC-12 a person's data and erasure fit a 360 px phone in Thai (AC-61)" | pass |
| AC-61 | **Erasing only an inactive person, after ticking:** "AC-61 erases an inactive person's data once the admin is sure" (Erase disabled until ticked; sends the POST) | pass |
| AC-61 | **No erasure for an active person:** "AC-61 an active person is deactivated first" (no Erase button) and "AC-61 says why an erasure is refused" (409 person_active) | pass |
| AC-61 | **Unticking:** `AC-61/unticking the confirmation disables Erase again and nothing is erased` (new) | pass |
| AC-61 | **Erased person shown as (erased), no Reactivate:** "erases an inactive person's data…" (after erasing), "AC-61 shows an erased person as erased, in Thai too" and `AC-61/an erased person is shown as (erased) everywhere, with no Reactivate or Erase` (new) | pass |
| AC-61 | **Procedure:** deferred to Task 14 (human) | deferred |

**Regressions:** None

**Coverage check:** "Summary: pass 2 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0". AC-51 has 42 tests passing and AC-61 has 178. The script prints this summary line rather than a separate "Check" line.

**Line coverage:** not measured. The web commands you specified don't report line coverage, and no Go code changed in this range.

**Observations (none of them block the verdict):**
- **Erase not pressed in e2e:** the phone check for erasing does not press Erase. The developer says this is because the static mocks can't change state. The erase itself is proven by the unit tests.
- **Changes outside the plan's file list:**
  - `playwright.config.ts` now sets `LANG`/`LC_ALL=C.UTF-8` so Chromium keeps Thai download file names.
  - `PeopleScreen.tsx` gained a `relative` class on the table wrapper to fix the width on a 360 px phone.
- **Old colour classes:** existing raw `border-slate-400` / `text-red-700` classes remain, as the ticket notes.
- **Uncommitted ticket file:** /home/user/Vein/docs/ticket/VEIN-110-export-the-roster-and-a-persons.md is still uncommitted and untouched, as instructed.


## Feedback

### Round 1

QA verdict: PASS. `62ed89d` adds 3 acceptance tests (a non-manager sees no export; unticking disables Erase; an erased person in English). All 46 e2e checks pass. The code review found 8 items: 2 block this ticket, 4 ride along and 2 are not taken.

**Blocking**
1. Review 1: the "erasing cannot be undone" tick is never cleared. It survives a failed erase, and a Reactivate then Deactivate on the open panel, so Erase is enabled again with no fresh confirmation. Clear it when an erase settles and whenever the person's active or erased state changes, and test both.
2. Review 2: pressing Erase clears the download's pending flag, so Download is enabled mid-request and a late failure shows after the erase. Clear only the error.

**Ride along**
- Review 3: make the person-data download a mutation (as `RosterExport` does), so its pending and error state match the erase's.
- Review 4: guard the export and erase handlers against a second click before `isPending` is published.
- Review 6: drop the redundant inner `key` on `RosterExport`; `RosterView` is already keyed by unit and month.
- Review 7: after a successful erase, move focus to the panel's status or heading, since the focused Erase button unmounts.

**Not taken**
- Review 5: an export in flight when the month is switched still saves the earlier month's file. That file is what the manager asked for. Recorded.
- Review 8: raw palette classes in code this ticket did not write (`ErrorMessage`, the Reactivate button). They are mapped at the PR #7 merge.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's files pass unchanged, so QA was not re-run. The orchestrator checked commit `052c02f`:
- `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` passed in src/web.
- The developer's `pnpm build` and all 46 e2e checks passed on the committed tree.
- The VEIN-110 coverage check passes with the vitest and Playwright results.

For the story review:
- The erase confirmation holds for one try: it clears when an erase settles and when the person is reactivated or deactivated.
- Playwright now runs Chromium under a UTF-8 locale, so Thai download names survive; a C-locale Linux Chromium would save them as "download".
- The people table wrapper gained `relative`, fixing a 614 px page on a 360 px phone that the new e2e check found.
- An export in flight when the month is switched still saves the earlier month's file.

---
id: VEIN-049
title: Edit shifts and publish in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 8)
acs: [AC-15, AC-14]
deferred: [AC-14]
depends_on: [VEIN-048]
status: feedback
---

# VEIN-049 — Edit shifts and publish in the browser

## Goal

A Roster Manager adds, changes and removes shifts in the grid and publishes the Draft, with a clear message when the roster changed underneath them.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-15 | Finished: shift rank in the browser | Keeping it through trades, vacancies → Plan 8 |
| AC-14 | Publishing from the browser (in part) | VEIN-051 |

## Design notes

- `ShiftEditor` and `PublishBar` over the exported `useChange`.
- A note instead of a form that cannot succeed (e.g. a traded holder who is not a member).
- Minimum rank in shift titles.
- Full steps and verified code: the plan, Task 8.

## Implementation

### Round 1

- **Commits:** `3c8bed6` VEIN-049 feat: edit shifts and publish in the browser
- **Files:** `src/web/src/screens/ShiftEditor.tsx`, `RosterManage.test.tsx` (new); `RosterScreen.tsx`, `api/admin.ts` (`useChange` exported), `api/roster.ts` (`useSaveShift`, `useRemoveShift`, `usePublish`), `i18n/format.ts` (`dateAt`), `format.test.ts`, `en.json`, `th.json`
- **Checks:** red step 8 of 9 failed as expected; `gen:api`, `check:api`, `typecheck`, `lint`, `format:check`, `test:json` (339), `build` exit 0; coverage `--ticket VEIN-049 --check` PASS (AC-14 204, AC-15 175). No server change.
- **Plan deviations:** a stale publish (409 `roster_stale`) shows `roster.publishStale` after the roster reloads; the editor loads tracks only when a day is picked; RosterScreen's VEIN-048 checks kept, no nuqs; after publishing a status line counts notified members; held shifts show the minimum rank; empty cells have their own label; stale errors cleared on open and on edit; the overnight next-day marker via `data-next-day` and a stylesheet `::after` in "My shifts" (QA's text unchanged) and as text in the editor (`AC-57 marks a shift that ends on the next day…`); extra tests (a former member's shift shows a note, a member without `roster.manage` gets no buttons, a refusal in Thai, errors gone on reopen).
- **Not done:** focus does not return to the grid cell when the editor closes; the "My shifts" next-day marker reaches screen readers only as CSS generated text.

## QA

### Round 1 — PASS

- **Commands:** server `gofmt`, `vet`, `go test -race -count=1 -cover ./...` exit 0; web `typecheck`, `lint`, `format:check`, `test:json` (409 passed) exit 0; new tests 4 runs, no flakes; coverage `--ticket VEIN-049 --check` PASS (AC-14 270, AC-15 179); Chromium run on a built export 64 PASS, 0 FAIL.
- **Tests added:** commit `7cb80dd`, `src/web/src/screens/RosterManage.qa.test.tsx` (70 tests: add, change, remove; minimum rank default, override and keeping it; every refusal code for save, remove and publish in English and Thai; stale publish and retry; notes instead of forms; viewers without `roster.manage`).
- **Browser:** add creates a Draft, rank default RN1 and override RN2 stored; change and remove follow on the grid; `shift_overlap` in Thai; a stale publish reloads, the second press publishes and counts notices; a member sees the published roster and notices, no buttons; no CSP errors (the `::after` marker reads "(วันถัดไป)"); no overflow at 360 px; keyboard use works.

| AC | Tests | Result |
|---|---|---|
| AC-14 (publishing, editing) | `RosterManage.qa.test.tsx` AC-14, developer's `RosterManage.test.tsx`, browser run | pass |
| AC-15 | `RosterManage.qa.test.tsx` AC-15, browser run | pass |

- **Notes:** opening a form, saving and Remove drop focus to `<body>`; Thai change and remove button names name only the code.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `ShiftEditor.tsx:98-107`: removing the shift whose Change form is open leaves the form on a deleted shift, and Save then answers 404; close the form when its shift goes (derive it from the id in `roster.shifts`), and disable Remove while a save is pending. (review)
- **Non-blocking** (ride along): Publish disabled while the roster refetches, and the stale publish alert cleared when the revision moves; focus to the form heading on open and back to Add or the editor heading on done or Remove (QA note 1); the next-day marker in "My shifts" as a real element, not CSS content; a note when a stored minimum rank is not in the holder's track instead of dropping it silently; tests for removing the open form, double submits, going back to the own rank, and the Thai marker. Left: confirming Remove (a design call); focus back to the grid cell.

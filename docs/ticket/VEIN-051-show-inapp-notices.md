---
id: VEIN-051
title: Show in-app notices
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 10)
acs: [AC-14]
deferred: []
depends_on: [VEIN-050]
status: done
---

# VEIN-051 — Show in-app notices

## Goal

Members see their unread notices on the home screen and can mark them read.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-14 | Finished: draft, publish and the in-app notice | "Can be traded" → Plan 8; LINE → Plan 9 |

## Design notes

- `api/notices.ts` and `components/Notices.tsx` on `HomeScreen`; the test server's defaults include `timeZone`.
- Full steps and verified code: the plan, Task 10.

## Implementation

### Round 1

**Commit:** `665c75e` VEIN-051 feat: show in-app notices

**Files:** `src/web/src/api/notices.ts` (new), `src/web/src/components/Notices.tsx` (new), `src/web/src/components/Notices.test.tsx` (new), `src/web/src/screens/HomeScreen.tsx`, `src/web/src/screens/HomeScreen.test.tsx`, `src/web/src/test/session.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`.

**Checks (developer):** gen:api, check:api, typecheck, lint, format:check and test:json pass (33 files, 482 tests). `pnpm build` passes. The coverage check for VEIN-051 passes, and AC-14 passes.

**Unread beyond the 50 listed:** "Mark all as read" sends the unread ids on screen, at most 50. When the API's unread count is higher, a line says how many older unread notices are not shown, and those stay unread. Re-listing in batches cannot reach them, because the list returns the 50 newest notices whether read or not. Reaching them needs a server change: list unread first, or a mark-all call that takes no ids. This is left as a follow-up.

**Deviations:**
- Test times are in the organisation's zone (`+07:00`), as VEIN-045 sends them.
- There are extra AC-14 tests: Thai text with Buddhist-era dates, the count of older unread notices, a stale error on marking, and the cache being dropped at sign-out.
- An error from marking shows only while one of the ids it tried is still unread.
- While loading, the heading is "Notices" (new key `notices.heading`).
- New keys are `notices.older` and `notices.older_one`.
- `<Notices />` renders only while there is a session.
- The time is shown only when the zone is valid, and the roster sentence only when the month is valid.
- There is no `gcTime: 0`, because notices hold no staff names and sign-out drops them.
- The link is `/roster?unit=&month=`, read by `useRosterParams`. nuqs is not used.


## QA

### Round 1 — PASS

- **Vitest:** `pnpm test:json` → 487 passed, 0 failed, 0 skipped.
- **Coverage:** the check for VEIN-051 reports PASS. AC-14 passes, with 289 tests across Go and web.
- **New QA tests:** QA added 5 AC-14 tests in `src/web/src/components/Notices.qa.test.tsx` (commit `f703b7b`):
  - only unread ids are sent;
  - there is no button when every notice is read;
  - a double click sends one request;
  - a list error is explained;
  - the singular older-unread text.
- **Chromium,** on a real build at 360px wide in th-TH, with the browser in the New York zone:
  - publishing notified the ward's 4 members;
  - the home screen shows the unread notice with its Bangkok time;
  - the link opens `/roster?unit=&month=2026-11` showing the published shift;
  - "Mark all as read" sets `read_at` for that member only, and the change survives a reload;
  - the other organisation sees no notices;
  - there were no console or CSP errors.
- **Scope note:** this is the in-app part of AC-14. "Can be traded" stays with Plan 8 and LINE with Plan 9, as the AC table says.
- **Older unread notices:** unread notices older than the newest 50 can't be reached from the UI. This is the disclosed server follow-up.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `Notices.tsx:58`: the "Open the roster" link still renders when the month fails `isMonth` and the label says the notice can't be shown. Gate the href on the same check.
2. `Notices.tsx:55`: `formatInstant` throws on an unparseable `createdAt`, which would take down the home screen. The server sends a fixed format, so this path is not realistic. A `Date.parse` guard would close it.
3. `Notices.tsx:38`: an error listing the notices hides an error from marking them read. Render one ErrorMessage for each.

There is also a follow-up: reaching unread notices older than the newest 50 needs a server change, either listing unread first or a mark-all call that takes no ids.


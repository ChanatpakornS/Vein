---
id: VEIN-061
title: Prompt to link LINE and reach every unread notice
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 9)
acs: [AC-10]
deferred: []
depends_on: [VEIN-060]
status: done
---

# VEIN-061 — Prompt to link LINE and reach every unread notice

## Goal

A person without LINE sees a banner linking to `/link-line` where LINE can be linked, and the text about more unread notices is true.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-10 | See the plan, Task 9 | LINE delivery → Plan 9 |

## Design notes

- `LineBanner` sits inside `Notices`, and the texts are reworded.
- Size S. The full steps and verified code are in the plan, Task 9.

## Implementation

### Round 1

**Commit:** `54b1c23` VEIN-061 feat: prompt to link LINE; say when the next seven days lack the hospital

**Files:**
- New: `src/components/LineBanner.tsx` and its test, with three AC-10 tests.
- Changed:
  - `Notices.tsx` shows `<LineBanner />` under the heading;
  - the i18n files gain `notices.lineOnlyHere` and `notices.linkLine`;
  - `NextWeek.tsx` puts `org.error` first in its error chain, the ride-along from VEIN-060, with a regression test in `Dashboard.test.tsx`;
  - `HomeScreen.test.tsx` now takes the frame's alert, the first of two.

**Held, uncommitted:** the plan rewords `notices.older` and `older_one` to "N more unread notice(s) will show once you mark these as read", because VEIN-056 lists unread first. The change also brings a comment in `Notices.tsx`, the `Notices.test.tsx` diff, and the fourth AC-10 test, "reaches every unread notice". It conflicts with `Notices.qa.test.tsx:133`, which asserts the old singular text, and makes `:64` (`/older unread/`) vacuous. QA updates its own file first.

**Checks (developer), on the committed tree:**
- gen:api, check:api, typecheck, lint, format:check and build pass.
- test:json reports 591 passed.
- The coverage check for VEIN-061 passes, with 19 AC-10 tests.


## QA

### Round 1 — PASS

- **Web:** run with the held rewording in place. check:api, typecheck, lint and format:check pass, and test:json reports 597 passed, 0 skipped.
- **Coverage:** the check for VEIN-061 reports PASS, with 25 passing AC-10 tests.
- **QA's own file:** QA updated `Notices.qa.test.tsx` to the decided text (commit `f876067`), and the orchestrator then committed the developer's held rewording as `7b67931`. Orchestrator check at `7b67931`: typecheck, lint and format:check pass, and test:json reports 597 passed, 0 failed.
- **New QA tests:** QA added 5 in `src/web/src/components/LineBanner.qa.test.tsx` (commit `2831143`):
  - the banner in Thai, linking to `/link-line`;
  - the banner shown before any notice and when notices fail to load;
  - no banner when LINE is linked or unavailable;
  - the Thai "more unread" count;
  - all 120 unread notices of 130 reached 50 at a time, against a fake that follows the server's order, with the count true at each step and every id marked once.
- **Chromium,** on a real build at 360px in th-TH:
  - **Banner:** shown for a person without LINE when a server channel exists, hidden when LINE is linked or no channel exists. Its link opens the consent page.
  - **More unread:** with 52 unread notices it shows 50 and "2 more". After marking, the 2 older ones are listed, then 0 remain.
  - **Page health:** no horizontal scroll and no console or CSP errors.
- **NextWeek ride-along:** when the organisation fails to load, home shows the frame's alert and the section's own alert. QA judged this acceptable, because before it the section was silently blank.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `Notices.tsx:30,71`: the "more unread" text could promise notices with no button, if the API ever listed read notices first. VEIN-056 guarantees unread first. As a safety net, show the text only when `unread.length > 0`.
2. `api/notices.ts:14-15,23-24`: the `useNotices` comments still say "newest first".
3. `older` and `notices.older` no longer describe what they hold. Rename them to `hiddenUnread` and `moreUnread`.
4. `LineBanner.test.tsx:17-48`: the paging test belongs in `Notices.test.tsx`, and it doesn't assert which ids were posted. QA's test does.
5. From QA: the Thai `notices.older` text leaves out "these" (รายการเหล่านี้), so it can read as asking to mark the hidden notices.
6. From QA: one comment line in `Notices.tsx` is wider than the lines around it.
7. When the organisation fails to load, home shows two alerts.


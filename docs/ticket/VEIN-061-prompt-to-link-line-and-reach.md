---
id: VEIN-061
title: Prompt to link LINE and reach every unread notice
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 9)
acs: [AC-10]
deferred: []
depends_on: [VEIN-060]
status: qa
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

Pending.

## Feedback

None yet.

---
id: VEIN-135
title: Show the roster change in the app's notices
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 4)
acs: [AC-64]
deferred: []
depends_on: [VEIN-134]
status: todo
---

# VEIN-135 — Show the roster change in the app's notices

## Goal

The home screen shows a roster-change cancellation as, for example, "The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.", in Thai and English; a removed shift has no link.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-64 | The app's notice says the roster changed and names the shift | — |

## Design notes

- `Notices.tsx` branch using `notices.rosterChanged` and `formatDate`; i18n key in th and en.
- New `RosterChangeNotice.test.tsx` (3 tests).
- Full steps and verified code: the plan, Task 4.

## Implementation

## QA

## Feedback

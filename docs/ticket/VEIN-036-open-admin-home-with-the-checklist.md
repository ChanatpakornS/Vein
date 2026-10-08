---
id: VEIN-036
title: Open admin home with the checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 9)
acs: [AC-07, AC-08]
deferred: [AC-07, AC-08]
depends_on: [VEIN-035]
status: todo
---

# VEIN-036 — Open admin home with the checklist

## Goal

`/admin` shows the checklist in order with mark and reopen buttons; the app starts in the organisation's default language; the three Plan 2 leftovers are closed.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Admin home shows the checklist and marks or reopens steps | VEIN-040, VEIN-041 |
| AC-08 | The app starts in the organisation's default language | VEIN-040 |

## Design notes

- Adds `src/api/admin.ts`, `AdminPage`, `AdminHomeScreen`, a wider frame under `/admin`.
- Plan 2 leftovers: gate and sign-in keep `?next=` (checked by `safeNext`), sign-in as another person clears queries, an unknown address shows only the not-found notice. Two existing tests change expected values.
- Full steps and verified code: the plan, Task 9.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

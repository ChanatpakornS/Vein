---
id: VEIN-028
title: Match staff IDs ignoring case
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 1)
acs: [AC-05]
deferred: [AC-05]
depends_on: [VEIN-027]
status: todo
---

# VEIN-028 — Match staff IDs ignoring case

## Goal

Sign-in and the import treat `n001` and `N001` as one staff ID; the stored ID keeps its original case.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | Staff IDs are unique and matched ignoring case, in Go and in the database alike | VEIN-032, VEIN-038 (import and screens) |

## Design notes

- Migration 0011 adds generated `staff_id_key = lower(staff_id COLLATE "C")`, unique per organisation, refusing existing case-duplicates first; `people.StaffIDKey` does the same in Go and `auth.lockCredentials` looks people up by it.
- Planned on the default "ignore case" while the product owner's answer is open (plan D1); reversing takes one migration and `StaffIDKey` returning its argument.
- Tests check Go and the database agree on Thai and accented IDs.
- Full steps and verified code: the plan, Task 1.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

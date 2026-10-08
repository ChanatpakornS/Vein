---
id: VEIN-038
title: Import and manage people in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 11)
acs: [AC-05]
deferred: []
depends_on: [VEIN-037]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

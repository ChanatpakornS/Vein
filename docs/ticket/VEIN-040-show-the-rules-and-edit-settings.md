---
id: VEIN-040
title: Show the rules and edit settings in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 13)
acs: [AC-07, AC-08]
deferred: [AC-07]
depends_on: [VEIN-039]
status: todo
---

# VEIN-040 — Show the rules and edit settings in the browser

## Goal

`/admin/rules` shows AC-44's defaults read-only, and `/admin/settings` sets the cutoff and language and connects or disconnects LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | The rules step shows the defaults read-only | VEIN-041; rule editing Plan 7 |
| AC-08 | Finished: settings and LINE channel edited in the browser; secrets never shown back | — |

## Design notes

- Saving settings reloads the org query so the starting language follows; rules values are static text, the cutoff comes from settings.
- Full steps and verified code: the plan, Task 13.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

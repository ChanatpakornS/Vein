---
id: VEIN-079
title: Show a track's rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 7)
acs: [AC-44, AC-43, AC-07]
deferred: []
depends_on: [VEIN-078]
status: todo
---

# VEIN-079 — Show a track's rules in the browser

## Goal

The rules step shows any track's rules at any unit, with value, severity and where each comes from, and a track can be switched to the Medicine defaults, in Thai and English.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-44 | Finished | — |
| AC-43 | Source and lock shown | Editing → VEIN-080 |
| AC-07 | The rules step shows real rules | Editing → VEIN-080 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `api/rules.ts` with TanStack Query; `useQueryParams(['track','unit'])`; Suspense. The three always-on rows stay; the cutoff comes from Settings. VEIN-040's read-only developer and QA tests are replaced (open question 10).
- Size M. The full steps and verified code are in the plan, Task 7.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

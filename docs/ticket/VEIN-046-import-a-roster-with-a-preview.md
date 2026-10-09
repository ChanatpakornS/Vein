---
id: VEIN-046
title: Import a roster with a preview
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 5)
acs: [AC-13, AC-16]
deferred: [AC-13, AC-16]
depends_on: [VEIN-045]
status: todo
---

# VEIN-046 — Import a roster with a preview

## Goal

A Roster Manager uploads a workbook and sees a preview of changes and every problem; applying saves exactly what was previewed, and traded shifts and vacancies are never touched.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Import with problems by line and column (server side) | VEIN-050 |
| AC-16 | Re-import after publish protects traded shifts and vacancies (server side) | VEIN-050; trades that set `traded_at` → Plan 8 |

## Design notes

- `roster.PlanImport` and `Shift.Protected`.
- POST `/units/{id}/rosters/{month}/import {file, apply, revision}`; a bad header answers `roster_header_invalid` with column and expected value.
- File read before the transaction, refusals only after authorisation (as VEIN-032).
- Audit `roster.imported` plus one event per shift.
- Full steps and verified code: the plan, Task 5.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

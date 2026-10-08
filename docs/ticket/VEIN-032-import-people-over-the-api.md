---
id: VEIN-032
title: Import people over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 5)
acs: [AC-05, AC-06]
deferred: [AC-05, AC-06]
depends_on: [VEIN-030, VEIN-031]
status: todo
---

# VEIN-032 — Import people over the API

## Goal

`POST /people/import` creates or updates every person of a valid list in one request, or imports nothing and lists every problem.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | A valid list imports all at once; an invalid one imports nothing and lists every problem | VEIN-033, VEIN-038 |
| AC-06 | The import needs `people.manage` at every home it affects | VEIN-039 |

## Design notes

- The file is base64 inside JSON on the only route allowed 4 MiB (`route.maxBody`); `PlanImport` then `ApplyImport` write set-based in one savepoint.
- `audit.RecordAll` writes all events in one statement. An import never changes whether a person is active.
- Full steps and verified code: the plan, Task 5.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

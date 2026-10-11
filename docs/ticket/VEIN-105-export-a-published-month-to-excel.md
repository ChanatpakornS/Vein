---
id: VEIN-105
title: Export a published month to Excel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 7)
acs: [AC-51]
deferred: []
depends_on: [VEIN-104]
status: todo
---

# VEIN-105 — Export a published month to Excel

## Goal

The Excel export (D10), with `excelize`, which `go.mod` already has (v2.11.0, the roster import's): no package is added.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-51 | Task 7 of plan 9 | AC-51 in the browser → Task 12 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 7.

- **`rosterexport.Workbook`** writes a title line, a header and one line
  per shift: date, code, shift, start, end, the holder's staff ID and
  name after every approved trade and reassignment (a vacancy reads
  Vacancy), the person the roster gave it to, and whether it was traded,
  in Thai or English. Every cell is a value, never a formula.
- **`GET /api/v1/units/{id}/rosters/{month}/export`** (`permitted`,
  `roster.manage` at the unit) answers it as the template does, a file
  name and the file in base64; `?lang=` picks the language, the
  organisation's default otherwise. A Draft is 409
  `roster_not_published`; a month without a roster, 404.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-111
title: Prove notifications, audit and export end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 13)
acs: [AC-47, AC-50, AC-51, AC-61]
deferred: []
depends_on: [VEIN-110]
status: todo
---

# VEIN-111 — Prove notifications, audit and export end to end

## Goal

One journey through the real `vein-api serve` and database: an Org Admin sets up a ward and connects LINE with test values; Malee and Nok are linked to LINE in the database (LINE Login is Plan 2's, tested with a fake LINE); a published roster and a trade's notices reach their LINE, a `linetest.Messenger` the test runs the notifier's round with, for its own organisation only; the Roster Manager exports the month with Nok holding Malee's morning; the approver reads the trade in the audit log; Malee downloads her data, leaves, and is erased, the audit log keeping her name. `serve`'s own notifier is off, as `envOf` leaves it: nothing here can reach LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 13 of plan 9 | — |
| AC-50 | Task 13 of plan 9 | — |
| AC-51 | Task 13 of plan 9 | — |
| AC-61 | Task 13 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 13.



## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

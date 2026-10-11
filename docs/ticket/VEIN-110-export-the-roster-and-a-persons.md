---
id: VEIN-110
title: Export the roster and a person's data, and erase, in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 12)
acs: [AC-51, AC-61]
deferred: []
depends_on: [VEIN-109]
status: todo
---

# VEIN-110 — Export the roster and a person's data, and erase, in the browser

## Goal

The managers' side in the browser (D10 to D12, D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-51 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |
| AC-61 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 12.

- **The roster screen** offers a published month's export to its Roster
  Managers, in the reader's language (`RosterExport`); a Draft offers
  none.
- **The people screen's panel** (`PersonData`) downloads a person's data
  to hand them, and, once they are inactive, erases it after the admin
  ticks that erasing cannot be undone. The list shows an erased person as
  `(erased)`, with no Reactivate.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

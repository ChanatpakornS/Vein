---
id: VEIN-107
title: Anonymise deactivated staff after a year
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 9)
acs: [AC-61]
deferred: []
depends_on: [VEIN-106]
status: todo
---

# VEIN-107 — Anonymise deactivated staff after a year

## Goal

The anonymiser (D13): a loop in `vein-api serve` every `VEIN_ANONYMISE_INTERVAL` (an hour) erases, as Vein, the staff deactivated a year ago, in each organisation `orgs_with_lapsed_people` lists, each on its own. It logs what it erased and carries on after a failure or a panic, as the sweeper does. The tests run it with a clock a year on, for their own organisation only.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-61 | Task 9 of plan 9 | AC-61 → Tasks 10, 12, 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 9.



## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

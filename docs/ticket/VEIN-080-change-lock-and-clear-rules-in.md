---
id: VEIN-080
title: Change, lock and clear rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 8)
acs: [AC-43]
deferred: []
depends_on: [VEIN-079]
status: todo
---

# VEIN-080 — Change, lock and clear rules in the browser

## Goal

An Org Admin changes, locks and clears any rule not locked above, to the minute.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | In the browser | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `RuleForm.tsx`: hours and minutes for rest, duty and week; a count for days and trades; up to 10 quota lines; severity or On; a Lock checkbox. "Use the value from above" only where the unit has its own row. The heading takes focus when the form opens; refusals are shown.
- Size M. The full steps and verified code are in the plan, Task 8.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

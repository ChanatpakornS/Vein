---
id: VEIN-075
title: Resolve settings with inheritance, locks and the stricter value
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 3)
acs: [AC-43]
deferred: []
depends_on: [VEIN-074]
status: todo
---

# VEIN-075 — Resolve settings with inheritance, locks and the stricter value

## Goal

`Resolve` gives each rule's setting at a unit (the nearest row wins, the highest lock wins), and `ForParty` takes the stricter of the shift's unit and the home unit.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Resolution and the stricter value | Storing → VEIN-076 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Root-down walk over pure `org.Tree`. `Stricter` takes severity and limit each on its own (max for rest, min for the others, per-line min for type quotas). Off takes the other side whole. Toggles come from the shift's unit.
- Size S. The full steps and verified code are in the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

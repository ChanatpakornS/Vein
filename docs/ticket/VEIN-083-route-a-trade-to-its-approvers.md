---
id: VEIN-083
title: Route a trade to its approvers
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 2)
acs: [AC-33, AC-34]
deferred: []
depends_on: [VEIN-082]
status: todo
---

# VEIN-083 — Route a trade to its approvers

## Goal

Who decides a shift's trade (D2), as a pure function and a read.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-33 | Task 2 of plan 8 | Notices → Task 5; queue → Task 11 |
| AC-34 | Task 2 of plan 8 | Notices → Task 5; queue → Task 11 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 2.

- **`rbac.HoldersOf(ctx, tx, permission)`** returns every active person's
  assignment whose role holds the permission, by unit, then person, and
  whether it is an Org Admin's.
- **`trade.Route(tree, holders, unitID, exclude...)`** walks from the
  shift's unit to the root and returns the holders at the nearest level
  that has anyone left once the parties are excluded (AC-33, AC-34). An
  Org Admin's assignment makes no level; when no level has anyone, the Org
  Admins covering the unit decide.
- **`trade.Approvers`** is `Route` over `HoldersOf(trade.approve)`.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

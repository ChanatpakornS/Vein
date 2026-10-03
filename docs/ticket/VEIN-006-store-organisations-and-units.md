---
id: VEIN-006
title: Store organisations and units
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 6)
acs: [AC-01, AC-02, AC-58]
deferred: [AC-01, AC-02, AC-58]
depends_on: [VEIN-002, VEIN-005]
status: todo
---

# VEIN-006 — Store organisations and units

## Goal

`CreateOrg` creates an organisation and its root unit, a trading boundary, in one transaction; `GetUnit` and `LoadTree` see only the current organisation, and another organisation's unit reads as `db.ErrNotFound`.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | The organisation is the root unit; a second root is rejected | VEIN-007; Plan 3 (admin UI) |
| AC-02 | The root unit is a trading boundary, enforced by a `CHECK` | VEIN-007; Plan 3 (admin UI) |
| AC-58 | Another organisation's unit is not found; `LoadTree` sees only the current organisation | Plan 2 (HTTP 404, permissions) |

## Design notes

`0002_units.sql`: composite same-org parent key, root-is-boundary `CHECK`, `units_one_root` index. Code in `internal/org/store.go`.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

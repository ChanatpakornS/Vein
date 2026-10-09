---
id: VEIN-056
title: Say whether LINE can be linked and list unread first
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 4)
acs: [AC-10]
deferred: []
depends_on: [VEIN-055]
status: todo
---

# VEIN-056 — Say whether LINE can be linked and list unread first

## Goal

The session carries `lineAvailable`, and notices list unread ones first, which closes VEIN-051's follow-up.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-10 | See the plan, Task 4 | Banner → VEIN-061; LINE delivery → Plan 9 |

## Design notes

- `c.lineAvailable()` uses `lineProvider` and logs errors as false. `notice.List` is ordered `read_at IS NULL DESC`. The session test fixture gains the field.
- Size S. The full steps and verified code are in the plan, Task 4.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

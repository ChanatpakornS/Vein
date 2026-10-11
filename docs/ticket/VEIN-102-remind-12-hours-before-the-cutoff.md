---
id: VEIN-102
title: Remind 12 hours before the cutoff
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 4)
acs: [AC-47]
deferred: []
depends_on: [VEIN-101]
status: todo
---

# VEIN-102 — Remind 12 hours before the cutoff

## Goal

The reminder (D7): 12 hours before a listing's cutoff, whoever its trade waits on is told once, in the app and through LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 4 of plan 9 | AC-47 in the browser → Task 10 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 4.

- **`trade.RemindDue`** finds the open and pending listings of published
  rosters whose cutoff is 12 hours away or less and not reached, that wait
  on someone: an open release with an active request waits on its holder
  to pick; a pending release on the approvers it is routed to; an open
  vacancy with an active request on the approvers its requesters are
  routed to. It locks each (`SKIP LOCKED`), sends `trade.reminder`, and
  stamps `reminded_at`, so each listing is reminded about once.
- **`notify`**'s round gives the reminders and then pushes them, in one
  transaction per organisation; a failed reminder does not stop the
  pushes.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

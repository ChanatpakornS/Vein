---
id: VEIN-134
title: Say the roster changed in a cancellation notice
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 3)
acs: [AC-64]
deferred: [AC-64]
depends_on: [VEIN-133]
status: todo
---

# VEIN-134 — Say the roster changed in a cancellation notice

## Goal

When a roster change or removal cancels a listing, each person's `trade.cancelled` notice carries the shift's date, code, type and unit as they were, in the API (`rosterChange`) and in the LINE text.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-64 | The notice payload and LINE text name the shift and say the roster changed | VEIN-135: the app's words |

## Design notes

- Snapshot in `notifications.payload` with `cause: roster_changed`; migration 0024 relaxes `notifications_payload_check` (`NOT VALID`, then validated).
- New `notice.RosterChanged`, `RosterChangeOf`; `closeListing` uses them whenever the decline reason is `DeclinedShiftChanged` (every roster-change cancellation, per the gate).
- The LINE text has no link for a removed shift.
- Full steps and verified code: the plan, Task 3.

## Implementation

## QA

## Feedback

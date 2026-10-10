---
id: VEIN-090
title: Cancel listings on roster changes and deactivation
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 9)
acs: [AC-16, AC-17, AC-54]
deferred: []
depends_on: [VEIN-089]
status: todo
---

# VEIN-090 — Cancel listings on roster changes and deactivation

## Goal

Trades follow changes made elsewhere (D11, D14).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-16 | Task 9 of plan 8 | — |
| AC-17 | Task 9 of plan 8 | — |
| AC-54 | Task 9 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 9.

- **`trade.ShiftsChanged`** cancels the active listings of changed or
  removed shifts (reason `shift_changed`), declines their requests and
  tells everyone involved. The roster routes call it before changing or
  removing a shift, and a re-import before it removes shifts (AC-16,
  AC-17).
- **`trade.Deactivated`** withdraws the person's live requests
  (`requester_inactive`), cancels their listings (`holder_inactive`), and
  flags each future shift they hold to the nearest Roster Managers
  (`shift.flagged`, AC-54). `PUT /people/{id}/active` calls it when it
  deactivates.

- Carried from VEIN-085 review 1: lock the shift row (FOR UPDATE) before changing its holder or content, so the change serialises with Release.

- Carried from VEIN-087 review 2: lock in the order org, then shift, then listing.

- Carried from VEIN-087 review 9: a roster that goes back to Draft cancels its active and pending listings; otherwise Approve and Reject read the shift as missing and the listing can never be decided. Test it.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

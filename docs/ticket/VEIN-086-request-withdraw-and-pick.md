---
id: VEIN-086
title: Request, withdraw and pick
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 5)
acs: [AC-28, AC-29, AC-41, AC-52, AC-53]
deferred: []
depends_on: [VEIN-085]
status: todo
---

# VEIN-086 — Request, withdraw and pick

## Goal

The requester's and the holder's actions, each with the rules (D4).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-28 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-29 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-41 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-52 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |
| AC-53 | Task 5 of plan 8 | API → Task 10; screen → Task 13 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 5.

- **`trade.MakeRequest`** checks the trade on the requester's schedule
  after it; a Block refuses with `ErrBlocked` and the report (AC-41). It
  refuses the holder (`ErrOwnShift`), an inactive person, a passed cutoff,
  a second live request (`ErrAlreadyRequested`, AC-28) and a person an
  approver rejected for the listing (`ErrRejectedBefore`, AC-39). The
  holder, or a vacancy's approvers, are told.
- **`trade.Withdraw`** withdraws a live request; a picked one's listing
  returns to open (AC-28).
- **`trade.Review`** returns the live requests with their results now, and
  first declines, with the reason, every request whose requester is no
  longer active or eligible (AC-53, D6). It writes, so it takes the lock.
- **`trade.Pick`** rechecks, then moves the listing to pending and tells
  the picked requester and the routed approvers (AC-29, AC-33). A request
  just declined returns `ErrNotEligible`; a Block, `ErrBlocked`.
- A pick racing a withdrawal: the second finds the state moved (AC-52).

- Carried from VEIN-082 reviews 2, 4 and 9: refuse a rejected requester (ErrRejectedBefore); withdraw under the listing lock so a pick/withdraw race leaves no pending listing with a withdrawn pick; decline requires a reason.

- Carried from VEIN-083 review 2: when Approvers for the decision is empty (e.g. the sole Org Admin is the holder), Pick refuses with a clear error instead of leaving the listing pending with nobody told.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

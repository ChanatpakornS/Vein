---
id: VEIN-087
title: Approve, override and reject
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 6)
acs: [AC-15, AC-35, AC-36, AC-37, AC-38, AC-39, AC-52, AC-55]
deferred: []
depends_on: [VEIN-086]
status: todo
---

# VEIN-087 — Approve, override and reject

## Goal

The approver's decision (D3, D4, D8, D20).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-15 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-35 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-36 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-37 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-38 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-39 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-52 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |
| AC-55 | Task 6 of plan 8 | API → Task 11; screens → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 6.

- **`trade.Approve`** takes the organisation's lock, then the listing's,
  refuses a party (`ErrConflict`, AC-34) and a request that is not the
  picked one, rechecks (AC-36), and then:
  - a Block refuses with `ErrBlocked` (AC-38);
  - an Override needs `Decision.Override` (`ErrOverrideRequired`), the
    Rule Override permission (`ErrOverrideNotAllowed`) and a reason
    (AC-37);
  - a decision at or after the cutoff expires the listing and returns
    `ErrExpired` (AC-55).
  It hands the shift to the taker (`roster.Hand`, which keeps the track
  and minimum rank, AC-15), declines the other requests as taken, keeps
  the decision with its results, tells the parties, and sends an FYI to
  the taker's home approvers when the home differs (AC-35).
- **`trade.Reject`** rejects the picked request with an optional reason;
  the listing returns to open and the other requests stay (AC-39).
- A vacancy's approval is its pick (AC-32).

- Carried from VEIN-082 reviews 1 and 3: Approve and Reject compare the request ID the approver saw with picked_request_id under the listing lock; the decision's shift and taker are checked against the listing and request in Go.

- Carried from VEIN-084 review 2: if a check reuses the checker after a decision write in the same transaction, call its reset first.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

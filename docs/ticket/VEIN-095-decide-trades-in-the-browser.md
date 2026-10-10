---
id: VEIN-095
title: Decide trades in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 14)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55]
deferred: []
depends_on: [VEIN-094]
status: todo
---

# VEIN-095 — Decide trades in the browser

## Goal

Four screens for approvers, each a page under `(member)` (D18).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-32 | Task 14 of plan 8 | — |
| AC-33 | Task 14 of plan 8 | — |
| AC-36 | Task 14 of plan 8 | — |
| AC-37 | Task 14 of plan 8 | — |
| AC-38 | Task 14 of plan 8 | — |
| AC-39 | Task 14 of plan 8 | — |
| AC-40 | Task 14 of plan 8 | — |
| AC-55 | Task 14 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 14.

- **`/approvals`**: the queue, each trade with who gives and who takes it,
  each vacancy with its requests, leading to the decision; a person who
  approves nothing is told so and asks the API nothing.
- **`/approvals/decide?listing=…`**: the shift, and each request rechecked
  with its results. Approve where every check passes or warns; only
  "Approve with override" where a check fails at Override, enabled with
  the Rule Override permission and a reason (AC-37); no approval where one
  blocks (AC-38); Reject with an optional reason (AC-39). An expiry says
  so (AC-55).
- **`/vacancies/new`**: unit, date, type and minimum rank, by default the
  lowest (AC-32); posted, it opens the shift.
- **`/shifts/reassign?id=…`**: the candidates with their results, a
  required reason, and "Reassign with override" where a check fails
  (AC-40). Inside the cutoff, the trade panel leads a person who may
  reassign there; the panel reads the clock once, when it opens.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-097
title: Prove a trade end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 16)
acs: [AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36]
deferred: []
depends_on: [VEIN-096]
status: todo
---

# VEIN-097 — Prove a trade end to end

## Goal

One journey through the real `vein-api` server and database, as Plan 5's listing journey: an Org Admin sets up a ward and four people; a Roster Manager rosters and publishes Malee's morning; Malee offers it; Nok, an RN, finds it open for her and requests it, while Suda, a PN, sees it blocked and is refused; Malee's trades ask her to pick, and she picks Nok; the ward's approver approves from the queue, which Malee cannot open; Nok holds the shift, sees it in her own shifts, and both nurses have the `trade.approved` notice. Vitest checks the screens that send these calls.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 16 of plan 8 | — |
| AC-20 | Task 16 of plan 8 | — |
| AC-25 | Task 16 of plan 8 | — |
| AC-26 | Task 16 of plan 8 | — |
| AC-28 | Task 16 of plan 8 | — |
| AC-29 | Task 16 of plan 8 | — |
| AC-33 | Task 16 of plan 8 | — |
| AC-36 | Task 16 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 16.



## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-074
title: Evaluate the M1 rules
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 2)
acs: [AC-41, AC-42, AC-44, AC-45, AC-46]
deferred: []
depends_on: [VEIN-073]
status: todo
---

# VEIN-074 — Evaluate the M1 rules

## Goal

The pure function `rules.Evaluate` checks a trade on the taker's whole schedule after the trade, plus the holder's trade quota, and returns each rule's result with its limit and actual value, plus a report (`Outcome`, `CanRequest`, `CanApprove(override)`).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-41 | What each severity does to a report | Refusing request, pick and approval, and the icons → Plan 8 |
| AC-42 | Taker's whole schedule after the trade; holder's quota; rule, limit, actual | Loading from the database → VEIN-077; calling it → Plan 8 |
| AC-44 | Both default columns (Nursing, Medicine) | Stored and shown → VEIN-076, VEIN-078, VEIN-079 |
| AC-45 | Quotas by calendar month; trade quota from given counts | Counting pending trades → Plan 8 |
| AC-46 | Every rule at its exact limit | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Order: eligibility (package eligibility), cutoff and overlap, the taker's six checks, then the holder. A check fails only where the trade adds to it. Exactly at the cutoff fails.
- Size M. The full steps and verified code are in the plan, Task 2.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

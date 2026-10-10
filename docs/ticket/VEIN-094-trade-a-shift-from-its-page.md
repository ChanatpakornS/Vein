---
id: VEIN-094
title: Trade a shift from its page
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 13)
acs: [AC-21, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52]
deferred: []
depends_on: [VEIN-093]
status: todo
---

# VEIN-094 — Trade a shift from its page

## Goal

The vein detail gains a trade panel, for a published shift.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | Task 13 of plan 8 | — |
| AC-25 | Task 13 of plan 8 | — |
| AC-26 | Task 13 of plan 8 | — |
| AC-27 | Task 13 of plan 8 | — |
| AC-28 | Task 13 of plan 8 | — |
| AC-29 | Task 13 of plan 8 | — |
| AC-30 | Task 13 of plan 8 | — |
| AC-41 | Task 13 of plan 8 | — |
| AC-52 | Task 13 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 13.

- **`api/trades.ts`**: `useTrade` and the five changes. Every change
  reloads trading's queries, the listing views and the notices, so a
  refusal such as `already_decided` shows the panel as it now is (AC-52).
- **`TradePanel`**: the holder releases, with the on-top field and a
  reason where the toggles ask (AC-26), cancels (AC-30) and picks from the
  requests shown with ✅, ⚠️ or 🔶 (AC-29); anyone else sees their own
  results first (AC-28), a greyed Request when a check blocks (AC-25), and
  withdraws. A refusal shows in the reader's language, with the failing
  checks when it carries them (AC-41).
- **`RuleReport`**: an outcome with its symbol, and, expandable, every
  failing check with its limit and actual value, in hours where the
  measure is minutes.
- The detail shows the on-top amount (AC-21) and the trade actions in the
  history.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

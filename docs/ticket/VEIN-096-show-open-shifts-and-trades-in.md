---
id: VEIN-096
title: Show open shifts and trades in the listing views
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 15)
acs: [AC-18, AC-19, AC-20, AC-25]
deferred: []
depends_on: [VEIN-095]
status: todo
---

# VEIN-096 — Show open shifts and trades in the listing views

## Goal

Stage 2 of the listing views (D15). No layout is restyled (D18).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 15 of plan 8 | — |
| AC-19 | Task 15 of plan 8 | — |
| AC-20 | Task 15 of plan 8 | — |
| AC-25 | Task 15 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 15.

- **Vein list:** the tabs are Mine, Open for me and My unit's roster, in
  AC-20's order. Open for me lists the day's open shifts, each with the
  person's results, greyed when they cannot request it (AC-25), or "You
  have requested this shift". Every row shows a listing's on-top amount.
  VEIN-055's QA tests change with it: `?tab=open` is now a tab, and the
  tab list has three.
- **Calendar:** each day counts the open shifts the person can request,
  from one month's Open for me (AC-19).
- **Dashboard:** "Needs your action" (offered shifts with requests to
  pick), "Your trades" (other offered shifts and the person's requests),
  "Open shifts you can request" (the five soonest within six weeks), and,
  for an approver, a link to the approvals with how many wait (AC-18).
- **Notices:** each trade notice has its words and leads to its shift.
- The screen tests' `serve` answers the two new routes with nothing by
  default.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

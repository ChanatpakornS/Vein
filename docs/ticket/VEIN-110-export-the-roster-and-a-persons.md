---
id: VEIN-110
title: Export the roster and a person's data, and erase, in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 12)
acs: [AC-51, AC-61]
deferred: []
depends_on: [VEIN-109]
status: todo
---

# VEIN-110 — Export the roster and a person's data, and erase, in the browser

## Goal

The managers' side in the browser (D10 to D12, D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-51 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |
| AC-61 | Task 12 of plan 9 | AC-61 procedure → Task 14 (human) |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 12.

- **The roster screen** offers a published month's export to its Roster
  Managers, in the reader's language (`RosterExport`); a Draft offers
  none.
- **The people screen's panel** (`PersonData`) downloads a person's data
  to hand them, and, once they are inactive, erases it after the admin
  ticks that erasing cannot be undone. The list shows an erased person as
  `(erased)`, with no Reactivate.

- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

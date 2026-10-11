---
id: VEIN-109
title: Read the audit log in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 11)
acs: [AC-50]
deferred: []
depends_on: [VEIN-108]
status: todo
---

# VEIN-109 — Read the audit log in the browser

## Goal

**`/audit`** (`AuditScreen`, D9, D15): the events the reader may read, newest first, each with when, where, who (a person by their name as it was, Vein, or the operator), the action, its target and each field from its value before to after, an override's reason among them. The reader narrows to a unit, a range of days and an action, kept in the URL, and pages back with Older events. Someone without `audit.view` is told so, and the API is not asked.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-50 | Task 11 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 11.



- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

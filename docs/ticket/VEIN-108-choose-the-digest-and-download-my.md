---
id: VEIN-108
title: Choose the digest and download my data in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 10)
acs: [AC-47, AC-49, AC-61]
deferred: []
depends_on: [VEIN-107]
status: todo
---

# VEIN-108 — Choose the digest and download my data in the browser

## Goal

The person's side in the browser (D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |
| AC-49 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |
| AC-61 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 10.

- **`/account`** (`AccountScreen`): opt in to the daily digest, pick its
  time, or opt out (AC-49); download everything Vein holds about you as a
  JSON file (AC-61). `browser.saveText` saves text in UTF-8.
- **The dashboard** gains links only, in its own style (`AccountLinks`):
  My account, and the audit log for whoever holds `audit.view`.
- **Notices**: a reminder reads as one and leads to its shift (AC-47); a
  digest says how many open shifts it names and leads to Open for me
  (AC-49). The trade notices' QA test lists the reminder among the kinds
  that lead to a shift.

- **Carried from the UI thread (PR #7):** 8 phone e2e checks in `src/web/e2e/phone.spec.ts` and `qa.spec.ts` fail on this branch, because their API mocks do not answer the trades calls added in Plan 8 (for example `/open-shifts`, `/my-trades`, `/approvals`). Add the missing mocks first, so all of `pnpm test:e2e` passes (42 checks on the UI thread's branch), then add mocks for this ticket's new calls.

- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

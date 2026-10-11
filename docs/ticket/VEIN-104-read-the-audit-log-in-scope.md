---
id: VEIN-104
title: Read the audit log in scope
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 6)
acs: [AC-50]
deferred: []
depends_on: [VEIN-103]
status: todo
---

# VEIN-104 — Read the audit log in scope

## Goal

The audit viewer's API (D9). The log itself has recorded every trade event, override with its reason, roster change and configuration change since Plans 2 to 8; this task lets its readers read it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-50 | Task 6 of plan 9 | AC-50 in the browser → Task 11 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 6.

- **`audit.List`** reads the events of the units it is given, newest
  first, the organisation-wide ones only when asked, in a time range, of
  one action or the family it begins (`listing` matches
  `listing.approved`), a page before an event's ID.
- **`GET /api/v1/audit-events`** (`permitted`, `audit.view`): an Org Admin
  reads every event; an approver, those of the units where they hold
  `audit.view` and the units below, and the organisation-wide events only
  if they hold it at the root. `?unit=` narrows to a subtree it is held
  at (else 403); `?from=` and `?to=` default to the last 7 days, at most
  42 (422 `range_invalid`); 50 a page, `more` says if older ones follow.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

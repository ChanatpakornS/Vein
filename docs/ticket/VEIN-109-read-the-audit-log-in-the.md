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



## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

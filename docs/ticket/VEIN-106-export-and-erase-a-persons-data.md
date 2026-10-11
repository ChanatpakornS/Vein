---
id: VEIN-106
title: Export and erase a person's data
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 8)
acs: [AC-61]
deferred: []
depends_on: [VEIN-105]
status: todo
---

# VEIN-106 — Export and erase a person's data

## Goal

A person's rights under PDPA (D11, D12, D13): their data exported, or erased but for the names the audit log holds.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-61 | Task 8 of plan 9 | AC-61 anonymising → Task 9; browser → Tasks 10, 12; procedure → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 8.

- **Migration 0022** adds `persons.deactivated_at`, kept by the trigger
  `persons_deactivated_at` whatever writes `active`, and `erased_at`; an
  erased person stays inactive. A person inactive before it counts from
  their last `person.deactivated` event. `orgs_with_lapsed_people`, a
  reviewed definer, finds the organisations with someone deactivated a
  year ago.
- **`pdpa.Export`** gathers everything Vein holds about a person, as JSON:
  their row, units, roles, LINE link, digest, shifts, listings, requests,
  notices and the audit events they made; no secret.
- **`pdpa.Erase`** needs an inactive person (`person_active` otherwise).
  It deletes their password and codes, sessions, LINE link and requests,
  digest, roles and notices, clears the reasons they wrote on listings,
  and anonymises the row (`(erased)`, `erased-<hex>`), so rosters and
  trades keep their shape; it records `person.erased`. The audit log
  keeps their name. An erased person is not reactivated (`person_erased`).
- **`pdpa.AnonymiseLapsed`** erases, as Vein, the people deactivated a
  year ago or more; Task 9 runs it.
- **Routes:** `GET /api/v1/my-data` (`member`); `GET
  /api/v1/people/{id}/data`, audited as `person.data_exported`, and `POST
  /api/v1/people/{id}/erase` (`people.manage` at the home unit). The people
  list says who is `erased`.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

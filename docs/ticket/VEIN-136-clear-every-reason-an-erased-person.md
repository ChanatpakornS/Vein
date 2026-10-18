---
id: VEIN-136
title: Clear every reason an erased person wrote
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 5)
acs: [AC-65]
deferred: []
depends_on: [VEIN-134]
status: todo
---

# VEIN-136 — Clear every reason an erased person wrote

## Goal

After an erasure, every free-text reason the person wrote reads "(erased)": listings, rejected requests, trade decisions, and `after.reason` in the released, approved, rejected and reassigned audit events; the audit log still refuses every other change.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-65 | Every reason the erased person wrote reads "(erased)"; audit events, kinds and times kept | — |

## Design notes

- Migration 0025 lets `audit_events_append_only` pass that one change for an erased actor only, through the reviewed `VOLATILE SECURITY DEFINER` `erase_audit_reasons(uuid)`.
- The tenant guard's `definer` gains `writes` and checks volatility both ways; three new guard cases.
- `pdpa.Erase` updates reasons instead of deleting them; AC-61 test, README rules 5 and 6, the sql-standards skill and the deploy README updated. No backfill (gate answer).
- Full steps and verified code: the plan, Task 5.

## Implementation

## QA

## Feedback

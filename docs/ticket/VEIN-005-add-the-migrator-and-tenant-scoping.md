---
id: VEIN-005
title: Add the migrator and tenant scoping
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 5)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-001, VEIN-004]
status: todo
---

# VEIN-005 — Add the migrator and tenant scoping

## Goal

An embedded, forward-only, advisory-locked migrator; `db.InOrg` scoping each transaction through row-level security; the `orgs` table with its `tenant_isolation` policy; the `testdb` helper; and a guard test that every table carries the policy.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | Row-level security hides other organisations' rows; inserts for another organisation are refused; every table carries the tenant policy | Plan 2 (HTTP 404 mapping, server-side permissions) |

## Design notes

pgx v5.11. `vein_app` gets data access only, through default privileges. Review the guard's `nonTenantTables` allowlist in every later plan. Tests share one database and stay independent because each creates its own organisations.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

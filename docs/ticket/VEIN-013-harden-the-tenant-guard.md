---
id: VEIN-013
title: Harden the tenant guard
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 1)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-005]
status: todo
---

# VEIN-013 — Harden the tenant guard

## Goal

The tenant guard test and `db.OpenApp` refuse every remaining way, found in VEIN-005's QA and review, that a future migration or pool could leave one organisation able to read or change another's rows, and `db.InOrg` accepts only a pool `OpenApp` has checked.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | The guard flags: rewrite rules on tenant tables; privileges (including TRUNCATE, REFERENCES, TRIGGER) reachable through any role the app role can become, not only by inheritance; a `current_org_id()` whose body, volatility, owner or security differs from migration 0001; unique, primary-key and foreign-key constraints on tenant tables that omit `org_id` unless reviewed. `OpenApp` refuses a role that owns or can become the owner of any tenant table, FORCE or not, and treats a database as migrated only when a `tenant_isolation` policy exists. `InOrg` takes only the checked pool type. | VEIN-023 (HTTP 404 and server permissions, the rest of AC-58) |

## Design notes

From VEIN-005 rounds 2 and 3 (see that ticket's QA and Feedback sections):
- Guard: read `pg_rewrite` for tenant tables; test privileges with membership across every role the app role can `SET ROLE` to; compare `current_org_id()`'s `prosrc`, `provolatile`, `prosecdef` and owner with 0001; check `pg_index` (unique) and `pg_constraint` (foreign keys) for `org_id`, with a `reviewedKeys` allowlist for keys already tied to one organisation by a composite foreign key (for example ranks' `UNIQUE (track_id, level)`); run the real guard in one session (`rolledBack`).
- Guard: flag TRUNCATE on any tenant table for the app role through any role it can become (TRUNCATE fires no row trigger, so it would bypass `units_keep_root`).
- Trigger functions: pin `search_path` on `units_keep_root` and `units_id_immutable`, and use `IS DISTINCT FROM` in `units_id_immutable` (from VEIN-006 round 3); the guard can require a pinned `search_path` on every trigger function.
- `OpenApp`: drop the `NOT relforcerowsecurity` exemption from the owner check; detect migration by the `tenant_isolation` policy.
- Typed pool: `OpenApp` returns a type that `InOrg` alone accepts; update `testdb` and every caller.
- Also: refuse the remaining invisible characters in `orgs.name`, `units.name`, `tracks.name`, `ranks.name` (and `names.Clean`) (U+200C, U+200D, U+00AD, U+034F, U+115F, U+1160, U+3164, U+2800, U+2061, U+FFA0, and the U+202A–U+202E and U+2061–U+2064 ranges) with a sweep test over U+2000–U+206F; consider closing WITH HOLD cursors when a pooled connection is released.
- A migration change here is a new migration file (0001 is in use by later tickets by then): `0005_harden_tenancy.sql`.
- Full steps and verified code: the plan, Task 1 (`docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md`).
- From VEIN-012 round 3: add a test that pins each embedded migration's SHA-256 and fails on an unpinned file (the README's "never edit an applied migration" is otherwise unenforced); update `src/server/README.md` so `OpenApp`'s check reads as it behaves after this ticket (any membership, `WITH SET FALSE` included), and name the `org_id → orgs` foreign key in rule 1's template.
- Test support (from VEIN-009 round 3): `testdb.DescribeError`'s test must prove a second, different ID stays unmasked (for example a `PgError` whose `Detail` names two different org IDs), so a version masking every UUID cannot hide a leaked organisation ID from the AC-58 same-error comparisons.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

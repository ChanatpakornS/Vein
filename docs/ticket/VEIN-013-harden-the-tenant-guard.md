---
id: VEIN-013
title: Harden the tenant guard
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 1)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-005]
status: qa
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

### Round 1

- **Commits:** `b8adf66` refactor(db): make InOrg take only the pool OpenApp checked; `7800015` feat(db): refuse the owner of a forced table, detect migration by policy, refuse held cursors; `db0b10e` feat(db): harden the tenant guard and pin trigger search_path in 0005; `55c6f27` test(db): pin every migration's SHA-256, keep a second ID unmasked, and refuse a NULL unit ID; `daaecd1` docs(server): describe OpenApp, the typed pool, the hardened guard and migration pins; `a13eeae` docs(org): reflow CreateOrg's comment (all prefixed `VEIN-013`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (db 86.4%, names 100%, org 97.6%, people 95.4%, track 95.2%, testdb 73.9%); `-race -count=3 ./internal/db/` exit 0; coverage script PASS (AC-58 pass for this ticket). `vein_test` was recreated first: the designer's throwaway copy had left migrations 0005–0007 in it, which failed the base commit in `internal/track`.
- **Items landed:** the guard (one rolled-back transaction; privileges through any role the app role is a member of; rewrite rules; `current_org_id()` pinned to 0001; keys on tenant tables carry `org_id`, with `reviewedKeys`; trigger functions pin `search_path`); `OpenApp` refuses the owner of a forced table and detects migration by the `tenant_isolation` policy, plus `OpenAppConfig`; the typed `*db.AppPool` that `InOrg` alone accepts; `InOrg` refuses a `WITH HOLD` cursor (`db.ErrOpenCursor`); `0005_harden_tenancy.sql` with the U+2000–U+206F sweep; pinned `search_path` on all seven trigger functions and `IS DISTINCT FROM` in `units_id_immutable`; SHA-256 pins for every migration (matching the plan's); the `DescribeError` second-ID test; README wording for `OpenApp` and rule 1's named foreign key.
- **Proof the checks bite:** each new guard check failed with its expected message against a clone of `vein_test` with the catalog broken (TRUNCATE through a role, SELECT on `schema_migrations` through a role, a rule on `units`, `current_org_id()` made IMMUTABLE or re-bodied, keys without `org_id`, an unpinned trigger); each "flags" case failed before its check existed; code breaks for the typed pool, `OpenAppConfig`, `SET` instead of `MEMBER`, `names.Visible`, edited/unpinned/removed migrations and an every-UUID `DescribeError` each failed the new tests.
- **QA files touched** (pool type, imports and `db.OpenAppConfig` only; no assertion changed): `db/tenancy_acceptance_test.go`, `db/tenancy_round2_acceptance_test.go`, `eligibility/acceptance_test.go`, `org/units_acceptance_test.go`, `org/units_context_acceptance_test.go`, `org/units_round2_acceptance_test.go`, `org/units_round3_acceptance_test.go`, `people/schema_acceptance_test.go`, `track/track_acceptance_test.go`, and possibly `testdb/testdb_internal_test.go`.
- **Plan deviations:** `tenantLeaks` keeps its signature and wraps a new `guardLeaks`, so QA's guard calls need no change; the foreign-key guard case uses a scratch parent table (the plan's `UNIQUE INDEX … ON units (id)` would have passed on its own leak); extra tests (more guard cases, `TestAC58InOrgTakesOnlyTheCheckedPool`, `WITH INHERIT FALSE, SET FALSE`, `TestUnitsIDImmutableRefusesANullID`, a cursor premise); two of the plan's expected lines differed (the guard flagged seven trigger functions, not six); six commits instead of one; README wording differs slightly.
- **Not done:** a held cursor is refused but left in place, so that pooled connection refuses later `InOrg` calls until it is closed; exclusion constraints stay unchecked (README says so); some other blank graphic characters (U+FE00–FE0F, U+180B–180D, U+17B4/17B5) are still accepted.

## QA

Pending.

## Feedback

None yet.

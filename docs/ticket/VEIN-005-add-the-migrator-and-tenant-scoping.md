---
id: VEIN-005
title: Add the migrator and tenant scoping
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 5)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-001, VEIN-004]
status: done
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

### Round 1

- **Commits:** `127f39f` VEIN-005 feat(db): add migrator and row-level-security tenant scoping
- **Files:** `go.mod`, `go.sum`, `internal/db/{db.go,migrate.go,migrations/0001_tenancy.sql,db_test.go,inorg_test.go,open_test.go,migrate_test.go,export_test.go}`, `internal/testdb/testdb.go`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage script PASS (AC-58 `partial`); three test binaries migrating a fresh scratch database at once recorded `0001_tenancy` once
- **Plan deviations:**
  1. `InOrg` rejects an empty, malformed or nil organisation ID with `db.ErrInvalidOrgID` before starting a transaction, without echoing the ID; the plan's code ran `fn` unscoped for all 11 bad IDs tested.
  2. `Open` returns a fixed message instead of pgx's parse error, which quotes the connection string; `Open("")` is rejected, because it connected as the superuser through `PG*` variables.
  3. The migrator closes its own session after unlocking (5-second unlock budget even after cancellation), so the advisory lock is released on every path.
  4. `testdb.Admin` no longer opens an unused app-role pool.
  5. Extra tests: `inorg_test.go`, `open_test.go`, `migrate_test.go` (lock released after success, a failed migration, cancellation, and a lock-wait timeout).
- **Not done:** detecting a database migrated by a newer binary; nil-pool and nil-`fn` guards in `InOrg` (wiring bugs that panic).

### Round 2

- **Commits:** `04c8a98` ConstraintViolated empty name; `c789b4a` refuse an app pool row-level security does not restrict; `e522cbb` fail a migration that ends the migrator's transaction; `4bb9b7a` guard views, SECURITY DEFINER functions and policy shape; `e2e1fa1` revoke legacy privileges in 0001 and refuse blank org names; `2a7df89` pin toolchain go1.25.14
- **Checks:** a failing test first for each change; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (db 83.2%, testdb 64.3%); coverage script PASS, AC-58 105 passing tests
- **Plan deviations:** `0001_tenancy.sql` amended in place (nothing released) and `vein_test` recreated once; `OpenApp` also refuses a privileged `session_user` and a role with the privileges of an RLS table's owner; the migrator also compares transaction IDs, so `COMMIT; BEGIN;` is caught; the guard flags stale allowlist entries; name check written `name ~ '[^[:space:]]'`
- **Not done:** a second permissive policy is not flagged; the guard checks only schema public; non-ASCII spaces pass the name check

### Round 3

- **Commits:** `8320477` guard tenant policy expressions, other permissive policies and unrestricted privileges; `7f1fb79` refuse an app role that can SET ROLE to a privileged role, and an unmigrated database; `e528df3` refuse org names of only Unicode spaces; `b9406f5` pin the row-level security message and the empty-URL refusal in tests
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (db 87.3%); `go test -race -count=3 ./internal/db/ ./internal/testdb/` exit 0 with no scratch objects left; coverage script PASS, AC-58 160 passing tests; `vein_test` recreated once after the 0001 change. Mutation checks: removing the policy-command check, using `'USAGE'` instead of `'MEMBER'`, and removing the empty-URL guard each fail their tests.
- **Plan deviations:** the guard compares policy expressions with the session's own deparse of `(org_id = current_org_id())`; allowlists keyed by `schema.name`; new `db.ErrNotMigrated`; the name check strips 23 Unicode space characters, proven under the C locale.

## QA

### Round 1 — PASS

- **Inputs:** `sql-tester` case list for `0001_tenancy.sql` (54 cases: premises, no organisation, malformed setting, reads, writes, savepoint scope, `current_org_id()`, grants).
- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `go test -race -count=5 ./internal/db/` exit 0 with no leftovers; coverage script exit 0. `go test -race -count=1 -cover ./...` exits 1 only because the go1.25.0 toolchain lacks the `covdata` tool (for `internal/testdb`, which has no tests); the same command on go1.25.1 exits 0.
- **Tests added:** `internal/db/tenancy_acceptance_test.go`, commit `b552e45`: 8 functions, 61 subtests, all `AC-58/...`, every write in a rolled-back transaction.

| AC | Tests | Result |
|---|---|---|
| AC-58 (database part) | premises; no organisation on a fresh connection and after a transaction-local set ended; malformed settings fail with 22P02; each organisation reads only its own row; writes reach only its own row (inserting another organisation's existing ID is refused by the policy, not reported as a duplicate key); savepoint scope; `current_org_id()`; the app role has data access only (DDL, TRUNCATE, policy and function changes refused); plus the developer's `TestAC58*` — 75 results | pass |

- **Coverage check:** PASS — AC-58 `partial` (HTTP 404 and permissions deferred to Plan 2). **Line coverage:** db 85.0%, eligibility 96.1%, httpapi 100.0%, org 98.8%.
- **Notes:** a tab-only organisation name passes `btrim(name) <> ''`; the guard test checks only tables and only that a policy of that name exists; `ErrNotFound` is not yet used.

### Round 2 — FAIL

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 at `2a7df89`, exit 1 with QA's tests (only the second-permissive-policy test fails, in all of 5 repeated runs); coverage script exit 1
- **Tests added:** `internal/db/tenancy_round2_acceptance_test.go`, commit `f763f42`: OpenApp refuses a superuser taken from `PG*` variables; guard flags further shapes (single-command policies, SECURITY DEFINER procedure, `schema_migrations` granted to PUBLIC, a reviewed view without `security_invoker`, a partition without a policy); the migrated database gives the app role no schema or history privileges; every way a migration can end its transaction; `ConstraintViolated("")` on real errors; whitespace-only names refused on update; and the failing `TestAC58TenantGuardFlagsASecondPermissivePolicy`.

| AC | Tests | Result |
|---|---|---|
| AC-58, round 1 and round 2 fixes | all `TestAC58*` except the one below | pass (128) |
| AC-58, second permissive policy | `TestAC58TenantGuardFlagsASecondPermissivePolicy/*` | **fail** (3) |

- **Blocking:** with a correct `tenant_isolation` plus `CREATE POLICY x ON t USING (true)` (or `FOR SELECT TO vein_app USING (true)`), `vein_app` in organisation A reads organisation B's row, and the guard reports no leak, because it reads only the `tenant_isolation` policy.
- **Notes:** `tenant_isolation USING (true) WITH CHECK (true)` passes the guard; `OpenApp` accepts a NOINHERIT member of `vein`, which can `SET ROLE vein`; names of only U+00A0, U+0085, U+202F or U+2007 pass the name check.
- **Line coverage:** db 85.6%, eligibility 96.1%, httpapi 100.0%, org 98.8%, testdb 64.3%.

### Round 3 — FAIL

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` repeat exit 0; leftover check identical to the baseline; coverage script exit 0 (AC-58 `partial`, 160 tests). QA's earlier test files are unchanged and `TestAC58TenantGuardFlagsASecondPermissivePolicy` passes.
- **Probes as `vein_app` in organisation A** (ON CONFLICT, MERGE, UPDATE … FROM, DELETE … RETURNING, SELECT … FOR UPDATE, COPY TO) all stayed within A; COPY FROM refused.
- **Tests added:** none (findings come from probes in rolled-back transactions; QA stopped probing after a safety classifier interrupted one response).
- **Blocking** (each needs a future migration to add the object; none exists in the current schema):
  1. The guard ignores rewrite rules; a rule's action runs as the table owner, so a rule reading the table returned B's row to A.
  2. The guard checks privileges with `has_table_privilege` (inheritance only); TRUNCATE granted to a role `vein_app` can only `SET ROLE` to passes both the guard and `OpenApp`.
  3. `OpenApp`'s owner check skips FORCE row-level security tables, but an owner can still disable RLS; an app-owned FORCE table let `vein_app` read B's row.
  4. The guard never checks `current_org_id()` itself; redefined as IMMUTABLE, a cached plan returned A's row to B while the policy text still matched.
- **Notes:** a foreign key between tenant tables without `org_id` lets A point at B's row and learn whether an ID exists; a WITH HOLD cursor declared in A's `InOrg` survives on a pooled connection into B's; more invisible characters (U+200C, U+200D, U+00AD, U+034F, U+115F, U+1160, U+3164, U+2800, U+2061, U+FFA0) pass the name check.
- **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 98.8%, testdb 64.3%.

## Feedback

### Round 1 — 2026-10-03

- **Blocking:**
  1. `db.go`: pgconn merges `PG*` environment variables into a URL that omits the user, so the app pool can connect as a role row-level security does not apply to, and nothing checks the role. Add an app-pool constructor that refuses a superuser or BYPASSRLS role; use it in `testdb.New` (and the server in VEIN-011).
  2. `db_test.go` guard: checks only relkinds `r` and `p`. A view (runs as its superuser owner), materialized view or foreign table would leak every organisation's rows, and so would a `SECURITY DEFINER` function. Check `v`, `m`, `f` against a reviewed allowlist (views need `security_invoker`), assert no `prosecdef` function in `public`, and check the policy is `FOR ALL` with `USING` and `WITH CHECK`. (QA raised the same gap.)
  3. `migrate.go`: a migration file containing its own `COMMIT` or `ROLLBACK` is applied partially and still recorded. Check the transaction is still open before recording the version, and test that the embedded files contain no transaction control.
  4. `0001_tenancy.sql`: `vein_app` is kept out of `schema_migrations` only by creation order. `REVOKE ALL ON schema_migrations FROM vein_app`, and make the guard assert the privilege is absent rather than skipping the table.
  5. `db.go`: `ConstraintViolated(err, "")` is true for any `PgError` without a constraint name (such as an RLS refusal). Reject an empty name.
- **Non-blocking** (applied in round 2, since a round runs):
  - `REVOKE CREATE ON SCHEMA public FROM PUBLIC` in `0001_tenancy.sql`, so the comment holds on databases created before PostgreSQL 15.
  - `orgs.name` must reject whitespace-only names (tabs, newlines), not only spaces; later tables copy this check.
  - Pin a Go 1.25 toolchain that ships `covdata`, so QA's `-cover` command exits 0.
- **Not applied:** deleting the unused `ErrNotFound` (VEIN-006 uses it); `FORCE ROW LEVEL SECURITY` (would require `BYPASSRLS` for owner backfills).

### Round 2 — 2026-10-03

- **Blocking:**
  1. Guard: it reads only the `tenant_isolation` policy's shape. A second permissive policy (ORed with it) or `tenant_isolation USING (true)` passes. Check both expressions compare `org_id` (or `orgs.id`) with `current_org_id()`, and flag any other permissive policy on a tenant table. Makes QA's failing test pass. (QA and review)
  2. `OpenApp`: membership is tested with `pg_has_role(..., 'USAGE')` and superuser and BYPASSRLS are read off the login role only, so a role that can `SET ROLE` into a superuser, a BYPASSRLS role, or a NOINHERIT membership of the owner is accepted. Test with `'MEMBER'` across every role the session can become. (review and QA)
  3. Guard: on tenant tables it never checks TRUNCATE, REFERENCES or TRIGGER for the app role; row-level security restricts none of them (TRUNCATE would wipe every organisation). Flag them, including column-level REFERENCES. (review)
- **Non-blocking** (applied in round 3, since a round runs):
  - `TestAC58InOrgRejectsRowsForAnotherOrganisation`: SQLSTATE 42501 also means "permission denied"; also require the row-level security message.
  - Guard: scan every non-system schema, not only `public`.
  - Guard: add a case with both clauses but the wrong command, so the command check is pinned.
  - `OpenApp`: fail closed when no table has row-level security yet (Migrate has not run).
  - `open_test.go`: derive the `PG*` values from the admin pool and assert the empty-URL message, so the test cannot pass by failing to connect.
  - `orgs.name`: also refuse names of only non-breaking or zero-width spaces.
- **Not applied:** making `InOrg` accept only a pool type that `OpenApp` returns (a typed `AppPool`). It changes the signature every later ticket and test helper uses; decide in Plan 2, when the server wires its pools.

### Round 3 — 2026-10-03

- **Review:** found no way for one organisation to read or write another's rows in the current code. Findings: the guard does not check unique, primary-key or foreign-key constraints that omit `org_id` (they run as the owner); `ErrNotMigrated` passes if any unrelated row-level security table exists (check for a `tenant_isolation` policy instead); the guard does not verify `current_org_id()`'s body, volatility or security; more invisible characters pass the name check; the real guard should run in one session (`rolledBack`).
- **Blocking:** QA round 3 findings 1–4, and the review's `ErrNotMigrated` finding.
- **Status:** `blocked` after three rounds. Escalated to the product owner on 2026-10-03.

### Decision — 2026-10-04

- The product owner chose option (a): VEIN-005 is done with AC-58's database part proven (160 tests) and no known cross-organisation path in the current schema.
- The remaining guard hardening (QA round 3 findings 1–4, the review's round 3 findings, and the typed pool for `InOrg`) moves to VEIN-013, the first ticket of Plan 2.
- Source: [2026-10-04-m1-gate-waiver.md](../raw/2026-10-04-m1-gate-waiver.md).

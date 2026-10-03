---
id: VEIN-005
title: Add the migrator and tenant scoping
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 5)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-001, VEIN-004]
status: feedback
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

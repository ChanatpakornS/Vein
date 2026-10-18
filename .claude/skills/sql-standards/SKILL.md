---
name: sql-standards
description: SQL standards for this repository - the tenancy rules every
  migration follows, forward-only migration files, named constraints,
  row-level security, and the reviewed exceptions the tenant guard pins.
  Load before creating or modifying any .sql file.
---

# SQL Standards

Load this file when creating or modifying `.sql` files.

The canonical rules are the **Tenancy rules** in `src/server/README.md`.
Read that section before writing a migration; where this file and the
README differ, the README wins and this file is the one to fix. This file is
the checklist.

## Migrations

- Forward-only. Never edit a file a database may have applied: a fix is a
  new file in `src/server/internal/db/migrations/`, numbered after the last
  (`0011_<topic>.sql`).
- Add the new file's SHA-256 to `migrationPins` in
  `internal/db/migration_pins_test.go` (`shasum -a 256 <file>`). A pin never
  changes.
- No top-level `BEGIN`, `COMMIT`, `ROLLBACK`, `END`, `ABORT`,
  `START TRANSACTION` or `PREPARE TRANSACTION`, and no statement that cannot
  run in a transaction block, such as `CREATE INDEX CONCURRENTLY`.
- Start the file with a comment that says what it adds and why, citing the
  AC it serves.

## Tenant tables

- `org_id uuid NOT NULL DEFAULT current_org_id() CONSTRAINT <table>_org_id_fkey REFERENCES orgs (id)`.
- Entity IDs are `id uuid NOT NULL DEFAULT gen_random_uuid()`, never a
  sequence. The primary key is `(org_id, id)`.
- Every primary key, unique constraint and unique index leads with
  `org_id`; every other foreign key is composite with it and named:
  `CONSTRAINT x_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id)`.
- Name every constraint a store maps to an error, and give a trigger's
  `RAISE` a `CONSTRAINT`.
- `ALTER TABLE t ENABLE ROW LEVEL SECURITY;` and exactly the
  `tenant_isolation` policy from the README, `USING` and `WITH CHECK`
  both `org_id = current_org_id()`. No other permissive policy.
- A name column uses `CHECK (public.name_has_visible_char(name))` and
  `CHECK (char_length(name) <= 200)`.
- A table that holds no organisation's data goes in the guard's
  `nonTenantTables`, and its migration runs `REVOKE ALL ON <table> FROM vein_app`.
- An append-only table revokes `UPDATE, DELETE` from `vein_app`, refuses
  both in a trigger, and goes in the guard's `appendOnlyTables`. The one
  change `audit_events` takes is an erasure's (migration 0025, AC-65).

## Functions and triggers

- No `SECURITY DEFINER` function unless it is reviewed into the guard's
  `reviewedDefiners`: `LANGUAGE sql STABLE`, or `VOLATILE` only for one
  reviewed to write (`writes` in its entry),
  `SET search_path = pg_catalog, pg_temp`, every table named with its
  schema, `REVOKE ALL … FROM PUBLIC` and `GRANT EXECUTE … TO vein_app`, and
  returning no more than its purpose needs. The guard pins its body.
- Every trigger function sets `search_path = pg_catalog, pg_temp` and names
  every table, and `public.current_org_id()`, with its schema.
- A trigger that refuses a row is a `BEFORE` row trigger; one that must wait
  for commit is a deferred constraint trigger that refuses another
  organisation's row rather than read it as absent.
- Views have `security_invoker` and are reviewed into `reviewedRelations`.

## Check

Run `go test ./internal/db/` from `src/server/`. The guard
(`TestAC58EveryTableHasTheTenantPolicy`) and the pin test must pass; the
README lists what the guard does not check, which the review checks by hand.

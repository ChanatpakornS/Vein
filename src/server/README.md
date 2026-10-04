# Vein server

The Vein API: a Go module backed by PostgreSQL. The design is in
[`docs/stories/2026-10-03-vein-m1-design.md`](../../docs/stories/2026-10-03-vein-m1-design.md)
and the delivery sequence in
[`docs/plans/2026-10-03-vein-m1-roadmap.md`](../../docs/plans/2026-10-03-vein-m1-roadmap.md).

## Run it

Requires Go 1.25 or newer and PostgreSQL 16 or newer on `127.0.0.1:55432`.
With an older Go, the default `GOTOOLCHAIN=auto` downloads the toolchain
`go.mod` names. Run every command from `src/server/`.

Start PostgreSQL 17 with Docker, or see [Without Docker](#without-docker),
then run the unit and database tests:

```sh
docker compose up -d --wait
go test -race ./...
```

Apply the migrations as the schema owner, then serve as the application
role on `VEIN_ADDR`, which defaults to `:8080`:

```sh
export VEIN_MIGRATE_URL='postgres://vein:vein@localhost:55432/vein?sslmode=disable'
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
go run ./cmd/vein-api migrate
go run ./cmd/vein-api
```

From another terminal, `curl localhost:8080/healthz` answers
`{"status":"ok"}`.

`vein-api` with no argument serves, and `vein-api migrate` migrates; it
refuses any other argument. Serving never migrates. It connects through
`db.OpenApp`, which refuses a role that row-level security does not
restrict (a superuser, a role with `BYPASSRLS`, the owner of a table with
row-level security, or a role that can `SET ROLE` to one of these), and a
database that has not been migrated. On SIGINT or SIGTERM it stops
accepting connections and waits up to 10 seconds for requests in flight; a
second signal ends it at once.

### Without Docker

Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
`dev/initdb/01-roles.sql` create:
- the superuser `vein`, with password `vein`, which owns the schema;
- the login role `vein_app`, with password `vein_app`;
- the databases `vein` and `vein_test`, owned by `vein`, in the UTF8
  encoding the migrations' name checks need.

To create one in a directory of your own, run these as yourself, not as
root. They need only a POSIX shell and PostgreSQL's own programs, so they
are the same on macOS and Linux. If your shell does not find `initdb` or
`pg_ctl`, add your PostgreSQL installation's `bin` directory to `PATH`.

```sh
export PGDATA="$HOME/.vein-pg"
echo vein > "$PGDATA.pw"
initdb -U vein --pwfile="$PGDATA.pw" -A scram-sha-256 -E UTF8 --locale=C \
  -c port=55432 -c listen_addresses=127.0.0.1 -c unix_socket_directories="$PGDATA"
rm "$PGDATA.pw"
pg_ctl -l "$PGDATA/server.log" start
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d postgres -c 'CREATE DATABASE vein'
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -v ON_ERROR_STOP=1 -f dev/initdb/01-roles.sql
```

`initdb` and `pg_ctl` read `PGDATA`. With it set, `pg_ctl stop` stops the
server, and the `pg_ctl` line above starts it again.

To use a server you already run on `127.0.0.1:55432` instead, run these as
one of its superusers, then the last command above:

```sql
CREATE ROLE vein SUPERUSER LOGIN PASSWORD 'vein';
CREATE DATABASE vein OWNER vein;
```

### Test database

The tests use the `vein_test` database. Each package's test binary
migrates it on first use, as `vein`. To use another server, set
`VEIN_TEST_ADMIN_URL`, the schema owner, which defaults to
`postgres://vein:vein@localhost:55432/vein_test?sslmode=disable`, and
`VEIN_TEST_APP_URL`, the application role, which defaults to
`postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable`.
Both must be `postgres://` URLs with a user, and the owner must be a
superuser: some tests create scratch databases, roles and a foreign data
wrapper.

To start again from an empty test database:

```sh
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c 'CREATE DATABASE vein_test OWNER vein'
```

With Docker, `docker compose down -v` resets everything.

## Layout

| Path | Holds |
|---|---|
| `cmd/vein-api` | The server binary: serve (no argument) and `migrate` |
| `internal/httpapi` | HTTP handlers; so far only `GET /healthz` |
| `internal/db` | Connections (`Open`, `OpenApp`), `Migrate`, tenant scoping (`InOrg`), and the store helpers `CheckID`, `InSavepoint`, `ConstraintViolated` and `ErrNotFound` |
| `internal/db/migrations` | Forward-only SQL migrations, applied in name order |
| `internal/names` | Cleaning and checking the names every store takes |
| `internal/org` | Organisations, the unit tree, trading boundaries |
| `internal/track` | Profession tracks and rank ladders |
| `internal/people` | Staff and unit memberships |
| `internal/eligibility` | Who may book a shift (structural checks) |
| `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
| `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |

## Tenancy rules

All organisations share one database, and PostgreSQL row-level security
keeps each to its own rows (AC-58). Every migration and every store follows
these rules.

**Tables.** In every tenant table:

1. The column `org_id uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id)`.
   `current_org_id()` is the organisation `db.InOrg` set for the
   transaction, and NULL outside one. In `orgs` itself, `id` plays the part
   of `org_id`.
2. Every primary key, unique constraint and unique index starts with
   `org_id`, and an entity's primary key is `(org_id, id)`. A key on `id`
   alone would tell one organisation, through a duplicate-key error, that
   another has that ID.
3. Every other foreign key is composite with `org_id`, and named, such as
   `CONSTRAINT units_parent_fk FOREIGN KEY (org_id, parent_id) REFERENCES units (org_id, id)`,
   so a row reaches only rows of its own organisation.
4. Row-level security is on, with this policy and no other permissive one:

   ```sql
   ALTER TABLE t ENABLE ROW LEVEL SECURITY;
   CREATE POLICY tenant_isolation ON t
       USING (org_id = current_org_id())
       WITH CHECK (org_id = current_org_id());
   ```

   It is enabled, not forced, so the table's owner bypasses it. That is why
   the server connects as `vein_app` and `db.OpenApp` refuses the owner.
5. `vein_app` holds `SELECT`, `INSERT`, `UPDATE` and `DELETE`, from the
   default privileges in `0001_tenancy.sql`, and never `TRUNCATE`,
   `REFERENCES` or `TRIGGER`, which row-level security does not restrict.
6. No function is `SECURITY DEFINER`, and every view has
   `security_invoker`; otherwise it reads tables as its owner. A trigger
   function that reads a table names it with its schema, as
   `persons_home_required` does.

`TestAC58EveryTableHasTheTenantPolicy`, in `internal/db/db_test.go`, fails
on a table without the policy of rule 4, or on which `vein_app` holds
`TRUNCATE`, `REFERENCES` or `TRIGGER`, and on any `SECURITY DEFINER`
function. It also fails on a view, materialized view or foreign table
missing from `reviewedRelations`, and on a view without `security_invoker`.
A table that holds no organisation's data goes in `nonTenantTables`
instead, and `vein_app` must hold no privilege on it. Review every entry in
either list, and rules 1 to 3, which the test does not check.

**Migrations** are forward-only. Each file in `internal/db/migrations` runs
once, in name order, in its own transaction, and `schema_migrations`
records it by name. An applied file never runs again, so a fix is always a
new file, numbered after the last, such as `0005_<topic>.sql`. A file must
not contain `BEGIN`, `COMMIT` or `ROLLBACK`.

**Stores.**

7. Query tenant tables only inside `db.InOrg`, through the `pgx.Tx` it
   gives the store. Never set `org_id`, or compare it with an ID of your
   own: the default fills it and the policy filters it.
8. Check every ID with `db.CheckID` before any query. A malformed or nil
   UUID then returns `db.ErrNotFound` without reaching PostgreSQL, whose
   failed cast would abort the caller's transaction.
9. Another organisation's row reads exactly as a missing one: the same
   `db.ErrNotFound`, with the same text apart from the ID. Let row-level
   security decide whether a row exists, by selecting it.
10. Run every write the database may refuse inside `db.InSavepoint`, so a
    refusal undoes only that write and the caller's transaction stays
    usable. Map the refusal to the package's own error with
    `db.ConstraintViolated`, which matches the constraint's name, so name
    every constraint a store reads, and give a trigger's `RAISE` a
    `CONSTRAINT`. Never pass the refusal on: its detail repeats the row's
    values.
11. Clean every name with `names.Clean`. Each name column has the same
    rules: the visible-character check from `0001_tenancy.sql` and
    `char_length(name) <= 200` (`names.MaxLength`).

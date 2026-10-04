# Vein server

The Vein API: a Go module backed by PostgreSQL. The design is in
[`docs/stories/2026-10-03-vein-m1-design.md`](../../docs/stories/2026-10-03-vein-m1-design.md)
and the delivery sequence in
[`docs/plans/2026-10-03-vein-m1-roadmap.md`](../../docs/plans/2026-10-03-vein-m1-roadmap.md).

## Run it

Requires Go 1.25 or newer and PostgreSQL 16 or newer on `127.0.0.1:55432`.
From Go 1.21 on, the default `GOTOOLCHAIN=auto` downloads the toolchain
`go.mod` names if yours is older. Run every command from `src/server/`.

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
database in which no table has row-level security yet. `OpenApp` cannot
tell whether every migration has run, so run `migrate` first. On SIGINT or
SIGTERM the server stops accepting connections and waits up to 10 seconds
for requests in flight; a second signal ends it at once.

### Without Docker

Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
`dev/initdb/01-roles.sql` create:
- the superuser `vein`, with password `vein`, which owns the schema;
- the login role `vein_app`, with password `vein_app`, which the
  migrations grant privileges to by name;
- the databases `vein` and `vein_test`, owned by `vein`, in the UTF8
  encoding the migrations' name checks need.

These passwords are public. Use them only for local development, on a
server that holds nothing else. On any other server, give `vein` and
`vein_app` passwords of your own, and set `VEIN_MIGRATE_URL`,
`VEIN_DATABASE_URL`, `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL` to
match.

To create such a server in a directory of your own, run these as yourself,
not as root. They need only a POSIX shell and PostgreSQL's own programs,
so they are the same on macOS and Linux. If your shell does not find
`initdb` or `pg_ctl`, add your PostgreSQL installation's `bin` directory
to `PATH`.

```sh
VEIN_PG="$HOME/.vein-pg"
echo vein > "$VEIN_PG.pw"
initdb -D "$VEIN_PG" -U vein --pwfile="$VEIN_PG.pw" -A scram-sha-256 -E UTF8 --locale=C \
  -c port=55432 -c listen_addresses=127.0.0.1 -c unix_socket_directories="$VEIN_PG"
rm "$VEIN_PG.pw"
pg_ctl -D "$VEIN_PG" -l "$VEIN_PG/server.log" start
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d postgres -c 'CREATE DATABASE vein'
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -v ON_ERROR_STOP=1 -f dev/initdb/01-roles.sql
```

To stop that server, run `pg_ctl -D "$HOME/.vein-pg" stop`; to start it
again, `pg_ctl -D "$HOME/.vein-pg" -l "$HOME/.vein-pg/server.log" start`.

To use a server you already run on `127.0.0.1:55432` instead, run these as
one of its superusers, then the last command above:

```sql
CREATE ROLE vein SUPERUSER LOGIN PASSWORD 'vein';
CREATE DATABASE vein OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0;
```

Like `01-roles.sql` for `vein_test`, this makes `vein` UTF8, with the C
locale every platform has, whatever the server's defaults.

### Test database

The tests use the `vein_test` database, which each package's test binary
migrates on first use. They connect as the schema owner through
`VEIN_TEST_ADMIN_URL`, which defaults to
`postgres://vein:vein@localhost:55432/vein_test?sslmode=disable`, and as
the application role through `VEIN_TEST_APP_URL`, which defaults to
`postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable`.
Both must be `postgres://` or `postgresql://` URLs with a user, and the
owner must be a superuser.

Some tests create databases and roles named `vein_scratch_…`, superuser
and `BYPASSRLS` roles among them, and drop each when the test ends. A
killed run leaves them behind: the `cmd/vein-api` tests drop their own
scratch databases once over an hour old, if the `VEIN_TEST_ADMIN_URL` role
owns them, but nothing drops the others or the roles. Run the tests only
on a server you can lose.

To start again from an empty test database:

```sh
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c "CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"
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
keeps each to its own rows (AC-58). The migrations and stores follow these
rules; where the code departs from one, the rule names the exception.

**Tables.** In every tenant table:

1. The column `org_id uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id)`.
   `current_org_id()` is the organisation `db.InOrg` set for the
   transaction, and NULL outside one. An entity's ID is
   `id uuid NOT NULL DEFAULT gen_random_uuid()`, never a number from a
   sequence: every organisation would share the sequence, and its gaps
   would show each the others' inserts. `db.CheckID` takes only UUIDs. In
   `orgs` itself, `id` plays the part of `org_id`, and has no default:
   `CreateOrg` sets it.
2. Every primary key, unique constraint and unique index starts with
   `org_id`, every exclusion constraint compares `org_id WITH =`, and an
   entity's primary key is `(org_id, id)`. A key on `id` alone would tell
   one organisation, through a duplicate-key error, that another has that
   ID.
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
   function names each table it reads, and `public.current_org_id()`, with
   their schema, so that nothing earlier in the session's `search_path`,
   such as a temporary table, stands in for them. A trigger that refuses a
   row is a `BEFORE` row trigger, which runs ahead of the key and
   foreign-key checks, so it refuses alike whichever ID the row names. A
   check that must wait for the end of the transaction is a deferred
   constraint trigger instead; if it reads tenant tables, it refuses a row
   of another organisation rather than read it as absent, as
   `persons_home_required` does.

`TestAC58EveryTableHasTheTenantPolicy`, in `internal/db/db_test.go`,
checks every table, view, materialized view, foreign table and function
outside PostgreSQL's own schemas. It fails on a table that lacks row-level
security or the policy of rule 4, has another permissive policy, or on
which `vein_app` holds `TRUNCATE`, `REFERENCES` or `TRIGGER`; on a
`SECURITY DEFINER` function; on a view, materialized view or foreign table
missing from `reviewedRelations`; and on a listed view without
`security_invoker`. A materialized view or foreign table can carry neither
`security_invoker` nor row-level security, so list one only if it holds no
organisation's rows or `vein_app` cannot read it. A table that holds no
organisation's data goes in `nonTenantTables` instead, and its migration
runs `REVOKE ALL ON <table> FROM vein_app`, because the default privileges
of rule 5 grant `vein_app` DML on every new table; the test fails if
`vein_app` holds any privilege on it. Both lists are keyed
`<schema>.<name>`, such as `public.schema_migrations`. The test does not
check rules 1 to 3, that `vein_app` holds the privileges of rule 5, or
rule 6's schema names and trigger conventions: review those, and every
entry in either list.

**Migrations** are forward-only. `db.Migrate` runs each file in
`internal/db/migrations` that `schema_migrations` does not list, in name
order, each in its own transaction, and records it there by its name
without `.sql`, such as `0001_tenancy`. It never runs or checks an applied
file again, so editing one changes nothing: a fix is always a new file,
numbered after the last, such as `0005_<topic>.sql`. A file must not
contain a top-level `BEGIN`, `START TRANSACTION`, `COMMIT`, `END`,
`ROLLBACK`, `ABORT` or `PREPARE TRANSACTION`, which
`TestEmbeddedMigrationsHaveNoTransactionControl` fails on (`BEGIN … END`
in a dollar-quoted body, such as a PL/pgSQL function's, is fine), nor a
statement that cannot run in a transaction block, such as
`CREATE INDEX CONCURRENTLY`.

**Stores.**

7. Query tenant tables only inside `db.InOrg`, through the `pgx.Tx` it
   gives the store. Never set `org_id`, or compare it with an ID of your
   own: the default fills it and the policy filters it. The exception is
   `orgs.id`: `CreateOrg` sets it, and `org.lockOrg` writes it back
   unchanged to lock the organisation's row.
8. Check every ID with `db.CheckID` before any query. A malformed or nil
   UUID then returns `db.ErrNotFound` without reaching PostgreSQL, whose
   failed cast would abort the caller's transaction.
9. Another organisation's row reads exactly as a missing one: the same
   `db.ErrNotFound`, with the same text apart from the ID. Let row-level
   security decide whether a row exists, by selecting it.
10. In the caller's transaction, run every write the database may refuse
    inside `db.InSavepoint`, so a refusal undoes only that write and the
    transaction stays usable. Only `org.lockOrg` writes outside one, so
    that a refused write, which rolls back only its savepoint, does not
    release the organisation's lock; `CreateOrg` runs a transaction of its
    own. Map every refusal a store expects to the package's own error with
    `db.ConstraintViolated`, which matches the constraint's name, so name
    every constraint a store reads, and give a trigger's `RAISE` a
    `CONSTRAINT`. `CreateOrg` is the exception: it maps none, and passes
    its inserts' errors on, wrapped. An error a store passes on unmapped,
    there or from the last arm of its mapper, may repeat the row's values:
    log it, and never show it to a client. An unmapped refusal is a bug.
11. Clean every name with `names.Clean`. Each name column has the same
    rules: the visible-character check from `0001_tenancy.sql` and
    `char_length(name) <= 200` (`names.MaxLength`).

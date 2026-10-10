# Running Vein

How Vein is checked, built, hosted, backed up and watched, for the Stage 1
pilot (AC-60, AC-62). The plan is
[`docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md`](../../docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md).

Steps marked **(human)** touch real accounts, money, DNS or secrets. No
agent runs them; a person with the credentials does, and records the
result where the step says.

## Database roles

Production has no superuser. `sql/roles.sql` creates, as a role with only
`CREATEROLE` and `CREATEDB`, such as a managed server's admin user:

- the owner (`vein_owner` by default), which owns the database and runs
  `vein-api migrate`, with no `SUPERUSER`, `CREATEDB`, `CREATEROLE` or
  `BYPASSRLS`;
- `vein_app`, which `vein-api` serves as, and which row-level security
  restricts (AC-58);
- the database (`vein` by default), UTF8 with the C locale, which only
  these two roles may connect to.

**(human)** Run it once, with psql 16 or newer against a PostgreSQL 16 or
newer server, with the passwords from the secret store in the
environment, never on the command line. An empty password is refused.
`CREATE ROLE` carries the passwords in its text, so a server that logs
DDL (`log_statement = ddl` or `all`) writes them to its log: turn that
off for the run, or change both passwords after it with `\password`,
which sends only a hash.

```sh
VEIN_OWNER_PASSWORD=... VEIN_APP_PASSWORD=... \
  psql "postgres://<admin>@<host>:5432/postgres?sslmode=verify-full" \
  -v ON_ERROR_STOP=1 -f src/deploy/sql/roles.sql
```

A role or database that already exists is left as it is. To change a
password, run `\password <role>` in psql as the admin. Before it changes
anything, the script stops with an error and a non-zero exit if the owner
or `vein_app` already exists with `SUPERUSER`, `CREATEDB`, `CREATEROLE`,
`REPLICATION` or `BYPASSRLS`, or without `LOGIN`, or if the database
already exists and the owner does not own it. Correct the role with
`ALTER ROLE` or the database with `ALTER DATABASE … OWNER TO`, and run it
again.

`TestAC58TheProductionRolesNeedNoSuperuser` runs the script as such an
admin, migrates as the owner and opens the database as `vein_app`;
`TestAC58TheRolesScriptRefusesWhatItCannotTrust` checks the refusals.

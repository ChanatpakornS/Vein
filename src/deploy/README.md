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

## Backups

`backup.sh` dumps the database, as the owner, into `VEIN_BACKUP_DIR`
(default `/var/backups/vein`) as `vein-<UTC time>.dump`, in pg_dump's
custom format, readable only by its owner. It keeps the newest
`VEIN_BACKUP_KEEP` (default 7) and hands each new dump to the program
`VEIN_BACKUP_UPLOAD` names, if set, which copies it to storage in the same
region (AC-62). A failed dump leaves no file and exits non-zero, so the
timer's unit fails and the failure shows in the journal. A dump counts
toward the kept ones only once `pg_restore --list` reads it, so a broken
dump never pushes a good one out. A run that is stopped (SIGTERM, SIGINT,
SIGHUP) removes its `.partial` file, and each run first removes any
`vein-*.dump.partial` an earlier, killed run left. When the upload fails,
`backup.sh` exits with the upload's code and names the dump it kept.
`VEIN_BACKUP_KEEP` is a whole number of at least 1, with no leading zero.

The retention is a parameter, not yet the user's decision (open question 5
in `docs/raw/2026-10-10-plan-6-open-questions-defaults.md`): 7 dumps on the
server is the recommended default. Any PDPA or hospital rule on keeping
deleted personal data in backups would shorten it. **(human)** Once the
user answers, set `VEIN_BACKUP_KEEP` to the agreed count on the server.

`restore.sh DUMP` restores a dump into an empty database, as the role that
owned the dumped one; it refuses a database that holds anything: a
relation, function, type or extension outside the system schemas, or a
schema other than an empty `public`. Then run
`vein-api migrate` on it, in case the dump is older than the release.

Passwords never go in a URL here: libpq and pgx both read them from the
file `PGPASSFILE` names (`host:port:database:user:password`, mode 0600).

`TestAC60ABackupRestoresIntoAnEmptyDatabase` makes a production-shaped
database with `sql/roles.sql`, backs it up, restores it into a second one,
and serves that as `vein_app`.

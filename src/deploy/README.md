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

## HTTPS

`vein-api` terminates TLS itself, with no proxy in front: with
`VEIN_TLS_CACHE_DIR` set it gets a Let's Encrypt certificate for each
organisation's address, `<slug>.<base domain>`, the first time someone
opens it, and renews it before it expires. It listens on `:443` for HTTPS
and on `:80` for Let's Encrypt's challenges, sending every other request
to HTTPS. A name that is not an organisation's address gets no
certificate, so wildcard DNS cannot make it spend the domain's quota.
Every HTTPS answer carries `Strict-Transport-Security: max-age=63072000`.

DNS needs one wildcard record, `*.<base domain>`, pointing at the server
(see Hosting). A new organisation needs no DNS or certificate step:
`vein-api create-org`, then open its address.

Let's Encrypt is not yet the user's decision (open question 8 in
`docs/raw/2026-10-10-plan-6-open-questions-defaults.md`). Until it is,
leave `VEIN_TLS_CACHE_DIR` unset on any real server.

**(human)** Once the user approves Let's Encrypt, turn HTTPS on:

1. Set `VEIN_TLS_CACHE_DIR` to a directory that survives restarts and only
   the serving user can read, `VEIN_ACME_EMAIL` to the operator's address,
   and `VEIN_ACME_DIRECTORY` to Let's Encrypt's staging directory,
   `https://acme-staging-v02.api.letsencrypt.org/directory`. Restart, and
   check that `curl -k https://<slug>.<base domain>/healthz` answers.
2. Unset `VEIN_ACME_DIRECTORY`, delete the cache directory's contents and
   restart. Check that `https://<slug>.<base domain>/healthz` answers with
   no `-k`, and record the date of the approval and of this step in the
   go-live record.

`TestServeTLSOnServesHTTPSWithHSTSAndSendsHTTPThere` serves a self-signed
certificate and checks HSTS and the redirect;
`TestServeOverHTTPSRefusesACertificateForAnUnknownAddress` checks that a
name with no organisation fails the handshake before any certificate
authority is asked. No test contacts Let's Encrypt.

## Release

`build-release.sh amd64|arm64` builds, from a clean checkout, the app's
export and a static `vein-api` for Linux, stamped with `git describe`'s
version, into `dist/vein-<version>-linux-<arch>.tar.gz`, with its SHA-256
beside it. The archive holds `bin/vein-api`, `web/` (the export), `deploy/`
(these scripts, the units and the templates) and `VERSION`.

## Install

On the server, one Linux machine with systemd, the release lives in
`/opt/vein/releases/<version>`, and `/opt/vein/current` points at the one
running. Two system users split the database roles:

| User | Runs | Reads |
|---|---|---|
| `vein` | `vein-api.service`, serving on 80 and 443 | `/etc/vein/app.pgpass` (vein_app's password) |
| `vein-owner` | `vein-migrate.service`, `vein-backup.service` | `/etc/vein/owner.pgpass` (the owner's password) |

So the serving process never holds the owner's password, which row-level
security does not restrict.

**(human)** Copy the release to the server, check its SHA-256, unpack it
and run `sudo vein-<version>-linux-<arch>/deploy/install.sh`. The first
run creates the users and copies `vein.env.example` and
`owner.env.example` to `/etc/vein/vein.env` and `/etc/vein/owner.env`,
then stops. Fill them in, write the two password files (mode 0600, each
owned by its user, one line `host:5432:vein:<role>:<password>`), put the
database's CA certificate at `/etc/vein/database-ca.pem`, and run it
again. Until the user approves Let's Encrypt, keep `VEIN_TLS_CACHE_DIR`
and `VEIN_ACME_EMAIL` commented out in `vein.env` and follow HTTPS above
once they do; set `VEIN_BACKUP_KEEP` in `owner.env` as Backups says. It
then:

1. points `/opt/vein/current` at the release;
2. runs `vein-migrate.service` (`vein-api migrate` as the owner) and stops
   if it fails;
3. enables `vein-backup.timer`, every night at 02:30 Bangkok time;
4. enables and restarts `vein-api.service`.

`vein-api.service` restarts vein-api 2 seconds after it stops, for any
reason, with no limit on restarts, and gives it 20 seconds to finish its
requests on a stop (AC-60). Check it with `systemctl status vein-api` and
`journalctl -u vein-api`.

**Roll back** by pointing `/opt/vein/current` at the previous release and
restarting: `sudo ln -sfn /opt/vein/releases/<previous> /opt/vein/current
&& sudo systemctl restart vein-api`. Migrations are forward-only, so roll
back only to a release whose code runs on the migrated schema; when a
release adds a migration, its ticket says whether the previous one still
does.

`TestAC60TheServiceRestartsWheneverItStops`,
`TestAC60TheDatabaseIsBackedUpEveryNight` and
`TestAC60TheShippedSettingsStartTheServer` read the units and the
templates as systemd and `vein-api` do. Where `systemd-analyze` is
installed, `systemd-analyze verify --root=<scratch root>` checks the units
without installing them (the plan, Task 5, step 4). No test runs
`install.sh`: it creates users and writes `/opt`, `/etc` and systemd's
units, so its first run is the go-live's, on the real server.

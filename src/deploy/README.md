# Running Vein

How Vein is checked, built, hosted, backed up and watched, for the Stage 1
pilot (AC-60, AC-62). The plan is
[`docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md`](../../docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md).

Steps marked **(human)** touch real accounts, money, DNS or secrets. No
agent runs them; a person with the credentials does, and records the
result where the step says. [Go live](#go-live) puts them in order.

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

With no proxy in front, the address a request comes from is the client's,
which the sign-in limit per address counts under (AC-68), so
`VEIN_TRUSTED_PROXIES` stays unset. A proxy or load balancer put in front
later must append the client's address to `X-Forwarded-For`, and its own
addresses go in `VEIN_TRUSTED_PROXIES`; otherwise every sign-in counts
under the proxy's address, and a hundred mistyped passwords anywhere
refuse everyone for 15 minutes.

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
(these scripts, the units and the templates, and of `aws/` the Bangkok
stack's three files, not the monitor's) and `VERSION`.
CI builds both architectures for every commit on `main` and every `v*`
tag that passes, as the artifact `vein-release`, kept 90 days (CI, below).
It writes the checksum with `sha256sum`, or `shasum -a 256` where that is
missing, as on stock macOS; both write the line `sha256sum -c` reads. The
files in the archive are readable by all and the programs executable,
whatever the checkout's modes or the umask, and a failed build leaves
nothing in `dist/`.

## CI

`.github/workflows/ci.yml` runs on every push to any branch and of every
`v*` tag, in one job, `check`, on `ubuntu-24.04`, the checks a contributor
runs by hand:

1. PostgreSQL 17 from `src/server/compose.yaml` (`docker compose up -d --wait`),
   on port 55432 with the roles and `vein_test` database that
   `internal/testdb` expects, and PostgreSQL 17's client programs from the
   PostgreSQL project's apt repository, for the tests of the scripts here;
2. `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...`, with
   `VEIN_PG_BIN=/usr/lib/postgresql/17/bin` and
   `VEIN_TEST_REQUIRE_PG_TOOLS=1`, so a test that needs `psql` or `pg_dump`
   fails rather than skips, written as `go test -json` to
   `test-results/go.json`, with the output of every failed test and every
   build error printed; then the tests of `install.sh` again, as root
   (`sudo`), since they skip unless root: there a skip fails the run;
   then the load test at hospital scale (AC-75,
   [`src/server/README.md`](../server/README.md#load-test)), on its own and
   without `-race`, with `VEIN_LOAD_TEST=1`: there too a skip fails the
   run, and its results go to `test-results/load.json`, which only the
   hospital-scale story's coverage check reads;
3. `pnpm install --frozen-lockfile`, then `format:check`, `lint`,
   `typecheck`, `check:api`, `test:json` and `build`;
4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
   `playwright install --with-deps`;
5. `.claude/scripts/ac_coverage.py --check` for each story, on its own
   tickets: while a story has plans to come, over its tickets whose front
   matter says `status: done`, where an AC of a done ticket without a
   passing test, unless the ticket defers it, fails the run, and so does
   finding no done ticket; once every plan of it is done, over the whole
   story, where any AC that does not pass fails the run. A done ticket
   whose `story:` is no file in `docs/stories/` fails the run too, and so
   does failing to read the tickets.

Each run, but a cancelled one, keeps `test-results/` and
`src/web/test-results/` as the artifact `test-results` for 14 days.

Go comes from the `toolchain` line of `src/server/go.mod`, and Node is 22,
as the `engines` of `src/web/package.json` asks; pnpm is its
`packageManager`'s, through corepack, enabled before the Go tests, since
the release's tests run `build-release.sh`. A newer push to a branch
cancels the branch's older run, but not on `main`: there every run
finishes, since each one that passes is a release.

A second job, `release`, builds the release (Release) for both
architectures for every commit on `main` and every `v*` tag that passes
`check`. Pushing a tag such as `v1.0.0` gives the release of that version.

The error-text guard (`TestEveryErrorCodeHasATextInBothLanguages`) stays a
Go test that reads `src/web/src/lib/i18n`; CI checks out the whole repository,
so it runs there too (Plan 6, D2).

The workflow reads the repository only (`permissions: contents: read`,
`persist-credentials: false`) and holds no secret. Each action is pinned
to a full commit SHA, with its version in a comment. To update one, look
the new tag's commit up (`git ls-remote --tags
https://github.com/actions/checkout`) and change both.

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
once they do; set `VEIN_BACKUP_KEEP` in `owner.env` as Backups says. On
every run it sets both env files back to root's, mode 0600, and stops,
changing nothing, while a line that is not a comment still holds a
`<...>` placeholder, or while a password file they name is missing, not
its user's, or readable by its group or others (libpq would skip it
without a word). It then:

1. copies the release to `/opt/vein/releases/<version>`, readable by all
   whatever root's umask; a release of the same version already there is
   moved aside and removed only once migrate succeeds, and a release run
   from where it is installed is not copied;
2. points `/opt/vein/current` at the release;
3. runs `vein-migrate.service` (`vein-api migrate` as the owner, stopped
   after 15 minutes); if it fails, it points `/opt/vein/current` back at
   the release it pointed at before, so a restart or a reboot does not
   run the new code on the old schema, and stops;
4. enables `vein-backup.timer`, every night at 02:30 Bangkok time (each
   backup is stopped after 2 hours);
5. enables and restarts `vein-api.service`, and fails unless it is still
   active 3 seconds later.

`vein-api.service` restarts vein-api 2 seconds after it stops, for any
reason, with no limit on restarts, and gives it 20 seconds to finish its
requests on a stop (AC-60). Check it with `systemctl status vein-api` and
`journalctl -u vein-api`.

**Roll back** by running the previous release's own script, `sudo
/opt/vein/releases/<previous>/deploy/install.sh`, or by pointing
`/opt/vein/current` at it and restarting: `sudo ln -sfn
/opt/vein/releases/<previous> /opt/vein/current && sudo systemctl restart
vein-api`. Migrations are forward-only, so roll
back only to a release whose code runs on the migrated schema; when a
release adds a migration, its ticket says whether the previous one still
does.

`TestAC60TheServiceRestartsWheneverItStops`,
`TestAC60TheDatabaseIsBackedUpEveryNight` and
`TestAC60TheShippedSettingsStartTheServer` read the units and the
templates as systemd and `vein-api` do. Where `systemd-analyze` is
installed, `systemd-analyze verify --root=<scratch root>` checks the units
without installing them (the plan, Task 5, step 4).
`TestAC60InstallSh*` run the real `install.sh`, as root on Linux, in a
private mount namespace where `/opt` and `/var/backups` are scratch
directories and `/etc` is an overlay whose writes land in a scratch
directory, with `systemctl`, `useradd` and `sleep` stubbed on `PATH`: no
user is added, no unit installed or started, and nothing outside the
scratch directories is written. Its first run on a real systemd is the
go-live's, on the real server. `TestAC60BuildRelease*` run
`build-release.sh` with stubbed `go`, `pnpm` and `git`, once with no
`sha256sum` on `PATH`.

## Hosting

The pilot runs in **AWS Asia Pacific (Thailand), `ap-southeast-7`, in
Bangkok** (AC-62; Plan 6, D4; the user's choice, recorded in
`docs/raw/2026-10-10-plan-6-open-questions-defaults.md`, question 1).
`aws/pilot.json` is the CloudFormation stack `vein-pilot`, the only place
an organisation's data is stored:

| Resource | Holds | Kept |
|---|---|---|
| `Database`: RDS for PostgreSQL 17, `db.t4g.micro`, 20 GiB gp3, encrypted, not public | every organisation's data | point-in-time recovery for `DatabaseBackupDays` (default 14); a final snapshot if the stack is deleted; deletion protection on |
| `DumpBucket`: S3, encrypted, private, TLS only, versioned | the nightly dumps from `upload-backup.sh` | `DumpRetentionDays` (default 35) |
| `Server`: EC2 `t4g.small`, Amazon Linux 2023 arm64, encrypted disk, IMDSv2 only, a fixed address | vein-api, the last 7 dumps, the journal, the certificates | while it runs |
| `OwnerPassword`, `AppPassword`: Secrets Manager | the two roles' passwords; RDS keeps `vein_admin`'s itself | kept if the stack is deleted, as the database's final snapshot and the bucket are |

The stack's rule `OnlyInThailand` refuses any other region, and
`TestAC62EveryStoreOfAnOrganisationsDataIsInThailand` fails on a script
that names another region, an `aws` call without `--region
ap-southeast-7`, a resource type no one has reviewed, an unencrypted
store, a public database or bucket, or a copy out of the region. Nothing
in it replicates across regions. The server takes 80 and 443 from
anywhere and nothing else: there is no SSH; reach it with Session
Manager. The database takes 5432 from the server only. Two alarms move
the server to healthy hardware when its host fails and reboot it when its
system stops answering (AC-60), which
`TestAC60TheHostingRecoversFromAFailedServer` checks, with the database's
deletion protection and at least 7 days of point-in-time recovery. The
database's backups run at 01:00 and its maintenance on Monday at 02:00,
Bangkok time.

These are parameters, not yet the user's decisions:

- **Backup retention** (open question 5): `DatabaseBackupDays` (7 to 35,
  default 14) and `DumpRetentionDays` (default 35). Any PDPA or hospital
  rule on keeping deleted personal data in backups would shorten them.
- **Budget** (open question 2): `ServerInstanceType` (default `t4g.small`)
  and `DatabaseInstanceClass` (default `db.t4g.micro`), single-zone,
  estimated at about US$40 a month and not yet checked against AWS's
  prices. The US$60 budget alarm and the alert address belong to the
  monitoring stack (Plan 6, Task 8), not this one.
- **Domain** (open question 3): the stack does not name it; the wildcard
  record `*.<base domain>` points at its `ServerAddress` output.

`upload-backup.sh DUMP` copies one dump to `s3://$VEIN_BACKUP_BUCKET/`
with `aws s3 cp --region ap-southeast-7`, using the server's role, which
may put objects in that bucket and do nothing else to it.
`TestAC62UploadBackupCopiesADumpOnlyToTheBucketInBangkok` runs it with a
stub `aws` on `PATH`; no test reaches AWS.

**Checks to run by hand.** `cfn-lint`, `shellcheck` and the AWS CLI are
not installed where these files were written, so nothing has linted the
template against AWS's own schema yet. CI (VEIN-069) does not run them
either, so run them on a machine that has them; each must exit 0:

```sh
cfn-lint --regions ap-southeast-7 -- src/deploy/aws/pilot.json
shellcheck -s sh src/deploy/aws/*.sh
aws cloudformation validate-template --region ap-southeast-7 \
  --template-body file://src/deploy/aws/pilot.json
```

The last one needs credentials, so it is a **(human)** step too.

**(human)** Before anything below, the user approves the AWS services the
stack uses (open question 4 and 9): EC2, RDS, S3, Secrets Manager,
CloudWatch and Systems Manager, and names who holds the account.

**(human)** With credentials for the pilot's AWS account, from a machine
with the AWS CLI v2, pick the VPC and subnets (the region's default VPC is
enough), look up the current Amazon Linux 2023 arm64 image in
`ap-southeast-7` once, and create the stack:

```sh
aws ec2 describe-subnets --region ap-southeast-7 \
  --query 'Subnets[].[VpcId,SubnetId,AvailabilityZone,DefaultForAz]' --output table
aws ssm get-parameter --region ap-southeast-7 \
  --name /aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64 \
  --query Parameter.Value --output text
src/deploy/aws/deploy-stack.sh VpcId=vpc-… ServerSubnetId=subnet-… \
  DatabaseSubnetIds=subnet-…,subnet-… ServerImageId=ami-…
```

Record the image ID beside the other parameters and pass the same
`ServerImageId` on every later deploy. The stack takes it as a plain image
ID, not AWS's "latest" parameter, because a new image ID replaces the
server, and with it its disk: the local dumps, the certificates and
`/etc/vein`. Keep the server's packages current with `sudo dnf upgrade`
instead; move to a new image only as a planned rebuild.

Add `DatabaseBackupDays=…`, `DumpRetentionDays=…`, `ServerInstanceType=…`
or `DatabaseInstanceClass=…` once the user decides them. The rule, the
`t4g` types and RDS PostgreSQL `17.10` in `ap-southeast-7` are first
checked here: if `17.10` is not offered, pass `DatabaseEngineVersion=17.<n>`
with a version that `aws rds describe-db-engine-versions --engine postgres
--region ap-southeast-7` lists. Running it again with the same template
and parameters changes nothing and prints the outputs again.

**(human)** Minor upgrades of PostgreSQL are deliberate: RDS does not
apply them by itself (`AutoMinorVersionUpgrade` is off), because the
template pins `DatabaseEngineVersion` and a stack update would otherwise
ask RDS to go back to an older version and fail. To upgrade, take a
version from `aws rds describe-db-engine-versions --engine postgres
--engine-version 17 --region ap-southeast-7`, run `deploy-stack.sh` with
the same parameters, `ServerImageId` included, plus
`DatabaseEngineVersion=17.<n>`, and keep passing
it from then on. The upgrade restarts the database, with some minutes of
downtime, so do it outside the hospitals' busy hours.

The outputs give the server's address, its instance ID, the database
host, the three secrets and the bucket. The server's role reads only the
two roles' passwords; `vein_admin`'s is for operators. Then, in a Session
Manager shell
on the server (`aws ssm start-session --region ap-southeast-7 --target
<id>`):

1. `sudo dnf install -y postgresql17` for psql and pg_dump; then copy the
   release over, unpack it and run its `install.sh` once (Install). On a
   fresh server, that first run creates the users `vein` and `vein-owner`,
   `/etc/vein` and `/var/backups/vein`, copies the env templates into
   `/etc/vein`, and stops, as it should: nothing below has anywhere to go
   before it;
2. fetch the RDS CA bundle for `ap-southeast-7` to
   `/etc/vein/database-ca.pem`;
3. read the two roles' passwords (`OwnerPasswordSecret`,
   `AppPasswordSecret`) with
   `aws secretsmanager get-secret-value --region ap-southeast-7 --secret-id <arn>`
   into the shell only, never onto a command line or into a file other
   than the two password files, and write those two files from them;
4. fill in `/etc/vein/vein.env` and `/etc/vein/owner.env`. The release
   carries `deploy/aws/`: in `owner.env`, set `VEIN_BACKUP_UPLOAD` to
   `/opt/vein/current/deploy/aws/upload-backup.sh` and
   `VEIN_BACKUP_BUCKET` to the `DumpBucket` output;
5. **(human)** run `sql/roles.sql` as `vein_admin` (Database roles) with an
   operator's own credentials. The server's role cannot read
   `vein_admin`'s password: anything on the server that could would
   bypass row-level security. On the operator's own machine, with their
   own AWS credentials, read it with
   `aws secretsmanager get-secret-value --region ap-southeast-7 --secret-id <DatabaseAdminSecret> --query SecretString --output text`
   (its `password` field). In the Session Manager shell, run the Database
   roles command with no admin password in the URL or the environment, so
   psql asks for it, and paste it at the prompt. Store it nowhere on the
   server;
6. run `install.sh` again (Install), which now installs the release;
7. run `sudo systemctl start vein-backup.service` once, and check with
   `sudo ls -l /var/backups/vein` (mode 0700, `vein-owner`'s) that the dump
   is there. The server's role may put objects in the bucket but not list
   it, so check that the dump arrived from the operator's own machine,
   with their own AWS credentials:
   `aws s3 ls --region ap-southeast-7 s3://<DumpBucket>/`.

Go live, step 4, gives the commands for steps 1 to 6.

## Monitoring

AC-60 asks for 99.5% a month: at most 3 hours 36 minutes down in a
30-day month, 3 hours 43 minutes in a 31-day one. Tests prove each
mechanism now; the pilot's measured months are the evidence that the
figure is met (Plan 6, D14; open question 10, default yes).

`aws/monitor.json` is the stack `vein-pilot-monitor`, in `us-east-1`,
because Route 53 publishes its health checks' metrics, and so the alarms
on them, only there. Its rule `OnlyInUSEast1` refuses any other region.
It is the one stack outside `ap-southeast-7`, and it holds no
organisation's data (AC-62). It holds exactly these, and
`TestAC62TheMonitorOutsideThailandHoldsNoOrganisationsData` fails on any
other resource type:

| Resource | What it keeps outside Thailand |
|---|---|
| `PilotHealthCheck`: Route 53 health check | the pilot's host name and whether `/healthz` answered 2xx or 3xx: `/healthz` answers only `{"status":"ok"}` or `{"status":"unavailable"}`, and the check is plain `HTTPS`, so it does not search or keep the body |
| `PilotDown`: CloudWatch alarm | the check's 0-or-1 status, minute by minute |
| `Alerts`, `AlertEmailSubscription`: SNS topic and email | the alert address and the alarm's own messages |
| `MonthlyBudget`: AWS Budget | the account's cost figures and the alert address |

None of them reads the database, the dump bucket, the server's disk or
its journal, and the check opens only `/healthz`, never a page or the
API. Budgets is a global service with no CloudFormation in
`ap-southeast-7` (D12), so the budget lives here too.
`TestAC62TheMonitorsScriptsReachOnlyUSEast1` checks that
`deploy-monitor.sh` and `availability.sh` call AWS only with `--region
us-east-1` and name no other region.

- **The health check** opens `https://<pilot host>/healthz` every 30
  seconds from Route 53's checkers around the world, and counts it
  failed after 3 failures in a row. `/healthz` answers 503 when vein-api
  cannot reach the database, so a database outage counts as down too.
- **The alarm** emails `AlertEmail` when the check reads down for 2
  one-minute periods in a row, or reports nothing, and again when it
  recovers. Together with the check's 3 failures 30 seconds apart, it
  fires about 4 minutes into an outage, not 2.
- **The budget** emails `AlertEmail` when the month's AWS cost passes 80%
  of `MonthlyBudgetUSD`, or is forecast to pass 100% of it.

`TestAC60TheServiceIsWatchedFromOutside` checks the health check's and the
alarm's exact settings.

What the monitor does not do:

- **One email per outage.** The alarm emails once when it fires and once
  when it recovers; a long outage sends no reminders.
- **A "down" email at creation.** Missing data counts as down, so the new
  alarm fires once, minutes after the stack is created, until Route 53
  publishes the check's first data, then recovers. Expect that pair of
  emails; they are not an outage.
- **No certificate check.** Route 53's HTTPS check does not validate the
  certificate, so an expired or wrong certificate stays green while
  browsers refuse the site. vein-api renews its certificate itself
  (HTTPS, above), but a failed renewal is not caught here: read the
  expiry date by hand when you measure each month, with
  `openssl s_client -connect <pilot host>:443 -servername <pilot host>
  </dev/null 2>/dev/null | openssl x509 -noout -enddate`.
- **No early forecast.** AWS forecasts cost only after about 5 weeks of
  billing history, so on a new account the 100%-forecast email cannot
  come in the first month; the 80%-actual one still does.

These are parameters, not yet the user's decisions:

- **Alert address** (open question 4): `AlertEmail` has no default; a
  shared operations mailbox is recommended.
- **Budget** (open question 2): `MonthlyBudgetUSD`, default 60 (US$60 a
  month, D12), against the estimated US$40.

`monitor.json`, `deploy-monitor.sh` and `availability.sh` run from an
operator's machine with the repository and the AWS CLI v2, not on the
server, so the release does not carry them (Release).

**Checks to run by hand.** As for the Bangkok stack, CI (VEIN-069) does
not run these, so run them on a machine that has the tools; each must exit 0:

```sh
cfn-lint --regions us-east-1 -- src/deploy/aws/monitor.json
shellcheck -s sh src/deploy/aws/*.sh
aws cloudformation validate-template --region us-east-1 \
  --template-body file://src/deploy/aws/monitor.json
```

The last one needs credentials, so it is a **(human)** step too.

**(human)** Before creating the stack, the user approves Route 53 health
checks, SNS and Budgets (open question 9) and names the alert address
(open question 4).

**(human)** Once the pilot's address answers over HTTPS, with credentials
for the pilot's AWS account:

```sh
src/deploy/aws/deploy-monitor.sh PilotHost=<slug>.<base domain> \
  AlertEmail=<operations email> MonthlyBudgetUSD=<budget>
```

Leave out `MonthlyBudgetUSD` to keep US$60. It prints the stack's
outputs: `HealthCheckId`, `AlertsTopicArn` and `PilotDownAlarmName`.
Record all three in the go-live record.

**(human, required)** Confirm the subscription. AWS emails the alert
address a link; until someone opens it, SNS drops every alarm without a
word, while the stack still reports success. Open the link, then check
that the subscription is no longer pending:

```sh
aws sns list-subscriptions-by-topic --region us-east-1 \
  --topic-arn <AlertsTopicArn output> \
  --query 'Subscriptions[].SubscriptionArn' --output text
```

It must print an ARN (`arn:aws:sns:us-east-1:…`), not
`PendingConfirmation`. The monitor is not live until it does. Check
again whenever `AlertEmail` changes, since a new address needs its own
confirmation.

**(human, required, once)** Drill the alarm, so an email is proved to
arrive, not assumed:

```sh
aws cloudwatch set-alarm-state --region us-east-1 \
  --alarm-name <PilotDownAlarmName output> \
  --state-value ALARM --state-reason "VEIN-071 alarm drill"
```

The alert address must receive the "ALARM" email within a few minutes.
The alarm then returns to OK at its next evaluation, which sends the
recovery email. Record the drill, and both emails' times, in the
go-live record. If no email arrives, the monitor is not live: check the
subscription again.

**(human)** After each month, Bangkok time, with credentials that may
read CloudWatch in `us-east-1`, measure the month:

```sh
src/deploy/aws/availability.sh 2026-11 <HealthCheckId output>
```

It reads the check's hourly averages of `HealthCheckStatus` from midnight
Bangkok time on the 1st to midnight on the next month's 1st, divides
their sum by the month's hours, so an hour with no measurement counts as
down, and prints, for example, `2026-11: 99.92% available over 720 hours
(720 measured); target 99.50%`. It exits 0 at or over the target, 1 under
it, and 2 for a month that is not `YYYY-MM`. A failed read (expired
credentials, no network) fails the script and prints no figure; it is
never reported as 0%. It needs only `sh`, `awk` and the AWS CLI, so it
runs on macOS too. CloudWatch keeps hourly data for 455 days, so run it
within a year of the month. `TestAC60TheMonthlyAvailabilityIsMeasured`
runs it with a stub `aws` on `PATH`; no test reaches AWS.

**(human)** Record the printed line, with each outage and its cause, in a
new file `docs/raw/<YYYY-MM>-pilot-availability.md`. The story review
cites these records as AC-60's measured evidence.

## Go live

**(human)** every step. No agent runs any of them: each touches the AWS
account, DNS, a certificate authority, a secret or the pilot ward. The
sections above say how each part works; this one puts them in order.
Record each step's result in a new file
`docs/raw/<YYYY-MM-DD>-pilot-go-live.md` (`docs/raw/` is add-only, so a
correction is a new file). A record holds no password, no presigned URL
and no one-time code: name the secret's ARN, never its value.

### Before go live

The provider is **Decided**: AWS Asia Pacific (Thailand), `ap-southeast-7`,
Bangkok (open question 1, the user's answer of 2026-10-10). CI's two
(open questions 6 and 7) the user approved on 2026-10-13. The other
questions in `docs/raw/2026-10-10-plan-6-open-questions-defaults.md` are
still open. Go-live waits until the user has answered each one, and the
answers go at the top of the go-live record. The defaults below are
recommendations, not answers:

- **Budget** (open question 2): recommended about US$40 a month (one
  `t4g.small`, a single-zone `db.t4g.micro`; an estimate not yet checked
  against AWS's prices), with the budget alarm at US$60. Sets
  `ServerInstanceType`, `DatabaseInstanceClass` and `MonthlyBudgetUSD`.
- **Domain** (open question 3): no default. The base domain, such as a new
  `vein.co.th` or a subdomain of the company's own, and who controls its
  DNS. Sets `VEIN_BASE_DOMAIN` and the wildcard record.
- **Credentials** (open question 4): recommended the product owner holds the
  AWS root account and billing, one named operator deploys with their own
  IAM credentials, and alerts go to a shared operations mailbox. Also to
  name: the GitHub repository's admin, the DNS account and the LINE
  channel. Sets `AlertEmail` and `VEIN_ACME_EMAIL`.
- **Backup retention** (open question 5): recommended 14 days of
  point-in-time recovery, 7 dumps on the server and 35 days in the bucket.
  Any PDPA or hospital rule on how long backups may hold a deleted
  person's data shortens it. Sets `DatabaseBackupDays`,
  `DumpRetentionDays` and `VEIN_BACKUP_KEEP`.
- **CI** (open questions 6 and 7): approved by the user on 2026-10-13: the
  four GitHub Actions, pinned by commit SHA, and the PostgreSQL project's
  apt repository. CI (VEIN-069) runs every check on every push and builds
  the release of each `v*` tag that passes them (CI, above), which step 4
  installs.
- **Let's Encrypt** (open question 8): recommended approving it. Go-live
  needs it: there is no interim plain-HTTP pilot (step 4).
- **AWS services** (open question 9): recommended approving EC2, RDS, S3,
  Secrets Manager, CloudWatch, Systems Manager, Route 53 health checks,
  SNS and Budgets, the services the two stacks use.
- **Monthly measurement** (open question 10): default yes; AC-60 is proved
  by tests now and measured each month of the pilot (Every month).

### Decisions for go-live

The earlier tickets left these to go-live. Each is settled here:

- **The admin's `SET ROLE` membership** (VEIN-065). `sql/roles.sql` leaves
  `vein_admin` a member of the owner with `INHERIT FALSE, SET TRUE`.
  Decision: `vein_admin` keeps its `SET ROLE` membership. The restore
  drills need it (step 8 creates `vein_restore` for the owner and drops it
  as the owner), and revoking it would protect nothing, since a role with
  `CREATEROLE` can grant itself the membership again. What keeps the owner
  safe is that `vein_admin`'s password is only in Secrets Manager, read
  with an operator's own credentials, and on no server.
- **HSTS** (VEIN-067). Every HTTPS answer carries
  `Strict-Transport-Security: max-age=63072000`, two years, from the first
  go-live, with no `includeSubDomains` and no preload. Decision: keep it.
  There is no plain-HTTP mode to fall back to (next item), so a short
  max-age first would protect nothing. Browsers ignore the header over a
  certificate they do not trust, so the staging certificate in step 4
  records nothing; check staging with `curl -k` only.
- **No plain-HTTP interim** (VEIN-068). With `VEIN_TLS_CACHE_DIR` commented
  out, vein-api serves plain HTTP on `:8080`, while its session cookies stay
  Secure, so no one could sign in; and the stack opens only 80 and 443.
  Decision: the pilot never serves that way. Step 4 starts on Let's
  Encrypt's staging directory, so go-live waits for open question 8.
- **Termination protection** (VEIN-070). `deploy-stack.sh` does not set it.
  Decision: steps 2 and 9 turn it on for both stacks and check it, with
  `aws cloudformation update-termination-protection --region ap-southeast-7 --enable-termination-protection --stack-name vein-pilot`
  and
  `aws cloudformation update-termination-protection --region us-east-1 --enable-termination-protection --stack-name vein-pilot-monitor`.
- **The first backup** (VEIN-068). The timer's first run is up to a day
  after install. Decision: step 8 runs `sudo systemctl start vein-backup`
  at once, before the ward imports its roster (step 10), and drills a
  restore of it.
- **RDS minor upgrades** (VEIN-070). `AutoMinorVersionUpgrade` is off.
  Decision: each month, check for a newer 17 minor version and apply it as
  Hosting says, `DatabaseEngineVersion=17.<n>` with the same parameters,
  outside 02:00 to 03:00 Bangkok time, when the dump and RDS's maintenance
  window run.
- **The pinned server image** (VEIN-070). Decision: step 2 looks the image
  up once and records its `ServerImageId` in the go-live record; every
  later deploy passes the same one, and a new image is a planned rebuild.
- **The release, from CI** (VEIN-069). Decision: the operator pushes a
  `v*` tag and takes the `vein-release` artifact of that tag's CI run,
  which has passed every check (step 4). Only where CI cannot run does the
  operator build it by hand, with `build-release.sh arm64` from a clean
  checkout of the tag after running every check.
- **The roles, with the operator's own credentials** (VEIN-070). Decision:
  step 4 runs `sql/roles.sql` as `vein_admin` in Session Manager, with the
  password pasted at psql's prompt; the server's role cannot read it.
- **Alerts proved to arrive** (VEIN-071). Decision: step 9 confirms the SNS
  subscription (not `PendingConfirmation`), drills the alarm, and takes the
  pilot down once on purpose.
- **The monthly record and certificate check** (Plan 6, D14; VEIN-071).
  Decision: Every month, below.

### The steps

1. **Account (human).** In the pilot's AWS account, enable Asia Pacific
   (Thailand), which is opt-in, from the console's AWS Regions page, and
   check that
   `aws account get-region-opt-status --region us-east-1 --region-name ap-southeast-7`
   prints `ENABLED` (the Account API answers in `us-east-1`, whether or not
   Bangkok is enabled yet). Give the operator who deploys their own IAM
   credentials, limited to `ap-southeast-7` and `us-east-1` (the monitor).
   The root account stays with its holder (Credentials, above).
2. **Hosting (human).** Run the hand checks, then create `vein-pilot` as
   Hosting says, with `deploy-stack.sh`, the answered parameters and the
   looked-up `ServerImageId`. Record the outputs and the `ServerImageId`.
   Turn on termination protection and check it prints `True`:

   ```sh
   aws cloudformation update-termination-protection --region ap-southeast-7 \
     --enable-termination-protection --stack-name vein-pilot
   aws cloudformation describe-stacks --region ap-southeast-7 --stack-name vein-pilot \
     --query 'Stacks[0].EnableTerminationProtection'
   ```

   Record the region evidence for AC-62, the output of each of:

   ```sh
   aws rds describe-db-instances --region ap-southeast-7 \
     --query 'DBInstances[].[DBInstanceIdentifier,AvailabilityZone,StorageEncrypted]'
   aws s3api get-bucket-location --region ap-southeast-7 --bucket <DumpBucket>
   aws ec2 describe-instances --region ap-southeast-7 --instance-ids <ServerInstanceId> \
     --query 'Reservations[].Instances[].Placement.AvailabilityZone'
   ```

   Each must name `ap-southeast-7` (an `ap-southeast-7a` style zone, and
   the bucket's `LocationConstraint`).
3. **DNS (human).** At the domain's DNS host, add `*.<base domain>` as an A
   record to the `ServerAddress` output, with a TTL of 300. Check
   `dig +short <slug>.<base domain>` prints that address.
4. **Server (human).** Take the release from CI: push a `v*` tag, wait for
   its run to pass, and download its `vein-release` artifact into `dist/`.
   It holds `vein-<version>-linux-arm64.tar.gz` (the `t4g` server is arm64)
   and its checksum; check it in `dist/` with
   `sha256sum -c vein-<version>-linux-arm64.tar.gz.sha256`. Run the hand
   checks of Hosting and Monitoring, which CI does not. Where CI cannot
   run, build it by hand instead: on the operator's machine, from a clean
   checkout of the tag, run every check (the plan's Task 9, step 4), then
   `src/deploy/build-release.sh arm64`. Check that the version in the
   archive's name has no `-dirty`. The server has no SSH and its role
   cannot read the bucket, so hand it the archive through a link that
   expires in 15 minutes. On the operator's machine:

   ```sh
   aws s3 cp --region ap-southeast-7 dist/vein-<version>-linux-arm64.tar.gz s3://<DumpBucket>/releases/
   aws s3 presign --region ap-southeast-7 \
     s3://<DumpBucket>/releases/vein-<version>-linux-arm64.tar.gz --expires-in 900
   cat dist/vein-<version>-linux-arm64.tar.gz.sha256
   ```

   The link is a bearer credential until it expires: paste it only at the
   silent prompt below, and record neither it nor the session. The
   bucket's lifecycle expires the copy with the dumps. In a Session
   Manager shell on the server, in a new folder only you can read, fetch
   it. `read` takes the link with echo off, and `printf`, a shell
   builtin, hands it to `curl` as a config on its standard input, so it is
   on no command line, in no `ps` listing and in no history. Then check
   the archive against the `.sha256` line printed above:

   ```sh
   cd "$(mktemp -d)"
   stty -echo; read -r link; stty echo
   printf 'url = "%s"\n' "$link" | curl -fsSo vein-<version>-linux-arm64.tar.gz -K -
   unset link
   echo '<the .sha256 line>' | sha256sum -c -
   tar -xzf vein-<version>-linux-arm64.tar.gz
   ```

   Then set the server up in this order, Hosting's server steps 1 to 6.
   The first run of `install.sh` must come first: it creates `/etc/vein`
   and the users `vein` and `vein-owner`, which the CA bundle and the
   password files need, copies the env templates there, and stops, as it
   should. The CA bundle's address is checked against AWS's RDS
   documentation:

   ```sh
   sudo dnf install -y postgresql17
   sudo vein-<version>-linux-arm64/deploy/install.sh
   sudo curl -fsSo /etc/vein/database-ca.pem \
     https://truststore.pki.rds.amazonaws.com/ap-southeast-7/ap-southeast-7-bundle.pem
   ```

   Read the two roles' passwords from Secrets Manager into the shell, not
   onto a command line, and write the password files from them, each
   empty and its user's, mode 0600, before the password goes in.
   `owner.pgpass` gets two lines,
   `<DatabaseHost>:5432:vein:vein_owner:<owner password>` and, for the
   restore drills, `<DatabaseHost>:5432:vein_restore:vein_owner:<owner password>`;
   `app.pgpass` gets one, `<DatabaseHost>:5432:vein:vein_app:<app password>`.
   The history keeps only the variables' names:

   ```sh
   secret() {
     aws secretsmanager get-secret-value --region ap-southeast-7 \
       --secret-id "$1" --query SecretString --output text
   }
   read -r VEIN_OWNER_PASSWORD <<EOF
   $(secret <OwnerPasswordSecret>)
   EOF
   read -r VEIN_APP_PASSWORD <<EOF
   $(secret <AppPasswordSecret>)
   EOF
   export VEIN_OWNER_PASSWORD VEIN_APP_PASSWORD
   sudo install -m 0600 -o vein-owner -g vein-owner /dev/null /etc/vein/owner.pgpass
   sudo install -m 0600 -o vein -g vein /dev/null /etc/vein/app.pgpass
   printf '%s:5432:vein:vein_owner:%s\n%s:5432:vein_restore:vein_owner:%s\n' \
     '<DatabaseHost>' "$VEIN_OWNER_PASSWORD" '<DatabaseHost>' "$VEIN_OWNER_PASSWORD" | sudo tee /etc/vein/owner.pgpass > /dev/null
   printf '%s:5432:vein:vein_app:%s\n' \
     '<DatabaseHost>' "$VEIN_APP_PASSWORD" | sudo tee /etc/vein/app.pgpass > /dev/null
   sudoedit /etc/vein/vein.env /etc/vein/owner.env
   ```

   In the two env files, replace each `<database host>` with the
   `DatabaseHost` output and `<base domain>` with the domain; in
   `owner.env`, set `VEIN_BACKUP_UPLOAD`, `VEIN_BACKUP_BUCKET` and
   `VEIN_BACKUP_KEEP` (Hosting, Backups). psql and pg_dump from `dnf` are
   on `PATH`, so `VEIN_PG_BIN` stays unset. In `vein.env`, keep
   `VEIN_TLS_CACHE_DIR` and set `VEIN_ACME_EMAIL` and
   `VEIN_ACME_DIRECTORY=https://acme-staging-v02.api.letsencrypt.org/directory`
   (HTTPS, step 1), only once the user has approved Let's Encrypt. Then
   run `sql/roles.sql` as `vein_admin`, with the operator's own
   credentials: read its password on the operator's own machine (Hosting's
   server step 5) and paste it at psql's prompt. Drop the two passwords
   from the shell, and run `install.sh` again:

   ```sh
   psql "postgres://vein_admin@<DatabaseHost>:5432/postgres?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem" \
     -v ON_ERROR_STOP=1 -f vein-<version>-linux-arm64/deploy/sql/roles.sql
   unset VEIN_OWNER_PASSWORD VEIN_APP_PASSWORD
   sudo vein-<version>-linux-arm64/deploy/install.sh
   ```

   Record the release's version and checksum.
5. **Organisation (human).** Create the pilot organisation as `vein`, with
   `vein.env` loaded as the service loads it:

   ```sh
   sudo systemd-run --pipe --wait -p User=vein -p EnvironmentFile=/etc/vein/vein.env \
     /opt/vein/current/bin/vein-api create-org -name '<hospital>' -slug <slug> \
     -admin-staff-id <id> -admin-name '<name>'
   ```

   Give the one-time code it prints to the Org Admin in person, and record
   only that it was handed over, by whom and when.
6. **HTTPS (human).** Check that `curl -k https://<slug>.<base domain>/healthz`
   answers `{"status":"ok"}` with the staging certificate. Then remove
   `VEIN_ACME_DIRECTORY` from `/etc/vein/vein.env`, empty the cache with
   `sudo find /var/lib/vein/tls -mindepth 1 -delete`, run
   `sudo systemctl restart vein-api`, and check
   `curl https://<slug>.<base domain>/healthz` with no `-k`. Record the date
   of the Let's Encrypt approval and of this step, and the certificate's
   expiry date from the `openssl s_client` command in Monitoring. From here
   on, browsers keep the two-year HSTS for the pilot's address.
7. **LINE (human).** Register `https://<slug>.<base domain>/api/v1/line/callback`
   as the pilot channel's callback URL in the LINE Developers console. Set
   the channel in Settings, or `VEIN_LINE_CHANNEL_ID` and
   `VEIN_LINE_CHANNEL_SECRET` in `vein.env` and restart. Link one real LINE
   account from the app: the first live LINE check (AC-09, VEIN-024's
   carry-over). Record that it linked, not the account.
8. **Backups (human).** Run `sudo systemctl start vein-backup` at once, so
   the first dump does not wait for 02:30, and check with
   `sudo ls -l /var/backups/vein` (mode 0700, `vein-owner`'s) that it is
   there. The server's role may put objects in the bucket but not list it,
   so check on the operator's own machine, with their own AWS credentials,
   that `aws s3 ls --region ap-southeast-7 s3://<DumpBucket>/` lists it.
   Then drill a restore of it, timed. In the Session Manager shell, read
   the two roles' passwords into the shell again with step 4's `secret`
   and `read` commands (`roles.sql` refuses to run without them, though it
   changes neither existing role), then:

   ```sh
   cd /
   # as vein_admin; psql asks for its password
   psql "postgres://vein_admin@<DatabaseHost>:5432/postgres?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem" \
     -v ON_ERROR_STOP=1 -v database=vein_restore -f /opt/vein/current/deploy/sql/roles.sql
   unset VEIN_OWNER_PASSWORD VEIN_APP_PASSWORD
   # as the owner, through the vein_restore line of owner.pgpass
   url='postgres://vein_owner@<DatabaseHost>:5432/vein_restore?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem'
   time sudo systemd-run --pipe --wait -p User=vein-owner -p EnvironmentFile=/etc/vein/owner.env \
     -E VEIN_RESTORE_URL="$url" /opt/vein/current/deploy/restore.sh /var/backups/vein/<newest>.dump
   sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass VEIN_MIGRATE_URL="$url" \
     /opt/vein/current/bin/vein-api migrate
   sudo systemd-run --pipe --wait -p User=vein-owner -p EnvironmentFile=/etc/vein/owner.env \
     /usr/bin/psql "$url" -X -At -c 'SELECT count(*) FROM orgs'
   # as vein_admin again, through its SET ROLE membership
   psql "postgres://vein_admin@<DatabaseHost>:5432/postgres?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem" \
     -c 'SET ROLE vein_owner' -c 'DROP DATABASE vein_restore'
   ```

   The migrate gets only the owner's password file and the drill's URL,
   never `owner.env`: that file sets `VEIN_MIGRATE_URL` to the live
   database, and systemd lets a setting from `EnvironmentFile=` override
   one from `-E` (systemd.exec(5)), so it would migrate the live database
   and leave `vein_restore` alone. `restore.sh` and psql may load
   `owner.env` for its `PGPASSFILE`: it sets no `VEIN_RESTORE_URL`, and
   psql takes the URL as its argument. The count must be 1, the pilot
   organisation. Record how long the restore took. If a drill stopped part
   way, `vein_restore` is still there, `roles.sql` keeps it and
   `restore.sh` refuses it as not empty: drop `vein_restore` first, with
   the last command above, then drill again.
9. **Monitoring (human).** Create `vein-pilot-monitor` with
   `deploy-monitor.sh`, as Monitoring says, and record its three outputs.
   Expect one "down" email and its recovery minutes later, from the new
   alarm. Turn on its termination protection and check it prints `True`:

   ```sh
   aws cloudformation update-termination-protection --region us-east-1 \
     --enable-termination-protection --stack-name vein-pilot-monitor
   aws cloudformation describe-stacks --region us-east-1 --stack-name vein-pilot-monitor \
     --query 'Stacks[0].EnableTerminationProtection'
   ```

   Confirm the email subscription, as Monitoring says, until this prints
   an ARN, not `PendingConfirmation`, then drill the alarm:

   ```sh
   aws sns list-subscriptions-by-topic --region us-east-1 \
     --topic-arn <AlertsTopicArn output> \
     --query 'Subscriptions[].SubscriptionArn' --output text
   aws cloudwatch set-alarm-state --region us-east-1 \
     --alarm-name <PilotDownAlarmName output> \
     --state-value ALARM --state-reason "go-live alarm drill"
   ```

   Then take the pilot down once on purpose, before the ward
   uses it: `sudo systemctl stop vein-api` for 6 minutes (the alarm needs
   about 4), then `sudo systemctl start vein-api`. Record the time of each
   email. The 6 minutes count against the month (Every month).
10. **Hand over (human).** The pilot ward's Org Admin signs in with the
    one-time code, completes the setup checklist, imports the month's
    roster and publishes it (Plans 3 and 4). Record the date: the pilot is
    live from then.

### Stage 2: LINE notifications and PDPA

**(human)** every step, after step 10, once the pilot ward has used Vein
in the app for a week. No agent runs any of them: each touches the pilot
hospital's LINE Official Account, a secret, the server's settings or a
person's data. Record each step in a new file
`docs/raw/<YYYY-MM-DD>-pilot-stage-2.md`, with no token, password or LINE
user ID in it. Two steps wait on a decision that is not Vein's to make,
open questions 2 and 5 of
`docs/raw/2026-10-11-plan-9-open-questions-defaults.md`: the hospital, or
the product owner with it, makes each at that step and records it at the
top of the Stage 2 record. The defaults there are recommendations, not
answers.

1. **The hospital's Messaging API channel (human, the hospital).** The
   hospital creates, or chooses, its LINE Official Account and a Messaging
   API channel in the LINE Developers console, under its own business
   account and under the same LINE provider as the LINE Login channel
   staff link with, since LINE gives one person a different user ID under
   each provider. **Decision (open question 2, LINE plan and cost):** which LINE
   plan the account is on, with its monthly message quota and price, and
   who holds and pays for it, is the hospital's decision, with the product
   owner; this runbook does not make it. Vein pushes about one message per
   notice and one digest a day per person who opts in, and each counts
   against the account's quota. Until the decision is recorded,
   `VEIN_LINE_PUSH` stays off (step 3 waits). Record the plan chosen and
   who holds the account (Credentials, above), not its login.
2. **Connect it (human, the Org Admin).** In Vein's Settings, Connect
   LINE, the Org Admin enters the channel's LINE Login channel ID and
   secret and the Messaging API channel access token (AC-08). Vein never
   shows the secret or the token again, and the audit log records only
   the channel ID. Connecting a different Login channel than the one in
   use clears the staff's LINE links; they link again from the app. The
   one in use is the organisation's connected channel, or, while none is
   connected, the server's own (`VEIN_LINE_CHANNEL_ID` in `vein.env`, go
   live's step 7): connecting that same channel keeps the links. To undo
   this step, the Org Admin uses Disconnect LINE in Settings and confirms
   with Yes, disconnect LINE. That clears every staff member's LINE link,
   unless the channel disconnected is the server's own, and from then on
   every notice of the organisation stays in the app, counted `no_channel`.
3. **One test push (human, the operator and the Org Admin).** Only once
   step 1's decision is recorded and step 2 is done. Pushing is
   server-wide: once `VEIN_LINE_PUSH=on`, every notice of every
   organisation that has connected LINE, to a person who has linked it,
   and that is less than a day old, goes to LINE, including those made
   while pushing was off. So the test is isolated first, and the test
   notice goes to the tester alone.

   - **The tester.** One person of the pilot organisation, normally the
     Org Admin, links their own LINE from the app's notices, with Link
     LINE, until the app says LINE is linked, and adds the Official
     Account as a friend in LINE.
   - **Check that only the tester is linked (human, read-only).** The
     Org Admin confirms that no one else in the organisation has linked
     LINE yet, and that no one is told to before step 4. The operator
     then counts the links of each organisation, in a Session Manager
     shell on the server, with a query that reads only, as the owner,
     through the live database's line of `owner.pgpass`:

     ```sh
     cd /
     sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass PGOPTIONS='-c default_transaction_read_only=on' \
       psql 'postgres://vein_owner@<DatabaseHost>:5432/vein?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem' -X <<'SQL'
     SELECT o.slug,
            EXISTS (SELECT 1 FROM line_channels c WHERE c.org_id = o.id) AS line_connected,
            (SELECT count(*) FROM line_links k WHERE k.org_id = o.id) AS links
     FROM orgs o ORDER BY o.slug;
     SQL
     ```

     It prints each organisation's slug, whether it has connected LINE
     and how many people have linked it; no name, user ID or token. Go on
     only if every organisation with `line_connected` `t` has `links` 0,
     except the pilot organisation, whose `links` is 1, the tester's.
     Otherwise stop: do not turn pushing on, record what the check
     showed, and start this step again only once it holds. An
     organisation that has not connected LINE pushes nothing, whatever
     its links.
   - **A test unit for the tester alone.** A roster's notice goes to
     every active member of its unit, so the test uses a unit whose only
     member is the tester. The Org Admin, in the app: in Unit tree, Add a
     unit named `Stage 2 LINE test`, Under the organisation's top unit,
     not a trading boundary; in People, Units and invite for the tester,
     Add a unit, choose `Stage 2 LINE test` and Add unit; then in Roster,
     choose that unit and this month, and Add a shift for the tester (Day:
     one on which they hold no other shift; Person: the tester) and Save.
     If the app says no shift type of the tester's track applies at this
     unit, Add a shift type under Shift types for that track with Unit
     `Stage 2 LINE test`, so it applies there alone. Do not publish yet.
   - **Turn pushing on (human, the operator).** Straight after the check,
     on the server:

     ```sh
     sudoedit /etc/vein/vein.env   # uncomment VEIN_LINE_PUSH=on
     sudo systemctl restart vein-api
     sleep 10
     systemctl is-active vein-api
     journalctl -u vein-api --since -2min | grep 'vein-api: exiting'
     ```

     `systemctl is-active` must print `active`, and the `grep` nothing.
     Otherwise vein-api refused a setting at start, exits, and systemd
     restarts it every 2 seconds, so the pilot is down until it is fixed;
     the `vein-api: exiting` line names the setting. `VEIN_LINE_PUSH`
     takes exactly `on` or `off` (unset is off); any other value stops
     vein-api. `VEIN_NOTIFY_INTERVAL` (default 30s) takes a duration with
     its unit, such as `30s` or `1m`, or `0`, which turns the notifier
     off, so that nothing is pushed even with `VEIN_LINE_PUSH=on`; a bare
     number other than `0`, or a negative one, stops vein-api. Fix the
     line, or comment it out again, then restart and check again.
   - **The test notice.** The Org Admin, in Roster, opens the
     `Stage 2 LINE test` roster and uses Publish. The app must say
     "Published: 1 member was notified." The message arrives in the
     tester's LINE within a minute, with a link to the organisation's
     address, `https://<slug>.<base domain>`, which Vein builds from
     `VEIN_BASE_DOMAIN`; there is no separate setting for it. The tester
     may also get their own notices of the last day, which were waiting.
     The server reaches `api.line.me` over HTTPS as it already does for
     LINE Login; no stack change is needed.
   - **Its outcome (human, read-only).** The journal's `notify: round`
     lines (`journalctl -u vein-api --since -5min | grep 'notify: round'`)
     show the notifier at work, but not the test notice's outcome. A line
     is written only for a round that did something, and it adds up every
     organisation's notices: `reminded`, `digests`, `sent`, `unlinked`
     (the person has not linked LINE; the notice stays in the app),
     `no_channel` (the organisation has not connected LINE), `failed` and
     `retrying`. A `notify: round` line with `err` is a failure to read
     in the journal. Notices more than a day old are never sent: in the
     first round after pushing comes on, each of those waiting in an
     organisation that has connected LINE counts as `failed`, whoever it
     is for, so that round's `failed` does not show that the test
     failed. Notices made before migration 0021 are never sent at all.
     Read the test notice's own state with the same read-only command as
     the check, with this query in place of the first:

     ```sql
     SELECT n.created_at, n.push_state, n.push_tries, n.pushed_at
     FROM notifications n
     JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
     JOIN units u ON u.org_id = r.org_id AND u.id = r.unit_id
     JOIN orgs o ON o.id = n.org_id
     WHERE o.slug = '<slug>' AND u.name = 'Stage 2 LINE test'
     ORDER BY n.created_at;
     ```

     - `sent`: LINE took the message. If it did not arrive, check that
       the tester added the Official Account as a friend and has not
       blocked it.
     - `pending` with `push_tries` 0, or `sending`: it waits for, or is
       in, a round; read it again in a minute.
     - `pending` with `push_tries` 1 or more (the round's `retrying`):
       LINE was busy or over a rate limit (408, 429 or 5xx), or the
       server could not reach it. Vein tries again by itself after 1, 5
       and 15 minutes and then an hour, and fails it after its fifth try,
       or once it is a day old. Nothing to fix in Vein; check the
       server's outbound HTTPS and LINE's status.
     - `failed`: final; Vein never sends it again, even after a fix. With
       `push_tries` under 5, LINE refused it: any 4xx answer except 408,
       409 and 429, or a redirect, such as a token LINE does not accept, or a user ID
       from another LINE provider, when the Messaging API channel is not
       under the same provider as the Login channel the tester linked
       through (step 1). Vein does not log LINE's answer, so check both:
       the token, with Change the channel or its secret and token in
       Settings (the same Login channel ID keeps the links), and the
       provider. With `push_tries` 5, every try failed as for `pending`.
     - `unlinked`: the tester had not linked LINE in this organisation;
       `no_channel`: step 2 is not done.

     After a fix, make a new test notice: Vein does not resend a failed
     one. In Roster, choose `Stage 2 LINE test` and next month, Add a
     shift for the tester, and Publish, then read its state again. To
     stop pushing meanwhile, comment `VEIN_LINE_PUSH=on` out again,
     restart, and check `systemctl is-active` as above; the notices stay
     in the app.
   - **Clean up (human, the Org Admin).** In Roster, on each
     `Stage 2 LINE test` roster, open the test shift and Remove it (the
     button Remove and its code); then in
     People, Units and invite for the tester, Remove `Stage 2 LINE test`.
     Vein cannot delete a unit, so the unit stays, with no member.

   Record that the message arrived, the check's counts and the
   cleanup, not the message's content.
4. **Tell the ward (human, the Org Admin).** Staff link LINE from the
   app's notices, with Link LINE (AC-09), add the hospital's Official
   Account as a friend in LINE, since LINE delivers a push only to a
   friend who has not blocked the account, and may turn on Send me the
   daily digest under My account (AC-49). Someone who does not link LINE
   keeps every notice in the app (AC-10).
5. **PDPA requests (human, the hospital).** **Decision (open question 5,
   who takes requests):** the hospital names who receives a person's
   request about their data; this runbook does not name them. Record the
   role named, not the person's contact details. A person downloads their
   own data under My account, Download my data.
   - **Export for a request made another way.** Someone who holds
     `people.manage` at the person's home unit, and covers every role the
     person is assigned, opens People, Units and invite for the person,
     and under Personal data uses Download this person’s data, then hands
     the file over. Vein records that export in the audit log
     (`person.data_exported`).
   - **Erase.** They first Switch off the person in People (the button
     Switch off and their name), then, under Personal data, tick "I
     understand erasing cannot be undone. The audit log keeps their
     name." and Erase their data (AC-61). A refusal, "You are not allowed
     to do this." (403), means the caller does not hold `people.manage`
     at the person's home unit, or does not cover every role the person
     is assigned; ask an Org Admin.
   - **What Erase does.** Vein deletes their password and one-time codes,
     sessions, LINE link, digest subscription, role assignments and
     notices; replaces every reason they wrote with "(erased)" (AC-65):
     on the listings they made, on the trade requests they rejected, in
     the trades they decided, approving, rejecting or reassigning, and in
     the audit events they made; and anonymises their name, to
     "(erased)", and their staff ID, to `erased-` and their Vein ID. A
     reason Vein closed a request with, such as `shift_changed`, is a
     code, not their words, and stays. Vein records `person.erased`, and
     the audit log keeps its events, their kinds and times, and the names
     it holds. An erased person cannot be reactivated, and an erasure
     cannot be undone.
   - **The anonymiser.** Vein also erases by itself the staff
     deactivated a year ago or more: when vein-api starts and then every
     `VEIN_ANONYMISE_INTERVAL` (default 1h; `0` turns it off). It takes a
     duration of at least `1s` with its unit; any other value stops
     vein-api. Its erasures cannot be undone either. Each run also
     deletes the sessions and LINE link requests that expired more than a
     day ago (AC-67), so pausing it keeps those too. To pause it, set
     `VEIN_ANONYMISE_INTERVAL=0` in `vein.env`, restart vein-api and
     check `systemctl is-active` as in step 3.

   Record each request, its date and what was done, without the person's
   data. For each erasure done in the app, record the staff ID People
   shows once it is done, `erased-` and 32 letters and digits: it names
   no one, and step 6 needs every such erasure to repeat it after a
   restore.
6. **Backups after an erasure (human).** **Decision (open question 5 here
   and in Plan 6, backups):** how long backups may keep an erased person's
   data is the hospital's and the product owner's decision, through Backup
   retention (Before go live); this runbook does not set it. Until a
   shorter retention is decided, an erased person's data stays in the
   dumps and RDS snapshots taken before the erasure until they age out
   under the retention in force. Restoring one of those into the live
   database brings the data back, with their LINE link and notices, so
   restore this way (the monthly drill's `vein_restore`, which no vein-api
   serves, needs none of it):

   - Before the restore, stop vein-api (`sudo systemctl stop vein-api`)
     and comment `VEIN_LINE_PUSH=on` out in `/etc/vein/vein.env`.
   - Restore as When it goes wrong says, and start vein-api; check
     `systemctl is-active` as in step 3. Pushing stays off.
   - The anonymiser runs when vein-api starts, unless
     `VEIN_ANONYMISE_INTERVAL` is `0`, and erases again the staff
     deactivated a year ago or more, so it repeats its own erasures;
     `journalctl -u vein-api --since -10min | grep 'pdpa: anonymis'`
     shows a count if it erased anyone and any failure. It does not
     repeat erasures done in the app: the step 5 record must list every
     one of them.
   - For each erasure the record lists since the backup's time, find the
     person with the read-only command of step 3 and this query, its
     32 letters and digits in place of `<id>`, and do not record what it
     prints:

     ```sql
     SELECT staff_id, active, erased_at IS NOT NULL AS erased
     FROM persons WHERE replace(id::text, '-', '') = '<id>';
     ```

     Then, in People, find them by that staff ID, Switch them off if
     they are active, and Erase their data again, as in step 5.
   - Only once every one is erased again, uncomment `VEIN_LINE_PUSH=on`,
     restart vein-api and check `systemctl is-active` as in step 3.
     Record the restore, the backup's time and each erasure repeated.

### Every month

**(human)** In the first week after each month ends, Bangkok time:

- **Availability.** Run `availability.sh` for the month, as Monitoring
  says, only once the month has ended: it counts hours not yet past as
  down. Record the printed line, each outage and its cause, in a new file
  `docs/raw/<YYYY-MM>-pilot-availability.md`. Its exit code is the
  verdict (0 at or over 99.5%); the printed figure is rounded to 2
  decimals. The go-live month counts the hours before the monitor existed
  as down, so record its line marked partial; the first full month is
  AC-60's first measured evidence. The story review cites these files.
- **The certificate.** Read its expiry date by hand with the
  `openssl s_client` command in Monitoring, since the health check does
  not validate it, and record it in the same file. vein-api renews 30 days
  before expiry, so fewer than 30 days left means renewal is failing: see
  `journalctl -u vein-api`.
- **A restore drill**, as in step 8, but from the newest dump in the
  bucket, not the server. This is the check that a dump is whole, which
  `backup.sh`'s `pg_restore --list` is not. On the operator's own
  machine, with their own AWS credentials, find the newest dump and
  presign it for 15 minutes:

  ```sh
  aws s3 ls --region ap-southeast-7 s3://<DumpBucket>/
  aws s3 presign --region ap-southeast-7 s3://<DumpBucket>/<newest>.dump --expires-in 900
  ```

  The dump holds every organisation's data, so in the Session Manager
  shell `vein-owner` fetches it, with `umask 077`, into its own
  `/var/backups/vein` as `drill.dump`, a name `backup.sh` neither counts
  nor removes. The link is read and handed to `curl` as in step 4. Read
  the two roles' passwords into the shell as in step 4, then:

  ```sh
  cd /
  stty -echo; read -r link; stty echo
  printf 'url = "%s"\n' "$link" |
    sudo -u vein-owner sh -c 'umask 077 && exec curl -fsSo /var/backups/vein/drill.dump -K -'
  unset link
  psql "postgres://vein_admin@<DatabaseHost>:5432/postgres?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem" \
    -v ON_ERROR_STOP=1 -v database=vein_restore -f /opt/vein/current/deploy/sql/roles.sql
  unset VEIN_OWNER_PASSWORD VEIN_APP_PASSWORD
  url='postgres://vein_owner@<DatabaseHost>:5432/vein_restore?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem'
  time sudo systemd-run --pipe --wait -p User=vein-owner -p EnvironmentFile=/etc/vein/owner.env \
    -E VEIN_RESTORE_URL="$url" /opt/vein/current/deploy/restore.sh /var/backups/vein/drill.dump
  sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass VEIN_MIGRATE_URL="$url" \
    /opt/vein/current/bin/vein-api migrate
  sudo systemd-run --pipe --wait -p User=vein-owner -p EnvironmentFile=/etc/vein/owner.env \
    /usr/bin/psql "$url" -X -At -c 'SELECT count(*) FROM orgs'
  psql "postgres://vein_admin@<DatabaseHost>:5432/postgres?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem" \
    -c 'SET ROLE vein_owner' -c 'DROP DATABASE vein_restore'
  sudo rm -f /var/backups/vein/drill.dump
  ```

  The count must be 1. Record the time the restore took. If the last
  month's drill stopped part way, drop `vein_restore` first, with the
  `DROP DATABASE` command above, and remove any `drill.dump` left behind.
- **Security updates.** `sudo dnf upgrade --security -y && sudo reboot` in
  a quiet hour, outside 02:00 to 03:00; the minutes it takes count against
  the month.
- **PostgreSQL's minor version.** List the 17 versions with
  `aws rds describe-db-engine-versions --engine postgres --engine-version 17 --region ap-southeast-7`
  and, if one is newer than the stack's, upgrade as Hosting says.
- **Releases and cost.** Keep the running release and the one before it
  in `/opt/vein/releases`, and remove older ones. Note the month's AWS
  cost beside the budget.

### When it goes wrong

**(human)** Record each incident, its cause and its minutes down in the
month's availability file.

- **vein-api stops:** systemd restarts it 2 seconds later, every time; see
  `systemctl status vein-api` and `journalctl -u vein-api`.
- **The server's host fails or hangs:** the stack's alarms move it to new
  hardware with the same address and disk, or reboot it. If it does not
  come back, rebuild it from the same `ServerImageId` and redo step 4.
- **The database is lost or damaged:** once Stage 2 has begun, follow its
  step 6 around any restore into the live database. Restore RDS to a point
  in time into a new instance. Without network arguments RDS would put it in the
  default VPC, where it can be public, so give it the stack's database
  subnet group and security group, keep it private and protect it from
  deletion. On the operator's own machine, look the two up, then restore:

  ```sh
  aws cloudformation describe-stack-resource --region ap-southeast-7 --stack-name vein-pilot \
    --logical-resource-id DatabaseSubnetGroup --query StackResourceDetail.PhysicalResourceId --output text
  aws cloudformation describe-stack-resource --region ap-southeast-7 --stack-name vein-pilot \
    --logical-resource-id DatabaseSecurityGroup --query StackResourceDetail.PhysicalResourceId --output text
  aws rds restore-db-instance-to-point-in-time --region ap-southeast-7 \
    --source-db-instance-identifier <DBInstanceIdentifier> \
    --target-db-instance-identifier <new instance name> --restore-time <UTC time> \
    --db-subnet-group-name <DatabaseSubnetGroup> --vpc-security-group-ids <DatabaseSecurityGroup> \
    --db-instance-class <DatabaseInstanceClass> --no-publicly-accessible --deletion-protection \
    --no-auto-minor-version-upgrade --copy-tags-to-snapshot
  ```

  The new instance is outside the stack: CloudFormation neither manages
  nor watches it, and the stack's `Database` is still the old one, so
  record it in the incident and bring it under the stack as a planned
  change. Redo step 2's region evidence for it (`aws rds
  describe-db-instances --region ap-southeast-7`) and record it (AC-62).
  Then point `VEIN_DATABASE_URL`, `VEIN_MIGRATE_URL` and both password
  files at its host, and restart `vein-api`. If RDS's own backups are
  gone, restore the newest dump from the bucket into a new database as
  the monthly restore drill does, and migrate it with step 8's migrate
  command, never with `owner.env` loaded, which names the live database.
- **A release is bad:** roll back (Install).
- **No alert email came for an outage:** check the subscription again
  (Monitoring); a new `AlertEmail` needs its own confirmation.
- **A certificate fails to renew:** read `journalctl -u vein-api`; check
  that port 80 still answers and that `/var/lib/vein/tls` is writable.

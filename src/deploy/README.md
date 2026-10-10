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
(these scripts, the units and the templates, and of `aws/` the Bangkok
stack's three files, not the monitor's) and `VERSION`.
It writes the checksum with `sha256sum`, or `shasum -a 256` where that is
missing, as on stock macOS; both write the line `sha256sum -c` reads. The
files in the archive are readable by all and the programs executable,
whatever the checkout's modes or the umask, and a failed build leaves
nothing in `dist/`.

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
template against AWS's own schema yet. Until CI does (VEIN-069), run them
on a machine that has them; each must exit 0:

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

1. `sudo dnf install -y postgresql17` for psql and pg_dump, and fetch the
   RDS CA bundle for `ap-southeast-7` to `/etc/vein/database-ca.pem`;
2. read the two roles' passwords (`OwnerPasswordSecret`,
   `AppPasswordSecret`) with
   `aws secretsmanager get-secret-value --region ap-southeast-7 --secret-id <arn>`,
   into the environment only, never onto the command line or into a file
   other than the two password files;
3. **(human)** run `sql/roles.sql` as `vein_admin` (Database roles) with an
   operator's own credentials. The server's role cannot read
   `vein_admin`'s password: anything on the server that could would
   bypass row-level security. On the operator's own machine, with their
   own AWS credentials, read it with
   `aws secretsmanager get-secret-value --region ap-southeast-7 --secret-id <DatabaseAdminSecret> --query SecretString --output text`
   (its `password` field). In the Session Manager shell, run the Database
   roles command with no admin password in the URL or the environment, so
   psql asks for it, and paste it at the prompt. Store it nowhere on the
   server;
4. install the release (Install). The release carries `deploy/aws/`. In
   `owner.env`, set `VEIN_BACKUP_UPLOAD` to
   `/opt/vein/current/deploy/aws/upload-backup.sh` and
   `VEIN_BACKUP_BUCKET` to the `DumpBucket` output;
5. run `sudo systemctl start vein-backup.service` once and check, with
   `aws s3 ls --region ap-southeast-7 s3://<DumpBucket>/`, that the dump
   arrived.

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

**Checks to run by hand.** As for the Bangkok stack, until CI does
(VEIN-069), run these on a machine that has the tools; each must exit 0:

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

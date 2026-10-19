# Vein server

The Vein API: a Go module backed by PostgreSQL. The design is in
[`docs/stories/2026-10-03-vein-m1-design.md`](../../docs/stories/2026-10-03-vein-m1-design.md)
and the delivery sequence in
[`docs/plans/2026-10-03-vein-m1-roadmap.md`](../../docs/plans/2026-10-03-vein-m1-roadmap.md).

## Run it

**Warning:** these steps create a PostgreSQL superuser, `vein`, whose
password is public; read [Credentials](#credentials) before running any
of them.

Requires a machine only you use (see [Credentials](#credentials)), Go 1.25
or newer, and PostgreSQL 16 or newer on `127.0.0.1:55432`. From Go 1.21 on, the default `GOTOOLCHAIN=auto` downloads the toolchain
`go.mod` names if yours is older. Run every command from `src/server/`.

Start PostgreSQL 17 with Docker, or see [Without Docker](#without-docker),
then run the unit and database tests:

```sh
docker compose up -d --wait
go test -race ./...
```

Apply the migrations as the schema owner, then serve as the application
role on `VEIN_ADDR`, which defaults to `:8080` (to `127.0.0.1:8080` with
`VEIN_WEB_DEV_URL`; see
[Organisations and sign-in](#organisations-and-sign-in)).

```sh
export VEIN_MIGRATE_URL='postgres://vein:vein@localhost:55432/vein?sslmode=disable'
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
go run ./cmd/vein-api migrate
go run ./cmd/vein-api
```

From another terminal, `curl localhost:8080/healthz` answers
`{"status":"ok"}`.

### Settings in a YAML file

Instead of exporting each setting, put them in `config.yaml` in the
directory `vein-api` runs from (copy `config.example.yaml`), or in the
file `VEIN_CONFIG` names. A key is a path of names joined by `:`, written
flat or nested, and sets the variable named by the path in upper case
with each `:`, `-` and `.` made `_`:

```yaml
vein:addr: ":8080"          # VEIN_ADDR
vein:
  base_domain: localhost    # VEIN_BASE_DOMAIN
  notify:interval: 30s      # VEIN_NOTIFY_INTERVAL
```

`vein-api` also reads `.env` from the same directory, or the file
`VEIN_ENV_FILE` names: `NAME=value` lines, as systemd's `EnvironmentFile`
reads them. The environment overrides the env file, which overrides the
YAML file; an empty value counts as unset and never hides a YAML value.
A file `VEIN_CONFIG` or `VEIN_ENV_FILE` names must exist; a missing
`config.yaml` or `.env` is skipped. Keep passwords and secrets in the env
file or the environment, never in the YAML file, and both files out of
git (`.gitignore` ignores them in `src/server/`).

`vein-api` with no argument serves, `vein-api migrate` migrates, and
`vein-api create-org` creates an organisation (see
[Organisations and sign-in](#organisations-and-sign-in)), and
`vein-api version` prints the build's version (`dev` unless the build set
it, as `src/deploy/build-release.sh` does); it refuses any other command,
and any argument or flag a command does not take, by its position (the
first word after `vein-api` is argument 1), never quoting it: a word
pasted by mistake may be a connection URL with its password (AC-71).
Every command logs to stderr, as text lines, or as one JSON object per
line with `VEIN_LOG_FORMAT=json`; serving logs its version and address
when it starts. The error a command exits 1 on is, with
`VEIN_LOG_FORMAT=json`, one JSON object at level `ERROR` with the error
in `err`; with text logs, and for an invalid `VEIN_LOG_FORMAT`, it is a
plain `vein-api: <error>` line. `VEIN_LOG_LEVEL` (`debug`, `info`, the
default, `warn` or `error`) sets the least level logged.

Server code logs only through `internal/logging`: `logging.Info(ctx, msg,
kv...)`, `logging.Warn`, `logging.Debug`, and `logging.Error(ctx, msg, err,
kv...)`, which puts the error under `err`; a test fails on any other log
call. A message is a fixed string, `"component: what happened"`, with
values in fields, never formatted into it. Fields many lines share go
through the package's helpers, such as `logging.Route(path)`,
`logging.Person(id)` and `logging.Count(n)`, so each is spelled and typed
the same everywhere; a key one line alone uses is a plain string. Every key
is snake_case, and a test fails on a message that is not a string literal
or a key that is not snake_case. Every line of an API request carries `request_id`, new for each
request and sent back in the `X-Request-ID` header (one the client sends is
ignored); `org`; and once signed in `user`, the person's internal ID, and
`correlation_id`, their session's ID, the same across the session's
requests. Logs never hold secrets or personal data: wrap a secret in
`logging.Secret(v)`, logged as `[REDACTED]`, and personal data, such as a
staff ID, name, phone, email or LINE user ID, in `logging.PII(v)`, logged
as `[omitted]`; trace a person by their internal ID. As a safety net, any
field whose key is on `logging.DefaultRedactKeys` or `VEIN_LOG_REDACT_KEYS`
(comma-separated, or a YAML list) is logged as `[REDACTED]`, at any depth,
matching keys ignoring case, `_` and `-`.

Serving never migrates. It connects through
`db.OpenApp`, which refuses a role that row-level security does not
restrict: a superuser, a role with `BYPASSRLS`, the owner of any table
with row-level security, forced or not, or a role that is a member of one
of these in any way, a membership granted `WITH INHERIT FALSE` or
`WITH SET FALSE` included. It checks the connection's current role, its
session role, which `RESET ROLE` returns to, and the role that logged it
in, which `SET SESSION AUTHORIZATION` leaves in place and
`RESET SESSION AUTHORIZATION` returns to, as `pg_stat_activity` shows it
for the connection's own backend. It also refuses a database with no
`tenant_isolation` policy yet, which only a migrated one has. `OpenApp`
cannot tell whether every migration has run, so run `migrate` first. Its
pool makes the same check on every connection it opens, not only the
first, within 5 seconds, and closes one it refuses or cannot check in
time, so the call that needed it fails: with the refusal, or, for a check
that ran out of time, with an error wrapping `context.DeadlineExceeded`.
With
`db.OpenAppConfig`, the check runs after the configuration's own
`AfterConnect`; it refuses only a role that row-level security does not
restrict, not another server, database or role, so the configuration's
hooks (`BeforeConnect`, `AfterConnect`), its `DialFunc` and its fallbacks
must not change the role or the server a connection reaches. The pool also
refuses a new connection that the configuration's `AfterConnect` left with
any of the session state the release check looks for (rule 7).
`OpenAppConfig` refuses a configuration that sets `PrepareConn`,
`BeforeAcquire` or `ShouldPing`, or whose `ConnConfig.Tracer` is a
`pgxpool.AcquireTracer`, since pgxpool runs each of these on a connection
each time it lends it, after the release check. A tracer that is only a
`pgx.QueryTracer` or a `pgxpool.ReleaseTracer` is accepted: a release is
traced before the release check runs. On
SIGINT or SIGTERM the server stops accepting connections and waits up to 10
seconds for requests in flight; a second signal ends it at once.

### Organisations and sign-in

Each organisation is served at its own subdomain, `<slug>.<base domain>`,
and the server finds the organisation from the request's host. Every API
path is under `/api/v1`, and any other path under `/api` answers 404; the
contract is [`internal/httpapi/openapi.json`](internal/httpapi/openapi.json).
Serving reads these settings, besides `VEIN_DATABASE_URL` and `VEIN_ADDR`,
and refuses to start on a bad one:

| Variable | Default | Meaning |
|---|---|---|
| `VEIN_BASE_DOMAIN` | `localhost` | The domain each organisation is a subdomain of, such as `vein.example`: a bare domain, with no port, scheme or path. Off `localhost`, the session cookie is `__Host-vein_session`: `Secure`, `HttpOnly`, on `Path=/` and with no `Domain`, so only the organisation's exact host can set or read it (AC-70); serve over HTTPS. On `localhost`, over plain HTTP, where a browser refuses that name, it is `vein_dev_session`, not `Secure`. A cookie under M1's name, `vein_session`, is not honoured: after the release that renamed it, everyone signs in once. |
| `VEIN_WEB_DIR` | unset: no app | The app's static export, `../web/out` after `pnpm build` in `src/web`, read once when the server starts, so restart the server after a new build. Every path that `/api` and `GET /healthz` do not take is the app's: the page `<path>.html` or `<path>/index.html`, else the file the path names, else `404.html` with status 404. A path with a segment starting with `.`, other than `.well-known`, is always the 404 page. Each page is sent under a Content-Security-Policy that allows its own inline scripts by their hashes and nothing else inline. |
| `VEIN_WEB_DEV_URL` | unset | Development only: the address of `pnpm dev` (`next dev`) on this machine, `localhost`, `127.0.0.1` or `[::1]`, such as `http://127.0.0.1:3000`. The server passes the app's paths to it with the host unchanged. Not with `VEIN_WEB_DIR`, and only with the base domain `localhost`. While it is set, `VEIN_ADDR` defaults to `127.0.0.1:8080` and must be a loopback address, since the dev server runs whatever code it is sent. |
| `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through at an organisation that has not connected its own LINE Official Account in Settings (`PUT /api/v1/settings/line`); once it has, linking uses the organisation's channel. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as each channel's callback URL. |
| `VEIN_TLS_CACHE_DIR` | unset: plain HTTP | Production: serve HTTPS on `VEIN_HTTPS_ADDR` with a Let's Encrypt certificate for each organisation's address, kept in this directory, which must survive restarts; serve creates it (mode 0700) and refuses to start if it cannot write there. `VEIN_ADDR` then defaults to `:80` and only answers the certificate challenges and redirects an organisation's address to HTTPS (any other Host gets 404). HTTPS needs TLS 1.2 or later. A certificate is asked for only for `<slug>.<base domain>` with a slug an organisation has. Every HTTPS answer carries `Strict-Transport-Security`. Not with the base domain `localhost` or `VEIN_WEB_DEV_URL`. |
| `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
| `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. An organisation whose stored time zone the server cannot load is swept all the same, with a warning naming it and the zone (AC-66). |
| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. An organisation whose stored time zone the server cannot load gets no digest, and a warning naming it and the zone, once a UTC day (AC-66). |
| `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration of at least `1s`, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one, and an organisation where some people fail to erase keeps the others' erasures. A shutdown during a round lets the organisation in progress finish and commit, for up to ten seconds, and skips the rest. Each round then deletes, in every organisation, the sessions and LINE link requests that expired more than a day ago (AC-67), and logs how many; `0` turns that off too. |
| `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
| `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
| `VEIN_SIGNIN_ADDRESS_LIMIT`, `VEIN_SIGNIN_ADDRESS_WINDOW` | `100`, `15m` | Password spraying (AC-68): once a client address has had this many failed sign-ins, across any staff IDs, within the window, which starts at its first failure, every sign-in from it answers 429 `locked` until the window ends, whether or not the staff ID exists and before any is looked up. A whole number of at least 1, and a Go duration from `1m` to `24h`. A hospital may reach Vein from one NAT address, so keep the limit well above its staff's mistyped passwords in one window; the server logs a warning naming the address each time one reaches it. The counts are in memory: a restart clears them. Each person's own lock, 10 wrong secrets in a row for 15 minutes, works as before. |
| `VEIN_TRUSTED_PROXIES` | unset: none | The proxies in front of the server, as IP addresses or CIDR prefixes separated by commas (a list in the YAML file), such as `10.0.0.0/8`. A request from one of them is counted under the right-most address of `X-Forwarded-For` that is not one of them; with none set, `X-Forwarded-For` is never read and a request counts under the address that connected. Leave it unset while `vein-api` serves HTTPS itself, as `src/deploy` does; behind a proxy, set it, or every sign-in counts under the proxy's address. |
| `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |

Create an organisation with its first Org Admin, who gets a one-time code
to sign in with (valid 72 hours). Like serving, `create-org` connects as
the application role from `VEIN_DATABASE_URL`, on a migrated database. The
organisation's time zone is `Asia/Bangkok` unless `-time-zone` names
another IANA zone, such as `Asia/Tokyo`; a name that is not one is refused,
and the database refuses it too, however it is written (migration 0026,
AC-66):

```sh
go run ./cmd/vein-api create-org -name 'Wattana Hospital' -slug wattana -admin-staff-id A0001 -admin-name 'Somchai Jaidee'
```

It prints the organisation's address, the first Org Admin and the code,
and nothing else keeps the code; to invite again, an Org Admin uses
`POST /api/v1/people/{id}/invite`. With the default base domain, open
`http://wattana.localhost:8080/first-sign-in`. Chrome and Firefox send
every `*.localhost` name to this machine; Safari may not, so add each
organisation you use to `/etc/hosts` (`sudo` needed):

```sh
echo '127.0.0.1 wattana.localhost' | sudo tee -a /etc/hosts
```

For `curl`, name the host: `curl -H 'Host: wattana.localhost:8080' 127.0.0.1:8080/api/v1/org`.

The Org Admin then sets the organisation up from admin home, `/admin`: the
setup checklist (AC-07) leads through the unit tree, tracks and ranks,
shift types, people (an `.xlsx` staff list, `POST /api/v1/people/import`),
roles, the rules and the settings. Staff IDs match ignoring the case of A
to Z, at sign-in and in an import (migration 0011).

A Roster Manager then fills a unit's month at `/roster`: they download the
month's template (`GET /api/v1/units/{id}/rosters/{month}/template`), type
the shift codes, check the file and import it
(`POST /api/v1/units/{id}/rosters/{month}/import`). With `"apply": false`
the import previews what it would add, remove and keep, the problems of the
rows and cells it leaves out, whose shifts stay as they are, and the traded
shifts and vacancies it never changes; applying it needs the preview's
`revision` and `planFingerprint`, and answers 409 `roster_stale` when the
roster or the plan has changed since. A shift that changed hands through an
approved trade or an emergency reassignment is never removed, by hand or by
an import: the database keeps it with its decisions (migration 0023), and
the API answers 409 `shift_traded` (AC-63). They edit single shifts and
publish the Draft (`POST /api/v1/rosters/{id}/publish`). Each active member of the
unit then gets an in-app notice (`GET /api/v1/notifications`, the unread
first, then the newest, 50 at most, and the unread count;
`POST /api/v1/notifications/read` marks up to 50 read). A person may opt
in to a daily digest of the new listings and vacancies they can book, at
18:00 or a time they choose (`GET` and `PUT /api/v1/digest`). Times are worked
out and shown in the organisation's time zone, `Asia/Bangkok` by default.

Staff then see their published shifts: their own over a range of up to 42
days (`GET /api/v1/my-shifts?from=&to=`), every shift of their units on one
day (`GET /api/v1/unit-shifts?date=`), and one shift with its history
(`GET /api/v1/shifts/{id}`, 404 for a shift they may not see). People
who hold `roster.view` at a unit see its published shifts too. A range that
ends before it starts, or covers more than 42 days, answers 422
`range_invalid`. A Draft's shifts are left out of both lists, and its
detail opens only for those who manage its roster. The session says
whether LINE can be linked at all (`lineAvailable`).

### Without Docker

Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
`dev/initdb/01-roles.sql` create:
- the superuser `vein`, with password `vein`, which owns the schema;
- the login role `vein_app`, with password `vein_app`, which the
  migrations grant privileges to by name;
- the databases `vein` and `vein_test`, owned by `vein`, in the UTF8
  encoding the migrations' name checks need.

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

To use a server you already run on `127.0.0.1:55432` instead, it must
hold nothing else and listen only on loopback: as one of its superusers,
run `SHOW listen_addresses;`, which must print only `localhost` or
loopback addresses, such as `127.0.0.1` or `::1`. If it prints anything
else, create the server above or use Docker instead. Otherwise run these
as one of its superusers, then the `psql … -f dev/initdb/01-roles.sql`
command from the block above:

```sql
CREATE ROLE vein SUPERUSER LOGIN PASSWORD 'vein';
CREATE DATABASE vein OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0;
```

Like `01-roles.sql` for `vein_test`, this makes `vein` UTF8, with the C
locale every platform has, whatever the server's defaults.

### Credentials

`vein` is a superuser with a public password, and the server takes
connections on `127.0.0.1:55432`, so any account on the machine can log in
as `vein` and run programs, through `COPY … TO PROGRAM`, as the account
that runs PostgreSQL: yours, if you followed
[Without Docker](#without-docker). Run that server only on a machine no
one else uses, and keep nothing else on it. To shut out the machine's
other accounts too, give both roles new passwords once the server is up:

```sh
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c '\password vein' -c '\password vein_app'
```

Each `\password` asks for the new password twice and sends the server
only its hash. Then put the new passwords in `VEIN_MIGRATE_URL`,
`VEIN_DATABASE_URL`, `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`,
percent-encoding any character but a letter, digit, `-`, `.`, `_` or `~`,
and use the new `vein` password wherever a command here has
`PGPASSWORD=vein`. A new server, such as one after `docker compose down -v`,
has the public passwords again.

### Test database

Each package's test binary runs its tests in a database of its own,
`vein_test_` and a run ID of 8 hex digits, which `internal/testdb` copies
from a migrated template when the first test needs it and drops when the
tests end. Every package whose tests use `internal/testdb` runs them
through `testdb.Run`, which `New`, `Admin` and `Scratch` require:

```go
func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
```

The template is `vein_test_template_` and the first 12 hex digits of the
migrations' SHA-256 (`db.MigrationsSum`): UTF8 with the C locale, as
`dev/initdb` makes `vein_test`, migrated, and closed to connections. The
first binary to find it missing builds it, under an advisory lock, so
binaries that start together, as `go test ./...` starts them, wait for one
build; later runs reuse it. A change to the migrations builds a new one
and drops the old.

The tests connect as the schema owner through `VEIN_TEST_ADMIN_URL`, which
defaults to `postgres://vein:vein@localhost:55432/vein_test?sslmode=disable`,
and as the application role through `VEIN_TEST_APP_URL`, which defaults to
`postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable`.
Both must be `postgres://` or `postgresql://` URLs with a user, and the
owner must be a superuser. The database they name, `vein_test`, is the
maintenance database: `internal/testdb` connects to it to make and drop the
test databases and to hold its locks, and writes nothing in it, so it
stays empty. Under Docker, `vein` keeps the image's default locale,
en_US.utf8, and only `vein_test` and the test databases are C, so the tests
cannot catch behaviour that differs under the image's locale, such as the
order in which `track.List` returns tracks by name. Its tests' order
assertions use ASCII names that sort the same under C and en_US, so none of
them checks an order that depends on the locale.

The tests of the deployment scripts in `src/deploy` run PostgreSQL's
client programs, `psql`, `pg_dump` and `pg_restore`, from the directory
`VEIN_PG_BIN` names, such as `/usr/lib/postgresql/17/bin`, or else from
`PATH`. Their major version must be at least the server's. Without them
those tests skip; with `VEIN_TEST_REQUIRE_PG_TOOLS=1`, as CI sets, they
fail instead.

Some tests create databases and roles of their own, superuser and
`BYPASSRLS` roles among them, named by `testdb.ScratchName`:
`vein_scratch_`, the run ID, a kind such as `db` or `role`, and 12 random
hex digits. Each test drops its own when it ends. A run killed before then
leaves its database and these behind; while a binary runs it holds an
advisory lock on its run ID, and the next binary to start drops every
`vein_test_` database and `vein_scratch_` database and role whose run no
binary holds. Older names, `vein_scratch_` and 12 hex digits or a Unix
time, are from before `testdb.Run`: the `cmd/vein-api` tests drop such
databases of their own once over an hour old; drop the rest by hand, or
reset everything as below. Run the tests only on a server you can lose.

To start again from an empty test database:

```sh
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c "CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"
```

With Docker, `docker compose down -v` resets everything.

### Load test

`internal/loadtest` holds AC-75's load test, which CI runs in a step of
its own: it seeds an organisation of 5,000 staff in 200 units, with two
published months and six kept, into a scratch database, and times Open
for me, the dashboard's open shifts and the first pages of the approvals
queue, People and the role assignments through the API. Each read's
median of nine, after two warm-ups, must be under a second, and its
statements within the read's cap. It skips unless `VEIN_LOAD_TEST` is
set, and takes a minute or two; run it without `-race`, which would time
the race detector rather than Vein:

```sh
VEIN_LOAD_TEST=1 go test -count=1 -v -run '^TestAC75' ./internal/loadtest/
```

## Layout

| Path | Holds |
|---|---|
| `cmd/vein-api` | The server binary: serve (no argument), `migrate` and `create-org` |
| `internal/httpapi` | The HTTP server: `GET /healthz`, the JSON API under `/api/v1` (the route table in `routes.go`, the contract in `openapi.json`) and the app's files or the dev proxy (`web.go`) |
| `internal/db` | Connections (`Open`, and `OpenApp` and `OpenAppConfig`, which return the checked `AppPool`), `Migrate`, tenant scoping (`InOrg`), and the store helpers `CheckID`, `InSavepoint`, `ConstraintViolated` and `ErrNotFound` |
| `internal/db/migrations` | Forward-only SQL migrations, applied in name order |
| `internal/names` | Cleaning and checking the names every store takes |
| `internal/org` | Organisations, the unit tree, trading boundaries, settings and the setup checklist |
| `internal/track` | Profession tracks and rank ladders |
| `internal/people` | Staff and unit memberships, and applying an import |
| `internal/pdpa` | A person's data under PDPA (AC-61): exporting it, erasing it, and anonymising staff deactivated a year ago; and deleting the sessions and LINE link requests that expired more than a day ago (AC-67). A deactivated person cannot sign in, so until they are erased they get their export only through someone who manages people (`GET /api/v1/people/{id}/data`) |
| `internal/sheet` | Reading the first sheet of an `.xlsx` file within set bounds, which both imports share |
| `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
| `internal/roster` | Rosters and shifts: months, shift times in the organisation's time zone, the checks a shift passes, and what an import does |
| `internal/rosterimport` | Reading an `.xlsx` roster and matching its staff IDs and codes; writing the month's template |
| `internal/rosterexport` | Writing a published month's roster as an `.xlsx` file, each shift with its holder after trades (AC-51) |
| `internal/notice` | The in-app notices a person gets |
| `internal/shifttype` | Shift types and which one a roster code means at a unit |
| `internal/auth` | Password and code hashing, credentials, sessions |
| `internal/addrlimit` | Counting failed sign-ins per client network address, in memory, and finding a request's client address behind trusted proxies (AC-68) |
| `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
| `internal/audit` | The append-only audit log's writer, and its reader for the audit viewer (`GET /api/v1/audit-events`, AC-50) |
| `internal/line` | LINE Login, which links a person only with an ID token issued for their own link request, by its nonce, issuer, audience and expiry (AC-69), the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
| `internal/notify` | The notification work no request does: the reminders before the cutoff, the daily digests, pushing the outbox's notices to LINE, and the loop that serve runs |
| `internal/eligibility` | Who may book a shift (structural checks) |
| `internal/config` | Reading settings from a YAML file and an env file under the environment (see [Settings in a YAML file](#settings-in-a-yaml-file)) |
| `internal/testdb` | Test helpers: each test binary's own migrated database (`testdb.Run`), pools on it, and error assertions |
| `internal/loadtest` | AC-75's load test at hospital scale (see [Load test](#load-test)): tests only |
| `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |

## Tenancy rules

All organisations share one database, and PostgreSQL row-level security
keeps each to its own rows (AC-58). The migrations and stores follow these
rules; where the code departs from one, the rule names the exception.

**Tables.** In every tenant table:

1. The column `org_id uuid NOT NULL DEFAULT current_org_id() CONSTRAINT <table>_org_id_fkey REFERENCES orgs (id)`,
   with the foreign key named, so a store can map its refusal.
   `current_org_id()` is the organisation `db.InOrg` set for the
   transaction, and NULL outside one. An entity's ID is
   `id uuid NOT NULL DEFAULT gen_random_uuid()`, never a number from a
   sequence: every organisation would share the sequence, and its gaps
   would show each the others' inserts. `db.CheckID` takes only UUIDs. In
   `orgs` itself, `id` plays the part of `org_id`, and has no default:
   `org.Insert` sets it to `current_org_id()`.
2. Every primary key, unique constraint and unique index starts with
   `org_id`, every exclusion constraint compares `org_id WITH =`, and an
   entity's primary key is `(org_id, id)`. A key on `id` alone would tell
   one organisation, through a duplicate-key error, that another has that
   ID. An exception needs a review and an entry in the guard's
   `reviewedKeys`; the only one is `orgs_slug_unique`, because a slug is a
   public address, unique across organisations, that only an operator
   sets.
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
   Forcing it would not be enough, since the owner can turn it off again,
   so `OpenApp` refuses the owner of a forced table too.
5. `vein_app` holds `SELECT`, `INSERT`, `UPDATE` and `DELETE`, from the
   default privileges in `0001_tenancy.sql`, which reach only tables that
   `vein`, the role that runs the migrations, creates in schema `public`.
   It never holds `TRUNCATE`, `REFERENCES`, `TRIGGER` or, from PostgreSQL
   17, `MAINTAIN`, which row-level security does not restrict. An
   append-only table, such as `audit_events` (AC-50), is the exception to
   the default grants: its migration runs
   `REVOKE UPDATE, DELETE ON <table> FROM vein_app`, and `BEFORE` triggers
   refuse `UPDATE`, `DELETE` and `TRUNCATE` from every role, the schema
   owner's included. One change of `audit_events` gets past them, for PDPA
   erasure (AC-65, migration 0025): the free-text reason in an event an
   erased person made becomes `(erased)`, and nothing else of the event
   changes; `vein_app` makes it only through `erase_audit_reasons`
   (rule 6). The guard's `appendOnlyTables` lists such tables and
   requires, for each, an enabled `BEFORE UPDATE OR DELETE` row trigger and
   an enabled `BEFORE TRUNCATE` trigger, with no `WHEN` condition or column
   list.
6. No function is `SECURITY DEFINER` unless it is reviewed into the
   guard's `reviewedDefiners`, because such a function runs as its owner,
   whom row-level security does not restrict. A reviewed one is
   `LANGUAGE sql STABLE`, or `VOLATILE` if it is reviewed to write (`writes`
   in its entry), sets `search_path = pg_catalog, pg_temp` and no
   other setting, names every table with its schema, is owned by the owner
   of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
   then `GRANT EXECUTE … TO vein_app`), and returns no more than its
   purpose needs, and not a set; the guard pins its body and all of these.
   There are six: `org_by_slug` (migration 0006), which finds the
   organisation for a subdomain before anyone signs in and returns only its
   ID; `orgs_with_due_listings` (migration 0020), which finds the
   organisations the cutoff sweep must visit and returns only their IDs, as
   an array; `orgs_with_notice_work` (migrations 0021 and 0027), which finds the
   organisations the notifier must visit, as `orgs_with_due_listings`
   does; `orgs_with_lapsed_people` (migration 0022), which finds the
   organisations with someone the anonymiser must erase, as they do;
   `orgs_with_expired_sign_ins` (migration 0028), which finds the
   organisations with a session or a LINE link request the anonymiser's
   round must delete, as they do; and
   `erase_audit_reasons` (migration 0025), the one that writes, which marks
   the free-text reasons in the audit events of an erased person of the
   organisation the transaction is scoped to as `(erased)`, and returns
   only how many. Every view has `security_invoker`; otherwise it reads tables as its
   owner. A trigger
   function names each table it reads, and `public.current_org_id()`, with
   their schema, so that nothing earlier in the session's `search_path`,
   such as a temporary table, stands in for them, and sets
   `search_path = pg_catalog, pg_temp`. A trigger that refuses a
   row is a `BEFORE` row trigger, which runs ahead of the key and
   foreign-key checks, so it refuses alike whichever ID the row names. A
   check that must wait for the end of the transaction is a deferred
   constraint trigger instead; if it reads tenant tables, it refuses a row
   of another organisation rather than read it as absent, as
   `persons_home_required` does.

`TestAC58EveryTableHasTheTenantPolicy`, in `internal/db/db_test.go`,
checks every table, view, materialized view, foreign table, key, rule and
function outside PostgreSQL's own schemas, in one transaction. It fails if
`public.current_org_id()` does not exist or differs from migration 0001's
in body, result type, volatility, language, security, settings or owner;
on a table that lacks row-level security or the policy of rule 4, or has
another permissive policy; on a table on which `vein_app`, or any role it
is a member of, holds `TRUNCATE`, `REFERENCES` or `TRIGGER`; on a unique
index, primary key or foreign key of a tenant table that does not lead
with, or carry, `org_id` (rules 2 and 3), unless listed in `reviewedKeys`;
on a rewrite rule on any table, view or other relation, other than a
view's own `SELECT` rule, since a rule's actions run as the relation's
owner, even on a view with `security_invoker`; on a `SECURITY DEFINER`
function missing from `reviewedDefiners` or differing from its entry, and
on an entry naming no such function; on a
trigger function that does not set `search_path = pg_catalog, pg_temp`; on
any schema but `pg_toast` and the temporary schemas, `pg_catalog` and
`information_schema` included, that `vein_app`, or any role it is a
member of, owns or holds `CREATE` on, and on `CREATE` on the database
(the `TEMPORARY` privilege, which creates only in `pg_temp`, is fine), so
that no function or operator of `vein_app`'s can stand ahead of
`pg_catalog`'s on a `search_path`; on
a view, materialized view or foreign table missing from
`reviewedRelations`; on a listed view without `security_invoker`; on a
table in `appendOnlyTables` whose rows `vein_app`, or any role it is a
member of, may update, on the table or any column, or delete; and on a
list entry naming something that does not exist or, in `reviewedKeys`, a
key that needs no review. A materialized view or foreign table can carry
neither `security_invoker` nor row-level security, so list one only if it
holds no organisation's rows or `vein_app` cannot read it. A table that holds no organisation's data goes in
`nonTenantTables` instead, and its migration runs
`REVOKE ALL ON <table> FROM vein_app`, because the default privileges of
rule 5 grant `vein_app` DML on every table `vein` creates in `public`; the
test fails if `vein_app`, or any role it is a member of, holds any
privilege on it but `MAINTAIN`. `nonTenantTables` and `reviewedRelations`
are keyed `<schema>.<name>`, such as `public.schema_migrations`, and
`reviewedKeys` `<schema>.<table>.<key>`. The test does not check rule 1,
rule 2's exclusion constraints, that `vein_app` holds the privileges of
rule 5 and not `MAINTAIN`, or rule 6's schema names and trigger
conventions beyond the pinned `search_path`: review those, and every entry
in every list.

**Migrations** are forward-only. `db.Migrate` runs each file in
`internal/db/migrations` that `schema_migrations` does not list, in name
order, each in its own transaction, and records it there by its name
without `.sql`, such as `0001_tenancy`. It never runs or checks an applied
file again, so an edit to one reaches only the databases that have not
applied it, such as a fresh clone's or one rebuilt by
`docker compose down -v` or the reset above, which then differ from the
rest with no error. Never edit a file a database may have applied: a fix
is a new file, numbered after the last, such as `0006_<topic>.sql`, and
its SHA-256 goes into `migrationPins` in
`internal/db/migration_pins_test.go`: `TestEmbeddedMigrationsMatchTheirPins`
fails on an unpinned file, an edited one and a removed one. A file
must not contain a top-level `BEGIN`, `START TRANSACTION`, `COMMIT`, `END`,
`ROLLBACK`, `ABORT` or `PREPARE TRANSACTION`, which
`TestEmbeddedMigrationsHaveNoTransactionControl` fails on (`BEGIN … END`
in a dollar-quoted body, such as a PL/pgSQL function's, is fine), nor a
statement that cannot run in a transaction block, such as
`CREATE INDEX CONCURRENTLY`.

**Stores.**

7. Query tenant tables only inside `db.InOrg`, through the `pgx.Tx` it
   gives the store. `InOrg` takes only a `*db.AppPool`, which only
   `db.OpenApp` and `db.OpenAppConfig` make, so it never runs on the schema
   owner's pool. A transaction can leave state on its connection that
   outlives `COMMIT` and would reach the next caller, scoped or not. So an
   `AppPool` checks every connection released to it, with a timeout of 2
   seconds, after the configuration's own `AfterRelease`, if any, has kept
   it, and destroys one that holds any of these, or that it cannot check
   (which it logs), instead of lending it again:
   - a cursor declared `WITH HOLD`;
   - a temporary table (`ON COMMIT PRESERVE ROWS`, the default) or other
     temporary relation, a temporary type, such as an enum or domain, or a
     temporary function;
   - a channel the session listens on (`LISTEN`);
   - a session-level advisory lock;
   - a statement prepared with SQL `PREPARE`, or one prepared under any
     name but the one pgx derives from the statement's own text:
     `stmtcache_` (its statement cache) or `stmt_` (`Prepare` with the text
     as the name), then the first 24 bytes of the text's SHA-256 in hex. A
     name of that shape for another text does not count. pgx's own
     statements are kept, and the next caller can read their text, so pass
     every value as a parameter, never pasted into the SQL;
   - a current or session role other than the ones the connection started
     with, as a session-level `SET ROLE` leaves;
   - `app.org_id` set for the session, as `set_config('app.org_id', …, false)`
     or `SET app.org_id` does.

   It does not find any other custom setting set for the session, such as
   `SET app.note = …`: PostgreSQL does not list custom settings, so no
   query can. Nor does it look at ordinary settings set for the session,
   such as `search_path`, `application_name` or `statement_timeout`, which
   reach the next caller as they were left. Nor does it look for a
   temporary operator, collation or text-search object, such as a
   text-search configuration or dictionary.
   A plain `InOrg` commit, and ordinary queries, leave none of
   these, and the connection is kept. `AppPool` lends no connection of its
   own, only transactions and statements, so none goes back past the check;
   but the `pgx.Tx` a transaction gives has `Conn()`, the connection itself:
   never keep or use it after the transaction ends, when the connection may
   be another caller's. Should a connection with a held cursor reach
   `InOrg` anyway, `InOrg` closes every such cursor and returns
   `db.ErrOpenCursor`. Never leave any of the state above on a connection,
   nor a custom or ordinary setting set for the session, nor a temporary operator,
   collation or text-search object. Never set `org_id`, or compare it
   with an ID of your own: the default fills it and the policy filters
   it. The exception is `orgs.id`: `org.Insert` sets it to
   `current_org_id()`, and `org.lockOrg` writes it back unchanged to lock
   the organisation's row. The one read across organisations is
   `org.IDBySlug`, through the reviewed `org_by_slug` (rule 6), outside
   `InOrg`.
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
    release the organisation's lock; `org.Create` and `CreateOrg` run a
    transaction of their own, in which `org.Insert` writes in a savepoint.
    A deferred constraint trigger (rule 6) runs at `COMMIT`, outside
    every savepoint, so its refusal fails the whole transaction; `db.InOrg`
    returns it wrapped, and `db.ConstraintViolated` still matches it. No
    store sees that refusal, so the caller of `db.InOrg` maps it, with
    `db.ConstraintViolated`. A store whose write such a trigger checks
    leaves the rows passing it when its statement ends, as `people.Create`
    does by writing a person and their home membership in one statement,
    or documents that the commit may be refused.

    Map every refusal a store expects to the package's own error with
    `db.ConstraintViolated`, which matches the constraint's name, so name
    every constraint a store reads, and give a trigger's `RAISE` a
    `CONSTRAINT`. An unmapped refusal is a bug, with one exception: a
    serialization failure (SQLSTATE 40001), such as `lockOrg` meets at
    repeatable read or serializable once another transaction has committed
    an edit to the organisation since the snapshot, or a deadlock (SQLSTATE
    40P01), such as a transaction re-scoped to another organisation
    part-way may meet, is passed on, so that the caller can retry the
    transaction, as `MoveUnit` documents for both. Every error a store or
    `db.InOrg` returns unmapped, from `lockOrg`, a read,
    `db.InSavepoint`, a mapper's last arm or `InOrg`'s commit, where a
    deferred trigger's refusal surfaces, may carry the row's values: log
    it, and never show it to a client.
11. Clean every name with `names.Clean`. Each name column has the same
    rules: `CHECK (public.name_has_visible_char(name))`, from
    `0005_harden_tenancy.sql`, and `char_length(name) <= 200`
    (`names.MaxLength`). Never replace `name_has_visible_char`: PostgreSQL
    does not re-check rows when a function a check calls changes. A
    stricter rule is a new function and new checks.

## API rules

Every endpoint follows these rules, which the tests in `internal/httpapi`
hold it to.

1. Add a route only to the table in `routes.go`, with its access:
   `public`, `signedIn`, `member` or `permitted` with one permission. Add
   it to `openapi.json` with the same `x-vein-access` and
   `x-vein-permission`; `TestRoutesMatchTheContract` fails until both
   agree, and `pnpm gen:api` in `src/web` then updates the app's types.
2. A `permitted` handler finds what it acts on, then calls
   `authorize(unitID)` with the unit the permission must cover, before it
   changes or shows anything; a handler that lists what any holder of the
   permission may see calls `authorizeAnywhere()` instead. One that returns
   without calling either answers 500, and `TestAC58EveryRouteChecksAccess`
   fails. A unit, person or other ID of another organisation reads as
   missing: 404 `not_found`.
3. Creating, assigning or removing a role also calls
   `Grants.CheckGrantable`, and inviting a person `Grants.CheckCovers`, so
   no one gives, takes away or resets more than they hold. Exporting or
   erasing a person's data checks cover of the roles they are assigned
   (`rbac.AssignedGrantsOf`), as an inactive person holds none.
4. Record every change in the audit log with `call.record`, in the
   request's transaction (AC-50), with IDs and display names only.
5. Return the package's errors. `errors.go` maps each one a handler may
   meet to a status and a code, which the app translates. Any other error
   is logged and answered as 500 `internal`, never shown (rule 10).
6. Use `call.ctx` for every database call or outside request. It ends
   with the request, or after 15 seconds, so `serve`'s shutdown stays
   bounded.
7. Never wait on another service, such as LINE, while holding the
   request's transaction or any database connection. Do that work in
   `call.after`, which runs once the handler's transaction has committed
   and holds none, and opens its own transaction with `db.InOrg` for what
   it writes, as the LINE callback does. A request body is read before the
   transaction starts, for the same reason.
8. A list that grows with the organisation, such as the approvals queue,
   People or the role assignments, is paged (AC-72, AC-73): it reads
   `?limit=` (`pageLimit`, 50, at most `maxPageLimit`, 100) and `?after=`
   with `call.pageOf`, and answers `next`, made by `pageCursor` from the
   last item's sort key, while more follow. A page starts after a key,
   never at an offset, and reads only what the caller may see in SQL
   (`call.unitsAllowing`), so it costs the same however long the list.

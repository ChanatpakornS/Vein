# Vein Improvements Plan 4 — Test Suite Upkeep Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after the last ticket of Plan 3. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Re-check 2026-10-19** (system designer, against `95f9fed`, Plans 1
> to 3 done: VEIN-132 to VEIN-151). The design, its decisions D1–D20, the
> seven tasks' scope and the ticket list are unchanged; the tasks are
> VEIN-152 to VEIN-158. Every block was replayed on `95f9fed`, task by
> task (Verification). What changed under the plan:
> 1. **`internal/loadtest`** (Plan 3) uses `testdb.Scratch`, so it is the
>    20th `internal` package to get a `testmain_test.go` (Task 1's loop,
>    21 packages with `cmd/vein-api`). Its tests seed a `Scratch` database,
>    which after Task 1 is a copy of the template; the load step passes on
>    it and leaves nothing behind.
> 2. **CI's coverage step** is VEIN-132's `coverage done|all <story> ||
>    status=1`, and `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`
>    fails once a story has a done ticket and no line. So **Task 1** gains
>    Steps 5 and 6: `coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1`,
>    as Plan 3's Task 1 did for its story; **Task 7**'s CI hunk is
>    re-derived to switch that line to `all`, with a pin,
>    `TestVEIN158TheCheckJobChecksTheWholeTestSuiteUpkeepStory`
>    (`cmd/vein-api/upkeep_story_line_test.go`), mirroring `TestVEIN144…`
>    and `TestVEIN151…`. Open question 6 is resolved (VEIN-132 did it).
> 3. **CI's load step** (VEIN-151) runs a test binary after the root
>    install.sh step, so **Task 3**'s leftovers step goes after the load
>    step, and `TestAC76CIAndTheREADMEDescribeTheSameTestDatabases` also
>    wants it after the load test's `go test`. The Go step's `-skip` is
>    VEIN-151's exact pattern; Task 7's local run uses it. Task 3's
>    `src/deploy/README.md` hunk is re-made after the load-test item.
> 4. **`GET /people` pages** (`{"people": [...], "next"}`, VEIN-147):
>    `setUp` (Task 5) reads every page, `?limit=100` and `?after=` until no
>    `next`, and `journeyPeople`, which Plan 3 put in
>    `trade_journey_test.go`, moves to `journey_setup_test.go` with
>    `Next`. No journey reads `GET /role-assignments`.
> 5. **The session cookie** is `__Host-vein_session` off localhost
>    (VEIN-144): AC-09's journey keeps it, and Plan 2's AC-70 subtest
>    becomes a `j.step` after the code sign-in (re-check item 6 below,
>    done). **Sign-in refusal per address** (VEIN-142) counts failures
>    only, per server, so a journey's sign-ins never reach it. **LINE
>    Login's checks** (VEIN-143) are untouched: no journey calls LINE, and
>    `serveAt` leaves `line.LoginClient.Now` on the wall clock.
> 6. **Migrations 0023–0028** only change `db.MigrationsSum`, and so the
>    template's name; session expiry (0028) is read against the
>    application's clock, which `serveAt` sets, so a journey at a past
>    month's end keeps its sessions.
> 7. **Diffs re-made** on the current files: Task 1's README hunk 3
>    (the Layout table gained `internal/loadtest`), Task 3's CI and
>    `src/deploy/README.md` hunks, every journey diff of Tasks 5 and 6
>    (the old set-up they delete now reads `journeyPeople`), and Task 7's
>    `journey_setup_test.go` and CI hunks. The rest apply as written.

**Goal:** the Go suite gives the same answer on every run, at any hour, and
a new journey test is short. After this plan:
- each package's test binary runs its tests in a database of its own,
  `vein_test_<run>`, copied from a template the migrations built once, and
  drops it when its tests end; the shared `vein_test` is only the
  maintenance database and stays empty (AC-76);
- the databases and `vein_scratch_` roles a killed run left behind are
  dropped by the next test binary to start (AC-76);
- CI fails a run whose tests leave a database, a role or a table behind,
  and CI and `src/server/README.md` describe the same set-up (AC-76);
- every journey test in `cmd/vein-api` gets its organisation, units,
  people, roles, sign-ins and server from one helper; the ten journey files
  keep no set-up of their own, and a set-up that finds no root unit fails
  with the answer it got, not a panic (AC-77);
- every journey runs on a clock its test sets, `serve` reads its time from
  that clock, and a test runs every journey at 23:59 Bangkok time on the
  last day of a month (AC-78);
- CI's AC coverage step checks this story whole.

**Architecture:**
- **`testdb.Run` wraps each package's tests:**
  `func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }`, in the 21
  packages whose tests use `internal/testdb`. On the first `New`, `Admin`
  or `Scratch`, the binary picks a run ID of 8 hex digits and copies the
  template to `vein_test_<id>` with `CREATE DATABASE … TEMPLATE`; when the
  tests end, `Run` drops it. `New`, `Admin` and `Scratch` fail a test whose
  package skipped `Run`, saying what to add.
- **The template**, `vein_test_template_` and the first 12 hex digits of
  `db.MigrationsSum()` (the SHA-256 of the migrations), is built by the
  first binary that finds it missing, holding an advisory lock on the
  maintenance database alone; binaries that start at the same moment wait
  on the lock, then copy holding it shared. It is UTF8 with the libc C
  locale from `template0`, as `dev/initdb` makes `vein_test`, migrated, and
  marked `IS_TEMPLATE true ALLOW_CONNECTIONS false`. A change to the
  migrations names a new template; building it drops the old ones.
- **A run is live while its lock is held:** every binary of a run holds
  the session advisory lock `(0x7665696e, <run ID>)` shared until it
  exits, and the server releases it when the process dies. At start, a
  binary takes each lock of a `vein_test_<id>` database or
  `vein_scratch_<id>_…` database or role alone if it can, and drops what is
  named for it: that run has ended. A test binary a test starts (its own
  binary run again with `-test.run`) joins the run through
  `VEIN_TESTDB_RUN` and shares its database.
- **`testdb.ScratchName(t, kind)`** names every database and role a test
  makes, `vein_scratch_<run>_<kind>_<12 hex digits>`, so a killed run's are
  found by its ID.
- **`dev/test-leftovers.sql`**, which CI runs after the Go tests, fails
  naming every `vein_test_<id>` or `vein_scratch_` database or role, and
  every table in `vein_test`.
- **`serveAt`** is `serve` with a clock: the API (`httpapi.Deps.Now`), the
  cutoff sweep, the notifier and the anonymiser read it; `serve` passes
  `time.Now`. Row stamps the database writes itself (`now()`,
  `clock_timestamp()`) keep the database's own clock, which no test sets.
- **`journey_setup_test.go`** in `cmd/vein-api`:
  `newJourney(t, now, journeyOptions)` creates the organisation at `now`
  and serves it on a clock that stands at `now`, and signs its Org Admin
  in; `j.setUp(t, journeySpec)` makes units, a track, shift types, staff,
  roles, sign-ins and a LINE connection through the API; `j.step` runs the
  ordered steps. Each journey is a function of `(t, now)`, and its test
  runs it at `journeyAt(t)`, noon in Bangkok on the day the test starts.
- **`journeys_test.go`** lists every journey;
  `TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth` runs each at
  `lastMinuteOfAMonth`, the latest 23:59 in Bangkok on the last day of a
  month that is not after now. Two guards parse the journey files with
  `go/parser`: none creates an organisation, starts a server or opens the
  database itself, none reads the wall clock, and every journey is listed.

**Tech stack:** as M1: Go 1.25 with pgx v5 on PostgreSQL 16 or newer;
GitHub Actions. **No package is added**; `go.mod` and `go.sum` do not
change. The guards use the standard library's `go/ast` and `go/parser`.

**Read first:**
- Story: [`docs/stories/2026-10-18-test-suite-upkeep.md`](../stories/2026-10-18-test-suite-upkeep.md)
  (AC-76 to AC-78).
- Roadmap: [`docs/plans/2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 4.
- Background: [`docs/stories/2026-10-03-vein-m1-design-review.md`](../stories/2026-10-03-vein-m1-design-review.md),
  "Engineering follow-ups", "Tests and CI".
- `src/server/README.md`, "Test database"; `src/server/dev/initdb/01-roles.sql`;
  `.github/workflows/ci.yml`; `src/deploy/README.md`, "CI".
- Standards: `.claude/skills/go-standards/SKILL.md` and
  `.claude/skills/sql-standards/SKILL.md`.

**Conventions:**
- Run Go commands from `src/server/`, unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says. The role `VEIN_TEST_ADMIN_URL` names is a
  superuser, as before: it creates and drops databases and roles.
- A test that proves an AC carries its id: `TestAC76…`, or a subtest
  `AC-76/…`.
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
  The twenty `testmain_test.go` files of Task 1 are given as the loop that
  writes them.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Re-check before Task 1** (done 2026-10-19: see the note at the top;
each item below is settled there). Plans 1 to 3 land first, on the same branch,
and this plan is written against `main` at `bd1329d` (`095eff6` adds only
the stories and the roadmap). Before Task 1 the system designer re-checks
it against the code, and in particular:
1. The packages whose tests use `internal/testdb`, which each get a
   `testmain_test.go` in Task 1: 20 at `bd1329d`, 21 at `95f9fed`, from
   `grep -rl 'internal/testdb"' --include='*_test.go' . | xargs -n1 dirname | sort -u`.
   A package Plans 1 to 3 add joins the loop.
2. The tests that create databases or roles, which take their names from
   `testdb.ScratchName` in Task 2: today `internal/db/openapp_test.go`,
   `cmd/vein-api/main_test.go` (`scratchDatabase`) and
   `cmd/vein-api/pgtools_test.go` (`freshName`), from
   `grep -rn 'vein_scratch_' --include='*_test.go' .`.
3. The journey files in `cmd/vein-api` (`*journey*_test.go`): a journey
   Plans 1 to 3 add or change moves onto the shared set-up in Task 5 or 6
   and into the `journeys` list in Task 7. The guards of Tasks 6 and 7
   fail on any that is missed.
4. CI's AC coverage step. Today it passes every done ticket's id to the
   M1 story's run, and `ac_coverage.py` refuses an id of another story's
   ticket, so the step fails once Plan 1's first ticket is done (open
   question 6). Plan 2's last task rewrites the step: M1's run gets only
   M1's done tickets, and each finished story has a whole-story line.
   Task 7 adds this story's line in that form, or in the form the step has
   then if Plan 1 changed it otherwise.
5. Migrations Plans 1 to 3 add change `db.MigrationsSum`, and so the
   template's name. Nothing to do: the first run builds the new template
   and drops the old.
6. Plan 2 (security hardening, written at `d30925a`) changes three files
   this plan changes: `cmd/vein-api/journey_test.go`, `main_test.go` and
   `main.go`. With Plan 2's diffs to them applied to `095eff6` and this
   plan's on top, every diff of this plan applies but Task 5's to
   `journey_test.go`, which meets the step Plan 2 adds to AC-09's journey.
   Re-make that diff on Plan 2's file: the browser keeps reading
   `__Host-vein_session`, and Plan 2's
   `t.Run("AC-70/off localhost, vein-api names the session cookie __Host-vein_session, on / and host-only", …)`
   becomes a `j.step` of the same name and body, after the step
   `AC-09/the invited person signs in with staff ID and code, …`. That
   merge passes `go vet` and the guards of Tasks 6 and 7; it was not run
   against Plan 2's server. Plan 2 also gives `line.LoginClient` a clock
   (`Now`, nil for `time.Now`) for the ID token's expiry: `serveAt` leaves
   it on the wall clock, as LINE stamps its tokens by the wall clock and no
   journey calls LINE.

**Branch:** the roadmap's one branch for all six plans. Never commit to
`main`.

**Verification:** every code block below was written and run in a
throwaway copy of the repository at `095eff6`, task by task, each task a
commit, then each task's tests were put on the tree of the task before.
Database tests ran on PostgreSQL 17 (the `postgres:17` image of
`compose.yaml`, with `dev/initdb`), and once more on 16, in private containers
or under a maintenance database of their own, never on a shared
`vein_test`, with Go 1.25.14 on a 4-CPU machine that ran other work at the
same time.

- **Red:** each task's Step 1 tests, on the tree of the task before, fail
  as its Step 2 quotes.
- **Green:** after each task, `gofmt -l`, `go vet ./...` and the tests its
  Step 4 names pass with `-race`.
- **The whole suite,** as CI runs it
  (`go test -race -count=1 -json ./... -skip '^TestAC60InstallSh'`):
  - at `095eff6`, on a fresh server: every test passes (9,124 tests and
    subtests; 12 skip, see below), in 381 s; `vein_test` grows from 7.7 MB
    to 34.6 MB in that one run, with 14,114 `persons` and 1,439 `orgs`;
  - after Task 7, three times on a fresh server: every test passes (9,238;
    the same 12 skip), in 524 s, 387 s and 318 s as the machine's load
    varied; after each run `vein_test` is 7,689,907 bytes with no table,
    as before it, the template is the only database left, and
    `dev/test-leftovers.sql` passes;
  - the names: every test of the run at `095eff6` is in the run after
    Task 7, but for 14 subtests named after random host names, which come
    back under new random names; 114 tests are new, 86 of them the
    journeys' steps at the month's end;
  - after Task 1 alone, once on a fresh server: every test passes (9,131;
    the same 12 skip), in 493 s, and leaves `vein_test` as it found it;
  - the 12 skipped tests need PostgreSQL 17's `psql` and `pg_dump`, which
    the machine has only as 16. Run again with the `postgres:17` image's
    programs, 11 pass after Task 7; the twelfth,
    `TestAC60ABackupRestoresIntoAnEmptyDatabase`, fails on the dump's mode
    (0644, from the container's umask), and fails the same at `095eff6`;
    it passes on PostgreSQL 16, with the machine's own programs;
  - on PostgreSQL 16 (the `postgres:16` image, with `dev/initdb`, and the
    machine's `psql` and `pg_dump` 16), after Task 7, once: every test
    passes (9,289: here the 12 that skip against 17 run too, with their
    subtests), in 265 s; `vein_test` is left with no table, and
    `dev/test-leftovers.sql` passes;
  - Task 7's whole-story check of this story (`ac_coverage.py`) passes
    on the run's output, with stand-in tickets for the seven tasks, shaped
    as the table under "Tasks and tickets", in a temporary directory; and
    so does Task 7's line in Plan 2's form of the step, with Plan 2's
    Step 5 diff applied to Task 6's tree and the step's `run` block run
    with `bash -eo pipefail` (its M1 and security hardening checks fail
    there, on stand-in web results and Plan 2's undelivered ACs).
- **By hand:**
  - the next binary to start drops an unfinished template (one not yet
    marked a template) and builds it again, and drops a template of other
    migrations (`vein_test_template_000000000000`, planted);
  - `dev/test-leftovers.sql` fails, naming each, on a planted
    `vein_scratch_00000000_db_000000000000` database, a
    `vein_scratch_00000000_role_000000000000` role, a `vein_test_0000abcd`
    database and a table in `vein_test`, and passes once they are dropped;
  - each AC test fails when the code it proves is broken: `dropLeftovers`
    made a no-op fails `TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart`
    (the killed run's database, scratch database and role stay); `finish`
    not dropping fails `TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt`;
    `serveAt` not setting `deps.Now` fails
    `TestAC78ServeReadsTheTimeFromItsClock` (401); a `root` that indexes
    `[0]` makes `TestAC77ASetUpThatFindsNoUnitFailsWithAMessage` report
    the panic; `time.Now()` and `createOrg` in `rosterJourney`, and a
    journey left out of `journeys`, fail the guards;
  - the two notify journeys run at a month end in the future
    (2026-10-31 23:59, 13 days ahead) fail: the notifier's round counts
    `Failed: 3` and `Failed: 1` and sends nothing, as the notices the
    database stamped are over a day before the clock (`notify.MaxAge`).
    That is why the month end is never in the future (D16).
- **Re-check replay, 2026-10-19,** on `95f9fed`, in a throwaway copy,
  with Go 1.25.14 on PostgreSQL 17 (`postgres:17` with `dev/initdb`, in
  private containers, never the shared server), 4 CPUs:
  - every block of the re-checked plan, applied in order to `95f9fed`,
    gives the verified tree file for file;
  - each task's Step 4 tests pass with `-race`; the red outputs quoted in
    Task 6 Step 2 and Task 7 Step 2 (the new pin) are as quoted;
  - after Task 1 alone, on a fresh server, the whole suite as CI runs it
    passes (10,472 tests and subtests; 12 skip, as before, for want of
    PostgreSQL 17's `psql` and `pg_dump`) and leaves `vein_test` with no
    table and the template the only other database;
  - after Task 7, on a fresh server: the whole suite as CI runs it, with
    VEIN-151's `-skip`, passes in 302 s (10,581; the same 12 skip); then
    CI's load step, `VEIN_LOAD_TEST=1` without `-race`, passes both AC-75
    tests in 183 s; then `dev/test-leftovers.sql` passes, with no
    `vein_scratch_` role, no table in `vein_test` and only the template
    left; and `ac_coverage.py --check` for this story, whole and as
    `coverage done` with Task 1 alone, passes on that output with
    stand-in tickets VEIN-152 to VEIN-158 shaped as the table under
    "Tasks and tickets", in a temporary directory;
  - the journeys ran at the month's end 2026-09-30 23:59 +07.
- **Unverified:**
  - the workflow on GitHub's runner: its new step and its coverage line
    were run by hand as the shell commands they are, against the private
    server and the `go test -json` output above, with stand-in tickets for
    this story in a temporary directory;
  - the root install.sh step after Task 1, whose tests skip here (not
    root); they use no database, so `testdb.Run` starts no run for them.

---

## Decisions

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where does a run's database come from? | **A copy of a migrated template, `CREATE DATABASE vein_test_<id> TEMPLATE vein_test_template_<sum>`**, not migrating an empty database per binary and not emptying `vein_test`. | AC-76 asks for a template. A copy took about 0.1 s on the private server, and is never more work than migrating, whatever later plans add to the migrations; `Scratch` copies it too. Emptying a shared database would make the binaries that `go test ./...` runs at once wait for each other or see each other's rows. |
| D2 | One database per what? | **Per test binary, so per package.** Tests in a binary share it, as they share `vein_test` today. | They already stay apart by organisation and row-level security; a copy per test would add a copy to each of 9,000 tests. |
| D3 | How do binaries that start together agree on the template? | **An advisory lock on the maintenance database: alone to check and build, shared to copy, held by a session of its own** that ends on any failure. The template takes no connection (`ALLOW_CONNECTIONS false`). | PostgreSQL refuses to copy a database another session is using, and a build must not be copied half done. A lock tied to a session cannot outlive a killed process. |
| D4 | When is the template built again? | **Whenever the migrations change: its name ends in the first 12 hex digits of `db.MigrationsSum()`**, the SHA-256 of the migrations' names, lengths and contents in the order they apply. Building one drops the templates of other migrations (open question 2). | A run on a branch with a new migration never copies a stale schema, and the old ones take no room. |
| D5 | How does a binary tell a killed run's leftovers from a live run's? | **By the run's session advisory lock, `(0x7665696e, <run ID as int32>)`, held shared by every binary of a live run.** A start drops only what is named for a run whose lock it can take alone. | No clock and no guessed age: several developers' or CI's runs on one server never drop each other's databases, and a killed run's are gone at the next start, not an hour later. |
| D6 | What of a test binary a test starts? | **It joins the run named in `VEIN_TESTDB_RUN`, which the first binary sets**: it holds the run's lock, uses its database and drops nothing. A test that wants a run of its own, as the AC-76 tests do, removes the variable. | `internal/testdb`'s own tests run their binary again eight times; they keep sharing one database, as now. |
| D7 | Which database do the URLs name? | **Still `vein_test`, now the maintenance database**: `testdb` connects to it only to make and drop databases and hold its locks. `VEIN_TEST_ADMIN_URL`, `VEIN_TEST_APP_URL`, `compose.yaml` and `dev/initdb` do not change. | Nothing a developer or CI has set up changes, and `vein_test` stays empty, so it no longer grows. The README's reset drops the rows it gathered before. |
| D8 | What if a package's tests use `testdb` but skip `testdb.Run`? | **`New`, `Admin`, `Scratch` and `ScratchName` fail the test, printing the `TestMain` line to add.** | Otherwise the binary would make a database nothing drops. |
| D9 | How are a test's own databases and roles named? | **`testdb.ScratchName(t, kind)`: `vein_scratch_<run>_<kind>_<12 hex digits>`, for every one** (`Scratch`, `internal/db`'s role and database tests, `cmd/vein-api`'s `scratchDatabase` and the pg-tools tests' `freshName`). `cmd/vein-api`'s sweep of the old names over an hour old stays (open question 1). | A killed run's are found by its ID (D5). Superuser and `BYPASSRLS` roles among them no longer outlive a killed run. |
| D10 | How does CI show `vein_test` no longer grows? | **A step after the Go tests runs `dev/test-leftovers.sql`, which fails naming any run database, scratch database or role, or table in `vein_test`.** The README gives the same command. | CI's server is new each run, so "no table in `vein_test` and nothing left" is "it does not grow"; the check also catches a test that forgets to drop what it makes. |
| D11 | Which journeys share the set-up? | **All ten journey files in `cmd/vein-api`:** the five developer journeys this plan reads the review's "five journey files" as (`setup_`, `roster_`, `listing_`, `trade_` and `notify_journey_test.go`), AC-09's `journey_test.go`, and the four QA journeys (open question 3). | The QA journeys repeat the same set-up, and two of them index `/units` unguarded too (`roster_` and `trade_journey_qa_acceptance_test.go`). |
| D12 | What does the helper make, and how? | **Through the API, as the Org Admin, in the old set-ups' order: units (and trading boundaries), one track and its ranks, shift types, a staff list imported from Excel, roles, invitations and first sign-ins, and LINE's settings, with the LINE links written to the database** as the notify journeys did. Each journey keeps its set-up step's name and every assertion; only how the step builds changes. | The journeys still prove the set-up endpoints end to end, and AC-05's step names stay in the coverage report. |
| D13 | How does a set-up find the root unit? | **The unit with no parent in the Org Admin's list; with none, the test fails: `units = <answer>, want the root unit`.** | AC-77: a message, not an index out of range. |
| D14 | What reads a journey's clock? | **`serveAt(…, now)`: `httpapi.Deps.Now`, which every handler already reads, the cutoff sweep, the notifier and the anonymiser; `create-org` takes `now` already.** The rows the database stamps itself keep its own clock, the wall clock. | Every time the server reads now comes from one place a test sets. Setting the database's clock is not possible per test. |
| D15 | At what instant does a journey's own test run it? | **`journeyAt`: noon in Bangkok on the day the test starts, standing still.** | A run that crosses midnight, or a month's end, sees no day pass under the journey. |
| D16 | Which "23:59 on the last day of a month"? | **The latest one in Bangkok that is not after now: the month that just ended, or this one at its last minute.** Never in the future. | The database stamps notices with the wall clock, and the notifier never sends one stamped over a day before its clock (`notify.MaxAge`): a future month end fails the notify journeys (Verification). |
| D17 | How do journeys read what the database stamped? | **The audit log with an explicit range, the 42 days from the clock's day (`j.auditRange()`), and stamps against the database's clock (`j.dbNow`).** | The audit log's default window counts 7 days back from the clock's today, which at last month's end misses today's events. The default window keeps its tests in `internal/httpapi`. |
| D18 | How often does each journey run? | **Twice: in its own test at `journeyAt`, and in `TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth`** (open question 4). | Each journey keeps its test name and AC ids, and the month end is proven on every run, not on one day a month. It adds about 25 s with `-race`. |
| D19 | How are "no set-up of their own" and "now from a clock" kept true? | **Two tests parse the journey files:** none names `createOrg`, `startServe`, `startServeAt`, `serve`, `serveAt`, `testdb.New` or `testdb.Admin`; none names `time.Now`, `time.Since` or `time.Until`; every function that calls `newJourney` is in `journeys`, and every test there runs its journey at `journeyAt`. | Plans 1 to 3 and later ones add journeys; a review can miss a copied set-up, a parse cannot. |
| D20 | How does CI check this story? | **A whole-story run of `ac_coverage.py` for it, added by Task 7.** | Every AC is delivered by then, so any regression fails CI (the roadmap's rule). |

## Carry-overs

| From | Item | Task |
|---|---|---|
| M1 design review, "Tests and CI" | The shared `vein_test` is never cleaned: about 4.2M `persons` rows (VEIN-092, VEIN-111) | 1–3 |
| M1 design review, "Tests and CI" | One journey-setup helper across the journey files (VEIN-097 review 7, VEIN-111 review 6) | 5, 6 |
| M1 design review, "Tests and CI" | Unguarded `[0]` on `/units` in `listing_journey_test.go` and `roster_journey_test.go` (VEIN-062, VEIN-052, VEIN-097); also in two QA journeys | 5, 6 |
| M1 design review, "Tests and CI" | Journeys can fail if a run straddles Bangkok midnight at month end (VEIN-052, VEIN-097) | 4, 5, 7 |
| Roadmap, rules | The plan's last ticket adds its story to CI's AC coverage step | 7 |

**Not in this plan:** the other items of the same review section (the
PostgreSQL 16 `EXPLAIN (GENERIC_PLAN)`, the rules journey's loose
read-backs, Playwright's locale, the root boundary's stored mark), which
are no AC of this story; `vein081_qa_acceptance_test.go`'s `[0]` on
`/units`, which is not a journey (open question 5); and the timing test
`TestWasteCostsAWrongPasswordsVerify` (`internal/auth`), which failed once
under load in an early run of the suite and passes alone (open question 7).

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size |
|---|---|---|---|---|
| 1 | Run each test binary in a fresh database from a migrated template | AC-76 (AC-76 in part: a killed run's leftovers → Task 2; CI and the README alike → Task 3) | Plan 3's last ticket (VEIN-151) | M |
| 2 | Name scratch databases for their run and drop what killed runs left | AC-76 (AC-76 in part: CI and the README alike → Task 3) | Task 1 | M |
| 3 | Check in CI that the tests leave nothing behind | AC-76 | Task 2 | S |
| 4 | Give serve a clock | AC-78 (AC-78 in part: the journeys on it → Tasks 5 to 7) | Task 3 | S |
| 5 | Share one set-up across the journeys | AC-77, AC-78 (AC-77 in part: the QA journeys → Task 6; AC-78 in part: the month's end → Task 7) | Task 4 | M |
| 6 | Move the QA journeys onto the shared set-up | AC-77, AC-78 (AC-78 in part: the month's end → Task 7) | Task 5 | M |
| 7 | Run every journey at the last minute of a month | AC-78 | Task 6 | S |

The tickets run one at a time, in this order: each task's diffs apply to
the one before, Tasks 1 to 3 change the same `internal/testdb` and README
section, and Tasks 4 to 7 the same journey files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/migrate.go`, `export_test.go`, `migrations_sum_test.go` | `MigrationsSum`, the template's name | 1 |
| `src/server/internal/testdb/run.go` | `Run`, the run's database, the template, the run's lock, leftovers, `ScratchName` | 1, 2 |
| `src/server/internal/testdb/testdb.go` | `New`, `Admin` and `Scratch` on the run's database | 1, 2 |
| `src/server/internal/testdb/run_internal_test.go` | AC-76's tests of the run | 1, 2 |
| `src/server/internal/*/testmain_test.go` (20), `src/server/cmd/vein-api/main_test.go` | Each package's tests through `testdb.Run` | 1 |
| `src/server/internal/db/openapp_test.go`, `src/server/cmd/vein-api/main_test.go`, `pgtools_test.go` | Scratch names for the run | 2 |
| `src/server/dev/test-leftovers.sql` | The check that nothing was left behind | 3 |
| `.github/workflows/ci.yml` | This story's `coverage done` line (1); the leftovers step, after the load step (3); the line switched to `coverage all` (7) | 1, 3, 7 |
| `src/server/README.md`, `src/deploy/README.md` | Test database; CI | 1–3 |
| `src/server/cmd/vein-api/testdatabases_docs_test.go` | CI and the README describe the same set-up | 3 |
| `src/server/cmd/vein-api/main.go`, `main_test.go` | `serveAt`, `startServeAt` | 4 |
| `src/server/cmd/vein-api/serve_clock_test.go` | serve reads its clock | 4 |
| `src/server/cmd/vein-api/journey_setup_test.go` | `newJourney`, `setUp` (reading every page of `GET /people`), `journeyPeople`, `step`, `journeyAt`, `lastMinuteOfAMonth` | 5, 7 |
| `src/server/cmd/vein-api/upkeep_story_line_test.go` | CI checks this story whole (`TestVEIN158…`) | 7 |
| `src/server/cmd/vein-api/journeys_test.go` | AC-77's and AC-78's tests and guards; the list of journeys | 5–7 |
| `src/server/cmd/vein-api/journey_test.go`, `setup_journey_test.go`, `roster_journey_test.go`, `listing_journey_test.go`, `trade_journey_test.go`, `notify_journey_test.go` | The developer journeys, on the shared set-up | 5 |
| `src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go`, `listing_journey_qa_acceptance_test.go`, `trade_journey_qa_acceptance_test.go`, `notify_journey_qa_test.go` | The QA journeys, on the shared set-up | 6 |

---

### Task 1: Run each test binary in a fresh database from a migrated template (AC-76)

Every package's tests get a database of their own, copied from a template,
and drop it when they end (D1 to D8). `vein_test` becomes the maintenance
database. What a killed run leaves is Task 2's.

- **`db.MigrationsSum()`**: the SHA-256, in hex, of the embedded
  migrations' names, lengths and contents in the order `Migrate` applies
  them.
- **`internal/testdb/run.go`**: `Run(m)`; `started(t)` starts the run on
  the first call, once per binary; `begin` joins the run in
  `VEIN_TESTDB_RUN` or picks an ID and copies the template; `clone` copies
  under the template's lock, building the template first if it is missing
  or unfinished (`ensureTemplate`, `build`); `finish` drops the run's
  database. The URL helpers `testURL` and `at` replace only the database
  of `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`.
- **`testdb.go`**: `New` and `Admin` connect to the run's database;
  `Scratch` copies the template instead of migrating an empty database,
  still named `vein_scratch_` and 12 hex digits until Task 2.
- **`TestMain`** in the 20 `internal` packages whose tests use `testdb`,
  and `cmd/vein-api`'s `TestMain` ends in `testdb.Run(m)`.

**Files:**
- Create: `src/server/internal/testdb/run.go`, `src/server/internal/<package>/testmain_test.go` (20)
- Modify: `src/server/internal/db/migrate.go`, `src/server/internal/testdb/testdb.go`, `src/server/cmd/vein-api/main_test.go`, `src/server/README.md`, `.github/workflows/ci.yml`
- Test: `src/server/internal/db/migrations_sum_test.go`, `src/server/internal/db/export_test.go`, `src/server/internal/testdb/run_internal_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/db/migrations_sum_test.go`:

```go
package db_test

import (
	"testing"
	"testing/fstest"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// The tests' template database is named for MigrationsSum, so a change to
// any migration, a new one or a renamed one must change it, and nothing
// else may.
func TestMigrationsSumChangesWithEveryMigration(t *testing.T) {
	files := func(kv ...string) fstest.MapFS {
		fsys := fstest.MapFS{"migrations/README": {Data: []byte("not a migration")}}
		for i := 0; i+1 < len(kv); i += 2 {
			fsys["migrations/"+kv[i]] = &fstest.MapFile{Data: []byte(kv[i+1])}
		}
		return fsys
	}
	base := db.MigrationsSumFS(files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 2;"))
	if again := db.MigrationsSumFS(files("0002_b.sql", "SELECT 2;", "0001_a.sql", "SELECT 1;")); again != base {
		t.Errorf("the same files gave %s, then %s", base, again)
	}
	for name, fsys := range map[string]fstest.MapFS{
		"a file's content changed":    files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 3;"),
		"a file added":                files("0001_a.sql", "SELECT 1;", "0002_b.sql", "SELECT 2;", "0003_c.sql", ""),
		"a file renamed":              files("0001_a.sql", "SELECT 1;", "0002_c.sql", "SELECT 2;"),
		"content moved between files": files("0001_a.sql", "SELECT 1;SELECT 2;", "0002_b.sql", ""),
	} {
		if got := db.MigrationsSumFS(fsys); got == base {
			t.Errorf("%s: the sum stayed %s", name, got)
		}
	}
	if got := db.MigrationsSum(); len(got) != 64 || got != db.MigrationsSumFS(db.Migrations) {
		t.Errorf("MigrationsSum() = %q, want the 64 hex digits of the embedded migrations' sum", got)
	}
}
```

Change `src/server/internal/db/export_test.go`:

```diff
diff --git a/src/server/internal/db/export_test.go b/src/server/internal/db/export_test.go
index 5073e1d..2a4a3d9 100644
--- a/src/server/internal/db/export_test.go
+++ b/src/server/internal/db/export_test.go
@@ -17,6 +17,9 @@ const MigrateLockID = migrateLockID
 // Migrations is the embedded migration files Migrate applies.
 var Migrations = migrations
 
+// MigrationsSumFS is MigrationsSum for the files under migrations/ in fsys.
+var MigrationsSumFS = migrationsSum
+
 // AppRoleCheck is the statement that selects the roles a session can act as,
 // which a test finds among the statements a connection runs.
 const AppRoleCheck = appRoleCheck
```

Create `src/server/internal/testdb/run_internal_test.go`. Its tests run the
test binary again as a run of their own, so they see a run start and end:

```go
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// runChildEnv makes the test binary, run again by a test below, do what its
// value names instead of the test as usual.
const runChildEnv = "VEIN_TESTDB_RUN_CHILD"

// childLine is what a child prints of the run it started.
var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+)$`)

// startChild runs this test binary again as a run of its own, the next
// start of a go test run, running test with runChildEnv set to mode.
func startChild(t *testing.T, test, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$", "-test.count=1", "-test.v")
	for _, kv := range os.Environ() {
		// Not this run's: the child starts one of its own.
		if !strings.HasPrefix(kv, runEnv+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, runChildEnv+"="+mode)
	return cmd
}

// child uses the database, in a child, and prints what it used.
func child(t *testing.T) {
	ctx := context.Background()
	pool := New(t)
	var database string
	var orgs int
	if err := pool.QueryRow(ctx, "SELECT current_database(), (SELECT count(*) FROM orgs)").Scan(&database, &orgs); err != nil {
		t.Fatal(err)
	}
	var migrations int
	if err := Admin(t).QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("child: database=%s orgs=%d migrations=%d\n", database, orgs, migrations)
}

// exists reports whether catalog, pg_database or pg_roles, has a row whose
// column is name.
func exists(t *testing.T, catalog, column, name string) bool {
	t.Helper()
	var found bool
	// The catalog and column are this file's constants.
	if err := current.Load().server.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM "+catalog+" WHERE "+column+" = $1)", name).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt(t *testing.T) {
	if os.Getenv(runChildEnv) == "fresh" {
		child(t)
		return
	}
	ctx := context.Background()
	maintenance := strings.TrimPrefix(started(t).admin.Path, "/")

	t.Run("AC-76/the tests' pools are on the run's database, never the maintenance database", func(t *testing.T) {
		r := current.Load()
		for name, q := range map[string]Querier{"New": New(t), "Admin": Admin(t), "Scratch": Scratch(t)} {
			var database string
			if err := q.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
				t.Fatal(err)
			}
			if database == maintenance {
				t.Errorf("%s is on the maintenance database %s", name, maintenance)
			}
			if name != "Scratch" && database != r.database {
				t.Errorf("%s is on %s, want the run's database %s", name, database, r.database)
			}
		}
		if !runDatabaseName.MatchString(r.database) || r.database != "vein_test_"+r.id {
			t.Errorf("the run's database is %q, want vein_test_ and the run's ID %s", r.database, r.id)
		}
	})

	t.Run("AC-76/the template is migrated, named for the migrations, and takes no connection", func(t *testing.T) {
		name := templatePrefix + db.MigrationsSum()[:12]
		var template, connect bool
		var collate, encoding string
		if err := current.Load().server.QueryRow(ctx, `SELECT datistemplate, datallowconn, datcollate, pg_encoding_to_char(encoding)
			FROM pg_database WHERE datname = $1`, name).Scan(&template, &connect, &collate, &encoding); err != nil {
			t.Fatalf("the template %s: %v", name, err)
		}
		if !template || connect || collate != "C" || encoding != "UTF8" {
			t.Errorf("%s: template %t, connections %t, collation %s, encoding %s; want a template taking no connection, C and UTF8",
				name, template, connect, collate, encoding)
		}
	})

	t.Run("AC-76/a run starts on a fresh copy of the template and drops it when it ends", func(t *testing.T) {
		out, err := startChild(t, "TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt", "fresh").CombinedOutput()
		if err != nil {
			t.Fatalf("the child run failed: %v\n%s", err, out)
		}
		m := childLine.FindStringSubmatch(string(out))
		if m == nil {
			t.Fatalf("the child printed no database:\n%s", out)
		}
		database, orgs, migrations := m[1], m[2], m[3]
		if !runDatabaseName.MatchString(database) || database == current.Load().database {
			t.Errorf("the child ran on %s, want a run database of its own", database)
		}
		if orgs != "0" {
			t.Errorf("the child's database started with %s organisations, want none", orgs)
		}
		if migrations != fmt.Sprint(len(db.Versions())) {
			t.Errorf("the child's database has %s migrations, want all %d", migrations, len(db.Versions()))
		}
		if exists(t, "pg_database", "datname", database) {
			t.Errorf("the child's database %s is still there after its run ended", database)
		}
	})
}

func TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase(t *testing.T) {
	if os.Getenv(runChildEnv) == "unwrapped" {
		wrapped.Store(false)
		New(t) // fails this run of the test
		return
	}
	out, err := startChild(t, "TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase", "unwrapped").CombinedOutput()
	if err == nil {
		t.Fatalf("New gave a pool to a test whose package does not use Run:\n%s", out)
	}
	if !strings.Contains(string(out), "func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }") {
		t.Errorf("New failed for another reason, want it to say how to use Run:\n%s", out)
	}
}

// The URLs keep their user, password and settings; only the database changes.
func TestAtReplacesOnlyTheDatabase(t *testing.T) {
	base, err := url.Parse("postgres://u:p%40ss@h:5/maint?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := at(base, "vein_test_0123abcd"), "postgres://u:p%40ss@h:5/vein_test_0123abcd?sslmode=disable"; got != want {
		t.Errorf("at = %s, want %s", got, want)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/db/ ./internal/testdb/`

Expected: both fail to build:

```text
internal/testdb/run_internal_test.go:30:29: undefined: runEnv
internal/testdb/run_internal_test.go:73:36: undefined: started
internal/testdb/run_internal_test.go:89:7: undefined: runDatabaseName
internal/testdb/run_internal_test.go:95:11: undefined: templatePrefix
internal/testdb/run_internal_test.go:95:31: undefined: db.MigrationsSum
…
internal/db/export_test.go:21:23: undefined: migrationsSum
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/db [build failed]
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/testdb [build failed]
```

- [ ] **Step 3: Implement**

Change `src/server/internal/db/migrate.go`:

```diff
diff --git a/src/server/internal/db/migrate.go b/src/server/internal/db/migrate.go
index 202eef5..c004edd 100644
--- a/src/server/internal/db/migrate.go
+++ b/src/server/internal/db/migrate.go
@@ -2,7 +2,9 @@ package db
 
 import (
 	"context"
+	"crypto/sha256"
 	"embed"
+	"encoding/hex"
 	"errors"
 	"fmt"
 	"io/fs"
@@ -47,6 +49,35 @@ func Versions() []string {
 	return versions
 }
 
+// MigrationsSum returns the SHA-256, in hex, of the embedded migrations'
+// names and contents, in the order Migrate applies them: two builds with the
+// same sum migrate a database to the same schema. The tests name their
+// migrated template database for it (see internal/testdb).
+func MigrationsSum() string {
+	return migrationsSum(migrations)
+}
+
+// migrationsSum is MigrationsSum for the files matching migrations/*.sql in
+// fsys. Each name and length goes in before the file, so no two lists of
+// files give the same input.
+func migrationsSum(fsys fs.FS) string {
+	// The pattern is a constant and well formed, so Glob cannot fail.
+	names, _ := fs.Glob(fsys, "migrations/*.sql")
+	sort.Strings(names)
+	h := sha256.New()
+	for _, name := range names {
+		body, err := fs.ReadFile(fsys, name)
+		if err != nil {
+			// Unreadable, which an embedded file never is: the error's text
+			// stands in, so the sum still differs from a readable file's.
+			body = []byte(err.Error())
+		}
+		fmt.Fprintf(h, "%s\x00%d\x00", path.Base(name), len(body))
+		h.Write(body)
+	}
+	return hex.EncodeToString(h.Sum(nil))
+}
+
 // migrate applies the files matching migrations/*.sql in fsys, holding the
 // migration lock on a session of its own.
 func migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
```

Create `src/server/internal/testdb/run.go`:

```go
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Defaults match compose.yaml and dev/initdb/01-roles.sql. The database each
// names is the maintenance database: testdb connects to it to make and drop
// the databases the tests use, and never writes to it.
const (
	defaultAdminURL = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
	defaultAppURL   = "postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable"
)

// runEnv carries a run's ID to the test binaries its tests start, such as
// their own binary run again with -test.run. Such a binary uses the run's
// database and does not drop it.
const runEnv = "VEIN_TESTDB_RUN"

// templateLock is the first key of the advisory lock testdb takes on the
// maintenance database for the template; the second is 0. Building or
// dropping a template takes it alone, copying one takes it shared.
const templateLock int32 = 0x76656974 // "veit"

// templatePrefix starts the template's name; the first 12 hex digits of
// db.MigrationsSum end it, so a change to the migrations gets a new one.
const templatePrefix = "vein_test_template_"

// A run's ID is 8 hex digits, and its database is vein_test_ and the ID.
var (
	runDatabaseName = regexp.MustCompile(`^vein_test_([0-9a-f]{8})$`)
	runID           = regexp.MustCompile(`^[0-9a-f]{8}$`)
)

// finishTimeout bounds dropping the run's database once the tests end.
const finishTimeout = 30 * time.Second

// A run is this test binary's use of the server: the database its tests use.
type run struct {
	id       string        // 8 hex digits
	database string        // vein_test_<id>
	own      bool          // made by this binary, which drops it when its tests end
	admin    *url.URL      // VEIN_TEST_ADMIN_URL
	app      *url.URL      // VEIN_TEST_APP_URL
	template string        // vein_test_template_<12 hex digits>
	server   *pgxpool.Pool // the schema owner on the maintenance database
}

var (
	// wrapped is set once Run runs the binary's tests.
	wrapped   atomic.Bool
	startOnce sync.Once
	current   atomic.Pointer[run]
	startErr  error
)

// Run runs the tests of m, then drops the database they used, and returns
// the code to pass to os.Exit. Every package whose tests use testdb calls it
// from its TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
//
// A binary killed before Run returns leaves its database behind.
func Run(m *testing.M) int {
	wrapped.Store(true)
	code := m.Run()
	if err := finish(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "testdb:", err) // nowhere else to report it
		if code == 0 {
			code = 1
		}
	}
	return code
}

// finish drops the run's database, if this binary made it.
func finish() error {
	r := current.Load()
	if r == nil {
		return nil // no test used the database
	}
	ctx, cancel := context.WithTimeout(context.Background(), finishTimeout)
	defer cancel()
	var err error
	if r.own {
		if _, e := r.server.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(r.database)+" WITH (FORCE)"); e != nil {
			err = fmt.Errorf("drop the test database %s: %w", r.database, e)
		}
	}
	r.server.Close()
	return err
}

// started returns the binary's run, starting it on the first call. It fails
// the test if Run does not run the binary's tests, so nothing would drop
// the run's database, or if the run cannot start.
func started(t *testing.T) *run {
	t.Helper()
	if !wrapped.Load() {
		t.Fatal("testdb: run this package's tests through testdb.Run, which drops their database when they end: " +
			"func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }")
	}
	startOnce.Do(func() {
		r, err := start(context.Background())
		current.Store(r)
		startErr = err
	})
	if startErr != nil {
		t.Fatalf("test database: %v (is PostgreSQL up on localhost:55432? see compose.yaml, or set VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL)", startErr)
	}
	return current.Load()
}

// start connects to the maintenance database and begins the run.
func start(ctx context.Context) (*run, error) {
	admin, err := testURL("VEIN_TEST_ADMIN_URL", defaultAdminURL)
	if err != nil {
		return nil, err
	}
	app, err := testURL("VEIN_TEST_APP_URL", defaultAppURL)
	if err != nil {
		return nil, err
	}
	server, err := db.Open(ctx, admin.String())
	if err != nil {
		return nil, err
	}
	r := &run{admin: admin, app: app, template: templatePrefix + db.MigrationsSum()[:12], server: server}
	if err := r.begin(ctx); err != nil {
		server.Close()
		return nil, err
	}
	return r, nil
}

// begin joins the run that started this binary, if one did; otherwise it
// picks a run ID and makes the run's database from the template.
func (r *run) begin(ctx context.Context) error {
	if id := os.Getenv(runEnv); runID.MatchString(id) {
		r.id, r.database = id, "vein_test_"+id
		return nil
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	r.id = hex.EncodeToString(b)
	r.database, r.own = "vein_test_"+r.id, true
	if err := r.clone(ctx, r.database); err != nil {
		return err
	}
	// The binaries this run's tests start share it (see runEnv).
	return os.Setenv(runEnv, r.id)
}

// clone makes the database name, a copy of the template, building the
// template first if this build's migrations have none yet.
func (r *run) clone(ctx context.Context, name string) error {
	pooled, err := r.server.Acquire(ctx)
	if err != nil {
		return err
	}
	// The session never goes back to the pool: ending it releases the
	// template's lock on every path.
	conn := pooled.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	if err := r.ensureTemplate(ctx, conn); err != nil {
		return err
	}
	// Shared before the exclusive hold ends, so no build drops the template
	// in between.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock_shared($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1, 0)", templateLock); err != nil {
		return fmt.Errorf("lock the template: %w", err)
	}
	// CREATE DATABASE takes no parameters; both names are quoted.
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident(name)+" TEMPLATE "+ident(r.template)); err != nil {
		return fmt.Errorf("create %s from %s: %w", name, r.template, err)
	}
	return nil
}

// ensureTemplate builds the template if it is missing or its build did not
// finish, and then drops the templates of other migrations. The caller holds
// the template's lock alone, on conn.
func (r *run) ensureTemplate(ctx context.Context, conn *pgx.Conn) error {
	var ready bool
	err := conn.QueryRow(ctx, "SELECT datistemplate FROM pg_database WHERE datname = $1", r.template).Scan(&ready)
	switch {
	case err == nil && ready:
		return nil
	case err == nil:
		// Not marked a template yet: a build that never finished.
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(r.template)+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("drop the unfinished template %s: %w", r.template, err)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("find the template: %w", err)
	}
	if err := r.build(ctx, conn); err != nil {
		return err
	}
	rows, err := conn.Query(ctx, "SELECT datname, datistemplate FROM pg_database WHERE starts_with(datname, $1) AND datname <> $2",
		templatePrefix, r.template)
	if err != nil {
		warn("list other templates: %v", err)
		return nil
	}
	type database struct {
		Name     string
		Template bool
	}
	others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[database])
	if err != nil {
		warn("list other templates: %v", err)
		return nil
	}
	for _, o := range others {
		if o.Template {
			if _, err := conn.Exec(ctx, "ALTER DATABASE "+ident(o.Name)+" WITH IS_TEMPLATE false"); err != nil {
				warn("drop the template %s of other migrations: %v", o.Name, err)
				continue
			}
		}
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(o.Name)+" WITH (FORCE)"); err != nil {
			warn("drop the template %s of other migrations: %v", o.Name, err)
		}
	}
	return nil
}

// build makes the template: a UTF8 database with the C locale, as
// dev/initdb/01-roles.sql makes vein_test, migrated, then marked a template
// that no one can connect to, so copying it never waits for a session.
func (r *run) build(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident(r.template)+
		" ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"); err != nil {
		return fmt.Errorf("create the template %s: %w", r.template, err)
	}
	pool, err := db.Open(ctx, at(r.admin, r.template))
	if err != nil {
		return fmt.Errorf("migrate the template %s: %w", r.template, err)
	}
	err = db.Migrate(ctx, pool)
	pool.Close()
	if err != nil {
		return fmt.Errorf("migrate the template %s: %w", r.template, err)
	}
	if _, err := conn.Exec(ctx, "ALTER DATABASE "+ident(r.template)+" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false"); err != nil {
		return fmt.Errorf("mark the template %s: %w", r.template, err)
	}
	return nil
}

// testURL returns the URL in the environment variable key, or fallback if it
// is unset. It must be a postgres:// URL with a user; the error does not
// repeat it, as it may hold a password.
func testURL(key, fallback string) (*url.URL, error) {
	u, err := url.Parse(env(key, fallback))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil {
		return nil, fmt.Errorf("%s must be a postgres:// URL with a user", key)
	}
	return u, nil
}

// at returns base with its database replaced by name.
func at(base *url.URL, name string) string {
	u := *base
	u.Path, u.RawPath = "/"+name, ""
	return u.String()
}

// ident quotes name as an SQL identifier.
func ident(name string) string {
	return pgx.Identifier{name}.Sanitize()
}

// warn writes a problem that does not stop the run to stderr.
func warn(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "testdb: "+format+"\n", args...) // nowhere else to report it
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

Change `src/server/internal/testdb/testdb.go`:

```diff
diff --git a/src/server/internal/testdb/testdb.go b/src/server/internal/testdb/testdb.go
index 5cc53a3..1d29808 100644
--- a/src/server/internal/testdb/testdb.go
+++ b/src/server/internal/testdb/testdb.go
@@ -1,7 +1,11 @@
-// Package testdb gives tests a connection to a migrated PostgreSQL database.
+// Package testdb gives tests a migrated PostgreSQL database of their own.
 //
-// Tests share one database. They stay independent because each test creates
-// its own organisations, and row-level security hides every other tenant.
+// go test runs one test binary per package, several at once. Each binary
+// that needs the database gets a fresh one, vein_test_ and its run's ID,
+// copied from a template that the migrations built once, and drops it when
+// its tests end (see Run). Tests in one binary share that database. They
+// stay independent because each creates its own organisations, and
+// row-level security hides every other tenant.
 package testdb
 
 import (
@@ -10,9 +14,6 @@ import (
 	"encoding/hex"
 	"errors"
 	"fmt"
-	"net/url"
-	"os"
-	"sync"
 	"testing"
 	"time"
 
@@ -23,27 +24,13 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 )
 
-// Defaults match compose.yaml and dev/initdb/01-roles.sql.
-const (
-	defaultAdminURL = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
-	defaultAppURL   = "postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable"
-)
-
-var (
-	migrateOnce sync.Once
-	migrateErr  error
-)
-
-// New returns a pool connected as the application role to the test database,
-// migrating it first. It fails the test if row-level security would not
-// restrict that role (see db.OpenApp). Override the URLs with
-// VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL.
+// New returns a pool connected as the application role to the run's
+// database. It fails the test if row-level security would not restrict that
+// role (see db.OpenApp). VEIN_TEST_APP_URL gives the role and the server.
 func New(t *testing.T) *db.AppPool {
 	t.Helper()
-	// db.OpenApp refuses a database that has not been migrated, since only
-	// then can it check the role against the tenant tables' owners.
-	migrated(t)
-	pool, err := db.OpenApp(context.Background(), env("VEIN_TEST_APP_URL", defaultAppURL))
+	r := started(t)
+	pool, err := db.OpenApp(context.Background(), at(r.app, r.database))
 	if err != nil {
 		t.Fatalf("test database: %v", err)
 	}
@@ -56,51 +43,39 @@ type Querier interface {
 	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
 }
 
-// Admin returns a pool connected as the schema owner, for tests of migrations.
-// Row-level security does not apply to it.
+// Admin returns a pool connected as the schema owner to the run's database,
+// for tests of migrations. Row-level security does not apply to it.
+// VEIN_TEST_ADMIN_URL gives the owner and the server.
 func Admin(t *testing.T) *pgxpool.Pool {
 	t.Helper()
-	migrated(t)
-	return open(t, db.Open, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
+	r := started(t)
+	return open(t, db.Open, at(r.admin, r.database))
 }
 
-// Scratch returns a pool connected as the schema owner to a migrated database
-// of the test's own, named vein_scratch_ and 12 hex digits, which is dropped
-// when the test ends. A test that changes the schema, even in a transaction
-// it rolls back, uses it: on the shared database an ALTER TABLE holds its
-// table against every other test binary's reads until the transaction ends,
-// for as long as the shared table, which grows with every run, takes to
-// rewrite.
+// Scratch returns a pool connected as the schema owner to a migrated
+// database of the test's own, a copy of the template named vein_scratch_ and
+// 12 hex digits, which is dropped when the test ends. A test that changes the schema, even
+// in a transaction it rolls back, uses it: an ALTER TABLE holds its table
+// against every other test of the binary until the transaction ends.
 func Scratch(t *testing.T) *pgxpool.Pool {
 	t.Helper()
-	ctx := context.Background()
-	admin := Admin(t)
-	suffix := make([]byte, 6)
-	if _, err := rand.Read(suffix); err != nil {
+	r := started(t)
+	b := make([]byte, 6)
+	if _, err := rand.Read(b); err != nil {
 		t.Fatal(err)
 	}
-	name := "vein_scratch_" + hex.EncodeToString(suffix)
-	// CREATE DATABASE takes no parameters; the name is random hex.
-	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
+	name := "vein_scratch_" + hex.EncodeToString(b)
+	if err := r.clone(context.Background(), name); err != nil {
 		t.Fatalf("create scratch database: %v", err)
 	}
 	t.Cleanup(func() {
-		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
+		if _, err := r.server.Exec(context.Background(), "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)"); err != nil {
 			t.Errorf("drop scratch database %s: %v", name, err)
 		}
 	})
-	u, err := url.Parse(env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
-	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
-		t.Fatal("a scratch database needs VEIN_TEST_ADMIN_URL as a postgres:// URL")
-	}
-	u.Path = "/" + name
 	// Registered after the drop, so the pool closes before the database is
 	// dropped.
-	pool := open(t, db.Open, u.String())
-	if err := db.Migrate(ctx, pool); err != nil {
-		t.Fatalf("migrate scratch database: %v", err)
-	}
-	return pool
+	return open(t, db.Open, at(r.admin, name))
 }
 
 // InOrg runs fn with db.InOrg and fails the test if it returns an error.
@@ -380,16 +355,6 @@ type errRow struct{ err error }
 
 func (r errRow) Scan(...any) error { return r.err }
 
-// migrated migrates the test database once per test binary and fails the test
-// if that failed.
-func migrated(t *testing.T) {
-	t.Helper()
-	migrateOnce.Do(func() { migrateErr = migrate(context.Background()) })
-	if migrateErr != nil {
-		t.Fatalf("test database: %v (is PostgreSQL up on localhost:55432? see compose.yaml, or set VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL)", migrateErr)
-	}
-}
-
 // open connects with openFn and closes the pool when the test ends.
 func open(t *testing.T, openFn func(context.Context, string) (*pgxpool.Pool, error), url string) *pgxpool.Pool {
 	t.Helper()
@@ -400,19 +365,3 @@ func open(t *testing.T, openFn func(context.Context, string) (*pgxpool.Pool, err
 	t.Cleanup(pool.Close)
 	return pool
 }
-
-func migrate(ctx context.Context) error {
-	admin, err := db.Open(ctx, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
-	if err != nil {
-		return err
-	}
-	defer admin.Close()
-	return db.Migrate(ctx, admin)
-}
-
-func env(key, fallback string) string {
-	if v := os.Getenv(key); v != "" {
-		return v
-	}
-	return fallback
-}
```

Give every package whose tests use `internal/testdb` a `TestMain` that
runs them through `testdb.Run` (re-check item 1 lists them):

```sh
for p in audit auth db eligibility httpapi line loadtest names notice notify org pdpa people rbac roster rules shifttype testdb track trade; do
cat > internal/$p/testmain_test.go <<EOF
package ${p}_test

import (
	"os"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The tests run in a database of their own, which testdb drops when they end.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
EOF
done
```

`cmd/vein-api` has a `TestMain` already. Change
`src/server/cmd/vein-api/main_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
index 39064cf..b8137e2 100644
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -83,7 +83,9 @@ func TestMain(m *testing.M) {
 		main()
 		os.Exit(0)
 	}
-	os.Exit(m.Run())
+	// The tests run in a database of their own, which testdb drops when
+	// they end.
+	os.Exit(testdb.Run(m))
 }
 
 func TestRunRefusesUnknownCommandsAndExtraArguments(t *testing.T) {
```

Change `src/server/README.md`:

````diff
diff --git a/src/server/README.md b/src/server/README.md
index ef8f631..7d051d0 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -289,19 +289,38 @@ has the public passwords again.
 
 ### Test database
 
-The tests use the `vein_test` database, which each package's test binary
-migrates on first use. They connect as the schema owner through
-`VEIN_TEST_ADMIN_URL`, which defaults to
-`postgres://vein:vein@localhost:55432/vein_test?sslmode=disable`, and as
-the application role through `VEIN_TEST_APP_URL`, which defaults to
+Each package's test binary runs its tests in a database of its own,
+`vein_test_` and a run ID of 8 hex digits, which `internal/testdb` copies
+from a migrated template when the first test needs it and drops when the
+tests end. Every package whose tests use `internal/testdb` runs them
+through `testdb.Run`, which `New`, `Admin` and `Scratch` require:
+
+```go
+func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
+```
+
+The template is `vein_test_template_` and the first 12 hex digits of the
+migrations' SHA-256 (`db.MigrationsSum`): UTF8 with the C locale, as
+`dev/initdb` makes `vein_test`, migrated, and closed to connections. The
+first binary to find it missing builds it, under an advisory lock, so
+binaries that start together, as `go test ./...` starts them, wait for one
+build; later runs reuse it. A change to the migrations builds a new one
+and drops the old.
+
+The tests connect as the schema owner through `VEIN_TEST_ADMIN_URL`, which
+defaults to `postgres://vein:vein@localhost:55432/vein_test?sslmode=disable`,
+and as the application role through `VEIN_TEST_APP_URL`, which defaults to
 `postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable`.
 Both must be `postgres://` or `postgresql://` URLs with a user, and the
-owner must be a superuser. Under Docker, `vein` keeps the image's default
-locale, en_US.utf8, and only `vein_test` is C, so the tests cannot catch
-behaviour that differs under the image's locale, such as the order in
-which `track.List` returns tracks by name. Its tests' order assertions use
-ASCII names that sort the same under C and en_US, so none of them checks
-an order that depends on the locale.
+owner must be a superuser. The database they name, `vein_test`, is the
+maintenance database: `internal/testdb` connects to it to make and drop the
+test databases and to hold its locks, and writes nothing in it, so it
+stays empty. Under Docker, `vein` keeps the image's default locale,
+en_US.utf8, and only `vein_test` and the test databases are C, so the tests
+cannot catch behaviour that differs under the image's locale, such as the
+order in which `track.List` returns tracks by name. Its tests' order
+assertions use ASCII names that sort the same under C and en_US, so none of
+them checks an order that depends on the locale.
 
 The tests of the deployment scripts in `src/deploy` run PostgreSQL's
 client programs, `psql`, `pg_dump` and `pg_restore`, from the directory
@@ -312,10 +331,10 @@ fail instead.
 
 Some tests create databases and roles named `vein_scratch_…`, superuser
 and `BYPASSRLS` roles among them, and drop each when the test ends. A
-killed run leaves them behind: the `cmd/vein-api` tests drop their own
-scratch databases once over an hour old, if the `VEIN_TEST_ADMIN_URL` role
-owns them, but nothing drops the others or the roles. Run the tests only
-on a server you can lose.
+killed run leaves them behind, and its own `vein_test_` database: the
+`cmd/vein-api` tests drop their own scratch databases once over an hour
+old, if the `VEIN_TEST_ADMIN_URL` role owns them, but nothing drops the
+others or the roles. Run the tests only on a server you can lose.
 
 To start again from an empty test database:
 
@@ -369,7 +388,7 @@ VEIN_LOAD_TEST=1 go test -count=1 -v -run '^TestAC75' ./internal/loadtest/
 | `internal/notify` | The notification work no request does: the reminders before the cutoff, the daily digests, pushing the outbox's notices to LINE, and the loop that serve runs |
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/config` | Reading settings from a YAML file and an env file under the environment (see [Settings in a YAML file](#settings-in-a-yaml-file)) |
-| `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
+| `internal/testdb` | Test helpers: each test binary's own migrated database (`testdb.Run`), pools on it, and error assertions |
 | `internal/loadtest` | AC-75's load test at hospital scale (see [Load test](#load-test)): tests only |
 | `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |
 
````

- [ ] **Step 4: Run them to see them pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./internal/db/ ./internal/testdb/`

Expected: no file listed, then `ok` for both packages. Then run the whole
suite, `go test -race -count=1 ./...`: every package now runs through
`testdb.Run`. Afterwards `vein_test` holds no new table, and
`SELECT datname FROM pg_database WHERE datname LIKE 'vein_test%'` lists
`vein_test` and the template only.

- [ ] **Step 5: Check this story's done tickets in CI**

Once this ticket is done, `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`
(Plan 1, VEIN-132) wants a coverage line for this story in CI's
`AC coverage` step, so this first ticket adds it in the `done` form, as
Plan 3's first ticket did for its story; Task 7, the plan's last,
switches it to `all`. Until the orchestrator marks this ticket done, the
line fails the step with
`::error::no done ticket of docs/stories/2026-10-18-test-suite-upkeep.md`,
as the earlier stories' lines did between their first commit and its
`done`. The VEIN-132 scratch-repository tests need no change:
`scratchStepScript` keeps only M1's and data safety's lines.

`.github/workflows/ci.yml`:

```diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -202,6 +202,7 @@ jobs:
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
           coverage all docs/stories/2026-10-18-security-hardening.md || status=1
           coverage all docs/stories/2026-10-18-hospital-scale.md || status=1
+          coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
```

- [ ] **Step 6: Run the CI guards and see them pass**

Run: `go test -count=1 -run 'VEIN069|VEIN132|VEIN139|VEIN144|VEIN151' ./cmd/vein-api/`

Expected: `ok`.

- [ ] **Step 7: Commit**

```bash
git add src/server/internal/db src/server/internal/testdb src/server/internal/*/testmain_test.go src/server/cmd/vein-api/main_test.go src/server/README.md .github/workflows/ci.yml
git commit -m "VEIN-NNN feat(testdb): run each test binary in a fresh database from a migrated template"
```

---

### Task 2: Name scratch databases for their run and drop what killed runs left (AC-76)

A run killed before its tests end leaves its database and whatever its
tests had not dropped yet; the next binary to start drops them (D5, D6,
D9).

- **The run's lock:** `claim` picks an ID whose lock no live run holds and
  holds it shared; a joining binary takes it shared too; `finish` releases
  it by ending its session.
- **`dropLeftovers`**, at each start, finds the `vein_test_<id>`
  databases and `vein_scratch_<id>_…` databases and roles, and for each ID
  whose lock it can take alone drops them, databases first; it writes a
  failure to stderr and goes on.
- **`ScratchName(t, kind)`**; `Scratch` and every test that makes a
  database or role use it. `cmd/vein-api`'s hour-old sweep of the old
  names stays (open question 1).

**Files:**
- Modify: `src/server/internal/testdb/run.go`, `src/server/internal/testdb/testdb.go`, `src/server/internal/db/openapp_test.go`, `src/server/cmd/vein-api/main_test.go`, `src/server/cmd/vein-api/pgtools_test.go`, `src/server/README.md`
- Test: `src/server/internal/testdb/run_internal_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/testdb/run_internal_test.go`. A child run makes
a scratch database and role, prints them and waits; the test kills it,
waits for the server to end its session, starts another, and checks what
is left:

```diff
diff --git a/src/server/internal/testdb/run_internal_test.go b/src/server/internal/testdb/run_internal_test.go
index 86c57cb..cca3293 100644
--- a/src/server/internal/testdb/run_internal_test.go
+++ b/src/server/internal/testdb/run_internal_test.go
@@ -1,6 +1,7 @@
 package testdb
 
 import (
+	"bufio"
 	"context"
 	"fmt"
 	"net/url"
@@ -9,6 +10,7 @@ import (
 	"regexp"
 	"strings"
 	"testing"
+	"time"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 )
@@ -18,7 +20,7 @@ import (
 const runChildEnv = "VEIN_TESTDB_RUN_CHILD"
 
 // childLine is what a child prints of the run it started.
-var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+)$`)
+var childLine = regexp.MustCompile(`(?m)^child: database=(\S+) orgs=(\d+) migrations=(\d+) scratch=(\S+) role=(\S+)$`)
 
 // startChild runs this test binary again as a run of its own, the next
 // start of a go test run, running test with runChildEnv set to mode.
@@ -35,8 +37,10 @@ func startChild(t *testing.T, test, mode string) *exec.Cmd {
 	return cmd
 }
 
-// child uses the database, in a child, and prints what it used.
-func child(t *testing.T) {
+// child does, in a child, what mode names: it uses the database and prints
+// what it used; with "linger" it also makes a scratch database and role and
+// then waits to be killed.
+func child(t *testing.T, mode string) {
 	ctx := context.Background()
 	pool := New(t)
 	var database string
@@ -48,7 +52,21 @@ func child(t *testing.T) {
 	if err := Admin(t).QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&migrations); err != nil {
 		t.Fatal(err)
 	}
-	fmt.Printf("child: database=%s orgs=%d migrations=%d\n", database, orgs, migrations)
+	scratch, role := "-", "-"
+	if mode == "linger" {
+		if err := Scratch(t).QueryRow(ctx, "SELECT current_database()").Scan(&scratch); err != nil {
+			t.Fatal(err)
+		}
+		role = ScratchName(t, "role")
+		// CREATE ROLE takes no parameters; the name is letters, digits and '_'.
+		if _, err := Admin(t).Exec(ctx, "CREATE ROLE "+ident(role)+" NOLOGIN"); err != nil {
+			t.Fatal(err)
+		}
+	}
+	fmt.Printf("child: database=%s orgs=%d migrations=%d scratch=%s role=%s\n", database, orgs, migrations, scratch, role)
+	if mode == "linger" {
+		time.Sleep(2 * time.Minute) // killed long before
+	}
 }
 
 // exists reports whether catalog, pg_database or pg_roles, has a row whose
@@ -65,8 +83,8 @@ func exists(t *testing.T, catalog, column, name string) bool {
 }
 
 func TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt(t *testing.T) {
-	if os.Getenv(runChildEnv) == "fresh" {
-		child(t)
+	if mode := os.Getenv(runChildEnv); mode != "" {
+		child(t, mode)
 		return
 	}
 	ctx := context.Background()
@@ -130,6 +148,115 @@ func TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt(t *testing.T) {
 	})
 }
 
+func TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart(t *testing.T) {
+	if mode := os.Getenv(runChildEnv); mode != "" {
+		child(t, mode)
+		return
+	}
+	ctx := context.Background()
+	// This run is live, and so is what it made: the next start keeps both.
+	mine := Scratch(t)
+	var myScratch string
+	if err := mine.QueryRow(ctx, "SELECT current_database()").Scan(&myScratch); err != nil {
+		t.Fatal(err)
+	}
+
+	killed := startChild(t, "TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart", "linger")
+	stdout, err := killed.StdoutPipe()
+	if err != nil {
+		t.Fatal(err)
+	}
+	if err := killed.Start(); err != nil {
+		t.Fatal(err)
+	}
+	t.Cleanup(func() { _ = killed.Process.Kill() }) // if the test fails before the kill
+	lines := make(chan []string, 1)
+	go func() {
+		scan := bufio.NewScanner(stdout)
+		for scan.Scan() {
+			if m := childLine.FindStringSubmatch(scan.Text()); m != nil {
+				lines <- m
+				return
+			}
+		}
+		close(lines)
+	}()
+	var m []string
+	select {
+	case m = <-lines:
+	case <-time.After(waitLimit):
+		t.Fatalf("the child did not say what it made within %v", waitLimit)
+	}
+	if m == nil {
+		t.Fatal("the child ended without saying what it made")
+	}
+	database, scratch, role := m[1], m[4], m[5]
+	if err := killed.Process.Kill(); err != nil {
+		t.Fatal(err)
+	}
+	_ = killed.Wait() // killed, so it fails
+	for catalog, names := range map[string][]string{"pg_database": {database, scratch}, "pg_roles": {role}} {
+		column := map[string]string{"pg_database": "datname", "pg_roles": "rolname"}[catalog]
+		for _, name := range names {
+			if !exists(t, catalog, column, name) {
+				t.Fatalf("premise: the killed run left %s", name)
+			}
+		}
+	}
+	// The server ends the killed run's session, and so its lock, once it
+	// sees the connection close.
+	id := strings.TrimPrefix(database, "vein_test_")
+	deadline := time.Now().Add(waitLimit)
+	for {
+		var held bool
+		if err := current.Load().server.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory'
+			AND classid::int8 = $1 AND objid::int8 = $2 AND objsubid = 2)`,
+			int64(uint32(runLock)), int64(uint32(runKey(id)))).Scan(&held); err != nil {
+			t.Fatal(err)
+		}
+		if !held {
+			break
+		}
+		if time.Now().After(deadline) {
+			t.Fatalf("the killed run's lock is still held after %v", waitLimit)
+		}
+		time.Sleep(20 * time.Millisecond)
+	}
+
+	if out, err := startChild(t, "TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart", "start").CombinedOutput(); err != nil {
+		t.Fatalf("the next run failed: %v\n%s", err, out)
+	}
+	t.Run("AC-76/the next start drops the killed run's database, scratch database and role", func(t *testing.T) {
+		for _, name := range []string{database, scratch} {
+			if exists(t, "pg_database", "datname", name) {
+				t.Errorf("the database %s the killed run left is still there", name)
+			}
+		}
+		if exists(t, "pg_roles", "rolname", role) {
+			t.Errorf("the role %s the killed run left is still there", role)
+		}
+	})
+	t.Run("AC-76/it keeps what a live run made", func(t *testing.T) {
+		for _, name := range []string{current.Load().database, myScratch} {
+			if !exists(t, "pg_database", "datname", name) {
+				t.Errorf("the live run's database %s was dropped", name)
+			}
+		}
+	})
+}
+
+func TestAC76ScratchNamesCarryTheRunAndTheirKind(t *testing.T) {
+	r := started(t)
+	want := regexp.MustCompile(`^vein_scratch_` + r.id + `_role_[0-9a-f]{12}$`)
+	a, b := ScratchName(t, "role"), ScratchName(t, "role")
+	if !want.MatchString(a) || !want.MatchString(b) || a == b {
+		t.Errorf("ScratchName gave %q and %q, want two names %s", a, b, want)
+	}
+	if m := runScratchName.FindStringSubmatch(a); m == nil || m[1] != r.id {
+		t.Errorf("%q does not read back as run %s's", a, r.id)
+	}
+}
+
 func TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase(t *testing.T) {
 	if os.Getenv(runChildEnv) == "unwrapped" {
 		wrapped.Store(false)
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test ./internal/testdb/`

Expected: it fails to build:

```text
internal/testdb/run_internal_test.go:60:10: undefined: ScratchName
internal/testdb/run_internal_test.go:214:17: undefined: runLock
internal/testdb/run_internal_test.go:214:41: undefined: runKey
internal/testdb/run_internal_test.go:251:10: undefined: ScratchName
internal/testdb/run_internal_test.go:255:10: undefined: runScratchName
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/testdb [build failed]
```

- [ ] **Step 3: Implement**

Change `src/server/internal/testdb/run.go`:

```diff
diff --git a/src/server/internal/testdb/run.go b/src/server/internal/testdb/run.go
index c477054..ac397d0 100644
--- a/src/server/internal/testdb/run.go
+++ b/src/server/internal/testdb/run.go
@@ -9,6 +9,7 @@ import (
 	"net/url"
 	"os"
 	"regexp"
+	"strconv"
 	"sync"
 	"sync/atomic"
 	"testing"
@@ -30,28 +31,38 @@ const (
 
 // runEnv carries a run's ID to the test binaries its tests start, such as
 // their own binary run again with -test.run. Such a binary uses the run's
-// database and does not drop it.
+// database, holds the run's lock while it runs, and drops neither.
 const runEnv = "VEIN_TESTDB_RUN"
 
-// templateLock is the first key of the advisory lock testdb takes on the
-// maintenance database for the template; the second is 0. Building or
+// The advisory locks testdb takes on the maintenance database, by their first
+// key. A run's lock has the run's ID, as an int32, for its second key: every
+// binary of a live run holds it shared, so another binary can take it alone
+// only once the run has ended. The template's lock has 0: building or
 // dropping a template takes it alone, copying one takes it shared.
-const templateLock int32 = 0x76656974 // "veit"
+const (
+	runLock      int32 = 0x7665696e // "vein"
+	templateLock int32 = 0x76656974 // "veit"
+)
 
 // templatePrefix starts the template's name; the first 12 hex digits of
 // db.MigrationsSum end it, so a change to the migrations gets a new one.
 const templatePrefix = "vein_test_template_"
 
-// A run's ID is 8 hex digits, and its database is vein_test_ and the ID.
+// A run's database is vein_test_ and the run's ID. Every other database and
+// role a run makes, and every name ScratchName gives, starts vein_scratch_
+// and the run's ID.
 var (
 	runDatabaseName = regexp.MustCompile(`^vein_test_([0-9a-f]{8})$`)
+	runScratchName  = regexp.MustCompile(`^vein_scratch_([0-9a-f]{8})_`)
 	runID           = regexp.MustCompile(`^[0-9a-f]{8}$`)
+	scratchKind     = regexp.MustCompile(`^[a-z]{1,12}$`)
 )
 
 // finishTimeout bounds dropping the run's database once the tests end.
 const finishTimeout = 30 * time.Second
 
-// A run is this test binary's use of the server: the database its tests use.
+// A run is this test binary's use of the server: the database its tests use,
+// and the session whose lock tells other binaries the run is live.
 type run struct {
 	id       string        // 8 hex digits
 	database string        // vein_test_<id>
@@ -60,6 +71,7 @@ type run struct {
 	app      *url.URL      // VEIN_TEST_APP_URL
 	template string        // vein_test_template_<12 hex digits>
 	server   *pgxpool.Pool // the schema owner on the maintenance database
+	lock     *pgx.Conn     // holds the run's lock until the binary ends
 }
 
 var (
@@ -76,7 +88,9 @@ var (
 //
 //	func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
 //
-// A binary killed before Run returns leaves its database behind.
+// A binary killed before Run returns leaves its database, and the scratch
+// databases and roles its tests had not dropped yet; the next binary to
+// start drops them.
 func Run(m *testing.M) int {
 	wrapped.Store(true)
 	code := m.Run()
@@ -89,7 +103,8 @@ func Run(m *testing.M) int {
 	return code
 }
 
-// finish drops the run's database, if this binary made it.
+// finish drops the run's database, if this binary made it, and ends the
+// session that holds the run's lock.
 func finish() error {
 	r := current.Load()
 	if r == nil {
@@ -104,6 +119,9 @@ func finish() error {
 		}
 	}
 	r.server.Close()
+	// Ending the session releases the run's lock; the server ends it even
+	// when Close reports an error.
+	_ = r.lock.Close(ctx)
 	return err
 }
 
@@ -141,26 +159,35 @@ func start(ctx context.Context) (*run, error) {
 	if err != nil {
 		return nil, err
 	}
-	r := &run{admin: admin, app: app, template: templatePrefix + db.MigrationsSum()[:12], server: server}
+	lock, err := pgx.Connect(ctx, admin.String())
+	if err != nil {
+		server.Close()
+		return nil, err
+	}
+	r := &run{admin: admin, app: app, template: templatePrefix + db.MigrationsSum()[:12], server: server, lock: lock}
 	if err := r.begin(ctx); err != nil {
 		server.Close()
+		_ = lock.Close(ctx) // the error above is the one to report
 		return nil, err
 	}
 	return r, nil
 }
 
 // begin joins the run that started this binary, if one did; otherwise it
-// picks a run ID and makes the run's database from the template.
+// claims a run ID, drops what ended runs left, and makes the run's database
+// from the template.
 func (r *run) begin(ctx context.Context) error {
 	if id := os.Getenv(runEnv); runID.MatchString(id) {
+		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
+			return fmt.Errorf("join run %s: %w", id, err)
+		}
 		r.id, r.database = id, "vein_test_"+id
 		return nil
 	}
-	b := make([]byte, 4)
-	if _, err := rand.Read(b); err != nil {
+	if err := r.claim(ctx); err != nil {
 		return err
 	}
-	r.id = hex.EncodeToString(b)
+	r.dropLeftovers(ctx)
 	r.database, r.own = "vein_test_"+r.id, true
 	if err := r.clone(ctx, r.database); err != nil {
 		return err
@@ -169,6 +196,108 @@ func (r *run) begin(ctx context.Context) error {
 	return os.Setenv(runEnv, r.id)
 }
 
+// claim picks a run ID no live run holds and holds its lock, shared, as
+// every binary of a run does.
+func (r *run) claim(ctx context.Context) error {
+	for range 10 {
+		b := make([]byte, 4)
+		if _, err := rand.Read(b); err != nil {
+			return err
+		}
+		id := hex.EncodeToString(b)
+		var free bool
+		if err := r.lock.QueryRow(ctx, "SELECT pg_try_advisory_lock($1, $2)", runLock, runKey(id)).Scan(&free); err != nil {
+			return fmt.Errorf("claim a run ID: %w", err)
+		}
+		if !free {
+			continue // a live run has it
+		}
+		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", runLock, runKey(id)); err != nil {
+			return fmt.Errorf("claim a run ID: %w", err)
+		}
+		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_unlock($1, $2)", runLock, runKey(id)); err != nil {
+			return fmt.Errorf("claim a run ID: %w", err)
+		}
+		r.id = id
+		return nil
+	}
+	return errors.New("claim a run ID: 10 tries found none free")
+}
+
+// dropLeftovers drops the databases and roles named for a run whose lock no
+// binary holds: a run killed before Run could drop them. A name of this
+// run's own ID counts too: the ID was free, so they are an ended run's. It
+// writes a failure to stderr and goes on, since a leftover takes room but
+// changes no test.
+func (r *run) dropLeftovers(ctx context.Context) {
+	databases, err := namesByRun(ctx, r.server, "SELECT datname FROM pg_database WHERE NOT datistemplate", true)
+	if err != nil {
+		warn("list databases: %v", err)
+		return
+	}
+	roles, err := namesByRun(ctx, r.server, "SELECT rolname FROM pg_roles", false)
+	if err != nil {
+		warn("list roles: %v", err)
+		return
+	}
+	ids := map[string]bool{}
+	for id := range databases {
+		ids[id] = true
+	}
+	for id := range roles {
+		ids[id] = true
+	}
+	for id := range ids {
+		var ended bool
+		if err := r.lock.QueryRow(ctx, "SELECT pg_try_advisory_lock($1, $2)", runLock, runKey(id)).Scan(&ended); err != nil {
+			warn("check run %s: %v", id, err)
+			continue
+		}
+		if !ended {
+			continue
+		}
+		// Databases first: a role cannot be dropped while it owns one.
+		for _, name := range databases[id] {
+			if _, err := r.server.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(name)+" WITH (FORCE)"); err != nil {
+				warn("drop database %s, left by an ended run: %v", name, err)
+			}
+		}
+		for _, name := range roles[id] {
+			if _, err := r.server.Exec(ctx, "DROP ROLE IF EXISTS "+ident(name)); err != nil {
+				warn("drop role %s, left by an ended run: %v", name, err)
+			}
+		}
+		if _, err := r.lock.Exec(ctx, "SELECT pg_advisory_unlock($1, $2)", runLock, runKey(id)); err != nil {
+			warn("release run %s: %v", id, err)
+		}
+	}
+}
+
+// namesByRun runs query, which selects names, and returns those named for a
+// run, by the run's ID: scratch names, and with runDatabases a run's
+// database too.
+func namesByRun(ctx context.Context, pool *pgxpool.Pool, query string, runDatabases bool) (map[string][]string, error) {
+	rows, err := pool.Query(ctx, query)
+	if err != nil {
+		return nil, err
+	}
+	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
+	if err != nil {
+		return nil, err
+	}
+	byRun := map[string][]string{}
+	for _, name := range names {
+		m := runScratchName.FindStringSubmatch(name)
+		if m == nil && runDatabases {
+			m = runDatabaseName.FindStringSubmatch(name)
+		}
+		if m != nil {
+			byRun[m[1]] = append(byRun[m[1]], name)
+		}
+	}
+	return byRun, nil
+}
+
 // clone makes the database name, a copy of the template, building the
 // template first if this build's migrations have none yet.
 func (r *run) clone(ctx context.Context, name string) error {
@@ -273,6 +402,23 @@ func (r *run) build(ctx context.Context, conn *pgx.Conn) error {
 	return nil
 }
 
+// ScratchName returns a fresh name for a database or role a test makes and
+// drops itself: vein_scratch_, the run's ID, kind, and 12 random hex digits.
+// If the run is killed before the test drops it, the next run to start drops
+// it. kind is 1 to 12 lower-case letters, such as db or role.
+func ScratchName(t *testing.T, kind string) string {
+	t.Helper()
+	if !scratchKind.MatchString(kind) {
+		t.Fatalf("ScratchName(%q): the kind must be 1 to 12 lower-case letters", kind)
+	}
+	r := started(t)
+	b := make([]byte, 6)
+	if _, err := rand.Read(b); err != nil {
+		t.Fatal(err)
+	}
+	return "vein_scratch_" + r.id + "_" + kind + "_" + hex.EncodeToString(b)
+}
+
 // testURL returns the URL in the environment variable key, or fallback if it
 // is unset. It must be a postgres:// URL with a user; the error does not
 // repeat it, as it may hold a password.
@@ -291,6 +437,12 @@ func at(base *url.URL, name string) string {
 	return u.String()
 }
 
+// runKey is the second key of run id's lock: its 8 hex digits as an int32.
+func runKey(id string) int32 {
+	v, _ := strconv.ParseUint(id, 16, 32) // runID matched it, or rand made it
+	return int32(uint32(v))
+}
+
 // ident quotes name as an SQL identifier.
 func ident(name string) string {
 	return pgx.Identifier{name}.Sanitize()
```

Change `src/server/internal/testdb/testdb.go`:

```diff
diff --git a/src/server/internal/testdb/testdb.go b/src/server/internal/testdb/testdb.go
index 1d29808..e74a898 100644
--- a/src/server/internal/testdb/testdb.go
+++ b/src/server/internal/testdb/testdb.go
@@ -10,8 +10,6 @@ package testdb
 
 import (
 	"context"
-	"crypto/rand"
-	"encoding/hex"
 	"errors"
 	"fmt"
 	"testing"
@@ -53,18 +51,14 @@ func Admin(t *testing.T) *pgxpool.Pool {
 }
 
 // Scratch returns a pool connected as the schema owner to a migrated
-// database of the test's own, a copy of the template named vein_scratch_ and
-// 12 hex digits, which is dropped when the test ends. A test that changes the schema, even
+// database of the test's own, a copy of the template named by ScratchName,
+// which is dropped when the test ends. A test that changes the schema, even
 // in a transaction it rolls back, uses it: an ALTER TABLE holds its table
 // against every other test of the binary until the transaction ends.
 func Scratch(t *testing.T) *pgxpool.Pool {
 	t.Helper()
 	r := started(t)
-	b := make([]byte, 6)
-	if _, err := rand.Read(b); err != nil {
-		t.Fatal(err)
-	}
-	name := "vein_scratch_" + hex.EncodeToString(b)
+	name := ScratchName(t, "db")
 	if err := r.clone(context.Background(), name); err != nil {
 		t.Fatalf("create scratch database: %v", err)
 	}
```

Change `src/server/internal/db/openapp_test.go`:

```diff
diff --git a/src/server/internal/db/openapp_test.go b/src/server/internal/db/openapp_test.go
index 4a96072..6bb822a 100644
--- a/src/server/internal/db/openapp_test.go
+++ b/src/server/internal/db/openapp_test.go
@@ -179,12 +179,12 @@ func expectRefused(t *testing.T, rawURL, reason string) {
 	}
 }
 
-// scratchRole creates a role with a random name and the given attributes,
-// drops it when the test ends, and returns its name.
+// scratchRole creates a role with a scratch name (testdb.ScratchName) and
+// the given attributes, drops it when the test ends, and returns its name.
 func scratchRole(t *testing.T, admin *pgxpool.Pool, attributes string) string {
 	t.Helper()
-	role := "vein_scratch_" + randomSuffix(t)
-	// CREATE ROLE takes no parameters; the name is random hex.
+	role := testdb.ScratchName(t, "role")
+	// CREATE ROLE takes no parameters; the name is letters, digits and '_'.
 	if _, err := admin.Exec(context.Background(), "CREATE ROLE "+role+" "+attributes); err != nil {
 		t.Fatal(err)
 	}
@@ -196,15 +196,16 @@ func scratchRole(t *testing.T, admin *pgxpool.Pool, attributes string) string {
 	return role
 }
 
-// scratchDatabase creates an empty database with a random name and returns
-// a pool connected to it as admin's role and a URL like base for it. When
-// the test ends it closes the pool and drops the database, so register the
-// roles that own objects in it first: cleanup runs last-in, first-out.
+// scratchDatabase creates an empty database with a scratch name
+// (testdb.ScratchName) and returns a pool connected to it as admin's role
+// and a URL like base for it. When the test ends it closes the pool and
+// drops the database, so register the roles that own objects in it first:
+// cleanup runs last-in, first-out.
 func scratchDatabase(t *testing.T, admin *pgxpool.Pool, base *url.URL) (*pgxpool.Pool, *url.URL) {
 	t.Helper()
 	ctx := context.Background()
-	name := "vein_scratch_" + randomSuffix(t)
-	// CREATE DATABASE takes no parameters; the name is random hex.
+	name := testdb.ScratchName(t, "db")
+	// CREATE DATABASE takes no parameters; the name is letters, digits and '_'.
 	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
 		t.Fatal(err)
 	}
@@ -235,15 +236,17 @@ func parseURL(t *testing.T, raw string) *url.URL {
 	return u
 }
 
-// scratchLoginRole creates a login role with a random name and password and
-// the given attributes, drops it when the test ends, and returns its name and
-// a URL like base that connects as it.
+// scratchLoginRole creates a login role with a scratch name
+// (testdb.ScratchName), a random password and the given attributes, drops it
+// when the test ends, and returns its name and a URL like base that connects
+// as it.
 func scratchLoginRole(t *testing.T, admin *pgxpool.Pool, base *url.URL, attributes string) (role, roleURL string) {
 	t.Helper()
 	ctx := context.Background()
-	role = "vein_scratch_" + randomSuffix(t)
+	role = testdb.ScratchName(t, "login")
 	password := randomSuffix(t)
-	// CREATE ROLE takes no parameters; both values are random hex.
+	// CREATE ROLE takes no parameters; the name is letters, digits and '_',
+	// the password random hex.
 	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' "+attributes); err != nil {
 		t.Fatal(err)
 	}
```

Change `src/server/cmd/vein-api/main_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
index b8137e2..e6067f2 100644
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -57,13 +57,14 @@ const (
 	childStopsAtOnce = "stop"
 )
 
-// scratchName matches the names scratchDatabase gives:
-// vein_scratch_<unix seconds>_<12 hex digits>. internal/db names its own
-// scratch databases vein_scratch_<12 hex digits>, which never match.
+// scratchName matches the names scratchDatabase gave before testdb named
+// scratch databases for their run: vein_scratch_<unix seconds>_<12 hex
+// digits>. testdb's names, vein_scratch_<run>_<kind>_<12 hex digits>, never
+// match.
 var scratchName = regexp.MustCompile(`^vein_scratch_([0-9]+)_[0-9a-f]{12}$`)
 
-// scratchMaxAge is the age past which a scratch database counts as left
-// behind by a run killed before its cleanup.
+// scratchMaxAge is the age past which a scratch database of the old form
+// counts as left behind by a run killed before its cleanup.
 const scratchMaxAge = time.Hour
 
 // sigintIgnoredAtStart reports whether the test binary started with SIGINT
@@ -1150,20 +1151,16 @@ func appliedVersions(t *testing.T, pool *pgxpool.Pool) []string {
 	return versions
 }
 
-// scratchDatabase creates an empty database named
-// vein_scratch_<unix seconds>_<random hex>, drops it when the test ends, and
-// returns its name. It first drops the scratch databases runs killed before
-// their cleanup left behind over scratchMaxAge ago.
+// scratchDatabase creates an empty database with a scratch name
+// (testdb.ScratchName), drops it when the test ends, and returns its name. It
+// first drops the scratch databases of the old form that runs killed before
+// their cleanup left behind over scratchMaxAge ago; testdb drops those of
+// the new form at the next start.
 func scratchDatabase(t *testing.T, admin *pgxpool.Pool) string {
 	t.Helper()
-	now := time.Now()
-	dropStaleScratchDatabases(t, admin, now)
-	b := make([]byte, 6)
-	if _, err := rand.Read(b); err != nil {
-		t.Fatal(err)
-	}
-	name := fmt.Sprintf("vein_scratch_%d_%s", now.Unix(), hex.EncodeToString(b))
-	// CREATE DATABASE takes no parameters; the name is digits and hex.
+	dropStaleScratchDatabases(t, admin, time.Now())
+	name := testdb.ScratchName(t, "db")
+	// CREATE DATABASE takes no parameters; the name is letters, digits and '_'.
 	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
 		t.Fatal(err)
 	}
```

Change `src/server/cmd/vein-api/pgtools_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/pgtools_test.go b/src/server/cmd/vein-api/pgtools_test.go
index 034a7fc..3207128 100644
--- a/src/server/cmd/vein-api/pgtools_test.go
+++ b/src/server/cmd/vein-api/pgtools_test.go
@@ -17,6 +17,7 @@ import (
 	"github.com/jackc/pgx/v5/pgxpool"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
+	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // requirePGToolsEnv, set to 1, makes a test that needs PostgreSQL's client
@@ -151,15 +152,15 @@ func (p *production) appURL(database string) string {
 	return u.String()
 }
 
-// freshName returns a fresh name vein_scratch_<kind>_<hex>, and a random
-// password.
+// freshName returns a fresh scratch name of kind (testdb.ScratchName), and a
+// random password.
 func freshName(t *testing.T, kind string) (name, password string) {
 	t.Helper()
-	b := make([]byte, 12)
+	b := make([]byte, 6)
 	if _, err := rand.Read(b); err != nil {
 		t.Fatal(err)
 	}
-	return "vein_scratch_" + kind + "_" + hex.EncodeToString(b[:6]), hex.EncodeToString(b[6:])
+	return testdb.ScratchName(t, kind), hex.EncodeToString(b)
 }
 
 // scratchRole creates, as admin, a login role with a name from freshName
```

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index b2a1e8d..106b861 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -317,12 +317,17 @@ client programs, `psql`, `pg_dump` and `pg_restore`, from the directory
 those tests skip; with `VEIN_TEST_REQUIRE_PG_TOOLS=1`, as CI sets, they
 fail instead.
 
-Some tests create databases and roles named `vein_scratch_…`, superuser
-and `BYPASSRLS` roles among them, and drop each when the test ends. A
-killed run leaves them behind, and its own `vein_test_` database: the
-`cmd/vein-api` tests drop their own scratch databases once over an hour
-old, if the `VEIN_TEST_ADMIN_URL` role owns them, but nothing drops the
-others or the roles. Run the tests only on a server you can lose.
+Some tests create databases and roles of their own, superuser and
+`BYPASSRLS` roles among them, named by `testdb.ScratchName`:
+`vein_scratch_`, the run ID, a kind such as `db` or `role`, and 12 random
+hex digits. Each test drops its own when it ends. A run killed before then
+leaves its database and these behind; while a binary runs it holds an
+advisory lock on its run ID, and the next binary to start drops every
+`vein_test_` database and `vein_scratch_` database and role whose run no
+binary holds. Older names, `vein_scratch_` and 12 hex digits or a Unix
+time, are from before `testdb.Run`: the `cmd/vein-api` tests drop such
+databases of their own once over an hour old; drop the rest by hand, or
+reset everything as below. Run the tests only on a server you can lose.
 
 To start again from an empty test database:
 
```

- [ ] **Step 4: Run them to see them pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./internal/testdb/ ./internal/db/ ./cmd/vein-api/`

Expected: no file listed, then `ok` for the three packages. Then, once
no test run is live,
`SELECT datname FROM pg_database WHERE datname ~ '^vein_(test|scratch)_[0-9a-f]{8}'`
and `SELECT rolname FROM pg_roles WHERE rolname ~ '^vein_scratch_[0-9a-f]{8}_'`
list nothing.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/testdb src/server/internal/db/openapp_test.go src/server/cmd/vein-api/main_test.go src/server/cmd/vein-api/pgtools_test.go src/server/README.md
git commit -m "VEIN-NNN feat(testdb): name scratch databases for their run and drop what killed runs left"
```

---

### Task 3: Check in CI that the tests leave nothing behind (AC-76)

CI proves `vein_test` no longer grows and nothing is left behind, and the
README and CI describe the same set-up (D7, D10).

- **`dev/test-leftovers.sql`** raises an error naming every `vein_test_<id>`
  or `vein_scratch_` database or role, and every table in the database it
  runs on.
- **CI** runs it on `vein_test` after the Go tests, the root ones and
  the load test too (it goes after VEIN-151's load step), unless the run
  was cancelled; the comment of "Start PostgreSQL 17" and
  `src/deploy/README.md`'s CI list say what `vein_test` is now.
- **The README** gives the same command, and says when to reset
  `vein_test` once.
- **`TestAC76CIAndTheREADMEDescribeTheSameTestDatabases`** reads both.

**Files:**
- Create: `src/server/dev/test-leftovers.sql`
- Modify: `.github/workflows/ci.yml`, `src/server/README.md`, `src/deploy/README.md`
- Test: `src/server/cmd/vein-api/testdatabases_docs_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/cmd/vein-api/testdatabases_docs_test.go`:

```go
package main

import (
	"os"
	"strings"
	"testing"
)

// AC-76: src/server/README.md and CI describe the same test databases. The
// README's Test database section says how a run's database is made, named
// and dropped, and how to check that nothing was left behind; CI runs that
// check, on the same maintenance database, after every Go test.
func TestAC76CIAndTheREADMEDescribeTheSameTestDatabases(t *testing.T) {
	const (
		maintenance = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
		leftovers   = "dev/test-leftovers.sql"
	)
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	section, ok := markdownSection(string(raw), "### Test database")
	if !ok {
		t.Fatal("src/server/README.md has no Test database section")
	}
	t.Run("AC-76/the README says how a run's database is made, named, dropped and checked", func(t *testing.T) {
		for _, want := range []string{
			"func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }",
			"`vein_test_template_`", "`db.MigrationsSum`", "`vein_test_` and a run ID",
			"`testdb.ScratchName`", "advisory lock on its run ID", maintenance, leftovers,
		} {
			if !strings.Contains(flat(section), want) {
				t.Errorf("the Test database section does not say %q", want)
			}
		}
	})
	t.Run("AC-76/CI runs the README's check on its maintenance database after every Go test", func(t *testing.T) {
		job := ciJob(t, readCIWorkflow(t), "check")
		check := strings.Index(job, "-f "+leftovers)
		if check < 0 {
			t.Fatalf("CI's check job never runs %s", leftovers)
		}
		line := job[strings.LastIndex(job[:check], "\n")+1 : check]
		if !strings.Contains(line, "psql '"+maintenance+"'") {
			t.Errorf("CI runs %s as %q, want psql on %s", leftovers, line, maintenance)
		}
		for _, tests := range []string{
			"go test -race -count=1 -json ./...",
			"-run '^TestAC60InstallSh' ./cmd/vein-api/",
			"-run '^(TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$' ./internal/loadtest/",
		} {
			if at := strings.Index(job, tests); at < 0 || at > check {
				t.Errorf("CI's check job runs %s before %q, want after it", leftovers, tests)
			}
		}
	})
}
```

- [ ] **Step 2: Run it to see it fail**

Run: `go test -count=1 -run TestAC76CIAndTheREADMEDescribeTheSameTestDatabases ./cmd/vein-api/`

Expected:

```text
--- FAIL: TestAC76CIAndTheREADMEDescribeTheSameTestDatabases (0.00s)
    --- FAIL: TestAC76CIAndTheREADMEDescribeTheSameTestDatabases/AC-76/the_README_says_how_a_run's_database_is_made,_named,_dropped_and_checked (0.00s)
        testdatabases_docs_test.go:33: the Test database section does not say "dev/test-leftovers.sql"
    --- FAIL: TestAC76CIAndTheREADMEDescribeTheSameTestDatabases/AC-76/CI_runs_the_README's_check_on_its_maintenance_database_after_every_Go_test (0.00s)
        testdatabases_docs_test.go:41: CI's check job never runs dev/test-leftovers.sql
FAIL
```

- [ ] **Step 3: Implement**

Create `src/server/dev/test-leftovers.sql`:

```sql
-- Fails, naming each, if the Go tests left a database, a role or a table
-- behind (AC-76): every test binary drops the database internal/testdb made
-- for it, and the next binary to start drops what a killed one left, so
-- once no test run is live there is none of them, and the maintenance
-- database, vein_test, holds no table. CI runs it after the Go tests; see
-- src/server/README.md, Test database. Run it on the maintenance database,
-- as its owner:
--
--   psql "$VEIN_TEST_ADMIN_URL" -v ON_ERROR_STOP=1 -X -q -f dev/test-leftovers.sql
DO $$
DECLARE
  left_behind text;
BEGIN
  SELECT string_agg(what, ', ' ORDER BY what) INTO left_behind FROM (
    SELECT 'database ' || datname AS what
      FROM pg_catalog.pg_database
     WHERE datname ~ '^vein_test_[0-9a-f]{8}$' OR datname LIKE 'vein\_scratch\_%'
    UNION ALL
    SELECT 'role ' || rolname
      FROM pg_catalog.pg_roles
     WHERE rolname LIKE 'vein\_scratch\_%'
    UNION ALL
    SELECT 'table ' || schemaname || '.' || tablename || ' in ' || pg_catalog.current_database()
      FROM pg_catalog.pg_tables
     WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
  ) AS leftover;
  IF left_behind IS NOT NULL THEN
    RAISE EXCEPTION 'the Go tests left behind: %', left_behind
      USING HINT = 'src/server/README.md, Test database, says how they are dropped';
  END IF;
END
$$;
```

Change `.github/workflows/ci.yml`:

```diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -45,7 +45,8 @@ jobs:
 
       - name: Start PostgreSQL 17
         # compose.yaml's server on 127.0.0.1:55432 with the roles and the
-        # vein_test database of dev/initdb, which internal/testdb expects.
+        # vein_test database of dev/initdb, where internal/testdb makes and
+        # drops each Go test binary's database.
         working-directory: src/server
         run: docker compose up -d --wait
       - name: PostgreSQL 17 client programs
@@ -119,6 +120,12 @@ jobs:
           if grep -q -- '--- SKIP' "$out"; then echo "::error::the load test skipped"; exit 1; fi
           if ! grep -q '^--- PASS: TestAC75LoadAtHospitalScale ' "$out"; then echo "::error::the timed load test did not run"; exit 1; fi
           if ! grep -q '^--- PASS: TestAC75TheTimedReadsAnswerHospitalScaleData ' "$out"; then echo "::error::the load test's answers were not checked"; exit 1; fi
+      - name: Nothing left behind by the Go tests
+        # Every test binary drops its database and what its tests made, and
+        # vein_test holds no table (src/server/README.md, Test database).
+        if: ${{ !cancelled() }}
+        working-directory: src/server
+        run: psql 'postgres://vein:vein@localhost:55432/vein_test?sslmode=disable' -v ON_ERROR_STOP=1 -X -q -f dev/test-leftovers.sql
 
       - name: Web dependencies
         working-directory: src/web
```

Change `src/server/README.md`:

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 106b861..6e72f45 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -329,7 +329,15 @@ time, are from before `testdb.Run`: the `cmd/vein-api` tests drop such
 databases of their own once over an hour old; drop the rest by hand, or
 reset everything as below. Run the tests only on a server you can lose.
 
-To start again from an empty test database:
+To check that the tests left nothing behind, when no test run is live, as
+CI does after the Go tests:
+
+```sh
+psql "${VEIN_TEST_ADMIN_URL:-postgres://vein:vein@localhost:55432/vein_test?sslmode=disable}" -v ON_ERROR_STOP=1 -X -q -f dev/test-leftovers.sql
+```
+
+To start again from an empty test database, such as once to drop the rows
+the shared `vein_test` gathered before `testdb.Run`:
 
 ```sh
 PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c "CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"
````

Change `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 135244a..518af1d 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -151,9 +151,10 @@ nothing in `dist/`.
 runs by hand:
 
 1. PostgreSQL 17 from `src/server/compose.yaml` (`docker compose up -d --wait`),
-   on port 55432 with the roles and `vein_test` database that
-   `internal/testdb` expects, and PostgreSQL 17's client programs from the
-   PostgreSQL project's apt repository, for the tests of the scripts here;
+   on port 55432 with the roles and `vein_test` database where
+   `internal/testdb` makes each test binary's database, and PostgreSQL
+   17's client programs from the PostgreSQL project's apt repository, for
+   the tests of the scripts here;
 2. `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...`, with
    `VEIN_PG_BIN=/usr/lib/postgresql/17/bin` and
    `VEIN_TEST_REQUIRE_PG_TOOLS=1`, so a test that needs `psql` or `pg_dump`
@@ -165,7 +166,10 @@ runs by hand:
    [`src/server/README.md`](../server/README.md#load-test)), on its own and
    without `-race`, with `VEIN_LOAD_TEST=1`: there too a skip fails the
    run, and its results go to `test-results/load.json`, which only the
-   hospital-scale story's coverage check reads;
+   hospital-scale story's coverage check reads; then
+   `src/server/dev/test-leftovers.sql`, which fails the run if the tests
+   left a database, a `vein_scratch_` role or a table in `vein_test`
+   behind (`src/server/README.md`, Test database);
 3. `pnpm install --frozen-lockfile`, then `format:check`, `lint`,
    `typecheck`, `check:api`, `test:json` and `build`;
 4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
```

- [ ] **Step 4: Run it to see it pass**

Run: `go test -count=1 -run 'TestAC76|TestVEIN069|TestVEIN132|TestVEIN151|TestTheRunbookNamesOnlyFilesThatExist' ./cmd/vein-api/`

Expected: `ok`. Then, with no test run live, the README's check:

```sh
psql "${VEIN_TEST_ADMIN_URL:-postgres://vein:vein@localhost:55432/vein_test?sslmode=disable}" -v ON_ERROR_STOP=1 -X -q -f dev/test-leftovers.sql
```

Expected: no output, exit 0, on a server reset once as the README says:
`vein_test` still holds the tables the suite migrated into it before
Task 1, and the check fails on them until then, with
`the Go tests left behind: table public.audit_events in vein_test, …`.

- [ ] **Step 5: Commit**

```bash
git add src/server/dev/test-leftovers.sql .github/workflows/ci.yml src/server/README.md src/deploy/README.md src/server/cmd/vein-api/testdatabases_docs_test.go
git commit -m "VEIN-NNN ci: check that the Go tests leave nothing behind"
```

---

### Task 4: Give serve a clock (AC-78)

The server reads every time it uses from one clock a test can set (D14);
the journeys use it from Task 5.

- **`serveAt(ctx, getenv, listen, ready, now)`** is `serve` with `now`
  for `httpapi.Deps.Now` and the three loops; `serve` calls it with
  `time.Now`.
- **`startServeAt(t, getenv, now)`** is the tests' `startServe` with a
  clock.

**Files:**
- Modify: `src/server/cmd/vein-api/main.go`, `src/server/cmd/vein-api/main_test.go`
- Test: `src/server/cmd/vein-api/serve_clock_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/cmd/vein-api/serve_clock_test.go`. A code `create-org`
gave in 2020 signs in on a server whose clock stands then, and its session
runs from then; the wall clock's server refuses it:

```go
package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-78: serve reads the time from the clock it is given. A session it opens
// runs from the clock's instant, and a code create-org gave at that instant
// signs in, though the wall clock has long passed its expiry; serve on the
// wall clock refuses such a code.
func TestAC78ServeReadsTheTimeFromItsClock(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	at := time.Date(2020, time.January, 31, 23, 59, 0, 0, time.FixedZone("ICT", 7*60*60))
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	// codeAt creates an organisation at slug at the instant at, and returns
	// its Org Admin's one-time code.
	codeAt := func(t *testing.T, slug string) string {
		t.Helper()
		var out bytes.Buffer
		if err := createOrg(ctx, []string{"-name", "Clock Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
			envOf(env), &out, at); err != nil {
			t.Fatalf("create-org: %v", err)
		}
		m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
		if m == nil {
			t.Fatalf("create-org printed %q, want a one-time code", out.String())
		}
		return m[1]
	}
	browserOf := func(t *testing.T, addr, slug string) *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}

	t.Run("AC-78/serve on a clock signs the code in, and the session runs from the clock's instant", func(t *testing.T) {
		slug := "clk-" + randomHexString(t, 5)
		code := codeAt(t, slug)
		addr, _, _ := startServeAt(t, envOf(env), func() time.Time { return at })
		b := browserOf(t, addr, slug)
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": code}, http.StatusOK)
		if b.cookie == nil || !b.cookie.Expires.Equal(at.Add(auth.SessionLifetime)) {
			t.Errorf("session cookie = %+v, want it to expire %v after %s", b.cookie, auth.SessionLifetime, at)
		}
	})
	t.Run("AC-78/serve on the wall clock refuses a code given at that instant", func(t *testing.T) {
		slug := "wal-" + randomHexString(t, 5)
		code := codeAt(t, slug)
		addr, _, _ := startServe(t, envOf(env))
		if resp, raw := browserOf(t, addr, slug).do(http.MethodPost, "/api/v1/session/code",
			map[string]string{"staffId": "A0001", "code": code}); resp.StatusCode == http.StatusOK {
			t.Errorf("a code given at %s signed in on the wall clock: %s", at, raw)
		}
	})
}
```

- [ ] **Step 2: Run it to see it fail**

Run: `go test -count=1 -run TestAC78ServeReadsTheTimeFromItsClock ./cmd/vein-api/`

Expected:

```text
cmd/vein-api/serve_clock_test.go:52:17: undefined: startServeAt
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
```

- [ ] **Step 3: Implement**

Change `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index 180dc38..e1dd980 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -259,6 +259,13 @@ func migrate(ctx context.Context, getenv func(string) string) error {
 // connections, so a test can find the port the system picked for VEIN_ADDR
 // 127.0.0.1:0.
 func serve(ctx context.Context, getenv func(string) string, listen listenFunc, ready func(addr string)) error {
+	return serveAt(ctx, getenv, listen, ready, time.Now)
+}
+
+// serveAt is serve with now for its clock: the API, the cutoff sweep, the
+// notifier and the anonymiser read the time from it. A journey test gives it
+// a clock that stands at an instant the test sets.
+func serveAt(ctx context.Context, getenv func(string) string, listen listenFunc, ready func(addr string), now func() time.Time) error {
 	// Read the settings first, so a bad one is refused before serve
 	// connects; the pool is filled in once open.
 	deps, err := serverDeps(nil, getenv)
@@ -298,6 +305,7 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 		return err
 	}
 	deps.Pool = pool
+	deps.Now = now
 	// Deferred before serveOn runs, so the pool outlives the shutdown that
 	// waits for requests using it.
 	defer pool.Close()
@@ -310,13 +318,13 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 		jobsCtx, cancel := context.WithCancel(ctx)
 		var waits []func()
 		if every != 0 {
-			waits = append(waits, trade.StartSweeper(jobsCtx, pool, every, time.Now, nil, slog.Default()))
+			waits = append(waits, trade.StartSweeper(jobsCtx, pool, every, now, nil, slog.Default()))
 		}
 		if notifyEvery != 0 {
-			waits = append(waits, notify.Start(jobsCtx, pool, notifyEvery, time.Now, cfg, nil, slog.Default()))
+			waits = append(waits, notify.Start(jobsCtx, pool, notifyEvery, now, cfg, nil, slog.Default()))
 		}
 		if anonymiseEvery != 0 {
-			waits = append(waits, pdpa.StartAnonymiser(jobsCtx, pool, anonymiseEvery, time.Now, nil, slog.Default()))
+			waits = append(waits, pdpa.StartAnonymiser(jobsCtx, pool, anonymiseEvery, now, nil, slog.Default()))
 		}
 		return func() {
 			cancel()
```

Change `src/server/cmd/vein-api/main_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
index e6067f2..5b2e5e6 100644
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -960,6 +960,12 @@ func runBounded(t *testing.T, args []string, getenv func(string) string) error {
 // fails the test unless serve returns within waitLimit, so a server a failed
 // test leaves running does not run on into the next.
 func startServe(t *testing.T, getenv func(string) string) (addr string, stop context.CancelFunc, done <-chan error) {
+	t.Helper()
+	return startServeAt(t, getenv, time.Now)
+}
+
+// startServeAt is startServe with serve on the clock now (see serveAt).
+func startServeAt(t *testing.T, getenv func(string) string, now func() time.Time) (addr string, stop context.CancelFunc, done <-chan error) {
 	t.Helper()
 	ctx, cancel := context.WithCancel(context.Background())
 	addrc := make(chan string, 1)
@@ -967,7 +973,7 @@ func startServe(t *testing.T, getenv func(string) string) (addr string, stop con
 	finished := make(chan struct{})
 	go func() {
 		defer close(finished)
-		result <- serve(ctx, getenv, new(net.ListenConfig).Listen, func(a string) { addrc <- a })
+		result <- serveAt(ctx, getenv, new(net.ListenConfig).Listen, func(a string) { addrc <- a }, now)
 	}()
 	// The test may have read result already, so the cleanup waits on
 	// finished instead.
```

- [ ] **Step 4: Run it to see it pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 -run 'TestAC78|Serve|Journey' ./cmd/vein-api/`

Expected: no file listed, then `ok`.

- [ ] **Step 5: Commit**

```bash
git add src/server/cmd/vein-api/main.go src/server/cmd/vein-api/main_test.go src/server/cmd/vein-api/serve_clock_test.go
git commit -m "VEIN-NNN feat(api): give serve a clock"
```

---

### Task 5: Share one set-up across the journeys (AC-77, AC-78)

The six developer journeys get their organisation, server, browsers and
set-up from one helper, and run on a clock their test sets (D11 to D15,
D17). The QA journeys move in Task 6; the month's end is Task 7's.

- **`journey_setup_test.go`**: `newJourney`, `journeyOptions` (the
  organisation's name and slug prefix, extra settings for serve, and
  `signedOut` for AC-09's journey, which signs in itself);
  `j.browser()`, `j.otherOrg` (a second organisation on the same server),
  `j.step` (one ordered sequence; it logs each step it skips), `need`,
  `j.date`, `j.auditRange`, `j.dbNow`; `setUp` and its `journeySpec`, the
  shift types `morning`, `afternoon` and `night`; `journeyPeople`, a
  page of `GET /people`, which `setUp` reads to the last page (`?limit=100`,
  then `?after=` while the answer has `next`); `j.root`, which fails
  with the units it got rather than index `[0]`; `journeyAt`.
- **Each journey file:** its test is one line,
  `xJourney(t, journeyAt(t))`; `xJourney(t, now)` is the old body with its
  set-up replaced by `newJourney` and `j.setUp`, every `time.Now()` by
  `now`, and its audit reads given `j.auditRange()`.
- **`TestAC77ASetUpThatFindsNoUnitFailsWithAMessage`** runs a set-up, in a
  child process, against a server that lists no unit.

**Files:**
- Create: `src/server/cmd/vein-api/journey_setup_test.go`
- Modify: `src/server/cmd/vein-api/journey_test.go`, `setup_journey_test.go`, `roster_journey_test.go`, `listing_journey_test.go`, `trade_journey_test.go`, `notify_journey_test.go`
- Test: `src/server/cmd/vein-api/journeys_test.go`

- [ ] **Step 1: Write the failing test**

Create `src/server/cmd/vein-api/journeys_test.go`:

```go
package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// journeyChildEnv makes the test binary, run again by a test below, do what
// its value names instead of the test as usual.
const journeyChildEnv = "VEIN_API_TEST_JOURNEY_CHILD"

// A journey's set-up that lists no root unit fails the journey, saying what
// the server answered; it does not panic. The journey runs in a child, the
// test binary run again, as its failure would fail this test.
func TestAC77ASetUpThatFindsNoUnitFailsWithAMessage(t *testing.T) {
	if os.Getenv(journeyChildEnv) == "no units" {
		// A server that lists no unit, and answers nothing else.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/api/v1/units" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "[]")
		}))
		t.Cleanup(srv.Close)
		j := &journey{t: t, cur: t, ok: true, addr: srv.Listener.Addr().String(),
			units: map[string]string{}, ranks: map[string]string{}, people: map[string]string{}}
		j.admin = j.browserAt("none")
		j.step("AC-05/the Org Admin sets up a ward", func(t *testing.T) {
			j.setUp(t, journeySpec{units: []journeyUnit{{name: "Ward 5"}}})
		})
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAC77ASetUpThatFindsNoUnitFailsWithAMessage$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), journeyChildEnv+"=no units")
	raw, err := cmd.CombinedOutput()
	out := string(raw)
	if err == nil {
		t.Fatalf("the journey passed with no unit listed:\n%s", out)
	}
	if strings.Contains(out, "panic:") {
		t.Errorf("the journey panicked:\n%s", out)
	}
	if !strings.Contains(out, "units = [], want the root unit") {
		t.Errorf("the journey failed without saying the units were listed empty:\n%s", out)
	}
}
```

- [ ] **Step 2: Run it to see it fail**

Run: `go test -count=1 -run TestAC77 ./cmd/vein-api/`

Expected:

```text
cmd/vein-api/journeys_test.go:32:9: undefined: journey
cmd/vein-api/journeys_test.go:36:15: undefined: journeySpec
cmd/vein-api/journeys_test.go:36:36: undefined: journeyUnit
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
```

- [ ] **Step 3: Implement**

Create `src/server/cmd/vein-api/journey_setup_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The set-up every journey test shares (AC-77), and the clock they run on
// (AC-78).

// oneTimeCode finds the Org Admin's one-time code in what create-org prints.
var oneTimeCode = regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`)

// bangkok returns Asia/Bangkok, a new organisation's zone, which the
// journeys' dates are in.
func bangkok(t *testing.T) *time.Location {
	t.Helper()
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// journeyAt is the instant a journey runs at unless a test sets another:
// noon in Bangkok on the day the test starts. The clock stands still there,
// so no journey sees a day or a month end pass under it.
func journeyAt(t *testing.T) time.Time {
	t.Helper()
	now := time.Now().In(bangkok(t))
	return time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
}

// A journey is an organisation create-org made on the run's test database,
// served by a real vein-api serve, both on a clock that stands at now, and
// its Org Admin's browser. Its steps run in order (step).
type journey struct {
	t        *testing.T
	cur      *testing.T // the running step's t, or t between steps
	pool     *db.AppPool
	now      time.Time
	loc      *time.Location // the organisation's zone, Asia/Bangkok
	month    roster.Month   // the month after now there
	slug     string
	orgID    string
	addr     string            // where serve listens
	env      map[string]string // serve's and create-org's settings
	code     string            // the Org Admin's one-time code
	admin    *browser          // the Org Admin's browser
	browsers []*browser        // every browser, pointed at each step's t
	ok       bool              // no step has failed yet

	// What setUp made.
	rootID  string
	trackID string
	units   map[string]string // unit name to ID
	ranks   map[string]string // rank name to ID
	people  map[string]string // staff ID to person ID
}

// journeyOptions are what a journey's organisation and server start with.
type journeyOptions struct {
	name   string            // the organisation's name, such as "Roster Hospital"
	prefix string            // the start of its slug, such as "ros"
	env    map[string]string // serve's settings beyond the base domain and address
	// signedOut leaves the Org Admin signed out, for the journey of signing
	// in with the code.
	signedOut bool
}

// newJourney creates the organisation at now, as create-org does, and
// serves it on a clock that stands at now. Unless o.signedOut, its Org
// Admin, A0001, is signed in with the one-time code create-org printed.
func newJourney(t *testing.T, now time.Time, o journeyOptions) *journey {
	t.Helper()
	pool := testdb.New(t)
	loc := bangkok(t)
	j := &journey{t: t, cur: t, pool: pool, now: now, loc: loc, month: roster.MonthAt(now, loc).Next(),
		slug: o.prefix + "-" + randomHexString(t, 5), ok: true,
		units: map[string]string{}, ranks: map[string]string{}, people: map[string]string{}}
	j.env = map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	maps.Copy(j.env, o.env)
	j.code, j.orgID = j.createOrg(t, o.name, j.slug)
	j.addr, _, _ = startServeAt(t, envOf(j.env), j.clock)
	j.admin = j.browser()
	if !o.signedOut {
		j.signIn(j.admin, "A0001", j.code)
	}
	return j
}

// clock is the journey's clock.
func (j *journey) clock() time.Time { return j.now }

// createOrg runs create-org for an organisation called name at slug, and
// returns its Org Admin's one-time code and the organisation's ID.
func (j *journey) createOrg(t *testing.T, name, slug string) (code, orgID string) {
	t.Helper()
	ctx := context.Background()
	var out bytes.Buffer
	if err := createOrg(ctx, []string{"-name", name, "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(j.env), &out, j.now); err != nil {
		t.Fatalf("create-org %s: %v", slug, err)
	}
	m := oneTimeCode.FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	id, err := org.IDBySlug(ctx, j.pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	return m[1], id
}

// otherOrg creates a second organisation, served by the same server, and
// returns its Org Admin's browser, signed in.
func (j *journey) otherOrg(t *testing.T, name, prefix string) *browser {
	t.Helper()
	slug := prefix + "-" + randomHexString(t, 5)
	code, _ := j.createOrg(t, name, slug)
	b := j.browserAt(slug)
	j.signIn(b, "A0001", code)
	return b
}

// browser returns a new browser for the organisation's host.
func (j *journey) browser() *browser { return j.browserAt(j.slug) }

// browserAt returns a new browser for slug's host on the journey's server.
// It does not follow redirects, so a step sees what the server answered.
func (j *journey) browserAt(slug string) *browser {
	b := &browser{t: j.cur, addr: j.addr, host: slug + ".vein.example", client: &http.Client{
		Timeout: waitLimit, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	j.t.Cleanup(b.client.CloseIdleConnections)
	j.browsers = append(j.browsers, b)
	return b
}

// signIn signs b in with a staff ID and one-time code, and sets the password
// every journey uses.
func (j *journey) signIn(b *browser, staffID, code string) {
	b.t.Helper()
	b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
	b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
}

// step runs f as the subtest name, with every browser pointed at its t,
// unless an earlier step failed; then it logs that it skips the step. A
// journey's steps are one ordered sequence, each building on the ones
// before: never run them filtered with -run.
func (j *journey) step(name string, f func(t *testing.T)) {
	j.t.Helper()
	if !j.ok {
		j.t.Logf("skipping %q: an earlier step failed", name)
		return
	}
	j.ok = j.t.Run(name, func(t *testing.T) {
		j.cur = t
		defer func() { j.cur = j.t }()
		for _, b := range j.browsers {
			b.t = t
		}
		f(t)
	})
}

// need fails the step at once if an ID an earlier step carries is empty, as
// it is when that step was filtered out with -run. ids are name, value
// pairs.
func need(t *testing.T, ids ...string) {
	t.Helper()
	for i := 0; i+1 < len(ids); i += 2 {
		if ids[i+1] == "" {
			t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
		}
	}
}

// date returns the date days after the journey's clock in its organisation's
// zone, as the API writes dates.
func (j *journey) date(days int) string {
	return j.now.In(j.loc).AddDate(0, 0, days).Format(time.DateOnly)
}

// auditRange is the ?from= and ?to= of the 42 days from the journey's
// clock's day. The audit log stamps events with the database's clock, which
// no test sets: the wall clock, never on a day before the journey's clock's
// (journeyAt), and within 42 days of it.
func (j *journey) auditRange() string {
	return "from=" + j.date(0) + "&to=" + j.date(roster.MaxRangeDays-1)
}

// dbNow returns the database's clock, which stamps the audit log and which
// no test sets.
func (j *journey) dbNow(t *testing.T) time.Time {
	t.Helper()
	var now time.Time
	if err := j.pool.QueryRow(context.Background(), "SELECT now()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	return now
}

// The shift types the journeys roster.
var (
	morning   = journeyShiftType{code: "ช", label: "Morning", start: "08:00", minutes: 480, colour: "#ffd700"}
	afternoon = journeyShiftType{code: "บ", label: "Afternoon", start: "12:00", minutes: 480, colour: "#ff8c00"}
	night     = journeyShiftType{code: "ด", label: "Night", start: "20:00", minutes: 720, colour: "#1e3a8a"}
)

// journeySpec is the organisation a journey starts from, beyond the root
// unit create-org made: units, one track and its shift types, staff
// imported from a staff list, their roles, and the people who sign in.
type journeySpec struct {
	units      []journeyUnit // parents before their children
	track      string
	ranks      []string // the track's, lowest first
	shiftTypes []journeyShiftType
	staff      []journeyPerson
	roles      []journeyRole
	// signIn is who the Org Admin invites and who then signs in, each in a
	// browser of the journey's, by staff ID.
	signIn map[string]*browser
	// line, if not nil, connects the organisation's LINE and links people
	// to it.
	line *journeyLINE
}

// journeyLINE is an organisation's LINE: its channels, as the Org Admin
// saves them (AC-08), and the people linked to it. Linking goes through LINE
// Login (AC-09), which internal/httpapi tests with a fake LINE; here the
// links are written straight to the database. The values are test values in
// LINE's formats; nothing calls LINE.
type journeyLINE struct {
	channelID, secret, token string
	users                    map[string]string // LINE user ID by staff ID
}

// journeyUnit is a unit to create.
type journeyUnit struct {
	name     string
	parent   string // a unit created before it; "" is the root
	boundary bool   // a trading boundary
}

// journeyShiftType is a shift type of the spec's track.
type journeyShiftType struct {
	code, label, start, colour string
	minutes                    int
}

// journeyPerson is a row of the staff list, of the spec's track.
type journeyPerson struct {
	staffID, name, rank string
	home                string // the home unit as the staff list names it, such as "Medicine / Ward 5"
}

// journeyPeople is a page of the people list, as far as the journeys read
// it (AC-73): Next, when more follow, is the cursor ?after= takes.
type journeyPeople struct {
	People []struct {
		ID      string `json:"id"`
		StaffID string `json:"staffId"`
	} `json:"people"`
	Next string `json:"next"`
}

// journeyRole is a built-in role at a unit; unit "" is the root.
type journeyRole struct {
	staffID, unit, role string
}

// setUp makes what s names as the Org Admin, through the API, in order, and
// records the IDs in j. It fails the test with what the server answered
// whenever an answer lacks what it needs, such as the root unit.
func (j *journey) setUp(t *testing.T, s journeySpec) {
	t.Helper()
	admin := j.admin
	j.rootID = j.root(t)
	for _, u := range s.units {
		parent := j.rootID
		if u.parent != "" {
			parent = j.units[u.parent]
			if parent == "" {
				t.Fatalf("unit %s: its parent %s is not created before it", u.name, u.parent)
			}
		}
		_, raw := admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": parent, "name": u.name}, http.StatusCreated)
		j.units[u.name] = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		if u.boundary {
			admin.expect(http.MethodPatch, "/api/v1/units/"+j.units[u.name], map[string]bool{"boundary": true}, http.StatusOK)
		}
	}
	if s.track != "" {
		_, raw := admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": s.track, "ranks": s.ranks}, http.StatusCreated)
		track := decodeAs[struct {
			ID    string `json:"id"`
			Ranks []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"ranks"`
		}](t, raw)
		j.trackID = track.ID
		for _, r := range track.Ranks {
			j.ranks[r.Name] = r.ID
		}
		for _, r := range s.ranks {
			if j.ranks[r] == "" {
				t.Fatalf("track = %s, want the rank %s", raw, r)
			}
		}
	}
	for _, st := range s.shiftTypes {
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": st.code, "label": st.label, "start": st.start,
			"lengthMinutes": st.minutes, "colour": st.colour, "trackId": j.trackID}, http.StatusCreated)
	}
	if len(s.staff) > 0 {
		rows := make([][]any, len(s.staff))
		for i, p := range s.staff {
			rows[i] = []any{p.staffID, p.name, s.track, p.rank, p.home}
		}
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": xlsxOf(t, rows...)}, http.StatusOK)
		// Every page of the list, by staff ID (AC-73).
		var pages [][]byte
		for path := "/api/v1/people?limit=100"; path != ""; {
			_, raw := admin.expect(http.MethodGet, path, nil, http.StatusOK)
			pages = append(pages, raw)
			page := decodeAs[journeyPeople](t, raw)
			for _, p := range page.People {
				j.people[p.StaffID] = p.ID
			}
			path = ""
			if page.Next != "" {
				path = "/api/v1/people?limit=100&after=" + url.QueryEscape(page.Next)
			}
		}
		for _, p := range s.staff {
			if j.people[p.staffID] == "" {
				t.Fatalf("people = %s, want %s imported", bytes.Join(pages, []byte(", ")), p.staffID)
			}
		}
	}
	for _, r := range s.roles {
		unit := j.rootID
		if r.unit != "" {
			unit = j.units[r.unit]
		}
		if j.people[r.staffID] == "" || unit == "" {
			t.Fatalf("role %s of %s at %q: the person or the unit is not in the spec", r.role, r.staffID, r.unit)
		}
		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": j.people[r.staffID], "unitId": unit,
			"role": map[string]string{"builtin": r.role}}, http.StatusCreated)
	}
	for _, staffID := range slices.Sorted(maps.Keys(s.signIn)) {
		_, raw := admin.expect(http.MethodPost, "/api/v1/people/"+j.people[staffID]+"/invite", nil, http.StatusCreated)
		j.signIn(s.signIn[staffID], staffID, decodeAs[struct {
			Code string `json:"code"`
		}](t, raw).Code)
	}
	if l := s.line; l != nil {
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": l.channelID,
			"loginChannelSecret": l.secret, "messagingAccessToken": l.token}, http.StatusOK)
		testdb.InOrg(t, j.pool, j.orgID, func(tx pgx.Tx) error {
			for _, staffID := range slices.Sorted(maps.Keys(l.users)) {
				if _, err := line.Link(context.Background(), tx, j.people[staffID], l.users[staffID], j.now, j.now); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// root returns the root unit's ID, from the units the Org Admin lists. It
// fails the test, with the list, if no unit in it is the root.
func (j *journey) root(t *testing.T) string {
	t.Helper()
	_, raw := j.admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
	for _, u := range decodeAs[[]struct {
		ID       string `json:"id"`
		ParentID string `json:"parentId"`
	}](t, raw) {
		if u.ParentID == "" {
			return u.ID
		}
	}
	t.Fatalf("units = %s, want the root unit", raw)
	return ""
}
```

Change `src/server/cmd/vein-api/journey_test.go` (AC-09). The browser
keeps reading `__Host-vein_session` (VEIN-144), and Plan 2's AC-70
subtest becomes a `j.step` of the same name and body, after the code
sign-in:

```diff
diff --git a/src/server/cmd/vein-api/journey_test.go b/src/server/cmd/vein-api/journey_test.go
index bfe0e31..62bc5d7 100644
--- a/src/server/cmd/vein-api/journey_test.go
+++ b/src/server/cmd/vein-api/journey_test.go
@@ -2,19 +2,15 @@ package main
 
 import (
 	"bytes"
-	"context"
 	"encoding/json"
 	"io"
 	"net/http"
 	"net/url"
 	"os"
 	"path/filepath"
-	"regexp"
 	"strings"
 	"testing"
 	"time"
-
-	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // browser is a client for one organisation's host that sends what a
@@ -110,34 +106,20 @@ func writeExport(t *testing.T) string {
 // stand-in for src/web/out; Vitest checks the screens, and internal/httpapi
 // the LINE callback with a fake LINE.
 func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "jrn-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL":        pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":         "vein.example",
-		"VEIN_ADDR":                "127.0.0.1:0",
+	signInJourney(t, journeyAt(t))
+}
+
+// signInJourney is TestAC09AnInvitedPersonSignsInToTheApp's journey, on a
+// clock at now. The Org Admin stays signed out: signing in is the journey.
+func signInJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Journey Hospital", prefix: "jrn", signedOut: true, env: map[string]string{
 		"VEIN_LINE_CHANNEL_ID":     "1660000000",
 		"VEIN_LINE_CHANNEL_SECRET": "journey-secret",
 		"VEIN_WEB_DIR":             writeExport(t),
-	}
-	if err := createOrg(ctx, []string{"-name", "Journey Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if m == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{
-		Timeout: waitLimit, Transport: &http.Transport{},
-		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
-	}}
-	t.Cleanup(b.client.CloseIdleConnections)
+	}})
+	b := j.admin
 
-	t.Run("AC-09/the subdomain serves each screen's page, under the security headers", func(t *testing.T) {
+	j.step("AC-09/the subdomain serves each screen's page, under the security headers", func(t *testing.T) {
 		for path, page := range map[string]string{
 			"/": "index", "/first-sign-in": "first-sign-in", "/set-password": "set-password",
 			"/link-line?result=linked": "link-line", "/sign-in": "sign-in",
@@ -163,8 +145,8 @@ func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
 		PasswordSet bool `json:"passwordSet"`
 		LineLinked  bool `json:"lineLinked"`
 	}
-	t.Run("AC-09/the invited person signs in with staff ID and code, and has no password yet", func(t *testing.T) {
-		_, raw := b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": strings.ToLower(m[1])}, http.StatusOK)
+	j.step("AC-09/the invited person signs in with staff ID and code, and has no password yet", func(t *testing.T) {
+		_, raw := b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": strings.ToLower(j.code)}, http.StatusOK)
 		if err := json.Unmarshal(raw, &s); err != nil || s.PasswordSet {
 			t.Fatalf("session = %s, want no password set", raw)
 		}
@@ -172,21 +154,21 @@ func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
 			t.Fatalf("cookie = %+v, want a host-only Secure HttpOnly session cookie", b.cookie)
 		}
 	})
-	t.Run("AC-70/off localhost, vein-api names the session cookie __Host-vein_session, on / and host-only", func(t *testing.T) {
+	j.step("AC-70/off localhost, vein-api names the session cookie __Host-vein_session, on / and host-only", func(t *testing.T) {
 		if b.cookie == nil || b.cookie.Name != "__Host-vein_session" || b.cookie.Path != "/" || b.cookie.Domain != "" || !b.cookie.Secure {
 			t.Errorf("cookie = %+v, want __Host-vein_session, Secure, on / with no Domain", b.cookie)
 		}
 	})
-	t.Run("AC-09/until they set a password, member routes refuse them", func(t *testing.T) {
+	j.step("AC-09/until they set a password, member routes refuse them", func(t *testing.T) {
 		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusForbidden)
 	})
-	t.Run("AC-09/then they set a password, and are asked to link LINE", func(t *testing.T) {
+	j.step("AC-09/then they set a password, and are asked to link LINE", func(t *testing.T) {
 		_, raw := b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
 		if err := json.Unmarshal(raw, &s); err != nil || !s.PasswordSet || s.LineLinked {
 			t.Fatalf("session = %s, want a password set and LINE not linked, so the app asks", raw)
 		}
 	})
-	t.Run("AC-09/linking LINE needs explicit consent, then goes to LINE's consent screen", func(t *testing.T) {
+	j.step("AC-09/linking LINE needs explicit consent, then goes to LINE's consent screen", func(t *testing.T) {
 		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": false}, http.StatusUnprocessableEntity)
 		_, raw := b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK)
 		var body struct {
@@ -204,7 +186,7 @@ func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
 			t.Error("the authorize URL carries the channel secret")
 		}
 	})
-	t.Run("AC-09/another site cannot start a link for them", func(t *testing.T) {
+	j.step("AC-09/another site cannot start a link for them", func(t *testing.T) {
 		req, err := http.NewRequest(http.MethodPost, "http://"+b.addr+"/api/v1/line/link", strings.NewReader(`{"consent":true}`))
 		if err != nil {
 			t.Fatal(err)
@@ -217,12 +199,12 @@ func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
 			t.Errorf("cross-site POST /api/v1/line/link = %d %s, want 403 bad_origin", a.status, a.body)
 		}
 	})
-	t.Run("AC-09/after signing out, they sign in with the password", func(t *testing.T) {
+	j.step("AC-09/after signing out, they sign in with the password", func(t *testing.T) {
 		b.expect(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
 		b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusUnauthorized)
 		b.expect(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "A0001", "password": "correct horse 1"}, http.StatusOK)
 	})
-	t.Run("AC-09/LINE sending back a browser with no session lands on the app's LINE page", func(t *testing.T) {
+	j.step("AC-09/LINE sending back a browser with no session lands on the app's LINE page", func(t *testing.T) {
 		b.cookie = nil
 		resp, _ := b.expect(http.MethodGet, "/api/v1/line/callback?state=x&code=y", nil, http.StatusSeeOther)
 		to := resp.Header.Get("Location")
```

Change `src/server/cmd/vein-api/setup_journey_test.go` (AC-07). Its tree
step is what it proves, so it keeps building the tree itself; only the
root comes from `j.root`:

```diff
diff --git a/src/server/cmd/vein-api/setup_journey_test.go b/src/server/cmd/vein-api/setup_journey_test.go
index ce8e90c..7cf5cd2 100644
--- a/src/server/cmd/vein-api/setup_journey_test.go
+++ b/src/server/cmd/vein-api/setup_journey_test.go
@@ -2,17 +2,13 @@ package main
 
 import (
 	"bytes"
-	"context"
 	"encoding/json"
 	"fmt"
 	"net/http"
-	"regexp"
 	"testing"
 	"time"
 
 	"github.com/xuri/excelize/v2"
-
-	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // decodeAs decodes raw into a T, failing the test if it cannot.
@@ -69,41 +65,15 @@ func (s setupState) done() map[string]bool {
 // never run them filtered with -run. The sequence stops at the first that
 // fails, which reports the failure itself.
 func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "set-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "Setup Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if m == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-	t.Cleanup(b.client.CloseIdleConnections)
-	b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "a0001", "code": m[1]}, http.StatusOK)
-	b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	// step runs one subtest of the sequence, pointing b at its t, unless an
-	// earlier one failed.
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			b.t = t
-			f(t)
-		})
-	}
+	setupChecklistJourney(t, journeyAt(t))
+}
+
+// setupChecklistJourney is TestAC07AnOrgAdminCompletesTheSetupChecklist's
+// journey, on a clock at now. Its organisation is the one create-org makes,
+// and nothing more: setting it up is the journey.
+func setupChecklistJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Setup Hospital", prefix: "set"})
+	b, step := j.admin, j.step
 	mark := func(t *testing.T, step string) {
 		t.Helper()
 		_, raw := b.expect(http.MethodPut, "/api/v1/setup/steps/"+step, map[string]bool{"done": true}, http.StatusOK)
@@ -135,13 +105,7 @@ func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
 	}
 	var medicine, ward unit
 	step("AC-01/AC-02/the tree: units at any depth, one a trading boundary", func(t *testing.T) {
-		_, raw := b.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		units := decodeAs[[]unit](t, raw)
-		if len(units) == 0 {
-			t.Fatalf("units = %s, want the root", raw)
-		}
-		root := units[0]
-		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Medicine"}, http.StatusCreated)
+		_, raw := b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": j.root(t), "name": "Medicine"}, http.StatusCreated)
 		medicine = decodeAs[unit](t, raw)
 		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
 		ward = decodeAs[unit](t, raw)
```

Change `src/server/cmd/vein-api/roster_journey_test.go` (AC-14):

```diff
diff --git a/src/server/cmd/vein-api/roster_journey_test.go b/src/server/cmd/vein-api/roster_journey_test.go
index 964c59c..22a1a1f 100644
--- a/src/server/cmd/vein-api/roster_journey_test.go
+++ b/src/server/cmd/vein-api/roster_journey_test.go
@@ -5,7 +5,6 @@ import (
 	"context"
 	"fmt"
 	"net/http"
-	"regexp"
 	"strings"
 	"testing"
 	"time"
@@ -94,96 +93,29 @@ type journeyRoster struct {
 // never run them filtered with -run. The sequence stops at the first that
 // fails, which reports the failure itself.
 func TestAC14ARosterManagerImportsEditsAndPublishesAMonth(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "ros-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "Roster Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee := newBrowser(), newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	// A new organisation's zone is Asia/Bangkok; the month is the one after
-	// now there, so no date is fixed.
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	month := roster.MonthAt(time.Now(), loc).Next()
-	// step runs one subtest of the sequence, pointing every browser at its
-	// t, unless an earlier one failed.
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			admin.t, rosa.t, malee.t = t, t, t
-			f(t)
-		})
-	}
+	rosterJourney(t, journeyAt(t))
+}
+
+// rosterJourney is TestAC14ARosterManagerImportsEditsAndPublishesAMonth's
+// journey, on a clock at now.
+func rosterJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Roster Hospital", prefix: "ros"})
+	ctx, pool, slug, month, step := context.Background(), j.pool, j.slug, j.month, j.step
+	rosa, malee := j.browser(), j.browser()
 
 	var wardID, rosterPath string
-	people := map[string]string{}
+	people := j.people
 	step("AC-01/AC-05/the Org Admin sets up a ward, its shift types and its staff", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		root := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)[0]
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}}, track: "Nursing", ranks: []string{"PN", "RN"},
+			shiftTypes: []journeyShiftType{morning, night},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"},
+				{"R001", "Rosa", "RN", "Ward 5"}},
+			roles:  []journeyRole{{"R001", "Ward 5", "roster_manager"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee},
+		})
+		wardID = j.units["Ward 5"]
 		rosterPath = "/api/v1/units/" + wardID + "/rosters/" + month.String()
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		for _, st := range []map[string]any{
-			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
-			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
-		}
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
-			"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
 	})
 
 	// Suda's staff ID is in another case: staff IDs match ignoring it.
```

Change `src/server/cmd/vein-api/listing_journey_test.go` (AC-18):

```diff
diff --git a/src/server/cmd/vein-api/listing_journey_test.go b/src/server/cmd/vein-api/listing_journey_test.go
index 71d4834..3ade519 100644
--- a/src/server/cmd/vein-api/listing_journey_test.go
+++ b/src/server/cmd/vein-api/listing_journey_test.go
@@ -1,15 +1,9 @@
 package main
 
 import (
-	"bytes"
-	"context"
 	"net/http"
-	"regexp"
 	"testing"
 	"time"
-
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
-	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // journeyVein is a shift as the listing views give it, as far as the
@@ -57,55 +51,15 @@ type journeyNotices struct {
 // never run them filtered with -run. The sequence stops at the first that
 // fails, which reports the failure itself.
 func TestAC18AStaffMemberBrowsesTheirPublishedShifts(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "lst-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "Listing Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	// The month after now in Bangkok, the new organisation's zone, so no
-	// date is fixed.
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	month := roster.MonthAt(time.Now(), loc).Next()
-	// step runs one subtest of the sequence, pointing every browser at its
-	// t, unless an earlier one failed.
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			admin.t, rosa.t, malee.t, suda.t = t, t, t, t
-			f(t)
-		})
-	}
+	listingJourney(t, journeyAt(t))
+}
+
+// listingJourney is TestAC18AStaffMemberBrowsesTheirPublishedShifts's
+// journey, on a clock at now.
+func listingJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Listing Hospital", prefix: "lst"})
+	month, step, admin := j.month, j.step, j.admin
+	rosa, malee, suda := j.browser(), j.browser(), j.browser()
 	session := func(b *browser) map[string]any {
 		_, raw := b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
 		return decodeAs[map[string]any](b.t, raw)
@@ -113,45 +67,18 @@ func TestAC18AStaffMemberBrowsesTheirPublishedShifts(t *testing.T) {
 	week := "/api/v1/my-shifts?from=" + month.Date(1) + "&to=" + month.Date(7)
 
 	var wardID, rosterPath string
-	people := map[string]string{}
+	people := j.people
 	step("AC-01/AC-05/the Org Admin sets up a ward, its shift types and its staff", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		root := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)[0]
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}}, track: "Nursing", ranks: []string{"PN", "RN"},
+			shiftTypes: []journeyShiftType{morning, night},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"},
+				{"R001", "Rosa", "RN", "Ward 5"}},
+			roles:  []journeyRole{{"R001", "Ward 5", "roster_manager"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee, "N002": suda},
+		})
+		wardID = j.units["Ward 5"]
 		rosterPath = "/api/v1/units/" + wardID + "/rosters/" + month.String()
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		for _, st := range []map[string]any{
-			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
-			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
-		}
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
-			"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
 	})
 
 	step("AC-10/the session says LINE cannot be linked until the hospital connects it", func(t *testing.T) {
```

Change `src/server/cmd/vein-api/trade_journey_test.go` (AC-36). Its
`journeyPeople` moves to `journey_setup_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/trade_journey_test.go b/src/server/cmd/vein-api/trade_journey_test.go
index b5f56f0..63c12c7 100644
--- a/src/server/cmd/vein-api/trade_journey_test.go
+++ b/src/server/cmd/vein-api/trade_journey_test.go
@@ -1,16 +1,10 @@
 package main
 
 import (
-	"bytes"
-	"context"
 	"net/http"
-	"regexp"
 	"slices"
 	"testing"
 	"time"
-
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
-	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // journeyReport is one check's results, as far as the journey reads them.
@@ -87,15 +81,6 @@ func (h journeyHistory) actions() []string {
 	return out
 }
 
-// journeyPeople is the first page of the people list, as far as the
-// journeys read it: their few people fit on it (AC-73).
-type journeyPeople struct {
-	People []struct {
-		ID      string `json:"id"`
-		StaffID string `json:"staffId"`
-	} `json:"people"`
-}
-
 // journeyApprovals is the approvals queue, as far as the journey reads it.
 type journeyApprovals struct {
 	Approvals []struct {
@@ -122,55 +107,18 @@ type journeyApprovals struct {
 // fails, which reports the failure itself, and logs each step it skips. A
 // step that needs an ID an earlier step carries fails at once if it is empty.
 func TestAC36ANurseTradesAShiftEndToEnd(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "trd-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "Trading Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee, nok, suda, ploy := newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	// The month after now in Bangkok: its 10th is at least 10 days away. The
-	// setup step reads the org's trade cutoff and checks it is clear of the
-	// morning, and the roster step checks the org's zone is Bangkok.
-	month := roster.MonthAt(time.Now(), loc).Next()
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			t.Logf("skipping %q: an earlier step failed", name)
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			admin.t, rosa.t, malee.t, nok.t, suda.t, ploy.t = t, t, t, t, t, t
-			f(t)
-		})
-	}
+	tradeJourney(t, journeyAt(t))
+}
+
+// tradeJourney is TestAC36ANurseTradesAShiftEndToEnd's journey, on a clock
+// at now. The month is the one after now in Bangkok: its 10th is at least 10
+// days away. The setup step reads the org's trade cutoff and checks it is
+// clear of the morning, and the roster step checks the org's zone is
+// Bangkok.
+func tradeJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Trading Hospital", prefix: "trd"})
+	loc, month, step, admin := j.loc, j.month, j.step, j.admin
+	rosa, malee, nok, suda, ploy := j.browser(), j.browser(), j.browser(), j.browser(), j.browser()
 	openForMonth := "/api/v1/open-shifts?from=" + month.Date(1) + "&to=" + month.Date(month.Days())
 	openOf := func(b *browser) journeyOpen {
 		_, raw := b.expect(http.MethodGet, openForMonth, nil, http.StatusOK)
@@ -192,85 +140,33 @@ func TestAC36ANurseTradesAShiftEndToEnd(t *testing.T) {
 		}
 		return kinds
 	}
-	// need fails the step at once if an ID an earlier step carries is
-	// empty, as it is when that step was filtered out with -run.
-	need := func(t *testing.T, ids ...string) {
-		t.Helper()
-		for i := 0; i+1 < len(ids); i += 2 {
-			if ids[i+1] == "" {
-				t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
-			}
-		}
-	}
 
 	var wardID, shiftID, listingID, requestID string
-	people := map[string]string{}
+	people := j.people
 	step("AC-05/the Org Admin sets up a ward, a ward beyond its boundary, their staff and roles", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		units := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)
-		if len(units) == 0 {
-			t.Fatalf("units = %s, want the root unit", raw)
-		}
-		root := units[0]
+		// Ward 9 is a trading boundary of its own: Ward 5 is beyond its
+		// staff's reach (AC-22 check 1).
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}, {name: "Ward 9", boundary: true}}, track: "Nursing", ranks: []string{"PN", "RN"},
+			shiftTypes: []journeyShiftType{morning},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"}, {"N003", "Nok", "RN", "Ward 5"},
+				{"R001", "Rosa", "RN", "Ward 5"}, {"N004", "Ploy", "RN", "Ward 9"}},
+			roles: []journeyRole{{"R001", "Ward 5", "roster_manager"}, {"R001", "Ward 5", "approver"}, {"N001", "Ward 5", "staff"},
+				{"N002", "Ward 5", "staff"}, {"N003", "Ward 5", "staff"}, {"N004", "Ward 9", "staff"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee, "N002": suda, "N003": nok, "N004": ploy},
+		})
+		wardID = j.units["Ward 5"]
 		// The morning on the 10th starts at 08:00 Bangkok time; it must be
 		// clear of the org's trade cutoff for the trade to be possible.
-		_, raw = admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
+		_, raw := admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
 		cutoff := decodeAs[struct {
 			TradeCutoffHours int `json:"tradeCutoffHours"`
 		}](t, raw).TradeCutoffHours
 		starts := time.Date(month.Year, month.Month, 10, 8, 0, 0, 0, loc)
-		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !time.Now().Add(time.Hour).Before(closes) {
+		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !now.Add(time.Hour).Before(closes) {
 			t.Fatalf("trade cutoff = %d hours: the morning of %s closes to trades at %s, too soon for the journey",
 				cutoff, month.Date(10), closes)
 		}
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		// Ward 9 is a trading boundary of its own: Ward 5 is beyond its
-		// staff's reach (AC-22 check 1).
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 9"}, http.StatusCreated)
-		farID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		admin.expect(http.MethodPatch, "/api/v1/units/"+farID, map[string]bool{"boundary": true}, http.StatusOK)
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
-			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-			[]any{"N003", "Nok", "Nursing", "RN", "Ward 5"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"},
-			[]any{"N004", "Ploy", "Nursing", "RN", "Ward 9"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		for _, id := range []string{"N001", "N002", "N003", "N004", "R001"} {
-			if people[id] == "" {
-				t.Fatalf("people = %s, want %s imported", raw, id)
-			}
-		}
-		for _, a := range []struct{ staffID, unitID, role string }{
-			{"R001", wardID, "roster_manager"}, {"R001", wardID, "approver"}, {"N001", wardID, "staff"},
-			{"N002", wardID, "staff"}, {"N003", wardID, "staff"}, {"N004", farID, "staff"},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": a.unitID,
-				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
-		}
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}, {nok, "N003"}, {ploy, "N004"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
 	})
 
 	step("AC-14/the Roster Manager rosters Malee's morning and publishes", func(t *testing.T) {
```

Change `src/server/cmd/vein-api/notify_journey_test.go` (AC-47, AC-51,
AC-61):

```diff
diff --git a/src/server/cmd/vein-api/notify_journey_test.go b/src/server/cmd/vein-api/notify_journey_test.go
index 8936a75..ab55a80 100644
--- a/src/server/cmd/vein-api/notify_journey_test.go
+++ b/src/server/cmd/vein-api/notify_journey_test.go
@@ -4,7 +4,6 @@ import (
 	"bytes"
 	"context"
 	"net/http"
-	"regexp"
 	"slices"
 	"strings"
 	"testing"
@@ -13,12 +12,9 @@ import (
 	"github.com/jackc/pgx/v5"
 	"github.com/xuri/excelize/v2"
 
-	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
 	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
 	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
-	"github.com/ChanatpakornS/Vein/src/server/internal/org"
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
@@ -36,90 +32,41 @@ import (
 // never run them filtered with -run. The sequence stops at the first that
 // fails, and logs each step it skips.
 func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "ntf-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "Notify Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	orgID, err := org.IDBySlug(ctx, pool, slug)
-	if err != nil {
-		t.Fatal(err)
-	}
+	notifyJourney(t, journeyAt(t))
+}
+
+// notifyJourney is TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased's
+// journey, on a clock at now. The month is the one after now in Bangkok: its
+// 10th is at least 10 days away, clear of the trade cutoff and of any
+// reminder.
+func notifyJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Notify Hospital", prefix: "ntf"})
+	ctx, pool, slug, orgID, loc, month, step, admin := context.Background(), j.pool, j.slug, j.orgID, j.loc, j.month, j.step, j.admin
 	// serve's notifier is off and its push is off: the only LINE here is
 	// the messenger below. linePush is what serve builds its messenger with.
-	if v := envOf(env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
+	if v := envOf(j.env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
 		t.Fatalf("VEIN_NOTIFY_INTERVAL = %q, want 0: serve's notifier must stay off", v)
 	}
-	if m, err := linePush(envOf(env)); m != nil || err != nil {
+	if m, err := linePush(envOf(j.env)); m != nil || err != nil {
 		t.Fatalf("linePush = %T, %v; want no messenger and no error: serve must not push to LINE", m, err)
 	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee, nok := newBrowser(), newBrowser(), newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	// The month after now in Bangkok: its 10th is at least 10 days away,
-	// clear of the trade cutoff and of any reminder.
-	month := roster.MonthAt(time.Now(), loc).Next()
+	rosa, malee, nok := j.browser(), j.browser(), j.browser()
 	messenger := &linetest.Messenger{}
 	appURL := func(s string) string { return "https://" + s + ".vein.example" }
 	// round runs the notifier for this organisation alone, as serve's loop
 	// does for each organisation with work.
 	round := func(t *testing.T) notify.Pushed {
 		t.Helper()
-		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, time.Now(), []string{orgID})
+		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, now, []string{orgID})
 		if err != nil {
 			t.Fatal(err)
 		}
 		return d
 	}
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			t.Logf("skipping %q: an earlier step failed", name)
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			admin.t, rosa.t, malee.t, nok.t = t, t, t, t
-			f(t)
-		})
-	}
-	need := func(t *testing.T, ids ...string) {
-		t.Helper()
-		for i := 0; i+1 < len(ids); i += 2 {
-			if ids[i+1] == "" {
-				t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
-			}
-		}
-	}
 
 	const token = "test-channel-access-token-0002"
 	var wardID, shiftID, listingID, requestID string
-	people := map[string]string{}
+	people := j.people
 	lineOf := map[string]string{"N001": "U" + strings.Repeat("a1", 16), "N002": "U" + strings.Repeat("b2", 16)}
 	// onlyLinked fails the test unless every push so far went to Malee's or
 	// Nok's LINE, through the organisation's channel.
@@ -142,75 +89,29 @@ func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
 		return n
 	}
 	step("AC-08/the Org Admin sets up a ward, staff, roles, and connects LINE", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		units := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)
-		if len(units) == 0 {
-			t.Fatalf("units = %s, want the root unit", raw)
-		}
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}}, track: "Nursing", ranks: []string{"RN"},
+			shiftTypes: []journeyShiftType{morning},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Nok", "RN", "Ward 5"},
+				{"R001", "Rosa", "RN", "Ward 5"}},
+			roles: []journeyRole{{"R001", "Ward 5", "roster_manager"}, {"R001", "Ward 5", "approver"},
+				{"N001", "Ward 5", "staff"}, {"N002", "Ward 5", "staff"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee, "N002": nok},
+			line: &journeyLINE{channelID: "1234567890", secret: "0123456789abcdef0123456789abcdef", token: token,
+				users: lineOf},
+		})
+		wardID = j.units["Ward 5"]
 		// The morning on the 10th starts at 08:00 Bangkok time; it must be
 		// clear of the org's trade cutoff for the trades to be possible.
-		_, raw = admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
+		_, raw := admin.expect(http.MethodGet, "/api/v1/settings", nil, http.StatusOK)
 		cutoff := decodeAs[struct {
 			TradeCutoffHours int `json:"tradeCutoffHours"`
 		}](t, raw).TradeCutoffHours
 		starts := time.Date(month.Year, month.Month, 10, 8, 0, 0, 0, loc)
-		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !time.Now().Add(time.Hour).Before(closes) {
+		if closes := starts.Add(-time.Duration(cutoff) * time.Hour); !now.Add(time.Hour).Before(closes) {
 			t.Fatalf("trade cutoff = %d hours: the morning of %s closes to trades at %s, too soon for the journey",
 				cutoff, month.Date(10), closes)
 		}
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": units[0].ID, "name": "Ward 5"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
-			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Nok", "Nursing", "RN", "Ward 5"},
-			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		for _, id := range []string{"N001", "N002", "R001"} {
-			if people[id] == "" {
-				t.Fatalf("people = %s, want %s imported", raw, id)
-			}
-		}
-		for _, a := range []struct{ staffID, role string }{
-			{"R001", "roster_manager"}, {"R001", "approver"}, {"N001", "staff"}, {"N002", "staff"},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": wardID,
-				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
-		}
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}, {nok, "N002"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
-		// Test values, in LINE's formats; nothing here calls LINE.
-		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567890",
-			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": token},
-			http.StatusOK)
-		// Linking LINE goes through LINE Login (AC-09), which internal/httpapi
-		// tests with a fake LINE; here Malee and Nok are linked directly.
-		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
-			for _, staffID := range []string{"N001", "N002"} {
-				if _, err := line.Link(ctx, tx, people[staffID], lineOf[staffID], time.Now(), time.Now()); err != nil {
-					return err
-				}
-			}
-			return nil
-		})
 	})
 
 	step("AC-47/a published roster reaches Malee and Nok in LINE, leading to the roster", func(t *testing.T) {
@@ -310,7 +211,7 @@ func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
 	})
 
 	step("AC-50/the approver reads the trade in the audit log; staff may not", func(t *testing.T) {
-		_, raw := rosa.expect(http.MethodGet, "/api/v1/audit-events?action=listing", nil, http.StatusOK)
+		_, raw := rosa.expect(http.MethodGet, "/api/v1/audit-events?action=listing&"+j.auditRange(), nil, http.StatusOK)
 		var actions []string
 		for _, e := range decodeAs[struct {
 			Events []struct {
@@ -396,7 +297,7 @@ func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
 			strings.Contains(string(raw), "Family") {
 			t.Errorf("Malee's data after erasure = %s, want her name but in the audit log, her LINE and reason gone", raw)
 		}
-		_, raw = admin.expect(http.MethodGet, "/api/v1/audit-events?action=listing.released", nil, http.StatusOK)
+		_, raw = admin.expect(http.MethodGet, "/api/v1/audit-events?action=listing.released&"+j.auditRange(), nil, http.StatusOK)
 		released := 0
 		for _, e := range decodeAs[struct {
 			Events []struct {
```

- [ ] **Step 4: Run them to see them pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 -run 'TestAC09AnInvited|TestAC07AnOrgAdmin|TestAC14ARoster|TestAC18AStaff|TestAC36ANurse|TestAC47AC51AC61|TestAC77|QA' ./cmd/vein-api/`

Expected: no file listed, then `ok`: the six journeys, the AC-77 test,
and the four QA journeys, unchanged until Task 6.

- [ ] **Step 5: Commit**

```bash
git add src/server/cmd/vein-api
git commit -m "VEIN-NNN test(api): share one set-up across the journeys"
```

---

### Task 6: Move the QA journeys onto the shared set-up (AC-77, AC-78)

The four QA journeys get their set-up from the helper too, and a guard
keeps every journey file free of set-up of its own (D11, D19).

- Each QA journey's test is one line, as in Task 5. The listing QA
  journey's second organisation is `j.otherOrg`; it checks the shift
  history's stamps against `j.dbNow`. The notify QA journey reads the
  audit log with `j.auditRange()`, checks the approval's time against
  `j.dbNow`, and still checks, now on `j.env`, that serve's notifier is off
  and pushes nothing.
- **`TestAC77NoJourneyFileKeepsSetUpOfItsOwn`** parses every
  `*journey*_test.go` file but `journey_setup_test.go` and
  `journeys_test.go`.

**Files:**
- Modify: `src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go`, `listing_journey_qa_acceptance_test.go`, `trade_journey_qa_acceptance_test.go`, `notify_journey_qa_test.go`
- Test: `src/server/cmd/vein-api/journeys_test.go`

- [ ] **Step 1: Write the failing test**

Change `src/server/cmd/vein-api/journeys_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/journeys_test.go b/src/server/cmd/vein-api/journeys_test.go
index c7d9037..eedc8c0 100644
--- a/src/server/cmd/vein-api/journeys_test.go
+++ b/src/server/cmd/vein-api/journeys_test.go
@@ -1,11 +1,15 @@
 package main
 
 import (
+	"go/ast"
+	"go/parser"
+	"go/token"
 	"io"
 	"net/http"
 	"net/http/httptest"
 	"os"
 	"os/exec"
+	"path/filepath"
 	"strings"
 	"testing"
 )
@@ -51,3 +55,66 @@ func TestAC77ASetUpThatFindsNoUnitFailsWithAMessage(t *testing.T) {
 		t.Errorf("the journey failed without saying the units were listed empty:\n%s", out)
 	}
 }
+
+// journeyFiles parses this package's journey files, but for the shared
+// set-up and this one.
+func journeyFiles(t *testing.T) (*token.FileSet, map[string]*ast.File) {
+	t.Helper()
+	names, err := filepath.Glob("*journey*_test.go")
+	if err != nil {
+		t.Fatal(err)
+	}
+	fset := token.NewFileSet()
+	files := map[string]*ast.File{}
+	for _, name := range names {
+		if name == "journey_setup_test.go" || name == "journeys_test.go" {
+			continue
+		}
+		f, err := parser.ParseFile(fset, name, nil, 0)
+		if err != nil {
+			t.Fatal(err)
+		}
+		files[name] = f
+	}
+	if len(files) < 10 {
+		t.Fatalf("premise: %d journey files, want at least the ten M1 left", len(files))
+	}
+	return fset, files
+}
+
+// uses returns where n names each function or package member it names: a
+// bare name, such as "createOrg", or a package's, such as "time.Now". A
+// method or field, such as j.createOrg, is named by its receiver's name.
+func uses(fset *token.FileSet, n ast.Node) map[string][]token.Position {
+	at := map[string][]token.Position{}
+	var walk func(ast.Node) bool
+	walk = func(n ast.Node) bool {
+		switch n := n.(type) {
+		case *ast.SelectorExpr:
+			if x, ok := n.X.(*ast.Ident); ok {
+				at[x.Name+"."+n.Sel.Name] = append(at[x.Name+"."+n.Sel.Name], fset.Position(n.Pos()))
+			}
+			ast.Inspect(n.X, walk)
+			return false
+		case *ast.Ident:
+			at[n.Name] = append(at[n.Name], fset.Position(n.Pos()))
+		}
+		return true
+	}
+	ast.Inspect(n, walk)
+	return at
+}
+
+// No journey file creates an organisation, starts a server or opens the
+// test database itself: newJourney does, for every journey.
+func TestAC77NoJourneyFileKeepsSetUpOfItsOwn(t *testing.T) {
+	fset, files := journeyFiles(t)
+	for _, f := range files {
+		used := uses(fset, f)
+		for _, own := range []string{"createOrg", "startServe", "startServeAt", "serve", "serveAt", "testdb.New", "testdb.Admin"} {
+			for _, at := range used[own] {
+				t.Errorf("%s: uses %s; a journey gets its organisation, server and database from newJourney", at, own)
+			}
+		}
+	}
+}
```

- [ ] **Step 2: Run it to see it fail**

Run: `go test -count=1 -run TestAC77NoJourneyFileKeepsSetUpOfItsOwn ./cmd/vein-api/`

Expected: it fails with three lines for each QA file, in any order, such
as:

```text
--- FAIL: TestAC77NoJourneyFileKeepsSetUpOfItsOwn (0.02s)
    journeys_test.go:116: listing_journey_qa_acceptance_test.go:76:13: uses createOrg; a journey gets its organisation, server and database from newJourney
    journeys_test.go:116: listing_journey_qa_acceptance_test.go:91:16: uses startServe; a journey gets its organisation, server and database from newJourney
    journeys_test.go:116: listing_journey_qa_acceptance_test.go:64:10: uses testdb.New; a journey gets its organisation, server and database from newJourney
    journeys_test.go:116: roster_journey_qa_acceptance_test.go:69:12: uses createOrg; a journey gets its organisation, server and database from newJourney
    …
```

- [ ] **Step 3: Implement**

Change `src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
index 6802906..72eb919 100644
--- a/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
@@ -1,17 +1,13 @@
 package main
 
 import (
-	"bytes"
 	"context"
 	"net/http"
-	"regexp"
 	"testing"
 	"time"
 
 	"github.com/jackc/pgx/v5"
 
-	"github.com/ChanatpakornS/Vein/src/server/internal/org"
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
@@ -57,98 +53,30 @@ type qaRoster struct {
 // is Plan 8: the trade is written straight to the test database, as the
 // main journey does.
 func TestAC13AC15AC16QARosterJourneyBoundaries(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "rqa-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "QA Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa := newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	month := roster.MonthAt(time.Now(), loc).Next()
-	orgID, err := org.IDBySlug(ctx, pool, slug)
-	if err != nil {
-		t.Fatal(err)
-	}
+	rosterBoundariesJourney(t, journeyAt(t))
+}
+
+// rosterBoundariesJourney is TestAC13AC15AC16QARosterJourneyBoundaries's
+// journey, on a clock at now.
+func rosterBoundariesJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "QA Hospital", prefix: "rqa"})
+	ctx, pool, orgID, month := context.Background(), j.pool, j.orgID, j.month
+	rosa := j.browser()
 
 	// Setup: Ward 5 and Ward 6, a Nursing track of PN and RN, three shift
 	// types of which the afternoon overlaps the morning, Malee (RN) and
 	// Suda (PN) of Ward 5, Wan (RN) of Ward 6, and Rosa (RN) the Roster
 	// Manager of Ward 5.
-	_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-	root := decodeAs[[]struct {
-		ID string `json:"id"`
-	}](t, raw)[0]
-	_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
-	wardID := decodeAs[struct {
-		ID string `json:"id"`
-	}](t, raw).ID
-	admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 6"}, http.StatusCreated)
+	j.setUp(t, journeySpec{
+		units: []journeyUnit{{name: "Ward 5"}, {name: "Ward 6"}}, track: "Nursing", ranks: []string{"PN", "RN"},
+		shiftTypes: []journeyShiftType{morning, afternoon, night},
+		staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"},
+			{"R001", "Rosa", "RN", "Ward 5"}, {"W001", "Wan", "RN", "Ward 6"}},
+		roles:  []journeyRole{{"R001", "Ward 5", "roster_manager"}},
+		signIn: map[string]*browser{"R001": rosa},
+	})
+	wardID, people, rank := j.units["Ward 5"], j.people, j.ranks
 	rosterPath := "/api/v1/units/" + wardID + "/rosters/" + month.String()
-	_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-	nursing := decodeAs[struct {
-		ID    string `json:"id"`
-		Ranks []struct {
-			ID   string `json:"id"`
-			Name string `json:"name"`
-		} `json:"ranks"`
-	}](t, raw)
-	rank := map[string]string{}
-	for _, r := range nursing.Ranks {
-		rank[r.Name] = r.ID
-	}
-	if rank["PN"] == "" || rank["RN"] == "" {
-		t.Fatalf("track = %s, want ranks PN and RN", raw)
-	}
-	for _, st := range []map[string]any{
-		{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": nursing.ID},
-		{"code": "บ", "label": "Afternoon", "start": "12:00", "lengthMinutes": 480, "colour": "#ff8c00", "trackId": nursing.ID},
-		{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": nursing.ID},
-	} {
-		admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
-	}
-	staff := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-		[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"}, []any{"W001", "Wan", "Nursing", "RN", "Ward 6"})
-	admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": staff}, http.StatusOK)
-	_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-	people := map[string]string{}
-	for _, p := range decodeAs[journeyPeople](t, raw).People {
-		people[p.StaffID] = p.ID
-	}
-	if len(people) < 4 {
-		t.Fatalf("people = %s, want Malee, Suda, Rosa and Wan", raw)
-	}
-	admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
-		"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
-	_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people["R001"]+"/invite", nil, http.StatusCreated)
-	signIn(rosa, "R001", decodeAs[struct {
-		Code string `json:"code"`
-	}](t, raw).Code)
 
 	// trackOf returns the track the database stored for shift id.
 	trackOf := func(t *testing.T, id string) string {
@@ -226,8 +154,8 @@ func TestAC13AC15AC16QARosterJourneyBoundaries(t *testing.T) {
 			if s.MinRankID != want {
 				t.Errorf("shift %+v: minRankId = %q, want the holder's rank %q", s, s.MinRankID, want)
 			}
-			if got := trackOf(t, s.ID); got != nursing.ID {
-				t.Errorf("shift %s: track = %q, want the type's %q", s.ID, got, nursing.ID)
+			if got := trackOf(t, s.ID); got != j.trackID {
+				t.Errorf("shift %s: track = %q, want the type's %q", s.ID, got, j.trackID)
 			}
 		}
 	})
@@ -245,8 +173,8 @@ func TestAC13AC15AC16QARosterJourneyBoundaries(t *testing.T) {
 		if s.MinRankID != rank["PN"] {
 			t.Errorf("Suda's shift = %s, want her rank PN as its minimum", raw)
 		}
-		if got := trackOf(t, s.ID); got != nursing.ID {
-			t.Errorf("Suda's shift track = %q, want %q", got, nursing.ID)
+		if got := trackOf(t, s.ID); got != j.trackID {
+			t.Errorf("Suda's shift track = %q, want %q", got, j.trackID)
 		}
 		sudaMorning5 = s.ID
 		_, raw = rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(6), "shiftTypeId": mornings,
```

Change `src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
index 0e4db99..3a82b51 100644
--- a/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
@@ -1,18 +1,14 @@
 package main
 
 import (
-	"bytes"
 	"context"
 	"net/http"
-	"regexp"
 	"strings"
 	"testing"
 	"time"
 
 	"github.com/jackc/pgx/v5"
 
-	"github.com/ChanatpakornS/Vein/src/server/internal/org"
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
@@ -61,130 +57,34 @@ type qaVeinDetail struct {
 // Trading is Plan 8: the trade and the vacancy are written straight to the
 // test database, as the roster QA journey does.
 func TestAC18AC19AC20AC21QAListingJourneyBoundaries(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "lqa-" + randomHexString(t, 5)
-	otherSlug := "lqb-" + randomHexString(t, 5)
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	codeRE := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`)
-	newOrg := func(name, slug string) string {
-		var out bytes.Buffer
-		if err := createOrg(ctx, []string{"-name", name, "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-			envOf(env), &out, time.Now()); err != nil {
-			t.Fatalf("create-org %s: %v", slug, err)
-		}
-		code := codeRE.FindStringSubmatch(out.String())
-		if code == nil {
-			t.Fatalf("create-org printed %q, want a one-time code", out.String())
-		}
-		return code[1]
-	}
-	code, otherCode := newOrg("Listing QA Hospital", slug), newOrg("Other Hospital", otherSlug)
-	orgID, err := org.IDBySlug(ctx, pool, slug)
-	if err != nil {
-		t.Fatal(err)
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func(slug string) *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee, suda, wan := newBrowser(slug), newBrowser(slug), newBrowser(slug), newBrowser(slug), newBrowser(slug)
-	otherAdmin := newBrowser(otherSlug)
-	all := []*browser{admin, rosa, malee, suda, wan, otherAdmin}
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code)
-	signIn(otherAdmin, "A0001", otherCode)
-
-	// Today in Bangkok, the organisation's zone, and the days after it.
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	now := time.Now().In(loc)
-	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, loc)
-	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
+	listingBoundariesJourney(t, journeyAt(t))
+}
 
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			for _, b := range all {
-				b.t = t
-			}
-			f(t)
-		})
-	}
+// listingBoundariesJourney is TestAC18AC19AC20AC21QAListingJourneyBoundaries's
+// journey, on a clock at now. Its days are counted from today, the clock's
+// day in Bangkok, the organisation's zone.
+func listingBoundariesJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "Listing QA Hospital", prefix: "lqa"})
+	ctx, pool, orgID, day, step := context.Background(), j.pool, j.orgID, j.date, j.step
+	rosa, malee, suda, wan := j.browser(), j.browser(), j.browser(), j.browser()
+	otherAdmin := j.otherOrg(t, "Other Hospital", "lqb")
+	// The run's events are stamped from here on, by the database's clock.
+	stamped := j.dbNow(t)
 
 	var ward5, ward6, trackID, rnID string
-	people := map[string]string{}
+	people := j.people
 	types := map[string]string{}
 	shift := map[string]string{}
 	step("setup/two wards, their staff and a Roster Manager; shifts from today on, published", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		root := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)[0]
-		for name, id := range map[string]*string{"Ward 5": &ward5, "Ward 6": &ward6} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": name}, http.StatusCreated)
-			*id = decodeAs[struct {
-				ID string `json:"id"`
-			}](t, raw).ID
-		}
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-		track := decodeAs[struct {
-			ID    string `json:"id"`
-			Ranks []struct {
-				ID   string `json:"id"`
-				Name string `json:"name"`
-			} `json:"ranks"`
-		}](t, raw)
-		trackID = track.ID
-		for _, r := range track.Ranks {
-			if r.Name == "RN" {
-				rnID = r.ID
-			}
-		}
-		if rnID == "" {
-			t.Fatalf("track = %s, want the rank RN", raw)
-		}
-		for _, st := range []map[string]any{
-			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
-			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
-		}
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-			[]any{"W001", "Wan", "Nursing", "RN", "Ward 6"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		for _, unit := range []string{ward5, ward6} {
-			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": unit,
-				"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
-		}
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}, {wan, "W001"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}, {name: "Ward 6"}}, track: "Nursing", ranks: []string{"PN", "RN"},
+			shiftTypes: []journeyShiftType{morning, night},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"},
+				{"W001", "Wan", "RN", "Ward 6"}, {"R001", "Rosa", "RN", "Ward 5"}},
+			roles:  []journeyRole{{"R001", "Ward 5", "roster_manager"}, {"R001", "Ward 6", "roster_manager"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee, "N002": suda, "W001": wan},
+		})
+		ward5, ward6, trackID, rnID = j.units["Ward 5"], j.units["Ward 6"], j.trackID, j.ranks["RN"]
 		types["ช"], types["ด"] = typeOf(t, rosa, "ช"), typeOf(t, rosa, "ด")
 
 		rosters := map[string]bool{}
@@ -303,8 +203,8 @@ func TestAC18AC19AC20AC21QAListingJourneyBoundaries(t *testing.T) {
 		}
 		for _, h := range got.History {
 			at, err := time.Parse(time.RFC3339, h.At)
-			if err != nil || !strings.HasSuffix(h.At, "+07:00") || h.Actor != "Rosa" || at.After(time.Now().Add(time.Minute)) ||
-				at.Before(now.Add(-time.Hour)) {
+			if err != nil || !strings.HasSuffix(h.At, "+07:00") || h.Actor != "Rosa" || at.After(j.dbNow(t).Add(time.Minute)) ||
+				at.Before(stamped.Add(-time.Hour)) {
 				t.Errorf("event = %+v, want Rosa's, in Bangkok time, of this run", h)
 			}
 		}
@@ -337,7 +237,7 @@ func TestAC18AC19AC20AC21QAListingJourneyBoundaries(t *testing.T) {
 			t.Errorf("the other hospital's admin's week = %s, want none", raw)
 		}
 		// Malee's session cookie means nothing at the other hospital's host.
-		stray := &browser{t: t, addr: addr, host: otherSlug + ".vein.example", client: malee.client, cookie: malee.cookie}
+		stray := &browser{t: t, addr: j.addr, host: otherAdmin.host, client: malee.client, cookie: malee.cookie}
 		stray.expect(http.MethodGet, "/api/v1/my-shifts?from="+day(0)+"&to="+day(6), nil, http.StatusUnauthorized)
 		stray.expect(http.MethodGet, "/api/v1/shifts/"+shift["malee night +6"], nil, http.StatusUnauthorized)
 	})
```

Change `src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
index 930fed2..a46cd61 100644
--- a/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
@@ -1,18 +1,14 @@
 package main
 
 import (
-	"bytes"
 	"context"
 	"encoding/json"
 	"net/http"
-	"regexp"
 	"testing"
 	"time"
 
 	"github.com/jackc/pgx/v5"
 
-	"github.com/ChanatpakornS/Vein/src/server/internal/org"
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
@@ -99,59 +95,15 @@ type qa097Trade struct {
 //
 // The subtests are one ordered sequence: never run them filtered with -run.
 func TestAC36QATradeJourneyBoundaries(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "qa97-" + randomHexString(t, 5)
-	var out bytes.Buffer
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "QA Trading Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	orgID, err := org.IDBySlug(ctx, pool, slug)
-	if err != nil {
-		t.Fatal(err)
-	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, vera, malee, nok, kai, lek, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser(),
-		newBrowser(), newBrowser()
-	all := []*browser{admin, rosa, vera, malee, nok, kai, lek, suda}
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	month := roster.MonthAt(time.Now(), loc).Next()
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			for _, b := range all {
-				b.t = t
-			}
-			f(t)
-		})
-	}
+	tradeBoundariesJourney(t, journeyAt(t))
+}
+
+// tradeBoundariesJourney is TestAC36QATradeJourneyBoundaries's journey, on a
+// clock at now.
+func tradeBoundariesJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "QA Trading Hospital", prefix: "qa97"})
+	ctx, pool, orgID, loc, month, step := context.Background(), j.pool, j.orgID, j.loc, j.month, j.step
+	rosa, vera, malee, nok, kai, lek, suda := j.browser(), j.browser(), j.browser(), j.browser(), j.browser(), j.browser(), j.browser()
 	openOf := func(b *browser) qa097Open {
 		_, raw := b.expect(http.MethodGet, "/api/v1/open-shifts?from="+month.Date(1)+"&to="+month.Date(month.Days()), nil, http.StatusOK)
 		return decodeAs[qa097Open](b.t, raw)
@@ -184,49 +136,21 @@ func TestAC36QATradeJourneyBoundaries(t *testing.T) {
 		}](b.t, raw).Request
 	}
 
-	var wardID, rootID, typeID string
-	people := map[string]string{}
+	var wardID, typeID string
+	people := j.people
 	step("AC-05/the Org Admin sets up a ward, its staff, and an approver at the root", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		rootID = decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)[0].ID
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": rootID, "name": "Ward 5"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
-			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
-			[]any{"N003", "Nok", "Nursing", "RN", "Ward 5"}, []any{"N005", "Kai", "Nursing", "RN", "Ward 5"},
-			[]any{"N006", "Lek", "Nursing", "RN", "Ward 5"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"},
-			[]any{"V001", "Vera", "Nursing", "RN", "Ward 5"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		for _, a := range []struct{ staffID, unitID, role string }{
-			{"R001", wardID, "roster_manager"}, {"R001", wardID, "approver"}, {"V001", rootID, "approver"},
-			{"N001", wardID, "staff"}, {"N002", wardID, "staff"}, {"N003", wardID, "staff"},
-			{"N005", wardID, "staff"}, {"N006", wardID, "staff"},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": a.unitID,
-				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
-		}
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {vera, "V001"}, {malee, "N001"}, {suda, "N002"}, {nok, "N003"}, {kai, "N005"}, {lek, "N006"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 5"}}, track: "Nursing", ranks: []string{"PN", "RN"},
+			shiftTypes: []journeyShiftType{morning},
+			staff: []journeyPerson{{"N001", "Malee", "RN", "Ward 5"}, {"N002", "Suda", "PN", "Ward 5"}, {"N003", "Nok", "RN", "Ward 5"},
+				{"N005", "Kai", "RN", "Ward 5"}, {"N006", "Lek", "RN", "Ward 5"}, {"R001", "Rosa", "RN", "Ward 5"},
+				{"V001", "Vera", "RN", "Ward 5"}},
+			roles: []journeyRole{{"R001", "Ward 5", "roster_manager"}, {"R001", "Ward 5", "approver"}, {"V001", "", "approver"},
+				{"N001", "Ward 5", "staff"}, {"N002", "Ward 5", "staff"}, {"N003", "Ward 5", "staff"},
+				{"N005", "Ward 5", "staff"}, {"N006", "Ward 5", "staff"}},
+			signIn: map[string]*browser{"R001": rosa, "V001": vera, "N001": malee, "N002": suda, "N003": nok, "N005": kai, "N006": lek},
+		})
+		wardID = j.units["Ward 5"]
 	})
 
 	step("AC-14/the Roster Manager rosters Malee's morning and publishes", func(t *testing.T) {
```

Change `src/server/cmd/vein-api/notify_journey_qa_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/notify_journey_qa_test.go b/src/server/cmd/vein-api/notify_journey_qa_test.go
index b913452..fa5ce03 100644
--- a/src/server/cmd/vein-api/notify_journey_qa_test.go
+++ b/src/server/cmd/vein-api/notify_journey_qa_test.go
@@ -3,20 +3,13 @@ package main
 import (
 	"context"
 	"net/http"
-	"regexp"
 	"slices"
 	"strings"
 	"testing"
 	"time"
 
-	"github.com/jackc/pgx/v5"
-
-	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
 	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
-	"github.com/ChanatpakornS/Vein/src/server/internal/org"
-	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
-	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
 // QA acceptance for VEIN-111, through the real vein-api server and database.
@@ -30,84 +23,37 @@ import (
 //
 // The subtests are one ordered sequence; never run them filtered with -run.
 func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testing.T) {
-	pool := testdb.New(t)
-	ctx := context.Background()
-	slug := "ntq-" + randomHexString(t, 5)
-	var out strings.Builder
-	env := map[string]string{
-		"VEIN_DATABASE_URL": pool.Config().ConnString(),
-		"VEIN_BASE_DOMAIN":  "vein.example",
-		"VEIN_ADDR":         "127.0.0.1:0",
-	}
-	if err := createOrg(ctx, []string{"-name", "QA Notify Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
-		envOf(env), &out, time.Now()); err != nil {
-		t.Fatalf("create-org: %v", err)
-	}
-	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
-	if code == nil {
-		t.Fatalf("create-org printed %q, want a one-time code", out.String())
-	}
-	orgID, err := org.IDBySlug(ctx, pool, slug)
-	if err != nil {
-		t.Fatal(err)
-	}
-	if v := envOf(env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
+	notifyBoundariesJourney(t, journeyAt(t))
+}
+
+// notifyBoundariesJourney is
+// TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped's
+// journey, on a clock at now.
+func notifyBoundariesJourney(t *testing.T, now time.Time) {
+	j := newJourney(t, now, journeyOptions{name: "QA Notify Hospital", prefix: "ntq"})
+	// j.env is what serve started with.
+	if v := envOf(j.env)("VEIN_NOTIFY_INTERVAL"); v != "0" {
 		t.Fatalf("VEIN_NOTIFY_INTERVAL = %q, want 0: serve's notifier must stay off", v)
 	}
-	if v := envOf(env)("VEIN_LINE_PUSH"); v != "" {
+	if v := envOf(j.env)("VEIN_LINE_PUSH"); v != "" {
 		t.Fatalf("VEIN_LINE_PUSH = %q, want unset: serve must not push to LINE", v)
 	}
-	addr, _, _ := startServe(t, envOf(env))
-	newBrowser := func() *browser {
-		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
-		t.Cleanup(b.client.CloseIdleConnections)
-		return b
-	}
-	admin, rosa, malee, nok := newBrowser(), newBrowser(), newBrowser(), newBrowser()
-	signIn := func(b *browser, staffID, code string) {
-		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
-		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
-	}
-	signIn(admin, "A0001", code[1])
-	loc, err := roster.Location("Asia/Bangkok")
-	if err != nil {
-		t.Fatal(err)
-	}
-	month := roster.MonthAt(time.Now(), loc).Next()
+	ctx, pool, orgID, slug, month, step, admin := context.Background(), j.pool, j.orgID, j.slug, j.month, j.step, j.admin
+	rosa, malee, nok := j.browser(), j.browser(), j.browser()
 	messenger := &linetest.Messenger{}
 	appURL := func(s string) string { return "https://" + s + ".vein.example" }
 	round := func(t *testing.T) notify.Pushed {
 		t.Helper()
-		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, time.Now(), []string{orgID})
+		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, now, []string{orgID})
 		if err != nil {
 			t.Fatal(err)
 		}
 		return d
 	}
-	ok := true
-	step := func(name string, f func(t *testing.T)) {
-		t.Helper()
-		if !ok {
-			t.Logf("skipping %q: an earlier step failed", name)
-			return
-		}
-		ok = t.Run(name, func(t *testing.T) {
-			admin.t, rosa.t, malee.t, nok.t = t, t, t, t
-			f(t)
-		})
-	}
-	need := func(t *testing.T, ids ...string) {
-		t.Helper()
-		for i := 0; i+1 < len(ids); i += 2 {
-			if ids[i+1] == "" {
-				t.Fatalf("%s is empty: run the whole sequence, not one step", ids[i])
-			}
-		}
-	}
 
 	const token = "test-channel-access-token-qa-0003"
 	var wardID, shiftID, listingID, requestID string
-	people := map[string]string{}
+	people := j.people
 	lineOf := map[string]string{"N001": "U" + strings.Repeat("c3", 16), "N002": "U" + strings.Repeat("d4", 16)}
 	// seen is how many of each person's LINE messages earlier steps read.
 	seen := map[string]int{}
@@ -172,57 +118,18 @@ func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testin
 	}
 
 	step("AC-47/setup: a ward, Malee and Nok linked to LINE, Rosa approving with no LINE, a published morning", func(t *testing.T) {
-		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
-		units := decodeAs[[]struct {
-			ID string `json:"id"`
-		}](t, raw)
-		if len(units) == 0 {
-			t.Fatalf("units = %s, want the root unit", raw)
-		}
-		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": units[0].ID, "name": "Ward 7"}, http.StatusCreated)
-		wardID = decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusCreated)
-		trackID := decodeAs[struct {
-			ID string `json:"id"`
-		}](t, raw).ID
-		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
-			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
-		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 7"}, []any{"N002", "Nok", "Nursing", "RN", "Ward 7"},
-			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 7"})
-		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
-		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[journeyPeople](t, raw).People {
-			people[p.StaffID] = p.ID
-		}
-		for _, a := range []struct{ staffID, role string }{
-			{"R001", "roster_manager"}, {"R001", "approver"}, {"N001", "staff"}, {"N002", "staff"},
-		} {
-			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": wardID,
-				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
-		}
-		for _, who := range []struct {
-			b       *browser
-			staffID string
-		}{{rosa, "R001"}, {malee, "N001"}, {nok, "N002"}} {
-			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
-			signIn(who.b, who.staffID, decodeAs[struct {
-				Code string `json:"code"`
-			}](t, raw).Code)
-		}
-		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567891",
-			"loginChannelSecret": "abcdef0123456789abcdef0123456789", "messagingAccessToken": token}, http.StatusOK)
-		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
-			for _, staffID := range []string{"N001", "N002"} {
-				if _, err := line.Link(ctx, tx, people[staffID], lineOf[staffID], time.Now(), time.Now()); err != nil {
-					return err
-				}
-			}
-			return nil
+		j.setUp(t, journeySpec{
+			units: []journeyUnit{{name: "Ward 7"}}, track: "Nursing", ranks: []string{"RN"},
+			shiftTypes: []journeyShiftType{morning},
+			staff:      []journeyPerson{{"N001", "Malee", "RN", "Ward 7"}, {"N002", "Nok", "RN", "Ward 7"}, {"R001", "Rosa", "RN", "Ward 7"}},
+			roles: []journeyRole{{"R001", "Ward 7", "roster_manager"}, {"R001", "Ward 7", "approver"}, {"N001", "Ward 7", "staff"},
+				{"N002", "Ward 7", "staff"}},
+			signIn: map[string]*browser{"R001": rosa, "N001": malee, "N002": nok},
+			line:   &journeyLINE{channelID: "1234567891", secret: "abcdef0123456789abcdef0123456789", token: token, users: lineOf},
 		})
+		wardID = j.units["Ward 7"]
 		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
-		_, raw = rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
+		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
 			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
 		shiftID = decodeAs[struct {
 			ID string `json:"id"`
@@ -311,7 +218,7 @@ func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testin
 	}
 	events := func(t *testing.T, b *browser, action string) []event {
 		t.Helper()
-		_, raw := b.expect(http.MethodGet, "/api/v1/audit-events?action="+action, nil, http.StatusOK)
+		_, raw := b.expect(http.MethodGet, "/api/v1/audit-events?action="+action+"&"+j.auditRange(), nil, http.StatusOK)
 		return decodeAs[struct {
 			Events []event `json:"events"`
 		}](t, raw).Events
@@ -321,7 +228,7 @@ func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testin
 		need(t, "listingID", listingID)
 		got := events(t, rosa, "listing.approved")
 		if len(got) != 1 || got[0].Actor.Name != "Rosa" || got[0].Target.ID == "" || got[0].At.IsZero() ||
-			time.Since(got[0].At) > time.Hour {
+			j.dbNow(t).Sub(got[0].At) > time.Hour {
 			t.Errorf("Rosa's listing.approved events = %+v, want one, by Rosa, with its target and time", got)
 		}
 	})
```

- [ ] **Step 4: Run them to see them pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 -run 'QA.*Journey|TestAC47AC50QA|TestAC77' ./cmd/vein-api/`

Expected: no file listed, then `ok`.

- [ ] **Step 5: Commit**

```bash
git add src/server/cmd/vein-api
git commit -m "VEIN-NNN test(api): move the QA journeys onto the shared set-up"
```

---

### Task 7: Run every journey at the last minute of a month (AC-78)

A test runs every journey with the clock at 23:59 Bangkok time on the last
day of a month, a guard keeps every journey on its clock and in the list,
and CI checks this story (D16, D18 to D20).

- **`lastMinuteOfAMonth(t, now)`**, in the helper: the latest 23:59 in
  Bangkok on a month's last day not after `now`.
- **`journeys`**, the list of every journey;
  `TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth` runs each, as the
  subtest `AC-78/<journey>`, at `lastMinuteOfAMonth(t, time.Now())`, and
  logs the instant.
- **`TestAC78TheLastMinuteOfAMonthIsTheLatestNotAfterNow`**: seven
  instants, the minute before and at 23:59 on a month's last day, a
  leap year's February and a year's end among them.
- **`TestAC78EveryJourneyRunsOnTheClockItIsGiven`** parses the journey
  files.
- **CI's AC coverage step** runs this story whole: Task 1's
  `coverage done` line becomes `coverage all`, which
  `TestVEIN158TheCheckJobChecksTheWholeTestSuiteUpkeepStory` pins, as
  `TestVEIN144…` and `TestVEIN151…` pin the earlier stories' (the name
  assumes Tasks 1 to 7 are VEIN-152 to VEIN-158).

**Files:**
- Modify: `src/server/cmd/vein-api/journey_setup_test.go`, `.github/workflows/ci.yml`
- Test: `src/server/cmd/vein-api/journeys_test.go`, `src/server/cmd/vein-api/upkeep_story_line_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/cmd/vein-api/journeys_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/journeys_test.go b/src/server/cmd/vein-api/journeys_test.go
index eedc8c0..d90faff 100644
--- a/src/server/cmd/vein-api/journeys_test.go
+++ b/src/server/cmd/vein-api/journeys_test.go
@@ -10,10 +10,70 @@ import (
 	"os"
 	"os/exec"
 	"path/filepath"
+	"reflect"
+	"runtime"
+	"slices"
 	"strings"
 	"testing"
+	"time"
 )
 
+// journeys are this package's journey tests, each a function of the instant
+// it runs at. TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth runs every
+// one at the last minute of a month.
+var journeys = []struct {
+	name string
+	run  func(t *testing.T, now time.Time)
+}{
+	{"signing in", signInJourney},
+	{"the setup checklist", setupChecklistJourney},
+	{"the roster", rosterJourney},
+	{"the roster's boundaries", rosterBoundariesJourney},
+	{"the listing", listingJourney},
+	{"the listing's boundaries", listingBoundariesJourney},
+	{"a trade", tradeJourney},
+	{"a trade's boundaries", tradeBoundariesJourney},
+	{"a trade told, exported, audited and erased", notifyJourney},
+	{"the notices' boundaries", notifyBoundariesJourney},
+}
+
+func TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth(t *testing.T) {
+	at := lastMinuteOfAMonth(t, time.Now())
+	t.Logf("the journeys run at %s", at)
+	for _, j := range journeys {
+		t.Run("AC-78/"+j.name, func(t *testing.T) { j.run(t, at) })
+	}
+}
+
+func TestAC78TheLastMinuteOfAMonthIsTheLatestNotAfterNow(t *testing.T) {
+	loc := bangkok(t)
+	at := func(s string) time.Time {
+		t.Helper()
+		v, err := time.ParseInLocation("2006-01-02 15:04:05", s, loc)
+		if err != nil {
+			t.Fatal(err)
+		}
+		return v
+	}
+	for _, tc := range []struct{ now, want string }{
+		{"2026-10-18 12:00:00", "2026-09-30 23:59:00"},
+		{"2026-10-31 23:58:59", "2026-09-30 23:59:00"},
+		{"2026-10-31 23:59:00", "2026-10-31 23:59:00"},
+		{"2026-10-31 23:59:59", "2026-10-31 23:59:00"},
+		{"2026-11-01 00:00:00", "2026-10-31 23:59:00"},
+		{"2028-03-01 00:30:00", "2028-02-29 23:59:00"},
+		{"2027-01-15 09:00:00", "2026-12-31 23:59:00"},
+	} {
+		t.Run("AC-78/at "+tc.now, func(t *testing.T) {
+			// The instant in UTC, to show the zone is Bangkok's whatever the
+			// clock's.
+			if got := lastMinuteOfAMonth(t, at(tc.now).UTC()); !got.Equal(at(tc.want)) {
+				t.Errorf("lastMinuteOfAMonth = %s, want %s", got.In(loc), tc.want)
+			}
+		})
+	}
+}
+
 // journeyChildEnv makes the test binary, run again by a test below, do what
 // its value names instead of the test as usual.
 const journeyChildEnv = "VEIN_API_TEST_JOURNEY_CHILD"
@@ -118,3 +178,41 @@ func TestAC77NoJourneyFileKeepsSetUpOfItsOwn(t *testing.T) {
 		}
 	}
 }
+
+// Every journey reads the time from the clock its test sets, never the wall
+// clock, and is in journeys, so it runs at the last minute of a month too.
+func TestAC78EveryJourneyRunsOnTheClockItIsGiven(t *testing.T) {
+	fset, files := journeyFiles(t)
+	var listed []string
+	for _, j := range journeys {
+		name := runtime.FuncForPC(reflect.ValueOf(j.run).Pointer()).Name()
+		listed = append(listed, name[strings.LastIndex(name, ".")+1:])
+	}
+	var found []string
+	for _, f := range files {
+		used := uses(fset, f)
+		for _, wall := range []string{"time.Now", "time.Since", "time.Until"} {
+			for _, at := range used[wall] {
+				t.Errorf("%s: reads the wall clock with %s; a journey reads the time from the clock its test sets", at, wall)
+			}
+		}
+		for _, d := range f.Decls {
+			fn, ok := d.(*ast.FuncDecl)
+			if !ok || fn.Recv != nil {
+				continue
+			}
+			body := uses(fset, fn.Body)
+			if strings.HasPrefix(fn.Name.Name, "Test") && body["journeyAt"] == nil {
+				t.Errorf("%s: %s does not run its journey at journeyAt", fset.Position(fn.Pos()), fn.Name.Name)
+			}
+			if body["newJourney"] != nil {
+				found = append(found, fn.Name.Name)
+			}
+		}
+	}
+	slices.Sort(listed)
+	slices.Sort(found)
+	if !slices.Equal(listed, found) {
+		t.Errorf("journeys = %v, want every function that starts a journey: %v", listed, found)
+	}
+}
```

Create `src/server/cmd/vein-api/upkeep_story_line_test.go`:

```go
package main

import (
	"regexp"
	"testing"
)

// VEIN-158: the test suite upkeep plan's last ticket checks its story
// whole in CI: one "coverage all" line for it, and no "coverage done" line
// left.
func TestVEIN158TheCheckJobChecksTheWholeTestSuiteUpkeepStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	const story = `docs/stories/2026-10-18-test-suite-upkeep\.md`
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("VEIN-158/%d coverage all lines for the test suite upkeep story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("VEIN-158/the test suite upkeep story still has a coverage done line")
	}
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `go test -count=1 -run TestAC78 ./cmd/vein-api/`

Expected:

```text
cmd/vein-api/journeys_test.go:41:8: undefined: lastMinuteOfAMonth
cmd/vein-api/journeys_test.go:70:14: undefined: lastMinuteOfAMonth
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
```

With Step 3's `journey_setup_test.go` change alone, the pin fails, as the
line is still `done`:

```text
--- FAIL: TestVEIN158TheCheckJobChecksTheWholeTestSuiteUpkeepStory (0.00s)
    upkeep_story_line_test.go:15: VEIN-158/0 coverage all lines for the test suite upkeep story, want 1
    upkeep_story_line_test.go:18: VEIN-158/the test suite upkeep story still has a coverage done line
```

- [ ] **Step 3: Implement**

Change `src/server/cmd/vein-api/journey_setup_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/journey_setup_test.go b/src/server/cmd/vein-api/journey_setup_test.go
index 97b9afa..36830a1 100644
--- a/src/server/cmd/vein-api/journey_setup_test.go
+++ b/src/server/cmd/vein-api/journey_setup_test.go
@@ -46,6 +46,23 @@ func journeyAt(t *testing.T) time.Time {
 	return time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
 }
 
+// lastMinuteOfAMonth returns the latest 23:59 in Bangkok on the last day of
+// a month that is not after now. It is never in the future: the database
+// stamps rows with its own clock, the wall clock, and a notice whose stamp
+// is more than a day before the journey's clock is never pushed to LINE
+// (notify.MaxAge).
+func lastMinuteOfAMonth(t *testing.T, now time.Time) time.Time {
+	t.Helper()
+	n := now.In(bangkok(t))
+	// Bangkok keeps no daylight saving time, so a minute before midnight
+	// is 23:59.
+	end := time.Date(n.Year(), n.Month()+1, 1, 0, 0, 0, 0, n.Location()).Add(-time.Minute)
+	if end.After(now) {
+		end = time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, n.Location()).Add(-time.Minute)
+	}
+	return end
+}
+
 // A journey is an organisation create-org made on the run's test database,
 // served by a real vein-api serve, both on a clock that stands at now, and
 // its Org Admin's browser. Its steps run in order (step).
@@ -207,7 +224,7 @@ func (j *journey) date(days int) string {
 // auditRange is the ?from= and ?to= of the 42 days from the journey's
 // clock's day. The audit log stamps events with the database's clock, which
 // no test sets: the wall clock, never on a day before the journey's clock's
-// (journeyAt), and within 42 days of it.
+// (journeyAt, lastMinuteOfAMonth), and within 42 days of it.
 func (j *journey) auditRange() string {
 	return "from=" + j.date(0) + "&to=" + j.date(roster.MaxRangeDays-1)
 }
```

Change `.github/workflows/ci.yml`: every AC of the story is delivered now,
so its line, Task 1's, checks it whole:

```diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
index 64dc7b6..f087a36 100644
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -209,7 +209,7 @@ jobs:
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
           coverage all docs/stories/2026-10-18-security-hardening.md || status=1
           coverage all docs/stories/2026-10-18-hospital-scale.md || status=1
-          coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1
+          coverage all docs/stories/2026-10-18-test-suite-upkeep.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
```

- [ ] **Step 4: Run them to see them pass**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 -run 'TestAC77|TestAC78|VEIN069|VEIN132|VEIN139|VEIN144|VEIN151|VEIN158' -v ./cmd/vein-api/ | grep -E '^(--- |ok|FAIL)|the journeys run at'`

Expected: `the journeys run at <the last month end> 23:59:00 +0700 +07`,
every test `PASS`, then `ok`. Then the whole suite as CI runs it, and the
story's coverage on its output:

```sh
mkdir -p ../../test-results
go test -race -count=1 -json ./... -skip '^(TestAC60InstallSh.*|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$' > ../../test-results/go.json
cd ../.. && python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-18-test-suite-upkeep.md --results "$PWD/test-results/go.json" --check
```

Expected: every test passes, and the coverage table shows AC-76, AC-77
and AC-78 `pass`, then `Check: PASS`.

- [ ] **Step 5: Commit**

```bash
git add src/server/cmd/vein-api/journeys_test.go src/server/cmd/vein-api/journey_setup_test.go src/server/cmd/vein-api/upkeep_story_line_test.go .github/workflows/ci.yml
git commit -m "VEIN-NNN test(api): run every journey at the last minute of a month"
```

---

## AC coverage

| AC | Tests | Finished by |
|---|---|---|
| AC-76 | `TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt`, `TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase` (Task 1); `TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart`, `TestAC76ScratchNamesCarryTheRunAndTheirKind` (Task 2); `TestAC76CIAndTheREADMEDescribeTheSameTestDatabases` (Task 3); CI's leftovers step | Task 3 |
| AC-77 | `TestAC77ASetUpThatFindsNoUnitFailsWithAMessage` (Task 5); `TestAC77NoJourneyFileKeepsSetUpOfItsOwn` (Task 6) | Task 6 |
| AC-78 | `TestAC78ServeReadsTheTimeFromItsClock` (Task 4); `TestAC78EveryJourneyPassesInTheLastMinuteOfAMonth`, `TestAC78TheLastMinuteOfAMonthIsTheLatestNotAfterNow`, `TestAC78EveryJourneyRunsOnTheClockItIsGiven` (Task 7) | Task 7 |

Nothing of this story is deferred past this plan.

## Open questions

Each has a recommended answer; the plan is written to it.

1. **Keep `cmd/vein-api`'s sweep of the old scratch names?**
   `dropStaleScratchDatabases` drops `vein_scratch_<unix seconds>_<hex>`
   databases over an hour old, with two tests of its own. After Task 2 no
   test makes such a name; only servers that ran the suite before this
   plan have them. **Recommended: keep it in this plan** (Task 2 keeps it
   and its tests), and drop it in a later small change once no developer
   server has the old names. Dropping it now removes two tests and about
   120 lines of `main_test.go`.
2. **Drop the templates of other migrations?** Building a template drops
   every other `vein_test_template_…` (D4), so switching between branches
   with different migrations builds a template again (under a second on
   the private server), while the binaries starting then wait.
   **Recommended: drop them**: they hold about 9 MB each and nothing else
   would ever drop them.
3. **"The five journey files": which?** The story and the review name
   five; `cmd/vein-api` has ten journey files: the five, AC-09's
   `journey_test.go`, and four QA journeys, two of which index `/units`
   unguarded too. **Recommended: all ten** (D11). The guard of Task 6
   then holds for every journey file.
4. **Run every journey twice?** Each journey runs in its own test at noon
   (`journeyAt`) and again at the month's end in AC-78's test, about 25 s
   more with `-race`. The other way, each journey's own test runs it at the
   month's end only, and its noon run goes. **Recommended: twice** (D18):
   the month's end is proven on every run, and the noon run is the
   ordinary day the journeys were written for.
5. **`vein081_qa_acceptance_test.go` indexes `/units` with `[0]` too.** It
   is a QA acceptance test of VEIN-081, not a journey, so this story does
   not cover it. **Recommended: leave it to a small change** in Plan 6's
   lane.
6. **Who fixes CI's AC coverage step for the stories after M1?**
   *Resolved (re-check 2026-10-19):* VEIN-132, Plan 1's first ticket,
   gave each story its own `coverage done|all <story> || status=1` line.
   Task 1 adds this story's `done` line and Task 7 switches it to `all`.
7. **`TestWasteCostsAWrongPasswordsVerify` (`internal/auth`) failed once**
   in an early run of the whole suite under heavy load, and passes alone
   and in every later run. It times Argon2, which a loaded machine slows
   unevenly; it is not this plan's. **Recommended: record it as a
   follow-up** for the small-change lane.
8. **Reset each developer's `vein_test` by hand?** After Task 1 nothing
   writes to `vein_test`, but the rows earlier runs left stay until it is
   reset, and `dev/test-leftovers.sql` reports its tables until then.
   **Recommended: by hand, once**, with the README's command; dropping a
   developer's database from a test would surprise them. CI's server is
   new each run.

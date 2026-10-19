# Vein Improvements Plan 5 — Slim Refactor Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one ticket in `docs/ticket/`, in order, after Plan 4's last ticket (VEIN-158). The design gate of 2026-10-18 ([decision](../raw/2026-10-18-improvements-design-gate-decision.md)) answered open question 8: Tasks 1, 2, 3 and 5 reuse VEIN-116, VEIN-126, VEIN-129 and VEIN-131, their files rewritten to this plan and this story; Task 4 is VEIN-159. Steps use checkbox (`- [ ]`) syntax for tracking.

> **Re-check 2026-10-19** (system designer, against `a41e630`: Plans 1
> to 3 done, VEIN-132 to VEIN-151; Plan 4's VEIN-152 done, VEIN-153
> nearly, VEIN-154 to VEIN-158 to come, read from Plan 4's file). The
> design, its decisions D1–D10, the five tasks and the answers the gate
> gave are unchanged. Task 1 was replayed whole on `a41e630` in a
> throwaway copy, Task 2's service and every bridge, and Task 3's move on
> a prototype of Task 2 (Verification). What changed under the plan:
> 1. **New packages** `internal/addrlimit` (Plan 2) and
>    `internal/loadtest` (Plan 3) join `notMoved` (27 names at Task 1, 25
>    once Tasks 3 and 4 move two); the README's Layout table already has
>    both. `loadtest` builds the HTTP server, so Task 3 changes its two
>    test files too.
> 2. **Plan 4's `testdb.Run`.** Every package whose tests use the
>    database needs `testmain_test.go`; `adapter/postgres` is a new one,
>    so Task 1 adds its file (without it `postgres_test.go` fails, seen).
>    Task 1's import `sed` carries the 20 others and `platform/testdb`
>    along; the README's Test database section (Plan 4) names
>    `internal/testdb` three times and changes path only.
> 3. **`platform/db/db.go`** now imports `internal/logging`: the
>    `core/tenant` import joins that group (the refactor plan's hunk no
>    longer applies as written).
> 4. **Trading grew** (Plans 1 and 3): three more port functions
>    (`People.ByIDs`, `Notices.RosterChanged`, `Notices.SpendDigestDay`:
>    29, not 26), four more `RuleChecker` methods (`PreloadSchedules`,
>    `PreloadShifts`, `PreloadPeople`, `Person`), and 33 functions that
>    take a `pgx.Tx`, not 31 (`Queue` became `QueuePage`; `PendingTakesOf`
>    and `TradesOf` are new). `export_test.go` now has twelve helpers and
>    a `Checker` type, and the package has four internal tests of pure
>    code. Task 2's `bridge.go` is now given whole; Task 4's facade has 37
>    functions.
> 5. **The HTTP adapter still runs no SQL of its own**: paging (Plan 3)
>    added `db.CheckID` calls only. Task 3's edits are re-made: the order
>    of its rewrites, `settings.go`'s savepoint, two test forms the old
>    `sed` missed, `loadtest`, and `cmd/vein-api/main.go` as Plan 4's
>    Task 4 leaves it (`serveAt`'s `now` drives the sweeper).
> 6. **CI's coverage step** is VEIN-132's `coverage done|all <story> ||
>    status=1`, which a pin test requires once a story has a done ticket,
>    and its `-skip` is VEIN-151's exact pattern, which
>    `TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults` pins.
>    A skipped `TestAC82` in `go.json` would fail `coverage done` for
>    Task 1's ticket (it names AC-82), so **Task 1 now adds the CI part**:
>    `TestAC82` joins `-skip`, the baseline step runs after Playwright,
>    and the story's `coverage done` line reads its JSON, all pinned by
>    `TestAC82CIComparesEveryRunWithTheBaseline`; VEIN-151's pin learns
>    the new `-skip`. **Task 5** switches the line to `coverage all` with
>    the pin `TestTheCheckJobChecksTheWholeSlimRefactorStory`. The
>    baseline step uses `if …; then status=0; else status=$?; fi`: VEIN-069
>    allows one `|| status=$?` in the job.
> 7. **The load test's results** (`load.json`, VEIN-151) are a fifth
>    result file: the baseline and every comparison read it.
> 8. **Step 5 of Task 1 is done**: the twelve tickets are `dropped` and
>    the refactor plan has its status table (2026-10-18), so
>    `TestAC83TheTicketsNotKeptAreDropped` passes from the start.
> 9. **Files Plan 4 and this plan both change**: `.github/workflows/ci.yml`
>    (Plan 4 Tasks 3 and 7; here Tasks 1 and 5), `src/server/README.md`
>    (Plan 4 Tasks 1–3, Test database; here Tasks 1, 3, 4, Layout and
>    paths), `src/deploy/README.md` (Plan 4 Task 3; here Task 5),
>    `cmd/vein-api/main.go` and `main_test.go` (Plan 4 Tasks 2 and 4;
>    here Tasks 1 and 3), every `testmain_test.go` and the journey files
>    of Plan 4 Tasks 5–7 (here Task 1's import `sed` only), and
>    `internal/testdb` (Plan 4 Tasks 1–2; moved here by Task 1). Plan 4
>    finishes first; nothing here edits a hunk Plan 4 writes except
>    `serveAt`'s sweeper line (Task 3).

**Story:** [`docs/stories/2026-10-18-slim-refactor.md`](../stories/2026-10-18-slim-refactor.md),
AC-79 to AC-83. **Roadmap:** [`2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 5.
**Background:** the structure refactor approved on 2026-10-15,
[`2026-10-15-refactor-hexagonal-and-feature-folders.md`](2026-10-15-refactor-hexagonal-and-feature-folders.md)
(the *refactor plan* below; its decisions are in
[`docs/raw/2026-10-15-structure-refactor-decisions.md`](../raw/2026-10-15-structure-refactor-decisions.md)).
This plan keeps four of its tickets' ground and drops the rest.

**Goal:** the two packages where most change happens, HTTP and trading,
split so that a business rule lives in one place, a test that holds the
layers, and nothing else moved. After this plan:
- `internal/db` and `internal/testdb` are `platform/db` and
  `platform/testdb`; `core/tenant` has the transaction and the unit of
  work; `adapter/postgres` opens it; `core/app` names the services and
  `internal/wiring` builds them (the refactor plan's Task 3, unchanged);
- `internal/architecture` fails, naming the importing package and the
  import, when core imports pgx, `net/http`, `database/sql`, excelize, an
  adapter, platform or the wiring, or production code outside
  `cmd/vein-api` imports the wiring; the 25 packages not moved are listed
  by name (AC-79);
- trading is `core/trade` (models, state machine, rules and one `Service`
  over ports, no SQL) and `adapter/postgres/trade` (all of its SQL, and the
  ports onto the packages not moved); a typed check fails on any SQL-running
  call in `core/trade` (AC-80);
- the JSON API is `adapter/httpapi`; it opens one unit of work per request,
  calls trading's service in it, and runs no SQL of its own, which a typed
  check and a counting test prove (AC-81);
- a committed baseline of every test result before Task 1 is compared in
  CI with every run from Task 1 on: each test that passed still passes,
  and the tests that name an M1 AC have exactly their baseline results
  (AC-82);
- the refactor's twelve tickets not kept are `dropped` with their reason,
  the refactor plan carries a status table, and `src/server/README.md`'s
  Layout table is checked against the module (AC-83);
- CI checks this story whole (the roadmap's rule for a plan's last ticket).

**Architecture:**
- **Layers by path, the rest by name.** `core/…`, `adapter/…`,
  `platform/…`, `cmd/…`, `internal/wiring` and `internal/architecture` are
  layers; every other package stays under `internal/` and is listed in
  `notMoved`, exactly: a new package in no layer fails until it is listed
  or placed, and a listed name that is no package fails too.
- **Core may import the packages not moved, for their types and pure
  functions.** `core/trade` keeps `roster.Shift`, `org.Tree`,
  `rules.Report`, `rbac.Holder`, `audit.Event` and the pure
  `roster.MonthAt`, `roster.Location`, `roster.Times`, `roster.CheckRange`,
  `rules.Resolve`, `names.Trim`, as the story allows. Those packages import pgx, so **`core/trade`'s build
  still links pgx transitively**; the guard checks direct imports, and
  AC-79 asks no more. Removing the transitive link would need the moves of
  VEIN-117 to VEIN-125, which this story drops. What keeps the core free of
  SQL is the AC-80 typed check: no call in `core/trade` may use a function
  of pgx or `database/sql`, or one whose signature takes or returns a type
  of pgx, `database/sql` or platform.
- **Trading reaches the packages not moved through nine ports** (29
  functions): `Orgs` (4), `Rosters` (8), `Rules` (3, its `NewChecker`
  returning a `RuleChecker` interface over `*rules.Checker`, ten methods),
  `People` (3), `Roles` (2), `Notices` (6), `ShiftTypes`, `Tracks`,
  `Auditor` (1 each);
  plus its own `Store`, a `Directory` (`DueOrgs`) and the `UoW` (the
  sweep). Each bridge is one line: the package's function on
  `postgres.PGX(tx)`.
- **The HTTP adapter (design D-B, open question 1).** `serve` opens the
  request's one transaction through `App.UoW` and keeps it twice on the
  call: `c.tx` (a `tenant.Tx`) for trading's service, `c.pg` (the same
  transaction as a `pgx.Tx`) for the packages not moved, which handlers
  call as today. The adapter imports no platform package; a typed check
  refuses any use of a pgx or `database/sql` function or method in its
  production files; only `serve` and `confirmLink` (the LINE link, recorded
  after the request's transaction commits, as today) call `InOrg`.
- **One transaction per request, as today.** `db.InOrg` hands its callback
  a `*db.Tx`, which is both a `pgx.Tx` and a `tenant.Tx`;
  `postgres.UnitOfWork` opens it; `postgres.PGX` and `db.Scope` convert.
  The tenancy rules of `src/server/README.md` do not change.
- **Tests keep their names and their packages' directories.** Trading's
  tests stay beside `core/trade` as external tests and reach PostgreSQL
  through `adapter/postgres/trade/tradetest`, a facade with the 37 old
  signatures; `export_test.go`'s helpers become test-only methods on
  `*Service` (Go compiles the core's test variant into the facade's
  graph, checked in a scratch module).

**Tech stack:** Go 1.25 (toolchain go1.25.14), pgx v5, PostgreSQL 17 from
`src/server/compose.yaml`; the checks use the standard library's `go/ast`,
`go/parser`, `go/types` and `go/importer` with `go list -export`. No new
dependency.

**Read first:** the story; `AGENTS.md`; `src/server/README.md` (Layout,
tenancy rules 1–11, API rules); the refactor plan's A1 (`core/tenant`),
A2 (a use case before and after), A5 (the architecture test) and Task 3;
`internal/trade/state.go` (the lock order).

## Verification

Run in throwaway copies of `main` at `bd1329d` under the scratch directory,
never in `src/`, against PostgreSQL 17 on 127.0.0.1:55432:

| What | Result |
|---|---|
| Task 1 whole: platform move, core/tenant, unit of work, the guard, the baseline test, the docs test, the README table | suite 9,121 → 9,154 tests; none lost; every M1 AC's results identical |
| Task 2: `service.go` with every port, all 26 bridges with compile-time assertions, `PostVacancy` and the sweep converted, the in-memory test | builds and vets; the in-memory test and the 44 sweep tests pass; the other 30 transactional functions **unverified** (same recipe) |
| Task 3 whole on top of Task 2's prototype: the move, `App` in `Deps`, `c.tx`/`c.pg`, `line.ReadChannel`, `Directory`, the sweeper from the service, the three AC-81 checks, the counting test, the web paths | suite 9,121 → 9,172 (with Task 2's prototype and the AC-80 rule's refusals); none failing, none lost; M1 results identical; `TestAC82` passes on the run; `pnpm format:check`, `lint`, `typecheck`, `check:api` pass; Vitest's 1,160 tests with the baseline's results |
| AC-80 typed check | refuses a planted `org.LockOrg(ctx, nil)`, allows `org.NewTree`, and finds 345 uses in today's `internal/trade` (its SQL, wrappers and bridges) |
| Task 4: the move to `core/trade` and `adapter/postgres/trade`, the facade, `export_test.go` as methods | **unverified**; the test-variant mechanism it relies on was checked in a scratch module |
| AC-82 test | recorded from a clean `main` run (Go and Vitest; Playwright from a hand-made report in its JSON format); passes on Task 3's run; fails on a dropped passing test and on a new skipped test naming AC-05 |
| AC-83 tests | fail on today's README and without the status table; pass once both are in; fail when a ticket not kept is not `dropped` |
| Task 5's CI steps | **unverified** (not run on GitHub Actions) |

Two test failures seen in the copies were the copy's, not the code's: the
copy lacked `.github/` and `.gitignore`, which `vein068`/`vein069` read;
with them, they pass. The Vitest journey `AC09Journey.qa.test.tsx` timed
out once at 5 s on a machine at load 14; alone it passes.

**Re-check, 2026-10-19, on `a41e630`** (Go 1.25.14; throwaway copies
under the scratch directory, deleted after; PostgreSQL 17 on
127.0.0.1:55432 until the machine restarted, then a throwaway
PostgreSQL 16 cluster on the same port for the last runs; Go suite
without `-race`, with CI's `-skip`):

| What | Result |
|---|---|
| Task 1 whole as now written (Steps 1–6, the new `notMoved`, `testmain_test.go`, the `db.go` import) | builds, vets, `gofmt` clean; suite 10,488 → 10,521 tests, none failing; `TestAC82` passes against a baseline recorded from the base run; migrations hash-identical |
| Task 1's CI hunk and pins | `TestAC82CIComparesEveryRunWithTheBaseline`, VEIN-069's, VEIN-132's, VEIN-144's and VEIN-151's pins pass on the edited `ci.yml` (with `|| status=$?` in the new step VEIN-069 failed: hence `if …; then …`); the YAML parses |
| Task 2: `service.go`, the whole `bridge.go`, `PostVacancy` and its helpers as methods, the in-memory test | builds and vets; all 29 bridges answer their ports; the in-memory test and every vacancy test pass |
| Task 3 on that prototype (handlers call `App.Trade.PostVacancy`; the other trade calls still the old functions on `c.pg`, as Task 2 is not done), with `App` in `Deps`, `c.tx`/`c.pg`, `line.ReadChannel`, `Directory`, `loadtest`, `main.go` (the sweeper on the old pool function) | builds and vets; `TestAC79…`, `TestAC81…` (all three checks and the counting test) pass; the full suite on PostgreSQL 16 against a base run on the same server: `TestAC82` passes but for the release archive test, which failed on a `node_modules` symlink the copy had for the web checks and passes without it; `pnpm check:api` and `format:check` pass after Step 4 |
| AC-80 typed rule | refuses and allows as written; finds 363 uses in today's `internal/trade` |
| The hex fold | the old `[0-9a-fA-F]{8,}` folded `TestAC13ABadHeader…`'s `AC13ABad` to `<hex>`, losing its AC id; the new fold keeps it (10,485 → 10,488 distinct names on the same run) |
| Task 4, Task 2's other 32 functions and the sweep | **unverified** (recipe unchanged) |
| Vitest and Playwright on the moved contract, CI on GitHub Actions | **unverified** in the re-check |

## Re-check before Task 1

Done on 2026-10-19 against `a41e630` (the note at the top): new packages
(`internal/addrlimit`, `internal/loadtest`) are in `notMoved`; trading's
new functions and calls are in Tasks 2 and 4; the HTTP adapter has no new
SQL; Plan 4's `testdb` is moved whole and `adapter/postgres` gets its
`testmain_test.go`; CI's coverage step is the per-story form, and Task 1
adds this story's line. Plan 4's Tasks 3 to 7 land before Task 1 and
touch no name this plan uses but `serveAt` (Task 3). Before Task 1, on the
commit it branches from (Plan 4 done):
- `go list ./...` names no package beyond the 27 of `notMoved` and the
  two `internal/db`, `internal/testdb`; any other joins `notMoved` and
  the Layout table;
- every package whose tests import `internal/testdb` has a
  `testmain_test.go` calling `testdb.Run` (Plan 4 leaves 21);
- then record the baseline (Task 1, Step 1).

## Decisions

- **D1 — What the guard holds (AC-79).** Core imports only the standard
  library minus `net/http` and `database/sql`, `golang.org/x/crypto`,
  core and the packages not moved; an adapter imports no other adapter
  (`adapter/postgres/…` are one adapter), and only the PostgreSQL adapter
  imports platform; platform imports no adapter and of core only
  `core/tenant`; only `cmd/vein-api`, tests and test-support packages
  (`…test`, `platform/testdb`) import `internal/wiring`; production code
  imports no test-support package; a core function given a `tenant.Tx`
  never calls `InOrg`. The packages not moved import as they always did,
  except the wiring.
- **D2 — Core links pgx transitively** (Architecture). Kept tickets would
  need VEIN-117 to VEIN-125 to avoid it; the story drops them, so the
  guard is on direct imports and AC-80's typed check keeps SQL out.
- **D3 — Ports at the consumer, bridges in the adapter.** The 26
  functions trading calls in the packages not moved are port methods with
  `tenant.Tx` for `pgx.Tx` and the same names, parameters and results. In
  Task 2 the bridges sit in `internal/trade/bridge.go`; Task 4 moves them
  to `adapter/postgres/trade`.
- **D4 — Trading in two tickets.** Task 2 builds the service and its ports
  inside `internal/trade`, each old function a one-line wrapper, so no
  caller changes and the whole suite proves the behaviour; Task 4 is then
  a move. The refactor plan did it in one (its open question 4 offered the
  split).
- **D5 — The HTTP adapter calls trading's service and, for the rest, the
  packages not moved** with the request's transaction (D-B). Wrapping the
  ~83 other functions it calls in ports (D-A) would be VEIN-117 to
  VEIN-125's work again. Open question 1.
- **D6 — The notifier reaches trading through two entry points**,
  `RemindDue` and `DigestDue` in `adapter/postgres/trade`, with today's
  signatures: `notify`'s `var remindDue = trade.RemindDue` changes package
  only. The refactor did this inside VEIN-127. Open question 6.
- **D7 — Tests may import the wiring.** `httpapi`'s tests build servers
  with `wiring.New(pool)`, and `tradetest` builds the service with it.
  AC-79 says "a package outside `cmd/vein-api`"; the guard reads that as
  production code. Open question 2.
- **D8 — AC-82's baseline is a committed file**,
  `internal/architecture/testdata/baseline.txt`: every test of one full
  run on the commit before Task 1 (`go test -json` of the main step, of
  `install.sh`'s step and of the load step, Vitest's and Playwright's
  JSON reports: five files), one line per test and result. A test is
  keyed by kind and name, not package (as `ac_coverage.py` counts); a run
  of 8 or more hex digits that no letter or digit touches is folded, so
  random slugs fold and `TestAC13ABadHeader…` keeps its AC id (re-check:
  the bare `[0-9a-fA-F]{8,}` folded `AC13ABad` away). About 10,500 Go
  lines, 1 MB. Open question 7 (answered: standing, plain text).
- **D9 — AC-83 is checked, not just done.** `TestAC83…` holds the README's
  Layout table to `go list` (every package named; every path in the first
  column exists) and the refactor's tickets to the decision: each not kept
  is `dropped`, with a row in the refactor plan's new Status table giving
  the reason.
- **D10 — VEIN-130 is dropped; its needed part lands in Tasks 3 and 4.**
  `cmd/vein-api` takes the TLS host policy from `App.Orgs`, starts the
  sweeper from `App.Trade` (Task 3) and keeps `wiring.New(pool)` as its one
  graph. The notifier and anonymiser keep their pool entry points: they are
  not moved.
- **D11 — CI runs the AC-82 comparison from Task 1** (re-check). Task
  1's ticket names AC-82, and CI's `coverage done` line fails a ticket
  whose AC has a skipped test, which `TestAC82` is in the main Go step
  without the run's results. So Task 1 adds `TestAC82TheBaselineTestsStillPass`
  to the Go step's exact `-skip`, a step of its own after Playwright that
  runs it on the five files, and the story's coverage line reading its
  JSON. Tasks 2 to 4 are then compared with the baseline on every push,
  not only by hand.

## What the kept tickets need from the dropped ones

| Kept | Needs | From | How this plan gives it |
|---|---|---|---|
| VEIN-116 (Task 1) | `internal/logging` and `internal/config` allowed (`platform/db` imports `logging`) | — (new since 2026-10-15) | listed in `notMoved` |
| VEIN-126 (Tasks 2, 4) | the services of org, track, shift types, people, RBAC, audit, notices, rosters and rules as ports | VEIN-118 to VEIN-124 | 9 ports onto the packages as they are; 26 one-line bridges (D3) |
| VEIN-126 (Task 4) | the notifier off `trade`'s pgx functions | VEIN-127 | `RemindDue`, `DigestDue` in `adapter/postgres/trade` (D6) |
| VEIN-129 (Task 3) | `App.<Context>` for every context the handlers call | VEIN-117 to VEIN-125 | handlers keep calling the packages not moved, with `c.pg` (D5) |
| VEIN-129 (Task 3) | the spreadsheets behind `Sheets` | VEIN-128 | not needed: the handlers import `sheet`, `staffimport`, `rosterimport`, `rosterexport` as today |
| VEIN-129 (Task 3) | reading the LINE channel without `platform/db` in the adapter | VEIN-125 | `line.ReadChannel`: `GetChannel` in a savepoint, moved from `settings.go` into `internal/line` |
| VEIN-129 (Task 3) | `cmd/vein-api` injecting `App`, its TLS policy on `App.Orgs`, the sweeper from `App.Trade` | VEIN-130 | done in Task 3 (D10) |
| VEIN-131 (Task 5) | the docs of the layout as built | VEIN-117 to VEIN-130 | only this plan's layout is described |

## Tasks and tickets

| # | Task | ACs | Deferred | Depends on | Ticket |
|---|---|---|---|---|---|
| 1 | Add the platform layer, the unit of work and the layer guard | AC-79, AC-83, AC-82 (part) | AC-82 → Task 5 (the story-end comparison) | Plan 4 done | VEIN-116 (reused) |
| 2 | Put trading behind its ports | AC-80 (part) | AC-80 → Task 4 (the split) | 1 | VEIN-126 (reused) |
| 3 | Move the HTTP adapter onto the services | AC-81 | — | 2 | VEIN-129 (reused; and VEIN-130's needed part) |
| 4 | Split trading into core and its PostgreSQL adapter | AC-80 | — | 3 | VEIN-159 |
| 5 | Update the docs and check the story in CI | AC-82 | — | 4 | VEIN-131 (reused) |

## File structure

```
src/server/
  cmd/vein-api/                  composition root (Task 3: App, TLS policy, sweeper)
    slim_story_line_test.go      CI's baseline step and this story's line (Tasks 1, 5)
    hospital_story_line_test.go  VEIN-151's pin learns the new -skip (Task 1)
  core/
    tenant/  tenant.go ids.go    Tx, UnitOfWork, ErrNotFound, CheckID (Task 1)
    tenant/tenanttest/           a Tx and UnitOfWork with no database (Task 1)
    app/app.go                   Services{UoW, Orgs, Health, Trade} (Tasks 1, 3)
    trade/                       trading's core: types, state, route, Service, ports (Task 4)
  adapter/
    httpapi/                     the JSON API, moved from internal/httpapi (Task 3)
    postgres/postgres.go         UnitOfWork, PGX (Task 1)
    postgres/testmain_test.go    its tests through testdb.Run (Task 1)
    postgres/directory.go        Directory over org.IDBySlug (Task 3)
    postgres/trade/              trading's SQL, its bridges, New, RemindDue, DigestDue (Task 4)
    postgres/trade/tradetest/    the facade tests call (Task 4)
  platform/
    db/                          moved from internal/db, plus tx.go (Task 1)
    testdb/                      moved from internal/testdb (Task 1)
  internal/
    wiring/wiring.go             New(pool) (Tasks 1, 3, 4)
    architecture/                the checks of AC-79 to AC-83 and testdata/baseline.txt (Tasks 1, 3, 4)
    line/channel.go              + ReadChannel (Task 3)
    trade/                       service.go, bridge.go (Task 2); gone in Task 4
    loadtest/                    builds the server with App (Task 3)
    …                            the 25 packages not moved, as they are
```

## Proof of no change

Every task ends with the same checks, in `src/server` unless said, with
CI's `-skip` (Task 1 adds `TestAC82TheBaselineTestsStillPass` to it):

```sh
gofmt -l . ; go vet ./...
go test -race -count=1 -json ./... \
  -skip '^(TestAC60InstallSh.*|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData|TestAC82TheBaselineTestsStillPass)$' > /tmp/go.json
VEIN_LOAD_TEST=1 go test -count=1 -v -run '^(TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$' \
  ./internal/loadtest/ 2>&1 | go tool test2json -p github.com/ChanatpakornS/Vein/src/server/internal/loadtest > /tmp/load.json
VEIN_TEST_RESULTS=/tmp/go.json:$B/test-results/install-sh.json:/tmp/load.json:$B/src/web/test-results/vitest.json:$B/src/web/test-results/playwright.json \
  go test -count=1 -run '^TestAC82' ./internal/architecture/
```

`$B` holds the result files the baseline was recorded from (Task 1, Step
1); `install.sh`'s tests need root, so the baseline's own file stands in
locally, and CI runs them. A task that touches `src/web` (Task 3) runs
`pnpm test:json` and `pnpm test:e2e` again and passes its own reports
instead. Expected: the suite passes; `TestAC82` passes both subtests; CI's
baseline step passes on the task's push (from Task 1). Before the story
gate, the M1 table: `python3 .claude/scripts/ac_coverage.py --story
docs/stories/2026-10-03-vein-m1-design.md --results …` (the five files)
has the same `| AC-` rows as on the baseline's files.

## Task 1: Add the platform layer, the unit of work and the layer guard

**Goal:** the refactor plan's Task 3 (platform, `core/tenant`, unit of
work, `core/app`, `internal/wiring`) with this story's guard in place of
its `legacy` list, the AC-82 baseline, its CI step (D11), this story's
coverage line and the AC-83 checks. No business code moves.

**ACs:** AC-79, AC-83; AC-82 in part (the baseline, its test and its CI
step; the story-end comparison and the whole-story check are Task 5's).
**Risk:** `InOrg` now passes a wrapper; `db.Tx.Begin` must
keep savepoints scoped (tested); the migrations change directory and must
keep their bytes (hash-checked); a package whose tests use the database
without `testdb.Run` fails (Plan 4). **Verified** whole on `a41e630` (see
Verification); the CI step **unverified** on GitHub Actions.

- [ ] **Step 1: Record the baseline.** Write
`internal/architecture/baseline_test.go` (below), then take the result
files of one full run on the commit this task branches from: the
`test-results` artifact of its green CI run
(`gh run download <run-id> -n test-results -D "$B"`, which holds
`test-results/go.json`, `test-results/install-sh.json`,
`test-results/load.json`, `src/web/test-results/vitest.json` and
`src/web/test-results/playwright.json`; **unverified**), or, without one,
the same five from a local run as CI's steps make them. Then, in
`src/server`:

```sh
mkdir -p internal/architecture/testdata
VEIN_TEST_RESULTS="$B/test-results/go.json:$B/test-results/install-sh.json:$B/test-results/load.json:$B/src/web/test-results/vitest.json:$B/src/web/test-results/playwright.json" \
  go test -count=1 -run '^TestAC82' ./internal/architecture/ -record-baseline -v   # "wrote N tests"
```

Check `grep -c '^fail' internal/architecture/testdata/baseline.txt` is 0:
the baseline is a green run. **Commit**
`test(server): record the baseline of every test result (AC-82)`.

```go
package architecture_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// recordBaseline writes testdata/baseline.txt from VEIN_TEST_RESULTS instead
// of comparing with it: run once, before the slim refactor's first ticket.
var recordBaseline = flag.Bool("record-baseline", false, "write testdata/baseline.txt from VEIN_TEST_RESULTS")

// baselineFile holds every test of the baseline run, one line per test and
// result: the result (pass, fail, skip), how many tests of that name had it,
// the test's kind (go, js) and its name.
const baselineFile = "testdata/baseline.txt"

// hex folds the random IDs and slugs some subtest names carry, so that two
// runs name the same test alike: a run of 8 or more hex digits that no
// letter or digit touches, so that a name such as TestAC13ABadHeader keeps
// its AC id.
var hex = regexp.MustCompile(`(^|[^0-9A-Za-z])[0-9a-fA-F]{8,}([^0-9A-Za-z]|$)`)

// m1AC matches an AC id of the M1 story (AC-01 to AC-62) in a test name, as
// .claude/scripts/ac_coverage.py reads one.
var m1AC = regexp.MustCompile(`(?:(?:^|[^A-Za-z])|Test)AC-?(0[1-9]|[1-5][0-9]|6[0-2])(?:[^0-9]|$)`)

// testKey is one test, by kind and name; a Go test's package is left out,
// as ac_coverage.py counts an AC by name only, so a test may move package.
type testKey struct{ kind, name string }

// tally is how many tests of one key had each result.
type tally map[string]int

// TestAC82TheBaselineTestsStillPass compares one run of every suite with the
// baseline taken before the slim refactor's first ticket (AC-82): each test
// that passed then passes now, as many times, and each test whose name
// carries an M1 AC has the very results it had, so the M1 AC coverage
// table, which counts results by AC, is unchanged. VEIN_TEST_RESULTS lists
// the run's result files, separated as PATH is: `go test -json` output and
// the Vitest and Playwright JSON reports. CI sets it; without it the test is
// skipped.
func TestAC82TheBaselineTestsStillPass(t *testing.T) {
	list := os.Getenv("VEIN_TEST_RESULTS")
	if list == "" {
		t.Skip("VEIN_TEST_RESULTS names no result files; CI's AC coverage step sets it")
	}
	now := map[testKey]tally{}
	for _, p := range filepath.SplitList(list) {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for k, results := range readResults(t, raw) {
			if now[k] == nil {
				now[k] = tally{}
			}
			for _, r := range results {
				now[k][r]++
			}
		}
	}
	if *recordBaseline {
		writeBaseline(t, now)
		return
	}
	base := readBaseline(t)
	t.Run("AC-82/every test that passed on the baseline passes", func(t *testing.T) {
		var lost []string
		for _, k := range slices.SortedFunc(maps.Keys(base), compareKeys) {
			if now[k]["pass"] < base[k]["pass"] {
				lost = append(lost, fmt.Sprintf("%s %s: passed %d times on the baseline; now %v", k.kind, k.name, base[k]["pass"], now[k]))
			}
		}
		for i, l := range lost {
			if i == 50 {
				t.Errorf("and %d more", len(lost)-i)
				break
			}
			t.Error(l)
		}
	})
	t.Run("AC-82/each test naming an M1 AC has its baseline results", func(t *testing.T) {
		keys := slices.Collect(maps.Keys(base))
		for k := range now {
			if _, ok := base[k]; !ok {
				keys = append(keys, k)
			}
		}
		for _, k := range slices.SortedFunc(slices.Values(keys), compareKeys) {
			if m1AC.MatchString(k.name) && !maps.Equal(base[k], now[k]) {
				t.Errorf("%s %s names an M1 AC: %v on the baseline, %v now", k.kind, k.name, base[k], now[k])
			}
		}
	})
}

func compareKeys(a, b testKey) int {
	if c := strings.Compare(a.kind, b.kind); c != 0 {
		return c
	}
	return strings.Compare(a.name, b.name)
}

// readResults returns each test's results in one result file: a Go test's
// final action per package, or a JS test's status, as pass, fail or skip.
func readResults(t *testing.T, raw []byte) map[testKey][]string {
	t.Helper()
	out := map[testKey][]string{}
	var doc struct {
		TestResults []struct {
			Name             string `json:"name"`
			AssertionResults []struct {
				FullName, Title, Status string
			} `json:"assertionResults"`
		} `json:"testResults"`
		Suites []pwSuite `json:"suites"`
	}
	if err := json.Unmarshal(raw, &doc); err == nil && (doc.TestResults != nil || doc.Suites != nil) {
		for _, f := range doc.TestResults {
			for _, a := range f.AssertionResults {
				name := a.FullName
				if name == "" {
					name = a.Title
				}
				r := map[string]string{"passed": "pass", "failed": "fail"}[a.Status]
				if r == "" {
					r = "skip"
				}
				k := testKey{"js", fold(webPath(f.Name) + " > " + name)}
				out[k] = append(out[k], r)
			}
		}
		for _, s := range doc.Suites {
			s.walk(webPath(cmpOr(s.File, s.Title)), nil, out)
		}
		return out
	}
	final := map[[2]string]string{} // (package, test) -> its last action
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var e struct{ Package, Test, Action string }
		if line := sc.Bytes(); len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &e) != nil {
			continue
		}
		if e.Test != "" && (e.Action == "pass" || e.Action == "fail" || e.Action == "skip") {
			final[[2]string{e.Package, e.Test}] = e.Action
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	for pt, a := range final {
		k := testKey{"go", fold(pt[1])}
		out[k] = append(out[k], a)
	}
	return out
}

// pwSuite is a suite of Playwright's JSON report.
type pwSuite struct {
	Title, File string
	Specs       []struct {
		Title string
		OK    bool
		Tests []struct{ Status string }
	}
	Suites []pwSuite
}

// walk records the result of each spec of s and its suites, as
// ac_coverage.py reads them: all skipped is skip, ok and not flaky is pass,
// anything else fail.
func (s pwSuite) walk(file string, titles []string, out map[testKey][]string) {
	for _, sp := range s.Specs {
		var statuses []string
		for _, x := range sp.Tests {
			statuses = append(statuses, x.Status)
		}
		r := "fail"
		switch {
		case len(statuses) > 0 && !slices.ContainsFunc(statuses, func(s string) bool { return s != "skipped" }):
			r = "skip"
		case sp.OK && !slices.Contains(statuses, "flaky"):
			r = "pass"
		}
		k := testKey{"js", fold(file + " > " + strings.Join(append(slices.Clone(titles), sp.Title), " "))}
		out[k] = append(out[k], r)
	}
	for _, c := range s.Suites {
		c.walk(file, append(slices.Clone(titles), c.Title), out)
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// fold replaces each hex run of name with <hex>, until none is left: a match
// takes the character after its run, which may start the next run.
func fold(name string) string {
	for {
		folded := hex.ReplaceAllString(name, "${1}<hex>${2}")
		if folded == name {
			return name
		}
		name = folded
	}
}

// webPath is a test file's path from src/web, the same on every machine:
// Vitest reports absolute paths, Playwright paths from its test directory.
func webPath(p string) string {
	p = filepath.ToSlash(p)
	if _, rest, ok := strings.Cut(p, "/src/web/"); ok {
		return rest
	}
	return p
}

func readBaseline(t *testing.T) map[testKey]tally {
	t.Helper()
	raw, err := os.ReadFile(baselineFile)
	if err != nil {
		t.Fatal(err)
	}
	base := map[testKey]tally{}
	for i, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		f := strings.SplitN(line, "\t", 4)
		var count int
		if len(f) == 4 {
			count, err = strconv.Atoi(f[1])
		}
		if len(f) != 4 || err != nil || count < 1 || !slices.Contains([]string{"pass", "fail", "skip"}, f[0]) {
			t.Fatalf("%s:%d: want <result>\\t<count>\\t<kind>\\t<name>, got %q", baselineFile, i+1, line)
		}
		k := testKey{f[2], f[3]}
		if base[k] == nil {
			base[k] = tally{}
		}
		base[k][f[0]] = count
	}
	return base
}

func writeBaseline(t *testing.T, now map[testKey]tally) {
	t.Helper()
	var b strings.Builder
	for _, k := range slices.SortedFunc(maps.Keys(now), compareKeys) {
		for _, r := range []string{"pass", "fail", "skip"} {
			if n := now[k][r]; n > 0 {
				fmt.Fprintf(&b, "%s\t%d\t%s\t%s\n", r, n, k.kind, k.name)
			}
		}
	}
	if err := os.WriteFile(baselineFile, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d tests to %s", len(now), baselineFile)
}
```

- [ ] **Step 2: Write the failing tests.** `internal/architecture/architecture_test.go`
(below; it replaces the refactor plan's A5 file and its `legacy` list),
`internal/architecture/docs_test.go` (below), and the refactor plan's
Task 3 Step 2 files `platform/db/tx_test.go` and
`adapter/postgres/postgres_test.go`, unchanged, and
`adapter/postgres/testmain_test.go` (Plan 4's form; without it
`testdb.New` fails both of `postgres_test.go`'s database tests):

```go
package postgres_test

import (
	"os"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/platform/testdb"
)

// The tests run in a database of their own, which testdb drops when they end.
func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
```

Expected before Step 3: `platform/db`, `adapter/postgres` and
`core/tenant` do not compile; `TestAC79TheLayersHold` names `internal/db`
and `internal/testdb`; `TestAC83TheLayoutTableIsTheLayout` names the
packages the table misses (`internal/architecture`, `internal/datefmt`,
`internal/logging`, `internal/rules`, `internal/trade`);
`TestAC83TheTicketsNotKeptAreDropped` already passes (Step 5 was done
at the design gate).

```go
// Package architecture_test holds src/server to its layers (AC-79; the plan
// docs/plans/2026-10-18-improvements-plan-5-slim-refactor.md): core imports
// no pgx, net/http, database/sql, excelize, adapter, platform or wiring; an
// adapter imports no other adapter; platform imports no adapter and no core
// but core/tenant; only cmd/vein-api, tests and test-support packages import
// internal/wiring; production code imports no test-support package; and a
// core function given a tenant.Tx never opens a unit of work. The packages
// the refactor did not move are listed by name in notMoved.
package architecture_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// module is src/server's module path.
const module = "github.com/ChanatpakornS/Vein/src/server"

// notMoved are the packages the slim refactor left where they were. They
// import as they always did, and core and the adapters may import them for
// their types and functions. The list is exact: a package under internal/
// that is in no layer and not listed here fails, and so does a name listed
// here that is no package.
var notMoved = []string{
	"internal/addrlimit", "internal/audit", "internal/auth", "internal/config",
	"internal/datefmt", "internal/eligibility", "internal/httpapi", "internal/line",
	"internal/line/linetest", "internal/loadtest", "internal/logging", "internal/names",
	"internal/notice", "internal/notify", "internal/org", "internal/pdpa",
	"internal/people", "internal/rbac", "internal/roster", "internal/rosterexport",
	"internal/rosterimport", "internal/rules", "internal/sheet", "internal/shifttype",
	"internal/staffimport", "internal/track", "internal/trade",
}

// goFile is what the rules look at: a package's production files, or its
// test files, with the package's directory relative to the module, a name
// for messages, and what those files import. syntax holds one of core's
// production files, parsed whole for the InOrg rule.
type goFile struct {
	pkg, path string
	test      bool
	imports   []string
	syntax    *ast.File
}

func TestAC79TheLayersHold(t *testing.T) {
	files, dirs := listModule(t, filepath.Join("..", ".."))
	for _, v := range violations(files, dirs, notMoved) {
		t.Error(v)
	}
}

// TestAC79TheLayerRulesRefuse feeds the rules files that break them, so a
// rule that stopped finding anything fails here rather than passing
// everywhere, and files that keep them, so a rule that grew too wide fails
// too. A refusal names the importing package and the import.
func TestAC79TheLayerRulesRefuse(t *testing.T) {
	src := func(body string) *ast.File {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+body, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	opens := src(`import "context"
func (s *S) Do(ctx context.Context, tx tenant.Tx) error { return s.uow.InOrg(ctx, "o", nil) }`)
	refused := []struct {
		name string
		f    goFile
		want []string // what the one violation must name
	}{
		{"core imports pgx", goFile{pkg: "core/trade", imports: []string{"github.com/jackc/pgx/v5"}},
			[]string{"core/trade", "github.com/jackc/pgx/v5"}},
		{"core imports net/http", goFile{pkg: "core/trade", imports: []string{"net/http"}},
			[]string{"core/trade", "net/http"}},
		{"core imports database/sql", goFile{pkg: "core/trade", imports: []string{"database/sql"}},
			[]string{"core/trade", "database/sql"}},
		{"core imports excelize", goFile{pkg: "core/trade", imports: []string{"github.com/xuri/excelize/v2"}},
			[]string{"core/trade", "github.com/xuri/excelize/v2"}},
		{"core imports an adapter", goFile{pkg: "core/trade", imports: []string{module + "/adapter/postgres/trade"}},
			[]string{"core/trade", "adapter/postgres/trade"}},
		{"core imports platform", goFile{pkg: "core/trade", imports: []string{module + "/platform/db"}},
			[]string{"core/trade", "platform/db"}},
		{"core imports the wiring", goFile{pkg: "core/app", imports: []string{module + "/internal/wiring"}},
			[]string{"core/app", "internal/wiring"}},
		{"a package not moved imports the wiring", goFile{pkg: "internal/notify", imports: []string{module + "/internal/wiring"}},
			[]string{"internal/notify", "internal/wiring"}},
		{"an adapter imports the wiring", goFile{pkg: "adapter/httpapi", imports: []string{module + "/internal/wiring"}},
			[]string{"adapter/httpapi", "internal/wiring"}},
		{"an adapter imports another", goFile{pkg: "adapter/httpapi", imports: []string{module + "/adapter/postgres"}},
			[]string{"adapter/httpapi", "adapter/postgres"}},
		{"production imports a test helper", goFile{pkg: "adapter/httpapi", imports: []string{module + "/platform/testdb"}},
			[]string{"adapter/httpapi", "platform/testdb"}},
		{"platform imports core", goFile{pkg: "platform/db", imports: []string{module + "/core/app"}},
			[]string{"platform/db", "core/app"}},
		{"platform imports an adapter", goFile{pkg: "platform/db", imports: []string{module + "/adapter/postgres"}},
			[]string{"platform/db", "adapter/postgres"}},
		{"a core function given a tenant.Tx opens a unit of work",
			goFile{pkg: "core/trade", path: "core/trade/x.go", syntax: opens}, []string{"core/trade/x.go", "Do", "InOrg"}},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			if c.f.path == "" {
				c.f.path = c.f.pkg
			}
			got := violations([]goFile{c.f}, nil, notMoved)
			if len(got) != 1 {
				t.Fatalf("violations = %q, want one", got)
			}
			for _, w := range c.want {
				if !strings.Contains(got[0], w) {
					t.Errorf("violation %q does not name %q", got[0], w)
				}
			}
		})
	}
	allowed := []struct {
		name string
		f    goFile
	}{
		{"core imports a package not moved", goFile{pkg: "core/trade", imports: []string{module + "/internal/roster"}}},
		{"core imports core and the standard library", goFile{pkg: "core/trade", imports: []string{module + "/core/tenant", "context"}}},
		{"core imports golang.org/x/crypto", goFile{pkg: "core/auth", imports: []string{"golang.org/x/crypto/argon2"}}},
		{"cmd/vein-api imports the wiring", goFile{pkg: "cmd/vein-api", imports: []string{module + "/internal/wiring"}}},
		{"a test imports the wiring", goFile{pkg: "adapter/httpapi", test: true, imports: []string{module + "/internal/wiring"}}},
		{"a test helper imports the wiring", goFile{pkg: "adapter/postgres/trade/tradetest", imports: []string{module + "/internal/wiring"}}},
		{"platform imports core/tenant", goFile{pkg: "platform/db", imports: []string{module + "/core/tenant"}}},
		{"an adapter imports platform and core", goFile{pkg: "adapter/postgres", imports: []string{module + "/platform/db", module + "/core/tenant"}}},
	}
	for _, c := range allowed {
		t.Run(c.name+" is allowed", func(t *testing.T) {
			c.f.path = c.f.pkg
			if got := violations([]goFile{c.f}, nil, notMoved); len(got) != 0 {
				t.Errorf("violations = %q, want none", got)
			}
		})
	}
	t.Run("a package outside the layers and not listed", func(t *testing.T) {
		got := violations(nil, []string{"internal/stray", "internal/org"}, []string{"internal/org"})
		if len(got) != 1 || !strings.Contains(got[0], "internal/stray") {
			t.Errorf("violations = %q, want one naming internal/stray", got)
		}
	})
	t.Run("a listed package that is gone", func(t *testing.T) {
		got := violations(nil, []string{"internal/org"}, []string{"internal/org", "internal/gone"})
		if len(got) != 1 || !strings.Contains(got[0], "internal/gone") {
			t.Errorf("violations = %q, want one naming internal/gone", got)
		}
	})
}

// listPackage is the part of `go list -json` the rules read.
type listPackage struct {
	ImportPath, Dir                    string
	GoFiles                            []string
	Imports, TestImports, XTestImports []string
}

// listModule lists every package of the module with `go list -e -json`,
// giving one goFile for each package's production files and one for its
// test files, and every package directory. Core's production files are
// parsed whole for the InOrg rule.
func listModule(t *testing.T, root string) (files []goFile, dirs []string) {
	t.Helper()
	cmd := exec.Command("go", "list", "-e", "-json", "./...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	fset := token.NewFileSet()
	for {
		var p listPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		pkg, ok := strings.CutPrefix(p.ImportPath, module+"/")
		if !ok {
			continue
		}
		if layer(pkg, nil) == "core" {
			for _, name := range p.GoFiles {
				f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				files = append(files, goFile{pkg: pkg, path: pkg + "/" + name, syntax: f})
			}
		}
		files = append(files,
			goFile{pkg: pkg, path: pkg, imports: p.Imports},
			goFile{pkg: pkg, path: pkg + " (tests)", test: true, imports: append(p.TestImports, p.XTestImports...)})
		dirs = append(dirs, pkg)
	}
	if len(files) == 0 {
		t.Fatal("go list found no package under " + root)
	}
	return files, dirs
}

// layer names the layer of a package directory relative to the module:
// core, adapter, platform, cmd, wiring, architecture, notMoved for a package
// listed in notMoved, or stray.
func layer(pkg string, notMoved []string) string {
	switch first, _, _ := strings.Cut(pkg, "/"); first {
	case "core", "adapter", "platform", "cmd":
		return first
	}
	switch {
	case pkg == "internal/wiring":
		return "wiring"
	case pkg == "internal/architecture":
		return "architecture"
	case slices.Contains(notMoved, pkg):
		return "notMoved"
	}
	return "stray"
}

// testSupport reports a package that exists for tests, such as
// internal/line/linetest or platform/testdb.
func testSupport(pkg string) bool {
	base := path.Base(pkg)
	return strings.HasSuffix(base, "test") || base == "testdb"
}

// violations returns one message for each import of files that breaks a
// rule, naming the importing package and the import, and one for each
// package directory of dirs outside the layers, and for each name of
// notMoved that dirs does not hold (when dirs is given).
func violations(files []goFile, dirs, notMoved []string) []string {
	var out []string
	bad := func(f goFile, im, why string) {
		out = append(out, fmt.Sprintf("%s imports %s: %s", f.path, im, why))
	}
	for _, f := range files {
		l := layer(f.pkg, notMoved)
		for _, im := range f.imports {
			rel, inModule := strings.CutPrefix(im, module+"/")
			std := !inModule && !strings.Contains(strings.SplitN(im, "/", 2)[0], ".")
			to := ""
			if inModule {
				to = layer(rel, notMoved)
			}
			switch {
			case f.test:
				// Tests wire real pieces together.
			case to == "wiring" && l != "cmd" && !testSupport(f.pkg):
				bad(f, im, "only cmd/vein-api, tests and test-support packages build on the wiring")
			case l == "notMoved":
				// Not moved: it imports as it always did.
			case inModule && testSupport(rel) && !testSupport(f.pkg):
				bad(f, im, "production code never imports a test-support package")
			case l == "core" && std:
				if im == "net/http" || strings.HasPrefix(im, "net/http/") || im == "database/sql" || strings.HasPrefix(im, "database/sql/") {
					bad(f, im, "only adapters speak HTTP or SQL")
				}
			case l == "core" && !inModule:
				if !strings.HasPrefix(im, "golang.org/x/crypto/") {
					bad(f, im, "core imports only the standard library, golang.org/x/crypto, core and the packages not moved")
				}
			case l == "core" && to != "core" && to != "notMoved":
				bad(f, im, "core imports only the standard library, golang.org/x/crypto, core and the packages not moved")
			case l == "adapter" && to == "adapter":
				if a, b := strings.Split(f.pkg, "/")[1], strings.Split(rel, "/")[1]; a != b {
					bad(f, im, "an adapter reaches another only through a core port")
				}
			case l == "platform" && (to == "adapter" || to == "core" && rel != "core/tenant"):
				bad(f, im, "platform imports no adapter, and of core only core/tenant")
			}
		}
		if l == "core" && f.syntax != nil {
			for _, fn := range opensInsideTx(f.syntax) {
				bad(f, "InOrg", fn+" takes a tenant.Tx and calls InOrg: a service given a transaction runs in it")
			}
		}
	}
	for _, d := range dirs {
		if layer(d, notMoved) == "stray" {
			out = append(out, d+": a package in no layer and not listed in notMoved")
		}
	}
	if dirs != nil {
		for _, p := range notMoved {
			if !slices.Contains(dirs, p) {
				out = append(out, p+": listed in notMoved, but there is no such package")
			}
		}
	}
	return out
}

// opensInsideTx names the functions of f that take a tenant.Tx and call a
// method named InOrg, which opens a second transaction beside the caller's.
func opensInsideTx(f *ast.File) []string {
	var names []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !takesTx(fn.Type.Params) {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "InOrg" {
					names = append(names, fn.Name.Name)
					return false
				}
			}
			return true
		})
	}
	return names
}

func takesTx(params *ast.FieldList) bool {
	for _, p := range params.List {
		if sel, ok := p.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Tx" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "tenant" {
				return true
			}
		}
	}
	return false
}
```

```go
package architecture_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repo is the repository's root, from this package's directory.
var repo = filepath.Join("..", "..", "..", "..")

// refactorPlan is the structure refactor plan of 2026-10-15, whose status
// table says what became of each of its tickets.
const refactorPlan = "docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md"

// notKept are the refactor plan's tickets the slim refactor dropped; kept are
// those it carried on (docs/plans/2026-10-18-improvements-plan-5-slim-refactor.md).
var (
	notKept = []string{"VEIN-117", "VEIN-118", "VEIN-119", "VEIN-120", "VEIN-121", "VEIN-122",
		"VEIN-123", "VEIN-124", "VEIN-125", "VEIN-127", "VEIN-128", "VEIN-130"}
	kept = []string{"VEIN-114", "VEIN-115", "VEIN-116", "VEIN-126", "VEIN-129", "VEIN-131"}
)

// backticked matches a `code span`.
var backticked = regexp.MustCompile("`([^`]+)`")

// TestAC83TheLayoutTableIsTheLayout holds src/server/README.md's Layout
// table to the module as it stands (AC-83): it names every package, and
// every path in its first column exists.
func TestAC83TheLayoutTableIsTheLayout(t *testing.T) {
	_, dirs := listModule(t, filepath.Join("..", ".."))
	rows := tableAfter(t, filepath.Join("..", "..", "README.md"), "## Layout")
	named := map[string]bool{}
	for _, cells := range rows {
		for i, cell := range cells {
			for _, m := range backticked.FindAllStringSubmatch(cell, -1) {
				p := strings.TrimSuffix(m[1], "/")
				named[p] = true
				if _, err := os.Stat(filepath.Join("..", "..", p)); i == 0 && err != nil {
					t.Errorf("the Layout table names %s, which does not exist", p)
				}
			}
		}
	}
	for _, d := range dirs {
		if !named[d] {
			t.Errorf("the Layout table does not name the package %s", d)
		}
	}
}

// TestAC83TheTicketsNotKeptAreDropped holds the refactor's tickets to what
// the slim refactor decided (AC-83): each one not kept is dropped, and the
// refactor plan's status table gives the reason; each one kept is not.
func TestAC83TheTicketsNotKeptAreDropped(t *testing.T) {
	status := map[string][]string{} // ticket id -> the status table's cells
	for _, cells := range tableAfter(t, filepath.Join(repo, refactorPlan), "## Status") {
		status[strings.Trim(cells[0], " `")] = cells
	}
	for _, id := range slices.Concat(notKept, kept) {
		dropped := slices.Contains(notKept, id)
		if got := ticketStatus(t, id); (got == "dropped") != dropped {
			t.Errorf("%s has status %q; dropped: %v", id, got, dropped)
		}
		cells, ok := status[id]
		switch {
		case !ok:
			t.Errorf("the refactor plan's status table has no row for %s", id)
		case dropped && (len(cells) < 4 || cells[2] != "dropped" || cells[3] == ""):
			t.Errorf("the refactor plan's status row for %s = %q, want | id | title | dropped | reason |", id, cells)
		case !dropped && len(cells) > 2 && cells[2] == "dropped":
			t.Errorf("the refactor plan's status table drops %s, which the slim refactor kept", id)
		}
	}
}

// tableAfter returns the cells of each body row of the first Markdown table
// after heading in file, trimmed.
func tableAfter(t *testing.T, file, heading string) [][]string {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }() // opened for reading only
	var rows [][]string
	found, inTable := false, false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case !found:
			found = line == heading
		case strings.HasPrefix(line, "|"):
			inTable = true
			cells := strings.Split(strings.Trim(line, "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			if strings.Trim(cells[0], "-: ") == "" {
				continue // the separator row
			}
			rows = append(rows, cells)
		case inTable:
			return rows[1:] // past the header row
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 {
		t.Fatalf("%s has no table after %q", file, heading)
	}
	return rows[1:]
}

// ticketStatus returns the status the front matter of ticket id gives.
func ticketStatus(t *testing.T, id string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(repo, "docs", "ticket", id+"-*.md"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("ticket %s: %d files, %v", id, len(paths), err)
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	front, _, _ := strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---\n")
	for _, line := range strings.Split(front, "\n") {
		if v, ok := strings.CutPrefix(line, "status:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
```

- [ ] **Step 3: Move the platform**, in `src/server` — the refactor plan's
Task 3 Step 3 with `gofmt` added:

```sh
M=github.com/ChanatpakornS/Vein/src/server
sha256sum internal/db/migrations/*.sql | sed 's#internal/db/#platform/db/#' > /tmp/migrations.sha256
mkdir -p platform && git mv internal/db platform/db && git mv internal/testdb platform/testdb
grep -rl --include=*.go "$M/internal/db\"\|$M/internal/testdb\"" . \
  | xargs sed -i "s#$M/internal/db\"#$M/platform/db\"#; s#$M/internal/testdb\"#$M/platform/testdb\"#"
sed -i 's#"\.\./db/migrations/0011_staff_id_case.sql"#"../../platform/db/migrations/0011_staff_id_case.sql"#' internal/people/staffid_test.go
sed -i 's#`shasum -a 256 internal/db/migrations/<file>`#`shasum -a 256 platform/db/migrations/<file>`#' platform/db/migration_pins_test.go
sha256sum -c /tmp/migrations.sha256 && gofmt -w .
```

- [ ] **Step 4: Add the core and adapter pieces**: the refactor plan's
Task 3 Step 4, unchanged — `core/tenant/tenant.go`, `core/tenant/ids.go`,
`core/tenant/tenanttest/tenanttest.go`, `platform/db/ids.go`,
`platform/db/tx.go`, the `platform/db/db.go` edits (`ErrNotFound` is
`tenant.ErrNotFound`; `InOrg` passes `&Tx{Tx: tx, orgID: orgID}`),
`adapter/postgres/postgres.go`, `core/app/app.go` (`Services{UoW}`) and
`internal/wiring/wiring.go` (`New(pool)` with the `UoW`). One change to
the `db.go` diff (re-check): `db.go` now imports `internal/logging`, so
`core/tenant`'s import goes into that group, before it:

```go
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
```

- [x] **Step 5: Mark the refactor's tickets and plan.** Done by the
orchestrator at the design gate on 2026-10-18 (AC-83 says "when the
story's plan is approved"): the twelve tickets of "Tickets to drop" are
`status: dropped`, and the refactor plan has the status note of "The
refactor plan's status note" below, before its `## Decisions`. The
developer only checks they are there.

- [ ] **Step 6: Write the Layout table.** In `src/server/README.md`, replace
the Layout table with rows for every package (`TestAC83TheLayoutTableIsTheLayout`
names any it misses), adding to today's rows: `cmd/vein-api` (it builds the
services once and injects them), `core/tenant` (with `tenanttest`),
`core/app`, `adapter/postgres`, `platform/db` (it was `internal/db`),
`platform/db/migrations`, `platform/testdb`, `internal/wiring` ("only
`cmd/vein-api`, tests and test-support packages import it"),
`internal/architecture` ("Tests only: the layer guard (AC-79), the baseline
of passing tests (AC-82) and this table's check (AC-83)"), and the four
today's table misses: `internal/trade`, `internal/rules`, `internal/datefmt`,
`internal/logging`. Keep `compose.yaml`, `dev/initdb`, and the rows of
`internal/addrlimit` and `internal/loadtest`. In the Test database section
(Plan 4's, which names `internal/testdb` three times), the tenancy rules,
the migration notes and the API rules, change paths only (`internal/db` →
`platform/db`, `internal/testdb` → `platform/testdb`); the strings
`TestAC76CIAndTheREADMEDescribeTheSameTestDatabases` reads hold no path.

- [ ] **Step 7: Check this story in CI (D11).** In `.github/workflows/ci.yml`:
the Go tests step's comment and `-skip`, a new step after "Playwright on
the build", and in the AC coverage step the baseline's results for this
story and its line (verified: the pin tests below, VEIN-069's, VEIN-132's
and VEIN-151's pass on it; **unverified** on GitHub Actions). The step
keeps the status with `if …; then status=0; else status=$?; fi`, as the
install.sh step does: `TestVEIN069QATheCheckJobRunsEveryContributorCheck`
allows one `|| status=$?` in the job.

```diff
-          # install.sh's tests need root, and the load test a runner of its
-          # own: the next steps run them, so they are left out here rather
-          # than recorded as skipped.
-          go test -race -count=1 -json ./... -skip '^(TestAC60InstallSh.*|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$' > ../../test-results/go.json || status=$?
+          # install.sh's tests need root, the load test a runner of its
+          # own, and the baseline's comparison every suite's results: later
+          # steps run them, so they are left out here rather than recorded
+          # as skipped.
+          go test -race -count=1 -json ./... -skip '^(TestAC60InstallSh.*|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData|TestAC82TheBaselineTestsStillPass)$' > ../../test-results/go.json || status=$?
@@ after "Playwright on the build"
           pnpm test:e2e
+      - name: The baseline's tests still pass (AC-82)
+        # Every test that passed on the run before the slim refactor's
+        # first ticket still passes, and each test naming an M1 AC has its
+        # baseline results (src/server/internal/architecture/testdata/
+        # baseline.txt), read from this run's five result files. The Go
+        # tests step leaves the comparison out; its JSON is for the AC
+        # coverage step.
+        if: ${{ !cancelled() }}
+        working-directory: src/server
+        run: |
+          r=$GITHUB_WORKSPACE/test-results w=$GITHUB_WORKSPACE/src/web/test-results
+          results="$r/go.json:$r/install-sh.json:$r/load.json:$w/vitest.json:$w/playwright.json"
+          if VEIN_TEST_RESULTS="$results" go test -count=1 -json -run '^TestAC82TheBaselineTestsStillPass$' \
+            ./internal/architecture/ > "$r/baseline.json"; then status=0; else status=$?; fi
+          jq -r 'select(.Action == "output") | .Output' "$r/baseline.json"
+          exit "$status"
@@ in coverage(), after the load test's results
               set -- "$@" --results "$PWD/test-results/load.json"
             fi
+            # The baseline's comparison only the slim-refactor story reads
+            # (AC-82).
+            if [ "$story" = docs/stories/2026-10-18-slim-refactor.md ]; then
+              set -- "$@" --results "$PWD/test-results/baseline.json"
+            fi
@@ the story lines
           coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1
+          coverage done docs/stories/2026-10-18-slim-refactor.md || status=1
```

(After Plan 4's Task 7 the upkeep line reads `coverage all`; the new
line goes after it either way.) `cmd/vein-api/hospital_story_line_test.go`,
VEIN-151's pin of the exact `-skip`, learns the new name:

```diff
-	if !strings.Contains(vein151Step(t, "Go tests"), `-skip '^(TestAC60InstallSh.*|`+loadTests+`)$'`) {
-		t.Error("VEIN-151/the Go tests step does not skip exactly install.sh's tests and the two load tests")
+	if !strings.Contains(vein151Step(t, "Go tests"), `-skip '^(TestAC60InstallSh.*|`+loadTests+`|TestAC82TheBaselineTestsStillPass)$'`) {
+		t.Error("VEIN-151/the Go tests step does not skip exactly install.sh's tests, the two load tests and the baseline's comparison")
```

and `cmd/vein-api/slim_story_line_test.go` pins the rest (verified):

```go
package main

import (
	"regexp"
	"strings"
	"testing"
)

// slimStory is the slim refactor's story, as CI's AC coverage step names it.
const slimStory = "docs/stories/2026-10-18-slim-refactor.md"

// AC-82: CI compares every run with the baseline taken before the slim
// refactor's first ticket. The Go tests step leaves the comparison out,
// since it skips without the run's results; a step of its own, after
// Playwright and before the AC coverage step, runs it on the run's five
// result files and keeps its JSON; and the slim-refactor story's one
// coverage line reads that JSON.
func TestAC82CIComparesEveryRunWithTheBaseline(t *testing.T) {
	const name = "The baseline's tests still pass (AC-82)"
	if skip := vein151SkipPattern(t); !skip.MatchString("TestAC82TheBaselineTestsStillPass") {
		t.Errorf("AC-82/the Go tests step's -skip %q does not leave out TestAC82TheBaselineTestsStillPass", skip)
	}
	step := vein151Step(t, name)
	for _, want := range []string{
		`if: ${{ !cancelled() }}`,
		`working-directory: src/server`,
		`results="$r/go.json:$r/install-sh.json:$r/load.json:$w/vitest.json:$w/playwright.json"`,
		`if VEIN_TEST_RESULTS="$results" go test -count=1 -json -run '^TestAC82TheBaselineTestsStillPass$' \`,
		`./internal/architecture/ > "$r/baseline.json"; then status=0; else status=$?; fi`,
		`exit "$status"`,
	} {
		if !strings.Contains(step, want) {
			t.Errorf("AC-82/the baseline step lacks %s", want)
		}
	}
	job := ciJob(t, readCIWorkflow(t), "check")
	at := func(step string) int { return strings.Index(job, "\n      - name: "+step+"\n") }
	if pw, b, cov := at("Playwright on the build"), at(name), at("AC coverage"); pw < 0 || b < pw || cov < b {
		t.Error("AC-82/the baseline step does not run after Playwright and before the AC coverage step")
	}
	if !strings.Contains(coverageStepScript(t), `--results "$PWD/test-results/baseline.json"`) {
		t.Error("AC-82/the AC coverage step does not read the baseline step's results")
	}
	story := regexp.QuoteMeta(slimStory)
	if n := len(regexp.MustCompile(`(?m)^\s*coverage (?:done|all) `+story+` \|\| status=1$`).FindAllString(job, -1)); n != 1 {
		t.Errorf("AC-82/%d coverage lines for the slim-refactor story, want 1", n)
	}
}
```

- [ ] **Step 8: Check** as "Proof of no change", and
`go test -count=1 -run 'VEIN069|VEIN132|VEIN151|AC82CI|AC76' ./cmd/vein-api/`.
Expected new tests only:
`TestAC79TheLayersHold`, `TestAC79TheLayerRulesRefuse` (24 subtests),
`TestAC82TheBaselineTestsStillPass` (in CI's step of its own; skipped
locally without `VEIN_TEST_RESULTS`), `TestAC82CIComparesEveryRunWithTheBaseline`,
the two `TestAC83…`, and the refactor plan's four (`TestInOrgGivesATxOfItsOrganisation`,
`TestPGXRefusesATransactionItDidNotOpen`,
`TestUnitOfWorkCommitsOrRollsBackWhatFnDid`,
`TestUnitOfWorkReturnsARefusalAtCommitWrapped`). **Commit**
`refactor(server): add the platform layer, the unit of work and the layer guard`.

## Task 2: Put trading behind its ports

**Goal:** `internal/trade` has a `Service` over `Store`, `Directory`, the
`UoW` and nine ports onto the packages not moved; every use case is a
`Service` method; every old function is a one-line wrapper over it, so no
caller changes. **AC:** AC-80 in part (the service runs on ports; the
split is Task 4). **Risk:** the lock order `state.go` documents (the
organisation, then the shift, then the listing; D20 of M1 Plan 8) must stay
the order of the port calls, and every `KeepsWrites` refusal must keep its
writes; the AC-52 concurrency tests prove both. A nil `*rules.Checker` in a
`RuleChecker` would not be nil: the bridge returns a nil interface on error.
**Verified:** the files below, `PostVacancy` (re-checked on `a41e630`:
`service.go`, the whole `bridge.go`, `PostVacancy` with its helpers
`lowestRank`, `beforeCutoff` and `record` as methods, and the in-memory
test; the vacancy tests pass) and the sweep (at `bd1329d`); the other 32
functions follow the recipe and are **unverified** until this task runs.

- [ ] **Step 1: Write `internal/trade/service.go`** (verified):

```go
package trade

import (
	"context"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// Store is trade's own data: listings, requests, decisions and their views,
// read and written in the caller's transaction.
type Store interface {
	// InsertListing writes an open listing of shift shiftID in a savepoint;
	// a second active listing of the shift is ErrAlreadyListed.
	InsertListing(ctx context.Context, tx tenant.Tx, shiftID string, kind Kind, by string, onTop int, reason string) (Listing, error)
}

// Directory finds organisations across organisations.
type Directory interface {
	// DueOrgs returns the organisations with a listing due to expire at now.
	DueOrgs(ctx context.Context, now time.Time) ([]string, error)
}

// Orgs is what trade needs of the organisation: internal/org's functions.
type Orgs interface {
	LockOrg(ctx context.Context, tx tenant.Tx) error
	LoadTree(ctx context.Context, tx tenant.Tx) (*org.Tree, error)
	Get(ctx context.Context, tx tenant.Tx) (org.Org, error)
	GetSettings(ctx context.Context, tx tenant.Tx) (org.Settings, error)
}

// Rosters is what trade needs of rosters and shifts: internal/roster's
// functions.
type Rosters interface {
	Find(ctx context.Context, tx tenant.Tx, unitID string, m roster.Month) (roster.Roster, error)
	Get(ctx context.Context, tx tenant.Tx, id string) (roster.Roster, error)
	GetShift(ctx context.Context, tx tenant.Tx, id string) (roster.Shift, error)
	LockShift(ctx context.Context, tx tenant.Tx, id string) (roster.Shift, error)
	Hand(ctx context.Context, tx tenant.Tx, id, fromID, holderID string, at time.Time) (roster.Shift, error)
	ListedIn(ctx context.Context, tx tenant.Tx, ids []string) ([]roster.Listed, error)
	AddVacancy(ctx context.Context, tx tenant.Tx, r roster.Roster, s roster.NewShift) (roster.Shift, error)
	Touch(ctx context.Context, tx tenant.Tx, id string, revision int) (roster.Roster, error)
}

// Rules is what trade needs of the work rules: internal/rules' functions.
type Rules interface {
	NewChecker(ctx context.Context, tx tenant.Tx) (RuleChecker, error)
	Rows(ctx context.Context, tx tenant.Tx, trackID string) ([]rules.Row, error)
	TrackProfile(ctx context.Context, tx tenant.Tx, trackID string) (rules.Profile, error)
}

// RuleChecker checks trades in the transaction it was made in: the methods
// of internal/rules' Checker that trade calls.
type RuleChecker interface {
	Reset()
	Tree() *org.Tree
	Zone() *time.Location
	CutoffHours() int
	Check(ctx context.Context, req rules.Request) (rules.Report, error)
	Preload(ctx context.Context, personID string, from, to time.Time) error
	PreloadSchedules(ctx context.Context, personIDs []string, from, to time.Time) error
	PreloadShifts(ctx context.Context, ids []string) error
	PreloadPeople(ctx context.Context, ids []string) error
	Person(ctx context.Context, id string) (people.Person, error)
}

// People reads people: internal/people's functions.
type People interface {
	Get(ctx context.Context, tx tenant.Tx, id string) (people.Person, error)
	List(ctx context.Context, tx tenant.Tx) ([]people.Person, error)
	ByIDs(ctx context.Context, tx tenant.Tx, ids []string) ([]people.Person, error)
}

// Roles reads who holds which permission: internal/rbac's functions.
type Roles interface {
	GrantsOf(ctx context.Context, tx tenant.Tx, personID string) (rbac.Grants, error)
	HoldersOf(ctx context.Context, tx tenant.Tx, p rbac.Permission) ([]rbac.Holder, error)
}

// Notices queues notices and digests: internal/notice's functions.
type Notices interface {
	About(ctx context.Context, tx tenant.Tx, kind notice.Kind, shiftID string, personIDs []string) (int, error)
	Digest(ctx context.Context, tx tenant.Tx, personID string, shiftIDs []string) (bool, error)
	DigestSent(ctx context.Context, tx tenant.Tx, personID, date string, until time.Time) error
	LockDueDigests(ctx context.Context, tx tenant.Tx, date, clock string) ([]notice.DueDigest, error)
	RosterChanged(ctx context.Context, tx tenant.Tx, shiftID string, personIDs []string) (int, error)
	SpendDigestDay(ctx context.Context, tx tenant.Tx, now time.Time) (int, error)
}

// ShiftTypes reads shift types: internal/shifttype's functions.
type ShiftTypes interface {
	Get(ctx context.Context, tx tenant.Tx, id string) (shifttype.Type, error)
}

// Tracks reads tracks and their ranks: internal/track's functions.
type Tracks interface {
	List(ctx context.Context, tx tenant.Tx) ([]track.Track, error)
}

// Auditor records an event in the caller's transaction: internal/audit's
// functions.
type Auditor interface {
	Record(ctx context.Context, tx tenant.Tx, actor audit.Actor, ev audit.Event) error
}

// Deps are what a Service needs; every one is required.
type Deps struct {
	UoW        tenant.UnitOfWork
	Directory  Directory
	Store      Store
	Orgs       Orgs
	Rosters    Rosters
	Rules      Rules
	People     People
	Roles      Roles
	Notices    Notices
	ShiftTypes ShiftTypes
	Tracks     Tracks
	Audit      Auditor
}

// Service is trading's use cases, over its ports.
type Service struct{ d Deps }

// NewService returns the Service over d. It panics if d lacks a dependency,
// a wiring bug that must surface when the server starts.
func NewService(d Deps) *Service {
	if d.UoW == nil || d.Directory == nil || d.Store == nil || d.Orgs == nil || d.Rosters == nil || d.Rules == nil ||
		d.People == nil || d.Roles == nil || d.Notices == nil || d.ShiftTypes == nil || d.Tracks == nil || d.Audit == nil {
		panic("trade.NewService: every dependency is required")
	}
	return &Service{d: d}
}
```

- [ ] **Step 2: Write `internal/trade/bridge.go`**: one bridge per port
method, each the package's function on `postgres.PGX(tx)`, the
compile-time assertions, `OverPostgres` and `std` (verified whole):

```go
package trade

import (
	"context"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/adapter/postgres"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// The bridges below are trade's ports onto the packages the slim refactor
// did not move: each method is that package's function, given the pgx.Tx
// behind the caller's tenant.Tx.

type orgs struct{}

func (orgs) LockOrg(ctx context.Context, tx tenant.Tx) error {
	return org.LockOrg(ctx, postgres.PGX(tx))
}
func (orgs) LoadTree(ctx context.Context, tx tenant.Tx) (*org.Tree, error) {
	return org.LoadTree(ctx, postgres.PGX(tx))
}
func (orgs) Get(ctx context.Context, tx tenant.Tx) (org.Org, error) {
	return org.Get(ctx, postgres.PGX(tx))
}
func (orgs) GetSettings(ctx context.Context, tx tenant.Tx) (org.Settings, error) {
	return org.GetSettings(ctx, postgres.PGX(tx))
}

type rosters struct{}

func (rosters) Find(ctx context.Context, tx tenant.Tx, unitID string, m roster.Month) (roster.Roster, error) {
	return roster.Find(ctx, postgres.PGX(tx), unitID, m)
}
func (rosters) Get(ctx context.Context, tx tenant.Tx, id string) (roster.Roster, error) {
	return roster.Get(ctx, postgres.PGX(tx), id)
}
func (rosters) GetShift(ctx context.Context, tx tenant.Tx, id string) (roster.Shift, error) {
	return roster.GetShift(ctx, postgres.PGX(tx), id)
}
func (rosters) LockShift(ctx context.Context, tx tenant.Tx, id string) (roster.Shift, error) {
	return roster.LockShift(ctx, postgres.PGX(tx), id)
}
func (rosters) Hand(ctx context.Context, tx tenant.Tx, id, fromID, holderID string, at time.Time) (roster.Shift, error) {
	return roster.Hand(ctx, postgres.PGX(tx), id, fromID, holderID, at)
}
func (rosters) ListedIn(ctx context.Context, tx tenant.Tx, ids []string) ([]roster.Listed, error) {
	return roster.ListedIn(ctx, postgres.PGX(tx), ids)
}
func (rosters) AddVacancy(ctx context.Context, tx tenant.Tx, r roster.Roster, s roster.NewShift) (roster.Shift, error) {
	return roster.AddVacancy(ctx, postgres.PGX(tx), r, s)
}
func (rosters) Touch(ctx context.Context, tx tenant.Tx, id string, revision int) (roster.Roster, error) {
	return roster.Touch(ctx, postgres.PGX(tx), id, revision)
}

type workRules struct{}

// NewChecker returns rules.NewChecker's Checker, or a nil RuleChecker, not a
// nil *rules.Checker in one, on error.
func (workRules) NewChecker(ctx context.Context, tx tenant.Tx) (RuleChecker, error) {
	c, err := rules.NewChecker(ctx, postgres.PGX(tx))
	if err != nil {
		return nil, err
	}
	return c, nil
}
func (workRules) Rows(ctx context.Context, tx tenant.Tx, trackID string) ([]rules.Row, error) {
	return rules.Rows(ctx, postgres.PGX(tx), trackID)
}
func (workRules) TrackProfile(ctx context.Context, tx tenant.Tx, trackID string) (rules.Profile, error) {
	return rules.TrackProfile(ctx, postgres.PGX(tx), trackID)
}

type staff struct{}

func (staff) Get(ctx context.Context, tx tenant.Tx, id string) (people.Person, error) {
	return people.Get(ctx, postgres.PGX(tx), id)
}
func (staff) List(ctx context.Context, tx tenant.Tx) ([]people.Person, error) {
	return people.List(ctx, postgres.PGX(tx))
}
func (staff) ByIDs(ctx context.Context, tx tenant.Tx, ids []string) ([]people.Person, error) {
	return people.ByIDs(ctx, postgres.PGX(tx), ids)
}

type roles struct{}

func (roles) GrantsOf(ctx context.Context, tx tenant.Tx, personID string) (rbac.Grants, error) {
	return rbac.GrantsOf(ctx, postgres.PGX(tx), personID)
}
func (roles) HoldersOf(ctx context.Context, tx tenant.Tx, p rbac.Permission) ([]rbac.Holder, error) {
	return rbac.HoldersOf(ctx, postgres.PGX(tx), p)
}

type notices struct{}

func (notices) About(ctx context.Context, tx tenant.Tx, kind notice.Kind, shiftID string, personIDs []string) (int, error) {
	return notice.About(ctx, postgres.PGX(tx), kind, shiftID, personIDs)
}
func (notices) Digest(ctx context.Context, tx tenant.Tx, personID string, shiftIDs []string) (bool, error) {
	return notice.Digest(ctx, postgres.PGX(tx), personID, shiftIDs)
}
func (notices) DigestSent(ctx context.Context, tx tenant.Tx, personID, date string, until time.Time) error {
	return notice.DigestSent(ctx, postgres.PGX(tx), personID, date, until)
}
func (notices) LockDueDigests(ctx context.Context, tx tenant.Tx, date, clock string) ([]notice.DueDigest, error) {
	return notice.LockDueDigests(ctx, postgres.PGX(tx), date, clock)
}
func (notices) RosterChanged(ctx context.Context, tx tenant.Tx, shiftID string, personIDs []string) (int, error) {
	return notice.RosterChanged(ctx, postgres.PGX(tx), shiftID, personIDs)
}
func (notices) SpendDigestDay(ctx context.Context, tx tenant.Tx, now time.Time) (int, error) {
	return notice.SpendDigestDay(ctx, postgres.PGX(tx), now)
}

type shiftTypes struct{}

func (shiftTypes) Get(ctx context.Context, tx tenant.Tx, id string) (shifttype.Type, error) {
	return shifttype.Get(ctx, postgres.PGX(tx), id)
}

type tracks struct{}

func (tracks) List(ctx context.Context, tx tenant.Tx) ([]track.Track, error) {
	return track.List(ctx, postgres.PGX(tx))
}

type auditor struct{}

func (auditor) Record(ctx context.Context, tx tenant.Tx, actor audit.Actor, ev audit.Event) error {
	return audit.Record(ctx, postgres.PGX(tx), actor, ev)
}

// sqlStore is Store over trade's SQL.
type sqlStore struct{}

func (sqlStore) InsertListing(ctx context.Context, tx tenant.Tx, shiftID string, kind Kind, by string, onTop int, reason string) (Listing, error) {
	return insertListing(ctx, postgres.PGX(tx), shiftID, kind, by, onTop, reason)
}

// directory is Directory over the application role's pool.
type directory struct{ pool *db.AppPool }

func (d directory) DueOrgs(ctx context.Context, now time.Time) ([]string, error) {
	return DueOrgs(ctx, d.pool, now)
}

// The bridges answer for the ports they stand behind.
var (
	_ Orgs        = orgs{}
	_ Rosters     = rosters{}
	_ Rules       = workRules{}
	_ RuleChecker = (*rules.Checker)(nil)
	_ People      = staff{}
	_ Roles       = roles{}
	_ Notices     = notices{}
	_ ShiftTypes  = shiftTypes{}
	_ Tracks      = tracks{}
	_ Auditor     = auditor{}
	_ Store       = sqlStore{}
	_ Directory   = directory{}
)

// OverPostgres returns the Service over PostgreSQL and the application
// role's pool, as vein-api wires it. A method that takes a tenant.Tx never
// touches the pool, so std passes nil.
func OverPostgres(pool *db.AppPool) *Service {
	return NewService(Deps{UoW: postgres.UnitOfWork{Pool: pool}, Directory: directory{pool}, Store: sqlStore{},
		Orgs: orgs{}, Rosters: rosters{}, Rules: workRules{}, People: staff{}, Roles: roles{}, Notices: notices{},
		ShiftTypes: shiftTypes{}, Tracks: tracks{}, Audit: auditor{}})
}

// std is the Service the old tx-taking functions run.
var std = OverPostgres(nil)
```

- [ ] **Step 3: Convert each use case** — `PostVacancy` shows the form
(verified):

```go
// PostVacancy … (its doc comment, unchanged)
func PostVacancy(ctx context.Context, tx pgx.Tx, posterID string, v Vacancy, now time.Time) (Listing, roster.Shift, error) {
	return std.PostVacancy(ctx, db.Scope(tx), posterID, v, now)
}

// PostVacancy is the package's PostVacancy, in tx: its checks, their order
// and its errors are the same, and each read or write of another package is
// a port's.
func (s *Service) PostVacancy(ctx context.Context, tx tenant.Tx, posterID string, v Vacancy, now time.Time) (Listing, roster.Shift, error) {
	if err := tenant.CheckID(posterID); err != nil {
		return Listing{}, roster.Shift{}, fmt.Errorf("poster: %w", err)
	}
	…
	if err := s.d.Orgs.LockOrg(ctx, tx); err != nil {
```

For each of the 33 functions that take a `pgx.Tx` (`ActiveFor`,
`ActiveForShifts`, `Approve`, `Approvers`, `BackToDraft`, `Cancel`,
`Candidates`, `Deactivated`, `DigestDue`, `ExpireDue`, `Get`, `GetRequest`,
`MakeRequest`, `MineOf`, `OpenFor`, `OpenUnchecked`, `PendingTakes`,
`PendingTakesOf`, `Pick`, `PostVacancy`, `Preview`, `QueuePage`,
`Reassign`, `Reject`, `Release`, `RemindDue`, `Requests`, `Review`,
`ShiftsChanged`, `TogglesFor`, `Trades`, `TradesOf`, `Withdraw`;
`PostVacancy` is done) and the unexported helpers they call, the
checker's `prepare` and the queue's reads among them:
the body moves to a method of the same name with `tx tenant.Tx`; a call
into a package not moved becomes `s.d.<Port>.<Func>(ctx, tx, …)`; a block
of trading's own SQL becomes a `Store` method (add it to `Store` and to
`sqlStore`, whose body is the old block on `postgres.PGX(tx)`, scanners and
error mappings whole); `db.CheckID` and `db.ErrNotFound` become
`tenant.`'s; a local `s` (a shift, often) becomes `sh`, as the receiver is
`s`; `checker` holds a `RuleChecker`. The old function stays, its doc
comment unchanged, as `return std.X(ctx, db.Scope(tx), …)`. The pure
functions (`InReach`, `KeepsWrites`, `Next`, `RequestRefused`, `Route`)
stay as they are, and so do the pure helpers the four internal tests
(`open_`, `queue_`, `remind_`, `route_internal_test.go`) call, such as
`queuedOf`. A test-variant `export_test.go` helper that calls an
unexported function now a method (`CheckFor`, `NewCheckerFor`,
`CloseListing`, `CloseRequest`, `PickRequest`, `WriteDecision`, `Hand`,
`WriteReassignment`, `RemindOne`, `RemindDueFailing`, `DigestDueFailing`)
calls it through `std` with `db.Scope(tx)`, its closures taking a
`tenant.Tx`; its signature stays, so no test changes.

- [ ] **Step 4: Move the sweep onto the `UoW` and the `Directory`**
(verified): `Sweep`, `SweepOrgs`, `StartSweeper` and `sweepOnce` become
methods that call `s.d.Directory.DueOrgs` and `s.d.UoW.InOrg` (with
`s.ExpireDue(ctx, tx, now)` inside); a nil `due` is
`s.d.Directory.DueOrgs`; the pool functions stay as wrappers,
`return OverPostgres(pool).Sweep(ctx, now)`; `DueOrgs(ctx, pool, now)`
keeps its SQL and backs `directory`.

- [ ] **Step 5: Add the in-memory test**
`internal/trade/vacancy_service_test.go` (verified):

```go
package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/core/tenant/tenanttest"
	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// The IDs of the in-memory organisation.
const (
	memRoot   = "00000000-0000-4000-8000-000000000001"
	memWard   = "00000000-0000-4000-8000-000000000002"
	memPoster = "00000000-0000-4000-8000-000000000003"
)

// memory is one organisation in memory: each fake port answers from it and
// writes to it, as the PostgreSQL ones answer from and write to the database.
type memory struct {
	status   roster.Status
	shifts   []roster.NewShift
	touched  int
	listings []trade.Listing
	events   []audit.Event
}

// The fakes below are the ports over one memory.
type (
	memOrgs    struct{ *memory }
	memRosters struct {
		*memory
		trade.Rosters // the calls a vacancy does not make: they panic
	}
	memStore struct{ *memory }
	memAudit struct{ *memory }
)

func (memOrgs) LockOrg(context.Context, tenant.Tx) error { return nil }
func (memOrgs) LoadTree(context.Context, tenant.Tx) (*org.Tree, error) {
	return org.NewTree([]org.Unit{{ID: memRoot, Name: "Hospital", Boundary: true}, {ID: memWard, ParentID: memRoot, Name: "Ward 5A"}})
}
func (memOrgs) Get(context.Context, tenant.Tx) (org.Org, error) {
	return org.Org{ID: "org", TimeZone: "Asia/Bangkok", RootUnitID: memRoot}, nil
}
func (memOrgs) GetSettings(context.Context, tenant.Tx) (org.Settings, error) {
	return org.Settings{TradeCutoffHours: 24, DefaultLanguage: "th"}, nil
}

func (m memRosters) Find(_ context.Context, _ tenant.Tx, unitID string, mo roster.Month) (roster.Roster, error) {
	return roster.Roster{ID: "roster", UnitID: unitID, Month: mo, Status: m.status, Revision: 3}, nil
}
func (m memRosters) AddVacancy(_ context.Context, _ tenant.Tx, r roster.Roster, s roster.NewShift) (roster.Shift, error) {
	m.shifts = append(m.shifts, s)
	return roster.Shift{ID: "shift", RosterID: r.ID, UnitID: r.UnitID, Date: s.Date, StartsAt: s.StartsAt}, nil
}
func (m memRosters) Touch(_ context.Context, _ tenant.Tx, id string, revision int) (roster.Roster, error) {
	m.touched++
	return roster.Roster{ID: id, Revision: revision + 1}, nil
}

func (m memStore) InsertListing(_ context.Context, _ tenant.Tx, shiftID string, kind trade.Kind, by string, _ int, _ string) (trade.Listing, error) {
	l := trade.Listing{ID: "listing", ShiftID: shiftID, Kind: kind, ListedBy: by, State: trade.Open}
	m.listings = append(m.listings, l)
	return l, nil
}
func (m memAudit) Record(_ context.Context, _ tenant.Tx, _ audit.Actor, ev audit.Event) error {
	m.events = append(m.events, ev)
	return nil
}

type memTypes struct{}

func (memTypes) Get(context.Context, tenant.Tx, string) (shifttype.Type, error) {
	return shifttype.Type{ID: "type", Code: "ช", TrackID: "nursing", Start: 8 * 60, Length: 8 * 60}, nil
}

type memTracks struct{}

func (memTracks) List(context.Context, tenant.Tx) ([]track.Track, error) {
	return []track.Track{{ID: "nursing", Name: "Nursing", Ranks: []track.Rank{{ID: "rn", Name: "RN", Level: 1}}}}, nil
}

func memService(m *memory) *trade.Service {
	// A port a vacancy does not use is a nil one inside a struct: a call to it
	// panics.
	return trade.NewService(trade.Deps{UoW: struct{ tenant.UnitOfWork }{}, Directory: struct{ trade.Directory }{},
		Store: memStore{m}, Orgs: memOrgs{m}, Rosters: memRosters{memory: m}, Rules: struct{ trade.Rules }{},
		People: struct{ trade.People }{}, Roles: struct{ trade.Roles }{}, Notices: struct{ trade.Notices }{},
		ShiftTypes: memTypes{}, Tracks: memTracks{}, Audit: memAudit{m}})
}

// TestAC80TheServiceRunsOnPortsInMemory runs a trading use case with no
// database: its rules are the core's, and every read and write is a port's.
func TestAC80TheServiceRunsOnPortsInMemory(t *testing.T) {
	v := trade.Vacancy{UnitID: memWard, Date: "2026-11-10", TypeID: "type"}
	t.Run("AC-80/a vacancy is added at the lowest rank, listed and recorded", func(t *testing.T) {
		m := &memory{status: roster.StatusPublished}
		now := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
		l, s, err := memService(m).PostVacancy(context.Background(), tenanttest.Tx{Org: "org"}, memPoster, v, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.shifts) != 1 || m.shifts[0].MinRankID != "rn" || m.touched != 1 {
			t.Errorf("shifts %+v, touched %d; want one at the lowest rank, the roster touched once", m.shifts, m.touched)
		}
		if l.Kind != trade.KindVacancy || l.ShiftID != s.ID || len(m.events) != 1 || m.events[0].Action != "vacancy.posted" {
			t.Errorf("listing %+v, events %+v", l, m.events)
		}
	})
	t.Run("AC-80/a draft roster is refused before anything is written", func(t *testing.T) {
		m := &memory{status: roster.StatusDraft}
		_, _, err := memService(m).PostVacancy(context.Background(), tenanttest.Tx{Org: "org"}, memPoster, v, time.Now())
		if !errors.Is(err, trade.ErrNotPublished) {
			t.Fatalf("err = %v, want ErrNotPublished", err)
		}
		if len(m.shifts)+m.touched+len(m.listings)+len(m.events) != 0 {
			t.Errorf("a refused vacancy wrote: %+v", m)
		}
	})
}
```

- [ ] **Step 6: Check** as "Proof of no change"; also
`grep -n 'pgx\.' internal/trade/*.go | grep -v _test` lists only the
wrappers' signatures, `bridge.go`'s `sqlStore` and the store's SQL. New
tests: `TestAC80TheServiceRunsOnPortsInMemory` and its two subtests.
**Commit** `refactor(server): put trading behind its ports`.

## Task 3: Move the HTTP adapter onto the services

**Goal:** `internal/httpapi` is `adapter/httpapi`; it takes `App
*app.Services`, opens one unit of work per request through it, calls
trading's service with the request's `tenant.Tx` and the packages not
moved with the same transaction as a `pgx.Tx`, imports no platform
package and runs no SQL; `cmd/vein-api` injects the services. **AC:**
AC-81. **Risk:** a handler that ran SQL itself, or a second unit of work,
fails the checks below; the web app's generator reads the contract's new
path. **Verified** on a prototype of Task 2 (at `bd1329d` whole; re-checked
on `a41e630` with only `PostVacancy` through the service: see
Verification). `openapi.json`'s description still says
"internal/httpapi's TestRoutesMatchTheContract"; it is left as it is, since
a change to the contract's text is a change to the API's published
document, and `schema.ts` does not carry it.

- [ ] **Step 1: Write the failing tests.**
`internal/architecture/httpapi_test.go` and
`adapter/httpapi/uow_test.go` (below, after the move); in
`architecture_test.go`, the HTTP adapter's platform rule and its case:

```go
		{"the HTTP adapter imports platform", goFile{pkg: "adapter/httpapi", imports: []string{module + "/platform/db"}},
			[]string{"adapter/httpapi", "platform/db"}},
```

```go
			case l == "adapter" && to == "platform" && strings.Split(f.pkg, "/")[1] != "postgres":
				bad(f, im, "only the PostgreSQL adapter uses platform; the others reach the database through core's ports")
```

(the `case` goes before `case l == "adapter" && to == "adapter":`), and
drop `"internal/httpapi"` from `notMoved` (26 names left).

```go
package architecture_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// httpAdapter is the HTTP adapter's package directory.
const httpAdapter = "adapter/httpapi"

// unitOfWorkOpeners are the only functions of the HTTP adapter that open a
// unit of work: serve, once per request, and confirmLink, which records a
// LINE link in a transaction of its own after the request's has committed,
// so that none is held while LINE is called.
var unitOfWorkOpeners = []string{"serve", "confirmLink"}

// TestAC81TheHTTPAdapterRunsNoSQLOfItsOwn type-checks the HTTP adapter's
// production files and fails on every use there of a function or method of
// pgx or database/sql (AC-81): the adapter hands the request's transaction
// to the services and the packages not moved, which run the SQL.
func TestAC81TheHTTPAdapterRunsNoSQLOfItsOwn(t *testing.T) {
	for _, u := range typedUses(t, filepath.Join("..", ".."), httpAdapter, runsSQLItself) {
		t.Error(u)
	}
}

// TestAC81OneUnitOfWorkPerRequest fails when a function of the HTTP adapter
// other than unitOfWorkOpeners calls InOrg (AC-81).
func TestAC81OneUnitOfWorkPerRequest(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob(filepath.Join("..", "..", httpAdapter, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range inOrgCallers(f) {
			if !slices.Contains(unitOfWorkOpeners, fn) {
				t.Errorf("%s: %s opens a unit of work; only %v may", name, fn, unitOfWorkOpeners)
			}
		}
	}
}

// TestAC81TheHTTPRulesRefuse plants what the two rules above refuse, so a
// rule that stopped finding anything fails here.
func TestAC81TheHTTPRulesRefuse(t *testing.T) {
	t.Run("AC-81/a handler that runs SQL", func(t *testing.T) {
		got := typedUsesIn(t, httpAdapter, runsSQLItself, `package x
import ("context"; "github.com/jackc/pgx/v5")
func handle(ctx context.Context, tx pgx.Tx) error { _, err := tx.Exec(ctx, "DELETE FROM shifts"); return err }`)
		if len(got) != 1 || !strings.Contains(got[0], "Exec") {
			t.Errorf("uses = %q, want the one Exec", got)
		}
	})
	t.Run("AC-81/a handler that passes the transaction on", func(t *testing.T) {
		got := typedUsesIn(t, httpAdapter, runsSQLItself, `package x
import ("context"; "github.com/jackc/pgx/v5")
func handle(ctx context.Context, tx pgx.Tx, read func(context.Context, pgx.Tx) error) error { return read(ctx, tx) }`)
		if len(got) != 0 {
			t.Errorf("uses = %q, want none", got)
		}
	})
	t.Run("AC-81/a handler that opens a second unit of work", func(t *testing.T) {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", `package x
func (c *call) handle() error { return c.srv.App.UoW.InOrg(c.ctx, c.orgID, nil) }`, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := inOrgCallers(f); !slices.Equal(got, []string{"handle"}) {
			t.Errorf("callers = %q, want handle", got)
		}
	})
}

// inOrgCallers names the functions of f that call a method or function
// named InOrg.
func inOrgCallers(f *ast.File) []string {
	var names []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "InOrg" {
					names = append(names, fn.Name.Name)
					return false
				}
			}
			return true
		})
	}
	return names
}

// usesRule picks the functions and methods a package must not use, and says
// why.
type usesRule struct {
	flags func(*types.Func) bool
	why   string
}

// runsSQLItself is AC-81's rule: a function or method of pgx or
// database/sql, which runs SQL itself.
var runsSQLItself = usesRule{
	flags: func(fn *types.Func) bool { return sqlPackage(fn.Pkg().Path()) },
	why:   "which runs SQL; a service or a package not moved runs it",
}

func sqlPackage(path string) bool {
	return strings.HasPrefix(path, "github.com/jackc/pgx/") || path == "database/sql"
}

// typedUses type-checks the production files of package dir pkg of the
// module at root against the export data `go list -export` gives, and
// returns each use there of a function or method rule flags.
func typedUses(t *testing.T, root, pkg string, rule usesRule) []string {
	t.Helper()
	exports, self := exportData(t, root, "./"+pkg)
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range self.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(self.Dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return checkUses(t, fset, self.ImportPath, files, exports, rule)
}

// typedUsesIn is typedUses for a package of one file, src, which imports
// only what package dir like imports.
func typedUsesIn(t *testing.T, like string, rule usesRule, src string) []string {
	t.Helper()
	exports, _ := exportData(t, filepath.Join("..", ".."), "./"+like)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return checkUses(t, fset, "x", []*ast.File{f}, exports, rule)
}

func checkUses(t *testing.T, fset *token.FileSet, path string, files []*ast.File, exports map[string]string, rule usesRule) []string {
	t.Helper()
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		f := exports[path]
		if f == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(f)
	})}
	if _, err := conf.Check(path, fset, files, info); err != nil {
		t.Fatal(err)
	}
	var uses []string
	for id, obj := range info.Uses {
		if fn, ok := obj.(*types.Func); ok && fn.Pkg() != nil && rule.flags(fn) {
			uses = append(uses, fmt.Sprintf("%s: uses %s.%s, %s", fset.Position(id.Pos()), fn.Pkg().Name(), fn.Name(), rule.why))
		}
	}
	slices.Sort(uses)
	return uses
}

// exportData builds pattern's package and its dependencies with
// `go list -deps -export` and returns the export data file of each by
// import path, and the package pattern names itself.
func exportData(t *testing.T, root, pattern string) (map[string]string, listPackage) {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-export", "-json=ImportPath,Dir,Export,GoFiles", pattern)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	exports := map[string]string{}
	var last listPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct {
			listPackage
			Export string
		}
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		last = p.listPackage // -deps lists the package itself last
	}
	return exports, last
}
```

- [ ] **Step 2: Move the package**, in `src/server`:

```sh
M=github.com/ChanatpakornS/Vein/src/server
mkdir -p adapter && git mv internal/httpapi adapter/httpapi
grep -rl --include=*.go "$M/internal/httpapi\"" . | xargs sed -i "s#$M/internal/httpapi\"#$M/adapter/httpapi\"#"
sed -i 's#filepath.Join("\.\.", "rosterimport", "\*\.go")#filepath.Join("..", "..", "internal", "rosterimport", "*.go")#' adapter/httpapi/texts_test.go
gofmt -w .
```

and in `cmd/vein-api/vein112_qa_acceptance_test.go`, the two files it
reads become `"adapter/httpapi/pdpa.go"` and `"internal/pdpa/pdpa.go"`,
joined to `filepath.Join("..", "..", f)`, with its message's paths.

- [ ] **Step 3: Put the services in `Deps`.** `core/app/app.go` and
`adapter/postgres/directory.go` (verified):

```go
// Package app names Vein's use cases: one service per business context, and
// the unit of work that scopes a request to one organisation. internal/wiring
// builds it, cmd/vein-api injects it into the driving adapters, and they call
// it. It is a plain struct, not a container.
package app

import (
	"context"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// Services are the use cases the driving adapters call.
type Services struct {
	// UoW opens one organisation's transaction, which every service method
	// that takes a tenant.Tx then runs in.
	UoW tenant.UnitOfWork
	// Orgs finds organisations outside any one's transaction.
	Orgs Directory
	// Health tells whether the database answers.
	Health Pinger
	// Trade is trading.
	Trade *trade.Service
}

// Directory finds an organisation by its address, across organisations.
type Directory interface {
	// IDBySlug returns the ID of the organisation whose address is slug, or
	// an error wrapping tenant.ErrNotFound.
	IDBySlug(ctx context.Context, slug string) (string, error)
}

// Pinger tells whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}
```

```go
package postgres

import (
	"context"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// Directory finds organisations on the application role's pool, outside any
// one's transaction, through org.IDBySlug.
type Directory struct {
	Pool *db.AppPool
}

// IDBySlug is org.IDBySlug on d.Pool.
func (d Directory) IDBySlug(ctx context.Context, slug string) (string, error) {
	return org.IDBySlug(ctx, d.Pool, slug)
}
```

`internal/wiring/wiring.go` (verified):

```go
// Package wiring builds Vein's services over PostgreSQL by constructor
// injection: the graph cmd/vein-api injects into its adapters, and the one
// tests run. Only cmd/vein-api, tests and test-support packages import it.
package wiring

import (
	"github.com/ChanatpakornS/Vein/src/server/adapter/postgres"
	"github.com/ChanatpakornS/Vein/src/server/core/app"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
	"github.com/ChanatpakornS/Vein/src/server/platform/db"
)

// New returns the services over pool, the application role's. A service
// method that takes a tenant.Tx never touches the pool, so a test that only
// calls those may pass nil.
func New(pool *db.AppPool) *app.Services {
	return &app.Services{
		UoW:    postgres.UnitOfWork{Pool: pool},
		Orgs:   postgres.Directory{Pool: pool},
		Health: pool,
		Trade:  trade.OverPostgres(pool),
	}
}
```

`internal/line/channel.go` gains (verified):

```go
// ReadChannel is GetChannel in a savepoint of tx, so that a failed read
// leaves tx usable: the HTTP adapter reads the channel this way on its way
// to deciding which LINE Login to use.
func ReadChannel(ctx context.Context, tx pgx.Tx) (Channel, error) {
	var ch Channel
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		ch, err = GetChannel(ctx, sp)
		return err
	})
	return ch, err
}
```

In `adapter/httpapi` (verified): `Deps.App *app.Services` replaces `Pool`;
`newServer` panics `"httpapi.NewServer: App, with every service, and
BaseDomain are required"` when `App`, any of its fields or `BaseDomain` is
missing; `channelOf: line.ReadChannel`, and `settings.go`'s savepoint
around it goes (`lineProvider` reads `own, err := c.srv.channelOf(c.ctx, c.pg)`;
the two tests that replace `channelOf` with a failing read touch no
transaction, and pass); `healthz(d.App.Health)`; `orgOf` returns
`s.App.Orgs.IDBySlug(ctx, slug)`; `call` gets two fields,
`tx tenant.Tx // the request's transaction, as the services take it` and
`pg pgx.Tx // the same transaction, as the packages not moved take it`;
`serve` and `confirmLink` open the unit of work:

```go
	err = s.App.UoW.InOrg(ctx, orgID, func(tx tenant.Tx) error {
		var err error
		if c.tx, c.pg, err = scoped(tx); err != nil {
			return err
		}
		st, b, err := c.run()
```

```go
// scoped returns tx, the unit of work's transaction, as the services take it
// and as the packages not moved take it: postgres.UnitOfWork hands one that
// is both. Any other is a wiring bug, returned as an error.
func scoped(tx tenant.Tx) (tenant.Tx, pgx.Tx, error) {
	pg, ok := tx.(pgx.Tx)
	if !ok {
		return nil, nil, fmt.Errorf("httpapi: the unit of work's transaction, a %T, is no pgx.Tx", tx)
	}
	return tx, pg, nil
}
```

After `InOrg`, `c.tx = nil` becomes `c.tx, c.pg = nil, nil`.
`confirmLink` opens its own the same way, the closure's first line
`defer func() { c.tx, c.pg = nil, nil }()`, and `line.Link` takes `c.pg`
where it took the closure's `tx`. Then, in this order (re-check: the
other order turns the service calls back into `c.pg`): every call to one
of trading's 33 functions that took a `pgx.Tx` (Task 2's list; today the
adapter calls 23 of them) becomes `c.srv.App.Trade.X(c.ctx, c.tx, …)`
(`v.c.` likewise); every other `(c.ctx, c.tx` and `(v.c.ctx, v.c.tx,`
becomes `c.pg`; `db.ErrNotFound` and `db.CheckID` become `tenant.`'s
(paging's key checks in `people.go` and `roles.go` among them), and the
adapter's production files drop `platform/db`. `server.go`'s `db.Ping` is
its parameter, not the package. In the tests (`adapter/httpapi` and
`internal/loadtest`'s `answers_test.go` and `load_test.go`), `Deps{Pool: X,`
becomes `Deps{App: wiring.New(X),`; `c.tx.Exec(` and `(c.ctx, c.tx` become
`c.pg`'s (`body_test.go`, `dispatch_test.go`, `session_test.go`);
`signin_limit_test.go`'s `d.Pool, d.BaseDomain = testdb.New(t), testBaseDomain`
becomes `d.App, d.BaseDomain = wiring.New(testdb.New(t)), testBaseDomain`;
and `decisions_test.go`'s `call` literal gets `tx: db.Scope(tx), pg: tx`.
`cmd/vein-api/main.go`, as Plan 4's Task 4 leaves it (`serveAt` with
`now`): `deps.Pool = pool` becomes `deps.App = wiring.New(pool)` (the
`deps.Now = now` after it stays), `serverDeps` sets `App: wiring.New(pool)`,
`serveTLS`'s host policy calls `deps.App.Orgs.IDBySlug(ctx, slug)` (the
`internal/org` import goes), and the sweeper starts as
`deps.App.Trade.StartSweeper(jobsCtx, every, now, nil, slog.Default())`,
on `serveAt`'s clock as Plan 4 made it.

```go
package httpapi

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/core/tenant"
	"github.com/ChanatpakornS/Vein/src/server/internal/wiring"
)

// countingUoW counts the units of work opened through it.
type countingUoW struct {
	tenant.UnitOfWork
	n atomic.Int32
}

func (u *countingUoW) InOrg(ctx context.Context, orgID string, fn func(tenant.Tx) error) error {
	u.n.Add(1)
	return u.UnitOfWork.InOrg(ctx, orgID, fn)
}

// TestAC81EachRequestRunsInOneUnitOfWork counts the units of work a request
// opens (AC-81): one for a request to an organisation, the trading service's
// calls and the reads of the packages not moved inside it, and none for the
// health check or an unknown organisation.
func TestAC81EachRequestRunsInOneUnitOfWork(t *testing.T) {
	tr := setUpTrading(t)
	app := wiring.New(tr.pool)
	uow := &countingUoW{UnitOfWork: app.UoW}
	app.UoW = uow
	srv := newServer(Deps{App: app, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: tr.clock.Now}, routes)
	ann := &client{t: t, h: srv, host: tr.host, cookies: tr.annC.cookies}
	stranger := &client{t: t, h: srv, host: "nobody." + testBaseDomain, cookies: map[string]*http.Cookie{}}
	for _, c := range []struct {
		name         string
		c            *client
		method, path string
		body         any
		status       int
		want         int32
	}{
		{"AC-81/the health check opens none", ann, http.MethodGet, "/healthz", nil, http.StatusOK, 0},
		{"AC-81/an unknown organisation opens none", stranger, http.MethodGet, "/api/v1/session", nil, http.StatusNotFound, 0},
		{"AC-81/a trade panel opens one", ann, http.MethodGet, "/api/v1/shifts/" + tr.annShift.ID + "/trade", nil, http.StatusOK, 1},
		{"AC-81/a release opens one", ann, http.MethodPost, "/api/v1/shifts/" + tr.annShift.ID + "/release", map[string]any{"reason": "Family"}, http.StatusCreated, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			uow.n.Store(0)
			c.c.mustDo(c.method, c.path, c.body, c.status)
			if got := uow.n.Load(); got != c.want {
				t.Errorf("%s %s opened %d units of work, want %d", c.method, c.path, got, c.want)
			}
		})
	}
}
```

- [ ] **Step 4: Point the web app at the contract's new path** (verified:
`pnpm format:check`, `lint`, `typecheck`, `check:api` pass), in `src/web`:

```sh
sed -i 's#src/server/internal/httpapi/#src/server/adapter/httpapi/#g; s#\.\./\.\./server/internal/httpapi/openapi\.json#../../server/adapter/httpapi/openapi.json#' \
  scripts/api-types.mjs scripts/check-export.mjs src/lib/api/schema.ts
sed -i 's#`\.\./server/internal/httpapi/openapi\.json`#`../server/adapter/httpapi/openapi.json`#' README.md
sed -i 's#internal/httpapi/line\.go#adapter/httpapi/line.go#' src/features/account/LinkLineScreen.tsx
pnpm exec prettier --write README.md && pnpm check:api
```

- [ ] **Step 5: Update the Layout table**: `adapter/httpapi` replaces
`internal/httpapi` ("…Each request runs in one unit of work; it calls
trading's service, and the packages not moved, with the same transaction;
it runs no SQL of its own"); add `adapter/postgres`'s `Directory`.

- [ ] **Step 6: Check** as "Proof of no change", with fresh Vitest and
Playwright reports. New tests: `TestAC81TheHTTPAdapterRunsNoSQLOfItsOwn`,
`TestAC81OneUnitOfWorkPerRequest`, `TestAC81TheHTTPRulesRefuse` (3),
`TestAC81EachRequestRunsInOneUnitOfWork` (4) and the guard's new case.
**Commit** `refactor(server): move the HTTP adapter onto the services`.

## Task 4: Split trading into core and its PostgreSQL adapter

**Goal:** `core/trade` holds trading's types, state machine, routing,
`Service` and ports, with no SQL; `adapter/postgres/trade` holds its SQL,
the bridges, `New(pool)` and the notifier's two entry points;
`adapter/postgres/trade/tradetest` gives tests the 37 old functions.
**AC:** AC-80. **Risk:** an import cycle (the facade imports the wiring,
which imports the adapter, which imports the core): the core's own tests
must stay external (`package trade_test`) except `export_test.go` and the
four internal tests of pure code (`open_`, `queue_`, `remind_`,
`route_internal_test.go`), which import no adapter and whose functions
(`queuedOf` and the like) stay in the core;
`go-reroute.py` must not touch the core's production files. **Unverified**
but for the test-variant mechanism (a scratch module: an external test
calling a method `export_test.go` defines, on a `*Service` built by a
facade over the adapter, compiles and runs).

- [ ] **Step 1: Write the failing test** `internal/architecture/trade_test.go`
(verified, re-checked on `a41e630`: its rule refuses and allows as below,
and finds 363 uses in today's `internal/trade` with Task 2's bridges):

```go
package architecture_test

import (
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// tradeCore is trading's core package directory.
const tradeCore = "core/trade"

// runsSQLAnywhere is AC-80's rule: a function or method that runs SQL, of
// pgx or database/sql, or one whose signature takes or returns a type of
// pgx, database/sql or platform, as a package not moved does that is given
// a pgx.Tx.
var runsSQLAnywhere = usesRule{
	flags: func(fn *types.Func) bool {
		if sqlPackage(fn.Pkg().Path()) {
			return true
		}
		sig := fn.Type().(*types.Signature)
		for _, vars := range []*types.Tuple{sig.Params(), sig.Results()} {
			for v := range vars.Variables() {
				s := types.TypeString(v.Type(), nil)
				if strings.Contains(s, "github.com/jackc/pgx/") || strings.Contains(s, "database/sql.") ||
					strings.Contains(s, module+"/platform/") {
					return true
				}
			}
		}
		return false
	},
	why: "which runs SQL; trading's SQL runs in adapter/postgres/trade, behind core/trade's ports",
}

// TestAC80TheTradingCoreRunsNoSQL type-checks core/trade's production files
// and fails on every use of a function or method that runs SQL (AC-80):
// trading's core calls its ports, and adapter/postgres/trade runs the SQL.
func TestAC80TheTradingCoreRunsNoSQL(t *testing.T) {
	for _, u := range typedUses(t, filepath.Join("..", ".."), tradeCore, runsSQLAnywhere) {
		t.Error(u)
	}
}

// TestAC80TheTradingRuleRefuses plants what the rule refuses and what it
// allows.
func TestAC80TheTradingRuleRefuses(t *testing.T) {
	like := "internal/roster" // imports pgx, org and shifttype, as a planted file needs
	t.Run("AC-80/core calls a package not moved with a transaction", func(t *testing.T) {
		got := typedUsesIn(t, like, runsSQLAnywhere, `package x
import ("context"; "github.com/ChanatpakornS/Vein/src/server/internal/org")
func lock(ctx context.Context) error { return org.LockOrg(ctx, nil) }`)
		if len(got) != 1 || !strings.Contains(got[0], "org.LockOrg") {
			t.Errorf("uses = %q, want the one org.LockOrg", got)
		}
	})
	t.Run("AC-80/core calls a pure function of a package not moved", func(t *testing.T) {
		got := typedUsesIn(t, like, runsSQLAnywhere, `package x
import "github.com/ChanatpakornS/Vein/src/server/internal/org"
func tree(units []org.Unit) (*org.Tree, error) { return org.NewTree(units) }`)
		if len(got) != 0 {
			t.Errorf("uses = %q, want none", got)
		}
	})
}
```

- [ ] **Step 2: Split the package**, in `src/server`:
`git mv internal/trade core/trade`; then move into
`adapter/postgres/trade` (`package trade`, imported as `tradepg`) every
`Store` method's body (`sqlStore` → `Store`), the bridges of `bridge.go`,
and `DueOrgs`'s SQL as the method of `Directory{Pool *db.AppPool}` (it was
`directory`); `OverPostgres` becomes `New(pool *db.AppPool) *trade.Service`. Add there the notifier's entry points:

```go
// RemindDue is trade.Service.RemindDue on a pgx transaction, which the
// notifier's loop holds.
func RemindDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	return New(nil).RemindDue(ctx, db.Scope(tx), now)
}
```

and `DigestDue` likewise. In `core/trade`, delete `std`, the wrappers and
`bridge.go`; `export_test.go`'s eleven tx-taking helpers (Task 2, Step 3)
become methods on `*Service` (`func (s *Service) CheckFor(ctx
context.Context, tx tenant.Tx, …)`, `NewCheckerFor` returning its
`*Checker`, the `…Failing` ones with closures on `tenant.Tx`), and its two
`var`s, `RollbackOnly` and the `Checker` type with its `Check`, `Reset` and
`Prepare` stay as they are. `core/trade` must now
import neither pgx nor platform (the guard says so).

- [ ] **Step 3: Write the facade** `adapter/postgres/trade/tradetest/tradetest.go`:
`var svc = wiring.New(nil).Trade`, and for each of the 31 tx functions
`func X(ctx context.Context, tx pgx.Tx, …) … { return svc.X(ctx, db.Scope(tx), …) }`
(the 33 of Task 2, Step 3),
for `Sweep`, `SweepOrgs` and `StartSweeper` `return tradepg.New(pool).X(…)`,
for `DueOrgs` `return tradepg.Directory{Pool: pool}.DueOrgs(ctx, now)`,
and `func Service() *trade.Service { return svc }`; each with the doc
`X is trade.Service.X on a pgx transaction` (or "on pool"), as the
refactor plan's `orgtest`. `internal/wiring` builds `Trade: tradepg.New(pool)`.

- [ ] **Step 4: Reroute the callers** with the refactor plan's
`go-reroute.py` (saved from its Task 3, Step 5 into a directory outside
the repository, `$TOOLS`):

```sh
python3 $TOOLS/go-reroute.py . trade core/trade adapter/postgres/trade/tradetest \
  ActiveFor,ActiveForShifts,Approve,Approvers,BackToDraft,Cancel,Candidates,Deactivated,DigestDue,DueOrgs,ExpireDue,Get,GetRequest,MakeRequest,MineOf,OpenFor,OpenUnchecked,PendingTakes,PendingTakesOf,Pick,PostVacancy,Preview,QueuePage,Reassign,Reject,Release,RemindDue,Requests,Review,ShiftsChanged,StartSweeper,Sweep,SweepOrgs,TogglesFor,Trades,TradesOf,Withdraw \
  --skip adapter/postgres/trade
gofmt -w . && go build ./... && go vet ./...
git diff --stat -- 'core/trade/*.go' ':!core/trade/*_test.go'   # only Step 2's own changes
```

Then by hand: `internal/notify/notify.go`'s `remindDue` and `digestDue`
become `tradepg.RemindDue` and `tradepg.DigestDue`; the external tests'
calls of `export_test.go`'s helpers become `wired.X(ctx, db.Scope(tx), …)`
with `var wired = tradetest.Service()` in `core/trade/fixture_test.go`
(30 calls today: `CheckFor` 6, `NewCheckerFor` 5, `WriteReassignment` 4,
`CloseRequest` 3, `CloseListing` 2, `Hand` 2, one each of the other five;
`RollbackOnly`'s 3 stay); the HTTP adapter and `cmd/vein-api` change
import paths only. `notMoved` loses `"internal/trade"` (25 names left).

- [ ] **Step 5: Update the Layout table**: `core/trade`,
`adapter/postgres/trade` (with `tradetest`) replace `internal/trade`.

- [ ] **Step 6: Check** as "Proof of no change"; `go list -deps ./core/trade
| grep -c jackc` is still non-zero (D2) while `TestAC79TheLayersHold` and
`TestAC80TheTradingCoreRunsNoSQL` pass. New tests: the two `TestAC80…` of
Step 1. **Commit** `refactor(server): split trading into core and its PostgreSQL adapter`.

## Task 5: Update the docs and check the story in CI

**Goal:** the docs describe the layout as built, and CI checks this
story whole (its `coverage done` line, Task 1's, becomes `coverage all`).
**AC:** AC-82 (the story-end comparison: the M1 table and `TestAC82` on
the last task's run). **Risk:** none to behaviour; `vein069`, `vein112`
and the coverage pins read `.github/workflows/ci.yml` and the docs, so run
`go test ./cmd/vein-api/` after editing. CI **unverified** on GitHub
Actions.

- [ ] **Step 1: Docs**, paths and the layers only (the refactor plan's A6,
the rows that still apply):
  - `.claude/skills/go-standards/SKILL.md`: a "Layers" section — core,
    adapters, platform, the packages not moved and their import rules,
    ports at the consumer, constructor injection in `internal/wiring`,
    `tradetest`, and that `internal/architecture` enforces them;
  - `.claude/skills/sql-standards/SKILL.md`: `src/server/platform/db/migrations/`,
    `platform/db/migration_pins_test.go`, `go test ./platform/db/`;
  - `.claude/skills/typescript-standards/SKILL.md`: the contract is
    `src/server/adapter/httpapi/openapi.json`;
  - `src/deploy/README.md`'s CI list (the item naming the PostgreSQL
    service "`internal/testdb` expects"; line 155 today, after Plan 4's
    Task 3 wherever it lands) and `.github/workflows/ci.yml`'s comment of
    "Start PostgreSQL 17": `platform/testdb`;
  - `AGENTS.md`, "Directory contract": one line pointing at
    `src/server/README.md`'s Layout and `internal/architecture`;
  - `docs/wiki/architecture.md`: the shape as built (two contexts split,
    the rest by package), and an entry in `docs/wiki/log.md`.

- [ ] **Step 2: CI.** Task 1 put the baseline step, the `-skip` and the
story's line in (D11); here the line becomes `coverage all`:

```diff
-          coverage done docs/stories/2026-10-18-slim-refactor.md || status=1
+          coverage all docs/stories/2026-10-18-slim-refactor.md || status=1
```

pinned in `cmd/vein-api/slim_story_line_test.go`, after Task 1's test
(verified), as `TestVEIN144…` and `TestVEIN151…` pin theirs:

```go
// The slim refactor's last ticket checks its story whole in CI: one
// "coverage all" line for it, and no "coverage done" line left.
func TestTheCheckJobChecksTheWholeSlimRefactorStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	story := regexp.QuoteMeta(slimStory)
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("%d coverage all lines for the slim-refactor story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("the slim-refactor story still has a coverage done line")
	}
}
```

- [ ] **Step 3: Check**: `go test ./cmd/vein-api/ ./internal/architecture/`;
`python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-18-slim-refactor.md
--results …` (the five files and `baseline.json`) `--check` shows AC-79 to
AC-83 `pass`. **Commit** `docs: the server's layers as built; check the slim refactor in CI`.

## The refactor plan's status note

Inserted before the refactor plan's `## Decisions` when this plan is
approved (Task 1, Step 5); `TestAC83TheTicketsNotKeptAreDropped` reads it.

```markdown
## Status

On 2026-10-18 the [slim refactor story](../stories/2026-10-18-slim-refactor.md)
kept part of this plan and dropped the rest; its
[plan](2026-10-18-improvements-plan-5-slim-refactor.md) carries the kept
tickets on. The layout as it stands is the one `src/server/README.md`'s
Layout table gives, which `internal/architecture` holds to the code (AC-83).
The sections below are the design approved on 2026-10-15; only the parts
the table keeps were built, in the form Plan 5 gives.

| Ticket | Title | Status | Reason |
|---|---|---|---|
| VEIN-114 | Move the web app into feature folders | done | — |
| VEIN-115 | Enforce the feature boundaries | kept | finished under this plan |
| VEIN-116 | Add the platform layer, the unit of work and the architecture test | kept | Plan 5, Task 1 |
| VEIN-117 | Move names and datefmt to core | dropped | small, pure and stable; core imports them where they are |
| VEIN-118 | Split org and move eligibility to core | dropped | org rarely changes and trading reaches it through ports; eligibility is already pure |
| VEIN-119 | Split track and shift types | dropped | small and stable; trading reaches them through ports |
| VEIN-120 | Split people | dropped | stable; trading reaches it through a port |
| VEIN-121 | Split RBAC | dropped | stable; trading reaches it through a port |
| VEIN-122 | Split audit and notices | dropped | stable; trading reaches them through ports |
| VEIN-123 | Split rosters | dropped | stable since M1; trading reaches it through a port |
| VEIN-124 | Split the rule engine | dropped | trading uses its checker through a port; its rules already live in one place |
| VEIN-125 | Split sign-in and LINE | dropped | stable; the one piece the HTTP adapter needs, `line.ReadChannel`, lands in Plan 5, Task 3 |
| VEIN-126 | Split trading | kept | Plan 5, Tasks 2 and 4 |
| VEIN-127 | Split the notifier and PDPA | dropped | stable; the notifier reaches trading through two entry points of its adapter |
| VEIN-128 | Split the spreadsheets into core and adapter/excel | dropped | stable; the HTTP adapter imports them where they are |
| VEIN-129 | Move the HTTP adapter onto the services | kept | Plan 5, Task 3 |
| VEIN-130 | Make cmd/vein-api the composition root and close the legacy list | dropped | what the kept parts need of it lands in Plan 5, Tasks 3 and 4; no list is left to close |
| VEIN-131 | Update the docs | kept | Plan 5, Task 5 |
```

## Tickets to drop

| Ticket | Reason |
|---|---|
| VEIN-117 — Move names and datefmt to core | small, pure and stable; core imports them where they are |
| VEIN-118 — Split org and move eligibility to core | org rarely changes and trading reaches it through ports; eligibility is already pure |
| VEIN-119 — Split track and shift types | small and stable; trading reaches them through ports |
| VEIN-120 — Split people | stable; trading reaches it through a port |
| VEIN-121 — Split RBAC | stable; trading reaches it through a port |
| VEIN-122 — Split audit and notices | stable; trading reaches them through ports |
| VEIN-123 — Split rosters | stable since M1; trading reaches it through a port |
| VEIN-124 — Split the rule engine | trading uses its checker through a port; its rules already live in one place |
| VEIN-125 — Split sign-in and LINE | stable; the one piece the HTTP adapter needs, `line.ReadChannel`, lands in Plan 5, Task 3 |
| VEIN-127 — Split the notifier and PDPA | stable; the notifier reaches trading through two entry points of its adapter |
| VEIN-128 — Split the spreadsheets into core and adapter/excel | stable; the HTTP adapter imports them where they are |
| VEIN-130 — Make cmd/vein-api the composition root and close the legacy list | what the kept parts need of it lands in Plan 5, Tasks 3 and 4; no list is left to close |

## AC coverage

| AC | Finished by | Deferred to |
|---|---|---|
| AC-79 | Task 1 | — |
| AC-80 | Task 4 (Task 2 in part) | — |
| AC-81 | Task 3 | — |
| AC-82 | Task 5 (Task 1 in part: the baseline, its test and CI step) | — |
| AC-83 | Task 1 | — |

## Not in this plan

- Moving the other 25 packages, and ports for the ~83 functions the HTTP
  adapter calls in them (VEIN-117 to VEIN-125, VEIN-127, VEIN-128).
- Removing pgx from `core/trade`'s transitive imports (D2).
- The web app (VEIN-114 is done; VEIN-115 finishes under its own plan).
- Any change in behaviour, API, schema or migrations.

## Open questions

Questions 1 to 9 were answered at the design gate on 2026-10-18 as
recommended ([decision](../raw/2026-10-18-improvements-design-gate-decision.md));
they stay below for the record. The re-check of 2026-10-19 adds 10 to 12.

1. **How AC-81's "calls the services through their ports" reads.** This
   plan (D5, design D-B): the adapter calls trading's service with the
   request's `tenant.Tx`, and the packages not moved, as today, with the
   same transaction as a `pgx.Tx`; it runs no SQL itself and imports no
   platform package. The other reading (D-A) wraps the ~83 functions it
   calls in 16 packages not moved behind ports: the dropped tickets' work
   again. **Recommended:** D-B.
2. **May tests import the wiring?** AC-79 says "a package outside
   `cmd/vein-api` imports the wiring". The guard refuses it for production
   code and allows test files and test-support packages (`tradetest`), so
   tests build servers with `wiring.New(pool)` (D7). Refusing tests too
   means ~20 test helpers building `app.Services` by hand, a copy of the
   wiring. **Recommended:** allow tests.
3. **The LINE link's second unit of work.** The LINE callback records the
   link in a transaction of its own after the request's has committed, so
   that none is held open while LINE is called; that is today's
   behaviour. AC-81 says "one unit of work per request". The check allows
   it by name (`confirmLink`). **Recommended:** keep it as the one named
   exception; merging the two would hold a transaction across a network
   call and change behaviour (AC-82).
4. **Trading in two tickets** (D4) rather than the refactor's one:
   Task 2 in place, proven by the whole suite with no caller changed, then
   Task 4 the move. **Recommended:** two.
5. **Trading's PostgreSQL tests stay beside `core/trade`** as external
   tests (`package trade_test`), importing pgx, `platform/testdb` and
   `tradetest`; the guard checks core's production imports only. Moving
   them to `adapter/postgres/trade` would make `go test ./core/trade`
   database-free but move 35 files' history. **Recommended:** stay.
6. **The notifier's way into trading** (D6): two entry points in
   `adapter/postgres/trade` with today's signatures, which `notify` (not
   moved) imports. The alternative injects trading's service into
   `notify.Config`, which is VEIN-127's work. **Recommended:** the entry
   points.
7. **AC-82 as a standing CI check.** `TestAC82` and the 1 MB
   `testdata/baseline.txt` stay after the story, so a later ticket that
   renames or removes a test on purpose, or adds a test naming an M1 AC,
   edits the baseline in the same commit, visibly in review. Retiring it
   at the story gate would leave AC-82 without a test in CI's coverage
   step; storing it gzipped (140 KB) hides its diffs. **Recommended:**
   standing, plain text.
8. **Ticket ids.** Reuse VEIN-116, VEIN-126, VEIN-129 and VEIN-131 for
   Tasks 1, 2, 3 and 5, their files rewritten to this plan; a new id for
   Task 4; VEIN-130 dropped with the other eleven. `docs_test.go`'s `kept`
   and `notKept` lists and the status note follow whatever is decided:
   new ids for all five tasks would drop all sixteen of VEIN-116 to
   VEIN-131, and both lists change. **Recommended:** reuse.
9. **Where the baseline comes from** (Task 1, Step 1): the `test-results`
   artifact of the green CI run of the commit Task 1 branches from, so it
   includes `install.sh`'s root tests and CI's Playwright run; a local run
   is the fallback. **Recommended:** the CI artifact.
10. **CI runs the AC-82 comparison from Task 1** (D11), not from Task 5
    as approved. Needed: `coverage done` fails Task 1's ticket on a
    skipped `TestAC82` otherwise, and the alternative (only adding it to
    `-skip` until Task 5) leaves Tasks 2 to 4, the risky ones, compared by
    hand only. **Recommended:** from Task 1.
11. **The load test's results join the baseline** (five files, not four).
    AC-82 says every test that passed; the two AC-75 tests now run in a
    step of their own. The cost is a few minutes of the local proof per
    task. **Recommended:** include them.
12. **Pin test names.** Plans 2 to 4 name their CI pins after the last
    ticket's id (`TestVEIN151…`); this plan names Task 1's after its AC
    (`TestAC82CIComparesEveryRunWithTheBaseline`, which also proves AC-82
    in the main Go step) and Task 5's without an id, so neither depends on
    whether the orchestrator reuses VEIN-116 and VEIN-131 as the gate
    decided. **Recommended:** keep them id-free.

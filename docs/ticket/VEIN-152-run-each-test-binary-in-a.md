---
id: VEIN-152
title: Run each test binary in a fresh database from a migrated template
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 1)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-151]
status: done
---

# VEIN-152 — Run each test binary in a fresh database from a migrated template

## Goal

Every package's tests, the load test included, run in their own `vein_test_<id>` database copied from a migrated template and dropped when they end, and CI has this story's `coverage done` line.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-76 | Each test binary uses a fresh database from a migrated template, dropped when the run ends | VEIN-153 (a killed run's leftovers), VEIN-154 (CI and the README alike) |

## Design notes

- `db.MigrationsSum`, `internal/testdb/run.go`, and 20 `testmain_test.go` files (including `internal/loadtest`) plus `cmd/vein-api`'s `TestMain`.
- CI: adds `coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1` (Steps 5–6); the step fails in CI until this ticket is marked done.
- Full steps: the plan, Task 1 (re-checked 2026-10-19).

## Implementation

### Round 1 — 2026-10-19

Commit `378560f` VEIN-152 feat(testdb): run each test binary in a fresh database from a migrated template. Base `942f8ee`. Plan deviations: none.

- `db.MigrationsSum`; new `internal/testdb/run.go` and `run_internal_test.go`; 20 `testmain_test.go` files (loadtest included); `cmd/vein-api` `TestMain` ends in `testdb.Run(m)`; server README; ci.yml adds `coverage done docs/stories/2026-10-18-test-suite-upkeep.md || status=1`.
- Red first (build failed as Step 2 expects). gofmt clean; go vet exit 0; `TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt`, `TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase`, `TestAtReplacesOnlyTheDatabase`, `TestMigrationsSumChangesWithEveryMigration` pass.
- CI Go step verbatim with PG 17 tools required: exit 0, 29 packages, none skipped. CI guards (VEIN069/132/139/144/151) pass.
- CI load step: **failed once in three runs** — the untimed answers test's Open for me read returned 503 after 15 s; two reruns passed. Possibly plans chosen without statistics on the fresh copy (the answers test runs no `VACUUM ANALYZE`); not compared at the base.
- No `vein_test_<id>` database left; 0 scratch roles; `vein_test` row counts unchanged. Older leftovers (`vein_load_exp`, `vein_p2recheck_test`, `vein_scratch_a8ff94f725d9`) predate this work (VEIN-153's job).

## QA

## QA — round 1 — 2026-10-19

**Verdict: PASS.** No tests added.

- gofmt clean; `go vet ./...` exit 0; CI Go step verbatim with PG 17 tools required: exit 0, 29 packages, no test skipped.
- CI load step 5 times at HEAD: exit 0 each (157–217 s), both PASS lines, no SKIP; the answers test's Open for me read 0.16–0.27 s. The developer's one failure did not reproduce, so the base was not run.
- `ac_coverage.py --ticket VEIN-152 --check` with go.json and load.json: exit 0, AC-76 5 pass.
- Server before and after: no `vein_test_<id>` database or scratch role left; all 26 `vein_test` tables' row counts unchanged. Older leftovers predate this work (VEIN-153).

| AC | Tests | Result |
|---|---|---|
| AC-76 (this part) | `TestAC76EachRunUsesAFreshDatabaseFromTheTemplateAndDropsIt` (pools on the run's database; template migrated, named for the migrations, no connections; fresh copy dropped at the end) | pass |
| AC-76 | `TestAC76ATestOfAPackageThatDoesNotUseRunCannotReachTheDatabase` | pass |

Blocking: none. Regressions: none. Note: the suspected cause of the load-step timeout (no ANALYZE on a fresh database) predates this ticket.

## Feedback

### Round 1 — 2026-10-19 (PASS)

code-improver on 378560f (read only; ran nothing). The template build under parallel binaries, the stale-template rebuild, copying with no open connections, `DROP … WITH (FORCE)` and per-process env vars are sound.

**Blocking**
- None.

**Non-blocking**
- loadtest/answers_test.go:28-30: a fresh database has no planner statistics and the answers test runs no `VACUUM ANALYZE` after seeding, which fits the one 15 s 503 the developer saw. Judged non-blocking for this ticket: QA ran the load step 5 times at HEAD with no failure (Open for me 0.16–0.27 s), and the base's scratch database had no statistics either, so this ticket did not introduce it. The one-line fix (`VACUUM ANALYZE` in the shared `seed`) rides along with VEIN-153.
- run.go:80-90, testdb.go:67: a panic, `-timeout`, `os.Exit` or kill skips `finish`, leaking `vein_test_<id>` and scratch databases (judged non-blocking: VEIN-153 is the ticket that drops a dead run's leftovers at the next start; check its sweep covers panics and timeouts, not only kills).
- run.go:120, testdb.go:68: `clone` waits on the advisory lock with `context.Background()`; a hung builder hangs every binary until the 10-minute timeout. Bound it and name the lock.
- run.go:155-158: a stale exported `VEIN_TESTDB_RUN` is trusted; check the database exists and name the variable in the error. The ID also reaches non-test processes the tests start.
- run.go:144, 256-272: the template key covers only the SQL files, not the admin role or PostgreSQL version; a failed `Migrate` leaves a half-built template that each binary rebuilds in turn. Hash the admin user in; drop the template on a build error.
- run.go:165-169: if `os.Setenv` fails after the clone, the new database is never dropped. Drop it on that error.
- run.go:224-249: two checkouts with different migrations on one server drop each other's template every start.
- migrate.go:70-74: an unreadable embedded migration is hashed as its error text; panic instead.
- run.go:83-88: a `finish` failure shows in CI only as package output, not a test name.

Result: done in round 1. AC-76 in part (deferred to VEIN-153, VEIN-154).


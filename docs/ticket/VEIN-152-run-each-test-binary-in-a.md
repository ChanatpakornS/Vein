---
id: VEIN-152
title: Run each test binary in a fresh database from a migrated template
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 1)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-151]
status: qa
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

## Feedback

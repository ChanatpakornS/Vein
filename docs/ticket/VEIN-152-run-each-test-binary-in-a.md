---
id: VEIN-152
title: Run each test binary in a fresh database from a migrated template
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 1)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-151]
status: todo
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

## QA

## Feedback

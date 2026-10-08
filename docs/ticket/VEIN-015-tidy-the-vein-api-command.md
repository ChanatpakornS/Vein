---
id: VEIN-015
title: Tidy the vein-api command
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 3)
acs: []
deferred: []
depends_on: []
status: done
---

# VEIN-015 — Tidy the vein-api command

## Goal

`serve` takes its listen function, the SIGINT tests skip when SIGINT was ignored at start, argument errors never echo URLs, and the migrate tests stop racing other packages.

## Acceptance criteria in scope

None — enabler for VEIN-021, VEIN-022 and VEIN-025.

## Design notes

- VEIN-011 carry-overs: the default-address test records the listen call instead of lowering the open-file limit; `shown()` quotes only plain arguments; `notifyContext`'s doc is qualified for an ignored SIGINT.
- The two migrate tests compare with a new `db.Versions()` (the embedded migrations) instead of the shared test database's `schema_migrations`, where a `db` test briefly records a scratch version (failed 1 of 8 full runs in system design).
- QA makes the one-line change to its own migrate-process test in this ticket's QA step; no assertion is weakened.
- Full steps and verified code: the plan, Task 3.

## Implementation

### Round 1

- **Commits:** `ce96e6e` refactor(vein-api): inject the listener, honour an ignored SIGINT, keep URLs out of errors, and compare migrations with the binary's list (prefixed `VEIN-015`)
- **Files:** `cmd/vein-api/main.go`, `main_test.go`, `default_addr_acceptance_test.go`; `internal/db/migrate.go`, `versions_test.go` (new)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; the plan's red step failed as expected ("too many arguments in call to serve", "undefined: db.Versions"), then passed; the SIGINT subtests skip when SIGINT is ignored at start and pass otherwise. `go test -race -count=1 ./...` failed only the `wrong_password` cases of `TestRunKeepsTheConnectionURLOutOfErrors` and `TestOpenKeepsTheConnectionStringOutOfErrors`, because the session's PostgreSQL used trust auth (also failing at base). The orchestrator then switched that server to `scram-sha-256`, as Docker uses.
- **Plan deviations:** QA's `default_addr_acceptance_test.go` was rewritten as Task 3 names it; its `//go:build unix` tag and open-file-limit helper went with it, and the `:8080` assertion stays.
- **Not done:** the `want := db.Versions()` change in QA's `main_acceptance_test.go` is left to QA, as the plan says.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (9 packages ok, 0 skips under `go test`); the plan's Step 3 loop (`go test -count=1 ./internal/db/ ./cmd/vein-api/`) ok 5 of 5; the background-job run skips both SIGINT subtests and passes both SIGTERM subtests, as the plan expects; coverage script `--ticket VEIN-015 --check` PASS.
- **Tests changed and added:** commit `eed7130`: `TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero` compares with `db.Versions()` (the change the plan left to QA, no assertion weakened); `TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses` gains `VEIN-015/a connection URL pasted as the command`, `…after migrate` and `a user and password without a scheme`, and fails if stderr holds the password.
- **Regressions:** none; the `wrong_password` subtests pass against the scram-auth server.

| Goal | Tests | Result |
|---|---|---|
| Listener injected, default `:8080` | `TestServeListensOnPort8080WhenVEIN_ADDRIsUnset` | pass |
| SIGINT tests skip only when SIGINT was ignored at start | `TestASecondSignalEndsTheProcess`, `TestStoppingTheSignalContextRestoresTheDefaultHandling` | pass |
| Argument errors never echo URLs | `TestRunRefusesUnknownCommandsAndExtraArguments`, `TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses/VEIN-015/*` | pass |
| Migrate tests compare with `db.Versions()` | `TestVersionsListsEveryEmbeddedMigrationInOrder`, `TestMigrateAppliesEveryMigrationAsTheSchemaOwner`, `TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero` | pass |

- **Line coverage:** cmd/vein-api 100.0%, db 90.3%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.9%, track 95.2%.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:** none. QA PASS. The review's two error-handling findings were traced and do not occur:
  - `migrate.go:41` `Versions()` drops `fs.Glob`'s error; `fs.Glob` fails only on a malformed pattern, and the pattern is a constant, so it cannot return an empty list silently.
  - `main_test.go:197` might leak a pool when `OpenApp` returns `ErrNotMigrated`; every error path of `OpenApp` returns a nil pool (`db.go:172-208`), so nothing leaks.
- **Non-blocking** (ride along with a later change to these files): share one `migrationFiles`/`versionOf` helper between `Versions` and `applyPending` (the glob, sort and version derivation are written twice in `migrate.go`); `versions_test.go:25` pins `0001_tenancy` as the first migration, which `migration_pins_test.go` already pins.

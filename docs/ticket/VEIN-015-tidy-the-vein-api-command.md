---
id: VEIN-015
title: Tidy the vein-api command
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 3)
acs: []
deferred: []
depends_on: []
status: qa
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

Pending.

## Feedback

None yet.

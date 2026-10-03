---
id: VEIN-001
title: Add the Go module and health endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 1)
acs: []
deferred: []
depends_on: []
status: done
---

# VEIN-001 — Add the Go module and health endpoint

## Goal

A Go 1.25 module in `src/server` whose handler answers `GET /healthz` with 200 `{"status":"ok"}` when the database pings, and 503 `{"status":"unavailable"}` when it does not.

## Acceptance criteria in scope

None — enabler for VEIN-002, VEIN-004, VEIN-005, VEIN-011, VEIN-012.

## Design notes

Enabler for VEIN-011 and the module every later ticket builds on. `go mod init`, then `go mod edit -go=1.25.0` because pgx v5.11 needs it. Tests use a fake pinger and no database. Risk: `GOTOOLCHAIN=local` with a Go older than 1.25 fails.

## Implementation

### Round 1

- **Commits:** `ce5bd66` VEIN-001 feat(server): add Go module and health endpoint
- **Files:** `src/server/go.mod`, `src/server/internal/httpapi/server.go`, `src/server/internal/httpapi/server_test.go`
- **Checks:** `go version` → go1.25.0; failing test seen before the code (`no non-test Go files`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race ./...` exit 0
- **Plan deviations:** none

### Round 2

- **Commits:** `9f58e0e` VEIN-001 fix: log the healthz ping error and reject a nil Pinger in New
- **Files:** `internal/httpapi/server.go`, `internal/httpapi/server_test.go`
- **Checks:** new tests failed first (no log record, no panic); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0
- **Feedback addressed:** ping error logged with `slog.ErrorContext` before the 503 (`TestHealthzLogsThePingError`, `TestHealthzLogsNothingWhenTheDatabasePings`); `New(nil)` panics (`TestNewPanicsOnNilPinger`); `Content-Type` asserted in `TestHealthz`
- **Not done:** a typed nil pointer passed as a `Pinger` is not detected (would need reflection)

## QA

### Round 1 — PASS

- **Commands:** `go mod edit -json` (Go 1.25.0); `GOTOOLCHAIN=local go build ./...` refuses Go 1.24.7, as intended; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0, 13 tests, none skipped; `go test -race -count=5 ./internal/httpapi/` exit 0; coverage script exit 0
- **Tests added:** `TestHealthzRefusesEveryNonGetMethod`, `TestHealthzGetPingsTheDatabase`, `TestHealthzAnswers503WhenTheDatabaseNeverAnswers` in `internal/httpapi/healthz_acceptance_test.go`, commit `620f42f`

| Goal behaviour | Tests | Result |
|---|---|---|
| 200 `{"status":"ok"}` when the database pings | `TestHealthz/database_reachable`, `TestHealthzGetPingsTheDatabase` | pass |
| 503 `{"status":"unavailable"}` when the ping fails | `TestHealthz/database_unreachable` | pass |
| 503 when the database never answers (handler's own 2 s limit) | `TestHealthzAnswers503WhenTheDatabaseNeverAnswers` | pass |
| Other methods get 405 and never ping | `TestHealthzRejectsOtherMethods`, `TestHealthzRefusesEveryNonGetMethod/*` | pass |

- **Coverage check:** PASS (enabler, no ACs). **Line coverage:** `internal/httpapi` 100.0%.
- **Note:** `HEAD /healthz` is answered like GET by `ServeMux`, per HTTP; not tested.

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0, 19 tests, none skipped; `-count=5`, `-shuffle=on`, `-cpu=1,4` runs exit 0; coverage script exit 0
- **Tests added:** `TestHealthzLogsTheCauseOfEvery503/{ping_fails,ping_times_out}` (logged at ERROR, before the 503, with the request's context), commit `9997936`; it caught four broken variants of `server.go` in a scratch copy
- **Coverage check:** PASS (enabler). **Line coverage:** `internal/httpapi` 100.0%.
- **Note:** the log tests change process-global slog state, so they must not use `t.Parallel`; passing a `*slog.Logger` into `New` would remove that limit.

## Feedback

### Round 1 — 2026-10-03

- **Blocking:**
  1. `server.go`: the `Ping` error is dropped, so a 503 records no cause. Log it with `slog.ErrorContext` before writing the 503, keeping it out of the body. (error handling)
  2. `server.go`: `New` accepts a nil `Pinger`, which panics on the first request instead of at startup. Fail fast in `New`. (error handling)
- **Non-blocking:**
  - Assert `Content-Type: application/json` in the table test. Applied in round 2, since a round runs anyway.
  - Prove the ping is bounded by a deadline. Already covered by QA's `TestHealthzAnswers503WhenTheDatabaseNeverAnswers`.

### Round 2 — 2026-10-03

- **Blocking:** none. Ticket done.
- **Non-blocking** (recorded for the story review):
  - `New`'s doc comment promises a startup failure that a typed nil pointer avoids; narrow the comment.
  - `TestHealthzLogsThePingError` and `TestHealthzLogsNothingWhenTheDatabasePings` repeat `TestHealthz`'s cases; fold them in as a `wantLogErr` column.
  - `captureDefaultLog` should state that tests using it must not call `t.Parallel`, or the handler should take a `*slog.Logger` (Plan 2 adds more handlers; decide there).

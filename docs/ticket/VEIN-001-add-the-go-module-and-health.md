---
id: VEIN-001
title: Add the Go module and health endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 1)
acs: []
deferred: []
depends_on: []
status: feedback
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

## Feedback

### Round 1 — 2026-10-03

- **Blocking:**
  1. `server.go`: the `Ping` error is dropped, so a 503 records no cause. Log it with `slog.ErrorContext` before writing the 503, keeping it out of the body. (error handling)
  2. `server.go`: `New` accepts a nil `Pinger`, which panics on the first request instead of at startup. Fail fast in `New`. (error handling)
- **Non-blocking:**
  - Assert `Content-Type: application/json` in the table test. Applied in round 2, since a round runs anyway.
  - Prove the ping is bounded by a deadline. Already covered by QA's `TestHealthzAnswers503WhenTheDatabaseNeverAnswers`.

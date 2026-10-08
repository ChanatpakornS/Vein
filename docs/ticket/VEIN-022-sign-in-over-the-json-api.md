---
id: VEIN-022
title: Sign in over the JSON API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 10)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-021]
status: qa
---

# VEIN-022 — Sign in over the JSON API

## Goal

`/api/v1` resolves the organisation from the host and serves sign-in, sign-out, the session and password setting, with sessions in cookies.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Sign in with a code or password, set a password, sign out, over HTTP with a host-only `HttpOnly` `SameSite=Lax` cookie | VEIN-026 |
| AC-58 | An unknown host answers 404 like a missing thing; a `permitted` route that never calls `authorize` answers 500; unmapped errors are logged and answered `internal` | VEIN-023 |

## Design notes

- From VEIN-018: commit the transaction after `ErrInvalidCredentials` or `LockedError` from `SignIn`, `SignInWithCode` and `SetPassword`, so failed attempts are counted; `SetPassword` takes `now`.
- `internal/httpapi` (`api.go`, `routes.go`, `errors.go`, `session.go`, `openapi.json`): one route table declares each route's access; each request runs in one `InOrg` transaction and the response is written after commit.
- Unsafe requests must be same-origin JSON; every request has a 15-second deadline under `r.Context()` (VEIN-011 carry-over).
- From VEIN-016: lowercase the host's first label before `org.IDBySlug`, which matches exactly (DNS names are case-insensitive).
- `openapi.json` is the contract, with a parity test against the route table (decision A6).
- Full steps and verified code: the plan, Task 10.

## Implementation

### Round 1

- **Commits:** `e96b400` feat(httpapi): JSON API with the organisation from the host, sessions and sign-in (prefixed `VEIN-022`)
- **Files:** `internal/httpapi/api.go`, `errors.go`, `routes.go`, `openapi.json`, `fixture_test.go`, `session_test.go`, `dispatch_test.go` (new); `cmd/vein-api/serve_api_test.go` (new), `cmd/vein-api/main.go` (`serve` uses `httpapi.NewServer(serverDeps(pool, getenv))`)
- **Checks:** red steps failed as the plan expects; six mutations each failed only their subtest (refusals not kept in `signIn`, `signInWithCode`, `setPassword`; `no_session` not clearing the cookie; the `authorize` check removed; the host not lowercased); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (12 packages; QA's `healthz` and serve tests unchanged); coverage script `--ticket VEIN-022 --check` PASS (AC-09 67 tests, AC-58 963).
- **Plan deviations:** `setPassword` passes `now`; a wrong current password answers `wrong_password` and commits, `LockedError` answers 429 `locked` with `until` and commits, `ErrNoSession` answers 401 `no_session`, clears the cookie and commits; extra tests ("wrong current passwords count toward the lock and are kept", "wrong codes count toward the lock and are kept", `TestAC09SetPasswordOnAnEndedSessionAnswersNoSession`); the host is already lowercased whole in `orgOf`.
- **Not done:** cookies are `Secure` unless the base domain is exactly `localhost` (a mixed-case `LOCALHOST` gets `Secure`); test runs leave organisation rows; the browser part of AC-09 is VEIN-026's, role-checked endpoints VEIN-023's.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-022
title: Sign in over the JSON API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 10)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-021]
status: done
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

### Round 2

- **Commits:** `4ee8318` VEIN-022 fix: read bodies before the transaction, bound slow clients, validate the base domain
- **Files:** `internal/httpapi/api.go`, `errors.go`, `routes.go`, `openapi.json`, `session_test.go`, `body_test.go` (new); `cmd/vein-api/main.go`, `createorg.go`, `serve_api_test.go`
- **Fixes:** (1) each body route names its type (`bodyOf[T]`) and the dispatcher reads and decodes it before `db.InOrg`, under a per-request read deadline (`Deps.BodyTimeout`, 10s); the server sets `ReadHeaderTimeout` 5s, `ReadTimeout` 30s, `IdleTimeout` 60s (`TestASlowBodyHoldsNoDatabaseConnection`). (2) 413 `payload_too_large` for an oversize body, 400 for malformed JSON, other read errors a logged 500 (`TestDecodeTellsTheBodysRefusalsApart`). (3) an expired deadline is logged, a cancelled request is not. (4) `VEIN_BASE_DOMAIN` is trimmed, lowercased, one trailing dot dropped, and refused at startup unless it is a bare domain; `localhost` is compared after normalising (`TestTheBaseDomainIsABareDomain`, `TestABadBaseDomainIsRefusedAtStartup`).
- **Ride-alongs:** `Sec-Fetch-Site: same-site` on an unsafe request answers `bad_origin`; the host loses one trailing dot; the `/api/` catch-all sets `no-store`; `openapi.json` lists 400 and 413 on body routes and 429 on `setPassword` (`TestTheContractListsTheBodysRefusals`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-022 --check` PASS. QA's tests unchanged.
- **Plan deviations:** on a body route a malformed body answers 400 before the session is checked, so a signed-out client sending a bad body to `setPassword` gets 400, not 401. A body read that hits the deadline answers a logged 500, not 408.
- **Not done:** `httpapi.NewServer` only lowercases `BaseDomain` and relies on `cmd/vein-api` to validate it.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 before and after QA's tests (12 packages, 0 skipped); `-race -count=3 ./internal/httpapi ./cmd/vein-api` exit 0; coverage script `--ticket VEIN-022 --check` PASS (AC-09 74 tests, AC-58 967); a live run: `migrate` and `create-org` for two organisations in a scratch database, served on `localhost` and on `vein.test`, driven with curl, then stopped and dropped.
- **Live run:** code sign-in, password rules, set password, password sign-in, sign-out and a replayed token behave as specified; cookie host-only, `HttpOnly`, `SameSite=Lax`, 14 days, `Secure` off localhost; a wrong code, an unknown staff ID and another organisation's credentials read the same 401; ten wrong passwords lock for 15 minutes (429 `locked` with `until`), also for setting a password; one organisation's cookie is no session at another's host; unknown, bare, nested, foreign and trailing-dot hosts answer 404 `not_found`; non-JSON unsafe requests 415, foreign or null Origins and cross-site requests 403 `bad_origin`, malformed or oversize bodies 400; an internal error answers 500 `internal` and is logged; every API response has `Cache-Control: no-store`.
- **Tests added:** commit `5f82941`, `internal/httpapi/vein022_acceptance_test.go`: `TestAC09AndAC58SignInJourneyOverRealHTTP` (cookie on the wire; sign-out ends the session server-side; another organisation's host cannot sign out a session; a lock in one organisation leaves the same staff ID in another unlocked; an unknown host sets no cookie; a refused unsafe request leaves the session live).

| AC | Tests | Result |
|---|---|---|
| AC-09 | `TestAC09SignInOverTheAPI/*` (8), `TestAC09SetPasswordOnAnEndedSessionAnswersNoSession/*`, cookie tests, `TestAC09AndAC58SignInJourneyOverRealHTTP/AC-09/*` | pass |
| AC-58 | `TestAC58TheHostNamesTheOrganisation/*`, `TestAC58TheDispatcherEnforcesEachRoutesAccess/*`, `TestUnsafeRequestsMustComeFromVeinsOwnPages/*`, `TestRoutesMatchTheContract`, `TestAC09AndAC58SignInJourneyOverRealHTTP/AC-58/*` | pass |

- **Line coverage:** cmd/vein-api 96.7%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 89.3%, names 100.0%, org 95.8%, people 95.4%, rbac 83.3%, testdb 74.5%, track 95.2%.
- **Notes:** a `Sec-Fetch-Site: same-site` request without `Origin` (a sibling organisation's subdomain) reaches the dispatcher; staff IDs match with exact case while codes do not.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `api.go:150-158`, `main.go:209`: the body is decoded inside the open transaction and nothing bounds the read, so an anonymous client trickling a declared body holds a pooled connection and transaction per request and can starve every organisation. Decode before opening the transaction, set a read deadline per request, and give the server `ReadTimeout`/`IdleTimeout`. (review)
  2. `api.go:261-263`: `decode` turns every error into 400 `bad_request`; answer 413 `payload_too_large` for an oversize body, 400 for malformed JSON, and pass other read errors on to be logged. (review)
  3. `api.go:332-336`: a 503 for an expired deadline is never logged; log `DeadlineExceeded` (not `Canceled`). (review)
  4. `api.go:71`, `createorg.go:189-193`: `VEIN_BASE_DOMAIN` is lowercased but not validated, so `localhost:8080`, a leading or trailing dot or `Localhost` makes every request 404 or turns on `Secure` over plain HTTP with no log. Normalise it, refuse a value that is not a bare domain at startup, and compare with `localhost` after normalising. (review; QA)
- **Non-blocking** (ride along): refuse `Sec-Fetch-Site: same-site` for unsafe requests too, since sibling subdomains are other organisations (QA); trim one trailing dot from the host (review; QA); the `/api/` catch-all sets `Cache-Control: no-store` (review); `openapi.json` lists 429 for `setPassword`, and 413 once added (review). Left: the full response list in the contract and a status-code parity test; the `__Host-` cookie prefix (Plan 6, with HTTPS); staff ID case sensitivity (a product question for Plan 3's people import).

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (no QA rerun; QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./internal/httpapi/ ./cmd/vein-api/` ok, coverage `--ticket VEIN-022 --check` PASS (AC-09, AC-58 pass).
- **Blocking:** none. All four round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): the full response list in the contract and a status-code parity test; the `__Host-` cookie prefix (Plan 6); staff ID case sensitivity (asked of the product owner); `NewServer` trusts its caller to validate `BaseDomain`.

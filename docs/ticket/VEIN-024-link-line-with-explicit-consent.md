---
id: VEIN-024
title: Link LINE with explicit consent
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 12)
acs: [AC-09, AC-50]
deferred: [AC-09, AC-50]
depends_on: [VEIN-023]
status: feedback
---

# VEIN-024 — Link LINE with explicit consent

## Goal

After setting a password, a person can link LINE only by consenting; the link and the consent time are stored and audited.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | LINE linking needs explicit consent, is bound to the session, single use and short-lived, and is skippable; tested against a fake provider and a recorded LINE server | VEIN-026 |
| AC-50 | The link and its consent time are audited | Plan 9 |

## Design notes

- `0010_line.sql` (`line_link_requests`, `line_links`), `internal/line` (`Provider`, LINE Login v2.1 client), `internal/httpapi/line.go`.
- Channel from `VEIN_LINE_CHANNEL_ID`/`VEIN_LINE_CHANNEL_SECRET`; without them linking answers 503 `line_unavailable`. A live LINE check is a Plan 6 pilot task.
- Full steps and verified code: the plan, Task 12.

## Implementation

### Round 1

- **Commits:** `d9315b5` VEIN-024 feat(line): link LINE with explicit consent through LINE Login
- **Files:** new `internal/db/migrations/0010_line.sql`, `internal/line/login.go`, `store.go`, `login_test.go`, `store_test.go`, `internal/httpapi/line.go`, `line_test.go`; changed `internal/db/migration_pins_test.go`, `internal/httpapi/api.go`, `routes.go`, `errors.go`, `openapi.json`, `fixture_test.go`, `cmd/vein-api/main.go`, `serve_api_test.go`
- **Checks:** red steps failed as expected; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (13 packages); coverage `--ticket VEIN-024 --check` PASS (AC-09 pass, AC-50 partial as deferred).
- **Plan deviations:** `0010_line.sql` is the plan's file, pin `67ed21db…bc84` added; both tables are ordinary tenant tables, so no guard list changed; `POST /line/link` uses `bodyOf[startLinkBody]` and lists 400 and 413; `Session` gains a required `lineLinked`; audit `After` is `{"consentedAt": …}`, and no event carries the LINE user ID; the three LINE routes are `member`; `serverDeps` trims both LINE variables and refuses a half-set pair without printing values; `TestAC09ServerDepsReadsTheLINEChannel` renamed for the coverage script.
- **Not done:** the LINE client is tested against a local server built from LINE's documents; the live check is the Plan 6 pilot. `line.linked`/`line.unlinked` have no scope unit (Plan 9 read side).

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (13 packages, 0 skipped); the new HTTP and migration tests run 5 times with `-race`, all pass; coverage `--ticket VEIN-024 --check --list-tests` PASS (AC-09 pass, 275 tests; AC-50 partial, 58).
- **Tests added:** commit `b49552c`. `internal/db/migration0010_qa_acceptance_test.go` with `testdata/migration0010_cases.sql` (`TestAC09AC58Migration0010Cases`, all 56 sql-tester cases, 146 pass, 2 recorded). `internal/httpapi/vein024_acceptance_test.go`: `TestAC09LINELinkingOverRealHTTPWithAFakeLINEServer` (17, the real `line.LoginClient` against a fake LINE Login v2.1 server that checks channel, secret, redirect URI and single-use codes), `TestAC09WithoutALINEChannel` (2), `TestAC50LINELinkAuditRecordsTheConsentTime` (4).

| AC | Tests | Result |
|---|---|---|
| AC-09 | consent required (`{}`, `false`, `null`, `"true"`, `1` refused, nothing stored); skippable; bound to the session; 10-minute expiry at the boundary; single use without reaching LINE; forged and upper-cased states fail; decline gives `cancelled`; two people racing for one LINE account give one `linked`, one `taken`; no channel gives 503; migration cases | pass |
| AC-58 (incidental) | another organisation's host knows neither the session nor the state; cross-organisation FKs, RLS, privileges | pass |
| AC-50 | one `person.line_linked` and one `person.line_unlinked`, `consentedAt` the consent time; refusals record nothing; no LINE user ID in events | pass (partial: Plan 9) |

- **Line coverage:** cmd/vein-api 97.2%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 89.9%, line 80.9%, names 100.0%, org 95.8%, people 95.4%, rbac 83.5%, testdb 73.9%, track 95.2%.
- **Notes:** the transaction stays open during the calls to LINE; a callback without a session answers 401 JSON; expired requests are never removed; case 45 answers 42501 rather than 23502 (refused either way); cases 17, 29, 39 document app-only rules.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `line.go:69`: the token and verify calls to LINE run inside the request's `db.InOrg` transaction, so a slow LINE pins pooled connections for every organisation (same class as VEIN-022's round 1 item 1). Split the callback: claim the state and commit; call LINE with no transaction held; then link and audit in a new transaction. A crash between them leaves the state used, which is safe. (review; QA)
  2. `line.go` callback: an unknown or expired state is not logged. Log it at warn with the route and person, never the state. (review)
  3. `store.go:105`: `Link` replaces an existing link silently, and the event looks like a first link. Keep relinking, but mark it: the event's `Before` carries `{"consentedAt": <previous consent time>}` when a link was replaced (no LINE user ID). (review)
  4. `line.go:109`: the redirect URI is built from the raw `Host`, which `orgOf` accepts in upper case or with a trailing dot, so LINE refuses it. Build it from the normalised host (lowercase, no trailing dot) the organisation was resolved from, and use the same value for the authorize and token calls. (review)
  5. `store.go:42-64`: `Begin` never prunes, so repeated starts grow the table and leave several states live per session. Delete the session's earlier requests before inserting, so only the latest state is live. (review; QA)
  6. `api.go:229-236`: a callback without a session answers 401 JSON to a browser navigation. Redirect to the app's failure page instead, still clearing the cookie. (review; QA)
  7. `login.go:125-128`: every non-200 from LINE is reduced to `status N`. Decode LINE's `error` field into the wrapped, logged error (never a secret), so `invalid_client` and an outage can be told apart from a bad code. (review)
- **Non-blocking:** a nonce and local `iss`/`exp` checks on the ID token. The token comes back from our own server-to-server code exchange, under a state bound to the session, so I traced no path that injects one; worth adding with the Plan 6 live check (review). Audit events for refused link attempts (AC-50 covers changes, not attempts) (review). Left: one LINE account may link to one person in each organisation, as the ticket says; say so in the migration comment if 0010 is touched again (review).

---
id: VEIN-142
title: Refuse sign-in from an address past the limit
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 3)
acs: [AC-68]
deferred: []
depends_on: [VEIN-141]
status: qa
---

# VEIN-142 — Refuse sign-in from an address past the limit

## Goal

After 100 failed sign-ins from one client address in 15 minutes, every sign-in from it answers 429 `locked` with `until`, whether or not the staff ID exists; each person's own lock works as before.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-68 | Both sign-in routes refuse an address past the limit with the person-lock answer; a success does not reset; trusted proxies; one warning; settings | — |

## Design notes

- `httpapi`: `Deps` fields `SignInLimit`, `SignInWindow`, `TrustedProxies`, and `route.limited`; `serve` checks the address after the organisation is found and before the body is read; handlers count failures through `signInFailed`.
- One WARN when an address reaches the limit (`route`, `client_addr`, `until`; never the staff ID).
- `cmd/vein-api` `serverDeps` reads `VEIN_SIGNIN_ADDRESS_LIMIT`, `VEIN_SIGNIN_ADDRESS_WINDOW`, `VEIN_TRUSTED_PROXIES` (none trusted by default).
- Docs: README settings rows, `vein.env.example`, `config.example.yaml`, the proxy rule in `src/deploy/README.md`. Full steps: the plan, Task 3.

## Implementation

### Round 1 — 2026-10-19

Commit `563b680` VEIN-142 feat(server): refuse sign-in from an address past the failed sign-in limit.

- `POST /api/v1/session` and `POST /api/v1/session/code` check the client address after the organisation is found and before the body is read; past the limit they answer 429 `locked` with `until`, whether or not the staff ID exists.
- Refusals (`invalid_credentials`, `locked`) count against the address via `call.signInFailed`; the person's own count works as before. Reaching the limit logs one WARN with `route`, `client_addr`, `until` (no staff ID).
- Settings: `VEIN_SIGNIN_ADDRESS_LIMIT` (100), `VEIN_SIGNIN_ADDRESS_WINDOW` (15m, 1m–24h), `VEIN_TRUSTED_PROXIES` (none). Bad values are refused by name.
- Docs: server README, deploy README, `vein.env.example`, `config.example.yaml`.
- Tests: 6 `TestAC68*` in `internal/httpapi/signin_limit_test.go` and `cmd/vein-api/signin_limit_test.go`. gofmt, go vet and `go test -race ./...` pass. No plan deviations.

## QA

## Feedback

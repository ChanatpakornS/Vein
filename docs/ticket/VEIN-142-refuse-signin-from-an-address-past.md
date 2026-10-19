---
id: VEIN-142
title: Refuse sign-in from an address past the limit
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 3)
acs: [AC-68]
deferred: []
depends_on: [VEIN-141]
status: todo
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

## QA

## Feedback

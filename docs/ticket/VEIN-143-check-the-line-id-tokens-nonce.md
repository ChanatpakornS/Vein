---
id: VEIN-143
title: Check the LINE ID token's nonce, issuer, audience and expiry
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 4)
acs: [AC-69]
deferred: []
depends_on: [VEIN-142]
status: todo
---

# VEIN-143 — Check the LINE ID token's nonce, issuer, audience and expiry

## Goal

The LINE callback links a person only with an ID token carrying the nonce Vein issued for that link request, issued by `https://access.line.me` for the organisation's channel, and not expired; any other is refused and nothing is linked.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-69 | Each link request has its own nonce; `UserID` refuses a token with the wrong nonce, issuer, audience or an expired one; the callback links nothing then | — |

## Design notes

- `line.Nonce(state)` is derived from the link request's state, so no column and no migration.
- The nonce goes in the consent URL and to LINE's verify endpoint; `LoginClient.UserID` itself checks `iss`, `aud` (the channel used), `exp` against `Now`, and `nonce`.
- The LINE stand-ins in the `httpapi` tests change. Full steps: the plan, Task 4.

## Implementation

## QA

## Feedback

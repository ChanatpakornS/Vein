---
id: VEIN-143
title: Check the LINE ID token's nonce, issuer, audience and expiry
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 4)
acs: [AC-69]
deferred: []
depends_on: [VEIN-142]
status: qa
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

### Round 1 — 2026-10-19

Commit `dcb89e9` VEIN-143 fix(line): link only with an ID token issued for the link request.

- Each link request gets its own nonce; the LINE callback links only when the ID token carries that nonce, LINE as issuer, the organisation's LOGIN channel as audience, and an unexpired `exp`. Otherwise nothing is linked and the link request cannot be retried with another answer.
- Files: `internal/line/login.go`, `store.go`, `login_test.go`, `nonce_test.go` (new); `internal/httpapi/line.go`, `line_checks_test.go` (new), `line_test.go`, `settings_test.go`; server README.
- Tests: `TestAC69EachLinkRequestHasItsOwnNonce`, `TestAC69UserIDRefusesAnIDTokenNotIssuedForThisRequest`, `TestAC69TheCallbackLinksOnlyWithAnIDTokenForTheRequest`, `TestAC69AnOrganisationsOwnChannelIsTheAudience`. gofmt, go vet, `go test -race ./...` pass.
- QA files changed as the plan's Task 4 prescribes (the `line.Provider` signature change made a QA-first update impossible): `vein024_acceptance_test.go` (the fake LINE server records the nonce and answers it with a future expiry), `vein034` and `vein056` (new method signatures only). No assertion changed.
- Deviation: the plan's README diff did not apply; the same one-line change was made by hand.

## QA

## Feedback

---
id: VEIN-143
title: Check the LINE ID token's nonce, issuer, audience and expiry
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 4)
acs: [AC-69]
deferred: []
depends_on: [VEIN-142]
status: done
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

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `2571c6d` added `internal/httpapi/vein143_acceptance_test.go`: `TestAC69QALINELoginChecksOverRealHTTP` (real `LoginClient` against a fake LINE server that does not check the nonce itself, three organisations: two with their own channel, one on the server's) and `TestAC69QALoginClientChecksEachClaim`. Covered: a nonce per request, a valid token, replay with the old or a new code, another request's code, refused nonce (other, missing, empty, the state), issuer (look-alike host, http, trailing slash, missing), audience (other organisation's, server's at an organisation with its own, missing, a list), expiry (exactly now, a second ago, missing). 57 AC-69 tests pass; full suite 10,368 pass, 0 fail, 0 skipped; gofmt and go vet clean. The three earlier QA files keep every assertion.

Coverage (`--ticket VEIN-143 --check`): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

## Feedback

### Round 1 — 2026-10-19 (PASS)

Reviewed: `dcb89e9` (code-improver) and QA round 1. The reviewer confirmed single use of the link request (`Claim` deletes it in the committed transaction, refused answers cannot be retried), the per-organisation audience, fail-closed expiry with no leeway, and that no state, code, token or nonce is logged.

**Blocking from the review:** none. Two correctness-labelled findings were traced and judged non-blocking:
- The nonce is an unkeyed hash of the state, which travels in the same URL. A code issued for one request still carries that request's nonce, so injecting it into another session's callback is refused; a keyed or stored nonce would add no protection against that. The doc comment should say the guarantee comes from the state's session binding and single use.
- An empty `ChannelID` would pass the audience check against a missing `aud`. Not reachable: `lineProvider` uses an organisation's connected channel or the server's, and with neither LINE is off; LINE's token endpoint also refuses an empty `client_id`. A one-line guard could ride along.

**Non-blocking (for the story review):**
1. `line/store.go:47` document that the nonce is derived from the state (above).
2. `line/login.go:89` refuse an empty `ChannelID` up front (above).
3. `line/store.go:123` `Link` returns `ErrExchange` for a malformed user ID; a dedicated error would be clearer.
4. `line/store.go:64` and `:92` the 32-byte state length is written twice; use one constant.
5. `httpapi/line.go:93` `changed` is a string ("unknown" or a bool) for logging only; the placeholder `return back(lineFailed)` relies on `after` replacing it.
6. `httpapi/line_checks_test.go:114` no malformed `sub` case at the callback (`exp == now` is now covered by QA).

Result: done in round 1. AC-69 pass.


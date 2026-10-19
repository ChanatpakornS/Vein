---
id: VEIN-142
title: Refuse sign-in from an address past the limit
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 3)
acs: [AC-68]
deferred: []
depends_on: [VEIN-141]
status: done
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

### Round 2 — 2026-10-19

Commit `b4f4b88` VEIN-142 fix: read the clock once per sign-in and refuse IPv4-mapped trusted prefixes.

- Feedback 1: `c.now` is read once when the call is built, before the limit check; `Refused` and the count both use it. Test `TestAC68ASignInIsCheckedAndCountedAtOneMoment`.
- Feedback 2: `ParseTrusted` refuses an IPv4-mapped prefix (including `/128`) with "item N is an IPv4-mapped prefix; write the IPv4 prefix"; a bare mapped address is still unmapped. Test `TestAC68AnIPv4MappedTrustedPrefixIsRefused`.
- Feedback 3: `Refused`'s doc comment says a burst in flight can pass the limit by its size.
- Ride-alongs: the serve comment now says the check runs after the organisation lookup and the count spans organisations; `NewServer` panics on a negative `SignInLimit` or `SignInWindow` (`TestAC68ANegativeSignInLimitOrWindowPanics`).
- Deviation: `c.now` is now read before the body is read on every route, so non-sign-in routes take the request time up to the body-read time earlier (bounded by `BodyTimeout`).
- gofmt, go vet, `go test -race ./...` pass.

### Round 3 — 2026-10-19

Commit `0a34f97` VEIN-142 fix: read the clock early only on sign-in routes.

- Feedback round 2 item 1: `serve` builds the call without `now`. Limited routes read `c.now` before the limit check; every other route reads it after the body and prepare, just before `db.InOrg`. One reading per request. Test `TestAC68OtherRoutesReadTheClockAfterTheBody` (order `[body clock]`). Round 2's deviation is withdrawn.
- `TestAC68ASignInIsCheckedAndCountedAtOneMoment` now covers `/session` and `/session/code`.
- gofmt, go vet, `go test -race ./...` pass.

## QA

### Round 3 — 2026-10-19

**Verdict: PASS.** Commit `d9cd34e` added `TestAC68QAADeadlineIsJudgedAfterTheBody` (a session expiring during a slow body, a release whose cutoff passes during a slow body, a session expiring while waiting for a prepare slot; all three fail on the round 2 code) and `TestAC68QAOtherRoutesReadTheClockOnce`. 105 AC-68 tests and subtests pass; full suite 10,311 pass, 0 fail, 0 skipped; gofmt and go vet clean.

Coverage (`--ticket VEIN-142 --check`): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

### Round 2 — 2026-10-19

**Verdict: PASS.** Commit `1a68ea9` added `TestAC68QAOneClockReadingPerSignIn` (fails on round 1 code) and `TestAC68QAAnIPv4MappedProxyIsRefusedAtStartup`. 95 AC-68 tests and subtests pass; full suite 10,301 pass, 0 fail, 0 skipped; gofmt and go vet clean. All three round 1 blocking items are fixed.

Coverage (`--ticket VEIN-142 --check`): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

QA found no test or AC broken by the earlier clock read on every route.

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `c0372bd` added `internal/httpapi/signin_limit_qa_test.go` (`TestAC68QARefusalComesAfterTheOrgAndBeforeTheBody`, `TestAC68QAOnlyRefusedSignInsCount`, `TestAC68QAAPersonLockedRefusalCountsAgainstTheAddress`, `TestAC68QAAddressKeys`, `TestAC68QAReachingTheLimitLogsTheRoute`) and `cmd/vein-api/signin_limit_qa_test.go` (`TestAC68QATheSignInSettingsAtTheirLimits`). 85 AC-68 tests and subtests pass; full suite 10,291 pass, 0 fail, 0 skipped; gofmt and go vet clean.

Coverage (`--plan`): `Summary: pass 2 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 2 · not started 0` (AC-69 and AC-70 belong to VEIN-143 and VEIN-144). `--ticket VEIN-142 --check`: pass 1, Check: PASS.

Optional note: the limiter is shared across organisations (as planned); no test pins that.

## Feedback

### Round 3 — 2026-10-19 (PASS)

Reviewed: `0a34f97` (code-improver) and QA round 3. The reviewer confirmed only the two sign-in routes read the clock before the body, every other route reads it after the body and prepare, each request reads it once, and no path reaches a handler with a zero time.

**Blocking from the review:** none.

**Non-blocking (for the story review):**
1. `api.go:300` "already read" is inferred from `c.now.IsZero()`; an injected clock returning the zero time would read twice. An explicit flag would be clearer.
2. `api.go:257` the comment "One reading of the clock serves the whole request." now sits where the clock is not read; move or reword it.
3. `signin_limit_test.go:268` the body-then-clock order is tested on one body route only; no `[clock body]` assertion for a sign-in route, no no-body route case.
4. Still open from earlier rounds: short IPv6 prefixes covering the mapped range; count inside the transaction; `ErrLocked` counting; full IP in the WARN; `signInLimit` rename.

Result: done in round 3. AC-68 pass.

### Round 2 — 2026-10-19

Reviewed: `b4f4b88` (code-improver) and QA round 2. Fixes 2 and 3 and both ride-alongs are correct.

**Blocking (for round 3):**
1. `api.go:259` the round 2 fix reads `c.now` before the body read on every route, not only sign-in. The gap is the body read (up to `BodyTimeout`) plus the wait for a prepare slot plus the prepare work, and a client controls the first part by sending slowly. Handlers that check deadlines against `c.now` then use a stale time: a trade action could be accepted after its cutoff (`request.go:188` `cutoffPassed`, `trades.go:340` `CanRelease`), and `auth.Lookup` (`api.go:347`, `:386`) could accept a session that expired in the gap. Read the clock early only on limited (sign-in) routes, for the check and the count; every other route reads it after the body and prepare, as before round 2. The ticket's round 2 deviation note ("bounded by `BodyTimeout`") was wrong and is withdrawn.

**Non-blocking:**
2. `addrlimit/client.go:94` a short IPv6 prefix that covers the mapped range (`::/0`, `::/80`) is still accepted and can never match an unmapped hop. Needs an unusual config; for the story review.
3. Still open from round 1: items 4, 5, 6 and 9 (count inside the transaction, `ErrLocked` counting, full IP in the WARN, `signInLimit` rename).
4. `TestAC68ASignInIsCheckedAndCountedAtOneMoment` covers only the password route, not `/session/code`.

### Round 1 — 2026-10-19

Reviewed: `563b680` (code-improver) and QA round 1.

**Blocking (for round 2):**
1. `api.go:259` and `:292` read the clock twice: the limit check uses `s.Now()` and the count later uses `c.now`, so under an injected clock the check and the count can fall in different windows. Read the clock once, before the limit check, and reuse `c.now`.
2. `addrlimit/client.go:97` `ParseTrusted` keeps an IPv4-mapped prefix such as `::ffff:10.0.0.0/104` as a v6 prefix, but hops are unmapped, so it never matches. Now that `VEIN_TRUSTED_PROXIES` feeds it, that silently untrusts the proxy and every client shares its address, locking everyone out after 100 failures. Refuse such a prefix with an error naming the item's position (or unmap it and adjust the bits).
3. `addrlimit/limiter.go:75` `Refused` and `Fail` are separate calls, so a burst from one address can pass the limit by the number in flight. Say so in `Refused`'s doc comment.

**Non-blocking:**
4. `routes.go:260` the address is counted inside the transaction, so a failed commit rolls back the person's count but not the address's. The effect is one extra count against the address; kept as is.
5. `routes.go:249` `ErrLocked` counts against the address as well as `ErrInvalidCredentials` (the plan's decision). Staff behind one NAT retrying a locked colleague spend the shared budget. For the story review.
6. `routes.go:262` the WARN logs the full client IP under `client_addr` (plan decision D7). That is personal data under PDPA; for the story review. Could log the counted network instead, through a `logging` key helper.
7. `api.go:256` the comment says a refused address costs no database work, but the organisation lookup has run; also the count is shared across organisations. Correct the comment (ride along).
8. `api.go:134` a negative `SignInLimit` or `SignInWindow` passed to `NewServer` directly panics in `addrlimit.New` without naming the `Deps` field (ride along).
9. `api.go:106` `server.signInLimit` (limiter) sits beside `Deps.SignInLimit` (int); rename to `signInFailures`.


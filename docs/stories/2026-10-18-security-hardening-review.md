# Vein Security Hardening — Address Lockout, LINE Login Checks, Host-Only Cookie and Quiet Errors — Story Review

## Overview

The story closes the four security items M1 left for before real users arrive:
- After 100 failed sign-ins in 15 minutes, a network address is refused, whatever staff IDs it tried.
- The LINE Login callback now checks the nonce, issuer, audience and expiry.
- The session cookie is now `__Host-vein_session`.
- A `vein-api` command error names the argument's position, never its value.

All 5 tickets (VEIN-140 to VEIN-144) are done, all 4 ACs pass, and CI checks the whole story. **Recommendation: Accept.** Six delivery decisions under Deviations need the product owner's attention. None of them blocks.

## Acceptance criteria coverage

```
ac_coverage: go test -json ./... in /home/user/Vein/src/server
# AC coverage — Vein Security Hardening — Address Lockout, LINE Login Checks, Host-Only Cookie and Quiet Errors

Scope: whole story (4 ACs). Tests read: 10392.

| AC | Title | Tickets | Tests | Status |
|---|---|---|---|---|
| AC-68 | Lockout per address | VEIN-141 (deferred), VEIN-142 | 105 pass | pass |
| AC-69 | LINE Login checks | VEIN-143 | 57 pass | pass |
| AC-70 | Host-only session cookie | VEIN-144 | 23 pass | pass |
| AC-71 | No secret in a command error | VEIN-140 | 97 pass | pass |

Summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

Warning: tests name ACs that are not in the story: AC-01 … AC-67

Check: PASS
```

Notes on the report:
- The warning lists only ACs from M1 and the data-safety story. The same run reads their tests, so the warning is expected.
- "(deferred)" next to VEIN-141 means that ticket built the limiter and left the refusal to VEIN-142. It does not mean AC-68 is deferred.
- 10,392 tests read matches VEIN-144's QA full-suite count (10,392 pass, 0 fail, 0 skipped).

## Tickets

| Ticket | Title | Status | ACs |
|---|---|---|---|
| VEIN-140 | Refuse unexpected command arguments by position | done | AC-71 |
| VEIN-141 | Count failed sign-ins per client address | done | AC-68 (limiter and client address; refusal handed to VEIN-142) |
| VEIN-142 | Refuse sign-in from an address past the limit | done (3 rounds) | AC-68 |
| VEIN-143 | Check the LINE ID token's nonce, issuer, audience and expiry | done | AC-69 |
| VEIN-144 | Name the session cookie `__Host-vein_session` and check the story in CI | done | AC-70 |

## Business fit

| User story | Verdict | Evidence |
|---|---|---|
| As the hospital, I want password guessing across many staff IDs slowed down, so that a weak password is not found by spraying. | met | AC-68 pass (105 tests): `TestAC68SignInIsRefusedFromAnAddressPastTheLimit`, `TestAC68ASuccessDoesNotClearTheAddressCount`, `TestAC68APersonsOwnLockoutKeepsWorking`, `TestAC68BehindATrustedProxyEachClientCountsApart`, `TestAC68TheSignInLimitComesFromTheSettings`, `TestAC68ALimiterRefusesAnAddressUntilTheWindowEnds`, `TestAC68QARefusalComesAfterTheOrgAndBeforeTheBody`, `TestAC68QAAPersonLockedRefusalCountsAgainstTheAddress`, `TestAC68QAClientCannotSpoofItsAddress`, `TestAC68QATheSignInSettingsAtTheirLimits`, `TestAC68ASignInIsCheckedAndCountedAtOneMoment` (both routes), `TestAC68QAADeadlineIsJudgedAfterTheBody`. |
| As a staff member, I want my LINE account linked only by a LINE answer meant for my own request, so that nobody can link theirs to me. | met | AC-69 pass (57 tests): `TestAC69EachLinkRequestHasItsOwnNonce`, `TestAC69UserIDRefusesAnIDTokenNotIssuedForThisRequest`, `TestAC69TheCallbackLinksOnlyWithAnIDTokenForTheRequest`, `TestAC69AnOrganisationsOwnChannelIsTheAudience`, `TestAC69QALINELoginChecksOverRealHTTP` (replay with the old or a new code, another request's code, a wrong or missing nonce, look-alike issuer, another organisation's audience, expiry at exactly now), `TestAC69QALoginClientChecksEachClaim`. |
| As the hospital, I want the session cookie bound to Vein's exact host, so that no sibling subdomain can set or read it. | met | AC-70 pass (23 tests): `TestAC70OverHTTPSTheSessionCookieIsHostOnly`, `TestAC70OverPlainHTTPTheCookieKeepsWorking`, `TestAC70QAOverHTTPSTheSessionCookieIsHostOnly` (real TLS; set, sign-out and stale-session clears; old names refused), `TestAC70QAOverPlainHTTPTheDevCookieKeepsWorking`, the `AC-70/off localhost` journey subtest. |
| As an operator, I want command errors never to print secrets, so that a log or a screen share does not leak a database password. | met | AC-71 pass (97 tests): `TestAC71ACommandErrorNamesThePositionNeverTheValue`, `TestAC71CreateOrgReadsItsFlagsInEveryForm`, `TestAC71TheProcessPrintsNoValue`, `TestAC71QATheProcessNeverPrintsAnUnexpectedArgument` (23 forms × text and JSON logs, run as the real process), `TestAC71QACreateOrgStillTakesEachFlagInEachForm` (7 flags × 4 forms). |

The story has no In-scope or Out-of-scope lists, so the scope check was made against the user stories and ACs. Nothing was built outside them; the extra pieces support the ACs (the CI coverage lines, `VEIN_TRUSTED_PROXIES` and per-/64 IPv6 keys so "network address" holds behind a proxy and on IPv6, and startup refusals of bad settings). Nothing the user stories or ACs ask for is missing.

## Deviations and open items

**Decisions that widen or narrow the story (for the product owner to confirm)**

Items 1 to 5 come from the plan's decisions D2, D6, D7, D8 and D10, which were in the plan approved at the design gate ("Approve all", 2026-10-18). They are listed again because their effects are easier to judge now.

1. **VEIN-142: `locked` refusals count against the address, not only wrong passwords (D2).** AC-68 says "failed sign-ins"; delivery counts both `invalid_credentials` and `locked`. Staff behind one NAT who keep retrying a locked colleague use up the shared 100-attempt budget, and the whole address can be locked out.
2. **VEIN-142: the warning logs the full client IP (D7).** When an address reaches the limit, one WARN records `route`, `client_addr` (the full IP) and `until`. Under the PDPA an IP address can be personal data, kept as long as the other logs. The alternative is to log the counted network (the /24 or /64 key) instead.
3. **VEIN-141/142: one limiter is shared by all organisations.** Failures at one hospital's host count against the same address at another's. No test pins this.
4. **VEIN-143: the LINE nonce is derived from the state, not stored (D8).** `line.Nonce(state)` is an unkeyed hash of the state. Protection comes from the state being tied to the session and usable once; a random or keyed nonce would add nothing against code injection. No migration was needed.
5. **VEIN-144: the old `vein_session` cookie is not honoured (D10).** **Everyone must sign in once after this release**; this goes in the PR release note. The old cookie is never cleared, which is harmless.
6. **VEIN-144: a non-localhost base domain needs HTTPS.** If such a host is served over plain HTTP, the browser drops the cookie: sign-in answers 200 and the next request gets `no_session`. The Secure flag already caused this before the ticket; the server README says to serve over HTTPS. There is no startup warning.

**ACs whose evidence is weaker than their wording**

- **AC-68, "refused until the window ends":** `Refused` and `Fail` are separate calls, so a burst already in flight can pass the limit by its size (documented, not prevented). Counts live in one process's memory (D6): a restart clears them, and several `vein-api` processes would each keep their own. When the 100,000-address table is full of live windows, a new address is not counted.
- **AC-68, "a ward sharing one address is not locked out by normal mistakes":** 100 failures in 15 minutes is a reasoned default, not a measured one, and item 1 makes the budget easier to spend.
- **AC-68, behind a proxy:** with `VEIN_TRUSTED_PROXIES` unset (the default), every client behind a reverse proxy shares the proxy's address; the deploy README states the rule. A short IPv6 trusted prefix covering the mapped range (`::/0`, `::/80`) is still accepted and never matches.
- **AC-70, "over plain HTTP on a development host":** proven for localhost only (item 6).

**Risks for the pilot**

- Forced sign-in for everyone at release (item 5). Tell the wards beforehand.
- A shared ward or hospital NAT can reach 100 refusals in 15 minutes and lock everyone behind it out of sign-in until the window ends. Watch for the WARN; the fix is to raise `VEIN_SIGNIN_ADDRESS_LIMIT`.
- Putting Vein behind a reverse proxy without setting `VEIN_TRUSTED_PROXIES` gives all users one address and one budget.
- The CI coverage step was run locally as bash for all three stories and passed; no GitHub Actions run has been seen.

**Non-blocking follow-ups for the small-change lane**

- VEIN-140: `---name` and `-h=x` are handled loosely (harmless); the flag lookup loop in `args.go` has no `break`.
- VEIN-141: with a full table of live entries, each new address scans up to 100,000 entries under the lock (unmeasured); remember the earliest expiry instead.
- VEIN-142: log the counted network instead of the full IP (item 2); revisit counting `ErrLocked` (item 1); move the address count out of the transaction; refuse short IPv6 trusted prefixes covering the mapped range; rename `server.signInLimit` to `signInFailures`; use an explicit flag instead of `c.now.IsZero()` (`api.go:300`); reword the "One reading of the clock" comment (`api.go:257`); add a `[clock body]` assertion for a sign-in route; pin the limiter being shared across organisations.
- VEIN-143: document that the nonce is derived from the state; refuse an empty `ChannelID` up front; give a malformed user ID its own error; one constant for the 32-byte state length; tidy the `changed` logging string and the placeholder `return back(lineFailed)`; add a malformed-`sub` callback case.
- VEIN-144: startup warning for plain HTTP off localhost; clear the old `vein_session` cookie; have the journey test share the cookie name or fail clearly when none is set.

## Recommendation

Accept. All four ACs pass with Check: PASS, every user story is met, and no ticket has an open blocking finding. Before accepting, confirm three things:
- Logging the full client IP in the address-limit WARN is acceptable under the PDPA; otherwise ask for the counted network instead.
- Counting `locked` refusals against a shared address, with one limiter across all organisations, is the behaviour you want.
- The pilot is told that everyone signs in once after the cookie rename ships, and that any non-localhost deployment is served over HTTPS.

## Decision (human gate)

- **Decision:** Accepted / Rejected
- **By:** name
- **Date:** YYYY-MM-DD
- **Notes:** ...conditions, or the follow-up tickets created from a rejection

---
id: VEIN-144
title: Name the session cookie __Host-vein_session and check the story in CI
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 5)
acs: [AC-70]
deferred: []
depends_on: [VEIN-143]
status: done
---

# VEIN-144 — Name the session cookie __Host-vein_session and check the story in CI

## Goal

Over HTTPS the session cookie is `__Host-vein_session` (Secure, HttpOnly, Path=/, no Domain); over plain HTTP on localhost it is `vein_dev_session`; `vein_session` is not honoured; CI checks this story whole.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-70 | The cookie's name and attributes over HTTPS and plain HTTP; the old name is not read; clearing works | — |

## Design notes

- `sessionCookie()` returns `__Host-vein_session` when cookies are Secure, `vein_dev_session` otherwise; clearing sends the same attributes.
- About 9 tests change for the new names; `typescript-standards` skill and README row updated.
- CI: the security-hardening line switches from `done` to `all`, pinned by `TestVEIN144TheCheckJobChecksTheWholeSecurityHardeningStory`.
- Release note for the pull request: everyone signs in once after this ships. Full steps: the plan, Task 5.

## Implementation

### Round 1 — 2026-10-19

Commit `0c8ab2e` VEIN-144 fix(server): name the session cookie __Host-vein_session; check the story in CI.

- Over HTTPS the session cookie is `__Host-vein_session`; over plain HTTP it is `vein_dev_session`; the old `vein_session` is no longer read. `(*server).sessionCookie()` picks the name from `SecureCookies` and is used in `serve`, both reads in `run`, `setSession` and `clearSession` (cleared with the same attributes it was set with).
- Tests: `TestAC70OverHTTPSTheSessionCookieIsHostOnly`, `TestAC70OverPlainHTTPTheCookieKeepsWorking`, `TestVEIN144TheCheckJobChecksTheWholeSecurityHardeningStory`, and an `AC-70/off localhost` journey subtest.
- `.github/workflows/ci.yml`: the security-hardening line is now `coverage all`. Server README `VEIN_BASE_DOMAIN` row and the typescript-standards skill line updated.
- QA files changed exactly as Task 5 Step 1 prescribes: `vein022`, `vein024`, `vein034`, `vein035` acceptance tests rename `"vein_session"` to `"vein_dev_session"`.
- gofmt, go vet, `go test -race ./...` pass; `ac_coverage.py --story … --check`: AC-68 to AC-71 pass, Check: PASS. No plan deviations.
- Release note for the PR: everyone signs in once after this ships.

## QA

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `2233df9` added `internal/httpapi/vein144_acceptance_test.go`: `TestAC70QAOverHTTPSTheSessionCookieIsHostOnly` (real TLS: the `__Host-` attributes on set, sign-out and stale-session clears; the old `vein_session` and `vein_dev_session` names refused; another organisation's host refused) and `TestAC70QAOverPlainHTTPTheDevCookieKeepsWorking` (dev name, not Secure, sign-out clears it, other names refused). 23 AC-70 tests pass; full suite 10,392 pass, 0 fail, 0 skipped; gofmt and go vet clean. The CI check step, run as bash, passes for all three stories. `src/web` does not depend on the cookie name. The four earlier QA files keep every assertion.

Coverage (whole story, `--check`): `Summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS (AC-68 105, AC-69 57, AC-70 23, AC-71 97).

## Feedback

### Round 1 — 2026-10-19 (PASS)

Reviewed: `0c8ab2e` (code-improver) and QA round 1. The reviewer confirmed set and clear both use `sessionCookie()` with Path=/, no Domain, HttpOnly, SameSite=Lax and Secure in HTTPS mode; every read and write goes through the one name; `checkUnsafe` is untouched; the ci.yml line has the `coverage all <story> || status=1` form and its guard test matches.

**Blocking from the review:** none. One correctness-labelled finding was traced and judged non-blocking: a non-localhost base domain served over plain HTTP gets a `__Host-` Secure cookie the browser drops, so sign-in answers 200 and the next request `no_session`. That was already true of the Secure flag before this ticket; production is served over HTTPS.

**Non-blocking (for the story review):**
1. `cmd/vein-api/main.go:385` the server README already says to serve over HTTPS off localhost; a startup warning could make a plain-HTTP deployment easier to diagnose.
2. `api.go:372` the old `vein_session` cookie is never cleared; browsers keep sending it until it expires. Harmless.
3. `session_cookie_test.go:78` the stale-session clear (401 path) is not checked for the `__Host-` attributes. (Covered by QA in `2233df9`.)
4. `session_cookie_test.go:95` the plain-HTTP test does not check the clearing cookie. (Covered by QA in `2233df9`.)
5. `cmd/vein-api/journey_test.go:69` the journey browser tracks the literal `__Host-vein_session`; use a shared name or fail clearly when no cookie is set.

Result: done in round 1. AC-70 pass; the security-hardening story is checked whole in CI.


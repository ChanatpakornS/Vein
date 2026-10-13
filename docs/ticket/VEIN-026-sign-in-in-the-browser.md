---
id: VEIN-026
title: Sign in in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 14)
acs: [AC-09]
deferred: []
depends_on: [VEIN-025]
status: done
---

# VEIN-026 — Sign in in the browser

## Goal

An invited person signs in at their subdomain with their code, sets a password, and is asked to link LINE with consent, in Thai by default.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Finished: first sign-in, set password, link LINE with consent or skip, sign in, home; Vitest screen tests named `AC-09 …` and `TestAC09AnInvitedPersonSignsInToTheApp` driving the journey through the real server and database | — |

## Design notes

- Plan 2 Task 14 was rewritten on 2026-10-08 for the Next.js static export and verified in Chromium; follow the plan.
- Pages `app/first-sign-in`, `app/set-password`, `app/sign-in`, `app/(member)/page.tsx`, `app/(member)/link-line`; screens in `src/screens/`; `SessionGate` in `app/(member)/layout.tsx` sends people without a session to sign in and people without a password to set one.
- Tests use the `next/navigation` stand-in; Vitest results reach the coverage script through `pnpm test:json` (`--results src/web/test-results/vitest.json`).
- Proof: Vitest tests named `AC-09 first sign-in …` and `TestAC09AnInvitedPersonSignsInToTheApp`.
- Full steps and verified code: the plan, Task 14.

## Implementation

### Round 1

- **Commits:** `4deaccb` VEIN-026 feat(web): first sign-in, password and LINE consent screens
- **Files:** `src/server/cmd/vein-api/journey_test.go` (new, `TestAC09AnInvitedPersonSignsInToTheApp`, 8 subtests); `src/web/app/(member)/page.tsx` (moved), `app/(member)/layout.tsx`, `app/(member)/link-line/page.tsx`, `app/sign-in`, `app/first-sign-in`, `app/set-password`; `src/browser.ts`, `src/api/client.ts`, `queries.ts`, `th.json`, `en.json`, `src/test/session.ts`; components `ErrorMessage`, `Field`, `SessionGate` (+test), `Frame.test.tsx`; screens `SignIn`, `FirstSignIn`, `SetPassword`, `LinkLine`, `Home`, each with a test.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; pnpm `install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (35, three runs), `test:json`, `build` (six static routes), `check:api` exit 0; coverage with `--results src/web/test-results/vitest.json --ticket VEIN-026 --check` PASS (AC-09 pass). Chromium at 360 px against the served build: the whole journey, client navigation, LINE consent box gating the button, English kept after reload, failure and 404 pages, sign-out and password sign-in, no CSP violation; with a channel set, "Link LINE" goes to LINE's authorize URL with this host's callback (intercepted).
- **Plan deviations:** sign-out uses `unwrapEmpty`; `org.unavailable` kept; `HomeScreen` keeps round 2's loading rule and disables sign-out while pending; extra Home and Frame tests (35 tests rather than 23).
- **Not done:** none.

### Round 2

- **Commits:** `292e96b` VEIN-026 fix: session expiry, failure states, double submits and LINE result in sign-in screens
- **Files:** `src/web/src/api/queries.ts`; components `ErrorMessage` (+ new test), `Field`, `useFocusOnError.ts` (new), `SessionGate` (+test); `th.json`, `en.json`; screens `FirstSignIn`, `SignIn`, `SetPassword`, `LinkLine` (each with its test), `HomeScreen.test.tsx`
- **Fixes:** (1) a shared query and mutation cache handler: 401 (except `invalid_credentials`) ends the cached session, 403 `password_required` sends the person to set a password; sign-out treats 401 as signed out. (2) Set password shows a failed session load. (3) the gate shows an error only with no session data. (4) `bad_origin`, `payload_too_large`, `unsupported_media_type` in both languages. (5) lock text without a valid `until` says "later" (`lock.later`); another day adds the date (`lock.onDate`). (6) the link button stays disabled once started; a non-`https:` authorize URL is refused; `?result=linked` gives way to the failure text when the session says `lineLinked: false`. (7) forms sit in a `<fieldset>` disabled while sending and after success, and the handler ignores a second submit.
- **Ride-alongs:** current-password field fixed at submit; server error cleared before the mismatch check; `aria-invalid` and the error id in `aria-describedby`; focus moves to the first invalid field or the alert; the listed failure-path tests.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; pnpm `install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (77, three runs), `test:json`, `build`, `check:api` exit 0; coverage `--results … --ticket VEIN-026 --check` PASS (AC-09 pass, 343 tests).
- **Not done:** item 6's "success only when the session says linked" is applied only when the session is known, because QA's `result=linked` test renders the screen without a session; inside `SessionGate`, the only place the screen renders in the app, the session is always known, so the behaviour is the same.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; pnpm `install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (46), `test:json`, `build`, `check:api` exit 0; coverage with `--results src/web/test-results/vitest.json --ticket VEIN-026 --check --list-tests` PASS (AC-09 pass, 325 tests); the new QA file three times, no flakes; Chromium at 360×740 against the served build and the test database, 63 of 63 checks.
- **Tests added:** commit `8be46e1`, `src/web/src/screens/AC09Journey.qa.test.tsx` (11): the whole journey against a stateful fake API (unknown staff ID and wrong code read alike, lower-case code, no-password redirect, password rules, no call before consent, skip, sign-out, used code refused, password sign-in); each LINE `result` in Thai and English; an unknown `result`; lock with its time; English first sign-in; signing out leaves nothing on the page.

| AC | Tests | Result |
|---|---|---|
| AC-09 | `TestAC09AnInvitedPersonSignsInToTheApp/AC-09/*` (8); `SessionGate`, `FirstSignInScreen`, `SetPasswordScreen`, `LinkLineScreen` `AC-09 …`; `AC09Journey.qa.test.tsx` (11); earlier tickets' AC-09 tests | pass |

- **Browser run:** Thai by default, English kept after reload; wrong code, unknown staff ID and wrong password read alike; lock after 10 with its time; password rule tied to the field; no password sends member pages to set one; consent box gates the button; each `result` message; sign-out ends the session and Back shows no member data; another organisation's subdomain has no session; labels and `role="alert"` errors; no sideways scroll at 360 px; no CSP violations.
- **Line coverage:** cmd/vein-api 97.6%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 90.1%, line 80.8%, names 100.0%, org 95.8%, people 95.4%, rbac 83.5%, testdb 73.9%, track 95.2%.
- **Notes:** focus does not move to errors; the "not the staff ID" password rule was not exercised in the browser; QA organisations left in `vein_test`.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `queries.ts:20-38`, `HomeScreen.tsx:31-35`: a 401 or 403 `password_required` from a mutation never reaches the session cache, so a person whose session expired is stuck on Set password, Link LINE or Home; sign-out on a dead session throws and never leaves Home. Add a `MutationCache` with the same handling as the query cache, and treat 401 on sign-out as signed out. (review)
  2. `SetPasswordScreen.tsx:32`: a failed `GET /session` shows "Loading…" forever; render the error. (review)
  3. `SessionGate.tsx:29`: a failed background refetch with good data cached replaces the member area with an error; show the error only when there is no data. (review)
  4. `th.json`, `en.json`: `bad_origin`, `payload_too_large` and `unsupported_media_type` fall back to "something went wrong"; add them in both languages (`bad_origin`: reload, or open the app from the hospital's own address), with a test per code. (review)
  5. `ErrorMessage.tsx:17-22`: `locked` shows "Invalid Date" or an unfilled time without a valid `until`, and a time alone when the lock ends another day; skip the time when invalid and add the date when it is not today. (review)
  6. `LinkLineScreen.tsx`: `?result=linked` is shown as fact from the URL alone; show success only when the session says `lineLinked`, otherwise the form with the failure text. The link button re-enables after success, so a second click starts a second state; keep it disabled once started, and follow `authorizeUrl` only if it is `https:`. (review)
  7. `FirstSignInScreen.tsx:25-31`, `SignInScreen.tsx:23-30`, `SetPasswordScreen.tsx:46-49`: the submit button re-enables between success and navigation, so a second tap resends a used code or fails `wrong_password`; keep forms disabled on success and guard the submit handler. (review)
- **Non-blocking** (ride along): latch `needsCurrent` so the current-password field does not flash in after success, and reset the server error before the mismatch check (review); `aria-invalid` and the error id in `aria-describedby` on fields, and move focus to the first invalid field or the alert after a failed submit (review; QA); tests for the failure paths listed by the review (wrong_password and no_session on PUT, a 500 on the gate, a failed sign-out, English error renders, cache cleared after sign-out). Left: a session-less return from LINE lands on sign-in without its result, because `/link-line` is inside the gate (review); clear member queries on sign-in as another person once member data exists beyond the session (review).

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./...` exit 0, pnpm `format:check`, `lint`, `typecheck`, `test:json`, `build`, `check:api` exit 0, coverage `--results src/web/test-results/vitest.json --ticket VEIN-026 --check` PASS (AC-09 pass).
- **Blocking:** none. Items 1–5 and 7 fixed; item 6 accepted as done, since inside the gate the session is always known.
- **Non-blocking** (left): a session-less return from LINE lands on sign-in without its result; clearing member queries on sign-in as another person, once member data exists beyond the session.

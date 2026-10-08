---
id: VEIN-018
title: Store credentials and sessions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 6)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-016, VEIN-017]
status: done
---

# VEIN-018 — Store credentials and sessions

## Goal

Invite, sign in with a code or password, set a password, look up a session and sign out, all inside one organisation's transaction.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Invite with a one-time code (72 hours, single use); sign in with the code or a password; ten failures lock sign-in for 15 minutes; every refusal reads the same; signing in with a code clears the password and ends other sessions | VEIN-026 |
| AC-58 | `credentials` and `sessions` are tenant tables under the README's rules; a session token of one organisation finds nothing in another | VEIN-023 |

## Design notes

- From VEIN-017: `SignIn` refuses a secret longer than `MaxPasswordLength*4` bytes before `Verify` or `Waste`, answering exactly as for a wrong password.
- `0007_auth.sql` and `internal/auth/store.go`; only token hashes are stored.
- Writes run in savepoints and map refusals (README rule 10); the caller commits even after a refusal so the failed attempt is counted.
- Full steps and verified code: the plan, Task 6.

## Implementation

### Round 1

- **Commits:** `84e2969` feat(auth): credentials, one-time code invites and sessions (prefixed `VEIN-018`)
- **Files:** `internal/db/migrations/0007_auth.sql` (new, matches the plan's pin), `internal/db/migration_pins_test.go`; `internal/auth/store.go`, `store_test.go`, `store_internal_test.go` (new)
- **Checks:** red step failed as the plan expects (`undefined: auth.Invite`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (10 packages); the tenant guard accepts both new tables with no allowlist entry; coverage script `--ticket VEIN-018 --check` PASS (AC-09 23 tests, AC-58 pass).
- **Plan deviations:** the VEIN-017 carry-over: `maxSecretBytes` (512) and `hashable`; an over-long secret is never hashed, reads as a wrong password, counts toward the lock, in `SignIn` and also in `SignInWithCode` and `SetPassword`'s current password; extra subtests ("a secret too long to be a password reads and counts as a wrong one", "the longest password in bytes still signs in") and `TestHashableRefusesOnlySecretsLongerThanAnyPassword`; the 0006 pin kept at `b7d321…` (the plan's diff context was stale).
- **Not done:** none; no timing test proves an over-long secret is not hashed (the boundary test and review carry it).

### Round 2

- **Commits:** `5b0bb87` fix: count and lock SetPassword, waste a hash when locked, re-check the session (prefixed `VEIN-018`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `-count=5 -run TestAC09 ./internal/auth/` exit 0; all five new subtests failed first.
- **Feedback addressed:** `SetPassword` locks the row with `failed_attempts` and `locked_until`, refuses with `LockedError` while locked, counts a wrong or over-long current password through `credentialsRow.fail`, and resets the count on success; `checkLock` spends `Waste` before `LockedError` in `SignIn`, `SignInWithCode` and `SetPassword`; after the lock, `SetPassword` checks the session exists, is the person's and is unexpired, else `ErrNoSession`. Tests in `store_set_password_test.go` (wrong current passwords count with wrong sign-ins; refused while locked; a locked sign-in spends a hash; an expired session cannot set a password; a sign-in with a new code wins over a password set from the old session).
- **Plan deviations:** `SetPassword` takes `now`; QA's `store_concurrency_acceptance_test.go` gains that one argument; the `setPassword` test helper commits whatever the result, as the HTTP layer must.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (10 packages, 0 skipped); the concurrency tests `-count=10` exit 0; the 0007 SQL case script (one transaction as the owner, ROLLBACK) 79/79 pass, nothing left behind; coverage script `--ticket VEIN-018 --check` PASS.
- **Tests added:** commit `23d68ca`, `internal/auth/store_concurrency_acceptance_test.go`: `TestAC09ConcurrentSignIn` (two and racing sign-ins with one code make exactly one session; two and racing wrong passwords at nine failures reach the lock; two at eight failures are both counted) and `TestAC58SessionsStayInsideTheOrganisation` (a token stored in both organisations finds only the scoped one's person; signing out or setting a password across organisations changes nothing).
- **SQL case groups (0007):** structure 5/5, defaults and nullability 11/11, checks 8/8, uniqueness 5/5, composite foreign keys 6/6, unscoped `vein_app` 9/9, scoped to A 23/23, scoped to B 5/5, privileges 6/6, cascade 1/1.

| AC | Tests | Result |
|---|---|---|
| AC-09 | `TestAC09FirstSignIn/AC-09/*` (9), `TestAC09ConcurrentSignIn/AC-09/*` (5) | pass |
| AC-58 | `TestAC58SignInStaysInsideTheOrganisation/AC-58/*` (3), `TestAC58SessionsStayInsideTheOrganisation/AC-58/*` (3), SQL groups 1–10 | pass |

- **Line coverage:** cmd/vein-api 100.0%, auth 84.9%, db 90.5%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 95.8%, people 95.4%, testdb 74.5%, track 95.2%.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `store.go:236`: a wrong `current` password in `SetPassword` is neither counted nor refused while locked, so a stolen session can guess the password without limit. Lock and read `failed_attempts` and `locked_until` with the row, refuse with `LockedError` while locked, and count a wrong `current` through the same failure logic as `SignIn` (the caller commits after `ErrInvalidCredentials`). (review)
  2. `store.go:327`: a locked person's attempt returns before any hash, so it answers faster than an unknown ID or a wrong password and shows the staff ID exists. Spend the same hash before returning `LockedError`. (review)
  3. `store.go:220`: `SetPassword` does not re-check that the caller's session is still live after taking the row lock; a sign-in with a fresh code in between ends that session, yet the password is still set. Check the session in the same transaction after the lock and return `ErrNoSession` if it is gone. (review)
- **Non-blocking:**
  - Expired sessions are never deleted (`store.go:285`); the plan accepts this until the jobs table (A4).
  - `SignOut` treats a malformed session ID as success (`store.go:282`), as documented.

### Round 2 — 2026-10-08

- **Blocking:** none. Focused check by the orchestrator: the only QA-file change is the added `now` argument; `gofmt`, `go vet`, `go test -race -count=3 ./internal/auth/` and the coverage script's full run (`--ticket VEIN-018 --check`, PASS: AC-09 and AC-58) all clean.
- **Carried to VEIN-022:** the HTTP layer commits after `ErrInvalidCredentials` or `LockedError` from `SignIn`, `SignInWithCode` and `SetPassword`, so failures are counted.

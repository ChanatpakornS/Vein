---
id: VEIN-018
title: Store credentials and sessions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 6)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-016, VEIN-017]
status: qa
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

## QA

Pending.

## Feedback

None yet.

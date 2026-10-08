---
id: VEIN-018
title: Store credentials and sessions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 6)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-016, VEIN-017]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

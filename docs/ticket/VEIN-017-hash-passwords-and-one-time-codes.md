---
id: VEIN-017
title: Hash passwords and one-time codes
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 5)
acs: [AC-09]
deferred: [AC-09]
depends_on: []
status: qa
---

# VEIN-017 — Hash passwords and one-time codes

## Goal

Passwords and one-time codes are hashed with argon2id and checked; codes are typable; session tokens are random and stored only as a hash.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | The secrets behind invite and sign-in: argon2id hashes in PHC format with OWASP parameters, NIST password rules (8–128 characters, not the staff ID), 10-symbol Crockford base-32 codes read case- and hyphen-insensitively, constant-cost refusal for unknown staff IDs | VEIN-026 (the browser journey) |

## Design notes

- New package `internal/auth` (`hash.go`, `secrets.go`); adds `golang.org/x/crypto`.
- `Waste` evens out timing for unknown staff IDs; session tokens are 256-bit random, stored as SHA-256.
- Full steps and verified code: the plan, Task 5.

## Implementation

### Round 1

- **Commits:** `d6a171d` feat(auth): argon2id hashing, password rules, one-time codes and session tokens (prefixed `VEIN-017`)
- **Files:** `src/server/go.mod`, `go.sum`; `internal/auth/hash.go`, `secrets.go`, `hash_test.go`, `secrets_test.go`
- **Checks:** red step failed as the plan expects ("no non-test Go files"); `go test -race ./internal/auth/` exit 0 (`TestHasherHashesAndVerifies`, `TestVerifyRefusesAHashItCannotRead`, `TestCheckPassword`, `TestTokens`, `TestAC09OneTimeCodes/AC-09/*`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (10 packages).
- **Plan deviations:** none in the result; `golang.org/x/crypto v0.55.0` is a direct dependency, as the plan's `go.mod` shows.
- **Not done:** none; the browser journey for AC-09 is VEIN-026's.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-017
title: Hash passwords and one-time codes
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 5)
acs: [AC-09]
deferred: [AC-09]
depends_on: []
status: done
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

### Round 2

- **Commits:** `3587c03` fix: Waste verifies a fixed hash, codes refuse non-ASCII, Hash refuses bad parameters (prefixed `VEIN-017`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; the non-ASCII cases (U+0131, U+017F) failed before the fix.
- **Feedback addressed:** `Waste` runs `Verify` against a fixed hash made once per parameter set (`wasteHash`, a `sync.Map` keyed by `Hasher`), tested by `TestWasteVerifiesAgainstAFixedHashWithTheHashersParameters` and `TestWasteCostsAWrongPasswordsVerify`; `NormalizeCode` refuses any byte ≥ 0x80 before folding case (U+0131, U+017F, U+212A cases added to "anything else is not a code"); `Hash` returns `errBadParameters` for zero `Time` or `Threads`, `Memory` below 8×`Threads`, or values `Verify` would refuse, and `Verify` uses the same rule; `Waste` falls back to `DefaultHasher`'s hash for such a hasher; the shadowed `err` is gone.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (10 packages, 0 skipped); `-run AC09 ./internal/auth/` 5 of 5; coverage script `--ticket VEIN-017 --check` PASS.
- **Tests added:** commit `5992944`, `internal/auth/ac09_test.go`: `TestAC09Secrets` (8 subtests): OWASP parameters in the PHC string; `Verify` refuses out-of-range parameters and extra segments; password length counted in characters (7/8/128/129 Thai characters), empty refused, spaces allowed, the staff ID refused; errors never quote the password; codes round-trip through lower case, no hyphen and spaces; codes never hold I, L, O or U; `Waste` costs at least half a wrong-password `Verify`; tokens are 43 base64url characters, unique, stored as SHA-256.

| AC | Tests | Result |
|---|---|---|
| AC-09 (this ticket's part) | `TestAC09OneTimeCodes/AC-09/*` (3), `TestAC09Secrets/AC-09/*` (8) | pass |

- **Line coverage:** auth 93.8%, cmd/vein-api 100%, db 90.5%, eligibility 96.1%, httpapi 100%, names 100%, org 95.8%, people 95.4%, testdb 74.5%, track 95.2%.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `hash.go:84`: `Waste` costs the current parameters while `Verify` costs each stored hash's, so raising `DefaultHasher` makes an unknown staff ID answer measurably slower than a wrong password (the enumeration AC-09's design rules out). `Waste` verifies the secret against a fixed hash made once with the hasher's parameters. (review)
  2. `secrets.go:77`: `strings.ToUpper` maps non-ASCII runes onto the alphabet (U+0131 → `I` → `1`, U+017F → `S`), contradicting the stated normalisation; refuse non-ASCII before folding case, with a test. (review)
- **Non-blocking:**
  - Ride along: `Hash` and `Waste` panic on a `Hasher` with zero `Time` or `Threads` or too little `Memory`; return an error from `Hash` instead (`hash.go:47`). The inner `err` shadows the named result in `secrets.go:106`.
  - `Verify` limits: cap memory near 256 MiB and the key at 64 bytes; `Sscanf` accepts trailing text (`hash.go:61-78`); tampered rows only.
  - Passwords are hashed without Unicode normalisation (NFKC); needs a product decision before any hash is stored; left as raw bytes for now.
  - Carried to VEIN-018: `SignIn` refuses a secret over `MaxPasswordLength*4` bytes before `Verify` or `Waste`, with the same answer as a wrong password.

### Round 2 — 2026-10-08

- **Blocking:** none. Focused check by the orchestrator: the diff touches only `internal/auth`; `gofmt`, `go vet`, `go test -race -count=3 ./internal/auth/` and the coverage script's full run (`--ticket VEIN-017 --check`, PASS) all clean; QA's `ac09_test.go` unchanged and passing.
- **Still open (non-blocking):** `Verify`'s limits (256 MiB, 64-byte key) and `Sscanf` trailing text; NFKC normalisation of passwords waits for a product decision; the length cap rides with VEIN-018.

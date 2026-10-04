---
id: VEIN-017
title: Hash passwords and one-time codes
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 5)
acs: [AC-09]
deferred: [AC-09]
depends_on: []
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.

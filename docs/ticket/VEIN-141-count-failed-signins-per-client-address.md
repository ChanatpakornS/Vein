---
id: VEIN-141
title: Count failed sign-ins per client address
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 2)
acs: [AC-68]
deferred: [AC-68]
depends_on: [VEIN-140]
status: qa
---

# VEIN-141 — Count failed sign-ins per client address

## Goal

A standard-library package counts failed sign-ins per client address in a fixed window, and finds the client address while believing `X-Forwarded-For` only from trusted proxies.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-68 | The limiter refuses an address until its window ends; IPv4 per address, IPv6 per /64; bounded memory; the client address believes only trusted proxies | VEIN-142, which refuses sign-ins with it |

## Design notes

- New package `internal/addrlimit`: `Limiter` (fixed window, at most 100,000 keys, IPv6 counted per /64), `ClientAddr`, `ParseTrusted`.
- Plus a layout row in `src/server/README.md`. No migration, no new dependency.
- Full steps: the plan, Task 2.

## Implementation

### Round 1 — 2026-10-19 (developer)

**Commit:** `6ef4903` VEIN-141 feat(server): count failed sign-ins per client address. Base `e5f4ed4`.

New standard-library package `internal/addrlimit`: `Limiter` (fixed window per key, IPv4 per address, IPv6 per /64, at most 100,000 keys), `ClientAddr` (believes `X-Forwarded-For` only from trusted proxies), `ParseTrusted`.

**Files:** `internal/addrlimit/{limiter,client}.go`, `{limiter,client,export}_test.go`, a layout row in `src/server/README.md`.

**Checks:** red first (`undefined: Limiter`); `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0; 6 `TestAC68…` tests pass.

**Deviations:** none. Refusing sign-ins, settings and the log are VEIN-142.

## QA

## Feedback

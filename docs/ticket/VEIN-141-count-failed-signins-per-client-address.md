---
id: VEIN-141
title: Count failed sign-ins per client address
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 2)
acs: [AC-68]
deferred: [AC-68]
depends_on: [VEIN-140]
status: done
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

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `8fdb6c7` added `TestAC68QAWindowIsFixedFromTheFirstFailure`, `TestAC68QAAFullTableDropsOnlyEndedWindows`, `TestAC68QAClientCannotSpoofItsAddress` and `TestAC68QAParseTrustedRefusesJunk`. 49 AC-68 tests pass; the full suite passes.

Coverage (`--plan`): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS. The refusal itself is VEIN-142.

Optional notes: an IPv4-mapped CIDR prefix such as `::ffff:10.0.0.0/104` never matches (fails closed); a table full of live windows is scanned in full for each new address.

## Feedback

### Round 1 — 2026-10-19 (PASS)

Reviewed: `6ef4903` (code-improver) and QA round 1.

**Blocking from the review:** none. The reviewer traced the locking, the bounded table, the /32 and /64 keys (IPv4-mapped and zoned addresses share a key), and the `X-Forwarded-For` walk: with no trusted proxy the header is never read, and a malformed hop is attributed to the proxy.

**Non-blocking (for the story review):**
1. When the table is full of live entries, each new address's failure scans the whole table under the lock (up to 100,000 entries); unmeasured. Could remember the earliest expiry and skip the scan until then.
2. `ParseTrusted` unmaps single addresses but not IPv4-mapped CIDR prefixes, so such a prefix never matches (fails closed).

Result: done in round 1. AC-68 partial (limiter); the refusal is VEIN-142.


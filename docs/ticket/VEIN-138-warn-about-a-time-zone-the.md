---
id: VEIN-138
title: Warn about a time zone the server cannot load
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 7)
acs: [AC-66]
deferred: []
depends_on: [VEIN-137]
status: qa
---

# VEIN-138 — Warn about a time zone the server cannot load

## Goal

For an organisation whose stored zone cannot be loaded, the sweep still expires its listings and the digest gives none; each logs a warning naming the organisation and the zone, the digest's once a day.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-66 | Warnings naming the organisation and zone from the sweep and the digest | — |

## Design notes

- Migration 0027 makes `orgs_with_notice_work` find such a digest due once per UTC day; the guard's pinned body is updated.
- New `notice.SpendDigestDay`, `trade.ZoneError`; two fixed log messages; new `logging.Org` and `logging.TimeZone` keys.
- Test helper `testdb.PlantTimeZone` needs a superuser owner (compose and CI have one).
- Full steps and verified code: the plan, Task 7.

## Implementation

### Round 1 — 2026-10-19 (developer)

**Commit:** `838a746` VEIN-138 feat(notify): warn about a time zone the server cannot load. Base `1fc16df`.

The sweep and the digest each log a warning naming the organisation and the zone when an organisation's stored time zone cannot be loaded, and the digest's day is spent once per UTC day for such an organisation instead of stalling.

**Files** (under `src/server/`): new `internal/db/migrations/0027_digest_zone_warning.sql`, `internal/testdb/zone.go`, `internal/notify/zone_warning_test.go`, `internal/trade/zone_warning_test.go`; changed `internal/db/db_test.go`, `migration_pins_test.go`, `notice_work_test.go`, `internal/logging/keys.go`, `internal/notice/subscription.go`, `internal/notify/notify.go`, `internal/trade/digest.go`, `internal/trade/sweep.go`, `README.md`.

**Checks:** red first; `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0; coverage shows AC-66 pass.

**Deviations:** (1) 0027's due-zone check and `notice.SpendDigestDay` treat `localtime` and `posixrules` as unknown, matching VEIN-137 round 2, so the 0027 pin differs from the plan's. (2) The AC-66 tests run over `Mars/Olympus_Mons`, `posixrules` and `localtime`; `notice_work_test.go` adds a `posixrules` organisation. (3) Comment and README wording ("once a UTC day").

**Open:** a zone Go loads but PostgreSQL does not know is visited once per UTC day at an arbitrary hour, so its digest can be missed that day; 0026 refuses writing such zones, so only an older stored zone can hit this.

## QA

## Feedback

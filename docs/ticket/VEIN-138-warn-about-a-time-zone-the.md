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

### Round 2 — 2026-10-19 (developer)

**Commit:** `2b71d6f` VEIN-138 fix: warn about an unloadable digest zone once a spent day.

Fixes feedback round 1: `trade.digestDue` keeps `notice.SpendDigestDay`'s row count and returns the `*ZoneError` only when it spent the day; on later calls that day it returns `0, nil`. Doc comments updated. New regression test `TestAC66DigestDueReturnsAZoneErrorOnceASpentDay` (first call errors, later call nil, next day errors again); QA's notifier test now passes unchanged.

**Files:** `internal/trade/digest.go`, `internal/trade/zone_warning_test.go`.

**Checks:** both tests red first; `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0.

## QA

### Round 1 — 2026-10-19 (qa-tester): FAIL

**Blocking:**
1. **AC-66 / ticket goal "the digest's once a day"** — the digest logs its zone warning on every notifier round that visits the organisation (every 30 s by default), not once a UTC day. `notify.digestOrgSafe` logs whenever `trade.digestDue` returns `*ZoneError`, and `digestDue` returns it on every call even when `notice.SpendDigestDay` changed 0 rows; `orgRound` always runs the digest step, so an org visited for pushes or reminders warns every round, with or without a digest subscription. Failing test: `TestAC66TheDigestWarnsAboutAZoneOnceADayWhenTheOrganisationIsMetAgain` (`internal/notify/zone_warning_qa_acceptance_test.go`).

**Passing:** `TestAC66Migration0027Cases` (44 SQL cases from the sql-tester, plus body and forward-only checks) and `TestAC66SpendDigestDay`, commit `5f5b13c`; the developer's digest and sweep warning tests; `TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices`. The change to that M1 test keeps AC-51's intent: only the bad-zone digest expectation changed, as AC-66 requires.

**Suites:** `go vet` exit 0; `go test -race -count=1 ./...` exit 1, only the new notify test fails.

**Coverage check:** `Check: FAIL (VEIN-138 AC-66 fail)`; AC-66 630 pass, 2 fail.

**Optional:** the sweep warns on every hourly sweep (nothing promises once a day for it); a zone Go loads but PostgreSQL does not know is visited at UTC midnight (only zones stored before 0026).

## Feedback

### Round 1 — 2026-10-19

Reviewed: `838a746` (code-improver) and QA round 1 (FAIL).

**Blocking:**
1. (QA) The digest's zone warning repeats on every notifier round instead of once a UTC day. Suggested fix (code-improver): in `trade.digestDue`, return the `*ZoneError` only when `notice.SpendDigestDay` changed a row; when it changed none, the day is already spent and there is nothing new to warn about. Update the `ZoneError` and `DigestDue` doc comments.

**Non-blocking (for the story review):**
1. The zone test (`localtime`/`posixrules`/`pg_timezone_names`) is written in both 0027 and `SpendDigestDay`; a comment already ties them.
2. A zone Go loads but PostgreSQL does not know is visited at UTC midnight (only zones stored before 0026).

The reviewer traced the sweep: `ExpireDue` clears the due listings, so its warning does not repeat each sweep.

Next: round 2 for the developer.


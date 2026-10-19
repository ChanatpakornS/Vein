---
id: VEIN-137
title: Refuse a time zone that is not an IANA zone
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 6)
acs: [AC-66]
deferred: [AC-66]
depends_on: [VEIN-136]
status: qa
---

# VEIN-137 — Refuse a time zone that is not an IANA zone

## Goal

`create-org -time-zone` and any write to `orgs.time_zone` refuse a name that is not an IANA zone; the default stays `Asia/Bangkok`.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-66 | Writes of an invalid zone are refused | VEIN-138: the warnings |

## Design notes

- Migration 0026: trigger `orgs_time_zone_known` checks the exact name against `pg_timezone_names`; stored zones are not re-checked.
- New `org.ErrInvalidTimeZone`, `NewOrg.TimeZone`, `DefaultTimeZone`; the flag is checked with `roster.Location` before anything is written.
- `notice_work_test` switches the trigger off inside its scratch transaction. About 10 ms per organisation insert (accepted).
- Full steps and verified code: the plan, Task 6.

## Implementation

### Round 1 — 2026-10-19 (developer)

**Commit:** `6bb7146` VEIN-137 feat(org): refuse a time zone that is not an IANA zone. Base `4fe8bc8`.

`create-org -time-zone` (default Asia/Bangkok) and the database refuse a time zone that is not an IANA zone. The flag is checked before anything is written; the `org.created` audit event records `timeZone`.

**Files:** migration `0026_check_time_zones.sql` (trigger `orgs_time_zone_known`; pin matches the plan), `migration_pins_test.go`, `db/notice_work_test.go` (turns the trigger off in its scratch transaction), `org/store.go` (`DefaultTimeZone`, `ErrInvalidTimeZone`, `NewOrg.TimeZone`), `org/time_zone_test.go`, `cmd/vein-api/createorg.go`, `createorg_test.go`, `main.go`, `src/server/README.md`.

**Checks:** red first as planned; `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0.

**ACs:** AC-66 for writes; the warning for an unloadable stored zone is VEIN-138. **Deviations:** `Insert`'s doc comment also says an empty zone means the default.

## QA

## Feedback

---
id: VEIN-137
title: Refuse a time zone that is not an IANA zone
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 6)
acs: [AC-66]
deferred: [AC-66]
depends_on: [VEIN-136]
status: done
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

### Round 2 — 2026-10-19 (developer)

**Commit:** `c1eab48` VEIN-137 fix: refuse localtime and posixrules as organisation time zones (committed by the orchestrator after QA's `d285713` removed the contradiction below).

Fixes feedback round 1: the trigger in 0026 (amended in place; it has not reached `main`) refuses `localtime` and `posixrules` before the `pg_timezone_names` lookup, and `roster.Location` refuses `""`, `Local`, `localtime` and `posixrules` by name. New pin `f76c40b9…1148`. New regression subtests in `roster/roster_test.go`.

QA's `TestAC66EveryZoneTheDatabaseAcceptsLoadsInTheServer` inserted every `pg_timezone_names` name, which contradicted cases 37/38; QA narrowed it to skip the two non-zones (`d285713`).

**Checks:** `gofmt`, `go vet` exit 0; the AC-66 tests in db, vein-api and roster pass; full run before the QA adjustment failed only on that contradiction.

**Note:** a stored org zone of `localtime` or `posixrules` will now fail to load, so VEIN-138's warnings cover it.

## QA

### Round 2 — 2026-10-19 (qa-tester): PASS

AC-66 write side proven; the warning half is VEIN-138. `vein_test` was recreated so the amended 0026 applied (its trigger carries the `posixrules` guard).

**Tests:** none added in this round; `d285713` narrowed the every-zone test to skip the two non-zones, and cases 37/38 and the create-org tests still require both to be refused.

**Suites:** `go vet` exit 0; `go test -race -count=1 ./...` exit 0, 9950 pass, 0 fail, 0 skip.

**Coverage check:** Check: PASS; AC-66 551 tests pass. `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`.

**Regressions:** none (AC-63 58, AC-64 53, AC-65 61 pass).

**Optional:** the accepted set still depends on the database image's tzdata packaging.

### Round 1 — 2026-10-19 (qa-tester): FAIL

**Blocking:**
1. **AC-66** — `localtime` and `posixrules` are accepted by the database (`ok:1`) and by `create-org -time-zone`. They are files in the Debian zoneinfo directory that `pg_timezone_names` reads, not IANA zones. `localtime` means the database host's zone on one side and the API host's on the other, the same hazard the ticket refuses for `Local`. With only Go's embedded tzdata, `time.LoadLocation` fails for exactly these two of the 487 names. Failing tests: `TestAC66Migration0026Cases/AC-66/0026 case 37` and `case 38`, `TestAC66CreateOrgRefusesAZoneinfoFileThatIsNotAZone/*`.

**Passing:** every other sql-tester case (41 in `TestAC66Migration0026Cases`, commit `7403e2f`), `TestAC66EveryZoneTheDatabaseAcceptsLoadsInTheServer` (487 zones), and the developer's AC-66 tests.

**Suites:** `go vet` exit 0; `go test -race -count=1 ./...` exit 1, only the 4 new QA subtests above fail.

**Coverage check:** `Check: FAIL (VEIN-137 AC-66 fail)`; AC-66 544 pass, 6 fail.

**Optional:** the accepted set depends on the image's tzdata packaging. Debian 13 moved backward-compatible names (EST5EDT, US/Eastern, Asia/Saigon, Asia/Calcutta) to `tzdata-legacy`, so they are refused here though Go loads them; canonical names work.

## Feedback

### Round 2 — 2026-10-19

Reviewed: `c1eab48` and `d285713` (code-improver) and QA round 2 (PASS).

**Blocking:** none. The reviewer traced every `roster.Location` caller (digest, rosters, vacancy, rules, create-org): a refused stored zone fails that org's work with `ErrInvalidZone` instead of silently using the host's zone, which is what AC-66 wants.

**Non-blocking (for the story review):**
1. 0026 was edited in place; that is safe because it has not reached `main` (still `bd1329d`).
2. `roster_test.go` asserts the refusal of `Local`, `localtime` and `posixrules` but not of `""`.

Result: done in round 2. AC-66 partial (write side); the warning is VEIN-138.

### Round 1 — 2026-10-19

Reviewed: `6bb7146` (code-improver) and QA round 1 (FAIL).

**Blocking:**
1. (QA) `localtime` and `posixrules` are accepted by the trigger and by `create-org -time-zone`; refuse both on both sides. The code-improver agrees and found nothing else blocking.

**Non-blocking (for the story review):**
1. The "about 10 ms per insert" figure is unmeasured; org creation is not a hot path.
2. The server-side load check lives only in `create-org`; `org.Insert` relies on the database alone.
3. The accepted set depends on the database image's tzdata packaging (Debian 13 `tzdata-legacy`). Deployment note.

Next: round 2 for the developer.


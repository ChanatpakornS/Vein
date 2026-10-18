---
id: VEIN-137
title: Refuse a time zone that is not an IANA zone
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 6)
acs: [AC-66]
deferred: [AC-66]
depends_on: [VEIN-136]
status: todo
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

## QA

## Feedback

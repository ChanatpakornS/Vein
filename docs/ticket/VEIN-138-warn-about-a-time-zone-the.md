---
id: VEIN-138
title: Warn about a time zone the server cannot load
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 7)
acs: [AC-66]
deferred: []
depends_on: [VEIN-137]
status: todo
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

## QA

## Feedback

---
id: VEIN-073
title: Measure a schedule
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 1)
acs: [AC-45, AC-46]
deferred: []
depends_on: [VEIN-072]
status: todo
---

# VEIN-073 — Measure a schedule

## Goal

A new package, `internal/rules`, measures any schedule: rest between duties, continuous duty, the most work in any 168-hour window, and calendar days in a row in the organisation's time zone.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-45 | Rest, continuous duty, rolling 168h windows and calendar days in a row | Quotas → VEIN-074; pending trades → Plan 8 |
| AC-46 | 11h00 of rest passes and 10h59 fails | Other rules → VEIN-074 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `measure.go` holds no settings. Shifts with a gap under 1h count as one duty; time two shifts share counts once.
- Only windows that start or end at a shift edge are measured. Days are counted from End minus 1ns, so a shift ending at midnight does not touch the next day.
- Size S. The full steps and verified code are in the plan, Task 1.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

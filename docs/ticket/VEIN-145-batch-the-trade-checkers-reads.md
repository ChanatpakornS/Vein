---
id: VEIN-145
title: Batch the trade checker's reads
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 1)
acs: []
deferred: []
depends_on: []
status: dev
---

# VEIN-145 — Batch the trade checker's reads

## Goal

The trade checker reads one shift's takers (their rules, trades, pending takes and schedules) in a fixed number of batched statements, and the hospital-scale story has its `coverage done` line in CI.

## Acceptance criteria in scope

None — enabler for VEIN-146 and VEIN-147.

## Design notes

- Batched reads in `roster/schedule.go` and `rules/check.go`: one statement for any number of IDs, keyed by lower-cased ID; a malformed ID is `db.ErrNotFound`, no IDs read nothing.
- `trade/check.go` `checker.prepare` loads one shift and many takers at once; checks then read from `rules.Checker`'s caches.
- New tests `roster/schedule_test.go`, `rules/preload_test.go`, `trade/batch_test.go`.
- CI: adds `coverage done docs/stories/2026-10-18-hospital-scale.md || status=1` (Step 5); the step fails in CI until this ticket is marked done.
- Full steps: the plan, Task 1 (re-checked 2026-10-19).

## Implementation

## QA

## Feedback

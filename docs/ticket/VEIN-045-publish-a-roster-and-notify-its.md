---
id: VEIN-045
title: Publish a roster and notify its members
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 4)
acs: [AC-14]
deferred: [AC-14]
depends_on: [VEIN-044]
status: todo
---

# VEIN-045 — Publish a roster and notify its members

## Goal

A Roster Manager publishes a Draft at the revision they last saw, and every member of the unit gets an in-app notice they can mark read.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-14 | Publishing and in-app notices (in part) | VEIN-051; LINE delivery → Plan 9 |

## Design notes

- Migration 0016 adds `notifications` with its pin.
- `roster.Publish`; an old revision answers 409 `roster_changed`.
- New `internal/notice`; routes POST `/rosters/{id}/publish {revision}`, GET `/notifications`, POST `/notifications/read {ids}` (at most 50).
- Only publishing creates notices (open question 4).
- Full steps and verified code: the plan, Task 4.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-052
title: Prove the roster journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 11)
acs: [AC-13, AC-14, AC-15, AC-16, AC-57]
deferred: []
depends_on: [VEIN-051]
status: todo
---

# VEIN-052 — Prove the roster journey end to end

## Goal

One Go journey test drives template, import with problems, fixed import, edit, publish, a member's view and notice, and a re-import after publish with protected shifts, through the real HTTP stack.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | End to end | — |
| AC-14 | End to end | — |
| AC-15 | End to end | — |
| AC-16 | End to end | — |
| AC-57 | End to end | — |

## Design notes

- `cmd/vein-api/roster_journey_test.go`; each AC a subtest on its own `t`, no dates fixed to today.
- Both READMEs updated.
- Full steps and verified code: the plan, Task 11.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

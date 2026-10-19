---
id: VEIN-158
title: Run every journey at the last minute of a month
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 7)
acs: [AC-78]
deferred: []
depends_on: [VEIN-157]
status: todo
---

# VEIN-158 — Run every journey at the last minute of a month

## Goal

Every journey also runs at 23:59 Bangkok time on the last day of a month, and CI checks this story whole.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-78 | Every journey passes at 23:59 Bangkok time on the last day of a month | — |

## Design notes

- `lastMinuteOfAMonth` is never in the future (`notify.MaxAge`); the journey list is guarded.
- CI line becomes `coverage all`, pinned by `TestVEIN158TheCheckJobChecksTheWholeTestSuiteUpkeepStory` in `cmd/vein-api/upkeep_story_line_test.go`.
- Full steps: the plan, Task 7.

## Implementation

## QA

## Feedback

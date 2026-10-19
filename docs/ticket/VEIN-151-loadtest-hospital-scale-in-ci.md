---
id: VEIN-151
title: Load-test hospital scale in CI
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 7)
acs: [AC-75]
deferred: []
depends_on: [VEIN-146, VEIN-147, VEIN-148, VEIN-149, VEIN-150]
status: todo
---

# VEIN-151 — Load-test hospital scale in CI

## Goal

CI seeds a 5,000-person hospital and times the main reads through the API, and the hospital-scale story is checked whole in CI.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-75 | The load test seeds hospital scale and the timed reads stay within budget in CI | — |

## Design notes

- New `internal/loadtest/hospital_test.go`, `load_test.go`: 200 units, 5,000 staff, two published months, six months of history; six timed API reads.
- CI: the hospital-scale coverage line switches to `all`; `load.json` is read inside `coverage` for this story only.
- New pin test `cmd/vein-api/hospital_story_line_test.go` (`TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory`).
- Server and deploy READMEs updated. Full steps: the plan, Task 7.

## Implementation

## QA

## Feedback

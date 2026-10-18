---
id: VEIN-132
title: Check AC coverage per story in CI
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 1)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-132 — Check AC coverage per story in CI

## Goal

`ci.yml`'s AC coverage step checks each story on its own tickets: M1 keeps today's check, and a done ticket of another story no longer makes `ac_coverage.py` exit 2.

## Acceptance criteria in scope

None — enabler for VEIN-133 to VEIN-139.

## Design notes

- `ci.yml` gets a bash function `coverage <done|all> <story>`; `done` picks the story's own done tickets from their front matter, `all` checks every AC of the story.
- Each call ends with `|| status=1`, since `TestVEIN069…` keeps `|| status=$?` for the Go step only.
- `vein069_qa_acceptance_test.go` and CI item 5 of `src/deploy/README.md` change to match. Plans 2–4 add one line each in this form.
- Full steps and verified code: the plan, Task 1.

## Implementation

## QA

## Feedback

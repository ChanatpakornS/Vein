---
id: VEIN-131
title: Update the docs
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 18)
acs: []
deferred: []
depends_on: [VEIN-115, VEIN-130]
status: todo
---

# VEIN-131 — Update the docs

## Goal

`src/server/README.md`, `src/web/README.md`, the four skills, AGENTS.md and the wiki describe the new layout.

## Acceptance criteria in scope

None — enabler for the refactor's close. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- Paths only; the tenancy rules do not change. Rerun the `cmd/vein-api` tests, since some read these docs.
- AGENTS.md still says `src/` is empty (plan open question 12).
- Full steps and verified code: the plan, Task 18.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

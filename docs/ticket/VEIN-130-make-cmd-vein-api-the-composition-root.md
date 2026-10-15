---
id: VEIN-130
title: Make cmd/vein-api the composition root and close the legacy list
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 17)
acs: []
deferred: []
depends_on: [VEIN-129]
status: todo
---

# VEIN-130 — Make cmd/vein-api the composition root and close the legacy list

## Goal

`cmd/vein-api` builds the services once and injects them; the architecture test's `legacy` list is empty.

## Acceptance criteria in scope

None — enabler for VEIN-131. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `create-org` and the loops open their transactions through the unit of work. Unverified in the prototype.
- Full steps and verified code: the plan, Task 17.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

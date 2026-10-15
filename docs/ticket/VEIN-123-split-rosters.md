---
id: VEIN-123
title: Split rosters
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 10)
acs: []
deferred: []
depends_on: [VEIN-122]
status: todo
---

# VEIN-123 — Split rosters

## Goal

`core/roster` over its store and an `Orgs` port.

## Acceptance criteria in scope

None — enabler for VEIN-124. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The order of locks is the order of port calls. Unverified in the prototype.
- Full steps and verified code: the plan, Task 10.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

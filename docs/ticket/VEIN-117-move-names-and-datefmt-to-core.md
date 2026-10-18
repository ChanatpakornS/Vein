---
id: VEIN-117
title: Move names and datefmt to core
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-116]
status: dropped
---

# VEIN-117 — Move names and datefmt to core

## Goal

`core/shared/names` and `core/shared/datefmt`, with every caller rerouted.

## Acceptance criteria in scope

None — enabler for VEIN-118. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `visible_sweep_test.go` moves to `platform/db` because it needs the database.
- Full steps and verified code: the plan, Task 4.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: small, pure and stable; core imports them where they are.

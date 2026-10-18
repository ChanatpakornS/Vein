---
id: VEIN-122
title: Split audit and notices
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 9)
acs: []
deferred: []
depends_on: [VEIN-121]
status: dropped
---

# VEIN-122 — Split audit and notices

## Goal

`core/audit` and `core/notice` and their stores.

## Acceptance criteria in scope

None — enabler for VEIN-123. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `Record` stays in the caller's transaction. Unverified in the prototype.
- Full steps and verified code: the plan, Task 9.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: stable; trading reaches them through ports.

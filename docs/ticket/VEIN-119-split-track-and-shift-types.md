---
id: VEIN-119
title: Split track and shift types
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 6)
acs: []
deferred: []
depends_on: [VEIN-118]
status: dropped
---

# VEIN-119 — Split track and shift types

## Goal

`core/track` and `core/shifttype` with their stores and test packages.

## Acceptance criteria in scope

None — enabler for VEIN-120. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- Track's two inserts stay in one savepoint. Unverified in the plan's prototype.
- Full steps and verified code: the plan, Task 6.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: small and stable; trading reaches them through ports.

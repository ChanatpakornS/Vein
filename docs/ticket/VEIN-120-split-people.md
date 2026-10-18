---
id: VEIN-120
title: Split people
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 7)
acs: []
deferred: []
depends_on: [VEIN-119]
status: dropped
---

# VEIN-120 — Split people

## Goal

`core/people` and its store.

## Acceptance criteria in scope

None — enabler for VEIN-121. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- A person and their home unit stay one statement (the deferred commit-time check); `PlanImport` still locks first; one migration path in a test changes. Unverified in the prototype.
- Full steps and verified code: the plan, Task 7.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: stable; trading reaches it through a port.

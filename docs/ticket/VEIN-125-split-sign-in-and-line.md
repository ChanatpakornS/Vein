---
id: VEIN-125
title: Split sign-in and LINE
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 12)
acs: []
deferred: []
depends_on: [VEIN-124]
status: dropped
---

# VEIN-125 — Split sign-in and LINE

## Goal

`core/auth`, `core/line`, their stores, and `adapter/line`.

## Acceptance criteria in scope

None — enabler for VEIN-126. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The line store's old functions join the existing `linetest`, so there are not two packages of that name. Unverified in the prototype.
- Full steps and verified code: the plan, Task 12.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: stable; the one piece the HTTP adapter needs, `line.ReadChannel`, lands in Plan 5, Task 3.

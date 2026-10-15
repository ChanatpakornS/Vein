---
id: VEIN-126
title: Split trading
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 13)
acs: []
deferred: []
depends_on: [VEIN-125]
status: todo
---

# VEIN-126 — Split trading

## Goal

`core/trade` over its store and ten ports.

## Acceptance criteria in scope

None — enabler for VEIN-127. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The largest ticket (about 4,050 lines, 9,199 lines of tests): keep `state.go`'s lock order and the `KeepsWrites` refusals. Unverified in the prototype.
- Full steps and verified code: the plan, Task 13.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

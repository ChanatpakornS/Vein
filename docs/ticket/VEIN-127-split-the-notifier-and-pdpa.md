---
id: VEIN-127
title: Split the notifier and PDPA
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 14)
acs: []
deferred: []
depends_on: [VEIN-126]
status: dropped
---

# VEIN-127 — Split the notifier and PDPA

## Goal

`core/notify` and `core/pdpa`, their loops over the unit of work, and their stores; the test hooks that swapped package variables become service dependencies.

## Acceptance criteria in scope

None — enabler for VEIN-128. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `vein112_qa_acceptance_test.go` reads source text from `notify.go` and `pdpa.go`, so that text must stay in those files. Unverified in the prototype.
- Full steps and verified code: the plan, Task 14.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: stable; the notifier reaches trading through two entry points of its adapter.

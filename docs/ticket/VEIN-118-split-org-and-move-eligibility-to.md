---
id: VEIN-118
title: Split org and move eligibility to core
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 5)
acs: []
deferred: []
depends_on: [VEIN-117]
status: dropped
---

# VEIN-118 — Split org and move eligibility to core

## Goal

`core/org` with its service, the PostgreSQL store and directory in `adapter/postgres/org`, the `orgtest` package, and every caller rerouted; `core/eligibility` is pure.

## Acceptance criteria in scope

None — enabler for VEIN-119. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The plan's A2 pattern on its first context, end to end; full code in the plan.
- `cmd/vein-api` uses the wiring, not the facade; `org_by_slug` is read through an `org.Directory` port on the pool.
- Eligibility's two database tests go to a test-only package, `adapter/postgres/eligibility`.
- Full steps and verified code: the plan, Task 5.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: org rarely changes and trading reaches it through ports; eligibility is already pure.

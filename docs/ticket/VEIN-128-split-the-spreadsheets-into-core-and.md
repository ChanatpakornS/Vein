---
id: VEIN-128
title: Split the spreadsheets into core and adapter/excel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 15)
acs: []
deferred: []
depends_on: [VEIN-127]
status: dropped
---

# VEIN-128 — Split the spreadsheets into core and adapter/excel

## Goal

Matching staff IDs, codes, tracks and units in core; reading and writing `.xlsx` in `adapter/excel` behind core ports.

## Acceptance criteria in scope

None — enabler for VEIN-129. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- A pure column-name function replaces the one `excelize` call left in core logic, with a new test comparing it to excelize; `texts_test.go`'s file glob changes. Unverified in the prototype.
- Full steps and verified code: the plan, Task 15.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

## Dropped — 2026-10-18

Dropped by the [slim refactor story](../stories/2026-10-18-slim-refactor.md), approved at the design gate on 2026-10-18: stable; the HTTP adapter imports them where they are.

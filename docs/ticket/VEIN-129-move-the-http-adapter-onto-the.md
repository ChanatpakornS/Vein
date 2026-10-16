---
id: VEIN-129
title: Move the HTTP adapter onto the services
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 16)
acs: []
deferred: []
depends_on: [VEIN-128]
status: todo
---

# VEIN-129 — Move the HTTP adapter onto the services

## Goal

`adapter/httpapi`, the request's transaction from the unit of work, every handler on `App`.

## Acceptance criteria in scope

None — enabler for VEIN-130. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `Deps` drops `Pool` and gains `App` and `Sheets`; 37 test constructions change; `api-types.mjs` reads the moved contract. Unverified in the prototype.
- Full steps and verified code: the plan, Task 16.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-115
title: Enforce the feature boundaries
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 2)
acs: []
deferred: []
depends_on: [VEIN-114]
status: todo
---

# VEIN-115 — Enforce the feature boundaries

## Goal

`pnpm lint` fails when a feature imports another feature, or when `components/ui`, `lib` or the test helpers import a feature.

## Acceptance criteria in scope

None — enabler for VEIN-131. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- ESLint's built-in `no-restricted-imports`, with blocks generated from the feature folders.
- `src/test/boundaries.test.ts` lints sample imports with the real config (warming ESLint up in `beforeAll`) and proves each forbidden import fails and each allowed one passes.
- Full steps and verified code: the plan, Task 2.
- **Carried from VEIN-114** (review round 3, behaviour-free): narrow `lib/routes.ts`'s header to the two parameter maps (`veinListParams`, `rosterParams`) and say `veinLink`/`reassignLink` write `id` as a literal pinned by tests on each side; move `reloadedByTrade` from `lib/api/keys.ts` into `lib/api/trades.ts`, unexported, and drop `keys.ts`'s unused `QueryKey` import; name `FieldError`, `BadZone` and `Confirm` in `src/web/README.md`'s `components/ui` row.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

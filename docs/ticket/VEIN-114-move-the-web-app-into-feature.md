---
id: VEIN-114
title: Move the web app into feature folders
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 1)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-114 — Move the web app into feature folders

## Goal

Every web file sits in its feature folder, `components/ui` or `lib`, imported through the `@/` alias, with every check green and every test title unchanged.

## Acceptance criteria in scope

None — enabler for VEIN-115 and VEIN-131. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The plan's codemod and file map move the files, split the `src/api` modules by declaration and rewrite imports; it also edits tsconfig, vitest, eslint, `scripts/api-types.mjs`, the two Go tests that read the i18n files, and the READMEs.
- 13 features: `auth`, `home`, `account`, `shifts`, `approvals`, `roster`, `audit`, `setup`, `structure`, `people`, `roles`, `rules`, `settings`; ten tests that render two features move to `src/journeys/`; no feature `index.ts`.
- Risk: a large mechanical diff. Proof: typecheck, identical Vitest and Playwright titles, and the per-AC table equal to the baseline.
- Full steps and verified code: the plan, Task 1.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

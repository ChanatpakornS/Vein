---
id: VEIN-114
title: Move the web app into feature folders
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 1)
acs: []
deferred: []
depends_on: []
status: qa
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

### Round 1

- **Commits:** `cd77c97` VEIN-114 refactor(web): move the app into feature folders
- **Files:** 126 files moved with `git mv` from `src/{api,screens,components,i18n,browser*}` into `src/features/<13 features>/`, `src/components/ui/`, `src/lib/` and `src/journeys/`; the eight `src/api` modules split into twelve features' `api.ts` and `lib/api/{types,keys,mutations,reference,veins,trades,permissions,files}.ts`; imports rewritten to `@/` in 26 `app/` route files and 8 `src/test` helpers; `tsconfig.json`, `vitest.config.mts`, `eslint.config.mjs`, `scripts/api-types.mjs`; the i18n path in `internal/httpapi/texts_test.go` and `cmd/vein-api/vein112_qa_acceptance_test.go`; `src/web/README.md`, `src/deploy/README.md`.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 898 passed, sorted titles and statuses identical to the baseline; `pnpm build` the same 25 static pages; `pnpm test:e2e` 46 passed, titles identical; `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./...` 9,126 passed, equal to the baseline per `gocmp.py`; `ac_coverage.py … --check` PASS, 62 of 62, every AC row equal to the baseline; no feature imports another, no `../` imports, `lib`/`ui`/`test` import no feature, no feature `index.ts`; moved tests changed only their imports; `git diff -M --stat`: 190 files, 132 renames, 14 added, 2 deleted, 42 modified.
- **Plan deviations:** 190 files against the plan's 189 (the two README edits); the codemod's delete-and-write turned into `git mv` plus content so git records the moves; README layout text written by the developer.
- **Not done:** the ESLint boundary rule (VEIN-115); stale `src/screens/` and `src/api/` paths in the `typescript-standards` and `frontend-design` skills (VEIN-131).

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-115
title: Enforce the feature boundaries
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 2)
acs: []
deferred: []
depends_on: [VEIN-114]
status: qa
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

### Round 1

- **Commits:** `1f2d7e9` VEIN-115 refactor(web): enforce the feature boundaries; `e4d9eb0` VEIN-115 refactor(web): carried from VEIN-114: routes header, reloadedByTrade, README
- **Files:** `src/web/eslint.config.mjs` (`no-restricted-imports` blocks generated from `src/features`: per feature, `components/ui` with `src/test`, and `lib`); `src/web/src/test/boundaries.test.ts` (new); `src/web/src/lib/routes.ts` (comment only); `src/web/src/lib/api/{trades,keys}.ts`; `src/web/README.md`.
- **Checks:** the test before the rule: 7 failed for the expected reason (0 refusals, want 1), 9 passed; after: 16 passed. A cross-feature import planted in `HomeScreen.tsx` fails `pnpm lint` with exactly one error, "A feature never imports another feature: …" (reverted). `pnpm format:check`, `lint` (no existing import breaks the rule), `typecheck`, `check:api` exit 0; `pnpm test:json` 76 files, 937 passed, all 898 baseline titles pass; `pnpm build` 25 pages; `pnpm test:e2e` 46 passed, titles identical; `go test -count=1 -json ./...` 9,126 passed (no Go file changed; run to feed the coverage report); `ac_coverage.py` the CI way (114 done tickets, four result files, `--check`) PASS 62 of 62, every row equal to the baseline (`Tests read` 10069 → 10108, no new AC ids). `boundaries.test.ts` takes about 7 s alone (1.6 s for the cases, the rest the type-aware warm-up) and adds about 5 s to `pnpm test`.
- **New titles:** 16 `folder boundaries` cases: refused — `home/HomeScreen.tsx` → `@/features/shifts/api`, `@/features/shifts`; `approvals/DecisionScreen.tsx` → `../shifts/TradePanel`; `components/ui/VeinRow.tsx` → `@/features/shifts/api`; `test/trades.ts` → `@/features/shifts/api`; `lib/api/trades.ts` → `@/features/approvals/api`, `@/components/ui/RuleReport`. Allowed — `home/HomeScreen.tsx` → `./api`, `@/features/home/api`, `@/lib/api/trades`, `@/components/ui/VeinRow`; `home/Notices.test.tsx` → `@/test/fetch`; `components/ui/VeinRow.tsx` → `@/lib/routes`; `test/trades.ts` → `@/lib/api/types`; `lib/api/trades.ts` → `@/lib/i18n/format`; `journeys/OpenForMe.test.tsx` → `@/features/shifts/VeinListScreen`.
- **Plan deviations:** VeinRow's allowed sample is `@/lib/routes` (its real import since VEIN-114 round 3), not `@/lib/api/veins`; two allowed cases added so each block refuses and allows at least one import (16 tests, not 14); counts 76 files and 937 tests, not 65 and 912; a second commit for the carried items; the README's `pnpm lint` row and a paragraph under the Layout table state the rule.
- **Feedback addressed (carried from VEIN-114):** `lib/routes.ts`'s header names only `veinListParams` and `rosterParams` as tying a screen to its builders, and says `veinLink` and `reassignLink` write `id` as a literal, `veinLink`'s address also written by the server in LINE messages, pinned on each side only; `reloadedByTrade` moved into `lib/api/trades.ts`, unexported, same value, order and type, and `keys.ts` no longer imports `QueryKey`; the README's `components/ui` row names `FieldError`, `BadZone` and `Confirm`.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

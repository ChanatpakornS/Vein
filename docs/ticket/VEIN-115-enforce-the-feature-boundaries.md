---
id: VEIN-115
title: Enforce the feature boundaries
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 2)
acs: []
deferred: []
depends_on: [VEIN-114]
status: feedback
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

### Round 1 — PASS

- **Commands:** Go, split as CI splits it: `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 -json ./... -skip '^TestAC60InstallSh'` 9,099 pass, the install tests as root 27 pass (9,126); `git diff --stat 9298dfb..HEAD -- src/server` empty. Web at `4f38ddd` and at `441aab4`: `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 937 then 989 passed; `pnpm build` 25 pages (again from a clean `.next`); `pnpm test:e2e` 46 passed; `ac_coverage.py` the CI way (114 done tickets, four result files, `--check`) and for VEIN-115 PASS; `LAYOUT: OK`.
- **Tests added:** commit `441aab4`, `src/web/src/test/boundaries.qa.test.ts` (52 tests, no AC ids): every folder in `src/features`, read as the config reads it, with its `.ts`, `.tsx` and test file refusing every other feature (subpath, bare, `../`) and allowing itself, `lib`, `ui` and `@/test`; `ui`, `test` and `lib` refusing every feature and `../`, `lib` refusing `@/components/ui`; `import type`, `export *`, `export * as`, `export {…} from` refused; `journeys` and `app` allowed every feature; every refusal an error (severity 2), and a parse error fails the test.

| Check | Result |
|---|---|
| Seven web checks at both commits | pass |
| All 898 baseline Vitest titles pass; Playwright 46 = 46 | pass |
| New titles since `9298dfb`: 16 (`boundaries.test.ts`) + 52 (QA), none with an AC id, none removed | pass |
| Per-AC table equal to the baseline, 62 of 62 (`Tests read` 10108, 10160 with QA's test) | pass |
| 393 of 393 violations planted in real files refused with one error and the right message; 103 of 103 allowed imports pass | pass |
| New folders `zeta` and `shift` (a prefix of `shifts`) and a `home` subfolder covered without a config edit; `shift` and `shifts` do not catch each other | pass |
| Removing the boundary blocks fails 7 of 16 of `boundaries.test.ts`; stable alone (6.5 s) and in two full runs | pass |
| `reloadedByTrade` only in `lib/api/trades.ts`, unexported, same value, order and type; `routes.ts` diff comment-only | pass |
| `LAYOUT: OK`; no cross-feature import in the tree, dynamic and `vi.mock` included | pass |

- **Notes:** `boundaries.test.ts` stayed green under six weakened configs (a feature's `.ts` files unchecked, the rule set to `warn`, `../` dropped from `ui`/`test` or `lib`); in the first two a real violation passed `pnpm lint`; QA's test catches all six. Not caught by the rule: dynamic `import()`, `typeof import('…')`, `vi.mock('@/features/x/…')`, `./../x`, a bare `..` and `@/features/home/../shifts/api`. The `ui`/`lib`/`test` refusal message reads "A feature never imports another feature". `boundaries.qa.test.ts` takes about 10.8 s alone and adds about 6 s to the suite.

## Feedback

### Round 1 — 2026-10-15

- **Blocking:**
  1. `eslint.config.mjs:9`: `no-restricted-imports` sees only static `import`, `export … from` and `import = require`, so dynamic `import('@/features/x/…')` (`next/dynamic`, `React.lazy`), `typeof import('…')` and `vi.mock('@/features/x/…')` pass `pnpm lint` while a feature depends on another, against the Goal and the config's "these patterns see every one of them". Refuse them with `no-restricted-syntax` selectors built from the same feature lists, for the same `../` escape too, and prove each in `boundaries.test.ts`. (review; QA note)
- **Non-blocking, applied in round 2** (review, QA):
  2. `boundaries.test.ts:14`: fail on a fatal parse message, so an allowed case cannot pass because ESLint could not lint the sample.
  3. `boundaries.test.ts:6`: resolve the ESLint `cwd` from the test file (`fileURLToPath(new URL('../..', import.meta.url))`), as `vitest.config.mts` does, not `process.cwd()`.
  4. `eslint.config.mjs:18`: `group: ['..']` instead of `['../*']`, so `..`, `../` and `./../x` (and `@/features/home/../shifts/api`) are refused too.
  5. `eslint.config.mjs:22`: `noFeature` returns no pattern when no other feature exists (an empty `group` is a schema error that stops all of `pnpm lint`).
  6. The `ui`/`lib`/`test` refusal says what holds for those folders, not "A feature never imports another feature".
  7. `README.md:65`: say which folders the `@/…` rule checks (`features`, `components/ui`, `lib`, `src/test`), and that `src/journeys` and `app` may import any feature; list `boundaries.test.ts` and the fixtures in the `src/test` row and `BackLink` in the `components/ui` row.
  8. `lib/routes.ts:1`: the routes that cross a feature boundary (several features link to them, or one links to a screen another serves), not "that more than one feature links to".
  9. `lib/api/trades.ts:35`: "a trade hook that uses it cannot leave them out", not "no change bypasses it".
- **Not taken:** deriving per-feature samples in `boundaries.test.ts` (review 3): QA's `boundaries.qa.test.ts` already reads every feature folder.

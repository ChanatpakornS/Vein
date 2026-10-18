---
id: VEIN-115
title: Enforce the feature boundaries
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 2)
acs: []
deferred: []
depends_on: [VEIN-114]
status: done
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

### Round 2

- **Commits:** `1f02dc6` VEIN-115 fix: the folder boundaries hold for dynamic import(), import types and vi module helpers, and for any '..'; `8b5fc50` VEIN-115 fix: README names the checked folders and forms; routes and trades comments
- **Files:** `src/web/eslint.config.mjs`, `src/web/src/test/boundaries.test.ts`, `src/web/README.md`, `src/web/src/lib/routes.ts` and `src/web/src/lib/api/trades.ts` (comments only); `boundaries.qa.test.ts` unchanged.
- **Checks:** test first: 25 of 53 failed for the expected reason, none on a parse error; after: 53 of 53. `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 77 files, 1,026 passed (all 898 baseline titles, QA's 52, 37 new, none gone); `pnpm build` 25 pages; `pnpm test:e2e` 46 passed, titles equal; Go as CI runs it 9,099 + 27 = 9,126 pass (no Go file changed); `ac_coverage.py` the CI way PASS 62 of 62, every row equal to the baseline (`Tests read` 10160 → 10197). 25 lines planted in six real files: 21 refused with one error and the right message, 4 allowed, `pnpm lint` exit 1 (restored). Each weakening fails `boundaries.test.ts`: `no-restricted-syntax` off or `warn` (20), group back to `../*` (5), no `TSImportType` selector (3), no template selectors (3), `importMock` dropped (1), a leading-only `..` regex (3). `boundaries.test.ts` about 9.6 s alone, `boundaries.qa.test.ts` about 11 s; the developer's file adds about 8 s to `pnpm test`.
- **New titles:** 37 under `folder boundaries`, none renamed; the 16 round-1 cases now assert severities (`[2]`/`[]`). Static refused: `HomeScreen.tsx` → `..`, `../`, `./../shifts/api`, `@/features/home/../shifts/api`; `lib/api/trades.ts` → `./../routes`. Static allowed: `lib/routes.ts` → `./api/trades`. Other forms (`<file> may [not] import <path> by <form>`), refused: `HomeScreen.tsx` → `@/features/shifts/api` by `import()`, ``import(`…`)``, `typeof import()`, `vi.mock`, ``vi.mock(`…`)``, `vi.doMock`, `vi.unmock`, `vi.doUnmock`, `vi.importActual`, `vi.importMock`, and `@/features/shifts`, `../shifts/api`, `./../shifts/api`, `@/features/home/../shifts/api` by the dynamic forms; `Notices.test.tsx` → `..` by `vi.mock`; `ui/VeinRow.tsx` → a feature by `import()`; `test/setup.ts` → a feature by `vi.mock`; `lib/api/trades.ts` → a feature by `typeof import()` and `@/components/ui/RuleReport` by `import()`; `lib/routes.test.ts` → `../i18n/format` by `vi.importActual`. Allowed: a feature's own `./api` and `@/features/home/api` by `import()`, a template and `typeof import()`, `@/components/ui/VeinRow` by `import()`, `./api` by `vi.mock`, `@/test/fetch` by `vi.importActual`, `lib/routes.ts` → `./api/trades` by `import()`, `journeys` → a feature by `vi.mock` and `import()`, `app/(member)/shifts/page.tsx` → a feature by `import()`.
- **Plan deviations:** the ESLint `cwd` is `resolve(import.meta.dirname, '../..')`, since under jsdom Vite rewrites `new URL('…', import.meta.url)` to an asset address and `fileURLToPath` throws; the import-type selector reads `source`, as typescript-eslint 8.71.1 holds it (pinned by the test); cases assert severities, 53 instead of 14; `lib` also refuses `@/components/…` in the dynamic forms; two commits.
- **Feedback addressed:** (1) `no-restricted-syntax` selectors built from the same refusals as `no-restricted-imports`, in the same blocks, as errors: `ImportExpression` with a literal or expression-free template, `TSImportType` by `source`, and `vi.mock`, `doMock`, `unmock`, `doUnmock`, `importActual`, `importMock` with a string or template; the same `..` rule; no earlier block sets `no-restricted-syntax` (`--print-config`); the comment says paths built at run time are not checked; `require()` is already refused by `@typescript-eslint/no-require-imports`. (2) a fatal message fails the case, a missing result throws. (3) `cwd` from the test file. (4) `group: ['..']`; `./x` and `./sub/x` allowed; QA's 52 pass. (5) `intoFeatures` builds no refusal and no regex for an empty list; checked by hand with a config reading a folder holding only `home` (round 1: schema error, exit 2; now lints). (6) `ui`/`test`: "src/components/ui and src/test serve every feature and import none: …"; `lib`: "src/lib serves every feature and imports none: …". (7) README names the four checked folders, says `journeys` and `app` are unchecked and may import any feature, lists the forms and their limit, the fixtures and both boundary tests, and `BackLink`. (8) `routes.ts`: "The app's routes that cross a feature boundary: several features link to them, or one feature links to a screen another feature serves." (9) `trades.ts`: "so a trade hook that uses it cannot leave them out."
- **Not done:** no automated test for item 5 (the config reads the real `src/features` at load; checked by hand); templates with a `${…}` are never checked, even when the static part names a feature (said in the config comment and README).

### Round 3

- **Commits:** `1ae624a` VEIN-115 fix: the folder boundaries refuse a path not in normal form, in every form, as one error; `bed6dcc` VEIN-115 fix: README says what the folder boundaries read and what they do not
- **Files:** `src/web/eslint.config.mjs`, `src/web/src/test/boundaries.test.ts`, `src/web/README.md`; QA's two files unchanged.
- **Checks:** test first: 60 of 126 new-config cases failed against the old config for the expected reason (no message, the wrong refusal, or two), none on a parse error. `pnpm format:check`, `lint` (no existing file breaks the new refusals), `typecheck`, `check:api` exit 0; `pnpm test:json` 78 files, 1,160 passed (all 898 baseline titles and every title since, QA's 52 + 61 included; wall time 110 s); `pnpm build` 25 pages, `out/` identical to a build without the change (167 files, build id masked); `pnpm test:e2e` 46 passed, titles equal; Go 9,099 + 27 = 9,126 (no Go file changed); `ac_coverage.py` the CI way PASS 62 of 62, every row equal to the baseline (`Tests read` 10331). 456 lines planted in five real files (four feature spellings and four `components` spellings in `lib`, all 19 forms) each gave exactly one normal-form error, `pnpm lint` exit 1; 114 allowed lines (`.`, `./sub/x`, `./a..b`) gave none. The real config's regexes agree with an independent segment checker on 8,795,460 block-path pairs (at most one refusal each, the right one); each selector's regexp is its pattern's `regex` with flags `iu`. 13 config weakenings (each part of the normal-form regex, each block, `no-restricted-imports` only, no `i`, no `vitest`, a feature or components regex taking any rest) each fail `boundaries.test.ts`. Run times alone: `boundaries.test.ts` 13.2 s (126 tests), `boundaries.qa.test.ts` 10.7 s, `boundaries.forms.qa.test.ts` 25.8 s.
- **New titles:** 73 under `folder boundaries`, none renamed or removed. Refused (`%s may not import %s by %s`): `@/features/./shifts/api` from `HomeScreen.tsx` in all 19 forms; `@/./features/shifts/api`, `@//features/shifts/api`, `@/features//shifts/api` by `import`, `import()`, `vi.mock`; `@/features/shifts/api` by `export … from`, `import type` and the six `vitest.*` helpers; from `VeinRow.tsx`, `test/trades.ts` and `lib/api/trades.ts` the un-normal feature and `components` spellings across forms, `@/Components/ui/Loading` by `vitest.mock`; `@/features/shifts/./api`, `@/features/shifts//api`, `@/features/shifts/`; `@/features/home/./api`; `/src/features/shifts/api` by `import()` and `vi.mock`; `..//shifts/api`, `./api/.././../shifts/api`, `@/features/shifts/../home/api`; `@/features/Shifts/api`, `@/Features/shifts/api`. Allowed: `lib/i18n/index.test.ts` → `.`, `.` by `vi.mock`, `./sub/x` by `import` and `import()`, `./a..b` by `import()`, `./api` by `vitest.mock`, `@/features/shifts/api` by `server.mock`, `journeys` → `@/features/./shifts/api` by `import()`.
- **Plan deviations:** refusals are mutually exclusive, in order: a `..` path is refused for that alone, then a path not in normal form, and only a normal path is checked against the folders (before, `@/features/shifts/../home/api` drew two errors), so `@/features/shifts/./api`, `@/features/shifts/` and `@/components/ui/./Loading` now get the normal-form message; a leading or trailing `/` counts as an empty segment (Vitest resolves `/src/features/…`); new message "Write the path in normal form, with no '//', no '/' at either end and no '.' segment after the first, so the folder boundaries can be checked."; `group` is gone (the schema takes `group` or `regex`, not both), and on every normal path with no `..` the old groups and the new regexes agree exactly (1.1 M generated paths); the regexes write `\/`, which esquery 1.7.0 accepts; identifier matching (`vi`/`vitest`, helper names) stays case-sensitive, only paths take `i`.
- **Feedback addressed:** (1) a `notNormal` refusal in every block and both rules, one error each, in all 19 forms. (2) `{ regex, message }` passed straight to `patterns`; `dynamicSelector` builds `/${regex}/iu`, the source and flags `no-restricted-imports` compiles; `vi.mock('@/features/Shifts/api')` refused. (3) a feature folder name outside `^[a-z][a-z0-9-]*$` throws at config load (by hand: `Bad_Name`, `9lives` exit 2; `zeta-2` lints). (4) `viCall` matches `vi` or `vitest`. (5) each case asserts `<ruleId>:<severity> <refusal>`, a null `ruleId` fails, each refused case pins its message prefix, negatives `./a..b` and `server.mock` added. (6) "see every crossing" and "every place a file names a module" gone; config and README list what is read and what is not (`import.meta.glob`, `import.meta.resolve`, `vi['mock']`, a renamed `vi`, `declare module`, `${…}` templates, each checked to give no boundary message); the `routes.ts` row matches its header; the `src/test` row lists `boundaries.forms.qa.test.ts`; the esquery note; at `...boundaries`, a later block setting either rule with options replaces these (a severity alone keeps them). (7) `dynamicSelector`, `regexp`, `viCall`, `literalAt`, `templateAt`.
- **Not done:** no automated test for the folder-name guard (the config reads the real `src/features` at load; checked by hand); a query suffix on a bare feature path (`vi.mock('@/features/shifts?x')`) is not refused (`tsc` cannot resolve it); `no-restricted-imports` trims a path before testing and the selectors do not (such paths do not resolve).

### Round 4 (bounded)

- **Commits:** `81c34a8` VEIN-115 fix: the folder boundaries bind every module file kind, and ESLint lints .cts and .jsx
- **Files:** `src/web/eslint.config.mjs`, `src/web/README.md`; QA's test files unchanged.
- **Checks:** QA's `boundaries.extensions.qa.test.ts` 26 failed before, 30 passed after; `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 79 files, 1,190 passed; `pnpm build` 25 pages; `pnpm test:e2e` 46 passed; planted `.cts` and `.jsx` re-exports of another feature each gave one error (removed). No Go file changed.
- **Plan deviations:** every `boundary()` block uses `**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs}`; two parser blocks so `.cts` (typescript-eslint parser without type information) and `.jsx` (espree with JSX) parse.
- **Feedback addressed:** the round 3 blocker; `globalThis.vi.mock` listed as not read; README says all eight kinds are checked.
- **Not done:** `.cts`/`.jsx` get only the boundary rules, and `.js`/`.cjs` keep ESLint's default rule set (out of scope).

### Round 5 (bounded)

- **Commits:** `5685f2a` VEIN-115 fix: refuse require() in every kind of file in the checked folders, and parse .cts and .jsx only there
- **Files:** `src/web/eslint.config.mjs`, `src/web/README.md`; QA's test files unchanged.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 1,437 of 1,437 (QA's 5 require cases included); `pnpm build` 25 pages; `pnpm test:e2e` 46; `.cts`/`.jsx` outside the checked folders are no longer linted. No Go file changed.
- **Plan deviations:** a `require` boundary selector would give `.ts` files a second error where `boundaries.forms.qa.test.ts` pins exactly one (`no-require-imports`), and `boundaries.extensions.qa.test.ts` needs identical boundary options for every kind; so each `boundary()` block turns on `@typescript-eslint/no-require-imports` instead, refusing every `require()` in the checked folders whatever it names.
- **Feedback addressed:** all three round 4 items: `require()` refused in every kind, comment and README corrected; one `checkedFolders` list scopes the parser blocks; the parser-block comment.
- **Not done:** none.

## QA

### Round 5 — PASS

- **Commands:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `build` exit 0; `pnpm test:json` 1,437/1,437, then 1,578/1,578 with QA's file (all 898 baseline titles pass); `pnpm test:e2e` 46; Go 9,175 + install.sh 27 pass, gofmt/vet clean; `ac_coverage.py` the CI way PASS 62 of 62, rows identical to round 4; for VEIN-115 PASS (0 ACs).
- **Tests added:** commit `0afbf93`, `src/web/src/test/boundaries.require.qa.test.ts` (141 tests, no AC ids); its require and parser-scope cases fail on the round 4 config.

| Check | Result |
|---|---|
| `require()` refused in every kind in every checked folder, one error each | pass |
| Parser blocks only in the checked folders; config outside them identical to `9298dfb` | pass |
| Earlier QA files and `boundaries.test.ts` | pass |
| 898 baseline titles; Playwright 46 = 46; per-AC table 62/62 | pass |

- **Blocking:** none.

### Round 4 — FAIL

- **Commands:** Go 9,175 + install.sh 27 pass, gofmt/vet clean; `pnpm format:check`, `lint`, `typecheck`, `check:api`, `build` exit 0; `pnpm test:json` 1,437 tests, 1,432 pass, the 5 failing are QA's bug report (all 898 baseline titles and every earlier round's title pass); `pnpm test:e2e` 46; `ac_coverage.py` the CI way PASS 62 of 62, rows identical to round 3.
- **Tests added:** commit `b360f8f`, `src/web/src/test/boundaries.kinds.qa.test.ts` (247 tests, no AC ids), 5 failing.

| Check | Result |
|---|---|
| Every folder, `.cts .js .jsx .mjs .cjs`, every form, one error each; `..` and non-normal paths; allowed imports | pass |
| Parser blocks change no other file's linting (computed config of 242 real files identical) | pass |
| `require()` of another feature refused in every kind | **FAIL** |

- **Blocking:** `no-require-imports` applies only to `.ts`, `.tsx`, `.mts`; in `.cts`, `.js`, `.jsx`, `.mjs`, `.cjs` a `require('@/features/shifts/api')` passes lint, tsc and `next build` (proved with a `.cjs` bundled into home's chunk). README and config claim "refused everywhere".
- **Notes:** `.cts`/`.jsx` files outside the checked folders are now linted with no rules.

### Round 3 — FAIL

- **Commands:** Go as CI runs it (PG 17 client tools copied from the compose container), 9,111 + install.sh 5 pass, gofmt/vet clean; `pnpm format:check`, `lint`, `typecheck`, `check:api`, `build` exit 0; `pnpm test:json` 1,160 pass before QA's file (all 898 baseline titles); `pnpm test:e2e` 46 pass; `ac_coverage.py` the CI way PASS 62 of 62, every row equal to the baseline except AC-60 (a baseline-worktree `pnpm install` artifact, not a regression).
- **Tests added:** commit `851e866`, `src/web/src/test/boundaries.extensions.qa.test.ts` (30 tests, no AC ids), 26 failing.

| Check | Result |
|---|---|
| Round-2 blocker: `.` and empty segments in every form, one error each | pass |
| `boundaries.test.ts` 126, `boundaries.qa.test.ts` 52, `boundaries.forms.qa.test.ts` 61 | pass |
| Seven web checks, 898 baseline titles, Playwright 46 = 46, AC table 62/62 | pass |
| Every module file kind in a checked folder is bound by the boundaries | **FAIL** |

- **Blocking:** every block `boundary()` builds covers only `**/*.{ts,tsx}`. `.mts`, `.js`, `.mjs`, `.cjs` are linted without the boundary rules, and `.cts`, `.jsx` are not linted at all. A `src/features/home/cross.mts` re-exporting `@/features/shifts/api`, loaded by a test, passes lint, tsc and Vitest.
- **Notes:** `globalThis.vi.mock('@/features/…')` is not read and not in the config's not-read list.

### Round 2 — FAIL

- **Commands:** Go as CI splits it, 9,099 + 27 = 9,126 pass, `gofmt`/`vet` clean, no Go file changed in `9298dfb..HEAD`; from `src/web` at `96c3d87`, `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0, `pnpm test:json` 1,026 pass, `pnpm build` 25 pages, `pnpm test:e2e` 46 pass; `ac_coverage.py` the CI way and for VEIN-115 PASS; every claimed form planted in a scratch copy (23,722 plants, 0 mismatches; new folders `zeta`, `shift`, `home/sub` 289, 0 mismatches); `LAYOUT: OK`; built `out/` identical to `948cdcf` (167 files, build id masked); 43 config weakenings against the two existing tests, 22 against the new one; after QA's commit, `vitest run` twice: 1,087 tests, 1,081 pass, the 6 new bug-report cases fail.
- **Tests added:** commit `259c743`, `src/web/src/test/boundaries.forms.qa.test.ts` (61 tests, no AC ids): every feature folder (`.ts`, `.tsx`, test), `ui`, `src/test` and `lib` in every claimed form, each refusal exactly one error with its folder's message; allowed paths, `journeys` and `app` give no boundary message; `require()` refused by `no-require-imports`; path-like strings, `href`, a `t` key, `vi.fn`, `vi.spyOn` and `vi.mock` of a variable left alone; 6 failing cases `<file> may not name @/features/shifts/api by a path with a . or an empty segment, in any form`.

| Check | Result |
|---|---|
| Seven web checks at `96c3d87`; 898 baseline titles pass; 37 new titles, no AC ids, none gone; `boundaries.qa.test.ts` unchanged, 52/52; Playwright 46 = 46 | pass |
| Per-AC table equal to the baseline, 62 of 62 (`Tests read` 10197; 10258 with QA's test) | pass |
| 16,737 planted refusals, each one error with the right message; 6,939 allowed lines with no boundary message; every `..` escape in every form; `lib` → `@/components/…` in every form; no false positive on the tree | pass |
| `.` and empty path segments | **FAIL** |
| One-feature folder lints without a schema error (by hand); `routes.ts`, `trades.ts` comment-only; `LAYOUT: OK`; boundary tests stable | pass |

- **Blocking:** `@/./features/shifts/api`, `@//features/shifts/api`, `@/features//shifts/api`, `@/features/./shifts/api` (and `@/./components/…` from `lib`) get no refusal in any form, from any checked folder, while `tsc`, Vitest and `next build` resolve them to the real module (proved in a scratch copy: `HomeScreen.tsx` importing `shifts` and `approvals` so, with `eslint`, `tsc`, a Vitest test and `next build` all exit 0). Already open in round 1.
- **Notes:** not claimed, missed: `vitest.mock`, `vitest.doMock`, `vitest.importActual` (`vitest` is a global alias of `vi`; `vitest.mock` hoists and mocks another feature with lint at exit 0), `vi['mock']`, `import.meta.glob`, `import.meta.resolve`, `declare module '@/features/…'`; `jest.mock` fails only through `no-unsafe-call`. Five weakenings that let a violation through (a feature dropped from the regex, no syntax rule in one feature block, the syntax rule off for a feature's `.ts` or `lib`'s `.tsx` files) and three message changes survived both earlier tests; the new test catches all eight. The README's "every place a file names a module" and the config's "see every crossing" overclaim; the README's `src/test` row does not list `boundaries.forms.qa.test.ts`. Runtime: `boundaries.test.ts` about 10 s alone, `boundaries.qa.test.ts` about 11 s, `boundaries.forms.qa.test.ts` about 26 s (suite wall time 102 → 107 s).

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

### Round 5 — 2026-10-18

- **Blocking:** none.
- **Non-blocking, carried forward as follow-ups for the small-change lane (Plan 6), per the round 4 decision:**
  - README and config "not read" list: `module.require`, `createRequire(...)`, a `require` held in a variable, `globalThis.require` (run-time loads webpack cannot follow).
  - README names three of the five boundary test files; add `boundaries.extensions.qa.test.ts`, `boundaries.kinds.qa.test.ts` and `boundaries.require.qa.test.ts`, or say `boundaries*.test.ts`.
  - `import a = require('@/features/…')` gives two errors in `.ts`/`.mts`/`.cts`; reword the "one error per refusal" comment.
  - `readdirSync('src/features')` throws a bare ENOENT if the folder is missing; rethrow with a message like the feature-name guard's.

### Round 4 — 2026-10-18

- **Blocking:** QA round 4 and code-improver finding 1: `require()` of another feature passes in `.cts`, `.js`, `.jsx`, `.mjs`, `.cjs`; refuse it in the boundary blocks (a `require` selector beside the `vi` ones) and correct the "refused everywhere" claim. Code-improver finding 2: scope the `.cts` and `.jsx` parser blocks to the checked folders.
- **Non-blocking:** code-improver finding 3: the parser blocks' comment should say the boundary blocks make ESLint lint those kinds and that `.cts` has no type information.
- **Decision (orchestrator, under the refactor's escalation rule):** a bounded round 5 fixes exactly these three items. Anything a later round finds beyond them is recorded as a follow-up for the small-change lane, and the ticket closes.

### Round 3 — 2026-10-18

- **Blocking:** QA round 3: the boundary blocks cover only `.ts` and `.tsx`; extend them to every module file kind (`ts, tsx, mts, cts, js, jsx, mjs, cjs`) and make ESLint lint the kinds it skips.
- **Non-blocking:** list `globalThis.vi.mock` in the config's and README's not-read lists.
- **Decision (orchestrator, under the refactor's escalation rule in `docs/raw/2026-10-15-structure-refactor-decisions.md`):** round 3 is the last round, and one blocking finding remains. It is narrow and mechanical, so a bounded round 4 fixes only the file kinds and the not-read note, with no other change. `code-improver` is not run on this round, because the round's only blocking item is QA's.

### Round 2 — 2026-10-15

- **Blocking:**
  1. A path with a `.` segment (other than a leading `./` or the bare `.`) or an empty segment crosses a boundary unrefused in every form: `@/./features/shifts/api`, `@//features/shifts/api`, `@/features//shifts/api`, `@/features/./shifts/api`, `@/./components/…` from `lib`. Refuse any such path in every checked folder and form, with exactly one error, so QA's six cases in `boundaries.forms.qa.test.ts` pass; `'.'` and `./x` stay allowed. (QA)
- **Non-blocking, applied in round 3** (review, QA):
  2. `eslint.config.mjs:34-43`: one regular expression per refusal for both rules (`no-restricted-imports` patterns take `regex`, compiled case-insensitively), with the `i` flag in the selectors, so `vi.mock('@/features/Shifts/api')` is refused as `import '@/features/Shifts/api'` is, and the `group`/`test` pair cannot drift.
  3. `eslint.config.mjs:54`: fail the config load on a feature folder name the patterns cannot read (outside `^[a-z][a-z0-9-]*$`).
  4. `vitest.mock`, `vitest.doMock`, `vitest.unmock`, `vitest.doUnmock`, `vitest.importActual`, `vitest.importMock`: refused as their `vi` forms (`vitest` is a global alias). (QA note)
  5. `boundaries.test.ts:38-41`: assert `ruleId:severity` per form (`no-restricted-imports` for static forms, `no-restricted-syntax` for the others), fail on any message with `ruleId` null (parse error or "File ignored"), pin one message prefix per block; add negatives `./a..b` by `import()` and `server.mock('@/features/shifts/api')`.
  6. Comments and README say exactly what is read and what is not: the config's "see every crossing" and the README's "every place a file names a module" go; `import.meta.glob`, `import.meta.resolve`, `vi['mock']`, `declare module` and templates with `${…}` are named as not read; the README's `routes.ts` row matches its header; the `src/test` row lists `boundaries.forms.qa.test.ts`; esquery ends a regular expression at an unescaped `/`; a note at `...boundaries` that a later block setting either rule replaces these options.
  7. `eslint.config.mjs:65-70`: name the helper and its locals by role (`dynamicSelector`, `regexp`, `viCall`, `literalAt`).
- **Not taken:** QA's `boundaries.qa.test.ts` resolving from `process.cwd()` (review 7): QA's file, unchanged this round; left for QA. Per-feature dynamic samples in `boundaries.test.ts` (review 4): `boundaries.forms.qa.test.ts` now covers every feature in every form.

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

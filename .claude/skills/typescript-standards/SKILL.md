---
name: typescript-standards
description: TypeScript and React standards for this repository - strict
  compiler settings, formatting, naming, components and hooks, server state
  with TanStack Query, the generated API client, translations, accessibility
  and tests named with AC ids. Load before creating or modifying any .ts or
  .tsx file.
---

# TypeScript Standards

Load this file when creating or modifying `.ts` or `.tsx` files. The app
lives in `src/web`; run every command there.

## Formatting and linting

- Prettier owns formatting (`.prettierrc.json`: single quotes, width 100).
  `pnpm format:check` prints nothing; `pnpm lint` (ESLint with
  typescript-eslint's strict type-checked rules and react-hooks) reports
  nothing. Do not hand-align.
- `pnpm typecheck` passes. `tsconfig.app.json` is strict, with
  `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`; do not relax
  them, and do not silence the compiler with `any`, `as` casts of unknown
  data, `!` or `@ts-ignore`. Narrow instead.

## Naming and modules

- Components and types in PascalCase, everything else in camelCase, files
  named after their main export (`SignInPage.tsx`, `session.ts`).
- Named exports only; no default exports except where a tool requires one
  (`vite.config.ts`, `eslint.config.js`).
- Import types with `import type`. Keep imports ordered: packages, then
  local modules.

## Components and state

- Function components and hooks only. Follow the rules of hooks; the lint
  rule enforces them.
- Server state lives in TanStack Query (`useQuery`, `useMutation`), keyed in
  one place (`src/api/queries.ts`). Components never call `fetch`: they use
  the typed client in `src/api/client.ts`, whose types are generated from
  `src/server/internal/httpapi/openapi.json` by `pnpm gen:api`. Never edit
  `src/api/schema.ts` by hand; `pnpm check:api` fails when it is stale.
- Keep local UI state in `useState`; derive the rest during render.
- The session is the `vein_session` cookie, which JavaScript cannot read.
  Never store a token, code or password in `localStorage`,
  `sessionStorage`, a URL or a log.

## Text, language and accessibility

- No user-facing string literal in a component: every text goes through
  `t('key')` from react-i18next, with the key in both `src/i18n/th.json`
  and `src/i18n/en.json`. Thai is the default language (AC-11).
- API errors arrive as `{ error: { code, params } }`; show them with
  `t('error.' + code, params)`, never the raw response.
- Every input has a visible `<label>`; buttons say what they do; never use
  `dangerouslySetInnerHTML`.
- Style with Tailwind utility classes. Layouts must work at 360 px wide
  without horizontal scrolling (AC-12).

## Tests

- Vitest with Testing Library, beside the code (`SignInPage.test.tsx`).
  Query by role and label (`getByRole`, `getByLabelText`), not by class or
  test ID, and act through `@testing-library/user-event`.
- A test that proves an AC names it in its `describe` or `it` title:
  `describe('AC-09 first sign-in', …)`. `pnpm test:json` writes
  `test-results/vitest.json`, which `.claude/scripts/ac_coverage.py` reads
  with `--results`.
- Mock the network at `fetch` (see `src/test/fetch.ts`), never the API
  client's internals, so a test exercises the same request the app sends.
- No skipped or focused tests (`it.skip`, `it.only`) in a commit.

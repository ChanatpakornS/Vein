---
id: VEIN-025
title: Serve the Next.js app from vein-api
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 13)
acs: []
deferred: []
depends_on: [VEIN-014, VEIN-024]
status: qa
---

# VEIN-025 — Serve the Next.js app from vein-api

## Goal

The `src/web` Next.js app builds as a static export, and vein-api serves it from `VEIN_WEB_DIR` on the API's origin, one page per route with a 404 page and a per-page hash-based CSP; in development vein-api proxies `next dev` at `VEIN_WEB_DEV_URL`.

## Acceptance criteria in scope

None — enabler for VEIN-026.

## Design notes

- Plan 2 Task 13 was rewritten on 2026-10-08 for the approved Next.js static export ([decision](../raw/2026-10-08-frontend-nextjs-decision.md)) and verified in Chromium; follow the plan, not the earlier Vite text.
- Next.js 16 App Router, `output: 'export'`, TanStack Query, i18next, Tailwind 4, Vitest/jsdom, ESLint flat config, openapi-typescript/fetch, pinned exactly; shadcn/ui, nuqs and openapi-react-query wait for the first screen that needs them.
- `httpapi.NewWebApp` serves `<path>.html`, then `<path>/index.html`, then the file, then `404.html`, and vein-api hashes each page's inline scripts into its CSP when it loads the build (no build-time hash file); `pnpm build` fails on inline styles.
- `httpapi.NewWebDevProxy` keeps the Host header; it is refused with `VEIN_WEB_DIR` or off localhost.
- Update `.claude/skills/typescript-standards/SKILL.md` for Next.js as the plan's re-check lists (static export rules, named-export exceptions for `page.tsx` and config files, `src/screens/`, no `src/pages/`, `next/navigation` in tests, no `window` during render, no inline styles, `next typegen && tsc --noEmit`).
- Full steps and verified code: the plan, Task 13.

## Implementation

### Round 1

- **Commits:** `76dcb39` VEIN-025 feat(web): Next.js app scaffold, a static export served by vein-api on the API's origin
- **Files:** Go: `internal/httpapi/web.go`, `web_test.go` (new), `api.go` (`Deps.Web` mounted at `/`), `cmd/vein-api/main.go` (`webApp()`, `VEIN_WEB_DIR`, `VEIN_WEB_DEV_URL`), `serve_api_test.go` (`TestServerDepsReadsTheApp`). Web: new `src/web` (package and lockfile, ESLint, tsconfig, Next, PostCSS and Vitest config, `scripts/api-types.mjs`, `scripts/check-export.mjs`, `app/layout.tsx`, `page.tsx`, `not-found.tsx`, `globals.css`, `src/i18n`, `src/api` with the generated `schema.ts`, `src/components`, `src/screens`, `src/test`). `.claude/skills/typescript-standards/SKILL.md` updated for Next.js.
- **Checks:** red steps failed as the plan expects; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (13 packages); `pnpm install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (3), `build`, `check:api` exit 0; tsconfig unchanged by the build; coverage `--ticket VEIN-025 --check` PASS (no ACs). Served build: `/` 200 with `no-cache`, a CSP with 3 script hashes, ETag, `nosniff`, `same-origin`; `/index.txt` `text/plain`; `/nothing` 404. Headless Chromium: Thai heading, switch to English, no CSP violations; through `next dev` behind the proxy, `/_next/hmr` upgrades (101) and an edit hot-updates and stays English.
- **Plan deviations:** the browser check used `vein_test` (one org, `dev0258113`, left there); the session-null-on-401 rule in the standards arrives with Task 14's session.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

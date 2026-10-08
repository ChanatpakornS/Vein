---
id: VEIN-025
title: Serve the Next.js app from vein-api
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 13)
acs: []
deferred: []
depends_on: [VEIN-014, VEIN-024]
status: done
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

### Round 2

- **Commits:** `b253e15` VEIN-025 fix: answer 404 for any path the build lacks, keep the dev proxy on loopback, show an unavailable notice, accept body-less replies, survive blocked storage, build under paths with spaces
- **Files:** `internal/httpapi/web.go`, `web_test.go`; `cmd/vein-api/main.go`, `main_test.go`, `serve_api_test.go`; `src/web/scripts/check-export.mjs`, `src/api/client.ts`, `client.test.ts` (new), `src/i18n/index.ts`, `index.test.ts` (new), `th.json`, `en.json`, `src/components/Frame.tsx`, `Frame.test.tsx`, `src/screens/HomeScreen.tsx`
- **Fixes:** (1) `serveFile` stats first; any stat or open error is not found except `ErrPermission` (logged, 503) (`TestTheAppAnswersNotFoundForWhatItCannotServe`; QA's three subtests pass unchanged). (2) the dev URL must be `localhost`, `127.0.0.1` or `::1`; with it, `VEIN_ADDR` defaults to `127.0.0.1:8080` and must be loopback, checked in `serve` before the database opens (`TestServeRefusesTheDevProxyOnEveryInterface`). (3) `HomeScreen` shows loading only while pending; `Frame` shows `org.unavailable` for errors other than not found. (4) `unwrap` decides by `response.ok`; new `unwrapEmpty` for 204s. (5) language switched first, storage calls wrapped. (6) `check-export.mjs` uses `fileURLToPath` and exits 1 with no page (shown building under a path with a space).
- **Ride-alongs:** hidden segments (except `.well-known`) and non-regular files refused; `/404`, `/404.html`, `/_not-found` answer 404; a missing file under `_next/` gets a bodyless 404 (directories there keep the 404 page, as QA's test requires); script terminator `</script[\s/>]`, non-JavaScript types not hashed; a rebuild needs a restart, documented.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; pnpm `install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (14), `build`, `check:api` exit 0; coverage `--ticket VEIN-025 --check` PASS.

## QA

### Round 1 — FAIL

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 before QA's tests, exit 1 with them (3 subtests of `TestVEIN025PathsStayInsideTheBuild`); `pnpm install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (3), `build`, `check:api` exit 0 from a clean `out` and `.next`; coverage `--ticket VEIN-025 --check` PASS (no ACs); headless Chromium against the built vein-api; curl `--path-as-is` on odd paths.
- **Tests added:** commit `8d7af71`: `internal/httpapi/vein025_acceptance_test.go` (`TestVEIN025PathsStayInsideTheBuild`, `TestVEIN025EachPageAllowsExactlyItsInlineScripts`, `TestVEIN025HeadersOnEveryResponse`, `TestVEIN025TheAPIIsUnchangedByTheApp`, `TestVEIN025PagesAreTheSameAtEveryHost`); `cmd/vein-api/vein025_acceptance_test.go` (`TestVEIN025StartupRefusesABadAppSetting`).

| Check | Result |
|---|---|
| One page per route, `404.html` with 404 | pass |
| Each page's CSP lists exactly its inline scripts' hashes, no `unsafe-inline`; in Chromium the hashes match and there is no violation | pass |
| nosniff, Referrer-Policy, `_next/static` immutable, everything else `no-cache` | pass |
| AC-58: `/api/` and `/healthz` answer exactly as without the app, CSRF refusals included; pages are identical at every host and carry no tenant data | pass |
| Traversal (`..`, `%2e%2e`, encoded slashes, `/_next/../../`, backslashes) never leaves the build | pass |
| A path that names nothing gets the 404 page | **fail**: `/favicon.ico/x`, `/index.txt/anything` (ENOTDIR) and a segment over 255 bytes answer 503 and log at ERROR |
| Startup refuses a bad build or dev-proxy setting | pass |

- **Notes:** unknown organisation hosts get the pages (no tenant data; the API answers 404 and the app says so); `/404`, `/404.html`, `/_not-found` answer 200; a 405 has no CSP; the dev proxy's "off localhost" is judged by the base domain, not the dev URL's host; the browser check script is in the session scratchpad.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `web.go:173` `serveFile`: only `ErrNotExist`/`ErrInvalid` mean "no such file", so ENOTDIR, ENAMETOOLONG and EINVAL answer 503 and log at ERROR for any anonymous client. Treat every open or stat error as not found except permission errors (logged, 503). (QA FAIL; review)
  2. `main.go:193,260`: the dev proxy is "localhost only" by base domain alone, while `VEIN_ADDR` defaults to `:8080` on every interface and `VEIN_WEB_DEV_URL` may name another machine. Require a loopback target (`localhost`, `127.0.0.1`, `[::1]`), and when the dev proxy is on, refuse a non-loopback listen address or default it to `127.0.0.1:8080`. (review; QA)
  3. `HomeScreen.tsx:10`, `Frame`: any `/org` error leaves "loading" forever, and a 5xx or network failure shows nothing. Branch on the query state; `Frame` shows a generic unavailable message (both languages) for errors other than `not_found`; test it. (review)
  4. `client.ts:37` `unwrap`: a 2xx with no body (204 from sign-out and unassign) throws. Decide by `response.ok`, and add `unwrapEmpty` for body-less replies; test it. (review)
  5. `i18n/index.ts:27,34`: unguarded `localStorage` throws where storage is blocked (LINE's in-app browser, Safari), unmounting the app. Change the language first, and wrap `getItem`/`setItem` in try/catch; test it. (review)
  6. `check-export.mjs:15`: `join(out.pathname, …)` uses the URL-encoded path, so a checkout under a path with a space fails the build; use `fileURLToPath`, and exit 1 when no page was checked. (review)
- **Non-blocking** (ride along): refuse hidden path segments (except `.well-known`) and non-regular files before opening (review); say in `NewWebApp`'s doc and the usage text that a rebuild needs a restart (review); loosen the inline-script terminator to `</script[\s/>]` and skip non-JavaScript `type`s when hashing (review); `/404`, `/404.html` and `/_not-found` answer 404, and a missing `_next/` file gets a bodyless 404 (review; QA). Left: page-level 404 at unknown organisation hosts (a product question, no tenant data at risk); CSP on the 405 response; the `x/net/html` tokenizer for hashing.

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged, rerun in the full suite): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./...` exit 0 with QA's three failing subtests now passing, pnpm `format:check`, `lint`, `typecheck`, `test`, `build`, `check:api` exit 0, coverage `--ticket VEIN-025 --check` PASS.
- **Blocking:** none. All six round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): page-level 404 at unknown organisation hosts (product question); CSP on the 405 response; the `x/net/html` tokenizer for hashing.

# 2026-10-08 — Frontend: a Next.js thin client (approved)

Record of a product-owner decision. The product owner's words are quoted
verbatim.

## Decision

Product owner, in the project chat on 2026-10-08, approving the proposal
below: "Approve the reasearch"

Consequence for Plan 2: `src/web` is built with Next.js (App Router) as a
static export served by `vein-api` on the same origin as `/api/v1`, with
TanStack Query, instead of Vite and React Router. Decisions A0, A1, A2, A5
and A6 are unchanged. VEIN-025 and VEIN-026 follow this proposal where it
differs from Plan 2's Tasks 13 and 14; the plan itself is re-checked by the
system designer before VEIN-025 starts.

## The approved proposal (copied as written)

# Vein frontend: a Next.js thin client

Date: 2026-10-08. Status: **approved** by csap on 2026-10-08 (Next.js static
export, the recommended option). Nothing in the
repository has changed.

## Recommendation in one paragraph

Build `src/web` with **Next.js 16 (App Router) as a static export**
(`output: 'export'`), and let `vein-api` keep serving it on the same origin
as `/api/v1`, exactly as VEIN-025 planned for the Vite build. Every page is
a Client Component; all data comes from the Go API through **TanStack Query
v5** with a client generated from `openapi.json`. UI is **shadcn/ui on
Tailwind 4 (Base UI primitives)**, copied into the repo so there is no
component library to upgrade. This keeps decisions A0, A1, A2, A5 and A6 as
they are and changes only the build tool and router named in Plan 2.

A plain Vite + TanStack Router SPA would be slightly simpler for an app that
is entirely behind sign-in (no Node runtime, no Next export limits). Next.js
is worth it if Vein will want public or server-rendered pages later
(hospital landing pages, LINE share previews, SEO), because the same code
can then move to a Node server without a rewrite. Pick one before VEIN-025
starts; the rest of this plan assumes Next.js.

## Stack (versions from npm, 2026-10-08)

| Concern | Choice | Version | Why |
|---|---|---|---|
| Framework | Next.js App Router, `output: 'export'` | 16.4.0 | Turbopack is the default in 16; React 19.2+ required |
| React | React | 19.3.0 | React Compiler is stable but off by default; leave it off until the first screens are in |
| Server state | `@tanstack/react-query` | 5.104.1 | One browser `QueryClient`, `staleTime` 60 s, keys in `src/api/queries.ts` (already the standard) |
| API types | `openapi-typescript` + `openapi-fetch` | 7.13.0 / 0.17.0 | Already decided in A6; smallest option |
| Query hooks | `openapi-react-query` | 0.5.4 | ~1 kB typed `useQuery`/`useMutation` over openapi-fetch. Optional: hand-written hooks in `queries.ts` are fine too |
| Components | shadcn/ui CLI, Base UI primitives | shadcn 4.21.4, `@base-ui/react` 1.8.0 | Base UI became shadcn's default in July 2026; source lives in `src/components/ui`, so only what is used ships |
| Styling | Tailwind CSS | 4.3.3 | Already in the standards; 360 px rule (AC-12) unchanged |
| Forms | `react-hook-form` + `zod` | 7.89.0 / 4.6.5 | Only for forms with more than two fields; sign-in can stay plain `useState` |
| URL state | `nuqs` | 2.10.2 | Filters, calendar month and list paging live in the query string, so links and back work |
| Client state | none, or `zustand` 5 later | | TanStack Query plus URL state covers everything in M1 |
| i18n | `i18next` + `react-i18next` | 26.4.2 / 17.0.16 | Already in the standards and works fully client-side. `next-intl` (4.14.9) is the better fit only once Vein runs a Next server |
| Tests | Vitest + Testing Library; Playwright in Plan 5 | 5.0.3 / 1.64.0 | Unchanged from the standards |
| Lint | ESLint flat config + Prettier | eslint 10.12 | `next lint` was removed in Next 16; run ESLint directly |

Libraries left out on purpose: NextAuth/Auth.js (Go owns the session),
Redux, an HTTP client like axios (openapi-fetch is enough), a CSS-in-JS
library, Server Actions (none in a static export, and TanStack's docs warn
against them as a `queryFn`).

## How it fits the architecture decisions

| Decision | Effect |
|---|---|
| A0 one binary, same origin | **Kept.** `next build` writes `src/web/out/`; `vein-api` serves it from `VEIN_WEB_DIR` with the `/api/v1` routes beside it. No Node process in production. |
| A1 subdomain per organisation | **Kept, no Next code needed.** The same static files are served on every `<slug>.<base>` host; the browser calls `/api/v1` on its own host, and Go resolves the org from `Host` as VEIN-022 does. No Next proxy or host rewrite. |
| A2, A5 | Untouched (server only). |
| A6 OpenAPI contract | **Kept.** `pnpm gen:api` and `check:api` stay; optional `openapi-react-query` sits on the same client. |
| Session cookie and CSRF | **Kept.** `vein_session` is host-only, `SameSite=Lax`, httpOnly, set by Go. The Origin / `Sec-Fetch-Site` check in VEIN-022 still applies because all calls are same-origin `fetch`. |

## What a static export changes, and how to handle it

1. **Dynamic routes.** Export has no dynamic routes without
   `generateStaticParams`, and IDs (shifts, people) are not known at build
   time. Use query strings for detail screens: `/shifts/detail?id=…`, read
   with `useSearchParams` inside a `<Suspense>` boundary. Go's fallback stays
   simple: serve `<path>.html` or `<path>/index.html` if it exists, else
   `404.html`, instead of one `index.html` for everything.
2. **No rewrites, proxy or headers in production.** Not needed: Go is the
   front door, sets the headers and serves the API.
3. **Development.** Run `next dev` on :3000 and let `vein-api serve` proxy
   every non-`/api/` request to it when `VEIN_WEB_DEV_URL` is set
   (`httputil.ReverseProxy` passes the HMR websocket). The browser opens
   `wattana.localhost:8080`, so the `Host` header and the cookie are exactly
   as in production. This is better than a Next rewrite, because whether a
   Next rewrite keeps the original `Host` is unverified, and A1 depends on it.
4. **Content-Security-Policy.** Next's exported pages contain inline
   bootstrap scripts, and nonces need a server. VEIN-025's "strict security
   headers" must either hash those scripts at build time (a small script
   that reads `out/**/*.html` and writes the hashes Go sends) or allow
   `'unsafe-inline'` for `script-src`. Plan on the hash script; this is the
   one real cost Next adds over Vite.
5. **Route guard.** There is no server-side redirect. A client
   `useSession()` query on `/api/v1/session` decides between the sign-in
   page and the app in the root layout. The API, not the UI, enforces
   access, as RBAC already does.

## Folder layout

```
src/web/
  app/                    App Router pages, all 'use client' below the root layout
    layout.tsx            <html lang>, Providers, session gate
    sign-in/page.tsx      VEIN-026
    (app)/dashboard/page.tsx, calendar/, shifts/, shifts/detail/   (Plan 5)
  src/api/schema.ts       generated, never edited
  src/api/client.ts       openapi-fetch client, baseUrl '/api/v1', credentials 'same-origin'
  src/api/queries.ts      every query key and hook
  src/components/ui/      shadcn components, only those used
  src/i18n/th.json, en.json
  src/test/fetch.ts       fetch mock (unchanged rule)
  next.config.ts          output 'export', images.unoptimized, trailingSlash false
```

## TanStack Query rules for this app

- One `QueryClient` made in `Providers` with `useState(() => new QueryClient(...))`;
  defaults `staleTime: 60_000`, `retry` off for 4xx, `refetchOnWindowFocus` on.
- Errors arrive as `{ error: { code, params } }`; a single `toApiError`
  helper turns them into `t('error.' + code, params)`.
- A 401 from any query clears the cache and shows sign-in.
- Mutations invalidate the keys they change; no optimistic updates in M1.
- Server prefetch with `HydrationBoundary` is for later, if Vein moves to a
  Next server; nothing in this plan depends on it.

## Changes this would need in the repository (not made)

These belong to the Plan 2 web tickets, after the M1 story gate thread
finishes its work on the PR #4 branch:

- `docs/plans/...plan-2...md` Task 13 and the tech-stack line; VEIN-025's
  design notes: Vite and React Router become Next.js (static export) and
  file routing; Go's fallback serves per-route HTML; dev proxy via
  `VEIN_WEB_DEV_URL`; the CSP hash step.
- VEIN-026: the sign-in screen moves to `app/sign-in/page.tsx`; ACs unchanged.
- `.claude/skills/typescript-standards/SKILL.md`: replace React Router
  wording, add "pages are Client Components; no Server Actions, `cookies()`
  or dynamic route segments while the app is a static export", add the
  `nuqs` and shadcn rules. Default exports are required for `page.tsx` and
  `layout.tsx`, so extend the named-exports exception to them.
- `docs/wiki/architecture.md` and the roadmap: "React app" becomes "Next.js
  app (static export)".

## Open points for the product owner

1. Next.js static export (this plan) or a Vite + TanStack Router SPA. Both
   keep A0 and A1; Next costs the CSP hash step and query-string detail
   URLs, and buys an easy path to server rendering later.
2. Whether any public page (per-hospital landing, LINE link previews) is
   expected before Plan 6. If yes, Next with a Node server becomes worth
   the second deployable, and A0 needs revisiting.

## Sources

- Next.js 16 upgrade guide, static exports, SPA guide, proxy file convention
  (vercel/next.js docs on `canary`); https://nextjs.org/blog/next-16
- TanStack Query advanced SSR guide:
  https://tanstack.com/query/latest/docs/framework/react/guides/advanced-ssr
- shadcn changelog, Base UI default (2026-07):
  https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default
- openapi-react-query README (openapi-ts/openapi-typescript on GitHub)
- Version numbers: npm registry, 2026-10-08.
- Not verified: what Next 16.4 adds, whether Next rewrites keep `Host`.

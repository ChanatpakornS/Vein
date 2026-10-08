---
id: VEIN-025
title: Serve the Next.js app from vein-api
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 13)
acs: []
deferred: []
depends_on: [VEIN-014, VEIN-024]
status: dev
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

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-025
title: Serve the React app from vein-api
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 13)
acs: []
deferred: []
depends_on: [VEIN-014, VEIN-024]
status: todo
---

# VEIN-025 — Serve the React app from vein-api

## Goal

The `src/web` scaffold builds, and vein-api serves it from `VEIN_WEB_DIR` on the API's origin with strict security headers.

## Acceptance criteria in scope

None — enabler for VEIN-026.

## Design notes

- **Superseded in part (2026-10-08):** the product owner approved a Next.js static export with TanStack Query in place of Vite and React Router ([decision](../raw/2026-10-08-frontend-nextjs-decision.md)). Re-check Plan 2's Tasks 13–14 against it with the system designer before this ticket starts.
- Vite, React 19, React Router, TanStack Query, i18next, Tailwind 4, Vitest with Testing Library, ESLint, Prettier, openapi-typescript and openapi-fetch, pinned exactly.
- `pnpm gen:api` and `check:api` keep the generated types in step with `openapi.json`; `internal/httpapi/web.go` serves the build with the `index.html` fallback, mounted at `/` without a method (a `GET /` pattern panics beside `/api/`).
- Full steps and verified code: the plan, Task 13.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

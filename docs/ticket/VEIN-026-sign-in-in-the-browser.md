---
id: VEIN-026
title: Sign in in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 14)
acs: [AC-09]
deferred: []
depends_on: [VEIN-025]
status: todo
---

# VEIN-026 — Sign in in the browser

## Goal

An invited person signs in with their code, sets a password, and is asked to link LINE with consent, in Thai by default.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Finished: first sign-in, set password, link LINE with consent or skip, sign in, home; Vitest screen tests named `AC-09 …` and `TestAC09AnInvitedPersonSignsInToTheApp` driving the journey through the real server and database | — |

## Design notes

- **Superseded in part (2026-10-08):** the product owner approved a Next.js static export with TanStack Query in place of Vite and React Router ([decision](../raw/2026-10-08-frontend-nextjs-decision.md)). Re-check Plan 2's Tasks 13–14 against it with the system designer before this ticket starts.
- Screens: first sign-in, set password, link LINE, sign in, home; `SessionGate` redirects people with no session or no password yet.
- Vitest results reach the coverage script through `pnpm test:json` (`--results src/web/test-results/vitest.json`).
- Full steps and verified code: the plan, Task 14.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

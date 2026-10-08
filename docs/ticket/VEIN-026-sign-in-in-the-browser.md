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

An invited person signs in at their subdomain with their code, sets a password, and is asked to link LINE with consent, in Thai by default.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Finished: first sign-in, set password, link LINE with consent or skip, sign in, home; Vitest screen tests named `AC-09 …` and `TestAC09AnInvitedPersonSignsInToTheApp` driving the journey through the real server and database | — |

## Design notes

- Plan 2 Task 14 was rewritten on 2026-10-08 for the Next.js static export and verified in Chromium; follow the plan.
- Pages `app/first-sign-in`, `app/set-password`, `app/sign-in`, `app/(member)/page.tsx`, `app/(member)/link-line`; screens in `src/screens/`; `SessionGate` in `app/(member)/layout.tsx` sends people without a session to sign in and people without a password to set one.
- Tests use the `next/navigation` stand-in; Vitest results reach the coverage script through `pnpm test:json` (`--results src/web/test-results/vitest.json`).
- Proof: Vitest tests named `AC-09 first sign-in …` and `TestAC09AnInvitedPersonSignsInToTheApp`.
- Full steps and verified code: the plan, Task 14.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-014
title: Add the SQL and TypeScript standards
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 2)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-014 — Add the SQL and TypeScript standards

## Goal

`*.sql`, `*.ts` and `*.tsx` files load their standards through the `AGENTS.md` capabilities table, and the skill hook injects every skill once per session, not only the first.

## Acceptance criteria in scope

None — enabler for VEIN-016 to VEIN-026.

## Design notes

- SQL standards are a checklist pointing at `src/server/README.md`'s tenancy rules, which stay canonical; TypeScript standards cover strict TS, the generated API client, i18n and Vitest naming with AC ids.
- Fix `.claude/hooks/enforce_ai_skills.py`: its once-per-session marker is keyed by the file stem (`SKILL` for every skill), so after `go-standards` no other skill is injected; key it by the skill's path.
- Update the roadmap's stack line and lines ~80–82 (VEIN-012 carry-over).
- Full steps and verified code: the plan, Task 2.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

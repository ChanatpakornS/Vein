---
id: VEIN-039
title: Assign roles in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 12)
acs: [AC-06]
deferred: []
depends_on: [VEIN-038]
status: qa
---

# VEIN-039 — Assign roles in the browser

## Goal

`/admin/roles` lists, gives and removes role assignments at units, and creates custom roles from catalogue permissions.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | Finished: roles assigned and custom roles created in the browser; the API decides escalation | — |

## Design notes

- `roleKey`/`roleOf` encode a RoleRef for a `<select>`; the person picker uses `GET /people`; the screen only shows the API's refusal.
- Full steps and verified code: the plan, Task 12.

## Implementation

### Round 1

- **Commits:** `321107b` VEIN-039 feat(web): assign roles and create custom roles
- **Files (src/web):** `src/screens/RolesScreen.tsx`, `RolesScreen.test.tsx`, `app/(member)/admin/roles/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json`, `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-039 --check` PASS (AC-06).
- **Plan deviations:** built-in role codes narrowed without a cast; one refusal at a time, cleared when the input changes; notes instead of forms (no assignments, no permission to list people, no active person); active people only in the picker; `person_inactive` shown as `assignee_inactive` in the assign form; a test checks every code these endpoints return has text in both languages.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

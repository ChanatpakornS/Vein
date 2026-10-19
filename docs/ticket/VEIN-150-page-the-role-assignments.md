---
id: VEIN-150
title: Page the role assignments
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 6)
acs: [AC-73]
deferred: []
depends_on: [VEIN-149]
status: qa
---

# VEIN-150 — Page the role assignments

## Goal

The role assignments are paged on the server and the Roles screen shows them page by page, completing AC-73.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-73 | Role assignments are paged on the server and in the app (with VEIN-149, the AC in full) | — |

## Design notes

- `rbac.AssignmentPage(ctx, tx, units, after *AssignmentKey, limit)` replaces `ListAssignments`; order `(unit_id, staff_id, id)`.
- `listAssignments` passes units where the caller may manage roles and answers `{"assignments": [...], "next"}`.
- Web: `features/roles/api.ts`, `RolesScreen.tsx` with "Show more", i18n, generated `schema.ts`.
- New tests `rbac/page_test.go`, `httpapi/assignments_pages_test.go`. Full steps: the plan, Task 6.

## Implementation

### Round 1 — 2026-10-19

Commit `8f1a21f` VEIN-150 feat(roles): page the role assignments. Base `fee66d6`.

- Server: `rbac.AssignmentPage` / `AssignmentKey` replace `ListAssignments`; `GET /role-assignments` answers `{"assignments": [...], "next"}`; a cursor staff ID with a NUL byte is a 400 (`isText`, as in VEIN-149); OpenAPI.
- Web: assignments as an infinite query with "Show more" (`roles.more` en/th); `schema.ts` regenerated. VEIN-149's Roles behaviour unchanged.
- Tests: `rbac/page_test.go`, `httpapi/assignments_pages_test.go`, AC-73 additions to `RolesScreen.test.tsx`.
- QA files: `vein033_acceptance_test.go` and `Roles.qa.test.tsx` as the plan prescribes; `RolesFind.qa`, `RolesPicker.qa`, `RolesReadOn.qa` mocks wrapped as `{ assignments: [] }` (shape only, no assertion changed).
- Red first; gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (1,631) pass. Playwright not run.

## QA

## Feedback

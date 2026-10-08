---
id: VEIN-033
title: Manage people and list role assignments
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 6)
acs: [AC-05, AC-06]
deferred: [AC-05, AC-06]
depends_on: [VEIN-032]
status: qa
---

# VEIN-033 — Manage people and list role assignments

## Goal

Admins list people, add and remove secondary units, and deactivate or reactivate people (ending their sessions), and the API lists role assignments.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | People are listed, given secondary units, deactivated and reactivated | VEIN-038 |
| AC-06 | Role assignments are listed; deactivating needs the same cover check as invites | VEIN-039 |

## Design notes

- Adds `people/manage.go`, `auth.EndSessions`, `rbac.ListAssignments`; deactivation uses the invite cover check, refactored into `checkCoversPerson`.
- The last Org Admin cannot be deactivated (409); a home membership cannot be removed (409).
- Full steps and verified code: the plan, Task 6.

## Implementation

### Round 1

- **Commits:** `6756c59` VEIN-033 feat: manage people and list role assignments
- **Files:** `internal/people/manage.go`, `manage_test.go`, `internal/auth/end_sessions_test.go`, `internal/httpapi/manage_people_test.go` (new); `internal/auth/store.go` (`EndSessions`), `internal/rbac/store.go` (`Listed`, `ListAssignments`), `internal/httpapi/people.go`, `roles.go`, `routes.go`, `errors.go` (`home_membership`), `openapi.json`, `admin_qa_helpers_test.go` (`rbacOrg.member`), `vein023_acceptance_test.go` (five AC-58 targets); `src/web/src/api/schema.ts`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` pass; coverage `--ticket VEIN-033 --check` PASS (AC-05, AC-06).
- **Plan deviations:** reactivating checks cover of the roles the person gets back, after the update in the same transaction (`TestAC06ReactivatingNeedsCoverOfTheRolesTheyGetBack`); `SetActive` locks the row and writes only on a change, and setting the same state records no event; people writes take `c.lockTree()` in `managedPerson`; membership events are recorded under the home unit.
- **Not done:** no store-level test for `rbac.ListAssignments` (covered over HTTP); screens are VEIN-038 and VEIN-039.

## QA

Pending.

## Feedback

None yet.

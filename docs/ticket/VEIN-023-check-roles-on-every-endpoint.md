---
id: VEIN-023
title: Check roles on every endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 11)
acs: [AC-06, AC-50, AC-58]
deferred: [AC-06, AC-50]
depends_on: [VEIN-022]
status: feedback
---

# VEIN-023 — Check roles on every endpoint

## Goal

Role, assignment and invite endpoints, each authorised at its unit, checked for escalation and audited, plus proof that every route checks access.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | Role, assignment and invite endpoints authorised at their unit and checked for escalation | Plan 3 (admin screens) |
| AC-50 | Every role, assignment and invite change writes its event; refused changes record nothing | Plan 9 |
| AC-58 | Server permissions finished: another organisation's data reads as 404, a missing permission is 403, and a generic test over every route proves each checks access | — |

## Design notes

- From VEIN-020: removing an assignment needs the same escalation check as assigning: `CheckGrantable` with the role's permissions at the assignment's unit, before `Unassign`.
- From VEIN-019: `audit.Event` values are flat `map[string]string`; `role.created` joins its permissions, and `recordAssignment` passes `id`, `personId`, `unitId` and `role` fields instead of the nested `assignmentBody` (adapt the plan's tests that decode it).
- Each handler finds its target first, so another organisation's data reads as 404.
- Tests: a role-by-action matrix, a generic test over the route table, and audit checks.
- Full steps and verified code: the plan, Task 11.

## Implementation

### Round 1

- **Commits:** `34da38a` VEIN-023 feat(httpapi): role, assignment and invite endpoints, each checked and audited
- **Files:** `internal/httpapi/roles.go`, `roles_test.go` (new); `routes.go`, `errors.go`, `api.go`, `openapi.json`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (12 packages); coverage `--ticket VEIN-023 --check` PASS (AC-58 pass; AC-06, AC-50 partial, deferred parts); with `CheckGrantable` removed from assign and unassign, the escalation and "refused change records nothing" tests fail.
- **Plan deviations:** body routes use `bodyOf[T]` (`createRole`, `assignRole` list 400 and 413); audit values are flat (`role.assigned`/`role.unassigned`: `id`, `personId`, `unitId`, `role` as the built-in code or the custom role's ID; `role.created`: `name`, `permissions` as a JSON array string, like `track.created`'s `ranks`); assign, unassign and invite find the target first; unassign runs `authorize` and `CheckGrantable` with the role's permissions at the assignment's unit before `Unassign`; `createRole` authorises before validating permissions, so a caller without `roles.manage` gets 403, not 422; `call.root()` uses a new `call.loadTree()`, which `authorize` now shares; `rbac.ErrInactivePerson` answers 409 `person_inactive`; `openapi.json` kept in its compact style; extra tests (removing a role one could give, store refusal codes, custom role IDs in events, audit target and scope checks).
- **Not done:** `TestAC58EveryRouteChecksAccess` accepts 404 or 400 as well as 403 for a caller with no role, as the plan specifies; the role matrix proves the 403s. AC-06 and AC-50 stay partial (Plans 3 and 9).

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (12 packages, 0 skipped); coverage `--ticket VEIN-023 --check --list-tests` PASS (AC-58 pass; AC-06, AC-50 partial as deferred); a live run: `migrate` and `create-org` for two organisations in a scratch database, served and driven with curl, then dropped.
- **Live run:** create, list, assign, unassign and invite answer 201, 200, 201, 204, 201; the role list shows only the caller's organisation; another organisation's person, unit, assignment and invite target read 404 `not_found`; a session at another organisation's host gets 401; removing the last Org Admin gets 409 `last_org_admin`; audit rows match each change, and refused calls write none in either organisation.
- **Tests added:** commit `50f1817`, `internal/httpapi/vein023_acceptance_test.go` (black-box over real HTTP): `TestAC06RoleChangesAreCheckedForEscalationAtTheirUnit` (8), `TestAC58RoleEndpointsKeepOrganisationsApart` (6), `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403` (one per permitted route in `openapi.json`, a real target, exactly 403 for Staff, no role, and every permission but the route's own).

| AC | Tests | Result |
|---|---|---|
| AC-06 | `TestAC06TheRoleMatrix/*`, `TestAC06RoleChangesAreCheckedForEscalationAtTheirUnit/*` | pass (partial: admin screens, Plan 3) |
| AC-50 | `TestAC50RoleAndInviteChangesAreAudited/*`, the refusal subtests' audit counts | pass (partial: audit viewing, Plan 9) |
| AC-58 | `TestAC58RolesOfAnotherOrganisationAreNotFound/*`, `TestAC58EveryRouteChecksAccess/*`, `TestAC58RoleEndpointsKeepOrganisationsApart/*`, `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403/*` | pass |

- **Line coverage:** cmd/vein-api 97.1%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 91.1%, names 100.0%, org 95.8%, people 95.4%, rbac 83.3%, testdb 74.5%, track 95.2%.
- **Notes:** another organisation's custom role in an assignment body answers 422 `unknown_role`, identical to a missing role, while a foreign person or unit answers 404; audit field names differ between `create-org` (`person_id`, `unit_id`, `code_expires_at`) and the new endpoints (`personId`, `unitId`, `id`).

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `roles.go:207-216` `invitePerson`: no escalation check. An invite replaces the target's code, and signing in with it resets their password, so a ward admin with `people.manage` can invite an Org Admin homed in their ward and take over that account. Before `auth.Invite`, refuse with 403 `escalation` unless the caller could grant every assignment the target holds (`CheckGrantable` with each assignment's role permissions at its unit). Test with an Org Admin target homed below the caller. (review)
  2. `roles.go:157-164`: a custom role ID is returned and audited as the client typed it; lowercase it once before `RolePermissions` and `Assign`. (review)
  3. `api.go:378-384` `checkUnsafe`: a body-less `POST /people/{id}/invite` without `Content-Type` gets 415, though the route takes no body. Exempt an empty body (`ContentLength == 0`) on any route without a `body` field; body routes still answer 400 on an empty body. (review)
  4. Audit field names: settle on one convention before events accumulate. Use camelCase, as the API's JSON and the new endpoints do: change `create-org`'s `person.created` (`staffId`, `homeUnitId`), `role.assigned` (add `id`; `personId`, `unitId`) and both `person.invited` events (`codeExpiresAt`), and adapt their tests. (QA)
- **Non-blocking** (ride along): read the person before `rbac.Unassign` rather than after it (review); `TestAC58EveryRouteChecksAccess` accepts 404 or 400, now backed by QA's exact-403 test, so it may stay (review). Left: a caller with no role can tell an existing ID in their own organisation from a missing one (403 vs 404), low risk with UUIDs (review); another organisation's role in a body answers 422 like a missing one, which leaks nothing (QA).

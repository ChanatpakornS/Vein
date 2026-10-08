---
id: VEIN-023
title: Check roles on every endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 11)
acs: [AC-06, AC-50, AC-58]
deferred: [AC-06, AC-50]
depends_on: [VEIN-022]
status: qa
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

Pending.

## Feedback

None yet.

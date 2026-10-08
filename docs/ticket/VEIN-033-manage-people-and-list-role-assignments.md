---
id: VEIN-033
title: Manage people and list role assignments
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 6)
acs: [AC-05, AC-06]
deferred: [AC-05, AC-06]
depends_on: [VEIN-032]
status: done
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

### Round 2

- **Commits:** `787a971` VEIN-033 fix: wait for a deactivation at sign-in and end sessions on every deactivation
- **Files:** `internal/auth/store.go`, `end_sessions_test.go`; `internal/httpapi/people.go`, `roles.go`, `api.go`, `manage_people_test.go`
- **Fixes:** `lockCredentials` takes `FOR UPDATE OF c FOR SHARE OF p`, so a sign-in racing a deactivation waits and is refused (`TestAC05ASignInWaitsForADeactivationAndIsRefused`); every deactivation request ends the person's sessions, with no audit event on a no-op (`TestAC05DeactivatingAnInactivePersonStillEndsTheirSessions`). Ride-alongs: lists read rows before the tree; reactivation checks cover only on a change (`TestAC06ReactivatingAnActivePersonIsANoOp`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-033 --check` PASS. QA's tests unchanged.
- **Plan deviations:** `run()` looks the session up again when a permitted route's caller has no grants, answering 401 `no_session` if a deactivation ended it in between (was an intermittent 403 in `TestAC05QAConcurrentDeactivationsKeepAnOrgAdmin`, 4 in 160 runs before, 0 after).

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (15 packages, 0 skipped); new tests `-count=3` exit 0; coverage `--ticket VEIN-033 --check` PASS.
- **Tests added:** commit `e57d930`, `internal/httpapi/vein033_acceptance_test.go`: `TestAC05QAPeopleAreListedWithinTheCallersScope`, `TestAC06QARoleAssignmentsAreListedWithinTheCallersScope`, `TestAC05QASecondaryMembershipsAreAddedAndRemoved`, `TestAC05QADeactivatingEndsSessionsAndReactivatingRestoresSignIn`, `TestAC05QATheLastOrgAdminCannotBeDeactivated`, `TestAC05QAConcurrentDeactivationsKeepAnOrgAdmin`, `TestAC06QADeactivatingAndReactivatingNeedCover`, `TestAC58QAPeopleManagementStaysInItsOrganisation`.

| AC | Tests | Result |
|---|---|---|
| AC-05 | people listed, secondary units, deactivate and reactivate, last Org Admin (also concurrent) | pass |
| AC-06 | assignments and people listed per unit, membership permissions per unit, cover check both ways | pass |

- **Line coverage:** httpapi 89.7%, people 91.5%, auth 84.3%, rbac 79.2%; others unchanged.
- **Notes:** `GET /people` lists people by home unit only; deactivating an inactive person answers 200 and records nothing; a losing concurrent deactivation answers 409 or 401.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `auth/store.go:372`, `httpapi/people.go:280-289`: a sign-in racing a deactivation can insert a session after `EndSessions`, and a later reactivation revives it. Sign-in (password and code) locks the person row too (`FOR SHARE OF p`) so it waits for a deactivation and re-reads `active`; a deactivation request ends the person's sessions even when the state did not change (still no audit event). (review)
- **Non-blocking** (ride along): list handlers read the rows before loading the tree, so a unit created in between cannot turn the list into a 500 (`people.go:164-176`, `roles.go:265-275`); the reactivation cover check runs only when the state changed, so a no-op answers 200 as the contract says (`people.go:258-278`). Left: both lists read the whole organisation and filter in Go, with no limit (scope in SQL or pagination later, pilot sizes are small); membership changes are audited under the home unit only (as the plan says and QA's tests assert).

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` on auth, httpapi and people ok, coverage `--ticket VEIN-033 --check` PASS (AC-05, AC-06 pass).
- **Blocking:** none.
- **Non-blocking** (left): both lists read the whole organisation and filter in Go, with no limit; membership changes are audited under the home unit only.


---
id: VEIN-020
title: Store roles and check permissions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 8)
acs: [AC-06, AC-58]
deferred: [AC-06, AC-58]
depends_on: [VEIN-019]
status: done
---

# VEIN-020 — Store roles and check permissions

## Goal

Built-in and custom roles, assignments at units covering their subtrees, and grants a server can check.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | The permission catalogue and five built-in roles; custom roles; an assignment at a unit covers its subtree; `CheckGrantable` stops escalation; the last active Org Admin at the root cannot be removed | Plan 3 (admin screens) |
| AC-58 | `roles` and `role_assignments` are tenant tables; another organisation's roles and assignments read as missing | VEIN-023 |

## Design notes

- Catalogue and built-in roles are Go constants in `internal/rbac`; `0009_rbac.sql` stores custom roles and assignments.
- `Unassign` locks Org Admin rows in ID order so concurrent removals cannot deadlock or remove the last one.
- Full steps and verified code: the plan, Task 8.

## Implementation

### Round 1

- **Commits:** `915a625` feat(rbac): permission catalogue, built-in and custom roles, assignments and grants (prefixed `VEIN-020`)
- **Files:** `internal/rbac/rbac.go`, `store.go`, `rbac_test.go`, `store_test.go` (new); `internal/db/migrations/0009_rbac.sql` (new, matches the plan's pin), `internal/db/migration_pins_test.go`
- **Checks:** red step failed as the plan expects; `go test -race -count=3 ./internal/rbac/` exit 0 (the concurrent last-two-Org-Admins case three times); the tenant guard accepts `roles`, `role_permissions` and `role_assignments` with no list entry; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (12 packages); coverage script `--ticket VEIN-020 --check` PASS.
- **Plan deviations:** none; the plan's code fitted the current APIs as written.
- **Not done:** none; the HTTP call to `CheckGrantable` and role audit events are VEIN-023's, the admin screens Plan 3's.

### Round 2

- **Commits:** `a431011` fix: lock Org Admin holders with their assignments, export CheckNotLastOrgAdmin, count only active targets, At returns non-unknown-unit errors (prefixed `VEIN-020`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `-race -count=5 ./internal/rbac/` exit 0.
- **Feedback addressed:** `Unassign` locks every Org Admin holder's `persons` row in ID order, then every Org Admin assignment in ID order; the exported `CheckNotLastOrgAdmin(ctx, tx, personID)` locks the target's `persons` row, then the same assignments, so a deactivation can call it before or after its `UPDATE` without deadlock (four interleavings tested in `TestAC06CheckNotLastOrgAdmin`); only an active target at the root is refused (`TestAC06RemovingAnInactiveOrgAdminsAssignmentIsAllowed`, `TestAC06AnOrgAdminAssignmentBelowTheRootCanGoWhileItsHolderIsTheLastAtTheRoot`); `At` skips only `org.ErrUnknownUnit`; `Assign` refuses an inactive person (`ErrInactivePerson`); `GrantsOf`'s comment covers a malformed ID. QA's tests unchanged.
- **Plan deviation:** two lock statements instead of one `FOR UPDATE OF ra, p`, which could deadlock against a deactivation that updates `persons` first.

## QA

### Round 1 — PASS

- **Commands:** the 0009 case list on a freshly migrated `vein_test` (one transaction, ROLLBACK) 168 pass, 0 fail; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (12 packages, 0 skipped); `-race -count=5 ./internal/rbac/` exit 0; coverage script `--ticket VEIN-020 --check` PASS (AC-06 partial, 244 tests; AC-58 pass, 943 tests).
- **Tests added:** commit `9434db7`: `TestAC06AC58Migration0009Cases` (runs `internal/db/testdata/migration0009_cases.sql`, one subtest per case); `TestAC06CatalogueAndBuiltinRolesAreExact`, `TestAC06CheckGrantableUsesOnlyWhatIsHeldAtTheUnit` (`rbac_qa_acceptance_test.go`); `TestAC06CustomRolesThroughTheStore`, `TestAC06AlwaysAnActiveOrgAdminAtTheRoot` (two removals at once on separate connections, both orders, a rollback, 10 racing rounds, three admins), `TestAC58RolesAndAssignmentsOfAnotherOrganisation` (`store_qa_acceptance_test.go`).
- **SQL case groups (0009):** defaults and structure 18, roles 20, role_permissions 19, assignment checks 16, uniqueness 9, composite foreign keys 10, row-level security 26, privileges 30, deletes and cascades 20: all pass. An unscoped insert is refused by row-level security (42501) before NOT NULL.

| AC | Tests | Result |
|---|---|---|
| AC-06 | built-in roles and catalogue, custom roles, subtree coverage, no escalation, always an active Org Admin at the root (tests above and the developer's) | pass |
| AC-58 | `TestAC58RolesStayInsideTheOrganisation/*`, `TestAC58RolesAndAssignmentsOfAnotherOrganisation/AC-58/*`, 0009 groups 1, 6, 7, 8 | pass |

- **Line coverage:** rbac 85.1%, db 90.5%, audit 82.4%, auth 84.8%, org 95.8%, people 95.4%, track 95.2%, testdb 74.5%, eligibility 96.1%, names, httpapi, cmd/vein-api 100%.
- **Note:** `Unassign` reads other admins' `persons.active` without locking those rows (Feedback 1).

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `store.go:264-295`: the last-Org-Admin guard locks only the Org Admin assignments, not the holders' `persons` rows, so deactivating admin B while removing admin A's assignment can leave no active Org Admin at the root. Lock the holders' `persons` rows with the assignments, in ID order, and export one guard (for example `rbac.CheckNotLastOrgAdmin`) that deactivation (AC-05, Plan 3) must call under the same locks. (review; QA)
  2. `store.go:277-294`: the guard refuses to remove an inactive person's Org Admin assignment when no active admin remains, although that person was never counted; refuse only when the target is active. (review)
  3. `rbac.go:138-142`: `At` treats every `tree.Contains` error as "covers nothing"; skip only `org.ErrUnknownUnit` and return any other error. (review)
- **Non-blocking:** ride along: `Assign` refuses an inactive person (`store.go:199-214`), and `GrantsOf`'s comment names the malformed-ID case. Carried to VEIN-023: removing an assignment needs the same escalation check as assigning (`CheckGrantable` with the role's permissions at the assignment's unit). Left: `Unassign` locks Org Admin rows even for other roles; the duplicated role-reference switch.

### Round 2 — 2026-10-08

- **Blocking:** none. Focused check by the orchestrator: `gofmt`, `go vet`, `go test -race -count=3 ./internal/rbac/` and the coverage script's full run (`--ticket VEIN-020 --check`, PASS: AC-58 pass, AC-06 partial as planned) all clean.
- **Carried to Plan 3 (AC-05 deactivation):** deactivating a person calls `rbac.CheckNotLastOrgAdmin` in the same transaction.

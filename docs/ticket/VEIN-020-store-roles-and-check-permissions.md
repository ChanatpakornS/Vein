---
id: VEIN-020
title: Store roles and check permissions
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 8)
acs: [AC-06, AC-58]
deferred: [AC-06, AC-58]
depends_on: [VEIN-019]
status: qa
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

## QA

Pending.

## Feedback

None yet.

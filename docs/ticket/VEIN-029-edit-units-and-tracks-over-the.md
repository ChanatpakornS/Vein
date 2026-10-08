---
id: VEIN-029
title: Edit units and tracks over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 2)
acs: [AC-01, AC-02, AC-03, AC-06]
deferred: [AC-01, AC-02, AC-03, AC-06]
depends_on: [VEIN-028]
status: qa
---

# VEIN-029 — Edit units and tracks over the API

## Goal

The API serves `GET`/`POST /units`, `PATCH /units/{id}` (name, parent, boundary) and `GET`/`POST /tracks`, each checked at its scope and audited.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | Units are added, renamed and moved over the API without cycles or a moved root | VEIN-037 (screens) |
| AC-02 | Unit boundaries are set over the API | VEIN-037 |
| AC-03 | Tracks with ordered ranks are created over the API | VEIN-037 |
| AC-06 | Structure writes need `org.manage` at the parent, the unit or the new parent | VEIN-039 |

## Design notes

- New `httpapi/structure.go` and `org.Tree.Units` (depth first). Reads open to any member; writes need `org.manage` at the parent, the unit or the new parent.
- New error codes: unit_name_taken, root_boundary, move_root, move_cycle, no_ranks, track_name_taken, rank_name_repeated. The generic access test sends a body for `PATCH`.
- Full steps and verified code: the plan, Task 2.

## Implementation

### Round 1

- **Commits:** `135529b` VEIN-029 feat: edit units and tracks over the API
- **Files:** `internal/org/tree.go` (`Tree.Units`), `tree_units_test.go`; `internal/httpapi/structure.go` (new), `routes.go` (5 routes), `errors.go` (7 codes), `openapi.json`, `admin_fixture_test.go`, `structure_test.go`, `roles_test.go`, `vein023_acceptance_test.go` (QA's, see below); `src/web/src/api/schema.ts` regenerated
- **Checks:** red step failed to build as expected; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` exit 0; coverage `--ticket VEIN-029 --check` PASS (AC-01, AC-02, AC-03, AC-06).
- **Plan deviations:** none in code. QA's `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403` fails on a permitted route without a target, so cases for `POST /units`, `PATCH /units/{id}`, `POST /tracks` were added, as the plan gives them; no assertion changed.
- **Not done:** a PATCH that renames and moves at once checks the name under the old parent first.

## QA

Pending.

## Feedback

None yet.

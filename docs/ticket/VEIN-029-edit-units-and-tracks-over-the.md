---
id: VEIN-029
title: Edit units and tracks over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 2)
acs: [AC-01, AC-02, AC-03, AC-06]
deferred: [AC-01, AC-02, AC-03, AC-06]
depends_on: [VEIN-028]
status: done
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

### Round 2

- **Commits:** `81855a6` VEIN-029 fix: lock before authorising structure writes, one-step unit update, old-parent check
- **Files:** `internal/org/units.go` (`LockOrg` exported, `UnitChange`, `UpdateUnit`), `units_update_test.go` (new); `internal/httpapi/structure.go`, `structure_test.go`, `openapi.json`; `src/web/src/api/schema.ts` regenerated
- **Fixes:** (1) `createUnit` and `updateUnit` take the organisation lock and drop the cached tree before reading and authorising (`TestAC06AStructureWriteIsAuthorisedAgainstTheTreeItWaitedFor`, three cases with a concurrent move). (2) one `UPDATE` through `org.UpdateUnit`, `CheckMove` kept (`TestAC01ARenameAndMoveNeedTheNameFreeOnlyUnderTheNewParent`). (3) a move also needs `org.manage` at the old parent (`TestAC06AMoveNeedsOrgManageAtTheOldParent`).
- **Ride-alongs:** a no-op PATCH writes no event; `null` fields and an empty `parentId` answer 400 (also on `POST /units`); 404 listed on `POST /tracks`.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` (77) exit 0; coverage `--ticket VEIN-029 --check` PASS. QA's tests unchanged.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0, 0 skipped; coverage `--ticket VEIN-029 --check` PASS (pass 4).
- **Tests added:** commit `c0a66aa`, `internal/httpapi/vein029_acceptance_test.go` over real HTTP: `TestAC01UnitTreeOverHTTP`, `TestAC02TradingBoundaryOverHTTP`, `TestAC03TracksAndRanksOverHTTP`, `TestAC06StructureWritesNeedOrgManageAtTheirScope`, `TestAC06AnotherOrganisationsStructureIsNotFound`, `TestAC01StructureChangesAreAuditedFlat`, `TestAC01StructureResponsesMatchTheContract` (75 subtests).

| AC | Tests | Result |
|---|---|---|
| AC-01 | developer's tree tests; `TestAC01UnitTreeOverHTTP/AC-01/*` (add deep, rename, move with subtree, root and cycle refusals, whole-PATCH rollback, sibling names), audit and contract tests | pass |
| AC-02 | `TestAC02AnOrgAdminMarksTradingBoundaries`; `TestAC02TradingBoundaryOverHTTP/AC-02/*` (nearest boundary wins, moves with its unit, root stays a boundary) | pass |
| AC-03 | `TestAC03AnOrgAdminDefinesATrackWithOrderedRanks`; `TestAC03TracksAndRanksOverHTTP/AC-03/*` (order kept, refusals) | pass |
| AC-06 | `TestAC06OrgManageAppliesToItsSubtree`; `TestAC06StructureWritesNeedOrgManageAtTheirScope/AC-06/*`; `TestAC06AnotherOrganisationsStructureIsNotFound/AC-06/*` | pass |

- **Line coverage:** cmd/vein-api 97.6%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 90.1%, line 80.8%, names 100.0%, org 96.0%, people 95.6%, rbac 83.5%, testdb 73.9%, track 95.2%.
- **Notes:** rename-plus-move to a name taken under the old parent but free under the new one answers 409 (reproduced); a no-op PATCH writes an event; `unit.created` scopes to the new unit.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `structure.go:78-89`: the tree used to authorise and the `before` snapshot are read before the organisation lock, so a concurrent move by another admin can take the unit or the new parent out of the caller's scope between the check and the write. Take the organisation lock first (export it from `org`), drop the cached tree, then read the unit and authorise. (review)
  2. `structure.go:90-99`: rename then move are two statements, so a valid rename-plus-move whose new name is taken only under the old parent answers 409. Do both in one `UPDATE` (e.g. `org.UpdateUnit`) so the unique constraint sees only the final state; keep `CheckMove`. (review; QA)
  3. `structure.go:82-89`: a move is authorised at the unit and the new parent, not the old parent, so a holder of `org.manage` at a ward and elsewhere can take the ward out of a department they do not manage. Authorise the old parent too when the parent changes (skip for the root, which `MoveUnit` refuses). (review)
- **Non-blocking** (ride along): skip the audit event for a PATCH that changes nothing (review; QA); refuse a present `null` in PATCH fields with 400 and say so in the `UnitChange` schema (review); an empty `parentId` answers 400 before any lookup (review); list 404 on `POST /tracks` in the contract (review). Left: which unit an event is scoped to on a move or create, until the audit viewer (Plan 9) decides how scope is read.

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` for `httpapi` and `org` ok, `pnpm check:api` exit 0, coverage `--ticket VEIN-029 --check` PASS.
- **Blocking:** none. All three round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): event scope on a move or create, for Plan 9.

---
id: VEIN-030
title: Define shift types
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 3)
acs: [AC-04]
deferred: [AC-04]
depends_on: [VEIN-029]
status: qa
---

# VEIN-030 — Define shift types

## Goal

Shift types (code, label, start, length, colour, track, optional unit) are stored, listed and changed over the API, and `Match` resolves a code at a unit.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-04 | Shift types are defined over the API and a code resolves at a unit | VEIN-037 (screens); Plan 4 roster import calls `Match` |

## Design notes

- Migration 0012 adds `shift_types` with minute-based times (a type may cross midnight); codes unique `NULLS NOT DISTINCT` per track and unit.
- New package `internal/shifttype`; routes GET, POST and PUT `/shift-types`; an organisation-wide type is authorised at the root; no delete.
- Full steps and verified code: the plan, Task 3.

## Implementation

### Round 1

- **Commits:** `e558e07` VEIN-030 feat: define shift types
- **Files:** `internal/db/migrations/0012_shift_types.sql` (new), `migration_pins_test.go` (pin `573f0b5d…10e3`); `internal/shifttype/shifttype.go`, `shifttype_test.go` (new); `internal/httpapi/shifttypes.go`, `shifttypes_test.go`, `admin_qa_helpers_test.go` (new), `routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go` (QA's, targets for the new permitted routes); `src/web/src/api/schema.ts` regenerated
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (14 packages); `pnpm check:api`, `typecheck`, `test` (77) exit 0; coverage `--ticket VEIN-030 --check` PASS (AC-04, 22 tests).
- **Plan deviations:** create and update take the organisation lock before authorising (`TestAC06AShiftTypeWriteIsAuthorisedAgainstTheTreeItWaitedFor`, fails without the lock); no guard list change; diffs placed by content.
- **Not done:** screens (VEIN-037); `Match` is called by Plan 4's roster import.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-030
title: Define shift types
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 3)
acs: [AC-04]
deferred: [AC-04]
depends_on: [VEIN-029]
status: done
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

### Round 2

- **Commits:** `768c717` VEIN-030 fix: no event for an unchanged shift type, clean Match inputs and refuse an unknown unit
- **Files:** `internal/shifttype/shifttype.go`, `shifttype_test.go`, `writeerror_internal_test.go` (new); `internal/httpapi/shifttypes.go`, `shifttypes_test.go`, `openapi.json`, `vein030_acceptance_test.go` (QA's, `Match` call site only); `src/web/src/api/schema.ts` regenerated
- **Fixes:** (1) a PUT that changes nothing answers 200 and records nothing (`TestAC04AShiftTypeChangeThatChangesNothingRecordsNoEvent`). (2) `Match(tree, types, code, trackID, unitID) (Type, bool, error)` cleans the code, lowercases the IDs, and errors on an unknown unit or an uncleanable code (`TestAC04MatchCleansItsInputsAndRefusesAnUnknownUnit`); Plan 4's import must skip empty cells before calling it.
- **Ride-alongs:** `writeError` maps the table's code, length, start and colour checks (`TestAC04WriteErrorMapsTheTablesChecks`); the `updateShiftType` summary says omitting `unitId` makes the type organisation-wide.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` exit 0; coverage `--ticket VEIN-030 --check` PASS (AC-04, 210 tests). QA's `Match` call site takes the extra error; no assertion changed.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (14 packages, 0 skipped); coverage `--ticket VEIN-030 --check --list-tests` PASS (AC-04, 197 tests).
- **Tests added:** commit `d2c140f`: `internal/db/migration0012_qa_acceptance_test.go` with `testdata/migration0012_cases.sql` (`TestAC04AC58Migration0012Cases`, all 51 cases); `internal/httpapi/vein030_acceptance_test.go` over real HTTP (`TestAC04ShiftTypesOverHTTP`, `TestAC04MatchResolvesACodeAtAUnitFromTheAPIsTypes`, `TestAC06ShiftTypeWritesNeedOrgManageWhereTheyApply`, `TestAC58AnotherOrganisationsShiftTypesAreNotFoundOverHTTP`, `TestAC04ShiftTypeChangesAreAuditedFlat`, `TestAC04ShiftTypeResponsesMatchTheContract`).

| AC | Tests | Result |
|---|---|---|
| AC-04 | migration cases; create, list, change (organisation-wide and unit, midnight crossing, colour and code rules, 34 refusals); `Match` nearest unit, then root, then organisation-wide, per track; flat audit; contract | pass (screens VEIN-037, roster Plan 4) |
| AC-06 | `TestAC06ShiftTypeWritesNeedOrgManageWhereTheyApply/AC-06/*` (15 refusals, moves within scope allowed) | pass |
| AC-58 | migration RLS cases; another organisation's type, track and unit read 404 | pass |

- **Line coverage:** shifttype 86.0%, httpapi 89.8%, db 90.5%, org 95.2%, track 95.2%, people 95.6%, cmd/vein-api 97.6%, audit 82.4%, auth 84.8%, rbac 83.5%, line 80.8%, eligibility 96.1%, names 100%, testdb 74.5%.
- **Notes:** an organisation-wide type's event has no scope unit and a moved type's event scopes only to its new unit; a malformed `trackId` answers 404; the database accepts `a b` as a code (Go refuses it).

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `shifttypes.go:104`: a PUT that changes nothing writes `shift_type.updated` with identical before and after, against the rule `updateUnit` follows. Skip the event when nothing changed; still answer 200. (review)
  2. `shifttype.go:232-255` `Match`: inputs are not cleaned (a roster cell with a trailing space or zero-width character, or upper-case IDs, matches nothing), and an unknown unit is swallowed, leaving only organisation-wide types. Clean the code with `CleanCode`, lowercase both IDs, and return an error for an unknown unit (`(Type, bool, error)`), before Plan 4 depends on it. (review)
- **Non-blocking** (ride along): map `shift_types_colour_format`, `_start_check`, `_length_check`, `_code_check` in `writeError` to their `ErrInvalid*` (review); say in the `updateShiftType` summary that omitting `unitId` makes the type organisation-wide (review). Left: event scope on a moved or organisation-wide type, for Plan 9 with VEIN-029's (review; QA); the order of 404/403 vs 422 checks (review).

### Round 2 — 2026-10-08

- **Checked by the orchestrator:** `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` for `httpapi` and `shifttype` ok, coverage `--ticket VEIN-030 --check` PASS.
- **Blocking:** none. Both round 1 items fixed, with the ride-alongs.
- **Non-blocking** (left): event scope of a moved or organisation-wide type (Plan 9); the order of 404/403 and 422 checks.

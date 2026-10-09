---
id: VEIN-035
title: Track the setup checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 8)
acs: [AC-07]
deferred: [AC-07]
depends_on: [VEIN-034]
status: done
---

# VEIN-035 — Track the setup checklist

## Goal

`GET /setup` and `PUT /setup/steps/{step}` record the seven steps, done or reopened, with audit events.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | The seven setup steps are recorded done or reopened, and audited | VEIN-036, VEIN-040, VEIN-041 |

## Design notes

- Migration 0014 adds `setup_steps`, one row per done step; reopening deletes it; marking again keeps the first time; an unknown step answers 404; needs `org.manage` at the root.
- Full steps and verified code: the plan, Task 8.

## Implementation

### Round 1

- **Commits:** `816e763` VEIN-035 feat: track the setup checklist
- **Migration:** `0014_setup_steps.sql`, pin `90633fb3…cb21` (matches the plan).
- **Files:** `db/migrations/0014_setup_steps.sql`, `org/setup.go`, `setup_test.go`, `httpapi/setup.go`, `setup_test.go` (new); `db/migration_pins_test.go`, `httpapi/routes.go` (`GET /setup`, `PUT /setup/steps/{step}`), `openapi.json`, `vein023_acceptance_test.go` (AC-58 targets); `src/web/src/api/schema.ts`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` pass; coverage `--ticket VEIN-035 --check` PASS (AC-07).
- **Plan deviations:** none; `MarkStep` decides a change from the rows one statement affects, so it needs no lock.
- **Not done:** the checklist screen and the rest of AC-07 are VEIN-036, VEIN-040 and VEIN-041.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (15 packages, 0 skipped); new API tests 5 runs and the concurrency test 25 runs pass; coverage `--ticket VEIN-035 --check` PASS (AC-07 153 tests).
- **Tests added:** commit `b2608b1`: `internal/db/testdata/migration0014_cases.sql`, `migration0014_qa_acceptance_test.go` (`TestAC07AC58Migration0014Cases`, the sql-tester's 23 cases); `internal/httpapi/vein035_acceptance_test.go`: `TestAC07WhoMayReadAndMarkTheChecklist`, `TestAC07MarkingRemarkingAndReopeningSteps`, `TestAC07UnknownStepsAndBadBodiesAreRefused`, `TestAC58TheChecklistIsTheOrganisationsOwn`, `TestAC07ConcurrentMarksRecordAtMostOneEvent`.

| AC | Tests | Result |
|---|---|---|
| AC-07 | migration cases; who may read and mark; mark, re-mark and reopen with audit; unknown steps and bad bodies; concurrent marks record one event | pass |
| AC-58 | migration RLS and privilege cases; the checklist per organisation | pass |

- **Line coverage:** httpapi 88.8%, org 94.0%; others unchanged.
- **Notes:** the coverage script's "AC-841" warning comes from `TestAC09TheRedirectURIUsesTheNormalisedHost` (`line_test.go:243`), whose subtest names carry a random upper-case hex host that can contain `AC` and three digits; a body without `done` answers 400 before authorisation, as `createUnit` does.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:** none.
- **Non-blocking** (left): authorise before validating the body in `markSetupStep` (`setup.go:57-63`, same pattern as `createUnit`); a reopen event could carry `Before`/`After` `done` values (`setup.go:74-75`); rename the shadowed `at` in `org/setup.go:34,44`; completion is a manual flag only, so any later automatic marking should go through `MarkStep`; name `TestAC09TheRedirectURIUsesTheNormalisedHost`'s subtests without the random host, so the coverage script stops reading a stray AC number.

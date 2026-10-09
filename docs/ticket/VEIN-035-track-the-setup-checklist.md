---
id: VEIN-035
title: Track the setup checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 8)
acs: [AC-07]
deferred: [AC-07]
depends_on: [VEIN-034]
status: qa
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

Pending.

## Feedback

None yet.

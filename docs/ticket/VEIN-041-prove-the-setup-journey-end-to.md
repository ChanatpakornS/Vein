---
id: VEIN-041
title: Prove the setup journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 14)
acs: [AC-07]
deferred: []
depends_on: [VEIN-040]
status: qa
---

# VEIN-041 — Prove the setup journey end to end

## Goal

A Go test drives `create-org`, sign-in with a lower-case staff ID, all seven steps including two Excel imports, and reopening a step, through the real server and database; the READMEs say where setup starts.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Finished: an Org Admin completes the setup checklist end to end (AC-01–08) | Plan 7 (editing rules behind the rules step) |

## Design notes

- `cmd/vein-api/setup_journey_test.go`, `TestAC07AnOrgAdminCompletesTheSetupChecklist`; any failure there is a fault in VEIN-028 to VEIN-040.
- Full steps and verified code: the plan, Task 14.

## Implementation

### Round 1

- **Commits:** `73767c6` VEIN-041 test: an Org Admin completes the setup checklist end to end; docs
- **Files:** `src/server/cmd/vein-api/setup_journey_test.go` (new, `TestAC07AnOrgAdminCompletesTheSetupChecklist`); `src/server/README.md`, `src/web/README.md`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (291), `build` pass; coverage `--ticket VEIN-041 --check` PASS (AC-07). The test was shown to fail on a wrong expected count.
- **Plan deviations:** none.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

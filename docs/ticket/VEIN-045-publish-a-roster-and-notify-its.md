---
id: VEIN-045
title: Publish a roster and notify its members
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 4)
acs: [AC-14]
deferred: [AC-14]
depends_on: [VEIN-044]
status: qa
---

# VEIN-045 — Publish a roster and notify its members

## Goal

A Roster Manager publishes a Draft at the revision they last saw, and every member of the unit gets an in-app notice they can mark read.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-14 | Publishing and in-app notices (in part) | VEIN-051; LINE delivery → Plan 9 |

## Design notes

- Migration 0016 adds `notifications` with its pin.
- `roster.Publish`; an old revision answers 409 `roster_changed`.
- New `internal/notice`; routes POST `/rosters/{id}/publish {revision}`, GET `/notifications`, POST `/notifications/read {ids}` (at most 50).
- Only publishing creates notices (open question 4).
- Full steps and verified code: the plan, Task 4.

## Implementation

### Round 1

- **Commits:** `c8b5671` VEIN-045 feat: publish a roster and notify its members
- **Files:** `internal/db/migrations/0016_notifications.sql`, `internal/notice/notice.go`, `notice_test.go`, `internal/httpapi/notices.go`, `publish_test.go` (new); `internal/db/migration_pins_test.go`, `internal/roster/store.go`, `store_test.go`, `internal/httpapi/rosters.go`, `routes.go`, `openapi.json`, `admin_qa_helpers_test.go`, `vein023_acceptance_test.go`; `web/src/api/schema.ts` (regenerated)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (19 packages); `pnpm gen:api`, `check:api`, `typecheck`, `test` (291) exit 0; coverage `--ticket VEIN-045 --check` PASS (AC-14 51). Pin 0016 `09e37d57…5883c8d`, as the plan.
- **Plan deviations:** an old revision answers 409 `roster_stale` (`roster.ErrStaleRoster`), not a second code `roster_changed`; Task 5's import should reuse it too. `publishRoster` calls `authorizeAnywhere` before `lockTree` (`TestAC14APublishWithoutRosterManageAnywhereTakesNoLock`). A malformed id in `POST /notifications/read` answers 400; others' notice ids are passed over (204). The notice fixture uses next month, not "2026-11". Extra tests: upper-case ids, a stale publish changes nothing, a sibling unit's manager cannot publish, a malformed roster id answers 404, another organisation's members get no notices, `List` caps at 50 and counts every unread.
- **Not done:** notices of one transaction share `created_at = now()` and order by id; Plan 9 may want `clock_timestamp()`.

## QA

Pending.

## Feedback

None yet.

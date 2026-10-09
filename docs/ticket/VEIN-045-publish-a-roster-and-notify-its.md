---
id: VEIN-045
title: Publish a roster and notify its members
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 4)
acs: [AC-14]
deferred: [AC-14]
depends_on: [VEIN-044]
status: done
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

### Round 2

- **Commits:** `fd7f584` VEIN-045 fix: answer 400 when publish revision or read ids is absent; honour Publish's flag; times in the organisation's zone (the developer held the commit while QA's `{}` row still expected 409; committed by the orchestrator after QA's `63aaee6`)
- **Files:** `internal/httpapi/rosters.go`, `notices.go`, `publish_test.go`
- **Fixes:** `publishBody.Revision` is `*int`; absent or null answers 400 before authorization or the lock; `readNotices` answers 400 when `ids` is absent or null, `ids: []` stays 204 (`TestAC14APublishOrReadWithoutItsFieldIsABadRequest`).
- **Ride-alongs:** `publishRoster` honours `Publish`'s flag; `publishedAt` and notice `createdAt` in the organisation's zone (`TestAC57PublishedAtAndNoticeTimesAreInTheOrganisationsTimeZone`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 1 only on QA's `{}` row before `63aaee6`; after it, `./internal/httpapi/ ./internal/notice/ ./internal/roster/` ok.
- **Plan deviations:** a caller without `roster.manage` who sends `{}` gets 400, not 403.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (19 packages, 0 skipped); coverage `--ticket VEIN-045 --check` PASS (AC-14 168).
- **Tests added:** commit `f6b33a0`: `internal/db/migration0016_qa_acceptance_test.go` with `testdata/migration0016_cases.sql` (sql-tester cases 1–42, 72 results); `internal/httpapi/vein045_acceptance_test.go` over real HTTP (`TestAC14WhoMayPublishARosterOverHTTP`, `TestAC14APublishAtAnotherRevisionIsRefusedOverHTTP`, `TestAC14APublishWaitingOnAnEditIsRefusedOnceTheEditCommits`, `TestAC14TwoPublishesAtOnceNotifyEachMemberOnce`, `TestAC14RepublishingOrEditingAPublishedRosterTellsNoOne`, `TestAC14OnlyTheUnitsActiveDirectMembersAreNotified`, `TestAC14EachPersonReadsAndMarksOnlyTheirOwnNotices`, `TestAC14NoticesAreBoundedAt50OverHTTP`, `TestAC14APublishIsAuditedOnceOverHTTP`).

| AC | Tests | Result |
|---|---|---|
| AC-14 (publishing) | who may publish, stale revision, a publish waiting on an edit, two publishes at once, republishing, the audit | pass |
| AC-14 (in-app notices) | only the unit's active direct members, each reads and marks only their own, the 50 bound | pass |
| AC-14 / AC-58 | `TestAC14AC58Migration0016Cases/*` | pass |

- **Line coverage:** notice 74.3%, httpapi 87.4%, roster 87.6%.
- **Notes:** with more than 50 notices, older unread ones cannot be listed or marked; a person with notices cannot be deleted (no cascade); republishing with any revision answers 200 notified 0; INFO cases: unknown organisation refused by `notifications_org_id_fkey`, duplicate (person, kind, roster) accepted, organisation delete refused first by `units_org_id_fkey`.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `rosters.go:472` `publishBody`, `notices.go:63`: a body without `revision` decodes as 0 and answers 409 `roster_stale`, and one without `ids` answers 204, though `openapi.json` marks both required; answer 400 `bad_request` when the field is absent (`ids: []` stays 204). QA updates its `{}` row in `TestAC14APublishAtAnotherRevisionIsRefusedOverHTTP` to expect 400. (review)
- **Non-blocking** (ride along): `publishRoster` honours `Publish`'s `published` flag (`rosters.go:514`); `publishedAt` and notice `createdAt` in the organisation's zone, as `getRoster` (AC-57). Left: `notifications_person` index `id` ASC vs the list's `id DESC`; no `ON DELETE CASCADE` on `notifications_person_fk` (as shifts and audit keep their rows); no unique (person, kind, roster) for published notices (the status flip under the lock prevents repeats); older unread notices beyond 50 (VEIN-051's notice list); 403 vs 404 across units.

### Round 2 — 2026-10-09

- **Checked by the orchestrator:** QA moved its `{}` row to 400 (`63aaee6`); `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./internal/httpapi/ ./internal/notice/ ./internal/roster/` ok, coverage `--ticket VEIN-045 --check` PASS.
- **Blocking:** none. The round 1 item is fixed, with the ride-alongs.
- **Non-blocking** (left): as round 1's left list.

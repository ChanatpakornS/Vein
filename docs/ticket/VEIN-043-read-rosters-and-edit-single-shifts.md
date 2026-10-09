---
id: VEIN-043
title: Read rosters and edit single shifts over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 2)
acs: [AC-13, AC-14, AC-15, AC-57]
deferred: [AC-13, AC-14, AC-15, AC-57]
depends_on: [VEIN-042]
status: qa
---

# VEIN-043 — Read rosters and edit single shifts over the API

## Goal

Members read a unit's roster for a month; a Roster Manager adds, changes and removes single shifts, checked by the same rules the import uses.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Single-shift edits checked like the import (in part) | VEIN-050 |
| AC-14 | Drafts visible to Roster Managers only (in part) | VEIN-051 |
| AC-15 | Shift rank on edits (in part) | VEIN-049 |
| AC-57 | The organisation's `timeZone` in responses (in part) | VEIN-048 |

## Design notes

- Routes: GET roster (member), POST shifts, PUT and DELETE `/shifts/{id}`; a 403 case per permitted route.
- `people.Members`; `GET /org` gains `timeZone`.
- `changeShift` and `removeShift` marked where Plan 8 cancels a listing (AC-17 → Plan 8).
- Audit per change, none for a no-op.
- Full steps and verified code: the plan, Task 2.

## Implementation

### Round 1

- **Commits:** `3c96c50` VEIN-043 feat: read rosters and edit single shifts over the API
- **Files:** `internal/httpapi/rosters.go`, `rosters_test.go`, `roster_fixture_test.go` (new); `internal/httpapi/errors.go`, `routes.go`, `openapi.json`, `admin_qa_helpers_test.go`, `vein023_acceptance_test.go`; `internal/people/manage.go`, `manage_test.go`; `cmd/vein-api/serve_api_test.go`; `web/src/api/schema.ts` (regenerated), `web/src/i18n/en.json`, `th.json`
- **Checks:** red step failed on compile as the plan expects; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (16 packages); `pnpm check:api`, `typecheck`, `test` (291), `format:check` exit 0; coverage `--ticket VEIN-043 --check` PASS (AC-13 187, AC-14 16, AC-15 170, AC-57 161).
- **Plan deviations:** add, change and remove call `roster.Touch(..., r.Revision)` (remove reads the roster after `lockTree`); 7 new codes with texts in both languages; the no-op check is `shiftUnchanged` (ids in any case, track compared) and records no event or revision; `isMember` compares unit ids in any case; `rbacOrg.shift` creates its type before its transaction; extra tests (a shift waits for another roster write before checking overlaps, upper-case ids, a refused change records no event, 404 on a removed shift, `month_invalid`, a `roster.view` holder elsewhere reads, offsets in times).
- **Not done:** a shift body without `holderId` or `shiftTypeId` answers 404 `not_found`, not 400, as the plan's code does.

## QA

Pending.

## Feedback

None yet.

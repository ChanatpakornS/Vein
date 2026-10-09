---
id: VEIN-056
title: Say whether LINE can be linked and list unread first
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 4)
acs: [AC-10]
deferred: []
depends_on: [VEIN-055]
status: qa
---

# VEIN-056 — Say whether LINE can be linked and list unread first

## Goal

The session carries `lineAvailable`, and notices list unread ones first, which closes VEIN-051's follow-up.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-10 | See the plan, Task 4 | Banner → VEIN-061; LINE delivery → Plan 9 |

## Design notes

- `c.lineAvailable()` uses `lineProvider` and logs errors as false. `notice.List` is ordered `read_at IS NULL DESC`. The session test fixture gains the field.
- Size S. The full steps and verified code are in the plan, Task 4.

## Implementation

### Round 1

**Commit:** `0942581` VEIN-056 feat: say whether LINE can be linked; list unread notices first

**Files:**
- `internal/httpapi/line.go`: `lineAvailable()` logs a read error and returns false
- `internal/httpapi/routes.go`: `sessionBody.LineAvailable`
- `internal/httpapi/notices.go`: doc comments
- `internal/httpapi/openapi.json`: `Session.lineAvailable` is required
- `internal/notice/notice.go`: ordered by `read_at IS NULL DESC, created_at DESC, id DESC`
- `internal/httpapi/session_line_test.go` (new)
- `internal/notice/notice_test.go`
- `src/web/src/api/schema.ts`
- `src/web/src/test/session.ts`

**Checks (developer):**
- `gofmt` and `go vet` are clean.
- `go test ./...` passes.
- The web checks pass: gen:api, check:api, typecheck, lint, format:check, and test:json with 487 tests.
- The coverage check for VEIN-056 passes, with 6 AC-10 tests.
- Listing unread first broke no existing test.

**Deviations:** none.


## QA

Pending.

## Feedback

None yet.

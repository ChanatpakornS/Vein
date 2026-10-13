---
id: VEIN-056
title: Say whether LINE can be linked and list unread first
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-5-listing-line.md (Task 4)
acs: [AC-10]
deferred: []
depends_on: [VEIN-055]
status: done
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

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test ./...` passes, with none skipped.
- **Web:** `check:api` and `typecheck` pass, and `test:json` reports 487 passed.
- **Coverage:** the check for VEIN-056 reports PASS, with 16 passing AC-10 tests.
- **New QA tests:** QA added them in `internal/httpapi/vein056_acceptance_test.go` (commit `c1a2ae4`), run over real HTTP:
  - **`TestAC10LineAvailableForEveryRoleOverHTTP`:**
    - with no channel the flag is false; with the server's channel, the hospital's or both it is true;
    - all seven role kinds get the same value, at sign-in and from `GET /session`;
    - connecting or disconnecting the hospital's channel changes it at once;
    - another hospital's channel does not count.
  - **`TestAC10EveryUnreadNoticeIsReachableInRoundsOverHTTP`:**
    - 60 old unread notices behind 50 newer read ones are all reached in two rounds of at most 50, each listed exactly once;
    - other people's and other hospitals' notices stay unread, and marking another hospital's ids marks none.
- **Failed channel read:** the case where reading the channel fails (false and logged) is proved by the developer's internal test.


## Feedback

### Round 1

There are no blocking findings, and QA passed. The non-blocking findings are recorded for the story review:

1. `line.go:182`: the log of a failed channel read omits the person, repeats `finishLineLink`'s message, and logs a cancelled context at Error. Extract a shared helper.
2. `line.go:180`: `lineAvailable` builds a LINE provider on every session read (cost unverified).
3. `notice.go:69/:92`: the list and the unread count are two queries, so the badge can be off by one until the next fetch.


---
id: VEIN-150
title: Page the role assignments
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 6)
acs: [AC-73]
deferred: []
depends_on: [VEIN-149]
status: done
---

# VEIN-150 — Page the role assignments

## Goal

The role assignments are paged on the server and the Roles screen shows them page by page, completing AC-73.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-73 | Role assignments are paged on the server and in the app (with VEIN-149, the AC in full) | — |

## Design notes

- `rbac.AssignmentPage(ctx, tx, units, after *AssignmentKey, limit)` replaces `ListAssignments`; order `(unit_id, staff_id, id)`.
- `listAssignments` passes units where the caller may manage roles and answers `{"assignments": [...], "next"}`.
- Web: `features/roles/api.ts`, `RolesScreen.tsx` with "Show more", i18n, generated `schema.ts`.
- New tests `rbac/page_test.go`, `httpapi/assignments_pages_test.go`. Full steps: the plan, Task 6.

## Implementation

### Round 1 — 2026-10-19

Commit `8f1a21f` VEIN-150 feat(roles): page the role assignments. Base `fee66d6`.

- Server: `rbac.AssignmentPage` / `AssignmentKey` replace `ListAssignments`; `GET /role-assignments` answers `{"assignments": [...], "next"}`; a cursor staff ID with a NUL byte is a 400 (`isText`, as in VEIN-149); OpenAPI.
- Web: assignments as an infinite query with "Show more" (`roles.more` en/th); `schema.ts` regenerated. VEIN-149's Roles behaviour unchanged.
- Tests: `rbac/page_test.go`, `httpapi/assignments_pages_test.go`, AC-73 additions to `RolesScreen.test.tsx`.
- QA files: `vein033_acceptance_test.go` and `Roles.qa.test.tsx` as the plan prescribes; `RolesFind.qa`, `RolesPicker.qa`, `RolesReadOn.qa` mocks wrapped as `{ assignments: [] }` (shape only, no assertion changed).
- Red first; gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (1,631) pass. Playwright not run.

### Round 2 — 2026-10-19

Commit `2c32b5d` VEIN-150 fix: disable Show more while a list reloads.

- RolesScreen.tsx and PeopleScreen.tsx: "Show more" is `disabled={…isFetching}`, as ApprovalsScreen does. New tests hold a refetch open after a remove (Roles) and a switch-off (People) and check the button is disabled and no `after=` request goes out; both fail without the fix.
- api.ts: `useAddRole` no longer reloads the assignments pages; `useUnassign` has a comment on why it does not reload people.
- rbac/store.go: `AssignmentPage` doc comment names the nil UUID.
- Checks: format:check, lint, typecheck exit 0; vitest 90 files, 1,640 pass; gofmt clean; go vet exit 0; `go test -race ./internal/rbac/...` ok.
- Still open (non-blocking): remove-with-two-pages and failed Show more tests, extra page_test ordering cases, repeated grant check, sort cost (VEIN-151).

## QA

## QA — round 2 — 2026-10-19

**Verdict: PASS.** Tests committed in 1dfd28b; round 1 tests (821d9b3) still pass.

- `go vet ./...` exit 0; `go test -race -count=1 -cover -json ./...` exit 0: 10,540 pass, 0 fail, 0 skipped.
- src/web: format:check, lint, typecheck, check:api, test:json all exit 0; Vitest 90 files, 1,643 pass. Playwright not run (no browser here).
- `ac_coverage.py --ticket VEIN-150 --check` exit 0: AC-73 99 tests pass. Check: PASS.

| AC | Tests | Result |
|---|---|---|
| AC-73 | `TestAC73QATheRoleAssignmentListOverTheAPI` (8 subtests) | pass |
| AC-73 | `RolesPaged.qa.test.tsx` (8 tests, new: Show more cannot add a stale page while the list reloads after a give, two pages loaded) | pass |
| AC-73 | `PeopleSearch.qa.test.tsx` (7 tests, new: reload of two pages after a switch-off; no next page of the last search while a new one loads) | pass |
| AC-73 | developer's "offers no Show more click while a … reloads the list" (Roles, People) and server paging tests | pass |

The two new reload tests fail at 7b90b9d (before the fix) and pass at HEAD. Blocking findings: none. Regressions: none.

## QA — round 1 — 2026-10-19

**Verdict: PASS.** Tests committed in 821d9b3.

- `go vet ./...` exit 0; `go test -race -count=1 -cover -json ./...` exit 0: 29 packages, 10,540 pass, 0 fail, 0 skipped.
- src/web: format:check, lint, typecheck, check:api, test:json all exit 0; Vitest 90 files, 1,638 pass. Playwright not run (no browser here).
- `ac_coverage.py --ticket VEIN-150 --check` exit 0: AC-73 94 tests pass. Check: PASS.

| AC | Tests | Result |
|---|---|---|
| AC-73 | `TestAC73QATheRoleAssignmentListOverTheAPI` (8 subtests: page sizes over 113 rows, ties by id, ward-level and Surgery scoping, 403/401, other organisation, bad limits and cursors → 400, changes mid-read) | pass |
| AC-73 | `RolesPaged.qa.test.tsx` (7 tests: Show more order and end, Thai label, single page, one request while loading, refetch after give and remove) | pass |
| AC-73 | developer's `TestAC73AssignmentsComeAPageAtATime`, `TestAC73TheRoleAssignmentListIsPagedOverTheAPI`, RolesScreen "AC-73 paged role assignments", VEIN-149 picker and People tests | pass |

Blocking findings: none. Regressions: none. Earlier QA files changed only to unwrap `{assignments}` / `.Assignments`; no assertion changed.

## Feedback

### Round 2 — 2026-10-19

code-improver on 2c32b5d (read only; ran nothing). The fix is correct, dropping the assignments invalidation from `useAddRole` is safe, and the new tests fail without the fix by reading.

**Blocking**
- None.

**Non-blocking**
- RolesScreen.test.tsx:368: nothing pins that creating a role no longer reloads assignments; count assignment reads in the "creates a custom role" test.
- RolesScreen.tsx:163, PeopleScreen.tsx:147: a window may remain between a mutation's response and the start of its invalidation refetch (judged non-blocking: microtasks wide and unmeasured, no user can click in it); closing it means adding the mutation's `isPending` to `disabled`.
- RolesScreen.test.tsx:621, PeopleScreen.test.tsx:677: the cursor mock returns the same row, so a stale page would not show in the DOM; the `asked` assertion carries the proof.
- RolesScreen.test.tsx:592, PeopleScreen.test.tsx:651: `release` reassigned per held request; a hanging request would time out rather than fail clearly.
- Carried from round 1: remove-with-two-pages and failed Show more tests; page_test full-order, delete-cursor-row and mixed-case cases; repeated grant check in roles.go; sort cost (VEIN-151).

Result: done in round 2. AC-73 pass.

### Round 1 — 2026-10-19

code-improver on 8f1a21f (read at HEAD; ran nothing).

**Blocking**
- RolesScreen.tsx:163 — "Show more" is disabled only on `isFetchingNextPage`. A click during the refetch after a give or remove cancels that refetch (TanStack v5 `cancelRefetch: true`) and appends a page from the stale cursor, so a removed row stays or a new one is missing. Fix: `disabled={assignments.isFetching}`, as ApprovalsScreen does, with a test for a click during a refetch.
**Resolved by QA**
- assignments_pages_test.go had no scoping test (security property). QA's 821d9b3 `TestAC73QATheRoleAssignmentListOverTheAPI` now covers a ward-level manager, the Surgery subtree, 403 without roles.manage, out-of-scope cursors and another organisation, so it is no longer blocking.

**Non-blocking**
- RolesScreen tests: no case for a remove with two pages loaded or a failed "Show more" (judged non-blocking: the error shows through ErrorMessage, and a refetch rebuilds from page one; add with the blocking fix if cheap).
- rbac/page_test.go: assert the full (unit, staff, id) order; read page 2 after deleting page 1's last row; mixed-case staff IDs.
- store.go:483: ordering is consistent with People paging; the cost of sorting every in-scope assignment is unmeasured (VEIN-151).
- api.ts:76-83: `useAddRole` invalidates the assignments pages for no benefit; drop it and the stale comment.
- api.ts:108-126: comment why `useAssign` invalidates people and `useUnassign` does not.
- roles.go:273-287: `authorizeAnywhere` then `unitsAllowing` repeats the grant check; optional, or comment that the first is only the 403 gate.
- store.go:455: doc comment should say the nil UUID also returns ErrNotFound.
- PeopleScreen.tsx:147 has the same "Show more" gap (outside this ticket; fold into round 2 since the fix is one line and same story).


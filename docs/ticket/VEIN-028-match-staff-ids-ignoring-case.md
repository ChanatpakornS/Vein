---
id: VEIN-028
title: Match staff IDs ignoring case
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 1)
acs: [AC-05]
deferred: [AC-05]
depends_on: [VEIN-027]
status: qa
---

# VEIN-028 — Match staff IDs ignoring case

## Goal

Sign-in and the import treat `n001` and `N001` as one staff ID; the stored ID keeps its original case.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | Staff IDs are unique and matched ignoring case, in Go and in the database alike | VEIN-032, VEIN-038 (import and screens) |

## Design notes

- Migration 0011 adds generated `staff_id_key = lower(staff_id COLLATE "C")`, unique per organisation, refusing existing case-duplicates first; `people.StaffIDKey` does the same in Go and `auth.lockCredentials` looks people up by it.
- Planned on the default "ignore case" while the product owner's answer is open (plan D1); reversing takes one migration and `StaffIDKey` returning its argument.
- Tests check Go and the database agree on Thai and accented IDs.
- Full steps and verified code: the plan, Task 1.

## Implementation

### Round 1

- **Commits:** `ad23cef` VEIN-028 feat: match staff IDs ignoring the case of A to Z
- **Files:** `internal/db/migrations/0011_staff_id_case.sql` (new), `migration_pins_test.go` (pin `8e074834…42c3`); `internal/people/people.go` (`StaffIDKey`, `persons_staff_id_key_unique` → `ErrDuplicateStaffID`), `staffid_test.go` (new), `schema_test.go`; `internal/auth/store.go` (`lockCredentials` by `staff_id_key`), `staffid_case_test.go` (new)
- **Checks:** red steps failed as expected; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (13 packages); coverage `--ticket VEIN-028 --check` PASS (AC-05 117 tests).
- **Plan deviations:** `TestAC09SignInIgnoresTheCaseOfTheStaffID` also signs in with a password under the other case; the case-sensitive schema case now expects 23505 `persons_staff_id_key_unique`; no guard list change needed.
- **Not done:** import and screens (VEIN-032, VEIN-038).

## QA

Pending.

## Feedback

None yet.

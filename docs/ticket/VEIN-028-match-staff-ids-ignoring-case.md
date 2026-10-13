---
id: VEIN-028
title: Match staff IDs ignoring case
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 1)
acs: [AC-05]
deferred: [AC-05]
depends_on: [VEIN-027]
status: done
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

### Round 2

- **Commits:** `498953f` VEIN-028 fix: key staff IDs bytewise, lock persons in 0011, scope sign-in lookup
- **Files:** `internal/people/people.go`, `staffid_test.go`, `people_internal_test.go`; `internal/auth/store.go`, `staffid_case_test.go`; `internal/db/migrations/0011_staff_id_case.sql`, `migration_pins_test.go` (pin `6607f5c0…5812`); plan 3 Task 1's migration text and pin
- **Fixes:** `StaffIDKey` lowers A–Z bytewise (`TestAC05StaffIDKeyKeepsBytesThatAreNotUTF8`); Go and SQL keys compared for every non-surrogate code point; `writeError` table row; `lockCredentials` filters `p.org_id = current_org_id()` (`TestAC09SignInLooksUpOnlyTheScopedOrganisation`); 0011 locks `persons` before its check (`TestAC05TheCaseMigrationLocksPersonsBeforeItsCheck`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-028 --check` PASS. QA's tests unchanged.
- **Note:** the plan's Task 1 still quotes round 1's `StaffIDKey` and `lockCredentials`; the code is authoritative.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (13 packages, 0 skipped); coverage `--ticket VEIN-028 --check --list-tests` PASS (AC-05 186 tests); the case script by hand, 54 pass.
- **Tests added:** commit `c9dc966`: `internal/db/migration0011_qa_acceptance_test.go` with `testdata/migration0011_cases.sql` (`TestAC05AC58Migration0011Cases`, 54; `TestAC05Migration0011OnA0010Database`, 7, on a real database migrated to 0010 through the migrator); `internal/auth/staffid_case_qa_acceptance_test.go` (`TestAC09QASignInStaffIDCase`, 5); `internal/people/staffid_case_qa_acceptance_test.go` (`TestAC05QAStaffIDCase`, 5).

| AC | Tests | Result |
|---|---|---|
| AC-05 | `TestAC05AC58Migration0011Cases/AC-05/*` (key values, A–Z only, uniqueness per organisation, updates, direct writes refused, index); `TestAC05Migration0011OnA0010Database/AC-05/*` (refusal, no partial state, applies after a fix); `TestAC05QAStaffIDCase/AC-05/*` (concurrent case variants, Go and database agree on edge characters) | pass |
| AC-09 | `TestAC09SignInIgnoresTheCaseOfTheStaffID`, `TestAC09QASignInStaffIDCase/AC-09/*` (case variants share one lockout; another organisation's ID neither shares it nor is reached) | pass |
| AC-58 | `TestAC05AC58Migration0011Cases/AC-58/*` | pass |

- **Notes:** "ignore case" comes from the ticket and plan D1 (default while the owner's answer is open); an exact duplicate reports `persons_staff_id_unique`, mapped to the same error; the migration's refusal names no organisation.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `people.go:133` `StaffIDKey` maps invalid UTF-8 bytes to U+FFFD, so two different malformed IDs share a key while PostgreSQL refuses both; the importer (VEIN-031) will key rows by it. Lower A–Z bytewise instead, and say in its doc that callers pass `CleanStaffID`'s result. (review)
- **Non-blocking** (ride along): compare Go and SQL keys for every non-surrogate code point instead of 8 samples (review); add `persons_staff_id_key_unique` to the `writeError` table test (review); `lockCredentials` adds `p.org_id = current_org_id()` beside RLS (review); `LOCK TABLE persons IN SHARE ROW EXCLUSIVE MODE` before 0011's duplicate check, updating its pin (unshipped), keeping the message free of organisation and staff IDs as QA's test expects (review). The shared lockout across case variants the review asked to test is proven by QA's `TestAC09QASignInStaffIDCase`.

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` for `people`, `auth`, `db` ok, coverage `--ticket VEIN-028 --check` PASS.
- **Blocking:** none. The round 1 item and all ride-alongs are fixed.

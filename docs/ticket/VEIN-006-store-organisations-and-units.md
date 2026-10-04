---
id: VEIN-006
title: Store organisations and units
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 6)
acs: [AC-01, AC-02, AC-58]
deferred: [AC-01, AC-02, AC-58]
depends_on: [VEIN-002, VEIN-005]
status: done
---

# VEIN-006 — Store organisations and units

## Goal

`CreateOrg` creates an organisation and its root unit, a trading boundary, in one transaction; `GetUnit` and `LoadTree` see only the current organisation, and another organisation's unit reads as `db.ErrNotFound`.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-01 | The organisation is the root unit; a second root is rejected | VEIN-007; Plan 3 (admin UI) |
| AC-02 | The root unit is a trading boundary, enforced by a `CHECK` | VEIN-007; Plan 3 (admin UI) |
| AC-58 | Another organisation's unit is not found; `LoadTree` sees only the current organisation | Plan 2 (HTTP 404, permissions) |

## Design notes

`0002_units.sql`: composite same-org parent key, root-is-boundary `CHECK`, `units_one_root` index. Code in `internal/org/store.go`.

## Implementation

### Round 1

- **Commits:** `6b2b0ad` VEIN-006 feat(org): store organisations and units with a boundary root
- **Files:** `internal/db/migrations/0002_units.sql`, `internal/org/store.go`, `internal/org/store_test.go`
- **Checks:** failing build first (`undefined: org.Org`); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (org 96.4%); `-count=3` exit 0; coverage script PASS; the tenant guard passes with `units`; twelve mutations of the Go code and the migration each caught by a test
- **Plan deviations:**
  1. Primary key `(org_id, id)` instead of `id` plus `UNIQUE (org_id, id)`: with a key on `id` alone, organisation A learns from a duplicate-key error that B has a unit ID (proven on the plan's schema).
  2. `units.name` uses the same visible-character check as `orgs.name` (`units_name_check`), with a test that the two definitions are identical.
  3. `CreateOrg` trims exactly the characters the database treats as blank, so an invisible-only name returns `ErrEmptyName`.
  4. `GetUnit` answers a malformed ID with `db.ErrNotFound` without querying (a failed cast would abort the caller's transaction).
  5. `LoadTree` with no units returns `db.ErrNotFound`.
  6. `LoadTree` orders by `id`; errors quote IDs; IDs read as `id::text`.
  7. `ErrDuplicateName` and `ErrRootBoundary` are left for VEIN-007, which returns them.
  8. Extra tests: the database keeps the root a boundary; A cannot attach to, insert for, hand over, rename, move or delete B's units; reusing B's unit ID tells A nothing; no unit outside an organisation; malformed IDs; query failures; a stored cycle is reported.
- **Not done:** the database alone does not keep the tree whole (root re-parent, root delete, cycles); no test proves `CreateOrg` is all-or-nothing; `isUUID` duplicates `db.validOrgID`.

### Round 2

- **Commits:** `666fecd` VEIN-006 fix: keep the root unit, cap and validate names, stop quoting malformed unit IDs
- **Checks:** each test failed first for the finding's reason; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (org 96.6%); `-count=3` exit 0; coverage script PASS (AC-01 116 tests); tenant guard green; two mutations caught
- **Plan deviations:** `0002_units.sql` amended in place and `vein_test` recreated once (0002 had run only in the throwaway test database; nothing is released). New trigger `units_keep_root` (BEFORE DELETE OR UPDATE OF parent_id, SECURITY INVOKER, `check_violation` named `units_keep_root`). `org.MaxNameLength = 200` code points, the same literal in `units_name_length` and `orgs_name_length`. `CreateOrg` wraps `ErrEmptyName`.
- **Feedback addressed:** root delete and re-parent refused (`TestAC01TheDatabaseKeepsTheRoot`); `ErrInvalidName` for NUL, invalid UTF-8 and over-long names, never quoting the name; length caps on both tables; `GetUnit`'s malformed-ID error no longer quotes the caller's text.
- **Not done:** an `orgs` row can still be committed without a root by plain SQL; a root's `id` can change; organisation deletion would be blocked by the trigger if it ever cascades; control characters other than NUL are accepted.

### Round 3

- **Commits:** `caa2445` VEIN-006 fix: make unit IDs immutable so the root's ID never goes stale
- **Checks:** `TestAC01UnitIDsNeverChange` failed first; `vein_test` recreated once; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; coverage script PASS (AC-01 158 tests); both trigger functions SECURITY INVOKER, owned by `vein`; four mutations caught
- **Plan deviations:** a separate trigger, `units_id_immutable` (fires on every UPDATE, refuses `NEW.id <> OLD.id`, `check_violation` named `units_id_immutable`)

## QA

### Round 1 — PASS

- **Inputs:** `sql-tester` case list for `0002_units.sql` (70 cases).
- **Commands:** `gofmt -l internal/` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; 0 skipped; coverage script exit 0
- **Tests added:** `internal/org/store_acceptance_test.go`, commit `74fe0bb`: `TestAC01TheDatabaseKeepsOneTree` (12), `TestAC02BoundaryFlagBelowTheRoot` (3), `TestAC58UnitsRevealNothingAcrossOrganisations` (4), `TestAC01UnitNamesInTheDatabase` (30).

| AC | Tests | Result |
|---|---|---|
| AC-01 | second root with the root's own name refused; own parent refused; duplicate ID; 100-level chain; sibling names; delete rules; names (NULL, 23 invisible code points alone and together, visible characters between invisible ones, Thai) — plus the developer's tests, 107 results | pass |
| AC-02 | un-parenting a non-boundary unit refused by the CHECK; non-roots flip both ways; default false — plus the developer's tests, 34 results | pass |
| AC-58 | a parent in another organisation and a parent that exists nowhere give identical errors (insert, move, `GetUnit`); B's unit ID is as free as an unused one and reads back as A's unit; nothing visible or insertable without a scope; a scope naming a missing organisation cannot create units — plus earlier tests, 175 results | pass |

- **Coverage check:** PASS (AC-01, AC-02, AC-58 `partial`). **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 96.4%, testdb 64.3%.
- **Gaps confirmed in psql as `vein_app`:** the root can be deleted once childless, and re-parented under a descendant (no root left, a cycle); a two-unit cycle is accepted (`TestLoadTreeReportsAStoredCycle` relies on this); names of only U+00AD or U+200C–U+200F pass.

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; 759 pass, 0 skip; coverage script exit 0
- **Tests added:** `internal/org/store_round2_acceptance_test.go`, commit `64f5677`: no statement form removes the root (MERGE, upsert, CTE, temp view, one-statement swap); the app role cannot get round the trigger (TRUNCATE, DISABLE TRIGGER, ALTER TRIGGER, CREATE RULE, CREATE TRIGGER all 42501); name rules with combining marks; the cap counts code points; `GetUnit` repeats no part of a malformed ID. Regression probes: dropping the trigger, counting bytes, guarding DELETE only, and granting TRUNCATE are each caught.

| AC | Tests | Result |
|---|---|---|
| AC-01 | developer's and QA's root and name tests, 146 results | pass |
| AC-02 | unchanged from round 1, 34 results | pass |
| AC-58 | moving the root under another organisation's unit reads like a missing unit; malformed-ID errors repeat nothing; 177 results | pass |

- **Notes:** a root's `id` (and any unit's) can be rewritten, leaving `Org.RootUnitID` stale; an organisation can be committed without a root by plain SQL; TRUNCATE is held back by privilege alone (for VEIN-013's guard); four developer tests lack AC ids (QA's AC-named tests cover the same behaviour).
- **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 96.6%, testdb 64.3%.

### Round 3 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `-count=3` exit 0; 819 pass, 0 skip; coverage script exit 0; four regression probes on a throwaway database each caught
- **Tests added:** `internal/org/store_round3_acceptance_test.go`, commit `057040f`: no statement form gives a unit another ID (14 forms, including whole-tree renumbering in one UPDATE or MERGE, cursors, DO blocks, the app role's own SECURITY DEFINER function, rules and INSTEAD OF triggers on views); a unit's own ID can be written back; the app role cannot get round the ID trigger (14 attempts, 42501, plus a shadowing operator in `pg_temp` that is ignored); changing to another organisation's unit ID reads as an unused one (16 comparisons across every error field).

| AC | Tests | Result |
|---|---|---|
| AC-01 | 189 results | pass |
| AC-02 | 34 results | pass |
| AC-58 | 195 results | pass |

- **Coverage check:** PASS (all three `partial`). **Line coverage:** db 87.3%, eligibility 96.1%, httpapi 100.0%, org 96.6%, testdb 64.3%.
- **Notes:** a non-root unit can be replaced in one statement by allowed delete, insert and move parts (not an ID change; the root is protected); `SET id = NULL` is refused by NOT NULL rather than the trigger; neither trigger function pins its `search_path`.

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `0002_units.sql`: `units_one_root` allows at most one root, not exactly one; the root can be deleted or re-parented, leaving an organisation with no root while `Org.RootUnitID` still names it. Refuse delete and re-parent of a root row in the database. (review; confirmed by QA; AC-01)
  2. `store.go` and `0002_units.sql`: names with a NUL byte or invalid UTF-8 reach PostgreSQL and come back as raw errors, and length is unbounded (the name is in a btree index, about 2.7 kB per row). Add `ErrInvalidName` checks in Go and a length CHECK on `units.name`, and the same cap on `orgs.name`, because the root reuses the organisation's name. (review; error handling)
- **Non-blocking:**
  - `GetUnit`'s malformed-ID error quotes caller text of any length; leave the ID out of that branch, as `db.InOrg` does. Applied in round 2.
  - Tests for `units_not_own_parent`, `units_sibling_name_unique` and reading a shared ID back: added by QA in `74fe0bb`.
  - Zero-width characters (U+00AD, U+200C–U+200F) in `units_name_check` and `trimName`: added to VEIN-013 with the same gap in `orgs.name`.
  - Cycles below the root: guarded in Go by VEIN-007's `MoveUnit` under the organisation lock; a database trigger stays a follow-up decision.

### Round 2 — 2026-10-04

- **Blocking:**
  1. `0002_units.sql`: `units_keep_root` guards only `parent_id`; a root's `id` can be rewritten (alone, or with its children re-pointed in one statement), leaving `Org.RootUnitID` naming no unit — the same symptom as round 1's item 1. Make unit IDs immutable: refuse any `UPDATE` that changes `units.id`. (review; QA)
- **Non-blocking:**
  - Editing 0002 in place: deliberate (0002 had run only in the throwaway test database; nothing released). Recorded here.
  - `ON CONFLICT DO UPDATE` and `MERGE` against the root: covered by QA's `TestAC01NoStatementFormRemovesTheRoot`.
  - An organisation without a root by plain SQL: `CreateOrg` is the only path that creates organisations; later tickets must keep it so.
  - TRUNCATE held back by privilege alone: added to VEIN-013's guard work.

### Round 3 — 2026-10-04

- **Blocking:** none. Ticket done.
- **Non-blocking** (recorded for the story review, and added to VEIN-013):
  - Use `IS DISTINCT FROM` in `units_id_immutable`, so the trigger itself refuses `SET id = NULL`.
  - Pin `search_path` on both trigger functions.
  - The "upper case" write-back test case cannot fail (the value is cast to `uuid` first); reword its comment.
- **Constraint for later tickets:** `CreateOrg` is the only way an organisation is created; an `orgs` row must never be inserted without its root unit.

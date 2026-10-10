---
id: VEIN-076
title: Store rule settings
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 4)
acs: [AC-43, AC-44, AC-58]
deferred: []
depends_on: [VEIN-075]
status: qa
---

# VEIN-076 — Store rule settings

## Goal

Rule settings and each track's default profile are kept in PostgreSQL per organisation, validated and lockable.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Stored, inherited, locked | API and UI → VEIN-078 to VEIN-080 |
| AC-44 | A track starts from its defaults | Shown → VEIN-079 |
| AC-58 | Another organisation's settings are not found | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- Migration 0018 (`rule_settings`, `tracks.rule_defaults`) with its pin and the `tenant_isolation` policy. `validate.go` holds the bounds. `Set` refuses a unit outside the tree (ErrNotFound) and a lock above (ErrLockedAbove); writes run in savepoints. The tenant guard test must stay green.
- Size M. The full steps and verified code are in the plan, Task 4.

## Implementation

### Round 1

VEIN-076 is done: rule settings are now stored per track and unit, with migration 0018. The full check suite passed and the work is committed, not pushed.

**Commits:** `0cef1df` VEIN-076 feat: store rule settings per track and unit (on top of `0d6e9be`, the orchestrator's status commit after base `e5f37f2`)

**Files:**
- /home/user/Vein/src/server/internal/db/migrations/0018_rule_settings.sql (new)
- /home/user/Vein/src/server/internal/db/migration_pins_test.go (pin for 0018)
- /home/user/Vein/src/server/internal/rules/validate.go (new)
- /home/user/Vein/src/server/internal/rules/store.go (new)
- /home/user/Vein/src/server/internal/rules/store_test.go (new)
- /home/user/Vein/src/server/internal/rules/resolve.go (`validRow`: the two checks carried from VEIN-075)
- /home/user/Vein/src/server/internal/rules/resolve_test.go (4 new cases)

**Checks:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok
- `TestAC58EveryTableHasTheTenantPolicy` and `TestEmbeddedMigrationsMatchTheirPins` → PASS
- psql query for `vein_scratch_%` roles and databases on 127.0.0.1:55432 → exit 0, nothing left
- `git diff --quiet go.mod go.sum` → unchanged; no package added

**Test-first:**
- `store_test.go` first failed to build (`undefined: rules.Set`, `rules.TrackProfile`, ...), as the plan says, and passed once the code was in.
- The new `validRow` cases failed with `err = <nil>` before the fix and passed after it.
- I ran the database tests with `-v` to confirm they run rather than skip.

**What proves each AC:**
- AC-44: `TestAC44ATrackStartsFromItsDefaults`.
- AC-43:
  - `TestAC43RuleSettingsAreStoredInheritedAndLocked` (5 subtests)
  - `TestAC43ASettingIsValidated` (12 subtests)
  - `TestAC43AStoredQuotaEntryWithNoCodesIsRefused`
  - the new cases in `TestAC43ResolveRejectsAnInvalidRow`
- AC-58: `TestAC58AnotherOrganisationsRuleSettingsAreNotFound`.

**Plan deviations:**
- The plan's code blocks for the migration, `validate.go`, `store.go` and `store_test.go` are used byte-for-byte. The migration's SHA-256 matches the plan's pin, `99c20198...144d`.
- **Where the two carried checks went:** they are in `validRow` in `resolve.go`, which checks stored rows when they are resolved, and not in `Validate`. The plan's `Validate` cleans its input rather than refusing it: the plan's AC-43 test sets a toggle with `Severity: Block, Limit: 9` and expects only `On` to be kept. So `Set` never stores those values.
- **What `validRow` refuses now:**
  - a TypeQuota entry with empty or nil `Codes`;
  - a non-zero `Limit` on TypeQuota;
  - a non-zero `Limit` on a toggle.
- **The extra test:** the table's shape check cannot stop a `[{"codes": [], ...}]` row, so I added `TestAC43AStoredQuotaEntryWithNoCodesIsRefused`. It inserts that row through SQL and expects `Resolve` to return `ErrInvalidSetting`. It is not in the plan.
- The plan's Step 5 runs only some packages; I ran the full suite you specified.

**Not done:** None.


## QA

Pending.

## Feedback

None yet.

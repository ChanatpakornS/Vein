---
id: VEIN-076
title: Store rule settings
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 4)
acs: [AC-43, AC-44, AC-58]
deferred: []
depends_on: [VEIN-075]
status: done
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


### Round 2

Items 1–4 and 6 are fixed and committed. Item 5 is not committed, because it breaks two of QA's assertions. Its diff is saved and the working tree is clean. QA's test that was failing, `TestAC43QAStoredRowsTheShapeAllows/AC-43/a stored type quota of no entries is refused`, now passes.

**Commits:** `89a3eaf` VEIN-076 fix: lock and atomic writes in Set and Clear, refuse empty stored quotas (on top of `5434ee9`)

**Files:**
- /home/user/Vein/src/server/internal/rules/resolve.go
- /home/user/Vein/src/server/internal/rules/resolve_test.go
- /home/user/Vein/src/server/internal/rules/store.go
- /home/user/Vein/src/server/internal/rules/store_test.go

**Checks (run this round, src/server, Postgres at 127.0.0.1:55432):**
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 20 packages ok
- psql query for `vein_scratch_%` roles and databases → exit 0, nothing left
- `git diff --quiet -- src/server/go.mod src/server/go.sum` → exit 0, no packages added
- After restoring the tree, `go test -race -count=1 ./internal/rules` → ok

**Test-first:** I wrote every new test before the fix and saw each fail for the expected reason. For example, `Set`/`Clear` finished without waiting for the lock, `Clear` returned the old 600-minute row, and `SetTrackProfile` returned `nursing` and nil. All pass after the fix.

**Feedback addressed:**
1. **Empty stored quota, and quotas on other rules.**
   - Fix: `validRow` now refuses a type-quota row with no entries (nil or `[]`). It also refuses quota entries on any other rule, toggles included; this check runs before the toggle early-return.
   - Tests: 4 new cases in `TestAC43ResolveRejectsAnInvalidRow`, plus QA's test.
2. **Organisation lock.**
   - Fix: `Set` calls `org.LockOrg` after `Validate` and `pathTo` and before it reads the rows. I kept validation first so an invalid setting is still refused before the database is reached. `Clear` also calls `org.LockOrg`. `Set`'s doc comment says the caller must read the tree after taking the lock.
   - Tests in `TestAC43SetAndClearTakeTheOrganisationsLock`:
     - "AC-43/Set waits for a lock above taken meanwhile": another transaction holds the lock and writes a locked row above; `Set` waits, then returns `ErrLockedAbove`.
     - "AC-43/Clear waits for the organisation's lock".
3. **`Clear` reads then deletes.**
   - Fix: one `DELETE ... RETURNING` inside the savepoint; `pgx.ErrNoRows` becomes nil, nil. The row scan moved into a shared `scanRow` and `rowColumns`, which `Rows` uses too.
   - Tests:
     - "AC-43/a Clear racing a Set deletes and returns the row the Set stored": the Set's 700 is returned, not the old 600.
     - "AC-43/a Set racing a Clear replaces nothing".
   - Both use a new `dbFixture.race` helper built on `testdb.WaitUntilBlockedBy`.
4. **`Set` drops the cause.**
   - Fix: `fmt.Errorf("unit: %w: %w", db.ErrNotFound, err)`.
   - Test: `TestAC43SetAtAUnitTheTreeDoesNotHoldKeepsTheCause` checks the error is both `db.ErrNotFound` and `org.ErrUnknownUnit`.
6. **`SetTrackProfile` ignores rows changed.**
   - Fix: one `UPDATE ... FROM (SELECT ... FOR UPDATE) ... RETURNING o.rule_defaults`; no row gives `db.ErrNotFound`. It also checks the track ID before the query, as `TrackProfile` does.
   - Tests:
     - `TestAC44SetTrackProfileRacingAnotherReturnsWhatItReplaced`: returns `medicine`, the value committed while it waited.
     - `TestAC44SetTrackProfileOfATrackDeletedMeanwhileIsNotFound`.

**Plan deviations:**
- `Clear` now checks the track ID format itself; the `Rows` call that used to do this is gone.
- `LockOrg` in `Set` comes after `Validate`, not first as the review's snippet had it, for the reason under item 2.
- Migration 0018 and its pin are unchanged (item 7 not taken).

**Not done:**
- Item 5 (`Clear` returns `ErrNotFound` for another organisation's track or unit, like `Set`) is held.
  - It contradicts QA's `TestAC58QAAnotherOrganisationsRuleSettingsCannotBeChanged`. Line 280 expects `Clear(other.nursing, other.ward)` to return nil, nil, and line 288 expects `Clear(f.nursing, other.ward)` to return no error. With the change, both return `db.ErrNotFound`, and the test fails at lines 281 and 289.
  - The change and its test, `TestAC58ClearOfAnotherOrganisationsTrackOrUnitIsNotFound`, are saved in /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein076_held.diff. It applies cleanly on `89a3eaf`.
  - I reverted the working tree so the branch stays green. To take item 5, QA's assertions need to change first.

## QA

### Round 1

**Verdict:** FAIL

One AC-43 test fails. If a type-quota row is stored with `quotas = '[]'`, it resolves as a rule with no entries, and that switches off the default ชบ ≤ 2 quota. It should return `ErrInvalidSetting`. Everything else passes, including all 87 SQL cases.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 1. Only `internal/rules` fails, on `TestAC43QAStoredRowsTheShapeAllows`; all other packages pass.
- `go test -count=1 -v ./...`, searched for `--- SKIP` → none
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-076 --check --list-tests` → exit 1
- Scratch database `vein_scratch_076`: created, migrated by running the 0016 cases test against it, and the case file run with `psql -v ON_ERROR_STOP=1` (exit 0). Then dropped. A check afterwards found no `vein_scratch_%` databases or roles left.
- `git diff --quiet -- src/server/go.mod src/server/go.sum` → exit 0, so no packages were added.

**Tests added:** in commit `83b9a76` (`VEIN-076 test: acceptance tests for AC-43, AC-44, AC-58`), not pushed.
- `/home/user/Vein/src/server/internal/db/testdata/migration0018_cases.sql`: the sql-tester list, all 87 cases A1–H17.
- `/home/user/Vein/src/server/internal/db/migration0018_qa_acceptance_test.go`: `TestAC43AC44AC58Migration0018Cases`. It runs the file the same way the 0016 runner does. It checks that every case id reports exactly once, the total is 87, the scope and role are reset after ROLLBACK, and no fixture organisation is left.
- `/home/user/Vein/src/server/internal/rules/vein076_qa_acceptance_test.go`:
  - `TestAC43QAValidateBounds` (28 subtests)
  - `TestAC43QAStoredLocks` (5)
  - `TestAC43QAStoredRowsTheShapeAllows` (2)
  - `TestAC44QAEveryDefaultOfEachProfile`
  - `TestAC58QAAnotherOrganisationsRuleSettingsCannotBeChanged`

**Changes to the case list:** all 87 cases passed as written against the real schema. I made two changes:
- **H10:** it hard-coded the owner as `vein`. It now checks that the owner is the role running the script (`current_user`) and is not `vein_app`, so it still holds when `VEIN_TEST_ADMIN_URL` uses a different owner.
- **Header:** I replaced the psql run instructions with the repo's header style. The note on C16/C17 now says the Go side must refuse both shapes, and points to the QA test. Your brief said `validRow` refuses `[]`; the test shows it does not.

| AC | Tests | Result |
|---|---|---|
| AC-43 | `TestAC43AC44AC58Migration0018Cases/AC-43/*` (A, B, C, D1–D2, E2–E3, E6–E7), `TestAC43QAValidateBounds/*`, `TestAC43QAStoredLocks/*`, developer's `TestAC43RuleSettingsAreStoredInheritedAndLocked`, `TestAC43ASettingIsValidated`, `TestAC43AStoredQuotaEntryWithNoCodesIsRefused`, `TestAC43ResolveRejectsAnInvalidRow` | pass |
| AC-43 | `TestAC43QAStoredRowsTheShapeAllows/AC-43/a stored type quota entry of no codes is refused` | pass |
| AC-43 | `TestAC43QAStoredRowsTheShapeAllows/AC-43/a stored type quota of no entries is refused` | **fail** |
| AC-44 | `TestAC43AC44AC58Migration0018Cases/AC-44/*` (F1–F9), `TestAC44QAEveryDefaultOfEachProfile`, developer's `TestAC44ATrackStartsFromItsDefaults` | pass |
| AC-58 | `TestAC43AC44AC58Migration0018Cases/AC-58/*` (D3, E1, E4–E5, F10, G1–G14, H1–H17), `TestAC58QAAnotherOrganisationsRuleSettingsCannotBeChanged`, developer's `TestAC58AnotherOrganisationsRuleSettingsAreNotFound`, `TestAC58EveryTableHasTheTenantPolicy` | pass |

**Blocking findings:**
1. AC-43, stored setting validated (bound from defaults question 8: the type quota has 1 to 10 lines).
   - **Expected:** case C16 shows the table accepts a type-quota row with `quotas = '[]'`. `rules.Validate` refuses that shape with `ErrInvalidQuota`, so resolving such a row should return `ErrInvalidSetting`, as an entry with no codes already does.
   - **Actual:** `Resolve` returns `{Severity: override, Quotas: [], From: <ward>}` with a nil error. The ward's row overrides Nursing's ชบ ≤ 2 default, so the quota rule checks nothing for that unit and the units below it.
   - **Where:** `validRow` in `/home/user/Vein/src/server/internal/rules/resolve.go` only checks each entry. An empty list never enters the loop, so nothing refuses it.
   - **Test:** `TestAC43QAStoredRowsTheShapeAllows/AC-43/a stored type quota of no entries is refused`.
   - **Reachability:** only by writing the row directly in SQL, because `Set` refuses it. It is the same kind of row as the no-codes case the developer did fix.

**Regressions:** None

**Coverage check:** `Check: FAIL (VEIN-076 AC-43 fail)`. The AC table reads: AC-43 225 pass, 2 fail (the failing test and its subtest); AC-44 95 pass; AC-58 2042 pass; 0 skipped.

**Line coverage (reported, not a gate):**
- `internal/rules`: 95.8%. The full `-race -cover` run printed no figure because the package failed, so this comes from a separate run that left out the failing test.
- `internal/db`: 90.5%
- `internal/track`: 95.2%
- `internal/org`: 94.0%
- `internal/httpapi`: 87.6%
- `cmd/vein-api`: 98.1%
- Other packages range from 74.3% (`notice`) to 100%.


## Feedback

### Round 1

QA's verdict is FAIL (83b9a76, with 87 SQL cases). One AC-43 test fails: a stored type-quota row whose `quotas` is `'[]'` resolves with no entries. The code review raised the same problem, plus three correctness findings.

**Blocking**
1. QA FAIL and review finding 3. `validRow` must refuse a TypeQuota row with no entries, and a check other than TypeQuota that carries quotas.
2. Review finding 1. The lock-above check is a read followed by a write, and the lock that keeps them together is left to the caller. `Set` and `Clear` must take `org.LockOrg` themselves. The doc comment must say the tree is read after the lock.
3. Review finding 2. `Clear` reads the row and then deletes it, so a concurrent `Set` can be deleted while the audit records the old values. Use a single `DELETE ... RETURNING` inside the savepoint.
4. Review finding 4. `Set` turns a broken path into a plain `db.ErrNotFound` and drops the cause. Wrap both errors.

**Ride-along**
5. `Clear` returns nil for another organisation's track or an unknown unit, while `Set` returns `ErrNotFound` for the same case. Make `Clear` match `Set`.
6. `SetTrackProfile` ignores the number of rows it changed. Use one statement and return `ErrNotFound` when it changes no row.

**Not taken**
7. Tightening `rule_settings_shape` in migration 0018 would change its pinned SHA-256 and the plan's verified migration. Item 1 already covers the read side.

### Round 2 verification

- Commit 89a3eaf fixes blocking items 1 to 4 and ride-along 6. QA's previously failing test now passes.
- Ride-along 5 was dropped by the orchestrator. It conflicts with QA's AC-58 test, which expects `Clear` on another organisation's track or unit to clear nothing and return no error. Both behaviours reveal nothing about another organisation, so AC-58 holds either way. VEIN-078's handler checks the track and unit before calling `Clear`. The held diff stays in the scratchpad and is not applied.
- `gofmt -l .` printed nothing, `go vet ./...` was clean, and `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 20 packages. No scratch roles or databases were left.
- Coverage `--ticket VEIN-076 --check`: pass 3, Check: PASS.
- Done in round 2.

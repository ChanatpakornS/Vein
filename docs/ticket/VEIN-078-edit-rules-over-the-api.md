---
id: VEIN-078
title: Edit rules over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 6)
acs: [AC-43, AC-44, AC-06, AC-50, AC-58]
deferred: []
depends_on: [VEIN-077]
status: done
---

# VEIN-078 — Edit rules over the API

## Goal

An Org Admin reads and changes a track's rules at a unit through four routes, with audit and contract.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | Over the API | Browser → VEIN-079, VEIN-080 |
| AC-44 | Over the API | Browser → VEIN-079 |
| AC-06 | Scope of the new routes | — |
| AC-50 | Audit of the new routes | — |
| AC-58 | Tenancy of the new routes | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `GET /api/v1/rules`, `PUT /rules/{trackId}/defaults` (root only), `PUT` and `DELETE /rules/{trackId}/{unitId}/{rule}`. Errors 404, 422 `rule_*_invalid`, 409 `rule_locked`, texts in th and en. Audit `rule.set`, `rule.cleared`, `rule.defaults_changed`. openapi.json, the generated schema.ts and the 403 sweep cases.
- Size M. The full steps and verified code are in the plan, Task 6.

## Implementation

### Round 1

The four rule routes are in and all checks pass. The rules can be read, set, cleared and switched to other defaults over the API, with audit events and the contract. Committed on top of 0bceccc (f850c51 plus the status commit). Not pushed.

**Commits:** `a58fdc6` VEIN-078 feat: read and change rule settings over the API

**Files:**
- /home/user/Vein/src/server/internal/httpapi/rules.go (new)
- /home/user/Vein/src/server/internal/httpapi/rules_test.go (new)
- /home/user/Vein/src/server/internal/httpapi/routes.go
- /home/user/Vein/src/server/internal/httpapi/errors.go
- /home/user/Vein/src/server/internal/httpapi/openapi.json
- /home/user/Vein/src/server/internal/httpapi/vein023_acceptance_test.go (the 4 new cases in the 403 check)
- /home/user/Vein/src/web/src/api/schema.ts (made by `pnpm gen:api`)
- /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json

**Checks:** all run in this round, after the test-first red run (build failed: `undefined: ruleSettingsBody`, `undefined: ruleBody`).
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` (Postgres on 127.0.0.1:55432) → exit 0, all 20 packages ok
- `cd src/web && pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm test` (vitest) → exit 0, 44 files, 597 tests passed
- `pnpm check:api` → exit 0
- Leftover `vein_scratch_%` roles or databases (checked with psql against pg_roles and pg_database) → none

**Plan deviations:**
1. **`openapi.json` has no generator.** It is the hand-kept contract (README "API rules" step 1), checked by `TestRoutesMatchTheContract`. I did not type it in: I applied the plan's diff for it and for en.json/th.json with `git apply`, as the plan's conventions say. `schema.ts` was made only by `pnpm gen:api`.
2. **Lock order for `Set` and `Clear`.** Both handlers call `lockTree()` (org.LockOrg, which also drops any tree already loaded) before `authorize(unitID)`. So the tree used for the unit check and for `rules.Set` is read under the lock. `Set` and `Clear` take the same lock again; it is a row lock in the same transaction, so this is a no-op. The plan's code already had this order; I only spelled it out in comments.
3. **`Clear` with another organisation's ids clears nothing and returns nil, nil.** `clearRule` checks the track first (`ruleTrack`, through `track.List` under row-level security) and the unit (`authorize` against the tree). Another organisation's ids answer 404 before `Clear` runs. `getRules`, `setRule` and `setRuleDefaults` use the same checks.
4. **Error mapping:**
   - **`Set` wraps `db.ErrNotFound` with `org.ErrUnknownUnit`.** It answers 404 through the existing `db.ErrNotFound` mapping, since `org.ErrUnknownUnit` has no mapping of its own.
   - **`SetTrackProfile` returns `db.ErrNotFound` for a missing track.** That answers 404 too, though `ruleTrack` already answers 404 before it is called.
   - **`Resolve`'s `ErrInvalidSetting` and `ErrUnknownProfile` are not mapped.** They mean bad stored data, so they answer 500 `internal` (noted in the `ruleSettings` comment).
5. **Tests beyond the plan's:**
   - In `TestAC58AnotherOrganisationsRulesAreNotFound`, a subtest "AC-58/another organisation's unit and its rows". It checks that GET with the other organisation's `unitId` answers 404, and that DELETE with the other organisation's unit, or with its track and unit, answers 404. It also checks that the other organisation's row is still there and no `rule.cleared` event was written.
   - A new `TestAC43AnUnknownRuleOrUnitIsNotFound`: DELETE of rule `cutoff`, a unit that is not a UUID, a track that is not a UUID, and a missing `trackId` all answer 404.
6. The plan says `pnpm` and the brief says `npm`. The repository has pnpm-lock.yaml, so I used pnpm.

**Not done:**
- I did not run `.claude/scripts/ac_coverage.py` with test results (`--run`/`--results`), which is QA's step. Without results it reports "Tests read: 0". The new tests carry AC-06, AC-43, AC-44, AC-50 and AC-58 in their names (`TestAC44…`, `TestAC43…`, `TestAC06…`, `TestAC58…`, subtests `AC-50/…`, `AC-58/…`).
- No packages were added; go.mod, go.sum and pnpm-lock.yaml are unchanged.


### Round 2

I fixed the blocking item, but QA's tests in `vein078_acceptance_test.go` (a64ed48) send PUT bodies that the new rule refuses. As you instructed, I committed nothing. The change is in the working tree, and the diff is saved to `/tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein078_held.diff` (348 lines). Before this change can be committed, QA has to add `"locked":false` (or `true`) to the bodies listed below.

**Commits:** none

**Files (uncommitted):**
- `/home/user/Vein/src/server/internal/httpapi/rules.go`
  - In `ruleChangeBody`, `Severity`, `Limit`, `On` and `Locked` are now pointers.
  - A new `setting(rule)` method refuses a field the rule does not use, and a toggle with no `on`, with 422 `rule_field_invalid` and `params.field`. A missing `limit` wraps `rules.ErrInvalidLimit`, so it answers 422 `rule_limit_invalid`. A missing `severity` still answers `rule_severity_invalid` through `rules.Validate`.
  - `setRule` refuses a missing `locked` with 422 `rule_field_invalid` (field `locked`).
  - Order of checks: authorize (403), track (404), unknown rule (404), fields the rule does not use, missing values and bounds (422), missing `locked` (422), then `rules.Set` (409).
- `/home/user/Vein/src/server/internal/httpapi/rules_test.go`
  - My existing PUT bodies now send `locked`.
  - New `TestAC43ARuleChangeNamesEveryFieldTheRuleUses` covers:
    - trade_quota with no limit, and a null limit
    - a check with no severity
    - a toggle with no `on`
    - a check, a toggle and type_quota each with no `locked`
    - `on` on a check, `quotas` on rest, `limit` on type_quota, `severity` and `limit` on a toggle
    - after the refusals, Surgery's lock is still in place, no trade_quota row was written, and no `rule.set` event was recorded
    - a full body still sets a trade quota of 0 and a locked toggle
- `/home/user/Vein/src/server/internal/httpapi/openapi.json` (edited by hand): `RuleChange` now has `"required": ["locked"]` and a description. The `setRule` summary lists the new 422 code.
- `/home/user/Vein/src/web/src/api/schema.ts`: regenerated with `pnpm gen:api`. `RuleChange.locked` is now required.
- `/home/user/Vein/src/web/src/i18n/en.json`, `/home/user/Vein/src/web/src/i18n/th.json`: a new `error.rule_field_invalid` text with `{{field}}`.

**Checks** (all run in this round, on the uncommitted tree):
- Test-first red run: 10 of the new cases failed for the expected reason, 200 instead of 422. The 'check without locked' case had lifted Surgery's lock.
- `cd src/server && gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → **exit 1**.
  - 19 of 20 packages pass.
  - `internal/httpapi` fails only in QA's `TestAC43ResolutionAndBoundsOverTheAPI`, `TestAC06RuleRoutesFollowTheRoleAtTheUnit`, `TestAC50RuleChangesAreAuditedWithBeforeAndAfter` and `TestAC58RulesStayInTheirOrganisation`. Each gets 422 `rule_field_invalid` `{"field":"locked"}` where it wants 200.
  - All my tests and the 403 sweep in `vein023_acceptance_test.go` pass.
- `cd src/web && pnpm format:check` → exit 0.
- `pnpm lint` → exit 0.
- `pnpm typecheck` → exit 0.
- `pnpm test` → exit 0, 44 files, 597 tests passed.
- `pnpm check:api` → exit 0.
- Leftover `vein_scratch_%` roles or databases (psql as vein@127.0.0.1:55432/vein_test against `pg_roles` and `pg_database`) → none.

**QA requests that break** (all are in `src/server/internal/httpapi/vein078_acceptance_test.go`, and all leave out `locked`):

`qa078Put` calls `o.t.Fatalf` on the parent test, so the run shows only the first break in each test (lines 222, 424, 472, 572). I listed the rest by reading every request against the order of checks above.

Want 200, get 422 `rule_field_invalid` (locked):
- `TestAC43ResolutionAndBoundsOverTheAPI`:
  - Lines 222, 223, 230 (rest).
  - Lines 247, 263, 272, 273, 277 (duty).
  - Line 292, the 10 in-bounds cases: rest 1 and 2880, duty 1 and 2880, week 1 and 10080, days 1 and 31, trade_quota 0 and 100.
  - Line 316, week with each of block, override, warn and off (4 requests).
  - Line 358, the type_quota cases "10 lines", "4 codes", "0 days" and "31 days".
- `TestAC06RuleRoutesFollowTheRoleAtTheUnit`:
  - Lines 424 and 425 (rest).
  - Line 458: `{"severity":"block","limit":3000}` on week, expected 200. This request leaves `locked` out to lift a lock, which is exactly the behaviour the round-1 feedback forbids, so this test contradicts the feedback.
- `TestAC50RuleChangesAreAuditedWithBeforeAndAfter`: lines 472 and 473 (rest), and line 476 `{"on":false}` on on_top.
- `TestAC58RulesStayInTheirOrganisation`: line 572 (rest).

Want 409 `rule_locked`, get 422 `rule_field_invalid` (locked), because the body is checked before the lock above:
- Lines 256 and 269 (duty) in AC43.
- Line 452 (days) in AC06.
- Line 506 (rest) in AC50.

Unaffected: the 403 cases (lines 398/407, 433, 434, 448, 510), the 404 cases (371, 380, 382, 581, 582), and the 422 cases that want `rule_limit_invalid`, `rule_severity_invalid` or `rule_quota_invalid` (lines 292, 326, 358, 508). Their checks come before the `locked` check.

**Plan deviations:**
- New error code `rule_field_invalid` (422, with `params.field`). It covers a missing `on`, a missing `locked`, and any field the rule does not use. The feedback named no code for these; a missing limit uses `rule_limit_invalid`, as the feedback asked.
- `severity` is also a pointer, so a severity sent for a toggle can be refused as a field the rule does not use.
- `quotas` stays a slice; `null` reads as absent, and `[]` on type_quota still answers `rule_quota_invalid`.
- The `locked` check runs after value validation and before `rules.Set`. So a value error keeps its own code, and a body without `locked` answers 422 even at a unit below a lock.

**Feedback addressed:**
- Blocking 1:
  - `limit`, `on` and `locked` are now required pointers. A missing `limit` answers 422 `rule_limit_invalid`. A missing `on` or `locked`, or a field the rule does not use, answers 422 `rule_field_invalid`.
  - openapi.json is updated by hand, and schema.ts is regenerated.
  - The regression tests are in `TestAC43ARuleChangeNamesEveryFieldTheRuleUses`.

**Not done:**
- Nothing is committed, as you instructed. QA needs to add `locked` to the bodies listed above; the test at line 458 needs `"locked":false` and should then still pass.
- After that, the held diff can be committed as `VEIN-078 fix: require every field a rule uses, and locked, in the rule PUT body`.

## QA

### Round 1

**Verdict:** PASS

All five ACs hold over the API. The full Go and web suites pass, nothing is skipped, and the coverage check passes. No `vein_scratch_%` roles or databases are left.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, no output
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 20 packages ok
- `cd src/web && pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` (vitest, writes `src/web/test-results/vitest.json`) → exit 0, 44 files, 597/597 passed, 0 pending
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-078 --check --list-tests` → exit 0
- psql against `pg_roles` and `pg_database` for `vein_scratch_%` → no rows

**Tests added:** `TestAC44EveryDefaultOverTheAPI`, `TestAC43ResolutionAndBoundsOverTheAPI`, `TestAC06RuleRoutesFollowTheRoleAtTheUnit`, `TestAC50RuleChangesAreAuditedWithBeforeAndAfter`, `TestAC58RulesStayInTheirOrganisation`. They are black-box tests (package `httpapi_test`, real HTTP) in `/home/user/Vein/src/server/internal/httpapi/vein078_acceptance_test.go`, commit `a64ed48`. Not pushed.

| AC | Tests | Result |
|---|---|---|
| AC-43 | `TestAC43ResolutionAndBoundsOverTheAPI/AC-43/*` (7 subtests), plus the developer's `TestAC43AnOrgAdminSetsLocksAndClearsRules` and `TestAC43AnUnknownRuleOrUnitIsNotFound` | pass |
| AC-44 | `TestAC44EveryDefaultOverTheAPI/AC-44/*` (4 subtests), plus the developer's `TestAC44TheRulesShowTheDefaults` | pass |
| AC-06 | `TestAC06RuleRoutesFollowTheRoleAtTheUnit/AC-06/*` (3 subtests), plus the developer's `TestAC06RulesAreManagedWhereTheyApply` and the 403 sweep `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403` | pass |
| AC-50 | `TestAC50RuleChangesAreAuditedWithBeforeAndAfter/AC-50/*` (4 subtests), plus the developer's `AC-50/...` subtests | pass |
| AC-58 | `TestAC58RulesStayInTheirOrganisation/AC-58/*` (2 subtests), plus the developer's `TestAC58AnotherOrganisationsRulesAreNotFound` | pass |

What the new tests prove, beyond the developer's tests:
- **AC-44:** every row of the table for both Nursing and Medicine:
  - rest 660/480, duty 720/1440 and days 7, all at Block
  - week 3600/4800, type quota ชบ ≤ 2 and trade quota 4, all at Override
  - reason off, on top on
  - checked at the root and at units below; switching to Medicine and back to Nursing works; `""`, `"Medicine"` and `{}` answer 422 `rule_defaults_invalid`.
- **AC-43, nearest unit:** the nearest unit that sets a rule wins (root, then Surgery, then Ward), and a sibling unit inherits the root's value. Clearing a row makes the unit inherit again.
- **AC-43, locks:**
  - A lock above outranks a ward's own row; the row is still shown as `own` but does not count.
  - The locking unit can still change its own value.
  - A lock at the root also holds Surgery.
  - Lifting the locks lets the nearest unit win again.
- **AC-43, bounds:** each limit at and one past its bounds, following the defaults file, item 8:
  - rest and duty 1–2880, week 1–10080, days 1–31, trade quota 0–100
  - quota: 1–10 lines, 1–4 codes per line, no repeated code, 0–31 days
  - only the four severities are accepted; `""`, `"Block"` and `"error"` answer 422.
- **AC-43, unknown ids:** eligibility, overlap, cutoff, `REST` and `nope` answer 404 on PUT and DELETE. A unit or track UUID that does not exist answers 404 on every route.
- **AC-06:** Staff, Approver, Rule Override and Roster Manager at the root get 403 on all four routes and no audit event is written. An Org Admin at Surgery manages Surgery and Ward only (403 at the root, at the sibling, and on the defaults). They cannot lift the root's lock: 403 at the root, 409 below it.
- **AC-50:**
  - `rule.set` records the actor, the track as target, the unit as scope, before and after values, and a current time. A lock-only change is recorded; an identical repeat is not.
  - Refusals (409, 422, 403, bad defaults) and clearing a rule that has no row write no event.
  - `rule.cleared` holds the removed row; `rule.defaults_changed` records nursing → medicine → nursing, and the no-op repeat is not recorded.
- **AC-58:**
  - Organisation B's locked root row and its Medicine defaults do not show up in A's results.
  - With A's session, every mix of B's track and unit answers 404 on GET, PUT, DELETE and defaults, and B's row and audit count stay unchanged.
  - A's session sent to B's host answers 401.

**Regressions:** None

**Coverage check:** `Check: PASS` (Summary: pass 5 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage (from -cover, not a gate):** cmd/vein-api 98.1%, audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 87.7%, line 81.8%, names 100.0%, notice 74.3%, org 94.0%, people 91.3%, rbac 79.2%, roster 84.5%, rosterimport 90.1%, rules 94.2%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.8%, track 95.2%.

**Two things to decide (not blocking, no AC states them):**
1. **A missing `limit` becomes 0.** In `ruleChangeBody` the `Limit` field is a plain `int`, so `PUT .../trade_quota {"severity":"block"}` with no `limit` is accepted as 0, which forbids trading. For rest, duty, week and days the same omission answers 422.
2. **DELETE is not stopped by a lock above.** At a unit below a lock, DELETE still removes that unit's own (non-counting) row, while PUT there answers 409. Nothing changes in effect.

Neither is tested either way.


## Feedback

### Round 1

QA verdict: PASS (a64ed48). The code review and QA both found the same gap: PUT replaces the whole row, but a field the client leaves out silently becomes a valid value.

**Blocking**
1. In the rule PUT body, `limit`, `on` and `locked` become pointers.
   - A rule that uses `limit` (rest, duty, week, days, trade_quota) answers 422 with its `rule_*_invalid` code when `limit` is missing. Without this, trade_quota with no limit silently becomes 0 and stops trading.
   - A toggle answers 422 when `on` is missing.
   - `locked` is required on every PUT. Without it, an edit that leaves `locked` out silently lifts a lock.
   - A field the rule does not use answers 422.
   - Update openapi.json, regenerate schema.ts with `pnpm gen:api`, and add tests for each case. VEIN-079 and VEIN-080 must send the full body.

**Non-blocking, recorded**
- DELETE at a unit below a lock removes that unit's own row, which does not count. PUT there answers 409. Removing a row that does not count changes nothing in effect, so DELETE stays allowed.

### Round 2 verification

- QA updated its PUT bodies to send `locked` and added refusal cases in 714a0ec. The developer's held change matched vein078_held.diff exactly and was committed as 0a55622.
- `gofmt -l .` printed nothing, `go vet ./...` was clean, and `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in all 20 packages. The web checks `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` all passed. No scratch roles or databases were left.
- Coverage `--ticket VEIN-078 --check`: pass 5, Check: PASS.
- VEIN-079 and VEIN-080 must send the full body, `locked` included.
- Done in round 2.

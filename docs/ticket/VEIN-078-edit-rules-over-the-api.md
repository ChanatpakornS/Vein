---
id: VEIN-078
title: Edit rules over the API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 6)
acs: [AC-43, AC-44, AC-06, AC-50, AC-58]
deferred: []
depends_on: [VEIN-077]
status: qa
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


## QA

Pending.

## Feedback

None yet.

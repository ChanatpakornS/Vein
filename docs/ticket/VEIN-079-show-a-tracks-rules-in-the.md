---
id: VEIN-079
title: Show a track's rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 7)
acs: [AC-44, AC-43, AC-07]
deferred: []
depends_on: [VEIN-078]
status: done
---

# VEIN-079 — Show a track's rules in the browser

## Goal

The rules step shows any track's rules at any unit, with value, severity and where each comes from, and a track can be switched to the Medicine defaults, in Thai and English.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-44 | Finished | — |
| AC-43 | Source and lock shown | Editing → VEIN-080 |
| AC-07 | The rules step shows real rules | Editing → VEIN-080 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `api/rules.ts` with TanStack Query; `useQueryParams(['track','unit'])`; Suspense. The three always-on rows stay; the cutoff comes from Settings. VEIN-040's read-only developer and QA tests are replaced (open question 10).
- Size M. The full steps and verified code are in the plan, Task 7.

## Implementation

### Round 1

The rules step now shows a track's rules at a unit, loaded from the server. All web checks pass and the work is in one commit. I did not push.

**Commits:** `1605b05` VEIN-079 feat: show a track's rules at a unit

**Files:**
- /home/user/Vein/src/web/src/api/rules.ts (new: `useRules`, `useSetRuleDefaults`, `ruleKeys`, rule types taken from the current schema.ts)
- /home/user/Vein/src/web/src/test/rules.ts (new: `defaultRules` test fixture)
- /home/user/Vein/src/web/src/screens/RulesScreen.test.tsx (new: 7 tests, all named AC-44, AC-43 or AC-07)
- /home/user/Vein/src/web/src/screens/RulesScreen.tsx
- /home/user/Vein/src/web/app/(member)/admin/rules/page.tsx (wrapped in Suspense)
- /home/user/Vein/src/web/src/i18n/en.json and /home/user/Vein/src/web/src/i18n/th.json
- /home/user/Vein/src/web/src/screens/SettingsScreen.test.tsx and /home/user/Vein/src/web/src/screens/Settings.qa.test.tsx (VEIN-040's read-only rules tests removed, per open question 10)

**Checks** (run in src/web this round):
- Red step: `npx vitest run src/screens/RulesScreen.test.tsx` → 6 failed, 1 passed, exactly as the plan's Step 2 expects. After the change → 7 passed.
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm test` → exit 0, 599 tests passed
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0, and `/admin/rules` is listed among the pages (the plan's Step 4 asks for this)
- I did not touch the server, so I did not run the Go checks.

**Plan deviations:** None.
- The ticket only reads rules (`GET /rules`) and switches a track's defaults (`PUT /rules/{trackId}/defaults`). Both match schema.ts as it stands now, so the plan's Task 7 code was used as written.
- The VEIN-078 change (a rule PUT must send every field the rule uses, plus `locked`) only affects `PUT /rules/{trackId}/{unitId}/{rule}`. This ticket does not call it; that is VEIN-080's job.

**Not done:** None. Changing, locking and clearing rules in the browser belongs to VEIN-080.


### Round 2

All five findings are fixed, each with a new test. All the web checks pass and the work is in one commit. None of the fixes conflicted with QA's tests, so there is no held diff. I did not push.

**Commits:** `46e5b6c` VEIN-079 fix: check the URL's track and unit, show loading, offer defaults only at the root

**Files:**
- /home/user/Vein/src/web/src/screens/RulesScreen.tsx
- /home/user/Vein/src/web/src/screens/RulesScreen.test.tsx (4 new tests)
- /home/user/Vein/src/web/src/i18n/en.json and /home/user/Vein/src/web/src/i18n/th.json (new key `rules.value.none`, set to "—" in both)

**Checks** (run in src/web this round):
- Red step: `npx vitest run src/screens/RulesScreen.test.tsx` → 4 failed, 7 passed. Each new test failed for the reason it targets.
- After the fix: `RulesScreen.test.tsx` and `Rules.qa.test.tsx` → 18 passed.
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm test` → exit 0: 46 files, 610 tests passed
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0, and `/admin/rules` is in the export
- I did not touch the server, so I did not run the Go checks.

**Feedback addressed:**
1. Unchecked `?track=` / `?unit=` → each is used only if it is in the loaded tracks or units list. Otherwise the page falls back to the first track and the root (the first unit), as RosterScreen does. Test: `AC-43 falls back to the first track and the root for a track or unit that is not listed`. It checks both selects and that only `nursing root` was asked for.
2. No loading state → `{(tracks.isPending || units.isPending || rules.isLoading) && <p>{t('app.loading')}</p>}` sits above the error message. I did not use keepPreviousData. Test: `AC-43 shows that the rules are loading while another unit is asked for`. It holds the ward's GET /rules open and checks that "Loading…" shows, then goes away.
3. Defaults select shown at every unit → it, and its mutation error, now render only when `unitId === rootId`. Test: `AC-44 offers to switch the defaults only at the root`. It opens at the ward with no select, switches to the root and the select appears, and no PUT is sent.
4. (ride-along) A missing limit showed as 0 → it now shows "—" for rest, duty, week, days and trade_quota. Test: `AC-43 shows a dash for a missing limit and the id of a unit not listed`.
5. (ride-along) An unlisted source unit showed '' → the unit's id is shown instead, covered by the same test.

**Plan deviations:**
- The review suggested a literal '—'. The TypeScript standards forbid user-facing string literals in components, so I added the dash as an i18n key in both language files.
- For finding 3 the review also suggested a test with a failing PUT at a non-root unit. The select is no longer shown there, so that PUT cannot happen. The new test instead proves that no select is shown and no PUT is sent.

**Not done:** None. The non-blocking point (an Org Admin below the root should open at their own unit) is still left for the story review, as the feedback recorded.

## QA

### Round 1

**Verdict:** PASS

The full web and Go suites pass, nothing is skipped, and the coverage check passes. Removing VEIN-040's read-only tests left three things that still apply with no test behind them. My new tests cover all three, and all three pass.

**Commands:**
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0 (`/admin/rules` is in the export)
- `pnpm test:json` → exit 0: 46 files, 606 tests, 606 passed, 0 failed, 0 skipped. The report is in src/web/test-results/vitest.json.
- `gofmt -l .` → exit 0, no files listed
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` (Postgres at 127.0.0.1:55432) → exit 0: 20 packages ok, no SKIP or FAIL
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-079 --check --list-tests` → exit 0

**Tests added:** 7 tests in /home/user/Vein/src/web/src/screens/Rules.qa.test.tsx, commit `881a6f6`.

| AC | Tests | Result |
|---|---|---|
| AC-07 | `Rules.qa AC-07/the cutoff row shows the hours saved in Settings, not a fixed 24` | pass |
| AC-07 | `Rules.qa AC-07/rules in Thai: the cutoff from Settings and the link to Settings` | pass |
| AC-07 | `RulesScreen AC-07 points to Settings for the cutoff when the settings cannot be read`, `AC-07 asks for a track first when there is none`, `AC-07 shows a refusal to read a unit the admin does not manage` | pass |
| AC-43 | `RulesScreen AC-43 shows a ward's own, inherited and locked rules` | pass |
| AC-43 | `Rules.qa AC-43/a link with a track and a unit opens that unit's rules directly` | pass |
| AC-43 | `Rules.qa AC-43/a value inherited from the unit directly above names that unit` | pass |
| AC-44 | `RulesScreen AC-44 shows every rule of the first track at the root, from the Nursing defaults`, `AC-44 starts a track from the Medicine defaults`, `AC-44 shows the rules in Thai` | pass |
| AC-44 | `Rules.qa AC-44/a track on the Medicine defaults shows every Medicine value and severity` | pass |
| AC-44 | `Rules.qa AC-44/another track: choosing it asks for that track's rules and keeps it in the URL` | pass |
| AC-44 | `Rules.qa AC-44/a refused switch of defaults shows the refusal and keeps the Nursing values` | pass |
| AC-44 (server) | `TestAC44EveryDefaultOverTheAPI/*`, `TestAC44TheDefaultsOfANewOrganisation/*`, `TestAC44QAEveryDefaultOfEachProfile`, 0018 migration cases | pass |

**What the removed VEIN-040 tests proved, and where it stands now:**
- **Edit controls and the 12-row read-only table:** these are dropped on purpose (open question 10, plan D15). The screen now has a control to switch defaults, and VEIN-080 adds editing. Nothing here needs replacing.
- **The cutoff row shows the value saved in Settings (36 h or 48 h), not a fixed 24:** the developer's tests serve only 24, so a hard-coded 24 would still pass them. This proof was lost. It is restored by `AC-07/the cutoff row shows the hours saved in Settings, not a fixed 24` (36 h) and by the Thai test (48 ชม.).
- **The Thai rules page and its Thai link to Settings ("ตั้งเวลาปิดการแลกเวรที่การตั้งค่า"):** this proof was lost. It is restored by `AC-07/rules in Thai: ...`.
- **Every Medicine value:** the developer's tests check only Medicine's 8 h rest, so 24 h duty and 80 h in 7 days were no longer proven. This proof was lost. It is restored by `AC-44/a track on the Medicine defaults shows every Medicine value and severity`.
- **"Set in Settings" when the settings cannot be read:** this is still covered by the developer's `AC-07 points to Settings for the cutoff when the settings cannot be read`.
- **The AC-08 below-root note:** this test keeps its Settings half and still passes.

The ticket also promises "any track's rules at any unit". The developer's tests use only one track and never open the screen from a URL that already names the track and unit. My tests for another track and for such a link cover both.

**Regressions:** None

**Coverage check:** Check: PASS

**Line coverage (Go, reported, not a gate):** cmd/vein-api 98.1%, audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 87.9%, line 81.8%, names 100.0%, notice 74.3%, org 94.0%, people 91.3%, rbac 79.2%, roster 84.5%, rosterimport 90.1%, rules 94.2%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.2%, track 95.2%.

**Note for the product owner (does not block):** an Org Admin below the root who opens /admin/rules without a unit in the URL first gets the root's rules. That request is refused, so they see an error and no table until they pick their own unit. This follows the plan ("without them, the first track and the root"), and the developer's test `AC-07 shows a refusal to read a unit the admin does not manage` accepts it. Opening at the admin's own unit would be friendlier.

I committed only the new test file and pushed nothing.


## Feedback

### Round 1

QA verdict: PASS (881a6f6). QA restored three proofs that were lost when VEIN-040's tests were removed. The code review raised five findings, and three of them are blocking.

**Blocking**
1. `?track=` and `?unit=` are used without checking them. A bookmarked link to a deleted track, or an edited unit, leaves a dead page and a select that does not match. If the param is not in the loaded list, fall back to the first listed id, as RosterScreen does.
2. Tracks, units and rules show no loading state. On a slow load, switching unit looks like "no rules". Show `app.loading` as the neighbouring screens do, using `isLoading` for the rules query.
3. The track defaults select appears at every unit, but the server allows the change only at the root. A ward admin gets a 403 and the select snaps back. Show the select only at the root, and add a test for a non-root unit.

**Ride-along**
4. If the API sends no limit, show it as '—' instead of 0.
5. If the source unit is not in the units list, fall back to its id instead of ''.

**Non-blocking, recorded for the story review**
- An Org Admin below the root who opens /admin/rules with no unit in the link sees the root's refusal first. This follows the plan, but opening at the admin's own unit would be friendlier.

### Round 2 verification

- Commit 46e5b6c fixes all three blocking items and both ride-alongs. QA's file is unchanged since 881a6f6, and only web files changed.
- `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` all passed.
- Coverage `--ticket VEIN-079 --check`: pass 3, Check: PASS.
- Done in round 2.

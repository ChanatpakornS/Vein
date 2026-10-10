---
id: VEIN-079
title: Show a track's rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 7)
acs: [AC-44, AC-43, AC-07]
deferred: []
depends_on: [VEIN-078]
status: qa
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


## QA

Pending.

## Feedback

None yet.

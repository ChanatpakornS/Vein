---
id: VEIN-080
title: Change, lock and clear rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 8)
acs: [AC-43]
deferred: []
depends_on: [VEIN-079]
status: qa
---

# VEIN-080 — Change, lock and clear rules in the browser

## Goal

An Org Admin changes, locks and clears any rule not locked above, to the minute.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-43 | In the browser | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-7-open-questions-defaults.md).
- `RuleForm.tsx`: hours and minutes for rest, duty and week; a count for days and trades; up to 10 quota lines; severity or On; a Lock checkbox. "Use the value from above" only where the unit has its own row. The heading takes focus when the form opens; refusals are shown.
- Size M. The full steps and verified code are in the plan, Task 8.

## Implementation

### Round 1

Admins can now change, lock and clear rules from the rules screen. All web checks passed, and the work is committed as `a600e2f`.

**Commits:** `a600e2f` VEIN-080 feat: change, lock and clear rules at a unit

**Files:**
- /home/user/Vein/src/web/src/screens/RuleForm.tsx (new)
- /home/user/Vein/src/web/src/screens/RuleForm.test.tsx (new)
- /home/user/Vein/src/web/src/screens/RulesScreen.tsx
- /home/user/Vein/src/web/src/api/rules.ts (adds the `RuleChange` type, `useSetRule` and `useClearRule`)
- /home/user/Vein/src/web/src/i18n/en.json
- /home/user/Vein/src/web/src/i18n/th.json

**Checks:** all run this round, from `src/web`:
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api && pnpm build` → exit 0.
  - Prettier found no files to fix and lint and typecheck were clean.
  - Vitest: 47 files and 621 tests passed.
  - `check:api` found `schema.ts` up to date.
  - The build compiled and the export check passed.
- `pnpm vitest run src/screens/RuleForm.test.tsx` first failed all 11 tests for the expected reason (no "Change …" button). After the change all 11 passed.
- I did not touch the server, so I did not run the Go checks.

**Plan deviations:**
- **RulesScreen edits:** I made them against the code as VEIN-079 left it, not the plan's diff context. VEIN-079 had changed how the track and unit are taken from the URL and limited the defaults select to the root. The plan's changes went in otherwise unchanged:
  - a Change button whose name includes the rule, shown unless a unit above locked the rule;
  - changing the track or unit closes the form;
  - a hidden "Change" column header, an empty cell in the always-on rows, and `lockedAbove`.
- **Three tests beyond the plan's eight**, all named AC-43:
  - The VEIN-078 refusal `422 rule_field_invalid {field:'limit'}` shows "The rule's limit is missing, or this rule does not take it." and keeps the form open.
  - The days rule sends exactly `{severity, limit, locked}`.
  - Changing the unit closes the form.
- **`rule_field_invalid` in the UI:** VEIN-078 had already added its text in English and Thai, and the existing `ErrorMessage` shows it with `params.field`. So the UI needed no new code, only the test. The form always sends every field the rule uses, nothing else, and `locked`: `{severity, limit, locked}`, `{severity, quotas, locked}` or `{on, locked}`.
- **`schema.ts`:** used as it stands. Its `RuleChange` type already has `locked` required.
- **Order of checks:** I ran `check:api` before `build`, as you listed them; the plan runs it after. This has no other effect.
- No packages added.

**Not done:**
- Possible follow-up, outside this ticket: `rule_field_invalid` shows the API field name as is (for example "limit"), in Thai as well. Translating the field names would be a small separate ticket.


## QA

Pending.

## Feedback

None yet.

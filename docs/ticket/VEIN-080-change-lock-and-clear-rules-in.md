---
id: VEIN-080
title: Change, lock and clear rules in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-7-rule-engine.md (Task 8)
acs: [AC-43]
deferred: []
depends_on: [VEIN-079]
status: done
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


### Round 2

All three blocking items and ride-alongs 4–9 are fixed and committed in one commit. QA's acceptance tests pass unchanged, so nothing was held back and no `vein080_held.diff` was written.

**Commits:** `097bcd6` VEIN-080 fix: keep rule refusals, check limits and quotas, confirm a locked clear

**Files:**
- /home/user/Vein/src/web/src/screens/RuleForm.tsx
- /home/user/Vein/src/web/src/screens/RulesScreen.tsx
- /home/user/Vein/src/web/src/screens/RuleForm.test.tsx
- /home/user/Vein/src/web/src/i18n/en.json (10 new `rules.form.*` keys)
- /home/user/Vein/src/web/src/i18n/th.json (the same 10 keys in Thai)

**Checks:** all run this round, from `src/web`:
- `pnpm format:check` → exit 0, every file matches Prettier
- `pnpm lint` → exit 0, nothing reported
- `pnpm typecheck` → exit 0
- `pnpm test` → exit 0, 48 files and 653 tests passed, QA's `RuleForm.acceptance.test.tsx` included
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0
- Tests first: before the fix, the 16 new tests failed for the expected reasons (no alert, no confirmation, no form name, `max` still set, wrong focus, Cancel still enabled, empty codes still sent). After the fix they all pass.
- I did not touch the server, so I did not run the Go checks.

**Feedback addressed:**
1. **409 `rule_locked` never seen** → `RulesScreen` now owns `useSetRule` and `useClearRule`. While the form is open it passes the error in. When a refetch closes the form because a unit above locked the rule, the screen shows the same `ErrorMessage` itself and gives it focus. Opening a form, Cancel, and changing the track or unit clear any old error. My existing 409 test still covers the case where the form stays open. A new test makes the GET return the rule locked at Medicine after the 409: the form closes and the alert stays, with focus.
2. **Limit total not checked** → the form checks the total in minutes against `rule.min` and `rule.max` and shows a field message, for example "This value is outside the rule's range. It goes from 0 h 1 min to 48 h." The days and trades counts get the same check. Minutes outside 0–59 have their own message. The hours `max` is left off when `rule.max` is absent. The form is now `noValidate`, so these JS checks always run. The `min`, `max` and `required` attributes stay, so QA's attribute assertions still hold.
3. **Quota lines not checked** → empty codes are dropped after splitting. Save is refused, with a message, when:
   - there are no lines ("Add at least one line.");
   - a line has no codes, more than 4 codes, or a repeated code;
   - a line's days are blank or outside 0–31.
4. **Clear a locked row** → a confirmation appears only when `rule.own.locked` is true. It says the lock goes too, offers "Remove the value and the lock" and "Keep it", and takes focus. An unlocked row still clears at once; QA's "refused clear" test depends on that and passes.
5. **Focus on close** → focus returns to the row's Change button after Save, Clear or Cancel. Removing a quota line moves focus to the line that takes its place, or to "Add a line" if there is none. Lines now have stable ids instead of index keys.
6. **Accessibility** → the form has `aria-labelledby` pointing at the heading. Hours and minutes sit in a fieldset with the legend "Limit, in hours and minutes". Fields carry `aria-invalid`, and fields in error also get `aria-describedby` pointing at their message.
7. **Blank field turned into 0** → a blank field now stays blank (`NaN` in state) and is refused with "Enter a value." `whole()` is gone.
8. **Controls live during a request** → Cancel, Add a line, Remove line N and the confirm button are disabled while a request is in flight.
9. **Locked own row untested** → a new test opens a rule the unit itself locked, finds Lock checked, and checks that Save sends `locked: true`.

**Plan deviations:**
- `RuleForm` props changed from `{trackId, unitId, rule, onDone}` to `{rule, error, busy, onSave, onClear, onCancel}`, because the mutations moved to `RulesScreen` for item 1.
- `hoursOf` moved from `RulesScreen.tsx` to `RuleForm.tsx` and is exported, so the range message can use it. Importing it the other way round would have made a circular import.
- A validation message that appears after Save is pressed is shown with `role="alert"`.
- QA's test "a limit out of range is refused with its text" (0 h 0 min) now passes on the browser's own message, which contains "This value is outside the rule's range.". The server is no longer called in that test. The assertion is unchanged and passes.
- I renamed nothing in QA's tests. In my own file, I kept the old 409 test (form stays open) and added the new locked-above case beside it.

**Not done:**
- Carried over as a non-blocking follow-up: `rule_field_invalid` still shows the raw API field name, in Thai as well.
- Quota days are still bounded at 31 in the client (`maxQuotaDays`), because the API does not send that bound.

## QA

### Round 1

**Verdict:** PASS

**Commands:**
- `cd src/web && pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm build` → exit 0
- `pnpm test:json` → exit 0. 636 tests in 158 suites: 636 passed, 0 failed, 0 skipped, 0 todo. The report is at /home/user/Vein/src/web/test-results/vitest.json.
- `cd src/server && gofmt -l .` → no files listed
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` (Postgres at 127.0.0.1:55432) → exit 0, all 20 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-080 --check --list-tests` → exit 0

**Tests added:** 15 tests, all under `AC-43 QA: change, lock and clear rules in the browser`, in /home/user/Vein/src/web/src/screens/RuleForm.acceptance.test.tsx, commit `7427241`. Only that one test file was committed. Nothing was pushed and no packages were added.

| AC | Tests | Result |
|---|---|---|
| AC-43 | Developer: 11 tests in `src/web/src/screens/RuleForm.test.tsx` (`AC-43 changing a rule at a unit …`) | pass |
| AC-43 | `AC-43/a rule the unit itself locked can still be changed there, and unlocked` (Lock starts checked; unchecking sends `{severity, limit, locked:false}`) | pass |
| AC-43 | `AC-43/at the root, a rule the root locked can be changed` | pass |
| AC-43 | `AC-43/a value inherited from a unit above, unlocked, starts the form and is saved as the unit's own` (9 h 59 min → limit 599; no "Use the value from above") | pass |
| AC-43 | `AC-43/the 7-day maximum is set to the minute, up to 168 hours` (167 h 59 min → 10079; hours max 168, minutes max 59) | pass |
| AC-43 | `AC-43/rest and duty take at most 48 hours in the hours field` | pass |
| AC-43 | `AC-43/a trade quota of 0, which forbids trading, is sent as 0` (field allows 0 to 100) | pass |
| AC-43 | `AC-43/days in a row are bounded 1 to 31` | pass |
| AC-43 | `AC-43/the shift-type quota takes at most 10 lines` (Add is disabled at 10; all 10 lines are sent) | pass |
| AC-43 | `AC-43/removing a quota line leaves it out, and codes are trimmed` | pass |
| AC-43 | `AC-43/a toggle that is on is turned off and locked` (`{on:false, locked:true}` only) | pass |
| AC-43 | `AC-43/a toggle a unit above locked offers no change` | pass |
| AC-43 | `AC-43/a limit out of range is refused with its text, and the form stays open` (422 `rule_limit_invalid`) | pass |
| AC-43 | `AC-43/a refused clear is shown, and the form stays open` (DELETE 403) | pass |
| AC-43 | `AC-43/cancel sends nothing` | pass |
| AC-43 | `AC-43/changing the track closes the form` | pass |
| AC-43 (server side: nearest unit wins, ancestor lock, stricter of shift unit and home unit) | `internal/rules` `TestAC43*` and the httpapi tests from VEIN-075 to VEIN-079 | pass |

The PUT contract was checked against openapi.json `RuleChange`. Each test asserts the whole request body, so the form sends every field the rule uses, plus `locked`, and nothing else:
- rest, duty, week, days and trade quota send `{severity, limit, locked}`;
- the shift-type quota sends `{severity, quotas, locked}`;
- the two toggles send `{on, locked}`.

**Regressions:** None

**Coverage check:** `Check: PASS`. AC-43 shows 312 tests passing: 0 partial, 0 failed, 0 skipped, 0 missing.

**Line coverage:** not measured. The run used the command you gave, which leaves out `-cover`.

Things I noticed that do not block the ticket:
1. The hours field's maximum is the whole hours only, 48 for rest and duty and 168 for the 7-day maximum. So 48 h 59 min passes the browser's own check, and only the server refuses it, with `rule_limit_invalid`. That refusal is shown correctly.
2. The developer already noted this one: the `rule_field_invalid` message shows the raw API field name, such as "limit", and does so in Thai too.


## Feedback

### Round 1

QA verdict: PASS (7427241, 15 tests). The code review raised 9 findings. Three are blocking, because the form either loses a refusal or sends a body that it could have caught.

**Blocking**
1. The 409 `rule_locked` message is never seen (review 3). The refetch makes the rule locked-above, which unmounts the form and its error with it. Move the set and clear errors into RulesScreen so the message stays after the form closes. Make the test's GET return the locked rule after the 409.
2. The limit total is not checked against the rule's bounds (review 1). 0 h 0 min, or 48 h 30 min, passes the browser. Check the total in minutes against `rule.min` and `rule.max`, and show a field message. Do not set max={0} when `rule.max` is absent.
3. The quota lines are not checked (review 2). Drop empty codes after splitting. Block Save and show a line message when there are no lines, more than 4 codes, or a repeated code.

**Ride-along**
4. "Use the value from above" asks for confirmation first when the unit's own row is locked, and says the lock goes too (review 4). An unlocked row still clears straight away.
5. Return focus to the row's Change button when the form closes, and to a sensible control after a quota line is removed (review 5).
6. Name the form with `aria-labelledby`, wrap hours and minutes in a fieldset with a legend, and set `aria-invalid` on fields in error (review 6).
7. A blank required field is refused rather than turned into 0 (review 7).
8. Disable Cancel and the line controls while a request is in flight (review 9).
9. Add a test that a unit's own locked rule opens with Lock checked and saves `locked: true` (review 8).

**Non-blocking, recorded**
- `rule_field_invalid` shows the raw API field name, in Thai too. A follow-up could translate the field names.

### Round 2 verification

- Commit 097bcd6 fixes all three blocking items and ride-alongs 4 to 9. QA's file is unchanged since 7427241.
- `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` all passed.
- Coverage `--ticket VEIN-080 --check`: pass 1, Check: PASS.
- Carried to the story review: `rule_field_invalid` names the raw field, and quota days are bounded at 31 on the client.
- Done in round 2.

---
id: VEIN-108
title: Choose the digest and download my data in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 10)
acs: [AC-47, AC-49, AC-61]
deferred: []
depends_on: [VEIN-107]
status: done
---

# VEIN-108 — Choose the digest and download my data in the browser

## Goal

The person's side in the browser (D15).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |
| AC-49 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |
| AC-61 | Task 10 of plan 9 | AC-61 manager export and erase → Task 12 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 10.

- **`/account`** (`AccountScreen`): opt in to the daily digest, pick its
  time, or opt out (AC-49); download everything Vein holds about you as a
  JSON file (AC-61). `browser.saveText` saves text in UTF-8.
- **The dashboard** gains links only, in its own style (`AccountLinks`):
  My account, and the audit log for whoever holds `audit.view`.
- **Notices**: a reminder reads as one and leads to its shift (AC-47); a
  digest says how many open shifts it names and leads to Open for me
  (AC-49). The trade notices' QA test lists the reminder among the kinds
  that lead to a shift.

- **Carried from the UI thread (PR #7):** 8 phone e2e checks in `src/web/e2e/phone.spec.ts` and `qa.spec.ts` fail on this branch, because their API mocks do not answer the trades calls added in Plan 8 (for example `/open-shifts`, `/my-trades`, `/approvals`). Add the missing mocks first, so all of `pnpm test:e2e` passes (42 checks on the UI thread's branch), then add mocks for this ticket's new calls.

- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

### Round 1

**Commits:** `0a0a91c` VEIN-108 feat: choose the digest and download my data in the browser

**Files:**
- New: /home/user/Vein/src/web/app/(member)/account/page.tsx, /home/user/Vein/src/web/src/api/account.ts, /home/user/Vein/src/web/src/components/AccountLinks.tsx, /home/user/Vein/src/web/src/screens/AccountScreen.tsx, /home/user/Vein/src/web/src/screens/AccountScreen.test.tsx, /home/user/Vein/src/web/src/components/NoticeDelivery.test.tsx
- Changed: /home/user/Vein/src/web/src/api/notices.ts, /home/user/Vein/src/web/src/browser.ts, /home/user/Vein/src/web/src/browser.test.ts, /home/user/Vein/src/web/src/components/Notices.tsx, /home/user/Vein/src/web/src/screens/HomeScreen.tsx, /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json, /home/user/Vein/src/web/e2e/phone.spec.ts
- Held, not committed (QA file): /home/user/Vein/src/web/src/screens/OpenForMe.qa.test.tsx. The diff is saved to /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein108_held.diff.

**Checks** (all run this round, in src/web, with the held QA change in the working tree):
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json` → exit 0. Vitest: 57 files and 837 tests pass.
- `pnpm build` → exit 0. The route list includes `/account`.
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 43 passed. Before the fix it was 8 failed and 34 passed.
- `ac_coverage.py --ticket VEIN-108` with the vitest and playwright results → AC-47, AC-49 and AC-61 all pass.
- No Go was touched, so I ran no Go checks. `openapi.json` did not change, so I did not run `gen:api`; `check:api` passes.

**Plan deviations:**
- **e2e mocks:** only `phone.spec.ts` was failing; `qa.spec.ts` already passed and is unchanged. Its 8 failures were missed calls to `GET /open-shifts`, `GET /my-trades` and `GET /shifts/{id}/trade`. I added mocks for those (no listings, nothing to release) and `GET /digest` (opted in at 07:30). I also added one new e2e check: "AC-12 my account fits a 360 px phone in Thai (AC-49, AC-61)". It taps the dashboard's บัญชีของฉัน link, so the total is 43 rather than 42.
- **`PersonalData` now has a required `decisions` field** (added since the plan). The test fixture includes `decisions: []`.
- **Opting out sends `{subscribed:false}` with no `sendAt`**, matching the current API. The time field is required only when opting in. `useSetDigest` takes the `SetDigest` type.
- **Status line:** it reads from the PUT response (`setDigest.data`), not the refetched GET, so it cannot show stale data.
- **Colours:** `globals.css` on this branch is only `@import 'tailwindcss';`, so it defines no role tokens. The new screen uses role classes only: `bg-primary`, `text-primary-foreground` and `border-primary` on Save; `border-input` and `bg-background` on the time field and the download button; `text-muted-foreground` on the explanation text. I checked the built CSS: Tailwind generates none of these today. Until PR #7's tokens land, the buttons and field show a plain currentColor border and no fill.
  - The new code (AccountScreen, AccountLinks) has no raw colour.
  - I dropped the plan's `border-slate-400`, `bg-slate-800`, `text-white` and `text-green-800`.
  - Raw colours the account screen still shows come from existing shared code I did not change: `ErrorMessage`'s `text-red-700` and `Notices`' `text-slate-600`.
- **Tests beyond the plan:**
  - The dashboard test now waits for the session before asserting there is no Audit log link. As written in the plan it could pass before the session loads.
  - A new test checks that someone holding `audit.view` gets the Audit log link to `/audit`.
  - A `browser.saveText` test, "AC-61 saves text in UTF-8, Thai and all", is in browser.test.ts.
- **Comment wrapping:** I re-wrapped the plan's comment text in HomeScreen.tsx and notices.ts.

**Not done:**
- **Held QA change:** `OpenForMe.qa.test.tsx` needs the plan's change in the "Trade notices QA" describe:
  - add `'trade.reminder'` to `kinds` (new line 449);
  - replace `const english = Object.values(en.notices.kinds)…` (old line 459) with the `[en.notices.kinds.trade, en.notices.kinds.shift]` list (new lines 460-463).

  Without it, "in en" fails: the new reminder and digest words are in `en.notices.kinds` but are not among the notices that test renders. The committed tree therefore fails that QA test until the held diff is applied; I ran every check with it applied.
- **`/audit` page:** the Audit log link points to `/audit`, which is Task 11's page and does not exist yet.
- **`fetchPersonData`:** `account.ts` includes it as the plan gives it, but nothing uses it until Task 12.


### Round 2

All 4 blocking items and all 4 ride-along items are fixed and committed, and every check passes. I changed no QA file, so there is no held diff. Two fixes differ from what the review asked for (see Plan deviations).

**Commits:** `6062c96` VEIN-108 fix: digest save, time field, download errors and uncounted digest

**Files:**
- /home/user/Vein/src/web/src/screens/AccountScreen.tsx
- /home/user/Vein/src/web/src/api/account.ts
- /home/user/Vein/src/web/src/components/Notices.tsx
- /home/user/Vein/src/web/src/screens/AccountScreen.test.tsx
- /home/user/Vein/src/web/src/components/NoticeDelivery.test.tsx
- /home/user/Vein/src/web/src/browser.test.ts
- /home/user/Vein/src/web/e2e/phone.spec.ts

**Checks** (all run this round, in src/web, on the tree that was committed):
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json` → exit 0. Vitest ran 853 tests: 853 passed, 0 failed, 0 pending.
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 43 passed.
- Before writing any fix, I ran the 8 new unit tests and saw each fail for the expected reason.

**Feedback addressed:**
- **B1 (save error leaves the button disabled)** → the download now uses `fetchMyData().then(save).catch(setError)`, so an error thrown while saving the file shows an alert and enables the button again. Test: "AC-61 says so when the file cannot be saved".
- **B2 (old setting shown after a save)** → `useSetDigest` is now its own `useMutation`. On success it writes the PUT answer into the digest query's cache, with no reload to wait on. A refusal still reloads the digest. Tests: "AC-49 shows the saved setting while the digest has not reloaded" (the reload never answers) and "AC-49 keeps the saved setting when the digest cannot be reloaded" (the reload answers 500).
- **B3 (time field editable while opted out)** → the time field is disabled while the box is unchecked. Test: "AC-49 the time cannot be changed while opted out".
- **B4 (digest with no count reads "0 new open shifts")** → in `Notices.tsx`, a `digest.daily` notice whose count is not a number shows `notices.other`. It still leads to Open for me. Test: "AC-49 a digest with no count reads as a notice, not as none".
- **R4 (status region and save error)** → a `<div aria-live="polite">` is now always in the form, and the `role="status"` line appears inside it once there is something to say. The save error has an id, and the time field names it in `aria-describedby`. Tests: "AC-49 the saved setting is told in a live region already in the page" and "AC-49 a refused time describes the time field".
- **R7 (phone e2e notices)** → the phone notifications mock adds a `trade.reminder` notice and a `digest.daily` notice with count 12 (unread is now 3). The dashboard check asserts that both long Thai lines are visible, and the existing 360 px overflow check covers them.
- **R7 (fake timers)** → the `saveText` test in `browser.test.ts` uses fake timers and checks that the object URL is dropped after `revokeAfterMs`.
- **R7 aside (UTC date in the file name)** → `dataFileName` now takes the date in `Asia/Bangkok` (new constant `exportZone`, using `dateAt`). Test: "AC-61 names the file for the day it is in Bangkok", with `2026-11-11T18:30Z` and `2026-11-12T16:59:59Z`, both named 2026-11-12.

**Plan deviations:**
- **R4, the live region:** the review asked for the `role="status"` element itself to be in the page before it has text. QA's test "AC-49 a person already opted in changes only the time" does `expect(await screen.findByRole('status')).toHaveTextContent(...)`. An always-present empty status would be found at once and fail that test. So I keep the status line appearing on save, inside an always-present `aria-live="polite"` wrapper, and the QA file stays unchanged.
  - The cost: the live regions are nested, so some screen readers may read the message twice.
  - If you want the literal fix, two QA lines need to change to a `waitFor`: the `findByRole('status')` assertion in that QA test, and the same pattern in my own tests.
- **B2, no reload after a save:** the review asked to write the PUT answer into the cache before clearing the edit. On top of that, a successful save no longer reloads the digest at all, because the PUT answer is the setting the API holds. Only a refusal reloads. This differs from the shared `useChange`, which always reloads and waits for it; with that, a reload that never answers would keep the Save button disabled.

**Not done:** None.

I did not edit the docs/ticket file (it is still uncommitted) and pushed nothing.

## QA

### Round 1

**Verdict:** PASS

The full web suite and e2e pass with nothing skipped, and the coverage check passes. I committed one new QA test file plus the held change to `OpenForMe.qa.test.tsx`.

**Commands** (in src/web unless noted)
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0. Vitest ran 845 tests: 845 passed, 0 failed, 0 pending.
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0. 43 expected, 0 unexpected, 0 skipped, 0 flaky.
- From the repo root: `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --results src/web/test-results/playwright.json --ticket VEIN-108 --check --list-tests` → exit 0. Postgres at 127.0.0.1:55432 was already up. The script also ran `go test -json ./...` in src/server; no listed test was failed or skipped.

**Held QA change:** I reviewed the change to `/home/user/Vein/src/web/src/screens/OpenForMe.qa.test.tsx`, kept it unchanged and committed it.
- It adds `trade.reminder` to the kinds that must lead to their shift. That makes the test stronger, and it is what the story asks: a reminder links to the vein detail.
- It limits the English words checked to `notices.kinds.trade` and `notices.kinds.shift`. That is correct, because a digest notice names no single shift and its text is a count template (`{{count}} new open shifts…`), so that test can never render it.
- Nothing is lost by this: the digest words are checked in `NoticeDelivery.test.tsx` and in my new singular-count test.

**Tests added:** commit `824a4d9` ("VEIN-108 test: acceptance tests for AC-47, AC-49, AC-61"), in the new file `/home/user/Vein/src/web/src/screens/AccountScreen.qa.test.tsx`:
- `AC-47 a reminder to a routed approver leads to the vein detail, not the queue`
- `AC-49 a digest naming exactly one shift reads in the singular`
- `AC-49 a person already opted in changes only the time` (sends exactly one PUT, `{subscribed:true, sendAt:'21:15'}`)
- `AC-49 a person not opted in sees the default time, 18:00, in Thai`
- `AC-61 each download reads the data afresh` (two clicks make two GET /my-data calls; the second file holds the new data)
- `AC-61 staff ID %s is saved as a safe file name`, three cases: `A0001`, Thai `พย-001`, and `../N 01/x`, which becomes `vein-data----N-01-x-2026-11-12.json`

| AC | Tests | Result |
|---|---|---|
| AC-47 | `NoticeDelivery.test.tsx` "AC-47 a reminder before the cutoff leads to its shift"; "AC-49 says it in Thai" (it includes the reminder); `AccountScreen.qa.test.tsx` "AC-47 a reminder to a routed approver leads to the vein detail, not the queue"; `OpenForMe.qa.test.tsx` "Trade notices QA … in en / in th" (includes `trade.reminder`) | pass |
| AC-49 | `AccountScreen.test.tsx`: opts in at a time of their choosing / opts out / says why a time is refused / the dashboard leads to the account / the dashboard leads whoever may read the audit log to it too; `NoticeDelivery.test.tsx`: a digest says how many shifts it names and leads to Open for me / says it in Thai; `AccountScreen.qa.test.tsx`: singular digest / changes only the time / default 18:00 in Thai; `phone.spec.ts` "AC-12 my account fits a 360 px phone in Thai (AC-49, AC-61)" | pass |
| AC-61 | `AccountScreen.test.tsx`: saves everything Vein holds about them as JSON / says so when the data cannot be read; `browser.test.ts` "AC-61 saves text in UTF-8, Thai and all"; `AccountScreen.qa.test.tsx`: each download reads the data afresh / the three safe-file-name cases; `phone.spec.ts` "AC-12 my account fits a 360 px phone in Thai (AC-49, AC-61)" | pass |

AC-61 in this ticket covers only the person's own export. Manager export and erase are deferred to Task 12, as the ticket says.

**Regressions:** None. The 8 phone e2e failures carried over from PR #7 are fixed; all 43 e2e checks pass.

**Coverage check:** `Check: PASS`. Summary: pass 3 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0.

**Line coverage:** I did not measure it. The web suite has no coverage script, and this ticket changes no Go, so I did not run `go test -cover`.

**Not blocking:**
1. The Audit log link on the dashboard goes to `/audit`, which does not exist until Task 11.
2. The colour role classes (`bg-primary`, `border-input` and the rest) produce no CSS on this branch until PR #7's theme tokens land, so the Save button has no fill for now. The developer noted both.

I left the docs/ticket change uncommitted and pushed nothing.


## Feedback

### Round 1

QA verdict: PASS. `824a4d9` adds `AccountScreen.qa.test.tsx` and commits the held `OpenForMe.qa.test.tsx` change, which QA reviewed and kept. All 43 e2e checks pass, so the 8 carried phone failures are fixed. The code review found 7 items: 4 block this ticket, 4 smaller points ride along, and 3 are not taken.

**Blocking**
1. Review 1: an error thrown while saving the file (inside the success callback) is unhandled, so the download button stays disabled with no message. Use `.then(...).catch(...)` so it reaches the error state, and test a throwing `saveText`.
2. Review 2: after a successful save the form shows the old setting until the refetch returns, and keeps it if the refetch fails. Write the PUT response into the digest query's cache before clearing the edit, and test it with a refetch that has not returned.
3. Review 3: the time field stays editable while opted out, and the time typed there is silently dropped. Disable it while the box is unchecked.
4. Review 5: a digest notice with no count reads "0 new open shifts". Without a numeric count, show the generic notice text.

**Ride along**
- Review 4: render the `role="status"` region before it has text, and link the save error to the time field with `aria-describedby`.
- Review 7: add a reminder and a digest notice to the phone e2e notifications mock, so the long Thai lines are checked at 360 px.
- Review 7: use fake timers in the `saveText` test in browser.test.ts.
- Review 7 (aside): `dataFileName` takes the UTC date, so an export in Bangkok before 07:00 is named for the previous day. Use the Bangkok date, as `datefmt` does on the server.

**Not taken**
- Review 6: raw palette classes in shared code this ticket did not write (`Notices`, `HomeScreen`, `ErrorMessage`). They are mapped at the PR #7 merge, and recorded for the story review.
- Review 7: `/audit` has no page until VEIN-109, the next ticket.
- Review 7 (aside): a failed GET /digest hides the form with no retry; reloading the page retries. Recorded.

For the story review: the role classes produce no CSS on this branch until PR #7's theme lands, so the account screen's buttons have no fill until then.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's files pass unchanged, so QA was not re-run. The orchestrator checked commit `6062c96`:
- `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` passed in src/web.
- The developer's `pnpm build` and all 43 e2e checks passed on the committed tree.
- The VEIN-108 coverage check passes with the vitest and Playwright results.

For the story review:
- The save status sits inside an always-present `aria-live` wrapper rather than being an always-present `role="status"`, to keep QA's test unchanged; some screen readers may read it twice.
- A successful digest save takes the PUT answer and does not reload; only a refusal reloads.
- The account screen's role classes have no CSS on this branch until PR #7's theme lands.

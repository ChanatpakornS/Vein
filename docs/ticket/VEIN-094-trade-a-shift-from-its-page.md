---
id: VEIN-094
title: Trade a shift from its page
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 13)
acs: [AC-21, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52]
deferred: []
depends_on: [VEIN-093]
status: done
---

# VEIN-094 — Trade a shift from its page

## Goal

The vein detail gains a trade panel, for a published shift.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | Task 13 of plan 8 | — |
| AC-25 | Task 13 of plan 8 | — |
| AC-26 | Task 13 of plan 8 | — |
| AC-27 | Task 13 of plan 8 | — |
| AC-28 | Task 13 of plan 8 | — |
| AC-29 | Task 13 of plan 8 | — |
| AC-30 | Task 13 of plan 8 | — |
| AC-41 | Task 13 of plan 8 | — |
| AC-52 | Task 13 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 13.

- **`api/trades.ts`**: `useTrade` and the five changes. Every change
  reloads trading's queries, the listing views and the notices, so a
  refusal such as `already_decided` shows the panel as it now is (AC-52).
- **`TradePanel`**: the holder releases, with the on-top field and a
  reason where the toggles ask (AC-26), cancels (AC-30) and picks from the
  requests shown with ✅, ⚠️ or 🔶 (AC-29); anyone else sees their own
  results first (AC-28), a greyed Request when a check blocks (AC-25), and
  withdraws. A refusal shows in the reader's language, with the failing
  checks when it carries them (AC-41).
- **`RuleReport`**: an outcome with its symbol, and, expandable, every
  failing check with its limit and actual value, in hours where the
  measure is minutes.
- The detail shows the on-top amount (AC-21) and the trade actions in the
  history.

## Implementation

### Round 1

**Commits:** `57b6791` VEIN-094 feat: trade a shift from its page
**Files:**
- /home/user/Vein/src/web/src/api/trades.ts (new)
- /home/user/Vein/src/web/src/components/RuleReport.tsx (new)
- /home/user/Vein/src/web/src/components/TradePanel.tsx (new)
- /home/user/Vein/src/web/src/components/TradePanel.test.tsx (new, 20 tests, each named with its AC id)
- /home/user/Vein/src/web/src/test/trades.ts (new)
- /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx
- /home/user/Vein/src/web/src/screens/VeinDetailScreen.test.tsx (one assertion in a developer-written test, see deviations)
- /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json

**Checks:** (all run this round, in src/web)
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` → exit 0. 49 test files and 674 tests pass, and the static export builds.
- Go was not touched, so no Go checks were run.

**Plan deviations:**
- **`myReport` is absent while the caller has a live request (current API).** The withdraw test's fixture leaves `myReport` out. The panel shows "Your checks" only when `myReport` is present.
- **Request button only on an open listing.** Request shows only when the listing is open and the caller has no live request. The plan also showed a disabled Request on pending listings; the AC-52 test still passes with this change.
- **404 from the trade panel shows nothing.** When `GET /shifts/{id}/trade` answers 404 `not_found` (beyond reach), the panel renders nothing, with no alert. Covered by a test.
- **More history actions named.** The current VeinEvent contract also has `listing.picked`, `listing.reopened` and `request.declined`, so these get history texts alongside the plan's nine, in both languages.
- **Changed assertion in a developer-written test.** `VeinDetailScreen.test.tsx` (written in VEIN-093 by the developer, not QA) expected `listing.reopened` with an empty actor to read "Someone changed this shift". It now reads "Someone reopened the listing", and the assertion was updated to match. The fallback for an empty actor is still checked. The QA test `VeinDetail.qa.test.tsx` is unchanged and still covers the unknown-action fallback.
- **`reportOf` no longer casts unknown data with `as`.** Following the TS standards, it uses a type guard that checks the outcome and each result's rule, side and passed.
- **Small additions:**
  - A type-quota failure shows its codes.
  - The on-top field and the reason box carry the API's limits (100000 baht, 500 characters).
  - Starting a new change clears the previous refusal, so only the newest shows.
  - Focus moves to a refusal when it appears (`useFocusOnError`).
- **No Button, Card or Notice components on this branch.** The panel uses plain Tailwind classes like the existing screens. `globals.css` and the staff dashboard are untouched, and no packages were added.
- **No QA `*_qa_acceptance*` test was changed.** Nothing is held back and there is no held diff.

**Not done:** None. Possible follow-ups, outside this ticket:
- An eligibility failure shows only which check failed ("your rank is below the shift's minimum"), as the plan does, not its limit and actual value. The API gives IDs or levels there.
- A holder whose cutoff has passed sees "This shift is not offered for trade." beside "Trading stops at …" in the present tense.


### Round 2

**Commits:** `f51dba5` VEIN-094 fix: keep trade refusals when the listing goes, name eligibility values, wait for the session

**Files:**
- /home/user/Vein/src/web/src/components/TradePanel.tsx
- /home/user/Vein/src/web/src/components/RuleReport.tsx
- /home/user/Vein/src/web/src/components/TradePanel.test.tsx
- /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx
- /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json

**Checks:** (all run this round)
- In src/web: `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` → exit 0. 50 files and 708 tests pass, including all 20 QA tests in TradePanel.qa.test.tsx, and the static export builds.
- From the repo root: `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-094 --check` → exit 0. Check: PASS, 9 of 9 ACs pass (Postgres at 55432 was already up).
- Go was not touched, so no Go checks were run.

**Feedback addressed:**
- **Blocking 1 (QA AC-25):** `RuleReport` now takes a `names` prop (units, tracks and the shift's trackId), which `VeinDetailScreen` passes in. A failed eligibility check now reads `{{rule}}: {{check}} — {{actual}}, limit {{limit}}`. The values become names: rank level to the rank's name in the shift's track, track ID to the track's name, boundary or unit ID to the unit's name, and unit depth to "unit level N". Anything unknown shows as `?`. Thai and English both have the text. New tests cover track, boundary, level and the Thai text, and the QA test passes.
- **Blocking 2 (QA AC-52 and review 1):** The five changes, their refusal, the `ErrorMessage` and the refusal's `RuleReport` now all live in `TradePanel`, which stays mounted. `ListingView` and `ReleaseForm` get the `actions` and `busy` as props. QA's three AC-52 tests pass. A new test covers `already_listed` when the refetch now shows a listing.
- **Blocking 3 (review 2):** The panel renders only once `session.data` is loaded. Holder IDs are compared with `toLowerCase()` on both sides. New tests cover a delayed session (no requester view meanwhile) and an uppercase session ID.
- **Review 3:** A Request with no checks to explain the refusal now uses `aria-disabled`, with `aria-describedby` pointing to a new `trade.cannotRequest` hint, and clicks on it do nothing. Where a "Your checks" report is shown, the button stays `disabled`. QA's AC-25 test asserts `toBeDisabled()` in that case.
- **Review 4:** There is a `tabIndex={-1}` `role="status"` line in the panel. When a change succeeds, it shows `trade.done.{released,cancelled,picked,requested,withdrawn}` and takes focus. The loading line now has `role="status"`.
- **Review 5:** A refusal with no report uses scope `trade.noReport`, so `trade_blocked` without a report reads "A rule does not allow this trade." with no pointer to checks.
- **Review 6:** The release form's submit handler returns while a change is pending. A required reason of only spaces is now caught in the form: it shows "Please give a reason." as an alert, sets `aria-invalid`, focuses the field and makes no API call. QA's reason_required test still passes, now through this local check.
- **Review 7:** New tests cover:
  - a 401 `no_session` on a change: the session goes null and the panel is hidden
  - a 404 on withdraw: the alert shows and the panel refetches
  - a double submit of the release form and a double click on Request: one POST each
  - focus after success, for both Request and Release

  The developer-written eligibility test from round 1 was updated to the new wording.

**Plan deviations:**
- Where a report explains the refusal, Request keeps the native `disabled`, and `aria-disabled` is used only when no report is shown. This keeps QA's `toBeDisabled()` assertion valid and keeps the report as the explanation.
- The blank-reason check reuses the existing `error.reason_required` text.

No QA file was edited, nothing is held back, and there is no held diff.

**Not done:** None.

## QA

### Round 2

**Verdict:** PASS

Both round-1 findings are fixed. The full web suite passes with nothing skipped, and the coverage check passes. My 4 tests that failed in round 1 now pass.

**Commands:** (in /home/user/Vein/src/web, then the repo root)
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0: 50 files, 708 tests, 708 pass. The JSON report shows 0 pending and 0 todo.
- `pnpm build` → exit 0
- I ran `TradePanel.qa.test.tsx` together with `TradePanel.test.tsx` 3 more times → 54/54 pass each time, so not flaky.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-094 --check` → exit 0 (Postgres at 127.0.0.1:55432 was already up)

**Tests added:** None this round. I found nothing in the ACs that no test proves, so nothing new is committed. My round-1 file, /home/user/Vein/src/web/src/components/TradePanel.qa.test.tsx (commit `324f1ef`, 20 tests), is unchanged at f51dba5.

| AC | Tests | Result |
|---|---|---|
| AC-21 | `VEIN-094 QA trade panel > AC-21/no on-top row when the shift has no listing`, plus the developer's AC-21 tests | pass |
| AC-25 | `AC-25/a failed eligibility check shows its limit and actual value` (failed in round 1), `AC-25/every failing check is listed, the passing ones are not`, plus the developer's checks naming track, boundary, level and rank, and the Thai version | pass |
| AC-26 | `AC-26/on-top at the limit 100000 is sent as a whole number`, `AC-26/on-top field off sends no on-top amount`, `AC-26/a refused reason_required shows in the reader's words`, `AC-26/after release the panel reloads and shows the listing open`, plus the developer's blank-reason and double-submit tests | pass |
| AC-27 | `AC-27/no Offer button for a shift already listed` | pass |
| AC-28 | `AC-28/after requesting, Cat sees her live request and no second Request`, `AC-28/a picked requester can still withdraw before approval`, `AC-28/no Request on a pending listing for someone without a request`, plus the developer's double-click test | pass |
| AC-29 | `AC-29/a warning request has expandable rule detail`, plus the developer's tests for waiting on the session and for an ID in a different case | pass |
| AC-30 | `AC-30/after cancelling, the panel reloads and the listing is gone` | pass |
| AC-41 | `AC-41/Override allows the holder to pick`, `AC-41/a pick refused with trade_blocked shows the failing checks`, `AC-41/Thai holder sees a refused release in Thai`, plus the developer's test for a `trade_blocked` refusal that carries no report | pass |
| AC-52 | `AC-52/a pick after the requester withdrew says already decided and refreshes`, plus 3 tests that failed in round 1: `AC-52/a request on a listing just cancelled says already decided with the refreshed view`, `AC-52/a withdrawal after approval says already decided with the refreshed view`, `AC-52/the holder's cancel after approval says already decided with the refreshed view` | pass |

**How the round-2 changes meet the ACs:**
- **AC-25:** `RuleReport.tsx` now shows each eligibility failure's limit and actual value as names, using the organisation's units and tracks:
  - rank: the rank name at that level in the shift's track
  - track: the track name
  - boundary: the unit name
  - level: "unit level N"
- **AC-52:** the changes and their refusal now live in `TradePanel`. The `already_decided` alert stays on screen when the refreshed view no longer has a listing.
- `VeinDetailScreen.tsx` shows the panel only once the session has loaded, and compares the holder's ID ignoring case. The developer's tests cover both.

**Regressions:** None. All 708 tests pass, the developer's earlier tests included.

**Coverage check:** Check: PASS

**Line coverage:** not measured (the vitest run has no coverage reporter). No Go code changed in this ticket.

## Feedback

### Round 1

QA verdict: FAIL (324f1ef, 20 tests; 4 fail on production code). The code review found 7 items: 1 matches QA's AC-52 failure, 1 more blocks, and 5 ride along.

**Blocking**
1. QA AC-25: an eligibility failure shows which check failed but not its limit and actual value, though the API sends them (rank levels, unit depths, track IDs, unit IDs). Show both, turned into names (rank, track, unit) with the tracks and units the screen already loads. QA's test `AC-25/a failed eligibility check shows its limit and actual value` must pass.
2. QA AC-52 and review 1: when a conflicting action ends the listing (cancelled, approved), the refetch has no listing, `ListingView` unmounts with its mutations, and the `already_decided` alert never shows. Keep the mutations and their error in `TradePanel`, which stays mounted, and render the alert and any report there. QA's three AC-52 tests must pass.
3. Review 2: the holder view depends on the session, so while it loads (or if it fails) the holder sees the requester view. Render the panel only once the session has loaded, and compare IDs case-insensitively as the server does.

**Ride along**
- Review 3: a refused Request with no report to show is a plain disabled button with no reason. Use `aria-disabled` with a short hint (new `trade.cannotRequest` in Thai and English), keeping the "Your checks" report where it exists.
- Review 4: after a successful action, move focus to a status line that says what happened (one text per action, Thai and English), and give the loading line `role="status"`.
- Review 5: `trade_blocked` with no report says "see the checks below" over nothing; use a text scoped to the no-report case.
- Review 6: the release form ignores a second submit while pending and checks a whitespace-only reason locally when a reason is required.
- Review 7: add tests for a 401 and a 404 on a change, a double click while pending, and focus after success.

### Round 2

Verified by the orchestrator at `f51dba5`, with QA's round-2 report above (PASS; QA's four round-1 failures now pass). The three blocking items and the five ride-along items are fixed, with tests.

- In src/web, `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` and `build` all exit 0 (708 tests)
- `ac_coverage.py --ticket VEIN-094 --check` (QA's run): Check: PASS
- No Go code changed

No blocking items remain.

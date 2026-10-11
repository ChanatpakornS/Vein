---
id: VEIN-094
title: Trade a shift from its page
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 13)
acs: [AC-21, AC-25, AC-26, AC-27, AC-28, AC-29, AC-30, AC-41, AC-52]
deferred: []
depends_on: [VEIN-093]
status: qa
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


## QA

Pending.

## Feedback

None yet.

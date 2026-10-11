---
id: VEIN-095
title: Decide trades in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 14)
acs: [AC-32, AC-33, AC-36, AC-37, AC-38, AC-39, AC-40, AC-55]
deferred: []
depends_on: [VEIN-094]
status: qa
---

# VEIN-095 — Decide trades in the browser

## Goal

Four screens for approvers, each a page under `(member)` (D18).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-32 | Task 14 of plan 8 | — |
| AC-33 | Task 14 of plan 8 | — |
| AC-36 | Task 14 of plan 8 | — |
| AC-37 | Task 14 of plan 8 | — |
| AC-38 | Task 14 of plan 8 | — |
| AC-39 | Task 14 of plan 8 | — |
| AC-40 | Task 14 of plan 8 | — |
| AC-55 | Task 14 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 14.

- **`/approvals`**: the queue, each trade with who gives and who takes it,
  each vacancy with its requests, leading to the decision; a person who
  approves nothing is told so and asks the API nothing.
- **`/approvals/decide?listing=…`**: the shift, and each request rechecked
  with its results. Approve where every check passes or warns; only
  "Approve with override" where a check fails at Override, enabled with
  the Rule Override permission and a reason (AC-37); no approval where one
  blocks (AC-38); Reject with an optional reason (AC-39). An expiry says
  so (AC-55).
- **`/vacancies/new`**: unit, date, type and minimum rank, by default the
  lowest (AC-32); posted, it opens the shift.
- **`/shifts/reassign?id=…`**: the candidates with their results, a
  required reason, and "Reassign with override" where a check fails
  (AC-40). Inside the cutoff, the trade panel leads a person who may
  reassign there; the panel reads the clock once, when it opens.

## Implementation

### Round 1

The four approver screens are built and committed. All six web checks were run this round and passed; no Go code was touched.

**Commits:** `6fd4362` VEIN-095 feat: decide trades in the app

**Files:**
- New pages:
  - /home/user/Vein/src/web/app/(member)/approvals/page.tsx
  - /home/user/Vein/src/web/app/(member)/approvals/decide/page.tsx
  - /home/user/Vein/src/web/app/(member)/shifts/reassign/page.tsx
  - /home/user/Vein/src/web/app/(member)/vacancies/new/page.tsx
- New screens:
  - /home/user/Vein/src/web/src/screens/ApprovalsScreen.tsx
  - /home/user/Vein/src/web/src/screens/DecisionScreen.tsx
  - /home/user/Vein/src/web/src/screens/ReassignScreen.tsx
  - /home/user/Vein/src/web/src/screens/VacancyScreen.tsx
- New test: /home/user/Vein/src/web/src/screens/Approvals.test.tsx (32 tests)
- Changed:
  - /home/user/Vein/src/web/src/api/trades.ts
  - /home/user/Vein/src/web/src/components/TradePanel.tsx
  - /home/user/Vein/src/web/src/components/TradePanel.test.tsx (3 AC-40 tests added)
  - /home/user/Vein/src/web/src/components/RuleReport.tsx
  - /home/user/Vein/src/web/src/screens/VeinDetailScreen.tsx
  - /home/user/Vein/src/web/src/i18n/en.json and th.json

**Checks** (in src/web):
- `pnpm format:check` → exit 0, clean
- `pnpm lint` → exit 0, no problems
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0, schema up to date
- `pnpm test:json` → exit 0, 743 passed
- `pnpm build` → exit 0; `/approvals`, `/approvals/decide`, `/shifts/reassign` and `/vacancies/new` are among the pages
- `ac_coverage.py --ticket VEIN-095` with the vitest results → all 8 ACs pass (AC-32, 33, 36, 37, 38, 39, 40, 55)

**Plan deviations:**
- **API changes since the plan:**
  - `RuleReport` now needs `names` (added by VEIN-094). The decision and reassign screens build it from units and tracks plus the shift's `trackId`.
  - The reassign screen also loads the shift with `useVein`, both for `names` and to show the shift and its holder.
  - Reassign treats an overlap, or a failed track/boundary/level eligibility check, as something no override can fix. It shows those with a hint and sends nothing, because the API refuses them with `trade_blocked` or `not_eligible`. A rank failure or a rule failure gets "Reassign with override".
  - Approve's 200 answer is a listing plus its report, as the API now returns.
- **Patterns carried over from VEIN-094:**
  - The decision and reassign mutations, their refusal and the success line live in the screen, not in the per-request part. So `already_decided` still shows when the reload finds the request gone (tested).
  - After success, focus moves to a `role=status` line. A second click while a decision is pending is ignored (tested).
  - "Approve with override" without the Rule Override permission uses `aria-disabled` with a hint (not the plan's `disabled`). The same goes for a reassignment that needs an override the person lacks, or one no override allows.
  - An override reason, or a reassign reason, that is missing or only spaces is asked for on the page without calling the API. Reasons are trimmed before sending.
  - The approvals screen waits for the session. The queue, units and shift types are only fetched for an approver, so a person who approves nothing triggers no queue, units or shift-types request.
- **Changes from the plan's wording:**
  - The override reason label is "Reason (needed to override)" rather than "Why you override the rule", because the same field also feeds Reject.
  - A vacancy's buttons name the requester ("Approve Dee") so its several requests can be told apart. Reject is offered only for a pending release.
  - Approve and Reject are only offered while the listing is waiting for a decision (pending release or open vacancy).
- **Narrower permission checks:**
  - The trade panel's reassign link checks `shift.reassign` at the shift's unit or a unit above it (new `holdsAt`), not at any unit.
  - The vacancy form lists only units where the person may post, and only shift types that apply at the chosen unit. Ranks are sorted by level; the lowest is the default and nothing is sent for it.
  - Query keys live in `tradeKeys` rather than a separate `decisionKeys`.
- **Additions:**
  - `RuleReport` takes an optional `theirs` flag (new `trade.theirCheck.*` texts). Without it, an approver would read "your rank is below…" about someone else's request.
  - The decision screen also shows the release's on-top amount and reason.
- **Tests:** written fresh from the plan's Step 1 and adjusted to the points above.
- All new strings are in both Thai and English. No packages were added, and globals.css and HomeScreen are untouched.

**Not done:**
- Nothing on the home screen links to `/approvals` yet. Plan Task 15 adds that link to the staff dashboard, which PR #7 is restyling, so I left HomeScreen alone. Until then, `/approvals` is reachable only by URL, and `/vacancies/new` only through `/approvals`.
- No QA test files were touched; there are none for this ticket yet.


## QA

Pending.

## Feedback

None yet.

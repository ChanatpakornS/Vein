---
id: VEIN-113
title: Prove the rule checks gate booking
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/stories/2026-10-03-vein-m1-design-review.md (Recommendation)
acs: [AC-22]
deferred: []
depends_on: [VEIN-112]
status: todo
---

# VEIN-113 — Prove the rule checks gate booking

## Goal

AC-22 check 4 ("the rule checks allow it"), deferred by VEIN-003 to Plan 7 and never re-listed, is proven when a person books: a person who passes checks 1–3 is refused only because a rule check fails at Block, and may book when the only failures are at Override or Warn.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-22 | Check 4 at booking: a Block failure alone refuses a person who passes checks 1–3; Override and Warn failures alone do not | — |

## Design notes

- Raised by the story review's recommendation. Test-only: `trade.MakeRequest` (src/server/internal/trade/request.go) already runs the checker; existing evidence is `TestAC41ABlockedRequestShowsItsChecks` and `TestAC25AFailingHolderCheckIsShownToTheRequester`.
- Write the test over the API or on PostgreSQL, named for AC-22, asserting checks 1–3 pass (via `eligibility`) before the rule severity decides the outcome.
- No production change is expected; if one is needed, stop and report it.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

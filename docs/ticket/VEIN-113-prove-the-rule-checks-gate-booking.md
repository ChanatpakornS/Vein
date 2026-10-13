---
id: VEIN-113
title: Prove the rule checks gate booking
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/stories/2026-10-03-vein-m1-design-review.md (Recommendation)
acs: [AC-22]
deferred: []
depends_on: [VEIN-112]
status: done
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

### Round 1

The new test proves AC-22 check 4 at booking, and the production code already behaves the way the story says. No production change was needed. All checks pass.

**Commits:** `5ec410a` VEIN-113 test: prove AC-22 check 4 gates booking by rule severity
**Files:** /home/user/Vein/src/server/internal/httpapi/vein113_acceptance_test.go (new, test-only)
**Checks:** (all run in this round)
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all packages ok (httpapi 170.9s)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --run ... --check` → exit 0, Check: PASS. AC-22 row: `| AC-22 | Eligibility | VEIN-003 (deferred), VEIN-113 | 34 pass | pass |`
  - Summary: pass 62 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0
- Leftover check (`psql` count of `vein_scratch_%` roles and databases) → `0|0`

**What the test proves:** `TestAC22RuleChecksGateBooking` uses the `setUpTrading` fixture and is table-driven with three subtests. Each one starts from a fresh fixture:
- `AC-22/a rule failing at Block alone refuses the request`
- `AC-22/the same failure at Override does not refuse it`
- `AC-22/the same failure at Warn does not refuse it`

In each subtest:
- **Setup:** Cat gets a night shift on the 9th, which makes 20 hours of duty with Ann's morning on the 10th. The duty rule is set at the root to the subtest's severity with a limit of 720 minutes, and Ann releases her morning.
- **Checks 1–3 pass**, shown two ways:
  - `eligibility.Evaluate` returns Allowed. It runs on Cat and the shift as committed, using the tree, `people.Get`, `roster.GetShift` and the min-rank level from `ranks`.
  - Cat's trade-panel report has a passing `eligibility` result.
- **The rule severity alone decides the request:**
  - At Block: `canRequest` is false and `POST /listings/{id}/requests` answers 409 `trade_blocked`.
  - At Override or Warn: it answers 201 with an active request.
- **The report:** in every case the eligibility result passes, and the only failing result is `duty` at that severity, 1200 of 720 minutes. The outcome is `block`, `override` or `warn` to match.

**Can the test fail?** I temporarily changed `rules.Report.CanRequest` to return true. The Block subtest then failed, wanting 409 `trade_blocked`. I reverted that change straight away with `git checkout`, so no production code changed.

**Plan deviations:** None.
**Not done:** None. The working tree still shows `docs/ticket/VEIN-113-prove-the-rule-checks-gate-booking.md` as modified. That change was already there when I started, so I left it alone and did not commit it.


## QA

### Round 1

**Verdict:** PASS (checked by the orchestrator; the ticket is test-only, and its test is the acceptance test the story review asked for).

- `go test -race -count=1 -run TestAC22RuleChecksGateBooking -v ./internal/httpapi` → PASS, all three subtests.
- The developer's full Go suite, `gofmt` and `go vet` passed, and the leftover check printed `0|0`.
- The developer showed the Block subtest fails when `rules.Report.CanRequest` always allows.
- Story coverage: `Summary: pass 62 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, `Check: PASS`.

| AC | Tests | Result |
|---|---|---|
| AC-22 | `TestAC22RuleChecksGateBooking/AC-22/a rule failing at Block alone refuses the request`, `/the same failure at Override does not refuse it`, `/the same failure at Warn does not refuse it` | pass |


## Feedback

### Round 1

No code review: the change is one test file and production code is unchanged. No findings.


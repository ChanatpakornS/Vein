---
id: VEIN-097
title: Prove a trade end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 16)
acs: [AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36]
deferred: []
depends_on: [VEIN-096]
status: qa
---

# VEIN-097 — Prove a trade end to end

## Goal

One journey through the real `vein-api` server and database, as Plan 5's listing journey: an Org Admin sets up a ward and four people; a Roster Manager rosters and publishes Malee's morning; Malee offers it; Nok, an RN, finds it open for her and requests it, while Suda, a PN, sees it blocked and is refused; Malee's trades ask her to pick, and she picks Nok; the ward's approver approves from the queue, which Malee cannot open; Nok holds the shift, sees it in her own shifts, and both nurses have the `trade.approved` notice. Vitest checks the screens that send these calls.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-18 | Task 16 of plan 8 | — |
| AC-20 | Task 16 of plan 8 | — |
| AC-25 | Task 16 of plan 8 | — |
| AC-26 | Task 16 of plan 8 | — |
| AC-28 | Task 16 of plan 8 | — |
| AC-29 | Task 16 of plan 8 | — |
| AC-33 | Task 16 of plan 8 | — |
| AC-36 | Task 16 of plan 8 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 16.



## Implementation

### Round 1

The end-to-end trade journey is written and committed, and it runs against the real `vein-api` server and database. All checks pass. The test passed on its first run, because Tasks 1 to 15 had already built everything it uses. So it never failed first, as the plan expected. Every negative assertion (reason hidden, event absent) reads a field that another positive assertion in the test matches, so a wrong field name or decode path would make the test fail rather than pass silently.

**Commits:** `ca3413b` VEIN-097 test: trade a shift end to end

**Files:** /home/user/Vein/src/server/cmd/vein-api/trade_journey_test.go (new; `TestAC36ANurseTradesAShiftEndToEnd`, 8 ordered subtests named with AC ids: AC-05, AC-14, AC-26, AC-20/AC-25, AC-28, AC-18/AC-29, AC-33/AC-36, AC-36)

**Checks:**
- `go test ./cmd/vein-api -run TestAC36ANurseTradesAShiftEndToEnd -count=1 -v` → exit 0, all 8 steps pass
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- `pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` (src/web) → exit 0; 55 test files, 826 tests passed; build ok
- `vein_scratch_%` roles and databases left over → 0 and 0

**Plan deviations:** The plan's journey still holds against the current API. Every route, body and status code it uses is still correct, and it uses `testdb.New` with the default `VEIN_SWEEP_INTERVAL=0` from `envOf`. These are the additions for the rules added during Plan 8:
- **Reach answers 404:** a fifth nurse, Ploy (RN), is in Ward 9, set up as its own trading boundary. Her Open for me is empty. `GET /shifts/{id}`, `GET /shifts/{id}/trade` and `POST /listings/{id}/requests` all answer 404 to her.
- **Suda's refusal:** the test asserts the error code `trade_blocked` with a failed `eligibility` result in `params.report`, not just a 409.
- **Empty reports for non-participants:** Rosa (Roster Manager and approver, no `trade.participate`) sees the listing in Open for me with an empty report, and `canRequest` is false.
- **Who reads the reason:**
  - Malee (holder) sees "Family" in her release, her trade panel and `my-trades`.
  - Nok sees no reason before the pick and does see it once she is picked.
  - Suda never sees it.
  - Rosa, the routed approver, sees it in her queue.
- **Notices:** Malee gets `trade.requested`. Nok and Rosa get `trade.picked`. Malee and Nok get `trade.approved`.
- **`request.*` history:** Nok and Malee see `request.created` in the shift's history; Suda sees `listing.released` but no request event.
- **Routed approvers only:** the Org Admin's queue is empty and her approve answers 403. Malee's `GET /approvals` and approve both answer 403. Rosa opens the decision (200), and the approve returns `state: approved`. Her queue is empty afterwards.
- **Extra end-state checks:** Malee's 10th is empty after the trade, Suda's Open for me is empty, and the shift's history has `listing.approved`.

**Vitest:** No new Vitest was added. Existing tests already cover every screen that sends these calls:
- `/home/user/Vein/src/web/src/components/TradePanel.test.tsx`: AC-26 release, AC-28 request, AC-29 pick, AC-25 blocked.
- `/home/user/Vein/src/web/src/screens/OpenForMe.test.tsx`: AC-20 and AC-25 Open for me, AC-18 the dashboard's trades.
- `/home/user/Vein/src/web/src/screens/Approvals.test.tsx`: AC-33 the approvals queue, AC-36 approve.
- `OpenForMe.qa.test.tsx`: AC-18, approvals and `trade.approved`.

No QA test files were touched.

**Feedback addressed:** n/a (round 1)

**Not done:** None


## QA

Pending.

## Feedback

None yet.

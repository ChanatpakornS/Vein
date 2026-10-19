---
id: VEIN-146
title: Read a trade's requesters in a fixed number of statements
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 2)
acs: [AC-74]
deferred: []
depends_on: [VEIN-145]
status: qa
---

# VEIN-146 — Read a trade's requesters in a fixed number of statements

## Goal

Reviewing a listing, the holder's trade panel and the approver's decision read every requester in the same number of statements whatever the number of requesters.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-74 | A trade's requesters are read in a fixed number of statements, through `trade.Review` and the API (`GET /shifts/{id}/trade`, `GET /listings/{id}/decision`) | — |

## Design notes

- `Review` and `recheck` call `c.prepare` with every live request's requester first; `Reviewed` carries the `Requester` from the cache.
- `httpapi`: `requestOf` no longer reads; `reviewedOf` builds the body from a `Reviewed`; `call.me` names the caller for their own requests.
- API test serves over a one-connection pool with a pgx tracer counting statements (`countedServer`), reused by VEIN-151.
- Files: `trade/request.go`, `httpapi/trades.go`, `decisions.go`, `open.go`; new `trade/fixed_reads_test.go`, `httpapi/statements_test.go`. Full steps: the plan, Task 2.

## Implementation

### Round 1 — 2026-10-19

Commit `1bbd317` VEIN-146 perf(server): read a trade's requesters in a fixed number of statements. Base `98b276f`.

- `trade/request.go`: `Reviewed.Requester`; `recheck` calls `c.prepare` for the remaining live requesters before each check and takes the requester (and whether they are active) from the checker's cache, replacing the per-request `active()` read; new `requesterIDs`.
- `httpapi`: `requestOf` takes the requester and reads nothing; new `(*call).me()` and `reviewedOf`, used by `getTrade`, `requestListing`, `withdrawRequest`, `getDecision` and `listMyTrades`.
- Tests: `TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements` (`trade/fixed_reads_test.go`), `TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements` (`httpapi/statements_test.go`, with `statementTracer`, `countedServer` for VEIN-151). Before the change: 21 vs 51 statements (2 vs 8 requesters) in `Review`, 38 vs 74 on the holder's panel, 41 vs 71 on the decision.
- gofmt, go vet, `go test -race ./...` pass. No plan deviations.

## QA

## Feedback

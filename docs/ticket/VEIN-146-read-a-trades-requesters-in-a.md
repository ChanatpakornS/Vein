---
id: VEIN-146
title: Read a trade's requesters in a fixed number of statements
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 2)
acs: [AC-74]
deferred: []
depends_on: [VEIN-145]
status: todo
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

## QA

## Feedback

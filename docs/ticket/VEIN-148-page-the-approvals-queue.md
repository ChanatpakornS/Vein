---
id: VEIN-148
title: Page the approvals queue
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 4)
acs: [AC-72]
deferred: []
depends_on: []
status: todo
---

# VEIN-148 — Page the approvals queue

## Goal

The approvals queue comes a page at a time on the server and in the app, with "Show more" and a home link that says when more than a page waits.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-72 | The approvals queue is paged by a cursor on the server and the app shows it page by page | — |

## Design notes

- `trade.QueuePage(ctx, tx, approverID, after *QueueKey, limit)` replaces `Queue`; cursor `[starts_at RFC 3339 nanos, listing id]`; new `httpapi/pages.go`.
- OpenAPI and server README updated; web `useApprovals` becomes an infinite query; the screen flattens pages with "Show more"; home link shows "Approvals (50+ waiting)".
- Web: `lib/api/trades.ts`, `ApprovalsScreen.tsx`, `ApprovalsLink.tsx`, i18n en/th, generated `schema.ts`.
- New tests `trade/queue_test.go`, `httpapi/approvals_pages_test.go`, `ApprovalsLink.test.tsx`. Full steps: the plan, Task 4.

## Implementation

## QA

## Feedback

---
id: VEIN-100
title: Send a text through LINE's Messaging API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 2)
acs: [AC-47]
deferred: []
depends_on: [VEIN-099]
status: todo
---

# VEIN-100 — Send a text through LINE's Messaging API

## Goal

The one seam to LINE (D4), behind an interface, with the fake every later test uses. Nothing calls it yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 2 of plan 9 | AC-47 → Task 3 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 2.

- **`line.Messenger`** pushes one text to one LINE user with a channel
  access token and a retry key. `line.MessagingClient` is LINE's push API
  (`POST https://api.line.me/v2/bot/message/push`, the notice's ID in
  `X-Line-Retry-Key`); it cuts a text to LINE's 5,000 characters, refuses
  a malformed user ID before sending, and says whether a failure is worth
  trying again: 429, 5xx and network errors are `ErrPushFailed`, any other
  refusal `ErrPushRefused`, and 409 (already accepted under that retry
  key) is a success. No error carries the token.
- **`linetest.Messenger`** records each push and fails those its `Fail`
  says. Tests run the real client only against an `httptest` server.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

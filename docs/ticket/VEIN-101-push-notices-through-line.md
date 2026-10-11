---
id: VEIN-101
title: Push notices through LINE
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 3)
acs: [AC-47, AC-48, AC-10, AC-11, AC-58]
deferred: []
depends_on: [VEIN-100]
status: todo
---

# VEIN-101 — Push notices through LINE

## Goal

The notifier (D3 to D6): every notice LINE carries reaches the person's linked LINE, through their organisation's own Official Account, with a link to the vein.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-48 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-10 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-11 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |
| AC-58 | Task 3 of plan 9 | AC-47 reminder → Task 4; live push → Task 14 (human) |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 3.

- **`notify.PushOrg`** works one organisation in three steps, never holding
  a transaction over HTTP: a short transaction settles what cannot be sent
  (no channel: `no_channel`; no link: `unlinked`, so the notice stays in
  the app, AC-10; older than a day or out of tries: `failed`) and claims a
  batch (`sending`, `FOR UPDATE SKIP LOCKED`); the pushes go out; a
  transaction per notice records `sent`, a retry at 1, 5, 15 or 60
  minutes, or `failed`. A claim no one reports back on is claimed again
  after 5 minutes.
- **`text.go`** writes each kind's message in the organisation's language
  (AC-11), dates in the Buddhist era in Thai, with a link to
  `https://<slug>.<base domain>/shifts/detail?id=…` or, for a roster, the
  roster's month. A rejection's reason goes to the taker alone.
- **`notify.Round` and `notify.Start`**: a loop in `vein-api serve` every
  `VEIN_NOTIFY_INTERVAL` (30 s) visits the organisations
  `orgs_with_notice_work` lists, each on its own. It pushes only with
  `VEIN_LINE_PUSH=on` (D6); otherwise the notices wait in the app. The
  tests and `serve`'s own tests run with the notifier off.

- **Carried from VEIN-099 review 5:** `push_tries` is capped at 10 by a CHECK. The claim must move a row to `failed` before an 11th try, or exclude rows at the limit, so a claim never trips the CHECK and rolls back the notifier's transaction. Test it.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

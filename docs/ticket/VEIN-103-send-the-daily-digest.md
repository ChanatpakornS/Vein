---
id: VEIN-103
title: Send the daily digest
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 5)
acs: [AC-49]
deferred: []
depends_on: [VEIN-102]
status: todo
---

# VEIN-103 — Send the daily digest

## Goal

The daily digest (D8): a person who opts in gets one message a day, at the time they choose (18:00 unless they change it), listing the new open shifts they can request.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-49 | Task 5 of plan 9 | AC-49 choosing it in the browser → Task 10 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 5.

- **`notice`**: `Subscribe`, `Unsubscribe`, `GetSubscription`;
  `LockDueDigests` locks the subscriptions due at a local date and time,
  and `DigestSent` records the day and what the digest covered.
- **`trade.DigestDue`** gives each due person, once per local day, a
  digest of the listings Open for me shows them as requestable that were
  listed since their last digest, or since they opted in, up to six weeks
  ahead. A person with nothing new, inactive, or without
  `trade.participate` gets none that day. It reads the database's clock,
  which stamps the listings, less a minute, so a listing committed late is
  in the next digest, never in none.
- **The notifier** gives the digests after the reminders, and pushes them.
- **`GET` and `PUT /api/v1/digest`** read and set the person's choice; a
  time that is not `HH:MM` is 422 `digest_time_invalid`. A digest in the
  app says how many shifts it names (`count`).

- **Carried from VEIN-099 review 6:** always set `last_sent_on` after evaluating a subscription, even when no digest is sent because nothing is new, so `orgs_with_notice_work` does not report the organisation on every tick for the rest of the day. Test it.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

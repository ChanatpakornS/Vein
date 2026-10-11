---
id: VEIN-099
title: Store the LINE outbox, reminders and digests
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 1)
acs: [AC-47, AC-48, AC-49, AC-58]
deferred: []
depends_on: [VEIN-098]
status: todo
---

# VEIN-099 — Store the LINE outbox, reminders and digests

## Goal

The schema and the notice kinds every later task sends through (D1, D2, D7, D8). Nothing is pushed yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-48 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-49 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-58 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 1.

- **Migration 0021** turns `notifications` into LINE's outbox: `push_state`
  (`none`, `pending`, `sending`, `sent`, `unlinked`, `no_channel`,
  `failed`), `push_tries`, `push_after`, `pushed_at`, and `payload` for a
  digest. A notice from before the migration is `none`, so deploying it
  sends nothing old. `notifications_in_app_only` refuses a withdrawal or a
  flag that waits for LINE (AC-48). Two kinds join: `trade.reminder` and
  `digest.daily`.
- `listings.reminded_at` records the one reminder (D7);
  `digest_subscriptions` is a person's opt-in, by the tenancy rules (D8).
- `orgs_with_notice_work(now)` is the notifier's one way across
  organisations, a reviewed `SECURITY DEFINER` function returning
  `uuid[]`, as `orgs_with_due_listings` (0020) is.
- **`notice`**: `Kind.ByLINE`; `About` and `RosterPublished` queue each
  notice LINE carries; `Digest` writes a digest naming at most
  `MaxDigested` (10) shifts and counting them all, and `DigestShifts`
  reads them back; `List` answers a digest's count.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

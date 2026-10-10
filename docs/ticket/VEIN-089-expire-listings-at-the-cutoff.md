---
id: VEIN-089
title: Expire listings at the cutoff
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 8)
acs: [AC-31, AC-56]
deferred: []
depends_on: [VEIN-088]
status: todo
---

# VEIN-089 — Expire listings at the cutoff

## Goal

Listings expire on time without anyone acting (D9).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-31 | Task 8 of plan 8 | LINE → Plan 9 |
| AC-56 | Task 8 of plan 8 | LINE → Plan 9 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 8.

- **Migration 0020** adds `orgs_with_due_listings(now) RETURNS uuid[]`,
  `SECURITY DEFINER`, executable by `vein_app` only: the organisations
  with an open or pending listing whose cutoff has come. It is the
  second reviewed definer, listed in `reviewedDefiners`; two tenant-guard
  cases that list the reviewed set use `reviewedWith`.
- **`trade.ExpireDue`** expires one organisation's due listings, skipping
  rows another transaction holds, declines their requests, and tells the
  holder, the requesters and, for a vacancy, its approvers (AC-31, AC-56).
- **`trade.Sweep`** runs it for each due organisation in its own
  transaction; **`trade.StartSweeper`** runs `Sweep` every `SweepEvery`
  (a minute) until its context ends. `vein-api serve` starts it and stops
  it on shutdown.

- Carried from VEIN-087 review 2: the expiry sweep locks in the order org, then shift, then listing (unlocked listing read to find the shift, then lock the shift, then the listing). Test the sweep racing Approve.

- Carried from VEIN-088 review 5: when Reassign or a decision got there first, closeListing returns ErrAlreadyDecided; the sweep skips that listing and carries on with the batch.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

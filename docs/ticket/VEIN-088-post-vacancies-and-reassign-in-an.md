---
id: VEIN-088
title: Post vacancies and reassign in an emergency
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 7)
acs: [AC-32, AC-40]
deferred: []
depends_on: [VEIN-087]
status: todo
---

# VEIN-088 — Post vacancies and reassign in an emergency

## Goal

The approver's two other powers (D12, D13).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-32 | Task 7 of plan 8 | API → Task 11; screens → Task 14 |
| AC-40 | Task 7 of plan 8 | API → Task 11; screens → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-10-plan-8-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 7.

- **`trade.PostVacancy`** adds an unassigned shift to a published roster
  (`roster.AddVacancy`) and lists it open, before its cutoff; its minimum
  rank defaults to the lowest of the type's track (AC-32). A roster that
  is not published returns `ErrNotPublished`; a type of another branch,
  `ErrTypeElsewhere`.
- **`trade.Candidates`** lists the active people of the shift's track
  within reach of its unit, each with their results without the cutoff
  and the quota, passes first, then by name.
- **`trade.Reassign`** gives a shift inside its cutoff, not yet started,
  to a candidate, with a required reason; a Block or Override failure
  needs an override and the Rule Override permission, and an overlap is
  never overridable (AC-40). An active listing expires first. The old and
  new holders and both home units' approvers are told; the approver is
  not.

- Carried from VEIN-085 review 1: lock the shift row (FOR UPDATE) before changing its holder or content, so the change serialises with Release.

- Carried from VEIN-087 review 3: `writeDecision` must write an emergency reassignment (`outcome='reassigned'`, NULL listing and request IDs, reason required, as the 0019 CHECKs demand). Add outcome constants instead of bare strings.

- Carried from VEIN-087 review 2: lock in the order org, then shift, then listing. Find the shift with an unlocked listing read, then lock the shift, then the listing.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

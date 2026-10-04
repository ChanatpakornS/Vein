---
id: VEIN-009
title: Store people and memberships
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 9)
acs: [AC-03, AC-05, AC-58]
deferred: [AC-03, AC-05, AC-58]
depends_on: [VEIN-007, VEIN-008]
status: todo
---

# VEIN-009 — Store people and memberships

## Goal

`people.Create` stores a person with one track, a rank in that track, and exactly one home membership; `AddSecondary` adds secondary memberships; `Get` returns the rank level and memberships, home first; other organisations' people, tracks and units read as not found.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-03 | Each person has exactly one track and one rank, and the rank belongs to the track | Plan 3 (track and rank admin) |
| AC-05 | A person with exactly one home membership, plus secondary memberships | Plan 3 (import, invites, deactivation) |
| AC-58 | Another organisation's people, tracks and units are not found | Plan 2 (HTTP 404, permissions) |

## Design notes

`0004_people.sql`: rank-in-track foreign key and one-home index; code in `internal/people`.

## Carried in from VEIN-008 (test support)

Apply alongside this ticket (VEIN-008 round 3 review, recorded there):
- `testdb.BeginInOrg` fails fast on `""` and the nil UUID, as `db.InOrg` does.
- `testdb.WaitUntilBlocked` polls under a 30-second deadline context; add `WaitUntilBlockedBy(t, pool, pid, holder, done)` using `pg_blocking_pids`, and use it where the holder is known.
- testdb's "rolled back when the test ends" self-test checks the backend is no longer `idle in transaction`.
- One `testdb.EndContextWhileBlocked` helper replaces the repeated cancel-while-blocked scaffold in `db`, `org` and `track` tests.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

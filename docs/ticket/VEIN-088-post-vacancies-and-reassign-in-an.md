---
id: VEIN-088
title: Post vacancies and reassign in an emergency
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 7)
acs: [AC-32, AC-40]
deferred: []
depends_on: [VEIN-087]
status: qa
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

### Round 1

VEIN-088 is in, test-first, in one commit. All checks pass and no `vein_scratch_%` roles or databases are left.

**Commits:** `949901f` VEIN-088 feat: post vacancies and reassign in an emergency

**Files:**
- /home/user/Vein/src/server/internal/roster/store.go (adds `AddVacancy`)
- /home/user/Vein/src/server/internal/roster/vacancy_test.go
- /home/user/Vein/src/server/internal/trade/reassign.go (new)
- /home/user/Vein/src/server/internal/trade/reassign_test.go (new)
- /home/user/Vein/src/server/internal/trade/vacancy.go (new)
- /home/user/Vein/src/server/internal/trade/vacancy_test.go (new)
- /home/user/Vein/src/server/internal/trade/decide.go (outcome constants; `writeDecision` writes reassignments)
- /home/user/Vein/src/server/internal/trade/export_test.go (`WriteReassignment` test hook; `WriteDecision` uses `outcomeRejected`)
- /home/user/Vein/src/server/internal/trade/state.go (the lock-order paragraph now names Reassign)

**Checks** (run in this round, from src/server):
- `gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- psql query for `vein_scratch_%` roles and databases → none

**Before starting I saw the new tests fail:** `go vet ./internal/trade` stopped on `undefined: trade.Vacancy`.

**What the tests prove:**
- **AC-32:** a vacancy is listed open at the lowest rank by default, or at a chosen minimum rank, and records `vacancy.posted`. It is refused for a unit with no roster or a Draft roster (`ErrNotPublished`), inside the cutoff, with a bad date, with a type from another branch (`ErrTypeElsewhere`), and with a rank from another track (`roster.ErrRankNotInTrack`). A posted vacancy can be requested.
- **AC-40, all from the plan:** before the cutoff Candidates and Reassign return `ErrNotUrgent`. The candidate list is right. A reason is required. The approver cannot reassign to themselves. The listing expires first. The right people are told, the reassigner is not, and the audit trail is right. An overlap is blocked even with an override; the override is required, and so is the permission; a Block failure passes with the permission.
- **AC-40, added:**
  - `ErrStarted`, `ErrOwnShift`, and `ErrNotEligible` for Eve even with an override.
  - An inactive taker is no candidate and is refused with `ErrInactive`.
  - A vacancy with no holder can be reassigned.
- **Lock order:** `TestReassignWaitsForARelease` shows Reassign waits on the shift lock a Release holds, then expires that Release's listing.
- **Storage:** `TestWriteDecisionOfAReassignment` checks the stored row has NULL listing and request IDs, and that a missing reason, a listing, or a missing taker is refused.

**Plan deviations:**
1. **Carried review notes.**
   - `writeDecision` takes `outcomeApproved`, `outcomeRejected` and `outcomeReassigned` instead of bare strings. A reassignment needs no listing and no request (`errMismatch` otherwise), a `taker` field, and a cleaned reason (`ErrReasonRequired` otherwise). An unknown outcome returns `errMismatch`. The plan's call had no `at` and used a non-existent `holder`/`take` field; I added `at: now` and the `taker` field.
   - Reassign locks the org, then the shift with FOR UPDATE, then reads the listing unlocked (`ActiveFor`) and locks it (`lock`). A listing found no longer active once locked is treated as no listing.
2. **`withinReach` differs from the plan.** The plan grouped failures by `UnitID`. But eligibility only reports boundary/level failures when no membership reaches the shift, and its track and rank failures carry no `UnitID`. So the plan's version would let a rank failure hide a boundary failure. Mine treats any failing boundary, level or track result as out of reach. A rank failure can still be overridden.
3. **The check leaves out the shift's active listing** (Reassign and Candidates pass its ID as `exceptID`). That listing expires first, so its pending pick must not count in the taker's schedule. Because of this, the check runs before any write and no `reset()` is needed.
4. **Reason checked first.** Reassign validates the reason (invalid or missing) before any lock, as Approve does. Every refusal comes before any write, so `KeepsWrites` needs no new entry.
5. **New refusal:** Reassign returns `ErrOwnShift` when the taker is the current holder. The plan had no check for this.
6. **Smaller changes from the plan:**
   - Notification code is split out into a `tellReassigned` helper.
   - `urgentShift` takes a `lockMode`: Candidates reads unlocked, Reassign reads FOR UPDATE.
   - PostVacancy takes the organisation's lock, as every roster write does. It reuses `beforeCutoff` instead of repeating the cutoff arithmetic, and returns tree errors instead of turning them into `ErrTypeElsewhere`.
7. **Tests:** the plan's `ward5b` "no published roster" case now uses Ward 3A (no roster), plus a separate Draft roster case on Ward 5B.

**Not done:**
- PostVacancy does not tell anyone; the ticket names no recipients.
- PostVacancy does not `Touch` the roster revision; the plan does not ask for it.
- Over the API → Task 11; screens → Task 14.


## QA

Pending.

## Feedback

None yet.

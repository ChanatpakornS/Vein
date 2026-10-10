---
id: VEIN-088
title: Post vacancies and reassign in an emergency
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-8-trading.md (Task 7)
acs: [AC-32, AC-40]
deferred: []
depends_on: [VEIN-087]
status: dev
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

### Round 1

**Verdict:** PASS

The full suite passes, nothing is skipped, and the coverage check passes. I added 9 acceptance tests and all of them pass. No production code was changed and nothing was pushed.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, 21 of 21 packages ok, no SKIP
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-088 --check --list-tests` → exit 0
- psql query for `vein_scratch_%` roles and databases → exit 0, none left

**Tests added:** 9, all in /home/user/Vein/src/server/internal/trade/vacancy_reassign_qa_acceptance_test.go, commit `d9054d3` ("VEIN-088 test: acceptance tests for AC-32, AC-40"):
- `TestAC32QAVacancyBoundaries`
- `TestAC32QAApprovingAVacancyRequestIsThePick`
- `TestAC40QAAnotherOrganisationFindsNothing`
- `TestAC40QACutoffBoundaries`
- `TestAC40QACandidatesAreShownWithTheirResults`
- `TestAC40QAOverrideFailure`
- `TestAC40QAHolderApproverCannotReassign`
- `TestAC40QABothHomeUnitsApproversAreTold`

| AC | Tests | Result |
|---|---|---|
| AC-32 | Developer's `TestAC32AnApproverPostsAVacancy/*`, which covers: listed open at the lowest rank, a chosen rank, can be requested, no roster, Draft roster, inside the cutoff, bad date, another branch's type, another track's rank | pass |
| AC-32 | Developer's `roster.TestAC32AddVacancyAddsAnUnheldShift/*` | pass |
| AC-32 | `TestAC32QAVacancyBoundaries/AC-32/exactly_at_the_cutoff_is_refused_and_writes_nothing` | pass |
| AC-32 | `TestAC32QAVacancyBoundaries/AC-32/a_minute_before_the_cutoff_is_accepted` | pass |
| AC-32 | `TestAC32QAVacancyBoundaries/AC-32/a_type_of_an_ancestor_unit_applies` | pass |
| AC-32 | `TestAC32QAVacancyBoundaries/AC-32/a_vacancy_has_no_holder,_on-top_amount_or_reason` | pass |
| AC-32 | `TestAC32QAVacancyBoundaries/AC-32/an_unknown_unit_is_not_found` | pass |
| AC-32 | `TestAC32QAApprovingAVacancyRequestIsThePick/AC-32/no_one_picks_a_vacancy_as_a_holder` (ErrWrongKind) | pass |
| AC-32 | `TestAC32QAApprovingAVacancyRequestIsThePick/AC-32/the_approval_gives_Cat_the_vacancy` (holder Cat, APPROVED, decision has no holder) | pass |
| AC-32, AC-40 | `TestAC40QAAnotherOrganisationFindsNothing`: in another organisation, PostVacancy is refused and Candidates and Reassign return db.ErrNotFound; the shift is unchanged | pass |
| AC-40 | Developer's `TestAC40AnApproverReassignsAShift/*`, `TestAC40FailingChecksNeedAnOverride/*`, `TestAC40AnInactiveTakerIsRefused`, `TestAC40AVacancyIsReassigned`, `TestReassignWaitsForARelease`, `TestWriteDecisionOfAReassignment` | pass |
| AC-40 | `TestAC40QACutoffBoundaries/AC-40/a_minute_before_the_cutoff_is_not_urgent` | pass |
| AC-40 | `TestAC40QACutoffBoundaries/AC-40/exactly_at_the_cutoff_the_shift_is_urgent` | pass |
| AC-40 | `TestAC40QACutoffBoundaries/AC-40/a_draft_roster's_shift_is_not_found` | pass |
| AC-40 | `TestAC40QACutoffBoundaries/AC-40/a_minute_before_the_start_the_shift_is_reassigned` | pass |
| AC-40 | `TestAC40QACandidatesAreShownWithTheirResults`: every candidate has results, none of them cutoff or trade quota; order is Cat, Oli, Pat (pass), then Sam (NeedOverride), then Dee (Blocked by overlap); the other-track person is left out | pass |
| AC-40 | `TestAC40QACandidatesAreShownWithTheirResults/AC-40/another_track's_person_cannot_be_chosen,_even_with_an_override` | pass |
| AC-40 | `TestAC40QAOverrideFailure/AC-40/a_refused_reassignment_changes_nothing`: listing still open, Cat's request unchanged, Ann still holds the shift, no decision, no notice | pass |
| AC-40 | `TestAC40QAOverrideFailure/AC-40/an_Override_failure_passes_with_the_Rule_Override_permission` | pass |
| AC-40 | `TestAC40QAHolderApproverCannotReassign` (ErrConflict) | pass |
| AC-40 | `TestAC40QABothHomeUnitsApproversAreTold`: when Sam reassigns, Ann, Cat and Ann's home approver Pat are each told once; Sam, Dee and Eve are not; the audit records Ann → Cat, the reason and Sam as actor | pass |

**Regressions:** None

**Coverage check:** `Check: PASS`. AC-32 has 26 passing tests and AC-40 has 31; summary: pass 2, partial 0, fail 0, skipped 0, missing 0.

**Line coverage** (from `-cover`; reported, not a gate): trade 82.9%, roster 85.4%. All other packages are ok.

**Not blocking:**
- AC-40 says "any failing check, including Block, needs the Rule Override permission". The code applies this to Block and Override failures only, as decision D13 in the plan does. A Warn failure goes through without an override, and an overlap can never be overridden, also per D13 and the story's "No overlapping shifts | always on | Block". I judged by D13, so I did not treat the Warn case as a finding.
- As the ticket says, PostVacancy notifies no one and does not touch the roster revision. The story asks for neither.
- The API work is in Task 11 and the screens in Task 14.


## Feedback

### Round 1

QA verdict: PASS (d9054d3, 9 tests). The code review found 5 items: 2 block this ticket, 3 ride along, and the rest are carried to later tickets.

**Blocking**
1. Review 1: Reassign expires the active listing with actor `vein`, so a reassigner who is among a vacancy's or pending listing's routed approvers is told `trade.expired`, against AC-40's "the approver is not told". Pass `audit.Person(approverID)` as the actor, and test with a vacancy listing and with a pending release that the reassigner gets no notice of any kind for the shift.
2. Review 2: Candidates lists the approver, whom Reassign always refuses. Add an `approverID` parameter and leave that person out, before the API fixes the signature.

**Ride along**
- Review 3: after Reassign's first write, wrap errors with `%v` so `KeepsWrites` never tells the caller to commit a partial reassignment, with a comment saying why.
- Review 4: PostVacancy calls `roster.Touch` after adding the shift, so a Roster Manager saving an older revision gets `ErrStaleRoster`, as every other roster write does.
- Review 5 (last bullet): record a `request.declined` audit row for each request the reassignment closes, as Approve does.

**Carried**
- To VEIN-091 and VEIN-092: the handlers read the shift (`roster.GetShift`) to authorise Approve Trade and Rule Override at its unit before calling Candidates or Reassign. On ErrNotEligible, ErrBlocked, ErrOverrideRequired and ErrOverrideNotAllowed the handler returns the report from the error path too.
- To VEIN-089: when Reassign or a decision got there first, closeListing returns ErrAlreadyDecided; the sweep skips that listing and carries on with the batch.

**Non-blocking, recorded**
- Approve and Reassign change a shift's holder without touching the roster revision. Recorded for the story review.
- PostVacancy tells no one; the story asks for no notice.
- Warn failures pass a reassignment without an override, per plan decision D13.


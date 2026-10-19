---
id: VEIN-147
title: Read Open for me in a fixed number of statements
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 3)
acs: []
deferred: []
depends_on: [VEIN-145]
status: done
---

# VEIN-147 — Read Open for me in a fixed number of statements

## Goal

Open for me reads its shifts, their holders, the holders' trades and the taker's schedule in a fixed number of statements however many shifts are open.

## Acceptance criteria in scope

None — enabler for VEIN-151 (AC-75); its test names AC-59, the M1 AC whose scale it serves.

## Design notes

- `prepareOpen` in `trade/check.go`: one taker, many shifts, read at once over the whole range.
- `trade/open.go` drives its listing query from the published rosters in range and calls `prepareOpen` instead of `Preload`.
- Test `TestAC59OpenForMeReadsInAFixedNumberOfStatements` (3 shifts of 3 holders vs 12 of 12) in `trade/fixed_reads_test.go`.
- Full steps: the plan, Task 3.

## Implementation

### Round 1 — 2026-10-19

Commit `3c93c7b` VEIN-147 perf(server): read Open for me in a fixed number of statements. Base `43ec478`.

- `trade/check.go`: `checker.prepareOpen` reads one taker against many shifts in one pass. `trade/open.go`: the listing query finds shifts through their units' published rosters for the months in range and calls `prepareOpen` instead of `Preload`; `OpenFor` doc updated.
- Test `TestAC59OpenForMeReadsInAFixedNumberOfStatements` (`trade/fixed_reads_test.go`): failed before the change (3 shifts in 22 statements, 12 in 49), passes after.
- gofmt, go vet, `go test -race ./...` pass. No plan deviations.

### Round 2 — 2026-10-19

Commit `59b8731` VEIN-147 fix: filter drafts in Open for me's query, compute its window in prepareOpen, check listing presence.

- Feedback 1: the listing query has `AND ro.status = 'published'` (QA's draft case already covers the behaviour).
- Feedback 2: `openWindow(shifts)` gives the earliest start and latest end in any order; `prepareOpen` calls it and loses its bound parameters. Test `TestOpenWindowSpansEveryShiftInAnyOrder`.
- Feedback 3: `listingsOf(reached, byShift)` checks each shift has a listing and errors with "open shifts: no listing for shift …". Test `TestOpenListingsPairEachShiftWithItsListing`.
- Extras: holders in `parties` de-duplicated; `slices.Concat(ids, takes)`.
- New `trade/open_internal_test.go`. gofmt, go vet, `go test -race ./...` pass; QA's `TestVEIN147QA…` unchanged and passing.

## QA

### Round 2 — 2026-10-19

**Verdict: PASS.** No new tests needed. `TestVEIN147QAOpenForMeListsWhatItListedBefore` (16 subtests), `TestAC59OpenForMeReadsInAFixedNumberOfStatements`, `TestOpenWindowSpansEveryShiftInAnyOrder` and `TestOpenListingsPairEachShiftWithItsListing` pass; all three round 1 blocking items are fixed. Full suite 10,451 pass, 0 skip, 0 fail; gofmt and go vet clean. `--ticket VEIN-147 --check`: Check: PASS (enabler).

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `4f4501e` added `TestVEIN147QAOpenForMeListsWhatItListedBefore` (16 subtests, `internal/trade/open_vein147_qa_acceptance_test.go`): month and time-zone edges (31 Oct night, a night into 1 Dec, a 00:00 shift that is 30 Nov in UTC), a draft December roster, an out-of-reach listing, the viewer's own shift, an already-requested listing, a pending trade, another organisation's listing, and per-month trade quotas; four viewers over several ranges; each listing's results match `Preview`. The same test passes on the base commit and the listing printouts are identical at base and head. Full suite passes, nothing skipped; gofmt and go vet clean. `--ticket VEIN-147 --check`: Check: PASS (enabler).

## Feedback

### Round 2 — 2026-10-19 (PASS)

Reviewed: `59b8731` (code-improver) and QA round 2. The three fixes and both extras are correct: the draft filter only narrows; `openWindow` seeds and spans in any order; `listingsOf` writes and reads lower-cased keys, checks presence and keeps order with `reached`.

**Blocking from the review:** none.

**Non-blocking (for the story review):**
1. `trade/check.go:313` `prepareOpen` with no shifts would read a schedule around year 0001; unreachable (the caller returns early). Return early on an empty list.
2. `trade/check.go:319` the holder de-duplication compares IDs case-sensitively, unlike the rest of the package; harmless today.
3. Still open from round 1: items 5, 6, 9 and 10 (query plan at scale, the redundant second `InReach` loop, `InReach` per tree unit, `TradesOf` per month).

Result: done in round 2 (enabler; no ACs).

### Round 1 — 2026-10-19

Reviewed: `3c93c7b` (code-improver) and QA round 1. By reading, the new listing query keeps the old set: `shifts_date_in_month` ties shift dates to the roster month so the month filter only prunes; own shifts are left out with `IS DISTINCT FROM` (vacancies stay); reach comes from `InReach`; already-requested listings are unchanged; RLS scopes every table. `prepareOpen`'s month keys and schedule window match `check`.

**Blocking (for round 2; each a few lines, none wrong today):**
1. `trade/open.go:104` the query has no `ro.status = 'published'` predicate; drafts are dropped only later in `roster.ListedIn`. Add it to the query.
2. `trade/open.go:146` `first` is `reached[0].StartsAt`, correct only because `ListedIn` orders by `starts_at`; if that changes the schedule window starts too late. Compute both bounds from the shifts inside `prepareOpen` and drop the two parameters.
3. `trade/open.go:122`, `:148`, `:164` `byShift[...]` is read without a presence check; a missing key gives an empty listing ID that would abort the transaction at the uuid cast. Check presence and return an error naming the shift.

**Non-blocking (for the story review):**
4. `trade/fixed_reads_test.go:65` the count test is one month, one ward; no month-crossing, draft, out-of-reach, own-shift or already-requested case. (Covered by QA in `4f4501e`.)
5. `trade/open.go:104` query plan at hospital scale unmeasured (semi-join over all in-range shifts vs probing open listings); VEIN-151's load test will show it.
6. `trade/open.go:132` the second `InReach` loop can never drop a shift (the query already restricts units); remove or comment.
7. `trade/check.go:314` `parties` has one entry per shift, not per holder; de-duplicate.
8. `trade/check.go:330` `append(ids, takes...)` relies on `ids` having no spare capacity; use `slices.Concat`.
9. `trade/open.go:87` `InReach` runs per tree unit on every call; unmeasured.
10. `trade/check.go:336` one `TradesOf` per month in range (at most 3 for 42 days): the count is fixed per month, not absolutely.


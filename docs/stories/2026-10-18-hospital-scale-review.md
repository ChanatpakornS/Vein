# Vein at Hospital Scale — Paged Lists and a Load Test for 5,000 Staff and 200 Units — Story Review

## Overview

The story makes Vein's speed promise (AC-59) measurable at hospital scale:
- The approvals queue, the People list and the role assignments now come a page at a time. People can be searched on the server.
- A trade's requesters and Open for me are read in a fixed number of statements, not one read per row.
- A load test seeds 5,000 staff in 200 units and times the main reads. CI fails if a read is too slow or uses too many statements.

All 7 tickets (VEIN-145 to VEIN-151) are done, and all 4 ACs pass. **Recommendation: Accept.** Some items under Deviations need the product owner's attention. None of them blocks.

## Acceptance criteria coverage

```
# AC coverage — Vein at Hospital Scale — Paged Lists and a Load Test for 5,000 Staff and 200 Units

Scope: whole story (4 ACs). Tests read: 12198.

| AC | Title | Tickets | Tests | Status |
|---|---|---|---|---|
| AC-72 | Paged approvals queue | VEIN-148 | 52 pass | pass |
| AC-73 | Paged people and role lists | VEIN-149 (deferred), VEIN-150 | 99 pass | pass |
| AC-74 | No per-row reads | VEIN-146 | 20 pass | pass |
| AC-75 | Load test | VEIN-151 | 13 pass | pass |

Summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

Warning: tests name ACs that are not in the story: AC-01 … AC-71

Check: PASS
```

Notes on the report:
- The report was made with `--results`, not `--run`. It read fresh `go.json` (CI's Go step, run as non-root), `install-sh.json`, `load.json` and `vitest.json`. Without `VEIN_LOAD_TEST`, `--run` would have recorded the load tests as skipped. CI's load step sets that variable, and a skip fails the step (VEIN-151, QA round 2, negative checks).
- The warning lists only ACs from M1 and the two earlier stories. This run reads their tests too, so the warning is expected.
- "(deferred)" next to VEIN-149 means that ticket paged People and left the role assignments to VEIN-150. It does not mean AC-73 is deferred.
- The 12,198 tests read include the Go, install.sh, load and Vitest results. The last full runs were Go 10,516 pass (VEIN-151 QA round 3) and Vitest 1,643 pass (VEIN-150 QA round 2), with 0 fail and 0 skipped.

## Tickets

| Ticket | Title | Status | ACs |
|---|---|---|---|
| VEIN-145 | Batch the trade checker's reads | done | none (enabler for AC-74 and AC-75; adds the story's CI coverage line) |
| VEIN-146 | Read a trade's requesters in a fixed number of statements | done | AC-74 |
| VEIN-147 | Read Open for me in a fixed number of statements | done (2 rounds) | none (enabler for AC-75; its test names AC-59) |
| VEIN-148 | Page the approvals queue | done (2 rounds) | AC-72 |
| VEIN-149 | Page and search the People list | done (3 rounds; QA round 2 failed) | AC-73 (People; role assignments handed to VEIN-150) |
| VEIN-150 | Page the role assignments | done (2 rounds) | AC-73 |
| VEIN-151 | Load-test hospital scale in CI | done (3 rounds) | AC-75 |

## Business fit

| User story | Verdict | Evidence |
|---|---|---|
| As an approver, I want the approvals queue to open quickly however long it is, so that I can work through it on a phone. | met | AC-72 pass (52 tests): `TestAC72TheApprovalsQueueComesAPageAtATime`, `TestAC72TheApprovalsQueueIsPagedOverTheAPI`, `TestAC72QADecisionsBetweenPagesSkipAndRepeatNone`, `TestAC72QATiesAtOneStartAndAListingAddedAtTheCursor`, `TestAC72QAAnApproverAbovePagesPastListingsNotRoutedToThem`, `TestAC72QACursorsTheAPIDidNotOfferAndOtherOrganisations`, `TestAC72QAAPageEmptiedBetweenTheReadsReadsOnAndEnds`, `TestAC72QueueKeysComeFromTheReadThatOrderedThem`, and the Vitest blocks for "Show more" and the home link. AC-75 times the first page: medians of 78–95 ms in 13 statements. The phone layout was not checked in a browser (Playwright not run). |
| As an org admin, I want the people and role lists to stay fast in a 5,000-person organisation, so that setup does not stall. | met | AC-73 pass (99 tests): `TestAC73PeopleComeAPageAtATimeAndAreSearched`, `TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI`, `TestAC73QAPageBoundaries`, `TestAC73QAThePeopleListOverTheAPI`, `TestAC73AssignmentsComeAPageAtATime`, `TestAC73TheRoleAssignmentListIsPagedOverTheAPI`, `TestAC73QATheRoleAssignmentListOverTheAPI`, and the Vitest files `PeopleSearch.qa`, `RolesFind.qa`, `RolesPicker.qa`, `RolesReadOn.qa` and `RolesPaged.qa`. Timed at 5,000 staff: People 7–9 ms, People search 9–11 ms, role assignments 6–7 ms, each in 8 statements. |
| As the hospital, I want Vein's speed promise checked automatically, so that a slow change is caught before staff feel it. | met | AC-75 pass (13 tests): `TestAC75LoadAtHospitalScale` (6 timed reads with statement caps) and `TestAC75TheTimedReadsAnswerHospitalScaleData` (5,000 staff, 200 units, a 50-person unit, rule results in Open for me and on the dashboard, full first pages with a cursor). AC-74 pass (20 tests): `TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements`, `TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements`, `TestAC74QAAReviewWithADeclineIsAFixedNumberOfStatements`. The CI wiring is pinned by three `TestVEIN151*` tests. Negative checks fail the step: a missing `load.json`, a cap passed, or a load test skipped. Caveats: the limit is judged on a median, and no GitHub Actions run has been seen (see below). |

The story has no In-scope or Out-of-scope lists, so the scope check was made against the user stories and ACs. Nothing the story asks for is missing. A few extra pieces were built to support the ACs, and all of them come from the gate-approved plan:
- Open for me batching (VEIN-147), so AC-75's first read can pass.
- Statement caps in the load test.
- Timing for the role assignments and a People search, beyond AC-75's list (open question 6).
- The home link's "(50+ waiting)" (D11).
- The Roles person picker becoming a find box (open question 8).

Candidate for a later story, not a finding: `trade.Candidates` (AC-40 reassign) still reads every eligible person one by one. The plan lists it under "Not in this plan" as the next per-row read at scale.

## Deviations and open items

**Decisions that shape the story (for the product owner to confirm)**

Items 1 to 7 come from the plan's decisions and open questions. The plan was approved at the design gate ("Approve all", 2026-10-18), so they are gate-approved. They are listed again because their effects are easier to judge now.

1. **VEIN-151: AC-75 is judged on the median of nine samples, not on every answer (D8, open question 2).** Each read is warmed up twice, then sampled nine times. The median must be under 1 s. AC-75 says each read "answers in under 1 second". Up to four of the nine samples could take longer and CI would still pass. The two warm-up requests are not judged at all. The statement caps (30/30/20/15/15/15; measured 21/22/13/8/8/8) catch growth, whatever the runner's speed. The slowest single sample seen was 138 ms. Every review round carried this item to the story review. A hard ceiling on the maximum is the alternative.
2. **VEIN-148 and VEIN-149/150: new API shapes (D7).** `GET /people` now answers `{"people": [...], "next"}`, and `GET /role-assignments` answers `{"assignments": [...], "next"}`. Both used to answer a bare array. Both take `?limit=` (1–100, default 50) and `?after=`. People also takes `?q=`. `next` is absent on the last page. **Plan 4 (test suite upkeep) must adopt this shape** in its rewrite of the `cmd/vein-api` journeys. It must also page with `next` or search with `?q=` if a journey ever holds more than one page. Any client outside this repository that reads either endpoint breaks.
3. **VEIN-149: the People search is an unindexed substring scan (D6).** It matches a literal, case-insensitive substring of the name or staff ID, with no index. It took 9–11 ms at 5,000 people. A trigram index needs `pg_trgm` and a migration. Thai names stored in a different Unicode normal form will not match.
4. **VEIN-149: erased people and search.** QA's test `AC-73/inactive and erased people are listed as such, and an erased name is not found` shows that an erased person's old name and old staff ID no longer find them. Only the anonymised placeholder matches: a search for "erased" lists erased people, marked erased. No personal data is found this way. The remaining point is cosmetic; the suggested fix is to match erased rows by staff ID only.
5. **VEIN-148: the home link shows "Approvals (50+ waiting)", not a total (D11).** Once more pages are loaded, it sums them and shows "(107 waiting)" when the last page is in.
6. **VEIN-148: AC-72 and a listing added before the cursor (open question 3).** A listing added after the cursor shows on a later page. A listing that starts sooner than what the approver has already paged past is not inserted into pages already shown. It appears on the next refresh, and the screen refetches from page one after every decision.
7. **VEIN-149: the Roles person picker is a find box (open question 8).** It shows the pages of matches read so far (usually 50), with no hint that more match. If a page has no active person, it reads on page after page with no cap. It offers no "Try again" after a failed page; the user changes the search to retry.

**ACs whose evidence is weaker than their wording**

- **AC-75, "each answer in under 1 second":** judged on the median (item 1). The load test times the API inside one process over `httptest`. It does not cover network, TLS or browser time.
- **AC-75, "when the load test runs in CI … CI fails when any limit is passed":** shown by running CI's steps as bash, with negative checks. No GitHub Actions run has been seen, so the shared runner's speed is unmeasured. The plan estimates a GitHub runner at about 2× slower, against a margin of about 7–10×.
- **AC-74, "a fixed number of queries, whatever the number of requesters":** the count is fixed per decline (each declined requester resets the cache and the next pass reads again, VEIN-146 note 2), and `PreloadPeople` uses two statements per distinct track (VEIN-145 note 4). So the count is fixed with respect to the number of requesters, not absolutely.
- **AC-73, "searched by name or staff ID on the server":** a literal substring only (item 3).
- **AC-72, "the screen loads the next page on demand":** shown in Vitest only. Playwright was not run, and `e2e/phone.spec.ts` was type-checked and linted only. `playwright.json` dates from 2026-10-18.

**Risks for the pilot**

- **Approvals query JIT.** In the developer's EXPLAIN, about 43 ms of the ~60 ms candidates query is PostgreSQL JIT, caused by an overestimated plan. The real work is about 17 ms. In one QA run, a cold first request took 0.89 s, close to the 1 s promise. Warm-ups hide this from the load test. An approver's first open after a restart may feel slow on a phone. Turning JIT off for that query, or fixing the estimate, is the follow-up.
- **No GitHub Actions run** and **no Playwright run** have been seen for this story. The first real CI run may show a slower runner. Per the plan, look at the logged margins before changing anything, and never raise the limit.
- **CI time:** the load step takes about 2.5–2.8 minutes, because two load tests each seed their own hospital.
- **Plan 4** must adopt the new `/people` and `/role-assignments` shapes (item 2).
- **Next slow spot:** `trade.Candidates` (AC-40 reassign) still reads per person at scale.

**Non-blocking follow-ups for the small-change lane**

- **VEIN-145:** `trade/check.go:310` can mix shift versions if a caller writes without `reset` (latent; check against the cached shift instead); split `want` into chunks in `rules/check.go:285`; batch `PreloadPeople` by track (`rules/check.go:360`); name the `trade_key` column (`trade/check.go:54`); replace `slices.Contains` in loops with a set.
- **VEIN-146:** say in the `recheck` doc comment that the count is fixed per decline; run `prepare` only after a reset; wrap the `Person` error with the request ID.
- **VEIN-147:** return early from `prepareOpen` on an empty list; compare holder IDs without regard to case; the redundant second `InReach` loop, `InReach` per tree unit, and `TradesOf` per month.
- **VEIN-148:** turn the read-on recursion in `trade/queue.go:126` into a loop; test the read-on branch and the short page without a database; the cursor is applied after the join, with no index leading on `starts_at`; loaded pages refetch one after another after a decision (consider `maxPages`); the limit parsing is lenient ("+5", "007").
- **VEIN-149:** "Try again" on a failed read-on page; avoid the Strict Mode double fetch; cap the read-on, or filter active people on the server; the person panel closes and reopens silently as the search changes; mark the picker busy; a "narrow your search" hint; announce results (`role="status"`); make the search box's × reload the list; match erased rows by staff ID only; refetch only the active search after a change.
- **VEIN-150:** pin that creating a role no longer reloads assignments; add the mutation's `isPending` to "Show more"'s `disabled`; tests for a remove with two pages loaded and a failed "Show more"; in `page_test`, check the full order, a deleted cursor row, and mixed-case staff IDs; the grant check in `roles.go` runs twice.
- **VEIN-151:** a hard ceiling on the maximum sample (item 1); fix the approvals JIT; one shared seed for both load tests; in `hospital_story_line_test.go`, compare whole trimmed lines, walk all of `src/server` with `go/parser`, derive negative names from real declarations, drop the duplicate exact-literal pin, catch `GOFLAGS=-race`, use `slices.Concat`, and give a clearer message for a reformatted `-skip`; time any streaming read without the recorder.

## Recommendation

Accept. All four ACs pass with Check: PASS, every user story is met, and no ticket has an open blocking finding. Before accepting, confirm four things:
- Judging AC-75 on the median of nine, rather than on every answer, is acceptable. Otherwise ask for a hard ceiling on the maximum.
- Plan 4 will adopt the new `/people` and `/role-assignments` shapes, and no outside client reads them.
- An unindexed substring search for People is enough for the pilot.
- The approvals JIT follow-up is scheduled, and the first GitHub Actions run and a Playwright run are watched before the pilot.

## Decision (human gate)

- **Decision:** Accepted / Rejected
- **By:** name
- **Date:** YYYY-MM-DD
- **Notes:** ...conditions, or the follow-up tickets created from a rejection

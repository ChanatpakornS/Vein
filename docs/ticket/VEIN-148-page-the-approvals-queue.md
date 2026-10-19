---
id: VEIN-148
title: Page the approvals queue
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 4)
acs: [AC-72]
deferred: []
depends_on: []
status: done
---

# VEIN-148 — Page the approvals queue

## Goal

The approvals queue comes a page at a time on the server and in the app, with "Show more" and a home link that says when more than a page waits.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-72 | The approvals queue is paged by a cursor on the server and the app shows it page by page | — |

## Design notes

- `trade.QueuePage(ctx, tx, approverID, after *QueueKey, limit)` replaces `Queue`; cursor `[starts_at RFC 3339 nanos, listing id]`; new `httpapi/pages.go`.
- OpenAPI and server README updated; web `useApprovals` becomes an infinite query; the screen flattens pages with "Show more"; home link shows "Approvals (50+ waiting)".
- Web: `lib/api/trades.ts`, `ApprovalsScreen.tsx`, `ApprovalsLink.tsx`, i18n en/th, generated `schema.ts`.
- New tests `trade/queue_test.go`, `httpapi/approvals_pages_test.go`, `ApprovalsLink.test.tsx`. Full steps: the plan, Task 4.

## Implementation

### Round 1 — 2026-10-19

Commit `7527420` VEIN-148 feat(approvals): page the approvals queue. Base `7fedfc1`.

- Server: `trade.QueuePage`, `QueueKey`, `Queued` replace `Queue`; new `httpapi/pages.go` (`pageOf`, `pageCursor`); `listApprovals` paged with `next`; OpenAPI `PageLimit`, `PageAfter`, a 400 and `Approvals.next`; server README API rule 8.
- Web: `useApprovals` infinite query; `ApprovalsScreen` shows pages with "Show more"; `ApprovalsLink` shows "(N+ waiting)"; i18n en/th; `schema.ts` regenerated.
- Tests: `TestAC72TheApprovalsQueueComesAPageAtATime` (4 subtests), `TestAC72TheApprovalsQueueIsPagedOverTheAPI`, `ApprovalsLink.test.tsx`, and the AC-72 block in `Approvals.test.tsx` (as Task 4 prescribes).
- Red first; gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (83 files, 1,586 tests) pass. Playwright not run (no browser).
- Deviation: README rule 8 does not name `call.unitsAllowing`, which arrives in VEIN-149.

### Round 2 — 2026-10-19

Commit `b5dc071` VEIN-148 fix: count every loaded approvals page, key the queue from its ordering read, hold Show more while reloading.

- Feedback 1: `ApprovalsLink` sums every loaded page and keeps "+" while another follows. Test "AC-72 counts every loaded page, without a plus once the last is in".
- Feedback 2: `Queued` carries an unexported key from the ordering read; new `queuedOf` leaves out a listing whose shift the second read no longer finds. Test `TestAC72QueueKeysComeFromTheReadThatOrderedThem` (no database).
- Feedback 3: "Show more" is disabled while `queue.isFetching`. Test "AC-72 offers no more while the queue reloads, as after a decision".
- Ride-alongs: unused `l.closed_at` dropped; `pageCursor` uses `raw, _ := json.Marshal(key)`.
- Deviation: if leaving rows out empties a page while more follow, `QueuePage` reads on past it (prevents an index panic in `listApprovals`); untested, as it needs a shift to vanish between two reads in one transaction.
- gofmt, go vet, `go test -race ./...`; web format:check, lint, typecheck, check:api, vitest (1,593) pass.

## QA

### Round 2 — 2026-10-19

**Verdict: PASS.** Commit `e946f37` added `TestAC72QAAPageEmptiedBetweenTheReadsReadsOnAndEnds` (a transaction wrapper unpublishes rosters just before the second read: QueuePage reads on, terminates, and never returns an empty page with more), a vitest that "Show more" is held during the reload after a real decision, and one that the home link reads "(50+ waiting)", "(100+ waiting)", then "(107 waiting)". All three fail on the round 1 code. 52 AC-72 tests pass; Go suite 10,489 pass, 0 fail, 0 skipped; web format, lint, typecheck, check:api pass; vitest 1,595 pass. Playwright not run.

Coverage (`--ticket VEIN-148 --check` with vitest results): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `80abe7f` added Go tests `TestAC72QATheDefaultPageIsFiftyAndTiesPageByListingID`, `TestAC72QADecisionsBetweenPagesSkipAndRepeatNone`, `TestAC72QACursorsTheAPIDidNotOfferAndOtherOrganisations` (httpapi), `TestAC72QAAnApproverAbovePagesPastListingsNotRoutedToThem`, `TestAC72QATiesAtOneStartAndAListingAddedAtTheCursor`, `TestAC72QABoundsAndAnotherOrganisation` (trade), and vitest `ApprovalsPaging.qa.test.tsx` and `ApprovalsLink.qa.test.tsx`. 40 AC-72 tests pass. Go suite 10,481 pass, 0 fail, 0 skipped; web format, lint, typecheck, check:api pass; vitest 1,591 pass. Playwright not run (no browser).

Coverage (`--ticket VEIN-148 --check` with vitest results): `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, Check: PASS.

Note: a well-formed cursor the API never issued is accepted and reads a page after that key, within the organisation and the approver's units; "refused" means malformed, as the OpenAPI text says.

## Feedback

### Round 2 — 2026-10-19 (PASS)

Reviewed: `b5dc071` (code-improver) and QA round 2. The three fixes hold. The added read-on past an emptied page terminates (each call's cursor is strictly after the last), keeps the limit, recomputes `more`, never returns an empty page with a cursor, and skips no row.

**Blocking from the review:** none.

**Non-blocking (for the story review):**
1. `trade/queue.go:126` the read-on is recursion that re-reads the tree, holders and units per emptied page; a loop would read them once. Depth is bounded by vanishing pages.
2. `trade/queue.go:115` the read-on branch and the short page after a partial drop have no test; extracting the post-read step would make them testable without a database. (The emptied-page case is now covered by QA in `e946f37`.)
3. `trade/queue.go:121` a partial drop returns a short page with `more` true; harmless ("up to limit").
4. Still open from round 1: items 4, 5 and 8 (query plan at scale, sequential refetch of loaded pages, lenient limit parsing).

Result: done in round 2. AC-72 pass.

### Round 1 — 2026-10-19

Reviewed: `7527420` (code-improver) and QA round 1. The cursor came out clean: microsecond timestamps round-trip in UTC, ties broken by `(starts_at, id)` matching the `ORDER BY`, every malformed cursor is a 400, the limit is capped 1–100 with a default, the chunk loop ends, and a refetch after a decision rebuilds cursors from values so nothing repeats or is skipped.

**Blocking (for round 2):**
1. `web/src/features/home/ApprovalsLink.tsx:29` the home count uses only the first page. Once the queue screen has loaded every page (shared cache), 120 waiting reads "Approvals (50 waiting)" with no "+". Count every loaded page and keep "+" while another page follows; test two loaded pages with no `next`.
2. `server/internal/trade/queue.go:38` `Key()` takes `StartsAt` from the second read (`roster.ListedIn`) while the page was ordered by the first; a shift missing from the second read (roster unpublished in between) leaves a zero time, and the next page restarts from the top, repeating rows. Carry the ordering key from the candidate, or drop rows whose shift is missing.
3. `web/src/features/approvals/ApprovalsScreen.tsx:116` "Show more" is disabled only while fetching the next page; a click during the refetch after a decision cancels it and a decided row can stay shown. Disable it while `isFetching`.

**Non-blocking:**
4. `queue.go:201` the cursor is applied after the join and no `shifts` index leads with `starts_at`, so the read may sort all active listings; the doc comment claims page-bounded cost. Unmeasured; VEIN-151's load test times the approvals read.
5. `trades.ts:13` every loaded page refetches in sequence after a decision; consider `maxPages` for long queues.
6. `queue.go:190` `l.closed_at` is selected and never used (ride along).
7. `pages.go:49` the `json.Marshal` panic branch is unreachable (ride along).
8. `pages.go:25` `strconv.Atoi` accepts "+5" and "007"; harmless.


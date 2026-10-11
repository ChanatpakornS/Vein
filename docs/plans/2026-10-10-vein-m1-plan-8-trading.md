# Vein M1 Plan 8 — Trading Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-081. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** a nurse trades a shift in Vein, from release to approval. After
this plan:
- the holder of a published shift releases it before the cutoff, with an
  on-top amount and a reason where the shift's unit's toggles ask for them
  (AC-26), once (AC-27), and may cancel it (AC-30);
- a person sees each open shift inside their boundary, eligible or not,
  with their own rule results (AC-25), in Open for me, the calendar's
  counts and the dashboard (AC-18 to AC-20, Stage 2), and requests one,
  at most once at a time, and may withdraw (AC-28);
- the holder sees each request with ✅, ⚠️ or 🔶 and its detail, and picks
  one (AC-29). The trade goes to the nearest approvers who are not party
  to it, else to the Org Admins (AC-33, AC-34);
- an approver approves after a recheck (AC-36), with an override and a
  reason where a check fails at Override (AC-37), never where one blocks
  (AC-38), or rejects (AC-39). The taker's home unit's approvers get an
  FYI (AC-35);
- an approver posts a vacancy (AC-32), and inside the cutoff reassigns a
  shift directly (AC-40);
- listings expire at the cutoff, empty vacancies too (AC-31, AC-55,
  AC-56); edits, re-imports and deactivations settle the trades they touch
  (AC-17, AC-53, AC-54); two conflicting actions never both succeed
  (AC-52); and Open for me for a 50-person unit's month answers in well
  under a second (AC-59).

Every notice is in the app. Plan 9 sends them through LINE, and adds the
reminder and the digest.

**Architecture:**
- **One new package, `internal/trade`, over three new tables.**
  - **Storing:** migration 0019 adds `listings`, `trade_requests` and
    `trade_decisions`, and lets a notice name a shift. `state.go` holds the
    one state machine (`trade.Next`); `store.go` reads rows.
  - **Routing:** `route.go` finds who decides a shift's trade from the
    holders of `trade.approve` (`rbac.HoldersOf`), nearest level first,
    leaving out the parties (AC-33, AC-34).
  - **Checking:** `check.go` counts each party's trades, approved and
    pending, and the taker's pending takes, and hands them to Plan 7's
    `rules.Check`. `rules.Checker` reads once what many checks share, so a
    month of Open for me is one pass (AC-59).
  - **Acting:** `release.go`, `request.go`, `decide.go`, `vacancy.go` and
    `reassign.go`, one function per action. Each takes the listing's row
    lock, moves the state through `trade.Next`, writes the audit event and
    the notices, all in the caller's transaction. A second, conflicting
    action finds the state moved and gets `ErrAlreadyDecided` (AC-52).
  - **Keeping in step:** `sweep.go` expires listings at the cutoff, from a
    loop in `vein-api serve` that finds the organisations with due
    listings through one reviewed `SECURITY DEFINER` function (migration
    0020). `changes.go` cancels listings when a Roster Manager changes a
    shift, and settles a person's trades when they are deactivated.
  - **Reading:** `preview.go`, `queue.go`, `open.go` and `views.go` serve
    the shift's trade panel, the approvals queue, Open for me and the
    listing views.
- **Fifteen routes**, in `httpapi/trades.go`, `decisions.go` and
  `open.go`. Trading routes are `member` routes that check
  `trade.participate` themselves; deciding, posting and reassigning are
  `permitted` routes under `trade.approve`, `vacancy.post` and
  `shift.reassign` at the shift's unit.
- **The web app** adds a trade panel to the vein detail, four approver
  screens (approvals, decision, vacancy, reassignment), the Open for me
  tab, the calendar's counts, three dashboard sections and the trade
  notices' texts and links.

**Tech stack:** as Plan 7: Go 1.25, pgx v5, PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next, Vitest.
**No Go or npm package is added**; `go.mod`, `go.sum` and
`pnpm-lock.yaml` do not change.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-25 to AC-40, AC-52 to AC-56, AC-59; AC-18 to AC-20 for Stage 2;
  AC-17, AC-41 to AC-45 and AC-58 for context).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md),
  row 8.
- Plan 7, whose `rules.Check` this plan calls, and its hand-offs (D9,
  D14, "Not in this plan"):
  [`2026-10-10-vein-m1-plan-7-rule-engine.md`](2026-10-10-vein-m1-plan-7-rule-engine.md).
- Plan 5, whose listing views this plan extends:
  the vein list, calendar, dashboard and vein detail.
- `src/server/README.md`: the commands, the settings and the tenancy rules.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md`, and the web standards that
  `AGENTS.md` names for `.ts` and `.tsx` files.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says.
- A test that proves an AC carries its id: `TestAC36…`, a subtest
  `AC-36/…`, or a Vitest `describe` or `it` starting `AC-36`.
- Every tenant table follows the README's tenancy rules: `org_id DEFAULT
  current_org_id()`, composite keys and foreign keys with `org_id`, named
  constraints, row-level security with the one `tenant_isolation` policy
  on `current_org_id()`. `TestAC58EveryTableHasTheTenantPolicy` guards it.
  A `SECURITY DEFINER` function is listed in `reviewedDefiners`
  (`internal/db/db_test.go`) and returns no set.
- Migrations are forward-only, and each is pinned by its SHA-256 in
  `internal/db/migration_pins_test.go`.
- Every route is in `routes.go` and `openapi.json`
  (`TestRoutesMatchTheContract`). Every permitted route has a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403`, and calls
  `authorize` (`TestAC58EveryRouteChecksAccess`). Every error code has a
  text in `th.json` and `en.json`
  (`TestEveryErrorCodeHasATextInBothLanguages`).
- `openapi.json` is formatted by hand, not by Prettier: keep the diffs'
  layout. A task that changes it runs `pnpm gen:api` and commits
  `src/web/src/api/schema.ts` with it, so `pnpm check:api` passes after
  every task. The generated file is not printed here.
- The web app uses TanStack Query for the server's data and
  `useQueryParams` for the query string. A page that reads the query
  string renders inside a Suspense boundary. The CSP allows no inline
  style. Every text is in `th.json` and `en.json`; Thai dates show the
  Buddhist-era year. Render is pure: read the clock in a state
  initialiser, not in render (`react-hooks/purity`).
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was written and run in a
throwaway clone of the repository at VEIN-081's state (commit `9c073d7`),
task by task, on PostgreSQL 16 in a scratch database.
- **Go:** after each task, `gofmt -l`, `go vet` and the tests of the
  packages it touches passed. After Task 16, `go test -count=1 ./...` and
  `go test -race -count=1 ./...` passed: 21 packages, `internal/trade` new
  among them. `go.mod` and `go.sum` did not change.
  - `golangci-lint run ./...` reports 32 existing issues in files this
    plan does not touch, and none in its own.
- **Web:** after each of Tasks 10 to 15, `pnpm format:check`, `lint`,
  `typecheck`, `test` and `check:api` passed, and after each of Tasks 12
  to 15, `pnpm build` too; from Task 14 it lists the four new pages.
  After Task 15: 51 test files, 685 tests.
- **AC-59:** `TestAC59OpenForMeForAMonthTakesUnderASecond` (Task 12)
  checked 98 listings of a 50-person ward's month, with rule results, in
  about 110 ms on the verification machine.
- **Reproduction:** applying this document's blocks in order to a fresh
  clone at `9c073d7` (new files written, diffs through `git apply`, then
  `pnpm gen:api`) gave exactly the verified tree.
- **Red runs:** each task's tests were run on the tree before the task,
  with only its tests added; the expected failures below are what they
  printed. Task 16's journey passes at once: it proves Tasks 1 to 15
  together.
- **Unverified:**
  - the screens in a real browser. Plan 5's Playwright suite
    (`pnpm test:e2e`) was not run, and this plan adds no Playwright test.
    Vitest with jsdom checks the screens;
  - the sweep under a real clock in production: its tests drive it with a
    given time and a short interval;
  - adopting PR #7's `Button`, `Card`, `MenuLink` and `Notice` components
    (D18): the PR was a draft when this plan was written, so the screens
    use the existing primitives.

---

## Decisions

Under the gate waiver of 2026-10-04, the orchestrator adopts the
recommended answer of each decision and records it. None needs an outside
account, a cost or a supplier, so no task waits; the open questions at the
end ask the product owner to confirm the readings of the story.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where do trades live? | **Three tables (migration 0019): `listings`, `trade_requests`, `trade_decisions`.** A listing's state moves only through `trade.Next(kind, state, event)`; the tables' checks hold what must always be true (one active listing per shift, one live request per person and listing, a picked request while pending, `closed_at` exactly when closed). | One state machine in Go is tested on its own (`TestListingStates`); the database refuses anything the machine would never produce. |
| D2 | Who decides a trade (AC-33, AC-34)? | **The holders of `trade.approve` whose assignment is at the shift's unit, else at its nearest ancestor that has one, leaving out the holder and the picked requester; when no level has anyone left, the Org Admins whose assignment covers the unit.** All of them are told; any one of them decides. | AC-33 and AC-34 as written. An Org Admin assignment makes no level, so a ward's approver is not skipped because the root has an Org Admin. |
| D3 | Who may act on a decision? | **A person who holds `trade.approve` at the shift's unit and is not a party** (`approver_conflict`, 403). A vacancy's approver may approve any request but their own. | A party's own trade is the conflict of AC-34. `authorize` already reads a grant at a unit and its subtree. |
| D4 | When do the rules run, and what does each outcome allow? | **On the trade panel and Open for me (results only), at request and at pick (a Block refuses with the report, `trade_blocked`), and at approval (rechecked: Block refuses, Override needs `override` and the Rule Override permission with a reason, Warn needs nothing).** | AC-41, AC-36 to AC-38. The results are shown everywhere a decision is taken. |
| D5 | What do the rules count of trades still pending? | **The taker's pending takes join their schedule as if held, and the trade quota counts approved and pending trades given and taken in the shift's month, other than the one being checked.** | Plan 7, D9 and D14 left this to trading: a nurse cannot take two pending night shifts the rules would refuse together. |
| D6 | What does a recheck decline (AC-53)? | **Only a request whose requester is no longer active, or no longer eligible (track, rank, unit, boundary).** Rule failures stay results for the holder and the approver to see. The holder's or approver's review writes the declines, even on a `GET`. | A rule failure may become a pass, or be overridden; eligibility cannot. AC-53: "declined with the reason". |
| D7 | Do vacancies and reassignments count in the trade quota? | **No.** Only releases, approved or pending, count, for the holder who gave and the taker who took. | A vacancy fills a gap the unit made, and a reassignment is the approver's act, not the nurse's; neither is a trade the quota limits. |
| D8 | Is a trade exactly at the cutoff allowed, and what does a late decision do? | **No: reaching the cutoff is too late, as Plan 7's D6. A decision after the cutoff expires the listing and fails with `expired` (409); the expiry is committed although the call fails.** | AC-55. Committing the expiry means the screen, refreshed, shows the listing as it is. |
| D9 | How do listings expire at the cutoff (AC-31, AC-56)? | **A loop in `vein-api serve` every minute.** It finds the organisations with due listings through `orgs_with_due_listings(now)`, a reviewed `SECURITY DEFINER` function returning `uuid[]` (migration 0020), then expires each organisation's in its own transaction, skipping rows another transaction holds. Every action checks the cutoff itself. | Row-level security hides other organisations from the sweep; one narrow, reviewed function is the README's way through. A minute late is harmless, since no action succeeds after the cutoff. |
| D10 | How are people told? | **In-app notices, which now name the shift (`notifications.shift_id`), one kind per event.** Deleting a shift keeps its notices and forgets the shift. Plan 9 sends them through LINE. | The roadmap gives LINE to Plan 9. A notice leads to the vein detail. |
| D11 | What does a roster change do to a listing (AC-17)? | **Editing or removing a listed shift, by hand or by re-import, cancels its active listing (reason `shift_changed`), declines its requests and tells everyone involved,** before the change is saved. | AC-17, Plan 4's carry-over. A trade must never move a shift the Roster Manager just changed. |
| D12 | What may a vacancy be (AC-32)? | **A shift of a unit and month whose roster is published, posted before its cutoff, with no holder, no on-top amount and no reason; its minimum rank by default the lowest of the type's track.** Its approver's approval of a request is the pick and the approval at once. | A vacancy is traded, and only published shifts are (AC-14). AC-32's default rank. |
| D13 | What may an emergency reassignment do (AC-40)? | **Only inside the cutoff and before the shift starts. Candidates are the active people of the shift's track within reach of its unit, each with their results (the cutoff and the trade quota left out). Any Block or Override failure needs an override and the Rule Override permission; an overlap is never overridable. A reason is always required. The approver may not take it or hold it.** | AC-40 as written; a person cannot work two shifts at once whatever anyone approves. |
| D14 | What does a deactivation settle (AC-54)? | **Their live requests are withdrawn (`requester_inactive`), their listings cancelled (`holder_inactive`), and each future shift they hold is flagged in a notice to the nearest Roster Managers of its unit.** The shift keeps its holder until a Roster Manager changes it. | AC-54. Vein does not guess who covers a shift. |
| D15 | What does Open for me show (AC-20, AC-25)? | **The open listings of the person's own track, other than their own, whose unit is within reach of one of their units, eligible or not, with their results, for at most 42 days.** Pending listings are not shown. The calendar's counts and the dashboard's soonest five come from it. | AC-25: "inside a person's boundary that they cannot book"; another track's shifts are never bookable and would crowd the list. 42 days is the listing views' range. |
| D16 | How are trading routes guarded? | **Release, request, pick, cancel, withdraw and the views are `member` routes that check `trade.participate` at some unit; deciding, posting and reassigning are `permitted` routes under `trade.approve`, `vacancy.post` and `shift.reassign`, authorised at the shift's or the vacancy's unit.** | A shift may be outside every unit where the person holds Staff; what decides is that they trade at all, and the boundary check (AC-22). |
| D17 | What is in the approvals queue (AC-18, AC-33)? | **Each pending release routed to the approver, and each open vacancy with a live request at a unit routed to them,** soonest shift first. | A vacancy's request waits on the approver as a pending release does. |
| D18 | Which components do the new screens use? | **The existing primitives.** PR #7's `Button`, `Card`, `MenuLink` and `Notice` were in a draft PR when this plan was written; a later ticket adopts them once it merges. `globals.css` and the staff dashboard's layout are not restyled. | Building on an unmerged PR would block every web task. |
| D19 | Which toggles shape a release? | **The shift's unit's, for its track (Plan 7, D5): a required reason, and whether the on-top field shows.** On-top is whole baht, 1 to 100,000; a reason at most 500 characters. | AC-26 and AC-44's toggles. |
| D20 | How do two conflicting actions resolve (AC-52)? | **Every action locks the listing's row, then moves its state through `trade.Next`; the second finds the state moved and gets `already_decided` (409). Approve and reassign take the organisation's lock first,** so two decisions never hand two shifts to one person past a rule. | AC-52, and the rules' counts stay true under concurrency. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| Plan 4, AC-14 | A published shift "can be traded"; a Draft's shift reads as missing | 4 |
| Plan 4, AC-15 | The minimum rank does not change when the shift is traded | 6 |
| Plan 4, AC-16 and AC-17 | A re-import that removes a listed shift cancels its listing first and tells everyone involved | 9 |
| Plan 4, AC-17 | Editing a listed shift cancels the listing and tells everyone involved | 9 |
| Plan 5, AC-18 to AC-21 | Stage 2: trades on the dashboard, counts on the calendar, Open for me, the on-top amount and trade history in the detail | 12, 13, 15 |
| Plan 7, D9 and D14 | `rules.Check` is the seam; trading counts trades and pending trades, refuses an inactive party, and handles `ErrOwnShift`, `db.ErrNotFound` and `ErrInvalidInput` | 3 to 7 |
| Plan 7, AC-41, AC-42, AC-45 | Refusing on Block and Override at request, pick and approval; pending trades in the schedule | 3, 5, 6 |
| Plan 7, "Not in this plan" | AC-59 over a month of checks: `rules.Checker` reads once | 3, 12 |
| Roadmap, AC-58 | Every new table and route keeps organisations apart | 1, 10, 11 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size |
|---|---|---|---|---|
| 1 | Store listings, requests and decisions | AC-27 (refusal → 4), AC-52 (states; actions → 4 to 6), AC-58 | VEIN-081 | M |
| 2 | Route a trade to its approvers | AC-33, AC-34 (notices → 5, queue → 11) | 1 | S |
| 3 | Check trades with pending trades and counts | AC-42, AC-45 for trades (Plan 7's carry-over), AC-59 (Open for me → 12) | 2 | M |
| 4 | Release and cancel a shift | AC-26, AC-27, AC-30 (API → 10, screen → 13) | 3 | M |
| 5 | Request, withdraw and pick | AC-28, AC-29, AC-41, AC-53, AC-52 (API → 10, screen → 13) | 4 | M |
| 6 | Approve, override and reject | AC-35, AC-36 to AC-39, AC-52, AC-55, AC-15 (API → 11, screens → 14) | 5 | M |
| 7 | Post vacancies and reassign in an emergency | AC-32, AC-40 (API → 11, screens → 14) | 6 | M |
| 8 | Expire listings at the cutoff | AC-31, AC-56 | 7 | S |
| 9 | Cancel listings on roster changes and deactivation | AC-17, AC-16, AC-54 | 8 | S |
| 10 | Release, request and pick over the API | AC-25 to AC-30, AC-41, AC-52 over the API; AC-58 | 9 | M |
| 11 | Decide trades over the API | AC-32, AC-33, AC-36 to AC-40, AC-55 over the API; AC-58 | 10 | M |
| 12 | List open shifts and trades over the API | AC-18 to AC-21 (Stage 2) and AC-25 over the API (screens → 13, 15), AC-59 | 11 | M |
| 13 | Trade a shift from its page | AC-25 to AC-30, AC-41, AC-52 in the browser; AC-21 on-top | 12 | M |
| 14 | Decide trades in the browser | AC-32, AC-33, AC-36 to AC-40, AC-55 in the browser | 13 | M |
| 15 | Show open shifts and trades in the listing views | AC-18, AC-19, AC-20 (Stage 2), AC-25 in the browser; trade notices | 14 | M |
| 16 | Prove a trade end to end | AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36 through the real server | 15 | S |

The tickets run one at a time, in this order: each task builds on the
names of the one before, Tasks 10 to 12 change the same contract and
error list, and Tasks 10 to 15 the same text files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/migrations/0019_trading.sql` | `listings`, `trade_requests`, `trade_decisions`; notices naming a shift | 1 |
| `src/server/internal/db/migrations/0020_trade_sweep.sql` | `orgs_with_due_listings`, the sweep's one way across organisations | 8 |
| `src/server/internal/db/migration_pins_test.go`, `db_test.go`, `tenant_guard_test.go`, `testdata/migration0016_cases.sql` | Pins, the reviewed definer, and 0016's case that counts the notices' keys | 1, 8 |
| `src/server/internal/trade/state.go`, `store.go` | States, the one state machine, reading rows | 1 |
| `src/server/internal/rbac/store.go` | `HoldersOf`: who holds a permission where | 2 |
| `src/server/internal/trade/route.go` | Who decides a shift's trade | 2 |
| `src/server/internal/rules/check.go` | `Checker`, which reads once for many checks; `Request.Adds` | 3 |
| `src/server/internal/trade/check.go` | Trades and pending takes counted for the rules | 3 |
| `src/server/internal/notice/notice.go` | The trade notices' kinds; `About` | 4 |
| `src/server/internal/trade/release.go`, `request.go`, `decide.go` | Release and cancel; request, withdraw, review and pick; approve and reject | 4–6 |
| `src/server/internal/roster/store.go` | `Hand` a shift over; `AddVacancy` | 6, 7 |
| `src/server/internal/trade/vacancy.go`, `reassign.go` | Vacancies; emergency reassignment | 7 |
| `src/server/internal/trade/sweep.go`, `cmd/vein-api/main.go`, `README.md` | Expiry at the cutoff, the sweeper in `serve` | 8 |
| `src/server/internal/trade/changes.go`; `httpapi/rosters.go`, `roster_import.go`, `people.go` | Roster changes and deactivation settle trades | 9 |
| `src/server/internal/trade/preview.go`, `queue.go`, `open.go`, `views.go`; `roster/views.go` | The trade panel, the approvals queue, Open for me, a person's trades | 10–12 |
| `src/server/internal/httpapi/trades.go`, `decisions.go`, `open.go`, `veins.go`, `notices.go`, `routes.go`, `errors.go`, `openapi.json` | Fifteen routes, their errors and contract; listings in the listing views | 10–12 |
| `src/server/internal/httpapi/vein023_acceptance_test.go`, `admin_qa_helpers_test.go` | The 403 sweep's cases for the new permitted routes | 11 |
| `src/web/src/api/trades.ts`, `notices.ts`, `veins.ts`, `schema.ts` | Trading's queries and changes | 10–15 |
| `src/web/src/components/TradePanel.tsx`, `RuleReport.tsx` | The vein detail's trade panel; a report with its failing checks | 13, 14 |
| `src/web/src/screens/ApprovalsScreen.tsx`, `DecisionScreen.tsx`, `VacancyScreen.tsx`, `ReassignScreen.tsx`; `app/(member)/approvals/…`, `vacancies/new`, `shifts/reassign` | The approver's screens and their pages | 14 |
| `src/web/src/screens/VeinListScreen.tsx`, `CalendarScreen.tsx`, `HomeScreen.tsx`, `VeinDetailScreen.tsx`; `components/MyTrades.tsx`, `OpenSoon.tsx`, `VeinRow.tsx`, `Notices.tsx` | Open for me, the calendar's counts, the dashboard's trades, trade notices | 12–15 |
| `src/web/src/i18n/th.json`, `en.json` | Error texts and the screens' texts | 10–15 |
| `src/web/src/test/trades.ts`, `session.ts` | Trading fixtures for the screen tests | 13, 15 |
| `src/server/cmd/vein-api/trade_journey_test.go` | A trade through the real server | 16 |
| `*_test.go`, `*.test.tsx` | The tests | 1–16 |

---

### Task 1: Store listings, requests and decisions (AC-27, AC-52, AC-58)

The tables and the one state machine every later task moves listings
through (D1). No action exists yet.

- **Migration 0019** adds `listings`, `trade_requests` and
  `trade_decisions`, each by the tenancy rules, and lets a notice name a
  shift (`notifications.shift_id`, with the new kinds; D10). Its checks
  hold the invariants: `listings_one_active` (AC-27),
  `trade_requests_one_live` (AC-28), a picked request exactly while
  pending or approved, `closed_at` exactly when closed, a vacancy with no
  on-top amount, no reason and no pending state, and a reason on every
  override and reassignment.
- **Migration 0016's case 23** counted the notices' foreign keys; it now
  counts four.
- **`trade.Next(kind, state, event)`** is the state machine: an event the
  kind never allows is `ErrWrongKind`; any other move the state does not
  allow is `ErrAlreadyDecided`, since only another action can have moved
  the listing (AC-52).
- **`store.go`** reads a listing, a shift's active listing, a listing's
  requests and one request; another organisation's read as missing.

**Files:**
- Create: `src/server/internal/db/migrations/0019_trading.sql`, `src/server/internal/trade/state.go`, `src/server/internal/trade/store.go`
- Test: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/db/testdata/migration0016_cases.sql`, `src/server/internal/trade/fixture_test.go`, `src/server/internal/trade/state_test.go`, `src/server/internal/trade/store_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 9a1d4f0..91a9e0f 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -34,6 +34,7 @@ var migrationPins = map[string]string{
 	"0016_notifications.sql":  "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
 	"0017_audit_targets.sql":  "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
 	"0018_rule_settings.sql":  "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
+	"0019_trading.sql":        "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Change `src/server/internal/db/testdata/migration0016_cases.sql`:

```diff
diff --git a/src/server/internal/db/testdata/migration0016_cases.sql b/src/server/internal/db/testdata/migration0016_cases.sql
index d10bdc2..b565c4d 100644
--- a/src/server/internal/db/testdata/migration0016_cases.sql
+++ b/src/server/internal/db/testdata/migration0016_cases.sql
@@ -181,7 +181,7 @@ SELECT pg_temp.tr('19 B''s person in A''s notice', $q$SELECT pg_temp.ins_notice(
 SELECT pg_temp.tr('20 an unknown person', $q$SELECT pg_temp.ins_notice(p_person => 'a0160000-0000-4000-8000-000000000049')$q$, '23503', 'notifications_person_fk');
 SELECT pg_temp.tr('21 B''s roster in A''s notice', $q$SELECT pg_temp.ins_notice(p_roster => 'b0160000-0000-4000-8000-000000000061')$q$, '23503', 'notifications_roster_fk');
 SELECT pg_temp.tr('22 an unknown roster', $q$SELECT pg_temp.ins_notice(p_roster => 'a0160000-0000-4000-8000-000000000069')$q$, '23503', 'notifications_roster_fk');
-SELECT pg_temp.ck('23 three foreign keys, the person and roster keys composite with org_id', $q$(SELECT count(*) FROM pg_constraint WHERE conrelid='notifications'::regclass AND contype='f') = 3 AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_person_fk') = 'FOREIGN KEY (org_id, person_id) REFERENCES persons(org_id, id)' AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_roster_fk') = 'FOREIGN KEY (org_id, roster_id) REFERENCES rosters(org_id, id)'$q$);
+SELECT pg_temp.ck('23 four foreign keys (0019 adds the shift''s), the person and roster keys composite with org_id', $q$(SELECT count(*) FROM pg_constraint WHERE conrelid='notifications'::regclass AND contype='f') = 4 AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_person_fk') = 'FOREIGN KEY (org_id, person_id) REFERENCES persons(org_id, id)' AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_roster_fk') = 'FOREIGN KEY (org_id, roster_id) REFERENCES rosters(org_id, id)'$q$);
 
 SELECT '== E deletes';
 SELECT pg_temp.tr('24 delete Ann, who has notices (records; may change if a cascade is added)', $q$DELETE FROM persons WHERE id = 'a0160000-0000-4000-8000-000000000041'$q$, '23503', 'notifications_person_fk');
```

Create `src/server/internal/trade/fixture_test.go`:

```go
package trade_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// bangkok is the organisations' default zone (AC-57).
var bangkok = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return loc
}()

// november is the month the fixture rosters: plain data, never today's
// month, since every action is given its time.
var november = roster.Month{Year: 2026, Month: time.November}

// at is hh:00 on day of November 2026 in Bangkok.
func at(day, hh int) time.Time { return time.Date(2026, time.November, day, hh, 0, 0, 0, bangkok) }

// fixture is AC-24's hospital: Hospital → Surgery (a boundary) → Ward 5A,
// Ward 5B; Hospital → Medicine (a boundary) → Ward 3A. One Nursing track
// (RN, Senior RN) and three shift types: ช 07:00, บ 15:00 and ด 23:00,
// 8 hours each. Ann is at home in Ward 5A, Cat in Ward 5B, Dee in Surgery
// and Eve in Ward 3A, all RNs; Pat holds Approver at Ward 5A and Sam at
// Surgery, both at home there; Oli is the Org Admin, at the root.
type fixture struct {
	pool                                    *db.AppPool
	org                                     org.Org
	surgery, ward, ward5b, medicine, ward3a org.Unit
	nursing                                 track.Track
	morning, afternoon, night               shifttype.Type
	ann, cat, dee, eve, pat, sam, oli       people.Person
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, u := range []struct {
			to       *org.Unit
			parent   *string
			name     string
			boundary bool
		}{
			{&f.surgery, &o.RootUnitID, "Surgery", true},
			{&f.ward, &f.surgery.ID, "Ward 5A", false},
			{&f.ward5b, &f.surgery.ID, "Ward 5B", false},
			{&f.medicine, &o.RootUnitID, "Medicine", true},
			{&f.ward3a, &f.medicine.ID, "Ward 3A", false},
		} {
			if *u.to, err = org.AddUnit(ctx, tx, *u.parent, u.name); err != nil {
				return err
			}
			if u.boundary {
				if err := org.SetBoundary(ctx, tx, u.to.ID, true); err != nil {
					return err
				}
			}
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"}); err != nil {
			return err
		}
		for _, st := range []struct {
			to    *shifttype.Type
			code  string
			start int
		}{{&f.morning, "ช", 7}, {&f.afternoon, "บ", 15}, {&f.night, "ด", 23}} {
			if *st.to, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: st.code, Label: st.code, Start: st.start * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
				return err
			}
		}
		for _, p := range []struct {
			to       *people.Person
			id, name string
			home     string
			role     rbac.BuiltinRole
		}{
			{&f.ann, "N0001", "Ann", f.ward.ID, ""},
			{&f.cat, "N0002", "Cat", f.ward5b.ID, ""},
			{&f.dee, "N0003", "Dee", f.surgery.ID, ""},
			{&f.eve, "N0004", "Eve", f.ward3a.ID, ""},
			{&f.pat, "P0001", "Pat", f.ward.ID, rbac.Approver},
			{&f.sam, "P0002", "Sam", f.surgery.ID, rbac.Approver},
			{&f.oli, "A0001", "Oli", o.RootUnitID, rbac.OrgAdmin},
		} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.id, Name: p.name, TrackID: f.nursing.ID,
				RankID: f.nursing.Ranks[0].ID, HomeUnitID: p.home}); err != nil {
				return err
			}
			if p.role != "" {
				if _, err := rbac.Assign(ctx, tx, p.to.ID, p.home, rbac.RoleRef{Builtin: p.role}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return f
}

// in runs fn in a committed transaction of the fixture's organisation.
func (f fixture) in(t *testing.T, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error { return fn(context.Background(), tx) })
}

// shift commits p's shift of type st on day of November in unit u's
// published roster and returns its ID.
func (f fixture) shift(t *testing.T, u org.Unit, p people.Person, st shifttype.Type, day int) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, u.ID, november)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: u.ID, Month: november, Loc: bangkok},
			november.Date(day), st, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		_, _, err = roster.Publish(ctx, tx, r.ID)
		return err
	})
	return id
}
```

Create `src/server/internal/trade/state_test.go`:

```go
package trade_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// The story's listing states: every allowed move, and every other move of
// every kind, state and event refused.
func TestListingStates(t *testing.T) {
	allowed := []struct {
		ac    string
		kind  trade.Kind
		from  trade.State
		event trade.Event
		to    trade.State
	}{
		{"AC-29", trade.KindRelease, trade.Open, trade.EventPick, trade.Pending},
		{"AC-36", trade.KindRelease, trade.Pending, trade.EventApprove, trade.Approved},
		{"AC-39", trade.KindRelease, trade.Pending, trade.EventReject, trade.Open},
		{"AC-28", trade.KindRelease, trade.Pending, trade.EventDrop, trade.Open},
		{"AC-30", trade.KindRelease, trade.Open, trade.EventCancel, trade.Cancelled},
		{"AC-30", trade.KindRelease, trade.Pending, trade.EventCancel, trade.Cancelled},
		{"AC-31", trade.KindRelease, trade.Open, trade.EventExpire, trade.Expired},
		{"AC-31", trade.KindRelease, trade.Pending, trade.EventExpire, trade.Expired},
		{"AC-32", trade.KindVacancy, trade.Open, trade.EventApprove, trade.Approved},
		{"AC-17", trade.KindVacancy, trade.Open, trade.EventCancel, trade.Cancelled},
		{"AC-56", trade.KindVacancy, trade.Open, trade.EventExpire, trade.Expired},
	}
	ok := map[string]bool{}
	for _, c := range allowed {
		ok[fmt.Sprint(c.kind, c.from, c.event)] = true
		t.Run(fmt.Sprintf("%s/%s %s on %s is %s", c.ac, c.kind, c.from, c.event, c.to), func(t *testing.T) {
			got, err := trade.Next(c.kind, c.from, c.event)
			if err != nil || got != c.to {
				t.Errorf("Next = %q, %v; want %q", got, err, c.to)
			}
		})
	}
	states := []trade.State{trade.Open, trade.Pending, trade.Approved, trade.Cancelled, trade.Expired}
	events := []trade.Event{trade.EventPick, trade.EventApprove, trade.EventReject, trade.EventDrop, trade.EventCancel,
		trade.EventExpire}
	for _, kind := range []trade.Kind{trade.KindRelease, trade.KindVacancy} {
		for _, from := range states {
			for _, e := range events {
				if ok[fmt.Sprint(kind, from, e)] {
					continue
				}
				want := trade.ErrAlreadyDecided
				if kind == trade.KindVacancy && (e == trade.EventPick || e == trade.EventReject || e == trade.EventDrop) {
					want = trade.ErrWrongKind
				}
				t.Run(fmt.Sprintf("AC-52/%s %s on %s is refused", kind, from, e), func(t *testing.T) {
					if got, err := trade.Next(kind, from, e); !errors.Is(err, want) {
						t.Errorf("Next = %q, %v; want %v", got, err, want)
					}
				})
			}
		}
	}
	for _, s := range states {
		if s.Active() != (s == trade.Open || s == trade.Pending) {
			t.Errorf("%s.Active() = %v", s, s.Active())
		}
	}
}
```

Create `src/server/internal/trade/store_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// listRaw commits a listing of shiftID in state open, listed by personID,
// straight into the table, and returns its ID.
func (f fixture) listRaw(t *testing.T, shiftID, personID string) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id::text`,
			shiftID, personID).Scan(&id)
	})
	return id
}

// AC-27: a shift has at most one listing that is open or pending; once it
// closes, the shift may be listed again.
func TestAC27AShiftHasOneActiveListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	first := f.listRaw(t, shift, f.ann.ID)

	t.Run("AC-27/a second active listing is refused", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)`,
				shift, f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23505", "listings_one_active") {
			t.Errorf("second listing: %v, want listings_one_active", err)
		}
	})
	t.Run("AC-27/the active listing is the shift's", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok || l.ID != first || l.State != trade.Open || l.Kind != trade.KindRelease || l.ListedBy != f.ann.ID {
				t.Errorf("ActiveFor = %+v, %v, %v; want listing %s, open", l, ok, err, first)
			}
			return nil
		})
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE listings SET state = 'cancelled', closed_at = now() WHERE id = $1", first)
		return err
	})
	t.Run("AC-27/a closed listing leaves the shift free to list again", func(t *testing.T) {
		second := f.listRaw(t, shift, f.ann.ID)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			l, ok, err := trade.ActiveFor(ctx, tx, shift)
			if err != nil || !ok || l.ID != second {
				t.Errorf("ActiveFor = %+v, %v, %v; want %s", l, ok, err, second)
			}
			old, err := trade.Get(ctx, tx, first)
			if err != nil || old.State != trade.Cancelled || old.ClosedAt.IsZero() {
				t.Errorf("Get(first) = %+v, %v; want it cancelled and closed", old, err)
			}
			return nil
		})
	})
}

// AC-58: another organisation's listings and requests read as missing.
func TestAC58AnotherOrganisationsListingsAreNotFound(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	listing := f.listRaw(t, shift, f.ann.ID)
	var request string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
			listing, f.cat.ID).Scan(&request)
	})
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := trade.Get(ctx, tx, listing); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get = %v, want not found", err)
		}
		if _, err := trade.GetRequest(ctx, tx, request); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("GetRequest = %v, want not found", err)
		}
		if _, ok, err := trade.ActiveFor(ctx, tx, shift); ok || err != nil {
			t.Errorf("ActiveFor = %v, %v; want none", ok, err)
		}
		if rs, err := trade.Requests(ctx, tx, listing); len(rs) != 0 || err != nil {
			t.Errorf("Requests = %v, %v; want none", rs, err)
		}
		return nil
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rs, err := trade.Requests(ctx, tx, listing)
		if err != nil || len(rs) != 1 || rs[0].ID != request || rs[0].State != trade.RequestActive || rs[0].RequesterID != f.cat.ID {
			t.Errorf("Requests = %+v, %v; want Cat's active request", rs, err)
		}
		return nil
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade && go test ./internal/db -run TestEmbeddedMigrationsMatchTheirPins
```

Expected: `go vet` fails: `no non-test Go files in …/internal/trade`.

- [ ] **Step 3: Write the migration**

Create `src/server/internal/db/migrations/0019_trading.sql`:

```sql
-- Trading (AC-26 to AC-40, AC-52 to AC-56): the listings of released
-- shifts and vacancies, the requests people make for them, and the
-- decisions approvers take; and in-app notices about a shift. These tables
-- follow the server README's tenancy rules.
--
-- A listing offers one shift: released by its holder (kind release,
-- AC-26) or posted unassigned by an approver (kind vacancy, AC-32). Its
-- state is open, pending once the holder picks a request (AC-29), then
-- approved, cancelled (AC-30) or expired (AC-31). A vacancy goes from open
-- straight to approved: the approver's pick is the approval. A shift has
-- at most one listing that is open or pending (listings_one_active,
-- AC-27). picked_request_id is the picked request while the listing is
-- pending and the approved one once it is approved. on_top is the whole
-- baht a holder offers on top of the shift's pay, and reason why they
-- release it (AC-26, AC-44's toggles). closed_at is set exactly when the
-- listing leaves open and pending. Deleting a shift, which a Roster
-- Manager may do (AC-17), deletes its listings, their requests and their
-- decisions with it; the audit log keeps their history.
CREATE TABLE listings (
    id                uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL DEFAULT current_org_id() CONSTRAINT listings_org_id_fkey REFERENCES orgs (id),
    shift_id          uuid NOT NULL,
    kind              text NOT NULL CONSTRAINT listings_kind_check CHECK (kind IN ('release', 'vacancy')),
    listed_by         uuid NOT NULL,
    on_top            integer CONSTRAINT listings_on_top_check CHECK (on_top BETWEEN 1 AND 100000),
    reason            text CONSTRAINT listings_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    state             text NOT NULL DEFAULT 'open' CONSTRAINT listings_state_check
                          CHECK (state IN ('open', 'pending', 'approved', 'cancelled', 'expired')),
    picked_request_id uuid,
    created_at        timestamptz NOT NULL DEFAULT now(),
    closed_at         timestamptz,
    CONSTRAINT listings_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT listings_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id) ON DELETE CASCADE,
    CONSTRAINT listings_listed_by_fk FOREIGN KEY (org_id, listed_by) REFERENCES persons (org_id, id),
    CONSTRAINT listings_picked_check CHECK ((state IN ('pending', 'approved')) = (picked_request_id IS NOT NULL)),
    CONSTRAINT listings_closed_check CHECK ((state IN ('open', 'pending')) = (closed_at IS NULL)),
    CONSTRAINT listings_vacancy_check CHECK (kind = 'release' OR (on_top IS NULL AND reason IS NULL AND state <> 'pending'))
);

-- AC-27: one active listing per shift. The full index on the shift is what
-- listings_shift_fk looks up when a shift is deleted; the partial one on
-- the state is what the open shifts are browsed by (AC-20, AC-59).
CREATE UNIQUE INDEX listings_one_active ON listings (org_id, shift_id) WHERE state IN ('open', 'pending');
CREATE INDEX listings_shift ON listings (org_id, shift_id);
CREATE INDEX listings_listed_by ON listings (org_id, listed_by);
CREATE INDEX listings_active ON listings (org_id, state) WHERE state IN ('open', 'pending');

-- A request is one person asking for one listing (AC-28): active, then
-- picked by the holder (AC-29) and approved (AC-36), or withdrawn by the
-- requester, rejected by an approver (AC-39) or declined by Vein, when the
-- listing goes to someone else, closes, or the requester is no longer
-- eligible (AC-53). reason is why it was rejected or declined. A person has
-- at most one live (active or picked) request per listing
-- (trade_requests_one_live).
CREATE TABLE trade_requests (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT trade_requests_org_id_fkey REFERENCES orgs (id),
    listing_id   uuid NOT NULL,
    requester_id uuid NOT NULL,
    state        text NOT NULL DEFAULT 'active' CONSTRAINT trade_requests_state_check
                     CHECK (state IN ('active', 'picked', 'approved', 'withdrawn', 'rejected', 'declined')),
    reason       text CONSTRAINT trade_requests_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    created_at   timestamptz NOT NULL DEFAULT now(),
    closed_at    timestamptz,
    CONSTRAINT trade_requests_pkey PRIMARY KEY (org_id, id),
    -- The target of listings_picked_fk, which keeps a picked request on its
    -- own listing.
    CONSTRAINT trade_requests_id_listing_unique UNIQUE (org_id, id, listing_id),
    CONSTRAINT trade_requests_listing_fk FOREIGN KEY (org_id, listing_id) REFERENCES listings (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_requests_requester_fk FOREIGN KEY (org_id, requester_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_requests_closed_check CHECK ((state IN ('active', 'picked')) = (closed_at IS NULL))
);

CREATE UNIQUE INDEX trade_requests_one_live ON trade_requests (org_id, listing_id, requester_id)
    WHERE state IN ('active', 'picked');
CREATE INDEX trade_requests_listing ON trade_requests (org_id, listing_id, created_at);
CREATE INDEX trade_requests_requester ON trade_requests (org_id, requester_id, state);

ALTER TABLE listings ADD CONSTRAINT listings_picked_fk FOREIGN KEY (org_id, picked_request_id, id)
    REFERENCES trade_requests (org_id, id, listing_id);

-- A decision is an approver's outcome for one request (AC-36 to AC-39), or
-- an emergency reassignment of a shift (AC-40), which has no listing and no
-- request. holder_id is who gave the shift, absent for a vacancy; taker_id
-- who took it, or whose request was rejected. results are the rule results
-- of the check the decision was taken on (AC-36), as a JSON array. An
-- override (AC-37) and a reassignment (AC-40) always have a reason.
-- Approved trades given and taken in a month count toward the trade quota
-- (AC-45).
CREATE TABLE trade_decisions (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT trade_decisions_org_id_fkey REFERENCES orgs (id),
    shift_id   uuid NOT NULL,
    listing_id uuid,
    request_id uuid,
    outcome    text NOT NULL CONSTRAINT trade_decisions_outcome_check CHECK (outcome IN ('approved', 'rejected', 'reassigned')),
    decided_by uuid NOT NULL,
    holder_id  uuid,
    taker_id   uuid NOT NULL,
    reason     text CONSTRAINT trade_decisions_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    override   boolean NOT NULL DEFAULT false,
    results    jsonb NOT NULL CONSTRAINT trade_decisions_results_check CHECK (jsonb_typeof(results) = 'array'),
    decided_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT trade_decisions_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT trade_decisions_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_listing_fk FOREIGN KEY (org_id, listing_id) REFERENCES listings (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_request_fk FOREIGN KEY (org_id, request_id, listing_id)
        REFERENCES trade_requests (org_id, id, listing_id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_decided_by_fk FOREIGN KEY (org_id, decided_by) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_holder_fk FOREIGN KEY (org_id, holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_taker_fk FOREIGN KEY (org_id, taker_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_listing_check CHECK ((outcome = 'reassigned') = (listing_id IS NULL)
                                                    AND (listing_id IS NULL) = (request_id IS NULL)),
    CONSTRAINT trade_decisions_reason_required CHECK (reason IS NOT NULL OR (outcome <> 'reassigned' AND NOT override))
);

-- What the foreign keys look up, and a person's trades by time, which the
-- trade quota counts (AC-45).
CREATE INDEX trade_decisions_shift ON trade_decisions (org_id, shift_id);
CREATE INDEX trade_decisions_listing ON trade_decisions (org_id, listing_id);
CREATE INDEX trade_decisions_request ON trade_decisions (org_id, request_id, listing_id);
CREATE INDEX trade_decisions_decided_by ON trade_decisions (org_id, decided_by);
CREATE INDEX trade_decisions_holder ON trade_decisions (org_id, holder_id);
CREATE INDEX trade_decisions_taker ON trade_decisions (org_id, taker_id);

ALTER TABLE listings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON listings
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE trade_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trade_requests
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE trade_decisions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trade_decisions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- A notice about a trade names its shift (AC-29 to AC-31, AC-35, AC-40,
-- AC-54), so the app can lead to the vein detail. Deleting the shift keeps
-- the notice and forgets the shift (ON DELETE SET NULL of shift_id alone),
-- so a listing cancelled by a Roster Manager's removal still tells everyone
-- involved (AC-17). Plan 9 sends these through LINE too, and adds the
-- reminder and the digest.
ALTER TABLE notifications
    ADD COLUMN shift_id uuid,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published', 'trade.requested', 'trade.withdrawn',
        'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined', 'trade.cancelled', 'trade.expired',
        'trade.fyi', 'shift.reassigned', 'shift.flagged')),
    ADD CONSTRAINT notifications_shift_check CHECK (kind <> 'roster.published' OR shift_id IS NULL),
    ADD CONSTRAINT notifications_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id)
        ON DELETE SET NULL (shift_id);

CREATE INDEX notifications_shift ON notifications (org_id, shift_id);
```

The pin in `migration_pins_test.go` (Step 1) is this file's SHA-256. If you change a byte of it, put the new `sha256sum` in the pin.

- [ ] **Step 4: Write the states and the store**

Create `src/server/internal/trade/state.go`:

```go
// Package trade is Stage 2's trading (AC-25 to AC-40, AC-52 to AC-56): a
// holder releases a shift or an approver posts a vacancy, people request
// it, the holder picks one, and an approver of the shift's unit decides,
// with every M1 rule checked at each step (package rules). Approvers also
// reassign a shift inside the cutoff. A listing that reaches its cutoff
// expires.
package trade

import "errors"

// State is where a listing is (the story's listing states).
type State string

// The listing states.
const (
	Open      State = "open"      // offered; people may request it
	Pending   State = "pending"   // the holder picked a request; an approver decides
	Approved  State = "approved"  // the taker holds the shift
	Cancelled State = "cancelled" // the holder cancelled it, or its shift changed
	Expired   State = "expired"   // the trade cutoff came first
)

// Active reports whether a listing in state s is still open or pending.
func (s State) Active() bool { return s == Open || s == Pending }

// Kind is what a listing offers.
type Kind string

// The kinds of listing.
const (
	// KindRelease is a holder's own shift (AC-26).
	KindRelease Kind = "release"
	// KindVacancy is an unassigned shift an approver posted (AC-32): the
	// approver's pick is the approval, so it is never pending.
	KindVacancy Kind = "vacancy"
)

// RequestState is where a request is: active, then picked and approved,
// or withdrawn, rejected or declined.
type RequestState string

// The request states.
const (
	RequestActive    RequestState = "active"
	RequestPicked    RequestState = "picked"
	RequestApproved  RequestState = "approved"
	RequestWithdrawn RequestState = "withdrawn" // by the requester (AC-28)
	RequestRejected  RequestState = "rejected"  // by an approver (AC-39)
	RequestDeclined  RequestState = "declined"  // by Vein: another taker, a closed listing, or no longer eligible (AC-53)
)

// Live reports whether a request in state s may still become the trade.
func (s RequestState) Live() bool { return s == RequestActive || s == RequestPicked }

// Event is what happens to a listing.
type Event string

// The events that move a listing.
const (
	EventPick    Event = "pick"    // the holder picks a request (AC-29)
	EventApprove Event = "approve" // an approver approves, or picks a vacancy's request (AC-32, AC-36)
	EventReject  Event = "reject"  // an approver rejects the picked request (AC-39)
	EventDrop    Event = "drop"    // the picked request is withdrawn, or declined as no longer eligible (AC-28, AC-53)
	EventCancel  Event = "cancel"  // the holder cancels, or the shift changes (AC-17, AC-30)
	EventExpire  Event = "expire"  // the cutoff is reached (AC-31, AC-56)
)

// Errors of the state machine.
var (
	// ErrAlreadyDecided reports an event a listing's state no longer allows
	// because someone acted first: the second of two conflicting actions
	// (AC-52).
	ErrAlreadyDecided = errors.New("the listing has already been decided")
	// ErrWrongKind reports an event a listing of its kind never allows:
	// picking, rejecting or dropping on a vacancy, whose pick is the
	// approval.
	ErrWrongKind = errors.New("the listing's kind does not allow this")
)

// transitions are the allowed moves, by kind, then state, then event.
var transitions = map[Kind]map[State]map[Event]State{
	KindRelease: {
		Open:    {EventPick: Pending, EventCancel: Cancelled, EventExpire: Expired},
		Pending: {EventApprove: Approved, EventReject: Open, EventDrop: Open, EventCancel: Cancelled, EventExpire: Expired},
	},
	KindVacancy: {
		Open: {EventApprove: Approved, EventCancel: Cancelled, EventExpire: Expired},
	},
}

// Next returns the state a listing of kind k in state s moves to on e. An
// event its kind never allows (picking, rejecting or dropping a picked
// request of a vacancy) returns
// ErrWrongKind; any other move the state does not allow returns
// ErrAlreadyDecided, since only another action can have put the listing
// there (AC-52).
func Next(k Kind, s State, e Event) (State, error) {
	if k == KindVacancy && (e == EventPick || e == EventReject || e == EventDrop) {
		return "", ErrWrongKind
	}
	next, ok := transitions[k][s][e]
	if !ok {
		return "", ErrAlreadyDecided
	}
	return next, nil
}
```

Create `src/server/internal/trade/store.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Listing is one shift offered (AC-26, AC-32).
type Listing struct {
	ID      string
	ShiftID string
	Kind    Kind
	// ListedBy is the holder who released it, or the approver who posted
	// the vacancy.
	ListedBy string
	// OnTop is the whole baht offered on top of the shift's pay; 0 for
	// none.
	OnTop int
	// Reason is why the holder released it; empty for none.
	Reason string
	State  State
	// PickedRequestID is the picked request while the listing is pending,
	// and the approved one once it is approved; empty otherwise.
	PickedRequestID string
	CreatedAt       time.Time
	// ClosedAt is when the listing left open and pending; zero while it is
	// active.
	ClosedAt time.Time
}

// Request is one person asking for one listing (AC-28).
type Request struct {
	ID          string
	ListingID   string
	RequesterID string
	State       RequestState
	// Reason is why the request was rejected or declined; empty otherwise.
	Reason    string
	CreatedAt time.Time
	ClosedAt  time.Time
}

const listingColumns = `id::text, shift_id::text, kind, listed_by::text, coalesce(on_top, 0), coalesce(reason, ''), state,
	coalesce(picked_request_id::text, ''), created_at, closed_at`

func scanListing(row pgx.Row) (Listing, error) {
	var l Listing
	var closed *time.Time
	err := row.Scan(&l.ID, &l.ShiftID, &l.Kind, &l.ListedBy, &l.OnTop, &l.Reason, &l.State, &l.PickedRequestID,
		&l.CreatedAt, &closed)
	if closed != nil {
		l.ClosedAt = *closed
	}
	return l, err
}

const requestColumns = `id::text, listing_id::text, requester_id::text, state, coalesce(reason, ''), created_at, closed_at`

func scanRequest(row pgx.Row) (Request, error) {
	var r Request
	var closed *time.Time
	err := row.Scan(&r.ID, &r.ListingID, &r.RequesterID, &r.State, &r.Reason, &r.CreatedAt, &closed)
	if closed != nil {
		r.ClosedAt = *closed
	}
	return r, err
}

// Get returns listing id. A listing of another organisation, an unknown
// ID and one that is not a UUID return an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Listing, error) {
	return getListing(ctx, tx, id, "")
}

func getListing(ctx context.Context, tx pgx.Tx, id, suffix string) (Listing, error) {
	if err := db.CheckID(id); err != nil {
		return Listing{}, fmt.Errorf("listing: %w", err)
	}
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+" FROM listings WHERE id = $1"+suffix, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, fmt.Errorf("listing %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Listing{}, fmt.Errorf("get listing: %w", err)
	}
	return l, nil
}

// ActiveFor returns shift shiftID's open or pending listing, and whether it
// has one (AC-27). A shift ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func ActiveFor(ctx context.Context, tx pgx.Tx, shiftID string) (Listing, bool, error) {
	if err := db.CheckID(shiftID); err != nil {
		return Listing{}, false, fmt.Errorf("active listing: shift: %w", err)
	}
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+
		" FROM listings WHERE shift_id = $1 AND state IN ('open', 'pending')", shiftID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, false, nil
	}
	if err != nil {
		return Listing{}, false, fmt.Errorf("active listing: %w", err)
	}
	return l, true, nil
}

// Requests returns listing listingID's requests, oldest first.
func Requests(ctx context.Context, tx pgx.Tx, listingID string) ([]Request, error) {
	if err := db.CheckID(listingID); err != nil {
		return nil, fmt.Errorf("requests: listing: %w", err)
	}
	rows, err := tx.Query(ctx, "SELECT "+requestColumns+
		" FROM trade_requests WHERE listing_id = $1 ORDER BY created_at, id", listingID)
	if err != nil {
		return nil, fmt.Errorf("requests: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) { return scanRequest(row) })
	if err != nil {
		return nil, fmt.Errorf("requests: %w", err)
	}
	return out, nil
}

// GetRequest returns request id, or an error wrapping db.ErrNotFound.
func GetRequest(ctx context.Context, tx pgx.Tx, id string) (Request, error) {
	if err := db.CheckID(id); err != nil {
		return Request{}, fmt.Errorf("request: %w", err)
	}
	r, err := scanRequest(tx.QueryRow(ctx, "SELECT "+requestColumns+" FROM trade_requests WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, fmt.Errorf("request %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Request{}, fmt.Errorf("get request: %w", err)
	}
	return r, nil
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/trade ./internal/db
```

Expected: `gofmt` prints nothing and every command exits 0. `TestAC58EveryTableHasTheTenantPolicy` passes with the three new tables.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0019_trading.sql \
  src/server/internal/db/testdata/migration0016_cases.sql \
  src/server/internal/trade/fixture_test.go \
  src/server/internal/trade/state.go \
  src/server/internal/trade/state_test.go \
  src/server/internal/trade/store.go \
  src/server/internal/trade/store_test.go
git commit -m "<ticket> feat: store listings, requests and decisions"
```

---

### Task 2: Route a trade to its approvers (AC-33, AC-34)

Who decides a shift's trade (D2), as a pure function and a read.

- **`rbac.HoldersOf(ctx, tx, permission)`** returns every active person's
  assignment whose role holds the permission, by unit, then person, and
  whether it is an Org Admin's.
- **`trade.Route(tree, holders, unitID, exclude...)`** walks from the
  shift's unit to the root and returns the holders at the nearest level
  that has anyone left once the parties are excluded (AC-33, AC-34). An
  Org Admin's assignment makes no level; when no level has anyone, the Org
  Admins covering the unit decide.
- **`trade.Approvers`** is `Route` over `HoldersOf(trade.approve)`.

**Files:**
- Create: `src/server/internal/trade/route.go`
- Modify: `src/server/internal/rbac/store.go`
- Test: `src/server/internal/trade/route_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/trade/route_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-33 and AC-34: a decision goes to the approvers at the shift's unit,
// or at the nearest unit above it with an approver who may decide, and to
// the Org Admins when there is none.
func TestAC33AC34ADecisionGoesToTheNearestApprovers(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital"}, {ID: "surgery", ParentID: "hospital", Boundary: true},
		{ID: "ward5a", ParentID: "surgery"}, {ID: "ward5b", ParentID: "surgery"}, {ID: "team", ParentID: "ward5b"},
		{ID: "medicine", ParentID: "hospital", Boundary: true}, {ID: "ward3a", ParentID: "medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	holders := []rbac.Holder{
		{PersonID: "pat", UnitID: "ward5a"},
		{PersonID: "sam", UnitID: "surgery"}, {PersonID: "sue", UnitID: "surgery"},
		{PersonID: "oli", UnitID: "hospital", OrgAdmin: true},
		{PersonID: "ola", UnitID: "ward5b", OrgAdmin: true}, // an Org Admin of 5B alone
		{PersonID: "ann", UnitID: "medicine", OrgAdmin: true},
	}
	for _, c := range []struct {
		name    string
		unit    string
		exclude []string
		want    []string
	}{
		{"AC-33/the approvers at the shift's unit decide", "ward5a", nil, []string{"pat"}},
		{"AC-33/a unit without one goes to the nearest unit above with one", "team", nil, []string{"sam", "sue"}},
		{"AC-33/an Org Admin assignment makes no level", "ward5b", nil, []string{"sam", "sue"}},
		{"AC-34/the holder or picked requester cannot decide, so it goes up", "ward5a", []string{"PAT"}, []string{"sam", "sue"}},
		{"AC-34/a level with someone left keeps it", "ward5b", []string{"sam"}, []string{"sue"}},
		{"AC-34/with no approver left at any level, it goes to the Org Admins over the unit", "team",
			[]string{"sam", "sue"}, []string{"ola", "oli"}},
		{"AC-34/an Org Admin who is a party cannot decide either", "ward3a", []string{"ann"}, []string{"oli"}},
		{"AC-34/with no one left at all, no one decides", "ward3a", []string{"ann", "oli"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := trade.Route(tree, holders, c.unit, c.exclude...)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("Route = %v, %v; want %v", got, err, c.want)
			}
		})
	}
	t.Run("AC-33/an unknown unit is an error", func(t *testing.T) {
		if _, err := trade.Route(tree, holders, "nowhere"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Route = %v, want ErrUnknownUnit", err)
		}
	})
}

// AC-33 and AC-34 on PostgreSQL: the approvers are read from the role
// assignments, built-in and custom, of active people.
func TestAC33ApproversAreReadFromTheRoleAssignments(t *testing.T) {
	f := newFixture(t)
	approvers := func(t *testing.T, unit org.Unit, exclude ...string) []string {
		t.Helper()
		var got []string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			got, err = trade.Approvers(ctx, tx, tree, unit.ID, exclude...)
			return err
		})
		return got
	}
	if got := approvers(t, f.ward); !slices.Equal(got, []string{f.pat.ID}) {
		t.Errorf("AC-33: Ward 5A's approvers = %v, want Pat", got)
	}
	if got := approvers(t, f.ward5b); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-33: Ward 5B's approvers = %v, want Sam, at Surgery", got)
	}
	if got := approvers(t, f.ward3a); !slices.Equal(got, []string{f.oli.ID}) {
		t.Errorf("AC-34: Ward 3A's approvers = %v, want Oli, the Org Admin", got)
	}
	if got := approvers(t, f.ward, f.pat.ID); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-34: Ward 5A's approvers without Pat = %v, want Sam", got)
	}
	var ward3aLead people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		role, err := rbac.CreateRole(ctx, tx, "Ward lead", []rbac.Permission{rbac.ApproveTrade})
		if err != nil {
			return err
		}
		if ward3aLead, err = people.Create(ctx, tx, people.NewPerson{StaffID: "L0001", Name: "Lee", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward3a.ID}); err != nil {
			return err
		}
		if _, err := rbac.Assign(ctx, tx, ward3aLead.ID, f.ward3a.ID, role.Ref); err != nil {
			return err
		}
		_, err = people.SetActive(ctx, tx, f.pat.ID, false)
		return err
	})
	if got := approvers(t, f.ward3a); !slices.Equal(got, []string{ward3aLead.ID}) {
		t.Errorf("AC-33: Ward 3A's approvers = %v, want Lee, through a custom role", got)
	}
	if got := approvers(t, f.ward); !slices.Equal(got, []string{f.sam.ID}) {
		t.Errorf("AC-33: Ward 5A's approvers with Pat deactivated = %v, want Sam", got)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: rbac.Holder`.

- [ ] **Step 3: Read who holds a permission**

Change `src/server/internal/rbac/store.go`:

```diff
diff --git a/src/server/internal/rbac/store.go b/src/server/internal/rbac/store.go
index 67aeccd..46fed7e 100644
--- a/src/server/internal/rbac/store.go
+++ b/src/server/internal/rbac/store.go
@@ -487,3 +487,47 @@ func writeError(err error) error {
 	}
 	return err
 }
+
+// Holder is one assignment that gives a person a permission at a unit and
+// its subtree.
+type Holder struct {
+	PersonID string
+	UnitID   string
+	// OrgAdmin reports that the assignment is the built-in Org Admin role,
+	// which holds every permission and is where a decision goes when no
+	// one else can take it (AC-34).
+	OrgAdmin bool
+}
+
+// HoldersOf returns every assignment of an active person in the
+// organisation tx is scoped to whose role, built-in or custom, holds
+// permission p, by unit, then person, then whether it is Org Admin: who may
+// act on p where (AC-33). A permission no role holds has none.
+func HoldersOf(ctx context.Context, tx pgx.Tx, p Permission) ([]Holder, error) {
+	var builtins []string
+	for _, r := range BuiltinRoles {
+		if slices.Contains(builtinPermissions[r], p) {
+			builtins = append(builtins, string(r))
+		}
+	}
+	rows, err := tx.Query(ctx, `
+		SELECT ra.person_id::text, ra.unit_id::text, coalesce(ra.builtin_role = 'org_admin', false)
+		FROM role_assignments ra
+		JOIN persons pe ON pe.org_id = ra.org_id AND pe.id = ra.person_id AND pe.active
+		WHERE ra.builtin_role = ANY ($1::text[])
+		   OR EXISTS (SELECT 1 FROM role_permissions rp
+		              WHERE rp.org_id = ra.org_id AND rp.role_id = ra.role_id AND rp.permission = $2)
+		ORDER BY ra.unit_id, ra.person_id, 3`, builtins, string(p))
+	if err != nil {
+		return nil, fmt.Errorf("holders of %s: %w", p, err)
+	}
+	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Holder, error) {
+		var h Holder
+		err := row.Scan(&h.PersonID, &h.UnitID, &h.OrgAdmin)
+		return h, err
+	})
+	if err != nil {
+		return nil, fmt.Errorf("holders of %s: %w", p, err)
+	}
+	return out, nil
+}
```

- [ ] **Step 4: Write the routing**

Create `src/server/internal/trade/route.go`:

```go
package trade

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// Route returns who a decision about a shift of unit unitID goes to
// (AC-33, AC-34): of holders, the people whose assignment is at unitID, or
// else at its nearest ancestor that has one, leaving out exclude, such as
// the shift's holder and the picked requester, who cannot decide it. An Org
// Admin assignment makes no level. When no level has anyone left, the
// decision goes to the Org Admins whose assignment covers unitID, again
// leaving out exclude. It returns each person once, ordered by ID; none
// when no one is left at all. IDs compare in any case, as UUIDs do. A unit
// tree does not hold returns an error wrapping org.ErrUnknownUnit.
func Route(tree *org.Tree, holders []rbac.Holder, unitID string, exclude ...string) ([]string, error) {
	u, ok := tree.Unit(strings.ToLower(unitID))
	if !ok {
		return nil, fmt.Errorf("route: %w: %q", org.ErrUnknownUnit, unitID)
	}
	left := func(h rbac.Holder) bool {
		return !slices.ContainsFunc(exclude, func(id string) bool { return strings.EqualFold(id, h.PersonID) })
	}
	for {
		var at []string
		for _, h := range holders {
			if !h.OrgAdmin && strings.EqualFold(h.UnitID, u.ID) && left(h) {
				at = append(at, strings.ToLower(h.PersonID))
			}
		}
		if len(at) > 0 {
			return unique(at), nil
		}
		if u.ParentID == "" {
			break
		}
		// org.NewTree checked that every parent is in the tree.
		u, _ = tree.Unit(u.ParentID)
	}
	var admins []string
	for _, h := range holders {
		if !h.OrgAdmin || !left(h) {
			continue
		}
		covers, err := tree.Contains(strings.ToLower(h.UnitID), strings.ToLower(unitID))
		if err != nil {
			continue // an assignment at a unit the tree does not hold covers nothing
		}
		if covers {
			admins = append(admins, strings.ToLower(h.PersonID))
		}
	}
	return unique(admins), nil
}

// unique returns ids sorted, each once.
func unique(ids []string) []string {
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Approvers returns who decides a trade of a shift of unit unitID, as
// Route does, from the holders of trade.approve in the organisation tx is
// scoped to (AC-33, AC-34).
func Approvers(ctx context.Context, tx pgx.Tx, tree *org.Tree, unitID string, exclude ...string) ([]string, error) {
	return routeBy(ctx, tx, tree, rbac.ApproveTrade, unitID, exclude...)
}

// routeBy routes as Route does, from the holders of permission p.
func routeBy(ctx context.Context, tx pgx.Tx, tree *org.Tree, p rbac.Permission, unitID string, exclude ...string) ([]string, error) {
	holders, err := rbac.HoldersOf(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	return Route(tree, holders, unitID, exclude...)
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/rbac ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/rbac/store.go \
  src/server/internal/trade/route.go \
  src/server/internal/trade/route_test.go
git commit -m "<ticket> feat: route a trade to its approvers"
```

---

### Task 3: Check trades with pending trades and counts (AC-42, AC-45, AC-59)

Plan 7 left trading to count trades (its D9 and D14). This task counts
them and makes many checks cheap.

- **`rules.Checker`** reads once what checks share: the unit tree, the
  zone and the cutoff, each person, each track's rules, each shift, and
  each taker's published schedule, read with a month's margin so the
  checks of neighbouring days find it read (AC-59). `rules.Check` is now a
  `Checker` of its own, so Plan 7's callers do not change.
- **`rules.Request.Adds`** are shifts the taker is taking in trades still
  pending; they join the taker's schedule as if held (D5).
- **`trade.Trades`** counts a person's trades in a range, approved or
  pending, given or taken, other than one listing; vacancies and
  reassignments are not trades (D7). **`trade.PendingTakes`** lists the
  shifts of listings whose picked request is the person's.
- **`checker`** (unexported) fills `TakerTrades`, `HolderTrades` and
  `Adds` for an action's check, for the shift's month.

**Files:**
- Create: `src/server/internal/trade/check.go`
- Modify: `src/server/internal/rules/check.go`
- Test: `src/server/internal/rules/checker_test.go`, `src/server/internal/trade/check_test.go`, `src/server/internal/trade/export_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rules/checker_test.go`:

```go
package rules_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-42 and AC-45: the shifts a taker takes in trades still pending count
// in their schedule after the trade, each once.
func TestAC42PendingTradesCountInTheTakersSchedule(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00 on the 10th
	pending := f.add(t, f.ward.ID, f.ann, f.night, november, 9, true)  // 22:00 on the 9th to 06:00
	own := f.add(t, f.ward5b.ID, f.cat, f.morning, november, 20, true) // Cat's own, far away
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID}

	t.Run("AC-42/without the pending trade the rest is whole", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("rest = %+v, want a pass", got)
		}
	})
	t.Run("AC-45/a night she is taking in a pending trade leaves one hour's rest", func(t *testing.T) {
		with := req
		with.Adds = []string{pending, pending, own, shift}
		r, err := f.check(t, with)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Actual != "60" {
			t.Errorf("rest = %+v, want a failure at 60 minutes", got)
		}
		if got := result(t, r, rules.Overlap, rules.Taker); got.Actual != "0" {
			t.Errorf("overlap = %+v, want none: each shift counts once", got)
		}
	})
	t.Run("AC-42/a pending trade of a Draft's shift is not found", func(t *testing.T) {
		draft := f.add(t, f.ward.ID, f.ann, f.morning, december, 3, false)
		with := req
		with.Adds = []string{draft}
		if _, err := f.check(t, with); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Check = %v, want db.ErrNotFound", err)
		}
	})
}

// countingTx counts the statements that read rows.
type countingTx struct {
	pgx.Tx
	reads *int
}

func (tx countingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	*tx.reads++
	return tx.Tx.Query(ctx, sql, args...)
}

func (tx countingTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	*tx.reads++
	return tx.Tx.QueryRow(ctx, sql, args...)
}

// AC-59: a Checker gives every check the report Check gives it, and reads
// what the checks share once: a month of open shifts costs about one read
// per shift, not ten.
func TestAC59ACheckerReadsWhatChecksShareOnce(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	f.addRun(t, f.ward.ID, f.ann, f.morning, time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC), 30)
	f.addRun(t, f.ward5b.ID, f.cat, f.night, time.Date(2026, time.November, 3, 0, 0, 0, 0, time.UTC), 5)
	var shifts []string
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		s, err := roster.ScheduleOf(ctx, tx, f.ann.ID, time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok),
			time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok))
		for _, x := range s {
			shifts = append(shifts, x.ID)
		}
		return err
	})
	if len(shifts) != 30 {
		t.Fatalf("Ann has %d shifts, want 30", len(shifts))
	}
	now := time.Date(2026, time.October, 1, 0, 0, 0, 0, bangkok)
	var want []rules.Report
	for _, id := range shifts {
		r, err := f.check(t, rules.Request{ShiftID: id, TakerID: f.cat.ID, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, r)
	}
	reads := 0
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		c, err := rules.NewChecker(ctx, countingTx{Tx: tx, reads: &reads})
		if err != nil {
			return err
		}
		if err := c.Preload(ctx, f.cat.ID, time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok),
			time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok)); err != nil {
			return err
		}
		for i, id := range shifts {
			got, err := c.Check(ctx, rules.Request{ShiftID: id, TakerID: f.cat.ID, Now: now})
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("AC-59: shift %d: Checker = %+v, Check = %+v", i+1, got, want[i])
			}
		}
		return nil
	})
	if limit := len(shifts) + 12; reads > limit {
		t.Errorf("AC-59: %d checks took %d reads, want at most %d", len(shifts), reads, limit)
	}
}
```

Create `src/server/internal/trade/check_test.go`:

```go
package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// tradeRaw commits a listing of kind of shiftID with takerID's request,
// straight into the tables, left pending or approved, and returns the
// listing's ID. An approved one gives the shift to the taker and records
// the decision, as an approval does.
func (f fixture) tradeRaw(t *testing.T, shiftID, takerID string, kind trade.Kind, state trade.State) string {
	t.Helper()
	var listing string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var holder *string
		if err := tx.QueryRow(ctx, "SELECT holder_id::text FROM shifts WHERE id = $1", shiftID).Scan(&holder); err != nil {
			return err
		}
		lister := f.pat.ID
		if holder != nil {
			lister = *holder
		}
		var request string
		if err := tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, $2, $3) RETURNING id::text`,
			shiftID, kind, lister).Scan(&listing); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
			listing, takerID).Scan(&request); err != nil {
			return err
		}
		rs, closed := "picked", "NULL"
		if state == trade.Approved {
			rs, closed = "approved", "now()"
		}
		if _, err := tx.Exec(ctx, `UPDATE trade_requests SET state = $2, closed_at = `+closed+` WHERE id = $1`, request, rs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE listings SET state = $2, picked_request_id = $3, closed_at = `+closed+` WHERE id = $1`,
			listing, state, request); err != nil {
			return err
		}
		if state != trade.Approved {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1", shiftID, takerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, results)
			VALUES ($1, $2, $3, 'approved', $4, $5, $6, '[]')`, shiftID, listing, request, f.pat.ID, holder, takerID)
		return err
	})
	return listing
}

// AC-45: the trade quota counts the trades a person gave and took,
// approved and pending, in the month of the shift.
func TestAC45TradesAreCountedGivenAndTaken(t *testing.T) {
	f := newFixture(t)
	given := f.shift(t, f.ward5b, f.cat, f.morning, 2)
	taken := f.shift(t, f.ward, f.ann, f.morning, 3)
	pending := f.shift(t, f.ward, f.ann, f.night, 4)
	vacancy := f.shift(t, f.ward, f.ann, f.morning, 5)
	last := f.shift(t, f.ward, f.ann, f.morning, 30)
	f.tradeRaw(t, given, f.dee.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, taken, f.cat.ID, trade.KindRelease, trade.Approved)
	pendingListing := f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacancy)
		return err
	})
	f.tradeRaw(t, vacancy, f.cat.ID, trade.KindVacancy, trade.Approved)
	f.tradeRaw(t, last, f.dee.ID, trade.KindRelease, trade.Approved)

	count := func(t *testing.T, personID, except string) int {
		t.Helper()
		var n int
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			n, err = trade.Trades(ctx, tx, personID, at(1, 0), at(1, 0).AddDate(0, 1, 0), except)
			return err
		})
		return n
	}
	for _, c := range []struct {
		name           string
		person, except string
		want           int
	}{
		{"AC-45/Cat gave one and took one, and takes one pending; her vacancy is no trade", f.cat.ID, "", 3},
		{"AC-45/leaving out the trade being checked", f.cat.ID, pendingListing, 2},
		{"AC-45/Ann gave one and gives one pending", f.ann.ID, "", 3},
		{"AC-45/Dee took two", f.dee.ID, "", 2},
		{"AC-45/Eve made none", f.eve.ID, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := count(t, c.person, c.except); got != c.want {
				t.Errorf("Trades = %d, want %d", got, c.want)
			}
		})
	}
	t.Run("AC-45/a trade of a shift of another month is that month's", func(t *testing.T) {
		var n int
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			from := time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok)
			var err error
			n, err = trade.Trades(ctx, tx, f.dee.ID, from, from.AddDate(0, 1, 0), "")
			return err
		})
		if n != 0 {
			t.Errorf("December's trades = %d, want 0", n)
		}
	})
	t.Run("AC-42/the shifts Cat takes in pending trades", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.PendingTakes(ctx, tx, f.cat.ID, "")
			if err != nil || !slices.Equal(got, []string{pending}) {
				t.Errorf("PendingTakes = %v, %v; want the night of the 4th", got, err)
			}
			got, err = trade.PendingTakes(ctx, tx, f.cat.ID, pendingListing)
			if err != nil || len(got) != 0 {
				t.Errorf("PendingTakes without it = %v, %v; want none", got, err)
			}
			return nil
		})
	})
}

// AC-42 and AC-45: an action's check counts both sides' trades and the
// taker's pending takes.
func TestAC42AnActionsCheckCountsTradesAndPendingTakes(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.org.RootUnitID, Rule: rules.TradeQuota,
			Setting: rules.Setting{Severity: rules.Override, Limit: 1}})
		return err
	})
	night := f.shift(t, f.ward, f.ann, f.night, 9) // 23:00 on the 9th to 07:00
	f.tradeRaw(t, night, f.cat.ID, trade.KindRelease, trade.Pending)
	afternoon := f.shift(t, f.ward, f.ann, f.afternoon, 10) // 15:00 on the 10th
	var r rules.Report
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, afternoon)
		if err != nil {
			return err
		}
		r, err = trade.CheckFor(ctx, tx, s, f.cat.ID, "", at(1, 0))
		return err
	})
	for _, c := range []struct {
		rule   rules.Rule
		side   rules.Side
		actual string
		passed bool
	}{
		{rules.Rest, rules.Taker, "480", false},      // 07:00 to 15:00 after the pending night
		{rules.TradeQuota, rules.Taker, "2", false},  // the pending one, and this
		{rules.TradeQuota, rules.Holder, "2", false}, // Ann gives both
	} {
		found := false
		for _, x := range r.Results {
			if x.Rule == c.rule && x.Side == c.side {
				found = true
				if x.Actual != c.actual || x.Passed != c.passed {
					t.Errorf("%s for the %s = %+v, want %s, passed %v", c.rule, c.side, x, c.actual, c.passed)
				}
			}
		}
		if !found {
			t.Errorf("no %s result for the %s: %+v", c.rule, c.side, r.Results)
		}
	}
}
```

Create `src/server/internal/trade/export_test.go`:

```go
package trade

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// CheckFor runs the rules for takerID taking shift s of listing listingID
// as every action does, for the tests.
func CheckFor(ctx context.Context, tx pgx.Tx, s roster.Shift, takerID, listingID string, now time.Time) (rules.Report, error) {
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, takerID, listingID)
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/rules ./internal/trade
```

Expected: `go vet` fails: `with.Adds undefined (type rules.Request has no field or method Adds)` and `undefined: newChecker`.

- [ ] **Step 3: Read once for many checks**

Change `src/server/internal/rules/check.go`:

```diff
diff --git a/src/server/internal/rules/check.go b/src/server/internal/rules/check.go
index f31948a..929a6bd 100644
--- a/src/server/internal/rules/check.go
+++ b/src/server/internal/rules/check.go
@@ -21,6 +21,11 @@ import (
 // shift's whole month (D9).
 const Lookaround = 64 * 24 * time.Hour
 
+// margin is how much more than a check needs a Checker reads of a
+// schedule it has not read yet, so that checks of the shifts of the days
+// around find it read (AC-59).
+const margin = 31 * 24 * time.Hour
+
 // ErrOwnShift reports a taker who already holds the shift.
 var ErrOwnShift = errors.New("the person already holds the shift")
 
@@ -33,73 +38,158 @@ type Request struct {
 	// the organisation's zone, before this one (AC-45). Trading counts
 	// them; the rules only compare.
 	TakerTrades, HolderTrades int
+	// Adds are the published shifts the taker takes in trades still
+	// pending (D9, AC-45): they count in the taker's schedule as if the
+	// taker held them. Trading lists them; the traded shift itself, and a
+	// shift the taker holds, count once.
+	Adds []string
 	// Now is when the check runs. It must not be zero.
 	Now time.Time
 }
 
-// Check runs the rules for req in the organisation tx is scoped to
-// (AC-41, AC-42, D14): it reads the unit tree, the time zone and the
-// cutoff, the shift, the taker and the holder, each one's settings for the
-// trade (ForParty: the stricter of the shift's unit and their home unit,
-// AC-43) and the taker's schedule of published shifts in every unit within
-// Lookaround of the shift, and evaluates them. Each check fails only where
-// the trade adds to it (Evaluate, D8).
-//
-// A zero Now returns ErrInvalidInput, and a TakerID that is empty or not a
-// UUID an error wrapping db.ErrNotFound, before anything is read. A shift
-// of a Draft, and a shift or person of another organisation, return an
-// error wrapping db.ErrNotFound; a taker who holds the shift, ErrOwnShift.
-// A vacancy has no holder, so it has no holder results and is never the
-// taker's own shift. Errors of Resolve (ErrUnknownProfile,
-// ErrInvalidSetting) and of Evaluate (ErrInvalidSetting) are returned
-// wrapped. Check only reads, so it takes no lock.
-//
-// Check does not read whether the taker or the holder is active: the
-// caller, trading (Plan 8), refuses a trade by or with a person who is not.
-func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
-	if req.Now.IsZero() {
-		return Report{}, fmt.Errorf("check: now is zero: %w", ErrInvalidInput)
-	}
-	if err := db.CheckID(req.TakerID); err != nil {
-		return Report{}, fmt.Errorf("check: taker: %w", err)
-	}
+// Checker checks trades in the organisation one transaction is scoped to,
+// reading once what its checks share: the unit tree, the time zone and the
+// cutoff, each person, each track's rules, each shift, and each taker's
+// published schedule (AC-59). It sees what the transaction saw when it
+// first read each, so it serves one request's work, not a session's.
+type Checker struct {
+	tx     pgx.Tx
+	tree   *org.Tree
+	loc    *time.Location
+	cutoff int
+
+	persons   map[string]people.Person
+	tracks    map[string]trackRules
+	shifts    map[string]roster.Scheduled
+	schedules map[string]schedule
+}
+
+// trackRules are one track's defaults and the rows set for it.
+type trackRules struct {
+	profile Profile
+	rows    []Row
+}
+
+// schedule is the part of a person's published schedule a Checker has
+// read: every shift of theirs that shares a moment with [from, to).
+type schedule struct {
+	from, to time.Time
+	shifts   []roster.Scheduled
+}
+
+// NewChecker returns a Checker for the organisation tx is scoped to, with
+// its unit tree, time zone and trade cutoff read.
+func NewChecker(ctx context.Context, tx pgx.Tx) (*Checker, error) {
 	tree, err := org.LoadTree(ctx, tx)
 	if err != nil {
-		return Report{}, err
+		return nil, err
 	}
 	o, err := org.Get(ctx, tx)
 	if err != nil {
-		return Report{}, err
+		return nil, err
 	}
 	loc, err := roster.Location(o.TimeZone)
 	if err != nil {
-		return Report{}, err
+		return nil, err
 	}
 	settings, err := org.GetSettings(ctx, tx)
 	if err != nil {
+		return nil, err
+	}
+	return &Checker{tx: tx, tree: tree, loc: loc, cutoff: settings.TradeCutoffHours,
+		persons: map[string]people.Person{}, tracks: map[string]trackRules{}, shifts: map[string]roster.Scheduled{},
+		schedules: map[string]schedule{}}, nil
+}
+
+// Tree returns the unit tree the Checker read.
+func (c *Checker) Tree() *org.Tree { return c.tree }
+
+// Zone returns the organisation's time zone.
+func (c *Checker) Zone() *time.Location { return c.loc }
+
+// CutoffHours returns the organisation's trade cutoff (AC-08).
+func (c *Checker) CutoffHours() int { return c.cutoff }
+
+// Check runs the rules for req in the organisation tx is scoped to (AC-41,
+// AC-42, D14), with a Checker of its own. See Checker.Check.
+func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
+	if err := req.valid(); err != nil {
+		return Report{}, err
+	}
+	c, err := NewChecker(ctx, tx)
+	if err != nil {
+		return Report{}, err
+	}
+	return c.Check(ctx, req)
+}
+
+// valid refuses a zero Now with ErrInvalidInput, and a TakerID that is
+// empty or not a UUID with an error wrapping db.ErrNotFound.
+func (req Request) valid() error {
+	if req.Now.IsZero() {
+		return fmt.Errorf("check: now is zero: %w", ErrInvalidInput)
+	}
+	if err := db.CheckID(req.TakerID); err != nil {
+		return fmt.Errorf("check: taker: %w", err)
+	}
+	return nil
+}
+
+// Check runs the rules for req (AC-41, AC-42, D14): it reads the shift,
+// the taker and the holder, each one's settings for the trade (ForParty:
+// the stricter of the shift's unit and their home unit, AC-43) and the
+// taker's schedule of published shifts in every unit within Lookaround of
+// the shift, with req.Adds, and evaluates them. Each check fails only
+// where the trade adds to it (Evaluate, D8).
+//
+// A zero Now returns ErrInvalidInput, and a TakerID that is empty or not a
+// UUID an error wrapping db.ErrNotFound, before anything is read. A shift
+// of a Draft, a shift or person of another organisation, and a shift of
+// Adds that is any of these, return an error wrapping db.ErrNotFound; a
+// taker who holds the shift, ErrOwnShift. A vacancy has no holder, so it
+// has no holder results and is never the taker's own shift. Errors of
+// Resolve (ErrUnknownProfile, ErrInvalidSetting) and of Evaluate
+// (ErrInvalidSetting) are returned wrapped. Check only reads, so it takes
+// no lock.
+//
+// Check does not read whether the taker or the holder is active: the
+// caller, trading, refuses a trade by or with a person who is not.
+func (c *Checker) Check(ctx context.Context, req Request) (Report, error) {
+	if err := req.valid(); err != nil {
 		return Report{}, err
 	}
-	s, err := roster.GetScheduled(ctx, tx, req.ShiftID)
+	s, err := c.shift(ctx, req.ShiftID)
 	if err != nil {
 		return Report{}, err
 	}
 	if s.HolderID != "" && strings.EqualFold(s.HolderID, req.TakerID) {
 		return Report{}, ErrOwnShift
 	}
-	taker, err := party(ctx, tx, tree, req.TakerID, s.UnitID, req.TakerTrades)
+	taker, err := c.party(ctx, req.TakerID, s.UnitID, req.TakerTrades)
 	if err != nil {
 		return Report{}, fmt.Errorf("taker: %w", err)
 	}
-	busy, err := roster.ScheduleOf(ctx, tx, req.TakerID, s.StartsAt.Add(-Lookaround), s.EndsAt.Add(Lookaround))
+	busy, err := c.scheduleOf(ctx, req.TakerID, s.StartsAt.Add(-Lookaround), s.EndsAt.Add(Lookaround))
 	if err != nil {
 		return Report{}, err
 	}
 	for _, b := range busy {
 		taker.Schedule = append(taker.Schedule, shiftOf(b))
 	}
-	in := Input{Tree: tree, Shift: shiftOf(s), Taker: taker, Now: req.Now, CutoffHours: settings.TradeCutoffHours, Zone: loc}
+	added := map[string]bool{}
+	for _, id := range req.Adds {
+		a, err := c.shift(ctx, id)
+		if err != nil {
+			return Report{}, fmt.Errorf("pending trade: %w", err)
+		}
+		if !strings.EqualFold(a.HolderID, req.TakerID) && !added[a.ID] {
+			added[a.ID] = true
+			taker.Schedule = append(taker.Schedule, shiftOf(a))
+		}
+	}
+	in := Input{Tree: c.tree, Shift: shiftOf(s), Taker: taker, Now: req.Now, CutoffHours: c.cutoff, Zone: c.loc}
 	if s.HolderID != "" {
-		holder, err := party(ctx, tx, tree, s.HolderID, s.UnitID, req.HolderTrades)
+		holder, err := c.party(ctx, s.HolderID, s.UnitID, req.HolderTrades)
 		if err != nil {
 			return Report{}, fmt.Errorf("holder: %w", err)
 		}
@@ -108,15 +198,83 @@ func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
 	return Evaluate(in)
 }
 
+// shift returns published shift id, read once.
+func (c *Checker) shift(ctx context.Context, id string) (roster.Scheduled, error) {
+	key := strings.ToLower(id)
+	if s, ok := c.shifts[key]; ok {
+		return s, nil
+	}
+	s, err := roster.GetScheduled(ctx, c.tx, id)
+	if err != nil {
+		return roster.Scheduled{}, err
+	}
+	c.shifts[key] = s
+	return s, nil
+}
+
+// scheduleOf returns the shifts of published rosters person personID holds
+// that share a moment with [from, to), as roster.ScheduleOf does, from what
+// the Checker has read: when it has not read all of [from, to) yet, it
+// reads that, with the part it has, and margin either side.
+func (c *Checker) scheduleOf(ctx context.Context, personID string, from, to time.Time) ([]roster.Scheduled, error) {
+	key := strings.ToLower(personID)
+	have, ok := c.schedules[key]
+	if !ok || from.Before(have.from) || to.After(have.to) {
+		lo, hi := from.Add(-margin), to.Add(margin)
+		if ok {
+			lo, hi = earlier(lo, have.from), later(hi, have.to)
+		}
+		shifts, err := roster.ScheduleOf(ctx, c.tx, personID, lo, hi)
+		if err != nil {
+			return nil, err
+		}
+		have = schedule{from: lo, to: hi, shifts: shifts}
+		c.schedules[key] = have
+	}
+	var out []roster.Scheduled
+	for _, s := range have.shifts {
+		if s.StartsAt.Before(to) && s.EndsAt.After(from) {
+			out = append(out, s)
+		}
+	}
+	return out, nil
+}
+
+func earlier(a, b time.Time) time.Time {
+	if a.Before(b) {
+		return a
+	}
+	return b
+}
+
+func later(a, b time.Time) time.Time {
+	if a.After(b) {
+		return a
+	}
+	return b
+}
+
+// Preload reads person personID's published schedule for [from, to), with
+// Lookaround either side, so that the checks of every shift starting in
+// it, such as a month of open shifts (AC-59), read it once.
+func (c *Checker) Preload(ctx context.Context, personID string, from, to time.Time) error {
+	if err := db.CheckID(personID); err != nil {
+		return fmt.Errorf("preload: person: %w", err)
+	}
+	_, err := c.scheduleOf(ctx, personID, from.Add(-Lookaround), to.Add(Lookaround))
+	return err
+}
+
 // shiftOf returns the part of s the rules need. The quotas and Days take
 // its day and month from Start, in the organisation's zone, not from its
 // stored date: Start is the instant the other rules measure, and the
-// taker's schedule will hold shifts of trades (Plan 8) that carry no roster
-// date. The two agree, because roster.Build works Start out from the date
-// in that zone, and no code changes an organisation's time_zone once it is
-// created (org.Insert takes the column's default; org.UpdateSettings
-// writes only the cutoff and the language). A feature that lets the zone
-// change must decide which of the two is authoritative.
+// taker's schedule holds shifts of pending trades (Request.Adds) that are
+// not on the taker's own rosters. The two agree, because roster.Build
+// works Start out from the date in that zone, and no code changes an
+// organisation's time_zone once it is created (org.Insert takes the
+// column's default; org.UpdateSettings writes only the cutoff and the
+// language). A feature that lets the zone change must decide which of the
+// two is authoritative.
 func shiftOf(s roster.Scheduled) Shift {
 	return Shift{ID: s.ID, UnitID: s.UnitID, TrackID: s.TrackID, MinRankLevel: s.MinRankLevel, Code: s.Code,
 		Start: s.StartsAt, End: s.EndsAt}
@@ -130,20 +288,30 @@ func shiftOf(s roster.Scheduled) Shift {
 // commit, a person added without a home membership and a change or delete
 // that leaves one without, and memberships_unit_fk keeps a unit with
 // members from being deleted.
-func party(ctx context.Context, tx pgx.Tx, tree *org.Tree, personID, shiftUnitID string, trades int) (Party, error) {
-	p, err := people.Get(ctx, tx, personID)
-	if err != nil {
-		return Party{}, err
-	}
-	profile, err := TrackProfile(ctx, tx, p.TrackID)
-	if err != nil {
-		return Party{}, err
+func (c *Checker) party(ctx context.Context, personID, shiftUnitID string, trades int) (Party, error) {
+	key := strings.ToLower(personID)
+	p, ok := c.persons[key]
+	if !ok {
+		var err error
+		if p, err = people.Get(ctx, c.tx, personID); err != nil {
+			return Party{}, err
+		}
+		c.persons[key] = p
 	}
-	rows, err := Rows(ctx, tx, p.TrackID)
-	if err != nil {
-		return Party{}, err
+	tr, ok := c.tracks[p.TrackID]
+	if !ok {
+		profile, err := TrackProfile(ctx, c.tx, p.TrackID)
+		if err != nil {
+			return Party{}, err
+		}
+		rows, err := Rows(ctx, c.tx, p.TrackID)
+		if err != nil {
+			return Party{}, err
+		}
+		tr = trackRules{profile: profile, rows: rows}
+		c.tracks[p.TrackID] = tr
 	}
-	settings, err := ForParty(tree, profile, rows, shiftUnitID, p.HomeUnitID)
+	settings, err := ForParty(c.tree, tr.profile, tr.rows, shiftUnitID, p.HomeUnitID)
 	if err != nil {
 		return Party{}, err
 	}
```

- [ ] **Step 4: Count trades and pending takes**

Create `src/server/internal/trade/check.go`:

```go
package trade

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Trades returns how many trades person personID gave or took, approved or
// pending, of shifts that start from from up to to, other than listing
// exceptID's (AC-45): what the trade quota counts before a trade. A trade
// is an approved release, where the person was its holder or its taker,
// or a pending one, where they hold the shift or made the picked request.
// Vacancies and reassignments are not trades of anyone's (decision D7).
// An exceptID of "" leaves nothing out. A person ID that is not a UUID
// returns an error wrapping db.ErrNotFound.
func Trades(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time, exceptID string) (int, error) {
	if err := db.CheckID(personID); err != nil {
		return 0, fmt.Errorf("trades: person: %w", err)
	}
	var except *string
	if exceptID != "" {
		except = &exceptID
	}
	var n int
	err := tx.QueryRow(ctx, `
		SELECT (SELECT count(*)
		        FROM trade_decisions d
		        JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
		        JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
		        WHERE d.outcome = 'approved' AND (d.holder_id = $1 OR d.taker_id = $1)
		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)
		     + (SELECT count(*)
		        FROM listings l
		        JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		        JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		        WHERE l.state = 'pending' AND l.kind = 'release' AND (s.holder_id = $1 OR r.requester_id = $1)
		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)`,
		personID, from, to, except).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("trades: %w", err)
	}
	return n, nil
}

// PendingTakes returns the shifts person personID is taking in trades
// still pending, other than listing exceptID's: the shifts of the
// listings whose picked request is theirs (AC-42, AC-45). They count in
// the person's schedule before an approver decides.
func PendingTakes(ctx context.Context, tx pgx.Tx, personID, exceptID string) ([]string, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("pending takes: person: %w", err)
	}
	var except *string
	if exceptID != "" {
		except = &exceptID
	}
	rows, err := tx.Query(ctx, `
		SELECT l.shift_id::text
		FROM listings l
		JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		WHERE l.state = 'pending' AND r.requester_id = $1 AND l.id IS DISTINCT FROM $2::uuid
		ORDER BY l.shift_id`, personID, except)
	if err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("pending takes: %w", err)
	}
	return ids, nil
}

// checker runs the rules for trades in one request's work, counting each
// party's trades and pending takes once (AC-59).
type checker struct {
	tx     pgx.Tx
	rules  *rules.Checker
	now    time.Time
	counts map[countKey]int
	takes  map[string][]string
}

type countKey struct {
	personID, exceptID string
	month              roster.Month
}

func newChecker(ctx context.Context, tx pgx.Tx, now time.Time) (*checker, error) {
	c, err := rules.NewChecker(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &checker{tx: tx, rules: c, now: now, counts: map[countKey]int{}, takes: map[string][]string{}}, nil
}

// trades returns Trades for personID in month m, read once.
func (c *checker) trades(ctx context.Context, personID string, m roster.Month, exceptID string) (int, error) {
	k := countKey{personID: strings.ToLower(personID), exceptID: exceptID, month: m}
	if n, ok := c.counts[k]; ok {
		return n, nil
	}
	loc := c.rules.Zone()
	from := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, loc)
	n, err := Trades(ctx, c.tx, personID, from, from.AddDate(0, 1, 0), exceptID)
	if err != nil {
		return 0, err
	}
	c.counts[k] = n
	return n, nil
}

// check runs the rules for takerID taking shift s, of listing listingID
// ("" for none, as in a reassignment), with the trades and pending takes
// of both sides other than this listing's (AC-42, AC-45).
func (c *checker) check(ctx context.Context, s roster.Shift, takerID, listingID string) (rules.Report, error) {
	m := roster.MonthAt(s.StartsAt, c.rules.Zone())
	req := rules.Request{ShiftID: s.ID, TakerID: takerID, Now: c.now}
	var err error
	if req.TakerTrades, err = c.trades(ctx, takerID, m, listingID); err != nil {
		return rules.Report{}, err
	}
	if s.HolderID != "" {
		if req.HolderTrades, err = c.trades(ctx, s.HolderID, m, listingID); err != nil {
			return rules.Report{}, err
		}
	}
	key := strings.ToLower(takerID) + " " + listingID
	takes, ok := c.takes[key]
	if !ok {
		if takes, err = PendingTakes(ctx, c.tx, takerID, listingID); err != nil {
			return rules.Report{}, err
		}
		c.takes[key] = takes
	}
	req.Adds = takes
	return c.rules.Check(ctx, req)
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/rules ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0. Plan 7's tests of `rules.Check` pass unchanged.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/rules/check.go \
  src/server/internal/rules/checker_test.go \
  src/server/internal/trade/check.go \
  src/server/internal/trade/check_test.go \
  src/server/internal/trade/export_test.go
git commit -m "<ticket> feat: check trades with pending trades and counts"
```

---

### Task 4: Release and cancel a shift (AC-26, AC-27, AC-30)

The first two actions, and the pattern every later one follows: lock the
row, move the state through `trade.Next`, write the audit event and the
notices, all in the caller's transaction.

- **`trade.Release`** lists a published shift for its holder before the
  cutoff (AC-26), once (AC-27), with an on-top amount and a reason as the
  shift's unit's toggles allow (D19). It refuses with `ErrNotHolder`,
  `ErrInactive`, `ErrCutoffPassed`, `ErrAlreadyListed`, `ErrOnTopOff`,
  `ErrInvalidOnTop`, `ErrReasonRequired` and `ErrInvalidReason`, in a
  savepoint so the transaction stays usable. A Draft's shift reads as
  missing (AC-14).
- **`trade.Cancel`** cancels an open or pending listing, declines its live
  requests and tells everyone involved (AC-30).
- **`notice.About`** tells people about a shift, once each, active ones
  only; the new kinds are `trade.*`, `shift.reassigned` and
  `shift.flagged`.
- **`trade.TogglesFor`** resolves a shift's toggles at its unit.

**Files:**
- Create: `src/server/internal/trade/release.go`
- Modify: `src/server/internal/notice/notice.go`
- Test: `src/server/internal/trade/release_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/trade/release_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// release runs trade.Release in a committed transaction, unless it is
// refused, and returns the listing or the refusal.
func (f fixture) release(t *testing.T, holder people.Person, shiftID string, offer trade.Offer, now time.Time) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Release(ctx, tx, holder.ID, shiftID, offer, now)
		return nil
	})
	return l, refused
}

// setRule commits r for the Nursing track.
func (f fixture) setRule(t *testing.T, r rules.Row) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, f.nursing.ID, r)
		return err
	})
}

// notices returns person p's notices, newest first.
func (f fixture) notices(t *testing.T, p people.Person) []notice.Notice {
	t.Helper()
	var list []notice.Notice
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		list, _, err = notice.List(ctx, tx, p.ID)
		return err
	})
	return list
}

// told reports whether p has a notice of kind about shiftID.
func (f fixture) told(t *testing.T, p people.Person, kind notice.Kind, shiftID string) bool {
	t.Helper()
	for _, n := range f.notices(t, p) {
		if n.Kind == kind && n.ShiftID == shiftID {
			return true
		}
	}
	return false
}

// actions returns the audit actions about shiftID, oldest first.
func (f fixture) actions(t *testing.T, shiftID string) []string {
	t.Helper()
	var out []string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT action FROM audit_events WHERE target_type = 'shift' AND target_id = $1
			ORDER BY occurred_at, id`, shiftID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out
}

// AC-26 and AC-27: the holder of a published future shift releases it
// before the cutoff, with an on-top amount and a reason, and stays
// responsible for it; a shift is listed once.
func TestAC26AHolderReleasesAShift(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 on the 10th

	l, err := f.release(t, f.ann, shift, trade.Offer{OnTop: 500, Reason: "  a family wedding  "}, at(1, 0))
	t.Run("AC-26/the listing is open, with the offer", func(t *testing.T) {
		if err != nil || l.State != trade.Open || l.Kind != trade.KindRelease || l.OnTop != 500 ||
			l.Reason != "a family wedding" || l.ListedBy != f.ann.ID || l.ShiftID != shift {
			t.Errorf("Release = %+v, %v", l, err)
		}
	})
	t.Run("AC-26/the holder stays responsible for the shift", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			s, err := roster.GetShift(ctx, tx, shift)
			if err != nil || s.HolderID != f.ann.ID || s.Traded {
				t.Errorf("shift = %+v, %v; want Ann's, not traded", s, err)
			}
			return nil
		})
		if got := f.actions(t, shift); len(got) != 1 || got[0] != "listing.released" {
			t.Errorf("audit = %v, want listing.released", got)
		}
	})
	t.Run("AC-27/the shift cannot be listed again", func(t *testing.T) {
		if _, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0)); !errors.Is(err, trade.ErrAlreadyListed) {
			t.Errorf("second Release = %v, want ErrAlreadyListed", err)
		}
	})

	other := f.shift(t, f.ward, f.ann, f.morning, 12) // 07:00 on the 12th
	draft := func() string {
		var id string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			december := roster.Month{Year: 2026, Month: time.December}
			r, _, err := roster.Ensure(ctx, tx, f.ward.ID, december)
			if err != nil {
				return err
			}
			s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: december, Loc: bangkok},
				december.Date(1), f.morning, f.ann, "")
			if err != nil {
				return err
			}
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
			id = added[0].ID
			return err
		})
		return id
	}()
	for _, c := range []struct {
		name   string
		holder people.Person
		shift  string
		offer  trade.Offer
		now    time.Time
		want   error
	}{
		{"AC-26/only the holder releases", f.cat, other, trade.Offer{}, at(1, 0), trade.ErrNotHolder},
		{"AC-26/exactly the cutoff before the start is too late", f.ann, other, trade.Offer{}, at(11, 7), trade.ErrCutoffPassed},
		{"AC-26/a shift that has started is too late", f.ann, other, trade.Offer{}, at(12, 8), trade.ErrCutoffPassed},
		{"AC-26/a Draft's shift is not found", f.ann, draft, trade.Offer{}, at(1, 0), db.ErrNotFound},
		{"AC-26/an on-top amount above the bound", f.ann, other, trade.Offer{OnTop: trade.MaxOnTop + 1}, at(1, 0), trade.ErrInvalidOnTop},
		{"AC-26/a negative on-top amount", f.ann, other, trade.Offer{OnTop: -1}, at(1, 0), trade.ErrInvalidOnTop},
		{"AC-26/a reason too long", f.ann, other, trade.Offer{Reason: strings.Repeat("ก", trade.MaxReason+1)}, at(1, 0),
			trade.ErrInvalidReason},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.release(t, c.holder, c.shift, c.offer, c.now); !errors.Is(err, c.want) {
				t.Errorf("Release = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-26/a minute more than the cutoff is in time", func(t *testing.T) {
		if _, err := f.release(t, f.ann, other, trade.Offer{}, at(11, 7).Add(-time.Minute)); err != nil {
			t.Errorf("Release = %v, want a listing", err)
		}
	})

	third := f.shift(t, f.ward, f.ann, f.morning, 14)
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.OnTop, Setting: rules.Setting{On: false}})
	f.setRule(t, rules.Row{UnitID: f.ward.ID, Rule: rules.Reason, Setting: rules.Setting{On: true}})
	for _, c := range []struct {
		name  string
		offer trade.Offer
		want  error
	}{
		{"AC-26/no on-top amount where the field is off", trade.Offer{OnTop: 1, Reason: "sick"}, trade.ErrOnTopOff},
		{"AC-26/a reason where one is required", trade.Offer{}, trade.ErrReasonRequired},
		{"AC-26/blank is no reason", trade.Offer{Reason: "   "}, trade.ErrReasonRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.release(t, f.ann, third, c.offer, at(1, 0)); !errors.Is(err, c.want) {
				t.Errorf("Release = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-26/with a reason and no on-top amount, it is listed", func(t *testing.T) {
		if _, err := f.release(t, f.ann, third, trade.Offer{Reason: "sick"}, at(1, 0)); err != nil {
			t.Errorf("Release = %v", err)
		}
	})
	t.Run("AC-54/a holder who is not active cannot release", func(t *testing.T) {
		fourth := f.shift(t, f.ward, f.ann, f.morning, 16)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.SetActive(ctx, tx, f.ann.ID, false)
			return err
		})
		if _, err := f.release(t, f.ann, fourth, trade.Offer{Reason: "sick"}, at(1, 0)); !errors.Is(err, trade.ErrInactive) {
			t.Errorf("Release = %v, want ErrInactive", err)
		}
	})
}

// requestRaw commits personID's active request for listingID straight into
// the table and returns its ID.
func (f fixture) requestRaw(t *testing.T, listingID, personID string) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
			listingID, personID).Scan(&id)
	})
	return id
}

// cancel runs trade.Cancel in a committed transaction and returns its
// answer.
func (f fixture) cancel(t *testing.T, holder people.Person, listingID string) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Cancel(ctx, tx, holder.ID, listingID, at(2, 0))
		return nil
	})
	return l, refused
}

// AC-30: the holder cancels an open or pending listing; its requests are
// declined and everyone involved is told.
func TestAC30AHolderCancelsAListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.requestRaw(t, l.ID, f.cat.ID)
	f.requestRaw(t, l.ID, f.dee.ID)

	t.Run("AC-30/only the holder cancels", func(t *testing.T) {
		if _, err := f.cancel(t, f.cat, l.ID); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Cancel = %v, want ErrNotHolder", err)
		}
	})
	t.Run("AC-30/an open listing is cancelled and its requests declined", func(t *testing.T) {
		got, err := f.cancel(t, f.ann, l.ID)
		if err != nil || got.State != trade.Cancelled || !got.ClosedAt.Equal(at(2, 0)) {
			t.Fatalf("Cancel = %+v, %v; want cancelled", got, err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			rs, err := trade.Requests(ctx, tx, l.ID)
			for _, r := range rs {
				if r.State != trade.RequestDeclined || r.Reason != "listing_cancelled" {
					t.Errorf("request = %+v, want declined, listing_cancelled", r)
				}
			}
			return err
		})
	})
	t.Run("AC-30/everyone involved is told, but not the holder who cancelled", func(t *testing.T) {
		for _, p := range []people.Person{f.cat, f.dee} {
			if !f.told(t, p, notice.KindTradeCancelled, shift) {
				t.Errorf("%s was not told", p.Name)
			}
		}
		if len(f.notices(t, f.ann)) != 0 || len(f.notices(t, f.pat)) != 0 {
			t.Errorf("Ann or Pat was told of an open listing's cancelling")
		}
		if got := f.actions(t, shift); len(got) != 2 || got[1] != "listing.cancelled" {
			t.Errorf("audit = %v, want listing.cancelled last", got)
		}
	})
	t.Run("AC-52/a cancelled listing cannot be cancelled again", func(t *testing.T) {
		if _, err := f.cancel(t, f.ann, l.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Cancel = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-30/a pending listing's approvers are told too", func(t *testing.T) {
		second := f.shift(t, f.ward, f.ann, f.morning, 12)
		pending := f.tradeRaw(t, second, f.cat.ID, trade.KindRelease, trade.Pending)
		got, err := f.cancel(t, f.ann, pending)
		if err != nil || got.State != trade.Cancelled || got.PickedRequestID != "" {
			t.Fatalf("Cancel = %+v, %v", got, err)
		}
		if !f.told(t, f.pat, notice.KindTradeCancelled, second) || !f.told(t, f.cat, notice.KindTradeCancelled, second) {
			t.Errorf("Pat and Cat should be told the pending listing was cancelled")
		}
	})
	t.Run("AC-58/another organisation's listing is not found", func(t *testing.T) {
		other, err := org.CreateOrg(context.Background(), f.pool, "Other")
		if err != nil {
			t.Fatal(err)
		}
		testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
			if _, err := trade.Cancel(context.Background(), tx, f.ann.ID, l.ID, at(2, 0)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Cancel = %v, want not found", err)
			}
			return nil
		})
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.Offer`.

- [ ] **Step 3: Name the trade notices**

Change `src/server/internal/notice/notice.go`:

```diff
diff --git a/src/server/internal/notice/notice.go b/src/server/internal/notice/notice.go
index e3b73e7..3aaa16e 100644
--- a/src/server/internal/notice/notice.go
+++ b/src/server/internal/notice/notice.go
@@ -1,6 +1,6 @@
-// Package notice keeps the in-app notices Vein gives a person (AC-14): for
-// now, that a roster of one of their units was published. Plan 9 adds the
-// other kinds and sends them over LINE as well.
+// Package notice keeps the in-app notices Vein gives a person: that a
+// roster of one of their units was published (AC-14), and what happened to
+// a trade they are part of (Plan 8). Plan 9 sends them over LINE as well.
 package notice
 
 import (
@@ -20,15 +20,53 @@ type Kind string
 // was published.
 const KindRosterPublished Kind = "roster.published"
 
+// The kinds of notice about a shift being traded, each naming the shift.
+const (
+	// KindTradeRequested tells a holder someone requested their shift.
+	KindTradeRequested Kind = "trade.requested"
+	// KindTradeWithdrawn tells a holder a request was withdrawn (AC-48).
+	KindTradeWithdrawn Kind = "trade.withdrawn"
+	// KindTradePicked tells the picked requester and the approvers that
+	// the holder picked a request (AC-29).
+	KindTradePicked Kind = "trade.picked"
+	// KindTradeApproved tells the holder and the taker a trade was
+	// approved (AC-36).
+	KindTradeApproved Kind = "trade.approved"
+	// KindTradeRejected tells the taker and the holder an approver
+	// rejected the picked request (AC-39).
+	KindTradeRejected Kind = "trade.rejected"
+	// KindTradeDeclined tells a requester their request was declined: the
+	// shift went to someone else, or they are no longer eligible (AC-53).
+	KindTradeDeclined Kind = "trade.declined"
+	// KindTradeCancelled tells everyone involved a listing was cancelled
+	// (AC-17, AC-30, AC-54).
+	KindTradeCancelled Kind = "trade.cancelled"
+	// KindTradeExpired tells everyone involved a listing reached its
+	// cutoff (AC-31, AC-56).
+	KindTradeExpired Kind = "trade.expired"
+	// KindTradeFYI tells the approvers of a taker's home unit that they
+	// took a shift of another unit; they cannot block it (AC-35).
+	KindTradeFYI Kind = "trade.fyi"
+	// KindShiftReassigned tells the old and new holder, and both home
+	// units' approvers, of an emergency reassignment (AC-40).
+	KindShiftReassigned Kind = "shift.reassigned"
+	// KindShiftFlagged tells a Roster Manager that a rostered shift's
+	// holder was deactivated (AC-54).
+	KindShiftFlagged Kind = "shift.flagged"
+)
+
 // Notice is one notice to one person.
 type Notice struct {
 	ID   string
 	Kind Kind
 	// RosterID, UnitID and Month, YYYY-MM, are the roster a roster notice
 	// is about.
-	RosterID  string
-	UnitID    string
-	Month     string
+	RosterID string
+	UnitID   string
+	Month    string
+	// ShiftID is the shift a notice about a trade is about; empty once the
+	// shift is deleted.
+	ShiftID   string
 	CreatedAt time.Time
 	// ReadAt is when the person read the notice; zero while it is unread.
 	ReadAt time.Time
@@ -58,6 +96,32 @@ func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, erro
 	return int(tag.RowsAffected()), nil
 }
 
+// About tells each active person of personIDs, once, kind about shift
+// shiftID, and returns how many it told. A shift or person that is not the
+// organisation's tells no one.
+func About(ctx context.Context, tx pgx.Tx, kind Kind, shiftID string, personIDs []string) (int, error) {
+	if err := db.CheckID(shiftID); err != nil {
+		return 0, fmt.Errorf("notify %s: %w", kind, err)
+	}
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return 0, fmt.Errorf("notify %s: person: %w", kind, err)
+		}
+	}
+	if len(personIDs) == 0 {
+		return 0, nil
+	}
+	tag, err := tx.Exec(ctx, `
+		INSERT INTO notifications (person_id, kind, shift_id)
+		SELECT p.id, $2, s.id
+		FROM persons p JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
+		WHERE p.id = ANY ($3::uuid[]) AND p.active`, shiftID, string(kind), personIDs)
+	if err != nil {
+		return 0, fmt.Errorf("notify %s: %w", kind, err)
+	}
+	return int(tag.RowsAffected()), nil
+}
+
 // List returns MaxListed of person personID's notices, unread first, then
 // newest first, and how many of all theirs are unread. Listing unread
 // notices first means none is out of reach: once the listed ones are
@@ -68,7 +132,7 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	}
 	rows, err := tx.Query(ctx, `
 		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
-		       coalesce(to_char(r.month, 'YYYY-MM'), ''), n.created_at, n.read_at
+		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''), n.created_at, n.read_at
 		FROM notifications n
 		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
 		WHERE n.person_id = $1
@@ -80,7 +144,7 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
 		var n Notice
 		var read *time.Time
-		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.CreatedAt, &read)
+		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.CreatedAt, &read)
 		if read != nil {
 			n.ReadAt = *read
 		}
```

- [ ] **Step 4: Write release and cancel**

Create `src/server/internal/trade/release.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// MaxOnTop is the most baht a holder may offer on top of a shift's pay, as
// listings_on_top_check bounds it.
const MaxOnTop = 100000

// MaxReason is the most characters a reason may have, as the tables'
// reason checks bound it.
const MaxReason = 500

// Errors of the actions, besides ErrAlreadyDecided, ErrWrongKind and
// db.ErrNotFound.
var (
	// ErrNotHolder reports someone acting on a shift as its holder who is
	// not: only the holder releases, cancels and picks (AC-26, AC-29,
	// AC-30).
	ErrNotHolder = errors.New("only the shift's holder may do this")
	// ErrInactive reports a person who is not active: they can neither
	// trade nor be traded with (AC-54).
	ErrInactive = errors.New("the person is not active")
	// ErrCutoffPassed reports a shift whose trade cutoff has been reached
	// (AC-08, AC-26): trading on it has stopped.
	ErrCutoffPassed = errors.New("the shift's trade cutoff has passed")
	// ErrAlreadyListed reports a shift that already has an active listing
	// (AC-27).
	ErrAlreadyListed = errors.New("the shift already has an active listing")
	// ErrOnTopOff reports an on-top amount where the on-top field is off
	// (AC-26, AC-44).
	ErrOnTopOff = errors.New("the on-top field is off for this shift")
	// ErrInvalidOnTop reports an on-top amount below 0 or above MaxOnTop.
	ErrInvalidOnTop = errors.New("an on-top amount is a whole number of baht from 0 to 100000")
	// ErrReasonRequired reports a release with no reason where one is
	// required (AC-26, AC-44), or an override or reassignment with none
	// (AC-37, AC-40).
	ErrReasonRequired = errors.New("a reason is required")
	// ErrInvalidReason reports a reason of more than MaxReason characters,
	// or one that is not text a person can read.
	ErrInvalidReason = errors.New("a reason is at most 500 characters of visible text")
)

// Offer is what a holder adds when they release a shift (AC-26).
type Offer struct {
	// OnTop is the whole baht offered on top of the shift's pay; 0 for
	// none.
	OnTop int
	// Reason is why they release it; empty for none.
	Reason string
}

// Toggles are the two toggles of AC-44 for a shift, resolved at its unit
// for its track (Plan 7, D5): whether a release needs a reason, and
// whether the on-top field is shown.
type Toggles struct {
	ReasonRequired bool
	OnTop          bool
}

// TogglesFor returns the toggles of shift s's track at its unit.
func TogglesFor(ctx context.Context, tx pgx.Tx, tree *org.Tree, s roster.Shift) (Toggles, error) {
	profile, err := rules.TrackProfile(ctx, tx, s.TrackID)
	if err != nil {
		return Toggles{}, err
	}
	rows, err := rules.Rows(ctx, tx, s.TrackID)
	if err != nil {
		return Toggles{}, err
	}
	resolved, err := rules.Resolve(tree, profile, rows, s.UnitID)
	if err != nil {
		return Toggles{}, err
	}
	return Toggles{ReasonRequired: resolved[rules.Reason].Setting.On, OnTop: resolved[rules.OnTop].Setting.On}, nil
}

// cleanReason returns reason trimmed as a name is (names.Trim): empty when
// it has no visible character, and ErrInvalidReason when it is not valid
// UTF-8, holds a NUL or is longer than MaxReason characters.
func cleanReason(reason string) (string, error) {
	if !utf8.ValidString(reason) || strings.IndexByte(reason, 0) >= 0 {
		return "", ErrInvalidReason
	}
	reason = names.Trim(reason)
	if utf8.RuneCountInString(reason) > MaxReason {
		return "", ErrInvalidReason
	}
	return reason, nil
}

// publishedShift returns shift id if its roster is published; a Draft's
// shift reads as missing, as it does to everyone but its Roster Managers
// (Plan 4, D14).
func publishedShift(ctx context.Context, tx pgx.Tx, id string) (roster.Shift, error) {
	s, err := roster.GetShift(ctx, tx, id)
	if err != nil {
		return roster.Shift{}, err
	}
	r, err := roster.Get(ctx, tx, s.RosterID)
	if err != nil {
		return roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return roster.Shift{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	return s, nil
}

// beforeCutoff returns ErrCutoffPassed unless more than the organisation's
// cutoff is left at now before shift s starts (Plan 7, D6).
func beforeCutoff(ctx context.Context, tx pgx.Tx, s roster.Shift, now time.Time) error {
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	if s.StartsAt.Sub(now) <= time.Duration(settings.TradeCutoffHours)*time.Hour {
		return ErrCutoffPassed
	}
	return nil
}

// active returns ErrInactive unless person id is active.
func active(ctx context.Context, tx pgx.Tx, id string) (people.Person, error) {
	p, err := people.Get(ctx, tx, id)
	if err != nil {
		return people.Person{}, err
	}
	if !p.Active {
		return people.Person{}, ErrInactive
	}
	return p, nil
}

// Release lists shift shiftID, of a published roster, for its holder,
// holderID, at now (AC-26): a listing in OPEN, with offer's on-top amount
// and reason. The holder stays responsible for the shift until a trade is
// approved. It refuses someone who is not the holder (ErrNotHolder) or not
// active (ErrInactive), a shift whose cutoff has passed (ErrCutoffPassed),
// a shift with an active listing (ErrAlreadyListed, AC-27), an on-top
// amount where the field is off (ErrOnTopOff) or out of bounds
// (ErrInvalidOnTop), and a missing reason where one is required
// (ErrReasonRequired) or a bad one (ErrInvalidReason). A Draft's shift, and
// another organisation's, read as missing. It writes in a savepoint, so a
// refusal leaves tx usable, and records listing.released.
func Release(ctx context.Context, tx pgx.Tx, holderID, shiftID string, offer Offer, now time.Time) (Listing, error) {
	s, err := publishedShift(ctx, tx, shiftID)
	if err != nil {
		return Listing{}, err
	}
	if !strings.EqualFold(s.HolderID, holderID) {
		return Listing{}, ErrNotHolder
	}
	if _, err := active(ctx, tx, holderID); err != nil {
		return Listing{}, err
	}
	if err := beforeCutoff(ctx, tx, s, now); err != nil {
		return Listing{}, err
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, err
	}
	toggles, err := TogglesFor(ctx, tx, tree, s)
	if err != nil {
		return Listing{}, err
	}
	switch {
	case offer.OnTop < 0 || offer.OnTop > MaxOnTop:
		return Listing{}, ErrInvalidOnTop
	case offer.OnTop > 0 && !toggles.OnTop:
		return Listing{}, ErrOnTopOff
	}
	reason, err := cleanReason(offer.Reason)
	if err != nil {
		return Listing{}, err
	}
	if reason == "" && toggles.ReasonRequired {
		return Listing{}, ErrReasonRequired
	}
	l, err := insertListing(ctx, tx, s.ID, KindRelease, holderID, offer.OnTop, reason)
	if err != nil {
		return Listing{}, err
	}
	after := map[string]string{"listingId": l.ID, "state": string(Open)}
	if l.OnTop > 0 {
		after["onTop"] = strconv.Itoa(l.OnTop)
	}
	if l.Reason != "" {
		after["reason"] = l.Reason
	}
	if err := record(ctx, tx, audit.Person(holderID), "listing.released", s, nil, after); err != nil {
		return Listing{}, err
	}
	return l, nil
}

// insertListing writes an open listing of shift shiftID in a savepoint.
func insertListing(ctx context.Context, tx pgx.Tx, shiftID string, kind Kind, by string, onTop int, reason string) (Listing, error) {
	var l Listing
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		l, err = scanListing(sp.QueryRow(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by, on_top, reason)
			VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, ''))
			RETURNING `+listingColumns, shiftID, kind, by, onTop, reason))
		return err
	})
	if db.ConstraintViolated(err, "listings_one_active") {
		return Listing{}, ErrAlreadyListed
	}
	if err != nil {
		return Listing{}, fmt.Errorf("list shift: %w", err)
	}
	return l, nil
}

// lock returns listing id locked until tx ends, so that of two actions on
// one listing the second waits and then sees what the first did (AC-52).
func lock(ctx context.Context, tx pgx.Tx, id string) (Listing, error) {
	return getListing(ctx, tx, id, " FOR UPDATE")
}

// Cancel cancels listing listingID for the holder of its shift, holderID
// (AC-30): an OPEN or PENDING listing moves to CANCELLED, its live requests
// are declined, and everyone involved is told. It refuses someone who is
// not the holder of a released shift (ErrNotHolder), and a listing that is
// no longer active (ErrAlreadyDecided, AC-52). It records listing.cancelled.
func Cancel(ctx context.Context, tx pgx.Tx, holderID, listingID string, now time.Time) (Listing, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Listing{}, err
	}
	if l.Kind != KindRelease || !strings.EqualFold(s.HolderID, holderID) {
		return Listing{}, ErrNotHolder
	}
	return closeListing(ctx, tx, audit.Person(holderID), l, s, EventCancel, "listing_cancelled", now)
}

// closeListing moves listing l, of shift s, locked, to the state event e
// leads to, cancelled or expired; declines its live requests with
// declineReason; tells everyone involved but the actor; and records
// listing.<state> as actor did it. A listing no longer active returns
// ErrAlreadyDecided.
func closeListing(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing, s roster.Shift, e Event, declineReason string,
	now time.Time) (Listing, error) {
	to, err := Next(l.Kind, l.State, e)
	if err != nil {
		return Listing{}, err
	}
	involved, err := involvedIn(ctx, tx, l, s)
	if err != nil {
		return Listing{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trade_requests SET state = 'declined', reason = $2, closed_at = $3
		WHERE listing_id = $1 AND state IN ('active', 'picked')`, l.ID, declineReason, now); err != nil {
		return Listing{}, fmt.Errorf("decline requests: %w", err)
	}
	before := l.State
	if l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = $2, picked_request_id = NULL, closed_at = $3 WHERE id = $1
		RETURNING `+listingColumns, l.ID, to, now)); err != nil {
		return Listing{}, fmt.Errorf("close listing: %w", err)
	}
	kind := notice.KindTradeCancelled
	if to == Expired {
		kind = notice.KindTradeExpired
	}
	if _, err := notice.About(ctx, tx, kind, s.ID, without(involved, actor.PersonID)); err != nil {
		return Listing{}, err
	}
	err = record(ctx, tx, actor, "listing."+string(to), s, map[string]string{"listingId": l.ID, "state": string(before)},
		map[string]string{"listingId": l.ID, "state": string(to)})
	if err != nil {
		return Listing{}, err
	}
	return l, nil
}

// involvedIn returns everyone involved in listing l of shift s: its holder,
// the people with a live request, and, for a vacancy or a pending listing,
// the approvers it is routed to (AC-30, AC-31, AC-56).
func involvedIn(ctx context.Context, tx pgx.Tx, l Listing, s roster.Shift) ([]string, error) {
	var out []string
	if s.HolderID != "" {
		out = append(out, s.HolderID)
	}
	requests, err := Requests(ctx, tx, l.ID)
	if err != nil {
		return nil, err
	}
	var picked string
	for _, r := range requests {
		if r.State.Live() {
			out = append(out, r.RequesterID)
		}
		if r.State == RequestPicked {
			picked = r.RequesterID
		}
	}
	if l.Kind == KindVacancy || l.State == Pending {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return nil, err
		}
		approvers, err := Approvers(ctx, tx, tree, s.UnitID, s.HolderID, picked)
		if err != nil {
			return nil, err
		}
		out = append(out, approvers...)
	}
	return out, nil
}

// without returns ids without id, in a new slice.
func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, x := range ids {
		if !strings.EqualFold(x, id) {
			out = append(out, x)
		}
	}
	return out
}

// record records action on shift s, under its unit, as actor did it: a
// shift's history shows every trade event (AC-21, AC-50).
func record(ctx context.Context, tx pgx.Tx, actor audit.Actor, action string, s roster.Shift, before, after map[string]string) error {
	return audit.Record(ctx, tx, actor, audit.Event{Action: action, TargetType: "shift", TargetID: s.ID,
		TargetLabel: s.Date, ScopeUnitID: s.UnitID, Before: before, After: after})
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/notice ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/notice/notice.go \
  src/server/internal/trade/release.go \
  src/server/internal/trade/release_test.go
git commit -m "<ticket> feat: release and cancel a shift"
```

---

### Task 5: Request, withdraw and pick (AC-28, AC-29, AC-41, AC-52, AC-53)

The requester's and the holder's actions, each with the rules (D4).

- **`trade.MakeRequest`** checks the trade on the requester's schedule
  after it; a Block refuses with `ErrBlocked` and the report (AC-41). It
  refuses the holder (`ErrOwnShift`), an inactive person, a passed cutoff,
  a second live request (`ErrAlreadyRequested`, AC-28) and a person an
  approver rejected for the listing (`ErrRejectedBefore`, AC-39). The
  holder, or a vacancy's approvers, are told.
- **`trade.Withdraw`** withdraws a live request; a picked one's listing
  returns to open (AC-28).
- **`trade.Review`** returns the live requests with their results now, and
  first declines, with the reason, every request whose requester is no
  longer active or eligible (AC-53, D6). It writes, so it takes the lock.
- **`trade.Pick`** rechecks, then moves the listing to pending and tells
  the picked requester and the routed approvers (AC-29, AC-33). A request
  just declined returns `ErrNotEligible`; a Block, `ErrBlocked`.
- A pick racing a withdrawal: the second finds the state moved (AC-52).

**Files:**
- Create: `src/server/internal/trade/request.go`
- Test: `src/server/internal/trade/request_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/trade/request_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// ask runs trade.MakeRequest in a committed transaction, at the start of
// November, and returns its answer.
func (f fixture) ask(t *testing.T, p people.Person, listingID string) (trade.Request, rules.Report, error) {
	t.Helper()
	var r trade.Request
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		r, report, refused = trade.MakeRequest(ctx, tx, p.ID, listingID, at(1, 0))
		return nil
	})
	return r, report, refused
}

// withdraw runs trade.Withdraw in a committed transaction.
func (f fixture) withdraw(t *testing.T, p people.Person, requestID string) (trade.Request, error) {
	t.Helper()
	var r trade.Request
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		r, refused = trade.Withdraw(ctx, tx, p.ID, requestID, at(1, 1))
		return nil
	})
	return r, refused
}

// pick runs trade.Pick in a committed transaction.
func (f fixture) pick(t *testing.T, holder people.Person, listingID, requestID string) (trade.Listing, rules.Report, error) {
	t.Helper()
	var l trade.Listing
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, report, refused = trade.Pick(ctx, tx, holder.ID, listingID, requestID, at(1, 2))
		return nil
	})
	return l, report, refused
}

// review runs trade.Review in a committed transaction.
func (f fixture) review(t *testing.T, listingID string) []trade.Reviewed {
	t.Helper()
	var out []trade.Reviewed
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.Review(ctx, tx, listingID, at(1, 3))
		return err
	})
	return out
}

// AC-28: an eligible person requests a listing once, seeing their rule
// results, and may withdraw it before approval.
func TestAC28APersonRequestsAListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	r, report, err := f.ask(t, f.cat, l.ID)
	t.Run("AC-28/Cat's request is active, with her rule results", func(t *testing.T) {
		if err != nil || r.State != trade.RequestActive || r.RequesterID != f.cat.ID || report.Outcome() != rules.Pass ||
			len(report.Results) == 0 {
			t.Errorf("MakeRequest = %+v, %+v, %v; want an active request that passes", r, report, err)
		}
		if !f.told(t, f.ann, notice.KindTradeRequested, shift) {
			t.Errorf("Ann was not told of the request")
		}
	})
	for _, c := range []struct {
		name string
		who  people.Person
		want error
	}{
		{"AC-28/one live request per person and listing", f.cat, trade.ErrAlreadyRequested},
		{"AC-28/the holder cannot request her own shift", f.ann, trade.ErrOwnShift},
		{"AC-41/a Block failure refuses the request: Eve is beyond Surgery's boundary", f.eve, trade.ErrBlocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.ask(t, c.who, l.ID); !errors.Is(err, c.want) {
				t.Errorf("MakeRequest = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-25/a refused request reports each failing check with its limit and actual value", func(t *testing.T) {
		_, report, _ := f.ask(t, f.eve, l.ID)
		if report.Outcome() != rules.Blocked {
			t.Fatalf("Outcome = %s, want block", report.Outcome())
		}
		for _, x := range report.Results {
			if x.Rule == rules.Eligibility && !x.Passed && x.Detail == "boundary" && x.Limit != "" && x.Actual != "" {
				return
			}
		}
		t.Errorf("no failing boundary check with its limit and actual value: %+v", report.Results)
	})
	t.Run("AC-28/only the requester withdraws", func(t *testing.T) {
		if _, err := f.withdraw(t, f.dee, r.ID); !errors.Is(err, trade.ErrNotRequester) {
			t.Errorf("Withdraw = %v, want ErrNotRequester", err)
		}
	})
	t.Run("AC-28/Cat withdraws her request, and Ann is told in the app", func(t *testing.T) {
		got, err := f.withdraw(t, f.cat, r.ID)
		if err != nil || got.State != trade.RequestWithdrawn {
			t.Errorf("Withdraw = %+v, %v", got, err)
		}
		if !f.told(t, f.ann, notice.KindTradeWithdrawn, shift) {
			t.Errorf("Ann was not told of the withdrawal")
		}
	})
	t.Run("AC-52/a withdrawn request cannot be withdrawn again", func(t *testing.T) {
		if _, err := f.withdraw(t, f.cat, r.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Withdraw = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-28/having withdrawn, Cat may request again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Errorf("MakeRequest = %v", err)
		}
	})
	t.Run("AC-26/a listing past its cutoff takes no request", func(t *testing.T) {
		var err error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, _, err = trade.MakeRequest(ctx, tx, f.dee.ID, l.ID, at(9, 7))
			return nil
		})
		if !errors.Is(err, trade.ErrCutoffPassed) {
			t.Errorf("MakeRequest = %v, want ErrCutoffPassed", err)
		}
	})
}

// AC-29: the holder sees each request with ✅, ⚠️ or 🔶 and its rule
// detail, and picks one: the listing moves to PENDING and the picked
// requester and the approvers are told.
func TestAC29TheHolderPicksARequest(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 11 * 60}})
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 to 15:00 on the 10th
	f.shift(t, f.surgery, f.dee, f.afternoon, 9)      // 15:00 to 23:00 on the 9th: 8 hours' rest
	f.shift(t, f.surgery, f.sam, f.night, 9)          // 23:00 on the 9th to 07:00: 16 hours' duty
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var requests []trade.Request
	for _, p := range []people.Person{f.cat, f.dee, f.sam} {
		r, _, err := f.ask(t, p, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, r)
	}
	cat, sam := requests[0], requests[2]
	t.Run("AC-29/each request shows its outcome and its rule detail", func(t *testing.T) {
		got := f.review(t, l.ID)
		if len(got) != 3 {
			t.Fatalf("Review = %+v, want three", got)
		}
		for i, want := range []rules.Outcome{rules.Pass, rules.Warned, rules.NeedOverride} {
			if got[i].Request.ID != requests[i].ID || got[i].Report.Outcome() != want {
				t.Errorf("request %d = %s, %s; want %s, %s", i+1, got[i].Request.ID, got[i].Report.Outcome(), requests[i].ID, want)
			}
		}
		for _, x := range got[1].Report.Results {
			if x.Rule == rules.Rest && (x.Passed || x.Actual != "480" || x.Limit != "660") {
				t.Errorf("Dee's rest = %+v, want ⚠️ 480 of 660 minutes", x)
			}
		}
	})
	t.Run("AC-29/only the holder picks", func(t *testing.T) {
		if _, _, err := f.pick(t, f.cat, l.ID, cat.ID); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Pick = %v, want ErrNotHolder", err)
		}
	})
	t.Run("AC-29/Ann picks Sam: the listing is pending, and Sam and the approvers are told", func(t *testing.T) {
		got, report, err := f.pick(t, f.ann, l.ID, sam.ID)
		if err != nil || got.State != trade.Pending || got.PickedRequestID != sam.ID || report.Outcome() != rules.NeedOverride {
			t.Fatalf("Pick = %+v, %s, %v", got, report.Outcome(), err)
		}
		if !f.told(t, f.sam, notice.KindTradePicked, shift) || !f.told(t, f.pat, notice.KindTradePicked, shift) {
			t.Errorf("Sam and Pat should be told of the pick")
		}
		if f.told(t, f.oli, notice.KindTradePicked, shift) {
			t.Errorf("Oli, the Org Admin, was told though Pat can decide")
		}
	})
	t.Run("AC-52/a second pick finds the listing decided", func(t *testing.T) {
		if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Pick = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-28/Sam withdraws his picked request, and the listing is open again", func(t *testing.T) {
		if _, err := f.withdraw(t, f.sam, sam.ID); err != nil {
			t.Fatal(err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
				t.Errorf("listing = %+v, %v; want open", got, err)
			}
			return nil
		})
	})
	t.Run("AC-29/a vacancy is not picked by a holder", func(t *testing.T) {
		vacant := f.shift(t, f.ward, f.ann, f.morning, 20)
		var listing string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacant); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text",
				vacant, f.pat.ID).Scan(&listing)
		})
		if _, _, err := f.pick(t, f.ann, listing, cat.ID); !errors.Is(err, trade.ErrWrongKind) {
			t.Errorf("Pick = %v, want ErrWrongKind", err)
		}
	})
}

// AC-53: when a request is next checked, one whose requester is no longer
// eligible is declined with the reason.
func TestAC53ARequestNoLongerEligibleIsDeclined(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); err != nil {
		t.Fatal(err)
	}
	// Surgery stops being a boundary and Ward 5B becomes one: Ward 5A is
	// now beyond Cat's.
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = (id = $1) WHERE id IN ($1, $2)", f.ward5b.ID, f.surgery.ID)
		return err
	})
	got := f.review(t, l.ID)
	t.Run("AC-53/the request is declined as not eligible, and the listing is open again", func(t *testing.T) {
		if len(got) != 0 {
			t.Errorf("Review = %+v, want no live request", got)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible {
				t.Errorf("request = %+v, %v; want declined, not_eligible", r, err)
			}
			listing, err := trade.Get(ctx, tx, l.ID)
			if err != nil || listing.State != trade.Open {
				t.Errorf("listing = %+v, %v; want open", listing, err)
			}
			return nil
		})
		if !f.told(t, f.cat, notice.KindTradeDeclined, shift) {
			t.Errorf("Cat was not told")
		}
	})
	t.Run("AC-54/a requester who is deactivated is declined too", func(t *testing.T) {
		dee, _, err := f.ask(t, f.dee, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.SetActive(ctx, tx, f.dee.ID, false)
			return err
		})
		if got := f.review(t, l.ID); len(got) != 0 {
			t.Errorf("Review = %+v, want none", got)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.Reason != trade.DeclinedInactive {
				t.Errorf("request = %+v, %v; want declined, requester_inactive", r, err)
			}
			return nil
		})
	})
}

// race runs first in a transaction it leaves open, then second in another
// one, which must wait for the first's lock; it commits the first, and
// returns second's answer once it has, committing second's transaction
// unless it failed.
func (f fixture) race(t *testing.T, first, second func(ctx context.Context, tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if err := first(ctx, tx1); err != nil {
		t.Fatal(err)
	}
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid, holder := testdb.BackendPID(t, tx2), testdb.BackendPID(t, tx1)
	done := make(chan error, 1)
	go func() { done <- second(ctx, tx2) }()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	err := <-done
	if err == nil {
		if cerr := tx2.Commit(ctx); cerr != nil {
			t.Fatal(cerr)
		}
	}
	return err
}

// AC-52: of a pick and a withdrawal of one request, the first wins and the
// second finds it already decided.
func TestAC52APickAndAWithdrawal(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Withdraw(ctx, tx, f.cat.ID, cat.ID, at(1, 1))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, cat.ID, at(1, 1).Add(time.Second))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the pick after the withdrawal = %v, want ErrAlreadyDecided", err)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.Reviewed`.

- [ ] **Step 3: Write request, withdraw, review and pick**

Create `src/server/internal/trade/request.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Errors of requests and picks.
var (
	// ErrOwnShift reports a holder requesting their own shift.
	ErrOwnShift = errors.New("the person holds the shift")
	// ErrAlreadyRequested reports a person with a live request for the
	// listing already (AC-28).
	ErrAlreadyRequested = errors.New("the person already has a request for this listing")
	// ErrRejectedBefore reports a person whose request for the listing an
	// approver rejected: they cannot request it again (AC-39).
	ErrRejectedBefore = errors.New("the person's request for this listing was rejected")
	// ErrNotRequester reports someone withdrawing a request that is not
	// theirs.
	ErrNotRequester = errors.New("only the requester may withdraw a request")
	// ErrBlocked reports a trade a check fails at Block: it cannot be
	// requested, picked or approved (AC-38, AC-41).
	ErrBlocked = errors.New("a rule blocks the trade")
	// ErrNotEligible reports a request declined because its requester is
	// no longer eligible for the shift (AC-53).
	ErrNotEligible = errors.New("the requester is no longer eligible")
)

// The reasons Vein declines a request with (RequestDeclined), which the app
// translates.
const (
	DeclinedCancelled   = "listing_cancelled"  // the listing was cancelled (AC-17, AC-30, AC-54)
	DeclinedExpired     = "listing_expired"    // the cutoff came first (AC-31)
	DeclinedTaken       = "listing_taken"      // another request was approved (AC-36)
	DeclinedNotEligible = "not_eligible"       // the requester no longer passes AC-22 (AC-53)
	DeclinedInactive    = "requester_inactive" // the requester was deactivated (AC-54)
)

// Reviewed is a live request with the rules' results for it now (AC-29).
type Reviewed struct {
	Request Request
	Report  rules.Report
}

// MakeRequest asks for listing listingID for requesterID at now (AC-28),
// after checking the trade: the rules run on the requester's whole
// schedule after it (AC-42), and a Block failure refuses the request with
// ErrBlocked and the report (AC-41). It returns the request and the
// report. It refuses a listing no longer open (ErrAlreadyDecided), the
// holder (ErrOwnShift), a person who is not active (ErrInactive), a shift
// whose cutoff has passed (ErrCutoffPassed), a second live request
// (ErrAlreadyRequested), and a person an approver rejected for it
// (ErrRejectedBefore, AC-39). The holder, or a vacancy's approvers, are
// told; it records request.created.
func MakeRequest(ctx context.Context, tx pgx.Tx, requesterID, listingID string, now time.Time) (Request, rules.Report, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	if l.State != Open {
		return Request{}, rules.Report{}, ErrAlreadyDecided
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	if strings.EqualFold(s.HolderID, requesterID) {
		return Request{}, rules.Report{}, ErrOwnShift
	}
	if _, err := active(ctx, tx, requesterID); err != nil {
		return Request{}, rules.Report{}, err
	}
	if err := beforeCutoff(ctx, tx, s, now); err != nil {
		return Request{}, rules.Report{}, err
	}
	var rejected, live bool
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(bool_or(state = 'rejected'), false), coalesce(bool_or(state IN ('active', 'picked')), false)
		FROM trade_requests WHERE listing_id = $1 AND requester_id = $2`, l.ID, requesterID).Scan(&rejected, &live); err != nil {
		return Request{}, rules.Report{}, fmt.Errorf("make request: %w", err)
	}
	switch {
	case rejected:
		return Request{}, rules.Report{}, ErrRejectedBefore
	case live:
		return Request{}, rules.Report{}, ErrAlreadyRequested
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	report, err := c.check(ctx, s, requesterID, l.ID)
	if err != nil {
		return Request{}, rules.Report{}, err
	}
	if !report.CanRequest() {
		return Request{}, report, ErrBlocked
	}
	var r Request
	if r, err = scanRequest(tx.QueryRow(ctx, `
		INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING `+requestColumns,
		l.ID, requesterID)); err != nil {
		return Request{}, rules.Report{}, fmt.Errorf("make request: %w", err)
	}
	tell := []string{s.HolderID}
	if l.Kind == KindVacancy {
		if tell, err = Approvers(ctx, tx, c.rules.Tree(), s.UnitID, requesterID); err != nil {
			return Request{}, rules.Report{}, err
		}
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeRequested, s.ID, nonEmpty(tell)); err != nil {
		return Request{}, rules.Report{}, err
	}
	if err := record(ctx, tx, audit.Person(requesterID), "request.created", s, nil,
		map[string]string{"listingId": l.ID, "requestId": r.ID, "requesterId": requesterID}); err != nil {
		return Request{}, rules.Report{}, err
	}
	return r, report, nil
}

// nonEmpty returns ids without the empty ones, in a new slice.
func nonEmpty(ids []string) []string { return without(ids, "") }

// Withdraw withdraws request requestID for its requester, requesterID, at
// now, before an approver decides it (AC-28): a picked request's listing
// returns to OPEN. The holder is told, in the app only (AC-48). It refuses
// someone else's request (ErrNotRequester) and one no longer live
// (ErrAlreadyDecided, AC-52). It records request.withdrawn.
func Withdraw(ctx context.Context, tx pgx.Tx, requesterID, requestID string, now time.Time) (Request, error) {
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Request{}, err
	}
	l, err := lock(ctx, tx, r.ListingID)
	if err != nil {
		return Request{}, err
	}
	// Every change to a listing's requests holds the listing's lock, so
	// this read sees the last one.
	if r, err = GetRequest(ctx, tx, requestID); err != nil {
		return Request{}, err
	}
	if !strings.EqualFold(r.RequesterID, requesterID) {
		return Request{}, ErrNotRequester
	}
	if !r.State.Live() {
		return Request{}, ErrAlreadyDecided
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Request{}, err
	}
	if r.State == RequestPicked {
		if err := unpick(ctx, tx, l); err != nil {
			return Request{}, err
		}
	}
	if r, err = closeRequest(ctx, tx, r.ID, RequestWithdrawn, "", now); err != nil {
		return Request{}, err
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeWithdrawn, s.ID, nonEmpty([]string{s.HolderID})); err != nil {
		return Request{}, err
	}
	if err := record(ctx, tx, audit.Person(requesterID), "request.withdrawn", s,
		map[string]string{"requestId": r.ID, "state": "live"}, map[string]string{"requestId": r.ID, "state": string(r.State)}); err != nil {
		return Request{}, err
	}
	return r, nil
}

// unpick returns pending listing l, locked, to OPEN, its picked request
// dropped.
func unpick(ctx context.Context, tx pgx.Tx, l Listing) error {
	to, err := Next(l.Kind, l.State, EventDrop)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE listings SET state = $2, picked_request_id = NULL WHERE id = $1", l.ID, to); err != nil {
		return fmt.Errorf("unpick: %w", err)
	}
	return nil
}

// closeRequest moves request id to state, a closed one, with reason, at
// now, and returns it.
func closeRequest(ctx context.Context, tx pgx.Tx, id string, state RequestState, reason string, now time.Time) (Request, error) {
	r, err := scanRequest(tx.QueryRow(ctx, `
		UPDATE trade_requests SET state = $2, reason = NULLIF($3, ''), closed_at = $4 WHERE id = $1
		RETURNING `+requestColumns, id, state, reason, now))
	if err != nil {
		return Request{}, fmt.Errorf("close request: %w", err)
	}
	return r, nil
}

// Review returns listing listingID's live requests, oldest first, each
// with the rules' results for it at now (AC-29), for its holder or an
// approver to choose from. It first declines, with the reason, every
// request whose requester is no longer active or eligible (AC-53, AC-54),
// so it writes, and takes the listing's lock. A listing no longer active
// has no live requests.
func Review(ctx context.Context, tx pgx.Tx, listingID string, now time.Time) ([]Reviewed, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return nil, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	_, reviewed, err := recheck(ctx, tx, c, l, s)
	return reviewed, err
}

// recheck runs the rules for every live request of listing l, locked, of
// shift s, at c's time (AC-53): a request whose requester is no longer
// active, or no longer passes AC-22's checks, is declined with the reason,
// and its requester told; a picked one so declined returns the listing to
// OPEN. It returns the listing as it now is and the requests still live,
// with their reports. Rule failures other than eligibility leave a request
// live: the holder or approver sees them (AC-29, AC-38).
func recheck(ctx context.Context, tx pgx.Tx, c *checker, l Listing, s roster.Shift) (Listing, []Reviewed, error) {
	requests, err := Requests(ctx, tx, l.ID)
	if err != nil {
		return Listing{}, nil, err
	}
	var out []Reviewed
	for _, r := range requests {
		if !r.State.Live() {
			continue
		}
		reason := ""
		var report rules.Report
		if _, err := active(ctx, tx, r.RequesterID); errors.Is(err, ErrInactive) {
			reason = DeclinedInactive
		} else if err != nil {
			return Listing{}, nil, err
		} else if report, err = c.check(ctx, s, r.RequesterID, l.ID); err != nil {
			return Listing{}, nil, err
		} else if !eligible(report) {
			reason = DeclinedNotEligible
		}
		if reason == "" {
			out = append(out, Reviewed{Request: r, Report: report})
			continue
		}
		if r.State == RequestPicked {
			if err := unpick(ctx, tx, l); err != nil {
				return Listing{}, nil, err
			}
			l.State, l.PickedRequestID = Open, ""
		}
		if _, err := closeRequest(ctx, tx, r.ID, RequestDeclined, reason, c.now); err != nil {
			return Listing{}, nil, err
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeDeclined, s.ID, []string{r.RequesterID}); err != nil {
			return Listing{}, nil, err
		}
		if err := audit.Record(ctx, tx, vein, audit.Event{
			Action: "request.declined", TargetType: "shift", TargetID: s.ID, TargetLabel: s.Date, ScopeUnitID: s.UnitID,
			Before: map[string]string{"requestId": r.ID, "state": string(r.State)},
			After:  map[string]string{"requestId": r.ID, "state": string(RequestDeclined), "reason": reason},
		}); err != nil {
			return Listing{}, nil, err
		}
	}
	return l, out, nil
}

// eligible reports whether report has no failing eligibility result: the
// taker passes AC-22's checks 1 to 3.
func eligible(report rules.Report) bool {
	for _, r := range report.Results {
		if r.Rule == rules.Eligibility && !r.Passed {
			return false
		}
	}
	return true
}

// Pick picks request requestID of listing listingID for the shift's
// holder, holderID, at now (AC-29): the listing moves to PENDING, and the
// picked requester and the approvers it is routed to are told (AC-33,
// AC-34). Requests are rechecked first (Review, AC-53); a request then
// declined returns ErrNotEligible, and one a rule blocks ErrBlocked with
// the report (AC-41). It refuses a vacancy (ErrWrongKind), someone who is
// not the holder (ErrNotHolder), a listing no longer open or a request no
// longer active (ErrAlreadyDecided, AC-52), and a shift whose cutoff has
// passed (ErrCutoffPassed). It records listing.picked.
func Pick(ctx context.Context, tx pgx.Tx, holderID, listingID, requestID string, now time.Time) (Listing, rules.Report, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if l.Kind == KindVacancy {
		return Listing{}, rules.Report{}, ErrWrongKind
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if !strings.EqualFold(s.HolderID, holderID) {
		return Listing{}, rules.Report{}, ErrNotHolder
	}
	to, err := Next(l.Kind, l.State, EventPick)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if r.ListingID != l.ID {
		return Listing{}, rules.Report{}, fmt.Errorf("request %q of listing %q: %w", requestID, listingID, db.ErrNotFound)
	}
	if r.State != RequestActive {
		return Listing{}, rules.Report{}, ErrAlreadyDecided
	}
	if err := beforeCutoff(ctx, tx, s, now); err != nil {
		return Listing{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	_, live, err := recheck(ctx, tx, c, l, s)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	var report *rules.Report
	for _, x := range live {
		if x.Request.ID == r.ID {
			report = &x.Report
		}
	}
	if report == nil {
		return Listing{}, rules.Report{}, ErrNotEligible
	}
	if !report.CanRequest() {
		return Listing{}, *report, ErrBlocked
	}
	if _, err := tx.Exec(ctx, "UPDATE trade_requests SET state = 'picked' WHERE id = $1", r.ID); err != nil {
		return Listing{}, rules.Report{}, fmt.Errorf("pick: %w", err)
	}
	if l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = $2, picked_request_id = $3 WHERE id = $1 RETURNING `+listingColumns,
		l.ID, to, r.ID)); err != nil {
		return Listing{}, rules.Report{}, fmt.Errorf("pick: %w", err)
	}
	approvers, err := Approvers(ctx, tx, c.rules.Tree(), s.UnitID, s.HolderID, r.RequesterID)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	if _, err := notice.About(ctx, tx, notice.KindTradePicked, s.ID, append(approvers, r.RequesterID)); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if err := record(ctx, tx, audit.Person(holderID), "listing.picked", s,
		map[string]string{"listingId": l.ID, "state": string(Open)},
		map[string]string{"listingId": l.ID, "state": string(to), "requestId": r.ID, "takerId": r.RequesterID}); err != nil {
		return Listing{}, rules.Report{}, err
	}
	return l, *report, nil
}

// vein is the actor of what Vein does by itself: declining a request no
// longer eligible (AC-53) and expiring a listing (AC-31).
var vein = audit.Actor{Kind: audit.ActorSystem, Name: "Vein"}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal/trade)" && go vet ./internal/trade && go test ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/trade/request.go \
  src/server/internal/trade/request_test.go
git commit -m "<ticket> feat: request, withdraw and pick"
```

---

### Task 6: Approve, override and reject (AC-15, AC-35 to AC-39, AC-52, AC-55)

The approver's decision (D3, D4, D8, D20).

- **`trade.Approve`** takes the organisation's lock, then the listing's,
  refuses a party (`ErrConflict`, AC-34) and a request that is not the
  picked one, rechecks (AC-36), and then:
  - a Block refuses with `ErrBlocked` (AC-38);
  - an Override needs `Decision.Override` (`ErrOverrideRequired`), the
    Rule Override permission (`ErrOverrideNotAllowed`) and a reason
    (AC-37);
  - a decision at or after the cutoff expires the listing and returns
    `ErrExpired` (AC-55).
  It hands the shift to the taker (`roster.Hand`, which keeps the track
  and minimum rank, AC-15), declines the other requests as taken, keeps
  the decision with its results, tells the parties, and sends an FYI to
  the taker's home approvers when the home differs (AC-35).
- **`trade.Reject`** rejects the picked request with an optional reason;
  the listing returns to open and the other requests stay (AC-39).
- A vacancy's approval is its pick (AC-32).

**Files:**
- Create: `src/server/internal/trade/decide.go`
- Modify: `src/server/internal/roster/store.go`
- Test: `src/server/internal/trade/decide_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/trade/decide_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// approve runs trade.Approve in a committed transaction, even when it is
// refused, as the API does to keep an expiry (AC-55).
func (f fixture) approve(t *testing.T, approver people.Person, listingID, requestID string, d trade.Decision,
	now time.Time) (trade.Listing, rules.Report, error) {
	t.Helper()
	var l trade.Listing
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, report, refused = trade.Approve(ctx, tx, approver.ID, listingID, requestID, d, now)
		return nil
	})
	return l, report, refused
}

// reject runs trade.Reject in a committed transaction.
func (f fixture) reject(t *testing.T, approver people.Person, listingID, requestID, reason string) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Reject(ctx, tx, approver.ID, listingID, requestID, reason, at(1, 4))
		return nil
	})
	return l, refused
}

// decision is a stored decision, as a test reads it.
type decision struct {
	outcome, decidedBy, holder, taker, reason string
	override                                  bool
	results                                   int
}

// decisions returns the decisions about shiftID, oldest first.
func (f fixture) decisions(t *testing.T, shiftID string) []decision {
	t.Helper()
	var out []decision
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT outcome, decided_by::text, coalesce(holder_id::text, ''), taker_id::text, coalesce(reason, ''), override,
			       jsonb_array_length(results)
			FROM trade_decisions WHERE shift_id = $1 ORDER BY decided_at, id`, shiftID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (decision, error) {
			var d decision
			err := row.Scan(&d.outcome, &d.decidedBy, &d.holder, &d.taker, &d.reason, &d.override, &d.results)
			return d, err
		})
		return err
	})
	return out
}

// picked releases holder's shift, has each of takers request it, and has
// the holder pick the first; it returns the listing and the requests.
func (f fixture) picked(t *testing.T, holder people.Person, shiftID string, takers ...people.Person) (trade.Listing, []trade.Request) {
	t.Helper()
	l, err := f.release(t, holder, shiftID, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var requests []trade.Request
	for _, p := range takers {
		r, _, err := f.ask(t, p, l.ID)
		if err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
		requests = append(requests, r)
	}
	if l, _, err = f.pick(t, holder, l.ID, requests[0].ID); err != nil {
		t.Fatal(err)
	}
	return l, requests
}

// holderOf returns the holder of shiftID and whether it was traded.
func (f fixture) holderOf(t *testing.T, shiftID string) (string, bool) {
	t.Helper()
	var s roster.Shift
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		s, err = roster.GetShift(ctx, tx, shiftID)
		return err
	})
	return s.HolderID, s.Traded
}

// AC-36 and AC-35: an approver approves the picked request: the taker
// holds the shift, the other requests are declined, the decision is kept
// with its rule results, and the taker's home approvers get an FYI.
func TestAC36AnApproverApprovesATrade(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	cat, dee := requests[0], requests[1]
	t.Run("AC-34/a party to the trade cannot decide it", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat} {
			if _, _, err := f.approve(t, p, l.ID, cat.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrConflict) {
				t.Errorf("%s approves = %v, want ErrConflict", p.Name, err)
			}
		}
	})
	t.Run("AC-36/only the picked request is approved", func(t *testing.T) {
		if _, _, err := f.approve(t, f.pat, l.ID, dee.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Approve(Dee) = %v, want ErrAlreadyDecided", err)
		}
	})
	var before roster.Shift
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		before, err = roster.GetShift(ctx, tx, shift)
		return err
	})
	got, report, err := f.approve(t, f.pat, l.ID, cat.ID, trade.Decision{}, at(1, 4))
	t.Run("AC-36/Pat approves: Cat holds the shift and the listing is approved", func(t *testing.T) {
		if err != nil || got.State != trade.Approved || report.Outcome() != rules.Pass {
			t.Fatalf("Approve = %+v, %s, %v", got, report.Outcome(), err)
		}
		if holder, traded := f.holderOf(t, shift); holder != f.cat.ID || !traded {
			t.Errorf("shift holder = %s, traded %v; want Cat, traded", holder, traded)
		}
	})
	t.Run("AC-15/the shift keeps its track and minimum rank", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			after, err := roster.GetShift(ctx, tx, shift)
			if err != nil || after.MinRankID != before.MinRankID || after.TrackID != before.TrackID {
				t.Errorf("shift after = %+v, %v; want the minimum rank and track of %+v", after, err, before)
			}
			return nil
		})
	})
	t.Run("AC-36/the other requests are declined, as taken", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedTaken {
				t.Errorf("Dee's request = %+v, %v; want declined, listing_taken", r, err)
			}
			r, err = trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestApproved {
				t.Errorf("Cat's request = %+v, %v; want approved", r, err)
			}
			return nil
		})
	})
	t.Run("AC-36/the decision is kept with its rule results", func(t *testing.T) {
		ds := f.decisions(t, shift)
		if len(ds) != 1 || ds[0].outcome != "approved" || ds[0].decidedBy != f.pat.ID || ds[0].holder != f.ann.ID ||
			ds[0].taker != f.cat.ID || ds[0].override || ds[0].results != len(report.Results) || ds[0].results == 0 {
			t.Errorf("decisions = %+v, want Pat's approval of Ann to Cat with %d results", ds, len(report.Results))
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "listing.approved" {
			t.Errorf("audit = %v, want listing.approved last", acts)
		}
	})
	t.Run("AC-36/the parties are told", func(t *testing.T) {
		if !f.told(t, f.ann, notice.KindTradeApproved, shift) || !f.told(t, f.cat, notice.KindTradeApproved, shift) {
			t.Errorf("Ann and Cat should be told of the approval")
		}
		if !f.told(t, f.dee, notice.KindTradeDeclined, shift) {
			t.Errorf("Dee should be told her request was declined")
		}
	})
	t.Run("AC-35/Cat's home approvers get an FYI, the shift's do not", func(t *testing.T) {
		if !f.told(t, f.sam, notice.KindTradeFYI, shift) {
			t.Errorf("Sam, nearest approver of Cat's Ward 5B, got no FYI")
		}
		if f.told(t, f.pat, notice.KindTradeFYI, shift) {
			t.Errorf("Pat, the shift's approver, got an FYI")
		}
	})
	t.Run("AC-52/a second approval finds the listing decided", func(t *testing.T) {
		if _, _, err := f.approve(t, f.sam, l.ID, cat.ID, trade.Decision{}, at(1, 5)); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Approve = %v, want ErrAlreadyDecided", err)
		}
	})
}

// AC-37 and AC-38: a check failing at Override needs an override, by
// someone with Rule Override, with a reason; one failing at Block cannot be
// approved at all.
func TestAC37AC38OverridesAndBlocks(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9) // 16 hours' duty if Sam takes the morning
	l, requests := f.picked(t, f.ann, shift, f.sam)
	sam := requests[0]
	for _, c := range []struct {
		name string
		d    trade.Decision
		want error
	}{
		{"AC-37/without an override", trade.Decision{}, trade.ErrOverrideRequired},
		{"AC-37/without the Rule Override permission", trade.Decision{Override: true, Reason: "short-staffed"}, trade.ErrOverrideNotAllowed},
		{"AC-37/without a reason", trade.Decision{Override: true, MayOverride: true, Reason: "  "}, trade.ErrReasonRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, report, err := f.approve(t, f.pat, l.ID, sam.ID, c.d, at(1, 4))
			if !errors.Is(err, c.want) || report.Outcome() != rules.NeedOverride {
				t.Errorf("Approve = %s, %v; want 🔶, %v", report.Outcome(), err, c.want)
			}
		})
	}
	t.Run("AC-38/a check failing at Block refuses even an override", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
		_, report, err := f.approve(t, f.pat, l.ID, sam.ID, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, at(1, 4))
		if !errors.Is(err, trade.ErrBlocked) || report.Outcome() != rules.Blocked {
			t.Errorf("Approve = %s, %v; want ⛔, ErrBlocked", report.Outcome(), err)
		}
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	})
	t.Run("AC-37/with all three the override approves, and is kept", func(t *testing.T) {
		got, _, err := f.approve(t, f.pat, l.ID, sam.ID,
			trade.Decision{Override: true, MayOverride: true, Reason: "short-staffed"}, at(1, 4))
		if err != nil || got.State != trade.Approved {
			t.Fatalf("Approve = %+v, %v", got, err)
		}
		ds := f.decisions(t, shift)
		if len(ds) != 1 || !ds[0].override || ds[0].reason != "short-staffed" {
			t.Errorf("decisions = %+v, want an override with its reason", ds)
		}
	})
}

// AC-39: an approver rejects the picked request: the listing is open
// again, the other requests stay, and the rejected person cannot ask again.
func TestAC39AnApproverRejectsATrade(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	cat, dee := requests[0], requests[1]
	got, err := f.reject(t, f.pat, l.ID, cat.ID, "Cat is needed in 5B")
	t.Run("AC-39/the listing is open again and Dee's request stays", func(t *testing.T) {
		if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
			t.Fatalf("Reject = %+v, %v", got, err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestRejected || r.Reason != "Cat is needed in 5B" {
				t.Errorf("Cat's request = %+v, %v; want rejected with the reason", r, err)
			}
			r, err = trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.State != trade.RequestActive {
				t.Errorf("Dee's request = %+v, %v; want active", r, err)
			}
			return nil
		})
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %s, want Ann still", holder)
		}
	})
	t.Run("AC-39/Cat and Ann are told, and the decision is kept", func(t *testing.T) {
		if !f.told(t, f.cat, notice.KindTradeRejected, shift) || !f.told(t, f.ann, notice.KindTradeRejected, shift) {
			t.Errorf("Cat and Ann should be told")
		}
		if ds := f.decisions(t, shift); len(ds) != 1 || ds[0].outcome != "rejected" || ds[0].reason != "Cat is needed in 5B" {
			t.Errorf("decisions = %+v", ds)
		}
	})
	t.Run("AC-39/Cat cannot request the listing again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); !errors.Is(err, trade.ErrRejectedBefore) {
			t.Errorf("ask = %v, want ErrRejectedBefore", err)
		}
	})
	t.Run("AC-39/an open listing has nothing to reject", func(t *testing.T) {
		if _, err := f.reject(t, f.pat, l.ID, dee.ID, ""); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Reject = %v, want ErrAlreadyDecided", err)
		}
	})
}

// AC-55: a decision after the cutoff expires the listing instead.
func TestAC55ADecisionAfterTheCutoffExpiresTheListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	// The cutoff is 24 hours: 07:00 on the 9th.
	if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(9, 7)); !errors.Is(err, trade.ErrExpired) {
		t.Fatalf("Approve = %v, want ErrExpired", err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.Get(ctx, tx, l.ID)
		if err != nil || got.State != trade.Expired {
			t.Errorf("AC-55: listing = %+v, %v; want expired", got, err)
		}
		for _, r := range requests {
			r, err := trade.GetRequest(ctx, tx, r.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedExpired {
				t.Errorf("AC-55: request = %+v, %v; want declined, listing_expired", r, err)
			}
		}
		return nil
	})
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("AC-55: holder = %s, want Ann still", holder)
	}
	if !f.told(t, f.ann, notice.KindTradeExpired, shift) {
		t.Errorf("AC-55: Ann was not told the listing expired")
	}
}

// AC-52: of two approvers approving at once, the first wins and the
// second finds the trade decided.
func TestAC52TwoApproversAtOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.sam.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the second approval = %v, want ErrAlreadyDecided", err)
	}
	if ds := f.decisions(t, shift); len(ds) != 1 || ds[0].decidedBy != f.pat.ID {
		t.Errorf("AC-52: decisions = %+v, want Pat's only", ds)
	}
}

// AC-32: a request of an open vacancy is approved straight away: there is
// no holder to pick.
func TestAC32AVacancyRequestIsApproved(t *testing.T) {
	f := newFixture(t)
	vacant := f.shift(t, f.ward, f.ann, f.morning, 20)
	var listing string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacant); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text",
			vacant, f.pat.ID).Scan(&listing)
	})
	cat, _, err := f.ask(t, f.cat, listing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.reject(t, f.pat, listing, cat.ID, ""); !errors.Is(err, trade.ErrWrongKind) {
		t.Errorf("AC-32: Reject = %v, want ErrWrongKind", err)
	}
	got, _, err := f.approve(t, f.pat, listing, cat.ID, trade.Decision{}, at(1, 4))
	if err != nil || got.State != trade.Approved {
		t.Fatalf("AC-32: Approve = %+v, %v", got, err)
	}
	if holder, _ := f.holderOf(t, vacant); holder != f.cat.ID {
		t.Errorf("AC-32: holder = %s, want Cat", holder)
	}
	if ds := f.decisions(t, vacant); len(ds) != 1 || ds[0].holder != "" || ds[0].taker != f.cat.ID {
		t.Errorf("AC-32: decisions = %+v, want one with no holder", ds)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.Decision`.

- [ ] **Step 3: Hand a shift over**

Change `src/server/internal/roster/store.go`:

```diff
diff --git a/src/server/internal/roster/store.go b/src/server/internal/roster/store.go
index 651840b..49251f2 100644
--- a/src/server/internal/roster/store.go
+++ b/src/server/internal/roster/store.go
@@ -348,6 +348,36 @@ func Change(ctx context.Context, tx pgx.Tx, id string, s NewShift) (Shift, error
 	return out, nil
 }
 
+// Hand gives shift id to person holderID, as an approved trade or a
+// reassignment does (AC-36, AC-40), and returns the shift as it now is: it
+// counts as traded from at, and keeps its rostered holder, so that a new
+// import recognises it and never changes it (AC-16). Its minimum rank does
+// not change (AC-15). The caller checks the trade first, under the
+// organisation's lock (httpapi's lockTree), as for Add. A shift or person
+// that is not the organisation's returns an error wrapping db.ErrNotFound.
+// It writes in a savepoint, so a refusal leaves tx usable.
+func Hand(ctx context.Context, tx pgx.Tx, id, holderID string, at time.Time) (Shift, error) {
+	for _, ref := range []string{id, holderID} {
+		if err := db.CheckID(ref); err != nil {
+			return Shift{}, fmt.Errorf("hand shift: %w", err)
+		}
+	}
+	var out Shift
+	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
+		var err error
+		out, err = scanShift(sp.QueryRow(ctx, `
+			UPDATE shifts SET holder_id = $2, traded_at = $3 WHERE id = $1 RETURNING `+shiftColumns, id, holderID, at))
+		if errors.Is(err, pgx.ErrNoRows) {
+			return fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
+		}
+		return writeError(err)
+	})
+	if err != nil {
+		return Shift{}, fmt.Errorf("hand shift: %w", err)
+	}
+	return out, nil
+}
+
 // overlapWithin returns an error wrapping ErrOverlap if two of shifts of
 // one holder share a moment. Sorted by holder, then start, a shift overlaps
 // an earlier one of its holder exactly when it starts before the latest end
```

- [ ] **Step 4: Write approve and reject**

Create `src/server/internal/trade/decide.go`:

```go
package trade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Errors of decisions.
var (
	// ErrConflict reports an approver who holds the shift or made the
	// request: they cannot decide it (AC-34).
	ErrConflict = errors.New("the approver is a party to the trade")
	// ErrExpired reports a decision after the cutoff: the listing expired
	// instead (AC-55).
	ErrExpired = errors.New("the listing has expired")
	// ErrOverrideRequired reports an approval a check fails at Override
	// without an override: only "Approve with override" is open (AC-37).
	ErrOverrideRequired = errors.New("the trade needs an override")
	// ErrOverrideNotAllowed reports an override by someone without the
	// Rule Override permission at the shift's unit (AC-37, AC-40).
	ErrOverrideNotAllowed = errors.New("an override needs the Rule Override permission")
)

// Decision is what an approver adds to an approval (AC-37) or a
// reassignment (AC-40).
type Decision struct {
	// Override approves despite failing checks; it needs the Rule
	// Override permission and a reason.
	Override bool
	// MayOverride says the approver holds the Rule Override permission at
	// the shift's unit, which the caller checks.
	MayOverride bool
	// Reason is why: required with an override and for a reassignment.
	Reason string
}

// resultJSON is one rule result as a decision stores it (AC-36).
type resultJSON struct {
	Rule     rules.Rule     `json:"rule"`
	Side     rules.Side     `json:"side"`
	Severity rules.Severity `json:"severity"`
	Passed   bool           `json:"passed"`
	Measure  rules.Measure  `json:"measure,omitempty"`
	Limit    string         `json:"limit,omitempty"`
	Actual   string         `json:"actual,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	UnitID   string         `json:"unitId,omitempty"`
}

// resultsJSON returns report's results as a JSON array.
func resultsJSON(report rules.Report) []byte {
	out := make([]resultJSON, 0, len(report.Results))
	for _, r := range report.Results {
		out = append(out, resultJSON(r))
	}
	// The error is ignored because these fields always marshal.
	b, _ := json.Marshal(out)
	return b
}

// decided is a decision to write.
type decided struct {
	shift            roster.Shift
	listingID        string
	requestID        string
	outcome          string
	by, holder, take string
	reason           string
	override         bool
	report           rules.Report
}

// writeDecision stores d.
func writeDecision(ctx context.Context, tx pgx.Tx, d decided) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, reason,
		                             override, results)
		VALUES ($1, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, NULLIF($6, '')::uuid, $7, NULLIF($8, ''), $9, $10)`,
		d.shift.ID, d.listingID, d.requestID, d.outcome, d.by, d.holder, d.take, d.reason, d.override, resultsJSON(d.report))
	if err != nil {
		return fmt.Errorf("write decision: %w", err)
	}
	return nil
}

// decidable returns listing listingID locked, its shift, and request
// requestID, which an approver, approverID, may decide on event e: the
// picked request of a pending release, or an active request of an open
// vacancy. It refuses a request that is not the one to decide, or no
// longer live, and a listing no longer in a state to decide
// (ErrAlreadyDecided, AC-52), and an approver who is a party (ErrConflict,
// AC-34). Past the cutoff, it expires the listing and returns ErrExpired
// (AC-55): the caller commits tx to keep the expiry.
func decidable(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID string, e Event, now time.Time) (Listing,
	roster.Shift, Request, error) {
	l, err := lock(ctx, tx, listingID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	if _, err := Next(l.Kind, l.State, e); err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	r, err := GetRequest(ctx, tx, requestID)
	if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	if r.ListingID != l.ID {
		return Listing{}, roster.Shift{}, Request{}, fmt.Errorf("request %q of listing %q: %w", requestID, listingID, db.ErrNotFound)
	}
	if (l.Kind == KindRelease && r.ID != l.PickedRequestID) || (l.Kind == KindVacancy && r.State != RequestActive) {
		return Listing{}, roster.Shift{}, Request{}, ErrAlreadyDecided
	}
	if strings.EqualFold(approverID, s.HolderID) || strings.EqualFold(approverID, r.RequesterID) {
		return Listing{}, roster.Shift{}, Request{}, ErrConflict
	}
	if err := beforeCutoff(ctx, tx, s, now); errors.Is(err, ErrCutoffPassed) {
		if _, err := closeListing(ctx, tx, vein, l, s, EventExpire, DeclinedExpired, now); err != nil {
			return Listing{}, roster.Shift{}, Request{}, err
		}
		return Listing{}, roster.Shift{}, Request{}, ErrExpired
	} else if err != nil {
		return Listing{}, roster.Shift{}, Request{}, err
	}
	return l, s, r, nil
}

// Approve approves request requestID of listing listingID for approver
// approverID at now (AC-36): the picked request of a pending release, or a
// request of an open vacancy, whose pick is the approval (AC-32). Every
// check runs again on the taker's schedule as it is now (AC-53); a request
// no longer eligible is declined (ErrNotEligible). A Block failure refuses
// the approval with ErrBlocked and the report (AC-38); an Override failure
// needs d.Override, with d.MayOverride and a reason (ErrOverrideRequired,
// ErrOverrideNotAllowed, ErrReasonRequired; AC-37). Approved, the taker
// holds the shift, the listing is APPROVED, the other live requests are
// declined, and the decision is stored with the rule results. The holder,
// the taker and the declined requesters are told, and, when the taker's
// home unit is not the shift's, that unit's approvers get an FYI they
// cannot act on (AC-35). It refuses as decidable does, and takes the
// organisation's lock first, as every change of a shift's holder does, so
// that no other approval or roster edit changes the taker's schedule
// between the check and the change. It records listing.approved, with the
// holder before and after, and any override and its reason (AC-50).
func Approve(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID string, d Decision, now time.Time) (Listing,
	rules.Report, error) {
	if err := org.LockOrg(ctx, tx); err != nil {
		return Listing{}, rules.Report{}, err
	}
	l, s, r, err := decidable(ctx, tx, approverID, listingID, requestID, EventApprove, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	_, live, err := recheck(ctx, tx, c, l, s)
	if err != nil {
		return Listing{}, rules.Report{}, err
	}
	var report *rules.Report
	for _, x := range live {
		if x.Request.ID == r.ID {
			report = &x.Report
		}
	}
	if report == nil {
		return Listing{}, rules.Report{}, ErrNotEligible
	}
	override, reason, err := overriding(*report, d)
	if err != nil {
		return Listing{}, *report, err
	}
	if _, err := roster.Hand(ctx, tx, s.ID, r.RequesterID, now); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if _, err := closeRequest(ctx, tx, r.ID, RequestApproved, "", now); err != nil {
		return Listing{}, rules.Report{}, err
	}
	before := map[string]string{"listingId": l.ID, "state": string(l.State), "holderId": s.HolderID}
	var declined []string
	for _, x := range live {
		if x.Request.ID == r.ID {
			continue
		}
		if _, err := closeRequest(ctx, tx, x.Request.ID, RequestDeclined, DeclinedTaken, now); err != nil {
			return Listing{}, rules.Report{}, err
		}
		declined = append(declined, x.Request.RequesterID)
	}
	if l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = 'approved', picked_request_id = $2, closed_at = $3 WHERE id = $1
		RETURNING `+listingColumns, l.ID, r.ID, now)); err != nil {
		return Listing{}, rules.Report{}, fmt.Errorf("approve: %w", err)
	}
	if err := writeDecision(ctx, tx, decided{shift: s, listingID: l.ID, requestID: r.ID, outcome: "approved", by: approverID,
		holder: s.HolderID, take: r.RequesterID, reason: reason, override: override, report: *report}); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeApproved, s.ID, nonEmpty([]string{s.HolderID, r.RequesterID})); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeDeclined, s.ID, declined); err != nil {
		return Listing{}, rules.Report{}, err
	}
	if err := tellHomeApprovers(ctx, tx, c.rules.Tree(), s, r.RequesterID); err != nil {
		return Listing{}, rules.Report{}, err
	}
	after := map[string]string{"listingId": l.ID, "state": string(Approved), "holderId": r.RequesterID, "requestId": r.ID,
		"override": strconv.FormatBool(override)}
	if reason != "" {
		after["reason"] = reason
	}
	if err := record(ctx, tx, audit.Person(approverID), "listing.approved", s, before, after); err != nil {
		return Listing{}, rules.Report{}, err
	}
	return l, *report, nil
}

// overriding returns whether an approval of a trade with report, as d
// asks, overrides its checks, and the reason: a Block failure is
// ErrBlocked; an Override failure needs d.Override (ErrOverrideRequired),
// d.MayOverride (ErrOverrideNotAllowed) and a reason (ErrReasonRequired).
// Without an Override failure there is nothing to override, and a reason
// given is kept.
func overriding(report rules.Report, d Decision) (bool, string, error) {
	reason, err := cleanReason(d.Reason)
	if err != nil {
		return false, "", err
	}
	switch report.Outcome() {
	case rules.Blocked:
		return false, "", ErrBlocked
	case rules.NeedOverride:
		switch {
		case !d.Override:
			return false, "", ErrOverrideRequired
		case !d.MayOverride:
			return false, "", ErrOverrideNotAllowed
		case reason == "":
			return false, "", ErrReasonRequired
		}
		return true, reason, nil
	}
	return false, reason, nil
}

// tellHomeApprovers tells the approvers of taker takerID's home unit that
// they took shift s, when that unit is not the shift's (AC-35): an FYI,
// which they cannot act on.
func tellHomeApprovers(ctx context.Context, tx pgx.Tx, tree *org.Tree, s roster.Shift, takerID string) error {
	taker, err := people.Get(ctx, tx, takerID)
	if err != nil {
		return err
	}
	if strings.EqualFold(taker.HomeUnitID, s.UnitID) {
		return nil
	}
	approvers, err := Approvers(ctx, tx, tree, taker.HomeUnitID, takerID)
	if err != nil {
		return err
	}
	_, err = notice.About(ctx, tx, notice.KindTradeFYI, s.ID, approvers)
	return err
}

// Reject rejects the picked request requestID of pending listing
// listingID for approver approverID at now, with an optional reason
// (AC-39): the listing returns to OPEN, the other requests stay active,
// and the rejected person cannot request the listing again. The taker and
// the holder are told. It refuses a vacancy (ErrWrongKind), and as
// decidable does. It records listing.rejected and stores the decision.
func Reject(ctx context.Context, tx pgx.Tx, approverID, listingID, requestID, reason string, now time.Time) (Listing, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Listing{}, err
	}
	l, s, r, err := decidable(ctx, tx, approverID, listingID, requestID, EventReject, now)
	if err != nil {
		return Listing{}, err
	}
	if _, err := closeRequest(ctx, tx, r.ID, RequestRejected, reason, now); err != nil {
		return Listing{}, err
	}
	if l, err = scanListing(tx.QueryRow(ctx, `
		UPDATE listings SET state = 'open', picked_request_id = NULL WHERE id = $1 RETURNING `+listingColumns, l.ID)); err != nil {
		return Listing{}, fmt.Errorf("reject: %w", err)
	}
	if err := writeDecision(ctx, tx, decided{shift: s, listingID: l.ID, requestID: r.ID, outcome: "rejected", by: approverID,
		holder: s.HolderID, take: r.RequesterID, reason: reason}); err != nil {
		return Listing{}, err
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeRejected, s.ID, nonEmpty([]string{r.RequesterID, s.HolderID})); err != nil {
		return Listing{}, err
	}
	after := map[string]string{"listingId": l.ID, "state": string(Open), "requestId": r.ID}
	if reason != "" {
		after["reason"] = reason
	}
	if err := record(ctx, tx, audit.Person(approverID), "listing.rejected", s,
		map[string]string{"listingId": l.ID, "state": string(Pending)}, after); err != nil {
		return Listing{}, err
	}
	return l, nil
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/roster ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/roster/store.go \
  src/server/internal/trade/decide.go \
  src/server/internal/trade/decide_test.go
git commit -m "<ticket> feat: approve, override and reject"
```

---

### Task 7: Post vacancies and reassign in an emergency (AC-32, AC-40)

The approver's two other powers (D12, D13).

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

**Files:**
- Create: `src/server/internal/trade/reassign.go`, `src/server/internal/trade/vacancy.go`
- Modify: `src/server/internal/roster/store.go`
- Test: `src/server/internal/trade/reassign_test.go`, `src/server/internal/trade/vacancy_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/trade/reassign_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// urgent is noon on the 9th: inside the 24-hour cutoff of a shift at
// 07:00 on the 10th.
var urgent = at(9, 12)

// reassign runs trade.Reassign in a committed transaction.
func (f fixture) reassign(t *testing.T, approver people.Person, shiftID string, taker people.Person, d trade.Decision,
	now time.Time) (roster.Shift, rules.Report, error) {
	t.Helper()
	var s roster.Shift
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, report, refused = trade.Reassign(ctx, tx, approver.ID, shiftID, taker.ID, d, now)
		return nil
	})
	return s, report, refused
}

// candidates returns the names of trade.Candidates for shiftID.
func (f fixture) candidates(t *testing.T, shiftID string, now time.Time) ([]string, error) {
	t.Helper()
	var names []string
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var cs []trade.Candidate
		cs, refused = trade.Candidates(ctx, tx, shiftID, now)
		for _, c := range cs {
			names = append(names, c.Person.Name)
		}
		return nil
	})
	return names, refused
}

// AC-40: inside the cutoff an approver reassigns a shift directly, choosing
// from people shown with their rule results, with a reason; everyone
// concerned is told.
func TestAC40AnApproverReassignsAShift(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-40/before the cutoff the shift is traded, not reassigned", func(t *testing.T) {
		if _, err := f.candidates(t, shift, at(1, 0)); !errors.Is(err, trade.ErrNotUrgent) {
			t.Errorf("Candidates = %v, want ErrNotUrgent", err)
		}
	})
	t.Run("AC-40/candidates are the track's people within reach, but the holder", func(t *testing.T) {
		got, err := f.candidates(t, shift, urgent)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]bool{"Cat": true, "Dee": true, "Oli": true, "Pat": true, "Sam": true}
		if len(got) != len(want) {
			t.Errorf("Candidates = %v, want %v", got, want)
		}
		for _, n := range got {
			if !want[n] {
				t.Errorf("Candidates has %s; Ann holds the shift and Eve is beyond Medicine's boundary", n)
			}
		}
	})
	t.Run("AC-40/a reason is required", func(t *testing.T) {
		if _, _, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: " "}, urgent); !errors.Is(err, trade.ErrReasonRequired) {
			t.Errorf("Reassign = %v, want ErrReasonRequired", err)
		}
	})
	t.Run("AC-34/the approver cannot reassign to themselves", func(t *testing.T) {
		if _, _, err := f.reassign(t, f.pat, shift, f.pat, trade.Decision{Reason: "x"}, urgent); !errors.Is(err, trade.ErrConflict) {
			t.Errorf("Reassign = %v, want ErrConflict", err)
		}
	})
	t.Run("AC-40/Pat reassigns Ann's shift to Cat", func(t *testing.T) {
		s, report, err := f.reassign(t, f.pat, shift, f.cat, trade.Decision{Reason: "Ann is sick"}, urgent)
		if err != nil || s.HolderID != f.cat.ID || !s.Traded || report.Outcome() != rules.Pass {
			t.Fatalf("Reassign = %+v, %s, %v", s, report.Outcome(), err)
		}
		for _, r := range report.Results {
			if r.Rule == rules.Cutoff || r.Rule == rules.TradeQuota {
				t.Errorf("result %s: a reassignment is past the cutoff and not a trade", r.Rule)
			}
		}
		ds := f.decisions(t, shift)
		if len(ds) != 1 || ds[0].outcome != "reassigned" || ds[0].holder != f.ann.ID || ds[0].taker != f.cat.ID ||
			ds[0].reason != "Ann is sick" {
			t.Errorf("decisions = %+v", ds)
		}
	})
	t.Run("AC-40/the listing expired first", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Expired {
				t.Errorf("listing = %+v, %v; want expired", got, err)
			}
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.Reason != trade.DeclinedExpired {
				t.Errorf("request = %+v, %v; want declined, listing_expired", r, err)
			}
			return nil
		})
	})
	t.Run("AC-40/the old and new holders and both home units' approvers are told", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat, f.sam} {
			if !f.told(t, p, notice.KindShiftReassigned, shift) {
				t.Errorf("%s was not told", p.Name)
			}
		}
		if f.told(t, f.pat, notice.KindShiftReassigned, shift) {
			t.Errorf("Pat, who reassigned it, was told")
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "shift.reassigned" {
			t.Errorf("audit = %v, want shift.reassigned last", acts)
		}
	})
}

// AC-40: any failing check, Block too, needs the Rule Override permission;
// an overlap cannot be overridden.
func TestAC40FailingChecksNeedAnOverride(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9)    // Sam would work 16 hours
	f.shift(t, f.surgery, f.dee, f.morning, 10) // Dee is already working
	t.Run("AC-40/an overlap is refused, even with an override", func(t *testing.T) {
		_, _, err := f.reassign(t, f.pat, shift, f.dee, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, urgent)
		if !errors.Is(err, trade.ErrBlocked) {
			t.Errorf("Reassign = %v, want ErrBlocked", err)
		}
	})
	for _, c := range []struct {
		name string
		d    trade.Decision
		want error
	}{
		{"AC-40/an Override failure without an override", trade.Decision{Reason: "x"}, trade.ErrOverrideRequired},
		{"AC-40/an override without the permission", trade.Decision{Override: true, Reason: "x"}, trade.ErrOverrideNotAllowed},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.reassign(t, f.pat, shift, f.sam, c.d, urgent); !errors.Is(err, c.want) {
				t.Errorf("Reassign = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-40/a Block failure passes with the Rule Override permission", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
		s, report, err := f.reassign(t, f.pat, shift, f.sam, trade.Decision{Override: true, MayOverride: true, Reason: "no one else"}, urgent)
		if err != nil || s.HolderID != f.sam.ID || report.Outcome() != rules.Blocked {
			t.Fatalf("Reassign = %+v, %s, %v", s, report.Outcome(), err)
		}
		if ds := f.decisions(t, shift); len(ds) != 1 || !ds[0].override {
			t.Errorf("decisions = %+v, want an override", ds)
		}
	})
}
```

Create `src/server/internal/trade/vacancy_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// post runs trade.PostVacancy in a committed transaction.
func (f fixture) post(t *testing.T, poster people.Person, v trade.Vacancy, now time.Time) (trade.Listing, roster.Shift, error) {
	t.Helper()
	var l trade.Listing
	var s roster.Shift
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, s, refused = trade.PostVacancy(ctx, tx, poster.ID, v, now)
		return nil
	})
	return l, s, refused
}

// AC-32: an approver posts an unassigned shift, with unit, date, type and
// minimum rank, which defaults to the track's lowest; it is listed OPEN.
func TestAC32AnApproverPostsAVacancy(t *testing.T) {
	f := newFixture(t)
	f.shift(t, f.ward, f.ann, f.morning, 10) // Ward 5A's November roster is published
	t.Run("AC-32/the vacancy is listed open, at the lowest rank", func(t *testing.T) {
		l, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if l.Kind != trade.KindVacancy || l.State != trade.Open || l.ListedBy != f.pat.ID || l.ShiftID != s.ID {
			t.Errorf("listing = %+v", l)
		}
		if s.HolderID != "" || s.TrackID != f.nursing.ID || s.MinRankID != f.nursing.Ranks[0].ID || !s.StartsAt.Equal(at(20, 7)) {
			t.Errorf("shift = %+v, want an RN vacancy at 07:00 on the 20th", s)
		}
		if acts := f.actions(t, s.ID); len(acts) != 1 || acts[0] != "vacancy.posted" {
			t.Errorf("audit = %v, want vacancy.posted", acts)
		}
	})
	t.Run("AC-32/a minimum rank may be chosen", func(t *testing.T) {
		_, s, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-21", TypeID: f.morning.ID,
			MinRankID: f.nursing.Ranks[1].ID}, at(1, 0))
		if err != nil || s.MinRankID != f.nursing.Ranks[1].ID {
			t.Errorf("PostVacancy = %+v, %v; want Senior RN", s, err)
		}
	})
	for _, c := range []struct {
		name string
		v    trade.Vacancy
		now  time.Time
		want error
	}{
		{"AC-32/a unit with no published roster", trade.Vacancy{UnitID: f.ward5b.ID, Date: "2026-11-20", TypeID: f.morning.ID},
			at(1, 0), trade.ErrNotPublished},
		{"AC-32/a shift inside the cutoff", trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-02", TypeID: f.morning.ID},
			at(1, 8), trade.ErrCutoffPassed},
		{"AC-32/a bad date", trade.Vacancy{UnitID: f.ward.ID, Date: "20 Nov", TypeID: f.morning.ID}, at(1, 0), roster.ErrInvalidDate},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.post(t, f.pat, c.v, c.now); !errors.Is(err, c.want) {
				t.Errorf("PostVacancy = %v, want %v", err, c.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.Vacancy`.

- [ ] **Step 3: Add a vacancy to a roster**

Change `src/server/internal/roster/store.go`:

```diff
diff --git a/src/server/internal/roster/store.go b/src/server/internal/roster/store.go
index 49251f2..ef2572a 100644
--- a/src/server/internal/roster/store.go
+++ b/src/server/internal/roster/store.go
@@ -378,6 +378,37 @@ func Hand(ctx context.Context, tx pgx.Tx, id, holderID string, at time.Time) (Sh
 	return out, nil
 }
 
+// AddVacancy adds s to roster r with no holder: a vacancy an approver
+// posts (AC-32), which a trade fills. s.HolderID must be empty. It writes
+// in a savepoint, so a refusal leaves tx usable.
+func AddVacancy(ctx context.Context, tx pgx.Tx, r Roster, s NewShift) (Shift, error) {
+	if s.HolderID != "" {
+		return Shift{}, errors.New("add vacancy: a vacancy has no holder")
+	}
+	for _, id := range []string{s.TypeID, s.TrackID, s.MinRankID} {
+		if err := db.CheckID(id); err != nil {
+			return Shift{}, fmt.Errorf("add vacancy: %w", err)
+		}
+	}
+	if _, err := r.Month.Day(s.Date); err != nil {
+		return Shift{}, fmt.Errorf("add vacancy: %w", err)
+	}
+	var out Shift
+	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
+		var err error
+		out, err = scanShift(sp.QueryRow(ctx, `
+			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at)
+			VALUES ($1, $2, $3::date, $4::date, $5, $6, $7, $8, $9)
+			RETURNING `+shiftColumns,
+			r.ID, r.UnitID, r.Month.First(), s.Date, s.TypeID, s.TrackID, s.MinRankID, s.StartsAt, s.EndsAt))
+		return writeError(err)
+	})
+	if err != nil {
+		return Shift{}, fmt.Errorf("add vacancy: %w", err)
+	}
+	return out, nil
+}
+
 // overlapWithin returns an error wrapping ErrOverlap if two of shifts of
 // one holder share a moment. Sorted by holder, then start, a shift overlaps
 // an earlier one of its holder exactly when it starts before the latest end
```

- [ ] **Step 4: Write vacancies and reassignment**

Create `src/server/internal/trade/reassign.go`:

```go
package trade

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Errors of emergency reassignment.
var (
	// ErrNotUrgent reports a reassignment of a shift whose cutoff has not
	// been reached: until then it is traded (AC-40).
	ErrNotUrgent = errors.New("the shift is not inside the trade cutoff yet")
	// ErrStarted reports a reassignment of a shift that has started.
	ErrStarted = errors.New("the shift has started")
)

// Candidate is a person an approver may reassign a shift to, with their
// rule results (AC-40).
type Candidate struct {
	Person people.Person
	Report rules.Report
}

// urgentShift returns shift shiftID, of a published roster, if at now it
// is inside its trade cutoff and has not started (AC-40).
func urgentShift(ctx context.Context, tx pgx.Tx, shiftID string, now time.Time) (roster.Shift, error) {
	s, err := publishedShift(ctx, tx, shiftID)
	if err != nil {
		return roster.Shift{}, err
	}
	if !now.Before(s.StartsAt) {
		return roster.Shift{}, ErrStarted
	}
	if err := beforeCutoff(ctx, tx, s, now); err == nil {
		return roster.Shift{}, ErrNotUrgent
	} else if !errors.Is(err, ErrCutoffPassed) {
		return roster.Shift{}, err
	}
	return s, nil
}

// reassignCheck runs the rules for takerID taking shift s by reassignment:
// every check but the cutoff, which a reassignment is past by definition,
// and the trade quota, which reassignments do not count in (decision D7).
func reassignCheck(ctx context.Context, c *checker, s roster.Shift, takerID string) (rules.Report, error) {
	report, err := c.check(ctx, s, takerID, "")
	if err != nil {
		return rules.Report{}, err
	}
	report.Results = slices.DeleteFunc(report.Results, func(r rules.Result) bool {
		return r.Rule == rules.Cutoff || r.Rule == rules.TradeQuota
	})
	return report, nil
}

// withinReach reports whether report's taker has a membership the shift is
// inside the boundary of and not above (AC-22 checks 1 and 2): a person an
// approver may reassign to, whose other failures an override may pass.
func withinReach(report rules.Report) bool {
	failing := map[string]bool{} // membership unit → fails check 1 or 2
	for _, r := range report.Results {
		if r.Rule != rules.Eligibility {
			continue
		}
		if r.Passed {
			return true
		}
		reach := r.Detail == string(eligibility.CheckBoundary) || r.Detail == string(eligibility.CheckLevel)
		failing[r.UnitID] = failing[r.UnitID] || reach
	}
	for _, out := range failing {
		if !out {
			return true
		}
	}
	return false
}

// overlaps reports whether report fails the overlap check: no override
// puts a person on two shifts at once.
func overlaps(report rules.Report) bool {
	return slices.ContainsFunc(report.Results, func(r rules.Result) bool { return r.Rule == rules.Overlap && !r.Passed })
}

// outcomeOrder ranks outcomes from the best, for sorting candidates.
var outcomeOrder = map[rules.Outcome]int{rules.Pass: 0, rules.Warned: 1, rules.NeedOverride: 2, rules.Blocked: 3}

// Candidates returns the people an approver may reassign shift shiftID to
// at now, each with their rule results (AC-40): every active person of
// the shift's track but its holder whose membership reaches the shift
// (withinReach), best outcome first, then by name. It refuses a shift
// whose cutoff has not been reached (ErrNotUrgent) or that has started
// (ErrStarted).
func Candidates(ctx context.Context, tx pgx.Tx, shiftID string, now time.Time) ([]Candidate, error) {
	s, err := urgentShift(ctx, tx, shiftID, now)
	if err != nil {
		return nil, err
	}
	persons, err := people.List(ctx, tx)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, p := range persons {
		if !p.Active || !strings.EqualFold(p.TrackID, s.TrackID) || strings.EqualFold(p.ID, s.HolderID) {
			continue
		}
		report, err := reassignCheck(ctx, c, s, p.ID)
		if err != nil {
			return nil, err
		}
		if withinReach(report) {
			out = append(out, Candidate{Person: p, Report: report})
		}
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if d := outcomeOrder[a.Report.Outcome()] - outcomeOrder[b.Report.Outcome()]; d != 0 {
			return d
		}
		return strings.Compare(a.Person.Name, b.Person.Name)
	})
	return out, nil
}

// Reassign gives shift shiftID, inside its cutoff, to takerID for
// approver approverID at now (AC-40), with d's reason, which is required
// (ErrReasonRequired). Any check failing at Block or Override, which the
// cutoff and the trade quota are not here, needs d.Override
// (ErrOverrideRequired) and d.MayOverride (ErrOverrideNotAllowed), except
// an overlap, which nothing overrides (ErrBlocked). It refuses a shift
// before its cutoff (ErrNotUrgent) or started (ErrStarted), an approver who
// holds the shift or is the taker (ErrConflict), an inactive taker
// (ErrInactive), and one the shift is out of reach of (ErrNotEligible). An
// active listing of the shift expires first. The shift is handed over and
// the decision stored; the old holder, the new one and the approvers of
// both home units are told, and shift.reassigned is recorded. It takes the
// organisation's lock first, as Approve does.
func Reassign(ctx context.Context, tx pgx.Tx, approverID, shiftID, takerID string, d Decision, now time.Time) (roster.Shift,
	rules.Report, error) {
	if err := org.LockOrg(ctx, tx); err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	s, err := urgentShift(ctx, tx, shiftID, now)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if strings.EqualFold(approverID, s.HolderID) || strings.EqualFold(approverID, takerID) {
		return roster.Shift{}, rules.Report{}, ErrConflict
	}
	taker, err := active(ctx, tx, takerID)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	report, err := reassignCheck(ctx, c, s, taker.ID)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if !withinReach(report) {
		return roster.Shift{}, report, ErrNotEligible
	}
	if overlaps(report) {
		return roster.Shift{}, report, ErrBlocked
	}
	reason, err := cleanReason(d.Reason)
	if err != nil {
		return roster.Shift{}, report, err
	}
	if reason == "" {
		return roster.Shift{}, report, ErrReasonRequired
	}
	override := false
	if o := report.Outcome(); o == rules.Blocked || o == rules.NeedOverride {
		switch {
		case !d.Override:
			return roster.Shift{}, report, ErrOverrideRequired
		case !d.MayOverride:
			return roster.Shift{}, report, ErrOverrideNotAllowed
		}
		override = true
	}
	if l, ok, err := ActiveFor(ctx, tx, s.ID); err != nil {
		return roster.Shift{}, rules.Report{}, err
	} else if ok {
		if l, err = lock(ctx, tx, l.ID); err != nil {
			return roster.Shift{}, rules.Report{}, err
		}
		if _, err := closeListing(ctx, tx, vein, l, s, EventExpire, DeclinedExpired, now); err != nil {
			return roster.Shift{}, rules.Report{}, err
		}
	}
	after, err := roster.Hand(ctx, tx, s.ID, taker.ID, now)
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	if err := writeDecision(ctx, tx, decided{shift: s, outcome: "reassigned", by: approverID, holder: s.HolderID,
		take: taker.ID, reason: reason, override: override, report: report}); err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	told := nonEmpty([]string{s.HolderID, taker.ID})
	homes := []string{taker.HomeUnitID}
	if s.HolderID != "" {
		old, err := people.Get(ctx, tx, s.HolderID)
		if err != nil {
			return roster.Shift{}, rules.Report{}, err
		}
		homes = append(homes, old.HomeUnitID)
	}
	for _, home := range homes {
		approvers, err := Approvers(ctx, tx, c.rules.Tree(), home, s.HolderID, taker.ID)
		if err != nil {
			return roster.Shift{}, rules.Report{}, err
		}
		told = append(told, approvers...)
	}
	if _, err := notice.About(ctx, tx, notice.KindShiftReassigned, s.ID, without(unique(told), approverID)); err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	err = record(ctx, tx, audit.Person(approverID), "shift.reassigned", s, map[string]string{"holderId": s.HolderID},
		map[string]string{"holderId": taker.ID, "reason": reason, "override": strconv.FormatBool(override)})
	if err != nil {
		return roster.Shift{}, rules.Report{}, err
	}
	return after, report, nil
}
```

Create `src/server/internal/trade/vacancy.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// Errors of vacancies.
var (
	// ErrNotPublished reports a vacancy for a unit and month whose roster
	// is not published: a vacancy is traded, and only a published roster's
	// shifts are (AC-14, decision D12).
	ErrNotPublished = errors.New("the unit's roster for the month is not published")
	// ErrTypeElsewhere reports a shift type of a unit that is neither the
	// vacancy's unit nor one of its ancestors (AC-04).
	ErrTypeElsewhere = errors.New("the shift type does not apply at this unit")
)

// Vacancy is an unassigned shift an approver posts (AC-32).
type Vacancy struct {
	UnitID string
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date   string
	TypeID string
	// MinRankID is the minimum rank; empty is the lowest rank of the
	// type's track.
	MinRankID string
}

// PostVacancy adds vacancy v to its unit's published roster for poster
// posterID at now and lists it: a vacancy listing in OPEN (AC-32), which
// eligible people request and whose approval is the pick. The shift's
// track is its type's (AC-15). It refuses a roster that is not published
// (ErrNotPublished), a type of another unit (ErrTypeElsewhere), a minimum
// rank of another track (roster.ErrRankNotInTrack), a bad date
// (roster.ErrInvalidDate), and a shift whose cutoff has passed
// (ErrCutoffPassed). The caller checks that the poster holds
// vacancy.post at v.UnitID. It records vacancy.posted.
func PostVacancy(ctx context.Context, tx pgx.Tx, posterID string, v Vacancy, now time.Time) (Listing, roster.Shift, error) {
	d, err := time.Parse(time.DateOnly, v.Date)
	if err != nil {
		return Listing{}, roster.Shift{}, roster.ErrInvalidDate
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if _, ok := tree.Unit(v.UnitID); !ok {
		return Listing{}, roster.Shift{}, fmt.Errorf("unit %q: %w", v.UnitID, db.ErrNotFound)
	}
	st, err := shifttype.Get(ctx, tx, v.TypeID)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if st.UnitID != "" {
		if inside, err := tree.Contains(st.UnitID, v.UnitID); err != nil || !inside {
			return Listing{}, roster.Shift{}, ErrTypeElsewhere
		}
	}
	rank := v.MinRankID
	if rank == "" {
		if rank, err = lowestRank(ctx, tx, st.TrackID); err != nil {
			return Listing{}, roster.Shift{}, err
		}
	}
	r, err := roster.Find(ctx, tx, v.UnitID, roster.Month{Year: d.Year(), Month: d.Month()})
	if errors.Is(err, roster.ErrNoRoster) {
		return Listing{}, roster.Shift{}, ErrNotPublished
	} else if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if r.Status != roster.StatusPublished {
		return Listing{}, roster.Shift{}, ErrNotPublished
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	start, end, err := roster.Times(loc, v.Date, st)
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	if start.Sub(now) <= time.Duration(settings.TradeCutoffHours)*time.Hour {
		return Listing{}, roster.Shift{}, ErrCutoffPassed
	}
	s, err := roster.AddVacancy(ctx, tx, r, roster.NewShift{Date: v.Date, TypeID: st.ID, TrackID: st.TrackID, MinRankID: rank,
		StartsAt: start, EndsAt: end})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	l, err := insertListing(ctx, tx, s.ID, KindVacancy, posterID, 0, "")
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	err = record(ctx, tx, audit.Person(posterID), "vacancy.posted", s, nil,
		map[string]string{"listingId": l.ID, "typeId": st.ID, "minRankId": rank, "state": string(Open)})
	if err != nil {
		return Listing{}, roster.Shift{}, err
	}
	return l, s, nil
}

// lowestRank returns the lowest rank of track trackID (AC-32).
func lowestRank(ctx context.Context, tx pgx.Tx, trackID string) (string, error) {
	tracks, err := track.List(ctx, tx)
	if err != nil {
		return "", err
	}
	for _, t := range tracks {
		if strings.EqualFold(t.ID, trackID) && len(t.Ranks) > 0 {
			return t.Ranks[0].ID, nil
		}
	}
	return "", fmt.Errorf("track %q: %w", trackID, db.ErrNotFound)
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/roster ./internal/trade
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/roster/store.go \
  src/server/internal/trade/reassign.go \
  src/server/internal/trade/reassign_test.go \
  src/server/internal/trade/vacancy.go \
  src/server/internal/trade/vacancy_test.go
git commit -m "<ticket> feat: post vacancies and reassign in an emergency"
```

---

### Task 8: Expire listings at the cutoff (AC-31, AC-56)

Listings expire on time without anyone acting (D9).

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

**Files:**
- Create: `src/server/internal/db/migrations/0020_trade_sweep.sql`, `src/server/internal/trade/sweep.go`
- Modify: `src/server/README.md`, `src/server/cmd/vein-api/main.go`
- Test: `src/server/internal/db/db_test.go`, `src/server/internal/db/migration_pins_test.go`, `src/server/internal/db/tenant_guard_test.go`, `src/server/internal/trade/sweep_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/db/db_test.go`:

```diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index ebda9d0..706d87c 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -133,6 +133,13 @@ var reviewedDefiners = map[string]definer{
 	// The organisation for a subdomain, before anyone signs in; only its ID
 	// (migration 0006).
 	"public.org_by_slug(text)": {source: " SELECT o.id FROM public.orgs o WHERE o.slug = p_slug ", returns: "uuid"},
+	// The organisations with a listing due to expire, for the cutoff
+	// sweep; only their IDs, in an array, not a set (migration 0020).
+	"public.orgs_with_due_listings(timestamp with time zone)": {
+		source: " SELECT coalesce(array_agg(DISTINCT l.org_id), '{}') FROM public.listings l JOIN public.shifts s ON s.org_id = " +
+			"l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND " +
+			"s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= p_now ",
+		returns: "uuid[]"},
 }
 
 // appendOnlyTables are the tenant tables whose rows are never changed or
```

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 91a9e0f..9325240 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -35,6 +35,7 @@ var migrationPins = map[string]string{
 	"0017_audit_targets.sql":  "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
 	"0018_rule_settings.sql":  "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
 	"0019_trading.sql":        "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
+	"0020_trade_sweep.sql":    "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Change `src/server/internal/db/tenant_guard_test.go`:

```diff
diff --git a/src/server/internal/db/tenant_guard_test.go b/src/server/internal/db/tenant_guard_test.go
index cb8cc75..e0a3a9f 100644
--- a/src/server/internal/db/tenant_guard_test.go
+++ b/src/server/internal/db/tenant_guard_test.go
@@ -3,6 +3,7 @@ package db_test
 import (
 	"context"
 	"fmt"
+	"maps"
 	"strings"
 	"testing"
 
@@ -397,13 +398,13 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 			leakFrom: "org_by_slug(text)"},
 		{name: "AC-58/flags a reviewed SECURITY DEFINER function that does not exist",
 			setup:    "SELECT 1",
-			definers: map[string]definer{"public.org_by_slug(text)": reviewedDefiners["public.org_by_slug(text)"], "public.{s}(text)": {source: " SELECT 1 ", returns: "integer"}},
+			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"}),
 			leakFrom: "{s}(text)"},
 		{name: "AC-58/passes a reviewed SECURITY DEFINER function that matches its review",
 			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
 				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
 				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
-			definers: map[string]definer{"public.org_by_slug(text)": reviewedDefiners["public.org_by_slug(text)"], "public.{s}(text)": {source: " SELECT 1 ", returns: "integer"}}},
+			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"})},
 
 		// AC-50: the audit log stays append-only.
 		{name: "AC-50/flags UPDATE on audit_events for the app role",
@@ -578,3 +579,12 @@ func currentUser(t *testing.T, q querier) string {
 	}
 	return role
 }
+
+// reviewedWith returns reviewedDefiners and the function key, reviewed as
+// d: the real reviews, so that the migrations' own functions pass, and a
+// scratch one.
+func reviewedWith(key string, d definer) map[string]definer {
+	out := maps.Clone(reviewedDefiners)
+	out[key] = d
+	return out
+}
```

Create `src/server/internal/trade/sweep_test.go`:

```go
package trade_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// state returns listing id's state.
func (f fixture) state(t *testing.T, id string) trade.State {
	t.Helper()
	var l trade.Listing
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Get(ctx, tx, id)
		return err
	})
	return l.State
}

// AC-31 and AC-56: at the cutoff a listing, open or pending, expires: the
// holder keeps the shift and everyone involved is told; a vacancy with no
// request expires too, and its approvers are told.
func TestAC31AC56ListingsExpireAtTheCutoff(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	later := f.shift(t, f.ward, f.ann, f.morning, 20)
	pending, requests := f.picked(t, f.ann, shift, f.cat)
	open, err := f.release(t, f.ann, later, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	vacancy, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-10", TypeID: f.afternoon.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-31/before the cutoff nothing expires", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			n, err := trade.ExpireDue(ctx, tx, at(9, 6))
			if n != 0 || err != nil {
				t.Errorf("ExpireDue = %d, %v; want 0", n, err)
			}
			return nil
		})
	})
	t.Run("AC-31/at the cutoff the pending listing and the vacancy expire", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			n, err := trade.ExpireDue(ctx, tx, at(9, 15)) // the vacancy's cutoff is 15:00 on the 9th
			if n != 2 || err != nil {
				t.Errorf("ExpireDue = %d, %v; want 2", n, err)
			}
			return nil
		})
		if f.state(t, pending.ID) != trade.Expired || f.state(t, vacancy.ID) != trade.Expired || f.state(t, open.ID) != trade.Open {
			t.Errorf("states = %s, %s, %s; want expired, expired, open",
				f.state(t, pending.ID), f.state(t, vacancy.ID), f.state(t, open.ID))
		}
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %s, want Ann still", holder)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, requests[0].ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedExpired {
				t.Errorf("Cat's request = %+v, %v; want declined, listing_expired", r, err)
			}
			return nil
		})
		for _, p := range []struct {
			name  string
			told  bool
			shift string
		}{
			{"Ann", f.told(t, f.ann, notice.KindTradeExpired, shift), shift},
			{"Cat", f.told(t, f.cat, notice.KindTradeExpired, shift), shift},
			{"Pat, approver of the pending trade", f.told(t, f.pat, notice.KindTradeExpired, shift), shift},
			{"AC-56/Pat, approver of the vacancy", f.told(t, f.pat, notice.KindTradeExpired, vacant.ID), vacant.ID},
		} {
			if !p.told {
				t.Errorf("%s was not told", p.name)
			}
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "listing.expired" {
			t.Errorf("audit = %v, want listing.expired last", acts)
		}
	})
}

// AC-31: the sweep finds the organisations with due listings, though
// row-level security hides them, and expires each one's in its own
// transaction; the server runs it every minute.
func TestAC31TheSweepExpiresEveryOrganisationsListings(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	quiet, err := org.CreateOrg(context.Background(), f.pool, "Quiet")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	t.Run("AC-31/only organisations with a due listing are swept", func(t *testing.T) {
		ids, err := trade.DueOrgs(ctx, f.pool, at(9, 8))
		if err != nil || !slices.Contains(ids, f.org.ID) || slices.Contains(ids, quiet.ID) {
			t.Errorf("DueOrgs = %v, %v; want the hospital's, not Quiet's", ids, err)
		}
		if ids, err := trade.DueOrgs(ctx, f.pool, at(1, 0)); err != nil || slices.Contains(ids, f.org.ID) {
			t.Errorf("DueOrgs before the cutoff = %v, %v", ids, err)
		}
	})
	t.Run("AC-31/the sweeper expires the listing and stops with its context", func(t *testing.T) {
		run, stop := context.WithCancel(ctx)
		wait := trade.StartSweeper(run, f.pool, 10*time.Millisecond, func() time.Time { return at(9, 8) },
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		deadline := time.Now().Add(5 * time.Second)
		for f.state(t, l.ID) != trade.Expired && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		wait()
		if got := f.state(t, l.ID); got != trade.Expired {
			t.Errorf("state = %s, want expired", got)
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.ExpireDue`. `TestEmbeddedMigrationsMatchTheirPins` fails too, on the missing `0020_trade_sweep.sql`.

- [ ] **Step 3: Write the migration**

Create `src/server/internal/db/migrations/0020_trade_sweep.sql`:

```sql
-- The cutoff sweep (AC-31, AC-56): once a minute the server expires every
-- listing whose shift's trade cutoff has been reached. It works in one
-- organisation's transaction at a time, so it first needs to know which
-- organisations have such a listing, which row-level security hides from
-- it outside them.
--
-- orgs_with_due_listings returns the IDs of the organisations with a
-- listing open or pending whose shift starts within the organisation's
-- cutoff of p_now, as an array, empty for none. It is SECURITY DEFINER, so
-- it runs as the owner of orgs, whom row-level security does not restrict,
-- and it returns only IDs: the listings are read in a transaction scoped
-- to each. It names its tables with their schema and pins search_path, as
-- org_by_slug (0006) does. Only vein_app may execute it. The tenant guard
-- pins its body, settings, owner and grants (reviewedDefiners in
-- internal/db/db_test.go).
CREATE FUNCTION orgs_with_due_listings(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT l.org_id), '{}') FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= p_now $$;
REVOKE ALL ON FUNCTION orgs_with_due_listings(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_due_listings(timestamptz) TO vein_app;
```

- [ ] **Step 4: Write the sweep and start it with the server**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 4d4a740..a59ff5e 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -347,9 +347,11 @@ rules; where the code departs from one, the rule names the exception.
    of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
    then `GRANT EXECUTE … TO vein_app`), and returns no more than its
    purpose needs, and not a set; the guard pins its body and all of these.
-   The only one is `org_by_slug` (migration 0006), which finds the
+   There are two: `org_by_slug` (migration 0006), which finds the
    organisation for a subdomain before anyone signs in and returns only its
-   ID. Every view has `security_invoker`; otherwise it reads tables as its
+   ID, and `orgs_with_due_listings` (migration 0020), which finds the
+   organisations the cutoff sweep must visit and returns only their IDs, as
+   an array. Every view has `security_invoker`; otherwise it reads tables as its
    owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
```

Change `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index bc2fbbf..964ce7b 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -63,6 +63,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // shutdownTimeout bounds how long serve waits for requests in flight once
@@ -234,6 +235,11 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	// Deferred before serveOn runs, so the pool outlives the shutdown that
 	// waits for requests using it.
 	defer pool.Close()
+	// The cutoff sweep (AC-31) runs until serve returns; stopping it and
+	// waiting for it, deferred after the pool's Close, come first.
+	sweepCtx, stopSweep := context.WithCancel(ctx)
+	waitSweep := trade.StartSweeper(sweepCtx, pool, trade.SweepEvery, time.Now, slog.Default())
+	defer func() { stopSweep(); waitSweep() }()
 
 	if tlsOn != nil {
 		return serveTLS(ctx, tlsOn, deps, listen, ready)
```

Create `src/server/internal/trade/sweep.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// SweepEvery is how often the server expires listings whose cutoff has
// been reached (AC-31, AC-56).
const SweepEvery = time.Minute

// ExpireDue expires every listing, open or pending, of the organisation tx
// is scoped to whose shift's trade cutoff has been reached at now (AC-31):
// the holder keeps the shift, live requests are declined as
// listing_expired, and everyone involved is told, a vacancy's approvers
// too, even with no request (AC-56). Vein is the actor. It locks each
// listing, skipping one another transaction holds, which that action
// settles or the next sweep expires. It returns how many it expired.
func ExpireDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+`
		FROM listings
		WHERE state IN ('open', 'pending') AND shift_id IN (
		    SELECT s.id FROM shifts s, orgs o
		    WHERE o.id = s.org_id AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= $1)
		ORDER BY created_at, id
		FOR UPDATE SKIP LOCKED`, now)
	if err != nil {
		return 0, fmt.Errorf("expire due: %w", err)
	}
	due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return 0, fmt.Errorf("expire due: %w", err)
	}
	for _, l := range due {
		s, err := roster.GetShift(ctx, tx, l.ShiftID)
		if err != nil {
			return 0, err
		}
		if _, err := closeListing(ctx, tx, vein, l, s, EventExpire, DeclinedExpired, now); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

// DueOrgs returns the organisations with a listing due to expire at now,
// through orgs_with_due_listings (migration 0020), which row-level
// security does not hide them from.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_due_listings($1)::text[]", now).Scan(&ids); err != nil {
		return nil, fmt.Errorf("due organisations: %w", err)
	}
	return ids, nil
}

// Sweep expires the due listings of every organisation at now, each in
// its own transaction, so that one organisation's failure leaves the
// others' expiries. It returns how many it expired and every failure.
func Sweep(ctx context.Context, pool *db.AppPool, now time.Time) (int, error) {
	orgs, err := DueOrgs(ctx, pool, now)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, id := range orgs {
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			n, err := ExpireDue(ctx, tx, now)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("sweep organisation %s: %w", id, err))
		}
	}
	return total, errors.Join(errs...)
}

// StartSweeper sweeps every interval, with clock's time, until ctx ends,
// logging failures to log. It returns a function that waits for the
// sweeper to stop, so the caller closes pool only after it has.
func StartSweeper(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	log *slog.Logger) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			if n, err := Sweep(ctx, pool, clock()); err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "trade: sweep", "err", err)
			} else if n > 0 {
				log.InfoContext(ctx, "trade: expired listings", "count", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { <-done }
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test ./internal/db ./internal/trade ./cmd/vein-api
```

Expected: `gofmt` prints nothing and every command exits 0. `cmd/vein-api`'s serve tests stop the sweeper with the server.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/main.go \
  src/server/internal/db/db_test.go \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0020_trade_sweep.sql \
  src/server/internal/db/tenant_guard_test.go \
  src/server/internal/trade/sweep.go \
  src/server/internal/trade/sweep_test.go
git commit -m "<ticket> feat: expire listings at the cutoff"
```

---

### Task 9: Cancel listings on roster changes and deactivation (AC-16, AC-17, AC-54)

Trades follow changes made elsewhere (D11, D14).

- **`trade.ShiftsChanged`** cancels the active listings of changed or
  removed shifts (reason `shift_changed`), declines their requests and
  tells everyone involved. The roster routes call it before changing or
  removing a shift, and a re-import before it removes shifts (AC-16,
  AC-17).
- **`trade.Deactivated`** withdraws the person's live requests
  (`requester_inactive`), cancels their listings (`holder_inactive`), and
  flags each future shift they hold to the nearest Roster Managers
  (`shift.flagged`, AC-54). `PUT /people/{id}/active` calls it when it
  deactivates.

**Files:**
- Create: `src/server/internal/trade/changes.go`
- Modify: `src/server/internal/httpapi/people.go`, `src/server/internal/httpapi/roster_import.go`, `src/server/internal/httpapi/rosters.go`
- Test: `src/server/internal/httpapi/trade_changes_test.go`, `src/server/internal/trade/changes_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/trade_changes_test.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// released releases shift shiftID for its holder p, at the clock's time,
// straight through the trade package, and returns the listing.
func (r rostered) released(t *testing.T, p people.Person, shiftID string) trade.Listing {
	t.Helper()
	var l trade.Listing
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		l, err = trade.Release(context.Background(), tx, p.ID, shiftID, trade.Offer{}, r.clock.Now())
		return err
	})
	return l
}

// listing returns listing id, or ok false once it is gone.
func (r rostered) listing(t *testing.T, id string) (l trade.Listing, ok bool) {
	t.Helper()
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		l, err = trade.Get(context.Background(), tx, id)
		ok = err == nil
		return nil
	})
	return l, ok
}

// noticed returns the kinds of person p's notices, newest first.
func (r rostered) noticed(t *testing.T, p people.Person) []notice.Kind {
	t.Helper()
	var kinds []notice.Kind
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		list, _, err := notice.List(context.Background(), tx, p.ID)
		for _, n := range list {
			kinds = append(kinds, n.Kind)
		}
		return err
	})
	return kinds
}

// AC-17: a Roster Manager's change to a listed shift, or its removal,
// cancels the listing and tells everyone involved.
func TestAC17EditingAListedShiftCancelsTheListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	changed := r.addShift(t, r.ann, r.morning, 10)
	removed := r.addShift(t, r.ann, r.morning, 12)
	r.publish(t)
	first, second := r.released(t, r.ann, changed.ID), r.released(t, r.ann, removed.ID)
	t.Run("AC-17/changing the shift cancels its listing", func(t *testing.T) {
		r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+changed.ID,
			map[string]string{"date": changed.Date, "shiftTypeId": r.night.ID, "holderId": r.ann.ID}, http.StatusOK)
		if l, ok := r.listing(t, first.ID); !ok || l.State != trade.Cancelled {
			t.Errorf("listing = %+v, %v; want cancelled", l, ok)
		}
	})
	t.Run("AC-17/removing the shift tells the holder before the listing goes with it", func(t *testing.T) {
		r.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+removed.ID, nil, http.StatusNoContent)
		if _, ok := r.listing(t, second.ID); ok {
			t.Errorf("the removed shift's listing is still there")
		}
	})
	n := 0
	for _, k := range r.noticed(t, r.ann) {
		if k == notice.KindTradeCancelled {
			n++
		}
	}
	if n != 2 {
		t.Errorf("AC-17: Ann has %d cancellation notices, want 2", n)
	}
}

// AC-54: deactivating a person over the API cancels their listings.
func TestAC54DeactivatingAPersonCancelsTheirListings(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	s := r.addShift(t, r.ann, r.morning, 10)
	r.publish(t)
	l := r.released(t, r.ann, s.ID)
	r.admin.mustDo(http.MethodPut, "/api/v1/people/"+r.ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	if got, ok := r.listing(t, l.ID); !ok || got.State != trade.Cancelled {
		t.Errorf("AC-54: listing = %+v, %v; want cancelled", got, ok)
	}
}

// AC-16 and AC-17: a re-import that removes a listed shift cancels its
// listing and tells the holder, as a removal by hand does.
func TestAC17AReImportThatRemovesAListedShiftCancelsItsListing(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	first := r.importRoster(t, r.manager, rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช", 11: "ช"}}), true, 0)
	published := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+r.getRoster(t, r.manager).ID+"/publish",
		map[string]int{"revision": first.Revision}, http.StatusOK))
	var listed string
	for _, s := range r.getRoster(t, r.manager).Shifts {
		if s.Date == r.month.Date(11) {
			listed = s.ID
		}
	}
	l := r.released(t, r.ann, listed)
	applied := r.importRoster(t, r.manager, rosterFile(t, days, rosterLine{"N0001", map[int]string{10: "ช"}}), true, published.Revision)
	if !applied.Applied || applied.RemovedCount != 1 {
		t.Fatalf("applied = %+v, want the 11th's morning removed", applied)
	}
	if _, ok := r.listing(t, l.ID); ok {
		t.Errorf("AC-17: the removed shift's listing is still there")
	}
	told := false
	for _, k := range r.noticed(t, r.ann) {
		told = told || k == notice.KindTradeCancelled
	}
	if !told {
		t.Errorf("AC-17: Ann's notices = %v, want the cancellation", r.noticed(t, r.ann))
	}
}
```

Create `src/server/internal/trade/changes_test.go`:

```go
package trade_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-17: a Roster Manager's change to a listed shift cancels its listing
// and tells everyone involved.
func TestAC17AChangeCancelsTheShiftsListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	quiet := f.shift(t, f.ward, f.ann, f.morning, 12)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.ShiftsChanged(ctx, tx, f.oli.ID, []string{shift, quiet}, at(1, 5))
		return err
	})
	if n != 1 || f.state(t, l.ID) != trade.Cancelled {
		t.Errorf("AC-17: ShiftsChanged = %d, listing %s; want 1, cancelled", n, f.state(t, l.ID))
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, r := range requests {
			got, err := trade.GetRequest(ctx, tx, r.ID)
			if err != nil || got.State != trade.RequestDeclined || got.Reason != trade.DeclinedShiftChanged {
				t.Errorf("AC-17: request = %+v, %v; want declined, shift_changed", got, err)
			}
		}
		return nil
	})
	for _, p := range []people.Person{f.ann, f.cat, f.dee, f.pat} {
		if !f.told(t, p, notice.KindTradeCancelled, shift) {
			t.Errorf("AC-17: %s was not told", p.Name)
		}
	}
	if f.told(t, f.oli, notice.KindTradeCancelled, shift) {
		t.Errorf("AC-17: Oli, who made the change, was told")
	}
}

// AC-54: deactivating a person withdraws their requests, cancels their
// listings and flags their shifts to the Roster Managers.
func TestAC54DeactivationSettlesThePersonsTrades(t *testing.T) {
	f := newFixture(t)
	var rosa people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if rosa, err = people.Create(ctx, tx, people.NewPerson{StaffID: "R0001", Name: "Rosa", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID}); err != nil {
			return err
		}
		_, err = rbac.Assign(ctx, tx, rosa.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
		return err
	})
	annsListed := f.shift(t, f.ward, f.ann, f.morning, 10)
	annsOther := f.shift(t, f.ward, f.ann, f.morning, 12)
	catsShift := f.shift(t, f.ward5b, f.cat, f.morning, 11)
	listing, err := f.release(t, f.ann, annsListed, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	catsListing, requests := f.picked(t, f.cat, catsShift, f.ann)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, f.ann.ID, false); err != nil {
			return err
		}
		got, err := trade.Deactivated(ctx, tx, f.oli.ID, f.ann.ID, at(1, 5))
		if err != nil {
			return err
		}
		if got != (trade.Deactivation{Withdrawn: 1, Cancelled: 1, Flagged: 2}) {
			t.Errorf("Deactivated = %+v, want one withdrawn, one cancelled, two flagged", got)
		}
		return nil
	})
	t.Run("AC-54/Ann's picked request is withdrawn and Cat's listing is open again", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, requests[0].ID)
			if err != nil || r.State != trade.RequestWithdrawn || r.Reason != trade.DeclinedInactive {
				t.Errorf("request = %+v, %v; want withdrawn, requester_inactive", r, err)
			}
			return nil
		})
		if f.state(t, catsListing.ID) != trade.Open || !f.told(t, f.cat, notice.KindTradeWithdrawn, catsShift) {
			t.Errorf("Cat's listing = %s, want open, and Cat told", f.state(t, catsListing.ID))
		}
	})
	t.Run("AC-54/Ann's listing is cancelled", func(t *testing.T) {
		if f.state(t, listing.ID) != trade.Cancelled {
			t.Errorf("listing = %s, want cancelled", f.state(t, listing.ID))
		}
	})
	t.Run("AC-54/Ann's shifts are flagged to Ward 5A's Roster Manager, and keep their holder", func(t *testing.T) {
		for _, s := range []string{annsListed, annsOther} {
			if !f.told(t, rosa, notice.KindShiftFlagged, s) {
				t.Errorf("Rosa was not told of shift %s", s)
			}
			if holder, _ := f.holderOf(t, s); holder != f.ann.ID {
				t.Errorf("holder = %s, want Ann still", holder)
			}
		}
		if f.told(t, f.oli, notice.KindShiftFlagged, annsListed) {
			t.Errorf("Oli was told, though Rosa manages Ward 5A")
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade
```

Expected: `go vet` fails: `undefined: trade.ShiftsChanged`. The API tests compile, and fail on the listings left open.

- [ ] **Step 3: Write the settling**

Create `src/server/internal/trade/changes.go`:

```go
package trade

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// The reasons a listing's requests are declined when the roster or the
// people change under it.
const (
	// DeclinedShiftChanged: a Roster Manager changed or removed the shift
	// (AC-17).
	DeclinedShiftChanged = "shift_changed"
	// DeclinedHolderInactive: the shift's holder was deactivated (AC-54).
	DeclinedHolderInactive = "holder_inactive"
)

// ShiftsChanged cancels the active listing of each of shiftIDs, which
// Roster Manager actorID is about to change or remove, at now (AC-17):
// its live requests are declined as shift_changed and everyone involved is
// told, before the change, so a removed shift's people are told too (its
// listings go with it; the notices stay, without the shift). It returns
// how many listings it cancelled.
func ShiftsChanged(ctx context.Context, tx pgx.Tx, actorID string, shiftIDs []string, now time.Time) (int, error) {
	n := 0
	for _, id := range shiftIDs {
		l, ok, err := ActiveFor(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}
		if l, err = lock(ctx, tx, l.ID); err != nil {
			return 0, err
		}
		if !l.State.Active() {
			continue
		}
		s, err := roster.GetShift(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if _, err := closeListing(ctx, tx, audit.Person(actorID), l, s, EventCancel, DeclinedShiftChanged, now); err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

// Deactivation is what deactivating a person did to trading (AC-54).
type Deactivation struct {
	// Withdrawn is how many of their requests were withdrawn.
	Withdrawn int
	// Cancelled is how many listings of shifts they hold were cancelled.
	Cancelled int
	// Flagged is how many of their shifts yet to start were flagged to
	// the Roster Managers.
	Flagged int
}

// Deactivated settles trading for person personID, whom actorID has just
// deactivated, at now (AC-54): their live requests are withdrawn, a picked
// one's listing returning to OPEN and its holder told; the listings of
// shifts they hold are cancelled, declined as holder_inactive, and everyone
// involved told; and each shift they hold that has yet to start, in a
// Draft or a published roster, is flagged to the Roster Managers of its
// unit (the nearest who manage it, as approvers are routed), who decide who
// works it. The shifts keep their holder.
func Deactivated(ctx context.Context, tx pgx.Tx, actorID, personID string, now time.Time) (Deactivation, error) {
	if err := db.CheckID(personID); err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: %w", err)
	}
	var out Deactivation
	actor := audit.Person(actorID)
	rows, err := tx.Query(ctx, `SELECT id::text FROM trade_requests WHERE requester_id = $1 AND state IN ('active', 'picked')
		ORDER BY created_at, id`, personID)
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: requests: %w", err)
	}
	requests, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: requests: %w", err)
	}
	for _, id := range requests {
		r, err := GetRequest(ctx, tx, id)
		if err != nil {
			return Deactivation{}, err
		}
		l, err := lock(ctx, tx, r.ListingID)
		if err != nil {
			return Deactivation{}, err
		}
		if r, err = GetRequest(ctx, tx, id); err != nil {
			return Deactivation{}, err
		}
		if !r.State.Live() {
			continue
		}
		s, err := roster.GetShift(ctx, tx, l.ShiftID)
		if err != nil {
			return Deactivation{}, err
		}
		if r.State == RequestPicked {
			if err := unpick(ctx, tx, l); err != nil {
				return Deactivation{}, err
			}
		}
		if _, err := closeRequest(ctx, tx, r.ID, RequestWithdrawn, DeclinedInactive, now); err != nil {
			return Deactivation{}, err
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeWithdrawn, s.ID, nonEmpty([]string{s.HolderID})); err != nil {
			return Deactivation{}, err
		}
		if err := record(ctx, tx, actor, "request.withdrawn", s, map[string]string{"requestId": r.ID, "state": string(r.State)},
			map[string]string{"requestId": r.ID, "state": string(RequestWithdrawn), "reason": DeclinedInactive}); err != nil {
			return Deactivation{}, err
		}
		out.Withdrawn++
	}
	rows, err = tx.Query(ctx, `
		SELECT l.id::text FROM listings l JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		WHERE s.holder_id = $1 AND l.state IN ('open', 'pending') ORDER BY s.starts_at, l.id`, personID)
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: listings: %w", err)
	}
	listings, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: listings: %w", err)
	}
	for _, id := range listings {
		l, err := lock(ctx, tx, id)
		if err != nil {
			return Deactivation{}, err
		}
		if !l.State.Active() {
			continue
		}
		s, err := roster.GetShift(ctx, tx, l.ShiftID)
		if err != nil {
			return Deactivation{}, err
		}
		if _, err := closeListing(ctx, tx, actor, l, s, EventCancel, DeclinedHolderInactive, now); err != nil {
			return Deactivation{}, err
		}
		out.Cancelled++
	}
	rows, err = tx.Query(ctx, `SELECT id::text, unit_id::text FROM shifts WHERE holder_id = $1 AND starts_at > $2
		ORDER BY starts_at, id`, personID, now)
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: shifts: %w", err)
	}
	type held struct{ id, unitID string }
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (held, error) {
		var h held
		err := row.Scan(&h.id, &h.unitID)
		return h, err
	})
	if err != nil {
		return Deactivation{}, fmt.Errorf("deactivated: shifts: %w", err)
	}
	if len(shifts) == 0 {
		return out, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Deactivation{}, err
	}
	managers := map[string][]string{} // unit → its Roster Managers
	for _, s := range shifts {
		to, ok := managers[s.unitID]
		if !ok {
			if to, err = routeBy(ctx, tx, tree, rbac.ManageRoster, s.unitID); err != nil {
				return Deactivation{}, err
			}
			managers[s.unitID] = to
		}
		if _, err := notice.About(ctx, tx, notice.KindShiftFlagged, s.id, to); err != nil {
			return Deactivation{}, err
		}
		out.Flagged++
	}
	return out, nil
}
```

- [ ] **Step 4: Call it from the roster and people routes**

Change `src/server/internal/httpapi/people.go`:

```diff
diff --git a/src/server/internal/httpapi/people.go b/src/server/internal/httpapi/people.go
index 9e585f2..d3b8e3c 100644
--- a/src/server/internal/httpapi/people.go
+++ b/src/server/internal/httpapi/people.go
@@ -12,6 +12,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // maxImportBytes bounds an import's whole body, the JSON envelope with the
@@ -279,6 +280,14 @@ func setPersonActive(c *call) (int, any, error) {
 		if err := auth.EndSessions(c.ctx, c.tx, p.ID); err != nil {
 			return 0, nil, err
 		}
+		// Their requests are withdrawn, their listings cancelled and their
+		// shifts flagged to the Roster Managers (AC-54); after a
+		// deactivation that changes nothing, there is nothing left to do.
+		if changed {
+			if _, err := trade.Deactivated(c.ctx, c.tx, c.principal.PersonID, p.ID, c.now); err != nil {
+				return 0, nil, err
+			}
+		}
 	}
 	p.Active = active
 	if !changed {
```

Change `src/server/internal/httpapi/roster_import.go`:

```diff
diff --git a/src/server/internal/httpapi/roster_import.go b/src/server/internal/httpapi/roster_import.go
index 7ee2f5e..23ff694 100644
--- a/src/server/internal/httpapi/roster_import.go
+++ b/src/server/internal/httpapi/roster_import.go
@@ -20,6 +20,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // rosterImportBody is a roster file to preview, or to apply. File, Apply
@@ -311,8 +312,11 @@ func (c *call) writeImport(unitID string, m roster.Month, im roster.Import, shif
 	for i, s := range im.Remove {
 		removed[i] = s.ID
 	}
-	// Plan 8: removing a shift with an active listing cancels the listing
-	// and tells everyone involved (AC-17).
+	// Removing a shift cancels its active listing and tells everyone
+	// involved first, as removeShift does (AC-17).
+	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, removed, c.now); err != nil {
+		return roster.Roster{}, err
+	}
 	if err := roster.Remove(c.ctx, c.tx, removed); err != nil {
 		return roster.Roster{}, err
 	}
```

Change `src/server/internal/httpapi/rosters.go`:

```diff
diff --git a/src/server/internal/httpapi/rosters.go b/src/server/internal/httpapi/rosters.go
index a83d39f..6b6f4c5 100644
--- a/src/server/internal/httpapi/rosters.go
+++ b/src/server/internal/httpapi/rosters.go
@@ -17,6 +17,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // rosterBody is a unit's roster for a month as a screen shows it: its
@@ -371,8 +372,11 @@ func changeShift(c *call) (int, any, error) {
 	if err := c.checkOverlap(s, before.ID); err != nil {
 		return 0, nil, err
 	}
-	// Plan 8: a change to a shift with an active listing cancels the
-	// listing and tells everyone involved (AC-17).
+	// A change cancels the shift's active listing and tells everyone
+	// involved, the holder before the change among them (AC-17).
+	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, []string{before.ID}, c.now); err != nil {
+		return 0, nil, err
+	}
 	after, err := roster.Change(c.ctx, c.tx, before.ID, s)
 	if err != nil {
 		return 0, nil, err
@@ -419,8 +423,11 @@ func removeShift(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	// Plan 8: removing a shift with an active listing cancels the listing
-	// and tells everyone involved (AC-17).
+	// Removing the shift cancels its active listing and tells everyone
+	// involved first; the listing goes with the shift (AC-17).
+	if _, err := trade.ShiftsChanged(c.ctx, c.tx, c.principal.PersonID, []string{s.ID}, c.now); err != nil {
+		return 0, nil, err
+	}
 	if err := roster.Remove(c.ctx, c.tx, []string{s.ID}); err != nil {
 		return 0, nil, err
 	}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/trade ./internal/httpapi
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/people.go \
  src/server/internal/httpapi/roster_import.go \
  src/server/internal/httpapi/rosters.go \
  src/server/internal/httpapi/trade_changes_test.go \
  src/server/internal/trade/changes.go \
  src/server/internal/trade/changes_test.go
git commit -m "<ticket> feat: cancel listings on roster changes and deactivation"
```

---

### Task 10: Release, request and pick over the API (AC-25 to AC-30, AC-41, AC-52, AC-58)

Six `member` routes that check `trade.participate` themselves (D16).

- `GET /shifts/{id}/trade`: a shift's trade panel for the caller: the
  cutoff, the toggles, the active listing, whether they may release or
  request, their own results (`trade.Preview`, AC-28) and request, and,
  for the holder, each request with its results (AC-29).
- `POST /shifts/{id}/release`, `POST /listings/{id}/cancel`,
  `POST /listings/{id}/requests`, `POST /listings/{id}/pick` and
  `POST /requests/{id}/withdraw`.
- A refusal that carries a report (`trade_blocked`) returns it in
  `params.report` (AC-41). A decline written by a recheck is kept although
  the call fails (`keepOnError`), as an expiry is.
- New error codes: `not_holder`, `not_requester`, `person_inactive`,
  `cutoff_passed`, `already_listed`, `on_top_off`, `on_top_invalid`,
  `reason_required`, `reason_invalid`, `own_shift`, `already_requested`,
  `rejected_before`, `trade_blocked`, `not_eligible`, `already_decided`,
  `wrong_kind`, each with Thai and English texts.

**Files:**
- Create: `src/server/internal/httpapi/trades.go`, `src/server/internal/trade/preview.go`
- Modify: `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)
- Test: `src/server/internal/httpapi/trades_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/trades_test.go`:

```go
package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// trading is a rostered organisation whose Ann, Cat and Dee hold Staff at
// home, so they trade, each signed in, with Ward 5A's roster published:
// Ann's morning on the 10th and Cat's on the 12th.
type trading struct {
	rostered
	annC, catC, deeC *client
	annShift         shiftBody
	catShift         shiftBody
}

func setUpTrading(t *testing.T) trading {
	t.Helper()
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	tr := trading{rostered: r}
	for _, p := range []struct {
		to   **client
		home string
		id   string
	}{{&tr.annC, r.ward.ID, r.ann.ID}, {&tr.catC, r.ward.ID, r.cat.ID}, {&tr.deeC, r.surgery.ID, r.dee.ID}} {
		r.assign(t, p.id, p.home, rbac.RoleRef{Builtin: rbac.Staff})
	}
	tr.annC, tr.catC, tr.deeC = r.signedIn(t, r.ann), r.signedIn(t, r.cat), r.signedIn(t, r.dee)
	tr.annShift = r.addShift(t, r.ann, r.morning, 10)
	tr.catShift = r.addShift(t, r.cat, r.morning, 12)
	r.publish(t)
	return tr
}

// tradeOf returns shiftID's trade panel as c sees it.
func tradeOf(t *testing.T, c *client, shiftID string) tradeBody {
	t.Helper()
	return decodeBody[tradeBody](t, c.mustDo(http.MethodGet, "/api/v1/shifts/"+shiftID+"/trade", nil, http.StatusOK))
}

// AC-26 to AC-30 over the API: Ann releases her shift, Cat sees her own
// results and requests it, Ann sees Cat's and picks her, Cat withdraws,
// and Ann cancels.
func TestAC26AC30ReleaseRequestPickOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	shift := tr.annShift.ID
	t.Run("AC-26/the holder may release a shift before its cutoff", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift)
		if !got.CanRelease || got.Listing != nil || got.CutoffAt.IsZero() {
			t.Errorf("trade = %+v, want canRelease, no listing", got)
		}
		if tradeOf(t, tr.catC, shift).CanRelease {
			t.Errorf("Cat may release Ann's shift")
		}
	})
	t.Run("AC-26/someone else cannot release it", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusForbidden, "not_holder")
	})
	t.Run("AC-58/a person without trade.participate cannot release", func(t *testing.T) {
		expectError(t, tr.nobody.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusForbidden, "forbidden")
	})
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+shift+"/release",
		map[string]any{"reason": "Family"}, http.StatusCreated))
	t.Run("AC-26/the listing is open, with its reason", func(t *testing.T) {
		if l.State != "open" || l.Kind != "release" || l.Reason != "Family" || l.ListedBy != tr.ann.ID {
			t.Errorf("listing = %+v", l)
		}
	})
	t.Run("AC-27/a listed shift is not listed again", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/shifts/"+shift+"/release", map[string]any{}), http.StatusConflict, "already_listed")
	})
	t.Run("AC-28/Cat sees her own results before requesting", func(t *testing.T) {
		got := tradeOf(t, tr.catC, shift)
		if got.Listing == nil || got.Listing.ID != l.ID || got.MyReport == nil || got.MyReport.Outcome != "pass" || !got.CanRequest {
			t.Errorf("trade = %+v, want the listing, Cat's ✅ results and canRequest", got)
		}
		if len(got.Requests) != 0 {
			t.Errorf("Cat sees requests %+v", got.Requests)
		}
	})
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-28/one live request per person", func(t *testing.T) {
		if made.Request.State != "active" || made.Request.Requester.ID != tr.cat.ID || made.Report.Outcome != "pass" {
			t.Errorf("request = %+v", made)
		}
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "already_requested")
		if got := tradeOf(t, tr.catC, shift); got.MyRequest == nil || got.MyRequest.ID != made.Request.ID || got.CanRequest {
			t.Errorf("trade = %+v, want Cat's request and no canRequest", got)
		}
	})
	t.Run("AC-29/Ann sees each request with its results", func(t *testing.T) {
		got := tradeOf(t, tr.annC, shift)
		if len(got.Requests) != 1 || got.Requests[0].Requester.Name != "Cat" || got.Requests[0].Report == nil ||
			got.Requests[0].Report.Outcome != "pass" {
			t.Errorf("requests = %+v", got.Requests)
		}
	})
	t.Run("AC-29/only the holder picks", func(t *testing.T) {
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}),
			http.StatusForbidden, "not_holder")
	})
	t.Run("AC-29/Ann picks Cat, and the listing is pending", func(t *testing.T) {
		got := decodeBody[pickedBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick",
			map[string]string{"requestId": made.Request.ID}, http.StatusOK))
		if got.Listing.State != "pending" || got.Listing.PickedRequestID != made.Request.ID {
			t.Errorf("pick = %+v", got)
		}
	})
	t.Run("AC-28/Cat withdraws, and the listing is open again", func(t *testing.T) {
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusForbidden, "not_requester")
		got := decodeBody[requestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil, http.StatusOK))
		if got.State != "withdrawn" {
			t.Errorf("request = %+v", got)
		}
		if p := tradeOf(t, tr.annC, shift); p.Listing == nil || p.Listing.State != "open" {
			t.Errorf("listing = %+v, want open", p.Listing)
		}
	})
	t.Run("AC-52/a second withdrawal finds it decided", func(t *testing.T) {
		expectError(t, tr.catC.do(http.MethodPost, "/api/v1/requests/"+made.Request.ID+"/withdraw", nil), http.StatusConflict, "already_decided")
	})
	t.Run("AC-30/Ann cancels the listing", func(t *testing.T) {
		got := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK))
		if got.State != "cancelled" || got.ClosedAt == nil {
			t.Errorf("listing = %+v", got)
		}
		if p := tradeOf(t, tr.annC, shift); p.Listing != nil || !p.CanRelease {
			t.Errorf("trade = %+v, want no listing and canRelease", p)
		}
	})
}

// AC-41 and AC-25 over the API: a request a check blocks is refused with
// the failing checks.
func TestAC41ABlockedRequestShowsItsChecks(t *testing.T) {
	tr := setUpTrading(t)
	// 20:00 on the 9th to 08:00 on the 10th: with Ann's morning, 20 hours'
	// duty, which the Nursing defaults block above 12.
	tr.addShift(t, tr.cat, tr.night, 9)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{}, http.StatusCreated))
	t.Run("AC-25/Cat sees why she cannot request it", func(t *testing.T) {
		got := tradeOf(t, tr.catC, tr.annShift.ID)
		if got.CanRequest || got.MyReport == nil || got.MyReport.Outcome != "block" {
			t.Errorf("trade = %+v, want ⛔ and no canRequest", got)
		}
	})
	t.Run("AC-41/the request is refused with the report", func(t *testing.T) {
		e := expectError(t, tr.catC.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil), http.StatusConflict, "trade_blocked")
		raw, err := json.Marshal(e.Params["report"])
		if err != nil {
			t.Fatal(err)
		}
		report := decodeBody[reportBody](t, raw)
		failed := false
		for _, r := range report.Results {
			if r.Rule == "duty" && !r.Passed && r.Limit == "720" && r.Actual == "1200" {
				failed = true
			}
		}
		if report.Outcome != "block" || !failed {
			t.Errorf("report = %+v, want duty failing, 1200 of 720 minutes", report)
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/httpapi
```

Expected: `go vet` fails: `undefined: tradeBody`, `undefined: listingBody`, `undefined: madeRequestBody`.

- [ ] **Step 3: Preview a trade for a person**

Create `src/server/internal/trade/preview.go`:

```go
package trade

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Preview returns the rules' results for person personID taking listing
// listingID's shift at now, before they request it (AC-25, AC-28): what
// MakeRequest would check, written nowhere. The holder of the shift has
// no preview (ErrOwnShift).
func Preview(ctx context.Context, tx pgx.Tx, personID, listingID string, now time.Time) (rules.Report, error) {
	l, err := Get(ctx, tx, listingID)
	if err != nil {
		return rules.Report{}, err
	}
	s, err := roster.GetShift(ctx, tx, l.ShiftID)
	if err != nil {
		return rules.Report{}, err
	}
	if strings.EqualFold(s.HolderID, personID) {
		return rules.Report{}, ErrOwnShift
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return rules.Report{}, err
	}
	return c.check(ctx, s, personID, l.ID)
}
```

- [ ] **Step 4: Write the handlers, the routes and their errors**

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index a1bf85f..46fc97e 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -19,6 +19,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // apiError is an error the API answers with a status and a stable code, which
@@ -122,6 +123,25 @@ var refusals = []refusal{
 		params: map[string]any{"entries": rules.MaxQuotas, "codes": rules.MaxQuotaCodes, "days": rules.MaxQuotaDays}}},
 	{rules.ErrInvalidProfile, &apiError{status: http.StatusUnprocessableEntity, code: "rule_defaults_invalid"}},
 	{rules.ErrLockedAbove, &apiError{status: http.StatusConflict, code: "rule_locked"}},
+	{trade.ErrNotHolder, &apiError{status: http.StatusForbidden, code: "not_holder"}},
+	{trade.ErrNotRequester, &apiError{status: http.StatusForbidden, code: "not_requester"}},
+	{trade.ErrInactive, errPersonInactive},
+	{trade.ErrCutoffPassed, &apiError{status: http.StatusConflict, code: "cutoff_passed"}},
+	{trade.ErrAlreadyListed, &apiError{status: http.StatusConflict, code: "already_listed"}},
+	{trade.ErrOnTopOff, &apiError{status: http.StatusUnprocessableEntity, code: "on_top_off"}},
+	{trade.ErrInvalidOnTop, &apiError{status: http.StatusUnprocessableEntity, code: "on_top_invalid",
+		params: map[string]any{"max": trade.MaxOnTop}}},
+	{trade.ErrReasonRequired, &apiError{status: http.StatusUnprocessableEntity, code: "reason_required"}},
+	{trade.ErrInvalidReason, &apiError{status: http.StatusUnprocessableEntity, code: "reason_invalid",
+		params: map[string]any{"max": trade.MaxReason}}},
+	{trade.ErrOwnShift, &apiError{status: http.StatusConflict, code: "own_shift"}},
+	{rules.ErrOwnShift, &apiError{status: http.StatusConflict, code: "own_shift"}},
+	{trade.ErrAlreadyRequested, &apiError{status: http.StatusConflict, code: "already_requested"}},
+	{trade.ErrRejectedBefore, &apiError{status: http.StatusConflict, code: "rejected_before"}},
+	{trade.ErrBlocked, &apiError{status: http.StatusConflict, code: "trade_blocked"}},
+	{trade.ErrNotEligible, &apiError{status: http.StatusConflict, code: "not_eligible"}},
+	{trade.ErrAlreadyDecided, &apiError{status: http.StatusConflict, code: "already_decided"}},
+	{trade.ErrWrongKind, &apiError{status: http.StatusConflict, code: "wrong_kind"}},
 	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 6410fbd..5be810a 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -68,6 +68,12 @@ var routes = []route{
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
 	{method: http.MethodPost, path: "/api/v1/rosters/{id}/publish", access: permitted, perm: rbac.ManageRoster,
 		body: bodyOf[publishBody], handle: publishRoster},
+	{method: http.MethodGet, path: "/api/v1/shifts/{id}/trade", access: member, handle: getTrade},
+	{method: http.MethodPost, path: "/api/v1/shifts/{id}/release", access: member, body: bodyOf[releaseBody], handle: releaseShift},
+	{method: http.MethodPost, path: "/api/v1/listings/{id}/cancel", access: member, handle: cancelListing},
+	{method: http.MethodPost, path: "/api/v1/listings/{id}/requests", access: member, handle: requestListing},
+	{method: http.MethodPost, path: "/api/v1/listings/{id}/pick", access: member, body: bodyOf[pickBody], handle: pickRequest},
+	{method: http.MethodPost, path: "/api/v1/requests/{id}/withdraw", access: member, handle: withdrawRequest},
 	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
 	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
```

Create `src/server/internal/httpapi/trades.go`:

```go
package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// ruleResultBody is one rule's result (AC-25, AC-29, AC-42): its rule, the
// side it checks, its severity, whether it passed, and, for a failure, the
// limit and the actual value, in what Measure says they count.
type ruleResultBody struct {
	Rule     rules.Rule     `json:"rule"`
	Side     rules.Side     `json:"side"`
	Severity rules.Severity `json:"severity"`
	Passed   bool           `json:"passed"`
	Measure  rules.Measure  `json:"measure,omitempty"`
	Limit    string         `json:"limit,omitempty"`
	Actual   string         `json:"actual,omitempty"`
	Detail   string         `json:"detail,omitempty"`
	UnitID   string         `json:"unitId,omitempty"`
}

// reportBody is every result of one check, and their outcome: pass ✅,
// warn ⚠️, override 🔶 or block ⛔ (AC-29, AC-41).
type reportBody struct {
	Outcome rules.Outcome    `json:"outcome"`
	Results []ruleResultBody `json:"results"`
}

func reportOf(r rules.Report) reportBody {
	b := reportBody{Outcome: r.Outcome(), Results: make([]ruleResultBody, 0, len(r.Results))}
	for _, x := range r.Results {
		b.Results = append(b.Results, ruleResultBody(x))
	}
	return b
}

// listingBody is one listing (AC-26, AC-32).
type listingBody struct {
	ID       string      `json:"id"`
	ShiftID  string      `json:"shiftId"`
	Kind     trade.Kind  `json:"kind"`
	State    trade.State `json:"state"`
	ListedBy string      `json:"listedBy"`
	// OnTop is the whole baht offered on top; absent for none.
	OnTop           int        `json:"onTop,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	PickedRequestID string     `json:"pickedRequestId,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	ClosedAt        *time.Time `json:"closedAt,omitempty"`
}

func listingOf(l trade.Listing, loc *time.Location) listingBody {
	b := listingBody{ID: l.ID, ShiftID: l.ShiftID, Kind: l.Kind, State: l.State, ListedBy: l.ListedBy, OnTop: l.OnTop,
		Reason: l.Reason, PickedRequestID: l.PickedRequestID, CreatedAt: l.CreatedAt.In(loc)}
	if !l.ClosedAt.IsZero() {
		closed := l.ClosedAt.In(loc)
		b.ClosedAt = &closed
	}
	return b
}

// requestBody is one request, by whom, with its rule results where the
// caller may see them (AC-28, AC-29).
type requestBody struct {
	ID        string             `json:"id"`
	ListingID string             `json:"listingId"`
	Requester holderBody         `json:"requester"`
	State     trade.RequestState `json:"state"`
	Reason    string             `json:"reason,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	Report    *reportBody        `json:"report,omitempty"`
}

// requestOf returns r as a body, its requester named.
func (c *call) requestOf(r trade.Request, report *rules.Report, loc *time.Location) (requestBody, error) {
	p, err := people.Get(c.ctx, c.tx, r.RequesterID)
	if err != nil {
		return requestBody{}, err
	}
	b := requestBody{ID: r.ID, ListingID: r.ListingID, Requester: holderBody{ID: p.ID, Name: p.Name}, State: r.State,
		Reason: r.Reason, CreatedAt: r.CreatedAt.In(loc)}
	if report != nil {
		rb := reportOf(*report)
		b.Report = &rb
	}
	return b, nil
}

// tradeBody is a shift as its trade panel shows it to the caller (AC-25,
// AC-26, AC-28, AC-29): when trading on it stops, its toggles, its active
// listing, and what the caller may do. The holder sees the live requests,
// each with its results; anyone else sees their own request and their own
// results.
type tradeBody struct {
	ShiftID    string       `json:"shiftId"`
	CutoffAt   time.Time    `json:"cutoffAt"`
	Toggles    togglesBody  `json:"toggles"`
	CanRelease bool         `json:"canRelease"`
	Listing    *listingBody `json:"listing,omitempty"`
	// CanRequest says the caller may request the listing now: it is open,
	// they have no live request and were not rejected, and no check
	// blocks them.
	CanRequest bool          `json:"canRequest"`
	MyRequest  *requestBody  `json:"myRequest,omitempty"`
	MyReport   *reportBody   `json:"myReport,omitempty"`
	Requests   []requestBody `json:"requests"`
}

// togglesBody is a shift's two toggles (AC-44): whether a release needs a
// reason, and whether the on-top field is shown.
type togglesBody struct {
	ReasonRequired bool `json:"reasonRequired"`
	OnTop          bool `json:"onTop"`
}

// mayTrade returns errForbidden unless the caller holds trade.participate
// at some unit: trading is open to whoever holds it, wherever the shift is
// (AC-22 decides where they may take one).
func (c *call) mayTrade() error {
	g, err := rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return err
	}
	if !g.Anywhere(rbac.Trade) {
		return errForbidden
	}
	return nil
}

// withinReach reports whether shift unit unitID is inside the nearest
// trading boundary of one of the caller's units (AC-22 check 1): where the
// caller sees the shift's listing, eligible or not (AC-25).
func (c *call) withinReach(me people.Person, unitID string) (bool, error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	for _, u := range me.UnitIDs() {
		b, err := tree.NearestBoundary(u)
		if errors.Is(err, org.ErrUnknownUnit) {
			continue
		}
		if err != nil {
			return false, err
		}
		if in, err := tree.Contains(b, unitID); err == nil && in {
			return true, nil
		}
	}
	return false, nil
}

// tradeShift returns shift id of a published roster, with its active
// listing, if the caller may see it: as shiftAccess allows, or, for a
// listed shift, when it is within the caller's reach. Anything else is
// 404 not_found.
func (c *call) tradeShift(id string) (roster.Shift, trade.Listing, bool, error) {
	s, err := roster.GetShift(c.ctx, c.tx, id)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	if r.Status != roster.StatusPublished {
		return roster.Shift{}, trade.Listing{}, false, errNotFound
	}
	l, listed, err := trade.ActiveFor(c.ctx, c.tx, s.ID)
	if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	if err := c.shiftAccess(s, r); errors.Is(err, errNotFound) && listed {
		me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
		if err != nil {
			return roster.Shift{}, trade.Listing{}, false, err
		}
		if ok, err := c.withinReach(me, s.UnitID); err != nil {
			return roster.Shift{}, trade.Listing{}, false, err
		} else if !ok {
			return roster.Shift{}, trade.Listing{}, false, errNotFound
		}
	} else if err != nil {
		return roster.Shift{}, trade.Listing{}, false, err
	}
	return s, l, listed, nil
}

// getTrade answers a shift's trade panel for the caller (AC-25 to AC-29).
// The holder's view rechecks the live requests first, declining any no
// longer eligible (AC-53), so it writes.
func getTrade(c *call) (int, any, error) {
	s, l, listed, err := c.tradeShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	settings, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	toggles, err := trade.TogglesFor(c.ctx, c.tx, tree, s)
	if err != nil {
		return 0, nil, err
	}
	cutoff := s.StartsAt.Add(-time.Duration(settings.TradeCutoffHours) * time.Hour)
	holder := strings.EqualFold(s.HolderID, c.principal.PersonID)
	b := tradeBody{ShiftID: s.ID, CutoffAt: cutoff.In(loc), Toggles: togglesBody(toggles), Requests: []requestBody{},
		CanRelease: holder && !listed && c.now.Before(cutoff)}
	if !listed {
		return http.StatusOK, b, nil
	}
	lb := listingOf(l, loc)
	b.Listing = &lb
	if holder {
		reviewed, err := trade.Review(c.ctx, c.tx, l.ID, c.now)
		if err != nil {
			return 0, nil, err
		}
		for _, x := range reviewed {
			rb, err := c.requestOf(x.Request, &x.Report, loc)
			if err != nil {
				return 0, nil, err
			}
			b.Requests = append(b.Requests, rb)
		}
		// The review may have unpicked the listing.
		if l, err = trade.Get(c.ctx, c.tx, l.ID); err != nil {
			return 0, nil, err
		}
		lb = listingOf(l, loc)
		return http.StatusOK, b, nil
	}
	requests, err := trade.Requests(c.ctx, c.tx, l.ID)
	if err != nil {
		return 0, nil, err
	}
	refused := false
	for _, r := range requests {
		if !strings.EqualFold(r.RequesterID, c.principal.PersonID) {
			continue
		}
		if r.State == trade.RequestRejected {
			refused = true
		}
		if r.State.Live() {
			rb, err := c.requestOf(r, nil, loc)
			if err != nil {
				return 0, nil, err
			}
			b.MyRequest = &rb
		}
	}
	report, err := trade.Preview(c.ctx, c.tx, c.principal.PersonID, l.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	rb := reportOf(report)
	b.MyReport = &rb
	b.CanRequest = l.State == trade.Open && b.MyRequest == nil && !refused && report.CanRequest() && c.now.Before(cutoff)
	return http.StatusOK, b, nil
}

// releaseBody is what a holder adds to a release (AC-26).
type releaseBody struct {
	OnTop  int    `json:"onTop"`
	Reason string `json:"reason"`
}

// releaseShift lists the caller's shift (AC-26, AC-27).
func releaseShift(c *call) (int, any, error) {
	in := c.body.(*releaseBody)
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	l, err := trade.Release(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"),
		trade.Offer{OnTop: in.OnTop, Reason: in.Reason}, c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, listingOf(l, loc), nil
}

// cancelListing cancels the caller's listing (AC-30).
func cancelListing(c *call) (int, any, error) {
	l, err := trade.Cancel(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, listingOf(l, loc), nil
}

// madeRequestBody is a new request and the caller's results (AC-28).
type madeRequestBody struct {
	Request requestBody `json:"request"`
	Report  reportBody  `json:"report"`
}

// requestListing requests a listing for the caller (AC-28). A check that
// blocks it answers 409 trade_blocked with the report.
func requestListing(c *call) (int, any, error) {
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	r, report, err := trade.MakeRequest(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	rb, err := c.requestOf(r, nil, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, madeRequestBody{Request: rb, Report: reportOf(report)}, nil
}

// withdrawRequest withdraws the caller's request (AC-28).
func withdrawRequest(c *call) (int, any, error) {
	r, err := trade.Withdraw(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	rb, err := c.requestOf(r, nil, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, rb, nil
}

// pickBody names the request a holder picks (AC-29).
type pickBody struct {
	RequestID string `json:"requestId"`
}

// pickedBody is a listing as a pick or a decision left it, and the
// results it was taken on.
type pickedBody struct {
	Listing listingBody `json:"listing"`
	Report  reportBody  `json:"report"`
}

// pickRequest picks a request of the caller's listing (AC-29). A request
// no longer eligible is declined, which commits, and answers 409
// not_eligible (AC-53).
func pickRequest(c *call) (int, any, error) {
	in := c.body.(*pickBody)
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	if err := c.mayTrade(); err != nil {
		return 0, nil, err
	}
	l, report, err := trade.Pick(c.ctx, c.tx, c.principal.PersonID, c.r.PathValue("id"), in.RequestID, c.now)
	if err != nil {
		c.keepDeclines(err)
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, pickedBody{Listing: listingOf(l, loc), Report: reportOf(report)}, nil
}

// keepDeclines commits the transaction despite err when err is a refusal
// that follows writes to keep: the declines of a recheck (AC-53) or a
// listing's expiry (AC-55).
func (c *call) keepDeclines(err error) {
	if errors.Is(err, trade.ErrNotEligible) || errors.Is(err, trade.ErrExpired) {
		c.keepOnError = true
	}
}

// withReport returns err's API error with report among its params, so the
// app shows the failing checks (AC-38, AC-41); err itself when the API
// does not know it or there is no report.
func withReport(err error, report rules.Report) error {
	ae, ok := toAPIError(err)
	if !ok || len(report.Results) == 0 {
		return err
	}
	out := *ae
	out.params = map[string]any{"report": reportOf(report)}
	return &out
}
```

- [ ] **Step 5: Write the contract and the error texts**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 0b181d6..ead7fe7 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -701,6 +701,102 @@
         }
       }
     },
+    "/shifts/{id}/trade": {
+      "get": {
+        "operationId": "getTrade",
+        "x-vein-access": "member",
+        "summary": "A published shift's trade panel for the caller (AC-25 to AC-29): when trading on it stops (cutoffAt), its toggles (AC-44), its active listing, and what the caller may do. The holder sees canRelease and, once it is listed, every live request with its rule results; the holder's view rechecks them first and declines any no longer eligible (AC-53). Anyone else sees their own live request, their own rule results (myReport, AC-25, AC-28) and canRequest. A shift is visible as getShift allows, and a listed one also to whoever has a unit whose nearest trading boundary holds it (AC-22 check 1); any other, a Draft's, one that does not exist and a malformed ID answer 404 not_found. Times are in the organisation's time zone (AC-57).",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The trade panel", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Trade" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/shifts/{id}/release": {
+      "post": {
+        "operationId": "releaseShift",
+        "x-vein-access": "member",
+        "summary": "Release the caller's published shift before its cutoff (AC-26): a listing in open, with an on-top amount where the on-top field is on and a reason where one is required (AC-44). Needs trade.participate at some unit (403 forbidden). Someone who is not the holder answers 403 not_holder; an inactive holder, 409 person_inactive; a shift whose cutoff has passed, 409 cutoff_passed; one already listed, 409 already_listed (AC-27); an on-top amount where the field is off, 422 on_top_off, or outside 0 to max, 422 on_top_invalid; a missing reason where one is required, 422 reason_required; a reason over max characters, 422 reason_invalid. A Draft's shift, one that does not exist and a malformed ID answer 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Release" } } } },
+        "responses": {
+          "201": { "description": "The listing", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Listing" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/cancel": {
+      "post": {
+        "operationId": "cancelListing",
+        "x-vein-access": "member",
+        "summary": "Cancel the caller's open or pending listing (AC-30): it moves to cancelled, its live requests are declined, and everyone involved is told. Someone who is not the shift's holder, or a vacancy, answers 403 not_holder; a listing no longer active, 409 already_decided (AC-52); one that does not exist, or a malformed ID, 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The cancelled listing", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Listing" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/requests": {
+      "post": {
+        "operationId": "requestListing",
+        "x-vein-access": "member",
+        "summary": "Request an open listing for the caller (AC-28), with their rule results. Needs trade.participate at some unit (403 forbidden). A listing no longer open answers 409 already_decided; the holder, 409 own_shift; an inactive caller, 409 person_inactive; a shift whose cutoff has passed, 409 cutoff_passed; a second live request, 409 already_requested; a person an approver rejected for it, 409 rejected_before (AC-39); a check failing at Block, 409 trade_blocked with the report in params (AC-41). A listing that does not exist, or a malformed ID, answers 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "201": { "description": "The request and the caller's results", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/MadeRequest" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/pick": {
+      "post": {
+        "operationId": "pickRequest",
+        "x-vein-access": "member",
+        "summary": "Pick a live request of the caller's open listing (AC-29): the listing moves to pending and the picked requester and the approvers are told (AC-33). Needs trade.participate at some unit (403 forbidden). The requests are rechecked first: a picked one no longer eligible is declined, which is kept, and answers 409 not_eligible (AC-53); one a check blocks, 409 trade_blocked with the report in params. Someone who is not the holder answers 403 not_holder; a vacancy, 409 wrong_kind; a listing no longer open, or a request no longer live, 409 already_decided (AC-52); a missing requestId, 400 bad_request.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Pick" } } } },
+        "responses": {
+          "200": { "description": "The pending listing and the picked request's results", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Picked" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/requests/{id}/withdraw": {
+      "post": {
+        "operationId": "withdrawRequest",
+        "x-vein-access": "member",
+        "summary": "Withdraw the caller's live request before an approver decides it (AC-28): a picked request's listing returns to open, and the holder is told. Someone else's request answers 403 not_requester; one no longer live, 409 already_decided (AC-52); one that does not exist, or a malformed ID, 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The withdrawn request", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/TradeRequest" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/my-shifts": {
       "get": {
         "operationId": "listMyShifts",
@@ -1319,6 +1415,117 @@
           }
         ]
       },
+      "RuleResult": {
+        "type": "object",
+        "required": ["rule", "side", "severity", "passed"],
+        "description": "One rule's result (AC-42): a failure gives the limit and the actual value, in what measure counts; an eligibility failure names its check in detail and its membership in unitId.",
+        "properties": {
+          "rule": { "type": "string", "enum": ["eligibility", "overlap", "cutoff", "rest", "duty", "week", "days", "type_quota", "trade_quota"] },
+          "side": { "type": "string", "enum": ["taker", "holder"] },
+          "severity": { "$ref": "#/components/schemas/RuleSeverity" },
+          "passed": { "type": "boolean" },
+          "measure": { "type": "string", "enum": ["minutes", "count"] },
+          "limit": { "type": "string" },
+          "actual": { "type": "string" },
+          "detail": { "type": "string" },
+          "unitId": { "type": "string", "format": "uuid" }
+        }
+      },
+      "Report": {
+        "type": "object",
+        "required": ["outcome", "results"],
+        "description": "Every result of one check, and their outcome: pass, warn, override (needs an override) or block (AC-29, AC-41)",
+        "properties": {
+          "outcome": { "type": "string", "enum": ["pass", "warn", "override", "block"] },
+          "results": { "type": "array", "items": { "$ref": "#/components/schemas/RuleResult" } }
+        }
+      },
+      "ListingKind": {
+        "type": "string",
+        "enum": ["release", "vacancy"]
+      },
+      "ListingState": {
+        "type": "string",
+        "enum": ["open", "pending", "approved", "cancelled", "expired"]
+      },
+      "Listing": {
+        "type": "object",
+        "required": ["id", "shiftId", "kind", "state", "listedBy", "createdAt"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "shiftId": { "type": "string", "format": "uuid" },
+          "kind": { "$ref": "#/components/schemas/ListingKind" },
+          "state": { "$ref": "#/components/schemas/ListingState" },
+          "listedBy": { "type": "string", "format": "uuid" },
+          "onTop": { "type": "integer", "minimum": 1, "maximum": 100000, "description": "Baht on top of the shift's pay; absent for none" },
+          "reason": { "type": "string" },
+          "pickedRequestId": { "type": "string", "format": "uuid" },
+          "createdAt": { "type": "string", "format": "date-time" },
+          "closedAt": { "type": "string", "format": "date-time" }
+        }
+      },
+      "RequestState": {
+        "type": "string",
+        "enum": ["active", "picked", "approved", "withdrawn", "rejected", "declined"]
+      },
+      "TradeRequest": {
+        "type": "object",
+        "required": ["id", "listingId", "requester", "state", "createdAt"],
+        "description": "One request; reason is why it was rejected or declined: an approver's words, or listing_cancelled, listing_expired, listing_taken, not_eligible, requester_inactive, shift_changed or holder_inactive",
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "listingId": { "type": "string", "format": "uuid" },
+          "requester": { "$ref": "#/components/schemas/Holder" },
+          "state": { "$ref": "#/components/schemas/RequestState" },
+          "reason": { "type": "string" },
+          "createdAt": { "type": "string", "format": "date-time" },
+          "report": { "$ref": "#/components/schemas/Report" }
+        }
+      },
+      "Toggles": {
+        "type": "object",
+        "required": ["reasonRequired", "onTop"],
+        "properties": { "reasonRequired": { "type": "boolean" }, "onTop": { "type": "boolean" } }
+      },
+      "Trade": {
+        "type": "object",
+        "required": ["shiftId", "cutoffAt", "toggles", "canRelease", "canRequest", "requests"],
+        "properties": {
+          "shiftId": { "type": "string", "format": "uuid" },
+          "cutoffAt": { "type": "string", "format": "date-time" },
+          "toggles": { "$ref": "#/components/schemas/Toggles" },
+          "canRelease": { "type": "boolean" },
+          "listing": { "$ref": "#/components/schemas/Listing" },
+          "canRequest": { "type": "boolean" },
+          "myRequest": { "$ref": "#/components/schemas/TradeRequest" },
+          "myReport": { "$ref": "#/components/schemas/Report" },
+          "requests": { "type": "array", "items": { "$ref": "#/components/schemas/TradeRequest" } }
+        }
+      },
+      "Release": {
+        "type": "object",
+        "additionalProperties": false,
+        "properties": {
+          "onTop": { "type": "integer", "minimum": 0, "maximum": 100000 },
+          "reason": { "type": "string", "maxLength": 500 }
+        }
+      },
+      "MadeRequest": {
+        "type": "object",
+        "required": ["request", "report"],
+        "properties": { "request": { "$ref": "#/components/schemas/TradeRequest" }, "report": { "$ref": "#/components/schemas/Report" } }
+      },
+      "Pick": {
+        "type": "object",
+        "required": ["requestId"],
+        "additionalProperties": false,
+        "properties": { "requestId": { "type": "string", "format": "uuid" } }
+      },
+      "Picked": {
+        "type": "object",
+        "required": ["listing", "report"],
+        "properties": { "listing": { "$ref": "#/components/schemas/Listing" }, "report": { "$ref": "#/components/schemas/Report" } }
+      },
       "Notification": {
         "type": "object",
         "required": ["id", "kind", "createdAt", "read"],
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 9dc28e2..2d66f11 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -242,7 +242,22 @@
     "rule_defaults_invalid": "Pick the Nursing or the Medicine defaults.",
     "rule_locked": "A unit above has locked this rule, so it cannot be changed here.",
     "rule_field_invalid": "The rule's {{field}} is missing, or this rule does not take it.",
-    "line_channel_invalid": "Check the channel ID (6 to 20 digits), the secret (32 characters, 0 to 9 and a to f) and the access token, as LINE shows them."
+    "line_channel_invalid": "Check the channel ID (6 to 20 digits), the secret (32 characters, 0 to 9 and a to f) and the access token, as LINE shows them.",
+    "not_holder": "Only the person who holds this shift can do this.",
+    "not_requester": "Only the person who made this request can do this.",
+    "cutoff_passed": "Trading on this shift has stopped: its cutoff has passed.",
+    "already_listed": "This shift is already listed.",
+    "on_top_off": "On-top amounts are switched off for this shift.",
+    "on_top_invalid": "An on-top amount is a whole number of baht from 0 to {{max}}.",
+    "reason_required": "Please give a reason.",
+    "reason_invalid": "A reason has at most {{max}} characters.",
+    "own_shift": "You already hold this shift.",
+    "already_requested": "You have already requested this shift.",
+    "rejected_before": "An approver turned down your request for this listing, so you cannot request it again.",
+    "trade_blocked": "A rule does not allow this trade. See the checks below.",
+    "not_eligible": "This request is no longer eligible and has been declined.",
+    "already_decided": "Someone else got there first. The view has been refreshed.",
+    "wrong_kind": "This cannot be done on a vacancy."
   },
   "admin": {
     "title": "Set up your hospital",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 0e622f0..927379d 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -241,7 +241,22 @@
     "rule_defaults_invalid": "โปรดเลือกค่าเริ่มต้นของพยาบาลหรือแพทย์",
     "rule_locked": "หน่วยงานระดับบนล็อกกฎนี้ไว้ จึงแก้ไขที่นี่ไม่ได้",
     "rule_field_invalid": "ไม่มีค่า {{field}} ของกฎ หรือกฎนี้ไม่ใช้ค่านี้",
-    "line_channel_invalid": "โปรดตรวจสอบรหัสช่อง (ตัวเลข 6 ถึง 20 หลัก) secret (32 ตัวอักษร 0 ถึง 9 และ a ถึง f) และ access token ตามที่ LINE แสดง"
+    "line_channel_invalid": "โปรดตรวจสอบรหัสช่อง (ตัวเลข 6 ถึง 20 หลัก) secret (32 ตัวอักษร 0 ถึง 9 และ a ถึง f) และ access token ตามที่ LINE แสดง",
+    "not_holder": "ทำได้เฉพาะผู้ที่ถือเวรนี้เท่านั้น",
+    "not_requester": "ทำได้เฉพาะผู้ที่ส่งคำขอนี้เท่านั้น",
+    "cutoff_passed": "เวรนี้เลยเวลาปิดรับการแลกแล้ว",
+    "already_listed": "เวรนี้ประกาศแลกอยู่แล้ว",
+    "on_top_off": "เวรนี้ปิดการเสนอเงินเพิ่ม",
+    "on_top_invalid": "เงินเพิ่มต้องเป็นจำนวนเต็ม 0 ถึง {{max}} บาท",
+    "reason_required": "โปรดระบุเหตุผล",
+    "reason_invalid": "เหตุผลยาวได้ไม่เกิน {{max}} ตัวอักษร",
+    "own_shift": "คุณถือเวรนี้อยู่แล้ว",
+    "already_requested": "คุณขอเวรนี้ไปแล้ว",
+    "rejected_before": "ผู้อนุมัติปฏิเสธคำขอของคุณสำหรับประกาศนี้แล้ว จึงขอซ้ำไม่ได้",
+    "trade_blocked": "กฎไม่อนุญาตให้แลกเวรนี้ ดูผลการตรวจด้านล่าง",
+    "not_eligible": "คำขอนี้ไม่ผ่านเงื่อนไขแล้ว และถูกปฏิเสธ",
+    "already_decided": "มีผู้ดำเนินการก่อนแล้ว หน้าจอแสดงข้อมูลล่าสุดแล้ว",
+    "wrong_kind": "ทำรายการนี้กับเวรว่างไม่ได้"
   },
   "admin": {
     "title": "ตั้งค่าโรงพยาบาล",
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`. Edit `openapi.json` by hand, as the diff shows: Prettier would reflow it.

- [ ] **Step 6: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/httpapi
# then in src/web:
pnpm check:api && pnpm typecheck && pnpm test
```

Expected: `gofmt` prints nothing and every command exits 0. `TestRoutesMatchTheContract`, `TestAC58EveryRouteChecksAccess` and `TestEveryErrorCodeHasATextInBothLanguages` pass with the new routes and codes.

- [ ] **Step 7: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/trades.go \
  src/server/internal/httpapi/trades_test.go \
  src/server/internal/trade/preview.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: release, request and pick over the API"
```

---

### Task 11: Decide trades over the API (AC-32, AC-33, AC-36 to AC-40, AC-55, AC-58)

Seven `permitted` routes for approvers (D3, D16, D17).

- `GET /approvals` (`trade.Queue`): the queue, soonest first, under
  `trade.approve` anywhere.
- `GET /listings/{id}/decision`, `POST /listings/{id}/approve` and
  `POST /listings/{id}/reject`, under `trade.approve` at the shift's
  unit. The decision rechecks every live request and says whether the
  caller may override; a party gets `approver_conflict`.
- `POST /units/{id}/vacancies` under `vacancy.post` at the unit.
- `GET /shifts/{id}/candidates` and `POST /shifts/{id}/reassign` under
  `shift.reassign` at the shift's unit; the access check runs before the
  body is validated.
- New error codes: `approver_conflict`, `expired` (committed, D8),
  `override_required`, `override_not_allowed`, `roster_not_published`,
  `shift_type_not_here`, `not_urgent`, `shift_started`.
- The 403 sweep gains a case for each route, with a listing to aim at
  (`rbacOrg.listing`).

**Files:**
- Create: `src/server/internal/httpapi/decisions.go`, `src/server/internal/trade/queue.go`
- Modify: `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)
- Test: `src/server/internal/httpapi/admin_qa_helpers_test.go`, `src/server/internal/httpapi/decisions_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/httpapi/admin_qa_helpers_test.go`:

```diff
diff --git a/src/server/internal/httpapi/admin_qa_helpers_test.go b/src/server/internal/httpapi/admin_qa_helpers_test.go
index ac36d85..66cc428 100644
--- a/src/server/internal/httpapi/admin_qa_helpers_test.go
+++ b/src/server/internal/httpapi/admin_qa_helpers_test.go
@@ -76,6 +76,19 @@ func (o rbacOrg) shift(p people.Person) string {
 	return id
 }
 
+// listing commits an open listing of a new shift of person p, as shift
+// makes it, and returns the listing's ID.
+func (o rbacOrg) listing(p people.Person) string {
+	o.t.Helper()
+	shift := o.shift(p)
+	var id string
+	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
+		return tx.QueryRow(context.Background(), `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)
+			RETURNING id::text`, shift, p.ID).Scan(&id)
+	})
+	return id
+}
+
 // draft commits Ward 5A's roster for next month, a Draft unless it was
 // published, and returns its ID.
 func (o rbacOrg) draft() string {
```

Create `src/server/internal/httpapi/decisions_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// listed releases holder's shift over the API, has requester request it
// and the holder pick it, and returns the listing and the request.
func (tr trading) listed(t *testing.T, holder *client, shiftID string, requester *client) (listingBody, requestBody) {
	t.Helper()
	l := decodeBody[listingBody](t, holder.mustDo(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{},
		http.StatusCreated))
	made := decodeBody[madeRequestBody](t, requester.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil,
		http.StatusCreated))
	holder.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": made.Request.ID}, http.StatusOK)
	return l, made.Request
}

// AC-33 to AC-39 over the API: the approvals queue, the decision, an
// approval and a rejection.
func TestAC33AC39DecideTradesOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	t.Run("AC-33/the pending trade is in Surgery's approver's queue", func(t *testing.T) {
		got := decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK))
		if len(got.Approvals) != 1 || got.Approvals[0].Listing.ID != l.ID || got.Approvals[0].Picked == nil ||
			got.Approvals[0].Picked.Name != "Cat" || got.Approvals[0].Shift.Holder.Name != "Ann" {
			t.Errorf("approvals = %+v", got.Approvals)
		}
		expectError(t, tr.annC.do(http.MethodGet, "/api/v1/approvals", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-36/the decision shows the picked request rechecked", func(t *testing.T) {
		got := decodeBody[decisionBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if len(got.Requests) != 1 || got.Requests[0].ID != cat.ID || got.Requests[0].Report == nil ||
			got.Requests[0].Report.Outcome != "pass" || got.MayOverride {
			t.Errorf("decision = %+v", got)
		}
	})
	t.Run("AC-36/the approver approves: Cat holds the shift", func(t *testing.T) {
		got := decodeBody[pickedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
			map[string]string{"requestId": cat.ID}, http.StatusOK))
		if got.Listing.State != "approved" {
			t.Errorf("approve = %+v", got)
		}
		shift := decodeBody[veinDetailBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusOK))
		if shift.Holder == nil || shift.Holder.ID != tr.cat.ID || shift.Status != veinTraded {
			t.Errorf("shift = %+v, want Cat's, traded", shift.veinBody)
		}
	})
	t.Run("AC-52/a second approval finds it decided", func(t *testing.T) {
		expectError(t, tr.approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusConflict, "already_decided")
	})
	second, dee := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	t.Run("AC-39/the approver rejects with a reason, and Dee cannot ask again", func(t *testing.T) {
		got := decodeBody[listingBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+second.ID+"/reject",
			map[string]string{"requestId": dee.ID, "reason": "Dee is needed in Surgery"}, http.StatusOK))
		if got.State != "open" {
			t.Errorf("reject = %+v", got)
		}
		expectError(t, tr.deeC.do(http.MethodPost, "/api/v1/listings/"+second.ID+"/requests", nil), http.StatusConflict, "rejected_before")
	})
}

// AC-32, AC-40 and AC-55 over the API: a vacancy posted and approved, a
// decision after the cutoff, and an emergency reassignment.
func TestAC32AC40AC55VacanciesExpiryAndReassignmentOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	late := tr.addShift(t, tr.ann, tr.morning, 25)
	t.Run("AC-32/the approver posts a vacancy, and approving a request fills it", func(t *testing.T) {
		posted := decodeBody[postedBody](t, tr.approver.mustDo(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Date(20), "shiftTypeId": tr.morning.ID}, http.StatusCreated))
		if posted.Listing.Kind != "vacancy" || posted.Shift.Status != veinVacancy || posted.Shift.MinRankID != tr.track.Ranks[0].ID {
			t.Fatalf("posted = %+v", posted)
		}
		made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/requests", nil,
			http.StatusCreated))
		tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+posted.Listing.ID+"/approve",
			map[string]string{"requestId": made.Request.ID}, http.StatusOK)
		shift := decodeBody[veinDetailBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/shifts/"+posted.Shift.ID, nil, http.StatusOK))
		if shift.Holder == nil || shift.Holder.ID != tr.cat.ID {
			t.Errorf("vacancy = %+v, want Cat's", shift.veinBody)
		}
	})
	t.Run("AC-32/a staff member cannot post a vacancy", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodPost, "/api/v1/units/"+tr.ward.ID+"/vacancies",
			map[string]string{"date": tr.month.Date(21), "shiftTypeId": tr.morning.ID}), http.StatusForbidden, "forbidden")
	})
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	// The clock moves to 20:00 on the 9th in Bangkok: Ann's morning on the
	// 10th is inside its 24-hour cutoff.
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	day := func(d, hh int) time.Time { return time.Date(tr.month.Year, tr.month.Month, d, hh, 0, 0, 0, loc) }
	tr.clock.advance(day(9, 20).Sub(tr.clock.Now()))
	// Sessions do not last five weeks: a second approver at Surgery signs
	// in now.
	paula := tr.addPerson(t, "P0009", "Paula", tr.ward.ID)
	tr.assign(t, paula.ID, tr.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
	approver := tr.signedIn(t, paula)
	t.Run("AC-55/an approval after the cutoff fails as expired, and the listing expires", func(t *testing.T) {
		expectError(t, approver.do(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}),
			http.StatusConflict, "expired")
		got := decodeBody[decisionBody](t, approver.mustDo(http.MethodGet, "/api/v1/listings/"+l.ID+"/decision", nil, http.StatusOK))
		if got.Listing.State != "expired" {
			t.Errorf("listing = %+v, want expired", got.Listing)
		}
	})
	t.Run("AC-40/inside the cutoff the approver reassigns the shift from the candidates", func(t *testing.T) {
		expectError(t, approver.do(http.MethodGet, "/api/v1/shifts/"+late.ID+"/candidates", nil), http.StatusConflict, "not_urgent")
		got := decodeBody[candidatesBody](t, approver.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID+"/candidates", nil,
			http.StatusOK))
		found := false
		for _, c := range got.Candidates {
			if c.Person.ID == tr.dee.ID {
				found = c.Report.Outcome == "pass"
			}
			if c.Person.ID == tr.ann.ID {
				t.Errorf("Ann, the holder, is a candidate")
			}
		}
		if !found {
			t.Errorf("candidates = %+v, want Dee with ✅", got.Candidates)
		}
		expectError(t, approver.do(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
			map[string]string{"personId": tr.dee.ID}), http.StatusUnprocessableEntity, "reason_required")
		done := decodeBody[reassignedBody](t, approver.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
			map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK))
		if done.Shift.Holder == nil || done.Shift.Holder.ID != tr.dee.ID || done.Shift.Status != veinTraded {
			t.Errorf("reassigned = %+v", done)
		}
	})
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 9b4685b..f58625f 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -462,6 +462,18 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				if method == http.MethodPut {
 					body = `{"severity":"block","limit":600}`
 				}
+			case "GET /approvals":
+			case "GET /listings/{id}/decision":
+				full = strings.ReplaceAll(full, "{id}", a.listing(target))
+			case "POST /listings/{id}/approve", "POST /listings/{id}/reject":
+				full, body = strings.ReplaceAll(full, "{id}", a.listing(target)), `{"requestId":"`+target.ID+`"}`
+			case "POST /units/{id}/vacancies":
+				full = strings.ReplaceAll(full, "{id}", a.ward.ID)
+				body = `{"date":"` + nextMonth(t) + `-01","shiftTypeId":"` + a.shiftType() + `"}`
+			case "GET /shifts/{id}/candidates":
+				full = strings.ReplaceAll(full, "{id}", a.shift(target))
+			case "POST /shifts/{id}/reassign":
+				full, body = strings.ReplaceAll(full, "{id}", a.shift(target)), `{"personId":"`+target.ID+`","reason":"probe"}`
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/httpapi
```

Expected: `go vet` fails: `undefined: approvalsBody`, `undefined: decisionBody`, `undefined: postedBody`.

- [ ] **Step 3: Read the approvals queue**

Create `src/server/internal/trade/queue.go`:

```go
package trade

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// Queue returns the listings awaiting a decision that are routed to
// approver approverID (AC-18's approvals queue, AC-33, AC-34): each
// pending release whose routing, leaving out its holder and its picked
// requester, reaches them, and each open vacancy with a live request whose
// routing does. Soonest shift first.
func Queue(ctx context.Context, tx pgx.Tx, approverID string) ([]Listing, error) {
	if err := db.CheckID(approverID); err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT l.id::text, l.shift_id::text, l.kind, l.listed_by::text, coalesce(l.on_top, 0), coalesce(l.reason, ''), l.state,
		       coalesce(l.picked_request_id::text, ''), l.created_at, l.closed_at,
		       s.unit_id::text, coalesce(s.holder_id::text, ''), coalesce(r.requester_id::text, '')
		FROM listings l
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		LEFT JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
		WHERE l.state = 'pending'
		   OR (l.kind = 'vacancy' AND l.state = 'open' AND EXISTS (
		       SELECT 1 FROM trade_requests q WHERE q.listing_id = l.id AND q.state = 'active'))
		ORDER BY s.starts_at, l.id`)
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	type due struct {
		l                         Listing
		unitID, holder, requester string
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		var closed *time.Time // an active listing has none
		err := row.Scan(&d.l.ID, &d.l.ShiftID, &d.l.Kind, &d.l.ListedBy, &d.l.OnTop, &d.l.Reason, &d.l.State, &d.l.PickedRequestID,
			&d.l.CreatedAt, &closed, &d.unitID, &d.holder, &d.requester)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("queue: %w", err)
	}
	if len(all) == 0 {
		return nil, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return nil, err
	}
	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
	if err != nil {
		return nil, err
	}
	var out []Listing
	for _, d := range all {
		to, err := Route(tree, holders, d.unitID, d.holder, d.requester)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, approverID) }) {
			out = append(out, d.l)
		}
	}
	return out, nil
}
```

- [ ] **Step 4: Write the handlers, the routes and their errors**

Create `src/server/internal/httpapi/decisions.go`:

```go
package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// approvalBody is one listing of the approvals queue (AC-18, AC-33): the
// listing, its shift, and, for a release, the picked requester; for a
// vacancy, how many people requested it.
type approvalBody struct {
	Listing  listingBody `json:"listing"`
	Shift    veinBody    `json:"shift"`
	Picked   *holderBody `json:"picked,omitempty"`
	Requests int         `json:"requests"`
}

// approvalsBody is the caller's approvals queue, soonest shift first.
type approvalsBody struct {
	TimeZone  string         `json:"timeZone"`
	Approvals []approvalBody `json:"approvals"`
}

// listShift returns shift id as the listing views show it, with its
// holder's name.
func (c *call) listShift(s roster.Shift, loc *time.Location) (veinBody, error) {
	name := ""
	if s.HolderID != "" {
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return veinBody{}, err
		}
		name = p.Name
	}
	return veinOf(roster.Listed{Shift: s, HolderName: name}, loc), nil
}

// listApprovals answers the listings routed to the caller for a decision
// (AC-18, AC-33, AC-34). It needs trade.approve at some unit.
func listApprovals(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	queue, err := trade.Queue(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	b := approvalsBody{TimeZone: loc.String(), Approvals: []approvalBody{}}
	for _, l := range queue {
		s, err := roster.GetShift(c.ctx, c.tx, l.ShiftID)
		if err != nil {
			return 0, nil, err
		}
		vb, err := c.listShift(s, loc)
		if err != nil {
			return 0, nil, err
		}
		a := approvalBody{Listing: listingOf(l, loc), Shift: vb}
		requests, err := trade.Requests(c.ctx, c.tx, l.ID)
		if err != nil {
			return 0, nil, err
		}
		for _, r := range requests {
			if r.State.Live() {
				a.Requests++
			}
			if r.ID == l.PickedRequestID {
				p, err := people.Get(c.ctx, c.tx, r.RequesterID)
				if err != nil {
					return 0, nil, err
				}
				a.Picked = &holderBody{ID: p.ID, Name: p.Name}
			}
		}
		b.Approvals = append(b.Approvals, a)
	}
	return http.StatusOK, b, nil
}

// decidedListing returns listing id and its shift, once the caller is
// authorized at the shift's unit.
func (c *call) decidedListing(id string) (trade.Listing, roster.Shift, error) {
	l, err := trade.Get(c.ctx, c.tx, id)
	if err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	s, err := roster.GetShift(c.ctx, c.tx, l.ShiftID)
	if err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return trade.Listing{}, roster.Shift{}, err
	}
	return l, s, nil
}

// mayOverride reports whether the caller holds rule.override at unit
// unitID (AC-37, AC-40).
func (c *call) mayOverride(unitID string) (bool, error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	return c.grants.Allows(tree, rbac.OverrideRule, strings.ToLower(unitID))
}

// decisionBody is a listing as its approver decides it (AC-36 to AC-39):
// the requests to decide, each rechecked now, with its results, whether
// the caller may override, and when the cutoff is.
type decisionBody struct {
	Listing     listingBody   `json:"listing"`
	Shift       veinBody      `json:"shift"`
	CutoffAt    time.Time     `json:"cutoffAt"`
	MayOverride bool          `json:"mayOverride"`
	Requests    []requestBody `json:"requests"`
}

// getDecision answers a listing for an approver to decide: a pending
// release's picked request, or an open vacancy's live requests, each
// rechecked, declining any no longer eligible (AC-53), so it writes. It
// needs trade.approve at the shift's unit; a party to the trade answers
// 403 approver_conflict (AC-34).
func getDecision(c *call) (int, any, error) {
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if strings.EqualFold(s.HolderID, c.principal.PersonID) {
		return 0, nil, trade.ErrConflict
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	reviewed, err := trade.Review(c.ctx, c.tx, l.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	if l, err = trade.Get(c.ctx, c.tx, l.ID); err != nil {
		return 0, nil, err
	}
	settings, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	vb, err := c.listShift(s, loc)
	if err != nil {
		return 0, nil, err
	}
	b := decisionBody{Listing: listingOf(l, loc), Shift: vb, MayOverride: may, Requests: []requestBody{},
		CutoffAt: s.StartsAt.Add(-time.Duration(settings.TradeCutoffHours) * time.Hour).In(loc)}
	for _, x := range reviewed {
		if l.Kind == trade.KindRelease && x.Request.ID != l.PickedRequestID {
			continue
		}
		if strings.EqualFold(x.Request.RequesterID, c.principal.PersonID) {
			if l.Kind == trade.KindRelease {
				return 0, nil, trade.ErrConflict
			}
			continue
		}
		rb, err := c.requestOf(x.Request, &x.Report, loc)
		if err != nil {
			return 0, nil, err
		}
		b.Requests = append(b.Requests, rb)
	}
	return http.StatusOK, b, nil
}

// approveBody is an approval (AC-36, AC-37).
type approveBody struct {
	RequestID string `json:"requestId"`
	Override  bool   `json:"override"`
	Reason    string `json:"reason"`
}

// approveListing approves a request (AC-32, AC-36, AC-37). It needs
// trade.approve at the shift's unit, and rule.override there to override.
func approveListing(c *call) (int, any, error) {
	in := c.body.(*approveBody)
	l, s, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	l, report, err := trade.Approve(c.ctx, c.tx, c.principal.PersonID, l.ID, in.RequestID,
		trade.Decision{Override: in.Override, MayOverride: may, Reason: in.Reason}, c.now)
	if err != nil {
		c.keepDeclines(err)
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, pickedBody{Listing: listingOf(l, loc), Report: reportOf(report)}, nil
}

// rejectBody is a rejection, with an optional reason (AC-39).
type rejectBody struct {
	RequestID string `json:"requestId"`
	Reason    string `json:"reason"`
}

// rejectListing rejects a pending listing's picked request (AC-39). It
// needs trade.approve at the shift's unit.
func rejectListing(c *call) (int, any, error) {
	in := c.body.(*rejectBody)
	l, _, err := c.decidedListing(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.RequestID == "" {
		return 0, nil, errBadRequest
	}
	if l, err = trade.Reject(c.ctx, c.tx, c.principal.PersonID, l.ID, in.RequestID, in.Reason, c.now); err != nil {
		c.keepDeclines(err)
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, listingOf(l, loc), nil
}

// vacancyBody is a vacancy to post (AC-32): its date, type and minimum
// rank, the track's lowest when left out.
type vacancyBody struct {
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	MinRankID   string `json:"minRankId"`
}

// postedBody is a posted vacancy: its listing and its shift.
type postedBody struct {
	Listing listingBody `json:"listing"`
	Shift   veinBody    `json:"shift"`
}

// postVacancy posts a vacancy at a unit (AC-32). It needs vacancy.post at
// the unit.
func postVacancy(c *call) (int, any, error) {
	in := c.body.(*vacancyBody)
	unitID := c.r.PathValue("id")
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	if in.ShiftTypeID == "" {
		return 0, nil, errBadRequest
	}
	l, s, err := trade.PostVacancy(c.ctx, c.tx, c.principal.PersonID,
		trade.Vacancy{UnitID: unitID, Date: in.Date, TypeID: in.ShiftTypeID, MinRankID: in.MinRankID}, c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, postedBody{Listing: listingOf(l, loc), Shift: veinOf(roster.Listed{Shift: s}, loc)}, nil
}

// candidateBody is a person a shift may be reassigned to, with their
// results (AC-40).
type candidateBody struct {
	Person holderBody `json:"person"`
	Report reportBody `json:"report"`
}

// candidatesBody is a shift's candidates, best first, and whether the
// caller may override a failing check.
type candidatesBody struct {
	MayOverride bool            `json:"mayOverride"`
	Candidates  []candidateBody `json:"candidates"`
}

// urgentShift returns shift id once the caller is authorized at its unit.
func (c *call) urgentShift(id string) (roster.Shift, error) {
	s, err := roster.GetShift(c.ctx, c.tx, id)
	if err != nil {
		return roster.Shift{}, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return roster.Shift{}, err
	}
	return s, nil
}

// listCandidates answers who a shift inside its cutoff may be reassigned
// to (AC-40). It needs shift.reassign at the shift's unit.
func listCandidates(c *call) (int, any, error) {
	s, err := c.urgentShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	cs, err := trade.Candidates(c.ctx, c.tx, s.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	b := candidatesBody{MayOverride: may, Candidates: make([]candidateBody, 0, len(cs))}
	for _, x := range cs {
		b.Candidates = append(b.Candidates, candidateBody{Person: holderBody{ID: x.Person.ID, Name: x.Person.Name},
			Report: reportOf(x.Report)})
	}
	return http.StatusOK, b, nil
}

// reassignBody is an emergency reassignment (AC-40).
type reassignBody struct {
	PersonID string `json:"personId"`
	Reason   string `json:"reason"`
	Override bool   `json:"override"`
}

// reassignedBody is a reassigned shift and the results it was given on.
type reassignedBody struct {
	Shift  veinBody   `json:"shift"`
	Report reportBody `json:"report"`
}

// reassignShift reassigns a shift inside its cutoff (AC-40). It needs
// shift.reassign at the shift's unit, and rule.override there for any
// failing check.
func reassignShift(c *call) (int, any, error) {
	in := c.body.(*reassignBody)
	s, err := c.urgentShift(c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if in.PersonID == "" {
		return 0, nil, errBadRequest
	}
	may, err := c.mayOverride(s.UnitID)
	if err != nil {
		return 0, nil, err
	}
	s, report, err := trade.Reassign(c.ctx, c.tx, c.principal.PersonID, s.ID, in.PersonID,
		trade.Decision{Override: in.Override, MayOverride: may, Reason: in.Reason}, c.now)
	if err != nil {
		return 0, nil, withReport(err, report)
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	vb, err := c.listShift(s, loc)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, reassignedBody{Shift: vb, Report: reportOf(report)}, nil
}
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 46fc97e..ba034a6 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -142,6 +142,14 @@ var refusals = []refusal{
 	{trade.ErrNotEligible, &apiError{status: http.StatusConflict, code: "not_eligible"}},
 	{trade.ErrAlreadyDecided, &apiError{status: http.StatusConflict, code: "already_decided"}},
 	{trade.ErrWrongKind, &apiError{status: http.StatusConflict, code: "wrong_kind"}},
+	{trade.ErrConflict, &apiError{status: http.StatusForbidden, code: "approver_conflict"}},
+	{trade.ErrExpired, &apiError{status: http.StatusConflict, code: "expired"}},
+	{trade.ErrOverrideRequired, &apiError{status: http.StatusConflict, code: "override_required"}},
+	{trade.ErrOverrideNotAllowed, &apiError{status: http.StatusForbidden, code: "override_not_allowed"}},
+	{trade.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
+	{trade.ErrTypeElsewhere, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
+	{trade.ErrNotUrgent, &apiError{status: http.StatusConflict, code: "not_urgent"}},
+	{trade.ErrStarted, &apiError{status: http.StatusConflict, code: "shift_started"}},
 	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 5be810a..35d3361 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -74,6 +74,17 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/listings/{id}/requests", access: member, handle: requestListing},
 	{method: http.MethodPost, path: "/api/v1/listings/{id}/pick", access: member, body: bodyOf[pickBody], handle: pickRequest},
 	{method: http.MethodPost, path: "/api/v1/requests/{id}/withdraw", access: member, handle: withdrawRequest},
+	{method: http.MethodGet, path: "/api/v1/approvals", access: permitted, perm: rbac.ApproveTrade, handle: listApprovals},
+	{method: http.MethodGet, path: "/api/v1/listings/{id}/decision", access: permitted, perm: rbac.ApproveTrade, handle: getDecision},
+	{method: http.MethodPost, path: "/api/v1/listings/{id}/approve", access: permitted, perm: rbac.ApproveTrade,
+		body: bodyOf[approveBody], handle: approveListing},
+	{method: http.MethodPost, path: "/api/v1/listings/{id}/reject", access: permitted, perm: rbac.ApproveTrade,
+		body: bodyOf[rejectBody], handle: rejectListing},
+	{method: http.MethodPost, path: "/api/v1/units/{id}/vacancies", access: permitted, perm: rbac.PostVacancy,
+		body: bodyOf[vacancyBody], handle: postVacancy},
+	{method: http.MethodGet, path: "/api/v1/shifts/{id}/candidates", access: permitted, perm: rbac.ReassignShift, handle: listCandidates},
+	{method: http.MethodPost, path: "/api/v1/shifts/{id}/reassign", access: permitted, perm: rbac.ReassignShift,
+		body: bodyOf[reassignBody], handle: reassignShift},
 	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
 	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
```

- [ ] **Step 5: Write the contract and the error texts**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index ead7fe7..76d7535 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -797,6 +797,130 @@
         }
       }
     },
+    "/approvals": {
+      "get": {
+        "operationId": "listApprovals",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "trade.approve",
+        "summary": "The caller's approvals queue (AC-18, AC-33, AC-34): each pending release whose routing, leaving out its holder and its picked requester, reaches the caller, and each open vacancy with a live request whose routing does, soonest shift first. Needs trade.approve at some unit (403 forbidden). Times are in the organisation's time zone (AC-57).",
+        "responses": {
+          "200": { "description": "The queue", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Approvals" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/decision": {
+      "get": {
+        "operationId": "getDecision",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "trade.approve",
+        "summary": "A listing as its approver decides it (AC-36 to AC-39): a pending release's picked request, or an open vacancy's live requests but the caller's own, each rechecked now with its results, declining any no longer eligible, which is kept (AC-53); whether the caller may override (rule.override at the shift's unit); and when the cutoff is. Needs trade.approve at the shift's unit (403 forbidden); the shift's holder or the picked requester answers 403 approver_conflict (AC-34). A listing that does not exist, or a malformed ID, answers 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The decision", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Decision" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/approve": {
+      "post": {
+        "operationId": "approveListing",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "trade.approve",
+        "summary": "Approve a pending release's picked request, or an open vacancy's request (AC-32, AC-36): every check runs again; the taker holds the shift, the listing is approved, the other requests are declined, the decision is kept with its results, and the parties, the declined and the taker's home approvers are told (AC-35). Needs trade.approve at the shift's unit (403 forbidden). A check failing at Block answers 409 trade_blocked (AC-38), and one at Override without override 409 override_required, without rule.override at the shift's unit 403 override_not_allowed, without a reason 422 reason_required (AC-37), each with the report in params. A party answers 403 approver_conflict (AC-34); a request no longer eligible is declined, which is kept, 409 not_eligible (AC-53); a listing decided already, or a request not the one to decide, 409 already_decided (AC-52); past the cutoff the listing expires, which is kept, 409 expired (AC-55); a missing requestId, 400 bad_request.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Approve" } } } },
+        "responses": {
+          "200": { "description": "The approved listing and its results", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Picked" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/listings/{id}/reject": {
+      "post": {
+        "operationId": "rejectListing",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "trade.approve",
+        "summary": "Reject a pending release's picked request, with an optional reason (AC-39): the listing returns to open, the other requests stay active, the rejected person cannot request the listing again, and they and the holder are told. Needs trade.approve at the shift's unit (403 forbidden). A vacancy answers 409 wrong_kind; a party, 403 approver_conflict; a listing not pending, 409 already_decided; past the cutoff, 409 expired, the expiry kept; a reason over 500 characters, 422 reason_invalid; a missing requestId, 400 bad_request.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Reject" } } } },
+        "responses": {
+          "200": { "description": "The listing, open again", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Listing" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/units/{id}/vacancies": {
+      "post": {
+        "operationId": "postVacancy",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "vacancy.post",
+        "summary": "Post an unassigned shift at a unit, listed open (AC-32): its date, its type, whose track it takes (AC-15), and its minimum rank, the track's lowest when left out. Needs vacancy.post at the unit (403 forbidden). A month whose roster is not published answers 409 roster_not_published; a shift whose cutoff has passed, 409 cutoff_passed; a type of another unit, 422 shift_type_not_here; a rank of another track, 422 rank_not_in_track; a bad date, 422 date_invalid; a unit or type that does not exist, 404 not_found; a missing shiftTypeId, 400 bad_request.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/NewVacancy" } } } },
+        "responses": {
+          "201": { "description": "The vacancy and its listing", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PostedVacancy" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/shifts/{id}/candidates": {
+      "get": {
+        "operationId": "listCandidates",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "shift.reassign",
+        "summary": "Who a shift inside its cutoff may be reassigned to (AC-40): every active person of its track but its holder with a membership whose boundary holds the shift and that is not deeper than it, best outcome first, then by name, each with their results but the cutoff's and the trade quota's; and whether the caller holds rule.override at the shift's unit. Needs shift.reassign at the shift's unit (403 forbidden). A shift whose cutoff has not been reached answers 409 not_urgent; one that has started, 409 shift_started; a Draft's, one that does not exist and a malformed ID, 404 not_found.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The candidates", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Candidates" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/shifts/{id}/reassign": {
+      "post": {
+        "operationId": "reassignShift",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "shift.reassign",
+        "summary": "Reassign a shift inside its cutoff to a person, with a reason (AC-40): any check failing at Block or Override needs override and rule.override at the shift's unit, but an overlap cannot be overridden. An active listing of the shift expires first. The old holder, the new holder and both home units' approvers are told. Needs shift.reassign at the shift's unit (403 forbidden). A missing reason answers 422 reason_required; a failing check without override, 409 override_required, and without rule.override, 403 override_not_allowed; an overlap, 409 trade_blocked; a person out of reach, 409 not_eligible, each with the report in params; an inactive person, 409 person_inactive; the caller as holder or taker, 403 approver_conflict; a shift before its cutoff, 409 not_urgent, or started, 409 shift_started; a missing personId, 400 bad_request.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Reassign" } } } },
+        "responses": {
+          "200": { "description": "The reassigned shift and its results", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Reassigned" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/my-shifts": {
       "get": {
         "operationId": "listMyShifts",
@@ -1526,6 +1650,94 @@
         "required": ["listing", "report"],
         "properties": { "listing": { "$ref": "#/components/schemas/Listing" }, "report": { "$ref": "#/components/schemas/Report" } }
       },
+      "Approval": {
+        "type": "object",
+        "required": ["listing", "shift", "requests"],
+        "properties": {
+          "listing": { "$ref": "#/components/schemas/Listing" },
+          "shift": { "$ref": "#/components/schemas/Vein" },
+          "picked": { "$ref": "#/components/schemas/Holder" },
+          "requests": { "type": "integer" }
+        }
+      },
+      "Approvals": {
+        "type": "object",
+        "required": ["timeZone", "approvals"],
+        "properties": {
+          "timeZone": { "type": "string" },
+          "approvals": { "type": "array", "items": { "$ref": "#/components/schemas/Approval" } }
+        }
+      },
+      "Decision": {
+        "type": "object",
+        "required": ["listing", "shift", "cutoffAt", "mayOverride", "requests"],
+        "properties": {
+          "listing": { "$ref": "#/components/schemas/Listing" },
+          "shift": { "$ref": "#/components/schemas/Vein" },
+          "cutoffAt": { "type": "string", "format": "date-time" },
+          "mayOverride": { "type": "boolean" },
+          "requests": { "type": "array", "items": { "$ref": "#/components/schemas/TradeRequest" } }
+        }
+      },
+      "Approve": {
+        "type": "object",
+        "required": ["requestId"],
+        "additionalProperties": false,
+        "properties": {
+          "requestId": { "type": "string", "format": "uuid" },
+          "override": { "type": "boolean" },
+          "reason": { "type": "string", "maxLength": 500 }
+        }
+      },
+      "Reject": {
+        "type": "object",
+        "required": ["requestId"],
+        "additionalProperties": false,
+        "properties": { "requestId": { "type": "string", "format": "uuid" }, "reason": { "type": "string", "maxLength": 500 } }
+      },
+      "NewVacancy": {
+        "type": "object",
+        "required": ["date", "shiftTypeId"],
+        "additionalProperties": false,
+        "properties": {
+          "date": { "type": "string", "format": "date" },
+          "shiftTypeId": { "type": "string", "format": "uuid" },
+          "minRankId": { "type": "string", "format": "uuid" }
+        }
+      },
+      "PostedVacancy": {
+        "type": "object",
+        "required": ["listing", "shift"],
+        "properties": { "listing": { "$ref": "#/components/schemas/Listing" }, "shift": { "$ref": "#/components/schemas/Vein" } }
+      },
+      "Candidate": {
+        "type": "object",
+        "required": ["person", "report"],
+        "properties": { "person": { "$ref": "#/components/schemas/Holder" }, "report": { "$ref": "#/components/schemas/Report" } }
+      },
+      "Candidates": {
+        "type": "object",
+        "required": ["mayOverride", "candidates"],
+        "properties": {
+          "mayOverride": { "type": "boolean" },
+          "candidates": { "type": "array", "items": { "$ref": "#/components/schemas/Candidate" } }
+        }
+      },
+      "Reassign": {
+        "type": "object",
+        "required": ["personId", "reason"],
+        "additionalProperties": false,
+        "properties": {
+          "personId": { "type": "string", "format": "uuid" },
+          "reason": { "type": "string", "maxLength": 500 },
+          "override": { "type": "boolean" }
+        }
+      },
+      "Reassigned": {
+        "type": "object",
+        "required": ["shift", "report"],
+        "properties": { "shift": { "$ref": "#/components/schemas/Vein" }, "report": { "$ref": "#/components/schemas/Report" } }
+      },
       "Notification": {
         "type": "object",
         "required": ["id", "kind", "createdAt", "read"],
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 2d66f11..8f30bf1 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -257,7 +257,14 @@
     "trade_blocked": "A rule does not allow this trade. See the checks below.",
     "not_eligible": "This request is no longer eligible and has been declined.",
     "already_decided": "Someone else got there first. The view has been refreshed.",
-    "wrong_kind": "This cannot be done on a vacancy."
+    "wrong_kind": "This cannot be done on a vacancy.",
+    "approver_conflict": "You hold this shift or asked for it, so another approver decides it.",
+    "expired": "The cutoff passed before you decided, so the listing has expired.",
+    "override_required": "A rule needs an override: use Approve with override and give a reason.",
+    "override_not_allowed": "Overriding a rule needs the Rule Override permission.",
+    "roster_not_published": "The unit's roster for that month is not published yet.",
+    "not_urgent": "This shift's cutoff has not been reached: it can still be traded.",
+    "shift_started": "This shift has already started."
   },
   "admin": {
     "title": "Set up your hospital",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 927379d..062662b 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -256,7 +256,14 @@
     "trade_blocked": "กฎไม่อนุญาตให้แลกเวรนี้ ดูผลการตรวจด้านล่าง",
     "not_eligible": "คำขอนี้ไม่ผ่านเงื่อนไขแล้ว และถูกปฏิเสธ",
     "already_decided": "มีผู้ดำเนินการก่อนแล้ว หน้าจอแสดงข้อมูลล่าสุดแล้ว",
-    "wrong_kind": "ทำรายการนี้กับเวรว่างไม่ได้"
+    "wrong_kind": "ทำรายการนี้กับเวรว่างไม่ได้",
+    "approver_conflict": "คุณถือเวรนี้หรือเป็นผู้ขอเวรนี้ ผู้อนุมัติคนอื่นจึงเป็นผู้ตัดสิน",
+    "expired": "เลยเวลาปิดรับก่อนที่คุณจะตัดสิน ประกาศนี้จึงหมดอายุแล้ว",
+    "override_required": "มีกฎที่ต้องยกเว้น โปรดเลือกอนุมัติแบบยกเว้นกฎและระบุเหตุผล",
+    "override_not_allowed": "การยกเว้นกฎต้องมีสิทธิ์ยกเว้นกฎ",
+    "roster_not_published": "ตารางเวรของหน่วยในเดือนนั้นยังไม่ได้เผยแพร่",
+    "not_urgent": "เวรนี้ยังไม่ถึงเวลาปิดรับ ยังแลกเวรได้ตามปกติ",
+    "shift_started": "เวรนี้เริ่มไปแล้ว"
   },
   "admin": {
     "title": "ตั้งค่าโรงพยาบาล",
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`. Edit `openapi.json` by hand, as the diff shows: Prettier would reflow it.

- [ ] **Step 6: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/httpapi
# then in src/web:
pnpm check:api && pnpm typecheck && pnpm test
```

Expected: `gofmt` prints nothing and every command exits 0. The 403 sweep passes with a case for each new permitted route.

- [ ] **Step 7: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/admin_qa_helpers_test.go \
  src/server/internal/httpapi/decisions.go \
  src/server/internal/httpapi/decisions_test.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/trade/queue.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: decide trades over the API"
```

---

### Task 12: List open shifts and trades over the API (AC-18 to AC-21, AC-25, AC-59)

The listing views learn about trades (D15).

- **`trade.OpenFor`** is Open for me: the open listings of the person's
  track, not their own, whose unit is within reach of one of their units,
  eligible or not, each with their results and whether they may request
  it, for at most 42 days. One `rules.Checker` serves the whole range
  (AC-59: 98 listings of a 50-person ward's month in about 110 ms).
- **`trade.MineOf`** is a person's active listings, each with its live
  requests counted, and their live requests.
- `GET /open-shifts?from=&to=` and `GET /my-trades`, `member` routes.
- Every vein in the listing views carries its active listing
  (`listing`: kind, state, on-top), and its status reads `open` or
  `pending` while it has one (AC-20). A vein's history shows the trade
  actions with their state, on-top amount and reason (AC-21); the detail
  screen learns the three new fields' names. A notice names its shift
  (`shiftId`).

**Files:**
- Create: `src/server/internal/httpapi/open.go`, `src/server/internal/trade/open.go`, `src/server/internal/trade/views.go`
- Modify: `src/server/internal/httpapi/decisions.go`, `src/server/internal/httpapi/notices.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/veins.go`, `src/server/internal/roster/views.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/VeinDetailScreen.tsx`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)
- Test: `src/server/internal/httpapi/open_test.go`, `src/server/internal/trade/open_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/open_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"
)

// AC-18 to AC-21 over the API: a listed shift shows its listing in the
// views, Open for me lists it with the caller's results, the dashboard
// lists the caller's trades, and notices name the shift.
func TestAC18AC21TheListingViewsShowTrades(t *testing.T) {
	tr := setUpTrading(t)
	l := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"reason": "Family"}, http.StatusCreated))
	month := "from=" + tr.month.Date(1) + "&to=" + tr.month.Date(30)
	t.Run("AC-20/Open for me lists Ann's shift for Cat, with her results", func(t *testing.T) {
		got := decodeBody[openShiftsBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != tr.annShift.ID || got.Shifts[0].Shift.Status != veinOpen ||
			got.Shifts[0].Shift.Listing == nil || got.Shifts[0].Shift.Listing.ID != l.ID || !got.Shifts[0].CanRequest ||
			got.Shifts[0].Report.Outcome != "pass" {
			t.Errorf("open shifts = %+v", got.Shifts)
		}
		mine := decodeBody[openShiftsBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/open-shifts?"+month, nil, http.StatusOK))
		if len(mine.Shifts) != 0 {
			t.Errorf("Ann's Open for me = %+v, want none of her own", mine.Shifts)
		}
		expectError(t, tr.catC.do(http.MethodGet, "/api/v1/open-shifts?from="+tr.month.Date(1), nil), http.StatusUnprocessableEntity,
			"date_invalid")
	})
	t.Run("AC-20/the holder's own views show the shift open", func(t *testing.T) {
		got := tr.myShifts(t, tr.annC, 1, 30)
		if len(got.Shifts) != 1 || got.Shifts[0].Status != veinOpen || got.Shifts[0].Listing == nil {
			t.Errorf("my shifts = %+v, want the shift open", got.Shifts)
		}
	})
	made := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated))
	t.Run("AC-18/the dashboard lists each one's trades", func(t *testing.T) {
		ann := decodeBody[myTradesBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK))
		if len(ann.Listings) != 1 || ann.Listings[0].Requests != 1 || ann.Listings[0].Shift.ID != tr.annShift.ID {
			t.Errorf("Ann's trades = %+v, want her listing with one request", ann)
		}
		cat := decodeBody[myTradesBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK))
		if len(cat.Requests) != 1 || cat.Requests[0].Request.ID != made.Request.ID || cat.Requests[0].Shift.Holder.Name != "Ann" {
			t.Errorf("Cat's trades = %+v, want her request", cat)
		}
	})
	t.Run("AC-18/Ann's notice of the request names the shift", func(t *testing.T) {
		got := decodeBody[noticesBody](t, tr.annC.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		found := false
		for _, n := range got.Notices {
			if n.Kind == "trade.requested" && n.ShiftID == tr.annShift.ID {
				found = true
			}
		}
		if !found {
			t.Errorf("notices = %+v, want trade.requested about the shift", got.Notices)
		}
	})
	t.Run("AC-21/the shift's history shows the release and its reason", func(t *testing.T) {
		got := decodeBody[veinDetailBody](t, tr.catC.mustDo(http.MethodGet, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusOK))
		found := false
		for _, h := range got.History {
			if h.Action != "listing.released" {
				continue
			}
			for _, c := range h.Changes {
				if c.Field == "reason" && c.To == "Family" {
					found = true
				}
			}
		}
		if !found || got.Status != veinOpen {
			t.Errorf("detail = %+v, want open and listing.released with its reason", got)
		}
	})
}
```

Create `src/server/internal/trade/open_test.go`:

```go
package trade_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// openFor returns trade.OpenFor for p over November.
func (f fixture) openFor(t *testing.T, p people.Person) []trade.Offered {
	t.Helper()
	var out []trade.Offered
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.OpenFor(ctx, tx, p.ID, "2026-11-01", "2026-11-30", at(1, 0))
		return err
	})
	return out
}

// AC-20 and AC-25: Open for me lists the open listings within a person's
// boundary, eligible or not, each with their results; never their own,
// nor one beyond their boundary.
func TestAC20AC25OpenForMe(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	senior, _, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-20", TypeID: f.morning.ID,
		MinRankID: f.nursing.Ranks[1].ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-20/Cat sees both, the release eligible", func(t *testing.T) {
		got := f.openFor(t, f.cat)
		if len(got) != 2 || got[0].Listing.ID != l.ID || got[1].Listing.ID != senior.ID {
			t.Fatalf("OpenFor(Cat) = %+v, want Ann's release, then the vacancy", got)
		}
		if got[0].Report.Outcome() != rules.Pass || !got[0].CanRequest() || got[0].Shift.HolderName != "Ann" {
			t.Errorf("release = %+v, want ✅ and requestable", got[0])
		}
	})
	t.Run("AC-25/the Senior RN vacancy is shown greyed, with the failing rank check", func(t *testing.T) {
		got := f.openFor(t, f.cat)[1]
		failed := false
		for _, r := range got.Report.Results {
			if r.Rule == rules.Eligibility && !r.Passed && r.Detail == "rank" {
				failed = true
			}
		}
		if got.CanRequest() || !failed {
			t.Errorf("vacancy = %+v, want ⛔ rank and not requestable", got)
		}
	})
	t.Run("AC-25/a listing beyond Eve's boundary is not shown, nor Ann's own to Ann", func(t *testing.T) {
		if got := f.openFor(t, f.eve); len(got) != 0 {
			t.Errorf("OpenFor(Eve) = %+v, want none", got)
		}
		for _, o := range f.openFor(t, f.ann) {
			if o.Listing.ID == l.ID {
				t.Errorf("Ann sees her own listing")
			}
		}
	})
	t.Run("AC-28/once Cat requests it, she cannot request it again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.openFor(t, f.cat)[0]; !got.Requested || got.CanRequest() {
			t.Errorf("release = %+v, want requested", got)
		}
	})
	t.Run("AC-19/a range longer than six weeks is refused", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := trade.OpenFor(ctx, tx, f.cat.ID, "2026-11-01", "2026-12-31", at(1, 0))
			if !errors.Is(err, roster.ErrInvalidRange) {
				t.Errorf("OpenFor = %v, want ErrInvalidRange", err)
			}
			return nil
		})
	})
}

// AC-59: a member of a 50-person unit opens Open for me for a month, with
// rule results, in under a second.
func TestAC59OpenForMeForAMonthTakesUnderASecond(t *testing.T) {
	f := newFixture(t)
	var staff []people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, november)
		if err != nil {
			return err
		}
		var shifts []roster.NewShift
		for i := 0; i < 50; i++ {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("U%04d", i), Name: fmt.Sprintf("Nurse %02d", i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				return err
			}
			staff = append(staff, p)
			// Twenty shifts each: mornings, afternoons and nights in turn,
			// every day but every third.
			for day := 1; day <= 30; day++ {
				if (day+i)%3 == 0 {
					continue
				}
				st := []shifttype.Type{f.morning, f.afternoon, f.night}[(day+i)%3]
				s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: november, Loc: bangkok},
					november.Date(day), st, p, "")
				if err != nil {
					return err
				}
				shifts = append(shifts, s)
			}
		}
		added, err := roster.Add(ctx, tx, r, shifts)
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		// Every tenth shift of the month is released: a busy month.
		for i := 0; i < len(added); i += 10 {
			if _, err := tx.Exec(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2)",
				added[i].ID, added[i].HolderID); err != nil {
				return err
			}
		}
		return nil
	})
	var offered []trade.Offered
	var took time.Duration
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		start := time.Now()
		var err error
		offered, err = trade.OpenFor(ctx, tx, staff[0].ID, "2026-11-01", "2026-11-30", at(1, 0))
		took = time.Since(start)
		return err
	})
	if len(offered) < 90 {
		t.Fatalf("AC-59: Open for me = %d listings, want about a hundred", len(offered))
	}
	if took >= time.Second {
		t.Errorf("AC-59: Open for me for a month took %v, want under 1s", took)
	}
	t.Logf("AC-59: %d listings with rule results in %v", len(offered), took)
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go vet ./internal/trade ./internal/httpapi
```

Expected: `go vet` fails: `undefined: trade.Offered`, `undefined: openShiftsBody`, `undefined: veinOpen`.

- [ ] **Step 3: Read open listings and a person's trades**

Change `src/server/internal/roster/views.go`:

```diff
diff --git a/src/server/internal/roster/views.go b/src/server/internal/roster/views.go
index f801fcc..7444125 100644
--- a/src/server/internal/roster/views.go
+++ b/src/server/internal/roster/views.go
@@ -113,3 +113,20 @@ func OnDay(ctx context.Context, tx pgx.Tx, unitIDs []string, date string) ([]Lis
 	}
 	return shifts, nil
 }
+
+// ListedIn returns those of shifts ids that are in published rosters, by
+// start, then ID: the shifts of listings a person may see (AC-18 to
+// AC-20, Plan 8). An ID that is not a UUID returns an error wrapping
+// db.ErrNotFound.
+func ListedIn(ctx context.Context, tx pgx.Tx, ids []string) ([]Listed, error) {
+	for _, id := range ids {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("listed shifts: %w", err)
+		}
+	}
+	shifts, err := collectListed(tx.Query(ctx, listed+`WHERE id = ANY ($1::uuid[]) ORDER BY starts_at, id`, ids))
+	if err != nil {
+		return nil, fmt.Errorf("listed shifts: %w", err)
+	}
+	return shifts, nil
+}
```

Create `src/server/internal/trade/open.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// Offered is a listing as Open for me shows it to one person (AC-20, AC-25):
// the listing, its shift, the rules' results for the person taking it,
// and whether they have a live request for it or were rejected for it.
type Offered struct {
	Listing   Listing
	Shift     roster.Listed
	Report    rules.Report
	Requested bool
	Rejected  bool
}

// CanRequest reports whether the person may request the listing now: no
// live request, not rejected, and no check blocking it (AC-25, AC-28).
func (o Offered) CanRequest() bool { return !o.Requested && !o.Rejected && o.Report.CanRequest() }

// OpenFor returns the open listings of shifts dated from from to to, both
// YYYY-MM-DD and inclusive, that person personID may see in Open for me at
// now (AC-20, AC-25): of their track (decision D15), not their own, in a
// published roster, whose unit is inside the nearest trading boundary of
// one of their units; eligible or not, each with their results, by start.
// One rules.Checker serves them all, reading the person's schedule once
// (AC-59). Dates are checked as roster.HeldBy checks them.
func OpenFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time.Time) ([]Offered, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("open shifts: person: %w", err)
	}
	first, err := roster.ParseDate(from)
	if err != nil {
		return nil, fmt.Errorf("open shifts: from: %w", err)
	}
	last, err := roster.ParseDate(to)
	if err != nil {
		return nil, fmt.Errorf("open shifts: to: %w", err)
	}
	if last.Before(first) || last.Sub(first) >= roster.MaxRangeDays*24*time.Hour {
		return nil, fmt.Errorf("open shifts from %s to %s: %w", from, to, roster.ErrInvalidRange)
	}
	me, err := people.Get(ctx, tx, personID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+` FROM listings
		WHERE state = 'open' AND shift_id IN (
		    SELECT id FROM shifts WHERE track_id = $1 AND holder_id IS DISTINCT FROM $2
		    AND shift_date BETWEEN $3::date AND $4::date)`, me.TrackID, personID, from, to)
	if err != nil {
		return nil, fmt.Errorf("open shifts: %w", err)
	}
	listings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return nil, fmt.Errorf("open shifts: %w", err)
	}
	if len(listings) == 0 {
		return nil, nil
	}
	byShift := make(map[string]Listing, len(listings))
	ids := make([]string, 0, len(listings))
	for _, l := range listings {
		byShift[l.ShiftID] = l
		ids = append(ids, l.ShiftID)
	}
	shifts, err := roster.ListedIn(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	c, err := newChecker(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	reach, err := reachOf(c.rules.Tree(), me)
	if err != nil {
		return nil, err
	}
	mine, err := myRequests(ctx, tx, personID)
	if err != nil {
		return nil, err
	}
	var out []Offered
	for _, s := range shifts {
		if !inside(c.rules.Tree(), reach, s.UnitID) {
			continue
		}
		if len(out) == 0 {
			if err := c.rules.Preload(ctx, personID, shifts[0].StartsAt, shifts[len(shifts)-1].EndsAt); err != nil {
				return nil, err
			}
		}
		l := byShift[s.ID]
		report, err := c.check(ctx, s.Shift, personID, l.ID)
		if err != nil {
			return nil, err
		}
		state := mine[l.ID]
		out = append(out, Offered{Listing: l, Shift: s, Report: report, Requested: state.Live(),
			Rejected: state == RequestRejected})
	}
	return out, nil
}

// reachOf returns the nearest trading boundary of each of person p's units
// (AC-22 check 1, AC-23).
func reachOf(tree *org.Tree, p people.Person) ([]string, error) {
	var out []string
	for _, u := range p.UnitIDs() {
		b, err := tree.NearestBoundary(u)
		if errors.Is(err, org.ErrUnknownUnit) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// inside reports whether unit unitID is inside one of boundaries.
func inside(tree *org.Tree, boundaries []string, unitID string) bool {
	for _, b := range boundaries {
		if in, err := tree.Contains(b, strings.ToLower(unitID)); err == nil && in {
			return true
		}
	}
	return false
}

// myRequests returns, for each listing person personID asked for, the
// state that matters most: live, then rejected, then any other.
func myRequests(ctx context.Context, tx pgx.Tx, personID string) (map[string]RequestState, error) {
	rows, err := tx.Query(ctx, `
		SELECT listing_id::text, state FROM trade_requests WHERE requester_id = $1
		ORDER BY (state IN ('active', 'picked')) DESC, (state = 'rejected') DESC`, personID)
	if err != nil {
		return nil, fmt.Errorf("my requests: %w", err)
	}
	type row struct {
		listing string
		state   RequestState
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.listing, &x.state)
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("my requests: %w", err)
	}
	out := map[string]RequestState{}
	for _, x := range list {
		if _, ok := out[x.listing]; !ok {
			out[x.listing] = x.state
		}
	}
	return out, nil
}
```

Create `src/server/internal/trade/views.go`:

```go
package trade

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ActiveForShifts returns the active listing of each of shiftIDs that has
// one, by shift ID: the status and on-top amount the listing views show
// (AC-20, AC-21), in one read.
func ActiveForShifts(ctx context.Context, tx pgx.Tx, shiftIDs []string) (map[string]Listing, error) {
	for _, id := range shiftIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("active listings: %w", err)
		}
	}
	out := map[string]Listing{}
	if len(shiftIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT `+listingColumns+` FROM listings
		WHERE state IN ('open', 'pending') AND shift_id = ANY ($1::uuid[])`, shiftIDs)
	if err != nil {
		return nil, fmt.Errorf("active listings: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return nil, fmt.Errorf("active listings: %w", err)
	}
	for _, l := range list {
		out[l.ShiftID] = l
	}
	return out, nil
}

// Mine is a person's trades in progress (AC-18): the active listings of
// the shifts they hold, and their live requests, soonest shift first.
type Mine struct {
	Listings []Listing
	Requests []Request
}

// MineOf returns person personID's trades in progress (AC-18).
func MineOf(ctx context.Context, tx pgx.Tx, personID string) (Mine, error) {
	if err := db.CheckID(personID); err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+` FROM listings
		WHERE state IN ('open', 'pending') AND shift_id IN (SELECT id FROM shifts WHERE holder_id = $1)
		ORDER BY (SELECT starts_at FROM shifts WHERE shifts.id = listings.shift_id), id`, personID)
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	listings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listing, error) { return scanListing(row) })
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	rows, err = tx.Query(ctx, `
		SELECT `+requestColumns+` FROM trade_requests
		WHERE state IN ('active', 'picked') AND requester_id = $1
		ORDER BY (SELECT s.starts_at FROM listings l JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		          WHERE l.id = trade_requests.listing_id), id`, personID)
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) { return scanRequest(row) })
	if err != nil {
		return Mine{}, fmt.Errorf("my trades: %w", err)
	}
	return Mine{Listings: listings, Requests: requests}, nil
}
```

- [ ] **Step 4: Write the routes and show listings in the listing views**

Change `src/server/internal/httpapi/decisions.go`:

```diff
diff --git a/src/server/internal/httpapi/decisions.go b/src/server/internal/httpapi/decisions.go
index 12c5c6d..b5959f5 100644
--- a/src/server/internal/httpapi/decisions.go
+++ b/src/server/internal/httpapi/decisions.go
@@ -39,7 +39,11 @@ func (c *call) listShift(s roster.Shift, loc *time.Location) (veinBody, error) {
 		}
 		name = p.Name
 	}
-	return veinOf(roster.Listed{Shift: s, HolderName: name}, loc), nil
+	list, err := c.listedVeins([]roster.Listed{{Shift: s, HolderName: name}}, loc)
+	if err != nil {
+		return veinBody{}, err
+	}
+	return list[0], nil
 }
 
 // listApprovals answers the listings routed to the caller for a decision
```

Change `src/server/internal/httpapi/notices.go`:

```diff
diff --git a/src/server/internal/httpapi/notices.go b/src/server/internal/httpapi/notices.go
index 8fc2311..073578d 100644
--- a/src/server/internal/httpapi/notices.go
+++ b/src/server/internal/httpapi/notices.go
@@ -16,6 +16,9 @@ type noticeBody struct {
 	CreatedAt time.Time         `json:"createdAt"`
 	Read      bool              `json:"read"`
 	Roster    *noticeRosterBody `json:"roster,omitempty"`
+	// ShiftID is the shift a trade notice is about; absent once the shift
+	// is removed (AC-17).
+	ShiftID string `json:"shiftId,omitempty"`
 }
 
 // noticeRosterBody is the roster a notice is about: its unit, by name, and
@@ -51,7 +54,7 @@ func listNotices(c *call) (int, any, error) {
 	}
 	b := noticesBody{Unread: unread, Notices: make([]noticeBody, 0, len(list))}
 	for _, n := range list {
-		nb := noticeBody{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt.In(loc), Read: !n.ReadAt.IsZero()}
+		nb := noticeBody{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt.In(loc), Read: !n.ReadAt.IsZero(), ShiftID: n.ShiftID}
 		if n.RosterID != "" {
 			// A roster's unit is always in the tree: units are never
 			// deleted while a roster names them (rosters_unit_fk).
```

Create `src/server/internal/httpapi/open.go`:

```go
package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// openShiftBody is a listed shift as Open for me shows it (AC-20, AC-25):
// the shift with its listing, the caller's results, and whether they may
// request it now or already have.
type openShiftBody struct {
	Shift      veinBody   `json:"shift"`
	Report     reportBody `json:"report"`
	CanRequest bool       `json:"canRequest"`
	Requested  bool       `json:"requested"`
}

// openShiftsBody is Open for me, with the organisation's time zone.
type openShiftsBody struct {
	TimeZone string          `json:"timeZone"`
	Shifts   []openShiftBody `json:"shifts"`
}

// listOpenShifts answers the open listings of shifts dated from ?from= to
// ?to= that the caller may see, eligible or not, each with their results
// (AC-18's soonest five, AC-19's counts, AC-20's Open for me, AC-25,
// AC-59). Dates are checked as listMyShifts checks them.
func listOpenShifts(c *call) (int, any, error) {
	q := c.r.URL.Query()
	offered, err := trade.OpenFor(c.ctx, c.tx, c.principal.PersonID, q.Get("from"), q.Get("to"), c.now)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	b := openShiftsBody{TimeZone: loc.String(), Shifts: make([]openShiftBody, 0, len(offered))}
	for _, o := range offered {
		b.Shifts = append(b.Shifts, openShiftBody{Shift: withListing(veinOf(o.Shift, loc), o.Listing), Report: reportOf(o.Report),
			CanRequest: o.CanRequest() && c.now.Before(o.Shift.StartsAt), Requested: o.Requested})
	}
	return http.StatusOK, b, nil
}

// myListingBody is one of the caller's listings in progress, with how many
// live requests it has: one open with requests needs their pick (AC-18).
type myListingBody struct {
	Listing  listingBody `json:"listing"`
	Shift    veinBody    `json:"shift"`
	Requests int         `json:"requests"`
}

// myRequestBody is one of the caller's live requests, with its shift.
type myRequestBody struct {
	Request requestBody `json:"request"`
	Shift   veinBody    `json:"shift"`
}

// myTradesBody is the caller's trades in progress (AC-18).
type myTradesBody struct {
	TimeZone string          `json:"timeZone"`
	Listings []myListingBody `json:"listings"`
	Requests []myRequestBody `json:"requests"`
}

// listMyTrades answers the caller's trades in progress, soonest shift
// first (AC-18): their active listings and their live requests.
func listMyTrades(c *call) (int, any, error) {
	mine, err := trade.MineOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	b := myTradesBody{TimeZone: loc.String(), Listings: []myListingBody{}, Requests: []myRequestBody{}}
	shiftOf := func(id string) (veinBody, error) {
		s, err := roster.GetShift(c.ctx, c.tx, id)
		if err != nil {
			return veinBody{}, err
		}
		return c.listShift(s, loc)
	}
	for _, l := range mine.Listings {
		vb, err := shiftOf(l.ShiftID)
		if err != nil {
			return 0, nil, err
		}
		requests, err := trade.Requests(c.ctx, c.tx, l.ID)
		if err != nil {
			return 0, nil, err
		}
		n := 0
		for _, r := range requests {
			if r.State.Live() {
				n++
			}
		}
		b.Listings = append(b.Listings, myListingBody{Listing: listingOf(l, loc), Shift: vb, Requests: n})
	}
	for _, r := range mine.Requests {
		l, err := trade.Get(c.ctx, c.tx, r.ListingID)
		if err != nil {
			return 0, nil, err
		}
		vb, err := shiftOf(l.ShiftID)
		if err != nil {
			return 0, nil, err
		}
		rb, err := c.requestOf(r, nil, loc)
		if err != nil {
			return 0, nil, err
		}
		b.Requests = append(b.Requests, myRequestBody{Request: rb, Shift: vb})
	}
	return http.StatusOK, b, nil
}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 35d3361..6047eca 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -86,6 +86,8 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/shifts/{id}/reassign", access: permitted, perm: rbac.ReassignShift,
 		body: bodyOf[reassignBody], handle: reassignShift},
 	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
+	{method: http.MethodGet, path: "/api/v1/open-shifts", access: member, handle: listOpenShifts},
+	{method: http.MethodGet, path: "/api/v1/my-trades", access: member, handle: listMyTrades},
 	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
 	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
```

Change `src/server/internal/httpapi/veins.go`:

```diff
diff --git a/src/server/internal/httpapi/veins.go b/src/server/internal/httpapi/veins.go
index b80204b..dc05fc7 100644
--- a/src/server/internal/httpapi/veins.go
+++ b/src/server/internal/httpapi/veins.go
@@ -11,10 +11,11 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // veinStatus is where a shift is, as the listing views show it (AC-20,
-// AC-21). Stage 1 knows three; Plan 8 adds a listing's states.
+// AC-21): a listed shift is open or pending, whoever holds it.
 type veinStatus string
 
 const (
@@ -24,8 +25,21 @@ const (
 	veinTraded veinStatus = "traded"
 	// veinVacancy is held by no one.
 	veinVacancy veinStatus = "vacancy"
+	// veinOpen has an open listing (AC-26, AC-32).
+	veinOpen veinStatus = "open"
+	// veinPending has a listing whose holder picked a request (AC-29).
+	veinPending veinStatus = "pending"
 )
 
+// veinListingBody is a shift's active listing, as the listing views show
+// it: its kind, its state and any on-top amount (AC-20, AC-21).
+type veinListingBody struct {
+	ID    string      `json:"id"`
+	Kind  trade.Kind  `json:"kind"`
+	State trade.State `json:"state"`
+	OnTop int         `json:"onTop,omitempty"`
+}
+
 // holderBody is who holds a shift, by name.
 type holderBody struct {
 	ID   string `json:"id"`
@@ -46,6 +60,8 @@ type veinBody struct {
 	EndsAt      time.Time   `json:"endsAt"`
 	Holder      *holderBody `json:"holder,omitempty"`
 	Status      veinStatus  `json:"status"`
+	// Listing is the shift's active listing, if it has one.
+	Listing *veinListingBody `json:"listing,omitempty"`
 }
 
 func veinOf(s roster.Listed, loc *time.Location) veinBody {
@@ -63,6 +79,38 @@ func veinOf(s roster.Listed, loc *time.Location) veinBody {
 	return b
 }
 
+// withListing returns b with listing l, active, shown on it.
+func withListing(b veinBody, l trade.Listing) veinBody {
+	b.Listing = &veinListingBody{ID: l.ID, Kind: l.Kind, State: l.State, OnTop: l.OnTop}
+	b.Status = veinOpen
+	if l.State == trade.Pending {
+		b.Status = veinPending
+	}
+	return b
+}
+
+// listedVeins returns shifts as the listing views show them, each with
+// its active listing, read at once.
+func (c *call) listedVeins(shifts []roster.Listed, loc *time.Location) ([]veinBody, error) {
+	ids := make([]string, len(shifts))
+	for i, s := range shifts {
+		ids[i] = s.ID
+	}
+	listings, err := trade.ActiveForShifts(c.ctx, c.tx, ids)
+	if err != nil {
+		return nil, err
+	}
+	out := make([]veinBody, 0, len(shifts))
+	for _, s := range shifts {
+		b := veinOf(s, loc)
+		if l, ok := listings[s.ID]; ok {
+			b = withListing(b, l)
+		}
+		out = append(out, b)
+	}
+	return out, nil
+}
+
 // veinsBody is a listing view's shifts, with the organisation's time zone,
 // in which their times are given.
 type veinsBody struct {
@@ -76,11 +124,11 @@ func (c *call) veinsOf(shifts []roster.Listed) (veinsBody, error) {
 	if err != nil {
 		return veinsBody{}, err
 	}
-	b := veinsBody{TimeZone: loc.String(), Shifts: make([]veinBody, 0, len(shifts))}
-	for _, s := range shifts {
-		b.Shifts = append(b.Shifts, veinOf(s, loc))
+	list, err := c.listedVeins(shifts, loc)
+	if err != nil {
+		return veinsBody{}, err
 	}
-	return b, nil
+	return veinsBody{TimeZone: loc.String(), Shifts: list}, nil
 }
 
 // listMyShifts answers the caller's own shifts in published rosters, of any
@@ -152,6 +200,7 @@ type veinDetailBody struct {
 // order, by the names it gives them.
 var historyFields = []struct{ key, field string }{
 	{"date", "date"}, {"shiftTypeId", "shiftType"}, {"holderId", "holder"}, {"minRankId", "minRank"},
+	{"state", "state"}, {"onTop", "onTop"}, {"reason", "reason"},
 }
 
 // getShift answers one shift with its history (AC-21): the events about
@@ -192,8 +241,11 @@ func getShift(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	b := veinDetailBody{veinBody: veinOf(roster.Listed{Shift: s, HolderName: holder}, loc), RosterStatus: r.Status,
-		TimeZone: loc.String(), History: []historyBody{}}
+	list, err := c.listedVeins([]roster.Listed{{Shift: s, HolderName: holder}}, loc)
+	if err != nil {
+		return 0, nil, err
+	}
+	b := veinDetailBody{veinBody: list[0], RosterStatus: r.Status, TimeZone: loc.String(), History: []historyBody{}}
 	events, err := audit.About(c.ctx, c.tx, "shift", s.ID)
 	if err != nil {
 		return 0, nil, err
```

- [ ] **Step 5: Write the contract, the texts and the detail's new fields**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 76d7535..eeda1af 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -938,6 +938,35 @@
         }
       }
     },
+    "/open-shifts": {
+      "get": {
+        "operationId": "listOpenShifts",
+        "x-vein-access": "member",
+        "summary": "Open for me (AC-20, AC-25): the open listings of shifts dated from from to to, both inclusive, of the caller's track, not their own, whose unit is inside the nearest trading boundary of one of the caller's units, eligible or not, by start, each with the caller's rule results and whether they may request it now: the dashboard's soonest five (AC-18), the calendar's counts (AC-19) and the vein list's tab (AC-20). One check serves the month (AC-59). Dates are checked as listMyShifts checks them (422 date_invalid, 422 range_invalid). Times are in the organisation's time zone (AC-57).",
+        "parameters": [
+          { "name": "from", "in": "query", "required": true, "schema": { "type": "string", "format": "date" } },
+          { "name": "to", "in": "query", "required": true, "schema": { "type": "string", "format": "date" } }
+        ],
+        "responses": {
+          "200": { "description": "Open for me", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/OpenShifts" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/my-trades": {
+      "get": {
+        "operationId": "listMyTrades",
+        "x-vein-access": "member",
+        "summary": "The caller's trades in progress (AC-18): the active listings of the shifts they hold, each with how many live requests it has, and their live requests, each with its shift, soonest shift first. Times are in the organisation's time zone (AC-57).",
+        "responses": {
+          "200": { "description": "The caller's trades", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/MyTrades" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/unit-shifts": {
       "get": {
         "operationId": "listUnitShifts",
@@ -1474,8 +1503,8 @@
       },
       "VeinStatus": {
         "type": "string",
-        "enum": ["rostered", "traded", "vacancy"],
-        "description": "rostered: held by the person the roster gave it to; traded: by someone a trade or reassignment gave it to; vacancy: by no one. Plan 8 adds a listing's states."
+        "enum": ["rostered", "traded", "vacancy", "open", "pending"],
+        "description": "rostered: held by the person the roster gave it to; traded: by someone a trade or reassignment gave it to; vacancy: by no one; open: listed, whoever holds it; pending: listed, its holder has picked a request"
       },
       "Holder": {
         "type": "object",
@@ -1495,7 +1524,8 @@
           "startsAt": { "type": "string", "format": "date-time", "description": "With the organisation's offset" },
           "endsAt": { "type": "string", "format": "date-time" },
           "holder": { "$ref": "#/components/schemas/Holder", "description": "Absent for a vacancy" },
-          "status": { "$ref": "#/components/schemas/VeinStatus" }
+          "status": { "$ref": "#/components/schemas/VeinStatus" },
+          "listing": { "$ref": "#/components/schemas/VeinListing", "description": "The shift's active listing; absent for none" }
         }
       },
       "Veins": {
@@ -1510,7 +1540,7 @@
         "type": "object",
         "required": ["field"],
         "properties": {
-          "field": { "type": "string", "enum": ["date", "shiftType", "holder", "minRank"] },
+          "field": { "type": "string", "enum": ["date", "shiftType", "holder", "minRank", "state", "onTop", "reason"] },
           "from": { "type": "string", "description": "Absent when there was none. A date is YYYY-MM-DD, a holder a name, a shift type and a minimum rank their IDs." },
           "to": { "type": "string", "description": "Absent when there is none" }
         }
@@ -1520,7 +1550,7 @@
         "required": ["at", "action", "actor", "changes"],
         "properties": {
           "at": { "type": "string", "format": "date-time", "description": "With the organisation's offset" },
-          "action": { "type": "string", "description": "shift.created, shift.updated or roster.published; Plan 8 adds a trade's" },
+          "action": { "type": "string", "description": "shift.created, shift.updated, roster.published, listing.released, listing.cancelled, listing.expired, listing.approved, listing.rejected, request.created, request.withdrawn, vacancy.posted or shift.reassigned" },
           "actor": { "type": "string", "description": "The actor's name as it was" },
           "changes": { "type": "array", "items": { "$ref": "#/components/schemas/VeinChange" } }
         }
@@ -1738,12 +1768,67 @@
         "required": ["shift", "report"],
         "properties": { "shift": { "$ref": "#/components/schemas/Vein" }, "report": { "$ref": "#/components/schemas/Report" } }
       },
+      "VeinListing": {
+        "type": "object",
+        "required": ["id", "kind", "state"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "kind": { "$ref": "#/components/schemas/ListingKind" },
+          "state": { "$ref": "#/components/schemas/ListingState" },
+          "onTop": { "type": "integer", "description": "Baht on top; absent for none" }
+        }
+      },
+      "OpenShift": {
+        "type": "object",
+        "required": ["shift", "report", "canRequest", "requested"],
+        "properties": {
+          "shift": { "$ref": "#/components/schemas/Vein" },
+          "report": { "$ref": "#/components/schemas/Report" },
+          "canRequest": { "type": "boolean" },
+          "requested": { "type": "boolean" }
+        }
+      },
+      "OpenShifts": {
+        "type": "object",
+        "required": ["timeZone", "shifts"],
+        "properties": {
+          "timeZone": { "type": "string" },
+          "shifts": { "type": "array", "items": { "$ref": "#/components/schemas/OpenShift" } }
+        }
+      },
+      "MyListing": {
+        "type": "object",
+        "required": ["listing", "shift", "requests"],
+        "properties": {
+          "listing": { "$ref": "#/components/schemas/Listing" },
+          "shift": { "$ref": "#/components/schemas/Vein" },
+          "requests": { "type": "integer" }
+        }
+      },
+      "MyRequest": {
+        "type": "object",
+        "required": ["request", "shift"],
+        "properties": { "request": { "$ref": "#/components/schemas/TradeRequest" }, "shift": { "$ref": "#/components/schemas/Vein" } }
+      },
+      "MyTrades": {
+        "type": "object",
+        "required": ["timeZone", "listings", "requests"],
+        "properties": {
+          "timeZone": { "type": "string" },
+          "listings": { "type": "array", "items": { "$ref": "#/components/schemas/MyListing" } },
+          "requests": { "type": "array", "items": { "$ref": "#/components/schemas/MyRequest" } }
+        }
+      },
       "Notification": {
         "type": "object",
         "required": ["id", "kind", "createdAt", "read"],
         "properties": {
           "id": { "type": "string", "format": "uuid" },
-          "kind": { "type": "string", "enum": ["roster.published"] },
+          "kind": {
+            "type": "string",
+            "enum": ["roster.published", "trade.requested", "trade.withdrawn", "trade.picked", "trade.approved", "trade.rejected", "trade.declined",
+              "trade.cancelled", "trade.expired", "trade.fyi", "shift.reassigned", "shift.flagged"]
+          },
           "createdAt": { "type": "string", "format": "date-time" },
           "read": { "type": "boolean" },
           "roster": {
@@ -1755,7 +1840,8 @@
               "unitName": { "type": "string" },
               "month": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" }
             }
-          }
+          },
+          "shiftId": { "type": "string", "format": "uuid", "description": "The shift a trade notice is about; absent once the shift is removed" }
         }
       },
       "Notifications": {
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 8f30bf1..c9dd498 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -567,7 +567,9 @@
     "statuses": {
       "rostered": "As rostered",
       "traded": "Traded",
-      "vacancy": "Vacancy"
+      "vacancy": "Vacancy",
+      "open": "Open for trade",
+      "pending": "Waiting for approval"
     },
     "draft": "Draft, not published yet",
     "history": "History",
@@ -581,7 +583,10 @@
       "date": "Date",
       "shiftType": "Type",
       "holder": "Holder",
-      "minRank": "Minimum rank"
+      "minRank": "Minimum rank",
+      "state": "Listing",
+      "onTop": "On top (baht)",
+      "reason": "Reason"
     },
     "change": "{{field}}: {{from}} → {{to}}"
   },
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 062662b..5001c53 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -562,7 +562,9 @@
     "statuses": {
       "rostered": "ตามตารางเวร",
       "traded": "แลกแล้ว",
-      "vacancy": "เวรว่าง"
+      "vacancy": "เวรว่าง",
+      "open": "เปิดให้แลก",
+      "pending": "รออนุมัติ"
     },
     "draft": "ฉบับร่าง ยังไม่ประกาศ",
     "history": "ประวัติ",
@@ -576,7 +578,10 @@
       "date": "วันที่",
       "shiftType": "ประเภทเวร",
       "holder": "ผู้รับเวร",
-      "minRank": "ระดับขั้นต่ำ"
+      "minRank": "ระดับขั้นต่ำ",
+      "state": "ประกาศ",
+      "onTop": "เงินเพิ่ม (บาท)",
+      "reason": "เหตุผล"
     },
     "change": "{{field}}: {{from}} → {{to}}"
   },
```

Change `src/web/src/screens/VeinDetailScreen.tsx`:

```diff
diff --git a/src/web/src/screens/VeinDetailScreen.tsx b/src/web/src/screens/VeinDetailScreen.tsx
index cd3cea1..5aece3d 100644
--- a/src/web/src/screens/VeinDetailScreen.tsx
+++ b/src/web/src/screens/VeinDetailScreen.tsx
@@ -150,6 +150,9 @@ function valueOf(
     case 'minRank':
       return tracks.flatMap((tr) => tr.ranks).find((r) => r.id === value)?.name ?? '?';
     case 'holder':
+    case 'state':
+    case 'onTop':
+    case 'reason':
       return value;
   }
 }
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`. Edit `openapi.json` by hand, as the diff shows: Prettier would reflow it. The regenerated types add `state`, `onTop` and `reason` to a vein change's fields, so the detail screen names them in the same task.

- [ ] **Step 6: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/trade ./internal/httpapi
# then in src/web:
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 7: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/decisions.go \
  src/server/internal/httpapi/notices.go \
  src/server/internal/httpapi/open.go \
  src/server/internal/httpapi/open_test.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/veins.go \
  src/server/internal/roster/views.go \
  src/server/internal/trade/open.go \
  src/server/internal/trade/open_test.go \
  src/server/internal/trade/views.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/VeinDetailScreen.tsx
git commit -m "<ticket> feat: list open shifts and trades over the API"
```

---

### Task 13: Trade a shift from its page (AC-21, AC-25 to AC-30, AC-41, AC-52)

The vein detail gains a trade panel, for a published shift.

- **`api/trades.ts`**: `useTrade` and the five changes. Every change
  reloads trading's queries, the listing views and the notices, so a
  refusal such as `already_decided` shows the panel as it now is (AC-52).
- **`TradePanel`**: the holder releases, with the on-top field and a
  reason where the toggles ask (AC-26), cancels (AC-30) and picks from the
  requests shown with ✅, ⚠️ or 🔶 (AC-29); anyone else sees their own
  results first (AC-28), a greyed Request when a check blocks (AC-25), and
  withdraws. A refusal shows in the reader's language, with the failing
  checks when it carries them (AC-41).
- **`RuleReport`**: an outcome with its symbol, and, expandable, every
  failing check with its limit and actual value, in hours where the
  measure is minutes.
- The detail shows the on-top amount (AC-21) and the trade actions in the
  history.

**Files:**
- Create: `src/web/src/api/trades.ts`, `src/web/src/components/RuleReport.tsx`, `src/web/src/components/TradePanel.tsx`
- Modify: `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/VeinDetailScreen.tsx`
- Test: `src/web/src/components/TradePanel.test.tsx`, `src/web/src/test/trades.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/components/TradePanel.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann } from '../test/roster';
import { serve, session } from '../test/session';
import {
  blocked,
  cat,
  catsAsk,
  catsRequest,
  listing,
  overridable,
  pass,
  trade,
  tradePath,
} from '../test/trades';
import { annMorning, detail, veinPath } from '../test/veins';
import { VeinDetailScreen } from '../screens/VeinDetailScreen';

// openAs serves Ann's morning's page to person, and the given replies.
function openAs(person: { id: string; name: string }, replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () =>
      json(session({ person: { ...person, staffId: 'N0009' }, units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    [`GET ${veinPath()}`]: () => json(detail()),
    ...replies,
  });
}

function show() {
  renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
}

describe('AC-26 to AC-30 the trade panel', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-26 lets the holder offer the shift with an on-top amount and a reason', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ canRelease: true })),
      [`POST ${veinPath()}/release`]: () => json(listing, 201),
    });
    show();
    await userEvent.type(await screen.findByLabelText(/On top of the shift/), '500');
    await userEvent.type(screen.getByLabelText('Reason (optional)'), 'Family');
    await userEvent.click(screen.getByRole('button', { name: 'Offer this shift' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ onTop: 500, reason: 'Family' });
    });
  });

  it('AC-26 asks for a reason where one is required, and hides on-top where it is off', async () => {
    openAs(ann, {
      [`GET ${tradePath()}`]: () =>
        json(trade({ canRelease: true, toggles: { reasonRequired: true, onTop: false } })),
    });
    show();
    expect(await screen.findByLabelText('Reason')).toBeRequired();
    expect(screen.queryByLabelText(/On top of the shift/)).not.toBeInTheDocument();
  });

  it('AC-28 shows Cat her own checks before she requests the shift', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () =>
        json({ request: catsRequest, report: pass }, 201),
    });
    show();
    expect(await screen.findByText('✅ Every check passes')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Request this shift' }));
    await waitFor(() => {
      expect(seen.some((r) => r.method === 'POST' && r.path.endsWith('/requests'))).toBe(true);
    });
  });

  it('AC-25 greys Request for a person a check blocks, with the failing check', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: blocked, canRequest: false })),
    });
    show();
    expect(await screen.findByRole('button', { name: 'Request this shift' })).toBeDisabled();
    expect(screen.getByText('⛔ A rule does not allow it')).toBeInTheDocument();
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });

  it('AC-28 lets Cat withdraw her request', async () => {
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, myRequest: catsAsk })),
      [`POST /api/v1/requests/${catsRequest.id}/withdraw`]: () =>
        json({ ...catsRequest, state: 'withdrawn' }),
    });
    show();
    expect(await screen.findByText('You asked for this shift.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Withdraw my request' }));
    await waitFor(() => {
      expect(seen.some((r) => r.path.endsWith('/withdraw'))).toBe(true);
    });
  });

  it('AC-29 shows the holder each request with its outcome, and picks one', async () => {
    const dee = {
      ...catsRequest,
      id: '00000000-0000-4000-8000-000000000082',
      requester: { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' },
      report: overridable,
    };
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, requests: [catsRequest, dee] })),
      [`POST /api/v1/listings/${listing.id}/pick`]: () =>
        json({ listing: { ...listing, state: 'pending' }, report: pass }),
    });
    show();
    const requests = await screen.findByRole('heading', { name: 'Requests' });
    const list = requests.nextElementSibling as HTMLElement;
    const rows = within(list).getAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('Cat');
    expect(rows[0]).toHaveTextContent('✅ Every check passes');
    expect(rows[1]).toHaveTextContent("🔶 Needs an approver's override");
    expect(rows[1]).toHaveTextContent('Rest between duties: 8 hours, limit 11 hours');
    await userEvent.click(screen.getByRole('button', { name: 'Pick Cat' }));
    await waitFor(() => {
      expect(seen.find((r) => r.path.endsWith('/pick'))?.body).toEqual({
        requestId: catsRequest.id,
      });
    });
  });

  it('AC-30 lets the holder cancel the listing', async () => {
    const seen = openAs(ann, {
      [`GET ${tradePath()}`]: () => json(trade({ listing })),
      [`POST /api/v1/listings/${listing.id}/cancel`]: () =>
        json({ ...listing, state: 'cancelled' }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel the listing' }));
    await waitFor(() => {
      expect(seen.some((r) => r.path.endsWith('/cancel'))).toBe(true);
    });
  });

  it('AC-52 says someone got there first, and shows the listing as it now is', async () => {
    let state: 'open' | 'pending' = 'open';
    const seen = openAs(cat, {
      [`GET ${tradePath()}`]: () =>
        json(
          trade({ listing: { ...listing, state }, myReport: pass, canRequest: state === 'open' }),
        ),
      [`POST /api/v1/listings/${listing.id}/requests`]: () => {
        state = 'pending';
        return apiError(409, 'already_decided');
      },
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Someone else got there first');
    expect(await screen.findByText('Waiting for an approver')).toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'GET' && r.path === tradePath()).length).toBe(2);
  });

  it('AC-41 shows the failing checks a refused request carries', async () => {
    openAs(cat, {
      [`GET ${tradePath()}`]: () => json(trade({ listing, myReport: pass, canRequest: true })),
      [`POST /api/v1/listings/${listing.id}/requests`]: () =>
        apiError(409, 'trade_blocked', { report: blocked }),
    });
    show();
    await userEvent.click(await screen.findByRole('button', { name: 'Request this shift' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('A rule does not allow this trade');
    expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
  });
});
```

Create `src/web/src/test/trades.ts`:

```ts
import type { Listing, Report, Trade, TradeRequest } from '../api/trades';
import { ann } from './roster';
import { annMorning } from './veins';

// The trading screens' fixture: Ann's morning shift of the listing views'
// fixture, offered for trade, and Cat, who asks for it. Plain data.
export const cat = { id: '00000000-0000-4000-8000-000000000032', name: 'Cat' };

// pass is a report whose every check passes.
export const pass: Report = {
  outcome: 'pass',
  results: [{ rule: 'eligibility', side: 'taker', severity: 'block', passed: true }],
};

// blocked is a report whose continuous duty fails at Block: 20 hours of 12.
export const blocked: Report = {
  outcome: 'block',
  results: [
    { rule: 'eligibility', side: 'taker', severity: 'block', passed: true },
    {
      rule: 'duty',
      side: 'taker',
      severity: 'block',
      passed: false,
      measure: 'minutes',
      limit: '720',
      actual: '1200',
    },
  ],
};

// overridable is a report whose rest fails at Override: 8 hours of 11.
export const overridable: Report = {
  outcome: 'override',
  results: [
    {
      rule: 'rest',
      side: 'taker',
      severity: 'override',
      passed: false,
      measure: 'minutes',
      limit: '660',
      actual: '480',
    },
  ],
};

export const listing: Listing = {
  id: '00000000-0000-4000-8000-000000000071',
  shiftId: annMorning.id,
  kind: 'release',
  state: 'open',
  listedBy: ann.id,
  createdAt: '2026-10-21T09:00:00+07:00',
};

// catsAsk is Cat's request of the listing, as she sees it.
export const catsAsk: TradeRequest = {
  id: '00000000-0000-4000-8000-000000000081',
  listingId: listing.id,
  requester: cat,
  state: 'active',
  createdAt: '2026-10-21T10:00:00+07:00',
};

// catsRequest is Cat's request with her results, as the holder sees it.
export const catsRequest: TradeRequest = { ...catsAsk, report: pass };

// trade is the trade panel of Ann's morning, changed by overrides.
export function trade(overrides: Partial<Trade> = {}): Trade {
  return {
    shiftId: annMorning.id,
    cutoffAt: '2026-11-01T08:00:00+07:00',
    toggles: { reasonRequired: false, onTop: true },
    canRelease: false,
    canRequest: false,
    requests: [],
    ...overrides,
  };
}

// tradePath is the API path of shift id's trade panel.
export function tradePath(id = annMorning.id): string {
  return `/api/v1/shifts/${id}/trade`;
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
pnpm vitest run src/components/TradePanel.test.tsx
```

Expected: all 9 tests fail: the page has no trade panel ("Unable to find a label with the text of: /On top of the shift/", "Unable to find role=\"button\" and name \"Request this shift\"").

- [ ] **Step 3: Write the queries**

Create `src/web/src/api/trades.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap } from './client';
import { noticeKeys } from './notices';
import type { components } from './schema';
import { isID, veinKeys } from './veins';

export type Report = components['schemas']['Report'];
export type RuleResult = components['schemas']['RuleResult'];
export type Listing = components['schemas']['Listing'];
export type TradeRequest = components['schemas']['TradeRequest'];
export type Trade = components['schemas']['Trade'];

// tradeKeys are the query keys of trading's data (Plan 8). Every change
// reloads them all, with the listing views and the notices, so that a
// refusal such as already_decided shows the view as it now is (AC-52).
export const tradeKeys = {
  all: ['trades'] as const,
  panel: (shiftId: string) => ['trades', 'panel', shiftId] as const,
};

// changed are the keys a trade's change reloads beside tradeKeys.all.
const changed = [veinKeys.all, noticeKeys.all];

// useTrade is a shift's trade panel for the person (AC-25 to AC-29). It
// names staff, so the cache drops it as soon as no screen shows it.
export function useTrade(shiftId: string) {
  return useQuery({
    queryKey: tradeKeys.panel(shiftId),
    queryFn: async () =>
      unwrap(await api.GET('/shifts/{id}/trade', { params: { path: { id: shiftId } } })),
    enabled: isID(shiftId),
    gcTime: 0,
  });
}

// useRelease lists the person's shift, with an on-top amount and a reason
// (AC-26).
export function useRelease() {
  return useChange(
    tradeKeys.all,
    async ({ shiftId, ...body }: { shiftId: string; onTop?: number; reason?: string }) =>
      unwrap(await api.POST('/shifts/{id}/release', { params: { path: { id: shiftId } }, body })),
    changed,
  );
}

// useCancelListing cancels the person's listing (AC-30).
export function useCancelListing() {
  return useChange(
    tradeKeys.all,
    async (listingId: string) =>
      unwrap(await api.POST('/listings/{id}/cancel', { params: { path: { id: listingId } } })),
    changed,
  );
}

// useRequestListing requests a listing for the person (AC-28).
export function useRequestListing() {
  return useChange(
    tradeKeys.all,
    async (listingId: string) =>
      unwrap(await api.POST('/listings/{id}/requests', { params: { path: { id: listingId } } })),
    changed,
  );
}

// useWithdrawRequest withdraws the person's request (AC-28).
export function useWithdrawRequest() {
  return useChange(
    tradeKeys.all,
    async (requestId: string) =>
      unwrap(await api.POST('/requests/{id}/withdraw', { params: { path: { id: requestId } } })),
    changed,
  );
}

// usePick picks a request of the person's listing (AC-29).
export function usePick() {
  return useChange(
    tradeKeys.all,
    async ({ listingId, requestId }: { listingId: string; requestId: string }) =>
      unwrap(
        await api.POST('/listings/{id}/pick', {
          params: { path: { id: listingId } },
          body: { requestId },
        }),
      ),
    changed,
  );
}

// reportOf is the report a refusal carries in its params, such as
// trade_blocked's (AC-38, AC-41), or undefined.
export function reportOf(error: unknown): Report | undefined {
  if (typeof error !== 'object' || error === null || !('params' in error)) {
    return undefined;
  }
  const { params } = error as { params: Record<string, unknown> };
  const report = params.report as Report | undefined;
  return report && Array.isArray(report.results) ? report : undefined;
}
```

- [ ] **Step 4: Write the panel**

Create `src/web/src/components/RuleReport.tsx`:

```tsx
'use client';

import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import type { Report, RuleResult } from '../api/trades';

// RuleReport shows a check's outcome, its symbol and words (AC-29: pass,
// warnings, needs an override; AC-41: blocked), and, expandable, every
// failing check with its limit and actual value (AC-25, AC-42). A blocked
// or overridable report opens with its detail shown.
export function RuleReport({ report }: { report: Report }) {
  const { t } = useTranslation();
  const failing = report.results.filter((r) => !r.passed);
  return (
    <div className="flex flex-col gap-1">
      <p>{t(`trade.outcome.${report.outcome}`)}</p>
      {failing.length > 0 && (
        <details open={report.outcome === 'block' || report.outcome === 'override'}>
          <summary className="cursor-pointer text-sm">{t('trade.detail')}</summary>
          <ul className="ms-4 list-disc text-sm">
            {failing.map((r, i) => (
              <li key={i}>{failureText(t, r)}</li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

// failureText is one failing check in words: an eligibility check by what
// failed, any other by its limit and the actual value, for the holder when
// it is the holder's (the trade quota).
function failureText(t: TFunction, r: RuleResult): string {
  const rule = t(`trade.rule.${r.rule}`);
  const text =
    r.rule === 'eligibility'
      ? t('trade.failedCheck', { rule, check: t(`trade.check.${r.detail ?? 'other'}`) })
      : t('trade.failed', {
          rule,
          actual: amount(t, r.actual, r.measure),
          limit: amount(t, r.limit, r.measure),
        });
  return r.side === 'holder' ? t('trade.forHolder', { text }) : text;
}

// amount is a limit or an actual value in words: minutes as hours, a
// count as it is.
function amount(t: TFunction, value: string | undefined, measure: RuleResult['measure']): string {
  const n = Number(value);
  if (value === undefined || value === '' || Number.isNaN(n)) {
    return '—';
  }
  if (measure === 'minutes') {
    return t('trade.hours', { count: Math.round((n / 60) * 10) / 10 });
  }
  return String(n);
}
```

Create `src/web/src/components/TradePanel.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  reportOf,
  useCancelListing,
  usePick,
  useRelease,
  useRequestListing,
  useTrade,
  useWithdrawRequest,
  type Listing,
  type Trade,
} from '../api/trades';
import { formatInstant } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { RuleReport } from './RuleReport';

const button = 'self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50';

// TradePanel is a published shift's trading (AC-25 to AC-30): the holder
// releases it, with an on-top amount and a reason where its toggles ask
// (AC-26, AC-44), cancels the listing, and picks a request from those
// shown with their results (AC-29); anyone else sees their own results
// before requesting it (AC-28), a greyed Request when they cannot (AC-25),
// and withdraws their request. A refusal shows in the reader's language,
// with the failing checks when it carries them; the panel then shows the
// listing as it now is (AC-52).
export function TradePanel({
  shiftId,
  zone,
  holder,
}: {
  shiftId: string;
  zone: string;
  holder: boolean;
}) {
  const { t, i18n } = useTranslation();
  const trade = useTrade(shiftId);
  const titleId = useId();
  const tr = trade.data;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3">
      <h2 id={titleId} className="font-semibold">
        {t('trade.title')}
      </h2>
      <ErrorMessage error={trade.error} />
      {trade.isPending && trade.fetchStatus !== 'idle' && <p>{t('app.loading')}</p>}
      {tr && (
        <>
          <p className="text-sm text-slate-600">
            {t('trade.cutoff', { at: formatInstant(tr.cutoffAt, zone, i18n.language) })}
          </p>
          {tr.listing ? (
            <ListingView trade={tr} listing={tr.listing} holder={holder} />
          ) : tr.canRelease ? (
            <ReleaseForm trade={tr} />
          ) : (
            <p>{t('trade.notListed')}</p>
          )}
        </>
      )}
    </section>
  );
}

// ReleaseForm releases the holder's shift (AC-26).
function ReleaseForm({ trade }: { trade: Trade }) {
  const { t } = useTranslation();
  const release = useRelease();
  const [onTop, setOnTop] = useState('');
  const [reason, setReason] = useState('');
  const ids = { onTop: useId(), reason: useId() };
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        release.mutate({
          shiftId: trade.shiftId,
          ...(trade.toggles.onTop && onTop !== '' ? { onTop: Number(onTop) } : {}),
          ...(reason.trim() !== '' ? { reason } : {}),
        });
      }}
    >
      {trade.toggles.onTop && (
        <>
          <label htmlFor={ids.onTop}>{t('trade.onTop')}</label>
          <input
            id={ids.onTop}
            type="number"
            inputMode="numeric"
            min={0}
            max={100000}
            step={1}
            value={onTop}
            onChange={(e) => {
              setOnTop(e.target.value);
            }}
            className="rounded border border-slate-400 px-2 py-1"
          />
        </>
      )}
      <label htmlFor={ids.reason}>
        {trade.toggles.reasonRequired ? t('trade.reasonRequired') : t('trade.reason')}
      </label>
      <textarea
        id={ids.reason}
        maxLength={500}
        required={trade.toggles.reasonRequired}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value);
        }}
        className="rounded border border-slate-400 px-2 py-1"
      />
      <ErrorMessage error={release.error} />
      <button type="submit" disabled={release.isPending} className={button}>
        {t('trade.release')}
      </button>
    </form>
  );
}

// ListingView is a listed shift: its state and offer, then the holder's
// requests to pick from, or the person's own results and request.
function ListingView({
  trade,
  listing: l,
  holder,
}: {
  trade: Trade;
  listing: Listing;
  holder: boolean;
}) {
  const { t } = useTranslation();
  const cancel = useCancelListing();
  const pick = usePick();
  const ask = useRequestListing();
  const withdraw = useWithdrawRequest();
  const error = cancel.error ?? pick.error ?? ask.error ?? withdraw.error;
  const failed = reportOf(error);
  const mine = trade.myRequest;
  return (
    <div className="flex flex-col gap-3">
      <p>{t(`trade.state.${l.state}`)}</p>
      {l.onTop !== undefined && <p>{t('trade.offer', { amount: l.onTop })}</p>}
      {l.reason && <p className="text-sm">{t('trade.because', { reason: l.reason })}</p>}
      <ErrorMessage error={error} />
      {failed && <RuleReport report={failed} />}
      {holder && (
        <>
          <h3 className="font-medium">{t('trade.requests')}</h3>
          {trade.requests.length === 0 && <p>{t('trade.noRequests')}</p>}
          <ul className="flex flex-col divide-y">
            {trade.requests.map((r) => (
              <li key={r.id} className="flex flex-col gap-1 py-2">
                <span className="font-medium">{r.requester.name}</span>
                {r.report && <RuleReport report={r.report} />}
                {l.state === 'open' && (
                  <button
                    type="button"
                    disabled={pick.isPending || r.report?.outcome === 'block'}
                    className={button}
                    onClick={() => {
                      pick.mutate({ listingId: l.id, requestId: r.id });
                    }}
                  >
                    {t('trade.pick', { name: r.requester.name })}
                  </button>
                )}
                {r.state === 'picked' && <span className="text-sm">{t('trade.picked')}</span>}
              </li>
            ))}
          </ul>
          {l.kind === 'release' && (
            <button
              type="button"
              disabled={cancel.isPending}
              className={button}
              onClick={() => {
                cancel.mutate(l.id);
              }}
            >
              {t('trade.cancel')}
            </button>
          )}
        </>
      )}
      {!holder && (
        <>
          <h3 className="font-medium">{t('trade.yourChecks')}</h3>
          {trade.myReport && <RuleReport report={trade.myReport} />}
          {mine ? (
            <>
              <p>{t(`trade.request.${mine.state}`)}</p>
              <button
                type="button"
                disabled={withdraw.isPending}
                className={button}
                onClick={() => {
                  withdraw.mutate(mine.id);
                }}
              >
                {t('trade.withdraw')}
              </button>
            </>
          ) : (
            <button
              type="button"
              disabled={!trade.canRequest || ask.isPending}
              className={button}
              onClick={() => {
                ask.mutate(l.id);
              }}
            >
              {t('trade.ask')}
            </button>
          )}
        </>
      )}
    </div>
  );
}
```

Change `src/web/src/screens/VeinDetailScreen.tsx`:

```diff
diff --git a/src/web/src/screens/VeinDetailScreen.tsx b/src/web/src/screens/VeinDetailScreen.tsx
index 5aece3d..f4e9f5f 100644
--- a/src/web/src/screens/VeinDetailScreen.tsx
+++ b/src/web/src/screens/VeinDetailScreen.tsx
@@ -5,10 +5,12 @@ import { useSearchParams } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useShiftTypes, useTracks, useUnits, type ShiftType, type Track } from '../api/admin';
 import { ApiError } from '../api/client';
+import { useSession } from '../api/queries';
 import { dayLink, isID, unitPath, useVein, type VeinChange, type VeinEvent } from '../api/veins';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { ShiftBadge } from '../components/ShiftBadge';
 import { ShiftTimes } from '../components/ShiftTimes';
+import { TradePanel } from '../components/TradePanel';
 import { formatDate, formatInstant, isDate, isTimeZone } from '../i18n/format';
 
 // VeinDetailScreen shows one shift, which /shifts/detail?id=… names (AC-21):
@@ -26,6 +28,7 @@ export function VeinDetailScreen() {
   const units = useUnits();
   const tracks = useTracks();
   const types = useShiftTypes();
+  const session = useSession();
   const error = vein.error ?? units.error ?? tracks.error ?? types.error;
   const missing = !isID(id) || (vein.error instanceof ApiError && vein.error.code === 'not_found');
   const v = vein.data;
@@ -77,7 +80,20 @@ export function VeinDetailScreen() {
               {t(`vein.statuses.${v.status}`)}
               {v.rosterStatus === 'draft' && ` · ${t('vein.draft')}`}
             </dd>
+            {v.listing?.onTop !== undefined && (
+              <>
+                <dt className="font-medium">{t('vein.onTop')}</dt>
+                <dd>{t('trade.baht', { amount: v.listing.onTop })}</dd>
+              </>
+            )}
           </dl>
+          {v.rosterStatus === 'published' && (
+            <TradePanel
+              shiftId={v.id}
+              zone={zone}
+              holder={v.holder !== undefined && v.holder.id === session.data?.person.id}
+            />
+          )}
           <Link href={dayLink(v.date)} className="self-start underline">
             {t('vein.day')}
           </Link>
@@ -113,7 +129,7 @@ export function VeinDetailScreen() {
 
 // actionKey is the text key of an event's action; one this app does not
 // know yet reads as a change.
-function actionKey(e: VeinEvent): 'created' | 'updated' | 'published' | 'other' {
+function actionKey(e: VeinEvent): string {
   switch (e.action) {
     case 'shift.created':
       return 'created';
@@ -121,6 +137,16 @@ function actionKey(e: VeinEvent): 'created' | 'updated' | 'published' | 'other'
       return 'updated';
     case 'roster.published':
       return 'published';
+    case 'listing.released':
+    case 'listing.cancelled':
+    case 'listing.expired':
+    case 'listing.approved':
+    case 'listing.rejected':
+    case 'request.created':
+    case 'request.withdrawn':
+    case 'vacancy.posted':
+    case 'shift.reassigned':
+      return e.action.replace('.', '_');
     default:
       return 'other';
   }
```

- [ ] **Step 5: Write the texts**

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index c9dd498..50708f6 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -577,7 +577,16 @@
       "created": "{{actor}} added this shift",
       "updated": "{{actor}} changed this shift",
       "published": "{{actor}} published the roster",
-      "other": "{{actor}} changed this shift"
+      "other": "{{actor}} changed this shift",
+      "listing_released": "{{actor}} offered this shift for trade",
+      "listing_cancelled": "{{actor}} cancelled the listing",
+      "listing_expired": "The listing expired at the cutoff",
+      "listing_approved": "{{actor}} approved the trade",
+      "listing_rejected": "{{actor}} rejected the trade",
+      "request_created": "{{actor}} asked for this shift",
+      "request_withdrawn": "{{actor}} withdrew a request",
+      "vacancy_posted": "{{actor}} posted this vacancy",
+      "shift_reassigned": "{{actor}} reassigned this shift"
     },
     "fields": {
       "date": "Date",
@@ -588,7 +597,8 @@
       "onTop": "On top (baht)",
       "reason": "Reason"
     },
-    "change": "{{field}}: {{from}} → {{to}}"
+    "change": "{{field}}: {{from}} → {{to}}",
+    "onTop": "On top"
   },
   "veins": {
     "home": "Back to home",
@@ -615,5 +625,70 @@
     "next": "Next month",
     "day": "{{date}}: {{codes}}",
     "dayFree": "{{date}}: no shift"
+  },
+  "trade": {
+    "title": "Trade",
+    "cutoff": "Trading stops at {{at}}.",
+    "notListed": "This shift is not offered for trade.",
+    "onTop": "On top of the shift's pay (baht, optional)",
+    "reason": "Reason (optional)",
+    "reasonRequired": "Reason",
+    "release": "Offer this shift",
+    "state": {
+      "open": "Offered for trade",
+      "pending": "Waiting for an approver",
+      "approved": "Traded",
+      "cancelled": "Cancelled",
+      "expired": "Expired"
+    },
+    "offer": "{{amount}} baht on top",
+    "baht": "{{amount}} baht",
+    "because": "Reason: {{reason}}",
+    "requests": "Requests",
+    "noRequests": "No one has asked for it yet.",
+    "pick": "Pick {{name}}",
+    "picked": "Picked; waiting for an approver",
+    "cancel": "Cancel the listing",
+    "yourChecks": "Your checks",
+    "ask": "Request this shift",
+    "withdraw": "Withdraw my request",
+    "request": {
+      "active": "You asked for this shift.",
+      "picked": "The holder picked you; waiting for an approver.",
+      "approved": "Approved.",
+      "withdrawn": "Withdrawn.",
+      "rejected": "Rejected.",
+      "declined": "Declined."
+    },
+    "outcome": {
+      "pass": "✅ Every check passes",
+      "warn": "⚠️ Passes, with warnings",
+      "override": "🔶 Needs an approver's override",
+      "block": "⛔ A rule does not allow it"
+    },
+    "detail": "Which checks failed",
+    "failed": "{{rule}}: {{actual}}, limit {{limit}}",
+    "failedCheck": "{{rule}}: {{check}}",
+    "forHolder": "For the holder: {{text}}",
+    "hours_one": "{{count}} hour",
+    "hours_other": "{{count}} hours",
+    "rule": {
+      "eligibility": "Eligibility",
+      "overlap": "Overlapping shifts",
+      "cutoff": "Trade cutoff",
+      "rest": "Rest between duties",
+      "duty": "Continuous duty",
+      "week": "Hours in 7 days",
+      "days": "Days in a row",
+      "type_quota": "Shift-type quota",
+      "trade_quota": "Trades this month"
+    },
+    "check": {
+      "boundary": "outside your trading boundary",
+      "level": "above your unit's level",
+      "track": "another profession's shift",
+      "rank": "your rank is below the shift's minimum",
+      "other": "not eligible"
+    }
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 5001c53..91087aa 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -572,7 +572,16 @@
       "created": "{{actor}} เพิ่มเวรนี้",
       "updated": "{{actor}} แก้ไขเวรนี้",
       "published": "{{actor}} ประกาศตารางเวร",
-      "other": "{{actor}} เปลี่ยนแปลงเวรนี้"
+      "other": "{{actor}} เปลี่ยนแปลงเวรนี้",
+      "listing_released": "{{actor}} ประกาศแลกเวรนี้",
+      "listing_cancelled": "{{actor}} ยกเลิกประกาศ",
+      "listing_expired": "ประกาศหมดอายุเมื่อถึงเวลาปิดรับ",
+      "listing_approved": "{{actor}} อนุมัติการแลก",
+      "listing_rejected": "{{actor}} ไม่อนุมัติการแลก",
+      "request_created": "{{actor}} ขอรับเวรนี้",
+      "request_withdrawn": "{{actor}} ถอนคำขอ",
+      "vacancy_posted": "{{actor}} ประกาศเวรว่างนี้",
+      "shift_reassigned": "{{actor}} มอบเวรนี้ให้ผู้อื่น"
     },
     "fields": {
       "date": "วันที่",
@@ -583,7 +592,8 @@
       "onTop": "เงินเพิ่ม (บาท)",
       "reason": "เหตุผล"
     },
-    "change": "{{field}}: {{from}} → {{to}}"
+    "change": "{{field}}: {{from}} → {{to}}",
+    "onTop": "เงินเพิ่ม"
   },
   "veins": {
     "home": "กลับหน้าแรก",
@@ -610,5 +620,70 @@
     "next": "เดือนถัดไป",
     "day": "{{date}}: {{codes}}",
     "dayFree": "{{date}}: ไม่มีเวร"
+  },
+  "trade": {
+    "title": "แลกเวร",
+    "cutoff": "ปิดรับการแลกเวลา {{at}}",
+    "notListed": "เวรนี้ไม่ได้ประกาศแลก",
+    "onTop": "เงินเพิ่มจากค่าเวร (บาท ไม่บังคับ)",
+    "reason": "เหตุผล (ไม่บังคับ)",
+    "reasonRequired": "เหตุผล",
+    "release": "ประกาศแลกเวรนี้",
+    "state": {
+      "open": "ประกาศแลกอยู่",
+      "pending": "รอผู้อนุมัติ",
+      "approved": "แลกแล้ว",
+      "cancelled": "ยกเลิกแล้ว",
+      "expired": "หมดอายุ"
+    },
+    "offer": "เงินเพิ่ม {{amount}} บาท",
+    "baht": "{{amount}} บาท",
+    "because": "เหตุผล: {{reason}}",
+    "requests": "คำขอ",
+    "noRequests": "ยังไม่มีผู้ขอ",
+    "pick": "เลือก {{name}}",
+    "picked": "ถูกเลือกแล้ว รอผู้อนุมัติ",
+    "cancel": "ยกเลิกประกาศ",
+    "yourChecks": "ผลการตรวจของคุณ",
+    "ask": "ขอรับเวรนี้",
+    "withdraw": "ถอนคำขอของฉัน",
+    "request": {
+      "active": "คุณขอรับเวรนี้แล้ว",
+      "picked": "ผู้ถือเวรเลือกคุณแล้ว รอผู้อนุมัติ",
+      "approved": "อนุมัติแล้ว",
+      "withdrawn": "ถอนแล้ว",
+      "rejected": "ไม่อนุมัติ",
+      "declined": "ถูกปฏิเสธ"
+    },
+    "outcome": {
+      "pass": "✅ ผ่านทุกข้อ",
+      "warn": "⚠️ ผ่าน แต่มีคำเตือน",
+      "override": "🔶 ต้องให้ผู้อนุมัติยกเว้นกฎ",
+      "block": "⛔ กฎไม่อนุญาต"
+    },
+    "detail": "ข้อที่ไม่ผ่าน",
+    "failed": "{{rule}}: {{actual}} เกณฑ์ {{limit}}",
+    "failedCheck": "{{rule}}: {{check}}",
+    "forHolder": "สำหรับผู้ถือเวร: {{text}}",
+    "hours_one": "{{count}} ชั่วโมง",
+    "hours_other": "{{count}} ชั่วโมง",
+    "rule": {
+      "eligibility": "คุณสมบัติ",
+      "overlap": "เวรซ้อนกัน",
+      "cutoff": "เวลาปิดรับการแลก",
+      "rest": "เวลาพักระหว่างเวร",
+      "duty": "เวลาทำงานต่อเนื่อง",
+      "week": "ชั่วโมงใน 7 วัน",
+      "days": "จำนวนวันติดต่อกัน",
+      "type_quota": "โควตาประเภทเวร",
+      "trade_quota": "จำนวนการแลกในเดือน"
+    },
+    "check": {
+      "boundary": "อยู่นอกขอบเขตการแลกของคุณ",
+      "level": "อยู่สูงกว่าระดับหน่วยของคุณ",
+      "track": "เป็นเวรของสายงานอื่น",
+      "rank": "ระดับของคุณต่ำกว่าระดับขั้นต่ำของเวร",
+      "other": "ไม่ผ่านคุณสมบัติ"
+    }
   }
 }
```

- [ ] **Step 6: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0.

- [ ] **Step 7: Commit**

From the repository root:

```sh
git add src/web/src/api/trades.ts \
  src/web/src/components/RuleReport.tsx \
  src/web/src/components/TradePanel.test.tsx \
  src/web/src/components/TradePanel.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/VeinDetailScreen.tsx \
  src/web/src/test/trades.ts
git commit -m "<ticket> feat: trade a shift from its page"
```

---

### Task 14: Decide trades in the browser (AC-32, AC-33, AC-36 to AC-40, AC-55)

Four screens for approvers, each a page under `(member)` (D18).

- **`/approvals`**: the queue, each trade with who gives and who takes it,
  each vacancy with its requests, leading to the decision; a person who
  approves nothing is told so and asks the API nothing.
- **`/approvals/decide?listing=…`**: the shift, and each request rechecked
  with its results. Approve where every check passes or warns; only
  "Approve with override" where a check fails at Override, enabled with
  the Rule Override permission and a reason (AC-37); no approval where one
  blocks (AC-38); Reject with an optional reason (AC-39). An expiry says
  so (AC-55).
- **`/vacancies/new`**: unit, date, type and minimum rank, by default the
  lowest (AC-32); posted, it opens the shift.
- **`/shifts/reassign?id=…`**: the candidates with their results, a
  required reason, and "Reassign with override" where a check fails
  (AC-40). Inside the cutoff, the trade panel leads a person who may
  reassign there; the panel reads the clock once, when it opens.

**Files:**
- Create: `src/web/app/(member)/approvals/decide/page.tsx`, `src/web/app/(member)/approvals/page.tsx`, `src/web/app/(member)/shifts/reassign/page.tsx`, `src/web/app/(member)/vacancies/new/page.tsx`, `src/web/src/screens/ApprovalsScreen.tsx`, `src/web/src/screens/DecisionScreen.tsx`, `src/web/src/screens/ReassignScreen.tsx`, `src/web/src/screens/VacancyScreen.tsx`
- Modify: `src/web/src/api/trades.ts`, `src/web/src/components/TradePanel.tsx`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/VeinDetailScreen.tsx`
- Test: `src/web/src/components/TradePanel.test.tsx`, `src/web/src/screens/Approvals.test.tsx`

- [ ] **Step 1: Write the failing tests**

Change `src/web/src/components/TradePanel.test.tsx`:

```diff
diff --git a/src/web/src/components/TradePanel.test.tsx b/src/web/src/components/TradePanel.test.tsx
index 8d381be..ddabdb7 100644
--- a/src/web/src/components/TradePanel.test.tsx
+++ b/src/web/src/components/TradePanel.test.tsx
@@ -175,4 +175,35 @@ describe('AC-26 to AC-30 the trade panel', () => {
     expect(await screen.findByRole('alert')).toHaveTextContent('A rule does not allow this trade');
     expect(screen.getByText('Continuous duty: 20 hours, limit 12 hours')).toBeInTheDocument();
   });
+
+  it('AC-40 leads a person who may reassign shifts to reassign one inside its cutoff', async () => {
+    const past = trade({ cutoffAt: '2020-01-01T08:00:00+07:00' });
+    serve({
+      'GET /api/v1/session': () =>
+        json(
+          session({
+            units: [ward.id],
+            grants: [{ unitId: ward.id, permissions: ['shift.reassign'] }],
+          }),
+        ),
+      'GET /api/v1/units': () => json(units),
+      'GET /api/v1/tracks': () => json([nursing]),
+      'GET /api/v1/shift-types': () => json([morning]),
+      [`GET ${veinPath()}`]: () => json(detail()),
+      [`GET ${tradePath()}`]: () => json(past),
+    });
+    show();
+    expect(
+      await screen.findByRole('link', { name: 'Reassign this shift in an emergency' }),
+    ).toHaveAttribute('href', `/shifts/reassign?id=${annMorning.id}`);
+  });
+
+  it('AC-40 offers no reassignment to a person who may not reassign', async () => {
+    openAs(cat, {
+      [`GET ${tradePath()}`]: () => json(trade({ cutoffAt: '2020-01-01T08:00:00+07:00' })),
+    });
+    show();
+    expect(await screen.findByText(/Trading stops at/)).toBeInTheDocument();
+    expect(screen.queryByRole('link', { name: /Reassign/ })).not.toBeInTheDocument();
+  });
 });
```

Create `src/web/src/screens/Approvals.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Session } from '../api/client';
import type { Approval, Decision } from '../api/trades';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { router } from '../test/navigation';
import { renderAt } from '../test/render';
import { ann } from '../test/roster';
import { serve, session } from '../test/session';
import { blocked, cat, catsRequest, listing, overridable, pass } from '../test/trades';
import { annMorning, vein } from '../test/veins';
import { ApprovalsScreen } from './ApprovalsScreen';
import { DecisionScreen } from './DecisionScreen';
import { ReassignScreen } from './ReassignScreen';
import { VacancyScreen } from './VacancyScreen';

const paula = { id: '00000000-0000-4000-8000-000000000039', staffId: 'P0009', name: 'Paula' };
const pending = { ...listing, state: 'pending' as const, pickedRequestId: catsRequest.id };
const decisionPath = `/api/v1/listings/${listing.id}/decision`;

// as serves the approvers' screens to Paula, holding permissions at Ward 5,
// and the given replies.
function as(permissions: Session['grants'][number]['permissions'], replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () =>
      json(
        session({ person: paula, grants: [{ unitId: ward.id, permissions }], units: [ward.id] }),
      ),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    ...replies,
  });
}

function decision(overrides: Partial<Decision> = {}): Decision {
  return {
    listing: pending,
    shift: annMorning,
    cutoffAt: '2026-11-01T08:00:00+07:00',
    mayOverride: false,
    requests: [catsRequest],
    ...overrides,
  };
}

function decide() {
  renderAt(<DecisionScreen />, `/approvals/decide?listing=${listing.id}`);
}

describe('AC-33 the approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-33 lists each pending trade with who gives and who takes it, leading to its decision', async () => {
    const vacancy = vein('00000000-0000-4000-8000-000000000063', morning, 5, null);
    const approvals: Approval[] = [
      { listing: pending, shift: annMorning, picked: cat, requests: 1 },
      {
        listing: { ...listing, id: '00000000-0000-4000-8000-000000000072', kind: 'vacancy' },
        shift: vacancy,
        requests: 2,
      },
    ];
    as(['trade.approve', 'vacancy.post'], {
      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals }),
    });
    renderAt(<ApprovalsScreen />, '/approvals');
    const release = await screen.findByText(`Ward 5 · ${ann.name} → Cat`);
    expect(release.closest('a')).toHaveAttribute('href', `/approvals/decide?listing=${listing.id}`);
    expect(screen.getByText('Ward 5 · Vacancy · 2 requests')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Post a vacancy' })).toHaveAttribute(
      'href',
      '/vacancies/new',
    );
  });

  it('AC-33 tells a person who approves nothing so, and asks the API nothing', async () => {
    const seen = as([], {});
    renderAt(<ApprovalsScreen />, '/approvals');
    expect(await screen.findByText('You do not approve trades.')).toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/approvals')).toBe(false);
  });
});

describe('AC-36 to AC-39 and AC-55 a decision', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-36 approves a request every check passes', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [`POST /api/v1/listings/${listing.id}/approve`]: () =>
        json({ listing: { ...pending, state: 'approved' }, report: pass }),
    });
    decide();
    expect(await screen.findByText('✅ Every check passes')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Approve' }));
    expect(await screen.findByText('Approved: Cat now holds the shift.')).toBeInTheDocument();
    expect(seen.find((r) => r.method === 'POST')?.body).toEqual({ requestId: catsRequest.id });
  });

  it('AC-37 approves a request a check fails at Override only with override and a reason', async () => {
    const seen = as(['trade.approve', 'rule.override'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ mayOverride: true, requests: [{ ...catsRequest, report: overridable }] })),
      [`POST /api/v1/listings/${listing.id}/approve`]: () =>
        json({ listing: { ...pending, state: 'approved' }, report: overridable }),
    });
    decide();
    const button = await screen.findByRole('button', { name: 'Approve with override' });
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
    expect(button).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Why you override the rule'), 'Short-staffed');
    await userEvent.click(button);
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({
        requestId: catsRequest.id,
        override: true,
        reason: 'Short-staffed',
      });
    });
  });

  it('AC-37 tells an approver without Rule Override that they cannot override', async () => {
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ requests: [{ ...catsRequest, report: overridable }] })),
    });
    decide();
    expect(
      await screen.findByText(
        'A rule needs an override, which needs the Rule Override permission.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve with override' })).toBeDisabled();
  });

  it('AC-38 offers no approval of a request a check blocks, and shows why', async () => {
    as(['trade.approve', 'rule.override'], {
      [`GET ${decisionPath}`]: () =>
        json(decision({ mayOverride: true, requests: [{ ...catsRequest, report: blocked }] })),
    });
    decide();
    expect(await screen.findByText(/Continuous duty/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Approve/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reject' })).toBeInTheDocument();
  });

  it('AC-39 rejects a request with a reason', async () => {
    const seen = as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [`POST /api/v1/listings/${listing.id}/reject`]: () => json({ ...listing, state: 'open' }),
    });
    decide();
    await userEvent.type(await screen.findByLabelText('Reason (optional)'), 'Needed here');
    await userEvent.click(screen.getByRole('button', { name: 'Reject' }));
    expect(await screen.findByText('Rejected: the shift is offered again.')).toBeInTheDocument();
    expect(seen.find((r) => r.method === 'POST')?.body).toEqual({
      requestId: catsRequest.id,
      reason: 'Needed here',
    });
  });

  it('AC-55 says a decision after the cutoff found the listing expired', async () => {
    as(['trade.approve'], {
      [`GET ${decisionPath}`]: () => json(decision()),
      [`POST /api/v1/listings/${listing.id}/approve`]: () => apiError(409, 'expired'),
    });
    decide();
    await userEvent.click(await screen.findByRole('button', { name: 'Approve' }));
    expect(
      await screen.findByText('The cutoff passed before you decided, so the listing has expired.'),
    ).toBeInTheDocument();
  });
});

describe('AC-32 posting a vacancy', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-32 posts a vacancy at the lowest rank by default and opens it', async () => {
    const posted = vein('00000000-0000-4000-8000-000000000064', morning, 20, null);
    const seen = as(['vacancy.post'], {
      [`POST /api/v1/units/${ward.id}/vacancies`]: () =>
        json({ listing: { ...listing, kind: 'vacancy', shiftId: posted.id }, shift: posted }, 201),
    });
    renderAt(<VacancyScreen />, '/vacancies/new');
    await screen.findByRole('option', { name: /Ward 5/ });
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('Date'), '2026-11-20');
    await userEvent.selectOptions(screen.getByLabelText('Shift type'), morning.id ?? '');
    expect(await screen.findByRole('option', { name: 'Lowest rank (PN)' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Post the vacancy' }));
    await waitFor(() => {
      expect(router.push).toHaveBeenCalledWith(`/shifts/detail?id=${posted.id}`);
    });
    expect(seen.find((r) => r.method === 'POST')?.body).toEqual({
      date: '2026-11-20',
      shiftTypeId: morning.id,
    });
  });
});

describe('AC-40 an emergency reassignment', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const dee = { id: '00000000-0000-4000-8000-000000000033', name: 'Dee' };
  const candidatesPath = `/api/v1/shifts/${annMorning.id}/candidates`;

  it('AC-40 reassigns the shift to a candidate every check passes, with a reason', async () => {
    const seen = as(['shift.reassign'], {
      [`GET ${candidatesPath}`]: () =>
        json({ mayOverride: false, candidates: [{ person: dee, report: pass }] }),
      [`POST /api/v1/shifts/${annMorning.id}/reassign`]: () =>
        json({ shift: { ...annMorning, holder: dee, status: 'traded' }, report: pass }),
    });
    renderAt(<ReassignScreen />, `/shifts/reassign?id=${annMorning.id}`);
    await userEvent.click(await screen.findByRole('radio', { name: /Dee/ }));
    const submit = screen.getByRole('button', { name: 'Reassign' });
    expect(submit).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Reason'), 'Ann is sick');
    await userEvent.click(submit);
    expect(await screen.findByText('Reassigned: Dee now holds the shift.')).toBeInTheDocument();
    expect(seen.find((r) => r.method === 'POST')?.body).toEqual({
      personId: dee.id,
      reason: 'Ann is sick',
    });
  });

  it('AC-40 needs an override for a candidate a check blocks', async () => {
    const seen = as(['shift.reassign', 'rule.override'], {
      [`GET ${candidatesPath}`]: () =>
        json({ mayOverride: true, candidates: [{ person: cat, report: blocked }] }),
      [`POST /api/v1/shifts/${annMorning.id}/reassign`]: () =>
        json({ shift: { ...annMorning, holder: cat, status: 'traded' }, report: blocked }),
    });
    renderAt(<ReassignScreen />, `/shifts/reassign?id=${annMorning.id}`);
    await userEvent.click(await screen.findByRole('radio', { name: /Cat/ }));
    await userEvent.type(screen.getByLabelText('Reason'), 'No one else');
    await userEvent.click(screen.getByRole('button', { name: 'Reassign with override' }));
    await waitFor(() => {
      expect(seen.find((r) => r.method === 'POST')?.body).toEqual({
        personId: cat.id,
        reason: 'No one else',
        override: true,
      });
    });
  });

  it('AC-40 says when the shift is not yet inside its cutoff', async () => {
    as(['shift.reassign'], { [`GET ${candidatesPath}`]: () => apiError(409, 'not_urgent') });
    renderAt(<ReassignScreen />, `/shifts/reassign?id=${annMorning.id}`);
    expect(
      await screen.findByText("This shift's cutoff has not been reached: it can still be traded."),
    ).toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Run them to see them fail**

```sh
pnpm vitest run src/screens/Approvals.test.tsx src/components/TradePanel.test.tsx
```

Expected: `Approvals.test.tsx` fails to load: `Failed to resolve import "./ApprovalsScreen"`; in `TradePanel.test.tsx`, 1 of 11 tests fails: no link "Reassign this shift in an emergency".

- [ ] **Step 3: Write the queries**

Change `src/web/src/api/trades.ts`:

```diff
diff --git a/src/web/src/api/trades.ts b/src/web/src/api/trades.ts
index 1ce4f3e..3493226 100644
--- a/src/web/src/api/trades.ts
+++ b/src/web/src/api/trades.ts
@@ -100,3 +100,137 @@ export function reportOf(error: unknown): Report | undefined {
   const report = params.report as Report | undefined;
   return report && Array.isArray(report.results) ? report : undefined;
 }
+
+export type Approval = components['schemas']['Approval'];
+export type Decision = components['schemas']['Decision'];
+export type Candidate = components['schemas']['Candidate'];
+
+// decisionKeys are the query keys of the approvers' data, under
+// tradeKeys.all, so every trade's change reloads them too.
+export const decisionKeys = {
+  approvals: ['trades', 'approvals'] as const,
+  decision: (listingId: string) => ['trades', 'decision', listingId] as const,
+  candidates: (shiftId: string) => ['trades', 'candidates', shiftId] as const,
+};
+
+// useApprovals is the approver's queue (AC-18, AC-33); enabled waits for
+// the session to say they approve.
+export function useApprovals(enabled = true) {
+  return useQuery({
+    queryKey: decisionKeys.approvals,
+    queryFn: async () => unwrap(await api.GET('/approvals')),
+    enabled,
+  });
+}
+
+// useDecision is a listing as its approver decides it (AC-36 to AC-39).
+export function useDecision(listingId: string) {
+  return useQuery({
+    queryKey: decisionKeys.decision(listingId),
+    queryFn: async () =>
+      unwrap(await api.GET('/listings/{id}/decision', { params: { path: { id: listingId } } })),
+    enabled: isID(listingId),
+    gcTime: 0,
+  });
+}
+
+// useApprove approves a request, with an override and its reason where a
+// check needs one (AC-36, AC-37).
+export function useApprove() {
+  return useChange(
+    tradeKeys.all,
+    async ({
+      listingId,
+      ...body
+    }: {
+      listingId: string;
+      requestId: string;
+      override?: boolean;
+      reason?: string;
+    }) =>
+      unwrap(
+        await api.POST('/listings/{id}/approve', { params: { path: { id: listingId } }, body }),
+      ),
+    changed,
+  );
+}
+
+// useReject rejects a pending listing's request (AC-39).
+export function useReject() {
+  return useChange(
+    tradeKeys.all,
+    async ({ listingId, ...body }: { listingId: string; requestId: string; reason?: string }) =>
+      unwrap(
+        await api.POST('/listings/{id}/reject', { params: { path: { id: listingId } }, body }),
+      ),
+    changed,
+  );
+}
+
+// usePostVacancy posts an unassigned shift at a unit (AC-32).
+export function usePostVacancy() {
+  return useChange(
+    tradeKeys.all,
+    async ({
+      unitId,
+      ...body
+    }: {
+      unitId: string;
+      date: string;
+      shiftTypeId: string;
+      minRankId?: string;
+    }) =>
+      unwrap(await api.POST('/units/{id}/vacancies', { params: { path: { id: unitId } }, body })),
+    changed,
+  );
+}
+
+// useCandidates is who a shift inside its cutoff may be reassigned to
+// (AC-40). It names staff, so the cache drops it with its screen.
+export function useCandidates(shiftId: string) {
+  return useQuery({
+    queryKey: decisionKeys.candidates(shiftId),
+    queryFn: async () =>
+      unwrap(await api.GET('/shifts/{id}/candidates', { params: { path: { id: shiftId } } })),
+    enabled: isID(shiftId),
+    gcTime: 0,
+  });
+}
+
+// useReassign reassigns a shift inside its cutoff (AC-40).
+export function useReassign() {
+  return useChange(
+    tradeKeys.all,
+    async ({
+      shiftId,
+      ...body
+    }: {
+      shiftId: string;
+      personId: string;
+      reason: string;
+      override?: boolean;
+    }) =>
+      unwrap(await api.POST('/shifts/{id}/reassign', { params: { path: { id: shiftId } }, body })),
+    changed,
+  );
+}
+
+// holds reports whether the session's person holds permission at some
+// unit, which decides what the app offers them; the API decides what
+// they may do.
+export function holds(
+  session: { grants: { permissions: readonly string[] }[] } | null | undefined,
+  permission: string,
+): boolean {
+  return session?.grants.some((g) => g.permissions.includes(permission)) ?? false;
+}
+
+// decisionLink is the page where an approver decides listing id.
+export function decisionLink(id: string): string {
+  return `/approvals/decide?${new URLSearchParams({ listing: id }).toString()}`;
+}
+
+// reassignLink is the page where an approver reassigns shift id.
+export function reassignLink(id: string): string {
+  return `/shifts/reassign?${new URLSearchParams({ id }).toString()}`;
+}
```

- [ ] **Step 4: Write the screens**

Change `src/web/src/components/TradePanel.tsx`:

```diff
diff --git a/src/web/src/components/TradePanel.tsx b/src/web/src/components/TradePanel.tsx
index 4082d88..b775795 100644
--- a/src/web/src/components/TradePanel.tsx
+++ b/src/web/src/components/TradePanel.tsx
@@ -1,8 +1,10 @@
 'use client';
 
+import Link from 'next/link';
 import { useId, useState } from 'react';
 import { useTranslation } from 'react-i18next';
 import {
+  reassignLink,
   reportOf,
   useCancelListing,
   usePick,
@@ -26,19 +28,24 @@ const button = 'self-start rounded border border-slate-400 px-4 py-2 disabled:op
 // before requesting it (AC-28), a greyed Request when they cannot (AC-25),
 // and withdraws their request. A refusal shows in the reader's language,
 // with the failing checks when it carries them; the panel then shows the
-// listing as it now is (AC-52).
+// listing as it now is (AC-52). Inside the cutoff, a person who may
+// reassign shifts is led to reassign it (AC-40).
 export function TradePanel({
   shiftId,
   zone,
   holder,
+  mayReassign,
 }: {
   shiftId: string;
   zone: string;
   holder: boolean;
+  mayReassign: boolean;
 }) {
   const { t, i18n } = useTranslation();
   const trade = useTrade(shiftId);
   const titleId = useId();
+  // The time the panel opened: inside the cutoff from then on.
+  const [openedAt] = useState(() => Date.now());
   const tr = trade.data;
   return (
     <section aria-labelledby={titleId} className="flex flex-col gap-3">
@@ -59,6 +66,11 @@ export function TradePanel({
           ) : (
             <p>{t('trade.notListed')}</p>
           )}
+          {mayReassign && new Date(tr.cutoffAt).getTime() <= openedAt && (
+            <Link href={reassignLink(shiftId)} className="self-start underline">
+              {t('trade.reassign')}
+            </Link>
+          )}
         </>
       )}
     </section>
```

Create `src/web/src/screens/ApprovalsScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useSession } from '../api/queries';
import { decisionLink, holds, useApprovals } from '../api/trades';
import { ErrorMessage } from '../components/ErrorMessage';
import { ShiftBadge } from '../components/ShiftBadge';
import { ShiftTimes } from '../components/ShiftTimes';
import { formatDate } from '../i18n/format';

// ApprovalsScreen is the approver's queue (AC-18, AC-33): each pending
// trade routed to them, with who gives the shift and who takes it, and
// each vacancy with requests, soonest first, each leading to its decision.
// A person who approves nothing is told so, and asks the API nothing.
export function ApprovalsScreen() {
  const { t, i18n } = useTranslation();
  const session = useSession();
  const approver = holds(session.data, 'trade.approve');
  const queue = useApprovals(approver);
  const units = useUnits();
  const types = useShiftTypes();
  const zone = queue.data?.timeZone ?? '';
  const error = queue.error ?? units.error ?? types.error;
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('approvals.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('approvals.title')}</h1>
      {session.data && !approver && <p>{t('approvals.notApprover')}</p>}
      <ErrorMessage error={error} />
      {approver && queue.isPending && <p>{t('app.loading')}</p>}
      {queue.data?.approvals.length === 0 && <p>{t('approvals.none')}</p>}
      <ul className="flex flex-col divide-y">
        {queue.data?.approvals.map((a) => {
          const type = types.data?.find((st) => st.id === a.shift.shiftTypeId);
          const unit = units.data?.find((u) => u.id === a.shift.unitId);
          return (
            <li key={a.listing.id}>
              <Link href={decisionLink(a.listing.id)} className="flex flex-col gap-1 py-2">
                <span className="font-medium">{formatDate(a.shift.date, i18n.language)}</span>
                <span className="flex items-center gap-2">
                  <ShiftBadge type={type} />
                  <ShiftTimes shift={a.shift} zone={zone} />
                </span>
                <span className="text-sm text-slate-600">
                  {a.listing.kind === 'vacancy'
                    ? t('approvals.vacancy', { unit: unit?.name ?? '', count: a.requests })
                    : t('approvals.release', {
                        unit: unit?.name ?? '',
                        holder: a.shift.holder?.name ?? '',
                        taker: a.picked?.name ?? '',
                      })}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
      {holds(session.data, 'vacancy.post') && (
        <Link href="/vacancies/new" className="self-start underline">
          {t('approvals.postVacancy')}
        </Link>
      )}
    </section>
  );
}
```

Create `src/web/src/screens/DecisionScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { ApiError } from '../api/client';
import { useOrg } from '../api/queries';
import {
  reportOf,
  useApprove,
  useDecision,
  useReject,
  type Decision,
  type TradeRequest,
} from '../api/trades';
import { veinLink } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { RuleReport } from '../components/RuleReport';
import { ShiftBadge } from '../components/ShiftBadge';
import { ShiftTimes } from '../components/ShiftTimes';
import { formatDate, formatInstant } from '../i18n/format';

const button = 'self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50';

// DecisionScreen is one listing as its approver decides it, which
// /approvals/decide?listing=… names (AC-36 to AC-39): the shift, and each
// request to decide, rechecked now, with its results. A request every
// check passes, or only warns about, is approved; one a check fails at
// Override offers only Approve with override, which needs the Rule
// Override permission and a reason (AC-37); one a check blocks cannot be
// approved, and shows why (AC-38). A pending release's request may be
// rejected, with an optional reason (AC-39). A decision after the cutoff
// fails as expired (AC-55). It reads the query string, so its page renders
// it inside a Suspense boundary.
export function DecisionScreen() {
  const { t, i18n } = useTranslation();
  const id = useSearchParams().get('listing') ?? '';
  const decision = useDecision(id);
  const units = useUnits();
  const types = useShiftTypes();
  const d = decision.data;
  const missing = decision.error instanceof ApiError && decision.error.code === 'not_found';
  const zone = useOrg().data?.timeZone ?? '';
  const type = types.data?.find((st) => st.id === d?.shift.shiftTypeId);
  const unit = units.data?.find((u) => u.id === d?.shift.unitId);
  return (
    <section className="flex flex-col gap-4">
      <Link href="/approvals" className="self-start underline">
        {t('decision.back')}
      </Link>
      <h1 className="text-xl font-semibold">{t('decision.title')}</h1>
      {missing ? (
        <p role="alert">{t('decision.notFound')}</p>
      ) : (
        <ErrorMessage error={decision.error} />
      )}
      {decision.isPending && decision.fetchStatus !== 'idle' && <p>{t('app.loading')}</p>}
      {d && (
        <>
          <p className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{formatDate(d.shift.date, i18n.language)}</span>
            <ShiftBadge type={type} />
            <ShiftTimes shift={d.shift} zone={zone} />
            <span>{unit?.name}</span>
          </p>
          <p>
            {d.listing.kind === 'vacancy'
              ? t('decision.vacancy')
              : t('decision.release', { holder: d.shift.holder?.name ?? '' })}
          </p>
          <p className="text-sm text-slate-600">
            {t('trade.cutoff', { at: formatInstant(d.cutoffAt, zone, i18n.language) })}
          </p>
          <p>{t(`trade.state.${d.listing.state}`)}</p>
          {d.requests.length === 0 && <p>{t('decision.none')}</p>}
          <ul className="flex flex-col divide-y">
            {d.requests.map((r) => (
              <li key={r.id} className="py-2">
                <RequestDecision decision={d} request={r} />
              </li>
            ))}
          </ul>
          <Link href={veinLink(d.shift.id)} className="self-start underline">
            {t('decision.shift')}
          </Link>
        </>
      )}
    </section>
  );
}

// RequestDecision is one request with its results and what the approver
// may do with it.
function RequestDecision({ decision, request }: { decision: Decision; request: TradeRequest }) {
  const { t } = useTranslation();
  const approve = useApprove();
  const reject = useReject();
  const [reason, setReason] = useState('');
  const reasonId = useId();
  const outcome = request.report?.outcome ?? 'pass';
  const open = decision.listing.state === 'pending' || decision.listing.kind === 'vacancy';
  const error = approve.error ?? reject.error;
  const failed = reportOf(error);
  const listingId = decision.listing.id;
  if (approve.isSuccess) {
    return <p role="status">{t('decision.approved', { name: request.requester.name })}</p>;
  }
  if (reject.isSuccess) {
    return <p role="status">{t('decision.rejected', { name: request.requester.name })}</p>;
  }
  return (
    <div className="flex flex-col gap-2">
      <span className="font-medium">{request.requester.name}</span>
      {request.report && <RuleReport report={request.report} />}
      {open && (
        <>
          <label htmlFor={reasonId}>
            {outcome === 'override' ? t('decision.overrideReason') : t('decision.reason')}
          </label>
          <textarea
            id={reasonId}
            maxLength={500}
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
            }}
            className="rounded border border-slate-400 px-2 py-1"
          />
          <ErrorMessage error={error} />
          {failed && <RuleReport report={failed} />}
          {outcome === 'override' && !decision.mayOverride && <p>{t('decision.noOverride')}</p>}
          <div className="flex flex-wrap gap-2">
            {(outcome === 'pass' || outcome === 'warn') && (
              <button
                type="button"
                disabled={approve.isPending}
                className={button}
                onClick={() => {
                  approve.mutate({
                    listingId,
                    requestId: request.id,
                    ...(reason.trim() ? { reason } : {}),
                  });
                }}
              >
                {t('decision.approve')}
              </button>
            )}
            {outcome === 'override' && (
              <button
                type="button"
                disabled={approve.isPending || !decision.mayOverride || reason.trim() === ''}
                className={button}
                onClick={() => {
                  approve.mutate({ listingId, requestId: request.id, override: true, reason });
                }}
              >
                {t('decision.approveOverride')}
              </button>
            )}
            {decision.listing.kind === 'release' && (
              <button
                type="button"
                disabled={reject.isPending}
                className={button}
                onClick={() => {
                  reject.mutate({
                    listingId,
                    requestId: request.id,
                    ...(reason.trim() ? { reason } : {}),
                  });
                }}
              >
                {t('decision.reject')}
              </button>
            )}
          </div>
        </>
      )}
    </div>
  );
}
```

Create `src/web/src/screens/ReassignScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { reportOf, useCandidates, useReassign } from '../api/trades';
import { veinLink } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { RuleReport } from '../components/RuleReport';

// ReassignScreen reassigns a shift inside its cutoff, which
// /shifts/reassign?id=… names (AC-40): the approver chooses from the people
// shown with their results, best first, and gives a reason; a choice any
// check fails, Block included, needs the Rule Override permission. Done,
// it leads back to the shift. It reads the query string, so its page
// renders it inside a Suspense boundary.
export function ReassignScreen() {
  const { t } = useTranslation();
  const shiftId = useSearchParams().get('id') ?? '';
  const candidates = useCandidates(shiftId);
  const reassign = useReassign();
  const [personId, setPersonId] = useState('');
  const [reason, setReason] = useState('');
  const reasonId = useId();
  const chosen = candidates.data?.candidates.find((c) => c.person.id === personId);
  const needsOverride =
    chosen !== undefined &&
    (chosen.report.outcome === 'block' || chosen.report.outcome === 'override');
  const failed = reportOf(reassign.error);
  return (
    <section className="flex flex-col gap-4">
      <Link href={veinLink(shiftId)} className="self-start underline">
        {t('reassign.back')}
      </Link>
      <h1 className="text-xl font-semibold">{t('reassign.title')}</h1>
      <ErrorMessage error={candidates.error} />
      {candidates.isPending && candidates.fetchStatus !== 'idle' && <p>{t('app.loading')}</p>}
      {reassign.isSuccess ? (
        <p role="status">{t('reassign.done', { name: reassign.data.shift.holder?.name ?? '' })}</p>
      ) : (
        candidates.data && (
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              reassign.mutate({
                shiftId,
                personId,
                reason,
                ...(needsOverride ? { override: true } : {}),
              });
            }}
          >
            <fieldset className="flex flex-col divide-y">
              <legend className="font-medium">{t('reassign.choose')}</legend>
              {candidates.data.candidates.length === 0 && <p>{t('reassign.none')}</p>}
              {candidates.data.candidates.map((c) => (
                <label key={c.person.id} className="flex gap-2 py-2">
                  <input
                    type="radio"
                    name="person"
                    value={c.person.id}
                    checked={personId === c.person.id}
                    onChange={() => {
                      setPersonId(c.person.id);
                    }}
                  />
                  <span className="flex flex-col gap-1">
                    <span className="font-medium">{c.person.name}</span>
                    <RuleReport report={c.report} />
                  </span>
                </label>
              ))}
            </fieldset>
            <label htmlFor={reasonId} className="font-medium">
              {t('reassign.reason')}
            </label>
            <textarea
              id={reasonId}
              required
              maxLength={500}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
              }}
              className="rounded border border-slate-400 px-2 py-1"
            />
            {needsOverride && (
              <p>
                {candidates.data.mayOverride ? t('reassign.override') : t('decision.noOverride')}
              </p>
            )}
            <ErrorMessage error={reassign.error} />
            {failed && <RuleReport report={failed} />}
            <button
              type="submit"
              disabled={
                reassign.isPending ||
                personId === '' ||
                reason.trim() === '' ||
                (needsOverride && !candidates.data.mayOverride)
              }
              className="self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50"
            >
              {needsOverride ? t('reassign.submitOverride') : t('reassign.submit')}
            </button>
          </form>
        )
      )}
    </section>
  );
}
```

Create `src/web/src/screens/VacancyScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits } from '../api/admin';
import { usePostVacancy } from '../api/trades';
import { veinLink } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';

const field = 'rounded border border-slate-400 px-3 py-2';

// VacancyScreen posts an unassigned shift (AC-32): its unit, date and
// type, and its minimum rank, by default the lowest of the type's track.
// It is listed open, for eligible people to request; the approver's pick
// of a request is the approval. Posted, it opens the shift.
export function VacancyScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const units = useUnits();
  const types = useShiftTypes();
  const tracks = useTracks();
  const post = usePostVacancy();
  const [unitId, setUnitId] = useState('');
  const [date, setDate] = useState('');
  const [typeId, setTypeId] = useState('');
  const [rankId, setRankId] = useState('');
  const ids = { date: useId(), type: useId(), rank: useId() };
  const type = types.data?.find((st) => st.id === typeId);
  const ranks = tracks.data?.find((tr) => tr.id === type?.trackId)?.ranks ?? [];
  const error = units.error ?? types.error ?? tracks.error;
  return (
    <section className="flex flex-col gap-4">
      <Link href="/approvals" className="self-start underline">
        {t('vacancy.back')}
      </Link>
      <h1 className="text-xl font-semibold">{t('vacancy.title')}</h1>
      <ErrorMessage error={error} />
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          post.mutate(
            { unitId, date, shiftTypeId: typeId, ...(rankId ? { minRankId: rankId } : {}) },
            {
              onSuccess: (posted) => {
                router.push(veinLink(posted.shift.id));
              },
            },
          );
        }}
      >
        <UnitSelect
          label={t('vacancy.unit')}
          units={units.data ?? []}
          value={unitId}
          onChange={setUnitId}
          none={t('vacancy.chooseUnit')}
        />
        <label htmlFor={ids.date} className="font-medium">
          {t('vacancy.date')}
        </label>
        <input
          id={ids.date}
          type="date"
          required
          value={date}
          onChange={(e) => {
            setDate(e.target.value);
          }}
          className={field}
        />
        <label htmlFor={ids.type} className="font-medium">
          {t('vacancy.type')}
        </label>
        <select
          id={ids.type}
          required
          value={typeId}
          onChange={(e) => {
            setTypeId(e.target.value);
            setRankId('');
          }}
          className={field}
        >
          <option value="">{t('vacancy.chooseType')}</option>
          {types.data?.map((st) => (
            <option key={st.id} value={st.id}>
              {st.code} {st.label}
            </option>
          ))}
        </select>
        <label htmlFor={ids.rank} className="font-medium">
          {t('vacancy.minRank')}
        </label>
        <select
          id={ids.rank}
          value={rankId}
          onChange={(e) => {
            setRankId(e.target.value);
          }}
          className={field}
        >
          <option value="">{t('vacancy.lowestRank', { rank: ranks[0]?.name ?? '' })}</option>
          {ranks.map((r) => (
            <option key={r.id} value={r.id}>
              {r.name}
            </option>
          ))}
        </select>
        <ErrorMessage error={post.error} />
        <button
          type="submit"
          disabled={post.isPending || unitId === '' || typeId === ''}
          className="self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50"
        >
          {t('vacancy.post')}
        </button>
      </form>
    </section>
  );
}
```

Change `src/web/src/screens/VeinDetailScreen.tsx`:

```diff
diff --git a/src/web/src/screens/VeinDetailScreen.tsx b/src/web/src/screens/VeinDetailScreen.tsx
index f4e9f5f..748b692 100644
--- a/src/web/src/screens/VeinDetailScreen.tsx
+++ b/src/web/src/screens/VeinDetailScreen.tsx
@@ -6,6 +6,7 @@ import { useTranslation } from 'react-i18next';
 import { useShiftTypes, useTracks, useUnits, type ShiftType, type Track } from '../api/admin';
 import { ApiError } from '../api/client';
 import { useSession } from '../api/queries';
+import { holds } from '../api/trades';
 import { dayLink, isID, unitPath, useVein, type VeinChange, type VeinEvent } from '../api/veins';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { ShiftBadge } from '../components/ShiftBadge';
@@ -92,6 +93,7 @@ export function VeinDetailScreen() {
               shiftId={v.id}
               zone={zone}
               holder={v.holder !== undefined && v.holder.id === session.data?.person.id}
+              mayReassign={holds(session.data, 'shift.reassign')}
             />
           )}
           <Link href={dayLink(v.date)} className="self-start underline">
```

- [ ] **Step 5: Write the pages**

Create `src/web/app/(member)/approvals/decide/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { DecisionScreen } from '../../../../src/screens/DecisionScreen';

// A decision names its listing in the query string (?listing=…), which a
// static export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function DecisionPage() {
  return (
    <Suspense fallback={<Loading />}>
      <DecisionScreen />
    </Suspense>
  );
}
```

Create `src/web/app/(member)/approvals/page.tsx`:

```tsx
import { ApprovalsScreen } from '../../../src/screens/ApprovalsScreen';

// The approver's queue (AC-18, AC-33).
export default function ApprovalsPage() {
  return <ApprovalsScreen />;
}
```

Create `src/web/app/(member)/shifts/reassign/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { ReassignScreen } from '../../../../src/screens/ReassignScreen';

// A reassignment names its shift in the query string (?id=…), which a
// static export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function ReassignPage() {
  return (
    <Suspense fallback={<Loading />}>
      <ReassignScreen />
    </Suspense>
  );
}
```

Create `src/web/app/(member)/vacancies/new/page.tsx`:

```tsx
import { VacancyScreen } from '../../../../src/screens/VacancyScreen';

// Posting a vacancy (AC-32).
export default function VacancyPage() {
  return <VacancyScreen />;
}
```

- [ ] **Step 6: Write the texts**

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 50708f6..cf45413 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -689,6 +689,57 @@
       "track": "another profession's shift",
       "rank": "your rank is below the shift's minimum",
       "other": "not eligible"
-    }
+    },
+    "reassign": "Reassign this shift in an emergency"
+  },
+  "approvals": {
+    "home": "Back to home",
+    "title": "Approvals",
+    "notApprover": "You do not approve trades.",
+    "none": "Nothing is waiting for you.",
+    "release": "{{unit}} · {{holder}} → {{taker}}",
+    "vacancy_one": "{{unit}} · Vacancy · 1 request",
+    "vacancy_other": "{{unit}} · Vacancy · {{count}} requests",
+    "postVacancy": "Post a vacancy"
+  },
+  "decision": {
+    "back": "Back to approvals",
+    "title": "Decide a trade",
+    "notFound": "This listing does not exist, or it is not yours to decide.",
+    "vacancy": "A vacancy: approving a request gives it the shift.",
+    "release": "{{holder}} gives this shift.",
+    "none": "No request is waiting.",
+    "reason": "Reason (optional)",
+    "overrideReason": "Why you override the rule",
+    "noOverride": "A rule needs an override, which needs the Rule Override permission.",
+    "approve": "Approve",
+    "approveOverride": "Approve with override",
+    "reject": "Reject",
+    "approved": "Approved: {{name}} now holds the shift.",
+    "rejected": "Rejected: the shift is offered again.",
+    "shift": "Open the shift"
+  },
+  "vacancy": {
+    "back": "Back to approvals",
+    "title": "Post a vacancy",
+    "unit": "Unit",
+    "chooseUnit": "Choose a unit",
+    "date": "Date",
+    "type": "Shift type",
+    "chooseType": "Choose a shift type",
+    "minRank": "Minimum rank",
+    "lowestRank": "Lowest rank ({{rank}})",
+    "post": "Post the vacancy"
+  },
+  "reassign": {
+    "back": "Back to the shift",
+    "title": "Reassign a shift",
+    "choose": "Who takes it",
+    "none": "No one can be reassigned this shift.",
+    "reason": "Reason",
+    "override": "A rule fails for this person: you override it.",
+    "submit": "Reassign",
+    "submitOverride": "Reassign with override",
+    "done": "Reassigned: {{name}} now holds the shift."
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 91087aa..eab8b02 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -684,6 +684,57 @@
       "track": "เป็นเวรของสายงานอื่น",
       "rank": "ระดับของคุณต่ำกว่าระดับขั้นต่ำของเวร",
       "other": "ไม่ผ่านคุณสมบัติ"
-    }
+    },
+    "reassign": "มอบเวรนี้ให้ผู้อื่นกรณีฉุกเฉิน"
+  },
+  "approvals": {
+    "home": "กลับหน้าหลัก",
+    "title": "รายการรออนุมัติ",
+    "notApprover": "คุณไม่มีสิทธิ์อนุมัติการแลกเวร",
+    "none": "ไม่มีรายการรอคุณ",
+    "release": "{{unit}} · {{holder}} → {{taker}}",
+    "vacancy_one": "{{unit}} · เวรว่าง · {{count}} คำขอ",
+    "vacancy_other": "{{unit}} · เวรว่าง · {{count}} คำขอ",
+    "postVacancy": "ประกาศเวรว่าง"
+  },
+  "decision": {
+    "back": "กลับรายการรออนุมัติ",
+    "title": "ตัดสินการแลกเวร",
+    "notFound": "ไม่พบประกาศนี้ หรือคุณไม่มีสิทธิ์ตัดสิน",
+    "vacancy": "เวรว่าง: เมื่ออนุมัติคำขอ ผู้ขอจะได้รับเวรนี้",
+    "release": "{{holder}} ให้เวรนี้",
+    "none": "ไม่มีคำขอรออยู่",
+    "reason": "เหตุผล (ไม่บังคับ)",
+    "overrideReason": "เหตุผลที่ยกเว้นกฎ",
+    "noOverride": "มีกฎที่ต้องยกเว้น ซึ่งต้องมีสิทธิ์ยกเว้นกฎ",
+    "approve": "อนุมัติ",
+    "approveOverride": "อนุมัติแบบยกเว้นกฎ",
+    "reject": "ไม่อนุมัติ",
+    "approved": "อนุมัติแล้ว: {{name}} ถือเวรนี้แล้ว",
+    "rejected": "ไม่อนุมัติแล้ว: เวรนี้เปิดให้แลกอีกครั้ง",
+    "shift": "เปิดเวรนี้"
+  },
+  "vacancy": {
+    "back": "กลับรายการรออนุมัติ",
+    "title": "ประกาศเวรว่าง",
+    "unit": "หน่วย",
+    "chooseUnit": "เลือกหน่วย",
+    "date": "วันที่",
+    "type": "ประเภทเวร",
+    "chooseType": "เลือกประเภทเวร",
+    "minRank": "ระดับขั้นต่ำ",
+    "lowestRank": "ระดับต่ำสุด ({{rank}})",
+    "post": "ประกาศเวรว่าง"
+  },
+  "reassign": {
+    "back": "กลับไปที่เวร",
+    "title": "มอบเวรให้ผู้อื่น",
+    "choose": "ผู้รับเวร",
+    "none": "ไม่มีผู้ที่รับเวรนี้ได้",
+    "reason": "เหตุผล",
+    "override": "มีกฎที่ไม่ผ่านสำหรับผู้นี้ คุณจะยกเว้นกฎ",
+    "submit": "มอบเวร",
+    "submitOverride": "มอบเวรแบบยกเว้นกฎ",
+    "done": "มอบเวรแล้ว: {{name}} ถือเวรนี้แล้ว"
   }
 }
```

- [ ] **Step 7: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/approvals`, `/approvals/decide`, `/vacancies/new` and `/shifts/reassign` among the pages.

- [ ] **Step 8: Commit**

From the repository root:

```sh
git add 'src/web/app/(member)/approvals/decide/page.tsx' \
  'src/web/app/(member)/approvals/page.tsx' \
  'src/web/app/(member)/shifts/reassign/page.tsx' \
  'src/web/app/(member)/vacancies/new/page.tsx' \
  src/web/src/api/trades.ts \
  src/web/src/components/TradePanel.test.tsx \
  src/web/src/components/TradePanel.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/Approvals.test.tsx \
  src/web/src/screens/ApprovalsScreen.tsx \
  src/web/src/screens/DecisionScreen.tsx \
  src/web/src/screens/ReassignScreen.tsx \
  src/web/src/screens/VacancyScreen.tsx \
  src/web/src/screens/VeinDetailScreen.tsx
git commit -m "<ticket> feat: decide trades in the app"
```

---

### Task 15: Show open shifts and trades in the listing views (AC-18, AC-19, AC-20, AC-25)

Stage 2 of the listing views (D15). No layout is restyled (D18).

- **Vein list:** the tabs are Mine, Open for me and My unit's roster, in
  AC-20's order. Open for me lists the day's open shifts, each with the
  person's results, greyed when they cannot request it (AC-25), or "You
  have requested this shift". Every row shows a listing's on-top amount.
  VEIN-055's QA tests change with it: `?tab=open` is now a tab, and the
  tab list has three.
- **Calendar:** each day counts the open shifts the person can request,
  from one month's Open for me (AC-19).
- **Dashboard:** "Needs your action" (offered shifts with requests to
  pick), "Your trades" (other offered shifts and the person's requests),
  "Open shifts you can request" (the five soonest within six weeks), and,
  for an approver, a link to the approvals with how many wait (AC-18).
- **Notices:** each trade notice has its words and leads to its shift.
- The screen tests' `serve` answers the two new routes with nothing by
  default.

**Files:**
- Create: `src/web/src/components/MyTrades.tsx`, `src/web/src/components/OpenSoon.tsx`
- Modify: `src/web/src/api/notices.ts`, `src/web/src/api/trades.ts`, `src/web/src/api/veins.ts`, `src/web/src/components/Notices.tsx`, `src/web/src/components/VeinRow.tsx`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/CalendarScreen.tsx`, `src/web/src/screens/HomeScreen.tsx`, `src/web/src/screens/VeinListScreen.tsx`
- Test: `src/web/src/screens/OpenForMe.test.tsx`, `src/web/src/screens/VeinList.qa.test.tsx`, `src/web/src/test/session.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/OpenForMe.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import type { Session } from '../api/client';
import type { MyTrades, OpenShift } from '../api/trades';
import { Notices } from '../components/Notices';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, month } from '../test/roster';
import { serve, session } from '../test/session';
import { blocked, cat, catsAsk, listing, pass } from '../test/trades';
import { annMorning, vein } from '../test/veins';
import { CalendarScreen } from './CalendarScreen';
import { HomeScreen } from './HomeScreen';
import { VeinListScreen } from './VeinListScreen';

const day = `${month}-02`;

type Permissions = Session['grants'][number]['permissions'];

// offered is shift as Open for me answers it: requestable unless report
// blocks it.
function offered(shift: ReturnType<typeof vein>, report = pass, requested = false): OpenShift {
  return { shift, report, canRequest: report.outcome !== 'block' && !requested, requested };
}

const releasedByAnn = offered(
  vein(annMorning.id, morning, 2, ann, {
    status: 'open',
    listing: { id: listing.id, kind: 'release', state: 'open', onTop: 500 },
  }),
);
const seniorVacancy = offered(
  vein('00000000-0000-4000-8000-000000000065', morning, 2, null, { status: 'open' }),
  blocked,
);

// open serves the listing views to Cat with the given open shifts and
// trades; requests records each request for open shifts, with its query.
function open(shifts: OpenShift[], trades?: MyTrades, permissions: Permissions = []) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () =>
      json(
        session({
          person: { ...cat, staffId: 'N0032' },
          units: [ward.id],
          grants: [
            {
              unitId: ward.id,
              permissions,
            },
          ],
        }),
      ),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning]),
    'GET /api/v1/open-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
    ...(trades ? { 'GET /api/v1/my-trades': () => json(trades) } : {}),
    'GET /api/v1/approvals': () =>
      json({
        timeZone: 'Asia/Bangkok',
        approvals: [
          {
            listing: { ...listing, state: 'pending' },
            shift: annMorning,
            picked: cat,
            requests: 1,
          },
        ],
      }),
  });
  return requests;
}

// shiftRows are the rows of the list, each a shift, without the failing
// checks listed inside them.
async function shiftRows(): Promise<HTMLElement[]> {
  const items = await screen.findAllByRole('listitem');
  return items.filter((li) => li.querySelector('a') !== null);
}

describe('AC-20 and AC-25 Open for me', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-20 lists the day’s open shifts with the on-top amount, each with the person’s results', async () => {
    const requests = open([releasedByAnn, seniorVacancy]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByRole('tab', { name: 'Open for me' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    const rows = await shiftRows();
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('Open for trade · +500 baht');
    expect(rows[0]).toHaveTextContent('✅ Every check passes');
    expect(requests).toEqual([`/api/v1/open-shifts?from=${day}&to=${day}`]);
  });

  it('AC-25 greys an open shift the person cannot request, with the failing check', async () => {
    open([releasedByAnn, seniorVacancy]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    const rows = await shiftRows();
    expect(rows[1]).toHaveClass('text-slate-500');
    expect(rows[0]).not.toHaveClass('text-slate-500');
    expect(
      within(rows[1] ?? document.body).getByText('Continuous duty: 20 hours, limit 12 hours'),
    ).toBeInTheDocument();
  });

  it('AC-28 says when the person has already requested the shift', async () => {
    open([offered(releasedByAnn.shift, pass, true)]);
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await screen.findByText('You have requested this shift.')).toBeInTheDocument();
  });
});

describe('AC-19 the calendar counts open shifts', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 counts the open shifts the person can request each day, over the month', async () => {
    const third = offered(
      vein('00000000-0000-4000-8000-000000000066', morning, 2, ann, { status: 'open' }),
    );
    const requests = open([releasedByAnn, third, seniorVacancy]);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const link = await screen.findByRole('link', {
      name: 'Mon, Nov 2, 2026: no shift, 2 open shifts you can request',
    });
    expect(link).toHaveTextContent('+2 open');
    expect(link).toHaveAttribute('href', `/shifts?date=${day}`);
    expect(requests).toEqual([`/api/v1/open-shifts?from=${month}-01&to=${month}-30`]);
  });
});

describe('AC-18 the dashboard’s trades', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const trades: MyTrades = {
    timeZone: 'Asia/Bangkok',
    listings: [
      { listing, shift: { ...annMorning, status: 'open' }, requests: 2 },
      {
        listing: { ...listing, id: '00000000-0000-4000-8000-000000000073', state: 'pending' },
        shift: vein('00000000-0000-4000-8000-000000000067', morning, 4, cat, { status: 'pending' }),
        requests: 1,
      },
    ],
    requests: [{ request: catsAsk, shift: vein(listing.shiftId, morning, 6, ann) }],
  };

  it('AC-18 shows what needs the person’s action and their trades', async () => {
    open([], trades);
    renderAt(<HomeScreen />);
    const action = await screen.findByRole('region', { name: 'Needs your action' });
    expect(
      await within(action).findByText('2 requests wait for you to pick one.'),
    ).toBeInTheDocument();
    const mine = screen.getByRole('region', { name: 'Your trades' });
    expect(within(mine).getByText('Waiting for an approver.')).toBeInTheDocument();
    expect(within(mine).getByText('You requested this shift.')).toBeInTheDocument();
  });

  it('AC-18 shows the five soonest open shifts the person can request', async () => {
    const many = Array.from({ length: 7 }, (_, i) =>
      offered(
        vein(
          `00000000-0000-4000-8000-0000000001${String(i).padStart(2, '0')}`,
          morning,
          10 + i,
          ann,
          {
            status: 'open',
          },
        ),
      ),
    );
    open([seniorVacancy, ...many]);
    renderAt(<HomeScreen />);
    const soon = await screen.findByRole('region', { name: 'Open shifts you can request' });
    await waitFor(() => {
      expect(within(soon).getAllByRole('listitem')).toHaveLength(5);
    });
    expect(within(soon).getByRole('link', { name: 'All open shifts' })).toBeInTheDocument();
  });

  it('AC-18 leads an approver to the approvals queue, with how many wait', async () => {
    open([], undefined, ['trade.approve']);
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('link', { name: 'Approvals (1 waiting)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-18 offers no approvals to a person who approves nothing', async () => {
    open([]);
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('region', { name: 'Your trades' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Approvals/ })).not.toBeInTheDocument();
  });
});

describe('AC-27 to AC-40 trade notices', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('names a trade notice and leads to its shift', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/notifications': () =>
        json({
          unread: 1,
          notices: [
            {
              id: '00000000-0000-4000-8000-000000000091',
              kind: 'trade.requested',
              createdAt: '2026-10-21T10:00:00+07:00',
              read: false,
              shiftId: annMorning.id,
            },
          ],
        }),
    });
    renderAt(<Notices />);
    expect(await screen.findByText('Someone requested a shift you offered.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
  });
});
```

Change `src/web/src/screens/VeinList.qa.test.tsx`:

```diff
diff --git a/src/web/src/screens/VeinList.qa.test.tsx b/src/web/src/screens/VeinList.qa.test.tsx
index 8cb36f7..0de9efc 100644
--- a/src/web/src/screens/VeinList.qa.test.tsx
+++ b/src/web/src/screens/VeinList.qa.test.tsx
@@ -88,14 +88,14 @@ describe('AC-20 QA: the day and the tab in the URL', () => {
       'GET /api/v1/my-shifts': veins([annMorning]),
       'GET /api/v1/unit-shifts': veins([annMorning]),
     });
-    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
+    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=offers`);
     expect(await rows()).toEqual(['ช08:00–16:00As rosteredWard 5 · Ann']);
     expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'true');
     expect(screen.getByRole('tab', { name: 'My unit’s roster' })).toHaveAttribute(
       'aria-selected',
       'false',
     );
-    expect(screen.getAllByRole('tab')).toHaveLength(2); // no Open for me in Stage 1
+    expect(screen.getAllByRole('tab')).toHaveLength(3);
     expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
   });
 
@@ -193,6 +193,7 @@ describe('AC-11 QA: the list in Thai, the default language', () => {
     ).toBeInTheDocument();
     expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual([
       'ของฉัน',
+      'เปิดให้ฉัน',
       'ตารางเวรหน่วยของฉัน',
     ]);
     expect(screen.getByRole('button', { name: 'วันก่อน' })).toBeInTheDocument();
```

Change `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index f941dea..885b6d3 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -16,7 +16,8 @@ export function session(overrides: Partial<Session> = {}): Session {
 }
 
 // serve mocks the API: the organisation every page's frame asks for, no
-// notices and no shifts for the home screen, and the given replies.
+// notices, no shifts and no trades for the home screen, and the given
+// replies.
 export function serve(replies: Record<string, Reply>) {
   return mockFetch({
     'GET /api/v1/org': () =>
@@ -28,6 +29,8 @@ export function serve(replies: Record<string, Reply>) {
       }),
     'GET /api/v1/notifications': () => json({ unread: 0, notices: [] }),
     'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
+    'GET /api/v1/open-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
+    'GET /api/v1/my-trades': () => json({ timeZone: 'Asia/Bangkok', listings: [], requests: [] }),
     'GET /api/v1/units': () => json([]),
     'GET /api/v1/shift-types': () => json([]),
     ...replies,
```

- [ ] **Step 2: Run them to see them fail**

```sh
pnpm vitest run src/screens/OpenForMe.test.tsx src/screens/VeinList.qa.test.tsx
```

Expected: 11 tests fail: the 9 of `OpenForMe.test.tsx` ("Unable to find role=\"tab\" and name \"Open for me\"", "Unable to find role=\"region\" and name \"Needs your action\"") and the 2 changed in `VeinList.qa.test.tsx`.

- [ ] **Step 3: Write the queries**

Change `src/web/src/api/notices.ts`:

```diff
diff --git a/src/web/src/api/notices.ts b/src/web/src/api/notices.ts
index b929455..bd423b6 100644
--- a/src/web/src/api/notices.ts
+++ b/src/web/src/api/notices.ts
@@ -2,6 +2,7 @@ import { useQuery } from '@tanstack/react-query';
 import { useChange } from './admin';
 import { api, unwrap, unwrapEmpty } from './client';
 import type { components } from './schema';
+import { veinLink } from './veins';
 
 export type Notice = components['schemas']['Notification'];
 
@@ -29,9 +30,13 @@ export function useReadNotices() {
 }
 
 // noticeLink is the page a notice leads to: for a roster notice, the
-// roster's unit and month. Every link is a path of the app itself, built
-// here, never a URL the API sends.
+// roster's unit and month; for a trade notice, its shift, unless the shift
+// is gone. Every link is a path of the app itself, built here, never a URL
+// the API sends.
 export function noticeLink(n: Notice): string | null {
+  if (n.shiftId) {
+    return veinLink(n.shiftId);
+  }
   if (!n.roster) {
     return null;
   }
```

Change `src/web/src/api/trades.ts`:

```diff
diff --git a/src/web/src/api/trades.ts b/src/web/src/api/trades.ts
index 3493226..442f812 100644
--- a/src/web/src/api/trades.ts
+++ b/src/web/src/api/trades.ts
@@ -3,6 +3,7 @@ import { useChange } from './admin';
 import { api, unwrap } from './client';
 import { noticeKeys } from './notices';
 import type { components } from './schema';
+import { isDate } from '../i18n/format';
 import { isID, veinKeys } from './veins';
 
 export type Report = components['schemas']['Report'];
@@ -234,3 +235,41 @@ export function decisionLink(id: string): string {
 export function reassignLink(id: string): string {
   return `/shifts/reassign?${new URLSearchParams({ id }).toString()}`;
 }
+
+export type OpenShift = components['schemas']['OpenShift'];
+export type MyTrades = components['schemas']['MyTrades'];
+
+// openKeys are the query keys of the open shifts and the person's trades,
+// under tradeKeys.all, so every trade's change reloads them too.
+export const openKeys = {
+  open: (from: string, to: string) => ['trades', 'open', from, to] as const,
+  mine: ['trades', 'mine'] as const,
+};
+
+// useOpenShifts is Open for me dated from from to to, YYYY-MM-DD,
+// inclusive, at most six weeks: each open listing the person may see, with
+// their results and whether they may request it (AC-18 to AC-20, AC-25).
+// It waits for both dates. It names staff, so the cache drops it with its
+// screen.
+export function useOpenShifts(from: string, to: string, enabled = true) {
+  return useQuery({
+    queryKey: openKeys.open(from, to),
+    queryFn: async () => unwrap(await api.GET('/open-shifts', { params: { query: { from, to } } })),
+    enabled: enabled && isDate(from) && isDate(to),
+    gcTime: 0,
+  });
+}
+
+// useMyTrades is the person's trades in progress: their listings, each
+// with how many requests wait, and their requests (AC-18).
+export function useMyTrades() {
+  return useQuery({
+    queryKey: openKeys.mine,
+    queryFn: async () => unwrap(await api.GET('/my-trades')),
+  });
+}
+
+// requestable are the open shifts the person may request now.
+export function requestable(shifts: readonly OpenShift[] | undefined): OpenShift[] {
+  return (shifts ?? []).filter((o) => o.canRequest);
+}
```

Change `src/web/src/api/veins.ts`:

```diff
diff --git a/src/web/src/api/veins.ts b/src/web/src/api/veins.ts
index 68ebd2f..119c351 100644
--- a/src/web/src/api/veins.ts
+++ b/src/web/src/api/veins.ts
@@ -80,9 +80,9 @@ export function useUnitShifts(date: string, enabled = true) {
   });
 }
 
-// VeinTab is a tab of the vein list: the person's own shifts, or their
-// units' roster for the day. Open for me is Plan 8's (AC-20, Stage 2).
-export type VeinTab = 'mine' | 'unit';
+// VeinTab is a tab of the vein list: the person's own shifts, their
+// units' roster for the day, or the open shifts they may see (AC-20).
+export type VeinTab = 'mine' | 'unit' | 'open';
 
 // dayLink is the vein list of date, YYYY-MM-DD, at tab, by default the
 // person's own shifts.
```

- [ ] **Step 4: Write Open for me, the calendar's counts and the notices**

Change `src/web/src/components/Notices.tsx`:

```diff
diff --git a/src/web/src/components/Notices.tsx b/src/web/src/components/Notices.tsx
index c8dde48..1e1e1af 100644
--- a/src/web/src/components/Notices.tsx
+++ b/src/web/src/components/Notices.tsx
@@ -11,7 +11,8 @@ import { LineBanner } from './LineBanner';
 
 // Notices lists the person's in-app notices, the unread ones first and
 // marked as such, each leading to what it is about: a published roster of one of
-// their units (AC-14). A person without LINE linked is prompted to link it
+// their units (AC-14), or the shift a trade notice is about (AC-27 to
+// AC-40, AC-54). A person without LINE linked is prompted to link it
 // (AC-10); LINE delivery is Plan 9's.
 //
 // The API lists at most 50 notices, unread first, and counts every unread
@@ -52,7 +53,9 @@ export function Notices() {
                       unit: n.roster.unitName,
                       month: formatMonth(n.roster.month, lng),
                     })
-                  : t('notices.other')}
+                  : n.kind !== 'roster.published'
+                    ? t(`notices.kinds.${n.kind}`)
+                    : t('notices.other')}
                 {isTimeZone(zone) && (
                   <span className="block text-sm font-normal text-slate-600">
                     {formatInstant(n.createdAt, zone, lng)}
@@ -60,7 +63,7 @@ export function Notices() {
                 )}
                 {href && (
                   <Link href={href} className="text-sm font-normal underline">
-                    {t('notices.open')}
+                    {n.shiftId ? t('notices.openShift') : t('notices.open')}
                   </Link>
                 )}
               </li>
```

Change `src/web/src/components/VeinRow.tsx`:

```diff
diff --git a/src/web/src/components/VeinRow.tsx b/src/web/src/components/VeinRow.tsx
index dd6d2e5..fa91656 100644
--- a/src/web/src/components/VeinRow.tsx
+++ b/src/web/src/components/VeinRow.tsx
@@ -9,7 +9,8 @@ import { ShiftBadge } from './ShiftBadge';
 import { ShiftTimes } from './ShiftTimes';
 
 // VeinRow is one shift of a list, a link to the shift (AC-20): its type
-// and times in the organisation's zone, its status, and its unit and
+// and times in the organisation's zone, its status and any on-top amount
+// its listing offers, and its unit and
 // holder, or Vacancy; with withDate, its date first, in the reader's
 // language (AC-11). It wraps rather than overflow a 360 px screen (AC-12).
 export function VeinRow({
@@ -34,7 +35,11 @@ export function VeinRow({
           <ShiftBadge type={type} />
           <ShiftTimes shift={vein} zone={zone} />
         </span>
-        <span className="text-sm">{t(`vein.statuses.${vein.status}`)}</span>
+        <span className="text-sm">
+          {t(`vein.statuses.${vein.status}`)}
+          {vein.listing?.onTop !== undefined &&
+            ` · ${t('veins.onTop', { amount: t('trade.baht', { amount: vein.listing.onTop }) })}`}
+        </span>
       </span>
       <span className="text-sm text-slate-600">
         {t('veins.where', {
```

Change `src/web/src/screens/CalendarScreen.tsx`:

```diff
diff --git a/src/web/src/screens/CalendarScreen.tsx b/src/web/src/screens/CalendarScreen.tsx
index 4e85e90..8fa490d 100644
--- a/src/web/src/screens/CalendarScreen.tsx
+++ b/src/web/src/screens/CalendarScreen.tsx
@@ -4,6 +4,7 @@ import Link from 'next/link';
 import { useTranslation } from 'react-i18next';
 import { useShiftTypes } from '../api/admin';
 import { useOrg } from '../api/queries';
+import { requestable, useOpenShifts } from '../api/trades';
 import { dayLink, useMyShifts, type Vein } from '../api/veins';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { ShiftBadge } from '../components/ShiftBadge';
@@ -22,8 +23,8 @@ import { useQueryParams } from './useQueryParams';
 // CalendarScreen is the person's month (AC-19): /calendar?month=YYYY-MM,
 // by default the month it is in the organisation's time zone. Each day
 // shows the badges of the person's own shifts in published rosters, and
-// leads to that day's vein list; from Stage 2 it also counts the open
-// shifts they can book (Plan 8). Weeks start on Sunday, as Thai calendars
+// leads to that day's vein list, and counts the open shifts they can
+// request that day (AC-19). Weeks start on Sunday, as Thai calendars
 // do. Seven columns fit a 360 px screen (AC-12); the month's name, the
 // weekdays and every date are in the reader's language, in Thai with
 // Buddhist-era years (AC-11).
@@ -38,11 +39,14 @@ export function CalendarScreen() {
   const month = isMonth(params.month) ? params.month : org.data ? monthAt(now, zone) : '';
   const days = month ? daysIn(month) : 0;
   const shifts = useMyShifts(month ? dateOf(month, 1) : '', month ? dateOf(month, days) : '');
+  const open = useOpenShifts(month ? dateOf(month, 1) : '', month ? dateOf(month, days) : '');
   const today = todayAt(now, zone);
   // With no month in the URL and an organisation zone the browser cannot
   // read, there is no month to open on: say so rather than a blank page.
   const badZone = org.data !== undefined && month === '';
-  const error = org.error ?? shifts.error ?? types.error;
+  // Open shifts only add to the month: a failure to load them is said, and
+  // the person's own shifts still show.
+  const error = org.error ?? shifts.error ?? types.error ?? open.error;
   const loading = !error && !badZone && (org.isPending || shifts.isLoading || types.isPending);
   const before = month ? addMonths(month, -1) : '';
   const after = month ? addMonths(month, 1) : '';
@@ -50,6 +54,10 @@ export function CalendarScreen() {
   for (const s of shifts.data?.shifts ?? []) {
     byDate.set(s.date, [...(byDate.get(s.date) ?? []), s]);
   }
+  const openOn = new Map<string, number>();
+  for (const o of requestable(open.data?.shifts)) {
+    openOn.set(o.shift.date, (openOn.get(o.shift.date) ?? 0) + 1);
+  }
   return (
     <section className="flex flex-col gap-4">
       <Link href="/" className="self-start underline">
@@ -120,14 +128,18 @@ export function CalendarScreen() {
                   const codes = mine
                     .map((s) => types.data.find((st) => st.id === s.shiftTypeId)?.code ?? '?')
                     .join(' ');
+                  const count = openOn.get(date) ?? 0;
+                  const label = t(codes ? 'calendar.day' : 'calendar.dayFree', {
+                    date: formatDate(date, lng),
+                    codes,
+                  });
                   return (
                     <td key={i} className="h-16 border border-slate-200 p-0 align-top">
                       <Link
                         href={dayLink(date)}
-                        aria-label={t(codes ? 'calendar.day' : 'calendar.dayFree', {
-                          date: formatDate(date, lng),
-                          codes,
-                        })}
+                        aria-label={
+                          count > 0 ? `${label}, ${t('calendar.open', { count })}` : label
+                        }
                         aria-current={date === today ? 'date' : undefined}
                         className="flex h-full flex-col gap-1 p-1 aria-[current=date]:bg-slate-100 aria-[current=date]:font-bold aria-[current=date]:ring-2 aria-[current=date]:ring-slate-800 aria-[current=date]:ring-inset"
                       >
@@ -138,6 +150,11 @@ export function CalendarScreen() {
                             type={types.data.find((st) => st.id === s.shiftTypeId)}
                           />
                         ))}
+                        {count > 0 && (
+                          <span aria-hidden="true" className="text-xs text-slate-600">
+                            {t('calendar.openShort', { count })}
+                          </span>
+                        )}
                       </Link>
                     </td>
                   );
```

Change `src/web/src/screens/VeinListScreen.tsx`:

```diff
diff --git a/src/web/src/screens/VeinListScreen.tsx b/src/web/src/screens/VeinListScreen.tsx
index 94bbd17..28530cd 100644
--- a/src/web/src/screens/VeinListScreen.tsx
+++ b/src/web/src/screens/VeinListScreen.tsx
@@ -5,18 +5,21 @@ import { useId } from 'react';
 import { useTranslation } from 'react-i18next';
 import { useShiftTypes, useUnits, type ShiftType, type Unit } from '../api/admin';
 import { useOrg } from '../api/queries';
+import { useOpenShifts, type OpenShift } from '../api/trades';
 import { useMyShifts, useUnitShifts, type VeinTab, type Veins } from '../api/veins';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { RuleReport } from '../components/RuleReport';
 import { VeinRow } from '../components/VeinRow';
 import { addDays, formatLongDate, isDate, isTimeZone, todayAt } from '../i18n/format';
 import { useQueryParams } from './useQueryParams';
 
-const tabs: readonly VeinTab[] = ['mine', 'unit'];
+const tabs: readonly VeinTab[] = ['mine', 'open', 'unit'];
 
 // VeinListScreen is the vein list of one day (AC-20): /shifts?date=…&tab=…,
 // by default today in the organisation's time zone and the person's own
-// shifts. Its tabs are Mine and My unit's roster; Open for me comes with
-// trading (Plan 8). Each row shows the shift's type, times, unit, holder or
+// shifts. Its tabs are Mine, Open for me and My unit's roster; Open for
+// me is the open listings the person may see, each with their results, greyed when they
+// cannot request it (AC-25). Each row shows the shift's type, times, unit, holder or
 // Vacancy, and status, and opens the shift. The day and the tab live in
 // the URL; moving through days replaces it, so Back leaves the list. It
 // fits a 360 px screen (AC-12).
@@ -26,10 +29,12 @@ export function VeinListScreen() {
   const [params, setParams] = useQueryParams(['date', 'tab']);
   const zone = org.data?.timeZone ?? '';
   const date = isDate(params.date) ? params.date : org.data ? todayAt(new Date(), zone) : '';
-  const tab: VeinTab = params.tab === 'unit' ? 'unit' : 'mine';
+  const tab: VeinTab = params.tab === 'unit' || params.tab === 'open' ? params.tab : 'mine';
   const mine = useMyShifts(tab === 'mine' ? date : '', tab === 'mine' ? date : '');
   const unit = useUnitShifts(date, tab === 'unit');
-  const shown = tab === 'mine' ? mine : unit;
+  const open = useOpenShifts(date, date, tab === 'open');
+  const listed = tab === 'mine' ? mine : unit;
+  const shown = tab === 'open' ? open : listed;
   const units = useUnits();
   const types = useShiftTypes();
   const ids = { tabs: useId(), panel: useId() };
@@ -104,9 +109,17 @@ export function VeinListScreen() {
           </p>
         )}
         <ErrorMessage error={error} />
-        {shown.data && units.data && types.data && (
+        {tab === 'open' && open.data && units.data && types.data && (
+          <OpenRows
+            open={open.data.shifts}
+            zone={open.data.timeZone}
+            units={units.data}
+            types={types.data}
+          />
+        )}
+        {tab !== 'open' && listed.data && units.data && types.data && (
           <VeinRows
-            veins={shown.data}
+            veins={listed.data}
             units={units.data}
             types={types.data}
             empty={t(`veins.none.${tab}`)}
@@ -156,3 +169,48 @@ function VeinRows({
     </ul>
   );
 }
+
+// OpenRows lists a day's open shifts for the person, each a link to the
+// shift with their results; one they cannot request is greyed (AC-25).
+function OpenRows({
+  open,
+  zone,
+  units,
+  types,
+}: {
+  open: OpenShift[];
+  zone: string;
+  units: Unit[];
+  types: ShiftType[];
+}) {
+  const { t } = useTranslation();
+  if (!isTimeZone(zone)) {
+    return (
+      <p role="alert" className="text-red-700">
+        {t('roster.badZone', { zone })}
+      </p>
+    );
+  }
+  if (open.length === 0) {
+    return <p>{t('veins.none.open')}</p>;
+  }
+  return (
+    <ul className="flex flex-col divide-y">
+      {open.map((o) => (
+        <li key={o.shift.id} className={o.canRequest ? '' : 'text-slate-500'}>
+          <VeinRow
+            vein={o.shift}
+            zone={zone}
+            unit={units.find((u) => u.id === o.shift.unitId)}
+            type={types.find((st) => st.id === o.shift.shiftTypeId)}
+          />
+          {o.requested ? (
+            <p className="pb-2 text-sm">{t('veins.requested')}</p>
+          ) : (
+            <RuleReport report={o.report} />
+          )}
+        </li>
+      ))}
+    </ul>
+  );
+}
```

- [ ] **Step 5: Write the dashboard's trades**

Create `src/web/src/components/MyTrades.tsx`:

```tsx
'use client';

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useMyTrades } from '../api/trades';
import { ErrorMessage } from './ErrorMessage';
import { VeinRow } from './VeinRow';

// MyTrades is the dashboard's trades (AC-18): first what needs the
// person's action, their offered shifts that requests wait on for them to
// pick one; then their other offered shifts and their requests, each
// leading to the shift.
export function MyTrades() {
  const { t } = useTranslation();
  const ids = { mine: useId(), action: useId() };
  const trades = useMyTrades();
  const units = useUnits();
  const types = useShiftTypes();
  const error = trades.error ?? units.error ?? types.error;
  const data = trades.data;
  const ready = data && units.data && types.data;
  const action = data?.listings.filter((l) => l.listing.state === 'open' && l.requests > 0) ?? [];
  const waiting = data?.listings.filter((l) => !action.includes(l)) ?? [];
  const row = (v: (typeof waiting)[number]['shift']) => (
    <VeinRow
      vein={v}
      zone={data?.timeZone ?? ''}
      unit={units.data?.find((u) => u.id === v.unitId)}
      type={types.data?.find((st) => st.id === v.shiftTypeId)}
      withDate
    />
  );
  return (
    <>
      <section aria-labelledby={ids.action} className="flex flex-col gap-2">
        <h2 id={ids.action} className="font-semibold">
          {t('home.action')}
        </h2>
        <ErrorMessage error={error} />
        {ready && action.length === 0 && <p>{t('home.actionNone')}</p>}
        {ready && action.length > 0 && (
          <ul className="flex flex-col divide-y">
            {action.map((l) => (
              <li key={l.listing.id}>
                {row(l.shift)}
                <p className="pb-2 text-sm">{t('home.pick', { count: l.requests })}</p>
              </li>
            ))}
          </ul>
        )}
      </section>
      <section aria-labelledby={ids.mine} className="flex flex-col gap-2">
        <h2 id={ids.mine} className="font-semibold">
          {t('home.trades')}
        </h2>
        {ready && waiting.length + data.requests.length === 0 && <p>{t('home.tradesNone')}</p>}
        {ready && waiting.length + data.requests.length > 0 && (
          <ul className="flex flex-col divide-y">
            {waiting.map((l) => (
              <li key={l.listing.id}>
                {row(l.shift)}
                <p className="pb-2 text-sm">{t(`home.listing.${l.listing.state}`)}</p>
              </li>
            ))}
            {data.requests.map((r) => (
              <li key={r.request.id}>
                {row(r.shift)}
                <p className="pb-2 text-sm">{t('home.requested')}</p>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
```

Create `src/web/src/components/OpenSoon.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useOrg } from '../api/queries';
import { requestable, useOpenShifts } from '../api/trades';
import { dayLink } from '../api/veins';
import { addDays, todayAt } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { VeinRow } from './VeinRow';

// soonest is how many open shifts the dashboard shows (AC-18).
const soonest = 5;

// OpenSoon is the dashboard's five soonest open shifts the person can
// request (AC-18), from today to six weeks on, the longest range Open for
// me answers, each leading to the shift; and a link to today's Open for me.
export function OpenSoon() {
  const { t } = useTranslation();
  const titleId = useId();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const today = todayAt(new Date(), zone);
  const open = useOpenShifts(today, today ? addDays(today, 41) : '');
  const units = useUnits();
  const types = useShiftTypes();
  const error = open.error ?? units.error ?? types.error;
  const ready = open.data && units.data && types.data;
  const list = requestable(open.data?.shifts).slice(0, soonest);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="font-semibold">
        {t('home.open')}
      </h2>
      <ErrorMessage error={error} />
      {ready && list.length === 0 && <p>{t('home.openNone')}</p>}
      {ready && list.length > 0 && (
        <ul className="flex flex-col divide-y">
          {list.map((o) => (
            <li key={o.shift.id}>
              <VeinRow
                vein={o.shift}
                zone={open.data.timeZone}
                unit={units.data.find((u) => u.id === o.shift.unitId)}
                type={types.data.find((st) => st.id === o.shift.shiftTypeId)}
                withDate
              />
            </li>
          ))}
        </ul>
      )}
      {today && (
        <Link href={dayLink(today, 'open')} className="self-start underline">
          {t('home.openAll')}
        </Link>
      )}
    </section>
  );
}
```

Change `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index 5652bc4..7a85432 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -4,14 +4,19 @@ import Link from 'next/link';
 import { useRouter } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
+import { holds, useApprovals } from '../api/trades';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { MyTrades } from '../components/MyTrades';
 import { NextWeek } from '../components/NextWeek';
 import { Notices } from '../components/Notices';
+import { OpenSoon } from '../components/OpenSoon';
 
 // HomeScreen is the person's dashboard (AC-18): it welcomes them to their
-// hospital, lists their shifts of the next seven days, leads them to their
-// calendar and roster, shows their notices (AC-14), and leads a person who
-// may manage the organisation to its setup (AC-07). SessionGate
+// hospital, lists their shifts of the next seven days, what needs their
+// action, their trades and the soonest open shifts they can request, leads
+// an approver to the approvals queue with how many wait, leads them to
+// their calendar and roster, shows their notices (AC-14), and leads a
+// person who may manage the organisation to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
 // says why.
@@ -21,6 +26,8 @@ export function HomeScreen() {
   const org = useOrg();
   const session = useSession();
   const signOut = useSignOut();
+  const approver = holds(session.data, 'trade.approve');
+  const approvals = useApprovals(approver);
   return (
     <section className="flex flex-col gap-4">
       <h1 className="text-xl font-semibold">
@@ -29,6 +36,15 @@ export function HomeScreen() {
       {org.isPending && <p>{t('app.loading')}</p>}
       {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
       {session.data && <NextWeek />}
+      {session.data && <MyTrades />}
+      {session.data && <OpenSoon />}
+      {approver && (
+        <Link href="/approvals" className="self-start underline">
+          {approvals.data
+            ? t('home.approvals', { count: approvals.data.approvals.length })
+            : t('home.approvalsHeading')}
+        </Link>
+      )}
       <Link href="/roster" className="self-start underline">
         {t('home.roster')}
       </Link>
```

- [ ] **Step 6: Write the texts**

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index cf45413..61755de 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -19,7 +19,24 @@
     "roster": "Roster",
     "nextWeek": "Your next 7 days",
     "nextWeekNone": "You have no shift in the next 7 days.",
-    "calendar": "My calendar"
+    "calendar": "My calendar",
+    "action": "Needs your action",
+    "actionNone": "Nothing needs your action.",
+    "pick_one": "1 request waits for you to pick it.",
+    "pick_other": "{{count}} requests wait for you to pick one.",
+    "trades": "Your trades",
+    "tradesNone": "You have no trade in progress.",
+    "listing": {
+      "open": "Offered: no request yet.",
+      "pending": "Waiting for an approver."
+    },
+    "requested": "You requested this shift.",
+    "open": "Open shifts you can request",
+    "openNone": "No open shift you can request in the next six weeks.",
+    "openAll": "All open shifts",
+    "approvalsHeading": "Approvals",
+    "approvals_one": "Approvals (1 waiting)",
+    "approvals_other": "Approvals ({{count}} waiting)"
   },
   "notFound": {
     "title": "Page not found",
@@ -548,7 +565,21 @@
     "older_one": "1 more unread notice will show once you mark these as read.",
     "markRead": "Mark all as read",
     "lineOnlyHere": "For now Vein can tell you only here in the app. Link LINE to get your notices in LINE too.",
-    "linkLine": "Link LINE"
+    "linkLine": "Link LINE",
+    "openShift": "Open the shift",
+    "kinds": {
+      "trade.requested": "Someone requested a shift you offered.",
+      "trade.withdrawn": "A request for a shift you offered was withdrawn.",
+      "trade.picked": "A trade waits for your approval.",
+      "trade.approved": "A trade was approved.",
+      "trade.rejected": "A trade was rejected.",
+      "trade.declined": "Your request was declined.",
+      "trade.cancelled": "A listing was cancelled.",
+      "trade.expired": "A listing expired at its cutoff.",
+      "trade.fyi": "A trade involving your unit's staff was decided.",
+      "shift.reassigned": "A shift was reassigned.",
+      "shift.flagged": "A shift needs a new holder: its holder is inactive."
+    }
   },
   "vein": {
     "home": "Back to home",
@@ -609,13 +640,17 @@
     "tabs": "Lists",
     "tab": {
       "mine": "Mine",
-      "unit": "My unit’s roster"
+      "unit": "My unit’s roster",
+      "open": "Open for me"
     },
     "none": {
       "mine": "You have no shift on this day.",
-      "unit": "Your units have no published shift on this day."
+      "unit": "Your units have no published shift on this day.",
+      "open": "No open shift you can see on this day."
     },
-    "where": "{{unit}} · {{holder}}"
+    "where": "{{unit}} · {{holder}}",
+    "requested": "You have requested this shift.",
+    "onTop": "+{{amount}}"
   },
   "calendar": {
     "home": "Back to home",
@@ -624,7 +659,10 @@
     "previous": "Previous month",
     "next": "Next month",
     "day": "{{date}}: {{codes}}",
-    "dayFree": "{{date}}: no shift"
+    "dayFree": "{{date}}: no shift",
+    "open_one": "1 open shift you can request",
+    "open_other": "{{count}} open shifts you can request",
+    "openShort": "+{{count}} open"
   },
   "trade": {
     "title": "Trade",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index eab8b02..9187668 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -19,7 +19,24 @@
     "roster": "ตารางเวร",
     "nextWeek": "เวร 7 วันข้างหน้า",
     "nextWeekNone": "คุณไม่มีเวรใน 7 วันข้างหน้า",
-    "calendar": "ปฏิทินเวรของฉัน"
+    "calendar": "ปฏิทินเวรของฉัน",
+    "action": "รอการดำเนินการของคุณ",
+    "actionNone": "ไม่มีรายการรอคุณ",
+    "pick_one": "มี 1 คำขอรอให้คุณเลือก",
+    "pick_other": "มี {{count}} คำขอรอให้คุณเลือก",
+    "trades": "การแลกเวรของคุณ",
+    "tradesNone": "คุณไม่มีการแลกเวรที่ค้างอยู่",
+    "listing": {
+      "open": "เปิดให้ขอแล้ว: ยังไม่มีคำขอ",
+      "pending": "รอผู้อนุมัติ"
+    },
+    "requested": "คุณขอเวรนี้",
+    "open": "เวรเปิดที่คุณขอได้",
+    "openNone": "ไม่มีเวรเปิดที่คุณขอได้ในหกสัปดาห์ข้างหน้า",
+    "openAll": "เวรเปิดทั้งหมด",
+    "approvalsHeading": "รายการอนุมัติ",
+    "approvals_one": "รายการอนุมัติ (รอ 1 รายการ)",
+    "approvals_other": "รายการอนุมัติ (รอ {{count}} รายการ)"
   },
   "notFound": {
     "title": "ไม่พบหน้านี้",
@@ -543,7 +560,21 @@
     "older": "ยังมีการแจ้งเตือนที่ยังไม่อ่านอีก {{count}} รายการ ซึ่งจะแสดงเมื่อคุณทำเครื่องหมายว่าอ่านแล้ว",
     "markRead": "ทำเครื่องหมายว่าอ่านแล้วทั้งหมด",
     "lineOnlyHere": "ตอนนี้ Vein แจ้งเตือนคุณได้เฉพาะในแอปนี้ เชื่อมต่อ LINE เพื่อรับการแจ้งเตือนทาง LINE ด้วย",
-    "linkLine": "เชื่อมต่อ LINE"
+    "linkLine": "เชื่อมต่อ LINE",
+    "openShift": "เปิดเวร",
+    "kinds": {
+      "trade.requested": "มีคนขอเวรที่คุณเปิดให้",
+      "trade.withdrawn": "คำขอเวรที่คุณเปิดให้ถูกถอน",
+      "trade.picked": "มีการแลกเวรรอคุณอนุมัติ",
+      "trade.approved": "การแลกเวรได้รับอนุมัติ",
+      "trade.rejected": "การแลกเวรถูกปฏิเสธ",
+      "trade.declined": "คำขอของคุณถูกปฏิเสธ",
+      "trade.cancelled": "รายการเวรถูกยกเลิก",
+      "trade.expired": "รายการเวรหมดเวลาเมื่อถึงเวลาปิด",
+      "trade.fyi": "มีการตัดสินการแลกเวรของบุคลากรในหน่วยของคุณ",
+      "shift.reassigned": "เวรถูกมอบหมายใหม่",
+      "shift.flagged": "เวรต้องการผู้รับใหม่: ผู้ถือเวรไม่ได้ใช้งานแล้ว"
+    }
   },
   "vein": {
     "home": "กลับหน้าแรก",
@@ -604,13 +635,17 @@
     "tabs": "รายการเวร",
     "tab": {
       "mine": "ของฉัน",
-      "unit": "ตารางเวรหน่วยของฉัน"
+      "unit": "ตารางเวรหน่วยของฉัน",
+      "open": "เปิดให้ฉัน"
     },
     "none": {
       "mine": "วันนี้คุณไม่มีเวร",
-      "unit": "หน่วยงานของคุณไม่มีเวรที่ประกาศแล้วในวันนี้"
+      "unit": "หน่วยงานของคุณไม่มีเวรที่ประกาศแล้วในวันนี้",
+      "open": "ไม่มีเวรเปิดที่คุณเห็นได้ในวันนี้"
     },
-    "where": "{{unit}} · {{holder}}"
+    "where": "{{unit}} · {{holder}}",
+    "requested": "คุณขอเวรนี้แล้ว",
+    "onTop": "+{{amount}}"
   },
   "calendar": {
     "home": "กลับหน้าแรก",
@@ -619,7 +654,10 @@
     "previous": "เดือนก่อน",
     "next": "เดือนถัดไป",
     "day": "{{date}}: {{codes}}",
-    "dayFree": "{{date}}: ไม่มีเวร"
+    "dayFree": "{{date}}: ไม่มีเวร",
+    "open_one": "เวรเปิดที่คุณขอได้ 1 เวร",
+    "open_other": "เวรเปิดที่คุณขอได้ {{count}} เวร",
+    "openShort": "+{{count}} เปิด"
   },
   "trade": {
     "title": "แลกเวร",
```

- [ ] **Step 7: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0. 51 test files, 685 tests.

- [ ] **Step 8: Commit**

From the repository root:

```sh
git add src/web/src/api/notices.ts \
  src/web/src/api/trades.ts \
  src/web/src/api/veins.ts \
  src/web/src/components/MyTrades.tsx \
  src/web/src/components/Notices.tsx \
  src/web/src/components/OpenSoon.tsx \
  src/web/src/components/VeinRow.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/CalendarScreen.tsx \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/screens/OpenForMe.test.tsx \
  src/web/src/screens/VeinList.qa.test.tsx \
  src/web/src/screens/VeinListScreen.tsx \
  src/web/src/test/session.ts
git commit -m "<ticket> feat: show open shifts and trades on the dashboard, calendar and vein list"
```

---

### Task 16: Prove a trade end to end (AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36)

One journey through the real `vein-api` server and database, as Plan 5's
listing journey: an Org Admin sets up a ward and four people; a Roster
Manager rosters and publishes Malee's morning; Malee offers it; Nok, an
RN, finds it open for her and requests it, while Suda, a PN, sees it
blocked and is refused; Malee's trades ask her to pick, and she picks
Nok; the ward's approver approves from the queue, which Malee cannot open;
Nok holds the shift, sees it in her own shifts, and both nurses have the
`trade.approved` notice. Vitest checks the screens that send these calls.

**Files:**
- Test: `src/server/cmd/vein-api/trade_journey_test.go`

- [ ] **Step 1: Write the test**

Create `src/server/cmd/vein-api/trade_journey_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// journeyOpen is Open for me, as far as the journey reads it.
type journeyOpen struct {
	Shifts []struct {
		Shift      journeyVein `json:"shift"`
		CanRequest bool        `json:"canRequest"`
		Report     struct {
			Outcome string `json:"outcome"`
		} `json:"report"`
	} `json:"shifts"`
}

// AC-18, AC-20, AC-25 to AC-29, AC-33 and AC-36, end to end: a nurse
// offers her shift, a colleague of her rank finds it open for her and
// requests it, a junior colleague sees it greyed, the nurse picks the
// request, and the ward's approver approves it from the queue: the
// colleague holds the shift, and both nurses are told, through the real
// vein-api server and database. Vitest checks the screens that send these
// calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC36ANurseTradesAShiftEndToEnd(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "trd-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Trading Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, nok, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	// The month after now in Bangkok: its 10th is days beyond the 24-hour
	// cutoff, whatever today is.
	month := roster.MonthAt(time.Now(), loc).Next()
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, nok.t, suda.t = t, t, t, t, t
			f(t)
		})
	}
	openForMonth := "/api/v1/open-shifts?from=" + month.Date(1) + "&to=" + month.Date(month.Days())

	var wardID, shiftID, listingID, requestID string
	people := map[string]string{}
	step("AC-05/the Org Admin sets up a ward, its staff and their roles", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0]
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"N003", "Nok", "Nursing", "RN", "Ward 5"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		for _, a := range []struct{ staffID, role string }{
			{"R001", "roster_manager"}, {"R001", "approver"}, {"N001", "staff"}, {"N002", "staff"}, {"N003", "staff"},
		} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": wardID,
				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}, {nok, "N003"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	step("AC-14/the Roster Manager rosters Malee's morning and publishes", func(t *testing.T) {
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
	})

	step("AC-26/Malee offers her morning, with a reason", func(t *testing.T) {
		_, raw := malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]string{"reason": "Family"},
			http.StatusCreated)
		l := decodeAs[struct {
			ID    string `json:"id"`
			State string `json:"state"`
		}](t, raw)
		listingID = l.ID
		if l.State != "open" {
			t.Errorf("listing = %s, want open", raw)
		}
	})

	step("AC-20/AC-25/Nok finds it open for her; Suda, a PN, sees it greyed", func(t *testing.T) {
		_, raw := nok.expect(http.MethodGet, openForMonth, nil, http.StatusOK)
		got := decodeAs[journeyOpen](t, raw)
		if len(got.Shifts) != 1 || got.Shifts[0].Shift.ID != shiftID || !got.Shifts[0].CanRequest ||
			got.Shifts[0].Report.Outcome != "pass" || got.Shifts[0].Shift.Status != "open" {
			t.Errorf("Nok's open shifts = %s, want Malee's morning, requestable", raw)
		}
		_, raw = suda.expect(http.MethodGet, openForMonth, nil, http.StatusOK)
		got = decodeAs[journeyOpen](t, raw)
		if len(got.Shifts) != 1 || got.Shifts[0].CanRequest || got.Shifts[0].Report.Outcome != "block" {
			t.Errorf("Suda's open shifts = %s, want Malee's morning, blocked by its rank", raw)
		}
		_, raw = malee.expect(http.MethodGet, openForMonth, nil, http.StatusOK)
		if got := decodeAs[journeyOpen](t, raw); len(got.Shifts) != 0 {
			t.Errorf("Malee's open shifts = %s, want none: her own is not open for her", raw)
		}
	})

	step("AC-28/Nok requests it; Suda is refused", func(t *testing.T) {
		_, raw := nok.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusCreated)
		requestID = decodeAs[struct {
			Request struct {
				ID string `json:"id"`
			} `json:"request"`
		}](t, raw).Request.ID
		suda.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusConflict)
	})

	step("AC-18/AC-29/Malee's dashboard asks her to pick, and she picks Nok", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-trades", nil, http.StatusOK)
		mine := decodeAs[struct {
			Listings []struct {
				Requests int `json:"requests"`
			} `json:"listings"`
		}](t, raw)
		if len(mine.Listings) != 1 || mine.Listings[0].Requests != 1 {
			t.Errorf("Malee's trades = %s, want her listing with one request", raw)
		}
		malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": requestID}, http.StatusOK)
	})

	step("AC-33/AC-36/the ward's approver approves from the queue", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusOK)
		queue := decodeAs[struct {
			Approvals []struct {
				Listing struct {
					ID string `json:"id"`
				} `json:"listing"`
			} `json:"approvals"`
		}](t, raw)
		if len(queue.Approvals) != 1 || queue.Approvals[0].Listing.ID != listingID {
			t.Fatalf("Rosa's queue = %s, want Malee's listing", raw)
		}
		malee.expect(http.MethodGet, "/api/v1/approvals", nil, http.StatusForbidden)
		rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusOK)
	})

	step("AC-36/Nok holds the shift, and both nurses are told", func(t *testing.T) {
		_, raw := nok.expect(http.MethodGet, "/api/v1/shifts/"+shiftID, nil, http.StatusOK)
		got := decodeAs[journeyVein](t, raw)
		if got.Holder == nil || got.Holder.Name != "Nok" || got.Status != "traded" {
			t.Errorf("the shift = %s, want Nok's, traded", raw)
		}
		for _, b := range []*browser{malee, nok} {
			_, raw := b.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
			found := false
			for _, n := range decodeAs[journeyNotices](t, raw).Notices {
				found = found || n.Kind == "trade.approved"
			}
			if !found {
				t.Errorf("notices = %s, want trade.approved", raw)
			}
		}
		_, raw = nok.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(10)+"&to="+month.Date(10), nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 1 || got.Shifts[0].ID != shiftID {
			t.Errorf("Nok's 10th = %s, want the traded morning", raw)
		}
	})
}
```

- [ ] **Step 2: Run it**

```sh
go test ./cmd/vein-api -run TestAC36ANurseTradesAShiftEndToEnd -count=1 -v
```

Expected: it passes at once, with its 8 steps: Tasks 1 to 15 built what it proves. Then run every check:

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...
```

Expected: every package passes.

- [ ] **Step 3: Commit**

From the repository root:

```sh
git add src/server/cmd/vein-api/trade_journey_test.go
git commit -m "<ticket> test: trade a shift end to end"
```

---

## Spec coverage

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-18 Dashboard (Stage 2) | A person's trades and "needs your action" (`GET /my-trades`, Tasks 12, 15); the 5 soonest open shifts they can book (Task 15); the approvals queue for an approver, with its count (Tasks 11, 14, 15). | `TestAC18AC21TheListingViewsShowTrades`, Vitest `AC-18 the dashboard's trades`, the journey's `AC-18/AC-29` step | None |
| AC-19 Calendar (Stage 2) | Each day counts the open shifts the person can book, from a month of Open for me (Tasks 12, 15). | `AC-19` subtest of `TestAC20AC25OpenForMe`, Vitest `AC-19 the calendar counts open shifts` | None |
| AC-20 Vein list (Stage 2) | The tabs Mine, Open for me and My unit's roster; each row's status and on-top amount (Tasks 12, 15). | `TestAC20AC25OpenForMe`, `TestAC18AC21TheListingViewsShowTrades`, Vitest `AC-20 and AC-25 Open for me`, VEIN-055's QA tests as changed, the journey's `AC-20/AC-25` step | None |
| AC-25 Ineligible shown with reason | Open for me and the trade panel show a shift inside the boundary the person cannot book, greyed, Request disabled, every failing check with its limit and actual value (Tasks 10, 12, 13, 15). | `TestAC20AC25OpenForMe`, `AC-25` subtests of `TestAC41ABlockedRequestShowsItsChecks`, Vitest `AC-25` tests | None |
| AC-26 Release | Tasks 4, 10, 13. | `TestAC26AHolderReleasesAShift`, `TestAC26AC30ReleaseRequestPickOverTheAPI`, Vitest `AC-26` tests, the journey | None |
| AC-27 One listing | The `listings_one_active` index (Task 1) and `ErrAlreadyListed` (Tasks 4, 10). | `TestAC27AShiftHasOneActiveListing`, `AC-27` subtests | None |
| AC-28 Request | Own results before confirming, one live request, withdrawal (Tasks 5, 10, 13). | `TestAC28APersonRequestsAListing`, `AC-28` subtests and Vitest tests, the journey | None |
| AC-29 Holder pick | ✅, ⚠️, 🔶 with detail; pending; approvers told (Tasks 5, 10, 13). | `TestAC29TheHolderPicksARequest`, `AC-29` subtests and Vitest test, the journey | None in the app; **Plan 9:** the LINE notice |
| AC-30 Cancel | Tasks 4, 10, 13. | `TestAC30AHolderCancelsAListing`, `AC-30` subtests and Vitest test | **Plan 9:** LINE |
| AC-31 Cutoff expiry | The sweep (Task 8). | `TestAC31AC56ListingsExpireAtTheCutoff`, `TestAC31TheSweepExpiresEveryOrganisationsListings` | **Plan 9:** LINE |
| AC-32 Vacancy | Post, default rank, approval as the pick (Tasks 6, 7, 11, 14). | `TestAC32AnApproverPostsAVacancy`, `TestAC32AVacancyRequestIsApproved`, `TestAC32AC40AC55VacanciesExpiryAndReassignmentOverTheAPI`, Vitest `AC-32 posting a vacancy` | None |
| AC-33 Who approves | Tasks 2, 5, 11, 14. | `TestAC33AC34ADecisionGoesToTheNearestApprovers`, `TestAC33ApproversAreReadFromTheRoleAssignments`, `TestAC33AC39DecideTradesOverTheAPI`, Vitest `AC-33 the approvals queue`, the journey | None |
| AC-34 Conflict rule | Tasks 2, 6, 11. | `TestAC33AC34ADecisionGoesToTheNearestApprovers`, `AC-34` subtest of `TestAC36AnApproverApprovesATrade` | None |
| AC-35 Cross-unit notice | An FYI to the taker's home approvers, who cannot decide (Task 6). | `AC-35` subtest of `TestAC36AnApproverApprovesATrade` | **Plan 9:** LINE |
| AC-36 Approve | Tasks 6, 11, 14. | `TestAC36AnApproverApprovesATrade`, `AC-36` subtests and Vitest test, `TestAC36ANurseTradesAShiftEndToEnd` | None |
| AC-37 Override | Tasks 6, 11, 14. | `TestAC37AC38OverridesAndBlocks`, Vitest `AC-37` tests | None |
| AC-38 Block at approval | Tasks 6, 11, 14. | `TestAC37AC38OverridesAndBlocks`, Vitest `AC-38` test | None |
| AC-39 Reject | Tasks 5, 6, 11, 14. | `TestAC39AnApproverRejectsATrade`, `AC-39` subtests and Vitest test | None |
| AC-40 Emergency reassignment | Tasks 7, 11, 13, 14. | `TestAC40AnApproverReassignsAShift`, `TestAC40FailingChecksNeedAnOverride`, `AC-40` subtests and Vitest tests | **Plan 9:** LINE |
| AC-52 Simultaneous actions | The state machine and row locks (Tasks 1, 4 to 6); "already decided" with a refreshed view (Tasks 10, 13). | `TestListingStates`, `TestAC52APickAndAWithdrawal`, `TestAC52TwoApproversAtOnce`, `AC-52` subtests and Vitest test | None |
| AC-53 Changes mid-trade | A recheck at review, pick and approval with the current values; ineligible requests declined with the reason (Task 5). | `TestAC53ARequestNoLongerEligibleIsDeclined` | None |
| AC-54 Deactivation | Task 9. | `TestAC54DeactivationSettlesThePersonsTrades`, `TestAC54DeactivatingAPersonCancelsTheirListings` | None |
| AC-55 Cutoff during decision | Tasks 6, 11, 14. | `TestAC55ADecisionAfterTheCutoffExpiresTheListing`, `AC-55` subtest and Vitest test | None |
| AC-56 Empty vacancy | Task 8. | `TestAC31AC56ListingsExpireAtTheCutoff` | **Plan 9:** LINE |
| AC-59 Performance | `rules.Checker` (Task 3) and one pass for Open for me (Task 12). | `TestAC59ACheckerReadsWhatChecksShareOnce`, `TestAC59OpenForMeForAMonthTakesUnderASecond` | The 5,000-staff, 200-unit scale is not load-tested (open question 10) |

Also proved along the way, though other plans own these ACs:
- AC-14: only a published shift can be traded (Task 4).
- AC-15: a trade keeps the shift's track and minimum rank (Task 6).
- AC-16 and AC-17: a change or removal by hand or by re-import cancels
  the shift's listing and tells everyone involved (Task 9:
  `TestAC17AChangeCancelsTheShiftsListing`,
  `TestAC17EditingAListedShiftCancelsTheListing`,
  `TestAC17AReImportThatRemovesAListedShiftCancelsItsListing`).
- AC-21: the on-top amount and the trade actions in a vein's history
  (Tasks 12, 13).
- AC-41, AC-42, AC-45: Plan 7's results enforced at request, pick and
  approval, with pending trades in the schedule and the counts
  (`TestAC41ABlockedRequestShowsItsChecks`,
  `TestAC42PendingTradesCountInTheTakersSchedule`,
  `TestAC42AnActionsCheckCountsTradesAndPendingTakes`,
  `TestAC45TradesAreCountedGivenAndTaken`).
- AC-58: another organisation's listings are not found
  (`TestAC58AnotherOrganisationsListingsAreNotFound`); the three tables
  have the tenant policy; every new permitted route refuses without its
  permission; the sweep's definer is reviewed.

## Not in this plan

- **Plan 9 (notifications, audit, export, PDPA):** sending the trade
  notices through LINE; the reminder 12 hours before the cutoff while an
  action is pending (AC-47); the daily digest (AC-49); browsing the trade events in
  the audit viewer beyond the vein history; trades in the Excel export.
- **No plan yet:** a load test of AC-59's 5,000 staff and 200 units
  (open question 10).
- **A later ticket:** adopting PR #7's `Button`, `Card`, `MenuLink` and
  `Notice` in the new screens, once it merges (D18).
- **Left out, not needed by an AC:**
  - swaps (two shifts traded for each other); only releases and vacancies;
  - rejecting a vacancy's request: its approver approves another, or the
    vacancy expires (D12);
  - Open for me across tracks, and pending listings in it (D15);
  - reassigning a shift to its approver, or outside the cutoff (D13);
  - choosing who covers a deactivated person's shifts (D14).

## Open questions

Recommended answers are the decisions above. No question needs an outside
account, a cost or a supplier; each asks the product owner to confirm how
this plan reads the story.

1. **Do vacancies and emergency reassignments count in the trade quota?** Recommended: no. Only releases, approved or pending, count, for the holder and the taker (D7). If they should, `trade.Trades` counts two more kinds of decision; nothing else changes.
2. **Which recheck failures decline a request (AC-53)?** Recommended: only an inactive requester or an eligibility failure (track, rank, unit, boundary). A rule failure stays a result the holder and the approver see, since it may pass later or be overridden (D6). Alternative: decline on any Block failure too.
3. **Does Open for me show other tracks' shifts, or pending ones?** Recommended: neither. The person's own track only, and open listings only (D15). AC-25 asks for shifts "they cannot book" inside the boundary; another track's are never bookable and would fill the list.
4. **Is a listing at its cutoff expired by the minute?** Recommended: the sweep runs every minute, and every action checks the cutoff itself, so nothing succeeds after it; a listing may read open for up to a minute in a list (D9).
5. **May a vacancy be posted for a month whose roster is a Draft, or after its cutoff?** Recommended: no to both. A vacancy is traded, and only published shifts are (D12).
6. **Who may take an emergency reassignment?** Recommended: an active person of the shift's track within reach of its unit, not the approver; an overlap is never overridable, while any other failing check is, with the Rule Override permission (D13).
7. **What does deactivation do to the shifts the person holds?** Recommended: they keep their holder and are flagged in a notice to the nearest Roster Managers, who change them; Vein does not pick a cover (D14).
8. **Is a vacancy with requests in the approvals queue?** Recommended: yes, beside pending releases, since its approval is the pick (D17).
9. **Should the new screens wait for PR #7's components?** Recommended: no. They use today's primitives, and a later ticket adopts `Button`, `Card`, `MenuLink` and `Notice` once PR #7 merges (D18).
10. **Who load-tests AC-59's scale?** This plan proves a 50-person ward's month under a second on PostgreSQL in a test. No plan of the roadmap load-tests 5,000 staff and 200 units. Recommended: a ticket in Plan 9's Stage 2 pilot, against the pilot's hosting, once Plan 6's VEIN-069 (CI) is done.

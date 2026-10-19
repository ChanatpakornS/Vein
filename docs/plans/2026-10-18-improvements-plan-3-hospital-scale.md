# Vein Improvements Plan 3 — Hospital Scale Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after Plan 2's last ticket; the orchestrator assigns the ids. Steps use checkbox (`- [ ]`) syntax for tracking.

**Story:** [`docs/stories/2026-10-18-hospital-scale.md`](../stories/2026-10-18-hospital-scale.md),
AC-72 to AC-75. **Roadmap:** [`2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 3.
**Background:** the M1 design review's "Pilot risks"
([`2026-10-03-vein-m1-design-review.md`](../stories/2026-10-03-vein-m1-design-review.md)):
AC-59's scale, unproven past the 50-person unit, with the approvals queue
(VEIN-092), the People and role lists (VEIN-033) and the dashboard's
42-day `/open-shifts` (VEIN-096) unpaged or unbounded, and the holder
panel's per-requester reads (VEIN-091).

> **Re-check 2026-10-19** (system designer, against `bd5e715`, Plans 1
> and 2 done: VEIN-132 to VEIN-144). The design, its decisions D1–D11,
> the seven tasks' scope and the ticket list are unchanged. Every block of
> Tasks 1 to 6, and Task 7's new files and README hunks, apply to
> `bd5e715` as written and pass (replayed, below); only CI's coverage step
> changed under the plan:
> 1. **CI's coverage step** is no longer Plan 2's planned `done_tickets`
>    form but VEIN-132's `coverage done|all <story> || status=1`, and
>    `TestVEIN132EveryDoneTicketsStoryHasACoverageLine` fails once any
>    ticket of a story is done without its line. So **Task 1** (new Step 5)
>    adds `coverage done docs/stories/2026-10-18-hospital-scale.md || status=1`,
>    as VEIN-140 did for its story; VEIN-140's `scratchStepScript` already
>    keeps the VEIN-132 scratch tests to M1's and data safety's lines, so
>    they need no change. **Task 7**'s hunk is re-derived: it switches the
>    line to `all`, and, since `TestVEIN069…` allows no extra arguments on
>    a coverage line, reads `load.json` inside the `coverage` function for
>    this story only; a new pin, `TestVEIN151…`
>    (`cmd/vein-api/hospital_story_line_test.go`), mirrors `TestVEIN144…`
>    (the name assumes Tasks 1 to 7 are VEIN-145 to VEIN-151). Its
>    `src/deploy/README.md` hunk says only this story reads `load.json`.
>    Open question 9 is resolved.
> 2. **Migrations 0023–0028** need nothing from this plan, which adds
>    none; the load test migrates its scratch database with all of them,
>    the org time-zone trigger (0026) included, and passes.
> 3. **`httpapi`:** `Deps` gained `SignInLimit`, `SignInWindow` and
>    `TrustedProxies`; the load test's `NewServer` call leaves them zero,
>    which `NewServer` defaults. Sign-in refusal per address counts only
>    failures, and the load test's sign-ins succeed. The renamed session
>    cookie (`vein_dev_session` over the test's plain HTTP) is kept by the
>    load test's and `statements_test.go`'s clients unchanged. No Plan 1
>    or 2 test reads `GET /people` or `GET /role-assignments` as a list.
> 4. **Conventions, Read first, Verification, File structure, Step 4 of
>    Task 7:** the base commit, the CI tests that pin `ci.yml`, the files
>    above, and the Go step's `-skip` in Task 7's local coverage run.

**Goal:** Vein answers a 5,000-person hospital as fast as a ward, and CI
proves it on every push. After this plan:
- `GET /api/v1/approvals` answers one page, 50 listings by default
  (`?limit=` 1 to 100), soonest shift first, with `next`, an opaque
  cursor `?after=` takes for the page after; a listing decided between
  pages is not repeated, and one added past the cursor is not skipped
  (AC-72);
- `GET /api/v1/people` answers a page by staff ID with `next`, and
  `?q=` searches name or staff ID on the server, in any case, within the
  units the caller manages; `GET /api/v1/role-assignments` answers a page
  by unit, then staff ID; the web lists show "Show more", People has a
  search box, and Roles finds the person to give a role by search (AC-73);
- the holder's trade panel, and the approver's decision, read a listing's
  requesters in a fixed number of statements, two or twenty (AC-74);
- Open for me, which the dashboard's open shifts are too, reads in a fixed
  number of statements, however many shifts are open (for AC-75);
- CI seeds 5,000 staff in 200 units, with two published months and six
  kept, and fails when Open for me for a month in the 50-person unit, the
  dashboard's six weeks, or the first page of the approvals queue or
  People takes a second or more (AC-75).

Measured here (the load test of Task 7, on `095eff6` and after Task 7):

| Read | Before: median, statements | After: median, statements |
|---|---|---|
| Open for me, a month, 50-person unit | 2.374 s, 412 | 95 ms, 21 |
| Dashboard, six weeks | 3.346 s, 568 | 125 ms, 22 |
| Approvals, first page | 450 ms, 610 (no history) | 81 ms, 13 |
| People, first page | — (unpaged) | 7 ms, 8 |
| People, a search | — | 10 ms, 8 |
| Role assignments, first page | — (unpaged) | 6 ms, 8 |

**Architecture:**
- **Fixed statements, not fewer per row (AC-74, AC-59).** The trade
  checker (`internal/trade/check.go`) checks one taker against one shift
  with `rules.Checker`, and each check read the taker, their track's
  rules, their schedule, their trades and their pending takes, one
  statement each, per requester or per open shift. Task 1 adds batched
  reads, each one statement for any number of people or shifts
  (`roster.ScheduledIn`, `roster.SchedulesOf`, `trade.TradesOf`,
  `trade.PendingTakesOf`, `rules.Checker.PreloadPeople`,
  `PreloadShifts`, `PreloadSchedules`), and `checker.prepare`, which
  loads all of them for a shift's takers before the checks; the checks
  then read from the cache. Task 2 calls it from the holder's review and
  the approver's recheck (`trade/request.go`), and the API names each
  requester from the checker's cache (`httpapi/trades.go`, `reviewedOf`)
  instead of a read per request. Task 3 does the same for Open for me
  (`checker.prepareOpen`, `trade/open.go`), one taker against many
  shifts.
- **Keyset pages (AC-72, AC-73).** A paged list reads `?limit=` and
  `?after=` with `call.pageOf` (`httpapi/pages.go`), answers `next` made
  by `pageCursor` from the last item's sort key while more follow, and
  filters by the units the caller may see in SQL (`call.unitsAllowing`).
  The cursor is base64url of a JSON array of the key's values; a client
  treats it as opaque, and the server checks only its shape and its
  values' types. A crafted cursor reads nothing the caller could not
  already page to: RLS and the unit filter still apply. Sort keys:
  approvals `(shift start, listing id)`, People `(staff_id, id)`, role
  assignments `(unit_id, staff_id, id)`, each unique, so a page starts
  exactly after the last item whatever happens to it.
- **The approvals queue keeps its routing in Go.** Which approver a
  listing goes to (`Route`: the nearest unit with an approver, M1's
  AC-38) depends on the unit tree and the role holders, which SQL does
  not know. `trade.QueuePage` narrows in SQL to listings waiting for a
  decision in the units under the approver's grants, after the cursor, in
  queue order, in chunks of `limit+1` that double up to 800, and keeps
  those `Route` sends to this approver, until it has `limit+1` or the
  candidates run out. Then it reads the page's shifts, live request
  counts and picked people in three statements. The candidates query finds
  due listings first (`s.id = ANY(ARRAY(SELECT shift_id FROM listings
  …))`), so its cost follows what is waiting, not the history kept (561
  ms with six months kept before that change, 81 ms after).
- **People search on the server** is `strpos(lower(name), lower(q)) > 0
  OR strpos(lower(staff_id), lower(q)) > 0` in the units the caller
  manages: literal, so `%` matches only a `%`, and no index or migration
  (10 ms for 5,000 people). The web debounces typing in the Roles person
  finder (300 ms) and submits People's search form.
- **The load test is its own CI step** (`internal/loadtest`, tests
  only). It seeds a scratch database (`testdb.Scratch`) through Vein's own
  stores, and listings and history by SQL, runs `VACUUM ANALYZE` as
  autovacuum would, and serves the real `httpapi` over `httptest` with
  every statement counted by a `pgx` tracer. Each read is signed in as
  the person the AC names, warmed twice, then sampled nine times in a row.
  **Two guards:** the median of the nine must be under 1 s, the AC's
  limit, never padded; and the statements of each request must be within
  the read's cap (30 for Open for me and the dashboard, 20 for approvals,
  15 for People and the role assignments). The cap is deterministic: it
  fails the day a read grows with the data, however fast the runner. The
  median lets one stall on a shared runner (a GC, a noisy neighbour) pass,
  while a read slow every time still fails. Without `-race`, which
  would time the detector. A skip fails the step. Each read logs its
  median, min, max, statements and margin, so a shrinking margin shows
  before it fails.

**Tech stack:** Go 1.25 (`pgx` v5's `QueryTracer`), PostgreSQL 17, React
with TanStack Query v5 (`useInfiniteQuery`, `keepPreviousData`). **No
package is added**: `go.mod`, `go.sum`, `package.json` and
`pnpm-lock.yaml` do not change. **No migration.**

**Read first:**
- The story; the roadmap's rules; the design review's "Pilot risks".
- `src/server/internal/trade/check.go` (`checker`, `Trades`,
  `PendingTakes`), `request.go` (`Review`, `recheck`), `open.go`,
  `queue.go`, `route.go`; `src/server/internal/rules/check.go`
  (`Checker`, `Preload`); `src/server/internal/roster/schedule.go`.
- `src/server/internal/httpapi/trades.go` (`requestOf`),
  `decisions.go` (`listApprovals`, `getDecision`), `open.go`,
  `people.go`, `roles.go`, `openapi.json` and `TestRoutesMatchTheContract`.
- `src/server/internal/trade/open_test.go`'s
  `TestAC59OpenForMeForAMonthTakesUnderASecond`, whose month the load
  test sizes up.
- `src/web/src/lib/api/trades.ts`, `reference.ts`,
  `src/web/src/features/approvals`, `people`, `roles`, `home/ApprovalsLink.tsx`;
  `pnpm gen:api` and `check:api`.
- `.github/workflows/ci.yml` (the `AC coverage` step and its `coverage`
  function) and the tests in `src/server/cmd/vein-api` that pin it:
  `vein069_qa_acceptance_test.go`, the `vein132_*_test.go` files
  (`TestVEIN132EveryDoneTicketsStoryHasACoverageLine`,
  `scratchStepScript`) and `security_story_line_test.go` (`TestVEIN144…`).

**Conventions:**
- Run Go commands in `src/server`, web commands in `src/web`. The
  database tests need the compose PostgreSQL that `src/server/README.md`
  describes.
- A test that proves an AC carries `AC-72` to `AC-75` in its name, as
  M1's tests do; Task 3's carries `AC-59`, the M1 AC it serves. Tests M1
  already had keep their names and change only what they expect.
- `go-standards` applies to every `.go` file and `typescript-standards`
  to every `.ts`/`.tsx` file (the hook injects them). A web feature's test
  lives in that feature (`ApprovalsLink`'s in `features/home`).
- `src/web/src/lib/api/schema.ts` is generated: run `pnpm gen:api` after
  each `openapi.json` change; it is not given here.
- New files are given in full; changed files as diffs that apply with
  `git apply` from the repository root, task after task, on `bd5e715`
  (Plans 1 and 2 done). They were written on `095eff6` (the code of
  `main` at `bd1329d`) and keep its `index` lines and hunk positions; at
  the re-check each applies to `bd5e715`, some at an offset.
- Commit after every task; the subject starts with the ticket id.

**Branch:** the roadmap's branch, which the session assigns. Never
`main`.

**Re-check before Task 1:** done on 2026-10-19 against `bd5e715`, with
Plans 1 and 2 landed (the note under Background). What it checked: CI's
coverage step (now VEIN-132's `coverage` lines; Tasks 1 and 7 changed to
fit), `httpapi.Deps` and the session cookie (the load test needs no
change), migrations 0023–0028 (none needed), the README hunks (all
apply), and every `internal/trade` and `internal/httpapi` hunk (all apply).

**Verification:** at the design gate, every code block was written and
run in a throwaway clone of `095eff6` (Go 1.25.14, PostgreSQL 17 from
`compose.yaml`, Node 22.22.0, pnpm 10.28.0), one commit per task, then
replayed:
- **Red:** each task's tests, put on the tree before its code, fail as
  its Step 2 shows (quoted from the replay, shortened).
- **Green:** after each task, `gofmt -l .` prints nothing, `go vet ./...`
  passes and the task's Go packages pass; after Tasks 4 to 6 the web's
  `format:check`, `lint`, `typecheck`, `check:api` and Vitest pass.
- **Whole module after Task 7:** `go test -race -count=1 ./...
  -skip '^(TestAC60InstallSh|TestAC75)'`, CI's Go step, passes: 28
  packages. `TestVEIN069…` passes against the new `ci.yml`, in the form
  Plan 2 then planned (superseded: see the re-check bullet). The web
  after Task 6: `format:check`, `lint`, `typecheck`, `check:api`, and
  Vitest's 79 files and 1,170 tests pass.
- **The plan itself:** every block of this document, extracted and applied
  in order to a fresh copy of `095eff6` (diffs with `git apply`, new files
  written, `schema.ts` as `pnpm gen:api` made it, Plan 2's then-planned coverage
  step before Task 7's hunk), gives a tree identical to the verified one.
- **The load test** passes after Task 7: seeded in 53 s on a quiet
  machine and up to 1 min 50 s on a loaded one (the six months of history
  are about 35 s of it); the numbers in the Goal's table. On `095eff6`,
  the same test fails: Open for me 2.4 s, the dashboard 3.3 s, each far
  past its statement cap.
- **AC coverage:** with seven stand-in tickets for this plan's (AC-74;
  AC-59 enabler; AC-72; AC-73 deferred to the next; AC-73; AC-75) and
  the Go, load and Vitest results above, the whole-story check of
  `2026-10-18-hospital-scale.md` gives `pass` for AC-72 to AC-75 and
  `Check: PASS`.
- **Re-check, 2026-10-19, on `bd5e715`** (Go 1.25.14, PostgreSQL 17
  from `compose.yaml`, Node 22, pnpm 10.28.0): every block of this
  document, extracted and applied in order to a fresh copy of `bd5e715`
  (diffs with `git apply`, new files written), gives the tree verified
  task by task: after each task `gofmt -l .` prints nothing, `go vet ./...`
  passes and the task's packages pass, with each task's `AC-…` tests run
  and passing (not skipped); after Tasks 4 to 6, with `pnpm gen:api`,
  the web's `format:check`, `lint`, `typecheck`, `check:api` and Vitest
  pass (83 files, 1,591 tests). After Task 7: CI's Go step,
  `go test -race -count=1 -json ./... -skip '^(TestAC60InstallSh|TestAC75)'`,
  passes, 29 packages; the load test passes, seeded in 64 s to 1 min 42 s,
  medians 107, 123, 68, 7, 10 and 6 ms in 21, 22, 13, 8, 8 and 8
  statements; `TestVEIN069…`, the `TestVEIN132…` tests, `TestVEIN139…`,
  `TestVEIN144…` and `TestVEIN151…` pass. Task 1's form of `ci.yml`
  passes all of them but `TestVEIN151…`, which fails as Task 7's Step 3
  shows; without Task 1's line, `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`
  fails once a stand-in VEIN-145 is done. CI's `AC coverage` step, its
  `run:` block run with bash on the results above (stand-ins for
  `install-sh.json` and `playwright.json`) and with only this story's
  line: Task 1's form with only VEIN-145 done passes ("no ACs
  (enablers)"), and with none done fails with `no done ticket`; Task 7's
  form with VEIN-145 to VEIN-151 stand-ins gives `pass` for AC-72 to
  AC-75 and `Check: PASS`, and fails without `load.json`.
- **Unverified:** the GitHub Actions run itself, on a shared runner (the
  YAML parsed and `TestVEIN069…` passes; the runner's speed is the open
  question 2 margin); Playwright (no browser here; `e2e/phone.spec.ts`'s
  People reply changes shape with the API and was type-checked only).

## Decisions

The recommended answers the design assumes; the design gate confirms or
changes them (open questions 1 to 9).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Offset or keyset pages? | **Keyset**: `?after=` the last item's sort key, unique per item. | AC-72: an offset repeats an item when one before it is decided and skips one when one is added; a key does neither. A key also costs the same on page 100 as on page 1. |
| D2 | Page size | **50**, `?limit=` 1 to 100; anything else, or a cursor of the wrong shape, is 400 `bad_request`. | 50 fills a phone screen several times; 100 bounds a page's cost (open question 4). |
| D3 | The cursor | **base64url of a JSON array of the key's values**, opaque to clients, unsigned. | Simple to check; a crafted cursor only starts the page elsewhere inside what RLS and the unit filter allow. |
| D4 | Where the approvals routing runs | **In Go**, over SQL-narrowed candidates, in doubling chunks up to 800. | `Route` needs the unit tree and the role holders; moving it to SQL would duplicate AC-38's rule. |
| D5 | Order of the queue | **Shift start, then listing id**, soonest first. | The queue's order in M1, made unique. |
| D6 | People's search | **On the server**, literal substring of name or staff ID, case-insensitive, no index. | AC-73; 10 ms at 5,000 people; a trigram index needs a migration and the extension (Not in this plan). |
| D7 | Response shape | `{"approvals": [...], "next"}`, **`{"people": [...], "next"}`**, **`{"assignments": [...], "next"}`**; `next` absent on the last page. | People and the assignments were bare arrays: an object leaves room for `next`. The web client changes with the API, in the same ticket. |
| D8 | How the load test measures | **Median of 9 after 2 warm-ups, under 1 s, never padded; plus a statement cap per read.** | The cap catches growth deterministically; the median, not the max, keeps one stall on a shared runner from failing CI (open question 2). |
| D9 | Where the load test runs | **Its own CI step, without `-race`**, in a scratch database; left out of the Go step; a skip fails it. | `-race` multiplies time by 2–10×; a step of its own reports AC-75 apart. |
| D10 | History in the load test | **Six months kept**, copied by SQL. | A read that grows with history (the first approvals query did) fails in CI, not in production (open question 1). |
| D11 | Home link count | **The first page's count, with "+" when more follow** ("Approvals (50+ waiting)"). | No `COUNT(*)` over the queue, which would cost what paging saves (open question 5). |

## File structure

| File | Task | Change |
|---|---|---|
| `src/server/internal/roster/schedule.go` | 1 | `ScheduledIn`, `SchedulesOf` |
| `src/server/internal/rules/check.go` | 1 | `PreloadSchedules` (`Preload` wraps it), `PreloadShifts`, `PreloadPeople`, `Person`, `rulesOf` |
| `src/server/internal/trade/check.go` | 1, 3 | `TradesOf`, `PendingTakesOf`, `checker.prepare` (1); `prepareOpen` (3) |
| `src/server/internal/{roster/schedule,rules/preload,trade/batch}_test.go`, `trade/export_test.go` | 1 | new tests; `Prepare` exported for them |
| `src/server/internal/trade/request.go` | 2 | `Reviewed.Requester`; `recheck` prepares the requesters |
| `src/server/internal/httpapi/{trades,decisions,open}.go` | 2, 4 | `requestOf` pure, `reviewedOf`, `call.me` (2); `listApprovals` paged (4) |
| `src/server/internal/{trade/fixed_reads,httpapi/statements}_test.go` | 2, 3 | new: `TestAC74…` (2), `TestAC59…` (3) |
| `src/server/internal/trade/open.go` | 3 | listings driven from rosters; `prepareOpen` |
| `src/server/internal/trade/queue.go` | 4 | `QueuePage`, `QueueKey`, `Queued` replace `Queue` |
| `src/server/internal/httpapi/pages.go` | 4, 5 | new: `pageOf`, `pageCursor` (4); `unitsAllowing` (5) |
| `src/server/internal/{trade/queue,httpapi/approvals_pages}_test.go` | 4 | new: `TestAC72…` |
| `src/server/internal/httpapi/openapi.json` | 4, 5, 6 | `PageLimit`, `PageAfter`; `Approvals.next`, `People`, `ListedAssignments`; `q` |
| `src/server/internal/people/manage.go` | 5 | `Page`, `PageQuery`, `Key` |
| `src/server/internal/httpapi/people.go` | 5 | `peopleBody`, paged and searched `listPeople` |
| `src/server/internal/{people/page,httpapi/people_pages}_test.go` | 5 | new: `TestAC73…` |
| `src/server/internal/rbac/store.go` | 6 | `AssignmentPage`, `AssignmentKey` replace `ListAssignments` |
| `src/server/internal/httpapi/roles.go` | 6 | `assignmentsBody`, paged `listAssignments` |
| `src/server/internal/{rbac/page,httpapi/assignments_pages}_test.go` | 6 | new: `TestAC73…` |
| `src/server/internal/httpapi/{manage_people,pdpa_qa_acceptance,vein033_acceptance}_test.go`, `src/server/cmd/vein-api/*journey*_test.go` | 5, 6 | the new response shapes |
| `src/server/internal/loadtest/{hospital,load}_test.go` | 7 | new: `TestAC75LoadAtHospitalScale` |
| `src/web/src/lib/api/{trades,reference}.ts`, `features/roles/api.ts` | 4, 5, 6 | infinite queries |
| `src/web/src/features/approvals/ApprovalsScreen.tsx`, `features/home/ApprovalsLink.tsx` | 4 | "Show more"; "50+" |
| `src/web/src/features/people/PeopleScreen.tsx`, `features/roles/RolesScreen.tsx`, `lib/useDebounced.ts` | 5, 6 | search, "Show more", the person finder |
| `src/web/src/lib/i18n/{en,th}.json` | 4, 5, 6 | the new texts |
| `src/web/src/features/**/*.test.tsx`, `src/web/e2e/phone.spec.ts` | 4, 5, 6 | `AC-72`/`AC-73` tests; mocks in the new shapes |
| `src/web/src/lib/api/schema.ts` | 4, 5, 6 | regenerated (`pnpm gen:api`) |
| `.github/workflows/ci.yml` | 1, 7 | this story's `coverage done` line (1); the load step, the Go step skipping it, `load.json` read for this story, the line switched to `coverage all` (7) |
| `src/server/cmd/vein-api/hospital_story_line_test.go` | 7 | new: `TestVEIN151…` pins the `coverage all` line and `load.json` |
| `src/server/README.md`, `src/deploy/README.md` | 4, 7 | review rule 8 (4); "Load test", a layout row, CI item 2 (7) |

| Task | Ticket title | ACs | Depends on |
|---|---|---|---|
| 1 | Batch the trade checker's reads | — (enables 2, 3) | — |
| 2 | Read a trade's requesters in a fixed number of statements | AC-74 | 1 |
| 3 | Read Open for me in a fixed number of statements | — (enables 7) | 1 |
| 4 | Page the approvals queue | AC-72 | — |
| 5 | Page and search the People list | AC-73 (part) | 4 |
| 6 | Page the role assignments | AC-73 | 5 |
| 7 | Load-test hospital scale in CI | AC-75 | 2, 3, 4, 5, 6 |

---

## Task 1: Batch the trade checker's reads

**Delivers:** no AC; enables Task 2 (AC-74) and Task 3; and this story's
`coverage done` line in CI (Step 5). **Files:**
`src/server/internal/roster/schedule.go`, `rules/check.go`,
`trade/check.go`, `trade/export_test.go`; new tests
`roster/schedule_test.go`, `rules/preload_test.go`, `trade/batch_test.go`;
`.github/workflows/ci.yml`.

Each batched read is one statement for any number of IDs, keyed by
lower-cased ID, and gives each ID what the single read gives it; a
malformed ID is `db.ErrNotFound`, and no IDs read nothing.
`checker.prepare` loads, for one shift and many takers: the takers and the
holder, their tracks' rules, their trades in the shift's month, their
pending takes and those shifts, the shift, and the takers' schedules
around it. The checks then read from `rules.Checker`'s caches.

- [ ] **Step 1: Write the failing tests**

`TestScheduledInAndSchedulesOfReadManyAtOnce` compares the batched reads
with `GetScheduled` and `ScheduleOf`;
`TestACheckerPreloadsManyTakersInAFixedNumberOfReads` counts a preload of
many takers as 5 reads and their checks as 0;
`TestTradesOfAndPendingTakesOfReadManyPeopleAsOneDoes` compares with
`Trades` and `PendingTakes`;
`TestAPreparedCheckerChecksManyTakersReadingNothingMore` compares a
prepared checker's reports with an unprepared one's.

`src/server/internal/roster/schedule_test.go` (new):

````go
package roster_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// For AC-74: ScheduledIn and SchedulesOf read many shifts and many people's
// schedules in one statement each, as GetScheduled and ScheduleOf read
// one: published shifts only.
func TestScheduledInAndSchedulesOfReadManyAtOnce(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		ben, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N002", Name: "Ben", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		bens, err := roster.Build(f.place(t, tx), f.month.Date(4), f.morning, ben, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 2), f.shift(t, tx, f.night, 3), bens})
		if err != nil {
			return err
		}
		draft, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month.Next())
		if err != nil {
			return err
		}
		next := roster.Place{Tree: f.place(t, tx).Tree, UnitID: f.ward.ID, Month: f.month.Next(), Loc: mustLoc(t, f.org.TimeZone)}
		drafted, err := roster.Build(next, f.month.Next().Date(1), f.morning, f.ann, "")
		if err != nil {
			return err
		}
		unpublished, err := roster.Add(ctx, tx, draft, []roster.NewShift{drafted})
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		ids := []string{strings.ToUpper(added[0].ID), added[2].ID, unpublished[0].ID, testdb.NewID(t, tx)}
		t.Run("ScheduledIn reads the published shifts named, by lower-cased ID", func(t *testing.T) {
			got, err := roster.ScheduledIn(ctx, tx, ids)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[added[0].ID].Code != "ช" || got[added[2].ID].HolderID != ben.ID {
				t.Errorf("ScheduledIn = %+v, want Ann's and Ben's published shifts only", got)
			}
			one, err := roster.GetScheduled(ctx, tx, added[0].ID)
			if err != nil || got[added[0].ID] != one {
				t.Errorf("ScheduledIn's shift = %+v, GetScheduled's = %+v, %v", got[added[0].ID], one, err)
			}
		})
		from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)
		t.Run("SchedulesOf reads each person's published schedule, as ScheduleOf does", func(t *testing.T) {
			got, err := roster.SchedulesOf(ctx, tx, []string{strings.ToUpper(f.ann.ID), ben.ID, testdb.NewID(t, tx)}, from, to)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{f.ann.ID, ben.ID} {
				one, err := roster.ScheduleOf(ctx, tx, id, from, to)
				if err != nil || !slices.Equal(got[id], one) {
					t.Errorf("SchedulesOf[%s] = %+v, ScheduleOf = %+v, %v", id, got[id], one, err)
				}
			}
			if len(got) != 2 || len(got[f.ann.ID]) != 2 || len(got[ben.ID]) != 1 {
				t.Errorf("SchedulesOf = %+v, want Ann's two published shifts and Ben's one", got)
			}
		})
		t.Run("an ID that is not a UUID", func(t *testing.T) {
			if _, err := roster.ScheduledIn(ctx, tx, []string{"nope"}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("ScheduledIn = %v, want ErrNotFound", err)
			}
			if _, err := roster.SchedulesOf(ctx, tx, []string{"nope"}, from, to); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("SchedulesOf = %v, want ErrNotFound", err)
			}
		})
		t.Run("none asked, none read", func(t *testing.T) {
			if got, err := roster.ScheduledIn(ctx, tx, nil); err != nil || len(got) != 0 {
				t.Errorf("ScheduledIn(nil) = %v, %v", got, err)
			}
			if got, err := roster.SchedulesOf(ctx, tx, nil, from, to); err != nil || len(got) != 0 {
				t.Errorf("SchedulesOf(nil) = %v, %v", got, err)
			}
		})
		return nil
	})
}
````

`src/server/internal/rules/preload_test.go` (new):

````go
package rules_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// For AC-74: a Checker that preloads many takers, the shift and their
// schedules checks each of them reading nothing more, and gives each the
// report Check gives: the reads do not grow with the takers.
func TestACheckerPreloadsManyTakersInAFixedNumberOfReads(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	takers := []people.Person{f.cat}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		for i := range 5 {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("T%04d", i), Name: fmt.Sprintf("Taker %d", i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward5b.ID})
			if err != nil {
				return err
			}
			takers = append(takers, p)
		}
		return nil
	})
	for i, p := range takers {
		f.add(t, f.ward5b.ID, p, f.night, november, 9-i%3, true)
	}
	now := time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok)
	ids := make([]string, 0, len(takers))
	want := make([]rules.Report, 0, len(takers))
	for _, p := range takers {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: p.ID, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		ids, want = append(ids, p.ID), append(want, r)
	}
	var preload, checks int
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		reads := 0
		c, err := rules.NewChecker(ctx, countingTx{Tx: tx, reads: &reads})
		if err != nil {
			return err
		}
		reads = 0
		s, err := roster.GetScheduled(ctx, tx, shift)
		if err != nil {
			return err
		}
		if err := c.PreloadPeople(ctx, append([]string{f.ann.ID}, ids...)); err != nil {
			return err
		}
		if err := c.PreloadShifts(ctx, []string{shift}); err != nil {
			return err
		}
		if err := c.PreloadSchedules(ctx, ids, s.StartsAt, s.EndsAt); err != nil {
			return err
		}
		preload, reads = reads, 0
		for i, id := range ids {
			got, err := c.Check(ctx, rules.Request{ShiftID: shift, TakerID: id, Now: now})
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("AC-74: taker %d: preloaded Checker = %+v, Check = %+v", i+1, got, want[i])
			}
		}
		checks = reads
		return nil
	})
	t.Run("the preload reads people, their track's rules, the shift and the schedules once each", func(t *testing.T) {
		if preload != 5 {
			t.Errorf("preloading %d takers took %d reads, want 5", len(takers), preload)
		}
	})
	t.Run("the checks read nothing more", func(t *testing.T) {
		if checks != 0 {
			t.Errorf("%d checks took %d reads, want 0", len(takers), checks)
		}
	})
}
````

`src/server/internal/trade/batch_test.go` (new):

````go
package trade_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// TradesOf and PendingTakesOf count many people at once as Trades and
// PendingTakes count each: the trade quota of TestAC45's month.
func TestTradesOfAndPendingTakesOfReadManyPeopleAsOneDoes(t *testing.T) {
	f := newFixture(t)
	given := f.shift(t, f.ward5b, f.cat, f.morning, 2)
	taken := f.shift(t, f.ward, f.ann, f.morning, 3)
	pending := f.shift(t, f.ward, f.ann, f.night, 4)
	last := f.shift(t, f.ward, f.ann, f.morning, 30)
	f.tradeRaw(t, given, f.dee.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, taken, f.cat.ID, trade.KindRelease, trade.Approved)
	pendingListing := f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
	f.tradeRaw(t, last, f.dee.ID, trade.KindRelease, trade.Approved)
	everyone := []string{f.ann.ID, strings.ToUpper(f.cat.ID), f.dee.ID, f.eve.ID}
	from, to := at(1, 0), at(1, 0).AddDate(0, 1, 0)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, except := range []string{"", pendingListing} {
			many, err := trade.TradesOf(ctx, tx, everyone, from, to, except)
			if err != nil {
				return err
			}
			takes, err := trade.PendingTakesOf(ctx, tx, everyone, except)
			if err != nil {
				return err
			}
			for _, id := range everyone {
				one, err := trade.Trades(ctx, tx, id, from, to, except)
				if err != nil {
					return err
				}
				if many[strings.ToLower(id)] != one {
					t.Errorf("except %q: TradesOf[%s] = %d, Trades = %d", except, id, many[strings.ToLower(id)], one)
				}
				oneTakes, err := trade.PendingTakes(ctx, tx, id, except)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(takes[strings.ToLower(id)], oneTakes) {
					t.Errorf("except %q: PendingTakesOf[%s] = %v, PendingTakes = %v", except, id, takes[strings.ToLower(id)], oneTakes)
				}
			}
		}
		many, err := trade.TradesOf(ctx, tx, everyone, from, to, "")
		if err != nil {
			return err
		}
		if want := map[string]int{f.ann.ID: 3, f.cat.ID: 3, f.dee.ID: 2}; !reflect.DeepEqual(many, want) {
			t.Errorf("TradesOf = %v, want %v: Eve, with none, left out", many, want)
		}
		if _, err := trade.TradesOf(ctx, tx, []string{"nope"}, from, to, ""); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("TradesOf(malformed) = %v, want ErrNotFound", err)
		}
		if _, err := trade.PendingTakesOf(ctx, tx, []string{"nope"}, ""); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("PendingTakesOf(malformed) = %v, want ErrNotFound", err)
		}
		return nil
	})
}

// A checker prepared for many takers of one shift checks each reading
// nothing more, with the report an unprepared one gives.
func TestAPreparedCheckerChecksManyTakersReadingNothingMore(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	takers := append([]people.Person{f.cat}, f.staffOf(t, f.ward5b, "T", 5)...)
	for i, p := range takers {
		f.shift(t, f.ward5b, p, f.night, 8+i%3)
	}
	ids := make([]string, 0, len(takers))
	for _, p := range takers {
		ids = append(ids, p.ID)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		var want []rules.Report
		for _, id := range ids {
			r, err := trade.CheckFor(ctx, tx, s, id, "", at(1, 0))
			if err != nil {
				return err
			}
			want = append(want, r)
		}
		reads := 0
		c, err := trade.NewCheckerFor(ctx, countingTx{Tx: tx, reads: &reads}, at(1, 0))
		if err != nil {
			return err
		}
		if err := c.Prepare(ctx, s, ids, ""); err != nil {
			return err
		}
		prepared := reads
		for i, id := range ids {
			got, err := c.Check(ctx, s, id, "")
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("taker %d: prepared = %+v, unprepared = %+v", i+1, got, want[i])
			}
		}
		if reads != prepared {
			t.Errorf("%d checks after preparing took %d reads, want 0", len(ids), reads-prepared)
		}
		return nil
	})
}

// staffOf commits n more RNs at home in unit u, named by prefix, and
// returns them.
func (f fixture) staffOf(t *testing.T, u org.Unit, prefix string, n int) []people.Person {
	t.Helper()
	var out []people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for i := range n {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("%s%03d", prefix, i), Name: fmt.Sprintf("%s %d", prefix, i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: u.ID})
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return nil
	})
	return out
}
````

`src/server/internal/trade/export_test.go`:

````diff
diff --git a/src/server/internal/trade/export_test.go b/src/server/internal/trade/export_test.go
index b731e32..48b7e9d 100644
--- a/src/server/internal/trade/export_test.go
+++ b/src/server/internal/trade/export_test.go
@@ -125,3 +125,9 @@ func DigestDueFailing(ctx context.Context, tx pgx.Tx, now time.Time, failID stri
 		return given, err
 	})
 }
+
+// Prepare runs the checker's prepare for takerIDs taking shift s of
+// listing listingID.
+func (c *Checker) Prepare(ctx context.Context, s roster.Shift, takerIDs []string, listingID string) error {
+	return c.c.prepare(ctx, s, takerIDs, listingID)
+}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go vet ./internal/roster/ ./internal/rules/ ./internal/trade/`

Expected (shortened):

```
vet: internal/roster/schedule_test.go:61:23: undefined: roster.ScheduledIn
internal/trade/export_test.go:132:13: c.c.prepare undefined (type *checker has no field or method prepare)
vet: internal/rules/preload_test.go:62:15: c.PreloadPeople undefined (type *rules.Checker has no field or method PreloadPeople)
```

- [ ] **Step 3: Add the batched reads and `prepare`**

`src/server/internal/roster/schedule.go`:

````diff
diff --git a/src/server/internal/roster/schedule.go b/src/server/internal/roster/schedule.go
index 930cba7..c4f5182 100644
--- a/src/server/internal/roster/schedule.go
+++ b/src/server/internal/roster/schedule.go
@@ -4,6 +4,7 @@ import (
 	"context"
 	"errors"
 	"fmt"
+	"strings"
 	"time"
 
 	"github.com/jackc/pgx/v5"
@@ -74,3 +75,62 @@ func ScheduleOf(ctx context.Context, tx pgx.Tx, personID string, from, to time.T
 	}
 	return out, nil
 }
+
+// ScheduledIn returns those of shifts ids that are in published rosters, by
+// lower-cased ID, in one read: the shifts a check of many reads at once
+// (AC-74). A shift of a Draft or of another organisation, and an unknown
+// ID, is left out, as GetScheduled finds none; an ID that is not a UUID
+// returns an error wrapping db.ErrNotFound.
+func ScheduledIn(ctx context.Context, tx pgx.Tx, ids []string) (map[string]Scheduled, error) {
+	for _, id := range ids {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("scheduled shifts: %w", err)
+		}
+	}
+	out := make(map[string]Scheduled, len(ids))
+	if len(ids) == 0 {
+		return out, nil
+	}
+	rows, err := tx.Query(ctx, scheduled+"WHERE id = ANY ($1::uuid[])", ids)
+	if err != nil {
+		return nil, fmt.Errorf("scheduled shifts: %w", err)
+	}
+	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
+	if err != nil {
+		return nil, fmt.Errorf("scheduled shifts: %w", err)
+	}
+	for _, s := range list {
+		out[strings.ToLower(s.ID)] = s
+	}
+	return out, nil
+}
+
+// SchedulesOf returns ScheduleOf for each of personIDs, by lower-cased
+// person ID, in one read (AC-74): a person with no shift in [from, to) is
+// not in it. A person ID that is not a UUID returns an error wrapping
+// db.ErrNotFound.
+func SchedulesOf(ctx context.Context, tx pgx.Tx, personIDs []string, from, to time.Time) (map[string][]Scheduled, error) {
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("schedules: person: %w", err)
+		}
+	}
+	out := map[string][]Scheduled{}
+	if len(personIDs) == 0 {
+		return out, nil
+	}
+	rows, err := tx.Query(ctx, scheduled+`WHERE holder_id = ANY ($1::uuid[]) AND starts_at < $3 AND ends_at > $2
+		ORDER BY starts_at, id`, personIDs, from, to)
+	if err != nil {
+		return nil, fmt.Errorf("schedules: %w", err)
+	}
+	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
+	if err != nil {
+		return nil, fmt.Errorf("schedules: %w", err)
+	}
+	for _, s := range list {
+		k := strings.ToLower(s.HolderID)
+		out[k] = append(out[k], s)
+	}
+	return out, nil
+}
````

`src/server/internal/rules/check.go`:

````diff
diff --git a/src/server/internal/rules/check.go b/src/server/internal/rules/check.go
index 702a601..facb35a 100644
--- a/src/server/internal/rules/check.go
+++ b/src/server/internal/rules/check.go
@@ -4,6 +4,8 @@ import (
 	"context"
 	"errors"
 	"fmt"
+	"maps"
+	"slices"
 	"strings"
 	"time"
 
@@ -271,11 +273,116 @@ func later(a, b time.Time) time.Time {
 // Lookaround either side, so that the checks of every shift starting in
 // it, such as a month of open shifts (AC-59), read it once.
 func (c *Checker) Preload(ctx context.Context, personID string, from, to time.Time) error {
-	if err := db.CheckID(personID); err != nil {
-		return fmt.Errorf("preload: person: %w", err)
+	return c.PreloadSchedules(ctx, []string{personID}, from, to)
+}
+
+// PreloadSchedules reads, in one statement, the published schedules for
+// [from, to), with Lookaround either side, of those of personIDs whose
+// schedules the Checker has not read that far, so that the checks of many
+// takers of the shifts starting in it, such as a listing's requesters
+// (AC-74), read none again. An ID that is not a UUID returns an error
+// wrapping db.ErrNotFound.
+func (c *Checker) PreloadSchedules(ctx context.Context, personIDs []string, from, to time.Time) error {
+	from, to = from.Add(-Lookaround), to.Add(Lookaround)
+	lo, hi := from.Add(-margin), to.Add(margin)
+	var want []string
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return fmt.Errorf("preload: person: %w", err)
+		}
+		key := strings.ToLower(id)
+		have, ok := c.schedules[key]
+		if (ok && !from.Before(have.from) && !to.After(have.to)) || slices.Contains(want, key) {
+			continue
+		}
+		if ok {
+			lo, hi = earlier(lo, have.from), later(hi, have.to)
+		}
+		want = append(want, key)
+	}
+	if len(want) == 0 {
+		return nil
+	}
+	got, err := roster.SchedulesOf(ctx, c.tx, want, lo, hi)
+	if err != nil {
+		return err
+	}
+	for _, key := range want {
+		c.schedules[key] = schedule{from: lo, to: hi, shifts: got[key]}
+	}
+	return nil
+}
+
+// PreloadShifts reads, in one statement, those of shifts ids the Checker
+// has not read, so that checks of them read none again (AC-74). A shift
+// that is not a published one of the organisation is left for its check to
+// find missing; an ID that is not a UUID returns an error wrapping
+// db.ErrNotFound.
+func (c *Checker) PreloadShifts(ctx context.Context, ids []string) error {
+	var want []string
+	for _, id := range ids {
+		if _, ok := c.shifts[strings.ToLower(id)]; !ok {
+			want = append(want, id)
+		}
+	}
+	if len(want) == 0 {
+		return nil
+	}
+	got, err := roster.ScheduledIn(ctx, c.tx, want)
+	if err != nil {
+		return err
+	}
+	maps.Copy(c.shifts, got)
+	return nil
+}
+
+// PreloadPeople reads, in one statement, those of people ids the Checker
+// has not read, then the rules of each of their tracks it has not read, so
+// that checks with them as taker or holder read none again (AC-74). An ID
+// that is no one's is left for its check to find missing; one that is not
+// a UUID returns an error wrapping db.ErrNotFound.
+func (c *Checker) PreloadPeople(ctx context.Context, ids []string) error {
+	var want []string
+	for _, id := range ids {
+		if _, ok := c.persons[strings.ToLower(id)]; !ok {
+			want = append(want, id)
+		}
+	}
+	if len(want) > 0 {
+		list, err := people.ByIDs(ctx, c.tx, want)
+		if err != nil {
+			return err
+		}
+		for _, p := range list {
+			c.persons[strings.ToLower(p.ID)] = p
+		}
+	}
+	for _, id := range ids {
+		if p, ok := c.persons[strings.ToLower(id)]; ok {
+			if _, err := c.rulesOf(ctx, p.TrackID); err != nil {
+				return err
+			}
+		}
+	}
+	return nil
+}
+
+// Person returns person id as the Checker read them, reading them first if
+// it has not: a caller that checks a taker also asks whether they are
+// active, which Check does not. A person of another organisation, an
+// unknown ID and one that is not a UUID return an error wrapping
+// db.ErrNotFound.
+func (c *Checker) Person(ctx context.Context, id string) (people.Person, error) {
+	key := strings.ToLower(id)
+	if p, ok := c.persons[key]; ok {
+		return p, nil
+	}
+	p, err := people.Get(ctx, c.tx, id)
+	if err != nil {
+		return people.Person{}, err
 	}
-	_, err := c.scheduleOf(ctx, personID, from.Add(-Lookaround), to.Add(Lookaround))
-	return err
+	c.persons[key] = p
+	return p, nil
 }
 
 // shiftOf returns the part of s the rules need. The quotas and Days take
@@ -302,27 +409,13 @@ func shiftOf(s roster.Scheduled) Shift {
 // that leaves one without, and memberships_unit_fk keeps a unit with
 // members from being deleted.
 func (c *Checker) party(ctx context.Context, personID, shiftUnitID string, trades int) (Party, error) {
-	key := strings.ToLower(personID)
-	p, ok := c.persons[key]
-	if !ok {
-		var err error
-		if p, err = people.Get(ctx, c.tx, personID); err != nil {
-			return Party{}, err
-		}
-		c.persons[key] = p
+	p, err := c.Person(ctx, personID)
+	if err != nil {
+		return Party{}, err
 	}
-	tr, ok := c.tracks[p.TrackID]
-	if !ok {
-		profile, err := TrackProfile(ctx, c.tx, p.TrackID)
-		if err != nil {
-			return Party{}, err
-		}
-		rows, err := Rows(ctx, c.tx, p.TrackID)
-		if err != nil {
-			return Party{}, err
-		}
-		tr = trackRules{profile: profile, rows: rows}
-		c.tracks[p.TrackID] = tr
+	tr, err := c.rulesOf(ctx, p.TrackID)
+	if err != nil {
+		return Party{}, err
 	}
 	settings, err := ForParty(c.tree, tr.profile, tr.rows, shiftUnitID, p.HomeUnitID)
 	if err != nil {
@@ -331,3 +424,21 @@ func (c *Checker) party(ctx context.Context, personID, shiftUnitID string, trade
 	return Party{Person: eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
 		Trades: trades, Settings: settings}, nil
 }
+
+// rulesOf returns track trackID's defaults and rows, read once.
+func (c *Checker) rulesOf(ctx context.Context, trackID string) (trackRules, error) {
+	if tr, ok := c.tracks[trackID]; ok {
+		return tr, nil
+	}
+	profile, err := TrackProfile(ctx, c.tx, trackID)
+	if err != nil {
+		return trackRules{}, err
+	}
+	rows, err := Rows(ctx, c.tx, trackID)
+	if err != nil {
+		return trackRules{}, err
+	}
+	tr := trackRules{profile: profile, rows: rows}
+	c.tracks[trackID] = tr
+	return tr, nil
+}
````

`src/server/internal/trade/check.go`:

````diff
diff --git a/src/server/internal/trade/check.go b/src/server/internal/trade/check.go
index d05d198..cf7e35f 100644
--- a/src/server/internal/trade/check.go
+++ b/src/server/internal/trade/check.go
@@ -3,6 +3,7 @@ package trade
 import (
 	"context"
 	"fmt"
+	"slices"
 	"strings"
 	"time"
 
@@ -22,32 +23,77 @@ import (
 // An exceptID of "" leaves nothing out. A person or listing ID that is
 // not a UUID returns an error wrapping db.ErrNotFound.
 func Trades(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time, exceptID string) (int, error) {
-	if err := db.CheckID(personID); err != nil {
-		return 0, fmt.Errorf("trades: person: %w", err)
+	n, err := TradesOf(ctx, tx, []string{personID}, from, to, exceptID)
+	if err != nil {
+		return 0, err
+	}
+	return n[strings.ToLower(personID)], nil
+}
+
+// TradesOf returns Trades for each of personIDs, by lower-cased person ID,
+// in one statement (AC-74); a person with none is not in it. Each side of
+// a trade is found through its own index (the decisions' holder and taker,
+// the shifts' holder and time, the requests' requester), so the read grows
+// with the people asked about, not with the organisation's trades.
+func TradesOf(ctx context.Context, tx pgx.Tx, personIDs []string, from, to time.Time, exceptID string) (map[string]int, error) {
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("trades: person: %w", err)
+		}
 	}
 	except, err := listingParam(exceptID)
 	if err != nil {
-		return 0, fmt.Errorf("trades: listing: %w", err)
+		return nil, fmt.Errorf("trades: listing: %w", err)
 	}
-	var n int
-	err = tx.QueryRow(ctx, `
-		SELECT (SELECT count(*)
-		        FROM trade_decisions d
-		        JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
-		        JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
-		        WHERE d.outcome = 'approved' AND (d.holder_id = $1 OR d.taker_id = $1)
-		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)
-		     + (SELECT count(*)
-		        FROM listings l
-		        JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
-		        JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
-		        WHERE l.state = 'pending' AND l.kind = 'release' AND (s.holder_id = $1 OR r.requester_id = $1)
-		          AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid)`,
-		personID, from, to, except).Scan(&n)
+	out := map[string]int{}
+	if len(personIDs) == 0 {
+		return out, nil
+	}
+	// what is the decision or the listing a trade is, so that a trade a
+	// person is on both sides of counts once.
+	rows, err := tx.Query(ctx, `
+		SELECT who::text, count(DISTINCT what)
+		FROM (
+		    SELECT d.holder_id AS who, d.id AS what
+		    FROM trade_decisions d
+		    JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
+		    JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
+		    WHERE d.outcome = 'approved' AND d.holder_id = ANY ($1::uuid[])
+		      AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
+		    UNION ALL
+		    SELECT d.taker_id, d.id
+		    FROM trade_decisions d
+		    JOIN listings l ON l.org_id = d.org_id AND l.id = d.listing_id AND l.kind = 'release'
+		    JOIN shifts s ON s.org_id = d.org_id AND s.id = d.shift_id
+		    WHERE d.outcome = 'approved' AND d.taker_id = ANY ($1::uuid[])
+		      AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
+		    UNION ALL
+		    SELECT s.holder_id, l.id
+		    FROM shifts s
+		    JOIN listings l ON l.org_id = s.org_id AND l.shift_id = s.id AND l.state = 'pending' AND l.kind = 'release'
+		    WHERE s.holder_id = ANY ($1::uuid[]) AND s.starts_at >= $2 AND s.starts_at < $3 AND l.id IS DISTINCT FROM $4::uuid
+		    UNION ALL
+		    SELECT r.requester_id, l.id
+		    FROM trade_requests r
+		    JOIN listings l ON l.org_id = r.org_id AND l.id = r.listing_id AND l.picked_request_id = r.id
+		         AND l.state = 'pending' AND l.kind = 'release'
+		    JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
+		    WHERE r.requester_id = ANY ($1::uuid[]) AND s.starts_at >= $2 AND s.starts_at < $3
+		      AND l.id IS DISTINCT FROM $4::uuid
+		) t
+		GROUP BY who`, personIDs, from, to, except)
 	if err != nil {
-		return 0, fmt.Errorf("trades: %w", err)
+		return nil, fmt.Errorf("trades: %w", err)
+	}
+	var who string
+	var n int
+	if _, err := pgx.ForEachRow(rows, []any{&who, &n}, func() error {
+		out[strings.ToLower(who)] = n
+		return nil
+	}); err != nil {
+		return nil, fmt.Errorf("trades: %w", err)
 	}
-	return n, nil
+	return out, nil
 }
 
 // PendingTakes returns the shifts person personID is taking in trades
@@ -58,29 +104,50 @@ func Trades(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time,
 // schedule. An exceptID of "" leaves nothing out. A person or listing ID
 // that is not a UUID returns an error wrapping db.ErrNotFound.
 func PendingTakes(ctx context.Context, tx pgx.Tx, personID, exceptID string) ([]string, error) {
-	if err := db.CheckID(personID); err != nil {
-		return nil, fmt.Errorf("pending takes: person: %w", err)
+	takes, err := PendingTakesOf(ctx, tx, []string{personID}, exceptID)
+	if err != nil {
+		return nil, err
+	}
+	return takes[strings.ToLower(personID)], nil
+}
+
+// PendingTakesOf returns PendingTakes for each of personIDs, by lower-cased
+// person ID, each by shift ID, in one statement (AC-74); a person taking
+// none is not in it.
+func PendingTakesOf(ctx context.Context, tx pgx.Tx, personIDs []string, exceptID string) (map[string][]string, error) {
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("pending takes: person: %w", err)
+		}
 	}
 	except, err := listingParam(exceptID)
 	if err != nil {
 		return nil, fmt.Errorf("pending takes: listing: %w", err)
 	}
+	out := map[string][]string{}
+	if len(personIDs) == 0 {
+		return out, nil
+	}
 	rows, err := tx.Query(ctx, `
-		SELECT l.shift_id::text
-		FROM listings l
-		JOIN trade_requests r ON r.org_id = l.org_id AND r.id = l.picked_request_id
+		SELECT r.requester_id::text, l.shift_id::text
+		FROM trade_requests r
+		JOIN listings l ON l.org_id = r.org_id AND l.id = r.listing_id AND l.picked_request_id = r.id AND l.state = 'pending'
 		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
 		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
-		WHERE l.state = 'pending' AND r.requester_id = $1 AND l.id IS DISTINCT FROM $2::uuid
-		ORDER BY l.shift_id`, personID, except)
+		WHERE r.requester_id = ANY ($1::uuid[]) AND l.id IS DISTINCT FROM $2::uuid
+		ORDER BY l.shift_id`, personIDs, except)
 	if err != nil {
 		return nil, fmt.Errorf("pending takes: %w", err)
 	}
-	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
-	if err != nil {
+	var who, shift string
+	if _, err := pgx.ForEachRow(rows, []any{&who, &shift}, func() error {
+		k := strings.ToLower(who)
+		out[k] = append(out[k], shift)
+		return nil
+	}); err != nil {
 		return nil, fmt.Errorf("pending takes: %w", err)
 	}
-	return ids, nil
+	return out, nil
 }
 
 // listingParam returns listing ID id as the query's parameter: nil for
@@ -137,14 +204,104 @@ func (c *checker) trades(ctx context.Context, personID string, m roster.Month, e
 	if n, ok := c.counts[k]; ok {
 		return n, nil
 	}
+	if err := c.preloadTrades(ctx, []string{personID}, m, exceptID); err != nil {
+		return 0, err
+	}
+	return c.counts[k], nil
+}
+
+// preloadTrades reads, in one statement, Trades in month m for those of
+// personIDs whose count the checker has not read (AC-74).
+func (c *checker) preloadTrades(ctx context.Context, personIDs []string, m roster.Month, exceptID string) error {
+	var want []string
+	for _, id := range personIDs {
+		k := countKey{personID: strings.ToLower(id), exceptID: strings.ToLower(exceptID), month: m}
+		if _, ok := c.counts[k]; !ok && !slices.Contains(want, k.personID) {
+			want = append(want, k.personID)
+		}
+	}
+	if len(want) == 0 {
+		return nil
+	}
 	loc := c.rules.Zone()
 	from := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, loc)
-	n, err := Trades(ctx, c.tx, personID, from, from.AddDate(0, 1, 0), exceptID)
+	n, err := TradesOf(ctx, c.tx, want, from, from.AddDate(0, 1, 0), exceptID)
 	if err != nil {
-		return 0, err
+		return err
+	}
+	for _, id := range want {
+		c.counts[countKey{personID: id, exceptID: strings.ToLower(exceptID), month: m}] = n[id]
 	}
-	c.counts[k] = n
-	return n, nil
+	return nil
+}
+
+// takesOf returns PendingTakes for personID other than listing exceptID's,
+// read once.
+func (c *checker) takesOf(ctx context.Context, personID, exceptID string) ([]string, error) {
+	key := strings.ToLower(personID) + " " + strings.ToLower(exceptID)
+	if takes, ok := c.takes[key]; ok {
+		return takes, nil
+	}
+	if _, err := c.preloadTakes(ctx, []string{personID}, exceptID); err != nil {
+		return nil, err
+	}
+	return c.takes[key], nil
+}
+
+// preloadTakes reads, in one statement, PendingTakes other than listing
+// exceptID's for those of personIDs whose takes the checker has not read,
+// and returns every shift they take that it read (AC-74).
+func (c *checker) preloadTakes(ctx context.Context, personIDs []string, exceptID string) ([]string, error) {
+	var want []string
+	for _, id := range personIDs {
+		key := strings.ToLower(id) + " " + strings.ToLower(exceptID)
+		if _, ok := c.takes[key]; !ok && !slices.Contains(want, strings.ToLower(id)) {
+			want = append(want, strings.ToLower(id))
+		}
+	}
+	if len(want) == 0 {
+		return nil, nil
+	}
+	got, err := PendingTakesOf(ctx, c.tx, want, exceptID)
+	if err != nil {
+		return nil, err
+	}
+	var all []string
+	for _, id := range want {
+		c.takes[id+" "+strings.ToLower(exceptID)] = got[id]
+		all = append(all, got[id]...)
+	}
+	return all, nil
+}
+
+// prepare reads at once what checking takerIDs as takers of shift s, of
+// listing listingID ("" for none), needs (AC-74): the takers and the
+// holder, their tracks' rules and trades in s's month, the takers'
+// pending takes and those shifts, s itself, and the takers' schedules
+// around s. The checks that follow read nothing more, so a listing's
+// requesters cost a fixed number of statements, however many they are.
+func (c *checker) prepare(ctx context.Context, s roster.Shift, takerIDs []string, listingID string) error {
+	if len(takerIDs) == 0 {
+		return nil
+	}
+	parties := takerIDs
+	if s.HolderID != "" {
+		parties = append([]string{s.HolderID}, takerIDs...)
+	}
+	if err := c.rules.PreloadPeople(ctx, parties); err != nil {
+		return err
+	}
+	if err := c.preloadTrades(ctx, parties, roster.MonthAt(s.StartsAt, c.rules.Zone()), listingID); err != nil {
+		return err
+	}
+	takes, err := c.preloadTakes(ctx, takerIDs, listingID)
+	if err != nil {
+		return err
+	}
+	if err := c.rules.PreloadShifts(ctx, append([]string{s.ID}, takes...)); err != nil {
+		return err
+	}
+	return c.rules.PreloadSchedules(ctx, takerIDs, s.StartsAt, s.EndsAt)
 }
 
 // check runs the rules for takerID taking shift s, of listing listingID
@@ -162,14 +319,8 @@ func (c *checker) check(ctx context.Context, s roster.Shift, takerID, listingID
 			return rules.Report{}, err
 		}
 	}
-	key := strings.ToLower(takerID) + " " + strings.ToLower(listingID)
-	takes, ok := c.takes[key]
-	if !ok {
-		if takes, err = PendingTakes(ctx, c.tx, takerID, listingID); err != nil {
-			return rules.Report{}, err
-		}
-		c.takes[key] = takes
+	if req.Adds, err = c.takesOf(ctx, takerID, listingID); err != nil {
+		return rules.Report{}, err
 	}
-	req.Adds = takes
 	return c.rules.Check(ctx, req)
 }
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/roster/ ./internal/rules/ ./internal/trade/`

Expected: nothing from `gofmt`; `ok` for each package.

- [ ] **Step 5: Check this story's done tickets in CI**

Once this ticket is done, `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`
(Plan 1, VEIN-132) wants a coverage line for this story in CI's
`AC coverage` step, so this first ticket adds it in the `done` form, as
VEIN-132 did for data safety and VEIN-140 for security hardening; Task 7,
the plan's last, switches it to `all`. Until the orchestrator marks this
ticket done, the line fails the step with
`::error::no done ticket of docs/stories/2026-10-18-hospital-scale.md`,
as security hardening's did between VEIN-140's commit and its `done`. With
only this enabler done (`acs: []`), the line checks nothing more and
passes, as data safety's did with only VEIN-132 done. The VEIN-132
scratch-repository tests need no change: `scratchStepScript` (VEIN-140)
already keeps only M1's and data safety's lines.

`.github/workflows/ci.yml`:

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -174,6 +174,7 @@ jobs:
           coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
           coverage all docs/stories/2026-10-18-security-hardening.md || status=1
+          coverage done docs/stories/2026-10-18-hospital-scale.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

- [ ] **Step 6: Run the CI guards and see them pass**

Run: `go test -count=1 -run 'VEIN069|VEIN132|VEIN139|VEIN144' ./cmd/vein-api/`

Expected: `ok`.

- [ ] **Step 7: Commit**

```bash
git add src/server/internal/roster src/server/internal/rules src/server/internal/trade .github/workflows/ci.yml
git commit -m "VEIN-NNN perf(server): batch the trade checker's reads"
```

---

## Task 2: Read a trade's requesters in a fixed number of statements

**Delivers:** AC-74 in full. **Files:** `src/server/internal/trade/request.go`,
`httpapi/trades.go`, `httpapi/decisions.go`, `httpapi/open.go`; new tests
`trade/fixed_reads_test.go`, `httpapi/statements_test.go`.

`Review` and `recheck` call `c.prepare` with every live request's
requester before checking any, and `Reviewed` carries the `Requester`
from the checker's cache. In `httpapi`, `requestOf` no longer reads: it
takes the requester, and `reviewedOf` builds the body from a `Reviewed`;
`call.me` names the caller for their own requests. The API test serves
over a pool of one connection with a `pgx` tracer that counts each
request's statements (`countedServer`); Task 7 counts the same way.

- [ ] **Step 1: Write the failing tests**

`TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements` reviews a
listing with two requesters and one with eight and wants the same count
and each requester named;
`TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements` does the same
through `GET /api/v1/shifts/{id}/trade` (the holder's panel) and
`GET /api/v1/listings/{id}/decision` (the approver's decision).

`src/server/internal/httpapi/statements_test.go` (new):

````go
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// statementsKey is the context key under which a counted request carries
// its count of statements.
type statementsKey struct{}

// statementTracer counts the statements of each request whose context
// carries a count.
type statementTracer struct{}

func (statementTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if n, ok := ctx.Value(statementsKey{}).(*atomic.Int64); ok {
		n.Add(1)
	}
	return ctx
}

func (statementTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// countedServer is the API over a pool of one connection that counts the
// statements of each request it serves.
type countedServer struct {
	http.Handler
	last atomic.Int64 // the statements of the last request served
}

// counted returns f's API with each request's statements counted. Its one
// connection is opened by the first request, which counts the
// connection's own checks too: count a request after another.
func (f orgFixture) counted(t *testing.T) *countedServer {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = statementTracer{}
	cfg.MaxConns = 1
	pool, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	api := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now}, routes)
	s := &countedServer{}
	s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &atomic.Int64{}
		api.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), statementsKey{}, n)))
		s.last.Store(n.Load())
	})
	return s
}

// through returns a copy of c that sends its requests to s, with c's
// session.
func (c *client) through(s *countedServer) *client {
	d := *c
	d.h = s
	return &d
}

// AC-74: the holder's trade panel and the approver's decision read a
// listing's requesters in a fixed number of statements: two requesters
// cost what eight do, and each is named.
func TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements(t *testing.T) {
	tr := setUpTrading(t)
	srv := tr.counted(t)
	askers := []people.Person{tr.cat, tr.dee}
	for i := range 6 {
		askers = append(askers, tr.addPerson(t, fmt.Sprintf("Q%04d", i), fmt.Sprintf("Asker %d", i), tr.ward.ID))
	}
	ask := func(listingID string, ps ...people.Person) {
		t.Helper()
		for _, p := range ps {
			testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
				_, _, err := trade.MakeRequest(context.Background(), tx, p.ID, listingID, tr.clock.Now())
				return err
			})
		}
	}
	// statements returns the statements c's GET of path runs, the second
	// time, and the body.
	statements := func(c *client, path string) (int64, []byte) {
		t.Helper()
		c = c.through(srv)
		c.mustDo(http.MethodGet, path, nil, http.StatusOK)
		b := c.mustDo(http.MethodGet, path, nil, http.StatusOK)
		return srv.last.Load(), b
	}
	release := func(c *client, shiftID string) listingBody {
		t.Helper()
		return decodeBody[listingBody](t, c.mustDo(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]any{},
			http.StatusCreated))
	}
	few, many := release(tr.catC, tr.catShift.ID), release(tr.annC, tr.annShift.ID)
	ask(few.ID, askers[2:4]...)
	ask(many.ID, askers...)
	t.Run("AC-74/the holder's panel: two requesters cost what eight do", func(t *testing.T) {
		two, raw := statements(tr.catC, "/api/v1/shifts/"+tr.catShift.ID+"/trade")
		if got := decodeBody[tradeBody](t, raw); len(got.Requests) != 2 {
			t.Fatalf("Cat's panel = %d requests, want 2", len(got.Requests))
		}
		eight, raw := statements(tr.annC, "/api/v1/shifts/"+tr.annShift.ID+"/trade")
		got := decodeBody[tradeBody](t, raw)
		if len(got.Requests) != len(askers) || eight != two {
			t.Errorf("Ann's panel: %d requests in %d statements, Cat's 2 in %d; want the same number", len(got.Requests), eight, two)
		}
		for i, r := range got.Requests {
			if r.Requester.ID != askers[i].ID || r.Requester.Name != askers[i].Name {
				t.Errorf("request %d: requester %+v, want %s", i+1, r.Requester, askers[i].Name)
			}
		}
	})
	pick := func(c *client, l listingBody, by people.Person) {
		t.Helper()
		for _, r := range tradeOf(t, c, l.ShiftID).Requests {
			if r.Requester.ID == by.ID {
				c.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/pick", map[string]string{"requestId": r.ID}, http.StatusOK)
				return
			}
		}
		t.Fatalf("no request of %s to pick", by.Name)
	}
	pick(tr.catC, few, askers[2])
	pick(tr.annC, many, askers[2])
	t.Run("AC-74/the approver's decision: rechecking two requests costs what eight do", func(t *testing.T) {
		two, raw := statements(tr.approver, "/api/v1/listings/"+few.ID+"/decision")
		if got := decodeBody[decisionBody](t, raw); len(got.Requests) != 1 || got.Requests[0].Requester.Name != askers[2].Name {
			t.Fatalf("decision = %+v, want the picked request, named", got.Requests)
		}
		eight, _ := statements(tr.approver, "/api/v1/listings/"+many.ID+"/decision")
		if eight != two {
			t.Errorf("deciding over 8 live requests took %d statements, over 2 %d; want the same number", eight, two)
		}
	})
}
````

`src/server/internal/trade/fixed_reads_test.go` (new):

````go
package trade_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-74: the holder's review of a listing's requests runs the same number
// of statements for two requesters as for eight, and names each requester.
func TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	review := func() (int, []trade.Reviewed) {
		n := 0
		var reviewed []trade.Reviewed
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			reviewed, err = trade.Review(ctx, countingTx{Tx: tx, reads: &n}, l.ID, at(1, 0))
			return err
		})
		return n, reviewed
	}
	askers := append([]people.Person{f.cat, f.dee}, f.staffOf(t, f.ward5b, "R", 6)...)
	for _, p := range askers[:2] {
		if _, _, err := f.ask(t, p, l.ID); err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
	}
	two, reviewed := review()
	if len(reviewed) != 2 {
		t.Fatalf("Review = %d requests, want 2", len(reviewed))
	}
	for _, p := range askers[2:] {
		if _, _, err := f.ask(t, p, l.ID); err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
	}
	eight, reviewed := review()
	t.Run("AC-74/eight requesters cost the statements two do", func(t *testing.T) {
		if len(reviewed) != len(askers) || eight != two {
			t.Errorf("Review: %d requests in %d statements, 2 in %d; want the same number", len(reviewed), eight, two)
		}
	})
	t.Run("AC-74/each request comes with its requester", func(t *testing.T) {
		for i, x := range reviewed {
			if x.Requester.ID != x.Request.RequesterID || x.Requester.Name != askers[i].Name {
				t.Errorf("request %d: requester %+v, want %s", i+1, x.Requester, askers[i].Name)
			}
		}
	})
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go vet ./internal/trade/ ./internal/httpapi/`

Expected (shortened):

```
vet: internal/trade/fixed_reads_test.go:55:9: x.Requester undefined (type trade.Reviewed has no field or method Requester)
```

- [ ] **Step 3: Prepare the requesters and name them from the cache**

`src/server/internal/httpapi/decisions.go`:

````diff
diff --git a/src/server/internal/httpapi/decisions.go b/src/server/internal/httpapi/decisions.go
index 8a8731c..19a797e 100644
--- a/src/server/internal/httpapi/decisions.go
+++ b/src/server/internal/httpapi/decisions.go
@@ -354,11 +354,7 @@ func getDecision(c *call) (int, any, error) {
 		if l.Kind == trade.KindVacancy && !routed[strings.ToLower(x.Request.ID)] {
 			continue // routed to another approver, such as the caller's own request
 		}
-		rb, err := c.requestOf(x.Request, &x.Report, loc)
-		if err != nil {
-			return 0, nil, err
-		}
-		b.Requests = append(b.Requests, rb)
+		b.Requests = append(b.Requests, reviewedOf(x, loc))
 	}
 	return http.StatusOK, b, nil
 }
````

`src/server/internal/httpapi/open.go`:

````diff
diff --git a/src/server/internal/httpapi/open.go b/src/server/internal/httpapi/open.go
index d72fbf1..9bcc0bb 100644
--- a/src/server/internal/httpapi/open.go
+++ b/src/server/internal/httpapi/open.go
@@ -112,11 +112,8 @@ func listMyTrades(c *call) (int, any, error) {
 			Requests: x.Requests})
 	}
 	for _, x := range mine.Requests {
-		rb, err := c.requestOf(x.Request, nil, loc)
-		if err != nil {
-			return 0, nil, err
-		}
-		b.Requests = append(b.Requests, myRequestBody{Request: rb, Shift: withListing(veinOf(x.Shift, loc), x.Listing)})
+		b.Requests = append(b.Requests, myRequestBody{Request: requestOf(x.Request, c.me(), nil, loc),
+			Shift: withListing(veinOf(x.Shift, loc), x.Listing)})
 	}
 	return http.StatusOK, b, nil
 }
````

`src/server/internal/httpapi/trades.go`:

````diff
diff --git a/src/server/internal/httpapi/trades.go b/src/server/internal/httpapi/trades.go
index cae0594..c6e80ec 100644
--- a/src/server/internal/httpapi/trades.go
+++ b/src/server/internal/httpapi/trades.go
@@ -83,20 +83,27 @@ type requestBody struct {
 	Report    *reportBody        `json:"report,omitempty"`
 }
 
-// requestOf returns r as a body, its requester named, with report when it
-// is not nil.
-func (c *call) requestOf(r trade.Request, report *rules.Report, loc *time.Location) (requestBody, error) {
-	p, err := people.Get(c.ctx, c.tx, r.RequesterID)
-	if err != nil {
-		return requestBody{}, err
-	}
-	b := requestBody{ID: r.ID, ListingID: r.ListingID, Requester: holderBody{ID: p.ID, Name: p.Name}, State: r.State,
+// requestOf returns r as a body, named as its requester, who was read
+// with the others (AC-74), with report when it is not nil.
+func requestOf(r trade.Request, requester holderBody, report *rules.Report, loc *time.Location) requestBody {
+	b := requestBody{ID: r.ID, ListingID: r.ListingID, Requester: requester, State: r.State,
 		Reason: r.Reason, CreatedAt: r.CreatedAt.In(loc)}
 	if report != nil {
 		rb := reportOf(*report)
 		b.Report = &rb
 	}
-	return b, nil
+	return b
+}
+
+// me is the caller as a request's requester: their own requests need no
+// read to be named.
+func (c *call) me() holderBody {
+	return holderBody{ID: c.principal.PersonID, Name: c.principal.Name}
+}
+
+// reviewedOf returns x as a body, with its requester and its results.
+func reviewedOf(x trade.Reviewed, loc *time.Location) requestBody {
+	return requestOf(x.Request, holderBody{ID: x.Requester.ID, Name: x.Requester.Name}, &x.Report, loc)
 }
 
 // tradeBody is a shift as its trade panel shows it to the caller (AC-25,
@@ -347,11 +354,7 @@ func getTrade(c *call) (int, any, error) {
 			return 0, nil, err
 		}
 		for _, x := range reviewed {
-			rb, err := c.requestOf(x.Request, &x.Report, loc)
-			if err != nil {
-				return 0, nil, err
-			}
-			b.Requests = append(b.Requests, rb)
+			b.Requests = append(b.Requests, reviewedOf(x, loc))
 		}
 		// The review may have unpicked the listing.
 		if l, err = trade.Get(c.ctx, c.tx, l.ID); err != nil {
@@ -371,10 +374,7 @@ func getTrade(c *call) (int, any, error) {
 			pickedBy = r.RequesterID
 		}
 		if strings.EqualFold(r.RequesterID, c.principal.PersonID) && r.State.Live() {
-			rb, err := c.requestOf(r, nil, loc)
-			if err != nil {
-				return 0, nil, err
-			}
+			rb := requestOf(r, c.me(), nil, loc)
 			b.MyRequest = &rb
 		}
 	}
@@ -479,11 +479,7 @@ func requestListing(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	rb, err := c.requestOf(r, nil, loc)
-	if err != nil {
-		return 0, nil, err
-	}
-	return http.StatusCreated, madeRequestBody{Request: rb, Report: reportOf(report)}, nil
+	return http.StatusCreated, madeRequestBody{Request: requestOf(r, c.me(), nil, loc), Report: reportOf(report)}, nil
 }
 
 // withdrawRequest withdraws the caller's request (AC-28). A request the
@@ -504,11 +500,7 @@ func withdrawRequest(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	rb, err := c.requestOf(r, nil, loc)
-	if err != nil {
-		return 0, nil, err
-	}
-	return http.StatusOK, rb, nil
+	return http.StatusOK, requestOf(r, c.me(), nil, loc), nil
 }
 
 // pickBody names the request a holder picks (AC-29).
````

`src/server/internal/trade/request.go`:

````diff
diff --git a/src/server/internal/trade/request.go b/src/server/internal/trade/request.go
index c279ecc..83b9728 100644
--- a/src/server/internal/trade/request.go
+++ b/src/server/internal/trade/request.go
@@ -60,10 +60,12 @@ const (
 	DeclinedHolderInactive = "holder_inactive"    // the shift's holder was deactivated (AC-54)
 )
 
-// Reviewed is a live request with the rules' results for it now (AC-29).
+// Reviewed is a live request with the rules' results for it now (AC-29),
+// and its requester, read with the others at once (AC-74).
 type Reviewed struct {
-	Request Request
-	Report  rules.Report
+	Request   Request
+	Requester people.Person
+	Report    rules.Report
 }
 
 // MakeRequest asks for listing listingID for requesterID at now (AC-28),
@@ -397,33 +399,43 @@ func Review(ctx context.Context, tx pgx.Tx, listingID string, now time.Time) ([]
 // shift s, at c's time (AC-53): a request whose requester is no longer
 // active, or no longer passes AC-22's checks, is declined with the reason,
 // and its requester told; a picked one so declined returns the listing to
-// OPEN (reopen). It returns the listing as it now is and the requests still live,
-// with their reports. Rule failures other than eligibility leave a request
-// live: the holder or approver sees them (AC-29, AC-38). After each
-// decline it resets c, since it wrote.
+// OPEN (reopen). It returns the listing as it now is and the requests
+// still live, with their requesters and reports. Rule failures other than
+// eligibility leave a request live: the holder or approver sees them
+// (AC-29, AC-38). It reads what every check needs at once
+// (checker.prepare, AC-74); after each decline it resets c, since it
+// wrote, and reads it again for the requests left.
 func recheck(ctx context.Context, tx pgx.Tx, c *checker, l Listing, s roster.Shift) (Listing, []Reviewed, error) {
 	requests, err := Requests(ctx, tx, l.ID)
 	if err != nil {
 		return Listing{}, nil, err
 	}
-	var out []Reviewed
+	var live []Request
 	for _, r := range requests {
-		if !r.State.Live() {
-			continue
+		if r.State.Live() {
+			live = append(live, r)
+		}
+	}
+	var out []Reviewed
+	for i, r := range live {
+		if err := c.prepare(ctx, s, requesterIDs(live[i:]), l.ID); err != nil {
+			return Listing{}, nil, err
+		}
+		requester, err := c.rules.Person(ctx, r.RequesterID)
+		if err != nil {
+			return Listing{}, nil, err
 		}
 		reason := ""
 		var report rules.Report
-		if _, err := active(ctx, tx, r.RequesterID); errors.Is(err, ErrInactive) {
+		if !requester.Active {
 			reason = DeclinedInactive
-		} else if err != nil {
-			return Listing{}, nil, err
 		} else if report, err = c.check(ctx, s, r.RequesterID, l.ID); err != nil {
 			return Listing{}, nil, err
 		} else if !eligible(report) {
 			reason = DeclinedNotEligible
 		}
 		if reason == "" {
-			out = append(out, Reviewed{Request: r, Report: report})
+			out = append(out, Reviewed{Request: r, Requester: requester, Report: report})
 			continue
 		}
 		declined, err := closeRequest(ctx, tx, r.ID, RequestDeclined, reason, c.now)
@@ -448,6 +460,15 @@ func recheck(ctx context.Context, tx pgx.Tx, c *checker, l Listing, s roster.Shi
 	return l, out, nil
 }
 
+// requesterIDs returns the requester of each of requests, in their order.
+func requesterIDs(requests []Request) []string {
+	ids := make([]string, 0, len(requests))
+	for _, r := range requests {
+		ids = append(ids, r.RequesterID)
+	}
+	return ids
+}
+
 // eligible reports whether report has no failing eligibility result: the
 // taker passes AC-22's checks 1 to 3.
 func eligible(report rules.Report) bool {
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/trade/ ./internal/httpapi/`

Expected: `ok` for both; `TestAC74…` passes, as do M1's trade, decision
and panel tests unchanged.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/trade src/server/internal/httpapi
git commit -m "VEIN-NNN perf(server): read a trade's requesters in a fixed number of statements"
```

---

## Task 3: Read Open for me in a fixed number of statements

**Delivers:** no AC in full; enables Task 7 (AC-75), and its test names
AC-59, the M1 AC whose scale it serves. **Files:**
`src/server/internal/trade/check.go`, `trade/open.go`,
`trade/fixed_reads_test.go`.

`prepareOpen` is `prepare` turned around: one taker, many shifts. It
reads the shifts, their holders and the holders' trades and the taker's
schedule over the whole range at once. `open.go` drives its listing query
from the published rosters in range and calls `prepareOpen` where it
called `Preload`.

- [ ] **Step 1: Write the failing test**

`TestAC59OpenForMeReadsInAFixedNumberOfStatements` lists three open
shifts of three holders, then twelve of twelve, and wants the same count.

`src/server/internal/trade/fixed_reads_test.go`:

````diff
diff --git a/src/server/internal/trade/fixed_reads_test.go b/src/server/internal/trade/fixed_reads_test.go
index 3d96dc7..8fedf2d 100644
--- a/src/server/internal/trade/fixed_reads_test.go
+++ b/src/server/internal/trade/fixed_reads_test.go
@@ -58,3 +58,45 @@ func TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements(t *testing.T) {
 		}
 	})
 }
+
+// AC-59: Open for me runs the same number of statements for three
+// open shifts of three holders as for twelve of twelve: the shifts, their
+// holders and the holders' trades are read at once.
+func TestAC59OpenForMeReadsInAFixedNumberOfStatements(t *testing.T) {
+	f := newFixture(t)
+	holders := f.staffOf(t, f.ward, "H", 12)
+	var shifts []string
+	for i, p := range holders {
+		shifts = append(shifts, f.shift(t, f.ward, p, f.morning, 10+i))
+	}
+	reads := func() (int, int) {
+		n := 0
+		var offered []trade.Offered
+		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
+			var err error
+			offered, err = trade.OpenFor(ctx, countingTx{Tx: tx, reads: &n}, f.cat.ID, "2026-11-01", "2026-11-30", at(1, 0))
+			return err
+		})
+		return n, len(offered)
+	}
+	for i := range 3 {
+		if _, err := f.release(t, holders[i], shifts[i], trade.Offer{}, at(1, 0)); err != nil {
+			t.Fatal(err)
+		}
+	}
+	few, listed := reads()
+	if listed != 3 {
+		t.Fatalf("Open for me = %d shifts, want 3", listed)
+	}
+	for i := 3; i < len(holders); i++ {
+		if _, err := f.release(t, holders[i], shifts[i], trade.Offer{}, at(1, 0)); err != nil {
+			t.Fatal(err)
+		}
+	}
+	many, listed := reads()
+	t.Run("AC-59/twelve open shifts cost the statements three do", func(t *testing.T) {
+		if listed != len(holders) || many != few {
+			t.Errorf("Open for me: %d shifts in %d statements, 3 in %d; want the same number", listed, many, few)
+		}
+	})
+}
````

- [ ] **Step 2: Run it and see it fail**

Run: `go test -count=1 -run TestAC59OpenForMeReadsInAFixedNumberOfStatements ./internal/trade/`

Expected:

```
--- FAIL: TestAC59OpenForMeReadsInAFixedNumberOfStatements (0.57s)
    --- FAIL: TestAC59OpenForMeReadsInAFixedNumberOfStatements/AC-59/twelve_open_shifts_cost_the_statements_three_do (0.00s)
        fixed_reads_test.go:99: Open for me: 12 shifts in 49 statements, 3 in 22; want the same number
```

- [ ] **Step 3: Prepare Open for me at once**

`src/server/internal/trade/check.go`:

````diff
diff --git a/src/server/internal/trade/check.go b/src/server/internal/trade/check.go
index cf7e35f..38a08ae 100644
--- a/src/server/internal/trade/check.go
+++ b/src/server/internal/trade/check.go
@@ -304,6 +304,43 @@ func (c *checker) prepare(ctx context.Context, s roster.Shift, takerIDs []string
 	return c.rules.PreloadSchedules(ctx, takerIDs, s.StartsAt, s.EndsAt)
 }
 
+// prepareOpen reads at once what checking takerID as the taker of each of
+// shifts, which start from first and end by last, needs (AC-59): the
+// shifts and the shifts the taker takes in pending trades, the taker and
+// the holders, their tracks' rules, their trades in each month the shifts
+// start in, and the taker's schedule. The checks of an open listing that
+// follow, as no listing's (""), read nothing more.
+func (c *checker) prepareOpen(ctx context.Context, takerID string, shifts []roster.Listed, first, last time.Time) error {
+	ids := make([]string, 0, len(shifts))
+	parties := []string{takerID}
+	var months []roster.Month
+	for _, s := range shifts {
+		ids = append(ids, s.ID)
+		if s.HolderID != "" {
+			parties = append(parties, s.HolderID)
+		}
+		if m := roster.MonthAt(s.StartsAt, c.rules.Zone()); !slices.Contains(months, m) {
+			months = append(months, m)
+		}
+	}
+	takes, err := c.preloadTakes(ctx, []string{takerID}, "")
+	if err != nil {
+		return err
+	}
+	if err := c.rules.PreloadShifts(ctx, append(ids, takes...)); err != nil {
+		return err
+	}
+	if err := c.rules.PreloadPeople(ctx, parties); err != nil {
+		return err
+	}
+	for _, m := range months {
+		if err := c.preloadTrades(ctx, parties, m, ""); err != nil {
+			return err
+		}
+	}
+	return c.rules.Preload(ctx, takerID, first, last)
+}
+
 // check runs the rules for takerID taking shift s, of listing listingID
 // ("" for none, as in a reassignment), with the trades and pending takes
 // of both sides other than this listing's (AC-42, AC-45).
````

`src/server/internal/trade/open.go`:

````diff
diff --git a/src/server/internal/trade/open.go b/src/server/internal/trade/open.go
index 31adb7b..38a36dc 100644
--- a/src/server/internal/trade/open.go
+++ b/src/server/internal/trade/open.go
@@ -51,7 +51,9 @@ func (o Offered) CanRequest() bool { return o.Checked && o.Refused == nil && o.R
 // one of their units (InReach); eligible or not, each with their results,
 // by start, then shift ID. A pending listing is not shown. Each is refused
 // as Preview refuses it (refusal). One rules.Checker serves them all,
-// reading the person's schedule once (AC-59). Dates are checked as
+// reading the person's schedule once, and the shifts, their holders and
+// the holders' trades at once (checker.prepareOpen), so the statements it
+// runs do not grow with the listings (AC-59). Dates are checked as
 // roster.CheckRange checks them; a person ID that is not a UUID, or of no
 // one, returns an error wrapping db.ErrNotFound. It reads without locking.
 func OpenFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time.Time) ([]Offered, error) {
@@ -96,11 +98,16 @@ func openFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time
 	if len(units) == 0 {
 		return nil, nil
 	}
+	// The shifts are found through their units' rosters of the months
+	// the range covers, so the read does not grow with the months of
+	// rosters kept (AC-59).
 	rows, err := tx.Query(ctx, `
 		SELECT `+listingColumns+` FROM listings
 		WHERE state = 'open' AND shift_id IN (
-		    SELECT id FROM shifts WHERE track_id = $1 AND holder_id IS DISTINCT FROM $2
-		    AND unit_id = ANY ($5::uuid[]) AND shift_date BETWEEN $3::date AND $4::date)`,
+		    SELECT s.id FROM rosters ro
+		    JOIN shifts s ON s.org_id = ro.org_id AND s.roster_id = ro.id
+		    WHERE ro.unit_id = ANY ($5::uuid[]) AND ro.month BETWEEN date_trunc('month', $3::date)::date AND $4::date
+		      AND s.shift_date BETWEEN $3::date AND $4::date AND s.track_id = $1 AND s.holder_id IS DISTINCT FROM $2)`,
 		me.TrackID, personID, from, to, units)
 	if err != nil {
 		return nil, fmt.Errorf("open shifts: %w", err)
@@ -148,7 +155,7 @@ func openFor(ctx context.Context, tx pgx.Tx, personID, from, to string, now time
 		return nil, err
 	}
 	if check {
-		if err := c.rules.Preload(ctx, personID, first, last); err != nil {
+		if err := c.prepareOpen(ctx, personID, reached, first, last); err != nil {
 			return nil, err
 		}
 	}
````

- [ ] **Step 4: Run it and see it pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/trade/ ./internal/httpapi/`

Expected: `ok` for both; `TestAC59OpenForMeForAMonthTakesUnderASecond`
and the open-shift API tests pass unchanged.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/trade
git commit -m "VEIN-NNN perf(server): read Open for me in a fixed number of statements"
```

---

## Task 4: Page the approvals queue

**Delivers:** AC-72 in full. **Files:** `src/server/internal/trade/queue.go`,
`httpapi/pages.go` (new), `httpapi/decisions.go`, `httpapi/openapi.json`,
`src/server/README.md`; web `lib/api/trades.ts`,
`features/approvals/ApprovalsScreen.tsx`, `features/home/ApprovalsLink.tsx`,
`lib/i18n/{en,th}.json`, `lib/api/schema.ts` (generated); new tests
`trade/queue_test.go`, `httpapi/approvals_pages_test.go`,
`features/home/ApprovalsLink.test.tsx`; `features/approvals/Approvals.test.tsx`.

`trade.QueuePage(ctx, tx, approverID, after *QueueKey, limit)` returns
the page, `[]Queued` (the listing, its shift, the picked person, the live
request count), and whether more follow. `Queue`, which read every
listing, goes; `listApprovals` was its one caller. The cursor is
`[starts_at as RFC 3339 with nanoseconds, listing id]`. On the web,
`useApprovals` is an infinite query (`initialPageParam: ''`,
`getNextPageParam: page => page.next`), so a refetch after a decision
reloads the pages from the first, new keys included. The screen shows the
pages flattened and "Show more" while one follows; the home link counts
the first page, "Approvals (50+ waiting)" when more follow.

- [ ] **Step 1: Write the failing tests**

`TestAC72TheApprovalsQueueComesAPageAtATime` routes seven pending
releases and the approver's own to the approver, then pages by three. A
listing decided between pages is not repeated, and one added past the
cursor is not skipped. One added before the cursor is first on a fresh
first page, and an approver above sees only what `Route` sends them.
`TestAC72TheApprovalsQueueIsPagedOverTheAPI` pages over the API and
refuses a cursor or limit the API did not offer. The web tests show the
second page on "Show more", fetched with the cursor, and the home link's
"+" in English and Thai.

`src/server/internal/httpapi/approvals_pages_test.go` (new):

````go
package httpapi

import (
	"net/http"
	"net/url"
	"testing"
)

// AC-72 over the API: GET /approvals answers ?limit= listings at most,
// with next, the cursor ?after= takes to read the rest; the last page has
// none. A cursor or limit the API did not offer is 400 bad_request.
func TestAC72TheApprovalsQueueIsPagedOverTheAPI(t *testing.T) {
	tr := setUpTrading(t)
	first, _ := tr.listed(t, tr.annC, tr.annShift.ID, tr.deeC)
	second, _ := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	page := func(query string) approvalsBody {
		t.Helper()
		return decodeBody[approvalsBody](t, tr.approver.mustDo(http.MethodGet, "/api/v1/approvals?"+query, nil, http.StatusOK))
	}
	one := page("limit=1")
	t.Run("AC-72/a page holds at most the limit, soonest first, with a cursor to the next", func(t *testing.T) {
		if len(one.Approvals) != 1 || one.Approvals[0].Listing.ID != first.ID || one.Next == "" {
			t.Fatalf("page = %+v, next %q; want Ann's listing and a cursor", one.Approvals, one.Next)
		}
	})
	t.Run("AC-72/the cursor reads the next page, the last, which has none", func(t *testing.T) {
		two := page("limit=1&after=" + url.QueryEscape(one.Next))
		if len(two.Approvals) != 1 || two.Approvals[0].Listing.ID != second.ID || two.Next != "" {
			t.Errorf("next page = %+v, next %q; want Cat's listing and no cursor", two.Approvals, two.Next)
		}
		if all := page(""); len(all.Approvals) != 2 || all.Next != "" {
			t.Errorf("default page = %d listings, next %q; want both and no cursor", len(all.Approvals), all.Next)
		}
	})
	t.Run("AC-72/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor("2026-11-10T00:00:00Z"), "after=" + pageCursor("yesterday", first.ID),
			"after=" + pageCursor("2026-11-10T00:00:00Z", "nope"), "limit=0", "limit=101", "limit=ten"} {
			expectError(t, tr.approver.do(http.MethodGet, "/api/v1/approvals?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
}
````

`src/server/internal/trade/queue_test.go` (new):

````go
package trade_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// queuePage returns approver's queue page of limit after key after.
func (f fixture) queuePage(t *testing.T, approver people.Person, after *trade.QueueKey, limit int) ([]trade.Queued, bool) {
	t.Helper()
	var page []trade.Queued
	var more bool
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		page, more, err = trade.QueuePage(ctx, tx, approver.ID, after, limit)
		return err
	})
	return page, more
}

// queueIDs returns the listing IDs of page, in its order.
func queueIDs(page []trade.Queued) []string {
	ids := make([]string, 0, len(page))
	for _, q := range page {
		ids = append(ids, q.Listing.ID)
	}
	return ids
}

// AC-72: an approver's queue comes a page at a time, soonest shift first,
// each page after the key of the last one's last listing; a listing
// decided between pages and one added after the key repeat or skip none.
func TestAC72TheApprovalsQueueComesAPageAtATime(t *testing.T) {
	f := newFixture(t)
	// Ann gives Cat a morning on each of days 2 to 8: seven pending
	// releases of Ward 5A, routed to Pat.
	var listings []string
	for day := 2; day <= 8; day++ {
		listings = append(listings, f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, day), f.cat.ID,
			trade.KindRelease, trade.Pending))
	}
	// Pat gives Cat his own night on day 4, which goes to Sam, at Surgery.
	pats := f.tradeRaw(t, f.shift(t, f.ward, f.pat, f.night, 4), f.cat.ID, trade.KindRelease, trade.Pending)
	first, more := f.queuePage(t, f.pat, nil, 3)
	t.Run("AC-72/the first page is the three soonest, with a cursor to the next", func(t *testing.T) {
		if !more || !slices.Equal(queueIDs(first), listings[:3]) {
			t.Fatalf("first page = %v, more %v; want %v and more", queueIDs(first), more, listings[:3])
		}
		q := first[0]
		if q.Shift.HolderName != "Ann" || q.Picked == nil || q.Picked.Name != "Cat" || q.Requests != 1 {
			t.Errorf("first = shift held by %q, picked %+v, %d requests; want Ann's, Cat, 1", q.Shift.HolderName, q.Picked, q.Requests)
		}
	})
	// Between pages, Pat rejects the first listing, which was shown, and
	// the fifth, which was not yet; Ann gives Cat day 9, after the page,
	// and day 1, before it.
	for _, l := range []string{listings[0], listings[4]} {
		if _, err := f.reject(t, f.pat, l, f.listing(t, l).PickedRequestID, "short-staffed"); err != nil {
			t.Fatal(err)
		}
	}
	later := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 9), f.cat.ID, trade.KindRelease, trade.Pending)
	earlier := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 1), f.cat.ID, trade.KindRelease, trade.Pending)
	key := first[len(first)-1].Key()
	second, more := f.queuePage(t, f.pat, &key, 3)
	key = second[len(second)-1].Key()
	third, last := f.queuePage(t, f.pat, &key, 3)
	t.Run("AC-72/the next pages hold the rest once each: none repeated, none skipped", func(t *testing.T) {
		got := append(queueIDs(second), queueIDs(third)...)
		want := []string{listings[3], listings[5], listings[6], later}
		if !more || last || !slices.Equal(got, want) {
			t.Errorf("next pages = %v (more %v, then %v), want %v, then no more", got, more, last, want)
		}
	})
	t.Run("AC-72/a listing added before the cursor is first on a fresh first page", func(t *testing.T) {
		fresh, _ := f.queuePage(t, f.pat, nil, 3)
		if ids := queueIDs(fresh); len(ids) == 0 || ids[0] != earlier {
			t.Errorf("fresh first page = %v, want %s first", ids, earlier)
		}
	})
	t.Run("AC-72/an approver above sees only what is routed to them, past what is not", func(t *testing.T) {
		if page, more := f.queuePage(t, f.sam, nil, 1); !slices.Equal(queueIDs(page), []string{pats}) || more {
			t.Errorf("Sam's queue = %v, more %v; want Pat's release only", queueIDs(page), more)
		}
	})
}
````

`src/web/src/features/approvals/Approvals.test.tsx`:

````diff
diff --git a/src/web/src/features/approvals/Approvals.test.tsx b/src/web/src/features/approvals/Approvals.test.tsx
index b2cc7ad..49d7367 100644
--- a/src/web/src/features/approvals/Approvals.test.tsx
+++ b/src/web/src/features/approvals/Approvals.test.tsx
@@ -177,6 +177,54 @@ describe('AC-33 the approvals queue', () => {
   });
 });
 
+describe('AC-72 a paged approvals queue', () => {
+  beforeEach(() => {
+    setLanguage('en');
+  });
+
+  const vacancy: Approval = {
+    listing: { ...listing, id: '00000000-0000-4000-8000-000000000072', kind: 'vacancy' },
+    shift: vein('00000000-0000-4000-8000-000000000063', morning, 5, null),
+    requests: 2,
+  };
+
+  // paged serves the queue in two pages: Ann's release, with a cursor, then
+  // the vacancy, the last.
+  function paged() {
+    return as(['trade.approve'], {
+      'GET /api/v1/approvals': (r) =>
+        new URL(r.url).searchParams.get('after') === 'cursor-1'
+          ? json({ timeZone: 'Asia/Bangkok', approvals: [vacancy] })
+          : json({
+              timeZone: 'Asia/Bangkok',
+              approvals: [{ listing: pending, shift: annMorning, picked: cat, requests: 1 }],
+              next: 'cursor-1',
+            }),
+    });
+  }
+
+  it('AC-72 shows the first page, and the next below it on demand, after the cursor it gave', async () => {
+    const seen = paged();
+    renderAt(<ApprovalsScreen />, '/approvals');
+    await screen.findByText(`Ward 5 · ${ann.name} → Cat`);
+    expect(screen.queryByText('Ward 5 · Vacancy · 2 requests')).not.toBeInTheDocument();
+    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
+    expect(await screen.findByText('Ward 5 · Vacancy · 2 requests')).toBeInTheDocument();
+    expect(screen.getByText(`Ward 5 · ${ann.name} → Cat`)).toBeInTheDocument();
+    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
+    expect(seen.filter((r) => r.path === '/api/v1/approvals')).toHaveLength(2);
+  });
+
+  it('AC-72 offers no more when the first page is the last', async () => {
+    as(['trade.approve'], {
+      'GET /api/v1/approvals': () => json({ timeZone: 'Asia/Bangkok', approvals: [vacancy] }),
+    });
+    renderAt(<ApprovalsScreen />, '/approvals');
+    await screen.findByText('Ward 5 · Vacancy · 2 requests');
+    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
+  });
+});
+
 describe('AC-36 to AC-39 and AC-55 a decision', () => {
   beforeEach(() => {
     setLanguage('en');
````

`src/web/src/features/home/ApprovalsLink.test.tsx` (new):

````tsx
import { screen } from '@testing-library/react';
import { setLanguage } from '@/lib/i18n';
import { ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { cat, listing } from '@/test/trades';
import { annMorning } from '@/test/veins';
import { ApprovalsLink } from './ApprovalsLink';

// queue serves an approver a first page of one pending release, with a
// cursor to more when more is true.
function queue(more: boolean) {
  serve({
    'GET /api/v1/session': () =>
      json(session({ grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] })),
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
        ...(more ? { next: 'cursor-1' } : {}),
      }),
  });
}

describe('AC-72 the home link to a paged approvals queue', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-72 counts the first page, with a plus when more pages follow', async () => {
    queue(true);
    renderAt(<ApprovalsLink />);
    expect(await screen.findByRole('link', { name: 'Approvals (1+ waiting)' })).toHaveAttribute(
      'href',
      '/approvals',
    );
  });

  it('AC-72 counts a queue of one page as it is', async () => {
    queue(false);
    renderAt(<ApprovalsLink />);
    expect(await screen.findByRole('link', { name: 'Approvals (1 waiting)' })).toBeInTheDocument();
  });

  it('AC-72 says so in Thai', async () => {
    setLanguage('th');
    queue(true);
    renderAt(<ApprovalsLink />);
    expect(
      await screen.findByRole('link', { name: 'รายการรออนุมัติ (1+ รายการ)' }),
    ).toBeInTheDocument();
  });
});
````

- [ ] **Step 2: Run them and see them fail**

Run: `go vet ./internal/trade/ ./internal/httpapi/`, then, in `src/web`,
`pnpm exec vitest run src/features/approvals/Approvals.test.tsx src/features/home/ApprovalsLink.test.tsx`

Expected (shortened):

```
internal/httpapi/approvals_pages_test.go:22:80: one.Next undefined (type approvalsBody has no field or method Next)
internal/httpapi/approvals_pages_test.go:36:55: undefined: pageCursor
 FAIL  src/features/approvals/Approvals.test.tsx > AC-72 a paged approvals queue > AC-72 shows the first page, and the next below it on demand, after the cursor it gave
 FAIL  src/features/home/ApprovalsLink.test.tsx > AC-72 the home link to a paged approvals queue > AC-72 counts the first page, with a plus when more pages follow
 FAIL  src/features/home/ApprovalsLink.test.tsx > AC-72 the home link to a paged approvals queue > AC-72 says so in Thai
      Tests  3 failed | 43 passed (46)
```

- [ ] **Step 3: Page the queue, the API and the screen**

Then run `pnpm gen:api` in `src/web` to regenerate `src/lib/api/schema.ts`.

`src/server/README.md`:

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 4ae3907..8d42cd6 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -616,3 +616,10 @@ hold it to.
    and holds none, and opens its own transaction with `db.InOrg` for what
    it writes, as the LINE callback does. A request body is read before the
    transaction starts, for the same reason.
+8. A list that grows with the organisation, such as the approvals queue,
+   People or the role assignments, is paged (AC-72, AC-73): it reads
+   `?limit=` (`pageLimit`, 50, at most `maxPageLimit`, 100) and `?after=`
+   with `call.pageOf`, and answers `next`, made by `pageCursor` from the
+   last item's sort key, while more follow. A page starts after a key,
+   never at an offset, and reads only what the caller may see in SQL
+   (`call.unitsAllowing`), so it costs the same however long the list.
````

`src/server/internal/httpapi/decisions.go`:

````diff
diff --git a/src/server/internal/httpapi/decisions.go b/src/server/internal/httpapi/decisions.go
index 19a797e..a534f17 100644
--- a/src/server/internal/httpapi/decisions.go
+++ b/src/server/internal/httpapi/decisions.go
@@ -27,10 +27,13 @@ type approvalBody struct {
 	Requests int         `json:"requests"`
 }
 
-// approvalsBody is the caller's approvals queue, soonest shift first.
+// approvalsBody is a page of the caller's approvals queue, soonest shift
+// first (AC-72): Next, when more follow, is the cursor ?after= takes to
+// read them.
 type approvalsBody struct {
 	TimeZone  string         `json:"timeZone"`
 	Approvals []approvalBody `json:"approvals"`
+	Next      string         `json:"next,omitempty"`
 }
 
 // listShift returns shift s as the listing views show it, with its
@@ -51,49 +54,47 @@ func (c *call) listShift(s roster.Shift, loc *time.Location) (veinBody, error) {
 	return list[0], nil
 }
 
-// listApprovals answers the listings routed to the caller for a decision
-// (AC-18, AC-33, AC-34). It needs trade.approve at some unit.
+// listApprovals answers a page of the listings routed to the caller for a
+// decision (AC-18, AC-33, AC-34, AC-72): ?limit= of them, 50 by default,
+// after ?after=, the cursor the page before gave. It needs trade.approve
+// at some unit.
 func listApprovals(c *call) (int, any, error) {
 	if err := c.authorizeAnywhere(); err != nil {
 		return 0, nil, err
 	}
+	limit, key, err := c.pageOf(2)
+	if err != nil {
+		return 0, nil, err
+	}
+	var after *trade.QueueKey
+	if key != nil {
+		at, err := time.Parse(time.RFC3339Nano, key[0])
+		if err != nil || db.CheckID(key[1]) != nil {
+			return 0, nil, errBadRequest
+		}
+		after = &trade.QueueKey{StartsAt: at, ListingID: key[1]}
+	}
 	loc, err := c.location()
 	if err != nil {
 		return 0, nil, err
 	}
-	queue, err := trade.Queue(c.ctx, c.tx, c.principal.PersonID)
+	page, more, err := trade.QueuePage(c.ctx, c.tx, c.principal.PersonID, after, limit)
 	if err != nil {
 		return 0, nil, err
 	}
-	b := approvalsBody{TimeZone: loc.String(), Approvals: []approvalBody{}}
-	for _, l := range queue {
-		s, err := roster.GetShift(c.ctx, c.tx, l.ShiftID)
-		if err != nil {
-			return 0, nil, err
-		}
-		vb, err := c.listShift(s, loc)
-		if err != nil {
-			return 0, nil, err
-		}
-		a := approvalBody{Listing: listingOf(l, loc), Shift: vb}
-		requests, err := trade.Requests(c.ctx, c.tx, l.ID)
-		if err != nil {
-			return 0, nil, err
-		}
-		for _, r := range requests {
-			if r.State.Live() {
-				a.Requests++
-			}
-			if strings.EqualFold(r.ID, l.PickedRequestID) {
-				p, err := people.Get(c.ctx, c.tx, r.RequesterID)
-				if err != nil {
-					return 0, nil, err
-				}
-				a.Picked = &holderBody{ID: p.ID, Name: p.Name}
-			}
+	b := approvalsBody{TimeZone: loc.String(), Approvals: make([]approvalBody, 0, len(page))}
+	for _, q := range page {
+		a := approvalBody{Listing: listingOf(q.Listing, loc), Shift: withListing(veinOf(q.Shift, loc), q.Listing),
+			Requests: q.Requests}
+		if q.Picked != nil {
+			a.Picked = &holderBody{ID: q.Picked.ID, Name: q.Picked.Name}
 		}
 		b.Approvals = append(b.Approvals, a)
 	}
+	if more {
+		last := page[len(page)-1].Key()
+		b.Next = pageCursor(last.StartsAt.UTC().Format(time.RFC3339Nano), last.ListingID)
+	}
 	return http.StatusOK, b, nil
 }
 
````

`src/server/internal/httpapi/openapi.json`:

````diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 04c7a73..b56ac4e 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -865,9 +865,14 @@
         "operationId": "listApprovals",
         "x-vein-access": "permitted",
         "x-vein-permission": "trade.approve",
-        "summary": "The caller's approvals queue (AC-18, AC-33, AC-34), as an approval routes each decision: each pending release whose routing, leaving out its holder and its picked requester, reaches the caller, and each open vacancy with an active request whose routing, leaving out that request's requester, does; only listings of published rosters, soonest shift first, with how many live requests each has. Routing goes to the approvers at the nearest level from the shift's unit up that has one left, else to the Org Admins covering it, so an approver above that level, or an Org Admin while any level has one, has an empty queue. Needs trade.approve at some unit (403 forbidden). Times are in the organisation's time zone (AC-57).",
+        "summary": "The caller's approvals queue (AC-18, AC-33, AC-34), as an approval routes each decision: each pending release whose routing, leaving out its holder and its picked requester, reaches the caller, and each open vacancy with an active request whose routing, leaving out that request's requester, does; only listings of published rosters, soonest shift first, with how many live requests each has. Routing goes to the approvers at the nearest level from the shift's unit up that has one left, else to the Org Admins covering it, so an approver above that level, or an Org Admin while any level has one, has an empty queue. A page at a time (AC-72): ?limit= listings, 1 to 100, 50 by default, after ?after=, the next cursor of the page before; a listing decided between pages, or added after the cursor, repeats or skips none. A limit or cursor the API did not give answers 400 bad_request. Needs trade.approve at some unit (403 forbidden). Times are in the organisation's time zone (AC-57).",
+        "parameters": [
+          { "$ref": "#/components/parameters/PageLimit" },
+          { "$ref": "#/components/parameters/PageAfter" }
+        ],
         "responses": {
-          "200": { "description": "The queue", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Approvals" } } } },
+          "200": { "description": "A page of the queue", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Approvals" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
           "401": { "$ref": "#/components/responses/Error" },
           "403": { "$ref": "#/components/responses/Error" }
         }
@@ -1161,6 +1166,20 @@
     }
   },
   "components": {
+    "parameters": {
+      "PageLimit": {
+        "name": "limit",
+        "in": "query",
+        "description": "How many items the page holds at most (AC-72, AC-73).",
+        "schema": { "type": "integer", "minimum": 1, "maximum": 100, "default": 50 }
+      },
+      "PageAfter": {
+        "name": "after",
+        "in": "query",
+        "description": "The next cursor of the page before; absent for the first page. Opaque: only a cursor the API gave is taken.",
+        "schema": { "type": "string" }
+      }
+    },
     "responses": {
       "Error": { "description": "A refusal", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Error" } } } },
       "Session": { "description": "The signed-in person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Session" } } } }
@@ -1865,7 +1884,8 @@
         "required": ["timeZone", "approvals"],
         "properties": {
           "timeZone": { "type": "string" },
-          "approvals": { "type": "array", "items": { "$ref": "#/components/schemas/Approval" } }
+          "approvals": { "type": "array", "items": { "$ref": "#/components/schemas/Approval" } },
+          "next": { "type": "string", "description": "More follow: ?after= this cursor reads them. Absent on the last page." }
         }
       },
       "Decision": {
````

`src/server/internal/httpapi/pages.go` (new):

````go
package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
)

// pageLimit is how many items a page of a paged list holds unless ?limit=
// asks for fewer or more, up to maxPageLimit (AC-72, AC-73).
const (
	pageLimit    = 50
	maxPageLimit = 100
)

// pageOf reads a paged list's ?limit=, pageLimit when absent, and ?after=,
// a cursor that pageCursor made with n parts, returning its parts, or nil
// when absent for the first page. A limit outside 1 to maxPageLimit, or
// any other cursor, is errBadRequest: a cursor is opaque to the client.
func (c *call) pageOf(n int) (int, []string, error) {
	q := c.r.URL.Query()
	limit := pageLimit
	if s := q.Get("limit"); s != "" {
		var err error
		if limit, err = strconv.Atoi(s); err != nil || limit < 1 || limit > maxPageLimit {
			return 0, nil, errBadRequest
		}
	}
	s := q.Get("after")
	if s == "" {
		return limit, nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, nil, errBadRequest
	}
	var key []string
	if err := json.Unmarshal(raw, &key); err != nil || len(key) != n {
		return 0, nil, errBadRequest
	}
	return limit, key, nil
}

// pageCursor returns key, where the last item of a page sorts, as the
// cursor ?after= takes to read the page after it: the values themselves,
// so the next page starts where this one ended, whatever happens to that
// item in between.
func pageCursor(key ...string) string {
	raw, err := json.Marshal(key)
	if err != nil {
		panic(err) // a []string always marshals
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}
````

`src/server/internal/trade/queue.go`:

````diff
diff --git a/src/server/internal/trade/queue.go b/src/server/internal/trade/queue.go
index 5364ecc..eca1f6f 100644
--- a/src/server/internal/trade/queue.go
+++ b/src/server/internal/trade/queue.go
@@ -2,6 +2,7 @@ package trade
 
 import (
 	"context"
+	"errors"
 	"fmt"
 	"slices"
 	"strings"
@@ -11,83 +12,259 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 )
 
-// Queue returns the listings awaiting a decision that are routed to
-// approver approverID (AC-18's approvals queue, AC-33, AC-34), as Approve
-// routes each decision: a pending release whose routing, leaving out its
-// holder and its picked requester, reaches them; and an open vacancy with
-// an active request whose routing, leaving out that request's requester,
-// does. Only listings of published rosters are queued, as only those can
-// be decided. Soonest shift first. It reads without locking.
-func Queue(ctx context.Context, tx pgx.Tx, approverID string) ([]Listing, error) {
+// QueueKey is where a listing sorts in an approver's queue: by its shift's
+// start, then its ID (AC-72). A page of the queue starts after one.
+type QueueKey struct {
+	StartsAt  time.Time
+	ListingID string
+}
+
+// Queued is a listing of an approver's queue as the queue shows it (AC-18,
+// AC-72): its shift, with the holder's name; for a release, the picked
+// requester, when there is one; and how many live requests it has.
+type Queued struct {
+	Listing  Listing
+	Shift    roster.Listed
+	Picked   *people.Person
+	Requests int
+}
+
+// Key returns where q sorts in the queue.
+func (q Queued) Key() QueueKey { return QueueKey{StartsAt: q.Shift.StartsAt, ListingID: q.Listing.ID} }
+
+// maxQueueChunk bounds how many candidates QueuePage reads in one
+// statement.
+const maxQueueChunk = 800
+
+// QueuePage returns up to limit of the listings awaiting a decision that
+// are routed to approver approverID, after key after (nil for the first
+// page), soonest shift first, then by listing ID, and whether more follow
+// (AC-18's approvals queue, AC-33, AC-34, AC-72). A listing is routed as
+// Approve routes its decision: a pending release whose routing, leaving
+// out its holder and its picked requester, reaches the approver; and an
+// open vacancy with an active request whose routing, leaving out that
+// request's requester, does. Only listings of published rosters are
+// queued, as only those can be decided.
+//
+// It reads only the listings of units at or under one where the approver
+// holds trade.approve (approverUnits), in chunks that double from limit+1
+// until the page is full, so its reads grow with the page, not with the
+// organisation's queue. A page starts after a key, not at an offset: a
+// listing decided between pages moves no other, and one that joins the
+// queue after the key comes in a later page, so none is repeated or
+// skipped. It reads without locking. A limit below 1 returns nothing; an
+// approver or listing ID that is not a UUID returns an error wrapping
+// db.ErrNotFound.
+func QueuePage(ctx context.Context, tx pgx.Tx, approverID string, after *QueueKey, limit int) ([]Queued, bool, error) {
 	if err := db.CheckID(approverID); err != nil {
-		return nil, fmt.Errorf("queue: %w", err)
+		return nil, false, fmt.Errorf("queue: %w", err)
+	}
+	if after != nil {
+		if err := db.CheckID(after.ListingID); err != nil {
+			return nil, false, fmt.Errorf("queue: after: %w", err)
+		}
+	}
+	if limit < 1 {
+		return nil, false, nil
+	}
+	tree, err := org.LoadTree(ctx, tx)
+	if err != nil {
+		return nil, false, err
+	}
+	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
+	if err != nil {
+		return nil, false, err
+	}
+	units, err := approverUnits(tree, holders, approverID)
+	if err != nil || len(units) == 0 {
+		return nil, false, err
+	}
+	var routed []candidate
+	for chunk, at := limit+1, after; ; chunk = min(chunk*2, maxQueueChunk) {
+		read, err := candidatesAfter(ctx, tx, units, at, chunk)
+		if err != nil {
+			return nil, false, err
+		}
+		for _, d := range read {
+			ok, err := d.routedTo(tree, holders, approverID)
+			if err != nil {
+				return nil, false, err
+			}
+			if ok {
+				routed = append(routed, d)
+			}
+			if len(routed) > limit {
+				break
+			}
+		}
+		if len(routed) > limit || len(read) < chunk {
+			break
+		}
+		last := read[len(read)-1]
+		at = &QueueKey{StartsAt: last.startsAt, ListingID: last.l.ID}
+	}
+	more := len(routed) > limit
+	routed = routed[:min(len(routed), limit)]
+	out, err := queued(ctx, tx, routed)
+	return out, more, err
+}
+
+// approverUnits returns the units a decision may be routed from to
+// approverID (Route): those at or under a unit where they hold
+// trade.approve, as Org Admin or not. An assignment at a unit the tree
+// does not hold, such as one made after it was read, covers nothing.
+func approverUnits(tree *org.Tree, holders []rbac.Holder, approverID string) ([]string, error) {
+	var at []string
+	for _, h := range holders {
+		if strings.EqualFold(h.PersonID, approverID) {
+			at = append(at, strings.ToLower(h.UnitID))
+		}
+	}
+	var out []string
+	for _, u := range tree.Units() {
+		for _, a := range at {
+			in, err := tree.Contains(a, u.ID)
+			if errors.Is(err, org.ErrUnknownUnit) {
+				continue
+			}
+			if err != nil {
+				return nil, err
+			}
+			if in {
+				out = append(out, u.ID)
+				break
+			}
+		}
+	}
+	return out, nil
+}
+
+// candidate is a listing awaiting a decision, with what routing it needs.
+type candidate struct {
+	l              Listing
+	startsAt       time.Time
+	unitID, holder string
+	// takers is the picked requester of a release, or the requester of
+	// each active request of a vacancy.
+	takers []string
+}
+
+// routedTo reports whether d's decision is routed to approverID.
+func (d candidate) routedTo(tree *org.Tree, holders []rbac.Holder, approverID string) (bool, error) {
+	takers := d.takers
+	if len(takers) == 0 {
+		takers = []string{""} // a pending release whose pick is gone: routed as no one's
+	}
+	for _, taker := range takers {
+		to, err := Route(tree, holders, d.unitID, d.holder, taker)
+		if err != nil {
+			return false, err
+		}
+		if slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, approverID) }) {
+			return true, nil
+		}
+	}
+	return false, nil
+}
+
+// candidatesAfter returns up to limit listings awaiting a decision of
+// shifts of units, in published rosters, after key after (nil for the
+// first), in the queue's order. It finds the shifts through the listings
+// awaiting a decision (listings_active), whose shifts it then reads by ID,
+// so it grows with the organisation's active listings, not with the shifts
+// or listings kept; a shift has one active listing at most
+// (listings_one_active), so l is the one found.
+func candidatesAfter(ctx context.Context, tx pgx.Tx, units []string, after *QueueKey, limit int) ([]candidate, error) {
+	var at *time.Time
+	var id *string
+	if after != nil {
+		at, id = &after.StartsAt, &after.ListingID
 	}
-	// takers is the picked requester of a release, or the requester of each
-	// active request of a vacancy.
 	rows, err := tx.Query(ctx, `
 		SELECT l.id::text, l.shift_id::text, l.kind, l.listed_by::text, coalesce(l.on_top, 0), coalesce(l.reason, ''), l.state,
 		       coalesce(l.picked_request_id::text, ''), l.created_at, l.closed_at,
-		       s.unit_id::text, coalesce(s.holder_id::text, ''),
+		       s.starts_at, s.unit_id::text, coalesce(s.holder_id::text, ''),
 		       CASE WHEN l.kind = 'vacancy' THEN ARRAY(
 		           SELECT q.requester_id::text FROM trade_requests q
 		           WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active' ORDER BY q.created_at, q.id)
 		       ELSE ARRAY(
 		           SELECT r.requester_id::text FROM trade_requests r WHERE r.org_id = l.org_id AND r.id = l.picked_request_id)
 		       END
-		FROM listings l
-		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
+		FROM shifts s
+		JOIN listings l ON l.org_id = s.org_id AND l.shift_id = s.id AND l.state IN ('open', 'pending')
 		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
-		WHERE l.state = 'pending'
-		   OR (l.kind = 'vacancy' AND l.state = 'open' AND EXISTS (
-		       SELECT 1 FROM trade_requests q WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active'))
-		ORDER BY s.starts_at, l.id`)
+		WHERE s.id = ANY (ARRAY(
+		          SELECT d.shift_id FROM listings d
+		          WHERE d.state = 'pending' OR (d.state = 'open' AND d.kind = 'vacancy' AND EXISTS (
+		              SELECT 1 FROM trade_requests q WHERE q.org_id = d.org_id AND q.listing_id = d.id AND q.state = 'active'))))
+		  AND s.unit_id = ANY ($1::uuid[])
+		  AND ($2::timestamptz IS NULL OR (s.starts_at, l.id) > ($2::timestamptz, $3::uuid))
+		ORDER BY s.starts_at, l.id
+		LIMIT $4`, units, at, id, limit)
 	if err != nil {
 		return nil, fmt.Errorf("queue: %w", err)
 	}
-	type due struct {
-		l              Listing
-		unitID, holder string
-		takers         []string
-	}
-	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
-		var d due
+	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
+		var d candidate
 		var closed *time.Time // an active listing has none
-		err := row.Scan(&d.l.ID, &d.l.ShiftID, &d.l.Kind, &d.l.ListedBy, &d.l.OnTop, &d.l.Reason, &d.l.State, &d.l.PickedRequestID,
-			&d.l.CreatedAt, &closed, &d.unitID, &d.holder, &d.takers)
+		err := row.Scan(&d.l.ID, &d.l.ShiftID, &d.l.Kind, &d.l.ListedBy, &d.l.OnTop, &d.l.Reason, &d.l.State,
+			&d.l.PickedRequestID, &d.l.CreatedAt, &closed, &d.startsAt, &d.unitID, &d.holder, &d.takers)
 		return d, err
 	})
 	if err != nil {
 		return nil, fmt.Errorf("queue: %w", err)
 	}
-	if len(all) == 0 {
+	return list, nil
+}
+
+// queued returns routed as the queue shows them, reading their shifts,
+// live requests and picked requesters at once: three statements for any
+// page.
+func queued(ctx context.Context, tx pgx.Tx, routed []candidate) ([]Queued, error) {
+	if len(routed) == 0 {
 		return nil, nil
 	}
-	tree, err := org.LoadTree(ctx, tx)
+	var shiftIDs, listingIDs, pickedIDs []string
+	for _, d := range routed {
+		shiftIDs, listingIDs = append(shiftIDs, d.l.ShiftID), append(listingIDs, d.l.ID)
+		if d.l.Kind == KindRelease && len(d.takers) > 0 {
+			pickedIDs = append(pickedIDs, d.takers[0])
+		}
+	}
+	listed, err := roster.ListedIn(ctx, tx, shiftIDs)
 	if err != nil {
 		return nil, err
 	}
-	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
+	shifts := make(map[string]roster.Listed, len(listed))
+	for _, s := range listed {
+		shifts[strings.ToLower(s.ID)] = s
+	}
+	live, err := liveCounts(ctx, tx, listingIDs)
 	if err != nil {
 		return nil, err
 	}
-	var out []Listing
-	for _, d := range all {
-		if len(d.takers) == 0 {
-			d.takers = []string{""} // a pending release whose pick is gone: routed as no one's
-		}
-		for _, taker := range d.takers {
-			to, err := Route(tree, holders, d.unitID, d.holder, taker)
-			if err != nil {
-				return nil, err
-			}
-			if slices.ContainsFunc(to, func(id string) bool { return strings.EqualFold(id, approverID) }) {
-				out = append(out, d.l)
-				break
+	picked, err := people.ByIDs(ctx, tx, pickedIDs)
+	if err != nil {
+		return nil, err
+	}
+	persons := make(map[string]people.Person, len(picked))
+	for _, p := range picked {
+		persons[strings.ToLower(p.ID)] = p
+	}
+	out := make([]Queued, 0, len(routed))
+	for _, d := range routed {
+		q := Queued{Listing: d.l, Shift: shifts[strings.ToLower(d.l.ShiftID)], Requests: live[strings.ToLower(d.l.ID)]}
+		if d.l.Kind == KindRelease && len(d.takers) > 0 {
+			if p, ok := persons[strings.ToLower(d.takers[0])]; ok {
+				q.Picked = &p
 			}
 		}
+		out = append(out, q)
 	}
 	return out, nil
 }
````

`src/web/src/features/approvals/ApprovalsScreen.tsx`:

````diff
diff --git a/src/web/src/features/approvals/ApprovalsScreen.tsx b/src/web/src/features/approvals/ApprovalsScreen.tsx
index 8239bc7..8b5a06e 100644
--- a/src/web/src/features/approvals/ApprovalsScreen.tsx
+++ b/src/web/src/features/approvals/ApprovalsScreen.tsx
@@ -10,7 +10,7 @@ import { useApprovals } from '@/lib/api/trades';
 import { ErrorMessage } from '@/components/ui/ErrorMessage';
 import { ShiftBadge } from '@/components/ui/ShiftBadge';
 import { ShiftTimes } from '@/components/ui/ShiftTimes';
-import { buttonClass } from '@/components/ui/Button';
+import { Button, buttonClass } from '@/components/ui/Button';
 import { Card } from '@/components/ui/Card';
 import { Chevron } from '@/components/ui/MenuLink';
 import { Screen } from '@/components/ui/Screen';
@@ -50,18 +50,19 @@ export function ApprovalsScreen() {
 }
 
 // Queue is the approver's queue, which only an approver asks for: one card
-// of rows, each a whole tappable link to its decision.
+// of rows, each a whole tappable link to its decision, a page at a time,
+// with a button that adds the next page below while one follows (AC-72).
 function Queue() {
   const { t, i18n } = useTranslation();
   const queue = useApprovals();
   const units = useUnits();
   const types = useShiftTypes();
-  const zone = queue.data?.timeZone ?? '';
+  const zone = queue.data?.pages[0]?.timeZone ?? '';
   const error = queue.error ?? units.error ?? types.error;
   // The rows wait for the units and shift types that name them; an empty
   // queue needs neither.
   const named = units.data && types.data ? { units: units.data, types: types.data } : null;
-  const approvals = queue.data?.approvals ?? [];
+  const approvals = queue.data?.pages.flatMap((p) => p.approvals) ?? [];
   const loading = queue.isPending || (!error && !named && approvals.length > 0);
   return (
     <>
@@ -71,7 +72,7 @@ function Queue() {
           {t('app.loading')}
         </p>
       )}
-      {queue.data?.approvals.length === 0 && (
+      {queue.data && approvals.length === 0 && (
         <p className="text-muted-foreground">{t('approvals.none')}</p>
       )}
       {named && approvals.length > 0 && (
@@ -108,6 +109,18 @@ function Queue() {
           </ul>
         </Card>
       )}
+      {named && queue.hasNextPage && (
+        <Button
+          variant="outline"
+          className="self-start"
+          disabled={queue.isFetchingNextPage}
+          onClick={() => {
+            void queue.fetchNextPage();
+          }}
+        >
+          {t('approvals.more')}
+        </Button>
+      )}
     </>
   );
 }
````

`src/web/src/features/home/ApprovalsLink.tsx`:

````diff
diff --git a/src/web/src/features/home/ApprovalsLink.tsx b/src/web/src/features/home/ApprovalsLink.tsx
index af4927e..a8a216c 100644
--- a/src/web/src/features/home/ApprovalsLink.tsx
+++ b/src/web/src/features/home/ApprovalsLink.tsx
@@ -8,8 +8,9 @@ import { approvalsPath } from '@/lib/routes';
 import { MenuLink } from '@/components/ui/MenuLink';
 
 // ApprovalsLink leads an approver to their approvals queue, with how many
-// wait once the queue is in (AC-18, AC-33), or a note beside it that the
-// count could not be loaded. It waits for the session to say whether the
+// wait once the queue's first page is in (AC-18, AC-33), counted with a
+// plus when more pages follow (AC-72), or a note beside it that the count
+// could not be loaded. It waits for the session to say whether the
 // person approves; a person who approves nothing sees nothing, and asks the
 // API nothing.
 export function ApprovalsLink() {
@@ -17,14 +18,17 @@ export function ApprovalsLink() {
   const session = useSession();
   const approver = holds(session.data, 'trade.approve');
   const approvals = useApprovals(approver);
+  const first = approvals.data?.pages[0];
   if (!approver) {
     return null;
   }
   return (
     <div className="flex flex-col gap-1">
       <MenuLink href={approvalsPath}>
-        {approvals.data
-          ? t('home.approvals', { count: approvals.data.approvals.length })
+        {first
+          ? t(approvals.hasNextPage ? 'home.approvalsMore' : 'home.approvals', {
+              count: first.approvals.length,
+            })
           : t('home.approvalsHeading')}
       </MenuLink>
       {approvals.isError && (
````

`src/web/src/lib/api/trades.ts`:

````diff
diff --git a/src/web/src/lib/api/trades.ts b/src/web/src/lib/api/trades.ts
index bcf99a6..04e8729 100644
--- a/src/web/src/lib/api/trades.ts
+++ b/src/web/src/lib/api/trades.ts
@@ -1,16 +1,26 @@
-import { type QueryKey, useQuery } from '@tanstack/react-query';
+import { type QueryKey, useInfiniteQuery, useQuery } from '@tanstack/react-query';
 import { isDate } from '@/lib/i18n/format';
 import { api, ApiError, unwrap } from './client';
 import type { OpenShift, Report } from './types';
 import { noticeKeys, tradeKeys, tradeStaleMs, veinKeys } from './keys';
 import { useChange } from './mutations';
 
-// useApprovals is the approver's queue (AC-18, AC-33); enabled waits for
-// the session to say they approve.
+// useApprovals is the approver's queue, a page at a time (AC-18, AC-33,
+// AC-72): fetchNextPage reads the page after the last with the cursor it
+// gave, and hasNextPage says whether one follows. A reload reads the pages
+// again from the first, each after the one before. enabled waits for the
+// session to say they approve.
 export function useApprovals(enabled = true) {
-  return useQuery({
+  return useInfiniteQuery({
     queryKey: tradeKeys.approvals,
-    queryFn: async () => unwrap(await api.GET('/approvals')),
+    queryFn: async ({ pageParam }) =>
+      unwrap(
+        await api.GET('/approvals', {
+          params: { query: pageParam === '' ? {} : { after: pageParam } },
+        }),
+      ),
+    initialPageParam: '',
+    getNextPageParam: (page) => page.next,
     enabled,
     staleTime: tradeStaleMs,
   });
````

`src/web/src/lib/i18n/en.json`:

````diff
diff --git a/src/web/src/lib/i18n/en.json b/src/web/src/lib/i18n/en.json
index 4442580..686187f 100644
--- a/src/web/src/lib/i18n/en.json
+++ b/src/web/src/lib/i18n/en.json
@@ -42,6 +42,7 @@
     "approvalsUnknown": "The number of trades waiting could not be loaded.",
     "approvals_one": "Approvals (1 waiting)",
     "approvals_other": "Approvals ({{count}} waiting)",
+    "approvalsMore": "Approvals ({{count}}+ waiting)",
     "places": "Menu",
     "account": "My account",
     "audit": "Audit log"
@@ -918,7 +919,8 @@
     "release": "{{unit}} · {{holder}} → {{taker}}",
     "vacancy_one": "{{unit}} · Vacancy · 1 request",
     "vacancy_other": "{{unit}} · Vacancy · {{count}} requests",
-    "postVacancy": "Post a vacancy"
+    "postVacancy": "Post a vacancy",
+    "more": "Show more"
   },
   "decision": {
     "back": "Back to approvals",
````

`src/web/src/lib/i18n/th.json`:

````diff
diff --git a/src/web/src/lib/i18n/th.json b/src/web/src/lib/i18n/th.json
index e72c967..0e8e0fe 100644
--- a/src/web/src/lib/i18n/th.json
+++ b/src/web/src/lib/i18n/th.json
@@ -40,6 +40,7 @@
     "approvalsHeading": "รายการรออนุมัติ",
     "approvalsUnknown": "โหลดจำนวนรายการที่รออนุมัติไม่ได้",
     "approvals_other": "รายการรออนุมัติ ({{count}} รายการ)",
+    "approvalsMore": "รายการรออนุมัติ ({{count}}+ รายการ)",
     "places": "เมนู",
     "account": "บัญชีของฉัน",
     "audit": "บันทึกการตรวจสอบ"
@@ -907,7 +908,8 @@
     "none": "ไม่มีรายการรอคุณ",
     "release": "{{unit}} · {{holder}} → {{taker}}",
     "vacancy_other": "{{unit}} · เวรว่าง · {{count}} คำขอ",
-    "postVacancy": "ประกาศเวรว่าง"
+    "postVacancy": "ประกาศเวรว่าง",
+    "more": "แสดงเพิ่ม"
   },
   "decision": {
     "back": "กลับรายการรออนุมัติ",
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/trade/ ./internal/httpapi/`; in
`src/web`: `pnpm format:check`, `pnpm lint`, `pnpm typecheck`,
`pnpm check:api`, `pnpm test`.

Expected: `ok` for both packages (`TestRoutesMatchTheContract`
included); every web check passes.

- [ ] **Step 5: Commit**

```bash
git add src/server src/web/src
git commit -m "VEIN-NNN feat(approvals): page the approvals queue"
```

---

## Task 5: Page and search the People list

**Delivers:** AC-73 in part: People paged and searched on the server. The
role assignments are deferred to Task 6. **Files:**
`src/server/internal/people/manage.go`, `httpapi/people.go`,
`httpapi/pages.go`, `httpapi/openapi.json`; the tests that read
`GET /people` (`httpapi/{manage_people,pdpa_qa_acceptance,vein033_acceptance}_test.go`,
nine `cmd/vein-api` journeys); web `lib/api/reference.ts`,
`features/people/PeopleScreen.tsx`, `features/roles/RolesScreen.tsx`,
`lib/useDebounced.ts` (new), `lib/i18n/{en,th}.json`,
`lib/api/schema.ts` (generated), the People and Roles tests and
`e2e/phone.spec.ts`; new tests `people/page_test.go`,
`httpapi/people_pages_test.go`.

`people.Page(ctx, tx, PageQuery{HomeUnits, Search, After *Key, Limit})`
reads `limit+1` people at home in the units given, by `(staff_id, id)`,
after the key, matching the search. `listPeople` passes the units where
the caller has `people.manage` (`unitsAllowing`, new in `pages.go`) and
answers `{"people": [...], "next"}`. The web's `usePeople(search)` is an
infinite query keyed by the search, keeping the last results while a new
search loads. People has a search form and "Show more". Roles' person
picker for giving a role becomes a find box over `usePeople`, debounced by
300 ms, since a hospital's people no longer fit a select.

- [ ] **Step 1: Write the failing tests**

`TestAC73PeopleComeAPageAtATimeAndAreSearched` pages Ward 5A's people by
two and searches by name or staff ID, in Thai too, with `%` literal;
`TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI` does it over the
API, within the units the caller manages, and refuses a cursor or limit
the API did not offer. The existing tests read the new shape. The web
tests search on the server, show the next page on demand, and find the
person to give a role.

`src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
index e54107e..0e4db99 100644
--- a/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/listing_journey_qa_acceptance_test.go
@@ -169,10 +169,7 @@ func TestAC18AC19AC20AC21QAListingJourneyBoundaries(t *testing.T) {
 			[]any{"W001", "Wan", "Nursing", "RN", "Ward 6"}, []any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		for _, unit := range []string{ward5, ward6} {
````

`src/server/cmd/vein-api/listing_journey_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/listing_journey_test.go b/src/server/cmd/vein-api/listing_journey_test.go
index e0e4302..71d4834 100644
--- a/src/server/cmd/vein-api/listing_journey_test.go
+++ b/src/server/cmd/vein-api/listing_journey_test.go
@@ -138,10 +138,7 @@ func TestAC18AStaffMemberBrowsesTheirPublishedShifts(t *testing.T) {
 			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
````

`src/server/cmd/vein-api/notify_journey_qa_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/notify_journey_qa_test.go b/src/server/cmd/vein-api/notify_journey_qa_test.go
index 1c6bf48..b913452 100644
--- a/src/server/cmd/vein-api/notify_journey_qa_test.go
+++ b/src/server/cmd/vein-api/notify_journey_qa_test.go
@@ -193,10 +193,7 @@ func TestAC47AC50QAEachTradeEventReachesItsRecipientsAndTheLogIsScoped(t *testin
 			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 7"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		for _, a := range []struct{ staffID, role string }{
````

`src/server/cmd/vein-api/notify_journey_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/notify_journey_test.go b/src/server/cmd/vein-api/notify_journey_test.go
index adad1e5..8936a75 100644
--- a/src/server/cmd/vein-api/notify_journey_test.go
+++ b/src/server/cmd/vein-api/notify_journey_test.go
@@ -174,10 +174,7 @@ func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
 			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		for _, id := range []string{"N001", "N002", "R001"} {
````

`src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
index 568ea6d..6802906 100644
--- a/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/roster_journey_qa_acceptance_test.go
@@ -137,10 +137,7 @@ func TestAC13AC15AC16QARosterJourneyBoundaries(t *testing.T) {
 	admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": staff}, http.StatusOK)
 	_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
 	people := map[string]string{}
-	for _, p := range decodeAs[[]struct {
-		ID      string `json:"id"`
-		StaffID string `json:"staffId"`
-	}](t, raw) {
+	for _, p := range decodeAs[journeyPeople](t, raw).People {
 		people[p.StaffID] = p.ID
 	}
 	if len(people) < 4 {
````

`src/server/cmd/vein-api/roster_journey_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/roster_journey_test.go b/src/server/cmd/vein-api/roster_journey_test.go
index ac7df01..964c59c 100644
--- a/src/server/cmd/vein-api/roster_journey_test.go
+++ b/src/server/cmd/vein-api/roster_journey_test.go
@@ -170,10 +170,7 @@ func TestAC14ARosterManagerImportsEditsAndPublishesAMonth(t *testing.T) {
 			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
````

`src/server/cmd/vein-api/setup_journey_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/setup_journey_test.go b/src/server/cmd/vein-api/setup_journey_test.go
index f09648d..ce8e90c 100644
--- a/src/server/cmd/vein-api/setup_journey_test.go
+++ b/src/server/cmd/vein-api/setup_journey_test.go
@@ -181,10 +181,7 @@ func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
 			t.Errorf("second import = %s, want both unchanged", raw)
 		}
 		_, raw = b.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			if p.StaffID == "N001" {
 				nurseID = p.ID
 			}
````

`src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go b/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
index d6a2248..930fed2 100644
--- a/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/trade_journey_qa_acceptance_test.go
@@ -207,10 +207,7 @@ func TestAC36QATradeJourneyBoundaries(t *testing.T) {
 			[]any{"V001", "Vera", "Nursing", "RN", "Ward 5"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		for _, a := range []struct{ staffID, unitID, role string }{
````

`src/server/cmd/vein-api/trade_journey_test.go`:

````diff
diff --git a/src/server/cmd/vein-api/trade_journey_test.go b/src/server/cmd/vein-api/trade_journey_test.go
index 900d0f9..b5f56f0 100644
--- a/src/server/cmd/vein-api/trade_journey_test.go
+++ b/src/server/cmd/vein-api/trade_journey_test.go
@@ -87,6 +87,15 @@ func (h journeyHistory) actions() []string {
 	return out
 }
 
+// journeyPeople is the first page of the people list, as far as the
+// journeys read it: their few people fit on it (AC-73).
+type journeyPeople struct {
+	People []struct {
+		ID      string `json:"id"`
+		StaffID string `json:"staffId"`
+	} `json:"people"`
+}
+
 // journeyApprovals is the approvals queue, as far as the journey reads it.
 type journeyApprovals struct {
 	Approvals []struct {
@@ -238,10 +247,7 @@ func TestAC36ANurseTradesAShiftEndToEnd(t *testing.T) {
 			[]any{"N004", "Ploy", "Nursing", "RN", "Ward 9"})
 		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
 		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
-		for _, p := range decodeAs[[]struct {
-			ID      string `json:"id"`
-			StaffID string `json:"staffId"`
-		}](t, raw) {
+		for _, p := range decodeAs[journeyPeople](t, raw).People {
 			people[p.StaffID] = p.ID
 		}
 		for _, id := range []string{"N001", "N002", "N003", "N004", "R001"} {
````

`src/server/internal/httpapi/manage_people_test.go`:

````diff
diff --git a/src/server/internal/httpapi/manage_people_test.go b/src/server/internal/httpapi/manage_people_test.go
index 117383a..e59923c 100644
--- a/src/server/internal/httpapi/manage_people_test.go
+++ b/src/server/internal/httpapi/manage_people_test.go
@@ -16,7 +16,7 @@ import (
 // and deactivates and reactivates people; each change is audited.
 func TestAC05AnOrgAdminManagesPeople(t *testing.T) {
 	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
-	list := decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
+	list := decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
 	var staffID string
 	var staffIDs []string
 	for _, p := range list {
@@ -76,7 +76,7 @@ func TestAC05AnOrgAdminManagesPeople(t *testing.T) {
 func TestAC06PeopleAreManagedWithinScope(t *testing.T) {
 	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
 	// wardAdmin holds roles.manage and people.manage at Surgery.
-	list := decodeBody[[]personListBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
+	list := decodeBody[peopleBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
 	ids := map[string]string{}
 	for _, p := range list {
 		ids[p.StaffID] = p.ID
@@ -116,7 +116,7 @@ func TestAC58AnotherOrganisationsPeopleAreNotFound(t *testing.T) {
 		http.StatusNotFound, "not_found")
 	expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+mine.ID+"/memberships", map[string]string{"unitId": other.surgery.ID}),
 		http.StatusNotFound, "not_found")
-	for _, p := range decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)) {
+	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
 		if p.ID == olga.ID {
 			t.Errorf("the list shows the other organisation's Olga")
 		}
@@ -129,7 +129,7 @@ func TestAC58AnotherOrganisationsPeopleAreNotFound(t *testing.T) {
 func TestAC06ReactivatingNeedsCoverOfTheRolesTheyGetBack(t *testing.T) {
 	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
 	var approverID string
-	for _, p := range decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)) {
+	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
 		if p.StaffID == "P0001" {
 			approverID = p.ID
 		}
@@ -180,7 +180,7 @@ func TestAC05SettingTheActiveStateAgainIsNotAudited(t *testing.T) {
 func TestAC05DeactivatingAnInactivePersonStillEndsTheirSessions(t *testing.T) {
 	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
 	var staffID string
-	for _, p := range decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)) {
+	for _, p := range decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
 		if p.StaffID == "S0001" {
 			staffID = p.ID
 		}
@@ -206,7 +206,7 @@ func TestAC05DeactivatingAnInactivePersonStillEndsTheirSessions(t *testing.T) {
 func TestAC06ReactivatingAnActivePersonIsANoOp(t *testing.T) {
 	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
 	var approverID string
-	for _, p := range decodeBody[[]personListBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)) {
+	for _, p := range decodeBody[peopleBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People {
 		if p.StaffID == "P0001" {
 			approverID = p.ID
 		}
````

`src/server/internal/httpapi/pdpa_qa_acceptance_test.go`:

````diff
diff --git a/src/server/internal/httpapi/pdpa_qa_acceptance_test.go b/src/server/internal/httpapi/pdpa_qa_acceptance_test.go
index aea4bd2..ecce7db 100644
--- a/src/server/internal/httpapi/pdpa_qa_acceptance_test.go
+++ b/src/server/internal/httpapi/pdpa_qa_acceptance_test.go
@@ -91,7 +91,7 @@ func TestAC61ExportAndErasureBoundariesOverTheAPI(t *testing.T) {
 		}
 	})
 	t.Run("AC-61/the people list says who is erased", func(t *testing.T) {
-		list := decodeBody[[]personListBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
+		list := decodeBody[peopleBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
 		seen := 0
 		for _, p := range list {
 			if p.ID == ann.ID {
@@ -119,7 +119,7 @@ func TestAC61ExportAndErasureBoundariesOverTheAPI(t *testing.T) {
 		}
 	})
 	t.Run("AC-61/another organisation's people are untouched", func(t *testing.T) {
-		list := decodeBody[[]personListBody](t, other.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK))
+		list := decodeBody[peopleBody](t, other.admin.mustDo(http.MethodGet, "/api/v1/people", nil, http.StatusOK)).People
 		for _, p := range list {
 			if p.Erased || p.Name == pdpa.ErasedName {
 				t.Errorf("%+v erased in the other organisation", p)
````

`src/server/internal/httpapi/people_pages_test.go` (new):

````go
package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 over the API: GET /people answers ?limit= people at most, by staff
// ID, with next while more follow, and ?q= searches them by name or staff
// ID on the server, within the units the caller manages.
func TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	page := func(c *client, query string) ([]string, string) {
		t.Helper()
		b := decodeBody[peopleBody](t, c.mustDo(http.MethodGet, "/api/v1/people?"+query, nil, http.StatusOK))
		var ids []string
		for _, p := range b.People {
			ids = append(ids, p.StaffID)
		}
		return ids, b.Next
	}
	t.Run("AC-73/pages of two, by staff ID, until no more follow", func(t *testing.T) {
		var got []string
		next := ""
		for pages := 1; ; pages++ {
			ids, n := page(s.admin, "limit=2&after="+url.QueryEscape(next))
			got = append(got, ids...)
			if n == "" {
				if pages != 3 {
					t.Errorf("%d pages, want 3", pages)
				}
				break
			}
			next = n
		}
		if want := []string{"A0001", "P0001", "S0001", "W0001", "X0001"}; !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v", got, want)
		}
	})
	t.Run("AC-73/a search on the server finds people by staff ID or name, in any case", func(t *testing.T) {
		for q, want := range map[string][]string{"s000": {"S0001"}, "ADMIN": {"A0001"}, "0001": {"A0001", "P0001", "S0001", "W0001", "X0001"}} {
			if got, next := page(s.admin, "q="+url.QueryEscape(q)); !slices.Equal(got, want) || next != "" {
				t.Errorf("?q=%s = %v, next %q; want %v", q, got, next, want)
			}
		}
	})
	t.Run("AC-73/a search stays within the units the caller manages", func(t *testing.T) {
		if got, _ := page(s.wardAdmin, "q=admin"); len(got) != 0 {
			t.Errorf("wardAdmin's ?q=admin = %v, want no one: the admin is at home at the root", got)
		}
	})
	t.Run("AC-73/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor("S0001"), "after=" + pageCursor("S0001", "nope"), "limit=0", "limit=101"} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/people?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
}
````

`src/server/internal/httpapi/vein033_acceptance_test.go`:

````diff
diff --git a/src/server/internal/httpapi/vein033_acceptance_test.go b/src/server/internal/httpapi/vein033_acceptance_test.go
index feff0f1..656f984 100644
--- a/src/server/internal/httpapi/vein033_acceptance_test.go
+++ b/src/server/internal/httpapi/vein033_acceptance_test.go
@@ -72,7 +72,7 @@ func qa033Decode[T any](t *testing.T, resp *http.Response, body string, status i
 func (o rbacOrg) qa033People(token string) []qa033Person {
 	o.t.Helper()
 	resp, body := o.do(http.MethodGet, "/api/v1/people", "", token)
-	return qa033Decode[[]qa033Person](o.t, resp, body, http.StatusOK)
+	return qa033Decode[struct{ People []qa033Person }](o.t, resp, body, http.StatusOK).People
 }
 
 // qa033Assignments lists the role assignments token's caller sees.
@@ -289,8 +289,8 @@ func TestAC05QAPeopleAreListedWithinTheCallersScope(t *testing.T) {
 		eve := a.person("Eve", a.ward.ID)
 		a.assign(eve.ID, empty.ID, rbac.RoleRef{CustomID: peopleRole})
 		resp, body := a.do(http.MethodGet, "/api/v1/people", "", a.signIn(eve))
-		if resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != "[]" {
-			t.Errorf("GET /people = %d %s, want 200 []", resp.StatusCode, body)
+		if resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"people":[]}` {
+			t.Errorf("GET /people = %d %s, want 200 {\"people\":[]}", resp.StatusCode, body)
 		}
 	})
 
````

`src/server/internal/people/page_test.go` (new):

````go
package people_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffIDs returns the staff IDs of list, in its order.
func staffIDs(list []people.Person) []string {
	ids := make([]string, 0, len(list))
	for _, p := range list {
		ids = append(ids, p.StaffID)
	}
	return ids
}

// AC-73: the people list comes a page at a time, by staff ID, each page
// after the key of the one before's last person, of the home units asked
// for, and searched by name or staff ID on the server, in any case.
func TestAC73PeopleComeAPageAtATimeAndAreSearched(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		for _, p := range []people.NewPerson{
			f.rn("N001", f.ward5A.ID), f.rn("N002", f.ward5A.ID), f.rn("N003", f.ward5A.ID),
			f.rn("N004", f.ward5B.ID), f.rn("X005", f.ward5A.ID),
		} {
			if p.StaffID == "X005" {
				p.Name = "สมศรี มีสุข"
			}
			if _, err := people.Create(ctx, tx, p); err != nil {
				return err
			}
		}
		return nil
	})
	page := func(q people.PageQuery) ([]people.Person, bool) {
		t.Helper()
		var list []people.Person
		var more bool
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var err error
			list, more, err = people.Page(ctx, tx, q)
			return err
		})
		return list, more
	}
	ward := []string{f.ward5A.ID}
	t.Run("AC-73/pages of two of Ward 5A's people, by staff ID, until no more follow", func(t *testing.T) {
		var got []string
		var after *people.Key
		for pages := 0; ; pages++ {
			list, more := page(people.PageQuery{HomeUnits: ward, After: after, Limit: 2})
			got = append(got, staffIDs(list)...)
			if !more {
				if pages != 1 || len(list) != 2 {
					t.Errorf("last page = %v after %d pages, want the second, of two", staffIDs(list), pages)
				}
				break
			}
			last := list[len(list)-1]
			after = &people.Key{StaffID: last.StaffID, ID: last.ID}
		}
		if want := []string{"N001", "N002", "N003", "X005"}; !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v: Ward 5B's N004 left out", got, want)
		}
	})
	t.Run("AC-73/a search finds people by name or staff ID, in any case", func(t *testing.T) {
		both := []string{f.ward5A.ID, f.ward5B.ID}
		for _, c := range []struct {
			search string
			want   []string
		}{
			{"nurse n00", []string{"N001", "N002", "N003", "N004"}},
			{"x0", []string{"X005"}},
			{"มีสุข", []string{"X005"}},
			{"004", []string{"N004"}},
			{"%", nil},
		} {
			list, more := page(people.PageQuery{HomeUnits: both, Search: c.search, Limit: 10})
			if got := staffIDs(list); !slices.Equal(got, c.want) || more {
				t.Errorf("search %q = %v, more %v; want %v", c.search, got, more, c.want)
			}
		}
	})
	t.Run("AC-73/no units or no room asks nothing; an ID that is not a UUID is not found", func(t *testing.T) {
		if list, more := page(people.PageQuery{Limit: 10}); len(list) != 0 || more {
			t.Errorf("no units = %v, more %v", staffIDs(list), more)
		}
		if list, more := page(people.PageQuery{HomeUnits: ward}); len(list) != 0 || more {
			t.Errorf("limit 0 = %v, more %v", staffIDs(list), more)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, _, err := people.Page(ctx, tx, people.PageQuery{HomeUnits: ward, After: &people.Key{StaffID: "N001", ID: "nope"}, Limit: 1})
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("after a malformed ID = %v, want ErrNotFound", err)
			}
			return nil
		})
	})
}
````

`src/web/e2e/phone.spec.ts`:

````diff
diff --git a/src/web/e2e/phone.spec.ts b/src/web/e2e/phone.spec.ts
index c3ca171..a53f408 100644
--- a/src/web/e2e/phone.spec.ts
+++ b/src/web/e2e/phone.spec.ts
@@ -460,16 +460,18 @@ const peopleManager: Api = {
     person: { ...me, name: managerName },
     grants: [{ unitId: ward.id, permissions: ['people.manage'] }],
   },
-  'GET /api/v1/people': [
-    leaver,
-    {
-      ...leaver,
-      id: '00000000-0000-4000-8000-000000000032',
-      staffId: 'erased-00000000400080000000000000000032',
-      name: '(erased)',
-      erased: true,
-    },
-  ],
+  'GET /api/v1/people': {
+    people: [
+      leaver,
+      {
+        ...leaver,
+        id: '00000000-0000-4000-8000-000000000032',
+        staffId: 'erased-00000000400080000000000000000032',
+        name: '(erased)',
+        erased: true,
+      },
+    ],
+  },
   [`GET /api/v1/people/${leaver.id}/data`]: {
     exportedAt: '2026-11-02T18:00:00Z',
     person: {
````

`src/web/src/features/people/People.qa.test.tsx`:

````diff
diff --git a/src/web/src/features/people/People.qa.test.tsx b/src/web/src/features/people/People.qa.test.tsx
index 4fcedc0..5cc3d8a 100644
--- a/src/web/src/features/people/People.qa.test.tsx
+++ b/src/web/src/features/people/People.qa.test.tsx
@@ -59,7 +59,7 @@ function fakePeople(initial: PersonDetail[], extra: Record<string, Reply> = {})
   let people = initial.map((p) => ({ ...p, secondaryUnitIds: [...p.secondaryUnitIds] }));
   const codes: string[] = [];
   const replies: Record<string, Reply> = {
-    'GET /api/v1/people': () => json(people),
+    'GET /api/v1/people': () => json({ people }),
     'GET /api/v1/tracks': () => json([nursing]),
     'GET /api/v1/units': () => json(units),
   };
@@ -413,7 +413,7 @@ describe('AC-05 listing and managing people (QA)', () => {
     });
     renderAt(<PeopleScreen />, '/admin/people');
     expect(await screen.findByText('Loading…')).toBeInTheDocument();
-    pending.answer(json([somchai, { ...malee, active: false }]));
+    pending.answer(json({ people: [somchai, { ...malee, active: false }] }));
     await waitFor(() => {
       expect(rowOf('N002')).toHaveTextContent('N002MaleeNursing · PNMedicineSwitched off');
     });
````

`src/web/src/features/people/PeopleScreen.test.tsx`:

````diff
diff --git a/src/web/src/features/people/PeopleScreen.test.tsx b/src/web/src/features/people/PeopleScreen.test.tsx
index 41728d1..155a075 100644
--- a/src/web/src/features/people/PeopleScreen.test.tsx
+++ b/src/web/src/features/people/PeopleScreen.test.tsx
@@ -25,7 +25,7 @@ const somchai: PersonDetail = {
 
 function staffed(extra: Record<string, (r: Request) => Response | Promise<Response>> = {}) {
   return serve({
-    'GET /api/v1/people': () => json([somchai]),
+    'GET /api/v1/people': () => json({ people: [somchai] }),
     'GET /api/v1/tracks': () => json([nursing]),
     'GET /api/v1/units': () => json(units),
     ...extra,
@@ -123,7 +123,10 @@ describe('AC-05 people', () => {
   });
 
   it('asks for a track before a staff list', async () => {
-    staffed({ 'GET /api/v1/tracks': () => json([]), 'GET /api/v1/people': () => json([]) });
+    staffed({
+      'GET /api/v1/tracks': () => json([]),
+      'GET /api/v1/people': () => json({ people: [] }),
+    });
     renderAt(<PeopleScreen />, '/admin/people');
     expect(
       await screen.findByText('A staff list names each person’s track and rank.'),
@@ -136,7 +139,7 @@ describe('AC-05 people', () => {
   });
 
   it('says when there is nobody yet', async () => {
-    staffed({ 'GET /api/v1/people': () => json([]) });
+    staffed({ 'GET /api/v1/people': () => json({ people: [] }) });
     renderAt(<PeopleScreen />, '/admin/people');
     expect(
       await screen.findByText('No people yet. Import a staff list to add them.'),
@@ -165,7 +168,7 @@ describe('AC-05 people', () => {
 
   it('switches a person back on', async () => {
     const seen = staffed({
-      'GET /api/v1/people': () => json([{ ...somchai, active: false }]),
+      'GET /api/v1/people': () => json({ people: [{ ...somchai, active: false }] }),
       [`PUT /api/v1/people/${somchai.id}/active`]: () => json(somchai),
     });
     renderAt(<PeopleScreen />, '/admin/people');
@@ -241,7 +244,7 @@ describe('AC-05 people', () => {
   });
 
   it('offers no code to a person who is switched off', async () => {
-    staffed({ 'GET /api/v1/people': () => json([{ ...somchai, active: false }]) });
+    staffed({ 'GET /api/v1/people': () => json({ people: [{ ...somchai, active: false }] }) });
     renderAt(<PeopleScreen />, '/admin/people');
     await userEvent.click(
       await screen.findByRole('button', { name: 'Units and invite for Somchai' }),
@@ -324,7 +327,7 @@ describe('AC-05 people', () => {
     staffed({
       'GET /api/v1/people': () => {
         reads += 1;
-        return json(reads === 1 ? [somchai] : [{ ...somchai, active: false }]);
+        return json({ people: reads === 1 ? [somchai] : [{ ...somchai, active: false }] });
       },
       [`PUT /api/v1/people/${somchai.id}/active`]: () => apiError(404, 'not_found'),
     });
@@ -365,7 +368,7 @@ describe('AC-05 people', () => {
   it('hides a code once the person is switched off, even when switched on again', async () => {
     let active = true;
     staffed({
-      'GET /api/v1/people': () => json([{ ...somchai, active }]),
+      'GET /api/v1/people': () => json({ people: [{ ...somchai, active }] }),
       [`PUT /api/v1/people/${somchai.id}/active`]: async (r) => {
         active = ((await r.json()) as { active: boolean }).active;
         return json({ ...somchai, active });
@@ -487,3 +490,76 @@ describe('AC-05 people', () => {
     expect(screen.queryByText(/shoe/)).not.toBeInTheDocument();
   });
 });
+
+describe('AC-73 a paged, searched people list', () => {
+  beforeEach(() => {
+    setLanguage('en');
+  });
+
+  const malee: PersonDetail = {
+    ...somchai,
+    id: '00000000-0000-4000-8000-000000000031',
+    staffId: 'N002',
+    name: 'Malee',
+  };
+
+  // paged serves Somchai with a cursor, then Malee, the last page, and
+  // Malee alone for a search; asked records the query of each request.
+  function paged() {
+    const asked: string[] = [];
+    staffed({
+      'GET /api/v1/people': (r) => {
+        const q = new URL(r.url).searchParams;
+        asked.push(q.toString());
+        if (q.get('q') !== null) {
+          return json({ people: q.get('q') === 'mal' ? [malee] : [] });
+        }
+        return q.get('after') === 'cursor-1'
+          ? json({ people: [malee] })
+          : json({ people: [somchai], next: 'cursor-1' });
+      },
+    });
+    return asked;
+  }
+
+  it('AC-73 shows the first page, and the next below it on demand', async () => {
+    const asked = paged();
+    renderAt(<PeopleScreen />, '/admin/people');
+    await screen.findByRole('cell', { name: 'N001' });
+    expect(screen.queryByRole('cell', { name: 'N002' })).not.toBeInTheDocument();
+    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
+    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
+    expect(screen.getByRole('cell', { name: 'N001' })).toBeInTheDocument();
+    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
+    expect(asked).toEqual(['', 'after=cursor-1']);
+  });
+
+  it('AC-73 searches the people on the server by name or staff ID', async () => {
+    const asked = paged();
+    renderAt(<PeopleScreen />, '/admin/people');
+    await screen.findByRole('cell', { name: 'N001' });
+    await userEvent.type(
+      screen.getByRole('searchbox', { name: 'Find by name or staff ID' }),
+      'mal',
+    );
+    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
+    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
+    await waitFor(() => {
+      expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
+    });
+    expect(asked).toContain('q=mal');
+  });
+
+  it('AC-73 says when a search finds no one, in Thai too', async () => {
+    paged();
+    renderAt(<PeopleScreen />, '/admin/people');
+    await screen.findByRole('cell', { name: 'N001' });
+    await userEvent.type(screen.getByRole('searchbox'), 'zz');
+    await userEvent.click(screen.getByRole('button', { name: 'Find' }));
+    expect(await screen.findByText('No one’s name or staff ID contains “zz”.')).toBeInTheDocument();
+    act(() => {
+      setLanguage('th');
+    });
+    expect(await screen.findByText('ไม่พบผู้ที่ชื่อหรือรหัสพนักงานมี “zz”')).toBeInTheDocument();
+  });
+});
````

`src/web/src/features/people/PersonData.acceptance.test.tsx`:

````diff
diff --git a/src/web/src/features/people/PersonData.acceptance.test.tsx b/src/web/src/features/people/PersonData.acceptance.test.tsx
index 351cbdd..082a07e 100644
--- a/src/web/src/features/people/PersonData.acceptance.test.tsx
+++ b/src/web/src/features/people/PersonData.acceptance.test.tsx
@@ -31,7 +31,7 @@ describe('AC-61 erasure in the browser', () => {
 
   it('AC-61/unticking the confirmation disables Erase again and nothing is erased', async () => {
     const seen = serve({
-      'GET /api/v1/people': () => json([bea]),
+      'GET /api/v1/people': () => json({ people: [bea] }),
       'GET /api/v1/tracks': () => json([nursing]),
       'GET /api/v1/units': () => json(units),
     });
@@ -52,7 +52,7 @@ describe('AC-61 erasure in the browser', () => {
   it('AC-61/an erased person is shown as (erased) everywhere, with no Reactivate or Erase', async () => {
     serve({
       'GET /api/v1/people': () =>
-        json([{ ...bea, name: 'Bea', staffId: 'erased-0005', erased: true }]),
+        json({ people: [{ ...bea, name: 'Bea', staffId: 'erased-0005', erased: true }] }),
       'GET /api/v1/tracks': () => json([nursing]),
       'GET /api/v1/units': () => json(units),
     });
````

`src/web/src/features/people/PersonData.test.tsx`:

````diff
diff --git a/src/web/src/features/people/PersonData.test.tsx b/src/web/src/features/people/PersonData.test.tsx
index db27d12..ea3383d 100644
--- a/src/web/src/features/people/PersonData.test.tsx
+++ b/src/web/src/features/people/PersonData.test.tsx
@@ -50,7 +50,7 @@ const sure = 'I understand erasing cannot be undone. The audit log keeps their n
 // people serves the people list, as current() is at each read.
 function people(current: () => PersonDetail, extra: Parameters<typeof serve>[0] = {}) {
   return serve({
-    'GET /api/v1/people': () => json([current()]),
+    'GET /api/v1/people': () => json({ people: [current()] }),
     'GET /api/v1/tracks': () => json([nursing]),
     'GET /api/v1/units': () => json(units),
     ...extra,
````

`src/web/src/features/roles/Roles.qa.test.tsx`:

````diff
diff --git a/src/web/src/features/roles/Roles.qa.test.tsx b/src/web/src/features/roles/Roles.qa.test.tsx
index be5fb67..e3b2c33 100644
--- a/src/web/src/features/roles/Roles.qa.test.tsx
+++ b/src/web/src/features/roles/Roles.qa.test.tsx
@@ -107,7 +107,7 @@ function fakeRoles(opts: {
     'GET /api/v1/role-assignments': () =>
       json(assignments.filter((a) => under(a.unitId, opts.cover))),
     'GET /api/v1/units': () => json(units),
-    'GET /api/v1/people': () => json([admin, somchai, malee]),
+    'GET /api/v1/people': () => json({ people: [admin, somchai, malee] }),
     'POST /api/v1/role-assignments': async (r) => {
       const body = (await r.json()) as { personId: string; unitId: string; role: RoleRef };
       const perms = permsOf(body.role);
````

`src/web/src/features/roles/RolesScreen.test.tsx`:

````diff
diff --git a/src/web/src/features/roles/RolesScreen.test.tsx b/src/web/src/features/roles/RolesScreen.test.tsx
index c48f713..d91b5bb 100644
--- a/src/web/src/features/roles/RolesScreen.test.tsx
+++ b/src/web/src/features/roles/RolesScreen.test.tsx
@@ -49,7 +49,7 @@ function rolesApi(extra: Record<string, Reply> = {}) {
     'GET /api/v1/roles': () => json(roles),
     'GET /api/v1/role-assignments': () => json([assignment]),
     'GET /api/v1/units': () => json(units),
-    'GET /api/v1/people': () => json([somchai, malee]),
+    'GET /api/v1/people': () => json({ people: [somchai, malee] }),
     ...extra,
   });
 }
@@ -203,7 +203,7 @@ describe('AC-06 roles', () => {
   });
 
   it('AC-06 says to import people first when there is no one to give a role', async () => {
-    rolesApi({ 'GET /api/v1/people': () => json([]) });
+    rolesApi({ 'GET /api/v1/people': () => json({ people: [] }) });
     renderAt(<RolesScreen />, '/admin/roles');
     expect(await screen.findByRole('link', { name: 'Import people first' })).toHaveAttribute(
       'href',
@@ -389,7 +389,7 @@ describe('AC-06 roles', () => {
   it('AC-06 treats a chosen person who left the list as no choice', async () => {
     let people = [somchai];
     rolesApi({
-      'GET /api/v1/people': () => json(people),
+      'GET /api/v1/people': () => json({ people }),
       'POST /api/v1/role-assignments': () => apiError(409, 'person_inactive'),
     });
     renderAt(<RolesScreen />, '/admin/roles');
@@ -401,3 +401,34 @@ describe('AC-06 roles', () => {
     expect(screen.getByRole('button', { name: 'Give role' })).toBeDisabled();
   });
 });
+
+describe('AC-73 finding the person to give a role', () => {
+  beforeEach(() => {
+    setLanguage('en');
+  });
+
+  it('AC-73 asks the server for the people whose name or staff ID is typed, once typing stops', async () => {
+    const asked: string[] = [];
+    rolesApi({
+      'GET /api/v1/people': (r) => {
+        const q = new URL(r.url).searchParams.get('q') ?? '';
+        asked.push(q);
+        return json({ people: q === 'som' ? [somchai] : q === '' ? [somchai, malee] : [] });
+      },
+    });
+    renderAt(<RolesScreen />, '/admin/roles');
+    await screen.findByRole('option', { name: 'N001 Somchai' });
+    await userEvent.type(screen.getByLabelText('Find a person by name or staff ID'), 'som');
+    await waitFor(() => {
+      expect(asked).toContain('som');
+    });
+    expect(asked).toEqual(['', 'som']);
+    expect(screen.getByRole('option', { name: 'N001 Somchai' })).toBeInTheDocument();
+    await userEvent.clear(screen.getByLabelText('Find a person by name or staff ID'));
+    await userEvent.type(screen.getByLabelText('Find a person by name or staff ID'), 'zz');
+    expect(
+      await screen.findByText('No active person’s name or staff ID contains “zz”.'),
+    ).toBeInTheDocument();
+    expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
+  });
+});
````

- [ ] **Step 2: Run them and see them fail**

Run: `go vet ./internal/people/ ./internal/httpapi/ ./cmd/vein-api/`, then,
in `src/web`, `pnpm exec vitest run src/features/people src/features/roles`

Expected (shortened):

```
vet: internal/people/page_test.go:46:24: undefined: people.PageQuery
internal/httpapi/manage_people_test.go:19:21: undefined: peopleBody
internal/httpapi/pdpa_qa_acceptance_test.go:94:22: undefined: peopleBody
      Tests  103 failed | 12 passed (115)
```

- [ ] **Step 3: Page and search People, the API and the screens**

Then run `pnpm gen:api` in `src/web`.

`src/server/internal/httpapi/openapi.json`:

````diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index b56ac4e..7253ccb 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -163,9 +163,15 @@
         "operationId": "listPeople",
         "x-vein-access": "permitted",
         "x-vein-permission": "people.manage",
-        "summary": "The people at home in units where the caller holds people.manage, by staff ID (AC-05)",
+        "summary": "The people at home in units where the caller holds people.manage, by staff ID (AC-05), a page at a time (AC-73): ?limit= people, 1 to 100, 50 by default, after ?after=, the next cursor of the page before, and only those whose name or staff ID contains ?q=, in any case. A limit or cursor the API did not give answers 400 bad_request.",
+        "parameters": [
+          { "$ref": "#/components/parameters/PageLimit" },
+          { "$ref": "#/components/parameters/PageAfter" },
+          { "name": "q", "in": "query", "description": "Part of a name or staff ID, in any case.", "schema": { "type": "string" } }
+        ],
         "responses": {
-          "200": { "description": "The people", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/PersonDetail" } } } } },
+          "200": { "description": "A page of people", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/People" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
           "401": { "$ref": "#/components/responses/Error" },
           "403": { "$ref": "#/components/responses/Error" }
         }
@@ -1391,6 +1397,14 @@
           "code": { "type": "string", "enum": ["staff_id_missing", "staff_id_invalid", "staff_id_repeated", "name_missing", "name_invalid", "track_unknown", "rank_unknown", "unit_unknown", "unit_ambiguous"] }
         }
       },
+      "People": {
+        "type": "object",
+        "required": ["people"],
+        "properties": {
+          "people": { "type": "array", "items": { "$ref": "#/components/schemas/PersonDetail" } },
+          "next": { "type": "string", "description": "More follow: ?after= this cursor reads them. Absent on the last page." }
+        }
+      },
       "PersonDetail": {
         "type": "object",
         "required": ["id", "staffId", "name", "trackId", "rankId", "homeUnitId", "secondaryUnitIds", "active", "erased"],
````

`src/server/internal/httpapi/pages.go`:

````diff
diff --git a/src/server/internal/httpapi/pages.go b/src/server/internal/httpapi/pages.go
index d323f81..72ecc75 100644
--- a/src/server/internal/httpapi/pages.go
+++ b/src/server/internal/httpapi/pages.go
@@ -4,6 +4,8 @@ import (
 	"encoding/base64"
 	"encoding/json"
 	"strconv"
+
+	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
 
 // pageLimit is how many items a page of a paged list holds unless ?limit=
@@ -52,3 +54,24 @@ func pageCursor(key ...string) string {
 	}
 	return base64.RawURLEncoding.EncodeToString(raw)
 }
+
+// unitsAllowing returns the units where the caller's grants allow p: the
+// units a paged list of what lives in units filters by in SQL, so a page
+// reads only what the caller may see.
+func (c *call) unitsAllowing(p rbac.Permission) ([]string, error) {
+	tree, err := c.loadTree()
+	if err != nil {
+		return nil, err
+	}
+	var out []string
+	for _, u := range tree.Units() {
+		ok, err := c.grants.Allows(tree, p, u.ID)
+		if err != nil {
+			return nil, err
+		}
+		if ok {
+			out = append(out, u.ID)
+		}
+	}
+	return out, nil
+}
````

`src/server/internal/httpapi/people.go`:

````diff
diff --git a/src/server/internal/httpapi/people.go b/src/server/internal/httpapi/people.go
index a111b9c..6ad62c0 100644
--- a/src/server/internal/httpapi/people.go
+++ b/src/server/internal/httpapi/people.go
@@ -8,6 +8,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
+	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
@@ -158,33 +159,50 @@ func personListOf(p people.Person) personListBody {
 		HomeUnitID: p.HomeUnitID, SecondaryUnitIDs: secondary, Active: p.Active, Erased: p.Erased}
 }
 
-// listPeople returns, by staff ID, the people whose home unit the caller
-// holds people.manage at (AC-05).
+// peopleBody is a page of the people list, by staff ID (AC-73): Next,
+// when more follow, is the cursor ?after= takes to read them.
+type peopleBody struct {
+	People []personListBody `json:"people"`
+	Next   string           `json:"next,omitempty"`
+}
+
+// listPeople returns a page of the people whose home unit the caller holds
+// people.manage at (AC-05, AC-73), by staff ID: ?limit= of them, 50 by
+// default, after ?after=, the cursor the page before gave, and only those
+// whose name or staff ID contains ?q=, in any case.
 func listPeople(c *call) (int, any, error) {
 	if err := c.authorizeAnywhere(); err != nil {
 		return 0, nil, err
 	}
-	// The rows first, so every home unit they name is in the tree read
-	// after them, whatever is created in between.
-	all, err := people.List(c.ctx, c.tx)
+	limit, key, err := c.pageOf(2)
 	if err != nil {
 		return 0, nil, err
 	}
-	tree, err := c.loadTree()
+	var after *people.Key
+	if key != nil {
+		if db.CheckID(key[1]) != nil {
+			return 0, nil, errBadRequest
+		}
+		after = &people.Key{StaffID: key[0], ID: key[1]}
+	}
+	units, err := c.unitsAllowing(rbac.ManagePeople)
 	if err != nil {
 		return 0, nil, err
 	}
-	out := []personListBody{}
-	for _, p := range all {
-		ok, err := c.grants.Allows(tree, rbac.ManagePeople, p.HomeUnitID)
-		if err != nil {
-			return 0, nil, err
-		}
-		if ok {
-			out = append(out, personListOf(p))
-		}
+	list, more, err := people.Page(c.ctx, c.tx, people.PageQuery{HomeUnits: units, Search: c.r.URL.Query().Get("q"),
+		After: after, Limit: limit})
+	if err != nil {
+		return 0, nil, err
+	}
+	b := peopleBody{People: make([]personListBody, 0, len(list))}
+	for _, p := range list {
+		b.People = append(b.People, personListOf(p))
+	}
+	if more {
+		last := list[len(list)-1]
+		b.Next = pageCursor(last.StaffID, last.ID)
 	}
-	return http.StatusOK, out, nil
+	return http.StatusOK, b, nil
 }
 
 type membershipBody struct {
````

`src/server/internal/people/manage.go`:

````diff
diff --git a/src/server/internal/people/manage.go b/src/server/internal/people/manage.go
index 3486f64..1f00620 100644
--- a/src/server/internal/people/manage.go
+++ b/src/server/internal/people/manage.go
@@ -61,20 +61,84 @@ func ByIDs(ctx context.Context, tx pgx.Tx, ids []string) ([]Person, error) {
 	return list, nil
 }
 
-// listWhere returns the people for whom cond, a fixed SQL condition on p
-// with args as its parameters, holds, by staff ID.
-func listWhere(ctx context.Context, tx pgx.Tx, cond string, args ...any) ([]Person, error) {
-	rows, err := tx.Query(ctx, `
+// Key is where a person sorts in the people list: by staff ID, then ID
+// (AC-73). A page of the list starts after one.
+type Key struct {
+	StaffID, ID string
+}
+
+// PageQuery asks for a page of the people list (AC-73): the people at home
+// in one of HomeUnits whose name or staff ID contains Search, in any case
+// ("" for everyone), after After (nil for the first page), Limit of them
+// at most.
+type PageQuery struct {
+	HomeUnits []string
+	Search    string
+	After     *Key
+	Limit     int
+}
+
+// Page returns the page of the people list q asks for, by staff ID, each
+// as Get returns them, and whether more follow (AC-73). It reads the page
+// in one statement, after a key rather than at an offset. A Limit below 1,
+// or no HomeUnits, returns no one; a unit or After ID that is not a UUID
+// returns an error wrapping db.ErrNotFound.
+func Page(ctx context.Context, tx pgx.Tx, q PageQuery) ([]Person, bool, error) {
+	for _, id := range q.HomeUnits {
+		if err := db.CheckID(id); err != nil {
+			return nil, false, fmt.Errorf("page people: unit: %w", err)
+		}
+	}
+	var staffID, id *string
+	if q.After != nil {
+		if err := db.CheckID(q.After.ID); err != nil {
+			return nil, false, fmt.Errorf("page people: after: %w", err)
+		}
+		staffID, id = &q.After.StaffID, &q.After.ID
+	}
+	if q.Limit < 1 || len(q.HomeUnits) == 0 {
+		return nil, false, nil
+	}
+	list, err := collectPeople(tx.Query(ctx, peopleSelect+`
+		WHERE h.unit_id = ANY ($1::uuid[])
+		  AND ($2 = '' OR strpos(lower(p.name), lower($2)) > 0 OR strpos(lower(p.staff_id), lower($2)) > 0)
+		  AND ($3::text IS NULL OR (p.staff_id, p.id) > ($3::text, $4::uuid))`+peopleOrder+`
+		LIMIT $5`, q.HomeUnits, q.Search, staffID, id, q.Limit+1))
+	if err != nil {
+		return nil, false, fmt.Errorf("page people: %w", err)
+	}
+	if len(list) > q.Limit {
+		return list[:q.Limit], true, nil
+	}
+	return list, false, nil
+}
+
+// peopleSelect and peopleOrder read people as Get returns them, by staff
+// ID, around the conditions between them, on p and h, the person's home
+// membership.
+const (
+	peopleSelect = `
 		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
 		       p.erased_at IS NOT NULL, coalesce(h.unit_id::text, ''),
 		       coalesce(array_agg(s.unit_id::text ORDER BY s.unit_id) FILTER (WHERE s.unit_id IS NOT NULL), '{}')
 		FROM persons p
 		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
 		LEFT JOIN memberships h ON h.org_id = p.org_id AND h.person_id = p.id AND h.is_home
-		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home
-		WHERE `+cond+`
+		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home`
+	peopleOrder = `
 		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, p.erased_at, h.unit_id
-		ORDER BY p.staff_id, p.id`, args...)
+		ORDER BY p.staff_id, p.id`
+)
+
+// listWhere returns the people for whom cond, a fixed SQL condition on p
+// with args as its parameters, holds, by staff ID.
+func listWhere(ctx context.Context, tx pgx.Tx, cond string, args ...any) ([]Person, error) {
+	return collectPeople(tx.Query(ctx, peopleSelect+`
+		WHERE `+cond+peopleOrder, args...))
+}
+
+// collectPeople returns the people of rows, read with peopleSelect.
+func collectPeople(rows pgx.Rows, err error) ([]Person, error) {
 	if err != nil {
 		return nil, err
 	}
````

`src/web/src/features/people/PeopleScreen.tsx`:

````diff
diff --git a/src/web/src/features/people/PeopleScreen.tsx b/src/web/src/features/people/PeopleScreen.tsx
index d3e5dc9..6f7a766 100644
--- a/src/web/src/features/people/PeopleScreen.tsx
+++ b/src/web/src/features/people/PeopleScreen.tsx
@@ -23,7 +23,7 @@ import { cardClass, cardTitleClass } from '@/components/ui/Card';
 import { Notice } from '@/components/ui/Notice';
 import { tableClass, TableCard, tdClass, thClass } from '@/components/ui/TableCard';
 import { UnitSelect } from '@/components/ui/UnitSelect';
-import { labelClass } from '@/components/ui/controls';
+import { controlClass, labelClass } from '@/components/ui/controls';
 import { useFocusOnOpen } from '@/lib/useFocusOnOpen';
 
 // PeopleScreen imports a staff list, where each row creates or updates one
@@ -32,16 +32,19 @@ import { useFocusOnOpen } from '@/lib/useFocusOnOpen';
 // on (AC-05), and their data under PDPA: a download, and an erasure once
 // they are inactive (AC-61). An erased person is named as erased and is
 // never switched back on. The API lists only the people the caller
-// manages.
+// manages, a page at a time, and searches them by name or staff ID
+// (AC-73): the screen shows the first page and adds the next on demand.
 export function PeopleScreen() {
   const { t } = useTranslation();
   const nameOf = (p: PersonDetail) => (p.erased ? t('people.erasedName') : p.name);
-  const people = usePeople();
+  const [search, setSearch] = useState('');
+  const people = usePeople(search);
   const tracks = useTracks();
   const units = useUnits();
   const setActive = useSetActive();
   const [open, setOpen] = useState<string | null>(null);
-  const opened = people.data?.find((p) => p.id === open);
+  const list = people.data?.pages.flatMap((p) => p.people);
+  const opened = list?.find((p) => p.id === open);
   const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
   const rankName = new Map(
     tracks.data?.flatMap((tr) => tr.ranks.map((r) => [r.id, `${tr.name} · ${r.name}`])),
@@ -57,10 +60,15 @@ export function PeopleScreen() {
         </Notice>
       )}
       {tracks.data && tracks.data.length > 0 && <ImportForm />}
+      <SearchForm search={search} onSearch={setSearch} />
       {people.isPending && <p className="text-muted-foreground">{t('app.loading')}</p>}
       <ErrorMessage error={people.error ?? tracks.error ?? units.error ?? setActive.error} />
-      {people.data?.length === 0 && <p className="text-muted-foreground">{t('people.empty')}</p>}
-      {people.data && people.data.length > 0 && (
+      {list?.length === 0 && (
+        <p className="text-muted-foreground">
+          {search === '' ? t('people.empty') : t('people.noMatch', { search })}
+        </p>
+      )}
+      {list && list.length > 0 && (
         <TableCard label={t('people.title')}>
           {/* relative keeps the screen-reader-only header inside the
               scrolling region, so it never widens the page. */}
@@ -78,7 +86,7 @@ export function PeopleScreen() {
               </tr>
             </thead>
             <tbody>
-              {people.data.map((p) => (
+              {list.map((p) => (
                 <tr key={p.id}>
                   <td className={`${tdClass} tabular-nums`}>{p.staffId}</td>
                   <td className={tdClass}>{nameOf(p)}</td>
@@ -125,6 +133,18 @@ export function PeopleScreen() {
           </table>
         </TableCard>
       )}
+      {people.hasNextPage && (
+        <Button
+          variant="outline"
+          className="self-start"
+          disabled={people.isFetchingNextPage}
+          onClick={() => {
+            void people.fetchNextPage();
+          }}
+        >
+          {t('people.more')}
+        </Button>
+      )}
       {opened && (
         <PersonPanel
           key={opened.id}
@@ -170,6 +190,43 @@ function isProblem(v: unknown): v is Problem {
   );
 }
 
+// SearchForm asks the server for the people whose name or staff ID
+// contains what is typed (AC-73), once it is sent; clearing the field and
+// sending it lists everyone again.
+function SearchForm(props: { search: string; onSearch: (search: string) => void }) {
+  const { t } = useTranslation();
+  const [text, setText] = useState(props.search);
+  const id = useId();
+  return (
+    <form
+      role="search"
+      className="flex flex-wrap items-end gap-2"
+      onSubmit={(e) => {
+        e.preventDefault();
+        props.onSearch(text.trim());
+      }}
+    >
+      <div className="flex flex-col gap-1">
+        <label htmlFor={id} className={labelClass}>
+          {t('people.search')}
+        </label>
+        <input
+          id={id}
+          type="search"
+          value={text}
+          className={controlClass}
+          onChange={(e) => {
+            setText(e.target.value);
+          }}
+        />
+      </div>
+      <Button type="submit" variant="outline">
+        {t('people.searchSubmit')}
+      </Button>
+    </form>
+  );
+}
+
 // ImportForm sends an .xlsx staff list. A list with any problem imports
 // nothing, and every problem the API sends is listed by its line and
 // column. The file input is not required, which jsdom cannot fill in: the
````

`src/web/src/features/roles/RolesScreen.tsx`:

````diff
diff --git a/src/web/src/features/roles/RolesScreen.tsx b/src/web/src/features/roles/RolesScreen.tsx
index 685f58b..9775962 100644
--- a/src/web/src/features/roles/RolesScreen.tsx
+++ b/src/web/src/features/roles/RolesScreen.tsx
@@ -17,6 +17,7 @@ import { usePeople, useUnits } from '@/lib/api/reference';
 import type { Permission, Role, RoleRef, Unit } from '@/lib/api/types';
 import { ApiError } from '@/lib/api/client';
 import { useLoadedSession } from '@/lib/api/queries';
+import { useDebounced } from '@/lib/useDebounced';
 import { AdminPage } from '@/components/ui/AdminPage';
 import { ErrorMessage } from '@/components/ui/ErrorMessage';
 import { Field } from '@/components/ui/Field';
@@ -184,9 +185,15 @@ function assignErrorOf(error: unknown): unknown {
   return error;
 }
 
-// AssignForm gives an active person a role at a unit. It needs the people
-// list, which needs people.manage: without it, or with no one to choose, it
-// says so instead.
+// findDelayMs is how long AssignForm waits after the last key typed in
+// its search before asking the server.
+const findDelayMs = 300;
+
+// AssignForm gives an active person a role at a unit. It finds the person
+// on the server, by name or staff ID as it is typed (AC-73), offering the
+// active people of the first page found. It needs the people list, which
+// needs people.manage: without it, or with no one to choose, it says so
+// instead.
 function AssignForm(props: {
   roles: Role[];
   roleName: (r: RoleRef) => string;
@@ -196,12 +203,16 @@ function AssignForm(props: {
 }) {
   const { assign } = props;
   const { t } = useTranslation();
-  const people = usePeople();
+  const [find, setFind] = useState('');
+  const search = useDebounced(find.trim(), findDelayMs);
+  const people = usePeople(search);
   const [personId, setPersonId] = useState('');
   const [unitId, setUnitId] = useState(props.units[0]?.id ?? '');
   const [role, setRole] = useState(props.roles[0] ? roleKey(props.roles[0].role) : '');
-  const ids = { person: useId(), role: useId() };
-  const active = people.data?.filter((p) => p.active);
+  const ids = { find: useId(), person: useId(), role: useId() };
+  const active = people.data?.pages[0]?.people.filter((p) => p.active);
+  // Nobody to choose at all, as against nobody the search finds.
+  const nobody = search === '' && !people.isPlaceholderData && active?.length === 0;
   // A chosen person who has left the list is no choice.
   const person = active?.some((p) => p.id === personId) ? personId : '';
   // choose keeps a new choice and forgets the outcome of the last one.
@@ -221,7 +232,7 @@ function AssignForm(props: {
       ) : (
         <ErrorMessage error={people.error} />
       )}
-      {active?.length === 0 && (
+      {nobody && (
         <Notice>
           {t('roles.noPeople')}{' '}
           <Link href="/admin/people" className="font-medium text-primary underline">
@@ -229,7 +240,7 @@ function AssignForm(props: {
           </Link>
         </Notice>
       )}
-      {active && active.length > 0 && (
+      {active && !nobody && (
         <form
           className="flex flex-col gap-3"
           onSubmit={(e) => {
@@ -245,6 +256,23 @@ function AssignForm(props: {
             );
           }}
         >
+          <div className="flex flex-col gap-1">
+            <label htmlFor={ids.find} className={labelClass}>
+              {t('roles.findPerson')}
+            </label>
+            <input
+              id={ids.find}
+              type="search"
+              value={find}
+              className={controlClass}
+              onChange={(e) => {
+                setFind(e.target.value);
+              }}
+            />
+            {active.length === 0 && (
+              <p className="text-sm text-muted-foreground">{t('roles.noMatch', { search })}</p>
+            )}
+          </div>
           <div className="flex flex-col gap-1">
             <label htmlFor={ids.person} className={labelClass}>
               {t('roles.person')}
````

`src/web/src/lib/api/reference.ts`:

````diff
diff --git a/src/web/src/lib/api/reference.ts b/src/web/src/lib/api/reference.ts
index 076b288..92b2f11 100644
--- a/src/web/src/lib/api/reference.ts
+++ b/src/web/src/lib/api/reference.ts
@@ -1,4 +1,4 @@
-import { useQuery } from '@tanstack/react-query';
+import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query';
 import { api, unwrap } from './client';
 import type { Unit } from './types';
 import { adminKeys } from './keys';
@@ -38,11 +38,28 @@ export function withDepth(units: Unit[]): (Unit & { depth: number })[] {
   });
 }
 
-// usePeople is everyone at home where the caller manages people (AC-05).
-export function usePeople() {
-  return useQuery({
-    queryKey: adminKeys.people,
-    queryFn: async () => unwrap(await api.GET('/people')),
+// usePeople is the people at home where the caller manages people, by
+// staff ID, a page at a time (AC-05, AC-73): those whose name or staff ID
+// contains search, as the server finds them, or everyone for ''.
+// fetchNextPage reads the page after the last with the cursor it gave.
+// While a new search loads, the last one's people stay.
+export function usePeople(search = '') {
+  return useInfiniteQuery({
+    queryKey: [...adminKeys.people, search] as const,
+    queryFn: async ({ pageParam }) =>
+      unwrap(
+        await api.GET('/people', {
+          params: {
+            query: {
+              ...(search === '' ? {} : { q: search }),
+              ...(pageParam === '' ? {} : { after: pageParam }),
+            },
+          },
+        }),
+      ),
+    initialPageParam: '',
+    getNextPageParam: (page) => page.next,
+    placeholderData: keepPreviousData,
   });
 }
 
````

`src/web/src/lib/i18n/en.json`:

````diff
diff --git a/src/web/src/lib/i18n/en.json b/src/web/src/lib/i18n/en.json
index 686187f..383bb88 100644
--- a/src/web/src/lib/i18n/en.json
+++ b/src/web/src/lib/i18n/en.json
@@ -190,6 +190,10 @@
     "onDate": "Too many wrong tries. Try again after {{time}} on {{date}}."
   },
   "people": {
+    "search": "Find by name or staff ID",
+    "searchSubmit": "Find",
+    "noMatch": "No one’s name or staff ID contains “{{search}}”.",
+    "more": "Show more",
     "title": "People",
     "import": "Import a staff list",
     "importHint": "An Excel file (.xlsx): a header row, then staff ID, name, track, rank and home unit in columns A to E. Each row creates or updates one person.",
@@ -259,6 +263,8 @@
     }
   },
   "roles": {
+    "findPerson": "Find a person by name or staff ID",
+    "noMatch": "No active person’s name or staff ID contains “{{search}}”.",
     "title": "Roles",
     "person": "Person",
     "role": "Role",
````

`src/web/src/lib/i18n/th.json`:

````diff
diff --git a/src/web/src/lib/i18n/th.json b/src/web/src/lib/i18n/th.json
index 0e8e0fe..d59749e 100644
--- a/src/web/src/lib/i18n/th.json
+++ b/src/web/src/lib/i18n/th.json
@@ -188,6 +188,10 @@
     "onDate": "ลองผิดหลายครั้งเกินไป ลองใหม่ได้หลังเวลา {{time}} วันที่ {{date}}"
   },
   "people": {
+    "search": "ค้นหาด้วยชื่อหรือรหัสพนักงาน",
+    "searchSubmit": "ค้นหา",
+    "noMatch": "ไม่พบผู้ที่ชื่อหรือรหัสพนักงานมี “{{search}}”",
+    "more": "แสดงเพิ่ม",
     "title": "บุคลากร",
     "import": "นำเข้ารายชื่อบุคลากร",
     "importHint": "ไฟล์ Excel (.xlsx): แถวหัวตาราง ตามด้วยรหัสพนักงาน ชื่อ สายงาน ระดับ และหน่วยงานหลัก ในคอลัมน์ A ถึง E แต่ละแถวสร้างหรือแก้ไขบุคลากรหนึ่งคน",
@@ -257,6 +261,8 @@
     }
   },
   "roles": {
+    "findPerson": "ค้นหาบุคลากรด้วยชื่อหรือรหัสพนักงาน",
+    "noMatch": "ไม่พบผู้ที่ใช้งานอยู่ซึ่งชื่อหรือรหัสพนักงานมี “{{search}}”",
     "title": "บทบาท",
     "person": "บุคลากร",
     "role": "บทบาท",
````

`src/web/src/lib/useDebounced.ts` (new):

````ts
import { useEffect, useState } from 'react';

// useDebounced is value once it has stayed the same for ms milliseconds,
// such as a search typed into a field, so that the server is asked once
// the typing stops rather than at every key.
export function useDebounced<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => {
      setSettled(value);
    }, ms);
    return () => {
      clearTimeout(id);
    };
  }, [value, ms]);
  return settled;
}
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/people/ ./internal/httpapi/ ./cmd/vein-api/`;
in `src/web`: `pnpm format:check`, `pnpm lint`, `pnpm typecheck`,
`pnpm check:api`, `pnpm test`.

Expected: `ok` for each package; every web check passes.

- [ ] **Step 5: Commit**

```bash
git add src/server src/web
git commit -m "VEIN-NNN feat(people): page and search the People list"
```

---

## Task 6: Page the role assignments

**Delivers:** AC-73 in full, with Task 5. **Files:**
`src/server/internal/rbac/store.go`, `httpapi/roles.go`,
`httpapi/openapi.json`; `httpapi/{manage_people,vein033_acceptance}_test.go`;
web `features/roles/api.ts`, `features/roles/RolesScreen.tsx`,
`lib/i18n/{en,th}.json`, `lib/api/schema.ts` (generated), the Roles
tests; new tests `rbac/page_test.go`, `httpapi/assignments_pages_test.go`.

`rbac.AssignmentPage(ctx, tx, units, after *AssignmentKey, limit)`
replaces `ListAssignments` (its one caller was `listAssignments`). It
reads the assignments at the units given, by `(unit_id, staff_id, id)`,
after the key. `listAssignments` passes the units where the caller may
manage roles and answers `{"assignments": [...], "next"}`; the Roles
screen shows the pages with "Show more".

- [ ] **Step 1: Write the failing tests**

`TestAC73AssignmentsComeAPageAtATime` pages the four assignments at
Surgery and Ward 5A by two, in unit then staff-ID order, leaving out the
one at the root;
`TestAC73TheRoleAssignmentListIsPagedOverTheAPI` pages by one over the
API and refuses a cursor or limit the API did not offer. The existing
tests read the new shape; the Roles screen test shows the next page on
"Show more".

`src/server/internal/httpapi/assignments_pages_test.go` (new):

````go
package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 over the API: GET /role-assignments answers ?limit= assignments at
// most, by unit, then staff ID, with next while more follow, of the units
// where the caller manages roles.
func TestAC73TheRoleAssignmentListIsPagedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	all := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
	t.Run("AC-73/pages of one until no more follow hold the list once each", func(t *testing.T) {
		var want, got []string
		for _, a := range all.Assignments {
			want = append(want, a.ID)
		}
		next := ""
		for pages := 1; ; pages++ {
			b := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet,
				"/api/v1/role-assignments?limit=1&after="+url.QueryEscape(next), nil, http.StatusOK))
			for _, a := range b.Assignments {
				got = append(got, a.ID)
			}
			if b.Next == "" {
				if pages != len(want) {
					t.Errorf("%d pages, want %d", pages, len(want))
				}
				break
			}
			next = b.Next
		}
		if len(want) != 4 || all.Next != "" || !slices.Equal(got, want) {
			t.Errorf("pages = %v, want the default page's %v, of 4 and no cursor (%q)", got, want, all.Next)
		}
	})
	t.Run("AC-73/a cursor or limit the API did not offer is refused", func(t *testing.T) {
		for _, q := range []string{"after=nope", "after=" + pageCursor(s.org.RootUnitID, "A0001"),
			"after=" + pageCursor("nope", "A0001", s.adminAssignment.ID), "limit=0", "limit=101"} {
			expectError(t, s.admin.do(http.MethodGet, "/api/v1/role-assignments?"+q, nil), http.StatusBadRequest, "bad_request")
		}
	})
}
````

`src/server/internal/httpapi/manage_people_test.go`:

````diff
diff --git a/src/server/internal/httpapi/manage_people_test.go b/src/server/internal/httpapi/manage_people_test.go
index e59923c..bdd07bf 100644
--- a/src/server/internal/httpapi/manage_people_test.go
+++ b/src/server/internal/httpapi/manage_people_test.go
@@ -91,8 +91,8 @@ func TestAC06PeopleAreManagedWithinScope(t *testing.T) {
 		map[string]bool{"active": false}), http.StatusForbidden, "forbidden")
 	s.wardAdmin.mustDo(http.MethodPut, "/api/v1/people/"+ids["X0001"]+"/active", map[string]bool{"active": false}, http.StatusOK)
 
-	assignments := decodeBody[[]listedAssignmentBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
-	all := decodeBody[[]listedAssignmentBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK))
+	assignments := decodeBody[assignmentsBody](t, s.wardAdmin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK)).Assignments
+	all := decodeBody[assignmentsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/role-assignments", nil, http.StatusOK)).Assignments
 	if len(all) != 4 || len(assignments) != 3 {
 		t.Errorf("assignments: admin sees %d, wardAdmin %d; want 4 and the 3 below Surgery", len(all), len(assignments))
 	}
````

`src/server/internal/httpapi/vein033_acceptance_test.go`:

````diff
diff --git a/src/server/internal/httpapi/vein033_acceptance_test.go b/src/server/internal/httpapi/vein033_acceptance_test.go
index 656f984..1ca9fc7 100644
--- a/src/server/internal/httpapi/vein033_acceptance_test.go
+++ b/src/server/internal/httpapi/vein033_acceptance_test.go
@@ -79,7 +79,7 @@ func (o rbacOrg) qa033People(token string) []qa033Person {
 func (o rbacOrg) qa033Assignments(token string) []qa033Assignment {
 	o.t.Helper()
 	resp, body := o.do(http.MethodGet, "/api/v1/role-assignments", "", token)
-	return qa033Decode[[]qa033Assignment](o.t, resp, body, http.StatusOK)
+	return qa033Decode[struct{ Assignments []qa033Assignment }](o.t, resp, body, http.StatusOK).Assignments
 }
 
 // qa033SetActive sends PUT /people/{id}/active.
@@ -376,7 +376,7 @@ func TestAC06QARoleAssignmentsAreListedWithinTheCallersScope(t *testing.T) {
 		a.assign(eve.ID, empty.ID, rbac.RoleRef{CustomID: a.role("Empty keeper", rbac.ManageRoles)})
 		resp, body := a.do(http.MethodGet, "/api/v1/role-assignments", "", a.signIn(eve))
 		// Eve's own assignment is at Empty, so she sees exactly that one.
-		list := qa033Decode[[]qa033Assignment](t, resp, body, http.StatusOK)
+		list := qa033Decode[struct{ Assignments []qa033Assignment }](t, resp, body, http.StatusOK).Assignments
 		if len(list) != 1 || list[0].PersonID != eve.ID || list[0].UnitID != empty.ID {
 			t.Errorf("Eve sees %+v, want only her own assignment at Empty", list)
 		}
````

`src/server/internal/rbac/page_test.go` (new):

````go
package rbac_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73: the role-assignment list comes a page at a time, by unit, then
// staff ID, each page after the key of the one before's last assignment,
// of the units asked for only.
func TestAC73AssignmentsComeAPageAtATime(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	var want []string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		for _, a := range []struct {
			person, unit string
			role         rbac.BuiltinRole
		}{
			{s.bee.ID, s.ward.ID, rbac.Staff}, {s.ann.ID, s.ward.ID, rbac.Staff}, {s.ann.ID, s.ward.ID, rbac.Approver},
			{s.ann.ID, s.surgery.ID, rbac.Approver}, {s.bee.ID, s.org.RootUnitID, rbac.OrgAdmin},
		} {
			if _, err := rbac.Assign(ctx, tx, a.person, a.unit, rbac.RoleRef{Builtin: a.role}); err != nil {
				return err
			}
		}
		return nil
	})
	page := func(units []string, after *rbac.AssignmentKey, limit int) ([]rbac.Listed, bool) {
		t.Helper()
		var list []rbac.Listed
		var more bool
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			list, more, err = rbac.AssignmentPage(ctx, tx, units, after, limit)
			return err
		})
		return list, more
	}
	units := []string{s.surgery.ID, s.ward.ID}
	all, _ := page(units, nil, 10)
	for _, a := range all {
		want = append(want, a.ID)
	}
	t.Run("AC-73/pages of two, by unit, then staff ID, of the units asked for, until no more follow", func(t *testing.T) {
		if len(all) != 4 || !slices.IsSortedFunc(all, func(a, b rbac.Listed) int {
			return cmp.Or(cmp.Compare(a.UnitID, b.UnitID), cmp.Compare(a.StaffID, b.StaffID))
		}) {
			t.Fatalf("assignments = %+v, want the four at Surgery and Ward 5A, by unit then staff ID", all)
		}
		var got []string
		var after *rbac.AssignmentKey
		for pages := 1; ; pages++ {
			list, more := page(units, after, 2)
			for _, a := range list {
				got = append(got, a.ID)
			}
			if !more {
				if pages != 2 {
					t.Errorf("%d pages, want 2", pages)
				}
				break
			}
			last := list[len(list)-1]
			after = &rbac.AssignmentKey{UnitID: last.UnitID, StaffID: last.StaffID, ID: last.ID}
		}
		if !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v", got, want)
		}
	})
	t.Run("AC-73/no units or no room asks nothing; an ID that is not a UUID is not found", func(t *testing.T) {
		if list, more := page(nil, nil, 10); len(list) != 0 || more {
			t.Errorf("no units = %+v, more %v", list, more)
		}
		if list, more := page(units, nil, 0); len(list) != 0 || more {
			t.Errorf("limit 0 = %+v, more %v", list, more)
		}
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, _, err := rbac.AssignmentPage(ctx, tx, units, &rbac.AssignmentKey{UnitID: "nope", ID: s.ann.ID}, 1)
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("after a malformed unit = %v, want ErrNotFound", err)
			}
			return nil
		})
	})
}
````

`src/web/src/features/roles/Roles.qa.test.tsx`:

````diff
diff --git a/src/web/src/features/roles/Roles.qa.test.tsx b/src/web/src/features/roles/Roles.qa.test.tsx
index e3b2c33..4730668 100644
--- a/src/web/src/features/roles/Roles.qa.test.tsx
+++ b/src/web/src/features/roles/Roles.qa.test.tsx
@@ -105,7 +105,7 @@ function fakeRoles(opts: {
   const replies: Record<string, Reply> = {
     'GET /api/v1/roles': () => json(roles),
     'GET /api/v1/role-assignments': () =>
-      json(assignments.filter((a) => under(a.unitId, opts.cover))),
+      json({ assignments: assignments.filter((a) => under(a.unitId, opts.cover)) }),
     'GET /api/v1/units': () => json(units),
     'GET /api/v1/people': () => json({ people: [admin, somchai, malee] }),
     'POST /api/v1/role-assignments': async (r) => {
@@ -484,7 +484,7 @@ describe('AC-06 roles screen (QA)', () => {
       });
       renderAt(<RolesScreen />, '/admin/roles');
       expect(await screen.findAllByText('Loading…')).not.toHaveLength(0);
-      list.answer(json([adminAtRoot]));
+      list.answer(json({ assignments: [adminAtRoot] }));
       await screen.findByRole('cell', { name: 'A0001 Admin' });
     });
 
````

`src/web/src/features/roles/RolesScreen.test.tsx`:

````diff
diff --git a/src/web/src/features/roles/RolesScreen.test.tsx b/src/web/src/features/roles/RolesScreen.test.tsx
index d91b5bb..0ae47ef 100644
--- a/src/web/src/features/roles/RolesScreen.test.tsx
+++ b/src/web/src/features/roles/RolesScreen.test.tsx
@@ -47,7 +47,7 @@ const assignment = {
 function rolesApi(extra: Record<string, Reply> = {}) {
   return serve({
     'GET /api/v1/roles': () => json(roles),
-    'GET /api/v1/role-assignments': () => json([assignment]),
+    'GET /api/v1/role-assignments': () => json({ assignments: [assignment] }),
     'GET /api/v1/units': () => json(units),
     'GET /api/v1/people': () => json({ people: [somchai, malee] }),
     ...extra,
@@ -107,7 +107,7 @@ describe('AC-06 roles', () => {
   });
 
   it('AC-06 says when no one has a role at the units the admin manages', async () => {
-    rolesApi({ 'GET /api/v1/role-assignments': () => json([]) });
+    rolesApi({ 'GET /api/v1/role-assignments': () => json({ assignments: [] }) });
     renderAt(<RolesScreen />, '/admin/roles');
     expect(
       await screen.findByText('No one has a role at the units you manage yet.'),
@@ -353,7 +353,11 @@ describe('AC-06 roles', () => {
   it('AC-06 names a role missing from the loaded list as unknown, not blank', async () => {
     rolesApi({
       'GET /api/v1/role-assignments': () =>
-        json([{ ...assignment, role: { customId: '00000000-0000-4000-8000-000000000099' } }]),
+        json({
+          assignments: [
+            { ...assignment, role: { customId: '00000000-0000-4000-8000-000000000099' } },
+          ],
+        }),
     });
     renderAt(<RolesScreen />, '/admin/roles');
     expect(
@@ -432,3 +436,37 @@ describe('AC-73 finding the person to give a role', () => {
     expect(screen.queryByRole('option', { name: 'N001 Somchai' })).not.toBeInTheDocument();
   });
 });
+
+describe('AC-73 paged role assignments', () => {
+  beforeEach(() => {
+    setLanguage('en');
+  });
+
+  it('AC-73 shows the first page of assignments, and the next below it on demand', async () => {
+    const asked: string[] = [];
+    const malees = {
+      ...assignment,
+      id: '00000000-0000-4000-8000-000000000051',
+      personId: malee.id,
+      staffId: 'N002',
+      personName: 'Malee',
+    };
+    rolesApi({
+      'GET /api/v1/role-assignments': (r) => {
+        const after = new URL(r.url).searchParams.get('after') ?? '';
+        asked.push(after);
+        return after === 'cursor-1'
+          ? json({ assignments: [malees] })
+          : json({ assignments: [assignment], next: 'cursor-1' });
+      },
+    });
+    renderAt(<RolesScreen />, '/admin/roles');
+    await screen.findByRole('cell', { name: 'N001 Somchai' });
+    expect(screen.queryByRole('cell', { name: 'N002 Malee' })).not.toBeInTheDocument();
+    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
+    expect(await screen.findByRole('cell', { name: 'N002 Malee' })).toBeInTheDocument();
+    expect(screen.getByRole('cell', { name: 'N001 Somchai' })).toBeInTheDocument();
+    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
+    expect(asked).toEqual(['', 'cursor-1']);
+  });
+});
````

- [ ] **Step 2: Run them and see them fail**

Run: `go vet ./internal/rbac/ ./internal/httpapi/`, then, in `src/web`,
`pnpm exec vitest run src/features/roles`

Expected (shortened):

```
vet: internal/rbac/page_test.go:39:43: undefined: rbac.AssignmentKey
internal/httpapi/assignments_pages_test.go:17:20: undefined: assignmentsBody
 FAIL  src/features/roles/RolesScreen.test.tsx > AC-73 paged role assignments > AC-73 shows the first page of assignments, and the next below it on demand
      Tests  18 failed | 25 passed (43)
```

- [ ] **Step 3: Page the assignments, the API and the screen**

Then run `pnpm gen:api` in `src/web`.

`src/server/internal/httpapi/openapi.json`:

````diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 7253ccb..2a680a4 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -117,9 +117,14 @@
         "operationId": "listAssignments",
         "x-vein-access": "permitted",
         "x-vein-permission": "roles.manage",
-        "summary": "The assignments at the units where the caller holds roles.manage, by unit, then staff ID (AC-06)",
+        "summary": "The assignments at the units where the caller holds roles.manage, by unit, then staff ID (AC-06), a page at a time (AC-73): ?limit= assignments, 1 to 100, 50 by default, after ?after=, the next cursor of the page before. A limit or cursor the API did not give answers 400 bad_request.",
+        "parameters": [
+          { "$ref": "#/components/parameters/PageLimit" },
+          { "$ref": "#/components/parameters/PageAfter" }
+        ],
         "responses": {
-          "200": { "description": "The assignments", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/ListedAssignment" } } } } },
+          "200": { "description": "A page of assignments", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ListedAssignments" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
           "401": { "$ref": "#/components/responses/Error" },
           "403": { "$ref": "#/components/responses/Error" }
         }
@@ -1479,6 +1484,14 @@
         "additionalProperties": false,
         "properties": { "active": { "type": "boolean" } }
       },
+      "ListedAssignments": {
+        "type": "object",
+        "required": ["assignments"],
+        "properties": {
+          "assignments": { "type": "array", "items": { "$ref": "#/components/schemas/ListedAssignment" } },
+          "next": { "type": "string", "description": "More follow: ?after= this cursor reads them. Absent on the last page." }
+        }
+      },
       "ListedAssignment": {
         "type": "object",
         "required": ["id", "personId", "unitId", "role", "staffId", "personName"],
````

`src/server/internal/httpapi/roles.go`:

````diff
diff --git a/src/server/internal/httpapi/roles.go b/src/server/internal/httpapi/roles.go
index 414823a..160d322 100644
--- a/src/server/internal/httpapi/roles.go
+++ b/src/server/internal/httpapi/roles.go
@@ -8,6 +8,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
+	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
@@ -256,33 +257,51 @@ type listedAssignmentBody struct {
 	PersonName string `json:"personName"`
 }
 
-// listAssignments returns the assignments at the units the caller holds
-// roles.manage at (AC-06), by unit, then staff ID.
+// assignmentsBody is a page of the role-assignment list, by unit, then
+// staff ID (AC-73): Next, when more follow, is the cursor ?after= takes
+// to read them.
+type assignmentsBody struct {
+	Assignments []listedAssignmentBody `json:"assignments"`
+	Next        string                 `json:"next,omitempty"`
+}
+
+// listAssignments answers a page of the assignments at the units where the
+// caller holds roles.manage (AC-06, AC-73), by unit, then staff ID:
+// ?limit= of them, 50 by default, after ?after=, the cursor the page
+// before gave.
 func listAssignments(c *call) (int, any, error) {
 	if err := c.authorizeAnywhere(); err != nil {
 		return 0, nil, err
 	}
-	// The rows first, so every unit they name is in the tree read after
-	// them, whatever is created in between.
-	all, err := rbac.ListAssignments(c.ctx, c.tx)
+	limit, key, err := c.pageOf(3)
 	if err != nil {
 		return 0, nil, err
 	}
-	tree, err := c.loadTree()
+	var after *rbac.AssignmentKey
+	if key != nil {
+		if db.CheckID(key[0]) != nil || db.CheckID(key[2]) != nil {
+			return 0, nil, errBadRequest
+		}
+		after = &rbac.AssignmentKey{UnitID: key[0], StaffID: key[1], ID: key[2]}
+	}
+	units, err := c.unitsAllowing(rbac.ManageRoles)
 	if err != nil {
 		return 0, nil, err
 	}
-	out := []listedAssignmentBody{}
-	for _, a := range all {
-		ok, err := c.grants.Allows(tree, rbac.ManageRoles, a.UnitID)
-		if err != nil {
-			return 0, nil, err
-		}
-		if ok {
-			out = append(out, listedAssignmentBody{assignmentBody: assignmentOf(a.Assignment), StaffID: a.StaffID, PersonName: a.PersonName})
-		}
+	list, more, err := rbac.AssignmentPage(c.ctx, c.tx, units, after, limit)
+	if err != nil {
+		return 0, nil, err
 	}
-	return http.StatusOK, out, nil
+	b := assignmentsBody{Assignments: make([]listedAssignmentBody, 0, len(list))}
+	for _, a := range list {
+		b.Assignments = append(b.Assignments, listedAssignmentBody{assignmentBody: assignmentOf(a.Assignment), StaffID: a.StaffID,
+			PersonName: a.PersonName})
+	}
+	if more {
+		last := list[len(list)-1]
+		b.Next = pageCursor(last.UnitID, last.StaffID, last.ID)
+	}
+	return http.StatusOK, b, nil
 }
 
 // recordAssignment records a change to assignment a, labelled with its
````

`src/server/internal/rbac/store.go`:

````diff
diff --git a/src/server/internal/rbac/store.go b/src/server/internal/rbac/store.go
index 57d1021..c728a74 100644
--- a/src/server/internal/rbac/store.go
+++ b/src/server/internal/rbac/store.go
@@ -442,18 +442,49 @@ type Listed struct {
 	StaffID, PersonName string
 }
 
-// ListAssignments returns every assignment of the organisation tx is scoped
-// to, by unit, then the person's staff ID (AC-06). A transaction that no
-// organisation scopes sees none.
-func ListAssignments(ctx context.Context, tx pgx.Tx) ([]Listed, error) {
+// AssignmentKey is where an assignment sorts in the role-assignment list:
+// by unit, then the person's staff ID, then its ID (AC-73). A page of the
+// list starts after one.
+type AssignmentKey struct {
+	UnitID, StaffID, ID string
+}
+
+// AssignmentPage returns up to limit of the assignments at units, after
+// key after (nil for the first page), by unit, then the person's staff
+// ID, then ID, each with its person's staff ID and name, and whether more
+// follow (AC-06, AC-73). It reads the page in one statement, after a key
+// rather than at an offset. A limit below 1, or no units, returns none; a
+// unit or key ID that is not a UUID returns an error wrapping
+// db.ErrNotFound.
+func AssignmentPage(ctx context.Context, tx pgx.Tx, units []string, after *AssignmentKey, limit int) ([]Listed, bool, error) {
+	for _, id := range units {
+		if err := db.CheckID(id); err != nil {
+			return nil, false, fmt.Errorf("page assignments: unit: %w", err)
+		}
+	}
+	var unitID, staffID, id *string
+	if after != nil {
+		for _, ref := range []string{after.UnitID, after.ID} {
+			if err := db.CheckID(ref); err != nil {
+				return nil, false, fmt.Errorf("page assignments: after: %w", err)
+			}
+		}
+		unitID, staffID, id = &after.UnitID, &after.StaffID, &after.ID
+	}
+	if limit < 1 || len(units) == 0 {
+		return nil, false, nil
+	}
 	rows, err := tx.Query(ctx, `
 		SELECT ra.id::text, ra.person_id::text, ra.unit_id::text, coalesce(ra.builtin_role, ''), coalesce(ra.role_id::text, ''),
 		       p.staff_id, p.name
 		FROM role_assignments ra
 		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id
-		ORDER BY ra.unit_id, p.staff_id, ra.id`)
+		WHERE ra.unit_id = ANY ($1::uuid[])
+		  AND ($2::uuid IS NULL OR (ra.unit_id, p.staff_id, ra.id) > ($2::uuid, $3::text, $4::uuid))
+		ORDER BY ra.unit_id, p.staff_id, ra.id
+		LIMIT $5`, units, unitID, staffID, id, limit+1)
 	if err != nil {
-		return nil, fmt.Errorf("list assignments: %w", err)
+		return nil, false, fmt.Errorf("page assignments: %w", err)
 	}
 	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
 		var l Listed
@@ -463,9 +494,12 @@ func ListAssignments(ctx context.Context, tx pgx.Tx) ([]Listed, error) {
 		return l, err
 	})
 	if err != nil {
-		return nil, fmt.Errorf("list assignments: %w", err)
+		return nil, false, fmt.Errorf("page assignments: %w", err)
+	}
+	if len(list) > limit {
+		return list[:limit], true, nil
 	}
-	return list, nil
+	return list, false, nil
 }
 
 // assignmentColumns are the columns scanAssignment reads, in its order.
````

`src/web/src/features/roles/RolesScreen.tsx`:

````diff
diff --git a/src/web/src/features/roles/RolesScreen.tsx b/src/web/src/features/roles/RolesScreen.tsx
index 9775962..4adaf75 100644
--- a/src/web/src/features/roles/RolesScreen.tsx
+++ b/src/web/src/features/roles/RolesScreen.tsx
@@ -37,11 +37,14 @@ type Action = { isError: boolean; isSuccess: boolean; reset: () => void };
 // to the unit and its whole subtree, and creates custom roles from any set
 // of permissions (AC-06). The API decides what the admin may grant and
 // refuses the rest; the screen shows its reason, or what it did, for the
-// latest action only. Removing one's own role is asked about first.
+// latest action only. Removing one's own role is asked about first. The
+// assignments come a page at a time (AC-73): the screen shows the first
+// and adds the next on demand.
 export function RolesScreen() {
   const { t } = useTranslation();
   const roles = useRoles();
   const assignments = useAssignments();
+  const listed = assignments.data?.pages.flatMap((p) => p.assignments);
   const units = useUnits();
   const unassign = useUnassign();
   const assign = useAssign();
@@ -88,10 +91,8 @@ export function RolesScreen() {
       >
         {done}
       </p>
-      {assignments.data?.length === 0 && (
-        <p className="text-muted-foreground">{t('roles.empty')}</p>
-      )}
-      {assignments.data && assignments.data.length > 0 && (
+      {listed?.length === 0 && <p className="text-muted-foreground">{t('roles.empty')}</p>}
+      {listed && listed.length > 0 && (
         <TableCard label={t('roles.title')}>
           <table className={tableClass}>
             <thead>
@@ -111,7 +112,7 @@ export function RolesScreen() {
               </tr>
             </thead>
             <tbody>
-              {assignments.data.map((a) => (
+              {listed.map((a) => (
                 <tr key={a.id}>
                   <td className={tdClass}>
                     {a.staffId} {a.personName}
@@ -155,6 +156,18 @@ export function RolesScreen() {
           </table>
         </TableCard>
       )}
+      {assignments.hasNextPage && (
+        <Button
+          variant="outline"
+          className="self-start"
+          disabled={assignments.isFetchingNextPage}
+          onClick={() => {
+            void assignments.fetchNextPage();
+          }}
+        >
+          {t('roles.more')}
+        </Button>
+      )}
       {roles.data && units.data && (
         <AssignForm
           roles={roles.data}
````

`src/web/src/features/roles/api.ts`:

````diff
diff --git a/src/web/src/features/roles/api.ts b/src/web/src/features/roles/api.ts
index cc07519..a5c1f3a 100644
--- a/src/web/src/features/roles/api.ts
+++ b/src/web/src/features/roles/api.ts
@@ -1,4 +1,4 @@
-import { useQuery } from '@tanstack/react-query';
+import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
 import { api, unwrap, unwrapEmpty } from '@/lib/api/client';
 import { keys } from '@/lib/api/queries';
 import type { Permission, RoleRef } from '@/lib/api/types';
@@ -83,12 +83,20 @@ export function useAddRole() {
   );
 }
 
-// useAssignments is every role assignment at the units where the caller
-// manages roles (AC-06).
+// useAssignments is the role assignments at the units where the caller
+// manages roles, by unit, then staff ID, a page at a time (AC-06, AC-73):
+// fetchNextPage reads the page after the last with the cursor it gave.
 export function useAssignments() {
-  return useQuery({
+  return useInfiniteQuery({
     queryKey: roleKeys.assignments,
-    queryFn: async () => unwrap(await api.GET('/role-assignments')),
+    queryFn: async ({ pageParam }) =>
+      unwrap(
+        await api.GET('/role-assignments', {
+          params: { query: pageParam === '' ? {} : { after: pageParam } },
+        }),
+      ),
+    initialPageParam: '',
+    getNextPageParam: (page) => page.next,
   });
 }
 
````

`src/web/src/lib/i18n/en.json`:

````diff
diff --git a/src/web/src/lib/i18n/en.json b/src/web/src/lib/i18n/en.json
index 383bb88..8671192 100644
--- a/src/web/src/lib/i18n/en.json
+++ b/src/web/src/lib/i18n/en.json
@@ -263,6 +263,7 @@
     }
   },
   "roles": {
+    "more": "Show more",
     "findPerson": "Find a person by name or staff ID",
     "noMatch": "No active person’s name or staff ID contains “{{search}}”.",
     "title": "Roles",
````

`src/web/src/lib/i18n/th.json`:

````diff
diff --git a/src/web/src/lib/i18n/th.json b/src/web/src/lib/i18n/th.json
index d59749e..9073727 100644
--- a/src/web/src/lib/i18n/th.json
+++ b/src/web/src/lib/i18n/th.json
@@ -261,6 +261,7 @@
     }
   },
   "roles": {
+    "more": "แสดงเพิ่ม",
     "findPerson": "ค้นหาบุคลากรด้วยชื่อหรือรหัสพนักงาน",
     "noMatch": "ไม่พบผู้ที่ใช้งานอยู่ซึ่งชื่อหรือรหัสพนักงานมี “{{search}}”",
     "title": "บทบาท",
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/rbac/ ./internal/httpapi/ ./cmd/vein-api/`;
in `src/web`: `pnpm format:check`, `pnpm lint`, `pnpm typecheck`,
`pnpm check:api`, `pnpm test`.

Expected: `ok` for each package; every web check passes.

- [ ] **Step 5: Commit**

```bash
git add src/server src/web/src
git commit -m "VEIN-NNN feat(roles): page the role assignments"
```

---

## Task 7: Load-test hospital scale in CI

**Delivers:** AC-75 in full, and this story's line in CI's coverage step
switched to `all` (the roadmap's rule for a plan's last ticket). **Files:** new
`src/server/internal/loadtest/hospital_test.go`, `load_test.go`,
`src/server/cmd/vein-api/hospital_story_line_test.go`;
`.github/workflows/ci.yml`; `src/server/README.md`, `src/deploy/README.md`.

`seed` builds the hospital through Vein's own stores (units, people,
roles, rosters, published) and SQL for listings, picks and history:
- 9 departments and 200 units;
- 5,000 staff, 20 shifts each per month, for two published months;
- the 50-person Surgery ward, with four sister wards whose open shifts its
  members see;
- every tenth shift released, the Surgery ward's approver with 120
  pending (more than two pages), every fifth listing elsewhere pending;
- six months of history, copied from the first month, with every tenth
  listing closed.

`now` is fixed (2026-10-31, Bangkok morning).

The test then times six reads through the API, each as its person:
- Open for me for November, as a member of the 50-person ward;
- the dashboard's six weeks;
- the first page of approvals, as that ward's approver;
- the first page of People;
- a People search;
- the first page of role assignments, as the Org Admin.

The last two go beyond the AC's list; they are cheap and guard AC-73's
reads too (open question 6).

- [ ] **Step 1: Write the load test**

`src/server/internal/loadtest/hospital_test.go` (new):

````go
package loadtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// The hospital AC-59 sizes Vein for (AC-75): 5,000 staff in 200 units.
const (
	staffCount  = 5000
	unitCount   = 200
	departments = 9  // under the root, each a trading boundary
	surgeryWard = 50 // the 50-person unit Open for me is timed in (AC-59)
	// surgeryWards is how many wards Surgery, the department of the
	// 50-person ward, has: the ward and four of about 26 people, whose
	// open shifts the ward's members see too.
	surgeryWards = 5
	// shiftsEach is how many shifts each person works in a month: every day
	// but every third, as TestAC59OpenForMeForAMonthTakesUnderASecond
	// rosters them.
	shiftsEach = 20
	// releaseEvery: every tenth shift of every roster is released, the busy
	// month of the AC-59 test, across the whole organisation.
	releaseEvery = 10
	// surgeryPending is how many of the 50-person ward's listings wait for
	// its approver, more than two pages; pendingEvery picks every fifth
	// listing of the other wards for theirs.
	surgeryPending = 120
	pendingEvery   = 5
	// historyMonths is how many months of past rosters the hospital has
	// kept, each a copy of the first month's, with every tenth shift's
	// listing closed: a read that grows with what is kept is timed
	// against them.
	historyMonths = 6
)

// months are the two published months: Open for me's month and the rest of
// the dashboard's six weeks.
var months = []roster.Month{{Year: 2026, Month: time.November}, {Year: 2026, Month: time.December}}

// now is when the load test's requests are made: the morning of the day
// before the first month, in Bangkok.
var now = time.Date(2026, time.October, 31, 2, 0, 0, 0, time.UTC)

// hospital is the seeded organisation, with the people the load test
// signs in as.
type hospital struct {
	org org.Org
	// member is an RN of the 50-person ward, who trades.
	member people.Person
	// approver approves at the 50-person ward and is a party to none of
	// its pending trades.
	approver people.Person
	// admin is the Org Admin, at the root, who manages everyone.
	admin people.Person
	// ward is the 50-person ward.
	ward string
}

// ward is one ward and its members, the first of whom approves there.
type ward struct {
	id      string
	members []people.Person
}

// seed builds the hospital in the organisation it creates on pool. It
// uses Vein's own stores for everything they check (units, people, roles,
// rosters), and SQL for the listings and picks, as
// TestAC59OpenForMeForAMonthTakesUnderASecond does.
func seed(t *testing.T, pool *db.AppPool) hospital {
	t.Helper()
	ctx := context.Background()
	start := time.Now()
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Load Hospital", Slug: "load"})
	if err != nil {
		t.Fatal(err)
	}
	h := hospital{org: o}
	in := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := db.InOrg(ctx, pool, o.ID, fn); err != nil {
			t.Fatal(err)
		}
	}

	// Units: the root, nine departments, each a trading boundary, and 190
	// wards: Surgery has five, the 50-person ward first; the others share
	// the rest.
	var depts []string
	var wardIDs [][]string
	in(func(tx pgx.Tx) error {
		wardsLeft := unitCount - 1 - departments - surgeryWards
		for d := range departments {
			u, err := org.AddUnit(ctx, tx, o.RootUnitID, fmt.Sprintf("Department %d", d+1))
			if err != nil {
				return err
			}
			if err := org.SetBoundary(ctx, tx, u.ID, true); err != nil {
				return err
			}
			depts = append(depts, u.ID)
			n := surgeryWards
			if d > 0 {
				n = wardsLeft / (departments - 1)
				if d <= wardsLeft%(departments-1) {
					n++
				}
			}
			var ids []string
			for w := range n {
				u, err := org.AddUnit(ctx, tx, depts[d], fmt.Sprintf("Ward %d-%d", d+1, w+1))
				if err != nil {
					return err
				}
				ids = append(ids, u.ID)
			}
			wardIDs = append(wardIDs, ids)
		}
		return nil
	})
	h.ward = wardIDs[0][0]

	// One track, three shift types of eight hours.
	var nursing track.Track
	var types []shifttype.Type
	in(func(tx pgx.Tx) error {
		var err error
		if nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"}); err != nil {
			return err
		}
		for _, f := range []shifttype.Fields{
			{Code: "M", Label: "Morning", Start: 7 * 60, Length: 8 * 60, Colour: "#2563eb"},
			{Code: "A", Label: "Afternoon", Start: 15 * 60, Length: 8 * 60, Colour: "#16a34a"},
			{Code: "N", Label: "Night", Start: 23 * 60, Length: 8 * 60, Colour: "#7c3aed"},
		} {
			f.TrackID = nursing.ID
			st, err := shifttype.Create(ctx, tx, f)
			if err != nil {
				return err
			}
			types = append(types, st)
		}
		return nil
	})

	// People: the Org Admin at the root, 50 in the first ward, the rest
	// shared by the other wards; each ward's first person is a Senior RN.
	var wards []ward
	var list []people.NewPerson
	var allWards []string
	for _, ids := range wardIDs {
		allWards = append(allWards, ids...)
	}
	list = append(list, people.NewPerson{StaffID: "S00000", Name: "Admin Somchai", TrackID: nursing.ID,
		RankID: nursing.Ranks[1].ID, HomeUnitID: o.RootUnitID})
	rest := staffCount - 1 - surgeryWard
	for i, id := range allWards {
		n := surgeryWard
		if i > 0 {
			n = rest / (len(allWards) - 1)
			if i <= rest%(len(allWards)-1) {
				n++
			}
		}
		for j := range n {
			rank := nursing.Ranks[0].ID
			if j == 0 {
				rank = nursing.Ranks[1].ID
			}
			list = append(list, people.NewPerson{StaffID: fmt.Sprintf("S%05d", len(list)), Name: fmt.Sprintf("Nurse %d-%d", i+1, j+1),
				TrackID: nursing.ID, RankID: rank, HomeUnitID: id})
		}
	}
	if len(list) != staffCount {
		t.Fatalf("seeded %d people, want %d", len(list), staffCount)
	}
	in(func(tx pgx.Tx) error {
		im, err := people.PlanImport(ctx, tx, list)
		if err != nil {
			return err
		}
		ids, err := people.ApplyImport(ctx, tx, im)
		if err != nil {
			return err
		}
		byWard := map[string]*ward{}
		for i, p := range list {
			person := people.Person{ID: ids[i], StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID,
				Active: true, HomeUnitID: p.HomeUnitID}
			if i == 0 {
				h.admin = person
				continue
			}
			w, ok := byWard[p.HomeUnitID]
			if !ok {
				wards = append(wards, ward{id: p.HomeUnitID})
				w = &wards[len(wards)-1]
				byWard[p.HomeUnitID] = w
			}
			w.members = append(w.members, person)
		}
		return nil
	})
	h.approver, h.member = wards[0].members[0], wards[0].members[1]

	// Roles: everyone trades at their ward, each ward's first person
	// approves there, each department's first ward's head approves at the
	// department too, and the admin is the Org Admin.
	in(func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, h.admin.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		var persons, units, roles []string
		for _, w := range wards {
			for i, p := range w.members {
				persons, units, roles = append(persons, p.ID), append(units, w.id), append(roles, string(rbac.Staff))
				if i == 0 {
					persons, units, roles = append(persons, p.ID), append(units, w.id), append(roles, string(rbac.Approver))
				}
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO role_assignments (person_id, unit_id, builtin_role)
			SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::text[])`, persons, units, roles)
		return err
	})

	// Rosters: both months of every ward, published, each person working
	// shiftsEach shifts a month in turn.
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	var tree *org.Tree
	in(func(tx pgx.Tx) error {
		tree, err = org.LoadTree(ctx, tx)
		return err
	})
	for _, w := range wards {
		in(func(tx pgx.Tx) error {
			for _, m := range months {
				r, _, err := roster.Ensure(ctx, tx, w.id, m)
				if err != nil {
					return err
				}
				var shifts []roster.NewShift
				for i, p := range w.members {
					worked := 0
					for day := 1; day <= m.Days() && worked < shiftsEach; day++ {
						if (day+i)%3 == 0 {
							continue
						}
						s, err := roster.Build(roster.Place{Tree: tree, UnitID: w.id, Month: m, Loc: loc}, m.Date(day), types[(day+i)%3], p, "")
						if err != nil {
							return err
						}
						shifts = append(shifts, s)
						worked++
					}
				}
				if _, err := roster.Add(ctx, tx, r, shifts); err != nil {
					return err
				}
				if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
					return err
				}
			}
			return nil
		})
	}

	// Listings: every tenth shift of every roster, released by its holder.
	// Picks: the 50-person ward's first surgeryPending listings, and every
	// fifth listing elsewhere, picked by the ward's next person, wait for
	// an approver.
	in(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by)
			SELECT id, 'release', holder_id FROM (
			    SELECT id, holder_id, row_number() OVER (PARTITION BY roster_id ORDER BY starts_at, holder_id) AS n FROM shifts) s
			WHERE n % $1 = 1`, releaseEvery); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			WITH ranked AS (
			    SELECT l.id, s.unit_id, s.holder_id,
			           row_number() OVER (PARTITION BY s.unit_id ORDER BY s.starts_at, l.id) AS n
			    FROM listings l JOIN shifts s ON s.id = l.shift_id),
			chosen AS (
			    SELECT r.id, (SELECT m.person_id FROM memberships m JOIN persons p ON p.id = m.person_id
			                  WHERE m.unit_id = r.unit_id AND m.person_id <> r.holder_id AND m.person_id <> $3
			                  ORDER BY p.staff_id LIMIT 1 OFFSET 1) AS requester
			    FROM ranked r
			    WHERE (r.unit_id = $1 AND r.n <= $2) OR (r.unit_id <> $1 AND r.n % $4 = 0)),
			requested AS (
			    INSERT INTO trade_requests (listing_id, requester_id, state)
			    SELECT id, requester, 'picked' FROM chosen
			    RETURNING id, listing_id)
			UPDATE listings l SET state = 'pending', picked_request_id = q.id
			FROM requested q WHERE l.id = q.listing_id`, h.ward, surgeryPending, h.approver.ID, pendingEvery)
		return err
	})
	// History: historyMonths months before the first, each a copy of it,
	// published, with every tenth shift's listing expired.
	in(func(tx pgx.Tx) error {
		first := months[0].First()
		if _, err := tx.Exec(ctx, `
			WITH made AS (
			    INSERT INTO rosters (unit_id, month, status, published_at)
			    SELECT r.unit_id, (r.month - make_interval(months => k))::date, 'published', now()
			    FROM rosters r CROSS JOIN generate_series(1, $2) AS k
			    WHERE r.month = $1
			    RETURNING id, unit_id, month)
			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, holder_id,
			                    rostered_holder_id, starts_at, ends_at)
			SELECT m.id, m.unit_id, m.month, s.shift_date + (m.month - s.month), s.shift_type_id, s.track_id, s.min_rank_id,
			       s.holder_id, s.holder_id, s.starts_at + (m.month - s.month) * interval '1 day',
			       s.ends_at + (m.month - s.month) * interval '1 day'
			FROM made m
			JOIN rosters r ON r.unit_id = m.unit_id AND r.month = $1
			JOIN shifts s ON s.roster_id = r.id`, first, historyMonths); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO listings (shift_id, kind, listed_by, state, closed_at)
			SELECT id, 'release', holder_id, 'expired', starts_at FROM (
			    SELECT s.id, s.holder_id, s.starts_at,
			           row_number() OVER (PARTITION BY s.roster_id ORDER BY s.starts_at, s.holder_id) AS n
			    FROM shifts s WHERE s.month < $1) x
			WHERE n % $2 = 1`, first, releaseEvery)
		return err
	})
	t.Logf("seeded %d staff in %d units, with %d months kept, in %v", staffCount, unitCount, historyMonths,
		time.Since(start).Round(time.Millisecond))
	return h
}
````

`src/server/internal/loadtest/load_test.go` (new):

````go
package loadtest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The limit AC-75 sets, and how it is measured: the median of samples
// sequential requests, after warmUps that fill the caches a running server
// has warm. The median keeps one slow sample on a shared runner, such as a
// garbage collection or a noisy neighbour, from failing the test, while a
// read that is slow every time still does; the limit itself is never
// padded.
const (
	limit   = time.Second
	warmUps = 2
	samples = 9
)

// hasher is a fast password hasher: sign-in is not what is timed.
var hasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

// read is one read AC-75 times, as the app makes it, by whom, and the most
// statements it may run: a cap that fails the test the day a change makes
// the read grow with the data, whatever the runner's speed.
type read struct {
	name, path    string
	who           func(h hospital) person
	maxStatements int64
}

// person is someone the test signs in as.
type person struct{ id, staffID string }

var reads = []read{
	{"Open for me for a month in the 50-person unit, with rule results (AC-59)",
		"/api/v1/open-shifts?from=2026-11-01&to=2026-11-30", func(h hospital) person { return h.memberAt() }, 30},
	{"the dashboard's open shifts: six weeks from today",
		"/api/v1/open-shifts?from=2026-10-31&to=2026-12-11", func(h hospital) person { return h.memberAt() }, 30},
	{"the first page of the approvals queue (AC-72)",
		"/api/v1/approvals", func(h hospital) person { return h.approverAt() }, 20},
	{"the first page of People (AC-73)",
		"/api/v1/people", func(h hospital) person { return h.adminAt() }, 15},
	{"a search of People on the server (AC-73)",
		"/api/v1/people?q=" + url.QueryEscape("nurse 17-"), func(h hospital) person { return h.adminAt() }, 15},
	{"the first page of the role assignments (AC-73)",
		"/api/v1/role-assignments", func(h hospital) person { return h.adminAt() }, 15},
}

func (h hospital) memberAt() person   { return person{h.member.ID, h.member.StaffID} }
func (h hospital) approverAt() person { return person{h.approver.ID, h.approver.StaffID} }
func (h hospital) adminAt() person    { return person{h.admin.ID, h.admin.StaffID} }

// countKey is the context key under which a request carries its count of
// statements.
type countKey struct{}

// statements counts the statements of each request whose context carries
// a count.
type statements struct{}

func (statements) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	if n, ok := ctx.Value(countKey{}).(*atomic.Int64); ok {
		n.Add(1)
	}
	return ctx
}

func (statements) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// AC-75: in an organisation of 5,000 staff and 200 units, Open for me for
// a month in a 50-person unit with rule results, the dashboard's open
// shifts, and the first pages of the approvals queue and of People each
// answer in under a second, within their statement caps. It runs only with
// VEIN_LOAD_TEST set, as CI's load step runs it: without -race, in a
// scratch database of its own.
func TestAC75LoadAtHospitalScale(t *testing.T) {
	if os.Getenv("VEIN_LOAD_TEST") == "" {
		t.Skip("set VEIN_LOAD_TEST=1 to run the load test")
	}
	ctx := context.Background()
	owner := testdb.Scratch(t)
	pool := appPool(t, owner)
	h := seed(t, pool)
	// Fresh statistics, as autovacuum keeps them on a running server.
	if _, err := owner.Exec(ctx, "VACUUM ANALYZE"); err != nil {
		t.Fatal(err)
	}
	api := httpapi.NewServer(httpapi.Deps{Pool: pool, BaseDomain: "vein.test", Hasher: hasher,
		Now: func() time.Time { return now }})
	var last atomic.Int64 // the statements of the last request served
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := &atomic.Int64{}
		api.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), countKey{}, n)))
		last.Store(n.Load())
	}))
	t.Cleanup(srv.Close)
	b := browser{t: t, srv: srv, host: h.org.Slug + ".vein.test"}
	signedIn := map[string]*browser{}
	for _, r := range reads {
		p := r.who(h)
		c, ok := signedIn[p.id]
		if !ok {
			c = b.signIn(pool, h, p)
			signedIn[p.id] = c
		}
		t.Run("AC-75/"+r.name, func(t *testing.T) {
			for range warmUps {
				c.get(t, r.path)
			}
			times := make([]time.Duration, 0, samples)
			for range samples {
				times = append(times, c.get(t, r.path))
			}
			slices.Sort(times)
			median, n := times[samples/2], last.Load()
			t.Logf("median %v (min %v, max %v), %d statements: %.1f× under the limit",
				median.Round(time.Millisecond), times[0].Round(time.Millisecond), times[samples-1].Round(time.Millisecond),
				n, float64(limit)/float64(median))
			if median >= limit {
				t.Errorf("median %v, want under %v", median, limit)
			}
			if n > r.maxStatements {
				t.Errorf("%d statements, want at most %d", n, r.maxStatements)
			}
		})
	}
}

// appPool returns a pool of the application role on owner's database, with
// each request's statements counted.
func appPool(t *testing.T, owner *pgxpool.Pool) *db.AppPool {
	t.Helper()
	u, err := url.Parse(owner.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("vein_app", "vein_app")
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = statements{}
	pool, err := db.OpenAppConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// browser sends requests to the test server as one organisation's host,
// keeping the cookies it sets, whatever their names.
type browser struct {
	t       *testing.T
	srv     *httptest.Server
	host    string
	cookies []*http.Cookie
}

// do sends a request and returns how long the answer took, failing the
// test on any status but 200.
func (b *browser) do(t *testing.T, method, path, body string) time.Duration {
	t.Helper()
	req, err := http.NewRequest(method, b.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = b.host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", "http://"+b.host)
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	start := time.Now()
	resp, err := b.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s = %d %s", method, path, resp.StatusCode, raw)
	}
	for _, c := range resp.Cookies() {
		b.cookies = slices.DeleteFunc(b.cookies, func(o *http.Cookie) bool { return o.Name == c.Name })
		b.cookies = append(b.cookies, c)
	}
	return took
}

// get times a GET of path.
func (b *browser) get(t *testing.T, path string) time.Duration {
	t.Helper()
	return b.do(t, http.MethodGet, path, "")
}

// signIn returns a browser of its own signed in as p, with a one-time code
// and then a password, as a person first signs in.
func (b browser) signIn(pool *db.AppPool, h hospital, p person) *browser {
	b.t.Helper()
	ctx := context.Background()
	var code string
	if err := db.InOrg(ctx, pool, h.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(ctx, tx, hasher, p.id, now)
		return err
	}); err != nil {
		b.t.Fatal(err)
	}
	c := &browser{t: b.t, srv: b.srv, host: b.host}
	body, err := json.Marshal(map[string]string{"staffId": p.staffID, "code": code})
	if err != nil {
		b.t.Fatal(err)
	}
	c.do(b.t, http.MethodPost, "/api/v1/session/code", string(body))
	c.do(b.t, http.MethodPut, "/api/v1/session/password", `{"password":"correct horse 1"}`)
	return c
}
````

- [ ] **Step 2: Run it on the tree before Tasks 1 to 6, and see it fail**

This step is for the record; the ticket starts after Task 6. On
`095eff6`, from `src/server`:

```bash
VEIN_LOAD_TEST=1 go test -count=1 -v -run '^TestAC75' ./internal/loadtest/
```

Expected (measured without the history, before the queue's rewrite):
Open for me median 2.374 s in 412 statements, the dashboard 3.346 s in
568, approvals 450 ms in 610: the first two fail the limit, all three
their caps. After Task 6 it passes (Step 4).

- [ ] **Step 3: Run it in CI, and check the story whole there**

The Go step leaves `TestAC75` out, and a step of its own runs it without
`-race`, failing on a skip and writing `test-results/load.json`. Task 1
gave CI's `AC coverage` step this story's line in the `done` form; as the
plan's last ticket, this one switches it to `all`, so every AC of the
story must have a passing test, as VEIN-139 and VEIN-144 did for their
stories. The step's `coverage` function reads a fixed list of results and
`TestVEIN069…` wants every coverage call in the one shape
`coverage done|all docs/stories/<file>.md || status=1`, so the load
test's results are added inside the function, for this story only: no
other story's check fails for want of `load.json`, and the VEIN-132
scratch-repository tests, which drop this story's line
(`scratchStepScript`) and write only the four other result files, are
unchanged. The pin, like VEIN-144's:

`src/server/cmd/vein-api/hospital_story_line_test.go` (new):

````go
package main

import (
	"regexp"
	"strings"
	"testing"
)

// VEIN-151: the hospital-scale plan's last ticket checks its story whole
// in CI: one "coverage all" line for it, no "coverage done" line left, and
// the load test's results among what that line reads (AC-75).
func TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	const story = `docs/stories/2026-10-18-hospital-scale\.md`
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("VEIN-151/%d coverage all lines for the hospital-scale story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("VEIN-151/the hospital-scale story still has a coverage done line")
	}
	if !strings.Contains(coverageStepScript(t), `--results "$PWD/test-results/load.json"`) {
		t.Error("VEIN-151/the AC coverage step does not read the load test's results")
	}
}
````

It fails until the step changes
(`go test -count=1 -run VEIN151 ./cmd/vein-api/`, from the re-check, on
Task 1's form of the step):

```
hospital_story_line_test.go:16: VEIN-151/0 coverage all lines for the hospital-scale story, want 1
hospital_story_line_test.go:19: VEIN-151/the hospital-scale story still has a coverage done line
hospital_story_line_test.go:22: VEIN-151/the AC coverage step does not read the load test's results
```

`.github/workflows/ci.yml`:

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -72,9 +72,10 @@ jobs:
         run: |
           mkdir -p ../../test-results
           status=0
-          # install.sh's tests need root: the next step runs them, so they
-          # are left out here rather than recorded as skipped.
-          go test -race -count=1 -json ./... -skip '^TestAC60InstallSh' > ../../test-results/go.json || status=$?
+          # install.sh's tests need root, and the load test a runner of its
+          # own: the next steps run them, so they are left out here rather
+          # than recorded as skipped.
+          go test -race -count=1 -json ./... -skip '^(TestAC60InstallSh|TestAC75)' > ../../test-results/go.json || status=$?
           # Print the output of every failed test and package, as go test
           # would, and every build error, which has no package.
           jq -js '[.[] | select(.Action == "fail") | [.Package, .Test]] as $failed
@@ -97,6 +98,25 @@ jobs:
           if grep -q -- '--- SKIP' "$out"; then echo "::error::an install.sh test skipped"; exit 1; fi
           if ! grep -q '^--- PASS: TestAC60InstallSh' "$out"; then echo "::error::no install.sh test ran"; exit 1; fi
           go tool test2json -p github.com/ChanatpakornS/Vein/src/server/cmd/vein-api < "$out" > ../../test-results/install-sh.json
+      - name: Go load test at hospital scale (AC-75)
+        # 5,000 staff in 200 units, with six months kept, seeded into a
+        # scratch database; each read must answer in under a second, the
+        # median of nine after two warm-ups, within its statement cap.
+        # Without -race, which would time the race detector rather than
+        # Vein. The step above leaves the test out; here a skip fails the
+        # step. The verbose output, with each read's margin, becomes JSON
+        # for the AC coverage step.
+        working-directory: src/server
+        env:
+          VEIN_LOAD_TEST: '1'
+        run: |
+          out=../../test-results/load.txt
+          if go test -count=1 -v -run '^TestAC75' ./internal/loadtest/ > "$out" 2>&1; then status=0; else status=$?; fi
+          cat "$out"
+          if [ "$status" -ne 0 ]; then exit "$status"; fi
+          if grep -q -- '--- SKIP' "$out"; then echo "::error::the load test skipped"; exit 1; fi
+          if ! grep -q '^--- PASS: TestAC75' "$out"; then echo "::error::the load test did not run"; exit 1; fi
+          go tool test2json -p github.com/ChanatpakornS/Vein/src/server/internal/loadtest < "$out" > ../../test-results/load.json
 
       - name: Web dependencies
         working-directory: src/web
@@ -158,6 +178,11 @@ jobs:
               done <<< "$finished"
               if [ $# -eq 0 ]; then echo "::error::no done ticket of $story found in docs/ticket"; return 1; fi
             fi
+            # The load test's results only the hospital-scale story reads
+            # (AC-75): no other story's check fails for want of them.
+            if [ "$story" = docs/stories/2026-10-18-hospital-scale.md ]; then
+              set -- "$@" --results "$PWD/test-results/load.json"
+            fi
             python3 .claude/scripts/ac_coverage.py --story "$story" \
               --results "$PWD/test-results/go.json" \
               --results "$PWD/test-results/install-sh.json" \
@@ -174,7 +199,7 @@ jobs:
           coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
           coverage all docs/stories/2026-10-18-security-hardening.md || status=1
-          coverage done docs/stories/2026-10-18-hospital-scale.md || status=1
+          coverage all docs/stories/2026-10-18-hospital-scale.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

`src/deploy/README.md`:

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 0097d69..680e450 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -153,6 +153,11 @@ runs by hand:
    `test-results/go.json`, with the output of every failed test and every
    build error printed; then the tests of `install.sh` again, as root
    (`sudo`), since they skip unless root: there a skip fails the run;
+   then the load test at hospital scale (AC-75,
+   [`src/server/README.md`](../server/README.md#load-test)), on its own and
+   without `-race`, with `VEIN_LOAD_TEST=1`: there too a skip fails the
+   run, and its results go to `test-results/load.json`, which only the
+   hospital-scale story's coverage check reads;
 3. `pnpm install --frozen-lockfile`, then `format:check`, `lint`,
    `typecheck`, `check:api`, `test:json` and `build`;
 4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
````

`src/server/README.md`:

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 8d42cd6..2179d0e 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -313,6 +313,22 @@ PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -c 'DROP DATABASE IF
 
 With Docker, `docker compose down -v` resets everything.
 
+### Load test
+
+`internal/loadtest` holds AC-75's load test, which CI runs in a step of
+its own: it seeds an organisation of 5,000 staff in 200 units, with two
+published months and six kept, into a scratch database, and times Open
+for me, the dashboard's open shifts and the first pages of the approvals
+queue, People and the role assignments through the API. Each read's
+median of nine, after two warm-ups, must be under a second, and its
+statements within the read's cap. It skips unless `VEIN_LOAD_TEST` is
+set, and takes a minute or two; run it without `-race`, which would time
+the race detector rather than Vein:
+
+```sh
+VEIN_LOAD_TEST=1 go test -count=1 -v -run '^TestAC75' ./internal/loadtest/
+```
+
 ## Layout
 
 | Path | Holds |
@@ -341,6 +357,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/config` | Reading settings from a YAML file and an env file under the environment (see [Settings in a YAML file](#settings-in-a-yaml-file)) |
 | `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
+| `internal/loadtest` | AC-75's load test at hospital scale (see [Load test](#load-test)): tests only |
 | `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |
 
 ## Tenancy rules
````

- [ ] **Step 4: Run it and see it pass**

Run, from `src/server`:

```bash
VEIN_LOAD_TEST=1 go test -count=1 -v -run '^TestAC75' ./internal/loadtest/
go test -count=1 -run 'VEIN069|VEIN132|VEIN139|VEIN144|VEIN151' ./cmd/vein-api/
```

Expected: `--- PASS: TestAC75LoadAtHospitalScale`, with each read's line,
such as `median 95ms (min 86ms, max 106ms), 21 statements: 10.6× under
the limit`; `ok` for `cmd/vein-api`. Then the whole module as
`developer.md` step 5 says, and this story's coverage:

```bash
go test -count=1 -json ./... -skip '^(TestAC60InstallSh|TestAC75)' > /tmp/go.json
VEIN_LOAD_TEST=1 go test -count=1 -json -run '^TestAC75' ./internal/loadtest/ > /tmp/load.json
cd ../web && pnpm test:json && cd ../..
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-18-hospital-scale.md \
  --results /tmp/go.json --results /tmp/load.json --results src/web/test-results/vitest.json --check
```

Expected: AC-72 to AC-75 `pass`, `Check: PASS`.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/loadtest src/server/cmd/vein-api/hospital_story_line_test.go .github/workflows/ci.yml src/server/README.md src/deploy/README.md
git commit -m "VEIN-NNN test(server): load-test hospital scale in CI"
```

---

## AC coverage

| AC | Finished by | Proved by |
|---|---|---|
| AC-72 | Task 4 | `internal/trade`: `TestAC72TheApprovalsQueueComesAPageAtATime` (4); `internal/httpapi`: `TestAC72TheApprovalsQueueIsPagedOverTheAPI` (3); web: `Approvals.test.tsx` 'AC-72 a paged approvals queue', `home/ApprovalsLink.test.tsx`; timed in `TestAC75…` |
| AC-73 | Task 6 (Task 5 delivers People) | `internal/people`: `TestAC73PeopleComeAPageAtATimeAndAreSearched` (3); `internal/httpapi`: `TestAC73ThePeopleListIsPagedAndSearchedOverTheAPI` (4), `TestAC73TheRoleAssignmentListIsPagedOverTheAPI`; `internal/rbac`: `TestAC73AssignmentsComeAPageAtATime` (2); web: `PeopleScreen.test.tsx` 'AC-73 a paged, searched people list', `RolesScreen.test.tsx` 'AC-73 finding the person to give a role', 'AC-73 paged role assignments'; timed in `TestAC75…` |
| AC-74 | Task 2 (Task 1 enables) | `internal/trade`: `TestAC74ReviewReadsTheRequestersInAFixedNumberOfStatements` (2); `internal/httpapi`: `TestAC74ATradeReadsItsRequestersInAFixedNumberOfStatements` (2) |
| AC-75 | Task 7 (Tasks 1 to 6 make it pass) | `internal/loadtest`: `TestAC75LoadAtHospitalScale` (6 reads), in CI's load step |

## Not in this plan

- **`trade.Candidates`, the people an approver may reassign a pick to
  (AC-40),** still reads every eligible person and checks each. It is not
  among AC-75's reads; at hospital scale it is the next N+1 to fix, in a
  ticket of its own.
- **A trigram index for People's search:** 10 ms at 5,000 people without
  one; it needs `pg_trgm` and a migration.
- **Paging the other lists** (units, shift types, the audit log, which
  M1 already pages by time): none grows with the staff the way AC-73's do.
- **A total count of the approvals queue** (D11).
- **Playwright e2e for paging:** Vitest covers the screens; the e2e
  phone test only gets the new People shape.
- **Plan 4's journeys (cross-plan note):** Plan 4 (test suite upkeep)
  rewrites the `cmd/vein-api` journeys, whose people lookup read
  `GET /api/v1/people` as a bare array. After Task 5, `GET /people`
  answers an object, `{"people": [...], "next": "<cursor>"}`, at most
  `?limit=` people (50 by default, 1 to 100) by staff ID, with `next`
  absent on the last page, `?after=<next>` for the page after, and `?q=`
  to search name or staff ID; `GET /role-assignments` likewise answers
  `{"assignments": [...], "next"}` after Task 6. Task 5 changes the
  journeys to read the first page as `{"people": [...]}` (`journeyPeople`
  in `trade_journey_test.go`; their few people fit on it), so Plan 4's
  re-check must adopt that shape, not the array, and page with `next` or
  search with `?q=` if a journey ever holds more than one page.

## Open questions

1. **Six months of history in the load test, about 35 s of CI time?**
   Without it, the first version of the approvals query passed here at
   450 ms and took 561 ms once history was kept: a read that grows with
   history would pass CI and slow down in production. **Recommended:**
   keep six months (a pilot keeps at least that).
2. **Is the median of nine under 1 s, with statement caps, an honest
   guard on a shared runner?** The 1 s is the AC's and is never padded.
   The median lets one or two stalls of nine pass; a read slow every time
   fails. The caps (30, 30, 20, 15, 15, 15; measured 21, 22, 13, 8, 8, 8)
   catch growth whatever the runner's speed. Here, under parallel load,
   the slowest read had 8× margin; a GitHub runner is perhaps 2× slower.
   **Recommended:** keep; each run logs its margin, so a shrinking one is
   seen before it fails. If CI flakes, look at the margins before
   changing anything, and never raise the limit.
3. **AC-72: "added between pages … neither repeated nor skipped".** A
   listing added after the cursor appears on a later page. One added
   before the cursor, sooner than what the approver has paged past,
   appears on the next refresh or fresh first page, not in the pages
   already shown: a keyset cannot insert into a page already read.
   **Recommended:** accept; the screen refetches from the first page after
   every decision, so it shows up within the approver's next action.
4. **Page size 50, `?limit=` up to 100?** **Recommended:** yes (D2).
5. **The home link says "Approvals (50+ waiting)" past one page, not the
   total.** **Recommended:** accept (D11); a total is a `COUNT` over the
   queue with routing in Go, which is what paging avoids.
6. **The role assignments and a People search are timed too, beyond
   AC-75's list.** They cost about 0.3 s of CI. **Recommended:** keep:
   AC-73's reads are guarded at scale for the same cost.
7. **`trade.Candidates` (AC-40 reassign) reads every eligible person.**
   **Recommended:** a follow-up ticket outside this story (Not in this
   plan).
8. **Roles' person picker becomes a find box (type to search, the first
   page of matches), not a select of everyone.** **Recommended:** accept;
   a select of 5,000 people is unusable, and the box finds by name or
   staff ID.
9. ~~**CI's coverage step depends on Plan 2's restructure**~~ Resolved at
   the re-check of 2026-10-19: VEIN-132 made each story's check a
   `coverage done|all` line; Task 1 adds this story's `done` line and
   Task 7 switches it to `all` and reads `load.json` for it.

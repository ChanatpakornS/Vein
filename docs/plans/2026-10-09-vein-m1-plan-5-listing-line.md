# Vein M1 Plan 5 — Listing Views and LINE Link Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-052. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** a staff member browses their published shifts in Thai, with
Buddhist-era dates, on a phone. The dashboard lists their next seven days
(AC-18); the calendar shows each day of the month with the badges of their
shifts, and tapping a day opens that day's vein list (AC-19). The vein
list has the tabs Mine and My unit's roster, and each row shows the type
badge, the times, the unit, the holder or "Vacancy", and the status
(AC-20). A shift opens to its unit path, date, type and times, track and
minimum rank, holder, status and history (AC-21). A person without LINE
linked gets their notices in the app, with a banner that prompts them to
link LINE wherever the hospital can link it (AC-10). Every staff screen
fits a 360 px phone without sideways scrolling (AC-12) and shows Thai
dates with the พ.ศ. year (AC-11). The Stage 2 parts — Open for me, open
shifts, trades, approvals and on-top amounts — are Plan 8's.

**Architecture:**
- **Server first, then screens.** Tasks 1–4 add three read-only routes,
  each in the route table with its access and its contract in
  `openapi.json`, and one field on the session. Tasks 5–9 add the screens
  in the order that keeps every link pointing at a page that exists:
  detail, then list, then calendar, then dashboard, then the LINE banner.
  Task 10 drives the journey through the real server and database; Task 11
  checks the built pages in a real browser at 360 px.
- **Only published shifts.** The listing views read shifts of published
  rosters only (`roster.HeldBy`, `roster.OnDay`). A Draft's shift opens
  only to whoever manages its roster (Plan 4, D14); to anyone else it does
  not exist (404).
- **Three routes, all `member`:**
  - `GET /api/v1/my-shifts?from=&to=` is the caller's own shifts, of any
    unit, over at most 42 days;
  - `GET /api/v1/unit-shifts?date=` is every shift of the caller's units on
    one day;
  - `GET /api/v1/shifts/{id}` is one shift with its history.

  All three answer the organisation's time zone with the shifts, as Plan 4
  did, and give the holder by name.
- **History is the audit log, read back.** `audit.About` reads a target's
  events; migration 0017 indexes `audit_events` by target. A shift's
  history is its own events plus its roster's publishing, with the
  actors' names and the holder given by name.
- **The status is Stage 1's:** `rostered`, `traded` (a holder other than
  the rostered one) or `vacancy` (no holder). Plan 8 adds listed, pending
  and on-top.
- **LINE:** the session gains `lineAvailable`, true when the organisation
  or the server has a LINE channel. The banner shows to a person without
  LINE linked only where it is true. Sending messages through LINE is Plan
  9's.
- **The app:**
  - `/` lists the next seven days;
  - `/calendar?month=`;
  - `/shifts?date=&tab=`;
  - `/shifts/detail?id=`.

  A static export has no dynamic segments, so IDs and dates go in the
  query string through `useQueryParams` (`useSearchParams` and
  `router.replace`, under Suspense). Hooks live in `src/api/veins.ts`.
  "Today" and "this month" come from the organisation's zone, not the
  browser's.

**Tech stack:** as Plan 4: Go 1.25, pgx v5 and PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next,
Tailwind 4 and Vitest. The one new package is **`@playwright/test` 1.56.1,
a devDependency, for Task 11 only**. The roadmap names Playwright for
end-to-end tests from Plan 5. The user must approve it: see open question
1. Without it, Task 11 falls back to a manual check, and AC-12 stays
partial. No Go package is added, and no URL-state library: nuqs was not
approved.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-10 to AC-12, AC-18 to AC-21; AC-57 for every date).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Plan 4, whose conventions this plan keeps:
  [`2026-10-09-vein-m1-plan-4-roster.md`](2026-10-09-vein-m1-plan-4-roster.md).
- The gate waiver: [`docs/raw/2026-10-04-m1-gate-waiver.md`](../raw/2026-10-04-m1-gate-waiver.md).
- `src/server/README.md`: its tenancy rules bind migration 0017, and its
  API rules bind every handler.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md` and
  `.claude/skills/typescript-standards/SKILL.md`.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says, or `VEIN_TEST_ADMIN_URL` and
  `VEIN_TEST_APP_URL`.
- A test that proves an AC carries its id:
  - in Go, `TestAC18…` or a subtest `AC-18/…`;
  - in Vitest or Playwright, a `describe` or test title containing `AC-18`.
- No test depends on today's date:
  - server tests take the month after now in Bangkok;
  - web tests use the roster fixture's November 2026 as plain data;
  - the tests of "today" fake only `Date` (`vi.useFakeTimers({ toFake: ['Date'] })`).

  No test waits on a timer; tests wait for what the screen shows.
- Every migration is a new file with its pin in `migrationPins`. The pin
  below is of the file exactly as this plan gives it.
- These routes are all `member`, so none needs a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403`.
- Every error code has a text in `th.json` and `en.json`;
  `TestEveryErrorCodeHasATextInBothLanguages` fails otherwise.
- A task that changes `openapi.json` regenerates the app's types with
  `pnpm gen:api` and commits `src/web/src/api/schema.ts` with them, so
  `pnpm check:api` passes after every task. The generated file is not
  shown here.
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
- Shift details that name staff (`useVein`, `useUnitShifts`) are kept in
  no client cache longer than a screen shows them (`gcTime: 0`).
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was compiled and run in a
throwaway copy of the repository at VEIN-052's state, task by task, on
PostgreSQL with a scratch database.
- **Go:** after each of Tasks 1–4, `gofmt -l`, `go vet ./...` and the
  task's packages passed. The whole Go suite passed with `-race` after
  Tasks 4 and 10.
- **Web:** after each of Tasks 5–9 and 11, `pnpm format:check`, `lint`,
  `typecheck`, `test`, `build` and `check:api` passed. Vitest ran 487
  tests at VEIN-052 and 514 after Task 9.
- **Playwright:** Task 11's tests passed against the build in Chromium
  1194 (`PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers`). That run used the
  machine's global Playwright 1.56.1 through a local stand-in for
  `@playwright/test`, because the package is not yet approved. Installing
  the package from the registry, and the lockfile that writes, are
  **unverified**.
- **Coverage:** `ac_coverage.py` counted the AC tests listed under Spec
  coverage.
- The diffs were taken from that copy's commits. Applying this
  document's blocks in order to a fresh clone at VEIN-052 (new files
  written, diffs through `git apply`, then `pnpm gen:api`) reproduced the
  verified tree exactly. The failing runs of each
  red step were not recorded; the expected failures are the compile and
  import errors that the missing names cause.

---

## Decisions

Under the gate waiver of 2026-10-04, the orchestrator adopts the
recommended answer of each decision and records it.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | What do the listing views show? | **Shifts of published rosters only.** A Draft's shift opens only to its Roster Managers; to anyone else it is 404 (Task 3). | AC-14: publishing is what makes shifts visible; Plan 4 D14. |
| D2 | On which day is a night shift? | **Its start date** (`shift_date`), on the calendar, in the list and on the dashboard; the end shows "(next day)". | That is how the roster and its import name it; one shift appears once. |
| D3 | What status does Stage 1 show? | **`rostered`, `traded` or `vacancy`**, worked out from the holder and the rostered holder. | AC-20 and AC-21 ask for a status; listings, requests and approvals are Plan 8's states. |
| D4 | What about on-top amounts and "Open for me"? | **Not in this plan.** There is no field in the contract and no tab until Plan 8 creates listings. | AC-20 and AC-21 name them for Stage 2; the roadmap gives the Stage 2 parts of AC-18 to AC-20 to Plan 8. AC-21's on-top amount follows them. |
| D5 | Who sees a shift's history, and in what form? | **Anyone who can see the shift**, with the actors' names and the holder shown by name; only the shift's own events and its roster's publishing. | AC-21 lists history for "a person"; the events read are already visible to that person as the shift itself. Open question 2. |
| D6 | Which shifts may a person see? | **Their own shifts** (any unit), **every published shift of their units** (home or secondary), and whatever `rosterAccess` already allows for managers and viewers; anything else is 404, never 403. | AC-20's My unit's roster; 404 does not confirm that an ID exists (AC-58). |
| D7 | How long a range may `my-shifts` read? | **At most 42 days** (six weeks), 422 `range_invalid` otherwise. | One calendar month or one week; it bounds the query. |
| D8 | When does a week start? | **On Sunday**, as Thai wall calendars do. | Open question 3. |
| D9 | Where is "today"? | **In the organisation's zone**, for the dashboard's seven days, the list's default day and the calendar's default month. | AC-57: a phone abroad or with a wrong zone must not shift the days. |
| D10 | Where does URL state live? | **`useQueryParams`**, over `useSearchParams` and `router.replace`; `useRosterParams` becomes a thin wrapper of it, and the TypeScript standards say so instead of naming nuqs. | nuqs was not approved (VEIN-048 already went without it). |
| D11 | When does the LINE banner show? | **To a person without LINE linked, where `lineAvailable` is true**, inside the notices on home. | AC-10; a prompt that leads to "LINE is not set up here" helps nobody. Open question 4. |
| D12 | How does every unread notice become reachable? | **The list puts unread notices first**, then the newest; the cut at 50 stays. Marking a page read brings the next unread into view. | VEIN-051's follow-up: with unread first, the newest 50 always includes an unread notice while there is one. Open question 5. |
| D13 | How is AC-12 proved? | **A Playwright test on the built export at 360 px**, with the API mocked in the browser, so it needs no server or database. | jsdom has no layout; the roadmap names Playwright from Plan 5. Open question 1. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| VEIN-051 | Unread notices beyond the newest 50 could not be reached: the list now orders unread first, and the text says that more will show | 4, 9 |
| VEIN-048 / Plan 4 D11 | nuqs was not approved: `useQueryParams` is the one URL-state helper, `useRosterParams` wraps it, and the TypeScript standards line is corrected | 6 |
| Plan 4, Task 8 | `NextDay` moves out of `RosterScreen` into `components/`, shared with the listing views | 5 |
| Plan 4, "Not in this plan" | "Plan 5: the dashboard, calendar and list views of a person's shifts across units, and their Buddhist-era dates elsewhere in the app" | 5–8 |
| Found in system design | Reading the audit log by target needed an index | 3 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size |
|---|---|---|---|---|
| 1 | List a person's own shifts over the API | AC-18, AC-19 (screens → 7, 8) | VEIN-052 | M |
| 2 | List a day's shifts of the person's units over the API | AC-20 (screen → 6; Open for me, on-top → Plan 8) | 1 | S |
| 3 | Open a shift with its history over the API | AC-21 (screen → 5; on-top → Plan 8) | 2 | M |
| 4 | Say whether LINE can be linked, and list unread notices first | AC-10 (banner → 9; LINE delivery → Plan 9) | 3 | S |
| 5 | Open a shift's detail in the browser | AC-21 finished for Stage 1; AC-11, AC-57 for the screen | 4 | M |
| 6 | Show a day's vein list | AC-20 finished for Stage 1; AC-11, AC-57 for the screen | 5 | M |
| 7 | Show the calendar | AC-19 finished for Stage 1; AC-11, AC-57 for the screen | 6 | M |
| 8 | List the next seven days on the dashboard | AC-18 finished for Stage 1 | 7 | S |
| 9 | Prompt to link LINE, and reach every unread notice | AC-10 finished in-app (LINE delivery → Plan 9) | 8 | S |
| 10 | Prove the listing journey end to end | AC-10, AC-18 to AC-21 end to end | 9 | S |
| 11 | Check the staff screens on a 360 px phone | AC-12, AC-11 in a real browser | 10; open question 1 | S |

The tickets run one at a time, in this order, for three reasons:
- Each server task extends `routes.go`, `openapi.json` and `veins.go`, as
  the task before left them.
- Each web task extends `src/api/veins.ts` and the text files.
- The screens link to one another only in the order they are built.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/roster/views.go` | Published shifts held by a person, or of units on a day, with the holder's name | 1, 2 |
| `src/server/internal/httpapi/veins.go` | The three listing routes and who may see a shift | 1–3 |
| `src/server/internal/db/migrations/0017_audit_targets.sql`, `internal/audit/read.go` | Reading a target's events | 3 |
| `src/server/internal/httpapi/line.go`, `routes.go` | `lineAvailable` on the session | 4 |
| `src/server/internal/notice/notice.go`, `internal/httpapi/notices.go` | Unread notices first | 4 |
| `src/server/internal/httpapi/routes.go`, `errors.go`, `openapi.json` | Each task's routes, error code and contract | 1–4 |
| `src/web/src/api/veins.ts` | The listing views' hooks and links | 5, 6 |
| `src/web/src/components/ShiftBadge.tsx`, `ShiftTimes.tsx`, `NextDay.tsx`, `VeinRow.tsx` | A shift's badge, times and row | 5, 6 |
| `src/web/src/screens/VeinDetailScreen.tsx`, `app/(member)/shifts/detail/page.tsx` | The vein detail | 5 |
| `src/web/src/screens/useQueryParams.ts`, `useRosterParams.ts` | URL state | 6 |
| `src/web/src/screens/VeinListScreen.tsx`, `app/(member)/shifts/page.tsx` | The vein list | 6 |
| `src/web/src/i18n/format.ts` | Days in the organisation's zone; long Thai dates | 6 |
| `src/web/src/screens/CalendarScreen.tsx`, `app/(member)/calendar/page.tsx` | The calendar | 7 |
| `src/web/src/components/NextWeek.tsx`, `src/web/src/screens/HomeScreen.tsx` | The dashboard's seven days | 8 |
| `src/web/src/components/LineBanner.tsx`, `Notices.tsx` | The LINE prompt in the notices | 9 |
| `src/web/src/i18n/th.json`, `en.json` | Texts and error codes | 1, 5–9 |
| `src/web/src/test/veins.ts`, `session.ts` | Fixtures | 4, 5, 8 |
| `src/server/cmd/vein-api/listing_journey_test.go`, `src/server/README.md` | The end-to-end proof and the server docs | 10 |
| `src/web/playwright.config.ts`, `src/web/e2e/`, `src/web/package.json`, `src/web/README.md` | The 360 px browser check and the web docs | 11 |
| `.claude/skills/typescript-standards/SKILL.md` | URL state without nuqs | 6 |

---

### Task 1: List a person's own shifts over the API (AC-18, AC-19 in part)

The data behind the dashboard and the calendar: the caller's own shifts in
published rosters, of any unit, between two dates.

- **`roster.HeldBy`** reads the shifts a person holds now in published
  rosters, between two dates inclusive, with the holder's name, ordered by
  start. `roster.Listed` is a `Shift` with `HolderName`. `ParseDate`
  accepts only `YYYY-MM-DD` in 2000–2099.
- **`GET /api/v1/my-shifts?from=&to=`** (`member`) answers
  `{timeZone, shifts}`. `to` before `from`, or a range over 42 days, is
  422 `range_invalid` with `maxDays`; a malformed date is 422
  `date_invalid`, as the roster routes already answer.
- **A vein** is a shift as the listing views show it: unit, date, type,
  track, minimum rank, start and end with the organisation's offset, the
  holder by ID and name (absent for a vacancy) and a Stage 1 status:
  `rostered`, `traded` or `vacancy` (D3).

**Files:**
- Create: `src/server/internal/httpapi/veins.go`, `src/server/internal/roster/views.go`
- Modify: `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/httpapi/veins_test.go`, `src/server/internal/roster/views_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/veins_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// publish publishes Ward 5A's roster for the month as the manager.
func (r rostered) publish(t *testing.T) {
	t.Helper()
	b := r.getRoster(t, r.manager)
	r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+b.ID+"/publish", map[string]int{"revision": b.Revision}, http.StatusOK)
}

// myShifts returns c's own shifts dated from day from to day to of the
// month.
func (r rostered) myShifts(t *testing.T, c *client, from, to int) veinsBody {
	t.Helper()
	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet,
		"/api/v1/my-shifts?from="+r.month.Date(from)+"&to="+r.month.Date(to), nil, http.StatusOK))
}

// AC-18 and AC-19: a person's own shifts, from published rosters, within a
// range of dates, with their times in the organisation's time zone.
func TestAC18APersonListsTheirOwnPublishedShifts(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	night := r.addShift(t, r.ann, r.night, 3)
	morning := r.addShift(t, r.ann, r.morning, 2)
	r.addShift(t, r.cat, r.morning, 2)
	ann := r.signedIn(t, r.ann)

	t.Run("AC-18/a Draft lists nothing, not even the person's own shifts", func(t *testing.T) {
		if got := r.myShifts(t, ann, 1, 7); len(got.Shifts) != 0 || got.TimeZone != "Asia/Bangkok" {
			t.Errorf("before publishing = %+v", got)
		}
	})
	r.publish(t)

	t.Run("AC-18/the person's shifts of the range, by start, in the organisation's zone", func(t *testing.T) {
		got := r.myShifts(t, ann, 1, 7)
		if len(got.Shifts) != 2 || got.Shifts[0].ID != morning.ID || got.Shifts[1].ID != night.ID {
			t.Fatalf("shifts = %+v, want the morning, then the night", got.Shifts)
		}
		m := got.Shifts[0]
		if m.UnitID != r.ward.ID || m.Date != r.month.Date(2) || m.ShiftTypeID != r.morning.ID || m.TrackID != r.track.ID ||
			m.MinRankID != r.ann.RankID || m.Status != veinRostered || m.Holder == nil || m.Holder.ID != r.ann.ID ||
			m.Holder.Name != "Ann" {
			t.Errorf("morning = %+v", m)
		}
		if got := m.StartsAt.Format(time.RFC3339); got != r.month.Date(2)+"T08:00:00+07:00" {
			t.Errorf("startsAt = %s, want 08:00 in Bangkok", got)
		}
		if got := got.Shifts[1].EndsAt.Format(time.RFC3339); got != r.month.Date(4)+"T08:00:00+07:00" {
			t.Errorf("the night ends %s, want 08:00 the next day", got)
		}
	})

	t.Run("AC-19/only the range's dates, and only the caller's own", func(t *testing.T) {
		if got := r.myShifts(t, ann, 3, 3); len(got.Shifts) != 1 || got.Shifts[0].ID != night.ID {
			t.Errorf("the 3rd = %+v, want the night only", got.Shifts)
		}
		cat := r.signedIn(t, r.cat)
		if got := r.myShifts(t, cat, 1, 7); len(got.Shifts) != 1 || got.Shifts[0].Holder.Name != "Cat" {
			t.Errorf("Cat's = %+v, want her morning only", got.Shifts)
		}
	})

	t.Run("AC-19/a bad date or range is refused", func(t *testing.T) {
		for _, c := range []struct{ query, code string }{
			{"from=" + r.month.Date(2) + "&to=" + r.month.Date(1), "range_invalid"},
			{"from=2026-11-01&to=2026-12-13", "range_invalid"},
			{"from=2026-11-01", "date_invalid"},
			{"from=2026-11-01&to=2026-11-31", "date_invalid"},
			{"from=yesterday&to=2026-11-01", "date_invalid"},
		} {
			e := expectError(t, ann.do(http.MethodGet, "/api/v1/my-shifts?"+c.query, nil), http.StatusUnprocessableEntity, c.code)
			if c.code == "range_invalid" && e.Params["maxDays"] != float64(42) {
				t.Errorf("%s: params = %v, want maxDays 42", c.query, e.Params)
			}
		}
	})

	t.Run("AC-58/without a session, no shifts", func(t *testing.T) {
		expectError(t, r.client(t).do(http.MethodGet, "/api/v1/my-shifts?from=2026-11-01&to=2026-11-07", nil),
			http.StatusUnauthorized, "no_session")
	})
}
```

Create `src/server/internal/roster/views_test.go`:

```go
package roster_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// ids returns the IDs of shifts, in their order.
func ids(shifts []roster.Listed) []string {
	out := make([]string, 0, len(shifts))
	for _, s := range shifts {
		out = append(out, s.ID)
	}
	return out
}

// AC-18 and AC-19: a person's own shifts, from published rosters only, by
// start, within a range of dates.
func TestAC18HeldByListsAPersonsPublishedShifts(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 3), f.shift(t, tx, f.morning, 2),
			f.shift(t, tx, f.morning, 30)})
		if err != nil {
			return err
		}
		t.Run("AC-18/a Draft's shifts are not listed, the holder's own included", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-11-07")
			if err != nil || len(got) != 0 {
				t.Errorf("HeldBy before publishing = %+v, %v; want none", got, err)
			}
		})
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		t.Run("AC-18/the range's shifts, by start, with the holder's name", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-11-07")
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{added[1].ID, added[0].ID}; !slices.Equal(ids(got), want) {
				t.Errorf("HeldBy = %v, want %v", ids(got), want)
			}
			if got[0].HolderName != "Ann" || got[0].UnitID != f.ward.ID || got[0].Date != "2026-11-02" {
				t.Errorf("first = %+v", got[0])
			}
		})
		t.Run("AC-19/both ends of the range are included", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-03", "2026-11-30")
			if want := []string{added[0].ID, added[2].ID}; err != nil || !slices.Equal(ids(got), want) {
				t.Errorf("HeldBy = %v, %v; want %v", ids(got), err, want)
			}
		})
		t.Run("AC-19/six weeks at most, ending on or after the start", func(t *testing.T) {
			if _, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-12-12"); err != nil {
				t.Errorf("42 days = %v, want them listed", err)
			}
			for _, c := range [][2]string{{"2026-11-01", "2026-12-13"}, {"2026-11-02", "2026-11-01"}} {
				if _, err := roster.HeldBy(ctx, tx, f.ann.ID, c[0], c[1]); !errors.Is(err, roster.ErrInvalidRange) {
					t.Errorf("HeldBy(%s, %s) = %v, want ErrInvalidRange", c[0], c[1], err)
				}
			}
			for _, c := range [][2]string{{"", "2026-11-01"}, {"2026-11-01", "2026-11-31"}, {"1999-12-31", "2000-01-01"},
				{"2026-11-1", "2026-11-02"}} {
				if _, err := roster.HeldBy(ctx, tx, f.ann.ID, c[0], c[1]); !errors.Is(err, roster.ErrInvalidDate) {
					t.Errorf("HeldBy(%q, %q) = %v, want ErrInvalidDate", c[0], c[1], err)
				}
			}
		})
		t.Run("AC-58/a person ID that is not a UUID", func(t *testing.T) {
			if _, err := roster.HeldBy(ctx, tx, "nobody", "2026-11-01", "2026-11-02"); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("HeldBy = %v, want ErrNotFound", err)
			}
		})
		return nil
	})
}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/server`: `go test -count=1 ./internal/roster/ ./internal/httpapi/ -run 'AC18'`

Expected: the build fails: `undefined: roster.HeldBy`, and in
`httpapi`, `undefined: veinsBody`.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index f5e5112..358e204 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -103,6 +103,8 @@ var refusals = []refusal{
 	{roster.ErrStaleRoster, &apiError{status: http.StatusConflict, code: "roster_stale"}},
 	{roster.ErrInvalidMonth, &apiError{status: http.StatusUnprocessableEntity, code: "month_invalid"}},
 	{roster.ErrInvalidDate, &apiError{status: http.StatusUnprocessableEntity, code: "date_invalid"}},
+	{roster.ErrInvalidRange, &apiError{status: http.StatusUnprocessableEntity, code: "range_invalid",
+		params: map[string]any{"maxDays": roster.MaxRangeDays}}},
 	{roster.ErrInactiveHolder, &apiError{status: http.StatusConflict, code: "holder_inactive"}},
 	{roster.ErrNotMember, &apiError{status: http.StatusUnprocessableEntity, code: "not_member"}},
 	{roster.ErrWrongTrack, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_wrong_track"}},
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 506069b..0d033eb 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -611,6 +611,23 @@
         }
       }
     },
+    "/my-shifts": {
+      "get": {
+        "operationId": "listMyShifts",
+        "x-vein-access": "member",
+        "summary": "The caller's own shifts in published rosters, of any unit, dated from from to to, both inclusive, by start: the dashboard's next seven days (AC-18) and the calendar's month (AC-19). A Draft's shifts are left out, the caller's own included. A missing or malformed date, or one outside 2000 to 2099, answers 422 date_invalid; a range that ends before it starts or covers more than 42 days, 422 range_invalid with maxDays. Times are in the organisation's time zone (AC-57).",
+        "parameters": [
+          { "name": "from", "in": "query", "required": true, "schema": { "type": "string", "format": "date" } },
+          { "name": "to", "in": "query", "required": true, "schema": { "type": "string", "format": "date" } }
+        ],
+        "responses": {
+          "200": { "description": "The shifts", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Veins" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/notifications": {
       "get": {
         "operationId": "listNotifications",
@@ -1057,6 +1074,40 @@
           "notified": { "type": "integer", "description": "How many members got a notice" }
         }
       },
+      "VeinStatus": {
+        "type": "string",
+        "enum": ["rostered", "traded", "vacancy"],
+        "description": "rostered: held by the person the roster gave it to; traded: by someone a trade or reassignment gave it to; vacancy: by no one. Plan 8 adds a listing's states."
+      },
+      "Holder": {
+        "type": "object",
+        "required": ["id", "name"],
+        "properties": { "id": { "type": "string", "format": "uuid" }, "name": { "type": "string" } }
+      },
+      "Vein": {
+        "type": "object",
+        "required": ["id", "unitId", "date", "shiftTypeId", "trackId", "minRankId", "startsAt", "endsAt", "status"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "unitId": { "type": "string", "format": "uuid" },
+          "date": { "type": "string", "format": "date", "description": "The local date the shift starts on" },
+          "shiftTypeId": { "type": "string", "format": "uuid" },
+          "trackId": { "type": "string", "format": "uuid" },
+          "minRankId": { "type": "string", "format": "uuid" },
+          "startsAt": { "type": "string", "format": "date-time", "description": "With the organisation's offset" },
+          "endsAt": { "type": "string", "format": "date-time" },
+          "holder": { "$ref": "#/components/schemas/Holder", "description": "Absent for a vacancy" },
+          "status": { "$ref": "#/components/schemas/VeinStatus" }
+        }
+      },
+      "Veins": {
+        "type": "object",
+        "required": ["timeZone", "shifts"],
+        "properties": {
+          "timeZone": { "type": "string", "description": "The organisation's time zone, such as Asia/Bangkok (AC-57)" },
+          "shifts": { "type": "array", "items": { "$ref": "#/components/schemas/Vein" } }
+        }
+      },
       "Notification": {
         "type": "object",
         "required": ["id", "kind", "createdAt", "read"],
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 8e6ef7f..d27a41c 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -60,6 +60,7 @@ var routes = []route{
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
 	{method: http.MethodPost, path: "/api/v1/rosters/{id}/publish", access: permitted, perm: rbac.ManageRoster,
 		body: bodyOf[publishBody], handle: publishRoster},
+	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
 	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
```

Create `src/server/internal/httpapi/veins.go`:

```go
package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// veinStatus is where a shift is, as the listing views show it (AC-20,
// AC-21). Stage 1 knows three; Plan 8 adds a listing's states.
type veinStatus string

const (
	// veinRostered is held by the person the roster gave it to.
	veinRostered veinStatus = "rostered"
	// veinTraded is held by someone a trade or reassignment gave it to.
	veinTraded veinStatus = "traded"
	// veinVacancy is held by no one.
	veinVacancy veinStatus = "vacancy"
)

// holderBody is who holds a shift, by name.
type holderBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// veinBody is a shift as the listing views show it: where and when it is,
// its track and minimum rank, who holds it, absent for a vacancy, and its
// status. Times are in the organisation's time zone (AC-57).
type veinBody struct {
	ID          string      `json:"id"`
	UnitID      string      `json:"unitId"`
	Date        string      `json:"date"`
	ShiftTypeID string      `json:"shiftTypeId"`
	TrackID     string      `json:"trackId"`
	MinRankID   string      `json:"minRankId"`
	StartsAt    time.Time   `json:"startsAt"`
	EndsAt      time.Time   `json:"endsAt"`
	Holder      *holderBody `json:"holder,omitempty"`
	Status      veinStatus  `json:"status"`
}

func veinOf(s roster.Listed, loc *time.Location) veinBody {
	b := veinBody{ID: s.ID, UnitID: s.UnitID, Date: s.Date, ShiftTypeID: s.TypeID, TrackID: s.TrackID, MinRankID: s.MinRankID,
		StartsAt: s.StartsAt.In(loc), EndsAt: s.EndsAt.In(loc), Status: veinRostered}
	switch {
	case s.HolderID == "":
		b.Status = veinVacancy
	case s.Traded:
		b.Status = veinTraded
	}
	if s.HolderID != "" {
		b.Holder = &holderBody{ID: s.HolderID, Name: s.HolderName}
	}
	return b
}

// veinsBody is a listing view's shifts, with the organisation's time zone,
// in which their times are given.
type veinsBody struct {
	TimeZone string     `json:"timeZone"`
	Shifts   []veinBody `json:"shifts"`
}

// veinsOf returns shifts as a listing view's body.
func (c *call) veinsOf(shifts []roster.Listed) (veinsBody, error) {
	loc, err := c.location()
	if err != nil {
		return veinsBody{}, err
	}
	b := veinsBody{TimeZone: loc.String(), Shifts: make([]veinBody, 0, len(shifts))}
	for _, s := range shifts {
		b.Shifts = append(b.Shifts, veinOf(s, loc))
	}
	return b, nil
}

// listMyShifts answers the caller's own shifts in published rosters, of any
// unit, dated from ?from= to ?to=, both YYYY-MM-DD and inclusive, at most six
// weeks: the dashboard's next seven days (AC-18) and the calendar's month
// (AC-19). A malformed or missing date is 422 date_invalid; a range that
// ends before it starts or is too long, 422 range_invalid.
func listMyShifts(c *call) (int, any, error) {
	q := c.r.URL.Query()
	shifts, err := roster.HeldBy(c.ctx, c.tx, c.principal.PersonID, q.Get("from"), q.Get("to"))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.veinsOf(shifts)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}
```

Create `src/server/internal/roster/views.go`:

```go
package roster

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// The listing views (AC-18 to AC-21) show shifts outside a roster's grid: a
// person's own across every unit, a day of their units, and one shift. Each
// shows only shifts of published rosters: a Draft is its Roster Managers'
// alone (Plan 4, decision D14), its holders' own shifts included.

// MaxRangeDays is the most days HeldBy covers at once: six weeks, a month's
// calendar with the days around it.
const MaxRangeDays = 42

// ErrInvalidRange reports a range of dates that ends before it starts, or
// that covers more than MaxRangeDays days.
var ErrInvalidRange = errors.New("a range of dates ends on or after its start and covers at most 42 days")

// ParseDate reads a date written YYYY-MM-DD, from 2000-01-01 to
// 2099-12-31, the dates a roster may hold, or returns ErrInvalidDate.
func ParseDate(s string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < FirstYear || t.Year() > LastYear {
		return time.Time{}, ErrInvalidDate
	}
	return t, nil
}

// Listed is a shift as a listing view shows it, with its holder's name,
// empty for a vacancy.
type Listed struct {
	Shift
	HolderName string
}

// listed selects shiftColumns and the holder's name from the shifts of
// published rosters, as the table s, for the conditions that follow it.
const listed = `SELECT ` + shiftColumns + `, holder_name FROM (
	SELECT s.*, coalesce(p.name, '') AS holder_name
	FROM shifts s
	JOIN rosters r ON r.org_id = s.org_id AND r.id = s.roster_id AND r.status = 'published'
	LEFT JOIN persons p ON p.org_id = s.org_id AND p.id = s.holder_id) AS s `

func collectListed(rows pgx.Rows, err error) ([]Listed, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
		var l Listed
		err := row.Scan(&l.ID, &l.RosterID, &l.UnitID, &l.Date, &l.TypeID, &l.TrackID, &l.MinRankID, &l.HolderID,
			&l.RosteredHolderID, &l.StartsAt, &l.EndsAt, &l.Traded, &l.HolderName)
		return l, err
	})
}

// HeldBy returns person personID's shifts in published rosters of any unit
// whose dates are from from to to, both YYYY-MM-DD and inclusive, by start,
// then ID (AC-18, AC-19). A malformed date returns ErrInvalidDate, and a
// range that ends before it starts or covers more than MaxRangeDays days,
// ErrInvalidRange. A person ID that is not a UUID returns an error wrapping
// db.ErrNotFound.
func HeldBy(ctx context.Context, tx pgx.Tx, personID, from, to string) ([]Listed, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("held shifts: person: %w", err)
	}
	first, err := ParseDate(from)
	if err != nil {
		return nil, fmt.Errorf("held shifts: from: %w", err)
	}
	last, err := ParseDate(to)
	if err != nil {
		return nil, fmt.Errorf("held shifts: to: %w", err)
	}
	if last.Before(first) || last.Sub(first) >= MaxRangeDays*24*time.Hour {
		return nil, fmt.Errorf("held shifts from %s to %s: %w", from, to, ErrInvalidRange)
	}
	shifts, err := collectListed(tx.Query(ctx, listed+`
		WHERE holder_id = $1 AND shift_date BETWEEN $2::date AND $3::date
		ORDER BY starts_at, id`, personID, from, to))
	if err != nil {
		return nil, fmt.Errorf("held shifts: %w", err)
	}
	return shifts, nil
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index eafdd23..d4367ea 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -206,6 +206,7 @@
     "roster_header_invalid_empty": "The first row must number the month’s days from 1 in C1 to its last day, with nothing after: {{column}}1 should be empty. Download the month’s template to start from.",
     "month_invalid": "A month is written YYYY-MM, from 2000 to 2099.",
     "date_invalid": "This date is not in the roster’s month.",
+    "range_invalid": "A range of dates must end on or after its start, and cover at most {{maxDays}} days.",
     "holder_inactive": "This person is switched off, so they cannot hold a shift.",
     "not_member": "This person is not a member of the unit. Give them the unit as a secondary unit first.",
     "shift_type_wrong_track": "This shift type is not of the person’s track.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 5968755..d9e22f6 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -206,6 +206,7 @@
     "roster_header_invalid_empty": "แถวแรกต้องเป็นเลขวันของเดือน เริ่มจาก 1 ที่ C1 จนถึงวันสุดท้าย และไม่มีอะไรต่อท้าย แต่ {{column}}1 ควรว่าง ดาวน์โหลดแม่แบบของเดือนนี้เพื่อเริ่มใหม่",
     "month_invalid": "เดือนต้องเขียนเป็น ปปปป-ดด ระหว่าง ค.ศ. 2000 ถึง 2099",
     "date_invalid": "วันที่นี้ไม่อยู่ในเดือนของตารางเวร",
+    "range_invalid": "ช่วงวันที่ต้องสิ้นสุดในหรือหลังวันเริ่มต้น และยาวไม่เกิน {{maxDays}} วัน",
     "holder_inactive": "บุคคลนี้ถูกปิดการใช้งาน จึงรับเวรไม่ได้",
     "not_member": "บุคคลนี้ไม่ได้เป็นสมาชิกของหน่วยงานนี้ โปรดเพิ่มหน่วยงานนี้เป็นหน่วยงานรองให้ก่อน",
     "shift_type_wrong_track": "ประเภทเวรนี้ไม่ใช่ของสายงานของบุคคลนี้",
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`.

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/roster/ ./internal/httpapi/
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/veins.go \
  src/server/internal/httpapi/veins_test.go \
  src/server/internal/roster/views.go \
  src/server/internal/roster/views_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: list a person's own shifts"
```

---

### Task 2: List a day's shifts of the person's units over the API (AC-20 in part)

The data behind My unit's roster: every published shift of the caller's
units on one day, theirs and their colleagues', vacancies included.

- **`roster.OnDay`** reads the published shifts of a set of units on one
  date, ordered by start, then holder name.
- **`GET /api/v1/unit-shifts?date=`** (`member`) answers the shifts of
  every unit the caller is a member of, home or secondary (D6), as
  `{timeZone, shifts}`. A person with no unit gets an empty list, not an
  error.

**Files:**
- Modify: `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/veins.go`, `src/server/internal/roster/views.go`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/httpapi/veins_test.go`, `src/server/internal/roster/views_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/httpapi/veins_test.go`:

```diff
diff --git a/src/server/internal/httpapi/veins_test.go b/src/server/internal/httpapi/veins_test.go
index d493707..49d061c 100644
--- a/src/server/internal/httpapi/veins_test.go
+++ b/src/server/internal/httpapi/veins_test.go
@@ -1,10 +1,14 @@
 package httpapi
 
 import (
+	"context"
 	"net/http"
 	"testing"
 	"time"
 
+	"github.com/jackc/pgx/v5"
+
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
 
@@ -88,3 +92,77 @@ func TestAC18APersonListsTheirOwnPublishedShifts(t *testing.T) {
 			http.StatusUnauthorized, "no_session")
 	})
 }
+
+// unitShifts returns the shifts of c's units on day day of the month.
+func (r rostered) unitShifts(t *testing.T, c *client, day int) veinsBody {
+	t.Helper()
+	return decodeBody[veinsBody](t, c.mustDo(http.MethodGet, "/api/v1/unit-shifts?date="+r.month.Date(day), nil, http.StatusOK))
+}
+
+// AC-20: a day's shifts of the person's units, home and secondary, from
+// published rosters, each with its holder or none, and its status.
+func TestAC20ADaysShiftsOfThePersonsUnits(t *testing.T) {
+	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
+	annMorning := r.addShift(t, r.ann, r.morning, 2)
+	catNight := r.addShift(t, r.cat, r.night, 2)
+	r.addShift(t, r.ann, r.morning, 3)
+	ann, dee := r.signedIn(t, r.ann), r.signedIn(t, r.dee)
+
+	t.Run("AC-20/a Draft lists nothing", func(t *testing.T) {
+		if got := r.unitShifts(t, ann, 2); len(got.Shifts) != 0 {
+			t.Errorf("before publishing = %+v", got.Shifts)
+		}
+	})
+	r.publish(t)
+
+	t.Run("AC-20/the day's shifts of the unit, by start, with their holders", func(t *testing.T) {
+		got := r.unitShifts(t, ann, 2)
+		if len(got.Shifts) != 2 || got.Shifts[0].ID != annMorning.ID || got.Shifts[1].ID != catNight.ID {
+			t.Fatalf("shifts = %+v, want Ann's morning, then Cat's night", got.Shifts)
+		}
+		if n := got.Shifts[1]; n.Holder == nil || n.Holder.Name != "Cat" || n.UnitID != r.ward.ID || n.Status != veinRostered {
+			t.Errorf("night = %+v", n)
+		}
+	})
+
+	t.Run("AC-20/a unit the person is not a member of is not theirs", func(t *testing.T) {
+		if got := r.unitShifts(t, dee, 2); len(got.Shifts) != 0 {
+			t.Errorf("Dee, of Surgery, sees %+v", got.Shifts)
+		}
+		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
+			return people.AddSecondary(context.Background(), tx, r.dee.ID, r.ward.ID)
+		})
+		if got := r.unitShifts(t, dee, 2); len(got.Shifts) != 2 {
+			t.Errorf("Dee, now a secondary member of Ward 5A, sees %+v", got.Shifts)
+		}
+	})
+
+	t.Run("AC-20/a traded shift and a vacancy say so", func(t *testing.T) {
+		// Trades and vacancies are Plan 8's; the rows are set as they will
+		// leave them.
+		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
+			ctx := context.Background()
+			if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1", annMorning.ID, r.dee.ID); err != nil {
+				return err
+			}
+			_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", catNight.ID)
+			return err
+		})
+		got := r.unitShifts(t, ann, 2)
+		if len(got.Shifts) != 2 {
+			t.Fatalf("shifts = %+v", got.Shifts)
+		}
+		if s := got.Shifts[0]; s.Status != veinTraded || s.Holder == nil || s.Holder.Name != "Dee" {
+			t.Errorf("traded = %+v", s)
+		}
+		if s := got.Shifts[1]; s.Status != veinVacancy || s.Holder != nil {
+			t.Errorf("vacancy = %+v", s)
+		}
+	})
+
+	t.Run("AC-20/a bad date is refused", func(t *testing.T) {
+		for _, q := range []string{"", "?date=2026-11-31", "?date=2100-01-01"} {
+			expectError(t, ann.do(http.MethodGet, "/api/v1/unit-shifts"+q, nil), http.StatusUnprocessableEntity, "date_invalid")
+		}
+	})
+}
```

Change `src/server/internal/roster/views_test.go`:

```diff
diff --git a/src/server/internal/roster/views_test.go b/src/server/internal/roster/views_test.go
index b7d8ff1..add7238 100644
--- a/src/server/internal/roster/views_test.go
+++ b/src/server/internal/roster/views_test.go
@@ -88,3 +88,39 @@ func TestAC18HeldByListsAPersonsPublishedShifts(t *testing.T) {
 		return nil
 	})
 }
+
+// AC-20: a day's shifts of the given units, from published rosters only.
+func TestAC20OnDayListsADaysPublishedShifts(t *testing.T) {
+	f := newFixture(t, testdb.New(t))
+	ctx := context.Background()
+	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
+		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
+		if err != nil {
+			return err
+		}
+		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 2), f.shift(t, tx, f.morning, 3)})
+		if err != nil {
+			return err
+		}
+		if got, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-11-02"); err != nil || len(got) != 0 {
+			t.Errorf("OnDay of a Draft = %+v, %v; want none", got, err)
+		}
+		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
+			return err
+		}
+		got, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-11-02")
+		if err != nil || !slices.Equal(ids(got), []string{added[0].ID}) || got[0].HolderName != "Ann" {
+			t.Errorf("OnDay = %+v, %v; want the night of the 2nd", got, err)
+		}
+		if got, err := roster.OnDay(ctx, tx, nil, "2026-11-02"); err != nil || len(got) != 0 {
+			t.Errorf("OnDay of no units = %+v, %v", got, err)
+		}
+		if _, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-02-30"); !errors.Is(err, roster.ErrInvalidDate) {
+			t.Errorf("OnDay of 30 February = %v, want ErrInvalidDate", err)
+		}
+		if _, err := roster.OnDay(ctx, tx, []string{"ward"}, "2026-11-02"); !errors.Is(err, db.ErrNotFound) {
+			t.Errorf("OnDay of a malformed unit = %v, want ErrNotFound", err)
+		}
+		return nil
+	})
+}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/server`: `go test -count=1 ./internal/roster/ ./internal/httpapi/ -run 'AC20'`

Expected: the build fails: `undefined: roster.OnDay`.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 0d033eb..c00242d 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -628,6 +628,20 @@
         }
       }
     },
+    "/unit-shifts": {
+      "get": {
+        "operationId": "listUnitShifts",
+        "x-vein-access": "member",
+        "summary": "The shifts dated date in the published rosters of the caller's units, home and secondary, by start, then holder's name: the vein list's My unit's roster (AC-20). A shift belongs to the date it starts on. A missing or malformed date, or one outside 2000 to 2099, answers 422 date_invalid. Times are in the organisation's time zone (AC-57).",
+        "parameters": [{ "name": "date", "in": "query", "required": true, "schema": { "type": "string", "format": "date" } }],
+        "responses": {
+          "200": { "description": "The shifts", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Veins" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/notifications": {
       "get": {
         "operationId": "listNotifications",
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index d27a41c..c1eb415 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -61,6 +61,7 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/rosters/{id}/publish", access: permitted, perm: rbac.ManageRoster,
 		body: bodyOf[publishBody], handle: publishRoster},
 	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
+	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
 	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
```

Change `src/server/internal/httpapi/veins.go`:

```diff
diff --git a/src/server/internal/httpapi/veins.go b/src/server/internal/httpapi/veins.go
index 370ffc3..94ad5d6 100644
--- a/src/server/internal/httpapi/veins.go
+++ b/src/server/internal/httpapi/veins.go
@@ -4,6 +4,7 @@ import (
 	"net/http"
 	"time"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 )
 
@@ -94,3 +95,23 @@ func listMyShifts(c *call) (int, any, error) {
 	}
 	return http.StatusOK, b, nil
 }
+
+// listUnitShifts answers the shifts of the published rosters of the
+// caller's units, home and secondary, dated ?date=, YYYY-MM-DD: the vein
+// list's "My unit's roster" (AC-20). A missing or malformed date is 422
+// date_invalid.
+func listUnitShifts(c *call) (int, any, error) {
+	me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
+	if err != nil {
+		return 0, nil, err
+	}
+	shifts, err := roster.OnDay(c.ctx, c.tx, me.UnitIDs(), c.r.URL.Query().Get("date"))
+	if err != nil {
+		return 0, nil, err
+	}
+	b, err := c.veinsOf(shifts)
+	if err != nil {
+		return 0, nil, err
+	}
+	return http.StatusOK, b, nil
+}
```

Change `src/server/internal/roster/views.go`:

```diff
diff --git a/src/server/internal/roster/views.go b/src/server/internal/roster/views.go
index 2be7e37..f801fcc 100644
--- a/src/server/internal/roster/views.go
+++ b/src/server/internal/roster/views.go
@@ -90,3 +90,26 @@ func HeldBy(ctx context.Context, tx pgx.Tx, personID, from, to string) ([]Listed
 	}
 	return shifts, nil
 }
+
+// OnDay returns the shifts dated date, YYYY-MM-DD, in the published rosters
+// of the units unitIDs names, by start, then holder's name, then ID: a
+// day's roster of a person's units (AC-20). A malformed date returns
+// ErrInvalidDate; a unit ID that is not a UUID, an error wrapping
+// db.ErrNotFound.
+func OnDay(ctx context.Context, tx pgx.Tx, unitIDs []string, date string) ([]Listed, error) {
+	for _, id := range unitIDs {
+		if err := db.CheckID(id); err != nil {
+			return nil, fmt.Errorf("shifts on a day: unit: %w", err)
+		}
+	}
+	if _, err := ParseDate(date); err != nil {
+		return nil, fmt.Errorf("shifts on a day: %w", err)
+	}
+	shifts, err := collectListed(tx.Query(ctx, listed+`
+		WHERE unit_id = ANY ($1::uuid[]) AND shift_date = $2::date
+		ORDER BY starts_at, holder_name, id`, unitIDs, date))
+	if err != nil {
+		return nil, fmt.Errorf("shifts on a day: %w", err)
+	}
+	return shifts, nil
+}
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`.

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/roster/ ./internal/httpapi/
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/veins.go \
  src/server/internal/httpapi/veins_test.go \
  src/server/internal/roster/views.go \
  src/server/internal/roster/views_test.go \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: list a day's shifts of the person's units"
```

---

### Task 3: Open a shift with its history over the API (AC-21 in part)

One shift, everything AC-21 lists in Stage 1, and its history.

- **Migration 0017** indexes `audit_events` by `(org_id, target_type,
  target_id, occurred_at)`. Its pin is
  `604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7`.
- **`audit.About`** reads one target's events in order, with the actor's
  name and the before and after maps. A malformed ID reads as no events.
- **`GET /api/v1/shifts/{id}`** (`member`) answers the vein with its
  roster's status, the organisation's zone and its history:
  - **Events:** the shift's own events (created, updated), plus its
    roster's publishing, in time order.
  - **Changes:** each event names the fields it changed, among date, type,
    holder and minimum rank. A holder is given by name.
  - **Access** (`shiftAccess`, D6):
    - a published shift opens to its holder;
    - otherwise it opens to whoever `rosterAccess` lets read its roster;
    - a Draft's shift opens only to the roster's managers;
    - anything else is 404 `not_found`, also for another organisation's
      ID.

**Files:**
- Create: `src/server/internal/audit/read.go`, `src/server/internal/db/migrations/0017_audit_targets.sql`
- Modify: `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/veins.go`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/audit/read_test.go`, `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/veins_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/audit/read_test.go`:

```go
package audit_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-21: a thing's history is the events about it, oldest first, each with
// its actor's name and its values; other things' events are not in it, nor
// another organisation's (AC-58).
func TestAC21AboutReadsAThingsEvents(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, bob := newOrgWithPerson(t, pool)
	target, elsewhere := ann.ID, o.RootUnitID
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "shift.created", TargetType: "shift", TargetID: target, After: map[string]string{"date": "2026-11-02"}},
			{Action: "shift.created", TargetType: "shift", TargetID: elsewhere},
			{Action: "shift.updated", TargetType: "shift", TargetID: target, Before: map[string]string{"date": "2026-11-02"},
				After: map[string]string{"date": "2026-11-04"}},
			{Action: "person.updated", TargetType: "person", TargetID: target},
		})
	})
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(bob.ID), audit.Event{Action: "shift.deleted", TargetType: "shift", TargetID: target})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		got, err := audit.About(ctx, tx, "shift", target)
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].Action != "shift.created" || got[1].Action != "shift.updated" {
			t.Fatalf("About = %+v, want the shift's created, then updated", got)
		}
		if got[0].ActorName != "Admin Ann" || got[0].After["date"] != "2026-11-02" || len(got[0].Before) != 0 ||
			got[1].Before["date"] != "2026-11-02" || got[1].After["date"] != "2026-11-04" || got[1].At.Before(got[0].At) {
			t.Errorf("About = %+v", got)
		}
		if got, err := audit.About(ctx, tx, "shift", "not-an-id"); err != nil || len(got) != 0 {
			t.Errorf("About a malformed ID = %+v, %v; want none", got, err)
		}
		return nil
	})
}
```

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 41bb982..5b24426 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -32,6 +32,7 @@ var migrationPins = map[string]string{
 	"0014_setup_steps.sql":    "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
 	"0015_rosters.sql":        "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
 	"0016_notifications.sql":  "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
+	"0017_audit_targets.sql":  "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Change `src/server/internal/httpapi/veins_test.go`:

```diff
diff --git a/src/server/internal/httpapi/veins_test.go b/src/server/internal/httpapi/veins_test.go
index 49d061c..ed6a023 100644
--- a/src/server/internal/httpapi/veins_test.go
+++ b/src/server/internal/httpapi/veins_test.go
@@ -166,3 +166,86 @@ func TestAC20ADaysShiftsOfThePersonsUnits(t *testing.T) {
 		}
 	})
 }
+
+// AC-21: one shift, with where and when it is, its track and minimum rank,
+// its holder and status, and its history, to whoever may see it.
+func TestAC21AShiftWithItsHistory(t *testing.T) {
+	pool := testdb.New(t)
+	r := setUpRostered(t, newOrgFixture(t, pool, nil))
+	morning := r.addShift(t, r.ann, r.morning, 2)
+	r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+morning.ID,
+		map[string]string{"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}, http.StatusOK)
+	ann, cat, dee := r.signedIn(t, r.ann), r.signedIn(t, r.cat), r.signedIn(t, r.dee)
+	path := "/api/v1/shifts/" + morning.ID
+
+	t.Run("AC-21/a Draft's shift is its Roster Managers' alone", func(t *testing.T) {
+		expectError(t, ann.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
+		got := decodeBody[veinDetailBody](t, r.manager.mustDo(http.MethodGet, path, nil, http.StatusOK))
+		if got.RosterStatus != "draft" || len(got.History) != 2 {
+			t.Errorf("the manager's view = %+v", got)
+		}
+	})
+	r.publish(t)
+
+	t.Run("AC-21/the shift's unit, date, type, times, track, minimum rank, holder and status", func(t *testing.T) {
+		got := decodeBody[veinDetailBody](t, ann.mustDo(http.MethodGet, path, nil, http.StatusOK))
+		if got.ID != morning.ID || got.UnitID != r.ward.ID || got.Date != r.month.Date(4) || got.ShiftTypeID != r.morning.ID ||
+			got.TrackID != r.track.ID || got.MinRankID != r.ann.RankID || got.Holder == nil || got.Holder.Name != "Ann" ||
+			got.Status != veinRostered || got.RosterStatus != "published" || got.TimeZone != "Asia/Bangkok" {
+			t.Errorf("detail = %+v", got)
+		}
+		if s := got.StartsAt.Format(time.RFC3339); s != r.month.Date(4)+"T08:00:00+07:00" {
+			t.Errorf("startsAt = %s", s)
+		}
+	})
+
+	t.Run("AC-21/its history, oldest first, with who did what", func(t *testing.T) {
+		got := decodeBody[veinDetailBody](t, ann.mustDo(http.MethodGet, path, nil, http.StatusOK)).History
+		if len(got) != 3 || got[0].Action != "shift.created" || got[1].Action != "shift.updated" || got[2].Action != "roster.published" {
+			t.Fatalf("history = %+v", got)
+		}
+		for _, h := range got {
+			if h.Actor != "Rosa" || h.At.Format("-07:00") != "+07:00" {
+				t.Errorf("event %+v: want Rosa, in Bangkok's offset", h)
+			}
+		}
+		created := got[0].Changes
+		if len(created) != 4 || created[0] != (changeBody{Field: "date", To: r.month.Date(2)}) ||
+			created[1] != (changeBody{Field: "shiftType", To: r.morning.ID}) || created[2] != (changeBody{Field: "holder", To: "Ann"}) ||
+			created[3] != (changeBody{Field: "minRank", To: r.ann.RankID}) {
+			t.Errorf("created = %+v", created)
+		}
+		if moved := got[1].Changes; len(moved) != 1 || moved[0] != (changeBody{Field: "date", From: r.month.Date(2), To: r.month.Date(4)}) {
+			t.Errorf("updated = %+v, want the date alone", moved)
+		}
+		if len(got[2].Changes) != 0 {
+			t.Errorf("published = %+v, want no changes", got[2].Changes)
+		}
+	})
+
+	t.Run("AC-21/a member of the unit sees it; one of another unit does not", func(t *testing.T) {
+		cat.mustDo(http.MethodGet, path, nil, http.StatusOK)
+		r.admin.mustDo(http.MethodGet, path, nil, http.StatusOK)
+		expectError(t, dee.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
+	})
+
+	t.Run("AC-21/a shift traded to someone of another unit is theirs to see", func(t *testing.T) {
+		testdb.InOrg(t, pool, r.org.ID, func(tx pgx.Tx) error {
+			_, err := tx.Exec(context.Background(), "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1",
+				morning.ID, r.dee.ID)
+			return err
+		})
+		got := decodeBody[veinDetailBody](t, dee.mustDo(http.MethodGet, path, nil, http.StatusOK))
+		if got.Status != veinTraded || got.Holder == nil || got.Holder.Name != "Dee" {
+			t.Errorf("traded = %+v", got)
+		}
+	})
+
+	t.Run("AC-58/another organisation's shift, or no shift, is not found", func(t *testing.T) {
+		other := newOrgFixture(t, pool, nil)
+		stranger := other.signedIn(t, other.addPerson(t, "Z0001", "Zed", other.ward.ID))
+		expectError(t, stranger.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
+		expectError(t, ann.do(http.MethodGet, "/api/v1/shifts/nothing", nil), http.StatusNotFound, "not_found")
+		expectError(t, ann.do(http.MethodGet, "/api/v1/shifts/"+r.ward.ID, nil), http.StatusNotFound, "not_found")
+	})
+}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/server`: `go test -count=1 ./internal/audit/ ./internal/db/ ./internal/httpapi/ -run 'AC21|Pins|Migrat'`

Expected: the build fails: `undefined: About` and `undefined: veinDetailBody`; the
pin test fails on the missing `0017_audit_targets.sql`.

- [ ] **Step 3: Implement**

Create `src/server/internal/audit/read.go`:

```go
package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Recorded is an event as the log holds it.
type Recorded struct {
	ID string
	At time.Time
	// ActorName is the actor's name as it was when the event was recorded.
	ActorName string
	Action    string
	// Before and After are the changed values, empty when the event
	// recorded none.
	Before, After map[string]string
}

// About returns the events about target targetID of type targetType, in
// the organisation tx is scoped to, oldest first: a thing's history, such
// as a shift's on its detail (AC-21). A target ID that is not a UUID has
// none.
func About(ctx context.Context, tx pgx.Tx, targetType, targetID string) ([]Recorded, error) {
	if db.CheckID(targetID) != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, occurred_at, actor_name, action, coalesce(before, '{}'), coalesce(after, '{}')
		FROM audit_events
		WHERE target_type = $1 AND target_id = $2
		ORDER BY occurred_at, id`, targetType, targetID)
	if err != nil {
		return nil, fmt.Errorf("read audit events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Recorded, error) {
		var r Recorded
		err := row.Scan(&r.ID, &r.At, &r.ActorName, &r.Action, &r.Before, &r.After)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("read audit events: %w", err)
	}
	return events, nil
}
```

Create `src/server/internal/db/migrations/0017_audit_targets.sql`:

```sql
-- A shift's history (AC-21). The vein detail shows the audit events about
-- one shift, and its roster's publishing, oldest first; this index finds a
-- target's events without reading the organisation's whole log. It leads
-- with org_id, as every index of a tenant table does, and changes none of
-- audit_events' tenancy rules or its append-only guards (migration 0008).
CREATE INDEX audit_events_target ON audit_events (org_id, target_type, target_id, occurred_at);
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index c00242d..331a64b 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -560,6 +560,18 @@
       }
     },
     "/shifts/{id}": {
+      "get": {
+        "operationId": "getShift",
+        "x-vein-access": "member",
+        "summary": "One shift with its history (AC-21): where and when it is, its track and minimum rank, its holder, its status, its roster's status, and the events about it and its roster's publishing, oldest first, each with when, what, who, and the fields it changed. A published shift is its holder's, its unit's members' and whoever holds roster.view or roster.manage at its unit; a Draft's, only whoever holds roster.manage there. Any other shift, one that does not exist and a malformed ID answer 404 not_found. Times are in the organisation's time zone (AC-57).",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The shift", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/VeinDetail" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      },
       "put": {
         "operationId": "changeShift",
         "x-vein-access": "permitted",
@@ -1122,6 +1134,39 @@
           "shifts": { "type": "array", "items": { "$ref": "#/components/schemas/Vein" } }
         }
       },
+      "VeinChange": {
+        "type": "object",
+        "required": ["field"],
+        "properties": {
+          "field": { "type": "string", "enum": ["date", "shiftType", "holder", "minRank"] },
+          "from": { "type": "string", "description": "Absent when there was none. A date is YYYY-MM-DD, a holder a name, a shift type and a minimum rank their IDs." },
+          "to": { "type": "string", "description": "Absent when there is none" }
+        }
+      },
+      "VeinEvent": {
+        "type": "object",
+        "required": ["at", "action", "actor", "changes"],
+        "properties": {
+          "at": { "type": "string", "format": "date-time", "description": "With the organisation's offset" },
+          "action": { "type": "string", "description": "shift.created, shift.updated or roster.published; Plan 8 adds a trade's" },
+          "actor": { "type": "string", "description": "The actor's name as it was" },
+          "changes": { "type": "array", "items": { "$ref": "#/components/schemas/VeinChange" } }
+        }
+      },
+      "VeinDetail": {
+        "allOf": [
+          { "$ref": "#/components/schemas/Vein" },
+          {
+            "type": "object",
+            "required": ["rosterStatus", "timeZone", "history"],
+            "properties": {
+              "rosterStatus": { "$ref": "#/components/schemas/RosterStatus" },
+              "timeZone": { "type": "string", "description": "The organisation's time zone, such as Asia/Bangkok (AC-57)" },
+              "history": { "type": "array", "items": { "$ref": "#/components/schemas/VeinEvent" } }
+            }
+          }
+        ]
+      },
       "Notification": {
         "type": "object",
         "required": ["id", "kind", "createdAt", "read"],
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index c1eb415..5bdca57 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -55,6 +55,7 @@ var routes = []route{
 		body: bodyOf[rosterImportBody], maxBody: maxImportBytes, handle: importRoster},
 	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/template", access: permitted, perm: rbac.ManageRoster,
 		handle: rosterTemplate},
+	{method: http.MethodGet, path: "/api/v1/shifts/{id}", access: member, handle: getShift},
 	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
 		handle: changeShift},
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
```

Change `src/server/internal/httpapi/veins.go`:

```diff
diff --git a/src/server/internal/httpapi/veins.go b/src/server/internal/httpapi/veins.go
index 94ad5d6..b80204b 100644
--- a/src/server/internal/httpapi/veins.go
+++ b/src/server/internal/httpapi/veins.go
@@ -1,9 +1,14 @@
 package httpapi
 
 import (
+	"errors"
 	"net/http"
+	"slices"
+	"strings"
 	"time"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
+	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 )
@@ -115,3 +120,132 @@ func listUnitShifts(c *call) (int, any, error) {
 	}
 	return http.StatusOK, b, nil
 }
+
+// changeBody is one field an event changed: date, shiftType, holder or
+// minRank, from one value to another, either absent when there was none. A
+// holder is given by name, the others as the API gives them elsewhere.
+type changeBody struct {
+	Field string `json:"field"`
+	From  string `json:"from,omitempty"`
+	To    string `json:"to,omitempty"`
+}
+
+// historyBody is one event of a shift's history: when it happened, in the
+// organisation's time zone, what it was, who did it, and what it changed.
+type historyBody struct {
+	At      time.Time    `json:"at"`
+	Action  string       `json:"action"`
+	Actor   string       `json:"actor"`
+	Changes []changeBody `json:"changes"`
+}
+
+// veinDetailBody is one shift, with its roster's status and its history,
+// oldest first (AC-21).
+type veinDetailBody struct {
+	veinBody
+	RosterStatus roster.Status `json:"rosterStatus"`
+	TimeZone     string        `json:"timeZone"`
+	History      []historyBody `json:"history"`
+}
+
+// historyFields are the audit values of a shift the history shows, in its
+// order, by the names it gives them.
+var historyFields = []struct{ key, field string }{
+	{"date", "date"}, {"shiftTypeId", "shiftType"}, {"holderId", "holder"}, {"minRankId", "minRank"},
+}
+
+// getShift answers one shift with its history (AC-21): the events about
+// it, and its roster's publishing, oldest first. A published shift is the
+// holder's, its unit's members' and whoever holds roster.view or
+// roster.manage at its unit; a Draft's, only whoever holds roster.manage
+// there. Any other shift answers 404 not_found, as one that does not exist
+// does, so that an ID says nothing of a shift the caller may not see.
+func getShift(c *call) (int, any, error) {
+	s, err := roster.GetShift(c.ctx, c.tx, c.r.PathValue("id"))
+	if err != nil {
+		return 0, nil, err
+	}
+	r, err := roster.Get(c.ctx, c.tx, s.RosterID)
+	if err != nil {
+		return 0, nil, err
+	}
+	if err := c.shiftAccess(s, r); err != nil {
+		return 0, nil, err
+	}
+	loc, err := c.location()
+	if err != nil {
+		return 0, nil, err
+	}
+	names := map[string]string{}
+	name := func(id string) (string, error) {
+		if n, ok := names[id]; ok || id == "" {
+			return n, nil
+		}
+		p, err := people.Get(c.ctx, c.tx, id)
+		if err != nil && !errors.Is(err, db.ErrNotFound) {
+			return "", err
+		}
+		names[id] = p.Name
+		return p.Name, nil
+	}
+	holder, err := name(s.HolderID)
+	if err != nil {
+		return 0, nil, err
+	}
+	b := veinDetailBody{veinBody: veinOf(roster.Listed{Shift: s, HolderName: holder}, loc), RosterStatus: r.Status,
+		TimeZone: loc.String(), History: []historyBody{}}
+	events, err := audit.About(c.ctx, c.tx, "shift", s.ID)
+	if err != nil {
+		return 0, nil, err
+	}
+	rosterEvents, err := audit.About(c.ctx, c.tx, "roster", r.ID)
+	if err != nil {
+		return 0, nil, err
+	}
+	for _, e := range rosterEvents {
+		if e.Action == "roster.published" {
+			events = append(events, e)
+		}
+	}
+	slices.SortStableFunc(events, func(a, b audit.Recorded) int { return a.At.Compare(b.At) })
+	for _, e := range events {
+		h := historyBody{At: e.At.In(loc), Action: e.Action, Actor: e.ActorName, Changes: []changeBody{}}
+		for _, f := range historyFields {
+			from, to := e.Before[f.key], e.After[f.key]
+			if from == to {
+				continue
+			}
+			if f.field == "holder" {
+				if from, err = name(from); err != nil {
+					return 0, nil, err
+				}
+				if to, err = name(to); err != nil {
+					return 0, nil, err
+				}
+			}
+			h.Changes = append(h.Changes, changeBody{Field: f.field, From: from, To: to})
+		}
+		b.History = append(b.History, h)
+	}
+	return http.StatusOK, b, nil
+}
+
+// shiftAccess returns nil if the caller may see shift s of roster r, and
+// errNotFound otherwise: a published shift is its holder's, and its unit's
+// as rosterAccess allows the unit's roster; a Draft's shift, only its
+// Roster Managers' (Plan 4, decision D14).
+func (c *call) shiftAccess(s roster.Shift, r roster.Roster) error {
+	if r.Status == roster.StatusPublished && strings.EqualFold(s.HolderID, c.principal.PersonID) {
+		return nil
+	}
+	manage, err := c.rosterAccess(s.UnitID)
+	switch {
+	case errors.Is(err, errForbidden):
+		return errNotFound
+	case err != nil:
+		return err
+	case r.Status != roster.StatusPublished && !manage:
+		return errNotFound
+	}
+	return nil
+}
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`.

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/audit/ ./internal/db/ ./internal/httpapi/
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/audit/read.go \
  src/server/internal/audit/read_test.go \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0017_audit_targets.sql \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/veins.go \
  src/server/internal/httpapi/veins_test.go \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: open a shift with its history"
```

---

### Task 4: Say whether LINE can be linked, and list unread notices first (AC-10 in part)

Two server changes that the notices on home need.

- **`lineAvailable`** on `GET /api/v1/session`: true when the organisation
  has connected its own LINE channel or the server has one, through the
  same `lineProvider` that linking uses. A failure to read the channel is
  logged and reads as false, so the session never fails over it. The app
  prompts a person to link LINE only where this is true (D11).
- **Unread first** (D12, VEIN-051's follow-up): `notice.List` orders the
  unread notices before the read ones, each newest first, still 50 at
  most. While a person has an unread notice, the list shows one, and
  marking those read brings the next into view.
- The web session fixture gains `lineAvailable: false`, so the app's tests
  keep typechecking after `pnpm gen:api`.

**Files:**
- Modify: `src/server/internal/httpapi/line.go`, `src/server/internal/httpapi/notices.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/server/internal/notice/notice.go`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/httpapi/session_line_test.go`, `src/server/internal/notice/notice_test.go`, `src/web/src/test/session.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/session_line_test.go`:

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-10: the session says whether LINE can be linked here, so that the app
// prompts a person to link it only when it can be.
func TestAC10TheSessionSaysWhetherLINECanBeLinked(t *testing.T) {
	pool := testdb.New(t)
	available := func(t *testing.T, c *client) bool {
		t.Helper()
		return decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)).LineAvailable
	}

	t.Run("AC-10/no channel anywhere", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		if available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = true with no channel")
		}
	})

	t.Run("AC-10/the server's channel", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		if !available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = false with the server's channel")
		}
	})

	t.Run("AC-10/the organisation's own channel", func(t *testing.T) {
		f := newOrgFixture(t, pool, nil)
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			return line.SaveChannel(context.Background(), tx, line.Channel{LoginChannelID: "1234567890",
				LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: "abcdefghijklmnopqrstuvwxyz",
				ConnectedAt: f.clock.Now()})
		})
		if !available(t, f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))) {
			t.Error("lineAvailable = false with the organisation's channel")
		}
	})

	t.Run("AC-10/a channel that cannot be read reads as none, and is logged", func(t *testing.T) {
		logs := captureLog(t)
		f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		c := f.signedIn(t, f.addPerson(t, "L0001", "Ann", f.ward.ID))
		f.srv.(*server).channelOf = func(context.Context, pgx.Tx) (line.Channel, error) {
			return line.Channel{}, errors.New("database unavailable")
		}
		if available(t, c) {
			t.Error("lineAvailable = true when the channel cannot be read")
		}
		if !strings.Contains(logs.String(), "database unavailable") {
			t.Errorf("no log of the error: %s", logs)
		}
	})
}
```

Change `src/server/internal/notice/notice_test.go`:

```diff
diff --git a/src/server/internal/notice/notice_test.go b/src/server/internal/notice/notice_test.go
index c65f8c6..c721d2e 100644
--- a/src/server/internal/notice/notice_test.go
+++ b/src/server/internal/notice/notice_test.go
@@ -187,3 +187,45 @@ func TestAC58AnotherOrganisationsNoticesAreNotSeen(t *testing.T) {
 		return nil
 	})
 }
+
+// AC-10: unread notices come first, so that none is out of reach: once the
+// listed ones are read, the next list shows the older unread ones.
+func TestAC10ListShowsUnreadNoticesFirst(t *testing.T) {
+	f := newFixture(t, testdb.New(t))
+	ctx := context.Background()
+	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
+		for range notice.MaxListed + 2 {
+			if _, err := notice.RosterPublished(ctx, tx, f.roster.ID); err != nil {
+				return err
+			}
+		}
+		first, _, err := notice.List(ctx, tx, f.ann.ID)
+		if err != nil {
+			return err
+		}
+		ids := make([]string, 0, len(first))
+		for _, n := range first {
+			ids = append(ids, n.ID)
+		}
+		if marked, err := notice.MarkRead(ctx, tx, f.ann.ID, ids); err != nil || marked != notice.MaxListed {
+			t.Fatalf("MarkRead = %d, %v", marked, err)
+		}
+		next, unread, err := notice.List(ctx, tx, f.ann.ID)
+		if err != nil {
+			return err
+		}
+		if unread != 2 || len(next) != notice.MaxListed || !next[0].ReadAt.IsZero() || !next[1].ReadAt.IsZero() ||
+			next[2].ReadAt.IsZero() {
+			t.Errorf("after reading the first %d: %d unread, list starts %+v; want the 2 older unread first",
+				notice.MaxListed, unread, next[:3])
+		}
+		for _, n := range next[:2] {
+			for _, id := range ids {
+				if n.ID == id {
+					t.Errorf("notice %s was listed and read before", id)
+				}
+			}
+		}
+		return nil
+	})
+}
```

Change `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index b81fad8..0263a3c 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -1,13 +1,14 @@
 import type { Session } from '../api/client';
 import { json, mockFetch, type Reply } from './fetch';
 
-// session is a signed-in person with a password and no LINE link, changed
-// by overrides.
+// session is a signed-in person with a password and no LINE link, at a
+// hospital where LINE cannot be linked yet, changed by overrides.
 export function session(overrides: Partial<Session> = {}): Session {
   return {
     person: { id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01', staffId: 'A0001', name: 'สมชาย ใจดี' },
     passwordSet: true,
     lineLinked: false,
+    lineAvailable: false,
     grants: [],
     units: [],
     ...overrides,
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/server`: `go test -count=1 ./internal/notice/ ./internal/httpapi/ -run 'AC10'`

Expected: `TestAC10TheSessionSaysWhetherLINECanBeLinked` fails to build
(`LineAvailable` is not a field of `sessionBody`), and
`TestAC10ListShowsUnreadNoticesFirst` fails on the order.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/line.go`:

```diff
diff --git a/src/server/internal/httpapi/line.go b/src/server/internal/httpapi/line.go
index bd13e96..092487a 100644
--- a/src/server/internal/httpapi/line.go
+++ b/src/server/internal/httpapi/line.go
@@ -171,3 +171,16 @@ func (c *call) lineRedirectURI() string {
 	}
 	return scheme + "://" + c.host + "/api/v1/line/callback"
 }
+
+// lineAvailable reports whether LINE can be linked at the organisation: it
+// has connected its own channel, or the server has one (AC-10). A failure
+// to read the organisation's channel is logged and reads as false, so that
+// the session, which says it, still answers.
+func (c *call) lineAvailable() bool {
+	provider, _, err := c.lineProvider()
+	if err != nil {
+		slog.ErrorContext(c.ctx, "api: could not read the organisation's LINE channel", "route", c.route.path, "err", err)
+		return false
+	}
+	return provider != nil
+}
```

Change `src/server/internal/httpapi/notices.go`:

```diff
diff --git a/src/server/internal/httpapi/notices.go b/src/server/internal/httpapi/notices.go
index 5491fd7..8fc2311 100644
--- a/src/server/internal/httpapi/notices.go
+++ b/src/server/internal/httpapi/notices.go
@@ -27,15 +27,15 @@ type noticeRosterBody struct {
 	Month    string `json:"month"`
 }
 
-// noticesBody is the caller's newest notices, newest first, and how many
-// of theirs are unread.
+// noticesBody is notice.MaxListed of the caller's notices, unread first,
+// then newest first, and how many of theirs are unread.
 type noticesBody struct {
 	Unread  int          `json:"unread"`
 	Notices []noticeBody `json:"notices"`
 }
 
-// listNotices answers the caller's own newest notices (AC-14), their
-// times in the organisation's time zone (AC-57).
+// listNotices answers the caller's own notices, unread first (AC-10,
+// AC-14), their times in the organisation's time zone (AC-57).
 func listNotices(c *call) (int, any, error) {
 	list, unread, err := notice.List(c.ctx, c.tx, c.principal.PersonID)
 	if err != nil {
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 331a64b..3c9bb4d 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -658,7 +658,7 @@
       "get": {
         "operationId": "listNotifications",
         "x-vein-access": "member",
-        "summary": "The caller's own newest 50 in-app notices, newest first, and how many of theirs are unread (AC-14)",
+        "summary": "50 of the caller's own in-app notices, unread first, then newest first, and how many of theirs are unread (AC-10, AC-14): once the listed ones are read, the next listing shows older unread ones",
         "responses": {
           "200": { "description": "The notices", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Notifications" } } } },
           "401": { "$ref": "#/components/responses/Error" }
@@ -772,11 +772,12 @@
       },
       "Session": {
         "type": "object",
-        "required": ["person", "passwordSet", "lineLinked", "grants", "units"],
+        "required": ["person", "passwordSet", "lineLinked", "lineAvailable", "grants", "units"],
         "properties": {
           "person": { "$ref": "#/components/schemas/Person" },
           "passwordSet": { "type": "boolean" },
           "lineLinked": { "type": "boolean", "description": "False until the person links LINE; the app then asks them to (AC-09)" },
+          "lineAvailable": { "type": "boolean", "description": "Whether LINE can be linked here: the organisation has connected its own channel, or the server has one. Without it, the app does not prompt the person to link LINE (AC-10)" },
           "grants": { "type": "array", "items": { "$ref": "#/components/schemas/Grant" } },
           "units": { "type": "array", "description": "The units the person is a member of, whose rosters they see (AC-14): the home unit first, when there is one, then the secondary units ordered by ID, each unit once", "items": { "type": "string", "format": "uuid" } }
         }
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 5bdca57..bed78dd 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -101,8 +101,12 @@ type sessionBody struct {
 	PasswordSet bool       `json:"passwordSet"`
 	// LineLinked is false until the person links LINE; the app then asks
 	// them to (AC-09).
-	LineLinked bool        `json:"lineLinked"`
-	Grants     []grantBody `json:"grants"`
+	LineLinked bool `json:"lineLinked"`
+	// LineAvailable says whether LINE can be linked here: the organisation
+	// has connected its own channel, or the server has one. Without it, the
+	// app does not prompt a person to link LINE (AC-10).
+	LineAvailable bool        `json:"lineAvailable"`
+	Grants        []grantBody `json:"grants"`
 	// Units are the units the person is a member of, whose rosters they see
 	// (AC-14): the home unit first, when there is one, then the secondary
 	// units ordered by ID, each unit once. Never null.
@@ -135,11 +139,12 @@ func (c *call) session(p auth.Principal) (sessionBody, error) {
 		return sessionBody{}, err
 	}
 	b := sessionBody{
-		Person:      personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
-		PasswordSet: p.PasswordSet,
-		LineLinked:  linked,
-		Grants:      make([]grantBody, 0, len(grants)),
-		Units:       sessionUnits(me),
+		Person:        personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
+		PasswordSet:   p.PasswordSet,
+		LineLinked:    linked,
+		LineAvailable: c.lineAvailable(),
+		Grants:        make([]grantBody, 0, len(grants)),
+		Units:         sessionUnits(me),
 	}
 	for _, g := range grants {
 		b.Grants = append(b.Grants, grantBody{UnitID: g.UnitID, Permissions: g.Permissions})
```

Change `src/server/internal/notice/notice.go`:

```diff
diff --git a/src/server/internal/notice/notice.go b/src/server/internal/notice/notice.go
index 37472da..e3b73e7 100644
--- a/src/server/internal/notice/notice.go
+++ b/src/server/internal/notice/notice.go
@@ -58,8 +58,10 @@ func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, erro
 	return int(tag.RowsAffected()), nil
 }
 
-// List returns person personID's newest MaxListed notices, newest first,
-// and how many of all theirs are unread.
+// List returns MaxListed of person personID's notices, unread first, then
+// newest first, and how many of all theirs are unread. Listing unread
+// notices first means none is out of reach: once the listed ones are
+// marked read, the next List shows the older unread ones (AC-10).
 func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unread int, err error) {
 	if err := db.CheckID(personID); err != nil {
 		return nil, 0, fmt.Errorf("list notices: %w", err)
@@ -70,7 +72,7 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 		FROM notifications n
 		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
 		WHERE n.person_id = $1
-		ORDER BY n.created_at DESC, n.id DESC
+		ORDER BY n.read_at IS NULL DESC, n.created_at DESC, n.id DESC
 		LIMIT $2`, personID, MaxListed)
 	if err != nil {
 		return nil, 0, fmt.Errorf("list notices: %w", err)
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated `src/api/schema.ts`.

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/line.go \
  src/server/internal/httpapi/notices.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/session_line_test.go \
  src/server/internal/notice/notice.go \
  src/server/internal/notice/notice_test.go \
  src/web/src/api/schema.ts \
  src/web/src/test/session.ts
git commit -m "<ticket> feat: say whether LINE can be linked; list unread notices first"
```

---

### Task 5: Open a shift's detail in the browser (AC-21, AC-11, AC-57)

The vein detail at `/shifts/detail?id=…`, first because the list, the
calendar and the dashboard all lead to it.

- **`src/api/veins.ts`:** the listing views' types and query keys;
  `useVein(id)`, which asks only for an ID that looks like one and keeps
  nothing after the screen closes; `unitPath`; and `veinLink`.
- **Shared pieces:**
  - `ShiftBadge` is the type's colour as an SVG `fill` (the CSP forbids
    `style`) and its code, or "?" for an unknown type.
  - `ShiftTimes` gives start and end in the organisation's zone.
  - `NextDay` moves out of `RosterScreen`, unchanged.
- **The screen** lists:
  - the unit path (`Hospital › Medicine › Ward 5`), the date in long form,
    the type with its badge, and the times;
  - the track, the minimum rank, the holder or "Vacancy", and the status,
    noting a Draft;
  - the history: each event's time, what happened and who did it, and
    each change as `field: from → to`.

  An ID that is missing, malformed or answered 404 shows "not found".
  Thai shows Buddhist-era dates (AC-11), and times stay in the hospital's
  zone in any browser zone (AC-57).

**Files:**
- Create: `src/web/app/(member)/shifts/detail/page.tsx`, `src/web/src/api/veins.ts`, `src/web/src/components/NextDay.tsx`, `src/web/src/components/ShiftBadge.tsx`, `src/web/src/components/ShiftTimes.tsx`, `src/web/src/screens/VeinDetailScreen.tsx`
- Modify: `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/RosterScreen.tsx`
- Test: `src/web/src/screens/VeinDetailScreen.test.tsx`, `src/web/src/test/veins.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/VeinDetailScreen.test.tsx`:

```tsx
import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, detail, vein, veinPath } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinDetailScreen } from './VeinDetailScreen';

// open serves what the shift's page reads, and the given replies.
function open(replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...replies,
  });
}

// facts returns the screen's terms and what each says.
function facts(): Record<string, string> {
  const out: Record<string, string> = {};
  for (const dt of screen.getAllByRole('term')) {
    out[dt.textContent] = dt.nextElementSibling?.textContent ?? '';
  }
  return out;
}

describe('AC-21 a shift’s detail', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-21 shows the unit path, date, type and times, track and minimum rank, holder and status', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('heading', { name: 'History' })).toBeInTheDocument();
    expect(facts()).toEqual({
      Unit: 'Wattana › Medicine › Ward 5',
      Date: 'Mon, Nov 2, 2026',
      Type: 'ช Morning',
      Times: '08:00–16:00',
      Track: 'Nursing',
      'Minimum rank': 'RN',
      Holder: 'Ann',
      Status: 'As rostered',
    });
  });

  it('AC-21 shows its history, oldest first, with who changed what', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    const history = (await screen.findAllByRole('list'))[0] as HTMLElement;
    const events = within(history)
      .getAllByRole('listitem')
      .filter((li) => li.parentElement === history);
    expect(events.map((li) => li.firstChild?.textContent)).toEqual([
      'Oct 20, 2026, 09:00',
      'Oct 20, 2026, 09:30',
      'Oct 20, 2026, 10:00',
    ]);
    expect(events[0]).toHaveTextContent('Rosa added this shift');
    expect(
      within(events[0] as HTMLElement)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual([
      'Date: — → Sun, Nov 1, 2026',
      'Type: — → ช Morning',
      'Holder: — → Ann',
      'Minimum rank: — → RN',
    ]);
    expect(events[1]).toHaveTextContent(
      'Rosa changed this shiftDate: Sun, Nov 1, 2026 → Mon, Nov 2, 2026',
    );
    expect(events[2]).toHaveTextContent('Rosa published the roster');
    expect(within(events[2] as HTMLElement).queryByRole('list')).not.toBeInTheDocument();
  });

  it('AC-21 says a vacancy has no holder, and a Draft is not published', async () => {
    const vacancy = vein(annNight.id, night, 3, null);
    open({
      [`GET ${veinPath(annNight.id)}`]: () =>
        json(detail({ rosterStatus: 'draft', history: [] }, vacancy)),
    });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annNight.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()).toMatchObject({
      Holder: 'Vacancy',
      Status: 'Vacancy · Draft, not published yet',
      Times: '20:00–08:00',
    });
    expect(screen.getByRole('img', { name: '(next day)' })).toBeInTheDocument();
  });

  it('AC-21 says a shift it cannot show does not exist, or is not the person’s to see', async () => {
    open({ [`GET ${veinPath()}`]: () => apiError(404, 'not_found') });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'This shift does not exist, or it is not yours to see.',
    );
  });

  it('AC-21 asks for nothing when the link names no shift', async () => {
    const seen = open({});
    renderAt(<VeinDetailScreen />, '/shifts/detail?id=nothing');
    expect(await screen.findByRole('alert')).toHaveTextContent('This shift does not exist');
    expect(seen.map((r) => r.path)).not.toContain(veinPath('nothing'));
  });
});

describe('AC-11 and AC-57 a shift’s dates and times', () => {
  browserZone('America/New_York');

  it('AC-11 shows Thai with Buddhist-era years, and times in the hospital’s zone', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    const f = facts();
    expect(f['วันที่']).toContain('2569');
    expect(f['วันที่']).not.toContain('2026');
    expect(f['เวลา']).toBe('08:00–16:00');
    expect(f['ผู้รับเวร']).toBe('Ann');
    expect(screen.getByText('Rosa เพิ่มเวรนี้')).toBeInTheDocument();
  });
});
```

Create `src/web/src/test/veins.ts`:

```ts
import type { Vein, VeinDetail } from '../api/veins';
import { morning, nursing, ward } from './admin';
import { ann, month, night } from './roster';

// The listing views' fixture: shifts of Ward 5 in the roster fixture's
// month, as the API gives them, in Bangkok's offset. Plain data: no test of
// it reads the clock.

// vein is holder's shift of type on day of the month, rostered to them.
export function vein(
  id: string,
  type: { id?: string; start: string; lengthMinutes: number },
  day: number,
  holder: { id: string; name: string } | null = ann,
  overrides: Partial<Vein> = {},
): Vein {
  const date = `${month}-${String(day).padStart(2, '0')}`;
  const startsAt = `${date}T${type.start}:00+07:00`;
  const end = new Date(new Date(startsAt).getTime() + type.lengthMinutes * 60_000 + 7 * 3_600_000);
  return {
    id,
    unitId: ward.id,
    date,
    shiftTypeId: type.id ?? '',
    trackId: nursing.id,
    minRankId: nursing.ranks[1]?.id ?? '',
    startsAt,
    endsAt: `${end.toISOString().slice(0, 19)}+07:00`,
    ...(holder ? { holder: { id: holder.id, name: holder.name } } : {}),
    status: holder ? 'rostered' : 'vacancy',
    ...overrides,
  };
}

export const annMorning = vein('00000000-0000-4000-8000-000000000061', morning, 2);
export const annNight = vein('00000000-0000-4000-8000-000000000062', night, 3);

// detail is base, by default annMorning, with its history: added on the
// 1st, moved to the 2nd, then published, changed by overrides.
export function detail(overrides: Partial<VeinDetail> = {}, base: Vein = annMorning): VeinDetail {
  return {
    ...base,
    rosterStatus: 'published',
    timeZone: 'Asia/Bangkok',
    history: [
      {
        at: '2026-10-20T09:00:00+07:00',
        action: 'shift.created',
        actor: 'Rosa',
        changes: [
          { field: 'date', to: `${month}-01` },
          { field: 'shiftType', to: morning.id ?? '' },
          { field: 'holder', to: ann.name },
          { field: 'minRank', to: nursing.ranks[1]?.id ?? '' },
        ],
      },
      {
        at: '2026-10-20T09:30:00+07:00',
        action: 'shift.updated',
        actor: 'Rosa',
        changes: [{ field: 'date', from: `${month}-01`, to: `${month}-02` }],
      },
      { at: '2026-10-20T10:00:00+07:00', action: 'roster.published', actor: 'Rosa', changes: [] },
    ],
    ...overrides,
  };
}

// veinPath is the API path of shift id.
export function veinPath(id = annMorning.id): string {
  return `/api/v1/shifts/${id}`;
}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/VeinDetailScreen.test.tsx`

Expected: it fails to import `./VeinDetailScreen` and `../api/veins`.

- [ ] **Step 3: Implement**

Create `src/web/app/(member)/shifts/detail/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../../src/components/Loading';
import { VeinDetailScreen } from '../../../../src/screens/VeinDetailScreen';

// A shift's page names it in the query string (?id=…), which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function VeinDetailPage() {
  return (
    <Suspense fallback={<Loading />}>
      <VeinDetailScreen />
    </Suspense>
  );
}
```

Create `src/web/src/api/veins.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import type { Unit } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type Vein = components['schemas']['Vein'];
export type VeinDetail = components['schemas']['VeinDetail'];
export type VeinEvent = components['schemas']['VeinEvent'];
export type VeinChange = components['schemas']['VeinChange'];

// veinKeys are the query keys of the listing views' data (Plan 5).
export const veinKeys = {
  all: ['veins'] as const,
  detail: (id: string) => ['veins', 'detail', id] as const,
};

// idPattern is the form of an ID the API gives: a UUID.
const idPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// isID reports whether s can name a shift, so that a link with no ID, or a
// mangled one, asks the API nothing.
export function isID(s: string): boolean {
  return idPattern.test(s);
}

// useVein is one shift with its history (AC-21). It names staff, so the
// cache drops it as soon as no screen shows it (gcTime 0).
export function useVein(id: string) {
  return useQuery({
    queryKey: veinKeys.detail(id),
    queryFn: async () => unwrap(await api.GET('/shifts/{id}', { params: { path: { id } } })),
    enabled: isID(id),
    gcTime: 0,
  });
}

// unitPath is unit id and the units above it, from the root down, as units
// holds them; empty for a unit it does not hold.
export function unitPath(units: Unit[], id: string): Unit[] {
  const byId = new Map(units.map((u) => [u.id, u]));
  const path: Unit[] = [];
  for (let u = byId.get(id); u !== undefined; u = u.parentId ? byId.get(u.parentId) : undefined) {
    path.unshift(u);
    if (path.length > units.length) {
      break; // a cycle, which the API never answers
    }
  }
  return path;
}

// veinLink is the page of one shift.
export function veinLink(id: string): string {
  return `/shifts/detail?${new URLSearchParams({ id }).toString()}`;
}
```

Create `src/web/src/components/NextDay.tsx`:

```tsx
'use client';

import { useTranslation } from 'react-i18next';

// NextDay marks a shift that ends on the day after it starts (AC-57). It
// is an element with the marker as its accessible name, which screen
// readers announce, and which the stylesheet shows after the times; it
// adds no text of its own, so the shift's line reads as it did.
export function NextDay() {
  const { t } = useTranslation();
  return (
    <span
      role="img"
      aria-label={t('roster.nextDay')}
      className="ms-1 after:content-[attr(aria-label)]"
    />
  );
}
```

Create `src/web/src/components/ShiftBadge.tsx`:

```tsx
'use client';

import type { ShiftType } from '../api/admin';

// ShiftBadge shows a shift's type by its colour and code, such as a yellow
// ช. The colour is an SVG fill, which the CSP allows where a style would
// not be; it is decoration, so screen readers read the code alone. A type
// the app does not know yet shows as ?.
export function ShiftBadge({ type }: { type: ShiftType | undefined }) {
  return (
    <span className="inline-flex items-center gap-1 font-medium">
      {type && (
        <svg width="10" height="10" aria-hidden="true" className="shrink-0">
          <rect width="10" height="10" rx="2" fill={type.colour} />
        </svg>
      )}
      {type?.code ?? '?'}
    </span>
  );
}
```

Create `src/web/src/components/ShiftTimes.tsx`:

```tsx
'use client';

import { useTranslation } from 'react-i18next';
import { dateAt, formatTime } from '../i18n/format';
import { NextDay } from './NextDay';

// ShiftTimes shows when a shift starts and ends, 24-hour, in the
// organisation's time zone, never the browser's (AC-57), marking an end on
// the next day.
export function ShiftTimes({
  shift,
  zone,
}: {
  shift: { date: string; startsAt: string; endsAt: string };
  zone: string;
}) {
  const { i18n } = useTranslation();
  const lng = i18n.language;
  return (
    <span>
      {formatTime(shift.startsAt, zone, lng)}–{formatTime(shift.endsAt, zone, lng)}
      {dateAt(shift.endsAt, zone) !== shift.date && <NextDay />}
    </span>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index d4367ea..63bfe3a 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -460,5 +460,39 @@
     "older": "{{count}} older unread notices are not shown here.",
     "older_one": "1 older unread notice is not shown here.",
     "markRead": "Mark all as read"
+  },
+  "vein": {
+    "home": "Back to home",
+    "title": "Shift",
+    "notFound": "This shift does not exist, or it is not yours to see.",
+    "unit": "Unit",
+    "date": "Date",
+    "type": "Type",
+    "times": "Times",
+    "track": "Track",
+    "minRank": "Minimum rank",
+    "holder": "Holder",
+    "vacancy": "Vacancy",
+    "status": "Status",
+    "statuses": {
+      "rostered": "As rostered",
+      "traded": "Traded",
+      "vacancy": "Vacancy"
+    },
+    "draft": "Draft, not published yet",
+    "history": "History",
+    "actions": {
+      "created": "{{actor}} added this shift",
+      "updated": "{{actor}} changed this shift",
+      "published": "{{actor}} published the roster",
+      "other": "{{actor}} changed this shift"
+    },
+    "fields": {
+      "date": "Date",
+      "shiftType": "Type",
+      "holder": "Holder",
+      "minRank": "Minimum rank"
+    },
+    "change": "{{field}}: {{from}} → {{to}}"
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index d9e22f6..4766ee4 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -457,5 +457,39 @@
     "open": "เปิดตารางเวร",
     "older": "ยังมีการแจ้งเตือนที่เก่ากว่านี้และยังไม่อ่านอีก {{count}} รายการ ซึ่งไม่ได้แสดงไว้ที่นี่",
     "markRead": "ทำเครื่องหมายว่าอ่านแล้วทั้งหมด"
+  },
+  "vein": {
+    "home": "กลับหน้าแรก",
+    "title": "รายละเอียดเวร",
+    "notFound": "ไม่พบเวรนี้ หรือคุณไม่มีสิทธิ์ดูเวรนี้",
+    "unit": "หน่วยงาน",
+    "date": "วันที่",
+    "type": "ประเภทเวร",
+    "times": "เวลา",
+    "track": "สายงาน",
+    "minRank": "ระดับขั้นต่ำ",
+    "holder": "ผู้รับเวร",
+    "vacancy": "เวรว่าง",
+    "status": "สถานะ",
+    "statuses": {
+      "rostered": "ตามตารางเวร",
+      "traded": "แลกแล้ว",
+      "vacancy": "เวรว่าง"
+    },
+    "draft": "ฉบับร่าง ยังไม่ประกาศ",
+    "history": "ประวัติ",
+    "actions": {
+      "created": "{{actor}} เพิ่มเวรนี้",
+      "updated": "{{actor}} แก้ไขเวรนี้",
+      "published": "{{actor}} ประกาศตารางเวร",
+      "other": "{{actor}} เปลี่ยนแปลงเวรนี้"
+    },
+    "fields": {
+      "date": "วันที่",
+      "shiftType": "ประเภทเวร",
+      "holder": "ผู้รับเวร",
+      "minRank": "ระดับขั้นต่ำ"
+    },
+    "change": "{{field}}: {{from}} → {{to}}"
   }
 }
```

Change `src/web/src/screens/RosterScreen.tsx`:

```diff
diff --git a/src/web/src/screens/RosterScreen.tsx b/src/web/src/screens/RosterScreen.tsx
index 933c818..52719cb 100644
--- a/src/web/src/screens/RosterScreen.tsx
+++ b/src/web/src/screens/RosterScreen.tsx
@@ -9,6 +9,7 @@ import { ApiError } from '../api/client';
 import { useOrg, useSession } from '../api/queries';
 import { rosterKeys, rosterUnits, usePublish, useRoster, type Roster } from '../api/roster';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { NextDay } from '../components/NextDay';
 import { UnitSelect } from '../components/UnitSelect';
 import {
   addMonths,
@@ -314,21 +315,6 @@ function RosterView({
   );
 }
 
-// NextDay marks a shift that ends on the day after it starts (AC-57). It
-// is an element with the marker as its accessible name, which screen
-// readers announce, and which the stylesheet shows after the times; it
-// adds no text of its own, so the shift's line reads as it did.
-function NextDay() {
-  const { t } = useTranslation();
-  return (
-    <span
-      role="img"
-      aria-label={t('roster.nextDay')}
-      className="ms-1 after:content-[attr(aria-label)]"
-    />
-  );
-}
-
 // PublishBar offers a Draft's publishing to its Roster Manager (AC-14). A
 // refusal because the roster changed since, stale, says it is reloaded, as
 // useChange does, so the next press publishes what is then shown; the
```

Create `src/web/src/screens/VeinDetailScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useTracks, useUnits, type ShiftType, type Track } from '../api/admin';
import { ApiError } from '../api/client';
import { isID, unitPath, useVein, type VeinChange, type VeinEvent } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { ShiftBadge } from '../components/ShiftBadge';
import { ShiftTimes } from '../components/ShiftTimes';
import { formatDate, formatInstant, isTimeZone } from '../i18n/format';

// VeinDetailScreen shows one shift, which /shifts/detail?id=… names (AC-21):
// its unit with the units above it, date, type and times, track and minimum
// rank, holder and status, and its history, oldest first. Dates are in the
// reader's language, in Thai with Buddhist-era years (AC-11); times are in
// the organisation's time zone (AC-57). A shift the person may not see
// reads as one that does not exist, as the API answers it. It reads the
// query string, so its page renders it inside a Suspense boundary.
export function VeinDetailScreen() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const id = useSearchParams().get('id') ?? '';
  const vein = useVein(id);
  const units = useUnits();
  const tracks = useTracks();
  const types = useShiftTypes();
  const error = vein.error ?? units.error ?? tracks.error ?? types.error;
  const missing = !isID(id) || (vein.error instanceof ApiError && vein.error.code === 'not_found');
  const v = vein.data;
  const loading =
    !missing && !error && (!v || units.isPending || tracks.isPending || types.isPending);
  const type = types.data?.find((st) => st.id === v?.shiftTypeId);
  const track = tracks.data?.find((tr) => tr.id === v?.trackId);
  const zone = v?.timeZone ?? '';
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('vein.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('vein.title')}</h1>
      {missing ? <p role="alert">{t('vein.notFound')}</p> : <ErrorMessage error={error} />}
      {loading && <p>{t('app.loading')}</p>}
      {v && !loading && !isTimeZone(zone) && (
        <p role="alert" className="text-red-700">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {v && !loading && isTimeZone(zone) && (
        <>
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
            <dt className="font-medium">{t('vein.unit')}</dt>
            <dd>
              {unitPath(units.data ?? [], v.unitId)
                .map((u) => u.name)
                .join(' › ')}
            </dd>
            <dt className="font-medium">{t('vein.date')}</dt>
            <dd>{formatDate(v.date, lng)}</dd>
            <dt className="font-medium">{t('vein.type')}</dt>
            <dd>
              <ShiftBadge type={type} /> {type?.label}
            </dd>
            <dt className="font-medium">{t('vein.times')}</dt>
            <dd>
              <ShiftTimes shift={v} zone={zone} />
            </dd>
            <dt className="font-medium">{t('vein.track')}</dt>
            <dd>{track?.name}</dd>
            <dt className="font-medium">{t('vein.minRank')}</dt>
            <dd>{track?.ranks.find((r) => r.id === v.minRankId)?.name}</dd>
            <dt className="font-medium">{t('vein.holder')}</dt>
            <dd>{v.holder?.name ?? t('vein.vacancy')}</dd>
            <dt className="font-medium">{t('vein.status')}</dt>
            <dd>
              {t(`vein.statuses.${v.status}`)}
              {v.rosterStatus === 'draft' && ` · ${t('vein.draft')}`}
            </dd>
          </dl>
          <h2 className="font-semibold">{t('vein.history')}</h2>
          <ol className="flex flex-col gap-2">
            {v.history.map((e, i) => (
              <li key={i}>
                <span className="block text-sm text-slate-600">
                  {formatInstant(e.at, zone, lng)}
                </span>
                {t(`vein.actions.${actionKey(e)}`, { actor: e.actor })}
                {e.changes.length > 0 && (
                  <ul className="ms-4 list-disc text-sm">
                    {e.changes.map((c) => (
                      <li key={c.field}>
                        {t('vein.change', {
                          field: t(`vein.fields.${c.field}`),
                          from: valueOf(c, 'from', lng, types.data ?? [], tracks.data ?? []),
                          to: valueOf(c, 'to', lng, types.data ?? [], tracks.data ?? []),
                        })}
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ol>
        </>
      )}
    </section>
  );
}

// actionKey is the text key of an event's action; one this app does not
// know yet reads as a change.
function actionKey(e: VeinEvent): 'created' | 'updated' | 'published' | 'other' {
  switch (e.action) {
    case 'shift.created':
      return 'created';
    case 'shift.updated':
      return 'updated';
    case 'roster.published':
      return 'published';
    default:
      return 'other';
  }
}

// valueOf is one side of a change as the reader reads it: a date in their
// language, a shift type by its code and label, a rank by its name, a
// holder by the name the API gives, and — for none.
function valueOf(
  c: VeinChange,
  side: 'from' | 'to',
  language: string,
  types: ShiftType[],
  tracks: Track[],
): string {
  const value = c[side];
  if (value === undefined || value === '') {
    return '—';
  }
  switch (c.field) {
    case 'date':
      return formatDate(value, language);
    case 'shiftType': {
      const st = types.find((x) => x.id === value);
      return st ? `${st.code} ${st.label}` : '?';
    }
    case 'minRank':
      return tracks.flatMap((tr) => tr.ranks).find((r) => r.id === value)?.name ?? '?';
    case 'holder':
      return value;
  }
}
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/shifts/detail` among the
exported pages.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add 'src/web/app/(member)/shifts/detail/page.tsx' \
  src/web/src/api/veins.ts \
  src/web/src/components/NextDay.tsx \
  src/web/src/components/ShiftBadge.tsx \
  src/web/src/components/ShiftTimes.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/RosterScreen.tsx \
  src/web/src/screens/VeinDetailScreen.test.tsx \
  src/web/src/screens/VeinDetailScreen.tsx \
  src/web/src/test/veins.ts
git commit -m "<ticket> feat: open a shift's detail in the browser"
```

---

### Task 6: Show a day's vein list (AC-20, AC-11, AC-57)

The vein list at `/shifts?date=…&tab=…`.

- **Day:** by default, today in the organisation's zone (D9). Previous
  day and Next day replace the URL, so Back leaves the list.
- **Tabs:** Mine (`useMyShifts` for the day) and My unit's roster
  (`useUnitShifts`, kept in no cache). The tab is kept in the URL; Open for
  me comes with Plan 8.
- **Rows:** each row (`VeinRow`) links to the shift and shows the badge,
  the times, the status, and "unit · holder" or "unit · Vacancy". Each
  tab has its own text for an empty day.
- **`format.ts`** gains:
  - `isDate`;
  - `todayAt(now, zone)`;
  - `addDays`;
  - `formatLongDate`, which gives `วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569` in
    Thai.
- **URL state** (D10):
  - `useQueryParams(names)` is the one helper over `useSearchParams` and
    `router.replace`;
  - `useRosterParams` becomes a wrapper of it, with its tests unchanged;
  - the TypeScript standards stop naming nuqs.
- The detail screen's date links to its day's list.

**Files:**
- Create: `src/web/app/(member)/shifts/page.tsx`, `src/web/src/components/VeinRow.tsx`, `src/web/src/screens/VeinListScreen.tsx`, `src/web/src/screens/useQueryParams.ts`
- Modify: `src/web/src/api/veins.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/format.ts`, `src/web/src/i18n/th.json`, `src/web/src/screens/VeinDetailScreen.tsx`, `.claude/skills/typescript-standards/SKILL.md`, `src/web/src/screens/useRosterParams.ts`
- Test: `src/web/src/i18n/format.test.ts`, `src/web/src/screens/VeinDetailScreen.test.tsx`, `src/web/src/screens/VeinListScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Change `src/web/src/i18n/format.test.ts`:

```diff
diff --git a/src/web/src/i18n/format.test.ts b/src/web/src/i18n/format.test.ts
index 814bcb6..92a2613 100644
--- a/src/web/src/i18n/format.test.ts
+++ b/src/web/src/i18n/format.test.ts
@@ -1,16 +1,20 @@
 import { browserZone } from '../test/zone';
 import {
+  addDays,
   addMonths,
   dateAt,
   dateOf,
   daysIn,
   formatDate,
   formatInstant,
+  formatLongDate,
   formatMonth,
   formatTime,
+  isDate,
   isMonth,
   isTimeZone,
   monthAt,
+  todayAt,
 } from './format';
 
 // The dates below are plain data: nothing here reads the clock.
@@ -94,3 +98,27 @@ describe('AC-11 months and dates in Thai and English', () => {
     ]);
   });
 });
+
+describe('AC-11 and AC-57 days', () => {
+  it('AC-11 writes a day out in Thai with its Buddhist-era year', () => {
+    expect(formatLongDate('2026-11-02', 'th')).toBe('วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569');
+    expect(formatLongDate('2026-11-02', 'en')).toBe('Monday, November 2, 2026');
+  });
+
+  it('counts days across a month’s and a year’s turn', () => {
+    expect(addDays('2026-11-30', 1)).toBe('2026-12-01');
+    expect(addDays('2027-01-01', -1)).toBe('2026-12-31');
+    expect(addDays('2028-02-28', 1)).toBe('2028-02-29');
+    expect(
+      ['2028-02-29', '2026-02-29', '2026-11-31', '1999-12-31', '2026-11-1'].map(isDate),
+    ).toEqual([true, false, false, false, false]);
+  });
+
+  it('AC-57 takes today from the organisation’s zone', () => {
+    // 18:00 UTC on 1 November is 2 November in Bangkok.
+    const at = new Date(Date.UTC(2026, 10, 1, 18));
+    expect(todayAt(at, 'Asia/Bangkok')).toBe('2026-11-02');
+    expect(todayAt(at, 'America/New_York')).toBe('2026-11-01');
+    expect(todayAt(at, 'Mars/Olympus')).toBe('');
+  });
+});
```

Change `src/web/src/screens/VeinDetailScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/VeinDetailScreen.test.tsx b/src/web/src/screens/VeinDetailScreen.test.tsx
index 71eaf70..aab0709 100644
--- a/src/web/src/screens/VeinDetailScreen.test.tsx
+++ b/src/web/src/screens/VeinDetailScreen.test.tsx
@@ -48,6 +48,10 @@ describe('AC-21 a shift’s detail', () => {
       Holder: 'Ann',
       Status: 'As rostered',
     });
+    expect(screen.getByRole('link', { name: 'All shifts of this day' })).toHaveAttribute(
+      'href',
+      `/shifts?date=${annMorning.date}`,
+    );
   });
 
   it('AC-21 shows its history, oldest first, with who changed what', async () => {
```

Create `src/web/src/screens/VeinListScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, units, ward } from '../test/admin';
import { json, type Reply } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinListScreen } from './VeinListScreen';

const day = `${month}-02`;
const cat = { id: '00000000-0000-4000-8000-000000000032', name: 'Cat' };

// open serves what the vein list reads, and the given replies; requests
// records each request's path and query.
function open(replies: Record<string, Reply>) {
  const requests: string[] = [];
  const seen = serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...Object.fromEntries(
      Object.entries(replies).map(([k, reply]) => [
        k,
        (r: Request) => {
          const u = new URL(r.url);
          requests.push(u.pathname + u.search);
          return reply(r);
        },
      ]),
    ),
  });
  return { seen, requests };
}

const veins =
  (...shifts: ReturnType<typeof vein>[]) =>
  () =>
    json({ timeZone: 'Asia/Bangkok', shifts });

// rows returns the text of each row of the tab's list.
async function rows(): Promise<string[]> {
  const panel = await screen.findByRole('tabpanel');
  const list = await within(panel).findByRole('list');
  return within(list)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

describe('AC-20 the vein list of a day', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-20 shows the person’s own shifts first, each with its type, times, status, unit and holder', async () => {
    const { requests } = open({ 'GET /api/v1/my-shifts': veins(annMorning) });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    expect(await rows()).toEqual(['ช08:00–16:00As rosteredWard 5 · Ann']);
    expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('link', { name: /08:00–16:00/ })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
    expect(screen.getByRole('heading', { name: 'Monday, November 2, 2026' })).toBeInTheDocument();
  });

  it('AC-20 shows the units’ roster of the day, a vacancy included, and keeps the tab in the URL', async () => {
    const { requests } = open({
      'GET /api/v1/my-shifts': veins(annMorning),
      'GET /api/v1/unit-shifts': veins(
        annMorning,
        vein('00000000-0000-4000-8000-000000000063', night, 2, cat),
        vein('00000000-0000-4000-8000-000000000064', night, 2, null),
      ),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    await rows();
    await userEvent.click(screen.getByRole('tab', { name: 'My unit’s roster' }));
    await waitFor(async () => {
      expect(await rows()).toEqual([
        'ช08:00–16:00As rosteredWard 5 · Ann',
        'ด20:00–08:00As rosteredWard 5 · Cat',
        'ด20:00–08:00VacancyWard 5 · Vacancy',
      ]);
    });
    expect(location()).toBe(`/shifts?date=${day}&tab=unit`);
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
    expect(requests).toContain(`/api/v1/unit-shifts?date=${day}`);
  });

  it('AC-20 moves to the next and the previous day', async () => {
    const { requests } = open({ 'GET /api/v1/my-shifts': veins() });
    renderAt(<VeinListScreen />, `/shifts?date=${month}-30`);
    expect(await screen.findByText('You have no shift on this day.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next day' }));
    expect(
      await screen.findByRole('heading', { name: 'Tuesday, December 1, 2026' }),
    ).toBeInTheDocument();
    expect(location()).toBe('/shifts?date=2026-12-01');
    await userEvent.click(screen.getByRole('button', { name: 'Previous day' }));
    await waitFor(() => {
      expect(location()).toBe(`/shifts?date=${month}-30`);
    });
    expect(requests).toContain('/api/v1/my-shifts?from=2026-12-01&to=2026-12-01');
  });

  it('AC-20 says when the units have no published shift on the day', async () => {
    open({ 'GET /api/v1/unit-shifts': veins() });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    expect(
      await screen.findByText('Your units have no published shift on this day.'),
    ).toBeInTheDocument();
  });
});

describe('AC-11 and AC-57 the day in the hospital’s calendar and zone', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-57 opens on today in the hospital’s zone, not the browser’s', async () => {
    // 18:00 UTC on 1 November is 2 November in Bangkok, still 1 November
    // in the browser's New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 18)));
    const { requests } = open({ 'GET /api/v1/my-shifts': veins(annNight) });
    renderAt(<VeinListScreen />, '/shifts');
    expect(await screen.findByRole('heading', { name: /2 พฤศจิกายน/ })).toBeInTheDocument();
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
  });

  it('AC-11 writes the day in Thai with its Buddhist-era year', async () => {
    open({ 'GET /api/v1/my-shifts': veins(annNight) });
    renderAt(<VeinListScreen />, `/shifts?date=${month}-03`);
    expect(
      await screen.findByRole('heading', { name: 'วันอังคารที่ 3 พฤศจิกายน พ.ศ. 2569' }),
    ).toBeInTheDocument();
    expect(await rows()).toEqual(['ด20:00–08:00ตามตารางเวรWard 5 · Ann']);
    expect(screen.getByRole('img', { name: '(วันถัดไป)' })).toBeInTheDocument();
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/VeinListScreen.test.tsx src/i18n/format.test.ts src/screens/VeinDetailScreen.test.tsx`

Expected: `VeinListScreen` cannot be imported; `todayAt`, `addDays` and
`formatLongDate` are not exported; the detail test finds no link to the day.

- [ ] **Step 3: Implement**

Create `src/web/app/(member)/shifts/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { VeinListScreen } from '../../../src/screens/VeinListScreen';

// The vein list keeps its day and tab in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function VeinListPage() {
  return (
    <Suspense fallback={<Loading />}>
      <VeinListScreen />
    </Suspense>
  );
}
```

Change `src/web/src/api/veins.ts`:

```diff
diff --git a/src/web/src/api/veins.ts b/src/web/src/api/veins.ts
index 172b190..68ebd2f 100644
--- a/src/web/src/api/veins.ts
+++ b/src/web/src/api/veins.ts
@@ -1,9 +1,11 @@
 import { useQuery } from '@tanstack/react-query';
+import { isDate } from '../i18n/format';
 import type { Unit } from './admin';
 import { api, unwrap } from './client';
 import type { components } from './schema';
 
 export type Vein = components['schemas']['Vein'];
+export type Veins = components['schemas']['Veins'];
 export type VeinDetail = components['schemas']['VeinDetail'];
 export type VeinEvent = components['schemas']['VeinEvent'];
 export type VeinChange = components['schemas']['VeinChange'];
@@ -11,6 +13,8 @@ export type VeinChange = components['schemas']['VeinChange'];
 // veinKeys are the query keys of the listing views' data (Plan 5).
 export const veinKeys = {
   all: ['veins'] as const,
+  mine: (from: string, to: string) => ['veins', 'mine', from, to] as const,
+  unit: (date: string) => ['veins', 'unit', date] as const,
   detail: (id: string) => ['veins', 'detail', id] as const,
 };
 
@@ -52,3 +56,40 @@ export function unitPath(units: Unit[], id: string): Unit[] {
 export function veinLink(id: string): string {
   return `/shifts/detail?${new URLSearchParams({ id }).toString()}`;
 }
+
+// useMyShifts is the person's own shifts in published rosters dated from
+// from to to, YYYY-MM-DD, inclusive, at most six weeks (AC-18, AC-19); it
+// waits for both.
+export function useMyShifts(from: string, to: string) {
+  return useQuery({
+    queryKey: veinKeys.mine(from, to),
+    queryFn: async () => unwrap(await api.GET('/my-shifts', { params: { query: { from, to } } })),
+    enabled: isDate(from) && isDate(to),
+  });
+}
+
+// useUnitShifts is the shifts of the person's units on date, YYYY-MM-DD, in
+// published rosters (AC-20). They name staff, so the cache drops them as
+// soon as no screen shows them (gcTime 0).
+export function useUnitShifts(date: string, enabled = true) {
+  return useQuery({
+    queryKey: veinKeys.unit(date),
+    queryFn: async () => unwrap(await api.GET('/unit-shifts', { params: { query: { date } } })),
+    enabled: enabled && isDate(date),
+    gcTime: 0,
+  });
+}
+
+// VeinTab is a tab of the vein list: the person's own shifts, or their
+// units' roster for the day. Open for me is Plan 8's (AC-20, Stage 2).
+export type VeinTab = 'mine' | 'unit';
+
+// dayLink is the vein list of date, YYYY-MM-DD, at tab, by default the
+// person's own shifts.
+export function dayLink(date: string, tab: VeinTab = 'mine'): string {
+  const query = new URLSearchParams({ date });
+  if (tab !== 'mine') {
+    query.set('tab', tab);
+  }
+  return `/shifts?${query.toString()}`;
+}
```

Create `src/web/src/components/VeinRow.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import type { ShiftType, Unit } from '../api/admin';
import { veinLink, type Vein } from '../api/veins';
import { formatDate } from '../i18n/format';
import { ShiftBadge } from './ShiftBadge';
import { ShiftTimes } from './ShiftTimes';

// VeinRow is one shift of a list, a link to the shift (AC-20): its type
// and times in the organisation's zone, its status, and its unit and
// holder, or Vacancy; with withDate, its date first, in the reader's
// language (AC-11). It wraps rather than overflow a 360 px screen (AC-12).
export function VeinRow({
  vein,
  zone,
  unit,
  type,
  withDate = false,
}: {
  vein: Vein;
  zone: string;
  unit: Unit | undefined;
  type: ShiftType | undefined;
  withDate?: boolean;
}) {
  const { t, i18n } = useTranslation();
  return (
    <Link href={veinLink(vein.id)} className="flex flex-col gap-1 py-2">
      {withDate && <span className="font-medium">{formatDate(vein.date, i18n.language)}</span>}
      <span className="flex flex-wrap items-center justify-between gap-x-2">
        <span className="flex items-center gap-2">
          <ShiftBadge type={type} />
          <ShiftTimes shift={vein} zone={zone} />
        </span>
        <span className="text-sm">{t(`vein.statuses.${vein.status}`)}</span>
      </span>
      <span className="text-sm text-slate-600">
        {t('veins.where', {
          unit: unit?.name ?? '',
          holder: vein.holder?.name ?? t('vein.vacancy'),
        })}
      </span>
    </Link>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 63bfe3a..6211d61 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -463,6 +463,7 @@
   },
   "vein": {
     "home": "Back to home",
+    "day": "All shifts of this day",
     "title": "Shift",
     "notFound": "This shift does not exist, or it is not yours to see.",
     "unit": "Unit",
@@ -494,5 +495,22 @@
       "minRank": "Minimum rank"
     },
     "change": "{{field}}: {{from}} → {{to}}"
+  },
+  "veins": {
+    "home": "Back to home",
+    "title": "Shifts of the day",
+    "days": "Days",
+    "previous": "Previous day",
+    "next": "Next day",
+    "tabs": "Lists",
+    "tab": {
+      "mine": "Mine",
+      "unit": "My unit’s roster"
+    },
+    "none": {
+      "mine": "You have no shift on this day.",
+      "unit": "Your units have no published shift on this day."
+    },
+    "where": "{{unit}} · {{holder}}"
   }
 }
```

Change `src/web/src/i18n/format.ts`:

```diff
diff --git a/src/web/src/i18n/format.ts b/src/web/src/i18n/format.ts
index ad2a883..673dfbc 100644
--- a/src/web/src/i18n/format.ts
+++ b/src/web/src/i18n/format.ts
@@ -128,3 +128,34 @@ export function dateAt(iso: string, timeZone: string): string {
     parts.find((p) => p.type === type)?.value ?? '';
   return `${part('year')}-${part('month').padStart(2, '0')}-${part('day').padStart(2, '0')}`;
 }
+
+const datePattern = /^(20\d\d)-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/;
+
+// isDate reports whether s is a date the API takes: YYYY-MM-DD, a day that
+// exists, 2000 to 2099.
+export function isDate(s: string): boolean {
+  const m = datePattern.exec(s);
+  return m !== null && Number(m[3]) <= daysIn(`${m[1] ?? ''}-${m[2] ?? ''}`);
+}
+
+// todayAt is the date it is at instant now in timeZone, YYYY-MM-DD, or ''
+// if the browser cannot read timeZone.
+export function todayAt(now: Date, timeZone: string): string {
+  return isTimeZone(timeZone) ? dateAt(now.toISOString(), timeZone) : '';
+}
+
+// addDays is the date by days after date, YYYY-MM-DD; by may be negative.
+export function addDays(date: string, by: number): string {
+  const [y, m, d] = date.split('-').map(Number);
+  return new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, (d ?? 1) + by)).toISOString().slice(0, 10);
+}
+
+// formatLongDate is a date, YYYY-MM-DD, written out with its weekday in
+// language, such as วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569.
+export function formatLongDate(date: string, language: string): string {
+  const [y, m, d] = date.split('-').map(Number);
+  return new Intl.DateTimeFormat(language, {
+    dateStyle: 'full',
+    timeZone: 'UTC',
+  }).format(new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, d ?? 1)));
+}
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 4766ee4..aaa7da5 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -460,6 +460,7 @@
   },
   "vein": {
     "home": "กลับหน้าแรก",
+    "day": "เวรทั้งหมดของวันนี้",
     "title": "รายละเอียดเวร",
     "notFound": "ไม่พบเวรนี้ หรือคุณไม่มีสิทธิ์ดูเวรนี้",
     "unit": "หน่วยงาน",
@@ -491,5 +492,22 @@
       "minRank": "ระดับขั้นต่ำ"
     },
     "change": "{{field}}: {{from}} → {{to}}"
+  },
+  "veins": {
+    "home": "กลับหน้าแรก",
+    "title": "เวรรายวัน",
+    "days": "วัน",
+    "previous": "วันก่อน",
+    "next": "วันถัดไป",
+    "tabs": "รายการเวร",
+    "tab": {
+      "mine": "ของฉัน",
+      "unit": "ตารางเวรหน่วยของฉัน"
+    },
+    "none": {
+      "mine": "วันนี้คุณไม่มีเวร",
+      "unit": "หน่วยงานของคุณไม่มีเวรที่ประกาศแล้วในวันนี้"
+    },
+    "where": "{{unit}} · {{holder}}"
   }
 }
```

Change `src/web/src/screens/VeinDetailScreen.tsx`:

```diff
diff --git a/src/web/src/screens/VeinDetailScreen.tsx b/src/web/src/screens/VeinDetailScreen.tsx
index 601e62c..ee020e3 100644
--- a/src/web/src/screens/VeinDetailScreen.tsx
+++ b/src/web/src/screens/VeinDetailScreen.tsx
@@ -5,7 +5,7 @@ import { useSearchParams } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useShiftTypes, useTracks, useUnits, type ShiftType, type Track } from '../api/admin';
 import { ApiError } from '../api/client';
-import { isID, unitPath, useVein, type VeinChange, type VeinEvent } from '../api/veins';
+import { dayLink, isID, unitPath, useVein, type VeinChange, type VeinEvent } from '../api/veins';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { ShiftBadge } from '../components/ShiftBadge';
 import { ShiftTimes } from '../components/ShiftTimes';
@@ -78,6 +78,9 @@ export function VeinDetailScreen() {
               {v.rosterStatus === 'draft' && ` · ${t('vein.draft')}`}
             </dd>
           </dl>
+          <Link href={dayLink(v.date)} className="self-start underline">
+            {t('vein.day')}
+          </Link>
           <h2 className="font-semibold">{t('vein.history')}</h2>
           <ol className="flex flex-col gap-2">
             {v.history.map((e, i) => (
```

Create `src/web/src/screens/VeinListScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits, type ShiftType, type Unit } from '../api/admin';
import { useOrg } from '../api/queries';
import { useMyShifts, useUnitShifts, type VeinTab, type Veins } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { VeinRow } from '../components/VeinRow';
import { addDays, formatLongDate, isDate, isTimeZone, todayAt } from '../i18n/format';
import { useQueryParams } from './useQueryParams';

const tabs: readonly VeinTab[] = ['mine', 'unit'];

// VeinListScreen is the vein list of one day (AC-20): /shifts?date=…&tab=…,
// by default today in the organisation's time zone and the person's own
// shifts. Its tabs are Mine and My unit's roster; Open for me comes with
// trading (Plan 8). Each row shows the shift's type, times, unit, holder or
// Vacancy, and status, and opens the shift. The day and the tab live in
// the URL; moving through days replaces it, so Back leaves the list. It
// fits a 360 px screen (AC-12).
export function VeinListScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const [params, setParams] = useQueryParams(['date', 'tab']);
  const zone = org.data?.timeZone ?? '';
  const date = isDate(params.date) ? params.date : org.data ? todayAt(new Date(), zone) : '';
  const tab: VeinTab = params.tab === 'unit' ? 'unit' : 'mine';
  const mine = useMyShifts(tab === 'mine' ? date : '', tab === 'mine' ? date : '');
  const unit = useUnitShifts(date, tab === 'unit');
  const shown = tab === 'mine' ? mine : unit;
  const units = useUnits();
  const types = useShiftTypes();
  const ids = { tabs: useId(), panel: useId() };
  const error = org.error ?? shown.error ?? units.error ?? types.error;
  const loading = !error && (shown.isLoading || units.isPending || types.isPending);
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('veins.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('veins.title')}</h1>
      {date && (
        <nav aria-label={t('veins.days')} className="flex items-center justify-between gap-2">
          <button
            type="button"
            disabled={!isDate(addDays(date, -1))}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ date: addDays(date, -1) });
            }}
          >
            {t('veins.previous')}
          </button>
          <h2 className="text-center font-semibold">{formatLongDate(date, i18n.language)}</h2>
          <button
            type="button"
            disabled={!isDate(addDays(date, 1))}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ date: addDays(date, 1) });
            }}
          >
            {t('veins.next')}
          </button>
        </nav>
      )}
      <div role="tablist" aria-label={t('veins.tabs')} className="flex gap-2 border-b">
        {tabs.map((name) => (
          <button
            key={name}
            type="button"
            role="tab"
            id={`${ids.tabs}-${name}`}
            aria-selected={tab === name}
            aria-controls={ids.panel}
            className="-mb-px border-b-2 border-transparent px-3 py-2 aria-selected:border-slate-800 aria-selected:font-semibold"
            onClick={() => {
              setParams({ tab: name === 'mine' ? '' : name });
            }}
          >
            {t(`veins.tab.${name}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={ids.panel} aria-labelledby={`${ids.tabs}-${tab}`}>
        {loading && <p>{t('app.loading')}</p>}
        <ErrorMessage error={error} />
        {shown.data && units.data && types.data && (
          <VeinRows
            veins={shown.data}
            units={units.data}
            types={types.data}
            empty={t(`veins.none.${tab}`)}
          />
        )}
      </div>
    </section>
  );
}

// VeinRows lists a day's shifts, each a link to the shift, or says there
// are none. A zone the browser cannot read is said rather than failed on.
function VeinRows({
  veins,
  units,
  types,
  empty,
}: {
  veins: Veins;
  units: Unit[];
  types: ShiftType[];
  empty: string;
}) {
  const { t } = useTranslation();
  if (!isTimeZone(veins.timeZone)) {
    return (
      <p role="alert" className="text-red-700">
        {t('roster.badZone', { zone: veins.timeZone })}
      </p>
    );
  }
  if (veins.shifts.length === 0) {
    return <p>{empty}</p>;
  }
  return (
    <ul className="flex flex-col divide-y">
      {veins.shifts.map((v) => (
        <li key={v.id}>
          <VeinRow
            vein={v}
            zone={veins.timeZone}
            unit={units.find((u) => u.id === v.unitId)}
            type={types.find((st) => st.id === v.shiftTypeId)}
          />
        </li>
      ))}
    </ul>
  );
}
```

Create `src/web/src/screens/useQueryParams.ts`:

```ts
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useCallback } from 'react';

// useQueryParams reads the named parameters of the page's query string,
// each '' when the URL leaves it out, and returns a setter that writes the
// given ones back, keeping the rest; an empty value removes its parameter.
// The setter replaces the URL rather than adding to the history, so Back
// leaves the page rather than walking its days or months. It reads
// useSearchParams, so the page renders it inside a Suspense boundary.
export function useQueryParams<K extends string>(
  names: readonly K[],
): [Record<K, string>, (change: Partial<Record<K, string>>) => void] {
  const search = useSearchParams();
  const path = usePathname();
  const router = useRouter();
  const set = useCallback(
    (change: Partial<Record<K, string>>) => {
      const next = new URLSearchParams(search);
      for (const [name, value] of Object.entries<string | undefined>(change)) {
        if (value) {
          next.set(name, value);
        } else {
          next.delete(name);
        }
      }
      const query = next.toString();
      router.replace(query ? `${path}?${query}` : path, { scroll: false });
    },
    [search, path, router],
  );
  const values = Object.fromEntries(names.map((n) => [n, search.get(n) ?? ''])) as Record<
    K,
    string
  >;
  return [values, set];
}
```

Change `.claude/skills/typescript-standards/SKILL.md`:

```diff
diff --git a/.claude/skills/typescript-standards/SKILL.md b/.claude/skills/typescript-standards/SKILL.md
index 4e9d6b5..3dc6d2d 100644
--- a/.claude/skills/typescript-standards/SKILL.md
+++ b/.claude/skills/typescript-standards/SKILL.md
@@ -76,8 +76,10 @@ app built as a static export, which vein-api serves on the API's origin.
 - Style with Tailwind utility classes. Layouts must work at 360 px wide
   without horizontal scrolling (AC-12).
 - Once a screen needs them: UI components come from shadcn/ui (Base UI),
-  copied into `src/components/ui`, and only those a screen uses; list
-  filters, the calendar month and paging live in the URL, through nuqs.
+  copied into `src/components/ui`, and only those a screen uses. List
+  filters, the calendar month, the day and paging live in the URL, through
+  `useQueryParams` (`src/screens/useQueryParams.ts`: `useSearchParams` and
+  `router.replace`, under a Suspense boundary); no URL state library.
 
 ## Tests
 
```

Change `src/web/src/screens/useRosterParams.ts`:

```diff
diff --git a/src/web/src/screens/useRosterParams.ts b/src/web/src/screens/useRosterParams.ts
index 4dc583f..7ea9a2f 100644
--- a/src/web/src/screens/useRosterParams.ts
+++ b/src/web/src/screens/useRosterParams.ts
@@ -1,35 +1,16 @@
-import { usePathname, useRouter, useSearchParams } from 'next/navigation';
-import { useCallback } from 'react';
+import { useQueryParams } from './useQueryParams';
 
 // RosterParams are the roster screen's unit ID and month, YYYY-MM, as the
 // URL holds them; each is '' when the URL leaves it out.
 export type RosterParams = { unit: string; month: string };
 
+const names = ['unit', 'month'] as const;
+
 // useRosterParams reads the roster screen's unit and month from the query
 // string (/roster?unit=…&month=…) and returns a setter that writes the
-// given ones back, keeping the rest. The setter replaces the URL rather
-// than adding to the history, so Back leaves the roster instead of walking
-// its months. It reads useSearchParams, so the page renders it inside a
-// Suspense boundary. It is the screen's one tie to the URL, which a URL
-// state library may take over later.
+// given ones back, keeping the rest, through useQueryParams: it replaces
+// the URL, so Back leaves the roster instead of walking its months, and
+// the page renders it inside a Suspense boundary.
 export function useRosterParams(): [RosterParams, (change: Partial<RosterParams>) => void] {
-  const search = useSearchParams();
-  const path = usePathname();
-  const router = useRouter();
-  const set = useCallback(
-    (change: Partial<RosterParams>) => {
-      const next = new URLSearchParams(search);
-      for (const [name, value] of Object.entries(change)) {
-        if (value) {
-          next.set(name, value);
-        } else {
-          next.delete(name);
-        }
-      }
-      const query = next.toString();
-      router.replace(query ? `${path}?${query}` : path, { scroll: false });
-    },
-    [search, path, router],
-  );
-  return [{ unit: search.get('unit') ?? '', month: search.get('month') ?? '' }, set];
+  return useQueryParams(names);
 }
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/shifts` and `/shifts/detail` among the
exported pages.

`pnpm vitest run src/screens/RosterScreen.test.tsx` passes unchanged with the new `useRosterParams`.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add .claude/skills/typescript-standards/SKILL.md \
  'src/web/app/(member)/shifts/page.tsx' \
  src/web/src/api/veins.ts \
  src/web/src/components/VeinRow.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/format.test.ts \
  src/web/src/i18n/format.ts \
  src/web/src/i18n/th.json \
  src/web/src/screens/VeinDetailScreen.test.tsx \
  src/web/src/screens/VeinDetailScreen.tsx \
  src/web/src/screens/VeinListScreen.test.tsx \
  src/web/src/screens/VeinListScreen.tsx \
  src/web/src/screens/useQueryParams.ts \
  src/web/src/screens/useRosterParams.ts
git commit -m "<ticket> feat: show a day's vein list"
```

---

### Task 7: Show the calendar (AC-19, AC-11, AC-57)

The calendar at `/calendar?month=YYYY-MM`.

- **Month:** by default, the month it is in the organisation's zone.
  Previous month and Next month replace the URL.
- **Data:** one `my-shifts` call for the first to the last day of the
  month.
- **Grid:** a table of weeks from Sunday (D8), with the short weekday
  names in the reader's language. Each day is a link to that day's vein
  list, showing the day's number and a badge per shift. Its label reads
  the date and the codes, or "no shift". Today carries
  `aria-current="date"`.
- **Phone:** seven fixed columns fit 360 px (AC-12, checked in Task 11).
- **Thai:** the month's name and every label use Buddhist-era years
  (AC-11).
- The Stage 2 count of open shifts is Plan 8's.

**Files:**
- Create: `src/web/app/(member)/calendar/page.tsx`, `src/web/src/screens/CalendarScreen.tsx`
- Modify: `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/screens/CalendarScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/CalendarScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, ward } from '../test/admin';
import { json } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { CalendarScreen } from './CalendarScreen';

// open serves what the calendar reads, with shifts as the person's own;
// requests records each request for them, with its query.
function open(...shifts: ReturnType<typeof vein>[]) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
  });
  return requests;
}

// weekRows returns each week's days as the calendar shows them: the day's
// number and its badges, '' for a day of another month.
async function weekRows(): Promise<string[][]> {
  const table = await screen.findByRole('table');
  return within(table)
    .getAllByRole('row')
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole('cell')
        .map((c) => c.textContent),
    );
}

describe('AC-19 the calendar of the person’s month', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-19 shows each day with the badges of the person’s shifts', async () => {
    const requests = open(
      annMorning,
      annNight,
      vein('00000000-0000-4000-8000-000000000065', night, 2),
    );
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const rows = await weekRows();
    expect(rows).toHaveLength(5);
    expect(rows[0]).toEqual(['1', '2ชด', '3ด', '4', '5', '6', '7']);
    expect(rows[4]).toEqual(['29', '30', '', '', '', '', '']);
    expect(
      within(screen.getByRole('table'))
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']);
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-01&to=${month}-30`]);
  });

  it('AC-19 opens the vein list of a day the person taps', async () => {
    open(annMorning);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    const day = await screen.findByRole('link', { name: 'Mon, Nov 2, 2026: ช' });
    expect(day).toHaveAttribute('href', `/shifts?date=${month}-02`);
    expect(screen.getByRole('link', { name: 'Tue, Nov 3, 2026: no shift' })).toHaveAttribute(
      'href',
      `/shifts?date=${month}-03`,
    );
  });

  it('AC-19 moves through months, keeping the month in the URL', async () => {
    const requests = open();
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    await weekRows();
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByRole('heading', { name: 'December 2026' })).toBeInTheDocument();
    expect(location()).toBe('/calendar?month=2026-12');
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
    await waitFor(async () => {
      expect((await weekRows())[0]).toEqual(['', '', '1', '2', '3', '4', '5']);
    });
    expect(requests).toContain('/api/v1/my-shifts?from=2026-12-01&to=2026-12-31');
  });
});

describe('AC-11 and AC-57 the month in the hospital’s calendar and zone', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-11 names the month and weekdays in Thai, with the Buddhist-era year', async () => {
    open(annMorning);
    renderAt(<CalendarScreen />, `/calendar?month=${month}`);
    expect(await screen.findByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
    expect(
      within(await screen.findByRole('table'))
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['อา.', 'จ.', 'อ.', 'พ.', 'พฤ.', 'ศ.', 'ส.']);
    expect(screen.getByRole('link', { name: 'จ. 2 พ.ย. 2569: ช' })).toBeInTheDocument();
  });

  it('AC-57 opens on the month, and marks the day, it is in the hospital’s zone', async () => {
    // 18:00 UTC on 31 October is 1 November in Bangkok, still 31 October
    // in the browser's New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 9, 31, 18)));
    const requests = open();
    renderAt(<CalendarScreen />, '/calendar');
    expect(await screen.findByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'อา. 1 พ.ย. 2569: ไม่มีเวร' })).toHaveAttribute(
      'aria-current',
      'date',
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-01&to=${month}-30`]);
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/CalendarScreen.test.tsx`

Expected: it fails to import `./CalendarScreen`.

- [ ] **Step 3: Implement**

Create `src/web/app/(member)/calendar/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { CalendarScreen } from '../../../src/screens/CalendarScreen';

// The calendar keeps its month in the query string, which a static export
// knows only in the browser, so it renders inside a Suspense boundary,
// which says it is loading until then.
export default function CalendarPage() {
  return (
    <Suspense fallback={<Loading />}>
      <CalendarScreen />
    </Suspense>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 6211d61..a43bd5d 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -512,5 +512,14 @@
       "unit": "Your units have no published shift on this day."
     },
     "where": "{{unit}} · {{holder}}"
+  },
+  "calendar": {
+    "home": "Back to home",
+    "title": "My calendar",
+    "months": "Months",
+    "previous": "Previous month",
+    "next": "Next month",
+    "day": "{{date}}: {{codes}}",
+    "dayFree": "{{date}}: no shift"
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index aaa7da5..61464c1 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -509,5 +509,14 @@
       "unit": "หน่วยงานของคุณไม่มีเวรที่ประกาศแล้วในวันนี้"
     },
     "where": "{{unit}} · {{holder}}"
+  },
+  "calendar": {
+    "home": "กลับหน้าแรก",
+    "title": "ปฏิทินเวรของฉัน",
+    "months": "เดือน",
+    "previous": "เดือนก่อน",
+    "next": "เดือนถัดไป",
+    "day": "{{date}}: {{codes}}",
+    "dayFree": "{{date}}: ไม่มีเวร"
   }
 }
```

Create `src/web/src/screens/CalendarScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useShiftTypes } from '../api/admin';
import { useOrg } from '../api/queries';
import { dayLink, useMyShifts, type Vein } from '../api/veins';
import { ErrorMessage } from '../components/ErrorMessage';
import { ShiftBadge } from '../components/ShiftBadge';
import {
  addMonths,
  dateOf,
  daysIn,
  formatDate,
  formatMonth,
  isMonth,
  isTimeZone,
  monthAt,
  todayAt,
} from '../i18n/format';
import { useQueryParams } from './useQueryParams';

// CalendarScreen is the person's month (AC-19): /calendar?month=YYYY-MM,
// by default the month it is in the organisation's time zone. Each day
// shows the badges of the person's own shifts in published rosters, and
// leads to that day's vein list; from Stage 2 it also counts the open
// shifts they can book (Plan 8). Weeks start on Sunday, as Thai calendars
// do. Seven columns fit a 360 px screen (AC-12); the month's name, the
// weekdays and every date are in the reader's language, in Thai with
// Buddhist-era years (AC-11).
export function CalendarScreen() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const org = useOrg();
  const types = useShiftTypes();
  const [params, setParams] = useQueryParams(['month']);
  const zone = org.data?.timeZone ?? '';
  const now = new Date();
  const month = isMonth(params.month) ? params.month : org.data ? monthAt(now, zone) : '';
  const days = month ? daysIn(month) : 0;
  const shifts = useMyShifts(month ? dateOf(month, 1) : '', month ? dateOf(month, days) : '');
  const today = todayAt(now, zone);
  const error = org.error ?? shifts.error ?? types.error;
  const loading = !error && (org.isPending || shifts.isLoading || types.isPending);
  const badZone = org.data !== undefined && !isTimeZone(zone);
  const before = month ? addMonths(month, -1) : '';
  const after = month ? addMonths(month, 1) : '';
  const byDate = new Map<string, Vein[]>();
  for (const s of shifts.data?.shifts ?? []) {
    byDate.set(s.date, [...(byDate.get(s.date) ?? []), s]);
  }
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('calendar.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('calendar.title')}</h1>
      {month && (
        <nav aria-label={t('calendar.months')} className="flex items-center justify-between gap-2">
          <button
            type="button"
            disabled={!isMonth(before)}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ month: before });
            }}
          >
            {t('calendar.previous')}
          </button>
          <h2 className="text-center font-semibold">{formatMonth(month, lng)}</h2>
          <button
            type="button"
            disabled={!isMonth(after)}
            className="rounded border border-slate-400 px-3 py-1 disabled:opacity-50"
            onClick={() => {
              setParams({ month: after });
            }}
          >
            {t('calendar.next')}
          </button>
        </nav>
      )}
      {badZone && (
        <p role="alert" className="text-red-700">
          {t('roster.badZone', { zone })}
        </p>
      )}
      {loading && <p>{t('app.loading')}</p>}
      <ErrorMessage error={error} />
      {month && shifts.data && types.data && !badZone && (
        <table className="w-full table-fixed border-collapse text-sm">
          <caption className="sr-only">{formatMonth(month, lng)}</caption>
          <thead>
            <tr>
              {weekdays(lng).map((d) => (
                <th key={d} scope="col" className="py-1 font-medium">
                  {d}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {weeks(month).map((week, w) => (
              <tr key={w}>
                {week.map((day, i) => {
                  if (day === 0) {
                    return <td key={i} />;
                  }
                  const date = dateOf(month, day);
                  const mine = byDate.get(date) ?? [];
                  const codes = mine
                    .map((s) => types.data.find((st) => st.id === s.shiftTypeId)?.code ?? '?')
                    .join(' ');
                  return (
                    <td key={i} className="h-16 border border-slate-200 p-0 align-top">
                      <Link
                        href={dayLink(date)}
                        aria-label={t(codes ? 'calendar.day' : 'calendar.dayFree', {
                          date: formatDate(date, lng),
                          codes,
                        })}
                        aria-current={date === today ? 'date' : undefined}
                        className="flex h-full flex-col gap-1 p-1 aria-[current=date]:bg-slate-100"
                      >
                        <span aria-hidden="true">{day}</span>
                        {mine.map((s) => (
                          <ShiftBadge
                            key={s.id}
                            type={types.data.find((st) => st.id === s.shiftTypeId)}
                          />
                        ))}
                      </Link>
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

// weekdays are the short names of the days of the week in language, from
// Sunday. 1 November 2026 was a Sunday.
function weekdays(language: string): string[] {
  const f = new Intl.DateTimeFormat(language, { weekday: 'short', timeZone: 'UTC' });
  return Array.from({ length: 7 }, (_, i) => f.format(new Date(Date.UTC(2026, 10, 1 + i))));
}

// weeks lays month out in weeks from Sunday: each week is seven days of the
// month, 0 for a day of the month before or after.
function weeks(month: string): number[][] {
  const [y, m] = month.split('-').map(Number);
  const first = new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, 1)).getUTCDay();
  const cells = [
    ...Array<number>(first).fill(0),
    ...Array.from({ length: daysIn(month) }, (_, i) => i + 1),
  ];
  while (cells.length % 7 !== 0) {
    cells.push(0);
  }
  return Array.from({ length: cells.length / 7 }, (_, w) => cells.slice(w * 7, w * 7 + 7));
}
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/calendar` among the
exported pages.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add 'src/web/app/(member)/calendar/page.tsx' \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/CalendarScreen.test.tsx \
  src/web/src/screens/CalendarScreen.tsx
git commit -m "<ticket> feat: show the calendar"
```

---

### Task 8: List the next seven days on the dashboard (AC-18)

The dashboard is home, `/`, for a signed-in person.

- **`NextWeek`** lists their own shifts from today to today + 6 in the
  organisation's zone. Each row is a `VeinRow` with its date, leading to
  the shift. It says so when there are none, and links to the calendar.
- It sits under the welcome, above the notices and admin links.
- The test fixture's `serve()` now answers `my-shifts`, `units` and
  `shift-types` by default, so the existing home tests keep passing.
- Trades, actions, open shifts and approvals are Plan 8's.

**Files:**
- Create: `src/web/src/components/NextWeek.tsx`
- Modify: `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/HomeScreen.tsx`
- Test: `src/web/src/screens/Dashboard.test.tsx`, `src/web/src/test/session.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/Dashboard.test.tsx`:

```tsx
import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, units, ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight } from '../test/veins';
import { browserZone } from '../test/zone';
import { HomeScreen } from './HomeScreen';

// open serves the dashboard with shifts as the person's own; requests
// records each request for them, with its query.
function open(...shifts: (typeof annMorning)[]) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
  });
  return requests;
}

// nextWeek returns the dashboard's list of the next seven days.
async function nextWeek(name: string): Promise<HTMLElement> {
  return screen.findByRole('region', { name });
}

describe('AC-18 the dashboard’s next seven days', () => {
  // The browser is in New York; the hospital is in Bangkok.
  browserZone('America/New_York');
  beforeEach(() => {
    // 18:00 UTC on 1 November is 2 November in Bangkok.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 18)));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-18 lists the person’s shifts from today to six days on, in the hospital’s zone', async () => {
    setLanguage('en');
    const requests = open(annMorning, annNight);
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('Your next 7 days');
    const rows = await within(region).findAllByRole('listitem');
    expect(rows.map((li) => li.textContent)).toEqual([
      'Mon, Nov 2, 2026ช08:00–16:00As rosteredWard 5 · Ann',
      'Tue, Nov 3, 2026ด20:00–08:00As rosteredWard 5 · Ann',
    ]);
    expect(within(rows[0] as HTMLElement).getByRole('link')).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-02&to=${month}-08`]);
    expect(within(region).getByRole('link', { name: 'My calendar' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });

  it('AC-18 says when the person has no shift in the next seven days', async () => {
    setLanguage('en');
    open();
    renderAt(<HomeScreen />, '/');
    expect(
      await within(await nextWeek('Your next 7 days')).findByText(
        'You have no shift in the next 7 days.',
      ),
    ).toBeInTheDocument();
  });

  it('AC-11 writes the dates in Thai with Buddhist-era years', async () => {
    open(annMorning);
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('เวร 7 วันข้างหน้า');
    expect(await within(region).findByText('จ. 2 พ.ย. 2569')).toBeInTheDocument();
    expect(within(region).getByText('ตามตารางเวร')).toBeInTheDocument();
  });
});
```

Change `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index 0263a3c..f941dea 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -16,7 +16,7 @@ export function session(overrides: Partial<Session> = {}): Session {
 }
 
 // serve mocks the API: the organisation every page's frame asks for, no
-// notices for the home screen, and the given replies.
+// notices and no shifts for the home screen, and the given replies.
 export function serve(replies: Record<string, Reply>) {
   return mockFetch({
     'GET /api/v1/org': () =>
@@ -27,6 +27,9 @@ export function serve(replies: Record<string, Reply>) {
         timeZone: 'Asia/Bangkok',
       }),
     'GET /api/v1/notifications': () => json({ unread: 0, notices: [] }),
+    'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
+    'GET /api/v1/units': () => json([]),
+    'GET /api/v1/shift-types': () => json([]),
     ...replies,
   });
 }
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/Dashboard.test.tsx`

Expected: no "Your next 7 days" heading is found.

- [ ] **Step 3: Implement**

Create `src/web/src/components/NextWeek.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits } from '../api/admin';
import { useOrg } from '../api/queries';
import { useMyShifts } from '../api/veins';
import { addDays, isTimeZone, todayAt } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';
import { VeinRow } from './VeinRow';

// NextWeek lists the person's own shifts of the next seven days, today
// included, in the organisation's time zone, each leading to the shift
// (AC-18), and leads to their calendar. From Stage 2 the dashboard adds
// trades, actions, open shifts and approvals beside it (Plan 8).
export function NextWeek() {
  const { t } = useTranslation();
  const titleId = useId();
  const org = useOrg();
  const zone = org.data?.timeZone ?? '';
  const today = todayAt(new Date(), zone);
  const shifts = useMyShifts(today, today ? addDays(today, 6) : '');
  const units = useUnits();
  const types = useShiftTypes();
  const error = shifts.error ?? units.error ?? types.error;
  const list = shifts.data?.shifts ?? [];
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="font-semibold">
        {t('home.nextWeek')}
      </h2>
      {org.data && !isTimeZone(zone) && (
        <p role="alert" className="text-red-700">
          {t('roster.badZone', { zone })}
        </p>
      )}
      <ErrorMessage error={error} />
      {shifts.data && units.data && types.data && list.length === 0 && (
        <p>{t('home.nextWeekNone')}</p>
      )}
      {units.data && types.data && list.length > 0 && (
        <ul className="flex flex-col divide-y">
          {list.map((v) => (
            <li key={v.id}>
              <VeinRow
                vein={v}
                zone={zone}
                unit={units.data.find((u) => u.id === v.unitId)}
                type={types.data.find((st) => st.id === v.shiftTypeId)}
                withDate
              />
            </li>
          ))}
        </ul>
      )}
      <Link href="/calendar" className="self-start underline">
        {t('home.calendar')}
      </Link>
    </section>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index a43bd5d..099c4db 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -16,7 +16,10 @@
     "hello": "Hello, {{name}}",
     "signOut": "Sign out",
     "admin": "Set up the hospital",
-    "roster": "Roster"
+    "roster": "Roster",
+    "nextWeek": "Your next 7 days",
+    "nextWeekNone": "You have no shift in the next 7 days.",
+    "calendar": "My calendar"
   },
   "notFound": {
     "title": "Page not found",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 61464c1..c1f969d 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -16,7 +16,10 @@
     "hello": "สวัสดี {{name}}",
     "signOut": "ออกจากระบบ",
     "admin": "ตั้งค่าโรงพยาบาล",
-    "roster": "ตารางเวร"
+    "roster": "ตารางเวร",
+    "nextWeek": "เวร 7 วันข้างหน้า",
+    "nextWeekNone": "คุณไม่มีเวรใน 7 วันข้างหน้า",
+    "calendar": "ปฏิทินเวรของฉัน"
   },
   "notFound": {
     "title": "ไม่พบหน้านี้",
```

Change `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index add49e3..379d8c9 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -6,10 +6,12 @@ import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { Notices } from '../components/Notices';
+import { NextWeek } from '../components/NextWeek';
 
-// HomeScreen welcomes the signed-in person to their hospital, leads them to
-// their roster and shows their notices (AC-14), and leads a person who may manage the organisation
-// to its setup (AC-07). SessionGate
+// HomeScreen is the person's dashboard (AC-18): it welcomes them to their
+// hospital, lists their shifts of the next seven days, leads them to their
+// calendar and roster, shows their notices (AC-14), and leads a person who
+// may manage the organisation to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
 // says why.
@@ -26,6 +28,7 @@ export function HomeScreen() {
       </h1>
       {org.isPending && <p>{t('app.loading')}</p>}
       {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
+      {session.data && <NextWeek />}
       <Link href="/roster" className="self-start underline">
         {t('home.roster')}
       </Link>
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/` among the
exported pages.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/components/NextWeek.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/Dashboard.test.tsx \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/test/session.ts
git commit -m "<ticket> feat: list the next seven days on the dashboard"
```

---

### Task 9: Prompt to link LINE, and reach every unread notice (AC-10)

The in-app half of AC-10.

- **`LineBanner`**, inside the notices on home, tells a person without
  LINE linked that Vein can reach them only here, and links to
  `/link-line`. It shows only when `lineAvailable` is true (D11).
- **More unread notices:** the text for them now says they will show once
  these are marked read. That is true now that the server lists unread
  first (Task 4).
- LINE delivery of notices is Plan 9's.

**Files:**
- Create: `src/web/src/components/LineBanner.tsx`
- Modify: `src/web/src/components/Notices.tsx`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/web/src/components/LineBanner.test.tsx`, `src/web/src/components/Notices.qa.test.tsx`, `src/web/src/components/Notices.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/components/LineBanner.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { ward } from '../test/admin';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';

// notice is the nth notice that Ward 5's roster for November 2026 is
// published, unread unless read.
function notice(n: number, read = false): Notice {
  return {
    id: `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`,
    kind: 'roster.published',
    createdAt: '2026-10-20T10:00:00+07:00',
    read,
    roster: {
      id: '00000000-0000-4000-8000-000000000040',
      unitId: ward.id,
      unitName: 'Ward 5',
      month: '2026-11',
    },
  };
}

describe('AC-10 a person without LINE linked', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-10 gets the notice in the app, and a banner prompts them to link LINE', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: true })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('The roster of Ward 5 for November 2026 is published.'),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        'For now Vein can tell you only here in the app. Link LINE to get your notices in LINE too.',
        { exact: false },
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Link LINE' })).toHaveAttribute('href', '/link-line');
  });

  it('AC-10 shows no banner once LINE is linked', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: true, lineAvailable: true })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    await screen.findByText('The roster of Ward 5 for November 2026 is published.');
    expect(screen.queryByRole('link', { name: 'Link LINE' })).not.toBeInTheDocument();
  });

  it('AC-10 shows no banner where LINE cannot be linked', async () => {
    serve({
      'GET /api/v1/session': () => json(session({ lineLinked: false, lineAvailable: false })),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [notice(1)] }),
    });
    renderAt(<HomeScreen />, '/');
    await screen.findByText('The roster of Ward 5 for November 2026 is published.');
    expect(screen.queryByRole('link', { name: 'Link LINE' })).not.toBeInTheDocument();
  });

  it('AC-10 reaches every unread notice: marking those shown brings the older ones', async () => {
    // The API lists 50, unread first; 52 are unread.
    let marked = false;
    const first = Array.from({ length: 50 }, (_, i) => notice(i + 3));
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        marked
          ? json({
              unread: 2,
              notices: [notice(1), notice(2), ...first.map((n) => ({ ...n, read: true }))].slice(
                0,
                50,
              ),
            })
          : json({ unread: 52, notices: first }),
      'POST /api/v1/notifications/read': () => {
        marked = true;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('2 more unread notices will show once you mark these as read.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('heading', { name: 'Notices (2 unread)' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText(/more unread/)).not.toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: 'Mark all as read' })).toBeInTheDocument();
  });
});
```

Change `src/web/src/components/Notices.qa.test.tsx`:

```diff
diff --git a/src/web/src/components/Notices.qa.test.tsx b/src/web/src/components/Notices.qa.test.tsx
index 70212c6..1016de9 100644
--- a/src/web/src/components/Notices.qa.test.tsx
+++ b/src/web/src/components/Notices.qa.test.tsx
@@ -61,7 +61,7 @@ describe('AC-14 QA: in-app notices on the home screen', () => {
     expect(first).toHaveTextContent('The roster of ICU for December 2026 is published.');
     expect(second).not.toHaveTextContent('Unread:');
     expect(third).toHaveTextContent(/^Unread:/);
-    expect(within(s).queryByText(/older unread/)).not.toBeInTheDocument();
+    expect(within(s).queryByText(/more unread/)).not.toBeInTheDocument();
     expect(within(first).getByRole('link', { name: 'Open the roster' })).toHaveAttribute(
       'href',
       `/roster?unit=${ward.id}&month=2026-12`,
@@ -130,6 +130,8 @@ describe('AC-14 QA: in-app notices on the home screen', () => {
       'GET /api/v1/notifications': () => json({ unread: 2, notices: [notice(1, false)] }),
     });
     renderAt(<HomeScreen />, '/');
-    expect(await screen.findByText('1 older unread notice is not shown here.')).toBeInTheDocument();
+    expect(
+      await screen.findByText('1 more unread notice will show once you mark these as read.'),
+    ).toBeInTheDocument();
   });
 });
```

Change `src/web/src/components/Notices.test.tsx`:

```diff
diff --git a/src/web/src/components/Notices.test.tsx b/src/web/src/components/Notices.test.tsx
index 6391740..ba053f7 100644
--- a/src/web/src/components/Notices.test.tsx
+++ b/src/web/src/components/Notices.test.tsx
@@ -106,7 +106,9 @@ describe('AC-14 in-app notices', () => {
     });
     renderAt(<HomeScreen />, '/');
     expect(await screen.findByRole('heading', { name: 'Notices (53 unread)' })).toBeInTheDocument();
-    expect(screen.getByText('52 older unread notices are not shown here.')).toBeInTheDocument();
+    expect(
+      screen.getByText('52 more unread notices will show once you mark these as read.'),
+    ).toBeInTheDocument();
     await userEvent.click(screen.getByRole('button', { name: 'Mark all as read' }));
     await waitFor(() => {
       expect(seen).toContainEqual({
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/components/LineBanner.test.tsx src/components/Notices.test.tsx src/components/Notices.qa.test.tsx`

Expected: `./LineBanner` cannot be imported, and the notices tests find
the old text for the unread notices beyond the list.

- [ ] **Step 3: Implement**

Create `src/web/src/components/LineBanner.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSession } from '../api/queries';

// LineBanner prompts a person without LINE linked to link it, since Vein
// can then tell them only in the app (AC-10). It shows only where LINE can
// be linked: a hospital with no LINE channel cannot take the person
// anywhere.
export function LineBanner() {
  const { t } = useTranslation();
  const session = useSession();
  if (!session.data || session.data.lineLinked || !session.data.lineAvailable) {
    return null;
  }
  return (
    <p className="rounded bg-green-50 p-3">
      {t('notices.lineOnlyHere')}{' '}
      <Link href="/link-line" className="font-medium underline">
        {t('notices.linkLine')}
      </Link>
    </p>
  );
}
```

Change `src/web/src/components/Notices.tsx`:

```diff
diff --git a/src/web/src/components/Notices.tsx b/src/web/src/components/Notices.tsx
index 1a1c9e2..a22adcf 100644
--- a/src/web/src/components/Notices.tsx
+++ b/src/web/src/components/Notices.tsx
@@ -7,15 +7,17 @@ import { noticeLink, useNotices, useReadNotices } from '../api/notices';
 import { useOrg } from '../api/queries';
 import { formatInstant, formatMonth, isMonth, isTimeZone } from '../i18n/format';
 import { ErrorMessage } from './ErrorMessage';
+import { LineBanner } from './LineBanner';
 
-// Notices lists the person's newest in-app notices, the unread ones marked
-// as such, each leading to what it is about: a published roster of one of
-// their units (AC-14). LINE delivery is Plan 9's.
+// Notices lists the person's in-app notices, the unread ones first and
+// marked as such, each leading to what it is about: a published roster of
+// one of their units (AC-14). A person without LINE linked is prompted to
+// link it (AC-10); LINE delivery is Plan 9's.
 //
-// The API lists only the newest notices but counts every unread one, and
-// can mark only notices it has listed. "Mark all as read" marks the unread
-// ones shown; unread notices older than the list are counted, said to be
-// there, and left as they are, since no listing can reach them.
+// The API lists at most 50 notices, unread first, and counts every unread
+// one. "Mark all as read" marks the unread ones shown; the list then
+// reloads, and shows the unread ones it had no room for, so every notice is
+// within reach.
 export function Notices() {
   const { t, i18n } = useTranslation();
   const lng = i18n.language;
@@ -35,6 +37,7 @@ export function Notices() {
       <h2 id={titleId} className="font-semibold">
         {notices.data ? t('notices.title', { count: notices.data.unread }) : t('notices.heading')}
       </h2>
+      <LineBanner />
       <ErrorMessage error={notices.error ?? (readFailed ? read.error : null)} />
       {notices.data?.notices.length === 0 && <p>{t('notices.none')}</p>}
       {list.length > 0 && (
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 099c4db..1e84202 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -460,9 +460,11 @@
     "rosterPublished": "The roster of {{unit}} for {{month}} is published.",
     "other": "A notice Vein cannot show yet.",
     "open": "Open the roster",
-    "older": "{{count}} older unread notices are not shown here.",
-    "older_one": "1 older unread notice is not shown here.",
-    "markRead": "Mark all as read"
+    "older": "{{count}} more unread notices will show once you mark these as read.",
+    "older_one": "1 more unread notice will show once you mark these as read.",
+    "markRead": "Mark all as read",
+    "lineOnlyHere": "For now Vein can tell you only here in the app. Link LINE to get your notices in LINE too.",
+    "linkLine": "Link LINE"
   },
   "vein": {
     "home": "Back to home",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index c1f969d..dbd65a9 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -458,8 +458,10 @@
     "rosterPublished": "ประกาศตารางเวรของ {{unit}} เดือน{{month}}แล้ว",
     "other": "การแจ้งเตือนที่ยังแสดงไม่ได้",
     "open": "เปิดตารางเวร",
-    "older": "ยังมีการแจ้งเตือนที่เก่ากว่านี้และยังไม่อ่านอีก {{count}} รายการ ซึ่งไม่ได้แสดงไว้ที่นี่",
-    "markRead": "ทำเครื่องหมายว่าอ่านแล้วทั้งหมด"
+    "older": "ยังมีการแจ้งเตือนที่ยังไม่อ่านอีก {{count}} รายการ ซึ่งจะแสดงเมื่อคุณทำเครื่องหมายว่าอ่านแล้ว",
+    "markRead": "ทำเครื่องหมายว่าอ่านแล้วทั้งหมด",
+    "lineOnlyHere": "ตอนนี้ Vein แจ้งเตือนคุณได้เฉพาะในแอปนี้ เชื่อมต่อ LINE เพื่อรับการแจ้งเตือนทาง LINE ด้วย",
+    "linkLine": "เชื่อมต่อ LINE"
   },
   "vein": {
     "home": "กลับหน้าแรก",
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/` among the
exported pages.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/components/LineBanner.test.tsx \
  src/web/src/components/LineBanner.tsx \
  src/web/src/components/Notices.qa.test.tsx \
  src/web/src/components/Notices.test.tsx \
  src/web/src/components/Notices.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: prompt to link LINE; reach every unread notice"
```

---

### Task 10: Prove the listing journey end to end (AC-10, AC-18 to AC-21)

One ordered test through the real `vein-api` server and database, as Plan
4's roster journey does. It reuses that file's helpers: `createOrg`,
`startServe`, `browser` and `journeyRoster`.

1. A hospital is set up with a ward, nurse Malee and Roster Manager Rosa.
2. AC-10: Malee's session says LINE cannot be linked, then can once the
   admin connects a channel.
3. Rosa fills the month and moves Malee's morning from day 1 to day 3.
   While the roster is a Draft, Malee's lists are empty.
4. Rosa publishes. Malee has an unread notice.
5. AC-18 and AC-19: Malee's week lists her shifts with the zone.
6. AC-20: her ward's day lists her colleagues' shifts too.
7. AC-21: her shift opens with its history: created, moved and published,
   by Rosa. A unit's ID is 404.

The server README gains the three routes.

**Files:**
- Modify: `src/server/README.md`
- Test: `src/server/cmd/vein-api/listing_journey_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/listing_journey_test.go`:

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

// journeyVein is a shift as the listing views give it, as far as the
// journey reads it.
type journeyVein struct {
	ID       string `json:"id"`
	UnitID   string `json:"unitId"`
	Date     string `json:"date"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
	Status   string `json:"status"`
	Holder   *struct {
		Name string `json:"name"`
	} `json:"holder"`
}

// journeyVeins is a listing view's shifts.
type journeyVeins struct {
	TimeZone string        `json:"timeZone"`
	Shifts   []journeyVein `json:"shifts"`
}

// AC-10 and AC-18 to AC-21, end to end: a nurse whose ward's roster is
// published gets the notice in the app, sees her next shifts, a day of her
// ward, and one shift with its history, through the real vein-api server
// and database; she is told LINE can be linked once the hospital connects
// it. Vitest checks the screens that send these calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC18AStaffMemberBrowsesTheirPublishedShifts(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "lst-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Listing Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	admin, rosa, malee, suda := newBrowser(), newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	// The month after now in Bangkok, the new organisation's zone, so no
	// date is fixed.
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	month := roster.MonthAt(time.Now(), loc).Next()
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, suda.t = t, t, t, t
			f(t)
		})
	}
	session := func(b *browser) map[string]any {
		_, raw := b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
		return decodeAs[map[string]any](b.t, raw)
	}

	var wardID, rosterPath string
	step("AC-01/AC-05/the Org Admin sets up a ward, its shift types and its staff", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0]
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		rosterPath = "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"PN", "RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		for _, st := range []map[string]any{
			{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID},
			{"code": "ด", "label": "Night", "start": "20:00", "lengthMinutes": 720, "colour": "#1e3a8a", "trackId": trackID},
		} {
			admin.expect(http.MethodPost, "/api/v1/shift-types", st, http.StatusCreated)
		}
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Suda", "Nursing", "PN", "Ward 5"},
			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		people := map[string]string{}
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people["R001"], "unitId": wardID,
			"role": map[string]string{"builtin": "roster_manager"}}, http.StatusCreated)
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {suda, "N002"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	step("AC-10/the session says LINE cannot be linked until the hospital connects it", func(t *testing.T) {
		if s := session(malee); s["lineLinked"] != false || s["lineAvailable"] != false {
			t.Fatalf("Malee's session = %v, want LINE neither linked nor available", s)
		}
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567890",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": "abcdefghijklmnopqrstuvwxyz"}, http.StatusOK)
		if s := session(malee); s["lineLinked"] != false || s["lineAvailable"] != true {
			t.Errorf("Malee's session = %v, want LINE available and not linked", s)
		}
	})

	shiftID := map[string]string{}
	step("AC-18/the Roster Manager rosters and moves shifts; a Draft lists nothing to staff", func(t *testing.T) {
		people := map[string]string{}
		_, raw := rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		for _, p := range decodeAs[struct {
			People []struct {
				ID      string `json:"id"`
				StaffID string `json:"staffId"`
			} `json:"people"`
		}](t, raw).People {
			people[p.StaffID] = p.ID
		}
		for _, s := range []struct{ name, staffID, code string }{
			{"malee morning", "N001", "ช"}, {"malee night", "N001", "ด"}, {"suda morning", "N002", "ช"},
		} {
			day := 2
			if s.name == "malee morning" {
				day = 1
			}
			_, raw := rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(day),
				"shiftTypeId": typeOf(t, rosa, s.code), "holderId": people[s.staffID]}, http.StatusCreated)
			shiftID[s.name] = decodeAs[struct {
				ID string `json:"id"`
			}](t, raw).ID
		}
		rosa.expect(http.MethodPut, "/api/v1/shifts/"+shiftID["malee morning"], map[string]string{"date": month.Date(3),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusOK)
		_, raw = malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(1)+"&to="+month.Date(7), nil, http.StatusOK)
		if got := decodeAs[journeyVeins](t, raw); len(got.Shifts) != 0 {
			t.Errorf("Malee's shifts of a Draft = %s, want none", raw)
		}
		malee.expect(http.MethodGet, "/api/v1/shifts/"+shiftID["malee night"], nil, http.StatusNotFound)
	})

	step("AC-10/the Roster Manager publishes, and the nurse gets the notice in the app", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		_, raw = malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n := decodeAs[struct {
			Unread  int `json:"unread"`
			Notices []struct {
				Kind string `json:"kind"`
				Read bool   `json:"read"`
			} `json:"notices"`
		}](t, raw)
		if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Read {
			t.Errorf("Malee's notices = %s, want the published roster, unread", raw)
		}
	})

	step("AC-18/AC-19/the nurse's own shifts of a week, by start, in the hospital's time", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(1)+"&to="+month.Date(7), nil, http.StatusOK)
		got := decodeAs[journeyVeins](t, raw)
		if got.TimeZone != "Asia/Bangkok" || len(got.Shifts) != 2 || got.Shifts[0].ID != shiftID["malee night"] ||
			got.Shifts[1].ID != shiftID["malee morning"] {
			t.Fatalf("Malee's week = %s, want her night of the 2nd, then her morning of the 3rd", raw)
		}
		night := got.Shifts[0]
		if night.StartsAt != month.Date(2)+"T20:00:00+07:00" || night.Status != "rostered" || night.UnitID != wardID {
			t.Errorf("night = %+v, want 20:00 Bangkok time, rostered, in Ward 5", night)
		}
		malee.expect(http.MethodGet, "/api/v1/my-shifts?from="+month.Date(7)+"&to="+month.Date(1), nil, http.StatusUnprocessableEntity)
	})

	step("AC-20/a day of the nurse's ward, by start, with its holders", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/unit-shifts?date="+month.Date(2), nil, http.StatusOK)
		got := decodeAs[journeyVeins](t, raw)
		if len(got.Shifts) != 2 || got.Shifts[0].ID != shiftID["suda morning"] || got.Shifts[0].Holder == nil ||
			got.Shifts[0].Holder.Name != "Suda" || got.Shifts[1].ID != shiftID["malee night"] {
			t.Errorf("Ward 5 on the 2nd = %s, want Suda's morning, then Malee's night", raw)
		}
	})

	step("AC-21/one shift, with its history, to any member of its ward", func(t *testing.T) {
		_, raw := suda.expect(http.MethodGet, "/api/v1/shifts/"+shiftID["malee morning"], nil, http.StatusOK)
		got := decodeAs[struct {
			journeyVein
			RosterStatus string `json:"rosterStatus"`
			History      []struct {
				Action  string `json:"action"`
				Actor   string `json:"actor"`
				Changes []struct {
					Field string `json:"field"`
					From  string `json:"from"`
					To    string `json:"to"`
				} `json:"changes"`
			} `json:"history"`
		}](t, raw)
		if got.Date != month.Date(3) || got.Holder == nil || got.Holder.Name != "Malee" || got.RosterStatus != "published" {
			t.Errorf("the shift = %s", raw)
		}
		h := got.History
		if len(h) != 3 || h[0].Action != "shift.created" || h[1].Action != "shift.updated" || h[2].Action != "roster.published" ||
			h[0].Actor != "Rosa" || len(h[1].Changes) != 1 || h[1].Changes[0].From != month.Date(1) || h[1].Changes[0].To != month.Date(3) {
			t.Errorf("history = %+v, want Rosa's adding, moving from the 1st to the 3rd, and publishing", h)
		}
		malee.expect(http.MethodGet, "/api/v1/shifts/"+wardID, nil, http.StatusNotFound)
	})
}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/server`: `go test -count=1 ./cmd/vein-api/ -run TestAC18AStaffMemberBrowsesTheirPublishedShifts`

Expected: it passes at once, since Tasks 1–4 built what it drives. Break
`listMyShifts` to answer an empty list, see the AC-18 subtest fail, and
restore it.

- [ ] **Step 3: Implement**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index ffb5f13..44e34f1 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -127,10 +127,17 @@ shifts and vacancies it never changes; applying it needs the preview's
 `revision` and `planFingerprint`, and answers 409 `roster_stale` when the
 roster or the plan has changed since. They edit single shifts and publish
 the Draft (`POST /api/v1/rosters/{id}/publish`). Each active member of the
-unit then gets an in-app notice (`GET /api/v1/notifications`, the newest
-50 and the unread count; `POST /api/v1/notifications/read` marks up to 50
-read). Times are worked out and shown in the organisation's time zone,
-`Asia/Bangkok` by default.
+unit then gets an in-app notice (`GET /api/v1/notifications`, the unread
+first, then the newest, 50 at most, and the unread count;
+`POST /api/v1/notifications/read` marks up to 50 read). Times are worked
+out and shown in the organisation's time zone, `Asia/Bangkok` by default.
+
+Staff then see their published shifts: their own over a range of up to 42
+days (`GET /api/v1/my-shifts?from=&to=`), every shift of their units on one
+day (`GET /api/v1/unit-shifts?date=`), and one shift with its history
+(`GET /api/v1/shifts/{id}`, 404 for a shift they may not see). A Draft's
+shifts show only to those who manage its roster. The session says whether
+LINE can be linked at all (`lineAvailable`).
 
 ### Without Docker
 
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -race -count=1 ./...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/listing_journey_test.go
git commit -m "<ticket> test: prove the listing journey end to end"
```

---

### Task 11: Check the staff screens on a 360 px phone (AC-12, AC-11)

**Gated on open question 1:** start this task only once the user approves
`@playwright/test` 1.56.1 as a devDependency. If they decline, close the
ticket as won't do. QA then checks the four pages by hand in Chromium at
360 px, and AC-12 stays partial in `ac_coverage.py`.

- **Playwright on the built export.** `e2e/export.ts` answers every
  request of the page itself:
  - files from `out/`, mapped as `vein-api` maps them (`/shifts` is
    `shifts.html`);
  - `/api/v1/…` from fixed replies.

  So no server, port or database is needed.
- **The phone:** Chromium as a Pixel 5, 360 × 740, in Thai and Bangkok's
  zone. The data has deliberately long Thai unit, person, rank and type
  names.
- **The check, on each of the dashboard, the calendar, the two tabs of the
  vein list and the vein detail:**
  - it shows its Thai date with the พ.ศ. year (AC-11);
  - it shows the long name;
  - the page is not wider than the screen
    (`scrollWidth - clientWidth == 0`) (AC-12).
- **Separate output.** Playwright writes into `test-results/e2e` and
  `test-results/playwright.json`. Its default output folder would empty
  `test-results/` and delete Vitest's `vitest.json`. `ac_coverage.py`
  reads the Playwright JSON with `--results`.
- `tsconfig.json` already includes `e2e/` and `playwright.config.ts`, and
  `next build` typechecks them, so they must compile. Vitest's `include`
  does not reach `e2e/`.

**Files:**
- Create: `src/web/playwright.config.ts`
- Modify: `src/web/package.json`, `src/web/README.md`
- Test: `src/web/e2e/export.ts`, `src/web/e2e/phone.spec.ts`

- [ ] **Step 1: Write the failing tests**

First apply Step 3's change to `src/web/package.json` (the `@playwright/test` pin and the `test:e2e` script), then install. **Unverified:** the verification copy did not run `pnpm install` against the registry or write `pnpm-lock.yaml`; it used the machine's global Playwright 1.56.1 through a local stand-in for `@playwright/test`.

```sh
pnpm install
pnpm exec playwright install chromium   # or set PLAYWRIGHT_BROWSERS_PATH to installed browsers
```

Create `src/web/e2e/export.ts`:

```ts
import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Page } from '@playwright/test';

const out = fileURLToPath(new URL('../out/', import.meta.url));

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.txt': 'text/plain; charset=utf-8',
  '.json': 'application/json',
  '.woff2': 'font/woff2',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
};

// fileOf maps a page's path to its file in the export, as vein-api does:
// / is index.html, /shifts is shifts.html, and any other file is itself.
function fileOf(path: string): string {
  if (path === '/') return 'index.html';
  return extname(path) ? path.slice(1) : `${path.slice(1)}.html`;
}

export type Api = Record<string, unknown>;

// serveExport answers the page's requests: /api/v1/… from api, keyed by
// "METHOD path" with the query ignored, and everything else from out/.
// An API call api does not answer fails the test with a 599.
export async function serveExport(page: Page, api: Api) {
  await page.route('**/*', async (route) => {
    const url = new URL(route.request().url());
    if (url.pathname.startsWith('/api/v1/')) {
      const key = `${route.request().method()} ${url.pathname}`;
      if (!(key in api)) {
        await route.fulfill({ status: 599, body: `no reply for ${key}` });
        return;
      }
      await route.fulfill({ json: api[key] });
      return;
    }
    try {
      const file = fileOf(decodeURIComponent(url.pathname));
      const body = await readFile(join(out, file));
      await route.fulfill({
        body,
        contentType: types[extname(file)] ?? 'application/octet-stream',
      });
    } catch {
      await route.fulfill({ status: 404, body: 'not found' });
    }
  });
}

// overflow is how many CSS pixels the page is wider than the screen: 0
// when nothing makes a 360 px phone scroll sideways.
export async function overflow(page: Page): Promise<number> {
  return page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
}
```

Create `src/web/e2e/phone.spec.ts`:

```ts
import { expect, test } from '@playwright/test';
import { overflow, serveExport, type Api } from './export';

// AC-12: the staff screens fit a 360 px phone in Thai, the longer of the
// two languages, with long names: no page scrolls sideways. AC-11: the
// dates are Thai, with Buddhist-era years.

const ward = {
  id: '00000000-0000-4000-8000-000000000003',
  parentId: '00000000-0000-4000-8000-000000000002',
  name: 'หอผู้ป่วยอายุรกรรมหญิงชั้นห้าตึกเฉลิมพระเกียรติ',
  boundary: false,
};
const units = [
  { id: '00000000-0000-4000-8000-000000000001', name: 'โรงพยาบาลวัฒนา', boundary: true },
  {
    id: '00000000-0000-4000-8000-000000000002',
    parentId: '00000000-0000-4000-8000-000000000001',
    name: 'กลุ่มงานการพยาบาลผู้ป่วยอายุรกรรม',
    boundary: true,
  },
  ward,
];
const nursing = {
  id: '00000000-0000-4000-8000-000000000010',
  name: 'พยาบาลวิชาชีพ',
  ranks: [
    { id: '00000000-0000-4000-8000-000000000012', name: 'พยาบาลวิชาชีพชำนาญการพิเศษ', level: 2 },
  ],
};
const night = {
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'เวรดึกต่อเนื่องข้ามวัน',
  start: '20:00',
  lengthMinutes: 720,
  colour: '#1e3a8a',
  trackId: nursing.id,
};
const me = {
  id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
  staffId: 'A0001',
  name: 'สมศรีสุดาวรรณ ประเสริฐวงศ์ตระกูลไพบูลย์',
};
const date = '2026-11-03';
const shift = {
  id: '00000000-0000-4000-8000-000000000062',
  unitId: ward.id,
  date,
  shiftTypeId: night.id,
  trackId: nursing.id,
  minRankId: nursing.ranks[0]?.id ?? '',
  startsAt: `${date}T20:00:00+07:00`,
  endsAt: '2026-11-04T08:00:00+07:00',
  holder: { id: me.id, name: me.name },
  status: 'rostered',
};
const veins = { timeZone: 'Asia/Bangkok', shifts: [shift] };

const api: Api = {
  'GET /api/v1/session': {
    person: me,
    passwordSet: true,
    lineLinked: false,
    lineAvailable: true,
    grants: [],
    units: [ward.id],
  },
  'GET /api/v1/org': {
    name: 'โรงพยาบาลวัฒนาเฉลิมพระเกียรติ',
    slug: 'wattana',
    defaultLanguage: 'th',
    timeZone: 'Asia/Bangkok',
  },
  'GET /api/v1/notifications': {
    unread: 1,
    notices: [
      {
        id: '00000000-0000-4000-8000-000000000071',
        kind: 'roster.published',
        createdAt: '2026-10-20T10:00:00+07:00',
        read: false,
        roster: {
          id: '00000000-0000-4000-8000-000000000050',
          unitId: ward.id,
          unitName: ward.name,
          month: '2026-11',
        },
      },
    ],
  },
  'GET /api/v1/units': units,
  'GET /api/v1/tracks': [nursing],
  'GET /api/v1/shift-types': [night],
  'GET /api/v1/my-shifts': veins,
  'GET /api/v1/unit-shifts': {
    timeZone: 'Asia/Bangkok',
    shifts: [
      shift,
      {
        ...shift,
        id: '00000000-0000-4000-8000-000000000064',
        holder: undefined,
        status: 'vacancy',
      },
    ],
  },
  [`GET /api/v1/shifts/${shift.id}`]: {
    ...shift,
    rosterStatus: 'published',
    timeZone: 'Asia/Bangkok',
    history: [
      {
        at: '2026-10-20T09:00:00+07:00',
        action: 'shift.created',
        actor: 'รัชนีพรรณ หัวหน้าหอผู้ป่วยอายุรกรรม',
        changes: [
          { field: 'date', to: date },
          { field: 'shiftType', to: night.id },
          { field: 'holder', to: me.name },
        ],
      },
      {
        at: '2026-10-20T10:00:00+07:00',
        action: 'roster.published',
        actor: 'รัชนีพรรณ',
        changes: [],
      },
    ],
  },
};

// Each page, the Thai text it must show, and the long name it must wrap.
const pages: [string, string, RegExp, string][] = [
  ['the dashboard', '/', /เวร 7 วันข้างหน้า/, ward.name],
  ['the calendar', '/calendar?month=2026-11', /พฤศจิกายน 2569/, 'ด'],
  ['the vein list', `/shifts?date=${date}`, /3 พฤศจิกายน พ\.ศ\. 2569/, me.name],
  ['the unit’s vein list', `/shifts?date=${date}&tab=unit`, /3 พฤศจิกายน พ\.ศ\. 2569/, me.name],
  ['the shift', `/shifts/detail?id=${shift.id}`, /3 พ\.ย\. 2569/, nursing.ranks[0]?.name ?? ''],
];

for (const [name, path, thai, long] of pages) {
  test(`AC-12 ${name} fits a 360 px phone in Thai (AC-11)`, async ({ page }) => {
    await serveExport(page, api);
    await page.goto(path);
    await expect(page.getByText(thai).first()).toBeVisible();
    await expect(page.getByText(long).first()).toBeVisible();
    expect(await overflow(page)).toBe(0);
  });
}
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm build && pnpm exec playwright test`

Expected: it fails. Without Step 3's config, Playwright also collects the
Vitest files under `src/` and cannot load them (`describe is not defined`).
After Step 3 the five tests pass; to see a
real failure, replace `w-full` with `w-[600px]` in the calendar's table class
and rebuild: the calendar's AC-12 test fails with an overflow of 256 px
(the table plus the page's padding). Then restore it.

- [ ] **Step 3: Implement**

The config, and the `package.json` change already applied in Step 1:

Change `src/web/package.json`:

```diff
diff --git a/src/web/package.json b/src/web/package.json
index e1e84e3..c676a04 100644
--- a/src/web/package.json
+++ b/src/web/package.json
@@ -16,6 +16,7 @@
     "format:check": "prettier --check .",
     "test": "vitest run",
     "test:json": "vitest run --reporter=default --reporter=json --outputFile.json=test-results/vitest.json",
+    "test:e2e": "playwright test",
     "gen:api": "node scripts/api-types.mjs",
     "check:api": "node scripts/api-types.mjs --check"
   },
@@ -31,6 +32,7 @@
   "devDependencies": {
     "@eslint/js": "10.0.1",
     "@next/eslint-plugin-next": "16.4.0",
+    "@playwright/test": "1.56.1",
     "@tailwindcss/postcss": "4.3.3",
     "@testing-library/dom": "10.4.2",
     "@testing-library/jest-dom": "7.0.1",
```

Create `src/web/playwright.config.ts`:

```ts
import { defineConfig, devices } from '@playwright/test';

// Playwright checks the static export in out/ in a real browser, on a
// 360 px phone (AC-12). It needs no server: each test serves out/ and
// mocks the API through page.route (e2e/export.ts), so `pnpm build` first.
// The browsers are installed once with `pnpm exec playwright install
// chromium`, or found through PLAYWRIGHT_BROWSERS_PATH. Playwright empties
// its output folder when it starts, so it gets its own, which leaves
// Vitest's test-results/vitest.json alone.
export default defineConfig({
  testDir: 'e2e',
  outputDir: 'test-results/e2e',
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['json', { outputFile: 'test-results/playwright.json' }]],
  use: {
    ...devices['Pixel 5'],
    viewport: { width: 360, height: 740 },
    baseURL: 'http://vein.test',
    locale: 'th-TH',
    timezoneId: 'Asia/Bangkok',
  },
  projects: [{ name: 'phone', use: { browserName: 'chromium' } }],
});
```

Change `src/web/README.md`:

```diff
diff --git a/src/web/README.md b/src/web/README.md
index 7938b21..93421e3 100644
--- a/src/web/README.md
+++ b/src/web/README.md
@@ -30,30 +30,32 @@ cd ../server && VEIN_WEB_DIR=../web/out go run ./cmd/vein-api
 
 ## Check it
 
-| Command             | Does                                                                                                                                                 |
-| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
-| `pnpm test`         | Vitest with Testing Library, in jsdom                                                                                                                |
-| `pnpm test:json`    | the same, also writing `test-results/vitest.json` for `.claude/scripts/ac_coverage.py --results`                                                     |
-| `pnpm typecheck`    | `next typegen`, then `tsc --noEmit`, strict                                                                                                          |
-| `pnpm lint`         | ESLint: typescript-eslint strict type-checked rules, react-hooks and Next's rules                                                                    |
-| `pnpm format:check` | Prettier; `pnpm format` fixes                                                                                                                        |
-| `pnpm gen:api`      | writes `src/api/schema.ts` from `../server/internal/httpapi/openapi.json`                                                                            |
-| `pnpm check:api`    | fails if `src/api/schema.ts` is out of date with the contract                                                                                        |
-| `pnpm build`        | `next build` writes the static export to `out/`, then `scripts/check-export.mjs` fails on any inline style, which the Content-Security-Policy blocks |
+| Command             | Does                                                                                                                                                          |
+| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
+| `pnpm test`         | Vitest with Testing Library, in jsdom                                                                                                                         |
+| `pnpm test:json`    | the same, also writing `test-results/vitest.json` for `.claude/scripts/ac_coverage.py --results`                                                              |
+| `pnpm typecheck`    | `next typegen`, then `tsc --noEmit`, strict                                                                                                                   |
+| `pnpm lint`         | ESLint: typescript-eslint strict type-checked rules, react-hooks and Next's rules                                                                             |
+| `pnpm format:check` | Prettier; `pnpm format` fixes                                                                                                                                 |
+| `pnpm gen:api`      | writes `src/api/schema.ts` from `../server/internal/httpapi/openapi.json`                                                                                     |
+| `pnpm check:api`    | fails if `src/api/schema.ts` is out of date with the contract                                                                                                 |
+| `pnpm build`        | `next build` writes the static export to `out/`, then `scripts/check-export.mjs` fails on any inline style, which the Content-Security-Policy blocks          |
+| `pnpm test:e2e`     | Playwright: the built `out/` in Chromium on a 360 px phone, the API mocked (`e2e/`); run `pnpm build` first, and `pnpm exec playwright install chromium` once |
 
 A test that proves an acceptance criterion names it in its `describe` or `it` title, such as `describe('AC-09 first sign-in with a one-time code', …)`.
 
 ## Layout
 
-| Path             | Holds                                                                                                                                                                                                                                                                                                                                     |
-| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
-| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`, the roster at `(member)/roster`. No dynamic segments: a static export has none; the unit and the month go in the query string |
-| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                                                                                                           |
-| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                                                                                                                                              |
-| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`, the roster's in `roster.ts`, the notices' in `notices.ts`)                                                                                                                               |
-| `src/i18n`       | i18next setup, the texts, `th.json` (default) and `en.json`, and `format.ts`, which shows dates in Thai with Buddhist-era years and times in the organisation's time zone                                                                                                                                                                 |
-| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen or saving a file, behind one object tests can watch                                                                                                                                                                                                    |
-| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session, setup and roster fixtures, `browserZone` for a browser in another time zone, and the render helper                                                                                                                                                             |
-| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                                                                                                                                              |
+| Path             | Holds                                                                                                                                                                                                                                                                                                                                                                                                                               |
+| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
+| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`, the roster at `(member)/roster`, the staff's views at `(member)/calendar`, `(member)/shifts` and `(member)/shifts/detail`. No dynamic segments: a static export has none; the unit and the month go in the query string |
+| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                                                                                                                                                                                                     |
+| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                                                                                                                                                                                                                                        |
+| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`, the roster's in `roster.ts`, the notices' in `notices.ts`, the staff's views' in `veins.ts`)                                                                                                                                                                                       |
+| `src/i18n`       | i18next setup, the texts, `th.json` (default) and `en.json`, and `format.ts`, which shows dates in Thai with Buddhist-era years and times in the organisation's time zone                                                                                                                                                                                                                                                           |
+| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen or saving a file, behind one object tests can watch                                                                                                                                                                                                                                                                                              |
+| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session, setup and roster fixtures, `browserZone` for a browser in another time zone, and the render helper                                                                                                                                                                                                                                                       |
+| `e2e`            | Playwright tests of the built export (`pnpm test:e2e`), with `export.ts`, which serves `out/` and mocks the API in the browser                                                                                                                                                                                                                                                                                                      |
+| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                                                                                                                                                                                                                                        |
 
 Never add a `src/pages` folder: beside `app`, Next reads it as the Pages Router and `next build` fails.
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
pnpm test:e2e
```

Then from the repository root:

```sh
(cd src/web && pnpm test:json)
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --run \
  --results "$PWD/src/web/test-results/vitest.json" --results "$PWD/src/web/test-results/playwright.json"
```

Expected: every command exits 0; the five AC-12 tests pass; the report shows AC-12 with 5 passing tests.
Pass absolute paths to `--results`; the script resolves relative ones from another directory.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/README.md \
  src/web/e2e/export.ts \
  src/web/e2e/phone.spec.ts \
  src/web/package.json \
  src/web/playwright.config.ts \
  src/web/pnpm-lock.yaml
git commit -m "<ticket> test: check the staff screens on a 360 px phone"
```

---

## Spec coverage

`.claude/scripts/ac_coverage.py` counts tests named with each AC id:
- the Go tests, through `--run`;
- the Vitest tests, through `--results …/vitest.json`;
- the Playwright tests, through `--results …/playwright.json`.

At the end of Task 11, in the verification copy, it counted these passing
tests: 12 naming AC-10, 16 naming AC-11, 5 naming AC-12, 23 naming AC-18,
8 naming AC-19, 12 naming AC-20 and 14 naming AC-21. Those counts include
the journey's subtests.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-10 No LINE linked | Notices are in the app (Plan 4). The session says whether LINE can be linked (Task 4). A banner in the notices prompts a person without LINE to link it where it can be linked (Task 9). Every unread notice can be reached (Tasks 4, 9). | `TestAC10*`, Vitest `AC-10 …`, journey `AC-10/…` | Sending the notice through LINE when a person *has* linked it is **Plan 9's** |
| AC-11 Language and dates | Thai by default, English as an option (Plan 2). Buddhist-era dates on the detail, list, calendar and dashboard (Tasks 5–8). Checked in a real browser (Task 11). | Vitest `AC-11 …`, Playwright `… (AC-11)` | None for Stage 1 screens |
| AC-12 Responsive web | Each staff screen is laid out for 360 px (Tasks 5–8). A real Chromium at 360 px checks that the dashboard, calendar, both list tabs and the detail do not scroll sideways, and that they render Thai (Task 11). | Playwright `AC-12 …` | If open question 1 is declined: a manual check, and AC-12 stays partial |
| AC-18 Dashboard | The next seven days of the person's shifts, in the organisation's zone (Tasks 1, 8, 10). | `TestAC18*`, Vitest `AC-18 …` | Trades, "needs your action", open shifts and approvals: **Plan 8** |
| AC-19 Calendar | A month of days with the person's shift badges; tapping a day opens its vein list (Tasks 1, 7, 10). | `TestAC18*` (data), Vitest `AC-19 …`, journey `AC-19/…` | The number of open shifts per day: **Plan 8** |
| AC-20 Vein list | The tabs Mine and My unit's roster. Rows with the badge, times, unit, holder or Vacancy, and status (Tasks 2, 6, 10). | `TestAC20*`, Vitest `AC-20 …`, journey `AC-20/…` | The Open for me tab, the on-top amount and Stage 2 statuses: **Plan 8** |
| AC-21 Vein detail | The unit path, date, type and times, track and minimum rank, holder, status and history (Tasks 3, 5, 10). | `TestAC21*`, Vitest `AC-21 …`, journey `AC-21/…` | The on-top amount and trade events in the history: **Plan 8** |

Also proved along the way, though other plans own these ACs:
- AC-57, for every new screen's "today", month and times (Tasks 5–8);
- AC-58, for the new routes: another organisation's shift is 404, and
  RLS covers migration 0017's index through the table.

## Not in this plan

- **Plan 8:** the Stage 2 parts of AC-18 to AC-21:
  - the Open for me tab, open-shift counts on the calendar, and the
    dashboard's trades, actions, open shifts and approvals;
  - on-top amounts, and listing, request and approval statuses and events
    in the history.
- **Plan 9:**
  - sending notices through LINE (the LINE package has linking only, no
    Messaging client);
  - the audit viewer;
  - paging through notices beyond 50. With unread first, every unread
    notice can be reached without paging.
- **Left out, not needed by an AC:**
  - moving `RosterScreen`'s own shift list onto `VeinRow`;
  - a week view;
  - swiping between days;
  - an offline cache;
  - shadcn/ui.

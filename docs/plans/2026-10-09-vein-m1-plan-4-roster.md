# Vein M1 Plan 4 — Roster Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-041. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** a Roster Manager fills a unit's month: they download its Excel
template, check a filled-in file, which reports unknown staff IDs, unknown
codes, overlapping shifts and people who are not members of the unit, and
import it, which saves the valid content as a Draft (AC-13). They edit
single shifts, each keeping its type's track and, by default, its holder's
rank as its minimum (AC-15), and publish; the unit's members then see the
roster and each gets an in-app notice (AC-14). A new file for a published
roster shows a preview of its changes, never overwrites a traded shift, and
flags it as a conflict (AC-16). Every time is worked out and shown in the
organisation's time zone, including night shifts that cross midnight
(AC-57). AC-17, a listed shift, needs listings, which are Plan 8's.

**Architecture:**
- **Server first, then screens.** Tasks 1–6 add the stores and the JSON
  API, each route in the route table with its access and its contract in
  `openapi.json`, as Plans 2 and 3 did. Tasks 7–10 add the roster screen,
  the editor, the import and the notices; Task 11 drives the whole month
  through the real server and database.
- **New packages.** `roster` (months, shift times in the organisation's
  zone, the checks a shift passes, the store, and what an import does);
  `sheet` (Plan 3's hardened `.xlsx` reader, now shared); `rosterimport`
  (reading and matching a roster file, writing the template); `notice`
  (in-app notices). Migrations 0015 (`rosters`, `shifts`) and 0016
  (`notifications`).
- **Times are instants, worked out once.** A shift stores `starts_at` and
  `ends_at`, computed from its date and its type's local start and length
  in the organisation's zone when it is written. The API answers them with
  the organisation's offset and names the zone; the app formats them with
  that zone, never the browser's.
- **Every roster write takes the org lock.** Adding, changing, removing,
  importing and publishing first lock the organisation (`lockTree`), so
  the overlap check and the write cannot interleave with another roster
  write. Overlaps are checked in Go across all of the holder's rosters.
- **The import is a preview, then a write of what was previewed.** The file
  becomes the roster: kept, added, removed; problem cells are left out and
  reported; traded shifts and vacancies stay and are reported as
  conflicts. `apply` needs the revision the preview answered.
- **Notices are rows.** Publishing writes one `notifications` row per
  active member; home lists them. LINE delivery is Plan 9's.
- **The app.** `/roster?unit=…&month=…`, its URL state through nuqs;
  hooks in `src/api/roster.ts` and `src/api/notices.ts`; the screen in
  `src/screens/RosterScreen.tsx` with `ShiftEditor` and `RosterImport`;
  dates and times in `src/i18n/format.ts`.

**Tech stack:** as Plan 3 (Go 1.25, pgx v5, PostgreSQL 16 or newer,
excelize v2.11.0; Next.js 16 static export, React 19, TanStack Query,
react-i18next, Tailwind 4, Vitest). New: `nuqs` 2.10.2 for URL state
(Task 7); Go's embedded `time/tzdata` (Task 1).

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-13 to AC-17, AC-57; AC-11 and AC-12 for the screen).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Plan 3, whose conventions this plan keeps:
  [`2026-10-08-vein-m1-plan-3-admin-setup.md`](2026-10-08-vein-m1-plan-3-admin-setup.md),
  and its defaults,
  [`docs/raw/2026-10-08-plan-3-open-questions-defaults.md`](../raw/2026-10-08-plan-3-open-questions-defaults.md).
- This plan's open questions and their defaults:
  [`docs/raw/2026-10-09-plan-4-open-questions-defaults.md`](../raw/2026-10-09-plan-4-open-questions-defaults.md).
- `src/server/README.md`: its tenancy rules bind migrations 0015 and 0016,
  and its API rules every handler.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md`,
  `.claude/skills/typescript-standards/SKILL.md`.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432` as
  `src/server/README.md` says, or `VEIN_TEST_ADMIN_URL` and
  `VEIN_TEST_APP_URL`.
- A test that proves an AC carries its id: `TestAC13…` or a subtest
  `AC-13/…` in Go; a `describe` or `it` title containing `AC-13` in Vitest.
- No test depends on today's date. Server tests that need a month take the
  month after the fixture's clock, or after now in Bangkok; store tests and
  web tests use a fixed month as plain data, and the one web test of the
  default month works it out from the clock. No test waits on a timer or
  on how fast a screen renders: they wait for what the screen shows.
- Every migration is a new file with its pin in `migrationPins`; the pins
  below are of the files exactly as this plan gives them.
- Every new permitted route gets a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403`
  (`vein023_acceptance_test.go`); the test fails until it has one.
- Every error code the API answers has a text in `th.json` and `en.json`;
  from Task 1, `TestEveryErrorCodeHasATextInBothLanguages` fails otherwise.
- A task that changes `openapi.json` regenerates the app's types with
  `pnpm gen:api` and commits `src/web/src/api/schema.ts` with it, so
  `pnpm check:api` passes after every task. The generated file is not
  shown here.
- New files are given in full; changed files as the diff against the task
  before, which applies with `git apply` from the repository root.
- Links the app builds are paths of the app itself; data that names staff
  (the template, an import preview) is kept in no client cache longer than
  a screen shows it.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was compiled and run in a
throwaway copy of the repository at VEIN-041's state, task by task, on
PostgreSQL 16 with a scratch database. After each of Tasks 1–6,
`gofmt -l`, `go vet ./...` and the task's packages passed, and the whole
Go suite passed with `-race` after Tasks 6 and 11; `pnpm check:api` and
`pnpm typecheck` passed after each task that changed the contract. After
each of Tasks 7–10, `pnpm format:check`, `lint`, `typecheck`, `test`,
`build` and `check:api` passed (291 Vitest tests before, 318 after Task
10). The diffs were taken from that copy's commits. The failing runs of
each red step were not recorded; the expected failures are the compile and
import errors the missing names cause.

---

## Decisions

Under the gate waiver of 2026-10-04 the orchestrator adopts the
recommended answer of each and records it. The ones a product owner may
want to change are also in
[`docs/raw/2026-10-09-plan-4-open-questions-defaults.md`](../raw/2026-10-09-plan-4-open-questions-defaults.md).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | How are overlaps prevented? | **In Go, under the org lock** (`lockTree`) every roster write takes, against all of the holder's shifts in every roster (Tasks 2, 5). No exclusion constraint. | A constraint would need `btree_gist` and could not report which cell of an import overlaps; the lock is already how Plan 3 serialises tree-scoped writes. |
| D2 | Who is a member of a unit? | **Exactly its members, home or secondary** (`memberships`); a member of a child unit is not a member of its parent. | AC-13 says "members of the unit"; the tree's boundaries are for trading (AC-22), not rostering. Open question 1. |
| D3 | What does an import do with problem cells? | **Leaves them out, reports each, and saves the rest** (Task 5). | AC-13: "reports … and saves the valid content as a Draft". Plan 3's staff import stays all or nothing. |
| D4 | What is an import of a month that has shifts? | **The file is the roster:** shifts it names are kept (same date, type and rostered holder), new ones added, missing ones removed. | A Roster Manager's file is their whole month; merging would leave removed shifts behind. The preview shows every removal first. |
| D5 | How does a preview become the write? | **One route, `apply` false or true, and the preview's `revision`** (409 `roster_changed` otherwise). | AC-16's preview must be what is applied; a stateless preview needs no stored upload. |
| D6 | What may an import never change? | **A traded shift and a vacancy:** never changed or removed, reported as `conflicts`; the file's other wishes for that slot are left out. | AC-16. A file still naming the rostered holder keeps the shift with no conflict. |
| D7 | When are a shift's times worked out? | **When it is written**, in the organisation's zone; changing a type later does not move existing shifts. | AC-57, and a published shift must not move under staff who planned around it. |
| D8 | How are members notified? | **An in-app notice per active member, on publishing only.** Re-imports and single edits after publishing do not notify. | AC-14 names publishing; per-shift change notices are Plan 9's with LINE. Open question 4. |
| D9 | How is the template delivered? | **JSON `{fileName, file}`, file in base64**, written after the transaction (`call.after`), filled with the roster's codes by rostered holder, with a `Codes` sheet. | Keeps the API JSON-only like the imports; importing it unchanged changes nothing. |
| D10 | How are two shifts in one cell written? | **The whole cell first, then split on spaces, commas or `/`; at most three.** | Wards write `ช/บ`; a code that itself holds `/` still works. Open question 3. |
| D11 | Where do the unit and month live in the app? | **In the URL, through nuqs** (`/roster?unit=…&month=…`). | The TypeScript standards ask for nuqs once a screen keeps a month in the URL; Plan 3 deferred it until now (its D9). Open question 5. |
| D12 | How does the app know the person's units? | **The session gains `units`, home first.** | The roster opens on the home unit with no extra call; Plan 5's listings need the same. |
| D13 | How does a month's grid fit a phone? | **It scrolls sideways in its own region; the page does not**, and the person's own shifts are listed above it. | AC-12 for the page; a month of 31 columns cannot fit 360 px. |
| D14 | Who sees a Draft? | **Only whoever holds `roster.manage` at the unit**; to anyone else the month reads as having no roster. | AC-14: published shifts become visible to members. |
| D15 | Who reads a roster? | **A member of the unit, or whoever holds `roster.view` or `roster.manage` at it or above** (route access `member`, checked in the handler). | No role is assigned to staff automatically, so membership must suffice. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| Plan 3, "Not in this plan" | The roster import that maps codes to shift types with `shifttype.Match` | 3 |
| Plan 3, D9 | nuqs, now that a screen keeps its month in the URL | 7 |
| Found in system design | A shift type rosters use must keep its track: 409 `shift_type_in_use` | 1 |
| Found in system design | Plan 3's hardened `.xlsx` reader moves to `internal/sheet`, shared by both imports | 3 |
| Found in system design | `GET /org` answers the time zone the app shows times in | 2 |
| Found in system design | Nothing checked that every error code has a Thai and an English text | 1 |
| Found in system design | `FirstOverlap` with no shift to skip passed over busy times that have no ID | 1 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on |
|---|---|---|---|
| 1 | Store rosters and shifts | AC-15, AC-57 (→ 2, 7); AC-13 (→ 2, 3, 5) | VEIN-041 |
| 2 | Read rosters and edit single shifts over the API | AC-14 (→ 4, 8); AC-13 (→ 5); AC-15 (→ 8); AC-57 (→ 7); AC-17 → Plan 8 | 1 |
| 3 | Read roster workbooks | AC-13 (→ 5, 6, 9) | 2 |
| 4 | Publish a roster and notify its members | AC-14 (→ 8, 10) | 3 |
| 5 | Import a roster with a preview | AC-13, AC-16 (screens → 9); AC-17 → Plan 8 | 4 |
| 6 | Download the roster template | AC-13 (→ 9) | 5 |
| 7 | Open a unit's roster in the browser | AC-57 finished; AC-14 (→ 8, 10) | 6 |
| 8 | Edit shifts and publish in the browser | AC-15 finished; AC-14 (→ 10) | 7 |
| 9 | Import a roster and download its template in the browser | AC-13, AC-16 finished | 8 |
| 10 | Show in-app notices | AC-14 finished | 9 |
| 11 | Prove the roster journey end to end | AC-13 to AC-16, AC-57 end to end | 10 |

Tickets run one at a time, in this order: migrations 0015 and 0016 are
numbered in sequence (Tasks 1 and 4), each server task extends
`routes.go`, `errors.go`, `openapi.json` and the access test the task
before changed, and each web task extends `src/api/roster.ts`,
`RosterScreen.tsx` and the text files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/migrations/0015_rosters.sql` | Rosters and shifts | 1 |
| `src/server/internal/roster/roster.go`, `check.go`, `store.go` | Months, times, the checks a shift passes, the store | 1, 4 |
| `src/server/internal/roster/import.go` | What writing a file into a roster does | 5 |
| `src/server/internal/shifttype/shifttype.go` | A type in use keeps its track | 1 |
| `src/server/internal/httpapi/texts_test.go` | Every error code has both texts | 1 |
| `src/server/internal/httpapi/rosters.go` | Reading rosters, single shifts, publishing | 2, 4 |
| `src/server/internal/people/manage.go` | A unit's members | 2 |
| `src/server/internal/sheet/sheet.go`, `internal/staffimport/staffimport.go` | The shared `.xlsx` reader | 3 |
| `src/server/internal/rosterimport/rosterimport.go`, `template.go` | Reading and matching a roster file; the template | 3, 6 |
| `src/server/internal/db/migrations/0016_notifications.sql`, `internal/notice/notice.go`, `internal/httpapi/notices.go` | In-app notices | 4 |
| `src/server/internal/httpapi/roster_import.go` | The import and the template over the API | 5, 6 |
| `src/server/internal/httpapi/routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go` | Each task's routes, error codes, contract and access case | 2, 4–7 |
| `src/web/src/components/Providers.tsx`, `src/web/src/test/setup.ts`, `navigation.ts` | nuqs and its test stand-in | 7 |
| `src/web/src/i18n/format.ts` | Dates in Thai with Buddhist-era years; times in the organisation's zone | 7 |
| `src/web/src/api/roster.ts`, `notices.ts` | The roster screens' and the notices' hooks | 7–10 |
| `src/web/app/(member)/roster/page.tsx`, `src/web/src/screens/RosterScreen.tsx` | The roster screen | 7–9 |
| `src/web/src/screens/ShiftEditor.tsx` | One person's day for a Roster Manager | 8 |
| `src/web/src/screens/RosterImport.tsx`, `src/web/src/browser.ts` | Template, check and import | 9 |
| `src/web/src/components/Notices.tsx`, `src/web/src/screens/HomeScreen.tsx` | Notices on home | 7, 10 |
| `src/web/src/i18n/th.json`, `en.json` | Texts and error codes | 1, 2, 4, 5, 7–10 |
| `src/server/cmd/vein-api/roster_journey_test.go`, `src/server/README.md`, `src/web/README.md` | The end-to-end proof and the docs | 11 |

---

### Task 1: Store rosters and shifts (AC-13, AC-15, AC-57 in part)

The roster's data and its pure rules, with no route yet.

- **Migration 0015:** `rosters` (one per unit and month; `draft` or
  `published`, set once; a `revision` counting its changes, from 1) and
  `shifts`. A shift's unit and month are its roster's
  (`shifts_roster_fk`), its date is in that month, its track is its type's
  (`shifts_type_fk`, through the new `shift_types_id_track_unique`), and
  its minimum rank is a rank of that track (`shifts_min_rank_fk`) (AC-15).
  `holder_id` is who holds it now (NULL for a vacancy, Plan 8);
  `rostered_holder_id` is who the roster gave it to, which a trade leaves,
  so a re-import recognises a traded shift (AC-16); `traded_at` is set by
  Plan 8. Both tables follow the README's tenancy rules.
- **Times (AC-57):** `starts_at` and `ends_at` are worked out from the
  date and the type's local start and length in the organisation's time
  zone when the shift is written, so a night shift crosses midnight and a
  daylight-saving zone keeps local times. The roster package embeds
  `time/tzdata`, so a host without a zone database still knows
  `Asia/Bangkok`.
- **`roster.Build`** checks a shift before it is written: the date is in
  the month, the holder is active and a member (home or secondary) of the
  roster's unit, the type is of the holder's track and applies at the unit
  or one above it; the minimum rank defaults to the holder's (AC-15).
  `FirstOverlap` finds a holder's shift sharing a moment with a new one
  (AC-13); touching shifts do not overlap.
- **A type in use keeps its track:** changing the track of a shift type
  that rosters use is refused, 409 `shift_type_in_use`, since the shifts'
  track is the type's.
- **Every error code has both texts:** `TestEveryErrorCodeHasATextInBothLanguages`
  reads every `code: "…"` in the API's Go files and fails on one that
  `th.json` or `en.json` lacks, so later tasks cannot forget one.

**Files:**
- Create: `src/server/internal/db/migrations/0015_rosters.sql`, `src/server/internal/roster/check.go`, `src/server/internal/roster/roster.go`, `src/server/internal/roster/store.go`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/shifttype/shifttype.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/server/internal/httpapi/shifttypes_test.go`, `src/server/internal/httpapi/texts_test.go`, `src/server/internal/roster/roster_test.go`, `src/server/internal/roster/store_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/httpapi/shifttypes_test.go`:

```diff
diff --git a/src/server/internal/httpapi/shifttypes_test.go b/src/server/internal/httpapi/shifttypes_test.go
index 010464f..65d7970 100644
--- a/src/server/internal/httpapi/shifttypes_test.go
+++ b/src/server/internal/httpapi/shifttypes_test.go
@@ -9,7 +9,10 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
+	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
+	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
 // AC-04: an Org Admin defines and changes shift types over the API; any
@@ -177,3 +180,52 @@ func TestAC04AShiftTypeChangeThatChangesNothingRecordsNoEvent(t *testing.T) {
 		t.Errorf("a change of nothing recorded %d audit events", n-before)
 	}
 }
+
+// AC-04 and AC-15: a shift's track is its type's, so a type that a roster
+// uses cannot move to another track; its other fields still change.
+func TestAC15AShiftTypeRostersUseKeepsItsTrack(t *testing.T) {
+	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
+	body := map[string]any{"code": "ช", "label": "Morning", "start": "08:00", "lengthMinutes": 480, "colour": "#ffd700",
+		"trackId": s.track.ID}
+	morning := decodeBody[shiftTypeBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/shift-types", body, http.StatusCreated))
+	ann := s.addPerson(t, "N0001", "Ann", s.ward.ID)
+	ctx := context.Background()
+	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
+		m, err := roster.ParseMonth("2026-11")
+		if err != nil {
+			return err
+		}
+		r, _, err := roster.Ensure(ctx, tx, s.ward.ID, m)
+		if err != nil {
+			return err
+		}
+		st, err := shifttype.Get(ctx, tx, morning.ID)
+		if err != nil {
+			return err
+		}
+		tree, err := org.LoadTree(ctx, tx)
+		if err != nil {
+			return err
+		}
+		loc, err := roster.Location(s.org.TimeZone)
+		if err != nil {
+			return err
+		}
+		sh, err := roster.Build(roster.Place{Tree: tree, UnitID: s.ward.ID, Month: m, Loc: loc}, m.Date(2), st, ann, "")
+		if err != nil {
+			return err
+		}
+		_, err = roster.Add(ctx, tx, r, []roster.NewShift{sh})
+		return err
+	})
+	var medicine track.Track
+	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
+		var err error
+		medicine, err = track.Create(ctx, tx, "Medicine", []string{"Intern"})
+		return err
+	})
+	body["trackId"] = medicine.ID
+	expectError(t, s.admin.do(http.MethodPut, "/api/v1/shift-types/"+morning.ID, body), http.StatusConflict, "shift_type_in_use")
+	body["trackId"], body["label"] = s.track.ID, "Morning (ward)"
+	s.admin.mustDo(http.MethodPut, "/api/v1/shift-types/"+morning.ID, body, http.StatusOK)
+}
```

Create `src/server/internal/httpapi/texts_test.go`:

```go
package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The app shows every refusal in the reader's language, from error.<code>
// in its text files (src/web/src/i18n). Every code the API's handlers and
// errors.go can answer with is there, in Thai and in English.
func TestEveryErrorCodeHasATextInBothLanguages(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`code:\s*"([a-z_]+)"`)
	codes := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllSubmatch(src, -1) {
			codes[string(m[1])] = true
		}
	}
	if len(codes) < 40 {
		t.Fatalf("found %d error codes in the package; the pattern no longer matches how errors are written", len(codes))
	}
	sorted := make([]string, 0, len(codes))
	for c := range codes {
		sorted = append(sorted, c)
	}
	sort.Strings(sorted)
	for _, lng := range []string{"th", "en"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "i18n", lng+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var texts struct {
			Error map[string]string `json:"error"`
		}
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s.json: %v", lng, err)
		}
		for _, c := range sorted {
			if strings.TrimSpace(texts.Error[c]) == "" {
				t.Errorf("%s.json has no error.%s", lng, c)
			}
		}
	}
}
```

Create `src/server/internal/roster/roster_test.go`:

```go
package roster_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

func mustLoc(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := roster.Location(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestMonthsAreParsedAndCounted(t *testing.T) {
	for _, c := range []struct {
		in   string
		days int
	}{{"2026-02", 28}, {"2028-02", 29}, {"2026-04", 30}, {"2026-12", 31}, {"2000-01", 31}, {"2099-12", 31}} {
		m, err := roster.ParseMonth(c.in)
		if err != nil || m.String() != c.in || m.Days() != c.days {
			t.Errorf("ParseMonth(%q) = %v (%d days), %v; want %d days", c.in, m, m.Days(), err, c.days)
		}
	}
	for _, bad := range []string{"", "2026-13", "2026-00", "2026-1", "1999-12", "2100-01", "26-11", "2026/11", "+026-11", "2026-+1"} {
		if _, err := roster.ParseMonth(bad); !errors.Is(err, roster.ErrInvalidMonth) {
			t.Errorf("ParseMonth(%q) = %v, want ErrInvalidMonth", bad, err)
		}
	}
	m, _ := roster.ParseMonth("2026-12")
	if m.Next().String() != "2027-01" || m.Prev().String() != "2026-11" || m.First() != "2026-12-01" || m.Date(31) != "2026-12-31" {
		t.Errorf("around 2026-12: next %v, prev %v, first %s", m.Next(), m.Prev(), m.First())
	}
	if d, err := m.Day("2026-12-09"); err != nil || d != 9 {
		t.Errorf("Day(2026-12-09) = %d, %v", d, err)
	}
	for _, bad := range []string{"2026-11-30", "2027-01-01", "2026-12-32", "9 December"} {
		if _, err := m.Day(bad); !errors.Is(err, roster.ErrInvalidDate) {
			t.Errorf("Day(%q) = %v, want ErrInvalidDate", bad, err)
		}
	}
}

// AC-57: a shift's times are its type's local start and length on its date
// in the organisation's time zone, crossing midnight where the type does.
func TestAC57ShiftTimesAreInTheOrganisationsTimeZone(t *testing.T) {
	bangkok := mustLoc(t, "Asia/Bangkok")
	night := shifttype.Type{Start: 20 * 60, Length: 12 * 60}
	start, end, err := roster.Times(bangkok, "2026-11-30", night)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-57/a night shift starts at 20:00 Bangkok time, 13:00 UTC", func(t *testing.T) {
		if want := time.Date(2026, 11, 30, 13, 0, 0, 0, time.UTC); !start.Equal(want) {
			t.Errorf("start = %v, want %v", start, want)
		}
	})
	t.Run("AC-57/and ends at 08:00 the next day, in the next month", func(t *testing.T) {
		local := end.In(bangkok)
		if local.Day() != 1 || local.Month() != time.December || local.Hour() != 8 {
			t.Errorf("end = %v, want 08:00 on 1 December in Bangkok", local)
		}
		if roster.MonthAt(end, bangkok).String() != "2026-12" || roster.MonthAt(start, bangkok).String() != "2026-11" {
			t.Errorf("months of start and end = %v, %v", roster.MonthAt(start, bangkok), roster.MonthAt(end, bangkok))
		}
	})
	t.Run("AC-57/the same type in another zone starts at another instant", func(t *testing.T) {
		other, _, err := roster.Times(mustLoc(t, "Europe/London"), "2026-11-30", night)
		if err != nil || other.Equal(start) {
			t.Errorf("London start = %v, %v; want an instant other than Bangkok's %v", other, err, start)
		}
	})
	t.Run("AC-57/across a clock change a shift lasts its length", func(t *testing.T) {
		// Europe/London goes back an hour at 02:00 on 25 October 2026.
		s, e, err := roster.Times(mustLoc(t, "Europe/London"), "2026-10-24", night)
		if err != nil || e.Sub(s) != 12*time.Hour || e.In(s.Location()).Hour() != 7 {
			t.Errorf("night across the change = %v to %v, %v; want 12 hours, ending 07:00 local", s, e, err)
		}
	})
	if _, err := roster.Location("Mars/Olympus"); !errors.Is(err, roster.ErrInvalidZone) {
		t.Errorf("Location(Mars/Olympus) = %v, want ErrInvalidZone", err)
	}
	if _, _, err := roster.Times(bangkok, "30/11/2026", night); !errors.Is(err, roster.ErrInvalidDate) {
		t.Errorf("Times with a bad date = %v, want ErrInvalidDate", err)
	}
}

func TestShiftsThatTouchDoNotOverlap(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 1, h, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name         string
		a, b, c, d   int
		wantOverlaps bool
	}{
		{"back to back", 0, 8, 8, 16, false},
		{"one hour shared", 0, 8, 7, 15, true},
		{"one inside the other", 0, 12, 2, 4, true},
		{"apart", 0, 8, 9, 10, false},
	} {
		if got := roster.Overlap(at(c.a), at(c.b), at(c.c), at(c.d)); got != c.wantOverlaps {
			t.Errorf("%s: Overlap = %v", c.name, got)
		}
	}
}

// AC-13 and AC-15: a shift goes only to an active member of the roster's
// unit, of a type of their track that applies there; its track is the
// type's and its minimum rank defaults to the holder's rank.
func TestAC15BuildChecksTheHolderAndTheType(t *testing.T) {
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "ward", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := roster.ParseMonth("2026-11")
	pl := roster.Place{Tree: tree, UnitID: "ward", Month: m, Loc: mustLoc(t, "Asia/Bangkok")}
	ann := people.Person{ID: "ann", TrackID: "nursing", RankID: "rn", Active: true, HomeUnitID: "ward"}
	morning := shifttype.Type{ID: "morning", Code: "ช", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing", UnitID: "surgery"}

	s, err := roster.Build(pl, "2026-11-03", morning, ann, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-15/the track is the type's and the minimum rank the holder's", func(t *testing.T) {
		if s.TrackID != "nursing" || s.MinRankID != "rn" || s.HolderID != "ann" || s.TypeID != "morning" {
			t.Errorf("shift = %+v", s)
		}
	})
	t.Run("AC-15/a minimum rank given by hand is kept", func(t *testing.T) {
		s, err := roster.Build(pl, "2026-11-03", morning, ann, "pn")
		if err != nil || s.MinRankID != "pn" {
			t.Errorf("shift = %+v, %v; want minimum rank pn", s, err)
		}
	})
	t.Run("AC-57/the times are the type's on the date in Bangkok", func(t *testing.T) {
		if want := time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC); !s.StartsAt.Equal(want) || s.EndsAt.Sub(s.StartsAt) != 8*time.Hour {
			t.Errorf("times = %v to %v", s.StartsAt, s.EndsAt)
		}
	})
	secondary := ann
	secondary.HomeUnitID, secondary.SecondaryUnitIDs = "medicine", []string{"ward"}
	if _, err := roster.Build(pl, "2026-11-03", morning, secondary, ""); err != nil {
		t.Errorf("a secondary member = %v, want a shift", err)
	}
	for _, c := range []struct {
		name string
		date string
		typ  func(*shifttype.Type)
		who  func(*people.Person)
		want error
	}{
		{"AC-13/a date outside the month", "2026-12-01", nil, nil, roster.ErrInvalidDate},
		{"AC-13/someone who is not a member of the unit", "2026-11-03", nil, func(p *people.Person) { p.HomeUnitID = "medicine" }, roster.ErrNotMember},
		{"AC-13/someone switched off", "2026-11-03", nil, func(p *people.Person) { p.Active = false }, roster.ErrInactiveHolder},
		{"AC-15/a type of another track", "2026-11-03", func(st *shifttype.Type) { st.TrackID = "medicine" }, nil, roster.ErrWrongTrack},
		{"AC-13/a type of another unit", "2026-11-03", func(st *shifttype.Type) { st.UnitID = "medicine" }, nil, roster.ErrTypeNotAtUnit},
		{"AC-13/a type of a unit the tree does not have", "2026-11-03", func(st *shifttype.Type) { st.UnitID = "gone" }, nil, roster.ErrTypeNotAtUnit},
	} {
		t.Run(c.name, func(t *testing.T) {
			typ, who := morning, ann
			if c.typ != nil {
				c.typ(&typ)
			}
			if c.who != nil {
				c.who(&who)
			}
			if _, err := roster.Build(pl, c.date, typ, who, ""); !errors.Is(err, c.want) {
				t.Errorf("Build = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-13/a shift that shares a moment with the holder's other shift overlaps it", func(t *testing.T) {
		busy := []roster.Shift{{ID: "night", HolderID: "ann", StartsAt: s.StartsAt.Add(-4 * time.Hour), EndsAt: s.StartsAt.Add(time.Hour)}}
		if got, ok := roster.FirstOverlap(busy, s, ""); !ok || got.ID != "night" {
			t.Errorf("FirstOverlap = %+v, %v; want the night shift", got, ok)
		}
		if _, ok := roster.FirstOverlap(busy, s, "night"); ok {
			t.Error("FirstOverlap skipping the night shift found an overlap")
		}
		busy[0].HolderID = "cat"
		if _, ok := roster.FirstOverlap(busy, s, ""); ok {
			t.Error("another person's shift counted as an overlap")
		}
	})
}
```

Create `src/server/internal/roster/store_test.go`:

```go
package roster_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A with a Nursing track (PN, RN), a morning
// and a night shift type, and Ann (RN) at home in the ward.
type fixture struct {
	pool           *db.AppPool
	org            org.Org
	ward           org.Unit
	nursing        track.Track
	morning, night shifttype.Type
	ann            people.Person
	month          roster.Month
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	f.month, _ = roster.ParseMonth("2026-11")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"PN", "RN"}); err != nil {
			return err
		}
		if f.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 8 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		if f.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60,
			Colour: "#000080", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		f.ann, err = people.Create(ctx, tx, people.NewPerson{StaffID: "N001", Name: "Ann", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		return err
	})
	return f
}

// place is where the ward's shifts of the fixture's month go.
func (f fixture) place(t *testing.T, tx pgx.Tx) roster.Place {
	t.Helper()
	tree, err := org.LoadTree(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return roster.Place{Tree: tree, UnitID: f.ward.ID, Month: f.month, Loc: mustLoc(t, f.org.TimeZone)}
}

// shift builds Ann's shift of type st on day day of the month.
func (f fixture) shift(t *testing.T, tx pgx.Tx, st shifttype.Type, day int) roster.NewShift {
	t.Helper()
	s, err := roster.Build(f.place(t, tx), f.month.Date(day), st, f.ann, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// AC-15: a roster is a Draft for one unit and month, and its shifts keep
// their type's track, the holder's rank as their minimum rank, and their
// times in the organisation's time zone.
func TestAC15RostersAndShiftsAreStored(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := roster.Find(ctx, tx, f.ward.ID, f.month); !errors.Is(err, roster.ErrNoRoster) {
			t.Errorf("Find before any roster = %v, want ErrNoRoster", err)
		}
		r, created, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		if !created || r.Status != roster.StatusDraft || r.Revision != 1 || r.Month != f.month || !r.PublishedAt.IsZero() {
			t.Errorf("new roster = %+v, created %v", r, created)
		}
		if again, created, err := roster.Ensure(ctx, tx, f.ward.ID, f.month); err != nil || created || again.ID != r.ID {
			t.Errorf("Ensure again = %+v, %v, %v; want the same roster", again, created, err)
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 30), f.shift(t, tx, f.morning, 2)})
		if err != nil {
			return err
		}
		if len(added) != 2 || added[0].Date != "2026-11-30" || added[1].Date != "2026-11-02" {
			t.Fatalf("added = %+v, want them in their order", added)
		}
		t.Run("AC-15/track, minimum rank and holders", func(t *testing.T) {
			s := added[0]
			if s.TrackID != f.nursing.ID || s.MinRankID != f.ann.RankID || s.HolderID != f.ann.ID || s.RosteredHolderID != f.ann.ID ||
				s.Traded || s.UnitID != f.ward.ID || s.RosterID != r.ID {
				t.Errorf("shift = %+v", s)
			}
		})
		t.Run("AC-57/the night shift ends at 08:00 Bangkok time on 1 December", func(t *testing.T) {
			if want := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC); !added[0].EndsAt.Equal(want) {
				t.Errorf("ends at %v, want %v", added[0].EndsAt, want)
			}
		})
		listed, err := roster.Shifts(ctx, tx, r.ID)
		if err != nil || len(listed) != 2 || listed[0].Date != "2026-11-02" {
			t.Errorf("Shifts = %+v, %v; want both by date", listed, err)
		}
		held, err := roster.HeldBetween(ctx, tx, []string{f.ann.ID}, added[0].EndsAt.Add(-time.Hour), added[0].EndsAt.Add(time.Hour))
		if err != nil || len(held) != 1 || held[0].ID != added[0].ID {
			t.Errorf("HeldBetween around the night's end = %+v, %v", held, err)
		}
		changed, err := roster.Change(ctx, tx, added[1].ID, f.shift(t, tx, f.night, 3))
		if err != nil || changed.TypeID != f.night.ID || changed.Date != "2026-11-03" {
			t.Errorf("Change = %+v, %v", changed, err)
		}
		if err := roster.Remove(ctx, tx, []string{added[1].ID}); err != nil {
			return err
		}
		if _, err := roster.GetShift(ctx, tx, added[1].ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("a removed shift = %v, want ErrNotFound", err)
		}
		if err := roster.Remove(ctx, tx, []string{added[1].ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("removing it again = %v, want ErrNotFound", err)
		}
		touched, err := roster.Touch(ctx, tx, r.ID)
		if err != nil || touched.Revision != 2 {
			t.Errorf("Touch = %+v, %v; want revision 2", touched, err)
		}
		found, err := roster.Find(ctx, tx, f.ward.ID, f.month)
		if err != nil || found.ID != r.ID || found.Revision != 2 {
			t.Errorf("Find = %+v, %v", found, err)
		}
		return nil
	})
}

// AC-15: the database keeps a shift in its roster's month, of its type's
// track, with a minimum rank of that track.
func TestAC15TheDatabaseRefusesAShiftThatBreaksItsRoster(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	var other track.Track
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		other, err = track.Create(ctx, tx, "Medicine", []string{"Intern"})
		return err
	})
	for _, c := range []struct {
		name string
		edit func(*roster.NewShift)
		want error
	}{
		{"AC-15/a minimum rank of another track", func(s *roster.NewShift) { s.MinRankID = other.Ranks[0].ID }, roster.ErrRankNotInTrack},
		{"AC-15/a track other than the type's", func(s *roster.NewShift) { s.TrackID = other.ID; s.MinRankID = other.Ranks[0].ID }, db.ErrNotFound},
		{"AC-13/a date outside the month", func(s *roster.NewShift) { s.Date = "2026-12-01" }, roster.ErrInvalidDate},
		{"AC-58/an unknown holder", func(s *roster.NewShift) { s.HolderID = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01" }, db.ErrNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
				r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
				if err != nil {
					return err
				}
				s := f.shift(t, tx, f.morning, 1)
				c.edit(&s)
				_, err = roster.Add(ctx, tx, r, []roster.NewShift{s})
				return err
			})
			if !errors.Is(err, c.want) {
				t.Errorf("Add = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-04/a shift type that shifts use keeps its track", func(t *testing.T) {
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
			if err != nil {
				return err
			}
			_, err = roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 5)})
			return err
		})
		testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := shifttype.Update(ctx, tx, f.morning.ID, shifttype.Fields{Code: "ช", Label: "Morning", Start: 9 * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: other.ID})
			if !errors.Is(err, shifttype.ErrTypeInUse) {
				t.Errorf("moving a used type to another track = %v, want ErrTypeInUse", err)
			}
			// The refusal left the transaction usable: the start time still
			// changes, and the stored shift keeps its own times.
			if _, err := shifttype.Update(ctx, tx, f.morning.ID, shifttype.Fields{Code: "ช", Label: "Morning", Start: 9 * 60,
				Length: 8 * 60, Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
				return err
			}
			r, err := roster.Find(ctx, tx, f.ward.ID, f.month)
			if err != nil {
				return err
			}
			shifts, err := roster.Shifts(ctx, tx, r.ID)
			if err != nil || len(shifts) != 1 || shifts[0].StartsAt.Hour() != 1 {
				t.Errorf("shifts = %+v, %v; want the 08:00 Bangkok start kept", shifts, err)
			}
			return nil
		})
	})
	t.Run("AC-13/a unit has one roster a month, and none outside 2000 to 2099", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO rosters (unit_id, month) VALUES ($1, '2026-11-15')", f.ward.ID)
			return err
		})
		if !db.ConstraintViolated(err, "rosters_month_check") {
			t.Errorf("a month starting on the 15th = %v, want rosters_month_check", err)
		}
	})
}

// AC-58: another organisation's rosters and shifts read as missing, and its
// units cannot have a roster made for them.
func TestAC58AnotherOrganisationsRostersAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs roster.Roster
	var theirShift roster.Shift
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		var err error
		if theirs, _, err = roster.Ensure(ctx, tx, other.ward.ID, other.month); err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, theirs, []roster.NewShift{other.shift(t, tx, other.morning, 1)})
		if err == nil {
			theirShift = added[0]
		}
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := roster.Find(ctx, tx, other.ward.ID, other.month); !errors.Is(err, roster.ErrNoRoster) {
			t.Errorf("Find at another organisation's unit = %v, want ErrNoRoster", err)
		}
		if _, err := roster.Get(ctx, tx, theirs.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Get another organisation's roster = %v, want ErrNotFound", err)
		}
		if _, err := roster.GetShift(ctx, tx, theirShift.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("GetShift of another organisation = %v, want ErrNotFound", err)
		}
		if err := roster.Remove(ctx, tx, []string{theirShift.ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Remove another organisation's shift = %v, want ErrNotFound", err)
		}
		if _, err := roster.Touch(ctx, tx, theirs.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Touch another organisation's roster = %v, want ErrNotFound", err)
		}
		held, err := roster.HeldBetween(ctx, tx, []string{other.ann.ID}, theirShift.StartsAt, theirShift.EndsAt)
		if err != nil || len(held) != 0 {
			t.Errorf("HeldBetween for another organisation's person = %+v, %v; want none", held, err)
		}
		if _, _, err := roster.Ensure(ctx, tx, other.ward.ID, f.month); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Ensure at another organisation's unit = %v, want ErrNotFound", err)
		}
		// The refusal left the transaction usable.
		_, _, err = roster.Ensure(ctx, tx, f.ward.ID, f.month)
		return err
	})
}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/roster/ ./internal/httpapi/`

Expected: FAIL; `internal/roster` does not exist yet, and the httpapi test
fails on the missing `shift_type_in_use` text and mapping.

- [ ] **Step 3: Implement**

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index ceebb0f..e98bc8a 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -30,6 +30,7 @@ var migrationPins = map[string]string{
 	"0012_shift_types.sql":    "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
 	"0013_settings.sql":       "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
 	"0014_setup_steps.sql":    "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
+	"0015_rosters.sql":        "582837d6bb9cd7a70d93a055b7d1b7e7eb1885b6f1af0ae131c062f6ee25b858",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/db/migrations/0015_rosters.sql`:

```sql
-- Rosters and shifts (AC-13 to AC-16, AC-57): a unit's roster for one
-- calendar month, a Draft until a Roster Manager publishes it, and its
-- shifts. These tables follow the server README's tenancy rules.
--
-- month is the first day of the roster's month. revision counts the
-- roster's changes, from 1, so that a change made from an old view of it
-- (an import previewed before another one applied) can be refused.
-- published_at is set exactly when the roster is published; a published
-- roster stays published.
CREATE TABLE rosters (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT rosters_org_id_fkey REFERENCES orgs (id),
    unit_id      uuid NOT NULL,
    month        date NOT NULL,
    status       text NOT NULL DEFAULT 'draft' CONSTRAINT rosters_status_check CHECK (status IN ('draft', 'published')),
    revision     integer NOT NULL DEFAULT 1 CONSTRAINT rosters_revision_check CHECK (revision >= 1),
    published_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT rosters_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT rosters_unit_month_unique UNIQUE (org_id, unit_id, month),
    -- The target of shifts_roster_fk, which keeps a shift in its roster's
    -- unit and month.
    CONSTRAINT rosters_id_unit_month_unique UNIQUE (org_id, id, unit_id, month),
    CONSTRAINT rosters_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT rosters_month_check CHECK (extract(day FROM month) = 1
                                          AND month >= DATE '2000-01-01' AND month < DATE '2100-01-01'),
    CONSTRAINT rosters_published_check CHECK ((status = 'published') = (published_at IS NOT NULL))
);

-- The target of shifts_type_fk below, which gives a shift its type's
-- track.
ALTER TABLE shift_types ADD CONSTRAINT shift_types_id_track_unique UNIQUE (org_id, id, track_id);

-- A shift is one person's work on one day of a roster (AC-15). Its unit and
-- month are its roster's (shifts_roster_fk), and its date is in that month.
-- Its track is its shift type's (shifts_type_fk), and its minimum rank a
-- rank of that track (shifts_min_rank_fk); the minimum rank never changes
-- when the shift is traded.
--
-- starts_at and ends_at are the instants the shift starts and ends, worked
-- out from its date and its type's local start time and length in the
-- organisation's time zone when the shift is written (AC-57): a shift keeps
-- its times when its type is changed later. A shift lasts at most a day, as
-- a type does.
--
-- holder_id is who is responsible for the shift now; NULL is a vacancy
-- (AC-32, Plan 8). rostered_holder_id is who the roster gave it to, which a
-- trade does not change, so that a new import recognises the shift.
-- traded_at is set when a trade or reassignment (Plan 8) changed the
-- holder: a re-import never changes or removes such a shift (AC-16).
CREATE TABLE shifts (
    id                 uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id             uuid NOT NULL DEFAULT current_org_id() CONSTRAINT shifts_org_id_fkey REFERENCES orgs (id),
    roster_id          uuid NOT NULL,
    unit_id            uuid NOT NULL,
    month              date NOT NULL,
    shift_date         date NOT NULL,
    shift_type_id      uuid NOT NULL,
    track_id           uuid NOT NULL,
    min_rank_id        uuid NOT NULL,
    holder_id          uuid,
    rostered_holder_id uuid,
    starts_at          timestamptz NOT NULL,
    ends_at            timestamptz NOT NULL,
    traded_at          timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT shifts_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT shifts_roster_fk FOREIGN KEY (org_id, roster_id, unit_id, month)
        REFERENCES rosters (org_id, id, unit_id, month),
    CONSTRAINT shifts_type_fk FOREIGN KEY (org_id, shift_type_id, track_id)
        REFERENCES shift_types (org_id, id, track_id),
    CONSTRAINT shifts_min_rank_fk FOREIGN KEY (org_id, track_id, min_rank_id)
        REFERENCES ranks (org_id, track_id, id),
    CONSTRAINT shifts_holder_fk FOREIGN KEY (org_id, holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT shifts_rostered_holder_fk FOREIGN KEY (org_id, rostered_holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT shifts_date_in_month CHECK (shift_date >= month AND shift_date < month + interval '1 month'),
    CONSTRAINT shifts_times_check CHECK (ends_at > starts_at AND ends_at <= starts_at + interval '1 day')
);

-- A roster's shifts; a person's shifts in time order, which the overlap
-- check reads; and what shifts_type_fk and shifts_rostered_holder_fk look
-- up.
CREATE INDEX shifts_roster ON shifts (org_id, roster_id, shift_date);
CREATE INDEX shifts_holder_time ON shifts (org_id, holder_id, starts_at);
CREATE INDEX shifts_type ON shifts (org_id, shift_type_id, track_id);
CREATE INDEX shifts_rostered_holder ON shifts (org_id, rostered_holder_id);

ALTER TABLE rosters ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rosters
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE shifts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON shifts
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 0fbbd63..25396ac 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -88,6 +88,7 @@ var refusals = []refusal{
 	{shifttype.ErrInvalidLength, &apiError{status: http.StatusUnprocessableEntity, code: "shift_length_invalid"}},
 	{shifttype.ErrInvalidColour, &apiError{status: http.StatusUnprocessableEntity, code: "colour_invalid"}},
 	{shifttype.ErrDuplicateCode, &apiError{status: http.StatusConflict, code: "shift_code_taken"}},
+	{shifttype.ErrTypeInUse, &apiError{status: http.StatusConflict, code: "shift_type_in_use"}},
 	{staffimport.ErrUnreadable, &apiError{status: http.StatusUnprocessableEntity, code: "import_unreadable"}},
 	{staffimport.ErrNoRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_empty"}},
 	{staffimport.ErrTooManyRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_too_large",
```

Create `src/server/internal/roster/check.go`:

```go
package roster

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Errors returned by Build and FirstOverlap.
var (
	// ErrInactiveHolder reports a holder who is switched off.
	ErrInactiveHolder = errors.New("the person is not active")
	// ErrNotMember reports a holder who is not a member of the roster's
	// unit (AC-13).
	ErrNotMember = errors.New("the person is not a member of the roster's unit")
	// ErrWrongTrack reports a shift type of another track than its
	// holder's (AC-15).
	ErrWrongTrack = errors.New("the shift type is not of the person's track")
	// ErrTypeNotAtUnit reports a shift type of a unit that is not the
	// roster's unit or one of its ancestors (AC-04).
	ErrTypeNotAtUnit = errors.New("the shift type does not apply at the roster's unit")
	// ErrOverlap reports a shift that shares a moment with another shift
	// of its holder (AC-13).
	ErrOverlap = errors.New("the shift overlaps another shift of the person")
)

// Place is where a shift goes: the roster's unit and month, the unit tree,
// and the organisation's time zone.
type Place struct {
	Tree   *org.Tree
	UnitID string
	Month  Month
	Loc    *time.Location
}

// Build returns the shift holder p works on date, written YYYY-MM-DD, of
// type t at place pl, with minimum rank minRankID, or p's own rank when
// minRankID is empty (AC-15). Its track is t's, and its times are worked out
// in pl's time zone (AC-57). It refuses a date outside pl's month
// (ErrInvalidDate), a holder who is switched off (ErrInactiveHolder) or is
// not a member of pl's unit (ErrNotMember), a type of another track
// (ErrWrongTrack), and a type of a unit that is not pl's unit or one of its
// ancestors (ErrTypeNotAtUnit). A minimum rank of another track is the
// database's to refuse, with ErrRankNotInTrack.
func Build(pl Place, date string, t shifttype.Type, p people.Person, minRankID string) (NewShift, error) {
	if _, err := pl.Month.Day(date); err != nil {
		return NewShift{}, err
	}
	if !p.Active {
		return NewShift{}, ErrInactiveHolder
	}
	if p.HomeUnitID != pl.UnitID && !slices.Contains(p.SecondaryUnitIDs, pl.UnitID) {
		return NewShift{}, ErrNotMember
	}
	if t.TrackID != p.TrackID {
		return NewShift{}, ErrWrongTrack
	}
	if t.UnitID != "" {
		inside, err := pl.Tree.Contains(t.UnitID, pl.UnitID)
		if err != nil && !errors.Is(err, org.ErrUnknownUnit) {
			return NewShift{}, fmt.Errorf("build shift: %w", err)
		}
		if !inside {
			return NewShift{}, ErrTypeNotAtUnit
		}
	}
	start, end, err := Times(pl.Loc, date, t)
	if err != nil {
		return NewShift{}, err
	}
	if minRankID == "" {
		minRankID = p.RankID
	}
	return NewShift{Date: date, TypeID: t.ID, TrackID: t.TrackID, MinRankID: minRankID, HolderID: p.ID,
		StartsAt: start, EndsAt: end}, nil
}

// FirstOverlap returns the first of busy, other than the shift skipID
// names when it is not empty, that holder s.HolderID holds and that shares
// a moment with s.
func FirstOverlap(busy []Shift, s NewShift, skipID string) (Shift, bool) {
	for _, b := range busy {
		if (skipID == "" || b.ID != skipID) && b.HolderID == s.HolderID && Overlap(b.StartsAt, b.EndsAt, s.StartsAt, s.EndsAt) {
			return b, true
		}
	}
	return Shift{}, false
}
```

Create `src/server/internal/roster/roster.go`:

```go
// Package roster stores each unit's monthly roster and its shifts (AC-13 to
// AC-16): a Draft a Roster Manager imports and edits, then publishes. A
// shift's times are instants worked out in the organisation's time zone
// (AC-57).
package roster

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	// The organisation's time zone is looked up by name wherever the server
	// runs, with or without the system's zone files.
	_ "time/tzdata"

	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Status is where a roster is in its life.
type Status string

// The statuses of a roster. A month with no roster yet is StatusNone in
// what the API answers; no row holds it.
const (
	StatusNone      Status = "none"
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
)

// Month is a calendar month.
type Month struct {
	Year  int
	Month time.Month
}

// The months a roster may be for, as rosters_month_check bounds them.
const (
	FirstYear = 2000
	LastYear  = 2099
)

// Errors returned by the package, besides db.ErrNotFound.
var (
	ErrInvalidMonth = errors.New("a month is YYYY-MM, from 2000-01 to 2099-12")
	ErrInvalidDate  = errors.New("a date is YYYY-MM-DD, in the roster's month")
	ErrInvalidZone  = errors.New("the organisation's time zone is unknown")
)

// ParseMonth reads a month written YYYY-MM, or returns ErrInvalidMonth.
func ParseMonth(s string) (Month, error) {
	if len(s) != 7 || s[4] != '-' {
		return Month{}, ErrInvalidMonth
	}
	y, err1 := strconv.Atoi(s[:4])
	m, err2 := strconv.Atoi(s[5:])
	if err1 != nil || err2 != nil || s[0] == '+' || s[5] == '+' || y < FirstYear || y > LastYear || m < 1 || m > 12 {
		return Month{}, ErrInvalidMonth
	}
	return Month{Year: y, Month: time.Month(m)}, nil
}

// String writes m as YYYY-MM.
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month)) }

// First returns the month's first day, written YYYY-MM-DD.
func (m Month) First() string { return m.Date(1) }

// Days returns how many days the month has.
func (m Month) Days() int {
	return time.Date(m.Year, m.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// Date returns day day of the month written YYYY-MM-DD; day must be from 1
// to m.Days().
func (m Month) Date(day int) string { return fmt.Sprintf("%04d-%02d-%02d", m.Year, int(m.Month), day) }

// Day returns the day of the month that date, written YYYY-MM-DD, is, or
// ErrInvalidDate if it is not a date of m.
func (m Month) Day(date string) (int, error) {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil || t.Year() != m.Year || t.Month() != m.Month {
		return 0, ErrInvalidDate
	}
	return t.Day(), nil
}

// Next returns the month after m.
func (m Month) Next() Month { return monthOf(time.Date(m.Year, m.Month+1, 1, 0, 0, 0, 0, time.UTC)) }

// Prev returns the month before m.
func (m Month) Prev() Month { return monthOf(time.Date(m.Year, m.Month-1, 1, 0, 0, 0, 0, time.UTC)) }

func monthOf(t time.Time) Month { return Month{Year: t.Year(), Month: t.Month()} }

// MonthAt returns the month that instant t falls in, in time zone loc.
func MonthAt(t time.Time, loc *time.Location) Month { return monthOf(t.In(loc)) }

// Location returns the time zone named zone, such as Asia/Bangkok, or an
// error wrapping ErrInvalidZone.
func Location(zone string) (*time.Location, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return nil, fmt.Errorf("%w: %q", ErrInvalidZone, zone)
	}
	return loc, nil
}

// Times returns when a shift of type t on date, written YYYY-MM-DD, starts
// and ends (AC-57): it starts at t's local start time on that date in time
// zone loc, and ends t's length later, which may be on the next day. On a
// day a clock change skips the start time, the shift starts when the clock
// shows it after the change.
func Times(loc *time.Location, date string, t shifttype.Type) (start, end time.Time, err error) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidDate
	}
	start = time.Date(d.Year(), d.Month(), d.Day(), t.Start/60, t.Start%60, 0, 0, loc)
	return start, start.Add(time.Duration(t.Length) * time.Minute), nil
}

// Overlap reports whether the times [aStart, aEnd) and [bStart, bEnd) share
// a moment: a shift that ends as another starts does not overlap it.
func Overlap(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}
```

Create `src/server/internal/roster/store.go`:

```go
package roster

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Roster is a unit's roster for one month.
type Roster struct {
	ID       string
	UnitID   string
	Month    Month
	Status   Status
	Revision int
	// PublishedAt is when the roster was published; zero for a Draft.
	PublishedAt time.Time
}

// Shift is one shift of a roster.
type Shift struct {
	ID       string
	RosterID string
	UnitID   string
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date      string
	TypeID    string
	TrackID   string
	MinRankID string
	// HolderID is who is responsible for the shift now; empty for a vacancy.
	HolderID string
	// RosteredHolderID is who the roster gave the shift to.
	RosteredHolderID string
	StartsAt, EndsAt time.Time
	// Traded reports that a trade or reassignment changed the holder.
	Traded bool
}

// NewShift is a shift to write: Add gives it to HolderID, as the roster
// does.
type NewShift struct {
	Date      string
	TypeID    string
	TrackID   string
	MinRankID string
	HolderID  string
	StartsAt  time.Time
	EndsAt    time.Time
}

// Errors returned by the store.
var (
	// ErrNoRoster reports a unit and month with no roster yet.
	ErrNoRoster = errors.New("the unit has no roster for this month")
	// ErrRankNotInTrack reports a minimum rank of another track than the
	// shift's.
	ErrRankNotInTrack = errors.New("the minimum rank is not of the shift's track")
)

const rosterColumns = "id::text, unit_id::text, month::text, status, revision, published_at"

func scanRoster(row pgx.Row) (Roster, error) {
	var r Roster
	var month string
	var published *time.Time
	if err := row.Scan(&r.ID, &r.UnitID, &month, &r.Status, &r.Revision, &published); err != nil {
		return Roster{}, err
	}
	if published != nil {
		r.PublishedAt = *published
	}
	var err error
	if r.Month, err = ParseMonth(month[:7]); err != nil {
		return Roster{}, fmt.Errorf("roster %s has month %q: %w", r.ID, month, err)
	}
	return r, nil
}

// Find returns unit unitID's roster for month m, or ErrNoRoster. A unit ID
// that is not a UUID returns an error wrapping db.ErrNotFound.
func Find(ctx context.Context, tx pgx.Tx, unitID string, m Month) (Roster, error) {
	if err := db.CheckID(unitID); err != nil {
		return Roster{}, fmt.Errorf("roster: unit: %w", err)
	}
	r, err := scanRoster(tx.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE unit_id = $1 AND month = $2::date",
		unitID, m.First()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Roster{}, ErrNoRoster
	}
	if err != nil {
		return Roster{}, fmt.Errorf("find roster: %w", err)
	}
	return r, nil
}

// Get returns roster id, or an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx, id string) (Roster, error) {
	if err := db.CheckID(id); err != nil {
		return Roster{}, fmt.Errorf("roster: %w", err)
	}
	r, err := scanRoster(tx.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Roster{}, fmt.Errorf("roster %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Roster{}, fmt.Errorf("get roster: %w", err)
	}
	return r, nil
}

// Ensure returns unit unitID's roster for month m, locked until tx ends,
// creating it as a Draft if there is none; created says whether it did. A
// unit that is not the organisation's returns an error wrapping
// db.ErrNotFound. It writes in a savepoint, so a refusal leaves tx usable.
func Ensure(ctx context.Context, tx pgx.Tx, unitID string, m Month) (r Roster, created bool, err error) {
	if err := db.CheckID(unitID); err != nil {
		return Roster{}, false, fmt.Errorf("ensure roster: unit: %w", err)
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, `
			INSERT INTO rosters (unit_id, month) VALUES ($1, $2::date)
			ON CONFLICT (org_id, unit_id, month) DO NOTHING`, unitID, m.First())
		if err != nil {
			return writeError(err)
		}
		created = tag.RowsAffected() == 1
		r, err = scanRoster(sp.QueryRow(ctx, "SELECT "+rosterColumns+" FROM rosters WHERE unit_id = $1 AND month = $2::date FOR UPDATE",
			unitID, m.First()))
		return err
	})
	if err != nil {
		return Roster{}, false, fmt.Errorf("ensure roster: %w", err)
	}
	return r, created, nil
}

// Touch counts a change to roster id, which the caller has made in tx, and
// returns the roster as it now is.
func Touch(ctx context.Context, tx pgx.Tx, id string) (Roster, error) {
	if err := db.CheckID(id); err != nil {
		return Roster{}, fmt.Errorf("touch roster: %w", err)
	}
	r, err := scanRoster(tx.QueryRow(ctx, "UPDATE rosters SET revision = revision + 1 WHERE id = $1 RETURNING "+rosterColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Roster{}, fmt.Errorf("roster %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Roster{}, fmt.Errorf("touch roster: %w", err)
	}
	return r, nil
}

const shiftColumns = `id::text, roster_id::text, unit_id::text, shift_date::text, shift_type_id::text, track_id::text,
	min_rank_id::text, coalesce(holder_id::text, ''), coalesce(rostered_holder_id::text, ''), starts_at, ends_at,
	traded_at IS NOT NULL`

func scanShift(row pgx.Row) (Shift, error) {
	var s Shift
	err := row.Scan(&s.ID, &s.RosterID, &s.UnitID, &s.Date, &s.TypeID, &s.TrackID, &s.MinRankID, &s.HolderID,
		&s.RosteredHolderID, &s.StartsAt, &s.EndsAt, &s.Traded)
	return s, err
}

func collectShifts(rows pgx.Rows, err error) ([]Shift, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shift, error) { return scanShift(row) })
}

// Shifts returns roster rosterID's shifts by date, then start, then ID.
func Shifts(ctx context.Context, tx pgx.Tx, rosterID string) ([]Shift, error) {
	if err := db.CheckID(rosterID); err != nil {
		return nil, fmt.Errorf("list shifts: roster: %w", err)
	}
	shifts, err := collectShifts(tx.Query(ctx, "SELECT "+shiftColumns+" FROM shifts WHERE roster_id = $1 ORDER BY shift_date, starts_at, id", rosterID))
	if err != nil {
		return nil, fmt.Errorf("list shifts: %w", err)
	}
	return shifts, nil
}

// GetShift returns shift id, or an error wrapping db.ErrNotFound.
func GetShift(ctx context.Context, tx pgx.Tx, id string) (Shift, error) {
	if err := db.CheckID(id); err != nil {
		return Shift{}, fmt.Errorf("shift: %w", err)
	}
	s, err := scanShift(tx.QueryRow(ctx, "SELECT "+shiftColumns+" FROM shifts WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Shift{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Shift{}, fmt.Errorf("get shift: %w", err)
	}
	return s, nil
}

// HeldBetween returns the shifts held by any of holderIDs that share a
// moment with [from, to), in every roster, by holder, then start: what a new
// shift of theirs must not overlap.
func HeldBetween(ctx context.Context, tx pgx.Tx, holderIDs []string, from, to time.Time) ([]Shift, error) {
	for _, id := range holderIDs {
		if err := db.CheckID(id); err != nil {
			return nil, fmt.Errorf("held shifts: holder: %w", err)
		}
	}
	shifts, err := collectShifts(tx.Query(ctx, "SELECT "+shiftColumns+` FROM shifts
		WHERE holder_id = ANY ($1::uuid[]) AND starts_at < $3 AND ends_at > $2
		ORDER BY holder_id, starts_at, id`, holderIDs, from, to))
	if err != nil {
		return nil, fmt.Errorf("held shifts: %w", err)
	}
	return shifts, nil
}

// Add writes shifts into roster r, each given to its holder, and returns
// them as stored, in their order. It writes in one savepoint, so a refusal
// writes none of them and leaves tx usable.
func Add(ctx context.Context, tx pgx.Tx, r Roster, shifts []NewShift) ([]Shift, error) {
	if len(shifts) == 0 {
		return nil, nil
	}
	n := len(shifts)
	dates, types, tracks, ranks, holders := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	starts, ends := make([]time.Time, n), make([]time.Time, n)
	for i, s := range shifts {
		for _, id := range []string{s.TypeID, s.TrackID, s.MinRankID, s.HolderID} {
			if err := db.CheckID(id); err != nil {
				return nil, fmt.Errorf("add shifts: %w", err)
			}
		}
		if _, err := r.Month.Day(s.Date); err != nil {
			return nil, fmt.Errorf("add shifts: %w", err)
		}
		dates[i], types[i], tracks[i], ranks[i], holders[i] = s.Date, s.TypeID, s.TrackID, s.MinRankID, s.HolderID
		starts[i], ends[i] = s.StartsAt, s.EndsAt
	}
	var out []Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = collectShifts(sp.Query(ctx, `
			INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
			                    holder_id, rostered_holder_id, starts_at, ends_at)
			SELECT $1, $2, $3::date, s.d, s.t, s.tr, s.r, s.h, s.h, s.st, s.en
			FROM unnest($4::date[], $5::uuid[], $6::uuid[], $7::uuid[], $8::uuid[], $9::timestamptz[], $10::timestamptz[])
			     WITH ORDINALITY AS s(d, t, tr, r, h, st, en, n)
			ORDER BY s.n
			RETURNING `+shiftColumns,
			r.ID, r.UnitID, r.Month.First(), dates, types, tracks, ranks, holders, starts, ends))
		return writeError(err)
	})
	if err != nil {
		return nil, fmt.Errorf("add shifts: %w", err)
	}
	return out, nil
}

// Change sets every field of shift id to s. A new holder is the one the
// roster gives the shift to, so the shift no longer counts as traded. It
// writes in a savepoint, so a refusal leaves tx usable.
func Change(ctx context.Context, tx pgx.Tx, id string, s NewShift) (Shift, error) {
	for _, ref := range []string{id, s.TypeID, s.TrackID, s.MinRankID, s.HolderID} {
		if err := db.CheckID(ref); err != nil {
			return Shift{}, fmt.Errorf("change shift: %w", err)
		}
	}
	var out Shift
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		var err error
		out, err = scanShift(sp.QueryRow(ctx, `
			UPDATE shifts SET shift_date = $2::date, shift_type_id = $3, track_id = $4, min_rank_id = $5,
			       rostered_holder_id = CASE WHEN holder_id IS DISTINCT FROM $6::uuid THEN $6::uuid ELSE rostered_holder_id END,
			       traded_at = CASE WHEN holder_id IS DISTINCT FROM $6::uuid THEN NULL ELSE traded_at END,
			       holder_id = $6, starts_at = $7, ends_at = $8
			WHERE id = $1 RETURNING `+shiftColumns,
			id, s.Date, s.TypeID, s.TrackID, s.MinRankID, s.HolderID, s.StartsAt, s.EndsAt))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
		}
		return writeError(err)
	})
	if err != nil {
		return Shift{}, fmt.Errorf("change shift: %w", err)
	}
	return out, nil
}

// Remove deletes the shifts ids name. One that is not the organisation's
// returns an error wrapping db.ErrNotFound, and nothing is deleted.
func Remove(ctx context.Context, tx pgx.Tx, ids []string) error {
	for _, id := range ids {
		if err := db.CheckID(id); err != nil {
			return fmt.Errorf("remove shifts: %w", err)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		tag, err := sp.Exec(ctx, "DELETE FROM shifts WHERE id = ANY ($1::uuid[])", ids)
		if err != nil {
			return fmt.Errorf("remove shifts: %w", writeError(err))
		}
		if int(tag.RowsAffected()) != len(ids) {
			return fmt.Errorf("remove shifts: %w", db.ErrNotFound)
		}
		return nil
	})
}

// writeError returns the package's error for a write the tables'
// constraints refused, nil for nil, and err itself otherwise, which callers
// log and never show. The checks callers make first, with Build, back most
// of these; they refuse a write only when the checks and the schema came to
// disagree.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "rosters_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rosters_month_check"):
		return ErrInvalidMonth
	case db.ConstraintViolated(err, "shifts_date_in_month"):
		return ErrInvalidDate
	case db.ConstraintViolated(err, "shifts_times_check"):
		return shifttype.ErrInvalidLength
	case db.ConstraintViolated(err, "shifts_type_fk"):
		return fmt.Errorf("shift type of the track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shifts_min_rank_fk"):
		return ErrRankNotInTrack
	case db.ConstraintViolated(err, "shifts_holder_fk"), db.ConstraintViolated(err, "shifts_rostered_holder_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "shifts_roster_fk"):
		return fmt.Errorf("roster: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rosters_org_id_fkey"), db.ConstraintViolated(err, "shifts_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Change `src/server/internal/shifttype/shifttype.go`:

```diff
diff --git a/src/server/internal/shifttype/shifttype.go b/src/server/internal/shifttype/shifttype.go
index 71ff814..dbd170f 100644
--- a/src/server/internal/shifttype/shifttype.go
+++ b/src/server/internal/shifttype/shifttype.go
@@ -65,6 +65,9 @@ var (
 	ErrInvalidLength = errors.New("a shift lasts from 1 minute to 24 hours")
 	ErrInvalidColour = errors.New("a colour is #rrggbb")
 	ErrDuplicateCode = errors.New("another shift type of the track and unit has this code")
+	// ErrTypeInUse reports moving a shift type that shifts use to another
+	// track: a shift's track is its type's (AC-15).
+	ErrTypeInUse = errors.New("a shift type that shifts use keeps its track")
 )
 
 var (
@@ -168,7 +171,8 @@ func Create(ctx context.Context, tx pgx.Tx, f Fields) (Type, error) {
 
 // Update sets every field of shift type id to f, with Create's checks and
 // refusals; a type that is not the organisation's returns an error wrapping
-// db.ErrNotFound.
+// db.ErrNotFound, and a new track for a type that shifts use one wrapping
+// ErrTypeInUse. Shifts keep the times they were written with.
 func Update(ctx context.Context, tx pgx.Tx, id string, f Fields) (Type, error) {
 	if err := db.CheckID(id); err != nil {
 		return Type{}, fmt.Errorf("update shift type: %w", err)
@@ -274,6 +278,8 @@ func writeError(err error) error {
 		return nil
 	case db.ConstraintViolated(err, "shift_types_code_unique"):
 		return ErrDuplicateCode
+	case db.ConstraintViolated(err, "shifts_type_fk"):
+		return ErrTypeInUse
 	case db.ConstraintViolated(err, "shift_types_code_check"), db.ConstraintViolated(err, "shift_types_code_length"):
 		return ErrInvalidCode
 	case db.ConstraintViolated(err, "shift_types_start_check"):
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 7a67edc..9cc08a0 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -199,6 +199,7 @@
     "shift_length_invalid": "A shift lasts 1 to 1440 minutes.",
     "colour_invalid": "Pick a colour.",
     "shift_code_taken": "This track already has a shift type with this code here.",
+    "shift_type_in_use": "Rosters use this shift type, so it keeps its track.",
     "name_required": "Please enter a name.",
     "name_invalid": "The name has a character that cannot be used.",
     "import_invalid": "The list has {{count}} problems, so nothing was imported.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 17e8941..783d3f2 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -199,6 +199,7 @@
     "shift_length_invalid": "เวรยาว 1 ถึง 1440 นาที",
     "colour_invalid": "โปรดเลือกสี",
     "shift_code_taken": "สายงานนี้มีประเภทเวรรหัสนี้ที่หน่วยนี้อยู่แล้ว",
+    "shift_type_in_use": "ตารางเวรใช้ประเภทเวรนี้แล้ว จึงเปลี่ยนสายงานไม่ได้",
     "name_required": "โปรดใส่ชื่อ",
     "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
     "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/roster/ ./internal/shifttype/ ./internal/db/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0015_rosters.sql \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/shifttypes_test.go \
  src/server/internal/httpapi/texts_test.go \
  src/server/internal/roster/check.go \
  src/server/internal/roster/roster.go \
  src/server/internal/roster/roster_test.go \
  src/server/internal/roster/store.go \
  src/server/internal/roster/store_test.go \
  src/server/internal/shifttype/shifttype.go \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: store rosters and shifts"
```

---

### Task 2: Read rosters and edit single shifts over the API (AC-13, AC-14, AC-15, AC-57 in part)

- **`GET /units/{id}/rosters/{month}`** (`member` access, checked in the
  handler): a member of the unit, or whoever holds `roster.view` or
  `roster.manage` there, reads the roster; anyone else gets 403, and a
  unit of another organisation 404. A Draft is shown only to whoever holds
  `roster.manage` at the unit; to anyone else it reads as `status: none`
  (AC-14). The body lists the unit's active members, then any other holder
  of its shifts, and the shifts with their times in the organisation's
  offset; `timeZone` names the zone (AC-57). `GET /org` gains `timeZone`.
- **Single shifts** (`roster.manage` at the unit): `POST
  /units/{id}/rosters/{month}/shifts` adds one, creating the roster as a
  Draft; `PUT /shifts/{id}` sets every field; `DELETE /shifts/{id}`
  removes one (AC-14). Each takes the org lock first (`lockTree`), so the
  overlap check (AC-13) and the write cannot interleave with another, and
  counts a revision. Refusals: 409 `holder_inactive`, `shift_overlap`;
  422 `not_member`, `shift_type_wrong_track`, `shift_type_not_here`,
  `date_invalid`, `month_invalid`, `rank_not_in_track`.
- **Audit:** `roster.created`, `shift.created`, `shift.updated` and
  `shift.deleted`, under the unit, with flat camelCase values; a change
  that changes nothing records nothing.
- **AC-17 seam:** `changeShift` and `removeShift` carry the comment where
  Plan 8 cancels an active listing and tells everyone involved.
- `people.Members` lists a unit's members, home and secondary.

**Files:**
- Create: `src/server/internal/httpapi/rosters.go`
- Modify: `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/server/internal/people/manage.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/server/cmd/vein-api/serve_api_test.go`, `src/server/internal/httpapi/admin_qa_helpers_test.go`, `src/server/internal/httpapi/roster_fixture_test.go`, `src/server/internal/httpapi/rosters_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/server/internal/people/manage_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Change `src/server/cmd/vein-api/serve_api_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/serve_api_test.go b/src/server/cmd/vein-api/serve_api_test.go
index 2d5957d..9e9115f 100644
--- a/src/server/cmd/vein-api/serve_api_test.go
+++ b/src/server/cmd/vein-api/serve_api_test.go
@@ -39,7 +39,7 @@ func TestServeAnswersTheAPIAtAnOrganisationsSubdomain(t *testing.T) {
 	}
 	req.Host = slug + ".vein.example"
 	a := do(client, req)
-	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`","defaultLanguage":"th"}` {
+	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`","defaultLanguage":"th","timeZone":"Asia/Bangkok"}` {
 		t.Errorf("GET /api/v1/org at %s = %d %q (error %v), want %s", req.Host, a.status, a.body, a.err, o.Name)
 	}
 	req.Host = slug + ".localhost"
```

Change `src/server/internal/httpapi/admin_qa_helpers_test.go`:

```diff
diff --git a/src/server/internal/httpapi/admin_qa_helpers_test.go b/src/server/internal/httpapi/admin_qa_helpers_test.go
index 85144e5..5bc529a 100644
--- a/src/server/internal/httpapi/admin_qa_helpers_test.go
+++ b/src/server/internal/httpapi/admin_qa_helpers_test.go
@@ -3,10 +3,14 @@ package httpapi_test
 import (
 	"context"
 	"fmt"
+	"testing"
+	"time"
 
 	"github.com/jackc/pgx/v5"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
+	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
@@ -33,3 +37,50 @@ func (o rbacOrg) member(personID, unitID string) {
 		return people.AddSecondary(context.Background(), tx, personID, unitID)
 	})
 }
+
+// shift commits a morning shift of person p on the first day of next month
+// in Ward 5A's roster and returns its ID.
+func (o rbacOrg) shift(p people.Person) string {
+	o.t.Helper()
+	ctx := context.Background()
+	var id string
+	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
+		st, err := shifttype.Get(ctx, tx, o.shiftType())
+		if err != nil {
+			return err
+		}
+		tree, err := org.LoadTree(ctx, tx)
+		if err != nil {
+			return err
+		}
+		loc, err := roster.Location(o.org.TimeZone)
+		if err != nil {
+			return err
+		}
+		m := roster.MonthAt(time.Now(), loc).Next()
+		s, err := roster.Build(roster.Place{Tree: tree, UnitID: o.ward.ID, Month: m, Loc: loc}, m.First(), st, p, "")
+		if err != nil {
+			return err
+		}
+		r, _, err := roster.Ensure(ctx, tx, o.ward.ID, m)
+		if err != nil {
+			return err
+		}
+		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
+		if err == nil {
+			id = added[0].ID
+		}
+		return err
+	})
+	return id
+}
+
+// nextMonth is the month after this one in Bangkok, YYYY-MM.
+func nextMonth(t *testing.T) string {
+	t.Helper()
+	loc, err := roster.Location("Asia/Bangkok")
+	if err != nil {
+		t.Fatal(err)
+	}
+	return roster.MonthAt(time.Now(), loc).Next().String()
+}
```

Create `src/server/internal/httpapi/roster_fixture_test.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rostered is a staffed organisation with what a roster needs: a morning
// (08:00, 8 hours) and a night (20:00, 12 hours) shift type of the Nursing
// track, Ann and Cat at home in Ward 5A, Dee at home in Surgery, a Roster
// Manager of Ward 5A, Rosa, signed in as manager, and month, the month after the
// fixture's clock in Bangkok.
type rostered struct {
	staffed
	morning, night shifttype.Type
	ann, cat, dee  people.Person
	manager        *client
	managerID      string
	month          roster.Month
}

func setUpRostered(t *testing.T, f orgFixture) rostered {
	t.Helper()
	r := rostered{staffed: setUpStaffed(t, f)}
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		if r.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 8 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.track.ID}); err != nil {
			return err
		}
		r.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 20 * 60, Length: 12 * 60,
			Colour: "#000080", TrackID: f.track.ID})
		return err
	})
	r.ann = f.addPerson(t, "N0001", "Ann", f.ward.ID)
	r.cat = f.addPerson(t, "N0002", "Cat", f.ward.ID)
	r.dee = f.addPerson(t, "N0003", "Dee", f.surgery.ID)
	m := f.addPerson(t, "R0001", "Rosa", f.ward.ID)
	f.assign(t, m.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
	r.manager, r.managerID = f.signedIn(t, m), m.ID
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	r.month = roster.MonthAt(f.clock.Now(), loc).Next()
	return r
}

// rosterPath is the path of unit unitID's roster for the fixture's month.
func (r rostered) rosterPath(unitID string) string {
	return "/api/v1/units/" + unitID + "/rosters/" + r.month.String()
}

// addShift adds p's shift of type st on day day of the month to Ward 5A's
// roster over the API, as the manager, and returns it.
func (r rostered) addShift(t *testing.T, p people.Person, st shifttype.Type, day int) shiftBody {
	t.Helper()
	return decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts",
		map[string]string{"date": r.month.Date(day), "shiftTypeId": st.ID, "holderId": p.ID}, http.StatusCreated))
}

// getRoster returns Ward 5A's roster for the month as c sees it.
func (r rostered) getRoster(t *testing.T, c *client) rosterBody {
	t.Helper()
	return decodeBody[rosterBody](t, c.mustDo(http.MethodGet, r.rosterPath(r.ward.ID), nil, http.StatusOK))
}
```

Create `src/server/internal/httpapi/rosters_test.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-14: a Roster Manager adds, changes and removes single shifts of a
// Draft; the first shift of a month makes its roster.
func TestAC14ARosterManagerEditsSingleShiftsOfADraft(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	if got := r.getRoster(t, r.manager); got.Status != "none" || got.ID != "" || got.Revision != 0 || !got.CanManage ||
		len(got.People) != 7 || len(got.Shifts) != 0 {
		t.Fatalf("roster before any shift = %+v; want none, with the ward's seven active members to roster", got)
	}
	night := r.addShift(t, r.ann, r.night, 1)
	draft := r.getRoster(t, r.manager)
	if draft.Status != "draft" || draft.ID == "" || draft.Revision != 2 || len(draft.Shifts) != 1 || draft.Shifts[0].ID != night.ID {
		t.Fatalf("roster after one shift = %+v", draft)
	}
	t.Run("AC-57/times are in the organisation's time zone", func(t *testing.T) {
		if got := night.StartsAt.Format(time.RFC3339); got != r.month.Date(1)+"T20:00:00+07:00" {
			t.Errorf("startsAt = %s", got)
		}
		if got := night.EndsAt.Format(time.RFC3339); got != r.month.Date(2)+"T08:00:00+07:00" {
			t.Errorf("endsAt = %s", got)
		}
		if draft.TimeZone != "Asia/Bangkok" {
			t.Errorf("timeZone = %q", draft.TimeZone)
		}
		org := decodeBody[orgBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK))
		if org.TimeZone != "Asia/Bangkok" {
			t.Errorf("org timeZone = %q", org.TimeZone)
		}
	})
	t.Run("AC-15/the minimum rank defaults to the holder's rank and can be set", func(t *testing.T) {
		if night.MinRankID != r.ann.RankID {
			t.Errorf("minRankId = %s, want Ann's rank %s", night.MinRankID, r.ann.RankID)
		}
		senior := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", map[string]string{
			"date": r.month.Date(3), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID, "minRankId": r.track.Ranks[1].ID,
		}, http.StatusCreated))
		if senior.MinRankID != r.track.Ranks[1].ID {
			t.Errorf("minRankId = %s, want the senior rank", senior.MinRankID)
		}
	})
	t.Run("AC-14/a shift changes its type, date and holder", func(t *testing.T) {
		changed := decodeBody[shiftBody](t, r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+night.ID, map[string]string{
			"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID,
		}, http.StatusOK))
		if changed.Date != r.month.Date(4) || changed.ShiftTypeID != r.morning.ID || changed.HolderID != r.cat.ID ||
			changed.MinRankID != r.cat.RankID || changed.StartsAt.Hour() != 8 {
			t.Errorf("changed = %+v", changed)
		}
		before := r.auditCount(t)
		r.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+night.ID, map[string]string{
			"date": r.month.Date(4), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID,
		}, http.StatusOK)
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d after a change that changed nothing", before, n)
		}
	})
	t.Run("AC-14/a shift is removed", func(t *testing.T) {
		r.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+night.ID, nil, http.StatusNoContent)
		expectError(t, r.manager.do(http.MethodDelete, "/api/v1/shifts/"+night.ID, nil), http.StatusNotFound, "not_found")
		if got := r.getRoster(t, r.manager); len(got.Shifts) != 1 || got.Revision != 5 {
			t.Errorf("roster = %+v; want one shift left at revision 5", got)
		}
	})
	t.Run("AC-50/each change is audited under the ward", func(t *testing.T) {
		created := r.events(t, "roster.created")
		if len(created) != 1 || created[0].TargetLabel != "Ward 5A "+r.month.String() || created[0].ScopeUnitID != r.ward.ID {
			t.Errorf("roster.created = %+v", created)
		}
		added, updated, deleted := r.events(t, "shift.created"), r.events(t, "shift.updated"), r.events(t, "shift.deleted")
		if len(added) != 2 || added[0].TargetLabel != "Ann "+r.month.Date(1)+" ด" || added[0].After["holderId"] != r.ann.ID {
			t.Errorf("shift.created = %+v", added)
		}
		if len(updated) != 1 || updated[0].Before["holderId"] != r.ann.ID || updated[0].After["holderId"] != r.cat.ID ||
			updated[0].After["date"] != r.month.Date(4) {
			t.Errorf("shift.updated = %+v", updated)
		}
		if len(deleted) != 1 || deleted[0].Before["shiftTypeId"] != r.morning.ID || deleted[0].After != nil {
			t.Errorf("shift.deleted = %+v", deleted)
		}
	})
}

// AC-13 and AC-15: a shift goes only to an active member of the unit, of a
// type of their track that applies there, on a day of the month, and never
// over another shift of theirs.
func TestAC13AShiftIsCheckedBeforeItIsSaved(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	ctx := context.Background()
	var medicine track.Track
	var early, elsewhere, theirs shifttype.Type
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		var err error
		if medicine, err = track.Create(ctx, tx, "Medicine", []string{"Intern"}); err != nil {
			return err
		}
		if theirs, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Ward round", Start: 8 * 60, Length: 4 * 60,
			Colour: "#00aa00", TrackID: medicine.ID}); err != nil {
			return err
		}
		if early, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช7", Label: "Early", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffee00", TrackID: r.track.ID}); err != nil {
			return err
		}
		other, err := org.AddUnit(ctx, tx, r.org.RootUnitID, "Medicine")
		if err != nil {
			return err
		}
		elsewhere, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "บ", Label: "Evening", Start: 16 * 60, Length: 8 * 60,
			Colour: "#ff8800", TrackID: r.track.ID, UnitID: other.ID})
		return err
	})
	gone := r.addPerson(t, "N0009", "Gone", r.ward.ID)
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, gone.ID, false)
		return err
	})
	r.addShift(t, r.ann, r.night, 1) // 20:00 on the 1st to 08:00 on the 2nd
	shifts := r.rosterPath(r.ward.ID) + "/shifts"
	before := r.auditCount(t)
	for _, c := range []struct {
		name   string
		body   map[string]string
		status int
		code   string
	}{
		{"AC-13/someone who is not a member of the unit", map[string]string{"holderId": r.dee.ID}, http.StatusUnprocessableEntity, "not_member"},
		{"AC-13/someone switched off", map[string]string{"holderId": gone.ID}, http.StatusConflict, "holder_inactive"},
		{"AC-15/a type of another track", map[string]string{"shiftTypeId": theirs.ID}, http.StatusUnprocessableEntity, "shift_type_wrong_track"},
		{"AC-13/a type of another unit", map[string]string{"shiftTypeId": elsewhere.ID}, http.StatusUnprocessableEntity, "shift_type_not_here"},
		{"AC-13/a day outside the month", map[string]string{"date": r.month.Next().First()}, http.StatusUnprocessableEntity, "date_invalid"},
		{"AC-13/an early shift that starts before the night ends", map[string]string{"date": r.month.Date(2), "shiftTypeId": early.ID,
			"holderId": r.ann.ID}, http.StatusConflict, "shift_overlap"},
		{"AC-15/a minimum rank of another track", map[string]string{"minRankId": medicine.Ranks[0].ID}, http.StatusUnprocessableEntity, "rank_not_in_track"},
		{"AC-58/a holder who does not exist", map[string]string{"holderId": "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"}, http.StatusNotFound, "not_found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]string{"date": r.month.Date(10), "shiftTypeId": r.morning.ID, "holderId": r.cat.ID}
			for k, v := range c.body {
				body[k] = v
			}
			expectError(t, r.manager.do(http.MethodPost, shifts, body), c.status, c.code)
		})
	}
	if n := r.auditCount(t); n != before {
		t.Errorf("audit events %d → %d after refused shifts", before, n)
	}
	t.Run("AC-13/a morning starting as the night ends does not overlap it", func(t *testing.T) {
		r.manager.mustDo(http.MethodPost, shifts, map[string]string{"date": r.month.Date(2), "shiftTypeId": r.morning.ID,
			"holderId": r.ann.ID}, http.StatusCreated)
	})
	t.Run("AC-13/a shift of another unit's roster counts as an overlap", func(t *testing.T) {
		r.assign(t, r.managerID, r.surgery.ID, rbac.RoleRef{Builtin: rbac.RosterManager})
		testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
			return people.AddSecondary(ctx, tx, r.ann.ID, r.surgery.ID)
		})
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/shifts", map[string]string{
			"date": r.month.Date(1), "shiftTypeId": r.night.ID, "holderId": r.ann.ID,
		}), http.StatusConflict, "shift_overlap")
	})
	t.Run("AC-13/a change that would overlap is refused too", func(t *testing.T) {
		cats := r.addShift(t, r.cat, r.morning, 5)
		r.addShift(t, r.cat, r.night, 6)
		expectError(t, r.manager.do(http.MethodPut, "/api/v1/shifts/"+cats.ID, map[string]string{
			"date": r.month.Date(7), "shiftTypeId": early.ID, "holderId": r.cat.ID,
		}), http.StatusConflict, "shift_overlap")
	})
}

// AC-14: the roster shows to the unit's members and to whoever holds
// roster.view there; a Draft only to whoever holds roster.manage.
func TestAC14ADraftIsShownOnlyToRosterManagers(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	for _, c := range []struct {
		name string
		who  *client
	}{{"AC-14/a member of the ward with no role", r.nobody}, {"AC-14/an Approver of Surgery", r.approver}} {
		t.Run(c.name+" sees a Draft as no roster", func(t *testing.T) {
			got := r.getRoster(t, c.who)
			if got.Status != "none" || got.ID != "" || got.CanManage || len(got.Shifts) != 0 || len(got.People) != 0 {
				t.Errorf("roster = %+v", got)
			}
		})
	}
	t.Run("AC-14/someone of another unit with no role is refused", func(t *testing.T) {
		expectError(t, r.signedIn(t, r.dee).do(http.MethodGet, r.rosterPath(r.ward.ID), nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-14/an Org Admin manages it", func(t *testing.T) {
		if got := r.getRoster(t, r.admin); got.Status != "draft" || !got.CanManage || len(got.Shifts) != 1 {
			t.Errorf("roster = %+v", got)
		}
	})
	t.Run("AC-06/a Roster Manager of the ward does not manage Surgery's", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/shifts", map[string]string{
			"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.dee.ID,
		}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-13/a month is YYYY-MM", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodGet, "/api/v1/units/"+r.ward.ID+"/rosters/2026-13", nil),
			http.StatusUnprocessableEntity, "month_invalid")
	})
}

// AC-58: another organisation's units, shifts and people read as missing.
func TestAC58AnotherOrganisationsRostersReadAsMissing(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	theirs := other.addShift(t, other.ann, other.morning, 2)
	expectError(t, r.admin.do(http.MethodGet, r.rosterPath(other.ward.ID), nil), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodPost, r.rosterPath(other.ward.ID)+"/shifts", map[string]string{
		"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID,
	}), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodPut, "/api/v1/shifts/"+theirs.ID, map[string]string{
		"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID,
	}), http.StatusNotFound, "not_found")
	expectError(t, r.admin.do(http.MethodDelete, "/api/v1/shifts/"+theirs.ID, nil), http.StatusNotFound, "not_found")
	for _, c := range []struct{ name, field, id string }{
		{"AC-58/another organisation's holder", "holderId", other.ann.ID},
		{"AC-58/another organisation's shift type", "shiftTypeId", other.morning.ID},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := map[string]string{"date": r.month.Date(1), "shiftTypeId": r.morning.ID, "holderId": r.ann.ID}
			body[c.field] = c.id
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/shifts", body), http.StatusNotFound, "not_found")
		})
	}
	if got := other.getRoster(t, other.manager); len(got.Shifts) != 1 || strings.Contains(got.Shifts[0].HolderID, r.ann.ID) {
		t.Errorf("their roster = %+v, want it untouched", got)
	}
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 18d434c..1242ae6 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -438,6 +438,14 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				if method == http.MethodPut {
 					full = strings.ReplaceAll(full, "{id}", a.shiftType())
 				}
+			case "POST /units/{id}/rosters/{month}/shifts":
+				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
+				body = `{"date":"` + nextMonth(t) + `-01","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
+			case "PUT /shifts/{id}":
+				full = strings.ReplaceAll(full, "{id}", a.shift(target))
+				body = `{"date":"` + nextMonth(t) + `-02","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
+			case "DELETE /shifts/{id}":
+				full = strings.ReplaceAll(full, "{id}", a.shift(target))
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

Change `src/server/internal/people/manage_test.go`:

```diff
diff --git a/src/server/internal/people/manage_test.go b/src/server/internal/people/manage_test.go
index 1dd9c69..62c8267 100644
--- a/src/server/internal/people/manage_test.go
+++ b/src/server/internal/people/manage_test.go
@@ -100,3 +100,45 @@ func TestAC58AnotherOrganisationsPersonCannotBeManaged(t *testing.T) {
 		t.Errorf("the other organisation's person = %+v, want them unchanged", got)
 	}
 }
+
+// AC-13: a unit's members are the people with a membership of it, home or
+// secondary, active or not; another organisation's unit has none.
+func TestAC13MembersAreTheUnitsHomeAndSecondaryMembers(t *testing.T) {
+	pool := testdb.New(t)
+	ctx := context.Background()
+	f, other := newFixture(t, pool), newFixture(t, pool)
+	var ann, ben people.Person
+	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
+		var err error
+		if ann, err = people.Create(ctx, tx, f.rn("N002", f.ward5A.ID)); err != nil {
+			return err
+		}
+		if ben, err = people.Create(ctx, tx, f.rn("N001", f.ward5B.ID)); err != nil {
+			return err
+		}
+		if _, err = people.Create(ctx, tx, f.rn("N003", f.ward5B.ID)); err != nil {
+			return err
+		}
+		if err := people.AddSecondary(ctx, tx, ben.ID, f.ward5A.ID); err != nil {
+			return err
+		}
+		_, err = people.SetActive(ctx, tx, ben.ID, false)
+		return err
+	})
+	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
+		members, err := people.Members(ctx, tx, f.ward5A.ID)
+		if err != nil {
+			return err
+		}
+		if len(members) != 2 || members[0].ID != ben.ID || members[0].Active || members[1].ID != ann.ID {
+			t.Errorf("Members of Ward 5A = %+v, want Ben (secondary, switched off), then Ann", members)
+		}
+		if theirs, err := people.Members(ctx, tx, other.ward5A.ID); err != nil || len(theirs) != 0 {
+			t.Errorf("Members of another organisation's ward = %+v, %v; want none", theirs, err)
+		}
+		if _, err := people.Members(ctx, tx, "not-a-uuid"); !errors.Is(err, db.ErrNotFound) {
+			t.Errorf("Members of a malformed ID = %v, want ErrNotFound", err)
+		}
+		return nil
+	})
+}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/people/ ./internal/httpapi/`

Expected: FAIL; the packages fail to compile: `people.Members`,
`rosterBody`, `shiftBody` and `rostered` do not exist yet.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 25396ac..07be8a8 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -13,6 +13,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
@@ -101,6 +102,15 @@ var refusals = []refusal{
 		params: map[string]any{"max": org.MaxTradeCutoffHours}}},
 	{org.ErrInvalidLanguage, &apiError{status: http.StatusUnprocessableEntity, code: "language_invalid"}},
 	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
+	{roster.ErrInvalidMonth, &apiError{status: http.StatusUnprocessableEntity, code: "month_invalid"}},
+	{roster.ErrInvalidDate, &apiError{status: http.StatusUnprocessableEntity, code: "date_invalid"}},
+	{roster.ErrInactiveHolder, &apiError{status: http.StatusConflict, code: "holder_inactive"}},
+	{roster.ErrNotMember, &apiError{status: http.StatusUnprocessableEntity, code: "not_member"}},
+	{roster.ErrWrongTrack, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_wrong_track"}},
+	{roster.ErrTypeNotAtUnit, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
+	{roster.ErrOverlap, &apiError{status: http.StatusConflict, code: "shift_overlap"}},
+	{roster.ErrRankNotInTrack, &apiError{status: http.StatusUnprocessableEntity, code: "rank_not_in_track"}},
+	{roster.ErrNoRoster, errNotFound},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index d9493ad..b1ab477 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -476,6 +476,80 @@
         }
       }
     },
+    "/units/{id}/rosters/{month}": {
+      "get": {
+        "operationId": "getRoster",
+        "x-vein-access": "member",
+        "summary": "A unit's roster for a month (AC-14), to a member of the unit or whoever holds roster.view or roster.manage there (403 otherwise). status is none until the month has a roster; a Draft is shown only to whoever holds roster.manage at the unit, and reads as none to anyone else. people lists the unit's active members, then any other holder of its shifts; times are in the organisation's time zone (AC-57).",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "month", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" } }
+        ],
+        "responses": {
+          "200": { "description": "The roster", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Roster" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/units/{id}/rosters/{month}/shifts": {
+      "post": {
+        "operationId": "addShift",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "Add a shift to a unit's roster for a month, creating the roster as a Draft if the month has none (AC-14); needs roster.manage at the unit. The holder must be an active member of the unit (409 holder_inactive, 422 not_member) and the type one of their track (422 shift_type_wrong_track) that applies at the unit (422 shift_type_not_here); the date is in the month (422 date_invalid). The shift's track is its type's and its minimum rank the holder's unless minRankId names one of the track's (AC-15). A shift that shares a moment with another of the holder's, in any roster, answers 409 shift_overlap (AC-13).",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "month", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" } }
+        ],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftChange" } } } },
+        "responses": {
+          "201": { "description": "The shift", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Shift" } } } },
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
+    "/shifts/{id}": {
+      "put": {
+        "operationId": "changeShift",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "Change every field of a shift (AC-14): its date in its roster's month, its type, its holder and its minimum rank, the holder's rank when left out (AC-15). Needs roster.manage at the shift's unit; checked as addShift checks a new one. A change that changes nothing records no audit event.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ShiftChange" } } } },
+        "responses": {
+          "200": { "description": "The shift", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Shift" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "delete": {
+        "operationId": "removeShift",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "Remove a shift (AC-14); needs roster.manage at its unit",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "204": { "description": "Removed" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -541,11 +615,12 @@
       },
       "Org": {
         "type": "object",
-        "required": ["name", "slug", "defaultLanguage"],
+        "required": ["name", "slug", "defaultLanguage", "timeZone"],
         "properties": {
           "name": { "type": "string" },
           "slug": { "type": "string" },
-          "defaultLanguage": { "$ref": "#/components/schemas/Language" }
+          "defaultLanguage": { "$ref": "#/components/schemas/Language" },
+          "timeZone": { "type": "string", "description": "Where times are shown and compared, such as Asia/Bangkok (AC-57)" }
         }
       },
       "Language": { "type": "string", "enum": ["th", "en"] },
@@ -825,6 +900,60 @@
         "additionalProperties": false,
         "properties": { "done": { "type": "boolean" } }
       },
+      "RosterStatus": { "type": "string", "enum": ["none", "draft", "published"] },
+      "Roster": {
+        "type": "object",
+        "required": ["unitId", "month", "status", "revision", "timeZone", "canManage", "people", "shifts"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid", "description": "Absent while the month has no roster" },
+          "unitId": { "type": "string", "format": "uuid" },
+          "month": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" },
+          "status": { "$ref": "#/components/schemas/RosterStatus" },
+          "revision": { "type": "integer", "minimum": 0, "description": "Counts the roster's changes; 0 while it has none" },
+          "publishedAt": { "type": "string", "format": "date-time" },
+          "timeZone": { "type": "string", "description": "The organisation's time zone, such as Asia/Bangkok (AC-57)" },
+          "canManage": { "type": "boolean", "description": "Whether the caller holds roster.manage at the unit" },
+          "people": { "type": "array", "items": { "$ref": "#/components/schemas/RosterPerson" } },
+          "shifts": { "type": "array", "items": { "$ref": "#/components/schemas/Shift" } }
+        }
+      },
+      "RosterPerson": {
+        "type": "object",
+        "required": ["id", "staffId", "name", "trackId", "rankId", "member"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "staffId": { "type": "string" },
+          "name": { "type": "string" },
+          "trackId": { "type": "string", "format": "uuid" },
+          "rankId": { "type": "string", "format": "uuid" },
+          "member": { "type": "boolean", "description": "False for a holder who is not a member of the unit" }
+        }
+      },
+      "Shift": {
+        "type": "object",
+        "required": ["id", "date", "shiftTypeId", "minRankId", "startsAt", "endsAt", "traded"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "date": { "type": "string", "format": "date", "description": "The local date the shift starts on" },
+          "shiftTypeId": { "type": "string", "format": "uuid" },
+          "holderId": { "type": "string", "format": "uuid", "description": "Absent for a vacancy" },
+          "minRankId": { "type": "string", "format": "uuid" },
+          "startsAt": { "type": "string", "format": "date-time", "description": "With the organisation's offset" },
+          "endsAt": { "type": "string", "format": "date-time" },
+          "traded": { "type": "boolean", "description": "A trade or reassignment changed the holder" }
+        }
+      },
+      "ShiftChange": {
+        "type": "object",
+        "required": ["date", "shiftTypeId", "holderId"],
+        "additionalProperties": false,
+        "properties": {
+          "date": { "type": "string", "format": "date" },
+          "shiftTypeId": { "type": "string", "format": "uuid" },
+          "holderId": { "type": "string", "format": "uuid" },
+          "minRankId": { "type": "string", "format": "uuid", "description": "Left out: the holder's rank (AC-15)" }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

Create `src/server/internal/httpapi/rosters.go`:

```go
package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// rosterBody is a unit's roster for a month as a screen shows it: its
// status, none until a roster exists, the people its grid lists and its
// shifts. Times are in the organisation's time zone (AC-57).
type rosterBody struct {
	ID          string             `json:"id,omitempty"`
	UnitID      string             `json:"unitId"`
	Month       string             `json:"month"`
	Status      roster.Status      `json:"status"`
	Revision    int                `json:"revision"`
	PublishedAt *time.Time         `json:"publishedAt,omitempty"`
	TimeZone    string             `json:"timeZone"`
	CanManage   bool               `json:"canManage"`
	People      []rosterPersonBody `json:"people"`
	Shifts      []shiftBody        `json:"shifts"`
}

// rosterPersonBody is a person on a roster's grid: a member of its unit, or
// a holder of one of its shifts who is not.
type rosterPersonBody struct {
	ID      string `json:"id"`
	StaffID string `json:"staffId"`
	Name    string `json:"name"`
	TrackID string `json:"trackId"`
	RankID  string `json:"rankId"`
	Member  bool   `json:"member"`
}

// shiftBody is a shift as the API shows it. holderId is absent for a
// vacancy.
type shiftBody struct {
	ID          string    `json:"id"`
	Date        string    `json:"date"`
	ShiftTypeID string    `json:"shiftTypeId"`
	HolderID    string    `json:"holderId,omitempty"`
	MinRankID   string    `json:"minRankId"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Traded      bool      `json:"traded"`
}

func shiftOf(s roster.Shift, loc *time.Location) shiftBody {
	return shiftBody{ID: s.ID, Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID, MinRankID: s.MinRankID,
		StartsAt: s.StartsAt.In(loc), EndsAt: s.EndsAt.In(loc), Traded: s.Traded}
}

// shiftChangeBody is a shift to add, or every field of one to change.
// minRankId may be left out: it is then the holder's rank (AC-15).
type shiftChangeBody struct {
	Date        string `json:"date"`
	ShiftTypeID string `json:"shiftTypeId"`
	HolderID    string `json:"holderId"`
	MinRankID   string `json:"minRankId,omitempty"`
}

// getRoster answers a unit's roster for a month to a member of the unit,
// or to whoever holds roster.view or roster.manage there (AC-14). A Draft is
// shown only to whoever holds roster.manage at the unit; to anyone else, a
// month whose roster is a Draft reads as one with none.
func getRoster(c *call) (int, any, error) {
	unitID := strings.ToLower(c.r.PathValue("id"))
	manage, err := c.rosterAccess(unitID)
	if err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return 0, nil, err
	}
	b := rosterBody{UnitID: unitID, Month: m.String(), Status: roster.StatusNone, TimeZone: o.TimeZone, CanManage: manage,
		People: []rosterPersonBody{}, Shifts: []shiftBody{}}
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	switch {
	case errors.Is(err, roster.ErrNoRoster):
	case err != nil:
		return 0, nil, err
	case r.Status == roster.StatusDraft && !manage:
	default:
		b.ID, b.Status, b.Revision = r.ID, r.Status, r.Revision
		if r.Status == roster.StatusPublished {
			at := r.PublishedAt.UTC()
			b.PublishedAt = &at
		}
	}
	if b.Status == roster.StatusNone && !manage {
		return http.StatusOK, b, nil
	}
	var shifts []roster.Shift
	if b.ID != "" {
		if shifts, err = roster.Shifts(c.ctx, c.tx, b.ID); err != nil {
			return 0, nil, err
		}
	}
	if b.People, err = c.rosterPeople(unitID, shifts); err != nil {
		return 0, nil, err
	}
	for _, s := range shifts {
		b.Shifts = append(b.Shifts, shiftOf(s, loc))
	}
	return http.StatusOK, b, nil
}

// rosterAccess returns nil, with whether the caller may manage the roster,
// if the caller may see unit unitID's roster: as a member of the unit, or
// with roster.view or roster.manage there. A unit that is not the
// organisation's reads as missing; one the caller may not see is
// errForbidden.
func (c *call) rosterAccess(unitID string) (manage bool, err error) {
	tree, err := c.loadTree()
	if err != nil {
		return false, err
	}
	if _, ok := tree.Unit(unitID); !ok {
		return false, errNotFound
	}
	grants, err := rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return false, err
	}
	if manage, err = grants.Allows(tree, rbac.ManageRoster, unitID); err != nil || manage {
		return manage, err
	}
	if view, err := grants.Allows(tree, rbac.ViewRoster, unitID); err != nil || view {
		return false, err
	}
	me, err := people.Get(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return false, err
	}
	if me.HomeUnitID != unitID && !slices.Contains(me.SecondaryUnitIDs, unitID) {
		return false, errForbidden
	}
	return false, nil
}

// rosterPeople returns the active members of unit unitID, then the
// holders of shifts who are not among them, each by staff ID.
func (c *call) rosterPeople(unitID string, shifts []roster.Shift) ([]rosterPersonBody, error) {
	members, err := people.Members(c.ctx, c.tx, unitID)
	if err != nil {
		return nil, err
	}
	out := []rosterPersonBody{}
	listed := map[string]bool{}
	for _, p := range members {
		if p.Active {
			out = append(out, rosterPersonOf(p, true))
			listed[p.ID] = true
		}
	}
	var others []rosterPersonBody
	for _, s := range shifts {
		if s.HolderID == "" || listed[s.HolderID] {
			continue
		}
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return nil, err
		}
		member := p.HomeUnitID == unitID || slices.Contains(p.SecondaryUnitIDs, unitID)
		others = append(others, rosterPersonOf(p, member))
		listed[p.ID] = true
	}
	slices.SortFunc(others, func(a, b rosterPersonBody) int { return strings.Compare(a.StaffID, b.StaffID) })
	return append(out, others...), nil
}

func rosterPersonOf(p people.Person, member bool) rosterPersonBody {
	return rosterPersonBody{ID: p.ID, StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID, Member: member}
}

// place returns where unit unitID's shifts of month m go, with the
// organisation's time zone.
func (c *call) place(unitID string, m roster.Month) (roster.Place, error) {
	tree, err := c.loadTree()
	if err != nil {
		return roster.Place{}, err
	}
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return roster.Place{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return roster.Place{}, err
	}
	return roster.Place{Tree: tree, UnitID: unitID, Month: m, Loc: loc}, nil
}

// buildShift checks in, a shift for place pl, and returns it.
func (c *call) buildShift(pl roster.Place, in *shiftChangeBody) (roster.NewShift, people.Person, shifttype.Type, error) {
	p, err := people.Get(c.ctx, c.tx, in.HolderID)
	if err != nil {
		return roster.NewShift{}, people.Person{}, shifttype.Type{}, err
	}
	st, err := shifttype.Get(c.ctx, c.tx, in.ShiftTypeID)
	if err != nil {
		return roster.NewShift{}, people.Person{}, shifttype.Type{}, err
	}
	s, err := roster.Build(pl, in.Date, st, p, strings.ToLower(in.MinRankID))
	return s, p, st, err
}

// checkOverlap refuses, with roster.ErrOverlap, a shift that shares a moment
// with another of its holder's shifts in any roster, but the shift skipID
// names (AC-13).
func (c *call) checkOverlap(s roster.NewShift, skipID string) error {
	busy, err := roster.HeldBetween(c.ctx, c.tx, []string{s.HolderID}, s.StartsAt, s.EndsAt)
	if err != nil {
		return err
	}
	if _, ok := roster.FirstOverlap(busy, s, skipID); ok {
		return roster.ErrOverlap
	}
	return nil
}

// addShift adds one shift to a unit's roster for a month, creating the
// roster as a Draft if the month has none (AC-14). It needs roster.manage at
// the unit. The holder must be an active member of the unit, the type one
// of their track that applies there, and the shift must not overlap another
// of theirs (AC-13, AC-15).
func addShift(c *call) (int, any, error) {
	in := c.body.(*shiftChangeBody)
	unitID := strings.ToLower(c.r.PathValue("id"))
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(unitID, m)
	if err != nil {
		return 0, nil, err
	}
	s, p, st, err := c.buildShift(pl, in)
	if err != nil {
		return 0, nil, err
	}
	if err := c.checkOverlap(s, ""); err != nil {
		return 0, nil, err
	}
	r, created, err := roster.Ensure(c.ctx, c.tx, unitID, m)
	if err != nil {
		return 0, nil, err
	}
	added, err := roster.Add(c.ctx, c.tx, r, []roster.NewShift{s})
	if err != nil {
		return 0, nil, err
	}
	if r, err = roster.Touch(c.ctx, c.tx, r.ID); err != nil {
		return 0, nil, err
	}
	if created {
		if err := c.recordRoster("roster.created", r, nil, map[string]string{"status": string(r.Status)}); err != nil {
			return 0, nil, err
		}
	}
	if err := c.recordShift("shift.created", added[0], p.Name, st.Code, nil, shiftValues(added[0])); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, shiftOf(added[0], pl.Loc), nil
}

// changeShift sets every field of a shift (AC-14): its date in the roster's
// month, its type, its holder and its minimum rank, the holder's rank when
// left out (AC-15). It needs roster.manage at the shift's unit, and checks
// the shift as addShift does. A change that changes nothing is not audited.
func changeShift(c *call) (int, any, error) {
	in := c.body.(*shiftChangeBody)
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	before, err := roster.GetShift(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(before.UnitID); err != nil {
		return 0, nil, err
	}
	r, err := roster.Get(c.ctx, c.tx, before.RosterID)
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(r.UnitID, r.Month)
	if err != nil {
		return 0, nil, err
	}
	s, p, st, err := c.buildShift(pl, in)
	if err != nil {
		return 0, nil, err
	}
	if s.Date == before.Date && s.TypeID == before.TypeID && s.HolderID == before.HolderID &&
		s.MinRankID == before.MinRankID && s.StartsAt.Equal(before.StartsAt) && s.EndsAt.Equal(before.EndsAt) {
		return http.StatusOK, shiftOf(before, pl.Loc), nil
	}
	if err := c.checkOverlap(s, before.ID); err != nil {
		return 0, nil, err
	}
	// Plan 8: a change to a shift with an active listing cancels the
	// listing and tells everyone involved (AC-17).
	after, err := roster.Change(c.ctx, c.tx, before.ID, s)
	if err != nil {
		return 0, nil, err
	}
	if _, err := roster.Touch(c.ctx, c.tx, r.ID); err != nil {
		return 0, nil, err
	}
	if err := c.recordShift("shift.updated", after, p.Name, st.Code, shiftValues(before), shiftValues(after)); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, shiftOf(after, pl.Loc), nil
}

// removeShift deletes a shift (AC-14). It needs roster.manage at the
// shift's unit.
func removeShift(c *call) (int, any, error) {
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	s, err := roster.GetShift(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(s.UnitID); err != nil {
		return 0, nil, err
	}
	label, code, err := c.shiftLabel(s)
	if err != nil {
		return 0, nil, err
	}
	// Plan 8: removing a shift with an active listing cancels the listing
	// and tells everyone involved (AC-17).
	if err := roster.Remove(c.ctx, c.tx, []string{s.ID}); err != nil {
		return 0, nil, err
	}
	if _, err := roster.Touch(c.ctx, c.tx, s.RosterID); err != nil {
		return 0, nil, err
	}
	if err := c.recordShift("shift.deleted", s, label, code, shiftValues(s), nil); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// shiftLabel returns the name of shift s's holder, empty for a vacancy, and
// its type's code, which label its audit events.
func (c *call) shiftLabel(s roster.Shift) (holder, code string, err error) {
	if s.HolderID != "" {
		p, err := people.Get(c.ctx, c.tx, s.HolderID)
		if err != nil {
			return "", "", err
		}
		holder = p.Name
	}
	st, err := shifttype.Get(c.ctx, c.tx, s.TypeID)
	if err != nil {
		return "", "", err
	}
	return holder, st.Code, nil
}

// shiftValues are a shift's fields as an audit event's flat values.
func shiftValues(s roster.Shift) map[string]string {
	return map[string]string{"date": s.Date, "shiftTypeId": s.TypeID, "holderId": s.HolderID, "minRankId": s.MinRankID}
}

// recordShift records a change to shift s, labelled with its holder's name,
// date and type code, under its unit.
func (c *call) recordShift(action string, s roster.Shift, holder, code string, before, after map[string]string) error {
	label := strings.TrimSpace(holder + " " + s.Date + " " + code)
	return c.record(audit.Event{Action: action, TargetType: "shift", TargetID: s.ID, TargetLabel: label,
		ScopeUnitID: s.UnitID, Before: before, After: after})
}

// recordRoster records a change to roster r, labelled with its unit's name
// and month, under its unit.
func (c *call) recordRoster(action string, r roster.Roster, before, after map[string]string) error {
	tree, err := c.loadTree()
	if err != nil {
		return err
	}
	u, _ := tree.Unit(r.UnitID)
	return c.record(audit.Event{Action: action, TargetType: "roster", TargetID: r.ID,
		TargetLabel: strings.TrimSpace(u.Name + " " + r.Month.String()), ScopeUnitID: r.UnitID, Before: before, After: after})
}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 5b2232c..8e64b7a 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -46,6 +46,12 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/shift-types", access: member, handle: listShiftTypes},
 	{method: http.MethodPost, path: "/api/v1/shift-types", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: createShiftType},
 	{method: http.MethodPut, path: "/api/v1/shift-types/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: updateShiftType},
+	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}", access: member, handle: getRoster},
+	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/shifts", access: permitted, perm: rbac.ManageRoster,
+		body: bodyOf[shiftChangeBody], handle: addShift},
+	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
+		handle: changeShift},
+	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
@@ -55,11 +61,13 @@ var routes = []route{
 func bodyOf[T any]() any { return new(T) }
 
 // orgBody is the public face of the organisation the host names, with the
-// language the app starts in (AC-08).
+// language the app starts in (AC-08) and the time zone its times are shown
+// in (AC-57).
 type orgBody struct {
 	Name            string `json:"name"`
 	Slug            string `json:"slug"`
 	DefaultLanguage string `json:"defaultLanguage"`
+	TimeZone        string `json:"timeZone"`
 }
 
 func getOrg(c *call) (int, any, error) {
@@ -71,7 +79,7 @@ func getOrg(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug, DefaultLanguage: s.DefaultLanguage}, nil
+	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug, DefaultLanguage: s.DefaultLanguage, TimeZone: o.TimeZone}, nil
 }
 
 // sessionBody is the signed-in person, as the app needs them.
```

Change `src/server/internal/people/manage.go`:

```diff
diff --git a/src/server/internal/people/manage.go b/src/server/internal/people/manage.go
index 399065a..16c1c94 100644
--- a/src/server/internal/people/manage.go
+++ b/src/server/internal/people/manage.go
@@ -18,6 +18,32 @@ var ErrHomeMembership = errors.New("a person's home unit cannot be removed")
 // ID, each as Get returns them. A transaction that no organisation scopes
 // sees no one.
 func List(ctx context.Context, tx pgx.Tx) ([]Person, error) {
+	list, err := listWhere(ctx, tx, "true")
+	if err != nil {
+		return nil, fmt.Errorf("list people: %w", err)
+	}
+	return list, nil
+}
+
+// Members returns the people with a membership of unit unitID, home or
+// secondary, active or not, by staff ID, each as Get returns them. A unit
+// that is not the organisation's has none; an ID that is not a UUID returns
+// an error wrapping db.ErrNotFound.
+func Members(ctx context.Context, tx pgx.Tx, unitID string) ([]Person, error) {
+	if err := db.CheckID(unitID); err != nil {
+		return nil, fmt.Errorf("list members: unit: %w", err)
+	}
+	list, err := listWhere(ctx, tx, `EXISTS (SELECT 1 FROM memberships x
+		WHERE x.org_id = p.org_id AND x.person_id = p.id AND x.unit_id = $1::uuid)`, unitID)
+	if err != nil {
+		return nil, fmt.Errorf("list members: %w", err)
+	}
+	return list, nil
+}
+
+// listWhere returns the people for whom cond, a fixed SQL condition on p
+// with args as its parameters, holds, by staff ID.
+func listWhere(ctx context.Context, tx pgx.Tx, cond string, args ...any) ([]Person, error) {
 	rows, err := tx.Query(ctx, `
 		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
 		       coalesce(h.unit_id::text, ''),
@@ -26,12 +52,13 @@ func List(ctx context.Context, tx pgx.Tx) ([]Person, error) {
 		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
 		LEFT JOIN memberships h ON h.org_id = p.org_id AND h.person_id = p.id AND h.is_home
 		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home
+		WHERE `+cond+`
 		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, h.unit_id
-		ORDER BY p.staff_id, p.id`)
+		ORDER BY p.staff_id, p.id`, args...)
 	if err != nil {
-		return nil, fmt.Errorf("list people: %w", err)
+		return nil, err
 	}
-	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
+	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
 		var p Person
 		err := row.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.HomeUnitID, &p.SecondaryUnitIDs)
 		if len(p.SecondaryUnitIDs) == 0 {
@@ -39,10 +66,6 @@ func List(ctx context.Context, tx pgx.Tx) ([]Person, error) {
 		}
 		return p, err
 	})
-	if err != nil {
-		return nil, fmt.Errorf("list people: %w", err)
-	}
-	return list, nil
 }
 
 // RemoveSecondary ends person personID's secondary membership of unit
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 9cc08a0..e6d83f6 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -200,6 +200,13 @@
     "colour_invalid": "Pick a colour.",
     "shift_code_taken": "This track already has a shift type with this code here.",
     "shift_type_in_use": "Rosters use this shift type, so it keeps its track.",
+    "month_invalid": "A month is written YYYY-MM, from 2000 to 2099.",
+    "date_invalid": "This date is not in the roster’s month.",
+    "holder_inactive": "This person is switched off, so they cannot hold a shift.",
+    "not_member": "This person is not a member of the unit. Give them the unit as a secondary unit first.",
+    "shift_type_wrong_track": "This shift type is not of the person’s track.",
+    "shift_type_not_here": "This shift type does not apply at this unit.",
+    "shift_overlap": "This shift overlaps another shift of the same person.",
     "name_required": "Please enter a name.",
     "name_invalid": "The name has a character that cannot be used.",
     "import_invalid": "The list has {{count}} problems, so nothing was imported.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 783d3f2..0d29de9 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -200,6 +200,13 @@
     "colour_invalid": "โปรดเลือกสี",
     "shift_code_taken": "สายงานนี้มีประเภทเวรรหัสนี้ที่หน่วยนี้อยู่แล้ว",
     "shift_type_in_use": "ตารางเวรใช้ประเภทเวรนี้แล้ว จึงเปลี่ยนสายงานไม่ได้",
+    "month_invalid": "เดือนต้องเขียนเป็น ปปปป-ดด ระหว่าง ค.ศ. 2000 ถึง 2099",
+    "date_invalid": "วันที่นี้ไม่อยู่ในเดือนของตารางเวร",
+    "holder_inactive": "บุคคลนี้ถูกปิดการใช้งาน จึงรับเวรไม่ได้",
+    "not_member": "บุคคลนี้ไม่ได้เป็นสมาชิกของหน่วยงานนี้ โปรดเพิ่มหน่วยงานนี้เป็นหน่วยงานรองให้ก่อน",
+    "shift_type_wrong_track": "ประเภทเวรนี้ไม่ใช่ของสายงานของบุคคลนี้",
+    "shift_type_not_here": "ประเภทเวรนี้ใช้ที่หน่วยงานนี้ไม่ได้",
+    "shift_overlap": "เวรนี้ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
     "name_required": "โปรดใส่ชื่อ",
     "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
     "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/people/ ./internal/httpapi/ ./cmd/vein-api/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/cmd/vein-api/serve_api_test.go \
  src/server/internal/httpapi/admin_qa_helpers_test.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/roster_fixture_test.go \
  src/server/internal/httpapi/rosters.go \
  src/server/internal/httpapi/rosters_test.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/people/manage.go \
  src/server/internal/people/manage_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: read rosters and edit single shifts over the API"
```

---

### Task 3: Read roster workbooks (AC-13 in part)

The pure half of the roster import: read an `.xlsx` roster and match it,
with no database.

- **`internal/sheet`** is the hardened reader Plan 3 wrote for staff lists,
  moved out of `staffimport` so both imports share it: the first sheet
  only, its columns cut to those asked for before excelize parses it,
  bounded rows, lines, unzip size and shared strings, and errors that never
  hold cell text. `staffimport.Read` keeps its behaviour and its errors
  (now aliases), and its tests pass unchanged.
- **Layout (`rosterimport`):** row 1 numbers the month's days from C1 to
  the last day, with nothing after; each later row is one person: staff ID
  in A, a name in B that is not read, and each day's codes. `Read` needs no
  month, so the API reads the file before its transaction; `File.For(m)`
  checks the header against the month (`*HeaderError` names the column).
- **`Resolve`** matches staff IDs as `people.StaffIDKey` compares them, and
  each code with `shifttype.Match` for the person's track at the unit. A
  cell is first taken whole, so a code such as `ช/บ` works; otherwise it is
  split on spaces, commas and `/`, at most three codes a day. It returns
  the shifts the file asks for and every problem, by line, column and
  code: `staff_id_missing`, `staff_id_invalid`, `staff_id_repeated`,
  `staff_id_unknown`, `holder_inactive`, `not_member`,
  `cell_outside_template` (whole row); `day_outside_month`,
  `too_many_codes`, `code_unknown` (that day). Overlaps are Task 5's.

**Files:**
- Create: `src/server/internal/rosterimport/rosterimport.go`, `src/server/internal/sheet/sheet.go`
- Modify: `src/server/internal/staffimport/staffimport.go`
- Test: `src/server/internal/rosterimport/rosterimport_test.go`, `src/server/internal/sheet/sheet_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rosterimport/rosterimport_test.go`:

```go
package rosterimport_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// november is a month of 30 days.
var november = roster.Month{Year: 2026, Month: time.November}

// header numbers the days of a month of days days, from C1.
func header(days int) []any {
	h := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		h = append(h, d)
	}
	return h
}

// person returns a row for staffID with the codes of days, keyed by day.
func person(staffID any, days map[int]string) []any {
	row := make([]any, 2+31)
	row[0], row[1] = staffID, "someone"
	for d, codes := range days {
		row[1+d] = codes
	}
	return row
}

// book returns an .xlsx file whose first sheet holds rows.
func book(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// read reads file as November's roster.
func read(t *testing.T, file []byte) ([]rosterimport.Row, error) {
	t.Helper()
	f, err := rosterimport.Read(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	return f.For(november)
}

// AC-13: the template's rows are staff IDs and its columns the days of the
// month, numbered in its first row.
func TestAC13ReadTakesOnePersonPerRowAndOneDayPerColumn(t *testing.T) {
	rows, err := read(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 30: "ด"}),
		[]any{},
		person(1002, map[int]string{2: "ช/บ"}),
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Line != 2 || rows[0].StaffID != "N001" || rows[0].Days[0] != "ช" || rows[0].Days[29] != "ด" ||
		rows[1].Line != 4 || rows[1].StaffID != "1002" || rows[1].Days[1] != "ช/บ" {
		t.Errorf("rows = %+v", rows)
	}
	for _, c := range []struct {
		name   string
		header []any
		want   rosterimport.HeaderError
	}{
		{"AC-13/days that start in column B", append([]any{"Staff ID"}, header(30)[2:]...), rosterimport.HeaderError{Column: "C", Want: 1}},
		{"AC-13/a day left out", append(header(4), 6), rosterimport.HeaderError{Column: "G", Want: 5}},
		{"AC-13/a 31-day month's template for November", header(31), rosterimport.HeaderError{Column: "AG"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, book(t, c.header, person("N001", nil)))
			var he *rosterimport.HeaderError
			if !errors.As(err, &he) || *he != c.want || !errors.Is(err, rosterimport.ErrHeader) {
				t.Errorf("Read = %v, want %+v", err, c.want)
			}
		})
	}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"AC-13/a CSV file", []byte("Staff ID,Name,1\nN001,Ann,ช\n"), sheet.ErrUnreadable},
		{"AC-13/only a header", book(t, header(30)), sheet.ErrNoRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := rosterimport.Read(bytes.NewReader(c.file)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
}

// fixture is Hospital → Ward 5A, Ward 5B; Ann and Ben of Nursing at home in
// 5A, Cat at home in 5B and a secondary member of 5A, Dee at home in 5B, and
// Eve, switched off, in 5A.
type fixture struct {
	pl                      roster.Place
	all                     []people.Person
	types                   []shifttype.Type
	ann, ben, cat, dee, eve people.Person
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	tree, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital"},
		{ID: "ward-5a", ParentID: "hospital", Name: "Ward 5A"},
		{ID: "ward-5b", ParentID: "hospital", Name: "Ward 5B"},
	})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	nurse := func(id, staffID, home string) people.Person {
		return people.Person{ID: id, StaffID: staffID, TrackID: "nursing", RankID: "rn", Active: true, HomeUnitID: home}
	}
	f := fixture{
		pl:  roster.Place{Tree: tree, UnitID: "ward-5a", Month: november, Loc: loc},
		ann: nurse("ann", "N001", "ward-5a"), ben: nurse("ben", "n002", "ward-5a"), cat: nurse("cat", "N003", "ward-5b"),
		dee: nurse("dee", "N004", "ward-5b"), eve: nurse("eve", "N005", "ward-5a"),
		types: []shifttype.Type{
			{ID: "morning", Code: "ช", Start: 8 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "evening", Code: "บ", Start: 16 * 60, Length: 8 * 60, TrackID: "nursing"},
			{ID: "night", Code: "ด", Start: 0, Length: 8 * 60, TrackID: "nursing"},
			{ID: "night-5a", Code: "ด", Start: 20 * 60, Length: 12 * 60, TrackID: "nursing", UnitID: "ward-5a"},
			{ID: "slash", Code: "ช/บ", Start: 8 * 60, Length: 16 * 60, TrackID: "nursing", UnitID: "ward-5b"},
		},
	}
	f.cat.SecondaryUnitIDs = []string{"ward-5a"}
	f.eve.Active = false
	f.all = []people.Person{f.ann, f.ben, f.cat, f.dee, f.eve}
	return f
}

// resolve reads file for November and resolves it at Ward 5A.
func (f fixture) resolve(t *testing.T, file []byte) ([]rosterimport.Wanted, []rosterimport.Problem) {
	t.Helper()
	rows, err := read(t, file)
	if err != nil {
		t.Fatal(err)
	}
	return rosterimport.Resolve(rows, f.all, f.types, f.pl)
}

// AC-13: each code becomes a shift of the person's track at the unit, two
// or three to a day where the cell names them, with the holder's rank as the
// minimum rank (AC-15).
func TestAC13ResolveMakesTheShiftsTheFileAsksFor(t *testing.T) {
	f := newFixture(t)
	wanted, problems := f.resolve(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 2: " ช/บ ", 30: "ด"}),
		person("N002", map[int]string{3: "ช, บ"}),
		person("N003", map[int]string{4: "บ"}),
	))
	if len(problems) != 0 {
		t.Fatalf("problems = %+v, want none", problems)
	}
	type got struct {
		holder, date, typeID, column string
		line, day                    int
	}
	var shifts []got
	for _, w := range wanted {
		shifts = append(shifts, got{w.Shift.HolderID, w.Shift.Date, w.Shift.TypeID, w.Column, w.Line, w.Day})
		if w.Shift.MinRankID != "rn" || w.Shift.TrackID != "nursing" {
			t.Errorf("shift %+v: want the holder's rank and the type's track", w.Shift)
		}
	}
	want := []got{
		{"ann", "2026-11-01", "morning", "C", 2, 1},
		{"ann", "2026-11-02", "morning", "D", 2, 2},
		{"ann", "2026-11-02", "evening", "D", 2, 2},
		{"ann", "2026-11-30", "night-5a", "AF", 2, 30},
		{"ben", "2026-11-03", "morning", "E", 3, 3},
		{"ben", "2026-11-03", "evening", "E", 3, 3},
		{"cat", "2026-11-04", "evening", "F", 4, 4},
	}
	if !reflect.DeepEqual(shifts, want) {
		t.Errorf("shifts = %+v,\nwant %+v", shifts, want)
	}
	t.Run("AC-57/the ward's night shift crosses into December", func(t *testing.T) {
		end := wanted[3].Shift.EndsAt.In(f.pl.Loc)
		if end.Month() != time.December || end.Hour() != 8 {
			t.Errorf("night ends %v", end)
		}
	})
}

// AC-13: unknown staff IDs, unknown codes and people who are not members of
// the unit are reported, with their line and column, and left out.
func TestAC13ResolveReportsEveryProblem(t *testing.T) {
	f := newFixture(t)
	wanted, problems := f.resolve(t, book(t,
		header(30),
		person("N001", map[int]string{1: "ช", 2: "X", 3: "ช บ ด ช"}),
		person("Z999", map[int]string{1: "ช"}),
		person("N004", map[int]string{1: "ช"}),
		person("N005", map[int]string{1: "ช"}),
		person("n001", map[int]string{5: "ช"}),
		person(nil, map[int]string{1: "ช"}),
		person("N002", map[int]string{31: "ช", 4: "ช/บ"}),
		append(person("N003", nil), "spill"),
	))
	want := []rosterimport.Problem{
		{Line: 2, Column: "D", Day: 2, Code: "code_unknown"},
		{Line: 2, Column: "E", Day: 3, Code: "too_many_codes"},
		{Line: 3, Column: "A", Code: "staff_id_unknown"},
		{Line: 4, Column: "A", Code: "not_member"},
		{Line: 5, Column: "A", Code: "holder_inactive"},
		{Line: 6, Column: "A", Code: "staff_id_repeated"},
		{Line: 7, Column: "A", Code: "staff_id_missing"},
		{Line: 8, Column: "AG", Day: 31, Code: "day_outside_month"},
		{Line: 9, Column: "", Code: "cell_outside_template"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v,\nwant %+v", problems, want)
	}
	// Ann's first morning and Ben's ช/บ, which at Ward 5A is two codes (the
	// one-code ช/บ is Ward 5B's), are what is left.
	if len(wanted) != 3 || wanted[0].Shift.HolderID != "ann" || wanted[1].Shift.TypeID != "morning" || wanted[2].Shift.TypeID != "evening" {
		t.Errorf("wanted = %+v", wanted)
	}
	t.Run("AC-13/a staff ID cell that is TRUE holds no ID", func(t *testing.T) {
		file := book(t, header(30), person(true, map[int]string{1: "ช"}))
		_, problems := f.resolve(t, file)
		if len(problems) != 1 || problems[0].Code != "staff_id_invalid" {
			t.Errorf("problems = %+v, want staff_id_invalid", problems)
		}
	})
}
```

Create `src/server/internal/sheet/sheet_test.go`:

```go
package sheet_test

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
)

// book returns an .xlsx file whose first sheet holds rows.
func book(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Read keeps the header and the kept columns of every line that is not
// blank, says which lines have more beyond them, and which first cells hold
// no ID as typed.
func TestReadKeepsTheHeaderAndTheColumnsAsked(t *testing.T) {
	header, rows, err := sheet.Read(bytes.NewReader(book(t,
		[]any{"ID", "Name", 1, 2},
		[]any{"N001", "Ann", "ช"},
		[]any{},
		[]any{1.5, nil, nil, "ด", "spill"},
		[]any{nil, nil, nil, nil, "only beyond"},
	)), sheet.Options{Columns: 4, MaxRows: 10, MaxLines: 40})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(header, []string{"ID", "Name", "1", "2"}) {
		t.Errorf("header = %q", header)
	}
	want := []sheet.Row{
		{Line: 2, Cells: []string{"N001", "Ann", "ช"}},
		{Line: 4, Cells: []string{"1.5", "", "", "ด"}, Beyond: true, NotAnID: true},
		{Line: 5, Beyond: true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v,\nwant %+v", rows, want)
	}
	if rows[0].Cell(3) != "ช" || rows[0].Cell(4) != "" || rows[0].Cell(0) != "" {
		t.Errorf("Cell = %q, %q, %q", rows[0].Cell(3), rows[0].Cell(4), rows[0].Cell(0))
	}
}

func TestReadRefusesWhatItCannotTake(t *testing.T) {
	o := sheet.Options{Columns: 2, MaxRows: 2, MaxLines: 5}
	for _, c := range []struct {
		name string
		file []byte
		want error
	}{
		{"not a workbook", []byte("ID,Name\nN001,Ann\n"), sheet.ErrUnreadable},
		{"only a header", book(t, []any{"ID", "Name"}), sheet.ErrNoRows},
		{"more rows than asked", book(t, []any{"ID"}, []any{"a"}, []any{"b"}, []any{"c"}), sheet.ErrTooManyRows},
		{"more lines than looked at", book(t, []any{"ID"}, []any{}, []any{}, []any{}, []any{}, []any{"a"}), sheet.ErrTooManyRows},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, rows, err := sheet.Read(bytes.NewReader(c.file), o)
			if !errors.Is(err, c.want) {
				t.Errorf("Read = %+v, %v; want %v", rows, err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), "N001") {
				t.Errorf("error %q holds cell text", err)
			}
		})
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/sheet/ ./internal/rosterimport/`

Expected: FAIL; neither package exists yet.

- [ ] **Step 3: Implement**

Create `src/server/internal/rosterimport/rosterimport.go`:

```go
// Package rosterimport reads a unit's roster for a month from an Excel file
// and matches it to the organisation's people and shift types (AC-13). It
// reads and checks only; roster.PlanImport and the API decide what to
// write.
//
// The roster is the first sheet of an .xlsx file, as Template writes it.
// Its first row is a header: A1 and B1 are not checked, and from C1 each
// day of the month has its number, from 1 to the month's last day, with
// nothing after it. Each later row is one person: their staff ID in column
// A, their name in column B, which is there for people and not read, and in
// each day's column the codes of their shifts that day, empty for none. Two
// or three shifts on one day are written with spaces, commas or "/" between
// their codes, such as "ช/บ"; a cell is first taken whole as one code, so a
// code that itself holds "/" can be used.
package rosterimport

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// MaxRows is the most people one roster may list: a unit has at most the
// organisation's 5,000 staff (AC-59).
const MaxRows = 5000

// maxLines is the most sheet lines Read looks at, as for a staff list.
const maxLines = 4 * MaxRows

// firstDayColumn is the column of day 1, C; maxDays the most days a month
// has.
const (
	firstDayColumn = 3
	maxDays        = 31
)

// MaxCodesPerDay is the most shifts one cell may name.
const MaxCodesPerDay = 3

// ErrHeader reports a first row that does not number the month's days from
// C1 on; the HeaderError wrapping it names the first column at fault.
var ErrHeader = errors.New("the first row does not number the month's days")

// HeaderError is a header at fault in Column, which should hold Want, the
// day's number, or nothing when Want is 0.
type HeaderError struct {
	Column string
	Want   int
}

func (e *HeaderError) Error() string {
	if e.Want == 0 {
		return fmt.Sprintf("%v: %s1 should be empty", ErrHeader, e.Column)
	}
	return fmt.Sprintf("%v: %s1 should be %d", ErrHeader, e.Column, e.Want)
}

// Unwrap makes a HeaderError match ErrHeader.
func (e *HeaderError) Unwrap() error { return ErrHeader }

// Row is one person's line of the roster, as the file types it.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line    int
	StaffID string
	// StaffIDNotAnID reports a staff ID cell that holds no ID as typed, as
	// in a staff list.
	StaffIDNotAnID bool
	// Days are the cells of days 1 to 31, whatever the month's length.
	Days [maxDays]string
	// Beyond reports something past the 31st day's column.
	Beyond bool
}

// File is a roster workbook as Read reads it, before its header is checked
// against a month.
type File struct {
	header []string
	rows   []Row
}

// Read reads the first sheet of the workbook r. A file that is not a
// workbook, or cannot be read, returns an error wrapping
// sheet.ErrUnreadable; one with no row below the header sheet.ErrNoRows; and
// one of more than MaxRows rows sheet.ErrTooManyRows. It needs no database,
// so the API reads the file before its transaction begins.
func Read(r io.Reader) (*File, error) {
	header, lines, err := sheet.Read(r, sheet.Options{Columns: firstDayColumn - 1 + maxDays, MaxRows: MaxRows, MaxLines: maxLines})
	if err != nil {
		return nil, fmt.Errorf("read roster: %w", err)
	}
	f := &File{header: header, rows: make([]Row, 0, len(lines))}
	for _, l := range lines {
		row := Row{Line: l.Line, StaffID: l.Cell(1), StaffIDNotAnID: l.NotAnID, Beyond: l.Beyond}
		for d := range maxDays {
			row.Days[d] = l.Cell(firstDayColumn + d)
		}
		f.rows = append(f.rows, row)
	}
	return f, nil
}

// For returns the people's rows of f as a roster for month m, or a
// *HeaderError if f's header does not number m's days.
func (f *File) For(m roster.Month) ([]Row, error) {
	if err := checkHeader(f.header, m.Days()); err != nil {
		return nil, fmt.Errorf("read roster: %w", err)
	}
	return f.rows, nil
}

// checkHeader returns nil if header numbers days days from column C, with
// nothing after them, or the *HeaderError of the first column at fault.
func checkHeader(header []string, days int) error {
	for d := 1; d <= maxDays; d++ {
		cell := ""
		if i := firstDayColumn - 2 + d; i < len(header) {
			cell = names.Trim(header[i])
		}
		want := ""
		if d <= days {
			want = strconv.Itoa(d)
		}
		if cell != want {
			col, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + d) // in range
			if d > days {
				return &HeaderError{Column: col}
			}
			return &HeaderError{Column: col, Want: d}
		}
	}
	return nil
}

// Problem is why a row, or one day of it, cannot be imported: its line, its
// column (A for the staff ID, a day's column for that day, empty for the
// whole row), the day, and a stable code the app translates.
type Problem struct {
	Line   int    `json:"line"`
	Column string `json:"column"`
	Day    int    `json:"day,omitempty"`
	Code   string `json:"code"`
}

// Wanted is a shift the file asks for, with where it asks for it.
type Wanted struct {
	Shift  roster.NewShift
	Line   int
	Column string
	Day    int
}

// Problem returns a problem of w's cell with code.
func (w Wanted) Problem(code string) Problem {
	return Problem{Line: w.Line, Column: w.Column, Day: w.Day, Code: code}
}

// Resolve matches each row to a person of all, the organisation's people,
// by staff ID as people.StaffIDKey compares them, and each code to the
// shift type of that person's track that shifttype.Match finds at pl's
// unit, among types. It returns the shifts the file asks for, in its order,
// and the problems of the rows and days it leaves out, by line, then day:
//   - a row with no staff ID, one that holds no ID, one repeated from an
//     earlier row, one no person has, a person who is switched off and one
//     who is not a member of pl's unit (AC-13) leave out the whole row;
//   - a row with something past the last day's column, too;
//   - a day past the month's last day that names a shift, a code no type
//     matches (AC-13) and a cell of more than MaxCodesPerDay codes leave out
//     that day.
//
// Overlapping shifts are roster.PlanImport's to find, with the person's
// shifts in other rosters.
func Resolve(rows []Row, all []people.Person, types []shifttype.Type, pl roster.Place) ([]Wanted, []Problem) {
	byKey := make(map[string]people.Person, len(all))
	for _, p := range all {
		byKey[people.StaffIDKey(p.StaffID)] = p
	}
	seen := make(map[string]bool, len(rows))
	var wanted []Wanted
	var problems []Problem
	for _, r := range rows {
		rowProblem := func(column, code string) {
			problems = append(problems, Problem{Line: r.Line, Column: column, Code: code})
		}
		staffID, err := people.CleanStaffID(r.StaffID)
		key := people.StaffIDKey(staffID)
		p, found := byKey[key]
		switch {
		case r.StaffIDNotAnID:
			rowProblem("A", "staff_id_invalid")
			continue
		case errors.Is(err, people.ErrMissingField):
			rowProblem("A", "staff_id_missing")
			continue
		case err != nil:
			rowProblem("A", "staff_id_invalid")
			continue
		case seen[key]:
			rowProblem("A", "staff_id_repeated")
			continue
		case !found:
			seen[key] = true
			rowProblem("A", "staff_id_unknown")
			continue
		}
		seen[key] = true
		switch {
		case !p.Active:
			rowProblem("A", "holder_inactive")
			continue
		case p.HomeUnitID != pl.UnitID && !slices.Contains(p.SecondaryUnitIDs, pl.UnitID):
			rowProblem("A", "not_member")
			continue
		case r.Beyond:
			rowProblem("", "cell_outside_template")
			continue
		}
		for d := 1; d <= maxDays; d++ {
			cell := names.Trim(r.Days[d-1])
			if cell == "" {
				continue
			}
			col, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + d) // in range
			problem := Problem{Line: r.Line, Column: col, Day: d}
			if d > pl.Month.Days() {
				problem.Code = "day_outside_month"
				problems = append(problems, problem)
				continue
			}
			day, code := resolveDay(cell, p, types, pl, d)
			if code != "" {
				problem.Code = code
				problems = append(problems, problem)
				continue
			}
			for _, s := range day {
				wanted = append(wanted, Wanted{Shift: s, Line: r.Line, Column: col, Day: d})
			}
		}
	}
	return wanted, problems
}

// resolveDay returns the shifts cell names for person p on day d, or the
// code of its problem.
func resolveDay(cell string, p people.Person, types []shifttype.Type, pl roster.Place, d int) ([]roster.NewShift, string) {
	match := func(code string) (shifttype.Type, bool) {
		st, ok, err := shifttype.Match(pl.Tree, types, code, p.TrackID, pl.UnitID)
		return st, ok && err == nil
	}
	codes := []string{cell}
	if _, whole := match(cell); !whole {
		codes = strings.FieldsFunc(cell, func(r rune) bool { return r == ',' || r == '/' || names.Trim(string(r)) == "" })
	}
	if len(codes) > MaxCodesPerDay {
		return nil, "too_many_codes"
	}
	day := make([]roster.NewShift, 0, len(codes))
	for _, code := range codes {
		st, ok := match(code)
		if !ok {
			return nil, "code_unknown"
		}
		s, err := roster.Build(pl, pl.Month.Date(d), st, p, "")
		if err != nil {
			return nil, "code_unknown"
		}
		day = append(day, s)
	}
	return day, ""
}
```

Create `src/server/internal/sheet/sheet.go`:

```go
// Package sheet reads the first sheet of an .xlsx workbook, such as a staff
// list (AC-05) or a roster (AC-13), as text, the way Excel shows its cells,
// and refuses a file that would cost too much to read. It reads only; the
// importers check what the cells say.
//
// Read never loads the whole sheet: it streams the sheet's XML, keeps the
// columns the caller asks for of a bounded number of lines, and has
// excelize read the cell values of that much alone. Its errors never hold
// cell text.
package sheet

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// unzipLimit bounds what reading a file may unpack, so a small file that
// expands into a huge one is refused.
const unzipLimit = 64 << 20

// maxSharedStrings bounds the workbook's shared strings, which excelize
// decodes whole: 16 MiB is far more than the text of a list of 5,000
// people or a month's roster for them.
const maxSharedStrings = 16 << 20

// maxCellText bounds the text of one cell: Excel holds at most 32,767
// characters in a cell, each at most 4 bytes in UTF-8.
const maxCellText = 4 * 32767

// maxDepth bounds how deeply a sheet's XML may nest; a sheet Excel writes
// nests fewer than ten deep.
const maxDepth = 32

// cellTypes are the values a cell's t attribute may hold.
var cellTypes = map[string]bool{"": true, "n": true, "s": true, "str": true, "inlineStr": true, "b": true, "e": true, "d": true}

// Errors returned by Read.
var (
	// ErrUnreadable reports a file that is not an .xlsx workbook, or one
	// that cannot be read; the error wrapping it says why.
	ErrUnreadable = errors.New("the file is not an Excel workbook (.xlsx)")
	// ErrNoRows reports a sheet with nothing below its header.
	ErrNoRows = errors.New("the file lists no one")
	// ErrTooManyRows reports a sheet with more rows than the caller takes,
	// or one longer than such a list can be.
	ErrTooManyRows = errors.New("the file lists too many people")
)

// Options say how much of the sheet Read keeps.
type Options struct {
	// Columns is how many columns, from A, Read keeps.
	Columns int
	// MaxRows is the most rows below the header the sheet may have, blank
	// rows aside.
	MaxRows int
	// MaxLines is the most sheet lines Read looks at, the header and blank
	// rows included; a sheet that goes on past it is refused as too long
	// without reading further.
	MaxLines int
}

// Row is one line below the header, as Excel shows its cells.
type Row struct {
	// Line is the row's number in the sheet, from 1 for the header.
	Line int
	// Cells are the line's kept columns, from A; trailing blank ones may be
	// left out.
	Cells []string
	// Beyond reports something in a column past the kept ones.
	Beyond bool
	// NotAnID reports a cell in column A that holds no ID as typed: an
	// error value such as #N/A, TRUE or FALSE, a date, or a number that is
	// not a whole number of at most 15 digits, the most Excel keeps exactly.
	NotAnID bool
}

// Cell returns the row's cell in column col, from 1, or "".
func (r Row) Cell(col int) string {
	if col >= 1 && col <= len(r.Cells) {
		return r.Cells[col-1]
	}
	return ""
}

// Read returns the first line of the first sheet of the workbook r, its
// header, and every later line that is not blank in the kept columns or has
// something beyond them.
func Read(r io.Reader, o Options) (header []string, rows []Row, err error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 || f.WorkBook == nil || len(f.WorkBook.Sheets.Sheet) == 0 {
		return nil, nil, fmt.Errorf("%w: the workbook has no sheet", ErrUnreadable)
	}
	part, err := sheetPart(f, f.WorkBook.Sheets.Sheet[0].ID)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	data, ok := f.Pkg.Load(part)
	raw, _ := data.([]byte)
	if !ok || raw == nil {
		return nil, nil, fmt.Errorf("%w: the first sheet has no data", ErrUnreadable)
	}
	kept, err := keepColumns(raw, f.CharsetReader, o)
	if err != nil {
		return nil, nil, err
	}
	// excelize reads the cut-down sheet in place of the whole one, so that
	// shared strings, number formats and the like read as Excel shows them.
	f.Pkg.Store(part, kept.xml)
	if data, ok := f.Pkg.Load("xl/sharedStrings.xml"); ok {
		if raw, _ := data.([]byte); len(raw) > maxSharedStrings {
			return nil, nil, fmt.Errorf("%w: the shared strings are larger than a list's can be", ErrUnreadable)
		}
	}
	cells, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if len(cells) > 0 {
		header = cells[0]
	}
	for line := 2; line <= kept.last; line++ {
		var c []string
		if line <= len(cells) {
			c = cells[line-1]
		}
		if blank(c) && !kept.beyond[line] {
			continue
		}
		if len(rows) == o.MaxRows {
			return nil, nil, ErrTooManyRows
		}
		rows = append(rows, Row{Line: line, Cells: c, Beyond: kept.beyond[line], NotAnID: kept.notAnID[line]})
	}
	if len(rows) == 0 {
		return nil, nil, ErrNoRows
	}
	return header, rows, nil
}

// sheetPart returns the name of the package part that holds the sheet whose
// relationship ID is id, as excelize resolves it.
func sheetPart(f *excelize.File, id string) (string, error) {
	type rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	read := func(name string) (rels, error) {
		var rs rels
		data, _ := f.Pkg.Load(name)
		raw, _ := data.([]byte)
		if err := xml.Unmarshal(raw, &rs); err != nil {
			return rs, fmt.Errorf("the relationships in %s are broken", name)
		}
		return rs, nil
	}
	root, err := read("_rels/.rels")
	if err != nil {
		return "", err
	}
	book := ""
	for _, r := range root.Rel {
		if strings.HasSuffix(r.Type, "/officeDocument") {
			book = strings.TrimPrefix(r.Target, "/")
			break
		}
	}
	dir := path.Dir(book)
	bookRels, err := read(strings.TrimPrefix(path.Join(dir, "_rels", path.Base(book)+".rels"), "/"))
	if err != nil {
		return "", err
	}
	for _, r := range bookRels.Rel {
		if r.ID != id {
			continue
		}
		if strings.HasPrefix(r.Target, "/") {
			return strings.TrimPrefix(path.Clean(r.Target), "/"), nil
		}
		return strings.TrimPrefix(path.Join(dir, r.Target), "/"), nil
	}
	return "", errors.New("the first sheet has no part")
}

// kept is the part of a sheet Read looks at.
type kept struct {
	// xml is a sheet of the cells in the kept columns of lines up to last.
	xml []byte
	// last is the last line with a cell.
	last int
	// beyond holds the lines with something in a column past the kept ones.
	beyond map[int]bool
	// notAnID holds the lines whose cell in column A holds no ID as typed.
	notAnID map[int]bool
}

// xmlCell is a sheet cell as its XML holds it.
type xmlCell struct {
	Ref, Style, Type string
	// hasValue reports whether the cell has a <v>, and v is its text.
	hasValue bool
	v        []byte
	// text is the cell's inline string: its <is><t> and <is><r><t>, in order.
	text []byte
}

// value is the cell's raw value: its inline string, or its <v>.
func (c xmlCell) value() string {
	if c.Type == "inlineStr" {
		return string(c.text)
	}
	return string(c.v)
}

// notAnID reports whether the cell, as an ID, holds no ID as typed.
func (c xmlCell) notAnID() bool {
	switch c.Type {
	case "s", "str", "inlineStr":
		return false
	case "", "n":
		v := strings.TrimSpace(c.value())
		if v == "" {
			return false // a missing ID, which the importer reports as such
		}
		n, err := strconv.ParseFloat(v, 64)
		return err != nil || n < 0 || n >= 1e15 || n != math.Trunc(n)
	default: // "e" (an error value such as #N/A), "b" or "d"
		return true
	}
}

// keepColumns streams the sheet's XML and keeps what Read looks at. A sheet
// whose XML is broken anywhere up to o.MaxLines is unreadable; one with a
// row past o.MaxLines is too long. Its errors never hold cell text.
func keepColumns(sheet []byte, charset func(string, io.Reader) (io.Reader, error), o Options) (kept, error) {
	k := kept{beyond: map[int]bool{}, notAnID: map[int]bool{}}
	d := xml.NewDecoder(bytes.NewReader(sheet))
	d.CharsetReader = charset
	var out bytes.Buffer
	out.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	broken := func(err error) error {
		var syntax *xml.SyntaxError
		if errors.As(err, &syntax) {
			return fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
		}
		return fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
	}
	tooDeep := fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
	line, col, depth := 0, 0, 0
	inRow := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return kept{}, broken(err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if depth++; depth > maxDepth {
				return kept{}, tooDeep
			}
			switch el.Name.Local {
			case "row":
				next := line + 1
				if r := attr(el, "r"); r != "" {
					if next, err = strconv.Atoi(r); err != nil || next <= line {
						return kept{}, fmt.Errorf("%w: the sheet's rows are out of order", ErrUnreadable)
					}
				}
				if next > o.MaxLines {
					return kept{}, ErrTooManyRows
				}
				if inRow {
					out.WriteString(`</row>`)
				}
				line, col, inRow = next, 0, true
				fmt.Fprintf(&out, `<row r="%d">`, line)
			case "c":
				if !inRow {
					return kept{}, fmt.Errorf("%w: the sheet has a cell outside a row", ErrUnreadable)
				}
				c, err := readCell(d, el, depth)
				if err != nil {
					return kept{}, err
				}
				depth-- // readCell read the cell's end
				next := col + 1
				if c.Ref != "" {
					if next, _, err = excelize.CellNameToCoordinates(c.Ref); err != nil {
						return kept{}, fmt.Errorf("%w: the sheet has a cell with a bad reference", ErrUnreadable)
					}
				}
				// Each cell's column comes after the one before it, so a row
				// holds each column once at most.
				if next <= col {
					return kept{}, fmt.Errorf("%w: the sheet's cells are out of order", ErrUnreadable)
				}
				col = next
				hasValue := names.Trim(c.value()) != ""
				if hasValue {
					k.last = max(k.last, line)
				}
				if col > o.Columns {
					k.beyond[line] = k.beyond[line] || hasValue
					continue
				}
				if col == 1 && c.notAnID() {
					k.notAnID[line] = true
				}
				writeCell(&out, c, col, line)
			}
		case xml.EndElement:
			depth--
			if el.Name.Local == "sheetData" {
				if inRow {
					out.WriteString(`</row>`)
				}
				out.WriteString(`</sheetData></worksheet>`)
				k.xml = out.Bytes()
				return k, nil
			}
		}
	}
	return kept{}, fmt.Errorf("%w: the sheet has no rows", ErrUnreadable)
}

// readCell reads the cell that start opens, at depth, through its end. A
// cell whose text is longer than Excel allows, whose type or style no sheet
// holds, or whose XML is broken or nested too deep is unreadable. Its errors
// never hold cell text.
func readCell(d *xml.Decoder, start xml.StartElement, depth int) (xmlCell, error) {
	c := xmlCell{Ref: attr(start, "r"), Style: attr(start, "s"), Type: attr(start, "t")}
	if !cellTypes[c.Type] {
		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell of an unknown type", ErrUnreadable)
	}
	if c.Style != "" && !styleIndex(c.Style) {
		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell with a bad style", ErrUnreadable)
	}
	var open []string // the elements open inside the cell
	size := 0
	for {
		tok, err := d.Token()
		if err != nil {
			var syntax *xml.SyntaxError
			if errors.As(err, &syntax) {
				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
			}
			return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if depth+len(open)+1 > maxDepth {
				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
			}
			open = append(open, el.Name.Local)
			if len(open) == 1 && el.Name.Local == "v" {
				c.hasValue = true
			}
		case xml.EndElement:
			if len(open) == 0 {
				return c, nil
			}
			open = open[:len(open)-1]
		case xml.CharData:
			var to *[]byte
			switch strings.Join(open, "/") {
			case "v":
				to = &c.v
			case "is/t", "is/r/t":
				to = &c.text
			default:
				continue
			}
			if size += len(el); size > maxCellText {
				return xmlCell{}, fmt.Errorf("%w: a cell is longer than Excel allows", ErrUnreadable)
			}
			*to = append(*to, el...)
		}
	}
}

// styleIndex reports whether s is a cell's style index: 1 to 9 ASCII digits.
func styleIndex(s string) bool {
	if len(s) == 0 || len(s) > 9 {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// writeCell writes c, at column col of line, as a cell excelize reads the
// same way. A formula is left out: excelize reads its saved value.
func writeCell(out *bytes.Buffer, c xmlCell, col, line int) {
	ref, _ := excelize.CoordinatesToCellName(col, line) // col and line are in range
	fmt.Fprintf(out, `<c r="%s"`, ref)
	if c.Style != "" {
		out.WriteString(` s="`)
		_ = xml.EscapeText(out, []byte(c.Style)) // a bytes.Buffer does not fail
		out.WriteString(`"`)
	}
	if c.Type == "inlineStr" {
		out.WriteString(` t="inlineStr"><is><t xml:space="preserve">`)
		_ = xml.EscapeText(out, c.text)
		out.WriteString(`</t></is></c>`)
		return
	}
	if c.Type != "" {
		out.WriteString(` t="`)
		_ = xml.EscapeText(out, []byte(c.Type))
		out.WriteString(`"`)
	}
	out.WriteString(`>`)
	if c.hasValue {
		out.WriteString(`<v>`)
		_ = xml.EscapeText(out, c.v)
		out.WriteString(`</v>`)
	}
	out.WriteString(`</c>`)
}

func attr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func blank(row []string) bool {
	for _, c := range row {
		if names.Trim(c) != "" {
			return false
		}
	}
	return true
}
```

Change `src/server/internal/staffimport/staffimport.go`:

```diff
diff --git a/src/server/internal/staffimport/staffimport.go b/src/server/internal/staffimport/staffimport.go
index 7d033d0..f5309b4 100644
--- a/src/server/internal/staffimport/staffimport.go
+++ b/src/server/internal/staffimport/staffimport.go
@@ -16,21 +16,15 @@
 package staffimport
 
 import (
-	"bytes"
-	"encoding/xml"
 	"errors"
 	"fmt"
 	"io"
-	"math"
-	"path"
-	"strconv"
 	"strings"
 
-	"github.com/xuri/excelize/v2"
-
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
+	"github.com/ChanatpakornS/Vein/src/server/internal/sheet"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
@@ -46,35 +40,17 @@ const maxLines = 4 * MaxRows
 // columns is how many columns a person takes, A to E.
 const columns = 5
 
-// unzipLimit bounds what reading a file may unpack, so a small file that
-// expands into a huge one is refused.
-const unzipLimit = 64 << 20
-
-// maxSharedStrings bounds the workbook's shared strings, which excelize
-// decodes whole: 16 MiB is far more than the text of MaxRows people.
-const maxSharedStrings = 16 << 20
-
-// maxCellText bounds the text of one cell: Excel holds at most 32,767
-// characters in a cell, each at most 4 bytes in UTF-8.
-const maxCellText = 4 * 32767
-
-// maxDepth bounds how deeply a sheet's XML may nest; a sheet Excel writes
-// nests fewer than ten deep.
-const maxDepth = 32
-
-// cellTypes are the values a cell's t attribute may hold.
-var cellTypes = map[string]bool{"": true, "n": true, "s": true, "str": true, "inlineStr": true, "b": true, "e": true, "d": true}
-
-// Errors returned by Read.
+// Errors returned by Read: the sheet package's, which the roster import
+// shares.
 var (
 	// ErrUnreadable reports a file that is not an .xlsx workbook, or one
 	// that cannot be read; the error wrapping it says why.
-	ErrUnreadable = errors.New("the file is not an Excel workbook (.xlsx)")
+	ErrUnreadable = sheet.ErrUnreadable
 	// ErrNoRows reports a file with no person in it.
-	ErrNoRows = errors.New("the file lists no one")
+	ErrNoRows = sheet.ErrNoRows
 	// ErrTooManyRows reports a file with more than MaxRows people, or a
 	// first sheet longer than a list of them can be.
-	ErrTooManyRows = errors.New("the file lists too many people")
+	ErrTooManyRows = sheet.ErrTooManyRows
 )
 
 // Row is one person as the file types them.
@@ -88,381 +64,21 @@ type Row struct {
 	StaffIDNotAnID bool
 }
 
-// Read returns the people the first sheet of the workbook r lists.
-//
-// Read never loads the whole sheet: it streams the sheet's XML, keeps the
-// columns A to E of at most maxLines lines, and has excelize read the cell
-// values of that much alone.
+// Read returns the people the first sheet of the workbook r lists, as
+// sheet.Read reads them.
 func Read(r io.Reader) ([]Row, error) {
-	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit})
-	if err != nil {
-		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
-	}
-	defer f.Close()
-	sheets := f.GetSheetList()
-	if len(sheets) == 0 || f.WorkBook == nil || len(f.WorkBook.Sheets.Sheet) == 0 {
-		return nil, fmt.Errorf("read staff list: %w: the workbook has no sheet", ErrUnreadable)
-	}
-	part, err := sheetPart(f, f.WorkBook.Sheets.Sheet[0].ID)
-	if err != nil {
-		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
-	}
-	data, ok := f.Pkg.Load(part)
-	raw, _ := data.([]byte)
-	if !ok || raw == nil {
-		return nil, fmt.Errorf("read staff list: %w: the first sheet has no data", ErrUnreadable)
-	}
-	kept, err := keepColumns(raw, f.CharsetReader)
+	_, lines, err := sheet.Read(r, sheet.Options{Columns: columns, MaxRows: MaxRows, MaxLines: maxLines})
 	if err != nil {
 		return nil, fmt.Errorf("read staff list: %w", err)
 	}
-	// excelize reads the cut-down sheet in place of the whole one, so that
-	// shared strings, number formats and the like read as Excel shows them.
-	f.Pkg.Store(part, kept.xml)
-	if data, ok := f.Pkg.Load("xl/sharedStrings.xml"); ok {
-		if raw, _ := data.([]byte); len(raw) > maxSharedStrings {
-			return nil, fmt.Errorf("read staff list: %w: the shared strings are larger than a staff list's can be", ErrUnreadable)
-		}
-	}
-	cells, err := f.GetRows(sheets[0])
-	if err != nil {
-		return nil, fmt.Errorf("read staff list: %w: %w", ErrUnreadable, err)
-	}
-	var rows []Row
-	for line := 2; line <= kept.last; line++ {
-		var c []string
-		if line <= len(cells) {
-			c = cells[line-1]
-		}
-		if blank(c) && !kept.beyond[line] {
-			continue
-		}
-		if len(rows) == MaxRows {
-			return nil, fmt.Errorf("read staff list: %w", ErrTooManyRows)
-		}
-		rows = append(rows, Row{Line: line, StaffID: cell(c, 0), Name: cell(c, 1), Track: cell(c, 2), Rank: cell(c, 3),
-			HomeUnit: cell(c, 4), StaffIDNotAnID: kept.notAnID[line]})
-	}
-	if len(rows) == 0 {
-		return nil, fmt.Errorf("read staff list: %w", ErrNoRows)
+	rows := make([]Row, 0, len(lines))
+	for _, l := range lines {
+		rows = append(rows, Row{Line: l.Line, StaffID: l.Cell(1), Name: l.Cell(2), Track: l.Cell(3), Rank: l.Cell(4),
+			HomeUnit: l.Cell(5), StaffIDNotAnID: l.NotAnID})
 	}
 	return rows, nil
 }
 
-// sheetPart returns the name of the package part that holds the sheet whose
-// relationship ID is id, as excelize resolves it.
-func sheetPart(f *excelize.File, id string) (string, error) {
-	type rels struct {
-		Rel []struct {
-			ID     string `xml:"Id,attr"`
-			Type   string `xml:"Type,attr"`
-			Target string `xml:"Target,attr"`
-		} `xml:"Relationship"`
-	}
-	read := func(name string) (rels, error) {
-		var rs rels
-		data, _ := f.Pkg.Load(name)
-		raw, _ := data.([]byte)
-		if err := xml.Unmarshal(raw, &rs); err != nil {
-			return rs, fmt.Errorf("the relationships in %s are broken", name)
-		}
-		return rs, nil
-	}
-	root, err := read("_rels/.rels")
-	if err != nil {
-		return "", err
-	}
-	book := ""
-	for _, r := range root.Rel {
-		if strings.HasSuffix(r.Type, "/officeDocument") {
-			book = strings.TrimPrefix(r.Target, "/")
-			break
-		}
-	}
-	dir := path.Dir(book)
-	bookRels, err := read(strings.TrimPrefix(path.Join(dir, "_rels", path.Base(book)+".rels"), "/"))
-	if err != nil {
-		return "", err
-	}
-	for _, r := range bookRels.Rel {
-		if r.ID != id {
-			continue
-		}
-		if strings.HasPrefix(r.Target, "/") {
-			return strings.TrimPrefix(path.Clean(r.Target), "/"), nil
-		}
-		return strings.TrimPrefix(path.Join(dir, r.Target), "/"), nil
-	}
-	return "", errors.New("the first sheet has no part")
-}
-
-// kept is the part of a sheet Read looks at.
-type kept struct {
-	// xml is a sheet of the cells in columns A to E of lines up to last.
-	xml []byte
-	// last is the last line with a cell.
-	last int
-	// beyond holds the lines with something in a column past E.
-	beyond map[int]bool
-	// notAnID holds the lines whose staff ID cell holds no ID as typed.
-	notAnID map[int]bool
-}
-
-// xmlCell is a sheet cell as its XML holds it.
-type xmlCell struct {
-	Ref, Style, Type string
-	// hasValue reports whether the cell has a <v>, and v is its text.
-	hasValue bool
-	v        []byte
-	// text is the cell's inline string: its <is><t> and <is><r><t>, in order.
-	text []byte
-}
-
-// value is the cell's raw value: its inline string, or its <v>.
-func (c xmlCell) value() string {
-	if c.Type == "inlineStr" {
-		return string(c.text)
-	}
-	return string(c.v)
-}
-
-// notAnID reports whether the cell, as a staff ID, holds no ID as typed.
-func (c xmlCell) notAnID() bool {
-	switch c.Type {
-	case "s", "str", "inlineStr":
-		return false
-	case "", "n":
-		v := strings.TrimSpace(c.value())
-		if v == "" {
-			return false // a missing staff ID, which Resolve reports as such
-		}
-		n, err := strconv.ParseFloat(v, 64)
-		return err != nil || n < 0 || n >= 1e15 || n != math.Trunc(n)
-	default: // "e" (an error value such as #N/A), "b" or "d"
-		return true
-	}
-}
-
-// keepColumns streams the sheet's XML and keeps what Read looks at. A sheet
-// whose XML is broken anywhere up to maxLines is unreadable; one with a row
-// past maxLines is too long. Its errors never hold cell text.
-func keepColumns(sheet []byte, charset func(string, io.Reader) (io.Reader, error)) (kept, error) {
-	k := kept{beyond: map[int]bool{}, notAnID: map[int]bool{}}
-	d := xml.NewDecoder(bytes.NewReader(sheet))
-	d.CharsetReader = charset
-	var out bytes.Buffer
-	out.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
-	broken := func(err error) error {
-		var syntax *xml.SyntaxError
-		if errors.As(err, &syntax) {
-			return fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
-		}
-		return fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
-	}
-	tooDeep := fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
-	line, col, depth := 0, 0, 0
-	inRow := false
-	for {
-		tok, err := d.Token()
-		if errors.Is(err, io.EOF) {
-			break
-		}
-		if err != nil {
-			return kept{}, broken(err)
-		}
-		switch el := tok.(type) {
-		case xml.StartElement:
-			if depth++; depth > maxDepth {
-				return kept{}, tooDeep
-			}
-			switch el.Name.Local {
-			case "row":
-				next := line + 1
-				if r := attr(el, "r"); r != "" {
-					if next, err = strconv.Atoi(r); err != nil || next <= line {
-						return kept{}, fmt.Errorf("%w: the sheet's rows are out of order", ErrUnreadable)
-					}
-				}
-				if next > maxLines {
-					return kept{}, ErrTooManyRows
-				}
-				if inRow {
-					out.WriteString(`</row>`)
-				}
-				line, col, inRow = next, 0, true
-				fmt.Fprintf(&out, `<row r="%d">`, line)
-			case "c":
-				if !inRow {
-					return kept{}, fmt.Errorf("%w: the sheet has a cell outside a row", ErrUnreadable)
-				}
-				c, err := readCell(d, el, depth)
-				if err != nil {
-					return kept{}, err
-				}
-				depth-- // readCell read the cell's end
-				next := col + 1
-				if c.Ref != "" {
-					if next, _, err = excelize.CellNameToCoordinates(c.Ref); err != nil {
-						return kept{}, fmt.Errorf("%w: the sheet has a cell with a bad reference", ErrUnreadable)
-					}
-				}
-				// Each cell's column comes after the one before it, so a row
-				// holds each column once at most.
-				if next <= col {
-					return kept{}, fmt.Errorf("%w: the sheet's cells are out of order", ErrUnreadable)
-				}
-				col = next
-				hasValue := names.Trim(c.value()) != ""
-				if hasValue {
-					k.last = max(k.last, line)
-				}
-				if col > columns {
-					k.beyond[line] = k.beyond[line] || hasValue
-					continue
-				}
-				if col == 1 && c.notAnID() {
-					k.notAnID[line] = true
-				}
-				writeCell(&out, c, col, line)
-			}
-		case xml.EndElement:
-			depth--
-			if el.Name.Local == "sheetData" {
-				if inRow {
-					out.WriteString(`</row>`)
-				}
-				out.WriteString(`</sheetData></worksheet>`)
-				k.xml = out.Bytes()
-				return k, nil
-			}
-		}
-	}
-	return kept{}, fmt.Errorf("%w: the sheet has no rows", ErrUnreadable)
-}
-
-// readCell reads the cell that start opens, at depth, through its end. A
-// cell whose text is longer than Excel allows, whose type or style no sheet
-// holds, or whose XML is broken or nested too deep is unreadable. Its errors
-// never hold cell text.
-func readCell(d *xml.Decoder, start xml.StartElement, depth int) (xmlCell, error) {
-	c := xmlCell{Ref: attr(start, "r"), Style: attr(start, "s"), Type: attr(start, "t")}
-	if !cellTypes[c.Type] {
-		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell of an unknown type", ErrUnreadable)
-	}
-	if c.Style != "" && !styleIndex(c.Style) {
-		return xmlCell{}, fmt.Errorf("%w: the sheet has a cell with a bad style", ErrUnreadable)
-	}
-	var open []string // the elements open inside the cell
-	size := 0
-	for {
-		tok, err := d.Token()
-		if err != nil {
-			var syntax *xml.SyntaxError
-			if errors.As(err, &syntax) {
-				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken on its line %d", ErrUnreadable, syntax.Line)
-			}
-			return xmlCell{}, fmt.Errorf("%w: the sheet's XML is broken", ErrUnreadable)
-		}
-		switch el := tok.(type) {
-		case xml.StartElement:
-			if depth+len(open)+1 > maxDepth {
-				return xmlCell{}, fmt.Errorf("%w: the sheet's XML is nested too deep", ErrUnreadable)
-			}
-			open = append(open, el.Name.Local)
-			if len(open) == 1 && el.Name.Local == "v" {
-				c.hasValue = true
-			}
-		case xml.EndElement:
-			if len(open) == 0 {
-				return c, nil
-			}
-			open = open[:len(open)-1]
-		case xml.CharData:
-			var to *[]byte
-			switch strings.Join(open, "/") {
-			case "v":
-				to = &c.v
-			case "is/t", "is/r/t":
-				to = &c.text
-			default:
-				continue
-			}
-			if size += len(el); size > maxCellText {
-				return xmlCell{}, fmt.Errorf("%w: a cell is longer than Excel allows", ErrUnreadable)
-			}
-			*to = append(*to, el...)
-		}
-	}
-}
-
-// styleIndex reports whether s is a cell's style index: 1 to 9 ASCII digits.
-func styleIndex(s string) bool {
-	if len(s) == 0 || len(s) > 9 {
-		return false
-	}
-	for i := range len(s) {
-		if s[i] < '0' || s[i] > '9' {
-			return false
-		}
-	}
-	return true
-}
-
-// writeCell writes c, at column col of line, as a cell excelize reads the
-// same way. A formula is left out: excelize reads its saved value.
-func writeCell(out *bytes.Buffer, c xmlCell, col, line int) {
-	ref, _ := excelize.CoordinatesToCellName(col, line) // col and line are in range
-	fmt.Fprintf(out, `<c r="%s"`, ref)
-	if c.Style != "" {
-		out.WriteString(` s="`)
-		_ = xml.EscapeText(out, []byte(c.Style)) // a bytes.Buffer does not fail
-		out.WriteString(`"`)
-	}
-	if c.Type == "inlineStr" {
-		out.WriteString(` t="inlineStr"><is><t xml:space="preserve">`)
-		_ = xml.EscapeText(out, c.text)
-		out.WriteString(`</t></is></c>`)
-		return
-	}
-	if c.Type != "" {
-		out.WriteString(` t="`)
-		_ = xml.EscapeText(out, []byte(c.Type))
-		out.WriteString(`"`)
-	}
-	out.WriteString(`>`)
-	if c.hasValue {
-		out.WriteString(`<v>`)
-		_ = xml.EscapeText(out, c.v)
-		out.WriteString(`</v>`)
-	}
-	out.WriteString(`</c>`)
-}
-
-func attr(el xml.StartElement, name string) string {
-	for _, a := range el.Attr {
-		if a.Name.Local == name {
-			return a.Value
-		}
-	}
-	return ""
-}
-
-func cell(row []string, i int) string {
-	if i < len(row) {
-		return row[i]
-	}
-	return ""
-}
-
-func blank(row []string) bool {
-	for _, c := range row {
-		if names.Trim(c) != "" {
-			return false
-		}
-	}
-	return true
-}
-
 // Problem is why one row cannot be imported: its line, the column at fault,
 // and a stable code the app translates.
 type Problem struct {
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/sheet/ ./internal/staffimport/ ./internal/rosterimport/
go test -race -count=1 ./...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/rosterimport/rosterimport.go \
  src/server/internal/rosterimport/rosterimport_test.go \
  src/server/internal/sheet/sheet.go \
  src/server/internal/sheet/sheet_test.go \
  src/server/internal/staffimport/staffimport.go
git commit -m "<ticket> feat: read roster workbooks"
```

---

### Task 4: Publish a roster and notify its members (AC-14 in part)

- **`POST /rosters/{id}/publish`** (`roster.manage` at the roster's unit),
  body `{"revision": n}`: the Draft as the caller saw it becomes
  Published, once (409 `roster_changed` if it changed since). Its shifts
  then show to the unit's members (AC-14). A published roster is answered
  as it is and not audited again.
- **Migration 0016, `notifications`:** one row per person and notice;
  `kind` is `roster.published` for now, with its roster; `read_at` when
  read. Publishing tells every active member of the unit, home or
  secondary, in one `INSERT … SELECT`. LINE delivery and the other kinds
  are Plan 9's.
- **`GET /notifications`** (any member): the caller's newest 50 notices
  and their unread count; **`POST /notifications/read`** `{"ids": […]}`
  marks those that are the caller's own as read (at most 50 at once;
  other IDs are passed over).
- **Audit:** `roster.published`, with `notified`.

**Files:**
- Create: `src/server/internal/db/migrations/0016_notifications.sql`, `src/server/internal/httpapi/notices.go`, `src/server/internal/notice/notice.go`
- Modify: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/rosters.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/roster/store.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/server/internal/httpapi/admin_qa_helpers_test.go`, `src/server/internal/httpapi/publish_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/server/internal/notice/notice_test.go`, `src/server/internal/roster/store_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/httpapi/admin_qa_helpers_test.go`:

```diff
diff --git a/src/server/internal/httpapi/admin_qa_helpers_test.go b/src/server/internal/httpapi/admin_qa_helpers_test.go
index 5bc529a..3fc8998 100644
--- a/src/server/internal/httpapi/admin_qa_helpers_test.go
+++ b/src/server/internal/httpapi/admin_qa_helpers_test.go
@@ -75,6 +75,23 @@ func (o rbacOrg) shift(p people.Person) string {
 	return id
 }
 
+// draft commits Ward 5A's roster for next month, a Draft unless it was
+// published, and returns its ID.
+func (o rbacOrg) draft() string {
+	o.t.Helper()
+	var id string
+	testdb.InOrg(o.t, o.pool, o.org.ID, func(tx pgx.Tx) error {
+		loc, err := roster.Location(o.org.TimeZone)
+		if err != nil {
+			return err
+		}
+		r, _, err := roster.Ensure(context.Background(), tx, o.ward.ID, roster.MonthAt(time.Now(), loc).Next())
+		id = r.ID
+		return err
+	})
+	return id
+}
+
 // nextMonth is the month after this one in Bangkok, YYYY-MM.
 func nextMonth(t *testing.T) string {
 	t.Helper()
```

Create `src/server/internal/httpapi/publish_test.go`:

```go
package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-14: publishing a Draft shows its shifts to the unit's members and
// gives each of them an in-app notice, once.
func TestAC14PublishingShowsTheRosterToMembersAndNotifiesThem(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	morning := r.addShift(t, r.ann, r.morning, 3)
	draft := r.getRoster(t, r.manager)
	publish := "/api/v1/rosters/" + draft.ID + "/publish"
	t.Run("AC-14/a publish from an old view is refused", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, publish, map[string]int{"revision": draft.Revision - 1}),
			http.StatusConflict, "roster_changed")
	})
	t.Run("AC-14/a member with no roster.manage cannot publish", func(t *testing.T) {
		expectError(t, r.staff.do(http.MethodPost, publish, map[string]int{"revision": draft.Revision}), http.StatusForbidden, "forbidden")
	})
	got := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, publish, map[string]int{"revision": draft.Revision}, http.StatusOK))
	if got.Status != "published" || got.Revision != draft.Revision+1 || got.PublishedAt.IsZero() || got.Notified != 7 {
		t.Fatalf("publish = %+v; want published, with the ward's seven active members told", got)
	}
	t.Run("AC-14/members see the published shifts", func(t *testing.T) {
		seen := r.getRoster(t, r.nobody)
		if seen.Status != "published" || seen.CanManage || len(seen.Shifts) != 1 || seen.Shifts[0].ID != morning.ID || seen.PublishedAt == nil {
			t.Errorf("a member's roster = %+v", seen)
		}
	})
	t.Run("AC-14/each member has a notice of the ward's month", func(t *testing.T) {
		for _, c := range []*client{r.staff, r.nobody, r.manager} {
			n := decodeBody[noticesBody](t, c.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
			if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Read ||
				n.Notices[0].Roster == nil || *n.Notices[0].Roster != (noticeRosterBody{ID: draft.ID, UnitID: r.ward.ID, UnitName: "Ward 5A", Month: r.month.String()}) {
				t.Errorf("notices = %+v", n)
			}
		}
		if n := decodeBody[noticesBody](t, r.signedIn(t, r.dee).mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); n.Unread != 0 || len(n.Notices) != 0 {
			t.Errorf("Dee of Surgery has notices %+v", n)
		}
	})
	t.Run("AC-50/publishing is audited once under the ward", func(t *testing.T) {
		again := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, publish, map[string]int{"revision": 0}, http.StatusOK))
		if again.Notified != 0 || again.Revision != got.Revision || !again.PublishedAt.Equal(got.PublishedAt) {
			t.Errorf("publish again = %+v, want it as it was", again)
		}
		evs := r.events(t, "roster.published")
		if len(evs) != 1 || evs[0].ActorPersonID != r.managerID || evs[0].ScopeUnitID != r.ward.ID || evs[0].TargetID != draft.ID ||
			evs[0].Before["status"] != "draft" || evs[0].After["status"] != "published" || evs[0].After["notified"] != "7" {
			t.Errorf("events = %+v", evs)
		}
	})
	t.Run("AC-14/a notice is read once", func(t *testing.T) {
		n := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		ids := map[string][]string{"ids": {n.Notices[0].ID}}
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", ids, http.StatusNoContent)
		r.staff.mustDo(http.MethodPost, "/api/v1/notifications/read", ids, http.StatusNoContent)
		after := decodeBody[noticesBody](t, r.staff.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
		if after.Unread != 0 || !after.Notices[0].Read {
			t.Errorf("notices after reading = %+v", after)
		}
		if other := decodeBody[noticesBody](t, r.nobody.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)); other.Unread != 1 {
			t.Errorf("another member's notice was read too: %+v", other)
		}
		expectError(t, r.staff.do(http.MethodPost, "/api/v1/notifications/read",
			map[string][]string{"ids": slices.Repeat([]string{n.Notices[0].ID}, 51)}), http.StatusBadRequest, "bad_request")
	})
}

// AC-58: another organisation's roster cannot be published.
func TestAC58AnotherOrganisationsRosterCannotBePublished(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	other.addShift(t, other.ann, other.morning, 2)
	theirs := other.getRoster(t, other.manager)
	expectError(t, r.admin.do(http.MethodPost, "/api/v1/rosters/"+theirs.ID+"/publish", map[string]int{"revision": theirs.Revision}),
		http.StatusNotFound, "not_found")
	if got := other.getRoster(t, other.manager); got.Status != "draft" {
		t.Errorf("their roster = %+v, want it still a Draft", got)
	}
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 1242ae6..42d556e 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -446,6 +446,8 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				body = `{"date":"` + nextMonth(t) + `-02","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
 			case "DELETE /shifts/{id}":
 				full = strings.ReplaceAll(full, "{id}", a.shift(target))
+			case "POST /rosters/{id}/publish":
+				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

Create `src/server/internal/notice/notice_test.go`:

```go
package notice_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A, Ward 5B, with Ann at home in 5A, Ben at
// home in 5B and a secondary member of 5A, Cat at home in 5A but switched
// off, Dee at home in 5B, and a roster of 5A for November 2026.
type fixture struct {
	pool               *db.AppPool
	org                org.Org
	ann, ben, cat, dee people.Person
	roster             roster.Roster
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		a, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		b, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(staffID, name, home string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name, TrackID: nursing.ID,
				RankID: nursing.Ranks[0].ID, HomeUnitID: home})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben, f.cat, f.dee = add("N001", "Ann", a.ID), add("N002", "Ben", b.ID), add("N003", "Cat", a.ID), add("N004", "Dee", b.ID)
		if err := people.AddSecondary(ctx, tx, f.ben.ID, a.ID); err != nil {
			return err
		}
		if _, err := people.SetActive(ctx, tx, f.cat.ID, false); err != nil {
			return err
		}
		m, _ := roster.ParseMonth("2026-11")
		f.roster, _, err = roster.Ensure(ctx, tx, a.ID, m)
		return err
	})
	return f
}

// AC-14: a published roster tells each active member of its unit, home or
// secondary, and each reads only their own notices.
func TestAC14APublishedRosterNotifiesTheUnitsMembers(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		told, err := notice.RosterPublished(ctx, tx, f.roster.ID)
		if err != nil || told != 2 {
			t.Errorf("RosterPublished = %d, %v; want Ann and Ben told", told, err)
		}
		for _, c := range []struct {
			name   string
			p      people.Person
			unread int
		}{{"AC-14/Ann at home", f.ann, 1}, {"AC-14/Ben, a secondary member", f.ben, 1}, {"AC-14/Cat, switched off", f.cat, 0}, {"AC-14/Dee of another ward", f.dee, 0}} {
			t.Run(c.name, func(t *testing.T) {
				list, unread, err := notice.List(ctx, tx, c.p.ID)
				if err != nil || unread != c.unread || len(list) != c.unread {
					t.Fatalf("List = %+v, %d, %v; want %d", list, unread, err, c.unread)
				}
				if c.unread == 1 {
					n := list[0]
					if n.Kind != notice.KindRosterPublished || n.RosterID != f.roster.ID || n.UnitID != f.roster.UnitID ||
						n.Month != "2026-11" || n.CreatedAt.IsZero() || !n.ReadAt.IsZero() {
						t.Errorf("notice = %+v", n)
					}
				}
			})
		}
		list, _, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil {
			return err
		}
		benList, _, err := notice.List(ctx, tx, f.ben.ID)
		if err != nil {
			return err
		}
		marked, err := notice.MarkRead(ctx, tx, f.ann.ID, []string{list[0].ID, benList[0].ID, "not-a-uuid"})
		if err != nil || marked != 1 {
			t.Errorf("MarkRead = %d, %v; want only Ann's own notice", marked, err)
		}
		if again, err := notice.MarkRead(ctx, tx, f.ann.ID, []string{list[0].ID}); err != nil || again != 0 {
			t.Errorf("MarkRead again = %d, %v; want 0", again, err)
		}
		if after, unread, err := notice.List(ctx, tx, f.ann.ID); err != nil || unread != 0 || after[0].ReadAt.IsZero() {
			t.Errorf("Ann's notices after reading = %+v, %d, %v", after, unread, err)
		}
		if _, unread, err := notice.List(ctx, tx, f.ben.ID); err != nil || unread != 1 {
			t.Errorf("Ben's unread = %d, %v; want 1", unread, err)
		}
		return nil
	})
}

// AC-58: another organisation's notices are neither listed nor marked.
func TestAC58AnotherOrganisationsNoticesAreNotSeen(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs []notice.Notice
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		if _, err := notice.RosterPublished(ctx, tx, other.roster.ID); err != nil {
			return err
		}
		var err error
		theirs, _, err = notice.List(ctx, tx, other.ann.ID)
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if told, err := notice.RosterPublished(ctx, tx, other.roster.ID); err != nil || told != 0 {
			t.Errorf("RosterPublished of another organisation's roster = %d, %v; want 0", told, err)
		}
		if list, unread, err := notice.List(ctx, tx, other.ann.ID); err != nil || len(list) != 0 || unread != 0 {
			t.Errorf("List another organisation's person = %+v, %d, %v; want none", list, unread, err)
		}
		if marked, err := notice.MarkRead(ctx, tx, other.ann.ID, []string{theirs[0].ID}); err != nil || marked != 0 {
			t.Errorf("MarkRead another organisation's notice = %d, %v; want 0", marked, err)
		}
		return nil
	})
}
```

Change `src/server/internal/roster/store_test.go`:

```diff
diff --git a/src/server/internal/roster/store_test.go b/src/server/internal/roster/store_test.go
index 4dde978..9b18d7d 100644
--- a/src/server/internal/roster/store_test.go
+++ b/src/server/internal/roster/store_test.go
@@ -279,3 +279,27 @@ func TestAC58AnotherOrganisationsRostersAreNotFound(t *testing.T) {
 		return err
 	})
 }
+
+// AC-14: a Draft is published once; publishing it again changes nothing.
+func TestAC14PublishPublishesADraftOnce(t *testing.T) {
+	f := newFixture(t, testdb.New(t))
+	ctx := context.Background()
+	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
+		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
+		if err != nil {
+			return err
+		}
+		published, done, err := roster.Publish(ctx, tx, r.ID)
+		if err != nil || !done || published.Status != roster.StatusPublished || published.Revision != 2 || published.PublishedAt.IsZero() {
+			t.Errorf("Publish = %+v, %v, %v", published, done, err)
+		}
+		again, done, err := roster.Publish(ctx, tx, r.ID)
+		if err != nil || done || again != published {
+			t.Errorf("Publish again = %+v, %v, %v; want it as it was", again, done, err)
+		}
+		if _, _, err := roster.Publish(ctx, tx, f.ward.ID); !errors.Is(err, db.ErrNotFound) {
+			t.Errorf("Publish of no roster = %v, want ErrNotFound", err)
+		}
+		return nil
+	})
+}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/notice/ ./internal/roster/ ./internal/httpapi/`

Expected: FAIL; `internal/notice`, `roster.Publish`, `publishedBody` and
`noticesBody` do not exist yet.

- [ ] **Step 3: Implement**

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index e98bc8a..475c351 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -31,6 +31,7 @@ var migrationPins = map[string]string{
 	"0013_settings.sql":       "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
 	"0014_setup_steps.sql":    "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
 	"0015_rosters.sql":        "582837d6bb9cd7a70d93a055b7d1b7e7eb1885b6f1af0ae131c062f6ee25b858",
+	"0016_notifications.sql":  "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/db/migrations/0016_notifications.sql`:

```sql
-- In-app notices (AC-14): what Vein tells one person in the app, newest
-- first, until they read it. A published roster tells each member of its
-- unit; Plan 9 adds the other kinds and sends them over LINE too. This
-- table follows the server README's tenancy rules.
--
-- roster_id is the roster a roster notice is about, and is set exactly for
-- those. read_at is when the person read the notice; NULL is unread.
CREATE TABLE notifications (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT notifications_org_id_fkey REFERENCES orgs (id),
    person_id  uuid NOT NULL,
    kind       text NOT NULL CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published')),
    roster_id  uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    CONSTRAINT notifications_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT notifications_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id),
    CONSTRAINT notifications_roster_fk FOREIGN KEY (org_id, roster_id) REFERENCES rosters (org_id, id),
    CONSTRAINT notifications_roster_check CHECK ((kind = 'roster.published') = (roster_id IS NOT NULL))
);

-- A person's notices, newest first, which the app reads; and what
-- notifications_roster_fk looks up.
CREATE INDEX notifications_person ON notifications (org_id, person_id, created_at DESC, id);
CREATE INDEX notifications_roster ON notifications (org_id, roster_id);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notifications
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 07be8a8..faaade0 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -111,6 +111,7 @@ var refusals = []refusal{
 	{roster.ErrOverlap, &apiError{status: http.StatusConflict, code: "shift_overlap"}},
 	{roster.ErrRankNotInTrack, &apiError{status: http.StatusUnprocessableEntity, code: "rank_not_in_track"}},
 	{roster.ErrNoRoster, errNotFound},
+	{roster.ErrChanged, &apiError{status: http.StatusConflict, code: "roster_changed"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Create `src/server/internal/httpapi/notices.go`:

```go
package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// noticeBody is an in-app notice as the app shows it. roster is set for a
// notice about a roster.
type noticeBody struct {
	ID        string            `json:"id"`
	Kind      notice.Kind       `json:"kind"`
	CreatedAt time.Time         `json:"createdAt"`
	Read      bool              `json:"read"`
	Roster    *noticeRosterBody `json:"roster,omitempty"`
}

// noticeRosterBody is the roster a notice is about: its unit, by name, and
// its month.
type noticeRosterBody struct {
	ID       string `json:"id"`
	UnitID   string `json:"unitId"`
	UnitName string `json:"unitName"`
	Month    string `json:"month"`
}

// noticesBody is the caller's newest notices, newest first, and how many
// of theirs are unread.
type noticesBody struct {
	Unread  int          `json:"unread"`
	Notices []noticeBody `json:"notices"`
}

// listNotices answers the caller's own newest notices (AC-14).
func listNotices(c *call) (int, any, error) {
	list, unread, err := notice.List(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	b := noticesBody{Unread: unread, Notices: make([]noticeBody, 0, len(list))}
	for _, n := range list {
		nb := noticeBody{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt.UTC(), Read: !n.ReadAt.IsZero()}
		if n.RosterID != "" {
			u, _ := tree.Unit(n.UnitID)
			nb.Roster = &noticeRosterBody{ID: n.RosterID, UnitID: n.UnitID, UnitName: u.Name, Month: n.Month}
		}
		b.Notices = append(b.Notices, nb)
	}
	return http.StatusOK, b, nil
}

// readNoticesBody names the notices the caller has read.
type readNoticesBody struct {
	IDs []string `json:"ids"`
}

// readNotices marks those of the named notices that are the caller's own
// as read. Other IDs are passed over, so that one notice read twice, or in
// two tabs, is not an error; more than notice.MaxListed at once is.
func readNotices(c *call) (int, any, error) {
	in := c.body.(*readNoticesBody)
	if len(in.IDs) > notice.MaxListed {
		return 0, nil, errBadRequest
	}
	if _, err := notice.MarkRead(c.ctx, c.tx, c.principal.PersonID, in.IDs); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index b1ab477..b0849aa 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -550,6 +550,50 @@
         }
       }
     },
+    "/rosters/{id}/publish": {
+      "post": {
+        "operationId": "publishRoster",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "Publish a Draft (AC-14): its shifts become visible to the unit's members, and each active member, home or secondary, gets an in-app notice. Needs roster.manage at the roster's unit and the revision the caller saw (409 roster_changed when it changed since). A published roster is answered as it is, with notified 0, and not audited again.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PublishRoster" } } } },
+        "responses": {
+          "200": { "description": "The published roster", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PublishedRoster" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/notifications": {
+      "get": {
+        "operationId": "listNotifications",
+        "x-vein-access": "member",
+        "summary": "The caller's own newest 50 in-app notices, newest first, and how many of theirs are unread (AC-14)",
+        "responses": {
+          "200": { "description": "The notices", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Notifications" } } } },
+          "401": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/notifications/read": {
+      "post": {
+        "operationId": "readNotifications",
+        "x-vein-access": "member",
+        "summary": "Mark those of at most 50 notices that are the caller's own as read; other IDs are passed over",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/ReadNotifications" } } } },
+        "responses": {
+          "204": { "description": "Marked" },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -954,6 +998,56 @@
           "minRankId": { "type": "string", "format": "uuid", "description": "Left out: the holder's rank (AC-15)" }
         }
       },
+      "PublishRoster": {
+        "type": "object",
+        "required": ["revision"],
+        "additionalProperties": false,
+        "properties": { "revision": { "type": "integer", "description": "The roster's revision as the caller saw it" } }
+      },
+      "PublishedRoster": {
+        "type": "object",
+        "required": ["status", "revision", "publishedAt", "notified"],
+        "properties": {
+          "status": { "$ref": "#/components/schemas/RosterStatus" },
+          "revision": { "type": "integer" },
+          "publishedAt": { "type": "string", "format": "date-time" },
+          "notified": { "type": "integer", "description": "How many members got a notice" }
+        }
+      },
+      "Notification": {
+        "type": "object",
+        "required": ["id", "kind", "createdAt", "read"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "kind": { "type": "string", "enum": ["roster.published"] },
+          "createdAt": { "type": "string", "format": "date-time" },
+          "read": { "type": "boolean" },
+          "roster": {
+            "type": "object",
+            "required": ["id", "unitId", "unitName", "month"],
+            "properties": {
+              "id": { "type": "string", "format": "uuid" },
+              "unitId": { "type": "string", "format": "uuid" },
+              "unitName": { "type": "string" },
+              "month": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" }
+            }
+          }
+        }
+      },
+      "Notifications": {
+        "type": "object",
+        "required": ["unread", "notices"],
+        "properties": {
+          "unread": { "type": "integer" },
+          "notices": { "type": "array", "items": { "$ref": "#/components/schemas/Notification" } }
+        }
+      },
+      "ReadNotifications": {
+        "type": "object",
+        "required": ["ids"],
+        "additionalProperties": false,
+        "properties": { "ids": { "type": "array", "maxItems": 50, "items": { "type": "string", "format": "uuid" } } }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

Change `src/server/internal/httpapi/rosters.go`:

```diff
diff --git a/src/server/internal/httpapi/rosters.go b/src/server/internal/httpapi/rosters.go
index 34b1fe9..a379dba 100644
--- a/src/server/internal/httpapi/rosters.go
+++ b/src/server/internal/httpapi/rosters.go
@@ -4,10 +4,12 @@ import (
 	"errors"
 	"net/http"
 	"slices"
+	"strconv"
 	"strings"
 	"time"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
+	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
@@ -412,3 +414,54 @@ func (c *call) recordRoster(action string, r roster.Roster, before, after map[st
 	return c.record(audit.Event{Action: action, TargetType: "roster", TargetID: r.ID,
 		TargetLabel: strings.TrimSpace(u.Name + " " + r.Month.String()), ScopeUnitID: r.UnitID, Before: before, After: after})
 }
+
+// publishBody is the revision of the roster the caller saw.
+type publishBody struct {
+	Revision int `json:"revision"`
+}
+
+// publishedBody is a roster as publishing it left it, and how many of its
+// unit's members it told.
+type publishedBody struct {
+	Status      roster.Status `json:"status"`
+	Revision    int           `json:"revision"`
+	PublishedAt time.Time     `json:"publishedAt"`
+	Notified    int           `json:"notified"`
+}
+
+// publishRoster publishes a Draft (AC-14): its shifts become visible to
+// the unit's members, each active member gets an in-app notice, and the
+// roster stays published. It needs roster.manage at the roster's unit, and
+// the revision the caller saw, so that a change made since is not published
+// unseen. A published roster is left as it is, and not audited again.
+func publishRoster(c *call) (int, any, error) {
+	in := c.body.(*publishBody)
+	if err := c.lockTree(); err != nil {
+		return 0, nil, err
+	}
+	r, err := roster.Get(c.ctx, c.tx, c.r.PathValue("id"))
+	if err != nil {
+		return 0, nil, err
+	}
+	if err := c.authorize(r.UnitID); err != nil {
+		return 0, nil, err
+	}
+	if r.Status == roster.StatusPublished {
+		return http.StatusOK, publishedBody{Status: r.Status, Revision: r.Revision, PublishedAt: r.PublishedAt.UTC()}, nil
+	}
+	if in.Revision != r.Revision {
+		return 0, nil, roster.ErrChanged
+	}
+	if r, _, err = roster.Publish(c.ctx, c.tx, r.ID); err != nil {
+		return 0, nil, err
+	}
+	told, err := notice.RosterPublished(c.ctx, c.tx, r.ID)
+	if err != nil {
+		return 0, nil, err
+	}
+	if err := c.recordRoster("roster.published", r, map[string]string{"status": string(roster.StatusDraft)},
+		map[string]string{"status": string(r.Status), "notified": strconv.Itoa(told)}); err != nil {
+		return 0, nil, err
+	}
+	return http.StatusOK, publishedBody{Status: r.Status, Revision: r.Revision, PublishedAt: r.PublishedAt.UTC(), Notified: told}, nil
+}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 8e64b7a..acc38d6 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -52,6 +52,10 @@ var routes = []route{
 	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
 		handle: changeShift},
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
+	{method: http.MethodPost, path: "/api/v1/rosters/{id}/publish", access: permitted, perm: rbac.ManageRoster,
+		body: bodyOf[publishBody], handle: publishRoster},
+	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
+	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Create `src/server/internal/notice/notice.go`:

```go
// Package notice keeps the in-app notices Vein gives a person (AC-14): for
// now, that a roster of one of their units was published. Plan 9 adds the
// other kinds and sends them over LINE as well.
package notice

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Kind is what a notice is about.
type Kind string

// KindRosterPublished tells a member of a unit that its roster for a month
// was published.
const KindRosterPublished Kind = "roster.published"

// Notice is one notice to one person.
type Notice struct {
	ID   string
	Kind Kind
	// RosterID, UnitID and Month, YYYY-MM, are the roster a roster notice
	// is about.
	RosterID  string
	UnitID    string
	Month     string
	CreatedAt time.Time
	// ReadAt is when the person read the notice; zero while it is unread.
	ReadAt time.Time
}

// MaxListed is the most notices List returns.
const MaxListed = 50

// RosterPublished tells every active member of roster rosterID's unit,
// home or secondary, that it was published, and returns how many it told.
func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, error) {
	if err := db.CheckID(rosterID); err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO notifications (person_id, kind, roster_id)
		SELECT DISTINCT p.id, $2, r.id
		FROM rosters r
		JOIN memberships m ON m.org_id = r.org_id AND m.unit_id = r.unit_id
		JOIN persons p ON p.org_id = m.org_id AND p.id = m.person_id AND p.active
		WHERE r.id = $1`, rosterID, KindRosterPublished)
	if err != nil {
		return 0, fmt.Errorf("notify roster published: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// List returns person personID's newest MaxListed notices, newest first,
// and how many of all theirs are unread.
func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unread int, err error) {
	if err := db.CheckID(personID); err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
		       coalesce(to_char(r.month, 'YYYY-MM'), ''), n.created_at, n.read_at
		FROM notifications n
		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
		WHERE n.person_id = $1
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT $2`, personID, MaxListed)
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
		var n Notice
		var read *time.Time
		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.CreatedAt, &read)
		if read != nil {
			n.ReadAt = *read
		}
		return n, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE person_id = $1 AND read_at IS NULL",
		personID).Scan(&unread); err != nil {
		return nil, 0, fmt.Errorf("count unread notices: %w", err)
	}
	return list, unread, nil
}

// MarkRead marks those of ids that are person personID's unread notices as
// read, and returns how many it marked. IDs of other people's notices, of
// none, or that are not UUIDs are passed over.
func MarkRead(ctx context.Context, tx pgx.Tx, personID string, ids []string) (int, error) {
	if err := db.CheckID(personID); err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if db.CheckID(id) == nil {
			valid = append(valid, id)
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE person_id = $1 AND id = ANY ($2::uuid[]) AND read_at IS NULL`, personID, valid)
	if err != nil {
		return 0, fmt.Errorf("mark notices read: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
```

Change `src/server/internal/roster/store.go`:

```diff
diff --git a/src/server/internal/roster/store.go b/src/server/internal/roster/store.go
index 7d06700..36f1293 100644
--- a/src/server/internal/roster/store.go
+++ b/src/server/internal/roster/store.go
@@ -58,6 +58,9 @@ type NewShift struct {
 var (
 	// ErrNoRoster reports a unit and month with no roster yet.
 	ErrNoRoster = errors.New("the unit has no roster for this month")
+	// ErrChanged reports a change made from an old view of a roster: its
+	// revision is no longer the one the caller saw.
+	ErrChanged = errors.New("the roster changed since it was read")
 	// ErrRankNotInTrack reports a minimum rank of another track than the
 	// shift's.
 	ErrRankNotInTrack = errors.New("the minimum rank is not of the shift's track")
@@ -156,6 +159,27 @@ func Touch(ctx context.Context, tx pgx.Tx, id string) (Roster, error) {
 	return r, nil
 }
 
+// Publish publishes roster id, a Draft, and returns it as it now is, with
+// published true; a roster already published is returned as it is, with
+// published false. An ID that is not the organisation's roster returns an
+// error wrapping db.ErrNotFound.
+func Publish(ctx context.Context, tx pgx.Tx, id string) (r Roster, published bool, err error) {
+	if err := db.CheckID(id); err != nil {
+		return Roster{}, false, fmt.Errorf("publish roster: %w", err)
+	}
+	r, err = scanRoster(tx.QueryRow(ctx, `
+		UPDATE rosters SET status = 'published', published_at = now(), revision = revision + 1
+		WHERE id = $1 AND status = 'draft' RETURNING `+rosterColumns, id))
+	if errors.Is(err, pgx.ErrNoRows) {
+		r, err = Get(ctx, tx, id)
+		return r, false, err
+	}
+	if err != nil {
+		return Roster{}, false, fmt.Errorf("publish roster: %w", err)
+	}
+	return r, true, nil
+}
+
 const shiftColumns = `id::text, roster_id::text, unit_id::text, shift_date::text, shift_type_id::text, track_id::text,
 	min_rank_id::text, coalesce(holder_id::text, ''), coalesce(rostered_holder_id::text, ''), starts_at, ends_at,
 	traded_at IS NOT NULL`
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index e6d83f6..d90be3a 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -207,6 +207,7 @@
     "shift_type_wrong_track": "This shift type is not of the person’s track.",
     "shift_type_not_here": "This shift type does not apply at this unit.",
     "shift_overlap": "This shift overlaps another shift of the same person.",
+    "roster_changed": "The roster changed since you opened it. Reload it and try again.",
     "name_required": "Please enter a name.",
     "name_invalid": "The name has a character that cannot be used.",
     "import_invalid": "The list has {{count}} problems, so nothing was imported.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 0d29de9..79446e2 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -207,6 +207,7 @@
     "shift_type_wrong_track": "ประเภทเวรนี้ไม่ใช่ของสายงานของบุคคลนี้",
     "shift_type_not_here": "ประเภทเวรนี้ใช้ที่หน่วยงานนี้ไม่ได้",
     "shift_overlap": "เวรนี้ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
+    "roster_changed": "ตารางเวรนี้เปลี่ยนไปหลังจากที่คุณเปิดดู โหลดใหม่แล้วลองอีกครั้ง",
     "name_required": "โปรดใส่ชื่อ",
     "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
     "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/db/ ./internal/notice/ ./internal/roster/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0016_notifications.sql \
  src/server/internal/httpapi/admin_qa_helpers_test.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/notices.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/publish_test.go \
  src/server/internal/httpapi/rosters.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/notice/notice.go \
  src/server/internal/notice/notice_test.go \
  src/server/internal/roster/store.go \
  src/server/internal/roster/store_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: publish a roster and notify its members"
```

---

### Task 5: Import a roster with a preview (AC-13, AC-16)

`POST /units/{id}/rosters/{month}/import` (`roster.manage` at the unit),
body `{"file": "<base64>", "apply": bool, "revision": n}`, on the route
allowed 4 MiB.

- **The file is the roster** (`roster.PlanImport`): a shift it names that
  the roster has (same date, type and rostered holder) is kept, a new one
  is added, and one it no longer names is removed. A new shift sharing a
  moment with a shift that stays, with an earlier one of the file, or with
  the holder's shifts in other rosters is left out as `shift_overlap`.
- **Saves the valid content (AC-13):** cells with problems are left out
  and reported with Task 3's codes; the rest is saved, a Draft when the
  month had no roster. This differs from Plan 3's all-or-nothing staff
  import on purpose: the AC asks for it.
- **Never overwrites a traded shift (AC-16):** a traded shift, or a
  vacancy, is never changed or removed; the file's other wishes for it are
  reported as `conflicts`. A file that still names the rostered holder
  keeps it.
- **Preview, then apply:** `apply: false` writes nothing and answers the
  counts, the first 500 shifts added and removed, the first 200 problems
  and the conflicts, with the roster's revision; `apply: true` needs that
  revision (409 `roster_changed`), so a roster changed since its preview is
  never overwritten unseen. The UI always previews first.
- **Reading:** the file is read before the transaction (`prepare`), and its
  outcome reported only once the caller is authorised. Header errors are
  422 `roster_header_invalid` with `column`; `import_unreadable`,
  `import_empty` and `import_too_large` as for a staff list.
- **Audit:** `roster.created` if new, a `shift.deleted` and
  `shift.created` per shift, and `roster.imported` with the counts, in one
  `audit.RecordAll`; an import that changes nothing records nothing.
- **AC-17 seam** where the import removes shifts.

**Files:**
- Create: `src/server/internal/httpapi/roster_import.go`, `src/server/internal/roster/import.go`
- Modify: `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`
- Test: `src/server/internal/httpapi/roster_import_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/server/internal/roster/import_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/roster_import_test.go`:

```go
package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rosterLine is one person's row of a roster file: their staff ID and
// their codes, by day.
type rosterLine struct {
	staffID string
	days    map[int]string
}

// rosterFile returns an .xlsx roster for a month of days days: a header
// numbering the days from C1, then lines.
func rosterFile(t *testing.T, days int, lines ...rosterLine) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= days; d++ {
		header = append(header, d)
	}
	all := [][]any{header}
	for _, l := range lines {
		row := make([]any, 2+days)
		row[0], row[1] = l.staffID, "someone"
		for d, codes := range l.days {
			row[1+d] = codes
		}
		all = append(all, row)
	}
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// importRoster sends file to Ward 5A's roster for the month as c, applied
// or previewed, and returns the result.
func (r rostered) importRoster(t *testing.T, c *client, file []byte, apply bool, revision int) rosterImportResultBody {
	t.Helper()
	return decodeBody[rosterImportResultBody](t, c.mustDo(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
		map[string]any{"file": file, "apply": apply, "revision": revision}, http.StatusOK))
}

// AC-13: an import reports unknown staff IDs, unknown codes, overlapping
// shifts and people who are not members of the unit, and saves the valid
// content as a Draft, after a preview that saves nothing.
func TestAC13AnImportSavesTheValidContentAsADraft(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	file := rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ด", 5: "X"}},
		rosterLine{"n0002", map[int]string{1: "ช ด", 6: "ช ช"}},
		rosterLine{"N0003", map[int]string{1: "ช"}},
		rosterLine{"Z9999", map[int]string{1: "ช"}},
	)
	wantProblems := []rosterimport.Problem{
		{Line: 2, Column: "G", Day: 5, Code: "code_unknown"},
		{Line: 3, Column: "H", Day: 6, Code: "shift_overlap"},
		{Line: 4, Column: "A", Code: "not_member"},
		{Line: 5, Column: "A", Code: "staff_id_unknown"},
	}
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.Applied || preview.Status != "none" || preview.Revision != 0 || preview.AddedCount != 5 || len(preview.Added) != 5 ||
		preview.RemovedCount != 0 || preview.Kept != 0 || preview.ProblemCount != 4 || fmt.Sprint(preview.Problems) != fmt.Sprint(wantProblems) {
		t.Fatalf("preview = %+v", preview)
	}
	if got := r.getRoster(t, r.manager); got.Status != "none" {
		t.Fatalf("roster after a preview = %+v, want none", got)
	}
	t.Run("AC-57/the preview's times are in the organisation's time zone", func(t *testing.T) {
		night := preview.Added[1]
		if night.Date != r.month.Date(2) || night.StartsAt.Format("2006-01-02T15:04Z07:00") != r.month.Date(2)+"T20:00+07:00" {
			t.Errorf("Ann's night = %+v", night)
		}
	})
	applied := r.importRoster(t, r.manager, file, true, preview.Revision)
	if !applied.Applied || applied.Status != "draft" || applied.Revision != 2 || applied.AddedCount != 5 {
		t.Fatalf("applied = %+v", applied)
	}
	draft := r.getRoster(t, r.manager)
	if draft.Status != "draft" || len(draft.Shifts) != 5 {
		t.Fatalf("roster = %+v, want a Draft of five shifts", draft)
	}
	t.Run("AC-15/imported shifts take the holder's rank", func(t *testing.T) {
		for _, s := range draft.Shifts {
			if s.MinRankID != r.track.Ranks[0].ID {
				t.Errorf("shift %+v, want the RN rank", s)
			}
		}
	})
	t.Run("AC-50/the import is audited under the ward", func(t *testing.T) {
		if evs := r.events(t, "roster.created"); len(evs) != 1 || evs[0].ScopeUnitID != r.ward.ID {
			t.Errorf("roster.created = %+v", evs)
		}
		if evs := r.events(t, "shift.created"); len(evs) != 5 || evs[0].ActorPersonID != r.managerID {
			t.Errorf("shift.created = %+v", evs)
		}
		evs := r.events(t, "roster.imported")
		if len(evs) != 1 || evs[0].After["added"] != "5" || evs[0].After["removed"] != "0" || evs[0].After["kept"] != "0" {
			t.Errorf("roster.imported = %+v", evs)
		}
	})
	t.Run("AC-13/the same file again keeps everything and records nothing", func(t *testing.T) {
		before := r.auditCount(t)
		again := r.importRoster(t, r.manager, file, true, applied.Revision)
		if again.Kept != 5 || again.AddedCount != 0 || again.RemovedCount != 0 || again.Revision != applied.Revision {
			t.Errorf("again = %+v", again)
		}
		if n := r.auditCount(t); n != before {
			t.Errorf("audit events %d → %d", before, n)
		}
	})
	t.Run("AC-13/a file applied over a roster changed since its preview is refused", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": true, "revision": 0}), http.StatusConflict, "roster_changed")
	})
	t.Run("AC-13/a shift the file no longer names is removed", func(t *testing.T) {
		less := rosterFile(t, days, rosterLine{"N0001", map[int]string{1: "ช", 2: "ด"}}, rosterLine{"N0002", map[int]string{1: "ช ด"}})
		got := r.importRoster(t, r.manager, less, true, applied.Revision)
		if got.Kept != 4 || got.RemovedCount != 1 || got.Removed[0].Date != r.month.Date(6) || got.Removed[0].HolderID != r.cat.ID {
			t.Errorf("result = %+v", got)
		}
		if evs := r.events(t, "shift.deleted"); len(evs) != 1 {
			t.Errorf("shift.deleted = %+v", evs)
		}
	})
}

// AC-13: a file that is not a roster for the month imports nothing, and
// only whoever holds roster.manage at the unit may import.
func TestAC13AnImportRefusesAFileThatIsNotTheMonthsRoster(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	for _, c := range []struct {
		name, code string
		file       []byte
	}{
		{"AC-13/a CSV file", "import_unreadable", []byte("Staff ID,Name,1\nN0001,Ann,ช\n")},
		{"AC-13/a header with no one below", "import_empty", rosterFile(t, days)},
		{"AC-13/another month's template", "roster_header_invalid", rosterFile(t, days+1, rosterLine{"N0001", map[int]string{1: "ช"}})},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
				map[string]any{"file": c.file, "apply": true, "revision": 0}), http.StatusUnprocessableEntity, c.code)
		})
	}
	t.Run("AC-13/the header names the column at fault", func(t *testing.T) {
		got := expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": rosterFile(t, days+1, rosterLine{"N0001", nil}), "apply": false, "revision": 0}),
			http.StatusUnprocessableEntity, "roster_header_invalid")
		if col, _ := excelize.ColumnNumberToName(3 + days); got.Params["column"] != col {
			t.Errorf("params = %v, want column %s", got.Params, col)
		}
	})
	file := rosterFile(t, days, rosterLine{"N0001", map[int]string{1: "ช"}})
	t.Run("AC-06/a member with no roster.manage cannot import", func(t *testing.T) {
		expectError(t, r.staff.do(http.MethodPost, r.rosterPath(r.ward.ID)+"/import",
			map[string]any{"file": file, "apply": false, "revision": 0}), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-06/a Roster Manager of the ward cannot import Surgery's", func(t *testing.T) {
		expectError(t, r.manager.do(http.MethodPost, r.rosterPath(r.surgery.ID)+"/import",
			map[string]any{"file": file, "apply": false, "revision": 0}), http.StatusForbidden, "forbidden")
	})
	if got := r.getRoster(t, r.manager); got.Status != "none" {
		t.Errorf("roster = %+v, want none", got)
	}
}

// AC-16: a published roster's re-import is previewed, never changes a
// traded shift, and flags it as a conflict.
func TestAC16AReImportNeverOverwritesATradedShift(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	days := r.month.Days()
	first := r.importRoster(t, r.manager, rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ช", 2: "ช"}},
		rosterLine{"N0002", map[int]string{3: "ช"}},
	), true, 0)
	published := decodeBody[publishedBody](t, r.manager.mustDo(http.MethodPost, "/api/v1/rosters/"+r.getRoster(t, r.manager).ID+"/publish",
		map[string]int{"revision": first.Revision}, http.StatusOK))
	// A trade (Plan 8) gives Ann's first morning to Cat.
	var tradedID string
	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `UPDATE shifts SET holder_id = $1, traded_at = now()
			WHERE holder_id = $2 AND shift_date = $3::date RETURNING id::text`, r.cat.ID, r.ann.ID, r.month.Date(1)).Scan(&tradedID)
	})
	// The new file moves Ann's first morning to a night, and gives Cat a
	// morning on the day she now works the traded one.
	file := rosterFile(t, days,
		rosterLine{"N0001", map[int]string{1: "ด", 2: "ช"}},
		rosterLine{"N0002", map[int]string{1: "ช", 3: "ช"}},
	)
	preview := r.importRoster(t, r.manager, file, false, 0)
	if preview.Applied || preview.Status != "published" || preview.Revision != published.Revision || preview.Kept != 2 ||
		preview.AddedCount != 1 || preview.Added[0].HolderID != r.ann.ID || preview.RemovedCount != 0 {
		t.Fatalf("preview = %+v", preview)
	}
	t.Run("AC-16/the traded shift is a conflict, and stays", func(t *testing.T) {
		if len(preview.Conflicts) != 1 || preview.Conflicts[0].ID != tradedID || !preview.Conflicts[0].Traded ||
			preview.Conflicts[0].HolderID != r.cat.ID {
			t.Errorf("conflicts = %+v", preview.Conflicts)
		}
	})
	t.Run("AC-13/the taker is busy at the traded shift's time", func(t *testing.T) {
		if preview.ProblemCount != 1 || preview.Problems[0] != (rosterimport.Problem{Line: 3, Column: "C", Day: 1, Code: "shift_overlap"}) {
			t.Errorf("problems = %+v", preview.Problems)
		}
	})
	applied := r.importRoster(t, r.manager, file, true, preview.Revision)
	if !applied.Applied || applied.Status != "published" || applied.Revision != preview.Revision+1 {
		t.Fatalf("applied = %+v", applied)
	}
	got := r.getRoster(t, r.nobody)
	var traded bool
	for _, s := range got.Shifts {
		if s.ID == tradedID {
			traded = s.HolderID == r.cat.ID && s.Traded && s.ShiftTypeID == r.morning.ID
		}
	}
	if !traded || len(got.Shifts) != 4 {
		t.Errorf("roster = %+v, want the traded shift as it was and Ann's new night", got.Shifts)
	}
}

// AC-58: another organisation's unit cannot be imported into.
func TestAC58AnotherOrganisationsRosterCannotBeImported(t *testing.T) {
	pool := testdb.New(t)
	r := setUpRostered(t, newOrgFixture(t, pool, nil))
	other := setUpRostered(t, newOrgFixture(t, pool, nil))
	file := rosterFile(t, r.month.Days(), rosterLine{"N0001", map[int]string{1: "ช"}})
	expectError(t, r.admin.do(http.MethodPost, r.rosterPath(other.ward.ID)+"/import",
		map[string]any{"file": file, "apply": true, "revision": 0}), http.StatusNotFound, "not_found")
	if got := other.getRoster(t, other.manager); got.Status != "none" {
		t.Errorf("their roster = %+v, want none", got)
	}
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 42d556e..3f08d54 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -446,6 +446,9 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				body = `{"date":"` + nextMonth(t) + `-02","shiftTypeId":"` + a.shiftType() + `","holderId":"` + target.ID + `"}`
 			case "DELETE /shifts/{id}":
 				full = strings.ReplaceAll(full, "{id}", a.shift(target))
+			case "POST /units/{id}/rosters/{month}/import":
+				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
+				body = `{"file":"","apply":false,"revision":0}`
 			case "POST /rosters/{id}/publish":
 				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
 			default:
```

Create `src/server/internal/roster/import_test.go`:

```go
package roster_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// at is 2026-11-<day> at hour in Bangkok, for hours hours.
func at(t *testing.T, day, hour, hours int) (time.Time, time.Time) {
	start := time.Date(2026, time.November, day, hour, 0, 0, 0, mustLoc(t, "Asia/Bangkok"))
	return start, start.Add(time.Duration(hours) * time.Hour)
}

func wantedShift(t *testing.T, holder, typeID string, day, hour int) roster.NewShift {
	start, end := at(t, day, hour, 8)
	return roster.NewShift{Date: start.Format(time.DateOnly), TypeID: typeID, TrackID: "nursing", MinRankID: "rn",
		HolderID: holder, StartsAt: start, EndsAt: end}
}

func storedShift(t *testing.T, id, holder, typeID string, day, hour int) roster.Shift {
	w := wantedShift(t, holder, typeID, day, hour)
	return roster.Shift{ID: id, RosterID: "r1", UnitID: "ward-5a", Date: w.Date, TypeID: w.TypeID, TrackID: w.TrackID,
		MinRankID: w.MinRankID, HolderID: holder, RosteredHolderID: holder, StartsAt: w.StartsAt, EndsAt: w.EndsAt}
}

// AC-13: an import keeps the shifts the roster has, adds the new ones,
// removes the ones the file no longer names, and leaves out overlaps.
func TestAC13PlanImportMakesTheRosterTheFile(t *testing.T) {
	current := []roster.Shift{
		storedShift(t, "s1", "ann", "morning", 1, 8),
		storedShift(t, "s2", "ann", "morning", 2, 8),
		storedShift(t, "s3", "ben", "night", 1, 0),
	}
	wanted := []roster.NewShift{
		wantedShift(t, "ann", "morning", 1, 8),  // 0: kept
		wantedShift(t, "ann", "evening", 2, 16), // 1: added
		wantedShift(t, "ann", "early", 1, 7),    // 2: overlaps the kept morning
		wantedShift(t, "ben", "evening", 3, 16), // 3: overlaps Ben's shift in another roster
		wantedShift(t, "ben", "morning", 4, 8),  // 4: added
		wantedShift(t, "ben", "early", 4, 7),    // 5: overlaps the earlier line
	}
	elsewhere := storedShift(t, "o1", "ben", "x", 3, 20)
	elsewhere.RosterID = "r2"
	got := roster.PlanImport(current, wanted, []roster.Shift{elsewhere})
	want := roster.Import{Add: []int{1, 4}, Kept: 1, Remove: []roster.Shift{current[1], current[2]}, Overlaps: []int{2, 3, 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
	}
	t.Run("AC-13/a file the roster already is changes nothing", func(t *testing.T) {
		again := roster.PlanImport(current[:1], wanted[:1], nil)
		if !reflect.DeepEqual(again, roster.Import{Kept: 1}) {
			t.Errorf("PlanImport = %+v, want one kept", again)
		}
	})
}

// AC-16: a traded shift and a vacancy are never removed or changed by an
// import; a file that would is flagged, and the shift's new holder stays
// busy at its time.
func TestAC16PlanImportNeverOverwritesATradedShift(t *testing.T) {
	traded := storedShift(t, "s1", "cat", "morning", 1, 8)
	traded.RosteredHolderID, traded.Traded = "ann", true
	vacancy := storedShift(t, "s2", "", "night", 2, 0)
	vacancy.RosteredHolderID = "ben"
	current := []roster.Shift{traded, vacancy}
	t.Run("AC-16/the file still gives the shift to its rostered holder", func(t *testing.T) {
		got := roster.PlanImport(current, []roster.NewShift{wantedShift(t, "ann", "morning", 1, 8)}, nil)
		want := roster.Import{Kept: 1, Protected: []roster.Shift{vacancy}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
	t.Run("AC-16/the file moves or drops the shift", func(t *testing.T) {
		got := roster.PlanImport(current, []roster.NewShift{
			wantedShift(t, "ann", "evening", 1, 16),
			wantedShift(t, "cat", "early", 1, 7), // the taker is busy with the traded shift
		}, nil)
		want := roster.Import{Add: []int{0}, Overlaps: []int{1}, Protected: []roster.Shift{traded, vacancy}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("PlanImport = %+v,\nwant %+v", got, want)
		}
	})
}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/roster/ ./internal/httpapi/`

Expected: FAIL; `roster.PlanImport`, `roster.Import` and
`rosterImportResultBody` do not exist yet.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index faaade0..5a01771 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -14,6 +14,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
+	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
@@ -124,6 +125,11 @@ func toAPIError(err error) (*apiError, bool) {
 	if errors.As(err, &ae) {
 		return ae, true
 	}
+	var header *rosterimport.HeaderError
+	if errors.As(err, &header) {
+		return &apiError{status: http.StatusUnprocessableEntity, code: "roster_header_invalid",
+			params: map[string]any{"column": header.Column, "want": header.Want}}, true
+	}
 	var locked *auth.LockedError
 	if errors.As(err, &locked) {
 		return &apiError{status: http.StatusTooManyRequests, code: "locked",
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index b0849aa..0208abf 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -517,6 +517,29 @@
         }
       }
     },
+    "/units/{id}/rosters/{month}/import": {
+      "post": {
+        "operationId": "importRoster",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "Preview, or with apply write, a roster file for a unit and month (AC-13, AC-16); needs roster.manage at the unit. The file becomes the roster, a Draft if the month has none: shifts it names that the roster has are kept, new ones added, others removed. Cells with problems (unknown staff IDs, unknown codes, people who are not members of the unit, overlapping shifts) are left out and listed; the rest is saved. A traded shift or a vacancy is never changed or removed, and is listed as a conflict. apply needs the revision the preview answered (409 roster_changed when it changed since). A file that is not a workbook answers 422 import_unreadable, one with no people import_empty, more than 5,000 import_too_large, and a header that does not number the month's days roster_header_invalid with the column at fault.",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "month", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" } }
+        ],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RosterImport" } } } },
+        "responses": {
+          "200": { "description": "What the file does, or would do", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RosterImportResult" } } } },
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
     "/shifts/{id}": {
       "put": {
         "operationId": "changeShift",
@@ -1048,6 +1071,58 @@
         "additionalProperties": false,
         "properties": { "ids": { "type": "array", "maxItems": 50, "items": { "type": "string", "format": "uuid" } } }
       },
+      "RosterImport": {
+        "type": "object",
+        "required": ["file", "apply", "revision"],
+        "additionalProperties": false,
+        "properties": {
+          "file": { "type": "string", "format": "byte", "description": "The .xlsx file, in base64" },
+          "apply": { "type": "boolean", "description": "false previews what the file would do" },
+          "revision": { "type": "integer", "description": "The revision the preview answered; 0 for a month with no roster" }
+        }
+      },
+      "ImportedShift": {
+        "type": "object",
+        "required": ["date", "shiftTypeId", "startsAt", "endsAt"],
+        "properties": {
+          "date": { "type": "string", "format": "date" },
+          "shiftTypeId": { "type": "string", "format": "uuid" },
+          "holderId": { "type": "string", "format": "uuid" },
+          "startsAt": { "type": "string", "format": "date-time" },
+          "endsAt": { "type": "string", "format": "date-time" }
+        }
+      },
+      "RosterProblem": {
+        "type": "object",
+        "required": ["line", "column", "code"],
+        "properties": {
+          "line": { "type": "integer" },
+          "column": { "type": "string", "description": "A for the staff ID, a day's column, or empty for the whole row" },
+          "day": { "type": "integer" },
+          "code": {
+            "type": "string",
+            "enum": ["staff_id_invalid", "staff_id_missing", "staff_id_repeated", "staff_id_unknown", "holder_inactive", "not_member",
+              "cell_outside_template", "day_outside_month", "too_many_codes", "code_unknown", "shift_overlap"]
+          }
+        }
+      },
+      "RosterImportResult": {
+        "type": "object",
+        "required": ["applied", "status", "revision", "addedCount", "removedCount", "kept", "added", "removed", "problemCount", "problems", "conflicts"],
+        "properties": {
+          "applied": { "type": "boolean" },
+          "status": { "$ref": "#/components/schemas/RosterStatus" },
+          "revision": { "type": "integer" },
+          "addedCount": { "type": "integer" },
+          "removedCount": { "type": "integer" },
+          "kept": { "type": "integer" },
+          "added": { "type": "array", "maxItems": 500, "items": { "$ref": "#/components/schemas/ImportedShift" } },
+          "removed": { "type": "array", "maxItems": 500, "items": { "$ref": "#/components/schemas/ImportedShift" } },
+          "problemCount": { "type": "integer" },
+          "problems": { "type": "array", "maxItems": 200, "items": { "$ref": "#/components/schemas/RosterProblem" } },
+          "conflicts": { "type": "array", "description": "Traded shifts and vacancies the file would change, which stay as they are (AC-16)", "items": { "$ref": "#/components/schemas/Shift" } }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

Create `src/server/internal/httpapi/roster_import.go`:

```go
package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// rosterImportBody is a roster file to preview, or to apply.
type rosterImportBody struct {
	// File is the .xlsx file, in base64.
	File []byte `json:"file"`
	// Apply writes the file; false previews what it would do.
	Apply bool `json:"apply"`
	// Revision is the roster's revision as the caller's preview saw it, 0
	// for a month with no roster; Apply needs it.
	Revision int `json:"revision"`

	// file is the read workbook, and readErr why it could not be read, as
	// prepare left them.
	file    *rosterimport.File
	readErr error
}

// prepare reads the file before the transaction begins, as importBody's
// does; its outcome waits until the caller is authorised.
func (b *rosterImportBody) prepare() {
	b.file, b.readErr = rosterimport.Read(bytes.NewReader(b.File))
	b.File = nil
}

// maxChanges is the most added or removed shifts an import answers with;
// the counts say how many there were.
const maxChanges = 500

// importedShiftBody is a shift an import adds or removes, as its preview
// shows it.
type importedShiftBody struct {
	Date        string    `json:"date"`
	ShiftTypeID string    `json:"shiftTypeId"`
	HolderID    string    `json:"holderId,omitempty"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
}

// rosterImportResultBody is what an import does, or would do: the roster's
// status and revision afterwards, the shifts it adds and removes, how many
// it keeps, the problems of the cells it leaves out (AC-13), and the
// conflicts, the traded shifts and vacancies the file would change, which
// stay as they are (AC-16).
type rosterImportResultBody struct {
	Applied      bool                   `json:"applied"`
	Status       roster.Status          `json:"status"`
	Revision     int                    `json:"revision"`
	AddedCount   int                    `json:"addedCount"`
	RemovedCount int                    `json:"removedCount"`
	Kept         int                    `json:"kept"`
	Added        []importedShiftBody    `json:"added"`
	Removed      []importedShiftBody    `json:"removed"`
	ProblemCount int                    `json:"problemCount"`
	Problems     []rosterimport.Problem `json:"problems"`
	Conflicts    []shiftBody            `json:"conflicts"`
}

// importRoster previews or applies a roster file for a unit and month
// (AC-13, AC-16): the file becomes the roster, a Draft if the month had
// none. The cells with problems, and new shifts that overlap another shift
// of their holder, are left out and reported; the rest is saved. A traded
// shift or a vacancy is never changed or removed, and is reported as a
// conflict. Applying needs the revision the preview saw, so that a roster
// changed since is not overwritten unseen. It needs roster.manage at the
// unit.
func importRoster(c *call) (int, any, error) {
	in := c.body.(*rosterImportBody)
	unitID := strings.ToLower(c.r.PathValue("id"))
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	if in.readErr != nil {
		return 0, nil, in.readErr
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	rows, err := in.file.For(m)
	if err != nil {
		return 0, nil, err
	}
	pl, err := c.place(unitID, m)
	if err != nil {
		return 0, nil, err
	}
	all, err := people.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	wanted, problems := rosterimport.Resolve(rows, all, types, pl)
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	if err != nil && !errors.Is(err, roster.ErrNoRoster) {
		return 0, nil, err
	}
	var current []roster.Shift
	if r.ID != "" {
		if current, err = roster.Shifts(c.ctx, c.tx, r.ID); err != nil {
			return 0, nil, err
		}
	}
	shifts := make([]roster.NewShift, len(wanted))
	for i, w := range wanted {
		shifts[i] = w.Shift
	}
	others, err := c.heldElsewhere(r.ID, shifts)
	if err != nil {
		return 0, nil, err
	}
	im := roster.PlanImport(current, shifts, others)
	for _, i := range im.Overlaps {
		problems = append(problems, wanted[i].Problem("shift_overlap"))
	}
	slices.SortStableFunc(problems, func(a, b rosterimport.Problem) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Day - b.Day
	})
	b := rosterImportResultBody{Status: roster.StatusNone, Revision: r.Revision, AddedCount: len(im.Add),
		RemovedCount: len(im.Remove), Kept: im.Kept, Added: []importedShiftBody{}, Removed: []importedShiftBody{},
		ProblemCount: len(problems), Problems: problems[:min(len(problems), maxProblems)], Conflicts: []shiftBody{}}
	if r.ID != "" {
		b.Status = r.Status
	}
	for _, i := range im.Add[:min(len(im.Add), maxChanges)] {
		s := shifts[i]
		b.Added = append(b.Added, importedShiftBody{Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID,
			StartsAt: s.StartsAt.In(pl.Loc), EndsAt: s.EndsAt.In(pl.Loc)})
	}
	for _, s := range im.Remove[:min(len(im.Remove), maxChanges)] {
		b.Removed = append(b.Removed, importedShiftBody{Date: s.Date, ShiftTypeID: s.TypeID, HolderID: s.HolderID,
			StartsAt: s.StartsAt.In(pl.Loc), EndsAt: s.EndsAt.In(pl.Loc)})
	}
	for _, s := range im.Protected {
		b.Conflicts = append(b.Conflicts, shiftOf(s, pl.Loc))
	}
	if !in.Apply {
		return http.StatusOK, b, nil
	}
	if in.Revision != r.Revision {
		return 0, nil, roster.ErrChanged
	}
	b.Applied = true
	if len(im.Add) == 0 && len(im.Remove) == 0 {
		return http.StatusOK, b, nil
	}
	if r, err = c.writeImport(unitID, m, im, shifts, all, types); err != nil {
		return 0, nil, err
	}
	b.Status, b.Revision = r.Status, r.Revision
	return http.StatusOK, b, nil
}

// heldElsewhere returns the shifts the holders of shifts hold in rosters
// other than rosterID's that share a moment with any of shifts' span.
func (c *call) heldElsewhere(rosterID string, shifts []roster.NewShift) ([]roster.Shift, error) {
	if len(shifts) == 0 {
		return nil, nil
	}
	var holders []string
	from, to := shifts[0].StartsAt, shifts[0].EndsAt
	for _, s := range shifts {
		if !slices.Contains(holders, s.HolderID) {
			holders = append(holders, s.HolderID)
		}
		if s.StartsAt.Before(from) {
			from = s.StartsAt
		}
		if s.EndsAt.After(to) {
			to = s.EndsAt
		}
	}
	held, err := roster.HeldBetween(c.ctx, c.tx, holders, from, to)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(held, func(s roster.Shift) bool { return s.RosterID == rosterID }), nil
}

// writeImport writes im into unit unitID's roster for month m, making it
// if there is none, and audits each shift it adds and removes and the
// import as a whole. It returns the roster as it then is.
func (c *call) writeImport(unitID string, m roster.Month, im roster.Import, shifts []roster.NewShift,
	all []people.Person, types []shifttype.Type) (roster.Roster, error) {
	r, created, err := roster.Ensure(c.ctx, c.tx, unitID, m)
	if err != nil {
		return roster.Roster{}, err
	}
	removed := make([]string, len(im.Remove))
	for i, s := range im.Remove {
		removed[i] = s.ID
	}
	// Plan 8: removing a shift with an active listing cancels the listing
	// and tells everyone involved (AC-17).
	if err := roster.Remove(c.ctx, c.tx, removed); err != nil {
		return roster.Roster{}, err
	}
	toAdd := make([]roster.NewShift, len(im.Add))
	for i, j := range im.Add {
		toAdd[i] = shifts[j]
	}
	added, err := roster.Add(c.ctx, c.tx, r, toAdd)
	if err != nil {
		return roster.Roster{}, err
	}
	if r, err = roster.Touch(c.ctx, c.tx, r.ID); err != nil {
		return roster.Roster{}, err
	}
	names := make(map[string]string, len(all))
	for _, p := range all {
		names[p.ID] = p.Name
	}
	codes := make(map[string]string, len(types))
	for _, t := range types {
		codes[t.ID] = t.Code
	}
	tree, err := c.loadTree()
	if err != nil {
		return roster.Roster{}, err
	}
	u, _ := tree.Unit(r.UnitID)
	rosterEvent := func(action string, after map[string]string) audit.Event {
		return audit.Event{Action: action, TargetType: "roster", TargetID: r.ID,
			TargetLabel: strings.TrimSpace(u.Name + " " + r.Month.String()), ScopeUnitID: r.UnitID, After: after}
	}
	shiftEvent := func(action string, s roster.Shift, before, after map[string]string) audit.Event {
		return audit.Event{Action: action, TargetType: "shift", TargetID: s.ID,
			TargetLabel: strings.TrimSpace(names[s.HolderID] + " " + s.Date + " " + codes[s.TypeID]),
			ScopeUnitID: s.UnitID, Before: before, After: after}
	}
	events := make([]audit.Event, 0, len(added)+len(im.Remove)+2)
	if created {
		events = append(events, rosterEvent("roster.created", map[string]string{"status": string(roster.StatusDraft)}))
	}
	for _, s := range im.Remove {
		events = append(events, shiftEvent("shift.deleted", s, shiftValues(s), nil))
	}
	for _, s := range added {
		events = append(events, shiftEvent("shift.created", s, nil, shiftValues(s)))
	}
	events = append(events, rosterEvent("roster.imported", map[string]string{"added": strconv.Itoa(len(added)),
		"removed": strconv.Itoa(len(im.Remove)), "kept": strconv.Itoa(im.Kept)}))
	if err := audit.RecordAll(c.ctx, c.tx, audit.Person(c.principal.PersonID), events); err != nil {
		return roster.Roster{}, err
	}
	return r, nil
}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index acc38d6..cfc7dca 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -49,6 +49,8 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}", access: member, handle: getRoster},
 	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/shifts", access: permitted, perm: rbac.ManageRoster,
 		body: bodyOf[shiftChangeBody], handle: addShift},
+	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/import", access: permitted, perm: rbac.ManageRoster,
+		body: bodyOf[rosterImportBody], maxBody: maxImportBytes, handle: importRoster},
 	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
 		handle: changeShift},
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
```

Create `src/server/internal/roster/import.go`:

```go
package roster

// Import is what writing a file's shifts into a roster does: the file is
// the roster, so a shift the file names that the roster already has is
// kept, one it does not have is added, and one the roster has that the file
// does not name is removed, except a protected one.
type Import struct {
	// Add are the indexes, into the file's shifts, of those to add, in
	// order.
	Add []int
	// Kept counts the file's shifts the roster already has.
	Kept int
	// Remove are the roster's shifts the file no longer names.
	Remove []Shift
	// Overlaps are the indexes of the file's shifts left out because they
	// share a moment with another shift of their holder (AC-13).
	Overlaps []int
	// Protected are the roster's shifts the file would remove or change
	// that stay as they are: a traded shift and a vacancy (AC-16).
	Protected []Shift
}

// Protected reports whether an import must leave s as it is: a shift a
// trade or reassignment gave to someone else, or one with no holder
// (AC-16).
func (s Shift) Protected() bool { return s.Traded || s.HolderID == "" }

// sameSlot reports whether the roster's shift s is the file's shift w: the
// same date and type, given to the same person by the roster. A kept
// shift keeps its stored times and minimum rank.
func sameSlot(s Shift, w NewShift) bool {
	return s.Date == w.Date && s.TypeID == w.TypeID && s.RosteredHolderID != "" && s.RosteredHolderID == w.HolderID
}

// PlanImport works out what writing wanted, the shifts a file asks for in
// its order, into a roster whose shifts are current does. others are the
// shifts of the same people in other rosters around the month. A shift of
// the file the roster has is kept; a protected shift the file does not name
// stays, and is reported; any other shift the file does not name is
// removed. A new shift of the file that shares a moment with a shift that
// stays, with one in another roster or with an earlier shift of the file is
// left out and reported.
func PlanImport(current []Shift, wanted []NewShift, others []Shift) Import {
	var im Import
	matched := make([]bool, len(current))
	kept := make([]bool, len(wanted))
	for i, w := range wanted {
		for j, s := range current {
			if !matched[j] && sameSlot(s, w) {
				matched[j], kept[i] = true, true
				im.Kept++
				break
			}
		}
	}
	busy := append([]Shift(nil), others...)
	for j, s := range current {
		switch {
		case matched[j]:
			busy = append(busy, s)
		case s.Protected():
			im.Protected = append(im.Protected, s)
			busy = append(busy, s)
		default:
			im.Remove = append(im.Remove, s)
		}
	}
	for i, w := range wanted {
		if kept[i] {
			continue
		}
		if _, ok := FirstOverlap(busy, w, ""); ok {
			im.Overlaps = append(im.Overlaps, i)
			continue
		}
		im.Add = append(im.Add, i)
		busy = append(busy, Shift{HolderID: w.HolderID, StartsAt: w.StartsAt, EndsAt: w.EndsAt})
	}
	return im
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index d90be3a..aa6414d 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -208,6 +208,7 @@
     "shift_type_not_here": "This shift type does not apply at this unit.",
     "shift_overlap": "This shift overlaps another shift of the same person.",
     "roster_changed": "The roster changed since you opened it. Reload it and try again.",
+    "roster_header_invalid": "The first row must number the month’s days from 1 in C1 to its last day, with nothing after; {{column}}1 is not right. Download the month’s template to start from.",
     "name_required": "Please enter a name.",
     "name_invalid": "The name has a character that cannot be used.",
     "import_invalid": "The list has {{count}} problems, so nothing was imported.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 79446e2..c73de4b 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -208,6 +208,7 @@
     "shift_type_not_here": "ประเภทเวรนี้ใช้ที่หน่วยงานนี้ไม่ได้",
     "shift_overlap": "เวรนี้ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
     "roster_changed": "ตารางเวรนี้เปลี่ยนไปหลังจากที่คุณเปิดดู โหลดใหม่แล้วลองอีกครั้ง",
+    "roster_header_invalid": "แถวแรกต้องเป็นเลขวันของเดือน เริ่มจาก 1 ที่ C1 จนถึงวันสุดท้าย และไม่มีอะไรต่อท้าย แต่ {{column}}1 ไม่ถูกต้อง ดาวน์โหลดแม่แบบของเดือนนี้เพื่อเริ่มใหม่",
     "name_required": "โปรดใส่ชื่อ",
     "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
     "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/roster/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/roster_import.go \
  src/server/internal/httpapi/roster_import_test.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/roster/import.go \
  src/server/internal/roster/import_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: import a roster with a preview"
```

---

### Task 6: Download the roster template (AC-13 in part)

`GET /units/{id}/rosters/{month}/template` (`roster.manage` at the unit)
answers `{"fileName": "Ward 5A 2026-11.xlsx", "file": "<base64>"}`.

- **Contents:** a `Roster` sheet with Task 3's header and a row per active
  member of the unit, by staff ID (written as text, so leading zeros stay),
  filled with the codes of the roster's shifts under the person the roster
  gave each to, so a traded shift is recognised when the file comes back
  (AC-16); and a `Codes` sheet listing the codes that apply at the unit.
  Importing the template unchanged changes nothing.
- **Written after the transaction:** the handler reads what it needs, then
  `call.after` builds the workbook holding no connection.
- The file name drops characters a file name cannot hold.

**Files:**
- Create: `src/server/internal/rosterimport/template.go`
- Modify: `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/roster_import.go`, `src/server/internal/httpapi/routes.go`
- Test: `src/server/internal/httpapi/roster_import_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/server/internal/rosterimport/template_test.go`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/httpapi/roster_import_test.go`:

```diff
diff --git a/src/server/internal/httpapi/roster_import_test.go b/src/server/internal/httpapi/roster_import_test.go
index 08e2851..abc1499 100644
--- a/src/server/internal/httpapi/roster_import_test.go
+++ b/src/server/internal/httpapi/roster_import_test.go
@@ -252,3 +252,44 @@ func TestAC58AnotherOrganisationsRosterCannotBeImported(t *testing.T) {
 		t.Errorf("their roster = %+v, want none", got)
 	}
 }
+
+// AC-13: the template lists the ward's active members with the roster's
+// codes, and comes back as the roster it was written from, a traded shift
+// under the person the roster gave it to (AC-16).
+func TestAC13TheTemplateComesBackAsTheRoster(t *testing.T) {
+	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
+	empty := decodeBody[templateBody](t, r.manager.mustDo(http.MethodGet, r.rosterPath(r.ward.ID)+"/template", nil, http.StatusOK))
+	if empty.FileName != "Ward 5A "+r.month.String()+".xlsx" {
+		t.Errorf("fileName = %q", empty.FileName)
+	}
+	t.Run("AC-13/an empty month's template lists the ward's members and nothing to import", func(t *testing.T) {
+		got := r.importRoster(t, r.manager, empty.File, false, 0)
+		if got.AddedCount != 0 || got.ProblemCount != 0 {
+			t.Errorf("preview = %+v", got)
+		}
+		book, err := excelize.OpenReader(bytes.NewReader(empty.File))
+		if err != nil {
+			t.Fatal(err)
+		}
+		defer book.Close()
+		rows, err := book.GetRows("Roster")
+		if err != nil || len(rows) != 8 || rows[1][0] != "N0001" || rows[1][1] != "Ann" {
+			t.Errorf("rows = %q, %v; want a header and the ward's seven active members", rows, err)
+		}
+	})
+	first := r.importRoster(t, r.manager, rosterFile(t, r.month.Days(),
+		rosterLine{"N0001", map[int]string{1: "ช", 2: "ช ด"}},
+		rosterLine{"N0002", map[int]string{3: "ด"}},
+	), true, 0)
+	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
+		_, err := tx.Exec(context.Background(), `UPDATE shifts SET holder_id = $1, traded_at = now()
+			WHERE holder_id = $2 AND shift_date = $3::date`, r.cat.ID, r.ann.ID, r.month.Date(1))
+		return err
+	})
+	tmpl := decodeBody[templateBody](t, r.manager.mustDo(http.MethodGet, r.rosterPath(r.ward.ID)+"/template", nil, http.StatusOK))
+	got := r.importRoster(t, r.manager, tmpl.File, false, 0)
+	if got.Kept != 4 || got.AddedCount != 0 || got.RemovedCount != 0 || got.ProblemCount != 0 || len(got.Conflicts) != 0 ||
+		got.Revision != first.Revision {
+		t.Errorf("the template imported again = %+v, want everything kept", got)
+	}
+}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 3f08d54..82e52c3 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -449,6 +449,8 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 			case "POST /units/{id}/rosters/{month}/import":
 				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
 				body = `{"file":"","apply":false,"revision":0}`
+			case "GET /units/{id}/rosters/{month}/template":
+				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
 			case "POST /rosters/{id}/publish":
 				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
 			default:
```

Create `src/server/internal/rosterimport/template_test.go`:

```go
package rosterimport_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
)

// AC-13: the template for a month reads back as the roster it was written
// from, with staff IDs as typed, and lists the codes on a second sheet.
func TestAC13TheTemplateReadsBackAsItsRoster(t *testing.T) {
	for _, m := range []roster.Month{november, {Year: 2027, Month: time.February}} {
		t.Run("AC-13/"+m.String(), func(t *testing.T) {
			ann := rosterimport.TemplateRow{StaffID: "0012", Name: "Ann"}
			ann.Days[0], ann.Days[m.Days()-1] = []string{"ช"}, []string{"ช", "บ"}
			file, err := rosterimport.Template(m, []rosterimport.TemplateRow{ann, {StaffID: "N002", Name: "Ben"}},
				[]rosterimport.Code{{Code: "ด", Label: "Night", Track: "Nursing", Start: 20 * 60, Length: 12 * 60}})
			if err != nil {
				t.Fatal(err)
			}
			f, err := rosterimport.Read(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			rows, err := f.For(m)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 2 || rows[0].StaffID != "0012" || rows[0].StaffIDNotAnID || rows[0].Days[0] != "ช" ||
				rows[0].Days[m.Days()-1] != "ช บ" || rows[1].StaffID != "N002" || rows[1].Days != ([31]string{}) {
				t.Errorf("rows = %+v", rows)
			}
			book, err := excelize.OpenReader(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			codes, err := book.GetRows("Codes")
			if err != nil || len(codes) != 2 || codes[1][0] != "ด" || codes[1][3] != "20:00" || codes[1][4] != "08:00" {
				t.Errorf("codes = %q, %v", codes, err)
			}
		})
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 ./internal/rosterimport/ ./internal/httpapi/`

Expected: FAIL; `rosterimport.Template` and `templateBody` do not exist
yet.

- [ ] **Step 3: Implement**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 0208abf..12f2d54 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -540,6 +540,25 @@
         }
       }
     },
+    "/units/{id}/rosters/{month}/template": {
+      "get": {
+        "operationId": "rosterTemplate",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "The template of a unit's roster for a month (AC-13): an .xlsx file with the header the import reads, a row for each active member of the unit filled in with the roster's codes, by whom the roster gave each shift to, and a second sheet of the codes that apply at the unit. Importing it unchanged changes nothing. Needs roster.manage at the unit.",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "month", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" } }
+        ],
+        "responses": {
+          "200": { "description": "The template", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RosterTemplate" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/shifts/{id}": {
       "put": {
         "operationId": "changeShift",
@@ -1123,6 +1142,14 @@
           "conflicts": { "type": "array", "description": "Traded shifts and vacancies the file would change, which stay as they are (AC-16)", "items": { "$ref": "#/components/schemas/Shift" } }
         }
       },
+      "RosterTemplate": {
+        "type": "object",
+        "required": ["fileName", "file"],
+        "properties": {
+          "fileName": { "type": "string" },
+          "file": { "type": "string", "format": "byte", "description": "The .xlsx file, in base64" }
+        }
+      },
       "StartLineLink": {
         "type": "object",
         "required": ["consent"],
```

Change `src/server/internal/httpapi/roster_import.go`:

```diff
diff --git a/src/server/internal/httpapi/roster_import.go b/src/server/internal/httpapi/roster_import.go
index c8708e4..75ea7b1 100644
--- a/src/server/internal/httpapi/roster_import.go
+++ b/src/server/internal/httpapi/roster_import.go
@@ -14,6 +14,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
+	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
 // rosterImportBody is a roster file to preview, or to apply.
@@ -270,3 +271,114 @@ func (c *call) writeImport(unitID string, m roster.Month, im roster.Import, shif
 	}
 	return r, nil
 }
+
+// templateBody is a roster template: its file name and the .xlsx file, in
+// base64.
+type templateBody struct {
+	FileName string `json:"fileName"`
+	File     []byte `json:"file"`
+}
+
+// rosterTemplate answers the template for a unit's roster for a month
+// (AC-13): a row for each active member of the unit, by staff ID, filled
+// in with the codes of the shifts the roster gives them, and the codes
+// that apply at the unit. Importing it unchanged changes nothing. It needs
+// roster.manage at the unit. The workbook is written once the transaction
+// has ended.
+func rosterTemplate(c *call) (int, any, error) {
+	unitID := strings.ToLower(c.r.PathValue("id"))
+	if err := c.authorize(unitID); err != nil {
+		return 0, nil, err
+	}
+	m, err := roster.ParseMonth(c.r.PathValue("month"))
+	if err != nil {
+		return 0, nil, err
+	}
+	tree, err := c.loadTree()
+	if err != nil {
+		return 0, nil, err
+	}
+	members, err := people.Members(c.ctx, c.tx, unitID)
+	if err != nil {
+		return 0, nil, err
+	}
+	types, err := shifttype.List(c.ctx, c.tx)
+	if err != nil {
+		return 0, nil, err
+	}
+	tracks, err := track.List(c.ctx, c.tx)
+	if err != nil {
+		return 0, nil, err
+	}
+	var shifts []roster.Shift
+	r, err := roster.Find(c.ctx, c.tx, unitID, m)
+	switch {
+	case errors.Is(err, roster.ErrNoRoster):
+	case err != nil:
+		return 0, nil, err
+	default:
+		if shifts, err = roster.Shifts(c.ctx, c.tx, r.ID); err != nil {
+			return 0, nil, err
+		}
+	}
+	codeOf := make(map[string]string, len(types))
+	for _, t := range types {
+		codeOf[t.ID] = t.Code
+	}
+	rowOf := map[string]int{}
+	var rows []rosterimport.TemplateRow
+	for _, p := range members {
+		if p.Active {
+			rowOf[p.ID] = len(rows)
+			rows = append(rows, rosterimport.TemplateRow{StaffID: p.StaffID, Name: p.Name})
+		}
+	}
+	// A shift is written under whoever the roster gave it to, so that a
+	// traded one is recognised when the file comes back (AC-16).
+	for _, s := range shifts {
+		i, ok := rowOf[s.RosteredHolderID]
+		if !ok {
+			continue
+		}
+		d, err := m.Day(s.Date)
+		if err != nil {
+			return 0, nil, err
+		}
+		rows[i].Days[d-1] = append(rows[i].Days[d-1], codeOf[s.TypeID])
+	}
+	trackName := make(map[string]string, len(tracks))
+	for _, t := range tracks {
+		trackName[t.ID] = t.Name
+	}
+	var codes []rosterimport.Code
+	for _, t := range types {
+		if t.UnitID != "" {
+			if inside, err := tree.Contains(t.UnitID, unitID); err != nil || !inside {
+				continue
+			}
+		}
+		codes = append(codes, rosterimport.Code{Code: t.Code, Label: t.Label, Track: trackName[t.TrackID], Start: t.Start, Length: t.Length})
+	}
+	u, _ := tree.Unit(unitID)
+	name := templateFileName(u.Name, m)
+	c.after = func() (int, any, error) {
+		file, err := rosterimport.Template(m, rows, codes)
+		if err != nil {
+			return 0, nil, err
+		}
+		return http.StatusOK, templateBody{FileName: name, File: file}, nil
+	}
+	return http.StatusOK, nil, nil
+}
+
+// templateFileName is the name a template of unit unitName's roster for
+// month m is saved as, with no character a file name cannot hold.
+func templateFileName(unitName string, m roster.Month) string {
+	clean := strings.Map(func(r rune) rune {
+		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
+			return '-'
+		}
+		return r
+	}, unitName)
+	return strings.TrimSpace(clean+" "+m.String()) + ".xlsx"
+}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index cfc7dca..ad4c5be 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -51,6 +51,8 @@ var routes = []route{
 		body: bodyOf[shiftChangeBody], handle: addShift},
 	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/import", access: permitted, perm: rbac.ManageRoster,
 		body: bodyOf[rosterImportBody], maxBody: maxImportBytes, handle: importRoster},
+	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/template", access: permitted, perm: rbac.ManageRoster,
+		handle: rosterTemplate},
 	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
 		handle: changeShift},
 	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
```

Create `src/server/internal/rosterimport/template.go`:

```go
package rosterimport

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// TemplateRow is one person's row of a template: who they are, and the
// codes of the shifts the roster gives them, by day from 1.
type TemplateRow struct {
	StaffID string
	Name    string
	Days    [maxDays][]string
}

// Code is a shift code the template lists on its second sheet, for the
// people filling it in.
type Code struct {
	Code, Label, Track string
	Start, Length      int
}

// Template returns an .xlsx roster for month m that Read reads back as it
// is: its first sheet has the header Read expects and one row per row of
// rows, with each day's codes between spaces, and its second sheet lists
// codes. Staff IDs are written as text, so that leading zeros stay.
func Template(m roster.Month, rows []TemplateRow, codes []Code) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Roster"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= m.Days(); d++ {
		header = append(header, d)
	}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	for i, r := range rows {
		line := []any{r.StaffID, r.Name}
		for d := range m.Days() {
			line = append(line, strings.Join(r.Days[d], " "))
		}
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &line); err != nil {
			return nil, fmt.Errorf("write template: %w", err)
		}
	}
	last, _ := excelize.ColumnNumberToName(firstDayColumn - 1 + m.Days()) // in range
	if err := f.SetColWidth(sheet, "B", "B", 24); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	if err := f.SetColWidth(sheet, "C", last, 5); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 2, YSplit: 1, TopLeftCell: "C2", ActivePane: "bottomRight"}); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	const codesSheet = "Codes"
	if _, err := f.NewSheet(codesSheet); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	all := [][]any{{"Code", "Shift", "Track", "Starts", "Ends"}}
	for _, c := range codes {
		all = append(all, []any{c.Code, c.Label, c.Track, shifttype.Clock(c.Start), shifttype.Clock((c.Start + c.Length) % (24 * 60))})
	}
	for i, r := range all {
		if err := f.SetSheetRow(codesSheet, fmt.Sprintf("A%d", i+1), &r); err != nil {
			return nil, fmt.Errorf("write template: %w", err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		return nil, fmt.Errorf("write template: %w", err)
	}
	return b.Bytes(), nil
}
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./internal/rosterimport/ ./internal/httpapi/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm gen:api && pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/roster_import.go \
  src/server/internal/httpapi/roster_import_test.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/rosterimport/template.go \
  src/server/internal/rosterimport/template_test.go \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: download the roster template"
```

---

### Task 7: Open a unit's roster in the browser (AC-14, AC-57 in part)

`/roster?unit=…&month=YYYY-MM`, linked from home.

- **URL state through nuqs**, as the TypeScript standards ask once a screen
  needs it: `Providers` wraps the app in nuqs's Next adapter. In tests the
  setup file swaps that adapter for nuqs's testing adapter, seeded from
  and moving the `next/navigation` stand-in, so `location()` shows each
  change and the screen re-renders with it.
- **Defaults:** the person's home unit (the session gains `units`, the
  units they are a member of, home first) and the month it is now in the
  organisation's time zone. A unit picker lists the units whose rosters
  the person sees: their memberships and anything under a `roster.view` or
  `roster.manage` grant.
- **The screen:** the status (not published yet; Draft; published at), the
  person's own shifts with their times, and the unit's month as a grid, a
  row per person and a column per day. The grid scrolls sideways in its own
  focusable region, so the page fits 360 px (AC-12); `Frame` lets `/roster`
  use the wide layout, as `/admin` does.
- **AC-57 and AC-11:** `src/i18n/format.ts` formats every time with the
  roster's `timeZone`, never the browser's, and dates with Intl's Thai
  calendar, which shows Buddhist-era years. Tests show one instant in three
  zones and a Tokyo roster in Thai.

**Files:**
- Create: `src/web/app/(member)/roster/page.tsx`, `src/web/src/api/roster.ts`, `src/web/src/i18n/format.ts`, `src/web/src/screens/RosterScreen.tsx`
- Modify: `src/server/internal/httpapi/openapi.json`, `src/server/internal/httpapi/routes.go`, `src/web/package.json`, `src/web/src/components/Frame.tsx`, `src/web/src/components/Providers.tsx`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/HomeScreen.tsx`
- Test: `src/server/internal/httpapi/rosters_test.go`, `src/web/src/i18n/format.test.ts`, `src/web/src/screens/HomeScreen.test.tsx`, `src/web/src/screens/RosterScreen.test.tsx`, `src/web/src/test/navigation.ts`, `src/web/src/test/roster.ts`, `src/web/src/test/session.ts`, `src/web/src/test/setup.ts`
- Regenerate: `src/web/src/api/schema.ts` (`pnpm gen:api`)
- Lock file: `src/web/pnpm-lock.yaml`, written by `pnpm add` in Step 1

- [ ] **Step 1: Add nuqs**

Run in `src/web`: `pnpm add nuqs@2.10.2`. It writes `pnpm-lock.yaml` and makes
this change, and only this one, to `package.json`:

Change `src/web/package.json`:

```diff
diff --git a/src/web/package.json b/src/web/package.json
index e1e84e3..0f7f83e 100644
--- a/src/web/package.json
+++ b/src/web/package.json
@@ -23,6 +23,7 @@
     "@tanstack/react-query": "5.104.1",
     "i18next": "26.4.2",
     "next": "16.4.0",
+    "nuqs": "2.10.2",
     "openapi-fetch": "0.17.0",
     "react": "19.3.0",
     "react-dom": "19.3.0",
```

- [ ] **Step 2: Write the failing tests**

Change `src/server/internal/httpapi/rosters_test.go`:

```diff
diff --git a/src/server/internal/httpapi/rosters_test.go b/src/server/internal/httpapi/rosters_test.go
index 056f863..441cb68 100644
--- a/src/server/internal/httpapi/rosters_test.go
+++ b/src/server/internal/httpapi/rosters_test.go
@@ -247,3 +247,16 @@ func TestAC58AnotherOrganisationsRostersReadAsMissing(t *testing.T) {
 		t.Errorf("their roster = %+v, want it untouched", got)
 	}
 }
+
+// AC-14: the session names the units whose rosters the person sees as a
+// member, home first, so the app opens their roster.
+func TestAC14TheSessionNamesThePersonsUnits(t *testing.T) {
+	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
+	testdb.InOrg(t, r.pool, r.org.ID, func(tx pgx.Tx) error {
+		return people.AddSecondary(context.Background(), tx, r.cat.ID, r.surgery.ID)
+	})
+	got := decodeBody[sessionBody](t, r.signedIn(t, r.cat).mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK))
+	if len(got.Units) != 2 || got.Units[0] != r.ward.ID || got.Units[1] != r.surgery.ID {
+		t.Errorf("units = %v, want Ward 5A, then Surgery", got.Units)
+	}
+}
```

Create `src/web/src/i18n/format.test.ts`:

```ts
import {
  addMonths,
  dateOf,
  daysIn,
  formatDate,
  formatInstant,
  formatMonth,
  formatTime,
  isMonth,
  monthAt,
} from './format';

describe('AC-57 times in the organisation’s time zone', () => {
  // One instant: 20:00 in Bangkok is 22:00 in Tokyo and 13:00 in London.
  const instant = '2026-11-30T20:00:00+07:00';

  it.each([
    ['Asia/Bangkok', '20:00'],
    ['Asia/Tokyo', '22:00'],
    ['Europe/London', '13:00'],
  ])('shows an instant in %s as %s, whatever the browser’s zone', (zone, want) => {
    expect(formatTime(instant, zone, 'en')).toBe(want);
    expect(formatTime(instant, zone, 'th')).toBe(want);
  });

  it('a night shift that crosses midnight ends on the next day', () => {
    expect(formatInstant('2026-12-01T08:00:00+07:00', 'Asia/Bangkok', 'en')).toBe(
      'Dec 1, 2026, 08:00',
    );
  });

  it('takes the month from the organisation’s zone at a month’s turn', () => {
    // 18:00 UTC on 31 October is 1 November in Bangkok.
    const turn = new Date(Date.UTC(2026, 9, 31, 18));
    expect(monthAt(turn, 'Asia/Bangkok')).toBe('2026-11');
    expect(monthAt(turn, 'Europe/London')).toBe('2026-10');
  });
});

describe('AC-11 months and dates in Thai and English', () => {
  it('shows Buddhist-era years in Thai', () => {
    expect(formatMonth('2026-11', 'th')).toBe('พฤศจิกายน 2569');
    expect(formatMonth('2026-11', 'en')).toBe('November 2026');
    expect(formatDate('2026-11-01', 'th')).toBe('อา. 1 พ.ย. 2569');
    expect(formatDate('2026-11-01', 'en')).toBe('Sun, Nov 1, 2026');
  });

  it('counts months and their days', () => {
    expect(addMonths('2026-12', 1)).toBe('2027-01');
    expect(addMonths('2026-01', -1)).toBe('2025-12');
    expect(daysIn('2028-02')).toBe(29);
    expect(daysIn('2026-11')).toBe(30);
    expect(dateOf('2026-11', 3)).toBe('2026-11-03');
    expect(['2026-11', '2026-13', '1999-12', '2026-1', ''].map(isMonth)).toEqual([
      true,
      false,
      false,
      false,
      false,
    ]);
  });
});
```

Change `src/web/src/screens/HomeScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.test.tsx b/src/web/src/screens/HomeScreen.test.tsx
index a47316c..cbe34db 100644
--- a/src/web/src/screens/HomeScreen.test.tsx
+++ b/src/web/src/screens/HomeScreen.test.tsx
@@ -16,6 +16,15 @@ describe('the home screen', () => {
     expect(await screen.findByText('ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา')).toBeInTheDocument();
   });
 
+  it('AC-14 leads the person to their roster', async () => {
+    serve({ 'GET /api/v1/session': () => json(session()) });
+    renderAt(<HomeScreen />, '/');
+    expect(await screen.findByRole('link', { name: 'ตารางเวร' })).toHaveAttribute(
+      'href',
+      '/roster',
+    );
+  });
+
   it('signs out', async () => {
     const seen = serve({
       'GET /api/v1/session': () => json(session()),
```

Create `src/web/src/screens/RosterScreen.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { addMonths, monthAt } from '../i18n/format';
import { medicine, morning, root, units, ward } from '../test/admin';
import { json, type Reply } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { RosterScreen } from './RosterScreen';

// open serves the roster screen's data, with the person a member of Ward 5,
// and the given replies.
function open(replies: Record<string, Reply>, who = session({ units: [ward.id] })) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(who),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...replies,
  });
}

describe('AC-14 the roster of a unit', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('shows a member their shifts with their times, then the unit’s month', async () => {
    open({ [`GET ${rosterPath()}`]: () => json(roster()) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    expect(
      within(mine)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(['Sun, Nov 1, 2026 · ด Night · 20:00–08:00']);
    expect(screen.getByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
    expect(screen.getByText(/^Published Oct 20, 2026, 10:00/)).toBeInTheDocument();
    const grid = screen.getByRole('region', { name: 'The unit’s month' });
    const rows = within(grid).getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(within(rows[1] as HTMLElement).getAllByRole('cell')[0]).toHaveTextContent('ด');
    expect(within(rows[2] as HTMLElement).getByRole('rowheader')).toHaveTextContent('Ann');
    expect(within(rows[2] as HTMLElement).getAllByRole('cell')[1]).toHaveTextContent('ช');
  });

  it('says when the month’s roster is not published yet', async () => {
    open({
      [`GET ${rosterPath()}`]: () => json(roster({ status: 'none', people: [], shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(
      await screen.findByText('This month’s roster is not published yet.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
  });

  it('opens the month it is now at the hospital, and moves a month at a time', async () => {
    const now = monthAt(new Date(), 'Asia/Bangkok');
    const next = addMonths(now, 1);
    const seen = open({
      [`GET ${rosterPath(now)}`]: () => json(roster({ month: now, shifts: [] })),
      [`GET ${rosterPath(next)}`]: () => json(roster({ month: next, shifts: [] })),
    });
    renderAt(<RosterScreen />, '/roster');
    await screen.findByRole('region');
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath(next));
    });
    expect(location()).toBe(`/roster?month=${next}`);
  });

  it('offers the units whose rosters the person sees', async () => {
    const seen = open(
      {
        [`GET ${rosterPath()}`]: () => json(roster()),
        [`GET ${rosterPath(month, medicine.id)}`]: () =>
          json(roster({ unitId: medicine.id, people: [], shifts: [] })),
      },
      session({
        units: [ward.id],
        grants: [{ unitId: medicine.id, permissions: ['roster.view'] }],
      }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const pick = await screen.findByLabelText('Unit');
    expect(
      within(pick)
        .getAllByRole('option')
        .map((o) => o.getAttribute('value')),
    ).toEqual([medicine.id, ward.id]);
    expect(within(pick).queryByRole('option', { name: root.name })).not.toBeInTheDocument();
    await userEvent.selectOptions(pick, medicine.id);
    await waitFor(() => {
      expect(seen.map((r) => r.path)).toContain(rosterPath(month, medicine.id));
    });
    expect(location()).toBe(`/roster?month=${month}&unit=${medicine.id}`);
  });
});

describe('AC-57 roster times in the organisation’s time zone', () => {
  it('shows a Tokyo hospital’s night from 20:00 to 08:00, in Thai with a Buddhist-era date', async () => {
    open({
      [`GET ${rosterPath()}`]: () =>
        json(
          roster({
            timeZone: 'Asia/Tokyo',
            shifts: [shift('00000000-0000-4000-8000-000000000051', me.id, night, 30, '+09:00')],
          }),
        ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const mine = await screen.findByRole('list');
    expect(mine).toHaveTextContent('จ. 30 พ.ย. 2569 · ด Night · 20:00–08:00');
    expect(screen.getByRole('heading', { name: 'พฤศจิกายน 2569' })).toBeInTheDocument();
  });
});
```

Change `src/web/src/test/navigation.ts`:

```diff
diff --git a/src/web/src/test/navigation.ts b/src/web/src/test/navigation.ts
index e8e3874..3124efa 100644
--- a/src/web/src/test/navigation.ts
+++ b/src/web/src/test/navigation.ts
@@ -1,3 +1,5 @@
+import { NuqsTestingAdapter } from 'nuqs/adapters/testing';
+import { createElement, type ReactNode } from 'react';
 import { vi } from 'vitest';
 
 // The tests' stand-in for next/navigation, which works only inside a Next
@@ -36,3 +38,18 @@ export const nextNavigation = {
   usePathname: () => current.pathname,
   useSearchParams: () => new URLSearchParams(current.search),
 };
+
+// nuqsNextApp stands in for nuqs's Next adapter: the query string starts as
+// the location's, and an update moves the location, so location() shows it
+// and a later render reads it.
+export const nuqsNextApp = {
+  NuqsAdapter: ({ children }: { children: ReactNode }) =>
+    createElement(NuqsTestingAdapter, {
+      searchParams: current.search,
+      hasMemory: true,
+      onUrlUpdate: ({ queryString }) => {
+        goTo(current.pathname + queryString);
+      },
+      children,
+    }),
+};
```

Create `src/web/src/test/roster.ts`:

```ts
import type { Roster, Shift } from '../api/roster';
import { morning, nursing, ward } from './admin';
import { session } from './session';

// The roster screens' fixture: Ward 5's November 2026, with the signed-in
// person of session() and Ann, an evening type and a night type besides
// the morning one. Its month is fixed, and given in the URL: no test reads
// the clock but the one that checks the default month.
export const month = '2026-11';
export const me = session().person;
export const ann = {
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N0001',
  name: 'Ann',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  member: true,
};
export const night = {
  ...morning,
  id: '00000000-0000-4000-8000-000000000021',
  code: 'ด',
  label: 'Night',
  start: '20:00',
  lengthMinutes: 720,
};

// shift is a shift of type at offset hours, on day of the month.
export function shift(
  id: string,
  holderId: string,
  type: { id?: string; start: string; lengthMinutes: number },
  day: number,
  offset = '+07:00',
): Shift {
  const date = `${month}-${String(day).padStart(2, '0')}`;
  const startsAt = new Date(`${date}T${type.start}:00${offset}`);
  const endsAt = new Date(startsAt.getTime() + type.lengthMinutes * 60_000);
  return {
    id,
    date,
    shiftTypeId: type.id ?? '',
    holderId,
    minRankId: ann.rankId,
    startsAt: `${date}T${type.start}:00${offset}`,
    endsAt: iso(endsAt, offset),
    traded: false,
  };
}

// iso writes instant at as the API does, with the offset offset.
function iso(at: Date, offset: string): string {
  const sign = offset.startsWith('-') ? -1 : 1;
  const [h, m] = offset.slice(1).split(':').map(Number);
  const local = new Date(at.getTime() + sign * ((h ?? 0) * 60 + (m ?? 0)) * 60_000);
  return local.toISOString().slice(0, 19) + offset;
}

// roster is Ward 5's published November: the person's night on the 1st and
// Ann's morning on the 2nd, changed by overrides.
export function roster(overrides: Partial<Roster> = {}): Roster {
  return {
    id: '00000000-0000-4000-8000-000000000040',
    unitId: ward.id,
    month,
    status: 'published',
    revision: 3,
    publishedAt: '2026-10-20T03:00:00Z',
    timeZone: 'Asia/Bangkok',
    canManage: false,
    people: [
      {
        id: me.id,
        staffId: me.staffId,
        name: me.name,
        trackId: nursing.id,
        rankId: ann.rankId,
        member: true,
      },
      ann,
    ],
    shifts: [
      shift('00000000-0000-4000-8000-000000000051', me.id, night, 1),
      shift('00000000-0000-4000-8000-000000000052', ann.id, morning, 2),
    ],
    ...overrides,
  };
}

// rosterPath is the API path of unit unitId's roster for month m.
export function rosterPath(m = month, unitId = ward.id): string {
  return `/api/v1/units/${unitId}/rosters/${m}`;
}
```

Change `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index 9dbe12e..3880d28 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -9,6 +9,7 @@ export function session(overrides: Partial<Session> = {}): Session {
     passwordSet: true,
     lineLinked: false,
     grants: [],
+    units: [],
     ...overrides,
   };
 }
```

Change `src/web/src/test/setup.ts`:

```diff
diff --git a/src/web/src/test/setup.ts b/src/web/src/test/setup.ts
index e745f07..f22ed38 100644
--- a/src/web/src/test/setup.ts
+++ b/src/web/src/test/setup.ts
@@ -6,6 +6,8 @@ import { resetNavigation } from './navigation';
 
 // Next's router exists only inside a Next app; tests use the stand-in.
 vi.mock('next/navigation', async () => (await import('./navigation')).nextNavigation);
+// nuqs reads and moves the same stand-in location.
+vi.mock('nuqs/adapters/next/app', async () => (await import('./navigation')).nuqsNextApp);
 
 beforeEach(() => {
   setLanguage('th'); // every test starts in the default language
```

- [ ] **Step 3: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/i18n/format.test.ts src/screens/RosterScreen.test.tsx src/screens/HomeScreen.test.tsx`;
in `src/server`: `go test -count=1 -run TestAC14TheSessionNamesThePersonsUnits ./internal/httpapi/`

Expected: FAIL; `format.ts`, `RosterScreen` and the test fixtures'
imports do not exist, and the session has no `units`.

- [ ] **Step 4: Implement**

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 12f2d54..a1ef904 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -729,12 +729,13 @@
       },
       "Session": {
         "type": "object",
-        "required": ["person", "passwordSet", "lineLinked", "grants"],
+        "required": ["person", "passwordSet", "lineLinked", "grants", "units"],
         "properties": {
           "person": { "$ref": "#/components/schemas/Person" },
           "passwordSet": { "type": "boolean" },
           "lineLinked": { "type": "boolean", "description": "False until the person links LINE; the app then asks them to (AC-09)" },
-          "grants": { "type": "array", "items": { "$ref": "#/components/schemas/Grant" } }
+          "grants": { "type": "array", "items": { "$ref": "#/components/schemas/Grant" } },
+          "units": { "type": "array", "description": "The units the person is a member of, home first, whose rosters they see (AC-14)", "items": { "type": "string", "format": "uuid" } }
         }
       },
       "SignIn": {
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index ad4c5be..b6b3cf2 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -7,6 +7,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
 
@@ -98,6 +99,9 @@ type sessionBody struct {
 	// them to (AC-09).
 	LineLinked bool        `json:"lineLinked"`
 	Grants     []grantBody `json:"grants"`
+	// Units are the units the person is a member of, home first, whose
+	// rosters they see (AC-14).
+	Units []string `json:"units"`
 }
 
 type personBody struct {
@@ -121,11 +125,16 @@ func (c *call) session(p auth.Principal) (sessionBody, error) {
 	if err != nil {
 		return sessionBody{}, err
 	}
+	me, err := people.Get(c.ctx, c.tx, p.PersonID)
+	if err != nil {
+		return sessionBody{}, err
+	}
 	b := sessionBody{
 		Person:      personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
 		PasswordSet: p.PasswordSet,
 		LineLinked:  linked,
 		Grants:      make([]grantBody, 0, len(grants)),
+		Units:       append([]string{me.HomeUnitID}, me.SecondaryUnitIDs...),
 	}
 	for _, g := range grants {
 		b.Grants = append(b.Grants, grantBody{UnitID: g.UnitID, Permissions: g.Permissions})
```

Create `src/web/app/(member)/roster/page.tsx`:

```tsx
import { RosterScreen } from '../../../src/screens/RosterScreen';

export default function RosterPage() {
  return <RosterScreen />;
}
```

Create `src/web/src/api/roster.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { isMonth } from '../i18n/format';
import type { Unit } from './admin';
import { api, unwrap, type Session } from './client';
import type { components } from './schema';

export type Roster = components['schemas']['Roster'];
export type RosterPerson = components['schemas']['RosterPerson'];
export type Shift = components['schemas']['Shift'];

// rosterKeys are the query keys of the roster screens' data (Plan 4).
export const rosterKeys = {
  all: ['roster'] as const,
  roster: (unitId: string, month: string) => ['roster', unitId, month] as const,
};

// useRoster is unit unitId's roster for month, YYYY-MM, as the caller may
// see it (AC-14); it waits for both.
export function useRoster(unitId: string, month: string) {
  return useQuery({
    queryKey: rosterKeys.roster(unitId, month),
    queryFn: async () =>
      unwrap(
        await api.GET('/units/{id}/rosters/{month}', { params: { path: { id: unitId, month } } }),
      ),
    enabled: unitId !== '' && isMonth(month),
  });
}

// rosterUnits are the units of units whose rosters session's person sees:
// those they are a member of, and those where a grant of theirs, on the
// unit or one above it, holds roster.view or roster.manage. They keep the
// tree's order.
export function rosterUnits(units: Unit[], session: Session): Unit[] {
  const parentOf = new Map(units.map((u) => [u.id, u.parentId]));
  const granted = new Set(
    session.grants
      .filter(
        (g) => g.permissions.includes('roster.view') || g.permissions.includes('roster.manage'),
      )
      .map((g) => g.unitId),
  );
  const underGrant = (id: string): boolean => {
    for (let at: string | undefined = id; at !== undefined; at = parentOf.get(at)) {
      if (granted.has(at)) {
        return true;
      }
    }
    return false;
  };
  return units.filter((u) => session.units.includes(u.id) || underGrant(u.id));
}
```

Change `src/web/src/components/Frame.tsx`:

```diff
diff --git a/src/web/src/components/Frame.tsx b/src/web/src/components/Frame.tsx
index 43427b8..d6392cf 100644
--- a/src/web/src/components/Frame.tsx
+++ b/src/web/src/components/Frame.tsx
@@ -12,12 +12,13 @@ import { applyDefaultLanguage, languages, setLanguage } from '../i18n';
 // or Vein cannot be reached. At an address no hospital uses, the notice is
 // the whole page. The app speaks the hospital's default language until
 // this browser picks one (AC-08).
-// It fits a 360 px screen (AC-12); the setup screens under /admin, with
-// their tables, may use a wider one.
+// It fits a 360 px screen (AC-12); the setup screens under /admin and the
+// roster, with their tables, may use a wider one.
 export function Frame({ children }: { children: ReactNode }) {
   const { t, i18n } = useTranslation();
   const org = useOrg();
-  const wide = usePathname().startsWith('/admin');
+  const path = usePathname();
+  const wide = path.startsWith('/admin') || path.startsWith('/roster');
   const notFound = org.error instanceof ApiError && org.error.code === 'not_found';
   const notice = org.isError ? (notFound ? 'org.notFound' : 'org.unavailable') : null;
   const defaultLanguage = org.data?.defaultLanguage;
```

Change `src/web/src/components/Providers.tsx`:

```diff
diff --git a/src/web/src/components/Providers.tsx b/src/web/src/components/Providers.tsx
index 6a8d690..160672b 100644
--- a/src/web/src/components/Providers.tsx
+++ b/src/web/src/components/Providers.tsx
@@ -1,16 +1,22 @@
 'use client';
 
 import { QueryClientProvider } from '@tanstack/react-query';
+import { NuqsAdapter } from 'nuqs/adapters/next/app';
 import { useEffect, useState, type ReactNode } from 'react';
 import { newQueryClient } from '../api/queries';
 import { applyStoredLanguage } from '../i18n';
 
-// Providers gives every screen the query cache and, once the page is in the
-// browser, the language this browser chose.
+// Providers gives every screen the query cache, the URL's query string as
+// state through nuqs and, once the page is in the browser, the language
+// this browser chose.
 export function Providers({ children }: { children: ReactNode }) {
   const [client] = useState(newQueryClient);
   useEffect(() => {
     applyStoredLanguage();
   }, []);
-  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
+  return (
+    <NuqsAdapter>
+      <QueryClientProvider client={client}>{children}</QueryClientProvider>
+    </NuqsAdapter>
+  );
 }
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index aa6414d..f4dab5b 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -15,7 +15,8 @@
     "welcome": "Welcome to {{org}}",
     "hello": "Hello, {{name}}",
     "signOut": "Sign out",
-    "admin": "Set up the hospital"
+    "admin": "Set up the hospital",
+    "roster": "Roster"
   },
   "notFound": {
     "title": "Page not found",
@@ -354,5 +355,21 @@
     "lineDisconnectYes": "Yes, disconnect LINE",
     "lineDisconnectNo": "Keep LINE connected",
     "lineDisconnected": "LINE is disconnected."
+  },
+  "roster": {
+    "title": "Roster",
+    "home": "Back to home",
+    "unit": "Unit",
+    "months": "Months",
+    "previous": "Previous month",
+    "next": "Next month",
+    "none": "This month’s roster is not published yet.",
+    "noneManage": "This month has no roster yet. Import one, or add shifts one by one.",
+    "draft": "Draft: only Roster Managers see it until it is published.",
+    "published": "Published {{at}}.",
+    "mine": "My shifts",
+    "myShift": "{{date}} · {{code}} {{label}} · {{start}}–{{end}}",
+    "grid": "The unit’s month",
+    "person": "Person"
   }
 }
```

Create `src/web/src/i18n/format.ts`:

```ts
// Dates and times as the app shows them. A time is always shown in the
// organisation's time zone, which the API names, never the browser's
// (AC-57); Thai shows Buddhist-era years (AC-11), which Intl's Thai calendar
// does on its own. A month is written YYYY-MM, as the API takes it.

const monthPattern = /^(20\d\d)-(0[1-9]|1[0-2])$/;

// isMonth reports whether s is a month the API takes: YYYY-MM, 2000 to
// 2099.
export function isMonth(s: string): boolean {
  return monthPattern.test(s);
}

// partsOf returns month's year and month, from 1; month must be valid.
function partsOf(month: string): [number, number] {
  const m = monthPattern.exec(month);
  if (!m?.[1] || !m[2]) {
    throw new Error(`not a month: ${JSON.stringify(month)}`);
  }
  return [Number(m[1]), Number(m[2])];
}

// monthAt is the month it is at instant now in timeZone.
export function monthAt(now: Date, timeZone: string): string {
  return new Intl.DateTimeFormat('en-CA', { year: 'numeric', month: '2-digit', timeZone }).format(
    now,
  );
}

// addMonths is the month by months after month; by may be negative.
export function addMonths(month: string, by: number): string {
  const [y, m] = partsOf(month);
  const d = new Date(Date.UTC(y, m - 1 + by, 1));
  return `${String(d.getUTCFullYear())}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`;
}

// daysIn is how many days month has.
export function daysIn(month: string): number {
  const [y, m] = partsOf(month);
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

// dateOf is day day of month, YYYY-MM-DD.
export function dateOf(month: string, day: number): string {
  return `${month}-${String(day).padStart(2, '0')}`;
}

// formatMonth is month's name and year in language, such as พฤศจิกายน 2569.
export function formatMonth(month: string, language: string): string {
  const [y, m] = partsOf(month);
  return new Intl.DateTimeFormat(language, {
    year: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

// formatDate is a date, YYYY-MM-DD, with its weekday, in language, such as
// อา. 1 พ.ย. 2569.
export function formatDate(date: string, language: string): string {
  const [y, m, d] = date.split('-').map(Number);
  return new Intl.DateTimeFormat(language, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y ?? 0, (m ?? 1) - 1, d ?? 1)));
}

// formatTime is the time of day of instant iso in timeZone, 24-hour HH:mm.
export function formatTime(iso: string, timeZone: string, language: string): string {
  return new Intl.DateTimeFormat(language, {
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
    timeZone,
  }).format(new Date(iso));
}

// formatInstant is instant iso's date and time in timeZone, in language.
export function formatInstant(iso: string, timeZone: string, language: string): string {
  return new Intl.DateTimeFormat(language, {
    dateStyle: 'medium',
    timeStyle: 'short',
    hourCycle: 'h23',
    timeZone,
  }).format(new Date(iso));
}
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index c73de4b..cd440a8 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -15,7 +15,8 @@
     "welcome": "ยินดีต้อนรับสู่ {{org}}",
     "hello": "สวัสดี {{name}}",
     "signOut": "ออกจากระบบ",
-    "admin": "ตั้งค่าโรงพยาบาล"
+    "admin": "ตั้งค่าโรงพยาบาล",
+    "roster": "ตารางเวร"
   },
   "notFound": {
     "title": "ไม่พบหน้านี้",
@@ -353,5 +354,21 @@
     "lineDisconnectYes": "ใช่ ยกเลิกการเชื่อมต่อ LINE",
     "lineDisconnectNo": "เชื่อมต่อ LINE ต่อไป",
     "lineDisconnected": "ยกเลิกการเชื่อมต่อ LINE แล้ว"
+  },
+  "roster": {
+    "title": "ตารางเวร",
+    "home": "กลับหน้าแรก",
+    "unit": "หน่วยงาน",
+    "months": "เดือน",
+    "previous": "เดือนก่อน",
+    "next": "เดือนถัดไป",
+    "none": "ตารางเวรของเดือนนี้ยังไม่ได้ประกาศ",
+    "noneManage": "เดือนนี้ยังไม่มีตารางเวร นำเข้าจากไฟล์ หรือเพิ่มเวรทีละเวร",
+    "draft": "ฉบับร่าง: เห็นเฉพาะผู้จัดตารางเวรจนกว่าจะประกาศ",
+    "published": "ประกาศเมื่อ {{at}}",
+    "mine": "เวรของฉัน",
+    "myShift": "{{date}} · {{code}} {{label}} · {{start}}–{{end}}",
+    "grid": "ตารางเวรทั้งหน่วยของเดือนนี้",
+    "person": "ชื่อ"
   }
 }
```

Change `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index 70d50e3..16b4b6e 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -6,8 +6,9 @@ import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
 import { ErrorMessage } from '../components/ErrorMessage';
 
-// HomeScreen welcomes the signed-in person to their hospital, and leads a
-// person who may manage the organisation to its setup (AC-07). SessionGate
+// HomeScreen welcomes the signed-in person to their hospital, leads them to
+// their roster (AC-14), and leads a person who may manage the organisation
+// to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
 // says why.
@@ -24,6 +25,9 @@ export function HomeScreen() {
       </h1>
       {org.isPending && <p>{t('app.loading')}</p>}
       {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
+      <Link href="/roster" className="self-start underline">
+        {t('home.roster')}
+      </Link>
       {session.data?.grants.some((g) => g.permissions.includes('org.manage')) && (
         <Link href="/admin" className="self-start underline">
           {t('home.admin')}
```

Create `src/web/src/screens/RosterScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { parseAsString, useQueryStates } from 'nuqs';
import { useTranslation } from 'react-i18next';
import { useShiftTypes, useUnits, type ShiftType } from '../api/admin';
import { useOrg, useSession } from '../api/queries';
import { rosterUnits, useRoster, type Roster } from '../api/roster';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';
import {
  addMonths,
  dateOf,
  daysIn,
  formatDate,
  formatInstant,
  formatMonth,
  formatTime,
  isMonth,
  monthAt,
} from '../i18n/format';

// RosterScreen shows a unit's roster for a month (AC-14): the person's own
// shifts with their times, then the whole unit's month as a grid, a row per
// person and a column per day. The unit and the month live in the URL
// (/roster?unit=…&month=YYYY-MM): by default the person's home unit and the
// month it is now in the organisation's time zone, in which every time is
// shown (AC-57). The grid scrolls sideways within its own box, so the page
// itself fits a phone (AC-12).
export function RosterScreen() {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const session = useSession();
  const units = useUnits();
  const types = useShiftTypes();
  const [query, setQuery] = useQueryStates({
    unit: parseAsString.withDefault(''),
    month: parseAsString.withDefault(''),
  });
  const visible = units.data && session.data ? rosterUnits(units.data, session.data) : [];
  const unitId = query.unit || session.data?.units[0] || visible[0]?.id || '';
  const month = isMonth(query.month)
    ? query.month
    : org.data
      ? monthAt(new Date(), org.data.timeZone)
      : '';
  const roster = useRoster(unitId, month);
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('roster.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('roster.title')}</h1>
      {visible.length > 1 && (
        <UnitSelect
          label={t('roster.unit')}
          units={visible}
          value={unitId}
          onChange={(id) => {
            void setQuery({ unit: id });
          }}
        />
      )}
      {month && (
        <nav aria-label={t('roster.months')} className="flex items-center justify-between gap-2">
          <button
            type="button"
            className="rounded border border-slate-400 px-3 py-1"
            onClick={() => {
              void setQuery({ month: addMonths(month, -1) });
            }}
          >
            {t('roster.previous')}
          </button>
          <h2 className="font-semibold">{formatMonth(month, i18n.language)}</h2>
          <button
            type="button"
            className="rounded border border-slate-400 px-3 py-1"
            onClick={() => {
              void setQuery({ month: addMonths(month, 1) });
            }}
          >
            {t('roster.next')}
          </button>
        </nav>
      )}
      {roster.isLoading && <p>{t('app.loading')}</p>}
      <ErrorMessage error={roster.error ?? units.error ?? types.error} />
      {roster.data && session.data && (
        <RosterView
          roster={roster.data}
          types={types.data ?? []}
          personId={session.data.person.id}
        />
      )}
    </section>
  );
}

// RosterView is one roster: its status, the person's own shifts and the
// grid.
function RosterView({
  roster,
  types,
  personId,
}: {
  roster: Roster;
  types: ShiftType[];
  personId: string;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const zone = roster.timeZone;
  const typeOf = new Map(types.map((st) => [st.id, st]));
  const mine = roster.shifts.filter((s) => s.holderId === personId);
  const days = Array.from({ length: daysIn(roster.month) }, (_, i) => i + 1);
  return (
    <>
      <p>
        {roster.status === 'published' && roster.publishedAt
          ? t('roster.published', { at: formatInstant(roster.publishedAt, zone, lng) })
          : roster.status === 'draft'
            ? t('roster.draft')
            : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
      </p>
      {mine.length > 0 && (
        <div className="flex flex-col gap-1">
          <h2 className="font-semibold">{t('roster.mine')}</h2>
          <ul className="flex flex-col gap-1">
            {mine.map((s) => (
              <li key={s.id}>
                {t('roster.myShift', {
                  date: formatDate(s.date, lng),
                  code: typeOf.get(s.shiftTypeId)?.code ?? '?',
                  label: typeOf.get(s.shiftTypeId)?.label ?? '',
                  start: formatTime(s.startsAt, zone, lng),
                  end: formatTime(s.endsAt, zone, lng),
                })}
              </li>
            ))}
          </ul>
        </div>
      )}
      {roster.people.length > 0 && (
        <div
          role="region"
          aria-label={t('roster.grid')}
          tabIndex={0}
          className="max-w-full overflow-x-auto"
        >
          <table className="border-collapse text-sm">
            <thead>
              <tr>
                <th scope="col" className="sticky left-0 bg-white px-2 text-left">
                  {t('roster.person')}
                </th>
                {days.map((d) => (
                  <th key={d} scope="col" className="min-w-8 px-1">
                    {d}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {roster.people.map((p) => (
                <tr key={p.id} className="border-t border-slate-200">
                  <th scope="row" className="sticky left-0 bg-white px-2 text-left font-normal">
                    {p.name}
                  </th>
                  {days.map((d) => {
                    const date = dateOf(roster.month, d);
                    const codes = roster.shifts
                      .filter((s) => s.holderId === p.id && s.date === date)
                      .map((s) => typeOf.get(s.shiftTypeId)?.code ?? '?');
                    return (
                      <td key={d} className="px-1 text-center">
                        {codes.join(' ')}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
```

- [ ] **Step 5: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck
pnpm test
pnpm build
pnpm check:api
```

In `src/server`: `go vet ./... && go test -count=1 ./internal/httpapi/ ./cmd/vein-api/`.

Expected: every command exits 0; `pnpm build` lists `/roster` among the static pages, and its export check finds no inline style.

- [ ] **Step 6: Commit**

From the repository root:

```sh
git add src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/rosters_test.go \
  src/server/internal/httpapi/routes.go \
  'src/web/app/(member)/roster/page.tsx' \
  src/web/package.json \
  src/web/pnpm-lock.yaml \
  src/web/src/api/roster.ts \
  src/web/src/api/schema.ts \
  src/web/src/components/Frame.tsx \
  src/web/src/components/Providers.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/format.test.ts \
  src/web/src/i18n/format.ts \
  src/web/src/i18n/th.json \
  src/web/src/screens/HomeScreen.test.tsx \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/screens/RosterScreen.test.tsx \
  src/web/src/screens/RosterScreen.tsx \
  src/web/src/test/navigation.ts \
  src/web/src/test/roster.ts \
  src/web/src/test/session.ts \
  src/web/src/test/setup.ts
git commit -m "<ticket> feat: open a unit's roster in the browser"
```

---

### Task 8: Edit shifts and publish in the browser (AC-14, AC-15)

For a Roster Manager (`canManage`), each grid cell is a button that opens
`ShiftEditor` for that person's day.

- **The day:** its shifts with their times, each with Change and Remove,
  and Add a shift. The form sets the day, the person, the type (of the
  person's track, applying at the unit or above) and the minimum rank,
  which stays "the person's own rank" unless picked (AC-15).
- **Notes, not forms that would fail:** a person who is not a member of
  the unit, or one with no type of their track here, is told why rather
  than offered a form the API would refuse.
- **Publish:** a Draft shows Publish, which sends the revision the screen
  shows; a refusal (`roster_changed`) is shown in the reader's language
  and the roster reloads, so the next press publishes what is seen.
- Every change reloads every roster (`useChange`, now exported from
  `admin.ts`).

**Files:**
- Create: `src/web/src/screens/ShiftEditor.tsx`
- Modify: `src/web/src/api/admin.ts`, `src/web/src/api/roster.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/RosterScreen.tsx`
- Test: `src/web/src/screens/RosterManage.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/RosterManage.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Roster } from '../api/roster';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, me, month, night, roster, rosterPath } from '../test/roster';
import { serve, session } from '../test/session';
import { RosterScreen } from './RosterScreen';

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const pn = nursing.ranks[0]?.id ?? '';

// manage serves Ward 5's November as a Draft its Roster Manager sees, and
// the given replies; the roster is current() at each read.
function manage(replies: Record<string, Reply>, current: () => Roster = () => draft()) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(manager),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(current()),
    ...replies,
  });
}

function draft(overrides: Partial<Roster> = {}): Roster {
  return roster({ status: 'draft', canManage: true, ...overrides });
}

async function pick(name: string, date: string) {
  await userEvent.click(
    await screen.findByRole('button', { name: new RegExp(`^${name}, ${date}`) }),
  );
  return screen.getByRole('region', { name: `${name} · ${date}` });
}

describe('AC-14 a Roster Manager edits single shifts of a Draft', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('adds a shift on a person’s day, with the person’s rank as its minimum (AC-15)', async () => {
    const seen = manage({
      [`POST ${rosterPath()}/shifts`]: () => json({}, 201),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 'Tue, Nov 3, 2026');
    expect(within(day).getByText('No shift on this day.')).toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (RN)',
    );
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ด Night');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: `${rosterPath()}/shifts`,
        body: { date: `${month}-03`, shiftTypeId: night.id, holderId: ann.id },
      });
    });
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
  });

  it('changes a shift’s type and minimum rank, and removes one', async () => {
    const mine = draft().shifts[0];
    const seen = manage({
      [`PUT /api/v1/shifts/${mine?.id ?? ''}`]: () => json(mine),
      [`DELETE /api/v1/shifts/${mine?.id ?? ''}`]: () => new Response(null, { status: 204 }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    expect(within(day).getByText(/^ด Night · 20:00–08:00/)).toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: 'Change ด' }));
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ช Morning');
    await userEvent.selectOptions(within(day).getByLabelText('Minimum rank'), 'PN');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${mine?.id ?? ''}`,
        body: { date: `${month}-01`, shiftTypeId: morning.id, holderId: me.id, minRankId: pn },
      });
    });
    await userEvent.click(within(day).getByRole('button', { name: 'Remove ด' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'DELETE',
        path: `/api/v1/shifts/${mine?.id ?? ''}`,
        body: undefined,
      });
    });
  });

  it('shows the API’s refusal of a shift in the reader’s language', async () => {
    manage({ [`POST ${rosterPath()}/shifts`]: () => apiError(409, 'shift_overlap') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 'Tue, Nov 3, 2026');
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    expect(await within(day).findByRole('alert')).toHaveTextContent(
      'This shift overlaps another shift of the same person.',
    );
  });

  it('says why no shift can be added, rather than offer a form that would fail', async () => {
    const moved = {
      ...ann,
      id: '00000000-0000-4000-8000-000000000032',
      name: 'Ben',
      member: false,
    };
    const other = { ...ann, id: '00000000-0000-4000-8000-000000000033', name: 'Cat', trackId: 'x' };
    manage({}, () => draft({ people: [...draft().people, moved, other] }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    let day = await pick('Ben', 'Tue, Nov 3, 2026');
    expect(within(day).getByText(/^Ben is not a member of this unit/)).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Add a shift' })).not.toBeInTheDocument();
    day = await pick('Cat', 'Tue, Nov 3, 2026');
    expect(within(day).getByText(/^No shift type of this person’s track/)).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Add a shift' })).not.toBeInTheDocument();
  });
});

describe('AC-14 a Roster Manager publishes a Draft', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('publishes it as seen; a roster changed since is refused, then published once reloaded', async () => {
    let current = draft();
    let answers = 0;
    const seen = manage(
      {
        [`POST /api/v1/rosters/${current.id ?? ''}/publish`]: () => {
          answers++;
          if (answers === 1) {
            current = draft({ revision: 4 });
            return apiError(409, 'roster_changed');
          }
          current = roster({ canManage: true, revision: 5 });
          return json({
            status: 'published',
            revision: 5,
            publishedAt: current.publishedAt,
            notified: 2,
          });
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText(/^Draft: only Roster Managers/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The roster changed since you opened it. Reload it and try again.',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(await screen.findByText(/^Published Oct 20, 2026/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
      { revision: 3 },
      { revision: 4 },
    ]);
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/RosterManage.test.tsx`

Expected: FAIL; `ShiftEditor`, `useSaveShift` and `usePublish` do not exist
yet, and the grid has no buttons.

- [ ] **Step 3: Implement**

Change `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index 48a2593..c418f8b 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -68,7 +68,11 @@ export function useMarkStep() {
 // also, whether the API made the change or refused it, so every screen shows
 // what the API holds: a refusal often means the list is out of date. The
 // change stays pending until the reloads are done.
-function useChange<T, R>(key: QueryKey, call: (input: T) => Promise<R>, also: QueryKey[] = []) {
+export function useChange<T, R>(
+  key: QueryKey,
+  call: (input: T) => Promise<R>,
+  also: QueryKey[] = [],
+) {
   const client = useQueryClient();
   return useMutation({
     mutationFn: call,
```

Change `src/web/src/api/roster.ts`:

```diff
diff --git a/src/web/src/api/roster.ts b/src/web/src/api/roster.ts
index 0fc8923..fe56b72 100644
--- a/src/web/src/api/roster.ts
+++ b/src/web/src/api/roster.ts
@@ -1,12 +1,13 @@
 import { useQuery } from '@tanstack/react-query';
 import { isMonth } from '../i18n/format';
-import type { Unit } from './admin';
-import { api, unwrap, type Session } from './client';
+import { useChange, type Unit } from './admin';
+import { api, unwrap, unwrapEmpty, type Session } from './client';
 import type { components } from './schema';
 
 export type Roster = components['schemas']['Roster'];
 export type RosterPerson = components['schemas']['RosterPerson'];
 export type Shift = components['schemas']['Shift'];
+export type ShiftChange = components['schemas']['ShiftChange'];
 
 // rosterKeys are the query keys of the roster screens' data (Plan 4).
 export const rosterKeys = {
@@ -50,3 +51,49 @@ export function rosterUnits(units: Unit[], session: Session): Unit[] {
   };
   return units.filter((u) => session.units.includes(u.id) || underGrant(u.id));
 }
+
+// useSaveShift adds a shift to unit unitId's roster for month, making the
+// roster a Draft if the month has none, or changes every field of the
+// shift id names (AC-14). Every roster is reloaded after, as is the case
+// when the API refuses: the roster may be out of date.
+export function useSaveShift() {
+  return useChange(
+    rosterKeys.all,
+    async ({
+      id,
+      unitId,
+      month,
+      body,
+    }: {
+      id?: string;
+      unitId: string;
+      month: string;
+      body: ShiftChange;
+    }) =>
+      id
+        ? unwrap(await api.PUT('/shifts/{id}', { params: { path: { id } }, body }))
+        : unwrap(
+            await api.POST('/units/{id}/rosters/{month}/shifts', {
+              params: { path: { id: unitId, month } },
+              body,
+            }),
+          ),
+  );
+}
+
+// useRemoveShift removes a shift (AC-14).
+export function useRemoveShift() {
+  return useChange(rosterKeys.all, async (id: string) => {
+    unwrapEmpty(await api.DELETE('/shifts/{id}', { params: { path: { id } } }));
+  });
+}
+
+// usePublish publishes a Draft as the caller saw it, at revision (AC-14):
+// the API refuses with roster_changed if it changed since.
+export function usePublish() {
+  return useChange(rosterKeys.all, async ({ id, revision }: { id: string; revision: number }) =>
+    unwrap(
+      await api.POST('/rosters/{id}/publish', { params: { path: { id } }, body: { revision } }),
+    ),
+  );
+}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index f4dab5b..bcfa7ac 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -370,6 +370,28 @@
     "mine": "My shifts",
     "myShift": "{{date}} · {{code}} {{label}} · {{start}}–{{end}}",
     "grid": "The unit’s month",
-    "person": "Person"
+    "person": "Person",
+    "cell": "{{name}}, {{date}}: {{codes}}",
+    "editorTitle": "{{name}} · {{date}}",
+    "noShifts": "No shift on this day.",
+    "heldShift": "{{code}} {{label}} · {{start}}–{{end}}",
+    "traded": "(traded)",
+    "change": "Change {{code}}",
+    "remove": "Remove {{code}}",
+    "add": "Add a shift",
+    "addTitle": "Add a shift",
+    "changeTitle": "Change the shift",
+    "day": "Day",
+    "holder": "Person",
+    "type": "Shift type",
+    "minRank": "Minimum rank",
+    "holderRank": "The person’s own rank ({{rank}})",
+    "save": "Save",
+    "cancel": "Cancel",
+    "close": "Close",
+    "noTypes": "No shift type of this person’s track applies at this unit. An Org Admin adds one under Shift types.",
+    "notMember": "{{name}} is not a member of this unit, so they cannot hold its shifts. Give them the unit under People first.",
+    "publish": "Publish",
+    "publishHint": "Members see the roster, and each gets a notice, once it is published."
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index cd440a8..36b792d 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -369,6 +369,28 @@
     "mine": "เวรของฉัน",
     "myShift": "{{date}} · {{code}} {{label}} · {{start}}–{{end}}",
     "grid": "ตารางเวรทั้งหน่วยของเดือนนี้",
-    "person": "ชื่อ"
+    "person": "ชื่อ",
+    "cell": "{{name}}, {{date}}: {{codes}}",
+    "editorTitle": "{{name}} · {{date}}",
+    "noShifts": "วันนี้ไม่มีเวร",
+    "heldShift": "{{code}} {{label}} · {{start}}–{{end}}",
+    "traded": "(แลกแล้ว)",
+    "change": "แก้ไข {{code}}",
+    "remove": "ลบ {{code}}",
+    "add": "เพิ่มเวร",
+    "addTitle": "เพิ่มเวร",
+    "changeTitle": "แก้ไขเวร",
+    "day": "วันที่",
+    "holder": "ผู้รับเวร",
+    "type": "ประเภทเวร",
+    "minRank": "ระดับขั้นต่ำ",
+    "holderRank": "ระดับของผู้รับเวร ({{rank}})",
+    "save": "บันทึก",
+    "cancel": "ยกเลิก",
+    "close": "ปิด",
+    "noTypes": "ยังไม่มีประเภทเวรของสายงานของบุคคลนี้ที่ใช้ในหน่วยงานนี้ ผู้ดูแลระบบเพิ่มได้ที่หน้าประเภทเวร",
+    "notMember": "{{name}} ไม่ได้เป็นสมาชิกของหน่วยงานนี้ จึงรับเวรของหน่วยงานนี้ไม่ได้ เพิ่มหน่วยงานให้ที่หน้าบุคลากรก่อน",
+    "publish": "ประกาศ",
+    "publishHint": "สมาชิกจะเห็นตารางเวร และได้รับการแจ้งเตือน เมื่อประกาศแล้ว"
   }
 }
```

Change `src/web/src/screens/RosterScreen.tsx`:

```diff
diff --git a/src/web/src/screens/RosterScreen.tsx b/src/web/src/screens/RosterScreen.tsx
index 6fc5455..1db7634 100644
--- a/src/web/src/screens/RosterScreen.tsx
+++ b/src/web/src/screens/RosterScreen.tsx
@@ -2,10 +2,11 @@
 
 import Link from 'next/link';
 import { parseAsString, useQueryStates } from 'nuqs';
+import { useState } from 'react';
 import { useTranslation } from 'react-i18next';
-import { useShiftTypes, useUnits, type ShiftType } from '../api/admin';
+import { useShiftTypes, useTracks, useUnits, type ShiftType, type Track } from '../api/admin';
 import { useOrg, useSession } from '../api/queries';
-import { rosterUnits, useRoster, type Roster } from '../api/roster';
+import { rosterUnits, usePublish, useRoster, type Roster } from '../api/roster';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { UnitSelect } from '../components/UnitSelect';
 import {
@@ -19,6 +20,7 @@ import {
   isMonth,
   monthAt,
 } from '../i18n/format';
+import { ShiftEditor } from './ShiftEditor';
 
 // RosterScreen shows a unit's roster for a month (AC-14): the person's own
 // shifts with their times, then the whole unit's month as a grid, a row per
@@ -26,13 +28,15 @@ import {
 // (/roster?unit=…&month=YYYY-MM): by default the person's home unit and the
 // month it is now in the organisation's time zone, in which every time is
 // shown (AC-57). The grid scrolls sideways within its own box, so the page
-// itself fits a phone (AC-12).
+// itself fits a phone (AC-12). A Roster Manager picks a person's day on the
+// grid to add, change or remove their shifts, and publishes a Draft.
 export function RosterScreen() {
   const { t, i18n } = useTranslation();
   const org = useOrg();
   const session = useSession();
   const units = useUnits();
   const types = useShiftTypes();
+  const tracks = useTracks();
   const [query, setQuery] = useQueryStates({
     unit: parseAsString.withDefault(''),
     month: parseAsString.withDefault(''),
@@ -45,6 +49,14 @@ export function RosterScreen() {
       ? monthAt(new Date(), org.data.timeZone)
       : '';
   const roster = useRoster(unitId, month);
+  // here are the roster's unit and the units above it, where a type
+  // applies to its shifts.
+  const parentOf = new Map(units.data?.map((u) => [u.id, u.parentId]));
+  const here = new Set<string>();
+  for (let at: string | undefined = unitId; at !== undefined; at = parentOf.get(at)) {
+    here.add(at);
+  }
+  const typesHere = (types.data ?? []).filter((st) => !st.unitId || here.has(st.unitId));
   return (
     <section className="flex flex-col gap-4">
       <Link href="/" className="self-start underline">
@@ -85,11 +97,14 @@ export function RosterScreen() {
         </nav>
       )}
       {roster.isLoading && <p>{t('app.loading')}</p>}
-      <ErrorMessage error={roster.error ?? units.error ?? types.error} />
+      <ErrorMessage error={roster.error ?? units.error ?? types.error ?? tracks.error} />
       {roster.data && session.data && (
         <RosterView
+          key={`${roster.data.unitId} ${roster.data.month}`}
           roster={roster.data}
           types={types.data ?? []}
+          typesHere={typesHere}
+          tracks={tracks.data ?? []}
           personId={session.data.person.id}
         />
       )}
@@ -98,17 +113,24 @@ export function RosterScreen() {
 }
 
 // RosterView is one roster: its status, the person's own shifts and the
-// grid.
+// grid, and for a Roster Manager the day picked on it and the way to
+// publish a Draft.
 function RosterView({
   roster,
   types,
+  typesHere,
+  tracks,
   personId,
 }: {
   roster: Roster;
   types: ShiftType[];
+  typesHere: ShiftType[];
+  tracks: Track[];
   personId: string;
 }) {
   const { t, i18n } = useTranslation();
+  const [picked, setPicked] = useState<{ personId: string; date: string } | null>(null);
+  const pickedPerson = roster.people.find((p) => p.id === picked?.personId);
   const lng = i18n.language;
   const zone = roster.timeZone;
   const typeOf = new Map(types.map((st) => [st.id, st]));
@@ -123,6 +145,7 @@ function RosterView({
             ? t('roster.draft')
             : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
       </p>
+      {roster.canManage && roster.status === 'draft' && <PublishBar roster={roster} />}
       {mine.length > 0 && (
         <div className="flex flex-col gap-1">
           <h2 className="font-semibold">{t('roster.mine')}</h2>
@@ -174,7 +197,25 @@ function RosterView({
                       .map((s) => typeOf.get(s.shiftTypeId)?.code ?? '?');
                     return (
                       <td key={d} className="px-1 text-center">
-                        {codes.join(' ')}
+                        {roster.canManage ? (
+                          <button
+                            type="button"
+                            aria-label={t('roster.cell', {
+                              name: p.name,
+                              date: formatDate(date, lng),
+                              codes: codes.join(' '),
+                            })}
+                            aria-pressed={picked?.personId === p.id && picked.date === date}
+                            className="min-h-8 w-full rounded aria-pressed:bg-slate-200"
+                            onClick={() => {
+                              setPicked({ personId: p.id, date });
+                            }}
+                          >
+                            {codes.join(' ')}
+                          </button>
+                        ) : (
+                          codes.join(' ')
+                        )}
                       </td>
                     );
                   })}
@@ -184,6 +225,44 @@ function RosterView({
           </table>
         </div>
       )}
+      {roster.canManage && picked && pickedPerson && (
+        <ShiftEditor
+          key={`${picked.personId} ${picked.date}`}
+          roster={roster}
+          person={pickedPerson}
+          date={picked.date}
+          types={types}
+          typesHere={typesHere}
+          tracks={tracks}
+          onClose={() => {
+            setPicked(null);
+          }}
+        />
+      )}
     </>
   );
 }
+
+// PublishBar publishes a Draft as the Roster Manager sees it (AC-14); the
+// API refuses if it changed since, and the roster is reloaded either way.
+// Once published, the roster's status line says so.
+function PublishBar({ roster }: { roster: Roster }) {
+  const { t } = useTranslation();
+  const publish = usePublish();
+  return (
+    <div className="flex flex-col gap-2">
+      <p className="text-sm text-slate-600">{t('roster.publishHint')}</p>
+      <ErrorMessage error={publish.error} />
+      <button
+        type="button"
+        disabled={publish.isPending}
+        className="self-start rounded bg-slate-800 px-4 py-2 text-white"
+        onClick={() => {
+          publish.mutate({ id: roster.id ?? '', revision: roster.revision });
+        }}
+      >
+        {t('roster.publish')}
+      </button>
+    </div>
+  );
+}
```

Create `src/web/src/screens/ShiftEditor.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ShiftType, Track } from '../api/admin';
import {
  useRemoveShift,
  useSaveShift,
  type Roster,
  type RosterPerson,
  type Shift,
} from '../api/roster';
import { ErrorMessage } from '../components/ErrorMessage';
import { useFocusOnOpen } from '../components/useFocusOnOpen';
import { dateOf, daysIn, formatDate, formatTime } from '../i18n/format';

// ShiftEditor is a Roster Manager's view of one person's day on a roster
// (AC-14): the shifts they hold that day, each of which can be changed or
// removed, and a way to add one. typesHere are the shift types that apply
// at the roster's unit; a person with none of their track is told so, as is
// one who is no longer a member of the unit, rather than offered a form the
// API would refuse.
export function ShiftEditor({
  roster,
  person,
  date,
  types,
  typesHere,
  tracks,
  onClose,
}: {
  roster: Roster;
  person: RosterPerson;
  date: string;
  types: ShiftType[];
  typesHere: ShiftType[];
  tracks: Track[];
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const headingId = useId();
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const remove = useRemoveShift();
  // form is the shift being changed, 'new' while one is added, or null.
  const [form, setForm] = useState<Shift | 'new' | null>(null);
  const typeOf = new Map(types.map((st) => [st.id, st]));
  const held = roster.shifts.filter((s) => s.holderId === person.id && s.date === date);
  const own = typesHere.filter((st) => st.trackId === person.trackId);
  return (
    <section
      aria-labelledby={headingId}
      className="flex flex-col gap-2 rounded border border-slate-300 p-3"
    >
      <h2 id={headingId} ref={heading} tabIndex={-1} className="font-semibold">
        {t('roster.editorTitle', { name: person.name, date: formatDate(date, lng) })}
      </h2>
      {held.length === 0 ? (
        <p>{t('roster.noShifts')}</p>
      ) : (
        <ul className="flex flex-col gap-1">
          {held.map((s) => {
            const code = typeOf.get(s.shiftTypeId)?.code ?? '?';
            return (
              <li key={s.id} className="flex flex-wrap items-center gap-2">
                <span>
                  {t('roster.heldShift', {
                    code,
                    label: typeOf.get(s.shiftTypeId)?.label ?? '',
                    start: formatTime(s.startsAt, roster.timeZone, lng),
                    end: formatTime(s.endsAt, roster.timeZone, lng),
                  })}
                  {s.traded && ` ${t('roster.traded')}`}
                </span>
                <button
                  type="button"
                  className="underline"
                  onClick={() => {
                    setForm(s);
                  }}
                >
                  {t('roster.change', { code })}
                </button>
                <button
                  type="button"
                  className="underline"
                  disabled={remove.isPending}
                  onClick={() => {
                    remove.mutate(s.id);
                  }}
                >
                  {t('roster.remove', { code })}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      <ErrorMessage error={remove.error} />
      {form === null &&
        (!person.member ? (
          <p>{t('roster.notMember', { name: person.name })}</p>
        ) : own.length === 0 ? (
          <p>{t('roster.noTypes')}</p>
        ) : (
          <button
            type="button"
            className="self-start rounded border border-slate-400 px-3 py-1"
            onClick={() => {
              setForm('new');
            }}
          >
            {t('roster.add')}
          </button>
        ))}
      {form !== null && (
        <ShiftForm
          key={form === 'new' ? 'new' : form.id}
          roster={roster}
          person={person}
          date={date}
          shift={form === 'new' ? null : form}
          typesHere={typesHere}
          tracks={tracks}
          onDone={() => {
            setForm(null);
          }}
        />
      )}
      <button type="button" className="self-start underline" onClick={onClose}>
        {t('roster.close')}
      </button>
    </section>
  );
}

// ShiftForm adds a shift for person on date, or changes shift: its day,
// its type, its holder and its minimum rank, the holder's own when left as
// it is (AC-15).
function ShiftForm({
  roster,
  person,
  date,
  shift,
  typesHere,
  tracks,
  onDone,
}: {
  roster: Roster;
  person: RosterPerson;
  date: string;
  shift: Shift | null;
  typesHere: ShiftType[];
  tracks: Track[];
  onDone: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const save = useSaveShift();
  const ids = { day: useId(), type: useId(), holder: useId(), rank: useId() };
  const [day, setDay] = useState(shift?.date ?? date);
  const [holderId, setHolderId] = useState(shift?.holderId ?? person.id);
  const [typeId, setTypeId] = useState(shift?.shiftTypeId ?? '');
  // minRankId is '' for the holder's own rank.
  const [minRankId, setMinRankId] = useState(
    shift && shift.minRankId !== roster.people.find((p) => p.id === shift.holderId)?.rankId
      ? shift.minRankId
      : '',
  );
  const holder = roster.people.find((p) => p.id === holderId) ?? person;
  const own = typesHere.filter((st) => st.trackId === holder.trackId);
  const chosenType = own.some((st) => st.id === typeId) ? typeId : (own[0]?.id ?? '');
  const ranks = tracks.find((tr) => tr.id === holder.trackId)?.ranks ?? [];
  const chosenRank = ranks.some((r) => r.id === minRankId) ? minRankId : '';
  const holderRank = ranks.find((r) => r.id === holder.rankId)?.name ?? '';
  const people = roster.people.filter((p) => p.member || p.id === holderId);
  const days = Array.from({ length: daysIn(roster.month) }, (_, i) => dateOf(roster.month, i + 1));
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(
          {
            ...(shift ? { id: shift.id } : {}),
            unitId: roster.unitId,
            month: roster.month,
            body: {
              date: day,
              shiftTypeId: chosenType,
              holderId,
              ...(chosenRank ? { minRankId: chosenRank } : {}),
            },
          },
          { onSuccess: onDone },
        );
      }}
    >
      <h3 className="font-medium">{t(shift ? 'roster.changeTitle' : 'roster.addTitle')}</h3>
      <label htmlFor={ids.day}>{t('roster.day')}</label>
      <select
        id={ids.day}
        value={day}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setDay(e.target.value);
        }}
      >
        {days.map((d) => (
          <option key={d} value={d}>
            {formatDate(d, lng)}
          </option>
        ))}
      </select>
      <label htmlFor={ids.holder}>{t('roster.holder')}</label>
      <select
        id={ids.holder}
        value={holderId}
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          setHolderId(e.target.value);
        }}
      >
        {people.map((p) => (
          <option key={p.id} value={p.id}>
            {p.name}
          </option>
        ))}
      </select>
      {!holder.member ? (
        <p>{t('roster.notMember', { name: holder.name })}</p>
      ) : own.length === 0 ? (
        <p>{t('roster.noTypes')}</p>
      ) : (
        <>
          <label htmlFor={ids.type}>{t('roster.type')}</label>
          <select
            id={ids.type}
            value={chosenType}
            className="rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              setTypeId(e.target.value);
            }}
          >
            {own.map((st) => (
              <option key={st.id} value={st.id}>
                {`${st.code} ${st.label}`}
              </option>
            ))}
          </select>
          <label htmlFor={ids.rank}>{t('roster.minRank')}</label>
          <select
            id={ids.rank}
            value={chosenRank}
            className="rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              setMinRankId(e.target.value);
            }}
          >
            <option value="">{t('roster.holderRank', { rank: holderRank })}</option>
            {ranks.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
          <ErrorMessage error={save.error} />
          <button
            type="submit"
            disabled={save.isPending}
            className="self-start rounded bg-slate-800 px-4 py-2 text-white"
          >
            {t('roster.save')}
          </button>
        </>
      )}
      <button type="button" className="self-start underline" onClick={onDone}>
        {t('roster.cancel')}
      </button>
    </form>
  );
}
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck
pnpm test
pnpm build
pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/roster` among the static pages, and its export check finds no inline style.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/api/admin.ts \
  src/web/src/api/roster.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/RosterManage.test.tsx \
  src/web/src/screens/RosterScreen.tsx \
  src/web/src/screens/ShiftEditor.tsx
git commit -m "<ticket> feat: edit shifts and publish in the browser"
```

---

### Task 9: Import a roster and download its template in the browser (AC-13, AC-16)

`RosterImport`, under the status line for a Roster Manager.

- **Template:** "Download the month's template" fetches it and saves it
  through `browser.save` (an object URL, dropped once the download
  starts). The answer names staff, so the mutation is kept for no time
  (`gcTime: 0`) and reset at once.
- **Check, then import:** "Check the file" sends `apply: false` and shows
  the counts, the cells left out with their line, column and reason, the
  traded shifts the file would change, which stay (AC-16), and the shifts
  to add and remove. "Import into the roster" sends the file with the
  revision the check answered; `roster_changed` is shown, and checking
  again starts over. A file that changes nothing says so instead of
  offering an import. The preview is dropped from the cache as soon as no
  screen shows it.
- Problem codes have texts in both languages; an unknown one reads as
  "this cell cannot be used", never as its code.

**Files:**
- Create: `src/web/src/screens/RosterImport.tsx`
- Modify: `src/web/src/api/roster.ts`, `src/web/src/browser.ts`, `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/RosterScreen.tsx`
- Test: `src/web/src/browser.test.ts`, `src/web/src/screens/RosterImport.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/browser.test.ts`:

```ts
import { browser } from './browser';

describe('AC-13 saving a downloaded file', () => {
  it('offers the decoded bytes under the file’s name, then drops the object URL', async () => {
    let saved: Blob | undefined;
    const create = vi.fn((blob: Blob) => {
      saved = blob;
      return 'blob:roster';
    });
    const revoke = vi.fn();
    Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      expect(this.download).toBe('Ward 5 2026-11.xlsx');
      expect(this.href).toBe('blob:roster');
    });
    browser.save('Ward 5 2026-11.xlsx', 'UEsDBA==', 'application/x-test');
    expect(click).toHaveBeenCalledOnce();
    expect(saved?.type).toBe('application/x-test');
    expect([...new Uint8Array(await (saved ?? new Blob()).arrayBuffer())]).toEqual([
      0x50, 0x4b, 0x03, 0x04,
    ]);
    await vi.waitFor(() => {
      expect(revoke).toHaveBeenCalledWith('blob:roster');
    });
    click.mockRestore();
  });
});
```

Create `src/web/src/screens/RosterImport.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { RosterImportResult } from '../api/roster';
import { browser } from '../browser';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { RosterScreen } from './RosterScreen';

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const xlsx = new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04])], 'roster.xlsx');
const importPath = `${rosterPath()}/import`;

function open(replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(manager),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(roster({ canManage: true })),
    ...replies,
  });
}

function result(overrides: Partial<RosterImportResult> = {}): RosterImportResult {
  return {
    applied: false,
    status: 'published',
    revision: 3,
    addedCount: 0,
    removedCount: 0,
    kept: 2,
    added: [],
    removed: [],
    problemCount: 0,
    problems: [],
    conflicts: [],
    ...overrides,
  };
}

// answer replies to a preview with preview, and to an import with applied.
function answer(preview: () => Response, applied: () => Response = () => json(result())): Reply {
  return async (request) => {
    const body: unknown = await request.json();
    return typeof body === 'object' && body !== null && 'apply' in body && body.apply === true
      ? applied()
      : preview();
  };
}

async function check() {
  await userEvent.upload(await screen.findByLabelText('Roster file'), xlsx);
  await userEvent.click(screen.getByRole('button', { name: 'Check the file' }));
}

describe('AC-13 a Roster Manager imports a month from Excel', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('downloads the month’s template', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    open({
      [`GET ${rosterPath()}/template`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the month’s template' }),
    );
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith(
        'Ward 5 2026-11.xlsx',
        'UEsDBA==',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      );
    });
    save.mockRestore();
  });

  it('checks a file, lists the cells it leaves out, and imports it as checked', async () => {
    const added = shift('00000000-0000-4000-8000-000000000053', ann.id, morning, 3);
    const seen = open({
      [`POST ${importPath}`]: answer(
        () =>
          json(
            result({
              addedCount: 1,
              added: [added],
              problemCount: 2,
              problems: [
                { line: 2, column: 'E', day: 3, code: 'shift_overlap' },
                { line: 3, column: 'A', code: 'staff_id_unknown' },
              ],
            }),
          ),
        () => json(result({ applied: true, revision: 4, addedCount: 1, added: [added] })),
      ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(preview).toHaveTextContent('1 shifts to add, 0 to remove, 2 unchanged.');
    expect(
      within(preview).getByRole('heading', { name: '2 cells are left out:' }),
    ).toBeInTheDocument();
    expect(
      within(preview).getByText('Line 2, E: overlaps another shift of the same person'),
    ).toBeInTheDocument();
    expect(within(preview).getByText('Line 3, A: no one has this staff ID')).toBeInTheDocument();
    expect(within(preview).getByText('Ann · Tue, Nov 3, 2026 · ช')).toBeInTheDocument();
    await userEvent.click(within(preview).getByRole('button', { name: 'Import into the roster' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 1 added, 0 removed, 2 unchanged.',
    );
    const sent = seen.filter((r) => r.path === importPath).map((r) => r.body);
    expect(sent).toEqual([
      { file: 'UEsDBA==', apply: false, revision: 0 },
      { file: 'UEsDBA==', apply: true, revision: 3 },
    ]);
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
  });

  it('says a file changes nothing, rather than offer to import it', async () => {
    open({ [`POST ${importPath}`]: answer(() => json(result())) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    expect(await screen.findByText('The file changes nothing in the roster.')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Import into the roster' }),
    ).not.toBeInTheDocument();
  });

  it('names the header cell of another month’s template', async () => {
    open({
      [`POST ${importPath}`]: () =>
        apiError(422, 'roster_header_invalid', { column: 'AG', want: 0 }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    expect(await screen.findByRole('alert')).toHaveTextContent('AG1 is not right');
  });
});

describe('AC-16 a re-import of a published roster', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('previews its changes and the traded shifts it keeps, and is refused if the roster changed', async () => {
    const mine = roster().shifts[0];
    const traded = {
      ...shift('00000000-0000-4000-8000-000000000052', me.id, morning, 2),
      traded: true,
    };
    open({
      [`POST ${importPath}`]: answer(
        () =>
          json(
            result({
              removedCount: 1,
              removed: mine ? [mine] : [],
              kept: 0,
              conflicts: [traded],
            }),
          ),
        () => apiError(409, 'roster_changed'),
      ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    const lists = within(preview).getAllByRole('list');
    expect(
      within(preview).getByRole('heading', { name: /^Traded shifts the file would change/ }),
    ).toBeInTheDocument();
    expect(lists.map((l) => l.textContent)).toEqual([
      `${me.name} · Mon, Nov 2, 2026 · ช`,
      `${me.name} · Sun, Nov 1, 2026 · ด`,
    ]);
    await userEvent.click(within(preview).getByRole('button', { name: 'Import into the roster' }));
    expect(await within(preview).findByRole('alert')).toHaveTextContent(
      'The roster changed since you opened it. Reload it and try again.',
    );
  });
});
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/screens/RosterImport.test.tsx src/browser.test.ts`

Expected: FAIL; `RosterImport`, the import hooks and `browser.save` do not
exist yet.

- [ ] **Step 3: Implement**

Change `src/web/src/api/roster.ts`:

```diff
diff --git a/src/web/src/api/roster.ts b/src/web/src/api/roster.ts
index fe56b72..b508b08 100644
--- a/src/web/src/api/roster.ts
+++ b/src/web/src/api/roster.ts
@@ -1,6 +1,6 @@
-import { useQuery } from '@tanstack/react-query';
+import { useMutation, useQuery } from '@tanstack/react-query';
 import { isMonth } from '../i18n/format';
-import { useChange, type Unit } from './admin';
+import { base64Of, useChange, type Unit } from './admin';
 import { api, unwrap, unwrapEmpty, type Session } from './client';
 import type { components } from './schema';
 
@@ -8,6 +8,8 @@ export type Roster = components['schemas']['Roster'];
 export type RosterPerson = components['schemas']['RosterPerson'];
 export type Shift = components['schemas']['Shift'];
 export type ShiftChange = components['schemas']['ShiftChange'];
+export type RosterImportResult = components['schemas']['RosterImportResult'];
+export type RosterProblem = components['schemas']['RosterProblem'];
 
 // rosterKeys are the query keys of the roster screens' data (Plan 4).
 export const rosterKeys = {
@@ -97,3 +99,50 @@ export function usePublish() {
     ),
   );
 }
+
+// maxRosterFileBytes is the largest roster file the import takes: the API
+// reads at most 4 MiB of body, the file in base64 inside the import's JSON.
+export const maxRosterFileBytes =
+  Math.floor(((4 << 20) - '{"file":"","apply":false,"revision":2147483647}'.length) / 4) * 3;
+
+type ImportInput = { unitId: string; month: string; file: Blob; revision: number };
+
+async function importRoster(input: ImportInput, apply: boolean): Promise<RosterImportResult> {
+  return unwrap(
+    await api.POST('/units/{id}/rosters/{month}/import', {
+      params: { path: { id: input.unitId, month: input.month } },
+      body: { file: await base64Of(input.file), apply, revision: input.revision },
+    }),
+  );
+}
+
+// usePreviewImport asks what a roster file would do to unit unitId's
+// roster for month (AC-13, AC-16): it writes nothing. The answer names
+// staff, so it is dropped from the cache as soon as no screen shows it.
+export function usePreviewImport() {
+  return useMutation({
+    gcTime: 0,
+    mutationFn: async (input: ImportInput) => importRoster(input, false),
+  });
+}
+
+// useApplyImport writes a roster file as its preview at revision showed
+// it; the API refuses with roster_changed if the roster changed since.
+// Every roster is reloaded after.
+export function useApplyImport() {
+  return useChange(rosterKeys.all, async (input: ImportInput) => importRoster(input, true));
+}
+
+// useRosterTemplate fetches the template of unit unitId's roster for month
+// (AC-13). It names staff, so it is dropped from the cache at once.
+export function useRosterTemplate() {
+  return useMutation({
+    gcTime: 0,
+    mutationFn: async ({ unitId, month }: { unitId: string; month: string }) =>
+      unwrap(
+        await api.GET('/units/{id}/rosters/{month}/template', {
+          params: { path: { id: unitId, month } },
+        }),
+      ),
+  });
+}
```

Change `src/web/src/browser.ts`:

```diff
diff --git a/src/web/src/browser.ts b/src/web/src/browser.ts
index 37ef04c..6a8ae3d 100644
--- a/src/web/src/browser.ts
+++ b/src/web/src/browser.ts
@@ -1,8 +1,23 @@
 // browser is what the app asks of the browser itself, behind one object so
 // tests can see it: leaving the app for another site, such as LINE's
-// consent screen. jsdom does not let a test spy on window.location.assign.
+// consent screen, and saving a file. jsdom does not let a test spy on
+// window.location.assign, and has no object URLs.
 export const browser = {
   assign(url: string): void {
     window.location.assign(url);
   },
+  // save offers the file whose bytes are base64 for download as name. The
+  // object URL is dropped once the download has started.
+  save(name: string, base64: string, type: string): void {
+    const binary = atob(base64);
+    const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0));
+    const url = URL.createObjectURL(new Blob([bytes], { type }));
+    const a = document.createElement('a');
+    a.href = url;
+    a.download = name;
+    a.click();
+    setTimeout(() => {
+      URL.revokeObjectURL(url);
+    }, 0);
+  },
 };
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index bcfa7ac..78e5e15 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -392,6 +392,41 @@
     "noTypes": "No shift type of this person’s track applies at this unit. An Org Admin adds one under Shift types.",
     "notMember": "{{name}} is not a member of this unit, so they cannot hold its shifts. Give them the unit under People first.",
     "publish": "Publish",
-    "publishHint": "Members see the roster, and each gets a notice, once it is published."
+    "publishHint": "Members see the roster, and each gets a notice, once it is published.",
+    "importTitle": "Import from Excel",
+    "importHint": "Download the month’s template: a row per member of the unit, a column per day. Type each day’s shift codes, such as ช or ช/บ for two shifts, then check the file. The file becomes the month’s roster: shifts it leaves out are removed, but a traded shift is never changed.",
+    "template": "Download the month’s template",
+    "file": "Roster file",
+    "fileTooLarge": "This file is too large: a roster file is at most {{mb}} MB.",
+    "check": "Check the file",
+    "preview": "What the file does",
+    "previewCounts": "{{added}} shifts to add, {{removed}} to remove, {{kept}} unchanged.",
+    "problemsTitle": "{{count}} cells are left out:",
+    "problemsTitle_one": "1 cell is left out:",
+    "problem": "Line {{line}}, {{column}}: {{text}}",
+    "wholeRow": "the whole row",
+    "conflictsTitle": "Traded shifts the file would change; they stay as they are:",
+    "importShift": "{{name}} · {{date}} · {{code}}",
+    "vacancy": "Vacant",
+    "toAdd": "To add",
+    "toRemove": "To remove",
+    "more": "…and {{count}} more.",
+    "nothingToImport": "The file changes nothing in the roster.",
+    "apply": "Import into the roster",
+    "imported": "Imported: {{added}} added, {{removed}} removed, {{kept}} unchanged.",
+    "problems": {
+      "staff_id_invalid": "not a staff ID",
+      "staff_id_missing": "no staff ID",
+      "staff_id_repeated": "this staff ID is on another line too",
+      "staff_id_unknown": "no one has this staff ID",
+      "holder_inactive": "this person is switched off",
+      "not_member": "this person is not a member of the unit",
+      "cell_outside_template": "something is past the month’s last day",
+      "day_outside_month": "the month has no such day",
+      "too_many_codes": "at most 3 shifts a day",
+      "code_unknown": "no shift type of the person’s track has this code here",
+      "shift_overlap": "overlaps another shift of the same person",
+      "other": "this cell cannot be used"
+    }
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 36b792d..c3475bd 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -391,6 +391,41 @@
     "noTypes": "ยังไม่มีประเภทเวรของสายงานของบุคคลนี้ที่ใช้ในหน่วยงานนี้ ผู้ดูแลระบบเพิ่มได้ที่หน้าประเภทเวร",
     "notMember": "{{name}} ไม่ได้เป็นสมาชิกของหน่วยงานนี้ จึงรับเวรของหน่วยงานนี้ไม่ได้ เพิ่มหน่วยงานให้ที่หน้าบุคลากรก่อน",
     "publish": "ประกาศ",
-    "publishHint": "สมาชิกจะเห็นตารางเวร และได้รับการแจ้งเตือน เมื่อประกาศแล้ว"
+    "publishHint": "สมาชิกจะเห็นตารางเวร และได้รับการแจ้งเตือน เมื่อประกาศแล้ว",
+    "importTitle": "นำเข้าจาก Excel",
+    "importHint": "ดาวน์โหลดแม่แบบของเดือนนี้ ซึ่งมีหนึ่งแถวต่อสมาชิกหนึ่งคน และหนึ่งคอลัมน์ต่อวัน พิมพ์รหัสเวรของแต่ละวัน เช่น ช หรือ ช/บ สำหรับสองเวร แล้วตรวจไฟล์ ไฟล์จะกลายเป็นตารางเวรของเดือน เวรที่ไม่มีในไฟล์จะถูกลบ แต่เวรที่แลกไปแล้วจะไม่ถูกเปลี่ยน",
+    "template": "ดาวน์โหลดแม่แบบของเดือนนี้",
+    "file": "ไฟล์ตารางเวร",
+    "fileTooLarge": "ไฟล์ใหญ่เกินไป ไฟล์ตารางเวรต้องไม่เกิน {{mb}} MB",
+    "check": "ตรวจไฟล์",
+    "preview": "สิ่งที่ไฟล์จะเปลี่ยน",
+    "previewCounts": "เพิ่ม {{added}} เวร ลบ {{removed}} เวร คงเดิม {{kept}} เวร",
+    "problemsTitle": "ข้าม {{count}} ช่อง:",
+    "problemsTitle_one": "ข้าม 1 ช่อง:",
+    "problem": "บรรทัด {{line}}, {{column}}: {{text}}",
+    "wholeRow": "ทั้งแถว",
+    "conflictsTitle": "เวรที่แลกไปแล้วซึ่งไฟล์จะเปลี่ยน จะคงไว้ตามเดิม:",
+    "importShift": "{{name}} · {{date}} · {{code}}",
+    "vacancy": "ว่าง",
+    "toAdd": "จะเพิ่ม",
+    "toRemove": "จะลบ",
+    "more": "…และอีก {{count}} รายการ",
+    "nothingToImport": "ไฟล์นี้ไม่เปลี่ยนแปลงตารางเวร",
+    "apply": "นำเข้าตารางเวร",
+    "imported": "นำเข้าแล้ว: เพิ่ม {{added}} ลบ {{removed}} คงเดิม {{kept}}",
+    "problems": {
+      "staff_id_invalid": "ไม่ใช่รหัสพนักงาน",
+      "staff_id_missing": "ไม่มีรหัสพนักงาน",
+      "staff_id_repeated": "รหัสพนักงานนี้ซ้ำกับบรรทัดอื่น",
+      "staff_id_unknown": "ไม่มีผู้ใดใช้รหัสพนักงานนี้",
+      "holder_inactive": "บุคคลนี้ถูกปิดการใช้งาน",
+      "not_member": "บุคคลนี้ไม่ได้เป็นสมาชิกของหน่วยงาน",
+      "cell_outside_template": "มีข้อมูลเลยวันสุดท้ายของเดือน",
+      "day_outside_month": "เดือนนี้ไม่มีวันนี้",
+      "too_many_codes": "ไม่เกิน 3 เวรต่อวัน",
+      "code_unknown": "ไม่มีประเภทเวรของสายงานนี้ที่ใช้รหัสนี้ที่หน่วยงานนี้",
+      "shift_overlap": "ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
+      "other": "ใช้ช่องนี้ไม่ได้"
+    }
   }
 }
```

Create `src/web/src/screens/RosterImport.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ShiftType } from '../api/admin';
import {
  maxRosterFileBytes,
  useApplyImport,
  usePreviewImport,
  useRosterTemplate,
  type Roster,
  type RosterProblem,
} from '../api/roster';
import { browser } from '../browser';
import { ErrorMessage } from '../components/ErrorMessage';
import { formatDate } from '../i18n/format';

const xlsxType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

// RosterImport is a Roster Manager's way to fill a month from Excel
// (AC-13): download the month's template, filled in with the unit's members
// and any shifts the roster has; then check a file, which shows what it
// would add and remove, the cells it leaves out and why, and the traded
// shifts it would change, which stay as they are (AC-16); and only then
// import it, as the roster stood when it was checked. A file that would
// change nothing is said so, rather than offered for import.
export function RosterImport({ roster, types }: { roster: Roster; types: ShiftType[] }) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const template = useRosterTemplate();
  const preview = usePreviewImport();
  const apply = useApplyImport();
  const [file, setFile] = useState<File | null>(null);
  const fileId = useId();
  const tooLarge = file !== null && file.size > maxRosterFileBytes;
  const input = { unitId: roster.unitId, month: roster.month };
  const nameOf = new Map(roster.people.map((p) => [p.id, p.name]));
  const codeOf = new Map(types.map((st) => [st.id, st.code]));
  const shiftText = (s: { holderId?: string; date: string; shiftTypeId: string }) =>
    t('roster.importShift', {
      name: s.holderId ? (nameOf.get(s.holderId) ?? '?') : t('roster.vacancy'),
      date: formatDate(s.date, lng),
      code: codeOf.get(s.shiftTypeId) ?? '?',
    });
  const problemText = (p: RosterProblem) =>
    t('roster.problem', {
      line: p.line,
      column: p.column || t('roster.wholeRow'),
      text: t(
        i18n.exists(`roster.problems.${p.code}`)
          ? `roster.problems.${p.code}`
          : 'roster.problems.other',
      ),
    });
  const checked = preview.data;
  return (
    <div className="flex flex-col gap-3 rounded border border-slate-300 p-3">
      <h2 className="font-semibold">{t('roster.importTitle')}</h2>
      <p className="text-sm text-slate-600">{t('roster.importHint')}</p>
      <ErrorMessage error={template.error} />
      <button
        type="button"
        disabled={template.isPending}
        className="self-start underline"
        onClick={() => {
          template.mutate(input, {
            onSuccess: (got) => {
              browser.save(got.fileName, got.file, xlsxType);
              template.reset();
            },
          });
        }}
      >
        {t('roster.template')}
      </button>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (file && !tooLarge) {
            apply.reset();
            preview.mutate({ ...input, file, revision: 0 });
          }
        }}
      >
        <label htmlFor={fileId} className="font-medium">
          {t('roster.file')}
        </label>
        <input
          id={fileId}
          type="file"
          accept={`.xlsx,${xlsxType}`}
          onChange={(e) => {
            setFile(e.target.files?.[0] ?? null);
            // The last check or import was about the last file.
            preview.reset();
            apply.reset();
          }}
        />
        {tooLarge && (
          <p className="text-red-700">
            {t('roster.fileTooLarge', { mb: Math.floor(maxRosterFileBytes / 1_000_000) })}
          </p>
        )}
        <ErrorMessage error={preview.error} />
        <button
          type="submit"
          disabled={!file || tooLarge || preview.isPending}
          className="self-start rounded border border-slate-400 px-4 py-2 disabled:opacity-50"
        >
          {t('roster.check')}
        </button>
      </form>
      {checked && (
        <section aria-label={t('roster.preview')} className="flex flex-col gap-2">
          <p>
            {t('roster.previewCounts', {
              added: checked.addedCount,
              removed: checked.removedCount,
              kept: checked.kept,
            })}
          </p>
          {checked.problemCount > 0 && (
            <>
              <h3 className="font-medium">
                {t('roster.problemsTitle', { count: checked.problemCount })}
              </h3>
              <ul className="list-disc pl-6 text-red-700">
                {checked.problems.map((p, i) => (
                  <li key={`${String(i)}-${String(p.line)}-${p.column}-${p.code}`}>
                    {problemText(p)}
                  </li>
                ))}
              </ul>
            </>
          )}
          {checked.conflicts.length > 0 && (
            <>
              <h3 className="font-medium">{t('roster.conflictsTitle')}</h3>
              <ul className="list-disc pl-6 text-amber-800">
                {checked.conflicts.map((s) => (
                  <li key={s.id}>{shiftText(s)}</li>
                ))}
              </ul>
            </>
          )}
          <ChangeList
            title={t('roster.toAdd')}
            count={checked.addedCount}
            items={checked.added.map(shiftText)}
          />
          <ChangeList
            title={t('roster.toRemove')}
            count={checked.removedCount}
            items={checked.removed.map(shiftText)}
          />
          {checked.addedCount === 0 && checked.removedCount === 0 ? (
            <p>{t('roster.nothingToImport')}</p>
          ) : (
            <>
              <ErrorMessage error={apply.error} />
              <button
                type="button"
                disabled={apply.isPending || !file}
                className="self-start rounded bg-slate-800 px-4 py-2 text-white"
                onClick={() => {
                  if (file) {
                    apply.mutate(
                      { ...input, file, revision: checked.revision },
                      {
                        onSuccess: () => {
                          preview.reset();
                        },
                      },
                    );
                  }
                }}
              >
                {t('roster.apply')}
              </button>
            </>
          )}
        </section>
      )}
      {apply.data && (
        <p role="status" className="text-green-800">
          {t('roster.imported', {
            added: apply.data.addedCount,
            removed: apply.data.removedCount,
            kept: apply.data.kept,
          })}
        </p>
      )}
    </div>
  );
}

// ChangeList lists the shifts an import adds or removes, of count in all.
function ChangeList({ title, count, items }: { title: string; count: number; items: string[] }) {
  const { t } = useTranslation();
  if (count === 0) {
    return null;
  }
  return (
    <>
      <h3 className="font-medium">{title}</h3>
      <ul className="list-disc pl-6">
        {items.map((text, i) => (
          <li key={`${String(i)}-${text}`}>{text}</li>
        ))}
      </ul>
      {count > items.length && <p>{t('roster.more', { count: count - items.length })}</p>}
    </>
  );
}
```

Change `src/web/src/screens/RosterScreen.tsx`:

```diff
diff --git a/src/web/src/screens/RosterScreen.tsx b/src/web/src/screens/RosterScreen.tsx
index 1db7634..8188a5c 100644
--- a/src/web/src/screens/RosterScreen.tsx
+++ b/src/web/src/screens/RosterScreen.tsx
@@ -20,6 +20,7 @@ import {
   isMonth,
   monthAt,
 } from '../i18n/format';
+import { RosterImport } from './RosterImport';
 import { ShiftEditor } from './ShiftEditor';
 
 // RosterScreen shows a unit's roster for a month (AC-14): the person's own
@@ -29,7 +30,8 @@ import { ShiftEditor } from './ShiftEditor';
 // month it is now in the organisation's time zone, in which every time is
 // shown (AC-57). The grid scrolls sideways within its own box, so the page
 // itself fits a phone (AC-12). A Roster Manager picks a person's day on the
-// grid to add, change or remove their shifts, and publishes a Draft.
+// grid to add, change or remove their shifts, imports the month from
+// Excel, and publishes a Draft.
 export function RosterScreen() {
   const { t, i18n } = useTranslation();
   const org = useOrg();
@@ -146,6 +148,7 @@ function RosterView({
             : t(roster.canManage ? 'roster.noneManage' : 'roster.none')}
       </p>
       {roster.canManage && roster.status === 'draft' && <PublishBar roster={roster} />}
+      {roster.canManage && <RosterImport roster={roster} types={types} />}
       {mine.length > 0 && (
         <div className="flex flex-col gap-1">
           <h2 className="font-semibold">{t('roster.mine')}</h2>
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck
pnpm test
pnpm build
pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/roster` among the static pages, and its export check finds no inline style.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/api/roster.ts \
  src/web/src/browser.test.ts \
  src/web/src/browser.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/RosterImport.test.tsx \
  src/web/src/screens/RosterImport.tsx \
  src/web/src/screens/RosterScreen.tsx
git commit -m "<ticket> feat: import a roster and download its template in the browser"
```

---

### Task 10: Show in-app notices (AC-14 in part)

Home lists the person's newest notices with the unread count: "The roster
of Ward 5 for November 2026 is published" (in Thai, with the Buddhist-era
year), when, in the organisation's
time zone, and a link to that roster. The link is built from the notice's
unit and month as a path of the app, never a URL the API sends. "Mark all
as read" marks the unread ones shown. Signing out drops the notices from
the cache with all other member data (Plan 3's rule).

**Files:**
- Create: `src/web/src/api/notices.ts`, `src/web/src/components/Notices.tsx`
- Modify: `src/web/src/i18n/en.json`, `src/web/src/i18n/th.json`, `src/web/src/screens/HomeScreen.tsx`
- Test: `src/web/src/components/Notices.test.tsx`, `src/web/src/screens/HomeScreen.test.tsx`, `src/web/src/test/session.ts`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/components/Notices.test.tsx`:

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

const published: Notice = {
  id: '00000000-0000-4000-8000-000000000061',
  kind: 'roster.published',
  createdAt: '2026-10-20T03:00:00Z',
  read: false,
  roster: {
    id: '00000000-0000-4000-8000-000000000040',
    unitId: ward.id,
    unitName: 'Ward 5',
    month: '2026-11',
  },
};

describe('AC-14 in-app notices', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('tells a member their unit’s roster is published, and leads to it', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [published] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'Notices (1 unread)' })).toBeInTheDocument();
    expect(
      screen.getByText('The roster of Ward 5 for November 2026 is published.', { exact: false }),
    ).toBeInTheDocument();
    expect(await screen.findByText('Oct 20, 2026, 10:00')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the roster' })).toHaveAttribute(
      'href',
      `/roster?unit=${ward.id}&month=2026-11`,
    );
  });

  it('marks the unread notices as read', async () => {
    let notices = [published];
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () =>
        json({ unread: notices.filter((n) => !n.read).length, notices }),
      'POST /api/v1/notifications/read': () => {
        notices = [{ ...published, read: true }];
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark all as read' }));
    expect(await screen.findByRole('heading', { name: 'Notices (0 unread)' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Mark all as read' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: '/api/v1/notifications/read',
        body: { ids: [published.id] },
      });
    });
  });

  it('says when there is none', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('No notices yet.')).toBeInTheDocument();
  });
});
```

Change `src/web/src/screens/HomeScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.test.tsx b/src/web/src/screens/HomeScreen.test.tsx
index cbe34db..d4d57a6 100644
--- a/src/web/src/screens/HomeScreen.test.tsx
+++ b/src/web/src/screens/HomeScreen.test.tsx
@@ -118,6 +118,7 @@ describe('the home screen', () => {
       name: 'โรงพยาบาลวัฒนา',
       slug: 'wattana',
       defaultLanguage: 'th',
+      timeZone: 'Asia/Bangkok',
     });
   });
 });
```

Change `src/web/src/test/session.ts`:

```diff
diff --git a/src/web/src/test/session.ts b/src/web/src/test/session.ts
index 3880d28..b81fad8 100644
--- a/src/web/src/test/session.ts
+++ b/src/web/src/test/session.ts
@@ -14,12 +14,18 @@ export function session(overrides: Partial<Session> = {}): Session {
   };
 }
 
-// serve mocks the API: the organisation every page's frame asks for, and
-// the given replies.
+// serve mocks the API: the organisation every page's frame asks for, no
+// notices for the home screen, and the given replies.
 export function serve(replies: Record<string, Reply>) {
   return mockFetch({
     'GET /api/v1/org': () =>
-      json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana', defaultLanguage: 'th' }),
+      json({
+        name: 'โรงพยาบาลวัฒนา',
+        slug: 'wattana',
+        defaultLanguage: 'th',
+        timeZone: 'Asia/Bangkok',
+      }),
+    'GET /api/v1/notifications': () => json({ unread: 0, notices: [] }),
     ...replies,
   });
 }
```

- [ ] **Step 2: Run them and watch them fail**

Run in `src/web`: `pnpm vitest run src/components/Notices.test.tsx src/screens/HomeScreen.test.tsx`

Expected: FAIL; `Notices` and `src/api/notices.ts` do not exist yet.

- [ ] **Step 3: Implement**

Create `src/web/src/api/notices.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap, unwrapEmpty } from './client';
import type { components } from './schema';

export type Notice = components['schemas']['Notification'];

// noticeKeys are the query keys of the person's in-app notices (AC-14).
export const noticeKeys = {
  all: ['notifications'] as const,
};

// useNotices is the person's newest notices, newest first, and how many of
// theirs are unread.
export function useNotices() {
  return useQuery({
    queryKey: noticeKeys.all,
    queryFn: async () => unwrap(await api.GET('/notifications')),
  });
}

// useReadNotices marks the notices ids names as read, and reloads them.
export function useReadNotices() {
  return useChange(noticeKeys.all, async (ids: string[]) => {
    unwrapEmpty(await api.POST('/notifications/read', { body: { ids } }));
  });
}

// noticeLink is the page a notice leads to: a roster notice, the roster's
// unit and month. Every link is a path of the app itself.
export function noticeLink(n: Notice): string | null {
  if (!n.roster) {
    return null;
  }
  return `/roster?${new URLSearchParams({ unit: n.roster.unitId, month: n.roster.month }).toString()}`;
}
```

Create `src/web/src/components/Notices.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { noticeLink, useNotices, useReadNotices } from '../api/notices';
import { useOrg } from '../api/queries';
import { formatInstant, formatMonth } from '../i18n/format';
import { ErrorMessage } from './ErrorMessage';

// Notices lists the person's newest in-app notices, unread first marked as
// such, each leading to what it is about: a published roster of one of
// their units (AC-14). LINE delivery is Plan 9's.
export function Notices() {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const org = useOrg();
  const notices = useNotices();
  const read = useReadNotices();
  const titleId = useId();
  const unread = notices.data?.notices.filter((n) => !n.read).map((n) => n.id) ?? [];
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="font-semibold">
        {t('notices.title', { count: notices.data?.unread ?? 0 })}
      </h2>
      <ErrorMessage error={notices.error ?? read.error} />
      {notices.data?.notices.length === 0 && <p>{t('notices.none')}</p>}
      {notices.data && notices.data.notices.length > 0 && (
        <ul className="flex flex-col gap-2">
          {notices.data.notices.map((n) => {
            const href = noticeLink(n);
            return (
              <li key={n.id} className={n.read ? 'text-slate-600' : 'font-medium'}>
                {!n.read && <span className="sr-only">{t('notices.unread')} </span>}
                {n.roster
                  ? t('notices.rosterPublished', {
                      unit: n.roster.unitName,
                      month: formatMonth(n.roster.month, lng),
                    })
                  : t('notices.other')}
                {org.data && (
                  <span className="block text-sm font-normal text-slate-600">
                    {formatInstant(n.createdAt, org.data.timeZone, lng)}
                  </span>
                )}
                {href && (
                  <Link href={href} className="text-sm font-normal underline">
                    {t('notices.open')}
                  </Link>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {unread.length > 0 && (
        <button
          type="button"
          disabled={read.isPending}
          className="self-start underline"
          onClick={() => {
            read.mutate(unread);
          }}
        >
          {t('notices.markRead')}
        </button>
      )}
    </section>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 78e5e15..0c01190 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -428,5 +428,14 @@
       "shift_overlap": "overlaps another shift of the same person",
       "other": "this cell cannot be used"
     }
+  },
+  "notices": {
+    "title": "Notices ({{count}} unread)",
+    "none": "No notices yet.",
+    "unread": "Unread:",
+    "rosterPublished": "The roster of {{unit}} for {{month}} is published.",
+    "other": "A notice Vein cannot show yet.",
+    "open": "Open the roster",
+    "markRead": "Mark all as read"
   }
 }
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index c3475bd..3b27a4f 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -427,5 +427,14 @@
       "shift_overlap": "ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
       "other": "ใช้ช่องนี้ไม่ได้"
     }
+  },
+  "notices": {
+    "title": "การแจ้งเตือน (ยังไม่อ่าน {{count}})",
+    "none": "ยังไม่มีการแจ้งเตือน",
+    "unread": "ยังไม่อ่าน:",
+    "rosterPublished": "ประกาศตารางเวรของ {{unit}} เดือน{{month}}แล้ว",
+    "other": "การแจ้งเตือนที่ยังแสดงไม่ได้",
+    "open": "เปิดตารางเวร",
+    "markRead": "ทำเครื่องหมายว่าอ่านแล้วทั้งหมด"
   }
 }
```

Change `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index 16b4b6e..426d8da 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -5,9 +5,10 @@ import { useRouter } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { Notices } from '../components/Notices';
 
 // HomeScreen welcomes the signed-in person to their hospital, leads them to
-// their roster (AC-14), and leads a person who may manage the organisation
+// their roster and shows their notices (AC-14), and leads a person who may manage the organisation
 // to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
@@ -28,6 +29,7 @@ export function HomeScreen() {
       <Link href="/roster" className="self-start underline">
         {t('home.roster')}
       </Link>
+      <Notices />
       {session.data?.grants.some((g) => g.permissions.includes('org.manage')) && (
         <Link href="/admin" className="self-start underline">
           {t('home.admin')}
```

- [ ] **Step 4: Run every check**

Run in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck
pnpm test
pnpm build
pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/roster` among the static pages, and its export check finds no inline style.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/api/notices.ts \
  src/web/src/components/Notices.test.tsx \
  src/web/src/components/Notices.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/HomeScreen.test.tsx \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/test/session.ts
git commit -m "<ticket> feat: show in-app notices"
```

---

### Task 11: Prove the roster journey end to end (AC-13, AC-14, AC-15, AC-16, AC-57 end to end)

Through the real `vein-api` server and database, with the month after now
in Bangkok (no fixed date): the Org Admin sets up a ward, two shift types
and three staff, makes Rosa its Roster Manager and invites her and Malee;
Rosa checks a file (one unknown staff ID), imports it as a Draft that
Malee cannot see yet, adds and removes single shifts, and publishes; Malee
has one notice, reads it, and sees her night from 20:00 to 08:00 Bangkok
time; Rosa re-imports with a preview, is refused from an old preview, and
applies; the month's template comes back as the roster. Each subtest runs
on its own `t`, every browser pointed at it, and the sequence stops at the
first failure. The READMEs gain the roster flow and the new packages.

**Files:**
- Modify: `src/server/README.md`, `src/web/README.md`
- Test: `src/server/cmd/vein-api/roster_journey_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/roster_journey_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rosterXLSX is an .xlsx roster for month m: the header numbering its days
// from C1, then a row per staff ID, with its codes by day.
func rosterXLSX(t *testing.T, m roster.Month, rows map[string]map[int]string, order ...string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	header := []any{"Staff ID", "Name"}
	for d := 1; d <= m.Days(); d++ {
		header = append(header, d)
	}
	all := [][]any{header}
	for _, id := range order {
		row := make([]any, 2+m.Days())
		row[0], row[1] = id, id
		for d, codes := range rows[id] {
			row[1+d] = codes
		}
		all = append(all, row)
	}
	for i, r := range all {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// importResult is what a roster import answers, as far as the journey
// reads it.
type importResult struct {
	Applied      bool   `json:"applied"`
	Status       string `json:"status"`
	Revision     int    `json:"revision"`
	AddedCount   int    `json:"addedCount"`
	RemovedCount int    `json:"removedCount"`
	Kept         int    `json:"kept"`
	ProblemCount int    `json:"problemCount"`
	Problems     []struct {
		Line int    `json:"line"`
		Code string `json:"code"`
	} `json:"problems"`
}

type journeyRoster struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Revision int    `json:"revision"`
	People   []struct {
		ID      string `json:"id"`
		StaffID string `json:"staffId"`
	} `json:"people"`
	Shifts []struct {
		ID       string `json:"id"`
		Date     string `json:"date"`
		HolderID string `json:"holderId"`
		StartsAt string `json:"startsAt"`
		EndsAt   string `json:"endsAt"`
	} `json:"shifts"`
}

// AC-13 to AC-16 and AC-57, end to end: a Roster Manager imports, edits and
// publishes next month's roster of their ward, and a nurse of the ward gets
// an in-app notice and sees her shifts in the hospital's time, through the
// real vein-api server and database. The Org Admin vein-api create-org
// invited sets the organisation up first. Vitest checks the screens that
// send these calls.
//
// The subtests are one ordered sequence, each building on the ones before:
// never run them filtered with -run. The sequence stops at the first that
// fails, which reports the failure itself.
func TestAC14ARosterManagerImportsEditsAndPublishesAMonth(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "ros-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Roster Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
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
	admin, rosa, malee := newBrowser(), newBrowser(), newBrowser()
	signIn := func(b *browser, staffID, code string) {
		b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}, http.StatusOK)
		b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
	}
	signIn(admin, "A0001", code[1])
	loc, err := roster.Location("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	month := roster.MonthAt(time.Now(), loc).Next()
	// step runs one subtest of the sequence, pointing every browser at its
	// t, unless an earlier one failed.
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t = t, t, t
			f(t)
		})
	}

	var wardID, rosterPath string
	people := map[string]string{}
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
		}{{rosa, "R001"}, {malee, "N001"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
	})

	file := rosterXLSX(t, month, map[string]map[int]string{
		"N001": {1: "ด", 2: "ช"},
		"N002": {1: "ช", 2: "ช ด"},
		"Z999": {1: "ช"},
	}, "N001", "N002", "Z999")
	step("AC-13/the Roster Manager checks a file: what it adds, and the unknown staff ID it leaves out", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": false, "revision": 0}, http.StatusOK)
		got := decodeAs[importResult](t, raw)
		if got.Applied || got.Status != "none" || got.AddedCount != 5 || got.ProblemCount != 1 || got.Problems[0].Code != "staff_id_unknown" ||
			got.Problems[0].Line != 4 {
			t.Errorf("preview = %s", raw)
		}
		rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
	})

	var draft journeyRoster
	step("AC-13/then imports it, and the valid content is a Draft only Roster Managers see", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": file, "apply": true, "revision": 0}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); !got.Applied || got.Status != "draft" || got.AddedCount != 5 {
			t.Errorf("import = %s", raw)
		}
		_, raw = rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		draft = decodeAs[journeyRoster](t, raw)
		if draft.Status != "draft" || len(draft.Shifts) != 5 {
			t.Errorf("roster = %s", raw)
		}
		_, raw = malee.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		if got := decodeAs[journeyRoster](t, raw); got.Status != "none" || len(got.Shifts) != 0 {
			t.Errorf("Malee sees %s, want no roster yet", raw)
		}
	})

	step("AC-14/AC-15/the Roster Manager edits single shifts of the Draft", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/shifts", map[string]string{"date": month.Date(3), "shiftTypeId": typeOf(t, rosa, "ช"),
			"holderId": people["R001"]}, http.StatusCreated)
		if s := decodeAs[map[string]any](t, raw); s["minRankId"] == "" {
			t.Errorf("shift = %s, want Rosa's rank as its minimum", raw)
		}
		for _, s := range draft.Shifts {
			if s.HolderID == people["N002"] && s.Date == month.Date(2) && strings.Contains(s.StartsAt, "T20:00") {
				rosa.expect(http.MethodDelete, "/api/v1/shifts/"+s.ID, nil, http.StatusNoContent)
			}
		}
	})

	step("AC-14/the Roster Manager publishes it, and the ward's members are told", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		draft = decodeAs[journeyRoster](t, raw)
		_, raw = rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		if got := decodeAs[map[string]any](t, raw); got["status"] != "published" || got["notified"] != float64(3) {
			t.Errorf("publish = %s, want Malee, Suda and Rosa told", raw)
		}
	})

	step("AC-14/AC-57/a nurse of the ward has a notice, and sees her shifts in the hospital's time", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK)
		n := decodeAs[struct {
			Unread  int `json:"unread"`
			Notices []struct {
				ID     string `json:"id"`
				Kind   string `json:"kind"`
				Roster struct {
					UnitName string `json:"unitName"`
					Month    string `json:"month"`
				} `json:"roster"`
			} `json:"notices"`
		}](t, raw)
		if n.Unread != 1 || len(n.Notices) != 1 || n.Notices[0].Kind != "roster.published" || n.Notices[0].Roster.UnitName != "Ward 5" ||
			n.Notices[0].Roster.Month != month.String() {
			t.Fatalf("notices = %s", raw)
		}
		malee.expect(http.MethodPost, "/api/v1/notifications/read", map[string][]string{"ids": {n.Notices[0].ID}}, http.StatusNoContent)
		_, raw = malee.expect(http.MethodGet, rosterPath, nil, http.StatusOK)
		got := decodeAs[journeyRoster](t, raw)
		var night bool
		for _, s := range got.Shifts {
			if s.HolderID == people["N001"] && s.Date == month.Date(1) {
				night = s.StartsAt == month.Date(1)+"T20:00:00+07:00" && s.EndsAt == month.Date(2)+"T08:00:00+07:00"
			}
		}
		if got.Status != "published" || len(got.Shifts) != 5 || !night {
			t.Errorf("Malee's roster = %s, want it published, her night 20:00 to 08:00 Bangkok time", raw)
		}
	})

	step("AC-16/a re-import of the published roster is previewed first, then applied as previewed", func(t *testing.T) {
		less := rosterXLSX(t, month, map[string]map[int]string{"N001": {1: "ด", 2: "ช"}, "N002": {1: "ช"}, "R001": {3: "ช"}},
			"N001", "N002", "R001")
		_, raw := rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": false, "revision": 0}, http.StatusOK)
		preview := decodeAs[importResult](t, raw)
		if preview.Status != "published" || preview.Kept != 4 || preview.RemovedCount != 1 || preview.AddedCount != 0 {
			t.Fatalf("preview = %s", raw)
		}
		resp, raw := rosa.do(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": true, "revision": preview.Revision - 1})
		if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "roster_changed") {
			t.Errorf("an import from an old preview = %d %s, want 409 roster_changed", resp.StatusCode, raw)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": less, "apply": true, "revision": preview.Revision}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); !got.Applied || got.Status != "published" || got.RemovedCount != 1 {
			t.Errorf("import = %s", raw)
		}
	})

	step("AC-13/the month's template comes back as the roster", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, rosterPath+"/template", nil, http.StatusOK)
		tmpl := decodeAs[struct {
			FileName string `json:"fileName"`
			File     []byte `json:"file"`
		}](t, raw)
		if tmpl.FileName != "Ward 5 "+month.String()+".xlsx" {
			t.Errorf("fileName = %q", tmpl.FileName)
		}
		_, raw = rosa.expect(http.MethodPost, rosterPath+"/import", map[string]any{"file": tmpl.File, "apply": false, "revision": 0}, http.StatusOK)
		if got := decodeAs[importResult](t, raw); got.Kept != 4 || got.AddedCount != 0 || got.RemovedCount != 0 || got.ProblemCount != 0 {
			t.Errorf("the template imported again = %s, want everything kept", raw)
		}
	})
}

// typeOf returns the ID of the shift type with code, as b lists them.
func typeOf(t *testing.T, b *browser, code string) string {
	t.Helper()
	_, raw := b.expect(http.MethodGet, "/api/v1/shift-types", nil, http.StatusOK)
	for _, st := range decodeAs[[]struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}](t, raw) {
		if st.Code == code {
			return st.ID
		}
	}
	t.Fatalf("shift types = %s, want %s", raw, code)
	return ""
}
```

- [ ] **Step 2: Run them and watch them fail**

Run (in `src/server`): `go test -count=1 -run TestAC14ARosterManagerImportsEditsAndPublishesAMonth ./cmd/vein-api/`

Expected: it passes once written, since Tasks 1–10 built what it drives;
check that it fails by breaking a step, for example publishing with
`revision` 0, then restore it.

- [ ] **Step 3: Implement**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index b7b9c5d..0239f82 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -117,6 +117,15 @@ shift types, people (an `.xlsx` staff list, `POST /api/v1/people/import`),
 roles, the rules and the settings. Staff IDs match ignoring the case of A
 to Z, at sign-in and in an import (migration 0011).
 
+A Roster Manager then fills a unit's month at `/roster`: they download the
+month's template (`GET /api/v1/units/{id}/rosters/{month}/template`), type
+the shift codes, check the file and import it
+(`POST /api/v1/units/{id}/rosters/{month}/import`, previewed with
+`"apply": false`), edit single shifts, and publish the Draft
+(`POST /api/v1/rosters/{id}/publish`). Each active member of the unit then
+gets an in-app notice (`GET /api/v1/notifications`). Times are worked out
+and shown in the organisation's time zone, `Asia/Bangkok` by default.
+
 ### Without Docker
 
 Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
@@ -228,7 +237,11 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/org` | Organisations, the unit tree, trading boundaries, settings and the setup checklist |
 | `internal/track` | Profession tracks and rank ladders |
 | `internal/people` | Staff and unit memberships, and applying an import |
+| `internal/sheet` | Reading the first sheet of an `.xlsx` file within set bounds, which both imports share |
 | `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
+| `internal/roster` | Rosters and shifts: months, shift times in the organisation's time zone, the checks a shift passes, and what an import does |
+| `internal/rosterimport` | Reading an `.xlsx` roster and matching its staff IDs and codes; writing the month's template |
+| `internal/notice` | The in-app notices a person gets |
 | `internal/shifttype` | Shift types and which one a roster code means at a unit |
 | `internal/auth` | Password and code hashing, credentials, sessions |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
```

Change `src/web/README.md`:

```diff
diff --git a/src/web/README.md b/src/web/README.md
index 44a52c5..227f3db 100644
--- a/src/web/README.md
+++ b/src/web/README.md
@@ -45,15 +45,15 @@ A test that proves an acceptance criterion names it in its `describe` or `it` ti
 
 ## Layout
 
-| Path             | Holds                                                                                                                                                                                                                                                     |
-| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
-| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`. No dynamic segments: a static export has none |
-| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                           |
-| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                                                              |
-| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`)                                                                                                          |
-| `src/i18n`       | i18next setup and the texts, `th.json` (default) and `en.json`                                                                                                                                                                                            |
-| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen, behind one object tests can watch                                                                                                                                     |
-| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, session fixtures, and the render helper                                                                                                                                                 |
-| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                                                              |
+| Path             | Holds                                                                                                                                                                                                                                                                                                                                              |
+| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
+| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password; the setup screens are under `(member)/admin`, the roster at `(member)/roster`. No dynamic segments: a static export has none; IDs and the month go in the query string, through nuqs |
+| `src/screens`    | One Client Component per screen, with its tests                                                                                                                                                                                                                                                                                                    |
+| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                                                                                                                                                                                                       |
+| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`; the setup screens' in `admin.ts`, the roster's in `roster.ts`, the notices' in `notices.ts`)                                                                                                                                        |
+| `src/i18n`       | i18next setup, the texts, `th.json` (default) and `en.json`, and `format.ts`, which shows dates in Thai with Buddhist-era years and times in the organisation's time zone                                                                                                                                                                          |
+| `src/browser.ts` | What the app asks of the browser itself, such as leaving for LINE's consent screen or saving a file, behind one object tests can watch                                                                                                                                                                                                             |
+| `src/test`       | Test setup, the `fetch` mock, the stand-ins for `next/navigation` and nuqs's adapter, session and roster fixtures, and the render helper                                                                                                                                                                                                           |
+| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                                                                                                                                                                                                       |
 
 Never add a `src/pages` folder: beside `app`, Next reads it as the Pages Router and `next build` fails.
```

- [ ] **Step 4: Run every check**

Run in `src/server`:

```sh
gofmt -l . && go vet ./...
go test -count=1 ./cmd/vein-api/
go test -race -count=1 ./...
```

Then in `src/web`: `pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api`.

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/roster_journey_test.go \
  src/web/README.md
git commit -m "<ticket> test: prove the roster journey end to end"
```

---

## Spec coverage

Tests named with each AC id are what `.claude/scripts/ac_coverage.py`
counts: the Go tests through `--run`, the Vitest tests through
`--results src/web/test-results/vitest.json`. At the end of Task 11 it
counted, in the verification copy, 62 passing tests naming AC-13, 49
AC-14, 28 AC-15, 8 AC-16 and 17 AC-57.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-13 Import validation | The template (Tasks 6, 9); reading and matching a file (Task 3); a preview reporting unknown staff IDs, unknown codes, overlapping shifts and non-members by line and column, then saving the valid content as a Draft (Tasks 5, 9); single shifts checked the same way (Task 2) | `TestAC13*`, Vitest `AC-13 …`, journey `AC-13/…` | None |
| AC-14 Draft and publish | Single-shift edits of a Draft (Tasks 2, 8); a Draft only Roster Managers see; publishing once, at the revision seen (Tasks 4, 8); members see the published roster (Task 7) and get an in-app notice (Tasks 4, 10) | `TestAC14*`, Vitest `AC-14 …`, `TestAC14ARosterManagerImportsEditsAndPublishesAMonth` | "Can be traded" is Plan 8's; LINE delivery of the notice is Plan 9's |
| AC-15 Shift rank | The track is the type's and the minimum rank defaults to the holder's, by hand and by import, enforced by the database (Tasks 1, 2, 5, 8) | `TestAC15*`, Vitest `AC-15 …` (titles), journey `AC-14/AC-15/…` | Keeping the minimum rank through a trade, and vacancies (AC-32), are Plan 8's; the column already survives a holder change |
| AC-16 Re-import after publish | A preview of the changes; traded shifts and vacancies never changed and listed as conflicts; applied only as previewed (Tasks 5, 6, 9) | `TestAC16*`, Vitest `AC-16 …`, journey `AC-16/…` | Trades that set `traded_at` are Plan 8's; the tests set it directly |
| AC-17 Editing a listed shift | Not here: listings do not exist yet. Seams in `changeShift`, `removeShift` and the import mark where Plan 8 cancels a listing and tells everyone involved | — | **Plan 8** |
| AC-57 Time zone | Shift times worked out in the organisation's zone, across midnight (Task 1); answered with its offset and zone (Task 2); shown in it whatever the browser's zone, and the current month taken from it (Task 7) | `TestAC57*`, Vitest `AC-57 …`, journey `AC-14/AC-57/…` | Comparing times for cutoffs and rules is Plans 7–8's, on the same instants |

Also proved along the way, owned by other plans: AC-06 and AC-58 for
every new route and table (the 403 case per permitted route, the tenant
policy guard, another organisation's IDs reading as missing); AC-11
Buddhist-era dates and AC-12 a page that fits a phone, for the roster
screen; AC-50 events for every roster change (the viewer is Plan 9's).

## Not in this plan

- **Plan 5:** the dashboard, calendar and list views of a person's shifts
  across units, and their Buddhist-era dates elsewhere in the app.
- **Plan 7:** rules (rest hours, maximum hours) when a shift is rostered;
  only overlaps are refused here.
- **Plan 8:** listings, trades and vacancies, which set `holder_id`,
  `traded_at` and NULL holders; AC-17's cancellation of a listing when its
  shift is edited or removed; refusing edits that would break a trade in
  progress.
- **Plan 9:** LINE delivery of notices, notices for later changes to a
  published roster, and the audit viewer.
- **Left out, not needed by an AC:** unpublishing a roster; copying last
  month; shift colours in the grid (the codes are shown; colour needs SVG
  under the CSP); bulk editing in the grid; shadcn/ui.

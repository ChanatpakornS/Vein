# Vein M1 Plan 7 — Rule Engine Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-072. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Vein knows every M1 rule, and an Org Admin sets them. After this
plan:
- one Go function checks a trade against every M1 rule of AC-44 on the
  taker's whole published schedule after the trade, in every unit, and
  the trade quota for the holder too (AC-42, AC-45). Each result records
  the rule, the limit and the actual value, and each limit is exact to the
  minute (AC-46);
- a report says what each severity means: Block stops the request, pick
  and approval; Override needs an override at approval; Warn only warns;
  Off is not checked (AC-41);
- rules are set per track and unit, inherited by the units below, and
  locked so that no unit below can change them. Where the shift's unit and
  the taker's home unit resolve differently, the stricter value applies
  (AC-43);
- a new organisation's tracks start from AC-44's defaults, Nursing's or
  Medicine's, and the rules step of the setup checklist (AC-07) shows a
  track's rules at any unit, says where each comes from, and changes,
  locks and clears them, in Thai and English.

Requests, picks and approvals do not exist yet. Plan 8 (trading) calls the
check this plan builds, counts each person's trades and pending trades,
and shows the results.

**Architecture:**
- **One new package, `internal/rules`, in three layers.**
  - **Measuring:** `measure.go` turns a schedule into durations and
    counts: rest, continuous duty, the most work in any 168-hour window,
    and days in a row. It has no settings, so it is tested on its own.
  - **Evaluating:** `rules.go` and `evaluate.go`. The rule names,
    severities, AC-44's two default profiles, and `Evaluate`, a pure
    function from a trade and both parties' settings to a `Report`. It
    calls `eligibility.Evaluate` and adds its failures as results, so
    every check has one result shape (the roadmap's eligibility
    convention).
  - **Resolving and storing:** `resolve.go` walks the unit tree from the
    root to the shift's unit, applies locks, and takes the stricter of the
    shift's unit and the home unit. `store.go` reads and writes the rows
    of migration 0018. `check.go` loads everything from PostgreSQL for one
    trade and calls `Evaluate`; this is the function Plan 8 calls.
- **Defaults in Go, changes in the database.** As with the permission
  catalogue (migration 0009), the rule names, the defaults and every bound
  live in Go. `rule_settings` stores only what an organisation changed:
  one row per track, unit and rule, with an optional lock.
  `tracks.rule_defaults` says which of AC-44's two columns a track starts
  from.
- **The always-on checks are not settings.** Eligibility, no overlapping
  shifts and the trade cutoff always run at Block. The cutoff's hours stay
  org-wide in Settings (AC-08, Plan 3).
- **Four routes, one screen.** `GET /api/v1/rules`, `PUT .../defaults`,
  and `PUT` and `DELETE /api/v1/rules/{trackId}/{unitId}/{rule}`, all
  under `org.manage` at the unit. `RulesScreen`, once the read-only table
  of VEIN-040, becomes the editor. Its form is `RuleForm`.
- **No change to trades, rosters or listing views.** The roster package
  gains one read (`roster.GetScheduled`, `roster.ScheduleOf`) of published
  shifts with their type code, for the check.

**Tech stack:** as Plan 6: Go 1.25, pgx v5, PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next, Vitest.
**No Go or npm package is added**; `go.mod`, `go.sum` and
`pnpm-lock.yaml` do not change.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-41 to AC-46; AC-07, AC-08, AC-22 and AC-57 for context).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md),
  row 7, and the eligibility convention.
- Plan 3, which built the setup checklist and its read-only rules step
  (D7, VEIN-040):
  [`2026-10-08-vein-m1-plan-3-admin-setup.md`](2026-10-08-vein-m1-plan-3-admin-setup.md).
- Plan 4, whose `internal/eligibility` and rosters this plan reads:
  [`2026-10-09-vein-m1-plan-4-roster.md`](2026-10-09-vein-m1-plan-4-roster.md).
- The wiki page [`docs/wiki/rule-engine.md`](../wiki/rule-engine.md), and
  the requirements session
  [`docs/raw/2026-10-03-vein-m1-requirements-session.md`](../raw/2026-10-03-vein-m1-requirements-session.md),
  rows 1 to 9 of the rule table.
- `src/server/README.md`: the commands, the settings and the tenancy rules.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md`, and the web standards that
  `AGENTS.md` names for `.ts` and `.tsx` files.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says.
- A test that proves an AC carries its id: `TestAC43…`, a subtest
  `AC-43/…`, or a Vitest `describe` or `it` starting `AC-43`.
- Every tenant table follows the README's tenancy rules: `org_id DEFAULT
  current_org_id()`, composite keys and foreign keys with `org_id`, named
  constraints, row-level security with the one `tenant_isolation` policy
  on `current_org_id()`. `TestAC58EveryTableHasTheTenantPolicy` guards it.
- Migrations are forward-only, and each is pinned by its SHA-256 in
  `internal/db/migration_pins_test.go`.
- Every route is in `routes.go` and `openapi.json`
  (`TestRoutesMatchTheContract`). Every permitted route has a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403`. Every
  error code has a text in `th.json` and `en.json`
  (`TestEveryErrorCodeHasATextInBothLanguages`).
- A task that changes `openapi.json` runs `pnpm gen:api` and commits
  `src/web/src/api/schema.ts` with it, so `pnpm check:api` passes after
  every task. The generated file is not printed here.
- The web app uses TanStack Query for the server's data and
  `useQueryParams` for the query string (not nuqs). A page that reads the
  query string renders inside a Suspense boundary. The CSP allows no
  inline style. Every text is in `th.json` and `en.json`; Thai dates show
  the Buddhist-era year (this plan adds no date).
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was written and run in a
throwaway clone of the repository at VEIN-072's state (commit `f7101e7`),
task by task, on PostgreSQL 16 in a scratch database.
- **Go:** after each task, `gofmt -l`, `go vet` and the tests of the
  packages it touches passed. After Task 9, `go test -race -count=1 ./...`
  passed: 20 packages, `internal/rules` new among them. `go.mod` and
  `go.sum` did not change.
  - In one of two runs of the whole suite, two query-plan tests of
    `internal/db`, `TestAC05AC58Migration0011Cases` case 45 and
    `TestAC21Migration0017AuditTargetsIndex` case 3, failed: the planner
    chose another index while other packages loaded the same database. The
    package passed alone twice, and the whole suite passed on the next
    run. They test migrations 0011 and 0017, which this plan does not
    touch, so this is an existing flake, not this plan's.
  - `golangci-lint run ./...` reports 32 existing issues in files this
    plan does not touch, and none in its own.
- **Measuring and evaluating:** each comparison in `measure.go` and
  `evaluate.go` (`<` and `<=`, `>` and `>=`) was flipped by hand, one at a
  time, and a test failed for each flip.
- **Web:** after each of Tasks 6 to 8, `pnpm format:check`, `lint`,
  `typecheck`, `test`, `build` and `check:api` passed. After Task 8: 46
  test files, 607 tests.
- **Unverified:** the screens in a real browser. Plan 5's Playwright
  suite (`pnpm test:e2e`) was not run, and Tasks 7 and 8 add no
  Playwright test. Vitest with jsdom checks the screens.
- **Reproduction:** applying this document's blocks in order to a fresh
  clone at `f7101e7` (new files written, diffs through `git apply`, then
  `pnpm gen:api`) gave exactly the verified tree. The red runs of each
  test-first step were not recorded. The expected failures given are the
  compile errors the missing names cause, or the failing pin.

---

## Decisions

Under the gate waiver of 2026-10-04, the orchestrator adopts the
recommended answer of each decision and records it. None needs an outside
account, a cost or a supplier, so no task waits; open questions 1 to 10
ask the product owner to confirm the readings of the story.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where do rule settings live? | **In `rule_settings`, one row per track, unit and rule, with a lock; names, defaults and bounds in Go** (migration 0018). A unit without a row inherits; clearing a rule deletes the row. | As with the permission catalogue: the schema stores only an organisation's changes, so a new default needs no migration. |
| D2 | How does a track pick Nursing's or Medicine's defaults (AC-44)? | **A column, `tracks.rule_defaults`, `nursing` unless changed; an Org Admin of the root switches it on the rules screen.** Every existing track starts from Nursing's. (Open question 1) | AC-44 gives two columns but not how a track chooses. A track (Plan 3) is the career line, which is what decides the column. |
| D3 | What does "ชบ ≤ 2" count? | **Days in a calendar month on which a person works both a ช and a บ shift (a double shift), at most 2.** The rule is a list of lines, each a set of shift codes and a most days a month, so an Org Admin can add "ด ≤ 8". (Open question 2) | The requirements session lists it with no definition. A double ช+บ day is the common reading in Thai wards; one code per line covers the plain count. |
| D4 | What is "the stricter value" when the shift's unit and the home unit differ (AC-43)? | **Each part on its own: the stricter severity (Block, Override, Warn, Off, in that order) and the stricter limit** (the longer minimum rest, the lower maximum; for the type quota, the lower maximum of each line, lines of both kept). If one side has a check Off, the other side's setting applies whole. (Open question 3) | Simple to explain and to test, and never laxer than either side. |
| D5 | Which unit's toggles apply? | **The shift's unit's.** `reason` and `on_top` are not checks: they shape Plan 8's release and on-top screens for that shift. | No toggle is stricter than another. |
| D6 | Where is the cutoff set, and does a trade exactly at it pass? | **It stays org-wide in Settings, always Block. A trade is allowed only while more than the cutoff is left before the shift starts: exactly 24h left fails.** (Open question 5) | AC-08 sets one cutoff per organisation, and AC-44 lists it as always-on. "Cutoff before shift start" reads as reached at the boundary. |
| D7 | Are limits inclusive? | **Yes: a minimum is met at exactly the limit, a maximum allowed at exactly the limit, to the minute.** | AC-46: 11h00 passes and 10h59 fails. Limits are stored in whole minutes. |
| D8 | Does a schedule that already breaks a rule fail every trade? | **No: a check fails only where the trade adds to it.** The rest, duty, window or run of days that holds the traded shift, or a month the shift counts in. (Open question 6) | A roster published with a violation (Plan 4 has no rule checks) must not block every trade a person makes that month. |
| D9 | What is the taker's schedule? | **Published shifts only, in every unit and every track**, from 64 days before the shift to 64 days after it. Plan 8 adds approved and pending trades. Drafts do not count. (Open question 7) | A Draft is not a schedule anyone works yet (Plan 4, D14). 64 days covers 31 days in a row, the 168-hour window and the whole month either side. |
| D10 | Which rules run for the holder? | **The trade quota only.** Giving a shift away cannot raise rest, duty, hours, days or a shift-type count. (Open question 4) | AC-42: "Quota rules also run for the holder"; of the two quotas, only the trade quota can rise for them. |
| D11 | How do locks combine? | **The highest lock on the path wins. Setting a rule below a lock is refused (409 `rule_locked`). A row below a lock is kept, not counted, and the screen says so.** | AC-43: "unless an ancestor locked it". Keeping the row means unlocking restores what the unit had. |
| D12 | Who may set rules? | **`org.manage` at the unit, for the unit and its subtree (AC-06). Changing a track's defaults needs `org.manage` at the root**, since it changes every unit's. | As every other setup route. A ward's Org Admin cannot loosen a rule set above them while it is locked. |
| D13 | What is audited (AC-50)? | **`rule.set`, `rule.cleared` and `rule.defaults_changed`, with the value before and after, aimed at the track, scoped to the unit.** | The audit log already shows a track's history (Plan 5); the unit scope lets a ward's admin see their own changes. |
| D14 | What does Plan 8 call? | **`rules.Check(ctx, tx, rules.Request)`, which returns a `Report` with `Outcome`, `CanRequest` and `CanApprove`.** The caller gives each party's trade count for the month (`TakerTrades`, `HolderTrades`); Plan 8 counts them. | Trades do not exist before Plan 8; the seam is fixed now and tested with given counts. |
| D15 | What becomes of VEIN-040's read-only rules tests? | **They are replaced.** The developer test and the QA test that said nothing on the rules page can edit give way to the tests of Tasks 7 and 8, which check the same defaults and the editing that replaces read-only. (Open question 10) | Plan 3's D7 made the step read-only "until Plan 7"; those tests assert the old behaviour. |
| D16 | What bounds does a value have? | **Rest and duty 1 minute to 48 hours; the 7-day maximum 1 minute to 168 hours; days in a row 1 to 31; trades 0 to 100 a month; the type quota 1 to 10 lines, each of 1 to 4 different codes and 0 to 31 days.** (Open question 8) | Wide enough for any ward and narrow enough to catch a typo. A trade quota of 0 forbids trading. |
| D17 | "7 (6 for private hospitals)" for days in a row? | **AC-44's 7 for every organisation; a private hospital sets 6 at its root.** (Open question 9) | The story's table says 7; the requirements session's "6 private" has no field that tells a hospital is private. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| Plan 3, D7 (VEIN-040) | "The rules step shows the defaults read-only until Plan 7" | 7, 8 |
| Plan 3, `setup_journey_test.go` | "Before Plan 7 the rules step only shows AC-44's defaults: marking it done is all it offers" | 9 |
| Roadmap, eligibility convention | "The rule engine (Plan 7) adds its results to the same result shape" | 2 |
| Plan 4, `eligibility` | One pure function for every caller | 2, 5 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size |
|---|---|---|---|---|
| 1 | Measure a schedule | AC-45 (quota months and pending trades → 2 and Plan 8), AC-46 for rest | VEIN-072 | S |
| 2 | Evaluate the M1 rules | AC-41 (enforcing at request, pick and approval, and the icons → Plan 8), AC-42 on a given schedule, AC-44 defaults, AC-45 quotas (pending trades → Plan 8), AC-46 | 1 | M |
| 3 | Resolve settings with inheritance, locks and the stricter value | AC-43 (stored → 4) | 2 | S |
| 4 | Store rule settings | AC-43, AC-44 (a track's defaults); AC-58 | 3 | M |
| 5 | Check a trade on PostgreSQL | AC-42 on the published schedule (when it runs: browse, request, pick, approve → Plan 8), AC-43 finished | 4 | M |
| 6 | Edit rules over the API | AC-43, AC-44 through the API; AC-06, AC-50, AC-58 for the new routes | 5 | M |
| 7 | Show a track's rules in the browser | AC-44 finished, AC-43 shown, AC-07 (editing → 8) | 6 | M |
| 8 | Change, lock and clear rules in the browser | AC-43 in the browser | 7 | M |
| 9 | Prove the rules step end to end | AC-07 finished for Plan 7; AC-43, AC-44 through the real server | 8 | S |

The tickets run one at a time, in this order: each task builds on the
names of the one before, and Tasks 6 to 8 change the same text files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/rules/doc.go` | The package's purpose | 1 |
| `src/server/internal/rules/measure.go` | Rest, continuous duty, the 168-hour window, days in a row | 1 |
| `src/server/internal/rules/rules.go` | Rule names, severities, settings, AC-44's two profiles | 2 |
| `src/server/internal/rules/evaluate.go` | `Evaluate`, results, `Report` and its outcome | 2 |
| `src/server/internal/rules/resolve.go` | Inheritance, locks, the stricter value | 3 |
| `src/server/internal/db/migrations/0018_rule_settings.sql` | `rule_settings`, `tracks.rule_defaults` | 4 |
| `src/server/internal/db/migration_pins_test.go` | 0018's pin | 4 |
| `src/server/internal/rules/validate.go`, `store.go` | Bounds; reading and writing settings | 4 |
| `src/server/internal/roster/schedule.go` | A published shift with its code; a person's published schedule | 5 |
| `src/server/internal/rules/check.go` | One trade, checked from the database: Plan 8's seam | 5 |
| `src/server/internal/httpapi/rules.go`, `routes.go`, `errors.go`, `openapi.json` | The four routes, their errors and contract | 6 |
| `src/server/internal/httpapi/vein023_acceptance_test.go` | The 403 sweep's cases for the new routes | 6 |
| `src/web/src/api/rules.ts`, `schema.ts` | The rules' queries and changes | 6–8 |
| `src/web/src/screens/RulesScreen.tsx`, `RuleForm.tsx` | The rules step: the table and the form | 7, 8 |
| `src/web/app/(member)/admin/rules/page.tsx` | The page, inside Suspense | 7 |
| `src/web/src/i18n/th.json`, `en.json` | Error texts; the rules screen's texts | 6–8 |
| `src/web/src/test/rules.ts` | A track's default rules, for the screen tests | 7 |
| `src/server/cmd/vein-api/setup_journey_test.go` | The rules step, through the real server | 9 |
| `*_test.go`, `*.test.tsx` | The tests | 1–9 |

---

### Task 1: Measure a schedule (AC-45, AC-46)

Every rule of AC-44 but the quotas is a measurement of a schedule. This
task measures; it knows no limit and no setting.

- **A schedule is a list of spans** (`Span{Start, End}`), in any order,
  possibly overlapping; time two spans share counts once.
- **Continuous duty:** spans with a gap under 1 hour (`ContinuousGap`)
  are one duty. `DutyAround` is the length of the duty holding a span,
  first start to last end.
- **Rest:** `RestAround` is the shorter of the gaps before and after the
  duty holding a span, so rest is always measured between duties, never
  inside one (a 30-minute gap is duty, not rest).
- **Any 7 days:** `MostInWindow` is the most work in any 168-hour window
  that holds part of the span. The most is reached by a window that
  starts as some work starts or ends as some work ends, so only those are
  measured.
- **Days in a row:** `DaysInARow` counts calendar days in the
  organisation's zone with any shift time; a night shift counts on both
  days it touches, and a shift ending at midnight does not touch the next
  day.

**Files:**
- Create: `src/server/internal/rules/doc.go`, `src/server/internal/rules/measure.go`
- Test: `src/server/internal/rules/measure_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rules/measure_test.go`:

```go
package rules_test

import (
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// bangkok is the organisations' default zone (AC-57).
var bangkok = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		panic(err)
	}
	return loc
}()

// at is 2026-11-<day> hh:mm in Bangkok.
func at(day, hh, mm int) time.Time { return time.Date(2026, time.November, day, hh, mm, 0, 0, bangkok) }

// span is a shift starting at start and lasting d.
func span(start time.Time, d time.Duration) rules.Span {
	return rules.Span{Start: start, End: start.Add(d)}
}

const h = time.Hour

// AC-45: rest is the gap between one duty's end and the next one's start,
// and shifts with a gap under one hour are one continuous duty.
func TestAC45RestAndContinuousDuty(t *testing.T) {
	morning := span(at(10, 7, 0), 8*h) // 07:00–15:00
	for _, c := range []struct {
		name     string
		others   []rules.Span
		rest     time.Duration
		hasRest  bool
		duty     time.Duration
		duties   int
		forShift rules.Span
	}{
		{name: "AC-45/a shift alone has no rest to measure", duty: 8 * h, duties: 1, forShift: morning},
		{name: "AC-45/rest runs from the end of the shift before to the start",
			others: []rules.Span{span(at(9, 20, 0), 10*h)}, rest: h, hasRest: true, duty: 8 * h, duties: 2},
		{name: "AC-45/the shorter rest of the two sides counts",
			others: []rules.Span{span(at(9, 15, 0), 8*h), span(at(10, 23, 0), 8*h)}, rest: 8 * h, hasRest: true, duty: 8 * h, duties: 3},
		{name: "AC-45/a gap of 59 minutes joins two shifts into one duty",
			others: []rules.Span{span(at(10, 15, 59), 8*h)}, duty: 16*h + 59*time.Minute, duties: 1},
		{name: "AC-45/a gap of exactly one hour is rest between two duties",
			others: []rules.Span{span(at(10, 16, 0), 8*h)}, rest: h, hasRest: true, duty: 8 * h, duties: 2},
		{name: "AC-45/a night shift across midnight is measured in elapsed time",
			others: []rules.Span{span(at(9, 20, 0), 12*h)}, rest: 23 * h, hasRest: true, duty: 8 * h, duties: 2,
			forShift: span(at(11, 7, 0), 8*h)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := morning
			if c.forShift != (rules.Span{}) {
				s = c.forShift
			}
			schedule := append([]rules.Span{s}, c.others...)
			rest, ok := rules.RestAround(schedule, s)
			if ok != c.hasRest || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v, %v", rest, ok, c.rest, c.hasRest)
			}
			if got := rules.DutyAround(schedule, s); got != c.duty {
				t.Errorf("DutyAround = %v, want %v", got, c.duty)
			}
			if got := len(rules.Duties(schedule)); got != c.duties {
				t.Errorf("Duties = %d, want %d", got, c.duties)
			}
		})
	}
}

// AC-46: with a minimum rest of 11 hours, a gap of exactly 11h00 is rest
// enough and 10h59 is not; the measure is exact to the minute.
func TestAC46RestIsMeasuredToTheMinute(t *testing.T) {
	night := span(at(9, 20, 0), 12*h) // ends 08:00 on the 10th
	for _, c := range []struct {
		name  string
		start time.Time
		rest  time.Duration
	}{
		{"AC-46/a gap of 11h00", at(10, 19, 0), 11 * h},
		{"AC-46/a gap of 10h59", at(10, 18, 59), 10*h + 59*time.Minute},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := span(c.start, 8*h)
			rest, ok := rules.RestAround([]rules.Span{night, s}, s)
			if !ok || rest != c.rest {
				t.Errorf("RestAround = %v, %v; want %v", rest, ok, c.rest)
			}
		})
	}
}

// AC-45: "any 7 days" is every rolling 168-hour window that holds part of
// the shift, wherever it starts, not calendar weeks.
func TestAC45AnySevenDaysIsEveryRolling168HourWindow(t *testing.T) {
	// Seven 12-hour nights, the 1st to the 7th, then a day off.
	var nights []rules.Span
	for d := 1; d <= 7; d++ {
		nights = append(nights, span(at(d, 20, 0), 12*h))
	}
	for _, c := range []struct {
		name  string
		shift rules.Span
		most  time.Duration
	}{
		// The window from 20:00 on the 1st holds all seven nights (84h) and
		// the first 8 hours of a shift from 12:00 on the 8th.
		{"AC-45/a window across a calendar week boundary counts both sides", span(at(8, 12, 0), 12*h), 84*h + 8*h},
		{"AC-45/a window that cannot reach the first night leaves it out", span(at(9, 9, 0), 8*h), 72*h + 8*h},
		{"AC-45/a shift a whole window after the last one is alone", span(at(15, 8, 0), 8*h), 8 * h},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, nights...)
			if got := rules.MostInWindow(schedule, c.shift); got != c.most {
				t.Errorf("MostInWindow = %v, want %v", got, c.most)
			}
		})
	}
	t.Run("AC-45/time two shifts share counts once", func(t *testing.T) {
		a, b := span(at(10, 7, 0), 8*h), span(at(10, 11, 0), 8*h)
		if got := rules.MostInWindow([]rules.Span{a, b}, b); got != 12*h {
			t.Errorf("MostInWindow = %v, want 12h", got)
		}
	})
}

// AC-45: consecutive working days count calendar days with any shift time,
// in the organisation's zone; a night shift touches two days.
func TestAC45ConsecutiveDaysCountCalendarDaysWithShiftTime(t *testing.T) {
	for _, c := range []struct {
		name   string
		others []rules.Span
		shift  rules.Span
		want   int
	}{
		{"AC-45/a day shift alone is one day", nil, span(at(10, 7, 0), 8*h), 1},
		{"AC-45/a night shift counts on both days it touches", nil, span(at(10, 20, 0), 12*h), 2},
		{"AC-45/a shift that ends at midnight does not touch the next day", nil, span(at(10, 16, 0), 8*h), 1},
		{"AC-45/days before and after the shift join its run",
			[]rules.Span{span(at(8, 7, 0), 8*h), span(at(9, 7, 0), 8*h), span(at(11, 7, 0), 8*h)}, span(at(10, 7, 0), 8*h), 4},
		{"AC-45/a day off ends the run",
			[]rules.Span{span(at(7, 7, 0), 8*h), span(at(9, 7, 0), 8*h)}, span(at(10, 7, 0), 8*h), 2},
		{"AC-45/the days are Bangkok's, not UTC's",
			// 06:00 Bangkok on the 11th is 23:00 UTC on the 10th.
			[]rules.Span{span(at(11, 6, 0), 2*h)}, span(at(10, 7, 0), 8*h), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			schedule := append([]rules.Span{c.shift}, c.others...)
			if got := rules.DaysInARow(schedule, c.shift, bangkok); got != c.want {
				t.Errorf("DaysInARow = %d, want %d", got, c.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/rules
```

Expected: the build fails: `no non-test Go files in …/internal/rules`.
The tests are in package `rules_test`, so they use only what the package
exports.

- [ ] **Step 3: Write the package**

Create `src/server/internal/rules/doc.go`:

```go
// Package rules is the rule engine (AC-41 to AC-46): the M1 rules, their
// settings per track and unit, and the checks a trade runs on the taker's,
// and for quotas the holder's, whole schedule after the trade. Its results
// extend the structural checks of package eligibility to one result shape.
package rules
```

Create `src/server/internal/rules/measure.go`:

```go
package rules

import (
	"slices"
	"time"
)

// Span is one stretch of work, from Start up to but not including End.
type Span struct {
	Start, End time.Time
}

// ContinuousGap is the shortest break that ends a duty: shifts with a gap
// under it count as one continuous duty (AC-45).
const ContinuousGap = time.Hour

// Window is the length of the rolling window "any 7 days" means: every
// 168-hour stretch, wherever it starts (AC-45).
const Window = 168 * time.Hour

// sorted returns a copy of spans by start, then end.
func sorted(spans []Span) []Span {
	out := slices.Clone(spans)
	slices.SortFunc(out, func(a, b Span) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return a.End.Compare(b.End)
	})
	return out
}

// merge joins spans whose gap is under gap into one, in time order. A gap of
// zero joins only spans that touch or overlap.
func merge(spans []Span, gap time.Duration) []Span {
	var out []Span
	for _, s := range sorted(spans) {
		if n := len(out); n > 0 && s.Start.Sub(out[n-1].End) < gap {
			if s.End.After(out[n-1].End) {
				out[n-1].End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// Duties returns the continuous duties of schedule, in time order: its
// shifts joined wherever the gap between one's end and the next one's start
// is under ContinuousGap (AC-45).
func Duties(schedule []Span) []Span { return merge(schedule, ContinuousGap) }

// dutyOf returns the duties of schedule and the index of the one that holds
// s. schedule holds s.
func dutyOf(schedule []Span, s Span) ([]Span, int) {
	duties := Duties(schedule)
	for i, d := range duties {
		if !d.Start.After(s.Start) && !d.End.Before(s.End) {
			return duties, i
		}
	}
	// Unreachable while schedule holds s; the caller adds it.
	return duties, -1
}

// RestAround returns the shortest rest next to the duty that holds s: the
// gap from the end of the duty before it to its start, or from its end to
// the start of the duty after it (AC-45). ok is false when schedule has no
// other duty. schedule holds s.
func RestAround(schedule []Span, s Span) (rest time.Duration, ok bool) {
	duties, i := dutyOf(schedule, s)
	if i < 0 {
		return 0, false
	}
	if i > 0 {
		rest, ok = duties[i].Start.Sub(duties[i-1].End), true
	}
	if i+1 < len(duties) {
		if after := duties[i+1].Start.Sub(duties[i].End); !ok || after < rest {
			rest, ok = after, true
		}
	}
	return rest, ok
}

// DutyAround returns the length of the continuous duty that holds s, from
// its first shift's start to its last one's end, short gaps included
// (AC-45). schedule holds s.
func DutyAround(schedule []Span, s Span) time.Duration {
	duties, i := dutyOf(schedule, s)
	if i < 0 {
		return s.End.Sub(s.Start)
	}
	return duties[i].End.Sub(duties[i].Start)
}

// worked returns how much of [from, to) busy covers; busy is merged, so no
// time counts twice.
func worked(busy []Span, from, to time.Time) time.Duration {
	var d time.Duration
	for _, b := range busy {
		start, end := b.Start, b.End
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		if end.After(start) {
			d += end.Sub(start)
		}
	}
	return d
}

// MostInWindow returns the most work in any rolling Window that holds part
// of s (AC-45). Time two shifts share counts once. The most is reached by a
// window that starts as some work starts or ends as some work ends, so only
// those windows are measured. schedule holds s.
func MostInWindow(schedule []Span, s Span) time.Duration {
	busy := merge(schedule, 0)
	var most time.Duration
	measure := func(from time.Time) {
		to := from.Add(Window)
		if !from.Before(s.End) || !to.After(s.Start) {
			return // the window holds no part of s
		}
		if w := worked(busy, from, to); w > most {
			most = w
		}
	}
	for _, b := range busy {
		measure(b.Start)
		measure(b.End.Add(-Window))
	}
	return most
}

// days returns the local dates, at midnight UTC, on which span s has any
// time in loc: from the date it starts on to the date of its last moment.
func days(s Span, loc *time.Location) []time.Time {
	day := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	var out []time.Time
	last := day(s.End.Add(-time.Nanosecond))
	for d := day(s.Start); !d.After(last); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

// DaysInARow returns the longest run of consecutive calendar days in loc
// with any shift time that includes a day of s (AC-45): a night shift
// counts on both days it touches. schedule holds s.
func DaysInARow(schedule []Span, s Span, loc *time.Location) int {
	worked := map[time.Time]bool{}
	for _, sp := range schedule {
		for _, d := range days(sp, loc) {
			worked[d] = true
		}
	}
	most := 0
	for _, d := range days(s, loc) {
		first, last := d, d
		for worked[first.AddDate(0, 0, -1)] {
			first = first.AddDate(0, 0, -1)
		}
		for worked[last.AddDate(0, 0, 1)] {
			last = last.AddDate(0, 0, 1)
		}
		if n := int(last.Sub(first).Hours()/24) + 1; n > most {
			most = n
		}
	}
	return most
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal/rules)" && go vet ./internal/rules && go test ./internal/rules
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/rules/doc.go \
  src/server/internal/rules/measure.go \
  src/server/internal/rules/measure_test.go
git commit -m "<ticket> feat: measure a schedule for the rule engine"
```

---

### Task 2: Evaluate the M1 rules (AC-41, AC-42, AC-44, AC-45, AC-46)

`Evaluate` is a pure function: a trade, both parties' schedules, trade
counts and settings in; a `Report` out. Task 5 loads its input from the
database, and Plan 8 calls it at browse, request, pick and approval.

- **Rules and settings** (`rules.go`): the always-on checks (eligibility,
  overlap, cutoff) and the eight settable rules in AC-44's order: six
  checks with a severity and a limit (or, for the type quota, its lines),
  and two toggles. `Defaults(Nursing)` and `Defaults(Medicine)` are
  AC-44's two columns, in minutes for hours.
- **Order of results:** eligibility (one result per failing check, as
  `eligibility.Evaluate` reports it, or one pass), then cutoff and overlap,
  then the taker's six checks, then the holder's trade quota. A vacancy has
  no holder. An Off check gives no result.
- **The schedule after the trade** is the taker's schedule plus the
  shift. If the shift is already in it, it is counted once.
- **Failing only where the trade adds (D8):** rest, duty, window and days
  measure around the shift. The type quota fails only for a line whose
  codes the shift's own day then holds. The trade quota compares the
  month's count plus this trade.
- **The report:** `Outcome` is the strictest failing severity
  (pass, warn, override, block). `CanRequest` is false on any Block
  failure. `CanApprove(override)` also needs an override for an Override
  failure.
- **Limits and actual values** are strings in a `Measure` (minutes or a
  count), so Plan 8 can show "11 h required, 10 h 59 min" in either
  language.

**Files:**
- Create: `src/server/internal/rules/rules.go`, `src/server/internal/rules/evaluate.go`
- Test: `src/server/internal/rules/evaluate_test.go`

- [ ] **Step 1: Write the failing tests**

`TestAC46EveryRuleAtItsExactLimit` runs each check at its limit, one
minute or one count either side.

Create `src/server/internal/rules/evaluate_test.go`:

```go
package rules_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// tree is Hospital → Surgery → Ward 5A, Ward 5B, and Hospital → Medicine →
// Ward 3A, with Surgery and Medicine boundaries, as in AC-24.
var tree = func() *org.Tree {
	t, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery", Boundary: true},
		{ID: "5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine", Boundary: true},
		{ID: "3a", ParentID: "medicine", Name: "Ward 3A"},
	})
	if err != nil {
		panic(err)
	}
	return t
}()

// nurse is an RN at home in Ward 5A with a secondary membership in Ward 3A.
var nurse = eligibility.Person{TrackID: "nursing", RankLevel: 1, UnitIDs: []string{"5a", "3a"}}

// shift is a Nursing shift of Ward 5A with code, starting at start and
// lasting d, dated by its start in Bangkok.
func shift(id, code string, start time.Time, d time.Duration) rules.Shift {
	return rules.Shift{ID: id, UnitID: "5a", TrackID: "nursing", MinRankLevel: 1, Code: code,
		Date: start.In(bangkok).Format(time.DateOnly), Start: start, End: start.Add(d)}
}

// only returns Nursing's defaults with every check but rule Off, and rule
// set to set.
func only(rule rules.Rule, set rules.Setting) rules.Settings {
	s := rules.Defaults(rules.Nursing)
	for _, r := range rules.Checks {
		s[r] = rules.Setting{Severity: rules.Off}
	}
	s[rule] = set
	return s
}

// trade is the nurse taking s, with schedule and settings, two weeks before
// it, with the default cutoff.
func trade(s rules.Shift, schedule []rules.Shift, settings rules.Settings) rules.Input {
	return rules.Input{Tree: tree, Shift: s, Now: s.Start.Add(-14 * 24 * h), CutoffHours: 24, Zone: bangkok,
		Taker: rules.Party{Person: nurse, Schedule: schedule, Settings: settings}}
}

// evaluate runs rules.Evaluate and fails the test on an error.
func evaluate(t *testing.T, in rules.Input) rules.Report {
	t.Helper()
	r, err := rules.Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// result returns the report's one result for rule and side.
func result(t *testing.T, r rules.Report, rule rules.Rule, side rules.Side) rules.Result {
	t.Helper()
	var found []rules.Result
	for _, x := range r.Results {
		if x.Rule == rule && x.Side == side {
			found = append(found, x)
		}
	}
	if len(found) != 1 {
		t.Fatalf("results for %s %s = %+v, want one", side, rule, found)
	}
	return found[0]
}

// AC-44: a new organisation's rules are the defaults of AC-44, for Nursing
// and for Medicine.
func TestAC44TheDefaultsOfANewOrganisation(t *testing.T) {
	double := []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 2}}
	for _, c := range []struct {
		profile rules.Profile
		want    rules.Settings
	}{
		{rules.Nursing, rules.Settings{
			rules.Rest: {Severity: rules.Block, Limit: 11 * 60}, rules.Duty: {Severity: rules.Block, Limit: 12 * 60},
			rules.Week: {Severity: rules.Override, Limit: 60 * 60}, rules.Days: {Severity: rules.Block, Limit: 7},
			rules.TypeQuota: {Severity: rules.Override, Quotas: double}, rules.TradeQuota: {Severity: rules.Override, Limit: 4},
			rules.Reason: {On: false}, rules.OnTop: {On: true},
		}},
		{rules.Medicine, rules.Settings{
			rules.Rest: {Severity: rules.Block, Limit: 8 * 60}, rules.Duty: {Severity: rules.Block, Limit: 24 * 60},
			rules.Week: {Severity: rules.Override, Limit: 80 * 60}, rules.Days: {Severity: rules.Block, Limit: 7},
			rules.TypeQuota: {Severity: rules.Override, Quotas: double}, rules.TradeQuota: {Severity: rules.Override, Limit: 4},
			rules.Reason: {On: false}, rules.OnTop: {On: true},
		}},
	} {
		t.Run("AC-44/"+string(c.profile), func(t *testing.T) {
			got := rules.Defaults(c.profile)
			if len(got) != len(rules.Settable) {
				t.Errorf("Defaults has %d rules, want the %d settable ones", len(got), len(rules.Settable))
			}
			for _, r := range rules.Settable {
				if !got[r].Equal(c.want[r]) {
					t.Errorf("%s = %+v, want %+v", r, got[r], c.want[r])
				}
			}
		})
	}
	t.Run("AC-44/eligibility, overlap and the cutoff are always on at Block", func(t *testing.T) {
		s := shift("new", "ช", at(20, 7, 0), 8*h)
		r := evaluate(t, trade(s, nil, rules.Defaults(rules.Nursing)))
		for _, rule := range []rules.Rule{rules.Eligibility, rules.Overlap, rules.Cutoff} {
			if got := result(t, r, rule, rules.Taker); got.Severity != rules.Block || !got.Passed {
				t.Errorf("%s = %+v, want a passing Block check", rule, got)
			}
		}
		if r.Outcome() != rules.Pass {
			t.Errorf("Outcome = %s, want pass", r.Outcome())
		}
	})
}

// AC-41: a failing Block check prevents the request, the pick and the
// approval; Override allows the request and the pick but approval needs an
// override; Warn only warns; Off is not checked.
func TestAC41Severities(t *testing.T) {
	night := shift("night", "ด", at(9, 20, 0), 12*h) // ends 08:00 on the 10th
	s := shift("new", "บ", at(10, 18, 0), 5*h)       // 10h of rest
	for _, c := range []struct {
		severity                 rules.Severity
		outcome                  rules.Outcome
		request, approve, forced bool
	}{
		{rules.Block, rules.Blocked, false, false, false},
		{rules.Override, rules.NeedOverride, true, false, true},
		{rules.Warn, rules.Warned, true, true, true},
		{rules.Off, rules.Pass, true, true, true},
	} {
		t.Run("AC-41/"+string(c.severity), func(t *testing.T) {
			r := evaluate(t, trade(s, []rules.Shift{night}, only(rules.Rest, rules.Setting{Severity: c.severity, Limit: 11 * 60})))
			if r.Outcome() != c.outcome || r.CanRequest() != c.request || r.CanApprove(false) != c.approve ||
				r.CanApprove(true) != c.forced {
				t.Errorf("Outcome %s, CanRequest %v, CanApprove %v, with override %v; want %s, %v, %v, %v",
					r.Outcome(), r.CanRequest(), r.CanApprove(false), r.CanApprove(true), c.outcome, c.request, c.approve, c.forced)
			}
			ran := slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Rule == rules.Rest })
			if ran == (c.severity == rules.Off) {
				t.Errorf("rest checked = %v at %s", ran, c.severity)
			}
		})
	}
}

// AC-42: the rules run on the taker's whole schedule after the trade,
// across all their units; the trade quota also runs for the holder; every
// result records the rule, the limit and the actual value.
func TestAC42RulesRunOnTheTakersWholeScheduleAfterTheTrade(t *testing.T) {
	s := shift("new", "ช", at(10, 7, 0), 8*h)
	elsewhere := shift("3a-night", "ด", at(9, 22, 0), 8*h) // Ward 3A, ends 06:00
	elsewhere.UnitID = "3a"
	nursing := rules.Defaults(rules.Nursing)

	t.Run("AC-42/a shift in another unit counts, with the limit and the actual value", func(t *testing.T) {
		r := evaluate(t, trade(s, []rules.Shift{elsewhere}, nursing))
		got := result(t, r, rules.Rest, rules.Taker)
		if got.Passed || got.Severity != rules.Block || got.Measure != rules.Minutes || got.Limit != "660" || got.Actual != "60" {
			t.Errorf("rest = %+v, want a Block failure, limit 660, actual 60 minutes", got)
		}
	})
	t.Run("AC-42/the traded shift already in the schedule counts once", func(t *testing.T) {
		r := evaluate(t, trade(s, []rules.Shift{s}, nursing))
		if got := result(t, r, rules.Overlap, rules.Taker); !got.Passed {
			t.Errorf("overlap = %+v, want the shift not to overlap itself", got)
		}
		if got := result(t, r, rules.Duty, rules.Taker); got.Actual != "480" {
			t.Errorf("duty = %+v, want 480 minutes", got)
		}
	})
	t.Run("AC-42/a failure elsewhere in the schedule does not fail the trade", func(t *testing.T) {
		// Two shifts on the 1st with 2h between them break the minimum
		// rest; the new shift is nine days later.
		early := shift("a", "ช", at(1, 7, 0), 8*h)
		late := shift("b", "ด", at(1, 17, 0), 8*h)
		r := evaluate(t, trade(s, []rules.Shift{early, late}, nursing))
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("rest = %+v, want a pass", got)
		}
	})
	t.Run("AC-42/the trade quota runs for the holder too", func(t *testing.T) {
		in := trade(s, nil, nursing)
		in.Taker.Trades = 1
		in.Holder = &rules.Party{Person: nurse, Trades: 4, Settings: nursing}
		r := evaluate(t, in)
		if got := result(t, r, rules.TradeQuota, rules.Taker); !got.Passed || got.Actual != "2" {
			t.Errorf("taker's trade quota = %+v, want a pass at 2", got)
		}
		if got := result(t, r, rules.TradeQuota, rules.Holder); got.Passed || got.Actual != "5" || got.Limit != "4" {
			t.Errorf("holder's trade quota = %+v, want a failure, 5 over 4", got)
		}
		if r.Outcome() != rules.NeedOverride {
			t.Errorf("Outcome = %s, want override", r.Outcome())
		}
	})
	t.Run("AC-42/a vacancy has no holder to check", func(t *testing.T) {
		r := evaluate(t, trade(s, nil, nursing))
		if slices.ContainsFunc(r.Results, func(x rules.Result) bool { return x.Side == rules.Holder }) {
			t.Errorf("results = %+v, want none for a holder", r.Results)
		}
	})
	t.Run("AC-42/every failing eligibility check is a Block result", func(t *testing.T) {
		far := s
		far.UnitID = "hospital" // above the nurse's level, outside 3A's boundary
		r := evaluate(t, trade(far, nil, nursing))
		var checks []string
		for _, x := range r.Results {
			if x.Rule == rules.Eligibility {
				if x.Passed || x.Severity != rules.Block || x.Limit == "" || x.Actual == "" {
					t.Errorf("eligibility = %+v, want a Block failure with its limit and actual value", x)
				}
				checks = append(checks, x.Detail+"@"+x.UnitID)
			}
		}
		if want := []string{"boundary@5a", "level@5a", "boundary@3a", "level@3a"}; !slices.Equal(checks, want) {
			t.Errorf("eligibility failures = %v, want %v", checks, want)
		}
		if r.CanRequest() {
			t.Error("CanRequest = true, want false")
		}
	})
	t.Run("AC-42/a missing setting is an error, never a pass", func(t *testing.T) {
		partial := rules.Defaults(rules.Nursing)
		delete(partial, rules.Week)
		if _, err := rules.Evaluate(trade(s, nil, partial)); !errors.Is(err, rules.ErrMissingSetting) {
			t.Errorf("err = %v, want ErrMissingSetting", err)
		}
	})
}

// AC-46: every M1 rule passes at its exact limit and fails one step beyond.
func TestAC46EveryRuleAtItsExactLimit(t *testing.T) {
	m := time.Minute
	week := func(last time.Duration) []rules.Shift {
		var out []rules.Shift
		for d := 1; d <= 7; d++ {
			out = append(out, shift(fmt.Sprint("w", d), "ช", at(d, 7, 0), 8*h))
		}
		return append(out, shift("w8", "บ", at(7, 16, 0), last))
	}
	run := func(days int) []rules.Shift {
		var out []rules.Shift
		for d := 1; d < days; d++ {
			out = append(out, shift(fmt.Sprint("d", d), "ช", at(d, 7, 0), 8*h))
		}
		return out
	}
	doubles := func(n int) []rules.Shift {
		var out []rules.Shift
		for d := 1; d <= n; d++ {
			out = append(out, shift(fmt.Sprint("m", d), "ช", at(d*2, 7, 0), 8*h), shift(fmt.Sprint("a", d), "บ", at(d*2, 15, 0), 8*h))
		}
		return out
	}
	nursing := rules.Defaults(rules.Nursing)
	for _, c := range []struct {
		name     string
		rule     rules.Rule
		shift    rules.Shift
		schedule []rules.Shift
		trades   int
		now      time.Time
		pass     bool
		actual   string
	}{
		{"AC-46/rest of exactly 11h00 passes", rules.Rest, shift("n", "บ", at(10, 19, 0), 4*h),
			[]rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, 0, time.Time{}, true, "660"},
		{"AC-46/rest of 10h59 fails", rules.Rest, shift("n", "บ", at(10, 18, 59), 4*h),
			[]rules.Shift{shift("o", "ด", at(9, 20, 0), 12*h)}, 0, time.Time{}, false, "659"},
		{"AC-46/a duty of exactly 12h passes", rules.Duty, shift("n", "บ", at(10, 15, 30), 3*h+30*m),
			[]rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, 0, time.Time{}, true, "720"},
		{"AC-46/a duty of 12h01 fails", rules.Duty, shift("n", "บ", at(10, 15, 30), 3*h+31*m),
			[]rules.Shift{shift("o", "ช", at(10, 7, 0), 8*h)}, 0, time.Time{}, false, "721"},
		{"AC-46/exactly 60h in 168h passes", rules.Week, shift("w8", "บ", at(7, 16, 0), 4*h),
			week(4 * h), 0, time.Time{}, true, "3600"},
		{"AC-46/60h01 in 168h fails", rules.Week, shift("w8", "บ", at(7, 16, 0), 4*h+m),
			week(4*h + m), 0, time.Time{}, false, "3601"},
		{"AC-46/exactly 7 days in a row passes", rules.Days, shift("n", "ช", at(7, 7, 0), 8*h),
			run(7), 0, time.Time{}, true, "7"},
		{"AC-46/8 days in a row fails", rules.Days, shift("n", "ช", at(8, 7, 0), 8*h),
			run(8), 0, time.Time{}, false, "8"},
		{"AC-46/a second double shift in a month passes", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			append(doubles(1), shift("nm", "ช", at(20, 7, 0), 8*h)), 0, time.Time{}, true, "2"},
		{"AC-46/a third double shift in a month fails", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			append(doubles(2), shift("nm", "ช", at(20, 7, 0), 8*h)), 0, time.Time{}, false, "3"},
		{"AC-46/a shift that makes no double shift passes over the quota", rules.TypeQuota, shift("n", "บ", at(20, 15, 0), 8*h),
			doubles(3), 0, time.Time{}, true, "3"},
		{"AC-46/a fourth trade in a month passes", rules.TradeQuota, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 3, time.Time{}, true, "4"},
		{"AC-46/a fifth trade in a month fails", rules.TradeQuota, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 4, time.Time{}, false, "5"},
		{"AC-46/24h01 before the start is before the cutoff", rules.Cutoff, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 0, at(19, 6, 59), true, "1441"},
		{"AC-46/exactly 24h before the start the cutoff is reached", rules.Cutoff, shift("n", "ช", at(20, 7, 0), 8*h),
			nil, 0, at(19, 7, 0), false, "1440"},
		{"AC-46/a shift that starts as another ends does not overlap", rules.Overlap, shift("n", "บ", at(20, 15, 0), 8*h),
			[]rules.Shift{shift("o", "ช", at(20, 7, 0), 8*h)}, 0, time.Time{}, true, "0"},
		{"AC-46/a shift that starts a minute before another ends overlaps", rules.Overlap, shift("n", "บ", at(20, 14, 59), 8*h),
			[]rules.Shift{shift("o", "ช", at(20, 7, 0), 8*h)}, 0, time.Time{}, false, "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			settings := nursing
			if c.rule.Known() {
				settings = only(c.rule, nursing[c.rule])
			}
			in := trade(c.shift, c.schedule, settings)
			in.Taker.Trades = c.trades
			if !c.now.IsZero() {
				in.Now = c.now
			}
			got := result(t, evaluate(t, in), c.rule, rules.Taker)
			if got.Passed != c.pass || got.Actual != c.actual {
				t.Errorf("%s = %+v, want passed %v, actual %s", c.rule, got, c.pass, c.actual)
			}
		})
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/rules
```

Expected: the build fails: `undefined: rules.Shift`, `undefined:
rules.Rule`, `undefined: rules.Setting` and the other names the tests use.

- [ ] **Step 3: Write the rules and the evaluation**

Create `src/server/internal/rules/rules.go`:

```go
package rules

import "slices"

// Rule names one rule of AC-44.
type Rule string

// The M1 rules (AC-44). Eligibility, Overlap and Cutoff are always on, at
// Block; the cutoff's hours are the organisation's setting (AC-08). The
// others are set per track and unit (Settable).
const (
	Eligibility Rule = "eligibility" // AC-22 checks 1–3
	Overlap     Rule = "overlap"     // no overlapping shifts
	Cutoff      Rule = "cutoff"      // trade cutoff before the shift starts
	Rest        Rule = "rest"        // minimum rest between duties, in minutes
	Duty        Rule = "duty"        // maximum continuous duty, in minutes
	Week        Rule = "week"        // maximum minutes in any 168 hours
	Days        Rule = "days"        // maximum consecutive working days
	TypeQuota   Rule = "type_quota"  // monthly quota per shift type
	TradeQuota  Rule = "trade_quota" // monthly trade quota, giving and taking
	Reason      Rule = "reason"      // reason required on release (toggle)
	OnTop       Rule = "on_top"      // on-top field visible (toggle)
)

// Settable are the rules an organisation sets per track and unit, in the
// order of AC-44. Migration 0018 allows these names only.
var Settable = []Rule{Rest, Duty, Week, Days, TypeQuota, TradeQuota, Reason, OnTop}

// Checks are the settable rules a trade is checked against, in the order
// Evaluate reports them.
var Checks = []Rule{Rest, Duty, Week, Days, TypeQuota, TradeQuota}

// Known reports whether r is a settable rule.
func (r Rule) Known() bool { return slices.Contains(Settable, r) }

// Toggle reports whether r is a toggle, on or off, rather than a check.
func (r Rule) Toggle() bool { return r == Reason || r == OnTop }

// Severity is what a failing check does (AC-41).
type Severity string

// The severities, from the strictest.
const (
	// Block prevents the request, the pick and the approval.
	Block Severity = "block"
	// Override allows the request and the pick; approving needs an
	// override.
	Override Severity = "override"
	// Warn shows a warning to the holder and the approver.
	Warn Severity = "warn"
	// Off is not checked.
	Off Severity = "off"
)

// Severities are the severities, from the strictest.
var Severities = []Severity{Block, Override, Warn, Off}

// Valid reports whether s is a severity.
func (s Severity) Valid() bool { return slices.Contains(Severities, s) }

// Quota is one entry of the monthly quota per shift type: at most Max days
// in a calendar month on which a person works a shift of every code in
// Codes. One code counts the days with a shift of that type; ช and บ count
// the days with both, a double shift.
type Quota struct {
	Codes []string
	Max   int
}

// Setting is one rule's value at a unit, for one track.
type Setting struct {
	// Severity is what a failing check does; empty for a toggle.
	Severity Severity
	// Limit is the check's limit: minutes for Rest, Duty and Week, days for
	// Days, trades for TradeQuota. Zero for TypeQuota and the toggles.
	Limit int
	// Quotas are TypeQuota's entries.
	Quotas []Quota
	// On is a toggle's value.
	On bool
}

// Equal reports whether s and o are the same setting.
func (s Setting) Equal(o Setting) bool {
	return s.Severity == o.Severity && s.Limit == o.Limit && s.On == o.On &&
		slices.EqualFunc(s.Quotas, o.Quotas, func(a, b Quota) bool { return a.Max == b.Max && slices.Equal(a.Codes, b.Codes) })
}

// Settings are every settable rule's setting, resolved for one trade.
type Settings map[Rule]Setting

// Profile names the defaults a track starts with (AC-44).
type Profile string

// The two default profiles of AC-44.
const (
	Nursing  Profile = "nursing"
	Medicine Profile = "medicine"
)

// Profiles are the default profiles; a track starts on the first.
var Profiles = []Profile{Nursing, Medicine}

// Valid reports whether p is a profile.
func (p Profile) Valid() bool { return slices.Contains(Profiles, p) }

const hour = 60 // minutes

// Defaults returns the settings of AC-44 for profile p, in a new map: what
// a track has where no unit sets a rule. An unknown profile has Nursing's.
func Defaults(p Profile) Settings {
	rest, duty, week := 11*hour, 12*hour, 60*hour
	if p == Medicine {
		rest, duty, week = 8*hour, 24*hour, 80*hour
	}
	return Settings{
		Rest:       {Severity: Block, Limit: rest},
		Duty:       {Severity: Block, Limit: duty},
		Week:       {Severity: Override, Limit: week},
		Days:       {Severity: Block, Limit: 7},
		TypeQuota:  {Severity: Override, Quotas: []Quota{{Codes: []string{"ช", "บ"}, Max: 2}}},
		TradeQuota: {Severity: Override, Limit: 4},
		Reason:     {On: false},
		OnTop:      {On: true},
	}
}
```

Create `src/server/internal/rules/evaluate.go`:

```go
package rules

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Shift is the part of a shift the rules need.
type Shift struct {
	ID           string
	UnitID       string
	TrackID      string
	MinRankLevel int
	// Code is the shift type's code, which TypeQuota counts.
	Code string
	// Date is the local date the shift starts on, YYYY-MM-DD: its calendar
	// month is the month the quotas count it in (AC-45).
	Date       string
	Start, End time.Time
}

func (s Shift) span() Span { return Span{Start: s.Start, End: s.End} }

// Party is one side of a trade: the taker, or the holder giving the shift.
type Party struct {
	Person eligibility.Person
	// Schedule is the taker's shifts, in every unit, approved and pending
	// (AC-42, AC-45), from at least 63 days before the shift to 63 days
	// after it and across its whole month. The traded shift may be among
	// them; Evaluate counts it once. The holder's is not read: giving a
	// shift away adds to no check but the trade quota.
	Schedule []Shift
	// Trades is how many trades the party gave or took, approved or
	// pending, in the calendar month of the shift's date, this one not
	// counted (AC-45).
	Trades int
	// Settings are the party's settings for this trade: the stricter of
	// those at the shift's unit and at the party's home unit (AC-43).
	Settings Settings
}

// Input is one trade to check: Taker taking Shift from Holder.
type Input struct {
	Tree  *org.Tree
	Shift Shift
	Taker Party
	// Holder is nil for a vacancy, which has no one to give it.
	Holder *Party
	// Now is when the check runs, which the cutoff is measured from.
	Now time.Time
	// CutoffHours is the organisation's trade cutoff (AC-08).
	CutoffHours int
	// Zone is the organisation's time zone, whose calendar days Days
	// counts (AC-57).
	Zone *time.Location
}

// Side says whose schedule a result is about.
type Side string

// The sides of a trade.
const (
	Taker  Side = "taker"
	Holder Side = "holder"
)

// Measure is what a result's limit and actual value count.
type Measure string

// The measures.
const (
	Minutes Measure = "minutes"
	Count   Measure = "count"
)

// Result is one rule checked for one side: the rule, the limit and the
// actual value (AC-42). Eligibility gives one result per failing check, as
// package eligibility reports it, or one passing result.
type Result struct {
	Rule     Rule
	Side     Side
	Severity Severity
	Passed   bool
	// Measure is what Limit and Actual count; empty for Eligibility, whose
	// limit and actual value are as eligibility.Failure gives them.
	Measure Measure
	Limit   string
	// Actual is empty for Rest when the schedule has no other duty.
	Actual string
	// Detail is the eligibility check that failed, or a TypeQuota entry's
	// codes joined with "+".
	Detail string
	// UnitID is the membership an eligibility failure belongs to.
	UnitID string
}

// Outcome sums up a report (AC-29, AC-41).
type Outcome string

// The outcomes, from the best.
const (
	Pass         Outcome = "pass"     // every check passes
	Warned       Outcome = "warn"     // only Warn failures
	NeedOverride Outcome = "override" // an Override failure, no Block one
	Blocked      Outcome = "block"    // a Block failure
)

// Report is every result of one check.
type Report struct {
	Results []Result
}

// failed reports whether r has a failing result of severity s.
func (r Report) failed(s Severity) bool {
	return slices.ContainsFunc(r.Results, func(x Result) bool { return !x.Passed && x.Severity == s })
}

// Outcome returns the strictest severity among r's failures.
func (r Report) Outcome() Outcome {
	switch {
	case r.failed(Block):
		return Blocked
	case r.failed(Override):
		return NeedOverride
	case r.failed(Warn):
		return Warned
	}
	return Pass
}

// CanRequest reports whether the taker may request the shift, and the
// holder pick them: no check fails at Block (AC-41).
func (r Report) CanRequest() bool { return !r.failed(Block) }

// CanApprove reports whether an approver may approve: no check fails at
// Block, and an Override failure only with an override (AC-41, AC-37).
func (r Report) CanApprove(override bool) bool {
	return !r.failed(Block) && (override || !r.failed(Override))
}

// ErrMissingSetting reports a party whose Settings lack a check.
var ErrMissingSetting = errors.New("no setting for a rule")

// Evaluate checks in: eligibility, overlap and the cutoff, at Block, then
// every check on the taker's whole schedule after the trade, and the trade
// quota for the holder (AC-41, AC-42, AC-44). A check that is Off gives no
// result. A check fails only where the trade adds to it: a rest, duty,
// window or run of days that holds the shift, or a month the shift counts
// in; a schedule that already broke a rule elsewhere does not fail the
// trade. The shift-type quota cannot rise when a shift leaves a schedule,
// so it is not checked for the holder.
//
// Evaluate returns an error for input eligibility cannot judge, and for a
// party whose Settings lack a check (ErrMissingSetting).
func Evaluate(in Input) (Report, error) {
	var out []Result
	add := func(r Result) { out = append(out, r) }

	el, err := eligibility.Evaluate(in.Tree, in.Taker.Person, eligibility.Shift{
		UnitID: in.Shift.UnitID, TrackID: in.Shift.TrackID, MinRankLevel: in.Shift.MinRankLevel})
	if err != nil {
		return Report{}, fmt.Errorf("eligibility: %w", err)
	}
	if el.Allowed {
		add(Result{Rule: Eligibility, Side: Taker, Severity: Block, Passed: true})
	}
	for _, f := range el.Failures {
		add(Result{Rule: Eligibility, Side: Taker, Severity: Block, Limit: f.Limit, Actual: f.Actual,
			Detail: string(f.Check), UnitID: f.UnitID})
	}

	left := in.Shift.Start.Sub(in.Now)
	cutoff := time.Duration(in.CutoffHours) * time.Hour
	add(Result{Rule: Cutoff, Side: Taker, Severity: Block, Passed: left > cutoff, Measure: Minutes,
		Limit: minutes(cutoff), Actual: minutes(left)})

	others := without(in.Taker.Schedule, in.Shift.ID)
	overlaps := 0
	for _, o := range others {
		if o.Start.Before(in.Shift.End) && in.Shift.Start.Before(o.End) {
			overlaps++
		}
	}
	add(Result{Rule: Overlap, Side: Taker, Severity: Block, Passed: overlaps == 0, Measure: Count,
		Limit: "0", Actual: strconv.Itoa(overlaps)})

	after := append(others, in.Shift)
	taker, err := checks(in, Taker, in.Taker, after)
	if err != nil {
		return Report{}, err
	}
	out = append(out, taker...)
	if in.Holder != nil {
		set, ok := in.Holder.Settings[TradeQuota]
		if !ok {
			return Report{}, fmt.Errorf("holder: %s: %w", TradeQuota, ErrMissingSetting)
		}
		if r, on := tradeQuota(set, Holder, in.Holder.Trades); on {
			add(r)
		}
	}
	return Report{Results: out}, nil
}

// checks runs the settable checks on party p's schedule after the trade.
func checks(in Input, side Side, p Party, after []Shift) ([]Result, error) {
	spans := make([]Span, len(after))
	for i, s := range after {
		spans[i] = s.span()
	}
	s := in.Shift.span()
	var out []Result
	for _, rule := range Checks {
		set, ok := p.Settings[rule]
		if !ok {
			return nil, fmt.Errorf("%s: %s: %w", side, rule, ErrMissingSetting)
		}
		if set.Severity == Off {
			continue
		}
		limit := time.Duration(set.Limit) * time.Minute
		r := Result{Rule: rule, Side: side, Severity: set.Severity, Measure: Minutes, Limit: strconv.Itoa(set.Limit)}
		switch rule {
		case Rest:
			rest, ok := RestAround(spans, s)
			r.Passed = !ok || rest >= limit
			if ok {
				r.Actual = minutes(rest)
			}
		case Duty:
			d := DutyAround(spans, s)
			r.Passed, r.Actual = d <= limit, minutes(d)
		case Week:
			w := MostInWindow(spans, s)
			r.Passed, r.Actual = w <= limit, minutes(w)
		case Days:
			n := DaysInARow(spans, s, in.Zone)
			r.Measure, r.Passed, r.Actual = Count, n <= set.Limit, strconv.Itoa(n)
		case TypeQuota:
			out = append(out, typeQuotas(set, side, in.Shift, after)...)
			continue
		case TradeQuota:
			r, _ = tradeQuota(set, side, p.Trades)
		}
		out = append(out, r)
	}
	return out, nil
}

// tradeQuota checks the trade quota for a party with trades before this
// one; on is false when the rule is Off.
func tradeQuota(set Setting, side Side, trades int) (r Result, on bool) {
	if set.Severity == Off {
		return Result{}, false
	}
	n := trades + 1
	return Result{Rule: TradeQuota, Side: side, Severity: set.Severity, Passed: n <= set.Limit, Measure: Count,
		Limit: strconv.Itoa(set.Limit), Actual: strconv.Itoa(n)}, true
}

// typeQuotas checks each TypeQuota entry the shift's code is in: the days
// of the shift's month on which after holds a shift of every code of the
// entry. An entry fails only when the shift's own day is such a day.
func typeQuotas(set Setting, side Side, s Shift, after []Shift) []Result {
	month := monthOf(s.Date)
	codesOn := map[string][]string{} // date → codes worked that day
	for _, a := range after {
		if monthOf(a.Date) == month {
			codesOn[a.Date] = append(codesOn[a.Date], a.Code)
		}
	}
	var out []Result
	for _, q := range set.Quotas {
		if !slices.Contains(q.Codes, s.Code) {
			continue
		}
		qualifies := func(date string) bool {
			for _, c := range q.Codes {
				if !slices.Contains(codesOn[date], c) {
					return false
				}
			}
			return true
		}
		n := 0
		for date := range codesOn {
			if qualifies(date) {
				n++
			}
		}
		out = append(out, Result{Rule: TypeQuota, Side: side, Severity: set.Severity,
			Passed: !qualifies(s.Date) || n <= q.Max, Measure: Count, Limit: strconv.Itoa(q.Max), Actual: strconv.Itoa(n),
			Detail: strings.Join(q.Codes, "+")})
	}
	return out
}

// without returns schedule without the shift with ID id, in a new slice.
func without(schedule []Shift, id string) []Shift {
	out := make([]Shift, 0, len(schedule)+1)
	for _, s := range schedule {
		if s.ID != id {
			out = append(out, s)
		}
	}
	return out
}

// monthOf returns the YYYY-MM of date, a YYYY-MM-DD.
func monthOf(date string) string {
	if len(date) < 7 {
		return date
	}
	return date[:7]
}

// minutes returns d in whole minutes, as text.
func minutes(d time.Duration) string { return strconv.FormatInt(int64(d/time.Minute), 10) }
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal/rules)" && go vet ./internal/rules && go test ./internal/rules
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

```sh
git add src/server/internal/rules/evaluate.go \
  src/server/internal/rules/evaluate_test.go \
  src/server/internal/rules/rules.go
git commit -m "<ticket> feat: evaluate a trade against the M1 rules"
```

---

### Task 3: Resolve settings with inheritance, locks and the stricter value (AC-43)

`Resolve` turns a track's rows into each rule's setting at one unit;
`ForParty` takes the stricter of the shift's unit and a party's home unit.
Both are pure, over `org.Tree`.

- **Nearest wins, the highest lock wins (D11):** the walk goes from the
  root down to the unit. The first locked row stops it; otherwise the last
  row seen wins. With no row, the track's profile default applies.
  `Resolved.From` names the unit the setting comes from ("" for the
  defaults), and `Locked` whether that unit locked it.
- **Stricter (D4, D5):** `Stricter(a, b)` per rule: Off takes the other
  side whole; otherwise the stricter severity and the stricter limit, each
  on its own. Type-quota lines are matched by their sorted codes, each
  taking the lower maximum. Toggles take `a`, the shift's unit.
- Rows of units off the path, and of names that are not settable, do not
  count. An unknown unit returns `org.ErrUnknownUnit`.

**Files:**
- Create: `src/server/internal/rules/resolve.go`
- Test: `src/server/internal/rules/resolve_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rules/resolve_test.go`:

```go
package rules_test

import (
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
)

// rest returns a row setting a minimum rest of hours at unit, at Block.
func rest(unit string, hours int, locked bool) rules.Row {
	return rules.Row{UnitID: unit, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: hours * 60}, Locked: locked}
}

// AC-43: the nearest unit at or above the shift's unit that sets a rule
// wins, unless an ancestor locked it.
func TestAC43TheNearestSettingWinsUnlessAnAncestorLockedIt(t *testing.T) {
	for _, c := range []struct {
		name   string
		rows   []rules.Row
		unit   string
		hours  int
		from   string
		locked bool
	}{
		{"AC-43/without a row the profile's default applies", nil, "5a", 11, "", false},
		{"AC-43/a row at the root reaches every unit", []rules.Row{rest("hospital", 10, false)}, "5a", 10, "hospital", false},
		{"AC-43/the nearest unit above wins", []rules.Row{rest("hospital", 10, false), rest("surgery", 12, false)},
			"5a", 12, "surgery", false},
		{"AC-43/the unit's own row counts", []rules.Row{rest("surgery", 12, false), rest("5a", 9, false)}, "5a", 9, "5a", false},
		{"AC-43/a row of a sibling branch does not count", []rules.Row{rest("hospital", 10, false), rest("surgery", 12, false)},
			"3a", 10, "hospital", false},
		{"AC-43/a row below the unit does not count", []rules.Row{rest("5a", 9, false)}, "surgery", 11, "", false},
		{"AC-43/a lock above keeps a nearer row out", []rules.Row{rest("hospital", 10, true), rest("surgery", 12, false)},
			"5a", 10, "hospital", true},
		{"AC-43/the highest lock wins", []rules.Row{rest("hospital", 10, true), rest("surgery", 12, true)},
			"5a", 10, "hospital", true},
		{"AC-43/a lock binds the unit that set it", []rules.Row{rest("surgery", 12, true), rest("5a", 9, false)},
			"5a", 12, "surgery", true},
		{"AC-43/a lock does not reach another branch", []rules.Row{rest("surgery", 12, true), rest("3a", 9, false)},
			"3a", 9, "3a", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := rules.Resolve(tree, rules.Nursing, c.rows, c.unit)
			if err != nil {
				t.Fatal(err)
			}
			r := got[rules.Rest]
			if r.Setting.Limit != c.hours*60 || r.From != c.from || r.Locked != c.locked {
				t.Errorf("rest = %+v, want %dh from %q, locked %v", r, c.hours, c.from, c.locked)
			}
			if len(got) != len(rules.Settable) {
				t.Errorf("Resolve gave %d rules, want %d", len(got), len(rules.Settable))
			}
			if d := got[rules.Duty]; d.From != "" || d.Setting.Limit != 12*60 {
				t.Errorf("duty = %+v, want the default, untouched by rest's rows", d)
			}
		})
	}
	t.Run("AC-43/each track starts from its own profile", func(t *testing.T) {
		got, err := rules.Resolve(tree, rules.Medicine, nil, "5a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Setting.Limit != 8*60 {
			t.Errorf("Medicine's rest = %+v, want 8h", r)
		}
	})
	t.Run("AC-58/a unit the tree does not hold is unknown", func(t *testing.T) {
		if _, err := rules.Resolve(tree, rules.Nursing, nil, "elsewhere"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("err = %v, want org.ErrUnknownUnit", err)
		}
	})
}

// AC-43: where the shift's unit and the taker's home unit resolve to
// different values, the stricter applies.
func TestAC43TheStricterValueApplies(t *testing.T) {
	set := func(sev rules.Severity, limit int) rules.Setting { return rules.Setting{Severity: sev, Limit: limit} }
	for _, c := range []struct {
		name string
		rule rules.Rule
		a, b rules.Setting
		want rules.Setting
		// either says the order of a and b does not matter.
		either bool
	}{
		{"AC-43/the longer minimum rest", rules.Rest, set(rules.Block, 480), set(rules.Block, 660), set(rules.Block, 660), true},
		{"AC-43/the shorter maximum duty", rules.Duty, set(rules.Block, 1440), set(rules.Block, 720), set(rules.Block, 720), true},
		{"AC-43/the lower maximum in any 7 days", rules.Week, set(rules.Override, 4800), set(rules.Override, 3600),
			set(rules.Override, 3600), true},
		{"AC-43/the fewer consecutive days", rules.Days, set(rules.Block, 6), set(rules.Block, 7), set(rules.Block, 6), true},
		{"AC-43/the lower trade quota", rules.TradeQuota, set(rules.Override, 4), set(rules.Override, 6),
			set(rules.Override, 4), true},
		{"AC-43/the stricter severity, with the stricter limit", rules.Rest, set(rules.Warn, 660), set(rules.Block, 480),
			set(rules.Block, 660), true},
		{"AC-43/a rule that is Off takes the other whole", rules.Week, set(rules.Off, 0), set(rules.Warn, 4800),
			set(rules.Warn, 4800), true},
		{"AC-43/Off on both sides stays Off", rules.Days, set(rules.Off, 7), set(rules.Off, 6), set(rules.Off, 7), false},
		{"AC-43/every quota entry of either, the lower maximum for the same codes", rules.TypeQuota,
			rules.Setting{Severity: rules.Override, Quotas: []rules.Quota{{Codes: []string{"ช", "บ"}, Max: 2}, {Codes: []string{"ด"}, Max: 8}}},
			rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{{Codes: []string{"บ", "ช"}, Max: 1}, {Codes: []string{"ช"}, Max: 20}}},
			rules.Setting{Severity: rules.Block, Quotas: []rules.Quota{
				{Codes: []string{"ช", "บ"}, Max: 1}, {Codes: []string{"ด"}, Max: 8}, {Codes: []string{"ช"}, Max: 20}}}, false},
		{"AC-43/a toggle is the shift unit's", rules.Reason, rules.Setting{On: false}, rules.Setting{On: true},
			rules.Setting{On: false}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rules.Stricter(rules.Settings{c.rule: c.a}, rules.Settings{c.rule: c.b})[c.rule]; !got.Equal(c.want) {
				t.Errorf("Stricter(a, b) = %+v, want %+v", got, c.want)
			}
			if !c.either {
				return
			}
			if got := rules.Stricter(rules.Settings{c.rule: c.b}, rules.Settings{c.rule: c.a})[c.rule]; !got.Equal(c.want) {
				t.Errorf("Stricter(b, a) = %+v, want %+v", got, c.want)
			}
		})
	}
	t.Run("AC-43/a taker at home elsewhere gets the stricter of both units", func(t *testing.T) {
		rows := []rules.Row{rest("5a", 9, false), rest("3a", 12, false),
			{UnitID: "5a", Rule: rules.Week, Setting: rules.Setting{Severity: rules.Warn, Limit: 50 * 60}}}
		got, err := rules.ForParty(tree, rules.Nursing, rows, "5a", "3a")
		if err != nil {
			t.Fatal(err)
		}
		if r := got[rules.Rest]; r.Limit != 12*60 {
			t.Errorf("rest = %+v, want 3A's 12h", r)
		}
		if w := got[rules.Week]; w.Limit != 50*60 || w.Severity != rules.Override {
			t.Errorf("week = %+v, want 5A's 50h at the default's Override", w)
		}
		if len(got) != len(rules.Settable) {
			t.Errorf("ForParty gave %d rules, want %d", len(got), len(rules.Settable))
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/rules
```

Expected: the build fails: `undefined: rules.Row` and the other names
the tests use (`Resolve`, `ForParty`, `Stricter`).

- [ ] **Step 3: Write the resolution**

Create `src/server/internal/rules/resolve.go`:

```go
package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Row is one rule an Org Admin set at one unit, for one track.
type Row struct {
	UnitID  string
	Rule    Rule
	Setting Setting
	// Locked keeps the units below UnitID from setting Rule for the track:
	// their own rows no longer count (AC-43).
	Locked bool
}

// Resolved is a rule's setting at a unit, and where it comes from.
type Resolved struct {
	Setting Setting
	// From is the unit whose row sets it, or "" for the track's defaults.
	From string
	// Locked reports that From locked it, so no unit below can change it.
	Locked bool
}

// Resolve returns every settable rule's setting at unit unitID, for a
// track with profile p and rows (AC-43). For each rule, the nearest unit at
// or above unitID whose row sets it wins, unless a unit above that one
// locked it: then the highest lock wins. Without a row, the profile's
// default applies. Rows of units off the path from the root to unitID, and
// of rules that are not settable, do not count. A unit tree does not hold
// returns an error wrapping org.ErrUnknownUnit.
func Resolve(tree *org.Tree, p Profile, rows []Row, unitID string) (map[Rule]Resolved, error) {
	path, err := pathTo(tree, unitID)
	if err != nil {
		return nil, err
	}
	at := map[string]map[Rule]Row{}
	for _, r := range rows {
		if at[r.UnitID] == nil {
			at[r.UnitID] = map[Rule]Row{}
		}
		at[r.UnitID][r.Rule] = r
	}
	defaults := Defaults(p)
	out := make(map[Rule]Resolved, len(Settable))
	for _, rule := range Settable {
		res := Resolved{Setting: defaults[rule]}
		for _, u := range path {
			r, ok := at[u][rule]
			if !ok {
				continue
			}
			res = Resolved{Setting: r.Setting, From: u, Locked: r.Locked}
			if r.Locked {
				break
			}
		}
		out[rule] = res
	}
	return out, nil
}

// pathTo returns the units from the root down to unitID.
func pathTo(tree *org.Tree, unitID string) ([]string, error) {
	u, ok := tree.Unit(unitID)
	if !ok {
		return nil, fmt.Errorf("rules: %w: %q", org.ErrUnknownUnit, unitID)
	}
	path := []string{u.ID}
	for u.ParentID != "" {
		u, _ = tree.Unit(u.ParentID)
		path = append(path, u.ID)
	}
	slices.Reverse(path)
	return path, nil
}

// ForParty returns the settings of one party to a trade of a shift of unit
// shiftUnitID, for the party's track with profile p and rows: where the
// shift's unit and the party's home unit resolve to different values, the
// stricter applies (AC-43).
func ForParty(tree *org.Tree, p Profile, rows []Row, shiftUnitID, homeUnitID string) (Settings, error) {
	shift, err := Resolve(tree, p, rows, shiftUnitID)
	if err != nil {
		return nil, err
	}
	home, err := Resolve(tree, p, rows, homeUnitID)
	if err != nil {
		return nil, err
	}
	a, b := Settings{}, Settings{}
	for rule := range shift {
		a[rule], b[rule] = shift[rule].Setting, home[rule].Setting
	}
	return Stricter(a, b), nil
}

// severityRank orders the severities, the strictest highest.
func severityRank(s Severity) int { return len(Severities) - slices.Index(Severities, s) }

// Stricter returns, rule by rule, the stricter of a and b (AC-43): a check
// that is Off takes the other's setting whole; otherwise the stricter
// severity and the stricter limit, each on its own: the longer minimum
// rest, the lower maximum for every other check, and for the shift-type
// quota every entry of either, with the lower maximum where both have the
// same codes. A toggle is a release setting, which only the shift's unit
// decides, so it takes a's. A rule only one of them has keeps its setting.
func Stricter(a, b Settings) Settings {
	out := Settings{}
	for rule, s := range b {
		out[rule] = s
	}
	for rule, x := range a {
		y, ok := b[rule]
		switch {
		case !ok || rule.Toggle() || y.Severity == Off:
			out[rule] = x
		case x.Severity == Off:
			out[rule] = y
		default:
			out[rule] = stricter(rule, x, y)
		}
	}
	return out
}

// stricter returns the stricter of two settings of a check, neither Off.
func stricter(rule Rule, x, y Setting) Setting {
	s := x
	if severityRank(y.Severity) > severityRank(x.Severity) {
		s.Severity = y.Severity
	}
	switch rule {
	case Rest:
		s.Limit = max(x.Limit, y.Limit)
	case TypeQuota:
		s.Quotas = mergeQuotas(x.Quotas, y.Quotas)
	default:
		s.Limit = min(x.Limit, y.Limit)
	}
	return s
}

// mergeQuotas returns every entry of a, then those of b with other codes,
// each with the lower maximum of the two for the same codes.
func mergeQuotas(a, b []Quota) []Quota {
	key := func(q Quota) string {
		codes := slices.Clone(q.Codes)
		slices.Sort(codes)
		return strings.Join(codes, "+")
	}
	out := make([]Quota, 0, len(a)+len(b))
	index := map[string]int{}
	for _, q := range slices.Concat(a, b) {
		if i, ok := index[key(q)]; ok {
			out[i].Max = min(out[i].Max, q.Max)
			continue
		}
		index[key(q)] = len(out)
		out = append(out, Quota{Codes: slices.Clone(q.Codes), Max: q.Max})
	}
	return out
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal/rules)" && go vet ./internal/rules && go test ./internal/rules
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

```sh
git add src/server/internal/rules/resolve.go \
  src/server/internal/rules/resolve_test.go
git commit -m "<ticket> feat: resolve rule settings through the unit tree"
```

---

### Task 4: Store rule settings (AC-43, AC-44, AC-58)

Migration 0018 adds `tracks.rule_defaults` and `rule_settings` (D1, D2).
`store.go` reads and writes them inside `db.InOrg`, so row-level security
scopes every query.

- **The table** follows the tenancy rules. Its `rule_settings_shape`
  check keeps each row's shape: a toggle has only `enabled`; the type
  quota a severity and a JSON array of lines; every other check a severity
  and a limit. Bounds are Go's (`Validate`, D16); the schema only keeps
  the shape, and a limit within a week.
- **`Set`** validates, refuses a unit the tree does not hold (`db.ErrNotFound`)
  and a rule a unit above locked (`ErrLockedAbove`, D11), then upserts.
  It returns the row before, for the audit.
- **`Clear`** deletes a unit's row and returns it; `nil` when there was
  none.
- **`SetTrackProfile`** returns the profile it replaced.
- Every write runs in a savepoint, so a refused write leaves the
  transaction usable, as in Plans 3 and 4.

**Files:**
- Create: `src/server/internal/db/migrations/0018_rule_settings.sql`, `src/server/internal/rules/validate.go`, `src/server/internal/rules/store.go`
- Modify: `src/server/internal/db/migration_pins_test.go`
- Test: `src/server/internal/rules/store_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rules/store_test.go`:

```go
package rules_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// dbFixture is Hospital → Surgery → Ward 5A, Ward 5B on PostgreSQL, with a
// Nursing track.
type dbFixture struct {
	pool                  *db.AppPool
	org                   org.Org
	surgery, ward, ward5b org.Unit
	nursing               track.Track
}

func newDBFixture(t *testing.T, pool *db.AppPool) dbFixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	f := dbFixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if f.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if f.ward, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		if f.ward5b, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5B"); err != nil {
			return err
		}
		f.nursing, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
		return err
	})
	return f
}

// in runs fn in a committed transaction of the fixture's organisation, with
// its tree.
func (f dbFixture) in(t *testing.T, fn func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		return fn(ctx, tx, tree)
	})
}

// set stores r for the Nursing track and returns the refusal, if any.
func (f dbFixture) set(t *testing.T, r rules.Row) error {
	t.Helper()
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		_, refused = rules.Set(ctx, tx, tree, f.nursing.ID, r)
		return nil
	})
	return refused
}

// resolve returns the Nursing track's settings at unit.
func (f dbFixture) resolve(t *testing.T, unit string) map[rules.Rule]rules.Resolved {
	t.Helper()
	var got map[rules.Rule]rules.Resolved
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		p, err := rules.TrackProfile(ctx, tx, f.nursing.ID)
		if err != nil {
			return err
		}
		rows, err := rules.Rows(ctx, tx, f.nursing.ID)
		if err != nil {
			return err
		}
		got, err = rules.Resolve(tree, p, rows, unit)
		return err
	})
	return got
}

// AC-44: a new organisation's tracks start from Nursing's defaults, with
// nothing stored; an Org Admin can start a track from Medicine's instead.
func TestAC44ATrackStartsFromItsDefaults(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	got := f.resolve(t, f.ward.ID)
	for _, r := range rules.Settable {
		if got[r].From != "" || !got[r].Setting.Equal(rules.Defaults(rules.Nursing)[r]) {
			t.Errorf("%s = %+v, want Nursing's default", r, got[r])
		}
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		before, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, rules.Medicine)
		if err != nil || before != rules.Nursing {
			t.Errorf("SetTrackProfile = %q, %v; want it to replace nursing", before, err)
		}
		if _, err := rules.SetTrackProfile(ctx, tx, f.nursing.ID, "private"); !errors.Is(err, rules.ErrInvalidProfile) {
			t.Errorf("SetTrackProfile(private) = %v, want ErrInvalidProfile", err)
		}
		return nil
	})
	if r := f.resolve(t, f.ward.ID)[rules.Rest]; r.Setting.Limit != 8*60 {
		t.Errorf("rest = %+v, want Medicine's 8h", r)
	}
}

// AC-43: rule settings are stored per track and unit, inherited down the
// tree, and kept from units below a lock.
func TestAC43RuleSettingsAreStoredInheritedAndLocked(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	root := f.org.RootUnitID
	quota := rules.Setting{Severity: rules.Warn, Quotas: []rules.Quota{{Codes: []string{" ด "}, Max: 6}}}
	for _, r := range []rules.Row{
		{UnitID: root, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 10 * 60}},
		{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 12 * 60}, Locked: true},
		{UnitID: f.ward.ID, Rule: rules.TypeQuota, Setting: quota},
		{UnitID: f.ward.ID, Rule: rules.Reason, Setting: rules.Setting{Severity: rules.Block, Limit: 9, On: true}},
	} {
		if err := f.set(t, r); err != nil {
			t.Fatalf("Set(%+v) = %v", r, err)
		}
	}
	t.Run("AC-43/a ward inherits its department's locked rule and keeps its own", func(t *testing.T) {
		got := f.resolve(t, f.ward.ID)
		if r := got[rules.Rest]; r.From != f.surgery.ID || !r.Locked || r.Setting.Limit != 12*60 || r.Setting.Severity != rules.Warn {
			t.Errorf("rest = %+v, want Surgery's locked 12h at Warn", r)
		}
		if q := got[rules.TypeQuota]; q.From != f.ward.ID || len(q.Setting.Quotas) != 1 || q.Setting.Quotas[0].Codes[0] != "ด" {
			t.Errorf("type quota = %+v, want the ward's ด ≤ 6, its code trimmed", q)
		}
		if r := got[rules.Reason]; !r.Setting.Equal(rules.Setting{On: true}) {
			t.Errorf("reason = %+v, want only On kept", r)
		}
		if r := f.resolve(t, root)[rules.Rest]; r.From != root || r.Setting.Limit != 10*60 {
			t.Errorf("the root's rest = %+v, want its own 10h", r)
		}
	})
	t.Run("AC-43/a unit below a lock cannot set the rule", func(t *testing.T) {
		err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}})
		if !errors.Is(err, rules.ErrLockedAbove) {
			t.Errorf("Set under a lock = %v, want ErrLockedAbove", err)
		}
		if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}); err != nil {
			t.Errorf("Set of another rule = %v, want it stored", err)
		}
	})
	t.Run("AC-43/the unit that locked a rule can change it, and above it the lock does not bind", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 11 * 60},
			Locked: true}); err != nil {
			t.Errorf("Set at the lock = %v", err)
		}
		if err := f.set(t, rules.Row{UnitID: root, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 9 * 60}}); err != nil {
			t.Errorf("Set above the lock = %v", err)
		}
	})
	t.Run("AC-43/clearing a rule inherits it again", func(t *testing.T) {
		var before *rules.Row
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			var err error
			before, err = rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.TypeQuota)
			return err
		})
		if before == nil || before.Setting.Quotas[0].Max != 6 {
			t.Errorf("Clear = %+v, want the ward's quota", before)
		}
		if q := f.resolve(t, f.ward.ID)[rules.TypeQuota]; q.From != "" || q.Setting.Quotas[0].Max != 2 {
			t.Errorf("type quota = %+v, want the default again", q)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
			again, err := rules.Clear(ctx, tx, f.nursing.ID, f.ward.ID, rules.TypeQuota)
			if again != nil || err != nil {
				t.Errorf("Clear again = %+v, %v; want nothing to clear", again, err)
			}
			return nil
		})
	})
	t.Run("AC-43/setting a rule again returns the setting it replaces", func(t *testing.T) {
		var before *rules.Row
		f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
			var err error
			before, err = rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Duty,
				Setting: rules.Setting{Severity: rules.Warn, Limit: 700}})
			return err
		})
		if before == nil || before.Setting.Limit != 600 || before.Setting.Severity != rules.Block {
			t.Errorf("before = %+v, want the 600-minute Block duty", before)
		}
	})
}

// AC-43: a setting outside its rule's bounds is refused before the
// database is reached, and the table refuses a setting of the wrong shape.
func TestAC43ASettingIsValidated(t *testing.T) {
	f := newDBFixture(t, testdb.New(t))
	for _, c := range []struct {
		name string
		row  rules.Row
		want error
	}{
		{"AC-43/an unknown rule", rules.Row{Rule: "streak", Setting: rules.Setting{Severity: rules.Warn, Limit: 3}}, rules.ErrUnknownRule},
		{"AC-43/the cutoff is a setting, not a rule", rules.Row{Rule: rules.Cutoff, Setting: rules.Setting{Severity: rules.Block, Limit: 60}},
			rules.ErrUnknownRule},
		{"AC-43/an unknown severity", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: "maybe", Limit: 600}}, rules.ErrInvalidSeverity},
		{"AC-43/a rest of no minutes", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block}}, rules.ErrInvalidLimit},
		{"AC-43/a rest over 48 hours", rules.Row{Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 48*60 + 1}},
			rules.ErrInvalidLimit},
		{"AC-43/more than 168 hours in 168 hours", rules.Row{Rule: rules.Week, Setting: rules.Setting{Severity: rules.Block, Limit: 10081}},
			rules.ErrInvalidLimit},
		{"AC-43/more than 31 days in a row", rules.Row{Rule: rules.Days, Setting: rules.Setting{Severity: rules.Block, Limit: 32}},
			rules.ErrInvalidLimit},
		{"AC-43/a quota with no entry", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn}}, rules.ErrInvalidQuota},
		{"AC-43/a quota entry with a code twice", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{"ช", " ช"}, Max: 2}}}}, rules.ErrInvalidQuota},
		{"AC-43/a quota entry with a blank code", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{" "}, Max: 2}}}}, rules.ErrInvalidQuota},
		{"AC-43/a quota over 31 days", rules.Row{Rule: rules.TypeQuota, Setting: rules.Setting{Severity: rules.Warn,
			Quotas: []rules.Quota{{Codes: []string{"ด"}, Max: 32}}}}, rules.ErrInvalidQuota},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.row.UnitID = f.ward.ID
			if err := f.set(t, c.row); !errors.Is(err, c.want) {
				t.Errorf("Set = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-43/the table refuses a check without a severity", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `INSERT INTO rule_settings (track_id, unit_id, rule, limit_value)
				VALUES ($1, $2, 'rest', 600)`, f.nursing.ID, f.ward.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "rule_settings_shape") {
			t.Errorf("err = %v, want rule_settings_shape", err)
		}
	})
}

// AC-58: another organisation's track, unit and rule settings read as
// missing.
func TestAC58AnotherOrganisationsRuleSettingsAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newDBFixture(t, pool), newDBFixture(t, pool)
	if err := other.set(t, rules.Row{UnitID: other.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		if rows, err := rules.Rows(ctx, tx, other.nursing.ID); err != nil || len(rows) != 0 {
			t.Errorf("Rows of their track = %+v, %v; want none", rows, err)
		}
		if _, err := rules.TrackProfile(ctx, tx, other.nursing.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("TrackProfile of their track = %v, want db.ErrNotFound", err)
		}
		row := rules.Row{UnitID: f.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 600}}
		if _, err := rules.Set(ctx, tx, tree, other.nursing.ID, row); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Set on their track = %v, want db.ErrNotFound", err)
		}
		row.UnitID = other.ward.ID
		if _, err := rules.Set(ctx, tx, tree, f.nursing.ID, row); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Set at their unit = %v, want db.ErrNotFound", err)
		}
		return nil
	})
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/rules
```

Expected: the build fails: `undefined: rules.Set`, `undefined:
rules.TrackProfile`, `undefined: rules.Rows` and the other names the tests
use.

- [ ] **Step 3: Write the migration and pin it**

Create `src/server/internal/db/migrations/0018_rule_settings.sql`:

```sql
-- Rule settings (AC-41 to AC-44): the rules an Org Admin sets per track and
-- unit, and the defaults each track starts from. The rule names, their
-- defaults and every bound are in Go (internal/rules), as the permission
-- catalogue is (0009); this schema stores only what an organisation
-- changed.
--
-- rule_defaults names the defaults of AC-44 a track starts from: Nursing's
-- or Medicine's (rules.Profile). Every existing track starts from Nursing's.
ALTER TABLE tracks
    ADD COLUMN rule_defaults text NOT NULL DEFAULT 'nursing'
        CONSTRAINT tracks_rule_defaults_check CHECK (rule_defaults IN ('nursing', 'medicine'));

-- A row sets one rule of one track at one unit, for the unit and its
-- subtree (AC-43): the nearest unit at or above a shift's unit that has a
-- row wins, unless a unit above it has a locked row, which keeps every row
-- below it from counting. A unit without a row inherits; clearing a rule
-- deletes its row. Who changed it, and the values before and after, are in
-- the audit log (rule.set, rule.cleared).
--
-- A check has a severity and either a limit (minutes for rest, duty and
-- week; days for days; trades for trade_quota) or, for type_quota, its
-- entries as a JSON array of {"codes": [...], "max": n}. A toggle (reason,
-- on_top) has only enabled. rules.Validate bounds each value first; the
-- checks here keep the shape. This table follows the server README's
-- tenancy rules.
CREATE TABLE rule_settings (
    org_id      uuid NOT NULL DEFAULT current_org_id() CONSTRAINT rule_settings_org_id_fkey REFERENCES orgs (id),
    track_id    uuid NOT NULL,
    unit_id     uuid NOT NULL,
    rule        text NOT NULL CONSTRAINT rule_settings_rule_check
                    CHECK (rule IN ('rest', 'duty', 'week', 'days', 'type_quota', 'trade_quota', 'reason', 'on_top')),
    severity    text CONSTRAINT rule_settings_severity_check CHECK (severity IN ('block', 'override', 'warn', 'off')),
    limit_value integer CONSTRAINT rule_settings_limit_check CHECK (limit_value BETWEEN 0 AND 10080),
    quotas      jsonb,
    enabled     boolean,
    locked      boolean NOT NULL DEFAULT false,
    CONSTRAINT rule_settings_pkey PRIMARY KEY (org_id, track_id, unit_id, rule),
    CONSTRAINT rule_settings_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    CONSTRAINT rule_settings_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT rule_settings_shape CHECK (CASE
        WHEN rule IN ('reason', 'on_top') THEN
            enabled IS NOT NULL AND severity IS NULL AND limit_value IS NULL AND quotas IS NULL
        WHEN rule = 'type_quota' THEN
            severity IS NOT NULL AND quotas IS NOT NULL AND jsonb_typeof(quotas) = 'array'
                AND limit_value IS NULL AND enabled IS NULL
        ELSE
            severity IS NOT NULL AND limit_value IS NOT NULL AND quotas IS NULL AND enabled IS NULL
    END)
);

-- What rule_settings_unit_fk looks up; the primary key serves the track's.
CREATE INDEX rule_settings_unit ON rule_settings (org_id, unit_id);

ALTER TABLE rule_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rule_settings
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Pin it. `shasum -a 256 internal/db/migrations/0018_rule_settings.sql`
prints the pin below; a different pin means the file differs from this
plan's.

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 5b24426..9a1d4f0 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -33,6 +33,7 @@ var migrationPins = map[string]string{
 	"0015_rosters.sql":        "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
 	"0016_notifications.sql":  "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
 	"0017_audit_targets.sql":  "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
+	"0018_rule_settings.sql":  "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

- [ ] **Step 4: Write the bounds and the store**

Create `src/server/internal/rules/validate.go`:

```go
package rules

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// Range is the values a check's limit may take, inclusive.
type Range struct{ Min, Max int }

// Limits are the bounds of each check's limit: rest and duty up to 48
// hours, the 7-day maximum up to the whole window, up to 31 days in a row,
// and up to 100 trades a month.
var Limits = map[Rule]Range{
	Rest:       {Min: 1, Max: 48 * hour},
	Duty:       {Min: 1, Max: 48 * hour},
	Week:       {Min: 1, Max: int(Window.Minutes())},
	Days:       {Min: 1, Max: 31},
	TradeQuota: {Min: 0, Max: 100},
}

// The bounds of the shift-type quota: how many entries, how many codes an
// entry names, and its most days a month.
const (
	MaxQuotas     = 10
	MaxQuotaCodes = 4
	MaxQuotaDays  = 31
)

// Errors returned by Validate and the store, besides db.ErrNotFound.
var (
	// ErrUnknownRule reports a rule name that is not settable.
	ErrUnknownRule     = errors.New("unknown rule")
	ErrInvalidSeverity = errors.New("the severity is block, override, warn or off")
	ErrInvalidLimit    = errors.New("the limit is outside the rule's range")
	ErrInvalidQuota    = errors.New("a shift-type quota needs 1 to 10 entries, each of 1 to 4 different codes and at most 31 days")
	ErrInvalidProfile  = errors.New("the defaults are nursing or medicine")
	// ErrLockedAbove reports setting a rule at a unit below one that locked
	// it for the track.
	ErrLockedAbove = errors.New("a unit above locked this rule")
)

// Validate returns s as rule stores it: a toggle keeps only On, a check
// only its severity and its limit or, for TypeQuota, its entries, each code
// cleaned as shift types clean theirs (AC-04). A rule that is not settable
// returns an error wrapping ErrUnknownRule.
func Validate(rule Rule, s Setting) (Setting, error) {
	if !rule.Known() {
		return Setting{}, fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if rule.Toggle() {
		return Setting{On: s.On}, nil
	}
	if !s.Severity.Valid() {
		return Setting{}, ErrInvalidSeverity
	}
	if rule != TypeQuota {
		if r := Limits[rule]; s.Limit < r.Min || s.Limit > r.Max {
			return Setting{}, ErrInvalidLimit
		}
		return Setting{Severity: s.Severity, Limit: s.Limit}, nil
	}
	if len(s.Quotas) == 0 || len(s.Quotas) > MaxQuotas {
		return Setting{}, ErrInvalidQuota
	}
	out := Setting{Severity: s.Severity, Quotas: make([]Quota, 0, len(s.Quotas))}
	for _, q := range s.Quotas {
		if len(q.Codes) == 0 || len(q.Codes) > MaxQuotaCodes || q.Max < 0 || q.Max > MaxQuotaDays {
			return Setting{}, ErrInvalidQuota
		}
		codes := make([]string, 0, len(q.Codes))
		for _, c := range q.Codes {
			c, err := shifttype.CleanCode(c)
			if err != nil || slices.Contains(codes, c) {
				return Setting{}, ErrInvalidQuota
			}
			codes = append(codes, c)
		}
		out.Quotas = append(out.Quotas, Quota{Codes: codes, Max: q.Max})
	}
	return out, nil
}
```

Create `src/server/internal/rules/store.go`:

```go
package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// quotaJSON is a Quota as rule_settings.quotas stores it.
type quotaJSON struct {
	Codes []string `json:"codes"`
	Max   int      `json:"max"`
}

// TrackProfile returns the defaults track trackID starts from, of the
// organisation tx is scoped to. Another organisation's track, an unknown
// ID and one that is not a UUID return an error wrapping db.ErrNotFound.
func TrackProfile(ctx context.Context, tx pgx.Tx, trackID string) (Profile, error) {
	if err := db.CheckID(trackID); err != nil {
		return "", fmt.Errorf("track: %w", err)
	}
	var p Profile
	err := tx.QueryRow(ctx, "SELECT rule_defaults FROM tracks WHERE id = $1::uuid", trackID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("track %q: %w", trackID, db.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("track profile: %w", err)
	}
	return p, nil
}

// SetTrackProfile sets the defaults track trackID starts from (AC-44) and
// returns the ones it replaces. A profile that is not one of Profiles
// returns ErrInvalidProfile before the database is reached. It writes in a
// savepoint, so a refusal leaves tx usable.
func SetTrackProfile(ctx context.Context, tx pgx.Tx, trackID string, p Profile) (Profile, error) {
	if !p.Valid() {
		return "", ErrInvalidProfile
	}
	before, err := TrackProfile(ctx, tx, trackID)
	if err != nil {
		return "", err
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, "UPDATE tracks SET rule_defaults = $2 WHERE id = $1::uuid", trackID, string(p))
		return err
	})
	if err != nil {
		return "", fmt.Errorf("set track profile: %w", err)
	}
	return before, nil
}

// Rows returns every rule set for track trackID, of the organisation tx is
// scoped to, by unit, then rule. A track of another organisation has none.
func Rows(ctx context.Context, tx pgx.Tx, trackID string) ([]Row, error) {
	if err := db.CheckID(trackID); err != nil {
		return nil, fmt.Errorf("track: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT unit_id::text, rule, coalesce(severity, ''), coalesce(limit_value, 0), quotas, coalesce(enabled, false), locked
		FROM rule_settings WHERE track_id = $1::uuid ORDER BY unit_id, rule`, trackID)
	if err != nil {
		return nil, fmt.Errorf("rule settings: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) {
		var r Row
		var quotas []byte
		if err := row.Scan(&r.UnitID, &r.Rule, &r.Setting.Severity, &r.Setting.Limit, &quotas, &r.Setting.On, &r.Locked); err != nil {
			return Row{}, err
		}
		if quotas != nil {
			var qs []quotaJSON
			if err := json.Unmarshal(quotas, &qs); err != nil {
				return Row{}, fmt.Errorf("quotas: %w", err)
			}
			for _, q := range qs {
				r.Setting.Quotas = append(r.Setting.Quotas, Quota(q))
			}
		}
		return r, nil
	})
	if err != nil {
		return nil, fmt.Errorf("rule settings: %w", err)
	}
	return out, nil
}

// Set stores r for track trackID, replacing any row the unit had for the
// rule, and returns the row it replaces, or nil (AC-43). The setting is
// validated first (Validate). A unit tree does not hold, and a track of
// another organisation, return an error wrapping db.ErrNotFound; a rule a
// unit above r.UnitID locked for the track, ErrLockedAbove. So that no
// other change comes between the check of the locks and the write, the
// caller holds the organisation's lock (httpapi's lockTree). It writes in
// a savepoint, so a refusal leaves tx usable.
func Set(ctx context.Context, tx pgx.Tx, tree *org.Tree, trackID string, r Row) (*Row, error) {
	set, err := Validate(r.Rule, r.Setting)
	if err != nil {
		return nil, err
	}
	r.Setting = set
	path, err := pathTo(tree, r.UnitID)
	if err != nil {
		return nil, fmt.Errorf("unit: %w", db.ErrNotFound)
	}
	rows, err := Rows(ctx, tx, trackID)
	if err != nil {
		return nil, err
	}
	var before *Row
	for _, x := range rows {
		if x.Rule != r.Rule {
			continue
		}
		if x.UnitID == r.UnitID {
			before = &x
			continue
		}
		for _, u := range path[:len(path)-1] {
			if x.UnitID == u && x.Locked {
				return nil, ErrLockedAbove
			}
		}
	}
	var severity, limit, quotas, enabled any
	switch {
	case r.Rule.Toggle():
		enabled = set.On
	case r.Rule == TypeQuota:
		qs := make([]quotaJSON, len(set.Quotas))
		for i, q := range set.Quotas {
			qs[i] = quotaJSON(q)
		}
		b, err := json.Marshal(qs)
		if err != nil {
			return nil, fmt.Errorf("quotas: %w", err)
		}
		severity, quotas = string(set.Severity), b
	default:
		severity, limit = string(set.Severity), set.Limit
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO rule_settings (track_id, unit_id, rule, severity, limit_value, quotas, enabled, locked)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (org_id, track_id, unit_id, rule) DO UPDATE SET severity = EXCLUDED.severity,
				limit_value = EXCLUDED.limit_value, quotas = EXCLUDED.quotas, enabled = EXCLUDED.enabled, locked = EXCLUDED.locked`,
			trackID, r.UnitID, string(r.Rule), severity, limit, quotas, enabled, r.Locked)
		return err
	})
	if err != nil {
		return nil, writeError(err)
	}
	return before, nil
}

// Clear deletes the row unit unitID has for rule of track trackID, so the
// unit inherits it again, and returns the row, or nil when it had none.
// It writes in a savepoint, so a refusal leaves tx usable.
func Clear(ctx context.Context, tx pgx.Tx, trackID, unitID string, rule Rule) (*Row, error) {
	if !rule.Known() {
		return nil, fmt.Errorf("%w: %q", ErrUnknownRule, rule)
	}
	if err := db.CheckID(unitID); err != nil {
		return nil, fmt.Errorf("unit: %w", err)
	}
	rows, err := Rows(ctx, tx, trackID)
	if err != nil {
		return nil, err
	}
	var before *Row
	for _, x := range rows {
		if x.UnitID == unitID && x.Rule == rule {
			before = &x
		}
	}
	if before == nil {
		return nil, nil
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, "DELETE FROM rule_settings WHERE track_id = $1::uuid AND unit_id = $2::uuid AND rule = $3",
			trackID, unitID, string(rule))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("clear rule setting: %w", err)
	}
	return before, nil
}

// writeError returns the package's error for a write to rule_settings that
// one of its constraints refused, and err itself otherwise, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "rule_settings_track_fk"):
		return fmt.Errorf("track: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rule_settings_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "rule_settings_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return fmt.Errorf("set rule setting: %w", err)
}
```

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/db ./internal/rules ./internal/track
```

Expected: `gofmt` prints nothing and every command exits 0. In
`internal/db`, the pin test and `TestAC58EveryTableHasTheTenantPolicy`
pass with the new table.

- [ ] **Step 6: Commit**

```sh
git add src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0018_rule_settings.sql \
  src/server/internal/rules/store.go \
  src/server/internal/rules/store_test.go \
  src/server/internal/rules/validate.go
git commit -m "<ticket> feat: store rule settings per track and unit"
```

---

### Task 5: Check a trade on PostgreSQL (AC-42, AC-43)

`rules.Check` is the function Plan 8 calls (D14). It reads one trade's
input in the organisation the transaction is scoped to, and evaluates it.

- **`roster.GetScheduled`** reads one published shift with its type code
  and minimum rank. A Draft's shift, or another organisation's, is
  `db.ErrNotFound` (D9).
- **`roster.ScheduleOf`** reads a person's published shifts in every unit
  that overlap a time range.
- **`Check`** reads the tree, the zone and the cutoff (`orgs`), the shift,
  the taker, the holder if any, each party's track profile and rows, and
  the taker's schedule within `Lookaround` of the shift. It resolves each
  party's settings with `ForParty`, the shift's unit against the party's
  home unit, and calls `Evaluate`. A taker who holds the shift is
  `ErrOwnShift`.

**Files:**
- Create: `src/server/internal/roster/schedule.go`, `src/server/internal/rules/check.go`
- Test: `src/server/internal/rules/check_test.go`

- [ ] **Step 1: Write the failing tests**

The fixture has two wards in one hospital, Ann at 5A and Cat at 5B, and a
ช (07:00, 8 hours) and a ด (22:00, 8 hours) shift type. `add` puts a
shift on a roster, published or left a Draft.

Create `src/server/internal/rules/check_test.go`:

```go
package rules_test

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
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// november and december are the months the trading fixture rosters: plain
// data, never today's months, since Request.Now is given.
var (
	november = roster.Month{Year: 2026, Month: time.November}
	december = roster.Month{Year: 2026, Month: time.December}
)

// trading is the database fixture with Ann at home in Ward 5A and Cat in
// Ward 5B, the morning (ช, 07:00 for 8h) and night (ด, 22:00 for 8h)
// types, and November's published rosters of both wards.
type trading struct {
	dbFixture
	ann, cat       people.Person
	morning, night shifttype.Type
}

func newTrading(t *testing.T, pool *db.AppPool) trading {
	t.Helper()
	f := trading{dbFixture: newDBFixture(t, pool)}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		var err error
		for _, p := range []struct {
			to             *people.Person
			id, name, home string
		}{{&f.ann, "N0001", "Ann", f.ward.ID}, {&f.cat, "N0002", "Cat", f.ward5b.ID}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.id, Name: p.name, TrackID: f.nursing.ID,
				RankID: f.nursing.Ranks[0].ID, HomeUnitID: p.home}); err != nil {
				return err
			}
		}
		if f.morning, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID}); err != nil {
			return err
		}
		f.night, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: 22 * 60, Length: 8 * 60,
			Colour: "#000080", TrackID: f.nursing.ID})
		return err
	})
	return f
}

// add commits a shift of type st on day of month m for p in unit, in a
// roster published or left a Draft, and returns its ID.
func (f trading) add(t *testing.T, unit string, p people.Person, st shifttype.Type, m roster.Month, day int, publish bool) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx, tree *org.Tree) error {
		r, _, err := roster.Ensure(ctx, tx, unit, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: unit, Month: m, Loc: bangkok}, m.Date(day), st, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		if publish {
			_, _, err = roster.Publish(ctx, tx, r.ID)
		}
		return err
	})
	return id
}

// check runs rules.Check for req, with Now at the start of November in
// Bangkok unless req sets it.
func (f trading) check(t *testing.T, req rules.Request) (rules.Report, error) {
	t.Helper()
	if req.Now.IsZero() {
		req.Now = time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok)
	}
	var r rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		r, refused = rules.Check(ctx, tx, req)
		return nil
	})
	return r, refused
}

// AC-42: on PostgreSQL, a trade is checked on the taker's published
// schedule in every unit, with each side's settings at the shift's unit
// and their home unit.
func TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00 on the 10th, Ward 5A
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID}

	t.Run("AC-42/with nothing else in the schedule, the trade passes", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil || r.Outcome() != rules.Pass {
			t.Errorf("Check = %+v, %v; want a pass", r, err)
		}
	})
	t.Run("AC-42/a shift of a Draft is not yet in the schedule", func(t *testing.T) {
		last := f.add(t, f.ward.ID, f.ann, f.morning, november, 30, true)
		f.add(t, f.ward5b.ID, f.cat, f.morning, december, 1, false) // the next day, in a Draft
		r, err := f.check(t, rules.Request{ShiftID: last, TakerID: f.cat.ID})
		if err != nil {
			t.Fatal(err)
		}
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "1" {
			t.Errorf("days = %+v, want 1: the Draft's 1 December does not count", d)
		}
	})
	f.add(t, f.ward5b.ID, f.cat, f.night, november, 9, true) // 22:00 on the 9th to 06:00, her home ward
	t.Run("AC-42/a published shift in her home unit breaks the rest", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		got := result(t, r, rules.Rest, rules.Taker)
		if got.Passed || got.Actual != "60" || got.Limit != "660" || r.Outcome() != rules.Blocked {
			t.Errorf("rest = %+v, outcome %s; want a Block failure, 60 of 660 minutes", got, r.Outcome())
		}
		if d := result(t, r, rules.Days, rules.Taker); d.Actual != "2" {
			t.Errorf("days = %+v, want the 9th and the 10th", d)
		}
	})
	t.Run("AC-43/a lower rest at the shift's unit gives way to her home unit's stricter default", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.ward.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 30}}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); got.Limit != "660" {
			t.Errorf("rest = %+v, want 5B's 660 minutes", got)
		}
	})
	t.Run("AC-43/where both units set lower values, the higher of the two applies", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.ward5b.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 45}}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed || got.Limit != "45" || got.Severity != rules.Block {
			t.Errorf("rest = %+v, want a pass at 45 minutes, at 5A's Block", got)
		}
	})
	t.Run("AC-43/a lock at the department holds both wards", func(t *testing.T) {
		if err := f.set(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Override, Limit: 600},
			Locked: true}); err != nil {
			t.Fatal(err)
		}
		r, _ := f.check(t, req)
		if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Limit != "600" || got.Severity != rules.Override {
			t.Errorf("rest = %+v, want Surgery's locked 600 at Override", got)
		}
		if r.Outcome() != rules.NeedOverride {
			t.Errorf("Outcome = %s, want override", r.Outcome())
		}
	})
	t.Run("AC-42/the trade quota runs for the holder", func(t *testing.T) {
		with := req
		with.HolderTrades = 4
		r, _ := f.check(t, with)
		if got := result(t, r, rules.TradeQuota, rules.Holder); got.Passed || got.Actual != "5" {
			t.Errorf("holder's trade quota = %+v, want a failure at 5", got)
		}
	})
	t.Run("AC-42/the cutoff is the organisation's setting", func(t *testing.T) {
		late := req
		late.Now = time.Date(2026, time.November, 9, 8, 0, 0, 0, bangkok) // 23h before the start
		r, _ := f.check(t, late)
		if got := result(t, r, rules.Cutoff, rules.Taker); got.Passed || got.Limit != "1440" || got.Actual != "1380" {
			t.Errorf("cutoff = %+v, want a failure, 1380 of 1440 minutes", got)
		}
	})
	t.Run("AC-42/a Draft's shift cannot be checked", func(t *testing.T) {
		draft := f.add(t, f.ward.ID, f.ann, f.morning, december, 10, false)
		if _, err := f.check(t, rules.Request{ShiftID: draft, TakerID: f.cat.ID}); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Check = %v, want db.ErrNotFound", err)
		}
	})
	t.Run("AC-42/the holder cannot take their own shift", func(t *testing.T) {
		if _, err := f.check(t, rules.Request{ShiftID: shift, TakerID: f.ann.ID}); !errors.Is(err, rules.ErrOwnShift) {
			t.Errorf("Check = %v, want ErrOwnShift", err)
		}
	})
}

// AC-58: another organisation's shift and person read as missing to a
// check.
func TestAC58ACheckFindsNoOtherOrganisationsShiftOrPerson(t *testing.T) {
	pool := testdb.New(t)
	f, other := newTrading(t, pool), newTrading(t, pool)
	mine := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	theirs := other.add(t, other.ward.ID, other.ann, other.morning, november, 10, true)
	if _, err := f.check(t, rules.Request{ShiftID: theirs, TakerID: f.cat.ID}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Check of their shift = %v, want db.ErrNotFound", err)
	}
	if _, err := f.check(t, rules.Request{ShiftID: mine, TakerID: other.cat.ID}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Check for their person = %v, want db.ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/rules
```

Expected: the build fails: `undefined: rules.Request`, `undefined:
rules.Check`.

- [ ] **Step 3: Read the schedule and write the check**

Create `src/server/internal/roster/schedule.go`:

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

// Scheduled is a shift of a published roster as the rule engine reads it
// (AC-42): with its type's code and its minimum rank's level.
type Scheduled struct {
	Shift
	Code         string
	MinRankLevel int
}

// scheduled selects shiftColumns, the type's code and the minimum rank's
// level from the shifts of published rosters, as the table s, for the
// conditions that follow it.
const scheduled = `SELECT ` + shiftColumns + `, code, min_rank_level FROM (
	SELECT s.*, t.code, k.level AS min_rank_level
	FROM shifts s
	JOIN rosters r ON r.org_id = s.org_id AND r.id = s.roster_id AND r.status = 'published'
	JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
	JOIN ranks k ON k.org_id = s.org_id AND k.track_id = s.track_id AND k.id = s.min_rank_id) AS s `

func scanScheduled(row pgx.Row) (Scheduled, error) {
	var s Scheduled
	err := row.Scan(&s.ID, &s.RosterID, &s.UnitID, &s.Date, &s.TypeID, &s.TrackID, &s.MinRankID, &s.HolderID,
		&s.RosteredHolderID, &s.StartsAt, &s.EndsAt, &s.Traded, &s.Code, &s.MinRankLevel)
	return s, err
}

// GetScheduled returns shift id of a published roster. A shift of a Draft
// reads as missing, as a shift of another organisation does: an error
// wrapping db.ErrNotFound.
func GetScheduled(ctx context.Context, tx pgx.Tx, id string) (Scheduled, error) {
	if err := db.CheckID(id); err != nil {
		return Scheduled{}, fmt.Errorf("shift: %w", err)
	}
	s, err := scanScheduled(tx.QueryRow(ctx, scheduled+"WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Scheduled{}, fmt.Errorf("shift %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Scheduled{}, fmt.Errorf("get scheduled shift: %w", err)
	}
	return s, nil
}

// ScheduleOf returns the shifts of published rosters, of every unit, that
// person personID holds and that share a moment with [from, to), by start,
// then ID: the schedule the rules run on (AC-42).
func ScheduleOf(ctx context.Context, tx pgx.Tx, personID string, from, to time.Time) ([]Scheduled, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, fmt.Errorf("schedule: person: %w", err)
	}
	rows, err := tx.Query(ctx, scheduled+`WHERE holder_id = $1 AND starts_at < $3 AND ends_at > $2
		ORDER BY starts_at, id`, personID, from, to)
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Scheduled, error) { return scanScheduled(row) })
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	return out, nil
}
```

Create `src/server/internal/rules/check.go`:

```go
package rules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/eligibility"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// Lookaround is how far either side of a shift Check reads a schedule: more
// than the longest run of days Days allows, the 168-hour window, and the
// shift's whole month.
const Lookaround = 64 * 24 * time.Hour

// ErrOwnShift reports a taker who already holds the shift.
var ErrOwnShift = errors.New("the person already holds the shift")

// Request is one trade to check: TakerID taking shift ShiftID, of a
// published roster, from its holder, or a vacancy.
type Request struct {
	ShiftID, TakerID string
	// TakerTrades and HolderTrades are the trades each gave or took,
	// approved or pending, in the calendar month of the shift's date,
	// before this one (AC-45). Trading counts them; the rules only compare.
	TakerTrades, HolderTrades int
	// Now is when the check runs.
	Now time.Time
}

// Check runs the rules for req in the organisation tx is scoped to
// (AC-41, AC-42): it reads the unit tree, the time zone and the cutoff,
// the shift, the taker and the holder, each one's settings for the trade
// (ForParty) and the taker's schedule of published shifts in every unit,
// and evaluates them. A shift of a Draft, and a shift or person of another
// organisation, return an error wrapping db.ErrNotFound; a taker who holds
// the shift, ErrOwnShift.
func Check(ctx context.Context, tx pgx.Tx, req Request) (Report, error) {
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return Report{}, err
	}
	settings, err := org.GetSettings(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	s, err := roster.GetScheduled(ctx, tx, req.ShiftID)
	if err != nil {
		return Report{}, err
	}
	if strings.EqualFold(s.HolderID, req.TakerID) {
		return Report{}, ErrOwnShift
	}
	shift := Shift{ID: s.ID, UnitID: s.UnitID, TrackID: s.TrackID, MinRankLevel: s.MinRankLevel, Code: s.Code,
		Date: s.Date, Start: s.StartsAt, End: s.EndsAt}

	taker, err := party(ctx, tx, tree, req.TakerID, s.UnitID, req.TakerTrades)
	if err != nil {
		return Report{}, fmt.Errorf("taker: %w", err)
	}
	busy, err := roster.ScheduleOf(ctx, tx, req.TakerID, s.StartsAt.Add(-Lookaround), s.EndsAt.Add(Lookaround))
	if err != nil {
		return Report{}, err
	}
	for _, b := range busy {
		taker.Schedule = append(taker.Schedule, Shift{ID: b.ID, UnitID: b.UnitID, TrackID: b.TrackID,
			MinRankLevel: b.MinRankLevel, Code: b.Code, Date: b.Date, Start: b.StartsAt, End: b.EndsAt})
	}
	in := Input{Tree: tree, Shift: shift, Taker: taker, Now: req.Now, CutoffHours: settings.TradeCutoffHours, Zone: loc}
	if s.HolderID != "" {
		holder, err := party(ctx, tx, tree, s.HolderID, s.UnitID, req.HolderTrades)
		if err != nil {
			return Report{}, fmt.Errorf("holder: %w", err)
		}
		in.Holder = &holder
	}
	return Evaluate(in)
}

// party reads person personID, a party to a trade of a shift of unit
// shiftUnitID, with their settings for it and trades before it.
func party(ctx context.Context, tx pgx.Tx, tree *org.Tree, personID, shiftUnitID string, trades int) (Party, error) {
	p, err := people.Get(ctx, tx, personID)
	if err != nil {
		return Party{}, err
	}
	profile, err := TrackProfile(ctx, tx, p.TrackID)
	if err != nil {
		return Party{}, err
	}
	rows, err := Rows(ctx, tx, p.TrackID)
	if err != nil {
		return Party{}, err
	}
	settings, err := ForParty(tree, profile, rows, shiftUnitID, p.HomeUnitID)
	if err != nil {
		return Party{}, err
	}
	return Party{Person: eligibility.Person{TrackID: p.TrackID, RankLevel: p.RankLevel, UnitIDs: p.UnitIDs()},
		Trades: trades, Settings: settings}, nil
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/roster ./internal/rules
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

```sh
git add src/server/internal/roster/schedule.go \
  src/server/internal/rules/check.go \
  src/server/internal/rules/check_test.go
git commit -m "<ticket> feat: check a trade against the published schedule"
```

---

### Task 6: Edit rules over the API (AC-43, AC-44; AC-06, AC-50, AC-58)

Four routes, all `permitted` with `org.manage`:

| Route | Does | Authorised at |
|---|---|---|
| `GET /api/v1/rules?trackId=&unitId=` | A track's eight rules at a unit (the root without `unitId`): each value, its source, its lock, its bounds and the unit's own row | the unit |
| `PUT /api/v1/rules/{trackId}/defaults` | Starts the track from Nursing's or Medicine's defaults | the root (D12) |
| `PUT /api/v1/rules/{trackId}/{unitId}/{rule}` | Sets the rule at the unit, locked or not | the unit |
| `DELETE /api/v1/rules/{trackId}/{unitId}/{rule}` | Removes the unit's own row | the unit |

- Each change answers with the rules at the unit after it, as `GET` does,
  so the screen needs no second request.
- `PUT` and `DELETE` of a rule take the tree lock first (`lockTree`), so
  a unit cannot move while a lock above it is checked.
- **Errors:** an unknown rule or track is 404; a bad severity, limit,
  quota or profile is 422 (`rule_severity_invalid`, `rule_limit_invalid`,
  `rule_quota_invalid` with its bounds, `rule_defaults_invalid`); a lock
  above is 409 (`rule_locked`).
- **Audit (D13):** `rule.set` and `rule.cleared` record the flat values
  before and after (a quota line as `ช+บ<=2`); `rule.defaults_changed`
  records the profiles. A change that changes nothing is not recorded.

**Files:**
- Create: `src/server/internal/httpapi/rules.go`
- Modify: `src/server/internal/httpapi/routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go`; `src/web/src/i18n/en.json`, `th.json`; `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/httpapi/rules_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/rules_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// rulesPath is the path of rule of the fixture's track at unit.
func (f orgFixture) rulesPath(unit, rule string) string {
	return "/api/v1/rules/" + f.track.ID + "/" + unit + "/" + rule
}

// ruleOf returns the body's entry for rule.
func ruleOf(t *testing.T, b ruleSettingsBody, rule string) ruleBody {
	t.Helper()
	for _, r := range b.Rules {
		if string(r.Rule) == rule {
			return r
		}
	}
	t.Fatalf("rules = %+v, want %s", b.Rules, rule)
	return ruleBody{}
}

// AC-44: a new organisation's rules step shows AC-44's defaults for each
// track, which an Org Admin can switch to Medicine's.
func TestAC44TheRulesShowTheDefaults(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID, nil, http.StatusOK))
	if b.UnitID != s.org.RootUnitID || b.Defaults != "nursing" || len(b.Rules) != 8 {
		t.Fatalf("rules = %+v, want the root's 8 rules from Nursing's defaults", b)
	}
	rest := ruleOf(t, b, "rest")
	if rest.Severity != "block" || rest.Limit == nil || *rest.Limit != 660 || rest.From != "" || rest.Own != nil ||
		rest.Min == nil || *rest.Min != 1 || *rest.Max != 2880 {
		t.Errorf("rest = %+v, want the default 660 minutes at Block, 1 to 2880", rest)
	}
	if q := ruleOf(t, b, "type_quota"); len(q.Quotas) != 1 || q.Quotas[0].Max != 2 || q.Limit != nil || q.Min != nil {
		t.Errorf("type quota = %+v, want ช+บ ≤ 2 and no limit", q)
	}
	if on := ruleOf(t, b, "on_top"); on.On == nil || !*on.On || on.Severity != "" {
		t.Errorf("on top = %+v, want a toggle that is on", on)
	}
	after := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults",
		map[string]string{"defaults": "medicine"}, http.StatusOK))
	if r := ruleOf(t, after, "rest"); after.Defaults != "medicine" || *r.Limit != 480 {
		t.Errorf("after = %+v, rest %+v; want Medicine's 480 minutes", after, r)
	}
	s.admin.mustDo(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "medicine"}, http.StatusOK)
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "private"}),
		http.StatusUnprocessableEntity, "rule_defaults_invalid")
	t.Run("AC-50/changing the defaults is audited once", func(t *testing.T) {
		evs := s.events(t, "rule.defaults_changed")
		if len(evs) != 1 || evs[0].Before["defaults"] != "nursing" || evs[0].After["defaults"] != "medicine" ||
			evs[0].TargetID != s.track.ID || evs[0].TargetLabel != "Nursing" {
			t.Errorf("rule.defaults_changed = %+v", evs)
		}
	})
}

// AC-43: an Org Admin sets a rule at a unit for its subtree, locks it, and
// clears it again; a unit below a lock cannot set it.
func TestAC43AnOrgAdminSetsLocksAndClearsRules(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	at := func(unit string) ruleSettingsBody {
		return decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodGet,
			"/api/v1/rules?trackId="+s.track.ID+"&unitId="+unit, nil, http.StatusOK))
	}
	s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "rest"), map[string]any{"severity": "warn", "limit": 720, "locked": true},
		http.StatusOK)
	t.Run("AC-43/the ward inherits its department's locked rule", func(t *testing.T) {
		r := ruleOf(t, at(s.ward.ID), "rest")
		if r.From != s.surgery.ID || !r.Locked || *r.Limit != 720 || r.Severity != "warn" || r.Own != nil {
			t.Errorf("rest = %+v, want Surgery's locked 720 at Warn", r)
		}
	})
	t.Run("AC-43/the ward cannot set a rule locked above it", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, s.rulesPath(s.ward.ID, "rest"), map[string]any{"severity": "block", "limit": 600}),
			http.StatusConflict, "rule_locked")
	})
	t.Run("AC-43/the ward sets and clears a rule of its own", func(t *testing.T) {
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "type_quota"),
			map[string]any{"severity": "warn", "quotas": []map[string]any{{"codes": []string{"ด"}, "max": 6}}}, http.StatusOK))
		q := ruleOf(t, b, "type_quota")
		if q.From != s.ward.ID || q.Own == nil || len(q.Quotas) != 1 || q.Quotas[0].Codes[0] != "ด" || q.Severity != "warn" {
			t.Errorf("type quota = %+v, want the ward's own ด ≤ 6", q)
		}
		if up := ruleOf(t, at(s.surgery.ID), "type_quota"); up.From != "" {
			t.Errorf("Surgery's type quota = %+v, want the default: a ward's row stays in the ward", up)
		}
		b = decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodDelete, s.rulesPath(s.ward.ID, "type_quota"), nil, http.StatusOK))
		if q := ruleOf(t, b, "type_quota"); q.From != "" || q.Own != nil || q.Quotas[0].Max != 2 {
			t.Errorf("type quota = %+v, want the default again", q)
		}
		s.admin.mustDo(http.MethodDelete, s.rulesPath(s.ward.ID, "type_quota"), nil, http.StatusOK)
	})
	t.Run("AC-43/a toggle is set as on or off", func(t *testing.T) {
		b := decodeBody[ruleSettingsBody](t, s.admin.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "reason"),
			map[string]any{"on": true}, http.StatusOK))
		if r := ruleOf(t, b, "reason"); r.On == nil || !*r.On || r.From != s.ward.ID {
			t.Errorf("reason = %+v, want the ward's on", r)
		}
	})
	for _, c := range []struct {
		name, rule string
		body       map[string]any
		status     int
		code       string
	}{
		{"AC-43/an unknown severity", "duty", map[string]any{"severity": "maybe", "limit": 600}, http.StatusUnprocessableEntity,
			"rule_severity_invalid"},
		{"AC-43/a limit out of the rule's range", "days", map[string]any{"severity": "block", "limit": 32}, http.StatusUnprocessableEntity,
			"rule_limit_invalid"},
		{"AC-43/a quota without entries", "type_quota", map[string]any{"severity": "block"}, http.StatusUnprocessableEntity,
			"rule_quota_invalid"},
		{"AC-43/the cutoff is set in Settings", "cutoff", map[string]any{"severity": "block", "limit": 60}, http.StatusNotFound,
			"not_found"},
		{"AC-43/a field the rules do not have", "duty", map[string]any{"severity": "block", "limit": 600, "max": 3},
			http.StatusBadRequest, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, s.admin.do(http.MethodPut, s.rulesPath(s.ward.ID, c.rule), c.body), c.status, c.code)
		})
	}
	t.Run("AC-50/setting and clearing rules is audited, a change that changes nothing is not", func(t *testing.T) {
		s.admin.mustDo(http.MethodPut, s.rulesPath(s.surgery.ID, "rest"), map[string]any{"severity": "warn", "limit": 720, "locked": true},
			http.StatusOK)
		set, cleared := s.events(t, "rule.set"), s.events(t, "rule.cleared")
		if len(set) != 3 || set[0].After["rule"] != "rest" || set[0].After["limit"] != "720" || set[0].After["locked"] != "true" ||
			set[0].Before != nil || set[0].ScopeUnitID != s.surgery.ID || set[1].After["quotas"] != "ด<=6" || set[2].After["on"] != "true" {
			t.Errorf("rule.set = %+v", set)
		}
		if len(cleared) != 1 || cleared[0].Before["rule"] != "type_quota" || cleared[0].ScopeUnitID != s.ward.ID {
			t.Errorf("rule.cleared = %+v", cleared)
		}
	})
}

// AC-06: org.manage at a department covers its subtree's rules, not the
// root's, a track's defaults, or a lock set above it.
func TestAC06RulesAreManagedWhereTheyApply(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ed := s.addPerson(t, "E0001", "Editor", s.ward.ID)
	s.assign(t, ed.ID, s.surgery.ID, rbac.RoleRef{CustomID: customRoleID(t, s, "Unit editor", rbac.ManageOrg)})
	c := s.signedIn(t, ed)
	rest := map[string]any{"severity": "block", "limit": 600}
	c.mustDo(http.MethodPut, s.rulesPath(s.ward.ID, "rest"), rest, http.StatusOK)
	c.mustDo(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID+"&unitId="+s.surgery.ID, nil, http.StatusOK)
	expectError(t, c.do(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID, nil), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, s.rulesPath(s.org.RootUnitID, "rest"), rest), http.StatusForbidden, "forbidden")
	expectError(t, c.do(http.MethodPut, "/api/v1/rules/"+s.track.ID+"/defaults", map[string]string{"defaults": "medicine"}),
		http.StatusForbidden, "forbidden")
	s.admin.mustDo(http.MethodPut, s.rulesPath(s.org.RootUnitID, "duty"), map[string]any{"severity": "block", "limit": 720, "locked": true},
		http.StatusOK)
	expectError(t, c.do(http.MethodPut, s.rulesPath(s.surgery.ID, "duty"), rest), http.StatusConflict, "rule_locked")
	expectError(t, s.staff.do(http.MethodGet, "/api/v1/rules?trackId="+s.track.ID+"&unitId="+s.ward.ID, nil), http.StatusForbidden,
		"forbidden")
}

// AC-58: another organisation's track and unit read as missing.
func TestAC58AnotherOrganisationsRulesAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := setUpStaffed(t, newOrgFixture(t, pool, nil))
	rest := map[string]any{"severity": "block", "limit": 600}
	expectError(t, s.admin.do(http.MethodGet, "/api/v1/rules?trackId="+other.track.ID, nil), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+other.track.ID+"/"+s.ward.ID+"/rest", rest), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodPut, s.rulesPath(other.ward.ID, "rest"), rest), http.StatusNotFound, "not_found")
	expectError(t, s.admin.do(http.MethodDelete, "/api/v1/rules/"+other.track.ID+"/"+s.ward.ID+"/rest", nil), http.StatusNotFound,
		"not_found")
	expectError(t, s.admin.do(http.MethodPut, "/api/v1/rules/"+other.track.ID+"/defaults", map[string]string{"defaults": "medicine"}),
		http.StatusNotFound, "not_found")
}
```

Add the new routes to the 403 sweep:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index 82e52c3..9b4685b 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -453,6 +453,15 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
 			case "POST /rosters/{id}/publish":
 				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
+			case "GET /rules":
+				full += "?trackId=" + a.track.ID + "&unitId=" + a.ward.ID
+			case "PUT /rules/{trackId}/defaults":
+				full, body = strings.ReplaceAll(full, "{trackId}", a.track.ID), `{"defaults":"medicine"}`
+			case "PUT /rules/{trackId}/{unitId}/{rule}", "DELETE /rules/{trackId}/{unitId}/{rule}":
+				full = strings.NewReplacer("{trackId}", a.track.ID, "{unitId}", a.ward.ID, "{rule}", "rest").Replace(full)
+				if method == http.MethodPut {
+					body = `{"severity":"block","limit":600}`
+				}
 			default:
 				t.Fatalf("no existing target known for %s: add one to this test", k)
 			}
```

- [ ] **Step 2: Run them to see them fail**

```sh
go test ./internal/httpapi
```

Expected: the build fails: `undefined: ruleSettingsBody`, `undefined:
ruleBody`.

- [ ] **Step 3: Write the handlers, the routes and their errors**

Create `src/server/internal/httpapi/rules.go`:

```go
package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// quotaBody is one entry of the monthly quota per shift type.
type quotaBody struct {
	Codes []string `json:"codes"`
	Max   int      `json:"max"`
}

// ruleValueBody is a rule's value: a check's severity and its limit or,
// for type_quota, its entries; a toggle's on.
type ruleValueBody struct {
	Severity rules.Severity `json:"severity,omitempty"`
	Limit    *int           `json:"limit,omitempty"`
	Quotas   []quotaBody    `json:"quotas,omitempty"`
	On       *bool          `json:"on,omitempty"`
}

// ownRuleBody is the row a unit itself has for a rule.
type ownRuleBody struct {
	ruleValueBody
	Locked bool `json:"locked"`
}

// ruleBody is one settable rule at a unit (AC-43): the value that applies
// there, the unit it comes from (absent for the track's defaults), whether
// that unit locked it, the bounds of its limit, and the unit's own row,
// which a lock above keeps from counting.
type ruleBody struct {
	Rule rules.Rule `json:"rule"`
	ruleValueBody
	From   string       `json:"from,omitempty"`
	Locked bool         `json:"locked"`
	Min    *int         `json:"min,omitempty"`
	Max    *int         `json:"max,omitempty"`
	Own    *ownRuleBody `json:"own,omitempty"`
}

// ruleSettingsBody is a track's rules at one unit.
type ruleSettingsBody struct {
	TrackID  string        `json:"trackId"`
	UnitID   string        `json:"unitId"`
	Defaults rules.Profile `json:"defaults"`
	Rules    []ruleBody    `json:"rules"`
}

// ruleChangeBody sets a rule at a unit; which fields count depends on the
// rule, as ruleValueBody's do.
type ruleChangeBody struct {
	Severity rules.Severity `json:"severity"`
	Limit    int            `json:"limit"`
	Quotas   []quotaBody    `json:"quotas"`
	On       bool           `json:"on"`
	Locked   bool           `json:"locked"`
}

type ruleDefaultsBody struct {
	Defaults rules.Profile `json:"defaults"`
}

func (b ruleChangeBody) setting() rules.Setting {
	s := rules.Setting{Severity: b.Severity, Limit: b.Limit, On: b.On}
	for _, q := range b.Quotas {
		s.Quotas = append(s.Quotas, rules.Quota{Codes: q.Codes, Max: q.Max})
	}
	return s
}

// valueOf returns rule's setting s as the API shows it.
func valueOf(rule rules.Rule, s rules.Setting) ruleValueBody {
	switch {
	case rule.Toggle():
		on := s.On
		return ruleValueBody{On: &on}
	case rule == rules.TypeQuota:
		v := ruleValueBody{Severity: s.Severity, Quotas: []quotaBody{}}
		for _, q := range s.Quotas {
			v.Quotas = append(v.Quotas, quotaBody{Codes: q.Codes, Max: q.Max})
		}
		return v
	}
	limit := s.Limit
	return ruleValueBody{Severity: s.Severity, Limit: &limit}
}

// ruleTrack returns the organisation's track id, or an error wrapping
// db.ErrNotFound.
func (c *call) ruleTrack(id string) (track.Track, error) {
	tracks, err := track.List(c.ctx, c.tx)
	if err != nil {
		return track.Track{}, err
	}
	for _, t := range tracks {
		if strings.EqualFold(t.ID, id) {
			return t, nil
		}
	}
	return track.Track{}, fmt.Errorf("track %q: %w", id, db.ErrNotFound)
}

// ruleSettings returns track t's rules at unit unitID.
func (c *call) ruleSettings(t track.Track, unitID string) (ruleSettingsBody, error) {
	tree, err := c.loadTree()
	if err != nil {
		return ruleSettingsBody{}, err
	}
	profile, err := rules.TrackProfile(c.ctx, c.tx, t.ID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	rows, err := rules.Rows(c.ctx, c.tx, t.ID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	resolved, err := rules.Resolve(tree, profile, rows, unitID)
	if err != nil {
		return ruleSettingsBody{}, err
	}
	b := ruleSettingsBody{TrackID: t.ID, UnitID: unitID, Defaults: profile, Rules: make([]ruleBody, 0, len(rules.Settable))}
	for _, rule := range rules.Settable {
		res := resolved[rule]
		rb := ruleBody{Rule: rule, ruleValueBody: valueOf(rule, res.Setting), From: res.From, Locked: res.Locked}
		if r, ok := rules.Limits[rule]; ok {
			rb.Min, rb.Max = &r.Min, &r.Max
		}
		for _, row := range rows {
			if row.UnitID == unitID && row.Rule == rule {
				rb.Own = &ownRuleBody{ruleValueBody: valueOf(rule, row.Setting), Locked: row.Locked}
			}
		}
		b.Rules = append(b.Rules, rb)
	}
	return b, nil
}

// getRules answers a track's rules at a unit, the root without unitId
// (AC-43, AC-44). It needs org.manage there.
func getRules(c *call) (int, any, error) {
	q := c.r.URL.Query()
	unitID := strings.ToLower(q.Get("unitId"))
	if unitID == "" {
		root, err := c.root()
		if err != nil {
			return 0, nil, err
		}
		unitID = root
	}
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(q.Get("trackId"))
	if err != nil {
		return 0, nil, err
	}
	b, err := c.ruleSettings(t, unitID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// setRule sets a rule of a track at a unit, for its subtree, locked or not
// (AC-43). It needs org.manage at the unit, so only someone who holds it
// there or above can change or lift a lock. A unit below a lock is
// refused; a change that changes nothing records no event.
func setRule(c *call) (int, any, error) {
	in := c.body.(*ruleChangeBody)
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	unitID := strings.ToLower(c.r.PathValue("unitId"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	rule := rules.Rule(c.r.PathValue("rule"))
	set, err := rules.Validate(rule, in.setting())
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	after := rules.Row{UnitID: unitID, Rule: rule, Setting: set, Locked: in.Locked}
	before, err := rules.Set(c.ctx, c.tx, tree, t.ID, after)
	if err != nil {
		return 0, nil, err
	}
	if before == nil || !before.Setting.Equal(after.Setting) || before.Locked != after.Locked {
		ev := audit.Event{Action: "rule.set", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
			ScopeUnitID: unitID, After: ruleValues(after)}
		if before != nil {
			ev.Before = ruleValues(*before)
		}
		if err := c.record(ev); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, unitID)
}

// clearRule removes a unit's own row for a rule, so the unit inherits it
// again (AC-43). It needs org.manage at the unit; with no row it records
// nothing.
func clearRule(c *call) (int, any, error) {
	if err := c.lockTree(); err != nil {
		return 0, nil, err
	}
	unitID := strings.ToLower(c.r.PathValue("unitId"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	before, err := rules.Clear(c.ctx, c.tx, t.ID, unitID, rules.Rule(c.r.PathValue("rule")))
	if err != nil {
		return 0, nil, err
	}
	if before != nil {
		if err := c.record(audit.Event{Action: "rule.cleared", TargetType: "track", TargetID: t.ID, TargetLabel: t.Name,
			ScopeUnitID: unitID, Before: ruleValues(*before)}); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, unitID)
}

// setRuleDefaults sets which defaults of AC-44 a track starts from. A
// track applies across the organisation, so it needs org.manage at the
// root.
func setRuleDefaults(c *call) (int, any, error) {
	in := c.body.(*ruleDefaultsBody)
	root, err := c.authorizeRoot()
	if err != nil {
		return 0, nil, err
	}
	t, err := c.ruleTrack(c.r.PathValue("trackId"))
	if err != nil {
		return 0, nil, err
	}
	before, err := rules.SetTrackProfile(c.ctx, c.tx, t.ID, in.Defaults)
	if err != nil {
		return 0, nil, err
	}
	if before != in.Defaults {
		if err := c.record(audit.Event{Action: "rule.defaults_changed", TargetType: "track", TargetID: t.ID,
			TargetLabel: t.Name, ScopeUnitID: root, Before: map[string]string{"defaults": string(before)},
			After: map[string]string{"defaults": string(in.Defaults)}}); err != nil {
			return 0, nil, err
		}
	}
	return c.rulesAnswer(t, root)
}

// rulesAnswer answers 200 with track t's rules at unit unitID.
func (c *call) rulesAnswer(t track.Track, unitID string) (int, any, error) {
	b, err := c.ruleSettings(t, unitID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, b, nil
}

// ruleValues are a rule's row as an audit event's flat values.
func ruleValues(r rules.Row) map[string]string {
	v := map[string]string{"rule": string(r.Rule), "unitId": r.UnitID, "locked": strconv.FormatBool(r.Locked)}
	switch {
	case r.Rule.Toggle():
		v["on"] = strconv.FormatBool(r.Setting.On)
	case r.Rule == rules.TypeQuota:
		v["severity"] = string(r.Setting.Severity)
		var qs []string
		for _, q := range r.Setting.Quotas {
			qs = append(qs, strings.Join(q.Codes, "+")+"<="+strconv.Itoa(q.Max))
		}
		v["quotas"] = strings.Join(qs, ",")
	default:
		v["severity"], v["limit"] = string(r.Setting.Severity), strconv.Itoa(r.Setting.Limit)
	}
	return v
}
```

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 358e204..a1bf85f 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -15,6 +15,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
+	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
 	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
@@ -114,6 +115,13 @@ var refusals = []refusal{
 	{org.ErrInvalidCutoff, &apiError{status: http.StatusUnprocessableEntity, code: "cutoff_invalid",
 		params: map[string]any{"max": org.MaxTradeCutoffHours}}},
 	{org.ErrInvalidLanguage, &apiError{status: http.StatusUnprocessableEntity, code: "language_invalid"}},
+	{rules.ErrUnknownRule, errNotFound},
+	{rules.ErrInvalidSeverity, &apiError{status: http.StatusUnprocessableEntity, code: "rule_severity_invalid"}},
+	{rules.ErrInvalidLimit, &apiError{status: http.StatusUnprocessableEntity, code: "rule_limit_invalid"}},
+	{rules.ErrInvalidQuota, &apiError{status: http.StatusUnprocessableEntity, code: "rule_quota_invalid",
+		params: map[string]any{"entries": rules.MaxQuotas, "codes": rules.MaxQuotaCodes, "days": rules.MaxQuotaDays}}},
+	{rules.ErrInvalidProfile, &apiError{status: http.StatusUnprocessableEntity, code: "rule_defaults_invalid"}},
+	{rules.ErrLockedAbove, &apiError{status: http.StatusConflict, code: "rule_locked"}},
 	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index bed78dd..6410fbd 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -40,6 +40,13 @@ var routes = []route{
 	{method: http.MethodDelete, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, handle: disconnectLine},
 	{method: http.MethodGet, path: "/api/v1/setup", access: permitted, perm: rbac.ManageOrg, handle: getSetup},
 	{method: http.MethodPut, path: "/api/v1/setup/steps/{step}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[stepChangeBody], handle: markSetupStep},
+	{method: http.MethodGet, path: "/api/v1/rules", access: permitted, perm: rbac.ManageOrg, handle: getRules},
+	{method: http.MethodPut, path: "/api/v1/rules/{trackId}/defaults", access: permitted, perm: rbac.ManageOrg,
+		body: bodyOf[ruleDefaultsBody], handle: setRuleDefaults},
+	{method: http.MethodPut, path: "/api/v1/rules/{trackId}/{unitId}/{rule}", access: permitted, perm: rbac.ManageOrg,
+		body: bodyOf[ruleChangeBody], handle: setRule},
+	{method: http.MethodDelete, path: "/api/v1/rules/{trackId}/{unitId}/{rule}", access: permitted, perm: rbac.ManageOrg,
+		handle: clearRule},
 	{method: http.MethodGet, path: "/api/v1/units", access: member, handle: listUnits},
 	{method: http.MethodPost, path: "/api/v1/units", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newUnitBody], handle: createUnit},
 	{method: http.MethodPatch, path: "/api/v1/units/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[unitChangeBody], handle: updateUnit},
```

- [ ] **Step 4: Write the contract and the error texts**

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 3c9bb4d..ab848db 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -476,6 +476,84 @@
         }
       }
     },
+    "/rules": {
+      "get": {
+        "operationId": "getRules",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "A track's rules at a unit, the root without unitId (AC-43, AC-44): for each settable rule the value that applies there, the unit it comes from (absent for the track's defaults) and whether that unit locked it, the bounds of its limit, and the unit's own row, if it has one. Needs org.manage at the unit; an unknown track or unit answers 404.",
+        "parameters": [
+          { "name": "trackId", "in": "query", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "unitId", "in": "query", "required": false, "schema": { "type": "string", "format": "uuid" } }
+        ],
+        "responses": {
+          "200": { "description": "The rules", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleSettings" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/rules/{trackId}/defaults": {
+      "put": {
+        "operationId": "setRuleDefaults",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Start a track from the Nursing or the Medicine defaults of AC-44; needs org.manage at the root. Answers the track's rules at the root.",
+        "parameters": [{ "name": "trackId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleDefaults" } } } },
+        "responses": {
+          "200": { "description": "The rules at the root", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleSettings" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/rules/{trackId}/{unitId}/{rule}": {
+      "put": {
+        "operationId": "setRule",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Set a rule of a track at a unit, for the unit and its subtree, locked or not (AC-43). A check takes severity and limit, or for type_quota severity and quotas; a toggle takes on. Needs org.manage at the unit. A unit below a lock answers 409 rule_locked; a value out of bounds 422 rule_severity_invalid, rule_limit_invalid or rule_quota_invalid; an unknown rule 404.",
+        "parameters": [
+          { "name": "trackId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "unitId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "rule", "in": "path", "required": true, "schema": { "$ref": "#/components/schemas/RuleName" } }
+        ],
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleChange" } } } },
+        "responses": {
+          "200": { "description": "The rules at the unit", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleSettings" } } } },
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
+        "operationId": "clearRule",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "org.manage",
+        "summary": "Remove a unit's own row for a rule, so the unit inherits it again (AC-43); needs org.manage at the unit.",
+        "parameters": [
+          { "name": "trackId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "unitId", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "rule", "in": "path", "required": true, "schema": { "$ref": "#/components/schemas/RuleName" } }
+        ],
+        "responses": {
+          "200": { "description": "The rules at the unit", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RuleSettings" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/units/{id}/rosters/{month}": {
       "get": {
         "operationId": "getRoster",
@@ -1031,6 +1109,77 @@
         "additionalProperties": false,
         "properties": { "done": { "type": "boolean" } }
       },
+      "RuleName": { "type": "string", "enum": ["rest", "duty", "week", "days", "type_quota", "trade_quota", "reason", "on_top"] },
+      "RuleSeverity": { "type": "string", "enum": ["block", "override", "warn", "off"] },
+      "RuleProfile": { "type": "string", "enum": ["nursing", "medicine"] },
+      "Quota": {
+        "type": "object",
+        "required": ["codes", "max"],
+        "additionalProperties": false,
+        "properties": {
+          "codes": { "type": "array", "items": { "type": "string" }, "minItems": 1, "maxItems": 4 },
+          "max": { "type": "integer", "minimum": 0, "maximum": 31 }
+        }
+      },
+      "RuleValue": {
+        "type": "object",
+        "description": "A check has severity and limit (minutes for rest, duty and week; days for days; trades for trade_quota), or for type_quota severity and quotas; a toggle has on.",
+        "properties": {
+          "severity": { "$ref": "#/components/schemas/RuleSeverity" },
+          "limit": { "type": "integer" },
+          "quotas": { "type": "array", "items": { "$ref": "#/components/schemas/Quota" } },
+          "on": { "type": "boolean" }
+        }
+      },
+      "Rule": {
+        "allOf": [
+          { "$ref": "#/components/schemas/RuleValue" },
+          {
+            "type": "object",
+            "required": ["rule", "locked"],
+            "properties": {
+              "rule": { "$ref": "#/components/schemas/RuleName" },
+              "from": { "type": "string", "format": "uuid" },
+              "locked": { "type": "boolean" },
+              "min": { "type": "integer" },
+              "max": { "type": "integer" },
+              "own": {
+                "allOf": [
+                  { "$ref": "#/components/schemas/RuleValue" },
+                  { "type": "object", "required": ["locked"], "properties": { "locked": { "type": "boolean" } } }
+                ]
+              }
+            }
+          }
+        ]
+      },
+      "RuleSettings": {
+        "type": "object",
+        "required": ["trackId", "unitId", "defaults", "rules"],
+        "properties": {
+          "trackId": { "type": "string", "format": "uuid" },
+          "unitId": { "type": "string", "format": "uuid" },
+          "defaults": { "$ref": "#/components/schemas/RuleProfile" },
+          "rules": { "type": "array", "items": { "$ref": "#/components/schemas/Rule" } }
+        }
+      },
+      "RuleChange": {
+        "type": "object",
+        "additionalProperties": false,
+        "properties": {
+          "severity": { "$ref": "#/components/schemas/RuleSeverity" },
+          "limit": { "type": "integer" },
+          "quotas": { "type": "array", "items": { "$ref": "#/components/schemas/Quota" } },
+          "on": { "type": "boolean" },
+          "locked": { "type": "boolean" }
+        }
+      },
+      "RuleDefaults": {
+        "type": "object",
+        "required": ["defaults"],
+        "additionalProperties": false,
+        "properties": { "defaults": { "$ref": "#/components/schemas/RuleProfile" } }
+      },
       "RosterStatus": { "type": "string", "enum": ["none", "draft", "published"] },
       "Roster": {
         "type": "object",
```

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 1e84202..b79fa49 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -236,6 +236,11 @@
     "assignee_inactive": "This person is switched off. Switch them back on before giving a role.",
     "cutoff_invalid": "The trade cutoff is 1 to {{max}} hours.",
     "language_invalid": "Pick Thai or English.",
+    "rule_severity_invalid": "Pick Block, Override, Warn or Off.",
+    "rule_limit_invalid": "This value is outside the rule's range.",
+    "rule_quota_invalid": "A quota has 1 to {{entries}} lines, each of 1 to {{codes}} different codes and at most {{days}} days.",
+    "rule_defaults_invalid": "Pick the Nursing or the Medicine defaults.",
+    "rule_locked": "A unit above has locked this rule, so it cannot be changed here.",
     "line_channel_invalid": "Check the channel ID (6 to 20 digits), the secret (32 characters, 0 to 9 and a to f) and the access token, as LINE shows them."
   },
   "admin": {
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index dbd65a9..dd0a039 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -235,6 +235,11 @@
     "assignee_inactive": "บุคลากรนี้ถูกปิดการใช้งาน โปรดเปิดใช้งานก่อนมอบบทบาท",
     "cutoff_invalid": "เวลาปิดการแลกเวรต้องอยู่ระหว่าง 1 ถึง {{max}} ชั่วโมง",
     "language_invalid": "โปรดเลือกภาษาไทยหรืออังกฤษ",
+    "rule_severity_invalid": "โปรดเลือก ห้าม ต้องได้รับการยกเว้น เตือน หรือปิด",
+    "rule_limit_invalid": "ค่านี้อยู่นอกช่วงที่กฎนี้รับได้",
+    "rule_quota_invalid": "โควตามีได้ 1 ถึง {{entries}} บรรทัด แต่ละบรรทัดมีรหัสเวรไม่ซ้ำกัน 1 ถึง {{codes}} รหัส และไม่เกิน {{days}} วัน",
+    "rule_defaults_invalid": "โปรดเลือกค่าเริ่มต้นของพยาบาลหรือแพทย์",
+    "rule_locked": "หน่วยงานระดับบนล็อกกฎนี้ไว้ จึงแก้ไขที่นี่ไม่ได้",
     "line_channel_invalid": "โปรดตรวจสอบรหัสช่อง (ตัวเลข 6 ถึง 20 หลัก) secret (32 ตัวอักษร 0 ถึง 9 และ a ถึง f) และ access token ตามที่ LINE แสดง"
   },
   "admin": {
```

Then run `pnpm gen:api` in `src/web` and keep the regenerated
`src/api/schema.ts`.

- [ ] **Step 5: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./internal/... && go test ./internal/httpapi
```

Then in `src/web`: `pnpm check:api && pnpm typecheck && pnpm test`.

Expected: `gofmt` prints nothing and every command exits 0. In
`internal/httpapi`, `TestRoutesMatchTheContract`,
`TestEveryErrorCodeHasATextInBothLanguages` and the 403 sweep pass with
the new routes.

- [ ] **Step 6: Commit**

```sh
git add src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/rules.go \
  src/server/internal/httpapi/rules_test.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: read and change rule settings over the API"
```

---

### Task 7: Show a track's rules in the browser (AC-07, AC-43, AC-44)

The rules step stops being VEIN-040's fixed table of AC-44's defaults
(D15). It shows a track's rules at a unit, from the server.

- **Choosing:** a track select, `UnitSelect` and a select of the defaults
  the track starts from, Nursing's or Medicine's. The track and the unit
  are in the query string (`useQueryParams`); without them, the first
  track and the root. The page renders inside Suspense.
- **The table:** the three always-on rows (eligibility, overlap, and the
  cutoff from `useSettings`, or "Set in Settings" for an admin below the
  root, who cannot read it) and the eight settable rules. Each shows its
  value, what breaking it does, and where it comes from: the track's
  defaults, the unit itself, a unit above, a lock above, or the unit's own
  value unused below a lock.
- **Values:** hours as "11 h" or "10 h 30 min"; days and trades with
  plurals; quota lines as "ช+บ at most 2"; toggles as On and Off.
- **No track yet:** a link to add one first.
- The read-only tests of VEIN-040 are removed: the "AC-07 the rules
  step" block of `SettingsScreen.test.tsx` and the "AC-07 the rules step
  (QA)" block of `Settings.qa.test.tsx`. The note test for an Org Admin
  below the root keeps only its Settings part.

**Files:**
- Create: `src/web/src/api/rules.ts`, `src/web/src/test/rules.ts`
- Modify: `src/web/src/screens/RulesScreen.tsx`, `src/web/app/(member)/admin/rules/page.tsx`, `src/web/src/i18n/en.json`, `th.json`, `src/web/src/screens/SettingsScreen.test.tsx`, `Settings.qa.test.tsx`
- Test: `src/web/src/screens/RulesScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/test/rules.ts`:

```ts
import type { RuleProfile, RuleSettings } from '../api/rules';
import { nursing } from './admin';

// defaultRules is the Nursing track's rules at unitId when nothing is set:
// the defaults of AC-44 for profile, with the bounds the API gives.
export function defaultRules(unitId: string, profile: RuleProfile = 'nursing'): RuleSettings {
  const medicine = profile === 'medicine';
  return {
    trackId: nursing.id,
    unitId,
    defaults: profile,
    rules: [
      {
        rule: 'rest',
        severity: 'block',
        limit: medicine ? 480 : 660,
        locked: false,
        min: 1,
        max: 2880,
      },
      {
        rule: 'duty',
        severity: 'block',
        limit: medicine ? 1440 : 720,
        locked: false,
        min: 1,
        max: 2880,
      },
      {
        rule: 'week',
        severity: 'override',
        limit: medicine ? 4800 : 3600,
        locked: false,
        min: 1,
        max: 10080,
      },
      { rule: 'days', severity: 'block', limit: 7, locked: false, min: 1, max: 31 },
      {
        rule: 'type_quota',
        severity: 'override',
        quotas: [{ codes: ['ช', 'บ'], max: 2 }],
        locked: false,
      },
      { rule: 'trade_quota', severity: 'override', limit: 4, locked: false, min: 0, max: 100 },
      { rule: 'reason', on: false, locked: false },
      { rule: 'on_top', on: true, locked: false },
    ],
  };
}
```

Create `src/web/src/screens/RulesScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { RuleSettings } from '../api/rules';
import { setLanguage } from '../i18n';
import { medicine, nursing, root, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { defaultRules } from '../test/rules';
import { serve } from '../test/session';
import { RulesScreen } from './RulesScreen';

const settings = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };

// row is the table row of the rule named name, once it shows.
async function row(name: string) {
  return (await screen.findByRole('rowheader', { name })).closest('tr');
}

// serveRules serves the setup data and answers each GET /rules with at,
// for the unit the request names; it returns what was asked.
function serveRules(at: (unitId: string) => RuleSettings, more = {}) {
  const asked: string[] = [];
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': (request) => {
      const q = new URL(request.url).searchParams;
      asked.push(`${q.get('trackId') ?? ''} ${q.get('unitId') ?? ''}`);
      return json(at(q.get('unitId') ?? ''));
    },
    ...more,
  });
  return { asked, seen };
}

describe('AC-44 the rules a new organisation starts with', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-44 shows every rule of the first track at the root, from the Nursing defaults', async () => {
    const { asked } = serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent(
      '11 hBlocksNursing defaults',
    );
    expect(await row('Maximum continuous duty')).toHaveTextContent('12 hBlocks');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent('60 hNeeds an override');
    expect(await row('Maximum consecutive working days')).toHaveTextContent('7 daysBlocks');
    expect(await row('Monthly quota per shift type')).toHaveTextContent(
      'ช+บ at most 2Needs an override',
    );
    expect(await row('Monthly trade quota')).toHaveTextContent('4 tradesNeeds an override');
    expect(await row('Reason required on release')).toHaveTextContent('OffOn or off');
    expect(await row('On-top field visible')).toHaveTextContent('OnOn or off');
    expect(await row('Eligibility')).toHaveTextContent('Always onBlocksAlways');
    expect(await row('No overlapping shifts')).toHaveTextContent('Always onBlocksAlways');
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent(
        '24 hBlocksSettings',
      );
    });
    expect(screen.getAllByRole('rowheader')).toHaveLength(11);
    expect(asked).toEqual([`${nursing.id} ${root.id}`]);
    expect(screen.getByLabelText('Defaults this track starts from')).toHaveValue('nursing');
  });

  it('AC-44 starts a track from the Medicine defaults', async () => {
    let profile: 'nursing' | 'medicine' = 'nursing';
    const { seen } = serveRules((unit) => defaultRules(unit, profile), {
      [`PUT /api/v1/rules/${nursing.id}/defaults`]: () => {
        profile = 'medicine';
        return json(defaultRules(root.id, 'medicine'));
      },
    });
    renderAt(<RulesScreen />, '/admin/rules');
    await userEvent.selectOptions(
      await screen.findByLabelText('Defaults this track starts from'),
      'medicine',
    );
    await waitFor(async () => {
      expect(await row('Minimum rest between shifts')).toHaveTextContent(
        '8 hBlocksMedicine defaults',
      );
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: `/api/v1/rules/${nursing.id}/defaults`,
      body: { defaults: 'medicine' },
    });
  });

  it('AC-44 shows the rules in Thai', async () => {
    setLanguage('th');
    serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('เวลาพักขั้นต่ำระหว่างเวร')).toHaveTextContent(
      '11 ชม.ห้ามค่าเริ่มต้นของพยาบาล',
    );
    expect(await row('โควตาต่อเดือนตามประเภทเวร')).toHaveTextContent(
      'ช+บ ไม่เกิน 2ต้องได้รับการยกเว้น',
    );
    expect(await row('ทำงานติดต่อกันได้ไม่เกิน (วัน)')).toHaveTextContent('7 วัน');
  });
});

describe("AC-43 where a unit's rules come from", () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it("AC-43 shows a ward's own, inherited and locked rules", async () => {
    const atWard = (): RuleSettings => {
      const b = defaultRules(ward.id);
      b.rules = b.rules.map((r) => {
        switch (r.rule) {
          case 'rest':
            return { ...r, limit: 630, severity: 'warn', from: medicine.id, locked: true };
          case 'duty':
            return {
              ...r,
              limit: 600,
              from: ward.id,
              own: { severity: 'block', limit: 600, locked: false },
            };
          case 'week':
            return { ...r, limit: 3000, from: root.id };
          case 'days':
            return {
              ...r,
              limit: 6,
              from: medicine.id,
              locked: true,
              own: { severity: 'block', limit: 5, locked: false },
            };
          case 'trade_quota':
            return {
              ...r,
              limit: 1,
              from: ward.id,
              locked: true,
              own: { severity: 'override', limit: 1, locked: true },
            };
          default:
            return r;
        }
      });
      return b;
    };
    const { asked } = serveRules((unit) => (unit === ward.id ? atWard() : defaultRules(unit)));
    renderAt(<RulesScreen />, '/admin/rules');
    await userEvent.selectOptions(await screen.findByLabelText('Unit'), ward.id);
    expect(location()).toBe(`/admin/rules?unit=${ward.id}`);
    await waitFor(async () => {
      expect(await row('Minimum rest between shifts')).toHaveTextContent(
        '10 h 30 minWarnsLocked at Medicine',
      );
    });
    expect(await row('Maximum continuous duty')).toHaveTextContent('10 hBlocksSet here');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent(
      '50 hNeeds an overrideFrom Wattana',
    );
    expect(await row('Maximum consecutive working days')).toHaveTextContent(
      "6 daysBlocksLocked at Medicine (this unit's own value is not used)",
    );
    expect(await row('Monthly trade quota')).toHaveTextContent(
      '1 tradeNeeds an overrideSet here, locked for the units below',
    );
    expect(asked).toContain(`${nursing.id} ${ward.id}`);
  });
});

describe('AC-07 the rules step', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-07 points to Settings for the cutoff when the settings cannot be read', async () => {
    serveRules((unit) => defaultRules(unit), {
      'GET /api/v1/settings': () => apiError(403, 'forbidden'),
    });
    renderAt(<RulesScreen />, '/admin/rules');
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent(
        'Set in SettingsBlocks',
      );
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Set the trade cutoff in Settings' })).toHaveAttribute(
      'href',
      '/admin/settings',
    );
  });

  it('AC-07 asks for a track first when there is none', async () => {
    serveRules((unit) => defaultRules(unit), { 'GET /api/v1/tracks': () => json([]) });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await screen.findByText('There are no tracks yet.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add a track first' })).toHaveAttribute(
      'href',
      '/admin/tracks',
    );
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('AC-07 shows a refusal to read a unit the admin does not manage', async () => {
    serveRules((unit) => defaultRules(unit), {
      'GET /api/v1/rules': () => apiError(403, 'forbidden'),
    });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});
```

Remove VEIN-040's read-only tests:

```diff
diff --git a/src/web/src/screens/Settings.qa.test.tsx b/src/web/src/screens/Settings.qa.test.tsx
index fc852f5..56f0334 100644
--- a/src/web/src/screens/Settings.qa.test.tsx
+++ b/src/web/src/screens/Settings.qa.test.tsx
@@ -12,17 +12,16 @@ import { apiError, json, type Reply } from '../test/fetch';
 import { goTo, location } from '../test/navigation';
 import { renderAt } from '../test/render';
 import { serve, session } from '../test/session';
-import { RulesScreen } from './RulesScreen';
 import { SettingsScreen } from './SettingsScreen';
 
-// QA acceptance tests for AC-07 and AC-08 as VEIN-040 scopes them: the rules
-// step shows a new organisation's rules read-only; settings set the trade
-// cutoff (1 to 720 hours, 24 by default) and the default language (Thai by
-// default), and connect, change and disconnect LINE, never showing the secret
-// or token back. A fake API keeps the settings, the channel and the staff's
-// LINE links and applies the real API's rules: bounds, the root-only
-// org.manage check, and links cleared when the login channel ID changes
-// (product default 6).
+// QA acceptance tests for AC-08 as VEIN-040 scopes them; its read-only
+// rules step gave way to Plan 7's rule settings (RulesScreen.test.tsx).
+// Settings set the trade cutoff (1 to 720 hours, 24 by default) and the
+// default language (Thai by default), and connect, change and disconnect
+// LINE, never showing the secret or token back. A fake API keeps the
+// settings, the channel and the staff's LINE links and applies the real
+// API's rules: bounds, the root-only org.manage check, and links cleared
+// when the login channel ID changes (product default 6).
 
 const ROOT = '7a1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01';
 const CHILD = '7a1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e02';
@@ -163,66 +162,6 @@ function leaks(...secrets: string[]): string[] {
   return found;
 }
 
-describe('AC-07 the rules step (QA)', () => {
-  it('AC-07/rules in Thai: the eleven defaults, nothing on the page can edit them', async () => {
-    serve(rootAdmin().replies);
-    renderAt(<RulesScreen />, '/admin/rules');
-    const table = await screen.findByRole('table');
-    await waitFor(() => {
-      expect(within(table).getAllByRole('row')).toHaveLength(12);
-    });
-    // The cutoff comes from the settings once they arrive.
-    await waitFor(() => {
-      expect(table).toHaveTextContent(/24/);
-    });
-    const main = screen.getByRole('main');
-    expect(main.querySelectorAll('input, select, textarea, [contenteditable=true]')).toHaveLength(
-      0,
-    );
-    expect(within(main).queryByRole('button')).not.toBeInTheDocument();
-    expect(screen.getByRole('link', { name: 'ตั้งเวลาปิดการแลกเวรที่การตั้งค่า' })).toHaveAttribute(
-      'href',
-      '/admin/settings',
-    );
-  });
-
-  it('AC-07/rules show each AC-44 default for Nursing and Medicine, and its severity', async () => {
-    setLanguage('en');
-    serve(rootAdmin().replies);
-    renderAt(<RulesScreen />, '/admin/rules');
-    const row = async (name: string) =>
-      (await screen.findByText(name)).closest('tr') as HTMLTableRowElement;
-    await waitFor(async () => {
-      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent('24 h24 hBlocks');
-    });
-    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h8 hBlocks');
-    expect(await row('Maximum hours in any 7 days')).toHaveTextContent('60 h80 hNeeds an override');
-    const text = screen.getByRole('table').textContent;
-    // continuous duty 12/24 block, 7 consecutive days block, trade quota 4 override
-    expect(text).toMatch(/12 h24 hBlocks/);
-    expect(text).toMatch(/77Blocks/);
-    expect(text).toMatch(/44Needs an override/);
-  });
-
-  it('AC-07/the rules show the cutoff the admin saved in settings, not a fixed 24', async () => {
-    setLanguage('en');
-    const api = rootAdmin();
-    serve(api.replies);
-    renderAt(<SettingsScreen />, '/admin/settings');
-    await setCutoff('48');
-    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
-    await waitFor(() => {
-      expect(screen.getByRole('status')).toHaveTextContent('Saved.');
-    });
-    cleanup();
-    renderAt(<RulesScreen />, '/admin/rules');
-    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
-    await waitFor(() => {
-      expect(cutoff).toHaveTextContent('48 h48 hBlocks');
-    });
-  });
-});
-
 describe('AC-08 settings: cutoff and language (QA)', () => {
   it('AC-08/a new organisation shows 24 hours and Thai, in Thai', async () => {
     serve(rootAdmin().replies);
@@ -500,19 +439,13 @@ describe('AC-08 settings: who may change them (QA)', () => {
     expect(seen.filter((r) => r.method !== 'GET')).toEqual([]);
   });
 
-  it('AC-08/org.manage below the root: the note in English, and the rules point to Settings', async () => {
+  it('AC-08/org.manage below the root: the note in English', async () => {
     setLanguage('en');
     serve(fakeApi([CHILD]).replies);
     renderAt(gated(<SettingsScreen />), '/admin/settings');
     expect(
       await screen.findByText('Only an Org Admin of the whole organisation can change settings.'),
     ).toBeInTheDocument();
-    cleanup();
-    renderAt(gated(<RulesScreen />), '/admin/rules');
-    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
-    await waitFor(() => {
-      expect(cutoff).toHaveTextContent('Set in SettingsSet in SettingsBlocks');
-    });
   });
 
   it('AC-08/a visitor without a session is sent to sign in, and back to settings', async () => {
diff --git a/src/web/src/screens/SettingsScreen.test.tsx b/src/web/src/screens/SettingsScreen.test.tsx
index 89c3f1e..decce91 100644
--- a/src/web/src/screens/SettingsScreen.test.tsx
+++ b/src/web/src/screens/SettingsScreen.test.tsx
@@ -1,5 +1,5 @@
 import { QueryClientProvider } from '@tanstack/react-query';
-import { render, screen, waitFor, within } from '@testing-library/react';
+import { render, screen, waitFor } from '@testing-library/react';
 import userEvent from '@testing-library/user-event';
 import { newQueryClient } from '../api/queries';
 import { Frame } from '../components/Frame';
@@ -10,7 +10,6 @@ import th from '../i18n/th.json';
 import { apiError, json } from '../test/fetch';
 import { renderAt } from '../test/render';
 import { serve } from '../test/session';
-import { RulesScreen } from './RulesScreen';
 import { SettingsScreen } from './SettingsScreen';
 
 const defaults = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };
@@ -318,45 +317,3 @@ describe('AC-08 settings', () => {
     }
   });
 });
-
-describe('AC-07 the rules step', () => {
-  beforeEach(() => {
-    setLanguage('en');
-  });
-
-  it("AC-07 shows a new organisation's rules read-only, with the cutoff from the settings", async () => {
-    serve({ 'GET /api/v1/settings': () => json({ ...defaults, tradeCutoffHours: 36 }) });
-    renderAt(<RulesScreen />, '/admin/rules');
-    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
-    await waitFor(() => {
-      expect(cutoff).toHaveTextContent('36 h36 hBlocks');
-    });
-    expect(screen.getByText('Minimum rest between shifts').closest('tr')).toHaveTextContent(
-      '11 h8 hBlocks',
-    );
-    expect(screen.getByText('Maximum hours in any 7 days').closest('tr')).toHaveTextContent(
-      '60 h80 hNeeds an override',
-    );
-    expect(screen.getAllByRole('row')).toHaveLength(12);
-    expect(screen.getAllByRole('columnheader')).toHaveLength(4);
-    expect(screen.getAllByRole('rowheader')).toHaveLength(11);
-    expect(screen.getByRole('rowheader', { name: 'Monthly trade quota' })).toBeInTheDocument();
-    const table = screen.getByRole('table');
-    expect(within(table).queryByRole('textbox')).not.toBeInTheDocument();
-    expect(within(table).queryByRole('button')).not.toBeInTheDocument();
-    expect(screen.getByRole('link', { name: 'Set the trade cutoff in Settings' })).toHaveAttribute(
-      'href',
-      '/admin/settings',
-    );
-  });
-
-  it('AC-07 points to Settings for the cutoff when the settings cannot be read', async () => {
-    serve({ 'GET /api/v1/settings': () => apiError(403, 'forbidden') });
-    renderAt(<RulesScreen />, '/admin/rules');
-    const cutoff = (await screen.findByText('Trade cutoff before the shift starts')).closest('tr');
-    await waitFor(() => {
-      expect(cutoff).toHaveTextContent('Set in SettingsSet in SettingsBlocks');
-    });
-    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
-  });
-});
```

- [ ] **Step 2: Run them to see them fail**

```sh
pnpm vitest run src/screens/RulesScreen.test.tsx
```

Expected: 6 of the 7 tests fail against VEIN-040's fixed table: no
"Defaults this track starts from" select, no "Unit" select, no "There are
no tracks yet." and no alert. "AC-07 points to Settings for the cutoff"
already passes.

- [ ] **Step 3: Write the queries and the screen**

Create `src/web/src/api/rules.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type RuleSettings = components['schemas']['RuleSettings'];
export type Rule = components['schemas']['Rule'];
export type RuleName = components['schemas']['RuleName'];
export type RuleSeverity = components['schemas']['RuleSeverity'];
export type RuleProfile = components['schemas']['RuleProfile'];

// ruleKeys are the query keys of the rule settings (Plan 7): every view of
// a track's rules at a unit starts with all, so a change reloads them all.
export const ruleKeys = {
  all: ['rules'] as const,
  at: (trackId: string, unitId: string) => ['rules', trackId, unitId] as const,
};

// useRules is a track's rules at a unit (AC-43, AC-44); it waits for both.
export function useRules(trackId: string, unitId: string) {
  return useQuery({
    queryKey: ruleKeys.at(trackId, unitId),
    queryFn: async () =>
      unwrap(await api.GET('/rules', { params: { query: { trackId, unitId } } })),
    enabled: trackId !== '' && unitId !== '',
  });
}

// useSetRuleDefaults starts a track from the Nursing or the Medicine
// defaults (AC-44).
export function useSetRuleDefaults() {
  return useChange(
    ruleKeys.all,
    async ({ trackId, defaults }: { trackId: string; defaults: RuleProfile }) =>
      unwrap(
        await api.PUT('/rules/{trackId}/defaults', {
          params: { path: { trackId } },
          body: { defaults },
        }),
      ),
  );
}
```

```diff
diff --git a/src/web/app/(member)/admin/rules/page.tsx b/src/web/app/(member)/admin/rules/page.tsx
index ffc53a3..182195a 100644
--- a/src/web/app/(member)/admin/rules/page.tsx
+++ b/src/web/app/(member)/admin/rules/page.tsx
@@ -1,5 +1,14 @@
+import { Suspense } from 'react';
+import { Loading } from '../../../../src/components/Loading';
 import { RulesScreen } from '../../../../src/screens/RulesScreen';
 
+// The rules keep their track and unit in the query string, which a static
+// export knows only in the browser, so they render inside a Suspense
+// boundary.
 export default function RulesPage() {
-  return <RulesScreen />;
+  return (
+    <Suspense fallback={<Loading />}>
+      <RulesScreen />
+    </Suspense>
+  );
 }
diff --git a/src/web/src/screens/RulesScreen.tsx b/src/web/src/screens/RulesScreen.tsx
index e8adffd..562085c 100644
--- a/src/web/src/screens/RulesScreen.tsx
+++ b/src/web/src/screens/RulesScreen.tsx
@@ -1,105 +1,208 @@
 'use client';
 
+import type { TFunction } from 'i18next';
 import Link from 'next/link';
+import { useId } from 'react';
 import { useTranslation } from 'react-i18next';
-import { useSettings } from '../api/admin';
+import { useSettings, useTracks, useUnits } from '../api/admin';
 import { ApiError } from '../api/client';
+import { useRules, useSetRuleDefaults, type Rule, type RuleProfile } from '../api/rules';
 import { AdminPage } from '../components/AdminPage';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { UnitSelect } from '../components/UnitSelect';
+import { useQueryParams } from './useQueryParams';
 
-// A Value is a rule's default: hours, a count, a word, or the trade cutoff,
-// which the settings hold.
-type Value =
-  | { hours: number }
-  | { count: number }
-  | { text: 'alwaysOn' | 'on' | 'off' | 'typeQuota' }
-  | 'cutoff';
+const profiles: RuleProfile[] = ['nursing', 'medicine'];
 
-type Severity = 'block' | 'override' | 'toggle';
-
-// rules are the rules a new organisation starts with (AC-44): each rule's
-// default for Nursing and for Medicine, and what happens when it is broken.
-const rules: { rule: string; nursing: Value; medicine: Value; severity: Severity }[] = [
-  {
-    rule: 'eligibility',
-    nursing: { text: 'alwaysOn' },
-    medicine: { text: 'alwaysOn' },
-    severity: 'block',
-  },
-  {
-    rule: 'overlap',
-    nursing: { text: 'alwaysOn' },
-    medicine: { text: 'alwaysOn' },
-    severity: 'block',
-  },
-  { rule: 'cutoff', nursing: 'cutoff', medicine: 'cutoff', severity: 'block' },
-  { rule: 'rest', nursing: { hours: 11 }, medicine: { hours: 8 }, severity: 'block' },
-  { rule: 'duty', nursing: { hours: 12 }, medicine: { hours: 24 }, severity: 'block' },
-  { rule: 'week', nursing: { hours: 60 }, medicine: { hours: 80 }, severity: 'override' },
-  { rule: 'days', nursing: { count: 7 }, medicine: { count: 7 }, severity: 'block' },
-  {
-    rule: 'typeQuota',
-    nursing: { text: 'typeQuota' },
-    medicine: { text: 'typeQuota' },
-    severity: 'override',
-  },
-  { rule: 'tradeQuota', nursing: { count: 4 }, medicine: { count: 4 }, severity: 'override' },
-  { rule: 'reason', nursing: { text: 'off' }, medicine: { text: 'off' }, severity: 'toggle' },
-  { rule: 'onTop', nursing: { text: 'on' }, medicine: { text: 'on' }, severity: 'toggle' },
-];
-
-// RulesScreen is the rules step of the setup checklist (AC-07): the rules a
-// new organisation starts with, read-only, the trade cutoff as the settings
-// hold it. Editing rules is Plan 7's rule engine; until then the Org Admin
-// checks them and marks the step done. Without the settings, which only an
-// Org Admin of the root may read, the cutoff points to Settings.
+// RulesScreen is the rules step of the setup checklist (AC-07): a track's
+// rules at a unit (AC-43, AC-44), each with its value, what breaking it
+// does, and where it comes from: the track's defaults, the unit itself, or
+// a unit above, which may have locked it. Eligibility, overlaps and the
+// trade cutoff are always on; the cutoff is set in Settings, which only an
+// Org Admin of the root may read. The track and the unit are kept in the
+// query string; without them the first track and the root are shown.
 export function RulesScreen() {
   const { t } = useTranslation();
+  const tracks = useTracks();
+  const units = useUnits();
   const settings = useSettings();
-  const forbidden = settings.error instanceof ApiError && settings.error.code === 'forbidden';
-  const value = (v: Value) => {
-    if (v === 'cutoff') {
-      if (settings.data) {
-        return t('rules.value.hours', { hours: settings.data.tradeCutoffHours });
-      }
-      return settings.isPending ? t('app.loading') : t('rules.value.inSettings');
-    }
-    if ('hours' in v) {
-      return t('rules.value.hours', { hours: v.hours });
-    }
-    return 'count' in v ? String(v.count) : t(`rules.value.${v.text}`);
-  };
+  const [params, setParams] = useQueryParams(['track', 'unit'] as const);
+  const trackId = params.track || (tracks.data?.[0]?.id ?? '');
+  const unitId = params.unit || (units.data?.[0]?.id ?? '');
+  const rules = useRules(trackId, unitId);
+  const setDefaults = useSetRuleDefaults();
+  const ids = { track: useId(), defaults: useId() };
+  const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
+  const noSettings = settings.error instanceof ApiError && settings.error.code === 'forbidden';
+  const cutoff = settings.data
+    ? t('rules.value.hours', { hours: settings.data.tradeCutoffHours })
+    : settings.isPending
+      ? t('app.loading')
+      : t('rules.value.inSettings');
+  const always = [
+    { name: 'eligibility', value: t('rules.value.alwaysOn') },
+    { name: 'overlap', value: t('rules.value.alwaysOn') },
+    { name: 'cutoff', value: cutoff },
+  ];
   return (
     <AdminPage title={t('rules.title')}>
       <p>{t('rules.intro')}</p>
-      {!forbidden && <ErrorMessage error={settings.error} />}
-      <div className="overflow-x-auto">
-        <table className="w-full text-left">
-          <thead>
-            <tr>
-              <th scope="col">{t('rules.rule')}</th>
-              <th scope="col">{t('rules.nursing')}</th>
-              <th scope="col">{t('rules.medicine')}</th>
-              <th scope="col">{t('rules.severity')}</th>
-            </tr>
-          </thead>
-          <tbody>
-            {rules.map((r) => (
-              <tr key={r.rule}>
-                <th scope="row" className="font-normal">
-                  {t(`rules.name.${r.rule}`)}
-                </th>
-                <td>{value(r.nursing)}</td>
-                <td>{value(r.medicine)}</td>
-                <td>{t(`rules.severities.${r.severity}`)}</td>
-              </tr>
+      <ErrorMessage error={tracks.error ?? units.error ?? rules.error} />
+      {!noSettings && <ErrorMessage error={settings.error} />}
+      {tracks.data?.length === 0 && (
+        <p>
+          {t('rules.noTracks')}{' '}
+          <Link href="/admin/tracks" className="underline">
+            {t('rules.addTrackFirst')}
+          </Link>
+        </p>
+      )}
+      {tracks.data && tracks.data.length > 0 && units.data && (
+        <div className="flex flex-col gap-3">
+          <label htmlFor={ids.track} className="font-medium">
+            {t('rules.track')}
+          </label>
+          <select
+            id={ids.track}
+            value={trackId}
+            className="rounded border border-slate-400 px-3 py-2"
+            onChange={(e) => {
+              setParams({ track: e.target.value });
+            }}
+          >
+            {tracks.data.map((tr) => (
+              <option key={tr.id} value={tr.id}>
+                {tr.name}
+              </option>
+            ))}
+          </select>
+          <UnitSelect
+            label={t('rules.unit')}
+            units={units.data}
+            value={unitId}
+            onChange={(unit) => {
+              setParams({ unit });
+            }}
+          />
+        </div>
+      )}
+      {rules.data && (
+        <>
+          <label htmlFor={ids.defaults} className="font-medium">
+            {t('rules.defaults')}
+          </label>
+          <select
+            id={ids.defaults}
+            value={rules.data.defaults}
+            disabled={setDefaults.isPending}
+            className="rounded border border-slate-400 px-3 py-2"
+            onChange={(e) => {
+              const defaults = profiles.find((p) => p === e.target.value);
+              if (defaults) {
+                setDefaults.mutate({ trackId, defaults });
+              }
+            }}
+          >
+            {profiles.map((p) => (
+              <option key={p} value={p}>
+                {t(`rules.profiles.${p}`)}
+              </option>
             ))}
-          </tbody>
-        </table>
-      </div>
+          </select>
+          <ErrorMessage error={setDefaults.error} />
+          <div className="overflow-x-auto">
+            <table className="w-full text-left">
+              <thead>
+                <tr>
+                  <th scope="col">{t('rules.rule')}</th>
+                  <th scope="col">{t('rules.value.title')}</th>
+                  <th scope="col">{t('rules.severity')}</th>
+                  <th scope="col">{t('rules.source.title')}</th>
+                </tr>
+              </thead>
+              <tbody>
+                {always.map((r) => (
+                  <tr key={r.name}>
+                    <th scope="row" className="font-normal">
+                      {t(`rules.name.${r.name}`)}
+                    </th>
+                    <td>{r.value}</td>
+                    <td>{t('rules.severities.block')}</td>
+                    <td>
+                      {r.name === 'cutoff' ? t('rules.source.settings') : t('rules.source.always')}
+                    </td>
+                  </tr>
+                ))}
+                {rules.data.rules.map((r) => (
+                  <tr key={r.rule}>
+                    <th scope="row" className="font-normal">
+                      {t(`rules.name.${r.rule}`)}
+                    </th>
+                    <td>{valueOf(t, r)}</td>
+                    <td>{t(`rules.severities.${r.severity ?? 'toggle'}`)}</td>
+                    <td>{sourceOf(t, r, unitId, rules.data.defaults, unitName)}</td>
+                  </tr>
+                ))}
+              </tbody>
+            </table>
+          </div>
+        </>
+      )}
       <Link href="/admin/settings" className="self-start underline">
         {t('rules.cutoffLink')}
       </Link>
     </AdminPage>
   );
 }
+
+// hoursOf writes minutes as hours, and minutes when there are any.
+function hoursOf(t: TFunction, minutes: number): string {
+  const hours = Math.floor(minutes / 60);
+  const rest = minutes % 60;
+  return rest === 0
+    ? t('rules.value.hours', { hours })
+    : t('rules.value.hoursMinutes', { hours, minutes: rest });
+}
+
+// valueOf is a rule's value as the table shows it.
+function valueOf(t: TFunction, r: Pick<Rule, 'rule' | 'limit' | 'quotas' | 'on'>): string {
+  switch (r.rule) {
+    case 'rest':
+    case 'duty':
+    case 'week':
+      return hoursOf(t, r.limit ?? 0);
+    case 'days':
+      return t('rules.value.days', { count: r.limit ?? 0 });
+    case 'trade_quota':
+      return t('rules.value.trades', { count: r.limit ?? 0 });
+    case 'type_quota':
+      return (r.quotas ?? [])
+        .map((q) => t('rules.value.quota', { codes: q.codes.join('+'), max: q.max }))
+        .join(', ');
+    case 'reason':
+    case 'on_top':
+      return t(r.on ? 'rules.value.on' : 'rules.value.off');
+  }
+}
+
+// sourceOf says where the rule at unitId comes from: the track's defaults,
+// the unit itself, or a unit above, locked or not; and when the unit's own
+// row does not count, because a unit above locked the rule.
+function sourceOf(
+  t: TFunction,
+  r: Rule,
+  unitId: string,
+  defaults: RuleProfile,
+  unitName: Map<string, string>,
+): string {
+  let text: string;
+  if (!r.from) {
+    text = t('rules.source.default', { profile: t(`rules.profiles.${defaults}`) });
+  } else if (r.from === unitId) {
+    text = t(r.locked ? 'rules.source.hereLocked' : 'rules.source.here');
+  } else {
+    const unit = unitName.get(r.from) ?? '';
+    text = t(r.locked ? 'rules.source.lockedAt' : 'rules.source.from', { unit });
+  }
+  return r.own && r.from !== unitId ? `${text} ${t('rules.source.ownUnused')}` : text;
+}
```

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index b79fa49..5f1f8b1 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -305,12 +305,19 @@
   },
   "rules": {
     "title": "Rules",
-    "intro": "A new organisation starts with these rules. Changing them comes in a later release; the trade cutoff is set in Settings.",
+    "intro": "Rules are set for each track. A unit has the rules of the units above it unless it sets its own, and a rule a unit locks cannot be changed below it. The trade cutoff is set in Settings.",
+    "track": "Track",
+    "unit": "Unit",
+    "defaults": "Defaults this track starts from",
+    "noTracks": "There are no tracks yet.",
+    "addTrackFirst": "Add a track first",
     "rule": "Rule",
-    "nursing": "Nursing",
-    "medicine": "Medicine",
     "severity": "When broken",
     "cutoffLink": "Set the trade cutoff in Settings",
+    "profiles": {
+      "nursing": "Nursing",
+      "medicine": "Medicine"
+    },
     "name": {
       "eligibility": "Eligibility",
       "overlap": "No overlapping shifts",
@@ -319,23 +326,42 @@
       "duty": "Maximum continuous duty",
       "week": "Maximum hours in any 7 days",
       "days": "Maximum consecutive working days",
-      "typeQuota": "Monthly quota per shift type",
-      "tradeQuota": "Monthly trade quota",
+      "type_quota": "Monthly quota per shift type",
+      "trade_quota": "Monthly trade quota",
       "reason": "Reason required on release",
-      "onTop": "On-top field visible"
+      "on_top": "On-top field visible"
     },
     "value": {
+      "title": "Value",
       "hours": "{{hours}} h",
+      "hoursMinutes": "{{hours}} h {{minutes}} min",
+      "days_one": "{{count}} day",
+      "days_other": "{{count}} days",
+      "trades_one": "{{count}} trade",
+      "trades_other": "{{count}} trades",
+      "quota": "{{codes}} at most {{max}}",
       "alwaysOn": "Always on",
       "on": "On",
       "off": "Off",
-      "typeQuota": "ชบ at most 2",
       "inSettings": "Set in Settings"
     },
     "severities": {
       "block": "Blocks",
       "override": "Needs an override",
+      "warn": "Warns",
+      "off": "Not checked",
       "toggle": "On or off"
+    },
+    "source": {
+      "title": "Comes from",
+      "always": "Always",
+      "settings": "Settings",
+      "default": "{{profile}} defaults",
+      "here": "Set here",
+      "hereLocked": "Set here, locked for the units below",
+      "from": "From {{unit}}",
+      "lockedAt": "Locked at {{unit}}",
+      "ownUnused": "(this unit's own value is not used)"
     }
   },
   "settings": {
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index dd0a039..ac3b85f 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -304,12 +304,19 @@
   },
   "rules": {
     "title": "กฎ",
-    "intro": "องค์กรใหม่เริ่มต้นด้วยกฎเหล่านี้ การแก้ไขกฎจะมาในรุ่นถัดไป ส่วนเวลาปิดการแลกเวรตั้งได้ที่การตั้งค่า",
+    "intro": "กฎตั้งแยกตามสายงาน หน่วยงานใช้กฎของหน่วยงานระดับบนจนกว่าจะตั้งกฎของตนเอง และกฎที่หน่วยงานล็อกไว้ หน่วยงานระดับล่างจะแก้ไม่ได้ ส่วนเวลาปิดการแลกเวรตั้งได้ที่การตั้งค่า",
+    "track": "สายงาน",
+    "unit": "หน่วยงาน",
+    "defaults": "ค่าเริ่มต้นของสายงานนี้",
+    "noTracks": "ยังไม่มีสายงาน",
+    "addTrackFirst": "เพิ่มสายงานก่อน",
     "rule": "กฎ",
-    "nursing": "พยาบาล",
-    "medicine": "แพทย์",
     "severity": "เมื่อผิดกฎ",
     "cutoffLink": "ตั้งเวลาปิดการแลกเวรที่การตั้งค่า",
+    "profiles": {
+      "nursing": "พยาบาล",
+      "medicine": "แพทย์"
+    },
     "name": {
       "eligibility": "สิทธิ์ในการรับเวร",
       "overlap": "ห้ามเวรซ้อนกัน",
@@ -318,23 +325,40 @@
       "duty": "ทำงานต่อเนื่องได้ไม่เกิน",
       "week": "ชั่วโมงสูงสุดใน 7 วันใดๆ",
       "days": "ทำงานติดต่อกันได้ไม่เกิน (วัน)",
-      "typeQuota": "โควตาต่อเดือนตามประเภทเวร",
-      "tradeQuota": "โควตาการแลกเวรต่อเดือน",
+      "type_quota": "โควตาต่อเดือนตามประเภทเวร",
+      "trade_quota": "โควตาการแลกเวรต่อเดือน",
       "reason": "ต้องระบุเหตุผลเมื่อปล่อยเวร",
-      "onTop": "แสดงช่องเวรเสริม"
+      "on_top": "แสดงช่องเวรเสริม"
     },
     "value": {
+      "title": "ค่า",
       "hours": "{{hours}} ชม.",
+      "hoursMinutes": "{{hours}} ชม. {{minutes}} นาที",
+      "days_other": "{{count}} วัน",
+      "trades_other": "{{count}} ครั้ง",
+      "quota": "{{codes}} ไม่เกิน {{max}}",
       "alwaysOn": "เปิดเสมอ",
       "on": "เปิด",
       "off": "ปิด",
-      "typeQuota": "ชบ ไม่เกิน 2",
       "inSettings": "ตั้งที่การตั้งค่า"
     },
     "severities": {
       "block": "ห้าม",
       "override": "ต้องได้รับการยกเว้น",
+      "warn": "เตือน",
+      "off": "ไม่ตรวจ",
       "toggle": "เปิดหรือปิด"
+    },
+    "source": {
+      "title": "มาจาก",
+      "always": "เสมอ",
+      "settings": "การตั้งค่า",
+      "default": "ค่าเริ่มต้นของ{{profile}}",
+      "here": "ตั้งที่หน่วยงานนี้",
+      "hereLocked": "ตั้งที่หน่วยงานนี้ และล็อกไว้สำหรับหน่วยงานระดับล่าง",
+      "from": "จาก {{unit}}",
+      "lockedAt": "ล็อกที่ {{unit}}",
+      "ownUnused": "(ไม่ได้ใช้ค่าของหน่วยงานนี้เอง)"
     }
   },
   "settings": {
```

- [ ] **Step 4: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0; `pnpm build` lists `/admin/rules` among
the pages.

- [ ] **Step 5: Commit**

```sh
git add 'src/web/app/(member)/admin/rules/page.tsx' \
  src/web/src/api/rules.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/RulesScreen.test.tsx \
  src/web/src/screens/RulesScreen.tsx \
  src/web/src/screens/Settings.qa.test.tsx \
  src/web/src/screens/SettingsScreen.test.tsx \
  src/web/src/test/rules.ts
git commit -m "<ticket> feat: show a track's rules at a unit"
```

---

### Task 8: Change, lock and clear rules in the browser (AC-43)

Each settable rule that no unit above locked gets a Change button, which
opens `RuleForm` under the table.

- **The form starts** from the unit's own value, or the value it has from
  above. Hours are entered as hours and minutes, since a limit is exact to
  the minute (AC-46). Days and trades take a count within the rule's
  bounds, as the API gives them. The type quota is a list of lines, each
  of codes joined with `+` and a most days, up to 10 lines.
- **Severity** for a check; **On** for a toggle; **Lock** for both.
- **Save** sends `PUT`. **Use the value from above** sends `DELETE`, and
  shows only where the unit has its own row. **Cancel** closes. A refusal
  shows its text and keeps the form open.
- The heading takes the focus when the form opens. Each Change button's
  name includes its rule, for screen readers.
- Changing the track or the unit closes the form.

**Files:**
- Create: `src/web/src/screens/RuleForm.tsx`
- Modify: `src/web/src/api/rules.ts`, `src/web/src/screens/RulesScreen.tsx`, `src/web/src/i18n/en.json`, `th.json`
- Test: `src/web/src/screens/RuleForm.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/RuleForm.test.tsx`:

```tsx
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Rule, RuleSettings } from '../api/rules';
import { setLanguage } from '../i18n';
import { medicine, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { defaultRules } from '../test/rules';
import { serve } from '../test/session';
import { RulesScreen } from './RulesScreen';

const settings = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };
const at = (rule: string) => `/api/v1/rules/${nursing.id}/${ward.id}/${rule}`;

// wardRules is the Nursing track's rules at the ward, each rule changed by
// change.
function wardRules(change: (r: Rule) => Rule = (r) => r): RuleSettings {
  const b = defaultRules(ward.id);
  return { ...b, rules: b.rules.map(change) };
}

// openWard serves the setup data, answers GET /rules with current() and
// the given replies, and opens the ward's rules.
async function openWard(current: () => RuleSettings, replies: Record<string, Reply> = {}) {
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': () => json(current()),
    ...replies,
  });
  renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
  await screen.findByRole('rowheader', { name: 'Minimum rest between shifts' });
  return seen;
}

// writes are the requests that change something.
function writes(seen: { method: string; path: string; body: unknown }[]) {
  return seen.filter((r) => r.method !== 'GET');
}

describe('AC-43 changing a rule at a unit', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-43 sets the minimum rest to the minute, and locks it for the units below', async () => {
    let current = wardRules();
    const seen = await openWard(() => current, {
      [`PUT ${at('rest')}`]: () => {
        current = wardRules((r) =>
          r.rule === 'rest'
            ? {
                ...r,
                severity: 'warn',
                limit: 659,
                from: ward.id,
                locked: true,
                own: { severity: 'warn', limit: 659, locked: true },
              }
            : r,
        );
        return json(current);
      },
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Minimum rest between shifts' }),
    );
    expect(
      screen.getByRole('heading', { name: 'Change: Minimum rest between shifts' }),
    ).toHaveFocus();
    expect(screen.getByLabelText('Hours')).toHaveValue(11);
    expect(screen.getByLabelText('Minutes')).toHaveValue(0);
    await userEvent.clear(screen.getByLabelText('Hours'));
    await userEvent.type(screen.getByLabelText('Hours'), '10');
    await userEvent.clear(screen.getByLabelText('Minutes'));
    await userEvent.type(screen.getByLabelText('Minutes'), '59');
    await userEvent.selectOptions(screen.getByLabelText('When broken'), 'warn');
    await userEvent.click(screen.getByLabelText('Lock it: the units below cannot change it'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    });
    expect(writes(seen)).toEqual([
      { method: 'PUT', path: at('rest'), body: { severity: 'warn', limit: 659, locked: true } },
    ]);
    const row = screen
      .getByRole('rowheader', { name: 'Minimum rest between shifts' })
      .closest('tr');
    await waitFor(() => {
      expect(row).toHaveTextContent('10 h 59 minWarnsSet here, locked for the units below');
    });
  });

  it('AC-43 offers no change of a rule a unit above locked', async () => {
    await openWard(() =>
      wardRules((r) =>
        r.rule === 'days' ? { ...r, limit: 6, from: medicine.id, locked: true } : r,
      ),
    );
    const row = screen
      .getByRole('rowheader', { name: 'Maximum consecutive working days' })
      .closest('tr');
    expect(row).toHaveTextContent('Locked at Medicine');
    expect(row && within(row).queryByRole('button')).toBeNull();
    expect(
      screen.getByRole('button', { name: 'Change Maximum continuous duty' }),
    ).toBeInTheDocument();
  });

  it("AC-43 removes the unit's own value, so it has the value from above again", async () => {
    let current = wardRules((r) =>
      r.rule === 'duty'
        ? { ...r, limit: 600, from: ward.id, own: { severity: 'block', limit: 600, locked: false } }
        : r,
    );
    const seen = await openWard(() => current, {
      [`DELETE ${at('duty')}`]: () => {
        current = wardRules();
        return json(current);
      },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Change Maximum continuous duty' }));
    expect(screen.getByLabelText('Hours')).toHaveValue(10);
    await userEvent.click(screen.getByRole('button', { name: 'Use the value from above' }));
    const row = screen.getByRole('rowheader', { name: 'Maximum continuous duty' }).closest('tr');
    await waitFor(() => {
      expect(row).toHaveTextContent('12 hBlocksNursing defaults');
    });
    expect(writes(seen)).toEqual([{ method: 'DELETE', path: at('duty'), body: undefined }]);
  });

  it('AC-43 offers to use the value from above only where the unit has its own', async () => {
    await openWard(() => wardRules());
    await userEvent.click(screen.getByRole('button', { name: 'Change Monthly trade quota' }));
    expect(screen.getByLabelText('Trades a month, at most')).toHaveValue(4);
    expect(
      screen.queryByRole('button', { name: 'Use the value from above' }),
    ).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('heading', { name: /^Change:/ })).not.toBeInTheDocument();
  });

  it('AC-43 edits the lines of the shift-type quota', async () => {
    const seen = await openWard(() => wardRules(), {
      [`PUT ${at('type_quota')}`]: () => json(wardRules()),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Monthly quota per shift type' }),
    );
    expect(screen.getByLabelText('Shift codes, joined with +, line 1')).toHaveValue('ช+บ');
    await userEvent.clear(screen.getByLabelText('Days a month, line 1'));
    await userEvent.type(screen.getByLabelText('Days a month, line 1'), '3');
    await userEvent.click(screen.getByRole('button', { name: 'Add a line' }));
    await userEvent.type(screen.getByLabelText('Shift codes, joined with +, line 2'), 'ด');
    await userEvent.clear(screen.getByLabelText('Days a month, line 2'));
    await userEvent.type(screen.getByLabelText('Days a month, line 2'), '8');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toHaveLength(1);
    });
    expect(writes(seen)[0]?.body).toEqual({
      severity: 'override',
      quotas: [
        { codes: ['ช', 'บ'], max: 3 },
        { codes: ['ด'], max: 8 },
      ],
      locked: false,
    });
  });

  it('AC-43 turns a toggle on', async () => {
    const seen = await openWard(() => wardRules(), {
      [`PUT ${at('reason')}`]: () => json(wardRules()),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Reason required on release' }),
    );
    expect(screen.queryByLabelText('When broken')).not.toBeInTheDocument();
    await userEvent.click(screen.getByLabelText('On'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('reason'), body: { on: true, locked: false } },
      ]);
    });
  });

  it('AC-43 explains a refusal, and keeps the form open', async () => {
    await openWard(() => wardRules(), {
      [`PUT ${at('week')}`]: () => apiError(409, 'rule_locked'),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Maximum hours in any 7 days' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A unit above has locked this rule, so it cannot be changed here.',
    );
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument();
  });

  it('AC-43 changes a rule in Thai', async () => {
    setLanguage('th');
    await openWardThai();
    expect(screen.getByLabelText('ชั่วโมง')).toHaveValue(11);
    expect(screen.getByRole('button', { name: 'บันทึก' })).toBeInTheDocument();
  });
});

// openWardThai opens the ward's rules in Thai and the form of the minimum
// rest.
async function openWardThai() {
  serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': () => json(wardRules()),
  });
  renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
  await userEvent.click(
    await screen.findByRole('button', { name: 'แก้ไข เวลาพักขั้นต่ำระหว่างเวร' }),
  );
}
```

- [ ] **Step 2: Run them to see them fail**

```sh
pnpm vitest run src/screens/RuleForm.test.tsx
```

Expected: all 8 tests fail: no button named "Change Minimum rest between
shifts", and so on.

- [ ] **Step 3: Write the changes and the form**

```diff
diff --git a/src/web/src/api/rules.ts b/src/web/src/api/rules.ts
index 72858f6..af304f4 100644
--- a/src/web/src/api/rules.ts
+++ b/src/web/src/api/rules.ts
@@ -8,6 +8,7 @@ export type Rule = components['schemas']['Rule'];
 export type RuleName = components['schemas']['RuleName'];
 export type RuleSeverity = components['schemas']['RuleSeverity'];
 export type RuleProfile = components['schemas']['RuleProfile'];
+export type RuleChange = components['schemas']['RuleChange'];
 
 // ruleKeys are the query keys of the rule settings (Plan 7): every view of
 // a track's rules at a unit starts with all, so a change reloads them all.
@@ -40,3 +41,42 @@ export function useSetRuleDefaults() {
       ),
   );
 }
+
+// useSetRule sets a rule of a track at a unit, for the unit and its
+// subtree, locked or not (AC-43).
+export function useSetRule() {
+  return useChange(
+    ruleKeys.all,
+    async ({
+      trackId,
+      unitId,
+      rule,
+      body,
+    }: {
+      trackId: string;
+      unitId: string;
+      rule: RuleName;
+      body: RuleChange;
+    }) =>
+      unwrap(
+        await api.PUT('/rules/{trackId}/{unitId}/{rule}', {
+          params: { path: { trackId, unitId, rule } },
+          body,
+        }),
+      ),
+  );
+}
+
+// useClearRule removes a unit's own value for a rule, so the unit has the
+// value from above again (AC-43).
+export function useClearRule() {
+  return useChange(
+    ruleKeys.all,
+    async ({ trackId, unitId, rule }: { trackId: string; unitId: string; rule: RuleName }) =>
+      unwrap(
+        await api.DELETE('/rules/{trackId}/{unitId}/{rule}', {
+          params: { path: { trackId, unitId, rule } },
+        }),
+      ),
+  );
+}
```

Create `src/web/src/screens/RuleForm.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useClearRule,
  useSetRule,
  type Rule,
  type RuleChange,
  type RuleSeverity,
} from '../api/rules';
import { ErrorMessage } from '../components/ErrorMessage';
import { useFocusOnOpen } from '../components/useFocusOnOpen';

const severities: RuleSeverity[] = ['block', 'override', 'warn', 'off'];

// maxQuotaLines is the most lines a shift-type quota has, as the API
// allows.
const maxQuotaLines = 10;

// A QuotaLine is one line of the shift-type quota as the form edits it:
// its codes joined with +, and its most days a month.
type QuotaLine = { codes: string; max: number };

// RuleForm changes one rule of a track at a unit, for the unit and the
// units below it, and can lock it so they cannot change it (AC-43). It
// starts from the unit's own value, or the value it has from above. A
// value of the unit's own can be removed, so the unit has the value from
// above again. Hours are entered as hours and minutes, since a limit is
// exact to the minute (AC-46).
export function RuleForm(props: {
  trackId: string;
  unitId: string;
  rule: Rule;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const set = useSetRule();
  const clear = useClearRule();
  const { rule } = props;
  const start = rule.own ?? rule;
  const [severity, setSeverity] = useState<RuleSeverity>(start.severity ?? 'block');
  const [hours, setHours] = useState(Math.floor((start.limit ?? 0) / 60));
  const [minutes, setMinutes] = useState((start.limit ?? 0) % 60);
  const [count, setCount] = useState(start.limit ?? 0);
  const [lines, setLines] = useState<QuotaLine[]>(
    (start.quotas ?? []).map((q) => ({ codes: q.codes.join('+'), max: q.max })),
  );
  const [on, setOn] = useState(start.on ?? false);
  const [locked, setLocked] = useState(rule.own?.locked ?? false);
  const heading = useFocusOnOpen<HTMLHeadingElement>();
  const ids = { severity: useId(), hours: useId(), minutes: useId(), count: useId() };
  const name = t(`rules.name.${rule.rule}`);
  const inHours = rule.rule === 'rest' || rule.rule === 'duty' || rule.rule === 'week';
  const toggle = rule.rule === 'reason' || rule.rule === 'on_top';
  const whole = (n: number) => (Number.isNaN(n) ? 0 : n);
  const body = (): RuleChange => {
    if (toggle) {
      return { on, locked };
    }
    if (rule.rule === 'type_quota') {
      const quotas = lines.map((l) => ({
        codes: l.codes.split('+').map((c) => c.trim()),
        max: whole(l.max),
      }));
      return { severity, quotas, locked };
    }
    const limit = inHours ? whole(hours) * 60 + whole(minutes) : whole(count);
    return { severity, limit, locked };
  };
  const target = { trackId: props.trackId, unitId: props.unitId, rule: rule.rule };
  const busy = set.isPending || clear.isPending;
  const number = (value: number) => (Number.isNaN(value) ? '' : value);
  return (
    <form
      className="flex flex-col gap-3 rounded border border-slate-300 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        clear.reset();
        set.mutate({ ...target, body: body() }, { onSuccess: props.onDone });
      }}
    >
      <h2 ref={heading} tabIndex={-1} className="font-semibold">
        {t('rules.form.title', { rule: name })}
      </h2>
      {inHours && (
        <div className="flex gap-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.hours} className="font-medium">
              {t('rules.form.hours')}
            </label>
            <input
              id={ids.hours}
              type="number"
              min={0}
              max={Math.floor((rule.max ?? 0) / 60)}
              required
              value={number(hours)}
              className="w-24 rounded border border-slate-400 px-3 py-2"
              onChange={(e) => {
                setHours(e.target.valueAsNumber);
              }}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={ids.minutes} className="font-medium">
              {t('rules.form.minutes')}
            </label>
            <input
              id={ids.minutes}
              type="number"
              min={0}
              max={59}
              required
              value={number(minutes)}
              className="w-24 rounded border border-slate-400 px-3 py-2"
              onChange={(e) => {
                setMinutes(e.target.valueAsNumber);
              }}
            />
          </div>
        </div>
      )}
      {(rule.rule === 'days' || rule.rule === 'trade_quota') && (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.count} className="font-medium">
            {t(rule.rule === 'days' ? 'rules.form.days' : 'rules.form.trades')}
          </label>
          <input
            id={ids.count}
            type="number"
            min={rule.min}
            max={rule.max}
            required
            value={number(count)}
            className="w-24 rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              setCount(e.target.valueAsNumber);
            }}
          />
        </div>
      )}
      {rule.rule === 'type_quota' && (
        <QuotaLines
          lines={lines}
          onChange={(next) => {
            setLines(next);
          }}
        />
      )}
      {toggle ? (
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={on}
            onChange={(e) => {
              setOn(e.target.checked);
            }}
          />
          {t('rules.form.on')}
        </label>
      ) : (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.severity} className="font-medium">
            {t('rules.severity')}
          </label>
          <select
            id={ids.severity}
            value={severity}
            className="rounded border border-slate-400 px-3 py-2"
            onChange={(e) => {
              const s = severities.find((x) => x === e.target.value);
              if (s) {
                setSeverity(s);
              }
            }}
          >
            {severities.map((s) => (
              <option key={s} value={s}>
                {t(`rules.severities.${s}`)}
              </option>
            ))}
          </select>
        </div>
      )}
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={locked}
          onChange={(e) => {
            setLocked(e.target.checked);
          }}
        />
        {t('rules.form.lock')}
      </label>
      <ErrorMessage error={set.error ?? clear.error} />
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={busy} className="rounded bg-slate-800 px-4 py-2 text-white">
          {t('rules.form.save')}
        </button>
        {rule.own && (
          <button
            type="button"
            disabled={busy}
            className="rounded border border-slate-400 px-4 py-2"
            onClick={() => {
              set.reset();
              clear.mutate(target, { onSuccess: props.onDone });
            }}
          >
            {t('rules.form.inherit')}
          </button>
        )}
        <button
          type="button"
          className="rounded border border-slate-400 px-4 py-2"
          onClick={props.onDone}
        >
          {t('rules.form.cancel')}
        </button>
      </div>
    </form>
  );
}

// QuotaLines edits the lines of the shift-type quota: each line's codes,
// joined with +, and its most days a month.
function QuotaLines(props: { lines: QuotaLine[]; onChange: (lines: QuotaLine[]) => void }) {
  const { t } = useTranslation();
  const base = useId();
  const change = (i: number, line: Partial<QuotaLine>) => {
    props.onChange(props.lines.map((l, j) => (i === j ? { ...l, ...line } : l)));
  };
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="font-medium">{t('rules.form.quota')}</legend>
      {props.lines.map((l, i) => {
        const n = i + 1;
        return (
          <div key={i} className="flex flex-wrap items-end gap-2">
            <div className="flex flex-col gap-1">
              <label htmlFor={`${base}-codes-${String(n)}`}>{t('rules.form.codes', { n })}</label>
              <input
                id={`${base}-codes-${String(n)}`}
                required
                value={l.codes}
                className="w-32 rounded border border-slate-400 px-3 py-2"
                onChange={(e) => {
                  change(i, { codes: e.target.value });
                }}
              />
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor={`${base}-max-${String(n)}`}>{t('rules.form.max', { n })}</label>
              <input
                id={`${base}-max-${String(n)}`}
                type="number"
                min={0}
                max={31}
                required
                value={Number.isNaN(l.max) ? '' : l.max}
                className="w-24 rounded border border-slate-400 px-3 py-2"
                onChange={(e) => {
                  change(i, { max: e.target.valueAsNumber });
                }}
              />
            </div>
            <button
              type="button"
              className="rounded border border-slate-400 px-3 py-2"
              onClick={() => {
                props.onChange(props.lines.filter((_, j) => j !== i));
              }}
            >
              {t('rules.form.removeLine', { n })}
            </button>
          </div>
        );
      })}
      <button
        type="button"
        disabled={props.lines.length >= maxQuotaLines}
        className="self-start rounded border border-slate-400 px-3 py-2"
        onClick={() => {
          props.onChange([...props.lines, { codes: '', max: 0 }]);
        }}
      >
        {t('rules.form.addLine')}
      </button>
    </fieldset>
  );
}
```

```diff
diff --git a/src/web/src/screens/RulesScreen.tsx b/src/web/src/screens/RulesScreen.tsx
index 562085c..49d66a8 100644
--- a/src/web/src/screens/RulesScreen.tsx
+++ b/src/web/src/screens/RulesScreen.tsx
@@ -2,14 +2,21 @@
 
 import type { TFunction } from 'i18next';
 import Link from 'next/link';
-import { useId } from 'react';
+import { useId, useState } from 'react';
 import { useTranslation } from 'react-i18next';
 import { useSettings, useTracks, useUnits } from '../api/admin';
 import { ApiError } from '../api/client';
-import { useRules, useSetRuleDefaults, type Rule, type RuleProfile } from '../api/rules';
+import {
+  useRules,
+  useSetRuleDefaults,
+  type Rule,
+  type RuleName,
+  type RuleProfile,
+} from '../api/rules';
 import { AdminPage } from '../components/AdminPage';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { UnitSelect } from '../components/UnitSelect';
+import { RuleForm } from './RuleForm';
 import { useQueryParams } from './useQueryParams';
 
 const profiles: RuleProfile[] = ['nursing', 'medicine'];
@@ -20,7 +27,8 @@ const profiles: RuleProfile[] = ['nursing', 'medicine'];
 // a unit above, which may have locked it. Eligibility, overlaps and the
 // trade cutoff are always on; the cutoff is set in Settings, which only an
 // Org Admin of the root may read. The track and the unit are kept in the
-// query string; without them the first track and the root are shown.
+// query string; without them the first track and the root are shown. A
+// rule can be changed at the unit unless a unit above locked it.
 export function RulesScreen() {
   const { t } = useTranslation();
   const tracks = useTracks();
@@ -31,6 +39,9 @@ export function RulesScreen() {
   const unitId = params.unit || (units.data?.[0]?.id ?? '');
   const rules = useRules(trackId, unitId);
   const setDefaults = useSetRuleDefaults();
+  // editing is the rule the form changes, at the track and unit shown.
+  const [editing, setEditing] = useState<RuleName | null>(null);
+  const edited = rules.data?.rules.find((r) => r.rule === editing);
   const ids = { track: useId(), defaults: useId() };
   const unitName = new Map(units.data?.map((u) => [u.id, u.name]));
   const noSettings = settings.error instanceof ApiError && settings.error.code === 'forbidden';
@@ -67,6 +78,7 @@ export function RulesScreen() {
             value={trackId}
             className="rounded border border-slate-400 px-3 py-2"
             onChange={(e) => {
+              setEditing(null);
               setParams({ track: e.target.value });
             }}
           >
@@ -81,6 +93,7 @@ export function RulesScreen() {
             units={units.data}
             value={unitId}
             onChange={(unit) => {
+              setEditing(null);
               setParams({ unit });
             }}
           />
@@ -118,6 +131,9 @@ export function RulesScreen() {
                   <th scope="col">{t('rules.value.title')}</th>
                   <th scope="col">{t('rules.severity')}</th>
                   <th scope="col">{t('rules.source.title')}</th>
+                  <th scope="col">
+                    <span className="sr-only">{t('rules.actions')}</span>
+                  </th>
                 </tr>
               </thead>
               <tbody>
@@ -131,6 +147,7 @@ export function RulesScreen() {
                     <td>
                       {r.name === 'cutoff' ? t('rules.source.settings') : t('rules.source.always')}
                     </td>
+                    <td />
                   </tr>
                 ))}
                 {rules.data.rules.map((r) => (
@@ -141,11 +158,36 @@ export function RulesScreen() {
                     <td>{valueOf(t, r)}</td>
                     <td>{t(`rules.severities.${r.severity ?? 'toggle'}`)}</td>
                     <td>{sourceOf(t, r, unitId, rules.data.defaults, unitName)}</td>
+                    <td>
+                      {!lockedAbove(r, unitId) && (
+                        <button
+                          type="button"
+                          className="rounded border border-slate-400 px-3 py-1"
+                          onClick={() => {
+                            setEditing(r.rule);
+                          }}
+                        >
+                          {t('rules.change')}{' '}
+                          <span className="sr-only">{t(`rules.name.${r.rule}`)}</span>
+                        </button>
+                      )}
+                    </td>
                   </tr>
                 ))}
               </tbody>
             </table>
           </div>
+          {edited && !lockedAbove(edited, unitId) && (
+            <RuleForm
+              key={`${trackId} ${unitId} ${edited.rule}`}
+              trackId={trackId}
+              unitId={unitId}
+              rule={edited}
+              onDone={() => {
+                setEditing(null);
+              }}
+            />
+          )}
         </>
       )}
       <Link href="/admin/settings" className="self-start underline">
@@ -155,6 +197,12 @@ export function RulesScreen() {
   );
 }
 
+// lockedAbove reports whether a unit above unitId locked rule r, so it
+// cannot be changed at unitId.
+function lockedAbove(r: Rule, unitId: string): boolean {
+  return r.locked && r.from !== undefined && r.from !== unitId;
+}
+
 // hoursOf writes minutes as hours, and minutes when there are any.
 function hoursOf(t: TFunction, minutes: number): string {
   const hours = Math.floor(minutes / 60);
```

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 5f1f8b1..b123918 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -362,6 +362,25 @@
       "from": "From {{unit}}",
       "lockedAt": "Locked at {{unit}}",
       "ownUnused": "(this unit's own value is not used)"
+    },
+    "actions": "Change",
+    "change": "Change",
+    "form": {
+      "title": "Change: {{rule}}",
+      "hours": "Hours",
+      "minutes": "Minutes",
+      "days": "Days in a row, at most",
+      "trades": "Trades a month, at most",
+      "quota": "Days a month, at most, for each line of shift codes",
+      "codes": "Shift codes, joined with +, line {{n}}",
+      "max": "Days a month, line {{n}}",
+      "removeLine": "Remove line {{n}}",
+      "addLine": "Add a line",
+      "on": "On",
+      "lock": "Lock it: the units below cannot change it",
+      "save": "Save",
+      "inherit": "Use the value from above",
+      "cancel": "Cancel"
     }
   },
   "settings": {
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index ac3b85f..7f40cdd 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -359,6 +359,25 @@
       "from": "จาก {{unit}}",
       "lockedAt": "ล็อกที่ {{unit}}",
       "ownUnused": "(ไม่ได้ใช้ค่าของหน่วยงานนี้เอง)"
+    },
+    "actions": "แก้ไข",
+    "change": "แก้ไข",
+    "form": {
+      "title": "แก้ไข: {{rule}}",
+      "hours": "ชั่วโมง",
+      "minutes": "นาที",
+      "days": "จำนวนวันติดต่อกันสูงสุด",
+      "trades": "จำนวนครั้งที่แลกเวรต่อเดือนสูงสุด",
+      "quota": "จำนวนวันต่อเดือนสูงสุด ของรหัสเวรแต่ละบรรทัด",
+      "codes": "รหัสเวร เชื่อมด้วย + บรรทัดที่ {{n}}",
+      "max": "จำนวนวันต่อเดือน บรรทัดที่ {{n}}",
+      "removeLine": "ลบบรรทัดที่ {{n}}",
+      "addLine": "เพิ่มบรรทัด",
+      "on": "เปิด",
+      "lock": "ล็อกไว้: หน่วยงานระดับล่างแก้ไม่ได้",
+      "save": "บันทึก",
+      "inherit": "ใช้ค่าจากระดับบน",
+      "cancel": "ยกเลิก"
     }
   },
   "settings": {
```

- [ ] **Step 4: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0.

- [ ] **Step 5: Commit**

```sh
git add src/web/src/api/rules.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/RuleForm.test.tsx \
  src/web/src/screens/RuleForm.tsx \
  src/web/src/screens/RulesScreen.tsx
git commit -m "<ticket> feat: change, lock and clear rules at a unit"
```

---

### Task 9: Prove the rules step end to end (AC-07, AC-43, AC-44)

The setup journey (Plan 3) walks a new organisation's checklist through
the real `vein-api` server and database. Its rules step only marked the
step done. It now sets rules the way an Org Admin does:
- starts the track from Medicine's defaults, and Ward 5 reads 8 hours'
  rest;
- Medicine locks 10 hours' rest, and Ward 5's own 9 hours is refused with
  409;
- Ward 5 sets 11 h 59 min of continuous duty at Override;
- Ward 5 reads the locked rest from Medicine and its own duty, and
  Medicine still has Medicine's 24 hours.

A journey through trades waits for Plan 8, which has requests to drive.

**Files:**
- Modify: `src/server/cmd/vein-api/setup_journey_test.go`

- [ ] **Step 1: Change the rules step, and run it to see it fail**

The step needs Ward 5's ID, so the tree step keeps it.

```diff
diff --git a/src/server/cmd/vein-api/setup_journey_test.go b/src/server/cmd/vein-api/setup_journey_test.go
index 7e685ee..9824471 100644
--- a/src/server/cmd/vein-api/setup_journey_test.go
+++ b/src/server/cmd/vein-api/setup_journey_test.go
@@ -133,7 +133,7 @@ func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
 		Name     string `json:"name"`
 		Boundary bool   `json:"boundary"`
 	}
-	var medicine unit
+	var medicine, ward unit
 	step("AC-01/AC-02/the tree: units at any depth, one a trading boundary", func(t *testing.T) {
 		_, raw := b.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
 		units := decodeAs[[]unit](t, raw)
@@ -143,7 +143,8 @@ func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
 		root := units[0]
 		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Medicine"}, http.StatusCreated)
 		medicine = decodeAs[unit](t, raw)
-		b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
+		_, raw = b.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": medicine.ID, "name": "Ward 5"}, http.StatusCreated)
+		ward = decodeAs[unit](t, raw)
 		_, raw = b.expect(http.MethodPatch, "/api/v1/units/"+medicine.ID, map[string]bool{"boundary": true}, http.StatusOK)
 		if !decodeAs[unit](t, raw).Boundary {
 			t.Errorf("Medicine = %s, want a boundary", raw)
@@ -201,9 +202,53 @@ func TestAC07AnOrgAdminCompletesTheSetupChecklist(t *testing.T) {
 		mark(t, "roles")
 	})
 
-	// Before Plan 7 the rules step only shows AC-44's defaults: marking it
-	// done is all it offers.
-	step("AC-07/the rules step", func(t *testing.T) {
+	// The rules step: the track starts from the Medicine defaults (AC-44),
+	// Medicine locks its minimum rest, so Ward 5 cannot change it, and Ward 5
+	// sets its own continuous duty (AC-43).
+	step("AC-07/AC-43/AC-44/the rules step", func(t *testing.T) {
+		type rule struct {
+			Rule     string `json:"rule"`
+			Severity string `json:"severity"`
+			Limit    int    `json:"limit"`
+			From     string `json:"from"`
+			Locked   bool   `json:"locked"`
+		}
+		type settings struct {
+			Defaults string `json:"defaults"`
+			Rules    []rule `json:"rules"`
+		}
+		at := func(unitID string) map[string]rule {
+			_, raw := b.expect(http.MethodGet, "/api/v1/rules?trackId="+trackID+"&unitId="+unitID, nil, http.StatusOK)
+			s := decodeAs[settings](t, raw)
+			if s.Defaults != "medicine" {
+				t.Errorf("rules at %s = %s, want the Medicine defaults", unitID, raw)
+			}
+			byName := map[string]rule{}
+			for _, r := range s.Rules {
+				byName[r.Rule] = r
+			}
+			return byName
+		}
+		b.expect(http.MethodPut, "/api/v1/rules/"+trackID+"/defaults", map[string]string{"defaults": "medicine"}, http.StatusOK)
+		if r := at(ward.ID)["rest"]; r.Limit != 480 || r.From != "" {
+			t.Errorf("rest at Ward 5 = %+v, want the Medicine default of 8 hours", r)
+		}
+		b.expect(http.MethodPut, "/api/v1/rules/"+trackID+"/"+medicine.ID+"/rest",
+			map[string]any{"severity": "block", "limit": 600, "locked": true}, http.StatusOK)
+		b.expect(http.MethodPut, "/api/v1/rules/"+trackID+"/"+ward.ID+"/rest",
+			map[string]any{"severity": "block", "limit": 540}, http.StatusConflict)
+		b.expect(http.MethodPut, "/api/v1/rules/"+trackID+"/"+ward.ID+"/duty",
+			map[string]any{"severity": "override", "limit": 719}, http.StatusOK)
+		rules := at(ward.ID)
+		if r := rules["rest"]; r.Limit != 600 || r.From != medicine.ID || !r.Locked {
+			t.Errorf("rest at Ward 5 = %+v, want 10 hours locked at Medicine", r)
+		}
+		if r := rules["duty"]; r.Limit != 719 || r.Severity != "override" || r.From != ward.ID {
+			t.Errorf("duty at Ward 5 = %+v, want 11 h 59 min set there", r)
+		}
+		if r := at(medicine.ID)["duty"]; r.Limit != 1440 {
+			t.Errorf("duty at Medicine = %+v, want the Medicine default of 24 hours", r)
+		}
 		mark(t, "rules")
 	})
 
```

```sh
go test -run TestAC07AnOrgAdminCompletesTheSetupChecklist ./cmd/vein-api
```

Expected: after Tasks 1 to 8 it passes, `AC-07/AC-43/AC-44/the_rules_step` among its
subtests. Against the tree before this plan it fails at its first rules
request: `PUT /api/v1/rules/<track>/defaults = 404`.

- [ ] **Step 2: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...
```

Then in `src/web`:

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm check:api
```

Expected: every command exits 0.

- [ ] **Step 3: Commit**

```sh
git add src/server/cmd/vein-api/setup_journey_test.go
git commit -m "<ticket> test: set rules in the setup journey"
```

---

## Spec coverage

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-41 Severities | Each severity's effect on a report: Block stops request and approval, Override needs an override to approve, Warn only warns, Off is not checked (Task 2). Each severity can be set (Tasks 4, 6, 8). | `TestAC41Severities` | **Plan 8:** refusing the request, pick and approval on `CanRequest` and `CanApprove`, and showing the icons of AC-29 and the warning to the holder and approver |
| AC-42 When rules run | The taker's whole published schedule after the trade, in every unit; the holder's trade quota; every result records rule, limit and actual (Tasks 2, 5). | `TestAC42RulesRunOnTheTakersWholeScheduleAfterTheTrade`, `TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule` | **Plan 8:** calling `rules.Check` when a person browses, requests, picks or approves, and adding approved and pending trades to the schedule |
| AC-43 Settings resolution | Nearest wins, locks, the stricter of shift's unit and home unit (Task 3); stored (Task 4); applied to a trade (Task 5); set, locked and cleared over the API and in the browser (Tasks 6 to 9). | `TestAC43TheNearestSettingWinsUnlessAnAncestorLockedIt`, `TestAC43TheStricterValueApplies`, `TestAC43RuleSettingsAreStoredInheritedAndLocked`, `TestAC43ASettingIsValidated`, `TestAC43AnOrgAdminSetsLocksAndClearsRules`, `AC-43` subtests of `TestAC42ATradeIsCheckedOnTheTakersPublishedSchedule`, `AC-43` Vitest tests, the journey's `AC-07/AC-43/AC-44` step | None |
| AC-44 M1 rules and defaults | Every rule of the table, with both columns' defaults and severities (Task 2); a track's profile (Task 4); shown and switched (Tasks 6, 7, 9). The deferred rules are not built. | `TestAC44TheDefaultsOfANewOrganisation`, `TestAC44ATrackStartsFromItsDefaults`, `TestAC44TheRulesShowTheDefaults`, `AC-44` Vitest tests | None |
| AC-45 Measurement | Rest, continuous duty under 1 hour's gap, every rolling 168-hour window, calendar days with any shift time (Task 1); quotas by the calendar month of the shift's date; the trade quota counting a given number of trades given and taken (Task 2). | `TestAC45RestAndContinuousDuty`, `TestAC45AnySevenDaysIsEveryRolling168HourWindow`, `TestAC45ConsecutiveDaysCountCalendarDaysWithShiftTime` | **Plan 8:** counting approved and pending trades, given and taken, into `Request.TakerTrades` and `HolderTrades`, and pending trades into the schedule |
| AC-46 Exact limits | 11h00 passes and 10h59 fails, and every other check at its limit and one either side (Tasks 1, 2). | `TestAC46RestIsMeasuredToTheMinute`, `TestAC46EveryRuleAtItsExactLimit` | None |

Also proved along the way, though other plans own these ACs:
- AC-07: the rules step sets rules (Tasks 7 to 9).
- AC-06: rules are managed only where the admin holds `org.manage`, and a
  track's defaults only at the root (`TestAC06RulesAreManagedWhereTheyApply`).
- AC-50: each change is audited once, with before and after.
- AC-58: another organisation's rule settings, shifts and people are not
  found (`TestAC58AnotherOrganisationsRuleSettingsAreNotFound`,
  `TestAC58ACheckFindsNoOtherOrganisationsShiftOrPerson`,
  `TestAC58AnotherOrganisationsRulesAreNotFound`), and `rule_settings`
  has the tenant policy.

## Not in this plan

- **Plan 8 (trading):** calling `rules.Check` at browse, request, pick and
  approval; counting trades and pending trades; the overrides of AC-37;
  showing the results and AC-29's icons; the reason prompt on release
  (`reason`) and the on-top field (`on_top`); AC-59's response times
  over a ward's month of checks, which may need `Check` to load a month's
  rows once for many shifts; AC-40's reassignment inside the cutoff.
- **Deferred beyond M1 by AC-44:** consecutive streaks of selected shift
  types, rest after a night block, forbidden sequences, shift debt
  (ค้างเวร), a freeze window after publishing, and exemptions by age or
  pregnancy.
- **Left out, not needed by an AC:**
  - a cutoff per unit or per track (D6);
  - notifying anyone of a rule change;
  - a history view of a unit's rules: the audit log has it (D13);
  - checking a roster against the rules when it is published.

## Open questions

Recommended answers are the decisions above. No question needs an outside
account, a cost or a supplier; each asks the product owner to confirm how
this plan reads the story.

1. **How does a track pick Nursing's or Medicine's defaults?** AC-44 gives two columns, not the choice. Recommended: a per-track setting, `tracks.rule_defaults`, Nursing unless an Org Admin of the root switches it on the rules screen (D2). Alternative: a per-unit choice, which would need its own inheritance.
2. **What does "ชบ ≤ 2" count?** Recommended: days in a calendar month with both a ช and a บ shift, a double shift, at most 2. The rule holds lines of codes and a most days a month, so "ด ≤ 8" is one more line (D3). If it means at most 2 shifts of either type, the default becomes two lines, ช ≤ 2 and บ ≤ 2, with no change of code.
3. **What is the stricter value?** Recommended: severity and limit each on its own, so an 11-hour Warn and a 10-hour Block give an 11-hour Block (D4). Alternative: the whole setting that gives the worse outcome for this trade, which can be laxer on one part.
4. **Do the quota rules run for the holder only as the trade quota?** Recommended: yes. Giving a shift away cannot raise the holder's shift-type count, rest, duty, hours or days (D10).
5. **Is a trade exactly at the cutoff allowed?** Recommended: no. With a 24-hour cutoff, a trade needs more than 24 hours before the shift starts (D6).
6. **Does a schedule that already breaks a rule fail every trade?** Recommended: no. A check fails only where the trade adds to it, so a roster published with a violation does not block the month's trades (D8).
7. **Do Draft shifts count in the taker's schedule?** Recommended: no, only published ones. Plan 8 adds approved and pending trades (D9).
8. **The bounds of each value.** Recommended: rest and duty 1 minute to 48 hours; the 7-day maximum up to 168 hours; days in a row 1 to 31; 0 to 100 trades a month, where 0 forbids trading; the type quota 1 to 10 lines of 1 to 4 codes and 0 to 31 days (D16).
9. **"7 (6 for private hospitals)" for days in a row.** Recommended: AC-44's 7 for every organisation. A private hospital sets 6 at its root, since nothing in Vein says a hospital is private (D17).
10. **VEIN-040's read-only rules tests.** Recommended: replace them. Its developer and QA tests check that nothing on the rules page can edit; Plan 3 made the step read-only only until Plan 7 (D15). Tasks 7 and 8 check the same defaults and the editing.

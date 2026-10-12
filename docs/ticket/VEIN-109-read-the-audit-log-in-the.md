---
id: VEIN-109
title: Read the audit log in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 11)
acs: [AC-50]
deferred: []
depends_on: [VEIN-108]
status: done
---

# VEIN-109 — Read the audit log in the browser

## Goal

**`/audit`** (`AuditScreen`, D9, D15): the events the reader may read, newest first, each with when, where, who (a person by their name as it was, Vein, or the operator), the action, its target and each field from its value before to after, an override's reason among them. The reader narrows to a unit, a range of days and an action, kept in the URL, and pages back with Older events. Someone without `audit.view` is told so, and the API is not asked.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-50 | Task 11 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 11.



- **Carried from the user via the UI thread (PR #7):** the hospital's CI colours must be swappable in one place through Tailwind primary/secondary token scales. Do not use raw palette classes such as slate or teal on new screens. If PR #7's theme tokens and shared components (Button, Card, MenuLink, Notice) are on this branch when the ticket starts, use them. If not, use only the semantic token classes that globals.css already defines, and note every raw colour you could not avoid, so the PR #7 merge can map it. Do not restyle globals.css or the staff dashboard.
  - **Refinement (PR #7's final shape):** the palette scales (primary-50…950, secondary-*, neutral-*) live only in globals.css. Components use role classes only, such as `bg-primary`, `bg-secondary`, `bg-accent`, `text-muted-foreground` and `border-input`, never numbered palette steps. The old bordered button is the `outline` variant, and `secondary` is a filled button. On PR #7's branch, `pnpm build` runs `pnpm check:theme`, a WCAG AA check of colour pairs. The repo skill on that branch explains the setup.

## Implementation

### Round 1

The audit log page `/audit` is built and committed, and every web check passed. Nothing is pushed.

**Commits:** `de49ba4` VEIN-109 feat: read the audit log in the browser

**Files:**
- /home/user/Vein/src/web/app/(member)/audit/page.tsx (new)
- /home/user/Vein/src/web/src/api/audit.ts (new)
- /home/user/Vein/src/web/src/screens/AuditScreen.tsx (new)
- /home/user/Vein/src/web/src/screens/AuditScreen.test.tsx (new)
- /home/user/Vein/src/web/src/i18n/en.json, /home/user/Vein/src/web/src/i18n/th.json (`audit.*` keys added)
- /home/user/Vein/src/web/e2e/phone.spec.ts (the `/audit` phone check and its mocks)

**Checks** (all run in `src/web` this round):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0, 860 of 860 passed. That includes 7 AC-50 tests in `AuditScreen.test.tsx`.
- `pnpm build` → exit 0, and the route list includes `/audit`.
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 44 passed. That includes "AC-12 the audit log fits a 360 px phone in Thai (AC-50)".
- Go checks were not run: `openapi.json` did not change, so `pnpm gen:api` was not needed either.

**Plan deviations:**
- **API shape:** I re-checked the plan against the current `openapi.json` and the generated client after VEIN-104. They match: query params `unit`, `from`, `to`, `action`, `before`, and a response of `{events, more}`. Empty values are left out of the query, so the API defaults each date bound on its own. A `before` the reader cannot see comes back as an empty page; the screen then shows "No events in this range." with a "Newest events" button.
  - I dropped the plan's unused `enabled` parameter from `useAuditEvents`. The hook only runs inside the reader-only `Log` component, which is how "the API is not asked" is kept.
- **URL state:** filters and paging go through the app's existing `useQueryParams` (no nuqs), and the page wraps the screen in `<Suspense>` as `/roster` does.
- **Colours:** new code uses role classes only (`border-input bg-background`, `border-primary bg-primary text-primary-foreground`, `text-muted-foreground`, `divide-border`) instead of the plan's `slate-*` classes.
  - Two existing pieces I reuse still carry raw palette classes, for the PR #7 merge to map: `UnitSelect`'s `border-slate-400` and `ErrorMessage`'s `text-red-700`.
  - `globals.css` holds only `@import 'tailwindcss'`, so these role classes render with no colour until PR #7's tokens land. `AccountScreen` is in the same position.
  - `globals.css` and the staff dashboard are untouched.
- **Additions beyond the plan:**
  - An `audit.events` key, used as the list's `aria-label`.
  - Long text wraps (`break-words`/`break-all`) so long Thai names fit 360 px.
  - The before→after display moved into a small `change()` helper.
- **Extra and stronger tests:**
  - A test for the server-operator actor and a field that was cleared ("Ann →").
  - The URL-filter test also checks the query string of the last API call.
  - The paging test also goes back with "Newest events".
  - The refused-range test checks that the alert names the 42-day limit.
- **E2E:** `open()` in `phone.spec.ts` now takes optional extra mocks. The session mock moved into a `signedIn` constant so the audit test can add an `audit.view` grant without a type cast. The audit test mocks `GET /api/v1/audit-events` and walks from the dashboard's Thai "บันทึกการตรวจสอบ" link to `/audit`. No QA test file was changed, so there is no held diff.

**Not done:** None. The uncommitted change to `docs/ticket/VEIN-109-read-the-audit-log-in-the.md` was already there and was left alone.


### Round 2

I fixed all 4 blocking items and all 4 ride-along items. Every web check passed, and QA's test file is unchanged. I made one judgement call on blocking item 3 (Review 3): the organisation failure gets a status note on the screen, not a second alert. See Plan deviations.

**Commits:** `46775a3` VEIN-109 fix: audit filter follows the URL, applies whole, shows every error and keeps focus on paging

**Files:**
- /home/user/Vein/src/web/src/screens/AuditScreen.tsx
- /home/user/Vein/src/web/src/api/audit.ts
- /home/user/Vein/src/web/src/i18n/en.json
- /home/user/Vein/src/web/src/i18n/th.json
- /home/user/Vein/src/web/src/screens/AuditScreen.test.tsx (10 new AC-50 tests, in a new describe block "AC-50 the audit log filter, errors and paging")

**Checks:** all ran in src/web this round, as one `&&` chain, which exited 0:
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0, 877 of 877 passed in 60 files, QA's 7 among them.
- `pnpm build` → exit 0, and the route list includes `/audit`.
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0, 44 passed.
- The 10 new tests all failed before the code change, for the expected reasons. Two org tests at first failed only because the 500 replies were being retried; the test now uses 403.

**Feedback addressed:**
- **Blocking 1 (Review 1), form not re-synced and bad dates sent** → the form is re-seeded from the URL whenever unit, from, to, action or before change. This is done during render, not in an effect. A date that fails `isDate` is neither sent nor shown in the form.
  - Tests: "the form shows the URL's filter again after Newest events" and "a date the URL gets wrong is not sent, and the form leaves it out".
- **Blocking 2 (Review 2), unit applied on its own** → the unit is now part of the form. Show applies unit, days and action together and resets the cursor; changing the unit alone does not touch the URL or the API.
  - Test: "the unit applies with the days and the action on Show, from the newest events".
- **Blocking 3 (Review 3), one error at a time** → the units error and the events error now show as separate alerts.
  - For a failed organisation read, the screen shows a `role="status"` note: "The hospital's time zone could not be read, so times are shown as the server sent them." The same note shows if the organisation's time zone is not valid.
  - Tests: "says when the organisation cannot be read, and still shows the events" and "shows every error at once".
- **Blocking 4 (Review 5), focus lost while a page loads** → `useAuditEvents` keeps the previous page (`keepPreviousData`) only when the filter is the same, so a new filter starts empty.
  - The list, the paging buttons and a loading status stay on screen while the next page loads.
  - The list and paging buttons now sit inside a focusable `<section aria-label="Events found">`. Older events and Newest events move focus there, so focus survives even when a button disappears.
  - Test: "keeps the page and the focus while older events load". It holds the older page's reply open and checks focus and the old content during the wait, after the empty page arrives, and after Newest events.
- **Review 6, From after To** → caught on Show: the screen shows an alert and neither changes the URL nor asks the API. A backwards range in the URL also shows the alert, and the query is turned off. To do that I added an `enabled` argument to `useAuditEvents`.
  - Tests: "a From day after the To day is refused before the API is asked" and "a backwards range in the URL is not sent".
- **Review 7, No events not announced** → "No events" is now `role="status"`. Test: "says there are no events as a status".
- **Review 8, raw field names** → field names are looked up as `audit.field.<key>` in both languages. Keys without an entry show raw. The list covers the before/after keys I found in src/server, plus `holder` and `unit`.
  - The `listing` placeholder is now `audit.actionExample` in both language files.
  - Test (in Thai): "names the fields it knows in the reader's language, and others as sent".
- **Review 9, own `t` type and dead fallback** → `actorName` takes the shared `TFunction` from i18next. The `list[...]?.id ?? ''` fallback is replaced by a guard on the last event.

**Plan deviations:**
- **Organisation error (Review 3):** `Frame` already shows an alert when the organisation read fails ("org.unavailable"; for not_found it hides the page). A second `ErrorMessage` for the same failure would repeat that alert, so the screen adds the time-zone note instead. If the orchestrator wants a literal second alert, it is a one-line change.
- **English field labels are lowercase** ("holder", "override", "reason", "status"). QA's test "a field the event set shows its new value" uses `getByText('status')`, which matches exactly, so a capitalised "Status" would break it without touching QA's file. Thai labels are full Thai words.
- **New i18n keys:** `audit.backwards`, `audit.rawTimes`, `audit.found` and `audit.actionExample`, plus the `audit.field.*` set.
- **Colours:** the new alert uses the role class `text-destructive`. No palette classes were added. The raw classes in `UnitSelect` (`border-slate-400`) and `ErrorMessage` (`text-red-700`) are still there, as noted in round 1.
- No packages were added; filter and paging state still go through `useQueryParams`.

**Not done:** None. No QA file needed a change, so there is no held diff. The uncommitted change to docs/ticket/VEIN-109-read-the-audit-log-in-the.md was already there and I left it alone. Nothing was pushed.

## QA

### Round 1

**Verdict:** PASS

**Commands** (the first seven ran in /home/user/Vein/src/web):
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0. All 867 of 867 tests passed, with 0 pending and 0 todo.
- `pnpm build` → exit 0
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → exit 0. 44 passed, with 0 skipped, 0 flaky and 0 unexpected.
- From the repo root, `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --results src/web/test-results/playwright.json --ticket VEIN-109 --check` → exit 0. Postgres at 127.0.0.1:55432 was already accepting connections.

**Tests added:** 7 tests in /home/user/Vein/src/web/src/screens/AuditScreen.acceptance.test.tsx, commit `fc188ea` ("VEIN-109 test: acceptance tests for AC-50"), not pushed. The uncommitted change to docs/ticket/VEIN-109 was left alone.
- `AC-50/shows events in the order the API gives, newest first, each with its target`
- `AC-50/a person is named as they were when they acted, not as now`
- `AC-50/a field the event set shows its new value`
- `AC-50/a filter opened from the URL asks the API for it and fills the form`
- `AC-50/Older events asks for the page before the last event, keeps the filter, and shows it`
- `AC-50/changing the filter starts again from the newest events`
- `AC-50/without audit.view in any unit, a grant of something else does not open the log`

| AC | Behaviour | Tests | Result |
|---|---|---|---|
| AC-50 | Newest first, in the API's order; each event shows its target label | QA: `shows events in the order ... newest first, each with its target` | pass |
| AC-50 | When and where shown as org-zone time · unit name | Dev: `shows who did what, when, and what changed...`; QA: order test, which checks both rows | pass |
| AC-50 | Who: a person by their name as it was (the event's name, not the reader's current name), Vein, or the server operator | Dev: `shows who did what...` (Pim, Vein), `names the server operator, and a field an event cleared`; QA: `a person is named as they were...` | pass |
| AC-50 | Action and before→after for each field (changed, cleared, newly set), an override's reason among them | Dev: `Ann → Cat`, `short-staffed`, `Ann →`; QA: `24 → 48`, `a field the event set shows its new value` | pass |
| AC-50 | Unit, day range and action filters kept in the URL and sent to the API | Dev: `narrows to a unit, days and an action, in the URL`; QA: `a filter opened from the URL asks the API for it and fills the form`, `changing the filter starts again from the newest events` | pass |
| AC-50 | Older events asks for the page before the last event, keeps the filter, shows the older events, and disappears on the last page; Newest events goes back | Dev: `reads older events a page at a time`; QA: `Older events asks for the page before the last event...` | pass |
| AC-50 | A refused range is explained (at most 42 days) | Dev: `says why a range is refused` | pass |
| AC-50 | No audit.view: the reader is told so and the API is not asked, even with another grant and a unit in the URL | Dev: `tells someone without audit.view, and asks the API nothing`; QA: `without audit.view in any unit...` | pass |
| AC-50 | The dashboard links to /audit; the page fits a 360 px phone in Thai | Dev: `the dashboard leads a reader to the audit log`; e2e `AC-12 the audit log fits a 360 px phone in Thai (AC-50)` | pass |

The story's rule that Org Admins see every event and approvers only their scope is enforced on the server. The coverage script counts it under other AC-50 tickets (VEIN-104 and others). The browser screen only shows what the API returns.

**Regressions:** None

**Coverage check:** `Check: PASS`. The AC-50 row reads "145 pass | pass", and the summary is pass 1, partial 0, fail 0, skipped 0, missing 0.

**Line coverage:** not measured. The web suites were run as instructed, without a coverage flag, and no Go code changed.

**Not blocking:** none of these is a defect.
- The screen relies on the API for newest-first order and does not sort events itself. My test proves the screen keeps the API's order.
- The developer noted that two reused components still use raw palette classes: `UnitSelect` uses `border-slate-400` and `ErrorMessage` uses `text-red-700`. These are for the PR #7 merge to map.


## Feedback

### Round 1

QA verdict: PASS. `fc188ea` adds 7 acceptance tests in `AuditScreen.acceptance.test.tsx`. All 44 e2e checks pass. The code review found 10 items: 4 block this ticket, 4 ride along and 2 are not taken.

**Blocking**
1. Review 1: the filter form is seeded from the URL once and never re-synced, so after "Newest events", a unit change or a URL change the form can show one filter while the API is asked another. A malformed `?from=` goes to the API as is. Re-seed the draft when the URL's from, to or action change, and send only dates that pass `isDate`. Test both.
2. Review 2: changing the unit applies at once but leaves the unsaved draft dates unapplied, so the screen is half-applied. Make the unit part of the form and apply everything on Show, keeping the cursor reset. Test it.
3. Review 3: only one error shows at a time, and a failed organisation read leaves times as raw ISO strings with no word. Show the organisation and unit errors as well as the events error, and test the organisation-failure path.
4. Review 5: while a page loads the list and paging buttons unmount, so keyboard focus drops to the page body after "Older events". Keep the previous page shown while the next one loads, or move focus to the list after a page change, and test it.

**Ride along**
- Review 6: catch `from` later than `to` on the client before asking the API.
- Review 7: put `role="status"` on the "No events" line.
- Review 8: translate the known change field names (holder, override, reason and the others the API sends) through `t` in both languages, keeping unknown keys raw; move the `listing` placeholder into the i18n files.
- Review 9: use the shared `TFunction` type and drop the unreachable `?? ''`.

**Not taken**
- Review 4: the server orders by occurred_at and id, descending, and the cursor compares that pair (internal/audit/list.go:83-87), so equal timestamps neither repeat nor go missing. Page replacement with "Newest events" is the plan's design.
- Review 10: the cursor-reset and paging tests it asks for are QA's `changing the filter starts again from the newest events` and `Older events asks for the page before the last event`.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's file passes unchanged, so QA was not re-run. The orchestrator checked commit `46775a3`:
- `pnpm format:check`, `lint`, `typecheck`, `check:api` and `test:json` passed in src/web.
- The developer's `pnpm build` and all 44 e2e checks passed on the committed tree.
- The VEIN-109 coverage check passes with the vitest and Playwright results.

For the story review:
- A failed organisation read keeps the frame's existing alert and adds a status note that times are shown as the server sent them, rather than a second alert.
- English change-field labels are lowercase ("holder", "status"); Thai labels are full words.
- The audit screen's role classes have no CSS on this branch until PR #7's theme lands.

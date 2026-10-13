# Vein M1 Plan 9 — Notifications, Audit, Export and PDPA Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-097. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stage 2's last pieces, ready for the pilot. After this plan:
- every notice Vein gives in the app also reaches the person's linked
  LINE, through their hospital's own LINE Official Account, in the
  hospital's language, with a link to the vein (AC-47); a person without
  LINE keeps them in the app (AC-10);
- a withdrawn request and an override stay in the app and the audit log,
  never in LINE (AC-48);
- 12 hours before a listing's cutoff, whoever its trade waits on is
  reminded, once (AC-47);
- a person who opts in gets one digest a day, at 18:00 or the time they
  choose, of the new open shifts they can request (AC-49);
- Org Admins read the whole audit log, and approvers the events of their
  scope, in the browser (AC-50);
- a Roster Manager downloads a published month as an Excel file, each
  shift with who holds it after every approved trade (AC-51);
- a person downloads their data; someone who manages people exports it
  for them, and erases it once they have left, the audit log keeping
  their name; Vein anonymises staff deactivated a year ago by itself, and
  the audit log is kept whole (AC-61);
- the runbook says how the pilot turns LINE on and takes PDPA requests,
  every step **(human)**.

**Architecture:**
- **The outbox is the notices themselves.** Migration 0021 gives
  `notifications` a push state; every notice LINE carries is queued as it
  is made, in the same transaction as the change it reports.
- **One seam to LINE:** `line.Messenger`, with `line.MessagingClient` for
  LINE's push API and `linetest.Messenger` for every test. Nothing in the
  tests, nor a server without `VEIN_LINE_PUSH=on`, can reach LINE.
- **`internal/notify`**, a loop in `vein-api serve` beside Plan 8's sweep:
  each round finds the organisations with work through one reviewed
  `SECURITY DEFINER` function, then, per organisation, gives the reminders
  (`trade.RemindDue`) and digests (`trade.DigestDue`) due, and pushes what
  waits (`notify.PushOrg`): claim, push outside any transaction, record.
- **`audit.List`** and `GET /api/v1/audit-events` read the log Plans 2 to 8
  wrote, in the reader's scope.
- **`internal/rosterexport`** writes the month with `excelize`, already a
  dependency.
- **`internal/pdpa`** exports, erases and anonymises, over migration 0022's
  `deactivated_at` and `erased_at`; a second loop in `serve` anonymises.
- **The web app** adds `/account` and `/audit`, the roster's export, the
  people panel's data section, two notice kinds' texts, and two links on
  the dashboard.

**Tech stack:** as Plan 8: Go 1.25, pgx v5, PostgreSQL 16 or newer;
Next.js 16 static export, React 19, TanStack Query, react-i18next, Vitest.
**No Go or npm package is added**; `go.mod`, `go.sum` and
`pnpm-lock.yaml` do not change. The Excel export uses
`github.com/xuri/excelize/v2` v2.11.0, which `go.mod` has had since Plan 3.

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-47 to AC-51, AC-61; AC-08 to AC-11 and AC-58 for context).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md),
  row 9.
- Plan 8, whose notices this plan sends and whose sweep its loops follow
  (D9, D10, "Not in this plan"):
  [`2026-10-10-vein-m1-plan-8-trading.md`](2026-10-10-vein-m1-plan-8-trading.md).
- Plan 6's "Not in this plan" and its go-live runbook (`src/deploy/README.md`).
- `src/server/README.md`: the commands, the settings and the tenancy rules.
- Standards: `.claude/skills/go-standards/SKILL.md`,
  `.claude/skills/sql-standards/SKILL.md`, and the web standards that
  `AGENTS.md` names for `.ts` and `.tsx` files.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says.
- A test that proves an AC carries its id: `TestAC47…`, a subtest
  `AC-47/…`, or a Vitest `describe` or `it` starting `AC-47`.
- Every tenant table follows the README's tenancy rules;
  `TestAC58EveryTableHasTheTenantPolicy` guards it. A `SECURITY DEFINER`
  function is listed in `reviewedDefiners` (`internal/db/db_test.go`) and
  returns no set. A trigger function pins `search_path`.
- Migrations are forward-only, and each is pinned by its SHA-256 in
  `internal/db/migration_pins_test.go`.
- Every route is in `routes.go` and `openapi.json`
  (`TestRoutesMatchTheContract`). Every permitted route has a case in
  `TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403` and calls
  `authorize`. Every error code has a text in `th.json` and `en.json`
  (`TestEveryErrorCodeHasATextInBothLanguages`).
- `openapi.json` is formatted by hand, not by Prettier: keep the diffs'
  layout. A task that changes it runs `pnpm gen:api` and commits
  `src/web/src/api/schema.ts` with it, so `pnpm check:api` passes after
  every task. The generated file is not printed here.
- **Nothing here touches a real outside account.** Tests send to LINE only
  through `linetest.Messenger` or an `httptest` server; LINE channel
  values in tests are made up in LINE's formats. Every step that needs the
  hospital's LINE account, the server's settings or AWS is in Task 14,
  marked **(human)**.
- The web app does not restyle `src/web/app/globals.css` or the staff
  dashboard: new screens use the existing primitives and plain classes, so
  they can take PR #7's `Button`, `Card`, `MenuLink` and `Notice` once it
  merges (D15). The dashboard gains two links in its existing link style.
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was written and run in a
throwaway clone of the repository at VEIN-097's state (commit `6d52adc`),
task by task, on PostgreSQL 16 in a scratch database, then replayed task
by task in a second worktree with a fresh database for each run.

- **Red:** each task's tests, put on the tree before the task, fail as its
  Step 2 says (Tasks 1 to 12; the output is quoted from that replay). Task
  13's journey passes at once, since it proves Tasks 1 to 9 together.
- **Green:** after each task, `gofmt`, `go vet ./...` and the touched
  packages' tests pass, and for a task that touches `src/web` or the
  contract, `pnpm format:check`, `lint`, `typecheck`, `check:api` and the
  Vitest suite. After Task 14, `go test ./...` passed whole in the first clone, and the web
  suite runs 60 files and 848 tests; `pnpm build` lists `/account` and
  `/audit`.
- **Two failures seen in the replay are not this plan's:**
  - `TestAC60QA068TheReleaseArchive` failed in the second worktree only,
    where `node_modules` is a symbolic link that pnpm refuses to replace
    without a terminal (`ERR_PNPM_ABORTED_REMOVE_MODULES_DIR_NO_TTY`); in
    the first clone `go test ./cmd/vein-api` passes after Task 13;
  - `TestAC21Migration0017AuditTargetsIndex` case 3 sometimes fails when
    `./internal/db` runs at the same time as other packages against one
    database: the planner picks `audit_events_time` over
    `audit_events_target`. It fails the same way at VEIN-097 (`6d52adc`)
    without this plan, and passes alone; see open question 10.
- **No package added:** `go.mod`, `go.sum`, `package.json` and
  `pnpm-lock.yaml` do not change. The Excel export uses `excelize` v2.11.0,
  already a dependency.
- **Unverified:**
  - pushing to LINE's real Messaging API: every test uses
    `linetest.Messenger` or an `httptest` server shaped like LINE's
    documented `POST /v2/bot/message/push`; nothing called LINE;
  - the new screens in a real browser: Vitest with jsdom only;
  - adopting PR #7's components (D15): not written;
  - the runbook's **(human)** steps in Task 14: never run.

---

## Decisions

Under the gate waiver of 2026-10-04, the orchestrator adopts the
recommended answer of each decision and records it. Two need the product
owner or the hospital before the pilot turns LINE on (open questions 1 and
2); no task waits on them, since the code ships with LINE pushes off.

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where do notices wait for LINE? | **In `notifications` itself (migration 0021): `push_state`, `push_tries`, `push_after`, `pushed_at`.** A notice LINE carries is queued `pending` in the transaction that makes it. A notice from before the migration is `none` and is never sent. | No second table to keep in step; a rolled-back change queues nothing; deploying sends nothing old. |
| D2 | What does LINE carry (AC-47, AC-48)? | **Every kind of notice but `trade.withdrawn` and `shift.flagged`**, which `notifications_in_app_only` keeps in the app. An override is not a notice of its own: the approval's LINE message does not name it, and it shows in the vein's history and the audit log. | AC-48: "a request is withdrawn or an override is used … in-app and in the audit log only". A flag is a Roster Manager's to-do, not an event of AC-47's table. |
| D3 | Which LINE account sends? | **The organisation's own Official Account, with the Messaging API channel access token its Org Admin saved (AC-08).** An organisation without a channel has its notices settled `no_channel`; they stay in the app. The server's own LINE Login channel (`VEIN_LINE_CHANNEL_ID`) has no messaging token and never sends. | Each hospital's staff follow their hospital's account; a message from Vein's own account would be a stranger's. |
| D4 | How is a notice pushed? | **Claim a batch in one short transaction (`sending`, `FOR UPDATE SKIP LOCKED`), push outside any transaction, then record each result in its own.** The notice's ID is LINE's `X-Line-Retry-Key`, so a push sent twice is delivered once. 429, 5xx and network errors are tried again after 1, 5, 15 and 60 minutes, at most 5 tries; any other refusal fails at once; a notice older than a day is never sent. | No transaction waits on LINE; a crashed round loses nothing (a claim is retaken after 5 minutes) and doubles nothing. |
| D5 | What does a message say? | **The notice's words in the organisation's default language, the shift's code, date (Buddhist era in Thai) and unit, and a link to `https://<slug>.<base domain>/shifts/detail?id=…`** (a roster's notice: its month's roster). A rejection's reason goes to the taker alone, as in the app. At most 5,000 characters. | AC-47 "with a link to the vein detail"; AC-11. A person's own language is not stored (open question 7). |
| D6 | How is sending switched on? | **`VEIN_LINE_PUSH=on`; off unless set.** The loop runs every `VEIN_NOTIFY_INTERVAL` (30 s; 0 turns it off). Off, notices wait in the app and are never sent once a day old. | No test, development server or replayed database can message real people. Turning it on is the pilot's **(human)** step. |
| D7 | Who is reminded 12 hours before the cutoff (AC-47)? | **Whoever the trade waits on, once per listing (`listings.reminded_at`), when the cutoff is 12 hours away or less and not yet reached, for published rosters only:** an open release with an active request, its holder (to pick); a pending release, its routed approvers; an open vacancy with an active request, its requesters' routed approvers. A listing with no request waits on no one. | AC-47's row "12 hours before the cutoff, action still pending: the holder or the routed approvers". |
| D8 | What is the daily digest (AC-49)? | **An opt-in (`digest_subscriptions`) at a local time, 18:00 by default. Once per local day, at or after that time, one notice listing the open shifts the person can request now (Open for me's requestable ones, six weeks ahead) that were listed since their last digest or opt-in.** Nothing new, no message. It names at most 10 shifts and counts them all; it is a notice in the app too. Changing the time keeps what the last digest covered. | AC-49: "one message listing new listings and vacancies they can book". The app copy keeps AC-10 for a person without LINE. |
| D9 | Who reads which audit events (AC-50)? | **`GET /api/v1/audit-events` under `audit.view`: the events scoped to the units where the reader holds it and the units below; the organisation-wide ones (scoped to the root, or to none) only to a holder at the root.** An Org Admin holds it at the root and reads all. 7 days by default, at most 42, an action or its family, 50 a page. | AC-50: "Org Admins see all events; approvers see events in their scope". The bounds match the listing views'. |
| D10 | What is the Excel export (AC-51)? | **`GET /api/v1/units/{id}/rosters/{month}/export` under `roster.manage`, for a published month only (409 otherwise): one line per shift with its holder after every approved trade, the person the roster gave it to, and whether it was traded,** in Thai or English, as the template's base64 body. Written with `excelize`, already a dependency. | AC-51 as written. No package is needed, so none is added. |
| D11 | What is "exported" under PDPA (AC-61)? | **JSON of everything Vein holds about the person: their row, units, roles, LINE link, digest, shifts, listings, requests, notices and the audit events they made; no password hash, code or session.** The person downloads their own (`GET /api/v1/my-data`); someone with `people.manage` at their home unit exports it for them, which the audit log records. | AC-61 "when they ask … it can be exported". JSON is complete and readable by any tool. |
| D12 | What does an erasure delete (AC-61)? | **For an inactive person only: their password and codes, sessions, LINE link and requests, digest, roles and notices are deleted; the reasons they wrote on listings are cleared; their row is anonymised (name `(erased)`, staff ID `erased-<hex>`) and stays, so rosters, trades and decisions keep their shape; the audit log keeps the names it copied in, and records `person.erased`.** An erased person is never reactivated. | AC-61 "deleted except their name where the audit log references it". Migration 0008 planned exactly this. Deactivating first settles their trades (AC-54). |
| D13 | When are deactivated staff anonymised (AC-61)? | **A year after `persons.deactivated_at`, which a trigger keeps whatever writes `active`, by a loop in `serve` every `VEIN_ANONYMISE_INTERVAL` (an hour), as Vein.** A person inactive before migration 0022 counts from their last `person.deactivated` event, else from the migration. It finds organisations through `orgs_with_lapsed_people`, a reviewed definer. | AC-61 "after one year". Counting from the event, never earlier, anonymises no one early. |
| D14 | Are audit events ever deleted? | **No.** Nothing in this plan changes `audit_events`; the database refuses changes and deletes (migration 0008). | AC-61 "kept for the life of the contract". |
| D15 | Which components do the new screens use? | **The existing primitives and plain classes**, as Plan 8's D18. PR #7 (`Button`, `Card`, `MenuLink`, `Notice`, a theme in `globals.css`) is a draft; a later ticket adopts them. The dashboard only gains two links, in its style. | Building on an unmerged PR would block every web task; restyling is PR #7's. |
| D16 | Do LINE messages leave Thailand? | **Yes, by their nature: each pushed notice goes to LINE's platform, outside Vein's AWS Bangkok hosting.** Vein sends only the notice's words, a shift's code, date and unit, a link, and to a rejected taker the approver's reason; Vein's words name no person and no staff ID. Pushing is off until the pilot turns it on (Task 14). | Plan 6 asked this plan to say so under AC-61 and AC-62. Consent to linking LINE is AC-09's. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| Plan 8, D10 and "Not in this plan" | Send the trade notices through LINE (AC-29, AC-30, AC-31, AC-35, AC-40, AC-56 "Plan 9: LINE") | 1, 3 |
| Plan 8, "Not in this plan" | The reminder 12 hours before the cutoff; the daily digest | 4, 5 |
| Plan 8, "Not in this plan" | The trade events in the audit viewer; trades in the Excel export | 6, 7, 11, 12 |
| Plan 5, AC-10 | A notice to someone without LINE stays in the app, which prompts them to link it | 3 |
| Migration 0008 | The viewer reads the log "the way the viewer (Plan 9) reads it"; erasure "anonymises the person's row and keeps the names the audit log holds" | 6, 8 |
| Plan 6, "Not in this plan" | LINE messages, PDPA export, deletion and anonymisation; say that LINE messages leave the region | 3, 8, 9, D16 |
| Plan 6, open question 5 | Backups that hold an erased person's data | 14 |
| Plan 8's review | `trade.BackToDraft` has no caller | Open question 6 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size |
|---|---|---|---|---|
| 1 | Store the LINE outbox, reminders and digests | AC-47, AC-48, AC-49, AC-58 (AC-47, AC-49 in part → Tasks 3 to 5) | VEIN-097 | M |
| 2 | Send a text through LINE's Messaging API | AC-47 (AC-47 in part → Task 3) | Task 1 | S |
| 3 | Push notices through LINE | AC-47, AC-48, AC-10, AC-11, AC-58 (AC-47 in part: reminder → Task 4; live pushing → Task 14 **(human)**) | Task 2 | M |
| 4 | Remind 12 hours before the cutoff | AC-47 (AC-47 in part: in the browser → Task 10) | Task 3 | S |
| 5 | Send the daily digest | AC-49 (AC-49 in part: choosing it in the browser → Task 10) | Task 4 | M |
| 6 | Read the audit log in scope | AC-50 (AC-50 in part: in the browser → Task 11) | Task 5 | M |
| 7 | Export a published month to Excel | AC-51 (AC-51 in part: in the browser → Task 12) | Task 6 | S |
| 8 | Export and erase a person's data | AC-61 (AC-61 in part: anonymising → Task 9; in the browser → Tasks 10, 12; procedure → Task 14) | Task 7 | M |
| 9 | Anonymise deactivated staff after a year | AC-61 (AC-61 in part → Tasks 10, 12, 14) | Task 8 | S |
| 10 | Choose the digest and download my data in the browser | AC-47, AC-49, AC-61 (AC-61 in part: a manager's export and erasure → Task 12) | Task 9 | M |
| 11 | Read the audit log in the browser | AC-50 | Task 10 | S |
| 12 | Export the roster and a person's data, and erase, in the browser | AC-51, AC-61 (AC-61 in part: the procedure → Task 14 **(human)**) | Task 11 | S |
| 13 | Prove notifications, audit and export end to end | AC-47, AC-50, AC-51, AC-61 | Task 12 | S |
| 14 | Write the Stage 2 pilot runbook | AC-47, AC-49, AC-61 (human steps) | Task 13 | S |

The tickets run one at a time, in this order: each task's diffs apply to
the one before, Tasks 3 to 5 change the same notifier, Tasks 5 to 8 the
same contract and error list, and Tasks 5, 8 and 10 to 12 the same text
files.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/migrations/0021_notice_delivery.sql` | The outbox columns, two notice kinds, `reminded_at`, `digest_subscriptions`, `orgs_with_notice_work` | 1 |
| `src/server/internal/db/migrations/0022_pdpa.sql` | `deactivated_at` and its trigger, `erased_at`, `orgs_with_lapsed_people` | 8 |
| `src/server/internal/db/migration_pins_test.go`, `db_test.go` | Pins and the reviewed definers | 1, 8 |
| `src/server/internal/notice/notice.go`, `subscription.go` | Which notices LINE carries; digests; subscriptions | 1, 5 |
| `src/server/internal/line/messaging.go`, `linetest/linetest.go` | LINE's push API behind `Messenger`; the fake | 2 |
| `src/server/internal/notify/notify.go`, `push.go`, `text.go` | The notifier's loop, the pushes, the messages' words | 3–5 |
| `src/server/internal/trade/remind.go`, `digest.go` | Who is reminded; what a digest lists | 4, 5 |
| `src/server/internal/audit/list.go` | Reading the log in scope | 6 |
| `src/server/internal/rosterexport/export.go` | The month's workbook | 7 |
| `src/server/internal/pdpa/pdpa.go`, `anonymiser.go` | Export, erasure, anonymisation and its loop | 8, 9 |
| `src/server/internal/people/people.go`, `manage.go` | `Erased`; no reactivating an erased person | 8 |
| `src/server/internal/httpapi/digest.go`, `audit.go`, `roster_export.go`, `pdpa.go`, `notices.go`, `people.go`, `routes.go`, `errors.go`, `openapi.json` | Seven routes, their errors and contract | 5–8 |
| `src/server/internal/httpapi/vein023_acceptance_test.go` | The 403 sweep's cases for the new permitted routes | 6–8 |
| `src/server/cmd/vein-api/main.go`, `src/server/README.md` | `VEIN_NOTIFY_INTERVAL`, `VEIN_LINE_PUSH`, `VEIN_ANONYMISE_INTERVAL` | 3, 9 |
| `src/web/src/api/account.ts`, `audit.ts`, `notices.ts`, `roster.ts`, `admin.ts`, `schema.ts`; `browser.ts` | Queries, changes and downloads | 5–12 |
| `src/web/src/screens/AccountScreen.tsx`, `AuditScreen.tsx`; `app/(member)/account`, `audit` | The two new pages | 10, 11 |
| `src/web/src/components/AccountLinks.tsx`, `RosterExport.tsx`, `PersonData.tsx`, `Notices.tsx`; `screens/HomeScreen.tsx`, `RosterScreen.tsx`, `PeopleScreen.tsx` | Links, the export, the data panel, notice texts | 10, 12 |
| `src/web/src/i18n/th.json`, `en.json` | Error texts and the screens' texts | 5, 8, 10–12 |
| `src/server/cmd/vein-api/notify_journey_test.go` | The journey through the real server | 13 |
| `src/deploy/README.md`, `vein.env.example` | Stage 2's **(human)** steps | 14 |
| `*_test.go`, `*.test.tsx` | The tests | 1–13 |

---

### Task 1: Store the LINE outbox, reminders and digests (AC-47, AC-48, AC-49, AC-58)

The schema and the notice kinds every later task sends through (D1, D2, D7,
D8). Nothing is pushed yet.

- **Migration 0021** turns `notifications` into LINE's outbox: `push_state`
  (`none`, `pending`, `sending`, `sent`, `unlinked`, `no_channel`,
  `failed`), `push_tries`, `push_after`, `pushed_at`, and `payload` for a
  digest. A notice from before the migration is `none`, so deploying it
  sends nothing old. `notifications_in_app_only` refuses a withdrawal or a
  flag that waits for LINE (AC-48). Two kinds join: `trade.reminder` and
  `digest.daily`.
- `listings.reminded_at` records the one reminder (D7);
  `digest_subscriptions` is a person's opt-in, by the tenancy rules (D8).
- `orgs_with_notice_work(now)` is the notifier's one way across
  organisations, a reviewed `SECURITY DEFINER` function returning
  `uuid[]`, as `orgs_with_due_listings` (0020) is.
- **`notice`**: `Kind.ByLINE`; `About` and `RosterPublished` queue each
  notice LINE carries; `Digest` writes a digest naming at most
  `MaxDigested` (10) shifts and counting them all, and `DigestShifts`
  reads them back; `List` answers a digest's count.

**Files:**
- Create: `src/server/internal/db/migrations/0021_notice_delivery.sql`
- Modify: `src/server/internal/notice/notice.go`
- Test: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/db/db_test.go`, `src/server/internal/notice/delivery_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/db/db_test.go`:

```diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index 706d87c..b1061ec 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -140,6 +140,21 @@ var reviewedDefiners = map[string]definer{
 			"l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND " +
 			"s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= p_now ",
 		returns: "uuid[]"},
+	// The organisations with a notice to push, a listing to remind about
+	// or a digest due, for the notifier; only their IDs, in an array
+	// (migration 0021).
+	"public.orgs_with_notice_work(timestamp with time zone)": {
+		source: " SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE " +
+			"n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT " +
+			"l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN " +
+			"public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND " +
+			"s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - " +
+			"make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM " +
+			"public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL " +
+			"SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE (p_now AT TIME " +
+			"ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE " +
+			"o.time_zone)::date)) w ",
+		returns: "uuid[]"},
 }
 
 // appendOnlyTables are the tenant tables whose rows are never changed or
```

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 9325240..8d1678e 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -16,26 +16,27 @@ import (
 // from the rest with no error. A new migration adds its pin here, from
 // `shasum -a 256 internal/db/migrations/<file>`; a pin never changes.
 var migrationPins = map[string]string{
-	"0001_tenancy.sql":        "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
-	"0002_units.sql":          "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
-	"0003_tracks.sql":         "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
-	"0004_people.sql":         "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
-	"0005_harden_tenancy.sql": "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
-	"0006_org_slugs.sql":      "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
-	"0007_auth.sql":           "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
-	"0008_audit.sql":          "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
-	"0009_rbac.sql":           "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
-	"0010_line.sql":           "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
-	"0011_staff_id_case.sql":  "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
-	"0012_shift_types.sql":    "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
-	"0013_settings.sql":       "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
-	"0014_setup_steps.sql":    "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
-	"0015_rosters.sql":        "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
-	"0016_notifications.sql":  "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
-	"0017_audit_targets.sql":  "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
-	"0018_rule_settings.sql":  "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
-	"0019_trading.sql":        "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
-	"0020_trade_sweep.sql":    "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
+	"0001_tenancy.sql":         "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
+	"0002_units.sql":           "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
+	"0003_tracks.sql":          "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
+	"0004_people.sql":          "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
+	"0005_harden_tenancy.sql":  "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
+	"0006_org_slugs.sql":       "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
+	"0007_auth.sql":            "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
+	"0008_audit.sql":           "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
+	"0009_rbac.sql":            "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
+	"0010_line.sql":            "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
+	"0011_staff_id_case.sql":   "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
+	"0012_shift_types.sql":     "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
+	"0013_settings.sql":        "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
+	"0014_setup_steps.sql":     "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
+	"0015_rosters.sql":         "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
+	"0016_notifications.sql":   "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
+	"0017_audit_targets.sql":   "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
+	"0018_rule_settings.sql":   "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
+	"0019_trading.sql":         "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
+	"0020_trade_sweep.sql":     "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
+	"0021_notice_delivery.sql": "b6992cd7fcb9bf8c2625f50601b7961fcd7d6819782d82b2e825cc90a875c90c",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/notice/delivery_test.go`:

```go
package notice_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// pushStates returns how many of person personID's notices of kind are in
// each push state.
func pushStates(ctx context.Context, t *testing.T, tx pgx.Tx, personID string, kind notice.Kind) map[string]int {
	t.Helper()
	rows, err := tx.Query(ctx, "SELECT push_state, count(*)::int FROM notifications WHERE person_id = $1 AND kind = $2 GROUP BY 1",
		personID, string(kind))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			t.Fatal(err)
		}
		got[state] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

// AC-47, AC-48: LINE carries every kind of notice but a withdrawal and a
// Roster Manager's flag, which stay in the app.
func TestAC47AC48WhichNoticesLINECarries(t *testing.T) {
	for _, c := range []struct {
		kind notice.Kind
		line bool
	}{
		{notice.KindRosterPublished, true}, {notice.KindTradeRequested, true}, {notice.KindTradePicked, true},
		{notice.KindTradeApproved, true}, {notice.KindTradeRejected, true}, {notice.KindTradeDeclined, true},
		{notice.KindTradeCancelled, true}, {notice.KindTradeExpired, true}, {notice.KindTradeFYI, true},
		{notice.KindShiftReassigned, true}, {notice.KindTradeReminder, true}, {notice.KindDigest, true},
		{notice.KindTradeWithdrawn, false}, {notice.KindShiftFlagged, false},
	} {
		name := "AC-47/" + string(c.kind) + " goes through LINE"
		if !c.line {
			name = "AC-48/" + string(c.kind) + " stays in the app"
		}
		t.Run(name, func(t *testing.T) {
			if got := c.kind.ByLINE(); got != c.line {
				t.Errorf("ByLINE = %v, want %v", got, c.line)
			}
		})
	}
}

// AC-47, AC-48: a notice LINE carries waits to be pushed; a withdrawal
// does not, and the database refuses one that would.
func TestAC48AWithdrawalIsNeverQueuedForLINE(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		for _, k := range []notice.Kind{notice.KindTradeRequested, notice.KindTradeWithdrawn} {
			if _, err := notice.About(ctx, tx, k, shift, []string{f.ann.ID}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := notice.RosterPublished(ctx, tx, f.roster.ID); err != nil {
			t.Fatal(err)
		}
		t.Run("AC-47/a request waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindTradeRequested); got["pending"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one pending", got)
			}
		})
		t.Run("AC-47/a published roster waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindRosterPublished); got["pending"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one pending", got)
			}
		})
		t.Run("AC-48/a withdrawal stays in the app", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindTradeWithdrawn); got["none"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one in-app only", got)
			}
		})
		return nil
	})
	t.Run("AC-48/the database refuses a withdrawal queued for LINE", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, push_state) VALUES ($1, 'trade.withdrawn', 'pending')`,
				f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "notifications_in_app_only") {
			t.Errorf("err = %v, want notifications_in_app_only", err)
		}
	})
}

// AC-49: a digest names its first MaxDigested listings' shifts and counts
// them all; it is given only to an active person, and only with something
// to list.
func TestAC49ADigestNamesTheFirstShiftsAndCountsThemAll(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		ids := make([]string, notice.MaxDigested+2)
		for i := range ids {
			ids[i] = shift
		}
		given, err := notice.Digest(ctx, tx, f.ann.ID, ids)
		if err != nil || !given {
			t.Fatalf("Digest = %v, %v; want given", given, err)
		}
		list, unread, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil || unread != 1 || len(list) != 1 {
			t.Fatalf("List = %+v, %d, %v", list, unread, err)
		}
		n := list[0]
		t.Run("AC-49/it counts every listing", func(t *testing.T) {
			if n.Kind != notice.KindDigest || n.Count != notice.MaxDigested+2 || n.ShiftID != "" {
				t.Errorf("notice = %+v", n)
			}
		})
		t.Run("AC-49/it names the first ten", func(t *testing.T) {
			named, total, err := notice.DigestShifts(ctx, tx, n.ID)
			if err != nil || total != notice.MaxDigested+2 || len(named) != notice.MaxDigested {
				t.Errorf("DigestShifts = %d named, %d, %v", len(named), total, err)
			}
		})
		t.Run("AC-49/it waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindDigest); got["pending"] != 1 {
				t.Errorf("push states = %v", got)
			}
		})
		t.Run("AC-49/nothing to list gives no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, f.ben.ID, nil); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-49/an inactive person gets no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, f.cat.ID, ids); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-58/another organisation's person gets no digest", func(t *testing.T) {
			if given, err := notice.Digest(ctx, tx, other.ann.ID, ids); err != nil || given {
				t.Errorf("Digest = %v, %v", given, err)
			}
		})
		t.Run("AC-49/a notice that is not a digest names nothing", func(t *testing.T) {
			if _, err := notice.About(ctx, tx, notice.KindTradeRequested, shift, []string{f.dee.ID}); err != nil {
				t.Fatal(err)
			}
			l, _, err := notice.List(ctx, tx, f.dee.ID)
			if err != nil || len(l) != 1 {
				t.Fatal(l, err)
			}
			if named, total, err := notice.DigestShifts(ctx, tx, l[0].ID); err != nil || named != nil || total != 0 {
				t.Errorf("DigestShifts = %v, %d, %v", named, total, err)
			}
		})
		return nil
	})
	t.Run("AC-49/the database refuses a digest without its payload", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, push_state) VALUES ($1, 'digest.daily', 'pending')`,
				f.ann.ID)
			return err
		})
		if !testdb.Violated(err, "23514", "notifications_payload_check") {
			t.Errorf("err = %v, want notifications_payload_check", err)
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/notice ./internal/db
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/notice_test [github.com/ChanatpakornS/Vein/src/server/internal/notice.test]
internal/notice/delivery_test.go:47:47: undefined: notice.KindTradeReminder
internal/notice/delivery_test.go:47:81: undefined: notice.KindDigest
internal/notice/delivery_test.go:55:21: c.kind.ByLINE undefined (type notice.Kind has no field or method ByLINE)
internal/notice/delivery_test.go:116:32: undefined: notice.MaxDigested
internal/notice/delivery_test.go:120:24: undefined: notice.Digest
internal/notice/delivery_test.go:130:24: undefined: notice.KindDigest
internal/notice/delivery_test.go:130:40: n.Count undefined (type notice.Notice has no field or method Count)
internal/notice/delivery_test.go:130:56: undefined: notice.MaxDigested
internal/notice/delivery_test.go:135:32: undefined: notice.DigestShifts
internal/notice/delivery_test.go:136:37: undefined: notice.MaxDigested
internal/notice/delivery_test.go:136:37: too many errors
```

- [ ] **Step 3: Write the code**

Create `src/server/internal/db/migrations/0021_notice_delivery.sql`:

```sql
-- Notifications through LINE (AC-47 to AC-49, AC-10). Each in-app notice
-- that LINE also carries waits in notifications as an outbox row until the
-- server pushes it to the person's linked LINE account; the reminder before
-- the cutoff and the daily digest are two more kinds of notice; and a
-- person who opts in to the digest has a subscription. These tables follow
-- the server README's tenancy rules.
--
-- push_state says where a notice is on its way to LINE:
--   none        in-app only: a withdrawal or a flag (AC-48, AC-54), or a
--               notice from before this migration, which is never sent;
--   pending     waiting to be pushed, from push_after on (NULL: at once);
--   sending     claimed by a push that has not reported back by
--               push_after; after that it is claimed again;
--   sent        LINE took it, at pushed_at;
--   unlinked    the person has no LINE linked, so the app alone has it
--               (AC-10);
--   no_channel  the organisation has not connected its LINE Official
--               Account (AC-08);
--   failed      LINE refused it for good, or every try failed.
-- push_tries counts the claims. payload is what a digest lists (AC-49): a
-- JSON object with the shift IDs it names and how many there were; the
-- shifts are read through row-level security when it is shown, so an ID
-- names nothing of another organisation.
ALTER TABLE notifications
    ADD COLUMN push_state text NOT NULL DEFAULT 'none' CONSTRAINT notifications_push_state_check
        CHECK (push_state IN ('none', 'pending', 'sending', 'sent', 'unlinked', 'no_channel', 'failed')),
    ADD COLUMN push_tries integer NOT NULL DEFAULT 0 CONSTRAINT notifications_push_tries_check
        CHECK (push_tries BETWEEN 0 AND 10),
    ADD COLUMN push_after timestamptz,
    ADD COLUMN pushed_at  timestamptz,
    ADD COLUMN payload    jsonb,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published', 'trade.requested', 'trade.withdrawn',
        'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined', 'trade.cancelled', 'trade.expired',
        'trade.fyi', 'shift.reassigned', 'shift.flagged', 'trade.reminder', 'digest.daily')),
    -- AC-48: a withdrawal is in-app only, as is a Roster Manager's flag.
    ADD CONSTRAINT notifications_in_app_only CHECK (kind NOT IN ('trade.withdrawn', 'shift.flagged') OR push_state = 'none'),
    ADD CONSTRAINT notifications_pushed_check CHECK ((push_state = 'sent') = (pushed_at IS NOT NULL)),
    ADD CONSTRAINT notifications_payload_check CHECK ((kind = 'digest.daily') = (payload IS NOT NULL)
        AND (payload IS NULL OR jsonb_typeof(payload) = 'object')),
    ADD CONSTRAINT notifications_digest_check CHECK (kind <> 'digest.daily' OR shift_id IS NULL);

-- The notices waiting for a push, oldest first.
CREATE INDEX notifications_to_push ON notifications (org_id, created_at, id) WHERE push_state IN ('pending', 'sending');

-- A listing whose holder or approvers were reminded that its cutoff is 12
-- hours away with their action still pending (AC-47) records when, so each
-- is reminded once.
ALTER TABLE listings ADD COLUMN reminded_at timestamptz;

-- A person who opted in to the daily digest (AC-49): at send_at, local
-- time in the organisation's time zone, 18:00 unless they change it, Vein
-- sends them one message listing the new open listings and vacancies they
-- can book. last_sent_on is the local date of the last digest, so a day
-- has one; covered_until is the instant the last digest looked up to, so
-- the next lists only listings created after it. Opting out deletes the
-- row, and so does deleting the person.
CREATE TABLE digest_subscriptions (
    org_id        uuid NOT NULL DEFAULT current_org_id() CONSTRAINT digest_subscriptions_org_id_fkey REFERENCES orgs (id),
    person_id     uuid NOT NULL,
    send_at       time NOT NULL DEFAULT '18:00' CONSTRAINT digest_subscriptions_send_at_check
                      CHECK (extract(second FROM send_at) = 0),
    opted_in_at   timestamptz NOT NULL,
    last_sent_on  date,
    covered_until timestamptz,
    CONSTRAINT digest_subscriptions_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT digest_subscriptions_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

ALTER TABLE digest_subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON digest_subscriptions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- The notifier (internal/notify) works in one organisation's transaction at
-- a time, so it first needs to know which organisations have work, which
-- row-level security hides from it outside them: a notice to push, a
-- listing to remind about, or a digest due. orgs_with_notice_work returns
-- their IDs as an array, empty for none, and nothing else. It is reviewed
-- as orgs_with_due_listings (0020) is: SECURITY DEFINER, its tables named
-- with their schema, search_path pinned, executable by vein_app alone, and
-- its body pinned by the tenant guard (reviewedDefiners in
-- internal/db/db_test.go).
CREATE FUNCTION orgs_with_notice_work(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE (p_now AT TIME ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE o.time_zone)::date)) w $$;
REVOKE ALL ON FUNCTION orgs_with_notice_work(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_notice_work(timestamptz) TO vein_app;
```

Change `src/server/internal/notice/notice.go`:

```diff
diff --git a/src/server/internal/notice/notice.go b/src/server/internal/notice/notice.go
index 4e9c7a2..90dfc5b 100644
--- a/src/server/internal/notice/notice.go
+++ b/src/server/internal/notice/notice.go
@@ -1,11 +1,17 @@
-// Package notice keeps the in-app notices Vein gives a person: that a
-// roster of one of their units was published (AC-14), and what happened to
-// a trade they are part of (Plan 8). Plan 9 sends them over LINE as well.
+// Package notice keeps the notices Vein gives a person: that a roster of
+// one of their units was published (AC-14), what happened to a trade they
+// are part of (Plan 8), that a trade waits on them before its cutoff, and
+// their daily digest (AC-47, AC-49). Every notice is in the app; each kind
+// LINE carries also waits, as an outbox row, for internal/push to send it
+// to the person's linked LINE account.
 package notice
 
 import (
 	"context"
+	"encoding/json"
+	"errors"
 	"fmt"
+	"slices"
 	"time"
 
 	"github.com/jackc/pgx/v5"
@@ -53,8 +59,31 @@ const (
 	// KindShiftFlagged tells a Roster Manager that a rostered shift's
 	// holder was deactivated (AC-54).
 	KindShiftFlagged Kind = "shift.flagged"
+	// KindTradeReminder tells the holder, or the routed approvers, that a
+	// trade waiting on them reaches its cutoff in 12 hours (AC-47).
+	KindTradeReminder Kind = "trade.reminder"
 )
 
+// KindDigest is a person's daily digest of the new listings and vacancies
+// they can book (AC-49). It names no shift; Digest lists them.
+const KindDigest Kind = "digest.daily"
+
+// inAppOnly are the kinds LINE never carries: a withdrawn request (AC-48)
+// and a Roster Manager's flag, which AC-47 does not list.
+var inAppOnly = []Kind{KindTradeWithdrawn, KindShiftFlagged}
+
+// ByLINE reports whether LINE carries notices of kind k, besides the app.
+func (k Kind) ByLINE() bool { return !slices.Contains(inAppOnly, k) }
+
+// pushState is the push_state a new notice of kind k starts in: pending
+// for LINE, none for the app alone (migration 0021).
+func pushState(k Kind) string {
+	if k.ByLINE() {
+		return "pending"
+	}
+	return "none"
+}
+
 // Notice is one notice to one person.
 type Notice struct {
 	ID   string
@@ -66,7 +95,9 @@ type Notice struct {
 	Month    string
 	// ShiftID is the shift a notice about a trade is about; empty once the
 	// shift is deleted.
-	ShiftID   string
+	ShiftID string
+	// Count is how many listings a digest names; 0 for other kinds.
+	Count     int
 	CreatedAt time.Time
 	// ReadAt is when the person read the notice; zero while it is unread.
 	ReadAt time.Time
@@ -84,12 +115,12 @@ func RosterPublished(ctx context.Context, tx pgx.Tx, rosterID string) (int, erro
 		return 0, fmt.Errorf("notify roster published: %w", err)
 	}
 	tag, err := tx.Exec(ctx, `
-		INSERT INTO notifications (person_id, kind, roster_id)
-		SELECT DISTINCT p.id, $2, r.id
+		INSERT INTO notifications (person_id, kind, roster_id, push_state)
+		SELECT DISTINCT p.id, $2, r.id, $3
 		FROM rosters r
 		JOIN memberships m ON m.org_id = r.org_id AND m.unit_id = r.unit_id
 		JOIN persons p ON p.org_id = m.org_id AND p.id = m.person_id AND p.active
-		WHERE r.id = $1`, rosterID, string(KindRosterPublished))
+		WHERE r.id = $1`, rosterID, string(KindRosterPublished), pushState(KindRosterPublished))
 	if err != nil {
 		return 0, fmt.Errorf("notify roster published: %w", err)
 	}
@@ -113,16 +144,78 @@ func About(ctx context.Context, tx pgx.Tx, kind Kind, shiftID string, personIDs
 		return 0, nil
 	}
 	tag, err := tx.Exec(ctx, `
-		INSERT INTO notifications (person_id, kind, shift_id)
-		SELECT p.id, $2, s.id
+		INSERT INTO notifications (person_id, kind, shift_id, push_state)
+		SELECT p.id, $2, s.id, $4
 		FROM persons p JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
-		WHERE p.id = ANY ($3::uuid[]) AND p.active`, shiftID, string(kind), personIDs)
+		WHERE p.id = ANY ($3::uuid[]) AND p.active`, shiftID, string(kind), personIDs, pushState(kind))
 	if err != nil {
 		return 0, fmt.Errorf("notify %s: %w", kind, err)
 	}
 	return int(tag.RowsAffected()), nil
 }
 
+// MaxDigested is the most listings one digest names; Digest counts the
+// rest.
+const MaxDigested = 10
+
+// digestPayload is a digest's payload column (migration 0021).
+type digestPayload struct {
+	ShiftIDs []string `json:"shiftIds"`
+	Total    int      `json:"total"`
+}
+
+// Digest gives active person personID their daily digest (AC-49): the
+// first MaxDigested of shiftIDs, the shifts of the listings they can book,
+// soonest first, and how many there are in all. It reports whether it gave
+// one: an empty shiftIDs or an inactive person gives none. An ID that is
+// not a UUID returns an error wrapping db.ErrNotFound.
+func Digest(ctx context.Context, tx pgx.Tx, personID string, shiftIDs []string) (bool, error) {
+	if err := db.CheckID(personID); err != nil {
+		return false, fmt.Errorf("notify digest: %w", err)
+	}
+	for _, id := range shiftIDs {
+		if err := db.CheckID(id); err != nil {
+			return false, fmt.Errorf("notify digest: shift: %w", err)
+		}
+	}
+	if len(shiftIDs) == 0 {
+		return false, nil
+	}
+	// The error is ignored because a struct of strings and an int always
+	// marshals.
+	payload, _ := json.Marshal(digestPayload{ShiftIDs: shiftIDs[:min(len(shiftIDs), MaxDigested)], Total: len(shiftIDs)})
+	tag, err := tx.Exec(ctx, `
+		INSERT INTO notifications (person_id, kind, payload, push_state)
+		SELECT p.id, $2, $3, $4 FROM persons p WHERE p.id = $1 AND p.active`,
+		personID, string(KindDigest), payload, pushState(KindDigest))
+	if err != nil {
+		return false, fmt.Errorf("notify digest: %w", err)
+	}
+	return tag.RowsAffected() == 1, nil
+}
+
+// DigestShifts returns the shift IDs digest notice id names, in its order,
+// and how many listings it counted. A notice that is not a digest, or not
+// the organisation's, names none.
+func DigestShifts(ctx context.Context, tx pgx.Tx, id string) (shiftIDs []string, total int, err error) {
+	if db.CheckID(id) != nil {
+		return nil, 0, nil
+	}
+	var raw []byte
+	err = tx.QueryRow(ctx, "SELECT payload FROM notifications WHERE id = $1 AND kind = $2", id, string(KindDigest)).Scan(&raw)
+	if errors.Is(err, pgx.ErrNoRows) {
+		return nil, 0, nil
+	}
+	if err != nil {
+		return nil, 0, fmt.Errorf("read digest: %w", err)
+	}
+	var p digestPayload
+	if err := json.Unmarshal(raw, &p); err != nil {
+		return nil, 0, fmt.Errorf("read digest: %w", err)
+	}
+	return p.ShiftIDs, p.Total, nil
+}
+
 // List returns MaxListed of person personID's notices, unread first, then
 // newest first, and how many of all theirs are unread. Listing unread
 // notices first means none is out of reach: once the listed ones are
@@ -133,7 +226,8 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	}
 	rows, err := tx.Query(ctx, `
 		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
-		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''), n.created_at, n.read_at
+		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''),
+		       coalesce((n.payload->>'total')::int, 0), n.created_at, n.read_at
 		FROM notifications n
 		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
 		WHERE n.person_id = $1
@@ -145,7 +239,7 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
 		var n Notice
 		var read *time.Time
-		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.CreatedAt, &read)
+		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.Count, &n.CreatedAt, &read)
 		if read != nil {
 			n.ReadAt = *read
 		}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/notice ./internal/db
```

Expected: `gofmt` prints nothing and every command exits 0. `TestAC58EveryTableHasTheTenantPolicy` passes with `digest_subscriptions`, and the tenant guard with the new reviewed definer.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/db/db_test.go \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0021_notice_delivery.sql \
  src/server/internal/notice/delivery_test.go \
  src/server/internal/notice/notice.go
git commit -m "<ticket> feat: store the LINE outbox, reminders and digests"
```

---

### Task 2: Send a text through LINE's Messaging API (AC-47)

The one seam to LINE (D4), behind an interface, with the fake every
later test uses. Nothing calls it yet.

- **`line.Messenger`** pushes one text to one LINE user with a channel
  access token and a retry key. `line.MessagingClient` is LINE's push API
  (`POST https://api.line.me/v2/bot/message/push`, the notice's ID in
  `X-Line-Retry-Key`); it cuts a text to LINE's 5,000 characters, refuses
  a malformed user ID before sending, and says whether a failure is worth
  trying again: 429, 5xx and network errors are `ErrPushFailed`, any other
  refusal `ErrPushRefused`, and 409 (already accepted under that retry
  key) is a success. No error carries the token.
- **`linetest.Messenger`** records each push and fails those its `Fail`
  says. Tests run the real client only against an `httptest` server.

**Files:**
- Create: `src/server/internal/line/messaging.go`, `src/server/internal/line/linetest/linetest.go`
- Modify: `src/server/internal/line/login.go`
- Test: `src/server/internal/line/messaging_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/line/messaging_test.go`:

```go
package line_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
)

const (
	pushUser  = "U0123456789abcdef0123456789abcdef"
	pushToken = "channel-access-token-0123456789"
	pushKey   = "123e4567-e89b-42d3-a456-426614174000"
)

// pushRequest is what a push sends LINE.
type pushRequest struct {
	Auth, RetryKey, ContentType string
	To                          string
	Messages                    []struct{ Type, Text string }
}

// fakeLINE answers pushes with status and records each request.
func fakeLINE(t *testing.T, status int) (*httptest.Server, *[]pushRequest) {
	t.Helper()
	var got []pushRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p pushRequest
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&p) != nil {
			t.Errorf("push = %s with an unreadable body", r.Method)
		}
		p.Auth, p.RetryKey, p.ContentType = r.Header.Get("Authorization"), r.Header.Get("X-Line-Retry-Key"), r.Header.Get("Content-Type")
		got = append(got, p)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"echo ` + pushToken + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

// AC-47: a notice reaches the person's LINE as one text message, sent with
// the organisation's token and a retry key, so a retried push is one
// message.
func TestAC47APushSendsOneTextMessage(t *testing.T) {
	srv, got := fakeLINE(t, http.StatusOK)
	c := &line.MessagingClient{Endpoint: srv.URL}
	if err := c.Push(context.Background(), pushToken, pushUser, pushKey, "มีคนขอรับเวรของคุณ"); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("LINE got %d pushes, want 1", len(*got))
	}
	p := (*got)[0]
	if p.Auth != "Bearer "+pushToken || p.RetryKey != pushKey || p.ContentType != "application/json" || p.To != pushUser {
		t.Errorf("push = %+v", p)
	}
	if len(p.Messages) != 1 || p.Messages[0].Type != "text" || p.Messages[0].Text != "มีคนขอรับเวรของคุณ" {
		t.Errorf("messages = %+v", p.Messages)
	}
}

// AC-47: LINE takes at most MaxTextLength characters, so a longer text is
// cut there, never inside a character.
func TestAC47ALongTextIsCutToLINEsLimit(t *testing.T) {
	srv, got := fakeLINE(t, http.StatusOK)
	c := &line.MessagingClient{Endpoint: srv.URL}
	if err := c.Push(context.Background(), pushToken, pushUser, pushKey, strings.Repeat("เวร", line.MaxTextLength)); err != nil {
		t.Fatal(err)
	}
	text := (*got)[0].Messages[0].Text
	if n := utf8.RuneCountInString(text); n != line.MaxTextLength || !utf8.ValidString(text) {
		t.Errorf("text has %d characters, valid %v; want %d", n, utf8.ValidString(text), line.MaxTextLength)
	}
}

// AC-47: what LINE answers says whether to try again; neither error
// carries the token or LINE's body.
func TestAC47PushErrorsSayWhetherToTryAgain(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		want   error
	}{
		{"AC-47/a retry LINE already took is sent", http.StatusConflict, nil},
		{"AC-47/a malformed request is refused", http.StatusBadRequest, line.ErrPushRefused},
		{"AC-47/a token LINE does not accept is refused", http.StatusUnauthorized, line.ErrPushRefused},
		{"AC-47/a user who cannot be reached is refused", http.StatusForbidden, line.ErrPushRefused},
		{"AC-47/a rate limit is tried again", http.StatusTooManyRequests, line.ErrPushFailed},
		{"AC-47/LINE's failure is tried again", http.StatusInternalServerError, line.ErrPushFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeLINE(t, c.status)
			err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
			if !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
				t.Fatalf("Push = %v, want %v", err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), pushToken) {
				t.Errorf("error %q carries the token", err)
			}
		})
	}
	t.Run("AC-47/LINE out of reach is tried again", func(t *testing.T) {
		srv, _ := fakeLINE(t, http.StatusOK)
		srv.Close()
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, pushUser, pushKey, "x")
		if !errors.Is(err, line.ErrPushFailed) || strings.Contains(err.Error(), pushToken) {
			t.Errorf("Push = %v, want ErrPushFailed without the token", err)
		}
	})
	t.Run("AC-47/a malformed user ID is refused before LINE is asked", func(t *testing.T) {
		srv, got := fakeLINE(t, http.StatusOK)
		err := (&line.MessagingClient{Endpoint: srv.URL}).Push(context.Background(), pushToken, "someone", pushKey, "x")
		if !errors.Is(err, line.ErrPushRefused) || len(*got) != 0 {
			t.Errorf("Push = %v with %d requests, want ErrPushRefused and none", err, len(*got))
		}
	})
}

// The stand-in records every push and answers as the test says.
func TestLinetestMessengerRecordsPushes(t *testing.T) {
	var m line.Messenger = &linetest.Messenger{Fail: func(p linetest.Push) error {
		if p.Text == "fail" {
			return line.ErrPushFailed
		}
		return nil
	}}
	ctx := context.Background()
	if err := m.Push(ctx, pushToken, pushUser, pushKey, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := m.Push(ctx, pushToken, pushUser, pushKey, "fail"); !errors.Is(err, line.ErrPushFailed) {
		t.Fatalf("Push = %v, want ErrPushFailed", err)
	}
	got := m.(*linetest.Messenger).To(pushUser)
	if len(got) != 2 || got[0].Text != "ok" || got[1].Text != "fail" || got[0].Token != pushToken {
		t.Errorf("pushes = %+v", got)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/line/...
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/line
internal/line/messaging_test.go:14:2: no required module provides package github.com/ChanatpakornS/Vein/src/server/internal/line/linetest; to add it:
	go get github.com/ChanatpakornS/Vein/src/server/internal/line/linetest
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/line [setup failed]
# ./internal/line/linetest
stat src/server/internal/line/linetest: directory not found
FAIL	./internal/line/linetest [setup failed]
FAIL
```

- [ ] **Step 3: Write the code**

Create `src/server/internal/line/linetest/linetest.go`:

```go
// Package linetest stands in for LINE in tests: a Messenger that records
// what it is given and answers as the test says. No test reaches LINE.
package linetest

import (
	"context"
	"sync"
)

// Push is one message a Messenger was given.
type Push struct {
	Token, To, RetryKey, Text string
}

// Messenger records every push and answers each with Fail's error, if Fail
// is set, else nil. It is safe for concurrent use.
type Messenger struct {
	mu     sync.Mutex
	pushes []Push
	// Fail, if set, decides each push's answer; a push it fails is still
	// recorded.
	Fail func(p Push) error
}

// Push records the message and answers it.
func (m *Messenger) Push(_ context.Context, token, to, retryKey, text string) error {
	p := Push{Token: token, To: to, RetryKey: retryKey, Text: text}
	m.mu.Lock()
	m.pushes = append(m.pushes, p)
	fail := m.Fail
	m.mu.Unlock()
	if fail != nil {
		return fail(p)
	}
	return nil
}

// Pushes returns a copy of the pushes so far, in order.
func (m *Messenger) Pushes() []Push {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Push(nil), m.pushes...)
}

// To returns the pushes so far to LINE user to, in order.
func (m *Messenger) To(to string) []Push {
	var got []Push
	for _, p := range m.Pushes() {
		if p.To == to {
			got = append(got, p)
		}
	}
	return got
}
```

Change `src/server/internal/line/login.go`:

```diff
diff --git a/src/server/internal/line/login.go b/src/server/internal/line/login.go
index e42e9a4..3633044 100644
--- a/src/server/internal/line/login.go
+++ b/src/server/internal/line/login.go
@@ -1,6 +1,6 @@
 // Package line links people's LINE accounts (AC-09): the consent flow with
-// LINE Login, and the links it makes. Sending messages through LINE comes
-// with notifications (Plans 5 and 9).
+// LINE Login, and the links it makes; and sends them messages through the
+// Messaging API (Messenger, AC-47), which internal/push uses.
 package line
 
 import (
```

Create `src/server/internal/line/messaging.go`:

```go
package line

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Messenger sends a text message to one LINE user through an
// organisation's LINE Official Account (AC-47), or stands in for LINE in
// tests. Nothing else in Vein talks to the Messaging API.
type Messenger interface {
	// Push sends text to LINE user to with the channel access token.
	// retryKey, a UUID, makes a retry the same message: LINE takes each key
	// once, so a message whose answer was lost is not sent twice. An error
	// wraps ErrPushRefused when trying again cannot help, and ErrPushFailed
	// when it may.
	Push(ctx context.Context, token, to, retryKey, text string) error
}

// PushEndpoint is the Messaging API's push endpoint
// (https://developers.line.biz/en/reference/messaging-api/#send-push-message).
const PushEndpoint = "https://api.line.me/v2/bot/message/push"

// MaxTextLength is the most characters LINE takes in one text message.
const MaxTextLength = 5000

// Errors a push returns. Neither ever carries the token or the text.
var (
	// ErrPushRefused reports a message LINE will never take as it is: a
	// malformed request, a token LINE does not accept, or a user who
	// cannot be reached, such as one who blocked the Official Account.
	ErrPushRefused = errors.New("LINE refused the message")
	// ErrPushFailed reports a message LINE did not take this time: it was
	// busy, over a rate limit or out of reach.
	ErrPushFailed = errors.New("LINE did not take the message")
)

// MessagingClient is the Messaging API. Its endpoint defaults to LINE's;
// tests point it at a server that answers as LINE does.
type MessagingClient struct {
	// Endpoint is the push endpoint; empty means PushEndpoint.
	Endpoint string
	// HTTP sends the requests; nil means a client with a 10-second timeout.
	HTTP *http.Client
}

// Push sends text, cut to MaxTextLength characters, to user to. LINE's
// 409, which says a message with retryKey was already taken, counts as
// sent.
func (c *MessagingClient) Push(ctx context.Context, token, to, retryKey, text string) error {
	if !userIDFormat.MatchString(to) {
		return fmt.Errorf("push: user ID: %w", ErrPushRefused)
	}
	if r := []rune(text); len(r) > MaxTextLength {
		text = string(r[:MaxTextLength])
	}
	type message struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	// The error is ignored because a struct of strings always marshals.
	body, _ := json.Marshal(struct {
		To       string    `json:"to"`
		Messages []message `json:"messages"`
	}{To: to, Messages: []message{{Type: "text", Text: text}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(c.Endpoint, PushEndpoint), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("push: %w: %v", ErrPushRefused, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Line-Retry-Key", retryKey)
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The error names the endpoint only; the token is in a header.
		return fmt.Errorf("push: %w: %v", ErrPushFailed, err)
	}
	defer func() { _ = resp.Body.Close() }() // drained below
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == http.StatusOK, resp.StatusCode == http.StatusConflict:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushFailed)
	default:
		return fmt.Errorf("push: status %d: %w", resp.StatusCode, ErrPushRefused)
	}
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/line/...
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/line/linetest/linetest.go \
  src/server/internal/line/login.go \
  src/server/internal/line/messaging.go \
  src/server/internal/line/messaging_test.go
git commit -m "<ticket> feat: send a text through LINE's Messaging API"
```

---

### Task 3: Push notices through LINE (AC-47, AC-48, AC-10, AC-11, AC-58)

The notifier (D3 to D6): every notice LINE carries reaches the person's
linked LINE, through their organisation's own Official Account, with a link
to the vein.

- **`notify.PushOrg`** works one organisation in three steps, never holding
  a transaction over HTTP: a short transaction settles what cannot be sent
  (no channel: `no_channel`; no link: `unlinked`, so the notice stays in
  the app, AC-10; older than a day or out of tries: `failed`) and claims a
  batch (`sending`, `FOR UPDATE SKIP LOCKED`); the pushes go out; a
  transaction per notice records `sent`, a retry at 1, 5, 15 or 60
  minutes, or `failed`. A claim no one reports back on is claimed again
  after 5 minutes.
- **`text.go`** writes each kind's message in the organisation's language
  (AC-11), dates in the Buddhist era in Thai, with a link to
  `https://<slug>.<base domain>/shifts/detail?id=…` or, for a roster, the
  roster's month. A rejection's reason goes to the taker alone.
- **`notify.Round` and `notify.Start`**: a loop in `vein-api serve` every
  `VEIN_NOTIFY_INTERVAL` (30 s) visits the organisations
  `orgs_with_notice_work` lists, each on its own. It pushes only with
  `VEIN_LINE_PUSH=on` (D6); otherwise the notices wait in the app. The
  tests and `serve`'s own tests run with the notifier off.

**Files:**
- Create: `src/server/internal/notify/notify.go`, `src/server/internal/notify/push.go`, `src/server/internal/notify/text.go`
- Modify: `src/server/cmd/vein-api/main.go`, `src/server/README.md`
- Test: `src/server/internal/notify/fixture_test.go`, `src/server/internal/notify/push_test.go`, `src/server/internal/notify/text_internal_test.go`, `src/server/cmd/vein-api/notify_test.go`, `src/server/cmd/vein-api/main_test.go`, `src/server/cmd/vein-api/main_acceptance_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/cmd/vein-api/main_acceptance_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_acceptance_test.go b/src/server/cmd/vein-api/main_acceptance_test.go
index fc805cf..b228f43 100644
--- a/src/server/cmd/vein-api/main_acceptance_test.go
+++ b/src/server/cmd/vein-api/main_acceptance_test.go
@@ -223,7 +223,7 @@ type child struct {
 
 // startMainChild starts the test binary as a child that runs main with args,
 // with this process's environment less every VEIN_ variable, plus
-// VEIN_SWEEP_INTERVAL=0 and vars. The child is killed when the test ends, if
+// VEIN_SWEEP_INTERVAL=0, VEIN_NOTIFY_INTERVAL=0 and vars. The child is killed when the test ends, if
 // it still runs.
 func startMainChild(t *testing.T, args []string, vars map[string]string) *child {
 	t.Helper()
@@ -237,9 +237,9 @@ func startMainChild(t *testing.T, args []string, vars map[string]string) *child
 			env = append(env, kv)
 		}
 	}
-	// As envOf does, the child does not sweep the shared database unless
-	// vars turns the sweep on.
-	env = append(env, "VEIN_SWEEP_INTERVAL=0")
+	// As envOf does, the child does not sweep or notify the shared
+	// database unless vars turns either on.
+	env = append(env, "VEIN_SWEEP_INTERVAL=0", "VEIN_NOTIFY_INTERVAL=0")
 	for k, v := range vars {
 		env = append(env, k+"="+v)
 	}
```

Change `src/server/cmd/vein-api/main_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
index a24dfea..12c7c6a 100644
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -912,12 +912,13 @@ func expectLine(t *testing.T, lines <-chan string, want string) {
 }
 
 // envOf returns a getenv that reads vars and reports every other key unset,
-// but for VEIN_SWEEP_INTERVAL, 0 unless vars sets it: serve's cutoff sweep
-// visits every organisation in the database, which in tests is shared, so
-// only a test that sets it, on a database of its own, turns it on.
+// but for VEIN_SWEEP_INTERVAL and VEIN_NOTIFY_INTERVAL, 0 unless vars sets
+// them: serve's cutoff sweep and notifier visit every organisation in the
+// database, which in tests is shared, so only a test that sets one, on a
+// database of its own, turns it on.
 func envOf(vars map[string]string) func(string) string {
 	return func(key string) string {
-		if v, ok := vars[key]; ok || key != "VEIN_SWEEP_INTERVAL" {
+		if v, ok := vars[key]; ok || (key != "VEIN_SWEEP_INTERVAL" && key != "VEIN_NOTIFY_INTERVAL") {
 			return v
 		}
 		return "0"
```

Create `src/server/cmd/vein-api/notify_test.go`:

```go
package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
)

func TestNotifyIntervalIsReadFromVEIN_NOTIFY_INTERVAL(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        time.Duration
	}{
		{"unset, every 30 seconds", "", notify.Every},
		{"0 turns the notifier off", "0", 0},
		{"a duration", "1m", time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := notifyInterval(func(string) string { return tc.value })
			if err != nil || got != tc.want {
				t.Errorf("notifyInterval(%q) = %v, %v; want %v", tc.value, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"often", "-30s", "30"} {
		t.Run("refuses "+bad, func(t *testing.T) {
			if _, err := notifyInterval(func(string) string { return bad }); err == nil ||
				!strings.Contains(err.Error(), "VEIN_NOTIFY_INTERVAL") {
				t.Errorf("notifyInterval(%q) = %v, want an error naming VEIN_NOTIFY_INTERVAL", bad, err)
			}
		})
	}
}

// AC-47: serve pushes to LINE only when VEIN_LINE_PUSH says on, so no test
// or development server ever sends LINE a message.
func TestAC47LINEPushIsOffUnlessTurnedOn(t *testing.T) {
	for _, v := range []string{"", "off", " off "} {
		if m, err := linePush(func(string) string { return v }); err != nil || m != nil {
			t.Errorf("AC-47: linePush(%q) = %v, %v; want off", v, m, err)
		}
	}
	m, err := linePush(func(string) string { return "on" })
	if c, ok := m.(*line.MessagingClient); err != nil || !ok || c.Endpoint != "" {
		t.Errorf("AC-47: linePush(on) = %#v, %v; want LINE's Messaging API", m, err)
	}
	if _, err := linePush(func(string) string { return "yes" }); err == nil || !strings.Contains(err.Error(), "VEIN_LINE_PUSH") {
		t.Errorf("AC-47: linePush(yes) = %v, want an error naming VEIN_LINE_PUSH", err)
	}
}

// AC-47: a LINE message links to the organisation's own address.
func TestAC47MessagesLinkToTheOrganisationsAddress(t *testing.T) {
	for _, c := range []struct{ domain, addr, want string }{
		{"vein.example", ":80", "https://wattana.vein.example"},
		{"vein.example", "127.0.0.1:8080", "https://wattana.vein.example"},
		{"localhost", ":8080", "http://wattana.localhost:8080"},
		{"localhost", ":80", "http://wattana.localhost"},
	} {
		if got := appURLFor(c.domain, c.addr)("wattana"); got != c.want {
			t.Errorf("AC-47: appURLFor(%q, %q) = %q, want %q", c.domain, c.addr, got, c.want)
		}
	}
}

// serve refuses a bad notifier setting before it connects or listens.
func TestServeRefusesBadNotifierSettingsAtStartup(t *testing.T) {
	for key, bad := range map[string]string{"VEIN_NOTIFY_INTERVAL": "often", "VEIN_LINE_PUSH": "yes"} {
		err := serveRefused(t, envOf(map[string]string{
			"VEIN_DATABASE_URL": "postgres://nobody@127.0.0.1:1/none",
			"VEIN_ADDR":         "127.0.0.1:0",
			key:                 bad,
		}))
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("serve = %v, want an error naming %s", err, key)
		}
	}
}
```

Create `src/server/internal/notify/fixture_test.go`:

```go
package notify_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// token is every fixture's channel access token: not LINE's form of a real
// one, and never sent anywhere but a linetest.Messenger.
const token = "test-channel-access-token-0001"

// appURL is the fixtures' app address.
func appURL(slug string) string { return "https://" + slug + ".vein.test" }

// fixture is Hospital → Ward 5A, with a Nursing track, a morning shift
// type ช, and Ann, Ben and Cat at home in Ward 5A. Ann and Cat have LINE
// linked, each to an account of their own; Ben has not. With connect, the organisation has connected LINE.
// shift is Ann's morning shift on 12 November 2026, in a published roster.
type fixture struct {
	pool          *db.AppPool
	org           org.Org
	ward          org.Unit
	ann, ben, cat people.Person
	shift         string
	roster        roster.Roster
	lineOf        map[string]string // person ID → LINE user ID
}

func newFixture(t *testing.T, pool *db.AppPool, connect bool) fixture {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: fmt.Sprintf("notify-%x", b)})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, lineOf: map[string]string{}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(n int, name string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("N%03d", n), Name: name,
				TrackID: nursing.ID, RankID: nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben, f.cat = add(1, "Ann"), add(2, "Ben"), add(3, "Cat")
		for _, p := range []people.Person{f.ann, f.cat} {
			u := make([]byte, 16)
			if _, err := rand.Read(u); err != nil {
				return err
			}
			user := fmt.Sprintf("U%x", u)
			if _, err := line.Link(ctx, tx, p.ID, user, time.Now(), time.Now()); err != nil {
				return err
			}
			f.lineOf[p.ID] = user
		}
		if connect {
			if err := line.SaveChannel(ctx, tx, line.Channel{LoginChannelID: "1234567890",
				LoginChannelSecret: "0123456789abcdef0123456789abcdef", MessagingToken: token, ConnectedAt: time.Now()}); err != nil {
				return err
			}
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(o.TimeZone)
		if err != nil {
			return err
		}
		m := roster.Month{Year: 2026, Month: time.November}
		if f.roster, _, err = roster.Ensure(ctx, tx, f.ward.ID, m); err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, m.Date(12), st, f.ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, f.roster, []roster.NewShift{s})
		if err != nil {
			return err
		}
		f.shift = added[0].ID
		return nil
	})
	return f
}

// tell commits a notice of kind about the fixture's shift to each of
// people.
func (f fixture) tell(t *testing.T, kind notice.Kind, people ...people.Person) {
	t.Helper()
	ids := make([]string, len(people))
	for i, p := range people {
		ids[i] = p.ID
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.About(context.Background(), tx, kind, f.shift, ids)
		return err
	})
}

// states returns person personID's notices' push states, oldest first.
func (f fixture) states(t *testing.T, personID string) []string {
	t.Helper()
	var got []string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT push_state FROM notifications WHERE person_id = $1 ORDER BY created_at, id", personID)
		if err != nil {
			return err
		}
		got, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return got
}

// push runs one push of the fixture's organisation at now through m.
func (f fixture) push(t *testing.T, m *linetest.Messenger, now time.Time) notify.Pushed {
	t.Helper()
	p, err := notify.PushOrg(context.Background(), f.pool, f.org.ID, m, appURL, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// testLogger discards what the notifier logs.
func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
```

Create `src/server/internal/notify/push_test.go`:

```go
package notify_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-47: a notice reaches each recipient with LINE linked, through the
// organisation's Official Account, once, with a link to the vein detail;
// the notice stays in the app too.
func TestAC47ANoticeReachesLINEWithALinkToTheVein(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeRequested, f.ann, f.cat)
	m := &linetest.Messenger{}
	now := time.Now()
	if got := f.push(t, m, now); got != (notify.Pushed{Sent: 2}) {
		t.Fatalf("push = %+v, want 2 sent", got)
	}
	for _, p := range []string{f.ann.ID, f.cat.ID} {
		pushes := m.To(f.lineOf[p])
		if len(pushes) != 1 {
			t.Fatalf("pushes to %s = %+v, want 1", p, pushes)
		}
		got := pushes[0]
		t.Run("AC-47/the message names the shift and links to its detail", func(t *testing.T) {
			want := "มีคนขอรับเวร ช 12 พ.ย. 2569 Ward 5A ของคุณ\n" + appURL(f.org.Slug) + "/shifts/detail?id=" + f.shift
			if got.Text != want {
				t.Errorf("text = %q, want %q", got.Text, want)
			}
		})
		t.Run("AC-47/it goes with the organisation's token and the notice as its retry key", func(t *testing.T) {
			if got.Token != token || len(got.RetryKey) != 36 {
				t.Errorf("push = %+v", got)
			}
		})
		t.Run("AC-47/it is marked sent and stays in the app", func(t *testing.T) {
			if s := f.states(t, p); !slices.Equal(s, []string{"sent"}) {
				t.Errorf("states = %v", s)
			}
		})
	}
	t.Run("AC-47/a second push sends nothing again", func(t *testing.T) {
		if got := f.push(t, m, now.Add(time.Hour)); got != (notify.Pushed{}) || len(m.Pushes()) != 2 {
			t.Errorf("push = %+v with %d pushes", got, len(m.Pushes()))
		}
	})
}

// AC-10: a person without LINE linked gets the notice in the app only,
// and so does everyone at an organisation that has not connected LINE.
func TestAC10WithoutLINETheNoticeStaysInTheApp(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-10/a person without LINE linked", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ben)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{Unlinked: 1}) || len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
		if s := f.states(t, f.ben.ID); !slices.Equal(s, []string{"unlinked"}) {
			t.Errorf("states = %v", s)
		}
	})
	t.Run("AC-08/an organisation that has not connected LINE", func(t *testing.T) {
		f := newFixture(t, pool, false)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{NoChannel: 1}) || len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{"no_channel"}) {
			t.Errorf("states = %v", s)
		}
	})
}

// AC-48: a withdrawn request is told in the app only, even to a person
// with LINE linked.
func TestAC48AWithdrawalIsNeverPushed(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeWithdrawn, f.ann)
	m := &linetest.Messenger{}
	if got := f.push(t, m, time.Now()); got != (notify.Pushed{}) || len(m.Pushes()) != 0 {
		t.Errorf("push = %+v with %v", got, m.Pushes())
	}
	if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{"none"}) {
		t.Errorf("states = %v", s)
	}
}

// AC-47: a push LINE did not take is tried again later with the same
// retry key, up to MaxTries; one LINE refused is not.
func TestAC47AFailedPushIsTriedAgain(t *testing.T) {
	pool := testdb.New(t)
	t.Run("AC-47/LINE busy, then taking it", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		busy := true
		m := &linetest.Messenger{Fail: func(linetest.Push) error {
			if busy {
				return line.ErrPushFailed
			}
			return nil
		}}
		now := time.Now()
		if got := f.push(t, m, now); got != (notify.Pushed{Retrying: 1}) {
			t.Fatalf("first push = %+v", got)
		}
		if got := f.push(t, m, now.Add(30*time.Second)); got != (notify.Pushed{}) {
			t.Errorf("a push before the retry is due = %+v, want nothing", got)
		}
		busy = false
		if got := f.push(t, m, now.Add(time.Minute)); got != (notify.Pushed{Sent: 1}) {
			t.Errorf("the retry = %+v, want sent", got)
		}
		p := m.Pushes()
		if len(p) != 2 || p[0].RetryKey != p[1].RetryKey {
			t.Errorf("pushes = %+v, want two with one retry key", p)
		}
	})
	t.Run("AC-47/LINE busy every time", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushFailed }}
		now := time.Now()
		for i := range notify.MaxTries {
			f.push(t, m, now)
			now = now.Add(2 * time.Hour)
			if i < notify.MaxTries-1 && !slices.Equal(f.states(t, f.ann.ID), []string{"pending"}) {
				t.Fatalf("after try %d: %v", i+1, f.states(t, f.ann.ID))
			}
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{"failed"}) || len(m.Pushes()) != notify.MaxTries {
			t.Errorf("states = %v after %d pushes, want failed after %d", s, len(m.Pushes()), notify.MaxTries)
		}
	})
	t.Run("AC-47/LINE refusing it", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{Fail: func(linetest.Push) error { return line.ErrPushRefused }}
		if got := f.push(t, m, time.Now()); got != (notify.Pushed{Failed: 1}) {
			t.Errorf("push = %+v, want failed", got)
		}
	})
	t.Run("AC-47/a push that never reported back is claimed again", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		now := time.Now()
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(),
				"UPDATE notifications SET push_state = 'sending', push_tries = 1, push_after = $1", now.Add(5*time.Minute))
			return err
		})
		m := &linetest.Messenger{}
		if got := f.push(t, m, now.Add(time.Minute)); got != (notify.Pushed{}) {
			t.Errorf("a push while it is claimed = %+v, want nothing", got)
		}
		if got := f.push(t, m, now.Add(6*time.Minute)); got != (notify.Pushed{Sent: 1}) {
			t.Errorf("a push after the claim lapsed = %+v, want sent", got)
		}
	})
	t.Run("AC-47/a notice older than a day is not sent late", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		m := &linetest.Messenger{}
		if got := f.push(t, m, time.Now().Add(notify.MaxAge+time.Minute)); got != (notify.Pushed{Failed: 1}) ||
			len(m.Pushes()) != 0 {
			t.Errorf("push = %+v with %v", got, m.Pushes())
		}
	})
	t.Run("AC-47/without a messenger nothing is pushed and the notice waits", func(t *testing.T) {
		f := newFixture(t, pool, true)
		f.tell(t, notice.KindTradeApproved, f.ann)
		if _, err := notify.PushOrg(context.Background(), pool, f.org.ID, nil, appURL, time.Now()); err != nil {
			t.Fatal(err)
		}
		if s := f.states(t, f.ann.ID); !slices.Equal(s, []string{"pending"}) {
			t.Errorf("states = %v", s)
		}
	})
}

// AC-47: a rejection tells the taker why, and the holder that it was
// rejected.
func TestAC47ARejectionTellsTheTakerWhy(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var listing string
		if err := tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id`,
			f.shift, f.ann.ID).Scan(&listing); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO trade_requests (listing_id, requester_id, state, reason, closed_at)
			VALUES ($1, $2, 'rejected', 'ชั่วโมงงานเกิน', now())`, listing, f.cat.ID)
		return err
	})
	f.tell(t, notice.KindTradeRejected, f.ann, f.cat)
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	if got := m.To(f.lineOf[f.cat.ID]); len(got) != 1 || !strings.Contains(got[0].Text, "\nเหตุผล: ชั่วโมงงานเกิน\n") {
		t.Errorf("the taker's message = %+v, want the reason", got)
	}
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || strings.Contains(got[0].Text, "เหตุผล") {
		t.Errorf("the holder's message = %+v, want no reason", got)
	}
}

// AC-47: the published roster's message leads to the roster.
func TestAC47APublishedRosterLeadsToTheRoster(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.RosterPublished(context.Background(), tx, f.roster.ID)
		return err
	})
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "ตารางเวรของ Ward 5A เดือน พฤศจิกายน 2569 เผยแพร่แล้ว\n" + appURL(f.org.Slug) + "/roster?month=2026-11&unit=" + f.ward.ID
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || got[0].Text != want {
		t.Errorf("message = %+v, want %q", got, want)
	}
}

// AC-11: the message is in the organisation's language.
func TestAC11TheMessageIsInTheOrganisationsLanguage(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "UPDATE orgs SET default_language = 'en' WHERE id = current_org_id()")
		return err
	})
	f.tell(t, notice.KindTradeExpired, f.ann)
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "The listing of ช 12 Nov 2026 Ward 5A reached its cutoff.\n" + appURL(f.org.Slug) + "/shifts/detail?id=" + f.shift
	if got := m.To(f.lineOf[f.ann.ID]); len(got) != 1 || got[0].Text != want {
		t.Errorf("message = %+v, want %q", got, want)
	}
}

// AC-58: the notifier finds only organisations with work, and pushing one
// organisation sends none of another's notices.
func TestAC58TheNotifierKeepsOrganisationsApart(t *testing.T) {
	pool := testdb.New(t)
	a, b := newFixture(t, pool, true), newFixture(t, pool, true)
	a.tell(t, notice.KindTradeApproved, a.ann)
	b.tell(t, notice.KindTradeApproved, b.ann)
	now := time.Now()
	orgs, err := notify.DueOrgs(context.Background(), pool, now)
	if err != nil || !slices.Contains(orgs, a.org.ID) || !slices.Contains(orgs, b.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want both", orgs, err)
	}
	m := &linetest.Messenger{}
	a.push(t, m, now)
	if len(m.To(b.lineOf[b.ann.ID])) != 0 || len(m.To(a.lineOf[a.ann.ID])) != 1 {
		t.Errorf("pushes = %+v, want A's only", m.Pushes())
	}
	orgs, err = notify.DueOrgs(context.Background(), pool, now)
	if err != nil || slices.Contains(orgs, a.org.ID) || !slices.Contains(orgs, b.org.ID) {
		t.Errorf("DueOrgs after A's push = %v, %v; want B, not A", orgs, err)
	}
}

// AC-47: the notifier runs at once and then every interval until it is
// stopped, and carries on past a failure.
func TestAC47TheNotifierRunsUntilStopped(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	f.tell(t, notice.KindTradeApproved, f.ann)
	ctx, cancel := context.WithCancel(context.Background())
	m := &linetest.Messenger{}
	rounds := 0
	due := func(context.Context, time.Time) ([]string, error) {
		rounds++
		if rounds == 1 {
			return nil, errors.New("a failing round")
		}
		return []string{f.org.ID}, nil
	}
	wait := notify.Start(ctx, pool, 10*time.Millisecond, time.Now, notify.Config{Messenger: m, AppURL: appURL}, due,
		testLogger(t))
	deadline := time.Now().Add(10 * time.Second)
	for len(m.Pushes()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()
	if len(m.Pushes()) != 1 {
		t.Errorf("pushes = %+v, want one after the failing round", m.Pushes())
	}
}
```

Create `src/server/internal/notify/text_internal_test.go`:

```go
package notify

import (
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// Every kind LINE carries has its words in Thai and English, and each
// message about a shift leads to its vein detail (AC-47).
func TestAC47EveryKindLINECarriesHasWords(t *testing.T) {
	kinds := []notice.Kind{notice.KindRosterPublished, notice.KindTradeRequested, notice.KindTradePicked,
		notice.KindTradeApproved, notice.KindTradeRejected, notice.KindTradeDeclined, notice.KindTradeCancelled,
		notice.KindTradeExpired, notice.KindTradeFYI, notice.KindShiftReassigned, notice.KindTradeReminder,
		notice.KindDigest}
	a := about{ShiftID: "s1", Shift: "ช 12 พ.ย. 2569 Ward 5A", UnitID: "u1", UnitName: "Ward 5A", Month: "2026-11",
		Digest: []digestShift{{ID: "s1", Label: "ช 12 พ.ย. 2569 Ward 5A"}}, Total: 1}
	for _, k := range kinds {
		for _, lang := range []string{"th", "en"} {
			t.Run("AC-47/"+string(k)+"/"+lang, func(t *testing.T) {
				if !k.ByLINE() {
					t.Fatal("LINE does not carry it")
				}
				text, ok := messageText(k, lang, a, "https://h.vein.test")
				if !ok || text == "" || strings.Contains(text, "%!") {
					t.Fatalf("text = %q, %v", text, ok)
				}
				if k != notice.KindRosterPublished && !strings.Contains(text, "https://h.vein.test/shifts/detail?id=s1") {
					t.Errorf("text %q does not lead to the vein detail", text)
				}
			})
		}
	}
	t.Run("AC-48/a withdrawal has no words", func(t *testing.T) {
		if _, ok := messageText(notice.KindTradeWithdrawn, "th", a, ""); ok {
			t.Error("a withdrawal has a LINE message")
		}
	})
	t.Run("AC-17/a removed shift is still told, without a link", func(t *testing.T) {
		text, ok := messageText(notice.KindTradeCancelled, "en", about{}, "https://h.vein.test")
		if !ok || text != "The listing of a removed shift was cancelled." {
			t.Errorf("text = %q, %v", text, ok)
		}
	})
}

// AC-11: Thai dates carry the Buddhist-era year.
func TestAC11DatesInThaiAndEnglish(t *testing.T) {
	for _, c := range []struct{ date, lang, want string }{
		{"2026-11-12", "th", "12 พ.ย. 2569"}, {"2026-01-01", "th", "1 ม.ค. 2569"}, {"2026-11-12", "en", "12 Nov 2026"},
		{"not a date", "th", "not a date"},
	} {
		if got := formatDate(c.date, c.lang); got != c.want {
			t.Errorf("AC-11: formatDate(%q, %s) = %q, want %q", c.date, c.lang, got, c.want)
		}
	}
	if got := formatMonth("2026-12", "th"); got != "ธันวาคม 2569" {
		t.Errorf("AC-11: formatMonth = %q", got)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/notify ./cmd/vein-api
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
github.com/ChanatpakornS/Vein/src/server/internal/notify: no non-test Go files in src/server/internal/notify
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
# github.com/ChanatpakornS/Vein/src/server/internal/notify [github.com/ChanatpakornS/Vein/src/server/internal/notify.test]
internal/notify/text_internal_test.go:17:7: undefined: about
internal/notify/text_internal_test.go:18:13: undefined: digestShift
internal/notify/text_internal_test.go:25:17: undefined: messageText
internal/notify/text_internal_test.go:36:15: undefined: messageText
internal/notify/text_internal_test.go:41:15: undefined: messageText
internal/notify/text_internal_test.go:41:60: undefined: about
internal/notify/text_internal_test.go:54:13: undefined: formatDate
internal/notify/text_internal_test.go:58:12: undefined: formatMonth
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/notify [build failed]
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index b1bf21c..4e34c29 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -99,6 +99,8 @@ and refuses to start on a bad one:
 | `VEIN_TLS_CACHE_DIR` | unset: plain HTTP | Production: serve HTTPS on `VEIN_HTTPS_ADDR` with a Let's Encrypt certificate for each organisation's address, kept in this directory, which must survive restarts; serve creates it (mode 0700) and refuses to start if it cannot write there. `VEIN_ADDR` then defaults to `:80` and only answers the certificate challenges and redirects an organisation's address to HTTPS (any other Host gets 404). HTTPS needs TLS 1.2 or later. A certificate is asked for only for `<slug>.<base domain>` with a slug an organisation has. Every HTTPS answer carries `Strict-Transport-Security`. Not with the base domain `localhost` or `VEIN_WEB_DEV_URL`. |
 | `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
 | `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. |
+| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: pushing the notices that wait for LINE, and, from later tasks, the reminders before the cutoff and the daily digests. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. |
+| `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
 | `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
 
@@ -281,7 +283,8 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/auth` | Password and code hashing, credentials, sessions |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
 | `internal/audit` | The append-only audit log's writer |
-| `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels |
+| `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
+| `internal/notify` | The notification work no request does: pushing the outbox's notices to LINE, and the loop that serve runs |
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
 | `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |
@@ -348,11 +351,13 @@ rules; where the code departs from one, the rule names the exception.
    of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
    then `GRANT EXECUTE … TO vein_app`), and returns no more than its
    purpose needs, and not a set; the guard pins its body and all of these.
-   There are two: `org_by_slug` (migration 0006), which finds the
+   There are three: `org_by_slug` (migration 0006), which finds the
    organisation for a subdomain before anyone signs in and returns only its
-   ID, and `orgs_with_due_listings` (migration 0020), which finds the
+   ID; `orgs_with_due_listings` (migration 0020), which finds the
    organisations the cutoff sweep must visit and returns only their IDs, as
-   an array. Every view has `security_invoker`; otherwise it reads tables as its
+   an array; and `orgs_with_notice_work` (migration 0021), which finds the
+   organisations the notifier must visit, as `orgs_with_due_listings`
+   does. Every view has `security_invoker`; otherwise it reads tables as its
    owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
```

Change `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index 02e7d2f..a6be566 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -19,7 +19,11 @@
 //	                  VEIN_HTTPS_ADDR (default :443) with Let's Encrypt
 //	                  certificates for each organisation's address, and
 //	                  VEIN_ADDR (default :80) only answers the certificate
-//	                  challenges and redirects to HTTPS
+//	                  challenges and redirects to HTTPS; it expires listings
+//	                  at their cutoff every VEIN_SWEEP_INTERVAL, and does the
+//	                  notification work (reminders, digests, LINE pushes)
+//	                  every VEIN_NOTIFY_INTERVAL, pushing to LINE only with
+//	                  VEIN_LINE_PUSH=on
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api version  print the build's version
@@ -62,6 +66,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
+	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
@@ -203,7 +208,8 @@ func migrate(ctx context.Context, getenv func(string) string) error {
 // application role from VEIN_DATABASE_URL, until ctx ends; then it shuts
 // down within shutdownTimeout (see serveOn). It returns nil after a clean
 // shutdown. Once it listens, and until it returns, it expires listings at
-// their cutoff every sweepInterval, unless that is 0.
+// their cutoff every sweepInterval, and does the notification work every
+// notifyInterval, unless either is 0.
 //
 // serve opens its listener with listen, given ctx. If ready is not nil,
 // serve calls it with the address it listens on before it accepts
@@ -228,6 +234,14 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
 	}
+	notifyEvery, err := notifyInterval(getenv)
+	if err != nil {
+		return fmt.Errorf("serve: %w", err)
+	}
+	messenger, err := linePush(getenv)
+	if err != nil {
+		return fmt.Errorf("serve: %w", err)
+	}
 	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
 	if err != nil {
 		return err
@@ -240,16 +254,25 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	// Deferred before serveOn runs, so the pool outlives the shutdown that
 	// waits for requests using it.
 	defer pool.Close()
-	// The cutoff sweep (AC-31) starts once serve listens and runs until
-	// serve returns; stopping it and waiting for it, deferred after the
-	// pool's Close, come first.
+	// The cutoff sweep (AC-31) and the notifier (AC-47 to AC-49) start
+	// once serve listens and run until serve returns; stopping them and
+	// waiting for them, deferred after the pool's Close, come first.
+	cfg := notify.Config{Messenger: messenger, AppURL: appURLFor(deps.BaseDomain, addr)}
 	sweep := func() (stop func()) {
-		if every == 0 {
-			return func() {}
+		jobsCtx, cancel := context.WithCancel(ctx)
+		var waits []func()
+		if every != 0 {
+			waits = append(waits, trade.StartSweeper(jobsCtx, pool, every, time.Now, nil, slog.Default()))
+		}
+		if notifyEvery != 0 {
+			waits = append(waits, notify.Start(jobsCtx, pool, notifyEvery, time.Now, cfg, nil, slog.Default()))
+		}
+		return func() {
+			cancel()
+			for _, wait := range waits {
+				wait()
+			}
 		}
-		sweepCtx, cancel := context.WithCancel(ctx)
-		wait := trade.StartSweeper(sweepCtx, pool, every, time.Now, nil, slog.Default())
-		return func() { cancel(); wait() }
 	}
 
 	if tlsOn != nil {
@@ -460,6 +483,52 @@ func sweepInterval(getenv func(string) string) (time.Duration, error) {
 	return d, nil
 }
 
+// notifyInterval returns how often serve does the notification work
+// (AC-47 to AC-49), from VEIN_NOTIFY_INTERVAL: a Go duration, notify.Every
+// when unset, and 0 to turn the notifier off. It returns an error naming
+// the variable if it is not a duration or is negative.
+func notifyInterval(getenv func(string) string) (time.Duration, error) {
+	v := strings.TrimSpace(getenv("VEIN_NOTIFY_INTERVAL"))
+	if v == "" {
+		return notify.Every, nil
+	}
+	d, err := time.ParseDuration(v)
+	if err != nil || d < 0 {
+		return 0, errors.New("VEIN_NOTIFY_INTERVAL must be a duration, such as 30s, or 0 to turn the notifier off")
+	}
+	return d, nil
+}
+
+// linePush returns what the notifier pushes to LINE with, from
+// VEIN_LINE_PUSH: LINE's Messaging API for on, and nil, which pushes
+// nothing and leaves every notice in the app, when unset or off. Pushing
+// is off unless asked for, so no test or development server ever sends
+// LINE a message. It returns an error naming the variable for any other
+// value.
+func linePush(getenv func(string) string) (line.Messenger, error) {
+	switch strings.TrimSpace(getenv("VEIN_LINE_PUSH")) {
+	case "", "off":
+		return nil, nil
+	case "on":
+		return &line.MessagingClient{}, nil
+	}
+	return nil, errors.New("VEIN_LINE_PUSH must be on or off")
+}
+
+// appURLFor returns the app's address at an organisation's subdomain of
+// domain, which LINE messages link to: HTTPS, except on the development
+// domain localhost, which is plain HTTP on addr's port.
+func appURLFor(domain, addr string) func(slug string) string {
+	if domain != defaultBaseDomain {
+		return func(slug string) string { return "https://" + slug + "." + domain }
+	}
+	port := ""
+	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" && p != "80" {
+		port = ":" + p
+	}
+	return func(slug string) string { return "http://" + slug + "." + domain + port }
+}
+
 // loopbackHost reports whether host, from a URL or a listen address, is
 // this machine by name or loopback address: localhost, 127.0.0.1 or ::1.
 func loopbackHost(host string) bool {
```

Create `src/server/internal/notify/notify.go`:

```go
// Package notify does the notification work no request does (AC-47 to
// AC-49): it pushes the notices waiting in the outbox to people's linked
// LINE accounts, a notice to a person without LINE staying in the app
// (AC-10). A loop in vein-api serve runs it for every organisation with
// work.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
)

// Every is how often the server looks for notification work.
const Every = 30 * time.Second

// Config is what the notifier sends with.
type Config struct {
	// Messenger sends to LINE; nil pushes nothing, and the notices wait in
	// the app, as when serve runs without VEIN_LINE_PUSH.
	Messenger line.Messenger
	// AppURL returns the app's address at organisation slug's subdomain,
	// with no trailing slash, such as https://wattana.vein.example.
	AppURL func(slug string) string
}

// Done counts what a round did.
type Done struct {
	Pushed
}

func (d *Done) add(o Done) {
	d.Sent += o.Sent
	d.Unlinked += o.Unlinked
	d.NoChannel += o.NoChannel
	d.Failed += o.Failed
	d.Retrying += o.Retrying
}

// DueOrgs returns the organisations with notification work at now,
// through orgs_with_notice_work (migration 0021), which row-level
// security does not hide them from.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_notice_work($1)::text[]", now).Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with notification work: %w", err)
	}
	return ids, nil
}

// Round does the notification work of each organisation of orgs at now,
// each on its own, so that one organisation's failure leaves the others'
// work done. It stops before the next organisation once ctx ends, and
// returns what it did and every failure.
func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgs []string) (Done, error) {
	var done Done
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		p, err := PushOrg(ctx, pool, id, cfg.Messenger, cfg.AppURL, now)
		done.add(Done{Pushed: p})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return done, errors.Join(errs...)
}

// OrgLister returns the organisations with work at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// Start runs a round for the organisations due lists at once and then
// every interval, with clock's time, until ctx ends. It logs what each
// round sent or failed, and its errors, a panic among them, and carries
// on. A nil due lists every organisation DueOrgs finds. It returns a
// function that waits for it to stop, so the caller closes pool only after
// it has.
func Start(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time, cfg Config,
	due OrgLister, log *slog.Logger) (wait func()) {
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return DueOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			d, err := roundOnce(ctx, pool, cfg, clock(), due)
			if d != (Done{}) {
				log.InfoContext(ctx, "notify: round", "sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
					"failed", d.Failed, "retrying", d.Retrying)
			}
			if err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "notify: round", "err", err)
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

// roundOnce runs a round for the organisations due lists at now. It
// returns a panic in the round as an error, since nothing above the
// notifier's goroutine would recover it and the process would end.
func roundOnce(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, due OrgLister) (d Done, err error) {
	defer func() {
		if r := recover(); r != nil {
			d, err = Done{}, fmt.Errorf("notify round panicked: %v", r)
		}
	}()
	orgs, err := due(ctx, now)
	if err != nil {
		return Done{}, err
	}
	return Round(ctx, pool, cfg, now, orgs)
}
```

Create `src/server/internal/notify/push.go`:

```go
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// The outbox's bounds.
const (
	// MaxTries is how many times a notice is claimed before it fails.
	MaxTries = 5
	// MaxAge is how old a notice may be and still be pushed: an older one,
	// such as one that waited while pushing was off, fails instead, since
	// it would arrive too late to help.
	MaxAge = 24 * time.Hour
	// claimFor is how long a push owns the notices it claimed; after that,
	// as after a crash, the next push claims them again. The notice's ID
	// is LINE's retry key, so LINE takes a message once.
	claimFor = 5 * time.Minute
	// batch is the most notices one organisation pushes in one round.
	batch = 100
)

// retryAfter is how long a notice waits after its tries'th failed try.
func retryAfter(tries int) time.Duration {
	switch tries {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	}
	return time.Hour
}

// Pushed counts what one organisation's push did with its notices.
type Pushed struct {
	// Sent went to LINE.
	Sent int
	// Unlinked are in the app only: the person has no LINE linked (AC-10).
	Unlinked int
	// NoChannel are in the app only: the organisation has not connected
	// its LINE Official Account (AC-08).
	NoChannel int
	// Failed will not be tried again: LINE refused them, every try failed,
	// or they were older than MaxAge.
	Failed int
	// Retrying will be tried again.
	Retrying int
}

// job is one claimed notice and its message.
type job struct {
	id, to, text string
	tries        int
}

// due is the condition on notifications n that it waits for a push at $1.
const due = `n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= $1`

// PushOrg pushes the notices of organisation orgID that wait at now, at
// most batch of them, oldest first, through m, with the organisation's
// channel access token (AC-47). A notice to a person without LINE linked
// stays in the app (AC-10), as does every notice of an organisation that
// has not connected LINE (AC-08); one older than MaxAge fails.
//
// It claims the notices in one transaction, sends them holding none, and
// records each outcome in another, only for a notice still claimed by
// this push. A notice LINE did not take this time waits and is tried
// again, up to MaxTries; one LINE refused fails. A nil m pushes nothing.
func PushOrg(ctx context.Context, pool *db.AppPool, orgID string, m line.Messenger, appURL func(slug string) string,
	now time.Time) (Pushed, error) {
	var p Pushed
	if m == nil {
		return p, nil
	}
	var jobs []job
	var token string
	err := db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		var err error
		jobs, token, err = claim(ctx, tx, appURL, now, &p)
		return err
	})
	if err != nil {
		return p, fmt.Errorf("push organisation %s: %w", orgID, err)
	}
	if len(jobs) == 0 {
		return p, nil
	}
	results := make([]error, len(jobs))
	for i, j := range jobs {
		if ctx.Err() != nil {
			// The rest stay claimed and are claimed again after claimFor.
			results = results[:i]
			break
		}
		if j.text != "" {
			results[i] = m.Push(ctx, token, j.to, j.id, j.text)
		}
	}
	err = db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
		return record(ctx, tx, jobs[:len(results)], results, now, &p)
	})
	if err != nil {
		return p, fmt.Errorf("push organisation %s: record: %w", orgID, err)
	}
	return p, nil
}

// claim settles the waiting notices of the organisation tx is scoped to
// that will not be pushed, claims up to batch of the rest, and returns
// their messages and the channel's token.
func claim(ctx context.Context, tx pgx.Tx, appURL func(string) string, now time.Time, p *Pushed) ([]job, string, error) {
	ch, err := line.GetChannel(ctx, tx)
	if errors.Is(err, line.ErrNoChannel) {
		n, err := settle(ctx, tx, "no_channel", "true", now)
		p.NoChannel += n
		return nil, "", err
	}
	if err != nil {
		return nil, "", err
	}
	n, err := settle(ctx, tx, "failed", "(n.created_at <= $2 OR n.push_tries >= $3)", now, now.Add(-MaxAge), MaxTries)
	p.Failed += n
	if err != nil {
		return nil, "", err
	}
	n, err = settle(ctx, tx, "unlinked",
		"NOT EXISTS (SELECT 1 FROM line_links k WHERE k.org_id = n.org_id AND k.person_id = n.person_id)", now)
	p.Unlinked += n
	if err != nil {
		return nil, "", err
	}
	o, err := org.Get(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	s, err := org.GetSettings(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	rows, err := tx.Query(ctx, `
		UPDATE notifications n SET push_state = 'sending', push_tries = n.push_tries + 1, push_after = $2
		WHERE n.id IN (SELECT n.id FROM notifications n WHERE `+due+` ORDER BY n.created_at, n.id LIMIT $3
		               FOR UPDATE SKIP LOCKED)
		RETURNING n.id::text`, now, now.Add(claimFor), batch)
	if err != nil {
		return nil, "", fmt.Errorf("claim notices: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, "", fmt.Errorf("claim notices: %w", err)
	}
	if len(ids) == 0 {
		return nil, "", nil
	}
	jobs, err := messages(ctx, tx, ids, s.DefaultLanguage, appURL(o.Slug))
	if err != nil {
		return nil, "", err
	}
	return jobs, ch.MessagingToken, nil
}

// settle moves the waiting notices for which cond, a fixed SQL condition
// on n with args after now as $2 on, holds to state, and returns how many
// it moved.
func settle(ctx context.Context, tx pgx.Tx, state, cond string, now time.Time, args ...any) (int, error) {
	tag, err := tx.Exec(ctx, `UPDATE notifications n SET push_state = '`+state+`', push_after = NULL
		WHERE `+due+` AND `+cond, append([]any{now}, args...)...)
	if err != nil {
		return 0, fmt.Errorf("settle notices as %s: %w", state, err)
	}
	return int(tag.RowsAffected()), nil
}

// messages returns the message of each claimed notice of ids, in lang,
// leading to the app at appURL.
func messages(ctx context.Context, tx pgx.Tx, ids []string, lang, appURL string) ([]job, error) {
	rows, err := tx.Query(ctx, `
		SELECT n.id::text, n.kind, n.push_tries, k.line_user_id, coalesce(n.shift_id::text, ''),
		       coalesce(t.code, ''), coalesce(s.shift_date::text, ''), coalesce(su.name, ''),
		       coalesce(r.unit_id::text, ''), coalesce(ru.name, ''), coalesce(to_char(r.month, 'YYYY-MM'), ''),
		       coalesce(rej.reason, ''), n.payload
		FROM notifications n
		JOIN line_links k ON k.org_id = n.org_id AND k.person_id = n.person_id
		LEFT JOIN shifts s ON s.org_id = n.org_id AND s.id = n.shift_id
		LEFT JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
		LEFT JOIN units su ON su.org_id = s.org_id AND su.id = s.unit_id
		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
		LEFT JOIN units ru ON ru.org_id = r.org_id AND ru.id = r.unit_id
		LEFT JOIN LATERAL (
		    SELECT q.reason FROM trade_requests q JOIN listings l ON l.org_id = q.org_id AND l.id = q.listing_id
		    WHERE n.kind = 'trade.rejected' AND l.shift_id = n.shift_id AND q.requester_id = n.person_id
		      AND q.state = 'rejected'
		    ORDER BY q.closed_at DESC LIMIT 1) rej ON true
		WHERE n.id = ANY ($1::uuid[])
		ORDER BY n.created_at, n.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read notices to push: %w", err)
	}
	type row struct {
		job
		kind    notice.Kind
		a       about
		shift   shiftParts
		payload []byte
	}
	read, err := pgx.CollectRows(rows, func(cr pgx.CollectableRow) (row, error) {
		var r row
		err := cr.Scan(&r.id, &r.kind, &r.tries, &r.to, &r.a.ShiftID, &r.shift.Code, &r.shift.Date, &r.shift.Unit,
			&r.a.UnitID, &r.a.UnitName, &r.a.Month, &r.a.Reason, &r.payload)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("read notices to push: %w", err)
	}
	jobs := make([]job, 0, len(read))
	for _, r := range read {
		r.a.Shift = label(r.shift, lang)
		if r.kind == notice.KindDigest {
			if r.a.Digest, r.a.Total, err = digestShifts(ctx, tx, r.payload, lang); err != nil {
				return nil, err
			}
		}
		// A kind with no words, which no correct build queues, has no text,
		// and fails rather than send an empty message.
		r.job.text, _ = messageText(r.kind, lang, r.a, appURL)
		jobs = append(jobs, r.job)
	}
	return jobs, nil
}

// digestShifts returns the shifts a digest's payload names that are still
// there, each with its label in lang, in the payload's order, and how many
// listings it counted.
func digestShifts(ctx context.Context, tx pgx.Tx, payload []byte, lang string) ([]digestShift, int, error) {
	var p struct {
		ShiftIDs []string `json:"shiftIds"`
		Total    int      `json:"total"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, 0, fmt.Errorf("read digest: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id::text, t.code, s.shift_date::text, u.name
		FROM unnest($1::uuid[]) WITH ORDINALITY AS d(id, n)
		JOIN shifts s ON s.id = d.id
		JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		ORDER BY d.n`, p.ShiftIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("read digest shifts: %w", err)
	}
	shifts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (digestShift, error) {
		var d digestShift
		var sp shiftParts
		err := row.Scan(&d.ID, &sp.Code, &sp.Date, &sp.Unit)
		d.Label = label(sp, lang)
		return d, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("read digest shifts: %w", err)
	}
	return shifts, p.Total, nil
}

// record writes each claimed notice's outcome, results[i] for jobs[i],
// where the notice is still this push's claim.
func record(ctx context.Context, tx pgx.Tx, jobs []job, results []error, now time.Time, p *Pushed) error {
	for i, j := range jobs {
		state, after := "sent", (*time.Time)(nil)
		switch err := results[i]; {
		case j.text == "":
			state = "failed"
		case err == nil:
		case errors.Is(err, line.ErrPushFailed) && j.tries < MaxTries:
			state = "pending"
			t := now.Add(retryAfter(j.tries))
			after = &t
		default:
			state = "failed"
		}
		tag, err := tx.Exec(ctx, `
			UPDATE notifications SET push_state = $3, push_after = $4,
			       pushed_at = CASE WHEN $3 = 'sent' THEN $5::timestamptz END
			WHERE id = $1 AND push_state = 'sending' AND push_tries = $2`, j.id, j.tries, state, after, now)
		if err != nil {
			return fmt.Errorf("record push of notice %s: %w", j.id, err)
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		switch state {
		case "sent":
			p.Sent++
		case "pending":
			p.Retrying++
		default:
			p.Failed++
		}
	}
	return nil
}
```

Create `src/server/internal/notify/text.go`:

```go
package notify

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// about is what a notice's message names: its shift, or its roster's unit
// and month, the reason a taker's trade was rejected, or a digest's shifts.
type about struct {
	ShiftID string
	// Shift names the shift: its code, date and unit, as Label gives it.
	Shift string
	// UnitID, UnitName and Month, YYYY-MM, are a roster notice's.
	UnitID, UnitName, Month string
	// Reason is why the reader's request was rejected; empty for anyone
	// else.
	Reason string
	// Digest are a digest's shifts, each with its label, and Total how many
	// listings it counted.
	Digest []digestShift
	Total  int
}

type digestShift struct{ ID, Label string }

// shiftParts are what names a shift in a message.
type shiftParts struct {
	Code string
	Date string // YYYY-MM-DD
	Unit string
}

// thaiMonths and englishMonths are the months' short names.
var (
	thaiMonths = [12]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	thaiFull   = [12]string{"มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม",
		"กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"}
)

// formatDate writes date, YYYY-MM-DD, as people read it in lang: Thai with
// the Buddhist-era year (AC-11), such as 12 พ.ย. 2569, or English, such as
// 12 Nov 2026. A date it cannot read is written as it is.
func formatDate(date, lang string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	if lang == "th" {
		return fmt.Sprintf("%d %s %d", d.Day(), thaiMonths[d.Month()-1], d.Year()+543)
	}
	return d.Format("2 Jan 2006")
}

// formatMonth writes month, YYYY-MM, as people read it in lang, such as
// พฤศจิกายน 2569 or November 2026.
func formatMonth(month, lang string) string {
	d, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	if lang == "th" {
		return fmt.Sprintf("%s %d", thaiFull[d.Month()-1], d.Year()+543)
	}
	return d.Format("January 2006")
}

// label names a shift in lang: its code, date and unit, such as
// ช 12 พ.ย. 2569 Ward 5A.
func label(p shiftParts, lang string) string {
	return strings.Join([]string{p.Code, formatDate(p.Date, lang), p.Unit}, " ")
}

// words are each kind's message, in Thai and English; %[1]s is the shift,
// and for a published roster, %[1]s is the unit and %[2]s the month.
var words = map[string]map[notice.Kind]string{
	"th": {
		notice.KindRosterPublished: "ตารางเวรของ %[1]s เดือน %[2]s เผยแพร่แล้ว",
		notice.KindTradeRequested:  "มีคนขอรับเวร %[1]s ของคุณ",
		notice.KindTradePicked:     "เลือกผู้รับเวร %[1]s แล้ว รอการอนุมัติ",
		notice.KindTradeApproved:   "อนุมัติการเปลี่ยนเวร %[1]s แล้ว",
		notice.KindTradeRejected:   "ไม่อนุมัติการเปลี่ยนเวร %[1]s",
		notice.KindTradeDeclined:   "คำขอรับเวร %[1]s ของคุณไม่ได้รับเลือก",
		notice.KindTradeCancelled:  "ยกเลิกการประกาศเวร %[1]s แล้ว",
		notice.KindTradeExpired:    "การประกาศเวร %[1]s หมดเวลาแล้ว",
		notice.KindTradeFYI:        "แจ้งเพื่อทราบ: บุคลากรในหน่วยของคุณรับเวร %[1]s",
		notice.KindShiftReassigned: "มีการมอบหมายเวร %[1]s ใหม่",
		notice.KindTradeReminder:   "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร %[1]s ซึ่งรอคุณดำเนินการ",
	},
	"en": {
		notice.KindRosterPublished: "The %[1]s roster for %[2]s is published.",
		notice.KindTradeRequested:  "Someone requested your shift %[1]s.",
		notice.KindTradePicked:     "A taker was picked for %[1]s; it waits for approval.",
		notice.KindTradeApproved:   "The trade of %[1]s is approved.",
		notice.KindTradeRejected:   "The trade of %[1]s was rejected.",
		notice.KindTradeDeclined:   "Your request for %[1]s was declined.",
		notice.KindTradeCancelled:  "The listing of %[1]s was cancelled.",
		notice.KindTradeExpired:    "The listing of %[1]s reached its cutoff.",
		notice.KindTradeFYI:        "For your information: someone of your unit took %[1]s.",
		notice.KindShiftReassigned: "%[1]s was reassigned.",
		notice.KindTradeReminder:   "%[1]s reaches its trade cutoff in 12 hours and waits on you.",
	},
}

// The words around a message's parts.
var (
	reasonWords = map[string]string{"th": "เหตุผล: ", "en": "Reason: "}
	digestWords = map[string]string{"th": "เวรว่างใหม่ที่คุณรับได้ %d เวร", "en": "%d new open shifts you can book"}
	moreWords   = map[string]string{"th": "และอีก %d เวร", "en": "and %d more"}
	shiftGone   = map[string]string{"th": "เวรที่ถูกลบแล้ว", "en": "a removed shift"}
)

// messageText returns the message of a notice of kind k about a, in lang, th or
// en, with the address of the app at appURL, such as
// https://wattana.vein.example. Each message leads to the vein detail of
// its shift (AC-47), a published roster to the roster, and a digest to
// each shift it names and to Open for me. A kind it has no words for
// returns false.
func messageText(k notice.Kind, lang string, a about, appURL string) (string, bool) {
	if lang != "th" {
		lang = "en"
	}
	switch k {
	case notice.KindDigest:
		return digestText(lang, a, appURL), true
	case notice.KindRosterPublished:
		q := url.Values{"unit": {a.UnitID}, "month": {a.Month}}
		return fmt.Sprintf(words[lang][k], a.UnitName, formatMonth(a.Month, lang)) + "\n" + appURL + "/roster?" + q.Encode(), true
	}
	w, ok := words[lang][k]
	if !ok {
		return "", false
	}
	if a.ShiftID == "" {
		// The shift was removed (AC-17); the message still says what happened.
		return fmt.Sprintf(w, shiftGone[lang]), true
	}
	text := fmt.Sprintf(w, a.Shift)
	if a.Reason != "" {
		text += "\n" + reasonWords[lang] + a.Reason
	}
	return text + "\n" + veinLink(appURL, a.ShiftID), true
}

// digestText lists a digest's shifts, each with its link, then how many
// more there are, and Open for me.
func digestText(lang string, a about, appURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, digestWords[lang], a.Total)
	for _, s := range a.Digest {
		b.WriteString("\n• " + s.Label + " " + veinLink(appURL, s.ID))
	}
	if more := a.Total - len(a.Digest); more > 0 {
		b.WriteString("\n" + fmt.Sprintf(moreWords[lang], more))
	}
	b.WriteString("\n" + appURL + "/shifts?tab=open")
	return b.String()
}

// veinLink is the address of shift shiftID's vein detail in the app.
func veinLink(appURL, shiftID string) string {
	return appURL + "/shifts/detail?" + url.Values{"id": {shiftID}}.Encode()
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./internal/notify ./cmd/vein-api
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/main.go \
  src/server/cmd/vein-api/main_acceptance_test.go \
  src/server/cmd/vein-api/main_test.go \
  src/server/cmd/vein-api/notify_test.go \
  src/server/internal/notify/fixture_test.go \
  src/server/internal/notify/notify.go \
  src/server/internal/notify/push.go \
  src/server/internal/notify/push_test.go \
  src/server/internal/notify/text.go \
  src/server/internal/notify/text_internal_test.go
git commit -m "<ticket> feat: push notices through LINE"
```

---

### Task 4: Remind 12 hours before the cutoff (AC-47)

The reminder (D7): 12 hours before a listing's cutoff, whoever its trade
waits on is told once, in the app and through LINE.

- **`trade.RemindDue`** finds the open and pending listings of published
  rosters whose cutoff is 12 hours away or less and not reached, that wait
  on someone: an open release with an active request waits on its holder
  to pick; a pending release on the approvers it is routed to; an open
  vacancy with an active request on the approvers its requesters are
  routed to. It locks each (`SKIP LOCKED`), sends `trade.reminder`, and
  stamps `reminded_at`, so each listing is reminded about once.
- **`notify`**'s round gives the reminders and then pushes them, in one
  transaction per organisation; a failed reminder does not stop the
  pushes.

**Files:**
- Create: `src/server/internal/trade/remind.go`
- Modify: `src/server/internal/notify/notify.go`
- Test: `src/server/internal/trade/remind_test.go`, `src/server/internal/notify/remind_test.go`, `src/server/internal/notify/fixture_test.go`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/notify/fixture_test.go`:

```diff
diff --git a/src/server/internal/notify/fixture_test.go b/src/server/internal/notify/fixture_test.go
index 34af219..02f57c6 100644
--- a/src/server/internal/notify/fixture_test.go
+++ b/src/server/internal/notify/fixture_test.go
@@ -168,3 +168,46 @@ func testLogger(t *testing.T) *slog.Logger {
 	t.Helper()
 	return slog.New(slog.NewTextHandler(io.Discard, nil))
 }
+
+// shiftAt commits Ann's shift starting at start, of a shift type of its
+// own, in Ward 5A's published roster for start's month, and returns its
+// ID.
+func (f fixture) shiftAt(t *testing.T, start time.Time) string {
+	t.Helper()
+	var id string
+	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
+		ctx := context.Background()
+		loc, err := roster.Location(f.org.TimeZone)
+		if err != nil {
+			return err
+		}
+		local := start.In(loc)
+		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ด", Label: "Night", Start: local.Hour()*60 + local.Minute(),
+			Length: 8 * 60, Colour: "#000080", TrackID: f.ann.TrackID})
+		if err != nil {
+			return err
+		}
+		tree, err := org.LoadTree(ctx, tx)
+		if err != nil {
+			return err
+		}
+		m := roster.MonthAt(local, loc)
+		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, m)
+		if err != nil {
+			return err
+		}
+		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, local.Format(time.DateOnly), st,
+			f.ann, "")
+		if err != nil {
+			return err
+		}
+		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
+		if err != nil {
+			return err
+		}
+		id = added[0].ID
+		_, _, err = roster.Publish(ctx, tx, r.ID)
+		return err
+	})
+	return id
+}
```

Create `src/server/internal/notify/remind_test.go`:

```go
package notify_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-47: the notifier finds an organisation with a trade 12 hours from
// its cutoff and an action pending, reminds the holder once, and pushes
// the reminder to their LINE.
func TestAC47TheNotifierRemindsAndPushesTheReminder(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	// The cutoff is 24 hours before the start, so 30 hours before it the
	// cutoff is 6 hours away: inside the 12 hours of the reminder. The
	// clock is the real one, as the outbox pushes only fresh notices.
	now := time.Now().Truncate(time.Minute)
	shift := f.shiftAt(t, now.Add(30*time.Hour))
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		l, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, now)
		if err != nil {
			return err
		}
		_, _, err = trade.MakeRequest(ctx, tx, f.ben.ID, l.ID, now)
		return err
	})
	orgs, err := notify.DueOrgs(context.Background(), pool, now)
	if err != nil || !slices.Contains(orgs, f.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want the organisation", orgs, err)
	}
	m := &linetest.Messenger{}
	cfg := notify.Config{Messenger: m, AppURL: appURL}
	d, err := notify.Round(context.Background(), pool, cfg, now, []string{f.org.ID})
	if err != nil || d.Reminded != 1 {
		t.Fatalf("Round = %+v, %v; want one reminder", d, err)
	}
	var reminders int
	for _, p := range m.To(f.lineOf[f.ann.ID]) {
		if strings.HasPrefix(p.Text, "อีก 12 ชั่วโมงจะถึงเวลาปิดรับเปลี่ยนเวร ") &&
			strings.HasSuffix(p.Text, "/shifts/detail?id="+shift) {
			reminders++
		}
	}
	if reminders != 1 {
		t.Errorf("AC-47: Ann's pushes = %+v, want one reminder", m.To(f.lineOf[f.ann.ID]))
	}
	if d, err := notify.Round(context.Background(), pool, cfg, now.Add(time.Minute), []string{f.org.ID}); err != nil ||
		d.Reminded != 0 {
		t.Errorf("AC-47: a second round = %+v, %v; want no reminder", d, err)
	}
}
```

Create `src/server/internal/trade/remind_test.go`:

```go
package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// remindDue runs trade.RemindDue at now in a committed transaction and
// returns how many listings it reminded about.
func (f fixture) remindDue(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.RemindDue(ctx, tx, now)
		return err
	})
	return n
}

// reminded returns who of people was reminded about shiftID, by name.
func (f fixture) reminded(t *testing.T, shiftID string, people ...people.Person) []string {
	t.Helper()
	var got []string
	for _, p := range people {
		for _, n := range f.notices(t, p) {
			if n.Kind == notice.KindTradeReminder && n.ShiftID == shiftID {
				got = append(got, p.Name)
			}
		}
	}
	return got
}

// AC-47: 12 hours before the cutoff, with an action still pending, Vein
// reminds the holder who has to pick, or the approvers who have to decide,
// once.
func TestAC47TwelveHoursBeforeTheCutoffWhoeverATradeWaitsOnIsReminded(t *testing.T) {
	f := newFixture(t)
	everyone := []people.Person{f.ann, f.cat, f.dee, f.pat, f.sam, f.oli}
	// Each shift starts at 07:00 on its day; the cutoff is 24 hours before,
	// and the reminder 12 hours before that: 19:00 two days before.
	toPick := f.shift(t, f.ward, f.ann, f.morning, 10)
	open, err := f.release(t, f.ann, toPick, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, open.ID); err != nil {
		t.Fatal(err)
	}
	toDecide := f.shift(t, f.ward, f.ann, f.morning, 12)
	f.picked(t, f.ann, toDecide, f.dee)
	unasked := f.shift(t, f.ward, f.ann, f.morning, 14)
	if _, err := f.release(t, f.ann, unasked, trade.Offer{}, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	vacancy, vacant, err := f.post(t, f.pat, trade.Vacancy{UnitID: f.ward.ID, Date: "2026-11-16", TypeID: f.morning.ID}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, vacancy.ID); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-47/more than 12 hours before the cutoff no one is reminded", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 18)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
	})
	t.Run("AC-47/12 hours before the cutoff the holder is reminded to pick", func(t *testing.T) {
		if n := f.remindDue(t, at(8, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, toPick, everyone...); !slices.Equal(got, []string{"Ann"}) {
			t.Errorf("reminded = %v, want Ann", got)
		}
	})
	t.Run("AC-47/a listing is reminded about once", func(t *testing.T) {
		if n := f.remindDue(t, at(9, 6)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, toPick, everyone...); len(got) != 1 {
			t.Errorf("reminded = %v, want Ann once", got)
		}
	})
	t.Run("AC-47/a pending trade's approvers are reminded to decide", func(t *testing.T) {
		if n := f.remindDue(t, at(10, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, toDecide, everyone...); !slices.Equal(got, []string{"Pat"}) {
			t.Errorf("reminded = %v, want Pat, the ward's approver", got)
		}
	})
	t.Run("AC-47/a listing no one asked for waits on no one", func(t *testing.T) {
		if n := f.remindDue(t, at(12, 19)); n != 0 {
			t.Errorf("RemindDue = %d, want 0", n)
		}
		if got := f.reminded(t, unasked, everyone...); len(got) != 0 {
			t.Errorf("reminded = %v, want no one", got)
		}
	})
	t.Run("AC-47/a vacancy's approvers are reminded to pick", func(t *testing.T) {
		if n := f.remindDue(t, at(14, 19)); n != 1 {
			t.Errorf("RemindDue = %d, want 1", n)
		}
		if got := f.reminded(t, vacant.ID, everyone...); !slices.Equal(got, []string{"Pat"}) {
			t.Errorf("reminded = %v, want Pat", got)
		}
	})
}

// AC-47: once the cutoff is reached the listing expires instead; it is not
// reminded about.
func TestAC47NoReminderAtOrAfterTheCutoff(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.remindDue(t, at(9, 7)); n != 0 {
		t.Errorf("AC-47: RemindDue at the cutoff = %d, want 0", n)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/trade ./internal/notify
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/notify_test [github.com/ChanatpakornS/Vein/src/server/internal/notify.test]
internal/notify/remind_test.go:45:21: d.Reminded undefined (type notify.Done has no field or method Reminded)
internal/notify/remind_test.go:59:5: d.Reminded undefined (type notify.Done has no field or method Reminded)
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/notify [build failed]
# github.com/ChanatpakornS/Vein/src/server/internal/trade_test [github.com/ChanatpakornS/Vein/src/server/internal/trade.test]
internal/trade/remind_test.go:23:18: undefined: trade.RemindDue
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/trade [build failed]
FAIL
```

- [ ] **Step 3: Write the code**

Change `src/server/internal/notify/notify.go`:

```diff
diff --git a/src/server/internal/notify/notify.go b/src/server/internal/notify/notify.go
index 69c3802..7930f47 100644
--- a/src/server/internal/notify/notify.go
+++ b/src/server/internal/notify/notify.go
@@ -1,8 +1,8 @@
 // Package notify does the notification work no request does (AC-47 to
-// AC-49): it pushes the notices waiting in the outbox to people's linked
-// LINE accounts, a notice to a person without LINE staying in the app
-// (AC-10). A loop in vein-api serve runs it for every organisation with
-// work.
+// AC-49): it reminds whoever a trade waits on 12 hours before its cutoff,
+// and pushes the notices waiting in the outbox to people's linked LINE
+// accounts, a notice to a person without LINE staying in the app (AC-10).
+// A loop in vein-api serve runs it for every organisation with work.
 package notify
 
 import (
@@ -12,8 +12,11 @@ import (
 	"log/slog"
 	"time"
 
+	"github.com/jackc/pgx/v5"
+
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
+	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
 // Every is how often the server looks for notification work.
@@ -31,10 +34,13 @@ type Config struct {
 
 // Done counts what a round did.
 type Done struct {
+	// Reminded is how many listings' reminders were given.
+	Reminded int
 	Pushed
 }
 
 func (d *Done) add(o Done) {
+	d.Reminded += o.Reminded
 	d.Sent += o.Sent
 	d.Unlinked += o.Unlinked
 	d.NoChannel += o.NoChannel
@@ -55,8 +61,10 @@ func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, er
 
 // Round does the notification work of each organisation of orgs at now,
 // each on its own, so that one organisation's failure leaves the others'
-// work done. It stops before the next organisation once ctx ends, and
-// returns what it did and every failure.
+// work done: it gives the reminders due, in one transaction, and then
+// pushes the notices waiting, those reminders among them. It stops before
+// the next organisation once ctx ends, and returns what it did and every
+// failure.
 func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgs []string) (Done, error) {
 	var done Done
 	var errs []error
@@ -64,15 +72,37 @@ func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, org
 		if ctx.Err() != nil {
 			break
 		}
-		p, err := PushOrg(ctx, pool, id, cfg.Messenger, cfg.AppURL, now)
-		done.add(Done{Pushed: p})
+		d, err := orgRound(ctx, pool, cfg, now, id)
+		done.add(d)
 		if err != nil {
-			errs = append(errs, err)
+			errs = append(errs, fmt.Errorf("notify organisation %s: %w", id, err))
 		}
 	}
 	return done, errors.Join(errs...)
 }
 
+// orgRound does organisation orgID's notification work at now. A failed
+// reminder leaves the push to go ahead.
+func orgRound(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgID string) (Done, error) {
+	var d Done
+	var errs []error
+	err := db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
+		var err error
+		d.Reminded, err = trade.RemindDue(ctx, tx, now)
+		return err
+	})
+	if err != nil {
+		d.Reminded = 0
+		errs = append(errs, err)
+	}
+	p, err := PushOrg(ctx, pool, orgID, cfg.Messenger, cfg.AppURL, now)
+	d.Pushed = p
+	if err != nil {
+		errs = append(errs, err)
+	}
+	return d, errors.Join(errs...)
+}
+
 // OrgLister returns the organisations with work at now.
 type OrgLister func(ctx context.Context, now time.Time) ([]string, error)
 
@@ -95,7 +125,7 @@ func Start(ctx context.Context, pool *db.AppPool, interval time.Duration, clock
 		for {
 			d, err := roundOnce(ctx, pool, cfg, clock(), due)
 			if d != (Done{}) {
-				log.InfoContext(ctx, "notify: round", "sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
+				log.InfoContext(ctx, "notify: round", "reminded", d.Reminded, "sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
 					"failed", d.Failed, "retrying", d.Retrying)
 			}
 			if err != nil && ctx.Err() == nil {
```

Create `src/server/internal/trade/remind.go`:

```go
package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// RemindBefore is how long before a listing's cutoff Vein reminds whoever
// its trade waits on (AC-47).
const RemindBefore = 12 * time.Hour

// RemindDue reminds whoever each active listing of the organisation tx is
// scoped to waits on, once, when its cutoff is RemindBefore away or less
// at now and not yet reached (AC-47): the holder of an open release with
// an active request, who has to pick; the approvers a pending release is
// routed to, who have to decide; and the approvers an open vacancy with an
// active request is routed to, whose pick is the decision. A listing with
// no request waits on no one. It returns how many listings it reminded
// about.
//
// It locks each due listing, skipping one another transaction holds,
// which the next round reminds about if it is still due, and records the
// reminder on the listing (reminded_at), so each listing is reminded about
// once. Only listings of published rosters are reminded about, as only
// those can be decided.
func RemindDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.id::text FROM listings l
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN rosters ro ON ro.org_id = s.org_id AND ro.id = s.roster_id AND ro.status = 'published'
		JOIN orgs o ON o.id = l.org_id
		WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) - make_interval(secs => $2) <= $1
		  AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > $1
		  AND (l.state = 'pending' OR EXISTS (
		      SELECT 1 FROM trade_requests q WHERE q.org_id = l.org_id AND q.listing_id = l.id AND q.state = 'active'))
		ORDER BY s.starts_at, l.id`, now, RemindBefore.Seconds())
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("remind due: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		return 0, err
	}
	holders, err := rbac.HoldersOf(ctx, tx, rbac.ApproveTrade)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		reminded, err := remind(ctx, tx, tree, holders, id, now)
		if err != nil {
			return n, err
		}
		if reminded {
			n++
		}
	}
	return n, nil
}

// remind locks listing id, skipping it if another transaction holds it,
// tells whoever it waits on, and records the reminder at now. It reports whether
// it reminded anyone.
func remind(ctx context.Context, tx pgx.Tx, tree *org.Tree, holders []rbac.Holder, id string, now time.Time) (bool, error) {
	l, err := scanListing(tx.QueryRow(ctx, "SELECT "+listingColumns+
		" FROM listings WHERE id = $1 AND state IN ('open', 'pending') AND reminded_at IS NULL FOR UPDATE SKIP LOCKED", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("remind: lock listing: %w", err)
	}
	var unitID, holderID string
	var takers []string
	if err := tx.QueryRow(ctx, `
		SELECT s.unit_id::text, coalesce(s.holder_id::text, ''), ARRAY(
		    SELECT q.requester_id::text FROM trade_requests q
		    WHERE q.org_id = s.org_id AND q.listing_id = $1 AND q.state IN ('active', 'picked') ORDER BY q.created_at, q.id)
		FROM shifts s WHERE s.id = $2`, l.ID, l.ShiftID).Scan(&unitID, &holderID, &takers); err != nil {
		return false, fmt.Errorf("remind: read shift: %w", err)
	}
	var to []string
	switch {
	case l.Kind == KindRelease && l.State == Open:
		to = nonEmpty([]string{holderID})
	case l.Kind == KindRelease && l.State == Pending:
		picked := ""
		if err := tx.QueryRow(ctx, "SELECT requester_id::text FROM trade_requests WHERE id = $1",
			l.PickedRequestID).Scan(&picked); err != nil {
			return false, fmt.Errorf("remind: read pick: %w", err)
		}
		if to, err = Route(tree, holders, unitID, holderID, picked); err != nil {
			return false, err
		}
	default: // an open vacancy: each requester's approvers
		for _, taker := range takers {
			routed, err := Route(tree, holders, unitID, taker)
			if err != nil {
				return false, err
			}
			to = append(to, routed...)
		}
		to = unique(to)
	}
	if _, err := notice.About(ctx, tx, notice.KindTradeReminder, l.ShiftID, to); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "UPDATE listings SET reminded_at = $2 WHERE id = $1", l.ID, now); err != nil {
		return false, fmt.Errorf("remind: %w", err)
	}
	return len(to) > 0, nil
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/trade ./internal/notify
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/internal/notify/fixture_test.go \
  src/server/internal/notify/notify.go \
  src/server/internal/notify/remind_test.go \
  src/server/internal/trade/remind.go \
  src/server/internal/trade/remind_test.go
git commit -m "<ticket> feat: remind 12 hours before the cutoff"
```

---

### Task 5: Send the daily digest (AC-49)

The daily digest (D8): a person who opts in gets one message a day, at the
time they choose (18:00 unless they change it), listing the new open
shifts they can request.

- **`notice`**: `Subscribe`, `Unsubscribe`, `GetSubscription`;
  `LockDueDigests` locks the subscriptions due at a local date and time,
  and `DigestSent` records the day and what the digest covered.
- **`trade.DigestDue`** gives each due person, once per local day, a
  digest of the listings Open for me shows them as requestable that were
  listed since their last digest, or since they opted in, up to six weeks
  ahead. A person with nothing new, inactive, or without
  `trade.participate` gets none that day. It reads the database's clock,
  which stamps the listings, less a minute, so a listing committed late is
  in the next digest, never in none.
- **The notifier** gives the digests after the reminders, and pushes them.
- **`GET` and `PUT /api/v1/digest`** read and set the person's choice; a
  time that is not `HH:MM` is 422 `digest_time_invalid`. A digest in the
  app says how many shifts it names (`count`).

**Files:**
- Create: `src/server/internal/notice/subscription.go`, `src/server/internal/trade/digest.go`, `src/server/internal/httpapi/digest.go`
- Modify: `src/server/internal/notify/notify.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/notices.go`, `src/server/internal/httpapi/openapi.json`, `src/web/src/i18n/th.json`, `src/web/src/i18n/en.json`, `src/server/README.md`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/trade/digest_test.go`, `src/server/internal/notify/digest_test.go`, `src/server/internal/httpapi/digest_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/digest_test.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-49: a person opts in to the daily digest, changes its time, and opts
// out, over the API.
func TestAC49APersonChoosesTheirDigestOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	for _, step := range []struct {
		name string
		put  any
		want digestBody
	}{
		{"AC-49/no one is opted in at first, at 18:00", nil, digestBody{SendAt: "18:00"}},
		{"AC-49/opting in", digestBody{Subscribed: true, SendAt: "18:00"}, digestBody{Subscribed: true, SendAt: "18:00"}},
		{"AC-49/changing the time", digestBody{Subscribed: true, SendAt: "07:30"}, digestBody{Subscribed: true, SendAt: "07:30"}},
		{"AC-49/opting out", digestBody{SendAt: "07:30"}, digestBody{SendAt: "18:00"}},
	} {
		t.Run(step.name, func(t *testing.T) {
			if step.put != nil {
				if got := decodeBody[digestBody](t, c.mustDo(http.MethodPut, "/api/v1/digest", step.put, http.StatusOK)); got != step.want {
					t.Errorf("PUT = %+v, want %+v", got, step.want)
				}
			}
			if got := decodeBody[digestBody](t, c.mustDo(http.MethodGet, "/api/v1/digest", nil, http.StatusOK)); got != step.want {
				t.Errorf("GET = %+v, want %+v", got, step.want)
			}
		})
	}
	for _, bad := range []digestBody{{Subscribed: true, SendAt: "25:00"}, {Subscribed: true}, {SendAt: "6pm"}} {
		t.Run("AC-49/refuses "+bad.SendAt, func(t *testing.T) {
			expectError(t, c.do(http.MethodPut, "/api/v1/digest", bad), http.StatusUnprocessableEntity, "digest_time_invalid")
		})
	}
	t.Run("AC-49/without a session", func(t *testing.T) {
		expectError(t, f.client(t).do(http.MethodGet, "/api/v1/digest", nil), http.StatusUnauthorized, "no_session")
	})
}

// AC-49: a digest in the app says how many listings it names.
func TestAC49ADigestNoticeCountsItsListings(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	r := setUpRostered(t, f)
	s := r.addShift(t, r.ann, r.morning, 3)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := notice.Digest(context.Background(), tx, r.ann.ID, []string{s.ID, s.ID})
		return err
	})
	got := decodeBody[noticesBody](t, f.signedIn(t, r.ann).mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	if len(got.Notices) != 1 || got.Notices[0].Kind != notice.KindDigest || got.Notices[0].Count != 2 || got.Notices[0].ShiftID != "" {
		t.Errorf("notices = %+v, want one digest of 2", got.Notices)
	}
}
```

Create `src/server/internal/notify/digest_test.go`:

```go
package notify_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-49: when a person's digest time comes, the notifier gives them one
// digest and pushes it to their LINE: the shifts they can book, each with
// its link, and Open for me.
func TestAC49TheNotifierGivesAndPushesTheDigest(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	now := time.Now().Truncate(time.Minute)
	shift := f.shiftAt(t, now.Add(72*time.Hour))
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := rbac.Assign(ctx, tx, f.cat.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		// 00:00 has always come, so the digest is due today.
		if err := notice.Subscribe(ctx, tx, f.cat.ID, "00:00", now.Add(-time.Hour)); err != nil {
			return err
		}
		if _, err := trade.Release(ctx, tx, f.ann.ID, shift, trade.Offer{}, now); err != nil {
			return err
		}
		// Listed two minutes ago: a digest leaves out its last minute.
		_, err := tx.Exec(ctx, "UPDATE listings SET created_at = created_at - interval '2 minutes'")
		return err
	})
	orgs, err := notify.DueOrgs(ctx, pool, now)
	if err != nil || !slices.Contains(orgs, f.org.ID) {
		t.Fatalf("DueOrgs = %v, %v; want the organisation", orgs, err)
	}
	m := &linetest.Messenger{}
	d, err := notify.Round(ctx, pool, notify.Config{Messenger: m, AppURL: appURL}, now, []string{f.org.ID})
	if err != nil || d.Digests != 1 || d.Sent != 1 {
		t.Fatalf("Round = %+v, %v; want one digest, sent", d, err)
	}
	got := m.To(f.lineOf[f.cat.ID])
	if len(got) != 1 {
		t.Fatalf("Cat's pushes = %+v, want one", got)
	}
	for _, want := range []string{"เวรว่างใหม่ที่คุณรับได้ 1 เวร\n• ด ", " Ward 5A " + appURL(f.org.Slug) + "/shifts/detail?id=" + shift,
		"\n" + appURL(f.org.Slug) + "/shifts?tab=open"} {
		if !strings.Contains(got[0].Text, want) {
			t.Errorf("AC-49: digest %q does not contain %q", got[0].Text, want)
		}
	}
	orgs, err = notify.DueOrgs(ctx, pool, now.Add(time.Minute))
	if err != nil || slices.Contains(orgs, f.org.ID) {
		t.Errorf("AC-49: DueOrgs after the digest = %v, %v; want the organisation done for the day", orgs, err)
	}
}
```

Create `src/server/internal/trade/digest_test.go`:

```go
package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// digestDue runs trade.DigestDue at now in a committed transaction and
// returns how many digests it gave.
func (f fixture) digestDue(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		n, err = trade.DigestDue(ctx, tx, now)
		return err
	})
	return n
}

// digests returns the shifts each of p's digests names, oldest first, and
// how many each counted.
func (f fixture) digests(t *testing.T, p people.Person) (named [][]string, counts []int) {
	t.Helper()
	list := f.notices(t, p)
	slices.Reverse(list)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, n := range list {
			if n.Kind != notice.KindDigest {
				continue
			}
			ids, total, err := notice.DigestShifts(ctx, tx, n.ID)
			if err != nil {
				return err
			}
			named, counts = append(named, ids), append(counts, total)
		}
		return nil
	})
	return named, counts
}

// passes moves every listing's creation, and every digest subscription's
// times, back by d, as if d had passed on the database's clock, which
// stamps them: a digest leaves out what was listed in its last minute.
func (f fixture) passes(t *testing.T, d time.Duration) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE listings SET created_at = created_at - make_interval(secs => $1)", d.Seconds()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE digest_subscriptions SET opted_in_at = opted_in_at - make_interval(secs => $1),
			covered_until = covered_until - make_interval(secs => $1)`, d.Seconds())
		return err
	})
}

// AC-49: a person who opted in gets, at their digest time, one notice
// listing the new listings and vacancies they can book, once a day, and
// never the same listing twice.
func TestAC49ThePersonWhoOptedInGetsOneDigestADay(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, p := range []people.Person{f.cat, f.eve} {
			if _, err := rbac.Assign(ctx, tx, p.ID, p.HomeUnitID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
				return err
			}
		}
		for _, p := range []people.Person{f.cat, f.dee, f.eve} {
			if err := notice.Subscribe(ctx, tx, p.ID, notice.DefaultDigestAt, time.Now().Add(-time.Hour)); err != nil {
				return err
			}
		}
		return nil
	})
	soon := f.shift(t, f.ward, f.ann, f.morning, 10)
	later := f.shift(t, f.ward, f.ann, f.morning, 20)
	elsewhere := f.shift(t, f.ward3a, f.eve, f.morning, 10)
	for _, s := range []struct {
		holder people.Person
		shift  string
	}{{f.ann, later}, {f.ann, soon}, {f.eve, elsewhere}} {
		if _, err := f.release(t, s.holder, s.shift, trade.Offer{}, at(1, 0)); err != nil {
			t.Fatal(err)
		}
	}
	f.passes(t, 2*time.Minute)
	t.Run("AC-49/before the digest time there is no digest", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 17)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
	t.Run("AC-49/at 18:00 the digest lists what the person can book, soonest first", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1: Cat's", n)
		}
		named, counts := f.digests(t, f.cat)
		if len(named) != 1 || !slices.Equal(named[0], []string{soon, later}) || counts[0] != 2 {
			t.Errorf("Cat's digests = %v, %v; want the 10th and the 20th, of Ward 5A", named, counts)
		}
	})
	t.Run("AC-49/a person who may not trade gets none", func(t *testing.T) {
		if named, _ := f.digests(t, f.dee); len(named) != 0 {
			t.Errorf("Dee's digests = %v, want none", named)
		}
	})
	t.Run("AC-49/a person with nothing they can book gets none", func(t *testing.T) {
		if named, _ := f.digests(t, f.eve); len(named) != 0 {
			t.Errorf("Eve's digests = %v, want none: Ward 5A is across her boundary", named)
		}
	})
	t.Run("AC-49/one digest a day", func(t *testing.T) {
		if n := f.digestDue(t, at(1, 22)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
	t.Run("AC-49/the next day lists only what is new", func(t *testing.T) {
		if n := f.digestDue(t, at(2, 18)); n != 0 {
			t.Errorf("DigestDue with nothing new = %d, want 0", n)
		}
		third := f.shift(t, f.ward, f.ann, f.morning, 25)
		if _, err := f.release(t, f.ann, third, trade.Offer{}, at(2, 19)); err != nil {
			t.Fatal(err)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(3, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1", n)
		}
		named, _ := f.digests(t, f.cat)
		if len(named) != 2 || !slices.Equal(named[1], []string{third}) {
			t.Errorf("Cat's digests = %v, want the 25th only in the second", named)
		}
	})
	t.Run("AC-49/a listing made in the digest's last minute waits for the next", func(t *testing.T) {
		fourth := f.shift(t, f.ward, f.ann, f.morning, 26)
		if _, err := f.release(t, f.ann, fourth, trade.Offer{}, at(3, 19)); err != nil {
			t.Fatal(err)
		}
		if n := f.digestDue(t, at(4, 18)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(5, 18)); n != 1 {
			t.Errorf("DigestDue = %d, want 1", n)
		}
	})
	t.Run("AC-49/a person who opted out gets none", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := notice.Unsubscribe(ctx, tx, f.cat.ID)
			return err
		})
		fifth := f.shift(t, f.ward, f.ann, f.morning, 27)
		if _, err := f.release(t, f.ann, fifth, trade.Offer{}, at(5, 19)); err != nil {
			t.Fatal(err)
		}
		f.passes(t, 2*time.Minute)
		if n := f.digestDue(t, at(6, 18)); n != 0 {
			t.Errorf("DigestDue = %d, want 0", n)
		}
	})
}

// AC-49: the person changes their digest time.
func TestAC49ThePersonChangesTheirDigestTime(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, c := range []struct {
			name string
			do   func() error
			want notice.Subscription
		}{
			{"AC-49/no one is opted in at first", func() error { return nil }, notice.Subscription{At: "18:00"}},
			{"AC-49/opting in", func() error { return notice.Subscribe(ctx, tx, f.cat.ID, "18:00", at(1, 0)) },
				notice.Subscription{Subscribed: true, At: "18:00"}},
			{"AC-49/changing the time", func() error { return notice.Subscribe(ctx, tx, f.cat.ID, "07:30", at(1, 0)) },
				notice.Subscription{Subscribed: true, At: "07:30"}},
			{"AC-49/opting out", func() error { _, err := notice.Unsubscribe(ctx, tx, f.cat.ID); return err },
				notice.Subscription{At: "18:00"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if err := c.do(); err != nil {
					t.Fatal(err)
				}
				if got, err := notice.GetSubscription(ctx, tx, f.cat.ID); err != nil || got != c.want {
					t.Errorf("GetSubscription = %+v, %v; want %+v", got, err, c.want)
				}
			})
		}
		for _, bad := range []string{"24:00", "7:30", "18:60", "18:00:00", ""} {
			t.Run("AC-49/refuses "+bad, func(t *testing.T) {
				if err := notice.Subscribe(ctx, tx, f.cat.ID, bad, at(1, 0)); err != notice.ErrInvalidDigestTime {
					t.Errorf("Subscribe(%q) = %v, want ErrInvalidDigestTime", bad, err)
				}
			})
		}
		return nil
	})
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/notice ./internal/trade ./internal/notify ./internal/httpapi
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/notify_test [github.com/ChanatpakornS/Vein/src/server/internal/notify.test]
internal/notify/digest_test.go:34:20: undefined: notice.Subscribe
internal/notify/digest_test.go:50:21: d.Digests undefined (type notify.Done has no field or method Digests)
# github.com/ChanatpakornS/Vein/src/server/internal/trade_test [github.com/ChanatpakornS/Vein/src/server/internal/trade.test]
internal/trade/digest_test.go:24:18: undefined: trade.DigestDue
internal/trade/digest_test.go:79:21: undefined: notice.Subscribe
internal/trade/digest_test.go:79:53: undefined: notice.DefaultDigestAt
internal/trade/digest_test.go:158:21: undefined: notice.Unsubscribe
internal/trade/digest_test.go:179:16: undefined: notice.Subscription
internal/trade/digest_test.go:181:78: undefined: notice.Subscription
internal/trade/digest_test.go:183:12: undefined: notice.Subscription
internal/trade/digest_test.go:185:12: undefined: notice.Subscription
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 4e34c29..52f794d 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -99,7 +99,7 @@ and refuses to start on a bad one:
 | `VEIN_TLS_CACHE_DIR` | unset: plain HTTP | Production: serve HTTPS on `VEIN_HTTPS_ADDR` with a Let's Encrypt certificate for each organisation's address, kept in this directory, which must survive restarts; serve creates it (mode 0700) and refuses to start if it cannot write there. `VEIN_ADDR` then defaults to `:80` and only answers the certificate challenges and redirects an organisation's address to HTTPS (any other Host gets 404). HTTPS needs TLS 1.2 or later. A certificate is asked for only for `<slug>.<base domain>` with a slug an organisation has. Every HTTPS answer carries `Strict-Transport-Security`. Not with the base domain `localhost` or `VEIN_WEB_DEV_URL`. |
 | `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
 | `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. |
-| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: pushing the notices that wait for LINE, and, from later tasks, the reminders before the cutoff and the daily digests. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. |
+| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. |
 | `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
 | `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
@@ -143,7 +143,9 @@ roster or the plan has changed since. They edit single shifts and publish
 the Draft (`POST /api/v1/rosters/{id}/publish`). Each active member of the
 unit then gets an in-app notice (`GET /api/v1/notifications`, the unread
 first, then the newest, 50 at most, and the unread count;
-`POST /api/v1/notifications/read` marks up to 50 read). Times are worked
+`POST /api/v1/notifications/read` marks up to 50 read). A person may opt
+in to a daily digest of the new listings and vacancies they can book, at
+18:00 or a time they choose (`GET` and `PUT /api/v1/digest`). Times are worked
 out and shown in the organisation's time zone, `Asia/Bangkok` by default.
 
 Staff then see their published shifts: their own over a range of up to 42
```

Create `src/server/internal/httpapi/digest.go`:

```go
package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// digestBody is the caller's choice about the daily digest (AC-49):
// whether they opted in, and when it comes, HH:MM in the organisation's
// time zone.
type digestBody struct {
	Subscribed bool   `json:"subscribed"`
	SendAt     string `json:"sendAt"`
}

// getDigest answers the caller's digest subscription.
func getDigest(c *call) (int, any, error) {
	s, err := notice.GetSubscription(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, digestBody{Subscribed: s.Subscribed, SendAt: s.At}, nil
}

// setDigest opts the caller in to the daily digest at sendAt, changes its
// time, or opts them out (AC-49). sendAt is checked even when opting out,
// so the app never sends a time it could not show again.
func setDigest(c *call) (int, any, error) {
	in := c.body.(*digestBody)
	var err error
	if in.Subscribed {
		err = notice.Subscribe(c.ctx, c.tx, c.principal.PersonID, in.SendAt, c.now)
	} else if err = notice.CheckDigestTime(in.SendAt); err == nil {
		_, err = notice.Unsubscribe(c.ctx, c.tx, c.principal.PersonID)
	}
	if err != nil {
		return 0, nil, err
	}
	return getDigest(c)
}
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index a79c7aa..8a60f87 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -10,6 +10,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
+	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
@@ -123,6 +124,7 @@ var refusals = []refusal{
 		params: map[string]any{"entries": rules.MaxQuotas, "codes": rules.MaxQuotaCodes, "days": rules.MaxQuotaDays}}},
 	{rules.ErrInvalidProfile, &apiError{status: http.StatusUnprocessableEntity, code: "rule_defaults_invalid"}},
 	{rules.ErrLockedAbove, &apiError{status: http.StatusConflict, code: "rule_locked"}},
+	{notice.ErrInvalidDigestTime, &apiError{status: http.StatusUnprocessableEntity, code: "digest_time_invalid"}},
 	{trade.ErrNotHolder, &apiError{status: http.StatusForbidden, code: "not_holder"}},
 	{trade.ErrNotRequester, &apiError{status: http.StatusForbidden, code: "not_requester"}},
 	{trade.ErrInactive, errPersonInactive},
```

Change `src/server/internal/httpapi/notices.go`:

```diff
diff --git a/src/server/internal/httpapi/notices.go b/src/server/internal/httpapi/notices.go
index b68a9dc..f867fc1 100644
--- a/src/server/internal/httpapi/notices.go
+++ b/src/server/internal/httpapi/notices.go
@@ -19,6 +19,9 @@ type noticeBody struct {
 	// ShiftID is the shift a trade notice is about; absent once the shift
 	// is removed (AC-17).
 	ShiftID string `json:"shiftId,omitempty"`
+	// Count is how many listings a digest names (AC-49); absent for other
+	// kinds.
+	Count int `json:"count,omitempty"`
 }
 
 // noticeRosterBody is the roster a notice is about: its unit, by name, and
@@ -55,7 +58,7 @@ func listNotices(c *call) (int, any, error) {
 	b := noticesBody{Unread: unread, Notices: make([]noticeBody, 0, len(list))}
 	for _, n := range list {
 		nb := noticeBody{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt.In(loc), Read: !n.ReadAt.IsZero(),
-			ShiftID: n.ShiftID}
+			ShiftID: n.ShiftID, Count: n.Count}
 		if n.RosterID != "" {
 			// A roster's unit is always in the tree: units are never
 			// deleted while a roster names them (rosters_unit_fk).
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 0de5099..228b4f3 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -1007,6 +1007,30 @@
         }
       }
     },
+    "/digest": {
+      "get": {
+        "operationId": "getDigest",
+        "x-vein-access": "member",
+        "summary": "Whether the caller opted in to the daily digest of new listings and vacancies they can book, and when it comes, HH:MM in the organisation's time zone, 18:00 unless they changed it (AC-49)",
+        "responses": {
+          "200": { "description": "The caller's digest", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Digest" } } } },
+          "401": { "$ref": "#/components/responses/Error" }
+        }
+      },
+      "put": {
+        "operationId": "setDigest",
+        "x-vein-access": "member",
+        "summary": "Opt in to the daily digest at sendAt, change its time, or opt out (AC-49). A sendAt that is not HH:MM, 00:00 to 23:59, answers 422 digest_time_invalid, even when opting out.",
+        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Digest" } } } },
+        "responses": {
+          "200": { "description": "The caller's digest", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Digest" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "413": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -1829,7 +1853,7 @@
           "kind": {
             "type": "string",
             "enum": ["roster.published", "trade.requested", "trade.withdrawn", "trade.picked", "trade.approved", "trade.rejected", "trade.declined",
-              "trade.cancelled", "trade.expired", "trade.fyi", "shift.reassigned", "shift.flagged"]
+              "trade.cancelled", "trade.expired", "trade.fyi", "shift.reassigned", "shift.flagged", "trade.reminder", "digest.daily"]
           },
           "createdAt": { "type": "string", "format": "date-time" },
           "read": { "type": "boolean" },
@@ -1843,7 +1867,16 @@
               "month": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" }
             }
           },
-          "shiftId": { "type": "string", "format": "uuid", "description": "The shift a trade notice is about; absent once the shift is removed" }
+          "shiftId": { "type": "string", "format": "uuid", "description": "The shift a trade notice is about; absent once the shift is removed" },
+          "count": { "type": "integer", "minimum": 1, "description": "How many listings a digest names (AC-49); absent for other kinds" }
+        }
+      },
+      "Digest": {
+        "type": "object",
+        "required": ["subscribed", "sendAt"],
+        "properties": {
+          "subscribed": { "type": "boolean" },
+          "sendAt": { "type": "string", "pattern": "^([01][0-9]|2[0-3]):[0-5][0-9]$" }
         }
       },
       "Notifications": {
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index 6047eca..af622f5 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -91,6 +91,8 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
 	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
+	{method: http.MethodGet, path: "/api/v1/digest", access: member, handle: getDigest},
+	{method: http.MethodPut, path: "/api/v1/digest", access: member, body: bodyOf[digestBody], handle: setDigest},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
 	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
```

Create `src/server/internal/notice/subscription.go`:

```go
package notice

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// DefaultDigestAt is when a digest is sent unless the person picks
// another time (AC-49), local time in the organisation's time zone.
const DefaultDigestAt = "18:00"

// ErrInvalidDigestTime reports a digest time that is not HH:MM, 00:00 to
// 23:59.
var ErrInvalidDigestTime = errors.New("the digest time is HH:MM, 00:00 to 23:59")

var digestTime = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Subscription is a person's choice about the daily digest (AC-49).
type Subscription struct {
	// Subscribed says the person opted in.
	Subscribed bool
	// At is when their digest is sent, HH:MM local time; DefaultDigestAt
	// for someone who has not opted in.
	At string
}

// CheckDigestTime returns ErrInvalidDigestTime unless at is HH:MM, 00:00
// to 23:59.
func CheckDigestTime(at string) error {
	if !digestTime.MatchString(at) {
		return ErrInvalidDigestTime
	}
	return nil
}

// GetSubscription returns person personID's digest subscription in the
// organisation tx is scoped to; someone who has not opted in, or of
// another organisation, is not subscribed.
func GetSubscription(ctx context.Context, tx pgx.Tx, personID string) (Subscription, error) {
	if db.CheckID(personID) != nil {
		return Subscription{At: DefaultDigestAt}, nil
	}
	s := Subscription{Subscribed: true}
	err := tx.QueryRow(ctx, "SELECT to_char(send_at, 'HH24:MI') FROM digest_subscriptions WHERE person_id = $1", personID).
		Scan(&s.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{At: DefaultDigestAt}, nil
	}
	if err != nil {
		return Subscription{}, fmt.Errorf("get digest subscription: %w", err)
	}
	return s, nil
}

// Subscribe opts person personID in to the daily digest at at, HH:MM
// local time, at now, or changes the time of their subscription (AC-49).
// Changing the time keeps what the last digest covered, so no listing is
// listed twice. A malformed time returns ErrInvalidDigestTime, and a
// person who is not the organisation's an error wrapping db.ErrNotFound.
// It writes in a savepoint, so a refusal leaves tx usable.
func Subscribe(ctx context.Context, tx pgx.Tx, personID, at string, now time.Time) error {
	if err := CheckDigestTime(at); err != nil {
		return err
	}
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("subscribe to the digest: %w", err)
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO digest_subscriptions (person_id, send_at, opted_in_at) VALUES ($1, $2::time, $3)
			ON CONFLICT (org_id, person_id) DO UPDATE SET send_at = EXCLUDED.send_at`, personID, at, now)
		if db.ConstraintViolated(err, "digest_subscriptions_person_fk") {
			return fmt.Errorf("subscribe to the digest: person: %w", db.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("subscribe to the digest: %w", err)
		}
		return nil
	})
}

// Unsubscribe opts person personID out of the daily digest, and reports
// whether they had opted in.
func Unsubscribe(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	tag, err := tx.Exec(ctx, "DELETE FROM digest_subscriptions WHERE person_id = $1", personID)
	if err != nil {
		return false, fmt.Errorf("unsubscribe from the digest: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// DueDigest is a subscription whose digest is due.
type DueDigest struct {
	PersonID string
	// Since is the instant the digest lists listings created after: when
	// the last digest looked, or when the person opted in.
	Since time.Time
}

// LockDueDigests returns the subscriptions of the organisation tx is
// scoped to whose digest is due on date, YYYY-MM-DD, at clock, HH:MM, both
// local: whose time has come and that have had no digest that day. It
// locks them until tx ends, skipping those another transaction holds.
func LockDueDigests(ctx context.Context, tx pgx.Tx, date, clock string) ([]DueDigest, error) {
	rows, err := tx.Query(ctx, `
		SELECT person_id::text, coalesce(covered_until, opted_in_at) FROM digest_subscriptions
		WHERE send_at <= $2::time AND (last_sent_on IS NULL OR last_sent_on < $1::date)
		ORDER BY person_id
		FOR UPDATE SKIP LOCKED`, date, clock)
	if err != nil {
		return nil, fmt.Errorf("due digests: %w", err)
	}
	due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DueDigest, error) {
		var d DueDigest
		err := row.Scan(&d.PersonID, &d.Since)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("due digests: %w", err)
	}
	return due, nil
}

// DigestSent records that person personID's digest of date, YYYY-MM-DD
// local, looked at listings up to until, whether or not it listed any.
func DigestSent(ctx context.Context, tx pgx.Tx, personID, date string, until time.Time) error {
	if _, err := tx.Exec(ctx, "UPDATE digest_subscriptions SET last_sent_on = $2::date, covered_until = $3 WHERE person_id = $1",
		personID, date, until); err != nil {
		return fmt.Errorf("record digest: %w", err)
	}
	return nil
}
```

Change `src/server/internal/notify/notify.go`:

```diff
diff --git a/src/server/internal/notify/notify.go b/src/server/internal/notify/notify.go
index 7930f47..effe927 100644
--- a/src/server/internal/notify/notify.go
+++ b/src/server/internal/notify/notify.go
@@ -1,7 +1,7 @@
 // Package notify does the notification work no request does (AC-47 to
 // AC-49): it reminds whoever a trade waits on 12 hours before its cutoff,
-// and pushes the notices waiting in the outbox to people's linked LINE
-// accounts, a notice to a person without LINE staying in the app (AC-10).
+// gives the daily digests that are due, and pushes the notices waiting in
+// the outbox to people's linked LINE accounts, a notice to a person without LINE staying in the app (AC-10).
 // A loop in vein-api serve runs it for every organisation with work.
 package notify
 
@@ -36,11 +36,14 @@ type Config struct {
 type Done struct {
 	// Reminded is how many listings' reminders were given.
 	Reminded int
+	// Digests is how many digests were given.
+	Digests int
 	Pushed
 }
 
 func (d *Done) add(o Done) {
 	d.Reminded += o.Reminded
+	d.Digests += o.Digests
 	d.Sent += o.Sent
 	d.Unlinked += o.Unlinked
 	d.NoChannel += o.NoChannel
@@ -61,8 +64,8 @@ func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, er
 
 // Round does the notification work of each organisation of orgs at now,
 // each on its own, so that one organisation's failure leaves the others'
-// work done: it gives the reminders due, in one transaction, and then
-// pushes the notices waiting, those reminders among them. It stops before
+// work done: it gives the reminders and the digests due, in one
+// transaction, and then pushes the notices waiting, those among them. It stops before
 // the next organisation once ctx ends, and returns what it did and every
 // failure.
 func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgs []string) (Done, error) {
@@ -82,17 +85,20 @@ func Round(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, org
 }
 
 // orgRound does organisation orgID's notification work at now. A failed
-// reminder leaves the push to go ahead.
+// reminder or digest, which rolls both back, leaves the push to go ahead.
 func orgRound(ctx context.Context, pool *db.AppPool, cfg Config, now time.Time, orgID string) (Done, error) {
 	var d Done
 	var errs []error
 	err := db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
 		var err error
-		d.Reminded, err = trade.RemindDue(ctx, tx, now)
+		if d.Reminded, err = trade.RemindDue(ctx, tx, now); err != nil {
+			return err
+		}
+		d.Digests, err = trade.DigestDue(ctx, tx, now)
 		return err
 	})
 	if err != nil {
-		d.Reminded = 0
+		d.Reminded, d.Digests = 0, 0
 		errs = append(errs, err)
 	}
 	p, err := PushOrg(ctx, pool, orgID, cfg.Messenger, cfg.AppURL, now)
@@ -125,7 +131,8 @@ func Start(ctx context.Context, pool *db.AppPool, interval time.Duration, clock
 		for {
 			d, err := roundOnce(ctx, pool, cfg, clock(), due)
 			if d != (Done{}) {
-				log.InfoContext(ctx, "notify: round", "reminded", d.Reminded, "sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
+				log.InfoContext(ctx, "notify: round", "reminded", d.Reminded, "digests", d.Digests,
+					"sent", d.Sent, "unlinked", d.Unlinked, "noChannel", d.NoChannel,
 					"failed", d.Failed, "retrying", d.Retrying)
 			}
 			if err != nil && ctx.Err() == nil {
```

Create `src/server/internal/trade/digest.go`:

```go
package trade

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// digestDays is how many days ahead, today included, a digest looks: the
// listing views' range (decision D15).
const digestDays = 42

// digestSettle is how long before the transaction's start a listing must
// have been created to be in a digest: a listing whose transaction began
// earlier but had not committed when the digest looked is then in the
// next one, never in none.
const digestSettle = time.Minute

// DigestDue gives each person of the organisation tx is scoped to whose
// digest is due at now their daily digest (AC-49): one notice listing the
// open listings and vacancies they can book, as Open for me shows them
// with nothing failing at Block and no request of theirs yet, that were
// listed since their last digest, or since they opted in. A person with
// nothing new, who is inactive, or who may not trade, gets none that day.
// The time and the day are local, in the organisation's time zone. It
// returns how many digests it gave.
//
// Each due subscription is locked until tx ends, skipping one another
// transaction holds, and records the day and the instant its digest looked
// up to, so a person gets one digest a day and never the same listing
// twice. That instant is the database's clock, which stamps the listings,
// less digestSettle.
func DigestDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	o, err := org.Get(ctx, tx)
	if err != nil {
		return 0, err
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		return 0, err
	}
	local := now.In(loc)
	today := local.Format(time.DateOnly)
	due, err := notice.LockDueDigests(ctx, tx, today, local.Format("15:04"))
	if err != nil {
		return 0, err
	}
	if len(due) == 0 {
		return 0, nil
	}
	var until time.Time
	if err := tx.QueryRow(ctx, "SELECT now() - make_interval(secs => $1)", digestSettle.Seconds()).Scan(&until); err != nil {
		return 0, fmt.Errorf("digest due: %w", err)
	}
	last := local.AddDate(0, 0, digestDays-1).Format(time.DateOnly)
	n := 0
	for _, d := range due {
		ids, err := digestOf(ctx, tx, d, today, last, until, now)
		if err != nil {
			return n, err
		}
		given, err := notice.Digest(ctx, tx, d.PersonID, ids)
		if err != nil {
			return n, err
		}
		if err := notice.DigestSent(ctx, tx, d.PersonID, today, until); err != nil {
			return n, err
		}
		if given {
			n++
		}
	}
	return n, nil
}

// digestOf returns the shifts of the listings due digest d lists, soonest
// first: those from from to to that its person can request at now and that
// were listed after d.Since, up to until.
func digestOf(ctx context.Context, tx pgx.Tx, d notice.DueDigest, from, to string, until, now time.Time) ([]string, error) {
	me, err := people.Get(ctx, tx, d.PersonID)
	if err != nil {
		return nil, err
	}
	if !me.Active {
		return nil, nil
	}
	grants, err := rbac.GrantsOf(ctx, tx, d.PersonID)
	if err != nil {
		return nil, err
	}
	if !grants.Anywhere(rbac.Trade) {
		return nil, nil
	}
	offered, err := OpenFor(ctx, tx, d.PersonID, from, to, now)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, o := range offered {
		if o.CanRequest() && o.Listing.CreatedAt.After(d.Since) && !o.Listing.CreatedAt.After(until) {
			ids = append(ids, o.Listing.ShiftID)
		}
	}
	return ids, nil
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 517c7a2..84c1a56 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -264,6 +264,7 @@
     "rule_locked": "A unit above has locked this rule, so it cannot be changed here.",
     "rule_field_invalid": "The rule's {{field}} is missing, or this rule does not take it.",
     "line_channel_invalid": "Check the channel ID (6 to 20 digits), the secret (32 characters, 0 to 9 and a to f) and the access token, as LINE shows them.",
+    "digest_time_invalid": "The digest time is HH:MM, from 00:00 to 23:59.",
     "not_holder": "Only the person who holds this shift can do this.",
     "not_requester": "Only the person who made this request can do this.",
     "cutoff_passed": "Trading on this shift has stopped: its cutoff has passed.",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index b30dea2..f5259c2 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -261,6 +261,7 @@
     "rule_locked": "หน่วยงานระดับบนล็อกกฎนี้ไว้ จึงแก้ไขที่นี่ไม่ได้",
     "rule_field_invalid": "ไม่มีค่า {{field}} ของกฎ หรือกฎนี้ไม่ใช้ค่านี้",
     "line_channel_invalid": "โปรดตรวจสอบรหัสช่อง (ตัวเลข 6 ถึง 20 หลัก) secret (32 ตัวอักษร 0 ถึง 9 และ a ถึง f) และ access token ตามที่ LINE แสดง",
+    "digest_time_invalid": "เวลาส่งสรุปประจำวันต้องอยู่ในรูปแบบ ชช:นน ระหว่าง 00:00 ถึง 23:59",
     "not_holder": "ทำได้เฉพาะผู้ที่ถือเวรนี้เท่านั้น",
     "not_requester": "ทำได้เฉพาะผู้ที่ส่งคำขอนี้เท่านั้น",
     "cutoff_passed": "เวรนี้เลยเวลาปิดรับการแลกแล้ว",
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/notice ./internal/trade ./internal/notify ./internal/httpapi
# then in src/web:
pnpm gen:api
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
```

Expected: `gofmt` prints nothing and every command exits 0. `TestRoutesMatchTheContract` and `TestEveryErrorCodeHasATextInBothLanguages` pass with the new route and code.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/internal/httpapi/digest.go \
  src/server/internal/httpapi/digest_test.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/notices.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/notice/subscription.go \
  src/server/internal/notify/digest_test.go \
  src/server/internal/notify/notify.go \
  src/server/internal/trade/digest.go \
  src/server/internal/trade/digest_test.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json
git commit -m "<ticket> feat: send the daily digest"
```

---

### Task 6: Read the audit log in scope (AC-50)

The audit viewer's API (D9). The log itself has recorded every trade
event, override with its reason, roster change and configuration change
since Plans 2 to 8; this task lets its readers read it.

- **`audit.List`** reads the events of the units it is given, newest
  first, the organisation-wide ones only when asked, in a time range, of
  one action or the family it begins (`listing` matches
  `listing.approved`), a page before an event's ID.
- **`GET /api/v1/audit-events`** (`permitted`, `audit.view`): an Org Admin
  reads every event; an approver, those of the units where they hold
  `audit.view` and the units below, and the organisation-wide events only
  if they hold it at the root. `?unit=` narrows to a subtree it is held
  at (else 403); `?from=` and `?to=` default to the last 7 days, at most
  42 (422 `range_invalid`); 50 a page, `more` says if older ones follow.

**Files:**
- Create: `src/server/internal/audit/list.go`, `src/server/internal/httpapi/audit.go`
- Modify: `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/README.md`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/audit/list_test.go`, `src/server/internal/httpapi/audit_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/audit/list_test.go`:

```go
package audit_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// actions returns the events' actions, in their order.
func actions(es []audit.Entry) []string {
	got := make([]string, len(es))
	for i, e := range es {
		got[i] = e.Action
	}
	return got
}

// AC-50: the viewer reads the events of the units it is given, newest
// first, those of the whole organisation only when asked, within a time
// range and an action, a page at a time; never another organisation's.
func TestAC50ListReadsTheEventsInScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, bob := newOrgWithPerson(t, pool)
	var ward, ward5b org.Unit
	start := time.Now().Add(-time.Minute)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if ward5b, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B"); err != nil {
			return err
		}
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "org.settings_changed", TargetType: "org", TargetID: o.ID, ScopeUnitID: o.RootUnitID},
			{Action: "listing.released", TargetType: "shift", TargetID: ward.ID, TargetLabel: "2026-11-10", ScopeUnitID: ward.ID},
			{Action: "listing.approved", TargetType: "shift", TargetID: ward.ID, TargetLabel: "2026-11-10", ScopeUnitID: ward.ID,
				After: map[string]string{"override": "true", "reason": "short-staffed"}},
			{Action: "shift.updated", TargetType: "shift", TargetID: ward5b.ID, ScopeUnitID: ward5b.ID},
			{Action: "org.created", TargetType: "org", TargetID: o.ID},
		})
	})
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(bob.ID), audit.Event{Action: "listing.released", TargetType: "shift",
			ScopeUnitID: other.RootUnitID})
	})
	end := time.Now().Add(time.Minute)
	list := func(t *testing.T, q audit.Query) []audit.Entry {
		t.Helper()
		var got []audit.Entry
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			var err error
			got, err = audit.List(ctx, tx, q)
			return err
		})
		return got
	}
	all := []string{o.RootUnitID, ward.ID, ward5b.ID}
	t.Run("AC-50/an Org Admin sees every event, newest first", func(t *testing.T) {
		got := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 10})
		want := []string{"org.created", "shift.updated", "listing.approved", "listing.released", "org.settings_changed"}
		if !slices.Equal(actions(got), want) {
			t.Errorf("events = %v, want %v", actions(got), want)
		}
	})
	t.Run("AC-50/an approver sees the events of their scope only", func(t *testing.T) {
		got := list(t, audit.Query{Units: []string{ward.ID}, From: start, To: end, Limit: 10})
		if !slices.Equal(actions(got), []string{"listing.approved", "listing.released"}) {
			t.Errorf("events = %v", actions(got))
		}
	})
	t.Run("AC-50/an override is shown with its reason, actor, target and time", func(t *testing.T) {
		got := list(t, audit.Query{Units: []string{ward.ID}, From: start, To: end, Action: "listing.approved", Limit: 10})
		if len(got) != 1 {
			t.Fatalf("events = %v", actions(got))
		}
		e := got[0]
		if e.ActorName != "Admin Ann" || e.ActorKind != audit.ActorPerson || e.TargetType != "shift" || e.TargetLabel != "2026-11-10" ||
			e.UnitID != ward.ID || e.After["override"] != "true" || e.After["reason"] != "short-staffed" || e.At.IsZero() {
			t.Errorf("event = %+v", e)
		}
	})
	t.Run("AC-50/an action's prefix reads its family", func(t *testing.T) {
		got := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Action: "listing", Limit: 10})
		if !slices.Equal(actions(got), []string{"listing.approved", "listing.released"}) {
			t.Errorf("events = %v", actions(got))
		}
	})
	t.Run("AC-50/pages follow on", func(t *testing.T) {
		first := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 2})
		next := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 2, Before: first[1].ID})
		if !slices.Equal(actions(first), []string{"org.created", "shift.updated"}) ||
			!slices.Equal(actions(next), []string{"listing.approved", "listing.released"}) {
			t.Errorf("pages = %v, %v", actions(first), actions(next))
		}
	})
	t.Run("AC-50/a time range leaves out the rest", func(t *testing.T) {
		if got := list(t, audit.Query{Units: all, Unscoped: true, From: end, To: end.Add(time.Hour), Limit: 10}); len(got) != 0 {
			t.Errorf("events = %v, want none", actions(got))
		}
	})
	t.Run("AC-58/another organisation's events are never read", func(t *testing.T) {
		got := list(t, audit.Query{Units: append(all, other.RootUnitID), Unscoped: true, From: start, To: end, Limit: 100})
		if len(got) != 5 {
			t.Errorf("events = %v, want this organisation's five", actions(got))
		}
	})
	t.Run("AC-50/a malformed query is refused", func(t *testing.T) {
		for _, q := range []audit.Query{
			{Units: all, From: start, To: end, Limit: 0},
			{Units: all, From: start, To: end, Limit: audit.MaxListed + 1},
			{Units: all, From: end, To: start, Limit: 10},
			{Units: all, From: start, To: end, Limit: 10, Action: "Listing"},
		} {
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				if _, err := audit.List(ctx, tx, q); !errors.Is(err, audit.ErrInvalidQuery) {
					t.Errorf("List(%+v) = %v, want ErrInvalidQuery", q, err)
				}
				return nil
			})
		}
	})
}
```

Create `src/server/internal/httpapi/audit_test.go`:

```go
package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-50: the audit viewer shows who did what, when, before and after,
// override reasons among them, of the units where the reader holds
// audit.view; the whole organisation's events only to someone who holds
// it at the root.
func TestAC50TheAuditViewerShowsTheEventsInScope(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	admin := f.addPerson(t, "A0001", "Olga", f.ward.ID)
	f.assign(t, admin.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	approver := f.addPerson(t, "P0001", "Pim", f.ward.ID)
	f.assign(t, approver.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
	staff := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return audit.RecordAll(context.Background(), tx, audit.Person(admin.ID), []audit.Event{
			{Action: "org.settings_changed", TargetType: "org", TargetID: f.org.ID, ScopeUnitID: f.org.RootUnitID},
			{Action: "shift.updated", TargetType: "shift", TargetLabel: "Surgery 2026-11-10", ScopeUnitID: f.surgery.ID},
			{Action: "listing.approved", TargetType: "shift", TargetLabel: "Ward 5A 2026-11-10", ScopeUnitID: f.ward.ID,
				Before: map[string]string{"holder": "Ann"}, After: map[string]string{"holder": "Cat", "override": "true", "reason": "short-staffed"}},
		})
	})
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(loc)
	span := "from=" + today.AddDate(0, 0, -1).Format(time.DateOnly) + "&to=" + today.AddDate(0, 0, 1).Format(time.DateOnly)
	read := func(t *testing.T, c *client, query string) auditEventsBody {
		t.Helper()
		return decodeBody[auditEventsBody](t, c.mustDo(http.MethodGet, "/api/v1/audit-events?"+span+query, nil, http.StatusOK))
	}
	ours := func(b auditEventsBody) []string {
		var got []string
		for _, e := range b.Events {
			if e.Actor.Name == "Olga" {
				got = append(got, e.Action)
			}
		}
		return got
	}
	adminC, approverC := f.signedIn(t, admin), f.signedIn(t, approver)
	t.Run("AC-50/an Org Admin reads every unit's events and the organisation's", func(t *testing.T) {
		got := ours(read(t, adminC, ""))
		want := []string{"listing.approved", "shift.updated", "org.settings_changed"}
		if !slices.Equal(got, want) {
			t.Errorf("actions = %v, want %v", got, want)
		}
	})
	t.Run("AC-50/an approver of the ward reads the ward's events only", func(t *testing.T) {
		b := read(t, approverC, "")
		if got := ours(b); !slices.Equal(got, []string{"listing.approved"}) {
			t.Fatalf("actions = %v, want [listing.approved]", got)
		}
		var e auditEventBody
		for _, x := range b.Events {
			if x.Action == "listing.approved" {
				e = x
			}
		}
		if e.Actor.Kind != audit.ActorPerson || e.UnitID != f.ward.ID || e.UnitName != "Ward 5A" ||
			e.Target.Label != "Ward 5A 2026-11-10" || e.Before["holder"] != "Ann" ||
			e.After["override"] != "true" || e.After["reason"] != "short-staffed" {
			t.Errorf("event = %+v", e)
		}
	})
	t.Run("AC-50/?unit= narrows to a unit and the units below", func(t *testing.T) {
		if got := ours(read(t, adminC, "&unit="+f.surgery.ID)); !slices.Equal(got, []string{"listing.approved", "shift.updated"}) {
			t.Errorf("actions = %v", got)
		}
	})
	t.Run("AC-50/?action= picks an action family", func(t *testing.T) {
		if got := ours(read(t, adminC, "&action=listing")); !slices.Equal(got, []string{"listing.approved"}) {
			t.Errorf("actions = %v", got)
		}
	})
	t.Run("AC-50/a page at a time", func(t *testing.T) {
		all := read(t, adminC, "")
		var mine []auditEventBody
		for _, e := range all.Events {
			if e.Actor.Name == "Olga" {
				mine = append(mine, e)
			}
		}
		if len(mine) != 3 {
			t.Fatalf("events = %d, want 3", len(mine))
		}
		if got := ours(read(t, adminC, "&before="+mine[0].ID)); !slices.Equal(got, []string{"shift.updated", "org.settings_changed"}) {
			t.Errorf("after the first, actions = %v", got)
		}
	})
	t.Run("AC-50/outside the reader's scope is 403", func(t *testing.T) {
		expectError(t, approverC.do(http.MethodGet, "/api/v1/audit-events?unit="+f.surgery.ID, nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-50/staff without audit.view are refused", func(t *testing.T) {
		expectError(t, f.signedIn(t, staff).do(http.MethodGet, "/api/v1/audit-events", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-50/a range over 42 days is 422", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?from=2026-01-01&to=2026-03-31", nil),
			http.StatusUnprocessableEntity, "range_invalid")
	})
	t.Run("AC-50/a malformed page cursor is 400", func(t *testing.T) {
		expectError(t, adminC.do(http.MethodGet, "/api/v1/audit-events?before=nope", nil), http.StatusBadRequest, "bad_request")
	})
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index f58625f..fb39f4a 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -462,7 +462,7 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 				if method == http.MethodPut {
 					body = `{"severity":"block","limit":600}`
 				}
-			case "GET /approvals":
+			case "GET /approvals", "GET /audit-events":
 			case "GET /listings/{id}/decision":
 				full = strings.ReplaceAll(full, "{id}", a.listing(target))
 			case "POST /listings/{id}/approve", "POST /listings/{id}/reject":
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/audit ./internal/httpapi
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/audit_test [github.com/ChanatpakornS/Vein/src/server/internal/audit.test]
internal/audit/list_test.go:18:25: undefined: audit.Entry
internal/audit/list_test.go:58:37: undefined: audit.Query
internal/audit/list_test.go:58:52: undefined: audit.Entry
internal/audit/list_test.go:60:19: undefined: audit.Entry
internal/audit/list_test.go:63:21: undefined: audit.List
internal/audit/list_test.go:70:24: undefined: audit.Query
internal/audit/list_test.go:77:24: undefined: audit.Query
internal/audit/list_test.go:83:24: undefined: audit.Query
internal/audit/list_test.go:94:24: undefined: audit.Query
internal/audit/list_test.go:100:26: undefined: audit.Query
internal/audit/list_test.go:100:26: too many errors
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 52f794d..830d51e 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -284,7 +284,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/shifttype` | Shift types and which one a roster code means at a unit |
 | `internal/auth` | Password and code hashing, credentials, sessions |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
-| `internal/audit` | The append-only audit log's writer |
+| `internal/audit` | The append-only audit log's writer, and its reader for the audit viewer (`GET /api/v1/audit-events`, AC-50) |
 | `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
 | `internal/notify` | The notification work no request does: pushing the outbox's notices to LINE, and the loop that serve runs |
 | `internal/eligibility` | Who may book a shift (structural checks) |
```

Create `src/server/internal/audit/list.go`:

```go
package audit

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// MaxListed is the most events List returns at once.
const MaxListed = 100

// ErrInvalidQuery reports a Query List cannot read: an action that is not
// a word or a dotted action, a limit below 1 or over MaxListed, or a time
// range that ends before it starts.
var ErrInvalidQuery = errors.New("invalid audit query")

var actionPrefix = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)*$`)

// Query says which events List reads (AC-50).
type Query struct {
	// Units are the units whose events may be read: an event is read when
	// its scope unit is one of them. Who may read what is the caller's to
	// decide, from the units where the reader holds audit.view.
	Units []string
	// Unscoped also reads the events no unit scopes, which concern the
	// whole organisation; only a reader at the root may see them.
	Unscoped bool
	// From and To bound the events' times: From inclusive, To exclusive.
	From, To time.Time
	// Action, if set, reads only that action, such as listing.approved, or
	// the actions it begins, such as listing.
	Action string
	// Before, if set, is an event ID: List reads the events older than it,
	// the next page.
	Before string
	// Limit is how many events to read, 1 to MaxListed.
	Limit int
}

// Entry is an event as the audit viewer shows it.
type Entry struct {
	Recorded
	ActorKind   ActorKind
	TargetType  string
	TargetID    string
	TargetLabel string
	// UnitID is the event's scope unit; empty for the whole organisation.
	UnitID string
}

// List returns the events of the organisation tx is scoped to that q
// names, newest first (AC-50). An event ID of Before that is not the
// organisation's reads as no page, and a unit that is not as none.
func List(ctx context.Context, tx pgx.Tx, q Query) ([]Entry, error) {
	if q.Limit < 1 || q.Limit > MaxListed || !q.To.After(q.From) ||
		(q.Action != "" && !actionPrefix.MatchString(q.Action)) {
		return nil, fmt.Errorf("list audit events: %w", ErrInvalidQuery)
	}
	units := make([]string, 0, len(q.Units))
	for _, id := range q.Units {
		if db.CheckID(id) == nil {
			units = append(units, id)
		}
	}
	if q.Before != "" && db.CheckID(q.Before) != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT e.id::text, e.occurred_at, coalesce(e.actor_person_id::text, ''), e.actor_name, e.action,
		       coalesce(e.before, '{}'), coalesce(e.after, '{}'), e.actor_kind, e.target_type,
		       coalesce(e.target_id::text, ''), e.target_label, coalesce(e.scope_unit_id::text, '')
		FROM audit_events e
		WHERE e.occurred_at >= $1 AND e.occurred_at < $2
		  AND (e.scope_unit_id = ANY ($3::uuid[]) OR ($4 AND e.scope_unit_id IS NULL))
		  AND ($5 = '' OR e.action = $5 OR e.action LIKE $5 || '.%')
		  AND (NULLIF($6, '') IS NULL
		       OR (e.occurred_at, e.id) < (SELECT b.occurred_at, b.id FROM audit_events b WHERE b.id = NULLIF($6, '')::uuid))
		ORDER BY e.occurred_at DESC, e.id DESC
		LIMIT $7`, q.From, q.To, units, q.Unscoped, q.Action, q.Before, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := row.Scan(&e.ID, &e.At, &e.ActorID, &e.ActorName, &e.Action, &e.Before, &e.After, &e.ActorKind,
			&e.TargetType, &e.TargetID, &e.TargetLabel, &e.UnitID)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	return entries, nil
}
```

Create `src/server/internal/httpapi/audit.go`:

```go
package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// auditPage is how many events one page of the audit viewer shows.
const auditPage = 50

// auditEventBody is an audit event as the viewer shows it (AC-50).
type auditEventBody struct {
	ID     string          `json:"id"`
	At     time.Time       `json:"at"`
	Actor  auditActorBody  `json:"actor"`
	Action string          `json:"action"`
	Target auditTargetBody `json:"target"`
	// UnitID and UnitName are the unit whose subtree the event concerns;
	// absent for the whole organisation.
	UnitID   string            `json:"unitId,omitempty"`
	UnitName string            `json:"unitName,omitempty"`
	Before   map[string]string `json:"before"`
	After    map[string]string `json:"after"`
}

// auditActorBody is who acted: a person, by their name as it was, the
// operator, or Vein itself.
type auditActorBody struct {
	Kind audit.ActorKind `json:"kind"`
	Name string          `json:"name"`
}

// auditTargetBody is what changed, named as it was.
type auditTargetBody struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
}

// auditEventsBody is a page of events, newest first, and whether older
// ones follow: ?before= the last one's ID reads them.
type auditEventsBody struct {
	Events []auditEventBody `json:"events"`
	More   bool             `json:"more"`
}

// listAuditEvents answers the audit log the caller may read (AC-50): the
// events of every unit where they hold audit.view, and of the units below
// it, and, for someone who holds it at the root, such as an Org Admin,
// the events of the whole organisation too. ?unit= narrows it to one unit
// and the units below, which needs audit.view there. ?from= and ?to=,
// YYYY-MM-DD in the organisation's time zone, inclusive, at most 42 days,
// default the last 7 days; ?action= one action or the family it begins,
// such as listing; ?before= an event's ID, the next page. A malformed
// action or event ID is 400 bad_request; a bad range, 422.
func listAuditEvents(c *call) (int, any, error) {
	q := c.r.URL.Query()
	unit := strings.ToLower(q.Get("unit"))
	var err error
	if unit != "" {
		err = c.authorize(unit)
	} else {
		err = c.authorizeAnywhere()
	}
	if err != nil {
		return 0, nil, err
	}
	if b := q.Get("before"); b != "" && db.CheckID(b) != nil {
		return 0, nil, errBadRequest
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	from, to := q.Get("from"), q.Get("to")
	if from == "" && to == "" {
		today := c.now.In(loc)
		from, to = today.AddDate(0, 0, -6).Format(time.DateOnly), today.Format(time.DateOnly)
	}
	if err := roster.CheckRange(from, to); err != nil {
		return 0, nil, err
	}
	first, _ := roster.ParseDate(from) // checked above
	last, _ := roster.ParseDate(to)
	var units []string
	for _, u := range tree.Units() {
		ok, err := c.grants.Allows(tree, rbac.ViewAudit, u.ID)
		if err != nil {
			return 0, nil, err
		}
		in := unit == ""
		if !in {
			if in, err = tree.Contains(unit, u.ID); err != nil {
				return 0, nil, err
			}
		}
		if ok && in {
			units = append(units, u.ID)
		}
	}
	root := tree.Root().ID
	unscoped, err := c.grants.Allows(tree, rbac.ViewAudit, root)
	if err != nil {
		return 0, nil, err
	}
	entries, err := audit.List(c.ctx, c.tx, audit.Query{
		Units:    units,
		Unscoped: unscoped && (unit == "" || unit == root),
		From:     time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc),
		To:       time.Date(last.Year(), last.Month(), last.Day()+1, 0, 0, 0, 0, loc),
		Action:   q.Get("action"),
		Before:   q.Get("before"),
		Limit:    auditPage + 1,
	})
	if err != nil {
		return 0, nil, err
	}
	b := auditEventsBody{Events: make([]auditEventBody, 0, min(len(entries), auditPage)), More: len(entries) > auditPage}
	for _, e := range entries[:min(len(entries), auditPage)] {
		eb := auditEventBody{ID: e.ID, At: e.At.In(loc), Actor: auditActorBody{Kind: e.ActorKind, Name: e.ActorName},
			Action: e.Action, Target: auditTargetBody{Type: e.TargetType, ID: e.TargetID, Label: e.TargetLabel},
			UnitID: e.UnitID, Before: e.Before, After: e.After}
		if u, ok := tree.Unit(e.UnitID); ok {
			eb.UnitName = u.Name
		}
		b.Events = append(b.Events, eb)
	}
	return http.StatusOK, b, nil
}
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 8a60f87..bb1a74f 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -6,6 +6,7 @@ import (
 	"net/http"
 	"time"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
@@ -124,6 +125,7 @@ var refusals = []refusal{
 		params: map[string]any{"entries": rules.MaxQuotas, "codes": rules.MaxQuotaCodes, "days": rules.MaxQuotaDays}}},
 	{rules.ErrInvalidProfile, &apiError{status: http.StatusUnprocessableEntity, code: "rule_defaults_invalid"}},
 	{rules.ErrLockedAbove, &apiError{status: http.StatusConflict, code: "rule_locked"}},
+	{audit.ErrInvalidQuery, errBadRequest},
 	{notice.ErrInvalidDigestTime, &apiError{status: http.StatusUnprocessableEntity, code: "digest_time_invalid"}},
 	{trade.ErrNotHolder, &apiError{status: http.StatusForbidden, code: "not_holder"}},
 	{trade.ErrNotRequester, &apiError{status: http.StatusForbidden, code: "not_requester"}},
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 228b4f3..149c99b 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -1031,6 +1031,29 @@
         }
       }
     },
+    "/audit-events": {
+      "get": {
+        "operationId": "listAuditEvents",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "audit.view",
+        "summary": "The audit log the caller may read, newest first, 50 at a time (AC-50): the events of every unit where they hold audit.view and the units below it, and, at the root, those of the whole organisation. ?unit= narrows it to one unit and those below, which needs audit.view there; ?from= and ?to=, YYYY-MM-DD in the organisation's time zone, inclusive, at most 42 days, default the last 7 days; ?action= one action or the family it begins, such as listing; ?before= the ID of the last event of the page before. A malformed action or event ID answers 400 bad_request, a bad range 422.",
+        "parameters": [
+          { "name": "unit", "in": "query", "schema": { "type": "string", "format": "uuid" } },
+          { "name": "from", "in": "query", "schema": { "type": "string", "format": "date" } },
+          { "name": "to", "in": "query", "schema": { "type": "string", "format": "date" } },
+          { "name": "action", "in": "query", "schema": { "type": "string" } },
+          { "name": "before", "in": "query", "schema": { "type": "string", "format": "uuid" } }
+        ],
+        "responses": {
+          "200": { "description": "A page of events", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/AuditEvents" } } } },
+          "400": { "$ref": "#/components/responses/Error" },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/line/link": {
       "post": {
         "operationId": "startLineLink",
@@ -1871,6 +1894,44 @@
           "count": { "type": "integer", "minimum": 1, "description": "How many listings a digest names (AC-49); absent for other kinds" }
         }
       },
+      "AuditEvents": {
+        "type": "object",
+        "required": ["events", "more"],
+        "properties": {
+          "events": { "type": "array", "items": { "$ref": "#/components/schemas/AuditEvent" } },
+          "more": { "type": "boolean", "description": "Older events follow: ?before= the last one's ID reads them" }
+        }
+      },
+      "AuditEvent": {
+        "type": "object",
+        "required": ["id", "at", "actor", "action", "target", "before", "after"],
+        "properties": {
+          "id": { "type": "string", "format": "uuid" },
+          "at": { "type": "string", "format": "date-time" },
+          "actor": {
+            "type": "object",
+            "required": ["kind", "name"],
+            "properties": {
+              "kind": { "type": "string", "enum": ["person", "operator", "system"] },
+              "name": { "type": "string", "description": "The actor's name as it was when they acted" }
+            }
+          },
+          "action": { "type": "string" },
+          "target": {
+            "type": "object",
+            "required": ["type", "label"],
+            "properties": {
+              "type": { "type": "string" },
+              "id": { "type": "string", "format": "uuid" },
+              "label": { "type": "string" }
+            }
+          },
+          "unitId": { "type": "string", "format": "uuid" },
+          "unitName": { "type": "string" },
+          "before": { "type": "object", "additionalProperties": { "type": "string" } },
+          "after": { "type": "object", "additionalProperties": { "type": "string" } }
+        }
+      },
       "Digest": {
         "type": "object",
         "required": ["subscribed", "sendAt"],
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index af622f5..bcf7f7d 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -92,6 +92,7 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
 	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
 	{method: http.MethodGet, path: "/api/v1/digest", access: member, handle: getDigest},
+	{method: http.MethodGet, path: "/api/v1/audit-events", access: permitted, perm: rbac.ViewAudit, handle: listAuditEvents},
 	{method: http.MethodPut, path: "/api/v1/digest", access: member, body: bodyOf[digestBody], handle: setDigest},
 	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
 	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/audit ./internal/httpapi
# then in src/web:
pnpm gen:api
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
```

Expected: `gofmt` prints nothing and every command exits 0. The 403 sweep covers the new route.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/internal/audit/list.go \
  src/server/internal/audit/list_test.go \
  src/server/internal/httpapi/audit.go \
  src/server/internal/httpapi/audit_test.go \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: read the audit log in scope"
```

---

### Task 7: Export a published month to Excel (AC-51)

The Excel export (D10), with `excelize`, which `go.mod` already has
(v2.11.0, the roster import's): no package is added.

- **`rosterexport.Workbook`** writes a title line, a header and one line
  per shift: date, code, shift, start, end, the holder's staff ID and
  name after every approved trade and reassignment (a vacancy reads
  Vacancy), the person the roster gave it to, and whether it was traded,
  in Thai or English. Every cell is a value, never a formula.
- **`GET /api/v1/units/{id}/rosters/{month}/export`** (`permitted`,
  `roster.manage` at the unit) answers it as the template does, a file
  name and the file in base64; `?lang=` picks the language, the
  organisation's default otherwise. A Draft is 409
  `roster_not_published`; a month without a roster, 404.

**Files:**
- Create: `src/server/internal/rosterexport/export.go`, `src/server/internal/httpapi/roster_export.go`
- Modify: `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/server/README.md`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/rosterexport/export_test.go`, `src/server/internal/httpapi/roster_export_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/roster_export_test.go`:

```go
package httpapi

import (
	"bytes"
	"net/http"
	"slices"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// exportedRows returns the lines of an export's sheet below its title.
func exportedRows(t *testing.T, b templateBody, sheet string) [][]string {
	t.Helper()
	book, err := excelize.OpenReader(bytes.NewReader(b.File))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows[1:]
}

// AC-51: a Roster Manager exports a published month, each shift with the
// person who holds it after the approved trades.
func TestAC51ARosterManagerExportsThePublishedMonth(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve", map[string]string{"requestId": cat.ID}, http.StatusOK)
	path := tr.rosterPath(tr.ward.ID) + "/export"
	t.Run("AC-51/each shift with its holder after the trade", func(t *testing.T) {
		got := decodeBody[templateBody](t, tr.manager.mustDo(http.MethodGet, path+"?lang=en", nil, http.StatusOK))
		if got.FileName != "Ward 5A "+tr.month.String()+".xlsx" {
			t.Errorf("file name = %q", got.FileName)
		}
		rows := exportedRows(t, got, "Roster")
		want := [][]string{
			{"Date", "Code", "Shift", "Starts", "Ends", "Staff ID", "Holder", "Rostered", "Traded"},
			{tr.month.Date(10), "ช", "Morning", "08:00", "16:00", "N0002", "Cat", "Ann", "Yes"},
			{tr.month.Date(12), "ช", "Morning", "08:00", "16:00", "N0002", "Cat", "Cat"},
		}
		if len(rows) != len(want) {
			t.Fatalf("rows = %q", rows)
		}
		for i := range want {
			if !slices.Equal(rows[i], want[i]) {
				t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
			}
		}
	})
	t.Run("AC-51/in the organisation's language unless asked", func(t *testing.T) {
		got := decodeBody[templateBody](t, tr.manager.mustDo(http.MethodGet, path, nil, http.StatusOK))
		if rows := exportedRows(t, got, "ตารางเวร"); len(rows) != 3 || rows[1][6] != "Cat" || rows[1][8] != "ใช่" {
			t.Errorf("rows = %q", rows)
		}
	})
	t.Run("AC-51/someone without roster.manage at the unit is refused", func(t *testing.T) {
		expectError(t, tr.annC.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-51/a month without a roster is not found", func(t *testing.T) {
		next := tr.ward.ID + "/rosters/" + tr.month.Next().String() + "/export"
		expectError(t, tr.manager.do(http.MethodGet, "/api/v1/units/"+next, nil), http.StatusNotFound, "not_found")
	})
}

// AC-51: only a published month is exported.
func TestAC51ADraftIsNotExported(t *testing.T) {
	r := setUpRostered(t, newOrgFixture(t, testdb.New(t), nil))
	r.addShift(t, r.ann, r.morning, 3)
	if got := r.getRoster(t, r.manager); got.Status != roster.StatusDraft {
		t.Fatalf("roster status = %q, want draft", got.Status)
	}
	expectError(t, r.manager.do(http.MethodGet, r.rosterPath(r.ward.ID)+"/export", nil), http.StatusConflict, "roster_not_published")
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index fb39f4a..ae49998 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -449,7 +449,7 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 			case "POST /units/{id}/rosters/{month}/import":
 				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
 				body = `{"file":"","apply":false,"revision":0}`
-			case "GET /units/{id}/rosters/{month}/template":
+			case "GET /units/{id}/rosters/{month}/template", "GET /units/{id}/rosters/{month}/export":
 				full = strings.NewReplacer("{id}", a.ward.ID, "{month}", nextMonth(t)).Replace(full)
 			case "POST /rosters/{id}/publish":
 				full, body = strings.ReplaceAll(full, "{id}", a.draft()), `{"revision":1}`
```

Create `src/server/internal/rosterexport/export_test.go`:

```go
package rosterexport_test

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
)

var november = roster.Month{Year: 2026, Month: time.November}

// AC-51: the workbook lists each shift with who holds it now, who the
// roster gave it to, and a vacancy as such.
func TestAC51TheWorkbookListsEachShiftWithItsHolder(t *testing.T) {
	rows := []rosterexport.Row{
		{Date: "2026-11-01", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00", HolderStaffID: "00123", Holder: "Ann", Rostered: "Ann"},
		{Date: "2026-11-02", Code: "ด", Label: "Night", Starts: "20:00", Ends: "08:00", HolderStaffID: "N002", Holder: "Cat", Rostered: "Ann", Traded: true},
		{Date: "2026-11-03", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00"},
		{Date: "2026-11-04", Code: "ช", Label: "Morning", Starts: "08:00", Ends: "16:00", HolderStaffID: "N003", Holder: "=1+1", Rostered: "Dee"},
	}
	for _, tc := range []struct {
		lang, sheet, title string
		want               [][]string
	}{
		{"en", "Roster", "Roster of Ward 5A, 2026-11", [][]string{
			{"Date", "Code", "Shift", "Starts", "Ends", "Staff ID", "Holder", "Rostered", "Traded"},
			{"2026-11-01", "ช", "Morning", "08:00", "16:00", "00123", "Ann", "Ann"},
			{"2026-11-02", "ด", "Night", "20:00", "08:00", "N002", "Cat", "Ann", "Yes"},
			{"2026-11-03", "ช", "Morning", "08:00", "16:00", "", "Vacancy"},
			{"2026-11-04", "ช", "Morning", "08:00", "16:00", "N003", "=1+1", "Dee"},
		}},
		{"th", "ตารางเวร", "ตารางเวร Ward 5A เดือน 2026-11", [][]string{
			{"วันที่", "รหัส", "เวร", "เริ่ม", "สิ้นสุด", "รหัสพนักงาน", "ผู้ถือเวร", "ตามตารางเดิม", "แลกแล้ว"},
			{"2026-11-01", "ช", "Morning", "08:00", "16:00", "00123", "Ann", "Ann"},
			{"2026-11-02", "ด", "Night", "20:00", "08:00", "N002", "Cat", "Ann", "ใช่"},
			{"2026-11-03", "ช", "Morning", "08:00", "16:00", "", "ว่าง"},
			{"2026-11-04", "ช", "Morning", "08:00", "16:00", "N003", "=1+1", "Dee"},
		}},
	} {
		t.Run("AC-51/"+tc.lang, func(t *testing.T) {
			file, err := rosterexport.Workbook(tc.lang, "Ward 5A", november, rows)
			if err != nil {
				t.Fatal(err)
			}
			book, err := excelize.OpenReader(bytes.NewReader(file))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			got, err := book.GetRows(tc.sheet)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want)+1 || len(got[0]) != 1 || got[0][0] != tc.title {
				t.Fatalf("rows = %q", got)
			}
			for i, want := range tc.want {
				if !slices.Equal(got[i+1], want) {
					t.Errorf("row %d = %q, want %q", i+2, got[i+1], want)
				}
			}
			if f, err := book.GetCellFormula(tc.sheet, "G6"); err != nil || f != "" {
				t.Errorf("G6 formula = %q, %v; want none", f, err)
			}
		})
	}
	t.Run("AC-51/another language is Thai", func(t *testing.T) {
		file, err := rosterexport.Workbook("fr", "Ward 5A", november, nil)
		if err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenReader(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		if got := book.GetSheetList(); !slices.Equal(got, []string{"ตารางเวร"}) {
			t.Errorf("sheets = %q", got)
		}
	})
}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/rosterexport ./internal/httpapi
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
github.com/ChanatpakornS/Vein/src/server/internal/rosterexport: no non-test Go files in src/server/internal/rosterexport
--- FAIL: TestAC51ARosterManagerExportsThePublishedMonth (0.39s)
    roster_export_test.go:38: GET /api/v1/units/06f64592-3576-4aa7-b100-254d47c3fc2e/rosters/2026-11/export?lang=en = 404 {"error":{"code":"not_found"}}
        , want 200
    --- FAIL: TestAC51ARosterManagerExportsThePublishedMonth/AC-51/each_shift_with_its_holder_after_the_trade (0.00s)
        testing.go:1811: test executed panic(nil) or runtime.Goexit: subtest may have called FailNow on a parent test
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 830d51e..bce358f 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -280,6 +280,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
 | `internal/roster` | Rosters and shifts: months, shift times in the organisation's time zone, the checks a shift passes, and what an import does |
 | `internal/rosterimport` | Reading an `.xlsx` roster and matching its staff IDs and codes; writing the month's template |
+| `internal/rosterexport` | Writing a published month's roster as an `.xlsx` file, each shift with its holder after trades (AC-51) |
 | `internal/notice` | The in-app notices a person gets |
 | `internal/shifttype` | Shift types and which one a roster code means at a unit |
 | `internal/auth` | Password and code hashing, credentials, sessions |
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index bb1a74f..58ef39a 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -16,6 +16,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
+	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
 	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
@@ -152,6 +153,7 @@ var refusals = []refusal{
 	{trade.ErrOverrideRequired, &apiError{status: http.StatusConflict, code: "override_required"}},
 	{trade.ErrOverrideNotAllowed, &apiError{status: http.StatusForbidden, code: "override_not_allowed"}},
 	{trade.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
+	{rosterexport.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
 	{trade.ErrTypeElsewhere, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
 	{trade.ErrNotUrgent, &apiError{status: http.StatusConflict, code: "not_urgent"}},
 	{trade.ErrStarted, &apiError{status: http.StatusConflict, code: "shift_started"}},
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 149c99b..b4508d7 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -637,6 +637,27 @@
         }
       }
     },
+    "/units/{id}/rosters/{month}/export": {
+      "get": {
+        "operationId": "exportRoster",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roster.manage",
+        "summary": "A unit's published roster for a month as an .xlsx file (AC-51): a title line, a header, and one line per shift by date and start, with its code, shift, start and end times, the staff ID and name of the person who holds it after every approved trade and reassignment (a vacancy's holder reads Vacancy), the name of the person the roster gave it to, and whether it was traded. ?lang=th or en picks the file's language, the organisation's default language otherwise. Needs roster.manage at the unit (403 forbidden); a unit that is not the organisation's or a month without a roster answers 404 not_found, a Draft 409 roster_not_published, and a month that is not YYYY-MM from 2000 to 2099, 422 month_invalid.",
+        "parameters": [
+          { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } },
+          { "name": "month", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$" } },
+          { "name": "lang", "in": "query", "required": false, "schema": { "type": "string", "enum": ["th", "en"] } }
+        ],
+        "responses": {
+          "200": { "description": "The export", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/RosterTemplate" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" },
+          "422": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/shifts/{id}": {
       "get": {
         "operationId": "getShift",
```

Create `src/server/internal/httpapi/roster_export.go`:

```go
package httpapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
)

// exportRoster answers unit unitID's published roster for a month as an
// Excel file (AC-51): one line per shift, by date and start, with the
// person who holds it after every approved trade and reassignment, the
// person the roster gave it to, and a vacancy as such. ?lang=th or en
// picks the file's language; the organisation's default language
// otherwise. It needs roster.manage at the unit; a month without a roster
// is 404 not_found, and a Draft, 409 roster_not_published. The workbook is
// written once the transaction has ended, in the template's body.
func exportRoster(c *call) (int, any, error) {
	unitID := strings.ToLower(c.r.PathValue("id"))
	if err := c.authorize(unitID); err != nil {
		return 0, nil, err
	}
	m, err := roster.ParseMonth(c.r.PathValue("month"))
	if err != nil {
		return 0, nil, err
	}
	tree, err := c.loadTree()
	if err != nil {
		return 0, nil, err
	}
	u, ok := tree.Unit(unitID)
	if !ok {
		return 0, nil, fmt.Errorf("export roster: unit %s: %w", unitID, org.ErrUnknownUnit)
	}
	r, err := roster.Find(c.ctx, c.tx, unitID, m)
	if err != nil {
		return 0, nil, err
	}
	if r.Status != roster.StatusPublished {
		return 0, nil, rosterexport.ErrNotPublished
	}
	shifts, err := roster.Shifts(c.ctx, c.tx, r.ID)
	if err != nil {
		return 0, nil, err
	}
	types, err := shifttype.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	// Everyone, not only the unit's members: a shift traded across units is
	// held by someone at home elsewhere, and a past member stays named.
	everyone, err := people.List(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	loc, err := c.location()
	if err != nil {
		return 0, nil, err
	}
	lang := c.r.URL.Query().Get("lang")
	if !slices.Contains(org.Languages, lang) {
		s, err := org.GetSettings(c.ctx, c.tx)
		if err != nil {
			return 0, nil, err
		}
		lang = s.DefaultLanguage
	}
	typeOf := make(map[string]shifttype.Type, len(types))
	for _, t := range types {
		typeOf[strings.ToLower(t.ID)] = t
	}
	personOf := make(map[string]people.Person, len(everyone))
	for _, p := range everyone {
		personOf[strings.ToLower(p.ID)] = p
	}
	rows := make([]rosterexport.Row, 0, len(shifts))
	for _, s := range shifts {
		t, ok := typeOf[strings.ToLower(s.TypeID)]
		if !ok {
			// A type in use cannot be deleted, so this is a bug.
			return 0, nil, fmt.Errorf("export roster: shift %s: type %s is not among the types read", s.ID, s.TypeID)
		}
		row := rosterexport.Row{Date: s.Date, Code: t.Code, Label: t.Label,
			Starts: s.StartsAt.In(loc).Format("15:04"), Ends: s.EndsAt.In(loc).Format("15:04"), Traded: s.Traded}
		if p, ok := personOf[strings.ToLower(s.HolderID)]; ok {
			row.HolderStaffID, row.Holder = p.StaffID, p.Name
		}
		if p, ok := personOf[strings.ToLower(s.RosteredHolderID)]; ok {
			row.Rostered = p.Name
		}
		rows = append(rows, row)
	}
	name := templateFileName(u.Name, m)
	c.after = func() (int, any, error) {
		file, err := rosterexport.Workbook(lang, u.Name, m, rows)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, templateBody{FileName: name, File: file}, nil
	}
	return http.StatusOK, nil, nil
}
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index bcf7f7d..ff37816 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -62,6 +62,8 @@ var routes = []route{
 		body: bodyOf[rosterImportBody], maxBody: maxImportBytes, handle: importRoster},
 	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/template", access: permitted, perm: rbac.ManageRoster,
 		handle: rosterTemplate},
+	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/export", access: permitted, perm: rbac.ManageRoster,
+		handle: exportRoster},
 	{method: http.MethodGet, path: "/api/v1/shifts/{id}", access: member, handle: getShift},
 	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
 		handle: changeShift},
```

Create `src/server/internal/rosterexport/export.go`:

```go
// Package rosterexport writes a published month's roster as an Excel
// workbook (AC-51): one line per shift, with the person who holds it after
// every approved trade and reassignment, and the person the roster gave it
// to. It writes only; the API reads the roster and decides who may export
// it.
package rosterexport

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
)

// ErrNotPublished reports a roster that is still a Draft: only a published
// month is exported.
var ErrNotPublished = errors.New("only a published roster is exported")

// Row is one shift of the export.
type Row struct {
	// Date is the local date the shift starts on, YYYY-MM-DD.
	Date string
	// Code and Label are the shift type's.
	Code, Label string
	// Starts and Ends are the local times, HH:MM.
	Starts, Ends string
	// HolderStaffID and Holder are who holds the shift now; both empty for
	// a vacancy.
	HolderStaffID, Holder string
	// Rostered is the name of the person the roster gave the shift to;
	// empty for a vacancy the roster posted.
	Rostered string
	// Traded reports that a trade or reassignment changed the holder.
	Traded bool
}

// words are the workbook's texts in one language.
type words struct {
	sheet                                                                       string
	date, code, shift, starts, ends, staffID, holder, rostered, traded, vacancy string
	yes                                                                         string
	title                                                                       string // unit, month
}

var languages = map[string]words{
	"th": {sheet: "ตารางเวร", date: "วันที่", code: "รหัส", shift: "เวร", starts: "เริ่ม", ends: "สิ้นสุด",
		staffID: "รหัสพนักงาน", holder: "ผู้ถือเวร", rostered: "ตามตารางเดิม", traded: "แลกแล้ว",
		vacancy: "ว่าง", yes: "ใช่", title: "ตารางเวร %s เดือน %s"},
	"en": {sheet: "Roster", date: "Date", code: "Code", shift: "Shift", starts: "Starts", ends: "Ends",
		staffID: "Staff ID", holder: "Holder", rostered: "Rostered", traded: "Traded",
		vacancy: "Vacancy", yes: "Yes", title: "Roster of %s, %s"},
}

// textFormat is Excel's built-in number format "@", text.
const textFormat = 49

// Workbook returns an .xlsx of unit unitName's roster for month m in
// language lang, th or en, any other language as th: a title line, a
// header, and rows in their order. A vacancy's holder reads as the
// language's word for it. Every cell is written as text or a plain value,
// never as a formula, whatever a name begins with.
func Workbook(lang, unitName string, m roster.Month, rows []Row) ([]byte, error) {
	w, ok := languages[lang]
	if !ok {
		w = languages["th"]
	}
	b, err := write(w, unitName, m, rows)
	if err != nil {
		return nil, fmt.Errorf("write roster export: %w", err)
	}
	return b, nil
}

func write(w words, unitName string, m roster.Month, rows []Row) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", w.sheet); err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: textFormat})
	if err != nil {
		return nil, err
	}
	if err := f.SetColStyle(w.sheet, "A:H", text); err != nil {
		return nil, err
	}
	if err := f.SetCellStr(w.sheet, "A1", fmt.Sprintf(w.title, unitName, m)); err != nil {
		return nil, err
	}
	header := []any{w.date, w.code, w.shift, w.starts, w.ends, w.staffID, w.holder, w.rostered, w.traded}
	if err := f.SetSheetRow(w.sheet, "A2", &header); err != nil {
		return nil, err
	}
	for i, r := range rows {
		holder, rostered, traded := r.Holder, r.Rostered, ""
		if r.Holder == "" {
			holder = w.vacancy
		}
		if r.Traded {
			traded = w.yes
		}
		line := []any{r.Date, r.Code, r.Label, r.Starts, r.Ends, r.HolderStaffID, holder, rostered, traded}
		if err := f.SetSheetRow(w.sheet, fmt.Sprintf("A%d", i+3), &line); err != nil {
			return nil, err
		}
	}
	for col, width := range map[string]float64{"A": 12, "B": 6, "C": 16, "D": 8, "E": 8, "F": 12, "G": 24, "H": 24, "I": 8} {
		if err := f.SetColWidth(w.sheet, col, col, width); err != nil {
			return nil, err
		}
	}
	if err := f.SetPanes(w.sheet, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l ./internal)" && go vet ./... && go test -count=1 ./internal/rosterexport ./internal/httpapi
# then in src/web:
pnpm gen:api
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/roster_export.go \
  src/server/internal/httpapi/roster_export_test.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/rosterexport/export.go \
  src/server/internal/rosterexport/export_test.go \
  src/web/src/api/schema.ts
git commit -m "<ticket> feat: export a published month to Excel"
```

---

### Task 8: Export and erase a person's data (AC-61)

A person's rights under PDPA (D11, D12, D13): their data exported, or
erased but for the names the audit log holds.

- **Migration 0022** adds `persons.deactivated_at`, kept by the trigger
  `persons_deactivated_at` whatever writes `active`, and `erased_at`; an
  erased person stays inactive. A person inactive before it counts from
  their last `person.deactivated` event. `orgs_with_lapsed_people`, a
  reviewed definer, finds the organisations with someone deactivated a
  year ago.
- **`pdpa.Export`** gathers everything Vein holds about a person, as JSON:
  their row, units, roles, LINE link, digest, shifts, listings, requests,
  notices and the audit events they made; no secret.
- **`pdpa.Erase`** needs an inactive person (`person_active` otherwise).
  It deletes their password and codes, sessions, LINE link and requests,
  digest, roles and notices, clears the reasons they wrote on listings,
  and anonymises the row (`(erased)`, `erased-<hex>`), so rosters and
  trades keep their shape; it records `person.erased`. The audit log
  keeps their name. An erased person is not reactivated (`person_erased`).
- **`pdpa.AnonymiseLapsed`** erases, as Vein, the people deactivated a
  year ago or more; Task 9 runs it.
- **Routes:** `GET /api/v1/my-data` (`member`); `GET
  /api/v1/people/{id}/data`, audited as `person.data_exported`, and `POST
  /api/v1/people/{id}/erase` (`people.manage` at the home unit). The people
  list says who is `erased`.

**Files:**
- Create: `src/server/internal/db/migrations/0022_pdpa.sql`, `src/server/internal/pdpa/pdpa.go`, `src/server/internal/httpapi/pdpa.go`
- Modify: `src/server/internal/people/people.go`, `src/server/internal/people/manage.go`, `src/server/internal/httpapi/people.go`, `src/server/internal/httpapi/routes.go`, `src/server/internal/httpapi/errors.go`, `src/server/internal/httpapi/openapi.json`, `src/web/src/i18n/th.json`, `src/web/src/i18n/en.json`, `src/server/README.md`, `src/web/src/api/schema.ts` (generated)
- Test: `src/server/internal/db/migration_pins_test.go`, `src/server/internal/db/db_test.go`, `src/server/internal/pdpa/pdpa_test.go`, `src/server/internal/httpapi/pdpa_test.go`, `src/server/internal/httpapi/vein023_acceptance_test.go`, `src/web/src/screens/People.qa.test.tsx`, `src/web/src/screens/PeopleScreen.test.tsx`, `src/web/src/screens/Roles.qa.test.tsx`, `src/web/src/screens/RolesScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Change `src/server/internal/db/db_test.go`:

```diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index b1061ec..857284c 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -155,6 +155,13 @@ var reviewedDefiners = map[string]definer{
 			"ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE " +
 			"o.time_zone)::date)) w ",
 		returns: "uuid[]"},
+	// orgs_with_lapsed_people: the organisations with someone deactivated
+	// a year ago and not yet erased, for the anonymiser; only their IDs, in
+	// an array (migration 0022).
+	"public.orgs_with_lapsed_people(timestamp with time zone)": {
+		source: " SELECT coalesce(array_agg(DISTINCT p.org_id), '{}') FROM public.persons p WHERE NOT p.active AND " +
+			"p.erased_at IS NULL AND p.deactivated_at <= p_before ",
+		returns: "uuid[]"},
 }
 
 // appendOnlyTables are the tenant tables whose rows are never changed or
```

Change `src/server/internal/db/migration_pins_test.go`:

```diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 8d1678e..775570f 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -37,6 +37,7 @@ var migrationPins = map[string]string{
 	"0019_trading.sql":         "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
 	"0020_trade_sweep.sql":     "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
 	"0021_notice_delivery.sql": "b6992cd7fcb9bf8c2625f50601b7961fcd7d6819782d82b2e825cc90a875c90c",
+	"0022_pdpa.sql":            "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/httpapi/pdpa_test.go`:

```go
package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-61: a person downloads their data; someone who manages people exports
// it for them, and erases it once they are deactivated.
func TestAC61APersonsDataIsExportedAndErasedOverTheAPI(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	ann := s.addPerson(t, "N0001", "Ann", s.ward.ID)
	annC := s.signedIn(t, ann)
	t.Run("AC-61/a person downloads their own data", func(t *testing.T) {
		got := decodeBody[pdpa.Data](t, annC.mustDo(http.MethodGet, "/api/v1/my-data", nil, http.StatusOK))
		if got.Person.ID != ann.ID || got.Person.Name != "Ann" || !got.Person.HasPassword || len(got.Units) != 1 {
			t.Errorf("data = %+v", got)
		}
	})
	t.Run("AC-61/an admin exports it, and the export is audited", func(t *testing.T) {
		got := decodeBody[pdpa.Data](t, s.admin.mustDo(http.MethodGet, "/api/v1/people/"+ann.ID+"/data", nil, http.StatusOK))
		if got.Person.ID != ann.ID {
			t.Errorf("data = %+v", got.Person)
		}
		if len(s.events(t, "person.data_exported")) != 1 {
			t.Errorf("person.data_exported events = %d, want 1", len(s.events(t, "person.data_exported")))
		}
	})
	t.Run("AC-61/a person's own data is not another's to export", func(t *testing.T) {
		expectError(t, annC.do(http.MethodGet, "/api/v1/people/"+s.adminID+"/data", nil), http.StatusForbidden, "forbidden")
	})
	t.Run("AC-61/an active person is not erased", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil), http.StatusConflict, "person_active")
	})
	s.admin.mustDo(http.MethodPut, "/api/v1/people/"+ann.ID+"/active", map[string]bool{"active": false}, http.StatusOK)
	t.Run("AC-61/once deactivated, she is erased", func(t *testing.T) {
		got := decodeBody[personListBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+ann.ID+"/erase", nil, http.StatusOK))
		if !got.Erased || got.Active || got.Name != pdpa.ErasedName || got.StaffID == "N0001" {
			t.Errorf("person = %+v", got)
		}
		events := s.events(t, "person.erased")
		if len(events) != 1 {
			t.Fatalf("person.erased events = %d, want 1", len(events))
		}
	})
	t.Run("AC-61/an erased person is not reactivated", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPut, "/api/v1/people/"+ann.ID+"/active", map[string]bool{"active": true}),
			http.StatusConflict, "person_erased")
	})
	t.Run("AC-61/she stays signed out", func(t *testing.T) {
		expectError(t, annC.do(http.MethodGet, "/api/v1/my-data", nil), http.StatusUnauthorized, "no_session")
	})
}
```

Change `src/server/internal/httpapi/vein023_acceptance_test.go`:

```diff
diff --git a/src/server/internal/httpapi/vein023_acceptance_test.go b/src/server/internal/httpapi/vein023_acceptance_test.go
index ae49998..9982a02 100644
--- a/src/server/internal/httpapi/vein023_acceptance_test.go
+++ b/src/server/internal/httpapi/vein023_acceptance_test.go
@@ -429,6 +429,8 @@ func TestAC58EveryPermittedRouteRefusesAMissingPermissionWith403(t *testing.T) {
 			case "DELETE /people/{id}/memberships/{unitId}":
 				a.member(target.ID, a.medicine.ID)
 				full = strings.NewReplacer("{id}", target.ID, "{unitId}", a.medicine.ID).Replace(full)
+			case "GET /people/{id}/data", "POST /people/{id}/erase":
+				full = strings.ReplaceAll(full, "{id}", target.ID)
 			case "PUT /people/{id}/active":
 				full, body = strings.ReplaceAll(full, "{id}", target.ID), `{"active":false}`
 			case "POST /people/import":
```

Create `src/server/internal/pdpa/pdpa_test.go`:

```go
package pdpa_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A with Ann and Ben at home there. Ann holds
// Staff at the ward, has a password, LINE linked, a digest at 07:30, a
// morning shift on 12 November 2026 that she released with a reason, a
// notice about it, and an audit event she made. Ben is the Org Admin.
type fixture struct {
	pool     *db.AppPool
	org      org.Org
	ward     org.Unit
	ann, ben people.Person
	shift    string
	lineUser string
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: fmt.Sprintf("pdpa-%x", b[:6])})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, lineUser: fmt.Sprintf("U%x", b)}
	now := time.Now()
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(staffID, name string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name,
				TrackID: nursing.ID, RankID: nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben = add("N001", "Ann"), add("A001", "Ben")
		if _, err := rbac.Assign(ctx, tx, f.ann.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		if _, err := rbac.Assign(ctx, tx, f.ben.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		if _, _, err := auth.Invite(ctx, tx, auth.Hasher{Memory: 64, Time: 1, Threads: 1}, f.ann.ID, now); err != nil {
			return err
		}
		if _, err := line.Link(ctx, tx, f.ann.ID, f.lineUser, now, now); err != nil {
			return err
		}
		if err := notice.Subscribe(ctx, tx, f.ann.ID, "07:30", now); err != nil {
			return err
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(o.TimeZone)
		if err != nil {
			return err
		}
		m := roster.Month{Year: 2026, Month: time.November}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, m.Date(12), st, f.ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		f.shift = added[0].ID
		if _, err := tx.Exec(ctx, "INSERT INTO listings (shift_id, kind, listed_by, reason, state) VALUES ($1, 'release', $2, $3, 'open')",
			f.shift, f.ann.ID, "my mother is in hospital"); err != nil {
			return err
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeRequested, f.shift, []string{f.ann.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Person(f.ann.ID), audit.Event{Action: "listing.released", TargetType: "shift",
			TargetID: f.shift, TargetLabel: "Ward 5A 2026-11-12", ScopeUnitID: f.ward.ID})
	})
	return f
}

// deactivate commits Ann's deactivation.
func (f fixture) deactivate(t *testing.T, p people.Person) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(context.Background(), tx, p.ID, false)
		return err
	})
}

// count returns how many rows query, with Ann's ID, counts in the fixture's
// organisation.
func (f fixture) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, f.ann.ID).Scan(&n)
	})
	return n
}

// AC-61: a person's data is exported whole, without secrets.
func TestAC61APersonsDataIsExported(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	now := time.Now()
	var d pdpa.Data
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		d, err = pdpa.Export(context.Background(), tx, f.ann.ID, now)
		return err
	})
	p := d.Person
	if p.ID != f.ann.ID || p.StaffID != "N001" || p.Name != "Ann" || p.Track != "Nursing" || p.Rank != "RN" || !p.Active ||
		p.HasPassword || p.DeactivatedAt != nil || p.ErasedAt != nil {
		t.Errorf("person = %+v", p)
	}
	if len(d.Units) != 1 || d.Units[0] != (pdpa.UnitData{Name: "Ward 5A", Home: true}) {
		t.Errorf("units = %+v", d.Units)
	}
	if len(d.Roles) != 1 || d.Roles[0].Role != "staff" || d.Roles[0].Unit != "Ward 5A" {
		t.Errorf("roles = %+v", d.Roles)
	}
	if d.LINE == nil || d.LINE.UserID != f.lineUser {
		t.Errorf("LINE = %+v", d.LINE)
	}
	if d.Digest == nil || d.Digest.SendAt != "07:30" {
		t.Errorf("digest = %+v", d.Digest)
	}
	if len(d.Shifts) != 1 || d.Shifts[0].Date != "2026-11-12" || d.Shifts[0].Code != "ช" || !d.Shifts[0].Holds || !d.Shifts[0].Rostered {
		t.Errorf("shifts = %+v", d.Shifts)
	}
	if len(d.Listings) != 1 || d.Listings[0].Reason != "my mother is in hospital" || d.Listings[0].Kind != "release" {
		t.Errorf("listings = %+v", d.Listings)
	}
	if len(d.Requests) != 0 || len(d.Notices) != 1 || d.Notices[0].Kind != "trade.requested" {
		t.Errorf("requests = %+v, notices = %+v", d.Requests, d.Notices)
	}
	if len(d.Actions) != 1 || d.Actions[0].Action != "listing.released" {
		t.Errorf("actions = %+v", d.Actions)
	}
	t.Run("AC-61/a person of another organisation is not found", func(t *testing.T) {
		other := newFixture(t, pool)
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := pdpa.Export(context.Background(), tx, other.ann.ID, now); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("err = %v, want not found", err)
			}
			return nil
		})
	})
}

// AC-61: an erasure deletes what is the person's alone and anonymises
// their row, keeping the names the audit log holds.
func TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	t.Run("AC-61/an active person is not erased", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID); !errors.Is(err, pdpa.ErrStillActive) {
				t.Errorf("err = %v, want ErrStillActive", err)
			}
			return nil
		})
	})
	f.deactivate(t, f.ann)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		erased, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
		if err != nil || !erased {
			t.Errorf("Erase = %v, %v; want true", erased, err)
		}
		return err
	})
	t.Run("AC-61/what was hers alone is gone", func(t *testing.T) {
		for _, table := range []string{"credentials", "sessions", "line_links", "line_link_requests", "digest_subscriptions",
			"role_assignments", "notifications"} {
			if n := f.count(t, "SELECT count(*) FROM "+table+" WHERE person_id = $1"); n != 0 {
				t.Errorf("%s has %d rows", table, n)
			}
		}
		if n := f.count(t, "SELECT count(*) FROM listings WHERE listed_by = $1 AND reason IS NOT NULL"); n != 0 {
			t.Errorf("%d listings keep her reason", n)
		}
	})
	t.Run("AC-61/her row is anonymous and stays inactive", func(t *testing.T) {
		var p people.Person
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var err error
			p, err = people.Get(ctx, tx, f.ann.ID)
			return err
		})
		if p.Name != pdpa.ErasedName || p.StaffID == "N001" || p.Active || !p.Erased {
			t.Errorf("person = %+v", p)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := people.SetActive(ctx, tx, f.ann.ID, true); !errors.Is(err, people.ErrErased) {
				t.Errorf("reactivating: err = %v, want ErrErased", err)
			}
			return nil
		})
		if n := f.count(t, "SELECT count(*) FROM shifts WHERE holder_id = $1"); n != 1 {
			t.Errorf("her shift has gone: %d", n)
		}
	})
	t.Run("AC-61/the audit log keeps her name, and records the erasure", func(t *testing.T) {
		if n := f.count(t, "SELECT count(*) FROM audit_events WHERE actor_person_id = $1 AND actor_name = 'Ann'"); n != 1 {
			t.Errorf("events naming Ann as actor = %d, want 1", n)
		}
		if n := f.count(t, "SELECT count(*) FROM audit_events WHERE action = 'person.erased' AND target_id = $1 AND target_label = 'Ann'"); n != 1 {
			t.Errorf("person.erased events = %d, want 1", n)
		}
	})
	t.Run("AC-61/erasing again changes nothing", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			erased, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
			if err != nil || erased {
				t.Errorf("Erase = %v, %v; want false", erased, err)
			}
			return err
		})
	})
}

// AC-61: Vein anonymises the staff deactivated a year ago, and no one
// sooner.
func TestAC61DeactivatedStaffAreAnonymisedAfterAYear(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	f.deactivate(t, f.ann)
	var at time.Time
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ann.ID).Scan(&at)
	})
	if time.Since(at) > time.Minute {
		t.Fatalf("deactivated_at = %v, want about now", at)
	}
	for _, step := range []struct {
		name  string
		now   time.Time
		want  int
		lists bool
	}{
		{"AC-61/a day short of a year, no one", at.AddDate(1, 0, -1), 0, false},
		{"AC-61/a year on, Ann", at.AddDate(1, 0, 0), 1, true},
		{"AC-61/and once only", at.AddDate(1, 0, 1), 0, false},
	} {
		t.Run(step.name, func(t *testing.T) {
			orgs, err := pdpa.LapsedOrgs(ctx, pool, step.now)
			if err != nil {
				t.Fatal(err)
			}
			listed := false
			for _, id := range orgs {
				listed = listed || id == f.org.ID
			}
			if listed != step.lists {
				t.Errorf("LapsedOrgs lists the organisation: %v, want %v", listed, step.lists)
			}
			testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
				n, err := pdpa.AnonymiseLapsed(ctx, tx, step.now)
				if n != step.want {
					t.Errorf("anonymised %d, want %d", n, step.want)
				}
				return err
			})
		})
	}
	if n := f.count(t, "SELECT count(*) FROM audit_events WHERE action = 'person.erased' AND actor_kind = 'system' AND target_id = $1"); n != 1 {
		t.Errorf("Vein's person.erased events = %d, want 1", n)
	}
	t.Run("AC-61/reactivating clears the date", func(t *testing.T) {
		var deactivated, reactivated *time.Time
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := people.SetActive(ctx, tx, f.ben.ID, false); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ben.ID).Scan(&deactivated); err != nil {
				return err
			}
			if _, err := people.SetActive(ctx, tx, f.ben.ID, true); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ben.ID).Scan(&reactivated)
		})
		if deactivated == nil || reactivated != nil {
			t.Errorf("deactivated_at = %v, then %v; want a time, then none", deactivated, reactivated)
		}
	})
}
```

Change `src/web/src/screens/People.qa.test.tsx`:

```diff
diff --git a/src/web/src/screens/People.qa.test.tsx b/src/web/src/screens/People.qa.test.tsx
index 8ec68b7..c14d68f 100644
--- a/src/web/src/screens/People.qa.test.tsx
+++ b/src/web/src/screens/People.qa.test.tsx
@@ -28,6 +28,7 @@ const somchai: PersonDetail = {
   homeUnitId: ward.id,
   secondaryUnitIds: [],
   active: true,
+  erased: false,
 };
 const malee: PersonDetail = {
   id: uuid(31),
@@ -38,6 +39,7 @@ const malee: PersonDetail = {
   homeUnitId: medicine.id,
   secondaryUnitIds: [ward.id],
   active: true,
+  erased: false,
 };
 
 // deferred is a reply the test answers when it chooses, so a screen can be
```

Change `src/web/src/screens/PeopleScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/PeopleScreen.test.tsx b/src/web/src/screens/PeopleScreen.test.tsx
index 5151078..2e5d90d 100644
--- a/src/web/src/screens/PeopleScreen.test.tsx
+++ b/src/web/src/screens/PeopleScreen.test.tsx
@@ -19,6 +19,7 @@ const somchai: PersonDetail = {
   homeUnitId: ward.id,
   secondaryUnitIds: [medicine.id],
   active: true,
+  erased: false,
 };
 
 function staffed(extra: Record<string, (r: Request) => Response | Promise<Response>> = {}) {
```

Change `src/web/src/screens/Roles.qa.test.tsx`:

```diff
diff --git a/src/web/src/screens/Roles.qa.test.tsx b/src/web/src/screens/Roles.qa.test.tsx
index 2787589..9b5a929 100644
--- a/src/web/src/screens/Roles.qa.test.tsx
+++ b/src/web/src/screens/Roles.qa.test.tsx
@@ -26,6 +26,7 @@ const somchai: PersonDetail = {
   homeUnitId: ward.id,
   secondaryUnitIds: [],
   active: true,
+  erased: false,
 };
 const malee: PersonDetail = { ...somchai, id: uuid(31), staffId: 'N002', name: 'Malee' };
 const admin: PersonDetail = { ...somchai, id: uuid(32), staffId: 'A0001', name: 'Admin' };
```

Change `src/web/src/screens/RolesScreen.test.tsx`:

```diff
diff --git a/src/web/src/screens/RolesScreen.test.tsx b/src/web/src/screens/RolesScreen.test.tsx
index 99840c5..0cc5e48 100644
--- a/src/web/src/screens/RolesScreen.test.tsx
+++ b/src/web/src/screens/RolesScreen.test.tsx
@@ -22,6 +22,7 @@ const somchai: PersonDetail = {
   homeUnitId: ward.id,
   secondaryUnitIds: [],
   active: true,
+  erased: false,
 };
 const malee: PersonDetail = {
   ...somchai,
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/db ./internal/people ./internal/pdpa ./internal/httpapi
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
github.com/ChanatpakornS/Vein/src/server/internal/pdpa: no non-test Go files in src/server/internal/pdpa
--- FAIL: TestAC58EveryTableHasTheTenantPolicy (0.04s)
    db_test.go:205: reviewedDefiners lists public.orgs_with_lapsed_people(timestamp with time zone), which does not exist or is not SECURITY DEFINER; remove it
--- FAIL: TestAC58TenantLeaksRunsTheHardenedGuard (0.10s)
    --- FAIL: TestAC58TenantLeaksRunsTheHardenedGuard/AC-58/tenantLeaks_flags_TRUNCATE_held_through_a_role_the_app_role_can_SET_ROLE_to_without_inheriting_it (0.02s)
        hardening_acceptance_test.go:174: premise: tenantLeaks flags the schema before the setup: ["reviewedDefiners lists public.orgs_with_lapsed_people(timestamp with time zone), which does not exist or is not SECURITY DEFINER; remove it"]
    --- FAIL: TestAC58TenantLeaksRunsTheHardenedGuard/AC-58/tenantLeaks_flags_a_rewrite_rule_on_a_tenant_table (0.01s)
        hardening_acceptance_test.go:174: premise: tenantLeaks flags the schema before the setup: ["reviewedDefiners lists public.orgs_with_lapsed_people(timestamp with time zone), which does not exist or is not SECURITY DEFINER; remove it"]
    --- FAIL: TestAC58TenantLeaksRunsTheHardenedGuard/AC-58/tenantLeaks_flags_a_current_org_id()_redefined_as_IMMUTABLE (0.01s)
        hardening_acceptance_test.go:174: premise: tenantLeaks flags the schema before the setup: ["reviewedDefiners lists public.orgs_with_lapsed_people(timestamp with time zone), which does not exist or is not SECURITY DEFINER; remove it"]
    --- FAIL: TestAC58TenantLeaksRunsTheHardenedGuard/AC-58/tenantLeaks_flags_a_unique_key_on_a_tenant_table_without_org_id (0.01s)
        hardening_acceptance_test.go:174: premise: tenantLeaks flags the schema before the setup: ["reviewedDefiners lists public.orgs_with_lapsed_people(timestamp with time zone), which does not exist or is not SECURITY DEFINER; remove it"]
```

From `src/web`:

```sh
pnpm vitest run src/screens/People.qa.test.tsx src/screens/PeopleScreen.test.tsx src/screens/Roles.qa.test.tsx src/screens/RolesScreen.test.tsx
```

Expected: the four fixtures still pass at this point; they only fail `pnpm typecheck` once the regenerated `PersonDetail` requires `erased` (Step 4).

```text
 Test Files  4 passed (4)
      Tests  97 passed (97)
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index bce358f..7f116fc 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -276,6 +276,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/org` | Organisations, the unit tree, trading boundaries, settings and the setup checklist |
 | `internal/track` | Profession tracks and rank ladders |
 | `internal/people` | Staff and unit memberships, and applying an import |
+| `internal/pdpa` | A person's data under PDPA (AC-61): exporting it, erasing it, and anonymising staff deactivated a year ago |
 | `internal/sheet` | Reading the first sheet of an `.xlsx` file within set bounds, which both imports share |
 | `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
 | `internal/roster` | Rosters and shifts: months, shift times in the organisation's time zone, the checks a shift passes, and what an import does |
@@ -354,13 +355,14 @@ rules; where the code departs from one, the rule names the exception.
    of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
    then `GRANT EXECUTE … TO vein_app`), and returns no more than its
    purpose needs, and not a set; the guard pins its body and all of these.
-   There are three: `org_by_slug` (migration 0006), which finds the
+   There are four: `org_by_slug` (migration 0006), which finds the
    organisation for a subdomain before anyone signs in and returns only its
    ID; `orgs_with_due_listings` (migration 0020), which finds the
    organisations the cutoff sweep must visit and returns only their IDs, as
-   an array; and `orgs_with_notice_work` (migration 0021), which finds the
+   an array; `orgs_with_notice_work` (migration 0021), which finds the
    organisations the notifier must visit, as `orgs_with_due_listings`
-   does. Every view has `security_invoker`; otherwise it reads tables as its
+   does; and `orgs_with_lapsed_people` (migration 0022), which finds the
+   organisations with someone the anonymiser must erase, as they do. Every view has `security_invoker`; otherwise it reads tables as its
    owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
```

Create `src/server/internal/db/migrations/0022_pdpa.sql`:

```sql
-- A person's data under PDPA (AC-61). A person asks for their data and gets
-- it exported; an erasure anonymises their row and deletes what else is
-- theirs alone, keeping the names the audit log copied in (0008); and the
-- staff deactivated a year ago are anonymised by Vein itself.
--
-- deactivated_at is when the person was last deactivated, NULL while they
-- are active (persons_deactivated_check). persons_deactivated_at keeps it,
-- whatever writes active: it stamps a person who becomes inactive with the
-- transaction's start, clears it for one who becomes active again, and
-- keeps it for one who stays inactive unless the write sets it. A
-- person who was inactive before this migration counts from their last
-- person.deactivated event, or from the migration if the log has none, so
-- no one is anonymised early.
--
-- erased_at is when the person's data was erased; an erased person stays
-- inactive (persons_erased_check), so they are never signed in or rostered
-- again under the anonymous name.
ALTER TABLE persons
    ADD COLUMN deactivated_at timestamptz,
    ADD COLUMN erased_at      timestamptz;

UPDATE persons p SET deactivated_at = coalesce(
    (SELECT max(e.occurred_at) FROM audit_events e
     WHERE e.org_id = p.org_id AND e.target_type = 'person' AND e.target_id = p.id AND e.action = 'person.deactivated'),
    now())
WHERE NOT p.active;

-- The function is SECURITY INVOKER, reads no table, and pins search_path,
-- as the tenant guard asks of every trigger function. It is a BEFORE row
-- trigger, so the row it stamps is the row the checks below see.
CREATE FUNCTION persons_deactivated_at() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NEW.active THEN
        NEW.deactivated_at := NULL;
    ELSIF TG_OP = 'INSERT' OR OLD.active THEN
        NEW.deactivated_at := now();
    ELSE
        NEW.deactivated_at := coalesce(NEW.deactivated_at, OLD.deactivated_at);
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER persons_deactivated_at
    BEFORE INSERT OR UPDATE ON persons
    FOR EACH ROW EXECUTE FUNCTION persons_deactivated_at();

ALTER TABLE persons
    ADD CONSTRAINT persons_deactivated_check CHECK (active = (deactivated_at IS NULL)),
    ADD CONSTRAINT persons_erased_check CHECK (erased_at IS NULL OR NOT active);

-- The people Vein anonymises next, in each organisation.
CREATE INDEX persons_lapsed ON persons (org_id, deactivated_at) WHERE erased_at IS NULL AND NOT active;

-- The daily anonymiser (internal/pdpa) works in one organisation's
-- transaction at a time, so it first needs to know which organisations have
-- someone deactivated at or before p_before and not yet erased, which
-- row-level security hides from it outside them. orgs_with_lapsed_people
-- returns their IDs as an array, empty for none, and nothing else. It is
-- reviewed as orgs_with_due_listings (0020) is: SECURITY DEFINER, its table
-- named with its schema, search_path pinned, executable by vein_app alone,
-- and its body pinned by the tenant guard (reviewedDefiners in
-- internal/db/db_test.go).
CREATE FUNCTION orgs_with_lapsed_people(p_before timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT p.org_id), '{}') FROM public.persons p WHERE NOT p.active AND p.erased_at IS NULL AND p.deactivated_at <= p_before $$;
REVOKE ALL ON FUNCTION orgs_with_lapsed_people(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_lapsed_people(timestamptz) TO vein_app;
```

Change `src/server/internal/httpapi/errors.go`:

```diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 58ef39a..3b77c4b 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -13,6 +13,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
 	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
@@ -154,6 +155,8 @@ var refusals = []refusal{
 	{trade.ErrOverrideNotAllowed, &apiError{status: http.StatusForbidden, code: "override_not_allowed"}},
 	{trade.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
 	{rosterexport.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
+	{pdpa.ErrStillActive, &apiError{status: http.StatusConflict, code: "person_active"}},
+	{people.ErrErased, &apiError{status: http.StatusConflict, code: "person_erased"}},
 	{trade.ErrTypeElsewhere, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
 	{trade.ErrNotUrgent, &apiError{status: http.StatusConflict, code: "not_urgent"}},
 	{trade.ErrStarted, &apiError{status: http.StatusConflict, code: "shift_started"}},
```

Change `src/server/internal/httpapi/openapi.json`:

```diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index b4508d7..92221b1 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -214,7 +214,7 @@
         "operationId": "setPersonActive",
         "x-vein-access": "permitted",
         "x-vein-permission": "people.manage",
-        "summary": "Deactivate or reactivate a person (AC-05); needs people.manage at their home unit and every permission of each of their roles at its unit (AC-06), for a reactivation those of the roles they get back. Setting the state they already have changes nothing. Deactivating ends their sessions; the last Org Admin cannot be deactivated (409 last_org_admin).",
+        "summary": "Deactivate or reactivate a person (AC-05); needs people.manage at their home unit and every permission of each of their roles at its unit (AC-06), for a reactivation those of the roles they get back. Setting the state they already have changes nothing. Deactivating ends their sessions; the last Org Admin cannot be deactivated (409 last_org_admin), and a person whose data was erased is not reactivated (409 person_erased).",
         "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
         "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SetActive" } } } },
         "responses": {
@@ -228,6 +228,48 @@
         }
       }
     },
+    "/people/{id}/data": {
+      "get": {
+        "operationId": "getPersonData",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Everything Vein holds about a person (AC-61), to hand them when they ask: their row, units, roles, LINE link, digest, shifts, listings, requests, notices and the audit events they made; never a password's hash, a code or a session. Needs people.manage at their home unit (403 forbidden); a person who is not the organisation's answers 404 not_found. Records person.data_exported.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The person's data", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonalData" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/people/{id}/erase": {
+      "post": {
+        "operationId": "erasePerson",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Erase a person's data (AC-61): delete their password and codes, sessions, LINE link, digest, roles and notices, clear the reasons they wrote on their listings, and anonymise their name and staff ID, so rosters and trades keep their shape; the audit log keeps the names it holds, and records person.erased. Needs people.manage at their home unit (403 forbidden). An active person answers 409 person_active: deactivate them first. Erasing a person erased before changes nothing.",
+        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
+        "responses": {
+          "200": { "description": "The person, erased", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonDetail" } } } },
+          "401": { "$ref": "#/components/responses/Error" },
+          "403": { "$ref": "#/components/responses/Error" },
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
+    "/my-data": {
+      "get": {
+        "operationId": "getMyData",
+        "x-vein-access": "member",
+        "summary": "Everything Vein holds about the signed-in person (AC-61), as getPersonData answers it, for them to download.",
+        "responses": {
+          "200": { "description": "Your data", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/PersonalData" } } } },
+          "401": { "$ref": "#/components/responses/Error" }
+        }
+      }
+    },
     "/people/import": {
       "post": {
         "operationId": "importPeople",
@@ -1332,7 +1374,7 @@
       },
       "PersonDetail": {
         "type": "object",
-        "required": ["id", "staffId", "name", "trackId", "rankId", "homeUnitId", "secondaryUnitIds", "active"],
+        "required": ["id", "staffId", "name", "trackId", "rankId", "homeUnitId", "secondaryUnitIds", "active", "erased"],
         "properties": {
           "id": { "type": "string", "format": "uuid" },
           "staffId": { "type": "string" },
@@ -1341,7 +1383,54 @@
           "rankId": { "type": "string", "format": "uuid" },
           "homeUnitId": { "type": "string", "format": "uuid" },
           "secondaryUnitIds": { "type": "array", "items": { "type": "string", "format": "uuid" } },
-          "active": { "type": "boolean" }
+          "active": { "type": "boolean" },
+          "erased": { "type": "boolean", "description": "The person's data was erased (AC-61): the name and staff ID are anonymous, and the person stays inactive." }
+        }
+      },
+      "PersonalData": {
+        "type": "object",
+        "description": "Everything Vein holds about a person (AC-61). Times are UTC.",
+        "required": ["exportedAt", "person", "units", "roles", "shifts", "listings", "requests", "notices", "actions"],
+        "properties": {
+          "exportedAt": { "type": "string", "format": "date-time" },
+          "person": {
+            "type": "object",
+            "required": ["id", "staffId", "name", "track", "rank", "active", "createdAt", "hasPassword"],
+            "properties": {
+              "id": { "type": "string", "format": "uuid" },
+              "staffId": { "type": "string" },
+              "name": { "type": "string" },
+              "track": { "type": "string" },
+              "rank": { "type": "string" },
+              "active": { "type": "boolean" },
+              "createdAt": { "type": "string", "format": "date-time" },
+              "deactivatedAt": { "type": "string", "format": "date-time" },
+              "erasedAt": { "type": "string", "format": "date-time" },
+              "hasPassword": { "type": "boolean" }
+            }
+          },
+          "units": { "type": "array", "items": { "type": "object", "required": ["name", "home"], "properties": { "name": { "type": "string" }, "home": { "type": "boolean" } } } },
+          "roles": { "type": "array", "items": { "type": "object", "required": ["role", "unit", "assignedAt"], "properties": { "role": { "type": "string" }, "unit": { "type": "string" }, "assignedAt": { "type": "string", "format": "date-time" } } } },
+          "line": { "type": "object", "required": ["userId", "consentedAt", "linkedAt"], "properties": { "userId": { "type": "string" }, "consentedAt": { "type": "string", "format": "date-time" }, "linkedAt": { "type": "string", "format": "date-time" } } },
+          "digest": { "type": "object", "required": ["sendAt", "optedInAt"], "properties": { "sendAt": { "type": "string" }, "optedInAt": { "type": "string", "format": "date-time" } } },
+          "shifts": { "type": "array", "items": { "type": "object", "required": ["date", "unit", "code", "startsAt", "endsAt", "holds", "rostered"], "properties": { "date": { "type": "string", "format": "date" }, "unit": { "type": "string" }, "code": { "type": "string" }, "startsAt": { "type": "string", "format": "date-time" }, "endsAt": { "type": "string", "format": "date-time" }, "holds": { "type": "boolean" }, "rostered": { "type": "boolean" } } } },
+          "listings": { "type": "array", "items": { "$ref": "#/components/schemas/PersonalTrade" } },
+          "requests": { "type": "array", "items": { "$ref": "#/components/schemas/PersonalTrade" } },
+          "notices": { "type": "array", "items": { "type": "object", "required": ["kind", "createdAt", "pushState"], "properties": { "kind": { "type": "string" }, "createdAt": { "type": "string", "format": "date-time" }, "readAt": { "type": "string", "format": "date-time" }, "pushState": { "type": "string" } } } },
+          "actions": { "type": "array", "items": { "type": "object", "required": ["at", "action", "target"], "properties": { "at": { "type": "string", "format": "date-time" }, "action": { "type": "string" }, "target": { "type": "string" } } } }
+        }
+      },
+      "PersonalTrade": {
+        "type": "object",
+        "required": ["date", "unit", "state", "createdAt"],
+        "properties": {
+          "date": { "type": "string", "format": "date" },
+          "unit": { "type": "string" },
+          "kind": { "type": "string" },
+          "state": { "type": "string" },
+          "reason": { "type": "string" },
+          "onTop": { "type": "integer" },
+          "createdAt": { "type": "string", "format": "date-time" }
         }
       },
       "NewMembership": {
```

Create `src/server/internal/httpapi/pdpa.go`:

```go
package httpapi

import (
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
)

// getMyData answers everything Vein holds about the signed-in person
// (AC-61), as pdpa.Export gathers it, for them to download.
func getMyData(c *call) (int, any, error) {
	d, err := pdpa.Export(c.ctx, c.tx, c.principal.PersonID, c.now)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, d, nil
}

// getPersonData answers everything Vein holds about a person (AC-61), for
// someone who holds people.manage at their home unit to hand them when
// they ask, and records who exported it in person.data_exported.
func getPersonData(c *call) (int, any, error) {
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	d, err := pdpa.Export(c.ctx, c.tx, p.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "person.data_exported", TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID}); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, d, nil
}

// erasePerson erases a person's data (AC-61), as pdpa.Erase does, for
// someone who holds people.manage at their home unit, and answers the
// person as the people list shows them. An active person is 409
// person_active: they are deactivated first. Erasing a person erased
// before changes nothing and records nothing.
func erasePerson(c *call) (int, any, error) {
	p, err := c.managedPerson()
	if err != nil {
		return 0, nil, err
	}
	if _, err := pdpa.Erase(c.ctx, c.tx, audit.Person(c.principal.PersonID), p.ID); err != nil {
		return 0, nil, err
	}
	if p, err = people.Get(c.ctx, c.tx, p.ID); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, personListOf(p), nil
}
```

Change `src/server/internal/httpapi/people.go`:

```diff
diff --git a/src/server/internal/httpapi/people.go b/src/server/internal/httpapi/people.go
index 9daaf87..318116f 100644
--- a/src/server/internal/httpapi/people.go
+++ b/src/server/internal/httpapi/people.go
@@ -145,6 +145,8 @@ type personListBody struct {
 	HomeUnitID       string   `json:"homeUnitId"`
 	SecondaryUnitIDs []string `json:"secondaryUnitIds"`
 	Active           bool     `json:"active"`
+	// Erased reports that the person's data was erased (AC-61).
+	Erased bool `json:"erased"`
 }
 
 func personListOf(p people.Person) personListBody {
@@ -153,7 +155,7 @@ func personListOf(p people.Person) personListBody {
 		secondary = []string{}
 	}
 	return personListBody{ID: p.ID, StaffID: p.StaffID, Name: p.Name, TrackID: p.TrackID, RankID: p.RankID,
-		HomeUnitID: p.HomeUnitID, SecondaryUnitIDs: secondary, Active: p.Active}
+		HomeUnitID: p.HomeUnitID, SecondaryUnitIDs: secondary, Active: p.Active, Erased: p.Erased}
 }
 
 // listPeople returns, by staff ID, the people whose home unit the caller
```

Change `src/server/internal/httpapi/routes.go`:

```diff
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
index ff37816..a88116c 100644
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -32,6 +32,9 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/people/{id}/memberships", access: permitted, perm: rbac.ManagePeople, body: bodyOf[membershipBody], handle: addMembership},
 	{method: http.MethodDelete, path: "/api/v1/people/{id}/memberships/{unitId}", access: permitted, perm: rbac.ManagePeople, handle: removeMembership},
 	{method: http.MethodPut, path: "/api/v1/people/{id}/active", access: permitted, perm: rbac.ManagePeople, body: bodyOf[activeBody], handle: setPersonActive},
+	{method: http.MethodGet, path: "/api/v1/people/{id}/data", access: permitted, perm: rbac.ManagePeople, handle: getPersonData},
+	{method: http.MethodPost, path: "/api/v1/people/{id}/erase", access: permitted, perm: rbac.ManagePeople, handle: erasePerson},
+	{method: http.MethodGet, path: "/api/v1/my-data", access: member, handle: getMyData},
 	{method: http.MethodPost, path: "/api/v1/people/import", access: permitted, perm: rbac.ManagePeople, body: bodyOf[importBody],
 		maxBody: maxImportBytes, handle: importPeople},
 	{method: http.MethodGet, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, handle: getSettings},
```

Create `src/server/internal/pdpa/pdpa.go`:

```go
// Package pdpa answers a person's rights over their data under Thailand's
// Personal Data Protection Act (AC-61): Export gathers everything Vein holds
// about them; Erase deletes what is theirs alone and anonymises their row,
// keeping the names the audit log copied in; and AnonymiseLapsed erases the
// staff deactivated a year ago. The audit log itself is kept for the life
// of the contract and never changed (migration 0008).
package pdpa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ErasedName is the name an erased person's row keeps; the app shows its
// own word for it.
const ErasedName = "(erased)"

// Lapse is how long after their deactivation Vein anonymises a person.
const Lapse = "1 year"

// ErrStillActive reports a person who is active: they are deactivated
// first, which settles their trades (AC-54), and then erased.
var ErrStillActive = errors.New("an active person's data is not erased; deactivate them first")

// vein is Vein itself, as the actor of the anonymiser's erasures.
var vein = audit.Actor{Kind: audit.ActorSystem, Name: "Vein"}

// Data is everything Vein holds about a person, as Export gathers it. Times
// are UTC; the app shows them in the organisation's time zone.
type Data struct {
	ExportedAt time.Time    `json:"exportedAt"`
	Person     PersonData   `json:"person"`
	Units      []UnitData   `json:"units"`
	Roles      []RoleData   `json:"roles"`
	LINE       *LINEData    `json:"line,omitempty"`
	Digest     *DigestData  `json:"digest,omitempty"`
	Shifts     []ShiftData  `json:"shifts"`
	Listings   []TradeData  `json:"listings"`
	Requests   []TradeData  `json:"requests"`
	Notices    []NoticeData `json:"notices"`
	Actions    []ActionData `json:"actions"`
}

// PersonData is the person's own row.
type PersonData struct {
	ID            string     `json:"id"`
	StaffID       string     `json:"staffId"`
	Name          string     `json:"name"`
	Track         string     `json:"track"`
	Rank          string     `json:"rank"`
	Active        bool       `json:"active"`
	CreatedAt     time.Time  `json:"createdAt"`
	DeactivatedAt *time.Time `json:"deactivatedAt,omitempty"`
	ErasedAt      *time.Time `json:"erasedAt,omitempty"`
	HasPassword   bool       `json:"hasPassword"`
}

// UnitData is a unit the person is a member of.
type UnitData struct {
	Name string `json:"name"`
	Home bool   `json:"home"`
}

// RoleData is a role the person holds at a unit.
type RoleData struct {
	Role       string    `json:"role"`
	Unit       string    `json:"unit"`
	AssignedAt time.Time `json:"assignedAt"`
}

// LINEData is the person's LINE link (AC-09).
type LINEData struct {
	UserID      string    `json:"userId"`
	ConsentedAt time.Time `json:"consentedAt"`
	LinkedAt    time.Time `json:"linkedAt"`
}

// DigestData is the person's digest subscription (AC-49).
type DigestData struct {
	SendAt    string    `json:"sendAt"`
	OptedInAt time.Time `json:"optedInAt"`
}

// ShiftData is a shift the person holds or the roster gave them.
type ShiftData struct {
	Date     string    `json:"date"`
	Unit     string    `json:"unit"`
	Code     string    `json:"code"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Holds    bool      `json:"holds"`
	Rostered bool      `json:"rostered"`
}

// TradeData is a listing the person made or a request they sent, with the
// shift's date and unit.
type TradeData struct {
	Date      string    `json:"date"`
	Unit      string    `json:"unit"`
	Kind      string    `json:"kind,omitempty"`
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	OnTop     *int      `json:"onTop,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// NoticeData is a notice the person got.
type NoticeData struct {
	Kind      string     `json:"kind"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	PushState string     `json:"pushState"`
}

// ActionData is an audit event the person made.
type ActionData struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Target string    `json:"target"`
}

// Export returns everything Vein holds about person personID of the
// organisation tx is scoped to, at now (AC-61): their row, units, roles,
// LINE link, digest, shifts, listings, requests, notices and the audit
// events they made. Secrets are not data about the person and are left
// out: a password's hash, codes and sessions; whether they have a password
// is said. A person who is not the organisation's, or an ID that is not a
// UUID, returns an error wrapping db.ErrNotFound.
func Export(ctx context.Context, tx pgx.Tx, personID string, now time.Time) (Data, error) {
	if err := db.CheckID(personID); err != nil {
		return Data{}, fmt.Errorf("export person data: %w", err)
	}
	d := Data{ExportedAt: now.UTC()}
	p := &d.Person
	err := tx.QueryRow(ctx, `
		SELECT p.id::text, p.staff_id, p.name, t.name, r.name, p.active, p.created_at, p.deactivated_at, p.erased_at,
		       EXISTS (SELECT 1 FROM credentials c WHERE c.org_id = p.org_id AND c.person_id = p.id AND c.password_hash IS NOT NULL)
		FROM persons p
		JOIN tracks t ON t.org_id = p.org_id AND t.id = p.track_id
		JOIN ranks r ON r.org_id = p.org_id AND r.id = p.rank_id
		WHERE p.id = $1`, personID).
		Scan(&p.ID, &p.StaffID, &p.Name, &p.Track, &p.Rank, &p.Active, &p.CreatedAt, &p.DeactivatedAt, &p.ErasedAt, &p.HasPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, fmt.Errorf("export person data: person: %w", db.ErrNotFound)
	}
	if err != nil {
		return Data{}, fmt.Errorf("export person data: %w", err)
	}
	if d.Units, err = collect(ctx, tx, `
		SELECT u.name, m.is_home FROM memberships m JOIN units u ON u.org_id = m.org_id AND u.id = m.unit_id
		WHERE m.person_id = $1 ORDER BY m.is_home DESC, u.name`, personID,
		func(r pgx.CollectableRow, u *UnitData) error { return r.Scan(&u.Name, &u.Home) }); err != nil {
		return Data{}, err
	}
	if d.Roles, err = collect(ctx, tx, `
		SELECT coalesce(ro.name, a.builtin_role), u.name, a.created_at FROM role_assignments a
		JOIN units u ON u.org_id = a.org_id AND u.id = a.unit_id
		LEFT JOIN roles ro ON ro.org_id = a.org_id AND ro.id = a.role_id
		WHERE a.person_id = $1 ORDER BY a.created_at, a.id`, personID,
		func(r pgx.CollectableRow, x *RoleData) error { return r.Scan(&x.Role, &x.Unit, &x.AssignedAt) }); err != nil {
		return Data{}, err
	}
	links, err := collect(ctx, tx, "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1", personID,
		func(r pgx.CollectableRow, x *LINEData) error { return r.Scan(&x.UserID, &x.ConsentedAt, &x.LinkedAt) })
	if err != nil {
		return Data{}, err
	}
	if len(links) > 0 {
		d.LINE = &links[0]
	}
	digests, err := collect(ctx, tx, "SELECT to_char(send_at, 'HH24:MI'), opted_in_at FROM digest_subscriptions WHERE person_id = $1",
		personID, func(r pgx.CollectableRow, x *DigestData) error { return r.Scan(&x.SendAt, &x.OptedInAt) })
	if err != nil {
		return Data{}, err
	}
	if len(digests) > 0 {
		d.Digest = &digests[0]
	}
	if d.Shifts, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, st.code, s.starts_at, s.ends_at,
		       coalesce(s.holder_id = $1, false), coalesce(s.rostered_holder_id = $1, false)
		FROM shifts s JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		JOIN shift_types st ON st.org_id = s.org_id AND st.id = s.shift_type_id
		WHERE s.holder_id = $1 OR s.rostered_holder_id = $1 ORDER BY s.starts_at, s.id`, personID,
		func(r pgx.CollectableRow, x *ShiftData) error {
			return r.Scan(&x.Date, &x.Unit, &x.Code, &x.StartsAt, &x.EndsAt, &x.Holds, &x.Rostered)
		}); err != nil {
		return Data{}, err
	}
	if d.Listings, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, l.kind, l.state, coalesce(l.reason, ''), l.on_top, l.created_at
		FROM listings l JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE l.listed_by = $1 ORDER BY l.created_at, l.id`, personID,
		func(r pgx.CollectableRow, x *TradeData) error {
			return r.Scan(&x.Date, &x.Unit, &x.Kind, &x.State, &x.Reason, &x.OnTop, &x.CreatedAt)
		}); err != nil {
		return Data{}, err
	}
	if d.Requests, err = collect(ctx, tx, `
		SELECT s.shift_date::text, u.name, q.state, coalesce(q.reason, ''), q.created_at
		FROM trade_requests q JOIN listings l ON l.org_id = q.org_id AND l.id = q.listing_id
		JOIN shifts s ON s.org_id = l.org_id AND s.id = l.shift_id
		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
		WHERE q.requester_id = $1 ORDER BY q.created_at, q.id`, personID,
		func(r pgx.CollectableRow, x *TradeData) error {
			return r.Scan(&x.Date, &x.Unit, &x.State, &x.Reason, &x.CreatedAt)
		}); err != nil {
		return Data{}, err
	}
	if d.Notices, err = collect(ctx, tx, `
		SELECT kind, created_at, read_at, push_state FROM notifications WHERE person_id = $1 ORDER BY created_at, id`, personID,
		func(r pgx.CollectableRow, x *NoticeData) error {
			return r.Scan(&x.Kind, &x.CreatedAt, &x.ReadAt, &x.PushState)
		}); err != nil {
		return Data{}, err
	}
	if d.Actions, err = collect(ctx, tx, `
		SELECT occurred_at, action, target_label FROM audit_events WHERE actor_person_id = $1 ORDER BY occurred_at, id`, personID,
		func(r pgx.CollectableRow, x *ActionData) error { return r.Scan(&x.At, &x.Action, &x.Target) }); err != nil {
		return Data{}, err
	}
	return d, nil
}

// collect runs query with personID and scans each row into a T with scan;
// an empty result is an empty slice, so the export lists it as [].
func collect[T any](ctx context.Context, tx pgx.Tx, query, personID string, scan func(pgx.CollectableRow, *T) error) ([]T, error) {
	rows, err := tx.Query(ctx, query, personID)
	if err != nil {
		return nil, fmt.Errorf("export person data: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (T, error) {
		var x T
		err := scan(r, &x)
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("export person data: %w", err)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// Erase erases person personID's data on behalf of actor (AC-61), and
// reports whether it did: a person erased before is left as they are. It
// deletes their password and codes, sessions, LINE link and link requests,
// digest subscription, role assignments and notices; clears the reasons
// they wrote on their listings; and anonymises their row, whose name
// becomes ErasedName and whose staff ID becomes erased- and their ID's hex,
// so the rosters, trades and decisions that name them keep their shape. The
// names the audit log copied in stay, as AC-61 allows, and a person.erased
// event records the erasure. An active person returns ErrStillActive; one
// who is not the organisation's, an error wrapping db.ErrNotFound. Their row
// is locked until tx ends.
func Erase(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string) (bool, error) {
	if err := db.CheckID(personID); err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	var name, home string
	var active, erased bool
	err := tx.QueryRow(ctx, `
		SELECT p.name, p.active, p.erased_at IS NOT NULL,
		       coalesce((SELECT m.unit_id::text FROM memberships m WHERE m.org_id = p.org_id AND m.person_id = p.id AND m.is_home), '')
		FROM persons p WHERE p.id = $1 FOR NO KEY UPDATE`, personID).Scan(&name, &active, &erased, &home)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("erase person data: person: %w", db.ErrNotFound)
	}
	if err != nil {
		return false, fmt.Errorf("erase person data: %w", err)
	}
	if erased {
		return false, nil
	}
	if active {
		return false, ErrStillActive
	}
	for _, q := range []string{
		"DELETE FROM credentials WHERE person_id = $1",
		"DELETE FROM sessions WHERE person_id = $1",
		"DELETE FROM line_link_requests WHERE person_id = $1",
		"DELETE FROM line_links WHERE person_id = $1",
		"DELETE FROM digest_subscriptions WHERE person_id = $1",
		"DELETE FROM role_assignments WHERE person_id = $1",
		"DELETE FROM notifications WHERE person_id = $1",
		"UPDATE listings SET reason = NULL WHERE listed_by = $1 AND reason IS NOT NULL",
		`UPDATE persons SET name = '` + ErasedName + `', staff_id = 'erased-' || replace(id::text, '-', ''), erased_at = now()
		 WHERE id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, personID); err != nil {
			return false, fmt.Errorf("erase person data: %w", err)
		}
	}
	if err := audit.Record(ctx, tx, actor, audit.Event{Action: "person.erased", TargetType: "person", TargetID: personID,
		TargetLabel: name, ScopeUnitID: home}); err != nil {
		return false, err
	}
	return true, nil
}

// AnonymiseLapsed erases, as Vein, the data of each person of the
// organisation tx is scoped to who was deactivated a Lapse or more before
// now and is not yet erased (AC-61), skipping one another transaction
// holds, and returns how many it erased.
func AnonymiseLapsed(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text FROM persons
		WHERE NOT active AND erased_at IS NULL AND deactivated_at <= $1::timestamptz - $2::interval
		ORDER BY deactivated_at, id
		FOR NO KEY UPDATE SKIP LOCKED`, now, Lapse)
	if err != nil {
		return 0, fmt.Errorf("anonymise lapsed people: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("anonymise lapsed people: %w", err)
	}
	n := 0
	for _, id := range ids {
		erased, err := Erase(ctx, tx, vein, id)
		if err != nil {
			return n, fmt.Errorf("anonymise lapsed people: %w", err)
		}
		if erased {
			n++
		}
	}
	return n, nil
}

// LapsedOrgs returns the organisations with someone to anonymise at now,
// through orgs_with_lapsed_people (migration 0022), which row-level security
// does not hide them from.
func LapsedOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_lapsed_people($1::timestamptz - $2::interval)::text[]", now, Lapse).
		Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with people to anonymise: %w", err)
	}
	return ids, nil
}
```

Change `src/server/internal/people/manage.go`:

```diff
diff --git a/src/server/internal/people/manage.go b/src/server/internal/people/manage.go
index 86c37c8..e5b27be 100644
--- a/src/server/internal/people/manage.go
+++ b/src/server/internal/people/manage.go
@@ -46,21 +46,22 @@ func Members(ctx context.Context, tx pgx.Tx, unitID string) ([]Person, error) {
 func listWhere(ctx context.Context, tx pgx.Tx, cond string, args ...any) ([]Person, error) {
 	rows, err := tx.Query(ctx, `
 		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
-		       coalesce(h.unit_id::text, ''),
+		       p.erased_at IS NOT NULL, coalesce(h.unit_id::text, ''),
 		       coalesce(array_agg(s.unit_id::text ORDER BY s.unit_id) FILTER (WHERE s.unit_id IS NOT NULL), '{}')
 		FROM persons p
 		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
 		LEFT JOIN memberships h ON h.org_id = p.org_id AND h.person_id = p.id AND h.is_home
 		LEFT JOIN memberships s ON s.org_id = p.org_id AND s.person_id = p.id AND NOT s.is_home
 		WHERE `+cond+`
-		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, h.unit_id
+		GROUP BY p.id, p.staff_id, p.name, p.track_id, p.rank_id, r.level, p.active, p.erased_at, h.unit_id
 		ORDER BY p.staff_id, p.id`, args...)
 	if err != nil {
 		return nil, err
 	}
 	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
 		var p Person
-		err := row.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.HomeUnitID, &p.SecondaryUnitIDs)
+		err := row.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.Erased, &p.HomeUnitID,
+			&p.SecondaryUnitIDs)
 		if len(p.SecondaryUnitIDs) == 0 {
 			p.SecondaryUnitIDs = nil
 		}
@@ -108,7 +109,10 @@ func RemoveSecondary(ctx context.Context, tx pgx.Tx, personID, unitID string) er
 // checking first that the organisation keeps an Org Admin
 // (rbac.CheckNotLastOrgAdmin), are the caller's. A person who is not the
 // organisation's, or an ID that is not a UUID, returns an error wrapping
-// db.ErrNotFound.
+// db.ErrNotFound, and activating a person whose data was erased,
+// ErrErased. The database records when the person was deactivated
+// (persons.deactivated_at, migration 0022), which the anonymiser counts a
+// year from (AC-61).
 //
 // The person's row stays locked until tx ends, so the state it reports is
 // the one it changed. Its read locks the row FOR NO KEY UPDATE, which lets
@@ -122,8 +126,9 @@ func SetActive(ctx context.Context, tx pgx.Tx, id string, active bool) (bool, er
 	if err := db.CheckID(id); err != nil {
 		return false, fmt.Errorf("set active: %w", err)
 	}
-	var was bool
-	err := tx.QueryRow(ctx, "SELECT active FROM persons WHERE id = $1::uuid FOR NO KEY UPDATE", id).Scan(&was)
+	var was, erased bool
+	err := tx.QueryRow(ctx, "SELECT active, erased_at IS NOT NULL FROM persons WHERE id = $1::uuid FOR NO KEY UPDATE", id).
+		Scan(&was, &erased)
 	if errors.Is(err, pgx.ErrNoRows) {
 		return false, fmt.Errorf("set active: person %q: %w", id, db.ErrNotFound)
 	}
@@ -133,6 +138,9 @@ func SetActive(ctx context.Context, tx pgx.Tx, id string, active bool) (bool, er
 	if was == active {
 		return false, nil
 	}
+	if active && erased {
+		return false, fmt.Errorf("set active: %w", ErrErased)
+	}
 	if _, err := tx.Exec(ctx, "UPDATE persons SET active = $2 WHERE id = $1::uuid", id, active); err != nil {
 		return false, fmt.Errorf("set active: %w", err)
 	}
```

Change `src/server/internal/people/people.go`:

```diff
diff --git a/src/server/internal/people/people.go b/src/server/internal/people/people.go
index 56edc96..43aa0ec 100644
--- a/src/server/internal/people/people.go
+++ b/src/server/internal/people/people.go
@@ -27,6 +27,9 @@ type Person struct {
 	// rank of every track is at eligibility.LowestRankLevel.
 	RankLevel int
 	Active    bool
+	// Erased reports that the person's data was erased (AC-61): their name
+	// and staff ID are anonymous, and they stay inactive.
+	Erased bool
 	// HomeUnitID is the person's one home unit.
 	HomeUnitID string
 	// SecondaryUnitIDs are the person's other units, ordered by ID, or nil if
@@ -83,6 +86,9 @@ var (
 	// ErrAlreadyMember reports a unit the person is already a member of, as
 	// their home unit or a secondary one.
 	ErrAlreadyMember = errors.New("the person is already a member of this unit")
+	// ErrErased reports a person whose data was erased (AC-61), who stays
+	// inactive.
+	ErrErased = errors.New("the person's data was erased")
 )
 
 // errEmptyName is the error for a name with no visible character: a missing
@@ -318,7 +324,7 @@ func Get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
 func get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
 	rows, err := tx.Query(ctx, `
 		SELECT p.id::text, p.staff_id, p.name, p.track_id::text, p.rank_id::text, r.level, p.active,
-		       m.unit_id::text, m.is_home
+		       p.erased_at IS NOT NULL, m.unit_id::text, m.is_home
 		FROM persons p
 		JOIN ranks r ON r.org_id = p.org_id AND r.track_id = p.track_id AND r.id = p.rank_id
 		LEFT JOIN memberships m ON m.org_id = p.org_id AND m.person_id = p.id
@@ -334,7 +340,7 @@ func get(ctx context.Context, tx pgx.Tx, id string) (Person, error) {
 	for rows.Next() {
 		var unitID *string
 		var home *bool
-		if err := rows.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &unitID, &home); err != nil {
+		if err := rows.Scan(&p.ID, &p.StaffID, &p.Name, &p.TrackID, &p.RankID, &p.RankLevel, &p.Active, &p.Erased, &unitID, &home); err != nil {
 			return Person{}, fmt.Errorf("get person %q: %w", id, err)
 		}
 		found = true
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 84c1a56..cbf2b3a 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -287,7 +287,9 @@
     "override_not_allowed": "Overriding a rule needs the Rule Override permission.",
     "roster_not_published": "The unit's roster for that month is not published yet.",
     "not_urgent": "This shift's cutoff has not been reached: it can still be traded.",
-    "shift_started": "This shift has already started."
+    "shift_started": "This shift has already started.",
+    "person_active": "Only an inactive person’s data can be erased. Deactivate them first.",
+    "person_erased": "This person’s data was erased, so they cannot be reactivated."
   },
   "admin": {
     "title": "Set up your hospital",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index f5259c2..556ff58 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -284,7 +284,9 @@
     "override_not_allowed": "การยกเว้นกฎต้องมีสิทธิ์ยกเว้นกฎ",
     "roster_not_published": "ตารางเวรของหน่วยในเดือนนั้นยังไม่ได้เผยแพร่",
     "not_urgent": "เวรนี้ยังไม่ถึงเวลาปิดรับ ยังแลกเวรได้ตามปกติ",
-    "shift_started": "เวรนี้เริ่มไปแล้ว"
+    "shift_started": "เวรนี้เริ่มไปแล้ว",
+    "person_active": "ลบข้อมูลได้เฉพาะบุคคลที่ปิดการใช้งานแล้ว โปรดปิดการใช้งานก่อน",
+    "person_erased": "ข้อมูลของบุคคลนี้ถูกลบแล้ว จึงเปิดใช้งานอีกไม่ได้"
   },
   "admin": {
     "title": "ตั้งค่าโรงพยาบาล",
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...
# then in src/web:
pnpm gen:api
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
```

Expected: `gofmt` prints nothing and every command exits 0: the whole suite, since `people.Person` and the people list change. The four web fixtures gain `erased: false`, which the regenerated `PersonDetail` requires.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/internal/db/db_test.go \
  src/server/internal/db/migration_pins_test.go \
  src/server/internal/db/migrations/0022_pdpa.sql \
  src/server/internal/httpapi/errors.go \
  src/server/internal/httpapi/openapi.json \
  src/server/internal/httpapi/pdpa.go \
  src/server/internal/httpapi/pdpa_test.go \
  src/server/internal/httpapi/people.go \
  src/server/internal/httpapi/routes.go \
  src/server/internal/httpapi/vein023_acceptance_test.go \
  src/server/internal/pdpa/pdpa.go \
  src/server/internal/pdpa/pdpa_test.go \
  src/server/internal/people/manage.go \
  src/server/internal/people/people.go \
  src/web/src/api/schema.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/People.qa.test.tsx \
  src/web/src/screens/PeopleScreen.test.tsx \
  src/web/src/screens/Roles.qa.test.tsx \
  src/web/src/screens/RolesScreen.test.tsx
git commit -m "<ticket> feat: export and erase a person's data"
```

---

### Task 9: Anonymise deactivated staff after a year (AC-61)

The anonymiser (D13): a loop in `vein-api serve` every
`VEIN_ANONYMISE_INTERVAL` (an hour) erases, as Vein, the staff deactivated
a year ago, in each organisation `orgs_with_lapsed_people` lists, each on
its own. It logs what it erased and carries on after a failure or a panic,
as the sweeper does. The tests run it with a clock a year on, for their own
organisation only.

**Files:**
- Create: `src/server/internal/pdpa/anonymiser.go`
- Modify: `src/server/cmd/vein-api/main.go`, `src/server/README.md`
- Test: `src/server/internal/pdpa/pdpa_test.go`, `src/server/cmd/vein-api/anonymise_test.go`, `src/server/cmd/vein-api/main_test.go`, `src/server/cmd/vein-api/main_acceptance_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/anonymise_test.go`:

```go
package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
)

// AC-61: serve anonymises the staff deactivated a year ago every
// VEIN_ANONYMISE_INTERVAL, hourly unless set.
func TestAC61AnonymiseIntervalIsReadFromVEIN_ANONYMISE_INTERVAL(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        time.Duration
	}{
		{"AC-61/unset, every hour", "", pdpa.Every},
		{"AC-61/0 turns the anonymiser off", "0", 0},
		{"AC-61/a duration", "15m", 15 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := anonymiseInterval(func(string) string { return tc.value })
			if err != nil || got != tc.want {
				t.Errorf("anonymiseInterval(%q) = %v, %v; want %v", tc.value, got, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"yearly", "-1h", "60"} {
		t.Run("AC-61/refuses "+bad, func(t *testing.T) {
			if _, err := anonymiseInterval(func(string) string { return bad }); err == nil ||
				!strings.Contains(err.Error(), "VEIN_ANONYMISE_INTERVAL") {
				t.Errorf("anonymiseInterval(%q) = %v, want an error naming VEIN_ANONYMISE_INTERVAL", bad, err)
			}
		})
	}
	t.Run("AC-61/serve refuses a bad one at startup", func(t *testing.T) {
		err := serveRefused(t, envOf(map[string]string{
			"VEIN_DATABASE_URL":       "postgres://nobody@127.0.0.1:1/none",
			"VEIN_ADDR":               "127.0.0.1:0",
			"VEIN_ANONYMISE_INTERVAL": "yearly",
		}))
		if err == nil || !strings.Contains(err.Error(), "VEIN_ANONYMISE_INTERVAL") {
			t.Errorf("serve = %v, want an error naming VEIN_ANONYMISE_INTERVAL", err)
		}
	})
}
```

Change `src/server/cmd/vein-api/main_acceptance_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_acceptance_test.go b/src/server/cmd/vein-api/main_acceptance_test.go
index b228f43..574e06c 100644
--- a/src/server/cmd/vein-api/main_acceptance_test.go
+++ b/src/server/cmd/vein-api/main_acceptance_test.go
@@ -223,7 +223,7 @@ type child struct {
 
 // startMainChild starts the test binary as a child that runs main with args,
 // with this process's environment less every VEIN_ variable, plus
-// VEIN_SWEEP_INTERVAL=0, VEIN_NOTIFY_INTERVAL=0 and vars. The child is killed when the test ends, if
+// VEIN_SWEEP_INTERVAL=0, VEIN_NOTIFY_INTERVAL=0, VEIN_ANONYMISE_INTERVAL=0 and vars. The child is killed when the test ends, if
 // it still runs.
 func startMainChild(t *testing.T, args []string, vars map[string]string) *child {
 	t.Helper()
@@ -239,7 +239,7 @@ func startMainChild(t *testing.T, args []string, vars map[string]string) *child
 	}
 	// As envOf does, the child does not sweep or notify the shared
 	// database unless vars turns either on.
-	env = append(env, "VEIN_SWEEP_INTERVAL=0", "VEIN_NOTIFY_INTERVAL=0")
+	env = append(env, "VEIN_SWEEP_INTERVAL=0", "VEIN_NOTIFY_INTERVAL=0", "VEIN_ANONYMISE_INTERVAL=0")
 	for k, v := range vars {
 		env = append(env, k+"="+v)
 	}
```

Change `src/server/cmd/vein-api/main_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
index 12c7c6a..39064cf 100644
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -912,13 +912,15 @@ func expectLine(t *testing.T, lines <-chan string, want string) {
 }
 
 // envOf returns a getenv that reads vars and reports every other key unset,
-// but for VEIN_SWEEP_INTERVAL and VEIN_NOTIFY_INTERVAL, 0 unless vars sets
-// them: serve's cutoff sweep and notifier visit every organisation in the
-// database, which in tests is shared, so only a test that sets one, on a
-// database of its own, turns it on.
+// but for VEIN_SWEEP_INTERVAL, VEIN_NOTIFY_INTERVAL and
+// VEIN_ANONYMISE_INTERVAL, 0 unless vars sets them: serve's cutoff sweep,
+// notifier and anonymiser visit every organisation in the database, which
+// in tests is shared, so only a test that sets one, on a database of its
+// own, turns it on.
 func envOf(vars map[string]string) func(string) string {
 	return func(key string) string {
-		if v, ok := vars[key]; ok || (key != "VEIN_SWEEP_INTERVAL" && key != "VEIN_NOTIFY_INTERVAL") {
+		if v, ok := vars[key]; ok || (key != "VEIN_SWEEP_INTERVAL" && key != "VEIN_NOTIFY_INTERVAL" &&
+			key != "VEIN_ANONYMISE_INTERVAL") {
 			return v
 		}
 		return "0"
```

Change `src/server/internal/pdpa/pdpa_test.go`:

```diff
diff --git a/src/server/internal/pdpa/pdpa_test.go b/src/server/internal/pdpa/pdpa_test.go
index 8ab9a1a..1c69057 100644
--- a/src/server/internal/pdpa/pdpa_test.go
+++ b/src/server/internal/pdpa/pdpa_test.go
@@ -5,6 +5,8 @@ import (
 	"crypto/rand"
 	"errors"
 	"fmt"
+	"io"
+	"log/slog"
 	"testing"
 	"time"
 
@@ -334,3 +336,32 @@ func TestAC61DeactivatedStaffAreAnonymisedAfterAYear(t *testing.T) {
 		}
 	})
 }
+
+// AC-61: the anonymiser serve runs erases a lapsed person, and carries on
+// after a failure until it is stopped.
+func TestAC61TheAnonymiserRunsUntilStopped(t *testing.T) {
+	pool := testdb.New(t)
+	f := newFixture(t, pool)
+	f.deactivate(t, f.ann)
+	ctx, cancel := context.WithCancel(context.Background())
+	calls := make(chan struct{}, 10)
+	due := func(ctx context.Context, now time.Time) ([]string, error) {
+		calls <- struct{}{}
+		if len(calls) == 1 {
+			panic("first round fails")
+		}
+		return []string{f.org.ID}, nil
+	}
+	yearOn := func() time.Time { return time.Now().AddDate(1, 0, 1) }
+	wait := pdpa.StartAnonymiser(ctx, pool, 10*time.Millisecond, yearOn, due,
+		slog.New(slog.NewTextHandler(io.Discard, nil)))
+	deadline := time.Now().Add(5 * time.Second)
+	for f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL") == 0 {
+		if time.Now().After(deadline) {
+			t.Fatal("AC-61: the anonymiser did not erase Ann")
+		}
+		time.Sleep(10 * time.Millisecond)
+	}
+	cancel()
+	wait()
+}
```

- [ ] **Step 2: Run them to see them fail**

From `src/server`:

```sh
go test -count=1 ./internal/pdpa ./cmd/vein-api
```

Expected: FAIL, since the code does not exist yet. The replay printed (first lines):

```text
# github.com/ChanatpakornS/Vein/src/server/internal/pdpa_test [github.com/ChanatpakornS/Vein/src/server/internal/pdpa.test]
internal/pdpa/pdpa_test.go:356:15: undefined: pdpa.StartAnonymiser
# github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [github.com/ChanatpakornS/Vein/src/server/cmd/vein-api.test]
cmd/vein-api/anonymise_test.go:18:40: undefined: pdpa.Every
cmd/vein-api/anonymise_test.go:23:16: undefined: anonymiseInterval
cmd/vein-api/anonymise_test.go:31:17: undefined: anonymiseInterval
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/pdpa [build failed]
FAIL
```

- [ ] **Step 3: Write the code**

Change `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 7f116fc..4154a6e 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -100,6 +100,7 @@ and refuses to start on a bad one:
 | `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
 | `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. |
 | `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. |
+| `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one. |
 | `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
 | `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
```

Change `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index a6be566..49cbd1f 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -23,7 +23,8 @@
 //	                  at their cutoff every VEIN_SWEEP_INTERVAL, and does the
 //	                  notification work (reminders, digests, LINE pushes)
 //	                  every VEIN_NOTIFY_INTERVAL, pushing to LINE only with
-//	                  VEIN_LINE_PUSH=on
+//	                  VEIN_LINE_PUSH=on; and it anonymises the staff
+//	                  deactivated a year ago every VEIN_ANONYMISE_INTERVAL
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api version  print the build's version
@@ -68,6 +69,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
+	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
 	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
 )
 
@@ -208,8 +210,9 @@ func migrate(ctx context.Context, getenv func(string) string) error {
 // application role from VEIN_DATABASE_URL, until ctx ends; then it shuts
 // down within shutdownTimeout (see serveOn). It returns nil after a clean
 // shutdown. Once it listens, and until it returns, it expires listings at
-// their cutoff every sweepInterval, and does the notification work every
-// notifyInterval, unless either is 0.
+// their cutoff every sweepInterval, does the notification work every
+// notifyInterval, and anonymises the staff deactivated a year ago every
+// anonymiseInterval, unless one is 0.
 //
 // serve opens its listener with listen, given ctx. If ready is not nil,
 // serve calls it with the address it listens on before it accepts
@@ -242,6 +245,10 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
 	}
+	anonymiseEvery, err := anonymiseInterval(getenv)
+	if err != nil {
+		return fmt.Errorf("serve: %w", err)
+	}
 	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
 	if err != nil {
 		return err
@@ -254,8 +261,8 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	// Deferred before serveOn runs, so the pool outlives the shutdown that
 	// waits for requests using it.
 	defer pool.Close()
-	// The cutoff sweep (AC-31) and the notifier (AC-47 to AC-49) start
-	// once serve listens and run until serve returns; stopping them and
+	// The cutoff sweep (AC-31), the notifier (AC-47 to AC-49) and the
+	// anonymiser (AC-61) start once serve listens and run until serve returns; stopping them and
 	// waiting for them, deferred after the pool's Close, come first.
 	cfg := notify.Config{Messenger: messenger, AppURL: appURLFor(deps.BaseDomain, addr)}
 	sweep := func() (stop func()) {
@@ -267,6 +274,9 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 		if notifyEvery != 0 {
 			waits = append(waits, notify.Start(jobsCtx, pool, notifyEvery, time.Now, cfg, nil, slog.Default()))
 		}
+		if anonymiseEvery != 0 {
+			waits = append(waits, pdpa.StartAnonymiser(jobsCtx, pool, anonymiseEvery, time.Now, nil, slog.Default()))
+		}
 		return func() {
 			cancel()
 			for _, wait := range waits {
@@ -499,6 +509,23 @@ func notifyInterval(getenv func(string) string) (time.Duration, error) {
 	return d, nil
 }
 
+// anonymiseInterval returns how often serve anonymises the staff
+// deactivated a year ago (AC-61), from VEIN_ANONYMISE_INTERVAL: a Go
+// duration, pdpa.Every when unset, and 0 to turn the anonymiser off. It
+// returns an error naming the variable if it is not a duration or is
+// negative.
+func anonymiseInterval(getenv func(string) string) (time.Duration, error) {
+	v := strings.TrimSpace(getenv("VEIN_ANONYMISE_INTERVAL"))
+	if v == "" {
+		return pdpa.Every, nil
+	}
+	d, err := time.ParseDuration(v)
+	if err != nil || d < 0 {
+		return 0, errors.New("VEIN_ANONYMISE_INTERVAL must be a duration, such as 1h, or 0 to turn the anonymiser off")
+	}
+	return d, nil
+}
+
 // linePush returns what the notifier pushes to LINE with, from
 // VEIN_LINE_PUSH: LINE's Messaging API for on, and nil, which pushes
 // nothing and leaves every notice in the app, when unset or off. Pushing
```

Create `src/server/internal/pdpa/anonymiser.go`:

```go
package pdpa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Every is how often the server looks for people to anonymise: a person
// is anonymised within an hour of the year after their deactivation.
const Every = time.Hour

// AnonymiseOrgs anonymises the lapsed people of each organisation of orgs
// at now, as AnonymiseLapsed does, each in its own transaction, so one
// organisation's failure leaves the others' erasures. It stops before the
// next organisation once ctx ends, and returns how many it erased and every
// failure.
func AnonymiseOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for _, id := range orgs {
		if ctx.Err() != nil {
			break
		}
		n := 0
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			var err error
			n, err = AnonymiseLapsed(ctx, tx, now)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("anonymise organisation %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

// OrgLister returns the organisations to anonymise in at now.
type OrgLister func(ctx context.Context, now time.Time) ([]string, error)

// StartAnonymiser anonymises the lapsed people of the organisations due
// lists at once and then every interval, with clock's time, until ctx ends
// (AC-61). It logs how many it erased, if any, and its failures, a panic
// among them, and carries on. A nil due lists every organisation
// LapsedOrgs finds. It returns a function that waits for it to stop, so
// the caller closes pool only after it has.
func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
	due OrgLister, log *slog.Logger) (wait func()) {
	if due == nil {
		due = func(ctx context.Context, now time.Time) ([]string, error) { return LapsedOrgs(ctx, pool, now) }
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			n, err := anonymiseOnce(ctx, pool, clock(), due)
			if n > 0 {
				log.InfoContext(ctx, "pdpa: anonymised people", "count", n)
			}
			if err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "pdpa: anonymise", "err", err)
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

// anonymiseOnce anonymises in the organisations due lists at now. It
// returns a panic as an error, since nothing above the anonymiser's
// goroutine would recover it and the process would end.
func anonymiseOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = 0, fmt.Errorf("anonymise panicked: %v", r)
		}
	}()
	orgs, err := due(ctx, now)
	if err != nil {
		return 0, err
	}
	return AnonymiseOrgs(ctx, pool, now, orgs)
}
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 -race ./internal/pdpa && go test -count=1 ./cmd/vein-api
```

Expected: `gofmt` prints nothing and every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/anonymise_test.go \
  src/server/cmd/vein-api/main.go \
  src/server/cmd/vein-api/main_acceptance_test.go \
  src/server/cmd/vein-api/main_test.go \
  src/server/internal/pdpa/anonymiser.go \
  src/server/internal/pdpa/pdpa_test.go
git commit -m "<ticket> feat: anonymise deactivated staff after a year"
```

---

### Task 10: Choose the digest and download my data in the browser (AC-47, AC-49, AC-61)

The person's side in the browser (D15).

- **`/account`** (`AccountScreen`): opt in to the daily digest, pick its
  time, or opt out (AC-49); download everything Vein holds about you as a
  JSON file (AC-61). `browser.saveText` saves text in UTF-8.
- **The dashboard** gains links only, in its own style (`AccountLinks`):
  My account, and the audit log for whoever holds `audit.view`.
- **Notices**: a reminder reads as one and leads to its shift (AC-47); a
  digest says how many open shifts it names and leads to Open for me
  (AC-49). The trade notices' QA test lists the reminder among the kinds
  that lead to a shift.

**Files:**
- Create: `src/web/app/(member)/account/page.tsx`, `src/web/src/api/account.ts`, `src/web/src/components/AccountLinks.tsx`, `src/web/src/screens/AccountScreen.tsx`
- Modify: `src/web/src/api/notices.ts`, `src/web/src/browser.ts`, `src/web/src/components/Notices.tsx`, `src/web/src/screens/HomeScreen.tsx`, `src/web/src/i18n/th.json`, `src/web/src/i18n/en.json`
- Test: `src/web/src/screens/AccountScreen.test.tsx`, `src/web/src/components/NoticeDelivery.test.tsx`, `src/web/src/screens/OpenForMe.qa.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/components/NoticeDelivery.test.tsx`:

```tsx
import { screen } from '@testing-library/react';
import type { Notice } from '../api/notices';
import { setLanguage } from '../i18n';
import { HomeScreen } from '../screens/HomeScreen';
import { json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';

const shiftId = '00000000-0000-4000-8000-000000000071';

// reminder is the notice 12 hours before a cutoff (AC-47); digest, a daily
// digest naming three new open shifts (AC-49).
const reminder: Notice = {
  id: '00000000-0000-4000-8000-000000000072',
  kind: 'trade.reminder',
  createdAt: '2026-11-11T08:00:00+07:00',
  read: false,
  shiftId,
};
const digest: Notice = {
  id: '00000000-0000-4000-8000-000000000073',
  kind: 'digest.daily',
  createdAt: '2026-11-11T18:00:00+07:00',
  read: false,
  count: 3,
};

describe('AC-47 AC-49 the notices LINE also carries, in the app', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-47 a reminder before the cutoff leads to its shift', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [reminder] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText('A trade waiting for you reaches its cutoff in 12 hours.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the shift' })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${shiftId}`,
    );
  });

  it('AC-49 a digest says how many shifts it names and leads to Open for me', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [digest] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('3 new open shifts you can request.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See open shifts' })).toHaveAttribute(
      'href',
      '/shifts?tab=open',
    );
  });

  it('AC-49 says it in Thai', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [digest, reminder] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByText('มีเวรว่างใหม่ 3 เวรที่คุณขอรับได้')).toBeInTheDocument();
    expect(
      screen.getByText('อีก 12 ชั่วโมงจะถึงเวลาปิดรับการแลกเวรที่รอคุณดำเนินการ'),
    ).toBeInTheDocument();
  });
});
```

Create `src/web/src/screens/AccountScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import type { PersonalData } from '../api/account';
import { browser } from '../browser';
import { setLanguage } from '../i18n';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { AccountScreen } from './AccountScreen';
import { HomeScreen } from './HomeScreen';

const myData: PersonalData = {
  exportedAt: '2026-11-12T03:00:00Z',
  person: {
    id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
    staffId: 'A0001',
    name: 'สมชาย ใจดี',
    track: 'Nursing',
    rank: 'RN',
    active: true,
    createdAt: '2026-10-01T03:00:00Z',
    hasPassword: true,
  },
  units: [{ name: 'Ward 5', home: true }],
  roles: [],
  shifts: [],
  listings: [],
  requests: [],
  notices: [],
  actions: [],
};

describe('AC-49 the person chooses their daily digest', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-49 opts in at a time of their choosing', async () => {
    let digest = { subscribed: false, sendAt: '18:00' };
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json(digest),
      'PUT /api/v1/digest': async (request) => {
        digest = (await request.json()) as typeof digest;
        return json(digest);
      },
    });
    renderAt(<AccountScreen />, '/account');
    const optIn = await screen.findByLabelText('Send me the daily digest');
    expect(optIn).not.toBeChecked();
    expect(screen.getByLabelText('Send it at')).toHaveValue('18:00');
    await userEvent.click(optIn);
    await userEvent.clear(screen.getByLabelText('Send it at'));
    await userEvent.type(screen.getByLabelText('Send it at'), '07:30');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will get the digest every day at 07:30.',
    );
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/digest',
      body: { subscribed: true, sendAt: '07:30' },
    });
  });

  it('AC-49 opts out', async () => {
    let digest = { subscribed: true, sendAt: '07:30' };
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json(digest),
      'PUT /api/v1/digest': async (request) => {
        const body = (await request.json()) as typeof digest;
        digest = { subscribed: body.subscribed, sendAt: body.subscribed ? body.sendAt : '18:00' };
        return json(digest);
      },
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'You will not get the daily digest.',
    );
  });

  it('AC-49 says why a time is refused', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'PUT /api/v1/digest': () => apiError(422, 'digest_time_invalid'),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByLabelText('Send me the daily digest'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The digest time is HH:MM, from 00:00 to 23:59.',
    );
  });

  it('AC-49 the dashboard leads to the account', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'My account' })).toHaveAttribute(
      'href',
      '/account',
    );
    expect(screen.queryByRole('link', { name: 'Audit log' })).not.toBeInTheDocument();
  });
});

describe('AC-61 the person downloads their data', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-61 saves everything Vein holds about them as JSON', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => json(myData),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByRole('button', { name: 'Download my data' }));
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledTimes(1);
    });
    expect(saveText).toHaveBeenCalledWith(
      'vein-data-A0001-2026-11-12.json',
      expect.any(String),
      'application/json',
    );
    const text = saveText.mock.calls[0]?.[1] ?? '';
    expect(JSON.parse(text) as unknown).toEqual(myData);
  });

  it('AC-61 says so when the data cannot be read', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/digest': () => json({ subscribed: false, sendAt: '18:00' }),
      'GET /api/v1/my-data': () => apiError(500, 'internal'),
    });
    renderAt(<AccountScreen />, '/account');
    await userEvent.click(await screen.findByRole('button', { name: 'Download my data' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });
});
```

Change `src/web/src/screens/OpenForMe.qa.test.tsx`:

```diff
diff --git a/src/web/src/screens/OpenForMe.qa.test.tsx b/src/web/src/screens/OpenForMe.qa.test.tsx
index 5577ee1..ac1184d 100644
--- a/src/web/src/screens/OpenForMe.qa.test.tsx
+++ b/src/web/src/screens/OpenForMe.qa.test.tsx
@@ -446,6 +446,7 @@ describe('Trade notices QA: each kind has its words and leads to its shift', ()
     'trade.cancelled',
     'trade.expired',
     'trade.fyi',
+    'trade.reminder',
     'shift.reassigned',
     'shift.flagged',
   ];
@@ -456,7 +457,10 @@ describe('Trade notices QA: each kind has its words and leads to its shift', ()
     read: false,
     shiftId: id(1),
   }));
-  const english = Object.values(en.notices.kinds).flatMap((group) => Object.values(group));
+  // A digest names no one shift: NoticeDelivery.test.tsx has its words.
+  const english = [en.notices.kinds.trade, en.notices.kinds.shift].flatMap((group) =>
+    Object.values(group),
+  );
 
   it.each<['en' | 'th', string, string]>([
     ['en', 'Open the shift', 'A notice Vein cannot show yet.'],
```

- [ ] **Step 2: Run them to see them fail**

From `src/web`:

```sh
pnpm vitest run src/screens/AccountScreen.test.tsx src/components/NoticeDelivery.test.tsx src/screens/OpenForMe.qa.test.tsx
```

Expected: FAIL, since the screens and hooks do not exist yet. The replay printed:

```text
     × in en 58ms
     × in th 53ms
     × AC-47 a reminder before the cutoff leads to its shift 1047ms
     × AC-49 a digest says how many shifts it names and leads to Open for me 1012ms
     × AC-49 says it in Thai 1013ms
 FAIL  src/screens/AccountScreen.test.tsx [ src/screens/AccountScreen.test.tsx ]
⎯⎯⎯⎯⎯⎯⎯ Failed Tests 5 ⎯⎯⎯⎯⎯⎯⎯
 FAIL  src/components/NoticeDelivery.test.tsx > AC-47 AC-49 the notices LINE also carries, in the app > AC-47 a reminder before the cutoff leads to its shift
 FAIL  src/components/NoticeDelivery.test.tsx > AC-47 AC-49 the notices LINE also carries, in the app > AC-49 a digest says how many shifts it names and leads to Open for me
 FAIL  src/components/NoticeDelivery.test.tsx > AC-47 AC-49 the notices LINE also carries, in the app > AC-49 says it in Thai
 FAIL  src/screens/OpenForMe.qa.test.tsx > Trade notices QA: each kind has its words and leads to its shift > in en
 FAIL  src/screens/OpenForMe.qa.test.tsx > Trade notices QA: each kind has its words and leads to its shift > in th
```

- [ ] **Step 3: Write the code**

Create `src/web/app/(member)/account/page.tsx`:

```tsx
import { AccountScreen } from '../../../src/screens/AccountScreen';

export default function AccountPage() {
  return <AccountScreen />;
}
```

Create `src/web/src/api/account.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { useChange } from './admin';
import { api, unwrap } from './client';
import type { components } from './schema';

export type Digest = components['schemas']['Digest'];
export type PersonalData = components['schemas']['PersonalData'];

// accountKeys are the query keys of the person's own settings (Plan 9).
// Signing out forgets them with all other member data.
export const accountKeys = {
  digest: ['digest'] as const,
};

// useDigest is whether the person gets the daily digest, and when (AC-49).
export function useDigest() {
  return useQuery({
    queryKey: accountKeys.digest,
    queryFn: async () => unwrap(await api.GET('/digest')),
  });
}

// useSetDigest opts the person in to the daily digest at a time, changes
// the time, or opts them out (AC-49).
export function useSetDigest() {
  return useChange(accountKeys.digest, async (body: Digest) =>
    unwrap(await api.PUT('/digest', { body })),
  );
}

// fetchMyData reads everything Vein holds about the person (AC-61), once,
// for them to save; it is never cached.
export async function fetchMyData(): Promise<PersonalData> {
  return unwrap(await api.GET('/my-data'));
}

// fetchPersonData reads everything Vein holds about person id (AC-61), for
// someone who manages people to hand them; it is never cached.
export async function fetchPersonData(id: string): Promise<PersonalData> {
  return unwrap(await api.GET('/people/{id}/data', { params: { path: { id } } }));
}

// dataFileName is the name a person's data is saved as: their staff ID and
// the day it was exported, such as vein-data-N0001-2026-11-12.json.
export function dataFileName(data: PersonalData): string {
  const id = data.person.staffId.replace(/[^\p{L}\p{N}_-]/gu, '-');
  return `vein-data-${id}-${data.exportedAt.slice(0, 10)}.json`;
}
```

Change `src/web/src/api/notices.ts`:

```diff
diff --git a/src/web/src/api/notices.ts b/src/web/src/api/notices.ts
index 46f429b..58fafd0 100644
--- a/src/web/src/api/notices.ts
+++ b/src/web/src/api/notices.ts
@@ -32,7 +32,12 @@ export function useReadNotices() {
   });
 }
 
-// noticeLink is the page a notice leads to: for a roster notice, the
+// openPath is today's Open for me (AC-25), where a daily digest leads
+// (AC-49).
+export const openPath = '/shifts?tab=open';
+
+// noticeLink is the page a notice leads to: for a daily digest, Open for
+// me; for a roster notice, the
 // roster's unit and month; for a trade waiting for approval, the approvals
 // queue when the reader approves trades (AC-33); for any other trade
 // notice, its shift, unless the shift is gone. Every link is a path of the
@@ -41,6 +46,9 @@ export function noticeLink(n: Notice, approver = false): string | null {
   if (n.kind === 'trade.picked' && approver) {
     return approvalsPath;
   }
+  if (n.kind === 'digest.daily') {
+    return openPath;
+  }
   if (n.shiftId) {
     return veinLink(n.shiftId);
   }
```

Change `src/web/src/browser.ts`:

```diff
diff --git a/src/web/src/browser.ts b/src/web/src/browser.ts
index f590938..a3da144 100644
--- a/src/web/src/browser.ts
+++ b/src/web/src/browser.ts
@@ -16,7 +16,20 @@ export const browser = {
   // is dropped revokeAfterMs later, whether the click worked or threw, so
   // no copy of the file is kept.
   save(name: string, base64: string, type: string): void {
-    const bytes = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
+    browser.saveBytes(
+      name,
+      Uint8Array.from(atob(base64), (c) => c.charCodeAt(0)),
+      type,
+    );
+  },
+  // saveText offers text, in UTF-8, for download as name, of media type
+  // type, as save does.
+  saveText(name: string, text: string, type: string): void {
+    browser.saveBytes(name, new TextEncoder().encode(text), type);
+  },
+  // saveBytes offers bytes for download as name, of media type type, as
+  // save does.
+  saveBytes(name: string, bytes: Uint8Array<ArrayBuffer>, type: string): void {
     const url = URL.createObjectURL(new Blob([bytes], { type }));
     try {
       const a = document.createElement('a');
```

Create `src/web/src/components/AccountLinks.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';
import { useSession } from '../api/queries';
import { holds } from '../api/trades';

// AccountLinks leads the person to their own settings, the daily digest
// and their data (AC-49, AC-61), and a person who holds audit.view
// anywhere to the audit log (AC-50). It adds links only, in the
// dashboard's own style.
export function AccountLinks() {
  const { t } = useTranslation();
  const session = useSession();
  return (
    <>
      <Link href="/account" className="self-start underline">
        {t('home.account')}
      </Link>
      {holds(session.data, 'audit.view') && (
        <Link href="/audit" className="self-start underline">
          {t('home.audit')}
        </Link>
      )}
    </>
  );
}
```

Change `src/web/src/components/Notices.tsx`:

```diff
diff --git a/src/web/src/components/Notices.tsx b/src/web/src/components/Notices.tsx
index ddb59ef..c057c84 100644
--- a/src/web/src/components/Notices.tsx
+++ b/src/web/src/components/Notices.tsx
@@ -3,7 +3,7 @@
 import Link from 'next/link';
 import { useId } from 'react';
 import { useTranslation } from 'react-i18next';
-import { approvalsPath, noticeLink, useNotices, useReadNotices } from '../api/notices';
+import { approvalsPath, noticeLink, openPath, useNotices, useReadNotices } from '../api/notices';
 import { useOrg, useSession } from '../api/queries';
 import { holds } from '../api/trades';
 import { formatInstant, formatMonth, isMonth, isTimeZone } from '../i18n/format';
@@ -16,7 +16,9 @@ import { LineBanner } from './LineBanner';
 // words (AC-27 to AC-40, AC-54), or for an approver, the approvals queue
 // where a trade waits for them (AC-33). Each link is described by its
 // notice's words, so a screen reader can tell them apart. A person without LINE linked is prompted to link it
-// (AC-10); LINE delivery is Plan 9's.
+// (AC-10); LINE carries the same notices (AC-47). A reminder before a cutoff
+// leads to its shift; a daily digest says how many new open shifts it names
+// and leads to Open for me (AC-49).
 //
 // The API lists at most 50 notices, unread first, and counts every unread
 // one. "Mark all as read" marks the unread ones shown; the list then
@@ -61,7 +63,10 @@ export function Notices() {
                       })
                     : n.kind !== 'roster.published'
                       ? // A kind newer than this app reads as one it cannot show yet.
-                        t(`notices.kinds.${n.kind}`, { defaultValue: t('notices.other') })
+                        t(`notices.kinds.${n.kind}`, {
+                          defaultValue: t('notices.other'),
+                          count: n.count ?? 0,
+                        })
                       : t('notices.other')}
                 </span>
                 {isTimeZone(zone) && (
@@ -77,9 +82,11 @@ export function Notices() {
                   >
                     {href === approvalsPath
                       ? t('notices.openApprovals')
-                      : n.shiftId
-                        ? t('notices.openShift')
-                        : t('notices.open')}
+                      : href === openPath
+                        ? t('notices.openOpen')
+                        : n.shiftId
+                          ? t('notices.openShift')
+                          : t('notices.open')}
                   </Link>
                 )}
               </li>
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index cbf2b3a..00d8049 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -40,7 +40,27 @@
     "approvalsHeading": "Approvals",
     "approvalsUnknown": "The number of trades waiting could not be loaded.",
     "approvals_one": "Approvals (1 waiting)",
-    "approvals_other": "Approvals ({{count}} waiting)"
+    "approvals_other": "Approvals ({{count}} waiting)",
+    "account": "My account",
+    "audit": "Audit log"
+  },
+  "account": {
+    "home": "Back to home",
+    "title": "My account",
+    "digest": {
+      "title": "Daily digest",
+      "why": "Get one message a day, in LINE and in the app, listing new open shifts you can request.",
+      "optIn": "Send me the daily digest",
+      "time": "Send it at",
+      "save": "Save",
+      "on": "You will get the digest every day at {{time}}.",
+      "off": "You will not get the daily digest."
+    },
+    "data": {
+      "title": "My data",
+      "why": "Download everything Vein holds about you as a JSON file. To have your data erased, ask your hospital’s administrator.",
+      "download": "Download my data"
+    }
   },
   "notFound": {
     "title": "Page not found",
@@ -586,13 +606,19 @@
         "declined": "Your request was declined.",
         "cancelled": "A listing was cancelled.",
         "expired": "A listing expired at its cutoff.",
-        "fyi": "A trade involving your unit’s staff was decided."
+        "fyi": "A trade involving your unit’s staff was decided.",
+        "reminder": "A trade waiting for you reaches its cutoff in 12 hours."
       },
       "shift": {
         "reassigned": "A shift was reassigned.",
         "flagged": "A shift needs a new holder: its holder is inactive."
+      },
+      "digest": {
+        "daily_one": "1 new open shift you can request.",
+        "daily_other": "{{count}} new open shifts you can request."
       }
-    }
+    },
+    "openOpen": "See open shifts"
   },
   "vein": {
     "home": "Back to home",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 556ff58..0873fb8 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -38,7 +38,27 @@
     "openAll": "เวรเปิดทั้งหมด",
     "approvalsHeading": "รายการรออนุมัติ",
     "approvalsUnknown": "โหลดจำนวนรายการที่รออนุมัติไม่ได้",
-    "approvals_other": "รายการรออนุมัติ ({{count}} รายการ)"
+    "approvals_other": "รายการรออนุมัติ ({{count}} รายการ)",
+    "account": "บัญชีของฉัน",
+    "audit": "บันทึกการตรวจสอบ"
+  },
+  "account": {
+    "home": "กลับหน้าหลัก",
+    "title": "บัญชีของฉัน",
+    "digest": {
+      "title": "สรุปประจำวัน",
+      "why": "รับข้อความวันละครั้ง ทาง LINE และในแอป ที่บอกเวรว่างใหม่ที่คุณขอรับได้",
+      "optIn": "รับสรุปประจำวัน",
+      "time": "เวลาส่ง",
+      "save": "บันทึก",
+      "on": "คุณจะได้รับสรุปทุกวันเวลา {{time}} น.",
+      "off": "คุณจะไม่ได้รับสรุปประจำวัน"
+    },
+    "data": {
+      "title": "ข้อมูลของฉัน",
+      "why": "ดาวน์โหลดข้อมูลทั้งหมดที่ Vein เก็บเกี่ยวกับคุณเป็นไฟล์ JSON หากต้องการให้ลบข้อมูล โปรดติดต่อผู้ดูแลระบบของโรงพยาบาล",
+      "download": "ดาวน์โหลดข้อมูลของฉัน"
+    }
   },
   "notFound": {
     "title": "ไม่พบหน้านี้",
@@ -579,13 +599,18 @@
         "declined": "คำขอของคุณถูกปฏิเสธ",
         "cancelled": "รายการแลกเวรถูกยกเลิก",
         "expired": "รายการแลกเวรหมดอายุเมื่อถึงเวลาปิด",
-        "fyi": "มีการตัดสินการแลกเวรของบุคลากรในหน่วยของคุณ"
+        "fyi": "มีการตัดสินการแลกเวรของบุคลากรในหน่วยของคุณ",
+        "reminder": "อีก 12 ชั่วโมงจะถึงเวลาปิดรับการแลกเวรที่รอคุณดำเนินการ"
       },
       "shift": {
         "reassigned": "เวรถูกมอบหมายใหม่",
         "flagged": "เวรต้องการผู้รับใหม่: ผู้ถือเวรไม่ได้ใช้งานแล้ว"
+      },
+      "digest": {
+        "daily_other": "มีเวรว่างใหม่ {{count}} เวรที่คุณขอรับได้"
       }
-    }
+    },
+    "openOpen": "ดูเวรว่าง"
   },
   "vein": {
     "home": "กลับหน้าแรก",
```

Create `src/web/src/screens/AccountScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName, fetchMyData, useDigest, useSetDigest } from '../api/account';
import { browser } from '../browser';
import { ErrorMessage } from '../components/ErrorMessage';

// defaultDigestAt is when a digest is sent unless the person picks another
// time (AC-49); the API answers it too, for someone not opted in.
const defaultDigestAt = '18:00';

// AccountScreen is the person's own settings: whether they get the daily
// digest of new open shifts they can request, and at what time, local to
// the organisation (AC-49); and a download of everything Vein holds about
// them, as a JSON file (AC-61). Its form and buttons use the app's plain
// classes, so they can take the shared Button and Card once those land.
export function AccountScreen() {
  const { t } = useTranslation();
  const digest = useDigest();
  const setDigest = useSetDigest();
  const [edit, setEdit] = useState<{ subscribed: boolean; sendAt: string } | null>(null);
  const [download, setDownload] = useState<{ pending: boolean; error: unknown }>({
    pending: false,
    error: null,
  });
  const ids = { optIn: useId(), time: useId(), digest: useId(), data: useId() };
  const shown = edit ?? {
    subscribed: digest.data?.subscribed ?? false,
    sendAt: digest.data?.sendAt ?? defaultDigestAt,
  };
  const saveDigest = (next: { subscribed: boolean; sendAt: string }) => {
    setEdit(next);
    setDigest.mutate(next, {
      onSuccess: () => {
        setEdit(null);
      },
    });
  };
  return (
    <section className="flex flex-col gap-6">
      <Link href="/" className="self-start underline">
        {t('account.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('account.title')}</h1>
      <section aria-labelledby={ids.digest} className="flex flex-col gap-2">
        <h2 id={ids.digest} className="font-semibold">
          {t('account.digest.title')}
        </h2>
        <p>{t('account.digest.why')}</p>
        <ErrorMessage error={digest.error} />
        {digest.isPending && <p>{t('app.loading')}</p>}
        {digest.data && (
          <form
            className="flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              saveDigest(shown);
            }}
          >
            <div className="flex items-center gap-2">
              <input
                id={ids.optIn}
                type="checkbox"
                checked={shown.subscribed}
                onChange={(e) => {
                  setEdit({ ...shown, subscribed: e.target.checked });
                }}
              />
              <label htmlFor={ids.optIn}>{t('account.digest.optIn')}</label>
            </div>
            <label htmlFor={ids.time}>{t('account.digest.time')}</label>
            <input
              id={ids.time}
              type="time"
              required
              value={shown.sendAt}
              className="self-start rounded border border-slate-400 px-2 py-1"
              onChange={(e) => {
                setEdit({ ...shown, sendAt: e.target.value });
              }}
            />
            <ErrorMessage error={setDigest.error} />
            {setDigest.isSuccess && !edit && (
              <p role="status" className="text-green-800">
                {digest.data.subscribed
                  ? t('account.digest.on', { time: digest.data.sendAt })
                  : t('account.digest.off')}
              </p>
            )}
            <button
              type="submit"
              disabled={setDigest.isPending}
              className="self-start rounded bg-slate-800 px-4 py-2 text-white"
            >
              {t('account.digest.save')}
            </button>
          </form>
        )}
      </section>
      <section aria-labelledby={ids.data} className="flex flex-col gap-2">
        <h2 id={ids.data} className="font-semibold">
          {t('account.data.title')}
        </h2>
        <p>{t('account.data.why')}</p>
        <ErrorMessage error={download.error} />
        <button
          type="button"
          disabled={download.pending}
          className="self-start rounded border border-slate-400 px-4 py-2"
          onClick={() => {
            setDownload({ pending: true, error: null });
            fetchMyData().then(
              (data) => {
                browser.saveText(
                  dataFileName(data),
                  JSON.stringify(data, null, 2),
                  'application/json',
                );
                setDownload({ pending: false, error: null });
              },
              (error: unknown) => {
                setDownload({ pending: false, error });
              },
            );
          }}
        >
          {t('account.data.download')}
        </button>
      </section>
    </section>
  );
}
```

Change `src/web/src/screens/HomeScreen.tsx`:

```diff
diff --git a/src/web/src/screens/HomeScreen.tsx b/src/web/src/screens/HomeScreen.tsx
index 04022f2..4059b51 100644
--- a/src/web/src/screens/HomeScreen.tsx
+++ b/src/web/src/screens/HomeScreen.tsx
@@ -4,6 +4,7 @@ import Link from 'next/link';
 import { useRouter } from 'next/navigation';
 import { useTranslation } from 'react-i18next';
 import { useOrg, useSession, useSignOut } from '../api/queries';
+import { AccountLinks } from '../components/AccountLinks';
 import { ApprovalsLink } from '../components/ApprovalsLink';
 import { ErrorMessage } from '../components/ErrorMessage';
 import { MyTrades } from '../components/MyTrades';
@@ -15,7 +16,8 @@ import { OpenSoon } from '../components/OpenSoon';
 // hospital, lists their shifts of the next seven days, what needs their
 // action, their trades and the soonest open shifts they can request, leads
 // an approver to the approvals queue with how many wait, leads them to their
-// calendar and roster, shows their notices (AC-14), and leads a person who
+// calendar and roster, to their account (AC-49, AC-61) and, for whoever
+// may read it, the audit log (AC-50), shows their notices (AC-14), and leads a person who
 // may manage the organisation to its setup (AC-07). SessionGate
 // lets only a person who has set a password reach it. It shows loading only
 // while the hospital is on its way; if the hospital cannot be loaded, Frame
@@ -40,6 +42,7 @@ export function HomeScreen() {
       <Link href="/roster" className="self-start underline">
         {t('home.roster')}
       </Link>
+      <AccountLinks />
       {session.data && <Notices />}
       {session.data?.grants.some((g) => g.permissions.includes('org.manage')) && (
         <Link href="/admin" className="self-start underline">
```

- [ ] **Step 4: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
pnpm build
```

Expected: every command exits 0; `pnpm build` lists `/account`.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add "src/web/app/(member)/account/page.tsx" \
  src/web/src/api/account.ts \
  src/web/src/api/notices.ts \
  src/web/src/browser.ts \
  src/web/src/components/AccountLinks.tsx \
  src/web/src/components/NoticeDelivery.test.tsx \
  src/web/src/components/Notices.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/AccountScreen.test.tsx \
  src/web/src/screens/AccountScreen.tsx \
  src/web/src/screens/HomeScreen.tsx \
  src/web/src/screens/OpenForMe.qa.test.tsx
git commit -m "<ticket> feat: choose the digest and download my data in the browser"
```

---

### Task 11: Read the audit log in the browser (AC-50)

**`/audit`** (`AuditScreen`, D9, D15): the events the reader may read,
newest first, each with when, where, who (a person by their name as it
was, Vein, or the operator), the action, its target and each field from
its value before to after, an override's reason among them. The reader
narrows to a unit, a range of days and an action, kept in the URL, and
pages back with Older events. Someone without `audit.view` is told so, and
the API is not asked.

**Files:**
- Create: `src/web/app/(member)/audit/page.tsx`, `src/web/src/api/audit.ts`, `src/web/src/screens/AuditScreen.tsx`
- Modify: `src/web/src/i18n/th.json`, `src/web/src/i18n/en.json`
- Test: `src/web/src/screens/AuditScreen.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/screens/AuditScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AuditEvent } from '../api/audit';
import { setLanguage } from '../i18n';
import { units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { AuditScreen } from './AuditScreen';
import { HomeScreen } from './HomeScreen';

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

// approved is an approval with an override and its reason; expired, a
// listing Vein expired at its cutoff.
const approved: AuditEvent = {
  id: id(91),
  at: '2026-11-10T09:30:00+07:00',
  actor: { kind: 'person', name: 'Pim' },
  action: 'listing.approved',
  target: { type: 'shift', id: id(1), label: 'Ward 5 2026-11-12' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: { holder: 'Ann' },
  after: { holder: 'Cat', override: 'true', reason: 'short-staffed' },
};
const expired: AuditEvent = {
  id: id(92),
  at: '2026-11-10T08:00:00+07:00',
  actor: { kind: 'system', name: 'Vein' },
  action: 'listing.expired',
  target: { type: 'shift', id: id(2), label: 'Ward 5 2026-11-11' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: {},
  after: {},
};

const reader = session({ grants: [{ unitId: ward.id, permissions: ['audit.view'] }] });

describe('AC-50 the audit log in the browser', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-50 shows who did what, when, and what changed, an override’s reason among it', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [approved, expired], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('Pim')).toBeInTheDocument();
    expect(screen.getByText('listing.approved')).toBeInTheDocument();
    expect(screen.getByText('Nov 10, 2026, 09:30 · Ward 5')).toBeInTheDocument();
    expect(screen.getByText('Ann → Cat')).toBeInTheDocument();
    expect(screen.getByText('short-staffed')).toBeInTheDocument();
    expect(screen.getByText('Vein')).toBeInTheDocument();
  });

  it('AC-50 narrows to a unit, days and an action, in the URL', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    await userEvent.selectOptions(await screen.findByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('From'), '2026-11-01');
    await userEvent.type(screen.getByLabelText('To'), '2026-11-10');
    await userEvent.type(screen.getByLabelText('Action (such as listing)'), 'listing');
    await userEvent.click(screen.getByRole('button', { name: 'Show' }));
    await waitFor(() => {
      expect(location()).toBe(
        `/audit?unit=${ward.id}&from=2026-11-01&to=2026-11-10&action=listing`,
      );
    });
    expect(await screen.findByText('No events in this range.')).toBeInTheDocument();
    expect(seen.filter((r) => r.path === '/api/v1/audit-events').length).toBeGreaterThan(1);
  });

  it('AC-50 reads older events a page at a time', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) =>
        new URL(request.url).searchParams.get('before') === expired.id
          ? json({ events: [], more: false })
          : json({ events: [approved, expired], more: true }),
    });
    renderAt(<AuditScreen />, '/audit');
    await userEvent.click(await screen.findByRole('button', { name: 'Older events' }));
    await waitFor(() => {
      expect(location()).toBe(`/audit?before=${expired.id}`);
    });
    expect(await screen.findByRole('button', { name: 'Newest events' })).toBeInTheDocument();
  });

  it('AC-50 says why a range is refused', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => apiError(422, 'range_invalid', { maxDays: 42 }),
    });
    renderAt(<AuditScreen />, '/audit?from=2026-01-01&to=2026-03-31');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });

  it('AC-50 tells someone without audit.view, and asks the API nothing', async () => {
    const seen = serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('You may not read the audit log.')).toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/audit-events')).toBe(false);
  });

  it('AC-50 the dashboard leads a reader to the audit log', async () => {
    serve({ 'GET /api/v1/session': () => json(reader) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'Audit log' })).toHaveAttribute(
      'href',
      '/audit',
    );
  });
});
```

- [ ] **Step 2: Run them to see them fail**

From `src/web`:

```sh
pnpm vitest run src/screens/AuditScreen.test.tsx
```

Expected: FAIL, since the screens and hooks do not exist yet. The replay printed:

```text
 FAIL  src/screens/AuditScreen.test.tsx [ src/screens/AuditScreen.test.tsx ]
 Test Files  1 failed (1)
      Tests  no tests
```

- [ ] **Step 3: Write the code**

Create `src/web/app/(member)/audit/page.tsx`:

```tsx
import { Suspense } from 'react';
import { Loading } from '../../../src/components/Loading';
import { AuditScreen } from '../../../src/screens/AuditScreen';

// The audit log keeps its filter in the query string, which a static
// export knows only in the browser, so it renders inside a Suspense
// boundary, which says it is loading until then.
export default function AuditPage() {
  return (
    <Suspense fallback={<Loading />}>
      <AuditScreen />
    </Suspense>
  );
}
```

Create `src/web/src/api/audit.ts`:

```ts
import { useQuery } from '@tanstack/react-query';
import { api, unwrap } from './client';
import type { components } from './schema';

export type AuditEvents = components['schemas']['AuditEvents'];
export type AuditEvent = components['schemas']['AuditEvent'];

// AuditQuery is what the audit viewer asks for (AC-50): a unit and the
// units below it, a range of days, an action or the family it begins, and
// the page before an event; '' leaves each out.
export type AuditQuery = { unit: string; from: string; to: string; action: string; before: string };

// auditKeys are the query keys of the audit log. Signing out forgets them
// with all other member data.
export const auditKeys = {
  all: ['audit-events'] as const,
  page: (q: AuditQuery) => ['audit-events', q] as const,
};

// useAuditEvents is one page of the audit log the person may read, newest
// first (AC-50). It names people, so the cache drops it as soon as no
// screen shows it.
export function useAuditEvents(q: AuditQuery, enabled = true) {
  return useQuery({
    queryKey: auditKeys.page(q),
    queryFn: async () => {
      const query = Object.fromEntries(Object.entries(q).filter(([, v]) => v !== ''));
      return unwrap(await api.GET('/audit-events', { params: { query } }));
    },
    enabled,
    gcTime: 0,
  });
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 00d8049..0f1c84a 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -62,6 +62,22 @@
       "download": "Download my data"
     }
   },
+  "audit": {
+    "home": "Back to home",
+    "title": "Audit log",
+    "notReader": "You may not read the audit log.",
+    "unit": "Unit",
+    "allUnits": "Every unit you may read",
+    "from": "From",
+    "to": "To",
+    "action": "Action (such as listing)",
+    "show": "Show",
+    "none": "No events in this range.",
+    "older": "Older events",
+    "newest": "Newest events",
+    "vein": "Vein",
+    "operator": "Server operator"
+  },
   "notFound": {
     "title": "Page not found",
     "home": "Back to the home page"
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 0873fb8..700a868 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -60,6 +60,22 @@
       "download": "ดาวน์โหลดข้อมูลของฉัน"
     }
   },
+  "audit": {
+    "home": "กลับหน้าหลัก",
+    "title": "บันทึกการตรวจสอบ",
+    "notReader": "คุณไม่มีสิทธิ์อ่านบันทึกการตรวจสอบ",
+    "unit": "หน่วยงาน",
+    "allUnits": "ทุกหน่วยที่คุณอ่านได้",
+    "from": "ตั้งแต่วันที่",
+    "to": "ถึงวันที่",
+    "action": "การกระทำ (เช่น listing)",
+    "show": "แสดง",
+    "none": "ไม่มีเหตุการณ์ในช่วงนี้",
+    "older": "เหตุการณ์ก่อนหน้า",
+    "newest": "เหตุการณ์ล่าสุด",
+    "vein": "Vein",
+    "operator": "ผู้ดูแลเซิร์ฟเวอร์"
+  },
   "notFound": {
     "title": "ไม่พบหน้านี้",
     "home": "กลับหน้าแรก"
```

Create `src/web/src/screens/AuditScreen.tsx`:

```tsx
'use client';

import Link from 'next/link';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useUnits } from '../api/admin';
import { useAuditEvents, type AuditEvent } from '../api/audit';
import { useOrg, useSession } from '../api/queries';
import { holds } from '../api/trades';
import { ErrorMessage } from '../components/ErrorMessage';
import { UnitSelect } from '../components/UnitSelect';
import { formatInstant, isDate, isTimeZone } from '../i18n/format';
import { useQueryParams } from './useQueryParams';

// AuditScreen is the audit log (AC-50): who did what, to what, from which
// values to which, and when, newest first, a page at a time. An Org Admin
// reads every event; an approver, those of the units where they hold
// audit.view, and the units below. The person narrows it to a unit, a
// range of days (the last 7 by default, at most 42) and an action or its
// family, such as listing; the choice lives in the URL. It reads the query
// string, so its page wraps it in <Suspense>. Its form and list use the
// app's plain classes, so they can take the shared Card once that lands.
export function AuditScreen() {
  const { t } = useTranslation();
  const session = useSession();
  const reader = holds(session.data, 'audit.view');
  return (
    <section className="flex flex-col gap-4">
      <Link href="/" className="self-start underline">
        {t('audit.home')}
      </Link>
      <h1 className="text-xl font-semibold">{t('audit.title')}</h1>
      <ErrorMessage error={session.error} />
      {session.isPending && <p role="status">{t('app.loading')}</p>}
      {session.data && (reader ? <Log /> : <p>{t('audit.notReader')}</p>)}
    </section>
  );
}

// Log is the filter and the events, which only a reader asks for.
function Log() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useQueryParams(['unit', 'from', 'to', 'action', 'before']);
  const [draft, setDraft] = useState({ from: params.from, to: params.to, action: params.action });
  const org = useOrg();
  const units = useUnits();
  const events = useAuditEvents(params);
  const zone = org.data?.timeZone ?? '';
  const ids = { from: useId(), to: useId(), action: useId() };
  const list = events.data?.events ?? [];
  return (
    <>
      <form
        className="flex flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setParams({
            from: isDate(draft.from) ? draft.from : '',
            to: isDate(draft.to) ? draft.to : '',
            action: draft.action.trim(),
            before: '',
          });
        }}
      >
        {units.data && (
          <UnitSelect
            label={t('audit.unit')}
            none={t('audit.allUnits')}
            units={units.data}
            value={params.unit}
            onChange={(unit) => {
              setParams({ unit, before: '' });
            }}
          />
        )}
        <label htmlFor={ids.from}>{t('audit.from')}</label>
        <input
          id={ids.from}
          type="date"
          value={draft.from}
          className="self-start rounded border border-slate-400 px-2 py-1"
          onChange={(e) => {
            setDraft({ ...draft, from: e.target.value });
          }}
        />
        <label htmlFor={ids.to}>{t('audit.to')}</label>
        <input
          id={ids.to}
          type="date"
          value={draft.to}
          className="self-start rounded border border-slate-400 px-2 py-1"
          onChange={(e) => {
            setDraft({ ...draft, to: e.target.value });
          }}
        />
        <label htmlFor={ids.action}>{t('audit.action')}</label>
        <input
          id={ids.action}
          value={draft.action}
          placeholder="listing"
          className="self-start rounded border border-slate-400 px-2 py-1"
          onChange={(e) => {
            setDraft({ ...draft, action: e.target.value });
          }}
        />
        <button type="submit" className="self-start rounded bg-slate-800 px-4 py-2 text-white">
          {t('audit.show')}
        </button>
      </form>
      <ErrorMessage error={events.error ?? org.error} />
      {events.isPending && <p role="status">{t('app.loading')}</p>}
      {events.data && list.length === 0 && <p>{t('audit.none')}</p>}
      {list.length > 0 && (
        <ol className="flex flex-col divide-y">
          {list.map((e) => (
            <li key={e.id} className="flex flex-col gap-1 py-2">
              <span className="text-sm text-slate-600">
                {isTimeZone(zone) ? formatInstant(e.at, zone, i18n.language) : e.at}
                {e.unitName ? ` · ${e.unitName}` : ''}
              </span>
              <span>
                <span className="font-medium">{actorName(e, t)}</span>{' '}
                <code className="text-sm">{e.action}</code> {e.target.label}
              </span>
              <Changes event={e} />
            </li>
          ))}
        </ol>
      )}
      <div className="flex gap-4">
        {params.before && (
          <button
            type="button"
            className="underline"
            onClick={() => {
              setParams({ before: '' });
            }}
          >
            {t('audit.newest')}
          </button>
        )}
        {events.data?.more && list.length > 0 && (
          <button
            type="button"
            className="underline"
            onClick={() => {
              setParams({ before: list[list.length - 1]?.id ?? '' });
            }}
          >
            {t('audit.older')}
          </button>
        )}
      </div>
    </>
  );
}

// actorName is who acted: a person by their name as it was, or Vein itself,
// or the server's operator.
function actorName(e: AuditEvent, t: (key: string) => string): string {
  switch (e.actor.kind) {
    case 'system':
      return t('audit.vein');
    case 'operator':
      return t('audit.operator');
    default:
      return e.actor.name;
  }
}

// Changes lists the fields an event changed, each from its value before to
// its value after, an override's reason among them (AC-37, AC-50).
function Changes({ event }: { event: AuditEvent }) {
  const before = event.before;
  const after = event.after;
  const fields = [...new Set([...Object.keys(before), ...Object.keys(after)])].sort();
  if (fields.length === 0) {
    return null;
  }
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 text-sm">
      {fields.map((f) => (
        <div key={f} className="contents">
          <dt className="text-slate-600">{f}</dt>
          <dd className="break-words">
            {f in before && f in after
              ? `${before[f] ?? ''} → ${after[f] ?? ''}`
              : f in after
                ? after[f]
                : `${before[f] ?? ''} →`}
          </dd>
        </div>
      ))}
    </dl>
  );
}
```

- [ ] **Step 4: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
pnpm build
```

Expected: every command exits 0; `pnpm build` lists `/audit`.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add "src/web/app/(member)/audit/page.tsx" \
  src/web/src/api/audit.ts \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/AuditScreen.test.tsx \
  src/web/src/screens/AuditScreen.tsx
git commit -m "<ticket> feat: read the audit log in the browser"
```

---

### Task 12: Export the roster and a person's data, and erase, in the browser (AC-51, AC-61)

The managers' side in the browser (D10 to D12, D15).

- **The roster screen** offers a published month's export to its Roster
  Managers, in the reader's language (`RosterExport`); a Draft offers
  none.
- **The people screen's panel** (`PersonData`) downloads a person's data
  to hand them, and, once they are inactive, erases it after the admin
  ticks that erasing cannot be undone. The list shows an erased person as
  `(erased)`, with no Reactivate.

**Files:**
- Create: `src/web/src/components/RosterExport.tsx`, `src/web/src/components/PersonData.tsx`
- Modify: `src/web/src/api/roster.ts`, `src/web/src/api/admin.ts`, `src/web/src/screens/RosterScreen.tsx`, `src/web/src/screens/PeopleScreen.tsx`, `src/web/src/i18n/th.json`, `src/web/src/i18n/en.json`
- Test: `src/web/src/components/RosterExport.test.tsx`, `src/web/src/screens/PersonData.test.tsx`

- [ ] **Step 1: Write the failing tests**

Create `src/web/src/components/RosterExport.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { browser } from '../browser';
import { setLanguage } from '../i18n';
import { RosterScreen } from '../screens/RosterScreen';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night, roster, rosterPath } from '../test/roster';
import { serve, session } from '../test/session';

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});

function open(status: 'published' | 'draft', replies: Parameters<typeof serve>[0] = {}) {
  return serve({
    'GET /api/v1/session': () => json(manager),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(roster({ canManage: true, status })),
    ...replies,
  });
}

describe('AC-51 a Roster Manager exports a published month', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('AC-51 downloads the month as Excel, in the reader’s language', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    const seen = open('published', {
      [`GET ${rosterPath()}/export`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the roster as Excel' }),
    );
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith(
        'Ward 5 2026-11.xlsx',
        'UEsDBA==',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      );
    });
    expect(seen.some((r) => r.path === `${rosterPath()}/export`)).toBe(true);
  });

  it('AC-51 offers no export of a Draft', async () => {
    open('draft');
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText(/Draft/)).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Download the roster as Excel' }),
    ).not.toBeInTheDocument();
  });

  it('AC-51 says why the export cannot be had', async () => {
    open('published', {
      [`GET ${rosterPath()}/export`]: () => apiError(409, 'roster_not_published'),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the roster as Excel' }),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "The unit's roster for that month is not published yet.",
    );
  });
});
```

Create `src/web/src/screens/PersonData.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import type { PersonalData } from '../api/account';
import type { PersonDetail } from '../api/admin';
import { browser } from '../browser';
import { setLanguage } from '../i18n';
import { nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { PeopleScreen } from './PeopleScreen';

const ann: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N0001',
  name: 'Ann',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: false,
  erased: false,
};

const annData: PersonalData = {
  exportedAt: '2026-11-12T03:00:00Z',
  person: {
    id: ann.id,
    staffId: 'N0001',
    name: 'Ann',
    track: 'Nursing',
    rank: 'RN',
    active: false,
    createdAt: '2026-10-01T03:00:00Z',
    deactivatedAt: '2026-11-01T03:00:00Z',
    hasPassword: true,
  },
  units: [{ name: 'Ward 5', home: true }],
  roles: [],
  shifts: [],
  listings: [],
  requests: [],
  notices: [],
  actions: [],
};

// people serves the people list, as current() is at each read.
function people(current: () => PersonDetail, extra: Parameters<typeof serve>[0] = {}) {
  return serve({
    'GET /api/v1/people': () => json([current()]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

describe('AC-61 a person’s data, for whoever manages people', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('AC-61 downloads a person’s data to hand them', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    people(() => ann, { [`GET /api/v1/people/${ann.id}/data`]: () => json(annData) });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    await userEvent.click(screen.getByRole('button', { name: 'Download this person’s data' }));
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledWith(
        'vein-data-N0001-2026-11-12.json',
        expect.any(String),
        'application/json',
      );
    });
  });

  it('AC-61 erases an inactive person’s data once the admin is sure', async () => {
    let current = ann;
    const seen = people(() => current, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => {
        current = { ...ann, name: '(erased)', staffId: 'erased-0000', erased: true };
        return json(current);
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    const erase = screen.getByRole('button', { name: 'Erase their data' });
    expect(erase).toBeDisabled();
    await userEvent.click(
      screen.getByLabelText(
        'I understand erasing cannot be undone. The audit log keeps their name.',
      ),
    );
    await userEvent.click(erase);
    expect(await screen.findByText('This person’s data was erased.')).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: '(erased)' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Erased' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reactivate/ })).not.toBeInTheDocument();
    expect(seen).toContainEqual({
      method: 'POST',
      path: `/api/v1/people/${ann.id}/erase`,
      body: undefined,
    });
  });

  it('AC-61 an active person is deactivated first', async () => {
    people(() => ({ ...ann, active: true }));
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    expect(
      screen.getByText('A person’s data can be erased once they are deactivated.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Erase their data' })).not.toBeInTheDocument();
  });

  it('AC-61 says why an erasure is refused', async () => {
    people(() => ann, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => apiError(409, 'person_active'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    await userEvent.click(
      screen.getByLabelText(
        'I understand erasing cannot be undone. The audit log keeps their name.',
      ),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Erase their data' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Only an inactive person’s data can be erased. Deactivate them first.',
    );
  });
});
```

- [ ] **Step 2: Run them to see them fail**

From `src/web`:

```sh
pnpm vitest run src/components/RosterExport.test.tsx src/screens/PersonData.test.tsx
```

Expected: FAIL, since the screens and hooks do not exist yet. The replay printed:

```text
     × AC-61 downloads a person’s data to hand them 472ms
     × AC-61 erases an inactive person’s data once the admin is sure 204ms
     × AC-61 an active person is deactivated first 80ms
     × AC-61 says why an erasure is refused 71ms
     × AC-51 downloads the month as Excel, in the reader’s language 1087ms
     × AC-51 says why the export cannot be had 1019ms
⎯⎯⎯⎯⎯⎯⎯ Failed Tests 6 ⎯⎯⎯⎯⎯⎯⎯
 FAIL  src/components/RosterExport.test.tsx > AC-51 a Roster Manager exports a published month > AC-51 downloads the month as Excel, in the reader’s language
 FAIL  src/components/RosterExport.test.tsx > AC-51 a Roster Manager exports a published month > AC-51 says why the export cannot be had
 FAIL  src/screens/PersonData.test.tsx > AC-61 a person’s data, for whoever manages people > AC-61 downloads a person’s data to hand them
 FAIL  src/screens/PersonData.test.tsx > AC-61 a person’s data, for whoever manages people > AC-61 erases an inactive person’s data once the admin is sure
 FAIL  src/screens/PersonData.test.tsx > AC-61 a person’s data, for whoever manages people > AC-61 an active person is deactivated first
```

- [ ] **Step 3: Write the code**

Change `src/web/src/api/admin.ts`:

```diff
diff --git a/src/web/src/api/admin.ts b/src/web/src/api/admin.ts
index c418f8b..cee9693 100644
--- a/src/web/src/api/admin.ts
+++ b/src/web/src/api/admin.ts
@@ -201,6 +201,14 @@ export function useSetActive() {
   );
 }
 
+// useErasePerson erases an inactive person's data (AC-61): their name and
+// staff ID become anonymous, and what was theirs alone is deleted.
+export function useErasePerson() {
+  return useChange(adminKeys.people, async (id: string) =>
+    unwrap(await api.POST('/people/{id}/erase', { params: { path: { id } } })),
+  );
+}
+
 // useAddMembership gives a person another unit besides their home unit.
 export function useAddMembership() {
   return useChange(adminKeys.people, async ({ id, unitId }: { id: string; unitId: string }) =>
```

Change `src/web/src/api/roster.ts`:

```diff
diff --git a/src/web/src/api/roster.ts b/src/web/src/api/roster.ts
index ea1725e..a949d75 100644
--- a/src/web/src/api/roster.ts
+++ b/src/web/src/api/roster.ts
@@ -176,3 +176,28 @@ export function useRosterTemplate() {
       ),
   });
 }
+
+// useRosterExport fetches unit unitId's published roster for month as an
+// Excel file in language lang (AC-51): each shift with the person who holds
+// it after every approved trade. It names staff, so the screen resets it
+// as soon as the file is saved, and gcTime 0 drops it from the cache at
+// once.
+export function useRosterExport() {
+  return useMutation({
+    gcTime: 0,
+    mutationFn: async ({
+      unitId,
+      month,
+      lang,
+    }: {
+      unitId: string;
+      month: string;
+      lang: 'th' | 'en';
+    }) =>
+      unwrap(
+        await api.GET('/units/{id}/rosters/{month}/export', {
+          params: { path: { id: unitId, month }, query: { lang } },
+        }),
+      ),
+  });
+}
```

Create `src/web/src/components/PersonData.tsx`:

```tsx
'use client';

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { dataFileName, fetchPersonData } from '../api/account';
import { useErasePerson, type PersonDetail } from '../api/admin';
import { browser } from '../browser';
import { ErrorMessage } from './ErrorMessage';

// PersonData answers a person's request about their data (AC-61): it
// downloads everything Vein holds about them as a JSON file, to hand them,
// and once they are inactive, erases it, after the admin confirms that
// erasing cannot be undone. An erased person is said to be so. Its buttons
// use the app's plain classes, so they can take the shared Button once
// that lands.
export function PersonData({ person }: { person: PersonDetail }) {
  const { t } = useTranslation();
  const erase = useErasePerson();
  const [sure, setSure] = useState(false);
  const [download, setDownload] = useState<{ pending: boolean; error: unknown }>({
    pending: false,
    error: null,
  });
  const ids = { title: useId(), sure: useId() };
  return (
    <section aria-labelledby={ids.title} className="flex flex-col gap-2">
      <h3 id={ids.title} className="font-medium">
        {t('people.data.title')}
      </h3>
      <ErrorMessage error={download.error ?? erase.error} />
      <button
        type="button"
        disabled={download.pending}
        className="self-start rounded border border-slate-400 px-3 py-1"
        onClick={() => {
          setDownload({ pending: true, error: null });
          fetchPersonData(person.id).then(
            (data) => {
              browser.saveText(
                dataFileName(data),
                JSON.stringify(data, null, 2),
                'application/json',
              );
              setDownload({ pending: false, error: null });
            },
            (error: unknown) => {
              setDownload({ pending: false, error });
            },
          );
        }}
      >
        {t('people.data.download')}
      </button>
      {person.erased ? (
        <p>{t('people.data.erased')}</p>
      ) : person.active ? (
        <p>{t('people.data.deactivateFirst')}</p>
      ) : (
        <>
          <div className="flex items-start gap-2">
            <input
              id={ids.sure}
              type="checkbox"
              checked={sure}
              onChange={(e) => {
                setSure(e.target.checked);
              }}
            />
            <label htmlFor={ids.sure}>{t('people.data.sure')}</label>
          </div>
          <button
            type="button"
            disabled={!sure || erase.isPending}
            className="self-start rounded border border-red-700 px-3 py-1 text-red-700 disabled:opacity-50"
            onClick={() => {
              erase.mutate(person.id);
            }}
          >
            {t('people.data.erase')}
          </button>
        </>
      )}
    </section>
  );
}
```

Create `src/web/src/components/RosterExport.tsx`:

```tsx
'use client';

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRosterExport } from '../api/roster';
import { browser } from '../browser';
import { ErrorMessage } from './ErrorMessage';

const xlsxType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

// RosterExport downloads a published month of a unit as an Excel file, in
// the reader's language (AC-51): each shift with the person who holds it
// after every approved trade, and the person the roster gave it to. It
// names staff, so no copy is kept once it is saved, or not. Its button
// uses the app's plain classes, so it can take the shared Button once that
// lands.
export function RosterExport({ unitId, month }: { unitId: string; month: string }) {
  const { t, i18n } = useTranslation();
  const download = useRosterExport();
  const [saveFailed, setSaveFailed] = useState(false);
  async function save() {
    const lang = i18n.language === 'en' ? 'en' : 'th';
    const got = await download.mutateAsync({ unitId, month, lang }).catch(() => null);
    if (!got) {
      return;
    }
    try {
      browser.save(got.fileName, got.file, xlsxType);
    } catch {
      setSaveFailed(true);
    } finally {
      download.reset();
    }
  }
  return (
    <div className="flex flex-col gap-1">
      <ErrorMessage error={download.error} />
      {saveFailed && (
        <p role="alert" className="text-red-700">
          {t('roster.exportNotSaved')}
        </p>
      )}
      <button
        type="button"
        disabled={download.isPending}
        className="self-start underline disabled:opacity-50"
        onClick={() => {
          setSaveFailed(false);
          void save();
        }}
      >
        {t('roster.export')}
      </button>
    </div>
  );
}
```

Change `src/web/src/i18n/en.json`:

```diff
diff --git a/src/web/src/i18n/en.json b/src/web/src/i18n/en.json
index 0f1c84a..2ff4fd8 100644
--- a/src/web/src/i18n/en.json
+++ b/src/web/src/i18n/en.json
@@ -177,7 +177,17 @@
     "inviteInactive": "Switch {{name}} on to give them a one-time code.",
     "code": "One-time code: {{code}}, valid until {{until}}. It is shown only now.",
     "close": "Close",
-    "codeNoExpiry": "One-time code: {{code}}. It is shown only now."
+    "codeNoExpiry": "One-time code: {{code}}. It is shown only now.",
+    "erased": "Erased",
+    "erasedName": "(erased)",
+    "data": {
+      "title": "Personal data",
+      "download": "Download this person’s data",
+      "deactivateFirst": "A person’s data can be erased once they are deactivated.",
+      "sure": "I understand erasing cannot be undone. The audit log keeps their name.",
+      "erase": "Erase their data",
+      "erased": "This person’s data was erased."
+    }
   },
   "roles": {
     "title": "Roles",
@@ -595,7 +605,9 @@
     "errors": {
       "import_empty": "The roster file has no row of people below its first row.",
       "import_too_large": "A roster file has at most {{max}} rows of people."
-    }
+    },
+    "export": "Download the roster as Excel",
+    "exportNotSaved": "The roster file could not be saved. Please try again."
   },
   "notices": {
     "heading": "Notices",
```

Change `src/web/src/i18n/th.json`:

```diff
diff --git a/src/web/src/i18n/th.json b/src/web/src/i18n/th.json
index 700a868..8084862 100644
--- a/src/web/src/i18n/th.json
+++ b/src/web/src/i18n/th.json
@@ -175,7 +175,17 @@
     "inviteInactive": "เปิดการใช้งาน {{name}} ก่อนจึงจะออกรหัสครั้งเดียวได้",
     "code": "รหัสครั้งเดียว: {{code}} ใช้ได้ถึง {{until}} รหัสนี้แสดงเพียงครั้งนี้เท่านั้น",
     "close": "ปิด",
-    "codeNoExpiry": "รหัสครั้งเดียว: {{code}} รหัสนี้แสดงเพียงครั้งนี้เท่านั้น"
+    "codeNoExpiry": "รหัสครั้งเดียว: {{code}} รหัสนี้แสดงเพียงครั้งนี้เท่านั้น",
+    "erased": "ลบข้อมูลแล้ว",
+    "erasedName": "(ลบข้อมูลแล้ว)",
+    "data": {
+      "title": "ข้อมูลส่วนบุคคล",
+      "download": "ดาวน์โหลดข้อมูลของบุคคลนี้",
+      "deactivateFirst": "ลบข้อมูลได้หลังปิดการใช้งานบุคคลนี้แล้วเท่านั้น",
+      "sure": "ฉันเข้าใจว่าการลบข้อมูลย้อนกลับไม่ได้ บันทึกการตรวจสอบจะยังเก็บชื่อไว้",
+      "erase": "ลบข้อมูล",
+      "erased": "ข้อมูลของบุคคลนี้ถูกลบแล้ว"
+    }
   },
   "roles": {
     "title": "บทบาท",
@@ -589,7 +599,9 @@
     "errors": {
       "import_empty": "ไฟล์ตารางเวรไม่มีแถวของบุคลากรใต้แถวแรก",
       "import_too_large": "ไฟล์ตารางเวรหนึ่งไฟล์มีบุคลากรได้ไม่เกิน {{max}} แถว"
-    }
+    },
+    "export": "ดาวน์โหลดตารางเวรเป็นไฟล์ Excel",
+    "exportNotSaved": "บันทึกไฟล์ตารางเวรไม่สำเร็จ โปรดลองใหม่อีกครั้ง"
   },
   "notices": {
     "heading": "การแจ้งเตือน",
```

Change `src/web/src/screens/PeopleScreen.tsx`:

```diff
diff --git a/src/web/src/screens/PeopleScreen.tsx b/src/web/src/screens/PeopleScreen.tsx
index 23f12b5..61e06e3 100644
--- a/src/web/src/screens/PeopleScreen.tsx
+++ b/src/web/src/screens/PeopleScreen.tsx
@@ -19,13 +19,16 @@ import {
 import { ApiError } from '../api/client';
 import { AdminPage } from '../components/AdminPage';
 import { ErrorMessage } from '../components/ErrorMessage';
+import { PersonData } from '../components/PersonData';
 import { UnitSelect } from '../components/UnitSelect';
 import { useFocusOnOpen } from '../components/useFocusOnOpen';
 
 // PeopleScreen imports a staff list, where each row creates or updates one
 // person with exactly one home unit, and manages the people: other units, a
 // sign-in invite (a one-time code, shown once) and switching them off and
-// on (AC-05). The API lists only the people the caller manages.
+// on (AC-05), and their data under PDPA: a download, and an erasure once
+// they are inactive (AC-61). The API lists only the people the caller
+// manages.
 export function PeopleScreen() {
   const { t } = useTranslation();
   const people = usePeople();
@@ -71,10 +74,12 @@ export function PeopleScreen() {
               {people.data.map((p) => (
                 <tr key={p.id}>
                   <td>{p.staffId}</td>
-                  <td>{p.name}</td>
+                  <td>{p.erased ? t('people.erasedName') : p.name}</td>
                   <td>{rankName.get(p.rankId)}</td>
                   <td>{unitName.get(p.homeUnitId)}</td>
-                  <td>{t(p.active ? 'people.active' : 'people.inactive')}</td>
+                  <td>
+                    {t(p.erased ? 'people.erased' : p.active ? 'people.active' : 'people.inactive')}
+                  </td>
                   <td>
                     <div className="flex flex-wrap gap-2">
                       <button
@@ -87,16 +92,20 @@ export function PeopleScreen() {
                       >
                         {t('people.manage', { name: p.name })}
                       </button>
-                      <button
-                        type="button"
-                        disabled={setActive.isPending}
-                        className="rounded border border-slate-400 px-3 py-1"
-                        onClick={() => {
-                          setActive.mutate({ id: p.id, active: !p.active });
-                        }}
-                      >
-                        {t(p.active ? 'people.deactivate' : 'people.reactivate', { name: p.name })}
-                      </button>
+                      {!p.erased && (
+                        <button
+                          type="button"
+                          disabled={setActive.isPending}
+                          className="rounded border border-slate-400 px-3 py-1"
+                          onClick={() => {
+                            setActive.mutate({ id: p.id, active: !p.active });
+                          }}
+                        >
+                          {t(p.active ? 'people.deactivate' : 'people.reactivate', {
+                            name: p.name,
+                          })}
+                        </button>
+                      )}
                     </div>
                   </td>
                 </tr>
@@ -351,6 +360,7 @@ function PersonPanel(props: { person: PersonDetail; units: Unit[]; onClose: () =
               })}
         </p>
       )}
+      <PersonData person={person} />
       <button
         type="button"
         className="self-start rounded border border-slate-400 px-3 py-1"
```

Change `src/web/src/screens/RosterScreen.tsx`:

```diff
diff --git a/src/web/src/screens/RosterScreen.tsx b/src/web/src/screens/RosterScreen.tsx
index 52719cb..fb450b3 100644
--- a/src/web/src/screens/RosterScreen.tsx
+++ b/src/web/src/screens/RosterScreen.tsx
@@ -24,6 +24,7 @@ import {
   isTimeZone,
   monthAt,
 } from '../i18n/format';
+import { RosterExport } from '../components/RosterExport';
 import { RosterImport } from './RosterImport';
 import { ShiftEditor } from './ShiftEditor';
 import { useRosterParams } from './useRosterParams';
@@ -213,6 +214,9 @@ function RosterView({
           }}
         />
       )}
+      {roster.canManage && roster.status === 'published' && (
+        <RosterExport unitId={roster.unitId} month={roster.month} />
+      )}
       {roster.canManage && <RosterImport roster={roster} types={types} reloading={reloading} />}
       {mine.length > 0 && (
         <div className="flex flex-col gap-1">
```

- [ ] **Step 4: Run every check**

```sh
pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm check:api
pnpm build
```

Expected: every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/web/src/api/admin.ts \
  src/web/src/api/roster.ts \
  src/web/src/components/PersonData.tsx \
  src/web/src/components/RosterExport.test.tsx \
  src/web/src/components/RosterExport.tsx \
  src/web/src/i18n/en.json \
  src/web/src/i18n/th.json \
  src/web/src/screens/PeopleScreen.tsx \
  src/web/src/screens/PersonData.test.tsx \
  src/web/src/screens/RosterScreen.tsx
git commit -m "<ticket> feat: export the roster and a person's data, and erase, in the browser"
```

---

### Task 13: Prove notifications, audit and export end to end (AC-47, AC-50, AC-51, AC-61)

One journey through the real `vein-api serve` and database: an Org Admin
sets up a ward and connects LINE with test values; Malee and Nok are
linked to LINE in the database (LINE Login is Plan 2's, tested with a fake
LINE); a published roster and a trade's notices reach their LINE, a
`linetest.Messenger` the test runs the notifier's round with, for its own
organisation only; the Roster Manager exports the month with Nok holding
Malee's morning; the approver reads the trade in the audit log; Malee
downloads her data, leaves, and is erased, the audit log keeping her name.
`serve`'s own notifier is off, as `envOf` leaves it: nothing here can
reach LINE.

**Files:**
- Test: `src/server/cmd/vein-api/notify_journey_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/notify_journey_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-47, AC-50, AC-51 and AC-61, end to end, through the real vein-api
// server and database: a trade's notices reach the linked people's LINE
// with links to the vein, the month is exported with the holder after the
// trade, the audit log shows the trade to its readers, and a person's data
// is downloaded and, once they leave, erased, the audit log keeping their
// name. LINE is a linetest.Messenger the test runs the notifier's round
// with, for this organisation alone; serve's own notifier is off, as
// envOf leaves it, so nothing here can reach LINE.
func TestAC47AC51AC61ATradeIsToldInLINEExportedAuditedAndErased(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "ntf-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":  "vein.example",
		"VEIN_ADDR":         "127.0.0.1:0",
	}
	if err := createOrg(ctx, []string{"-name", "Notify Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	code := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(env))
	newBrowser := func() *browser {
		b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
		t.Cleanup(b.client.CloseIdleConnections)
		return b
	}
	admin, rosa, malee, nok := newBrowser(), newBrowser(), newBrowser(), newBrowser()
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
	messenger := &linetest.Messenger{}
	appURL := func(s string) string { return "https://" + s + ".vein.example" }
	// round runs the notifier for this organisation, as serve's loop does.
	round := func(t *testing.T) notify.Done {
		t.Helper()
		d, err := notify.Round(ctx, pool, notify.Config{Messenger: messenger, AppURL: appURL}, time.Now(), []string{orgID})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	ok := true
	step := func(name string, f func(t *testing.T)) {
		t.Helper()
		if !ok {
			t.Logf("skipping %q: an earlier step failed", name)
			return
		}
		ok = t.Run(name, func(t *testing.T) {
			admin.t, rosa.t, malee.t, nok.t = t, t, t, t
			f(t)
		})
	}

	var wardID, shiftID, listingID, requestID string
	people := map[string]string{}
	lineOf := map[string]string{"N001": "U" + strings.Repeat("a1", 16), "N002": "U" + strings.Repeat("b2", 16)}
	step("AC-08/the Org Admin sets up a ward, staff, roles, and connects LINE", func(t *testing.T) {
		_, raw := admin.expect(http.MethodGet, "/api/v1/units", nil, http.StatusOK)
		root := decodeAs[[]struct {
			ID string `json:"id"`
		}](t, raw)[0]
		_, raw = admin.expect(http.MethodPost, "/api/v1/units", map[string]string{"parentId": root.ID, "name": "Ward 5"}, http.StatusCreated)
		wardID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = admin.expect(http.MethodPost, "/api/v1/tracks", map[string]any{"name": "Nursing", "ranks": []string{"RN"}}, http.StatusCreated)
		trackID := decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		admin.expect(http.MethodPost, "/api/v1/shift-types", map[string]any{"code": "ช", "label": "Morning", "start": "08:00",
			"lengthMinutes": 480, "colour": "#ffd700", "trackId": trackID}, http.StatusCreated)
		file := xlsxOf(t, []any{"N001", "Malee", "Nursing", "RN", "Ward 5"}, []any{"N002", "Nok", "Nursing", "RN", "Ward 5"},
			[]any{"R001", "Rosa", "Nursing", "RN", "Ward 5"})
		admin.expect(http.MethodPost, "/api/v1/people/import", map[string][]byte{"file": file}, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
		for _, p := range decodeAs[[]struct {
			ID      string `json:"id"`
			StaffID string `json:"staffId"`
		}](t, raw) {
			people[p.StaffID] = p.ID
		}
		for _, a := range []struct{ staffID, role string }{
			{"R001", "roster_manager"}, {"R001", "approver"}, {"N001", "staff"}, {"N002", "staff"},
		} {
			admin.expect(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": people[a.staffID], "unitId": wardID,
				"role": map[string]string{"builtin": a.role}}, http.StatusCreated)
		}
		for _, who := range []struct {
			b       *browser
			staffID string
		}{{rosa, "R001"}, {malee, "N001"}, {nok, "N002"}} {
			_, raw = admin.expect(http.MethodPost, "/api/v1/people/"+people[who.staffID]+"/invite", nil, http.StatusCreated)
			signIn(who.b, who.staffID, decodeAs[struct {
				Code string `json:"code"`
			}](t, raw).Code)
		}
		// Test values, in LINE's formats; nothing here calls LINE.
		admin.expect(http.MethodPut, "/api/v1/settings/line", map[string]string{"loginChannelId": "1234567890",
			"loginChannelSecret": "0123456789abcdef0123456789abcdef", "messagingAccessToken": "test-channel-access-token-0002"},
			http.StatusOK)
		// Linking LINE goes through LINE Login (AC-09), which internal/httpapi
		// tests with a fake LINE; here Malee and Nok are linked directly.
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			for _, staffID := range []string{"N001", "N002"} {
				if _, err := line.Link(ctx, tx, people[staffID], lineOf[staffID], time.Now(), time.Now()); err != nil {
					return err
				}
			}
			return nil
		})
	})

	step("AC-47/a published roster reaches Malee and Nok in LINE, leading to the roster", func(t *testing.T) {
		if wardID == "" {
			t.Fatal("wardID is empty: run the whole sequence, not one step")
		}
		path := "/api/v1/units/" + wardID + "/rosters/" + month.String()
		_, raw := rosa.expect(http.MethodPost, path+"/shifts", map[string]string{"date": month.Date(10),
			"shiftTypeId": typeOf(t, rosa, "ช"), "holderId": people["N001"]}, http.StatusCreated)
		shiftID = decodeAs[struct {
			ID string `json:"id"`
		}](t, raw).ID
		_, raw = rosa.expect(http.MethodGet, path, nil, http.StatusOK)
		draft := decodeAs[journeyRoster](t, raw)
		rosa.expect(http.MethodPost, "/api/v1/rosters/"+draft.ID+"/publish", map[string]int{"revision": draft.Revision}, http.StatusOK)
		d := round(t)
		if d.Sent != 2 || d.Unlinked != 1 {
			t.Errorf("round = %+v, want 2 sent and Rosa's unlinked", d)
		}
		for _, staffID := range []string{"N001", "N002"} {
			got := messenger.To(lineOf[staffID])
			if len(got) != 1 || !strings.Contains(got[0].Text, "https://"+slug+".vein.example/roster?month="+month.String()) {
				t.Errorf("%s's LINE = %+v, want the roster's link", staffID, got)
			}
		}
	})

	step("AC-47/the trade's notices reach LINE, each with a link to the vein", func(t *testing.T) {
		_, raw := malee.expect(http.MethodPost, "/api/v1/shifts/"+shiftID+"/release", map[string]string{"reason": "Family"},
			http.StatusCreated)
		listingID = decodeAs[journeyListing](t, raw).ID
		_, raw = nok.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/requests", nil, http.StatusCreated)
		requestID = decodeAs[struct {
			Request struct {
				ID string `json:"id"`
			} `json:"request"`
		}](t, raw).Request.ID
		malee.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/pick", map[string]string{"requestId": requestID}, http.StatusOK)
		rosa.expect(http.MethodPost, "/api/v1/listings/"+listingID+"/approve", map[string]string{"requestId": requestID}, http.StatusOK)
		round(t)
		link := "https://" + slug + ".vein.example/shifts/detail?id=" + shiftID
		for staffID, want := range map[string]int{"N001": 3, "N002": 3} {
			got := messenger.To(lineOf[staffID])
			if len(got) != want {
				t.Errorf("%s's LINE has %d messages, want %d: %+v", staffID, len(got), want, got)
				continue
			}
			for _, p := range got[1:] {
				if !strings.Contains(p.Text, link) || p.Token != "test-channel-access-token-0002" {
					t.Errorf("%s's message %q, want a link to the vein, through the organisation's channel", staffID, p.Text)
				}
			}
		}
	})

	step("AC-51/the Roster Manager exports the month: Nok holds the morning", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, "/api/v1/units/"+wardID+"/rosters/"+month.String()+"/export?lang=en", nil, http.StatusOK)
		got := decodeAs[struct {
			FileName string `json:"fileName"`
			File     []byte `json:"file"`
		}](t, raw)
		book, err := excelize.OpenReader(bytes.NewReader(got.File))
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		rows, err := book.GetRows("Roster")
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 3 || rows[2][0] != month.Date(10) || rows[2][6] != "Nok" || rows[2][7] != "Malee" || rows[2][8] != "Yes" {
			t.Errorf("export = %q, want Nok holding Malee's morning", rows)
		}
	})

	step("AC-50/the approver reads the trade in the audit log; staff may not", func(t *testing.T) {
		_, raw := rosa.expect(http.MethodGet, "/api/v1/audit-events?action=listing", nil, http.StatusOK)
		var actions []string
		for _, e := range decodeAs[struct {
			Events []struct {
				Action string `json:"action"`
			} `json:"events"`
		}](t, raw).Events {
			actions = append(actions, e.Action)
		}
		if !slices.Contains(actions, "listing.released") || !slices.Contains(actions, "listing.approved") {
			t.Errorf("Rosa's audit log = %v, want the release and the approval", actions)
		}
		malee.expect(http.MethodGet, "/api/v1/audit-events", nil, http.StatusForbidden)
	})

	step("AC-61/Malee downloads her data; once she leaves, it is erased and the log keeps her name", func(t *testing.T) {
		_, raw := malee.expect(http.MethodGet, "/api/v1/my-data", nil, http.StatusOK)
		mine := decodeAs[struct {
			Person struct {
				Name string `json:"name"`
			} `json:"person"`
			LINE *struct {
				UserID string `json:"userId"`
			} `json:"line"`
			Listings []struct {
				Reason string `json:"reason"`
			} `json:"listings"`
		}](t, raw)
		if mine.Person.Name != "Malee" || mine.LINE == nil || mine.LINE.UserID != lineOf["N001"] ||
			len(mine.Listings) != 1 || mine.Listings[0].Reason != "Family" {
			t.Errorf("Malee's data = %s", raw)
		}
		admin.expect(http.MethodPut, "/api/v1/people/"+people["N001"]+"/active", map[string]bool{"active": false}, http.StatusOK)
		admin.expect(http.MethodPost, "/api/v1/people/"+people["N001"]+"/erase", nil, http.StatusOK)
		_, raw = admin.expect(http.MethodGet, "/api/v1/people/"+people["N001"]+"/data", nil, http.StatusOK)
		if strings.Contains(string(raw), "Malee") || strings.Contains(string(raw), lineOf["N001"]) || strings.Contains(string(raw), "Family") {
			t.Errorf("Malee's data after erasure = %s, want her name, LINE and reason gone", raw)
		}
		_, raw = admin.expect(http.MethodGet, "/api/v1/audit-events?action=listing.released", nil, http.StatusOK)
		if !strings.Contains(string(raw), `"name":"Malee"`) {
			t.Errorf("audit log = %s, want Malee's release still in her name", raw)
		}
	})
}
```

- [ ] **Step 2: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./...
```

Expected: every command exits 0. The journey passes at once: it proves Tasks 1 to 9 together.

- [ ] **Step 3: Commit**

From the repository root:

```sh
git add src/server/cmd/vein-api/notify_journey_test.go
git commit -m "<ticket> test: prove notifications, audit and export end to end"
```

---

### Task 14: Write the Stage 2 pilot runbook (AC-47, AC-49, AC-61 (human steps))

The Stage 2 pilot's **(human)** steps, after go-live's step 10, in
`src/deploy/README.md`: the hospital's Messaging API channel and its plan
(open question 2), connecting it in Settings, one test push before
`VEIN_LINE_PUSH=on`, telling the ward, how PDPA requests are taken and
recorded, and erasure against backups (open question 5 of Plan 6).
`vein.env.example` lists the three new settings, commented out. No agent
runs any step: each touches LINE, a secret, the server or a person's
data.

**Files:**
- Modify: `src/deploy/README.md`, `src/deploy/vein.env.example`

- [ ] **Step 1: Write the changes**

Change `src/deploy/README.md`:

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 3195373..421a79f 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -854,6 +854,70 @@ The earlier tickets left these to go-live. Each is settled here:
     roster and publishes it (Plans 3 and 4). Record the date: the pilot is
     live from then.
 
+### Stage 2: LINE notifications and PDPA
+
+**(human)** every step, after step 10, once the pilot ward has used Vein
+in the app for a week. No agent runs any of them: each touches the pilot
+hospital's LINE Official Account, a secret, the server's settings or a
+person's data. Record each step in a new file
+`docs/raw/<YYYY-MM-DD>-pilot-stage-2.md`, with no token, password or LINE
+user ID in it. Each waits on the open questions of Plan 9
+(`docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md`)
+that it names.
+
+1. **The hospital's Messaging API channel (human, the hospital).** The
+   hospital creates, or chooses, its LINE Official Account and a Messaging
+   API channel in the LINE Developers console, under its own business
+   account, and picks the account's plan with its message quota and price
+   (Plan 9 open question on LINE cost). Vein pushes about one message per
+   notice and one digest a day per person who opts in; Vein's notices to
+   the Official Account count against that quota. Record the plan chosen
+   and who holds the account (Credentials, above).
+2. **Connect it (human, the Org Admin).** In Vein's Settings, the Org
+   Admin enters the channel's Login channel ID and secret and the
+   Messaging API channel access token (AC-08). Vein never shows the token
+   again. Changing the channel clears the staff's LINE links; they link
+   again from the dashboard.
+3. **One test push (human, the operator).** The operator links their own
+   LINE in a test organisation of the pilot, or the Org Admin's own, and
+   creates one notice for themselves, such as by publishing a one-shift
+   test roster of a unit only they belong to. Then, on the server:
+
+   ```sh
+   sudoedit /etc/vein/vein.env   # uncomment VEIN_LINE_PUSH=on
+   sudo systemctl restart vein-api
+   journalctl -u vein-api --since -5min | grep 'notify: round'
+   ```
+
+   The journal line counts `sent`. The message arrives in LINE within a
+   minute, with a link to the hospital's subdomain. The server reaches
+   `api.line.me` over HTTPS through the stack's default egress; no stack
+   change is needed. If LINE refuses the token, the journal says
+   `failed`, and the notices stay in the app: fix the token in Settings.
+   Notices older than a day are never sent, so turning pushing on does not
+   flood anyone with old ones; notices made before migration 0021 are
+   never sent at all.
+4. **Tell the ward (human, the Org Admin).** Staff link LINE from the
+   dashboard (AC-09) and may opt in to the daily digest under My account
+   (AC-49). Someone who does not link LINE keeps every notice in the app
+   (AC-10).
+5. **PDPA requests (human, the hospital).** Name who receives a person's
+   request about their data, and record it. A person downloads their own
+   data under My account. For a request made another way, someone who
+   manages people at the person's home unit downloads it from People and
+   hands it over; Vein records that export in the audit log. To erase,
+   they deactivate the person first, then erase their data from People
+   (AC-61): Vein deletes their sign-in, LINE link, digest, roles, notices
+   and the reasons they wrote, anonymises their name and staff ID, and
+   keeps the names the audit log holds. Vein anonymises staff deactivated
+   a year ago by itself, hourly. Record each request, its date and what
+   was done, without the person's data.
+6. **Backups after an erasure (human).** An erased person's data stays in
+   the dumps and RDS snapshots taken before the erasure until they age out
+   under the retention of open question 5 (Backups). Restoring one of
+   those brings the data back: after any restore, erase again each person
+   the record of step 5 lists as erased since the backup's time.
+
 ### Every month
 
 **(human)** In the first week after each month ends, Bangkok time:
````

Change `src/deploy/vein.env.example`:

```diff
diff --git a/src/deploy/vein.env.example b/src/deploy/vein.env.example
index b4bed58..a4c570f 100644
--- a/src/deploy/vein.env.example
+++ b/src/deploy/vein.env.example
@@ -18,3 +18,11 @@ VEIN_LOG_FORMAT=json
 # own in Settings (AC-08). Set both or neither.
 #VEIN_LINE_CHANNEL_ID=
 #VEIN_LINE_CHANNEL_SECRET=
+# Notifications (Plan 9). The notifier reminds, gives digests and pushes
+# notices every VEIN_NOTIFY_INTERVAL (default 30s); it pushes to LINE only
+# with VEIN_LINE_PUSH=on, which Go live's LINE step turns on (human), once
+# the pilot hospital's Messaging API channel is connected in Settings.
+#VEIN_NOTIFY_INTERVAL=30s
+#VEIN_LINE_PUSH=on
+# PDPA (AC-61): staff deactivated a year ago are anonymised, checked hourly.
+#VEIN_ANONYMISE_INTERVAL=1h
```

- [ ] **Step 2: Check the runbook**

```sh
git diff --check
grep -n "(human)" src/deploy/README.md
```

Expected: `git diff --check` prints nothing, and every new step of the Stage 2 section says **(human)**. No test runs, and no agent runs a step.

- [ ] **Step 3: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/deploy/vein.env.example
git commit -m "<ticket> docs: write the Stage 2 pilot runbook"
```

---

## Spec coverage

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-47 Events | Every event of AC-47's table already makes an in-app notice (Plans 4 and 8); each now reaches the person's linked LINE with a link to the vein (Tasks 1 to 3): new request, pick, approval with the FYI, rejection with the reason to the taker, cancellation and expiry, emergency reassignment, roster published. The reminder 12 hours before the cutoff is new, in the app and LINE (Tasks 4, 10). | `TestAC47AC48WhichNoticesLINECarries`, `TestAC47APushSendsOneTextMessage`, `TestAC47ALongTextIsCutToLINEsLimit`, `TestAC47PushErrorsSayWhetherToTryAgain`, `TestAC47ANoticeReachesLINEWithALinkToTheVein`, `TestAC47AFailedPushIsTriedAgain`, `TestAC47ARejectionTellsTheTakerWhy`, `TestAC47APublishedRosterLeadsToTheRoster`, `TestAC47TheNotifierRunsUntilStopped`, `TestAC47EveryKindLINECarriesHasWords`, `TestAC47LINEPushIsOffUnlessTurnedOn`, `TestAC47MessagesLinkToTheOrganisationsAddress`, `TestAC47TwelveHoursBeforeTheCutoffWhoeverATradeWaitsOnIsReminded`, `TestAC47NoReminderAtOrAfterTheCutoff`, `TestAC47TheNotifierRemindsAndPushesTheReminder`, Vitest `AC-47 a reminder before the cutoff leads to its shift`, the journey's `AC-47` steps | None in code. Pushing in the pilot needs the hospital's channel and `VEIN_LINE_PUSH=on`, **(human)** (Task 14) |
| AC-48 In-app only | A withdrawal (and a flag) is never queued for LINE, which the database enforces; an override is no notice of its own, and shows in the vein's history and the audit log (D2; Tasks 1, 3, 6, 11). | `TestAC48AWithdrawalIsNeverQueuedForLINE`, `TestAC48AWithdrawalIsNeverPushed`, `TestAC47AC48WhichNoticesLINECarries`, `TestAC50TheAuditViewerShowsTheEventsInScope` (the override's reason), Vitest `AC-50 shows who did what …` | None; open question 3 confirms the reading |
| AC-49 Daily digest | Opt-in at a chosen time, 18:00 by default; one digest a day of what is new and requestable; in LINE and the app (Tasks 1, 5, 10). | `TestAC49ADigestNamesTheFirstShiftsAndCountsThemAll`, `TestAC49ThePersonWhoOptedInGetsOneDigestADay`, `TestAC49ThePersonChangesTheirDigestTime`, `TestAC49TheNotifierGivesAndPushesTheDigest`, `TestAC49APersonChoosesTheirDigestOverTheAPI`, `TestAC49ADigestNoticeCountsItsListings`, Vitest `AC-49` tests | None |
| AC-50 Audit log | The append-only log records trades, overrides with their reasons, roster and configuration changes since Plans 2 to 8; Org Admins read all of it and approvers their scope, over the API and in the browser (Tasks 6, 11). | `TestAC50ListReadsTheEventsInScope`, `TestAC50TheAuditViewerShowsTheEventsInScope`, Vitest `AC-50` tests, the journey's `AC-50` step; Plans 2 to 8's `TestAC50…` tests for what is recorded | None |
| AC-51 Export | A published month as Excel, each shift with its holder after every approved trade (Tasks 7, 12). | `TestAC51TheWorkbookListsEachShiftWithItsHolder`, `TestAC51ARosterManagerExportsThePublishedMonth`, `TestAC51ADraftIsNotExported`, Vitest `AC-51` tests, the journey's `AC-51` step | None |
| AC-61 PDPA | Export on request (the person's own download, or a manager's, audited); erasure but for the audit log's names; anonymisation a year after deactivation; the audit log kept whole (Tasks 8, 9, 10, 12, 14). | `TestAC61APersonsDataIsExported`, `TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames`, `TestAC61DeactivatedStaffAreAnonymisedAfterAYear`, `TestAC61APersonsDataIsExportedAndErasedOverTheAPI`, `TestAC61TheAnonymiserRunsUntilStopped`, `TestAC61AnonymiseIntervalIsReadFromVEIN_ANONYMISE_INTERVAL`, Vitest `AC-61` tests, the journey's `AC-61` step | Who takes requests, and erasure against backups, are **(human)** (Task 14; open question 5) |

Also proved along the way, though other plans own these ACs:
- AC-10: a notice to someone without LINE stays in the app
  (`TestAC10WithoutLINETheNoticeStaysInTheApp`).
- AC-11: LINE messages in the organisation's language, with Buddhist-era
  dates in Thai (`TestAC11TheMessageIsInTheOrganisationsLanguage`,
  `TestAC11DatesInThaiAndEnglish`).
- AC-58: the notifier and the anonymiser keep organisations apart
  (`TestAC58TheNotifierKeepsOrganisationsApart`); `digest_subscriptions`
  has the tenant policy; the two new definers are reviewed; every new
  permitted route refuses without its permission.

## Not in this plan

- **The pilot's live LINE:** creating or choosing the hospital's Official
  Account and plan, entering its token, and `VEIN_LINE_PUSH=on`, all
  **(human)** in Task 14's runbook.
- **No plan yet:**
  - clearing expired sessions and LINE link requests, which Plan 6 handed
    here (open question 8);
  - a load test of AC-59's 5,000 staff and 200 units, which Plan 8's open
    question 10 suggested for this plan's pilot (open question 9).
- **A later ticket:** adopting PR #7's `Button`, `Card`, `MenuLink` and
  `Notice` in Plans 8 and 9's screens once it merges (D15).
- **Left out, not needed by an AC:**
  - a person's own language for LINE messages (open question 7);
  - a translated name for each audit action: the viewer shows the action
    as recorded, such as `listing.approved`;
  - LINE messages other than text (Flex messages, buttons);
  - an Excel export of a Draft, or of several months at once.

## Open questions

Recommended answers are the decisions above. Under the gate waiver the
orchestrator adopts them; questions 1, 2 and 5 also need the hospital or
the product owner before the pilot turns LINE on or takes a PDPA request.

1. **No new package: confirm.** None is needed. The Excel export uses `github.com/xuri/excelize/v2` v2.11.0, already in `go.mod` for the roster import (Plan 3), so `go.mod`, `go.sum` and `pnpm-lock.yaml` do not change. If excelize were ever dropped, the fallback is a CSV export in UTF-8 with a byte-order mark, which Excel opens, from `encoding/csv`. Recommended: keep excelize.
2. **Which LINE plan, and who pays?** Each push to a person counts against the hospital's Official Account's monthly message quota, and a quota beyond the free plan's is a paid LINE plan in the hospital's name (LINE's current Thai plans and prices were not checked here). Vein sends about one message per notice, and one digest a day per person who opts in. Recommended: the hospital holds the account and its plan; Task 14 records the choice before `VEIN_LINE_PUSH=on`.
3. **Is an override "in-app only" as D2 reads it?** Recommended: an override is no separate notice; the approval's LINE message says the trade was approved, not that a rule was overridden; the override and its reason show in the vein's history and the audit log. Alternative: no LINE message at all for an approval with an override, which would leave the holder and taker of an approved trade untold in LINE.
4. **When is a digest sent?** Recommended: once a local day, at or after the chosen time, within the notifier's 30 seconds; nothing new means no message; at most 10 shifts named, all counted, each with its link (D8). Alternative: send "nothing new today" too.
5. **What does erasure mean for backups, and who takes requests?** Recommended: erasure is immediate in the database; dumps and snapshots taken earlier keep the person's data until they age out under Plan 6's retention (open question 5 there), and after any restore the operator erases again each person the PDPA record lists (Task 14, step 6). The hospital names who receives requests. A shorter backup retention is the alternative.
6. **`trade.BackToDraft` has no caller (Plan 8's review).** Nothing unpublishes a roster, so the transition is never taken. Recommended: leave it until a plan adds unpublishing, which no AC asks for; or remove it in a small cleanup ticket. This plan does neither.
7. **Whose language do LINE messages use?** Vein stores no person's language: the app's language is the browser's choice, defaulting to the organisation's. Recommended: the organisation's default language for every message (D5). Alternative: store each person's choice, a new column and setting.
8. **Clearing expired sessions and link requests.** Plan 6 handed "the jobs table that would clear expired sessions and link requests" to this plan. They hold no data a person gave beyond what erasure deletes, and they expire. Recommended: a small later ticket adds them to the anonymiser's round; not needed by AC-47 to AC-51 or AC-61.
9. **Who load-tests AC-59's scale?** Not in this plan's ACs. Recommended: a ticket against the pilot's hosting after VEIN-069 (CI), as Plan 8 suggested.
10. **A planner-dependent test is flaky (found while verifying, not caused here).** `TestAC21Migration0017AuditTargetsIndex` case 3 expects `audit_events_target` in a query plan; when `./internal/db` runs alongside the other packages against one database, PostgreSQL sometimes picks `audit_events_time`. It fails the same way at VEIN-097 and passes on its own. Recommended: a small separate ticket (outside this plan) runs `ANALYZE audit_events` in the test before its `EXPLAIN`, or plans the query on its own populated copy as case 4 does; until then, rerun `go test ./internal/db` alone when it fails.

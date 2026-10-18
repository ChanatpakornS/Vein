# Vein Improvements Plan 1 — Data Safety Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-131; the orchestrator assigns the ids. Steps use checkbox (`- [ ]`) syntax for tracking.

**Story:** [`docs/stories/2026-10-18-data-safety.md`](../stories/2026-10-18-data-safety.md),
AC-63 to AC-67. **Roadmap:** [`2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 1.
**Background:** the M1 design review's "Deviations and open items" and
"Pilot risks" ([`2026-10-03-vein-m1-design-review.md`](../stories/2026-10-03-vein-m1-design-review.md)):
`removeShift` has no traded-shift guard (VEIN-090); AC-61's erasure leaves
free-text reasons (VEIN-111, VEIN-112); `orgs.time_zone` is never checked
(VEIN-099); expired sessions are never cleared (VEIN-018, Plan 9 Q8).

**Goal:** close M1's four data gaps before the pilot holds real staff
data. After this plan:
- a shift that changed hands through an approved trade or an emergency
  reassignment cannot be removed, by hand, by an import or by the schema
  owner: the API answers 409 `shift_traded`, and the shift, its decisions,
  the month's trade-quota count and the audit log stay as they were; a
  shift that never changed hands is removed as today (AC-63);
- when a Roster Manager's change or removal of a shift cancels its
  listing, the `trade.cancelled` notice each person involved gets, in the
  app and on LINE, says the roster changed and names the shift's date,
  shift type and unit as they were, though the shift is gone (AC-64);
- erasing a person turns every free-text reason they wrote into
  "(erased)": their listings', the decline reasons on the requests they
  rejected, their trade decisions', and the reason in their
  `listing.released`, `listing.approved`, `listing.rejected` and
  `shift.reassigned` audit events; the events, their kinds and times stay,
  and the audit log still refuses every other change (AC-65);
- an organisation's time zone is an IANA zone: `create-org -time-zone`
  and any write to `orgs.time_zone`, the schema owner's included, refuse
  any other; an organisation whose stored zone the server cannot load is
  swept all the same and gets no digest, each with a warning naming the
  organisation and the zone, the digest's once a day (AC-66);
- the anonymiser's hourly round also deletes the sessions and LINE link
  requests that expired more than a day ago, and leaves a live session, a
  pending link request and those that expired within the day (AC-67);
- CI's AC coverage step checks each story on its own tickets, and this
  story whole.

**Architecture:**
- **Traded shifts (AC-63) are kept by the database.** Migration 0023 adds
  `shifts_keep_trades`, a `BEFORE DELETE` row trigger on `shifts` that
  raises `check_violation` with the constraint name `shifts_traded` when
  the shift has a `trade_decisions` row with outcome `approved` or
  `reassigned`. It fires before 0019's cascades, on every path: the
  Roster Manager's `DELETE /api/v1/shifts/{id}`, an import's apply, and
  the schema owner. `roster.writeError` maps it to `roster.ErrTraded`;
  `httpapi` answers 409 `shift_traded`, and the web has its words. The
  listing `ShiftsChanged` cancelled first rolls back with the rest, so
  nothing changes.
- **The removal notice (AC-64) keeps the shift in the notice.** The shift
  row is gone by the time the notice is listed or pushed, so
  `notice.RosterChanged` stores a snapshot in `notifications.payload`:
  `{"cause": "roster_changed", "date", "code", "label", "unit"}`.
  Migration 0024 relaxes 0021's `notifications_payload_check` to allow
  that payload on `trade.cancelled` (and only that one). `closeListing`
  uses it whenever `ShiftsChanged` cancels a listing
  (`DeclinedShiftChanged`): a change, a removal, an import or a roster
  sent back to Draft. The API's `Notification` gains `rosterChange`
  (`date`, `code`, `label`, `unitName`); the app says "The roster
  changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5
  was cancelled."; LINE says "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร
  ช 12 พ.ย. 2569 Ward 5A (Morning)". A removed shift has no link; a
  changed one still links to its detail.
- **Erasure clears free text (AC-65) in four places.** `pdpa.Erase` now
  sets `ErasedReason` ("(erased)") instead of deleting: the person's
  listings' `reason`, the `reason` of the requests whose rejection they
  decided, and their `trade_decisions.reason`. The audit log stays
  append-only (0008): migration 0025 lets `audit_events_append_only` pass
  exactly one update, the `after.reason` of an erased actor's
  `listing.released`, `listing.approved`, `listing.rejected` or
  `shift.reassigned` event set to "(erased)" with every other column and
  key unchanged; and the one way `vein_app` makes it is
  `erase_audit_reasons(person)`, a reviewed `SECURITY DEFINER` function
  that is `VOLATILE` because it writes. The tenant guard learns
  `writes` for it, and refuses a reviewed reader made `VOLATILE` or a
  reviewed writer made `STABLE`. A code Vein wrote, such as
  `holder_inactive`, stays.
- **Time zones (AC-66) are checked on write and warned about on read.**
  Migration 0026 adds `orgs_time_zone_known`, a `BEFORE INSERT OR UPDATE
  OF time_zone` trigger that refuses a name not in
  `pg_catalog.pg_timezone_names` (exact, so no abbreviation, offset or
  other case), with the constraint name `orgs_time_zone_check`; a `CHECK`
  cannot read a catalog view. Zones stored before it are not re-checked.
  `create-org` gains `-time-zone` (default `Asia/Bangkok`), checked with
  `roster.Location` before anything is written; `org.ErrInvalidTimeZone`
  is the store's refusal. A stored zone the server cannot load (written
  before 0026, or dropped by a later tz database): the sweep expires the
  organisation's listings all the same (the cutoff is an instant) and
  logs `trade: sweep: time zone cannot be loaded`; the notifier gives no
  digest, spends the day (`notice.SpendDigestDay`, local where
  PostgreSQL knows the zone, else UTC), commits that, and logs `notify:
  digest: time zone cannot be loaded`. Migration 0027 makes
  `orgs_with_notice_work` find such an organisation's digest due once a
  UTC day, so the warning comes once a day, not every 30 seconds and not
  never. Both warnings carry `org` and `time_zone`.
- **Expired sign-ins (AC-67) go in the anonymiser's hourly round.** After
  anonymising, each round runs `ClearExpiredSignIns` in each organisation
  it visits: it deletes the `line_link_requests` and then the `sessions`
  whose `expires_at` is more than `pdpa.SignInGrace` (24 hours) before
  now. The default organisation list becomes `pdpa.DueOrgs`:
  `LapsedOrgs` plus `SignInOrgs`, which reads the new reviewed definer
  `orgs_with_expired_sign_ins` (migration 0028, with an `expires_at`
  index on each table). It logs `pdpa: cleared expired sign-ins` with the
  count, and its failures as `pdpa: clear expired sign-ins`.
  `VEIN_ANONYMISE_INTERVAL` (default `1h`) sets the round; `0` turns both
  off.
- **CI (enabler):** `ac_coverage.py` stops with exit 2 on a ticket of
  another story, and today's step passes it every done ticket, so the
  first done ticket of this story would fail CI. Task 1 gives the step a
  `coverage` function: `done` checks a story's own done tickets (M1 keeps
  today's check), `all` checks a story whole. Task 8 adds this story's
  `all` line.

**Tech stack:** Go 1.25 with pgx v5, PostgreSQL triggers and one reviewed
`SECURITY DEFINER` function per new cross-organisation need; React with
react-i18next for the one web change. **No package is added**: `go.mod`,
`go.sum`, `package.json` and `pnpm-lock.yaml` do not change. **Six
forward-only migrations, 0023 to 0028**, each pinned in
`internal/db/migration_pins_test.go`.

**Read first:**
- The story; the roadmap's rules; the design review's sections named
  above; `src/server/README.md` (Tenancy rules, rules 5 and 6; Settings;
  Logging).
- `src/server/internal/db/migrations/0008_audit.sql`, `0019_trading.sql`,
  `0020_trade_sweep.sql`, `0021_notice_delivery.sql`, `0022_pdpa.sql`;
  `internal/db/db_test.go` (`reviewedDefiners`, `appendOnlyTables`) and
  `tenant_guard_test.go`.
- `internal/roster/store.go` (`Remove`, `writeError`),
  `internal/httpapi/rosters.go` (`removeShift`), `errors.go`.
- `internal/trade/release.go` (`ShiftsChanged`, `closeListing`),
  `internal/notice/notice.go`, `internal/notify/text.go`, `push.go`,
  `internal/httpapi/notices.go`, `src/web/src/features/home/Notices.tsx`.
- `internal/pdpa/pdpa.go` (`Erase`), `anonymiser.go`.
- `internal/org/store.go`, `cmd/vein-api/createorg.go`,
  `internal/trade/digest.go`, `sweep.go`, `internal/notify/notify.go`,
  `internal/notice/subscription.go`, `internal/logging/keys.go`.
- `.github/workflows/ci.yml` (the coverage step) and
  `cmd/vein-api/vein069_qa_acceptance_test.go`, which pins parts of it.

**Conventions:**
- Run Go commands in `src/server` and web commands in `src/web`. The
  database tests need the compose PostgreSQL that `src/server/README.md`
  describes; `testdb.PlantTimeZone` (Task 7) needs its owner to be a
  superuser, as compose's and CI's `vein` is.
- A test that proves an AC carries `AC-63` to `AC-67` in its name, as
  M1's tests do. Tests M1 already had keep their names and only change
  what they expect.
- `go-standards`, `sql-standards` and `typescript-standards` apply (the
  hook injects them). Every log line goes through `internal/logging`,
  with a fixed message and snake_case keys.
- A migration is never edited once merged; its pin is its SHA-256
  (`shasum -a 256 internal/db/migrations/<file>`). Adding a name longer
  than every earlier one makes `gofmt` re-align the whole pins map; the
  diffs below show that where it happens.
- New files are given in full; changed files as diffs that apply with
  `git apply` from the repository root, task after task, on `095eff6`
  (`main` at `bd1329d` plus the six stories). They apply unchanged on
  `8e2e1f4`, the branch's head today, which adds only plan documents.
- `src/web/src/lib/api/schema.ts` is what `pnpm gen:api` writes from
  `openapi.json`; its diffs are given so the tree can be checked, and
  regenerating gives the same file.
- Commit after every task; the subject starts with the ticket id.

**Branch:** the roadmap's branch, which the session assigns (today
`claude/vein-improvements-miyig0`). Never `main`.

**Verification:** every code block was written and run in a throwaway
copy of `095eff6` (Go 1.25.14, PostgreSQL 17 from `compose.yaml`, Node
22.22.0, pnpm 10.28.0), then replayed task by task, from the blocks this
document gives, in a second fresh copy with a database of its own:
- **Red:** each task's Step 1 tests, put on the previous task's tree
  first, fail as its Step 2 shows (quoted from the replay, shortened).
- **Green:** after each task, `gofmt -l .` prints nothing, `go vet ./...`
  passes, and the task's Step 5 commands pass.
- **Whole tree after Task 8:** `go test -count=1 -skip '^TestAC60InstallSh' ./...`
  passes: 27 packages, 9,192 tests and subtests passed, 12 skipped (the
  backup, restore and roles tests, which skip here without PostgreSQL
  17's client tools and run in CI); `go test -race -count=1` passes on
  every package this plan changes; the web's `format:check`, `lint`,
  `typecheck`, `check:api` and `test:json` pass (79 files, 1,163 tests).
  83 passing tests and subtests name AC-63 to AC-67 (AC-63 9, AC-64 21,
  AC-65 20, AC-66 25, AC-67 8).
- **The plan itself:** every block of this document, extracted and
  applied in order (diffs with `git apply`, new files written) to a fresh
  copy of `095eff6`, gives a tree byte-identical to the first copy.
- **CI's step, run as bash** (its `run:` block extracted from `ci.yml`)
  in a scratch root with the repository's 131 real tickets, eight
  stand-ins for this plan's tickets (seven `done`, the last in `qa`), the
  `go test -json` results above (the 12 environment skips removed, as CI
  runs them), the web's real `vitest.json`, and synthetic Playwright and
  `install.sh` results for M1: **today's step exits 2**
  (`ac_coverage: no ticket for this story with id VEIN-901, …`); Task 8's
  step exits 0, M1 `pass 62` on its own done tickets and this story
  `pass 5`, both `Check: PASS`; with AC-67's tests removed it exits 1
  (`Check: FAIL (missing: AC-67)`). Without the stand-ins, today's step
  and Task 1's select the same M1 tickets and both pass.
- **Unverified:** the GitHub Actions run itself; a real LINE push of the
  AC-64 text (the tests read the message `notify` builds); a tz database
  that drops a zone Vein has stored (the tests plant one past the
  trigger); an import refused with `shift_traded` (it deletes through the
  same `roster.Remove` and error map the removal tests cover, but no test
  imports over a traded shift); M1's coverage with real Playwright
  results.

## Decisions

The recommended answers the design assumes; the design gate confirms or
changes them (open questions 1 to 10).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where is a traded shift kept (AC-63)? | **In the database**: a `BEFORE DELETE` trigger on `shifts`, refusing a shift with an `approved` or `reassigned` decision (`shifts_traded`). | One rule for every path that deletes a shift: the removal endpoint, an import's apply (both through `roster.Remove`), the schema owner. A check in `removeShift` alone would miss the import (open question 6). A shift whose only decision is a rejection never changed hands, and is removed as before. |
| D2 | What does the refusal look like? | **409 `shift_traded`**, with Thai and English words in the web. | A conflict with the shift's state, as `shift_overlap` is; the web shows every API code through `errors.<code>`. |
| D3 | How does a notice name a removed shift (AC-64)? | **A snapshot in `notifications.payload`**: cause `roster_changed`, date, code, label and unit, taken before the change or removal. | The shift row is gone when the notice is listed or pushed (its `shift_id` is set NULL). A join cannot recover it; a payload column already exists (0021). |
| D4 | Which cancellations say the roster changed? | **Every one `ShiftsChanged` makes** (`DeclinedShiftChanged`): a change, a removal, an import, a roster sent back to Draft. A holder's own cancellation reads as before. | Each is the Roster Manager changing the roster, not the holder cancelling; the story's wording ("rather than reading as if the holder cancelled") applies to all of them (open question 8). |
| D5 | Which reasons does erasure clear (AC-65)? | **Every free-text reason the person wrote**: their listings', the decline reasons on requests whose rejection they decided, their `trade_decisions`, and `after.reason` in their `listing.released`, `listing.approved`, `listing.rejected` and `shift.reassigned` events. Codes Vein wrote stay. | The story lists `listing.released`; a decider's reason in the other three is the same kind of free text (open question 1). |
| D6 | How does an append-only audit log change? | **One narrow exception**: `audit_events_append_only` lets through only `after.reason` → "(erased)" on those four actions of an **erased** actor, nothing else changed; `vein_app` reaches it only through `erase_audit_reasons`, a reviewed `VOLATILE SECURITY DEFINER` function scoped to the current organisation. | `vein_app` keeps no `UPDATE` on `audit_events`. The trigger refuses everything else, the schema owner included; the guard pins the function and now checks volatility both ways (open question 2). |
| D7 | Erased before 0025? | **No backfill.** | The pilot holds no real staff data yet; a backfill would be a second audit-log exception (open question 9). |
| D8 | How is a time zone checked on write (AC-66)? | **A trigger**, `BEFORE INSERT OR UPDATE OF time_zone ON orgs`, exact names from `pg_timezone_names`; zones already stored are not re-checked. `create-org -time-zone`, default `Asia/Bangkok`, checked first with `roster.Location`. | A `CHECK` cannot read a catalog view. Re-checking stored rows could fail the migration on a live database. Go's and PostgreSQL's tz databases can differ, so both check (open question 3). |
| D9 | How loud is the warning for an unloadable zone? | **The sweep warns each time it has listings of that organisation to expire, and expires them; the digest warns once a day**, by spending the day (local where PostgreSQL knows the zone, else UTC). | The sweep visits an organisation only when a cutoff comes, and its cutoff is an instant, so skipping would strand trades. Without spending the day, the notifier would meet the organisation every 30 seconds, or (before 0027) never (open question 4). |
| D10 | Which job clears expired sign-ins (AC-67)? | **The anonymiser's round**, after it anonymises, under `VEIN_ANONYMISE_INTERVAL` (default 1h); it keeps 24 hours after expiry. | The story asks for "the hourly sweep"; the anonymiser is Vein's hourly job, and both are PDPA storage limits. No new setting (open question 7). |
| D11 | CI | **Each story on its own tickets**: M1 `done`, this story `all` from Task 8. | `ac_coverage.py` refuses another story's ticket (exit 2), so Task 1 must land before this story's first done ticket. |
| D12 | Migration numbers | **0023 to 0028 are this plan's.** | Plans 2 to 4 add none today; one that does takes the next free number when it is delivered (open question 5). |

## File structure

| File | Task | Change |
|---|---|---|
| `.github/workflows/ci.yml` | 1, 8 | the `coverage` function, M1 `done` (1); this story `all` (8) |
| `src/server/cmd/vein-api/vein069_qa_acceptance_test.go` | 1, 8 | the step's new substrings |
| `src/server/internal/db/migrations/0023_keep_traded_shifts.sql` | 2 | new: `shifts_keep_trades` |
| `src/server/internal/db/testdata/migration0015_cases.sql`, `migration0019_cases.sql` | 2 | M1's cases that delete a traded shift |
| `src/server/internal/roster/store.go` | 2 | `ErrTraded` |
| `src/server/internal/httpapi/errors.go`, `rosters.go`, `openapi.json` | 2, 3 | 409 `shift_traded` (2); `rosterChange` (3) |
| `src/server/internal/httpapi/traded_shift_test.go` | 2 | new: `TestAC63…` |
| `src/server/internal/db/migrations/0024_roster_change_notices.sql` | 3 | new: the payload check |
| `src/server/internal/notice/notice.go` | 3 | `Shift`, `RosterChanged`, `RosterChangeOf`; `List` reads the payload |
| `src/server/internal/trade/release.go` | 3 | `closeListing` uses `RosterChanged` |
| `src/server/internal/notify/text.go`, `push.go` | 3 | the LINE words |
| `src/server/internal/httpapi/notices.go` | 3 | `rosterChange` |
| `src/server/internal/{httpapi,notice,notify}/roster_change*_test.go`, `notify/text_internal_test.go` | 3 | new: `TestAC64…` |
| `src/web/src/lib/api/schema.ts` | 2, 3 | `pnpm gen:api` |
| `src/web/src/features/home/Notices.tsx`, `RosterChangeNotice.test.tsx` | 4 | the app's words; new: `AC-64` tests |
| `src/web/src/lib/i18n/{th,en}.json` | 2, 4 | `errors.shift_traded` (2); `notices.rosterChanged` (4) |
| `src/server/internal/db/migrations/0025_erase_audit_reasons.sql` | 5 | new: the trigger's exception, `erase_audit_reasons` |
| `src/server/internal/db/db_test.go` | 5, 7, 8 | `writes`; the definers of 0025, 0027, 0028 |
| `src/server/internal/db/tenant_guard_test.go` | 5 | the guard's volatility cases |
| `src/server/internal/pdpa/pdpa.go` | 5, 8 | `Erase` keeps reasons as "(erased)" (5); package doc (8) |
| `src/server/internal/{pdpa,httpapi}/erase_reasons_test.go`, `pdpa/pdpa_test.go` | 5 | new: `TestAC65…`; AC-61's check |
| `src/server/internal/db/migrations/0026_check_time_zones.sql` | 6 | new: `orgs_time_zone_known` |
| `src/server/internal/org/store.go`, `time_zone_test.go` | 6 | `DefaultTimeZone`, `ErrInvalidTimeZone`, `NewOrg.TimeZone`; new: `TestAC66…` |
| `src/server/cmd/vein-api/createorg.go`, `createorg_test.go`, `main.go` | 6, 8 | `-time-zone` (6); usage words (8) |
| `src/server/internal/db/notice_work_test.go` | 6, 7 | plants its zones past 0026 (6); 0027's expectation (7) |
| `src/server/internal/db/migrations/0027_digest_zone_warning.sql` | 7 | new: `orgs_with_notice_work`'s digest branch |
| `src/server/internal/notice/subscription.go` | 7 | `SpendDigestDay` |
| `src/server/internal/trade/digest.go`, `sweep.go` | 7 | `ZoneError`; the two warnings |
| `src/server/internal/notify/notify.go` | 7 | the digest's warning |
| `src/server/internal/logging/keys.go` | 7 | `Org`, `TimeZone` |
| `src/server/internal/testdb/zone.go` | 7 | new: `PlantTimeZone` |
| `src/server/internal/{trade,notify}/zone_warning_test.go` | 7 | new: `TestAC66…` |
| `src/server/internal/db/migrations/0028_expired_sign_ins.sql` | 8 | new: indexes, `orgs_with_expired_sign_ins` |
| `src/server/internal/pdpa/sign_ins.go`, `anonymiser.go` | 8 | new: `ClearExpiredSignIns`, `SignInOrgs`, `DueOrgs`; the round |
| `src/server/internal/pdpa/sign_ins_test.go`, `cmd/vein-api/sign_ins_test.go` | 8 | new: `TestAC67…` |
| `src/server/internal/db/migration_pins_test.go` | 2, 3, 5–8 | each migration's pin |
| `src/server/README.md` | 2, 5–8 | rosters, rules 5 and 6, create-org, settings rows, layout |
| `src/deploy/README.md`, `src/deploy/vein.env.example` | 1, 5, 8 | CI item 5 (1); What Erase does (5); the anonymiser (8) |
| `.claude/skills/sql-standards/SKILL.md` | 5 | a reviewed definer that writes |

| Task | Ticket title | ACs | Deferred | Depends on |
|---|---|---|---|---|
| 1 | Check AC coverage per story in CI | — (enables 2–8) | — | — |
| 2 | Refuse removing a shift that changed hands | AC-63 | — | 1 |
| 3 | Say the roster changed in a cancellation notice | AC-64 (part) | AC-64 in the app → Task 4 | 2 |
| 4 | Show the roster change in the app's notices | AC-64 | — | 3 |
| 5 | Clear every reason an erased person wrote | AC-65 | — | 3 |
| 6 | Refuse a time zone that is not an IANA zone | AC-66 (part) | AC-66 warnings → Task 7 | 5 |
| 7 | Warn about a time zone the server cannot load | AC-66 | — | 6 |
| 8 | Clear expired sign-ins every hour and check the story in CI | AC-67 | — | 1–7 |

Tasks 2, 3, 5, 6, 7 and 8 each add the next migration, so they land in
this order; Task 4 needs Task 3's API field, and Task 8's whole-story
check needs every other task's tests.

---

## Task 1: Check AC coverage per story in CI

**Delivers:** No AC; an enabler for Tasks 2 to 8, whose done tickets would otherwise fail CI (`ac_coverage.py` exits 2 on a ticket of another story). **Files:** `.github/workflows/ci.yml`, `src/server/cmd/vein-api/vein069_qa_acceptance_test.go`, `src/deploy/README.md`.

- [ ] **Step 1: Write the failing tests**

`TestVEIN069QATheCheckJobRunsEveryContributorCheck` pins substrings of the check job. It now wants the step's `coverage` function call for M1, which keeps today's check (M1's own done tickets).

````diff
diff --git a/src/server/cmd/vein-api/vein069_qa_acceptance_test.go b/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
index 3149398..d6c6841 100644
--- a/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
@@ -137,7 +137,8 @@ func TestVEIN069QATheCheckJobRunsEveryContributorCheck(t *testing.T) {
 		"pnpm test:json",
 		"pnpm build",
 		"pnpm test:e2e",
-		"ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md",
+		`ac_coverage.py --story "$story"`,
+		"coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1",
 		"--check",
 		"src/web/test-results/vitest.json",
 		"src/web/test-results/playwright.json",
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run '^TestVEIN069' ./cmd/vein-api/`

Expected: FAIL: the check job has no `coverage` call. From the replay:

```
--- FAIL: TestVEIN069QATheCheckJobRunsEveryContributorCheck (0.00s)
    vein069_qa_acceptance_test.go:148: VEIN-069/the check job does not run "ac_coverage.py --story \"$story\""
    vein069_qa_acceptance_test.go:148: VEIN-069/the check job does not run "coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1"
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api
```

- [ ] **Step 3: Give the step its coverage function**

The step defines `coverage <done|all> <story>`. `done` selects the story's own done tickets by their front matter (`id:`, `story:`, `status: done`), and fails if there are none; `all` passes no `--ticket`, so `ac_coverage.py` checks every AC of the story. Each call ends `|| status=1`, so one story's failure does not hide another's, and `|| status=$?` stays the Go step's alone, as the test asks.

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
index 11b47aa..18a4a7b 100644
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -1,7 +1,7 @@
 # Every push runs every check the delivery workflow runs by hand: the Go
 # suite with -race on PostgreSQL 17, the web checks, the build, Playwright on
-# the build, and the AC coverage of every done ticket. On main and on a v*
-# tag, a second job builds the release. See src/deploy/README.md, CI.
+# the build, and each story's AC coverage. On main and on a v* tag, a second
+# job builds the release. See src/deploy/README.md, CI.
 name: ci
 
 on:
@@ -116,25 +116,38 @@ jobs:
           pnpm exec playwright install --with-deps chromium
           pnpm test:e2e
 
-      - name: AC coverage of the done tickets
+      - name: AC coverage
         if: ${{ !cancelled() }}
         shell: bash
         run: |
-          # Only the done tickets: the story's later plans have no tests yet.
-          # A ticket is done where its front matter, between the first two
-          # --- lines, says so.
-          finished=$(awk 'FNR == 1 { fm = 0 } /^---[[:space:]]*$/ { fm++; next }
-            fm == 1 && /^status:[[:space:]]*done[[:space:]]*$/ { print FILENAME }' docs/ticket/VEIN-*.md |
-            sed -E 's|.*/(VEIN-[0-9]+)-.*|\1|')
-          if [ -z "$finished" ]; then echo "::error::no done ticket found in docs/ticket"; exit 1; fi
-          set --
-          for id in $finished; do set -- "$@" --ticket "$id"; done
-          python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md \
-            --results "$PWD/test-results/go.json" \
-            --results "$PWD/test-results/install-sh.json" \
-            --results "$PWD/src/web/test-results/vitest.json" \
-            --results "$PWD/src/web/test-results/playwright.json" \
-            --check "$@"
+          # Each story is checked on its own tickets: ac_coverage.py refuses
+          # a ticket of another story. "done" checks the story's done
+          # tickets, while later plans of it have no tests yet; "all" checks
+          # every AC of a story whose plans are all done. A ticket's front
+          # matter, between its first two --- lines, names its story and
+          # says whether it is done.
+          coverage() {
+            local scope=$1 story=$2 ids
+            set --
+            if [ "$scope" = done ]; then
+              ids=$(awk -v story="$story" 'FNR == 1 { fm = 0; id = ""; mine = 0; finished = 0 }
+                /^---[[:space:]]*$/ { if (++fm == 2 && mine && finished) print id; next }
+                fm == 1 && $1 == "id:" { id = $2 }
+                fm == 1 && $1 == "story:" { mine = ($2 == story) }
+                fm == 1 && /^status:[[:space:]]*done[[:space:]]*$/ { finished = 1 }' docs/ticket/VEIN-*.md)
+              if [ -z "$ids" ]; then echo "::error::no done ticket of $story found in docs/ticket"; return 1; fi
+              for id in $ids; do set -- "$@" --ticket "$id"; done
+            fi
+            python3 .claude/scripts/ac_coverage.py --story "$story" \
+              --results "$PWD/test-results/go.json" \
+              --results "$PWD/test-results/install-sh.json" \
+              --results "$PWD/src/web/test-results/vitest.json" \
+              --results "$PWD/src/web/test-results/playwright.json" \
+              --check "$@"
+          }
+          status=0
+          coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
+          exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
         with:
````

- [ ] **Step 4: Document it**

CI's item 5 in `src/deploy/README.md` says what the step now does.

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 0097d69..046f1a3 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -157,10 +157,12 @@ runs by hand:
    `typecheck`, `check:api`, `test:json` and `build`;
 4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
    `playwright install --with-deps`;
-5. `.claude/scripts/ac_coverage.py --check` over every ticket whose front
-   matter says `status: done`: an AC of a done ticket without a passing
-   test, unless the ticket defers it, fails the run, and so does finding
-   no done ticket.
+5. `.claude/scripts/ac_coverage.py --check` for each story, on its own
+   tickets: while a story has plans to come, over its tickets whose front
+   matter says `status: done`, where an AC of a done ticket without a
+   passing test, unless the ticket defers it, fails the run, and so does
+   finding no done ticket; once every plan of it is done, over the whole
+   story, where any AC that does not pass fails the run.
 
 Each run, but a cancelled one, keeps `test-results/` and
 `src/web/test-results/` as the artifact `test-results` for 14 days.
````

- [ ] **Step 5: Run them and see them pass**

Run: `go test -count=1 -run '^TestVEIN069' ./cmd/vein-api/`

Expected: `ok`.

- [ ] **Step 6: Commit**

```bash
git add .github/workflows/ci.yml src/deploy/README.md src/server/cmd/vein-api/vein069_qa_acceptance_test.go
git commit -m "VEIN-NNN ci: check each story's AC coverage on its own tickets"
```

---

## Task 2: Refuse removing a shift that changed hands

**Delivers:** AC-63 in full. **Files:** `src/server/internal/db/migrations/0023_keep_traded_shifts.sql` (new), `migration_pins_test.go`, `testdata/migration0015_cases.sql`, `testdata/migration0019_cases.sql`, `internal/roster/store.go`, `internal/httpapi/{errors,rosters}.go`, `openapi.json`, `traded_shift_test.go` (new), `src/web/src/lib/api/schema.ts`, `src/web/src/lib/i18n/{th,en}.json`, `src/server/README.md`.

- [ ] **Step 1: Write the failing tests**

`TestAC63AShiftTakenInATradeIsNotRemoved` trades Ann's shift to Cat through the API and wants the removal refused with 409 `shift_traded`, and the shift, its decisions, both people's trade counts of the month and the audit log unchanged; still refused after the manager changed its holder, and refused to the schema owner too. `TestAC63AReassignedShiftIsNotRemoved` does the same for an emergency reassignment. `TestAC63AShiftThatNeverChangedHandsIsRemoved` removes a shift never listed, one with an open listing, and one whose only decision is a rejection.

`src/server/internal/httpapi/traded_shift_test.go` (new):

````go
package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// tradeRecord is what removing a traded shift must leave as it was
// (AC-63): the shift, its decisions, the trade quota's counts of the month
// for Ann and Cat, and the organisation's audit log.
type tradeRecord struct {
	shiftThere           bool
	decisions, events    int
	annTrades, catTrades int
}

// record reads shift shiftID's tradeRecord, committed.
func (tr trading) record(t *testing.T, shiftID string) tradeRecord {
	t.Helper()
	ctx := context.Background()
	loc, err := roster.Location(tr.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(tr.month.Year, tr.month.Month, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 1, 0)
	var rec tradeRecord
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM shifts WHERE id = $1)", shiftID).Scan(&rec.shiftThere); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM trade_decisions WHERE shift_id = $1", shiftID).Scan(&rec.decisions); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_events").Scan(&rec.events); err != nil {
			return err
		}
		if rec.annTrades, err = trade.Trades(ctx, tx, tr.ann.ID, from, to, ""); err != nil {
			return err
		}
		rec.catTrades, err = trade.Trades(ctx, tx, tr.cat.ID, from, to, "")
		return err
	})
	return rec
}

// signedInAgain signs person personID in again, as a fresh session, and
// returns the browser.
func (tr trading) signedInAgain(t *testing.T, personID string) *client {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Get(context.Background(), tx, personID)
		return err
	})
	return tr.signedIn(t, p)
}

// AC-63: a Roster Manager cannot remove a shift that changed hands through
// an approved trade; the shift, its decisions, the month's trade counts and
// the audit log stay as they were, even after the manager changed its
// holder.
func TestAC63AShiftTakenInATradeIsNotRemoved(t *testing.T) {
	tr := setUpTrading(t)
	l, cat := tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/approve",
		map[string]string{"requestId": cat.ID}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	if !before.shiftThere || before.decisions != 1 || before.annTrades != 1 || before.catTrades != 1 {
		t.Fatalf("before = %+v, want the shift with one approved trade for Ann and Cat", before)
	}
	t.Run("AC-63/the removal is refused with shift_traded", func(t *testing.T) {
		expectError(t, tr.manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
	})
	t.Run("AC-63/the shift, its decisions, the trade counts and the audit log are unchanged", func(t *testing.T) {
		if after := tr.record(t, tr.annShift.ID); after != before {
			t.Errorf("after = %+v, want %+v", after, before)
		}
	})
	t.Run("AC-63/a shift whose holder the manager changed since is still refused", func(t *testing.T) {
		tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
			map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.morning.ID, "holderId": tr.ann.ID}, http.StatusOK)
		changed := tr.record(t, tr.annShift.ID)
		expectError(t, tr.manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
		if after := tr.record(t, tr.annShift.ID); after != changed || after.decisions != 1 || after.annTrades != 1 {
			t.Errorf("after = %+v, want %+v", after, changed)
		}
	})
	t.Run("AC-63/the database refuses the delete to the schema owner too", func(t *testing.T) {
		_, err := testdb.Admin(t).Exec(context.Background(), "DELETE FROM shifts WHERE id = $1", tr.annShift.ID)
		if !db.ConstraintViolated(err, "shifts_traded") {
			t.Errorf("DELETE as the owner = %v, want the shifts_traded refusal", err)
		}
	})
}

// AC-63: an emergency reassignment counts as changing hands.
func TestAC63AReassignedShiftIsNotRemoved(t *testing.T) {
	tr := setUpTrading(t)
	tr.toCutoff(t)
	// Sessions do not last five weeks: the approver and the manager sign
	// in again.
	paula := tr.signedIn(t, tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver))
	manager := tr.signedInAgain(t, tr.managerID)
	paula.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/reassign",
		map[string]string{"personId": tr.dee.ID, "reason": "Ann is sick"}, http.StatusOK)
	before := tr.record(t, tr.annShift.ID)
	expectError(t, manager.do(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil), http.StatusConflict, "shift_traded")
	if after := tr.record(t, tr.annShift.ID); after != before || after.decisions != 1 {
		t.Errorf("AC-63: after = %+v, want %+v", after, before)
	}
}

// AC-63: a shift that never changed hands is removed as before, a
// rejected request's decision with it.
func TestAC63AShiftThatNeverChangedHandsIsRemoved(t *testing.T) {
	tr := setUpTrading(t)
	l, dee := tr.listed(t, tr.catC, tr.catShift.ID, tr.deeC)
	tr.approver.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/reject",
		map[string]string{"requestId": dee.ID, "reason": "Dee is needed in Surgery"}, http.StatusOK)
	for _, s := range []struct {
		name, id string
	}{{"AC-63/a shift with no decision is removed", tr.annShift.ID}, {"AC-63/a shift whose request was rejected is removed", tr.catShift.ID}} {
		t.Run(s.name, func(t *testing.T) {
			tr.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+s.id, nil, http.StatusNoContent)
			if rec := tr.record(t, s.id); rec.shiftThere || rec.decisions != 0 {
				t.Errorf("after = %+v, want the shift and its decisions gone", rec)
			}
		})
	}
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run '^TestAC63' ./internal/httpapi/`

Expected: FAIL: the removal answers 204 and deletes the traded shift with its decision and its trade counts. From the replay:

```
--- FAIL: TestAC63AShiftTakenInATradeIsNotRemoved (0.61s)
    --- FAIL: …/AC-63/the_removal_is_refused_with_shift_traded (0.01s)
        traded_shift_test.go:85: response = 204 , want 409 with error code "shift_traded"
    --- FAIL: …/AC-63/the_shift,_its_decisions,_the_trade_counts_and_the_audit_log_are_unchanged (0.00s)
        traded_shift_test.go:89: after = {shiftThere:false decisions:0 events:9 annTrades:0 catTrades:0}, want {shiftThere:true decisions:1 events:8 annTrades:1 catTrades:1}
    --- FAIL: …/AC-63/a_shift_whose_holder_the_manager_changed_since_is_still_refused (0.00s)
--- FAIL: TestAC63AReassignedShiftIsNotRemoved (0.41s)
    traded_shift_test.go:120: response = 204 , want 409 with error code "shift_traded"
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi
```

- [ ] **Step 3: Make it pass**

The trigger, its pin, and M1's two migration cases that deleted a traded shift (case 30 of 0015 now allows 0023's trigger; F1 of 0019 deletes the reassignment first). Then the store's error, the API's code and its OpenAPI answer, the regenerated client and the web's words.

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 657907a..90d9ec8 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -16,28 +16,29 @@ import (
 // from the rest with no error. A new migration adds its pin here, from
 // `shasum -a 256 internal/db/migrations/<file>`; a pin never changes.
 var migrationPins = map[string]string{
-	"0001_tenancy.sql":         "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
-	"0002_units.sql":           "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
-	"0003_tracks.sql":          "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
-	"0004_people.sql":          "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
-	"0005_harden_tenancy.sql":  "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
-	"0006_org_slugs.sql":       "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
-	"0007_auth.sql":            "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
-	"0008_audit.sql":           "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
-	"0009_rbac.sql":            "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
-	"0010_line.sql":            "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
-	"0011_staff_id_case.sql":   "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
-	"0012_shift_types.sql":     "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
-	"0013_settings.sql":        "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
-	"0014_setup_steps.sql":     "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
-	"0015_rosters.sql":         "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
-	"0016_notifications.sql":   "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
-	"0017_audit_targets.sql":   "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
-	"0018_rule_settings.sql":   "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
-	"0019_trading.sql":         "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
-	"0020_trade_sweep.sql":     "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
-	"0021_notice_delivery.sql": "1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506",
-	"0022_pdpa.sql":            "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
+	"0001_tenancy.sql":            "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
+	"0002_units.sql":              "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
+	"0003_tracks.sql":             "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
+	"0004_people.sql":             "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
+	"0005_harden_tenancy.sql":     "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
+	"0006_org_slugs.sql":          "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
+	"0007_auth.sql":               "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
+	"0008_audit.sql":              "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
+	"0009_rbac.sql":               "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
+	"0010_line.sql":               "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
+	"0011_staff_id_case.sql":      "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
+	"0012_shift_types.sql":        "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
+	"0013_settings.sql":           "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
+	"0014_setup_steps.sql":        "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
+	"0015_rosters.sql":            "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
+	"0016_notifications.sql":      "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
+	"0017_audit_targets.sql":      "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
+	"0018_rule_settings.sql":      "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
+	"0019_trading.sql":            "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
+	"0020_trade_sweep.sql":        "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
+	"0021_notice_delivery.sql":    "1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506",
+	"0022_pdpa.sql":               "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
+	"0023_keep_traded_shifts.sql": "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0023_keep_traded_shifts.sql` (new):

````sql
-- A shift that changed hands keeps its trade record (AC-63). Deleting a
-- shift deletes its listings, their requests and its decisions with it
-- (0019's cascades), so removing a shift that an approved trade or an
-- emergency reassignment gave to someone would drop the decision that
-- records it and lower its month's trade-quota count (AC-45), which counts
-- approved decisions. shifts_keep_trades refuses that delete, from every
-- role and on every path: a Roster Manager's removal, an import, the
-- schema owner. A shift with no approved or reassigned decision, such as
-- one whose only decision is a rejection, is deleted as before.
--
-- It is a BEFORE row trigger, so it refuses before the cascades run. It
-- reads trade_decisions as the role that deletes: row-level security shows
-- vein_app the decisions of its own organisation, which are the only ones
-- a shift it may delete can have. It is SECURITY INVOKER and pins
-- search_path, as the tenant guard asks of every trigger function.
CREATE FUNCTION shifts_keep_trades() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.trade_decisions d
               WHERE d.org_id = OLD.org_id AND d.shift_id = OLD.id AND d.outcome IN ('approved', 'reassigned')) THEN
        RAISE EXCEPTION 'a shift that changed hands through a trade keeps its record'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'shifts_traded',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN OLD;
END
$$;

CREATE TRIGGER shifts_keep_trades
    BEFORE DELETE ON shifts
    FOR EACH ROW EXECUTE FUNCTION shifts_keep_trades();
````

````diff
diff --git a/src/server/internal/db/testdata/migration0015_cases.sql b/src/server/internal/db/testdata/migration0015_cases.sql
index 8130818..a4bb272 100644
--- a/src/server/internal/db/testdata/migration0015_cases.sql
+++ b/src/server/internal/db/testdata/migration0015_cases.sql
@@ -280,7 +280,7 @@ SELECT pg_temp.ck('29 it is still rostered to Ann', $q$(SELECT holder_id IS NULL
 UPDATE shifts SET holder_id = 'a0150000-0000-4000-8000-000000000041' WHERE id = 'a0150000-0000-4000-8000-000000000071';
 
 SELECT '== F triggers';
-SELECT pg_temp.ck('30 no trigger of its own on rosters or shifts', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid IN ('rosters'::regclass, 'shifts'::regclass) AND NOT tgisinternal)$q$);
+SELECT pg_temp.ck('30 no trigger of its own on rosters or shifts but 0023''s shifts_keep_trades', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid IN ('rosters'::regclass, 'shifts'::regclass) AND NOT tgisinternal AND tgname <> 'shifts_keep_trades')$q$);
 SELECT pg_temp.ck('30 no exclusion constraint on rosters or shifts', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid IN ('rosters'::regclass, 'shifts'::regclass) AND contype='x')$q$);
 SELECT pg_temp.ex('30 publish the empty roster', $q$UPDATE rosters SET status = 'published', published_at = now() WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
 SELECT pg_temp.info('30 (characterise) a published roster goes back to draft', $q$UPDATE rosters SET status = 'draft', published_at = NULL WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
````

````diff
diff --git a/src/server/internal/db/testdata/migration0019_cases.sql b/src/server/internal/db/testdata/migration0019_cases.sql
index 870030b..5d046d2 100644
--- a/src/server/internal/db/testdata/migration0019_cases.sql
+++ b/src/server/internal/db/testdata/migration0019_cases.sql
@@ -444,13 +444,13 @@ INSERT INTO results (r)
 SELECT pg_temp.eq('F1 control: shift 7a05 has 1 listing, 1 request, 1 decision, a notice naming it', 'vein_app', '#0a01',
   $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM trade_requests WHERE listing_id = #8a05)::text
      || ',' || (SELECT count(*) FROM trade_decisions WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea05 AND shift_id = #7a05)::text$q$, '1,1,1,1')
-UNION ALL SELECT pg_temp.eq('F1 deleting shift 7a05 (pending listing, picked request, reassignment) removes them all', 'vein_app', '#0a01',
+UNION ALL SELECT pg_temp.eq('F1 deleting shift 7a05 (pending listing, picked request), its reassignment da05 deleted first since 0023 keeps a traded shift, removes them all', 'vein_app', '#0a01',
   $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM trade_requests WHERE listing_id = #8a05)::text
      || ',' || (SELECT count(*) FROM trade_decisions WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea05 AND shift_id = #7a05)::text$q$, '0,0,0,0',
-  ARRAY[$q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
+  ARRAY[$q$DELETE FROM trade_decisions WHERE org_id = #0a01 AND id = #da05$q$, $q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
 UNION ALL SELECT pg_temp.eq('F1 the notice 7a05 had stays: same org, person and kind, shift_id NULL', 'vein_app', '#0a01',
   $q$SELECT count(*)::text FROM notifications WHERE org_id = #0a01 AND id = #ea05 AND person_id = #4a01 AND kind = 'trade.cancelled' AND shift_id IS NULL$q$, '1',
-  ARRAY[$q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
+  ARRAY[$q$DELETE FROM trade_decisions WHERE org_id = #0a01 AND id = #da05$q$, $q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
 UNION ALL SELECT pg_temp.eq('F2 deleting shift 7a01 removes listings 8a01 and 8a03, request 9a02, decision da01 and nulls notice ea01', 'vein_app', '#0a01',
   $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a01)::text || ',' || (SELECT count(*) FROM trade_requests WHERE id IN (#9a01, #9a02))::text
      || ',' || (SELECT count(*) FROM trade_decisions WHERE id = #da01)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea01 AND shift_id IS NULL)::text$q$, '0,0,0,1',
````

````diff
diff --git a/src/server/internal/httpapi/errors.go b/src/server/internal/httpapi/errors.go
index 3b77c4b..a6c7362 100644
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -116,6 +116,7 @@ var refusals = []refusal{
 	{roster.ErrWrongTrack, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_wrong_track"}},
 	{roster.ErrTypeNotAtUnit, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
 	{roster.ErrOverlap, &apiError{status: http.StatusConflict, code: "shift_overlap"}},
+	{roster.ErrTraded, &apiError{status: http.StatusConflict, code: "shift_traded"}},
 	{roster.ErrNoRoster, errNotFound},
 	{org.ErrInvalidCutoff, &apiError{status: http.StatusUnprocessableEntity, code: "cutoff_invalid",
 		params: map[string]any{"max": org.MaxTradeCutoffHours}}},
````

````diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 04c7a73..112488b 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -735,13 +735,14 @@
         "operationId": "removeShift",
         "x-vein-access": "permitted",
         "x-vein-permission": "roster.manage",
-        "summary": "Remove a shift (AC-14); needs roster.manage at its unit",
+        "summary": "Remove a shift (AC-14); needs roster.manage at its unit. A shift that changed hands through a trade or a reassignment stays (409 shift_traded, AC-63)",
         "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string", "format": "uuid" } }],
         "responses": {
           "204": { "description": "Removed" },
           "401": { "$ref": "#/components/responses/Error" },
           "403": { "$ref": "#/components/responses/Error" },
-          "404": { "$ref": "#/components/responses/Error" }
+          "404": { "$ref": "#/components/responses/Error" },
+          "409": { "$ref": "#/components/responses/Error" }
         }
       }
     },
````

````diff
diff --git a/src/server/internal/httpapi/rosters.go b/src/server/internal/httpapi/rosters.go
index 5b5ed7f..38cf552 100644
--- a/src/server/internal/httpapi/rosters.go
+++ b/src/server/internal/httpapi/rosters.go
@@ -401,7 +401,10 @@ func shiftUnchanged(before roster.Shift, s roster.NewShift) bool {
 }
 
 // removeShift deletes a shift (AC-14). It needs roster.manage at the
-// shift's unit.
+// shift's unit. A shift that changed hands through an approved trade or a
+// reassignment stays, with its decisions, and answers 409 shift_traded
+// (AC-63): the database refuses to delete it (migration 0023), and the
+// listing ShiftsChanged cancelled first rolls back with the rest.
 func removeShift(c *call) (int, any, error) {
 	// As in changeShift, refused before the lock.
 	if err := c.authorizeAnywhere(); err != nil {
````

````diff
diff --git a/src/server/internal/roster/store.go b/src/server/internal/roster/store.go
index c54afd3..672c0bf 100644
--- a/src/server/internal/roster/store.go
+++ b/src/server/internal/roster/store.go
@@ -70,6 +70,10 @@ var (
 	// ErrHolderChanged reports a shift handed from a holder it no longer
 	// has: another change came first.
 	ErrHolderChanged = errors.New("the shift's holder has changed since it was read")
+	// ErrTraded reports a shift that changed hands through an approved
+	// trade or an emergency reassignment, which is never removed, so that
+	// its decisions and its month's trade-quota count stay (AC-63).
+	ErrTraded = errors.New("the shift changed hands through a trade or a reassignment")
 )
 
 // Dates are written with to_char, which, unlike ::text, does not follow
@@ -490,7 +494,9 @@ func overlapWithin(shifts []NewShift) error {
 }
 
 // Remove deletes the shifts ids name. One that is not the organisation's
-// returns an error wrapping db.ErrNotFound, and nothing is deleted.
+// returns an error wrapping db.ErrNotFound, and one that changed hands
+// through an approved trade or a reassignment ErrTraded (migration 0023);
+// either way nothing is deleted.
 func Remove(ctx context.Context, tx pgx.Tx, ids []string) error {
 	for _, id := range ids {
 		if err := db.CheckID(id); err != nil {
@@ -539,6 +545,8 @@ func writeError(err error) error {
 		return fmt.Errorf("roster: %w", db.ErrNotFound)
 	case db.ConstraintViolated(err, "rosters_org_id_fkey"), db.ConstraintViolated(err, "shifts_org_id_fkey"):
 		return fmt.Errorf("organisation: %w", db.ErrNotFound)
+	case db.ConstraintViolated(err, "shifts_traded"):
+		return ErrTraded
 	}
 	return err
 }
````

````diff
diff --git a/src/web/src/lib/api/schema.ts b/src/web/src/lib/api/schema.ts
index 3211f78..0c60285 100644
--- a/src/web/src/lib/api/schema.ts
+++ b/src/web/src/lib/api/schema.ts
@@ -583,7 +583,7 @@ export interface paths {
     /** Change every field of a shift (AC-14): its date in its roster's month, its type, its holder and its minimum rank, the holder's rank when left out (AC-15). Needs roster.manage at the shift's unit (403 forbidden). Checked as addShift checks a new one: a missing or malformed holderId or shiftTypeId, or a malformed minRankId, answers 400 bad_request; a shift, holder or type that does not exist, 404 not_found; an inactive holder, 409 holder_inactive; one who is not a member of the unit, 422 not_member; a type of another track, 422 shift_type_wrong_track, or one that does not apply at the unit, 422 shift_type_not_here; a date outside the roster's month, 422 date_invalid; a minimum rank not of the type's track, 422 rank_not_in_track; and a shift that shares a moment with another of the holder's, in any roster, 409 shift_overlap (AC-13). A change that changes nothing neither counts a revision nor records an audit event. */
     put: operations['changeShift'];
     post?: never;
-    /** Remove a shift (AC-14); needs roster.manage at its unit */
+    /** Remove a shift (AC-14); needs roster.manage at its unit. A shift that changed hands through a trade or a reassignment stays (409 shift_traded, AC-63) */
     delete: operations['removeShift'];
     options?: never;
     head?: never;
@@ -3168,6 +3168,7 @@ export interface operations {
       401: components['responses']['Error'];
       403: components['responses']['Error'];
       404: components['responses']['Error'];
+      409: components['responses']['Error'];
     };
   };
   publishRoster: {
````

````diff
diff --git a/src/web/src/lib/i18n/en.json b/src/web/src/lib/i18n/en.json
index 4442580..39af083 100644
--- a/src/web/src/lib/i18n/en.json
+++ b/src/web/src/lib/i18n/en.json
@@ -350,6 +350,7 @@
     "shift_type_wrong_track": "This shift type is not of the person’s track.",
     "shift_type_not_here": "This shift type does not apply at this unit.",
     "shift_overlap": "This shift overlaps another shift of the same person.",
+    "shift_traded": "This shift changed hands through a trade or a reassignment, so it stays on the roster with its record.",
     "name_required": "Please enter a name.",
     "name_invalid": "The name has a character that cannot be used.",
     "import_invalid": "The list has {{count}} problems, so nothing was imported.",
````

````diff
diff --git a/src/web/src/lib/i18n/th.json b/src/web/src/lib/i18n/th.json
index e72c967..d9a5417 100644
--- a/src/web/src/lib/i18n/th.json
+++ b/src/web/src/lib/i18n/th.json
@@ -348,6 +348,7 @@
     "shift_type_wrong_track": "ประเภทเวรนี้ไม่ใช่ของสายงานของบุคคลนี้",
     "shift_type_not_here": "ประเภทเวรนี้ใช้ที่หน่วยงานนี้ไม่ได้",
     "shift_overlap": "เวรนี้ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน",
+    "shift_traded": "เวรนี้เปลี่ยนมือแล้วจากการแลกเวรหรือการมอบหมายใหม่ จึงลบออกจากตารางไม่ได้ เพื่อเก็บประวัติไว้",
     "name_required": "โปรดใส่ชื่อ",
     "name_invalid": "ชื่อมีอักขระที่ใช้ไม่ได้",
     "import_invalid": "รายชื่อมีปัญหา {{count}} รายการ จึงยังไม่ได้นำเข้า",
````

- [ ] **Step 4: Document it**

`src/server/README.md`, where rosters are edited.

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 4ae3907..27f9e18 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -188,8 +188,11 @@ the import previews what it would add, remove and keep, the problems of the
 rows and cells it leaves out, whose shifts stay as they are, and the traded
 shifts and vacancies it never changes; applying it needs the preview's
 `revision` and `planFingerprint`, and answers 409 `roster_stale` when the
-roster or the plan has changed since. They edit single shifts and publish
-the Draft (`POST /api/v1/rosters/{id}/publish`). Each active member of the
+roster or the plan has changed since. A shift that changed hands through an
+approved trade or an emergency reassignment is never removed, by hand or by
+an import: the database keeps it with its decisions (migration 0023), and
+the API answers 409 `shift_traded` (AC-63). They edit single shifts and
+publish the Draft (`POST /api/v1/rosters/{id}/publish`). Each active member of the
 unit then gets an in-app notice (`GET /api/v1/notifications`, the unread
 first, then the newest, 50 at most, and the unread count;
 `POST /api/v1/notifications/read` marks up to 50 read). A person may opt
````

- [ ] **Step 5: Run them and see them pass**

Run: `gofmt -l .` (prints nothing), `go vet ./...`, `go test -count=1 ./internal/httpapi/ ./internal/db/ ./internal/roster/ ./internal/rosterimport/`, then in `src/web` `pnpm check:api`.

Expected: `ok` for each package; `check:api` prints nothing.

- [ ] **Step 6: Commit**

```bash
git add src/server src/web/src/lib
git commit -m "VEIN-NNN feat(roster): keep a shift that changed hands, with its trade record"
```

---

## Task 3: Say the roster changed in a cancellation notice

**Delivers:** AC-64 on the server: the notice in the API and on LINE. **Defers** the app's words to Task 4. **Files:** `src/server/internal/db/migrations/0024_roster_change_notices.sql` (new), `migration_pins_test.go`, `internal/notice/notice.go`, `internal/trade/release.go`, `internal/notify/{text,push}.go`, `internal/httpapi/notices.go`, `openapi.json`, the four tests, `src/web/src/lib/api/schema.ts`.

- [ ] **Step 1: Write the failing tests**

`TestAC64RemovingAListedShiftSaysTheRosterChanged` removes a listed shift with a picked request and wants the holder, the requester and the approver each to get `rosterChange` with the date, `ช`, `Morning` and `Ward 5A`, and no `shiftId`. `TestAC64ChangingAListedShiftSaysTheRosterChanged` changes one: the requester's notice keeps `shiftId` and names the shift as it was; a holder's own cancellation has no `rosterChange`. `TestAC64ARosterChangeNoticeKeepsTheShift` checks the store, the payload surviving the delete, and the database refusing three bad payloads. The LINE tests want the Thai text with no link for a removed shift, and a link for a changed one.

`src/server/internal/httpapi/roster_change_notice_test.go` (new):

````go
package httpapi

import (
	"net/http"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
)

// newestCancellation returns the newest trade.cancelled notice c's person
// has, all of them unread.
func newestCancellation(t *testing.T, c *client) (noticeBody, bool) {
	t.Helper()
	got := decodeBody[noticesBody](t, c.mustDo(http.MethodGet, "/api/v1/notifications", nil, http.StatusOK))
	for _, n := range got.Notices {
		if n.Kind == notice.KindTradeCancelled {
			return n, true
		}
	}
	return noticeBody{}, false
}

// AC-64: removing a shift with an active listing tells everyone involved
// that the roster changed, naming the shift's date and shift type, though
// the shift is gone.
func TestAC64RemovingAListedShiftSaysTheRosterChanged(t *testing.T) {
	tr := setUpTrading(t)
	tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.manager.mustDo(http.MethodDelete, "/api/v1/shifts/"+tr.annShift.ID, nil, http.StatusNoContent)
	want := noticeShiftBody{Date: tr.annShift.Date, Code: "ช", Label: "Morning", UnitName: "Ward 5A"}
	for _, p := range []struct {
		name string
		c    *client
	}{{"the holder", tr.annC}, {"the picked requester", tr.catC}, {"the approver", tr.approver}} {
		t.Run("AC-64/"+p.name+" is told the roster changed, with the shift's date and type", func(t *testing.T) {
			n, ok := newestCancellation(t, p.c)
			if !ok || n.RosterChange == nil || *n.RosterChange != want || n.ShiftID != "" {
				t.Errorf("notice = %+v, %v; want a removed shift's rosterChange %+v", n, ok, want)
			}
		})
	}
}

// AC-64: changing a listed shift tells everyone involved that the roster
// changed, naming the shift as it was before the change, and still leads
// to it; a holder's own cancellation reads as before.
func TestAC64ChangingAListedShiftSaysTheRosterChanged(t *testing.T) {
	tr := setUpTrading(t)
	tr.listed(t, tr.annC, tr.annShift.ID, tr.catC)
	tr.manager.mustDo(http.MethodPut, "/api/v1/shifts/"+tr.annShift.ID,
		map[string]string{"date": tr.annShift.Date, "shiftTypeId": tr.night.ID, "holderId": tr.ann.ID}, http.StatusOK)
	t.Run("AC-64/the requester is told the roster changed, with the shift as it was", func(t *testing.T) {
		n, ok := newestCancellation(t, tr.catC)
		want := noticeShiftBody{Date: tr.annShift.Date, Code: "ช", Label: "Morning", UnitName: "Ward 5A"}
		if !ok || n.RosterChange == nil || *n.RosterChange != want || n.ShiftID != tr.annShift.ID {
			t.Errorf("notice = %+v, %v; want rosterChange %+v and the shift", n, ok, want)
		}
	})
	t.Run("AC-64/a holder's own cancellation has no roster change", func(t *testing.T) {
		l := decodeBody[listingBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.catShift.ID+"/release",
			map[string]any{}, http.StatusCreated))
		tr.deeC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/requests", nil, http.StatusCreated)
		tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+l.ID+"/cancel", nil, http.StatusOK)
		if n, ok := newestCancellation(t, tr.deeC); !ok || n.RosterChange != nil || n.ShiftID != tr.catShift.ID {
			t.Errorf("notice = %+v, %v; want a plain cancellation of Cat's shift", n, ok)
		}
	})
}
````

`src/server/internal/notice/roster_change_test.go` (new):

````go
package notice_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: RosterChanged tells each active person that the roster changed,
// and the notice keeps the shift's date and shift type after the shift is
// removed; the database accepts no other payload on a cancellation.
func TestAC64ARosterChangeNoticeKeepsTheShift(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		told, err := notice.RosterChanged(ctx, tx, shift, []string{f.ann.ID, f.ben.ID, f.cat.ID})
		if err != nil || told != 2 {
			t.Fatalf("RosterChanged = %d, %v; want Ann and Ben told, not Cat, who is switched off", told, err)
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeCancelled, shift, []string{f.ben.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM shifts WHERE id = $1", shift); err != nil {
			t.Fatal(err)
		}
		t.Run("AC-64/the notice names the removed shift's date and shift type", func(t *testing.T) {
			list, _, err := notice.List(ctx, tx, f.ann.ID)
			if err != nil || len(list) != 1 {
				t.Fatal(list, err)
			}
			want := notice.Shift{Date: f.roster.Month.Date(1), Code: "ช", Label: "ช", Unit: "Ward 5A"}
			if n := list[0]; n.Kind != notice.KindTradeCancelled || n.ShiftID != "" || n.RosterChange == nil || *n.RosterChange != want {
				t.Errorf("notice = %+v, want a cancellation keeping %+v", n, want)
			}
		})
		t.Run("AC-64/a plain cancellation has no roster change", func(t *testing.T) {
			list, _, err := notice.List(ctx, tx, f.ben.ID)
			if err != nil || len(list) != 2 {
				t.Fatal(list, err)
			}
			if changed := (list[0].RosterChange != nil) != (list[1].RosterChange != nil); !changed {
				t.Errorf("notices = %+v, want one roster change and one plain cancellation", list)
			}
		})
		return nil
	})
	for _, c := range []struct{ name, kind, payload string }{
		{"a cancellation whose payload is not a roster change", "trade.cancelled", `{"cause": "other", "date": "2026-11-01", "code": "ช", "label": "ช", "unit": "Ward 5A"}`},
		{"a roster change without the shift", "trade.cancelled", `{"cause": "roster_changed"}`},
		{"a payload on another kind", "trade.expired", `{"cause": "roster_changed", "date": "2026-11-01", "code": "ช", "label": "ช", "unit": "Ward 5A"}`},
	} {
		t.Run("AC-64/the database refuses "+c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO notifications (person_id, kind, payload, push_state) VALUES ($1, $2, $3, 'none')`,
					f.ann.ID, c.kind, c.payload)
				return err
			})
			if !testdb.Violated(err, "23514", "notifications_payload_check") {
				t.Errorf("err = %v, want notifications_payload_check", err)
			}
		})
	}
}
````

`src/server/internal/notify/roster_change_test.go` (new):

````go
package notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line/linetest"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: the LINE message of a listing that a shift's removal cancelled
// names the shift's date and shift type, and says the roster changed,
// though the shift is gone by the time it is pushed.
func TestAC64TheLINEMessageOfARemovedShiftSaysTheRosterChanged(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, true)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if _, err := notice.RosterChanged(ctx, tx, f.shift, []string{f.ann.ID, f.cat.ID}); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM shifts WHERE id = $1", f.shift)
		return err
	})
	m := &linetest.Messenger{}
	f.push(t, m, time.Now())
	want := "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร ช 12 พ.ย. 2569 Ward 5A (Morning)"
	for _, p := range []string{f.ann.ID, f.cat.ID} {
		if got := m.To(f.lineOf[p]); len(got) != 1 || got[0].Text != want {
			t.Errorf("AC-64: messages to %s = %+v, want %q", p, got, want)
		}
	}
}
````

````diff
diff --git a/src/server/internal/notify/text_internal_test.go b/src/server/internal/notify/text_internal_test.go
index d3438ca..4344820 100644
--- a/src/server/internal/notify/text_internal_test.go
+++ b/src/server/internal/notify/text_internal_test.go
@@ -44,3 +44,26 @@ func TestAC47EveryKindLINECarriesHasWords(t *testing.T) {
 		}
 	})
 }
+
+// AC-64: a listing a roster change cancelled names the shift as it was,
+// its date and shift type, and says the roster changed; a removed shift's
+// message has no link, a changed one's leads to it.
+func TestAC64ARosterChangeSaysSo(t *testing.T) {
+	was := &notice.Shift{Date: "2026-11-12", Code: "ช", Label: "Morning", Unit: "Ward 5A"}
+	for _, c := range []struct {
+		name, lang, shiftID, want string
+	}{
+		{"a removed shift, in Thai", "th", "", "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร ช 12 พ.ย. 2569 Ward 5A (Morning)"},
+		{"a removed shift, in English", "en", "", "The roster changed, so the listing of ช 12 Nov 2026 Ward 5A (Morning) was cancelled."},
+		{"a changed shift leads to it", "en", "s1",
+			"The roster changed, so the listing of ช 12 Nov 2026 Ward 5A (Morning) was cancelled.\nhttps://h.vein.test/shifts/detail?id=s1"},
+	} {
+		t.Run("AC-64/"+c.name, func(t *testing.T) {
+			text, ok := messageText(notice.KindTradeCancelled, c.lang, about{ShiftID: c.shiftID, RosterChange: was},
+				"https://h.vein.test")
+			if !ok || text != c.want {
+				t.Errorf("text = %q, %v; want %q", text, ok, c.want)
+			}
+		})
+	}
+}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC64' ./internal/httpapi/ ./internal/notice/ ./internal/notify/`

Expected: FAIL: the packages do not build (`notice.RosterChanged`, `notice.Shift`, `noticeShiftBody` are undefined). From the replay:

```
internal/notice/roster_change_test.go:22:23: undefined: notice.RosterChanged
internal/notice/roster_change_test.go:37:19: undefined: notice.Shift
internal/notify/text_internal_test.go:52:17: undefined: notice.Shift
internal/httpapi/roster_change_notice_test.go:30:10: undefined: noticeShiftBody
internal/httpapi/roster_change_notice_test.go:37:16: n.RosterChange undefined (type noticeBody has no field or method RosterChange)
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi [build failed]
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/notice [build failed]
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/notify [build failed]
```

- [ ] **Step 3: Make it pass**

Migration 0024 replaces `notifications_payload_check` (`NOT VALID`, then `VALIDATE`). `notice.RosterChanged` inserts the notices with the snapshot; `notice.RosterChangeOf` reads it back, and returns nil for any other payload so one odd row breaks no list or push. `closeListing` calls `RosterChanged` when `ShiftsChanged` cancels. The pins map re-aligns: `0024_roster_change_notices.sql` is the longest name yet.

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 90d9ec8..5fa34db 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -16,29 +16,30 @@ import (
 // from the rest with no error. A new migration adds its pin here, from
 // `shasum -a 256 internal/db/migrations/<file>`; a pin never changes.
 var migrationPins = map[string]string{
-	"0001_tenancy.sql":            "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
-	"0002_units.sql":              "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
-	"0003_tracks.sql":             "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
-	"0004_people.sql":             "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
-	"0005_harden_tenancy.sql":     "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
-	"0006_org_slugs.sql":          "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
-	"0007_auth.sql":               "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
-	"0008_audit.sql":              "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
-	"0009_rbac.sql":               "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
-	"0010_line.sql":               "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
-	"0011_staff_id_case.sql":      "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
-	"0012_shift_types.sql":        "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
-	"0013_settings.sql":           "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
-	"0014_setup_steps.sql":        "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
-	"0015_rosters.sql":            "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
-	"0016_notifications.sql":      "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
-	"0017_audit_targets.sql":      "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
-	"0018_rule_settings.sql":      "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
-	"0019_trading.sql":            "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
-	"0020_trade_sweep.sql":        "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
-	"0021_notice_delivery.sql":    "1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506",
-	"0022_pdpa.sql":               "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
-	"0023_keep_traded_shifts.sql": "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
+	"0001_tenancy.sql":               "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
+	"0002_units.sql":                 "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
+	"0003_tracks.sql":                "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
+	"0004_people.sql":                "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
+	"0005_harden_tenancy.sql":        "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
+	"0006_org_slugs.sql":             "b7d321a4c4b88c6f89a61a0d4c50b7b89801b66449e20cab0edb6ccd7a42e801",
+	"0007_auth.sql":                  "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
+	"0008_audit.sql":                 "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
+	"0009_rbac.sql":                  "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
+	"0010_line.sql":                  "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
+	"0011_staff_id_case.sql":         "6607f5c027dafbafd03b7533ddfbaa88d05508cb92f65dbf4e91a41206eb5812",
+	"0012_shift_types.sql":           "573f0b5d4ebdca2d7b3a42b73434205509352ee8dc4c405ebb2e865a801510e3",
+	"0013_settings.sql":              "6232d6f53d191326f94378134aae7c6bb12bfe4520f35b71f5d34cf9123d15cb",
+	"0014_setup_steps.sql":           "90633fb3b16d3989ba9aa1c65c7c28bbb689e4187805d29a6a6f9c6bc1c4cb21",
+	"0015_rosters.sql":               "a9cf457916a8cd9438ed56e486098e04a4919eb1298eee361cf8512b239bba2a",
+	"0016_notifications.sql":         "09e37d57773d63fb5c4e3b3c73830efc68bbf32452bcbb1f062e5bfed5883c8d",
+	"0017_audit_targets.sql":         "604bebd3ee5c53866c93862d0ec59561ff9d783a8b5904bace6d2a6a387d5be7",
+	"0018_rule_settings.sql":         "99c201980f2c4cebc080283623ca4258ecc9bef6da370acd02f56d326ddc144d",
+	"0019_trading.sql":               "a3ed0f12cfc3cd2c97f5e0cc2739c31772c61c1c48e328669c879b88cd810b14",
+	"0020_trade_sweep.sql":           "1d5eb6708e82c75ba7c72d00ddf15e5327225390361396540e51ac3e94a0365d",
+	"0021_notice_delivery.sql":       "1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506",
+	"0022_pdpa.sql":                  "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
+	"0023_keep_traded_shifts.sql":    "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
+	"0024_roster_change_notices.sql": "905248ce8c81d4ea3ed8ef662e7aaabaa49a4a7b7e3b79f76ac4ba3ca5f86e29",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0024_roster_change_notices.sql` (new):

````sql
-- A listing that a Roster Manager's change or removal of its shift
-- cancelled tells everyone involved that the roster changed, and names the
-- shift as it was (AC-64): its date, its shift type's code and label, and
-- its unit. A removed shift is gone by the time the app lists the notice
-- or the notifier pushes it (0019 sets shift_id to NULL), so the notice
-- keeps those as its payload, a JSON object with cause roster_changed.
-- A holder's own cancellation has no payload, and reads as before.
--
-- notifications_payload_check (0021) let only a digest have a payload; it
-- now lets a trade.cancelled notice have this one. It is added NOT VALID
-- and validated once the table is altered, as 0021's checks are: every
-- existing trade.cancelled notice has no payload, so nothing is refused.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_payload_check,
    ADD CONSTRAINT notifications_payload_check CHECK (CASE kind
        WHEN 'digest.daily' THEN payload IS NOT NULL AND jsonb_typeof(payload) = 'object'
        WHEN 'trade.cancelled' THEN payload IS NULL OR (jsonb_typeof(payload) = 'object'
            AND payload @> '{"cause": "roster_changed"}' AND payload ?& ARRAY['date', 'code', 'label', 'unit'])
        ELSE payload IS NULL
    END) NOT VALID;

ALTER TABLE notifications VALIDATE CONSTRAINT notifications_payload_check;
````

````diff
diff --git a/src/server/internal/httpapi/notices.go b/src/server/internal/httpapi/notices.go
index f867fc1..a7f0e4f 100644
--- a/src/server/internal/httpapi/notices.go
+++ b/src/server/internal/httpapi/notices.go
@@ -19,6 +19,10 @@ type noticeBody struct {
 	// ShiftID is the shift a trade notice is about; absent once the shift
 	// is removed (AC-17).
 	ShiftID string `json:"shiftId,omitempty"`
+	// RosterChange is, for a listing cancelled because a Roster Manager
+	// changed or removed its shift, the shift as it was (AC-64); absent
+	// for every other notice.
+	RosterChange *noticeShiftBody `json:"rosterChange,omitempty"`
 	// Count is how many listings a digest names (AC-49); absent for other
 	// kinds.
 	Count int `json:"count,omitempty"`
@@ -33,6 +37,15 @@ type noticeRosterBody struct {
 	Month    string `json:"month"`
 }
 
+// noticeShiftBody is a shift as a notice kept it: its local date,
+// YYYY-MM-DD, its shift type's code and label, and its unit's name.
+type noticeShiftBody struct {
+	Date     string `json:"date"`
+	Code     string `json:"code"`
+	Label    string `json:"label"`
+	UnitName string `json:"unitName"`
+}
+
 // noticesBody is notice.MaxListed of the caller's notices, unread first,
 // then newest first, and how many of theirs are unread.
 type noticesBody struct {
@@ -65,6 +78,9 @@ func listNotices(c *call) (int, any, error) {
 			u, _ := tree.Unit(n.UnitID)
 			nb.Roster = &noticeRosterBody{ID: n.RosterID, UnitID: n.UnitID, UnitName: u.Name, Month: n.Month}
 		}
+		if c := n.RosterChange; c != nil {
+			nb.RosterChange = &noticeShiftBody{Date: c.Date, Code: c.Code, Label: c.Label, UnitName: c.Unit}
+		}
 		b.Notices = append(b.Notices, nb)
 	}
 	return http.StatusOK, b, nil
````

````diff
diff --git a/src/server/internal/httpapi/openapi.json b/src/server/internal/httpapi/openapi.json
index 112488b..393636a 100644
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -2003,6 +2003,17 @@
             }
           },
           "shiftId": { "type": "string", "format": "uuid", "description": "The shift a trade notice is about; absent once the shift is removed" },
+          "rosterChange": {
+            "type": "object",
+            "description": "For a trade.cancelled notice whose listing a Roster Manager's change or removal of the shift cancelled, the shift as it was (AC-64); absent for every other notice",
+            "required": ["date", "code", "label", "unitName"],
+            "properties": {
+              "date": { "type": "string", "format": "date" },
+              "code": { "type": "string" },
+              "label": { "type": "string" },
+              "unitName": { "type": "string" }
+            }
+          },
           "count": { "type": "integer", "minimum": 1, "description": "How many listings a digest names (AC-49); absent for other kinds" }
         }
       },
````

````diff
diff --git a/src/server/internal/notice/notice.go b/src/server/internal/notice/notice.go
index e8df845..6083aec 100644
--- a/src/server/internal/notice/notice.go
+++ b/src/server/internal/notice/notice.go
@@ -123,6 +123,10 @@ type Notice struct {
 	// ShiftID is the shift a notice about a trade is about; empty once the
 	// shift is deleted.
 	ShiftID string
+	// RosterChange is, for a listing that a Roster Manager's change or
+	// removal of its shift cancelled, the shift as it was then (AC-64);
+	// nil for every other notice.
+	RosterChange *Shift
 	// Count is how many listings a digest names; 0 for other kinds.
 	Count     int
 	CreatedAt time.Time
@@ -130,6 +134,16 @@ type Notice struct {
 	ReadAt time.Time
 }
 
+// Shift is a shift as a notice keeps it, for when the shift has changed or
+// is gone: its date, YYYY-MM-DD, its shift type's code and label, and its
+// unit's name.
+type Shift struct {
+	Date  string `json:"date"`
+	Code  string `json:"code"`
+	Label string `json:"label"`
+	Unit  string `json:"unit"`
+}
+
 // MaxListed is the most notices List returns, and the most MarkRead's
 // callers take at once.
 const MaxListed = 50
@@ -181,6 +195,72 @@ func About(ctx context.Context, tx pgx.Tx, kind Kind, shiftID string, personIDs
 	return int(tag.RowsAffected()), nil
 }
 
+// CauseRosterChanged is the cause a trade.cancelled notice's payload names
+// when a Roster Manager's change or removal of the shift cancelled the
+// listing (migration 0024).
+const CauseRosterChanged = "roster_changed"
+
+// RosterChanged tells each active person of personIDs, once, that the
+// listing of shift shiftID was cancelled because a Roster Manager changed
+// or removed the shift (AC-64), and returns how many it told. The notice
+// is a trade.cancelled one that keeps the shift as it is now, since the
+// change that follows, or the removal, would otherwise leave it naming a
+// different shift, or none. A shift or person that is not the
+// organisation's tells no one; an ID that is not a UUID returns an error
+// wrapping db.ErrNotFound.
+func RosterChanged(ctx context.Context, tx pgx.Tx, shiftID string, personIDs []string) (int, error) {
+	if err := db.CheckID(shiftID); err != nil {
+		return 0, fmt.Errorf("notify roster changed: %w", err)
+	}
+	for _, id := range personIDs {
+		if err := db.CheckID(id); err != nil {
+			return 0, fmt.Errorf("notify roster changed: person: %w", err)
+		}
+	}
+	if len(personIDs) == 0 {
+		return 0, nil
+	}
+	tag, err := tx.Exec(ctx, `
+		INSERT INTO notifications (person_id, kind, shift_id, payload, push_state)
+		SELECT p.id, $2, s.id,
+		       jsonb_build_object('cause', $5::text, 'date', s.shift_date::text, 'code', t.code, 'label', t.label,
+		                          'unit', u.name),
+		       $4
+		FROM persons p
+		JOIN shifts s ON s.org_id = p.org_id AND s.id = $1
+		JOIN shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
+		JOIN units u ON u.org_id = s.org_id AND u.id = s.unit_id
+		WHERE p.id = ANY ($3::uuid[]) AND p.active`,
+		shiftID, string(KindTradeCancelled), personIDs, pushState(KindTradeCancelled), CauseRosterChanged)
+	if err != nil {
+		return 0, fmt.Errorf("notify roster changed: %w", err)
+	}
+	return int(tag.RowsAffected()), nil
+}
+
+// rosterChangePayload is a trade.cancelled notice's payload (migration
+// 0024).
+type rosterChangePayload struct {
+	Cause string `json:"cause"`
+	Shift
+}
+
+// RosterChangeOf returns the shift a trade.cancelled notice's payload
+// keeps, or nil for a notice of another kind, or with no payload. A
+// payload that does not read as a roster change, which only a hand-written
+// row can have (migration 0024), also returns nil, so that the notice
+// reads as a plain cancellation rather than hide every other notice.
+func RosterChangeOf(kind Kind, payload []byte) *Shift {
+	if kind != KindTradeCancelled || len(payload) == 0 {
+		return nil
+	}
+	var p rosterChangePayload
+	if json.Unmarshal(payload, &p) != nil || p.Cause != CauseRosterChanged {
+		return nil
+	}
+	return &p.Shift
+}
+
 // MaxDigested is the most listings one digest names; Digest counts the
 // rest.
 const MaxDigested = 10
@@ -270,7 +350,7 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	rows, err := tx.Query(ctx, `
 		SELECT n.id::text, n.kind, coalesce(n.roster_id::text, ''), coalesce(r.unit_id::text, ''),
 		       coalesce(to_char(r.month, 'YYYY-MM'), ''), coalesce(n.shift_id::text, ''),
-		       coalesce((n.payload->>'total')::int, 0), n.created_at, n.read_at
+		       coalesce((n.payload->>'total')::int, 0), n.payload, n.created_at, n.read_at
 		FROM notifications n
 		LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id
 		WHERE n.person_id = $1
@@ -281,12 +361,17 @@ func List(ctx context.Context, tx pgx.Tx, personID string) (list []Notice, unrea
 	}
 	list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
 		var n Notice
+		var payload []byte
 		var read *time.Time
-		err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.Count, &n.CreatedAt, &read)
+		if err := row.Scan(&n.ID, &n.Kind, &n.RosterID, &n.UnitID, &n.Month, &n.ShiftID, &n.Count, &payload,
+			&n.CreatedAt, &read); err != nil {
+			return n, err
+		}
 		if read != nil {
 			n.ReadAt = *read
 		}
-		return n, err
+		n.RosterChange = RosterChangeOf(n.Kind, payload)
+		return n, nil
 	})
 	if err != nil {
 		return nil, 0, fmt.Errorf("list notices: %w", err)
````

````diff
diff --git a/src/server/internal/notify/push.go b/src/server/internal/notify/push.go
index 88f6658..f66aaef 100644
--- a/src/server/internal/notify/push.go
+++ b/src/server/internal/notify/push.go
@@ -313,6 +313,7 @@ func messages(ctx context.Context, tx pgx.Tx, ids []string, lang, appURL string)
 	jobs := make([]job, 0, len(read))
 	for _, r := range read {
 		r.a.Shift = label(r.shift, lang)
+		r.a.RosterChange = notice.RosterChangeOf(r.kind, r.payload)
 		if r.kind == notice.KindDigest {
 			if r.a.Digest, r.a.Total, err = digestShifts(ctx, tx, r.payload, lang); err != nil {
 				return nil, err
````

````diff
diff --git a/src/server/internal/notify/text.go b/src/server/internal/notify/text.go
index 0a694e6..a2318f0 100644
--- a/src/server/internal/notify/text.go
+++ b/src/server/internal/notify/text.go
@@ -15,6 +15,9 @@ type about struct {
 	ShiftID string
 	// Shift names the shift: its code, date and unit, as Label gives it.
 	Shift string
+	// RosterChange is the shift as it was when a Roster Manager's change
+	// or removal of it cancelled its listing (AC-64); nil otherwise.
+	RosterChange *notice.Shift
 	// UnitID, UnitName and Month, YYYY-MM, are a roster notice's.
 	UnitID, UnitName, Month string
 	// Reason is why the reader's request was rejected; empty for anyone
@@ -78,6 +81,13 @@ var (
 	digestWords = map[string]string{"th": "เวรว่างใหม่ที่คุณรับได้ %d เวร", "en": "%d new open shifts you can book"}
 	moreWords   = map[string]string{"th": "และอีก %d เวร", "en": "and %d more"}
 	shiftGone   = map[string]string{"th": "เวรที่ถูกลบแล้ว", "en": "a removed shift"}
+	// rosterChangedWords are a cancellation's words when the roster
+	// changed (AC-64): %[1]s is the shift as it was, as label names it,
+	// and %[2]s its shift type's label.
+	rosterChangedWords = map[string]string{
+		"th": "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร %[1]s (%[2]s)",
+		"en": "The roster changed, so the listing of %[1]s (%[2]s) was cancelled.",
+	}
 )
 
 // messageText returns the message of a notice of kind k about a, in lang, th or
@@ -101,6 +111,15 @@ func messageText(k notice.Kind, lang string, a about, appURL string) (string, bo
 	if !ok {
 		return "", false
 	}
+	if k == notice.KindTradeCancelled && a.RosterChange != nil {
+		c := a.RosterChange
+		text := fmt.Sprintf(rosterChangedWords[lang], label(shiftParts{Code: c.Code, Date: c.Date, Unit: c.Unit}, lang), c.Label)
+		if a.ShiftID == "" {
+			// The shift was removed: there is no vein detail to lead to.
+			return text, true
+		}
+		return text + "\n" + veinLink(appURL, a.ShiftID), true
+	}
 	if a.ShiftID == "" {
 		// The shift was removed (AC-17); the message still says what happened.
 		return fmt.Sprintf(w, shiftGone[lang]), true
````

````diff
diff --git a/src/server/internal/trade/release.go b/src/server/internal/trade/release.go
index eab7828..81122cb 100644
--- a/src/server/internal/trade/release.go
+++ b/src/server/internal/trade/release.go
@@ -294,8 +294,9 @@ func Cancel(ctx context.Context, tx pgx.Tx, holderID, listingID string, now time
 
 // closeListing moves listing l, of shift s, to the state event e leads
 // to, cancelled or expired; declines its live requests with declineReason;
-// tells everyone involved but the actor and leftOut; and records listing.<state> as
-// actor did it, with declineReason. A listing no longer active, or no
+// tells everyone involved but the actor and leftOut, that the roster
+// changed when declineReason is DeclinedShiftChanged (AC-64); and records
+// listing.<state> as actor did it, with declineReason. A listing no longer active, or no
 // longer in the state l was read in, returns ErrAlreadyDecided and changes
 // nothing, so a caller that read l without lock cannot undo what another
 // action did since (AC-52). Requests are declined only with a reason: an
@@ -339,7 +340,15 @@ func closeListing(ctx context.Context, tx pgx.Tx, actor audit.Actor, l Listing,
 	for _, id := range leftOut {
 		involved = without(involved, id)
 	}
-	if _, err := notice.About(ctx, tx, kind, s.ID, involved); err != nil {
+	if kind == notice.KindTradeCancelled && declineReason == DeclinedShiftChanged {
+		// A Roster Manager changed or removed the shift (AC-17): the
+		// notice says the roster changed and keeps the shift as it is now,
+		// before the change, or the removal, that follows (AC-64).
+		_, err = notice.RosterChanged(ctx, tx, s.ID, involved)
+	} else {
+		_, err = notice.About(ctx, tx, kind, s.ID, involved)
+	}
+	if err != nil {
 		return Listing{}, err
 	}
 	err = record(ctx, tx, actor, "listing."+string(to), s, map[string]string{"listingId": l.ID, "state": string(before)},
````

````diff
diff --git a/src/web/src/lib/api/schema.ts b/src/web/src/lib/api/schema.ts
index 0c60285..03e754e 100644
--- a/src/web/src/lib/api/schema.ts
+++ b/src/web/src/lib/api/schema.ts
@@ -1796,6 +1796,14 @@ export interface components {
        * @description The shift a trade notice is about; absent once the shift is removed
        */
       shiftId?: string;
+      /** @description For a trade.cancelled notice whose listing a Roster Manager's change or removal of the shift cancelled, the shift as it was (AC-64); absent for every other notice */
+      rosterChange?: {
+        /** Format: date */
+        date: string;
+        code: string;
+        label: string;
+        unitName: string;
+      };
       /** @description How many listings a digest names (AC-49); absent for other kinds */
       count?: number;
     };
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./internal/httpapi/ ./internal/notice/ ./internal/notify/ ./internal/trade/ ./internal/db/`, then in `src/web` `pnpm check:api` and `pnpm typecheck`.

Expected: `ok` for each package; the web checks pass.

- [ ] **Step 5: Commit**

```bash
git add src/server src/web/src/lib/api/schema.ts
git commit -m "VEIN-NNN feat(notice): say the roster changed when a change cancels a listing"
```

---

## Task 4: Show the roster change in the app's notices

**Delivers:** AC-64 in full (the app's words; Task 3 gave the API and LINE). **Files:** `src/web/src/features/home/Notices.tsx`, `RosterChangeNotice.test.tsx` (new), `src/web/src/lib/i18n/{th,en}.json`.

- [ ] **Step 1: Write the failing tests**

Three tests render the home screen's notices: a removed shift's notice in English and in Thai (Buddhist-era year), with no "Open the shift" link; a changed shift's still links to it, and a holder's own cancellation still reads "A listing was cancelled."

`src/web/src/features/home/RosterChangeNotice.test.tsx` (new):

````tsx
import { screen } from '@testing-library/react';
import type { Notice } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { HomeScreen } from './HomeScreen';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';

const shiftId = '00000000-0000-4000-8000-000000000081';

// removed is the notice a Roster Manager's removal of a listed shift gives
// (AC-64): the shift is gone, so the notice names it as it was.
const removed: Notice = {
  id: '00000000-0000-4000-8000-000000000082',
  kind: 'trade.cancelled',
  createdAt: '2026-11-02T09:00:00+07:00',
  read: false,
  rosterChange: { date: '2026-11-12', code: 'ช', label: 'Morning', unitName: 'Ward 5' },
};

describe('AC-64 a listing a roster change cancelled', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-64 says the roster changed and names the removed shift’s date and type', async () => {
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [removed] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('A listing was cancelled.')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open the shift' })).not.toBeInTheDocument();
  });

  it('AC-64 says it in Thai, with the Buddhist-era year', async () => {
    setLanguage('th');
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 1, notices: [removed] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวรMorning (ช) วันที่ พฤ. 12 พ.ย. 2569 ของ Ward 5',
      ),
    ).toBeInTheDocument();
  });

  it('AC-64 a changed shift still leads to it, and a holder’s own cancellation reads as before', async () => {
    const changed: Notice = { ...removed, shiftId };
    const own: Notice = {
      id: '00000000-0000-4000-8000-000000000083',
      kind: 'trade.cancelled',
      createdAt: '2026-11-01T09:00:00+07:00',
      read: false,
      shiftId: '00000000-0000-4000-8000-000000000084',
    };
    serve({
      'GET /api/v1/session': () => json(session()),
      'GET /api/v1/notifications': () => json({ unread: 2, notices: [changed, own] }),
    });
    renderAt(<HomeScreen />, '/');
    expect(
      await screen.findByText(
        'The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('A listing was cancelled.')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Open the shift' })[0]).toHaveAttribute(
      'href',
      `/shifts/detail?id=${shiftId}`,
    );
  });
});
````

- [ ] **Step 2: Run them and see them fail**

Run (in `src/web`): `pnpm exec vitest run src/features/home/RosterChangeNotice.test.tsx`

Expected: FAIL: the three tests find no roster-change words. From the replay:

```
 FAIL  src/features/home/RosterChangeNotice.test.tsx > AC-64 a listing a roster change cancelled > AC-64 says the roster changed and names the removed shift’s date and type
TestingLibraryElementError: Unable to find an element with the text: The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.
 FAIL  src/features/home/RosterChangeNotice.test.tsx > … > AC-64 says it in Thai, with the Buddhist-era year
 FAIL  src/features/home/RosterChangeNotice.test.tsx > … > AC-64 a changed shift still leads to it, and a holder’s own cancellation reads as before
      Tests  3 failed (3)
```

- [ ] **Step 3: Make it pass**

`Notices` picks `notices.rosterChanged` when the notice has a `rosterChange` with a valid date, formatted with `formatDate` in the reader's language.

````diff
diff --git a/src/web/src/features/home/Notices.tsx b/src/web/src/features/home/Notices.tsx
index 8885875..c41dd7b 100644
--- a/src/web/src/features/home/Notices.tsx
+++ b/src/web/src/features/home/Notices.tsx
@@ -7,7 +7,14 @@ import { noticeLink, openPath, useNotices, useReadNotices } from './api';
 import { useOrg, useSession } from '@/lib/api/queries';
 import { holds } from '@/lib/api/permissions';
 import { approvalsPath } from '@/lib/routes';
-import { formatInstant, formatMonth, isMonth, isTimeZone } from '@/lib/i18n/format';
+import {
+  formatDate,
+  formatInstant,
+  formatMonth,
+  isDate,
+  isMonth,
+  isTimeZone,
+} from '@/lib/i18n/format';
 import { ErrorMessage } from '@/components/ui/ErrorMessage';
 import { LineBanner } from './LineBanner';
 import { Button } from '@/components/ui/Button';
@@ -17,7 +24,10 @@ import { Card } from '@/components/ui/Card';
 // marked as such, each leading to what it is about: a published roster of one of
 // their units (AC-14), the shift a trade notice is about, in its own
 // words (AC-27 to AC-40, AC-54), or for an approver, the approvals queue
-// where a trade waits for them (AC-33). Each link is described by its
+// where a trade waits for them (AC-33). A listing that a Roster Manager's
+// change or removal of its shift cancelled says the roster changed, and
+// names the shift's date and shift type as they were (AC-64), since a
+// removed shift is gone. Each link is described by its
 // notice's words, so a screen reader can tell them apart. A person without LINE linked is prompted to link it
 // (AC-10); LINE carries the same notices (AC-47). A reminder before a cutoff
 // leads to its shift; a daily digest says how many new open shifts it names
@@ -89,18 +99,25 @@ export function Notices() {
                   <span className={n.read ? '' : 'font-medium'}>
                     {!n.read && <span className="sr-only">{t('notices.unread')} </span>}
                     <span id={textId}>
-                      {n.roster && isMonth(n.roster.month)
-                        ? t('notices.rosterPublished', {
-                            unit: n.roster.unitName,
-                            month: formatMonth(n.roster.month, lng),
+                      {n.rosterChange && isDate(n.rosterChange.date)
+                        ? t('notices.rosterChanged', {
+                            label: n.rosterChange.label,
+                            code: n.rosterChange.code,
+                            date: formatDate(n.rosterChange.date, lng),
+                            unit: n.rosterChange.unitName,
                           })
-                        : n.kind !== 'roster.published' && !uncounted
-                          ? // A kind newer than this app reads as one it cannot show yet.
-                            t(`notices.kinds.${n.kind}`, {
-                              defaultValue: t('notices.other'),
-                              count: n.count ?? 0,
+                        : n.roster && isMonth(n.roster.month)
+                          ? t('notices.rosterPublished', {
+                              unit: n.roster.unitName,
+                              month: formatMonth(n.roster.month, lng),
                             })
-                          : t('notices.other')}
+                          : n.kind !== 'roster.published' && !uncounted
+                            ? // A kind newer than this app reads as one it cannot show yet.
+                              t(`notices.kinds.${n.kind}`, {
+                                defaultValue: t('notices.other'),
+                                count: n.count ?? 0,
+                              })
+                            : t('notices.other')}
                     </span>
                   </span>
                   {isTimeZone(zone) && (
````

````diff
diff --git a/src/web/src/lib/i18n/en.json b/src/web/src/lib/i18n/en.json
index 39af083..201c452 100644
--- a/src/web/src/lib/i18n/en.json
+++ b/src/web/src/lib/i18n/en.json
@@ -684,6 +684,7 @@
     "none": "No notices yet.",
     "unread": "Unread:",
     "rosterPublished": "The roster of {{unit}} for {{month}} is published.",
+    "rosterChanged": "The roster changed, so the listing of {{label}} ({{code}}) on {{date}} in {{unit}} was cancelled.",
     "other": "A notice Vein cannot show yet.",
     "open": "Open the roster",
     "older": "{{count}} more unread notices will show once you mark these as read.",
````

````diff
diff --git a/src/web/src/lib/i18n/th.json b/src/web/src/lib/i18n/th.json
index d9a5417..f40792e 100644
--- a/src/web/src/lib/i18n/th.json
+++ b/src/web/src/lib/i18n/th.json
@@ -678,6 +678,7 @@
     "none": "ยังไม่มีการแจ้งเตือน",
     "unread": "ยังไม่อ่าน:",
     "rosterPublished": "ประกาศตารางเวรของ {{unit}} เดือน{{month}}แล้ว",
+    "rosterChanged": "ตารางเวรมีการเปลี่ยนแปลง จึงยกเลิกการประกาศเวร{{label}} ({{code}}) วันที่ {{date}} ของ {{unit}}",
     "other": "การแจ้งเตือนที่ยังแสดงไม่ได้",
     "open": "เปิดตารางเวร",
     "older": "ยังมีการแจ้งเตือนที่ยังไม่อ่านอีก {{count}} รายการ ซึ่งจะแสดงเมื่อคุณทำเครื่องหมายว่าอ่านแล้ว",
````

- [ ] **Step 4: Run them and see them pass**

Run, in `src/web`: `pnpm exec vitest run src/features/home src/lib/i18n`, `pnpm typecheck`, `pnpm lint`, `pnpm format:check`.

Expected: every test passes; the checks print no problem.

- [ ] **Step 5: Commit**

```bash
git add src/web/src
git commit -m "VEIN-NNN feat(web): show that the roster changed in a cancellation notice"
```

---

## Task 5: Clear every reason an erased person wrote

**Delivers:** AC-65 in full. **Files:** `src/server/internal/db/migrations/0025_erase_audit_reasons.sql` (new), `migration_pins_test.go`, `db_test.go`, `tenant_guard_test.go`, `internal/pdpa/pdpa.go`, `pdpa_test.go`, `internal/{pdpa,httpapi}/erase_reasons_test.go` (new), `src/server/README.md`, `src/deploy/README.md`, `.claude/skills/sql-standards/SKILL.md`.

- [ ] **Step 1: Write the failing tests**

`TestAC65ErasureClearsTheReasonsThePersonWrote` releases with a reason as Ann and rejects Cat's request with a reason as Paula, erases both, and wants the listing's and the request's reasons, and the reasons in those two events, to read "(erased)", every other event and value unchanged, and Cat's own reason kept. `TestAC65ErasureClearsTheReasonsInTheAuditLog` covers all four actions, a code that stays, another person's and another organisation's reasons, `vein_app` refused an `UPDATE` (42501), and the schema owner refused six other changes. The guard's cases flag `erase_audit_reasons` made `STABLE` and a reviewed reader made `VOLATILE`. AC-61's erasure test now wants the listing's reason "(erased)" rather than gone.

````diff
diff --git a/src/server/internal/db/tenant_guard_test.go b/src/server/internal/db/tenant_guard_test.go
index e0a3a9f..80b27d0 100644
--- a/src/server/internal/db/tenant_guard_test.go
+++ b/src/server/internal/db/tenant_guard_test.go
@@ -405,6 +405,20 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
 				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
 			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"})},
+		{name: "AC-65/flags erase_audit_reasons, the definer reviewed to write, made STABLE",
+			setup:    "ALTER FUNCTION erase_audit_reasons(uuid) STABLE",
+			leakFrom: "erase_audit_reasons(uuid)"},
+		{name: "AC-65/flags a definer reviewed to read made VOLATILE, so it could write",
+			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
+				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
+				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
+			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"}),
+			leakFrom: "{s}(text)"},
+		{name: "AC-65/passes a definer reviewed to write that is VOLATILE",
+			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
+				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
+				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
+			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer", writes: true})},
 
 		// AC-50: the audit log stays append-only.
 		{name: "AC-50/flags UPDATE on audit_events for the app role",
````

`src/server/internal/httpapi/erase_reasons_test.go` (new):

````go
package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// loggedEvent is an audit event as it was written, all but after, which
// trail returns apart.
type loggedEvent struct {
	Action, ActorName, TargetLabel, Before string
	At                                     time.Time
}

// trail returns the organisation's audit events by ID, and each one's
// after.
func (tr trading) trail(t *testing.T) (map[string]loggedEvent, map[string]map[string]string) {
	t.Helper()
	events, afters := map[string]loggedEvent{}, map[string]map[string]string{}
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT id::text, action, actor_name, target_label, coalesce(before::text, ''), occurred_at, coalesce(after, '{}')
			FROM audit_events`)
		if err != nil {
			return err
		}
		var id, after string
		var e loggedEvent
		_, err = pgx.ForEachRow(rows, []any{&id, &e.Action, &e.ActorName, &e.TargetLabel, &e.Before, &e.At, &after}, func() error {
			events[id] = e
			var a map[string]string
			if err := json.Unmarshal([]byte(after), &a); err != nil {
				return err
			}
			afters[id] = a
			return nil
		})
		return err
	})
	return events, afters
}

// text returns the one text column query, with args, selects in the
// organisation.
func (tr trading) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	var s string
	testdb.InOrg(t, tr.pool, tr.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, args...).Scan(&s)
	})
	return s
}

// AC-65: erasing a holder and an approver leaves every free-text reason
// they wrote reading "(erased)": the holder's listing's and the one in her
// listing.released event, and the approver's decline reason on the
// request she rejected and in her listing.rejected event. The events, their
// kinds and times, are kept, and what someone else wrote stays.
func TestAC65ErasureClearsTheReasonsThePersonWrote(t *testing.T) {
	tr := setUpTrading(t)
	paula := tr.approverAt(t, "P0009", "Paula", tr.surgery.ID, rbac.Approver)
	paulaC := tr.signedIn(t, paula)
	annListing := decodeBody[listingBody](t, tr.annC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.annShift.ID+"/release",
		map[string]any{"reason": "my mother is in hospital"}, http.StatusCreated))
	cat := decodeBody[madeRequestBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/requests", nil,
		http.StatusCreated)).Request
	tr.annC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/pick", map[string]string{"requestId": cat.ID}, http.StatusOK)
	paulaC.mustDo(http.MethodPost, "/api/v1/listings/"+annListing.ID+"/reject",
		map[string]string{"requestId": cat.ID, "reason": "Cat is over her hours"}, http.StatusOK)
	catListing := decodeBody[listingBody](t, tr.catC.mustDo(http.MethodPost, "/api/v1/shifts/"+tr.catShift.ID+"/release",
		map[string]any{"reason": "a wedding"}, http.StatusCreated))
	before, beforeAfters := tr.trail(t)
	for _, id := range []string{tr.ann.ID, paula.ID} {
		tr.admin.mustDo(http.MethodPut, "/api/v1/people/"+id+"/active", map[string]bool{"active": false}, http.StatusOK)
		tr.admin.mustDo(http.MethodPost, "/api/v1/people/"+id+"/erase", nil, http.StatusOK)
	}
	after, afterAfters := tr.trail(t)

	t.Run("AC-65/the holder's listing's reason reads (erased)", func(t *testing.T) {
		if got := tr.text(t, "SELECT reason FROM listings WHERE id = $1", annListing.ID); got != pdpa.ErasedReason {
			t.Errorf("reason = %q", got)
		}
	})
	t.Run("AC-65/the approver's decline reason on the request she rejected reads (erased)", func(t *testing.T) {
		if got := tr.text(t, "SELECT state || ' ' || reason FROM trade_requests WHERE id = $1", cat.ID); got != "rejected "+pdpa.ErasedReason {
			t.Errorf("request = %q", got)
		}
	})
	t.Run("AC-65/the reasons in their audit events read (erased), and only those changed", func(t *testing.T) {
		erased := map[string]bool{}
		for id, e := range before {
			if after[id] != e {
				t.Errorf("event %s = %+v, was %+v", id, after[id], e)
			}
			want := beforeAfters[id]
			if (e.Action == "listing.released" && e.ActorName == "Ann") || (e.Action == "listing.rejected" && e.ActorName == "Paula") {
				want = maps.Clone(want)
				want["reason"] = pdpa.ErasedReason
				erased[e.Action] = true
			}
			if !maps.Equal(afterAfters[id], want) {
				t.Errorf("%s after = %v, want %v", e.Action, afterAfters[id], want)
			}
		}
		if !erased["listing.released"] || !erased["listing.rejected"] {
			t.Errorf("events with a reason of theirs: %v, want listing.released and listing.rejected", erased)
		}
	})
	t.Run("AC-65/what someone else wrote stays", func(t *testing.T) {
		if got := tr.text(t, "SELECT reason FROM listings WHERE id = $1", catListing.ID); got != "a wedding" {
			t.Errorf("Cat's reason = %q", got)
		}
		if got := tr.text(t, "SELECT after->>'reason' FROM audit_events WHERE action = 'listing.released' AND actor_name = 'Cat'"); got != "a wedding" {
			t.Errorf("Cat's event's reason = %q", got)
		}
	})
}
````

`src/server/internal/pdpa/erase_reasons_test.go` (new):

````go
package pdpa_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// record commits an audit event of action on the fixture's shift, made by
// actorID, with after.
func (f fixture) record(t *testing.T, actorID, action string, after map[string]string) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return audit.Record(context.Background(), tx, audit.Person(actorID), audit.Event{Action: action, TargetType: "shift",
			TargetID: f.shift, TargetLabel: "Ward 5A 2026-11-12", ScopeUnitID: f.ward.ID, After: after})
	})
}

// reasons returns the reason in after of each audit event the person
// personID made, by action.
func (f fixture) reasons(t *testing.T, personID string) map[string]string {
	t.Helper()
	out := map[string]string{}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT action, coalesce(after->>'reason', '') FROM audit_events WHERE actor_person_id = $1`, personID)
		if err != nil {
			return err
		}
		var action, reason string
		_, err = pgx.ForEachRow(rows, []any{&action, &reason}, func() error {
			if reason != "" {
				out[action] = reason
			}
			return nil
		})
		return err
	})
	return out
}

// AC-65: an erasure turns the reason in every audit event of the person's
// that carries their free text into "(erased)", leaves a code Vein wrote
// and other people's reasons, and the audit log refuses every other change,
// the schema owner's included.
func TestAC65ErasureClearsTheReasonsInTheAuditLog(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	for _, e := range []struct{ action, reason string }{
		{"listing.released", "my mother is in hospital"},
		{"listing.approved", "no one else can"},
		{"listing.rejected", "over her hours"},
		{"shift.reassigned", "Ben is sick"},
		{"listing.cancelled", "holder_inactive"},
	} {
		f.record(t, f.ann.ID, e.action, map[string]string{"reason": e.reason})
	}
	f.record(t, f.ben.ID, "listing.released", map[string]string{"reason": "Ben's own reason"})
	other.record(t, other.ann.ID, "listing.released", map[string]string{"reason": "another hospital's"})
	f.deactivate(t, f.ann)
	other.deactivate(t, other.ann)
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(ctx, tx, audit.Person(other.ben.ID), other.ann.ID)
		return err
	})
	t.Run("AC-65/erase_audit_reasons changes nothing of a person who is not erased", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, "SELECT erase_audit_reasons($1)", f.ann.ID).Scan(&n); err != nil || n != 0 {
				t.Errorf("erase_audit_reasons = %d, %v; want 0", n, err)
			}
			return nil
		})
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
		return err
	})
	t.Run("AC-65/every reason she wrote in the audit log reads (erased)", func(t *testing.T) {
		want := map[string]string{"listing.released": pdpa.ErasedReason, "listing.approved": pdpa.ErasedReason,
			"listing.rejected": pdpa.ErasedReason, "shift.reassigned": pdpa.ErasedReason, "listing.cancelled": "holder_inactive"}
		got := f.reasons(t, f.ann.ID)
		for action, reason := range want {
			if got[action] != reason {
				t.Errorf("%s reason = %q, want %q", action, got[action], reason)
			}
		}
	})
	t.Run("AC-65/another person's reason stays", func(t *testing.T) {
		if got := f.reasons(t, f.ben.ID)["listing.released"]; got != "Ben's own reason" {
			t.Errorf("Ben's reason = %q", got)
		}
	})
	t.Run("AC-65/erase_audit_reasons reaches no other organisation's events", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, "SELECT erase_audit_reasons($1)", other.ann.ID).Scan(&n); err != nil || n != 0 {
				t.Errorf("erase_audit_reasons = %d, %v; want 0", n, err)
			}
			return nil
		})
	})
	t.Run("AC-65/the server still cannot update the audit log", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"')
				WHERE actor_person_id = $1`, f.ben.ID)
			return err
		})
		if !testdb.SQLState(err, "42501") {
			t.Errorf("err = %v, want permission denied (42501)", err)
		}
	})
	admin := testdb.Admin(t)
	// Each statement changes events of person $1 alone; the owner sees
	// every organisation's.
	const reason = `UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"') WHERE actor_person_id = $1`
	for _, c := range []struct{ name, stmt, person string }{
		{"a reason of hers made anything but (erased)",
			`UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"x"') WHERE actor_person_id = $1 AND action = 'listing.released'`,
			f.ann.ID},
		{"another value of her event changed with the reason",
			`UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"'), actor_name = 'x'
			 WHERE actor_person_id = $1 AND action = 'listing.released'`, f.ann.ID},
		{"another key of her event's after changed",
			`UPDATE audit_events SET after = after || '{"state": "x"}' WHERE actor_person_id = $1 AND action = 'listing.released'`,
			f.ann.ID},
		{"a code of hers made (erased)", reason + " AND action = 'listing.cancelled'", f.ann.ID},
		{"the reason of someone not erased made (erased)", reason, f.ben.ID},
		{"her events deleted", `DELETE FROM audit_events WHERE actor_person_id = $1`, f.ann.ID},
	} {
		t.Run("AC-65/the schema owner is refused "+c.name, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			tag, err := tx.Exec(ctx, c.stmt, c.person)
			if !testdb.Violated(err, "23514", "audit_events_append_only") {
				t.Errorf("%s = %v (%v), want the audit_events_append_only refusal", c.stmt, tag, err)
			}
		})
	}
}
````

````diff
diff --git a/src/server/internal/pdpa/pdpa_test.go b/src/server/internal/pdpa/pdpa_test.go
index 8459b5c..e536d85 100644
--- a/src/server/internal/pdpa/pdpa_test.go
+++ b/src/server/internal/pdpa/pdpa_test.go
@@ -228,7 +228,8 @@ func TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames(t *testing.T) {
 				t.Errorf("%s has %d rows", table, n)
 			}
 		}
-		if n := f.count(t, "SELECT count(*) FROM listings WHERE listed_by = $1 AND reason IS NOT NULL"); n != 0 {
+		// AC-65: her reason reads (erased), rather than going.
+		if n := f.count(t, "SELECT count(*) FROM listings WHERE listed_by = $1 AND reason <> '"+pdpa.ErasedReason+"'"); n != 0 {
 			t.Errorf("%d listings keep her reason", n)
 		}
 	})
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC65|TestAC58TenantGuardFindsEachLeak' ./internal/pdpa/ ./internal/httpapi/ ./internal/db/`

Expected: FAIL: `erase_audit_reasons` does not exist and the reasons are kept; the guard's cases do not build without `writes` (Step 3). From the replay:

```
--- FAIL: TestAC65ErasureClearsTheReasonsInTheAuditLog (0.43s)
    --- FAIL: …/AC-65/erase_audit_reasons_changes_nothing_of_a_person_who_is_not_erased (0.00s)
        erase_reasons_test.go:76: erase_audit_reasons = 0, ERROR: function erase_audit_reasons(unknown) does not exist (SQLSTATE 42883); want 0
    --- FAIL: …/AC-65/every_reason_she_wrote_in_the_audit_log_reads_(erased) (0.00s)
        erase_reasons_test.go:91: listing.released reason = "my mother is in hospital", want "(erased)"
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/pdpa
--- FAIL: TestAC65ErasureClearsTheReasonsThePersonWrote (0.68s)
    --- FAIL: …/AC-65/the_holder's_listing's_reason_reads_(erased) (0.00s)
    --- FAIL: …/AC-65/the_approver's_decline_reason_on_the_request_she_rejected_reads_(erased) (0.00s)
    --- FAIL: …/AC-65/the_reasons_in_their_audit_events_read_(erased),_and_only_those_changed (0.00s)
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi
internal/db/tenant_guard_test.go:421:97: unknown field writes in struct literal of type definer
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/db [build failed]
```

- [ ] **Step 3: Make it pass**

Migration 0025 replaces `audit_events_append_only` with the narrow exception and adds `erase_audit_reasons`. The guard's `definer` gains `writes`; `Erase` updates the three tables' reasons and calls the function.

````diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index 2de9542..ee715f5 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -118,13 +118,17 @@ var reviewedKeys = map[string]bool{
 type definer struct {
 	source  string // the body, exactly as pg_proc.prosrc holds it
 	returns string // the result type, as format_type writes it
+	// writes is a function reviewed to change rows, which PostgreSQL lets
+	// only a VOLATILE function do; every other one is STABLE.
+	writes bool
 }
 
 // reviewedDefiners are the SECURITY DEFINER functions a review has found to
 // show no more than their purpose needs, keyed schema.name(argument types).
 // Such a function runs as its owner, whom row-level security does not
 // restrict, so the guard pins every part of it: its body and result type,
-// which may not be a set; LANGUAGE sql and STABLE; search_path set to
+// which may not be a set; LANGUAGE sql and STABLE, or VOLATILE for the
+// one reviewed to write (definer.writes); search_path set to
 // exactly pg_catalog, pg_temp, and no other setting, so only its
 // schema-qualified names reach tables; the owner of public.orgs as its
 // owner; and EXECUTE granted to the app role alone. Changing a body means
@@ -163,6 +167,18 @@ var reviewedDefiners = map[string]definer{
 		source: " SELECT coalesce(array_agg(DISTINCT p.org_id), '{}') FROM public.persons p WHERE NOT p.active AND " +
 			"p.erased_at IS NULL AND p.deactivated_at <= p_before ",
 		returns: "uuid[]"},
+	// erase_audit_reasons: marks the free-text reasons in the audit events
+	// an erased person made as "(erased)", in the organisation the
+	// transaction is scoped to, and returns how many; the one definer that
+	// writes, and audit_events_append_only lets it change nothing else
+	// (migration 0025, AC-65).
+	"public.erase_audit_reasons(uuid)": {
+		source: " WITH e AS (UPDATE public.audit_events a SET after = jsonb_set(a.after, '{reason}', '\"(erased)\"') WHERE " +
+			"a.org_id = public.current_org_id() AND a.actor_person_id = p_person AND a.action IN ('listing.released', " +
+			"'listing.approved', 'listing.rejected', 'shift.reassigned') AND a.after ->> 'reason' <> '(erased)' AND EXISTS " +
+			"(SELECT 1 FROM public.persons p WHERE p.org_id = a.org_id AND p.id = p_person AND p.erased_at IS NOT NULL) " +
+			"RETURNING 1) SELECT count(*)::integer FROM e ",
+		returns: "integer", writes: true},
 }
 
 // appendOnlyTables are the tenant tables whose rows are never changed or
@@ -626,8 +642,12 @@ func definerLeaks(t *testing.T, q catalog, appRole string, reviewed map[string]d
 		if d.returns != want.returns || d.returnsSet {
 			diffs = append(diffs, fmt.Sprintf("returns %s (set: %v), reviewed %s", d.returns, d.returnsSet, want.returns))
 		}
-		if d.language != "sql" || d.volatility != "s" {
-			diffs = append(diffs, fmt.Sprintf("language %s, volatility %s; want sql, STABLE", d.language, d.volatility))
+		volatility, volatile := "s", "STABLE"
+		if want.writes {
+			volatility, volatile = "v", "VOLATILE"
+		}
+		if d.language != "sql" || d.volatility != volatility {
+			diffs = append(diffs, fmt.Sprintf("language %s, volatility %s; want sql, %s", d.language, d.volatility, volatile))
 		}
 		if len(d.config) != 1 || d.config[0] != pinnedSearchPath {
 			diffs = append(diffs, fmt.Sprintf("settings %q; want exactly %q", d.config, pinnedSearchPath))
````

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 5fa34db..53d02c9 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -40,6 +40,7 @@ var migrationPins = map[string]string{
 	"0022_pdpa.sql":                  "429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba",
 	"0023_keep_traded_shifts.sql":    "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
 	"0024_roster_change_notices.sql": "905248ce8c81d4ea3ed8ef662e7aaabaa49a4a7b7e3b79f76ac4ba3ca5f86e29",
+	"0025_erase_audit_reasons.sql":   "cf7507ce8e9ce644ae30d289936de999f444f0fa7518097df180006e7f15f910",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0025_erase_audit_reasons.sql` (new):

````sql
-- Erasure clears what the person wrote (AC-65). AC-61 keeps the audit log
-- whole, and 0008 makes it append-only for every role, but an event can
-- carry free text its actor wrote: the reason a holder gave for releasing
-- a shift (listing.released), and the reason an approver gave for a
-- rejection, an override or an emergency reassignment (listing.rejected,
-- listing.approved, shift.reassigned). An erasure must leave that text
-- reading "(erased)". The events themselves, their kinds, times, actors'
-- names and every other value, are kept.
--
-- audit_events_append_only still refuses every UPDATE, DELETE and TRUNCATE
-- of every role, the schema owner's included, but one: an UPDATE of an
-- audit_events row that changes nothing but after's reason, to "(erased)",
-- in an event of those four kinds whose actor is an erased person. The
-- function is shared with the tenant guard's scratch tables, so the
-- exception reads OLD and NEW only for public.audit_events.
CREATE OR REPLACE FUNCTION audit_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND TG_TABLE_SCHEMA = 'public' AND TG_TABLE_NAME = 'audit_events' THEN
        IF OLD.action IN ('listing.released', 'listing.approved', 'listing.rejected', 'shift.reassigned')
           AND OLD.after ->> 'reason' IS NOT NULL
           AND NEW.after = jsonb_set(OLD.after, '{reason}', '"(erased)"')
           AND (to_jsonb(NEW) - 'after') = (to_jsonb(OLD) - 'after')
           AND EXISTS (SELECT 1 FROM public.persons p
                       WHERE p.org_id = OLD.org_id AND p.id = OLD.actor_person_id AND p.erased_at IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit events are append-only'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'audit_events_append_only',
              SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
END
$$;

-- vein_app still holds no UPDATE on audit_events (0008), so the server
-- makes that one change through erase_audit_reasons, which runs as the
-- schema owner. It marks the reasons of erased person p_person's events in
-- the organisation the transaction is scoped to, and returns how many it
-- marked. It is the one reviewed SECURITY DEFINER function that writes, so
-- it is VOLATILE where the others are STABLE; otherwise it is reviewed as
-- they are: LANGUAGE sql, its tables named with their schema, search_path
-- pinned, executable by vein_app alone, and its body pinned by the tenant
-- guard (reviewedDefiners in internal/db/db_test.go). It runs as the owner,
-- whom row-level security does not restrict, so it names the organisation
-- itself, and the trigger above checks each row it changes again.
CREATE FUNCTION erase_audit_reasons(p_person uuid) RETURNS integer
    LANGUAGE sql VOLATILE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ WITH e AS (UPDATE public.audit_events a SET after = jsonb_set(a.after, '{reason}', '"(erased)"') WHERE a.org_id = public.current_org_id() AND a.actor_person_id = p_person AND a.action IN ('listing.released', 'listing.approved', 'listing.rejected', 'shift.reassigned') AND a.after ->> 'reason' <> '(erased)' AND EXISTS (SELECT 1 FROM public.persons p WHERE p.org_id = a.org_id AND p.id = p_person AND p.erased_at IS NOT NULL) RETURNING 1) SELECT count(*)::integer FROM e $$;
REVOKE ALL ON FUNCTION erase_audit_reasons(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION erase_audit_reasons(uuid) TO vein_app;
````

````diff
diff --git a/src/server/internal/pdpa/pdpa.go b/src/server/internal/pdpa/pdpa.go
index e9b7d71..42095d8 100644
--- a/src/server/internal/pdpa/pdpa.go
+++ b/src/server/internal/pdpa/pdpa.go
@@ -3,7 +3,9 @@
 // about them; Erase deletes what is theirs alone and anonymises their row,
 // keeping the names the audit log copied in; and AnonymiseLapsed erases the
 // staff deactivated a year ago. The audit log itself is kept for the life
-// of the contract and never changed (migration 0008).
+// of the contract and never changed (migration 0008), but for the
+// free-text reasons an erased person wrote, which read ErasedReason
+// (migration 0025, AC-65).
 package pdpa
 
 import (
@@ -23,8 +25,10 @@ import (
 // own word for it.
 const ErasedName = "(erased)"
 
-// ErasedReason replaces the reasons an erased person wrote as a decider: a
-// reassignment or an override must keep one (trade_decisions_reason_required).
+// ErasedReason replaces every free-text reason an erased person wrote
+// (AC-65): on their listings, on the requests they rejected, in their
+// trade decisions, where a reassignment or an override must keep one
+// (trade_decisions_reason_required), and in the audit events they made.
 const ErasedReason = "(erased)"
 
 // Lapse is how long after their deactivation Vein anonymises a person.
@@ -292,13 +296,15 @@ func collect[T any](ctx context.Context, tx pgx.Tx, query, personID string, scan
 // Erase erases person personID's data on behalf of actor (AC-61), and
 // reports whether it did: a person erased before is left as they are. It
 // deletes their password and codes, sessions, LINE link and link requests,
-// digest subscription, role assignments and notices; clears the reasons
-// they wrote on their listings, and replaces those they wrote deciding a
-// trade with ErasedReason; and anonymises their row, whose name
+// digest subscription, role assignments and notices; replaces every
+// free-text reason they wrote with ErasedReason (AC-65): their listings',
+// the decline reasons of the requests they rejected, their trade
+// decisions', and those in the audit events they made (erase_audit_reasons,
+// migration 0025); and anonymises their row, whose name
 // becomes ErasedName and whose staff ID becomes erased- and their ID's hex,
 // so the rosters, trades and decisions that name them keep their shape. The
-// names the audit log copied in stay, as AC-61 allows, and a person.erased
-// event records the erasure. An active person returns ErrStillActive; one
+// names the audit log copied in stay, as AC-61 allows, as do its events,
+// their kinds and times, and a person.erased event records the erasure. An active person returns ErrStillActive; one
 // who is not the organisation's, an error wrapping db.ErrNotFound. Their row
 // and the organisation (org.LockOrg) are locked until tx ends.
 func Erase(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string) (bool, error) {
@@ -346,15 +352,30 @@ func Erase(ctx context.Context, tx pgx.Tx, actor audit.Actor, personID string) (
 		"DELETE FROM digest_subscriptions WHERE person_id = $1",
 		"DELETE FROM role_assignments WHERE person_id = $1",
 		"DELETE FROM notifications WHERE person_id = $1",
-		"UPDATE listings SET reason = NULL WHERE listed_by = $1 AND reason IS NOT NULL",
 	} {
 		if _, err := tx.Exec(ctx, q, personID); err != nil {
 			return false, fmt.Errorf("erase person data: %w", err)
 		}
 	}
-	if _, err := tx.Exec(ctx, "UPDATE trade_decisions SET reason = $2 WHERE decided_by = $1 AND reason IS NOT NULL",
-		personID, ErasedReason); err != nil {
-		return false, fmt.Errorf("erase person data: %w", err)
+	// Every free-text reason they wrote reads ErasedReason (AC-65). A
+	// request's reason is free text only when an approver rejected it; a
+	// declined one's is a code Vein wrote.
+	for _, q := range []string{
+		"UPDATE listings SET reason = $2 WHERE listed_by = $1 AND reason IS NOT NULL",
+		`UPDATE trade_requests q SET reason = $2
+		 WHERE q.state = 'rejected' AND q.reason IS NOT NULL AND EXISTS (
+		     SELECT 1 FROM trade_decisions d
+		     WHERE d.org_id = q.org_id AND d.request_id = q.id AND d.outcome = 'rejected' AND d.decided_by = $1)`,
+		"UPDATE trade_decisions SET reason = $2 WHERE decided_by = $1 AND reason IS NOT NULL",
+	} {
+		if _, err := tx.Exec(ctx, q, personID, ErasedReason); err != nil {
+			return false, fmt.Errorf("erase person data: %w", err)
+		}
+	}
+	// The server may not update the audit log; erase_audit_reasons makes
+	// this one change, to a person erased above (migration 0025).
+	if _, err := tx.Exec(ctx, "SELECT erase_audit_reasons($1)", personID); err != nil {
+		return false, fmt.Errorf("erase person data: audit reasons: %w", err)
 	}
 	if err := audit.Record(ctx, tx, actor, audit.Event{Action: "person.erased", TargetType: "person", TargetID: personID,
 		TargetLabel: name, ScopeUnitID: home}); err != nil {
````

- [ ] **Step 4: Document it**

`src/server/README.md` rules 5 and 6, `src/deploy/README.md`'s "What Erase does", and `sql-standards`' definer bullets.

````diff
diff --git a/.claude/skills/sql-standards/SKILL.md b/.claude/skills/sql-standards/SKILL.md
index 1a8f832..41c6f15 100644
--- a/.claude/skills/sql-standards/SKILL.md
+++ b/.claude/skills/sql-standards/SKILL.md
@@ -47,12 +47,14 @@ the checklist.
 - A table that holds no organisation's data goes in the guard's
   `nonTenantTables`, and its migration runs `REVOKE ALL ON <table> FROM vein_app`.
 - An append-only table revokes `UPDATE, DELETE` from `vein_app`, refuses
-  both in a trigger, and goes in the guard's `appendOnlyTables`.
+  both in a trigger, and goes in the guard's `appendOnlyTables`. The one
+  change `audit_events` takes is an erasure's (migration 0025, AC-65).
 
 ## Functions and triggers
 
 - No `SECURITY DEFINER` function unless it is reviewed into the guard's
-  `reviewedDefiners`: `LANGUAGE sql STABLE`,
+  `reviewedDefiners`: `LANGUAGE sql STABLE`, or `VOLATILE` only for one
+  reviewed to write (`writes` in its entry),
   `SET search_path = pg_catalog, pg_temp`, every table named with its
   schema, `REVOKE ALL … FROM PUBLIC` and `GRANT EXECUTE … TO vein_app`, and
   returning no more than its purpose needs. The guard pins its body.
````

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 046f1a3..f19a34c 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -1123,14 +1123,16 @@ answers.
      is assigned; ask an Org Admin.
    - **What Erase does.** Vein deletes their password and one-time codes,
      sessions, LINE link, digest subscription, role assignments and
-     notices; clears the reasons on the listings they made; replaces
-     each reason they wrote deciding a trade, approving or rejecting it,
-     with "(erased)"; and anonymises their name, to "(erased)", and their
-     staff ID, to `erased-` and their Vein ID. A reason a trade request
-     was closed with, such as why it was declined, stays on that request
-     as written: Erase does not change it. Vein records `person.erased`,
-     and the audit log keeps the names it holds. An erased person cannot
-     be reactivated, and an erasure cannot be undone.
+     notices; replaces every reason they wrote with "(erased)" (AC-65):
+     on the listings they made, on the trade requests they rejected, in
+     the trades they decided, approving, rejecting or reassigning, and in
+     the audit events they made; and anonymises their name, to
+     "(erased)", and their staff ID, to `erased-` and their Vein ID. A
+     reason Vein closed a request with, such as `shift_changed`, is a
+     code, not their words, and stays. Vein records `person.erased`, and
+     the audit log keeps its events, their kinds and times, and the names
+     it holds. An erased person cannot be reactivated, and an erasure
+     cannot be undone.
    - **The anonymiser.** Vein also erases by itself the staff
      deactivated a year ago or more: when vein-api starts and then every
      `VEIN_ANONYMISE_INTERVAL` (default 1h; `0` turns it off). It takes a
````

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 27f9e18..97e4e37 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -396,26 +396,35 @@ rules; where the code departs from one, the rule names the exception.
    the default grants: its migration runs
    `REVOKE UPDATE, DELETE ON <table> FROM vein_app`, and `BEFORE` triggers
    refuse `UPDATE`, `DELETE` and `TRUNCATE` from every role, the schema
-   owner's included. The guard's `appendOnlyTables` lists such tables and
+   owner's included. One change of `audit_events` gets past them, for PDPA
+   erasure (AC-65, migration 0025): the free-text reason in an event an
+   erased person made becomes `(erased)`, and nothing else of the event
+   changes; `vein_app` makes it only through `erase_audit_reasons`
+   (rule 6). The guard's `appendOnlyTables` lists such tables and
    requires, for each, an enabled `BEFORE UPDATE OR DELETE` row trigger and
    an enabled `BEFORE TRUNCATE` trigger, with no `WHEN` condition or column
    list.
 6. No function is `SECURITY DEFINER` unless it is reviewed into the
    guard's `reviewedDefiners`, because such a function runs as its owner,
    whom row-level security does not restrict. A reviewed one is
-   `LANGUAGE sql STABLE`, sets `search_path = pg_catalog, pg_temp` and no
+   `LANGUAGE sql STABLE`, or `VOLATILE` if it is reviewed to write (`writes`
+   in its entry), sets `search_path = pg_catalog, pg_temp` and no
    other setting, names every table with its schema, is owned by the owner
    of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
    then `GRANT EXECUTE … TO vein_app`), and returns no more than its
    purpose needs, and not a set; the guard pins its body and all of these.
-   There are four: `org_by_slug` (migration 0006), which finds the
+   There are five: `org_by_slug` (migration 0006), which finds the
    organisation for a subdomain before anyone signs in and returns only its
    ID; `orgs_with_due_listings` (migration 0020), which finds the
    organisations the cutoff sweep must visit and returns only their IDs, as
    an array; `orgs_with_notice_work` (migration 0021), which finds the
    organisations the notifier must visit, as `orgs_with_due_listings`
-   does; and `orgs_with_lapsed_people` (migration 0022), which finds the
-   organisations with someone the anonymiser must erase, as they do. Every view has `security_invoker`; otherwise it reads tables as its
+   does; `orgs_with_lapsed_people` (migration 0022), which finds the
+   organisations with someone the anonymiser must erase, as they do; and
+   `erase_audit_reasons` (migration 0025), the one that writes, which marks
+   the free-text reasons in the audit events of an erased person of the
+   organisation the transaction is scoped to as `(erased)`, and returns
+   only how many. Every view has `security_invoker`; otherwise it reads tables as its
    owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
````

- [ ] **Step 5: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./internal/pdpa/ ./internal/httpapi/ ./internal/db/`.

Expected: `ok` for each package.

- [ ] **Step 6: Commit**

```bash
git add src/server src/deploy/README.md .claude/skills/sql-standards/SKILL.md
git commit -m "VEIN-NNN feat(pdpa): turn every reason an erased person wrote into (erased)"
```

---

## Task 6: Refuse a time zone that is not an IANA zone

**Delivers:** AC-66's writes: `create-org` and the database refuse a zone that is not an IANA zone. **Defers** the warnings for a stored zone the server cannot load to Task 7. **Files:** `src/server/internal/db/migrations/0026_check_time_zones.sql` (new), `migration_pins_test.go`, `notice_work_test.go`, `internal/org/store.go`, `time_zone_test.go` (new), `cmd/vein-api/{createorg,main}.go`, `createorg_test.go`, `src/server/README.md`.

- [ ] **Step 1: Write the failing tests**

`TestAC66AnOrganisationsTimeZoneIsAnIANAZone` creates organisations in `Asia/Tokyo` and in the default, refuses six zones that are not IANA names (with no organisation created), and refuses the schema owner's `UPDATE` and `INSERT` of one. `TestAC66CreateOrgTakesAnIANATimeZone` runs `create-org -time-zone`; `TestCreateOrgRefusesBeforeItCreatesAnything` gains two refused zones.

````diff
diff --git a/src/server/cmd/vein-api/createorg_test.go b/src/server/cmd/vein-api/createorg_test.go
index 0d5a8c1..d8b8445 100644
--- a/src/server/cmd/vein-api/createorg_test.go
+++ b/src/server/cmd/vein-api/createorg_test.go
@@ -198,6 +198,10 @@ func TestCreateOrgRefusesBeforeItCreatesAnything(t *testing.T) {
 		{"a taken slug", []string{"-name", "X", "-slug", taken, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug is already used by another organisation"},
 		{"a blank name", []string{"-name", "​", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -name, -admin-name"},
 		{"a staff ID of two words", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A 1", "-admin-name", "Ann"}, "create-org: -admin-staff-id must be"},
+		{"AC-66/a time zone that is not an IANA zone", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann",
+			"-time-zone", "Mars/Olympus_Mons"}, "create-org: -time-zone must be an IANA time zone"},
+		{"AC-66/a POSIX rule rather than a zone", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann",
+			"-time-zone", "UTC+7"}, "create-org: -time-zone must be an IANA time zone"},
 	}
 	for _, tc := range tests {
 		t.Run(tc.name, func(t *testing.T) {
@@ -216,6 +220,41 @@ func TestCreateOrgRefusesBeforeItCreatesAnything(t *testing.T) {
 	}
 }
 
+// AC-66: create-org creates the organisation in the IANA zone it is given,
+// and in Asia/Bangkok without one.
+func TestAC66CreateOrgTakesAnIANATimeZone(t *testing.T) {
+	pool := testdb.New(t)
+	ctx := context.Background()
+	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
+	for _, c := range []struct {
+		name string
+		args []string
+		want string
+	}{
+		{"AC-66/the zone given", []string{"-time-zone", "Asia/Tokyo"}, "Asia/Tokyo"},
+		{"AC-66/Asia/Bangkok without one", nil, "Asia/Bangkok"},
+	} {
+		t.Run(c.name, func(t *testing.T) {
+			slug := "co-" + randomHexString(t, 5)
+			args := append([]string{"-name", "Zoned Hospital", "-slug", slug, "-admin-staff-id", "A1", "-admin-name", "Ann"}, c.args...)
+			if err := createOrg(ctx, args, env, new(bytes.Buffer), createdAt); err != nil {
+				t.Fatalf("create-org: %v", err)
+			}
+			orgID, err := org.IDBySlug(ctx, pool, slug)
+			if err != nil {
+				t.Fatal(err)
+			}
+			testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
+				o, err := org.Get(ctx, tx)
+				if err == nil && o.TimeZone != c.want {
+					t.Errorf("time zone = %q, want %q", o.TimeZone, c.want)
+				}
+				return err
+			})
+		})
+	}
+}
+
 func TestAC09CreateOrgPrintsTheFirstOrgAdminAsStored(t *testing.T) {
 	pool := testdb.New(t)
 	ctx := context.Background()
@@ -270,7 +309,7 @@ func TestAC09CreateOrgSaysTheCodeIsLostWhenItCannotPrintIt(t *testing.T) {
 }
 
 func TestCreateOrgAnswersHelpWithItsUsage(t *testing.T) {
-	want := "create-org: usage: vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]"
+	want := "create-org: usage: vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]"
 	for _, arg := range []string{"-h", "-help", "--help"} {
 		t.Run(arg, func(t *testing.T) {
 			var out bytes.Buffer
````

`src/server/internal/org/time_zone_test.go` (new):

````go
package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-66: an organisation's time zone is an IANA zone. It is created in the
// zone it is given, or in Asia/Bangkok; any other zone is refused, to the
// app and to the schema owner writing it directly, and refusing it creates
// nothing.
func TestAC66AnOrganisationsTimeZoneIsAnIANAZone(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	t.Run("AC-66/an organisation is created in the zone it is given", func(t *testing.T) {
		o, err := org.Create(ctx, pool, org.NewOrg{Name: "Tokyo Hospital", Slug: newSlug(t), TimeZone: "Asia/Tokyo"})
		if err != nil || o.TimeZone != "Asia/Tokyo" {
			t.Errorf("Create = %+v, %v; want Asia/Tokyo", o, err)
		}
	})
	t.Run("AC-66/without one it is in Asia/Bangkok", func(t *testing.T) {
		o, err := org.Create(ctx, pool, org.NewOrg{Name: "Siam Hospital", Slug: newSlug(t)})
		if err != nil || o.TimeZone != org.DefaultTimeZone || org.DefaultTimeZone != "Asia/Bangkok" {
			t.Errorf("Create = %+v, %v; want Asia/Bangkok", o, err)
		}
	})
	for _, zone := range []string{"Mars/Olympus_Mons", "UTC+7", "ICT", "asia/bangkok", " Asia/Bangkok", "Local"} {
		t.Run("AC-66/the app is refused "+zone, func(t *testing.T) {
			slug := newSlug(t)
			if _, err := org.Create(ctx, pool, org.NewOrg{Name: "Nowhere", Slug: slug, TimeZone: zone}); !errors.Is(err, org.ErrInvalidTimeZone) {
				t.Errorf("Create = %v, want ErrInvalidTimeZone", err)
			}
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation at %s exists after the refusal (%v)", slug, err)
			}
		})
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Owner's Hospital", Slug: newSlug(t)})
	if err != nil {
		t.Fatal(err)
	}
	admin := testdb.Admin(t)
	for _, c := range []struct{ name, stmt, zone string }{
		{"the schema owner is refused a zone it does not know", "UPDATE orgs SET time_zone = $2 WHERE id = $1", "Mars/Olympus_Mons"},
		{"the schema owner is refused a new organisation in one", "INSERT INTO orgs (id, name, time_zone) VALUES (gen_random_uuid(), $1::text, $2)",
			"Not a zone"},
	} {
		t.Run("AC-66/"+c.name, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, c.stmt, o.ID, c.zone); !testdb.Violated(err, "23514", "orgs_time_zone_check") {
				t.Errorf("%s = %v, want orgs_time_zone_check", c.stmt, err)
			}
		})
	}
	t.Run("AC-66/the schema owner may move it to another IANA zone", func(t *testing.T) {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "UPDATE orgs SET time_zone = 'Asia/Tokyo' WHERE id = $1", o.ID); err != nil {
			t.Errorf("UPDATE = %v", err)
		}
	})
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC66|TestCreateOrg' ./internal/org/ ./cmd/vein-api/`

Expected: FAIL: `internal/org`'s tests do not build (`NewOrg` has no `TimeZone`); `create-org` refuses `-time-zone` as an unknown flag. From the replay:

```
internal/org/time_zone_test.go:21:88: unknown field TimeZone in struct literal of type org.NewOrg
internal/org/time_zone_test.go:28:38: undefined: org.DefaultTimeZone
internal/org/time_zone_test.go:35:117: undefined: org.ErrInvalidTimeZone
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/org [build failed]
--- FAIL: TestCreateOrgRefusesBeforeItCreatesAnything (0.29s)
    --- FAIL: …/AC-66/a_time_zone_that_is_not_an_IANA_zone (0.00s)
        createorg_test.go:211: create-org = create-org: unknown flag, a flag without its value, or an extra argument; the flags are -name, -slug, -admin-staff-id, -admin-name, -track and -rank, want an error starting "create-org: -time-zone must be an IANA time zone"
--- FAIL: TestAC66CreateOrgTakesAnIANATimeZone (0.14s)
--- FAIL: TestCreateOrgAnswersHelpWithItsUsage (0.00s)
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api
```

- [ ] **Step 3: Make it pass**

The trigger and its pin; `notice_work_test.go`, which plants bad zones on a scratch database to test M1's notifier, switches the trigger off inside its transaction. `org.Insert` writes the zone and maps the refusal; `create-org` checks the flag with `roster.Location` before it writes, and records the zone in `org.created`.

````diff
diff --git a/src/server/cmd/vein-api/createorg.go b/src/server/cmd/vein-api/createorg.go
index efb91b0..d52ee5a 100644
--- a/src/server/cmd/vein-api/createorg.go
+++ b/src/server/cmd/vein-api/createorg.go
@@ -19,27 +19,32 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
+	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
 	"github.com/ChanatpakornS/Vein/src/server/internal/track"
 )
 
 // createOrgFlags are the settings of create-org.
 type createOrgFlags struct {
-	name, slug, adminStaffID, adminName, track, rank string
+	name, slug, adminStaffID, adminName, track, rank, timeZone string
 }
 
 // errCreateOrgUsage is create-org's error for flags it cannot read. It names
 // the flags, never what was typed, which may be a pasted secret.
 var errCreateOrgUsage = errors.New("create-org: unknown flag, a flag without its value, or an extra argument; " +
-	"the flags are -name, -slug, -admin-staff-id, -admin-name, -track and -rank")
+	"the flags are -name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone")
 
 // errCreateOrgHelp is create-org's answer to -h or -help: its usage line.
 // It is an error, as every answer but a created organisation is, so it goes
 // to stderr with exit status 1 and stdout carries only a one-time code.
 var errCreateOrgHelp = errors.New("create-org: usage: vein-api create-org " +
-	"-name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]")
+	"-name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]")
 
-// parseCreateOrg reads create-org's flags. Every flag but -track and -rank
-// is required. It returns errCreateOrgHelp for -h or -help.
+// errCreateOrgTimeZone is create-org's refusal of a -time-zone that is not
+// an IANA zone, from the server or the database (AC-66).
+var errCreateOrgTimeZone = errors.New("create-org: -time-zone must be an IANA time zone, such as Asia/Bangkok")
+
+// parseCreateOrg reads create-org's flags. Every flag but -track, -rank
+// and -time-zone is required. It returns errCreateOrgHelp for -h or -help.
 func parseCreateOrg(args []string) (createOrgFlags, error) {
 	var f createOrgFlags
 	fs := flag.NewFlagSet("create-org", flag.ContinueOnError)
@@ -50,6 +55,7 @@ func parseCreateOrg(args []string) (createOrgFlags, error) {
 	fs.StringVar(&f.adminName, "admin-name", "", "the first Org Admin's name")
 	fs.StringVar(&f.track, "track", "Administration", "the first Org Admin's track")
 	fs.StringVar(&f.rank, "rank", "Administrator", "the first Org Admin's rank in that track")
+	fs.StringVar(&f.timeZone, "time-zone", org.DefaultTimeZone, "the organisation's IANA time zone")
 	err := fs.Parse(args)
 	if errors.Is(err, flag.ErrHelp) {
 		return createOrgFlags{}, errCreateOrgHelp
@@ -84,6 +90,11 @@ func createOrg(ctx context.Context, args []string, getenv func(string) string, o
 		return errors.New("create-org: -slug must be 3 to 40 lower-case letters, digits and hyphens, " +
 			"start with a letter, end with a letter or digit, have no \"--\", and not be reserved")
 	}
+	// The server must load the zone too; the database refuses one it does
+	// not know (migration 0026).
+	if _, err := roster.Location(f.timeZone); err != nil {
+		return errCreateOrgTimeZone
+	}
 	domain, err := baseDomain(getenv)
 	if err != nil {
 		return fmt.Errorf("create-org: %w", err)
@@ -108,7 +119,7 @@ func createOrg(ctx context.Context, args []string, getenv func(string) string, o
 	var expires time.Time
 	err = db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
 		var err error
-		if o, err = org.Insert(ctx, tx, org.NewOrg{Name: f.name, Slug: f.slug}); err != nil {
+		if o, err = org.Insert(ctx, tx, org.NewOrg{Name: f.name, Slug: f.slug, TimeZone: f.timeZone}); err != nil {
 			return err
 		}
 		tr, err := track.Create(ctx, tx, f.track, []string{f.rank})
@@ -130,7 +141,7 @@ func createOrg(ctx context.Context, args []string, getenv func(string) string, o
 		}
 		for _, ev := range []audit.Event{
 			{Action: "org.created", TargetType: "org", TargetID: o.ID, TargetLabel: o.Name, ScopeUnitID: o.RootUnitID,
-				After: map[string]string{"name": o.Name, "slug": o.Slug}},
+				After: map[string]string{"name": o.Name, "slug": o.Slug, "timeZone": o.TimeZone}},
 			{Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: tr.Name, ScopeUnitID: o.RootUnitID,
 				After: map[string]string{"name": tr.Name, "ranks": rankNames(tr)}},
 			{Action: "person.created", TargetType: "person", TargetID: admin.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
@@ -178,6 +189,8 @@ func createOrgError(err error) error {
 	switch {
 	case errors.Is(err, org.ErrSlugTaken):
 		return errors.New("create-org: -slug is already used by another organisation")
+	case errors.Is(err, org.ErrInvalidTimeZone):
+		return errCreateOrgTimeZone
 	case errors.Is(err, names.ErrEmpty), errors.Is(err, names.ErrInvalid):
 		return errors.New("create-org: -name, -admin-name, -track and -rank need a visible character and at most 200 characters")
 	case errors.Is(err, people.ErrMissingField), errors.Is(err, people.ErrInvalidStaffID):
````

````diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index 180dc38..672fe76 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -28,7 +28,7 @@
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api version  print the build's version
-//	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
+//	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R] [-time-zone Z]
 //	                  create an organisation at <S>.<VEIN_BASE_DOMAIN> with its
 //	                  first Org Admin, and print their one-time code; connects
 //	                  as the application role from VEIN_DATABASE_URL
````

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 53d02c9..5a4b15b 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -41,6 +41,7 @@ var migrationPins = map[string]string{
 	"0023_keep_traded_shifts.sql":    "8bf090c44a4e5c300bb2e14f739a9c8f6861aa7ac2ee590628094b780a463c66",
 	"0024_roster_change_notices.sql": "905248ce8c81d4ea3ed8ef662e7aaabaa49a4a7b7e3b79f76ac4ba3ca5f86e29",
 	"0025_erase_audit_reasons.sql":   "cf7507ce8e9ce644ae30d289936de999f444f0fa7518097df180006e7f15f910",
+	"0026_check_time_zones.sql":      "d1b12074f0cc804dbbba6defa913217e526aff3f04166ceaea1bb2aaa95d314b",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0026_check_time_zones.sql` (new):

````sql
-- An organisation's time zone is an IANA zone (AC-66). orgs.time_zone
-- (0001) is plain text that nothing checked: a name PostgreSQL does not
-- know makes AT TIME ZONE raise, and one Go cannot load stops the server's
-- calendars, the digest and the expiry sweep for that organisation.
-- orgs_time_zone_known refuses, on every path and from every role, the
-- schema owner's included, writing a zone that is not one of
-- pg_timezone_names' names, spelled as it spells it: not an abbreviation
-- such as ICT, a POSIX rule such as UTC+7, or a name in another case.
-- create-org also loads the zone as the server will (roster.Location).
--
-- It checks what is written from now on: an organisation's zone already
-- stored stays as it is, and the digest and the sweep warn about one they
-- cannot load. A BEFORE row trigger, because a CHECK constraint cannot
-- read pg_timezone_names; it reads nothing outside pg_catalog, and pins
-- search_path as the tenant guard asks of every trigger function.
CREATE FUNCTION orgs_time_zone_known() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_timezone_names z WHERE z.name = NEW.time_zone) THEN
        RAISE EXCEPTION 'time zone % is not an IANA time zone', NEW.time_zone
            USING ERRCODE = 'check_violation', CONSTRAINT = 'orgs_time_zone_check',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER orgs_time_zone_known
    BEFORE INSERT OR UPDATE OF time_zone ON orgs
    FOR EACH ROW EXECUTE FUNCTION orgs_time_zone_known();
````

````diff
diff --git a/src/server/internal/db/notice_work_test.go b/src/server/internal/db/notice_work_test.go
index fcc6538..9401435 100644
--- a/src/server/internal/db/notice_work_test.go
+++ b/src/server/internal/db/notice_work_test.go
@@ -19,7 +19,10 @@ var errUndo = errors.New("undo")
 // has no digest due, and orgs_with_notice_work still finds every other
 // organisation's work, its own pushes included, rather than failing for
 // all of them. It runs in a scratch database, so the stray organisation
-// never reaches another test's orgs_with_notice_work.
+// never reaches another test's orgs_with_notice_work, and it switches
+// orgs_time_zone_known off there: since migration 0026 no zone PostgreSQL
+// does not know can be written, but one stored before it, or dropped by a
+// later tz database, can still be met (AC-66).
 func TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices(t *testing.T) {
 	ctx := context.Background()
 	pool := testdb.Scratch(t)
@@ -32,6 +35,7 @@ func TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices(t *testing.T) {
 	var due []string
 	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
 		for _, q := range []string{
+			`ALTER TABLE orgs DISABLE TRIGGER orgs_time_zone_known`,
 			`INSERT INTO orgs (id, name, time_zone) VALUES
 				('` + good + `', 'good', 'Asia/Bangkok'), ('` + bad + `', 'bad', 'Mars/Olympus_Mons'),
 				('` + pushing + `', 'pushing', 'Not a zone')`,
````

````diff
diff --git a/src/server/internal/org/store.go b/src/server/internal/org/store.go
index bfbdc69..7f85ea1 100644
--- a/src/server/internal/org/store.go
+++ b/src/server/internal/org/store.go
@@ -31,6 +31,14 @@ var ErrEmptyName = names.ErrEmpty
 // It is names.ErrInvalid, which every store returns for such a name.
 var ErrInvalidName = names.ErrInvalid
 
+// DefaultTimeZone is the time zone of an organisation created without one:
+// migration 0001's default.
+const DefaultTimeZone = "Asia/Bangkok"
+
+// ErrInvalidTimeZone reports a time zone that is not an IANA zone
+// PostgreSQL knows (migration 0026, AC-66).
+var ErrInvalidTimeZone = errors.New("the time zone is not an IANA time zone")
+
 // MaxNameLength is the most characters (Unicode code points) an organisation
 // or unit name may have once trimmed. Migration 0002 caps orgs.name and
 // units.name at the same number, in orgs_name_length and units_name_length.
@@ -56,12 +64,16 @@ type NewOrg struct {
 	// Slug is the organisation's subdomain (see ValidSlug); Create requires
 	// one, and Insert stores none if it is empty.
 	Slug string
+	// TimeZone is its IANA time zone, such as Asia/Bangkok; empty is
+	// DefaultTimeZone.
+	TimeZone string
 }
 
 // Create creates an organisation with its address and its root unit, as
 // CreateOrg does, in one transaction of its own. A slug ValidSlug refuses
-// returns an error wrapping ErrInvalidSlug, and one another organisation has,
-// one wrapping ErrSlugTaken.
+// returns an error wrapping ErrInvalidSlug, one another organisation has,
+// one wrapping ErrSlugTaken, and a time zone the database does not know,
+// one wrapping ErrInvalidTimeZone.
 func Create(ctx context.Context, pool *db.AppPool, in NewOrg) (Org, error) {
 	return create(ctx, pool, in, true)
 }
@@ -97,9 +109,11 @@ func create(ctx context.Context, pool *db.AppPool, in NewOrg, needSlug bool) (Or
 // Insert creates the organisation tx is scoped to, with its root unit, and
 // returns it. Its ID is the one db.InOrg scoped tx to. The name is cleaned as
 // CreateOrg cleans it. An empty slug stores none; any other is checked as
-// Create checks it. A refusal returns the package's error, never the
-// database's: ErrEmptyName, ErrInvalidName, ErrInvalidSlug, ErrSlugTaken, or
-// one wrapping db.ErrNotFound when no organisation scopes tx. Insert writes
+// Create checks it. A time zone the database does not know (migration
+// 0026) is refused. A refusal returns the package's error, never the
+// database's: ErrEmptyName, ErrInvalidName, ErrInvalidSlug, ErrSlugTaken,
+// ErrInvalidTimeZone, or one wrapping db.ErrNotFound when no organisation
+// scopes tx. Insert writes
 // in a savepoint, so a refusal leaves tx usable.
 func Insert(ctx context.Context, tx pgx.Tx, in NewOrg) (Org, error) {
 	name, err := names.Clean(in.Name)
@@ -109,11 +123,16 @@ func Insert(ctx context.Context, tx pgx.Tx, in NewOrg) (Org, error) {
 	if in.Slug != "" && !ValidSlug(in.Slug) {
 		return Org{}, fmt.Errorf("insert organisation: %w", ErrInvalidSlug)
 	}
+	zone := in.TimeZone
+	if zone == "" {
+		zone = DefaultTimeZone
+	}
 	o := Org{Name: name, Slug: in.Slug}
 	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
-		err := sp.QueryRow(ctx,
-			"INSERT INTO orgs (id, name, slug) SELECT current_org_id(), $1, NULLIF($2, '') WHERE current_org_id() IS NOT NULL RETURNING id::text, time_zone",
-			name, in.Slug,
+		err := sp.QueryRow(ctx, `
+			INSERT INTO orgs (id, name, slug, time_zone) SELECT current_org_id(), $1, NULLIF($2, ''), $3
+			WHERE current_org_id() IS NOT NULL RETURNING id::text, time_zone`,
+			name, in.Slug, zone,
 		).Scan(&o.ID, &o.TimeZone)
 		if errors.Is(err, pgx.ErrNoRows) {
 			return fmt.Errorf("organisation: %w", db.ErrNotFound)
@@ -148,6 +167,8 @@ func orgWriteError(err error) error {
 		return ErrEmptyName
 	case db.ConstraintViolated(err, "orgs_name_length"), db.ConstraintViolated(err, "units_name_length"):
 		return ErrInvalidName
+	case db.ConstraintViolated(err, "orgs_time_zone_check"):
+		return ErrInvalidTimeZone
 	}
 	return err
 }
````

- [ ] **Step 4: Document it**

`src/server/README.md`, the `create-org` paragraph.

````diff
diff --git a/src/server/README.md b/src/server/README.md
index 97e4e37..ffe7716 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -155,7 +155,11 @@ and refuses to start on a bad one:
 
 Create an organisation with its first Org Admin, who gets a one-time code
 to sign in with (valid 72 hours). Like serving, `create-org` connects as
-the application role from `VEIN_DATABASE_URL`, on a migrated database:
+the application role from `VEIN_DATABASE_URL`, on a migrated database. The
+organisation's time zone is `Asia/Bangkok` unless `-time-zone` names
+another IANA zone, such as `Asia/Tokyo`; a name that is not one is refused,
+and the database refuses it too, however it is written (migration 0026,
+AC-66):
 
 ```sh
 go run ./cmd/vein-api create-org -name 'Wattana Hospital' -slug wattana -admin-staff-id A0001 -admin-name 'Somchai Jaidee'
````

- [ ] **Step 5: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./internal/org/ ./internal/db/`, then `go test -count=1 -run 'CreateOrg|TestAC66' ./cmd/vein-api/`.

Expected: `ok` for each.

- [ ] **Step 6: Commit**

```bash
git add src/server
git commit -m "VEIN-NNN feat(org): refuse a time zone that is not an IANA zone"
```

---

## Task 7: Warn about a time zone the server cannot load

**Delivers:** AC-66 in full (Task 6 gave the writes). **Files:** `src/server/internal/db/migrations/0027_digest_zone_warning.sql` (new), `migration_pins_test.go`, `db_test.go`, `notice_work_test.go`, `internal/notice/subscription.go`, `internal/trade/{digest,sweep}.go`, `internal/notify/notify.go`, `internal/logging/keys.go`, `internal/testdb/zone.go` (new), `internal/{trade,notify}/zone_warning_test.go` (new), `src/server/README.md`.

- [ ] **Step 1: Write the failing tests**

`testdb.PlantTimeZone` stores a zone past 0026's trigger, as one stored before it would be. `TestAC66TheSweepWarnsAboutAZoneItCannotLoad` sweeps two organisations, one with `Mars/Olympus_Mons`: both listings expire, and exactly one JSON `WARN` names the organisation and the zone. `TestAC66TheDigestWarnsAboutAZoneItCannotLoad` wants the notifier to find the organisation, give no digest and no error, warn once, not find it again 11 hours later, and find it after the next UTC midnight. M1's `notice_work_test.go` now expects the bad-zone organisation found until its day is spent.

````diff
diff --git a/src/server/internal/db/notice_work_test.go b/src/server/internal/db/notice_work_test.go
index 9401435..130d5bd 100644
--- a/src/server/internal/db/notice_work_test.go
+++ b/src/server/internal/db/notice_work_test.go
@@ -16,9 +16,10 @@ import (
 var errUndo = errors.New("undo")
 
 // AC-47, AC-49: an organisation whose time_zone PostgreSQL does not know
-// has no digest due, and orgs_with_notice_work still finds every other
-// organisation's work, its own pushes included, rather than failing for
-// all of them. It runs in a scratch database, so the stray organisation
+// leaves orgs_with_notice_work finding every other organisation's work,
+// its own pushes included, rather than failing for all of them; and, since
+// migration 0027, its digests are found due once a UTC day, so that the
+// notifier warns about the zone (AC-66). It runs in a scratch database, so the stray organisation
 // never reaches another test's orgs_with_notice_work, and it switches
 // orgs_time_zone_known off there: since migration 0026 no zone PostgreSQL
 // does not know can be written, but one stored before it, or dropped by a
@@ -32,7 +33,7 @@ func TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices(t *testing.T) {
 		pushing = "c0990000-0000-4000-8000-000000000003"
 	)
 	now := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
-	var due []string
+	var due, spent []string
 	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
 		for _, q := range []string{
 			`ALTER TABLE orgs DISABLE TRIGGER orgs_time_zone_known`,
@@ -56,13 +57,24 @@ func TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices(t *testing.T) {
 		if err := tx.QueryRow(ctx, "SELECT public.orgs_with_notice_work($1)::text[]", now).Scan(&due); err != nil {
 			return err
 		}
+		// The notifier spends the bad organisation's UTC day.
+		if _, err := tx.Exec(ctx, "UPDATE digest_subscriptions SET last_sent_on = '2030-01-10' WHERE org_id = $1", bad); err != nil {
+			return err
+		}
+		if err := tx.QueryRow(ctx, "SELECT public.orgs_with_notice_work($1)::text[]", now).Scan(&spent); err != nil {
+			return err
+		}
 		return errUndo
 	})
 	if !errors.Is(err, errUndo) {
 		t.Fatalf("orgs_with_notice_work: %v", err)
 	}
 	slices.Sort(due)
-	if want := []string{good, pushing}; !slices.Equal(due, want) {
+	if want := []string{good, bad, pushing}; !slices.Equal(due, want) {
 		t.Errorf("orgs with notice work = %v, want %v", due, want)
 	}
+	slices.Sort(spent)
+	if want := []string{good, pushing}; !slices.Equal(spent, want) {
+		t.Errorf("AC-66: once the bad organisation's UTC day is spent, orgs with notice work = %v, want %v", spent, want)
+	}
 }
````

`src/server/internal/notify/zone_warning_test.go` (new):

````go
package notify_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/notify"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-66: the notifier meets an organisation whose stored time zone cannot
// be loaded, once a UTC day while one of its people has a digest: it gives
// no digest, as it cannot tell the local time, counts no failure, and logs
// a warning naming the organisation and the zone. The day is far ahead, so
// no other test's round, at its own time, has spent it.
func TestAC66TheDigestWarnsAboutAZoneItCannotLoad(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, false)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return notice.Subscribe(ctx, tx, f.ann.ID, "18:00", time.Now())
	})
	testdb.PlantTimeZone(t, f.org.ID, "Mars/Olympus_Mons")
	now := time.Date(2041, time.June, 15, 12, 0, 0, 0, time.UTC)
	met := func(t *testing.T, at time.Time) bool {
		t.Helper()
		due, err := notify.DueOrgs(ctx, pool, at)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(due, f.org.ID)
	}
	t.Run("AC-66/the notifier meets the organisation", func(t *testing.T) {
		if !met(t, now) {
			t.Error("orgs_with_notice_work passes over it")
		}
	})
	var logs bytes.Buffer
	p, err := notify.Round(logging.WithLogger(ctx, slog.New(slog.NewJSONHandler(&logs, nil))), pool, notify.Config{}, now,
		[]string{f.org.ID})
	t.Run("AC-66/it gives no digest, and that is no failure", func(t *testing.T) {
		if err != nil || p.Digests != 0 {
			t.Errorf("Round = %+v, %v; want no digest and no error", p, err)
		}
	})
	t.Run("AC-66/a warning names the organisation and the zone", func(t *testing.T) {
		var warned []map[string]any
		for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
			var fields map[string]any
			if err := json.Unmarshal(line, &fields); err != nil {
				t.Fatalf("log line %q: %v", line, err)
			}
			if fields["level"] == "WARN" {
				warned = append(warned, fields)
			}
		}
		if len(warned) != 1 || warned[0]["msg"] != "notify: digest: time zone cannot be loaded" ||
			warned[0]["org"] != f.org.ID || warned[0]["time_zone"] != "Mars/Olympus_Mons" {
			t.Errorf("warnings = %v, want one naming %s and Mars/Olympus_Mons", warned, f.org.ID)
		}
	})
	t.Run("AC-66/it meets it again the next UTC day, not before", func(t *testing.T) {
		if met(t, now.Add(11*time.Hour)) {
			t.Error("met again the same UTC day")
		}
		if !met(t, now.Add(12*time.Hour+time.Minute)) {
			t.Error("not met the next UTC day")
		}
	})
}
````

`src/server/internal/testdb/zone.go` (new):

````go
package testdb

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// PlantTimeZone stores zone as organisation orgID's time zone, as one
// written before migration 0026, or dropped by a later tz database, would
// be stored (AC-66): as the schema owner, with the trigger that refuses
// such a zone switched off for that one transaction, which needs the owner
// to be a superuser, as compose.yaml's is. The organisation goes back to
// Asia/Bangkok when the test ends.
func PlantTimeZone(t *testing.T, orgID, zone string) {
	t.Helper()
	ctx := context.Background()
	admin := Admin(t)
	set := func(zone string, planted bool) error {
		return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
			if planted {
				if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, "UPDATE orgs SET time_zone = $2 WHERE id = $1", orgID, zone)
			return err
		})
	}
	if err := set(zone, true); err != nil {
		t.Fatalf("plant time zone %q: %v", zone, err)
	}
	t.Cleanup(func() {
		if err := set("Asia/Bangkok", false); err != nil {
			t.Errorf("restore time zone: %v", err)
		}
	})
}
````

`src/server/internal/trade/zone_warning_test.go` (new):

````go
package trade_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// warnings returns the WARN lines of logs, a JSON handler's output, each
// as its fields.
func warnings(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if fields["level"] == "WARN" {
			out = append(out, fields)
		}
	}
	return out
}

// AC-66: the expiry sweep meets an organisation whose stored time zone
// cannot be loaded: it expires its due listings all the same, since a
// cutoff is an instant, and logs a warning naming the organisation and the
// zone; an organisation whose zone loads gets none.
func TestAC66TheSweepWarnsAboutAZoneItCannotLoad(t *testing.T) {
	f, g := newFixture(t), newFixture(t)
	var listings []string
	for _, x := range []fixture{f, g} {
		l, err := x.release(t, x.ann, x.shift(t, x.ward, x.ann, x.morning, 10), trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		listings = append(listings, l.ID)
	}
	testdb.PlantTimeZone(t, f.org.ID, "Mars/Olympus_Mons")
	var logs bytes.Buffer
	ctx := logging.WithLogger(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
	n, err := trade.SweepOrgs(ctx, f.pool, at(9, 8), []string{f.org.ID, g.org.ID})
	t.Run("AC-66/its due listing expires all the same", func(t *testing.T) {
		if err != nil || n != 2 || f.state(t, listings[0]) != trade.Expired || g.state(t, listings[1]) != trade.Expired {
			t.Errorf("SweepOrgs = %d, %v; want both listings expired", n, err)
		}
	})
	t.Run("AC-66/a warning names the organisation and the zone, and only that one", func(t *testing.T) {
		w := warnings(t, &logs)
		if len(w) != 1 || w[0]["msg"] != "trade: sweep: time zone cannot be loaded" || w[0]["org"] != f.org.ID ||
			w[0]["time_zone"] != "Mars/Olympus_Mons" {
			t.Errorf("warnings = %v, want one naming %s and Mars/Olympus_Mons", w, f.org.ID)
		}
	})
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC66|TestAC47AC49ABadTimeZone' ./internal/trade/ ./internal/notify/ ./internal/db/`

Expected: FAIL: no warning is logged; the notifier passes over the organisation, then fails on its zone; M1's notifier test finds one organisation fewer than it now expects. From the replay:

```
--- FAIL: TestAC66TheSweepWarnsAboutAZoneItCannotLoad (0.37s)
        zone_warning_test.go:62: warnings = [], want one naming 1ade32c3-… and Mars/Olympus_Mons
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/trade
--- FAIL: TestAC66TheDigestWarnsAboutAZoneItCannotLoad (0.20s)
        zone_warning_test.go:44: orgs_with_notice_work passes over it
        zone_warning_test.go:52: Round = {Reminded:0 Digests:0 …}, digest organisation 8b33d2a9-…: the organisation's time zone is unknown: "Mars/Olympus_Mons"; want no digest and no error
        zone_warning_test.go:76: not met the next UTC day
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/notify
--- FAIL: TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices (0.40s)
    notice_work_test.go:74: orgs with notice work = [c099…0001 c099…0003], want [c099…0001 c099…0002 c099…0003]
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/db
```

- [ ] **Step 3: Make it pass**

Migration 0027 replaces `orgs_with_notice_work` with 0021's body but for the digest branch's `ELSE`; the guard's pinned body follows. `SpendDigestDay`, `trade.ZoneError`, the two warnings, and the two log keys.

````diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index ee715f5..272474a 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -146,7 +146,8 @@ var reviewedDefiners = map[string]definer{
 		returns: "uuid[]"},
 	// The organisations with a notice to push, a listing to remind about
 	// or a digest due, for the notifier; only their IDs, in an array. A
-	// zone PostgreSQL does not know has no digest due (migration 0021).
+	// subscription in a zone PostgreSQL does not know is due once a UTC
+	// day, so the notifier warns about the zone (migrations 0021, 0027).
 	"public.orgs_with_notice_work(timestamp with time zone)": {
 		source: " SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE " +
 			"n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT " +
@@ -158,7 +159,7 @@ var reviewedDefiners = map[string]definer{
 			"SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE CASE WHEN o.time_zone " +
 			"IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN (p_now AT TIME ZONE o.time_zone)::time >= " +
 			"d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE o.time_zone)::date) ELSE " +
-			"false END) w ",
+			"d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE 'UTC')::date END) w ",
 		returns: "uuid[]"},
 	// orgs_with_lapsed_people: the organisations with someone deactivated
 	// a year ago and not yet erased, for the anonymiser; only their IDs, in
````

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 5a4b15b..3ea394f 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -42,6 +42,7 @@ var migrationPins = map[string]string{
 	"0024_roster_change_notices.sql": "905248ce8c81d4ea3ed8ef662e7aaabaa49a4a7b7e3b79f76ac4ba3ca5f86e29",
 	"0025_erase_audit_reasons.sql":   "cf7507ce8e9ce644ae30d289936de999f444f0fa7518097df180006e7f15f910",
 	"0026_check_time_zones.sql":      "d1b12074f0cc804dbbba6defa913217e526aff3f04166ceaea1bb2aaa95d314b",
+	"0027_digest_zone_warning.sql":   "439c5ae23b1592e032311c66962770b8a49a2cb6a8c651bfedf1e70b98470013",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0027_digest_zone_warning.sql` (new):

````sql
-- The notifier meets an organisation whose stored time zone cannot be
-- loaded, rather than pass over its digests in silence (AC-66). 0021's
-- orgs_with_notice_work found no digest due in a zone PostgreSQL does not
-- know, so the notifier never visited such an organisation for its digests
-- and nothing said why they stopped. 0026 refuses writing such a zone, but
-- one stored before it, or one a later tz database drops, can still be met.
--
-- Its digest branch now finds a subscription in such a zone due once a UTC
-- day, the day it last had a digest being before the UTC date: AT TIME ZONE
-- would raise on the zone, so the test is still a CASE. The notifier then
-- gives no digest, since it cannot tell the local time, spends the UTC day
-- (trade.DigestDue), so it meets the organisation again the next day, and
-- logs a warning naming the organisation and the zone. Every other part of
-- the function is 0021's. It stays reviewed as 0021 made it: SECURITY
-- DEFINER, its tables named with their schema, search_path pinned,
-- executable by vein_app alone, and its body pinned by the tenant guard
-- (reviewedDefiners in internal/db/db_test.go).
CREATE OR REPLACE FUNCTION orgs_with_notice_work(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE CASE WHEN o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN (p_now AT TIME ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE o.time_zone)::date) ELSE d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE 'UTC')::date END) w $$;
REVOKE ALL ON FUNCTION orgs_with_notice_work(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_notice_work(timestamptz) TO vein_app;
````

````diff
diff --git a/src/server/internal/logging/keys.go b/src/server/internal/logging/keys.go
index bf629aa..d8715a7 100644
--- a/src/server/internal/logging/keys.go
+++ b/src/server/internal/logging/keys.go
@@ -15,6 +15,12 @@ func Route(path string) slog.Attr { return slog.String("route", path) }
 // Method is an HTTP request's method.
 func Method(m string) slog.Attr { return slog.String("method", m) }
 
+// Org is an organisation's ID, under the key a request's lines carry it.
+func Org(id string) slog.Attr { return slog.String(OrgKey, id) }
+
+// TimeZone is a time zone's name as stored, such as Asia/Bangkok.
+func TimeZone(zone string) slog.Attr { return slog.String("time_zone", zone) }
+
 // Person is a person's internal ID: the only way a line names a person.
 func Person(id string) slog.Attr { return slog.String("person", id) }
 
````

````diff
diff --git a/src/server/internal/notice/subscription.go b/src/server/internal/notice/subscription.go
index ea5fd69..d813032 100644
--- a/src/server/internal/notice/subscription.go
+++ b/src/server/internal/notice/subscription.go
@@ -133,6 +133,29 @@ func LockDueDigests(ctx context.Context, tx pgx.Tx, date, clock string) ([]DueDi
 	return due, nil
 }
 
+// SpendDigestDay records, for every subscription of the organisation tx is
+// scoped to, that its digest of the day it is at now was had, though none
+// was given, and returns how many it changed: the day is local where
+// PostgreSQL knows the organisation's time zone, and UTC where it does not,
+// as orgs_with_notice_work reads it (migration 0027). The digest of an
+// organisation whose zone the server cannot load is never given (AC-66),
+// and a spent day keeps the notifier from meeting it again that day. What
+// the last digest covered is kept, so the next one given lists everything
+// since.
+func SpendDigestDay(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
+	tag, err := tx.Exec(ctx, `
+		UPDATE digest_subscriptions d SET last_sent_on = s.day
+		FROM (SELECT CASE WHEN o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z)
+		                  THEN ($1::timestamptz AT TIME ZONE o.time_zone)::date
+		                  ELSE ($1::timestamptz AT TIME ZONE 'UTC')::date END AS day
+		      FROM orgs o WHERE o.id = current_org_id()) s
+		WHERE d.last_sent_on IS NULL OR d.last_sent_on < s.day`, now)
+	if err != nil {
+		return 0, fmt.Errorf("spend digest day: %w", err)
+	}
+	return int(tag.RowsAffected()), nil
+}
+
 // DigestSent records that person personID's digest of date, YYYY-MM-DD
 // local, looked at listings up to until, whether or not it listed any.
 // Recording a digest that listed nothing matters as much: until the day
````

````diff
diff --git a/src/server/internal/notify/notify.go b/src/server/internal/notify/notify.go
index 93adc83..0147b44 100644
--- a/src/server/internal/notify/notify.go
+++ b/src/server/internal/notify/notify.go
@@ -111,20 +111,30 @@ func orgRound(ctx context.Context, pool *db.AppPool, orgID string, cfg Config, c
 // one transaction (AC-49), and returns how many it gave. Digests that fail
 // on their own (trade.ErrNotDigested) leave the others' to be committed,
 // counted and pushed, and are returned as the error; any other failure
-// rolls the transaction back and gives none. A panic is returned as its
-// error, its stack with it.
+// rolls the transaction back and gives none. An organisation whose time
+// zone cannot be loaded (*trade.ZoneError) gives none, and is logged as a
+// warning naming it and the zone, not returned as a failure: its spent day
+// is committed, so that comes once a day (AC-66). A panic is returned as
+// its error, its stack with it.
 func digestOrgSafe(ctx context.Context, pool *db.AppPool, orgID string, clock func() time.Time) (n int, err error) {
 	defer recovered("digest organisation "+orgID, &n, &err)
 	var failed error
+	var zone *trade.ZoneError
 	err = db.InOrg(ctx, pool, orgID, func(tx pgx.Tx) error {
 		var err error
 		n, err = digestDue(ctx, tx, clock())
-		if errors.Is(err, trade.ErrNotDigested) {
+		switch {
+		case errors.As(err, &zone):
+			return nil
+		case errors.Is(err, trade.ErrNotDigested):
 			failed = err
 			return nil
 		}
 		return err
 	})
+	if zone != nil {
+		logging.Warn(ctx, "notify: digest: time zone cannot be loaded", logging.Org(orgID), logging.TimeZone(zone.Zone))
+	}
 	if err != nil {
 		return 0, fmt.Errorf("digest organisation %s: %w", orgID, err)
 	}
````

````diff
diff --git a/src/server/internal/trade/digest.go b/src/server/internal/trade/digest.go
index bad5f57..11e47bf 100644
--- a/src/server/internal/trade/digest.go
+++ b/src/server/internal/trade/digest.go
@@ -33,6 +33,21 @@ const digestSettle = time.Minute
 // and what it would have listed comes in its next digest.
 var ErrNotDigested = errors.New("trade: some digests could not be given")
 
+// ZoneError is DigestDue's error for an organisation whose stored time
+// zone, Zone, cannot be loaded (AC-66): it gave no digest, and spent the
+// day (notice.SpendDigestDay), which the caller commits, so the notifier
+// meets the organisation, and warns about it, once a day.
+type ZoneError struct {
+	Zone string
+	Err  error
+}
+
+func (e *ZoneError) Error() string {
+	return fmt.Sprintf("time zone %q cannot be loaded: %v", e.Zone, e.Err)
+}
+
+func (e *ZoneError) Unwrap() error { return e.Err }
+
 // digestWindow is what every digest of one DigestDue looks at: the local
 // day, from today to last, both YYYY-MM-DD, the instant until which a
 // listing must have been created, and now, at which the rules run.
@@ -62,8 +77,10 @@ type digestWindow struct {
 // window it would have covered left where it was, so a subscription that
 // keeps failing is tried once a day, not at every tick, and its listings
 // roll into its next digest. The error then wraps ErrNotDigested and every
-// person's error, and the count is of the digests that stand. Any other
-// error leaves tx to be rolled back.
+// person's error, and the count is of the digests that stand. An
+// organisation whose time zone cannot be loaded gives none and returns a
+// *ZoneError, its day spent in tx, to be committed. Any other error leaves
+// tx to be rolled back.
 func DigestDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
 	return digestDue(ctx, tx, now, digest)
 }
@@ -80,7 +97,12 @@ func digestDue(ctx context.Context, tx pgx.Tx, now time.Time, one digestFunc) (i
 	}
 	loc, err := roster.Location(o.TimeZone)
 	if err != nil {
-		return 0, err
+		// The local time is unknown, so no digest is due; the day is spent
+		// so that the notifier meets the organisation once a day (AC-66).
+		if _, serr := notice.SpendDigestDay(ctx, tx, now); serr != nil {
+			return 0, errors.Join(err, serr)
+		}
+		return 0, &ZoneError{Zone: o.TimeZone, Err: err}
 	}
 	local := now.In(loc)
 	w := digestWindow{today: local.Format(time.DateOnly), last: local.AddDate(0, 0, digestDays-1).Format(time.DateOnly),
````

````diff
diff --git a/src/server/internal/trade/sweep.go b/src/server/internal/trade/sweep.go
index 1a6788e..ae55faf 100644
--- a/src/server/internal/trade/sweep.go
+++ b/src/server/internal/trade/sweep.go
@@ -155,7 +155,10 @@ func Sweep(ctx context.Context, pool *db.AppPool, now time.Time) (int, error) {
 // SweepOrgs expires the due listings of each organisation in orgs at now,
 // each in its own transaction, so that one organisation's failure leaves
 // the others' expiries. It stops before the next organisation once ctx
-// ends. It returns how many it expired and every failure.
+// ends. It returns how many it expired and every failure. An organisation
+// whose stored time zone cannot be loaded has its listings expired all the
+// same, as the cutoff is an instant, and is logged as a warning naming it
+// and the zone (AC-66).
 func SweepOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
 	total := 0
 	var errs []error
@@ -165,8 +168,16 @@ func SweepOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []stri
 		}
 		n := 0
 		var failed error
+		var zone string
+		var unloadable bool
 		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
-			var err error
+			o, err := org.Get(ctx, tx)
+			if err != nil {
+				return err
+			}
+			if _, err := roster.Location(o.TimeZone); err != nil {
+				zone, unloadable = o.TimeZone, true
+			}
 			n, err = ExpireDue(ctx, tx, now)
 			if errors.Is(err, ErrListingsFailed) {
 				// The rest expired: commit them.
@@ -174,6 +185,9 @@ func SweepOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []stri
 			}
 			return err
 		})
+		if unloadable {
+			logging.Warn(ctx, "trade: sweep: time zone cannot be loaded", logging.Org(id), logging.TimeZone(zone))
+		}
 		if err != nil {
 			errs = append(errs, fmt.Errorf("sweep organisation %s: %w", id, err))
 			continue
````

- [ ] **Step 4: Document it**

`src/server/README.md`: the sweep's and the notifier's settings rows, and rule 6.

````diff
diff --git a/src/server/README.md b/src/server/README.md
index ffe7716..bf8b111 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -146,8 +146,8 @@ and refuses to start on a bad one:
 | `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through at an organisation that has not connected its own LINE Official Account in Settings (`PUT /api/v1/settings/line`); once it has, linking uses the organisation's channel. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as each channel's callback URL. |
 | `VEIN_TLS_CACHE_DIR` | unset: plain HTTP | Production: serve HTTPS on `VEIN_HTTPS_ADDR` with a Let's Encrypt certificate for each organisation's address, kept in this directory, which must survive restarts; serve creates it (mode 0700) and refuses to start if it cannot write there. `VEIN_ADDR` then defaults to `:80` and only answers the certificate challenges and redirects an organisation's address to HTTPS (any other Host gets 404). HTTPS needs TLS 1.2 or later. A certificate is asked for only for `<slug>.<base domain>` with a slug an organisation has. Every HTTPS answer carries `Strict-Transport-Security`. Not with the base domain `localhost` or `VEIN_WEB_DEV_URL`. |
 | `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
-| `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. |
-| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. |
+| `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. An organisation whose stored time zone the server cannot load is swept all the same, with a warning naming it and the zone (AC-66). |
+| `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. An organisation whose stored time zone the server cannot load gets no digest, and a warning naming it and the zone, once a day (AC-66). |
 | `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration of at least `1s`, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one, and an organisation where some people fail to erase keeps the others' erasures. A shutdown during a round lets the organisation in progress finish and commit, for up to ten seconds, and skips the rest. |
 | `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
@@ -421,7 +421,7 @@ rules; where the code departs from one, the rule names the exception.
    organisation for a subdomain before anyone signs in and returns only its
    ID; `orgs_with_due_listings` (migration 0020), which finds the
    organisations the cutoff sweep must visit and returns only their IDs, as
-   an array; `orgs_with_notice_work` (migration 0021), which finds the
+   an array; `orgs_with_notice_work` (migrations 0021 and 0027), which finds the
    organisations the notifier must visit, as `orgs_with_due_listings`
    does; `orgs_with_lapsed_people` (migration 0022), which finds the
    organisations with someone the anonymiser must erase, as they do; and
````

- [ ] **Step 5: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./internal/trade/ ./internal/notify/ ./internal/notice/ ./internal/db/ ./internal/logging/`.

Expected: `ok` for each package.

- [ ] **Step 6: Commit**

```bash
git add src/server
git commit -m "VEIN-NNN feat(notify): warn about a time zone the server cannot load"
```

---

## Task 8: Clear expired sign-ins every hour and check the story in CI

**Delivers:** AC-67 in full; this story whole in CI's coverage step (the roadmap's rule for a plan's last ticket). **Files:** `src/server/internal/db/migrations/0028_expired_sign_ins.sql` (new), `migration_pins_test.go`, `db_test.go`, `internal/pdpa/sign_ins.go` (new), `anonymiser.go`, `pdpa.go`, `sign_ins_test.go` (new), `cmd/vein-api/sign_ins_test.go` (new), `main.go`, `vein069_qa_acceptance_test.go`, `.github/workflows/ci.yml`, `src/server/README.md`, `src/deploy/README.md`, `src/deploy/vein.env.example`.

- [ ] **Step 1: Write the failing tests**

`TestAC67TheHourlyRoundClearsExpiredSignIns` stores, for Ann, sessions that expired two days and a day and a minute ago, one that expired 23 hours ago and a live one, and link requests that expired a day and a minute ago, a minute ago, and that are pending; it wants `SignInOrgs` and `DueOrgs` to list her organisation and not one whose only session is live, one round to delete exactly the first three, and the count logged. `TestAC67ServeClearsExpiredSignIns` runs `serve` itself on a scratch database, on the real clock and its default list, and wants a session that expired 25 hours ago deleted and a live one kept. `TestVEIN069…` wants this story's `all` line.

`src/server/cmd/vein-api/sign_ins_test.go` (new):

````go
package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// AC-67: serve itself, on the real clock and with no organisation list of
// its own, deletes a session that expired more than a day ago in an
// organisation with no one to anonymise, and leaves a live one. It serves a
// scratch database of its own, so the round touches no other test's
// sessions.
func TestAC67ServeClearsExpiredSignIns(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	scratch := scratchDatabase(t, admin)
	owner, err := db.Open(ctx, withDatabase(t, admin.Config().ConnString(), scratch))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Migrate(ctx, owner)
	owner.Close()
	if err != nil {
		t.Fatal(err)
	}
	appURL := withDatabase(t, app.Config().ConnString(), scratch)
	pool, err := db.OpenApp(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	o, err := org.CreateOrg(ctx, pool, "Sign-in Hospital")
	if err != nil {
		t.Fatal(err)
	}
	var expired, live string
	if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
		ward, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		ann, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N0001", Name: "Ann", TrackID: nursing.ID,
			RankID: nursing.Ranks[0].ID, HomeUnitID: ward.ID})
		if err != nil {
			return err
		}
		const session = `INSERT INTO sessions (person_id, token_hash, created_at, expires_at)
			VALUES ($1, sha256(gen_random_uuid()::text::bytea), now() - interval '14 days', now() + $2::interval)
			RETURNING id::text`
		if err := tx.QueryRow(ctx, session, ann.ID, "-25 hours").Scan(&expired); err != nil {
			return err
		}
		return tx.QueryRow(ctx, session, ann.ID, "1 hour").Scan(&live)
	}); err != nil {
		t.Fatal(err)
	}
	kept := func(t *testing.T, id string) bool {
		t.Helper()
		var n int
		if err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE id = $1", id).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}

	_, stop, done := startServe(t, envOf(map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_ADDR": "127.0.0.1:0",
		"VEIN_ANONYMISE_INTERVAL": "1h"}))
	deadline := time.Now().Add(waitLimit)
	for kept(t, expired) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve = %v, want nil", err)
	}
	t.Run("AC-67/the session that expired more than a day ago is deleted", func(t *testing.T) {
		if kept(t, expired) {
			t.Error("the session that expired 25 hours ago is kept")
		}
	})
	t.Run("AC-67/the live session is untouched", func(t *testing.T) {
		if !kept(t, live) {
			t.Error("the live session is deleted")
		}
	})
}
````

````diff
diff --git a/src/server/cmd/vein-api/vein069_qa_acceptance_test.go b/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
index d6c6841..b692cd7 100644
--- a/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/vein069_qa_acceptance_test.go
@@ -139,6 +139,7 @@ func TestVEIN069QATheCheckJobRunsEveryContributorCheck(t *testing.T) {
 		"pnpm test:e2e",
 		`ac_coverage.py --story "$story"`,
 		"coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1",
+		"coverage all docs/stories/2026-10-18-data-safety.md || status=1",
 		"--check",
 		"src/web/test-results/vitest.json",
 		"src/web/test-results/playwright.json",
````

`src/server/internal/pdpa/sign_ins_test.go` (new):

````go
package pdpa_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// session stores a session of Ann's in the fixture's organisation that
// expires at expires, and returns its ID.
func (f fixture) session(t *testing.T, expires time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO sessions (person_id, token_hash, created_at, expires_at)
			VALUES ($1, sha256(gen_random_uuid()::text::bytea), $2::timestamptz - interval '14 days', $2)
			RETURNING id::text`, f.ann.ID, expires).Scan(&id)
	})
	return id
}

// linkRequest stores a LINE link request of Ann's, from her session
// sessionID, that expires at expires, and returns its ID.
func (f fixture) linkRequest(t *testing.T, sessionID string, expires time.Time) string {
	t.Helper()
	var id string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at)
			VALUES ($1, $2, sha256(gen_random_uuid()::text::bytea), $3::timestamptz - interval '10 minutes', $3)
			RETURNING id::text`, f.ann.ID, sessionID, expires).Scan(&id)
	})
	return id
}

// kept reports whether table still holds the row id in the fixture's
// organisation.
func (f fixture) kept(t *testing.T, table, id string) bool {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE id = $1", id).Scan(&n)
	})
	return n == 1
}

// AC-67: the anonymiser's hourly round deletes the sessions and LINE link
// requests that expired more than a day ago, and leaves a live session, a
// pending link request, and those that expired less than a day ago.
func TestAC67TheHourlyRoundClearsExpiredSignIns(t *testing.T) {
	pool := testdb.New(t)
	f, live := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	now := time.Now()
	current := f.session(t, now.Add(13*24*time.Hour))
	type row struct{ table, id string }
	gone := []row{
		{"sessions", f.session(t, now.Add(-48*time.Hour))},
		{"sessions", f.session(t, now.Add(-pdpa.SignInGrace-time.Minute))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(-pdpa.SignInGrace-time.Minute))},
	}
	stays := []row{
		{"sessions", current},
		{"sessions", f.session(t, now.Add(-23*time.Hour))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(9*time.Minute))},
		{"line_link_requests", f.linkRequest(t, current, now.Add(-time.Minute))},
	}
	live.session(t, now.Add(time.Hour))

	t.Run("AC-67/the anonymiser visits an organisation with expired sign-ins and no one to anonymise", func(t *testing.T) {
		for name, list := range map[string]func(context.Context, *db.AppPool, time.Time) ([]string, error){
			"SignInOrgs": pdpa.SignInOrgs, "DueOrgs": pdpa.DueOrgs,
		} {
			orgs, err := list(ctx, pool, now)
			if err != nil || !slices.Contains(orgs, f.org.ID) || slices.Contains(orgs, live.org.ID) {
				t.Errorf("%s lists f %v, live %v (%v); want only f", name, slices.Contains(orgs, f.org.ID),
					slices.Contains(orgs, live.org.ID), err)
			}
		}
	})

	var logs syncBuffer
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	due := func(context.Context, time.Time) ([]string, error) { return []string{f.org.ID}, nil }
	wait := pdpa.StartAnonymiser(rctx, pool, time.Hour, func() time.Time { return now }, due,
		slog.New(slog.NewTextHandler(&logs, nil)))
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "pdpa: cleared expired sign-ins") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()

	t.Run("AC-67/a session and a link request that expired more than a day ago are deleted", func(t *testing.T) {
		for _, r := range gone {
			if f.kept(t, r.table, r.id) {
				t.Errorf("%s %s is kept", r.table, r.id)
			}
		}
	})
	t.Run("AC-67/a live session, a pending link request and those that expired within the day are untouched", func(t *testing.T) {
		for _, r := range stays {
			if !f.kept(t, r.table, r.id) {
				t.Errorf("%s %s is deleted", r.table, r.id)
			}
		}
	})
	t.Run("AC-67/the round logs how many it deleted", func(t *testing.T) {
		if out := logs.String(); !strings.Contains(out, `msg="pdpa: cleared expired sign-ins" count=3`) {
			t.Errorf("logs = %q, want the three deletions counted", out)
		}
	})
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC67|TestVEIN069' ./internal/pdpa/ ./cmd/vein-api/`

Expected: FAIL: `internal/pdpa`'s tests do not build; `serve` keeps the expired session; the check job lacks this story's line. From the replay:

```
internal/pdpa/sign_ins_test.go:69:43: undefined: pdpa.SignInGrace
internal/pdpa/sign_ins_test.go:82:23: undefined: pdpa.SignInOrgs
internal/pdpa/sign_ins_test.go:82:51: undefined: pdpa.DueOrgs
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/pdpa [build failed]
--- FAIL: TestAC67ServeClearsExpiredSignIns (30.52s)
        sign_ins_test.go:95: the session that expired 25 hours ago is kept
--- FAIL: TestVEIN069QATheCheckJobRunsEveryContributorCheck (0.00s)
    vein069_qa_acceptance_test.go:149: VEIN-069/the check job does not run "coverage all docs/stories/2026-10-18-data-safety.md || status=1"
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api
```

- [ ] **Step 3: Make it pass**

Migration 0028 (the indexes and `orgs_with_expired_sign_ins`), its pin and the guard's review. `sign_ins.go` holds the clearing and the lists; `StartAnonymiser`'s round clears after it anonymises, with the same organisations and the same `now`, and its default list becomes `DueOrgs`. CI's step gets this story's line.

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
index 18a4a7b..7c9d9ad 100644
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -147,6 +147,7 @@ jobs:
           }
           status=0
           coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
+          coverage all docs/stories/2026-10-18-data-safety.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

````diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index 672fe76..8c01ade 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -24,7 +24,9 @@
 //	                  notification work (reminders, digests, LINE pushes)
 //	                  every VEIN_NOTIFY_INTERVAL, pushing to LINE only with
 //	                  VEIN_LINE_PUSH=on; and it anonymises the staff
-//	                  deactivated a year ago every VEIN_ANONYMISE_INTERVAL
+//	                  deactivated a year ago, and deletes the sessions and
+//	                  LINE link requests that expired a day ago, every
+//	                  VEIN_ANONYMISE_INTERVAL
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api version  print the build's version
@@ -251,8 +253,9 @@ func migrate(ctx context.Context, getenv func(string) string) error {
 // down within shutdownTimeout (see serveOn). It returns nil after a clean
 // shutdown. Once it listens, and until it returns, it expires listings at
 // their cutoff every sweepInterval, does the notification work every
-// notifyInterval, and anonymises the staff deactivated a year ago every
-// anonymiseInterval, unless one is 0.
+// notifyInterval, and anonymises the staff deactivated a year ago, and
+// deletes the sessions and LINE link requests that expired a day ago,
+// every anonymiseInterval, unless one is 0.
 //
 // serve opens its listener with listen, given ctx. If ready is not nil,
 // serve calls it with the address it listens on before it accepts
@@ -537,7 +540,8 @@ func notifyInterval(getenv func(string) string) (time.Duration, error) {
 }
 
 // anonymiseInterval returns how often serve anonymises the staff
-// deactivated a year ago (AC-61), from VEIN_ANONYMISE_INTERVAL: a Go
+// deactivated a year ago (AC-61), and deletes the expired sign-ins
+// (AC-67), from VEIN_ANONYMISE_INTERVAL: a Go
 // duration of at least a second, pdpa.Every when unset, and 0 to turn the
 // anonymiser off. It returns an error naming the variable if it is not a
 // duration, is negative, or is under a second, which would run the
````

````diff
diff --git a/src/server/internal/db/db_test.go b/src/server/internal/db/db_test.go
index 272474a..3bafc4f 100644
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -180,6 +180,14 @@ var reviewedDefiners = map[string]definer{
 			"(SELECT 1 FROM public.persons p WHERE p.org_id = a.org_id AND p.id = p_person AND p.erased_at IS NOT NULL) " +
 			"RETURNING 1) SELECT count(*)::integer FROM e ",
 		returns: "integer", writes: true},
+	// orgs_with_expired_sign_ins: the organisations with a session or a
+	// LINE link request that expired before p_before, for the anonymiser's
+	// round to clear; only their IDs, in an array (migration 0028, AC-67).
+	"public.orgs_with_expired_sign_ins(timestamp with time zone)": {
+		source: " SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT s.org_id FROM public.sessions s WHERE " +
+			"s.expires_at < p_before UNION ALL SELECT r.org_id FROM public.line_link_requests r WHERE r.expires_at < " +
+			"p_before) w ",
+		returns: "uuid[]"},
 }
 
 // appendOnlyTables are the tenant tables whose rows are never changed or
````

````diff
diff --git a/src/server/internal/db/migration_pins_test.go b/src/server/internal/db/migration_pins_test.go
index 3ea394f..ebe8120 100644
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -43,6 +43,7 @@ var migrationPins = map[string]string{
 	"0025_erase_audit_reasons.sql":   "cf7507ce8e9ce644ae30d289936de999f444f0fa7518097df180006e7f15f910",
 	"0026_check_time_zones.sql":      "d1b12074f0cc804dbbba6defa913217e526aff3f04166ceaea1bb2aaa95d314b",
 	"0027_digest_zone_warning.sql":   "439c5ae23b1592e032311c66962770b8a49a2cb6a8c651bfedf1e70b98470013",
+	"0028_expired_sign_ins.sql":      "e4a8c57027408dd1fc4e002793f0e3136aeb747cc6380582a1fd9347d1b7c5ea",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
````

`src/server/internal/db/migrations/0028_expired_sign_ins.sql` (new):

````sql
-- Vein keeps no sign-in data longer than it needs (AC-67). A session
-- (0007) ends at expires_at and a LINE link request (0010) ten minutes
-- after it began, but until now neither row was ever deleted. The
-- anonymiser's hourly round (internal/pdpa) now deletes, in each
-- organisation, the sessions and link requests that expired more than a
-- day ago; the day keeps a row that has only just expired for whoever is
-- looking into a sign-in problem.
--
-- The round finds the rows by expires_at, across organisations and then in
-- one; these indexes serve both.
CREATE INDEX sessions_expiry ON sessions (expires_at);
CREATE INDEX line_link_requests_expiry ON line_link_requests (expires_at);

-- The round works in one organisation's transaction at a time, so it first
-- needs to know which organisations have a session or a link request that
-- expired before p_before, which row-level security hides from it outside
-- them. orgs_with_expired_sign_ins returns their IDs as an array, empty for
-- none, and nothing else. It is reviewed as orgs_with_lapsed_people (0022)
-- is: SECURITY DEFINER, its tables named with their schema, search_path
-- pinned, executable by vein_app alone, and its body pinned by the tenant
-- guard (reviewedDefiners in internal/db/db_test.go).
CREATE FUNCTION orgs_with_expired_sign_ins(p_before timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT s.org_id FROM public.sessions s WHERE s.expires_at < p_before UNION ALL SELECT r.org_id FROM public.line_link_requests r WHERE r.expires_at < p_before) w $$;
REVOKE ALL ON FUNCTION orgs_with_expired_sign_ins(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_expired_sign_ins(timestamptz) TO vein_app;
````

````diff
diff --git a/src/server/internal/pdpa/anonymiser.go b/src/server/internal/pdpa/anonymiser.go
index 6066550..950e1f1 100644
--- a/src/server/internal/pdpa/anonymiser.go
+++ b/src/server/internal/pdpa/anonymiser.go
@@ -14,8 +14,10 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
 )
 
-// Every is how often the server looks for people to anonymise: a person
-// is anonymised within an hour of the year after their deactivation.
+// Every is how often the server looks for people to anonymise and sign-ins
+// to clear: a person is anonymised within an hour of the year after their
+// deactivation, and a session or a LINE link request deleted within an hour
+// of the day after it expired.
 const Every = time.Hour
 
 // anonymiseLapsed erases an organisation's lapsed people in tx at now; a
@@ -111,16 +113,19 @@ func recovered[T any](what string, result *T, err *error) {
 	}
 }
 
-// OrgLister returns the organisations to anonymise in at now.
+// OrgLister returns the organisations to anonymise in, and to clear the
+// expired sign-ins of, at now.
 type OrgLister func(ctx context.Context, now time.Time) ([]string, error)
 
 // StartAnonymiser anonymises the lapsed people of the organisations due
-// lists at once and then every interval, with clock's time, until ctx ends
-// (AC-61). It logs how many it erased, if any, and its failures, a panic
-// among them with its stack, and carries on; once ctx ends it leaves out
-// only the errors of the shutdown itself. A nil due lists every
-// organisation LapsedOrgs finds. It returns a function that waits for it
-// to stop, so the caller closes pool only after it has. It refuses an
+// lists (AC-61), and then deletes their sessions and LINE link requests
+// that expired more than SignInGrace ago (AC-67), at once and then every
+// interval, with clock's time, until ctx ends. It logs how many people it
+// erased and how many sign-ins it deleted, each if any, and its failures,
+// a panic among them with its stack, and carries on; once ctx ends it
+// leaves out only the errors of the shutdown itself. A nil due lists every
+// organisation DueOrgs finds. It returns a function that waits for it to
+// stop, so the caller closes pool only after it has. It refuses an
 // interval that is not positive: it logs the error, runs no round, and
 // returns a function that returns at once.
 func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Duration, clock func() time.Time,
@@ -131,7 +136,7 @@ func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Durati
 		return func() {}
 	}
 	if due == nil {
-		due = func(ctx context.Context, now time.Time) ([]string, error) { return LapsedOrgs(ctx, pool, now) }
+		due = func(ctx context.Context, now time.Time) ([]string, error) { return DueOrgs(ctx, pool, now) }
 	}
 	done := make(chan struct{})
 	go func() {
@@ -139,13 +144,21 @@ func StartAnonymiser(ctx context.Context, pool *db.AppPool, interval time.Durati
 		tick := time.NewTicker(interval)
 		defer tick.Stop()
 		for {
-			n, err := anonymiseOnce(ctx, pool, clock(), due)
+			now := clock()
+			orgs, n, err := anonymiseOnce(ctx, pool, now, due)
 			if n > 0 {
 				logging.Info(ctx, "pdpa: anonymised people", logging.Count(n))
 			}
 			if err := failures(ctx, err); err != nil {
 				logging.Error(ctx, "pdpa: anonymise", err)
 			}
+			n, err = clearOnce(ctx, pool, now, orgs)
+			if n > 0 {
+				logging.Info(ctx, "pdpa: cleared expired sign-ins", logging.Count(n))
+			}
+			if err := failures(ctx, err); err != nil {
+				logging.Error(ctx, "pdpa: clear expired sign-ins", err)
+			}
 			select {
 			case <-ctx.Done():
 				return
@@ -177,15 +190,22 @@ func failures(ctx context.Context, err error) error {
 	return errors.Join(kept...)
 }
 
-// anonymiseOnce anonymises in the organisations due lists at now. It
-// returns a panic outside an organisation, in due, as an error with its
-// stack, since nothing above the anonymiser's goroutine would recover it
-// and the process would end.
-func anonymiseOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (n int, err error) {
+// anonymiseOnce anonymises in the organisations due lists at now, and
+// returns them. It returns a panic outside an organisation, in due, as an
+// error with its stack, since nothing above the anonymiser's goroutine
+// would recover it and the process would end.
+func anonymiseOnce(ctx context.Context, pool *db.AppPool, now time.Time, due OrgLister) (orgs []string, n int, err error) {
 	defer recovered("anonymise round", &n, &err)
-	orgs, err := due(ctx, now)
-	if err != nil {
-		return 0, err
+	if orgs, err = due(ctx, now); err != nil {
+		return nil, 0, err
 	}
-	return AnonymiseOrgs(ctx, pool, now, orgs)
+	n, err = AnonymiseOrgs(ctx, pool, now, orgs)
+	return orgs, n, err
+}
+
+// clearOnce clears the expired sign-ins of orgs at now, as clearOrgs does.
+// It returns a panic as an error with its stack, as anonymiseOnce does.
+func clearOnce(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (n int, err error) {
+	defer recovered("clear expired sign-ins round", &n, &err)
+	return clearOrgs(ctx, pool, now, orgs)
 }
````

````diff
diff --git a/src/server/internal/pdpa/pdpa.go b/src/server/internal/pdpa/pdpa.go
index 42095d8..5c11c14 100644
--- a/src/server/internal/pdpa/pdpa.go
+++ b/src/server/internal/pdpa/pdpa.go
@@ -2,7 +2,9 @@
 // Personal Data Protection Act (AC-61): Export gathers everything Vein holds
 // about them; Erase deletes what is theirs alone and anonymises their row,
 // keeping the names the audit log copied in; and AnonymiseLapsed erases the
-// staff deactivated a year ago. The audit log itself is kept for the life
+// staff deactivated a year ago. The same hourly round deletes the sessions
+// and LINE link requests that expired more than a day ago
+// (ClearExpiredSignIns, AC-67). The audit log itself is kept for the life
 // of the contract and never changed (migration 0008), but for the
 // free-text reasons an erased person wrote, which read ErasedReason
 // (migration 0025, AC-65).
````

`src/server/internal/pdpa/sign_ins.go` (new):

````go
package pdpa

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// SignInGrace is how long Vein keeps a session or a LINE link request
// after it expires; the anonymiser's round deletes those that expired
// earlier (AC-67).
const SignInGrace = 24 * time.Hour

// ClearExpiredSignIns deletes, in the organisation tx is scoped to, the
// sessions and LINE link requests that expired more than SignInGrace
// before now, and returns how many it deleted. A link request of a session
// it deletes goes with the session and is not counted.
func ClearExpiredSignIns(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	n := 0
	for _, stmt := range []string{
		"DELETE FROM line_link_requests WHERE expires_at < $1",
		"DELETE FROM sessions WHERE expires_at < $1",
	} {
		tag, err := tx.Exec(ctx, stmt, now.Add(-SignInGrace))
		if err != nil {
			return 0, fmt.Errorf("clear expired sign-ins: %w", err)
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// SignInOrgs returns the organisations with a session or a LINE link
// request that expired more than SignInGrace before now, through
// orgs_with_expired_sign_ins (migration 0028), which row-level security
// does not hide them from.
func SignInOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	var ids []string
	if err := pool.QueryRow(ctx, "SELECT public.orgs_with_expired_sign_ins($1)::text[]", now.Add(-SignInGrace)).
		Scan(&ids); err != nil {
		return nil, fmt.Errorf("organisations with expired sign-ins: %w", err)
	}
	return ids, nil
}

// DueOrgs returns the organisations the anonymiser has work in at now:
// someone to anonymise, as LapsedOrgs finds, or sign-in data to clear, as
// SignInOrgs finds; each once.
func DueOrgs(ctx context.Context, pool *db.AppPool, now time.Time) ([]string, error) {
	lapsed, err := LapsedOrgs(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	expired, err := SignInOrgs(ctx, pool, now)
	if err != nil {
		return nil, err
	}
	ids := slices.Concat(lapsed, expired)
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// clearOrgs clears the expired sign-in data of each organisation of orgs
// at now, as ClearExpiredSignIns does, each in its own transaction, so one
// organisation's failure leaves the others' deletions. Once ctx ends it
// stops before the next organisation, returning an error that names it and
// wraps ctx's error. It returns how many it deleted and every failure,
// naming its organisation.
func clearOrgs(ctx context.Context, pool *db.AppPool, now time.Time, orgs []string) (int, error) {
	total := 0
	var errs []error
	for i, id := range orgs {
		if ctx.Err() != nil {
			errs = append(errs, fmt.Errorf("clear expired sign-ins: stopped before organisation %s, %d of %d left: %w",
				id, len(orgs)-i, len(orgs), ctx.Err()))
			break
		}
		n := 0
		err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
			var err error
			n, err = ClearExpiredSignIns(ctx, tx, now)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("clear expired sign-ins of organisation %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}
````

- [ ] **Step 4: Document it**

`src/server/README.md` (the `VEIN_ANONYMISE_INTERVAL` row, the layout row, rule 6), `src/deploy/README.md` (the anonymiser) and `vein.env.example`.

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index f19a34c..954b788 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -1137,7 +1137,9 @@ answers.
      deactivated a year ago or more: when vein-api starts and then every
      `VEIN_ANONYMISE_INTERVAL` (default 1h; `0` turns it off). It takes a
      duration of at least `1s` with its unit; any other value stops
-     vein-api. Its erasures cannot be undone either. To pause it, set
+     vein-api. Its erasures cannot be undone either. Each run also
+     deletes the sessions and LINE link requests that expired more than a
+     day ago (AC-67), so pausing it keeps those too. To pause it, set
      `VEIN_ANONYMISE_INTERVAL=0` in `vein.env`, restart vein-api and
      check `systemctl is-active` as in step 3.
 
````

````diff
diff --git a/src/deploy/vein.env.example b/src/deploy/vein.env.example
index 74a5cf6..20448cf 100644
--- a/src/deploy/vein.env.example
+++ b/src/deploy/vein.env.example
@@ -36,5 +36,7 @@ VEIN_LOG_FORMAT=json
 # PDPA (AC-61): Vein erases the staff deactivated a year ago or more when
 # vein-api starts and then every VEIN_ANONYMISE_INTERVAL (default 1h; at
 # least 1s, or 0 to turn it off), a duration with its unit; any other
-# value stops vein-api at start. An erasure cannot be undone.
+# value stops vein-api at start. An erasure cannot be undone. Each run also
+# deletes the sessions and LINE link requests that expired more than a day
+# ago (AC-67).
 #VEIN_ANONYMISE_INTERVAL=1h
````

````diff
diff --git a/src/server/README.md b/src/server/README.md
index bf8b111..b45318e 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -148,7 +148,7 @@ and refuses to start on a bad one:
 | `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
 | `VEIN_SWEEP_INTERVAL` | `1m` | How often the server expires the listings whose trade cutoff has come, in every organisation: a Go duration, such as `30s` or `1m`, or `0` to turn the sweep off. The sweep starts once the server listens. A failed sweep is logged and tried again at the next one. An organisation whose stored time zone the server cannot load is swept all the same, with a warning naming it and the zone (AC-66). |
 | `VEIN_NOTIFY_INTERVAL` | `30s` | How often the server does the notification work of every organisation with some: reminding whoever a trade waits on 12 hours before its cutoff, giving the daily digests whose time has come, and pushing the notices that wait for LINE. A Go duration, or `0` to turn the notifier off. It starts once the server listens; a failed round is logged and tried again at the next one. An organisation whose stored time zone the server cannot load gets no digest, and a warning naming it and the zone, once a day (AC-66). |
-| `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration of at least `1s`, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one, and an organisation where some people fail to erase keeps the others' erasures. A shutdown during a round lets the organisation in progress finish and commit, for up to ten seconds, and skips the rest. |
+| `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration of at least `1s`, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one, and an organisation where some people fail to erase keeps the others' erasures. A shutdown during a round lets the organisation in progress finish and commit, for up to ten seconds, and skips the rest. Each round then deletes, in every organisation, the sessions and LINE link requests that expired more than a day ago (AC-67), and logs how many; `0` turns that off too. |
 | `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
 | `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
@@ -332,7 +332,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/org` | Organisations, the unit tree, trading boundaries, settings and the setup checklist |
 | `internal/track` | Profession tracks and rank ladders |
 | `internal/people` | Staff and unit memberships, and applying an import |
-| `internal/pdpa` | A person's data under PDPA (AC-61): exporting it, erasing it, and anonymising staff deactivated a year ago. A deactivated person cannot sign in, so until they are erased they get their export only through someone who manages people (`GET /api/v1/people/{id}/data`) |
+| `internal/pdpa` | A person's data under PDPA (AC-61): exporting it, erasing it, and anonymising staff deactivated a year ago; and deleting the sessions and LINE link requests that expired more than a day ago (AC-67). A deactivated person cannot sign in, so until they are erased they get their export only through someone who manages people (`GET /api/v1/people/{id}/data`) |
 | `internal/sheet` | Reading the first sheet of an `.xlsx` file within set bounds, which both imports share |
 | `internal/staffimport` | Reading an `.xlsx` staff list and matching its tracks, ranks and units |
 | `internal/roster` | Rosters and shifts: months, shift times in the organisation's time zone, the checks a shift passes, and what an import does |
@@ -417,14 +417,17 @@ rules; where the code departs from one, the rule names the exception.
    of `orgs`, is executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`,
    then `GRANT EXECUTE … TO vein_app`), and returns no more than its
    purpose needs, and not a set; the guard pins its body and all of these.
-   There are five: `org_by_slug` (migration 0006), which finds the
+   There are six: `org_by_slug` (migration 0006), which finds the
    organisation for a subdomain before anyone signs in and returns only its
    ID; `orgs_with_due_listings` (migration 0020), which finds the
    organisations the cutoff sweep must visit and returns only their IDs, as
    an array; `orgs_with_notice_work` (migrations 0021 and 0027), which finds the
    organisations the notifier must visit, as `orgs_with_due_listings`
    does; `orgs_with_lapsed_people` (migration 0022), which finds the
-   organisations with someone the anonymiser must erase, as they do; and
+   organisations with someone the anonymiser must erase, as they do;
+   `orgs_with_expired_sign_ins` (migration 0028), which finds the
+   organisations with a session or a LINE link request the anonymiser's
+   round must delete, as they do; and
    `erase_audit_reasons` (migration 0025), the one that writes, which marks
    the free-text reasons in the audit events of an erased person of the
    organisation the transaction is scoped to as `(erased)`, and returns
````

- [ ] **Step 5: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./internal/pdpa/ ./internal/db/`, then `go test -count=1 -run 'TestAC67|TestVEIN069|TestAC61|TestVEIN112' ./cmd/vein-api/`.

Expected: `ok` for each. Then the whole module, `go test -race -count=1 ./...`, and the web's checks, as CI runs them.

- [ ] **Step 6: Commit**

```bash
git add src/server src/deploy .github/workflows/ci.yml
git commit -m "VEIN-NNN feat(pdpa): clear expired sign-ins every hour; check the data-safety story in CI"
```

---

## AC coverage

| AC | Finished by | Deferred to |
|---|---|---|
| AC-63 | Task 2 | — |
| AC-64 | Task 4 | Task 3 delivers the API and LINE; the app's words go to Task 4 |
| AC-65 | Task 5 | — |
| AC-66 | Task 7 | Task 6 delivers the writes; the warnings go to Task 7 |
| AC-67 | Task 8 | — |

## Not in this plan

- **Plans 2 to 6.** They land after this plan and re-check against it.
  Plan 2 (AC-71) replaces `create-org`'s flag parsing and lists its
  flags in an error: its re-check must add `-time-zone` (Task 6). Plans
  2 to 4 keep the coverage step's form Task 1 gives and each add one
  `coverage all` line. Plan 3 changes `openapi.json` and `schema.ts` for
  paged lists; Tasks 2 and 3's hunks there touch other operations. None
  of Plans 2 to 4 adds a migration.
- **A backfill** for people erased before migration 0025 (D7).
- **Re-checking stored time zones**: 0026 checks writes only; a stored
  zone the server cannot load is warned about (Task 7), not refused.
- **Clearing other expired data**: an unused one-time code stays in
  `credentials` past `code_expires_at` until the next invite or sign-in
  replaces it; it cannot be used, and the story names sessions and link
  requests only.
- **The web's roster editor** shows `shift_traded` through its general
  error words (Task 2); it does not hide the remove button for a traded
  shift.

## Open questions

1. **Does erasure also clear a decider's reason in `listing.approved`,
   `listing.rejected` and `shift.reassigned` events?** The story names
   `listing.released` only. **Recommended: yes** — each is free text the
   erased person wrote, and leaving it would keep what AC-65 removes
   elsewhere (D5).
2. **Is the narrow audit-log exception acceptable?** AC-61 calls the log
   append-only; Task 5 lets one change through, `after.reason` →
   "(erased)" of an erased actor, via a reviewed `VOLATILE SECURITY
   DEFINER` function, with the guard and README rules 5 and 6 updated.
   **Recommended: yes** — the story requires it, and every other change
   stays refused to every role (D6).
3. **Add `-time-zone` to `create-org`?** The story names `create-org` as
   a writer of the zone, which today always writes the default.
   **Recommended: yes**, default `Asia/Bangkok` (D8).
4. **Warn about an unloadable zone once a day for the digest, by spending
   the day?** The alternative warns every 30 seconds. **Recommended:
   yes**; the sweep warns whenever it expires that organisation's
   listings (D9).
5. **Plan 1 takes migrations 0023 to 0028.** **Recommended:** a later
   plan that adds a migration takes the next free number when it is
   delivered (none of Plans 2 to 4 adds one today) (D12).
6. **An import whose apply would delete a shift that changed hands is now
   refused whole with 409 `shift_traded`.** The import already leaves the
   shifts it sees as traded alone; this catches one it does not, such as
   a traded shift whose holder the manager changed afterwards. **Recommended:
   accept** — keeping the trade record matters more than that import; the
   manager fixes the row and imports again (D1).
7. **Clear expired sign-ins in the anonymiser's hourly round, under
   `VEIN_ANONYMISE_INTERVAL`, keeping 24 hours after expiry?** Turning the
   anonymiser off then keeps them too. **Recommended: yes** — no new
   setting, and both are PDPA storage limits (D10).
8. **Does every roster-change cancellation say the roster changed**
   (a change, an import, a roster sent back to Draft, not only a
   removal)? **Recommended: yes** (D4).
9. **Backfill the reasons of people erased before migration 0025?**
   **Recommended: no** — the pilot holds no real staff data yet (D7).
10. **Accept the trigger's cost and the test helper's need?** 0026's
    trigger takes about 10 ms per organisation insert (it scans
    `pg_timezone_names`), about 18 s across a test run's ~1,700 inserts
    and nothing in production; `testdb.PlantTimeZone` needs a superuser
    test owner, as compose and CI have. **Recommended: accept both** (D8).

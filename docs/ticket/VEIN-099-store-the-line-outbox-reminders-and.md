---
id: VEIN-099
title: Store the LINE outbox, reminders and digests
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 1)
acs: [AC-47, AC-48, AC-49, AC-58]
deferred: []
depends_on: [VEIN-098]
status: done
---

# VEIN-099 — Store the LINE outbox, reminders and digests

## Goal

The schema and the notice kinds every later task sends through (D1, D2, D7, D8). Nothing is pushed yet.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-48 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-49 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |
| AC-58 | Task 1 of plan 9 | AC-47, AC-49 → Tasks 3–5 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 1.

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

## Implementation

### Round 1

VEIN-099 is implemented and committed, and all the checks pass. I ran them this round from `src/server` against Postgres at 127.0.0.1:55432, which was already up. Nothing was pushed and nothing contacts LINE.

**Commits:** `d4b5bd3` VEIN-099 feat: store the LINE outbox, reminders and digests (with the two trailers you gave)

**Files:**
- `/home/user/Vein/src/server/internal/db/migrations/0021_notice_delivery.sql` (new). Its SHA-256 `b6992cd7…a875c90c` matches the plan's pin.
- `/home/user/Vein/src/server/internal/db/migration_pins_test.go` (pin added)
- `/home/user/Vein/src/server/internal/db/db_test.go` (adds `orgs_with_notice_work` to `reviewedDefiners`)
- `/home/user/Vein/src/server/internal/notice/notice.go` (`KindTradeReminder`, `KindDigest`, `Kind.ByLINE`, the push state on new notices, `MaxDigested`, `Digest`, `DigestShifts`, `Notice.Count`)
- `/home/user/Vein/src/server/internal/notice/delivery_test.go` (new; the tests carry AC-47, AC-48, AC-49 and AC-58 in their names)

**Checks:**
- Before the code, `go test -count=1 ./internal/notice ./internal/db` failed as the plan expects: build errors for the undefined notice symbols, and the tenant guard rejected the definer it could not find yet.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok.
- The web checks were not run because `src/web` is unchanged.

**Plan deviations:** One. The plan's package doc comment in `notice.go` says notices wait "for internal/push to send it". The plan's own file structure names the notifier `internal/notify`, so I changed the comment to `internal/notify`. Everything else is applied exactly as the plan wrote it, and the plan's diffs applied cleanly on a563035; VEIN-098's changes do not overlap this ticket's files.

**Not done:** None. Pushing, reminders and sending digests belong to Tasks 3 to 5.


### Round 2

All five items (the three Blocking and the two Ride along) are fixed and committed in one commit. The full check run passed. Nothing is held back, nothing was pushed, and none of the three QA files was edited. The QA files all pass unchanged, including all 166 cases in `migration0021_cases.sql`.

**Commits:** `1e66c56` VEIN-099 fix: allowlist LINE kinds, dedupe digests, survive a bad time zone (with your two trailers)

**Files:**
- /home/user/Vein/src/server/internal/notice/notice.go
- /home/user/Vein/src/server/internal/notice/delivery_test.go
- /home/user/Vein/src/server/internal/db/migrations/0021_notice_delivery.sql (edited in place)
- /home/user/Vein/src/server/internal/db/migration_pins_test.go (0021 pin is now `1d6caf0e09c58ca73dbab73112e68cbb036c53debc51c80b440d97d988fef506`)
- /home/user/Vein/src/server/internal/db/db_test.go (the reviewed body of `orgs_with_notice_work` in `reviewedDefiners`)
- /home/user/Vein/src/server/internal/db/notice_work_test.go (new)

**Checks** (run this round from src/server, against Postgres at 127.0.0.1:55432):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 21 packages ok
- I wrote the new tests first and watched them fail for the expected reasons:
  - the unknown kind came back with `ByLINE = true`;
  - the digest counts were 5, 12 and 21 where they should be 3, 1 and 11;
  - the bad zone raised `22023 time zone "Mars/Olympus_Mons" not recognized`.

**Feedback addressed:**
- **Blocking 1 (`ByLINE` was a denylist):** it is now an allowlist of the 12 kinds LINE carries, so any other kind, including an unknown one, gets push state `none`.
  - `TestAC47AC48WhichNoticesLINECarries` now also checks `"trade.unknown"` and `""`.
  - New `TestAC47AC48EveryKindIsStoredInThePushStateGoPicks` reads the kind list from `notifications_kind_check` and the in-app-only kinds from `notifications_in_app_only` in the database. For each kind it checks that `ByLINE` agrees with SQL, then inserts the notice through `RosterPublished`, `Digest` or `About` and checks that the database accepts it in the right push state.
  - The two lists cannot drift apart without that test failing.
- **Blocking 2 (`Digest` did not dedupe):** `Digest` now removes repeats before the empty check and before slicing, keeping each shift where it first appears. It compares IDs ignoring case, since a UUID is the same in either case, and stores the ID as first given.
  - The developer test that passed one shift twelve times now uses 12 distinct IDs.
  - New `TestAC49ADigestCountsEachShiftOnce` covers a mixed list with repeats, one ID given 12 times (total 1), and ten repeats in front of 11 distinct IDs (it names the first ten, total 11).
- **Blocking 3 (one invalid `time_zone` broke `orgs_with_notice_work`):** the digest branch now uses `CASE WHEN o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN … ELSE false END`.
  - A plain `AND`, as the review suggested, still raised in the test: the planner put the costly subquery last. A `CASE` is the documented way to force the order, and the migration comment says why.
  - **Does the app validate the zone on write?** No. No Go code writes `orgs.time_zone`; `org.CreateOrg` takes 0001's default, Asia/Bangkok. The migration comment records this.
  - New `TestAC47AC49ABadTimeZoneStopsNoOneElsesNotices` runs in a scratch database with three organisations: a good one, one with a bad zone that has a subscription, and one with a bad zone that has a pending notice. The function now returns the good one and the pushing one, without raising.
  - I measured the extra cost on the empty test database only: reading `pg_timezone_names` takes about 10 ms. That is untested at real data sizes.
- **Ride along, review 1 (`NOT VALID` then `VALIDATE`):** all seven notifications checks are now added `NOT VALID` and then validated one by one. The constraint names are unchanged, so QA's 7-name count still passes. `push_state_check` and `push_tries_check` moved from column constraints to table constraints so they could be `NOT VALID`.
  - **This does not shorten the lock in practice.** `db.Migrate` runs each file in one transaction (`pgx.BeginFunc`), so the ACCESS EXCLUSIVE lock from the `ALTER TABLE` is held until the file commits, through every `VALIDATE`. I say so in the migration comment.
  - A real gain would need the `VALIDATE` statements in a later migration, and 0022 is already planned as `0022_pdpa.sql`. I left that decision to you.
  - The pin is updated. No test reads the plan's pin text, so the plan is unchanged.
- **Ride along, review 7 (constants):** the seven push states are now exported constants in `notice` (`PushNone`, `PushPending`, `PushSending`, `PushSent`, `PushUnlinked`, `PushNoChannel`, `PushFailed`), each with a doc comment. They are exported because the notifier in Task 3 lives in another package, `internal/notify`.

**Plan deviations:**
- 0021 was edited in place and re-pinned, as you asked.
- The definer's reviewed body in `db_test.go` was updated to match.
- **Shared test database reset:** the shared `vein_test` database already had the old 0021 applied, and the migrator skips a file it has recorded as applied. I reset it with the command in src/server/README.md (drop and recreate `vein_test`). Any other checkout testing against this server needs the same reset.

**Held change:** None. Nothing conflicted with the QA files, so there is no `vein099_held.diff`.

**Not done:**
- The two Carried items (review 5, for VEIN-101, and review 6, for VEIN-103) are left to those tickets, as you asked.
- The uncommitted edits to the three docs/ticket files (VEIN-099, VEIN-101 and VEIN-103) were already in the working tree before I started. I did not touch or stage them.

## QA

### Round 1

**Verdict:** PASS

The full suite passes, nothing is skipped and the coverage check passes. All 166 cases in the sql-tester's migration 0021 script pass. I had to fix one error in the script's fixture setup; none of its expected results were changed. I found no defect in the migration or in the `notice` code.

**Commands** (Postgres at 127.0.0.1:55432 was already up):
- `gofmt -l .` (from src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 21 packages ok, no SKIP lines
- `go test -count=1 -v -run TestAC47AC48AC49AC58Migration0021Cases ./internal/db/` → exit 0, 166 subtests pass
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-099 --check --list-tests` → exit 0
- Leftover check in `pg_database` and `pg_roles` for names like `vein_scratch_%` → 0 databases, 0 roles

**Tests added** (commit `93cf473`, not pushed):
- `/home/user/Vein/src/server/internal/db/testdata/migration0021_cases.sql`: the sql-tester's script, with one fixture fix.
- `/home/user/Vein/src/server/internal/db/migration0021_qa_acceptance_test.go`: `TestAC47AC48AC49AC58Migration0021Cases`.
  - Runs the script in a fresh database from `testdb.Scratch`.
  - Requires exactly 166 cases, each reported once and each named with AC-47/48/49/58.
  - Requires a TOTAL of 0 failures, and checks the ROLLBACK left no fixtures and did not leave the connection as `vein_app`.
- `/home/user/Vein/src/server/internal/notice/delivery_qa_acceptance_test.go`:
  - `TestAC49QADigestBoundaries`
  - `TestAC49QADigestRefusesMalformedIDs`
  - `TestAC58QAAnotherOrganisationsDigestIsNotFound`
  - `TestAC47QAReminderWaitsForLINEAndAFlagDoesNot`

**The fix to the script:** the person fixtures inserted person 04 of tenant A twice. It was listed in the first INSERT's VALUES, and the second INSERT already adds person 04 to every org. The script stopped with `23505 persons_pkey`. I removed `('04', 'a1')` from the first list and updated the comment. Nothing else needed changing.

**What I checked by hand:** I reviewed the edge cases of `orgs_with_notice_work` against the story:
- The 12-hour reminder window: the start at T+36h counts, the cutoff instant does not, and the 48h cutoff is honoured.
- A listing already reminded is skipped.
- The digest fires at exactly `send_at` and not one minute before. It is not sent twice on the same local date, and it uses the org's time zone, including Kiritimati, which is already on the next date.

The expected results are right for the story, not just matched to the code.

| AC | Tests | Result |
|---|---|---|
| AC-47 | `TestAC47AC48AC49AC58Migration0021Cases/AC-47/0021 case *` (push columns and their checks, claim/sent moves, `reminded_at`, which org has due work), `TestAC47QAReminderWaitsForLINEAndAFlagDoesNot/AC-47/*`, developer's `TestAC47AC48WhichNoticesLINECarries`, `TestAC48AWithdrawalIsNeverQueuedForLINE/AC-47/*` | pass |
| AC-48 | `TestAC47AC48AC49AC58Migration0021Cases/AC-48/0021 case *` (`notifications_in_app_only` checked against every push state, and existing rows can't be moved past it), `TestAC47QAReminderWaitsForLINEAndAFlagDoesNot/AC-48/a flag stays in the app`, developer's `TestAC48AWithdrawalIsNeverQueuedForLINE/AC-48/*` | pass |
| AC-49 | `TestAC47AC48AC49AC58Migration0021Cases/AC-49/0021 case *` (kinds, payload/digest checks, `send_at` limits, the PK, cascade on deleting a person, when a digest is due), `TestAC49QADigestBoundaries/AC-49/*` (1, exactly 10, 11), `TestAC49QADigestRefusesMalformedIDs/AC-49/*`, developer's `TestAC49ADigestNamesTheFirstShiftsAndCountsThemAll/AC-49/*` | pass |
| AC-58 | `TestAC47AC48AC49AC58Migration0021Cases/AC-58/0021 case *` (row-level security and its policy on `digest_subscriptions`, composite FK, the definer's security settings, privileges and empty-array result), `TestAC58QAAnotherOrganisationsDigestIsNotFound/AC-58/*`, developer's `.../AC-58/another organisation's person gets no digest` | pass |

**Regressions:** None

**Coverage check:**
- `Check: PASS`
- `Summary: pass 4 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`

**Line coverage** (from -cover, reported only, not a gate):
- db 90.5%
- notice 81.1%
- trade 80.4%
- httpapi 86.8%
- cmd/vein-api 98.2%
- the other packages range from 74.8% (rbac) to 100%

**Notes:**
- AC-48's "an override is used" has no in-app-only notice of its own. That follows plan decision D2: an override is not a separate notice and shows in the audit log. Those parts are checked in later tasks, so I did not count it as a finding here.
- Before I started, the working tree already had an uncommitted change to `docs/ticket/VEIN-099-store-the-line-outbox-reminders-and.md` that I did not make. I left it alone and did not stage it.


## Feedback

### Round 1

QA verdict: PASS (93cf473 adds the sql-tester's migration 0021 script, which passes all 166 cases, and 4 notice tests). The code review found 7 items: 3 block this ticket, 2 ride along and 2 are carried to later tickets.

**Blocking**
1. Review 2: `Kind.ByLINE` is a denylist, so a new in-app-only kind that someone forgets to list would be queued for LINE. Make it an allowlist, so an unknown kind defaults to `none`. Add a test that inserts every kind with its push state, so the Go and SQL lists cannot drift.
2. Review 3: `Digest` does not deduplicate shift IDs, so the total overcounts and the ten listed slots can repeat. Deduplicate in order before slicing, run the empty check after that, and fix the test that passes one shift twelve times.
3. Review 4: one organisation with an invalid `time_zone` makes `orgs_with_notice_work` raise for every organisation, which would stop all pushes, reminders and digests. Guard the digest branch, for example by only evaluating zones listed in `pg_timezone_names`, and test it. Check whether the app already validates the zone on write, and say so in the migration comment.

**Ride along**
- Review 1: add the new notifications checks `NOT VALID`, then `VALIDATE CONSTRAINT`, so the lock held while existing rows are scanned is shorter. Update the migration pin.
- Review 7: define the push-state strings as package constants for Task 3 to reuse.

**Carried**
- Review 5, to VEIN-101: `push_tries` is capped at 10. The notifier's claim must move a row to `failed` before an 11th try, or exclude rows at the limit, so the claim never trips the CHECK.
- Review 6, to VEIN-103: always set `last_sent_on` after evaluating a subscription, even when no digest is sent, so `orgs_with_notice_work` does not report the organisation on every tick for the rest of the day.

### Round 2 — verification

QA's round-1 verdict was PASS, and the developer reports that QA's three files pass unchanged, so QA was not re-run. The orchestrator checked commit `1e66c56`:
- `gofmt -l .` printed nothing, and `go vet` passed on `./internal/db` and `./internal/notice`.
- `go test -race -count=1 ./internal/db/ ./internal/notice/` passed, including the 166 cases for migration 0021.
- The developer's full run had all 21 packages ok.
- The VEIN-099 coverage check passes, and there are no leftover scratch databases or roles.

Not taken: review 1's `NOT VALID` change does not shorten the lock, because `db.Migrate` runs each file in one transaction. Moving the `VALIDATE` statements to a later migration is not worth it at pilot size. Recorded for the story review.

Carried: the `push_tries` cap goes to VEIN-101, and setting `last_sent_on` goes to VEIN-103. Both are noted in those tickets.

For the story review:
- The app never validates `orgs.time_zone` on write.
- The digest branch now skips an organisation whose zone is unknown.
- The shared `vein_test` database had to be recreated after 0021 was edited in place.

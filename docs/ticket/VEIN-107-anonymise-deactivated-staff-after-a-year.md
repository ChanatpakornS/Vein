---
id: VEIN-107
title: Anonymise deactivated staff after a year
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 9)
acs: [AC-61]
deferred: []
depends_on: [VEIN-106]
status: done
---

# VEIN-107 — Anonymise deactivated staff after a year

## Goal

The anonymiser (D13): a loop in `vein-api serve` every `VEIN_ANONYMISE_INTERVAL` (an hour) erases, as Vein, the staff deactivated a year ago, in each organisation `orgs_with_lapsed_people` lists, each on its own. It logs what it erased and carries on after a failure or a panic, as the sweeper does. The tests run it with a clock a year on, for their own organisation only.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-61 | Task 9 of plan 9 | AC-61 → Tasks 10, 12, 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 9.



## Implementation

### Round 1

The anonymiser now runs in `vein-api serve` every `VEIN_ANONYMISE_INTERVAL` (hourly by default, `0` turns it off). If some erasures in an organisation fail, the ones that worked are still committed. Each organisation has its own panic recovery. All checks pass and the work is committed but not pushed.

**Commits:** `da5df08` VEIN-107 feat: anonymise deactivated staff after a year

**Files:**
- /home/user/Vein/src/server/internal/pdpa/anonymiser.go (new)
- /home/user/Vein/src/server/internal/pdpa/export_test.go (new, test-only seam)
- /home/user/Vein/src/server/internal/pdpa/pdpa_test.go
- /home/user/Vein/src/server/cmd/vein-api/anonymise_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/main_test.go (`envOf` also sets `VEIN_ANONYMISE_INTERVAL` to 0)
- /home/user/Vein/src/server/cmd/vein-api/main_acceptance_test.go (`startMainChild` also sets `VEIN_ANONYMISE_INTERVAL=0`)
- /home/user/Vein/src/server/README.md (new `VEIN_ANONYMISE_INTERVAL` row)

**Checks** (run from src/server, this round):
- Postgres at 127.0.0.1:55432 was already up (`pg_isready` → accepting connections).
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok.
- Before the code was written, `go test -count=1 ./internal/pdpa ./cmd/vein-api` failed to build as expected: `anonymiseLapsed`, `pdpa.Every` and `anonymiseInterval` were undefined.

**Plan deviations:**
1. **Partial failures.** The plan's `AnonymiseOrgs` returned `AnonymiseLapsed`'s error from inside `db.InOrg`, which would have rolled back a partly failed organisation. Now a new `anonymiseOrg` keeps that error aside and lets the transaction commit, so the people who were erased stay erased. The count includes them, and the error names the organisation. If the commit itself fails, the count is 0 and the error includes both failures.
2. **Panic recovery.**
   - Each organisation now recovers its own panic through a local generic `recovered` helper, copied from `notify` because that one is unexported. The panic and its stack become that organisation's error, and the next organisation still runs.
   - `anonymiseOnce` keeps a recover for the whole round, so a panic in the org lister is caught too.
   - The plan only had the round-level recover.
3. **Test seam.** I added a replaceable `anonymiseLapsed = AnonymiseLapsed` variable and a helper in `export_test.go` that swaps it for one test. This follows `notify`'s `remindDue`/`FailReminders` pattern. It is a new test file, not a new package.
4. **Extra test.** `TestAC61AnonymiseOrgsCarriesOnPastAFailure` covers two cases, each with two organisations:
   - `AC-61/a partial failure commits what was erased`: both people are erased, the count is 2, and the error names the first organisation.
   - `AC-61/a panic leaves the next organisation's erasures`: the first organisation is rolled back, the second is erased, the count is 1, and the error says it panicked.
5. **Plan's own test changed.** In `TestAC61TheAnonymiserRunsUntilStopped` I replaced the call counter, a buffered channel holding 10 that nothing read, with `atomic.Int32`. With the channel, a slow run could block the goroutine after 10 rounds and `wait()` would hang. I also added `defer cancel()`.
6. **Smaller edits.** The plan's main.go diff applied as written, alongside the notifier and `VEIN_LINE_PUSH` wiring already there. I reflowed a few comment lines, and the README row also says that an organisation keeps the erasures that worked.

**Not done:** None. No QA files were touched and nothing was held back, so there is no held diff. Before I started, `docs/ticket/VEIN-107-...md` already had an uncommitted change from the orchestrator; I left it alone and did not commit it.


### Round 2

I fixed and committed 4 of the 5 Blocking items and both Ride along items. Blocking 4 (refuse `VEIN_ANONYMISE_INTERVAL` under 1s) is written and tested but **held back uncommitted**, because QA's serve test runs the anonymiser at 10ms. Nothing was pushed.

**Commits:** `5af4e31` VEIN-107 fix: anonymiser refuses a non-positive interval, survives shutdown mid-round

**Files:**
- /home/user/Vein/src/server/internal/pdpa/anonymiser.go
- /home/user/Vein/src/server/internal/pdpa/export_test.go
- /home/user/Vein/src/server/internal/pdpa/pdpa_test.go
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/anonymise_test.go
- /home/user/Vein/src/server/README.md
- Held diff: /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein107_held.diff

**Checks** (run from src/server this round, on the committed tree; Postgres at 127.0.0.1:55432 was up):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok. QA's files are unchanged and pass.
- Each new test failed first for the expected reason:
  - ticker panic on a 0 interval
  - commit failed with "context canceled", so the organisation was rolled back
  - nothing logged
  - `1ns` and `999ms` accepted
- I removed the `errUnfinished` branch to check the new finish-timeout test catches it. It failed, and I restored the code.
- With the held diff applied and QA line 116 temporarily changed to `env("1s")`, `go test -race -count=1 ./cmd/vein-api ./internal/pdpa` → both ok. I then put QA's file back as it was.

**Feedback addressed:**
- **Blocking 1** (ticker panic) → `StartAnonymiser` now refuses an interval of 0 or less. It logs an error, runs no round and returns a `wait` that returns at once; its doc says so. Test: `TestAC61StartAnonymiserRefusesANonPositiveInterval` (`AC-61/refuses 0s`, `AC-61/refuses -1s`).
- **Blocking 2** (a shutdown rolls back the organisation in progress) → each organisation now runs in `context.WithoutCancel(ctx)`.
  - Once `ctx` ends, the organisation has `finishFor` (10s) to finish and commit. After that it is rolled back with an error that does not count as a cancellation, so it is logged.
  - Tests: `TestAC61AShutdownMidRoundKeepsItsErasures/AC-61/a cancel in the middle of an organisation commits its erasures` and `/AC-61/an organisation that does not finish after a cancel is a failure`.
- **Blocking 3** (errors dropped when a round overlaps shutdown) → a new `failures(ctx, err)` helper works only after `ctx` has ended. It drops each joined error that matches `context.Canceled` or `ctx.Err()` and logs the rest. Test: `/AC-61/a round that overlaps shutdown logs its real failures` checks that the earlier organisation's failure is logged, the count is logged, and no cancellation or "stopped before" text appears.
- **Blocking 4** (sub-second interval) → **HELD, uncommitted.** `anonymiseInterval` refuses a positive value under 1s. Tests: `AC-61/refuses 1ns`, `AC-61/refuses 999ms`, `AC-61/serve refuses 1ns at startup`.
- **Blocking 5** (skipped organisations leave no record) → `AnonymiseOrgs` adds `anonymise: stopped before organisation <id>, <k> of <n> left: <ctx err>`. Blocking 3 keeps it out of the log. It is checked in the first Blocking 2 subtest.
- **Ride along, Review 4** → `sweepInterval`, `notifyInterval` and `anonymiseInterval` now share an `interval(getenv, name, def, least, msg)` helper. Each keeps its own error message. The floor is `least`, which is 0 for sweep and notify. Their existing tests still pass.
- **Ride along, Review 7** → the doc on `ReplaceAnonymiseLapsed` now says a test must call the anonymiser's `wait` before the test ends. The new `SetFinishFor` seam carries the same note.

**Held change (Blocking 4):**
- It is in the working tree, uncommitted, in `cmd/vein-api/main.go`, `cmd/vein-api/anonymise_test.go` and `README.md`, and saved as the held diff above.
- Only these QA lines need to change, in /home/user/Vein/src/server/cmd/vein-api/vein107_qa_acceptance_test.go:
  - **Line 116:** `_, stop, done := startServe(t, env("10ms"))` → `env("1s")`. This is required: serve now refuses `10ms` at startup.
  - **Lines 121–122:** the comment "A few more rounds…" and `time.Sleep(100 * time.Millisecond)` no longer give extra rounds at 1s. The test still passes, because the first round runs at once. To keep a second round, change it to `time.Sleep(1100 * time.Millisecond)` and reword the comment to "one more round".
- Once QA makes the line 116 change, commit the held diff.

**Plan deviations:**
- I added `finishFor` (10s, replaceable through `SetFinishFor`) and an `errUnfinished` error. The time limit only starts once `ctx` ends, so normal rounds are not cut short.
- In the round-overlap test I reuse QA's `syncBuffer` type from the same test package.

**Not done:**
- The Blocking 4 commit, held for the QA change above.
- The orchestrator's uncommitted edit to `docs/ticket/VEIN-107-...md` is untouched.

### Round 2

I fixed and committed 4 of the 5 Blocking items and both Ride along items. Blocking 4 (refuse `VEIN_ANONYMISE_INTERVAL` under 1s) is written and tested but **held back uncommitted**, because QA's serve test runs the anonymiser at 10ms. Nothing was pushed.

**Commits:** `5af4e31` VEIN-107 fix: anonymiser refuses a non-positive interval, survives shutdown mid-round

**Files:**
- /home/user/Vein/src/server/internal/pdpa/anonymiser.go
- /home/user/Vein/src/server/internal/pdpa/export_test.go
- /home/user/Vein/src/server/internal/pdpa/pdpa_test.go
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/anonymise_test.go
- /home/user/Vein/src/server/README.md
- Held diff: /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein107_held.diff

**Checks** (run from src/server this round, on the committed tree; Postgres at 127.0.0.1:55432 was up):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok. QA's files are unchanged and pass.
- Each new test failed first for the expected reason:
  - ticker panic on a 0 interval
  - commit failed with "context canceled", so the organisation was rolled back
  - nothing logged
  - `1ns` and `999ms` accepted
- I removed the `errUnfinished` branch to check the new finish-timeout test catches it. It failed, and I restored the code.
- With the held diff applied and QA line 116 temporarily changed to `env("1s")`, `go test -race -count=1 ./cmd/vein-api ./internal/pdpa` → both ok. I then put QA's file back as it was.

**Feedback addressed:**
- **Blocking 1** (ticker panic) → `StartAnonymiser` now refuses an interval of 0 or less. It logs an error, runs no round and returns a `wait` that returns at once; its doc says so. Test: `TestAC61StartAnonymiserRefusesANonPositiveInterval` (`AC-61/refuses 0s`, `AC-61/refuses -1s`).
- **Blocking 2** (a shutdown rolls back the organisation in progress) → each organisation now runs in `context.WithoutCancel(ctx)`.
  - Once `ctx` ends, the organisation has `finishFor` (10s) to finish and commit. After that it is rolled back with an error that does not count as a cancellation, so it is logged.
  - Tests: `TestAC61AShutdownMidRoundKeepsItsErasures/AC-61/a cancel in the middle of an organisation commits its erasures` and `/AC-61/an organisation that does not finish after a cancel is a failure`.
- **Blocking 3** (errors dropped when a round overlaps shutdown) → a new `failures(ctx, err)` helper works only after `ctx` has ended. It drops each joined error that matches `context.Canceled` or `ctx.Err()` and logs the rest. Test: `/AC-61/a round that overlaps shutdown logs its real failures` checks that the earlier organisation's failure is logged, the count is logged, and no cancellation or "stopped before" text appears.
- **Blocking 4** (sub-second interval) → **HELD, uncommitted.** `anonymiseInterval` refuses a positive value under 1s. Tests: `AC-61/refuses 1ns`, `AC-61/refuses 999ms`, `AC-61/serve refuses 1ns at startup`.
- **Blocking 5** (skipped organisations leave no record) → `AnonymiseOrgs` adds `anonymise: stopped before organisation <id>, <k> of <n> left: <ctx err>`. Blocking 3 keeps it out of the log. It is checked in the first Blocking 2 subtest.
- **Ride along, Review 4** → `sweepInterval`, `notifyInterval` and `anonymiseInterval` now share an `interval(getenv, name, def, least, msg)` helper. Each keeps its own error message. The floor is `least`, which is 0 for sweep and notify. Their existing tests still pass.
- **Ride along, Review 7** → the doc on `ReplaceAnonymiseLapsed` now says a test must call the anonymiser's `wait` before the test ends. The new `SetFinishFor` seam carries the same note.

**Held change (Blocking 4):**
- It is in the working tree, uncommitted, in `cmd/vein-api/main.go`, `cmd/vein-api/anonymise_test.go` and `README.md`, and saved as the held diff above.
- Only these QA lines need to change, in /home/user/Vein/src/server/cmd/vein-api/vein107_qa_acceptance_test.go:
  - **Line 116:** `_, stop, done := startServe(t, env("10ms"))` → `env("1s")`. This is required: serve now refuses `10ms` at startup.
  - **Lines 121–122:** the comment "A few more rounds…" and `time.Sleep(100 * time.Millisecond)` no longer give extra rounds at 1s. The test still passes, because the first round runs at once. To keep a second round, change it to `time.Sleep(1100 * time.Millisecond)` and reword the comment to "one more round".
- Once QA makes the line 116 change, commit the held diff.

**Plan deviations:**
- I added `finishFor` (10s, replaceable through `SetFinishFor`) and an `errUnfinished` error. The time limit only starts once `ctx` ends, so normal rounds are not cut short.
- In the round-overlap test I reuse QA's `syncBuffer` type from the same test package.

**Not done:**
- The Blocking 4 commit, held for the QA change above.
- The orchestrator's uncommitted edit to `docs/ticket/VEIN-107-...md` is untouched.

## QA

### Round 1

**Verdict:** PASS

AC-61 passes. The full Go suite passes with no skipped tests, the coverage check passes, and no scratch databases or roles were left behind. I added two acceptance test files to cover gaps the developer's tests left, and committed them as `ad4a5c8`. Nothing was pushed.

**Commands** (Go commands run from `src/server`, the rest from the repo root):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok
- `go test -count=1 -json ./...`, checked for skips → the only "skip" is the `internal/line/linetest` package, which has no test files. No test was skipped.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-107 --check --list-tests` → exit 0
- Scratch database check with `psql` → `0|0` (no leftover `vein_scratch_%` roles or databases)

**Tests added** (commit `ad4a5c8`, "VEIN-107 test: acceptance tests for AC-61"):
- `TestAC61ServeAnonymisesTheStaffDeactivatedAYearAgo` in `/home/user/Vein/src/server/cmd/vein-api/vein107_qa_acceptance_test.go`
  - **Why:** no existing test covered the path `serve` really uses: the real clock and a nil organisation list, so it falls back to `LapsedOrgs` / `orgs_with_lapsed_people`. It runs on a scratch database of its own, as the AC-31 sweep test does.
  - **Subtests:**
    - `AC-61/with VEIN_ANONYMISE_INTERVAL 0 no one is anonymised`
    - `AC-61/with the anonymiser on, the person deactivated a year ago is erased`. Someone deactivated a year and a day ago is erased, with one system `person.erased` event that keeps her name as `target_label`. Someone deactivated a day short of a year stays.
- `TestAC61TheAnonymiserLogsAndCarriesOnPastAnError` in `/home/user/Vein/src/server/internal/pdpa/anonymiser_qa_acceptance_test.go`
  - **Why:** the existing tests do not check the logging, a lister that returns an error (only one that panics), or the loop with a clock short of a year.
  - **Subtests:**
    - `AC-61/a day short of a year, the anonymiser erases no one`
    - `AC-61/a year on, it logs the error, then erases and logs the count`. The error is logged at ERROR level, the next round erases, `count=1` is logged once, and rounds with nothing to erase log no count.

| AC | Tests | Result |
|---|---|---|
| AC-61 (Task 9: anonymiser loop) | `TestAC61TheAnonymiserRunsUntilStopped` (dev: panic, then erases, stops when cancelled) | pass |
| AC-61 | `TestAC61AnonymiseOrgsCarriesOnPastAFailure/AC-61/a partial failure commits what was erased`, `/AC-61/a panic leaves the next organisation's erasures` (dev) | pass |
| AC-61 | `TestAC61AnonymiseIntervalIsReadFromVEIN_ANONYMISE_INTERVAL/*` (dev: unset is 1h, 0 is off, 15m; `yearly`, `-1h` and `60` are refused; `serve` refuses at startup) | pass |
| AC-61 | `TestAC61ServeAnonymisesTheStaffDeactivatedAYearAgo/AC-61/with VEIN_ANONYMISE_INTERVAL 0 no one is anonymised`, `/AC-61/with the anonymiser on, the person deactivated a year ago is erased` (QA) | pass |
| AC-61 | `TestAC61TheAnonymiserLogsAndCarriesOnPastAnError/AC-61/a day short of a year, the anonymiser erases no one`, `/AC-61/a year on, it logs the error, then erases and logs the count` (QA) | pass |
| AC-61 (from VEIN-106, still green) | `TestAC61DeactivatedStaffAreAnonymisedAfterAYear/*` (day-short, exactly a year, once only), `TestAC61AnonymisingStaysInItsOrganisation`, `TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames/*` (the audit log keeps her name), `TestAC61OneFailingErasureLeavesTheRunGoing`, `TestAC61Migration0022Cases/*` | pass |

**Regressions:** None.

**Coverage check:** `Check: PASS`. AC-61 shows 148 passing tests across VEIN-106, 107, 108, 110, 111 and 112. Summary: pass 1, partial 0, fail 0, skipped 0, missing 0.

**Line coverage:** `cmd/vein-api` 98.2%, `internal/pdpa` 81.9%. These are reported, not a gate.

The only uncommitted change left in the working tree is the orchestrator's edit to `docs/ticket/VEIN-107-anonymise-deactivated-staff-after-a-year.md`. I did not touch it. No production code, docs or ticket files were edited, no packages were added, and no external service was called.


## Feedback

### Round 1

QA verdict: PASS. `ad4a5c8` adds acceptance tests for the `serve` path on the real clock and for the anonymiser's logging. The code review found 7 items: 5 block this ticket, 2 ride along.

**Blocking**
1. Review 1: `StartAnonymiser` is exported, and `time.NewTicker` panics when the interval is 0 or negative. Refuse a non-positive interval before starting the goroutine (log and return a no-op stop), document it, and test it.
2. Review 2: a round commits with the context that shutdown cancels, so a signal during a round rolls back the whole organisation silently. Commit each organisation with `context.WithoutCancel` and a short timeout, as notify records do, and test a cancel in the middle of an organisation.
3. Review 3: a round that overlaps shutdown drops every error, including real failures and recovered panics from earlier organisations. Filter out only cancellation errors (`errors.Is(err, context.Canceled)` or the context's error), and log the rest.
4. Review 5: any positive duration is accepted, so `1ns` loops back to back. Refuse a positive interval under one second at startup, and test it.
5. Review 6: when the context ends, the remaining organisations are skipped without a record. Add a "stopped before organisation" error; Blocking 3 keeps it out of the log.

**Ride along**
- Review 4: `sweepInterval`, `notifyInterval` and `anonymiseInterval` repeat the same parsing. Share one helper, keeping each variable's own error message and the existing tests green. Apply the one-second floor only to the anonymiser unless the others' tests already allow it.
- Review 7: document on `ReplaceAnonymiseLapsed` that a test must call the stop function before its cleanup restores the original.

### Round 2 — verification

QA's round-1 verdict was PASS. The developer's round-2 commit is `5af4e31`. The one-second floor was held, because QA's serve test ran at 10ms; QA moved it to 1s in `2cbdc83`, and the orchestrator committed the held change, matching the saved diff, as `4e3987a`. The orchestrator then checked:
- `gofmt -l .` printed nothing, and `go vet ./...` passed.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` passed in every package.
- The VEIN-107 coverage check passes, and no scratch databases or roles were left.

For the story review:
- An organisation in progress at shutdown gets 10 seconds to commit; past that it rolls back and is logged.
- Errors from a round that overlaps shutdown are logged, except the cancellation itself.
- `VEIN_ANONYMISE_INTERVAL` must be 0 (off) or at least one second.

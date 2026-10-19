---
id: VEIN-153
title: Name scratch databases for their run and drop what killed runs left
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 2)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-152]
status: blocked
---

# VEIN-153 — Name scratch databases for their run and drop what killed runs left

## Goal

A killed run's databases and `vein_scratch_` roles are dropped by the next test binary to start, and never those of a live run.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-76 | Databases and `vein_scratch_*` roles left by a killed run are removed at the next start; a live run's are kept | VEIN-154 (CI and the README alike) |

## Design notes

- Each run holds an advisory lock on its ID; `dropLeftovers`, `testdb.ScratchName`.
- `openapp_test`, `main_test` and `pgtools_test` use the new names.
- Full steps: the plan, Task 2.

## Implementation

### Round 1 — 2026-10-19

Commit `ece4a3d` VEIN-153 feat(testdb): name scratch databases for their run and drop what killed runs left. Base `19f84b0`.

- Plan Task 2 applied unchanged: `run.go`, `testdb.go`, `run_internal_test.go`, `openapp_test.go`, `main_test.go`, `pgtools_test.go`, server README.
- Deviation 1: the advisory-lock design already covers a panic or `-timeout` (the process ends, the server releases the lock). New `TestAC76WhatAPanickedOrTimedOutRunLeftIsDroppedAtTheNextStart` (panic in a test, panic in a goroutine, `-test.timeout=8s`) fails with `dropLeftovers` disabled and passes with it; adds ~14 s to testdb.
- Deviation 2: `VACUUM ANALYZE` moved into the shared `seed` (via each app pool's owner recorded by `appPool`), so both load tests get statistics; the duplicate in `TestAC75LoadAtHospitalScale` removed. answers_test.go untouched.
- Red first (the plan's 5 `undefined:` errors). gofmt clean; go vet exit 0; CI Go step verbatim exit 0, 29 packages; CI load step exit 0 (slowest median 131 ms); CI guards pass. No `vein_(test|scratch)_<8 hex>` database or role left.
- Old leftovers `vein_load_exp`, `vein_p2recheck_test`, `vein_scratch_a8ff94f725d9` match neither sweep pattern and are kept; drop them by hand.

### Round 2 — 2026-10-19

Commit `966efd3` VEIN-153 fix: see runs on every maintenance database, fail on a lost lock session, anchor scratch names.

- `run.free` checks `pg_locks` cluster-wide for another backend's granted lock on the run key before the try-lock, in both sweep and claim. New `TestAC76RunsOnDifferentMaintenanceDatabasesKeepWhatTheOtherMade` (fails before the fix in both directions).
- `dropLeftovers` returns an error; `begin` pings the lock connection after the sweep and fails if it is gone; `finish` warns. New `TestAC76AStartThatLosesItsLockSessionFails`.
- `runScratchName` anchored to the full form; databases count as a run's when owned by `current_user` or by a role of the same run (deviation: the pgtools and roles tests' scratch databases are owned by scratch roles). New `TestAC76OnlyAWholeScratchNameReadsAsARuns` (15 cases), `TestAC76AStartDropsOnlyTheDatabasesARunOwns`.
- `endRun`: the child waits on stdin; the test holds a shared lock on the child's run until the premise check. `AND granted` added to the poll.
- Also: child stdout and stderr in failure messages; kill then wait in cleanup; role drops retried up to 3 passes; `childTimeout` 8 s → 15 s.
- Checks: gofmt clean; go vet exit 0; CI Go step verbatim twice exit 0; `go test -race -count=5 ./internal/testdb/` alongside a full suite exit 0; CI load step exit 0; no leftovers.
- For QA: run_qa_acceptance_internal_test.go's `pg_locks` poll lacks `AND granted`; it does not share the endRun race.

### Round 3 — 2026-10-19

Commit `14a292a` VEIN-153 fix: wait for a foreign sweep, an ended backend and a timed-out child in the run tests.

- `eventually(t, cond)` polls to `waitLimit`; `leftovers.gone` (signature kept) and the owned-database subtest poll until the database, scratch database and role are gone.
- The lost-session test checks `pg_terminate_backend` returned true and waits for the pid to leave `pg_stat_activity`.
- `endRun` accepts a failed write to a timed-out child and checks its output says `panic: test timed out after 15s` (deviation: `-test.timeout` cannot restart after the handshake). Reproduced with a temporary sleep: old code failed with `file already closed`, new code passes.
- Folded in: comment at `templateLock` (per maintenance database; all runs on a server should share one); one `runLockHeld` helper; `TestAC76AStartSeesTheLockOfARunWhoseKeyIsNegative` (id `ffffffff`, fails without the `uint32` cast); `dropRoles` loops until a pass drops nothing; the different-maintenance-database test skips when the admin is not a superuser.
- Checks: gofmt clean; go vet exit 0; CI Go step verbatim exit 0, 29 packages, no skips; `go test -race -count=5 ./internal/testdb/` beside a full `go test -count=2 ./...`: both exit 0. No run-form databases, roles or advisory locks left.

## QA

## QA — round 3 — 2026-10-19

**Verdict: FAIL.** QA rewrote its own `TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles` on the shared helpers (975d035); it passes.

- gofmt clean; `go vet ./...` exit 0; CI Go step verbatim twice exit 0; `-race -count=5 ./internal/testdb/` beside a full `go test -count=2 ./...` (filtered and unfiltered): exit 0.
- Probe: 3 concurrent testdb binaries running `TestAC76` → 2 of 3 failed; 2 concurrent binaries running `TestAC76AStartSeesTheLockOfARunWhoseKeyIsNegative -count=50` → 34/50 and 19/50 failed. Deterministic repro: an outside session holding `pg_advisory_lock_shared(1986357614, -1)` makes the test fail once.
- `ac_coverage.py --ticket VEIN-153 --check`: exit 0, AC-76 29 pass (in go1.json). Load step not rerun (nothing it covers changed).
- Server afterwards matches the starting snapshot.

| AC | Tests | Result |
|---|---|---|
| AC-76 | killed, panicked and timed-out runs; different maintenance databases; lost lock session; names and owners | pass |
| AC-76 | `TestAC76AStartSeesTheLockOfARunWhoseKeyIsNegative` | flaky: fails when two testdb binaries run it at once |
| AC-76 | `TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles`; VEIN-152's AC-76 tests | pass |

**Blocking:** the negative-key test uses the fixed run ID `ffffffff` (run_internal_test.go:548), so concurrent binaries see each other's holder (`:575 a session other than the test's holds run ffffffff's lock`, `:596 … reads as live once no session holds its lock`). Test defect only; `runLockHeld` and `free` behave correctly. Fix: a random run ID with the high bit set, claimed by the test first.

## QA — round 2 — 2026-10-19

**Verdict: PASS.** QA's test gains `AND granted` in its pg_locks poll (c87de6b); no tests added.

- gofmt clean; `go vet ./...` exit 0; CI Go step verbatim twice exit 0, 29 packages, no skips.
- `go test -race -count=3 ./internal/testdb/` alongside a full `go test ./...`: both exit 0.
- CI load step exit 0.
- By hand across two maintenance databases (A, B on vein_test; C on postgres): each SIGKILLed run's database, scratch database and role were dropped by the next start on either maintenance database, and live runs were kept. Decoys kept (other owner, non-anchored names, `vein_test_deadbeef_old`). Old-format leftovers untouched; server identical to the snapshot afterwards.
- `ac_coverage.py --ticket VEIN-153 --check`: exit 0, AC-76 25 pass.

| AC | Tests | Result |
|---|---|---|
| AC-76 | `TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart`, `…APanickedOrTimedOutRun…` | pass |
| AC-76 | `TestAC76RunsOnDifferentMaintenanceDatabasesKeepWhatTheOtherMade`, `TestAC76AStartThatLosesItsLockSessionFails` | pass |
| AC-76 | `TestAC76OnlyAWholeScratchNameReadsAsARuns`, `TestAC76AStartDropsOnlyTheDatabasesARunOwns` | pass |
| AC-76 | `TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles`; VEIN-152's AC-76 tests | pass |

Blocking: none. Regressions: none.

## QA — round 1 — 2026-10-19

**Verdict: PASS.** Tests committed in 6786bfc.

- gofmt clean; `go vet ./...` exit 0; CI Go step verbatim (PG 17 tools required) exit 0 twice, 29 packages, no skips.
- CI load step twice: exit 0, both AC-75 tests pass, slowest median 120–121 ms.
- `ac_coverage.py --ticket VEIN-153 --check`: exit 0, AC-76 17 pass.
- By hand: a SIGKILLed run's `vein_test_<id>`, scratch database and scratch role were dropped by the next start; a live run kept all three while two full `internal/db` suites ran beside it, and lost them only after it was killed. Old-format leftovers untouched; server state otherwise as before.

| AC | Tests | Result |
|---|---|---|
| AC-76 | `TestAC76WhatAKilledRunLeftIsDroppedAtTheNextStart` (drops a killed run's things; keeps a live run's) | pass |
| AC-76 | `TestAC76WhatAPanickedOrTimedOutRunLeftIsDroppedAtTheNextStart` (panic in test, in goroutine, timeout) | pass |
| AC-76 | `TestAC76ScratchNamesCarryTheRunAndTheirKind`; VEIN-152's AC-76 tests | pass |
| AC-76 | `TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles` (live run's scratch role kept; concurrent live run kept; dropped once killed) | pass |

Blocking: none. Regressions: none.

## Feedback

### Round 3 — 2026-10-19

code-improver on 14a292a (read only; ran nothing). The polling and the wait for a terminated backend close their races; `dropRoles` cannot spin; `runLockHeld` keeps the old query's meaning.

**Blocking**
- None.

**Non-blocking**
- run_internal_test.go:398-407: the timeout child's 15 s clock still runs through `launch` and `hold`, so under heavy load it could time out before the test holds its run and fail the premise check (a spurious failure, never a false pass). Judged non-blocking: `go test -race -count=5 ./internal/testdb/` beside a full `go test -count=2 ./...` passed. The one-line margin (`childTimeout = 15s + waitLimit/2`, or skip as inconclusive) rides with VEIN-154.
- run.go:272: `pid <> $3` treats a NULL pid (a prepared transaction's lock) as not held; use `IS DISTINCT FROM`. Rides with VEIN-154.
- run_internal_test.go:407: the waived write error could be narrowed to EPIPE or a closed pipe.
- run.go:153: `start` runs with `context.Background()`, so a stuck lock or drop hangs until `-test.timeout` (carried).
- In `childPanics` mode the scratch database is already dropped by the child's cleanup, so `gone` checks only the database and role there.
- Carried from rounds 1–2: a joining child does not check the run's database exists; template lock per maintenance database (now documented); load test's global owner map; legacy time-based sweeper; hard-coded `vein_app`.

**Blocking (from QA round 3)**
- run_internal_test.go:548: `TestAC76AStartSeesTheLockOfARunWhoseKeyIsNegative` uses the fixed run ID `ffffffff` and fails when two testdb binaries run it at once (34/50 and 19/50). Fix: a random ID with the high bit set, claimed first.

Result: blocked after round 3, waiting for the user (a one-line test fix remains).

### Round 2 — 2026-10-19

code-improver on 966efd3 (read only; ran nothing). The pg_locks encoding (`int64(uint32(key))` against `::int8`, objsubid 2) is right for negative keys; the check-then-try-lock window is immaterial; the lost-session check, anchored names and `AND granted` are correct; the widened owner filter matches only scratch-shaped names.

**Blocking** (the new tests would flake under `go test ./...`, the case this round set out to make reliable)
- run_internal_test.go:243-253, 202-204, 231-232, 631-645: "dropped by the next start" is checked once; a foreign binary's sweep holding the ID's exclusive try-lock makes `nextStart` skip it, and the test checks before that sweep finishes. Poll until gone, bounded by `waitLimit`.
- run_internal_test.go:662-665: `pg_terminate_backend` only signals; the following ping can still succeed. Check it returned true and wait for the backend to leave `pg_stat_activity` (with a deadline).
- run_internal_test.go:59, 394-396: the timeout child's `-test.timeout=15s` clock now also covers the stdin handshake; under load it can fire before "go" is written, failing with a broken pipe. Treat the write error as expected once the child has ended, or time the child out from its own deadline.

**Non-blocking**
- run.go:403-414: the template lock is still per maintenance database, so runs on different maintenance databases could build or drop the same template at once (safe today only when the template exists). Fix or document next to `templateLock`.
- run.go:240 duplicated in run_internal_test.go:362, 427: one helper for the pg_locks query, and a deterministic test for a negative run key (`ffffffff`).
- run.go:315-333: `rolePasses = 3` stops a 4-deep membership chain; loop until a pass drops nothing.
- run.go:186-190: a joining child does not check the run's database still exists (also VEIN-152, round 1).
- run.go:225-228, 307: an exclusive lock can leak on a session that `start` then closes; comment it.
- run_internal_test.go:454-514, 617: the different-maintenance-database test assumes a superuser admin; skip with a reason when `rolsuper` is false.
- Carried from round 1: load test's global owner map; legacy time-based sweeper; hard-coded `vein_app`; opaque `namesByRun` bool; `start` waits with `context.Background()`.

### Round 1 — 2026-10-19

code-improver on ece4a3d (read only; ran nothing). The claim order (try-exclusive, shared, unlock exclusive) leaves no gap, nothing is created before the shared lock is held, and every try-lock runs on the lock connection. The load test's owner map is correct.

**Blocking**
- run.go:162, 252: advisory locks are per database, but the sweep lists databases and roles cluster-wide. Two runs with different maintenance databases in `VEIN_TEST_ADMIN_URL` cannot see each other's lock and drop each other's live `vein_test_<id>` database and scratch roles. Fix: before the try-lock, skip an ID with a granted advisory lock for it in `pg_locks` held by another backend (pg_locks spans databases); keep the try-lock.
- run.go:253-255, 168-173: a try-lock error is only warned about, and `begin` creates the run's database even if the lock connection is closed, so the next binary would sweep this live run. Fix: ping the lock connection after the sweep and fail `begin` if it is gone; warn in `finish` if it was lost.
- run.go:56, 233: `runScratchName` is `^vein_scratch_([0-9a-f]{8})_` with no end anchor and the database query has no owner filter, so any `vein_scratch_<8hex>_…` database or role on the server matches. Fix: anchor the full scratch form and filter databases by `datdba = current_user`.
- run_internal_test.go:296-308: `endRun` checks what the child left after its lock is released; under `go test ./...` another binary's sweep can drop the leftovers first and fail the test by race. Fix: hold a shared lock on the child's run ID from the test until the premise check passes.
- run_internal_test.go:315: the `pg_locks` poll has no `granted` filter, so a waiting joiner counts as a holder. Add `AND granted`.

**Non-blocking**
- run.go:180-185: a joining binary trusts `VEIN_TESTDB_RUN` without checking the database exists (also VEIN-152); `finish` drops with FORCE even while a joined child holds the shared lock.
- run.go:265-269: roles are dropped in one pass in list order; a role that granted memberships (pgtools_test's CREATEROLE admin, PG16+) may fail and warn every start. Retry failed roles a few passes and warn once.
- run_internal_test.go:50, 247-258: the 8 s child timeout also covers connect, sweep and clones and may fire early under a loaded `-race` run; child stderr is discarded; the cleanup kills without `Wait`. Capture stderr, wait after kill, and arm the timeout later or raise it.
- load_test.go:181-188, hospital_test.go:349-353: pass the owner pool to `seed` explicitly instead of a global map (needs a QA-file edit to answers_test.go).
- main_test.go: the legacy time-based scratch sweeper is transitional; remove once old leftovers are gone (plan open question 1).
- load_test.go:170: `vein_app` is hard-coded, ignoring `VEIN_TEST_APP_URL`.
- run.go:279: the bool parameter of `namesByRun` is opaque; run.go:138: `start` waits with `context.Background()`.


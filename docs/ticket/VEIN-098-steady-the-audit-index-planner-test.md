---
id: VEIN-098
title: Steady the audit index planner test
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (open question 10; outside the plan's tasks)
acs: [AC-21]
deferred: []
depends_on: [VEIN-097]
status: done
---

# VEIN-098 — Steady the audit index planner test

## Goal

`TestAC21Migration0017AuditTargetsIndex` case 3 passes on every run, whether `./internal/db` runs alone or alongside the other packages on the shared test database.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-21 | Migration 0017's index is used by `audit.About`'s query, proved without depending on the shared database's statistics | — |

## Design notes

- Needs a user answer: No. The orchestrator added this ticket from plan 9's open question 10, so that later tickets' full-suite runs are not made red by a flaky test.
- Size S.

- **The failure.** In `src/server/internal/db/migration0017_qa_acceptance_test.go`, case 3 sometimes fails when `./internal/db` shares the database with packages running at the same time. The planner then picks a different index. The failure is the same at VEIN-097, and the test passes when run on its own.
- **The fix.** Make the plan deterministic. Either run `ANALYZE audit_events` inside the test's transaction before the `EXPLAIN`, or plan the query on the test's own populated copy, as case 4 does. Do not weaken what case 3 proves: the query must still be shown using `audit_events_target`. Do not skip the test.
- **Proof.** Run `go test -count=20 -run TestAC21Migration0017AuditTargetsIndex ./internal/db` alongside a full `go test ./...`, and report how many runs were green.

## Implementation

### Round 1

Case 3 of `TestAC21Migration0017AuditTargetsIndex` now passes on every run. It plans `audit.About`'s query on a copy of `audit_events` that the test fills itself, so the shared table's statistics no longer matter. Checks pass and the commit is in.

**Commits:** `200ef7f` VEIN-098 test(db): plan the audit index case on the test's own populated copy
**Files:** /home/user/Vein/src/server/internal/db/migration0017_qa_acceptance_test.go
**Checks** (run from src/server after the change):
- `gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, 21 packages ok, no failures

**Plan deviations:** None. This is the ticket's second option, "plan the query on the test's own populated copy, as case 4 does".
**Feedback addressed:** n/a, round 1.

### Cause
- When `audit_events` is large, the plan cannot flip. On the shared `vein_test` it holds 2.4M rows: the `audit_events_target` plan costs 8.6 and the best plan without it about 1377.
- The failure happens on a young, small table that other packages are filling while `./internal/db` runs, with statistics from whenever autovacuum last caught it. The estimates for `audit_events_target` and `audit_events_time (org_id, occurred_at)` then tie, and the planner sometimes picks the smaller `audit_events_time`. The failing plan was an index scan on `audit_events_time` at cost 0.15..8.18, rows=1, filtering on target_type and target_id.
- Running `ANALYZE` first would not fix this: on a small table the tie remains, and the result would still depend on the shared data.

### Fix
Case 3 now does the following, all inside the test's rolled-back transaction:
1. Creates a temporary table `qa098_events (LIKE audit_events INCLUDING DEFAULTS)`.
2. Copies every other index of `audit_events` from `pg_indexes`, under their real names.
3. Builds `audit_events_target` from `migrations/0017_audit_targets.sql`, with only the table name changed, so the plan still names `audit_events_target`.
4. Copies the `tenant_isolation` policy text from `pg_policies`, enables row-level security and grants SELECT to `vein_app`.
5. Fills the copy with fixed rows: 4 organisations, each with 2000 events about 200 targets, half of them shifts. Then it runs `ANALYZE` on the copy; it is small enough to be read in full, so the statistics are the same every run.
6. As `vein_app`, with `enable_seqscan = off` and `app.org_id` set to org …aa as before, it checks that the role sees only its own organisation's 10 events for the shift. It then asserts that the plan of `audit.About`'s query (WHERE and ORDER BY unchanged, on the copy) contains `audit_events_target`.

The assertion is as strong as before, and the test is not skipped. As a check, I ran it once with migration 0017's index left off the copy: case 3 failed, with a plan using `audit_events_scope_unit`. I then restored the file.

### Repro counts
Each repro ran `go test -count=20 -v -run TestAC21Migration0017AuditTargetsIndex ./internal/db` in a loop for as long as one full `go test -count=1 ./...` was running.

| When | Database | Loop runs green | Full suite |
|---|---|---|---|
| Before | shared `vein_test` | 1860 / 1860 | exit 0 |
| Before | newly created `vein_v098` | 1451 / 1500 (49 failed with the plan above) | exit 1, on this test |
| After | newly created `vein_v098` | 680 / 680 | exit 1, a different test (see Not done) |
| After | shared `vein_test` | 740 / 740 | exit 0 |

The failure did not reproduce on the shared `vein_test`, because its 2.4M rows keep the plan stable. It reproduced on a newly created database, pointed at with `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`. I dropped `vein_v098` afterwards.

**Not done:**
- On a newly created database, `TestAC05AC58Migration0011Cases` case 45 (`migration0011_qa_acceptance_test.go:63`) failed once during the after-fix full run. It has the same kind of planner tie: it expects a lookup by (org_id, staff_id_key) to use its index, and got an `Index Scan using persons_rank on persons`. That is a different QA test and outside this ticket, so I left it alone. It would need its own follow-up ticket.
- `docs/ticket/VEIN-098-steady-the-audit-index-planner-test.md` was already modified in the working tree before I started. I did not touch it or commit it.

The repro script and logs are in /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/v098/.


### Round 2

Both blocking findings and all five ride-along items are fixed. Before the change, case 45 failed in 1 of 4 fresh-database full-suite runs. After it, all 8 back-to-back fresh full-suite runs were green.

**Commits:** `777e1eb` VEIN-098 fix: isolate case 3 in a savepoint and plan migration 0011 case 45 on its own copy (with the requested Co-Authored-By and Claude-Session trailers; not pushed)

**Files:**
- /home/user/Vein/src/server/internal/audit/read.go
- /home/user/Vein/src/server/internal/db/migration0017_qa_acceptance_test.go
- /home/user/Vein/src/server/internal/db/testdata/migration0011_cases.sql

**Checks** (run from src/server after the change, on the shared vein_test):
- `gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, 21 packages ok

**Feedback addressed:**
- **Blocking 1 (cleanup only on the success path):**
  - Case 3 now starts with `SAVEPOINT qa098` and rolls back to it in `t.Cleanup`. The closing `RESET ROLE` and the no-op `ON COMMIT DROP` are gone, from case 4 as well.
  - Regression guard: case 4 first checks that `current_user` is not `vein_app` and that `app.org_id` is empty.
  - Checked by injecting `SELECT 1/0` after case 3's setup. Case 3 failed with the division error and case 4 still passed.
  - Checked by removing the rollback line. Case 4 then failed with "case 3 left role vein_app and app.org_id ... behind".
  - Both changes were reverted afterwards.
- **Blocking 2 (case 45 at `migration0011_cases.sql:176`):**
  - The case now plans on a temp copy `qa098_persons`, created `LIKE persons INCLUDING DEFAULTS INCLUDING GENERATED` so `staff_id_key` is generated as in 0011.
  - A `DO` block copies every index of `persons` from `pg_indexes` under its real name. It raises an error if an index definition is not in the expected form.
  - The copy is filled with 4 organisations of 2000 people each (staff IDs N001 to N2000), then `ANALYZE`d.
  - The case reports FAIL, naming the indexes it found, unless the copy has `persons_pkey`, `persons_rank`, `persons_staff_id_key_unique` and `persons_staff_id_unique`. Otherwise it runs the same `uses_index` check, with the same label, asserting `persons_staff_id_key_unique`.
  - `enable_seqscan = off` is no longer needed. The plan is now `Index Scan using persons_staff_id_key_unique ... rows=1`, so the case proves a little more than before.
  - The case still runs, still reports, and the 54-case count is unchanged.
  - Mutation check: leaving `persons_staff_id_key_unique` off the copy turns case 45 into a FAIL.
- **Review 2 (plan the real query):**
  - `audit.AboutSQL` is now an exported constant, and `About` uses it.
  - Case 3 plans that text on the copy two ways. The custom plan uses `EXPLAIN` with the bound arguments `'shift'` and the target ID. The generic plan uses `EXPLAIN (GENERIC_PLAN)`, sent through `PgConn().Exec` because pgx refuses unbound `$n`.
  - Both plans must name `audit_events_target`. Both pick a Bitmap Index Scan on it, with an estimated cost of about 21.
  - `GENERIC_PLAN` needs PostgreSQL 16 or later. The test server is 16.15 and compose.yaml uses postgres:17.
- **Review 3 (policy copy not checked):**
  - Case 3 fails if `relrowsecurity` is off on `audit_events`.
  - It also fails unless the table has exactly one policy, `tenant_isolation`, for ALL, to `{public}`, with both `qual` and `with_check` non-null.
  - The copy's policy uses the source's `qual` and `with_check` as they are.
- **Review 4 (duplication with case 4):** added two shared helpers. `migration0017(t, table, index)` reads the migration, checks its text and renames the table and index. `execAll(t, tx, stmts...)` runs statements in order. Cases 3 and 4 both use them.
- **Review 5 (`enable_seqscan = off`):** removed from case 3. The plans were stable without it in every run below. Case 4 still sets it.
- **Review 6 (copied indexes not checked):** case 3 fails unless `audit_events_pkey`, `audit_events_time`, `audit_events_actor` and `audit_events_scope_unit` were all copied.
- **Mutation check on case 3:** with migration 0017's index left off the copy, both the custom and the generic plan fail.

**Repro counts** (fresh databases pointed at with `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`). Scripts and logs are in /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/r2/.
- **Before** (HEAD 200ef7f in a temporary worktree, `full.sh`, 4 back-to-back fresh full-suite runs): 1 of 4 failed, on case 45, with `Index Scan using persons_rank on persons (cost=0.15..8.17 rows=1) Index Cond: (org_id = ...) Filter: (staff_id_key = 'n001')`. The other 3 were green.
- **After** (QA's `fullloop.sh`, writing to my own directory and run 8 times instead of 6): 8 of 8 back-to-back fresh full-suite runs exited 0 with no failures.
- **After** (QA's `repro.sh`, writing to my own directory, on fresh `v098r2_loop1`): looping AC-21 and the migration 0011 cases while a full suite ran gave 1080 passes and 0 failures. The full suite exited 0.
- **Cleanup:** all databases I created (`v098r2_before_1..4`, `v098r2_after1..8`, `v098r2_loop1`) were dropped, and the query for `v098%` returns 0 rows. The temporary worktree is removed and pruned.

**Plan deviations:**
- Review 2 suggested `PREPARE` or a forced generic plan. I used `EXPLAIN (GENERIC_PLAN)` and also check the custom plan with bound arguments. This needs PostgreSQL 16 or later.
- Review 2 also allowed an export_test hook. That would not work: the test lives in package `db_test`, so `AboutSQL` is exported from `audit` itself.
- `audit/read.go` is production code. The query text is the same, and `About` behaves as before.

**Not done:**
- The ticket file was already modified when I started. I left it untouched and uncommitted.

## QA

### Round 1

**Verdict:** PASS

Case 3 still proves what AC-21 needs, and it is now stable. On fresh databases it went from 116 failures in 2420 runs before the change to none in 2580 runs after. A different planner test does fail on fresh databases: `TestAC05AC58Migration0011Cases` case 45 failed in 6 of 9 full-suite runs. It predates this ticket and is outside its scope, so it does not change the verdict, but it needs its own ticket. Details below.

**Commands:**
- `gofmt -l .` (src/server) → exit 0, prints nothing
- `go vet ./...` (src/server) → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` (src/server, shared vein_test) → exit 0, 21 packages ok, 0 SKIP lines
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-098 --check` → exit 0
- Leftover check: `vein_scratch_%` databases and roles, plus my own `qa098%` databases, in pg_database and pg_roles → 0 rows. Every database I created was dropped.

**Tests added:** None.

| AC | Tests | Result |
|---|---|---|
| AC-21 | `TestAC21Migration0017AuditTargetsIndex/AC-21/case_3:_audit.About's_query,_as_the_application_role,_uses_the_index` (plus cases 1, 2, 4; 94 AC-21 tests in total per the script) | pass |

**Does case 3 still prove AC-21?** Yes.
- It still asserts that the plan contains `audit_events_target`, and it is not skipped.
- It now plans on a temporary copy `qa098_events`. The copy has every other index of `audit_events` under its real name, read from `pg_indexes`, and builds `audit_events_target` from the actual text of `migrations/0017_audit_targets.sql`.
- It also copies the real `tenant_isolation` policy from `pg_policies`, and runs as `vein_app` with `app.org_id` set. The `org_id` condition that the index leads on therefore still comes from row-level security, as in production.
- It first checks that the role sees only its own organisation's 10 events.
- Cases 1 and 2 still check the index on the real `audit_events`: its columns, valid, b-tree, on `audit_events`. Moving the plan to a copy does not lose the check that the index is actually installed.
- The test data is fixed (8000 rows), and `ANALYZE` reads all of it, so the plan does not depend on the shared table's state.
- Mutation check: I left the 0017 index off the copy in a throwaway worktree. Case 3 then failed on every run, with a plan using `audit_events_scope_unit`. The test does catch a missing or unusable index.
- Minor, not blocking: the query in the test leaves out About's `coalesce(actor_person_id::text, '')` column (src/server/internal/audit/read.go:36). This was already so before this ticket. The WHERE and ORDER BY match `audit.About`, and they are what decide the index.

**Is it stable now?** Yes. I looped `go test -count=20 -v -run <regex> ./internal/db` for as long as a full `go test -race -count=1 ./...` was running. The fresh databases were pointed at with `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`, then dropped.

| Code | Database | AC-21 loop runs green | Full suite |
|---|---|---|---|
| Before (d6d743d, worktree) | fresh `qa098_before1` | 2304 / 2420 (116 failed: plan chose an Incremental Sort over another index) | exit 0 |
| After (HEAD) | fresh `qa098_fresh1` | 1040 / 1040 | exit 1, `TestAC05AC58Migration0011Cases` case 45 |
| After (HEAD) | fresh `qa098_fresh2` | 760 / 760 | exit 0 |
| After (HEAD) | fresh `qa098_fresh3` | 780 / 780 | exit 0 |
| After (HEAD) | shared `vein_test` (normal full run) | pass | exit 0 |

AC-21 also passed in all 6 extra full-suite runs on fresh databases (below). My repro reproduces the old failure, and after the fix it is gone: 0 failures in 2580 loop runs and 9 fresh full-suite runs.

**Blocking findings:** None for VEIN-098.

**Regressions:** None from this ticket. The fresh-database failure below was already there and is outside this ticket:
- `TestAC05AC58Migration0011Cases/AC-05/0011_case_45_a_lookup_by_(org_id,_staff_id_key)_uses_it`
  - Where: src/server/internal/db/migration0011_qa_acceptance_test.go:63, with the case at src/server/internal/db/testdata/migration0011_cases.sql:176.
  - Expected: the plan uses `persons_staff_id_key_unique`.
  - Actual: `Index Scan using persons_rank on persons (cost=0.14..8.16 rows=1) Index Cond: org_id = ... Filter: staff_id_key = 'n001'`.
  - Repro counts on fresh databases:
    - Full-suite runs with the loop going: 1 of 3 failed.
    - Back-to-back full-suite runs with no loop (`qa098_full1..6`): 5 of 6 failed, every time with `persons_rank`.
    - Looped on its own after other packages had filled the database: 0 of 1540 failed.
  - So it fails only when `./internal/db` runs early against a young, small `persons` table. On the shared `vein_test` it passed.
  - It needs its own follow-up ticket, the same kind of fix as VEIN-098: plan on the test's own populated copy.
- No other planner-dependent QA tests exist. I searched `_test.go`, `testdata/*.sql` and `.test.ts` files for EXPLAIN, `enable_seqscan`, Index/Seq/Bitmap Scan and `idx_scan`. The only matches are migration 0017's cases 3 and 4 (both on their own copies) and migration 0011's case 45.

**Coverage check:** Check: PASS. That is AC-21 "94 pass", with summary "pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0".

**Line coverage** (shared vein_test run; reported, not a gate):
- cmd/vein-api 98.2%
- audit 83.3%
- auth 84.3%
- db 90.5%
- eligibility 96.1%
- httpapi 86.8%
- line 81.8%
- names 100.0%
- notice 78.3%
- org 94.0%
- people 91.3%
- rbac 74.8%
- roster 83.5%
- rosterimport 90.1%
- rules 92.6%
- sheet 80.6%
- shifttype 86.4%
- staffimport 100.0%
- testdb 74.9%
- track 95.2%
- trade 80.4%

I changed no production, ticket or doc files and pushed nothing; `docs/ticket/VEIN-098-steady-the-audit-index-planner-test.md` was already modified when I started, and I left it as it was. The worktree I used for the before-run and the mutation check has been removed. Repro scripts and logs are in /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/qa098/ (`repro.sh`, `repro_before.sh`, `fullloop.sh`, `fullloop.summary`, `*.log`).


## Feedback

### Round 1

QA verdict: PASS. Case 3 failed 0 times in 2580 loop runs on fresh databases; before the change it failed 116 times in 2420. The code review found 6 items. The orchestrator also took in QA's finding outside this ticket, because CI runs on a fresh database and the same kind of flake would turn it red.

**Blocking**
1. Review 1: cleanup in case 3 runs only on the success path. A failure before `RESET ROLE` leaves the shared transaction as `vein_app` or aborted, and the settings leak into case 4. Run case 3 inside a savepoint, roll it back in `t.Cleanup`, and drop the no-op `ON COMMIT DROP`.
2. QA finding: `TestAC05AC58Migration0011Cases` case 45 (`migration0011_cases.sql:176`, a lookup by `(org_id, staff_id_key)`) picks `persons_rank` on a young, small `persons` table. It failed in 5 of 6 back-to-back full-suite runs on fresh databases. Make it deterministic the same way: plan it on the test's own populated copy, keeping the assertion that `persons_staff_id_key_unique` is used.

**Ride along**
- Review 2: plan `audit.About`'s real SQL, not a hand-copied variant. Export it as a constant in `audit` (or through an export_test hook), and plan it with its parameters, using PREPARE and EXPLAIN EXECUTE or a forced generic plan.
- Review 3: read the source policy's `qual`, `with_check` and `relrowsecurity`. Fail clearly if row-level security is off or the policy is not as expected.
- Review 4: share case 3's and case 4's migration-read and exec-loop helpers.
- Review 5: try case 3 without `enable_seqscan = off`. Keep the setting only if the plan is unstable without it, and add a comment saying what it leaves unproved.
- Review 6: assert that the copied indexes include `audit_events_pkey`, `audit_events_time`, `audit_events_actor` and `audit_events_scope_unit`.

### Round 2 — verification

QA's round-1 verdict was PASS, so QA was not re-run. The orchestrator checked commit `777e1eb`:
- `gofmt -l .` printed nothing, and `go vet` passed on `./internal/db` and `./internal/audit`.
- `go test -race -count=1 ./internal/db/ ./internal/audit/` passed.
- The VEIN-098 coverage check passes.
- No scratch, `v098%` or `qa098%` databases or roles are left over.
- The developer's 8 back-to-back fresh-database full-suite runs were all green, against 1 failure in 4 before the change.

For the story review: `EXPLAIN (GENERIC_PLAN)` needs PostgreSQL 16 or later. The test server runs 16 and compose uses 17.

---
id: VEIN-066
title: Back up the database and prove a restore
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 3)
acs: [AC-60]
deferred: []
depends_on: [VEIN-065]
status: done
---

# VEIN-066 — Back up the database and prove a restore

## Goal

Back up the database, and prove that a restore brings it back.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-60 | See the plan, Task 3 | Nightly runs → VEIN-068; in-region copy → VEIN-070; the rest → VEIN-071 |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 3.

## Implementation

### Round 1

The backup and restore scripts are in, and a test proves a backup restores into an empty database that vein-api then serves. All checks pass and the work is committed (not pushed).

**Commits:** `74ab738` VEIN-066 feat: back up the database and prove a restore (with the Co-Authored-By and Claude-Session trailers)

**Files:**
- /home/user/Vein/src/deploy/backup.sh (new, mode 100755)
- /home/user/Vein/src/deploy/restore.sh (new, mode 100755)
- /home/user/Vein/src/deploy/README.md (new "Backups" section)
- /home/user/Vein/src/server/cmd/vein-api/backup_test.go (new)

**Checks:**
- Red step: `VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -run TestAC60 ./cmd/vein-api` → FAIL for the expected reason (`fork/exec ../../../deploy/backup.sh: no such file or directory`).
- Green step: the same run → `TestAC60ABackupRestoresIntoAnEmptyDatabase` and its 4 `AC-60/...` subtests pass.
- `cd src/server && gofmt -l .` → printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. Every package ok, including the VEIN-064 and VEIN-065 tests (roles, roles refusal, QA acceptance). The client programs come from PATH (`/usr/bin`, PostgreSQL 16.15).
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-066 --check` → exit 0, "Check: PASS". AC-60 shows 5 passing tests.
- After the runs, no `vein_scratch_%` roles or databases are left (count 0 for each).
- shellcheck: not installed, so not run.

**Plan deviations:**
- The scripts and the test are the plan's Task 3 code as written. The test reuses VEIN-065's helpers from `pgtools_test.go` and `roles_test.go`, which run `src/deploy/sql/roles.sql`; their signatures matched the plan.
- The README section is the plan's text plus one paragraph I added. It says retention is still open question 5, keeps `VEIN_BACKUP_KEEP` at the recommended default of 7, and adds a **(human)** step to set it on the server once the user answers.
- No migration, no new package, and no external account touched.

**Not done:**
- shellcheck was not run because it is not installed. It should run in CI (Task 6) or by hand.
- Out of scope here, as the ticket defers them: the nightly timer (VEIN-068), the in-region S3 copy and its retention (VEIN-070), and the rest of AC-60 (VEIN-071).
- An observation, not changed because it follows the plan: `backup.sh` and `restore.sh` pass the URL to `pg_dump`, `psql` and `pg_restore` with `--dbname`, so any password left in the URL would show up in the process list. The runbook tells operators to keep passwords in `PGPASSFILE`. The test puts passwords in the URL, which is fine there because the database is a throwaway one.


### Round 2

All seven feedback items are fixed. QA's failing subtest (a database holding only a stray function) now passes without any change to QA's file, every check below passes, and the work is committed but not pushed.

**Commits:** `d3f7946` VEIN-066 fix: refuse any non-empty restore target and keep only whole dumps (with the Co-Authored-By and Claude-Session trailers)

**Files:**
- /home/user/Vein/src/deploy/restore.sh
- /home/user/Vein/src/deploy/backup.sh
- /home/user/Vein/src/deploy/README.md (Backups section updated to describe the new behaviour)
- /home/user/Vein/src/server/cmd/vein-api/backup_refusals_test.go (new)

**Checks:**
- Red step: the new tests failed for the expected reasons before the fix:
  - `00`, `01` and `08` reached pg_dump instead of being refused.
  - A junk dump was promoted and its path printed.
  - SIGTERM left a `.partial` file.
  - A stale `.partial` survived the next run.
  - A failed upload printed nothing.
  - Targets holding only a type, a domain, a schema, or a schema with a function were restored into.
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok
- The QA tests, the round 1 test and the new tests (`go test -run TestAC60 -v ./cmd/vein-api`) → all pass, including `.../a_database_holding_only_a_stray_function_is_refused` and all 10 subtests of `TestAC60QABackupFailsClearlyAndLeavesNoDump`.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-066 --check` → exit 0, "Check: PASS", AC-60 43 pass
- `dash -n` on both scripts → exit 0. shellcheck is not installed, so it was not run.
- After the runs: 0 `vein_scratch_%` roles and 0 `vein_scratch_%` databases.

**Feedback addressed:**
1. A restore into a target holding only a function went ahead → `restore.sh` now counts relations, functions, types, extensions other than plpgsql, and schemas other than `public` (system and temp schemas excluded), and refuses if any exist. Regression tests: `TestAC60RestoreRefusesATargetHoldingAnything`, with a type, a domain, an empty schema of its own, and a function in a schema of its own; each must be refused as "not empty" and leave no `schema_migrations`.
2. `KEEP=00` deleted every dump and `08` aborted → the validation now refuses any value starting with `0` (exit 2). Regression tests: `KEEP=00`, `01` and `08` are refused.
3. Unchecked dumps were promoted → `pg_restore --list -- "$file.partial"` must succeed, then `sync`, then the rename; otherwise the script exits 1 and says why. Regression test: a fake pg_dump that writes junk and exits 0; no dump is promoted, no path is printed, and the older dumps stay.
4. Rotation ran in a pipeline that hid failures → it now uses a sorted glob and `rm -f --`, with no pipeline, so a failed `rm` stops the run.
5. SIGTERM left `.partial` files → HUP, INT and TERM now exit with 129, 130 and 143, which runs the EXIT cleanup. Each run also removes stale `vein-*.dump.partial` files before it dumps. Regression tests: SIGTERM sent to the process group while a fake pg_dump runs leaves the directory empty; a leftover `vein-...dump.partial` is swept and an unrelated `notes.partial` is kept.
6. `restore.sh` now puts `--` before the dump path.
7. A failed upload now prints `backup: VEIN_BACKUP_UPLOAD failed (exit N); the dump is kept at <path>` to stderr and exits with the upload's code. Nothing goes to stdout. Regression test: `a failed upload names the dump it kept`.

**Plan deviations:**
- `backup.sh` now needs `pg_restore` as well as `pg_dump`, from `VEIN_PG_BIN` or PATH. Its header comment says so.
- It uses a plain `sync` with no file argument, because `sync FILE` is not portable to macOS.
- `pg_restore --list` reads only the dump's table of contents, so a dump cut off after that point would still pass. A full restore check is out of scope here.

**Not done:**
- No test for item 4 failing partway, where `rm` is denied during rotation. I found no reliable way to set that up as root without changing the directory's permissions, which would also stop the dump from being written. The code path is simply `set -e` stopping on a failed `rm`.
- No dedicated test for item 6 (`--`). It is a one-token change that the existing restore tests run through.
- The non-blocking items (refusing a URL that carries a password, and two runs in the same second sharing a dump name) were left alone, as instructed.

## QA

### Round 1

**Verdict:** FAIL

One QA test fails, and it fails the same way on every run (3 of 3 with `-count=3`). The plan's Task 3 says `restore.sh` "refuses a database that holds anything", but it only checks for tables, so a target holding just a function gets the dump merged into it. Everything else in the AC-60 slice passes, including the main claim: a backup restores and the restored database is served.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 1 (only `cmd/vein-api` fails, on the subtest below; every other package ok; 0 skips)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=3 -run TestAC60 ./cmd/vein-api` → exit 1 (the same subtest failed all 3 times)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-066 --check` → exit 1

**Tests added:** `TestAC60QABackupRestoresEveryOrganisationUnderRowLevelSecurity` (13 subtests) and `TestAC60QABackupFailsClearlyAndLeavesNoDump` (10 subtests), in `/home/user/Vein/src/server/cmd/vein-api/vein066_qa_acceptance_test.go`, commit `d8e6872`. Only that file is committed; nothing was pushed and no production file was changed.

| AC | Tests | Result |
|---|---|---|
| AC-60 | `TestAC60ABackupRestoresIntoAnEmptyDatabase` + 4 subtests (developer's) | pass |
| AC-60 | `.../AC-60/the default VEIN_BACKUP_KEEP keeps the newest 7 dumps and leaves other files alone` (8 older dumps, plus `notes.txt` and `vein-latest.dump`) | pass |
| AC-60 | `.../AC-60/every table holds exactly the rows of both organisations that the backup held` (row count and md5 per public table, read as owner) | pass |
| AC-60 | `.../AC-60/row-level security, policies, owners and privileges are as they were` (row-level security flags, pg_policies, owners, sorted ACLs, function ACLs and SECURITY DEFINER, schema ACL, default ACLs) | pass |
| AC-60 | `.../AC-60/as vein_app each organisation sees only its own rows, and no organisation sees none` (persons, audit_events, memberships, orgs; no rows outside an org transaction; cannot update another org's persons) | pass |
| AC-60 | `.../AC-60/vein-api serves the restored database: each admin signs in at their own subdomain only` (real `serve`: /healthz 200; each org's one-time code from before the backup signs in; `/api/v1/people` shows only that org; org A's code is refused at org B) | pass |
| AC-60 | `.../AC-60/a second restore into the restored database is refused and changes nothing` | pass |
| AC-60 | `.../AC-60/a database holding one stray table is refused and the dump is not merged in` | pass |
| AC-60 | `.../AC-60/a database holding only a stray function is refused` | **fail** |
| AC-60 | `.../AC-60/a truncated dump fails the restore and leaves the target empty` (cut to 2/3) | pass |
| AC-60 | `.../AC-60/a file that is not a dump, or no file, fails the restore and leaves the target empty` | pass |
| AC-60 | `.../AC-60/restore.sh without its dump argument or URL, or without psql, refuses` (usage is exit 2) | pass |
| AC-60 | `.../AC-60/VEIN_BACKUP_KEEP=1 keeps only the new dump` | pass |
| AC-60 | `.../AC-60/a failing upload is reported (behaviour the plan does not define)` (logs what happens, asserts nothing) | pass |
| AC-60 | `TestAC60QABackupFailsClearlyAndLeavesNoDump/AC-60/{without VEIN_MIGRATE_URL, a server that is not there, a URL that is not a URL, without pg_dump, VEIN_BACKUP_KEEP=0, =-1, =abc, =1.5, ="7 " (exit 2), a pg_dump that dies part way}` — each must exit non-zero with a clear message, print no path, add no file or `.partial`, delete none of the older dumps, and not call the upload | pass (10 of 10) |

**Blocking findings:**
1. AC-60 (plan Task 3: "It refuses a database that holds anything"; the README and the script's comment say the same).
   - **Expected:** `restore.sh` refuses a target that holds any object.
   - **Actual:** the target was made with `roles.sql`, then the owner ran `CREATE FUNCTION public.stray() ...` in it. `restore.sh` exited 0 and restored all 21 tables next to the stray function.
   - **Cause:** the emptiness check in `/home/user/Vein/src/deploy/restore.sh` counts only `pg_class` rows (tables, indexes, sequences, views) outside the system schemas. It never looks at functions (`pg_proc`), types, or user schemas.
   - **Test:** `TestAC60QABackupRestoresEveryOrganisationUnderRowLevelSecurity/AC-60/a_database_holding_only_a_stray_function_is_refused`
   - **Evidence:** `vein066_qa_acceptance_test.go:449: restore.sh into a database holding a function = exit 0, and merged 21 tables in beside it`
   - **Not tested:** whether a target holding only a type or an empty schema also gets through. The check's query suggests it would.

**Behaviour the plan does not define (reported, not graded):**
- **Upload fails:** when `VEIN_BACKUP_UPLOAD` exits 3, `backup.sh` also exits 3. It prints no path and no message of its own, and the dump stays in the directory. The timer unit would fail, but the journal would only show whatever the upload program printed.
- **Same-second runs:** dump names are only precise to the second, so two backups started in the same second would write to the same name. Not tested.
- **Retention input:** `VEIN_BACKUP_KEEP=""` falls back to 7, and `"7 "` is refused with exit 2.
- **Table without row-level security:** `schema_migrations` has none, in the source and in the restore alike. It holds no organisation's data.

**Regressions:** None. Every other package passes, and so does the developer's `TestAC60ABackupRestoresIntoAnEmptyDatabase`.

**Coverage check:** `Check: FAIL (VEIN-066 AC-60 fail)`. The AC-60 row reads 28 pass, 2 fail (the failing subtest and its parent test).

**Line coverage:** audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 87.6%, line 81.8%, names 100.0%, notice 74.3%, org 94.0%, people 91.3%, rbac 79.2%, roster 90.0%, rosterimport 90.1%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.8%, track 95.2%. cmd/vein-api: not reported, because the package failed.

**Environment:** Postgres 16.15 at 127.0.0.1:55432. pg_dump, pg_restore and psql all come from the same directory, picked up through PATH. No AWS or S3 account was touched. After the runs there are 0 `vein_scratch_%` roles and 0 `vein_scratch_%` databases.


## Feedback

### Round 1

QA: FAIL. Code review: `code-improver` over 25cfe0a..74ab738 (notes kept outside the repo). Triage by the orchestrator:

**Blocking:**
1. QA FAIL: `restore.sh` takes a target holding only a function as empty and merges the dump in beside it (`TestAC60QABackupRestoresEveryOrganisationUnderRowLevelSecurity/AC-60/a_database_holding_only_a_stray_function_is_refused`). Fix: the emptiness check also counts functions, types and user schemas (anything outside the system schemas and an empty `public`), as the plan's "refuses a database that holds anything" says.
2. `backup.sh`: `VEIN_BACKUP_KEEP=00` passes validation, so rotation deletes every dump, the new one included; `08` aborts on octal arithmetic. Fix: refuse a value with a leading zero (`0*`).
3. `backup.sh`: the dump is promoted to its final name unchecked, so a bad dump counts toward retention and pushes good ones out. Fix: `pg_restore --list` on the `.partial` file, and sync it, before the rename.
4. `backup.sh`: rotation runs in a pipeline without pipefail, so a `find` failure is masked and old dumps pile up with exit 0. Fix: rotate with a glob (no pipeline) and `rm -f --`.
5. `backup.sh`: the cleanup trap covers only EXIT, so a SIGTERM from systemd leaves `.partial` files that rotation never removes. Fix: trap HUP, INT and TERM to exit, and remove stale `vein-*.dump.partial` files before starting.

**Ride-along:**
6. `restore.sh`: put `--` before the dump path.
7. `backup.sh`: when the upload fails, print the dump's path to stderr so the operator knows the file is kept.

**Non-blocking** (recorded): refusing a URL that carries a password would enforce the runbook's PGPASSFILE rule, but the tests put passwords in throwaway URLs; left to the runbook. Same-second runs share a dump name (QA, undefined by the plan).

### Round 2

Verified by the orchestrator on d3f7946: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` every package ok (QA's previously failing stray-function subtest included), no `vein_scratch_%` roles or databases left, and the coverage check for VEIN-066 passes (AC-60 pass for this slice). Blocking items 1 to 5 and ride-alongs 6 and 7 are fixed. No blocking items remain. Recorded for later: `pg_restore --list` checks only a dump's table of contents, so a dump cut off after it would still be promoted; a nightly restore drill (VEIN-071) is the stronger check.

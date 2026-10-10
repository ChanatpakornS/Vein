---
id: VEIN-066
title: Back up the database and prove a restore
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 3)
acs: [AC-60]
deferred: []
depends_on: [VEIN-065]
status: qa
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


## QA

Pending.

## Feedback

None yet.

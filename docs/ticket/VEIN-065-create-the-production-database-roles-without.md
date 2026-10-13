---
id: VEIN-065
title: Create the production database roles without a superuser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 2)
acs: [AC-58]
deferred: []
depends_on: [VEIN-064]
status: done
---

# VEIN-065 — Create the production database roles without a superuser

## Goal

Migrations and the application roles work under a non-superuser owner, as a managed database requires. The tests also prove AC-58 for these roles.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | See the plan, Task 2 | — |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 2.

## Implementation

### Round 1

The production roles script is in place. Its test shows that migrations run under an owner who is not a superuser, and it proves AC-58 for these roles. Every check passed and the commit is made. Nothing was pushed.

**Commits:** `a16bd7d` VEIN-065 feat: create the production database roles without a superuser

**Files:**
- /home/user/Vein/src/deploy/sql/roles.sql (new)
- /home/user/Vein/src/deploy/README.md (new, "Database roles" section)
- /home/user/Vein/src/server/cmd/vein-api/pgtools_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/roles_test.go (new)
- /home/user/Vein/README.md (the `src/` row now points at `src/deploy/README.md`)
- /home/user/Vein/src/server/README.md (new paragraph on `VEIN_PG_BIN` and `VEIN_TEST_REQUIRE_PG_TOOLS`)

**Checks** (all run from `src/server` except the last):
- Red step: `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api -run TestAC58TheProductionRoles` → exit 1. It failed for the expected reason: psql could not find `roles.sql`. After the script was added it passed, exit 0, with all 4 AC-58 subtests passing.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok. It was run without the test cache, so every result comes from this round.
- Leftovers: no role or database named `vein_scratch_%` remained on 127.0.0.1:55432 after the runs.
- `python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-065 --check` → exit 0. AC-58 is pass (1935 tests) and the check printed PASS.
- shellcheck: not run, because no script was added.

**Plan deviations:** None. I applied the plan's code as written. VEIN-064 round 2 changed `main.go`'s fatal-error path, but it did not conflict: `run`, `runBounded`, `envOf` and `parseURL` still have the signatures the plan uses. No migration was needed, since the existing migrations already run under the non-superuser owner, so `migration_pins_test.go` is unchanged. The tests used psql 16.15 from PATH against server 16.15.

**Not done:** None.


### Round 2

I fixed items 1 to 6. All the checks pass and the commit is made. Nothing was pushed. I left the admin's membership in the owner in place, because QA's test pins it.

**Commits:** `58e6cab` VEIN-065 fix: refuse untrusted existing roles, databases and empty passwords (both trailers)

**Files:**
- /home/user/Vein/src/deploy/sql/roles.sql
- /home/user/Vein/src/deploy/README.md
- /home/user/Vein/src/server/cmd/vein-api/pgtools_test.go
- /home/user/Vein/src/server/cmd/vein-api/roles_refusal_test.go (new)

**Checks:**
- Red step: `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -count=1 ./cmd/vein-api -run 'TestAC58TheRolesScript|TestAC58TheProduction|TestAC58QAProduction'` → exit 1, and only the 4 new subtests failed, each for the expected reason:
  - with an empty password the script exited 0, and psql said "empty string is not a valid password, clearing password";
  - with an owner that already had CREATEDB, the script failed at the GRANT, not on the attribute;
  - with a database another role owns, the script exited 0 with only two warnings.
  After the fix the same run → exit 0, and all 17 subtests pass, QA's 9 among them.
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok
- `python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-065 --check` (repo root, with `VEIN_TEST_REQUIRE_PG_TOOLS=1`) → exit 0, AC-58 pass (1950 tests), Check: PASS
- Leftovers: 0 `vein_scratch_%` roles and 0 such databases on 127.0.0.1:55432.

**Feedback addressed:**
1. **Untrusted existing roles and databases** → `roles.sql` now fails with ERROR and exit 3 in two cases:
   - the owner or `vein_app` already exists with SUPERUSER, CREATEDB, CREATEROLE, REPLICATION or BYPASSRLS, or without LOGIN. The message is "role X already exists with CREATEDB, …; correct it with ALTER ROLE, then run roles.sql again".
   - the database exists and the owner does not own it. The message is "database D already exists, owned by Y, not X; …".
   - Each check is a `SELECT format('DO $vein$ … RAISE EXCEPTION ''%'', %L …') … \gexec`, so psql never has to substitute a variable inside a DO body.
   - Regression tests in `TestAC58TheRolesScriptRefusesWhatItCannotTrust`:
     - `AC-58/an owner that already exists with CREATEDB stops the script` checks for a non-zero exit, the message, and that no database was created.
     - `AC-58/a database that another role owns stops the script` uses a database owned by the scratch admin, and checks for a non-zero exit, the message, and that no owner role was created.
   - Per your instruction, the `vein_app` attribute check is in the script but has no test of its own. The other tests show it raises nothing for the normal `vein_app` on the shared server.
   - QA probe 1, an owner made by another admin, still fails: now at the attribute check if the role has excess attributes, otherwise at the GRANT as before.
2. **Empty passwords** → `\gset` of `:'owner_password' = ''` and `:'app_password' = ''`, then `\if` raises "VEIN_OWNER_PASSWORD is empty" or "VEIN_APP_PASSWORD is empty". The test cases are `AC-58/an empty VEIN_OWNER_PASSWORD is refused and creates nothing` and `AC-58/an empty VEIN_APP_PASSWORD is refused and creates nothing`. Each checks for a non-zero exit and that neither the owner nor the database exists.
3. **Database cleanup** → a new helper, `dropDatabase(t, admin, name)`, registers the drop before the script runs. `production.database` and the new tests use it.
4. **Inherited passwords** → `production.roles` removes `VEIN_OWNER_PASSWORD`, `VEIN_APP_PASSWORD` and `PGPASSWORD` from the child environment.
5. **Admin password** → it now goes in `PGPASSWORD`. The URL passed to psql carries only the user name.
6. **Docs** → the README and the `roles.sql` header now say:
   - the server must be PostgreSQL 16 or newer, as well as psql;
   - empty passwords are refused;
   - with `log_statement = ddl` or `all`, the server writes the passwords to its log, so turn that off for the run or change both passwords afterwards with `\password`, which sends only a hash;
   - which existing roles and databases make the script stop.

**Plan deviations:** The checks run before the script changes anything, not after it creates the roles as the feedback described. The result is the same, because a role or database the script creates always passes them. Checking first means a refusal leaves nothing behind, and the database test confirms that no owner is created. The README still repeats `-v ON_ERROR_STOP=1`, which the feedback records as non-blocking.

**Not done:** None. The admin's SET ROLE membership in the owner stays, as instructed; the feedback leaves it for the go-live runbook to decide.

## QA

### Round 1

**Verdict:** PASS

Every AC-58 behaviour this ticket covers is proved by a passing test. The full suite passes with no test skipped, and the coverage check passes. Two cases the ticket and code leave undefined (a role or database that already exists) are reported below as findings, not as failures.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 19 packages ok
- `python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-065 --check --list-tests` (from the repo root, with `VEIN_TEST_REQUIRE_PG_TOOLS=1`) → exit 0
- Leftovers: no `vein_scratch_%` role or database remains on 127.0.0.1:55432 (count 0).

**Tests added:** `TestAC58QAProductionRoles` with 9 subtests, in `/home/user/Vein/src/server/cmd/vein-api/vein065_qa_acceptance_test.go`, commit `3feebc4` ("VEIN-065 test: acceptance tests for AC-58", with both trailers; not pushed). I kept the earlier run's file, which was complete and sound. I added one guard: the rerun test now fails if its before-snapshot is missing either role, the SCRAM password hash or the database, so an empty snapshot can no longer pass by comparing equal to itself. No production file was touched.

| AC | Tests | Result |
|---|---|---|
| AC-58 | `TestAC58TheProductionRolesNeedNoSuperuser` (the developer's 4 subtests) | pass |
| AC-58 | `TestAC58QAProductionRoles/AC-58/without VEIN_APP_PASSWORD the script stops and creates nothing`: no owner role and no database are created | pass |
| AC-58 | `.../neither role is superuser, createdb, createrole, replication or bypassrls, and both log in`: checks the owner and vein_app | pass |
| AC-58 | `.../the database is UTF8 with C, and only vein_app and the owner may connect`: PUBLIC has no CONNECT, TEMPORARY or CREATE; vein_app has CONNECT and TEMPORARY but not CREATE; a third role cannot connect | pass |
| AC-58 | `.../the admin may SET ROLE to the owner but does not inherit its privileges`: membership has inherit false, set true | pass |
| AC-58 | `.../a rerun, even with another owner password, leaves roles, passwords and grants unchanged`: the snapshot covers pg_authid attributes and passwords, the database's owner, encoding, collation and ACL, and pg_auth_members; the owner still logs in with its first password | pass |
| AC-58 | `.../the owner owns every migrated object and vein_app owns none`: every table, view, sequence, function and type in public | pass |
| AC-58 | `.../every table vein_app can reach has row-level security` | pass |
| AC-58 | `.../vein_app sees another organisation's row as not there`: as org A, vein_app sees A once and B never; with no org set it sees neither; updating B affects 0 rows | pass |
| AC-58 | `.../vein_app cannot change the schema, roles or databases`: each of these fails with 42501: CREATE TABLE, SCHEMA, FUNCTION and VIEW; disabling RLS and removing FORCE on orgs; DROP POLICY; DROP TABLE; TRUNCATE; CREATE ROLE; CREATE DATABASE; reading schema_migrations; SET ROLE to the owner | pass |

**Blocking findings:** None.

**Findings with no defined outcome (reported, not judged):** I probed these with a throwaway test that I then deleted and did not commit. I did not test a vein_app role that already exists with weaker attributes, because vein_app is cluster-wide and already exists on the test server.
1. **Owner role already exists and was made by someone else** (here the test superuser, with CREATEDB BYPASSRLS). roles.sql exits 3 at line 51 with `ERROR: permission denied to grant role "vein_scratch_owner_…" DETAIL: Only roles with the ADMIN option on role … may grant this role.` No database is created, and the role keeps CREATEDB and BYPASSRLS.
2. **Owner role already exists, made by the same admin, with CREATEDB.** roles.sql exits 0 with no output, creates the database, and the owner keeps CREATEDB. The weaker attribute is neither reported nor fixed.
3. **Database already exists and is owned by the admin.** roles.sql exits 0 with only two warnings: `roles.sql:62: WARNING: no privileges could be revoked` and `roles.sql:63: WARNING: no privileges were granted`. The database stays owned by the admin, PUBLIC can still connect (`datacl={=Tc/<admin>,<admin>=CTc/<admin>}`), and vein_app gets no CONNECT grant. Since `ON_ERROR_STOP` does not stop on warnings, this setup is left in place and the exit code shows nothing wrong.

Whether these cases should fail clearly is for the designer to decide; the ticket and script do not say.

**Regressions:** None.
**Coverage check:** `Check: PASS`. AC-58 is pass with 1945 tests (`Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`).
**Line coverage:** cmd/vein-api 97.8%, audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 87.6%, line 81.8%, names 100.0%, notice 74.3%, org 94.0%, people 91.3%, rbac 79.2%, roster 90.0%, rosterimport 90.1%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.8%, track 95.2%.

**Files:**
- Test added: /home/user/Vein/src/server/cmd/vein-api/vein065_qa_acceptance_test.go
- Under test: /home/user/Vein/src/deploy/sql/roles.sql
- Developer's tests: /home/user/Vein/src/server/cmd/vein-api/roles_test.go and /home/user/Vein/src/server/cmd/vein-api/pgtools_test.go


## Feedback

### Round 1

QA: PASS. Code review: `code-improver` over c908cd4..a16bd7d (notes kept outside the repo). Triage by the orchestrator:

**Blocking** (correctness, with a realistic path; QA's undefined-outcome probes confirm 1):
1. `roles.sql` trusts a role or database that already exists. An owner or `vein_app` with SUPERUSER, BYPASSRLS, CREATEDB, CREATEROLE or REPLICATION passes silently (QA probe 2), and a database not owned by the owner leaves PUBLIC able to connect with only two warnings and exit 0 (QA probe 3). Fix: after creating, check both roles' attributes and the database's owner, and fail with a clear message (exit non-zero) when any is wrong. QA probe 1 (owner made by another admin) already fails; keep it failing.
2. `roles.sql` accepts an empty `VEIN_OWNER_PASSWORD` or `VEIN_APP_PASSWORD` (set but empty), which clears the login password. Fix: refuse an empty value, as for a missing one.

**Ride-along** (cheap, take them in the same round):
3. `pgtools_test.go`: register the drop-database cleanup before running the script, so a script that fails after creating the database does not leak it.
4. `pgtools_test.go`: strip any inherited `VEIN_OWNER_PASSWORD` / `VEIN_APP_PASSWORD` from the child environment, so a developer's shell cannot turn the "without a password" tests into false failures.
5. `pgtools_test.go`: pass the admin password through `PGPASSWORD`, not in psql's argv.
6. `src/deploy/README.md` and the `roles.sql` header: require a PostgreSQL 16 or newer server as well as psql 16, and say that a server logging DDL (`log_statement = ddl` or `all`) writes the passwords to its log.

**Non-blocking** (recorded): the admin keeps its `SET ROLE` membership in the owner after the run; revoking it would contradict QA's test that pins the membership (inherit false, set true), so it is left for the go-live runbook to decide. `-v ON_ERROR_STOP=1` on the README command line repeats the script's own `\set ON_ERROR_STOP on`.

### Round 2

Verified by the orchestrator on 58e6cab: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` all 19 packages ok (QA's 9 subtests and the 4 new refusal subtests included), no `vein_scratch_%` roles or databases left, and the coverage check for VEIN-065 passes (AC-58 pass). Blocking items 1 and 2 and ride-alongs 3 to 6 are fixed; checks run before the script changes anything, which also leaves nothing behind on a refusal. No blocking items remain.

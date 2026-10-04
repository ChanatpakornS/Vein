---
id: VEIN-012
title: Write the server README and verify the plan
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 12)
acs: []
deferred: []
depends_on: [VEIN-001, VEIN-002, VEIN-003, VEIN-004, VEIN-005, VEIN-006, VEIN-007, VEIN-008, VEIN-009, VEIN-010, VEIN-011]
status: done
---

# VEIN-012 — Write the server README and verify the plan

## Goal

`src/server/README.md` documents running with or without Docker, the layout and the tenancy rules; the suite passes with `-race` from a cold `vein_test`, and `ac_coverage.py --plan ... --check` passes.

## Acceptance criteria in scope

None — enabler for the rest of Plan 1.

## Design notes

Enabler that closes Plan 1. The coverage step reads these ticket files' `acs` and `deferred`.

## Implementation

### Round 1

- **Commits:** `58d2bc7` VEIN-012 docs(server): add README with run instructions and tenancy rules
- **Files:** `src/server/README.md` (no Go file changed)
- **Checks:** `vein_test` dropped and recreated empty; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 with nine packages `ok` (cmd/vein-api, db, eligibility, httpapi, names, org, people, testdb, track); `ac_coverage.py --run --plan … --check` exit 0: AC-23 and AC-24 `pass`, AC-01, AC-02, AC-03, AC-05, AC-22 and AC-58 `partial`, `Summary: pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, `Check: PASS`
- **README checked on throwaway clusters:** the no-Docker command block ran as written (port changed) as a non-root user and gave the expected roles, UTF8 databases and scram-sha-256 auth; the full suite passed against it through `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`; `vein-api` refusals, `migrate`, default `:8080` and SIGTERM behaved as documented; the already-running-server alternative also worked. Both clusters removed; `vein` untouched. Docker not verified (no daemon; `docker compose config -q` exit 0).
- **Plan deviations:**
  1. The rule that `.sql` files follow the README's tenancy rules is in the roadmap (lines 80–82), not `AGENTS.md`.
  2. The guard has two allowlists, `nonTenantTables` and `reviewedRelations`; the README names both and says what the guard checks (row-level security, the exact policy, no TRUNCATE/REFERENCES/TRIGGER for `vein_app`, no SECURITY DEFINER function, reviewed views with `security_invoker`) and what rests on review (composite keys, the `org_id` default, constraint names).
  3. Row-level security is enabled, not forced. `orgs` keys on `id`; the `org_id → orgs` foreign key is not composite and is named only where a store reads it, so the README requires every other foreign key composite and named, and every constraint a store reads named.
  4. Added: UTF8 databases are required (`chr(5760)` fails under SQL_ASCII); the test admin must be a superuser (the guard test creates a foreign data wrapper); test URLs must be `postgres://` URLs with a user.
  5. Command blocks carry no comments (macOS zsh may not treat `#` as a comment interactively; unverified), and `curl` moved to prose, since after a foreground server in one block it would never run.
- **Round 1 plan discrepancies found (plan not edited):** Task 12 Step 2 expects `[no test files]` for `cmd/vein-api` and `testdb`, but nine packages report `ok` (and `names` is missing from its list); "`serve` (default)" suggests a `serve` command that is refused; the File structure table lacks `names.go`, `ids.go`, `savepoint.go`, `assert.go` and `OpenApp`; the Tech Stack omits `toolchain go1.25.14`; the Spec coverage AC-58 "Remaining" omits VEIN-013.
- **Not done:** none.

### Round 2

- **Commits:** `a5fb4eb` VEIN-012 fix(docs): correct the migration, trigger and error rules, guarantee UTF8, and mark the local credentials
- **Files:** `src/server/README.md`, `src/server/dev/initdb/01-roles.sql` (no Go file or migration changed)
- **Checks:** `docker compose config -q` exit 0; the no-Docker block run verbatim (port changed) under `sh -e` gave UTF8 databases, scram-sha-256, and stop/start lines that work with a stray `PGDATA`; the full suite passed against it; the existing-server path on a `--locale=C --encoding=SQL_ASCII` cluster produced UTF8 `vein` and `vein_test` (the old statement gave SQL_ASCII there), `vein-api` refused before `migrate` and served after it, and the full suite passed, also with `postgresql://` URLs; throwaway clusters removed; on the main server `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./...` nine packages `ok`; plan coverage check `pass 2 · partial 6 · … · Check: PASS`
- **Feedback addressed:** every blocking item and ride-along, each cited to the code: top-level transaction control only (dollar-quoted `BEGIN … END` allowed; `TestEmbeddedMigrationsHaveNoTransactionControl` named; applied files never re-run or checked); `ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0` in `01-roles.sql`, the existing-server SQL and the reset command; rules name their exceptions (`org.lockOrg` is the one write outside a savepoint; `CreateOrg` maps none of its insert errors; an unmapped refusal is a bug, and no unmapped error is shown to a client); public local-only credentials, with new passwords and the four URL variables elsewhere; `pg_ctl -D` explicit; `OpenApp` refuses only a database with no row-level security yet; rule 6's schema names and trigger conventions; what `tenantLeaks` checks and does not; UUID IDs, never a sequence; non-tenant tables keyed `<schema>.<name>` with `REVOKE ALL … FROM vein_app`; what the tests create and drop
- **Plan deviations:** `LOCALE_PROVIDER libc` added (on an ICU-default server `LOCALE 'C'` alone made an ICU database with a warning); the no-Docker block uses a plain `VEIN_PG` variable with `-D` everywhere instead of exporting `PGDATA`; the main server's `vein_test` now has locale C after the README reset
- **Not done:** the Docker path is not run (no daemon), so the postgres:17 image's handling of the new `CREATE DATABASE` is untested there; mapping `CreateOrg`'s errors is carried to Plan 2

### Round 3

- **Commits:** `56e33ce` VEIN-012 fix(docs): state the credential exposure, the commit-time refusal and the edited-migration drift
- **Files:** `src/server/README.md`; `src/server/dev/initdb/01-roles.sql` (two comment lines pointing at the README's Credentials section; statements unchanged)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` nine packages `ok`; plan coverage check `pass 2 · partial 6 · … · Check: PASS`; on a throwaway cluster the no-Docker block, the password-change block (old passwords then refused, SCRAM hashes stored, nothing in the log), the reset with the new password, the full suite through the test URLs with a new password containing `@` and `/` (percent-encoded), and `vein-api migrate`/serve with the new URLs all worked; the existing-server SQL plus the named `01-roles.sql` command gave UTF8 databases on a SQL_ASCII cluster; clusters removed, main server's passwords unchanged
- **Feedback addressed:** an edit to an applied migration reaches only databases that have not applied it, which then drift silently, so never edit a file any database may have applied; rule 10 covers the deferred trigger refusing at COMMIT (wrapped by `db.InOrg`, matched by `db.ConstraintViolated`; stores leave the rows passing when their statement ends, as `people.Create` does, or document the commit-time refusal), sets aside serialization failures (40001, e.g. `lockOrg`'s) for the caller to retry, and says every unmapped error (`CreateOrg`, `lockOrg`, reads, `db.InSavepoint`, last arms) is logged, never shown; a Credentials section states the exposure (anyone on the machine can log in as `vein` and run programs through `COPY … TO PROGRAM`), requires a machine only you use, gives `\password` for both roles and the four URL variables, and warns above the quick-start; the existing-server path names the `01-roles.sql` command; ride-alongs: Docker locale note, the guard's two other failure modes, `MAINTAIN` (not checked by the test; PostgreSQL 16 lacks it), default privileges limited to tables `vein` creates in `public`
- **Not done:** Docker not run; `MAINTAIN` checked only as far as PostgreSQL 16 allows; `CreateOrg`'s error mapping carried to Plan 2

### Round 4 — bounded final fix (gate waiver)

- **Commits:** `81d7c3f` VEIN-012 fix(docs): require loopback for an existing server, widen the never-shown rule, and correct the locale note
- **Files:** `src/server/README.md`; `src/server/dev/initdb/01-roles.sql` (comment only); no Go file changed
- **Checks:** `docker compose config -q` exit 0; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` nine packages `ok`; plan coverage check `pass 2 · partial 6 · … · Check: PASS`
- **Fixed:** the existing-server path requires a server holding nothing else and listening only on loopback (`SHOW listen_addresses;`), else the no-Docker cluster or Docker; rule 10 has the caller of `db.InOrg` map a deferred refusal with `db.ConstraintViolated`, sets 40P01 beside 40001, and applies "log it, never show it" to every error a store or `db.InOrg` returns unmapped; the Docker locale note says the tests cannot catch an order that differs under the image's `en_US.utf8` (the order assertions use ASCII names); the public-password warning sits under `## Run it`, before any command, with the later duplicate removed; `01-roles.sql` names `src/server/README.md`
- **Not done:** the fallback from an existing server to the no-Docker cluster or Docker would collide on port 55432 until that server stops (nothing exposed; outside the five items); the other round 3 lesser items, as decided

## QA

### Round 1 — FAIL

- **Commands:** README reset run twice, exit 0; `gofmt -l .` empty (go1.24.7 and go1.25.14); `go vet ./...` exit 0; two cold runs of `go test -race -count=1 -json ./...`: nine packages `ok`, 2,416 passed, 0 failed, 0 skipped; plan coverage check exit 0; the no-Docker block run verbatim (port changed) under POSIX `sh`, and the full suite passed against it; `vein-api` commands, refusals, default `:8080`, SIGTERM and second SIGTERM as documented; the existing-server alternative on a UTF8 cluster worked, and on a SQL_ASCII cluster set up and migrated but then failed `go test ./internal/org/`; Docker not run (no daemon).
- **Tests added:** none.

| Goal item | Result |
|---|---|
| Suite passes with `-race` from a cold `vein_test` | pass |
| `ac_coverage.py --plan … --check` passes (AC-23, AC-24 `pass`; six `partial`) | pass |
| README: running with and without Docker | fail (the existing-server path) |
| README: layout | pass |
| README: tenancy rules | fail (the migrations paragraph) |

- **Coverage check:** PASS (`pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`). **Line coverage:** cmd/vein-api 100.0%, db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Blocking:** (1) the migrations rule forbids `BEGIN`, which every migration since 0002 uses inside PL/pgSQL bodies, and omits the other refused statements; (2) the existing-server path and `dev/initdb/01-roles.sql` create databases with template1's encoding, so a SQL_ASCII server sets up and migrates cleanly, then fails every insert with a name check.
- **Plan staleness (noted):** Task 12 Step 2 expects `[no test files]` for `cmd/vein-api` and `testdb`, and omits `names`.

### Round 2 — PASS

- **Commands:** README reset, then `gofmt -l .` empty, `go vet ./...` exit 0, cold `go test -race -count=1 -json ./...` nine packages `ok`, 2,416 passed, 0 failed, 0 skipped; plan coverage check exit 0; on a `--locale=C --encoding=SQL_ASCII` cluster the existing-server SQL plus `01-roles.sql` gave UTF8 databases, `go test ./internal/org/` passed (1,046, failed in round 1) and so did the full suite, while the old statement still gave SQL_ASCII; default-locale and ICU-default clusters gave UTF8 libc-C databases and passed; the no-Docker block (port changed) gave the documented cluster and the full suite passed, also with `postgresql://` URLs; stop/start lines win over a decoy `PGDATA`; `vein-api` behaved as documented; Docker not run (no daemon).
- **Tests added:** none.

| Goal item | Result |
|---|---|
| Suite passes with `-race` from a cold `vein_test` | pass |
| Plan coverage check passes | pass |
| README: running with and without Docker (Docker not run) | pass |
| README: layout | pass |
| README: tenancy rules | pass |

- **Coverage check:** PASS (`pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`). **Line coverage:** cmd/vein-api 100.0%, db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Non-blocking notes:** rule 10 does not set aside `lockOrg`'s serialization failure (40001, documented as expected by `MoveUnit`), and its "log it, never show it" covers only `CreateOrg` and the last arms, not `lockOrg`, reads or `InSavepoint`; "editing one changes nothing" holds only where the file already ran; the existing-server block hard-codes the public superuser password on a server that may hold other data, and no command sets new passwords; the guard paragraph omits two failure modes (a list entry naming a missing relation; a missing `public.current_org_id()`) and PostgreSQL 17's `MAINTAIN`; default privileges reach only tables the owner creates in `public`.
- **Plan, not edited:** the plan's Task 12 reset command lacks `ENCODING 'UTF8' … TEMPLATE template0`.

### Round 3 — PASS

- **Commands:** README reset, `gofmt -l .` empty, `go vet ./...` exit 0, cold `go test -race -count=1 -json ./...` nine packages `ok`, 2,416 passed, 0 failed, 0 skipped; plan and ticket coverage checks exit 0; on a throwaway cluster the no-Docker block, the `\password` commands (old passwords refused, SCRAM stored, no plaintext in a `log_statement=all` log), the reset with the new password, the full suite with percent-encoded new passwords and `vein-api migrate` all worked; the existing-server path on a SQL_ASCII cluster gave UTF8 databases and the full suite passed; `COPY … TO PROGRAM` from another account ran as the server's account, as the Credentials section says.
- **Tests added:** none.
- **Changed claims:** edited-migration drift, rule 10's commit-time refusal, 40001 and "never shown" scope, the credential exposure, the guard paragraph, `MAINTAIN`, the default-privileges scope and the Docker locale note each checked against the code (file:line in the QA report).
- **Coverage check:** PASS (`pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`). **Line coverage:** cmd/vein-api 100.0%, db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Wording nits:** "never shown" should include errors `db.InOrg` returns itself; `SET CONSTRAINTS … IMMEDIATE` moves a deferred check; default privileges also reach views; no `docker compose exec` form for `\password`; the guard's "no tenant tables found" failure; two phrasing nits.

### Round 4 — PASS (bounded fix)

- **Commands:** throwaway clusters with `listen_addresses='*'` and `127.0.0.1` print `*` and `127.0.0.1`, so the README's test tells them apart; a `vein_test` under `en_US.UTF-8` passes the track tests and the full suite; README reset, `gofmt -l .` empty, `go vet ./...` exit 0, cold `go test -race -count=1 -json ./...` nine packages `ok`, 2,416 passed, 0 failed, 0 skipped; `docker compose config -q` exit 0; plan and ticket coverage checks exit 0; `81d7c3f` touches only the README and `01-roles.sql`.
- **All five changes correct** against the code: the loopback precondition; the caller of `db.InOrg` mapping a deferred refusal (`db.go:191-192`, `200-206`, `people/schema_test.go:386-388`); 40P01 beside 40001 (`units.go:116-126`); "never shown" covering every unmapped error `InOrg` returns; the locale note; the single warning under `## Run it`; the `01-roles.sql` path.
- **Coverage check:** PASS (`pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`). **Line coverage:** cmd/vein-api 100.0%, db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Notes:** `MoveUnit`'s retry advice is attached to 40001 only (retrying after 40P01 is still right); `CreateOrg` is both a store and a caller of `InOrg`, and no deferred trigger exists on `orgs` or `units` today; the image's `en_US.utf8` is unverified (no Docker daemon); the port clash on fallback is recorded.

## Feedback

### Round 1 — 2026-10-04

- **Blocking** (README accuracy and safety; it is the standard every later migration and store is held to):
  1. Migrations paragraph (lines ~166-167): forbid only top-level transaction control (`BEGIN`, `START TRANSACTION`, `COMMIT`, `END`, `ROLLBACK`, `ABORT`, `PREPARE TRANSACTION`) and statements that cannot run in a transaction block (e.g. `CREATE INDEX CONCURRENTLY`); `BEGIN … END` inside a dollar-quoted body is fine; name `TestEmbeddedMigrationsHaveNoTransactionControl`; say an applied file is never re-applied or checked, so editing it changes nothing. (QA; review)
  2. UTF8 (lines ~72-78 and `dev/initdb/01-roles.sql`): create `vein` and `vein_test` with `ENCODING 'UTF8'` from `template0` (with a matching locale), so a SQL_ASCII server cannot produce a database that migrates and then fails. (QA)
  3. Rule 10 and line ~119: "every store follows these rules" is false. `org.lockOrg` writes `orgs` outside a savepoint by design (a refused write must not release the lock), and `CreateOrg` and the stores' fallback arms pass unmapped database errors on. Name the `lockOrg` exception, require every expected refusal to be mapped, and say an unmapped error is a bug to log, never to show a client. (review; QA)
  4. Credentials (lines ~58-78): `vein` is a superuser with a public password. Say these credentials are for local development on a server holding nothing else; for any other server, set new passwords and the four URL variables. (review; security)
  5. `pg_ctl stop` (line ~69) depends on the shell's `PGDATA` and could stop another cluster; give `-D` explicitly in the stop and start lines. (review; unsafe command)
  6. `vein-api` refusal (line ~38): `OpenApp` refuses only a database where no table has row-level security; it cannot tell whether every migration has run, so tell the reader to run `migrate` first. (review; overstated)
  7. Rule 6: add the trigger conventions the migrations follow but the guard does not check: name tables and `public.current_org_id()` with their schema; a refusing trigger is a BEFORE row trigger; a deferred trigger reading tenant tables refuses a row of another organisation instead of reading it as absent (`persons_home_required`). (review)
  8. The guard paragraph (lines ~160-161): it does not check rules 1 to 3, rule 6's schema-qualification and trigger conventions, or the positive grants of rule 5; say so. (review; QA)
  9. Rule 1: entity IDs are `id uuid NOT NULL DEFAULT gen_random_uuid()`; no sequence (shared across organisations; `db.CheckID` takes UUIDs). (review)
  10. Non-tenant tables (line ~159): keyed `public.<table>` in `nonTenantTables`, and the migration must `REVOKE ALL … FROM vein_app` because default privileges grant DML. (review)
  11. Test database (line ~88): the tests create scratch databases and roles (some BYPASSRLS), drop them when they end, and drop stale `vein_scratch_*` databases the admin owns; nothing sweeps a killed run's roles; use a server you can lose. (review)
- **Non-blocking** (ride along): rule 7's exception for `orgs.id` (`CreateOrg` sets it; `lockOrg` updates it in place); rule 2 should cover exclusion constraints; materialized views and foreign tables cannot carry `security_invoker` or row-level security, so say what makes one acceptable in `reviewedRelations`; `postgresql://` URLs are accepted; toolchain download needs Go 1.21 or newer; `schema_migrations` records names without `.sql`. (QA)
- **Carried to Plan 2:** `CreateOrg` wraps the PostgreSQL error (`insert organisation: %w`) instead of mapping it; the HTTP layer must never show such an error. (QA)

### Round 2 — 2026-10-04

- **Blocking:** all 11 round 1 items confirmed; new:
  1. Migrations (lines ~206-207): "editing one changes nothing" is false; an edit reaches every database that has not applied the file (a fresh clone, `docker compose down -v`, the reset, CI), which then differs from the rest with no error. (review; QA)
  2. Rule 10 (lines ~229-240): (a) a deferred constraint trigger (rule 6) refuses at COMMIT, outside any savepoint, and fails the whole transaction; `db.InOrg` returns it wrapped and `db.ConstraintViolated` matches it, so a store whose write such a trigger checks must make the write pass in the same statement (as `people.Create` does) or document the commit-time refusal; (b) set aside `lockOrg`'s serialization failure (40001), which `MoveUnit` documents as expected; (c) "log it, never show it to a client" applies to every unmapped error, including `lockOrg`, reads and `InSavepoint`. (review; QA)
  3. Credentials (lines ~26-27, 55-59, 70-71, 81-87): state the exposure (any account on the machine can reach the public superuser on 127.0.0.1:55432 and run programs as the account running the server), require a machine only you use, give the commands to set new passwords (`\password vein`, `\password vein_app`, or `ALTER ROLE … PASSWORD`) and the four URL variables, put a one-line warning above the quick-start exports, and stop the existing-server block contradicting "holds nothing else". (review; QA; security)
  4. Line ~81-82: "the last command above" points at `pg_ctl … start`, not the `01-roles.sql` command; name it. (review; failing instruction)
- **Non-blocking** (ride along): under Docker `vein` keeps the image's locale while `vein_test` is C, so the tests check ordering under C only; the guard paragraph should add its two other failure modes (a list entry naming a missing relation; a missing `public.current_org_id()`) and PostgreSQL 17's `MAINTAIN`; default privileges reach only tables the owner creates in `public`. (review; QA)

### Round 3 — 2026-10-04

- **Correctness risks** (README wording; all round 2 fixes confirmed):
  1. Existing-server path (lines ~77-79): it never requires the server to listen only on loopback, so a public-password superuser (and `COPY … TO PROGRAM`) could be network-reachable. Make loopback-only listening a precondition, with `SHOW listen_addresses;` to check it. (review; security)
  2. Rule 10 (line ~279): "never shown" names only store errors; add errors `db.InOrg` returns itself (the commit, where a deferred refusal surfaces), say the caller of `InOrg` maps a deferred refusal with `db.ConstraintViolated`, and add deadlock 40P01 (documented by `MoveUnit`) beside 40001. (review; QA)
  3. Docker locale note (line ~120): no test checks locale-dependent order (the `track.List` order assertions use ASCII names); say what the C-only setup cannot catch instead. (review)
- **Lesser:** the warning should sit above `docker compose up`, under `## Run it`; `01-roles.sql`'s comment should name `src/server/README.md`; `SET CONSTRAINTS … IMMEDIATE`; default privileges also reach views; a `docker compose exec` form for `\password`; the guard's "no tenant tables found" failure; phrasing nits. (review; QA)
- **Decision (gate waiver, after round 3):** one bounded docs-only fix for the three correctness risks and the two placement/path items, verified by QA on those lines plus the cold suite, with no further review round. Carried elsewhere:
  - **VEIN-013:** a test pinning each applied migration's SHA-256 (the drift rule is otherwise unenforced); describe `OpenApp`'s check as it behaves (any membership, `WITH SET FALSE` included; forced-RLS owners exempt until VEIN-013 drops that exemption); name the `org_id → orgs` foreign key in rule 1's template.
  - **Plan 2:** a `*.sql` standards row in `AGENTS.md`'s capabilities table pointing at the README's tenancy rules, and the roadmap lines 80-82 to match.

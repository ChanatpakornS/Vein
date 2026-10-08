---
id: VEIN-013
title: Harden the tenant guard
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 1)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-005]
status: done
---

# VEIN-013 — Harden the tenant guard

## Goal

The tenant guard test and `db.OpenApp` refuse every remaining way, found in VEIN-005's QA and review, that a future migration or pool could leave one organisation able to read or change another's rows, and `db.InOrg` accepts only a pool `OpenApp` has checked.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | The guard flags: rewrite rules on tenant tables; privileges (including TRUNCATE, REFERENCES, TRIGGER) reachable through any role the app role can become, not only by inheritance; a `current_org_id()` whose body, volatility, owner or security differs from migration 0001; unique, primary-key and foreign-key constraints on tenant tables that omit `org_id` unless reviewed. `OpenApp` refuses a role that owns or can become the owner of any tenant table, FORCE or not, and treats a database as migrated only when a `tenant_isolation` policy exists. `InOrg` takes only the checked pool type. | VEIN-023 (HTTP 404 and server permissions, the rest of AC-58) |

## Design notes

From VEIN-005 rounds 2 and 3 (see that ticket's QA and Feedback sections):
- Guard: read `pg_rewrite` for tenant tables; test privileges with membership across every role the app role can `SET ROLE` to; compare `current_org_id()`'s `prosrc`, `provolatile`, `prosecdef` and owner with 0001; check `pg_index` (unique) and `pg_constraint` (foreign keys) for `org_id`, with a `reviewedKeys` allowlist for keys already tied to one organisation by a composite foreign key (for example ranks' `UNIQUE (track_id, level)`); run the real guard in one session (`rolledBack`).
- Guard: flag TRUNCATE on any tenant table for the app role through any role it can become (TRUNCATE fires no row trigger, so it would bypass `units_keep_root`).
- Trigger functions: pin `search_path` on `units_keep_root` and `units_id_immutable`, and use `IS DISTINCT FROM` in `units_id_immutable` (from VEIN-006 round 3); the guard can require a pinned `search_path` on every trigger function.
- `OpenApp`: drop the `NOT relforcerowsecurity` exemption from the owner check; detect migration by the `tenant_isolation` policy.
- Typed pool: `OpenApp` returns a type that `InOrg` alone accepts; update `testdb` and every caller.
- Also: refuse the remaining invisible characters in `orgs.name`, `units.name`, `tracks.name`, `ranks.name` (and `names.Clean`) (U+200C, U+200D, U+00AD, U+034F, U+115F, U+1160, U+3164, U+2800, U+2061, U+FFA0, and the U+202A–U+202E and U+2061–U+2064 ranges) with a sweep test over U+2000–U+206F; consider closing WITH HOLD cursors when a pooled connection is released.
- A migration change here is a new migration file (0001 is in use by later tickets by then): `0005_harden_tenancy.sql`.
- Full steps and verified code: the plan, Task 1 (`docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md`).
- From VEIN-012 round 3: add a test that pins each embedded migration's SHA-256 and fails on an unpinned file (the README's "never edit an applied migration" is otherwise unenforced); update `src/server/README.md` so `OpenApp`'s check reads as it behaves after this ticket (any membership, `WITH SET FALSE` included), and name the `org_id → orgs` foreign key in rule 1's template.
- Test support (from VEIN-009 round 3): `testdb.DescribeError`'s test must prove a second, different ID stays unmasked (for example a `PgError` whose `Detail` names two different org IDs), so a version masking every UUID cannot hide a leaked organisation ID from the AC-58 same-error comparisons.

## Implementation

### Round 1

- **Commits:** `b8adf66` refactor(db): make InOrg take only the pool OpenApp checked; `7800015` feat(db): refuse the owner of a forced table, detect migration by policy, refuse held cursors; `db0b10e` feat(db): harden the tenant guard and pin trigger search_path in 0005; `55c6f27` test(db): pin every migration's SHA-256, keep a second ID unmasked, and refuse a NULL unit ID; `daaecd1` docs(server): describe OpenApp, the typed pool, the hardened guard and migration pins; `a13eeae` docs(org): reflow CreateOrg's comment (all prefixed `VEIN-013`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (db 86.4%, names 100%, org 97.6%, people 95.4%, track 95.2%, testdb 73.9%); `-race -count=3 ./internal/db/` exit 0; coverage script PASS (AC-58 pass for this ticket). `vein_test` was recreated first: the designer's throwaway copy had left migrations 0005–0007 in it, which failed the base commit in `internal/track`.
- **Items landed:** the guard (one rolled-back transaction; privileges through any role the app role is a member of; rewrite rules; `current_org_id()` pinned to 0001; keys on tenant tables carry `org_id`, with `reviewedKeys`; trigger functions pin `search_path`); `OpenApp` refuses the owner of a forced table and detects migration by the `tenant_isolation` policy, plus `OpenAppConfig`; the typed `*db.AppPool` that `InOrg` alone accepts; `InOrg` refuses a `WITH HOLD` cursor (`db.ErrOpenCursor`); `0005_harden_tenancy.sql` with the U+2000–U+206F sweep; pinned `search_path` on all seven trigger functions and `IS DISTINCT FROM` in `units_id_immutable`; SHA-256 pins for every migration (matching the plan's); the `DescribeError` second-ID test; README wording for `OpenApp` and rule 1's named foreign key.
- **Proof the checks bite:** each new guard check failed with its expected message against a clone of `vein_test` with the catalog broken (TRUNCATE through a role, SELECT on `schema_migrations` through a role, a rule on `units`, `current_org_id()` made IMMUTABLE or re-bodied, keys without `org_id`, an unpinned trigger); each "flags" case failed before its check existed; code breaks for the typed pool, `OpenAppConfig`, `SET` instead of `MEMBER`, `names.Visible`, edited/unpinned/removed migrations and an every-UUID `DescribeError` each failed the new tests.
- **QA files touched** (pool type, imports and `db.OpenAppConfig` only; no assertion changed): `db/tenancy_acceptance_test.go`, `db/tenancy_round2_acceptance_test.go`, `eligibility/acceptance_test.go`, `org/units_acceptance_test.go`, `org/units_context_acceptance_test.go`, `org/units_round2_acceptance_test.go`, `org/units_round3_acceptance_test.go`, `people/schema_acceptance_test.go`, `track/track_acceptance_test.go`, and possibly `testdb/testdb_internal_test.go`.
- **Plan deviations:** `tenantLeaks` keeps its signature and wraps a new `guardLeaks`, so QA's guard calls need no change; the foreign-key guard case uses a scratch parent table (the plan's `UNIQUE INDEX … ON units (id)` would have passed on its own leak); extra tests (more guard cases, `TestAC58InOrgTakesOnlyTheCheckedPool`, `WITH INHERIT FALSE, SET FALSE`, `TestUnitsIDImmutableRefusesANullID`, a cursor premise); two of the plan's expected lines differed (the guard flagged seven trigger functions, not six); six commits instead of one; README wording differs slightly.
- **Not done:** a held cursor is refused but left in place, so that pooled connection refuses later `InOrg` calls until it is closed; exclusion constraints stay unchecked (README says so); some other blank graphic characters (U+FE00–FE0F, U+180B–180D, U+17B4/17B5) are still accepted.

### Round 2

- **Commits:** `d1486d0` fix(db): give the pool a copy of OpenAppConfig's configuration; `1468305` fix(db): build the guard's foreign-key-to-an-organisation case on scratch tables; `749bd85` fix(db): flag every non-SELECT rewrite rule on any relation; `c2faada` fix(db): destroy a pooled connection released with session state; `ab2f2bc` fix(db): say a refused role is a member of the role that bypasses row-level security; `f82feb6` test(names): check every code point names.Clean accepts against name_has_visible_char; `f4eabfe` test(people): refuse staff IDs with the graphic characters that show nothing (all prefixed `VEIN-013`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (db 88.7%); `go test -count=1 ./internal/...` exit 0 three times in a row (org failed there before item 2's fix); `-race -count=3 ./internal/db/` exit 0; coverage script PASS (AC-58 469 pass)
- **Feedback addressed:**
  1. `OpenAppConfig` passes `cfg.Copy()` to the check and the pool; QA's test passes unchanged and failed on the old code.
  2. The guard takes a list of organisations tables (`public.orgs` for the real guard); the case points at a scratch `{s}_orgs`, with a passing case for a foreign key from `org_id`; the `db` run fell from 36 s to 5 s.
  3–4. `OpenApp`/`OpenAppConfig` set an `AfterRelease` hook (2 s timeout) that destroys a released connection holding a `WITH HOLD` cursor, a temporary relation or a session `app.org_id`, or whose check fails; `InOrg`'s refusal runs `CLOSE ALL` first. Tests on a one-connection pool, through both constructors, require the backend PID to change and the state to be gone, against a premise pool without the check; ten mutations caught. README rule 7 updated.
  5. The guard flags every rule with `ev_type <> '1'` on any relation kind; a new case with an `ON INSERT … DO INSTEAD` rule on a scratch `security_invoker` view failed before the fix.
  - Ride-alongs: `AppPool.Acquire` moved to `export_test.go` (QA's test calls it); a one-way check over U+0000–U+10FFFF minus surrogates (~0.5 s); "is a member of"; `CleanStaffID` revert caught by 12 subtests.
- **Plan deviations:** the release check and `InOrg`'s cursor count use `pg_catalog.` names (a session can shadow `pg_cursors`/`pg_class` with temporary views ahead of `pg_catalog`; tested); `OpenAppConfig(nil)` returns an error; a caller's own `AfterRelease` still runs after the check, and `AppPool.Config()` returns the caller's hook; test-only `OpenAppConfigWithoutReleaseCheck`; `TestAC58InOrgRefusesAConnectionHoldingACursor` became `TestAC58InOrgRefusesAndClosesACursorHeldOnItsConnection`.
- **Not done:** other session state still survives a pooled connection (other custom settings, `SET ROLE` to a checked member role, SQL `PREPARE`, advisory locks, `LISTEN`, temporary functions or types); per-connection hooks in a caller's config (`BeforeConnect`) could change later connections' role (documented, not enforced; an `AfterConnect` check would close it); older guard cases still build views over the real `orgs` (shared read lock only); exclusion constraints and U+FE00–FE0F-style characters unchanged.

### Round 3

- **Commits:** `99a4028` fix(db): check the role of every connection an AppPool opens, after the configuration's AfterConnect; `1a9461c` fix(db): run the configuration's AfterRelease before the release check; `66fca2d` test(db): the guard flags CREATE on an own schema or the database for the app role; `283ea30` fix(db): destroy a released connection left with temporary types or functions, a LISTEN, an advisory lock, a foreign prepared statement or another role; `2793895` docs(server): describe the per-connection role check, the release check's exact list, and the CREATE guard; `8bb5688` test(db): destroy a connection left with an SQL PREPARE under a pgx-like name; `cfbf73d` docs(db): say what the release check leaves on a connection, and what a caller's AfterConnect may leave (all prefixed `VEIN-013`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1 only for QA's flaky `TestServeAnswersARequestInFlightBeforeItReturns` (db 89.2%); `go test -count=1 ./internal/...` exit 0 three times; `-race -count=3 ./internal/db/` exit 0; coverage script PASS (AC-58 532 pass). Flake rate `-count=30`: head 20/30 without `-race`, 23/30 with; base `689e3e8` 18/30 and 22/30 (unchanged by this round).
- **Feedback addressed:**
  2. `checkEachConnection` wraps `AfterConnect` (caller's hook first, then `checkAppRole`; pgxpool closes a connection whose hook errors); `Config()` returns the caller's own `AfterConnect`; `OpenAppConfig` refuses a nil `ConnConfig`. Tests: a `BeforeConnect` that switches to the owner after open makes the next statement and `InOrg` fail with `ErrRoleBypassesRLS` (`fn` never runs, no owner backend stays open); a tracer shows the check runs on each new connection after the caller's hook.
  3. The caller's `AfterRelease` runs first; false destroys without the query; otherwise the check runs and can overrule.
  4. New probes: temporary `pg_type`/`pg_proc`, `pg_listening_channels()`, the role against a per-connection baseline (recorded in pgconn's `CustomData`), this backend's advisory locks, prepared statements that are `from_sql` or not named as pgx names its own. Custom `app.*` settings other than `app.org_id` are left out: PostgreSQL 16 hides placeholder settings and `role` from `pg_settings` and `SHOW ALL`, so they cannot be listed (documented). Each carrier tested on a one-connection pool through both constructors (PID changes, state gone); the keep test shows an `InOrg` commit and cached pgx queries stay on one backend. Comments and README rule 7 list exactly what is and is not checked.
  5. The own-hook subtest uses a one-connection pool, an atomic counter behind a barrier `Acquire` and the tracer; cases for an own hook overruled, an own hook returning false, and a clean connection kept. All failed on the old order.
  - Ride-alongs: failed checks logged with `slog`, not dirty results; per-pool timeout settable for tests; the guard flags CREATE on or ownership of an own schema and CREATE on the database for the app role and its member roles; `sessionState` comment on operators; "most roles"; README hook constraint and `tx.Conn()` note.
- **Plan deviations:** `checkAppRole` takes `*pgx.Conn` with schema-qualified catalogs; a refusal at open now reads `open app database: check new connection: …` (`errors.Is` unchanged); the release check costs ~0.4–0.8 ms per release.
- **Not done:** custom session settings other than `app.org_id`; temporary operators, collations and text-search objects; QA's flaky test.

### Round 4 — bounded final fix (gate waiver)

- **Commits:** `e1d6ec3` fix(db): refuse a connection whose login role bypasses row-level security; `1144a96` fix(db): keep a prepared statement only under the name pgx derives from its text; `9076ede` test(db): show the owner-backend count sees an owner backend before relying on it seeing none; `19e882f` fix(db): refuse a configuration with PrepareConn or BeforeAcquire; `46b3a4d` fix(db): refuse a release check timeout that is not positive; `40f6aac` fix(db): refuse a new connection the configuration's AfterConnect left session state on; `087dacf` fix(db): put a deadline on the checks of a new connection; `bb09e62` test(db): the release check takes the roles a caller's AfterConnect leaves as the baseline; `33d8330` test(db): delete the organisation rows the release tests commit; `4537ac8` test(db): check CREATE on every schema but pg_toast and the temporary ones; `ebd5387` docs(db): list temporary operators, collations and text-search objects as unchecked (all prefixed `VEIN-013`)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 three times (db 89.6%); `go test -count=1 ./internal/...` exit 0 three times; `-race -count=3 ./internal/db/` exit 0; coverage script PASS (AC-58 618 pass)
- **Fixed:** the login role (`pg_stat_activity.usesysid` for the backend) and its member roles are checked with the session and current roles, failing closed when not found; QA's `TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn` passes unchanged. A protocol-level statement is kept only under pgx v5.11's exact derivation from its SQL (`stmtcache_`/`stmt_` + the first 24 bytes of its SHA-256 in hex), with carrier and kept (non-ASCII) cases; cheaper than the old regex (513 statements: 3.64 → 1.01 ms per release). The owner-backend test asserts its filter sees an owner backend first. `PrepareConn`/`BeforeAcquire` are refused. The session-state check runs once at connect, after the caller's `AfterConnect` and the baseline, refusing a dirty connection (also for startup parameters). The connect-time checks share a 5 s deadline. A non-positive release timeout is refused (the no-check variant is the unexported `openAppWithoutReleaseCheck`). Baseline-after-hook test; test rows cleaned up (44 before, 0 now); the CREATE check covers every schema but `pg_toast*`/`pg_temp*`; the docs list temporary operators, collations and text-search objects as unchecked.
- **Not done:** the "login role not found" refusal has no test (PostgreSQL cannot hide a backend's own row); a value pasted into SQL that pgx prepares stays visible in `pg_prepared_statements` (the docs say to pass every value as a parameter).

## QA

### Round 1 — FAIL

- **Inputs:** `sql-tester` case script for `0005_harden_tenancy.sql` (1054 cases): all pass against `vein_test` at 0005, no rows left; five mutations (`<>` back in `units_id_immutable`, an unpinned trigger function, U+200C dropped from `name_has_visible_char`, TRUNCATE granted to `vein_app`, an inline name check) each fail the expected cases.
- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1 (QA's new test); `-race -count=3 ./internal/db/` exit 1 (same, 3 of 3); `go test -count=1 ./internal/...` exit 1 at head, 4 of 4 (the org regression below), exit 0 at base 2 of 2; coverage script exit 1.
- **Tests added:** commit `7860659`, `internal/db/hardening_acceptance_test.go`: `TestAC58AnAppPoolOnlyEverConnectsAsTheCheckedRole` (2), `TestAC58OpenAppRefusesARoleThatItselfOwnsAForcedTable`, `TestAC58TenantLeaksRunsTheHardenedGuard` (7), `TestNameChecksRefuseTheCharactersMigration0005Adds` (closes a gap: with all six name checks reverted to the pre-0005 expression, every name package still passed).
- **QA files touched by the developer:** only types, imports, `db.OpenAppConfig` and the one `appPool` rename; no assertion changed.
- **Breaks caught:** the guard (19 of 23 by the developer's tests; QA's tests catch the IMMUTABLE-only and dropped-leak breaks); `OpenApp` (FORCE exemption, `MEMBER` changed to `SET` or `USAGE`, migrated-by-any-RLS-table, `OpenAppConfig` skipping the check); `*db.AppPool` cannot be built, converted or passed a raw pool from another package; WITH HOLD; the pins; `DescribeError`; the sweep.

| AC | Tests | Result |
|---|---|---|
| AC-58 | `TestAC58AnAppPoolOnlyEverConnectsAsTheCheckedRole/AC-58/a config the caller changes after OpenAppConfig …` | fail |
| AC-58 | guard, `OpenApp`, typed pool, WITH HOLD tests (444 in all) | pass |

- **Blocking:** (1) `OpenAppConfig` passes the caller's `*pgxpool.Config` to `pgxpool.NewWithConfig` uncopied; pgx re-reads it for each new connection, so a caller changing it after the check opens later connections as another role (`InOrg` ran as the superuser `vein`); `cfg.Copy()` fixes it in an overlay. (2) Regression: the guard case `AC-58/flags a foreign key to orgs on a column other than org_id` (`tenant_guard_test.go:262-264`) adds a foreign key to the real `orgs` in the shared `vein_test`, taking SHARE ROW EXCLUSIVE behind the org tests' open transactions, so other packages' inserts queue ~30s and `org`'s `TestAC01AnEditWhoseContextEndsReportsTheContextWhereverItWaits/…AddUnit…` fails every run without `-race`.
- **Coverage check:** FAIL (AC-58: 444 pass, 2 fail). **Line coverage:** cmd/vein-api 100.0%, db 87.0%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 98.1%, people 95.4%, testdb 74.5%, track 95.2%.
- **Notes:** no people test catches `people.CleanStaffID` reverting to the pre-0005 rule; a temp table `ON COMMIT PRESERVE ROWS` carries rows to the next `InOrg` on a pooled connection.

### Round 2 — FAIL

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1, 0, 1 (the flaky test below); `go test -count=1 ./internal/...` exit 0 three times (org ~35 s, db ~6 s); `-race -count=3 ./internal/db/` exit 0; `TestServeAnswersARequestInFlightBeforeItReturns` `-count=30`: 21 of 30 fail at head, 0 of 30 at `749bd85`, 20 of 30 at `c2faada`, 0 of 30 at head with only `OpenApp`'s release check turned off; sql-tester script 1054 cases pass; coverage script exit 0.
- **Tests added:** commit `a3e9944`, `internal/db/hardening_round2_acceptance_test.go`: `TestAC58EveryConnectionAnAppPoolLendsIsTheCheckedRole` (catches a removed `cfg.Copy()`, which the round 1 test no longer reaches since the hook holds the checked connection); `TestAC58TheNextOrganisationOnAPooledConnectionSeesNothingTheLastOneLeft` (4 carriers × both constructors); `TestAC58AStatementPreparedForOneOrganisationShowsTheNextOnlyItsOwnRows`.
- **Round 1 blockers:** config copy fixed; no `Lock:relation` waits across three `./internal/...` runs (141 `Lock:transactionid` waits, the org-lock tests' own row locks, ≤ 2 s).
- **Breaks caught:** 16 of 18 hook mutations (the survivors: unqualified `pg_cursors` inside the check, harmless since a fake view trips the `pg_class` clause; `cfg.Copy()` removal, now caught by QA's test); 5 of 5 rewrite-rule mutations; every ride-along.
- **Uncovered carriers probed** (one-connection checked pool, organisation B next): a temporary function, a temporary enum type, a temporary domain's default, a session custom setting, `PREPARE` with a literal and a `LISTEN` channel name can carry A's data; none carries scope (`PREPARE` shows B only B's rows; `SET ROLE` survives but policies apply to PUBLIC; advisory locks hold no rows; `vein_app` cannot set its own default `app.org_id`). Not blocking (only deliberate writes of rows into DDL or settings leak), but `OpenApp`'s comment, the `AppPool` comment and README rule 7 overstate the check.

| AC | Tests | Result |
|---|---|---|
| AC-58 | 487 tests (config copy, every connection checked, release check, next organisation sees nothing, cursor refusal, prepared statements, guard incl. view rules) | pass |

- **Blocking:** regression: `cmd/vein-api` `TestServeAnswersARequestInFlightBeforeItReturns` (QA's file) fails ~2 runs in 3 since `c2faada`: the release check's background query passes through the test's database gate, which reports "held" before `/healthz` reaches the server, so the test stops the server first. A broken test premise, not a server defect.
- **Coverage check:** PASS (AC-58 487 pass). **Line coverage:** cmd/vein-api 100.0%, db 88.7%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 74.5%, track 95.2%.
- **Note:** `tx.Conn()` from `AppPool.Begin` exposes the `*pgx.Conn`; using it after commit would get past the release check.

### Round 3 — FAIL

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1 three times, `go test -count=1 ./internal/...` exit 1 three times, `-race -count=3 ./internal/db/` exit 1 — only QA's new `TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn`; `-race -json`: 2629 pass, 3 fail, 0 skip; the in-flight test `-count=50` and `-count=300` exit 0 with and without `-race` (failed 18/30 before); rounds 1–2 QA tests pass; sql-tester script 1054 pass; coverage script exit 1.
- **Tests changed and added:** `dd6fac2` (the in-flight shutdown test's gate holds back only pgx's ping message; M8, M9, M19, M20 still caught); `bfdad8c`, `12ff9a9` (`internal/db/hardening_round3_acceptance_test.go`): `TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn` (fails), `TestAC58TheNextOrganisationSeesNoSessionStateTheLastOneLeft` (12 carriers × both constructors), `TestAC58PgxOwnStatementsDoNotChurnTheConnection` (8 cases), `TestAC58AConnectionTheConfigurationsAfterConnectFailsIsNeverLent`.
- **Verified:** per-connection role check (9 breaks caught), release hook order (5), new release probes (16 clause breaks caught; pgx's own statements never churn in any query mode, with an overflowing cache, with `stmt_` names), the CREATE guard (7). Unchecked carriers (custom settings, temporary operators, collations, text-search objects) can carry a value but no scope and no ordinary code path uses them; the docs omit the last three.

| AC | Tests | Result |
|---|---|---|
| AC-58 | `TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn/AC-58/*` (2) | fail |
| AC-58 | 589 others | pass |

- **Blocking:** a connection that logs in as the schema owner passes the check when the caller's `AfterConnect` runs `SET SESSION AUTHORIZATION vein_app`: `appRoleCheck` (`db.go:305-311`) reads only `current_user` and `session_user`, which both then name `vein_app`, while the backend's login role (`pg_stat_activity.usename`) is still `vein`; `fn` can `RESET SESSION AUTHORIZATION` and read every organisation (23,960 rows seen). Only a hook can trigger it (PostgreSQL 16 ignores `session_authorization` at startup and in `ALTER ROLE … SET`).
- **Coverage check:** FAIL (AC-58: 589 pass, 3 fail). **Line coverage:** cmd/vein-api 100.0%, db 89.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 74.5%, track 95.2%.
- **Notes:** pgx's cached statements keep their SQL in `pg_prepared_statements`, so an ID pasted into SQL instead of passed as a parameter would be visible there; `serveOn` returning before `Serve` (X5) still survives.

### Round 4 — PASS (bounded fix)

QA's run was cut off by a container restart after its probes, mutations and regressions; the orchestrator ran the remaining official checks from QA's notes.

- **Tests added:** commit `39452e9`, `internal/db/hardening_round4_acceptance_test.go`: near-pgx statement names (trailing space, upper-case hex, NFC name on NFD text, 63-byte truncation, 1 MiB text) × both constructors with a premise; a 1 MiB pgx-cached statement kept; the login role found with `track_activities = off` (a plain login opens; a superuser behind `SET SESSION AUTHORIZATION` is refused, also inside an open transaction); the connect check gives up at ~5 s; a startup `-c app.org_id` and `AfterConnect` carriers refused.
- **Probes:** `track_activities = off` keeps the backend's own row with `usesysid`; startup `-c role=` and per-role settings leave `session_user` as the owner (caught); `session_authorization` is ignored at startup and in `ALTER ROLE … SET`; every near-pgx statement name is destroyed and every exact one kept; the connect-state check refuses SQL `PREPARE`, advisory locks, held cursors, temporary functions and enums, a session `app.org_id`, a local organisation in an open transaction, caller-named statements and startup `app.org_id`; the deadline fails at 5.009 s wrapping `DeadlineExceeded`; the test-only constructors are unreachable from other packages; `CREATE` granted on `pg_catalog` or `information_schema` fails the real guard.
- **Mutations:** 12 of 12 killed (timeout 1 h, old regex, `lower(name)`, prefix match, NFC normalisation, `rtrim`, no login role, no connect-state check, state filter on the login row, `PrepareConn` refusal off, timeout 0 accepted, deadline on the caller's hook).
- **Regressions:** rounds 1–3 QA tests pass under `-race`; the in-flight test passes `-count=50`; the sql-tester script passes 1054 cases.
- **Official runs (orchestrator):** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 three times; `go test -count=1 ./internal/...` exit 0 three times; `-race -count=3 ./internal/db/` exit 0; `-race -json`: 2689 passed, 0 failed, 0 skipped; no scratch databases left.

| AC | Tests | Result |
|---|---|---|
| AC-58 | 649 tests | pass |

- **Coverage check:** PASS. **Line coverage:** cmd/vein-api 100.0%, db 90.0%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.9%, track 95.2%.
- **Notes (non-blocking):** a caller's `ShouldPing` can run SQL on the lent connection after the release check (a `set_config('app.org_id', …, false)` there makes unscoped reads outside `InOrg` see that organisation; `InOrg` for another organisation sees nothing), the same class as `PrepareConn`, reachable only from a caller-written config; the db package's other tests still leave 18 organisation rows per run and QA's round 3 tests 147.

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `db.OpenAppConfig` keeps the caller's config: copy it (`cfg.Copy()`) before the check and the pool, so no later change reaches the pool's connections; correct `checkAppRole`'s "every connection uses the same settings" comment for this path. (QA)
  2. The guard case adding a foreign key to the real `orgs` (`tenant_guard_test.go:262-264`) locks a shared table and breaks `org`'s context test without `-race`; build the case on scratch tables only, as the other foreign-key case does, and show `go test -count=1 ./internal/...` passes repeatedly. (QA)
  3. `db.go:231`: refusing a held cursor leaves it in place, so that pooled connection fails every later `InOrg` and can still hand unscoped calls another organisation's rows. Close held cursors in the refusal (`CLOSE ALL`), or better, see item 4. (review)
  4. `db.go:221`: other session state survives `COMMIT` on a pooled connection: temp tables (`ON COMMIT PRESERVE ROWS`, e.g. `CREATE TEMP TABLE … AS SELECT * FROM units`) and session-level `set_config('app.org_id', …, false)`. Destroy a dirty connection on release with pgx's `AfterRelease` hook in `OpenApp`/`OpenAppConfig` (held cursors, temp relations, a non-empty session `app.org_id`), with tests that each carrier is gone before the next caller. (review; QA)
  5. `db_test.go:387`: the rewrite-rule check skips non-table relations; a non-SELECT rule on a reviewed `security_invoker` view runs with its owner's privileges and bypasses row-level security. Check every non-SELECT rule on any relation kind, with a view case. (review)
- **Non-blocking** (ride along): delete the unused `AppPool.Acquire` (a raw `*pgxpool.Conn` can `Hijack()` out of the pool and any hook); extend the visible-character agreement test to a one-way check over every code point (`names.Clean` accepts ⇒ `name_has_visible_char` accepts); the refusal says "can SET ROLE to" for a membership that cannot, say "is a member of"; a people test that catches `CleanStaffID` reverting to the pre-0005 rule. (review; QA)

### Round 2 — 2026-10-04

- **Blocking** (all round 1 fixes confirmed):
  1. Regression: `TestServeAnswersARequestInFlightBeforeItReturns` is flaky since the release hook (the hook's check query passes through the test's database gate). QA fixes its own test after the developer's round 3 lands (wait until the pool is idle before `gate.hold()`, or gate only the ping), without weakening it. (QA)
  2. `db.go:130`: the role is checked once, on one connection; a caller's `BeforeConnect`, `AfterConnect`, `DialFunc` or fallback can put later connections on another user, server or role. Wrap `AfterConnect` so the caller's hook runs first and `checkAppRole` second on every new connection (an error closes it); `Config()` returns the caller's `AfterConnect`; test a `BeforeConnect` that switches to the owner after open. (review)
  3. `db.go:187`: the caller's own `AfterRelease` runs after the check, so state it leaves is unchecked; run it first, then the check. (review)
  4. `db.go:168-172`: other session state passes the check: other custom settings, temporary functions, types and domains, SQL `PREPARE`, `LISTEN`, `SET ROLE`, session advisory locks. Extend the check where it is cheap and reliable (temporary `pg_type`/`pg_proc`, `pg_listening_channels()`, `current_user <> session_user`, own advisory locks, session-sourced `app.*` settings, prepared statements pgx did not make), proving a plain `InOrg` commit still keeps the connection; narrow the comments and README rule 7 to exactly what is checked. (review; QA)
  5. `release_test.go:229`: the own-hook subtest can pass on a stale signal from opening and never asserts the order; use a one-connection pool and a counter behind a barrier statement, and add cases: an own hook returning true on a dirty connection is overruled; a clean connection is kept (same backend PID across two statements). (review)
- **Non-blocking** (ride along): log a failed release check with `slog` (not a dirty result) and make the timeout settable for a test; the guard checks that the app role and its member roles hold no `CREATE` on any own schema or on the database, and the comment says operators resolve through `search_path`; `OpenAppConfig` returns an error for a nil `ConnConfig`; comments at `db.go:200` and `db_test.go:163-165` say "most roles" for `SET ROLE`; README `OpenApp` paragraph states the hook constraint; mention `tx.Conn()` after commit in rule 7. (review; QA)

### Round 3 — 2026-10-04

- **Blocking:**
  1. The login role escapes the per-connection check behind `SET SESSION AUTHORIZATION` in a caller's `AfterConnect`; the check must also refuse a connection whose login role (the backend's authenticated user, e.g. `pg_stat_activity.usesysid` for `pg_backend_pid()`) bypasses row-level security or owns a tenant table; QA's `TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn` must pass unchanged; correct the `OpenApp` comment and README. (QA)
  2. `db.go:257-258`: a prepared statement is trusted by its name's shape; a protocol-level statement under a `stmtcache_<48 hex>` name with a literal in its SQL is kept. Accept a name only if it equals pgx's derivation from the statement's SQL text, with a carrier test and a kept `stmt_` case; correct the three docs that call the name test exact. (review)
  3. `connect_check_test.go:98-115`: the "no owner backend stays open" loop has no premise that its filter can see an owner backend; assert it sees one while the premise pool is open. (review)
- **Lesser** (review): `PrepareConn` and `BeforeAcquire` run after the release check; a caller's `AfterConnect` can leave session state for the first caller; the connect-time check has no deadline; a non-positive release timeout silently turns the check off; the baseline-after-hook claim has no test; release tests commit organisation rows nothing removes; the CREATE check's schema filter skips `pg_catalog`. Docs omit temporary operators, collations and text-search objects from the unchecked list. (review; QA)
- **Decision (gate waiver, after round 3):** one bounded final fix: the three blocking items, plus refusing `PrepareConn`/`BeforeAcquire`, re-checking session state after the caller's `AfterConnect`, a deadline on the connect check, refusing a non-positive timeout (a separate unexported constructor for the test-only variant), the baseline-after-hook test, test-row cleanup, the CREATE check over every non-temporary schema, and the unchecked list in the docs. Verified by a focused QA check and a focused review of the fix; no further round after that.

### Round 4 — 2026-10-05

- **Blocking:** none. QA PASS; every round 3 item confirmed by the review against pgx v5.11, puddle and PostgreSQL 16.
- **Carried to VEIN-016** (it already changes the guard and the README):
  - Refuse `ShouldPing` in `OpenAppConfig` (pgxpool hands it the lent connection after the release check), and refuse or document a `ConnConfig.Tracer` implementing `pgxpool.AcquireTracer`; correct the `AppPool` comment and README. (review; QA; correctness risk, caller-written config only)
  - The deadline test accepts any deadline and the non-positive-timeout test any error: assert `0 < left <= ConnectCheckTimeout` and the refusal's text. (review)
  - Delete the organisation rows `inorg_cursor_test.go` and QA's round 2–3 tests commit. (review; QA)
  - Docs: ordinary session settings (`search_path`, `application_name`, `statement_timeout`) are also unchecked; a timed-out connect check fails with `context.DeadlineExceeded`, not the refusal. (review)
  - Name the login role in the refusal's text when it is the one refused. (review)
  - Sort statement names with `COLLATE "C"` in `release_test.go:524`. (review)
- **Decision (gate waiver):** done after the bounded fix; the items above ride with VEIN-016.

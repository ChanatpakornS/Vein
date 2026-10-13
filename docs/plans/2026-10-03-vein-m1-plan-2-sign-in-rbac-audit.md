# Vein M1 Plan 2 — Sign-in, RBAC and the Audit Writer Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`. Task 1 is the existing ticket VEIN-013; Tasks 2–15 become VEIN-014 to VEIN-027 in order. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** an invited person opens their organisation's subdomain, signs in to
the React app with their staff ID and one-time code, sets a password, and is
asked to link LINE, which needs their explicit consent. Every API endpoint
checks the caller's roles on the server, answers another organisation's data
as not found, and every change it makes to roles, invites and LINE links
writes an append-only audit event.

**Architecture:**
- **Organisation before sign-in (A1).** Every request names its organisation
  by its host, `<slug>.<VEIN_BASE_DOMAIN>`, such as `wattana.vein.example`,
  or `wattana.localhost` in development. `httpapi` finds the organisation
  with `org.IDBySlug`, the one read that crosses organisations, through the
  reviewed `SECURITY DEFINER` function `org_by_slug` (A2). Everything else
  runs in `db.InOrg` for that organisation, so row-level security still
  decides what exists. An unknown host answers exactly as a missing thing
  does: 404 `not_found` (AC-58).
- **Sessions.** A random 256-bit token in a host-only, `HttpOnly`,
  `SameSite=Lax` cookie, `vein_session`. The database stores only its
  SHA-256, in the tenant table `sessions`. The organisation is known from
  the host before the session is read, so the session is read inside
  `db.InOrg`, and no cross-organisation session lookup exists: a token of
  organisation A sent to B's host finds no row.
- **Secrets.** Passwords and one-time codes are argon2id hashes (OWASP
  parameters). A code is 10 Crockford base-32 symbols (50 bits), lasts 72
  hours and works once. Ten wrong secrets in a row lock a person's sign-in
  for 15 minutes. An unknown staff ID costs the same time as a wrong
  password, and every refusal reads the same.
- **Roles (AC-06).** The permission catalogue and the five built-in roles are
  Go constants in `internal/rbac`. Custom roles and assignments are tenant
  tables. A grant at a unit covers its subtree (`org.Tree.Contains`).
  Assigning a role needs `roles.manage` at the unit and every permission
  the role holds there, so nobody grants more than they have. The last
  active Org Admin at the root cannot be removed.
- **Every endpoint checks roles (AC-58).** One route table declares each
  route's access: public, any session, a member who has set a password, or
  one permission. A route with a permission must call `authorize` with the
  unit it acts on; if it returns without doing so, the server answers 500
  and logs it, and the route-table test fails. Each request runs in one
  `db.InOrg` transaction: session, grants, check, change and audit event
  commit together or not at all.
- **Audit (AC-50, A5).** `audit.Record` writes in the transaction of the
  change. `audit_events` is append-only: `vein_app` holds neither `UPDATE`
  nor `DELETE` on it, and a trigger refuses `UPDATE`, `DELETE` and
  `TRUNCATE` from every role. Events copy the actor's name and the target's
  label, and hold IDs and display names only, so PDPA deletion (Plan 9)
  anonymises the person's row and leaves the log as it was.
- **Errors (A6).** Handlers answer `{"error":{"code":"…","params":{…}}}` with
  a stable code that the SPA translates. Any error the handler does not map
  is logged with `slog` and answered as 500 `internal`, without its text
  (README rule 10; VEIN-012 carry-over). Every handler works under
  `r.Context()` with a 15-second deadline, so `serve`'s deferred pool close
  stays bounded (VEIN-011 carry-over).
- **LINE (AC-09).** `internal/line` defines a `Provider` interface and a LINE
  Login v2.1 client tested against a recorded LINE server; the API tests use
  a fake provider, so no test needs LINE's network. Linking needs a consent
  flag in the request, records when consent was given, and is audited.
- **The app.** `src/web` is React and TypeScript on Next.js (App Router),
  built as a static export: one HTML file per route, and every screen a
  Client Component that loads its data from the API with TanStack Query
  (product owner's decision of 2026-10-08). `vein-api` serves the build
  from `VEIN_WEB_DIR` on the same origin, with the API under `/api/v1`,
  each page under a Content-Security-Policy that names its inline scripts'
  hashes; in development it passes the app's paths to `next dev` at
  `VEIN_WEB_DEV_URL`, keeping the host. No Node process runs in
  production. `src/server/internal/httpapi/openapi.json` is the API
  contract; the app's types are generated from it (A6).

**Tech stack:** Go 1.25 with pgx v5.11 and `golang.org/x/crypto` (argon2id);
PostgreSQL 16 or newer (17 under Docker); Node 22.13 or newer with pnpm 10;
Next.js 16 (App Router, as a static export that `vein-api` serves), React
19, TanStack Query, i18next with react-i18next, Tailwind CSS 4, Vitest with
Testing Library and jsdom, ESLint and Prettier, openapi-typescript and
openapi-fetch (product owner's decision of 2026-10-08, replacing Vite and
React Router). Exact versions are pinned in `src/web/package.json` and
`pnpm-lock.yaml` (Task 13).

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-06, AC-09, AC-50, AC-58).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Plan 1, for the conventions this plan keeps:
  [`2026-10-03-vein-m1-plan-1-foundation.md`](2026-10-03-vein-m1-plan-1-foundation.md).
- `src/server/README.md`: its tenancy rules bind every migration and store
  in this plan.
- Standards: `.claude/skills/go-standards/SKILL.md`; from Task 2,
  `.claude/skills/sql-standards/SKILL.md` and
  `.claude/skills/typescript-standards/SKILL.md`.

**Conventions:**
- Run Go commands from `src/server/` and web commands from `src/web/`,
  unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432` set up as
  `src/server/README.md` says, with or without Docker. To use another
  server, set `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`.
- A test that proves an AC carries the AC id in its name: `TestAC09…`, a
  subtest `AC-09/…`, or, in Vitest, a `describe` or `it` title containing
  `AC-09`. `.claude/scripts/ac_coverage.py` reads Go tests with `--run`, and
  Vitest results with `--results src/web/test-results/vitest.json`, which
  `pnpm test:json` writes in the Vitest JSON reporter's format
  (`testResults[].assertionResults[].fullName`).
- Every migration is a new file, pinned in `migrationPins`
  (`internal/db/migration_pins_test.go`) from Task 1 on.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.
- The gate waiver of 2026-10-04 applies: the orchestrator adopts the
  recommended answer of each decision below and records it.

**Branch:** the M1 story branch: the branch the session assigns, or
`feat/vein-m1`. Never commit to `main`.

---

## Decisions

The architecture questions A0–A6 were open
([delivery workflow session](../raw/2026-10-03-delivery-workflow-session.md)).
Plan 2 needs answers for A1, A2, A5 and A6. Each answer below was checked
against the code as Plan 1 left it. Under the gate waiver it is the answer
work proceeds on; the orchestrator records it.

| # | Question | Decision | Why, against the code |
|---|---|---|---|
| A0 | Modular monolith in a monorepo | **Kept.** One repository with `src/server` and `src/web`; one binary, `vein-api`, with the commands `serve`, `migrate` and, from Task 9, `create-org`. A package writes only its own tables; it may read another package's tables in a join when it needs one snapshot, as `auth.Lookup` reads `persons`. | Plan 1 already packages by domain (`org`, `track`, `people`), and the single-transaction rules of README rule 10 need one database and one process. Plan 2 adds `auth`, `audit`, `rbac` and `line` the same way. |
| A1 | Organisation before sign-in | **A subdomain per organisation**, `<slug>.<base domain>`; `orgs.slug` holds it. | Staff IDs are unique only per organisation (`persons_staff_id_unique` is `(org_id, staff_id)`), and row-level security hides every row until `app.org_id` is set, so sign-in must know the organisation first. A subdomain gives it before any form is filled in, and a host-only cookie keeps each organisation's session to its own host. An org code on the form would need the same cross-organisation lookup and would share one cookie across organisations. Cost: wildcard DNS and a wildcard certificate (Plan 6), and `*.localhost` in development (Task 15). |
| A2 | Reads across organisations | **A reviewed allowlist of `SECURITY DEFINER` functions, pinned by the tenant guard.** Plan 2 adds exactly one, `org_by_slug(text) → uuid`. The guard (`reviewedDefiners` in `internal/db/db_test.go`) fails unless each such function matches its review exactly: body, result type, `LANGUAGE sql`, `STABLE`, `search_path` set to exactly `pg_catalog, pg_temp`, owned by the owner of `orgs`, and executable by `vein_app` alone. Any other definer function still fails the guard. README rule 6 changes from "no function is `SECURITY DEFINER`" to "none, unless reviewed into `reviewedDefiners`" (Task 4). | The current guard fails on every definer function, and VEIN-013 hardens it further, so a definer function needs a review the guard can enforce, not an exemption. Pinning the body means any change to the function is a change to the test, in the same review. `session_lookup` is **not** needed: A1 gives the organisation before the session is read, so sessions are read inside `db.InOrg`. `claim_jobs` waits for A4 (Plans 8–9) and will need its own review entry or a per-organisation loop. A global table without row-level security would expose every organisation's slug and ID to `vein_app` and break `nonTenantTables`' rule that `vein_app` holds no privilege on them; a `BYPASSRLS` role is refused by `db.OpenApp` and would widen every bug to all tenants. |
| A3 | Write skew across listings | Not needed in Plan 2. | No Plan 2 write changes a holder or a shift time. Plan 2's one write-skew risk, two admins removing the last two Org Admins, is handled by `rbac.Unassign` locking the Org Admin rows in ID order (Task 8). |
| A4 | Time-driven work | Not needed in Plan 2. | Session and code expiry are enforced when read (`expires_at > now`), and an expired row signs no one in, so no job is needed yet. Clearing expired rows can join the jobs table when A4 lands (Plans 8–9). |
| A5 | Append-only audit vs PDPA deletion | **Append-only in the database; before and after hold IDs and display names only; names copied into the event; PDPA deletion anonymises the person's row.** | Migration 0001's default privileges grant `vein_app` `UPDATE` and `DELETE` on every new table, so 0008 revokes them on `audit_events`, and a trigger refuses both, and `TRUNCATE`, for every role. AC-61 keeps a deleted person's name where the audit log references it: the event's `actor_name` and `target_label` keep it, so the `persons` row can be anonymised while the foreign keys from `audit_events` stay valid. The guard's `appendOnlyTables` fails if `vein_app` regains `UPDATE` or `DELETE`. |
| A6 | API contract and translations | **OpenAPI as the contract, generated TypeScript types, hand-written Go handlers, error codes translated in the SPA.** The contract is `internal/httpapi/openapi.json` (JSON, so the Go test reads it with the standard library). A Go test fails if the router and the contract disagree on any route or its access. `pnpm gen:api` writes `src/web/src/api/schema.ts` with openapi-typescript, and `pnpm check:api` fails if it is out of date. The SPA calls the API through openapi-fetch. LINE push texts come from a Go catalogue when notifications arrive (Plan 9). | `healthz` already answers small JSON bodies by hand, and the API stays small in Plan 2, so hand-written handlers stay readable. Generating the types keeps the SPA and the server in step without a Go code generator. |

**Also settled here:**
- **LINE channels.** Plan 2 reads one LINE Login channel from
  `VEIN_LINE_CHANNEL_ID` and `VEIN_LINE_CHANNEL_SECRET`, which suits the
  one-hospital pilot (Plan 6). LINE user IDs are per provider, and
  Messaging API pushes need the ID under the organisation's own Official
  Account, so Plan 3's settings (AC-08) replace the variables with each
  organisation's channel. Without the variables, linking answers 503
  `line_unavailable`, and the prompt still offers "Skip for now".
- **The first person.** Plan 3 brings the admin screens, so Plan 2's
  `vein-api create-org` (Task 9) creates an organisation with its address,
  root unit, one track and its first Org Admin, and prints their one-time
  code. That is the invited person who signs in at the end of this plan.
- **Playwright** stays in Plan 5, as the roadmap says. The end-to-end proof
  of this plan is a Go test that drives the whole journey through the real
  HTTP server and database (Task 14), plus Vitest tests of each screen.

## Carry-overs

| From | Item | Task |
|---|---|---|
| VEIN-005, VEIN-006, VEIN-009, VEIN-012 | Guard hardening, typed pool, invisible characters, migration pins, `DescribeError` second ID, README `OpenApp` wording (VEIN-013's design notes) | 1 |
| VEIN-012 round 3 | A `*.sql` row in `AGENTS.md`'s capabilities table pointing at the README's tenancy rules; roadmap lines ~80–82 to match | 2 |
| Roadmap | TypeScript standards before the first `.ts` file, as `.claude/skills/typescript-standards/SKILL.md` plus an `AGENTS.md` row | 2 |
| Found in system design | `.claude/hooks/enforce_ai_skills.py` keys its once-per-session marker by the file's stem, `SKILL`, so after `go-standards` loads, no other skill is ever injected. Key it by the skill's path. | 2 |
| VEIN-011 round 3 | Inject the listener into `serve`, as `ready` is, so the default-address test needs no process-wide `RLIMIT_NOFILE` change | 3 |
| VEIN-011 round 3 | Skip the SIGINT subtests when SIGINT was ignored at process start, and qualify `notifyContext`'s doc | 3 |
| VEIN-011 rounds 1 and 3 | `unexpected argument %q after migrate` echoes the raw argument; show only plain arguments | 3 |
| VEIN-011 round 3 | `serve`'s deferred `pool.Close()` is bounded only because `healthz` honours `r.Context()`: every Plan 2 handler works under `r.Context()` with a deadline | 10 |
| Found in system design | The two migrate tests in `cmd/vein-api` compare with the shared test database's `schema_migrations`, where a `db` package test records a scratch version for a moment, so they fail now and then when packages run in parallel; compare with `db.Versions()` | 3 |
| VEIN-012 round 1 | `CreateOrg` wraps the PostgreSQL error instead of mapping it; the HTTP layer never shows an unmapped error | 4 (mapping), 10 (never shown) |
| Plan 1, Task 12 | Its expected output and reset command were stale; fixed in Plan 1 itself during this system design | — |

---

## Tasks and tickets

| Task | Ticket | Title | ACs (deferred part → where) | Depends on |
|---|---|---|---|---|
| 1 | VEIN-013 | Harden the tenant guard | AC-58 (rest → Task 11) | VEIN-005 |
| 2 | VEIN-014 | Add the SQL and TypeScript standards | — | — |
| 3 | VEIN-015 | Tidy the vein-api command | — | — |
| 4 | VEIN-016 | Address organisations by subdomain | AC-58 (rest → Task 11) | 1, 2 |
| 5 | VEIN-017 | Hash passwords and one-time codes | AC-09 (rest → Task 14) | — |
| 6 | VEIN-018 | Store credentials and sessions | AC-09 (→ 14), AC-58 (→ 11) | 4, 5 |
| 7 | VEIN-019 | Write the audit log | AC-50 (rest → Plan 9) | 6 |
| 8 | VEIN-020 | Store roles and check permissions | AC-06 (→ Plan 3), AC-58 (→ 11) | 7 |
| 9 | VEIN-021 | Bootstrap an organisation from the command line | AC-06 (→ Plan 3), AC-09 (→ 14), AC-50 (→ Plan 9) | 3, 8 |
| 10 | VEIN-022 | Sign in over the JSON API | AC-09 (→ 14), AC-58 (→ 11) | 9 |
| 11 | VEIN-023 | Check roles on every endpoint | AC-06 (→ Plan 3), AC-50 (→ Plan 9), AC-58 finished | 10 |
| 12 | VEIN-024 | Link LINE with explicit consent | AC-09 (→ 14), AC-50 (→ Plan 9) | 11 |
| 13 | VEIN-025 | Serve the React app from vein-api | — | 2, 12 |
| 14 | VEIN-026 | Sign in in the browser | AC-09 finished | 13 |
| 15 | VEIN-027 | Write the READMEs and verify the plan | — | 14 |

Tickets run one at a time, in this order. Most depend on the one before:
migrations are numbered in sequence (0005 in Task 1, then 0006 to 0010 in
Tasks 4, 6, 7, 8 and 12), Task 10 uses Task 9's `baseDomain`, and Tasks 12
and 13 extend the files the task before them changed.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/internal/db/apppool.go` | `AppPool`, the pool type only `OpenApp` makes and `InOrg` takes | 1 |
| `src/server/internal/db/migrations/0005_harden_tenancy.sql` | Pinned `search_path` on trigger functions; one `name_has_visible_char` for every name check | 1 |
| `src/server/internal/db/migration_pins_test.go` | SHA-256 pin of every embedded migration | 1 |
| `AGENTS.md`, `.claude/skills/sql-standards/SKILL.md`, `.claude/skills/typescript-standards/SKILL.md`, `.claude/hooks/enforce_ai_skills.py` | Standards for `*.sql`, `*.ts` and `*.tsx`, and the hook that injects them | 2 |
| `src/server/cmd/vein-api/main.go` | Listener injected into `serve`; arguments shown only when plain; `create-org` (Task 9); the full server and its settings (Tasks 10, 12, 13) | 3, 9, 10, 12, 13 |
| `src/server/internal/db/migrations/0006_org_slugs.sql`, `src/server/internal/org/slug.go` | Organisation addresses and the reviewed `org_by_slug` | 4 |
| `src/server/internal/auth/hash.go`, `secrets.go` | argon2id hashing, password rules, one-time codes, session tokens | 5 |
| `src/server/internal/db/migrations/0007_auth.sql`, `src/server/internal/auth/store.go` | Credentials and sessions: invite, sign in with a code or a password, set a password, look up, sign out | 6 |
| `src/server/internal/db/migrations/0008_audit.sql`, `src/server/internal/audit/audit.go` | The append-only audit log and its writer | 7 |
| `src/server/internal/db/migrations/0009_rbac.sql`, `src/server/internal/rbac/rbac.go`, `store.go` | Permission catalogue, built-in and custom roles, assignments, grants | 8 |
| `src/server/cmd/vein-api/createorg.go` | `vein-api create-org`: an organisation, its first Org Admin and their code | 9 |
| `src/server/internal/httpapi/api.go`, `routes.go`, `errors.go`, `session.go`, `openapi.json` | The JSON API: organisation from the host, sessions, the route table, error codes, the contract | 10, 11 |
| `src/server/internal/db/migrations/0010_line.sql`, `src/server/internal/line/*.go`, `src/server/internal/httpapi/line.go` | LINE linking with consent | 12 |
| `src/server/internal/httpapi/web.go` | The app's static export: one page per route, else the file, else `404.html`; security headers and each page's hash-based Content-Security-Policy; the proxy to `next dev` in development | 13 |
| `src/web/**` | The Next.js app (static export): scaffold (Task 13), sign-in screens and the session gate (Task 14) | 13, 14 |
| `src/server/README.md`, `src/web/README.md` | Run instructions and the rules Plan 2 adds | 1, 4, 7, 15 |

Packages stay split by domain, as in Plan 1.

---

### Task 1: Harden the tenant guard (VEIN-013, AC-58)

The ticket already exists: `docs/ticket/VEIN-013-harden-the-tenant-guard.md`.
This task is its plan. It closes every way VEIN-005's QA and review found
that a future migration or pool could let one organisation read or change
another's rows without the tenant guard noticing.

**Files:**
- Create: `src/server/internal/db/apppool.go`
- Modify: `src/server/internal/db/db.go`, `src/server/internal/testdb/testdb.go`,
  `src/server/internal/org/store.go`, `src/server/internal/names/names.go`,
  `src/server/internal/people/people.go`, `src/server/README.md`
- Create: `src/server/internal/db/migrations/0005_harden_tenancy.sql`
- Test: `src/server/internal/db/openapp_hardening_test.go`,
  `inorg_cursor_test.go`, `migration_pins_test.go` (new);
  `db_test.go`, `tenant_guard_test.go`, `openapp_test.go`,
  `tenancy_round2_acceptance_test.go` (changed);
  `src/server/internal/names/visible_sweep_test.go`,
  `src/server/internal/testdb/describe_two_ids_test.go` (new);
  `src/server/internal/people/schema_test.go` (changed); and the helper
  signatures of every test file Step 1 lists.

- [ ] **Step 1: Make `InOrg` take only a pool `OpenApp` checked**

Create `src/server/internal/db/apppool.go`:

```go
package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppPool is a connection pool that OpenApp has checked: row-level security
// restricts every role its sessions can act as. InOrg takes only an AppPool,
// so a tenant transaction can never run on the schema owner's pool. Only
// OpenApp makes one; the zero AppPool has no pool and must not be used.
type AppPool struct {
	pool *pgxpool.Pool
}

// Begin starts a transaction that no organisation scopes; it sees no tenant
// row. Use InOrg for tenant work.
func (p *AppPool) Begin(ctx context.Context) (pgx.Tx, error) { return p.pool.Begin(ctx) }

// BeginTx is Begin with options.
func (p *AppPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return p.pool.BeginTx(ctx, opts)
}

// Exec runs sql outside any organisation's scope.
func (p *AppPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.pool.Exec(ctx, sql, args...)
}

// Query runs sql outside any organisation's scope.
func (p *AppPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.pool.Query(ctx, sql, args...)
}

// QueryRow runs sql outside any organisation's scope.
func (p *AppPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.pool.QueryRow(ctx, sql, args...)
}

// Acquire takes a connection from the pool; release it when done.
func (p *AppPool) Acquire(ctx context.Context) (*pgxpool.Conn, error) { return p.pool.Acquire(ctx) }

// Ping checks that the database answers.
func (p *AppPool) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// Config returns a copy of the pool's settings.
func (p *AppPool) Config() *pgxpool.Config { return p.pool.Config() }

// Close closes every connection, waiting for those in use to be released.
func (p *AppPool) Close() { p.pool.Close() }
```

Change `OpenApp` and `InOrg` in `src/server/internal/db/db.go` to the typed
pool, and add `OpenAppConfig` for tests that need a pool of one connection:

```diff
--- a/src/server/internal/db/db.go
+++ b/src/server/internal/db/db.go
@@ -72,16 +72,36 @@
 // both the session's login role and its current role, since RESET ROLE
 // returns to the login role; and every role either is a member of, with or
 // without inheritance, since the session can SET ROLE to any of them.
-func OpenApp(ctx context.Context, url string) (*pgxpool.Pool, error) {
+func OpenApp(ctx context.Context, url string) (*AppPool, error) {
 	pool, err := Open(ctx, url)
 	if err != nil {
 		return nil, err
 	}
+	return checked(ctx, pool)
+}
+
+// OpenAppConfig is OpenApp for a pool configuration, such as one parsed from
+// a URL and then given a smaller MaxConns. It makes the same checks.
+func OpenAppConfig(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
+	pool, err := pgxpool.NewWithConfig(ctx, cfg)
+	if err != nil {
+		return nil, fmt.Errorf("open database: %w", err)
+	}
+	if err := pool.Ping(ctx); err != nil {
+		pool.Close()
+		return nil, fmt.Errorf("ping database: %w", err)
+	}
+	return checked(ctx, pool)
+}
+
+// checked returns pool as an AppPool if checkAppRole accepts it, and
+// otherwise closes it and returns the refusal.
+func checked(ctx context.Context, pool *pgxpool.Pool) (*AppPool, error) {
 	if err := checkAppRole(ctx, pool); err != nil {
 		pool.Close()
 		return nil, fmt.Errorf("open app database: %w", err)
 	}
-	return pool, nil
+	return &AppPool{pool: pool}, nil
 }
 
 // checkAppRole returns an error wrapping ErrRoleBypassesRLS if pool's
@@ -165,7 +185,7 @@
 // transaction. If fn returns an error, the
 // transaction is rolled back and that error is returned unchanged; otherwise
 // it is committed.
-func InOrg(ctx context.Context, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
+func InOrg(ctx context.Context, pool *AppPool, orgID string, fn func(pgx.Tx) error) error {
 	// A missing or malformed ID would leave app.org_id empty or unparsable,
 	// so fn would run without an organisation instead of failing here. The
 	// error does not quote the ID, because it may be any caller's text.
```

Change `src/server/internal/testdb/testdb.go`: `New` returns the
`*db.AppPool`, and the helpers that only run one query take a `Querier`, so
they accept both pools:

```diff
--- a/src/server/internal/testdb/testdb.go
+++ b/src/server/internal/testdb/testdb.go
@@ -35,12 +35,22 @@
 // migrating it first. It fails the test if row-level security would not
 // restrict that role (see db.OpenApp). Override the URLs with
 // VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL.
-func New(t *testing.T) *pgxpool.Pool {
+func New(t *testing.T) *db.AppPool {
 	t.Helper()
 	// db.OpenApp refuses a database that has not been migrated, since only
 	// then can it check the role against the tenant tables' owners.
 	migrated(t)
-	return open(t, db.OpenApp, env("VEIN_TEST_APP_URL", defaultAppURL))
+	pool, err := db.OpenApp(context.Background(), env("VEIN_TEST_APP_URL", defaultAppURL))
+	if err != nil {
+		t.Fatalf("test database: %v", err)
+	}
+	t.Cleanup(pool.Close)
+	return pool
+}
+
+// Querier is a pool, connection or transaction that runs one query.
+type Querier interface {
+	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
 }
 
 // Admin returns a pool connected as the schema owner, for tests of migrations.
@@ -52,7 +62,7 @@
 }
 
 // InOrg runs fn with db.InOrg and fails the test if it returns an error.
-func InOrg(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) {
+func InOrg(t *testing.T, pool *db.AppPool, orgID string, fn func(pgx.Tx) error) {
 	t.Helper()
 	if err := db.InOrg(context.Background(), pool, orgID, fn); err != nil {
 		t.Fatal(err)
@@ -64,7 +74,7 @@
 // InOrgRolledBack runs fn through db.InOrg and then rolls the transaction
 // back, so the case leaves nothing behind. It returns fn's error, or nil when
 // fn succeeded.
-func InOrgRolledBack(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
+func InOrgRolledBack(t *testing.T, pool *db.AppPool, orgID string, fn func(pgx.Tx) error) error {
 	t.Helper()
 	err := db.InOrg(context.Background(), pool, orgID, func(tx pgx.Tx) error {
 		if err := fn(tx); err != nil {
@@ -87,7 +97,7 @@
 // Like db.InOrg, it refuses an orgID that cannot name an organisation, such
 // as "" or the nil UUID (see db.ValidOrgID): it fails the test before it
 // begins a transaction, which no organisation would scope.
-func BeginInOrg(t *testing.T, pool *pgxpool.Pool, orgID string, iso pgx.TxIsoLevel) pgx.Tx {
+func BeginInOrg(t *testing.T, pool *db.AppPool, orgID string, iso pgx.TxIsoLevel) pgx.Tx {
 	t.Helper()
 	if !db.ValidOrgID(orgID) {
 		t.Fatalf("BeginInOrg(%q): %v", orgID, db.ErrInvalidOrgID)
@@ -107,7 +117,7 @@
 }
 
 // NewID returns a fresh UUID that names nothing.
-func NewID(t *testing.T, pool *pgxpool.Pool) string {
+func NewID(t *testing.T, pool Querier) string {
 	t.Helper()
 	var id string
 	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
@@ -136,7 +146,7 @@
 //
 // Where the transaction that holds the lock is known, use WaitUntilBlockedBy,
 // which also proves pid waits for that transaction and not another.
-func WaitUntilBlocked(t *testing.T, pool *pgxpool.Pool, pid int32, done <-chan error) {
+func WaitUntilBlocked(t *testing.T, pool Querier, pid int32, done <-chan error) {
 	t.Helper()
 	waitUntil(t, pool, done, "a lock",
 		"SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1 AND wait_event_type = 'Lock')", pid)
@@ -146,7 +156,7 @@
 // holder holds, as pg_blocking_pids reports. It fails the test if done
 // delivers first, as the call it waits on then never waited for holder, or
 // if pid has not waited for holder within 30 seconds.
-func WaitUntilBlockedBy(t *testing.T, pool *pgxpool.Pool, pid, holder int32, done <-chan error) {
+func WaitUntilBlockedBy(t *testing.T, pool Querier, pid, holder int32, done <-chan error) {
 	t.Helper()
 	waitUntil(t, pool, done, fmt.Sprintf("a lock backend %d holds", holder),
 		"SELECT $2::int4 = ANY (pg_blocking_pids($1))", pid, holder)
@@ -156,7 +166,7 @@
 // pool until it reports true. It fails the test if done delivers first, or if
 // waitLimit passes; the limit bounds each poll too, so a pool with no free
 // connection fails the test instead of hanging it.
-func waitUntil(t *testing.T, pool *pgxpool.Pool, done <-chan error, what, query string, args ...any) {
+func waitUntil(t *testing.T, pool Querier, done <-chan error, what, query string, args ...any) {
 	t.Helper()
 	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
 	defer cancel()
@@ -222,7 +232,7 @@
 // or wraps end.Other, and if it passes a PostgreSQL error on, whose detail may
 // repeat a row's values. The caller checks the rest, such as that the error
 // reads as none of its package's refusals.
-func EndContextWhileBlocked(t *testing.T, pool *pgxpool.Pool, holder, tx pgx.Tx, end ContextEnd, call func(ctx context.Context) error) error {
+func EndContextWhileBlocked(t *testing.T, pool Querier, holder, tx pgx.Tx, end ContextEnd, call func(ctx context.Context) error) error {
 	t.Helper()
 	pid, holderPID := BackendPID(t, tx), BackendPID(t, holder)
 	ctx, cancel := context.WithCancel(context.Background())
```

Change `CreateOrg`'s pool to `*db.AppPool` in `src/server/internal/org/store.go`:

```diff
--- a/src/server/internal/org/store.go
+++ b/src/server/internal/org/store.go
@@ -6,7 +6,6 @@
 	"fmt"
 
 	"github.com/jackc/pgx/v5"
-	"github.com/jackc/pgx/v5/pgxpool"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
@@ -43,7 +42,7 @@
 // left, CreateOrg returns an error wrapping ErrEmptyName. A name with a NUL
 // byte, one that is not valid UTF-8, or one longer than MaxNameLength once
 // trimmed returns an error wrapping ErrInvalidName.
-func CreateOrg(ctx context.Context, pool *pgxpool.Pool, name string) (Org, error) {
+func CreateOrg(ctx context.Context, pool *db.AppPool, name string) (Org, error) {
 	name, err := names.Clean(name)
 	if err != nil {
 		return Org{}, fmt.Errorf("create organisation: %w", err)
```

Then change every test helper that takes the app pool. The edit is
mechanical: a parameter of type `*pgxpool.Pool` that receives
`testdb.New(t)` becomes `*db.AppPool`. It edits helper signatures in test
files, QA's among them, as VEIN-013's design notes require ("update `testdb`
and every caller"); it changes no assertion. Run from `src/server/`
(`perl -pi` behaves the same on macOS and Linux, unlike `sed -i`):

```bash
perl -pi -e 's/\*pgxpool\.Pool/*db.AppPool/g' \
  internal/db/tenancy_acceptance_test.go internal/eligibility/acceptance_test.go \
  internal/org/store_test.go internal/org/units_acceptance_test.go \
  internal/org/units_context_acceptance_test.go internal/org/units_round2_acceptance_test.go \
  internal/org/units_round3_acceptance_test.go internal/org/units_test.go \
  internal/people/isolation_test.go internal/people/people_test.go \
  internal/people/schema_acceptance_test.go internal/testdb/testdb_internal_test.go \
  internal/testdb/testdb_test.go internal/track/track_acceptance_test.go internal/track/track_test.go
go vet ./... 2>&1 | head -40
```

`go vet` then names each file whose imports need fixing: drop
`github.com/jackc/pgx/v5/pgxpool` where nothing uses it any more, and add
`github.com/ChanatpakornS/Vein/src/server/internal/db` where it is missing.
Two tests make a pool of one connection with `pgxpool.NewWithConfig`; they
call `db.OpenAppConfig` instead, which makes the same checks as `OpenApp`:

```go
// internal/db/inorg_test.go and internal/testdb/testdb_internal_test.go
single, err := db.OpenAppConfig(ctx, cfg) // was: pgxpool.NewWithConfig(ctx, cfg)
```

In `internal/db/tenancy_round2_acceptance_test.go`, the superuser case
reused the `*pgxpool.Pool` variable `pool` for `OpenApp`'s result; give the
result its own name (this diff also carries Step 3's `tenantLeaks`
signature):

```diff
--- a/src/server/internal/db/tenancy_round2_acceptance_test.go
+++ b/src/server/internal/db/tenancy_round2_acceptance_test.go
@@ -171,7 +171,7 @@ func TestAC58TenantGuardFlagsASecondPermissivePolicy(t *testing.T) {
 				if got := visible(); !slices.Equal(got, []string{orgA}) {
 					t.Fatalf("premise: with tenant_isolation alone organisation A sees %v, want only %s", got, orgA)
 				}
-				if leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations); len(leaks) != 0 {
+				if leaks, _ := tenantLeaks(t, tx, appRole, guardAllowlists); len(leaks) != 0 {
 					t.Fatalf("premise: the guard flags the schema before the second policy: %q", leaks)
 				}
 
@@ -180,7 +180,7 @@ func TestAC58TenantGuardFlagsASecondPermissivePolicy(t *testing.T) {
 				if !slices.Contains(got, orgB) {
 					t.Fatalf("premise: with the second policy organisation A sees %v; expected organisation B's row %s too", got, orgB)
 				}
-				leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations)
+				leaks, _ := tenantLeaks(t, tx, appRole, guardAllowlists)
 				if !slices.ContainsFunc(leaks, func(l string) bool { return strings.Contains(l, scratch) }) {
 					t.Errorf("guard passed table %s, whose policy %q shows organisation B's row to organisation A (A sees %v); leaks reported: %q",
 						scratch, expand(p.sql), got, leaks)
@@ -253,7 +253,9 @@ func TestAC58TenantGuardFlagsFurtherShapes(t *testing.T) {
 				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
 					t.Fatalf("setup: %v", err)
 				}
-				leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewed)
+				lists := guardAllowlists
+				lists.reviewed = reviewed
+				leaks, _ := tenantLeaks(t, tx, appRole, lists)
 				want := expand(tc.leakFrom)
 				if !slices.ContainsFunc(leaks, func(l string) bool { return strings.Contains(l, want) }) {
 					t.Errorf("guard found no leak naming %s; leaks reported: %q", want, leaks)
```

Leave the pools `testdb.Admin` returns, and the scratch-database helpers in
`internal/db`, as `*pgxpool.Pool`: they are the schema owner's, which
`InOrg` must not accept.

Run: `go vet ./... && go test ./...`
Expected: PASS; nothing but types changed.

- [ ] **Step 2: Refuse the owner of a forced table, detect migration by the policy, and refuse held cursors**

Create `src/server/internal/db/openapp_hardening_test.go`:

```go
package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): the owner of a table can turn its row-level security off,
// even when the table forces it, so OpenApp refuses a role that owns, or can
// SET ROLE to the owner of, any table with row-level security. And only a
// tenant_isolation policy, which migration 0001 creates, makes a database
// count as migrated.
func TestAC58OpenAppRefusesTheOwnerOfAForcedTable(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()
	adminURL := parseURL(t, admin.Config().ConnString())
	appURL := parseURL(t, app.Config().ConnString())

	t.Run("AC-58/refuses a role that owns a table that forces row-level security", func(t *testing.T) {
		owner := scratchRole(t, admin, "NOLOGIN")
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE tenant_scratch (org_id uuid NOT NULL);
			ALTER TABLE tenant_scratch ENABLE ROW LEVEL SECURITY;
			ALTER TABLE tenant_scratch FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON tenant_scratch USING (true);
			ALTER TABLE tenant_scratch OWNER TO `+owner); err != nil {
			t.Fatal(err)
		}
		_, roleURL := scratchLoginRole(t, admin, scratchURL, "NOINHERIT IN ROLE "+owner)
		expectRefused(t, roleURL, "which owns a table with row-level security")
	})

	t.Run("AC-58/treats a database with row-level security but no tenant_isolation policy as not migrated", func(t *testing.T) {
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE other_app (x int);
			ALTER TABLE other_app ENABLE ROW LEVEL SECURITY;`); err != nil {
			t.Fatal(err)
		}
		u := *appURL
		u.Path = scratchURL.Path
		pool, err := db.OpenApp(ctx, u.String())
		if err == nil {
			pool.Close()
			t.Fatal("OpenApp accepted a database without a tenant_isolation policy, want ErrNotMigrated")
		}
		if !errors.Is(err, db.ErrNotMigrated) {
			t.Errorf("error = %v, want ErrNotMigrated", err)
		}
	})
}
```

The existing table-owner case in `openapp_test.go` built its scratch
"migrated" database with row-level security but no policy; give it the
policy, since a policy is now what makes a database count as migrated:

```diff
--- a/src/server/internal/db/openapp_test.go
+++ b/src/server/internal/db/openapp_test.go
@@ -127,6 +127,7 @@ func TestAC58OpenAppRefusesARoleThatBypassesRowLevelSecurity(t *testing.T) {
 		if _, err := scratchAdmin.Exec(ctx, `
 			CREATE TABLE tenant_scratch (org_id uuid NOT NULL);
 			ALTER TABLE tenant_scratch ENABLE ROW LEVEL SECURITY;
+			CREATE POLICY tenant_isolation ON tenant_scratch USING (true);
 			ALTER TABLE tenant_scratch OWNER TO `+tableOwner); err != nil {
 			t.Fatal(err)
 		}
```

Create `src/server/internal/db/inorg_cursor_test.go`:

```go
package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): a cursor declared WITH HOLD in one organisation's
// transaction keeps that organisation's rows after the transaction ends. On a
// pool with one connection, the next InOrg would run on the same session, so
// InOrg refuses to start while such a cursor is open.
func TestAC58InOrgRefusesAConnectionHoldingACursor(t *testing.T) {
	ctx := context.Background()
	cfg := testdb.New(t).Config()
	cfg.MaxConns = 1
	single, err := db.OpenAppConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)

	orgA, orgB := testdb.NewID(t, single), testdb.NewID(t, single)
	testdb.InOrg(t, single, orgA, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgA); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id FROM orgs")
		return err
	})

	ran := false
	err = db.InOrg(ctx, single, orgB, func(pgx.Tx) error { ran = true; return nil })
	if !errors.Is(err, db.ErrOpenCursor) || ran {
		t.Fatalf("InOrg on a connection holding a cursor = %v (fn ran: %v), want ErrOpenCursor before fn", err, ran)
	}

	if _, err := single.Exec(ctx, "CLOSE leak"); err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, single, orgB, func(pgx.Tx) error { return nil })
}
```

Run: `go test ./internal/db/ -run 'TestAC58OpenApp|TestAC58InOrgRefusesAConnectionHoldingACursor' -v`
Expected: FAIL to compile (`undefined: db.ErrOpenCursor`). With that
sentinel stubbed in, FAIL: `OpenApp succeeded, want ErrRoleBypassesRLS` for
the forced table, `OpenApp accepted a database without a tenant_isolation
policy`, and `InOrg on a connection holding a cursor = <nil> (fn ran: true)`.

Now make `checkAppRole` refuse the owner of any table with row-level
security, forced or not, count a database as migrated only once a
`tenant_isolation` policy exists, and make `InOrg` refuse a connection that
holds a `WITH HOLD` cursor. The scoping statement counts holdable cursors in
the same round trip:

```diff
--- a/src/server/internal/db/db.go
+++ b/src/server/internal/db/db.go
@@ -20,6 +20,11 @@ import (
 // ErrNotFound reports a row that does not exist or belongs to another organisation.
 var ErrNotFound = errors.New("not found")
 
+// ErrOpenCursor reports a connection that still holds a cursor declared WITH
+// HOLD in an earlier transaction, whose rows may be another organisation's.
+// InOrg refuses to scope a transaction on it.
+var ErrOpenCursor = errors.New("the connection holds a cursor from an earlier transaction")
+
 // ErrInvalidOrgID reports an organisation ID that is not a UUID in its
 // canonical 36-character form, or is the nil UUID.
 var ErrInvalidOrgID = errors.New("invalid organisation ID")
@@ -55,9 +60,9 @@ func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
 // or the owner of a table with row-level security.
 var ErrRoleBypassesRLS = errors.New("database role bypasses row-level security")
 
-// ErrNotMigrated reports a database where no table has row-level security
-// yet, so OpenApp cannot check its role.
-var ErrNotMigrated = errors.New("no table has row-level security yet; run Migrate first")
+// ErrNotMigrated reports a database with no tenant_isolation policy yet, so
+// OpenApp cannot check its role against the tenant tables.
+var ErrNotMigrated = errors.New("no tenant_isolation policy exists yet; run Migrate first")
 
 // OpenApp connects like Open, for the application's tenant queries, and
 // refuses with ErrRoleBypassesRLS a connection that row-level security would
@@ -113,13 +118,14 @@ func checkAppRole(ctx context.Context, pool *pgxpool.Pool) error {
 	// A session can SET ROLE to every role its login role is a member of,
 	// and takes on that role's SUPERUSER and BYPASSRLS attributes, which are
 	// never inherited, and its ownership. The owner of a table skips its
-	// policies unless the table forces row-level security. pg_has_role with
+	// policies unless the table forces row-level security, and even then can
+	// turn it off, so owning any table with row-level security is refused,
+	// forced or not. pg_has_role with
 	// MEMBER counts every membership, including NOINHERIT ones and the role
 	// itself; a superuser is a member of every role.
 	rows, err := pool.Query(ctx, `
 		SELECT s.rolname, m.rolname, m.rolsuper, m.rolbypassrls,
-		       EXISTS (SELECT 1 FROM pg_class c
-		               WHERE c.relowner = m.oid AND c.relrowsecurity AND NOT c.relforcerowsecurity)
+		       EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = m.oid AND c.relrowsecurity)
 		FROM pg_roles s
 		JOIN pg_roles m ON pg_has_role(s.oid, m.oid, 'MEMBER')
 		WHERE s.rolname IN (current_user, session_user)
@@ -161,11 +167,14 @@ func checkAppRole(ctx context.Context, pool *pgxpool.Pool) error {
 		}
 	}
 
-	var anyRLSTable bool
-	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_class WHERE relrowsecurity)").Scan(&anyRLSTable); err != nil {
+	// Migration 0001 creates the first tenant_isolation policy; a table with
+	// row-level security alone, such as another application's, does not make
+	// the database Vein's.
+	var migrated bool
+	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_policy WHERE polname = 'tenant_isolation')").Scan(&migrated); err != nil {
 		return fmt.Errorf("check role: %w", err)
 	}
-	if !anyRLSTable {
+	if !migrated {
 		return fmt.Errorf("cannot check whether the role owns a tenant table: %w", ErrNotMigrated)
 	}
 	for _, r := range roles {
@@ -202,9 +211,19 @@ func InOrg(ctx context.Context, pool *AppPool, orgID string, fn func(pgx.Tx) err
 		// pgx closes the connection, which ends the transaction on the server.
 		_ = tx.Rollback(ctx)
 	}()
-	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
+	// A cursor declared WITH HOLD outlives the transaction that read its rows,
+	// so on a pooled connection it could hand one organisation's rows to the
+	// next. Only such a cursor is holdable, so the scoping statement counts
+	// them in the same round trip and refuses to go on if one is open.
+	var holdable int
+	if err := tx.QueryRow(ctx,
+		"SELECT (SELECT count(*) FROM pg_cursors WHERE is_holdable)::int FROM set_config('app.org_id', $1, true)", orgID,
+	).Scan(&holdable); err != nil {
 		return fmt.Errorf("organisation transaction: set organisation: %w", err)
 	}
+	if holdable > 0 {
+		return fmt.Errorf("organisation transaction: %w", ErrOpenCursor)
+	}
 	if err := fn(tx); err != nil {
 		return err
 	}
```

Run the same command. Expected: PASS, and every other `TestAC58OpenApp…`
case still passes.

- [ ] **Step 3: Teach the guard the remaining leaks**

Add the cases to `TestAC58TenantGuardFindsEachLeak` in
`src/server/internal/db/tenant_guard_test.go`:

```diff
--- a/src/server/internal/db/tenant_guard_test.go
+++ b/src/server/internal/db/tenant_guard_test.go
@@ -28,11 +28,12 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 	const isolatedTable = tenantTable + `
 		CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`
 	tests := []struct {
-		name      string
-		setup     string
-		nonTenant map[string]bool
-		reviewed  map[string]bool
-		leakFrom  string // the object every leak must name, or "" for none
+		name         string
+		setup        string
+		nonTenant    map[string]bool
+		reviewed     map[string]bool
+		reviewedKeys map[string]bool
+		leakFrom     string // the object every leak must name, or "" for none
 	}{
 		{name: "AC-58/flags a view over orgs",
 			setup:    "CREATE VIEW {s} AS SELECT * FROM orgs",
@@ -182,6 +183,69 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 			reviewed: map[string]bool{"public.{s}": true},
 			leakFrom: "{s}"},
 
+		// VEIN-013: privileges through any role the app role can become.
+		{name: "AC-58/flags TRUNCATE granted to a role the app role can SET ROLE to without inheriting it",
+			setup: isolatedTable + `CREATE ROLE {s}_role NOLOGIN;
+				GRANT TRUNCATE ON {s} TO {s}_role;
+				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
+			leakFrom: "{s}"},
+		{name: "AC-58/flags SELECT on schema_migrations granted to a role the app role can SET ROLE to",
+			setup: `CREATE ROLE {s}_role NOLOGIN;
+				GRANT SELECT ON schema_migrations TO {s}_role;
+				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
+			leakFrom: "schema_migrations"},
+
+		// VEIN-013: rewrite rules run as the table's owner.
+		{name: "AC-58/flags a rewrite rule on a tenant table",
+			setup: isolatedTable + `CREATE TABLE {s}_copy (org_id uuid);
+				ALTER TABLE {s}_copy ENABLE ROW LEVEL SECURITY;
+				CREATE POLICY tenant_isolation ON {s}_copy USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());
+				CREATE RULE {s}_rule AS ON INSERT TO {s} DO ALSO INSERT INTO {s}_copy SELECT org_id FROM {s};`,
+			leakFrom: "{s} rule {s}_rule"},
+
+		// VEIN-013: current_org_id() is pinned to migration 0001's definition.
+		{name: "AC-58/flags a current_org_id() redefined as IMMUTABLE",
+			setup:    "CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$",
+			leakFrom: "current_org_id()"},
+		{name: "AC-58/flags a current_org_id() with another body",
+			setup:    "CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql STABLE AS $$ SELECT NULL::uuid $$",
+			leakFrom: "current_org_id()"},
+		{name: "AC-58/flags a current_org_id() owned by another role",
+			setup:    "CREATE ROLE {s}_owner NOLOGIN; ALTER FUNCTION current_org_id() OWNER TO {s}_owner;",
+			leakFrom: "current_org_id()"},
+
+		// VEIN-013: keys lead with, or carry, the tenant column.
+		{name: "AC-58/flags a unique constraint on a tenant table without org_id",
+			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
+			leakFrom: "{s}_code_unique"},
+		{name: "AC-58/flags a unique index on a tenant table that does not lead with org_id",
+			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN code text; CREATE UNIQUE INDEX {s}_code_org ON {s} (code, org_id);",
+			leakFrom: "{s}_code_org"},
+		{name: "AC-58/flags a primary key on a tenant table on id alone",
+			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN id uuid PRIMARY KEY;",
+			leakFrom: "{s}_pkey"},
+		{name: "AC-58/flags a foreign key between tenant tables without org_id",
+			setup: isolatedTable + `ALTER TABLE {s} ADD COLUMN unit_id uuid;
+				CREATE UNIQUE INDEX {s}_units_id ON units (id);
+				ALTER TABLE {s} ADD CONSTRAINT {s}_unit_fk FOREIGN KEY (unit_id) REFERENCES units (id);`,
+			leakFrom: "{s}"},
+		{name: "AC-58/passes a reviewed unique constraint without org_id",
+			setup:        isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
+			reviewedKeys: map[string]bool{"public.{s}.{s}_code_unique": true}},
+		{name: "AC-58/flags a reviewed key that does not exist",
+			setup:        "SELECT 1",
+			reviewedKeys: map[string]bool{"public.{s}.{s}_code_unique": true},
+			leakFrom:     "{s}_code_unique"},
+
+		// VEIN-013: trigger functions pin search_path.
+		{name: "AC-58/flags a trigger function that does not pin search_path",
+			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
+				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`,
+			leakFrom: "{s}_fn()"},
+		{name: "AC-58/passes a trigger function that pins search_path",
+			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$ BEGIN RETURN NEW; END $$;
+				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`},
+
 		{name: "AC-58/passes a tenant table with row-level security and tenant_isolation for all commands with USING and WITH CHECK",
 			setup: isolatedTable},
 		{name: "AC-58/passes a correct tenant_isolation with a restrictive policy beside it",
@@ -205,19 +269,22 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 		t.Run(tc.name, func(t *testing.T) {
 			scratch := "guard_scratch_" + randomSuffix(t)
 			expand := strings.NewReplacer("{s}", scratch, "{app}", pgx.Identifier{appRole}.Sanitize()).Replace
-			nonTenant, reviewed := nonTenantTables, reviewedRelations
+			lists := guardAllowlists
 			if tc.nonTenant != nil {
-				nonTenant = expandKeys(tc.nonTenant, expand)
+				lists.nonTenant = expandKeys(tc.nonTenant, expand)
 			}
 			if tc.reviewed != nil {
-				reviewed = expandKeys(tc.reviewed, expand)
+				lists.reviewed = expandKeys(tc.reviewed, expand)
+			}
+			if tc.reviewedKeys != nil {
+				lists.reviewedKeys = expandKeys(tc.reviewedKeys, expand)
 			}
 
 			err := rolledBack(t, admin, func(tx pgx.Tx) error {
 				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
 					return fmt.Errorf("setup: %w", err)
 				}
-				leaks, _ := tenantLeaks(t, tx, appRole, nonTenant, reviewed)
+				leaks, _ := tenantLeaks(t, tx, appRole, lists)
 				if tc.leakFrom == "" {
 					for _, leak := range leaks {
 						t.Errorf("guard flagged a safe schema: %s", leak)
```

Run: `go test ./internal/db/ -run TestAC58TenantGuardFindsEachLeak`
Expected: FAIL to compile (`unknown field reviewedKeys`, `undefined:
guardAllowlists`).

Then change the guard in `src/server/internal/db/db_test.go`. It now runs
in one rolled-back transaction, so every catalog query sees one
`search_path` and one snapshot; it checks privileges through every role the
app role is a member of; it pins `current_org_id()` to 0001's definition;
it checks keys, rewrite rules and trigger functions' `search_path`; and its
allowlists travel together in `allowlists`:

```diff
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -101,19 +101,43 @@ var nonTenantTables = map[string]bool{"public.schema_migrations": true}
 // whom row-level security does not restrict. Empty: there are none yet.
 var reviewedRelations = map[string]bool{}
 
+// reviewedKeys are the unique indexes, primary keys and foreign keys on
+// tenant tables that a review has found safe although they do not lead with
+// the tenant column, keyed schema.table.name. A unique key without org_id
+// tells one organisation, through a duplicate-key error, what another holds,
+// and a foreign key without it can point into another organisation. Empty:
+// there are none yet.
+var reviewedKeys = map[string]bool{}
+
+// allowlists are the reviewed exceptions tenantLeaks accepts.
+type allowlists struct {
+	nonTenant, reviewed, reviewedKeys map[string]bool
+}
+
+// guardAllowlists are the allowlists above, which the real guard uses.
+var guardAllowlists = allowlists{nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys}
+
 // AC-58: a table without row-level security would show every organisation's
 // rows, so every table the migrations create must carry the tenant policy.
-// A view, materialized view, foreign table or SECURITY DEFINER function can
-// also bypass it, so none may exist without review.
+// A view, materialized view, foreign table, rewrite rule or SECURITY DEFINER
+// function can also bypass it, so none may exist without review. The guard
+// runs in one transaction, so every catalog query sees one search_path and
+// one snapshot.
 func TestAC58EveryTableHasTheTenantPolicy(t *testing.T) {
 	admin := testdb.Admin(t)
 	appRole := currentUser(t, testdb.New(t))
-	leaks, tenantTables := tenantLeaks(t, admin, appRole, nonTenantTables, reviewedRelations)
-	for _, leak := range leaks {
-		t.Error(leak)
-	}
-	if tenantTables == 0 {
-		t.Error("no tenant tables found; did the migrations run?")
+	err := rolledBack(t, admin, func(tx pgx.Tx) error {
+		leaks, tenantTables := tenantLeaks(t, tx, appRole, guardAllowlists)
+		for _, leak := range leaks {
+			t.Error(leak)
+		}
+		if tenantTables == 0 {
+			t.Error("no tenant tables found; did the migrations run?")
+		}
+		return nil
+	})
+	if err != nil {
+		t.Fatal(err)
 	}
 }
 
@@ -128,56 +152,103 @@ type catalog interface {
 // pg_toast and each session's pg_temp_N.
 const ownSchemas = `n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname !~ '^pg_'`
 
+// appRoles selects, as m, every role the app role ($1) can act as: itself,
+// every role it is a member of, with or without inheritance, since it can SET
+// ROLE to each, and PUBLIC's grants, which has_table_privilege counts for
+// every role.
+const appRoles = `SELECT m.oid FROM pg_roles m WHERE pg_has_role($1::name, m.oid, 'MEMBER')`
+
+// pinnedSearchPath is the search_path every trigger function sets: the
+// system catalog first and the session's temporary schema last, so no
+// temporary object stands in for one the function names.
+const pinnedSearchPath = "search_path=pg_catalog, pg_temp"
+
+// currentOrgIDSource is the body migration 0001 gives public.current_org_id().
+const currentOrgIDSource = " SELECT NULLIF(current_setting('app.org_id', true), '')::uuid "
+
 // policyCommands names the commands pg_policy.polcmd stands for.
 var policyCommands = map[string]string{"*": "ALL", "r": "SELECT", "a": "INSERT", "w": "UPDATE", "d": "DELETE"}
 
 // tenantLeaks returns each way the objects in the database's own schemas (see
 // ownSchemas) could show one organisation's rows to another, and the number
 // of tenant tables it checked. appRole is the role the server connects as;
-// nonTenant and reviewed are the allowlists above.
+// lists holds the reviewed exceptions.
 //
 // A tenant table needs row-level security on and a permissive
 // tenant_isolation policy for all commands whose USING and WITH CHECK both
 // compare the tenant column (org_id; for orgs, id) with current_org_id().
 // Any other permissive policy is ORed with it, so none may exist; restrictive
-// ones are ANDed with it and may. The app role must not hold TRUNCATE,
-// REFERENCES or TRIGGER on a tenant table, because row-level security
-// restricts none of them. A view, materialized view or foreign table is a
-// leak unless reviewed, and a reviewed view needs security_invoker. A
-// SECURITY DEFINER function runs as its owner, whom row-level security does
-// not restrict, so none may exist.
-func tenantLeaks(t *testing.T, q catalog, appRole string, nonTenant, reviewed map[string]bool) (leaks []string, tenantTables int) {
+// ones are ANDed with it and may. No role the app role can act as may hold
+// TRUNCATE, REFERENCES or TRIGGER on a tenant table, because row-level
+// security restricts none of them. Every unique index and primary key of a
+// tenant table leads with the tenant column, and every foreign key carries
+// it to the tenant column of the table it references, unless reviewed. No
+// table has a rewrite rule, whose actions run as the table's owner. A view,
+// materialized view or foreign table is a leak unless reviewed, and a
+// reviewed view needs security_invoker. public.current_org_id() must be the
+// function migration 0001 made. A SECURITY DEFINER function runs as its
+// owner, whom row-level security does not restrict, so none may exist, and
+// every trigger function pins its search_path.
+func tenantLeaks(t *testing.T, q catalog, appRole string, lists allowlists) (leaks []string, tenantTables int) {
 	t.Helper()
 	ctx := context.Background()
+	collect := func(sql string, args ...any) []string {
+		t.Helper()
+		rows, err := q.Query(ctx, sql, args...)
+		if err != nil {
+			t.Fatal(err)
+		}
+		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
+		if err != nil {
+			t.Fatal(err)
+		}
+		return found
+	}
 
 	// pg_get_expr writes current_org_id() without its schema only while
 	// search_path finds that very function, and the regprocedure output
 	// follows the same rule, so in one session the two agree exactly when a
 	// policy calls public.current_org_id().
-	rows, err := q.Query(ctx, "SELECT coalesce(to_regprocedure('public.current_org_id()')::text, '')")
-	if err != nil {
-		t.Fatal(err)
-	}
-	currentOrgID, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[string])
-	if err != nil {
-		t.Fatal(err)
-	}
+	currentOrgID := collect("SELECT coalesce(to_regprocedure('public.current_org_id()')::text, '')")[0]
 	if currentOrgID == "" {
 		leaks = append(leaks, "function public.current_org_id() does not exist, so no tenant policy can be correct")
 	}
 
-	rows, err = q.Query(ctx, `
+	// current_org_id() is what every policy compares with, so it must be the
+	// function 0001 made: the same body, STABLE (an IMMUTABLE one may be
+	// folded into a cached plan and answer for another organisation), SQL,
+	// SECURITY INVOKER, with no settings, owned by the owner of orgs.
+	leaks = append(leaks, collect(`
+		SELECT format('function public.current_org_id() differs from migration 0001: %s', d)
+		FROM pg_proc p
+		JOIN pg_language l ON l.oid = p.prolang
+		CROSS JOIN LATERAL unnest(ARRAY[
+		    CASE WHEN p.prosrc <> $1 THEN format('body %L', p.prosrc) END,
+		    CASE WHEN p.provolatile <> 's' THEN format('volatility %L, want STABLE', p.provolatile) END,
+		    CASE WHEN p.prosecdef THEN 'SECURITY DEFINER' END,
+		    CASE WHEN l.lanname <> 'sql' THEN format('language %s', l.lanname) END,
+		    CASE WHEN p.prorettype <> 'uuid'::regtype THEN format('returns %s', p.prorettype::regtype) END,
+		    CASE WHEN p.proconfig IS NOT NULL THEN format('settings %s', p.proconfig) END,
+		    CASE WHEN p.proowner IS DISTINCT FROM (SELECT relowner FROM pg_class WHERE oid = to_regclass('public.orgs'))
+		         THEN format('owner %s, want the owner of orgs', pg_get_userbyid(p.proowner)) END
+		]) AS d
+		WHERE p.oid = to_regprocedure('public.current_org_id()') AND d IS NOT NULL
+		ORDER BY 1`, currentOrgIDSource)...)
+
+	rows, err := q.Query(ctx, `
 		SELECT n.nspname || '.' || c.relname, c.relkind::text, c.relrowsecurity,
 		       p.oid IS NOT NULL, coalesce(p.polcmd::text, ''), coalesce(p.polpermissive, false),
 		       coalesce(pg_get_expr(p.polqual, p.polrelid), ''), coalesce(pg_get_expr(p.polwithcheck, p.polrelid), ''),
 		       ARRAY(SELECT o.polname::text FROM pg_policy o
 		             WHERE o.polrelid = c.oid AND o.polpermissive AND o.polname <> 'tenant_isolation'
 		             ORDER BY 1),
-		       has_table_privilege($1::name, c.oid, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
-		         OR has_any_column_privilege($1::name, c.oid, 'SELECT, INSERT, UPDATE, REFERENCES'),
+		       EXISTS (SELECT 1 FROM (`+appRoles+`) m
+		               WHERE has_table_privilege(m.oid, c.oid, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
+		                  OR has_any_column_privilege(m.oid, c.oid, 'SELECT, INSERT, UPDATE, REFERENCES')),
 		       ARRAY(SELECT priv FROM unnest(ARRAY['TRUNCATE', 'REFERENCES', 'TRIGGER']) AS priv
-		             WHERE CASE priv WHEN 'REFERENCES' THEN has_any_column_privilege($1::name, c.oid, priv)
-		                             ELSE has_table_privilege($1::name, c.oid, priv) END),
+		             WHERE EXISTS (SELECT 1 FROM (`+appRoles+`) m
+		                           WHERE CASE priv WHEN 'REFERENCES' THEN has_any_column_privilege(m.oid, c.oid, priv)
+		                                           ELSE has_table_privilege(m.oid, c.oid, priv) END)),
 		       coalesce((SELECT o.option_value::boolean FROM pg_options_to_table(c.reloptions) o
 		                 WHERE o.option_name = 'security_invoker'), false)
 		FROM pg_class c
@@ -216,16 +287,16 @@ func tenantLeaks(t *testing.T, q catalog, appRole string, nonTenant, reviewed ma
 		switch {
 		case kinds[r.kind] != "":
 			switch {
-			case !reviewed[r.name]:
+			case !lists.reviewed[r.name]:
 				leaks = append(leaks, fmt.Sprintf("%s %s is not in reviewedRelations; it may show every organisation's rows",
 					kinds[r.kind], r.name))
 			case r.kind == "v" && !r.securityInvoker:
 				leaks = append(leaks, fmt.Sprintf("view %s lacks security_invoker, so it reads tables as its owner, bypassing row-level security",
 					r.name))
 			}
-		case nonTenant[r.name]:
+		case lists.nonTenant[r.name]:
 			if r.appHasAccess {
-				leaks = append(leaks, fmt.Sprintf("non-tenant table %s: role %s holds a privilege on it; want none", r.name, appRole))
+				leaks = append(leaks, fmt.Sprintf("non-tenant table %s: role %s, or a role it can become, holds a privilege on it; want none", r.name, appRole))
 			}
 		default:
 			tenantTables++
@@ -254,38 +325,94 @@ func tenantLeaks(t *testing.T, q catalog, appRole string, nonTenant, reviewed ma
 					"other organisations' rows; drop it or make it AS RESTRICTIVE", r.name, policy))
 			}
 			if len(r.unrestrictedPrivileges) > 0 {
-				leaks = append(leaks, fmt.Sprintf("table %s: role %s holds %s, which row-level security does not restrict; want none",
+				leaks = append(leaks, fmt.Sprintf("table %s: role %s, or a role it can become, holds %s, which row-level security does not restrict; want none",
 					r.name, appRole, strings.Join(r.unrestrictedPrivileges, ", ")))
 			}
 		}
 	}
+
+	// tenantTable is true for a regular or partitioned table in an own schema
+	// that is not on the non-tenant allowlist; tenantColumn is its tenant
+	// column's name.
+	nonTenant := make([]string, 0, len(lists.nonTenant))
+	for name := range lists.nonTenant {
+		nonTenant = append(nonTenant, name)
+	}
+	const tenantColumn = `CASE WHEN c.oid = to_regclass('public.orgs') THEN 'id' ELSE 'org_id' END`
+	const tenantTable = `c.relkind IN ('r', 'p') AND ` + ownSchemas + ` AND NOT (n.nspname || '.' || c.relname = ANY ($1))`
+
+	// Keys: a unique index (primary keys and unique constraints have one)
+	// leads with the tenant column, and a foreign key pairs the tenant column
+	// with the referenced table's tenant column.
+	for _, key := range collect(`
+		SELECT n.nspname || '.' || c.relname || '.' || i.relname
+		FROM pg_index x
+		JOIN pg_class i ON i.oid = x.indexrelid
+		JOIN pg_class c ON c.oid = x.indrelid
+		JOIN pg_namespace n ON n.oid = c.relnamespace
+		WHERE `+tenantTable+` AND x.indisunique
+		  AND (x.indkey[0] = 0 OR (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attnum = x.indkey[0]) <> `+tenantColumn+`)
+		UNION ALL
+		SELECT n.nspname || '.' || c.relname || '.' || con.conname
+		FROM pg_constraint con
+		JOIN pg_class c ON c.oid = con.conrelid
+		JOIN pg_namespace n ON n.oid = c.relnamespace
+		WHERE `+tenantTable+` AND con.contype = 'f'
+		  AND NOT EXISTS (
+		      SELECT 1 FROM unnest(con.conkey, con.confkey) AS k(col, ref)
+		      WHERE (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = con.conrelid AND a.attnum = k.col) = `+tenantColumn+`
+		        AND (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = con.confrelid AND a.attnum = k.ref)
+		            = CASE WHEN con.confrelid = to_regclass('public.orgs') THEN 'id' ELSE 'org_id' END)
+		ORDER BY 1`, nonTenant) {
+		seen[key] = true
+		if !lists.reviewedKeys[key] {
+			leaks = append(leaks, fmt.Sprintf("key %s does not lead with, or carry, the tenant column, so it may reach or reveal "+
+				"another organisation's rows; add org_id or list it in reviewedKeys", key))
+		}
+	}
+
+	for _, rule := range collect(`
+		SELECT n.nspname || '.' || c.relname || ' rule ' || r.rulename
+		FROM pg_rewrite r
+		JOIN pg_class c ON c.oid = r.ev_class
+		JOIN pg_namespace n ON n.oid = c.relnamespace
+		WHERE ` + ownSchemas + ` AND c.relkind IN ('r', 'p')
+		ORDER BY 1`) {
+		leaks = append(leaks, fmt.Sprintf("table %s: a rewrite rule's actions run as the table's owner, bypassing row-level security", rule))
+	}
+
 	for _, allowlist := range []struct {
 		name  string
 		names map[string]bool
-	}{{"nonTenantTables", nonTenant}, {"reviewedRelations", reviewed}} {
+	}{{"nonTenantTables", lists.nonTenant}, {"reviewedRelations", lists.reviewed}, {"reviewedKeys", lists.reviewedKeys}} {
 		for name := range allowlist.names {
 			if !seen[name] {
-				leaks = append(leaks, fmt.Sprintf("%s lists %s, which does not exist (keys are schema.name); remove it",
+				leaks = append(leaks, fmt.Sprintf("%s lists %s, which does not exist or needs no review; remove it",
 					allowlist.name, name))
 			}
 		}
 	}
 
-	rows, err = q.Query(ctx, `
+	for _, fn := range collect(`
 		SELECT p.oid::regprocedure::text
 		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
-		WHERE `+ownSchemas+` AND p.prosecdef
-		ORDER BY 1`)
-	if err != nil {
-		t.Fatal(err)
-	}
-	definers, err := pgx.CollectRows(rows, pgx.RowTo[string])
-	if err != nil {
-		t.Fatal(err)
-	}
-	for _, fn := range definers {
+		WHERE ` + ownSchemas + ` AND p.prosecdef
+		ORDER BY 1`) {
 		leaks = append(leaks, fmt.Sprintf("function %s is SECURITY DEFINER, so it runs as its owner, bypassing row-level security", fn))
 	}
+
+	for _, fn := range collect(`
+		SELECT DISTINCT p.oid::regprocedure::text
+		FROM pg_trigger tg
+		JOIN pg_class c ON c.oid = tg.tgrelid
+		JOIN pg_namespace n ON n.oid = c.relnamespace
+		JOIN pg_proc p ON p.oid = tg.tgfoid
+		WHERE `+ownSchemas+` AND NOT tg.tgisinternal
+		  AND (p.proconfig IS NULL OR NOT ($1 = ANY (p.proconfig)))
+		ORDER BY 1`, pinnedSearchPath) {
+		leaks = append(leaks, fmt.Sprintf("trigger function %s does not set %s, so a session's temporary objects may stand in for those it names",
+			fn, pinnedSearchPath))
+	}
 	return leaks, tenantTables
 }
 
```

Run: `go test ./internal/db/ -run 'TestAC58TenantGuard|TestAC58EveryTable' -v`
Expected: every new "flags" case PASSes; `TestAC58EveryTableHasTheTenantPolicy`
FAILs with `trigger function public.units_keep_root() does not set
search_path=pg_catalog, pg_temp` and the same for the other five trigger
functions, until Step 4's migration pins them.

- [ ] **Step 4: Pin trigger functions' `search_path` and refuse the remaining invisible names**

Create `src/server/internal/names/visible_sweep_test.go`:

```go
package names_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The names Clean accepts must be names the database stores, and over the
// General Punctuation block, where most invisible characters live, the two
// must agree exactly: a name of one character from U+2000 to U+206F is
// refused by names.Clean exactly when name_has_visible_char refuses it.
func TestCleanAndTheDatabaseAgreeOnVisibleCharacters(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	for r := rune(0x2000); r <= 0x206F; r++ {
		name := string(r)
		_, err := names.Clean(name)
		goRefuses := errors.Is(err, names.ErrEmpty)
		var dbAccepts bool
		if err := app.QueryRow(ctx, "SELECT public.name_has_visible_char($1)", name).Scan(&dbAccepts); err != nil {
			t.Fatal(err)
		}
		if goRefuses == dbAccepts {
			t.Errorf("U+%04X: names.Clean refuses = %v, name_has_visible_char accepts = %v; want them to agree", r, goRefuses, dbAccepts)
		}
	}
	// Outside the block, the characters VEIN-013 adds.
	for _, r := range []rune{0x00AD, 0x034F, 0x115F, 0x1160, 0x2800, 0x3164, 0xFFA0} {
		t.Run(fmt.Sprintf("U+%04X", r), func(t *testing.T) {
			if _, err := names.Clean(string(r) + string(r)); !errors.Is(err, names.ErrEmpty) {
				t.Errorf("names.Clean = %v, want ErrEmpty", err)
			}
			var dbAccepts bool
			if err := app.QueryRow(ctx, "SELECT public.name_has_visible_char($1)", string(r)+string(r)).Scan(&dbAccepts); err != nil {
				t.Fatal(err)
			}
			if dbAccepts {
				t.Error("name_has_visible_char accepts it, want it refused")
			}
		})
	}
}
```

The staff-ID check now calls the same function as the name check; update
the comparison in `src/server/internal/people/schema_test.go`:

```diff
--- a/src/server/internal/people/schema_test.go
+++ b/src/server/internal/people/schema_test.go
@@ -34,7 +34,7 @@ func TestPersonNameAndStaffIDChecksAreTheOrgNameCheck(t *testing.T) {
 	if nameCheck != orgCheck {
 		t.Errorf("persons_name_check = %s\nwant orgs_name_check = %s", nameCheck, orgCheck)
 	}
-	if want := strings.ReplaceAll(orgCheck, "(name,", "(staff_id,"); staffIDCheck != want || want == orgCheck {
+	if want := strings.NewReplacer("(name,", "(staff_id,", "(name)", "(staff_id)").Replace(orgCheck); staffIDCheck != want || want == orgCheck {
 		t.Errorf("persons_staff_id_check = %s\nwant orgs_name_check on staff_id = %s", staffIDCheck, want)
 	}
 }
```

Run: `go test ./internal/names/ ./internal/people/ -run 'TestCleanAndTheDatabase|TestPersonNameAndStaffID'`
Expected: FAIL: PostgreSQL reports that `public.name_has_visible_char` does
not exist, and the check comparison differs.

Create `src/server/internal/db/migrations/0005_harden_tenancy.sql`. It is a
new file because 0001 to 0004 may already be applied:

```sql
-- VEIN-013: tighten the rules the earlier migrations follow by convention.
--
-- 1. Every trigger function runs with search_path pinned to pg_catalog and
--    then pg_temp, so no object a session puts earlier on its search_path,
--    such as a temporary table or function, stands in for one the function
--    names. The functions already name public objects with their schema.
--    TestAC58EveryTableHasTheTenantPolicy fails on a trigger function
--    without this setting.
ALTER FUNCTION units_keep_root() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION tracks_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION ranks_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION ranks_track_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION persons_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION persons_home_required() SET search_path = pg_catalog, pg_temp;

-- 2. units_id_immutable compares with IS DISTINCT FROM, so the check does not
--    rest on id being NOT NULL.
CREATE OR REPLACE FUNCTION units_id_immutable() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id THEN
        RAISE EXCEPTION 'the ID of a unit cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'units_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

-- 3. A name needs a visible character. name_has_visible_char is the one
--    definition every name check now uses, in place of the expression
--    0001 to 0004 each repeated. Besides what those checks set aside (ASCII
--    whitespace, the other Unicode spaces and U+200B, U+2060 and U+FEFF), it
--    sets aside the characters that show nothing on their own: the soft
--    hyphen U+00AD, the combining grapheme joiner U+034F, the Hangul fillers
--    U+115F, U+1160, U+3164 and U+FFA0, the joiners and direction marks
--    U+200C to U+200F, the direction embeddings and overrides U+202A to
--    U+202E, U+2061 to U+206F (the invisible operators, the unassigned
--    U+2065, the direction isolates and the deprecated format characters),
--    and the blank braille pattern U+2800. names.Clean refuses every name
--    this refuses, and the sweep test in internal/names checks the two agree
--    over U+2000 to U+206F.
--
--    Never replace this function: a CHECK constraint is not re-validated
--    when a function it calls changes. A stricter rule is a new function and
--    new checks, in a new migration.
--
--    Nothing here has a backslash, so the function means the same whatever
--    standard_conforming_strings is. chr takes a code point in a UTF8
--    database.
CREATE FUNCTION name_has_visible_char(name text) RETURNS boolean
    LANGUAGE sql IMMUTABLE STRICT
    SET search_path = pg_catalog, pg_temp
    AS $$
SELECT translate(name,
           chr(133) || chr(160) || chr(173) || chr(847) || chr(4447) || chr(4448)
           || chr(5760) || chr(6158)
           || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
           || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
           || chr(8204) || chr(8205) || chr(8206) || chr(8207)
           || chr(8232) || chr(8233) || chr(8234) || chr(8235) || chr(8236) || chr(8237)
           || chr(8238) || chr(8239) || chr(8287) || chr(8288)
           || chr(8289) || chr(8290) || chr(8291) || chr(8292) || chr(8293) || chr(8294)
           || chr(8295) || chr(8296) || chr(8297) || chr(8298) || chr(8299) || chr(8300)
           || chr(8301) || chr(8302) || chr(8303)
           || chr(10240) || chr(12288) || chr(12644) || chr(65279) || chr(65440), '') ~ '[^[:space:]]'
$$;

-- The checks keep their names, which the stores map to their errors.
ALTER TABLE orgs DROP CONSTRAINT orgs_name_check,
    ADD CONSTRAINT orgs_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE units DROP CONSTRAINT units_name_check,
    ADD CONSTRAINT units_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE tracks DROP CONSTRAINT tracks_name_check,
    ADD CONSTRAINT tracks_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE ranks DROP CONSTRAINT ranks_name_check,
    ADD CONSTRAINT ranks_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE persons DROP CONSTRAINT persons_name_check,
    ADD CONSTRAINT persons_name_check CHECK (public.name_has_visible_char(name));
-- A staff ID needs a visible character by the same rule. people.CleanStaffID
-- refuses more: every character of a staff ID must be visible.
ALTER TABLE persons DROP CONSTRAINT persons_staff_id_check,
    ADD CONSTRAINT persons_staff_id_check CHECK (public.name_has_visible_char(staff_id));
```

Make `names.Clean` refuse the same characters, and give `people` the shared
test:

```diff
--- a/src/server/internal/names/names.go
+++ b/src/server/internal/names/names.go
@@ -25,8 +25,8 @@ var ErrInvalid = errors.New("invalid name")
 // ranks from 0003, persons from 0004.
 const MaxLength = 200
 
-// Clean returns name trimmed (see Trim), or an error: ErrEmpty if nothing is
-// left, and one wrapping ErrInvalid if PostgreSQL cannot store name as text,
+// Clean returns name trimmed (see Trim), or an error: ErrEmpty if no visible
+// character is left (see Visible), and one wrapping ErrInvalid if PostgreSQL cannot store name as text,
 // which holds no NUL byte and only valid UTF-8, or if it is longer than
 // MaxLength once trimmed. No error quotes the name.
 func Clean(name string) (string, error) {
@@ -37,7 +37,7 @@ func Clean(name string) (string, error) {
 		return "", fmt.Errorf("name contains a NUL character: %w", ErrInvalid)
 	}
 	name = Trim(name)
-	if name == "" {
+	if !hasVisible(name) {
 		return "", ErrEmpty
 	}
 	if utf8.RuneCountInString(name) > MaxLength {
@@ -60,3 +60,26 @@ func Trim(s string) string {
 		return unicode.IsSpace(r)
 	})
 }
+
+// invisible are the characters Unicode counts as graphic that show nothing on
+// their own: the combining grapheme joiner, the Hangul fillers and the blank
+// braille pattern.
+var invisible = map[rune]bool{0x034F: true, 0x115F: true, 0x1160: true, 0x2800: true, 0x3164: true, 0xFFA0: true}
+
+// Visible reports whether r shows on its own: a letter, mark, number,
+// punctuation or symbol that is not a space and not one of the graphic
+// characters that show nothing. Format characters, such as U+200C or U+202E,
+// controls and unassigned code points are not visible.
+func Visible(r rune) bool {
+	return unicode.IsGraphic(r) && !unicode.IsSpace(r) && !invisible[r]
+}
+
+// hasVisible reports whether s has a visible character.
+func hasVisible(s string) bool {
+	for _, r := range s {
+		if Visible(r) {
+			return true
+		}
+	}
+	return false
+}
```

```diff
--- a/src/server/internal/people/people.go
+++ b/src/server/internal/people/people.go
@@ -8,7 +8,6 @@ import (
 	"errors"
 	"fmt"
 	"strings"
-	"unicode"
 	"unicode/utf8"
 
 	"github.com/jackc/pgx/v5"
@@ -118,7 +117,7 @@ func CleanStaffID(staffID string) (string, error) {
 	n := 0
 	for _, r := range staffID {
 		n++
-		if !unicode.IsGraphic(r) || unicode.IsSpace(r) {
+		if !names.Visible(r) {
 			return "", fmt.Errorf("character %d of the staff ID is a space or invisible: %w", n, ErrInvalidStaffID)
 		}
 	}
```

Run: `go test ./internal/names/ ./internal/people/ ./internal/db/`
Expected: PASS, `TestAC58EveryTableHasTheTenantPolicy` included.

- [ ] **Step 5: Pin every migration and keep a second ID unmasked**

Create `src/server/internal/db/migration_pins_test.go`. The pins below are
those of the files as this plan gives them; if your 0005 differs by a byte,
the test prints its SHA-256, and the review checks why:

```go
package db_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// migrationPins holds the SHA-256 of every embedded migration. Migrate never
// runs or checks a file it has applied, so an edit to an applied file reaches
// only the databases that have not applied it yet and leaves them different
// from the rest with no error. A new migration adds its pin here, from
// `shasum -a 256 internal/db/migrations/<file>`; a pin never changes.
var migrationPins = map[string]string{
	"0001_tenancy.sql":        "20badd057a4d826fbead5fb6b923b6e8928c68908316f3007a1ebd2fe281a5d6",
	"0002_units.sql":          "c1d9608a4db0282ac2607a7c40ea70a61b6d90f051e1f9b08d55f18aa00e108c",
	"0003_tracks.sql":         "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
	"0004_people.sql":         "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
	"0005_harden_tenancy.sql": "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
}

func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, name := range names {
		file := path.Base(name)
		seen[file] = true
		body, err := fs.ReadFile(db.Migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		got := hex.EncodeToString(sum[:])
		want, pinned := migrationPins[file]
		switch {
		case !pinned:
			t.Errorf("%s has no pin; add %q to migrationPins", file, got)
		case got != want:
			t.Errorf("%s has SHA-256 %s, pinned %s: an applied migration must never change; put the change in a new file", file, got, want)
		}
	}
	for file := range migrationPins {
		if !seen[file] {
			t.Errorf("migrationPins lists %s, which is not embedded; a migration is never removed", file)
		}
	}
}
```

Create `src/server/internal/testdb/describe_two_ids_test.go`:

```go
package testdb_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// DescribeError masks only the ID it is given. The AC-58 tests compare the
// errors for another organisation's row and a missing one by their
// descriptions, so a version that masked every UUID would hide a leaked
// organisation ID. Here the PostgreSQL error's detail names two different
// organisations; masking one must leave the other in the description.
func TestDescribeErrorLeavesASecondIDUnmasked(t *testing.T) {
	const asked = "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	const leaked = "0c9a3d1e-2b44-4e7a-8f3c-5d6e7f8a9b10"
	err := fmt.Errorf("unit %s: %w", asked, &pgconn.PgError{
		Code:   "23503",
		Detail: fmt.Sprintf("Key (org_id, id)=(%s, %s) is not present.", leaked, asked),
	})
	got := testdb.DescribeError(err, asked)
	if strings.Contains(got, asked) {
		t.Errorf("DescribeError = %q, still names the ID it was given", got)
	}
	if !strings.Contains(got, leaked) {
		t.Errorf("DescribeError = %q, masked the other organisation's ID %s too", got, leaked)
	}
}
```

Run: `go test ./internal/db/ ./internal/testdb/ -run 'TestEmbeddedMigrationsMatchTheirPins|TestDescribeErrorLeavesASecondIDUnmasked' -v`
Expected: PASS. Neither needs new production code: edit a byte of
`0005_harden_tenancy.sql` to see the pin test fail with the file's new
SHA-256; `DescribeError` already masks only the ID it is given, and this
test keeps it that way.

- [ ] **Step 6: Update the README's tenancy rules**

Edit `src/server/README.md` so it describes `OpenApp`, rule 1's template,
rule 6, rule 7, the guard and the migration pins as they now behave
(docs only; checked by reading each sentence against the code above):

```diff
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -39,10 +39,12 @@
 `vein-api` with no argument serves, and `vein-api migrate` migrates; it
 refuses any other argument. Serving never migrates. It connects through
 `db.OpenApp`, which refuses a role that row-level security does not
-restrict (a superuser, a role with `BYPASSRLS`, the owner of a table with
-row-level security, or a role that can `SET ROLE` to one of these), and a
-database in which no table has row-level security yet. `OpenApp` cannot
-tell whether every migration has run, so run `migrate` first. On SIGINT or
+restrict: a superuser, a role with `BYPASSRLS`, the owner of any table
+with row-level security, forced or not, or a role that is a member of one
+of these in any way, a membership granted `WITH INHERIT FALSE` or
+`WITH SET FALSE` included. It also refuses a database with no
+`tenant_isolation` policy yet, which only a migrated one has. `OpenApp`
+cannot tell whether every migration has run, so run `migrate` first. On SIGINT or
 SIGTERM the server stops accepting connections and waits up to 10 seconds
 for requests in flight; a second signal ends it at once.
 
@@ -169,7 +171,8 @@
 
 **Tables.** In every tenant table:
 
-1. The column `org_id uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id)`.
+1. The column `org_id uuid NOT NULL DEFAULT current_org_id() CONSTRAINT <table>_org_id_fkey REFERENCES orgs (id)`,
+   with the foreign key named, so a store can map its refusal.
    `current_org_id()` is the organisation `db.InOrg` set for the
    transaction, and NULL outside one. An entity's ID is
    `id uuid NOT NULL DEFAULT gen_random_uuid()`, never a number from a
@@ -205,7 +208,8 @@
    `security_invoker`; otherwise it reads tables as its owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
-   such as a temporary table, stands in for them. A trigger that refuses a
+   such as a temporary table, stands in for them, and sets
+   `search_path = pg_catalog, pg_temp`. A trigger that refuses a
    row is a `BEFORE` row trigger, which runs ahead of the key and
    foreign-key checks, so it refuses alike whichever ID the row names. A
    check that must wait for the end of the transaction is a deferred
@@ -214,14 +218,20 @@
    `persons_home_required` does.
 
 `TestAC58EveryTableHasTheTenantPolicy`, in `internal/db/db_test.go`,
-checks every table, view, materialized view, foreign table and function
-outside PostgreSQL's own schemas. It fails if `public.current_org_id()`
-does not exist; on a table that lacks row-level security or the policy of
-rule 4, has another permissive policy, or on which `vein_app` holds
-`TRUNCATE`, `REFERENCES` or `TRIGGER`; on a `SECURITY DEFINER` function;
-on a view, materialized view or foreign table missing from
-`reviewedRelations`; on a listed view without `security_invoker`; and on a
-list entry naming a relation that does not exist. A materialized view or
+checks every table, view, materialized view, foreign table, key, rule and
+function outside PostgreSQL's own schemas, in one transaction. It fails if
+`public.current_org_id()` does not exist or differs from migration 0001's
+in body, volatility, language, security, settings or owner; on a table
+that lacks row-level security or the policy of rule 4, or has another
+permissive policy; on a table on which `vein_app`, or any role it is a
+member of, holds `TRUNCATE`, `REFERENCES` or `TRIGGER`; on a unique index,
+primary key or foreign key of a tenant table that does not lead with, or
+carry, `org_id` (rules 2 and 3), unless listed in `reviewedKeys`; on a
+rewrite rule on any table; on a `SECURITY DEFINER` function; on a trigger
+function that does not set `search_path = pg_catalog, pg_temp`; on a view,
+materialized view or foreign table missing from `reviewedRelations`; on a
+listed view without `security_invoker`; and on a list entry naming
+something that does not exist. A materialized view or
 foreign table can carry neither `security_invoker` nor row-level security,
 so list one only if it holds no organisation's rows or `vein_app` cannot
 read it. A table that holds no organisation's data goes in
@@ -230,9 +240,10 @@
 rule 5 grant `vein_app` DML on every table `vein` creates in `public`; the
 test fails if `vein_app` holds any privilege on it but `MAINTAIN`. Both
 lists are keyed `<schema>.<name>`, such as `public.schema_migrations`. The
-test does not check rules 1 to 3, that `vein_app` holds the privileges of
-rule 5 and not `MAINTAIN`, or rule 6's schema names and trigger
-conventions: review those, and every entry in either list.
+test does not check rule 1, that `vein_app` holds the privileges of rule 5
+and not `MAINTAIN`, or rule 6's schema names and trigger conventions
+beyond the pinned `search_path`: review those, and every entry in every
+list.
 
 **Migrations** are forward-only. `db.Migrate` runs each file in
 `internal/db/migrations` that `schema_migrations` does not list, in name
@@ -242,7 +253,10 @@
 applied it, such as a fresh clone's or one rebuilt by
 `docker compose down -v` or the reset above, which then differ from the
 rest with no error. Never edit a file a database may have applied: a fix
-is a new file, numbered after the last, such as `0005_<topic>.sql`. A file
+is a new file, numbered after the last, such as `0010_<topic>.sql`, and
+its SHA-256 goes into `migrationPins` in
+`internal/db/migration_pins_test.go`: `TestEmbeddedMigrationsMatchTheirPins`
+fails on an unpinned file, an edited one and a removed one. A file
 must not contain a top-level `BEGIN`, `START TRANSACTION`, `COMMIT`, `END`,
 `ROLLBACK`, `ABORT` or `PREPARE TRANSACTION`, which
 `TestEmbeddedMigrationsHaveNoTransactionControl` fails on (`BEGIN … END`
@@ -253,7 +267,11 @@
 **Stores.**
 
 7. Query tenant tables only inside `db.InOrg`, through the `pgx.Tx` it
-   gives the store. Never set `org_id`, or compare it with an ID of your
+   gives the store. `InOrg` takes only a `*db.AppPool`, which only
+   `db.OpenApp` makes, so it never runs on the schema owner's pool, and it
+   refuses, with `db.ErrOpenCursor`, a connection that still holds a cursor
+   declared `WITH HOLD`, whose rows may be another organisation's. Never
+   declare one. Never set `org_id`, or compare it with an ID of your
    own: the default fills it and the policy filters it. The exception is
    `orgs.id`: `CreateOrg` sets it, and `org.lockOrg` writes it back
    unchanged to lock the organisation's row.
@@ -293,5 +311,8 @@
     deferred trigger's refusal surfaces, may carry the row's values: log
     it, and never show it to a client.
 11. Clean every name with `names.Clean`. Each name column has the same
-    rules: the visible-character check from `0001_tenancy.sql` and
-    `char_length(name) <= 200` (`names.MaxLength`).
+    rules: `CHECK (public.name_has_visible_char(name))`, from
+    `0005_harden_tenancy.sql`, and `char_length(name) <= 200`
+    (`names.MaxLength`). Never replace `name_has_visible_char`: PostgreSQL
+    does not re-check rows when a function a check calls changes. A
+    stricter rule is a new function and new checks.
```

- [ ] **Step 7: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`
Expected: no output from `gofmt` or `go vet`; every package `ok`.

```bash
git add internal README.md
git commit -m "feat(db): typed app pool, hardened tenant guard and migration pins"
```

---

### Task 2: Add the SQL and TypeScript standards (enabler)

The capabilities table in `AGENTS.md` maps only `*.go`. Plan 2 writes
migrations from Task 4 and TypeScript from Task 13, so their standards come
first. VEIN-012 asked for a `*.sql` row that points at the README's tenancy
rules, and the roadmap asked for TypeScript standards before the first `.ts`
file. While checking the hook that loads them, system design found that it
keys its once-per-session marker by the skill file's stem, which is `SKILL`
for every skill, so after `go-standards` loads no other skill is ever
injected. This task fixes that too (`.claude/hooks/` changes by decision
only; the decision is recorded under the gate waiver).

Enabler: delivers no AC; it enables Tasks 4 to 14, which write `.sql`,
`.ts` and `.tsx` files.

**Files:**
- Create: `.claude/skills/sql-standards/SKILL.md`,
  `.claude/skills/typescript-standards/SKILL.md`
- Modify: `AGENTS.md` (capabilities table), `.claude/hooks/enforce_ai_skills.py`,
  `docs/plans/2026-10-03-vein-m1-roadmap.md` (the stack line and lines ~80–82)

- [ ] **Step 1: Show the hook bug**

Add a `*.ts` row to a scratch copy of the table and run the hook twice in
one session. Run from the repository root:

```bash
tmp=$(mktemp -d) && cp -R .claude AGENTS.md "$tmp" && cd "$tmp"
mkdir -p .claude/skills/typescript-standards
printf -- '---\nname: typescript-standards\ndescription: probe\n---\n# probe\n' > .claude/skills/typescript-standards/SKILL.md
perl -pi -e 's/^(\| `\*\.go` .*)$/$1\n| `*.ts` | `.claude\/skills\/typescript-standards\/SKILL.md` |/' AGENTS.md
for f in a.go b.ts; do
  echo "{\"tool_input\":{\"file_path\":\"/x/$f\"},\"session_id\":\"probe-$$\"}" | python3 .claude/hooks/enforce_ai_skills.py | head -c 160; echo
done
cd - >/dev/null; rm -rf "$tmp" "${TMPDIR:-/tmp}/claude-ai-skill-hook/probe-$$"
```

Expected: the first line says `Loaded .claude/skills/go-standards/SKILL.md`;
the second is only a `Reminder` for the TypeScript skill, which was never
loaded. That is the bug.

- [ ] **Step 2: Write the two standards files**

Create `.claude/skills/sql-standards/SKILL.md`. It is a checklist that
points at the README's tenancy rules, which stay canonical:

```markdown
---
name: sql-standards
description: SQL standards for this repository - the tenancy rules every
  migration follows, forward-only migration files, named constraints,
  row-level security, and the reviewed exceptions the tenant guard pins.
  Load before creating or modifying any .sql file.
---

# SQL Standards

Load this file when creating or modifying `.sql` files.

The canonical rules are the **Tenancy rules** in `src/server/README.md`.
Read that section before writing a migration; where this file and the
README differ, the README wins and this file is the one to fix. This file is
the checklist.

## Migrations

- Forward-only. Never edit a file a database may have applied: a fix is a
  new file in `src/server/internal/db/migrations/`, numbered after the last
  (`0011_<topic>.sql`).
- Add the new file's SHA-256 to `migrationPins` in
  `internal/db/migration_pins_test.go` (`shasum -a 256 <file>`). A pin never
  changes.
- No top-level `BEGIN`, `COMMIT`, `ROLLBACK`, `END`, `ABORT`,
  `START TRANSACTION` or `PREPARE TRANSACTION`, and no statement that cannot
  run in a transaction block, such as `CREATE INDEX CONCURRENTLY`.
- Start the file with a comment that says what it adds and why, citing the
  AC it serves.

## Tenant tables

- `org_id uuid NOT NULL DEFAULT current_org_id() CONSTRAINT <table>_org_id_fkey REFERENCES orgs (id)`.
- Entity IDs are `id uuid NOT NULL DEFAULT gen_random_uuid()`, never a
  sequence. The primary key is `(org_id, id)`.
- Every primary key, unique constraint and unique index leads with
  `org_id`; every other foreign key is composite with it and named:
  `CONSTRAINT x_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id)`.
- Name every constraint a store maps to an error, and give a trigger's
  `RAISE` a `CONSTRAINT`.
- `ALTER TABLE t ENABLE ROW LEVEL SECURITY;` and exactly the
  `tenant_isolation` policy from the README, `USING` and `WITH CHECK`
  both `org_id = current_org_id()`. No other permissive policy.
- A name column uses `CHECK (public.name_has_visible_char(name))` and
  `CHECK (char_length(name) <= 200)`.
- A table that holds no organisation's data goes in the guard's
  `nonTenantTables`, and its migration runs `REVOKE ALL ON <table> FROM vein_app`.
- An append-only table revokes `UPDATE, DELETE` from `vein_app`, refuses
  both in a trigger, and goes in the guard's `appendOnlyTables`.

## Functions and triggers

- No `SECURITY DEFINER` function unless it is reviewed into the guard's
  `reviewedDefiners`: `LANGUAGE sql STABLE`,
  `SET search_path = pg_catalog, pg_temp`, every table named with its
  schema, `REVOKE ALL … FROM PUBLIC` and `GRANT EXECUTE … TO vein_app`, and
  returning no more than its purpose needs. The guard pins its body.
- Every trigger function sets `search_path = pg_catalog, pg_temp` and names
  every table, and `public.current_org_id()`, with its schema.
- A trigger that refuses a row is a `BEFORE` row trigger; one that must wait
  for commit is a deferred constraint trigger that refuses another
  organisation's row rather than read it as absent.
- Views have `security_invoker` and are reviewed into `reviewedRelations`.

## Check

Run `go test ./internal/db/` from `src/server/`. The guard
(`TestAC58EveryTableHasTheTenantPolicy`) and the pin test must pass; the
README lists what the guard does not check, which the review checks by hand.
```

Create `.claude/skills/typescript-standards/SKILL.md`. It names files that
Task 13 creates (`src/api/client.ts`, `src/api/queries.ts`,
`src/test/fetch.ts`, `src/i18n/th.json`); Task 13 must keep those names:

```markdown
---
name: typescript-standards
description: TypeScript and React standards for this repository - strict
  compiler settings, formatting, naming, components and hooks, server state
  with TanStack Query, the generated API client, translations, accessibility
  and tests named with AC ids. Load before creating or modifying any .ts or
  .tsx file.
---

# TypeScript Standards

Load this file when creating or modifying `.ts` or `.tsx` files. The app
lives in `src/web`; run every command there.

## Formatting and linting

- Prettier owns formatting (`.prettierrc.json`: single quotes, width 100).
  `pnpm format:check` prints nothing; `pnpm lint` (ESLint with
  typescript-eslint's strict type-checked rules and react-hooks) reports
  nothing. Do not hand-align.
- `pnpm typecheck` passes. `tsconfig.app.json` is strict, with
  `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`; do not relax
  them, and do not silence the compiler with `any`, `as` casts of unknown
  data, `!` or `@ts-ignore`. Narrow instead.

## Naming and modules

- Components and types in PascalCase, everything else in camelCase, files
  named after their main export (`SignInPage.tsx`, `session.ts`).
- Named exports only; no default exports except where a tool requires one
  (`vite.config.ts`, `eslint.config.js`).
- Import types with `import type`. Keep imports ordered: packages, then
  local modules.

## Components and state

- Function components and hooks only. Follow the rules of hooks; the lint
  rule enforces them.
- Server state lives in TanStack Query (`useQuery`, `useMutation`), keyed in
  one place (`src/api/queries.ts`). Components never call `fetch`: they use
  the typed client in `src/api/client.ts`, whose types are generated from
  `src/server/internal/httpapi/openapi.json` by `pnpm gen:api`. Never edit
  `src/api/schema.ts` by hand; `pnpm check:api` fails when it is stale.
- Keep local UI state in `useState`; derive the rest during render.
- The session is the `vein_session` cookie, which JavaScript cannot read.
  Never store a token, code or password in `localStorage`,
  `sessionStorage`, a URL or a log.

## Text, language and accessibility

- No user-facing string literal in a component: every text goes through
  `t('key')` from react-i18next, with the key in both `src/i18n/th.json`
  and `src/i18n/en.json`. Thai is the default language (AC-11).
- API errors arrive as `{ error: { code, params } }`; show them with
  `t('error.' + code, params)`, never the raw response.
- Every input has a visible `<label>`; buttons say what they do; never use
  `dangerouslySetInnerHTML`.
- Style with Tailwind utility classes. Layouts must work at 360 px wide
  without horizontal scrolling (AC-12).

## Tests

- Vitest with Testing Library, beside the code (`SignInPage.test.tsx`).
  Query by role and label (`getByRole`, `getByLabelText`), not by class or
  test ID, and act through `@testing-library/user-event`.
- A test that proves an AC names it in its `describe` or `it` title:
  `describe('AC-09 first sign-in', …)`. `pnpm test:json` writes
  `test-results/vitest.json`, which `.claude/scripts/ac_coverage.py` reads
  with `--results`.
- Mock the network at `fetch` (see `src/test/fetch.ts`), never the API
  client's internals, so a test exercises the same request the app sends.
- No skipped or focused tests (`it.skip`, `it.only`) in a commit.
```

- [ ] **Step 3: Add the rows, fix the hook, and update the roadmap**

Add three rows to the capabilities table in `AGENTS.md`. `fnmatch` matches
the file name only, and `*.ts` does not match `a.tsx`, so `*.tsx` needs its
own row:

```diff
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -42,6 +42,9 @@ Before editing a file, load the standards for its type and follow them:
 | File pattern | Load this context |
 |--------------|-------------------|
 | `*.go` | `.claude/skills/go-standards/SKILL.md` |
+| `*.sql` | `.claude/skills/sql-standards/SKILL.md` |
+| `*.ts` | `.claude/skills/typescript-standards/SKILL.md` |
+| `*.tsx` | `.claude/skills/typescript-standards/SKILL.md` |
 
 Rules:
 
```

Key the hook's marker by the skill's path:

```diff
--- a/.claude/hooks/enforce_ai_skills.py
+++ b/.claude/hooks/enforce_ai_skills.py
@@ -74,7 +74,10 @@ def main():
         return
 
     state_dir = Path(tempfile.gettempdir()) / "claude-ai-skill-hook" / session_id
-    marker = state_dir / (skill_path.stem + ".loaded")
+    # Every skill file is named SKILL.md, so the marker is keyed by the
+    # skill's path, not the file's stem; otherwise the first skill loaded
+    # would mark every other one as loaded too.
+    marker = state_dir / (skill_rel.replace("/", "__") + ".loaded")
 
     if marker.exists():
         # Already loaded this session -- short reminder, no need to resend
```

Bring the roadmap's stack line and its standards note up to date:

```diff
--- a/docs/plans/2026-10-03-vein-m1-roadmap.md
+++ b/docs/plans/2026-10-03-vein-m1-roadmap.md
@@ -21,9 +21,11 @@ it builds on real code instead of guesses.
 - **pgx v5:** driver and connection pool, with hand-written SQL and no ORM.
 - **Embedded SQL migrations:** forward-only, applied by a small migrator in
   `internal/db`, so no migration tool is needed.
-- **React + TypeScript on Vite:** the staff and admin app, from Plan 2.
-  Proposed libraries, confirmed when Plan 2 is written: React Router,
-  TanStack Query, react-i18next, Tailwind CSS, Vitest and Testing Library.
+- **React + TypeScript on Vite:** the staff and admin app, from Plan 2,
+  with React Router, TanStack Query, react-i18next, Tailwind CSS, Vitest
+  and Testing Library, ESLint and Prettier, and openapi-typescript with
+  openapi-fetch for the typed API client (confirmed in Plan 2; versions
+  pinned in `src/web/package.json`).
 - **Later plans:**
   - excelize for Excel import and export (Plans 3, 4 and 9);
   - LINE Messaging API and LINE Login (Plans 5 and 9; LIFF optional);
@@ -77,9 +79,9 @@ it builds on real code instead of guesses.
 - **Frontend:** lives in `src/web`. In production the Go binary serves it,
   so it runs on the same origin as the JSON API under `/api/v1`, with no
   CORS.
-- **Standards:** `AGENTS.md` has standards for `.go` only. Plan 2 should add
-  TypeScript standards before the first `.ts` file. `.sql` files follow the
-  tenancy rules in `src/server/README.md`.
+- **Standards:** `AGENTS.md` maps `.go`, `.sql`, `.ts` and `.tsx` files to
+  their standards in `.claude/skills/` (Plan 2). The SQL standards point at
+  the tenancy rules in `src/server/README.md`, which stay canonical.
 
 ## Plan sequence
 
```

- [ ] **Step 4: Check every skill loads once per session**

Run from the repository root:

```bash
for f in a.go b.sql c.ts d.tsx e.go; do
  printf '%s: ' "$f"
  echo "{\"tool_input\":{\"file_path\":\"/x/$f\"},\"session_id\":\"check-$$\"}" | python3 .claude/hooks/enforce_ai_skills.py | head -c 120; echo
done
rm -rf "${TMPDIR:-/tmp}/claude-ai-skill-hook/check-$$"
```

Expected: `a.go`, `b.sql` and `c.ts` each print `Loaded .claude/skills/<name>/SKILL.md`;
`d.tsx` (the TypeScript skill, already loaded) and `e.go` print a
`Reminder`. Verified in system design on Linux; the hook uses only the
Python standard library, so macOS behaves the same.

- [ ] **Step 5: Commit**

```bash
git add AGENTS.md .claude/skills/sql-standards .claude/skills/typescript-standards .claude/hooks/enforce_ai_skills.py docs/plans/2026-10-03-vein-m1-roadmap.md
git commit -m "docs: add SQL and TypeScript standards, and load every skill once per session"
```

---

### Task 3: Tidy the vein-api command (enabler)

VEIN-011's review left three items for the plan that adds endpoints to
`vein-api`:
- the default-address test lowers the whole process's open-file limit to
  stop `serve` binding the real port 8080;
- the SIGINT subtests fail when the tests start with SIGINT ignored, as a
  background job of a non-interactive shell does;
- an unknown argument is echoed in the error, and a pasted connection URL
  would print its password to the logs.

System design found one more: the two migrate tests compare a scratch
database with the shared test database's `schema_migrations`. A `db`
package test (QA's `TestMigrateFailsForEveryWayAMigrationEndsItsTransaction`)
records a `9999_qa_txcontrol_…` version there for a moment, so when the
packages run in parallel, the migrate tests sometimes fail. It happened
once in the eight full runs of system design. They should compare with the
binary's own list of embedded migrations instead.

Enabler: delivers no AC; it enables Tasks 9, 10 and 13, which add commands
and settings to `vein-api`.

**Files:**
- Modify: `src/server/cmd/vein-api/main.go`, `src/server/internal/db/migrate.go` (`Versions`)
- Test: `src/server/cmd/vein-api/main_test.go`,
  `src/server/cmd/vein-api/default_addr_acceptance_test.go` (QA's file,
  rewritten here because the listener injection is what VEIN-011 asked for;
  its assertion, that `serve` listens on `:8080` by default, stays),
  `src/server/internal/db/versions_test.go` (new), and one line of QA's
  `src/server/cmd/vein-api/main_acceptance_test.go`, which QA changes
  (Step 3)

- [ ] **Step 1: Write the failing tests**

Rewrite `src/server/cmd/vein-api/default_addr_acceptance_test.go`. `serve`
takes the listen function, so the test records the address and context it
is given and refuses, and the real port is never bound; it also proves
`serve` listens with its own context:

```go
package main

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// With VEIN_ADDR unset, serve listens on port 8080 of every interface, and it
// listens with its own context, so a listen that blocks ends with serve. The
// test hands serve a listen that records its arguments and refuses, so the
// real port 8080 is never bound.
func TestServeListensOnPort8080WhenVEIN_ADDRIsUnset(t *testing.T) {
	appURL := testdb.New(t).Config().ConnString()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()

	refused := errors.New("the test refuses to listen")
	type call struct {
		ctx              context.Context
		network, address string
	}
	var calls []call
	listen := func(ctx context.Context, network, address string) (net.Listener, error) {
		calls = append(calls, call{ctx, network, address})
		return nil, refused
	}
	err := serve(ctx, envOf(map[string]string{"VEIN_DATABASE_URL": appURL}), listen, func(addr string) {
		t.Errorf("serve listened on %s, want its listen refused", addr)
	})

	if !errors.Is(err, refused) {
		t.Fatalf("serve = %v, want the listen's error", err)
	}
	if len(calls) != 1 {
		t.Fatalf("serve listened %d times, want once", len(calls))
	}
	if c := calls[0]; c.network != "tcp" || c.address != ":8080" {
		t.Errorf("serve listened on %s %q, want tcp \":8080\"", c.network, c.address)
	}
	if calls[0].ctx.Err() != nil {
		t.Fatal("serve listened with a context that had already ended")
	}
	cancel()
	select {
	case <-calls[0].ctx.Done():
	default:
		t.Error("the context serve listened with did not end with serve's context; want serve to pass its own")
	}
}
```

In `src/server/cmd/vein-api/main_test.go`, add the argument cases, record at
start whether SIGINT was ignored, skip the two default-handling tests for
SIGINT in that case, and pass a real listen function where the tests call
`serve`:

```diff
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -13,6 +13,7 @@ import (
 	"net/url"
 	"os"
 	"os/exec"
+	"os/signal"
 	"regexp"
 	"slices"
 	"strconv"
@@ -65,7 +66,15 @@ var scratchName = regexp.MustCompile(`^vein_scratch_([0-9]+)_[0-9a-f]{12}$`)
 // behind by a run killed before its cleanup.
 const scratchMaxAge = time.Hour
 
+// sigintIgnoredAtStart reports whether the test binary started with SIGINT
+// ignored, as a background job of a non-interactive shell does. Its child
+// processes then start with it ignored too, and signal.Stop restores the
+// ignoring, so a second SIGINT cannot end them. TestMain reads it before any
+// test calls signal.Notify, which stops the ignoring.
+var sigintIgnoredAtStart bool
+
 func TestMain(m *testing.M) {
+	sigintIgnoredAtStart = signal.Ignored(syscall.SIGINT)
 	if mode := os.Getenv(signalChildEnv); mode != "" {
 		os.Exit(signalChild(mode))
 	}
@@ -85,7 +94,9 @@ func TestRunRefusesUnknownCommandsAndExtraArguments(t *testing.T) {
 	}{
 		{"an unknown command", []string{"bogus"}, `unknown command "bogus"`},
 		{"serve spelled out, which serving takes no argument for", []string{"serve"}, `unknown command "serve"`},
-		{"a flag, which serving takes none of", []string{"--addr=:9090"}, `unknown command "--addr=:9090"`},
+		{"a flag, which serving takes none of", []string{"--addr=9090"}, `unknown command "--addr=9090"`},
+		{"a connection URL, which is not shown", []string{"postgres://vein:secret@localhost/vein"}, "unknown command (not shown)"},
+		{"a URL after migrate, which is not shown", []string{"migrate", "postgres://vein:secret@localhost/vein"}, "unexpected argument (not shown) after migrate"},
 		{"an empty argument", []string{""}, `unknown command ""`},
 		{"migrate in another case", []string{"Migrate"}, `unknown command "Migrate"`},
 		{"an argument after migrate", []string{"migrate", "now"}, `unexpected argument "now" after migrate`},
@@ -569,6 +580,7 @@ var signals = []struct {
 func TestASecondSignalEndsTheProcess(t *testing.T) {
 	for _, tc := range signals {
 		t.Run(tc.name, func(t *testing.T) {
+			skipIfIgnoredAtStart(t, tc.sig)
 			c := startSignalChild(t, childAwaitsASignal)
 			expectLine(t, c.lines, "handling signals")
 			c.send(t, tc.sig)
@@ -584,6 +596,7 @@ func TestASecondSignalEndsTheProcess(t *testing.T) {
 func TestStoppingTheSignalContextRestoresTheDefaultHandling(t *testing.T) {
 	for _, tc := range signals {
 		t.Run(tc.name, func(t *testing.T) {
+			skipIfIgnoredAtStart(t, tc.sig)
 			c := startSignalChild(t, childStopsAtOnce)
 			expectLine(t, c.lines, "stopped")
 			c.send(t, tc.sig)
@@ -592,6 +605,16 @@ func TestStoppingTheSignalContextRestoresTheDefaultHandling(t *testing.T) {
 	}
 }
 
+// skipIfIgnoredAtStart skips a test of the default handling of sig when the
+// test binary started with sig ignored (see sigintIgnoredAtStart), since its
+// child then starts with sig ignored and has no default handling to restore.
+func skipIfIgnoredAtStart(t *testing.T, sig syscall.Signal) {
+	t.Helper()
+	if sig == syscall.SIGINT && sigintIgnoredAtStart {
+		t.Skip("SIGINT was ignored when the tests started, so the child starts with it ignored; run the tests in the foreground to check its default handling")
+	}
+}
+
 // notifyContext releases the signals before its context ends, whether stop
 // ends it or the first signal does, so no signal sent once the context has
 // ended reaches a channel no one reads. No real signal is sent: the test
@@ -900,7 +923,7 @@ func startServe(t *testing.T, getenv func(string) string) (addr string, stop con
 	finished := make(chan struct{})
 	go func() {
 		defer close(finished)
-		result <- serve(ctx, getenv, func(a string) { addrc <- a })
+		result <- serve(ctx, getenv, new(net.ListenConfig).Listen, func(a string) { addrc <- a })
 	}()
 	// The test may have read result already, so the cleanup waits on
 	// finished instead.
@@ -1063,7 +1086,7 @@ func serveRefused(t *testing.T, getenv func(string) string) error {
 	t.Helper()
 	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
 	defer cancel()
-	return serve(ctx, getenv, func(addr string) {
+	return serve(ctx, getenv, new(net.ListenConfig).Listen, func(addr string) {
 		t.Errorf("serve listened on %s, want it to refuse first", addr)
 		cancel()
 	})
```

Run: `go test ./cmd/vein-api/`
Expected: FAIL to compile: `too many arguments in call to serve`.

- [ ] **Step 2: Inject the listener and stop echoing arguments**

```diff
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -23,6 +23,8 @@ import (
 	"net/http"
 	"os"
 	"os/signal"
+	"regexp"
+	"strconv"
 	"syscall"
 	"time"
 
@@ -51,9 +53,12 @@ func main() {
 
 // notifyContext returns a context that ends at the first SIGINT or SIGTERM,
 // and a function that ends it and releases the signals. Both restore the
-// default handling of the signals before the context ends, so a second
-// signal ends the process at once instead of waiting for the shutdown. The
-// function is safe to call more than once, and at the same time as a signal.
+// handling the process started with before the context ends, so a second
+// signal ends the process at once instead of waiting for the shutdown,
+// unless the process started with that signal ignored, as a background job
+// of a non-interactive shell starts with SIGINT: signal.Stop then restores
+// the ignoring, and the second signal is ignored too. The function is safe
+// to call more than once, and at the same time as a signal.
 func notifyContext() (context.Context, context.CancelFunc) {
 	sigc := make(chan os.Signal, 1)
 	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
@@ -88,17 +93,37 @@ func notifyContextWith(sigc chan os.Signal, release func(chan<- os.Signal)) (con
 // any argument after "migrate", before it reads a setting.
 func run(ctx context.Context, args []string, getenv func(string) string) error {
 	if len(args) == 0 {
-		return serve(ctx, getenv, nil)
+		return serve(ctx, getenv, new(net.ListenConfig).Listen, nil)
 	}
 	if args[0] != "migrate" {
-		return fmt.Errorf("unknown command %q", args[0])
+		return fmt.Errorf("unknown command %s", shown(args[0]))
 	}
 	if len(args) > 1 {
-		return fmt.Errorf("unexpected argument %q after migrate", args[1])
+		return fmt.Errorf("unexpected argument %s after migrate", shown(args[1]))
 	}
 	return migrate(ctx, getenv)
 }
 
+// plainArgument matches an argument that cannot be a connection URL or carry
+// its password: letters, digits, '_', '.', '=' and '-' only, so no ':', '/'
+// or '@'.
+var plainArgument = regexp.MustCompile(`^[A-Za-z0-9_.=-]{0,40}$`)
+
+// shown returns arg quoted for an error message if it matches plainArgument,
+// and "(not shown)" otherwise: an argument pasted by mistake may be a
+// connection URL with a password, and errors go to logs.
+func shown(arg string) string {
+	if plainArgument.MatchString(arg) {
+		return strconv.Quote(arg)
+	}
+	return "(not shown)"
+}
+
+// listenFunc opens a listener, as net.ListenConfig.Listen does. serve takes
+// one, so a test can see the address and context it listens with without
+// binding the address.
+type listenFunc func(ctx context.Context, network, address string) (net.Listener, error)
+
 // migrate applies the pending migrations, connecting as the schema owner
 // from VEIN_MIGRATE_URL.
 func migrate(ctx context.Context, getenv func(string) string) error {
@@ -121,10 +146,11 @@ func migrate(ctx context.Context, getenv func(string) string) error {
 // down within shutdownTimeout (see serveOn). It returns nil after a clean
 // shutdown.
 //
-// If ready is not nil, serve calls it with the address it listens on before
-// it accepts connections, so a test can find the port the system picked for
-// VEIN_ADDR 127.0.0.1:0.
-func serve(ctx context.Context, getenv func(string) string, ready func(addr string)) error {
+// serve opens its listener with listen, given ctx. If ready is not nil,
+// serve calls it with the address it listens on before it accepts
+// connections, so a test can find the port the system picked for VEIN_ADDR
+// 127.0.0.1:0.
+func serve(ctx context.Context, getenv func(string) string, listen listenFunc, ready func(addr string)) error {
 	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
 	if err != nil {
 		return err
@@ -137,8 +163,7 @@ func serve(ctx context.Context, getenv func(string) string, ready func(addr stri
 	// waits for requests using it.
 	defer pool.Close()
 
-	var lc net.ListenConfig
-	ln, err := lc.Listen(ctx, "tcp", listenAddr(getenv))
+	ln, err := listen(ctx, "tcp", listenAddr(getenv))
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
 	}
```

Run: `go test -race ./cmd/vein-api/ -v -run 'TestServeListensOnPort8080|TestRunRefuses|TestASecondSignal|TestStoppingTheSignalContext'`
Expected: PASS.

Then run the test binary itself as a background job of a non-interactive
shell, which starts it with SIGINT ignored. Run it directly: under
`go test`, the `go` command restores SIGINT before it starts the binary, so
nothing is skipped there.

```bash
go test -c -o "${TMPDIR:-/tmp}/vein-api.test" ./cmd/vein-api/
sh -c '"${TMPDIR:-/tmp}/vein-api.test" -test.run "TestASecondSignal|TestStopping" -test.v & wait' | grep -E -- '--- '
```

Expected: both SIGINT subtests report `--- SKIP` and both SIGTERM subtests
`--- PASS`; before this step, the SIGINT ones failed in that setting.
Under `go test`, in the foreground or not, nothing is skipped, so QA's
rule that no test is skipped holds for the suite.

- [ ] **Step 3: Compare migrations with the binary's own list**

Create `src/server/internal/db/versions_test.go`:

```go
package db_test

import (
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

func TestVersionsListsEveryEmbeddedMigrationInOrder(t *testing.T) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, name := range names {
		want = append(want, strings.TrimSuffix(path.Base(name), ".sql"))
	}
	sort.Strings(want)
	got := db.Versions()
	if len(got) == 0 || !slices.Equal(got, want) || got[0] != "0001_tenancy" {
		t.Errorf("Versions = %q, want %q, from 0001_tenancy on", got, want)
	}
}
```

Run: `go test ./internal/db/ -run TestVersions`
Expected: FAIL to compile: `undefined: db.Versions`.

Add `Versions` to `src/server/internal/db/migrate.go`:

```diff
--- a/src/server/internal/db/migrate.go
+++ b/src/server/internal/db/migrate.go
@@ -33,6 +33,20 @@ func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
 	return migrate(ctx, pool, migrations)
 }
 
+// Versions returns the versions of the embedded migrations, in the order
+// Migrate applies them: each file's name without .sql, as schema_migrations
+// records it.
+func Versions() []string {
+	// The pattern is a constant and well formed, so Glob cannot fail.
+	names, _ := fs.Glob(migrations, "migrations/*.sql")
+	sort.Strings(names)
+	versions := make([]string, len(names))
+	for i, name := range names {
+		versions[i] = strings.TrimSuffix(path.Base(name), ".sql")
+	}
+	return versions
+}
+
 // migrate applies the files matching migrations/*.sql in fsys, holding the
 // migration lock on a session of its own.
 func migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
```

Make the developer's migrate test compare with it:

```diff
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -206,9 +206,10 @@ func TestMigrateAppliesEveryMigrationAsTheSchemaOwner(t *testing.T) {
 		t.Fatalf("migrate: %v", err)
 	}
 
-	// The test database was migrated by db.Migrate in this test binary, so
-	// it lists every embedded migration.
-	want := appliedVersions(t, admin)
+	// Every embedded migration, from the binary itself. Not the shared test
+	// database's list: another package's tests may record a scratch version
+	// there for a moment while this test runs.
+	want := db.Versions()
 	scratchOwner, err := db.Open(ctx, ownerURL)
 	if err != nil {
 		t.Fatal(err)
```

The same one-line change in QA's
`TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero` is QA's to
make, in this ticket's QA step, because developers do not edit QA's tests.
It strengthens the test, since it now compares with the binary itself, and
weakens nothing:

```diff
--- a/src/server/cmd/vein-api/main_acceptance_test.go
+++ b/src/server/cmd/vein-api/main_acceptance_test.go
@@ -155,7 +155,7 @@ func TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero(t *testing.T) {
 		t.Fatal(err)
 	}
 	t.Cleanup(owner.Close)
-	want := appliedVersions(t, admin)
+	want := db.Versions() // the binary's own list; the shared test database's may hold another package's scratch version
 	if got := appliedVersions(t, owner); len(got) == 0 || !slices.Equal(got, want) {
 		t.Errorf("migrations applied = %q, want %q", got, want)
 	}
```

Run: `for i in 1 2 3 4 5; do go test -count=1 ./internal/db/ ./cmd/vein-api/; done`
Expected: both packages `ok` every time.

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`
Expected: no output from `gofmt` or `go vet`; every package `ok`.

```bash
git add cmd/vein-api internal/db
git commit -m "refactor(vein-api): inject the listener, honour an ignored SIGINT, keep URLs out of errors, and compare migrations with the binary's list"
```

---

### Task 4: Address organisations by subdomain (AC-58)

Decisions A1 and A2 in code. Each organisation gets a slug, its subdomain.
Before anyone signs in, the server knows only the host, and row-level
security hides every organisation until a transaction is scoped to one, so
finding the organisation for a slug is the one read that crosses
organisations. The reviewed `SECURITY DEFINER` function `org_by_slug` does
it and returns only the ID, and the tenant guard pins that function exactly.
The same task makes `org.Create` and `org.Insert` map every refusal to the
package's errors, which closes VEIN-012's carry-over that `CreateOrg` passed
PostgreSQL's errors on.

**Files:**
- Create: `src/server/internal/db/migrations/0006_org_slugs.sql`,
  `src/server/internal/org/slug.go`
- Modify: `src/server/internal/org/store.go`, `src/server/internal/db/db_test.go`
  (guard), `src/server/internal/db/migration_pins_test.go`,
  `src/server/README.md`
- Test: `src/server/internal/org/slug_test.go` (new),
  `src/server/internal/db/tenant_guard_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/org/slug_test.go`:

```go
package org_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestValidSlug(t *testing.T) {
	tests := []struct {
		slug string
		want bool
	}{
		{"wattana", true},
		{"rama-9", true},
		{"a1b", true},
		{"abcdefghij0123456789abcdefghij0123456789", true}, // 40
		{"ab", false},
		{"abcdefghij0123456789abcdefghij0123456789a", false}, // 41
		{"Wattana", false},
		{"9lives", false},
		{"-acme", false},
		{"acme-", false},
		{"xn--acme", false},
		{"ac_me", false},
		{"ac.me", false},
		{"วัฒนา", false},
		{"www", false},
		{"api", false},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			if got := org.ValidSlug(tt.slug); got != tt.want {
				t.Errorf("ValidSlug(%q) = %v, want %v", tt.slug, got, tt.want)
			}
		})
	}
}

// AC-58: the subdomain lookup is the one read that crosses organisations, and
// it gives the ID and nothing else.
func TestAC58IDBySlugGivesOnlyTheOrganisationsID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createWithSlug(t, pool, "Hospital A")
	b := createWithSlug(t, pool, "Hospital B")

	t.Run("AC-58/finds each organisation by its slug", func(t *testing.T) {
		for _, o := range []org.Org{a, b} {
			got, err := org.IDBySlug(ctx, pool, o.Slug)
			if err != nil || got != o.ID {
				t.Errorf("IDBySlug(%q) = %q, %v; want %q", o.Slug, got, err, o.ID)
			}
		}
	})
	t.Run("AC-58/an unknown slug and a malformed one are not found alike", func(t *testing.T) {
		for _, slug := range []string{"nobody-" + a.Slug[len(a.Slug)-6:], "Not A Slug", ""} {
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("IDBySlug(%q) error = %v, want ErrNotFound", slug, err)
			}
		}
	})
	t.Run("AC-58/the ID another organisation's slug gives shows none of its rows", func(t *testing.T) {
		testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
			id, err := org.IDBySlug(ctx, pool, b.Slug)
			if err != nil {
				return err
			}
			var visible int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id = $1", id).Scan(&visible); err != nil {
				return err
			}
			if visible != 0 {
				t.Errorf("organisation A sees %d rows of B's orgs row, want 0", visible)
			}
			return nil
		})
	})
}

func TestCreateMapsEveryRefusal(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	taken := createWithSlug(t, pool, "Hospital")

	tests := []struct {
		name string
		in   org.NewOrg
		want error
	}{
		{"a slug another organisation has", org.NewOrg{Name: "Other", Slug: taken.Slug}, org.ErrSlugTaken},
		{"no slug", org.NewOrg{Name: "Other"}, org.ErrInvalidSlug},
		{"a reserved slug", org.NewOrg{Name: "Other", Slug: "www"}, org.ErrInvalidSlug},
		{"an empty name", org.NewOrg{Name: " ‌ ", Slug: newSlug(t)}, org.ErrEmptyName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := org.Create(ctx, pool, tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Create error = %v, want %v", err, tt.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
}

func TestGetReturnsTheScopedOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createWithSlug(t, pool, "Hospital")
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		got, err := org.Get(ctx, tx)
		if err != nil {
			return err
		}
		if got != o {
			t.Errorf("Get = %+v, want %+v", got, o)
		}
		return nil
	})
	if err := testdb.InOrgRolledBack(t, pool, testdb.NewID(t, pool), func(tx pgx.Tx) error {
		_, err := org.Get(ctx, tx)
		return err
	}); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("Get in an organisation that does not exist = %v, want ErrNotFound", err)
	}
}

// createWithSlug creates an organisation with a fresh slug.
func createWithSlug(t *testing.T, pool *db.AppPool, name string) org.Org {
	t.Helper()
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: name, Slug: newSlug(t)})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// newSlug returns a slug no other test uses.
func newSlug(t *testing.T) string {
	t.Helper()
	return "test-" + randomHex(t, 6)
}

// randomHex returns n random bytes in hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
```

Add the definer cases to `TestAC58TenantGuardFindsEachLeak` in
`src/server/internal/db/tenant_guard_test.go`. Each case changes one part
of the reviewed `org_by_slug` and expects the guard to name it; the last two
add a second reviewed function to a scratch allowlist:

```diff
--- a/src/server/internal/db/tenant_guard_test.go
+++ b/src/server/internal/db/tenant_guard_test.go
@@ -33,6 +33,7 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 		nonTenant    map[string]bool
 		reviewed     map[string]bool
 		reviewedKeys map[string]bool
+		definers     map[string]definer
 		leakFrom     string // the object every leak must name, or "" for none
 	}{
 		{name: "AC-58/flags a view over orgs",
@@ -231,10 +232,10 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 			leakFrom: "{s}"},
 		{name: "AC-58/passes a reviewed unique constraint without org_id",
 			setup:        isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
-			reviewedKeys: map[string]bool{"public.{s}.{s}_code_unique": true}},
+			reviewedKeys: map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}.{s}_code_unique": true}},
 		{name: "AC-58/flags a reviewed key that does not exist",
 			setup:        "SELECT 1",
-			reviewedKeys: map[string]bool{"public.{s}.{s}_code_unique": true},
+			reviewedKeys: map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}.{s}_code_unique": true},
 			leakFrom:     "{s}_code_unique"},
 
 		// VEIN-013: trigger functions pin search_path.
@@ -246,6 +247,38 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$ BEGIN RETURN NEW; END $$;
 				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`},
 
+		// A reviewed SECURITY DEFINER function must match its review exactly.
+		{name: "AC-58/flags org_by_slug given another body",
+			setup:    "CREATE OR REPLACE FUNCTION org_by_slug(p_slug text) RETURNS uuid LANGUAGE sql STABLE STRICT SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT o.id FROM public.orgs o LIMIT 1 $$",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug without its pinned search_path",
+			setup:    "ALTER FUNCTION org_by_slug(text) RESET search_path",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug with public first on its search_path",
+			setup:    "ALTER FUNCTION org_by_slug(text) SET search_path = public, pg_catalog, pg_temp",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug executable by PUBLIC",
+			setup:    "GRANT EXECUTE ON FUNCTION org_by_slug(text) TO PUBLIC",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug executable by another role",
+			setup:    "CREATE ROLE {s}_role NOLOGIN; GRANT EXECUTE ON FUNCTION org_by_slug(text) TO {s}_role;",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug owned by another role",
+			setup:    "CREATE ROLE {s}_role NOLOGIN; ALTER FUNCTION org_by_slug(text) OWNER TO {s}_role;",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags org_by_slug made VOLATILE",
+			setup:    "ALTER FUNCTION org_by_slug(text) VOLATILE",
+			leakFrom: "org_by_slug(text)"},
+		{name: "AC-58/flags a reviewed SECURITY DEFINER function that does not exist",
+			setup:    "SELECT 1",
+			definers: map[string]definer{"public.org_by_slug(text)": reviewedDefiners["public.org_by_slug(text)"], "public.{s}(text)": {source: " SELECT 1 ", returns: "integer"}},
+			leakFrom: "{s}(text)"},
+		{name: "AC-58/passes a reviewed SECURITY DEFINER function that matches its review",
+			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
+				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
+				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
+			definers: map[string]definer{"public.org_by_slug(text)": reviewedDefiners["public.org_by_slug(text)"], "public.{s}(text)": {source: " SELECT 1 ", returns: "integer"}}},
+
 		{name: "AC-58/passes a tenant table with row-level security and tenant_isolation for all commands with USING and WITH CHECK",
 			setup: isolatedTable},
 		{name: "AC-58/passes a correct tenant_isolation with a restrictive policy beside it",
@@ -279,6 +312,12 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 			if tc.reviewedKeys != nil {
 				lists.reviewedKeys = expandKeys(tc.reviewedKeys, expand)
 			}
+			if tc.definers != nil {
+				lists.definers = map[string]definer{}
+				for k, v := range tc.definers {
+					lists.definers[expand(k)] = v
+				}
+			}
 
 			err := rolledBack(t, admin, func(tx pgx.Tx) error {
 				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
```

Run: `go test ./internal/org/ ./internal/db/`
Expected: FAIL to compile: `undefined: org.ValidSlug`, `org.Create`,
`org.NewOrg`; `unknown field definers`.

- [ ] **Step 2: Add the slug and the reviewed function**

Create `src/server/internal/db/migrations/0006_org_slugs.sql`:

```sql
-- Each organisation is reached at its own subdomain, <slug>.<base domain>,
-- such as wattana.vein.example (decision A1). Before anyone signs in, the
-- server knows only the host, and row-level security hides every
-- organisation until a transaction is scoped to one, so finding the
-- organisation for a slug is the one read that crosses organisations
-- (decision A2). org_by_slug below does it and nothing else.
--
-- A slug is a DNS label: 3 to 40 lower-case letters, digits and hyphens,
-- starting with a letter, ending with a letter or digit, with no "--", which
-- DNS reserves for encoded names (xn--). org.ValidSlug checks the same in
-- Go, and also refuses the reserved slugs, such as www and api. An
-- organisation without a slug, such as one a test makes, has no address.
--
-- orgs_slug_unique does not lead with the tenant column (rule 2 of the
-- server README's tenancy rules), on purpose: a slug is a public address,
-- unique across organisations, and only an operator sets it, so the
-- duplicate-key error tells nothing that is not already public. It is in
-- the tenant guard's reviewedKeys.
ALTER TABLE orgs ADD COLUMN slug text
    CONSTRAINT orgs_slug_format CHECK (slug ~ '^[a-z][a-z0-9-]{1,38}[a-z0-9]$' AND strpos(slug, '--') = 0);
ALTER TABLE orgs ADD CONSTRAINT orgs_slug_unique UNIQUE (slug);

-- org_by_slug returns the ID of the organisation with the slug, or NULL. It
-- is SECURITY DEFINER, so it runs as the owner of orgs, whom row-level
-- security does not restrict, and it returns only the ID: everything else
-- about the organisation is read in a transaction scoped to it. It names its
-- table with its schema and pins search_path, so nothing a session puts on
-- its search_path stands in for public.orgs. Only vein_app may execute it.
-- The tenant guard pins its body, settings, owner and grants
-- (reviewedDefiners in internal/db/db_test.go).
CREATE FUNCTION org_by_slug(p_slug text) RETURNS uuid
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT o.id FROM public.orgs o WHERE o.slug = p_slug $$;
REVOKE ALL ON FUNCTION org_by_slug(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION org_by_slug(text) TO vein_app;
```

Pin it:

```diff
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -21,6 +21,7 @@ var migrationPins = map[string]string{
 	"0003_tracks.sql":         "0315328bec90fd781e281328be9687f6b474a8f70b2eaec0979188adcdb7d085",
 	"0004_people.sql":         "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
 	"0005_harden_tenancy.sql": "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
+	"0006_org_slugs.sql":      "80d6b19370364814493f6ead0d37a616a961f3cf00a4d29c7d5221ed4d85afe2",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Teach the guard reviewed keys and reviewed definer functions in
`src/server/internal/db/db_test.go`. A definer function that is not in
`reviewedDefiners` still fails, as before; one that is must match its entry
in every part the comment lists:

```diff
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -105,17 +105,41 @@ var reviewedRelations = map[string]bool{}
 // tenant tables that a review has found safe although they do not lead with
 // the tenant column, keyed schema.table.name. A unique key without org_id
 // tells one organisation, through a duplicate-key error, what another holds,
-// and a foreign key without it can point into another organisation. Empty:
-// there are none yet.
-var reviewedKeys = map[string]bool{}
+// and a foreign key without it can point into another organisation.
+var reviewedKeys = map[string]bool{
+	// A slug is a public address, unique across organisations, that only an
+	// operator sets (migration 0006).
+	"public.orgs.orgs_slug_unique": true,
+}
+
+// definer is the reviewed definition of a SECURITY DEFINER function.
+type definer struct {
+	source  string // the body, exactly as pg_proc.prosrc holds it
+	returns string // the result type, as format_type writes it
+}
+
+// reviewedDefiners are the SECURITY DEFINER functions a review has found to
+// show no more than their purpose needs, keyed schema.name(argument types).
+// Such a function runs as its owner, whom row-level security does not
+// restrict, so the guard pins every part of it: its body and result type;
+// LANGUAGE sql and STABLE; search_path set to exactly pg_catalog, pg_temp, so
+// only its schema-qualified names reach tables; the owner of public.orgs as
+// its owner; and EXECUTE granted to the app role alone. Changing a body means
+// changing its entry here, in the same review.
+var reviewedDefiners = map[string]definer{
+	// The organisation for a subdomain, before anyone signs in; only its ID
+	// (migration 0006).
+	"public.org_by_slug(text)": {source: " SELECT o.id FROM public.orgs o WHERE o.slug = p_slug ", returns: "uuid"},
+}
 
 // allowlists are the reviewed exceptions tenantLeaks accepts.
 type allowlists struct {
 	nonTenant, reviewed, reviewedKeys map[string]bool
+	definers                          map[string]definer
 }
 
 // guardAllowlists are the allowlists above, which the real guard uses.
-var guardAllowlists = allowlists{nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys}
+var guardAllowlists = allowlists{nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys, definers: reviewedDefiners}
 
 // AC-58: a table without row-level security would show every organisation's
 // rows, so every table the migrations create must carry the tenant policy.
@@ -187,8 +211,9 @@ var policyCommands = map[string]string{"*": "ALL", "r": "SELECT", "a": "INSERT",
 // materialized view or foreign table is a leak unless reviewed, and a
 // reviewed view needs security_invoker. public.current_org_id() must be the
 // function migration 0001 made. A SECURITY DEFINER function runs as its
-// owner, whom row-level security does not restrict, so none may exist, and
-// every trigger function pins its search_path.
+// owner, whom row-level security does not restrict, so none may exist unless
+// reviewed, and a reviewed one must match its review exactly (see
+// reviewedDefiners). Every trigger function pins its search_path.
 func tenantLeaks(t *testing.T, q catalog, appRole string, lists allowlists) (leaks []string, tenantTables int) {
 	t.Helper()
 	ctx := context.Background()
@@ -393,12 +418,76 @@ func tenantLeaks(t *testing.T, q catalog, appRole string, lists allowlists) (lea
 		}
 	}
 
-	for _, fn := range collect(`
-		SELECT p.oid::regprocedure::text
-		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
-		WHERE ` + ownSchemas + ` AND p.prosecdef
-		ORDER BY 1`) {
-		leaks = append(leaks, fmt.Sprintf("function %s is SECURITY DEFINER, so it runs as its owner, bypassing row-level security", fn))
+	rows, err = q.Query(ctx, `
+		SELECT n.nspname || '.' || p.proname || '(' || oidvectortypes(p.proargtypes) || ')',
+		       p.prosrc, format_type(p.prorettype, NULL), p.proretset, l.lanname, p.provolatile::text,
+		       coalesce(p.proconfig, '{}'),
+		       p.proowner IS NOT DISTINCT FROM (SELECT relowner FROM pg_class WHERE oid = to_regclass('public.orgs')),
+		       ARRAY(SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END
+		             FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
+		             WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> p.proowner
+		             ORDER BY 1)
+		FROM pg_proc p
+		JOIN pg_namespace n ON n.oid = p.pronamespace
+		JOIN pg_language l ON l.oid = p.prolang
+		WHERE `+ownSchemas+` AND p.prosecdef
+		ORDER BY 1`)
+	if err != nil {
+		t.Fatal(err)
+	}
+	type definerRow struct {
+		key, source, returns string
+		returnsSet           bool
+		language, volatility string
+		config               []string
+		ownedByOrgsOwner     bool
+		executors            []string
+	}
+	definers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (definerRow, error) {
+		var d definerRow
+		err := row.Scan(&d.key, &d.source, &d.returns, &d.returnsSet, &d.language, &d.volatility,
+			&d.config, &d.ownedByOrgsOwner, &d.executors)
+		return d, err
+	})
+	if err != nil {
+		t.Fatal(err)
+	}
+	seenDefiners := map[string]bool{}
+	for _, d := range definers {
+		seenDefiners[d.key] = true
+		want, reviewed := lists.definers[d.key]
+		if !reviewed {
+			leaks = append(leaks, fmt.Sprintf("function %s is SECURITY DEFINER, so it runs as its owner, bypassing row-level security; "+
+				"make it SECURITY INVOKER or review it into reviewedDefiners", d.key))
+			continue
+		}
+		var diffs []string
+		if d.source != want.source {
+			diffs = append(diffs, fmt.Sprintf("body %q, reviewed %q", d.source, want.source))
+		}
+		if d.returns != want.returns || d.returnsSet {
+			diffs = append(diffs, fmt.Sprintf("returns %s (set: %v), reviewed %s", d.returns, d.returnsSet, want.returns))
+		}
+		if d.language != "sql" || d.volatility != "s" {
+			diffs = append(diffs, fmt.Sprintf("language %s, volatility %s; want sql, STABLE", d.language, d.volatility))
+		}
+		if len(d.config) != 1 || d.config[0] != pinnedSearchPath {
+			diffs = append(diffs, fmt.Sprintf("settings %q; want exactly %q", d.config, pinnedSearchPath))
+		}
+		if !d.ownedByOrgsOwner {
+			diffs = append(diffs, "owner is not the owner of public.orgs")
+		}
+		if len(d.executors) != 1 || d.executors[0] != appRole {
+			diffs = append(diffs, fmt.Sprintf("EXECUTE granted to %q; want only %s", d.executors, appRole))
+		}
+		for _, diff := range diffs {
+			leaks = append(leaks, fmt.Sprintf("SECURITY DEFINER function %s differs from its review: %s", d.key, diff))
+		}
+	}
+	for key := range lists.definers {
+		if !seenDefiners[key] {
+			leaks = append(leaks, fmt.Sprintf("reviewedDefiners lists %s, which does not exist or is not SECURITY DEFINER; remove it", key))
+		}
 	}
 
 	for _, fn := range collect(`
```

Create `src/server/internal/org/slug.go`:

```go
package org

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Errors about an organisation's address.
var (
	// ErrInvalidSlug reports a slug ValidSlug refuses.
	ErrInvalidSlug = errors.New("invalid organisation address")
	// ErrSlugTaken reports a slug another organisation has.
	ErrSlugTaken = errors.New("another organisation has this address")
)

// reservedSlugs are subdomains Vein may need for itself.
var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "app": true, "assets": true, "auth": true, "docs": true,
	"help": true, "line": true, "mail": true, "static": true, "status": true, "support": true, "www": true,
}

// ValidSlug reports whether s can be an organisation's subdomain: 3 to 40
// lower-case ASCII letters, digits and hyphens, starting with a letter and
// ending with a letter or digit, with no "--", and not reserved. Migration
// 0006 checks the same, apart from the reserved slugs.
func ValidSlug(s string) bool {
	if len(s) < 3 || len(s) > 40 || reservedSlugs[s] {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z':
		case '0' <= c && c <= '9', c == '-':
			if i == 0 {
				return false
			}
			if c == '-' && (i == len(s)-1 || s[i+1] == '-') {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// IDBySlug returns the ID of the organisation whose slug is slug. It is the
// one read that crosses organisations, through the reviewed SECURITY DEFINER
// function org_by_slug, and it learns nothing else about the organisation:
// read the rest in a transaction scoped to the ID. A slug no organisation
// has, and one ValidSlug refuses, return an error wrapping db.ErrNotFound;
// a refused slug never reaches the database.
func IDBySlug(ctx context.Context, pool *db.AppPool, slug string) (string, error) {
	if !ValidSlug(slug) {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	var id *string
	if err := pool.QueryRow(ctx, "SELECT public.org_by_slug($1)::text", slug).Scan(&id); err != nil {
		return "", fmt.Errorf("find organisation by address: %w", err)
	}
	if id == nil {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	return *id, nil
}

// Get returns the organisation tx is scoped to, with its root unit. Without
// one, it returns an error wrapping db.ErrNotFound.
func Get(ctx context.Context, tx pgx.Tx) (Org, error) {
	var o Org
	err := tx.QueryRow(ctx, `
		SELECT o.id::text, o.name, coalesce(o.slug, ''), o.time_zone, u.id::text
		FROM orgs o JOIN units u ON u.org_id = o.id AND u.parent_id IS NULL
		WHERE o.id = current_org_id()`,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.TimeZone, &o.RootUnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Org{}, fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	if err != nil {
		return Org{}, fmt.Errorf("get organisation: %w", err)
	}
	return o, nil
}
```

Change `src/server/internal/org/store.go`: `Org` gains `Slug`; `Create`
needs a slug and `CreateOrg` keeps working without one; both run `Insert`,
which writes in a savepoint and maps every refusal:

```diff
--- a/src/server/internal/org/store.go
+++ b/src/server/internal/org/store.go
@@ -13,8 +13,11 @@ import (
 
 // Org is a tenant: one hospital, or a group of hospitals.
 type Org struct {
-	ID         string
-	Name       string
+	ID   string
+	Name string
+	// Slug is the organisation's subdomain, such as wattana in
+	// wattana.vein.example, or empty for an organisation without an address.
+	Slug       string
 	TimeZone   string
 	RootUnitID string
 }
@@ -43,36 +46,110 @@ const unitColumns = "id::text, COALESCE(parent_id::text, ''), name, is_trading_b
 // byte, one that is not valid UTF-8, or one longer than MaxNameLength once
 // trimmed returns an error wrapping ErrInvalidName.
 func CreateOrg(ctx context.Context, pool *db.AppPool, name string) (Org, error) {
-	name, err := names.Clean(name)
-	if err != nil {
+	return create(ctx, pool, NewOrg{Name: name}, false)
+}
+
+// NewOrg is the input to Create and Insert.
+type NewOrg struct {
+	Name string
+	// Slug is the organisation's subdomain (see ValidSlug); Create requires
+	// one, and Insert stores none if it is empty.
+	Slug string
+}
+
+// Create creates an organisation with its address and its root unit, as
+// CreateOrg does, in one transaction of its own. A slug ValidSlug refuses
+// returns an error wrapping ErrInvalidSlug, and one another organisation has,
+// one wrapping ErrSlugTaken.
+func Create(ctx context.Context, pool *db.AppPool, in NewOrg) (Org, error) {
+	return create(ctx, pool, in, true)
+}
+
+func create(ctx context.Context, pool *db.AppPool, in NewOrg, needSlug bool) (Org, error) {
+	// Every refusal that needs no database comes before the database is
+	// reached.
+	if _, err := names.Clean(in.Name); err != nil {
 		return Org{}, fmt.Errorf("create organisation: %w", err)
 	}
+	if needSlug && !ValidSlug(in.Slug) {
+		return Org{}, fmt.Errorf("create organisation: %w", ErrInvalidSlug)
+	}
 	// The ID comes first: InOrg scopes the transaction to it, and the orgs
 	// policy accepts only the row whose ID is the transaction's organisation.
 	var id string
 	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
 		return Org{}, fmt.Errorf("create organisation: generate ID: %w", err)
 	}
-	o := Org{ID: id, Name: name}
-	err = db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
-		if err := tx.QueryRow(ctx,
-			"INSERT INTO orgs (id, name) VALUES ($1, $2) RETURNING time_zone", id, name,
-		).Scan(&o.TimeZone); err != nil {
-			return fmt.Errorf("insert organisation: %w", err)
+	var o Org
+	err := db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
+		var err error
+		o, err = Insert(ctx, tx, in)
+		return err
+	})
+	if err != nil {
+		return Org{}, fmt.Errorf("create organisation: %w", err)
+	}
+	return o, nil
+}
+
+// Insert creates the organisation tx is scoped to, with its root unit, and
+// returns it. Its ID is the one db.InOrg scoped tx to. The name is cleaned as
+// CreateOrg cleans it. An empty slug stores none; any other is checked as
+// Create checks it. A refusal returns the package's error, never the
+// database's: ErrEmptyName, ErrInvalidName, ErrInvalidSlug, ErrSlugTaken, or
+// one wrapping db.ErrNotFound when no organisation scopes tx. Insert writes
+// in a savepoint, so a refusal leaves tx usable.
+func Insert(ctx context.Context, tx pgx.Tx, in NewOrg) (Org, error) {
+	name, err := names.Clean(in.Name)
+	if err != nil {
+		return Org{}, fmt.Errorf("insert organisation: %w", err)
+	}
+	if in.Slug != "" && !ValidSlug(in.Slug) {
+		return Org{}, fmt.Errorf("insert organisation: %w", ErrInvalidSlug)
+	}
+	o := Org{Name: name, Slug: in.Slug}
+	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
+		err := sp.QueryRow(ctx,
+			"INSERT INTO orgs (id, name, slug) SELECT current_org_id(), $1, NULLIF($2, '') WHERE current_org_id() IS NOT NULL RETURNING id::text, time_zone",
+			name, in.Slug,
+		).Scan(&o.ID, &o.TimeZone)
+		if errors.Is(err, pgx.ErrNoRows) {
+			return fmt.Errorf("organisation: %w", db.ErrNotFound)
 		}
-		if err := tx.QueryRow(ctx,
+		if err != nil {
+			return orgWriteError(err)
+		}
+		if err := sp.QueryRow(ctx,
 			"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id::text", name,
 		).Scan(&o.RootUnitID); err != nil {
-			return fmt.Errorf("insert root unit: %w", err)
+			return orgWriteError(err)
 		}
 		return nil
 	})
 	if err != nil {
-		return Org{}, fmt.Errorf("create organisation: %w", err)
+		return Org{}, fmt.Errorf("insert organisation: %w", err)
 	}
 	return o, nil
 }
 
+// orgWriteError returns the package's error for a write to orgs or units that
+// one of their constraints refused, and err itself for any other failure,
+// which callers log and never show. It does not pass the database's error on,
+// because its detail repeats the row's values.
+func orgWriteError(err error) error {
+	switch {
+	case db.ConstraintViolated(err, "orgs_slug_unique"):
+		return ErrSlugTaken
+	case db.ConstraintViolated(err, "orgs_slug_format"):
+		return ErrInvalidSlug
+	case db.ConstraintViolated(err, "orgs_name_check"), db.ConstraintViolated(err, "units_name_check"):
+		return ErrEmptyName
+	case db.ConstraintViolated(err, "orgs_name_length"), db.ConstraintViolated(err, "units_name_length"):
+		return ErrInvalidName
+	}
+	return err
+}
+
 // GetUnit returns a unit of the organisation tx is scoped to. A unit of
 // another organisation, an unknown ID and an ID that is not a UUID all return
 // an error wrapping db.ErrNotFound.
```

Run: `go test ./internal/org/ ./internal/db/ -v -run 'TestValidSlug|TestAC58IDBySlug|TestCreateMapsEveryRefusal|TestGetReturns|TestAC58TenantGuard|TestAC58EveryTable|TestEmbeddedMigrations'`
Expected: PASS. Every earlier `org` test still passes, since `CreateOrg`
behaves as before for every name it accepted.

- [ ] **Step 3: Update the README's rules 1, 2, 6, 7 and 10**

Docs only, checked by reading against the code above:

```diff
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -179,12 +179,15 @@ rules; where the code departs from one, the rule names the exception.
    sequence: every organisation would share the sequence, and its gaps
    would show each the others' inserts. `db.CheckID` takes only UUIDs. In
    `orgs` itself, `id` plays the part of `org_id`, and has no default:
-   `CreateOrg` sets it.
+   `org.Insert` sets it to `current_org_id()`.
 2. Every primary key, unique constraint and unique index starts with
    `org_id`, every exclusion constraint compares `org_id WITH =`, and an
    entity's primary key is `(org_id, id)`. A key on `id` alone would tell
    one organisation, through a duplicate-key error, that another has that
-   ID.
+   ID. An exception needs a review and an entry in the guard's
+   `reviewedKeys`; the only one is `orgs_slug_unique`, because a slug is a
+   public address, unique across organisations, that only an operator
+   sets.
 3. Every other foreign key is composite with `org_id`, and named, such as
    `CONSTRAINT units_parent_fk FOREIGN KEY (org_id, parent_id) REFERENCES units (org_id, id)`,
    so a row reaches only rows of its own organisation.
@@ -204,8 +207,17 @@ rules; where the code departs from one, the rule names the exception.
    `vein`, the role that runs the migrations, creates in schema `public`.
    It never holds `TRUNCATE`, `REFERENCES`, `TRIGGER` or, from PostgreSQL
    17, `MAINTAIN`, which row-level security does not restrict.
-6. No function is `SECURITY DEFINER`, and every view has
-   `security_invoker`; otherwise it reads tables as its owner. A trigger
+6. No function is `SECURITY DEFINER` unless it is reviewed into the
+   guard's `reviewedDefiners`, because such a function runs as its owner,
+   whom row-level security does not restrict. A reviewed one is
+   `LANGUAGE sql STABLE`, sets `search_path = pg_catalog, pg_temp`, names
+   every table with its schema, is owned by the owner of `orgs`, is
+   executable by `vein_app` alone (`REVOKE ALL … FROM PUBLIC`, then
+   `GRANT EXECUTE … TO vein_app`), and returns no more than its purpose
+   needs; the guard pins its body and all of these. The only one is
+   `org_by_slug` (migration 0006), which finds the organisation for a
+   subdomain before anyone signs in and returns only its ID. Every view
+   has `security_invoker`; otherwise it reads tables as its owner. A trigger
    function names each table it reads, and `public.current_org_id()`, with
    their schema, so that nothing earlier in the session's `search_path`,
    such as a temporary table, stands in for them, and sets
@@ -227,7 +239,8 @@ permissive policy; on a table on which `vein_app`, or any role it is a
 member of, holds `TRUNCATE`, `REFERENCES` or `TRIGGER`; on a unique index,
 primary key or foreign key of a tenant table that does not lead with, or
 carry, `org_id` (rules 2 and 3), unless listed in `reviewedKeys`; on a
-rewrite rule on any table; on a `SECURITY DEFINER` function; on a trigger
+rewrite rule on any table; on a `SECURITY DEFINER` function missing from
+`reviewedDefiners` or differing from its entry; on a trigger
 function that does not set `search_path = pg_catalog, pg_temp`; on a view,
 materialized view or foreign table missing from `reviewedRelations`; on a
 listed view without `security_invoker`; and on a list entry naming
@@ -273,8 +286,10 @@ statement that cannot run in a transaction block, such as
    declared `WITH HOLD`, whose rows may be another organisation's. Never
    declare one. Never set `org_id`, or compare it with an ID of your
    own: the default fills it and the policy filters it. The exception is
-   `orgs.id`: `CreateOrg` sets it, and `org.lockOrg` writes it back
-   unchanged to lock the organisation's row.
+   `orgs.id`: `org.Insert` sets it to `current_org_id()`, and
+   `org.lockOrg` writes it back unchanged to lock the organisation's row.
+   The one read across organisations is `org.IDBySlug`, through the
+   reviewed `org_by_slug` (rule 6), outside `InOrg`.
 8. Check every ID with `db.CheckID` before any query. A malformed or nil
    UUID then returns `db.ErrNotFound` without reaching PostgreSQL, whose
    failed cast would abort the caller's transaction.
@@ -285,8 +300,8 @@ statement that cannot run in a transaction block, such as
     inside `db.InSavepoint`, so a refusal undoes only that write and the
     transaction stays usable. Only `org.lockOrg` writes outside one, so
     that a refused write, which rolls back only its savepoint, does not
-    release the organisation's lock; `CreateOrg` runs a transaction of its
-    own. A deferred constraint trigger (rule 6) runs at `COMMIT`, outside
+    release the organisation's lock; `org.Create` and `CreateOrg` run a
+    transaction of their own, in which `org.Insert` writes in a savepoint. A deferred constraint trigger (rule 6) runs at `COMMIT`, outside
     every savepoint, so its refusal fails the whole transaction; `db.InOrg`
     returns it wrapped, and `db.ConstraintViolated` still matches it. No
     store sees that refusal, so the caller of `db.InOrg` maps it, with
@@ -298,15 +313,14 @@ statement that cannot run in a transaction block, such as
     Map every refusal a store expects to the package's own error with
     `db.ConstraintViolated`, which matches the constraint's name, so name
     every constraint a store reads, and give a trigger's `RAISE` a
-    `CONSTRAINT`. An unmapped refusal is a bug, with two exceptions:
-    `CreateOrg` maps none, and passes its inserts' errors on, wrapped; and
-    a serialization failure (SQLSTATE 40001), such as `lockOrg` meets at
+    `CONSTRAINT`. An unmapped refusal is a bug, with one exception: a
+    serialization failure (SQLSTATE 40001), such as `lockOrg` meets at
     repeatable read or serializable once another transaction has committed
     an edit to the organisation since the snapshot, or a deadlock (SQLSTATE
     40P01), such as a transaction re-scoped to another organisation
     part-way may meet, is passed on, so that the caller can retry the
     transaction, as `MoveUnit` documents for both. Every error a store or
-    `db.InOrg` returns unmapped, from `CreateOrg`, `lockOrg`, a read,
+    `db.InOrg` returns unmapped, from `lockOrg`, a read,
     `db.InSavepoint`, a mapper's last arm or `InOrg`'s commit, where a
     deferred trigger's refusal surfaces, may carry the row's values: log
     it, and never show it to a client.
```

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`
Expected: no output from `gofmt` or `go vet`; every package `ok`.

```bash
git add internal README.md
git commit -m "feat(org): address organisations by subdomain through the reviewed org_by_slug"
```

---

### Task 5: Hash passwords and one-time codes (AC-09)

The pure part of sign-in: argon2id hashing in the PHC string format, the
password rules, one-time codes people can type, and session tokens. No
database yet.

- **Hashing:** argon2id with OWASP's parameters (19 MiB, two passes, one
  thread). The parameters travel in each hash, so they can be raised later
  without invalidating stored hashes. `Waste` spends a hash's time on a
  sign-in whose staff ID names no one.
- **Passwords:** NIST SP 800-63B: 8 to 128 characters, not the staff ID, no
  composition rules.
- **Codes:** 10 symbols of Crockford's base 32 (50 random bits), shown as
  `7KQ2M-X9RTA`, read in any case, with or without the hyphen and spaces,
  and with I, L and O read as 1, 1 and 0.
- **Tokens:** 32 random bytes, base64url, in the cookie; the database keeps
  only their SHA-256.

**Files:**
- Create: `src/server/internal/auth/hash.go`, `src/server/internal/auth/secrets.go`
- Modify: `src/server/go.mod`, `src/server/go.sum`
- Test: `src/server/internal/auth/hash_test.go`, `src/server/internal/auth/secrets_test.go`

- [ ] **Step 1: Add the dependency**

Run: `go get golang.org/x/crypto@v0.55.0`

It also raises `golang.org/x/sync` and `golang.org/x/text`, which pgx
already uses. Expected `go.mod`:

```diff
--- a/src/server/go.mod
+++ b/src/server/go.mod
@@ -4,12 +4,16 @@ go 1.25.0
 
 toolchain go1.25.14
 
-require github.com/jackc/pgx/v5 v5.11.0
+require (
+	github.com/jackc/pgx/v5 v5.11.0
+	golang.org/x/crypto v0.55.0
+)
 
 require (
 	github.com/jackc/pgpassfile v1.0.0 // indirect
 	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
 	github.com/jackc/puddle/v2 v2.2.2 // indirect
-	golang.org/x/sync v0.17.0 // indirect
-	golang.org/x/text v0.29.0 // indirect
+	golang.org/x/sync v0.22.0 // indirect
+	golang.org/x/sys v0.47.0 // indirect
+	golang.org/x/text v0.41.0 // indirect
 )
```

- [ ] **Step 2: Write the failing tests**

Create `src/server/internal/auth/hash_test.go`. `fastHasher` keeps the
tests quick; `Verify` reads the parameters from the hash, so a hash made
with them is checked by `DefaultHasher` too:

```go
package auth_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
)

// fastHasher keeps the tests quick; the parameters travel in each hash.
var fastHasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

func TestHasherHashesAndVerifies(t *testing.T) {
	encoded, err := fastHasher.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\$argon2id\$v=19\$m=64,t=1,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`).MatchString(encoded) {
		t.Errorf("Hash = %q, want a PHC argon2id string", encoded)
	}
	if strings.Contains(encoded, "correct horse") {
		t.Error("the hash contains the secret")
	}
	again, _ := fastHasher.Hash("correct horse")
	if again == encoded {
		t.Error("two hashes of one secret are equal; want a new salt each time")
	}
	for _, tt := range []struct {
		secret string
		want   bool
	}{{"correct horse", true}, {"correct horse ", false}, {"Correct horse", false}, {"", false}} {
		ok, err := auth.DefaultHasher.Verify(tt.secret, encoded) // the hash's own parameters apply
		if err != nil || ok != tt.want {
			t.Errorf("Verify(%q) = %v, %v; want %v", tt.secret, ok, err, tt.want)
		}
	}
}

func TestVerifyRefusesAHashItCannotRead(t *testing.T) {
	encoded, _ := fastHasher.Hash("secret")
	for _, bad := range []string{
		"",
		"plain",
		strings.Replace(encoded, "argon2id", "argon2i", 1),
		strings.Replace(encoded, "v=19", "v=16", 1),
		strings.Replace(encoded, "m=64", "m=0", 1),
		strings.Replace(encoded, "t=1", "t=99", 1),
		encoded[:strings.LastIndex(encoded, "$")] + "$!!",
	} {
		if ok, err := fastHasher.Verify("secret", bad); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v; want false and an error", bad, ok, err)
		}
	}
}
```

Create `src/server/internal/auth/secrets_test.go`:

```go
package auth_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
)

func TestCheckPassword(t *testing.T) {
	tests := []struct {
		name, password string
		want           error
	}{
		{"eight characters", "abcdefgh", nil},
		{"eight Thai characters", "รหัสผ่านดีๆ", nil},
		{"seven characters", "abcdefg", auth.ErrPasswordTooShort},
		{"128 characters", strings.Repeat("a", 128), nil},
		{"129 characters", strings.Repeat("a", 129), auth.ErrPasswordTooLong},
		{"the staff ID in another case", "n0001abc", auth.ErrPasswordIsStaffID},
		{"a NUL byte", "abcdefg\x00h", auth.ErrPasswordInvalid},
		{"invalid UTF-8", "abcdefg\xff", auth.ErrPasswordInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := auth.CheckPassword(tt.password, "N0001ABC"); !errors.Is(err, tt.want) {
				t.Errorf("CheckPassword = %v, want %v", err, tt.want)
			}
		})
	}
}

// AC-09: an invited person signs in the first time with a one-time code.
func TestAC09OneTimeCodes(t *testing.T) {
	t.Run("AC-09/a code is two groups of five symbols that are easy to read", func(t *testing.T) {
		seen := map[string]bool{}
		for range 200 {
			code, err := auth.NewCode()
			if err != nil {
				t.Fatal(err)
			}
			if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$`).MatchString(code) {
				t.Fatalf("NewCode = %q, want XXXXX-XXXXX in Crockford base 32", code)
			}
			if seen[code] {
				t.Fatalf("NewCode repeated %q", code)
			}
			seen[code] = true
		}
	})
	t.Run("AC-09/a code is read however it is typed", func(t *testing.T) {
		for _, typed := range []string{"7KQ2M-X9RTA", "7kq2mx9rta", " 7KQ2M X9RTA ", "7kq2m - x9rta"} {
			if got, ok := auth.NormalizeCode(typed); !ok || got != "7KQ2MX9RTA" {
				t.Errorf("NormalizeCode(%q) = %q, %v; want 7KQ2MX9RTA", typed, got, ok)
			}
		}
		if got, ok := auth.NormalizeCode("IL0O0-00000"); !ok || got != "1100000000" {
			t.Errorf("NormalizeCode reads I, L, O as %q, %v; want 1100000000", got, ok)
		}
	})
	t.Run("AC-09/anything else is not a code", func(t *testing.T) {
		for _, typed := range []string{"", "7KQ2M", "7KQ2M-X9RTAA", "7KQ2M-X9RTU", "๗KQ2M-X9RTA"} {
			if _, ok := auth.NormalizeCode(typed); ok {
				t.Errorf("NormalizeCode(%q) accepted it", typed)
			}
		}
	})
}

func TestTokens(t *testing.T) {
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 || len(hash) != 32 {
		t.Fatalf("NewToken = %d characters, %d-byte hash; want 43 and 32", len(token), len(hash))
	}
	got, ok := auth.TokenHash(token)
	if !ok || string(got) != string(hash) {
		t.Errorf("TokenHash(token) = %x, %v; want %x", got, ok, hash)
	}
	for _, junk := range []string{"", token[:42], token + "A", strings.Repeat("!", 43)} {
		if _, ok := auth.TokenHash(junk); ok {
			t.Errorf("TokenHash(%q) accepted it", junk)
		}
	}
}
```

Run: `go test ./internal/auth/`
Expected: FAIL to compile: `no non-test Go files` in `internal/auth`.

- [ ] **Step 3: Write the implementation**

Create `src/server/internal/auth/hash.go`:

```go
// Package auth signs people in: the secrets they type, the one-time codes
// that invite them (AC-09), and the sessions that keep them signed in.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Hasher hashes the secrets people type, passwords and one-time codes, with
// argon2id, and checks them. Its parameters go into every hash it makes, so
// Verify checks a hash made with other parameters too, and the parameters can
// be raised later without invalidating stored hashes.
type Hasher struct {
	Memory  uint32 // KiB
	Time    uint32 // passes
	Threads uint8
}

// DefaultHasher has the parameters OWASP's Password Storage Cheat Sheet gives
// for argon2id: 19 MiB of memory, two passes, one thread.
var DefaultHasher = Hasher{Memory: 19 * 1024, Time: 2, Threads: 1}

const (
	saltLen = 16
	keyLen  = 32
)

// errMalformedHash reports a stored hash Verify cannot read.
var errMalformedHash = errors.New("malformed argon2id hash")

var b64 = base64.RawStdEncoding

// Hash returns secret hashed with a new random salt, in the PHC string format
// $argon2id$v=19$m=<memory>,t=<time>,p=<threads>$<salt>$<key>.
func (h Hasher) Hash(secret string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("hash: salt: %w", err)
	}
	key := argon2.IDKey([]byte(secret), salt, h.Time, h.Memory, h.Threads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.Memory, h.Time, h.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify reports whether secret is the one encoded hashes, using the
// parameters encoded names. It compares in constant time. An encoded hash it
// cannot read returns an error, never true.
func (h Hasher) Verify(secret, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil ||
		memory == 0 || time == 0 || threads == 0 || memory > 1<<20 || time > 16 {
		return false, errMalformedHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false, errMalformedHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) < 16 {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(secret), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// Waste spends about the time Verify takes, for a sign-in whose staff ID
// names no one, so its answer comes no sooner than a wrong password's.
func (h Hasher) Waste(secret string) {
	_ = argon2.IDKey([]byte(secret), make([]byte, saltLen), h.Time, h.Memory, h.Threads, keyLen)
}
```

Create `src/server/internal/auth/secrets.go`:

```go
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Password rules (NIST SP 800-63B): long enough, not absurdly long, and not
// the staff ID. No rule on which characters to use.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

// Errors returned by CheckPassword.
var (
	ErrPasswordTooShort  = errors.New("password is too short")
	ErrPasswordTooLong   = errors.New("password is too long")
	ErrPasswordInvalid   = errors.New("password is not valid text")
	ErrPasswordIsStaffID = errors.New("password is the staff ID")
)

// CheckPassword returns nil if password may be a password for the person with
// staffID: valid UTF-8 without a NUL byte, MinPasswordLength to
// MaxPasswordLength characters, and not the staff ID in any case. Its errors
// never quote the password.
func CheckPassword(password, staffID string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case !utf8.ValidString(password) || strings.IndexByte(password, 0) >= 0:
		return ErrPasswordInvalid
	case n < MinPasswordLength:
		return ErrPasswordTooShort
	case n > MaxPasswordLength:
		return ErrPasswordTooLong
	case strings.EqualFold(password, staffID):
		return ErrPasswordIsStaffID
	}
	return nil
}

// codeAlphabet is Crockford's base 32: digits and capitals without I, L, O
// and U, which are easy to misread.
const codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// CodeLength is the number of symbols in a one-time code: 50 random bits.
const CodeLength = 10

// NewCode returns a new one-time code, written as two groups of five symbols
// joined by a hyphen, such as 7KQ2M-X9RTA.
func NewCode() (string, error) {
	b := make([]byte, CodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("new code: %w", err)
	}
	var sb strings.Builder
	for i, v := range b {
		if i == CodeLength/2 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[v&31]) // 256 is a multiple of 32, so no bias
	}
	return sb.String(), nil
}

// NormalizeCode returns the code typed as input in the form NewCode's hash
// was made from: upper case, without spaces or hyphens, with I and L read as
// 1 and O as 0. It reports false if what is left is not CodeLength symbols of
// the alphabet.
func NormalizeCode(input string) (string, bool) {
	var sb strings.Builder
	for _, r := range strings.ToUpper(input) {
		switch r {
		case ' ', '-':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if r > 127 || !strings.ContainsRune(codeAlphabet, r) {
			return "", false
		}
		sb.WriteRune(r)
	}
	if sb.Len() != CodeLength {
		return "", false
	}
	return sb.String(), true
}

// tokenBytes is the number of random bytes in a session token.
const tokenBytes = 32

var tokenEncoding = base64.RawURLEncoding

// NewToken returns a new random session token, for the cookie, and its hash,
// which is all the database stores.
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("new token: %w", err)
	}
	token = tokenEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

// TokenHash returns the hash NewToken gave token, and false if token is not
// one NewToken can make, so junk never reaches the database.
func TokenHash(token string) ([]byte, bool) {
	if len(token) != tokenEncoding.EncodedLen(tokenBytes) {
		return nil, false
	}
	if _, err := tokenEncoding.DecodeString(token); err != nil {
		return nil, false
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], true
}
```

Run: `go test -race ./internal/auth/ -v`
Expected: PASS for `TestHasherHashesAndVerifies`,
`TestVerifyRefusesAHashItCannotRead`, `TestCheckPassword`,
`TestAC09OneTimeCodes` and its `AC-09/…` subtests, and `TestTokens`.

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add go.mod go.sum internal/auth
git commit -m "feat(auth): argon2id hashing, password rules, one-time codes and session tokens"
```

---

### Task 6: Store credentials and sessions (AC-09, AC-58)

The store behind sign-in, in two tenant tables. Every function takes the
`pgx.Tx` of a transaction `db.InOrg` scoped to the organisation the host
names (A1), so sign-in needs no read across organisations:
- **`Invite`** gives a person a new one-time code, replacing any earlier
  one and clearing a lock.
- **`SignInWithCode`** uses the code up, clears the password, ends the
  person's other sessions and starts a session with no password set: the
  person must then set one (AC-09).
- **`SignIn`** signs in with a password.
- **`SetPassword`** needs the current password once one is set.
- **`Lookup`** returns the principal of a live session; **`SignOut`** ends
  one.

A refused sign-in counts a failed attempt in the caller's transaction, so
the caller commits even when sign-in fails; the HTTP layer (Task 10) does.
Ten failures lock sign-in for 15 minutes. Every refusal reads the same,
whatever was wrong, and takes a hash's time.

**Files:**
- Create: `src/server/internal/db/migrations/0007_auth.sql`,
  `src/server/internal/auth/store.go`
- Modify: `src/server/internal/db/migration_pins_test.go`
- Test: `src/server/internal/auth/store_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/auth/store_test.go`. `attempt` commits whatever
the result, as the HTTP layer will, so the failure count is real:

```go
package auth_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

var t0 = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// fixture is one organisation with one person in it.
type fixture struct {
	pool    *db.AppPool
	org     org.Org
	person  people.Person
	staffID string
}

func newFixture(t *testing.T, pool *db.AppPool, staffID string) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: "auth-" + randomHex(t, 6)})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, staffID: staffID}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		f.person, err = people.Create(ctx, tx, people.NewPerson{
			StaffID: staffID, Name: "Ann", TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID,
		})
		return err
	})
	return f
}

// invite commits a new code for the fixture's person and returns it.
func (f fixture) invite(t *testing.T, now time.Time) string {
	t.Helper()
	var code string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, fastHasher, f.person.ID, now)
		return err
	})
	return code
}

// attempt runs sign-in in a transaction it commits whatever the result, as
// the HTTP layer does, so failed attempts are counted.
func (f fixture) attempt(t *testing.T, signIn func(ctx context.Context, tx pgx.Tx) (auth.Session, error)) (auth.Session, error) {
	t.Helper()
	var s auth.Session
	var result error
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		s, result = signIn(context.Background(), tx)
		return nil
	})
	return s, result
}

func (f fixture) withCode(t *testing.T, code string, now time.Time) (auth.Session, error) {
	t.Helper()
	return f.attempt(t, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
		return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, now)
	})
}

func (f fixture) withPassword(t *testing.T, password string, now time.Time) (auth.Session, error) {
	t.Helper()
	return f.attempt(t, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
		return auth.SignIn(ctx, tx, fastHasher, f.staffID, password, now)
	})
}

func (f fixture) lookup(t *testing.T, token string, now time.Time) (auth.Principal, error) {
	t.Helper()
	var p auth.Principal
	err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = auth.Lookup(context.Background(), tx, token, now)
		return err
	})
	return p, err
}

func (f fixture) setPassword(t *testing.T, p auth.Principal, current, password string) error {
	t.Helper()
	// Committed if it succeeds, rolled back if it is refused.
	return db.InOrg(context.Background(), f.pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.SetPassword(context.Background(), tx, fastHasher, p, current, password)
	})
}

// AC-09: an invited person signs in with their staff ID and one-time code,
// then sets a password.
func TestAC09FirstSignIn(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-09/the code signs the person in once, with no password yet", func(t *testing.T) {
		f := newFixture(t, pool, "N0001")
		code := f.invite(t, t0)
		s, err := f.withCode(t, code, t0.Add(time.Hour))
		if err != nil {
			t.Fatalf("SignInWithCode: %v", err)
		}
		p, err := f.lookup(t, s.Token, t0.Add(time.Hour))
		if err != nil || p.PersonID != f.person.ID || p.PasswordSet {
			t.Fatalf("Lookup = %+v, %v; want the person, with no password set", p, err)
		}
		if _, err := f.withCode(t, code, t0.Add(2*time.Hour)); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("second use of the code = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/the code is typed in any case and grouping", func(t *testing.T) {
		f := newFixture(t, pool, "N0002")
		code := f.invite(t, t0)
		if _, err := f.withCode(t, " "+lower(code[:5])+" "+code[6:], t0); err != nil {
			t.Errorf("SignInWithCode with the code retyped = %v, want a session", err)
		}
	})

	t.Run("AC-09/the code no longer works after 72 hours", func(t *testing.T) {
		f := newFixture(t, pool, "N0003")
		code := f.invite(t, t0)
		if _, err := f.withCode(t, code, t0.Add(auth.CodeLifetime)); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("SignInWithCode at exactly 72 hours = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/then the person sets a password and signs in with it", func(t *testing.T) {
		f := newFixture(t, pool, "N0004")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.lookup(t, s.Token, t0)
		if err := f.setPassword(t, p, "", "short"); !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Errorf("SetPassword(short) = %v, want ErrPasswordTooShort", err)
		}
		if err := f.setPassword(t, p, "", "N0004"+"xyz"); err != nil {
			t.Fatalf("SetPassword = %v", err)
		}
		if p, _ := f.lookup(t, s.Token, t0); !p.PasswordSet {
			t.Error("Lookup after SetPassword: PasswordSet = false")
		}
		if _, err := f.withPassword(t, "N0004xyz", t0); err != nil {
			t.Errorf("SignIn with the new password = %v", err)
		}
		if _, err := f.withPassword(t, "N0004xyZ", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("SignIn with a wrong password = %v, want ErrInvalidCredentials", err)
		}
		if err := f.setPassword(t, p, "wrong current", "another-password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("changing the password without the current one = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/a new invite resets the password and ends every session", func(t *testing.T) {
		f := newFixture(t, pool, "N0005")
		s, _ := f.withCode(t, f.invite(t, t0), t0)
		p, _ := f.lookup(t, s.Token, t0)
		if err := f.setPassword(t, p, "", "first-password"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.withCode(t, f.invite(t, t0), t0); err != nil {
			t.Fatal(err)
		}
		if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("the old session after a new code = %v, want ErrNoSession", err)
		}
		if _, err := f.withPassword(t, "first-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("the old password after a new code = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/ten wrong secrets lock sign-in for 15 minutes", func(t *testing.T) {
		f := newFixture(t, pool, "N0006")
		code := f.invite(t, t0)
		for i := range auth.MaxFailedAttempts {
			if _, err := f.withCode(t, "00000-00000", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong code %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		_, err := f.withCode(t, code, t0.Add(time.Minute))
		var locked *auth.LockedError
		if !errors.As(err, &locked) || !locked.Until.Equal(t0.Add(auth.LockoutDuration)) {
			t.Fatalf("the right code while locked = %v, want a LockedError until %v", err, t0.Add(auth.LockoutDuration))
		}
		if _, err := f.withCode(t, code, t0.Add(auth.LockoutDuration)); err != nil {
			t.Errorf("the right code once the lock ends = %v, want a session", err)
		}
	})

	t.Run("AC-09/an unknown staff ID, an inactive person and no invite read alike", func(t *testing.T) {
		f := newFixture(t, pool, "N0007")
		code := f.invite(t, t0)
		unknown := f
		unknown.staffID = "N9999"
		if _, err := unknown.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("unknown staff ID = %v, want ErrInvalidCredentials", err)
		}
		uninvited := newFixture(t, pool, "N0008")
		if _, err := uninvited.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("a person never invited = %v, want ErrInvalidCredentials", err)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "UPDATE persons SET active = false WHERE id = $1", f.person.ID)
			return err
		})
		if _, err := f.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("an inactive person = %v, want ErrInvalidCredentials", err)
		}
		var inviteErr error
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, _, inviteErr = auth.Invite(context.Background(), tx, fastHasher, f.person.ID, t0)
			return nil
		})
		if !errors.Is(inviteErr, auth.ErrInactive) {
			t.Errorf("inviting an inactive person = %v, want ErrInactive", inviteErr)
		}
	})
}

func TestSessions(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, "N0001")
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.lookup(t, s.Token, t0.Add(auth.SessionLifetime-time.Second)); err != nil {
		t.Errorf("Lookup just before the session ends = %v", err)
	}
	if _, err := f.lookup(t, s.Token, t0.Add(auth.SessionLifetime)); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup when the session ends = %v, want ErrNoSession", err)
	}
	if _, err := f.lookup(t, "not a token", t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup of junk = %v, want ErrNoSession", err)
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.SignOut(context.Background(), tx, s.ID)
	})
	if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after sign-out = %v, want ErrNoSession", err)
	}
}

// AC-58: sessions and credentials belong to one organisation. The same staff
// ID in two organisations is two people, and a session of one is no session
// in the other.
func TestAC58SignInStaysInsideTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := newFixture(t, pool, "N0001")
	b := newFixture(t, pool, "N0001")
	codeA, codeB := a.invite(t, t0), b.invite(t, t0)

	t.Run("AC-58/one organisation's code does not sign in the other's person", func(t *testing.T) {
		crossed := b
		if _, err := crossed.withCode(t, codeA, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("A's code in B = %v, want ErrInvalidCredentials", err)
		}
	})
	sA, err := a.withCode(t, codeA, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.withCode(t, codeB, t0); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-58/a session of one organisation is no session in the other", func(t *testing.T) {
		if _, err := b.lookup(t, sA.Token, t0); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("A's session token looked up in B = %v, want ErrNoSession", err)
		}
	})
	t.Run("AC-58/inviting another organisation's person is not found", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, b.org.ID, func(tx pgx.Tx) error {
			_, _, err := auth.Invite(context.Background(), tx, fastHasher, a.person.ID, t0)
			return err
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Invite of A's person in B = %v, want ErrNotFound", err)
		}
	})
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
```

Run: `go test ./internal/auth/`
Expected: FAIL to compile: `undefined: auth.Invite`, `auth.SignInWithCode`
and the rest.

- [ ] **Step 2: Add the tables**

Create `src/server/internal/db/migrations/0007_auth.sql`. Both tables follow
the README's tenancy rules, so the tenant guard checks them with no new
allowlist entry:

```sql
-- Signing in (AC-09). These tables follow the server README's tenancy rules:
-- org_id defaults to current_org_id() and references orgs, every key leads
-- with org_id, every foreign key between tenant tables is composite with it,
-- and each table has row-level security with the tenant_isolation policy.
-- Signing in needs no read across organisations: the organisation comes from
-- the subdomain (org_by_slug, 0006), and everything here is read in a
-- transaction scoped to it.
--
-- credentials holds what a person signs in with. A one-time code invites
-- them; signing in with it clears the code and the password, and the person
-- then sets a password. Both are stored only as argon2id hashes in the PHC
-- string format (auth.Hasher). failed_attempts counts the wrong secrets
-- since the last success; at auth.MaxFailedAttempts the row is locked until
-- locked_until.
CREATE TABLE credentials (
    org_id          uuid NOT NULL DEFAULT current_org_id() CONSTRAINT credentials_org_id_fkey REFERENCES orgs (id),
    person_id       uuid NOT NULL,
    password_hash   text,
    code_hash       text,
    code_expires_at timestamptz,
    failed_attempts integer NOT NULL DEFAULT 0 CONSTRAINT credentials_failed_attempts_check CHECK (failed_attempts >= 0),
    locked_until    timestamptz,
    CONSTRAINT credentials_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT credentials_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT credentials_code_expiry CHECK ((code_hash IS NULL) = (code_expires_at IS NULL))
);

ALTER TABLE credentials ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON credentials
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- sessions keeps people signed in. The cookie holds a random token; the
-- table holds only its SHA-256 (auth.NewToken), so a copy of the table signs
-- no one in. A session ends at expires_at, when its person signs out, and
-- when their password changes or they sign in with a new code.
CREATE TABLE sessions (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT sessions_org_id_fkey REFERENCES orgs (id),
    person_id  uuid NOT NULL,
    token_hash bytea NOT NULL CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CONSTRAINT sessions_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT sessions_token_unique UNIQUE (org_id, token_hash),
    CONSTRAINT sessions_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

-- A person's sessions: what signing out everywhere and sessions_person_fk
-- look up.
CREATE INDEX sessions_person ON sessions (org_id, person_id);

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sessions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Pin it:

```diff
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -22,6 +22,7 @@ var migrationPins = map[string]string{
 	"0004_people.sql":         "bc6d6f82ae7452fd5a68038898ad078e6bc1e0b32135515ed1264077bf92fc65",
 	"0005_harden_tenancy.sql": "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
 	"0006_org_slugs.sql":      "80d6b19370364814493f6ead0d37a616a961f3cf00a4d29c7d5221ed4d85afe2",
+	"0007_auth.sql":           "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

- [ ] **Step 3: Write the store**

Create `src/server/internal/auth/store.go`. The two inserts the database
may refuse, the invite and the new session, run in savepoints and map their
refusals (README rule 10):

```go
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
)

// Lifetimes and limits of sign-in.
const (
	// SessionLifetime is how long a session lasts after sign-in.
	SessionLifetime = 14 * 24 * time.Hour
	// CodeLifetime is how long a one-time code can be used after the invite.
	CodeLifetime = 72 * time.Hour
	// MaxFailedAttempts wrong secrets in a row lock a person's sign-in for
	// LockoutDuration.
	MaxFailedAttempts = 10
	LockoutDuration   = 15 * time.Minute
)

// Errors returned by the store, besides db.ErrNotFound.
var (
	// ErrInvalidCredentials reports a sign-in that does not match: an
	// unknown staff ID, a wrong, used or expired code, a wrong password, a
	// person with no password yet, or an inactive person, alike.
	ErrInvalidCredentials = errors.New("staff ID or secret is wrong")
	// ErrLocked reports a sign-in refused because of too many failed
	// attempts. The error is a *LockedError, which says until when.
	ErrLocked = errors.New("too many failed sign-in attempts")
	// ErrNoSession reports a token that names no live session.
	ErrNoSession = errors.New("no session")
	// ErrInactive reports a person who is not active.
	ErrInactive = errors.New("the person is not active")
)

// LockedError is ErrLocked with the time the lock ends.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string     { return ErrLocked.Error() }
func (e *LockedError) Is(err error) bool { return err == ErrLocked }

// Session is a new session. Token goes in the cookie and is never stored.
type Session struct {
	ID        string
	PersonID  string
	Token     string
	ExpiresAt time.Time
}

// Principal is the person a live session belongs to.
type Principal struct {
	SessionID   string
	PersonID    string
	StaffID     string
	Name        string
	PasswordSet bool
}

// Invite gives person personID of the organisation tx is scoped to a new
// one-time code, valid for CodeLifetime from now, and returns it as people
// type it. It replaces any earlier code and clears a lock. The code is
// stored only as h's hash. A person who is not the organisation's returns an
// error wrapping db.ErrNotFound, and one who is not active, ErrInactive.
func Invite(ctx context.Context, tx pgx.Tx, h Hasher, personID string, now time.Time) (code string, expiresAt time.Time, err error) {
	if err := db.CheckID(personID); err != nil {
		return "", time.Time{}, fmt.Errorf("invite: person: %w", err)
	}
	var active bool
	err = tx.QueryRow(ctx, "SELECT active FROM persons WHERE id = $1", personID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, fmt.Errorf("invite: person %q: %w", personID, db.ErrNotFound)
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	if !active {
		return "", time.Time{}, fmt.Errorf("invite: %w", ErrInactive)
	}
	code, err = NewCode()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	normal, _ := NormalizeCode(code)
	hash, err := h.Hash(normal)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	expiresAt = now.Add(CodeLifetime)
	if err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO credentials (person_id, code_hash, code_expires_at) VALUES ($1, $2, $3)
			ON CONFLICT (org_id, person_id) DO UPDATE
			SET code_hash = EXCLUDED.code_hash, code_expires_at = EXCLUDED.code_expires_at,
			    failed_attempts = 0, locked_until = NULL`,
			personID, hash, expiresAt)
		return writeError(err)
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("invite: %w", err)
	}
	return code, expiresAt, nil
}

// SignInWithCode signs in, the first time or after a new invite, the person
// of the organisation tx is scoped to whose staff ID is staffID, with the
// one-time code they were given. It uses the code up, clears their password,
// ends their other sessions, and returns a new session: the person then has
// to set a password (AC-09).
//
// A sign-in that does not match returns ErrInvalidCredentials and counts a
// failed attempt in tx, and a locked one returns a *LockedError: commit tx
// after either, to keep the count. Neither error says which part was wrong.
func SignInWithCode(ctx context.Context, tx pgx.Tx, h Hasher, staffID, code string, now time.Time) (Session, error) {
	c, err := lockCredentials(ctx, tx, h, staffID, code, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	normal, ok := NormalizeCode(code)
	valid := ok && c.codeHash != nil && now.Before(*c.codeExpiresAt)
	if valid {
		if valid, err = h.Verify(normal, *c.codeHash); err != nil {
			return Session{}, fmt.Errorf("sign in with code: %w", err)
		}
	} else {
		h.Waste(code)
	}
	if !valid {
		return Session{}, fmt.Errorf("sign in with code: %w", c.fail(ctx, tx, now))
	}
	if _, err := tx.Exec(ctx, `
		UPDATE credentials SET code_hash = NULL, code_expires_at = NULL, password_hash = NULL,
		       failed_attempts = 0, locked_until = NULL
		WHERE person_id = $1`, c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1", c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	s, err := newSession(ctx, tx, c.personID, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in with code: %w", err)
	}
	return s, nil
}

// SignIn signs in the person of the organisation tx is scoped to whose staff
// ID is staffID, with their password, and returns a new session. Refusals are
// as for SignInWithCode: commit tx after one to keep the count.
func SignIn(ctx context.Context, tx pgx.Tx, h Hasher, staffID, password string, now time.Time) (Session, error) {
	c, err := lockCredentials(ctx, tx, h, staffID, password, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	valid := false
	if c.passwordHash != nil {
		if valid, err = h.Verify(password, *c.passwordHash); err != nil {
			return Session{}, fmt.Errorf("sign in: %w", err)
		}
	} else {
		h.Waste(password)
	}
	if !valid {
		return Session{}, fmt.Errorf("sign in: %w", c.fail(ctx, tx, now))
	}
	if _, err := tx.Exec(ctx,
		"UPDATE credentials SET failed_attempts = 0, locked_until = NULL WHERE person_id = $1", c.personID); err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	s, err := newSession(ctx, tx, c.personID, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign in: %w", err)
	}
	return s, nil
}

// SetPassword sets the password of p's person, in the organisation tx is
// scoped to, and ends their other sessions. A person who has a password must
// give it as current; one who signed in with a code has none, and current is
// ignored. A password CheckPassword refuses returns its error, and a wrong
// current password ErrInvalidCredentials.
func SetPassword(ctx context.Context, tx pgx.Tx, h Hasher, p Principal, current, password string) error {
	if err := CheckPassword(password, p.StaffID); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	var stored *string
	err := tx.QueryRow(ctx, "SELECT password_hash FROM credentials WHERE person_id = $1 FOR UPDATE", p.PersonID).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("set password: %w", ErrNoSession)
	}
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if stored != nil {
		ok, err := h.Verify(current, *stored)
		if err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if !ok {
			return fmt.Errorf("set password: %w", ErrInvalidCredentials)
		}
	}
	hash, err := h.Hash(password)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE credentials SET password_hash = $2 WHERE person_id = $1", p.PersonID, hash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE person_id = $1 AND id <> $2", p.PersonID, p.SessionID); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	return nil
}

// Lookup returns the principal of the live session token names, in the
// organisation tx is scoped to. A token that is malformed, unknown, expired,
// another organisation's, or whose person is not active returns
// ErrNoSession; a malformed one never reaches the database.
func Lookup(ctx context.Context, tx pgx.Tx, token string, now time.Time) (Principal, error) {
	hash, ok := TokenHash(token)
	if !ok {
		return Principal{}, ErrNoSession
	}
	var p Principal
	err := tx.QueryRow(ctx, `
		SELECT s.id::text, p.id::text, p.staff_id, p.name, c.password_hash IS NOT NULL
		FROM sessions s
		JOIN persons p ON p.org_id = s.org_id AND p.id = s.person_id
		LEFT JOIN credentials c ON c.org_id = p.org_id AND c.person_id = p.id
		WHERE s.token_hash = $1 AND s.expires_at > $2 AND p.active`, hash, now,
	).Scan(&p.SessionID, &p.PersonID, &p.StaffID, &p.Name, &p.PasswordSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrNoSession
	}
	if err != nil {
		return Principal{}, fmt.Errorf("look up session: %w", err)
	}
	return p, nil
}

// SignOut ends session sessionID of the organisation tx is scoped to. Ending
// a session that has already ended is not an error.
func SignOut(ctx context.Context, tx pgx.Tx, sessionID string) error {
	if err := db.CheckID(sessionID); err != nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE id = $1", sessionID); err != nil {
		return fmt.Errorf("sign out: %w", err)
	}
	return nil
}

// credentialsRow is a person's credentials, locked for a sign-in.
type credentialsRow struct {
	personID      string
	passwordHash  *string
	codeHash      *string
	codeExpiresAt *time.Time
	failed        int
}

// lockCredentials returns, locked until tx ends, the credentials of the
// active person whose staff ID is staffID, so concurrent attempts are
// counted one after another. A staff ID that names no active person with
// credentials returns ErrInvalidCredentials after spending a hash's time on
// secret, and a locked person a *LockedError.
func lockCredentials(ctx context.Context, tx pgx.Tx, h Hasher, staffID, secret string, now time.Time) (credentialsRow, error) {
	staffID, err := people.CleanStaffID(staffID)
	if err != nil {
		h.Waste(secret)
		return credentialsRow{}, ErrInvalidCredentials
	}
	var c credentialsRow
	var lockedUntil *time.Time
	err = tx.QueryRow(ctx, `
		SELECT c.person_id::text, c.password_hash, c.code_hash, c.code_expires_at, c.failed_attempts, c.locked_until
		FROM persons p JOIN credentials c ON c.org_id = p.org_id AND c.person_id = p.id
		WHERE p.staff_id = $1 AND p.active
		FOR UPDATE OF c`, staffID,
	).Scan(&c.personID, &c.passwordHash, &c.codeHash, &c.codeExpiresAt, &c.failed, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		h.Waste(secret)
		return credentialsRow{}, ErrInvalidCredentials
	}
	if err != nil {
		return credentialsRow{}, err
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return credentialsRow{}, &LockedError{Until: *lockedUntil}
	}
	return c, nil
}

// fail counts a failed attempt, locking the person's sign-in once there are
// MaxFailedAttempts in a row, and returns the error for the attempt.
func (c credentialsRow) fail(ctx context.Context, tx pgx.Tx, now time.Time) error {
	failed, lockedUntil := c.failed+1, (*time.Time)(nil)
	if failed >= MaxFailedAttempts {
		until := now.Add(LockoutDuration)
		failed, lockedUntil = 0, &until
	}
	if _, err := tx.Exec(ctx,
		"UPDATE credentials SET failed_attempts = $2, locked_until = $3 WHERE person_id = $1",
		c.personID, failed, lockedUntil); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

// newSession stores a new session for person personID and returns it.
func newSession(ctx context.Context, tx pgx.Tx, personID string, now time.Time) (Session, error) {
	token, hash, err := NewToken()
	if err != nil {
		return Session{}, err
	}
	s := Session{PersonID: personID, Token: token, ExpiresAt: now.Add(SessionLifetime)}
	if err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		return writeError(sp.QueryRow(ctx,
			"INSERT INTO sessions (person_id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4) RETURNING id::text",
			personID, hash, now, s.ExpiresAt,
		).Scan(&s.ID))
	}); err != nil {
		return Session{}, err
	}
	return s, nil
}

// writeError returns the package's error for a write that one of the
// credentials or sessions constraints refused, nil for nil, and err itself
// for any other failure, which callers log and never show. Each refusal
// comes only if the person, or their organisation, was deleted after the
// read that found them.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "credentials_person_fk"), db.ConstraintViolated(err, "sessions_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "credentials_org_id_fkey"), db.ConstraintViolated(err, "sessions_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Run: `go test -race ./internal/auth/ ./internal/db/ -v -run 'TestAC09|TestSessions|TestAC58Sign|TestAC58EveryTable|TestEmbeddedMigrations'`
Expected: PASS, every `AC-09/…` and `AC-58/…` subtest included.

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal
git commit -m "feat(auth): credentials, one-time code invites and sessions"
```

---

### Task 7: Write the audit log (AC-50, write side)

Decision A5 in code. `audit.Record` appends one event in the transaction
that makes the change, so the change and its event commit or roll back
together. The table is append-only twice over: `vein_app` loses `UPDATE`
and `DELETE`, and a trigger refuses `UPDATE`, `DELETE` and `TRUNCATE` from
every role. Events copy the actor's name and the target's label as they
were, and hold IDs and display names only. Reading the log, and limiting
approvers to their scope, is Plan 9's (AC-50's read side);
`scope_unit_id` is stored now so that Plan 9 can filter by it.

**Files:**
- Create: `src/server/internal/db/migrations/0008_audit.sql`,
  `src/server/internal/audit/audit.go`
- Modify: `src/server/internal/db/db_test.go` (guard: `appendOnlyTables`),
  `src/server/internal/db/migration_pins_test.go`, `src/server/README.md`
- Test: `src/server/internal/audit/audit_test.go`,
  `src/server/internal/db/tenant_guard_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/audit/audit_test.go`:

```go
package audit_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// entry is an audit_events row as a test reads it.
type entry struct {
	ActorKind, ActorPersonID, ActorName, Action, TargetType, TargetID, TargetLabel, ScopeUnitID string
	Before, After                                                                               map[string]any
	OccurredAt                                                                                  time.Time
}

func entries(t *testing.T, tx pgx.Tx) []entry {
	t.Helper()
	rows, err := tx.Query(context.Background(), `
		SELECT actor_kind, coalesce(actor_person_id::text, ''), actor_name, action, target_type,
		       coalesce(target_id::text, ''), target_label, coalesce(scope_unit_id::text, ''),
		       coalesce(before, 'null'), coalesce(after, 'null'), occurred_at
		FROM audit_events ORDER BY occurred_at`)
	if err != nil {
		t.Fatal(err)
	}
	es, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entry, error) {
		var e entry
		var before, after []byte
		err := row.Scan(&e.ActorKind, &e.ActorPersonID, &e.ActorName, &e.Action, &e.TargetType,
			&e.TargetID, &e.TargetLabel, &e.ScopeUnitID, &before, &after, &e.OccurredAt)
		if err == nil {
			err = errors.Join(json.Unmarshal(before, &e.Before), json.Unmarshal(after, &e.After))
		}
		return e, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

// newOrgWithPerson returns an organisation and a person in it.
func newOrgWithPerson(t *testing.T, pool *db.AppPool) (org.Org, people.Person) {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: "audit-" + hex.EncodeToString(b)})
	if err != nil {
		t.Fatal(err)
	}
	var p people.Person
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		p, err = people.Create(ctx, tx, people.NewPerson{StaffID: "A001", Name: "Admin Ann", TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID})
		return err
	})
	return o, p
}

// AC-50: an audit event records the actor, action, target, before and after
// values, and time.
func TestAC50RecordWritesTheEvent(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{
			Action: "role.assigned", TargetType: "role_assignment", TargetID: ann.ID, TargetLabel: "Approver at Hospital",
			ScopeUnitID: o.RootUnitID, Before: nil, After: map[string]string{"role": "approver", "unit": "Hospital"},
		})
	})
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		// The person is renamed later; the event keeps the name they had.
		_, err := tx.Exec(ctx, "UPDATE persons SET name = 'Ann Renamed' WHERE id = $1", ann.ID)
		return err
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		es := entries(t, tx)
		if len(es) != 1 {
			t.Fatalf("events = %d, want 1", len(es))
		}
		e := es[0]
		t.Run("AC-50/the actor, as named when they acted", func(t *testing.T) {
			if e.ActorKind != "person" || e.ActorPersonID != ann.ID || e.ActorName != "Admin Ann" {
				t.Errorf("actor = %s %s %q, want person %s \"Admin Ann\"", e.ActorKind, e.ActorPersonID, e.ActorName, ann.ID)
			}
		})
		t.Run("AC-50/the action and target", func(t *testing.T) {
			if e.Action != "role.assigned" || e.TargetType != "role_assignment" || e.TargetID != ann.ID ||
				e.TargetLabel != "Approver at Hospital" || e.ScopeUnitID != o.RootUnitID {
				t.Errorf("event = %+v", e)
			}
		})
		t.Run("AC-50/the before and after values", func(t *testing.T) {
			if e.Before != nil || e.After["role"] != "approver" || e.After["unit"] != "Hospital" {
				t.Errorf("before = %v, after = %v", e.Before, e.After)
			}
		})
		t.Run("AC-50/the time", func(t *testing.T) {
			if time.Since(e.OccurredAt) > time.Minute || time.Since(e.OccurredAt) < 0 {
				t.Errorf("occurred at %v, want about now", e.OccurredAt)
			}
		})
		return nil
	})
}

// AC-50: the log is append-only, for the server's role and for the schema
// owner alike.
func TestAC50EventsCannotBeChangedOrDeleted(t *testing.T) {
	pool := testdb.New(t)
	admin := testdb.Admin(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(ann.ID), audit.Event{Action: "person.invited", TargetType: "person", TargetID: ann.ID})
	})

	for _, stmt := range []string{
		"UPDATE audit_events SET actor_name = 'someone else'",
		"DELETE FROM audit_events",
		"TRUNCATE audit_events",
	} {
		t.Run("AC-50/the app role cannot run "+stmt, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			if !testdb.SQLState(err, "42501") {
				t.Errorf("%s = %v, want permission denied (42501)", stmt, err)
			}
		})
		t.Run("AC-50/the schema owner cannot run "+stmt, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			_, err = tx.Exec(ctx, stmt)
			if !testdb.Violated(err, "23514", "audit_events_append_only") {
				t.Errorf("%s as the owner = %v, want the audit_events_append_only refusal", stmt, err)
			}
		})
	}
}

func TestRecordRefusals(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, stranger := newOrgWithPerson(t, pool)

	tests := []struct {
		name  string
		actor audit.Actor
		ev    audit.Event
		want  error
	}{
		{"AC-58/a person of another organisation as the actor", audit.Person(stranger.ID),
			audit.Event{Action: "role.assigned", TargetType: "role_assignment"}, db.ErrNotFound},
		{"AC-58/a unit of another organisation as the scope", audit.Person(ann.ID),
			audit.Event{Action: "role.assigned", TargetType: "role_assignment", ScopeUnitID: other.RootUnitID}, db.ErrNotFound},
		{"a malformed action", audit.Person(ann.ID), audit.Event{Action: "Assigned", TargetType: "role_assignment"}, audit.ErrInvalidEvent},
		{"an operator without a name", audit.Actor{Kind: audit.ActorOperator}, audit.Event{Action: "org.created", TargetType: "org"}, audit.ErrInvalidEvent},
		{"values that are not JSON", audit.Person(ann.ID), audit.Event{Action: "role.assigned", TargetType: "role_assignment", After: make(chan int)}, audit.ErrInvalidEvent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				return audit.Record(ctx, tx, tt.actor, tt.ev)
			})
			if !errors.Is(err, tt.want) {
				t.Errorf("Record = %v, want %v", err, tt.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
	t.Run("an operator is recorded by name", func(t *testing.T) {
		testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
			if err := audit.Record(ctx, tx, audit.Operator, audit.Event{Action: "org.created", TargetType: "org", TargetID: other.ID}); err != nil {
				return err
			}
			es := entries(t, tx)
			if len(es) != 1 || es[0].ActorKind != "operator" || es[0].ActorName != "operator" || es[0].ActorPersonID != "" {
				t.Errorf("events = %+v, want one by the operator", es)
			}
			return nil
		})
	})
}
```

Add the append-only cases to `TestAC58TenantGuardFindsEachLeak` in
`src/server/internal/db/tenant_guard_test.go`:

```diff
--- a/src/server/internal/db/tenant_guard_test.go
+++ b/src/server/internal/db/tenant_guard_test.go
@@ -279,6 +279,19 @@ func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
 				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
 			definers: map[string]definer{"public.org_by_slug(text)": reviewedDefiners["public.org_by_slug(text)"], "public.{s}(text)": {source: " SELECT 1 ", returns: "integer"}}},
 
+		// AC-50: the audit log stays append-only.
+		{name: "AC-50/flags UPDATE on audit_events for the app role",
+			setup:    "GRANT UPDATE ON audit_events TO {app}",
+			leakFrom: "audit_events"},
+		{name: "AC-50/flags UPDATE on a column of audit_events for the app role",
+			setup:    "GRANT UPDATE (actor_name) ON audit_events TO {app}",
+			leakFrom: "audit_events"},
+		{name: "AC-50/flags DELETE on audit_events through a role the app role can SET ROLE to",
+			setup: `CREATE ROLE {s}_role NOLOGIN;
+				GRANT DELETE ON audit_events TO {s}_role;
+				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
+			leakFrom: "audit_events"},
+
 		{name: "AC-58/passes a tenant table with row-level security and tenant_isolation for all commands with USING and WITH CHECK",
 			setup: isolatedTable},
 		{name: "AC-58/passes a correct tenant_isolation with a restrictive policy beside it",
```

Run: `go test ./internal/audit/ ./internal/db/`
Expected: FAIL to compile: `no non-test Go files` in `internal/audit`.

- [ ] **Step 2: Add the table and the guard check**

Create `src/server/internal/db/migrations/0008_audit.sql`:

```sql
-- The audit log (AC-50): one row per change, kept for the life of the
-- contract (AC-61), never changed and never deleted (decision A5).
--
-- An event records who acted, what they did, to what, the values before and
-- after, and when. The actor's name and the target's label are copied in as
-- they were, so an event reads the same after a rename, and after a person's
-- data is deleted under PDPA: deletion anonymises the person's row and keeps
-- the names the audit log holds, as AC-61 allows. before and after hold IDs
-- and display names only, never contact details, secrets or hashes
-- (audit.Record's rule). scope_unit_id is the unit whose subtree the event
-- concerns, so that approvers can later see the events in their scope.
--
-- occurred_at defaults to clock_timestamp(), not now(), so the events one
-- transaction writes keep their order.
CREATE TABLE audit_events (
    id              uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL DEFAULT current_org_id() CONSTRAINT audit_events_org_id_fkey REFERENCES orgs (id),
    occurred_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_kind      text NOT NULL CONSTRAINT audit_events_actor_kind_check CHECK (actor_kind IN ('person', 'operator', 'system')),
    actor_person_id uuid,
    actor_name      text NOT NULL,
    action          text NOT NULL CONSTRAINT audit_events_action_format CHECK (action ~ '^[a-z][a-z_]*([.][a-z][a-z_]*)+$'),
    target_type     text NOT NULL CONSTRAINT audit_events_target_type_format CHECK (target_type ~ '^[a-z][a-z_]*$'),
    target_id       uuid,
    target_label    text NOT NULL DEFAULT '',
    scope_unit_id   uuid,
    before          jsonb,
    after           jsonb,
    CONSTRAINT audit_events_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT audit_events_actor_fk FOREIGN KEY (org_id, actor_person_id) REFERENCES persons (org_id, id),
    CONSTRAINT audit_events_scope_unit_fk FOREIGN KEY (org_id, scope_unit_id) REFERENCES units (org_id, id),
    CONSTRAINT audit_events_actor_person CHECK ((actor_kind = 'person') = (actor_person_id IS NOT NULL))
);

-- The log in time order, the way the viewer (Plan 9) reads it.
CREATE INDEX audit_events_time ON audit_events (org_id, occurred_at);
-- What audit_events_actor_fk and audit_events_scope_unit_fk look up.
CREATE INDEX audit_events_actor ON audit_events (org_id, actor_person_id);
CREATE INDEX audit_events_scope_unit ON audit_events (org_id, scope_unit_id);

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_events
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- Append-only, twice over. The default privileges of 0001 grant vein_app
-- UPDATE and DELETE on every new table; take them back, so the server cannot
-- change the log at all (the tenant guard's appendOnlyTables checks this).
-- And a trigger refuses UPDATE, DELETE and TRUNCATE from every role, the
-- schema owner's migrations included; only disabling the trigger, a
-- deliberate act, gets past it.
REVOKE UPDATE, DELETE ON audit_events FROM vein_app;

CREATE FUNCTION audit_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    RAISE EXCEPTION 'audit events are append-only'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'audit_events_append_only',
              SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
END
$$;

CREATE TRIGGER audit_events_append_only
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();
```

Pin it:

```diff
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -23,6 +23,7 @@ var migrationPins = map[string]string{
 	"0005_harden_tenancy.sql": "131838edcd5bdd2bbb047dc9b4b812d36fdc1093e7e8e94395c75a5423aac7ae",
 	"0006_org_slugs.sql":      "80d6b19370364814493f6ead0d37a616a961f3cf00a4d29c7d5221ed4d85afe2",
 	"0007_auth.sql":           "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
+	"0008_audit.sql":          "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Make the guard fail if `vein_app`, or any role it can become, may update or
delete an append-only table:

```diff
--- a/src/server/internal/db/db_test.go
+++ b/src/server/internal/db/db_test.go
@@ -132,14 +132,24 @@ var reviewedDefiners = map[string]definer{
 	"public.org_by_slug(text)": {source: " SELECT o.id FROM public.orgs o WHERE o.slug = p_slug ", returns: "uuid"},
 }
 
+// appendOnlyTables are the tenant tables whose rows are never changed or
+// deleted, keyed schema.name. The app role, and every role it can become,
+// may hold neither UPDATE, on the table or any column, nor DELETE on them.
+var appendOnlyTables = map[string]bool{
+	"public.audit_events": true, // AC-50, migration 0008
+}
+
 // allowlists are the reviewed exceptions tenantLeaks accepts.
 type allowlists struct {
-	nonTenant, reviewed, reviewedKeys map[string]bool
-	definers                          map[string]definer
+	nonTenant, reviewed, reviewedKeys, appendOnly map[string]bool
+	definers                                      map[string]definer
 }
 
 // guardAllowlists are the allowlists above, which the real guard uses.
-var guardAllowlists = allowlists{nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys, definers: reviewedDefiners}
+var guardAllowlists = allowlists{
+	nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys,
+	appendOnly: appendOnlyTables, definers: reviewedDefiners,
+}
 
 // AC-58: a table without row-level security would show every organisation's
 // rows, so every table the migrations create must carry the tenant policy.
@@ -207,6 +217,8 @@ var policyCommands = map[string]string{"*": "ALL", "r": "SELECT", "a": "INSERT",
 // security restricts none of them. Every unique index and primary key of a
 // tenant table leads with the tenant column, and every foreign key carries
 // it to the tenant column of the table it references, unless reviewed. No
+// role the app role can act as may update or delete the rows of an
+// append-only table (see appendOnlyTables). No
 // table has a rewrite rule, whose actions run as the table's owner. A view,
 // materialized view or foreign table is a leak unless reviewed, and a
 // reviewed view needs security_invoker. public.current_org_id() must be the
@@ -396,6 +408,28 @@ func tenantLeaks(t *testing.T, q catalog, appRole string, lists allowlists) (lea
 		}
 	}
 
+	appendOnly := make([]string, 0, len(lists.appendOnly))
+	for name := range lists.appendOnly {
+		appendOnly = append(appendOnly, name)
+	}
+	for _, table := range collect(`
+		SELECT n.nspname || '.' || c.relname
+		FROM pg_class c
+		JOIN pg_namespace n ON n.oid = c.relnamespace
+		WHERE c.relkind IN ('r', 'p') AND n.nspname || '.' || c.relname = ANY ($2)
+		  AND EXISTS (SELECT 1 FROM (`+appRoles+`) m
+		              WHERE has_table_privilege(m.oid, c.oid, 'UPDATE, DELETE')
+		                 OR has_any_column_privilege(m.oid, c.oid, 'UPDATE'))
+		ORDER BY 1`, appRole, appendOnly) {
+		leaks = append(leaks, fmt.Sprintf("append-only table %s: role %s, or a role it can become, may update or delete its rows; want neither",
+			table, appRole))
+	}
+	for _, name := range appendOnly {
+		if !seen[name] {
+			leaks = append(leaks, fmt.Sprintf("appendOnlyTables lists %s, which does not exist; remove it", name))
+		}
+	}
+
 	for _, rule := range collect(`
 		SELECT n.nspname || '.' || c.relname || ' rule ' || r.rulename
 		FROM pg_rewrite r
```

- [ ] **Step 3: Write the writer**

Create `src/server/internal/audit/audit.go`:

```go
// Package audit writes the append-only audit log (AC-50): who changed what,
// from which values to which, and when. The log is never changed or deleted;
// the database refuses both (migration 0008).
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// ActorKind says what kind of actor made a change.
type ActorKind string

// The kinds of actor.
const (
	// ActorPerson is a signed-in person of the organisation.
	ActorPerson ActorKind = "person"
	// ActorOperator is someone running vein-api on the server, such as
	// vein-api create-org.
	ActorOperator ActorKind = "operator"
	// ActorSystem is Vein itself, such as a job that expires listings.
	ActorSystem ActorKind = "system"
)

// Actor is who made a change.
type Actor struct {
	Kind ActorKind
	// PersonID is the person, for ActorPerson. Record copies their name in.
	PersonID string
	// Name is the name to record for ActorOperator and ActorSystem.
	Name string
}

// Person returns the actor for person personID.
func Person(personID string) Actor { return Actor{Kind: ActorPerson, PersonID: personID} }

// Operator is the actor for a command run on the server.
var Operator = Actor{Kind: ActorOperator, Name: "operator"}

// Event is one change. Before and After are marshalled to JSON; they hold IDs
// and display names only, never contact details, secrets, codes or hashes,
// because the log is kept for the life of the contract and never scrubbed.
type Event struct {
	// Action names the change as <thing>.<what happened>, such as
	// role.assigned.
	Action string
	// TargetType names the kind of thing changed, such as role_assignment.
	TargetType string
	// TargetID is the thing's ID, or empty.
	TargetID string
	// TargetLabel names the thing for people, as it was.
	TargetLabel string
	// ScopeUnitID is the unit whose subtree the change concerns, or empty
	// for the whole organisation.
	ScopeUnitID string
	Before      any
	After       any
}

// ErrInvalidEvent reports an event Record cannot store: a malformed action,
// target type or ID, an actor of an unknown kind, or values that are not
// JSON.
var ErrInvalidEvent = errors.New("invalid audit event")

var (
	actionFormat     = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)+$`)
	targetTypeFormat = regexp.MustCompile(`^[a-z][a-z_]*$`)
)

// Record appends ev, made by actor, to the audit log of the organisation tx
// is scoped to. Record it in the transaction that makes the change, so the
// change and its event commit or roll back together. A person actor, or a
// scope unit, that is not the organisation's returns an error wrapping
// db.ErrNotFound, as does a transaction no organisation scopes. Record writes in a savepoint, so a refusal leaves tx
// usable.
func Record(ctx context.Context, tx pgx.Tx, actor Actor, ev Event) error {
	if !actionFormat.MatchString(ev.Action) || !targetTypeFormat.MatchString(ev.TargetType) {
		return fmt.Errorf("record audit event: action or target type: %w", ErrInvalidEvent)
	}
	for _, id := range []string{ev.TargetID, ev.ScopeUnitID} {
		if id != "" && db.CheckID(id) != nil {
			return fmt.Errorf("record audit event: ID: %w", ErrInvalidEvent)
		}
	}
	switch actor.Kind {
	case ActorPerson:
		if err := db.CheckID(actor.PersonID); err != nil {
			return fmt.Errorf("record audit event: actor: %w", err)
		}
	case ActorOperator, ActorSystem:
		if actor.Name == "" || actor.PersonID != "" {
			return fmt.Errorf("record audit event: actor: %w", ErrInvalidEvent)
		}
	default:
		return fmt.Errorf("record audit event: actor kind: %w", ErrInvalidEvent)
	}
	before, err := marshal(ev.Before)
	if err != nil {
		return fmt.Errorf("record audit event: before: %w", err)
	}
	after, err := marshal(ev.After)
	if err != nil {
		return fmt.Errorf("record audit event: after: %w", err)
	}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// For a person, the name is copied from their row, which row-level
		// security shows only if they are the organisation's.
		tag, err := sp.Exec(ctx, `
			INSERT INTO audit_events (actor_kind, actor_person_id, actor_name, action, target_type,
			                          target_id, target_label, scope_unit_id, before, after)
			SELECT $1, p.id, coalesce(p.name, $3), $4, $5, NULLIF($6, '')::uuid, $7, NULLIF($8, '')::uuid, $9, $10
			FROM (SELECT 1) AS one
			LEFT JOIN persons p ON p.id = NULLIF($2, '')::uuid
			WHERE current_org_id() IS NOT NULL AND ($1 = 'person') = (p.id IS NOT NULL)`,
			string(actor.Kind), actor.PersonID, actor.Name, ev.Action, ev.TargetType,
			ev.TargetID, ev.TargetLabel, ev.ScopeUnitID, before, after)
		if err != nil {
			return writeError(err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("actor: %w", db.ErrNotFound)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return nil
}

// marshal returns v as JSON, or nil for nil.
func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	return b, nil
}

// writeError returns the package's error for an insert one of the table's
// constraints refused, and err itself for any other failure, which callers
// log and never show.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "audit_events_actor_fk"):
		return fmt.Errorf("actor: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "audit_events_scope_unit_fk"):
		return fmt.Errorf("scope unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "audit_events_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Run: `go test -race ./internal/audit/ ./internal/db/ -v -run 'TestAC50|TestRecordRefusals|TestAC58TenantGuard|TestAC58EveryTable|TestEmbeddedMigrations'`
Expected: PASS, every `AC-50/…` subtest included: the app role and the
schema owner are both refused `UPDATE`, `DELETE` and `TRUNCATE`.

- [ ] **Step 4: Add the append-only rule to the README**

Docs only, checked by reading against the migration:

```diff
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -206,7 +206,12 @@ rules; where the code departs from one, the rule names the exception.
    default privileges in `0001_tenancy.sql`, which reach only tables that
    `vein`, the role that runs the migrations, creates in schema `public`.
    It never holds `TRUNCATE`, `REFERENCES`, `TRIGGER` or, from PostgreSQL
-   17, `MAINTAIN`, which row-level security does not restrict.
+   17, `MAINTAIN`, which row-level security does not restrict. An
+   append-only table, such as `audit_events` (AC-50), is the exception to
+   the default grants: its migration runs
+   `REVOKE UPDATE, DELETE ON <table> FROM vein_app`, and a `BEFORE` trigger
+   refuses `UPDATE`, `DELETE` and `TRUNCATE` from every role, the schema
+   owner's included. The guard's `appendOnlyTables` lists such tables.
 6. No function is `SECURITY DEFINER` unless it is reviewed into the
    guard's `reviewedDefiners`, because such a function runs as its owner,
    whom row-level security does not restrict. A reviewed one is
@@ -243,8 +248,9 @@ rewrite rule on any table; on a `SECURITY DEFINER` function missing from
 `reviewedDefiners` or differing from its entry; on a trigger
 function that does not set `search_path = pg_catalog, pg_temp`; on a view,
 materialized view or foreign table missing from `reviewedRelations`; on a
-listed view without `security_invoker`; and on a list entry naming
-something that does not exist. A materialized view or
+listed view without `security_invoker`; on a table in `appendOnlyTables`
+whose rows `vein_app`, or any role it is a member of, may update or delete;
+and on a list entry naming something that does not exist. A materialized view or
 foreign table can carry neither `security_invoker` nor row-level security,
 so list one only if it holds no organisation's rows or `vein_app` cannot
 read it. A table that holds no organisation's data goes in
```

- [ ] **Step 5: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal README.md
git commit -m "feat(audit): append-only audit log and its writer"
```

---

### Task 8: Store roles and check permissions (AC-06, AC-58)

The server side of AC-06. The permission catalogue and the five built-in
roles are Go constants, so they cannot be edited, and a new permission
needs no data migration. Custom roles and assignments are tenant tables.
A grant at a unit covers its whole subtree. The admin screens for roles are
Plan 3's.

- **Built-in roles:**
  - Staff: `roster.view`, `trade.participate`;
  - Approver: `roster.view`, `trade.approve`, `vacancy.post`,
    `shift.reassign`, `audit.view`;
  - Rule Override: `rule.override`;
  - Roster Manager: `roster.view`, `roster.manage`;
  - Org Admin: every permission.
- **No escalation:** `Grants.CheckGrantable` lets a person give a role at a
  unit only if they hold `roles.manage` and every permission of that role
  there. The store does not check the caller; the HTTP layer calls
  `CheckGrantable` first (Task 11).
- **Always an Org Admin:** `Unassign` refuses to remove the last Org Admin
  assignment at the root held by an active person. It locks every Org Admin
  assignment in ID order first, so two removals of the last two take turns
  and the second is refused, with no deadlock.

**Files:**
- Create: `src/server/internal/db/migrations/0009_rbac.sql`,
  `src/server/internal/rbac/rbac.go`, `src/server/internal/rbac/store.go`
- Modify: `src/server/internal/db/migration_pins_test.go`
- Test: `src/server/internal/rbac/rbac_test.go`, `src/server/internal/rbac/store_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/rbac/rbac_test.go`, for the pure rules:

```go
package rbac_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// tree is Hospital → Surgery → Ward 5A, Ward 5B, and Hospital → Medicine.
func tree(t *testing.T) *org.Tree {
	t.Helper()
	tr, err := org.NewTree([]org.Unit{
		{ID: "hospital", Name: "Hospital", Boundary: true},
		{ID: "surgery", ParentID: "hospital", Name: "Surgery"},
		{ID: "5a", ParentID: "surgery", Name: "Ward 5A"},
		{ID: "5b", ParentID: "surgery", Name: "Ward 5B"},
		{ID: "medicine", ParentID: "hospital", Name: "Medicine"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestAC06BuiltinRoles(t *testing.T) {
	tests := []struct {
		role rbac.BuiltinRole
		has  []rbac.Permission
		lack []rbac.Permission
	}{
		{rbac.Staff, []rbac.Permission{rbac.ViewRoster, rbac.Trade}, []rbac.Permission{rbac.ApproveTrade, rbac.ManageRoles}},
		{rbac.Approver, []rbac.Permission{rbac.ApproveTrade, rbac.PostVacancy, rbac.ReassignShift, rbac.ViewAudit}, []rbac.Permission{rbac.OverrideRule, rbac.ManageRoles}},
		{rbac.RuleOverride, []rbac.Permission{rbac.OverrideRule}, []rbac.Permission{rbac.ApproveTrade}},
		{rbac.RosterManager, []rbac.Permission{rbac.ManageRoster, rbac.ViewRoster}, []rbac.Permission{rbac.ApproveTrade}},
		{rbac.OrgAdmin, rbac.Permissions, nil},
	}
	for _, tc := range tests {
		t.Run("AC-06/"+string(tc.role), func(t *testing.T) {
			got := tc.role.Permissions()
			for _, p := range tc.has {
				if !slices.Contains(got, p) {
					t.Errorf("%s lacks %s", tc.role, p)
				}
			}
			for _, p := range tc.lack {
				if slices.Contains(got, p) {
					t.Errorf("%s has %s", tc.role, p)
				}
			}
		})
	}
	if len(rbac.BuiltinRoles) != 5 {
		t.Errorf("BuiltinRoles = %v, want the five of AC-06", rbac.BuiltinRoles)
	}
}

func TestAC06AGrantAppliesToTheUnitAndItsWholeSubtree(t *testing.T) {
	tr := tree(t)
	g := rbac.Grants{{UnitID: "surgery", Permissions: rbac.Approver.Permissions()}}
	tests := []struct {
		unit string
		want bool
	}{
		{"surgery", true},
		{"5a", true},
		{"5b", true},
		{"hospital", false}, // above the assignment
		{"medicine", false}, // another branch
	}
	for _, tc := range tests {
		t.Run("AC-06/approver at surgery, at "+tc.unit, func(t *testing.T) {
			got, err := g.Allows(tr, rbac.ApproveTrade, tc.unit)
			if err != nil || got != tc.want {
				t.Errorf("Allows(approve, %s) = %v, %v; want %v", tc.unit, got, err, tc.want)
			}
		})
	}
	t.Run("AC-58/a unit the tree does not hold is an error, not a refusal", func(t *testing.T) {
		if _, err := g.Allows(tr, rbac.ApproveTrade, "other-org-unit"); !errors.Is(err, org.ErrUnknownUnit) {
			t.Errorf("Allows on an unknown unit = %v, want org.ErrUnknownUnit", err)
		}
	})
	t.Run("AC-06/grants add up across assignments", func(t *testing.T) {
		g := rbac.Grants{
			{UnitID: "5a", Permissions: rbac.Staff.Permissions()},
			{UnitID: "hospital", Permissions: rbac.RuleOverride.Permissions()},
		}
		got, err := g.At(tr, "5a")
		want := []rbac.Permission{rbac.ViewRoster, rbac.Trade, rbac.OverrideRule}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("At(5a) = %v, %v; want %v", got, err, want)
		}
	})
}

func TestCheckGrantableRefusesEscalation(t *testing.T) {
	tr := tree(t)
	// A custom "ward admin" at Surgery may manage roles but cannot approve.
	wardAdmin := rbac.Grants{{UnitID: "surgery", Permissions: []rbac.Permission{rbac.ManageRoles, rbac.ViewRoster, rbac.Trade}}}
	tests := []struct {
		name  string
		g     rbac.Grants
		unit  string
		perms []rbac.Permission
		want  error
	}{
		{"AC-06/may give Staff inside its subtree", wardAdmin, "5a", rbac.Staff.Permissions(), nil},
		{"AC-06/may not give Approver, which it does not hold", wardAdmin, "5a", rbac.Approver.Permissions(), rbac.ErrEscalation},
		{"AC-06/may not give anything above its subtree", wardAdmin, "hospital", rbac.Staff.Permissions(), rbac.ErrEscalation},
		{"AC-06/without roles.manage gives nothing", rbac.Grants{{UnitID: "hospital", Permissions: rbac.Approver.Permissions()}}, "5a", rbac.RuleOverride.Permissions(), rbac.ErrEscalation},
		{"AC-06/Org Admin at the root may give any role anywhere", rbac.Grants{{UnitID: "hospital", Permissions: rbac.OrgAdmin.Permissions()}}, "5b", rbac.OrgAdmin.Permissions(), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.g.CheckGrantable(tr, tc.unit, tc.perms); !errors.Is(err, tc.want) {
				t.Errorf("CheckGrantable = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestKnownAndValid(t *testing.T) {
	if !rbac.Known(rbac.ManageRoles) || rbac.Known("roles.everything") {
		t.Error("Known does not match the catalogue")
	}
	if !rbac.OrgAdmin.Valid() || rbac.BuiltinRole("owner").Valid() {
		t.Error("Valid does not match the built-in roles")
	}
}
```

Create `src/server/internal/rbac/store_test.go`, against PostgreSQL:

```go
package rbac_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// stored is an organisation with Hospital → Surgery → Ward 5A, and two
// people at home in Ward 5A.
type stored struct {
	org           org.Org
	surgery, ward org.Unit
	ann, bee      people.Person
}

func newStored(t *testing.T, pool *db.AppPool) stored {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	s := stored{org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if s.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if s.ward, err = org.AddUnit(ctx, tx, s.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		for _, p := range []struct {
			to            *people.Person
			staffID, name string
		}{{&s.ann, "N001", "Ann"}, {&s.bee, "N002", "Bee"}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{
				StaffID: p.staffID, Name: p.name, TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: s.ward.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return s
}

func TestAC06CustomRoles(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)

	t.Run("AC-06/an admin creates a role from any set of permissions", func(t *testing.T) {
		var created rbac.Role
		var listed []rbac.Role
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			// Repeats and catalogue order do not matter.
			created, err = rbac.CreateRole(ctx, tx, "  Charge nurse ", []rbac.Permission{rbac.PostVacancy, rbac.ViewRoster, rbac.PostVacancy})
			if err != nil {
				return err
			}
			listed, err = rbac.ListRoles(ctx, tx)
			return err
		})
		want := []rbac.Permission{rbac.ViewRoster, rbac.PostVacancy}
		if created.Name != "Charge nurse" || created.Ref.CustomID == "" || !slices.Equal(created.Permissions, want) {
			t.Errorf("CreateRole = %+v, want Charge nurse with %v", created, want)
		}
		if len(listed) != len(rbac.BuiltinRoles)+1 {
			t.Fatalf("ListRoles = %+v, want the five built-in roles and the custom one", listed)
		}
		for i, b := range rbac.BuiltinRoles {
			if listed[i].Ref.Builtin != b {
				t.Errorf("ListRoles[%d] = %+v, want built-in %s", i, listed[i], b)
			}
		}
		if last := listed[len(listed)-1]; last.Ref != created.Ref || !slices.Equal(last.Permissions, want) {
			t.Errorf("ListRoles last = %+v, want %+v", last, created)
		}
	})

	refusals := []struct {
		name  string
		role  string
		perms []rbac.Permission
		want  error
	}{
		{"AC-06/no permissions", "Empty", nil, rbac.ErrNoPermissions},
		{"AC-06/a permission outside the catalogue", "Super", []rbac.Permission{"org.everything"}, rbac.ErrUnknownPermission},
		{"AC-06/a blank name", " ​ ", []rbac.Permission{rbac.ViewRoster}, names.ErrEmpty},
		{"AC-06/a name another custom role has", "Charge nurse", []rbac.Permission{rbac.ViewRoster}, rbac.ErrDuplicateRoleName},
	}
	for _, tc := range refusals {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
				_, err := rbac.CreateRole(ctx, tx, tc.role, tc.perms)
				if err == nil {
					return nil
				}
				// The transaction stays usable after a refusal.
				if _, err2 := rbac.ListRoles(ctx, tx); err2 != nil {
					t.Errorf("transaction unusable after the refusal: %v", err2)
				}
				return err
			})
			if !errors.Is(err, tc.want) {
				t.Errorf("CreateRole = %v, want %v", err, tc.want)
			}
			testdb.NoDatabaseError(t, err)
		})
	}
}

func TestAC06AssignmentsGrantTheirPermissionsOverTheSubtree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)

	var custom rbac.Role
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if custom, err = rbac.CreateRole(ctx, tx, "Auditor", []rbac.Permission{rbac.ViewAudit}); err != nil {
			return err
		}
		if _, err = rbac.Assign(ctx, tx, s.ann.ID, s.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver}); err != nil {
			return err
		}
		_, err = rbac.Assign(ctx, tx, s.ann.ID, s.ward.ID, rbac.RoleRef{CustomID: custom.Ref.CustomID})
		return err
	})

	var grants rbac.Grants
	var tree *org.Tree
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if grants, err = rbac.GrantsOf(ctx, tx, s.ann.ID); err != nil {
			return err
		}
		tree, err = org.LoadTree(ctx, tx)
		return err
	})
	if len(grants) != 2 {
		t.Fatalf("GrantsOf = %+v, want two grants", grants)
	}
	for _, tc := range []struct {
		name string
		p    rbac.Permission
		unit string
		want bool
	}{
		{"AC-06/Approver at Surgery approves in Ward 5A, below it", rbac.ApproveTrade, s.ward.ID, true},
		{"AC-06/Approver at Surgery approves at Surgery", rbac.ApproveTrade, s.surgery.ID, true},
		{"AC-06/Approver at Surgery does not approve at the root", rbac.ApproveTrade, s.org.RootUnitID, false},
		{"AC-06/the custom role's permission applies at its unit", rbac.ViewAudit, s.ward.ID, true},
		{"AC-06/no role gives what none of them holds", rbac.ManageRoles, s.ward.ID, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := grants.Allows(tree, tc.p, tc.unit)
			if err != nil || got != tc.want {
				t.Errorf("Allows(%s) = %v, %v; want %v", tc.p, got, err, tc.want)
			}
		})
	}

	t.Run("AC-06/a person holds a role at a unit once", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Assign(ctx, tx, s.ann.ID, s.surgery.ID, rbac.RoleRef{Builtin: rbac.Approver})
			return err
		})
		if !errors.Is(err, rbac.ErrAlreadyAssigned) {
			t.Errorf("Assign twice = %v, want ErrAlreadyAssigned", err)
		}
		testdb.NoDatabaseError(t, err)
	})

	t.Run("AC-06/an inactive person holds no grants", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", s.ann.ID); err != nil {
				return err
			}
			g, err := rbac.GrantsOf(ctx, tx, s.ann.ID)
			if err != nil {
				return err
			}
			if len(g) != 0 {
				t.Errorf("GrantsOf an inactive person = %+v, want none", g)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// AC-58: another organisation's people, units, roles and assignments read
// exactly as missing ones.
func TestAC58RolesStayInsideTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a, b := newStored(t, pool), newStored(t, pool)
	var bRole rbac.Role
	var bAssignment rbac.Assignment
	testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
		var err error
		if bRole, err = rbac.CreateRole(ctx, tx, "B role", []rbac.Permission{rbac.ViewRoster}); err != nil {
			return err
		}
		bAssignment, err = rbac.Assign(ctx, tx, b.ann.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
		return err
	})
	missing := testdb.NewID(t, pool)

	tests := []struct {
		name          string
		other, absent func(tx pgx.Tx) error
		want          error
	}{
		{"AC-58/assigning another organisation's person",
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, b.ann.ID, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, missing, a.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			db.ErrNotFound},
		{"AC-58/assigning at another organisation's unit",
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, b.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, missing, rbac.RoleRef{Builtin: rbac.Staff})
				return err
			},
			db.ErrNotFound},
		{"AC-58/assigning another organisation's custom role",
			func(tx pgx.Tx) error { _, err := rbac.Assign(ctx, tx, a.ann.ID, a.ward.ID, bRole.Ref); return err },
			func(tx pgx.Tx) error {
				_, err := rbac.Assign(ctx, tx, a.ann.ID, a.ward.ID, rbac.RoleRef{CustomID: missing})
				return err
			},
			rbac.ErrUnknownRole},
		{"AC-58/removing another organisation's assignment",
			func(tx pgx.Tx) error { _, err := rbac.Unassign(ctx, tx, bAssignment.ID); return err },
			func(tx pgx.Tx) error { _, err := rbac.Unassign(ctx, tx, missing); return err },
			db.ErrNotFound},
		{"AC-58/reading another organisation's assignment",
			func(tx pgx.Tx) error { _, err := rbac.GetAssignment(ctx, tx, bAssignment.ID); return err },
			func(tx pgx.Tx) error { _, err := rbac.GetAssignment(ctx, tx, missing); return err },
			db.ErrNotFound},
		{"AC-58/reading another organisation's role's permissions",
			func(tx pgx.Tx) error { _, err := rbac.RolePermissions(ctx, tx, bRole.Ref); return err },
			func(tx pgx.Tx) error {
				_, err := rbac.RolePermissions(ctx, tx, rbac.RoleRef{CustomID: missing})
				return err
			},
			rbac.ErrUnknownRole},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			other := testdb.InOrgRolledBack(t, pool, a.org.ID, tc.other)
			absent := testdb.InOrgRolledBack(t, pool, a.org.ID, tc.absent)
			if !errors.Is(other, tc.want) || !errors.Is(absent, tc.want) {
				t.Fatalf("other organisation's = %v, missing = %v; want both %v", other, absent, tc.want)
			}
			// The same error, apart from the ID each names.
			otherID, absentID := idIn(tc.name, b, bRole, bAssignment), missing
			if got, want := testdb.DescribeError(other, otherID), testdb.DescribeError(absent, absentID); got != want {
				t.Errorf("errors differ:\nother:   %s\nmissing: %s", got, want)
			}
			testdb.NoDatabaseError(t, other)
		})
	}

	t.Run("AC-58/another organisation's person has no grants here", func(t *testing.T) {
		testdb.InOrg(t, pool, a.org.ID, func(tx pgx.Tx) error {
			g, err := rbac.GrantsOf(ctx, tx, b.ann.ID)
			if err != nil {
				return err
			}
			if len(g) != 0 {
				t.Errorf("GrantsOf another organisation's person = %+v, want none", g)
			}
			return nil
		})
	})
}

// idIn returns the ID of organisation B's object that the named case uses.
func idIn(name string, b stored, role rbac.Role, a rbac.Assignment) string {
	switch name {
	case "AC-58/assigning another organisation's person":
		return b.ann.ID
	case "AC-58/assigning at another organisation's unit":
		return b.ward.ID
	case "AC-58/assigning another organisation's custom role", "AC-58/reading another organisation's role's permissions":
		return role.Ref.CustomID
	}
	return a.ID
}

func TestAnOrganisationKeepsAnOrgAdminAtItsRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	var annAdmin, beeAdmin, wardAdmin rbac.Assignment
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if annAdmin, err = rbac.Assign(ctx, tx, s.ann.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		if beeAdmin, err = rbac.Assign(ctx, tx, s.bee.ID, s.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		wardAdmin, err = rbac.Assign(ctx, tx, s.bee.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		return err
	})

	t.Run("one of two Org Admins at the root can be removed", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.Unassign(ctx, tx, beeAdmin.ID)
			return err
		})
		if err != nil {
			t.Fatalf("Unassign = %v, want nil", err)
		}
	})
	t.Run("an Org Admin below the root never counts as the last", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Unassign(ctx, tx, beeAdmin.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, wardAdmin.ID)
			return err
		})
		if err != nil {
			t.Fatalf("Unassign = %v, want nil", err)
		}
	})
	t.Run("the last one is refused, and the transaction stays usable", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := rbac.Unassign(ctx, tx, beeAdmin.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, annAdmin.ID)
			if _, err2 := rbac.GetAssignment(ctx, tx, annAdmin.ID); err2 != nil {
				t.Errorf("after the refusal: %v", err2)
			}
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign the last Org Admin = %v, want ErrLastOrgAdmin", err)
		}
	})
	t.Run("an inactive Org Admin does not count", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE persons SET active = false WHERE id = $1", s.bee.ID); err != nil {
				return err
			}
			_, err := rbac.Unassign(ctx, tx, annAdmin.ID)
			return err
		})
		if !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("Unassign with only an inactive other admin = %v, want ErrLastOrgAdmin", err)
		}
	})
	t.Run("removing the last two at once: the second waits, then is refused", func(t *testing.T) {
		first := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		if _, err := rbac.Unassign(ctx, first, annAdmin.ID); err != nil {
			t.Fatal(err)
		}
		second := testdb.BeginInOrg(t, pool, s.org.ID, pgx.ReadCommitted)
		secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
		done := make(chan error, 1)
		go func() { _, err := rbac.Unassign(ctx, second, beeAdmin.ID); done <- err }()
		testdb.WaitUntilBlockedBy(t, pool, secondPID, firstPID, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, rbac.ErrLastOrgAdmin) {
			t.Errorf("second Unassign = %v, want ErrLastOrgAdmin", err)
		}
	})
}
```

Run: `go test ./internal/rbac/`
Expected: FAIL to compile: `no non-test Go files` in `internal/rbac`.

- [ ] **Step 2: Write the catalogue and the grant rules**

Create `src/server/internal/rbac/rbac.go`:

```go
// Package rbac decides who may do what (AC-06). A role is a set of
// permissions. Assigned to a person at a unit, its permissions apply to that
// unit and its whole subtree. Five roles are built in; an organisation can
// add custom roles from any set of permissions.
package rbac

import (
	"errors"
	"fmt"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
)

// Permission is one thing a role allows.
type Permission string

// The permission catalogue. Later plans use most of them; Plan 2 checks
// people.manage and roles.manage.
const (
	// ViewRoster: see the rosters and shifts of the units in scope.
	ViewRoster Permission = "roster.view"
	// Trade: release, request, withdraw and pick.
	Trade Permission = "trade.participate"
	// ApproveTrade: decide trades of shifts in scope (AC-33).
	ApproveTrade Permission = "trade.approve"
	// PostVacancy: post unassigned shifts (AC-32).
	PostVacancy Permission = "vacancy.post"
	// ReassignShift: reassign a shift inside the cutoff (AC-40).
	ReassignShift Permission = "shift.reassign"
	// OverrideRule: approve despite an Override failure (AC-37).
	OverrideRule Permission = "rule.override"
	// ManageRoster: import, edit, publish and export rosters.
	ManageRoster Permission = "roster.manage"
	// ViewAudit: read the audit log of the units in scope (AC-50).
	ViewAudit Permission = "audit.view"
	// ManageOrg: units, tracks, shift types, rules and settings.
	ManageOrg Permission = "org.manage"
	// ManagePeople: import, invite and deactivate people.
	ManagePeople Permission = "people.manage"
	// ManageRoles: create custom roles and assign roles.
	ManageRoles Permission = "roles.manage"
)

// Permissions is the catalogue, in a fixed order.
var Permissions = []Permission{
	ViewRoster, Trade, ApproveTrade, PostVacancy, ReassignShift, OverrideRule,
	ManageRoster, ViewAudit, ManageOrg, ManagePeople, ManageRoles,
}

// Known reports whether p is in the catalogue.
func Known(p Permission) bool { return slices.Contains(Permissions, p) }

// BuiltinRole names one of the roles every organisation has.
type BuiltinRole string

// The built-in roles of AC-06.
const (
	Staff         BuiltinRole = "staff"
	Approver      BuiltinRole = "approver"
	RuleOverride  BuiltinRole = "rule_override"
	RosterManager BuiltinRole = "roster_manager"
	OrgAdmin      BuiltinRole = "org_admin"
)

// BuiltinRoles are the built-in roles, in a fixed order.
var BuiltinRoles = []BuiltinRole{Staff, Approver, RuleOverride, RosterManager, OrgAdmin}

// builtinPermissions are the built-in roles' permissions. Org Admin holds
// every permission, so it can assign any role and decide a trade no other
// approver can (AC-34).
var builtinPermissions = map[BuiltinRole][]Permission{
	Staff:         {ViewRoster, Trade},
	Approver:      {ViewRoster, ApproveTrade, PostVacancy, ReassignShift, ViewAudit},
	RuleOverride:  {OverrideRule},
	RosterManager: {ViewRoster, ManageRoster},
	OrgAdmin:      Permissions,
}

// Permissions returns the role's permissions, or nil for a name that is not
// a built-in role.
func (r BuiltinRole) Permissions() []Permission { return slices.Clone(builtinPermissions[r]) }

// Valid reports whether r is a built-in role.
func (r BuiltinRole) Valid() bool { _, ok := builtinPermissions[r]; return ok }

// RoleRef names a role: exactly one of Builtin and CustomID is set.
type RoleRef struct {
	Builtin  BuiltinRole
	CustomID string
}

// Errors returned by the package, besides db.ErrNotFound.
var (
	ErrUnknownPermission = errors.New("unknown permission")
	ErrNoPermissions     = errors.New("a role needs at least one permission")
	ErrUnknownRole       = errors.New("unknown role")
	ErrDuplicateRoleName = errors.New("another role has this name")
	ErrAlreadyAssigned   = errors.New("the person already holds this role at this unit")
	// ErrLastOrgAdmin reports removing the last active person who holds Org
	// Admin at the root, which would leave no one able to manage the
	// organisation.
	ErrLastOrgAdmin = errors.New("the organisation needs at least one Org Admin at its root")
	// ErrEscalation reports assigning a role with a permission the assigner
	// does not hold at that unit.
	ErrEscalation = errors.New("a role can only be assigned by someone who holds all its permissions there")
)

// Grant is one assignment as permission checks need it: permissions held at
// a unit and its subtree.
type Grant struct {
	UnitID      string
	Permissions []Permission
}

// Grants are all of a person's grants.
type Grants []Grant

// Allows reports whether g allows p at unit unitID: whether some grant with
// p is at unitID or one of its ancestors in tree. A unit tree does not hold
// returns an error wrapping org.ErrUnknownUnit, so a unit of another
// organisation is never merely refused.
func (g Grants) Allows(tree *org.Tree, p Permission, unitID string) (bool, error) {
	held, err := g.At(tree, unitID)
	if err != nil {
		return false, err
	}
	return slices.Contains(held, p), nil
}

// At returns every permission g holds at unit unitID, in catalogue order.
func (g Grants) At(tree *org.Tree, unitID string) ([]Permission, error) {
	if _, ok := tree.Unit(unitID); !ok {
		return nil, fmt.Errorf("%w: %s", org.ErrUnknownUnit, unitID)
	}
	held := map[Permission]bool{}
	for _, gr := range g {
		covers, err := tree.Contains(gr.UnitID, unitID)
		if err != nil {
			// A grant at a unit the tree does not hold covers nothing.
			continue
		}
		if covers {
			for _, p := range gr.Permissions {
				held[p] = true
			}
		}
	}
	var out []Permission
	for _, p := range Permissions {
		if held[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// Anywhere reports whether some grant of g holds p, at whatever unit.
func (g Grants) Anywhere(p Permission) bool {
	for _, gr := range g {
		if slices.Contains(gr.Permissions, p) {
			return true
		}
	}
	return false
}

// CheckGrantable returns nil if the person whose grants are g may give a role
// with perms at unit unitID: they hold ManageRoles there, and every
// permission in perms, so no one can give more than they have. Otherwise it
// returns ErrEscalation, or an error wrapping org.ErrUnknownUnit.
func (g Grants) CheckGrantable(tree *org.Tree, unitID string, perms []Permission) error {
	held, err := g.At(tree, unitID)
	if err != nil {
		return err
	}
	if !slices.Contains(held, ManageRoles) {
		return ErrEscalation
	}
	for _, p := range perms {
		if !slices.Contains(held, p) {
			return ErrEscalation
		}
	}
	return nil
}
```

Run: `go vet ./internal/rbac/`
Expected: only the store's names are reported missing (`undefined:
rbac.CreateRole` and the rest), which Step 3 adds.

- [ ] **Step 3: Add the tables and the store**

Create `src/server/internal/db/migrations/0009_rbac.sql`:

```sql
-- Roles (AC-06). A role is a set of permissions; assigned to a person at a
-- unit, its permissions apply to that unit and its whole subtree. The five
-- built-in roles (Staff, Approver, Rule Override, Roster Manager, Org Admin)
-- and the permission catalogue are defined in Go (internal/rbac), so they
-- cannot be edited and a new permission needs no data migration; this
-- schema stores only custom roles and assignments. These tables follow the
-- server README's tenancy rules.
CREATE TABLE roles (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT roles_org_id_fkey REFERENCES orgs (id),
    name       text NOT NULL CONSTRAINT roles_name_check CHECK (public.name_has_visible_char(name)),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT roles_name_unique UNIQUE (org_id, name),
    CONSTRAINT roles_name_length CHECK (char_length(name) <= 200)
);

-- A custom role's permissions. rbac.CreateRole accepts only the catalogue's;
-- the check here keeps the format.
CREATE TABLE role_permissions (
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT role_permissions_org_id_fkey REFERENCES orgs (id),
    role_id    uuid NOT NULL,
    permission text NOT NULL CONSTRAINT role_permissions_permission_format CHECK (permission ~ '^[a-z]+[.][a-z_]+$'),
    CONSTRAINT role_permissions_pkey PRIMARY KEY (org_id, role_id, permission),
    CONSTRAINT role_permissions_role_fk FOREIGN KEY (org_id, role_id) REFERENCES roles (org_id, id) ON DELETE CASCADE
);

-- An assignment gives a person one role, built-in or custom, at a unit.
CREATE TABLE role_assignments (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT role_assignments_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    unit_id      uuid NOT NULL,
    builtin_role text CONSTRAINT role_assignments_builtin_role_check
                      CHECK (builtin_role IN ('staff', 'approver', 'rule_override', 'roster_manager', 'org_admin')),
    role_id      uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT role_assignments_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT role_assignments_one_role CHECK (num_nonnulls(builtin_role, role_id) = 1),
    CONSTRAINT role_assignments_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT role_assignments_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT role_assignments_role_fk FOREIGN KEY (org_id, role_id) REFERENCES roles (org_id, id)
);

-- A person holds a role at a unit at most once.
CREATE UNIQUE INDEX role_assignments_builtin_unique ON role_assignments (org_id, person_id, unit_id, builtin_role)
    WHERE builtin_role IS NOT NULL;
CREATE UNIQUE INDEX role_assignments_custom_unique ON role_assignments (org_id, person_id, unit_id, role_id)
    WHERE role_id IS NOT NULL;
-- What the foreign keys to units and roles look up, and who holds a role at
-- a unit (AC-33).
CREATE INDEX role_assignments_unit ON role_assignments (org_id, unit_id);
CREATE INDEX role_assignments_role ON role_assignments (org_id, role_id);

ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON roles
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON role_permissions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE role_assignments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON role_assignments
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Pin it:

```diff
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -24,6 +24,7 @@ var migrationPins = map[string]string{
 	"0006_org_slugs.sql":      "80d6b19370364814493f6ead0d37a616a961f3cf00a4d29c7d5221ed4d85afe2",
 	"0007_auth.sql":           "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
 	"0008_audit.sql":          "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
+	"0009_rbac.sql":           "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/rbac/store.go`:

```go
package rbac

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// Role is a role an organisation can assign. A built-in role has no ID and
// no stored name: the app shows it by its code, Ref.Builtin, in the reader's
// language. A custom role has the ID and name its admin gave it.
type Role struct {
	Ref         RoleRef
	Name        string
	Permissions []Permission
}

// Assignment gives a person one role at a unit and its subtree.
type Assignment struct {
	ID       string
	PersonID string
	UnitID   string
	Role     RoleRef
}

// CreateRole adds a custom role with perms to the organisation tx is scoped
// to (AC-06). The name is cleaned as every name is (names.Clean). perms must
// be catalogue permissions, at least one; repeats count once. A name another
// custom role has returns an error wrapping ErrDuplicateRoleName. A
// transaction no organisation scopes returns one wrapping db.ErrNotFound. The
// role is written in a savepoint, so a refusal leaves tx usable.
func CreateRole(ctx context.Context, tx pgx.Tx, name string, perms []Permission) (Role, error) {
	name, err := names.Clean(name)
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	set, err := permissionSet(perms)
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	r := Role{Name: name, Permissions: set}
	err = db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		err := sp.QueryRow(ctx,
			"INSERT INTO roles (name) SELECT $1 FROM orgs WHERE id = current_org_id() RETURNING id::text", name,
		).Scan(&r.Ref.CustomID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return writeError(err)
		}
		texts := make([]string, len(set))
		for i, p := range set {
			texts[i] = string(p)
		}
		if _, err := sp.Exec(ctx,
			"INSERT INTO role_permissions (role_id, permission) SELECT $1::uuid, unnest($2::text[])", r.Ref.CustomID, texts,
		); err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	return r, nil
}

// permissionSet returns perms in catalogue order without repeats, or an
// error: ErrNoPermissions for none, and one wrapping ErrUnknownPermission for
// a permission the catalogue does not have.
func permissionSet(perms []Permission) ([]Permission, error) {
	if len(perms) == 0 {
		return nil, ErrNoPermissions
	}
	for _, p := range perms {
		if !Known(p) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownPermission, p)
		}
	}
	var set []Permission
	for _, p := range Permissions {
		if slices.Contains(perms, p) {
			set = append(set, p)
		}
	}
	return set, nil
}

// ListRoles returns the roles of the organisation tx is scoped to: the
// built-in roles in BuiltinRoles order, then the custom roles by name, each
// with its permissions in catalogue order.
func ListRoles(ctx context.Context, tx pgx.Tx) ([]Role, error) {
	roles := make([]Role, 0, len(BuiltinRoles))
	for _, b := range BuiltinRoles {
		roles = append(roles, Role{Ref: RoleRef{Builtin: b}, Permissions: b.Permissions()})
	}
	rows, err := tx.Query(ctx, `
		SELECT r.id::text, r.name, coalesce(array_agg(p.permission) FILTER (WHERE p.permission IS NOT NULL), '{}')
		FROM roles r
		LEFT JOIN role_permissions p ON p.org_id = r.org_id AND p.role_id = r.id
		GROUP BY r.id, r.name
		ORDER BY r.name, r.id`)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	custom, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Role, error) {
		var r Role
		var perms []string
		if err := row.Scan(&r.Ref.CustomID, &r.Name, &perms); err != nil {
			return Role{}, err
		}
		r.Permissions = known(perms)
		return r, nil
	})
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	return append(roles, custom...), nil
}

// RolePermissions returns the permissions of the role ref names in the
// organisation tx is scoped to. A custom role that is not the organisation's
// returns an error wrapping ErrUnknownRole, as does a ref that names no role.
func RolePermissions(ctx context.Context, tx pgx.Tx, ref RoleRef) ([]Permission, error) {
	switch {
	case ref.Builtin != "" && ref.CustomID == "":
		if !ref.Builtin.Valid() {
			return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
		}
		return ref.Builtin.Permissions(), nil
	case ref.Builtin == "" && db.CheckID(ref.CustomID) == nil:
	default:
		return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
	}
	var perms []string
	err := tx.QueryRow(ctx, `
		SELECT coalesce(array_agg(p.permission) FILTER (WHERE p.permission IS NOT NULL), '{}')
		FROM roles r
		LEFT JOIN role_permissions p ON p.org_id = r.org_id AND p.role_id = r.id
		WHERE r.id = $1
		GROUP BY r.id`, ref.CustomID).Scan(&perms)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("role permissions: %w", ErrUnknownRole)
	}
	if err != nil {
		return nil, fmt.Errorf("role permissions: %w", err)
	}
	return known(perms), nil
}

// known returns the catalogue permissions among texts, in catalogue order. A
// stored permission the catalogue no longer has grants nothing.
func known(texts []string) []Permission {
	var out []Permission
	for _, p := range Permissions {
		if slices.Contains(texts, string(p)) {
			out = append(out, p)
		}
	}
	return out
}

// Assign gives person personID the role ref names at unit unitID, all of the
// organisation tx is scoped to (AC-06). It checks no permission of the
// caller's: the HTTP layer does that with Grants.CheckGrantable first.
//
// A person or unit that is not the organisation's, whether another
// organisation's, one that exists nowhere or an ID that is not a UUID,
// returns an error wrapping db.ErrNotFound, as does a transaction no
// organisation scopes; a ref that names no role of the organisation, one
// wrapping ErrUnknownRole; and a role the person already holds at the unit,
// one wrapping ErrAlreadyAssigned. The assignment is written in a savepoint,
// so a refusal leaves tx usable.
func Assign(ctx context.Context, tx pgx.Tx, personID, unitID string, ref RoleRef) (Assignment, error) {
	for _, id := range []struct{ what, id string }{{"person", personID}, {"unit", unitID}} {
		if err := db.CheckID(id.id); err != nil {
			return Assignment{}, fmt.Errorf("assign role: %s: %w", id.what, err)
		}
	}
	builtin, custom := string(ref.Builtin), ref.CustomID
	switch {
	case builtin != "" && custom == "" && ref.Builtin.Valid():
	case builtin == "" && db.CheckID(custom) == nil:
	default:
		return Assignment{}, fmt.Errorf("assign role: %w", ErrUnknownRole)
	}
	a := Assignment{PersonID: personID, UnitID: unitID, Role: ref}
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		// Row-level security shows only the organisation's rows, so each
		// EXISTS is false for another organisation's ID.
		var personFound, unitFound, roleFound bool
		if err := sp.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM persons WHERE id = $1::uuid),
			       EXISTS (SELECT 1 FROM units WHERE id = $2::uuid),
			       $3 = '' OR EXISTS (SELECT 1 FROM roles WHERE id = NULLIF($3, '')::uuid)`,
			personID, unitID, custom,
		).Scan(&personFound, &unitFound, &roleFound); err != nil {
			return fmt.Errorf("check references: %w", err)
		}
		switch {
		case !personFound:
			return fmt.Errorf("person %q: %w", personID, db.ErrNotFound)
		case !unitFound:
			return fmt.Errorf("unit %q: %w", unitID, db.ErrNotFound)
		case !roleFound:
			return ErrUnknownRole
		}
		err := sp.QueryRow(ctx, `
			INSERT INTO role_assignments (person_id, unit_id, builtin_role, role_id)
			VALUES ($1::uuid, $2::uuid, NULLIF($3, ''), NULLIF($4, '')::uuid)
			RETURNING id::text`, personID, unitID, builtin, custom,
		).Scan(&a.ID)
		if err != nil {
			return writeError(err)
		}
		return nil
	})
	if err != nil {
		return Assignment{}, fmt.Errorf("assign role: %w", err)
	}
	return a, nil
}

// GetAssignment returns assignment id of the organisation tx is scoped to. One
// that is not the organisation's returns an error wrapping db.ErrNotFound.
func GetAssignment(ctx context.Context, tx pgx.Tx, id string) (Assignment, error) {
	if err := db.CheckID(id); err != nil {
		return Assignment{}, fmt.Errorf("assignment: %w", err)
	}
	a, err := scanAssignment(tx.QueryRow(ctx, "SELECT "+assignmentColumns+" FROM role_assignments WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Assignment{}, fmt.Errorf("assignment %q: %w", id, db.ErrNotFound)
	}
	if err != nil {
		return Assignment{}, fmt.Errorf("get assignment %q: %w", id, err)
	}
	return a, nil
}

// Unassign removes assignment id of the organisation tx is scoped to and
// returns it. One that is not the organisation's returns an error wrapping
// db.ErrNotFound. Removing the last Org Admin assignment at the root held by
// an active person returns ErrLastOrgAdmin, so the organisation always has
// someone who can manage it.
//
// Unassign locks every Org Admin assignment of the organisation, in ID order,
// before it counts them, so two transactions removing the last two Org
// Admins take turns, and the second sees the first's removal and is refused;
// neither deadlocks the other. It deletes in a savepoint, so a refusal leaves
// tx usable.
func Unassign(ctx context.Context, tx pgx.Tx, id string) (Assignment, error) {
	if err := db.CheckID(id); err != nil {
		return Assignment{}, fmt.Errorf("unassign role: %w", err)
	}
	var a Assignment
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		if _, err := sp.Exec(ctx,
			"SELECT id FROM role_assignments WHERE builtin_role = 'org_admin' ORDER BY id FOR UPDATE"); err != nil {
			return fmt.Errorf("lock Org Admin assignments: %w", err)
		}
		var err error
		a, err = scanAssignment(sp.QueryRow(ctx,
			"SELECT "+assignmentColumns+" FROM role_assignments WHERE id = $1 FOR UPDATE", id))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("assignment %q: %w", id, db.ErrNotFound)
		}
		if err != nil {
			return err
		}
		if a.Role.Builtin == OrgAdmin {
			// Only an Org Admin at the root counts: there the role covers
			// the whole organisation.
			var atRoot bool
			var others int
			if err := sp.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM units WHERE id = $2::uuid AND parent_id IS NULL),
				       (SELECT count(*)
				        FROM role_assignments ra
				        JOIN units u ON u.org_id = ra.org_id AND u.id = ra.unit_id AND u.parent_id IS NULL
				        JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
				        WHERE ra.builtin_role = 'org_admin' AND ra.id <> $1::uuid)`,
				id, a.UnitID).Scan(&atRoot, &others); err != nil {
				return err
			}
			if atRoot && others == 0 {
				return ErrLastOrgAdmin
			}
		}
		_, err = sp.Exec(ctx, "DELETE FROM role_assignments WHERE id = $1", id)
		return err
	})
	if err != nil {
		return Assignment{}, fmt.Errorf("unassign role: %w", err)
	}
	return a, nil
}

// GrantsOf returns the grants of person personID in the organisation tx is
// scoped to: one per assignment, with its role's permissions. A person who is
// not active, or not the organisation's, has none.
func GrantsOf(ctx context.Context, tx pgx.Tx, personID string) (Grants, error) {
	if err := db.CheckID(personID); err != nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT ra.unit_id::text, coalesce(ra.builtin_role, ''),
		       coalesce(array_agg(rp.permission) FILTER (WHERE rp.permission IS NOT NULL), '{}')
		FROM role_assignments ra
		JOIN persons p ON p.org_id = ra.org_id AND p.id = ra.person_id AND p.active
		LEFT JOIN role_permissions rp ON rp.org_id = ra.org_id AND rp.role_id = ra.role_id
		WHERE ra.person_id = $1
		GROUP BY ra.id, ra.unit_id, ra.builtin_role
		ORDER BY ra.id`, personID)
	if err != nil {
		return nil, fmt.Errorf("grants: %w", err)
	}
	grants, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Grant, error) {
		var g Grant
		var builtin string
		var perms []string
		if err := row.Scan(&g.UnitID, &builtin, &perms); err != nil {
			return Grant{}, err
		}
		if builtin != "" {
			g.Permissions = BuiltinRole(builtin).Permissions()
		} else {
			g.Permissions = known(perms)
		}
		return g, nil
	})
	if err != nil {
		return nil, fmt.Errorf("grants: %w", err)
	}
	return grants, nil
}

// assignmentColumns are the columns scanAssignment reads, in its order.
const assignmentColumns = "id::text, person_id::text, unit_id::text, coalesce(builtin_role, ''), coalesce(role_id::text, '')"

func scanAssignment(row pgx.Row) (Assignment, error) {
	var a Assignment
	var builtin string
	err := row.Scan(&a.ID, &a.PersonID, &a.UnitID, &builtin, &a.Role.CustomID)
	a.Role.Builtin = BuiltinRole(builtin)
	return a, err
}

// writeError returns the package's error for a write that one of the role
// tables' constraints refused, and err itself for any other failure, which
// callers log and never show. Most of these back a check made first; they
// refuse a write only if a concurrent transaction got in between.
func writeError(err error) error {
	switch {
	case db.ConstraintViolated(err, "roles_name_unique"):
		return ErrDuplicateRoleName
	case db.ConstraintViolated(err, "roles_name_check"):
		return names.ErrEmpty
	case db.ConstraintViolated(err, "roles_name_length"):
		return names.ErrInvalid
	case db.ConstraintViolated(err, "role_assignments_builtin_unique"), db.ConstraintViolated(err, "role_assignments_custom_unique"):
		return ErrAlreadyAssigned
	case db.ConstraintViolated(err, "role_assignments_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "role_assignments_unit_fk"):
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "role_assignments_role_fk"), db.ConstraintViolated(err, "role_permissions_role_fk"):
		return ErrUnknownRole
	case db.ConstraintViolated(err, "roles_org_id_fkey"), db.ConstraintViolated(err, "role_permissions_org_id_fkey"),
		db.ConstraintViolated(err, "role_assignments_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Run: `go test -race -count=3 ./internal/rbac/ -v` and
`go test ./internal/db/ -run 'TestAC58EveryTable|TestEmbeddedMigrations'`
Expected: PASS, three times over for `rbac`, so the concurrent case
`removing the last two at once: the second waits, then is refused` is not
passing by luck.

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal
git commit -m "feat(rbac): permission catalogue, built-in and custom roles, assignments and grants"
```

---

### Task 9: Bootstrap an organisation from the command line (AC-06, AC-09, AC-50)

The invited person of this plan's goal has to exist before Plan 3's admin
screens do. `vein-api create-org` creates an organisation with its address
and root unit, one track with one rank, and its first person at the root,
who holds Org Admin there and gets a one-time code. It runs in one
transaction, records each change with the operator as actor, and prints the
code to the operator's terminal only. It connects as the application role
from `VEIN_DATABASE_URL`, so row-level security applies to it as to the
server; it needs no owner connection.

**Files:**
- Create: `src/server/cmd/vein-api/createorg.go`
- Modify: `src/server/cmd/vein-api/main.go` (`run` and the usage comment)
- Test: `src/server/cmd/vein-api/createorg_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/createorg_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

var createdAt = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// codeLine matches the line create-org prints the one-time code on.
var codeLine = regexp.MustCompile(`(?m)^One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5}) \(valid until 2026-10-07T09:00:00Z\)$`)

func TestAC09CreateOrgInvitesItsFirstOrgAdmin(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "co-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString(), "VEIN_BASE_DOMAIN": "vein.example"})
	err := createOrg(ctx, []string{
		"-name", "Wattana Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee",
	}, env, &out, createdAt)
	if err != nil {
		t.Fatalf("create-org: %v", err)
	}
	if !strings.Contains(out.String(), "Created Wattana Hospital at "+slug+".vein.example.") {
		t.Errorf("output = %q, want the sign-in address", out.String())
	}
	m := codeLine.FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("output = %q, want a one-time code valid for 72 hours", out.String())
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatalf("IDBySlug(%q): %v", slug, err)
	}

	t.Run("AC-09/the printed code signs the first person in", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
			s, err := auth.SignInWithCode(ctx, tx, auth.DefaultHasher, "A0001", m[1], createdAt.Add(time.Hour))
			if err != nil {
				return err
			}
			p, err := auth.Lookup(ctx, tx, s.Token, createdAt.Add(time.Hour))
			if err != nil {
				return err
			}
			if p.Name != "Somchai Jaidee" || p.PasswordSet {
				t.Errorf("principal = %+v, want Somchai Jaidee with no password yet", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("AC-06/the first person holds Org Admin at the root", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			o, err := org.Get(ctx, tx)
			if err != nil {
				return err
			}
			var personID string
			if err := tx.QueryRow(ctx, "SELECT id::text FROM persons WHERE staff_id = 'A0001'").Scan(&personID); err != nil {
				return err
			}
			grants, err := rbac.GrantsOf(ctx, tx, personID)
			if err != nil {
				return err
			}
			want := rbac.Grants{{UnitID: o.RootUnitID, Permissions: rbac.OrgAdmin.Permissions()}}
			if len(grants) != 1 || grants[0].UnitID != want[0].UnitID || !slices.Equal(grants[0].Permissions, want[0].Permissions) {
				t.Errorf("grants = %+v, want %+v", grants, want)
			}
			return nil
		})
	})

	t.Run("AC-50/each change is recorded with the operator as actor", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, "SELECT actor_kind || ':' || action FROM audit_events ORDER BY occurred_at")
			if err != nil {
				return err
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			want := []string{"operator:org.created", "operator:track.created", "operator:person.created",
				"operator:role.assigned", "operator:person.invited"}
			if !slices.Equal(got, want) {
				t.Errorf("audit events = %q, want %q", got, want)
			}
			var leaks int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_events WHERE after::text LIKE '%' || $1 || '%'", m[1]).Scan(&leaks); err != nil {
				return err
			}
			if leaks != 0 {
				t.Error("an audit event holds the one-time code")
			}
			return nil
		})
	})
}

func TestCreateOrgRefusesBeforeItCreatesAnything(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	taken := "co-" + randomHexString(t, 5)
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	if err := createOrg(ctx, []string{"-name", "First", "-slug", taken, "-admin-staff-id", "A1", "-admin-name", "Ann"},
		env, new(bytes.Buffer), createdAt); err != nil {
		t.Fatal(err)
	}
	fresh := "co-" + randomHexString(t, 5)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"an unknown flag, not echoed", []string{"-name", "X", "-postgres://vein:secret@host", "-slug", fresh},
			"create-org: unknown flag, a flag without its value, or an extra argument"},
		{"a flag without its value", []string{"-name"}, "create-org: unknown flag"},
		{"an extra argument", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann", "now"}, "create-org: unknown flag"},
		{"no slug", []string{"-name", "X", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug is required"},
		{"no admin", []string{"-name", "X", "-slug", fresh}, "create-org: -admin-staff-id is required"},
		{"a slug that is not a DNS label", []string{"-name", "X", "-slug", "Not_A_Label", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug must be"},
		{"a reserved slug", []string{"-name", "X", "-slug", "www", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug must be"},
		{"a taken slug", []string{"-name", "X", "-slug", taken, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: another organisation has this -slug"},
		{"a blank name", []string{"-name", "​", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -name, -admin-name"},
		{"a staff ID of two words", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A 1", "-admin-name", "Ann"}, "create-org: -admin-staff-id must be"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := createOrg(ctx, tc.args, env, &out, createdAt)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("create-org = %v, want an error starting %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret") || out.Len() != 0 {
				t.Errorf("error %q, output %q: want no echo of the arguments and no output", err, out.String())
			}
			if _, err := org.IDBySlug(ctx, pool, fresh); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation at %s exists after the refusal (%v)", fresh, err)
			}
		})
	}
}

func TestRunDispatchesCreateOrg(t *testing.T) {
	err := runBounded(t, []string{"create-org"}, noEnv(t))
	if err == nil || err.Error() != "create-org: -name is required" {
		t.Errorf("run(create-org) = %v, want the missing -name refused before any setting is read", err)
	}
}

// randomHexString returns n random bytes in hex.
func randomHexString(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
```

Run: `go test ./cmd/vein-api/ -run 'CreateOrg'`
Expected: FAIL to compile: `undefined: createOrg`.

- [ ] **Step 2: Write the command**

Create `src/server/cmd/vein-api/createorg.go`. Flag errors name the flags,
never what was typed:

```go
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// createOrgFlags are the settings of create-org.
type createOrgFlags struct {
	name, slug, adminStaffID, adminName, track, rank string
}

// errCreateOrgUsage is create-org's error for flags it cannot read. It names
// the flags, never what was typed, which may be a pasted secret.
var errCreateOrgUsage = errors.New("create-org: unknown flag, a flag without its value, or an extra argument; " +
	"the flags are -name, -slug, -admin-staff-id, -admin-name, -track and -rank")

// parseCreateOrg reads create-org's flags. Every flag but -track and -rank
// is required.
func parseCreateOrg(args []string) (createOrgFlags, error) {
	var f createOrgFlags
	fs := flag.NewFlagSet("create-org", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.name, "name", "", "the organisation's name")
	fs.StringVar(&f.slug, "slug", "", "its subdomain")
	fs.StringVar(&f.adminStaffID, "admin-staff-id", "", "the first Org Admin's staff ID")
	fs.StringVar(&f.adminName, "admin-name", "", "the first Org Admin's name")
	fs.StringVar(&f.track, "track", "Administration", "the first Org Admin's track")
	fs.StringVar(&f.rank, "rank", "Administrator", "the first Org Admin's rank in that track")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return createOrgFlags{}, errCreateOrgUsage
	}
	for _, req := range []struct{ flag, value string }{
		{"-name", f.name}, {"-slug", f.slug}, {"-admin-staff-id", f.adminStaffID}, {"-admin-name", f.adminName},
	} {
		if req.value == "" {
			return createOrgFlags{}, fmt.Errorf("create-org: %s is required", req.flag)
		}
	}
	return f, nil
}

// createOrg creates an organisation with its address and root unit, one
// track with one rank, and its first person, who holds Org Admin at the root
// and gets a one-time code, all in one transaction, and records each change
// in the audit log with the operator as actor. It connects as the
// application role from VEIN_DATABASE_URL, so row-level security applies as
// it does to the server. It writes the sign-in address and the code to out,
// which is the operator's terminal and nowhere else.
func createOrg(ctx context.Context, args []string, getenv func(string) string, out io.Writer, now time.Time) error {
	f, err := parseCreateOrg(args)
	if err != nil {
		return err
	}
	if !org.ValidSlug(f.slug) {
		return errors.New("create-org: -slug must be 3 to 40 lower-case letters, digits and hyphens, " +
			"start with a letter, end with a letter or digit, have no \"--\", and not be reserved")
	}
	url, err := requireEnv(getenv, "VEIN_DATABASE_URL")
	if err != nil {
		return err
	}
	pool, err := db.OpenApp(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	var id string
	if err := pool.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		return fmt.Errorf("create-org: %w", err)
	}
	var o org.Org
	var code string
	var expires time.Time
	err = db.InOrg(ctx, pool, id, func(tx pgx.Tx) error {
		var err error
		if o, err = org.Insert(ctx, tx, org.NewOrg{Name: f.name, Slug: f.slug}); err != nil {
			return err
		}
		tr, err := track.Create(ctx, tx, f.track, []string{f.rank})
		if err != nil {
			return err
		}
		admin, err := people.Create(ctx, tx, people.NewPerson{
			StaffID: f.adminStaffID, Name: f.adminName, TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID,
		})
		if err != nil {
			return err
		}
		assignment, err := rbac.Assign(ctx, tx, admin.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
		if err != nil {
			return err
		}
		if code, expires, err = auth.Invite(ctx, tx, auth.DefaultHasher, admin.ID, now); err != nil {
			return err
		}
		for _, ev := range []audit.Event{
			{Action: "org.created", TargetType: "org", TargetID: o.ID, TargetLabel: o.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"name": o.Name, "slug": o.Slug}},
			{Action: "track.created", TargetType: "track", TargetID: tr.ID, TargetLabel: tr.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]any{"name": tr.Name, "ranks": []string{tr.Ranks[0].Name}}},
			{Action: "person.created", TargetType: "person", TargetID: admin.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"staff_id": admin.StaffID, "name": admin.Name, "home_unit_id": o.RootUnitID}},
			{Action: "role.assigned", TargetType: "role_assignment", TargetID: assignment.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"person_id": admin.ID, "unit_id": o.RootUnitID, "role": string(rbac.OrgAdmin)}},
			{Action: "person.invited", TargetType: "person", TargetID: admin.ID, TargetLabel: admin.Name, ScopeUnitID: o.RootUnitID,
				After: map[string]string{"code_expires_at": expires.UTC().Format(time.RFC3339)}},
		} {
			if err := audit.Record(ctx, tx, audit.Operator, ev); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return createOrgError(err)
	}
	host := o.Slug + "." + baseDomain(getenv)
	_, err = fmt.Fprintf(out, "Created %s at %s.\nFirst Org Admin: %s (staff ID %s)\nOne-time code: %s (valid until %s)\n",
		o.Name, host, f.adminName, f.adminStaffID, code, expires.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("create-org: created %s, but could not print the code; invite again: %w", host, err)
	}
	return nil
}

// createOrgError turns a refusal into a message for the operator. Any other
// error is wrapped as it is: the operator's terminal is not a client, and
// its values are the operator's own input.
func createOrgError(err error) error {
	switch {
	case errors.Is(err, org.ErrSlugTaken):
		return errors.New("create-org: another organisation has this -slug")
	case errors.Is(err, names.ErrEmpty), errors.Is(err, names.ErrInvalid):
		return errors.New("create-org: -name, -admin-name, -track and -rank need a visible character and at most 200 characters")
	case errors.Is(err, people.ErrMissingField), errors.Is(err, people.ErrInvalidStaffID):
		return errors.New("create-org: -admin-staff-id must be one word of at most 64 visible characters")
	}
	return fmt.Errorf("create-org: %w", err)
}

// defaultBaseDomain is the base domain when VEIN_BASE_DOMAIN is unset: each
// organisation is then served at <slug>.localhost, for development.
const defaultBaseDomain = "localhost"

// baseDomain returns VEIN_BASE_DOMAIN, or defaultBaseDomain.
func baseDomain(getenv func(string) string) string {
	if d := getenv("VEIN_BASE_DOMAIN"); d != "" {
		return d
	}
	return defaultBaseDomain
}
```

Dispatch it from `run`, before the `migrate` check, and document it:

```diff
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -6,6 +6,10 @@
 //	                  as the application role from VEIN_DATABASE_URL
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
+//	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
+//	                  create an organisation at <S>.<VEIN_BASE_DOMAIN> with its
+//	                  first Org Admin, and print their one-time code; connects
+//	                  as the application role from VEIN_DATABASE_URL
 //
 // Migrations never run on serve, because the application role cannot change
 // the schema. Serving refuses a role that row-level security does not
@@ -89,12 +93,16 @@ func notifyContextWith(sigc chan os.Signal, release func(chan<- os.Signal)) (con
 }
 
 // run runs the command args names, reading its settings with getenv. No
-// argument serves; "migrate" migrates. It refuses any other argument, and
-// any argument after "migrate", before it reads a setting.
+// argument serves; "migrate" migrates; "create-org" creates an organisation
+// (see createOrg). It refuses any other command, and any argument after
+// "migrate", before it reads a setting.
 func run(ctx context.Context, args []string, getenv func(string) string) error {
 	if len(args) == 0 {
 		return serve(ctx, getenv, new(net.ListenConfig).Listen, nil)
 	}
+	if args[0] == "create-org" {
+		return createOrg(ctx, args[1:], getenv, os.Stdout, time.Now())
+	}
 	if args[0] != "migrate" {
 		return fmt.Errorf("unknown command %s", shown(args[0]))
 	}
```

Run: `go test -race ./cmd/vein-api/ -v -run 'CreateOrg|TestRunRefuses|TestTheProcessExits'`
Expected: PASS, the `AC-09/…`, `AC-06/…` and `AC-50/…` subtests included;
QA's `TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses` still
passes unchanged.

- [ ] **Step 3: Try it by hand**

With the database migrated (`go run ./cmd/vein-api migrate`, see the
README), run:

```bash
VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable' \
  go run ./cmd/vein-api create-org -name 'Wattana Hospital' -slug wattana -admin-staff-id A0001 -admin-name 'Somchai Jaidee'
```

Expected: `Created Wattana Hospital at wattana.localhost.`, the first Org
Admin's name and staff ID, and `One-time code: XXXXX-XXXXX (valid until …)`.
Running it again prints `vein-api: create-org: another organisation has
this -slug` and exits 1.

- [ ] **Step 4: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add cmd/vein-api
git commit -m "feat(vein-api): create-org creates an organisation and invites its first Org Admin"
```

---

### Task 10: Sign in over the JSON API (AC-09, AC-58)

The JSON API's core and its sign-in endpoints:
- the organisation from the host (A1);
- the session cookie;
- the route table, where every route declares its access;
- one `db.InOrg` transaction per request;
- the error codes (A6), and the rule that an error the API does not know
  is logged and never shown (README rule 10, VEIN-012's carry-over);
- a 15-second deadline on every request under `r.Context()`, so `serve`'s
  deferred pool close stays bounded (VEIN-011's carry-over).

`httpapi.New`, which QA's `healthz` tests call, stays as it is; the full
server is the new `httpapi.NewServer`.

How a request runs (`server.serve`):
1. A `POST`, `PUT` or `PATCH` must carry JSON, and any unsafe request with
   an `Origin` or `Sec-Fetch-Site` must come from the same host; otherwise
   415 or 403. Together with the `SameSite=Lax` cookie, this stops another
   site from submitting to the API.
2. The host names the organisation, through `org.IDBySlug`; any other host
   answers 404 `not_found`.
3. In one `db.InOrg` transaction:
   - the session cookie is looked up;
   - the route's access is checked: `public`; `signedIn`; `member`, which
     also needs a password set; or `permitted`, which also loads the
     caller's grants;
   - the handler runs. A `permitted` handler must call `authorize(unitID)`;
     if it returns without doing so, the server answers 500 and logs it.
4. The response and its cookies are written only after the commit. A
   refusal rolls the transaction back, except a refused sign-in, which
   keeps its failed-attempt count.

**Endpoints:**

| Method and path | Access | Does |
|---|---|---|
| `GET /api/v1/org` | public | the organisation's name and slug, for the sign-in page |
| `POST /api/v1/session` | public | sign in with staff ID and password |
| `POST /api/v1/session/code` | public | first sign-in with staff ID and one-time code (AC-09) |
| `GET /api/v1/session` | signedIn | the person, whether a password is set, and their grants |
| `DELETE /api/v1/session` | signedIn | sign out |
| `PUT /api/v1/session/password` | signedIn | set a password; the current one once one is set |

**Files:**
- Create: `src/server/internal/httpapi/api.go`, `errors.go`, `routes.go`, `openapi.json`
- Modify: `src/server/cmd/vein-api/main.go` (`serve` uses `NewServer`)
- Test: `src/server/internal/httpapi/fixture_test.go`, `session_test.go`,
  `dispatch_test.go`; `src/server/cmd/vein-api/serve_api_test.go`

- [ ] **Step 1: Write the failing tests**

The API tests are in package `httpapi` itself, so they can add routes that
exercise the dispatcher; they reach the real routes through the same
`newServer` that `NewServer` calls. Create
`src/server/internal/httpapi/fixture_test.go`, the organisation and the
browser every API test uses:

```go
package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fastHasher keeps the tests quick; the parameters travel in each hash.
var fastHasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

// testBaseDomain is the base domain of every test server.
const testBaseDomain = "vein.test"

// testPassword is the password signedIn sets.
const testPassword = "correct horse 1"

// clock is a settable time source for a test server.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// orgFixture is one organisation, Hospital → Surgery → Ward 5A, with a
// Nursing track, and a server that answers at its host.
type orgFixture struct {
	pool          *db.AppPool
	org           org.Org
	surgery, ward org.Unit
	track         track.Track
	host          string
	clock         *clock
	srv           http.Handler
}

// newOrgFixture creates the organisation, and a server over table, or over
// the API's routes when table is nil.
func newOrgFixture(t *testing.T, pool *db.AppPool, table []route) orgFixture {
	t.Helper()
	ctx := context.Background()
	slug := "api-" + randomHex(t, 6)
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital " + slug, Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	f := orgFixture{pool: pool, org: o, host: slug + "." + testBaseDomain,
		clock: &clock{now: time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)}}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.surgery, err = org.AddUnit(ctx, tx, o.RootUnitID, "Surgery"); err != nil {
			return err
		}
		if f.ward, err = org.AddUnit(ctx, tx, f.surgery.ID, "Ward 5A"); err != nil {
			return err
		}
		f.track, err = track.Create(ctx, tx, "Nursing", []string{"RN", "Senior RN"})
		return err
	})
	if table == nil {
		table = routes
	}
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now}, table)
	return f
}

// addPerson commits a person at home in unit home.
func (f orgFixture) addPerson(t *testing.T, staffID, name, home string) people.Person {
	t.Helper()
	var p people.Person
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = people.Create(context.Background(), tx, people.NewPerson{
			StaffID: staffID, Name: name, TrackID: f.track.ID, RankID: f.track.Ranks[0].ID, HomeUnitID: home,
		})
		return err
	})
	return p
}

// invite commits a one-time code for person personID and returns it.
func (f orgFixture) invite(t *testing.T, personID string) string {
	t.Helper()
	var code string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, fastHasher, personID, f.clock.Now())
		return err
	})
	return code
}

// assign commits an assignment of role to person personID at unit unitID.
func (f orgFixture) assign(t *testing.T, personID, unitID string, role rbac.RoleRef) rbac.Assignment {
	t.Helper()
	var a rbac.Assignment
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		a, err = rbac.Assign(context.Background(), tx, personID, unitID, role)
		return err
	})
	return a
}

// client returns a browser for the organisation's host, with no session.
func (f orgFixture) client(t *testing.T) *client {
	return &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{}}
}

// signedIn invites p, signs them in with the code, sets testPassword, and
// returns the browser.
func (f orgFixture) signedIn(t *testing.T, p people.Person) *client {
	t.Helper()
	c := f.client(t)
	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
	c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"password": testPassword}, http.StatusOK)
	return c
}

// client is a browser: it sends requests to one host and keeps the cookies
// the server sets.
type client struct {
	t       *testing.T
	h       http.Handler
	host    string
	cookies map[string]*http.Cookie
	header  http.Header // extra headers for every request
}

// do sends a request with body, as JSON if it is not nil, and returns the
// response.
func (c *client) do(method, path string, body any) *http.Response {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Host = c.host
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, vs := range c.header {
		req.Header[k] = vs
	}
	for _, ck := range c.cookies {
		req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	resp := rec.Result()
	for _, ck := range resp.Cookies() {
		if ck.MaxAge < 0 {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
	}
	return resp
}

// mustDo sends a request and fails the test unless it gets status; it
// returns the body.
func (c *client) mustDo(method, path string, body any, status int) []byte {
	c.t.Helper()
	resp := c.do(method, path, body)
	b := readBody(c.t, resp)
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s = %d %s, want %d", method, path, resp.StatusCode, b, status)
	}
	return b
}

// readBody returns resp's body.
func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// expectError fails the test unless resp is status with the error code.
func expectError(t *testing.T, resp *http.Response, status int, code string) errorDetail {
	t.Helper()
	b := readBody(t, resp)
	var body errorBody
	if err := json.Unmarshal(b, &body); err != nil || resp.StatusCode != status || body.Error.Code != code {
		t.Fatalf("response = %d %s, want %d with error code %q", resp.StatusCode, b, status, code)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", got)
	}
	return body.Error
}

// decodeBody unmarshals b into a value of type T, failing the test if it
// cannot.
func decodeBody[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("body %s: %v", b, err)
	}
	return v
}

// randomHex returns n random bytes in hex.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
```

Create `src/server/internal/httpapi/session_test.go`:

```go
package httpapi

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09: an invited person signs in with their staff ID and one-time code,
// sets a password, and from then on signs in with it.
func TestAC09SignInOverTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)

	t.Run("AC-09/the invited person signs in with staff ID and code, with no password yet", func(t *testing.T) {
		p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
		c := f.client(t)
		resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
		b := readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /session/code = %d %s, want 200", resp.StatusCode, b)
		}
		s := decodeBody[sessionBody](t, b)
		if s.Person.ID != p.ID || s.Person.Name != "Ann" || s.PasswordSet {
			t.Errorf("session = %+v, want Ann with no password set", s)
		}
		ck := c.cookies[sessionCookie]
		if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.Domain != "" || ck.Secure {
			t.Errorf("cookie = %+v, want a host-only HttpOnly SameSite=Lax cookie on / (not Secure: SecureCookies is off)", ck)
		}
		if ck != nil && ck.MaxAge != int(auth.SessionLifetime.Seconds()) {
			t.Errorf("cookie MaxAge = %d, want the session lifetime", ck.MaxAge)
		}
		got := decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK))
		if got.Person.ID != p.ID || got.PasswordSet {
			t.Errorf("GET /session = %+v, want the same person with no password", got)
		}
	})

	t.Run("AC-09/then they set a password, and sign in with it", func(t *testing.T) {
		p := f.addPerson(t, "N0002", "Bee", f.ward.ID)
		c := f.client(t)
		c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
		s := decodeBody[sessionBody](t, c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"password": testPassword}, http.StatusOK))
		if !s.PasswordSet {
			t.Errorf("after setting a password, session = %+v, want passwordSet", s)
		}
		c.mustDo(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
		if _, ok := c.cookies[sessionCookie]; ok {
			t.Error("signing out left the cookie set")
		}
		expectError(t, c.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		c.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}, http.StatusOK)
		if got := decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)); !got.PasswordSet {
			t.Errorf("GET /session = %+v, want passwordSet", got)
		}
	})

	t.Run("AC-09/a code works once", func(t *testing.T) {
		p := f.addPerson(t, "N0003", "Cat", f.ward.ID)
		code := f.invite(t, p.ID)
		f.client(t).mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": code}, http.StatusOK)
		expectError(t, f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": code}),
			http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("AC-09/a wrong code and an unknown staff ID read alike", func(t *testing.T) {
		p := f.addPerson(t, "N0004", "Dee", f.ward.ID)
		f.invite(t, p.ID)
		wrong := f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": "00000-00000"})
		unknown := f.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "NOBODY", "code": "00000-00000"})
		wb, ub := readBody(t, wrong), readBody(t, unknown)
		if wrong.StatusCode != http.StatusUnauthorized || unknown.StatusCode != wrong.StatusCode || !bytes.Equal(wb, ub) {
			t.Errorf("wrong code = %d %s, unknown staff ID = %d %s; want the same 401", wrong.StatusCode, wb, unknown.StatusCode, ub)
		}
	})

	t.Run("AC-09/ten wrong passwords lock sign-in for 15 minutes", func(t *testing.T) {
		p := f.addPerson(t, "N0005", "Eve", f.ward.ID)
		f.signedIn(t, p)
		c := f.client(t)
		for range auth.MaxFailedAttempts {
			expectError(t, c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": "wrong password"}),
				http.StatusUnauthorized, "invalid_credentials")
		}
		d := expectError(t, c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": p.StaffID, "password": testPassword}),
			http.StatusTooManyRequests, "locked")
		if want := f.clock.Now().Add(auth.LockoutDuration).UTC().Format(time.RFC3339); d.Params["until"] != want {
			t.Errorf("locked until %v, want %s", d.Params["until"], want)
		}
	})

	t.Run("AC-09/a new password needs the current one, and the rules", func(t *testing.T) {
		p := f.addPerson(t, "N0006", "Fay", f.ward.ID)
		c := f.signedIn(t, p)
		expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "another horse"}),
			http.StatusForbidden, "wrong_password")
		d := expectError(t, c.do(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": testPassword, "password": "short"}),
			http.StatusUnprocessableEntity, "password_too_short")
		if d.Params["min"] != float64(auth.MinPasswordLength) {
			t.Errorf("params = %v, want min %d", d.Params, auth.MinPasswordLength)
		}
		c.mustDo(http.MethodPut, "/api/v1/session/password", map[string]string{"currentPassword": testPassword, "password": "another horse"}, http.StatusOK)
	})
}

// AC-58: the host names the organisation; nothing of another organisation is
// reachable, and an unknown one reads as missing.
func TestAC58TheHostNamesTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a, b := newOrgFixture(t, pool, nil), newOrgFixture(t, pool, nil)

	t.Run("AC-58/GET /org answers with the host's organisation only", func(t *testing.T) {
		got := decodeBody[orgBody](t, a.client(t).mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK))
		if got.Name != a.org.Name || got.Slug != a.org.Slug {
			t.Errorf("GET /org = %+v, want %s", got, a.org.Name)
		}
	})

	for _, host := range []string{
		"nobody-" + randomHex(t, 4) + "." + testBaseDomain, // no organisation has this slug
		a.org.Slug + ".evil.example",                       // outside the base domain
		"x." + a.org.Slug + "." + testBaseDomain,           // two labels
		testBaseDomain,                                     // no slug
		a.org.Slug + "." + testBaseDomain + ".evil.example",
	} {
		t.Run("AC-58/host "+host+" answers not found", func(t *testing.T) {
			c := a.client(t)
			c.host = host
			expectError(t, c.do(http.MethodGet, "/api/v1/org", nil), http.StatusNotFound, "not_found")
		})
	}
	t.Run("AC-58/the host may carry a port and any case", func(t *testing.T) {
		c := a.client(t)
		c.host = strings.ToUpper(a.host) + ":8443"
		c.mustDo(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
	})

	t.Run("AC-58/a session of one organisation is no session at another", func(t *testing.T) {
		ann := a.addPerson(t, "N0001", "Ann", a.ward.ID)
		c := a.signedIn(t, ann)
		c.host = b.host
		expectError(t, c.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
	})

	t.Run("AC-58/another organisation's staff ID and code sign no one in", func(t *testing.T) {
		bee := b.addPerson(t, "N0002", "Bee", b.ward.ID)
		code := b.invite(t, bee.ID)
		expectError(t, a.client(t).do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "N0002", "code": code}),
			http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("AC-58/an unknown API path answers not found", func(t *testing.T) {
		expectError(t, a.client(t).do(http.MethodGet, "/api/v1/nothing-here", nil), http.StatusNotFound, "not_found")
	})
}

// A request that changes something must come from Vein's own pages.
func TestUnsafeRequestsMustComeFromVeinsOwnPages(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	body := `{"staffId":"N1","password":"x"}`
	tests := []struct {
		name    string
		headers map[string]string
		status  int
		code    string
	}{
		{"a body that is not JSON", map[string]string{"Content-Type": "text/plain"}, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"a form post", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"another site's Origin", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, http.StatusForbidden, "bad_origin"},
		{"another organisation's Origin", map[string]string{"Content-Type": "application/json", "Origin": "https://other." + testBaseDomain}, http.StatusForbidden, "bad_origin"},
		{"a cross-site fetch", map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden, "bad_origin"},
		{"JSON from the same origin, refused only for its secret", map[string]string{"Content-Type": "application/json; charset=utf-8", "Origin": "https://" + f.host}, http.StatusUnauthorized, "invalid_credentials"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Host = f.host
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := newRecorder()
			f.srv.ServeHTTP(rec, req)
			expectError(t, rec.Result(), tc.status, tc.code)
		})
	}
	t.Run("a body that is not one JSON object is a bad request", func(t *testing.T) {
		for _, b := range []string{`{"staffId":"N1","password":"x","admin":true}`, `{"staffId":"N1"} {}`, `[`} {
			req, _ := http.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(b))
			req.Host = f.host
			req.Header.Set("Content-Type", "application/json")
			rec := newRecorder()
			f.srv.ServeHTTP(rec, req)
			expectError(t, rec.Result(), http.StatusBadRequest, "bad_request")
		}
	})
}

func TestTheSessionCookieIsSecureWhenAsked(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, SecureCookies: true, Hasher: fastHasher, Now: f.clock.Now}, routes)
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
	if ck := c.cookies[sessionCookie]; ck == nil || !ck.Secure {
		t.Errorf("cookie = %+v, want Secure", ck)
	}
}
```

Create `src/server/internal/httpapi/dispatch_test.go`. Its routes check the
dispatcher itself: access levels, `authorize`, unknown errors, the request
deadline, and the contract:

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }

// testRoutes are the API's routes plus routes that exercise the dispatcher.
func testRoutes(extra ...route) []route {
	return append(slices.Clone(routes), extra...)
}

// AC-58: permissions are enforced on the server, by the dispatcher, for
// every route by its declared access.
func TestAC58TheDispatcherEnforcesEachRoutesAccess(t *testing.T) {
	pool := testdb.New(t)
	ok := func(*call) (int, any, error) { return http.StatusOK, map[string]bool{"ok": true}, nil }
	var unit string // the unit the permitted route acts on, set per case
	f := newOrgFixture(t, pool, testRoutes(
		route{method: http.MethodGet, path: "/api/v1/test/member", access: member, handle: ok},
		route{method: http.MethodGet, path: "/api/v1/test/permitted", access: permitted, perm: rbac.ManageRoles,
			handle: func(c *call) (int, any, error) {
				if err := c.authorize(unit); err != nil {
					return 0, nil, err
				}
				return http.StatusOK, map[string]bool{"ok": true}, nil
			}},
		route{method: http.MethodGet, path: "/api/v1/test/forgets", access: permitted, perm: rbac.ManageRoles, handle: ok},
	))
	other := newOrgFixture(t, pool, nil)

	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	annClient := f.signedIn(t, ann)
	f.assign(t, ann.ID, f.surgery.ID, rbac.RoleRef{Builtin: rbac.OrgAdmin})

	t.Run("AC-58/no session is refused before the handler runs", func(t *testing.T) {
		expectError(t, f.client(t).do(http.MethodGet, "/api/v1/test/member", nil), http.StatusUnauthorized, "no_session")
	})
	t.Run("AC-09/a person who must still set a password reaches only the session routes", func(t *testing.T) {
		bee := f.addPerson(t, "N0002", "Bee", f.ward.ID)
		c := f.client(t)
		c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": bee.StaffID, "code": f.invite(t, bee.ID)}, http.StatusOK)
		expectError(t, c.do(http.MethodGet, "/api/v1/test/member", nil), http.StatusForbidden, "password_required")
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-58/a member route answers a member", func(t *testing.T) {
		annClient.mustDo(http.MethodGet, "/api/v1/test/member", nil, http.StatusOK)
	})
	for _, tc := range []struct {
		name   string
		unit   *string
		status int
		code   string
	}{
		{"AC-06/the permission held at an ancestor applies below it", &f.ward.ID, http.StatusOK, ""},
		{"AC-06/the permission held below does not apply above", &f.org.RootUnitID, http.StatusForbidden, "forbidden"},
		{"AC-58/a unit of another organisation is not found", &other.ward.ID, http.StatusNotFound, "not_found"},
		{"AC-58/a malformed unit ID is not found", new(string), http.StatusNotFound, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit = *tc.unit
			if tc.code == "" {
				annClient.mustDo(http.MethodGet, "/api/v1/test/permitted", nil, tc.status)
				return
			}
			expectError(t, annClient.do(http.MethodGet, "/api/v1/test/permitted", nil), tc.status, tc.code)
		})
	}
	t.Run("AC-58/a permitted route that never calls authorize answers 500 and logs it", func(t *testing.T) {
		logs := captureLog(t)
		expectError(t, annClient.do(http.MethodGet, "/api/v1/test/forgets", nil), http.StatusInternalServerError, "internal")
		if !strings.Contains(logs.String(), "returned without calling authorize") {
			t.Errorf("log = %q, want the missing authorize named", logs.String())
		}
	})
}

// An error the API does not know is logged and never shown (README rule 10).
func TestUnmappedErrorsAreLoggedNeverShown(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/broken", access: public,
		handle: func(*call) (int, any, error) {
			return 0, nil, errors.New(`insert: duplicate key value (staff_id)=(N0001 Somchai)`)
		}}))
	logs := captureLog(t)
	resp := f.client(t).do(http.MethodGet, "/api/v1/test/broken", nil)
	b := readBody(t, resp)
	if resp.StatusCode != http.StatusInternalServerError || string(bytes.TrimSpace(b)) != `{"error":{"code":"internal"}}` {
		t.Errorf("response = %d %s, want 500 with only the code internal", resp.StatusCode, b)
	}
	if !strings.Contains(logs.String(), "N0001 Somchai") || !strings.Contains(logs.String(), "/api/v1/test/broken") {
		t.Errorf("log = %q, want the error and the route", logs.String())
	}
}

// A handler works under its request's context, so a request whose client
// has gone, or whose deadline has passed, stops waiting on the database, and
// serve's deferred pool close is never held up (VEIN-011).
func TestAHandlerStopsWhenItsRequestEnds(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, testRoutes(route{method: http.MethodGet, path: "/api/v1/test/slow", access: public,
		handle: func(c *call) (int, any, error) {
			_, err := c.tx.Exec(c.ctx, "SELECT pg_sleep(30)")
			return http.StatusOK, nil, err
		}}))
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/test/slow", nil)
	req.Host = f.host
	rec := newRecorder()
	done := make(chan struct{})
	start := time.Now()
	go func() { defer close(done); f.srv.ServeHTTP(rec, req) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the handler was still waiting 10s after its request was cancelled")
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	expectError(t, rec.Result(), http.StatusServiceUnavailable, "unavailable")
}

// The route table and openapi.json, the contract the app's types are
// generated from, name the same routes with the same access (A6).
func TestRoutesMatchTheContract(t *testing.T) {
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers []struct {
			URL string `json:"url"`
		} `json:"servers"`
		Paths map[string]map[string]struct {
			Access     string `json:"x-vein-access"`
			Permission string `json:"x-vein-permission"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	if len(doc.Servers) != 1 || doc.Servers[0].URL != "/api/v1" {
		t.Fatalf("openapi.json servers = %+v, want one, /api/v1", doc.Servers)
	}
	var documented, served []string
	for path, ops := range doc.Paths {
		for method, op := range ops {
			documented = append(documented, strings.ToUpper(method)+" /api/v1"+path+" "+op.Access+" "+op.Permission)
		}
	}
	for _, rt := range routes {
		if rt.access == permitted && rt.perm == "" || rt.access != permitted && rt.perm != "" {
			t.Errorf("route %s %s: access %s with permission %q; want a permission exactly when permitted", rt.method, rt.path, rt.access, rt.perm)
		}
		served = append(served, rt.method+" "+rt.path+" "+string(rt.access)+" "+string(rt.perm))
	}
	sort.Strings(documented)
	sort.Strings(served)
	if !slices.Equal(documented, served) {
		t.Errorf("openapi.json documents\n  %s\nthe route table serves\n  %s", strings.Join(documented, "\n  "), strings.Join(served, "\n  "))
	}
}

// captureLog routes the default slog logger into a buffer for the rest of
// the test, then restores slog and log.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	prevLogger, prevWriter, prevFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prevLogger)
		log.SetOutput(prevWriter)
		log.SetFlags(prevFlags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	return &buf
}
```

Run: `go test ./internal/httpapi/`
Expected: FAIL to compile: `undefined: route`, `newServer`, `sessionBody`
and the rest.

- [ ] **Step 2: Write the dispatcher and the error codes**

Create `src/server/internal/httpapi/api.go`:

```go
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// requestTimeout bounds every API request, so a handler waiting on the
// database ends, and serve's pool close is never held up for long.
const requestTimeout = 15 * time.Second

// maxBodyBytes is the largest request body the API reads.
const maxBodyBytes = 64 << 10

// sessionCookie is the name of the cookie that holds the session token.
const sessionCookie = "vein_session"

// Deps are what the server needs.
type Deps struct {
	// Pool is the application role's pool.
	Pool *db.AppPool
	// BaseDomain is the domain each organisation is a subdomain of, such as
	// vein.example for wattana.vein.example, or localhost in development.
	BaseDomain string
	// SecureCookies marks the session cookie Secure. Set it whenever the
	// server is reached over HTTPS, which is everywhere but development.
	SecureCookies bool
	// Hasher hashes passwords and one-time codes.
	Hasher auth.Hasher
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// NewServer returns the handler for all of Vein: GET /healthz and the JSON
// API under /api/v1. It panics if d has no pool or no base domain, because
// that is a wiring bug that must surface at startup.
func NewServer(d Deps) http.Handler {
	return newServer(d, routes)
}

// server serves the routes of one route table.
type server struct {
	Deps
	routes []route
}

func newServer(d Deps, table []route) http.Handler {
	if d.Pool == nil || d.BaseDomain == "" {
		panic("httpapi.NewServer: Pool and BaseDomain are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	d.BaseDomain = strings.ToLower(d.BaseDomain)
	s := &server{Deps: d, routes: table}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(d.Pool))
	for i := range table {
		rt := &table[i]
		mux.HandleFunc(rt.method+" "+rt.path, func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, rt) })
	}
	// Any other path under /api answers as a missing thing does.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, errNotFound) })
	return mux
}

// access says who may call a route.
type access string

// The access levels, from the most open.
const (
	// public needs no session: the organisation page and signing in.
	public access = "public"
	// signedIn needs a live session, even one whose person must still set a
	// password.
	signedIn access = "signedIn"
	// member needs a live session whose person has set a password.
	member access = "member"
	// permitted is member plus one permission at the unit the handler acts
	// on, which it names by calling call.authorize.
	permitted access = "permitted"
)

// route is one endpoint.
type route struct {
	method, path string
	access       access
	// perm is the permission a permitted route needs.
	perm   rbac.Permission
	handle func(c *call) (status int, body any, err error)
}

// call is one request to a route, inside the transaction db.InOrg scoped to
// the organisation the host names.
type call struct {
	ctx       context.Context
	w         http.ResponseWriter
	r         *http.Request
	tx        pgx.Tx
	srv       *server
	route     *route
	orgID     string
	now       time.Time
	principal auth.Principal // zero without a session
	grants    rbac.Grants    // a permitted route's caller's grants
	tree      *org.Tree      // loaded by the first authorize

	authorized  bool           // authorize allowed the call
	keepOnError bool           // commit even though the handler failed
	cookies     []*http.Cookie // sent once the transaction commits
}

// serve runs rt for one request. The response, and any cookie, is written
// only after the transaction commits, so a client never sees success for a
// change that was rolled back.
func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	if refused := checkUnsafe(r); refused != nil {
		writeError(w, refused)
		return
	}
	orgID, err := s.orgOf(ctx, r.Host)
	if err != nil {
		s.fail(ctx, w, r, rt, err)
		return
	}
	c := &call{ctx: ctx, w: w, r: r, srv: s, route: rt, orgID: orgID, now: s.Now()}
	var status int
	var body any
	var refusal error // a refusal kept with a committed transaction
	err = db.InOrg(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		c.tx = tx
		st, b, err := c.run()
		if err != nil && !c.keepOnError {
			return err
		}
		status, body, refusal = st, b, err
		return nil
	})
	if err != nil {
		s.fail(ctx, w, r, rt, err)
		return
	}
	for _, ck := range c.cookies {
		http.SetCookie(w, ck)
	}
	switch {
	case refusal != nil:
		s.fail(ctx, w, r, rt, refusal)
	case body == nil:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, body)
	}
}

// run checks the caller's access and runs the handler.
func (c *call) run() (int, any, error) {
	if ck, err := c.r.Cookie(sessionCookie); err == nil {
		p, err := auth.Lookup(c.ctx, c.tx, ck.Value, c.now)
		switch {
		case err == nil:
			c.principal = p
		case !errors.Is(err, auth.ErrNoSession):
			return 0, nil, err
		}
	}
	if c.route.access != public {
		if c.principal.PersonID == "" {
			c.clearSession()
			// The response clears the stale cookie; keep the transaction,
			// which changed nothing, so the clearing is sent.
			c.keepOnError = true
			return 0, nil, errNoSession
		}
		if c.route.access != signedIn && !c.principal.PasswordSet {
			return 0, nil, errPasswordRequired
		}
	}
	if c.route.access == permitted {
		var err error
		if c.grants, err = rbac.GrantsOf(c.ctx, c.tx, c.principal.PersonID); err != nil {
			return 0, nil, err
		}
	}
	status, body, err := c.route.handle(c)
	if err == nil && c.route.access == permitted && !c.authorized {
		return 0, nil, fmt.Errorf("route %s %s returned without calling authorize", c.route.method, c.route.path)
	}
	return status, body, err
}

// authorize returns nil if the caller holds the route's permission at unit
// unitID, which must be a unit of the organisation; a unit that is not
// returns an error wrapping db.ErrNotFound, and a unit where the caller lacks
// the permission, errForbidden. Every permitted route's handler calls it, or
// authorizeAnywhere, before it reads or changes what the permission guards.
func (c *call) authorize(unitID string) error {
	if c.route.access != permitted {
		return fmt.Errorf("authorize on route %s %s, which is %s, not permitted", c.route.method, c.route.path, c.route.access)
	}
	if c.tree == nil {
		tree, err := org.LoadTree(c.ctx, c.tx)
		if err != nil {
			return err
		}
		c.tree = tree
	}
	ok, err := c.grants.Allows(c.tree, c.route.perm, strings.ToLower(unitID))
	if errors.Is(err, org.ErrUnknownUnit) {
		return fmt.Errorf("unit: %w", db.ErrNotFound)
	}
	if err != nil {
		return err
	}
	if !ok {
		return errForbidden
	}
	c.authorized = true
	return nil
}

// authorizeAnywhere returns nil if the caller holds the route's permission
// at some unit, for a route that lists what any holder may see, and
// errForbidden otherwise.
func (c *call) authorizeAnywhere() error {
	if c.route.access != permitted {
		return fmt.Errorf("authorizeAnywhere on route %s %s, which is %s, not permitted", c.route.method, c.route.path, c.route.access)
	}
	if !c.grants.Anywhere(c.route.perm) {
		return errForbidden
	}
	c.authorized = true
	return nil
}

// decode reads the request body, a JSON object, into v. Unknown fields,
// trailing data and a body over maxBodyBytes are refused.
func (c *call) decode(v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(c.w, c.r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errBadRequest
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errBadRequest
	}
	return nil
}

// setSession sets the session cookie for s when the response is written.
func (c *call) setSession(s auth.Session) {
	c.cookies = append(c.cookies, &http.Cookie{
		Name: sessionCookie, Value: s.Token, Path: "/", Expires: s.ExpiresAt,
		MaxAge: int(s.ExpiresAt.Sub(c.now).Seconds()), HttpOnly: true, Secure: c.srv.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSession clears the session cookie when the response is written.
func (c *call) clearSession() {
	c.cookies = append(c.cookies, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: c.srv.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// orgOf returns the ID of the organisation host names: <slug>.<BaseDomain>,
// with or without a port. Any other host, and a slug no organisation has,
// return an error wrapping db.ErrNotFound.
func (s *server) orgOf(ctx context.Context, host string) (string, error) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	slug, ok := strings.CutSuffix(strings.ToLower(host), "."+s.BaseDomain)
	if !ok || slug == "" || strings.Contains(slug, ".") {
		return "", fmt.Errorf("organisation address: %w", db.ErrNotFound)
	}
	return org.IDBySlug(ctx, s.Pool, slug)
}

// checkUnsafe refuses a request that changes something unless it can only
// have come from Vein's own pages: a body that is JSON, which a form on
// another site cannot send without a preflight the server never answers,
// and no Origin or Sec-Fetch-Site naming another site.
func checkUnsafe(r *http.Request) *apiError {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return errBadOrigin
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return errBadOrigin
		}
	}
	if r.Method == http.MethodDelete && r.ContentLength == 0 {
		return nil
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return errUnsupportedMediaType
	}
	return nil
}

// fail writes err's response. An error the API does not know is logged with
// the route and never shown: its text may carry a row's values.
func (s *server) fail(ctx context.Context, w http.ResponseWriter, r *http.Request, rt *route, err error) {
	ae, known := toAPIError(err)
	if !known {
		slog.ErrorContext(ctx, "api: internal error", "method", r.Method, "route", rt.path, "err", err)
	}
	writeError(w, ae)
}
```

Create `src/server/internal/httpapi/errors.go`. `refusals` is the one place
a package error becomes an API code; Tasks 11 and 12 add theirs:

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
)

// apiError is an error the API answers with a status and a stable code, which
// the app translates, with parameters for the translation.
type apiError struct {
	status int
	code   string
	params map[string]any
}

func (e *apiError) Error() string { return e.code }

// The API's own errors.
var (
	errNotFound             = &apiError{status: http.StatusNotFound, code: "not_found"}
	errNoSession            = &apiError{status: http.StatusUnauthorized, code: "no_session"}
	errPasswordRequired     = &apiError{status: http.StatusForbidden, code: "password_required"}
	errForbidden            = &apiError{status: http.StatusForbidden, code: "forbidden"}
	errBadRequest           = &apiError{status: http.StatusBadRequest, code: "bad_request"}
	errBadOrigin            = &apiError{status: http.StatusForbidden, code: "bad_origin"}
	errUnsupportedMediaType = &apiError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"}
	errWrongPassword        = &apiError{status: http.StatusForbidden, code: "wrong_password"}
	errInternal             = &apiError{status: http.StatusInternalServerError, code: "internal"}
	errUnavailable          = &apiError{status: http.StatusServiceUnavailable, code: "unavailable"}
)

// refusal maps an error a store returns to the API's error for it.
type refusal struct {
	is    error
	reply *apiError
}

// refusals are the package errors the API answers, in the order they are
// tried: a store error may wrap several, such as people's missing name,
// which wraps names.ErrEmpty, so the more specific ones come first. Later
// tasks add theirs.
var refusals = []refusal{
	{auth.ErrInvalidCredentials, &apiError{status: http.StatusUnauthorized, code: "invalid_credentials"}},
	{auth.ErrPasswordTooShort, &apiError{status: http.StatusUnprocessableEntity, code: "password_too_short",
		params: map[string]any{"min": auth.MinPasswordLength}}},
	{auth.ErrPasswordTooLong, &apiError{status: http.StatusUnprocessableEntity, code: "password_too_long",
		params: map[string]any{"max": auth.MaxPasswordLength}}},
	{auth.ErrPasswordInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "password_invalid"}},
	{auth.ErrPasswordIsStaffID, &apiError{status: http.StatusUnprocessableEntity, code: "password_is_staff_id"}},
	{auth.ErrNoSession, errNoSession},
	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
	{db.ErrNotFound, errNotFound},
}

// toAPIError returns the API's error for err, and whether the API knows it.
// An error it does not know becomes errInternal.
func toAPIError(err error) (*apiError, bool) {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae, true
	}
	var locked *auth.LockedError
	if errors.As(err, &locked) {
		return &apiError{status: http.StatusTooManyRequests, code: "locked",
			params: map[string]any{"until": locked.Until.UTC().Format(time.RFC3339)}}, true
	}
	for _, r := range refusals {
		if errors.Is(err, r.is) {
			return r.reply, true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return errUnavailable, true
	}
	return errInternal, false
}

// errorBody is the JSON body of every error response.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// writeError writes ae as the response.
func writeError(w http.ResponseWriter, ae *apiError) {
	writeJSON(w, ae.status, errorBody{Error: errorDetail{Code: ae.code, Params: ae.params}})
}
```

- [ ] **Step 3: Write the sign-in routes and the contract**

Create `src/server/internal/httpapi/routes.go`:

```go
package httpapi

import (
	"errors"
	"net/http"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// routes is the route table: every endpoint of the API, with who may call
// it. TestRoutesMatchTheContract fails unless openapi.json documents exactly
// these routes with the same access and permission.
var routes = []route{
	{method: http.MethodGet, path: "/api/v1/org", access: public, handle: getOrg},
	{method: http.MethodPost, path: "/api/v1/session", access: public, handle: signIn},
	{method: http.MethodPost, path: "/api/v1/session/code", access: public, handle: signInWithCode},
	{method: http.MethodGet, path: "/api/v1/session", access: signedIn, handle: getSession},
	{method: http.MethodDelete, path: "/api/v1/session", access: signedIn, handle: signOut},
	{method: http.MethodPut, path: "/api/v1/session/password", access: signedIn, handle: setPassword},
}

// orgBody is the public face of the organisation the host names.
type orgBody struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func getOrg(c *call) (int, any, error) {
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug}, nil
}

// sessionBody is the signed-in person, as the app needs them.
type sessionBody struct {
	Person      personBody  `json:"person"`
	PasswordSet bool        `json:"passwordSet"`
	Grants      []grantBody `json:"grants"`
}

type personBody struct {
	ID      string `json:"id"`
	StaffID string `json:"staffId"`
	Name    string `json:"name"`
}

type grantBody struct {
	UnitID      string            `json:"unitId"`
	Permissions []rbac.Permission `json:"permissions"`
}

// session returns the body for principal p.
func (c *call) session(p auth.Principal) (sessionBody, error) {
	grants, err := rbac.GrantsOf(c.ctx, c.tx, p.PersonID)
	if err != nil {
		return sessionBody{}, err
	}
	b := sessionBody{
		Person:      personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
		PasswordSet: p.PasswordSet,
		Grants:      make([]grantBody, 0, len(grants)),
	}
	for _, g := range grants {
		b.Grants = append(b.Grants, grantBody{UnitID: g.UnitID, Permissions: g.Permissions})
	}
	return b, nil
}

// signedInAs sets the cookie for s and returns its session body.
func (c *call) signedInAs(s auth.Session) (int, any, error) {
	p, err := auth.Lookup(c.ctx, c.tx, s.Token, c.now)
	if err != nil {
		return 0, nil, err
	}
	body, err := c.session(p)
	if err != nil {
		return 0, nil, err
	}
	c.setSession(s)
	return http.StatusOK, body, nil
}

type signInBody struct {
	StaffID  string `json:"staffId"`
	Password string `json:"password"`
}

func signIn(c *call) (int, any, error) {
	var in signInBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	s, err := auth.SignIn(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Password, c.now)
	if err != nil {
		// A refused sign-in counts as a failed attempt; commit the count.
		c.keepOnError = isSignInRefusal(err)
		return 0, nil, err
	}
	return c.signedInAs(s)
}

type signInWithCodeBody struct {
	StaffID string `json:"staffId"`
	Code    string `json:"code"`
}

func signInWithCode(c *call) (int, any, error) {
	var in signInWithCodeBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	s, err := auth.SignInWithCode(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Code, c.now)
	if err != nil {
		c.keepOnError = isSignInRefusal(err)
		return 0, nil, err
	}
	return c.signedInAs(s)
}

// isSignInRefusal reports whether err is a sign-in refusal whose failed
// attempt the transaction must keep.
func isSignInRefusal(err error) bool {
	return errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrLocked)
}

func getSession(c *call) (int, any, error) {
	body, err := c.session(c.principal)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, body, nil
}

func signOut(c *call) (int, any, error) {
	if err := auth.SignOut(c.ctx, c.tx, c.principal.SessionID); err != nil {
		return 0, nil, err
	}
	c.clearSession()
	return http.StatusNoContent, nil, nil
}

type setPasswordBody struct {
	// CurrentPassword is required once the person has a password.
	CurrentPassword string `json:"currentPassword"`
	Password        string `json:"password"`
}

func setPassword(c *call) (int, any, error) {
	var in setPasswordBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	err := auth.SetPassword(c.ctx, c.tx, c.srv.Hasher, c.principal, in.CurrentPassword, in.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return 0, nil, errWrongPassword
	}
	if err != nil {
		return 0, nil, err
	}
	p := c.principal
	p.PasswordSet = true
	body, err := c.session(p)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, body, nil
}
```

Create `src/server/internal/httpapi/openapi.json`, the contract (A6). Every
operation's `x-vein-access`, and `x-vein-permission` when it is
`permitted`, must equal the route table's:

```json
{
  "openapi": "3.1.0",
  "info": {
    "title": "Vein API",
    "version": "1",
    "description": "The JSON API of Vein. Every request names its organisation by its host, <slug>.<base domain>. Every operation declares who may call it in x-vein-access (public, signedIn, member or permitted) and, when permitted, the permission in x-vein-permission; internal/httpapi's TestRoutesMatchTheContract keeps them equal to the server's route table. Errors are {\"error\":{\"code\",\"params\"}}; the app translates the code."
  },
  "servers": [{ "url": "/api/v1" }],
  "paths": {
    "/org": {
      "get": {
        "operationId": "getOrg",
        "x-vein-access": "public",
        "summary": "The organisation the host names",
        "responses": {
          "200": { "description": "The organisation", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Org" } } } },
          "404": { "$ref": "#/components/responses/Error" }
        }
      }
    },
    "/session": {
      "post": {
        "operationId": "signIn",
        "x-vein-access": "public",
        "summary": "Sign in with staff ID and password",
        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SignIn" } } } },
        "responses": {
          "200": { "$ref": "#/components/responses/Session" },
          "401": { "$ref": "#/components/responses/Error" },
          "429": { "$ref": "#/components/responses/Error" }
        }
      },
      "get": {
        "operationId": "getSession",
        "x-vein-access": "signedIn",
        "summary": "The signed-in person",
        "responses": {
          "200": { "$ref": "#/components/responses/Session" },
          "401": { "$ref": "#/components/responses/Error" }
        }
      },
      "delete": {
        "operationId": "signOut",
        "x-vein-access": "signedIn",
        "summary": "Sign out",
        "responses": {
          "204": { "description": "Signed out" },
          "401": { "$ref": "#/components/responses/Error" }
        }
      }
    },
    "/session/code": {
      "post": {
        "operationId": "signInWithCode",
        "x-vein-access": "public",
        "summary": "Sign in for the first time with staff ID and one-time code (AC-09)",
        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SignInWithCode" } } } },
        "responses": {
          "200": { "$ref": "#/components/responses/Session" },
          "401": { "$ref": "#/components/responses/Error" },
          "429": { "$ref": "#/components/responses/Error" }
        }
      }
    },
    "/session/password": {
      "put": {
        "operationId": "setPassword",
        "x-vein-access": "signedIn",
        "summary": "Set a password; the current one is required once set",
        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SetPassword" } } } },
        "responses": {
          "200": { "$ref": "#/components/responses/Session" },
          "401": { "$ref": "#/components/responses/Error" },
          "403": { "$ref": "#/components/responses/Error" },
          "422": { "$ref": "#/components/responses/Error" }
        }
      }
    }
  },
  "components": {
    "responses": {
      "Error": { "description": "A refusal", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Error" } } } },
      "Session": { "description": "The signed-in person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Session" } } } }
    },
    "schemas": {
      "Error": {
        "type": "object",
        "required": ["error"],
        "properties": {
          "error": {
            "type": "object",
            "required": ["code"],
            "properties": {
              "code": { "type": "string" },
              "params": { "type": "object", "additionalProperties": true }
            }
          }
        }
      },
      "Org": {
        "type": "object",
        "required": ["name", "slug"],
        "properties": { "name": { "type": "string" }, "slug": { "type": "string" } }
      },
      "Person": {
        "type": "object",
        "required": ["id", "staffId", "name"],
        "properties": { "id": { "type": "string", "format": "uuid" }, "staffId": { "type": "string" }, "name": { "type": "string" } }
      },
      "Grant": {
        "type": "object",
        "required": ["unitId", "permissions"],
        "properties": {
          "unitId": { "type": "string", "format": "uuid" },
          "permissions": { "type": "array", "items": { "$ref": "#/components/schemas/Permission" } }
        }
      },
      "Permission": {
        "type": "string",
        "enum": ["roster.view", "trade.participate", "trade.approve", "vacancy.post", "shift.reassign", "rule.override", "roster.manage", "audit.view", "org.manage", "people.manage", "roles.manage"]
      },
      "Session": {
        "type": "object",
        "required": ["person", "passwordSet", "grants"],
        "properties": {
          "person": { "$ref": "#/components/schemas/Person" },
          "passwordSet": { "type": "boolean" },
          "grants": { "type": "array", "items": { "$ref": "#/components/schemas/Grant" } }
        }
      },
      "SignIn": {
        "type": "object",
        "required": ["staffId", "password"],
        "additionalProperties": false,
        "properties": { "staffId": { "type": "string" }, "password": { "type": "string" } }
      },
      "SignInWithCode": {
        "type": "object",
        "required": ["staffId", "code"],
        "additionalProperties": false,
        "properties": { "staffId": { "type": "string" }, "code": { "type": "string" } }
      },
      "SetPassword": {
        "type": "object",
        "required": ["password"],
        "additionalProperties": false,
        "properties": { "currentPassword": { "type": "string" }, "password": { "type": "string" } }
      }
    }
  }
}
```

Run: `go test -race ./internal/httpapi/ -v`
Expected: PASS. Every `AC-09/…`, `AC-06/…` and `AC-58/…` subtest passes,
and QA's `healthz` tests still pass. Two mutations show the tests bite:
make `signIn` drop the failed attempt (`c.keepOnError = false`), and
`AC-09/ten wrong passwords lock sign-in for 15 minutes` fails; remove the
`!c.authorized` check from `call.run`, and `AC-58/a permitted route that
never calls authorize answers 500 and logs it` fails.

- [ ] **Step 4: Serve the API from vein-api**

Create `src/server/cmd/vein-api/serve_api_test.go`:

```go
package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// serve answers the API at each organisation's subdomain of
// VEIN_BASE_DOMAIN, and marks the session cookie Secure off localhost.
func TestServeAnswersTheAPIAtAnOrganisationsSubdomain(t *testing.T) {
	pool := testdb.New(t)
	slug := "srv-" + randomHexString(t, 5)
	o, err := org.Create(context.Background(), pool, org.NewOrg{Name: "Serve Hospital", Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	addr, _, _ := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL": pool.Config().ConnString(),
		"VEIN_ADDR":         "127.0.0.1:0",
		"VEIN_BASE_DOMAIN":  "vein.example",
	}))
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/v1/org", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = slug + ".vein.example"
	a := do(client, req)
	if a.err != nil || a.status != http.StatusOK || a.body != `{"name":"Serve Hospital","slug":"`+slug+`"}` {
		t.Errorf("GET /api/v1/org at %s = %d %q (error %v), want %s", req.Host, a.status, a.body, a.err, o.Name)
	}
	req.Host = slug + ".localhost"
	if a := do(client, req); a.status != http.StatusNotFound {
		t.Errorf("GET /api/v1/org at %s = %d %q, want 404: the base domain is vein.example", req.Host, a.status, a.body)
	}
}

func TestServerDepsMarksCookiesSecureOffLocalhost(t *testing.T) {
	for _, tc := range []struct {
		env    map[string]string
		domain string
		secure bool
	}{
		{nil, "localhost", false},
		{map[string]string{"VEIN_BASE_DOMAIN": "vein.example"}, "vein.example", true},
	} {
		d := serverDeps(nil, envOf(tc.env))
		if d.BaseDomain != tc.domain || d.SecureCookies != tc.secure {
			t.Errorf("serverDeps(%v) = domain %q, secure %v; want %q, %v", tc.env, d.BaseDomain, d.SecureCookies, tc.domain, tc.secure)
		}
	}
}

// do sends req with client and returns the answer, its body trimmed.
func do(client *http.Client, req *http.Request) answer {
	resp, err := client.Do(req)
	if err != nil {
		return answer{err: err}
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported below
	return answer{status: resp.StatusCode, body: strings.TrimSpace(string(body)), err: err}
}
```

Run: `go test ./cmd/vein-api/ -run 'TestServeAnswersTheAPI|TestServerDeps'`
Expected: FAIL to compile: `undefined: serverDeps`.

Then make `serve` use the full server, with the base domain from
`VEIN_BASE_DOMAIN` (default `localhost`), and `Secure` cookies everywhere
but on `localhost`:

```diff
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -3,7 +3,10 @@
 // Usage:
 //
 //	vein-api          serve the API on VEIN_ADDR (default :8080), connecting
-//	                  as the application role from VEIN_DATABASE_URL
+//	                  as the application role from VEIN_DATABASE_URL; each
+//	                  organisation is served at <slug>.<VEIN_BASE_DOMAIN>
+//	                  (default localhost, where the session cookie is not
+//	                  marked Secure, for development over plain HTTP)
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
@@ -32,6 +35,7 @@ import (
 	"syscall"
 	"time"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
 )
@@ -178,7 +182,20 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if ready != nil {
 		ready(ln.Addr().String())
 	}
-	return serveOn(ctx, ln, httpapi.New(pool), shutdownTimeout)
+	return serveOn(ctx, ln, httpapi.NewServer(serverDeps(pool, getenv)), shutdownTimeout)
+}
+
+// serverDeps returns the server's settings: the pool, the base domain from
+// VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
+// base domain, localhost, which development reaches over plain HTTP.
+func serverDeps(pool *db.AppPool, getenv func(string) string) httpapi.Deps {
+	domain := baseDomain(getenv)
+	return httpapi.Deps{
+		Pool:          pool,
+		BaseDomain:    domain,
+		SecureCookies: domain != defaultBaseDomain,
+		Hasher:        auth.DefaultHasher,
+	}
 }
 
 // serveOn serves h on ln until ctx ends, and closes ln. Once ctx ends it
```

Run: `go test -race ./cmd/vein-api/`
Expected: PASS, QA's `TestServeAnswersARequestInFlightBeforeItReturns`
included: `/healthz` is served as before.

- [ ] **Step 5: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal/httpapi cmd/vein-api
git commit -m "feat(httpapi): JSON API with the organisation from the host, sessions and sign-in"
```

---

### Task 11: Check roles on every endpoint (AC-06, AC-50, AC-58)

The endpoints that change who may do what, each behind its permission, and
the tests that prove every route in the table checks its access. With this
task, AC-58's last part is done: permissions are enforced on the server for
every endpoint, and every later endpoint joins the same route table, where
`TestAC58EveryRouteChecksAccess` and `TestRoutesMatchTheContract` hold it
to the same rule.

| Method and path | Permission, and where | Records |
|---|---|---|
| `GET /api/v1/roles` | `roles.manage` at any unit | — |
| `POST /api/v1/roles` | `roles.manage` at the root, and every permission bundled there | `role.created` |
| `POST /api/v1/role-assignments` | `roles.manage` at the unit, and every permission of the role there | `role.assigned` |
| `DELETE /api/v1/role-assignments/{id}` | the same, at the assignment's unit | `role.unassigned` |
| `POST /api/v1/people/{id}/invite` | `people.manage` at the person's home unit | `person.invited` (never the code) |

Each handler finds what it acts on before it calls `authorize`, so another
organisation's person, unit or assignment answers 404 `not_found`, exactly
as a missing one does. Inside the organisation, a missing permission
answers 403 `forbidden`. Each change and its audit event share the
request's transaction (A5).

**Files:**
- Create: `src/server/internal/httpapi/roles.go`
- Modify: `src/server/internal/httpapi/routes.go`, `errors.go`, `openapi.json`
- Test: `src/server/internal/httpapi/roles_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/internal/httpapi/roles_test.go`. The matrix is the
story's "role × action matrix" for the actions Plan 2 has; each cell acts on
a person of its own:

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffed is an organisation with a signed-in person for each kind of
// caller the role matrix checks.
type staffed struct {
	orgFixture
	admin, wardAdmin, approver, staff, nobody *client
	adminID                                   string
	adminAssignment                           rbac.Assignment
}

// setUpStaffed signs in, in organisation f:
//   - admin: Org Admin at the root;
//   - wardAdmin: a custom "Ward admin" at Surgery, with roles.manage,
//     people.manage, roster.view and trade.participate;
//   - approver: Approver at Surgery;
//   - staff: Staff at Ward 5A;
//   - nobody: no role at all.
func setUpStaffed(t *testing.T, f orgFixture) staffed {
	t.Helper()
	s := staffed{orgFixture: f}
	admin := f.addPerson(t, "A0001", "Admin", f.org.RootUnitID)
	s.adminID = admin.ID
	s.adminAssignment = f.assign(t, admin.ID, f.org.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin})
	s.admin = f.signedIn(t, admin)
	var wardAdminRole rbac.Role
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		wardAdminRole, err = rbac.CreateRole(context.Background(), tx, "Ward admin",
			[]rbac.Permission{rbac.ManageRoles, rbac.ManagePeople, rbac.ViewRoster, rbac.Trade})
		return err
	})
	for _, p := range []struct {
		to      **client
		staffID string
		unit    string
		role    *rbac.RoleRef
	}{
		{&s.wardAdmin, "W0001", f.surgery.ID, &rbac.RoleRef{CustomID: wardAdminRole.Ref.CustomID}},
		{&s.approver, "P0001", f.surgery.ID, &rbac.RoleRef{Builtin: rbac.Approver}},
		{&s.staff, "S0001", f.ward.ID, &rbac.RoleRef{Builtin: rbac.Staff}},
		{&s.nobody, "X0001", "", nil},
	} {
		person := f.addPerson(t, p.staffID, p.staffID, f.ward.ID)
		if p.role != nil {
			f.assign(t, person.ID, p.unit, *p.role)
		}
		*p.to = f.signedIn(t, person)
	}
	return s
}

// AC-06 and AC-58: a role × action matrix. Each cell acts on a person of its
// own, so no cell depends on another.
func TestAC06TheRoleMatrix(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	type action struct {
		name string
		do   func(t *testing.T, c *client, target people.Person) *http.Response
	}
	actions := []action{
		{"list roles", func(t *testing.T, c *client, _ people.Person) *http.Response {
			return c.do(http.MethodGet, "/api/v1/roles", nil)
		}},
		{"create a role", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Viewer " + target.StaffID, "permissions": []string{"roster.view"}})
		}},
		{"assign Staff in Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": target.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
		}},
		{"assign Approver in Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": target.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}})
		}},
		{"invite a person of Ward 5A", func(t *testing.T, c *client, target people.Person) *http.Response {
			return c.do(http.MethodPost, "/api/v1/people/"+target.ID+"/invite", map[string]any{})
		}},
	}
	// The root person's invite needs people.manage at the root.
	inviteAtRoot := action{"invite a person of the root", func(t *testing.T, c *client, _ people.Person) *http.Response {
		ron := s.addPerson(t, "R"+randomHex(t, 4), "Ron", s.org.RootUnitID)
		return c.do(http.MethodPost, "/api/v1/people/"+ron.ID+"/invite", map[string]any{})
	}}
	actions = append(actions, inviteAtRoot)

	const ok, created, forbidden = http.StatusOK, http.StatusCreated, http.StatusForbidden
	matrix := []struct {
		caller string
		c      *client
		want   []int // one per action, in order
	}{
		{"Org Admin at the root", s.admin, []int{ok, created, created, created, created, created}},
		{"a custom ward admin at Surgery", s.wardAdmin, []int{ok, forbidden, created, forbidden, created, forbidden}},
		{"an Approver at Surgery", s.approver, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
		{"Staff in Ward 5A", s.staff, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
		{"a person with no role", s.nobody, []int{forbidden, forbidden, forbidden, forbidden, forbidden, forbidden}},
	}
	for _, row := range matrix {
		for i, a := range actions {
			t.Run("AC-06/"+row.caller+"/"+a.name, func(t *testing.T) {
				target := s.addPerson(t, "T"+randomHex(t, 4), "Tara", s.ward.ID)
				resp := a.do(t, row.c, target)
				if row.want[i] == forbidden {
					expectError(t, resp, forbidden, "forbidden")
					return
				}
				if b := readBody(t, resp); resp.StatusCode != row.want[i] {
					t.Errorf("%s = %d %s, want %d", a.name, resp.StatusCode, b, row.want[i])
				}
			})
		}
	}

	t.Run("AC-06/an assigned role's permissions apply to the unit's whole subtree", func(t *testing.T) {
		bee := s.addPerson(t, "B"+randomHex(t, 4), "Bee", s.ward.ID)
		beeClient := s.signedIn(t, bee)
		s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": bee.ID, "unitId": s.surgery.ID, "role": map[string]string{"customId": customRoleID(t, s, "People admin", rbac.ManagePeople)}},
			http.StatusCreated)
		below := s.addPerson(t, "C"+randomHex(t, 4), "Cat", s.ward.ID)
		beeClient.mustDo(http.MethodPost, "/api/v1/people/"+below.ID+"/invite", map[string]any{}, http.StatusCreated)
		above := s.addPerson(t, "D"+randomHex(t, 4), "Dee", s.org.RootUnitID)
		expectError(t, beeClient.do(http.MethodPost, "/api/v1/people/"+above.ID+"/invite", map[string]any{}), forbidden, "forbidden")
	})

	t.Run("AC-06/no one removes a role they could not give", func(t *testing.T) {
		tara := s.addPerson(t, "E"+randomHex(t, 4), "Tara", s.ward.ID)
		a := s.assign(t, tara.ID, s.ward.ID, rbac.RoleRef{Builtin: rbac.Approver})
		expectError(t, s.wardAdmin.do(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil), forbidden, "forbidden")
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+a.ID, nil, http.StatusNoContent)
	})

	t.Run("AC-06/the last Org Admin at the root cannot be removed", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+s.adminAssignment.ID, nil),
			http.StatusConflict, "last_org_admin")
	})

	t.Run("AC-06/a custom role is made only of catalogue permissions", func(t *testing.T) {
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Root", "permissions": []string{"org.everything"}}),
			http.StatusUnprocessableEntity, "unknown_permission")
		expectError(t, s.admin.do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Empty", "permissions": []string{}}),
			http.StatusUnprocessableEntity, "no_permissions")
	})
}

// customRoleID creates a custom role with perms through the store and
// returns its ID.
func customRoleID(t *testing.T, s staffed, name string, perms ...rbac.Permission) string {
	t.Helper()
	var r rbac.Role
	testdb.InOrg(t, s.pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		r, err = rbac.CreateRole(context.Background(), tx, name+" "+randomHex(t, 3), perms)
		return err
	})
	return r.Ref.CustomID
}

// AC-58: what belongs to another organisation reads exactly as missing.
func TestAC58RolesOfAnotherOrganisationAreNotFound(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	other := newOrgFixture(t, pool, nil)
	otherPerson := other.addPerson(t, "O0001", "Olga", other.ward.ID)
	otherAssignment := other.assign(t, otherPerson.ID, other.ward.ID, rbac.RoleRef{Builtin: rbac.Staff})
	mine := s.addPerson(t, "M0001", "Mia", s.ward.ID)
	missing := "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"

	tests := []struct {
		name          string
		other, absent func() *http.Response
		status        int
		code          string
	}{
		{"AC-58/assigning another organisation's person",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": otherPerson.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": missing, "unitId": s.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			http.StatusNotFound, "not_found"},
		{"AC-58/assigning at another organisation's unit",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": mine.ID, "unitId": other.ward.ID, "role": map[string]string{"builtin": "staff"}})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/role-assignments", map[string]any{"personId": mine.ID, "unitId": missing, "role": map[string]string{"builtin": "staff"}})
			},
			http.StatusNotFound, "not_found"},
		{"AC-58/removing another organisation's assignment",
			func() *http.Response {
				return s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+otherAssignment.ID, nil)
			},
			func() *http.Response { return s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+missing, nil) },
			http.StatusNotFound, "not_found"},
		{"AC-58/inviting another organisation's person",
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/people/"+otherPerson.ID+"/invite", map[string]any{})
			},
			func() *http.Response {
				return s.admin.do(http.MethodPost, "/api/v1/people/"+missing+"/invite", map[string]any{})
			},
			http.StatusNotFound, "not_found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, a := tc.other(), tc.absent()
			ob, ab := readBody(t, o), readBody(t, a)
			if o.StatusCode != tc.status || a.StatusCode != tc.status || !bytes.Equal(ob, ab) ||
				!strings.Contains(string(ob), `"code":"`+tc.code+`"`) {
				t.Errorf("other organisation's = %d %s, missing = %d %s; want the same %d %s", o.StatusCode, ob, a.StatusCode, ab, tc.status, tc.code)
			}
		})
	}
	t.Run("AC-58/another organisation's assignment is untouched", func(t *testing.T) {
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			_, err := rbac.GetAssignment(context.Background(), tx, otherAssignment.ID)
			return err
		})
	})
}

// AC-50: every change the role and invite endpoints make writes an audit
// event in the same transaction; a refused change writes none.
func TestAC50RoleAndInviteChangesAreAudited(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	tara := s.addPerson(t, "T0001", "Tara", s.ward.ID)

	count := func() int {
		var n int
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n)
		})
		return n
	}
	type event struct {
		ActorKind, ActorPersonID, ActorName, Action, TargetType, TargetLabel, ScopeUnitID string
		Before, After                                                                     json.RawMessage
	}
	last := func() event {
		var e event
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), `
				SELECT actor_kind, coalesce(actor_person_id::text, ''), actor_name, action, target_type, target_label,
				       coalesce(scope_unit_id::text, ''), coalesce(before, 'null'), coalesce(after, 'null')
				FROM audit_events ORDER BY occurred_at DESC LIMIT 1`,
			).Scan(&e.ActorKind, &e.ActorPersonID, &e.ActorName, &e.Action, &e.TargetType, &e.TargetLabel, &e.ScopeUnitID, &e.Before, &e.After)
		})
		return e
	}

	t.Run("AC-50/assigning a role records who, what, where and the new value", func(t *testing.T) {
		b := s.admin.mustDo(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}}, http.StatusCreated)
		a := decodeBody[assignmentBody](t, b)
		e := last()
		if e.ActorKind != "person" || e.ActorPersonID != s.adminID || e.ActorName != "Admin" || e.Action != "role.assigned" ||
			e.TargetType != "role_assignment" || e.TargetLabel != "Tara" || e.ScopeUnitID != s.ward.ID || string(e.Before) != "null" {
			t.Errorf("event = %+v, want Admin's role.assigned of Tara in Ward 5A", e)
		}
		if got := decodeBody[assignmentBody](t, e.After); got != a {
			t.Errorf("after = %+v, want %+v", got, a)
		}
	})
	t.Run("AC-50/removing it records the old value", func(t *testing.T) {
		var id string
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), "SELECT id::text FROM role_assignments WHERE person_id = $1", tara.ID).Scan(&id)
		})
		s.admin.mustDo(http.MethodDelete, "/api/v1/role-assignments/"+id, nil, http.StatusNoContent)
		if e := last(); e.Action != "role.unassigned" || string(e.After) != "null" || !strings.Contains(string(e.Before), id) {
			t.Errorf("event = %+v, want role.unassigned with the assignment as before", e)
		}
	})
	t.Run("AC-50/creating a role and inviting are recorded, without the code", func(t *testing.T) {
		s.admin.mustDo(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Viewer", "permissions": []string{"roster.view"}}, http.StatusCreated)
		if e := last(); e.Action != "role.created" || e.TargetLabel != "Viewer" {
			t.Errorf("event = %+v, want role.created of Viewer", e)
		}
		inv := decodeBody[inviteBody](t, s.admin.mustDo(http.MethodPost, "/api/v1/people/"+tara.ID+"/invite", map[string]any{}, http.StatusCreated))
		e := last()
		if e.Action != "person.invited" || e.TargetLabel != "Tara" || strings.Contains(string(e.After), inv.Code) {
			t.Errorf("event = %+v, want person.invited of Tara without the code %s", e, inv.Code)
		}
	})
	t.Run("AC-50/a refused change records nothing", func(t *testing.T) {
		before := count()
		expectError(t, s.wardAdmin.do(http.MethodPost, "/api/v1/role-assignments",
			map[string]any{"personId": tara.ID, "unitId": s.ward.ID, "role": map[string]string{"builtin": "approver"}}),
			http.StatusForbidden, "forbidden")
		expectError(t, s.admin.do(http.MethodDelete, "/api/v1/role-assignments/"+s.adminAssignment.ID, nil),
			http.StatusConflict, "last_org_admin")
		if after := count(); after != before {
			t.Errorf("audit events went from %d to %d on refused changes", before, after)
		}
	})
}

// AC-58: every route the table declares checks its access: none but the
// public ones answers without a session, and none that needs a permission
// answers a person who holds none.
func TestAC58EveryRouteChecksAccess(t *testing.T) {
	pool := testdb.New(t)
	s := setUpStaffed(t, newOrgFixture(t, pool, nil))
	id := "6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01"
	for _, rt := range routes {
		path := strings.ReplaceAll(rt.path, "{id}", id)
		var body any
		if rt.method == http.MethodPost || rt.method == http.MethodPut {
			body = map[string]any{}
		}
		if rt.access != public {
			t.Run("AC-58/"+rt.method+" "+rt.path+" needs a session", func(t *testing.T) {
				expectError(t, s.client(t).do(rt.method, path, body), http.StatusUnauthorized, "no_session")
			})
		}
		if rt.access == permitted {
			t.Run("AC-58/"+rt.method+" "+rt.path+" refuses a person without "+string(rt.perm), func(t *testing.T) {
				resp := s.nobody.do(rt.method, path, body)
				b := readBody(t, resp)
				if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound &&
					resp.StatusCode != http.StatusBadRequest {
					t.Errorf("%s %s by a person with no role = %d %s, want 403, or 404 or 400 before anything is read", rt.method, path, resp.StatusCode, b)
				}
			})
		}
	}
}
```

Run: `go test ./internal/httpapi/ -run 'TestAC06TheRoleMatrix|TestAC58Roles|TestAC50RoleAndInvite|TestAC58EveryRoute'`
Expected: FAIL to compile: `undefined: assignmentBody`, `inviteBody`. (With
those types alone in place, every role and invite request answers 404
`not_found`, since no such route exists yet.)

- [ ] **Step 2: Write the handlers**

Create `src/server/internal/httpapi/roles.go`:

```go
package httpapi

import (
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// roleRefBody names a role: a built-in one by code, or a custom one by ID.
type roleRefBody struct {
	Builtin  rbac.BuiltinRole `json:"builtin,omitempty"`
	CustomID string           `json:"customId,omitempty"`
}

func (b roleRefBody) ref() rbac.RoleRef {
	return rbac.RoleRef{Builtin: b.Builtin, CustomID: b.CustomID}
}

func roleRefOf(r rbac.RoleRef) roleRefBody {
	return roleRefBody{Builtin: r.Builtin, CustomID: r.CustomID}
}

// roleBody is a role as the API shows it. A built-in role has no name: the
// app names it in the reader's language from its code.
type roleBody struct {
	Role        roleRefBody       `json:"role"`
	Name        string            `json:"name,omitempty"`
	Permissions []rbac.Permission `json:"permissions"`
}

func listRoles(c *call) (int, any, error) {
	if err := c.authorizeAnywhere(); err != nil {
		return 0, nil, err
	}
	roles, err := rbac.ListRoles(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	out := make([]roleBody, 0, len(roles))
	for _, r := range roles {
		out = append(out, roleBody{Role: roleRefOf(r.Ref), Name: r.Name, Permissions: r.Permissions})
	}
	return http.StatusOK, out, nil
}

type newRoleBody struct {
	Name        string            `json:"name"`
	Permissions []rbac.Permission `json:"permissions"`
}

// createRole adds a custom role (AC-06). A role applies wherever it is
// assigned, so creating one needs roles.manage at the root, and every
// permission it bundles there: nobody bundles what they do not hold.
func createRole(c *call) (int, any, error) {
	var in newRoleBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	// An unknown permission is a mistake in the request, not an escalation.
	for _, p := range in.Permissions {
		if !rbac.Known(p) {
			return 0, nil, rbac.ErrUnknownPermission
		}
	}
	root, err := c.root()
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(root); err != nil {
		return 0, nil, err
	}
	if err := c.grants.CheckGrantable(c.tree, root, in.Permissions); err != nil {
		return 0, nil, err
	}
	r, err := rbac.CreateRole(c.ctx, c.tx, in.Name, in.Permissions)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "role.created", TargetType: "role", TargetID: r.Ref.CustomID, TargetLabel: r.Name,
		ScopeUnitID: root, After: map[string]any{"name": r.Name, "permissions": r.Permissions}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, roleBody{Role: roleRefOf(r.Ref), Name: r.Name, Permissions: r.Permissions}, nil
}

type newAssignmentBody struct {
	PersonID string      `json:"personId"`
	UnitID   string      `json:"unitId"`
	Role     roleRefBody `json:"role"`
}

type assignmentBody struct {
	ID       string      `json:"id"`
	PersonID string      `json:"personId"`
	UnitID   string      `json:"unitId"`
	Role     roleRefBody `json:"role"`
}

func assignmentOf(a rbac.Assignment) assignmentBody {
	return assignmentBody{ID: a.ID, PersonID: a.PersonID, UnitID: a.UnitID, Role: roleRefOf(a.Role)}
}

// assignRole gives a person a role at a unit (AC-06). It needs roles.manage
// at the unit and every permission of the role there (no escalation).
func assignRole(c *call) (int, any, error) {
	var in newAssignmentBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	if err := c.authorize(in.UnitID); err != nil {
		return 0, nil, err
	}
	perms, err := rbac.RolePermissions(c.ctx, c.tx, in.Role.ref())
	if err != nil {
		return 0, nil, err
	}
	if err := c.grants.CheckGrantable(c.tree, in.UnitID, perms); err != nil {
		return 0, nil, err
	}
	a, err := rbac.Assign(c.ctx, c.tx, in.PersonID, in.UnitID, in.Role.ref())
	if err != nil {
		return 0, nil, err
	}
	if err := c.recordAssignment("role.assigned", a, nil, assignmentOf(a)); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, assignmentOf(a), nil
}

// unassignRole removes an assignment. Like assigning, it needs roles.manage
// at the assignment's unit and every permission of its role there, so no one
// removes a role they could not have given.
func unassignRole(c *call) (int, any, error) {
	a, err := rbac.GetAssignment(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(a.UnitID); err != nil {
		return 0, nil, err
	}
	perms, err := rbac.RolePermissions(c.ctx, c.tx, a.Role)
	if err != nil {
		return 0, nil, err
	}
	if err := c.grants.CheckGrantable(c.tree, a.UnitID, perms); err != nil {
		return 0, nil, err
	}
	if _, err := rbac.Unassign(c.ctx, c.tx, a.ID); err != nil {
		return 0, nil, err
	}
	if err := c.recordAssignment("role.unassigned", a, assignmentOf(a), nil); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

type inviteBody struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// invitePerson gives a person a new one-time code to sign in with (AC-09),
// for whoever holds people.manage at the person's home unit to hand over.
// The code is shown once, in this response, and never recorded.
func invitePerson(c *call) (int, any, error) {
	p, err := people.Get(c.ctx, c.tx, c.r.PathValue("id"))
	if err != nil {
		return 0, nil, err
	}
	if err := c.authorize(p.HomeUnitID); err != nil {
		return 0, nil, err
	}
	code, expires, err := auth.Invite(c.ctx, c.tx, c.srv.Hasher, p.ID, c.now)
	if err != nil {
		return 0, nil, err
	}
	if err := c.record(audit.Event{Action: "person.invited", TargetType: "person", TargetID: p.ID, TargetLabel: p.Name,
		ScopeUnitID: p.HomeUnitID, After: map[string]string{"code_expires_at": expires.UTC().Format(time.RFC3339)}}); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, inviteBody{Code: code, ExpiresAt: expires.UTC()}, nil
}

// root returns the ID of the organisation's root unit.
func (c *call) root() (string, error) {
	var id string
	err := c.tx.QueryRow(c.ctx, "SELECT id::text FROM units WHERE parent_id IS NULL").Scan(&id)
	return id, err
}

// record appends ev to the audit log, made by the signed-in person, in the
// request's transaction.
func (c *call) record(ev audit.Event) error {
	return audit.Record(c.ctx, c.tx, audit.Person(c.principal.PersonID), ev)
}

// recordAssignment records a change to assignment a, labelled with its
// person's name.
func (c *call) recordAssignment(action string, a rbac.Assignment, before, after any) error {
	p, err := people.Get(c.ctx, c.tx, a.PersonID)
	if err != nil {
		return err
	}
	return c.record(audit.Event{Action: action, TargetType: "role_assignment", TargetID: a.ID, TargetLabel: p.Name,
		ScopeUnitID: a.UnitID, Before: before, After: after})
}
```

Add the routes to the table:

```diff
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -19,6 +19,11 @@ var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/session", access: signedIn, handle: getSession},
 	{method: http.MethodDelete, path: "/api/v1/session", access: signedIn, handle: signOut},
 	{method: http.MethodPut, path: "/api/v1/session/password", access: signedIn, handle: setPassword},
+	{method: http.MethodGet, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, handle: listRoles},
+	{method: http.MethodPost, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, handle: createRole},
+	{method: http.MethodPost, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, handle: assignRole},
+	{method: http.MethodDelete, path: "/api/v1/role-assignments/{id}", access: permitted, perm: rbac.ManageRoles, handle: unassignRole},
+	{method: http.MethodPost, path: "/api/v1/people/{id}/invite", access: permitted, perm: rbac.ManagePeople, handle: invitePerson},
 }
 
 // orgBody is the public face of the organisation the host names.
```

Map the new refusals; `rbac.ErrEscalation` answers as any other missing
permission:

```diff
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -9,6 +9,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/names"
+	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
 
 // apiError is an error the API answers with a status and a stable code, which
@@ -54,6 +55,14 @@ var refusals = []refusal{
 	{auth.ErrPasswordInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "password_invalid"}},
 	{auth.ErrPasswordIsStaffID, &apiError{status: http.StatusUnprocessableEntity, code: "password_is_staff_id"}},
 	{auth.ErrNoSession, errNoSession},
+	{auth.ErrInactive, &apiError{status: http.StatusConflict, code: "person_inactive"}},
+	{rbac.ErrEscalation, errForbidden},
+	{rbac.ErrUnknownPermission, &apiError{status: http.StatusUnprocessableEntity, code: "unknown_permission"}},
+	{rbac.ErrNoPermissions, &apiError{status: http.StatusUnprocessableEntity, code: "no_permissions"}},
+	{rbac.ErrUnknownRole, &apiError{status: http.StatusUnprocessableEntity, code: "unknown_role"}},
+	{rbac.ErrDuplicateRoleName, &apiError{status: http.StatusConflict, code: "role_name_taken"}},
+	{rbac.ErrAlreadyAssigned, &apiError{status: http.StatusConflict, code: "already_assigned"}},
+	{rbac.ErrLastOrgAdmin, &apiError{status: http.StatusConflict, code: "last_org_admin"}},
 	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
 	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
 	{db.ErrNotFound, errNotFound},
```

Document the routes in the contract:

```diff
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -5,7 +5,11 @@
     "version": "1",
     "description": "The JSON API of Vein. Every request names its organisation by its host, <slug>.<base domain>. Every operation declares who may call it in x-vein-access (public, signedIn, member or permitted) and, when permitted, the permission in x-vein-permission; internal/httpapi's TestRoutesMatchTheContract keeps them equal to the server's route table. Errors are {\"error\":{\"code\",\"params\"}}; the app translates the code."
   },
-  "servers": [{ "url": "/api/v1" }],
+  "servers": [
+    {
+      "url": "/api/v1"
+    }
+  ],
   "paths": {
     "/org": {
       "get": {
@@ -13,8 +17,19 @@
         "x-vein-access": "public",
         "summary": "The organisation the host names",
         "responses": {
-          "200": { "description": "The organisation", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Org" } } } },
-          "404": { "$ref": "#/components/responses/Error" }
+          "200": {
+            "description": "The organisation",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "$ref": "#/components/schemas/Org"
+                }
+              }
+            }
+          },
+          "404": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       }
     },
@@ -23,11 +38,26 @@
         "operationId": "signIn",
         "x-vein-access": "public",
         "summary": "Sign in with staff ID and password",
-        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SignIn" } } } },
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/SignIn"
+              }
+            }
+          }
+        },
         "responses": {
-          "200": { "$ref": "#/components/responses/Session" },
-          "401": { "$ref": "#/components/responses/Error" },
-          "429": { "$ref": "#/components/responses/Error" }
+          "200": {
+            "$ref": "#/components/responses/Session"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "429": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       },
       "get": {
@@ -35,8 +65,12 @@
         "x-vein-access": "signedIn",
         "summary": "The signed-in person",
         "responses": {
-          "200": { "$ref": "#/components/responses/Session" },
-          "401": { "$ref": "#/components/responses/Error" }
+          "200": {
+            "$ref": "#/components/responses/Session"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       },
       "delete": {
@@ -44,8 +78,12 @@
         "x-vein-access": "signedIn",
         "summary": "Sign out",
         "responses": {
-          "204": { "description": "Signed out" },
-          "401": { "$ref": "#/components/responses/Error" }
+          "204": {
+            "description": "Signed out"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       }
     },
@@ -54,11 +92,26 @@
         "operationId": "signInWithCode",
         "x-vein-access": "public",
         "summary": "Sign in for the first time with staff ID and one-time code (AC-09)",
-        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SignInWithCode" } } } },
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/SignInWithCode"
+              }
+            }
+          }
+        },
         "responses": {
-          "200": { "$ref": "#/components/responses/Session" },
-          "401": { "$ref": "#/components/responses/Error" },
-          "429": { "$ref": "#/components/responses/Error" }
+          "200": {
+            "$ref": "#/components/responses/Session"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "429": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       }
     },
@@ -67,84 +120,536 @@
         "operationId": "setPassword",
         "x-vein-access": "signedIn",
         "summary": "Set a password; the current one is required once set",
-        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/SetPassword" } } } },
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/SetPassword"
+              }
+            }
+          }
+        },
+        "responses": {
+          "200": {
+            "$ref": "#/components/responses/Session"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "422": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
+    },
+    "/roles": {
+      "get": {
+        "operationId": "listRoles",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roles.manage",
+        "summary": "The built-in and custom roles (roles.manage at any unit)",
         "responses": {
-          "200": { "$ref": "#/components/responses/Session" },
-          "401": { "$ref": "#/components/responses/Error" },
-          "403": { "$ref": "#/components/responses/Error" },
-          "422": { "$ref": "#/components/responses/Error" }
+          "200": {
+            "description": "The roles",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "type": "array",
+                  "items": {
+                    "$ref": "#/components/schemas/Role"
+                  }
+                }
+              }
+            }
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      },
+      "post": {
+        "operationId": "createRole",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roles.manage",
+        "summary": "Create a custom role from any set of permissions (AC-06); needs roles.manage and every one of them at the root",
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/NewRole"
+              }
+            }
+          }
+        },
+        "responses": {
+          "201": {
+            "description": "The role",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "$ref": "#/components/schemas/Role"
+                }
+              }
+            }
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "409": {
+            "$ref": "#/components/responses/Error"
+          },
+          "422": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
+    },
+    "/role-assignments": {
+      "post": {
+        "operationId": "assignRole",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roles.manage",
+        "summary": "Give a person a role at a unit and its subtree (AC-06); needs roles.manage and every permission of the role there",
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/NewAssignment"
+              }
+            }
+          }
+        },
+        "responses": {
+          "201": {
+            "description": "The assignment",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "$ref": "#/components/schemas/Assignment"
+                }
+              }
+            }
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "404": {
+            "$ref": "#/components/responses/Error"
+          },
+          "409": {
+            "$ref": "#/components/responses/Error"
+          },
+          "422": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
+    },
+    "/role-assignments/{id}": {
+      "delete": {
+        "operationId": "unassignRole",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "roles.manage",
+        "summary": "Remove an assignment; needs roles.manage and every permission of its role at its unit",
+        "parameters": [
+          {
+            "name": "id",
+            "in": "path",
+            "required": true,
+            "schema": {
+              "type": "string",
+              "format": "uuid"
+            }
+          }
+        ],
+        "responses": {
+          "204": {
+            "description": "Removed"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "404": {
+            "$ref": "#/components/responses/Error"
+          },
+          "409": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
+    },
+    "/people/{id}/invite": {
+      "post": {
+        "operationId": "invitePerson",
+        "x-vein-access": "permitted",
+        "x-vein-permission": "people.manage",
+        "summary": "Give a person a new one-time code (AC-09); needs people.manage at their home unit",
+        "parameters": [
+          {
+            "name": "id",
+            "in": "path",
+            "required": true,
+            "schema": {
+              "type": "string",
+              "format": "uuid"
+            }
+          }
+        ],
+        "responses": {
+          "201": {
+            "description": "The code, shown once",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "$ref": "#/components/schemas/Invite"
+                }
+              }
+            }
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "404": {
+            "$ref": "#/components/responses/Error"
+          },
+          "409": {
+            "$ref": "#/components/responses/Error"
+          }
         }
       }
     }
   },
   "components": {
     "responses": {
-      "Error": { "description": "A refusal", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Error" } } } },
-      "Session": { "description": "The signed-in person", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Session" } } } }
+      "Error": {
+        "description": "A refusal",
+        "content": {
+          "application/json": {
+            "schema": {
+              "$ref": "#/components/schemas/Error"
+            }
+          }
+        }
+      },
+      "Session": {
+        "description": "The signed-in person",
+        "content": {
+          "application/json": {
+            "schema": {
+              "$ref": "#/components/schemas/Session"
+            }
+          }
+        }
+      }
     },
     "schemas": {
       "Error": {
         "type": "object",
-        "required": ["error"],
+        "required": [
+          "error"
+        ],
         "properties": {
           "error": {
             "type": "object",
-            "required": ["code"],
+            "required": [
+              "code"
+            ],
             "properties": {
-              "code": { "type": "string" },
-              "params": { "type": "object", "additionalProperties": true }
+              "code": {
+                "type": "string"
+              },
+              "params": {
+                "type": "object",
+                "additionalProperties": true
+              }
             }
           }
         }
       },
       "Org": {
         "type": "object",
-        "required": ["name", "slug"],
-        "properties": { "name": { "type": "string" }, "slug": { "type": "string" } }
+        "required": [
+          "name",
+          "slug"
+        ],
+        "properties": {
+          "name": {
+            "type": "string"
+          },
+          "slug": {
+            "type": "string"
+          }
+        }
       },
       "Person": {
         "type": "object",
-        "required": ["id", "staffId", "name"],
-        "properties": { "id": { "type": "string", "format": "uuid" }, "staffId": { "type": "string" }, "name": { "type": "string" } }
+        "required": [
+          "id",
+          "staffId",
+          "name"
+        ],
+        "properties": {
+          "id": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "staffId": {
+            "type": "string"
+          },
+          "name": {
+            "type": "string"
+          }
+        }
       },
       "Grant": {
         "type": "object",
-        "required": ["unitId", "permissions"],
+        "required": [
+          "unitId",
+          "permissions"
+        ],
         "properties": {
-          "unitId": { "type": "string", "format": "uuid" },
-          "permissions": { "type": "array", "items": { "$ref": "#/components/schemas/Permission" } }
+          "unitId": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "permissions": {
+            "type": "array",
+            "items": {
+              "$ref": "#/components/schemas/Permission"
+            }
+          }
         }
       },
       "Permission": {
         "type": "string",
-        "enum": ["roster.view", "trade.participate", "trade.approve", "vacancy.post", "shift.reassign", "rule.override", "roster.manage", "audit.view", "org.manage", "people.manage", "roles.manage"]
+        "enum": [
+          "roster.view",
+          "trade.participate",
+          "trade.approve",
+          "vacancy.post",
+          "shift.reassign",
+          "rule.override",
+          "roster.manage",
+          "audit.view",
+          "org.manage",
+          "people.manage",
+          "roles.manage"
+        ]
       },
       "Session": {
         "type": "object",
-        "required": ["person", "passwordSet", "grants"],
+        "required": [
+          "person",
+          "passwordSet",
+          "grants"
+        ],
         "properties": {
-          "person": { "$ref": "#/components/schemas/Person" },
-          "passwordSet": { "type": "boolean" },
-          "grants": { "type": "array", "items": { "$ref": "#/components/schemas/Grant" } }
+          "person": {
+            "$ref": "#/components/schemas/Person"
+          },
+          "passwordSet": {
+            "type": "boolean"
+          },
+          "grants": {
+            "type": "array",
+            "items": {
+              "$ref": "#/components/schemas/Grant"
+            }
+          }
         }
       },
       "SignIn": {
         "type": "object",
-        "required": ["staffId", "password"],
+        "required": [
+          "staffId",
+          "password"
+        ],
         "additionalProperties": false,
-        "properties": { "staffId": { "type": "string" }, "password": { "type": "string" } }
+        "properties": {
+          "staffId": {
+            "type": "string"
+          },
+          "password": {
+            "type": "string"
+          }
+        }
       },
       "SignInWithCode": {
         "type": "object",
-        "required": ["staffId", "code"],
+        "required": [
+          "staffId",
+          "code"
+        ],
         "additionalProperties": false,
-        "properties": { "staffId": { "type": "string" }, "code": { "type": "string" } }
+        "properties": {
+          "staffId": {
+            "type": "string"
+          },
+          "code": {
+            "type": "string"
+          }
+        }
       },
       "SetPassword": {
         "type": "object",
-        "required": ["password"],
+        "required": [
+          "password"
+        ],
         "additionalProperties": false,
-        "properties": { "currentPassword": { "type": "string" }, "password": { "type": "string" } }
+        "properties": {
+          "currentPassword": {
+            "type": "string"
+          },
+          "password": {
+            "type": "string"
+          }
+        }
+      },
+      "RoleRef": {
+        "type": "object",
+        "description": "Exactly one of builtin and customId.",
+        "properties": {
+          "builtin": {
+            "type": "string",
+            "enum": [
+              "staff",
+              "approver",
+              "rule_override",
+              "roster_manager",
+              "org_admin"
+            ]
+          },
+          "customId": {
+            "type": "string",
+            "format": "uuid"
+          }
+        }
+      },
+      "Role": {
+        "type": "object",
+        "required": [
+          "role",
+          "permissions"
+        ],
+        "properties": {
+          "role": {
+            "$ref": "#/components/schemas/RoleRef"
+          },
+          "name": {
+            "type": "string",
+            "description": "A custom role's name; a built-in role has none."
+          },
+          "permissions": {
+            "type": "array",
+            "items": {
+              "$ref": "#/components/schemas/Permission"
+            }
+          }
+        }
+      },
+      "NewRole": {
+        "type": "object",
+        "required": [
+          "name",
+          "permissions"
+        ],
+        "additionalProperties": false,
+        "properties": {
+          "name": {
+            "type": "string"
+          },
+          "permissions": {
+            "type": "array",
+            "items": {
+              "$ref": "#/components/schemas/Permission"
+            }
+          }
+        }
+      },
+      "NewAssignment": {
+        "type": "object",
+        "required": [
+          "personId",
+          "unitId",
+          "role"
+        ],
+        "additionalProperties": false,
+        "properties": {
+          "personId": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "unitId": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "role": {
+            "$ref": "#/components/schemas/RoleRef"
+          }
+        }
+      },
+      "Assignment": {
+        "type": "object",
+        "required": [
+          "id",
+          "personId",
+          "unitId",
+          "role"
+        ],
+        "properties": {
+          "id": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "personId": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "unitId": {
+            "type": "string",
+            "format": "uuid"
+          },
+          "role": {
+            "$ref": "#/components/schemas/RoleRef"
+          }
+        }
+      },
+      "Invite": {
+        "type": "object",
+        "required": [
+          "code",
+          "expiresAt"
+        ],
+        "properties": {
+          "code": {
+            "type": "string"
+          },
+          "expiresAt": {
+            "type": "string",
+            "format": "date-time"
+          }
+        }
       }
     }
   }
```

Run: `go test -race ./internal/httpapi/ -v`
Expected: PASS, every `AC-06/…`, `AC-50/…` and `AC-58/…` subtest included.
Remove `CheckGrantable` from `assignRole` and
`AC-06/a custom ward admin at Surgery/assign Approver in Ward 5A` and
`AC-50/a refused change records nothing` fail; remove `authorize` from any
handler and `TestAC58EveryRouteChecksAccess` answers 500 for that route.

- [ ] **Step 3: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal/httpapi
git commit -m "feat(httpapi): role, assignment and invite endpoints, each checked and audited"
```

---

### Task 12: Link LINE with explicit consent (AC-09, AC-50)

AC-09's last server part: after the first sign-in the person is asked to
link LINE, and linking requires explicit consent. There is no network to
LINE here, so the LINE side sits behind `line.Provider`:
- the API tests use a fake provider;
- the LINE Login v2.1 client, `line.LoginClient`, is tested against a local
  server that answers in the shapes LINE's reference documents.

The client has not been run against the live LINE service, so treat it as
**unverified against LINE itself**: Plan 6's pilot links a real account
with the pilot's channel before go-live.

The flow:
1. The app shows the prompt with an "I agree" checkbox. `POST
   /api/v1/line/link` with `{"consent": true}` records the consent and its
   time in `line_link_requests`, bound to the session, with a random state
   whose SHA-256 alone is stored. It answers LINE's consent screen.
   Without consent: 422 `consent_required`. Without a channel: 503
   `line_unavailable`.
2. LINE sends the browser back to `GET /api/v1/line/callback?code&state`.
   The state works once, within ten minutes, and only for the session that
   consented. LINE confirms the code (token endpoint, then the verify
   endpoint for the ID token's `sub`). The link is stored with the consent
   time, and the browser goes back to `/link-line?result=linked`, or
   `cancelled`, `taken` or `failed`.
3. `DELETE /api/v1/line/link` unlinks. `GET /api/v1/session` now says
   `lineLinked`, which the app uses to ask (Task 14).

Linking and unlinking are audited, by the person, without the LINE user
ID, which is personal data. Plan 2 reads one channel from
`VEIN_LINE_CHANNEL_ID` and `VEIN_LINE_CHANNEL_SECRET` (see Decisions);
Plan 3's settings move it per organisation.

**Files:**
- Create: `src/server/internal/db/migrations/0010_line.sql`,
  `src/server/internal/line/login.go`, `src/server/internal/line/store.go`,
  `src/server/internal/httpapi/line.go`
- Modify: `src/server/internal/db/migration_pins_test.go`,
  `src/server/internal/httpapi/api.go` (`Deps.LINE`, redirects),
  `routes.go` (routes, `lineLinked`), `errors.go`, `openapi.json`,
  `fixture_test.go` (`withLINE`), `src/server/cmd/vein-api/main.go`
- Test: `src/server/internal/line/login_test.go`, `store_test.go`,
  `src/server/internal/httpapi/line_test.go`,
  `src/server/cmd/vein-api/serve_api_test.go`

- [ ] **Step 1: Write the failing tests for the LINE package**

Create `src/server/internal/line/login_test.go`. `lineServer` answers as
LINE Login v2.1 does, and fails the test on a request LINE would refuse:

```go
package line_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
)

const (
	channelID     = "1660000000"
	channelSecret = "c0ffee0123456789abcdef0123456789"
	redirectURI   = "https://wattana.vein.example/api/v1/line/callback"
	lineUser      = "U4af4980629f9b4d4b3d7c4f2a2b4c6d8"
)

// lineServer answers as LINE Login v2.1 does, in the shapes its reference
// documents (https://developers.line.biz/en/reference/line-login/): the
// token endpoint turns a code into tokens, and the verify endpoint turns an
// ID token into its claims. It fails the test on a request LINE would
// refuse.
type lineServer struct {
	t                *testing.T
	code, idToken    string
	aud, sub         string
	tokenStatus      int
	tokens, verifies int
}

func (s *lineServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		s.t.Errorf("%s %s with %q, want a form POST", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
	}
	if err := r.ParseForm(); err != nil {
		s.t.Fatal(err)
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/oauth2/v2.1/token":
		s.tokens++
		want := url.Values{"grant_type": {"authorization_code"}, "code": {s.code}, "redirect_uri": {redirectURI},
			"client_id": {channelID}, "client_secret": {channelSecret}}
		if r.PostForm.Encode() != want.Encode() {
			s.t.Errorf("token form = %q, want %q", r.PostForm.Encode(), want.Encode())
		}
		if s.tokenStatus != 0 {
			w.WriteHeader(s.tokenStatus)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"invalid authorization code"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"bNl4YEFPI/hjFWhTqexp4MuEw5YPs","expires_in":2592000,"id_token":"` + s.idToken +
			`","refresh_token":"Aa1FdeggRhTnPNNpxr8p","scope":"openid","token_type":"Bearer"}`))
	case "/oauth2/v2.1/verify":
		s.verifies++
		if r.PostForm.Get("id_token") != s.idToken || r.PostForm.Get("client_id") != channelID {
			s.t.Errorf("verify form = %q", r.PostForm.Encode())
		}
		_, _ = w.Write([]byte(`{"iss":"https://access.line.me","sub":"` + s.sub + `","aud":"` + s.aud +
			`","exp":1504169092,"iat":1504263657,"amr":["pwd"]}`))
	default:
		http.NotFound(w, r)
	}
}

func newClient(t *testing.T, s *lineServer) *line.LoginClient {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
		TokenEndpoint: srv.URL + "/oauth2/v2.1/token", VerifyEndpoint: srv.URL + "/oauth2/v2.1/verify", HTTP: srv.Client()}
}

func TestAC09AuthorizeURLAsksLINEForTheUserIDOnly(t *testing.T) {
	c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret}
	u, err := url.Parse(c.AuthorizeURL("st4te", redirectURI))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != line.AuthorizeEndpoint {
		t.Errorf("endpoint = %s, want %s", u.Scheme+"://"+u.Host+u.Path, line.AuthorizeEndpoint)
	}
	want := url.Values{"response_type": {"code"}, "client_id": {channelID}, "redirect_uri": {redirectURI},
		"state": {"st4te"}, "scope": {"openid"}}
	if u.Query().Encode() != want.Encode() {
		t.Errorf("query = %q, want %q", u.Query().Encode(), want.Encode())
	}
	if strings.Contains(u.String(), channelSecret) {
		t.Error("the authorize URL carries the channel secret")
	}
}

func TestAC09UserIDExchangesTheCodeAndVerifiesTheToken(t *testing.T) {
	s := &lineServer{t: t, code: "abcd1234", idToken: "eyJhbGciOiJIUzI1NiJ9.e30.sig", aud: channelID, sub: lineUser}
	got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI)
	if err != nil || got != lineUser {
		t.Fatalf("UserID = %q, %v; want %s", got, err, lineUser)
	}
	if s.tokens != 1 || s.verifies != 1 {
		t.Errorf("token calls %d, verify calls %d; want one each", s.tokens, s.verifies)
	}
}

func TestUserIDRefusesWhatLINEDoesNotConfirm(t *testing.T) {
	tests := []struct {
		name string
		s    lineServer
	}{
		{"LINE refuses the code", lineServer{code: "abcd1234", tokenStatus: http.StatusBadRequest}},
		{"a token for another channel", lineServer{code: "abcd1234", idToken: "x.y.z", aud: "1999999999", sub: lineUser}},
		{"no user ID in the token", lineServer{code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: ""}},
		{"no ID token at all", lineServer{code: "abcd1234", idToken: "", aud: channelID, sub: lineUser}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.s
			s.t = t
			_, err := newClient(t, &s).UserID(context.Background(), "abcd1234", redirectURI)
			if !errors.Is(err, line.ErrExchange) {
				t.Errorf("UserID = %v, want ErrExchange", err)
			}
			if err != nil && strings.Contains(err.Error(), channelSecret) {
				t.Errorf("error %q carries the channel secret", err)
			}
		})
	}
	t.Run("LINE cannot be reached", func(t *testing.T) {
		c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
			TokenEndpoint: "http://127.0.0.1:1/oauth2/v2.1/token"}
		if _, err := c.UserID(context.Background(), "abcd1234", redirectURI); !errors.Is(err, line.ErrExchange) {
			t.Errorf("UserID = %v, want ErrExchange", err)
		}
	})
}
```

Create `src/server/internal/line/store_test.go`:

```go
package line_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

var t0 = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// signedIn is an organisation with two people, each signed in.
type signedIn struct {
	org        org.Org
	ann, bee   people.Person
	annS, beeS auth.Session
}

func newSignedIn(t *testing.T, pool *db.AppPool) signedIn {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	s := signedIn{org: o}
	h := auth.Hasher{Memory: 64, Time: 1, Threads: 1}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		for _, p := range []struct {
			to      *people.Person
			session *auth.Session
			staffID string
		}{{&s.ann, &s.annS, "N1"}, {&s.bee, &s.beeS, "N2"}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.staffID, Name: p.staffID,
				TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID}); err != nil {
				return err
			}
			code, _, err := auth.Invite(ctx, tx, h, p.to.ID, t0)
			if err != nil {
				return err
			}
			if *p.session, err = auth.SignInWithCode(ctx, tx, h, p.staffID, code, t0); err != nil {
				return err
			}
		}
		return nil
	})
	return s
}

func TestAC09ALinkNeedsConsentFromTheSameSession(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)

	var state string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		state, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0)
		return err
	})

	claim := func(sessionID, state string, at time.Time) (line.Request, error) {
		var r line.Request
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			r, err = line.Claim(ctx, tx, sessionID, state, at)
			return err
		})
		return r, err
	}
	t.Run("AC-09/the request records when the person consented", func(t *testing.T) {
		r, err := claim(s.annS.ID, state, t0.Add(time.Minute))
		if err != nil || r.PersonID != s.ann.ID || !r.ConsentedAt.Equal(t0) {
			t.Errorf("Claim = %+v, %v; want Ann, consented at %v", r, err, t0)
		}
	})
	for _, tc := range []struct {
		name      string
		sessionID string
		state     string
		at        time.Time
	}{
		{"AC-09/another session cannot use the state", s.beeS.ID, state, t0.Add(time.Minute)},
		{"AC-09/the state is good for ten minutes", s.annS.ID, state, t0.Add(line.RequestLifetime)},
		{"AC-09/an unknown state links nothing", s.annS.ID, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", t0},
		{"AC-09/a malformed state links nothing", s.annS.ID, "not a state", t0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := claim(tc.sessionID, tc.state, tc.at); !errors.Is(err, line.ErrUnknownState) {
				t.Errorf("Claim = %v, want ErrUnknownState", err)
			}
		})
	}
	t.Run("AC-09/a state works once", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := line.Claim(ctx, tx, s.annS.ID, state, t0.Add(time.Minute))
			return err
		})
		if _, err := claim(s.annS.ID, state, t0.Add(time.Minute)); !errors.Is(err, line.ErrUnknownState) {
			t.Errorf("second Claim = %v, want ErrUnknownState", err)
		}
	})
}

func TestAC09LinksAndUnlinks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)
	const annLINE = "U00000000000000000000000000000001"

	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		return line.Link(ctx, tx, s.ann.ID, annLINE, t0, t0.Add(time.Minute))
	})
	t.Run("AC-09/the person is linked", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			linked, err := line.Linked(ctx, tx, s.ann.ID)
			if err != nil || !linked {
				t.Errorf("Linked = %v, %v; want true", linked, err)
			}
			return nil
		})
	})
	t.Run("AC-09/one LINE account links one person of an organisation", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return line.Link(ctx, tx, s.bee.ID, annLINE, t0, t0)
		})
		if !errors.Is(err, line.ErrAlreadyLinked) {
			t.Errorf("Link Bee to Ann's account = %v, want ErrAlreadyLinked", err)
		}
		testdb.NoDatabaseError(t, err)
	})
	t.Run("AC-58/another organisation may link the same LINE account to its own person", func(t *testing.T) {
		other := newSignedIn(t, pool)
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			return line.Link(ctx, tx, other.ann.ID, annLINE, t0, t0)
		})
	})
	t.Run("AC-58/linking another organisation's person is not found", func(t *testing.T) {
		other := newSignedIn(t, pool)
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			return line.Link(ctx, tx, other.bee.ID, "U00000000000000000000000000000002", t0, t0)
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Link = %v, want ErrNotFound", err)
		}
	})
	t.Run("AC-09/unlinking removes the link once", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			for i, want := range []bool{true, false} {
				removed, err := line.Unlink(ctx, tx, s.ann.ID)
				if err != nil || removed != want {
					t.Errorf("Unlink #%d = %v, %v; want %v", i+1, removed, err, want)
				}
			}
			return nil
		})
	})
}
```

Run: `go test ./internal/line/`
Expected: FAIL to compile: `no non-test Go files` in `internal/line`.

- [ ] **Step 2: Add the tables, the client and the store**

Create `src/server/internal/db/migrations/0010_line.sql`:

```sql
-- Linking LINE (AC-09). After the first sign-in, a person is asked to link
-- their LINE account, so that notifications can reach them there (Plans 5
-- and 9); linking needs their explicit consent. These tables follow the
-- server README's tenancy rules.
--
-- line_link_requests holds one consented, unfinished link: the person said
-- yes in Vein and was sent to LINE's consent screen. The state sent with
-- them is random; only its SHA-256 is stored, and it is good for one return
-- from LINE, within ten minutes, to the session that asked. Ending the
-- session ends the request.
CREATE TABLE line_link_requests (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_link_requests_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    session_id   uuid NOT NULL,
    state_hash   bytea NOT NULL CONSTRAINT line_link_requests_state_hash_length CHECK (octet_length(state_hash) = 32),
    consented_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    CONSTRAINT line_link_requests_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT line_link_requests_state_unique UNIQUE (org_id, state_hash),
    CONSTRAINT line_link_requests_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT line_link_requests_session_fk FOREIGN KEY (org_id, session_id) REFERENCES sessions (org_id, id) ON DELETE CASCADE
);

-- What the foreign keys look up when a person or a session is deleted.
CREATE INDEX line_link_requests_person ON line_link_requests (org_id, person_id);
CREATE INDEX line_link_requests_session ON line_link_requests (org_id, session_id);

ALTER TABLE line_link_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_link_requests
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- line_links holds each person's linked LINE account: the user ID LINE gave
-- for it, when the person consented, and when the link was made. A LINE
-- account links to at most one person of an organisation. The user ID is
-- personal data: it stays out of the audit log, and PDPA deletion (Plan 9)
-- deletes the row.
CREATE TABLE line_links (
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_links_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    line_user_id text NOT NULL CONSTRAINT line_links_user_id_format CHECK (line_user_id ~ '^U[0-9a-f]{32}$'),
    consented_at timestamptz NOT NULL,
    linked_at    timestamptz NOT NULL,
    CONSTRAINT line_links_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT line_links_user_unique UNIQUE (org_id, line_user_id),
    CONSTRAINT line_links_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

ALTER TABLE line_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_links
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
```

Pin it:

```diff
--- a/src/server/internal/db/migration_pins_test.go
+++ b/src/server/internal/db/migration_pins_test.go
@@ -25,6 +25,7 @@ var migrationPins = map[string]string{
 	"0007_auth.sql":           "f8973ad5b25601c621fa939f691ce1ab691e1ad67680ddf22e5fcf65312752c4",
 	"0008_audit.sql":          "c88b5033a42aac499be4f2968c47cb1441f2ee17fe2560d28886e86dc638fd85",
 	"0009_rbac.sql":           "f1eb0722940d21b77aa2d3ddf66963791333314b7879574ca94348f67dbb6d73",
+	"0010_line.sql":           "67ed21dbf2418a2b4884d84aa78c0dd53b544a09305e3d921349823ba846bc84",
 }
 
 func TestEmbeddedMigrationsMatchTheirPins(t *testing.T) {
```

Create `src/server/internal/line/login.go`:

```go
// Package line links people's LINE accounts (AC-09): the consent flow with
// LINE Login, and the links it makes. Sending messages through LINE comes
// with notifications (Plans 5 and 9).
package line

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Provider is LINE Login, or a stand-in for it in tests.
type Provider interface {
	// AuthorizeURL returns the address of LINE's consent screen, which sends
	// the person back to redirectURI with a code and the given state.
	AuthorizeURL(state, redirectURI string) string
	// UserID exchanges the code LINE sent back to redirectURI for the LINE
	// user ID of the person who consented.
	UserID(ctx context.Context, code, redirectURI string) (string, error)
}

// LINE Login v2.1 endpoints
// (https://developers.line.biz/en/reference/line-login/).
const (
	AuthorizeEndpoint = "https://access.line.me/oauth2/v2.1/authorize"
	TokenEndpoint     = "https://api.line.me/oauth2/v2.1/token"
	VerifyEndpoint    = "https://api.line.me/oauth2/v2.1/verify"
)

// ErrExchange reports that LINE did not turn a code into a user ID: the code
// was wrong, used or old, or LINE could not be reached. Its text never
// carries a token or the channel secret.
var ErrExchange = errors.New("LINE did not confirm the sign-in")

// userIDFormat is the form of a LINE user ID.
var userIDFormat = regexp.MustCompile(`^U[0-9a-f]{32}$`)

// LoginClient is LINE Login for one channel. Its endpoints default to LINE's;
// tests point them at a server that answers as LINE does.
type LoginClient struct {
	ChannelID     string
	ChannelSecret string
	// The endpoints; empty means LINE's own.
	AuthorizeEndpoint, TokenEndpoint, VerifyEndpoint string
	// HTTP sends the requests; nil means a client with a 10-second timeout.
	HTTP *http.Client
}

// AuthorizeURL returns LINE's consent screen for the channel, asking only
// for the openid scope: Vein needs the user ID, nothing else.
func (c *LoginClient) AuthorizeURL(state, redirectURI string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {c.ChannelID},
		"redirect_uri":  {redirectURI},
		"state":         {state},
		"scope":         {"openid"},
	}
	return or(c.AuthorizeEndpoint, AuthorizeEndpoint) + "?" + q.Encode()
}

// UserID exchanges code for an ID token at the token endpoint, has LINE
// verify the token for the channel, and returns its subject, the user ID.
// Every failure returns an error wrapping ErrExchange.
func (c *LoginClient) UserID(ctx context.Context, code, redirectURI string) (string, error) {
	var token struct {
		IDToken string `json:"id_token"`
	}
	if err := c.post(ctx, or(c.TokenEndpoint, TokenEndpoint), url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {c.ChannelID},
		"client_secret": {c.ChannelSecret},
	}, &token); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	if token.IDToken == "" {
		return "", fmt.Errorf("token: no ID token: %w", ErrExchange)
	}
	var claims struct {
		Sub string `json:"sub"`
		Aud string `json:"aud"`
	}
	if err := c.post(ctx, or(c.VerifyEndpoint, VerifyEndpoint), url.Values{
		"id_token":  {token.IDToken},
		"client_id": {c.ChannelID},
	}, &claims); err != nil {
		return "", fmt.Errorf("verify: %w", err)
	}
	if claims.Aud != c.ChannelID || !userIDFormat.MatchString(claims.Sub) {
		return "", fmt.Errorf("verify: the token is not for this channel, or has no user ID: %w", ErrExchange)
	}
	return claims.Sub, nil
}

// post sends form to endpoint and decodes a 200 response's JSON into v.
func (c *LoginClient) post(ctx context.Context, endpoint string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// The error names the endpoint only; the form is in the body.
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	defer func() { _ = resp.Body.Close() }() // read in full below, or failed reading
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	if resp.StatusCode != http.StatusOK {
		// LINE's error body names the error, never a secret.
		return fmt.Errorf("%w: status %d", ErrExchange, resp.StatusCode)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: %v", ErrExchange, err)
	}
	return nil
}

func or(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
```

Create `src/server/internal/line/store.go`:

```go
package line

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// RequestLifetime is how long a person has to come back from LINE's consent
// screen.
const RequestLifetime = 10 * time.Minute

// Errors returned by the store, besides db.ErrNotFound.
var (
	// ErrUnknownState reports a return from LINE whose state names no live
	// request of the session: unknown, used, expired or another session's.
	ErrUnknownState = errors.New("no link request matches")
	// ErrAlreadyLinked reports a LINE account linked to another person of
	// the organisation.
	ErrAlreadyLinked = errors.New("this LINE account is linked to another person")
)

// Request is a consented link request, claimed on the person's return.
type Request struct {
	PersonID    string
	ConsentedAt time.Time
}

// Begin records, in the organisation tx is scoped to, that person personID,
// signed in with session sessionID, consented at now to link LINE, and
// returns the state to send to LINE, which only this session can use, once,
// within RequestLifetime. A person or session that is not the
// organisation's returns an error wrapping db.ErrNotFound.
func Begin(ctx context.Context, tx pgx.Tx, personID, sessionID string, now time.Time) (string, error) {
	for _, id := range []string{personID, sessionID} {
		if err := db.CheckID(id); err != nil {
			return "", fmt.Errorf("begin LINE link: %w", err)
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("begin LINE link: %w", err)
	}
	state := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(state))
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, personID, sessionID, sum[:], now, now.Add(RequestLifetime))
		return writeError(err)
	})
	if err != nil {
		return "", fmt.Errorf("begin LINE link: %w", err)
	}
	return state, nil
}

// Claim finds and deletes the request state names for session sessionID in
// the organisation tx is scoped to, and returns it. A state that is
// malformed, unknown, used, expired at now, or another session's returns
// ErrUnknownState.
func Claim(ctx context.Context, tx pgx.Tx, sessionID, state string, now time.Time) (Request, error) {
	if db.CheckID(sessionID) != nil || len(state) != base64.RawURLEncoding.EncodedLen(32) {
		return Request{}, ErrUnknownState
	}
	sum := sha256.Sum256([]byte(state))
	var r Request
	err := tx.QueryRow(ctx, `
		DELETE FROM line_link_requests
		WHERE state_hash = $1 AND session_id = $2 AND expires_at > $3
		RETURNING person_id::text, consented_at`, sum[:], sessionID, now,
	).Scan(&r.PersonID, &r.ConsentedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, ErrUnknownState
	}
	if err != nil {
		return Request{}, fmt.Errorf("claim LINE link request: %w", err)
	}
	return r, nil
}

// Link records, in the organisation tx is scoped to, that person personID's
// LINE user ID is userID, consented to at consentedAt and linked at now,
// replacing any earlier link of theirs. A LINE account another person of
// the organisation has linked returns ErrAlreadyLinked. It writes in a
// savepoint, so a refusal leaves tx usable.
func Link(ctx context.Context, tx pgx.Tx, personID, userID string, consentedAt, now time.Time) error {
	if err := db.CheckID(personID); err != nil {
		return fmt.Errorf("link LINE: %w", err)
	}
	if !userIDFormat.MatchString(userID) {
		return fmt.Errorf("link LINE: %w", ErrExchange)
	}
	err := db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (org_id, person_id) DO UPDATE
			SET line_user_id = EXCLUDED.line_user_id, consented_at = EXCLUDED.consented_at, linked_at = EXCLUDED.linked_at`,
			personID, userID, consentedAt, now)
		return writeError(err)
	})
	if err != nil {
		return fmt.Errorf("link LINE: %w", err)
	}
	return nil
}

// Unlink removes person personID's link in the organisation tx is scoped
// to, and reports whether there was one.
func Unlink(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	tag, err := tx.Exec(ctx, "DELETE FROM line_links WHERE person_id = $1", personID)
	if err != nil {
		return false, fmt.Errorf("unlink LINE: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// Linked reports whether person personID has LINE linked, in the
// organisation tx is scoped to.
func Linked(ctx context.Context, tx pgx.Tx, personID string) (bool, error) {
	if db.CheckID(personID) != nil {
		return false, nil
	}
	var linked bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM line_links WHERE person_id = $1)", personID).Scan(&linked); err != nil {
		return false, fmt.Errorf("LINE linked: %w", err)
	}
	return linked, nil
}

// writeError returns the package's error for a write the LINE tables'
// constraints refused, nil for nil, and err itself for any other failure,
// which callers log and never show.
func writeError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.ConstraintViolated(err, "line_links_user_unique"):
		return ErrAlreadyLinked
	case db.ConstraintViolated(err, "line_links_person_fk"), db.ConstraintViolated(err, "line_link_requests_person_fk"):
		return fmt.Errorf("person: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "line_link_requests_session_fk"):
		return fmt.Errorf("session: %w", db.ErrNotFound)
	case db.ConstraintViolated(err, "line_links_org_id_fkey"), db.ConstraintViolated(err, "line_link_requests_org_id_fkey"):
		return fmt.Errorf("organisation: %w", db.ErrNotFound)
	}
	return err
}
```

Run: `go test -race ./internal/line/ ./internal/db/ -v -run 'TestAC09|TestUserID|TestAC58EveryTable|TestEmbeddedMigrations'`
Expected: PASS.

- [ ] **Step 3: Write the failing API tests**

Add `withLINE` to the API test fixture:

```diff
--- a/src/server/internal/httpapi/fixture_test.go
+++ b/src/server/internal/httpapi/fixture_test.go
@@ -18,6 +18,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
@@ -94,6 +95,13 @@ func newOrgFixture(t *testing.T, pool *db.AppPool, table []route) orgFixture {
 	return f
 }
 
+// withLINE returns the fixture with its server answering LINE linking
+// through p.
+func (f orgFixture) withLINE(p line.Provider) orgFixture {
+	f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now, LINE: p}, routes)
+	return f
+}
+
 // addPerson commits a person at home in unit home.
 func (f orgFixture) addPerson(t *testing.T, staffID, name, home string) people.Person {
 	t.Helper()
```

Create `src/server/internal/httpapi/line_test.go`:

```go
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// fakeLINE stands in for LINE Login: its consent screen is a URL carrying
// the state, and it confirms a code of the form "code-for-<user ID>".
type fakeLINE struct{}

func (fakeLINE) AuthorizeURL(state, redirectURI string) string {
	return "https://line.test/authorize?" + url.Values{"state": {state}, "redirect_uri": {redirectURI}}.Encode()
}

func (fakeLINE) UserID(_ context.Context, code, _ string) (string, error) {
	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
		return id, nil
	}
	return "", fmt.Errorf("fake LINE: unknown code: %w", line.ErrExchange)
}

// lineUserID returns a LINE user ID made from n.
func lineUserID(n int) string { return fmt.Sprintf("U%032x", n) }

// startLink consents for c and returns the state LINE was given, and the
// redirect URI.
func startLink(t *testing.T, c *client) (state, redirectURI string) {
	t.Helper()
	b := decodeBody[authorizeBody](t, c.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
	u, err := url.Parse(b.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state"), u.Query().Get("redirect_uri")
}

// comeBack follows LINE's redirect back to the callback with query q, and
// returns where the server sends the browser.
func comeBack(t *testing.T, c *client, q url.Values) string {
	t.Helper()
	resp := c.do(http.MethodGet, "/api/v1/line/callback?"+q.Encode(), nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback = %d %s, want 303", resp.StatusCode, readBody(t, resp))
	}
	return resp.Header.Get("Location")
}

func linked(t *testing.T, c *client) bool {
	t.Helper()
	return decodeBody[sessionBody](t, c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)).LineLinked
}

// AC-09: after the first sign-in the person is asked to link LINE, and
// linking requires their explicit consent.
func TestAC09LinkingLINENeedsExplicitConsent(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})

	t.Run("AC-09/after the first sign-in, the session says LINE is not linked, so the app asks", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0001", "Ann", f.ward.ID))
		if linked(t, c) {
			t.Error("lineLinked = true for a new person")
		}
	})
	t.Run("AC-09/without consent nothing starts", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0002", "Bee", f.ward.ID))
		for _, body := range []any{map[string]bool{"consent": false}, map[string]any{}} {
			expectError(t, c.do(http.MethodPost, "/api/v1/line/link", body), http.StatusUnprocessableEntity, "consent_required")
		}
	})
	t.Run("AC-09/with consent, the person goes to LINE and comes back linked, with the consent recorded", func(t *testing.T) {
		cat := f.addPerson(t, "N0003", "Cat", f.ward.ID)
		c := f.signedIn(t, cat)
		consentAt := f.clock.Now()
		state, redirectURI := startLink(t, c)
		if want := "http://" + f.host + "/api/v1/line/callback"; redirectURI != want {
			t.Errorf("redirect URI = %q, want %q", redirectURI, want)
		}
		f.clock.advance(2 * time.Minute)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineLinked {
			t.Errorf("callback sends the browser to %q, want %q", got, lineLinked)
		}
		if !linked(t, c) {
			t.Error("lineLinked = false after linking")
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var userID string
			var consented, at time.Time
			if err := tx.QueryRow(context.Background(), "SELECT line_user_id, consented_at, linked_at FROM line_links WHERE person_id = $1",
				cat.ID).Scan(&userID, &consented, &at); err != nil {
				return err
			}
			if userID != lineUserID(3) || !consented.Equal(consentAt) || !at.Equal(f.clock.Now()) {
				t.Errorf("link = %s consented %v linked %v; want %s consented %v linked %v", userID, consented, at, lineUserID(3), consentAt, f.clock.Now())
			}
			return nil
		})
	})
	t.Run("AC-09/declining at LINE links nothing", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0004", "Dee", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"error": {"access_denied"}, "state": {state}}); got != lineCancelled {
			t.Errorf("callback sends the browser to %q, want %q", got, lineCancelled)
		}
		if linked(t, c) {
			t.Error("lineLinked = true after declining")
		}
	})
	t.Run("AC-09/a state from another session links nothing", func(t *testing.T) {
		eve := f.signedIn(t, f.addPerson(t, "N0005", "Eve", f.ward.ID))
		fay := f.signedIn(t, f.addPerson(t, "N0006", "Fay", f.ward.ID))
		state, _ := startLink(t, eve)
		if got := comeBack(t, fay, url.Values{"code": {"code-for-" + lineUserID(6)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if linked(t, eve) || linked(t, fay) {
			t.Error("someone was linked by another session's state")
		}
	})
	t.Run("AC-09/a code LINE does not confirm links nothing, and the state is used up", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0007", "Gus", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"forged"}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(7)}, "state": {state}}); got != lineFailed {
			t.Errorf("reusing the state sends the browser to %q, want %q", got, lineFailed)
		}
	})
	t.Run("AC-09/a LINE account linked to another person is refused", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0008", "Hal", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(3)}, "state": {state}}); got != lineTaken {
			t.Errorf("callback sends the browser to %q, want %q", got, lineTaken)
		}
	})
	t.Run("AC-09/the person can unlink", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "N0009", "Ida", f.ward.ID))
		state, _ := startLink(t, c)
		comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(9)}, "state": {state}})
		c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
		if linked(t, c) {
			t.Error("lineLinked = true after unlinking")
		}
	})
	t.Run("AC-09/without a LINE channel, linking is unavailable", func(t *testing.T) {
		g := newOrgFixture(t, pool, nil) // no LINE provider
		c := g.signedIn(t, g.addPerson(t, "N0010", "Jo", g.ward.ID))
		expectError(t, c.do(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}), http.StatusServiceUnavailable, "line_unavailable")
	})
	t.Run("AC-58/a state of another organisation's session links nothing", func(t *testing.T) {
		other := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
		otherClient := other.signedIn(t, other.addPerson(t, "N0011", "Kim", other.ward.ID))
		state, _ := startLink(t, otherClient)
		mine := f.signedIn(t, f.addPerson(t, "N0012", "Lee", f.ward.ID))
		if got := comeBack(t, mine, url.Values{"code": {"code-for-" + lineUserID(12)}, "state": {state}}); got != lineFailed {
			t.Errorf("callback sends the browser to %q, want %q", got, lineFailed)
		}
	})
}

// AC-50: linking and unlinking LINE are recorded, by the person, without
// their LINE user ID.
func TestAC50LINELinksAreAudited(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil).withLINE(fakeLINE{})
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.signedIn(t, ann)
	state, _ := startLink(t, c)
	comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}})
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent)
	c.mustDo(http.MethodDelete, "/api/v1/line/link", nil, http.StatusNoContent) // nothing left to unlink

	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			"SELECT action || ' by ' || actor_name || ' of ' || target_label || ' ' || coalesce(after::text, '') FROM audit_events ORDER BY occurred_at")
		if err != nil {
			return err
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(got) != 2 || !strings.HasPrefix(got[0], "person.line_linked by Ann of Ann ") || got[1] != "person.line_unlinked by Ann of Ann " {
			t.Errorf("audit events = %q, want one line_linked and one line_unlinked, by Ann", got)
		}
		for _, e := range got {
			if strings.Contains(e, lineUserID(1)) {
				t.Errorf("event %q carries the LINE user ID", e)
			}
		}
		return nil
	})
}
```

Run: `go test ./internal/httpapi/ -run 'LINE'`
Expected: FAIL to compile: `undefined: authorizeBody`, `lineLinked`, and
`unknown field LINE in struct literal of type Deps`.

- [ ] **Step 4: Write the LINE endpoints**

Create `src/server/internal/httpapi/line.go`:

```go
package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
)

// The answers the LINE callback sends the browser back to the app with.
const (
	lineLinked    = "/link-line?result=linked"
	lineCancelled = "/link-line?result=cancelled"
	lineTaken     = "/link-line?result=taken"
	lineFailed    = "/link-line?result=failed"
)

type startLinkBody struct {
	// Consent must be true: the person ticked "I agree" (AC-09).
	Consent bool `json:"consent"`
}

type authorizeBody struct {
	AuthorizeURL string `json:"authorizeUrl"`
}

// startLineLink records the person's consent and returns LINE's consent
// screen to send them to. Without consent nothing starts.
func startLineLink(c *call) (int, any, error) {
	var in startLinkBody
	if err := c.decode(&in); err != nil {
		return 0, nil, err
	}
	if !in.Consent {
		return 0, nil, errConsentRequired
	}
	if c.srv.LINE == nil {
		return 0, nil, errLINEUnavailable
	}
	state, err := line.Begin(c.ctx, c.tx, c.principal.PersonID, c.principal.SessionID, c.now)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, authorizeBody{AuthorizeURL: c.srv.LINE.AuthorizeURL(state, c.lineRedirectURI())}, nil
}

// finishLineLink is where LINE sends the browser back. It claims the
// session's request by its state, so the state works once and only for the
// session that consented, has LINE confirm the code, and links the person.
// Every outcome sends the browser back to the app's LINE page; a failure's
// cause goes to the log.
func finishLineLink(c *call) (int, any, error) {
	q := c.r.URL.Query()
	back := func(to string) (int, any, error) { return http.StatusSeeOther, redirect{location: to}, nil }
	if c.srv.LINE == nil {
		return back(lineFailed)
	}
	req, err := line.Claim(c.ctx, c.tx, c.principal.SessionID, q.Get("state"), c.now)
	if errors.Is(err, line.ErrUnknownState) {
		return back(lineFailed)
	}
	if err != nil {
		return 0, nil, err
	}
	// LINE sends error=access_denied when the person declines there.
	if q.Get("error") != "" || q.Get("code") == "" {
		return back(lineCancelled)
	}
	userID, err := c.srv.LINE.UserID(c.ctx, q.Get("code"), c.lineRedirectURI())
	if err != nil {
		slog.WarnContext(c.ctx, "api: LINE did not confirm a link", "err", err)
		return back(lineFailed)
	}
	if err := line.Link(c.ctx, c.tx, req.PersonID, userID, req.ConsentedAt, c.now); errors.Is(err, line.ErrAlreadyLinked) {
		return back(lineTaken)
	} else if err != nil {
		return 0, nil, err
	}
	// The LINE user ID is personal data; the event records the consent only.
	if err := c.record(audit.Event{Action: "person.line_linked", TargetType: "person", TargetID: req.PersonID,
		TargetLabel: c.principal.Name, After: map[string]string{"consented_at": req.ConsentedAt.UTC().Format(time.RFC3339)}}); err != nil {
		return 0, nil, err
	}
	return back(lineLinked)
}

// unlinkLine removes the person's LINE link, if they have one.
func unlinkLine(c *call) (int, any, error) {
	removed, err := line.Unlink(c.ctx, c.tx, c.principal.PersonID)
	if err != nil {
		return 0, nil, err
	}
	if removed {
		if err := c.record(audit.Event{Action: "person.line_unlinked", TargetType: "person", TargetID: c.principal.PersonID,
			TargetLabel: c.principal.Name}); err != nil {
			return 0, nil, err
		}
	}
	return http.StatusNoContent, nil, nil
}

// lineRedirectURI is where LINE sends the browser back: the callback on the
// organisation's own host, over HTTPS wherever cookies are Secure.
func (c *call) lineRedirectURI() string {
	scheme := "http"
	if c.srv.SecureCookies {
		scheme = "https"
	}
	return scheme + "://" + c.r.Host + "/api/v1/line/callback"
}
```

Give `Deps` the provider, and let a handler answer with a redirect:

```diff
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -18,6 +18,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
@@ -46,6 +47,9 @@ type Deps struct {
 	Hasher auth.Hasher
 	// Now returns the current time; nil means time.Now.
 	Now func() time.Time
+	// LINE is LINE Login, for linking accounts; nil answers linking with 503
+	// line_unavailable.
+	LINE line.Provider
 }
 
 // NewServer returns the handler for all of Vein: GET /healthz and the JSON
@@ -163,16 +167,25 @@ func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
 	for _, ck := range c.cookies {
 		http.SetCookie(w, ck)
 	}
-	switch {
-	case refusal != nil:
+	if refusal != nil {
 		s.fail(ctx, w, r, rt, refusal)
-	case body == nil:
+		return
+	}
+	switch b := body.(type) {
+	case nil:
+		w.WriteHeader(status)
+	case redirect:
+		w.Header().Set("Location", b.location)
 		w.WriteHeader(status)
 	default:
 		writeJSON(w, status, body)
 	}
 }
 
+// redirect is a handler's answer that sends the browser to location, a path
+// of the app, with the handler's status.
+type redirect struct{ location string }
+
 // run checks the caller's access and runs the handler.
 func (c *call) run() (int, any, error) {
 	if ck, err := c.r.Cookie(sessionCookie); err == nil {
```

Add the routes, and `lineLinked` to the session body:

```diff
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -5,6 +5,7 @@ import (
 	"net/http"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
 )
@@ -24,6 +25,9 @@ var routes = []route{
 	{method: http.MethodPost, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, handle: assignRole},
 	{method: http.MethodDelete, path: "/api/v1/role-assignments/{id}", access: permitted, perm: rbac.ManageRoles, handle: unassignRole},
 	{method: http.MethodPost, path: "/api/v1/people/{id}/invite", access: permitted, perm: rbac.ManagePeople, handle: invitePerson},
+	{method: http.MethodPost, path: "/api/v1/line/link", access: member, handle: startLineLink},
+	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink},
+	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
 }
 
 // orgBody is the public face of the organisation the host names.
@@ -42,9 +46,12 @@ func getOrg(c *call) (int, any, error) {
 
 // sessionBody is the signed-in person, as the app needs them.
 type sessionBody struct {
-	Person      personBody  `json:"person"`
-	PasswordSet bool        `json:"passwordSet"`
-	Grants      []grantBody `json:"grants"`
+	Person      personBody `json:"person"`
+	PasswordSet bool       `json:"passwordSet"`
+	// LineLinked is false until the person links LINE; the app then asks
+	// them to (AC-09).
+	LineLinked bool        `json:"lineLinked"`
+	Grants     []grantBody `json:"grants"`
 }
 
 type personBody struct {
@@ -64,9 +71,14 @@ func (c *call) session(p auth.Principal) (sessionBody, error) {
 	if err != nil {
 		return sessionBody{}, err
 	}
+	linked, err := line.Linked(c.ctx, c.tx, p.PersonID)
+	if err != nil {
+		return sessionBody{}, err
+	}
 	b := sessionBody{
 		Person:      personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
 		PasswordSet: p.PasswordSet,
+		LineLinked:  linked,
 		Grants:      make([]grantBody, 0, len(grants)),
 	}
 	for _, g := range grants {
```

```diff
--- a/src/server/internal/httpapi/errors.go
+++ b/src/server/internal/httpapi/errors.go
@@ -32,6 +32,8 @@ var (
 	errBadOrigin            = &apiError{status: http.StatusForbidden, code: "bad_origin"}
 	errUnsupportedMediaType = &apiError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"}
 	errWrongPassword        = &apiError{status: http.StatusForbidden, code: "wrong_password"}
+	errConsentRequired      = &apiError{status: http.StatusUnprocessableEntity, code: "consent_required"}
+	errLINEUnavailable      = &apiError{status: http.StatusServiceUnavailable, code: "line_unavailable"}
 	errInternal             = &apiError{status: http.StatusInternalServerError, code: "internal"}
 	errUnavailable          = &apiError{status: http.StatusServiceUnavailable, code: "unavailable"}
 )
```

```diff
--- a/src/server/internal/httpapi/openapi.json
+++ b/src/server/internal/httpapi/openapi.json
@@ -338,6 +338,107 @@
           }
         }
       }
+    },
+    "/line/link": {
+      "post": {
+        "operationId": "startLineLink",
+        "x-vein-access": "member",
+        "summary": "With the person's explicit consent, start linking LINE (AC-09); answers LINE's consent screen to send them to",
+        "requestBody": {
+          "required": true,
+          "content": {
+            "application/json": {
+              "schema": {
+                "$ref": "#/components/schemas/StartLineLink"
+              }
+            }
+          }
+        },
+        "responses": {
+          "200": {
+            "description": "Where to send the browser",
+            "content": {
+              "application/json": {
+                "schema": {
+                  "$ref": "#/components/schemas/LineAuthorize"
+                }
+              }
+            }
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          },
+          "422": {
+            "$ref": "#/components/responses/Error"
+          },
+          "503": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      },
+      "delete": {
+        "operationId": "unlinkLine",
+        "x-vein-access": "member",
+        "summary": "Unlink LINE",
+        "responses": {
+          "204": {
+            "description": "Unlinked, or never linked"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
+    },
+    "/line/callback": {
+      "get": {
+        "operationId": "finishLineLink",
+        "x-vein-access": "member",
+        "summary": "Where LINE sends the browser back; redirects to /link-line?result=linked|cancelled|taken|failed",
+        "parameters": [
+          {
+            "name": "state",
+            "in": "query",
+            "required": true,
+            "schema": {
+              "type": "string"
+            }
+          },
+          {
+            "name": "code",
+            "in": "query",
+            "required": false,
+            "schema": {
+              "type": "string"
+            }
+          },
+          {
+            "name": "error",
+            "in": "query",
+            "required": false,
+            "schema": {
+              "type": "string"
+            }
+          }
+        ],
+        "responses": {
+          "303": {
+            "description": "Back to the app's LINE page"
+          },
+          "401": {
+            "$ref": "#/components/responses/Error"
+          },
+          "403": {
+            "$ref": "#/components/responses/Error"
+          }
+        }
+      }
     }
   },
   "components": {
@@ -462,6 +563,7 @@
         "required": [
           "person",
           "passwordSet",
+          "lineLinked",
           "grants"
         ],
         "properties": {
@@ -471,6 +573,9 @@
           "passwordSet": {
             "type": "boolean"
           },
+          "lineLinked": {
+            "type": "boolean"
+          },
           "grants": {
             "type": "array",
             "items": {
@@ -650,6 +755,31 @@
             "format": "date-time"
           }
         }
+      },
+      "StartLineLink": {
+        "type": "object",
+        "required": [
+          "consent"
+        ],
+        "additionalProperties": false,
+        "properties": {
+          "consent": {
+            "type": "boolean",
+            "description": "Must be true: the person agreed to link LINE."
+          }
+        }
+      },
+      "LineAuthorize": {
+        "type": "object",
+        "required": [
+          "authorizeUrl"
+        ],
+        "properties": {
+          "authorizeUrl": {
+            "type": "string",
+            "format": "uri"
+          }
+        }
       }
     }
   }
```

Run: `go test -race ./internal/httpapi/ -v -run 'LINE|TestRoutesMatch|TestAC58EveryRoute'`
Expected: PASS, every `AC-09/…`, `AC-50/…` and `AC-58/…` subtest included.

- [ ] **Step 5: Read the channel in vein-api**

Add `TestServerDepsReadsTheLINEChannel` to
`src/server/cmd/vein-api/serve_api_test.go`, and make `serverDeps` read the
channel, refusing a half-set pair before it connects:

```diff
--- a/src/server/cmd/vein-api/serve_api_test.go
+++ b/src/server/cmd/vein-api/serve_api_test.go
@@ -7,6 +7,7 @@ import (
 	"strings"
 	"testing"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
 )
@@ -51,9 +52,26 @@ func TestServerDepsMarksCookiesSecureOffLocalhost(t *testing.T) {
 		{nil, "localhost", false},
 		{map[string]string{"VEIN_BASE_DOMAIN": "vein.example"}, "vein.example", true},
 	} {
-		d := serverDeps(nil, envOf(tc.env))
-		if d.BaseDomain != tc.domain || d.SecureCookies != tc.secure {
-			t.Errorf("serverDeps(%v) = domain %q, secure %v; want %q, %v", tc.env, d.BaseDomain, d.SecureCookies, tc.domain, tc.secure)
+		d, err := serverDeps(nil, envOf(tc.env))
+		if err != nil || d.BaseDomain != tc.domain || d.SecureCookies != tc.secure {
+			t.Errorf("serverDeps(%v) = domain %q, secure %v, %v; want %q, %v", tc.env, d.BaseDomain, d.SecureCookies, err, tc.domain, tc.secure)
+		}
+	}
+}
+
+func TestServerDepsReadsTheLINEChannel(t *testing.T) {
+	d, err := serverDeps(nil, envOf(map[string]string{"VEIN_LINE_CHANNEL_ID": "1660000000", "VEIN_LINE_CHANNEL_SECRET": "s3cret"}))
+	c, ok := d.LINE.(*line.LoginClient)
+	if err != nil || !ok || c.ChannelID != "1660000000" || c.ChannelSecret != "s3cret" {
+		t.Errorf("serverDeps with a channel = %+v, %v; want a LoginClient for it", d.LINE, err)
+	}
+	if d, err := serverDeps(nil, envOf(nil)); err != nil || d.LINE != nil {
+		t.Errorf("serverDeps without a channel = %+v, %v; want no LINE provider", d.LINE, err)
+	}
+	for _, half := range []map[string]string{{"VEIN_LINE_CHANNEL_ID": "1660000000"}, {"VEIN_LINE_CHANNEL_SECRET": "s3cret"}} {
+		_, err := serverDeps(nil, envOf(half))
+		if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "1660000000") {
+			t.Errorf("serverDeps(%v) = %v, want a refusal that names the variables only", half, err)
 		}
 	}
 }
```

```diff
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -6,7 +6,9 @@
 //	                  as the application role from VEIN_DATABASE_URL; each
 //	                  organisation is served at <slug>.<VEIN_BASE_DOMAIN>
 //	                  (default localhost, where the session cookie is not
-//	                  marked Secure, for development over plain HTTP)
+//	                  marked Secure, for development over plain HTTP); LINE
+//	                  linking uses the LINE Login channel in
+//	                  VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET, if set
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
@@ -38,6 +40,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
+	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 )
 
 // shutdownTimeout bounds how long serve waits for requests in flight once
@@ -167,10 +170,15 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if err != nil {
 		return err
 	}
+	deps, err := serverDeps(nil, getenv)
+	if err != nil {
+		return err
+	}
 	pool, err := db.OpenApp(ctx, url)
 	if err != nil {
 		return err
 	}
+	deps.Pool = pool
 	// Deferred before serveOn runs, so the pool outlives the shutdown that
 	// waits for requests using it.
 	defer pool.Close()
@@ -182,20 +190,31 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if ready != nil {
 		ready(ln.Addr().String())
 	}
-	return serveOn(ctx, ln, httpapi.NewServer(serverDeps(pool, getenv)), shutdownTimeout)
+	return serveOn(ctx, ln, httpapi.NewServer(deps), shutdownTimeout)
 }
 
 // serverDeps returns the server's settings: the pool, the base domain from
-// VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
-// base domain, localhost, which development reaches over plain HTTP.
-func serverDeps(pool *db.AppPool, getenv func(string) string) httpapi.Deps {
+// VEIN_BASE_DOMAIN, Secure session cookies everywhere but on the default
+// base domain, localhost, which development reaches over plain HTTP, and the
+// LINE Login channel from VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET.
+// Without both, LINE linking answers that it is unavailable; with only one,
+// serverDeps refuses, naming the variables and never their values.
+func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, error) {
 	domain := baseDomain(getenv)
-	return httpapi.Deps{
+	d := httpapi.Deps{
 		Pool:          pool,
 		BaseDomain:    domain,
 		SecureCookies: domain != defaultBaseDomain,
 		Hasher:        auth.DefaultHasher,
 	}
+	id, secret := getenv("VEIN_LINE_CHANNEL_ID"), getenv("VEIN_LINE_CHANNEL_SECRET")
+	switch {
+	case id != "" && secret != "":
+		d.LINE = &line.LoginClient{ChannelID: id, ChannelSecret: secret}
+	case id != "" || secret != "":
+		return httpapi.Deps{}, errors.New("VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET must be set together")
+	}
+	return d, nil
 }
 
 // serveOn serves h on ln until ctx ends, and closes ln. Once ctx ends it
```

Run: `go test -race ./cmd/vein-api/`
Expected: PASS.

- [ ] **Step 6: Run every check and commit**

Run: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`

```bash
git add internal cmd/vein-api
git commit -m "feat(line): link LINE with explicit consent through LINE Login"
```

---

### Task 13: Serve the React app from vein-api (enabler)

The app's scaffold, built as a Next.js static export, and `vein-api` serving
it on the same origin as the API, so there is no CORS and the session cookie
needs no `Domain` (decision A0). The app shows the hospital the address
names, in Thai by default with an English choice. AC-11 itself is Plan 5's,
so this task claims none of it. Task 14 adds the sign-in screens.

Re-checked on 2026-10-08 against the product owner's frontend decision
([raw](../raw/2026-10-08-frontend-nextjs-decision.md)): Next.js (App Router)
as a static export with TanStack Query replaces Vite and React Router.
Decisions A0, A1, A2, A5 and A6 are unchanged.

- **Stack (decision of 2026-10-08):** Next.js 16 App Router with
  `output: 'export'`, React 19, TanStack Query 5, i18next with
  react-i18next, Tailwind CSS 4 (through `@tailwindcss/postcss`), Vitest 5
  with Testing Library and jsdom, ESLint 10 (typescript-eslint strict
  type-checked, react-hooks, `@next/eslint-plugin-next`; `next lint` is gone
  in Next 16), Prettier, openapi-typescript and openapi-fetch (A6), pnpm 10
  with a committed lockfile. Every version is pinned exactly, as `npm view`
  reported it on 2026-10-08. Three pins differ from the decision's table:
  `jsdom` 29.1.1, because 30.x needs Node 22.22.2 or newer; `typescript`
  5.9.3, because openapi-typescript 7.13 needs TypeScript 5 and
  typescript-eslint 8.71 below 6.1; `@types/node` 22, for Node 22. The
  decision's shadcn/ui, `nuqs` and `openapi-react-query` are not used by
  Plan 2's five plain screens, so they arrive with the first screen that
  needs them (Plans 3 and 5).
- **Routes are files.** `app/<route>/page.tsx` only names a route and
  renders a screen from `src/screens/`; every screen is a Client Component
  that loads its data from the API through TanStack Query. A static export
  has no Server Actions, `cookies()`, route handlers, middleware or dynamic
  segments; detail screens in later plans take their ID in the query string
  (`/shifts/detail?id=…`). Never name a folder `src/pages`: beside a root
  `app/`, `next build` fails with "`pages` and `app` directories should be
  under the same folder".
- **Production:** `pnpm build` writes `src/web/out`: one HTML file per route
  (`sign-in.html` for `/sign-in`), `404.html`, the payload files Next's
  client fetches when it navigates (`sign-in.txt`, `sign-in/__next.*.txt`),
  and hashed scripts and styles under `_next/static/`. `vein-api` reads it
  from `VEIN_WEB_DIR` when it starts and serves, for GET and HEAD:
  - a path as the page `<path>.html` or `<path>/index.html` (`/` is
    `index.html`), else as the file it names, else `404.html` with 404;
  - `_next/static/` cached for a year, everything else with `no-cache`, and
    pages with an `ETag`;
  - every response with `X-Content-Type-Options: nosniff` and
    `Referrer-Policy: same-origin`, and every page with its own
    Content-Security-Policy.
- **Content-Security-Policy.** Every exported page carries three inline
  bootstrap scripts, and a static export has no server to give them a
  nonce. `vein-api` hashes each page's inline scripts when it reads the
  build and sends `script-src 'self' 'sha256-…'` with that page, so no
  `'unsafe-inline'` is needed and no hash file can fall out of step with
  the build. Styles come from files only (`style-src 'self'`); `pnpm build`
  fails if an exported page has a `<style>` element or a `style` attribute
  (`scripts/check-export.mjs`), so the app never uses the `style` prop, and
  `app/not-found.tsx` replaces Next's default 404 page, which has inline
  styles.
- **Development:** `pnpm dev` runs `next dev` on port 3000, and `vein-api`
  started with `VEIN_WEB_DEV_URL=http://127.0.0.1:3000` passes every path
  the API and `/healthz` do not take to it, with the `Host` header
  unchanged. The browser opens `http://<slug>.localhost:8080`, so the
  organisation, the host-only cookie and the CSRF check (Origin and
  `Sec-Fetch-Site`) are exactly as in production, and Next's live-reload
  websocket (`/_next/hmr`) comes through the same proxy. No Next rewrite is
  used: whether one keeps `Host` is unverified, and A1 depends on it.
  `vein-api` refuses `VEIN_WEB_DEV_URL` together with `VEIN_WEB_DIR`, and
  with any base domain but `localhost`.
- **API types (A6):** `pnpm gen:api` writes `src/api/schema.ts` from
  `src/server/internal/httpapi/openapi.json`, and `pnpm check:api` fails
  when it is out of date, so a contract change without new types fails
  the web checks.
- **Coverage input:** `pnpm test:json` writes
  `src/web/test-results/vitest.json` in the Vitest JSON reporter's format,
  which `.claude/scripts/ac_coverage.py --results` reads.

Plan 6 may embed the build in the binary instead of `VEIN_WEB_DIR`.

Enabler: delivers no AC; it enables Task 14.

**Files:**
- Create: `src/server/internal/httpapi/web.go`
- Modify: `src/server/internal/httpapi/api.go` (`Deps.Web`),
  `src/server/cmd/vein-api/main.go` (`VEIN_WEB_DIR`, `VEIN_WEB_DEV_URL`)
- Create, in `src/web/`: `package.json`, `pnpm-lock.yaml` (from
  `pnpm install`), `.gitignore`, `.prettierrc.json`, `.prettierignore`,
  `eslint.config.mjs`, `tsconfig.json`, `next.config.ts`,
  `postcss.config.mjs`, `vitest.config.mts`, `scripts/api-types.mjs`,
  `scripts/check-export.mjs`, `app/layout.tsx`, `app/page.tsx`,
  `app/not-found.tsx`, `app/globals.css`, `src/i18n/index.ts`, `th.json`,
  `en.json`, `src/api/client.ts`, `queries.ts`, `schema.ts` (generated),
  `src/components/Providers.tsx`, `Frame.tsx`, `src/screens/HomeScreen.tsx`,
  `NotFoundScreen.tsx`, `src/test/setup.ts`, `fetch.ts`, `navigation.ts`,
  `render.tsx`
- Test: `src/server/internal/httpapi/web_test.go`,
  `src/server/cmd/vein-api/serve_api_test.go`,
  `src/web/src/components/Frame.test.tsx`

- [ ] **Step 1: Serve the export beside the API, test first**

Create `src/server/internal/httpapi/web_test.go`:

```go
package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// bootstrap is an inline script as Next writes one into every exported
// page, and bootstrapHash its CSP hash, worked out with
// printf '%s' "$script" | openssl dgst -sha256 -binary | base64.
const (
	bootstrap     = `(self.__next_f=self.__next_f||[]).push([0])`
	bootstrapHash = "sha256-OBTN3RiyCV4Bq7dFqZ5a2pAXjnCcCYeTJMO2I/LYKeo="
	// "a\nb", which a browser hashes for a script written "a\r\nb".
	crlfHash = "sha256-fhj3NzEbLcOy8mndeDlrA1HxT7Zu+oefdoyyMYGIPHg="
)

// exported is what `pnpm build` writes to src/web/out, in miniature.
var exported = fstest.MapFS{
	"index.html":                          {Data: []byte(`<!DOCTYPE html><html lang="th"><script src="/_next/static/chunks/app.js" async=""></script><script>` + bootstrap + `</script>home</html>`)},
	"index.txt":                           {Data: []byte(`0:home`)},
	"sign-in.html":                        {Data: []byte(`<!DOCTYPE html><html lang="th"><script>` + bootstrap + `</script><SCRIPT id="_R_">a` + "\r\n" + `b</SCRIPT>sign-in</html>`)},
	"sign-in.txt":                         {Data: []byte(`0:sign-in`)},
	"sign-in/__next.sign-in.__PAGE__.txt": {Data: []byte(`0:segment`)},
	"link-line.html":                      {Data: []byte(`<!DOCTYPE html><html lang="th">link-line</html>`)},
	"404.html":                            {Data: []byte(`<!DOCTYPE html><html lang="th"><script>` + bootstrap + `</script>not found</html>`)},
	"_next/static/chunks/app.js":          {Data: []byte(`console.log("vein")`)},
	"_next/static/chunks/app.css":         {Data: []byte(`body{}`)},
	"favicon.ico":                         {Data: []byte{0, 0, 1, 0}},
}

// The app is the static export, served on the same origin as the API, with
// the API under /api/v1: one host, no CORS (decision A0).
func TestTheAppIsServedBesideTheAPI(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	web, err := NewWebApp(exported)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Web: web}, routes)
	send := func(method, target string, header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req.Host = f.host
		for k, v := range header {
			req.Header[k] = v
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	pageCSP := contentSecurityPolicy([]string{bootstrapHash})
	for _, tc := range []struct {
		name, target string
		status       int
		body, cache  string
		csp          string
	}{
		{"the root is the home page", "/", 200, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"a route is its own page", "/sign-in", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy([]string{bootstrapHash, crlfHash})},
		{"with a trailing slash too", "/sign-in/", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy([]string{bootstrapHash, crlfHash})},
		{"a route with a query, as LINE sends people back", "/link-line?result=linked", 200, "<!DOCTYPE html>", "no-cache", contentSecurityPolicy(nil)},
		{"a route's payload, for client navigation", "/sign-in.txt", 200, "0:sign-in", "no-cache", contentSecurityPolicy(nil)},
		{"the root's payload", "/index.txt", 200, "0:home", "no-cache", contentSecurityPolicy(nil)},
		{"a segment's payload", "/sign-in/__next.sign-in.__PAGE__.txt", 200, "0:segment", "no-cache", contentSecurityPolicy(nil)},
		{"a built script, kept for a year", "/_next/static/chunks/app.js", 200, `console.log("vein")`, "public, max-age=31536000, immutable", contentSecurityPolicy(nil)},
		{"another file is itself", "/favicon.ico", 200, "\x00\x00\x01\x00", "no-cache", contentSecurityPolicy(nil)},
		{"an unknown path is the 404 page", "/nothing/here", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
		{"an unknown script too", "/_next/static/chunks/gone.js", 404, "<!DOCTYPE html>", "no-cache", pageCSP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(http.MethodGet, tc.target, nil)
			if rec.Code != tc.status || !strings.HasPrefix(rec.Body.String(), tc.body) {
				t.Fatalf("GET %s = %d %q, want %d starting %q", tc.target, rec.Code, rec.Body.String(), tc.status, tc.body)
			}
			for header, want := range map[string]string{
				"Cache-Control": tc.cache, "Content-Security-Policy": tc.csp,
				"X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
		})
	}
	t.Run("a path that climbs out stays inside", func(t *testing.T) {
		// ServeMux redirects such a path before the app sees it; the app
		// cleans it anyway.
		rec := httptest.NewRecorder()
		web.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/../../etc/passwd", nil))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not found") {
			t.Errorf("GET /../../etc/passwd = %d %q, want the 404 page", rec.Code, rec.Body.String())
		}
	})
	t.Run("pages and payloads have their content types", func(t *testing.T) {
		for target, want := range map[string]string{
			"/sign-in": "text/html; charset=utf-8", "/nothing": "text/html; charset=utf-8",
			"/sign-in.txt": "text/plain; charset=utf-8", "/_next/static/chunks/app.css": "text/css; charset=utf-8",
		} {
			if got := send(http.MethodGet, target, nil).Header().Get("Content-Type"); got != want {
				t.Errorf("GET %s: Content-Type %q, want %q", target, got, want)
			}
		}
	})
	t.Run("the policy allows only the page's own inline scripts", func(t *testing.T) {
		csp := send(http.MethodGet, "/", nil).Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self' '" + bootstrapHash + "';", "style-src 'self';", "frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("CSP %q lacks %q", csp, want)
			}
		}
		if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
			t.Errorf("CSP %q allows unsafe scripts", csp)
		}
	})
	t.Run("a page the browser has is not sent again", func(t *testing.T) {
		etag := send(http.MethodGet, "/sign-in", nil).Header().Get("ETag")
		if rec := send(http.MethodGet, "/sign-in", http.Header{"If-None-Match": {etag}}); etag == "" || rec.Code != http.StatusNotModified {
			t.Errorf("GET /sign-in with If-None-Match %q = %d, want 304", etag, rec.Code)
		}
	})
	t.Run("the API keeps its paths", func(t *testing.T) {
		if rec := send(http.MethodGet, "/api/v1/org", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), f.org.Name) {
			t.Errorf("GET /api/v1/org = %d %s, want the organisation", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodGet, "/api/v1/nothing", nil); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"not_found"`) {
			t.Errorf("GET /api/v1/nothing = %d %s, want the API's 404, not the app", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
			t.Errorf("GET /healthz = %d, want 200", rec.Code)
		}
	})
	t.Run("only GET and HEAD reach the app", func(t *testing.T) {
		if rec := send(http.MethodPost, "/sign-in", nil); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("POST /sign-in = %d, Allow %q; want 405, GET, HEAD", rec.Code, rec.Header().Get("Allow"))
		}
		if rec := send(http.MethodHead, "/", nil); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("HEAD / = %d with %d bytes, want 200 and no body", rec.Code, rec.Body.Len())
		}
		if rec := send(http.MethodHead, "/nothing", nil); rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Errorf("HEAD /nothing = %d with %d bytes, want 404 and no body", rec.Code, rec.Body.Len())
		}
	})
	t.Run("without the app, there is no app", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = f.host
		rec := httptest.NewRecorder()
		f.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET / without Web = %d, want 404", rec.Code)
		}
	})
}

// A directory that is not a build of the app is refused when the server
// starts, not on the first request.
func TestNewWebAppNeedsABuild(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{"no files", fstest.MapFS{}, "index.html"},
		{"no 404 page", fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>")}}, "404.html"},
		{"no home page", fstest.MapFS{"404.html": {Data: []byte("<!DOCTYPE html>")}}, "index.html"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewWebApp(tc.files); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("NewWebApp = %v, want an error naming %s", err, tc.want)
			}
		})
	}
}

// In development the browser talks to vein-api at an organisation's
// subdomain, and vein-api passes every request the API does not take to the
// Next dev server, keeping the host, so the organisation, the session cookie
// and the CSRF check are as in production.
func TestTheDevProxyKeepsTheHost(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	var gotHost, gotPath string
	dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost, gotPath = r.Host, r.URL.RequestURI()
		_, _ = io.WriteString(w, "from next dev")
	}))
	t.Cleanup(dev.Close)
	target, err := url.Parse(dev.URL)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Web: NewWebDevProxy(target)}, routes)
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = f.host
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := get("/link-line?result=linked"); rec.Code != http.StatusOK || rec.Body.String() != "from next dev" || gotHost != f.host || gotPath != "/link-line?result=linked" {
		t.Errorf("GET /link-line = %d %q, dev server saw host %q path %q; want its answer, for %s", rec.Code, rec.Body.String(), gotHost, gotPath, f.host)
	}
	gotPath = ""
	if rec := get("/api/v1/org"); rec.Code != http.StatusOK || gotPath != "" {
		t.Errorf("GET /api/v1/org = %d, dev server saw %q; want the API to answer it", rec.Code, gotPath)
	}
	dev.Close()
	if rec := get("/"); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "pnpm dev") {
		t.Errorf("GET / with the dev server down = %d %q, want 502 saying to run pnpm dev", rec.Code, rec.Body.String())
	}
}
```

Run: `go test ./internal/httpapi/ -run 'TestTheAppIsServed|TestNewWebApp|TestTheDevProxy'`
Expected: FAIL to compile: `undefined: NewWebApp`, `unknown field Web in
struct literal of type Deps`, `undefined: contentSecurityPolicy`.

Create `src/server/internal/httpapi/web.go`:

```go
package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// webApp serves the app's static export, the files `pnpm build` writes to
// src/web/out: one HTML file per route, such as sign-in.html for /sign-in,
// and the scripts and styles under _next/.
type webApp struct {
	files fs.FS
	// pages are the export's HTML files by name, such as "sign-in.html",
	// read when the server starts.
	pages map[string]webPage
}

// webPage is one HTML file of the export.
type webPage struct {
	body []byte
	etag string
	// csp is the page's Content-Security-Policy: it allows the page's own
	// inline scripts by their hashes, and no other inline script.
	csp string
}

// inlineScript matches a script element and its content. React escapes
// "<" in every attribute value and text it renders, and Next escapes
// "</script" inside the scripts it writes, so a match is one element.
var inlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

// hasSrc matches a script element's src attribute.
var hasSrc = regexp.MustCompile(`(?i)\ssrc\s*=`)

// contentSecurityPolicy returns the policy for a page whose inline scripts
// have the given CSP hashes: scripts from this origin and those inline
// scripts only, styles and fonts from this origin only (the export has no
// inline style), and no framing. Next's exported pages carry inline
// bootstrap scripts, and a static export has no server to give them a
// nonce, so the policy names their hashes instead of allowing
// 'unsafe-inline'.
func contentSecurityPolicy(scriptHashes []string) string {
	script := "script-src 'self'"
	for _, h := range scriptHashes {
		script += " '" + h + "'"
	}
	return "default-src 'self'; " + script + "; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

// scriptHashes returns the CSP hashes of html's inline scripts, sorted and
// without repeats. A browser hashes a script's text after turning each CR LF
// and lone CR into LF, so the hash is taken the same way.
func scriptHashes(html []byte) []string {
	var hashes []string
	for _, m := range inlineScript.FindAllSubmatch(html, -1) {
		if hasSrc.Match(m[1]) {
			continue
		}
		text := bytes.ReplaceAll(bytes.ReplaceAll(m[2], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(text)
		hashes = append(hashes, "sha256-"+base64.StdEncoding.EncodeToString(sum[:]))
	}
	slices.Sort(hashes)
	return slices.Compact(hashes)
}

// NewWebApp returns the handler that serves the app's static export from
// files, for GET and HEAD; any other method answers 405. A path is served,
// in this order, as the page <path>.html or <path>/index.html ("/" is
// index.html), as the file it names, or as 404.html with status 404. Files
// under _next/static/ have content-hashed names, so browsers keep them for a
// year; everything else is sent with no-cache, so a new build is seen as
// soon as the server restarts with it. Every response carries the security
// headers, and every page the Content-Security-Policy for its own inline
// scripts.
//
// NewWebApp reads every HTML file once, now. It returns an error if files
// has no index.html or no 404.html, which every `next build` with output
// 'export' writes.
func NewWebApp(files fs.FS) (http.Handler, error) {
	a := &webApp{files: files, pages: map[string]webPage{}}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Ext(name) != ".html" {
			return nil
		}
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		a.pages[name] = webPage{body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`,
			csp: contentSecurityPolicy(scriptHashes(body))}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the app's files: %w", err)
	}
	for _, required := range []string{"index.html", "404.html"} {
		if _, ok := a.pages[required]; !ok {
			return nil, fmt.Errorf("the app's files have no %s; build them with pnpm build in src/web", required)
		}
	}
	return a, nil
}

func (a *webApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index"
	}
	for _, page := range []string{name + ".html", name + "/index.html", name} {
		if p, ok := a.pages[page]; ok {
			a.servePage(w, r, http.StatusOK, p)
			return
		}
	}
	if a.serveFile(w, r, name) {
		return
	}
	a.servePage(w, r, http.StatusNotFound, a.pages["404.html"])
}

// servePage sends page p with status.
func (a *webApp) servePage(w http.ResponseWriter, r *http.Request, status int, p webPage) {
	h := w.Header()
	h.Set("Content-Security-Policy", p.csp)
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Type", "text/html; charset=utf-8")
	if status == http.StatusOK {
		h.Set("ETag", p.etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(p.body))
		return
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		// The status line is sent, so a failed write cannot change the
		// response; the client has gone.
		_, _ = w.Write(p.body)
	}
}

// serveFile sends the file name, if it exists, and reports whether it
// answered.
func (a *webApp) serveFile(w http.ResponseWriter, r *http.Request, name string) bool {
	f, err := a.files.Open(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return false
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "web: open the app's file", "name", name, "err", err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return true
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	content, ok := f.(io.ReadSeeker)
	if !ok {
		b, err := io.ReadAll(f)
		if err != nil {
			slog.ErrorContext(r.Context(), "web: read the app's file", "name", name, "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return true
		}
		content = bytes.NewReader(b)
	}
	h := w.Header()
	h.Set("Content-Security-Policy", contentSecurityPolicy(nil))
	if strings.HasPrefix(name, "_next/static/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, info.ModTime(), content)
	return true
}

// NewWebDevProxy returns the handler that, in development, passes every
// request it gets to the Next dev server at target (`pnpm dev`), with the
// Host header unchanged, so the browser talks only to vein-api at an
// organisation's subdomain, as in production, and the dev server's pages,
// scripts and live-reload websocket come through it. It adds no security
// header: the dev server's pages need eval and inline scripts.
func NewWebDevProxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host // the organisation is in the host (A1)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.WarnContext(r.Context(), "web: the app's dev server did not answer", "target", target.String(), "err", err)
			http.Error(w, "the app's dev server at "+target.String()+" did not answer; run pnpm dev in src/web",
				http.StatusBadGateway)
		},
	}
}
```

Mount the app at `/`, with no method, so the API's patterns stay the more
specific ones. `GET /` would conflict with `/api/`, and `http.ServeMux`
panics on conflicting patterns (checked with Go 1.25: "GET / matches fewer
methods than /api/, but has a more general path pattern"):

```diff
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -58,11 +58,15 @@ type Deps struct {
 	// LINE is LINE Login, for linking accounts; nil answers linking with 503
 	// line_unavailable.
 	LINE line.Provider
+	// Web answers every path the API and /healthz do not take: the app,
+	// from NewWebApp or, in development, NewWebDevProxy. nil serves no app.
+	Web http.Handler
 }
 
-// NewServer returns the handler for all of Vein: GET /healthz and the JSON
-// API under /api/v1. It panics if d has no pool or no base domain, because
-// that is a wiring bug that must surface at startup.
+// NewServer returns the handler for all of Vein: GET /healthz, the JSON API
+// under /api/v1, and the app, d.Web, at every other path. It panics if d has
+// no pool or no base domain, because that is a wiring bug that must surface
+// at startup.
 func NewServer(d Deps) http.Handler {
 	return newServer(d, routes)
 }
@@ -96,6 +100,13 @@ func newServer(d Deps, table []route) http.Handler {
 		w.Header().Set("Cache-Control", "no-store")
 		writeError(w, errNotFound)
 	})
+	if d.Web != nil {
+		// "/" with no method, so the patterns above stay the more specific
+		// ones: "GET /" would conflict with "/api/", and ServeMux panics on
+		// conflicting patterns. The app refuses methods other than GET and
+		// HEAD itself.
+		mux.Handle("/", d.Web)
+	}
 	return mux
 }
 
```

Run: `gofmt -l . && go vet ./internal/httpapi/ && go test -race ./internal/httpapi/ -run 'TestTheAppIsServed|TestNewWebApp|TestTheDevProxy' -v`
Expected: PASS. `TestTheDevProxyKeepsTheHost` logs one `WARN web: the
app's dev server did not answer`, from its last request, sent after the
stand-in dev server is closed.

- [ ] **Step 2: Read the app's setting in vein-api**

```diff
--- a/src/server/cmd/vein-api/serve_api_test.go
+++ b/src/server/cmd/vein-api/serve_api_test.go
@@ -7,6 +7,8 @@ import (
 	"io"
 	"net"
 	"net/http"
+	"os"
+	"path/filepath"
 	"strings"
 	"testing"
 
@@ -90,6 +92,43 @@ func TestAC09ServerDepsReadsTheLINEChannel(t *testing.T) {
 	})
 }
 
+// The app comes from VEIN_WEB_DIR, a build of src/web, or in development
+// from the Next dev server at VEIN_WEB_DEV_URL; a bad setting stops serve
+// at startup.
+func TestServerDepsReadsTheApp(t *testing.T) {
+	built := t.TempDir()
+	for _, name := range []string{"index.html", "404.html"} {
+		if err := os.WriteFile(filepath.Join(built, name), []byte("<!DOCTYPE html>"), 0o600); err != nil {
+			t.Fatal(err)
+		}
+	}
+	for _, tc := range []struct {
+		name   string
+		env    map[string]string
+		web    bool
+		refuse string // part of the error, if serverDeps refuses
+	}{
+		{"no app", nil, false, ""},
+		{"a build", map[string]string{"VEIN_WEB_DIR": built}, true, ""},
+		{"a directory that is not a build", map[string]string{"VEIN_WEB_DIR": t.TempDir()}, false, "index.html"},
+		{"the dev server", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, true, ""},
+		{"both", map[string]string{"VEIN_WEB_DIR": built, "VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"}, false, "not both"},
+		{"a dev address that is not one", map[string]string{"VEIN_WEB_DEV_URL": "127.0.0.1:3000"}, false, "VEIN_WEB_DEV_URL"},
+		{"a dev address with a path", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000/app"}, false, "VEIN_WEB_DEV_URL"},
+		{"the dev server off localhost", map[string]string{"VEIN_WEB_DEV_URL": "http://127.0.0.1:3000", "VEIN_BASE_DOMAIN": "vein.example"}, false, "development only"},
+	} {
+		t.Run(tc.name, func(t *testing.T) {
+			d, err := serverDeps(nil, envOf(tc.env))
+			switch {
+			case tc.refuse != "" && (err == nil || !strings.Contains(err.Error(), tc.refuse)):
+				t.Errorf("serverDeps = %v, want an error naming %q", err, tc.refuse)
+			case tc.refuse == "" && (err != nil || (d.Web != nil) != tc.web):
+				t.Errorf("serverDeps = app %v, %v; want an app: %v", d.Web != nil, err, tc.web)
+			}
+		})
+	}
+}
+
 // VEIN_BASE_DOMAIN is normalised as DNS reads it, and a value that is not a
 // bare domain is refused, since every request would otherwise answer 404.
 func TestTheBaseDomainIsABareDomain(t *testing.T) {
```

Run: `go test ./cmd/vein-api/ -run TestServerDepsReadsTheApp`
Expected: FAIL: "a build" and "the dev server" get no app, and the four
refusals get no error.

```diff
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -8,7 +8,10 @@
 //	                  (default localhost, where the session cookie is not
 //	                  marked Secure, for development over plain HTTP); LINE
 //	                  linking uses the LINE Login channel in
-//	                  VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET, if set
+//	                  VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET, if set;
+//	                  the app is served from VEIN_WEB_DIR (src/web/out after
+//	                  pnpm build) or, in development, proxied to the Next dev
+//	                  server at VEIN_WEB_DEV_URL, if either is set
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
@@ -30,6 +33,7 @@ import (
 	"fmt"
 	"net"
 	"net/http"
+	"net/url"
 	"os"
 	"os/signal"
 	"regexp"
@@ -200,9 +204,10 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 // VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
 // base domain, localhost, which development reaches over plain HTTP, and the
 // LINE Login channel from VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET;
-// without both, LINE linking answers that it is unavailable. It returns an
-// error if VEIN_BASE_DOMAIN is not a bare domain (see baseDomain), or if
-// only one of the LINE variables is set, naming them and never their values.
+// without both, LINE linking answers that it is unavailable; and the app
+// (see webApp). It returns an error if VEIN_BASE_DOMAIN is not a bare domain
+// (see baseDomain), if only one of the LINE variables is set, naming them
+// and never their values, or if the app's setting is refused.
 func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, error) {
 	domain, err := baseDomain(getenv)
 	if err != nil {
@@ -222,9 +227,44 @@ func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, err
 	case id != "" || secret != "":
 		return httpapi.Deps{}, errors.New("VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET must be set together")
 	}
+	if d.Web, err = webApp(getenv, domain); err != nil {
+		return httpapi.Deps{}, err
+	}
 	return d, nil
 }
 
+// webApp returns the handler for the app: the static export in VEIN_WEB_DIR,
+// read now, or, in development, a proxy to the Next dev server at
+// VEIN_WEB_DEV_URL; nil, serving no app, when neither is set. It returns an
+// error if both are set, if VEIN_WEB_DIR is not a build of the app, or if
+// VEIN_WEB_DEV_URL is not a plain http or https address or is set with a
+// base domain other than localhost: the dev server is for development only.
+func webApp(getenv func(string) string, domain string) (http.Handler, error) {
+	dir := strings.TrimSpace(getenv("VEIN_WEB_DIR"))
+	dev := strings.TrimSpace(getenv("VEIN_WEB_DEV_URL"))
+	switch {
+	case dir != "" && dev != "":
+		return nil, errors.New("set VEIN_WEB_DIR or VEIN_WEB_DEV_URL, not both")
+	case dir != "":
+		h, err := httpapi.NewWebApp(os.DirFS(dir))
+		if err != nil {
+			return nil, fmt.Errorf("VEIN_WEB_DIR: %w", err)
+		}
+		return h, nil
+	case dev != "":
+		u, err := url.Parse(dev)
+		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
+			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
+			return nil, errors.New("VEIN_WEB_DEV_URL must be the dev server's address, such as http://127.0.0.1:3000")
+		}
+		if domain != defaultBaseDomain {
+			return nil, errors.New("VEIN_WEB_DEV_URL is for development only; it needs VEIN_BASE_DOMAIN unset or localhost")
+		}
+		return httpapi.NewWebDevProxy(u), nil
+	}
+	return nil, nil
+}
+
 // serveOn serves h on ln until ctx ends, and closes ln. Once ctx ends it
 // stops accepting connections and waits up to timeout for the requests in
 // flight; it returns nil once they are answered. If timeout passes first, it
```

Run: `gofmt -l . && go vet ./cmd/vein-api/ && go test -race ./cmd/vein-api/`
Expected: PASS.

- [ ] **Step 3: Create the app's project**

Run every command from here on in `src/web/`. Create the project files.

`package.json`:

```json
{
  "name": "vein-web",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "packageManager": "pnpm@10.28.0",
  "engines": {
    "node": ">=22.13.0"
  },
  "scripts": {
    "dev": "next dev --port 3000",
    "build": "next build && node scripts/check-export.mjs",
    "typecheck": "next typegen && tsc --noEmit",
    "lint": "eslint .",
    "format": "prettier --write .",
    "format:check": "prettier --check .",
    "test": "vitest run",
    "test:json": "vitest run --reporter=default --reporter=json --outputFile.json=test-results/vitest.json",
    "gen:api": "node scripts/api-types.mjs",
    "check:api": "node scripts/api-types.mjs --check"
  },
  "dependencies": {
    "@tanstack/react-query": "5.104.1",
    "i18next": "26.4.2",
    "next": "16.4.0",
    "openapi-fetch": "0.17.0",
    "react": "19.3.0",
    "react-dom": "19.3.0",
    "react-i18next": "17.0.16"
  },
  "devDependencies": {
    "@eslint/js": "10.0.1",
    "@next/eslint-plugin-next": "16.4.0",
    "@tailwindcss/postcss": "4.3.3",
    "@testing-library/dom": "10.4.2",
    "@testing-library/jest-dom": "7.0.1",
    "@testing-library/react": "16.3.3",
    "@testing-library/user-event": "14.6.7",
    "@types/node": "22.20.5",
    "@types/react": "19.3.0",
    "@types/react-dom": "19.3.0",
    "@vitejs/plugin-react": "6.1.2",
    "eslint": "10.12.0",
    "eslint-plugin-react-hooks": "7.1.1",
    "globals": "17.13.0",
    "jsdom": "29.1.1",
    "openapi-typescript": "7.13.0",
    "postcss": "8.5.29",
    "prettier": "3.9.9",
    "tailwindcss": "4.3.3",
    "typescript": "5.9.3",
    "typescript-eslint": "8.71.1",
    "vite": "8.3.4",
    "vitest": "5.0.3"
  }
}
```

`.gitignore` (`next-env.d.ts` is rewritten by every `next` command, so it
is not committed):

```
node_modules/
.next/
out/
coverage/
test-results/
next-env.d.ts
*.tsbuildinfo
```

`.prettierrc.json` and `.prettierignore`:

```json
{
  "singleQuote": true,
  "printWidth": 100
}
```
```
.next
out
coverage
test-results
pnpm-lock.yaml
next-env.d.ts
```

`next.config.ts`. `next dev` in Next 16.4 writes an `AGENTS.md` into the
project unless `agentRules` is off:

```ts
import type { NextConfig } from 'next';

// The app is a static export: `pnpm build` writes plain files to out/, one
// HTML file per route (sign-in.html for /sign-in), and vein-api serves them
// on the API's origin (decision A0). No Next server runs in production, so
// nothing here may need one: no rewrites, headers, middleware, image
// optimisation or Server Actions.
const nextConfig: NextConfig = {
  output: 'export',
  trailingSlash: false,
  images: { unoptimized: true },
  // next dev would otherwise write src/web/AGENTS.md; this repository's
  // agent instructions live in the root AGENTS.md.
  agentRules: false,
};

export default nextConfig;
```

`tsconfig.json`. `next build` rewrites a tsconfig that lacks
`esModuleInterop`, `allowJs` or the two `.next` type folders, so they are
written out here and the file stays as committed. `.next/dev` is excluded:
it holds the types of the last `next dev`, which go stale when a route
moves, and `pnpm typecheck` would fail on them; `next typegen` writes the
current ones to `.next/types`:

```json
{
  "compilerOptions": {
    "target": "ES2022",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "moduleResolution": "bundler",
    "jsx": "react-jsx",
    "types": ["vitest/globals", "@testing-library/jest-dom/vitest"],
    "strict": true,
    "noUncheckedIndexedAccess": true,
    "exactOptionalPropertyTypes": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true,
    "verbatimModuleSyntax": true,
    "isolatedModules": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "noEmit": true,
    "resolveJsonModule": true,
    "allowJs": false,
    "incremental": true,
    "plugins": [{ "name": "next" }]
  },
  "include": [
    "next-env.d.ts",
    "**/*.ts",
    "**/*.tsx",
    "**/*.mts",
    ".next/types/**/*.ts",
    ".next/dev/types/**/*.ts"
  ],
  "exclude": ["node_modules", "out", ".next/dev"]
}
```

`eslint.config.mjs`, `postcss.config.mjs`, `vitest.config.mts` and
`app/globals.css`:

```js
import js from '@eslint/js';
import nextPlugin from '@next/eslint-plugin-next';
import reactHooks from 'eslint-plugin-react-hooks';
import { defineConfig } from 'eslint/config';
import globals from 'globals';
import tseslint from 'typescript-eslint';

// `next lint` is gone in Next 16, so ESLint runs directly: typescript-eslint's
// strict type-checked rules, the rules of hooks, and Next's own rules.
export default defineConfig(
  { ignores: ['.next', 'out', 'coverage', 'test-results', 'next-env.d.ts', 'src/api/schema.ts'] },
  {
    files: ['**/*.mjs'],
    extends: [js.configs.recommended],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['**/*.{ts,tsx,mts}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.strictTypeChecked,
      reactHooks.configs.flat.recommended,
      nextPlugin.configs['core-web-vitals'],
    ],
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
  },
);
```
```js
export default {
  plugins: { '@tailwindcss/postcss': {} },
};
```
```ts
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// Vitest runs the screens in jsdom. Next's router is not there; the setup
// file stands in for next/navigation (src/test/navigation.ts).
export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'app/**/*.test.{ts,tsx}'],
    css: false,
  },
});
```
```css
@import 'tailwindcss';
```

`scripts/api-types.mjs`, which `pnpm gen:api` and `pnpm check:api` run:

```js
// Generates src/api/schema.ts, the app's types for the API, from the
// contract src/server/internal/httpapi/openapi.json (decision A6), formatted
// as the repository's Prettier settings say. With --check it writes nothing
// and exits 1 if src/api/schema.ts is not what it would write.
import { readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import openapiTS, { astToString } from 'openapi-typescript';
import * as prettier from 'prettier';

const contract = new URL('../../server/internal/httpapi/openapi.json', import.meta.url);
const target = fileURLToPath(new URL('../src/api/schema.ts', import.meta.url));

const ast = await openapiTS(contract);
const header =
  '// Generated by `pnpm gen:api` from src/server/internal/httpapi/openapi.json. Do not edit.\n';
const options = (await prettier.resolveConfig(target)) ?? {};
const source = await prettier.format(header + astToString(ast), {
  ...options,
  parser: 'typescript',
});

if (process.argv.includes('--check')) {
  const current = await readFile(target, 'utf8').catch(() => '');
  if (current !== source) {
    console.error('src/api/schema.ts is out of date with openapi.json; run pnpm gen:api');
    process.exit(1);
  }
} else {
  await writeFile(target, source);
}
```

`scripts/check-export.mjs`, which `pnpm build` runs after `next build`:

```js
// Checks the static export in out/ against the Content-Security-Policy
// vein-api sends with it (src/server/internal/httpapi/web.go): inline
// scripts are allowed by their hashes, which vein-api works out when it
// starts, but styles only from files. Exits 1, naming the page, if any
// exported page has a <style> element or a style attribute, which the
// browser would refuse to apply.
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';

const out = new URL('../out/', import.meta.url);
const inlineStyle = /<style[\s>]|\sstyle=/i;
let failed = false;
for (const name of await readdir(out, { recursive: true })) {
  if (!name.endsWith('.html')) continue;
  const html = await readFile(join(out.pathname, name), 'utf8');
  if (inlineStyle.test(html)) {
    console.error(`out/${name} has an inline style, which the CSP blocks; use Tailwind classes`);
    failed = true;
  }
}
process.exit(failed ? 1 : 0);
```

Run: `pnpm install && pnpm gen:api && pnpm check:api`
Expected: `pnpm install` writes `pnpm-lock.yaml` (commit it) and reports no
peer-dependency warning; `gen:api` writes `src/api/schema.ts` from
`openapi.json`, with paths relative to the contract's server, `/api/v1`;
`check:api` exits 0. It exits 1 with `src/api/schema.ts is out of date with
openapi.json; run pnpm gen:api` once the contract changes and the types do
not.

- [ ] **Step 4: Write the test helpers and the failing test**

`src/test/setup.ts`; `src/test/fetch.ts`, which mocks `fetch`, as the
TypeScript standards ask, so a test sends the same request the app does;
`src/test/navigation.ts`, the tests' stand-in for `next/navigation`, whose
router works only inside a Next app; and `src/test/render.tsx`, which
renders a screen inside what `app/layout.tsx` gives every page:

```ts
import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, vi } from 'vitest';
import { setLanguage } from '../i18n';
import { resetNavigation } from './navigation';

// Next's router exists only inside a Next app; tests use the stand-in.
vi.mock('next/navigation', async () => (await import('./navigation')).nextNavigation);

beforeEach(() => {
  setLanguage('th'); // every test starts in the default language
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  resetNavigation();
});
```
```ts
import { vi } from 'vitest';

// A Reply answers one request.
export type Reply = (request: Request) => Response | Promise<Response>;

// json is a JSON response.
export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

// apiError is the API's refusal with code.
export function apiError(status: number, code: string, params?: Record<string, unknown>): Response {
  return json({ error: params ? { code, params } : { code } }, status);
}

// mockFetch replaces fetch for the test with replies keyed by method and
// path, such as 'GET /api/v1/org', and returns the requests it got, with
// their bodies read. A request with no reply fails the test.
export function mockFetch(
  replies: Record<string, Reply>,
): { method: string; path: string; body: unknown }[] {
  const seen: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const key = `${request.method} ${path}`;
      const text = await request.clone().text();
      seen.push({
        method: request.method,
        path,
        body: text ? (JSON.parse(text) as unknown) : undefined,
      });
      const reply = replies[key];
      if (!reply) {
        throw new Error(`unexpected request ${key}`);
      }
      return reply(request);
    }),
  );
  return seen;
}
```
```ts
import { vi } from 'vitest';

// The tests' stand-in for next/navigation, which works only inside a Next
// app: a location that router.push and router.replace move, and that
// usePathname and useSearchParams read.
let current = new URL('http://localhost/');

// goTo moves the location to path, such as '/link-line?result=linked'.
export function goTo(path: string): void {
  current = new URL(path, 'http://localhost');
}

// location is where the app is now, or went last: path and query.
export function location(): string {
  return current.pathname + current.search;
}

const router = {
  push: vi.fn(goTo),
  replace: vi.fn(goTo),
  back: vi.fn(),
  forward: vi.fn(),
  refresh: vi.fn(),
  prefetch: vi.fn(),
};

export function resetNavigation(): void {
  goTo('/');
  for (const f of Object.values(router)) {
    f.mockClear();
  }
}

export const nextNavigation = {
  useRouter: () => router,
  usePathname: () => current.pathname,
  useSearchParams: () => new URLSearchParams(current.search),
};
```
```tsx
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { Frame } from '../components/Frame';
import { Providers } from '../components/Providers';
import { goTo } from './navigation';

// renderAt renders ui as the page at path, inside what app/layout.tsx gives
// every page, with a fresh query cache.
export function renderAt(ui: ReactElement, path = '/') {
  goTo(path);
  return render(
    <Providers>
      <Frame>{ui}</Frame>
    </Providers>,
  );
}
```

Create `src/components/Frame.test.tsx`:

```tsx
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HomeScreen } from '../screens/HomeScreen';
import { apiError, json, mockFetch } from '../test/fetch';
import { renderAt } from '../test/render';

describe('the app frame', () => {
  it('shows the hospital this address names, in Thai by default', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }) });
    renderAt(<HomeScreen />);
    expect(
      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา' }),
    ).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('th');
  });

  it('switches to English and back, and keeps the choice', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'Wattana Hospital', slug: 'wattana' }) });
    renderAt(<HomeScreen />);
    await userEvent.click(await screen.findByRole('button', { name: 'English' }));
    expect(
      await screen.findByRole('heading', { name: 'Welcome to Wattana Hospital' }),
    ).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('en');
    expect(localStorage.getItem('vein.language')).toBe('en');
    await userEvent.click(screen.getByRole('button', { name: 'ไทย' }));
    expect(
      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ Wattana Hospital' }),
    ).toBeInTheDocument();
  });

  it('says so when no hospital uses the address', async () => {
    mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
    renderAt(<HomeScreen />);
    expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบโรงพยาบาลของที่อยู่นี้');
  });
});
```

Run: `pnpm test`
Expected: FAIL: `Failed to resolve import "../i18n" from
"src/test/setup.ts"`; Step 5 writes it.

- [ ] **Step 5: Write the app**

The translations. Every page is built in Thai, so the browser's first
render matches the exported HTML; a stored choice of English is applied
once the page is in the browser:

```ts
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import en from './en.json';
import th from './th.json';

// The languages of the app. Thai is the default (AC-11); a choice of English
// is kept in this browser.
export const languages = ['th', 'en'] as const;
export type Language = (typeof languages)[number];

const storageKey = 'vein.language';

// Every page is built in Thai, so the first render in the browser matches
// the exported HTML; applyStoredLanguage then switches to a stored choice.
// In development a hot update runs this module again, with the new texts;
// it keeps the language the reader chose.
void i18n.use(initReactI18next).init({
  resources: { th: { translation: th }, en: { translation: en } },
  lng: i18n.isInitialized ? i18n.language : 'th',
  fallbackLng: 'th',
  initAsync: false, // the texts are bundled, so the build renders them at once
  interpolation: { escapeValue: false }, // React escapes what it renders
});

// setLanguage switches the app to language and keeps the choice.
export function setLanguage(language: Language): void {
  localStorage.setItem(storageKey, language);
  void i18n.changeLanguage(language);
  document.documentElement.lang = language;
}

// applyStoredLanguage switches to the language kept in this browser, if any.
export function applyStoredLanguage(): void {
  if (localStorage.getItem(storageKey) === 'en') {
    setLanguage('en');
  }
}

export { i18n };
```
```json
{
  "app": { "loading": "กำลังโหลด…" },
  "language": { "th": "ไทย", "en": "English", "label": "ภาษา" },
  "org": { "notFound": "ไม่พบโรงพยาบาลของที่อยู่นี้ โปรดตรวจสอบที่อยู่เว็บ" },
  "home": { "welcome": "ยินดีต้อนรับสู่ {{org}}" },
  "notFound": { "title": "ไม่พบหน้านี้", "home": "กลับหน้าแรก" },
  "error": {
    "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
    "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
    "unavailable": "ระบบไม่ว่างในขณะนี้ โปรดลองใหม่อีกครั้ง",
    "not_found": "ไม่พบข้อมูลที่ต้องการ",
    "bad_request": "คำขอไม่ถูกต้อง"
  }
}
```
```json
{
  "app": { "loading": "Loading…" },
  "language": { "th": "ไทย", "en": "English", "label": "Language" },
  "org": { "notFound": "No hospital uses this address. Check the web address." },
  "home": { "welcome": "Welcome to {{org}}" },
  "notFound": { "title": "Page not found", "home": "Back to the home page" },
  "error": {
    "unknown": "Something went wrong. Please try again.",
    "internal": "Something went wrong. Please try again.",
    "unavailable": "Vein is busy right now. Please try again.",
    "not_found": "Not found.",
    "bad_request": "The request was not valid."
  }
}
```

The API client. `pnpm build` renders every page in Node, where there is no
`window`, so the client is made without reading it there. openapi-fetch
takes `globalThis.fetch` when the client is made, so `api` passes a
function that looks `fetch` up on each call; tests replace it:

```ts
import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type Org = components['schemas']['Org'];

// origin is this page's origin. `pnpm build` renders every page in Node,
// where there is no window and no request is sent, so any origin will do
// there.
const origin = typeof window === 'undefined' ? 'http://localhost' : window.location.origin;

// api calls the Vein API on this page's own origin, so the session cookie
// goes with every call and no CORS is needed (decision A0). It looks fetch
// up on each call, so tests can replace it.
export const api = createClient<paths>({
  baseUrl: `${origin}/api/v1`,
  fetch: (request) => globalThis.fetch(request),
});

// ApiError is a refusal from the API: its status, and the code and
// parameters the app translates with t('error.' + code, params).
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly params: Record<string, unknown>;

  constructor(status: number, code: string, params: Record<string, unknown> = {}) {
    super(code);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

// unwrap returns a call's data, or throws its refusal as an ApiError.
export function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): T {
  if (result.data !== undefined) {
    return result.data;
  }
  throw toApiError(result.response, result.error);
}

// toApiError reads the API's error body, {"error":{"code","params"}}.
export function toApiError(response: Response, body: unknown): ApiError {
  if (typeof body === 'object' && body !== null && 'error' in body) {
    const { error } = body;
    if (
      typeof error === 'object' &&
      error !== null &&
      'code' in error &&
      typeof error.code === 'string'
    ) {
      const params =
        'params' in error && typeof error.params === 'object' && error.params !== null
          ? (error.params as Record<string, unknown>)
          : {};
      return new ApiError(response.status, error.code, params);
    }
  }
  return new ApiError(response.status, 'unknown');
}
```
```ts
import { QueryClient, useQuery } from '@tanstack/react-query';
import { ApiError, api, unwrap } from './client';

// keys are the TanStack Query keys of the API's data, in one place.
export const keys = {
  org: ['org'] as const,
};

// newQueryClient returns the app's query cache: data is fresh for a minute,
// and a refusal (4xx) is never retried, since asking again changes nothing.
export function newQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 60_000,
        retry: (failures, error) =>
          !(error instanceof ApiError && error.status < 500) && failures < 3,
      },
    },
  });
}

// useOrg is the organisation this page's host names.
export function useOrg() {
  return useQuery({
    queryKey: keys.org,
    queryFn: async () => unwrap(await api.GET('/org')),
    staleTime: Infinity,
  });
}
```

The providers, the frame and the screens:

```tsx
'use client';

import { QueryClientProvider } from '@tanstack/react-query';
import { useEffect, useState, type ReactNode } from 'react';
import { newQueryClient } from '../api/queries';
import { applyStoredLanguage } from '../i18n';

// Providers gives every screen the query cache and, once the page is in the
// browser, the language this browser chose.
export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(newQueryClient);
  useEffect(() => {
    applyStoredLanguage();
  }, []);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
```
```tsx
'use client';

import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import { useOrg } from '../api/queries';
import { languages, setLanguage } from '../i18n';

// Frame is every screen's frame: the hospital's name and the language
// choice above the screen, and a notice when no hospital uses this address.
// It fits a 360 px screen (AC-12).
export function Frame({ children }: { children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const org = useOrg();
  const notFound = org.error instanceof ApiError && org.error.code === 'not_found';
  return (
    <div className="mx-auto flex min-h-screen max-w-md flex-col px-4">
      <header className="flex items-center justify-between gap-2 py-3">
        <span className="truncate font-semibold">{org.data?.name ?? 'Vein'}</span>
        <nav aria-label={t('language.label')} className="flex gap-2 text-sm">
          {languages.map((lng) => (
            <button
              key={lng}
              type="button"
              aria-pressed={i18n.language === lng}
              className="rounded px-2 py-1 aria-pressed:bg-slate-200"
              onClick={() => {
                setLanguage(lng);
              }}
            >
              {t(`language.${lng}`)}
            </button>
          ))}
        </nav>
      </header>
      {notFound && (
        <p role="alert" className="mb-4 rounded bg-amber-100 p-3">
          {t('org.notFound')}
        </p>
      )}
      <main className="flex-1">{children}</main>
    </div>
  );
}
```
```tsx
'use client';

import { useTranslation } from 'react-i18next';
import { useOrg } from '../api/queries';

// HomeScreen welcomes the person to the hospital this address names.
export function HomeScreen() {
  const { t } = useTranslation();
  const org = useOrg();
  if (!org.data) {
    return <p>{t('app.loading')}</p>;
  }
  return <h1 className="text-xl font-semibold">{t('home.welcome', { org: org.data.name })}</h1>;
}
```
```tsx
'use client';

import Link from 'next/link';
import { useTranslation } from 'react-i18next';

// NotFoundScreen is the page for a path the app does not have: vein-api
// sends it, as 404.html, for every such path.
export function NotFoundScreen() {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('notFound.title')}</h1>
      <Link href="/" className="underline">
        {t('notFound.home')}
      </Link>
    </section>
  );
}
```

The routes: the root layout, the home page and the 404 page. `page.tsx`,
`layout.tsx` and `not-found.tsx` need default exports; nothing else has
one:

```tsx
import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import { Frame } from '../src/components/Frame';
import { Providers } from '../src/components/Providers';
import './globals.css';

export const metadata: Metadata = { title: 'Vein' };

// RootLayout is every page's document. Pages are exported as static HTML
// (next.config.ts), in Thai, the default language (AC-11); the screens
// inside are Client Components that load their data from the API.
export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="th">
      <body>
        <Providers>
          <Frame>{children}</Frame>
        </Providers>
      </body>
    </html>
  );
}
```
```tsx
import { HomeScreen } from '../src/screens/HomeScreen';

export default function HomePage() {
  return <HomeScreen />;
}
```
```tsx
import { NotFoundScreen } from '../src/screens/NotFoundScreen';

export default function NotFound() {
  return <NotFoundScreen />;
}
```

Run: `pnpm format && pnpm typecheck && pnpm lint && pnpm test && pnpm build`
Expected: every command exits 0. `pnpm test` passes 3 tests. `pnpm build`
lists the routes `/` and `/_not-found` as static, writes `out/index.html`
and `out/404.html` with Thai text (`กำลังโหลด…`, `ไม่พบหน้านี้`), and
`check-export` prints nothing. `tsconfig.json` is unchanged afterwards
(`git status`).

- [ ] **Step 6: Serve the build from vein-api, and run it in development**

From `src/server/`, with the database migrated and an organisation created
with `create-org` (Task 9), here `wattana`:

```bash
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
bin="$(mktemp -d)/vein-api" && go build -o "$bin" ./cmd/vein-api
VEIN_WEB_DIR=../web/out "$bin" & pid=$!
curl -s --retry 10 --retry-connrefused --retry-delay 1 -i -H 'Host: wattana.localhost:8080' http://127.0.0.1:8080/ | head -10
curl -s -H 'Host: wattana.localhost:8080' http://127.0.0.1:8080/api/v1/org; echo
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' -H 'Host: wattana.localhost:8080' http://127.0.0.1:8080/index.txt
curl -s -o /dev/null -w '%{http_code}\n' -H 'Host: wattana.localhost:8080' http://127.0.0.1:8080/nothing
kill "$pid"; wait "$pid"
```

Expected: `HTTP/1.1 200 OK` with `Cache-Control: no-cache`,
`Content-Security-Policy: default-src 'self'; script-src 'self'
'sha256-…' 'sha256-…' 'sha256-…'; style-src 'self'; …`, an `ETag`,
`Referrer-Policy: same-origin` and `X-Content-Type-Options: nosniff`; then
`{"name":"Wattana Hospital","slug":"wattana"}`; then
`200 text/plain; charset=utf-8`; then `404`. System design ran exactly
this, with the test database and a random slug, and got that.

System design also checked the hashes against an independent HTML parser:
the `sha256-` values `vein-api` computes for every page of the real export
equal those of each `<script>` element's `textContent` as jsdom parses it,
hashed with Node's `crypto`.

In development, run `pnpm dev` in `src/web`, and from `src/server`:

```bash
VEIN_WEB_DEV_URL=http://127.0.0.1:3000 go run ./cmd/vein-api
```

Expected: `curl -s -o /dev/null -w '%{http_code}\n' -H
'Host: wattana.localhost:8080' http://127.0.0.1:8080/` answers `200` from
`next dev`, and a websocket upgrade of `/_next/hmr` through port 8080
answers `101 Switching Protocols`, with no `allowedDevOrigins` setting:
the browser's Origin and the forwarded Host are the same host.

In Chrome or Firefox, open `http://wattana.localhost:8080/` with the
developer tools' console open, first with the build and then through
`pnpm dev`:
1. the page shows "ยินดีต้อนรับสู่ Wattana Hospital"; "English" switches it to
   "Welcome to Wattana Hospital";
2. with the build, the page's response carries the Content-Security-Policy
   with three `sha256-` hashes, and the console reports no CSP violation;
   the one error is `/favicon.ico`'s 404, since the app has no icon yet;
3. through `pnpm dev`, the console shows the `/_next/hmr` websocket on
   port 8080; with English chosen, change `home.welcome` in
   `src/i18n/en.json` and save: the heading changes without the page
   reloading, and stays in English.

Verified during system design, in headless Chromium driven by Playwright
from a scratch directory, against `vein-api` and the test database, for
both the build and `pnpm dev` behind the proxy. Step 3 first failed: the
hot update ran `src/i18n/index.ts` again, whose `init` set the language
back to Thai while `<html lang>` and the stored choice stayed English;
`init` now keeps `i18n.language` once i18next is initialised, as written
above. Node and curl do not resolve `*.localhost` (curl needs the `Host`
header, as above), but Chrome and Firefox send every `*.localhost` name to
this machine. Safari on macOS may not; Task 15's README says what to add
to `/etc/hosts`.

- [ ] **Step 7: Run every check and commit**

Run from `src/server/`: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`
Run from `src/web/`: `pnpm format:check && pnpm typecheck && pnpm lint && pnpm check:api && pnpm test && pnpm build`

```bash
git add src/server/internal/httpapi src/server/cmd/vein-api src/web
git commit -m "feat(web): Next.js app scaffold, a static export served by vein-api on the API's origin"
```

---

### Task 14: Sign in in the browser (AC-09)

The screens of AC-09, and the end-to-end proof of this plan's goal.

| Path | Page file | Screen | Goes to |
|---|---|---|---|
| `/first-sign-in` | `app/first-sign-in/page.tsx` | staff ID and one-time code | `/set-password` |
| `/set-password` | `app/set-password/page.tsx` | new password, twice; the current one once one is set | `/link-line` if LINE is not linked, else `/` |
| `/link-line` | `app/(member)/link-line/page.tsx` | why, an "I agree" checkbox, "Link LINE" (enabled only when ticked), "Skip for now"; and the result when LINE sends the person back, `?result=linked`, `cancelled`, `taken` or `failed` | LINE's consent screen, or `/` |
| `/sign-in` | `app/sign-in/page.tsx` | staff ID and password | `/`, or `/set-password` |
| `/` | `app/(member)/page.tsx` | hello, the hospital, sign out | `/sign-in` after signing out |

The pages in the route group `(member)` sit behind `SessionGate`, in
`app/(member)/layout.tsx`: a static export has no server to redirect, so
the gate asks `GET /api/v1/session` in the browser and sends a visitor
without a session to `/sign-in`, and a person who still has to set a
password to `/set-password`. The sign-in pages sit outside the group, so
the gate is not in the root layout. The API, not the gate, decides what
anyone may see. A 401 from any query sets the cached session to null, so
the gate sends the person to sign in. The LINE callback (Task 12) sends a
browser with no session to `/link-line?result=failed`, whose gate sends it
on to `/sign-in`.

Every refusal shows its error code's text in the reader's language. A lock
shows its end as a local time; Buddhist-era dates are Plan 5's (AC-11).
Leaving the app for LINE goes through `browser.assign`, so the test can see
it: jsdom does not let a test spy on `window.location.assign`. Screens move
with `useRouter().replace` from `next/navigation`, and the tests read where
they went from the stand-in router (`location()`).

**The proof:**
- `TestAC09AnInvitedPersonSignsInToTheApp` (Go) drives the journey through
  the real `vein-api` server and database: `create-org` invites, the
  subdomain serves each screen's page from a stand-in export under its
  Content-Security-Policy, the person signs in with the code, sets a
  password, is asked to link LINE, and linking needs consent before LINE's
  real consent URL comes back; another site cannot start a link, and LINE
  sending back a browser with no session lands on the app's LINE page.
  LINE itself is not called.
- The Vitest tests named `AC-09 first sign-in …` check each screen.
- Playwright arrives in Plan 5, as the roadmap says.

**Files:**
- Create, in `src/web/`: `src/browser.ts`,
  `src/components/ErrorMessage.tsx`, `Field.tsx`, `SessionGate.tsx`,
  `src/screens/SignInScreen.tsx`, `FirstSignInScreen.tsx`,
  `SetPasswordScreen.tsx`, `LinkLineScreen.tsx`, `src/test/session.ts`,
  `app/(member)/layout.tsx`, `app/(member)/link-line/page.tsx`,
  `app/sign-in/page.tsx`, `app/first-sign-in/page.tsx`,
  `app/set-password/page.tsx`
- Move: `app/page.tsx` to `app/(member)/page.tsx`
- Modify, in `src/web/src/`: `api/client.ts`, `api/queries.ts`,
  `screens/HomeScreen.tsx`, `i18n/th.json`, `i18n/en.json`
- Test, in `src/web/src/`: `components/SessionGate.test.tsx`,
  `components/Frame.test.tsx`, `screens/FirstSignInScreen.test.tsx`,
  `SetPasswordScreen.test.tsx`, `LinkLineScreen.test.tsx`,
  `SignInScreen.test.tsx`, `HomeScreen.test.tsx`; and
  `src/server/cmd/vein-api/journey_test.go`

- [ ] **Step 1: Write the end-to-end test**

Create `src/server/cmd/vein-api/journey_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// browser is a client for one organisation's host that sends what a
// browser's same-origin fetch sends. It keeps the session cookie itself: the
// cookie is Secure off localhost, and the test speaks plain HTTP to
// 127.0.0.1, where a cookie jar would never send it back.
type browser struct {
	t      *testing.T
	client *http.Client
	addr   string
	host   string
	cookie *http.Cookie
}

// do sends a request with body as JSON, if not nil, and returns the response
// and its body. It does not follow redirects.
func (b *browser) do(method, path string, body any) (*http.Response, []byte) {
	b.t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			b.t.Fatal(err)
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, "http://"+b.addr+path, r)
	if err != nil {
		b.t.Fatal(err)
	}
	req.Host = b.host
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", "https://"+b.host)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != nil {
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
	}
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", method, path, err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // read in full above, or failed reading, reported here
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "vein_session" {
			if c.MaxAge < 0 {
				b.cookie = nil
			} else {
				b.cookie = c
			}
		}
	}
	return resp, raw
}

// expect sends a request and fails the test unless it gets status.
func (b *browser) expect(method, path string, body any, status int) (*http.Response, []byte) {
	b.t.Helper()
	resp, raw := b.do(method, path, body)
	if resp.StatusCode != status {
		b.t.Fatalf("%s %s = %d %s, want %d", method, path, resp.StatusCode, raw, status)
	}
	return resp, raw
}

// writeExport writes a stand-in for src/web/out, the app's static export:
// one page per route, each naming itself, with an inline script as Next
// writes one.
func writeExport(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, page := range []string{"index", "404", "sign-in", "first-sign-in", "set-password", "link-line"} {
		html := `<!DOCTYPE html><html lang="th"><script>(self.__next_f=self.__next_f||[]).push([0])</script>page:` + page + `</html>`
		if err := os.WriteFile(filepath.Join(dir, page+".html"), []byte(html), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// AC-09, end to end: an invited person signs in to the app at their
// organisation's subdomain, through the real vein-api server and database.
// vein-api create-org invites them; the subdomain serves each screen's page;
// they sign in with their staff ID and code, set a password, are asked to
// link LINE, and linking needs their consent. The app's files are a
// stand-in for src/web/out; Vitest checks the screens, and internal/httpapi
// the LINE callback with a fake LINE.
func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "jrn-" + randomHexString(t, 5)
	var out bytes.Buffer
	env := map[string]string{
		"VEIN_DATABASE_URL":        pool.Config().ConnString(),
		"VEIN_BASE_DOMAIN":         "vein.example",
		"VEIN_ADDR":                "127.0.0.1:0",
		"VEIN_LINE_CHANNEL_ID":     "1660000000",
		"VEIN_LINE_CHANNEL_SECRET": "journey-secret",
		"VEIN_WEB_DIR":             writeExport(t),
	}
	if err := createOrg(ctx, []string{"-name", "Journey Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai"},
		envOf(env), &out, time.Now()); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	m := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("create-org printed %q, want a one-time code", out.String())
	}
	addr, _, _ := startServe(t, envOf(env))
	b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{
		Timeout: waitLimit, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	t.Cleanup(b.client.CloseIdleConnections)

	t.Run("AC-09/the subdomain serves each screen's page, under the security headers", func(t *testing.T) {
		for path, page := range map[string]string{
			"/": "index", "/first-sign-in": "first-sign-in", "/set-password": "set-password",
			"/link-line?result=linked": "link-line", "/sign-in": "sign-in",
		} {
			resp, raw := b.expect(http.MethodGet, path, nil, http.StatusOK)
			if !strings.HasSuffix(string(raw), "page:"+page+"</html>") {
				t.Errorf("GET %s = %s, want the %s page", path, raw, page)
			}
			if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'sha256-") || strings.Contains(csp, "unsafe-inline") {
				t.Errorf("GET %s: CSP %q, want the page's inline script by its hash", path, csp)
			}
		}
		if _, raw := b.expect(http.MethodGet, "/no-such-screen", nil, http.StatusNotFound); !strings.Contains(string(raw), "page:404") {
			t.Errorf("GET /no-such-screen = %s, want the 404 page", raw)
		}
		resp, raw := b.expect(http.MethodGet, "/api/v1/org", nil, http.StatusOK)
		if !strings.Contains(string(raw), `"name":"Journey Hospital"`) || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET /api/v1/org = %s, Cache-Control %q", raw, resp.Header.Get("Cache-Control"))
		}
	})

	var s struct {
		PasswordSet bool `json:"passwordSet"`
		LineLinked  bool `json:"lineLinked"`
	}
	t.Run("AC-09/the invited person signs in with staff ID and code, and has no password yet", func(t *testing.T) {
		_, raw := b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": strings.ToLower(m[1])}, http.StatusOK)
		if err := json.Unmarshal(raw, &s); err != nil || s.PasswordSet {
			t.Fatalf("session = %s, want no password set", raw)
		}
		if b.cookie == nil || !b.cookie.Secure || !b.cookie.HttpOnly || b.cookie.Domain != "" {
			t.Fatalf("cookie = %+v, want a host-only Secure HttpOnly session cookie", b.cookie)
		}
	})
	t.Run("AC-09/until they set a password, member routes refuse them", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusForbidden)
	})
	t.Run("AC-09/then they set a password, and are asked to link LINE", func(t *testing.T) {
		_, raw := b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
		if err := json.Unmarshal(raw, &s); err != nil || !s.PasswordSet || s.LineLinked {
			t.Fatalf("session = %s, want a password set and LINE not linked, so the app asks", raw)
		}
	})
	t.Run("AC-09/linking LINE needs explicit consent, then goes to LINE's consent screen", func(t *testing.T) {
		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": false}, http.StatusUnprocessableEntity)
		_, raw := b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK)
		var body struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(body.AuthorizeURL)
		if err != nil || u.Host != "access.line.me" || u.Query().Get("client_id") != "1660000000" ||
			u.Query().Get("redirect_uri") != "https://"+b.host+"/api/v1/line/callback" || u.Query().Get("state") == "" {
			t.Errorf("authorize URL = %s, want LINE's, for the channel, back to this host's callback over HTTPS", body.AuthorizeURL)
		}
		if strings.Contains(body.AuthorizeURL, "journey-secret") {
			t.Error("the authorize URL carries the channel secret")
		}
	})
	t.Run("AC-09/another site cannot start a link for them", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, "http://"+b.addr+"/api/v1/line/link", strings.NewReader(`{"consent":true}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = b.host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		if a := do(b.client, req); a.status != http.StatusForbidden || !strings.Contains(a.body, "bad_origin") {
			t.Errorf("cross-site POST /api/v1/line/link = %d %s, want 403 bad_origin", a.status, a.body)
		}
	})
	t.Run("AC-09/after signing out, they sign in with the password", func(t *testing.T) {
		b.expect(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
		b.expect(http.MethodGet, "/api/v1/session", nil, http.StatusUnauthorized)
		b.expect(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "A0001", "password": "correct horse 1"}, http.StatusOK)
	})
	t.Run("AC-09/LINE sending back a browser with no session lands on the app's LINE page", func(t *testing.T) {
		b.cookie = nil
		resp, _ := b.expect(http.MethodGet, "/api/v1/line/callback?state=x&code=y", nil, http.StatusSeeOther)
		to := resp.Header.Get("Location")
		if to != "/link-line?result=failed" {
			t.Fatalf("callback without a session sent the browser to %q, want /link-line?result=failed", to)
		}
		if _, raw := b.expect(http.MethodGet, to, nil, http.StatusOK); !strings.Contains(string(raw), "page:link-line") {
			t.Errorf("GET %s = %s, want the LINE page", to, raw)
		}
	})
}
```

Run from `src/server/`: `go test -race ./cmd/vein-api/ -run TestAC09AnInvitedPerson -v`
Expected: PASS already, with eight `AC-09/…` subtests: Tasks 9 to 13 built
every part it uses. It is this plan's end-to-end acceptance test; a
regression in any of those tasks fails it.

- [ ] **Step 2: Write the failing screen tests**

`src/test/session.ts`, the session and API replies the screen tests share:

```ts
import type { Session } from '../api/client';
import { json, mockFetch, type Reply } from './fetch';

// session is a signed-in person with a password and no LINE link, changed
// by overrides.
export function session(overrides: Partial<Session> = {}): Session {
  return {
    person: { id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01', staffId: 'A0001', name: 'สมชาย ใจดี' },
    passwordSet: true,
    lineLinked: false,
    grants: [],
    ...overrides,
  };
}

// serve mocks the API: the organisation every page's frame asks for, and
// the given replies.
export function serve(replies: Record<string, Reply>) {
  return mockFetch({
    'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }),
    ...replies,
  });
}
```

Create the tests beside their screens:

`src/screens/FirstSignInScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { FirstSignInScreen } from './FirstSignInScreen';

describe('AC-09 first sign-in with a one-time code', () => {
  it('signs in with staff ID and code, then goes to set a password', async () => {
    const seen = serve({
      'POST /api/v1/session/code': () => json(session({ passwordSet: false })),
    });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), '83aca 3wvxd');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/session/code',
      body: { staffId: 'A0001', code: '83aca 3wvxd' },
    });
  });

  it('says a refused code in Thai, whatever was wrong', async () => {
    serve({ 'POST /api/v1/session/code': () => apiError(401, 'invalid_credentials') });
    renderAt(<FirstSignInScreen />, '/first-sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสครั้งเดียว'), 'WRONG-CODE0');
    await userEvent.click(screen.getByRole('button', { name: 'ถัดไป' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รหัสพนักงาน รหัสผ่าน หรือรหัสครั้งเดียวไม่ถูกต้อง',
    );
    expect(location()).toBe('/first-sign-in');
  });
});
```

`src/screens/SetPasswordScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SetPasswordScreen } from './SetPasswordScreen';

describe('AC-09 first sign-in sets a password', () => {
  it('sets a password, with no current one, then asks to link LINE', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => json(session()),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    expect(screen.queryByLabelText('รหัสผ่านปัจจุบัน')).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(location()).toBe('/link-line');
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/session/password',
      body: { password: 'correct horse 1' },
    });
  });

  it('will not send a password the two fields disagree on', async () => {
    const seen = serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('รหัสผ่านทั้งสองช่องไม่ตรงกัน');
    expect(seen.some((r) => r.method === 'PUT')).toBe(false);
  });

  it("shows the server's password rule in Thai", async () => {
    serve({
      'GET /api/v1/session': () => json(session({ passwordSet: false })),
      'PUT /api/v1/session/password': () => apiError(422, 'password_too_short', { min: 8 }),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านใหม่'), 'short');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'short');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รหัสผ่านต้องมีอย่างน้อย 8 ตัวอักษร',
    );
  });

  it('asks for the current password once one is set, and goes home if LINE is linked', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session({ lineLinked: true })),
      'PUT /api/v1/session/password': () => json(session({ lineLinked: true })),
    });
    renderAt(<SetPasswordScreen />, '/set-password');
    await userEvent.type(await screen.findByLabelText('รหัสผ่านปัจจุบัน'), 'correct horse 1');
    await userEvent.type(screen.getByLabelText('รหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.type(screen.getByLabelText('ยืนยันรหัสผ่านใหม่'), 'correct horse 2');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึกรหัสผ่าน' }));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: '/api/v1/session/password',
      body: { currentPassword: 'correct horse 1', password: 'correct horse 2' },
    });
  });

  it('sends a visitor without a session to sign in', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(<SetPasswordScreen />, '/set-password');
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
  });
});
```

`src/screens/LinkLineScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { browser } from '../browser';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { serve } from '../test/session';
import { LinkLineScreen } from './LinkLineScreen';

const consent = 'ฉันยินยอมให้ Vein เชื่อมต่อกับบัญชี LINE ของฉันเพื่อส่งการแจ้งเตือน';

describe('AC-09 first sign-in asks to link LINE, with explicit consent', () => {
  it('links LINE only once the person agrees', async () => {
    const assign = vi.spyOn(browser, 'assign').mockImplementation(() => undefined);
    const seen = serve({
      'POST /api/v1/line/link': () =>
        json({ authorizeUrl: 'https://access.line.me/oauth2/v2.1/authorize?state=s' }),
    });
    renderAt(<LinkLineScreen />, '/link-line');
    const link = await screen.findByRole('button', { name: 'เชื่อมต่อ LINE' });
    expect(link).toBeDisabled();
    await userEvent.click(screen.getByLabelText(consent));
    expect(link).toBeEnabled();
    await userEvent.click(link);
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith('https://access.line.me/oauth2/v2.1/authorize?state=s');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/line/link',
      body: { consent: true },
    });
  });

  it('lets the person skip linking for now', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line');
    expect(await screen.findByRole('link', { name: 'ข้ามไปก่อน' })).toHaveAttribute('href', '/');
  });

  it('says when LINE cannot be linked yet', async () => {
    serve({ 'POST /api/v1/line/link': () => apiError(503, 'line_unavailable') });
    renderAt(<LinkLineScreen />, '/link-line');
    await userEvent.click(await screen.findByLabelText(consent));
    await userEvent.click(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('ยังเชื่อมต่อ LINE ไม่ได้ในขณะนี้');
  });

  it('says how linking went when LINE sends the person back', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line?result=linked');
    expect(await screen.findByRole('status')).toHaveTextContent('เชื่อมต่อ LINE เรียบร้อยแล้ว');
    expect(screen.getByRole('link', { name: 'ไปต่อ' })).toHaveAttribute('href', '/');
  });

  it('says so when linking failed, and asks for consent again', async () => {
    serve({});
    renderAt(<LinkLineScreen />, '/link-line?result=failed');
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อ LINE ไม่สำเร็จ');
    expect(screen.getByRole('button', { name: 'เชื่อมต่อ LINE' })).toBeDisabled();
  });
});
```

`src/components/SessionGate.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SessionGate } from './SessionGate';

describe('AC-09 first sign-in: the session gate', () => {
  it('sends a visitor without a session to sign in', async () => {
    serve({ 'GET /api/v1/session': () => apiError(401, 'no_session') });
    renderAt(<SessionGate>member page</SessionGate>, '/');
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(screen.queryByText('member page')).not.toBeInTheDocument();
  });

  it('sends a person who has no password yet to set one', async () => {
    serve({ 'GET /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SessionGate>member page</SessionGate>, '/link-line');
    await waitFor(() => {
      expect(location()).toBe('/set-password');
    });
    expect(screen.queryByText('member page')).not.toBeInTheDocument();
  });

  it('lets a person with a password in', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<SessionGate>member page</SessionGate>, '/');
    expect(await screen.findByText('member page')).toBeInTheDocument();
    expect(location()).toBe('/');
  });
});
```

`src/screens/SignInScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { apiError, json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { SignInScreen } from './SignInScreen';

describe('signing in with a password', () => {
  it('signs in with staff ID and password and goes home', async () => {
    const seen = serve({ 'POST /api/v1/session': () => json(session()) });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'correct horse 1');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/');
    });
    expect(seen).toContainEqual({
      method: 'POST',
      path: '/api/v1/session',
      body: { staffId: 'A0001', password: 'correct horse 1' },
    });
  });

  it('says when sign-in is locked, and until when', async () => {
    serve({
      'POST /api/v1/session': () => apiError(429, 'locked', { until: '2026-10-04T09:15:00Z' }),
    });
    renderAt(<SignInScreen />, '/sign-in');
    await userEvent.type(await screen.findByLabelText('รหัสพนักงาน'), 'A0001');
    await userEvent.type(screen.getByLabelText('รหัสผ่าน'), 'wrong');
    await userEvent.click(screen.getByRole('button', { name: 'เข้าสู่ระบบ' }));
    const time = new Date('2026-10-04T09:15:00Z').toLocaleTimeString('th', {
      hour: '2-digit',
      minute: '2-digit',
    });
    expect(await screen.findByRole('alert')).toHaveTextContent(`ลองใหม่ได้หลังเวลา ${time}`);
  });

  it('offers the first sign-in with a code', async () => {
    serve({});
    renderAt(<SignInScreen />, '/sign-in');
    expect(
      await screen.findByRole('link', { name: 'เข้าสู่ระบบครั้งแรก? ใช้รหัสครั้งเดียว' }),
    ).toHaveAttribute('href', '/first-sign-in');
  });
});
```

`src/screens/HomeScreen.test.tsx`:

```tsx
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { json } from '../test/fetch';
import { location } from '../test/navigation';
import { renderAt } from '../test/render';
import { serve, session } from '../test/session';
import { HomeScreen } from './HomeScreen';

describe('the home screen', () => {
  it('greets the person at their hospital', async () => {
    serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: 'สวัสดี สมชาย ใจดี' })).toBeInTheDocument();
    expect(await screen.findByText('ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา')).toBeInTheDocument();
  });

  it('signs out', async () => {
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      'DELETE /api/v1/session': () => new Response(null, { status: 204 }),
    });
    renderAt(<HomeScreen />, '/');
    await userEvent.click(await screen.findByRole('button', { name: 'ออกจากระบบ' }));
    await waitFor(() => {
      expect(location()).toBe('/sign-in');
    });
    expect(seen).toContainEqual({ method: 'DELETE', path: '/api/v1/session', body: undefined });
  });
});
```

`/` now needs a session, so the frame's tests render the sign-in screen:

```diff
--- a/src/web/src/components/Frame.test.tsx
+++ b/src/web/src/components/Frame.test.tsx
@@ -1,37 +1,32 @@
 import { screen } from '@testing-library/react';
 import userEvent from '@testing-library/user-event';
-import { HomeScreen } from '../screens/HomeScreen';
+import { SignInScreen } from '../screens/SignInScreen';
 import { apiError, json, mockFetch } from '../test/fetch';
 import { renderAt } from '../test/render';
 
 describe('the app frame', () => {
   it('shows the hospital this address names, in Thai by default', async () => {
     mockFetch({ 'GET /api/v1/org': () => json({ name: 'โรงพยาบาลวัฒนา', slug: 'wattana' }) });
-    renderAt(<HomeScreen />);
-    expect(
-      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ โรงพยาบาลวัฒนา' }),
-    ).toBeInTheDocument();
+    renderAt(<SignInScreen />, '/sign-in');
+    expect(await screen.findByText('โรงพยาบาลวัฒนา')).toBeInTheDocument();
+    expect(screen.getByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
     expect(document.documentElement.lang).toBe('th');
   });
 
   it('switches to English and back, and keeps the choice', async () => {
     mockFetch({ 'GET /api/v1/org': () => json({ name: 'Wattana Hospital', slug: 'wattana' }) });
-    renderAt(<HomeScreen />);
+    renderAt(<SignInScreen />, '/sign-in');
     await userEvent.click(await screen.findByRole('button', { name: 'English' }));
-    expect(
-      await screen.findByRole('heading', { name: 'Welcome to Wattana Hospital' }),
-    ).toBeInTheDocument();
+    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
     expect(document.documentElement.lang).toBe('en');
     expect(localStorage.getItem('vein.language')).toBe('en');
     await userEvent.click(screen.getByRole('button', { name: 'ไทย' }));
-    expect(
-      await screen.findByRole('heading', { name: 'ยินดีต้อนรับสู่ Wattana Hospital' }),
-    ).toBeInTheDocument();
+    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
   });
 
   it('says so when no hospital uses the address', async () => {
     mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
-    renderAt(<HomeScreen />);
+    renderAt(<SignInScreen />, '/sign-in');
     expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบโรงพยาบาลของที่อยู่นี้');
   });
 });
```

Run from `src/web/`: `pnpm test`
Expected: FAIL: Vitest cannot resolve `./FirstSignInScreen`,
`./SetPasswordScreen`, `../browser`, `./SessionGate`, `./SignInScreen` and
`../screens/SignInScreen`; `HomeScreen.test.tsx` fails to find its greeting
and its sign-out button.

- [ ] **Step 3: Write the screens**

`src/browser.ts`:

```ts
// browser is what the app asks of the browser itself, behind one object so
// tests can see it: leaving the app for another site, such as LINE's
// consent screen. jsdom does not let a test spy on window.location.assign.
export const browser = {
  assign(url: string): void {
    window.location.assign(url);
  },
};
```

The session's type, from the contract:

```diff
--- a/src/web/src/api/client.ts
+++ b/src/web/src/api/client.ts
@@ -2,6 +2,7 @@
 import type { components, paths } from './schema';
 
 export type Org = components['schemas']['Org'];
+export type Session = components['schemas']['Session'];
 
 // origin is this page's origin. `pnpm build` renders every page in Node,
 // where there is no window and no request is sent, so any origin will do
```

`src/api/queries.ts` in full: the session query and mutations. Each
mutation that answers a session keeps it as the cached session, so the next
screen has it at once; signing out forgets everything but the organisation:

```ts
import {
  QueryCache,
  QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { ApiError, api, toApiError, unwrap, type Session } from './client';

// keys are the TanStack Query keys of the API's data, in one place.
export const keys = {
  org: ['org'] as const,
  session: ['session'] as const,
};

// newQueryClient returns the app's query cache: data is fresh for a minute,
// and a refusal (4xx) is never retried, since asking again changes nothing.
// A 401 from any query means the session has ended, so the cached session
// becomes null and SessionGate sends the person to sign in.
export function newQueryClient(): QueryClient {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      onError: (error) => {
        if (error instanceof ApiError && error.status === 401) {
          client.setQueryData(keys.session, null);
        }
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 60_000,
        retry: (failures, error) =>
          !(error instanceof ApiError && error.status < 500) && failures < 3,
      },
    },
  });
  return client;
}

// useOrg is the organisation this page's host names.
export function useOrg() {
  return useQuery({
    queryKey: keys.org,
    queryFn: async () => unwrap(await api.GET('/org')),
    staleTime: Infinity,
  });
}

// useSession is the signed-in person, or null when no one is signed in.
export function useSession() {
  return useQuery({
    queryKey: keys.session,
    queryFn: async (): Promise<Session | null> => {
      const result = await api.GET('/session');
      if (result.response.status === 401) {
        return null;
      }
      return unwrap(result);
    },
  });
}

// useSessionMutation runs a call that answers the session, and keeps the
// answer as the session, so the next screen has it at once.
function useSessionMutation<T>(call: (input: T) => Promise<Session>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSuccess: (session) => {
      client.setQueryData(keys.session, session);
    },
  });
}

export function useSignIn() {
  return useSessionMutation(async (body: { staffId: string; password: string }) =>
    unwrap(await api.POST('/session', { body })),
  );
}

export function useSignInWithCode() {
  return useSessionMutation(async (body: { staffId: string; code: string }) =>
    unwrap(await api.POST('/session/code', { body })),
  );
}

export function useSetPassword() {
  return useSessionMutation(async (body: { currentPassword?: string; password: string }) =>
    unwrap(await api.PUT('/session/password', { body })),
  );
}

// useSignOut ends the session and forgets everything the cache holds.
export function useSignOut() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { error, response } = await api.DELETE('/session');
      if (error !== undefined) {
        throw toApiError(response, error);
      }
    },
    onSuccess: () => {
      client.removeQueries({ predicate: (q) => q.queryKey[0] !== keys.org[0] });
      client.setQueryData(keys.session, null);
    },
  });
}

// useStartLineLink records the person's consent and returns LINE's consent
// screen to send them to (AC-09).
export function useStartLineLink() {
  return useMutation({
    mutationFn: async () => unwrap(await api.POST('/line/link', { body: { consent: true } })),
  });
}
```

The shared pieces:

```tsx
'use client';

import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';

// ErrorMessage shows a refusal in the reader's language: an API error by its
// code and parameters, anything else as a general failure. A lock's end
// time is shown as a local time; Buddhist-era dates are Plan 5's (AC-11).
export function ErrorMessage({ error }: { error: unknown }) {
  const { t, i18n } = useTranslation();
  if (!error) {
    return null;
  }
  let text = t('error.unknown');
  if (error instanceof ApiError && i18n.exists(`error.${error.code}`)) {
    const params: Record<string, unknown> = { ...error.params };
    if (typeof params.until === 'string') {
      params.time = new Date(params.until).toLocaleTimeString(i18n.language, {
        hour: '2-digit',
        minute: '2-digit',
      });
    }
    text = t(`error.${error.code}`, params);
  }
  return (
    <p role="alert" className="text-red-700">
      {text}
    </p>
  );
}
```
```tsx
'use client';

import { useId } from 'react';

// Field is a labelled text input.
export function Field(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: 'text' | 'password';
  autoComplete: string;
  hint?: string;
}) {
  const id = useId();
  const hintId = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <input
        id={id}
        type={props.type ?? 'text'}
        value={props.value}
        autoComplete={props.autoComplete}
        aria-describedby={props.hint ? hintId : undefined}
        required
        className="rounded border border-slate-400 px-3 py-2"
        onChange={(e) => {
          props.onChange(e.target.value);
        }}
      />
      {props.hint && (
        <p id={hintId} className="text-sm text-slate-600">
          {props.hint}
        </p>
      )}
    </div>
  );
}
```
```tsx
'use client';

import { useRouter } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession } from '../api/queries';
import { ErrorMessage } from './ErrorMessage';

// SessionGate shows children only to a signed-in person who has set a
// password: anyone else goes to sign in, and a person who signed in with a
// one-time code goes to set their password first (AC-09). A static export
// has no server to redirect, so the gate does it in the browser; the API,
// not the gate, decides what anyone may see.
export function SessionGate({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const to =
    session.data === null
      ? '/sign-in'
      : session.data && !session.data.passwordSet
        ? '/set-password'
        : undefined;
  useEffect(() => {
    if (to) {
      router.replace(to);
    }
  }, [router, to]);
  if (session.isError) {
    return <ErrorMessage error={session.error} />;
  }
  if (!session.data?.passwordSet) {
    return <p>{t('app.loading')}</p>;
  }
  return children;
}
```

The screens, and `HomeScreen.tsx` in full:

```tsx
'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSignIn } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// SignInScreen signs a person in with their staff ID and password.
export function SignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignIn();
  const [staffId, setStaffId] = useState('');
  const [password, setPassword] = useState('');
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        signIn.mutate(
          { staffId, password },
          {
            onSuccess: (session) => {
              router.replace(session.passwordSet ? '/' : '/set-password');
            },
          },
        );
      }}
    >
      <h1 className="text-xl font-semibold">{t('signIn.title')}</h1>
      <Field
        label={t('signIn.staffId')}
        value={staffId}
        onChange={setStaffId}
        autoComplete="username"
      />
      <Field
        label={t('signIn.password')}
        type="password"
        value={password}
        onChange={setPassword}
        autoComplete="current-password"
      />
      <ErrorMessage error={signIn.error} />
      <button
        type="submit"
        disabled={signIn.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('signIn.submit')}
      </button>
      <Link href="/first-sign-in" className="text-center underline">
        {t('signIn.firstTime')}
      </Link>
    </form>
  );
}
```
```tsx
'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSignInWithCode } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// FirstSignInScreen signs an invited person in, the first time, with their
// staff ID and the one-time code they were given; they then set a password
// (AC-09).
export function FirstSignInScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const signIn = useSignInWithCode();
  const [staffId, setStaffId] = useState('');
  const [code, setCode] = useState('');
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        signIn.mutate(
          { staffId, code },
          {
            onSuccess: () => {
              router.replace('/set-password');
            },
          },
        );
      }}
    >
      <h1 className="text-xl font-semibold">{t('firstSignIn.title')}</h1>
      <p>{t('firstSignIn.hint')}</p>
      <Field
        label={t('signIn.staffId')}
        value={staffId}
        onChange={setStaffId}
        autoComplete="username"
      />
      <Field
        label={t('firstSignIn.code')}
        value={code}
        onChange={setCode}
        autoComplete="one-time-code"
      />
      <ErrorMessage error={signIn.error} />
      <button
        type="submit"
        disabled={signIn.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('firstSignIn.submit')}
      </button>
      <Link href="/sign-in" className="text-center underline">
        {t('firstSignIn.havePassword')}
      </Link>
    </form>
  );
}
```
```tsx
'use client';

import { useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSession, useSetPassword } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';
import { Field } from '../components/Field';

// MIN_PASSWORD_LENGTH is the server's rule (auth.MinPasswordLength), shown as
// a hint; the server is the one that enforces it.
const MIN_PASSWORD_LENGTH = 8;

// SetPasswordScreen sets the person's password: right after a first
// sign-in, with no current password, or later, with it. Then a person
// without LINE linked is asked to link it (AC-09).
export function SetPasswordScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const session = useSession();
  const setPassword = useSetPassword();
  const [current, setCurrent] = useState('');
  const [password, setNew] = useState('');
  const [confirm, setConfirm] = useState('');
  const [mismatch, setMismatch] = useState(false);
  const signedOut = session.data === null;
  useEffect(() => {
    if (signedOut) {
      router.replace('/sign-in');
    }
  }, [router, signedOut]);
  if (!session.data) {
    return <p>{t('app.loading')}</p>;
  }
  const needsCurrent = session.data.passwordSet;
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (password !== confirm) {
          setMismatch(true);
          return;
        }
        setMismatch(false);
        setPassword.mutate(needsCurrent ? { currentPassword: current, password } : { password }, {
          onSuccess: (s) => {
            router.replace(s.lineLinked ? '/' : '/link-line');
          },
        });
      }}
    >
      <h1 className="text-xl font-semibold">{t('setPassword.title')}</h1>
      {needsCurrent && (
        <Field
          label={t('setPassword.current')}
          type="password"
          value={current}
          onChange={setCurrent}
          autoComplete="current-password"
        />
      )}
      <Field
        label={t('setPassword.new')}
        type="password"
        value={password}
        onChange={setNew}
        autoComplete="new-password"
        hint={t('setPassword.hint', { min: MIN_PASSWORD_LENGTH })}
      />
      <Field
        label={t('setPassword.confirm')}
        type="password"
        value={confirm}
        onChange={setConfirm}
        autoComplete="new-password"
      />
      {mismatch && (
        <p role="alert" className="text-red-700">
          {t('setPassword.mismatch')}
        </p>
      )}
      <ErrorMessage error={setPassword.error} />
      <button
        type="submit"
        disabled={setPassword.isPending}
        className="rounded bg-slate-800 px-4 py-2 text-white"
      >
        {t('setPassword.submit')}
      </button>
    </form>
  );
}
```
```tsx
'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useStartLineLink } from '../api/queries';
import { browser } from '../browser';
import { ErrorMessage } from '../components/ErrorMessage';

// The results the LINE callback sends the person back with
// (/link-line?result=…, internal/httpapi/line.go).
const results = ['linked', 'cancelled', 'taken', 'failed'] as const;
type Result = (typeof results)[number];

function isResult(value: string | null): value is Result {
  return results.some((r) => r === value);
}

// LinkLineScreen asks the person to link LINE, which needs their explicit
// consent: the button works only once they tick the box (AC-09). They may
// skip it for now. When LINE sends them back, it says how it went. It reads
// the query string, so its page wraps it in <Suspense>.
export function LinkLineScreen() {
  const { t } = useTranslation();
  const result = useSearchParams().get('result');
  const start = useStartLineLink();
  const [consent, setConsent] = useState(false);
  const consentId = useId();
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">{t('linkLine.title')}</h1>
      {isResult(result) &&
        (result === 'linked' ? (
          <p role="status" className="text-green-800">
            {t('linkLine.result.linked')}
          </p>
        ) : (
          <p role="alert" className="text-red-700">
            {t(`linkLine.result.${result}`)}
          </p>
        ))}
      {result === 'linked' ? (
        <Link href="/" className="rounded bg-slate-800 px-4 py-2 text-center text-white">
          {t('linkLine.continue')}
        </Link>
      ) : (
        <>
          <p>{t('linkLine.why')}</p>
          <div className="flex items-start gap-2">
            <input
              id={consentId}
              type="checkbox"
              checked={consent}
              className="mt-1"
              onChange={(e) => {
                setConsent(e.target.checked);
              }}
            />
            <label htmlFor={consentId}>{t('linkLine.consent')}</label>
          </div>
          <ErrorMessage error={start.error} />
          <button
            type="button"
            disabled={!consent || start.isPending}
            className="rounded bg-green-700 px-4 py-2 text-white disabled:opacity-50"
            onClick={() => {
              start.mutate(undefined, {
                onSuccess: ({ authorizeUrl }) => {
                  browser.assign(authorizeUrl);
                },
              });
            }}
          >
            {t('linkLine.submit')}
          </button>
          <Link href="/" className="text-center underline">
            {t('linkLine.skip')}
          </Link>
        </>
      )}
    </section>
  );
}
```
```tsx
'use client';

import { useRouter } from 'next/navigation';
import { useTranslation } from 'react-i18next';
import { useOrg, useSession, useSignOut } from '../api/queries';
import { ErrorMessage } from '../components/ErrorMessage';

// HomeScreen welcomes the signed-in person to their hospital. SessionGate
// lets only a person who has set a password reach it.
export function HomeScreen() {
  const { t } = useTranslation();
  const router = useRouter();
  const org = useOrg();
  const session = useSession();
  const signOut = useSignOut();
  return (
    <section className="flex flex-col gap-4">
      <h1 className="text-xl font-semibold">
        {t('home.hello', { name: session.data?.person.name ?? '' })}
      </h1>
      {org.data && <p>{t('home.welcome', { org: org.data.name })}</p>}
      <ErrorMessage error={signOut.error} />
      <button
        type="button"
        className="self-start rounded border border-slate-400 px-4 py-2"
        onClick={() => {
          signOut.mutate(undefined, {
            onSuccess: () => {
              router.replace('/sign-in');
            },
          });
        }}
      >
        {t('home.signOut')}
      </button>
    </section>
  );
}
```

The routes. Move the home page into the group, one folder deeper:
`git mv src/web/app/page.tsx 'src/web/app/(member)/page.tsx'`, then:

`app/(member)/page.tsx`:

```tsx
import { HomeScreen } from '../../src/screens/HomeScreen';

export default function HomePage() {
  return <HomeScreen />;
}
```

`app/(member)/layout.tsx`:

```tsx
import type { ReactNode } from 'react';
import { SessionGate } from '../../src/components/SessionGate';

// The pages in (member) are for a signed-in person who has set a password;
// the group adds nothing to their paths.
export default function MemberLayout({ children }: { children: ReactNode }) {
  return <SessionGate>{children}</SessionGate>;
}
```

`app/(member)/link-line/page.tsx`:

```tsx
import { Suspense } from 'react';
import { LinkLineScreen } from '../../../src/screens/LinkLineScreen';

// LinkLineScreen reads ?result=, which a static export knows only in the
// browser, so it renders inside a Suspense boundary.
export default function LinkLinePage() {
  return (
    <Suspense>
      <LinkLineScreen />
    </Suspense>
  );
}
```

`app/sign-in/page.tsx`:

```tsx
import { SignInScreen } from '../../src/screens/SignInScreen';

export default function SignInPage() {
  return <SignInScreen />;
}
```

`app/first-sign-in/page.tsx`:

```tsx
import { FirstSignInScreen } from '../../src/screens/FirstSignInScreen';

export default function FirstSignInPage() {
  return <FirstSignInScreen />;
}
```

`app/set-password/page.tsx`:

```tsx
import { SetPasswordScreen } from '../../src/screens/SetPasswordScreen';

export default function SetPasswordPage() {
  return <SetPasswordScreen />;
}
```

The texts, Thai and English, every key in both:

```json
{
  "app": { "loading": "กำลังโหลด…" },
  "language": { "th": "ไทย", "en": "English", "label": "ภาษา" },
  "org": { "notFound": "ไม่พบโรงพยาบาลของที่อยู่นี้ โปรดตรวจสอบที่อยู่เว็บ" },
  "home": {
    "welcome": "ยินดีต้อนรับสู่ {{org}}",
    "hello": "สวัสดี {{name}}",
    "signOut": "ออกจากระบบ"
  },
  "notFound": { "title": "ไม่พบหน้านี้", "home": "กลับหน้าแรก" },
  "signIn": {
    "title": "เข้าสู่ระบบ",
    "staffId": "รหัสพนักงาน",
    "password": "รหัสผ่าน",
    "submit": "เข้าสู่ระบบ",
    "firstTime": "เข้าสู่ระบบครั้งแรก? ใช้รหัสครั้งเดียว"
  },
  "firstSignIn": {
    "title": "เข้าสู่ระบบครั้งแรก",
    "hint": "ใช้รหัสพนักงานและรหัสครั้งเดียวที่ได้รับจากผู้ดูแลระบบ",
    "code": "รหัสครั้งเดียว",
    "submit": "ถัดไป",
    "havePassword": "มีรหัสผ่านแล้ว? เข้าสู่ระบบ"
  },
  "setPassword": {
    "title": "ตั้งรหัสผ่าน",
    "current": "รหัสผ่านปัจจุบัน",
    "new": "รหัสผ่านใหม่",
    "confirm": "ยืนยันรหัสผ่านใหม่",
    "hint": "อย่างน้อย {{min}} ตัวอักษร",
    "mismatch": "รหัสผ่านทั้งสองช่องไม่ตรงกัน",
    "submit": "บันทึกรหัสผ่าน"
  },
  "linkLine": {
    "title": "เชื่อมต่อ LINE",
    "why": "เชื่อมต่อบัญชี LINE เพื่อรับการแจ้งเตือนเรื่องเวรของคุณทาง LINE",
    "consent": "ฉันยินยอมให้ Vein เชื่อมต่อกับบัญชี LINE ของฉันเพื่อส่งการแจ้งเตือน",
    "submit": "เชื่อมต่อ LINE",
    "skip": "ข้ามไปก่อน",
    "continue": "ไปต่อ",
    "result": {
      "linked": "เชื่อมต่อ LINE เรียบร้อยแล้ว",
      "cancelled": "ยังไม่ได้เชื่อมต่อ LINE เพราะยกเลิกที่หน้าของ LINE",
      "taken": "บัญชี LINE นี้เชื่อมต่อกับผู้ใช้คนอื่นแล้ว",
      "failed": "เชื่อมต่อ LINE ไม่สำเร็จ โปรดลองใหม่อีกครั้ง"
    }
  },
  "error": {
    "unknown": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
    "internal": "เกิดข้อผิดพลาด โปรดลองใหม่อีกครั้ง",
    "unavailable": "ระบบไม่ว่างในขณะนี้ โปรดลองใหม่อีกครั้ง",
    "not_found": "ไม่พบข้อมูลที่ต้องการ",
    "bad_request": "คำขอไม่ถูกต้อง",
    "invalid_credentials": "รหัสพนักงาน รหัสผ่าน หรือรหัสครั้งเดียวไม่ถูกต้อง",
    "locked": "ลองผิดหลายครั้งเกินไป ลองใหม่ได้หลังเวลา {{time}}",
    "no_session": "โปรดเข้าสู่ระบบอีกครั้ง",
    "password_required": "โปรดตั้งรหัสผ่านก่อน",
    "password_too_short": "รหัสผ่านต้องมีอย่างน้อย {{min}} ตัวอักษร",
    "password_too_long": "รหัสผ่านยาวได้ไม่เกิน {{max}} ตัวอักษร",
    "password_invalid": "รหัสผ่านมีอักขระที่ใช้ไม่ได้",
    "password_is_staff_id": "รหัสผ่านต้องไม่ซ้ำกับรหัสพนักงาน",
    "wrong_password": "รหัสผ่านปัจจุบันไม่ถูกต้อง",
    "person_inactive": "บัญชีนี้ถูกปิดการใช้งานแล้ว โปรดติดต่อผู้ดูแลระบบ",
    "consent_required": "โปรดยืนยันความยินยอมก่อนเชื่อมต่อ LINE",
    "line_unavailable": "ยังเชื่อมต่อ LINE ไม่ได้ในขณะนี้ ข้ามไปก่อนได้",
    "forbidden": "คุณไม่มีสิทธิ์ทำรายการนี้"
  }
}
```
```json
{
  "app": { "loading": "Loading…" },
  "language": { "th": "ไทย", "en": "English", "label": "Language" },
  "org": { "notFound": "No hospital uses this address. Check the web address." },
  "home": {
    "welcome": "Welcome to {{org}}",
    "hello": "Hello, {{name}}",
    "signOut": "Sign out"
  },
  "notFound": { "title": "Page not found", "home": "Back to the home page" },
  "signIn": {
    "title": "Sign in",
    "staffId": "Staff ID",
    "password": "Password",
    "submit": "Sign in",
    "firstTime": "First time? Use your one-time code"
  },
  "firstSignIn": {
    "title": "First sign-in",
    "hint": "Use your staff ID and the one-time code your administrator gave you.",
    "code": "One-time code",
    "submit": "Next",
    "havePassword": "Have a password? Sign in"
  },
  "setPassword": {
    "title": "Set your password",
    "current": "Current password",
    "new": "New password",
    "confirm": "Confirm the new password",
    "hint": "At least {{min}} characters",
    "mismatch": "The two passwords do not match.",
    "submit": "Save password"
  },
  "linkLine": {
    "title": "Link LINE",
    "why": "Link your LINE account to get notifications about your shifts in LINE.",
    "consent": "I agree that Vein may link to my LINE account to send me notifications.",
    "submit": "Link LINE",
    "skip": "Skip for now",
    "continue": "Continue",
    "result": {
      "linked": "LINE is linked.",
      "cancelled": "LINE is not linked: it was cancelled on LINE's page.",
      "taken": "This LINE account is linked to someone else.",
      "failed": "LINE could not be linked. Please try again."
    }
  },
  "error": {
    "unknown": "Something went wrong. Please try again.",
    "internal": "Something went wrong. Please try again.",
    "unavailable": "Vein is busy right now. Please try again.",
    "not_found": "Not found.",
    "bad_request": "The request was not valid.",
    "invalid_credentials": "The staff ID, password or code is wrong.",
    "locked": "Too many wrong tries. Try again after {{time}}.",
    "no_session": "Please sign in again.",
    "password_required": "Please set your password first.",
    "password_too_short": "A password needs at least {{min}} characters.",
    "password_too_long": "A password has at most {{max}} characters.",
    "password_invalid": "The password has a character that cannot be used.",
    "password_is_staff_id": "The password must not be your staff ID.",
    "wrong_password": "The current password is wrong.",
    "person_inactive": "This account has been switched off. Please contact your administrator.",
    "consent_required": "Please agree before linking LINE.",
    "line_unavailable": "LINE cannot be linked yet. You can skip this for now.",
    "forbidden": "You are not allowed to do this."
  }
}
```

Run: `pnpm format && pnpm typecheck && pnpm lint && pnpm test && pnpm build`
Expected: every command exits 0. `pnpm test` passes 23 tests in 7 files,
15 of them in `describe` blocks named `AC-09 first sign-in …`; run it three
times: the tests do not depend on timing. `pnpm build` lists `/`,
`/_not-found`, `/first-sign-in`, `/link-line`, `/set-password` and
`/sign-in` as static, and `out/` has `index.html`, `404.html`,
`first-sign-in.html`, `link-line.html`, `set-password.html` and
`sign-in.html`. Keep the `<Suspense>` in `app/(member)/link-line/page.tsx`:
Next asks for one around a component that calls `useSearchParams` in a
statically rendered page. The build does not catch its absence here,
because `SessionGate` renders only its loading text at build time, so the
screen is never rendered there.

- [ ] **Step 4: Check the coverage script reads the screen tests**

Run from `src/web/`: `pnpm test:json`, then from the repository root:

```bash
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md \
  --run --results src/web/test-results/vitest.json --ticket VEIN-026 --check --list-tests
```

Expected: AC-09 is `pass`, naming VEIN-026 and the tickets that defer to
it; `--list-tests` lists the Go tests and the 15 Vitest tests
`… src/web/src/… AC-09 first sign-in …`, each `pass`; the last line is
`Check: PASS`. System design ran it on this tree and got exactly that.

- [ ] **Step 5: Sign in in a real browser**

From `src/web/`, run `pnpm build`. From `src/server/`, with the database
migrated and an organisation created by `create-org`:

```bash
export VEIN_DATABASE_URL='postgres://vein_app:vein_app@localhost:55432/vein?sslmode=disable'
VEIN_WEB_DIR=../web/out go run ./cmd/vein-api
```

Open `http://<slug>.localhost:8080/` in Chrome or Firefox, with the
developer tools' console open:
1. the home page sends you to sign in; follow "first time" to the first
   sign-in: the app moves there without loading a new document, as for
   every move between screens below;
2. sign in with the staff ID and the code `create-org` printed, and set a
   password;
3. on the LINE screen, "Link LINE" stays disabled until you tick the box.
   Without `VEIN_LINE_CHANNEL_ID`, it answers that LINE cannot be linked
   yet; with a channel set, it takes the browser to
   `https://access.line.me/oauth2/v2.1/authorize` with the channel's
   `client_id`, a `state`, and this host's `/api/v1/line/callback`;
4. choose "Skip for now", and see "สวัสดี <name>"; reload, and it stays;
   choose English and reload, and it stays in English;
5. open `/link-line?result=failed` and see that linking failed; open a path
   the app does not have and see its 404 page;
6. sign out, and sign in with the password;
7. at 360 px wide, nothing scrolls sideways (AC-12 groundwork);
8. the console reports no Content-Security-Policy violation on any page.
   Its only errors are the refusals the screens expect, each the browser's
   own "Failed to load resource" line: 401 from `GET /api/v1/session` while
   signed out, 503 from `POST /api/v1/line/link` without a channel, 404 for
   the unknown path, and 404 for `/favicon.ico`, since the app has no icon
   yet.

Verified during system design: all eight in headless Chromium, driven by
Playwright from a scratch directory, against `vein-api` serving the build
with the test database, and steps 1 to 7 again through `pnpm dev` behind
`VEIN_WEB_DEV_URL`; LINE's authorize page was intercepted in the browser,
so LINE was not called. One thing for Plan 5's Playwright tests: in the
real app, Next's route announcer is also `role="alert"`, so look for an
alert inside `main` (`page.locator('main').getByRole('alert')`); jsdom has
no announcer, so the Vitest tests are not affected. Safari needs the
`/etc/hosts` line in Task 15's README.

- [ ] **Step 6: Run every check and commit**

Run from `src/server/`: `gofmt -l . && go vet ./... && go test -race -count=1 ./...`
Run from `src/web/`: `pnpm format:check && pnpm typecheck && pnpm lint && pnpm check:api && pnpm test && pnpm build`

System design ran both on this tree: Go clean, every package `ok`; every
pnpm command exited 0.

```bash
git add src/web src/server/cmd/vein-api/journey_test.go
git commit -m "feat(web): first sign-in, password and LINE consent screens"
```

---

### Task 15: Write the READMEs and verify the plan (enabler)

Bring the server README up to date with what Plan 2 added, write the web
app's README, and verify the whole plan from a cold database.

The server README gains three things:
- how to run sign-in: `VEIN_BASE_DOMAIN`, `VEIN_WEB_DIR` (the Next.js
  static export in `src/web/out`), `VEIN_WEB_DEV_URL` (the proxy to
  `next dev` in development), the LINE channel, `create-org`, and
  subdomains in development;
- the new packages in its layout;
- an "API rules" section that every later endpoint follows.

The tenancy rules were updated in Tasks 1, 4 and 7, with the code they
describe.

Enabler: delivers no AC; it closes Plan 2.

**Files:**
- Modify: `src/server/README.md`
- Create: `src/web/README.md`

- [ ] **Step 1: Update the server README**

Docs only; checked by reading each sentence against the code of Tasks 9
to 14. Re-checked on 2026-10-08: the diff applies to the README as
VEIN-019 left it (`git apply --check`), and describes the Next.js export
and `VEIN_WEB_DEV_URL`:

````diff
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -36,8 +36,10 @@ go run ./cmd/vein-api
 From another terminal, `curl localhost:8080/healthz` answers
 `{"status":"ok"}`.
 
-`vein-api` with no argument serves, and `vein-api migrate` migrates; it
-refuses any other argument. Serving never migrates. It connects through
+`vein-api` with no argument serves, `vein-api migrate` migrates, and
+`vein-api create-org` creates an organisation (see
+[Organisations and sign-in](#organisations-and-sign-in)); it refuses any
+other command. Serving never migrates. It connects through
 `db.OpenApp`, which refuses a role that row-level security does not
 restrict: a superuser, a role with `BYPASSRLS`, the owner of any table
 with row-level security, forced or not, or a role that is a member of one
@@ -70,6 +72,41 @@ traced before the release check runs. On
 SIGINT or SIGTERM the server stops accepting connections and waits up to 10
 seconds for requests in flight; a second signal ends it at once.
 
+### Organisations and sign-in
+
+Each organisation is served at its own subdomain, `<slug>.<base domain>`,
+and the server finds the organisation from the request's host. Every API
+path is under `/api/v1`; the contract is
+[`internal/httpapi/openapi.json`](internal/httpapi/openapi.json). Serving
+reads these settings, besides `VEIN_DATABASE_URL` and `VEIN_ADDR`:
+
+| Variable | Default | Meaning |
+|---|---|---|
+| `VEIN_BASE_DOMAIN` | `localhost` | The domain each organisation is a subdomain of, such as `vein.example`. Off `localhost`, the session cookie is `Secure`, so serve over HTTPS. |
+| `VEIN_WEB_DIR` | unset: no app | The app's static export, `../web/out` after `pnpm build` in `src/web`, read when the server starts: one page per route at every path the API and `/healthz` do not take, `404.html` for any other, each page under a Content-Security-Policy with its inline scripts' hashes. Restart the server after a new build. |
+| `VEIN_WEB_DEV_URL` | unset | Development only: the address of `pnpm dev` (`next dev`), such as `http://127.0.0.1:3000`. The server passes the app's paths to it with the host unchanged. Not with `VEIN_WEB_DIR`, and only with the base domain `localhost`. |
+| `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as its callback URL. |
+
+Create an organisation with its first Org Admin, who gets a one-time code
+to sign in with (valid 72 hours), as the application role:
+
+```sh
+go run ./cmd/vein-api create-org -name 'Wattana Hospital' -slug wattana -admin-staff-id A0001 -admin-name 'Somchai Jaidee'
+```
+
+It prints the sign-in address and the code, and nowhere else keeps the
+code; to invite again, an Org Admin uses
+`POST /api/v1/people/{id}/invite`. With the default base domain, open
+`http://wattana.localhost:8080/first-sign-in`. Chrome and Firefox send
+every `*.localhost` name to this machine; Safari may not, so add each
+organisation you use to `/etc/hosts` (`sudo` needed):
+
+```sh
+echo '127.0.0.1 wattana.localhost' | sudo tee -a /etc/hosts
+```
+
+For `curl`, name the host: `curl -H 'Host: wattana.localhost:8080' localhost:8080/api/v1/org`.
+
 ### Without Docker
 
 Any PostgreSQL 16 or newer works if it has what `compose.yaml` and
@@ -173,14 +210,18 @@ With Docker, `docker compose down -v` resets everything.
 
 | Path | Holds |
 |---|---|
-| `cmd/vein-api` | The server binary: serve (no argument) and `migrate` |
-| `internal/httpapi` | HTTP handlers; so far only `GET /healthz` |
+| `cmd/vein-api` | The server binary: serve (no argument), `migrate` and `create-org` |
+| `internal/httpapi` | The HTTP server: `GET /healthz`, the JSON API under `/api/v1` (the route table in `routes.go`, the contract in `openapi.json`) and the app's files (`web.go`) |
 | `internal/db` | Connections (`Open`, and `OpenApp` and `OpenAppConfig`, which return the checked `AppPool`), `Migrate`, tenant scoping (`InOrg`), and the store helpers `CheckID`, `InSavepoint`, `ConstraintViolated` and `ErrNotFound` |
 | `internal/db/migrations` | Forward-only SQL migrations, applied in name order |
 | `internal/names` | Cleaning and checking the names every store takes |
 | `internal/org` | Organisations, the unit tree, trading boundaries |
 | `internal/track` | Profession tracks and rank ladders |
 | `internal/people` | Staff and unit memberships |
+| `internal/auth` | Password and code hashing, credentials, sessions |
+| `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
+| `internal/audit` | The append-only audit log's writer |
+| `internal/line` | LINE Login and the people's LINE links |
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/testdb` | Test helpers: pools on the migrated test database, and error assertions |
 | `compose.yaml`, `dev/initdb` | Local PostgreSQL: the Docker service and the role script |
@@ -416,3 +457,29 @@ statement that cannot run in a transaction block, such as
     (`names.MaxLength`). Never replace `name_has_visible_char`: PostgreSQL
     does not re-check rows when a function a check calls changes. A
     stricter rule is a new function and new checks.
+
+## API rules
+
+Every endpoint follows these rules, which the tests in `internal/httpapi`
+hold it to.
+
+1. Add a route only to the table in `routes.go`, with its access:
+   `public`, `signedIn`, `member` or `permitted` with one permission. Add
+   it to `openapi.json` with the same `x-vein-access` and
+   `x-vein-permission`; `TestRoutesMatchTheContract` fails until both
+   agree, and `pnpm gen:api` in `src/web` then updates the app's types.
+2. A `permitted` handler finds what it acts on, then calls
+   `authorize(unitID)` with the unit the permission must cover, before it
+   changes or shows anything. One that returns without calling it answers
+   500, and `TestAC58EveryRouteChecksAccess` fails. A unit, person or
+   other ID of another organisation reads as missing: 404 `not_found`.
+3. Assigning or removing a role also calls `Grants.CheckGrantable`, so no
+   one gives or takes away more than they hold.
+4. Record every change in the audit log with `call.record`, in the
+   request's transaction (AC-50), with IDs and display names only.
+5. Return the package's errors. `errors.go` maps each one a handler may
+   meet to a status and a code, which the app translates. Any other error
+   is logged and answered as 500 `internal`, never shown (rule 10).
+6. Use `call.ctx` for every database call or outside request. It ends
+   with the request, or after 15 seconds, so `serve`'s shutdown stays
+   bounded.
````

- [ ] **Step 2: Write the web README**

Create `src/web/README.md` (Prettier formats Markdown in `src/web` too, so
run `pnpm format` after writing it):

````markdown
# Vein web app

The staff and admin app: React and TypeScript on Next.js (App Router), built as a static export. It talks only to the Vein API on its own origin, under `/api/v1`; `vein-api` serves the build (see [`src/server/README.md`](../server/README.md)). No Node process runs in production. Standards: [`.claude/skills/typescript-standards/SKILL.md`](../../.claude/skills/typescript-standards/SKILL.md).

## Run it

Requires Node 22.13 or newer and pnpm 10 (`corepack enable` provides the version `package.json` names). Run every command from `src/web/`.

```sh
pnpm install
pnpm dev
```

`pnpm dev` runs `next dev` on port 3000. Open the app through `vein-api`, not port 3000, so the organisation, the session cookie and the API are on one origin as in production. In `src/server`, with an organisation created by `vein-api create-org`:

```sh
VEIN_WEB_DEV_URL=http://127.0.0.1:3000 go run ./cmd/vein-api
```

Then open `http://wattana.localhost:8080`. `vein-api` passes every path the API does not take to `next dev`, with the host unchanged, and a saved edit shows at once. In Safari, add the name to `/etc/hosts` first, as the server README says.

To serve the build, as in production:

```sh
pnpm build
cd ../server && VEIN_WEB_DIR=../web/out go run ./cmd/vein-api
```

## Check it

| Command             | Does                                                                                                                                                 |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pnpm test`         | Vitest with Testing Library, in jsdom                                                                                                                |
| `pnpm test:json`    | the same, also writing `test-results/vitest.json` for `.claude/scripts/ac_coverage.py --results`                                                     |
| `pnpm typecheck`    | `next typegen`, then `tsc --noEmit`, strict                                                                                                          |
| `pnpm lint`         | ESLint: typescript-eslint strict type-checked rules, react-hooks and Next's rules                                                                    |
| `pnpm format:check` | Prettier; `pnpm format` fixes                                                                                                                        |
| `pnpm gen:api`      | writes `src/api/schema.ts` from `../server/internal/httpapi/openapi.json`                                                                            |
| `pnpm check:api`    | fails if `src/api/schema.ts` is out of date with the contract                                                                                        |
| `pnpm build`        | `next build` writes the static export to `out/`, then `scripts/check-export.mjs` fails on any inline style, which the Content-Security-Policy blocks |

A test that proves an acceptance criterion names it in its `describe` or `it` title, such as `describe('AC-09 first sign-in with a one-time code', …)`.

## Layout

| Path             | Holds                                                                                                                                                        |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `app`            | The routes: one `page.tsx` per path, which only renders a screen; the root layout; the 404 page. Pages in `(member)` need a signed-in person with a password |
| `src/screens`    | One Client Component per screen, with its tests                                                                                                              |
| `src/components` | The providers, the frame, the session gate and shared pieces                                                                                                 |
| `src/api`        | The typed client (`client.ts`), its generated types (`schema.ts`), and the TanStack Query hooks (`queries.ts`)                                               |
| `src/i18n`       | i18next setup and the texts, `th.json` (default) and `en.json`                                                                                               |
| `src/test`       | Test setup, the `fetch` mock, the stand-in for `next/navigation`, and the render helper                                                                      |
| `scripts`        | `api-types.mjs`, which `gen:api` and `check:api` run; `check-export.mjs`, which `build` runs                                                                 |

Never add a `src/pages` folder: beside `app`, Next reads it as the Pages Router and `next build` fails.
````

- [ ] **Step 3: Run everything from a cold database**

Run from `src/server/`:

```bash
PGPASSWORD=vein psql -h 127.0.0.1 -p 55432 -U vein -d vein -q -c 'DROP DATABASE IF EXISTS vein_test WITH (FORCE)' -c "CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0"
gofmt -l . && go vet ./... && go test -race -count=1 ./...
```

Then from `src/web/`:

```bash
pnpm install --frozen-lockfile
pnpm format:check && pnpm typecheck && pnpm lint && pnpm check:api && pnpm test:json && pnpm build
```

Expected:
- `gofmt` and `go vet` print nothing.
- Every Go package reports `ok`: `cmd/vein-api`, `audit`, `auth`, `db`,
  `eligibility`, `httpapi`, `line`, `names`, `org`, `people`, `rbac`,
  `testdb` and `track`.
- Every pnpm command exits 0, `pnpm test:json` reports 23 tests passed, and
  `pnpm build` writes `out/`.
- System design's cold run of this tree, re-run on 2026-10-08 with Tasks 13
  and 14 as written: `gofmt` and `go vet` clean; 3688 Go tests and
  subtests passed with `-race`, none failed or skipped; after
  `pnpm install --frozen-lockfile` in a clean `src/web`, every pnpm command
  exited 0.

- [ ] **Step 4: Check AC coverage for the plan**

The plan's tickets must exist (the orchestrator writes them), and
VEIN-013's `plan:` field must name this plan, so that `--plan` selects it.
Run from the repository root:

```bash
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --run \
  --results src/web/test-results/vitest.json \
  --plan docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md --check
```

Expected:
- The table lists AC-06, AC-09, AC-50 and AC-58.
- AC-09 and AC-58 are `pass`: VEIN-026 finishes AC-09 and VEIN-023
  finishes AC-58.
- AC-06 and AC-50 are `partial`: every ticket that names them defers the
  rest to Plans 3 and 9.
- The last line is `Check: PASS`.

System design ran this check on 2026-10-08 against the real tickets
VEIN-013 to VEIN-027 and the cold run's results; it printed exactly that
(3711 tests read: the Go tests and the 23 Vitest tests).

Delivered (VEIN-027, 2026-10-08): the counts above predate the feedback
rounds of VEIN-022 to VEIN-026. The cold run passed 3803 Go tests and
subtests and 77 Vitest tests, and this check read 3880 tests and printed
AC-06 partial, AC-09 pass, AC-50 partial, AC-58 pass and `Check: PASS`.
VEIN-024 also removed the known limit of a transaction held while LINE
answers: the callback calls LINE after its claim commits (`call.after`).

- [ ] **Step 5: Commit**

```bash
git add src/server/README.md src/web/README.md
git commit -m "docs: run sign-in, the API rules, and the web app's README"
```

---

## Spec coverage

Tests named with each AC id are what `.claude/scripts/ac_coverage.py`
counts: the Go tests through `--run`, the Vitest tests through
`--results src/web/test-results/vitest.json`.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-06 Roles | The five built-in roles and the permission catalogue; custom roles from any set of catalogue permissions; a role assigned at a unit applies to its whole subtree; no escalation; always an Org Admin at the root; over the API, checked and audited (Tasks 8, 9, 11) | `TestAC06*`, `*/AC-06/*` | The admin screens for roles and assignments (Plan 3) |
| AC-09 First sign-in | Invites (`create-org`, `POST /people/{id}/invite`); sign-in with staff ID and one-time code; a password set straight after; the prompt to link LINE; linking only with explicit consent, recorded with its time (Tasks 5, 6, 9, 10, 12, 14) | `TestAC09*`, `*/AC-09/*`, Vitest `AC-09 first sign-in …`, and `TestAC09AnInvitedPersonSignsInToTheApp` end to end | None. Sending invites from the admin screens is AC-05's (Plan 3). The LINE Login client has not run against LINE itself; Plan 6's pilot links a real account. |
| AC-50 Audit log | The append-only log, enforced by privileges and a trigger, and its writer; events for bootstrapping an organisation, roles, assignments, invites and LINE links, each in the change's transaction (Tasks 7, 9, 11, 12) | `TestAC50*`, `*/AC-50/*` | Trade, override and roster events (Plans 4 and 8); the viewer, with Org Admins seeing all events and approvers their scope (Plan 9) |
| AC-58 Tenant isolation | The hardened guard and typed pool; the organisation from the host; one reviewed read across organisations; another organisation's data answers 404 over HTTP; every endpoint's access checked by the route table, on the server (Tasks 1, 4, 6, 8, 10, 11, 12) | `TestAC58*`, `*/AC-58/*` | None. Every later endpoint joins the route table, where `TestAC58EveryRouteChecksAccess` and `TestRoutesMatchTheContract` hold it. |

Groundwork, claimed by no Plan 2 ticket: Thai as the default language with
an English choice (AC-11, Plan 5), and screens that fit 360 px (AC-12,
Plan 5).

## Not in this plan

- **Plan 3:** the admin screens: people import with invites (AC-05), roles
  and assignments (AC-06), and settings with each organisation's LINE
  Official Account and LINE Login channel (AC-08), which replace
  `VEIN_LINE_CHANNEL_ID` and `VEIN_LINE_CHANNEL_SECRET`.
- **Plan 5:** Buddhist-era dates and the language choice as AC-11, the
  no-LINE banner and in-app delivery (AC-10), and Playwright.
- **Plan 6:** wildcard DNS and a wildcard certificate for the subdomains,
  HTTPS, perhaps the app's build embedded in the binary, and a real LINE
  link with the pilot's channel.
- **Plans 8–9:** the jobs table (A4), with its own reviewed `claim_jobs` or
  a per-organisation loop; the audit viewer (AC-50's read side); PDPA
  export and deletion, which anonymises a person's row (AC-61, A5).
- **Known limits, accepted for now:**
  - sign-in is limited per person (ten failures lock it for 15 minutes),
    not per address;
  - expired sessions and link requests are ignored, not deleted, until
    the jobs table can clear them.

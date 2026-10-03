---
id: VEIN-004
title: Add local PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-001]
status: done
---

# VEIN-004 — Add local PostgreSQL

## Goal

`compose.yaml` (PostgreSQL 17) and `dev/initdb/01-roles.sql` provide the superuser `vein`, the app role `vein_app` and the database `vein_test` on `localhost:55432`, with a documented setup that works without Docker.

## Acceptance criteria in scope

None — enabler for VEIN-005, VEIN-012.

## Design notes

Enabler for VEIN-005. No Go code. The verify step is a host `psql` query that works either way. The Docker path cannot be verified here (no daemon).

## Implementation

### Round 1

- **Commits:** `59b05a2` VEIN-004 chore(server): add local PostgreSQL with owner and app roles
- **Files:** `src/server/compose.yaml`, `src/server/dev/initdb/01-roles.sql`
- **Checks:** `docker compose config -q` exit 1 before the file, exit 0 after; Step 4 query on the shared server returns `vein vein_app vein vein_test`; on a fresh throwaway cluster (port 55433, password auth): query fails before setup, the plan's two without-Docker Step 3 commands succeed as written, query passes after, a second run of `01-roles.sql` fails with `role "vein_app" already exists` (expected); `go vet` and `go test -race ./...` exit 0
- **Plan deviations:** none. The plan's without-Docker commands are now verified on PostgreSQL 16.14; the plan's "unverified" note for them is out of date. The first command connects as `postgres` over TCP, which needs a password; on Debian/Ubuntu use `sudo -u postgres psql -p 55432 ...`, and on Homebrew the superuser is the login user.
- **Not done:** `docker compose up`, the health check and PostgreSQL 17 (no Docker daemon).

### Round 2

- **Commits:** `39e50c0` VEIN-004 fix: publish PostgreSQL on loopback only
- **Files:** `src/server/compose.yaml`
- **Checks:** `docker compose config` before the fix rendered the port without `host_ip` (the failing check); after, `host_ip: 127.0.0.1`, target 5432, published 55432; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0
- **Feedback addressed:** `"55432:5432"` → `"127.0.0.1:55432:5432"`, with a comment giving the reason. The plan's Task 4 compose block is updated to match.

## QA

### Round 1 — PASS

- **Commands:** `docker compose config -q` exit 0; on the shared server, role and owner queries: `vein_app` is not superuser and has no BYPASSRLS, CREATEROLE, CREATEDB or REPLICATION; `vein` owns both databases; `vein_app` logs in (`row_security=on`); a wrong password is refused. On a rebuilt throwaway cluster, the plan's without-Docker commands run as written, and a row-level-security probe shows `vein_app` sees 0, 2 and 1 rows for no org, org 1 and org 2, with five bypass attempts refused. `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0, 238 results, none skipped; coverage script exit 0.
- **Tests added:** none (no Go test helper for the database exists until VEIN-005).

| Goal behaviour | Evidence | Result |
|---|---|---|
| `vein` is superuser and owns the databases | catalog queries on 55432 and a rebuilt 55433 | pass |
| `vein_app` logs in, is not superuser, has no BYPASSRLS | catalog query and login | pass |
| Row-level security applies to `vein_app` and cannot be bypassed | probe table on 55433 | pass |
| Works without Docker | plan Step 3 on a clean server | pass |
| Compose file valid | `docker compose config -q` | pass |
| Works with Docker | no daemon | not run |

- **Coverage check:** PASS (enabler).

### Round 2 — PASS

- **Commands:** `git diff 59b05a2..39e50c0` shows only the port line and its comment under `src/`; `docker compose config -q` exit 0; rendered configs of rounds 1 and 2 differ only by `host_ip: 127.0.0.1`; `go vet ./...` exit 0; `go test -race -count=1 -json ./...` 238 passed, 0 failed, 0 skipped; coverage script exit 0; Step 4 query still returns `vein vein_app vein vein_test`
- **Coverage check:** PASS (enabler).
- **Note:** with IPv4 loopback only, `localhost:55432` still connects where `localhost` resolves to `::1` first, because libpq and pgx try every resolved address.

## Feedback

### Round 1 — 2026-10-03

- **Blocking:**
  1. `compose.yaml`: `"55432:5432"` publishes the superuser `vein` (password `vein`) on every host interface. Bind it to loopback: `"127.0.0.1:55432:5432"`. (security; QA raised the same point)
- **Non-blocking:**
  - The review asked whether `vein_app` gets table privileges; it does, through `0001_tenancy.sql`'s `GRANT USAGE ON SCHEMA` and `ALTER DEFAULT PRIVILEGES`, which `Migrate` applies in every database it migrates (VEIN-005). No change.

### Round 2 — 2026-10-03

- **Blocking:** none. Ticket done.
- **Non-blocking** (recorded for the story review):
  - Add a top-level `name: vein` to `compose.yaml` so the project, container and volume names cannot collide with another compose project in a directory called `server`. Anyone who already ran the Docker path would need one `docker compose down -v`.

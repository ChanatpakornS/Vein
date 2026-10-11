# Vein Milestone 1 — Technical Roadmap: Stack, Architecture and the Nine-Plan Delivery Sequence

## Overview

This roadmap turns the M1 story spec into working software. Vein is a Go
JSON API and a React app on Next.js, exported as static files that the Go
server serves on the API's origin, on PostgreSQL, with tenant isolation
enforced by the database itself. Delivery runs as nine sequential plans,
each ending in tested, working software: five reach the Stage 1 pilot, one
prepares hosting, and three deliver Stage 2 trading. Only Plan 1 is written
in full now. Each later plan is written when the previous one has landed, so
it builds on real code instead of guesses.

## What concept required for this feature

### Stacks (what tools will be used)

- **Go 1.25:** the API server, using standard-library `net/http` routing and
  `testing`.
- **PostgreSQL 17:** one database for all tenants, isolated by row-level
  security. Run locally with Docker Compose.
- **pgx v5:** driver and connection pool, with hand-written SQL and no ORM.
- **Embedded SQL migrations:** forward-only, applied by a small migrator in
  `internal/db`, so no migration tool is needed.
- **React + TypeScript on Next.js (App Router), as a static export:** the
  staff and admin app, from Plan 2, with TanStack Query, react-i18next,
  Tailwind CSS, Vitest and Testing Library, ESLint and Prettier, and
  openapi-typescript with openapi-fetch for the typed API client. The Go
  binary serves the export; no Node process runs in production (product
  owner's decision of 2026-10-08, replacing Vite and React Router;
  versions pinned in `src/web/package.json`).
- **Later plans:**
  - excelize for Excel import and export (Plans 3, 4 and 9);
  - LINE Messaging API and LINE Login (Plans 5 and 9; LIFF optional);
  - Playwright for end-to-end tests (Plan 5 onward);
  - a hosting region in Thailand, chosen in Plan 6 (AC-62).

### Knowledge

- **PostgreSQL row-level security for multi-tenancy:** policies, the
  application role, and composite foreign keys that keep rows inside one
  organisation.
- **Tree modelling:** units are stored as an adjacency list, and the whole
  tree (at most 200 units, AC-59) is loaded into memory for every check.
- **Time handling:**
  - instants are stored as `timestamptz`;
  - shift dates are local dates in the organisation's time zone (AC-57);
  - Buddhist-era dates (AC-11) are formatted only in the UI.
- **Concurrency:** row locks and conditional updates, so the first of two
  conflicting actions wins (AC-52).
- **Authentication:** server-side sessions, one-time codes, and argon2id
  password hashing (Plan 2).
- **RBAC scoped to subtrees,** with the conflict and escalation rules
  (AC-06, AC-33, AC-34).
- **LINE:** Messaging API quotas and pricing (risk 4), and LINE Login
  account linking with explicit consent (AC-09).
- **Excel:** parsing, validation and generation, with per-hospital column
  layouts (risk 3).
- **PDPA:** personal-data export, deletion and anonymisation (AC-61).
- **Testing:** table-driven tests at exact limits (AC-46), and acceptance
  scenarios as fixed tests (AC-24).

## What is the impact of this feature

- **Tenant tables:** every tenant table needs:
  - `org_id DEFAULT current_org_id()`;
  - composite foreign keys that point only within the same organisation;
  - a `tenant_isolation` policy.

  Code queries tenant data only inside `db.InOrg`. A table without a policy
  leaks data across tenants, so every plan's review checks this.
- **Database roles:** the server connects as `vein_app` and never as the
  schema owner. `vein-api migrate` runs migrations as the owner.
- **Migrations:** forward-only. A fix is always a new migration file.
- **IDs:** UUIDs, held as strings in Go.
- **Eligibility:** one pure function used by listing views, requests, picks
  and approvals. The rule engine (Plan 7) adds its results to the same
  result shape.
- **Not found:** `db.ErrNotFound` covers both missing rows and other
  tenants' rows. The HTTP layer (Plan 2) maps it to 404, which satisfies
  AC-58.
- **Frontend:** lives in `src/web`. In production the Go binary serves it,
  so it runs on the same origin as the JSON API under `/api/v1`, with no
  CORS.
- **Standards:** `AGENTS.md` maps `.go`, `.sql`, `.ts` and `.tsx` files to
  their standards in `.claude/skills/` (Plan 2). The SQL standards point at
  the tenancy rules in `src/server/README.md`, which stay canonical.

## Plan sequence

| # | Plan | Covers | Ends with | Status |
|---|---|---|---|---|
| 1 | Foundation | AC-01–03 (data), AC-05 (people data), AC-22–24, AC-58 (database) | `go test ./...` passes: unit tree, eligibility, tenant isolation, AC-24 on PostgreSQL | [Done](2026-10-03-vein-m1-plan-1-foundation.md) (VEIN-001–VEIN-012) |
| 2 | Sign-in, RBAC, audit writer | AC-06, AC-09, AC-58 (server permissions), AC-50 (write side) | An invited person signs in to the web app; every endpoint checks roles | [Done](2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md) (VEIN-013–VEIN-027) |
| 3 | Admin setup | AC-01–08 | An Org Admin completes the setup checklist in the browser, including people import | [Done](2026-10-08-vein-m1-plan-3-admin-setup.md) (VEIN-028–VEIN-041) |
| 4 | Roster | AC-13–17, AC-57 | A Roster Manager imports, edits and publishes a month; members get an in-app notice | [Done](2026-10-09-vein-m1-plan-4-roster.md) (VEIN-042–VEIN-052) |
| 5 | Listing views and LINE link | AC-10–12, AC-18–21 (Stage 1 parts) | Staff browse dashboard → calendar → list → detail in Thai with พ.ศ. dates, with LINE linked | [Done](2026-10-09-vein-m1-plan-5-listing-line.md) (VEIN-053–VEIN-063) |
| 6 | Pilot hosting | AC-60, AC-62 | Stage 1 runs for a pilot ward, with CI, backups, monitoring and Thai-region hosting | [In progress](2026-10-10-vein-m1-plan-6-pilot-hosting.md) (VEIN-064–VEIN-072; all done but VEIN-069, which waits on the user's CI approval) |
| 7 | Rule engine | AC-41–46 | Rule settings with inheritance, locks and the stricter-value rule; every M1 rule tested at its limits | [Done](2026-10-10-vein-m1-plan-7-rule-engine.md) (VEIN-073–VEIN-081) |
| 8 | Trading | AC-25–40, AC-52–56, AC-59, Stage 2 parts of AC-18–20 | Release → request → pick → approve works end to end, plus vacancies, override, expiry and emergency reassignment | [Done](2026-10-10-vein-m1-plan-8-trading.md) (VEIN-082–VEIN-097) |
| 9 | Notifications, audit, export, PDPA | AC-47–51, AC-61 | LINE and in-app notifications, the daily digest, audit viewer, Excel export, and PDPA export and deletion; Stage 2 pilot | [Written](2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md) (VEIN-098–VEIN-112) |

**Rules for every plan:**
- Deliver it through the delivery workflow (`AGENTS.md`, `implement` skill):
  system design, the human design gate, then one `VEIN-NNN` ticket per task.
- Write it only after every ticket of the previous plan is done.
- Start by re-reading its acceptance criteria in the story and the current
  code.
- Verify its code before writing it into the plan.
- Use test-driven steps that each end in a commit.
- Name every test that proves an AC with the AC id, so
  `.claude/scripts/ac_coverage.py` counts it.

**Gate waiver (2026-10-04):** for the rest of the M1 story the product
owner waived the human gates: each remaining plan's design gate and the
escalation after three feedback rounds. The orchestrator proceeds on the
designer's recommended answers and records each decision. Plan 2 starts
with VEIN-013 (tenant guard hardening carried over from VEIN-005). Source:
[2026-10-04-m1-gate-waiver.md](../raw/2026-10-04-m1-gate-waiver.md).

The human story gate comes once, after Plan 9, when the business analyst's
review of the whole M1 story is ready.

## Sources

- [Vein M1 story](../stories/2026-10-03-vein-m1-design.md)
- [Requirements session](../raw/2026-10-03-vein-m1-requirements-session.md)

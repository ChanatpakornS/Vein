# Vein Improvements After M1 — Roadmap for Six Stories: Data Safety, Security, Scale, Tests, Slim Refactor and a Small-Change Lane

## Overview

M1 is accepted (2026-10-12) and every one of its 62 ACs passes. This
roadmap delivers six follow-up stories, one plan each, in the order below:
the fixes first, so they reach the pilot sooner and are designed against
today's code, then the slimmed structure refactor, which moves the finished
code once, then a lighter delivery lane for small fixes. The product
owner's request and the defaults chosen for it are in
[`docs/raw/2026-10-18-improvement-stories-request.md`](../raw/2026-10-18-improvement-stories-request.md).

## What concept required for this feature

### Stacks (what tools will be used)

- The M1 stack, unchanged: Go 1.25 with pgx v5 on PostgreSQL 16 or newer;
  Next.js 16 static export with React 19, TanStack Query and
  react-i18next; Vitest and Playwright; GitHub Actions CI.
- The server configuration from PR #10 (`config.yaml` plus an env file) for
  any new limit, and the `logging` package from PR #11 for any new log line.
- No new dependency unless a plan names it and the design gate approves it.

### Knowledge

- PostgreSQL row-level security and the tenancy rules in
  `src/server/README.md`, which every SQL change keeps.
- PDPA erasure and the audit-log exception in M1's AC-61.
- Rate limiting by client address behind a proxy (`X-Forwarded-For` only
  from a trusted proxy).
- OpenID Connect ID-token checks (nonce, `iss`, `aud`, `exp`) as LINE Login
  documents them.
- Cookie prefixes (`__Host-`) and their browser rules.
- Keyset (cursor) paging and query-count testing.
- Template databases for fast, isolated PostgreSQL tests.
- Ports and adapters as recorded in
  [`docs/raw/2026-10-15-structure-refactor-decisions.md`](../raw/2026-10-15-structure-refactor-decisions.md).

## What is the impact of this feature

- **API:** paged list endpoints change their response shape (AC-72, AC-73);
  `openapi.json` and the generated web client change with them.
- **Sign-in:** every person signs in once after the cookie rename (AC-70).
- **Schema:** new forward-only migrations for the time-zone check (AC-66)
  and any guard or index a plan needs.
- **CI:** gains the load test (AC-75) and the clean-database set-up
  (AC-76), and each story's AC coverage check.
- **Structure:** the refactor's dropped tickets stay `dropped`; the layout
  the README describes is the one that exists (AC-83).

## Plans

| # | Plan | Story | Covers | Status |
|---|---|---|---|---|
| 1 | Data safety | [data safety](../stories/2026-10-18-data-safety.md) | AC-63–AC-67 | Done ([plan](2026-10-18-improvements-plan-1-data-safety.md), VEIN-132–VEIN-139) |
| 2 | Security hardening | [security hardening](../stories/2026-10-18-security-hardening.md) | AC-68–AC-71 | Done ([plan](2026-10-18-improvements-plan-2-security-hardening.md), VEIN-140–VEIN-144) |
| 3 | Hospital scale | [hospital scale](../stories/2026-10-18-hospital-scale.md) | AC-72–AC-75 | Done ([plan](2026-10-18-improvements-plan-3-hospital-scale.md), VEIN-145–VEIN-151) |
| 4 | Test suite upkeep | [test suite upkeep](../stories/2026-10-18-test-suite-upkeep.md) | AC-76–AC-78 | In progress ([plan](2026-10-18-improvements-plan-4-test-suite-upkeep.md), VEIN-152–VEIN-158) |
| 5 | Slim refactor | [slim refactor](../stories/2026-10-18-slim-refactor.md) | AC-79–AC-83 | Approved |
| 6 | Small-change lane | [small-change lane](../stories/2026-10-18-small-change-lane.md) | AC-84–AC-86 | Approved |

Plan files are `docs/plans/2026-10-18-improvements-plan-<N>-<topic>.md`.

**Rules for every plan:**
- Deliver it through the delivery workflow (`AGENTS.md`, `implement`
  skill), with every human gate: the design gate per plan and the story
  gate per story.
- AC ids are unique across the repository: M1 owns AC-01 to AC-62; these
  stories own AC-63 to AC-86. Test names carry these ids as M1's do.
- Each plan's last ticket adds its story to CI's AC coverage step, so a
  regression in any story fails CI.
- Plans 1 to 4 are designed against `main` at `bd1329d`. Plans 5 and 6 are re-checked
  against the code when the plans before them are done, before their first ticket.
- One branch carries every plan of this roadmap; tickets never run in
  parallel.

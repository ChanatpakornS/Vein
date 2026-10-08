---
id: VEIN-016
title: Address organisations by subdomain
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 4)
acs: [AC-58]
deferred: [AC-58]
depends_on: [VEIN-013, VEIN-014]
status: todo
---

# VEIN-016 — Address organisations by subdomain

## Goal

Every organisation has a slug, its subdomain, and `org.IDBySlug` finds an organisation before sign-in through the one reviewed `SECURITY DEFINER` function, `org_by_slug`; `org.Create` maps every refusal.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | Before sign-in only an organisation's ID is reachable by slug, through `org_by_slug`, which the guard pins exactly (body, result, `sql`, `STABLE`, `search_path`, owner, grants); any other definer function still fails the guard; an unknown slug reads as missing | VEIN-023 (server permissions on every endpoint) |

## Design notes

- `0006_org_slugs.sql`: `orgs.slug` (a DNS label, unique, in `reviewedKeys`) and `org_by_slug(text) → uuid`; decisions A1 and A2.
- The guard gains `reviewedDefiners`; README rules 1, 2, 6, 7 and 10 change to match.
- `org.Create` and `org.Insert` map every refusal (VEIN-012 carry-over: `CreateOrg` passed PostgreSQL errors on).
- Full steps and verified code: the plan, Task 4.

## Carried in from VEIN-013 (pool hardening)

Non-blocking items from VEIN-013's final review (see that ticket's Feedback, Round 4):
- Refuse `ShouldPing` in `db.OpenAppConfig` (pgxpool hands it the lent connection after the release check), and refuse or document a `ConnConfig.Tracer` implementing `pgxpool.AcquireTracer`; correct the `AppPool` comment and the README.
- The connect-deadline test must assert `0 < left <= ConnectCheckTimeout`; the non-positive-timeout test must assert the refusal's text.
- Delete the organisation rows `internal/db/inorg_cursor_test.go` commits (QA cleans its own round 2–3 tests in the QA step).
- Docs: ordinary session settings (`search_path`, `application_name`, `statement_timeout`) are unchecked too; a timed-out connect check fails with `context.DeadlineExceeded`.
- Name the login role in the refusal's text when it is the role refused; sort statement names with `COLLATE "C"` in `release_test.go`.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

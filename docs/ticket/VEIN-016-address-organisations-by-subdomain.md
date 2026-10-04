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

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

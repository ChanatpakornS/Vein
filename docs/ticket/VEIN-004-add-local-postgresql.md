---
id: VEIN-004
title: Add local PostgreSQL
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-001]
status: todo
---

# VEIN-004 — Add local PostgreSQL

## Goal

`compose.yaml` (PostgreSQL 17) and `dev/initdb/01-roles.sql` provide the superuser `vein`, the app role `vein_app` and the database `vein_test` on `localhost:55432`, with a documented setup that works without Docker.

## Acceptance criteria in scope

None — enabler for VEIN-005, VEIN-012.

## Design notes

Enabler for VEIN-005. No Go code. The verify step is a host `psql` query that works either way. The Docker path cannot be verified here (no daemon).

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

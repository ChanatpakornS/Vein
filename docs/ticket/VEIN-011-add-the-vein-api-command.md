---
id: VEIN-011
title: Add the vein-api command
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 11)
acs: []
deferred: []
depends_on: [VEIN-001, VEIN-005]
status: todo
---

# VEIN-011 — Add the vein-api command

## Goal

`vein-api` serves as `vein_app` from `VEIN_DATABASE_URL` on `VEIN_ADDR` and shuts down cleanly on SIGTERM; `vein-api migrate` applies migrations as the owner from `VEIN_MIGRATE_URL`.

## Acceptance criteria in scope

None — enabler for VEIN-012.

## Design notes

`cmd/vein-api/main.go`, wiring only, no test files; the smoke test proves it. Enabler for VEIN-012 and Plan 2's endpoints.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

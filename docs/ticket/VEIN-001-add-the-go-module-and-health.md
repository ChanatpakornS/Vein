---
id: VEIN-001
title: Add the Go module and health endpoint
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 1)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-001 — Add the Go module and health endpoint

## Goal

A Go 1.25 module in `src/server` whose handler answers `GET /healthz` with 200 `{"status":"ok"}` when the database pings, and 503 `{"status":"unavailable"}` when it does not.

## Acceptance criteria in scope

None — enabler for VEIN-002, VEIN-004, VEIN-005, VEIN-011, VEIN-012.

## Design notes

Enabler for VEIN-011 and the module every later ticket builds on. `go mod init`, then `go mod edit -go=1.25.0` because pgx v5.11 needs it. Tests use a fake pinger and no database. Risk: `GOTOOLCHAIN=local` with a Go older than 1.25 fails.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

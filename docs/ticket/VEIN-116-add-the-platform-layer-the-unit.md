---
id: VEIN-116
title: Add the platform layer, the unit of work and the architecture test
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 3)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-116 — Add the platform layer, the unit of work and the architecture test

## Goal

`platform/db`, `platform/testdb`, `core/tenant`, `adapter/postgres`, `core/app`, `internal/wiring` and the architecture test exist, with old code touched only in its import paths.

## Acceptance criteria in scope

None — enabler for VEIN-117 to VEIN-130. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- `git mv` keeps migration names and bytes (hash-checked), so no SHA-256 pin changes; `db.InOrg` passes a `*db.Tx`, both a `pgx.Tx` and a `tenant.Tx` (plan A1, D6).
- `db.ErrNotFound` aliases `tenant.ErrNotFound`, `db.CheckID` calls `tenant.CheckID`.
- The architecture test (`go list -e -json` and `go/parser`) refuses pgx, `net/http`, excelize, adapters and platform in core, and a service that opens a unit of work inside one; its `legacy` list names the packages not yet moved.
- Adds the plan's `gocmp.py` and `go-reroute.py` tools. About 20 new tests, none with an AC id.
- Full steps and verified code: the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

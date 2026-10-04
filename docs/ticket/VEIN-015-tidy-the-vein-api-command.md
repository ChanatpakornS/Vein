---
id: VEIN-015
title: Tidy the vein-api command
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 3)
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-015 — Tidy the vein-api command

## Goal

`serve` takes its listen function, the SIGINT tests skip when SIGINT was ignored at start, argument errors never echo URLs, and the migrate tests stop racing other packages.

## Acceptance criteria in scope

None — enabler for VEIN-021, VEIN-022 and VEIN-025.

## Design notes

- VEIN-011 carry-overs: the default-address test records the listen call instead of lowering the open-file limit; `shown()` quotes only plain arguments; `notifyContext`'s doc is qualified for an ignored SIGINT.
- The two migrate tests compare with a new `db.Versions()` (the embedded migrations) instead of the shared test database's `schema_migrations`, where a `db` test briefly records a scratch version (failed 1 of 8 full runs in system design).
- QA makes the one-line change to its own migrate-process test in this ticket's QA step; no assertion is weakened.
- Full steps and verified code: the plan, Task 3.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

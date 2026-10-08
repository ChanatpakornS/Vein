---
id: VEIN-021
title: Bootstrap an organisation from the command line
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 9)
acs: [AC-06, AC-09, AC-50]
deferred: [AC-06, AC-09, AC-50]
depends_on: [VEIN-015, VEIN-020]
status: todo
---

# VEIN-021 — Bootstrap an organisation from the command line

## Goal

`vein-api create-org` creates an organisation, its root unit, one track, its first Org Admin and their one-time code.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | The first Org Admin is assigned at the root | Plan 3 |
| AC-09 | The first person is invited with a one-time code printed only to the terminal | VEIN-026 |
| AC-50 | The five bootstrap events are recorded with the operator as actor | Plan 9 |

## Design notes

- From VEIN-019: `audit.Event` values are flat `map[string]string`; `track.created` joins its rank names into one field instead of the plan's `map[string]any`.
- `cmd/vein-api/createorg.go`: one app-role transaction creates the org, a track, the person and the Org Admin assignment, then invites.
- Flag errors never echo what was typed.
- Full steps and verified code: the plan, Task 9.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

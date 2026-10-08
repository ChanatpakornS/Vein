---
id: VEIN-034
title: Store the settings and the LINE channel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 7)
acs: [AC-08]
deferred: [AC-08]
depends_on: [VEIN-033]
status: todo
---

# VEIN-034 — Store the settings and the LINE channel

## Goal

An Org Admin sets the trade cutoff and default language and connects the organisation's LINE channel; LINE linking then uses that channel.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-08 | Settings and the organisation's LINE channel are stored; the secret and token are never answered | VEIN-036, VEIN-040 (screens) |

## Design notes

- Migration 0013 adds orgs columns (24 h, `th`) and `line_channels`; `GET /org` returns `defaultLanguage`; `Deps.NewLINE` builds LINE Login from the organisation's channel, falling back to `VEIN_LINE_CHANNEL_*` (plan D5).
- Secrets stored in plaintext, never returned or audited; encryption at rest is a Plan 6 hosting question.
- Full steps and verified code: the plan, Task 7.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

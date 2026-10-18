---
id: VEIN-133
title: Refuse removing a shift that changed hands
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 2)
acs: [AC-63]
deferred: []
depends_on: [VEIN-132]
status: todo
---

# VEIN-133 — Refuse removing a shift that changed hands

## Goal

Removing a shift that changed hands through an approved trade or a reassignment answers 409 `shift_traded` and changes nothing; any other shift is removed as today.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-63 | Refusal with `shift_traded`; shift, decisions, trade-quota count and audit unchanged; untraded shifts removed as today | — |

## Design notes

- Migration 0023: BEFORE DELETE trigger `shifts_keep_trades` (constraint name `shifts_traded`), covering manual removal, import apply and the schema owner.
- `roster.ErrTraded` → 409 `shift_traded`, with the OpenAPI 409, `schema.ts` and Thai/English words.
- Two M1 migration cases (0015 #30, 0019 F1) adjusted. An import that would delete a traded shift is refused whole (accepted at the gate).
- Full steps and verified code: the plan, Task 2.

## Implementation

## QA

## Feedback

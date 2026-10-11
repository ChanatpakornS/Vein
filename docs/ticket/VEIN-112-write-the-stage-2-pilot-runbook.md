---
id: VEIN-112
title: Write the Stage 2 pilot runbook
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 14)
acs: [AC-47, AC-49, AC-61]
deferred: []
depends_on: [VEIN-111]
status: todo
---

# VEIN-112 — Write the Stage 2 pilot runbook

## Goal

The Stage 2 pilot's **(human)** steps, after go-live's step 10, in `src/deploy/README.md`: the hospital's Messaging API channel and its plan (open question 2), connecting it in Settings, one test push before `VEIN_LINE_PUSH=on`, telling the ward, how PDPA requests are taken and recorded, and erasure against backups (open question 5 of Plan 6). `vein.env.example` lists the three new settings, commented out. No agent runs any step: each touches LINE, a secret, the server or a person's data.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 14 of plan 9 | — |
| AC-49 | Task 14 of plan 9 | — |
| AC-61 | Task 14 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 14.



## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

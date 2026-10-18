---
id: VEIN-139
title: Clear expired sign-ins every hour and check the story in CI
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 8)
acs: [AC-67]
deferred: []
depends_on: [VEIN-132, VEIN-133, VEIN-134, VEIN-135, VEIN-136, VEIN-137, VEIN-138]
status: todo
---

# VEIN-139 — Clear expired sign-ins every hour and check the story in CI

## Goal

The anonymiser's hourly round deletes sessions and LINE link requests that expired more than a day ago, and CI checks this story whole.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-67 | Expired sessions and link requests deleted after a day; live ones untouched | — |

## Design notes

- Migration 0028: `expires_at` indexes and the reviewed definer `orgs_with_expired_sign_ins`.
- New `pdpa.ClearExpiredSignIns`, `SignInOrgs`, `DueOrgs`; the round clears after it anonymises and logs `pdpa: cleared expired sign-ins`; `VEIN_ANONYMISE_INTERVAL=0` turns clearing off too.
- `ci.yml`: `coverage all docs/stories/2026-10-18-data-safety.md || status=1`; both READMEs and `vein.env.example` updated.
- Full steps and verified code: the plan, Task 8.

## Implementation

## QA

## Feedback

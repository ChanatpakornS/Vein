---
id: VEIN-024
title: Link LINE with explicit consent
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 12)
acs: [AC-09, AC-50]
deferred: [AC-09, AC-50]
depends_on: [VEIN-023]
status: todo
---

# VEIN-024 — Link LINE with explicit consent

## Goal

After setting a password, a person can link LINE only by consenting; the link and the consent time are stored and audited.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | LINE linking needs explicit consent, is bound to the session, single use and short-lived, and is skippable; tested against a fake provider and a recorded LINE server | VEIN-026 |
| AC-50 | The link and its consent time are audited | Plan 9 |

## Design notes

- `0010_line.sql` (`line_link_requests`, `line_links`), `internal/line` (`Provider`, LINE Login v2.1 client), `internal/httpapi/line.go`.
- Channel from `VEIN_LINE_CHANNEL_ID`/`VEIN_LINE_CHANNEL_SECRET`; without them linking answers 503 `line_unavailable`. A live LINE check is a Plan 6 pilot task.
- Full steps and verified code: the plan, Task 12.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-050
title: Import a roster and download its template in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 9)
acs: [AC-13, AC-16]
deferred: []
depends_on: [VEIN-049]
status: todo
---

# VEIN-050 — Import a roster and download its template in the browser

## Goal

A Roster Manager downloads the template, uploads a filled workbook, reviews the preview (problems by line and column, protected shifts as conflicts) and applies it.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Finished: import validation in the browser | — |
| AC-16 | Finished: re-import after publish in the browser | — |

## Design notes

- `RosterImport` and `browser.save`, with `browser.test.ts`.
- Applying sends the previewed revision, so a stale preview is refused.
- Full steps and verified code: the plan, Task 9.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.

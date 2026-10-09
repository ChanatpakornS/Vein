---
id: VEIN-038
title: Import and manage people in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 11)
acs: [AC-05]
deferred: []
depends_on: [VEIN-037]
status: qa
---

# VEIN-038 — Import and manage people in the browser

## Goal

`/admin/people` imports an `.xlsx` file, shows counts or every problem, lists people, switches them off and on, manages secondary units and shows a one-time code once.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | Finished: import, list and manage people in the browser | — |

## Design notes

- `base64Of` encodes the file in chunks; the file input is not `required` (jsdom), the button stays disabled until a file is chosen.
- Full steps and verified code: the plan, Task 11.

## Implementation

### Round 1

- **Commits:** `1fc246f` VEIN-038 feat: import and manage people in the browser
- **Files (src/web):** `src/screens/PeopleScreen.tsx`, `PeopleScreen.test.tsx`, `app/(member)/admin/people/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (169), `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-038 --check` PASS (AC-05).
- **Plan deviations:** problems read through a type guard, with "…and N more" past the first 200; a file over 3,145,719 bytes (its base64 fits the 4 MiB request) is refused before sending; notes instead of the import form with no tracks and instead of the invite for a switched-off person; empty states; the person panel takes focus and forgets its code when closed; texts for every import and people error code in both languages.
- **Not done:** "Add a unit" hides only the home unit, not units the person is already in (a repeat answers `already_member`); focus does not return to the manage button when the panel closes.

## QA

Pending.

## Feedback

None yet.

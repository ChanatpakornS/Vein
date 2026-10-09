---
id: VEIN-040
title: Show the rules and edit settings in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 13)
acs: [AC-07, AC-08]
deferred: [AC-07]
depends_on: [VEIN-039]
status: qa
---

# VEIN-040 — Show the rules and edit settings in the browser

## Goal

`/admin/rules` shows AC-44's defaults read-only, and `/admin/settings` sets the cutoff and language and connects or disconnects LINE.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | The rules step shows the defaults read-only | VEIN-041; rule editing Plan 7 |
| AC-08 | Finished: settings and LINE channel edited in the browser; secrets never shown back | — |

## Design notes

- Saving settings reloads the org query so the starting language follows; rules values are static text, the cutoff comes from settings.
- Full steps and verified code: the plan, Task 13.

## Implementation

### Round 1

- **Commits:** `67ed000` VEIN-040 feat(web): the rules step and the settings screen
- **Files (src/web):** `src/screens/RulesScreen.tsx`, `SettingsScreen.tsx`, `SettingsScreen.test.tsx`, `app/(member)/admin/rules/page.tsx`, `settings/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (262), `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-040 --check` PASS (AC-07, AC-08).
- **Plan deviations:** a connected channel can be changed in place (a new secret or token keeps links); the form warns that another channel clears staff LINE links, and disconnect asks first; the connect mutation has `gcTime: 0`, reloads the session, and the secret and token fields empty after a connect; one status line; a note instead of the form without `org.manage` at the root, and "Set in Settings" on the rules page instead of a silent 24.
- **Not done:** no test proves the session refetch after connect or disconnect (the screens render without SessionGate); editing rules is Plan 7.

## QA

Pending.

## Feedback

None yet.

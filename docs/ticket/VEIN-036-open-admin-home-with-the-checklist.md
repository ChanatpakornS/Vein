---
id: VEIN-036
title: Open admin home with the checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 9)
acs: [AC-07, AC-08]
deferred: [AC-07, AC-08]
depends_on: [VEIN-035]
status: qa
---

# VEIN-036 — Open admin home with the checklist

## Goal

`/admin` shows the checklist in order with mark and reopen buttons; the app starts in the organisation's default language; the three Plan 2 leftovers are closed.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Admin home shows the checklist and marks or reopens steps | VEIN-040, VEIN-041 |
| AC-08 | The app starts in the organisation's default language | VEIN-040 |

## Design notes

- Adds `src/api/admin.ts`, `AdminPage`, `AdminHomeScreen`, a wider frame under `/admin`.
- Plan 2 leftovers: gate and sign-in keep `?next=` (checked by `safeNext`), sign-in as another person clears queries, an unknown address shows only the not-found notice. Two existing tests change expected values.
- Full steps and verified code: the plan, Task 9.

## Implementation

### Round 1

- **Commits:** `435c5bf` VEIN-036 feat: admin home with the setup checklist; keep the page through sign-in
- **Files (src/web):** `src/api/admin.ts`, `src/components/AdminPage.tsx`, `src/screens/AdminHomeScreen.tsx`, `AdminHomeScreen.test.tsx`, `app/(member)/admin/page.tsx` (new); `src/i18n/index.ts`, `en.json`, `th.json`, `src/api/queries.ts`, `src/components/Frame.tsx`, `SessionGate.tsx`, `app/(member)/layout.tsx`, `src/screens/SignInScreen.tsx`, `app/sign-in/page.tsx`, `src/screens/HomeScreen.tsx` and their tests
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (86), `build` pass; `gofmt`, `go vet`, `go test -race -count=1 ./...` pass; coverage with Vitest results `--ticket VEIN-036 --check` PASS (AC-07, AC-08).
- **Plan deviations:** none; `LinkLineScreen` and `HomeScreen` test expectations changed as the plan says (`?next=`, `defaultLanguage`).
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

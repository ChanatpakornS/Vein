---
id: VEIN-036
title: Open admin home with the checklist
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 9)
acs: [AC-07, AC-08]
deferred: [AC-07, AC-08]
depends_on: [VEIN-035]
status: done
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

### Round 2

- **Commits:** `a254f82` VEIN-036 fix: follow only a same-origin next after sign-in; refusal-only admin home on 403
- **Files (src/web):** `src/screens/SignInScreen.tsx`, `SignInScreen.test.tsx`, `AdminHomeScreen.tsx`, `AdminHomeScreen.test.tsx`, `src/api/admin.ts`
- **Fixes:** `safeNext` parses `next` against the page's origin and follows only a same-origin path, query and hash; it runs in the sign-in success handler, not during render. Ride-alongs: a 403 shows only the refusal on admin home; a mark cancels in-flight `/setup` reads before writing its answer.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (110), `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-036 --check` PASS. QA's tests unchanged; its failing test now passes.

## QA

### Round 1 — FAIL

- **Commands:** `pnpm typecheck` exit 0; `pnpm test:json` exit 1 (107 tests, 1 fails, 0 skipped); `pnpm build` exit 0; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; coverage with Vitest results `--ticket VEIN-036 --check` FAIL (AC-07); a Chromium run against the built app.
- **Tests added:** commit `6bc73e6`, `src/web/src/screens/AdminHome.qa.test.tsx` (21 tests).

| AC | Tests | Result |
|---|---|---|
| AC-07 | admin home behind sign-in and back; refusal without `org.manage`; home's admin link; seven steps in order, mark and reopen; pending and refused marks; loading; Thai by default; `next` kept; another person's sign-in clears queries | pass |
| AC-07 | `AC-07/no next can leave this origin, however it is spelled` (`/\t/evil.example` and the `\n`, `\r` forms reach another site; in Chromium a sign-in at `?next=%2F%09%2Fevil.example%2F` ends at `http://evil.example/`) | **fail** |
| AC-08 | the default language for a browser with no choice; a later default change; the browser's own choice wins | pass |

- **Notes:** admin home relies on the API's 403 for refusal; a 5xx load is not tested (it retries).

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `SignInScreen.tsx:90`: `safeNext` passes a tab, newline or carriage return after the first `/`, which browsers strip, so `?next=%2F%09%2Fevil.example` sends a person to another site right after they sign in. Validate by parsing: `new URL(next, window.location.origin)`, follow only a same-origin result (its path, query and hash), otherwise go home. (QA FAIL; review)
- **Non-blocking** (ride along): on a 403 admin home shows only the refusal, not the heading (`AdminHomeScreen.tsx:22`); cancel in-flight `/setup` queries before writing a mark's answer to the cache (`admin.ts:39`). Left: home shows the admin link for `org.manage` at any unit while the checklist needs it at the root (needs the root unit in the session; QA's test asserts the current link rule).

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (QA's tests unchanged): `pnpm typecheck` and `pnpm test:json` pass, including `AC-07/no next can leave this origin, however it is spelled`; coverage with Vitest results `--ticket VEIN-036 --check` PASS (AC-07, AC-08 pass).
- **Blocking:** none.
- **Non-blocking** (left): home's admin link for `org.manage` at any unit while the checklist needs it at the root.


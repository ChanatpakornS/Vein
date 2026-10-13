---
id: VEIN-039
title: Assign roles in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 12)
acs: [AC-06]
deferred: []
depends_on: [VEIN-038]
status: done
---

# VEIN-039 — Assign roles in the browser

## Goal

`/admin/roles` lists, gives and removes role assignments at units, and creates custom roles from catalogue permissions.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | Finished: roles assigned and custom roles created in the browser; the API decides escalation | — |

## Design notes

- `roleKey`/`roleOf` encode a RoleRef for a `<select>`; the person picker uses `GET /people`; the screen only shows the API's refusal.
- Full steps and verified code: the plan, Task 12.

## Implementation

### Round 1

- **Commits:** `321107b` VEIN-039 feat(web): assign roles and create custom roles
- **Files (src/web):** `src/screens/RolesScreen.tsx`, `RolesScreen.test.tsx`, `app/(member)/admin/roles/page.tsx` (new); `src/api/admin.ts`, `src/i18n/en.json`, `th.json`
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json`, `build` pass; `go test` on `cmd/vein-api` pass; coverage `--ticket VEIN-039 --check` PASS (AC-06).
- **Plan deviations:** built-in role codes narrowed without a cast; one refusal at a time, cleared when the input changes; notes instead of forms (no assignments, no permission to list people, no active person); active people only in the picker; `person_inactive` shown as `assignee_inactive` in the assign form; a test checks every code these endpoints return has text in both languages.
- **Not done:** none.

### Round 2

- **Commits:** `0b7779f` VEIN-039 fix: session reload, self-removal confirm, unknown role, strict roleOf, expiry test timers
- **Files (src/web):** `src/api/admin.ts`, `queries.ts` (`useLoadedSession`), `src/screens/RolesScreen.tsx`, `RolesScreen.test.tsx`, `PeopleScreen.test.tsx`, `src/i18n/en.json`, `th.json`
- **Fixes:** giving or removing a role reloads the session (and giving reloads people); removing one's own role asks first, inline, in both languages; an unknown role reads "unknown role", and creating a role reloads assignments; `roleOf` throws on a key naming no role, and the built-in list fails typecheck when the schema changes; the expiry test uses fake timers (5 of 5 passes under load). Ride-alongs: a chosen person who left the list counts as no choice; one status line says what the last action did.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (250), `build` pass; coverage `--ticket VEIN-039 --check` PASS. QA's tests unchanged.
- **Not done:** the create button stays enabled with no permission ticked, because QA's test expects the API's `no_permissions` refusal; focus does not return to Remove after "No".

## QA

### Round 1 — FAIL

- **Commands:** `pnpm typecheck`, `build` exit 0; `pnpm test:json` exit 0 (244 tests, 0 skipped) without load, exit 1 under load (one VEIN-038 test); `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; coverage with Vitest results `--ticket VEIN-039 --check` PASS (AC-06 455 tests); a Chromium run with two admins of different scope against the real API, 40 of 40 checks.
- **Tests added:** commit `451bea5`, `src/web/src/screens/Roles.qa.test.tsx` (22 tests against a fake API applying the grant and cover rules).

| AC | Tests | Result |
|---|---|---|
| AC-06 | list; give built-in and custom roles at a unit; remove; custom roles from permissions; cannot grant beyond cover (unit above, sibling, a permission not held, custom role needs the root); last Org Admin; switched-off person; duplicate; pending states; browser run as an Org Admin and as a unit manager, including direct API escalation refused | pass |
| — | `PeopleScreen.test.tsx > hides a code once it expires, and never shows one already expired` (VEIN-038) fails under CPU load: the code expires 150 ms after it is made | **fail (flaky)** |

- **Notes:** `AC09Journey.qa.test.tsx` hit the 5 s timeout once under load; the unit picker starts at the root even for a unit manager; in Thai "บุคลากร" names both the Person field and the Staff role; `/favicon.ico` answers 404.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `admin.ts:279-292`: assigning or removing roles does not refresh the session, so an admin who changes their own roles keeps stale grants (home's links, gates) for up to a minute. Invalidate the session query too. (review)
  2. `RolesScreen.tsx:92-95`: an admin can remove their own role with one click and lock themselves out while another Org Admin exists. Ask for confirmation when the row is the signed-in person's, inline and in both languages. (review)
  3. `RolesScreen.tsx:45-50`: a role missing from the loaded list shows an empty cell and "Remove  from …". Fall back to an "unknown role" text. (review)
  4. `admin.ts:244-250`: an unknown built-in role key silently becomes a custom role and the API answers `unknown_role`. Fall back to custom only for custom keys, and make the built-in list fail the build when the schema gains a role. (review)
  5. `PeopleScreen.test.tsx` (VEIN-038, the developer's test): the expiry test gives the code 150 ms, so it fails under load. Use fake timers or a margin that does not depend on render speed. (QA FAIL)
- **Non-blocking** (ride along): a chosen person no longer in the list leaves the button disabled and the picker empty; a polite status line after a role is given, created or removed; the create button disabled with no permission ticked. Left: the unit picker starts at the root for a unit manager; "บุคลากร" used twice in Thai; `/favicon.ico` 404; `AC09Journey.qa.test.tsx`'s timeout under load.

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (QA's tests unchanged): `pnpm typecheck` and `pnpm test:json` pass; coverage with Vitest results `--ticket VEIN-039 --check` PASS (AC-06 pass). The flaky VEIN-038 test now uses fake timers.
- **Blocking:** none.
- **Non-blocking** (left): the unit picker starts at the root for a unit manager; "บุคลากร" used twice in Thai; `/favicon.ico` 404; `AC09Journey.qa.test.tsx`'s timeout under load; focus after "No"; the create button with no permission.


---
id: VEIN-040
title: Show the rules and edit settings in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 13)
acs: [AC-07, AC-08]
deferred: [AC-07]
depends_on: [VEIN-039]
status: done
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

### Round 2

- **Commits:** `cac12f9` VEIN-040 fix: trim LINE fields, drop the secret and token on connect, review ride-alongs
- **Files (src/web):** `src/api/admin.ts`, `src/screens/SettingsScreen.tsx`, `RulesScreen.tsx`, `SettingsScreen.test.tsx`, `src/i18n/en.json`, `th.json`
- **Fixes:** the LINE fields are trimmed on submit; on a connect the form empties at once and the mutation is reset, so neither the secret nor the token stays in the mutation cache while the success line shows (the session reload is not awaited). Ride-alongs: `new-password` autocomplete; "links are kept" for the same channel ID, the warning otherwise; "may" in the disconnect question; focus after the question; table headers; one busy flag; `cancelQueries` before writing settings.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (291), `build` pass; coverage `--ticket VEIN-040 --check` PASS. QA's tests unchanged.
- **Plan deviations:** no confirm before a change to a different channel ID, only the warning, because QA's test expects the change at once.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `pnpm typecheck`, `build` exit 0; `pnpm test:json` exit 0 (288 tests, 0 skipped; the new file 3 runs); coverage with Vitest results `--ticket VEIN-040 --check` PASS (AC-07 180, AC-08 257 tests); a Chromium run against the real API, 54 of 55 checks (the miss is `/favicon.ico` 404, outside this ticket).
- **Tests added:** commit `9fce402`, `src/web/src/screens/Settings.qa.test.tsx` (26 tests against a fake API with the real rules).

| AC | Tests | Result |
|---|---|---|
| AC-07 | the rules in Thai, read-only, with each default and severity; the saved cutoff shown, or "Set in Settings" without `org.manage` at the root | pass |
| AC-08 | cutoff bounds and refusals; Thai and English only, and the default reaching a new visitor; connect, change and disconnect LINE with the warning and confirm; secret and token never shown, stored in the page or kept in caches after leaving; links cleared on a new channel ID or disconnect and kept for the same ID; the session reloaded through SessionGate; refusal without `org.manage` at the root | pass |

- **Notes:** `/favicon.ico` answers 404; while the screen is open the connect mutation still holds the secret and token in memory (dropped on leaving).

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `SettingsScreen.tsx:232`: the LINE fields are sent untrimmed, so a pasted value with a trailing space or newline is refused as malformed. Trim them on submit. (review)
  2. `admin.ts:355-366`, `SettingsScreen.tsx:50`: the secret and token stay in the connect mutation's variables while the screen shows "LINE is connected", and the form clears only after the session refetch settles. Clear the form at once, keep the outcome in screen state and reset the mutation after success; do not await the session invalidation in the hook. (review; QA note)
- **Non-blocking** (ride along): `autoComplete="new-password"` on the secret and token; while connected, say links are kept for the same channel ID and warn only for a different one; the disconnect text says links "may" be cleared; focus returns after the confirm is answered; the rules table gets column and row headers; one busy flag disables save, connect and disconnect together; cancel in-flight settings reads before writing a result. Left: a shared cutoff bound constant; `/favicon.ico`.

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (QA's tests unchanged): `pnpm typecheck` and `pnpm test:json` pass; coverage with Vitest results `--ticket VEIN-040 --check` PASS (AC-07, AC-08 pass).
- **Blocking:** none.
- **Non-blocking** (left): a shared cutoff bound constant; `/favicon.ico` 404; no confirm before a change to a different channel ID.


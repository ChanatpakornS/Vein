---
id: VEIN-027
title: Write the READMEs and verify the plan
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 15)
acs: []
deferred: []
depends_on: [VEIN-026]
status: done
---

# VEIN-027 — Write the READMEs and verify the plan

## Goal

The server and web READMEs describe Plan 2 as built, and the plan passes a cold run and `ac_coverage.py --plan … --results … --check`.

## Acceptance criteria in scope

None — enabler for closing Plan 2.

## Design notes

- The server README gains sign-in run instructions, the new packages and API rules for later endpoints; adds `src/web/README.md`.
- Cold run: the Go suite and every web check, then the coverage check with Vitest results.
- `docs/wiki/architecture.md`: the app is a Next.js static export in `src/web/out` served by vein-api from `VEIN_WEB_DIR` (no Node in production); one HTML file per route, else the file, else `404.html`; per-page CSP from inline-script hashes computed at load; `next dev` behind vein-api via `VEIN_WEB_DEV_URL`; Client Components with TanStack Query and the generated openapi-fetch client; the session gate in the `(member)` group; no dynamic route segments. Update the roadmap Overview's "single-page app" wording too.
- Full steps and verified code: the plan, Task 15.

## Implementation

### Round 1

- **Commits:** `c1668bf` VEIN-027 docs: run sign-in, the API rules, and the web app's README
- **Files:** `src/server/README.md`, `src/web/README.md` (new), `docs/wiki/architecture.md`, `docs/wiki/index.md`, `docs/wiki/log.md`, `docs/plans/2026-10-03-vein-m1-roadmap.md`
- **Checks (cold run):** `vein_test` dropped and recreated; `gofmt -l .` empty; `go vet ./...` clean; `go test -race -count=1 ./...` 3803 Go tests and subtests passed, 0 failed or skipped (13 packages); a clean `src/web`: `pnpm install --frozen-lockfile`, `format:check`, `typecheck`, `lint`, `check:api`, `test:json` (77 passed), `build` (six routes) exit 0; coverage `--plan … --check` read 3880 tests: AC-06 partial, AC-09 pass, AC-50 partial, AC-58 pass, `Check: PASS`. README claims checked on a real binary (dev-proxy refusals, per-page CSP, 404 for unknown and hidden paths, JSON 404 under `/api`).
- **Plan deviations:** the READMEs follow the code as it stands (loopback rules for the dev proxy, restart after a rebuild, hidden segments, a bare `VEIN_BASE_DOMAIN`, API rule 7: never wait on another service while holding a transaction); the wiki architecture page, index, log and the roadmap Overview updated as the Design notes ask.
- **Not done:** the dev-proxy flow was not opened in a browser for this ticket (VEIN-025 did).

## QA

### Round 1 — PASS (orchestrator)

- A documentation ticket with no ACs, verified by its own cold run above. The orchestrator re-ran the plan's coverage check (`--plan … --results src/web/test-results/vitest.json --check`): 3880 tests read, pass 2 · partial 2 · fail 0 · skipped 0 · missing 0, `Check: PASS`, and checked that every `VEIN_*` setting and `pnpm` script the READMEs name exists in the code.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:** none.
- **Done by the orchestrator:** Plan 2's Task 15 counts (23 Vitest, 3688, 3711) and its "LINE callback holds the transaction" known limit predated the feedback rounds; a delivered note now gives the real counts and the known limit is removed.

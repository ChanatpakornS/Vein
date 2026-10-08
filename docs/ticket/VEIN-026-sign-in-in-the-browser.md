---
id: VEIN-026
title: Sign in in the browser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 14)
acs: [AC-09]
deferred: []
depends_on: [VEIN-025]
status: qa
---

# VEIN-026 — Sign in in the browser

## Goal

An invited person signs in at their subdomain with their code, sets a password, and is asked to link LINE with consent, in Thai by default.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Finished: first sign-in, set password, link LINE with consent or skip, sign in, home; Vitest screen tests named `AC-09 …` and `TestAC09AnInvitedPersonSignsInToTheApp` driving the journey through the real server and database | — |

## Design notes

- Plan 2 Task 14 was rewritten on 2026-10-08 for the Next.js static export and verified in Chromium; follow the plan.
- Pages `app/first-sign-in`, `app/set-password`, `app/sign-in`, `app/(member)/page.tsx`, `app/(member)/link-line`; screens in `src/screens/`; `SessionGate` in `app/(member)/layout.tsx` sends people without a session to sign in and people without a password to set one.
- Tests use the `next/navigation` stand-in; Vitest results reach the coverage script through `pnpm test:json` (`--results src/web/test-results/vitest.json`).
- Proof: Vitest tests named `AC-09 first sign-in …` and `TestAC09AnInvitedPersonSignsInToTheApp`.
- Full steps and verified code: the plan, Task 14.

## Implementation

### Round 1

- **Commits:** `4deaccb` VEIN-026 feat(web): first sign-in, password and LINE consent screens
- **Files:** `src/server/cmd/vein-api/journey_test.go` (new, `TestAC09AnInvitedPersonSignsInToTheApp`, 8 subtests); `src/web/app/(member)/page.tsx` (moved), `app/(member)/layout.tsx`, `app/(member)/link-line/page.tsx`, `app/sign-in`, `app/first-sign-in`, `app/set-password`; `src/browser.ts`, `src/api/client.ts`, `queries.ts`, `th.json`, `en.json`, `src/test/session.ts`; components `ErrorMessage`, `Field`, `SessionGate` (+test), `Frame.test.tsx`; screens `SignIn`, `FirstSignIn`, `SetPassword`, `LinkLine`, `Home`, each with a test.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; pnpm `install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `test` (35, three runs), `test:json`, `build` (six static routes), `check:api` exit 0; coverage with `--results src/web/test-results/vitest.json --ticket VEIN-026 --check` PASS (AC-09 pass). Chromium at 360 px against the served build: the whole journey, client navigation, LINE consent box gating the button, English kept after reload, failure and 404 pages, sign-out and password sign-in, no CSP violation; with a channel set, "Link LINE" goes to LINE's authorize URL with this host's callback (intercepted).
- **Plan deviations:** sign-out uses `unwrapEmpty`; `org.unavailable` kept; `HomeScreen` keeps round 2's loading rule and disables sign-out while pending; extra Home and Frame tests (35 tests rather than 23).
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-041
title: Prove the setup journey end to end
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 14)
acs: [AC-07]
deferred: []
depends_on: [VEIN-040]
status: done
---

# VEIN-041 — Prove the setup journey end to end

## Goal

A Go test drives `create-org`, sign-in with a lower-case staff ID, all seven steps including two Excel imports, and reopening a step, through the real server and database; the READMEs say where setup starts.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-07 | Finished: an Org Admin completes the setup checklist end to end (AC-01–08) | Plan 7 (editing rules behind the rules step) |

## Design notes

- `cmd/vein-api/setup_journey_test.go`, `TestAC07AnOrgAdminCompletesTheSetupChecklist`; any failure there is a fault in VEIN-028 to VEIN-040.
- Full steps and verified code: the plan, Task 14.

## Implementation

### Round 1

- **Commits:** `73767c6` VEIN-041 test: an Org Admin completes the setup checklist end to end; docs
- **Files:** `src/server/cmd/vein-api/setup_journey_test.go` (new, `TestAC07AnOrgAdminCompletesTheSetupChecklist`); `src/server/README.md`, `src/web/README.md`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm format:check`, `lint`, `typecheck`, `check:api`, `test:json` (291), `build` pass; coverage `--ticket VEIN-041 --check` PASS (AC-07). The test was shown to fail on a wrong expected count.
- **Plan deviations:** none.
- **Not done:** none.

### Round 2

- **Commits:** `cdcfe71` VEIN-041 test: journey subtests fail on their own t; check units, seven steps, the cutoff
- **Files:** `src/server/cmd/vein-api/setup_journey_test.go`
- **Fixes:** each subtest runs through a `step` helper that points the browser at its own `t` and stops the sequence after the first failure; the units list is checked before `[0]`; the checklist must have seven steps. Ride-alongs: the rules step in its own subtest; the cutoff read back as 12; a doc comment that the subtests are one ordered sequence. Two temporary wrong expectations failed in the right subtest.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-041 --check` PASS.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0; `pnpm typecheck`, `lint`, `build` exit 0; `pnpm test:json` exit 0 (291 tests); coverage `--ticket VEIN-041 --check` PASS and `--plan docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md --check` PASS (pass 8 · partial 0 · fail 0 · missing 0); a Chromium journey against the real API, 48 of 49 checks (the miss is `/favicon.ico` 404).
- **Tests added:** none; the journey test and the VEIN-035, -036 and -040 tests cover AC-07.

| AC | Tests | Result |
|---|---|---|
| AC-07 | `TestAC07AnOrgAdminCompletesTheSetupChecklist` and 188 more; browser: a fresh organisation's first sign-in, all seven steps done through their screens in order (tree, tracks, shift types, a real .xlsx import, roles, read-only rules, settings with LINE), each marked, reopening, reload, Thai and English | pass |

- **Notes:** `/favicon.ico` answers 404; the journey test's "every step is done" loop would pass on an empty list; it reopens only `tree`.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:**
  1. `setup_journey_test.go:86,90-96`: `browser.t` and `mark` use the parent `t`, so a failing check inside a subtest calls `FailNow` on the parent and aborts the package's test binary with the real message out of place. Point them at each subtest's `t`. (review)
  2. `setup_journey_test.go:122`: `[0]` on the units list without a length check panics on an empty list. Check and fail with the body. (review)
  3. `setup_journey_test.go:197-201`: the "every step is done" check passes on an empty or short list. Assert seven steps. (review; QA note)
- **Non-blocking** (ride along): the rules step in its own subtest with a comment that marking is all it offers before Plan 7; read `GET /settings` back and check the cutoff is 12; a comment that the subtests are one ordered sequence. Left: test organisations accumulate in the test database (as in other journey tests); `/favicon.ico`.

### Round 2 — 2026-10-09

- **Checked by the orchestrator:** `gofmt -l .` empty, `go vet ./...` exit 0, the journey test passes with `-race`; coverage `--plan docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md --check` PASS (pass 8 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0).
- **Blocking:** none.
- **Non-blocking** (left): test organisations accumulate in the test database; `/favicon.ico` 404.


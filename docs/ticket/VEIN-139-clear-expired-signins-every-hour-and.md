---
id: VEIN-139
title: Clear expired sign-ins every hour and check the story in CI
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 8)
acs: [AC-67]
deferred: []
depends_on: [VEIN-132, VEIN-133, VEIN-134, VEIN-135, VEIN-136, VEIN-137, VEIN-138]
status: done
---

# VEIN-139 — Clear expired sign-ins every hour and check the story in CI

## Goal

The anonymiser's hourly round deletes sessions and LINE link requests that expired more than a day ago, and CI checks this story whole.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-67 | Expired sessions and link requests deleted after a day; live ones untouched | — |

## Design notes

- Migration 0028: `expires_at` indexes and the reviewed definer `orgs_with_expired_sign_ins`.
- New `pdpa.ClearExpiredSignIns`, `SignInOrgs`, `DueOrgs`; the round clears after it anonymises and logs `pdpa: cleared expired sign-ins`; `VEIN_ANONYMISE_INTERVAL=0` turns clearing off too.
- `ci.yml`: `coverage all docs/stories/2026-10-18-data-safety.md || status=1`; both READMEs and `vein.env.example` updated.
- Full steps and verified code: the plan, Task 8.

## Implementation

### Round 1 — 2026-10-19 (developer)

**Commit:** `53fc75d` VEIN-139 feat(pdpa): clear expired sign-ins every hour; check the data-safety story in CI (committed by the orchestrator after QA's `203659e` updated two earlier QA tests that assumed 0027 was the newest migration and the data-safety CI line was `done`). Base `c1d39ee`.

The hourly anonymiser round now clears sign-ins 24 hours after they expire (`pdpa.SignInGrace`, no new setting). CI's coverage step checks the data-safety story with `all`.

**Files:** new `0028_expired_sign_ins.sql` (pin matches the plan), `pdpa/sign_ins.go`, `pdpa/sign_ins_test.go`, `cmd/vein-api/sign_ins_test.go`; changed `.github/workflows/ci.yml`, `pdpa/anonymiser.go`, `pdpa/pdpa.go`, `db/db_test.go`, `migration_pins_test.go`, `cmd/vein-api/main.go`, `vein132_coverage_step_test.go`, `src/server/README.md`, `src/deploy/README.md`, `src/deploy/vein.env.example`.

**Checks:** red first; `gofmt`, `go vet` exit 0; `go test -race ./...` failed only on the two QA conflicts, since fixed by `203659e`.

**Deviations:** the `all`-line check is a new developer test, `TestVEIN139TheCheckJobChecksTheWholeDataSafetyStory`, not an edit to the VEIN-069 QA file; a `ci.yml` comment was updated; one expectation in `vein132_coverage_step_test.go` now reads `Scope: whole story`.

## QA

### Round 1 — 2026-10-19 (qa-tester): PASS

AC-67 proven, and the whole data-safety story passes, so CI's `coverage all` line passes.

**Tests added** (`d6c30e0`): `TestAC67Migration0028Cases` (48 SQL cases from the sql-tester plus replay, re-migrate and forward-only in Go), `TestAC67DueOrgsMergesLapsedAndExpiredOnce`, `TestAC67EachOrganisationIsClearedInItsOwnTransaction`, `TestAC67AnonymiseIntervalZeroTurnsClearingOff`.

**Suites:** `go vet` and `go test -race -count=1 ./...` exit 0, 0 skips; web 1581 of 1581 pass; CI's check-job script (M1 `done`, data safety `all`) exit 0, both `Check: PASS`.

**Coverage check:** `Check: PASS` — `Summary: pass 5 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`. AC-63 58, AC-64 56, AC-65 61, AC-66 636, AC-67 72 tests pass. M1: pass 62, fail 0.

**Regressions:** none.

**Optional:** Playwright not re-run (no web change); if `LapsedOrgs` fails, that round clears no sign-ins either and recovers next round.

## Feedback

### Round 1 — 2026-10-19

Reviewed: `53fc75d` (code-improver) and QA round 1 (PASS).

**Blocking from the review:** none. The reviewer traced that each delete runs inside `db.InOrg`, so row-level security keeps it to one organisation; sessions are never extended and every read requires `expires_at > now`, so no live sign-in is deleted; each organisation is cleared in its own transaction and a failure doesn't stop the others; the CI step's `coverage all` line still fails the step when any data-safety AC regresses.

**Non-blocking (for the story review):**
1. `DueOrgs` returns early if `SignInOrgs` fails, which also skips the anonymise phase that round; both queries hit the same database.
2. The first round after deploy clears the whole backlog of expired rows in one transaction per organisation; the cost is unmeasured.

Result: done in round 1. AC-67 pass; the data-safety story passes as a whole.


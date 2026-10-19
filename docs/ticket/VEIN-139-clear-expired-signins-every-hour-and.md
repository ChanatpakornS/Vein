---
id: VEIN-139
title: Clear expired sign-ins every hour and check the story in CI
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 8)
acs: [AC-67]
deferred: []
depends_on: [VEIN-132, VEIN-133, VEIN-134, VEIN-135, VEIN-136, VEIN-137, VEIN-138]
status: qa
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

## Feedback

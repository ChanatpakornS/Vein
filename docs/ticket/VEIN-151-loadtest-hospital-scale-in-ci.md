---
id: VEIN-151
title: Load-test hospital scale in CI
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 7)
acs: [AC-75]
deferred: []
depends_on: [VEIN-146, VEIN-147, VEIN-148, VEIN-149, VEIN-150]
status: qa
---

# VEIN-151 — Load-test hospital scale in CI

## Goal

CI seeds a 5,000-person hospital and times the main reads through the API, and the hospital-scale story is checked whole in CI.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-75 | The load test seeds hospital scale and the timed reads stay within budget in CI | — |

## Design notes

- New `internal/loadtest/hospital_test.go`, `load_test.go`: 200 units, 5,000 staff, two published months, six months of history; six timed API reads.
- CI: the hospital-scale coverage line switches to `all`; `load.json` is read inside `coverage` for this story only.
- New pin test `cmd/vein-api/hospital_story_line_test.go` (`TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory`).
- Server and deploy READMEs updated. Full steps: the plan, Task 7.

## Implementation

### Round 1 — 2026-10-19

Commit `faf1372` VEIN-151 test(server): load-test hospital scale in CI. Files as the plan's Task 7 names: `internal/loadtest/hospital_test.go`, `internal/loadtest/load_test.go`, `cmd/vein-api/hospital_story_line_test.go` (`TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory`), `.github/workflows/ci.yml`, server and deploy READMEs. Plan deviations: none.

- Red first: `-run VEIN151` failed with the three failures Step 3 lists.
- gofmt clean; `go vet ./...` exit 0; CI's Go step (`-skip '^(TestAC60InstallSh|TestAC75)'`) exit 0, 29 packages.
- `VEIN_LOAD_TEST=1 go test -run '^TestAC75' ./internal/loadtest/` PASS (seed 1m03s, 68.8 s total). CI load step run as bash: exit 0, `load.json` written.
- CI AC coverage step as bash: hospital scale whole story AC-72..AC-75 pass (AC-75: 7 tests), Check: PASS; other stories pass. With `load.json` removed only the hospital-scale line fails.

Load measurements (median, statements/cap): Open for me 109–112 ms 21/30; dashboard 132–142 ms 22/30; approvals 79–95 ms 13/20; people 7–8 ms 8/15; people search 10–11 ms 8/15; role assignments 6–7 ms 8/15. Limit 1 s.

Query plans at scale (throwaway EXPLAIN, not committed): Open for me listing query ~11.6 ms, follows shifts in reach; approvals candidates ~60 ms, of which ~43 ms is JIT from an overestimated plan, real work ~17 ms over org-wide pending listings; role-assignments sort is incremental on `role_assignments_unit`, 0.37 ms; people first page 0.64 ms, search unindexed ~4 ms.

Not run: the GitHub Actions run and Playwright. Possible follow-up: the approvals query's JIT overhead.

## QA

## Feedback

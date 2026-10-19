---
id: VEIN-151
title: Load-test hospital scale in CI
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 7)
acs: [AC-75]
deferred: []
depends_on: [VEIN-146, VEIN-147, VEIN-148, VEIN-149, VEIN-150]
status: done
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

### Round 2 — 2026-10-19

Commit `35eda4c` VEIN-151 fix: cap statements race-free over every request, keep load.json on failure.

- Statement cap: the test server buffers each answer and sets `X-Load-Test-Statements` before writing it; the subtest keeps the highest count over warm-ups and samples and fails at 0 or above the cap.
- ci.yml load step: test2json runs before the status exit; `-run` names exactly the two load tests, anchored; the PASS guard requires both.
- Subtest names drop "(AC-59)", "(AC-72)", "(AC-73)"; QA's answers test inherits the names from `reads` with no edit to its file.
- Go tests step skips exactly `^(TestAC60InstallSh|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$`.
- Also: `byWard` stores the ward index; new pin test `TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults` checks the skip pattern, VEIN_LOAD_TEST, the exact -run, the SKIP and PASS greps, no -race, and test2json before the exit (fails on the old ci.yml).
- Checks: gofmt clean, go vet exit 0, CI Go step exit 0 (no TestAC75 in the race run), CI load step exit 0 (max statements 21/22/13/8/8/8; medians 99/144/83/9/11/7 ms), CI coverage step exit 0 (AC-75 13 pass). A deliberately failing cap (reverted) left a load.json naming the failing subtest and the coverage step reported Check: FAIL (fail: AC-75).
- Still open (non-blocking): median versus maximum against the limit (story review), approvals JIT, one shared seed.

### Round 3 — 2026-10-19

Commit `576157b` VEIN-151 fix: skip every install.sh test in the Go tests step.

- ci.yml:78 and its pin: `-skip '^(TestAC60InstallSh.*|TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData)$'`.
- New pin `TestVEIN151TheGoTestsStepSkipsEveryInstallShTestAndOnlyTheLoadTests` compiles the step's pattern and checks it matches every `func TestAC60InstallSh\w*` (at least 5) and both load tests, and not `TestAC75Other`, `TestAC75LoadAtHospitalScaleToo`, `TestAC60InstallsSomething`, `TestAC60` or a pin name. It fails on the round-2 pattern for all five install.sh tests.
- Load-step pins ignore comment lines and require the SKIP and PASS guards as whole lines ending `exit 1; fi` (fails with the SKIP guard commented out).
- Checks: gofmt clean; go vet exit 0; `go test ./cmd/vein-api/` ok; CI Go step as non-root (`su nobody`) exit 0, 10,516 pass, 0 skipped, no install.sh or AC-75 test ran; same as root.

## QA

## QA — round 3 — 2026-10-19

**Verdict: PASS.** No tests added.

- gofmt clean; `go vet ./...` exit 0; `go test ./cmd/vein-api/` exit 0, all three `TestVEIN151*` pins pass.
- CI install.sh step as root: 5/5 `TestAC60InstallSh*` pass (install-sh.json regenerated).
- CI Go step exactly as written, as `su nobody` from a world-readable copy: exit 0, 10,516 pass, 0 fail, 0 skip, no `TestAC60InstallSh*` or `TestAC75*` event.
- CI AC coverage step (bash) on those results plus load.json: exit 0, every story Check: PASS; AC-60 246 pass; hospital scale whole: AC-72 52, AC-73 99, AC-74 20, AC-75 13 pass.
- Mutation in the copy: restoring the round-2 pattern makes `TestVEIN151TheGoTestsStepSkipsEveryInstallShTestAndOnlyTheLoadTests` fail for all five install.sh tests.
- Not rerun (nothing they cover changed since 35eda4c): the load step, web checks; Playwright and the GitHub Actions run not run.

| AC | Tests | Result |
|---|---|---|
| AC-75 | `TestAC75LoadAtHospitalScale`, `TestAC75TheTimedReadsAnswerHospitalScaleData` | pass |
| AC-75 (CI wiring) | three `TestVEIN151*` pins | pass |
| AC-60 (regression) | install.sh tests only in install-sh.json | pass (246) |
| whole story | CI coverage step, `coverage all` | Check: PASS |

Blocking: none. Regressions: none.

## QA — round 2 — 2026-10-19

**Verdict: PASS.** No tests added; answers_test.go (b690328) passes unchanged.

- gofmt clean; `go vet ./...` exit 0; CI Go step with the new `-skip`: exit 0, 10,542 pass, 0 fail, 0 skipped, no `TestAC75*` ran; both VEIN-151 pin tests pass. (QA ran as root, so the install.sh tests passed here rather than skipping; see round 2 feedback.)
- CI load step: exit 0 in 2m48s, `load.json` written. Medians 99/132/78/8/9/6 ms; highest statements 21/22/13/8/8/8; slowest single sample 138 ms.
- src/web checks all exit 0; Vitest 1,643 pass.
- CI AC coverage step: exit 0, all 4 stories Check: PASS; hospital scale whole: AC-72 52, AC-73 99, AC-74 20, AC-75 13 pass.
- Negative checks: `load.json` missing → exit 1; People cap set to 1 → load step exit 1, `load.json` still written naming the failing subtest, coverage `Check: FAIL (fail: AC-75)`; VEIN_LOAD_TEST unset → `::error::the load test skipped`, exit 1, `Check: FAIL (skipped: AC-75)`.
- Load tests now credit only AC-75 (AC-72 53→52, AC-73 102→99 versus round 1).

| AC | Tests | Result |
|---|---|---|
| AC-75 | `TestAC75LoadAtHospitalScale` (6 subtests) | pass |
| AC-75 | `TestAC75TheTimedReadsAnswerHospitalScaleData` (5 subtests) | pass |
| AC-75 (CI fails on a passed limit) | negative checks; `TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults` | pass |
| whole story | CI coverage step, `coverage all` | pass |

Blocking: none. Non-blocking: median of 9 versus every answer (story review). Not run: Playwright, the install.sh-as-root step (reused `install-sh.json`), the GitHub Actions run.

## QA — round 1 — 2026-10-19

**Verdict: PASS.** Tests committed in b690328.

- `go vet ./...` exit 0; CI Go step (`-skip '^(TestAC60InstallSh|TestAC75)'`) exit 0: 10,514 pass, 0 fail, 0 skipped. install.sh step as root exit 0.
- CI load step as bash: exit 0, `load.json` written; medians 95–100 ms Open for me (21 stmts), 121–122 dashboard (22), 80–83 approvals (13), 7–8 People (8), 10–11 search (8), 6–7 role assignments (8).
- src/web: format:check, lint, typecheck, check:api, test:json exit 0; Vitest 1,643 pass. Playwright not run; `playwright.json` is stale from 2026-10-18.
- CI AC coverage step as bash: exit 0, all 4 stories Check: PASS, hospital scale with `coverage all` (AC-72 53, AC-73 102, AC-74 20, AC-75 13 pass).
- Negative checks: `load.json` missing → step exits 1; a failing AC-75 subtest → Check: FAIL, exit 1; AC-75 skipped → Check: FAIL; a passed limit fails `go test` and the step.

| AC | Tests | Result |
|---|---|---|
| AC-75 | `TestAC75LoadAtHospitalScale` (6 subtests: timing and statement caps) | pass |
| AC-75 | `TestAC75TheTimedReadsAnswerHospitalScaleData` (5 subtests: 5,000 staff, 200 units, 50-person unit; Open for me and dashboard return rule results; approvals and People first pages full with a cursor) | pass |
| whole story | CI coverage step, `coverage all` | pass |
| CI pin | `TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory` | pass |

Limit is `time.Second`, unpadded, failing at `median >= limit`. Not blocking: the median of 9 lets a single request over 1 s pass; the first cold approvals request took 0.89 s. Blocking findings: none. Regressions: none.

## Feedback

### Round 3 — 2026-10-19 (PASS)

code-improver on 576157b (read only; ran nothing). The `-skip` pattern skips exactly the five `TestAC60InstallSh*` tests and the two load tests at level 0, with their subtests; no build tags or other `TestAC75*` exist.

**Blocking**
- None. Every finding below is about how strictly the pin tests guard against future edits; none is a path to a wrong result in CI today, so all are judged non-blocking.

**Non-blocking**
- hospital_story_line_test.go:150, 160: guards and the status line are matched with `strings.Contains`, so a prefixed or suffixed guard (`… || true`) still passes; compare trimmed whole lines.
- hospital_story_line_test.go:101, 105: only two directories are scanned, but `-skip` applies to `./...`; a `TestAC60InstallSh*` or `TestAC75*` test in another package would be skipped and never run. Walk `src/server` (ideally with `go/parser`) and require each skipped name to live in cmd/vein-api or internal/loadtest.
- hospital_story_line_test.go:82: the declaration regex requires `(t *testing.T)` exactly; use `go/parser`.
- hospital_story_line_test.go:120: negatives are five hand-picked names; derive them from all real test declarations.
- hospital_story_line_test.go:139: the exact-literal pin duplicates the semantic pin and fails on harmless rewrites.
- hospital_story_line_test.go:154: the `-race` check misses continuations and `GOFLAGS=-race`.
- hospital_story_line_test.go:115: `append(install, load...)` may alias; use `slices.Concat`.
- hospital_story_line_test.go:60: a reformatted `-skip` fails with a misleading message.
- Carried: median versus maximum against the limit (story review); approvals JIT; one shared seed.

Result: done in round 3. AC-75 pass; whole hospital-scale story Check: PASS.

### Round 2 — 2026-10-19

code-improver on 35eda4c (read only; ran nothing). The statement cap, the buffered timing, the load step's ordering and the subtest names are correct.

**Blocking**
- ci.yml:78 and hospital_story_line_test.go:48: the anchored `-skip '^(TestAC60InstallSh|…)$'` matches only a test named exactly `TestAC60InstallSh`, so the five `TestAC60InstallSh*` tests (install_test.go:300-538, confirmed) now run, and skip, in the non-root Go step. `ac_coverage.py` takes the worse result, so AC-60 would read "skipped" on the next CI run while the pin test, asserting the same string, stays green. Fix: `TestAC60InstallSh.*` inside the anchors, and a pin that matches every `func TestAC60InstallSh\w*` in install_test.go against the step's `-skip` pattern.

**Non-blocking**
- hospital_story_line_test.go:52-62: the load-step pins are substring checks that a commented-out guard still passes; strip comment lines first and require `exit 1; fi` on the SKIP and PASS lines.
- load_test.go: the recorder drops flush and streaming; none of the six reads streams, so timing is unchanged. If a timed read ever streams, time it without the recorder.
- Carried: median versus maximum against the limit (story review); approvals JIT; one shared seed for both load tests; the pin test does not check guard order beyond test2json.

### Round 1 — 2026-10-19

code-improver on faf1372 (read only; ran nothing). A failing or skipped AC-75 test fails the workflow, and the coverage step cannot pass without `load.json`.

**Blocking**
- load_test.go:134, 141: the statement cap checks only the last sample, passes a count of 0, and `last.Store` after ServeHTTP can race the client reading it. Fix: keep the maximum over all samples, require it above zero, and read it race-free (for example a response header from the wrapper).
- ci.yml:114-119: a failing load test exits before test2json, so no `load.json` is written and the coverage step reports "cannot read results" instead of the failing test. Fix: convert first, then exit on the test's status.
- load_test.go:54-65: subtest names carry "(AC-72)", "(AC-73)", "(AC-59)", so the coverage script credits those ACs with timing tests and warns that AC-59 is not in the story. Fix: drop the ids from the names.
- ci.yml:78: `-skip '^(TestAC60InstallSh|TestAC75)'` would silently drop any future `TestAC75*` test from the race run. Fix: skip `TestAC75LoadAtHospitalScale$` exactly.

**Resolved by QA**
- Bodies never checked, and seed scale checked only by people count: QA's b690328 `TestAC75TheTimedReadsAnswerHospitalScaleData` asserts 5,000 staff, 200 units and a 50-person unit, rule results in Open for me and the dashboard, and full first pages with a cursor for approvals and People. No longer blocking; checking each timed body inside the timed loop remains a non-blocking refinement.

**Non-blocking**
- load_test.go:138: the median of nine is compared to the 1 s limit, so up to four samples may exceed it; AC-75 says "each answer in under 1 second". The plan chose the median on purpose; raise for the story review (or add a hard ceiling on the maximum).
- hospital_story_line_test.go:21: the pin test does not pin the load step's guards (VEIN_LOAD_TEST, the SKIP and PASS greps, no -race, the -skip pattern).
- hospital_test.go:208-211: `byWard` holds pointers into a slice still being appended to; works only because wards are contiguous. Store the index.
- Approvals candidates query: ~43 of ~60 ms is JIT from an overestimated plan (developer's EXPLAIN); possible follow-up.
- QA's answers test seeds its own hospital, so the CI load step grows from ~1.7 to ~2.5 min; sharing one seed would save it.
- The first approvals request before warm-up took 0.89 s in QA's run (JIT; see above).


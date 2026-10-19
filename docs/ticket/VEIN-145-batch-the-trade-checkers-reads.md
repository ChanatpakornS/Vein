---
id: VEIN-145
title: Batch the trade checker's reads
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 1)
acs: []
deferred: []
depends_on: []
status: done
---

# VEIN-145 — Batch the trade checker's reads

## Goal

The trade checker reads one shift's takers (their rules, trades, pending takes and schedules) in a fixed number of batched statements, and the hospital-scale story has its `coverage done` line in CI.

## Acceptance criteria in scope

None — enabler for VEIN-146 and VEIN-147.

## Design notes

- Batched reads in `roster/schedule.go` and `rules/check.go`: one statement for any number of IDs, keyed by lower-cased ID; a malformed ID is `db.ErrNotFound`, no IDs read nothing.
- `trade/check.go` `checker.prepare` loads one shift and many takers at once; checks then read from `rules.Checker`'s caches.
- New tests `roster/schedule_test.go`, `rules/preload_test.go`, `trade/batch_test.go`.
- CI: adds `coverage done docs/stories/2026-10-18-hospital-scale.md || status=1` (Step 5); the step fails in CI until this ticket is marked done.
- Full steps: the plan, Task 1 (re-checked 2026-10-19).

## Implementation

### Round 1 — 2026-10-19

Commit `744fcec` VEIN-145 perf(server): batch the trade checker's reads. Base `308d2b1`.

- `roster/schedule.go`: `ScheduledIn`, `SchedulesOf`. `rules/check.go`: `PreloadSchedules` (`Preload` calls it), `PreloadShifts`, `PreloadPeople`, `Person`, `rulesOf`. `trade/check.go`: `TradesOf`, `PendingTakesOf`, `preloadTrades`, `takesOf`, `preloadTakes`, `checker.prepare`; `trade/export_test.go` exports `Prepare`.
- New tests: `TestScheduledInAndSchedulesOfReadManyAtOnce`, `TestACheckerPreloadsManyTakersInAFixedNumberOfReads`, `TestTradesOfAndPendingTakesOfReadManyPeopleAsOneDoes`, `TestAPreparedCheckerChecksManyTakersReadingNothingMore`.
- `.github/workflows/ci.yml`: `coverage done docs/stories/2026-10-18-hospital-scale.md || status=1`.
- Red first; gofmt, go vet, `go test -race ./...` pass; CI guard tests (`VEIN069|VEIN132|VEIN139|VEIN144`) pass. No plan deviations.

## QA

### Round 1 — 2026-10-19

**Verdict: PASS.** Commit `5a54870` added `internal/trade/batch_qa_acceptance_test.go`: `TestVEIN145QAAPreparedCheckerMatchesTheUnpreparedOneForEveryTaker` (pass, override and block outcomes, mixed-case and repeated IDs, unknown and other-organisation takers; same report and error prepared and unprepared, no extra reads), `TestVEIN145QANoIDsReadNothingAndAMalformedOneIsNotFound`, `TestVEIN145QAEachBatchedReadGivesEachIDWhatTheSingleReadGives`. Full suite 10,409 pass, 0 fail, 0 skipped; go vet clean. `--ticket VEIN-145 --check`: Check: PASS (enabler, no ACs).

The CI coverage step run as bash passes for M1, data safety and security hardening; the hospital-scale line reports no done ticket until VEIN-145 is marked done, as expected.

Notes: `TradesOf`'s counts match the old query (the schema enforces the dropped condition); `SchedulesOf` leaves a person with no shifts out (nil, documented), which does not change checks.

## Feedback

### Round 1 — 2026-10-19 (PASS)

Reviewed: `744fcec` (code-improver) and QA round 1. The reviewer confirmed lower-cased keys on both sides, malformed IDs refused before the query, empty lists read nothing, duplicates harmless, single reads built on the batch ones, cache keys and `reset`, half-open month bounds, the overlap test matching the in-memory filter, and RLS plus `org_id` on every joined table.

**Blocking from the review:** none. Two correctness-labelled findings were traced and judged non-blocking:
- `trade/check.go:310` `check` takes holder and start time from the caller's shift while `rules.Checker` re-reads it from its cache, so a write to the shift in the same transaction without `reset` would mix versions. Every caller builds its own checker per operation (`decide.go:300`, `open.go:80`, `preview.go:30`, `reassign.go:131`/`:223`, `request.go:90`/`:388`/`:505`), and the one loop that writes (`request.go:446`) calls `reset`. Latent; the `checker` doc comment warns of it.
- `rules/check.go:285` `ANY($1)` arrays are uncapped and `PreloadSchedules` widens its window across all wanted people. Bounded by the organisation's people; a plan-size cost, unmeasured. VEIN-151's load test will show it.

**Non-blocking (for the story review):**
1. `ci.yml:177` the hospital-scale `coverage done` line fails CI until this ticket is marked done (expected, as with VEIN-132 and VEIN-140).
2. `trade/check.go:310` the stale-shift risk above; could check against the cached shift.
3. `rules/check.go:285` chunk `want` and compute the window per chunk.
4. `rules/check.go:360` `PreloadPeople` reads each uncached track's profile and rows (two statements per distinct track), so "fixed number of statements" means fixed per distinct track. Could batch by track.
5. `trade/check.go:54` the column mixing decision and listing IDs could be named `trade_key` with a comment.
6. `rules/check.go:295`, `trade/check.go:219` `slices.Contains` in a loop is O(n²); a set would do if lists grow.

Result: done in round 1 (enabler; no ACs).


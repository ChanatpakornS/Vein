---
id: VEIN-153
title: Name scratch databases for their run and drop what killed runs left
story: docs/stories/2026-10-18-test-suite-upkeep.md
plan: docs/plans/2026-10-18-improvements-plan-4-test-suite-upkeep.md (Task 2)
acs: [AC-76]
deferred: [AC-76]
depends_on: [VEIN-152]
status: qa
---

# VEIN-153 — Name scratch databases for their run and drop what killed runs left

## Goal

A killed run's databases and `vein_scratch_` roles are dropped by the next test binary to start, and never those of a live run.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-76 | Databases and `vein_scratch_*` roles left by a killed run are removed at the next start; a live run's are kept | VEIN-154 (CI and the README alike) |

## Design notes

- Each run holds an advisory lock on its ID; `dropLeftovers`, `testdb.ScratchName`.
- `openapp_test`, `main_test` and `pgtools_test` use the new names.
- Full steps: the plan, Task 2.

## Implementation

### Round 1 — 2026-10-19

Commit `ece4a3d` VEIN-153 feat(testdb): name scratch databases for their run and drop what killed runs left. Base `19f84b0`.

- Plan Task 2 applied unchanged: `run.go`, `testdb.go`, `run_internal_test.go`, `openapp_test.go`, `main_test.go`, `pgtools_test.go`, server README.
- Deviation 1: the advisory-lock design already covers a panic or `-timeout` (the process ends, the server releases the lock). New `TestAC76WhatAPanickedOrTimedOutRunLeftIsDroppedAtTheNextStart` (panic in a test, panic in a goroutine, `-test.timeout=8s`) fails with `dropLeftovers` disabled and passes with it; adds ~14 s to testdb.
- Deviation 2: `VACUUM ANALYZE` moved into the shared `seed` (via each app pool's owner recorded by `appPool`), so both load tests get statistics; the duplicate in `TestAC75LoadAtHospitalScale` removed. answers_test.go untouched.
- Red first (the plan's 5 `undefined:` errors). gofmt clean; go vet exit 0; CI Go step verbatim exit 0, 29 packages; CI load step exit 0 (slowest median 131 ms); CI guards pass. No `vein_(test|scratch)_<8 hex>` database or role left.
- Old leftovers `vein_load_exp`, `vein_p2recheck_test`, `vein_scratch_a8ff94f725d9` match neither sweep pattern and are kept; drop them by hand.

## QA

## Feedback

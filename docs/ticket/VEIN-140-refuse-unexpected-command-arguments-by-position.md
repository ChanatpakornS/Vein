---
id: VEIN-140
title: Refuse unexpected command arguments by position
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 1)
acs: [AC-71]
deferred: []
depends_on: []
status: done
---

# VEIN-140 — Refuse unexpected command arguments by position

## Goal

Every `vein-api` command refuses an argument or flag it does not expect, naming the command and the argument's position, never its value.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-71 | Each command's errors name the position, never the value; `create-org` reads its flags in every form | — |

## Design notes

- New `cmd/vein-api/args.go` (`unexpectedArg`, `parseFlags`, `flagList`); `run` refuses by position and `shown()` is removed.
- `create-org` reads all 7 flags through `parseFlags`, `-time-zone` included (default `org.DefaultTimeZone`).
- Six existing tests change to the new error texts; `src/server/README.md` gets one paragraph.
- CI: adds `coverage done docs/stories/2026-10-18-security-hardening.md || status=1`; the VEIN-132 scratch tests use `scratchStepScript`.
- Risk: the step fails in CI until this ticket is marked done (as with VEIN-132). Full steps: the plan, Task 1 (re-checked 2026-10-19).

## Implementation

### Round 1 — 2026-10-19 (developer)

**Commit:** `5e5beb9` VEIN-140 fix(cmd): refuse an unexpected argument by its position, never its value. Base `2c224bc`.

Every `vein-api` command refuses an argument or flag it does not expect, naming the command and the argument's 1-based position, never its value. `create-org` reads all 7 flags (including `-time-zone`) through `parseFlags`; `shown()` is gone. CI gains `coverage done docs/stories/2026-10-18-security-hardening.md || status=1`; the VEIN-132 scratch tests use `scratchStepScript`.

**Files:** new `cmd/vein-api/args.go`, `args_test.go`; changed `main.go`, `createorg.go`, six tests for the new error texts (two QA-written, as the plan specifies), `vein132_coverage_step_test.go`, `vein132_qa_acceptance_test.go`, `src/server/README.md`, `.github/workflows/ci.yml`.

**Checks:** red first; `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0; `TestAC71|TestVEIN132|TestVEIN069` 50 pass.

**Deviations:** none.

## QA

### Round 1 — 2026-10-19 (qa-tester): PASS

AC-71 proven: every `vein-api` command refuses an unexpected argument or flag by command and position, and the value never appears on stdout, stderr, or text or JSON logs.

**Tests added** (`8176e6b`): `TestAC71QATheProcessNeverPrintsAnUnexpectedArgument` (23 forms × text and JSON logs, run as the real process), `TestAC71QACreateOrgStillTakesEachFlagInEachForm` (7 flags × 4 forms). The changed QA-written tests and the VEIN-132 `scratchStepScript` switch keep their intent.

**Suites:** `go vet`, `go test -race -count=1 ./...` exit 0, 0 skips. CI's coverage step with VEIN-140 marked done (scratch copy): exit 0, M1, data safety and security hardening all `Check: PASS`.

**Coverage check:** `Check: PASS`; AC-71 97 tests pass. `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`.

**Blocking:** none. **Regressions:** none.

## Feedback

### Round 1 — 2026-10-19

Reviewed: `5e5beb9` (code-improver) and QA round 1 (PASS).

**Blocking from the review:** none. The reviewer traced every form an operator types (`-x v`, `--x v`, `-x=v`, `--x=v`, repeated, missing value at the end, `--`, `-h`) and every error path: none prints an argument's value.

**Non-blocking (for the story review):**
1. `---name` and `-h=x` are handled loosely (harmless).
2. The flag lookup loop in `args.go` has no `break` (cosmetic).

Result: done in round 1. AC-71 pass.


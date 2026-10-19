---
id: VEIN-140
title: Refuse unexpected command arguments by position
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 1)
acs: [AC-71]
deferred: []
depends_on: []
status: qa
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

## Feedback

---
id: VEIN-147
title: Read Open for me in a fixed number of statements
story: docs/stories/2026-10-18-hospital-scale.md
plan: docs/plans/2026-10-18-improvements-plan-3-hospital-scale.md (Task 3)
acs: []
deferred: []
depends_on: [VEIN-145]
status: qa
---

# VEIN-147 — Read Open for me in a fixed number of statements

## Goal

Open for me reads its shifts, their holders, the holders' trades and the taker's schedule in a fixed number of statements however many shifts are open.

## Acceptance criteria in scope

None — enabler for VEIN-151 (AC-75); its test names AC-59, the M1 AC whose scale it serves.

## Design notes

- `prepareOpen` in `trade/check.go`: one taker, many shifts, read at once over the whole range.
- `trade/open.go` drives its listing query from the published rosters in range and calls `prepareOpen` instead of `Preload`.
- Test `TestAC59OpenForMeReadsInAFixedNumberOfStatements` (3 shifts of 3 holders vs 12 of 12) in `trade/fixed_reads_test.go`.
- Full steps: the plan, Task 3.

## Implementation

### Round 1 — 2026-10-19

Commit `3c93c7b` VEIN-147 perf(server): read Open for me in a fixed number of statements. Base `43ec478`.

- `trade/check.go`: `checker.prepareOpen` reads one taker against many shifts in one pass. `trade/open.go`: the listing query finds shifts through their units' published rosters for the months in range and calls `prepareOpen` instead of `Preload`; `OpenFor` doc updated.
- Test `TestAC59OpenForMeReadsInAFixedNumberOfStatements` (`trade/fixed_reads_test.go`): failed before the change (3 shifts in 22 statements, 12 in 49), passes after.
- gofmt, go vet, `go test -race ./...` pass. No plan deviations.

## QA

## Feedback

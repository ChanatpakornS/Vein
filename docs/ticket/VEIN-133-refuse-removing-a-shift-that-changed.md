---
id: VEIN-133
title: Refuse removing a shift that changed hands
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 2)
acs: [AC-63]
deferred: []
depends_on: [VEIN-132]
status: done
---

# VEIN-133 — Refuse removing a shift that changed hands

## Goal

Removing a shift that changed hands through an approved trade or a reassignment answers 409 `shift_traded` and changes nothing; any other shift is removed as today.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-63 | Refusal with `shift_traded`; shift, decisions, trade-quota count and audit unchanged; untraded shifts removed as today | — |

## Design notes

- Migration 0023: BEFORE DELETE trigger `shifts_keep_trades` (constraint name `shifts_traded`), covering manual removal, import apply and the schema owner.
- `roster.ErrTraded` → 409 `shift_traded`, with the OpenAPI 409, `schema.ts` and Thai/English words.
- Two M1 migration cases (0015 #30, 0019 F1) adjusted. An import that would delete a traded shift is refused whole (accepted at the gate).
- Full steps and verified code: the plan, Task 2.

## Implementation

### Round 1

- **Commits:** `713b8a0` VEIN-133 feat(roster): keep a shift that changed hands, with its trade record
- **Files:** `internal/db/migrations/0023_keep_traded_shifts.sql` (new, sha256 as the plan pins), `internal/db/migration_pins_test.go`, `internal/db/testdata/migration0015_cases.sql` (case 30), `internal/db/testdata/migration0019_cases.sql` (F1), `internal/roster/store.go` (`ErrTraded`), `internal/httpapi/errors.go` (409 `shift_traded`), `internal/httpapi/rosters.go`, `internal/httpapi/openapi.json`, `internal/httpapi/traded_shift_test.go` (new), `src/server/README.md`, `src/web/src/lib/api/schema.ts` (generated), `src/web/src/lib/i18n/{en,th}.json`
- **Checks:** `TestAC63*` red before (204, shift, decision and trade counts deleted), green after; gofmt clean, vet exit 0; `go test -race -count=1 ./...` exit 0; `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0, `pnpm test` 1,578 pass.
- **Plan deviations:** none.
- **Not done:** none.

### Round 2

- **QA tests updated to the new rule:** `4d89203` (by QA, per the round 1 feedback)
- **Commits:** `5dfc66f` VEIN-133 fix: import lists a shift that changed hands as a conflict
- **Files:** `internal/roster/store.go` (`Shift.ChangedHands`, filled by `roster.Shifts` from approved or reassigned decisions, the trigger's test), `internal/roster/import.go` (`Protected()`), `internal/roster/import_test.go`, `internal/httpapi/traded_shift_test.go`, `internal/httpapi/openapi.json` (`importRoster`: listed as a conflict; a decision between preview and apply answers 409 `roster_stale`; `shift_traded` only if read and trigger disagree), `src/web/src/lib/api/schema.ts` (generated)
- **Checks:** new tests red before (removal previewed, apply 409), green after; gofmt clean, vet exit 0, `go test -race -count=1 ./...` exit 0; `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0, `pnpm test` 1,578.
- **Plan deviations:** the design note's "an import that would delete a traded shift is refused whole" no longer holds: it is kept as a conflict.
- **Not done:** follow-up: such a kept shift shows `"traded": false` in the conflicts list, so the web cannot say why it was kept.

## QA

### Round 2 — PASS

- **Commands:** `go vet` exit 0; `go test -race -count=1 -cover ./internal/httpapi/ ./internal/roster/` exit 0 with the fix; `ac_coverage.py` for VEIN-133 exit 0. (The developer's commit then ran the whole module and the web checks green.)
- **Tests added:** commit `4d89203`: `TestAC63AnImportDroppingATradedShiftWhoseHolderChangedKeepsIt`, `TestAC63AnImportDroppingAReassignedShiftWhoseHolderChangedKeepsIt` (replacing the two `…IsRefused` tests), `TestAC63AnImportApplyAfterADecisionRecordedSincePreviewIsRefused` (409 `roster_stale`, nothing changed; `roster.Remove` returns `ErrTraded` as the backstop). All three fail without the fix.

| AC | Tests | Result |
|---|---|---|
| AC-63 | the three above, `TestAC63AnImportKeepsAShiftStillMarkedTraded/*`, `TestAC63AnImportListsAShiftThatChangedHandsAsAConflict/*`, `TestAC63PlanImportKeepsAShiftThatChangedHands`, the round 1 removal tests | pass |

### Round 1 — PASS

- **Commands:** `go vet` exit 0; `go test -race -count=1 -cover -json ./...` 9,276 pass, 0 skip, 0 fail; `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0, `pnpm test` 1,578 pass; `ac_coverage.py --story docs/stories/2026-10-18-data-safety.md --run --ticket VEIN-133 --check` exit 0.
- **Tests added:** commit `22b24e2`: `internal/db/testdata/migration0023_cases.sql` (29 cases, the sql-tester's list plus A11 another organisation and C1b a holder change that cleared `traded_at`), `internal/db/migration0023_qa_acceptance_test.go`, `internal/httpapi/traded_shift_import_qa_acceptance_test.go` (3 import tests).

| AC | Tests | Result |
|---|---|---|
| AC-63 | `TestAC63Migration0023Cases/AC-63/0023 case 1–29` | pass |
| AC-63 | `TestAC63AShiftTakenInATradeIsNotRemoved/*`, `TestAC63AReassignedShiftIsNotRemoved`, `TestAC63AShiftThatNeverChangedHandsIsRemoved/*` | pass |
| AC-63 | `TestAC63AnImportDroppingATradedShiftWhoseHolderChangedIsRefused/*`, `…AReassignedShiftWhoseHolderChanged…/*`, `TestAC63AnImportKeepsAShiftStillMarkedTraded/*` | pass |

- **Import probe:** a traded shift whose holder a manager later changed (so `traded_at` is cleared) is previewed as a plain removal; the apply answers 409 `shift_traded` and nothing changes (revision, shifts, decision, trade counts, audit and notification counts), so `trade.ShiftsChanged`'s effects roll back. A shift still marked traded is listed as a conflict and kept.
- **Note:** the preview gives no warning before that refusal.

## Feedback

### Round 2 — 2026-10-18

Reviewed: `5dfc66f` (code-improver) and QA round 2 (PASS).

**Blocking:** none.

**Non-blocking (for the story review):**
1. `roster.Shifts` repeats the 12-column scan that `scanShift` does; a shared scan helper would keep them in step.
2. A shift kept because it changed hands shows `"traded": false` in the import conflicts list. Setting it from `Traded || ChangedHands` would change what the field means in the API, so it is left for the small-change lane.
3. The comment on the `ChangedHands` read names migration 0023; it could name the rule instead.

Result: done in round 2. AC-63 pass.

### Round 1 — 2026-10-18

- **Blocking (code-improver finding 1, QA's note):** the import's `Protected()` uses `traded_at`, the trigger uses `trade_decisions`. A shift traded then re-held by a manager previews as a removal and the whole apply fails with 409 and no shift named. Make the shift read report whether an approved or reassigned decision exists, so `Protected()` agrees with migration 0023 and the preview lists the shift as a conflict; keep `ErrTraded` → 409 `shift_traded` as the backstop and say so in `importRoster`'s OpenAPI 409.
- **Resolved by QA:** code-improver finding 2 (rollback of `ShiftsChanged` on a refusal, and the import's 409) is proven by QA's import tests.


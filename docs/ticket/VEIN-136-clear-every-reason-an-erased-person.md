---
id: VEIN-136
title: Clear every reason an erased person wrote
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 5)
acs: [AC-65]
deferred: []
depends_on: [VEIN-134]
status: done
---

# VEIN-136 — Clear every reason an erased person wrote

## Goal

After an erasure, every free-text reason the person wrote reads "(erased)": listings, rejected requests, trade decisions, and `after.reason` in the released, approved, rejected and reassigned audit events; the audit log still refuses every other change.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-65 | Every reason the erased person wrote reads "(erased)"; audit events, kinds and times kept | — |

## Design notes

- Migration 0025 lets `audit_events_append_only` pass that one change for an erased actor only, through the reviewed `VOLATILE SECURITY DEFINER` `erase_audit_reasons(uuid)`.
- The tenant guard's `definer` gains `writes` and checks volatility both ways; three new guard cases.
- `pdpa.Erase` updates reasons instead of deleting them; AC-61 test, README rules 5 and 6, the sql-standards skill and the deploy README updated. No backfill (gate answer).
- Full steps and verified code: the plan, Task 5.

## Implementation

### Round 1 — 2026-10-18 (developer)

**Commit:** `124f665` VEIN-136 feat(pdpa): turn every reason an erased person wrote into (erased). Base `4eddad4`.

After an erasure every reason the person wrote reads "(erased)": listings, rejected requests they decided, trade decisions, and the reasons in the audit log (released, rejected, approved, reassigned). The audit log still refuses every other change.

**Files:** migration `0025_erase_audit_reasons.sql` (lets `audit_events_append_only` pass one narrow change; adds `erase_audit_reasons(uuid)`, `VOLATILE SECURITY DEFINER`; pin matches the plan), `migration_pins_test.go`, `db_test.go` (definer `writes` entry), `tenant_guard_test.go` (3 AC-65 cases), `pdpa/pdpa.go`, `pdpa/pdpa_test.go` (AC-61 now expects "(erased)"), `pdpa/erase_reasons_test.go`, `httpapi/erase_reasons_test.go`, `src/server/README.md`, `src/deploy/README.md`, `.claude/skills/sql-standards/SKILL.md` (named by the plan).

**Checks:** red first for the expected reasons; `gofmt`, `go vet`, `go test -race -count=1 ./...` exit 0.

**ACs:** AC-65; AC-61 still passes. **Deviations:** the READMEs' and skill file's hunks were applied by hand because their context had drifted; wording matches the plan. People erased before this change are not cleaned up, as decided.

## QA

### Round 1 — 2026-10-19 (qa-tester): PASS

AC-65 proven; AC-61 has not regressed.

**Tests added** (`901d873`): `TestAC65Migration0025Cases`, 40 subtests (39 SQL cases from the sql-tester plus forward-only in Go), in `internal/db/migration0025_qa_acceptance_test.go` and `testdata/migration0025_{before,cases}.sql`. It covers the 0024 baseline, a data-free apply, the owner's 12 refused changes and the one allowed one, wrong-scope and not-erased calls, search_path hijacks, what is cleared and kept, idempotency, the trigger on lookalike tables, `vein_app`'s privileges, and the function and trigger catalog.

**Suites:** `go vet` and `go test -race -count=1 ./...` exit 0, 0 skips. Web not run (server-only AC).

**Coverage check:** `ac_coverage.py --story docs/stories/2026-10-18-data-safety.md --ticket VEIN-136 --check` → Check: PASS; AC-65 61 tests pass.

**Blocking:** none. **Regressions:** none.

**Optional:** the ticket clears approved, rejected and reassigned reasons too, beyond the story's wording (as the design gate decided); people erased before 0025 are not cleaned up (decided).

## Feedback

### Round 1 — 2026-10-19

Reviewed: `124f665` (code-improver, with a focus on how narrow the audit-log exception is and whether the definer can be steered) and QA round 1 (PASS).

**Blocking:** none. The reviewer traced the trigger's exception (four kinds, only `after.reason` set to the marker, every other column unchanged, actor erased in the same org) and the function's scoping (schema-qualified `current_org_id()`, pinned `search_path`, STRICT, literal marker) and found no path to another org or person. Every place that writes a person's free-text reason into the audit log is covered.

**Non-blocking (for the story review):**
1. `'(erased)'` is written both in the SQL and as `pdpa.ErasedReason`; a comment in the SQL pointing at the constant would keep them in step.

Result: done in round 1. AC-65 pass; AC-61 still passes.


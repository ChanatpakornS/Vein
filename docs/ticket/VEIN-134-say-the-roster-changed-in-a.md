---
id: VEIN-134
title: Say the roster changed in a cancellation notice
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 3)
acs: [AC-64]
deferred: [AC-64]
depends_on: [VEIN-133]
status: done
---

# VEIN-134 — Say the roster changed in a cancellation notice

## Goal

When a roster change or removal cancels a listing, each person's `trade.cancelled` notice carries the shift's date, code, type and unit as they were, in the API (`rosterChange`) and in the LINE text.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-64 | The notice payload and LINE text name the shift and say the roster changed | VEIN-135: the app's words |

## Design notes

- Snapshot in `notifications.payload` with `cause: roster_changed`; migration 0024 relaxes `notifications_payload_check` (`NOT VALID`, then validated).
- New `notice.RosterChanged`, `RosterChangeOf`; `closeListing` uses them whenever the decline reason is `DeclinedShiftChanged` (every roster-change cancellation, per the gate).
- The LINE text has no link for a removed shift.
- Full steps and verified code: the plan, Task 3.

## Implementation

### Round 1 — 2026-10-18 (developer)

**Commit:** `a96f98c` VEIN-134 feat(notice): say the roster changed when a change cancels a listing. Base `b551067`.

A roster change or removal that cancels a listing now sends each person a `trade.cancelled` notice carrying the shift as it was (date, code, label, unit). The API shows it as `rosterChange`; the LINE text says the roster changed. A removed shift's LINE message has no link; a changed shift's still links to it.

**Files:** migration `0024_roster_change_notices.sql` (pin matches the plan), `migration_pins_test.go`, `notice/notice.go`, `notice/roster_change_test.go`, `trade/release.go`, `notify/text.go`, `notify/push.go`, `notify/roster_change_test.go`, `notify/text_internal_test.go`, `httpapi/notices.go`, `httpapi/openapi.json`, `httpapi/roster_change_notice_test.go`, `src/web/src/lib/api/schema.ts`.

**Checks:** red first (build failures as planned), then `go test -run TestAC64` 18 of 18 pass; `gofmt`, `go vet`, `go test -race ./...`, `pnpm check:api`, `typecheck`, `format:check` all exit 0.

**ACs:** AC-64 server side. The app's words are VEIN-135. No plan deviations.

## QA

### Round 1 — 2026-10-18 (qa-tester): PASS

AC-64 is partial for the story as planned: this ticket covers the API's `rosterChange` and the LINE text; the app's words are VEIN-135.

**Tests added** (`47e7ef6`): `TestAC64Migration0024Cases` (26 SQL cases from the sql-tester, in `internal/db/testdata/migration0024_*.sql`), `TestAC64QAReImportThatRemovesAListedShiftSaysTheRosterChanged`, `TestAC64QARosterChangedStaysInItsOrganisation`.

**Suites:** `go vet` and `go test -race -count=1 ./...` exit 0, 0 skips (with PG17 libpq on `LD_LIBRARY_PATH`); `pnpm check:api`, `typecheck` exit 0; vitest 1578 of 1578 pass.

**Coverage check:** `ac_coverage.py --story docs/stories/2026-10-18-data-safety.md --ticket VEIN-134 --check` → Check: PASS; AC-64 53 tests pass.

**Blocking:** none. **Regressions:** none.

**Optional:** back-to-draft cancellations (`trade.BackToDraft`) also produce the notice but no AC-64 test covers that path; a changed (not removed) shift's LINE wording is checked through `messageText`, not the push path.

## Feedback

### Round 1 — 2026-10-18

Reviewed: production files in `b551067..HEAD` (code-improver) and QA round 1 (PASS).

**Blocking:** none.

**Non-blocking (for the story review):**
1. `release.go` `closeListing` doc comment wraps unevenly (formatting only).
2. Back-to-draft cancellations also say "the roster changed", as the ticket requires, but no AC-64 test covers that path (QA noted the same).
3. A changed shift's LINE wording is checked through `messageText` only, not the push path (QA).

Result: done in round 1. AC-64 partial (server side); the app's words are VEIN-135.


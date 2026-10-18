---
id: VEIN-135
title: Show the roster change in the app's notices
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 4)
acs: [AC-64]
deferred: []
depends_on: [VEIN-134]
status: done
---

# VEIN-135 — Show the roster change in the app's notices

## Goal

The home screen shows a roster-change cancellation as, for example, "The roster changed, so the listing of Morning (ช) on Thu, Nov 12, 2026 in Ward 5 was cancelled.", in Thai and English; a removed shift has no link.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-64 | The app's notice says the roster changed and names the shift | — |

## Design notes

- `Notices.tsx` branch using `notices.rosterChanged` and `formatDate`; i18n key in th and en.
- New `RosterChangeNotice.test.tsx` (3 tests).
- Full steps and verified code: the plan, Task 4.

## Implementation

### Round 1 — 2026-10-18 (developer)

**Commit:** `92e6b0d` VEIN-135 feat(web): show that the roster changed in a cancellation notice. Base `8fe8c2c`.

The home screen's notices say the roster changed when a roster change cancels a listing, in English and Thai, with the shift's date in the reader's calendar. A removed shift has no "Open the shift" link; a changed shift keeps it; a holder's own cancellation still reads "A listing was cancelled."

**Files:** `src/web/src/features/home/Notices.tsx`, `RosterChangeNotice.test.tsx` (new, 3 tests), `src/web/src/lib/i18n/en.json`, `th.json`.

**Checks:** the 3 tests failed first, then pass; `pnpm lint`, `typecheck`, `format:check`, `check:api` exit 0; `pnpm test` 1581 of 1581 pass. No Go change.

**ACs:** AC-64 (app's words). No plan deviations.

## QA

### Round 1 — 2026-10-18 (qa-tester): PASS

No tests added: the developer's 3 tests in `RosterChangeNotice.test.tsx` prove the English and Thai wording, the Buddhist-era year, the missing link for a removed shift, the kept link for a changed one, and the unchanged wording for a holder's own cancellation.

**Suites:** web lint, typecheck, format:check, check:api exit 0; vitest 1581 of 1581 pass; `go vet` and `go test -race -count=1 ./...` exit 0, 0 skips.

**Coverage check:** `ac_coverage.py --story docs/stories/2026-10-18-data-safety.md --ticket VEIN-135 --check` → Check: PASS. AC-64 56 tests pass. `Summary: pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`.

**Blocking:** none. **Regressions:** none.

**Notes:** React escapes the unit and label text; a `rosterChange` with an invalid date falls back to "A listing was cancelled."

## Feedback

### Round 1 — 2026-10-18

Reviewed: `92e6b0d` (code-improver) and QA round 1 (PASS).

**Blocking:** none.

**Non-blocking (for the story review):**
1. `Notices.tsx` text choice is now a four-level nested ternary (readability only).
2. Thai `notices.rosterChanged` has no space between "เวร" and `{{label}}`, so a Latin label reads "เวรMorning". A Thai speaker should confirm the wording.
3. The test's link lookups use `getAllByRole(...)[0]`; finding the link by its description would be tighter.

Result: done in round 1. AC-64 pass.


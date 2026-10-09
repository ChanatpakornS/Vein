---
id: VEIN-044
title: Read roster workbooks
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 3)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-043]
status: qa
---

# VEIN-044 — Read roster workbooks

## Goal

An uploaded .xlsx roster is read and matched to staff IDs and shift codes, with every problem reported by line and column.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | Reading and matching a roster workbook, problems by line and column (in part) | VEIN-046, VEIN-050 |

## Design notes

- New `internal/sheet`, a workbook reader shared with the staff import (keep VEIN-031's bounds).
- `rosterimport.Read(r)`, `File.For(month)`, `Resolve`.
- A cell is read whole, then split on spaces, commas or "/" into at most three codes; a whole-number date cell is read as a staff ID.
- Full steps and verified code: the plan, Task 3.

## Implementation

### Round 1

- **Commits:** `7e3c12c` VEIN-044 feat: read roster workbooks
- **Files:** `internal/sheet/sheet.go`, `sheet_test.go`, `internal/rosterimport/rosterimport.go`, `rosterimport_test.go` (new); `internal/staffimport/staffimport.go` (uses the shared reader)
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (18 packages; staffimport's tests unchanged); coverage `--ticket VEIN-044 --check` PASS (AC-13 220).
- **Plan deviations:** `Resolve` compares unit ids in any case, as `roster.Build` does since VEIN-042; a whole number in column A whose format shows more than digits (a date format) reads as its digits, in the shared reader, while a digits-only format such as `00000` keeps its padding (`TestReadTakesAWholeNumberInColumnAAsItsDigits`); no i18n texts, since the problem codes' texts land with Task 9.
- **Not done:** overlap detection and the API route (VEIN-046), the template (VEIN-047).

## QA

Pending.

## Feedback

None yet.

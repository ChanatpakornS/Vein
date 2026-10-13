---
id: VEIN-044
title: Read roster workbooks
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 3)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-043]
status: done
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

### Round 2

- **Commits:** `978e24a` VEIN-044 fix: read date-formatted IDs as digits only in the roster import, report separator-only cells, and judge shared strings past the template by their text
- **Files:** `internal/sheet/sheet.go`, `sheet_test.go`; `internal/rosterimport/rosterimport.go`, `rosterimport_test.go`; `internal/staffimport/staffimport.go` (doc only)
- **Fixes:** (1) `sheet.Options.NumericIDs`, set only by `rosterimport`, reads a whole number in column A as digits when its format is a date or time format (built-in and custom); `"N"000`, `00000`, `0000-00` read as shown; the staff import reads as before this ticket; docs corrected (`TestReadTakesAWholeNumberInColumnAAsItsDigits`, flag off and on). (2) a cell of separators alone answers `code_unknown` (`TestAC13ResolveReadsSeparatorsAndBlankSpill`). (3) shared-string cells past the kept columns are judged by their text, streamed from `xl/sharedStrings.xml` under the same bounds (`TestReadLooksAtTheTextOfSharedStringsPastTheKeptColumns`).
- **Ride-alongs:** full-width `，` and `／` split codes.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (18 packages, QA's tests included); coverage `--ticket VEIN-044 --check` PASS (AC-13 301).
- **Plan deviations:** with `NumericIDs`, plain amount formats (built-in 2–4, 37–40) also read as digits, as QA's tests expect.
- **Not done:** a repeated code in one cell is not reported: QA's `TestAC13QASplittingCells/AC-13/one code twice` expects `ช/ช` to give two shifts; the in-batch overlap check from VEIN-042 refuses them when the import applies (VEIN-046).

## QA

### Round 1 — FAIL

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1 (rosterimport and staffimport, on QA's tests); coverage `--ticket VEIN-044 --check` FAIL (AC-13 295 pass, 5 fail).
- **Tests added:** commit `b7fcc0b`: `internal/rosterimport/rosterimport_qa_test.go` (`TestAC13QAReadRefusesMalformedAndHostileWorkbooks`, `TestAC13QAThaiCodes`, `TestAC13QASplittingCells`, `TestAC13QADatesOutsideTheMonth`, `TestAC13QAUnknownStaffIDs`, `TestAC13QAStaffIDCellsThatAreNumbersOrDates`); `internal/staffimport/sharedreader_qa_test.go` (`TestAC05QASharedReaderKeepsTheStaffListsErrors`, `TestAC05QASharedReaderKeepsStaffIDsAsExcelShowsThem`).

| AC | Tests | Result |
|---|---|---|
| AC-13 | hostile workbooks (VEIN-031 bounds), Thai codes, dates outside the month, unknown staff IDs | pass |
| AC-13 | `TestAC13QASplittingCells/*` | 16 pass, 2 fail |
| AC-13 | `TestAC13QAStaffIDCellsThatAreNumbersOrDates/*` | 19 pass, 1 fail |
| AC-05 (regression) | `TestAC05QASharedReaderKeepsStaffIDsAsExcelShowsThem/*` | `"N"000` case fails |

- **Blocking:** (1) a cell of separators alone (`/`, ` , / `) gives no shift and no problem; (2) `sheet.Read` swaps the shown text for bare digits for every non-digit format, so 7 formatted `"N"000` reads `7` instead of `N007` in both imports and can match the wrong person; `0000-00` likewise.
- **Line coverage:** rosterimport 98.0%, sheet 80.0%, staffimport 100.0%.
- **Notes:** a header value past column AG is ignored; data past AG is `cell_outside_template`.

## Feedback

### Round 1 — 2026-10-09

- **Decision (orchestrator):** the "whole-number date cell is a staff ID" rule applies to the roster import only, and only to date formats; the staff import reads column A exactly as before this ticket.
- **Blocking:**
  1. `sheet.go` (the `kept.number` swap in `Read`): the digits swap applies to every non-digit format and to the staff import; limit it to date formats behind an `Options` flag only `rosterimport` sets, and correct the `NotAnID` and `staffimport` docs. (QA 2; review)
  2. `rosterimport.go:264-270` `resolveDay`: a cell of separators alone is dropped silently; answer `code_unknown`. (QA 1; review)
  3. `sheet.go:347-353`: `hasValue` reads the raw `<v>`, the shared-string index for `t="s"`, so a space-only shared-string cell past AG rejects the row as `cell_outside_template`; decide on the resolved text. (review)
- **Non-blocking** (ride along): a code repeated in one cell (`ช ช`) gives two identical shifts, report it as a problem; full-width `，` and `／` split cells in the roster import. Left: the shared-strings bound reads the fixed path `xl/sharedStrings.xml` (64 MiB unzip cap still holds); NFC normalisation of Thai codes on both sides (a `shifttype` change).

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (no QA rerun; QA's tests unchanged and now passing): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./internal/sheet/ ./internal/rosterimport/ ./internal/staffimport/` ok, coverage `--ticket VEIN-044 --check` PASS.
- **Blocking:** none. All three round 1 items fixed.
- **Non-blocking** (left): a repeated code in one cell reads as two shifts, refused by `roster.Add`'s in-batch overlap check at apply (VEIN-046 to prove); the fixed shared-strings path; NFC normalisation of Thai codes.

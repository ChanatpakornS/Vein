---
id: VEIN-031
title: Read staff lists from Excel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 4)
acs: [AC-05]
deferred: [AC-05]
depends_on: [VEIN-028]
status: done
---

# VEIN-031 — Read staff lists from Excel

## Goal

`staffimport.Read` and `Resolve` turn an `.xlsx` list into people, or into every problem with its line and column.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-05 | An Excel staff list is read and resolved, or every problem is reported with line and column | VEIN-032 (API), VEIN-038 (screen) |

## Design notes

- excelize v2.11.0 with 64 MiB unzip limits and at most 5,000 rows; a unit by name or by path such as `Medicine / Ward 5`.
- Repeated staff IDs judged with `StaffIDKey`. No database.
- Full steps and verified code: the plan, Task 4.

## Implementation

### Round 1

- **Commits:** `f8dee4f` VEIN-031 feat: read staff lists from Excel
- **Files:** `internal/staffimport/staffimport.go`, `staffimport_test.go` (new); `go.mod`, `go.sum` (excelize v2.11.0)
- **Checks:** red step failed with no non-test Go files; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (16 packages); coverage `--ticket VEIN-031 --check` PASS (AC-05).
- **Plan deviations:** none; rows keyed by `StaffIDKey(CleanStaffID(cell))`; go.mod and go.sum match the plan.
- **Not done:** API (VEIN-032) and screen (VEIN-038).

### Round 2

- **Commits:** `ec8a694` VEIN-031 fix: stream the sheet, keep read causes, match slashed unit names, refuse non-text staff IDs
- **Files:** `internal/staffimport/staffimport.go`, `staffimport_test.go`
- **Fixes:** (1) the first sheet is streamed by an XML reader that keeps columns A–E, refuses past 20,000 lines (`4×MaxRows`) and writes a cut-down sheet back before `GetRows`. (2) a read error partway through returns `ErrUnreadable`. (3) a unit cell is matched as a whole name first, then as a path. (4) causes are wrapped as `read staff list: %w: %w` with `ErrUnreadable` first, without cell text; a workbook with no sheet is unreadable. (5) non-text staff ID cells (long numbers, error values) are reported as `staff_id_invalid` (`Row.StaffIDNotAnID`).
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-031 --check` PASS. QA's tests unchanged and passing.

### Round 3

- **Commits:** `3439c75` VEIN-031 fix: keep cell columns in order, bound cell text, types, styles, XML depth and shared strings
- **Files:** `internal/staffimport/staffimport.go`, `staffimport_test.go`
- **Fixes:** (1) columns must increase strictly within a row (`TestAC05ReadRefusesCellsOutOfColumnOrder`). (2) `<c>` is read by a token loop (`readCell`) with text capped at 4×32,767 bytes, `t` from a fixed set and `s` as 1–9 digits (`TestAC05ReadRefusesCellsExcelCannotHold`). (3) XML depth above 32 is refused (`TestAC05ReadRefusesXMLNestedTooDeep`). (4) `xl/sharedStrings.xml` above 16 MiB is refused before `GetRows` (`TestAC05ReadRefusesHugeSharedStrings`). Errors never carry cell text; unzip limits stay 64 MiB.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; coverage `--ticket VEIN-031 --check` PASS. QA's tests unchanged and passing.
- **Plan deviations:** text in `<f>` and `rPh` is skipped, bounded only by the unzip limit and the depth cap.

## QA

### Round 1 — FAIL

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 1 (only `internal/staffimport`); coverage `--ticket VEIN-031 --check` FAIL (AC-05 fail).
- **Tests added:** commit `33e26f2`, `internal/staffimport/staffimport_qa_test.go` (black-box, real workbooks): `TestAC05QAReadsRealWorkbooks`, `TestAC05QARefusesWhatIsNotAnXlsx`, `TestAC05QARefusesZipBombs`, `TestAC05QABadCharactersInCells`, `TestAC05QAResolvesUnitsTracksAndRanks`, `TestAC05QARepeatedStaffIDs`, `TestAC05QAEveryProblemFromAFile`.

| AC | Tests | Result |
|---|---|---|
| AC-05 | headers in Thai or other case, blank rows with line numbers kept, numeric IDs, formulas, first sheet only, 5,000 rows accepted and 5,001 refused; non-xlsx refused; a large unzip refused; units by Thai name and path, ambiguity, unknowns; repeated IDs by `StaffIDKey(CleanStaffID(cell))`; every problem with line and column | pass |
| AC-05 | `TestAC05QARefusesZipBombs/AC-05/cells in column XFD do not expand reading past the unzip limit` (a 7 KB file makes `Read` allocate 341 MiB: `GetRows` pads every row to column XFD before the row cap) | **fail** |
| AC-05 | `TestAC05QABadCharactersInCells/AC-05/invalid UTF-8 in a cell does not silently drop the rows after it` (rows after the bad cell vanish with no error) | **fail** |
| AC-05 | `TestAC05QAResolvesUnitsTracksAndRanks/AC-05/a unit whose name has a slash` (`ICU/CCU` is always split as a path) | **fail** |

- **Line coverage:** staffimport 97.7%; others unchanged.
- **Notes:** the header row is skipped unchecked (wording may vary, as the story allows); 16+ digit numbers read as `9.00719925474099E+15`; a formula with no saved value reads empty; merged cells report per line; a large sheet is refused after ~5 s.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `staffimport.go:62`: `GetRows` loads and pads the whole sheet before the row cap, so a small hostile file allocates gigabytes. Stream with `f.Rows`, count every row consumed (blank ones too) against a ceiling, stop at the first row past it, and read only the columns used. (QA FAIL; review)
  2. `staffimport.go`: a read error partway through the sheet (invalid UTF-8, bad XML) drops the remaining rows silently. Check the row iterator's error and return `ErrUnreadable`. (QA FAIL)
  3. `staffimport.go:195`: a unit whose name contains "/" (common in Thai wards, "หอผู้ป่วย 5/1") can never be matched. Try the whole cell as a unit name first; fall back to the path only when that finds nothing; document it. (QA FAIL; review)
  4. `staffimport.go:55,60,64`: the cause is discarded, so an I/O error, a password-protected file and a limit hit all read as "not an Excel workbook". Wrap the cause (`%w: %w`) keeping `ErrUnreadable` matchable, without cell text; a workbook with no sheet is `ErrUnreadable`. (review)
  5. Staff ID cells that are not text can import a wrong ID: a 16+ digit number reads as `9.00719925474099E+15`, and an error value like `#N/A` passes `CleanStaffID`. Report both as `staff_id_invalid`, keeping QA's numeric and zero-padded cases passing, and say in the doc that the ID column should be text. (review; QA)
- **Non-blocking** (ride along): state in comments that track names and rank names are unique per organisation and track (so no ambiguity code is needed). Left: header text is not checked, since the story lets wording vary (review asked for it; QA's tests rely on free wording); case-folded or NFC matching of names (QA's tests treat other-case unit names as they are now); the per-row unit scan cost.

### Round 2 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged and passing): `gofmt`, `go vet`, package tests and coverage `--ticket VEIN-031 --check` PASS. Round 1 items 1–5 fixed. A second review of the new streaming reader found ways around its bounds.
- **Blocking:**
  1. Repeated or out-of-order cell refs in a row defeat the A–E cap. Within a row the column must increase strictly (reset per row); otherwise `ErrUnreadable`. (review)
  2. Cell text is unbounded (`DecodeElement` on `<c>`), so one huge cell or `t`/`s` attribute allocates hundreds of MB. Read `<c>` with a manual token loop, cap its text near 4×32,767 bytes (Excel's longest cell), accept `t` only from {"", n, s, str, inlineStr, b, e, d} and `s` only as 1–9 digits. (review)
  3. XML nesting depth is unbounded in the `Token` loop. Cap depth at about 32 and return `ErrUnreadable`. (review)
  4. `xl/sharedStrings.xml` is decoded whole with no size cap. Refuse it above about 16 MiB before `GetRows`. (review)
  - Keep the 64 MiB unzip limits, so QA's `ErrTooManyRows` and `ErrUnreadable` expectations (`staffimport_qa_test.go` 249–319) still hold.
- **Non-blocking** (left): as round 1.

### Round 3 — 2026-10-08

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet` exit 0, `go test -race -count=1 ./internal/staffimport/` ok, coverage `--ticket VEIN-031 --check` PASS (AC-05 pass).
- **Blocking:** none. All four round 2 items fixed.
- **Non-blocking** (left): as round 1; formula and phonetic text are bounded only by the unzip limit and depth cap.

---
id: VEIN-047
title: Download the roster template
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 6)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-046]
status: done
---

# VEIN-047 — Download the roster template

## Goal

A Roster Manager downloads an .xlsx template for a unit and month: one row per active member, and a Codes sheet listing shift codes.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-13 | The template (in part) | VEIN-050 |

## Design notes

- `rosterimport.Template`; GET `…/template` answers `{fileName, file}`, written in `call.after`.
- Former members are not rows, so importing the template removes their untraded shifts; the preview lists those removals first (open question 8).
- Full steps and verified code: the plan, Task 6.

## Implementation

### Round 1

- **Commits:** `2435c95` VEIN-047 feat: download the roster template
- **Files:** `internal/rosterimport/template.go`, `template_test.go` (new); `internal/httpapi/roster_import.go`, `roster_import_test.go`, `routes.go`, `openapi.json`, `vein023_acceptance_test.go`; `web/src/api/schema.ts` (regenerated)
- **Checks:** red step failed on compile as the plan expects; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (19 packages); `pnpm gen:api`, `check:api`, `typecheck`, `test` (291), `format:check` exit 0; coverage `--ticket VEIN-047 --check` PASS (AC-13 408).
- **Round trip:** `TestAC13TheTemplateReadsBackAsItsRoster` (30-, 28- and 31-day months; `00123`, `N002`, `1e5`, `0012-3` read back exactly, as text cells); `TestTheTemplatesStaffIDColumnIsText` (format `@`); `TestAC13TheTemplateComesBackAsTheRoster` over HTTP (an unchanged template previews with no problems or additions; the former member's shift is the only removal, default 8); `TestAC13TheTemplateIsTheRosterManagers` (403, 422, 404, upper-case unit id).
- **Plan deviations:** no org lock, so `authorize(unit)` alone; shifts read before types; a missing type or out-of-month date is a 500; helpers `templateRows`, `unitCodes`; ids in any case; `unicode.IsControl` for file names; the staff ID column has the text format; more fixture members.
- **Not done:** a day holding two shifts where a code contains `/` or `,` cannot round-trip (`code_unknown`); a shift whose type is no longer what `shifttype.Match` picks for its code is removed and re-added; a member who changed track gets `code_unknown`; a unit with no active members gives a header-only template (`import_empty`).

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (19 packages, 0 skipped); coverage `--ticket VEIN-047 --check` PASS (AC-13 444).
- **Tests added:** commit `10a2778`, `internal/httpapi/vein047_acceptance_test.go` over HTTP: `TestAC13QA047WhoMayDownloadTheTemplate`, `TestAC13QA047TheRowsAreTheActiveDirectMembers`, `TestAC13QA047TheCodesSheetListsTheCodesUsableAtTheUnit`, `TestAC13QA047AnUnchangedTemplateRoundTrips` (28 to 31 days; `00123`, `0012-3`, `1E5`, `AB12c`, `007`, `พย001`; Thai codes, two shifts a day; preview 0/0/0/0, apply changes nothing), `TestAC13QA047AnotherOrganisationsDataIsNotInTheTemplate`, `TestAC13QA047TheTemplatesFileName`.

| AC | Tests | Result |
|---|---|---|
| AC-13 (template) | the six tests above and the developer's template tests | pass |

- **Line coverage:** httpapi 87.6%, rosterimport 90.1%.

## Feedback

### Round 1 — 2026-10-09

- **Blocking:** none. The developer's "Not done" gaps either leave the day held (a code with `/` or `,` on a two-shift day; a member who changed track) or show in the preview, which apply must match (a code that now matches another type).
- **Non-blocking** (left; candidates for a later round on this code): text format on the day columns too, so a numeric-looking code typed by hand stays text; refuse a template over `rosterimport.MaxRows` at download; share the upload slot limiter for building large workbooks (measure first); `unitCodes` returns `tree.Contains` errors instead of skipping; file names also drop format characters (bidi), trailing dots and over-long names; an Ends time for a 0 or 24-hour length; split cells on spaces first, then `/` and `,` only for unmatched tokens.

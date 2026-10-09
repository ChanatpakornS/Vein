---
id: VEIN-047
title: Download the roster template
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-09-vein-m1-plan-4-roster.md (Task 6)
acs: [AC-13]
deferred: [AC-13]
depends_on: [VEIN-046]
status: qa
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

Pending.

## Feedback

None yet.

---
id: VEIN-021
title: Bootstrap an organisation from the command line
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 9)
acs: [AC-06, AC-09, AC-50]
deferred: [AC-06, AC-09, AC-50]
depends_on: [VEIN-015, VEIN-020]
status: qa
---

# VEIN-021 — Bootstrap an organisation from the command line

## Goal

`vein-api create-org` creates an organisation, its root unit, one track, its first Org Admin and their one-time code.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-06 | The first Org Admin is assigned at the root | Plan 3 |
| AC-09 | The first person is invited with a one-time code printed only to the terminal | VEIN-026 |
| AC-50 | The five bootstrap events are recorded with the operator as actor | Plan 9 |

## Design notes

- From VEIN-019: `audit.Event` values are flat `map[string]string`; `track.created` joins its rank names into one field instead of the plan's `map[string]any`.
- `cmd/vein-api/createorg.go`: one app-role transaction creates the org, a track, the person and the Org Admin assignment, then invites.
- Flag errors never echo what was typed.
- Full steps and verified code: the plan, Task 9.

## Implementation

### Round 1

- **Commits:** `6f08565` feat(vein-api): create-org creates an organisation and invites its first Org Admin (prefixed `VEIN-021`)
- **Files:** `cmd/vein-api/createorg.go`, `createorg_test.go` (new); `cmd/vein-api/main.go` (`run` dispatches `create-org`)
- **Checks:** red step failed as the plan expects (`undefined: createOrg`); `-run 'CreateOrg|TestRunRefuses|TestTheProcessExits'` exit 0 (AC-09, AC-06, AC-50 subtests and 10 refusal cases; QA's process test unchanged); by hand on the dev database: the first run printed the address, the Org Admin and a one-time code (exit 0), a second run with the same slug was refused (exit 1); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (12 packages).
- **Plan deviations:** `track.created` records `ranks` as one string holding a JSON array of rank names, lowest first (`rankNames`), since names may hold commas or newlines; subtest `AC-50/track.created records its rank names in one flat field`; the blank-name case is written as an escape. Other API changes needed no adaptation.
- **Not done:** test runs leave organisation rows in `vein_test`, as earlier tests do; the rest of AC-06 (Plan 3), AC-09 (VEIN-026) and AC-50 (Plan 9) is deferred.

## QA

Pending.

## Feedback

None yet.

---
id: VEIN-021
title: Bootstrap an organisation from the command line
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 9)
acs: [AC-06, AC-09, AC-50]
deferred: [AC-06, AC-09, AC-50]
depends_on: [VEIN-015, VEIN-020]
status: done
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

### Round 2

- **Commits:** `1877eb4` fix: create-org prints the Org Admin as stored, answers -h with its usage (prefixed `VEIN-021`)
- **Checks:** four new tests failed first for the expected reasons; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0.
- **Feedback addressed:** the success message prints the created person's stored `Name` and `StaffID` (`TestAC09CreateOrgPrintsTheFirstOrgAdminAsStored`, padded flags, sign-in with the printed values); "-slug is already used by another organisation"; `-h`, `-help` and `--help` answer `create-org: usage: …` on stderr with exit 1, stdout empty, no setting read (`TestCreateOrgAnswersHelpWithItsUsage`); a failed print after commit says the code is lost (`TestAC09CreateOrgSaysTheCodeIsLostWhenItCannotPrintIt`); `AC-09/the output never holds the database password or URL`. QA's file: only the two expected strings the wording forces.

## QA

### Round 1 — PASS

- **Commands:** built `vein-api` and ran `create-org` by hand against `vein_test` 17 times (one success, every refusal exit 1 with one stderr line, nothing on stdout); `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (12 packages, 0 skipped); coverage script `--ticket VEIN-021 --check` PASS.
- **By hand:** the success printed the address, the first Org Admin and a code valid 72 hours, and wrote one org, unit, track, rank, person, membership, root Org Admin assignment and credentials row plus five operator events (`org.created`, `track.created`, `person.created`, `role.assigned`, `person.invited`), none holding the code; refusals (no flags, extra argument, pasted URL as a flag, slug or name, blank name, bad staff IDs, empty track, 201-character rank, `-h`, `-name=`, database URL unset, wrong password, superuser, unreachable) never echoed a URL or password; refusals after the first insert left no organisation.
- **Tests added:** commit `0b35bae`, `cmd/vein-api/createorg_qa_acceptance_test.go`: `TestAC09TheCreateOrgProcessPrintsTheCodeOnStdoutOnlyAndExitsZero` (3), `TestAC09TheCreateOrgProcessRefusesWithoutEchoingTheConnectionURL` (6), `TestAC06CreateOrgRollsBackWhenALaterStepRefuses` (4), `TestAC50CreateOrgEventsNameTheOperatorTargetsAndNoBefore`.

| AC | Tests | Result |
|---|---|---|
| AC-06 (first Org Admin at the root) | `TestAC09CreateOrgInvitesItsFirstOrgAdmin/AC-06/*`, `TestAC06CreateOrgRollsBackWhenALaterStepRefuses/*` | pass |
| AC-09 (invited; code printed only to the terminal) | `TestAC09CreateOrgInvitesItsFirstOrgAdmin/AC-09/*`, `TestAC09TheCreateOrgProcess*/*`, `TestCreateOrgRefusesBeforeItCreatesAnything/*` | pass |
| AC-50 (five bootstrap events, operator as actor) | `TestAC09CreateOrgInvitesItsFirstOrgAdmin/AC-50/*`, `TestAC50CreateOrgEventsNameTheOperatorTargetsAndNoBefore` | pass |

- **Line coverage:** cmd/vein-api 95.9%, audit 82.4%, auth 84.8%, db 90.5%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 95.8%, people 95.4%, rbac 83.3%, testdb 74.5%, track 95.2%.
- **Notes:** `-h` gets the usage refusal, not help; a connection failure names the user and database (from `db.OpenApp`), never the password.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `createorg.go:136-137`: the success message prints the raw `-admin-name` and `-admin-staff-id`, not the stored, cleaned values, so a padded staff ID shows the operator a value that differs from the one sign-in matches. Print the created person's `Name` and `StaffID`, with a test. (review)
- **Non-blocking** (ride along): "-slug is already used by another organisation" (`createorg.go:163`); `-h`/`-help` answers with a usage line listing the flags instead of the unknown-flag refusal (`createorg.go:31-47`); a failed print after commit says the one-time code is lost (`createorg.go:139`), since no other invite command exists yet; a success-path assertion that output never holds the database password.

### Round 2 — 2026-10-08

- **Blocking:** none. Focused check by the orchestrator: QA's file changed only in the two expected strings; `gofmt`, `go vet`, `go test -race ./cmd/vein-api/` and the coverage script's full run (`--ticket VEIN-021 --check`, PASS) all clean.

---
id: VEIN-034
title: Store the settings and the LINE channel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 7)
acs: [AC-08]
deferred: [AC-08]
depends_on: [VEIN-033]
status: qa
---

# VEIN-034 — Store the settings and the LINE channel

## Goal

An Org Admin sets the trade cutoff and default language and connects the organisation's LINE channel; LINE linking then uses that channel.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-08 | Settings and the organisation's LINE channel are stored; the secret and token are never answered | VEIN-036, VEIN-040 (screens) |

## Design notes

- Migration 0013 adds orgs columns (24 h, `th`) and `line_channels`; `GET /org` returns `defaultLanguage`; `Deps.NewLINE` builds LINE Login from the organisation's channel, falling back to `VEIN_LINE_CHANNEL_*` (plan D5).
- Secrets stored in plaintext, never returned or audited; encryption at rest is a Plan 6 hosting question.
- Full steps and verified code: the plan, Task 7.

## Implementation

### Round 1

- **Commits:** `d9e3291` VEIN-034 feat: store the settings and the organisation's LINE channel
- **Migration:** `0013_settings.sql`, pin `6232d6f5…15cb` (matches the plan).
- **Files:** `db/migrations/0013_settings.sql`, `org/settings.go`, `line/channel.go`, `httpapi/settings.go` and their tests (new); `db/migration_pins_test.go`, `httpapi/api.go` (`Deps.NewLINE`), `line.go`, `routes.go`, `errors.go`, `openapi.json`, `vein023_acceptance_test.go` (AC-58 targets), `cmd/vein-api/serve_api_test.go` (`defaultLanguage` in `GET /org`); `src/web/src/api/schema.ts`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api`, `typecheck`, `test` (77) pass; coverage `--ticket VEIN-034 --check` PASS (AC-08).
- **Plan deviations:** connecting the same LINE channel again writes and records nothing; replacing a channel records the old channel ID in `Before` (never the secret or token); extra tests `TestAC08ReconnectingLINEAuditsOnlyAChange`, `TestAC08UnchangedSettingsAreNotAudited`; tenant guard finds the new table from the catalog.
- **Not done:** encryption at rest for the LINE secret and token (Plan 6, per the product defaults); screens are VEIN-036 and VEIN-040.

## QA

Pending.

## Feedback

None yet.

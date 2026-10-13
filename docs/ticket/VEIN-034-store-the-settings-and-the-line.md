---
id: VEIN-034
title: Store the settings and the LINE channel
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-08-vein-m1-plan-3-admin-setup.md (Task 7)
acs: [AC-08]
deferred: [AC-08]
depends_on: [VEIN-033]
status: done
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

### Round 2

- **Commits:** `92b22f4` VEIN-034 fix: clear LINE links on a change of login channel, lock the organisation for settings writes, keep database detail and callback failures out of answers
- **Files:** `httpapi/settings.go`, `line.go`, `api.go`, `settings_links_test.go` (new); `line/channel.go`, `store.go`, `channel_test.go`, `channel_internal_test.go` (new); `org/settings.go`, `settings_test.go`. Migration 0013 and its pin unchanged.
- **Fixes:** `line.ClearLinks` deletes the organisation's links when the login channel ID in use changes, and the event records `linksCleared` when any were cleared (`TestAC08AChangeOfLoginChannelClearsTheLinks`, `TestAC08TheServersOwnChannelIDKeepsTheLinks`); `org.LockSettings` locks the organisation's row before settings and channel writes read, and disconnect deletes with `RETURNING` (`TestAC08ConcurrentSettingsChangesAuditInOrder`). Ride-alongs: `credentialsChanged` for the same channel ID; `SaveChannel` keeps database detail out (`TestAC08SaveChannelKeepsTheDatabasesDetailOut`); a provider error on the callback redirects to the failed page; a failed code exchange logs `channelChanged`.
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0; `pnpm check:api` pass; coverage `--ticket VEIN-034 --check` PASS (AC-08 218 tests). QA's tests unchanged.
- **Plan deviations:** `linksCleared` is recorded only when above 0, and `credentialsChanged` only when the ID is unchanged, as QA's tests expect one `After` key on connect and replace.

## QA

### Round 1 — PASS

- **Commands:** `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (15 packages, 0 skipped); coverage `--ticket VEIN-034 --check` PASS (AC-08 196 tests).
- **Tests added:** commit `ffd1ef7`: `internal/db/testdata/migration0013_cases.sql`, `migration0013_qa_acceptance_test.go` (`TestAC08AC58Migration0013Cases`, the sql-tester's 28 cases); `internal/httpapi/vein034_acceptance_test.go`: `TestAC08WhoMayManageTheSettings`, `TestAC08TheTradeCutoffAndTheDefaultLanguage`, `TestAC08ConnectingLINENeverAnswersTheSecretOrToken`, `TestAC08LINEChannelValidation`, `TestAC08LINENoOpsAreNotAudited`, `TestAC08LinkingUsesTheOrganisationsChannelWithTheEnvFallback`, `TestAC08LinkingWithoutAServerChannel`, `TestAC58SettingsAndLINEChannelAreTheOrganisationsOwn`.

| AC | Tests | Result |
|---|---|---|
| AC-08 | migration cases, who may manage settings, cutoff and language, secret never answered/audited/logged, channel validation, no-op audits, the organisation's channel with the env fallback | pass |
| AC-58 | migration RLS and privilege cases, settings and channel per organisation | pass |

- **Line coverage:** httpapi 88.7%, line 80.7%, org 94.6%; others unchanged.
- **Notes:** a channel change while someone is partway through linking sends them to the failed page; secrets are plaintext as the product default says; an Org Admin below the root is refused settings.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:**
  1. `settings.go:129,161,179`: existing LINE links survive a change of login channel, so an organisation can hold user IDs from another provider and later pushes reach no one. When the login channel ID changes (a stored channel replacing the environment one, a different ID, or a disconnect), delete the organisation's `line_links` in the same transaction and record the count (`linksCleared`) in the event's `After`. A new secret or token for the same ID keeps the links. (review; default 6 in `docs/raw/2026-10-08-plan-3-open-questions-defaults.md`)
  2. `settings.go:82,118-133,154,161`: settings and channel writes read their before-values without a lock, so concurrent writes record a wrong `Before`, skip an audit or audit a disconnect twice. Lock the organisation's row (`SELECT … FROM orgs WHERE id = current_org_id() FOR UPDATE`) before reading, and make disconnect `DELETE … RETURNING login_channel_id`, recording nothing when no row went. (review)
- **Non-blocking** (ride along): record which credentials changed (`credentialsChanged`, names only) when the secret or token is replaced; `SaveChannel` maps a check violation to `ErrInvalidChannel` and wraps other database errors without their detail, so a failing row never reaches the log (`line/channel.go:62`); a database error resolving the provider on the callback logs and redirects to the failed page (`line.go:63`); when the code exchange fails, log whether the channel changed since the link started. Left: binding a link request to its channel (needs a column; it fails safe); an Org Admin below the root is refused settings (settings belong to the whole organisation).

### Round 2 — 2026-10-09

- **Checked by the orchestrator** (QA's tests unchanged): `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1` on httpapi, line, org and db ok, coverage `--ticket VEIN-034 --check` PASS (AC-08 pass).
- **Blocking:** none.
- **Non-blocking** (left): binding a link request to its channel (needs a column; `channelChanged` logs `unknown` on the server's channel); an Org Admin below the root is refused settings.


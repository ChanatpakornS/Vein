---
id: VEIN-024
title: Link LINE with explicit consent
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 12)
acs: [AC-09, AC-50]
deferred: [AC-09, AC-50]
depends_on: [VEIN-023]
status: qa
---

# VEIN-024 — Link LINE with explicit consent

## Goal

After setting a password, a person can link LINE only by consenting; the link and the consent time are stored and audited.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | LINE linking needs explicit consent, is bound to the session, single use and short-lived, and is skippable; tested against a fake provider and a recorded LINE server | VEIN-026 |
| AC-50 | The link and its consent time are audited | Plan 9 |

## Design notes

- `0010_line.sql` (`line_link_requests`, `line_links`), `internal/line` (`Provider`, LINE Login v2.1 client), `internal/httpapi/line.go`.
- Channel from `VEIN_LINE_CHANNEL_ID`/`VEIN_LINE_CHANNEL_SECRET`; without them linking answers 503 `line_unavailable`. A live LINE check is a Plan 6 pilot task.
- Full steps and verified code: the plan, Task 12.

## Implementation

### Round 1

- **Commits:** `d9315b5` VEIN-024 feat(line): link LINE with explicit consent through LINE Login
- **Files:** new `internal/db/migrations/0010_line.sql`, `internal/line/login.go`, `store.go`, `login_test.go`, `store_test.go`, `internal/httpapi/line.go`, `line_test.go`; changed `internal/db/migration_pins_test.go`, `internal/httpapi/api.go`, `routes.go`, `errors.go`, `openapi.json`, `fixture_test.go`, `cmd/vein-api/main.go`, `serve_api_test.go`
- **Checks:** red steps failed as expected; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 (13 packages); coverage `--ticket VEIN-024 --check` PASS (AC-09 pass, AC-50 partial as deferred).
- **Plan deviations:** `0010_line.sql` is the plan's file, pin `67ed21db…bc84` added; both tables are ordinary tenant tables, so no guard list changed; `POST /line/link` uses `bodyOf[startLinkBody]` and lists 400 and 413; `Session` gains a required `lineLinked`; audit `After` is `{"consentedAt": …}`, and no event carries the LINE user ID; the three LINE routes are `member`; `serverDeps` trims both LINE variables and refuses a half-set pair without printing values; `TestAC09ServerDepsReadsTheLINEChannel` renamed for the coverage script.
- **Not done:** the LINE client is tested against a local server built from LINE's documents; the live check is the Plan 6 pilot. `line.linked`/`line.unlinked` have no scope unit (Plan 9 read side).

## QA

Pending.

## Feedback

None yet.

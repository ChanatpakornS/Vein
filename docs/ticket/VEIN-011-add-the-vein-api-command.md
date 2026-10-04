---
id: VEIN-011
title: Add the vein-api command
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 11)
acs: []
deferred: []
depends_on: [VEIN-001, VEIN-005]
status: qa
---

# VEIN-011 — Add the vein-api command

## Goal

`vein-api` serves as `vein_app` from `VEIN_DATABASE_URL` on `VEIN_ADDR` and shuts down cleanly on SIGTERM; `vein-api migrate` applies migrations as the owner from `VEIN_MIGRATE_URL`.

## Acceptance criteria in scope

None — enabler for VEIN-012.

## Design notes

`cmd/vein-api/main.go`, wiring only, no test files; the smoke test proves it. Enabler for VEIN-012 and Plan 2's endpoints.

## Implementation

### Round 1

- **Commits:** `2fafa48` VEIN-011 feat(server): add vein-api serve and migrate commands
- **Files:** `cmd/vein-api/main.go`, `cmd/vein-api/main_test.go`
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (cmd/vein-api 77.6%); `-race -count=5 ./cmd/vein-api/` exit 0; coverage script PASS (no ACs, enabler); no scratch databases left behind
- **Smoke test (built binary, `VEIN_ADDR=127.0.0.1:18080`, `vein` database):** `migrated`, `{"status":"ok"}`, `serve exit=0`, `vein-api: unknown command "bogus"`, `exit=1`. Also: the owner as `VEIN_DATABASE_URL` is refused (`open app database: role "vein" is a superuser: database role bypasses row-level security`, exit 1); SIGINT exits 0; `migrate now` is refused; a port in use exits 1; a wrong password names only the user and database; one SIGTERM waits for an open request, a second kills at once (exit 143).
- **Mutations caught** (`go test -overlay`): `db.Open` instead of `db.OpenApp`; no `stop()` after the first signal; `ErrServerClosed` reported as a failure; extra `migrate` arguments ignored; `migrate` falling back to `VEIN_DATABASE_URL`; returning without shutdown; the URL wrapped into an error; a default port other than 8080.
- **Plan deviations:**
  1. Serving uses `db.OpenApp`; tests prove it refuses the owner (`ErrRoleBypassesRLS`) and an unmigrated scratch database (`ErrNotMigrated`) before listening.
  2. `run(ctx, args, getenv)` takes its inputs; `main` wires signals, `os.Args[1:]` and `os.Getenv`, and exits 1 on error.
  3. Unknown commands and extra arguments after `migrate` are refused before any setting is read.
  4. `notifyContext()` calls `stop` once the first signal arrives (`context.AfterFunc`), so a second signal kills the process.
  5. `serve` binds with `net.Listen` first, so a listen error returns at once; on cancel it shuts down within 10s, then `Close`s and returns `shutdown: …`; `http.ErrServerClosed` counts as success.
  6. A private `ready func(addr string)` seam reports the bound address to tests (`run` passes nil).
  7. `main_test.go` exists (the plan said none) and uses `TestMain` to re-run the test binary as a child for the real-signal test.
- **Not done:** no test for Serve failing on its own or for the shutdown timeout running out (each needs another seam); `main()` is proved only by the smoke test.

## QA

Pending.

## Feedback

None yet.

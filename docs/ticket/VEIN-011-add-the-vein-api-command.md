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

### Round 2

- **Commits:** `4ec7c25` VEIN-011 fix: test the shutdown timeout through serveOn, bound the serve tests, and wait for serve in cleanup
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (cmd/vein-api 100.0%); `-race -count=10 ./cmd/vein-api/` exit 0; coverage script PASS (no ACs); no `vein_scratch_%` database left
- **Feedback addressed:**
  1. `serveOn(ctx, ln, h, timeout)` holds the server/select/Shutdown/Close half of `serve`. `TestServeOnAnswersARequestInFlightBeforeItReturns` blocks a handler across the cancel and gets 200. `TestServeOnClosesARequestThatOutlastsTheTimeout` uses a 50ms timeout and returns an error wrapping `context.DeadlineExceeded` with the connection closed. Mutants caught: `Close` instead of `Shutdown`, no timeout, the const instead of the parameter, no `Close` after the timeout.
  2. Serve calls of `run` that must return on their own go through `runBounded` (15s).
  3. `listenAddr(getenv)` with `defaultAddr = ":8080"`, tested directly; the test binding the real 8080 is deleted.
  4. `startServe` and `startServeOn` cleanups cancel, then wait up to 30s for a `finished` channel; they never drain the result.
  5. `notifyContext` owns a buffered signal channel; `stop` calls `signal.Stop` before `cancel`, runs on the first signal or when the context ends, and is safe to repeat. The second-signal test sends exactly one second signal; it failed against round 1's code.
  6. Scratch databases are named `vein_scratch_<unix>_<hex>`, and those over an hour old are dropped at creation by a pure, tested filter that never selects `vein`, `vein_test` or `internal/db`'s scratch names.
- **Plan deviations:** `TestServeOnReturnsWhenItsListenerFails` covers Serve failing on its own (round 1 "not done").
- **Not done:** `serve` using raw `VEIN_ADDR` instead of `listenAddr` is no longer caught (only `listenAddr` is tested); "cancel before `signal.Stop`" is caught only probabilistically (a race window); the deferred argument-echo item is untouched.

### Round 3

- **Commits:** `2bc3aaf` VEIN-011 fix: close accepted connections on every serveOn path, keep the scratch cleanup to past-dated databases it owns, and pin the signal release order
- **Checks:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (cmd/vein-api 100.0%); `-race -count=10 ./cmd/vein-api/` exit 0; new and changed tests plus QA's `:8080` test `-race -count=100` exit 0; coverage script PASS (no ACs); no `vein_scratch_%` database left
- **Feedback addressed:**
  1. `serveOn` defers `srv.Close()` once at the top; the timeout path still returns `shutdown: %w` wrapping `context.DeadlineExceeded`. `TestServeOnClosesTheConnectionsItAcceptedWhenItsListenerFails` hands over one real connection then fails `Accept`: `serveOn` returns the accept error, the client reads EOF with no bytes, and the handler's request context is cancelled. It failed against the round 2 code and with the defer removed.
  2. `staleScratchDatabases` compares Unix seconds as integers against the cutoff and skips future-dated names; the table adds the MaxInt64 name, a name one minute ahead and one exactly an hour old (all kept); the candidate query is restricted to databases the admin role owns (`datdba`), proved by `TestDroppingStaleScratchDatabasesSparesThoseAnotherRoleOwns`.
  3. `notifyContextWith(sigc, release)` runs `release(sigc)` before `cancel()`; `TestNotifyContextReleasesTheSignalsWhileItsContextIsLive` (stop called; the first signal) checks the context is still live inside `release`, without real signals. The swapped-order mutant failed 50 of 50 runs of each subtest.
  4. `serve` listens through `net.ListenConfig.Listen(ctx, …)`; QA's `:8080` test passes unchanged.
- **Plan deviations:** `notifyContextWith` also takes the signal channel; `expectClosedWithoutResponse` is shared by the timeout and handover tests.
- **Not done:** the explicit future-date skip is redundant with the cutoff comparison (kept for intent); a killed run of the `datdba` test leaves its `vein_app`-owned database, which the cleanup now deliberately skips; passing `context.Background()` to `Listen` would go unnoticed; the deferred argument-echo item is untouched.

## QA

### Round 1 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (2398 passed, 0 skipped, 0 failed); `-race -count=5 ./cmd/vein-api/` exit 0; new tests `-count=100` and the package `-count=20` alongside the internal suite exit 0; coverage script exit 0; plan Step 2 smoke test printed every expected line
- **Tests added:** commit `06cf8d8`, `cmd/vein-api/main_acceptance_test.go`: `TestServeAnswersARequestInFlightBeforeItReturns`; `TestServeRefusesTheConnectionBeforeItBindsTheAddress` (owner superuser; app role on an unmigrated database); `TestTheProcessServesUntilASignalThenExitsZero` (SIGTERM, SIGINT); `TestTheMigrateProcessMigratesAsTheSchemaOwnerThenExitsZero`; `TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses` (5 cases); `TestMain` gains a switch that runs the real `main()` in a child process.
- **Mutants (`go test -overlay`):** the developer's tests missed six of 20: `srv.Close` instead of `Shutdown`, listening before the role check, `main` ignoring signals, `main` exiting 0 on an error, no shutdown timeout, `Shutdown` on the cancelled context. QA's tests catch all but the shutdown timeout (M18), plus a new one (pool closed before shutdown).

| Goal behaviour | Result |
|---|---|
| Serves as `vein_app` from `VEIN_DATABASE_URL` on `VEIN_ADDR` (`pg_stat_activity` shows `vein_app`) | pass |
| Default `:8080` | pass |
| Refuses the owner and an unmigrated database before it listens (also with `VEIN_ADDR=bogus`) | pass |
| Shuts down cleanly on SIGTERM and SIGINT, answering requests in flight | pass |
| A second signal kills the process | pass |
| A port in use exits non-zero | pass |
| Unknown or extra arguments refused (`bogus`, `serve`, `--help`, `migrate now`) | pass |
| `migrate` runs as the owner from `VEIN_MIGRATE_URL`, and again idempotently | pass |
| No connection URL or password in errors or logs | pass |
| AC-58 tenant guarantees (401 tests) | pass |

- **Coverage check:** PASS (no ACs). **Line coverage:** cmd/vein-api 93.1% (was 77.6%), db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.
- **Notes:** the 10s shutdown limit is untested (M18); a request whose headers finish after shutdown starts is closed without a response (standard `net/http` behaviour); each process test takes about 1s (race runtime exit delay).

### Round 2 — PASS

- **Commands:** `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 -cover ./...` exit 0 (2411 passed, 0 skipped, 0 failed); `-race -count=10 ./cmd/vein-api/` exit 0, also alongside `-count=2 ./internal/...`; new and edited tests `-count=100` exit 0; coverage script exit 0; plan Step 2 smoke test printed every expected line
- **Tests added:** commit `da44460`: `TestServeListensOnPort8080WhenVEIN_ADDRIsUnset` (`default_addr_acceptance_test.go`) proves `serve` uses the `:8080` default without binding it: when `serve` reads `VEIN_ADDR`, the test lowers the soft open-file limit to 0, the listen fails with EMFILE before binding, and the error's address is asserted to be `:8080`; the limit is restored when `serve` returns. In `main_acceptance_test.go`, the in-flight test and `waitServing` reuse `get` and the package `answer` and `signals` (shadowing removed), and the 100ms wait after `waitUntilRefused` is a non-blocking peek (review round 2 findings 4 and 5).
- **Mutants:** all 20 round 1 mutants and M20 caught, including M18 (no shutdown timeout); `serve` reading raw `VEIN_ADDR` is now caught. "Cancel before `signal.Stop`" caught in 8 of 20 runs (QA counts it a residual risk; the second-signal behaviour itself is proved deterministically). Not Goal behaviours: `serve` passing 1h instead of `shutdownTimeout`; `return nil` instead of `serveResult(<-served)`.
- **Scratch databases:** with decoys planted, only the two names over an hour old were dropped; `vein`, `vein_test`, an `internal/db`-style name, a fresh name and two malformed names were kept; nothing left after every run.
- **Coverage check:** PASS (no ACs). **Line coverage:** cmd/vein-api 100.0%, db 88.6%, eligibility 96.1%, httpapi 100.0%, names 100.0%, org 97.6%, people 95.4%, testdb 73.8%, track 95.2%.

## Feedback

### Round 1 — 2026-10-04

- **Blocking:**
  1. `main.go:136-141`: the `Shutdown`-timeout fallback never runs in a test (QA's M18 survives); `shutdownTimeout` is a const and the handler fixed. Move the server/select/Shutdown half of `serve` into a function taking the listener, handler and timeout, and test a never-returning handler with a short timeout (returns an error wrapping `context.DeadlineExceeded`). QA's in-flight test now covers the `Close`-instead-of-`Shutdown` half. (review; QA)
  2. `main_test.go:126`: `run` is called for `serve` with `context.Background()`, so a URL that unexpectedly works hangs the test until the `go test` timeout. Bound the context. (review)
  3. `main_test.go:229`: the default-port test binds the real `:8080` alongside other packages' tests and passes with only a log line when the port is busy. Hoist the default into a pure `listenAddr(getenv)` and test that. (review)
  4. `main_test.go:439`: `startServe`'s cleanup cancels but does not wait for `serve`, so after a failure the server and its pool run on into the next test. Wait for it, bounded. (review)
- **Non-blocking:**
  - `main.go:53`: `NotifyContext` cancels before `AfterFunc` runs `stop`, so a second signal in that window can be dropped; restore default handling before cancelling. (ride along)
  - `main_test.go:502`: scratch databases are dropped only in `t.Cleanup`, so a killed run leaves them; timestamp the names and drop stale ones. (ride along)
  - `main.go:70`: `unexpected argument %q after migrate` echoes the raw argument, which could print a pasted URL's password to logs. Deferred: QA's `TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses` pins the message, and the URL is already in argv; recorded for the story review.

### Round 2 — 2026-10-04

- **Blocking:** all round 1 items confirmed fixed; three new findings:
  1. `main.go:155-157`: when `Serve` fails before the context ends, `serveOn` returns without closing the connections it accepted, so their handlers run on and `serve`'s deferred `pool.Close()` waits for them. Defer `srv.Close()` once at the top (harmless after a clean `Shutdown`), drop the explicit `Close`, and test a listener that hands over one real connection and then fails `Accept`: the client sees EOF once `serveOn` returns. (review; correctness)
  2. `main_test.go:924`: a scratch name with a timestamp near MaxInt64 overflows `time.Unix` and reads as stale, so it would be dropped with `FORCE`. Compare Unix seconds as integers, skip names dated in the future, add `vein_scratch_9223372036854775807_0123456789ab` to the filter's table, and restrict candidates to databases the admin role owns (`datdba`). (review; dropping data it does not own)
  3. `main.go:61-66`: no test fixes that `signal.Stop` runs before `cancel`; the swapped-order mutant passes most runs. Make the release step a parameter (`notifyContextWith(release func(chan<- os.Signal))`) and test that it runs while the context is still live. (review; test passing for the wrong reason)
- **Fixed by QA in the same round** (`da44460`): duplication and shadowing in `main_acceptance_test.go`; the 100ms sleep replaced by a non-blocking peek.
- **Non-blocking** (ride along in round 3): `main.go:131`: `net.Listen` ignores `ctx`; use `net.ListenConfig.Listen(ctx, …)` as `go-standards` asks.
- **To check in round 3:** QA's `TestServeListensOnPort8080WhenVEIN_ADDRIsUnset` lowers the process-wide open-file limit while `serve` runs; the package runs no parallel tests and the limit is restored, but the review should confirm nothing else in the process can be starved in that window.

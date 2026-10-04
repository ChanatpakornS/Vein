---
id: VEIN-012
title: Write the server README and verify the plan
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-1-foundation.md (Task 12)
acs: []
deferred: []
depends_on: [VEIN-001, VEIN-002, VEIN-003, VEIN-004, VEIN-005, VEIN-006, VEIN-007, VEIN-008, VEIN-009, VEIN-010, VEIN-011]
status: qa
---

# VEIN-012 — Write the server README and verify the plan

## Goal

`src/server/README.md` documents running with or without Docker, the layout and the tenancy rules; the suite passes with `-race` from a cold `vein_test`, and `ac_coverage.py --plan ... --check` passes.

## Acceptance criteria in scope

None — enabler for the rest of Plan 1.

## Design notes

Enabler that closes Plan 1. The coverage step reads these ticket files' `acs` and `deferred`.

## Implementation

### Round 1

- **Commits:** `58d2bc7` VEIN-012 docs(server): add README with run instructions and tenancy rules
- **Files:** `src/server/README.md` (no Go file changed)
- **Checks:** `vein_test` dropped and recreated empty; `gofmt -l .` empty; `go vet ./...` exit 0; `go test -race -count=1 ./...` exit 0 with nine packages `ok` (cmd/vein-api, db, eligibility, httpapi, names, org, people, testdb, track); `ac_coverage.py --run --plan … --check` exit 0: AC-23 and AC-24 `pass`, AC-01, AC-02, AC-03, AC-05, AC-22 and AC-58 `partial`, `Summary: pass 2 · partial 6 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, `Check: PASS`
- **README checked on throwaway clusters:** the no-Docker command block ran as written (port changed) as a non-root user and gave the expected roles, UTF8 databases and scram-sha-256 auth; the full suite passed against it through `VEIN_TEST_ADMIN_URL` and `VEIN_TEST_APP_URL`; `vein-api` refusals, `migrate`, default `:8080` and SIGTERM behaved as documented; the already-running-server alternative also worked. Both clusters removed; `vein` untouched. Docker not verified (no daemon; `docker compose config -q` exit 0).
- **Plan deviations:**
  1. The rule that `.sql` files follow the README's tenancy rules is in the roadmap (lines 80–82), not `AGENTS.md`.
  2. The guard has two allowlists, `nonTenantTables` and `reviewedRelations`; the README names both and says what the guard checks (row-level security, the exact policy, no TRUNCATE/REFERENCES/TRIGGER for `vein_app`, no SECURITY DEFINER function, reviewed views with `security_invoker`) and what rests on review (composite keys, the `org_id` default, constraint names).
  3. Row-level security is enabled, not forced. `orgs` keys on `id`; the `org_id → orgs` foreign key is not composite and is named only where a store reads it, so the README requires every other foreign key composite and named, and every constraint a store reads named.
  4. Added: UTF8 databases are required (`chr(5760)` fails under SQL_ASCII); the test admin must be a superuser (the guard test creates a foreign data wrapper); test URLs must be `postgres://` URLs with a user.
  5. Command blocks carry no comments (macOS zsh may not treat `#` as a comment interactively; unverified), and `curl` moved to prose, since after a foreground server in one block it would never run.
- **Plan discrepancies found (plan not edited):** Task 12 Step 2 expects `[no test files]` for `cmd/vein-api` and `testdb`, but nine packages report `ok` (and `names` is missing from its list); "`serve` (default)" suggests a `serve` command that is refused; the File structure table lacks `names.go`, `ids.go`, `savepoint.go`, `assert.go` and `OpenApp`; the Tech Stack omits `toolchain go1.25.14`; the Spec coverage AC-58 "Remaining" omits VEIN-013.
- **Not done:** none.

## QA

Pending.

## Feedback

None yet.

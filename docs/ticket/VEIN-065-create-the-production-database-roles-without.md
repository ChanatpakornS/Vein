---
id: VEIN-065
title: Create the production database roles without a superuser
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 2)
acs: [AC-58]
deferred: []
depends_on: [VEIN-064]
status: qa
---

# VEIN-065 — Create the production database roles without a superuser

## Goal

Migrations and the application roles work under a non-superuser owner, as a managed database requires. The tests also prove AC-58 for these roles.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-58 | See the plan, Task 2 | — |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 2.

## Implementation

### Round 1

The production roles script is in place. Its test shows that migrations run under an owner who is not a superuser, and it proves AC-58 for these roles. Every check passed and the commit is made. Nothing was pushed.

**Commits:** `a16bd7d` VEIN-065 feat: create the production database roles without a superuser

**Files:**
- /home/user/Vein/src/deploy/sql/roles.sql (new)
- /home/user/Vein/src/deploy/README.md (new, "Database roles" section)
- /home/user/Vein/src/server/cmd/vein-api/pgtools_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/roles_test.go (new)
- /home/user/Vein/README.md (the `src/` row now points at `src/deploy/README.md`)
- /home/user/Vein/src/server/README.md (new paragraph on `VEIN_PG_BIN` and `VEIN_TEST_REQUIRE_PG_TOOLS`)

**Checks** (all run from `src/server` except the last):
- Red step: `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api -run TestAC58TheProductionRoles` → exit 1. It failed for the expected reason: psql could not find `roles.sql`. After the script was added it passed, exit 0, with all 4 AC-58 subtests passing.
- `gofmt -l .` → exit 0, printed nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok. It was run without the test cache, so every result comes from this round.
- Leftovers: no role or database named `vein_scratch_%` remained on 127.0.0.1:55432 after the runs.
- `python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-065 --check` → exit 0. AC-58 is pass (1935 tests) and the check printed PASS.
- shellcheck: not run, because no script was added.

**Plan deviations:** None. I applied the plan's code as written. VEIN-064 round 2 changed `main.go`'s fatal-error path, but it did not conflict: `run`, `runBounded`, `envOf` and `parseURL` still have the signatures the plan uses. No migration was needed, since the existing migrations already run under the non-superuser owner, so `migration_pins_test.go` is unchanged. The tests used psql 16.15 from PATH against server 16.15.

**Not done:** None.


## QA

Pending.

## Feedback

None yet.

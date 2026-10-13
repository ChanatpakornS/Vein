---
id: VEIN-069
title: Run every check on every push
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 6)
acs: []
deferred: []
depends_on: [VEIN-068]
status: qa
---

# VEIN-069 — Run every check on every push

## Goal

CI runs every check on every push and builds the release that VEIN-072 installs.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| — | Enabler; no AC of its own | — |

## Design notes

- Needs a user answer: answered. csap approved the four GitHub Actions and the PostgreSQL apt repository on 2026-10-13 (plan questions 6, 7).
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size S. The full steps and verified code are in the plan, Task 6.

## Implementation

### Round 1

I added the CI workflow and committed it. Every check it calls passes when run by hand here. The workflow itself has not run on GitHub yet; that part is listed at the end.

**Commits:** `d0119fc` VEIN-069 feat: ci: run every check on every push

**Files:**
- /home/user/Vein/.github/workflows/ci.yml (new)
- /home/user/Vein/.gitignore (`/test-results/`)
- /home/user/Vein/README.md (a `.github/workflows/` row)
- /home/user/Vein/src/deploy/README.md (a new `## CI` section after Release, and a note in Release about the `vein-release` artifact)

**Checks** (all run in this round, with PostgreSQL 16.15 on 127.0.0.1:55432 and 4 CPUs, the same count as the runner):
- `cd src/server && gofmt -l .` → no output
- `go vet ./...` → exit 0
- `VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -json ./... > test-results/go.json`, the CI step's exact command → exit 0. Every package passes except `internal/line/linetest`, which has no tests. I ran the CI's jq failure printer on hand-made JSON with one failed test and one failed package; it printed exactly those two outputs.
- After the README edits, `gofmt -l .` / `go vet ./...` / `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0. An earlier run failed `TestAC60QATheRunbookHoldsNoSecret` because my CI section held "127.0.0.1"; I changed it to "port 55432". I did not touch the test.
- `cd src/web && pnpm install --frozen-lockfile && pnpm format:check && pnpm lint && pnpm typecheck && pnpm check:api && pnpm test:json && pnpm build` → exit 0, with 898 vitest tests passing and 0 failing.
- `PLAYWRIGHT_BROWSERS_PATH=/opt/pw-browsers pnpm test:e2e` → 46 passed. I did not run `playwright install`.
- `ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --results test-results/go.json, vitest.json, playwright.json --check`, run with `--ticket` for each of the 112 done tickets (the CI loop) → exit 0, `Check: PASS`, pass 62 of 62.
- `src/deploy/build-release.sh arm64` then `amd64` → exit 0. The workflow's upload glob `dist/vein-*.tar.gz*` matches all four files, and `sha256sum -c` → OK. I deleted `dist/` afterwards.
- YAML parses with PyYAML 6.0.1: two jobs, `check` and `release`, using only the four approved actions.
- I confirmed with `git ls-remote` that each pinned SHA is the commit of its approved tag: checkout v7.0.1 `3d3c42e5…`, setup-go v7.0.0 `b7ad1dad…`, setup-node v7.1.0 `949feb24…`, upload-artifact v7.0.2 `cf430e03…`. Each action's `action.yml` at that SHA accepts the inputs the workflow uses, and setup-go at that SHA reads `go.mod`'s `toolchain` line, so CI uses go1.25.14.
- Not run: actionlint, which is not installed here.

**Plan deviations:**
- `go test` now has `-count=1`, to match the command contributors run today. The web checks run in the order you gave (`check:api` before `test:json` and `build`); the plan had `check:api` last. Order does not change the result.
- Plan 6 expected a max_connections setting might be needed for the database. While the full suite ran I sampled connections every half second: the peak was 18, against PostgreSQL 17's default of 100. So the CI database is the unchanged `compose.yaml` server (postgres:17, port 55432, users and test database from `dev/initdb`, which is what `testdb` expects).
- Node is `'22'`, which meets `engines >=22.13.0`; pnpm 10.28.0 comes from `packageManager` through corepack.
- The plan put the CI section at the end of `src/deploy/README.md`. The README has grown since, so it now sits after Release. The text avoids naming a bare `package.json` or `go.mod` in backticks, because `TestTheRunbookNamesOnlyFilesThatExist` would treat those as files in src/deploy, and it avoids the IP address.
- The plan adds no Go test that checks the workflow, so I wrote none.
- I added no other action and no package.

**Not done:**
- Some runbook text in `src/deploy/README.md` is now out of date, and I left it as it is. The "Before go live" bullet `**CI**` (open questions 6 and 7) still says "recommended approving… CI (VEIN-069) is not built yet", and the decision "The release, by hand (VEIN-069 not built)" also predates CI. QA tests pin parts of this text (deploy_test.go:396, :449; vein072_qa_acceptance_test.go:607), and it belongs to the go-live runbook, so changing it is a follow-up for the orchestrator or QA.

**What can only be checked once the workflow runs on GitHub:**
- That the workflow triggers on push and the concurrency setting cancels an older run on the same branch.
- That `docker compose up -d --wait` brings up postgres:17 on the ubuntu-24.04 runner. Here it was a local PostgreSQL 16, not Docker.
- That the PostgreSQL apt repository script and `postgresql-client-17` install, and that `/usr/lib/postgresql/17/bin` holds psql, pg_dump and pg_restore. With `VEIN_TEST_REQUIRE_PG_TOOLS=1`, the tests that need them fail rather than skip, so they will run against the 17 server.
- That the Go suite passes under `-race` against PostgreSQL 17. Locally it ran against 16.
- `corepack enable` on the runner's Node 22, and that `playwright install --with-deps chromium` succeeds there.
- That the `release` job runs only on `main`, gets the tags from `fetch-depth: 0`, and uploads `vein-release` with 90-day retention.
- That the job finishes inside its 30- and 20-minute timeouts.
- actionlint's verdict.

None of this touched an account, a secret or a deploy, and nothing was pushed.


## QA

Pending.

## Feedback

None yet.

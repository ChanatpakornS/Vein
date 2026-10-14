---
id: VEIN-069
title: Run every check on every push
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 6)
acs: []
deferred: []
depends_on: [VEIN-068]
status: done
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


### Round 2

Done by the orchestrator, from the round 1 feedback and the first CI runs on GitHub (commits fda540c, 877ac3f, 9f4186a).

- **notify (a production bug CI found):** the push worker's claim ran `LIMIT 100 … FOR UPDATE SKIP LOCKED` as an `IN` subquery. Under a nested-loop plan it re-ran per updated row, so one round claimed 101 rows. The claim is now a `MATERIALIZED` CTE, run once. Regression test `TestAC47AClaimTakesOneBatchUnderAnyPlan` forces that plan.
- **ci.yml:** corepack before the Go tests; the install.sh tests run in their own step as root, which fails on a skip or on no test run, and their output becomes JSON for the coverage step; build errors are printed; `test-results` is uploaded even on failure; the coverage step reads each ticket's front matter and fails when no ticket is done; `v*` tags also release; runs on `main` are never cancelled.
- **Node 22.22.0, not `'22'`:** the runner's newest Node 22 formats the Thai short weekday in full ("อาทิตย์ 1 พ.ย. 2569"), failing eight vitest cases. 22.22.0 (ICU 77.1, CLDR 47.0) is the release the tests were written on.
- **README:** a CI section; the go-live runbook takes the release from CI's `vein-release` artifact and checks it with `sha256sum -c`; the text no longer says CI runs cfn-lint or shellcheck. `deploy_test.go` follows the text.

**Not taken (recorded):** pinning pnpm's hash, the postgres image digest and an actionlint run.

## QA

### Round 1

**Verdict:** FAIL.

- Added `src/server/cmd/vein-api/vein069_qa_acceptance_test.go` (5000f18). It pins the workflow: only the four approved actions at their SHAs, no secrets, `persist-credentials: false`, every check of the delivery workflow present, the three results files, and the release only on `main` or a `v*` tag.
- **Blocking:** the runner is not root, so the install.sh tests skip in the Go suite's JSON, and the AC coverage check counts AC-60 as skipped. Fixed in round 2 (877ac3f).


## Feedback

### Round 1

**Blocking:**
1. The concurrency group cancelled older runs on `main`, where each passing run is a release.
2. The install.sh tests skip as non-root; CI must run them as root.
3. The jq printer dropped build errors, and `test-results` was not uploaded on failure.
4. The coverage step had no guard for "no done ticket" and matched `status: done` outside the front matter.
5. CI on GitHub: `pnpm: not found` in the Go tests (corepack ran too late), and `Sent:101` in the push worker's claim, a real bug.
6. CI on GitHub: eight vitest cases failed on the runner's Thai weekday format.

**Non-blocking:**
7. `v*` tags did not build a release, while the runbook releases from a tag. Taken: tags now release.
8. The README's go-live text still said CI was not built. Taken.
9. Supply-chain pins (pnpm hash, postgres image digest). Not taken.
10. The 30- and 20-minute timeouts were unmeasured. The first runs took about 15 minutes.

### Round 2 verification

- CI run [38415888434](https://github.com/ChanatpakornS/Vein/actions/runs/38415888434) on 9f4186a: `check` passed in 17 minutes; `release` skipped, as it should off `main`.
- The install.sh tests ran as root and passed; none skipped.
- AC coverage on the runner: `Summary: pass 62 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0`, `Check: PASS`.
- `go test -count=1 ./cmd/vein-api` passed locally with QA's workflow test.

**Verdict:** no blocking items left. Done in round 2.

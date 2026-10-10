---
id: VEIN-071
title: Watch the pilot from outside and report its monthly availability
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 8)
acs: [AC-60, AC-62]
deferred: []
depends_on: [VEIN-070]
status: qa
---

# VEIN-071 — Watch the pilot from outside and report its monthly availability

## Goal

An outside monitor of the pilot and its monthly availability report. AC-60 is finished here; the monitor holds no organisation data (AC-62).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-60 | See the plan, Task 8 | — |
| AC-62 | See the plan, Task 8 | — |

## Design notes

- Needs a user answer: Yes: the provider (plan question 1); the alert address (4) is a parameter.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 8.

## Implementation

### Round 1

The ticket is committed and its checks pass. One plan change clashes with QA's release-archive test, so it is held back, as you asked.

**Commits:** `8991fd3` VEIN-071 feat: watch the pilot from outside and report its monthly availability (not pushed; trailers included)

**Files:**
- /home/user/Vein/src/deploy/aws/monitor.json (new): the `vein-pilot-monitor` stack in us-east-1. It holds the Route 53 HTTPS check of /healthz (every 30 s, 3 failures), the `PilotDown` alarm (Minimum, 60 s × 2, missing data counts as down, alerts on alarm and on recovery), the SNS topic and email subscription, and the `MonthlyBudget` budget (`MonthlyBudgetUSD`, default 60, emails at 80% actual and 100% forecast). Its rule `OnlyInUSEast1` refuses other regions, and its output is `HealthCheckId`. `AlertEmail` has no default.
- /home/user/Vein/src/deploy/aws/availability.sh (new, executable): prints the month's availability in Bangkok time. Exit codes: 1 under 99.5%, 2 for a malformed month, and a failed `aws` read fails the script with no figure printed.
- /home/user/Vein/src/deploy/aws/deploy-monitor.sh (new, executable): the (human) step that applies the monitor stack.
- /home/user/Vein/src/deploy/build-release.sh: copies only pilot.json, deploy-stack.sh and upload-backup.sh from aws/ (see deviations).
- /home/user/Vein/src/deploy/README.md: a new Monitoring section, plus one line in Release.
- /home/user/Vein/src/server/cmd/vein-api/monitor_test.go (new): the plan's tests plus my additions.

**Held change:** saved at /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein071_held.diff and left uncommitted in the working tree.
- **What it does:** it does what the plan intends. `build-release.sh` goes back to `cp -R .../aws`, makes deploy-monitor.sh and availability.sh 0755, and the README's Release and Monitoring lines say the release carries the monitor's files.
- **Why it fails:** QA's `TestAC60QA068TheReleaseArchive` pins the archive's exact file list. With the held change applied, I ran it and it fails:
  - `.../AC-60/amd64/AC-60/the_archive_holds_bin/vein-api,_web/,_deploy/_and_VERSION,_the_scripts_executable`: `vein068_qa_acceptance_test.go:282: unexpected files in the archive: ["deploy/aws/availability.sh" "deploy/aws/deploy-monitor.sh" "deploy/aws/monitor.json"]`
  - the same subtest under `AC-60/arm64` fails at the same line with the same three files.
- **Undo:** `git checkout -- src/deploy/README.md src/deploy/build-release.sh` returns the working tree to the green commit.

**Checks** (all run on commit 8991fd3, before the held change was applied):
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, 20 packages ok, including QA's vein064–vein070 acceptance tests
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-071 --check` → exit 0. AC-60 passes (170 tests) and AC-62 passes (55 tests). Check: PASS.
- `sh -n` on every aws/*.sh and on build-release.sh → no errors
- Leftovers → 0 `vein_scratch_%` roles, 0 databases, no `dist/`
- Run with the held change applied: the release tests (`-run 'TestAC60QA068TheReleaseArchive|TestAC60BuildRelease'`) → FAIL, as quoted above.
- Not run: shellcheck, cfn-lint and aws are not installed. The README lists them as by-hand checks for VEIN-069, and `validate-template` is marked (human).

**Plan deviations:**
1. **Release contents:** the plan, through Task 7's `cp -R aws`, would ship the monitor's files in the release. The committed `build-release.sh` copies only the Bangkok stack's three files, because QA's archive list pins them. The monitor runs from an operator's machine anyway. The plan's version is the held change.
2. **Extra test `TestAC62TheMonitorsScriptsReachOnlyUSEast1`:** it checks that every `aws` call in deploy-monitor.sh and availability.sh names `--region us-east-1` and that no other region appears. It also runs deploy-monitor.sh with a stub `aws` and checks the exact deploy and describe-stacks calls.
3. **Numbers in exponent form:** availability.sh also counts averages written like `5e-05`. The plan's pattern `^[0-9.]+$` would have dropped them as unmeasured. I added a test case for this.
4. **Parameter descriptions in monitor.json** now name open question 4 (alert address, no default) and D12 / open question 2 (US$60 until the user decides).
5. **README additions beyond the plan's diff:**
   - a table showing that each monitor resource keeps nothing of an organisation's data outside Thailand, and why: /healthz answers only `{"status":"ok"}` or `{"status":"unavailable"}`, and the check is plain HTTPS, so it does not read or keep the response body (AC-62);
   - why Budgets lives in us-east-1 (D12);
   - the by-hand check commands for VEIN-069;
   - (human) steps to approve the services (open question 9), confirm the email subscription, and record HealthCheckId;
   - the monthly record in `docs/raw/<YYYY-MM>-pilot-availability.md`, which the story review cites (open question 10, D14).

**Not done:**
- The held release change, until you or QA decide on the archive list.
- Creating the stack and running availability.sh against real CloudWatch are (human) steps for go-live (Task 9).
- One small edge I left alone: availability.sh rounds to 2 decimals but compares the unrounded figure. So, for example, 99.496% prints "99.50%" yet exits 1. I kept the plan's behaviour, which never overstates.

**Orchestrator decision on the held change:** not taken. The monitor stack is applied from an operator's machine, not the server, so the release keeps only the Bangkok stack's files and QA's archive list stands. The held diff was stashed, not applied.


## QA

Pending.

## Feedback

None yet.

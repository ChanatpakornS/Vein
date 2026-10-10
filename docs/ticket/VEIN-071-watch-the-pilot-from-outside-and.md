---
id: VEIN-071
title: Watch the pilot from outside and report its monthly availability
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 8)
acs: [AC-60, AC-62]
deferred: []
depends_on: [VEIN-070]
status: done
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


### Round 2

Items 3–5 and the template and runbook half of item 2 are committed, and every check passes on that commit. Item 1, the `--no-fail-on-empty-changeset` flag, clashes with QA's exact list of deploy arguments, so it is held back uncommitted, as you asked.

**Commits:** `204a158` VEIN-071 fix: prove alerts arrive, state the monitor's limits, drop the fixed budget name (not pushed; both trailers included)

**Files:**
- /home/user/Vein/src/deploy/aws/monitor.json (committed)
  - New outputs `AlertsTopicArn` (Ref Alerts) and `PilotDownAlarmName` (Ref PilotDown), alongside `HealthCheckId`.
  - `AlarmDescription` now says the alarm fires about 4 minutes into an outage (3 failed checks 30 s apart, then 2 one-minute periods), emails once, then once more on recovery.
  - The fixed `BudgetName` is removed, so CloudFormation names the budget.
  - Still exactly the five resources QA pinned.
- /home/user/Vein/src/deploy/README.md (committed)
  - The alarm bullet now gives the detection time as about 4 minutes.
  - A new list, "What the monitor does not do":
    - one email per outage, with no reminders;
    - a "down" email and a recovery email once at creation, before Route 53 has data;
    - no certificate check by the HTTPS check, with an `openssl s_client … | openssl x509 -noout -enddate` command to read the expiry by hand each month;
    - no forecast budget alert until about 5 weeks of billing history.
  - The deploy step now records all three outputs.
  - New **(human, required)** step: `aws sns list-subscriptions-by-topic --region us-east-1 --topic-arn <AlertsTopicArn output> --query 'Subscriptions[].SubscriptionArn' --output text`. It must print an ARN, not `PendingConfirmation`, and must be re-checked whenever `AlertEmail` changes.
  - New **(human, required, once)** alarm drill: `aws cloudwatch set-alarm-state --region us-east-1 --alarm-name <PilotDownAlarmName output> --state-value ALARM --state-reason "VEIN-071 alarm drill"`. Both emails' times go in the go-live record.
- /home/user/Vein/src/server/cmd/vein-api/monitor_test.go (committed). Three new tests; I saw each fail before the fix:
  - `TestAC60TheAlertsAreProvedToArrive`: the two new outputs, and that the README carries the confirmation and drill commands.
  - `TestAC60TheAlarmStatesItsDetectionTime`
  - `TestAC60TheBudgetHasNoFixedName`
- /home/user/Vein/src/deploy/aws/deploy-monitor.sh (held, uncommitted)
- /home/user/Vein/src/server/cmd/vein-api/monitor_test.go (held, uncommitted): a one-line change to my own expectation for the flag.

**Held change (blocking item 1):**
- **Where:** left uncommitted in the working tree and saved at /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein071_held.diff
- **What it does:** deploy-monitor.sh's deploy call gets `--no-fail-on-empty-changeset`, matching VEIN-070's deploy-stack.sh, and its header says an unchanged re-run succeeds and prints the outputs again. My `TestAC62TheMonitorsScriptsReachOnlyUSEast1` expects the flag; with the held change applied it passes.
- **What fails:** one assertion in QA's file, which I did not edit:
  - Test: `TestAC62QA071DeployMonitor/AC-62/with_no_parameters_it_passes_no_overrides,_from_any_directory`
  - `vein071_qa_acceptance_test.go:469: aws was run as [["cloudformation" "deploy" "--region" "us-east-1" "--stack-name" "vein-pilot-monitor" "--template-file" "monitor.json" "--no-fail-on-empty-changeset"] [... describe-stacks ...]] want [["cloudformation" "deploy" "--region" "us-east-1" "--stack-name" "vein-pilot-monitor" "--template-file" "monitor.json"] [... describe-stacks ...]]`
  - The want is at lines 464–467. QA's other two DeployMonitor subtests still pass with the flag.
- **To finish it:** QA adds `"--no-fail-on-empty-changeset"` to the deploy line at line 464, then you commit the held diff.
- **To undo it:** `git checkout -- src/deploy/aws/deploy-monitor.sh src/server/cmd/vein-api/monitor_test.go`.

**Checks** (all on commit 204a158, before the held change was applied):
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → every package ok, including all QA acceptance files. Postgres was already up on 55432.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-071 --check` → exit 0. AC-60 has 208 passing tests and AC-62 has 66. Check: PASS.
- `python3 -m json.tool monitor.json` → valid JSON. `sh -n deploy-monitor.sh` (held version) → no errors.
- Leftovers: 0 `vein_scratch_%` roles and 0 such databases (counted as `vein`), and no `dist/` directory.
- With the held change applied: `go test -race -run 'TestAC62TheMonitorsScriptsReachOnlyUSEast1|TestAC62QA071DeployMonitor'` → FAIL, only the QA subtest quoted above.

**Plan deviations:**
1. I added a second output, `PilotDownAlarmName`, because the drill's `set-alarm-state` needs the alarm's name and CloudFormation generates it.
2. The certificate note includes a by-hand openssl expiry check. The feedback only asked for the limitation to be stated.

**Feedback addressed:**
- 1, the flag → held, see above.
- 2, unconfirmed subscription → topic ARN output, the required confirmation step with the `PendingConfirmation` check, and the alarm drill in the runbook (committed).
- 3, detection time and email behaviour → `AlarmDescription` and README now say about 4 minutes, the "down" email at creation, and one email per outage.
- 4, limits → README notes the certificate is not validated and the forecast alert needs about 5 weeks of history.
- 5, budget name → `BudgetName` removed.

**Not done:**
- Committing item 1, until QA updates the pinned argument list.
- The non-blocking items, as instructed.
- Nothing ran against AWS. shellcheck, cfn-lint and `validate-template` remain the by-hand (human) checks.

The held change for item 1 was committed by the orchestrator as `9912e0e`, after QA updated its own deploy-call assertion in `5e358ec`.

## QA

### Round 1

**Verdict:** PASS

I tested the ticket against AC-60, AC-62, Plan 6 Task 8 and D12, over 98e5f76..8991fd3. HEAD was 2cd087f, which only adds the ticket's "status qa" docs commit. Nothing called AWS or used credentials: the tests read monitor.json with Go's `encoding/json`, and they run availability.sh and deploy-monitor.sh with a stub `aws` first on PATH.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0. All 19 packages with tests pass, and a `-v` run shows 0 skipped.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-071 --check` → exit 0
- Leftover check → 0 `vein_scratch_%` roles, 0 such databases, no `dist/`. Postgres was already up on 55432.

**Tests added:** commit `f685fc3` ("VEIN-071 test: acceptance tests for AC-60, AC-62"), in the new file /home/user/Vein/src/server/cmd/vein-api/vein071_qa_acceptance_test.go. Only this file is committed, and nothing was pushed.
- `TestAC60QA071TheMonitorWatchesFromOutside`: 6 subtests
- `TestAC60QA071TheMonthlyBudget`: 3 subtests
- `TestAC62QA071TheMonitorIsPinnedAndHoldsNothing`: 6 subtests
- `TestAC60QA071TheMonthlyAvailability`: 14 subtests
- `TestAC60QA071TheMonthlyAvailabilityRefuses`: 2 subtests
- `TestAC62QA071DeployMonitor`: 3 subtests

| AC | Tests | Result |
|---|---|---|
| AC-60 health check | `TestAC60QA071TheMonitorWatchesFromOutside/AC-60/the health check is HTTPS on 443 to /healthz of PilotHost, every 30 s, down after 3 failures` (exact settings, no fixed IP address); the existing `TestAC60TheServiceIsWatchedFromOutside` | pass |
| AC-60 alarm | `.../the alarm reads the check's own metric, its minimum each minute, below 1 for 2 minutes`, `.../missing data counts as down`, `.../the alarm notifies the Alerts topic on alarm and on recovery` | pass |
| AC-60 email | `.../the topic emails AlertEmail, which has no default`, `.../the stack outputs HealthCheckId, the check, for availability.sh` | pass |
| AC-60 / D12 budget | `TestAC60QA071TheMonthlyBudget/AC-60/D12 MonthlyBudgetUSD is a number defaulting to 60`, `.../D12 the budget is a monthly cost budget of MonthlyBudgetUSD in USD`, `.../D12 it emails AlertEmail at 80% actual and at 100% forecast, and nothing else` | pass |
| AC-60 monthly figure | `TestAC60QA071TheMonthlyAvailability/AC-60/...`: a full January (100.00%); a September with a 3-hour outage (99.58%, exit 0); an October with a 4-hour outage (99.46%, exit 1); a March missing 4 datapoints (99.46%, 740 measured, exit 1); `None` values not counted as measured; an empty answer (0.00%, exit 1); leap Februaries 2028 and 2000 (696 h); February 2100, not a leap year (672 h); December running to 1 January; 99.51% (exit 0); 99.496% (prints 99.50%, exit 1). Each case also checks the exact `aws` call, with the `+07:00` month boundaries. The TZ case checks the boundaries stay the same under TZ=UTC, America/Los_Angeles and Pacific/Kiritimati. | pass |
| AC-60 refusals | `TestAC60QA071TheMonthlyAvailabilityRefuses/AC-60/a malformed month or argument list exits 2 and asks nothing of aws` (12 inputs, including the wrong number of arguments), `.../a failing aws prints no figure and fails` (also when `aws` printed data before failing) | pass |
| AC-62 region | `TestAC62QA071TheMonitorIsPinnedAndHoldsNothing/AC-62/the rule refuses any region but us-east-1, and says why`, `.../the template states us-east-1 and names no other region`; the existing `TestAC62TheMonitorsScriptsReachOnlyUSEast1` | pass |
| AC-62 no data or secrets | `.../the monitor holds exactly the five reviewed resources`, `.../the check does not read the response body`, `.../no secret, key, address or organisation is written into the template`, `.../the scripts are executable in git` | pass |
| AC-62 deploy-monitor.sh | `TestAC62QA071DeployMonitor/AC-62/with no parameters it passes no overrides, from any directory`, `.../monitor.json is found beside the script`, `.../a failed deploy stops before describe-stacks and fails` | pass |

**Observed behaviour the plan does not define** (reported, not treated as requirements):
1. **99.5% edge:** in a 744-hour month, 740 hours at 1.0 plus one at 0.25 is 99.496%. The script prints `2026-12: 99.50% available over 744 hours (741 measured); target 99.50%` and exits 1, because it rounds the printed figure but compares the unrounded one. It never overstates. The test pins this behaviour.
2. **More datapoints than hours:** 721 datapoints in a 720-hour month print `2026-11: 100.14% available over 720 hours (721 measured)` and exit 0. Nothing caps the figure at 100% or rejects extra datapoints. This is logged only, not asserted.
3. **Exit code when `aws` fails:** if `aws` exits 255, availability.sh also exits 255, so the failure code is passed through rather than mapped to its own value. Stdout is empty, so no figure is printed, as the plan requires.

**Blocking findings:** None
**Regressions:** None
**Coverage check:** `Check: PASS` (AC-60: 199 pass, AC-62: 66 pass; skipped 0, missing 0)
**Line coverage** (reported, not a gate): cmd/vein-api 98.1%, audit 83.3%, auth 84.3%, db 90.5%, eligibility 96.1%, httpapi 87.6%, line 81.8%, names 100.0%, notice 74.3%, org 94.0%, people 91.3%, rbac 79.2%, roster 90.0%, rosterimport 90.1%, sheet 80.6%, shifttype 86.4%, staffimport 100.0%, testdb 74.8%, track 95.2%.

As you decided, the release-archive test (`TestAC60QA068TheReleaseArchive`) is unchanged and passes. No production file was changed.


## Feedback

### Round 1

QA: PASS. Code review: `code-improver` over 98e5f76..8991fd3 (notes kept outside the repo). Triage by the orchestrator:

**Blocking:**
1. `deploy-monitor.sh`: `aws cloudformation deploy` fails on an unchanged re-run unless given `--no-fail-on-empty-changeset`, so under `set -e` a routine re-run stops before printing `HealthCheckId`, which availability.sh needs. VEIN-070's `deploy-stack.sh` already carries the flag. Fix: add it.
2. `monitor.json` and the README: an unconfirmed SNS email subscription silently drops every outage alert, while the stack reports success. Fix: output the `Alerts` topic ARN; make confirming the subscription a required (human) step with a command that shows it is no longer `PendingConfirmation`; add a one-off alarm drill (`aws cloudwatch set-alarm-state ... ALARM`) to the runbook.

**Ride-along:**
3. README and `AlarmDescription`: detection takes about 4 minutes (3 failed checks, then 2 alarm periods), not 2; the new alarm emails "down" once at creation until Route 53 publishes data; a long outage sends one email, not reminders.
4. README: Route 53's HTTPS check does not validate the certificate, so an expired certificate stays green; the forecast budget alert needs about 5 weeks of history on a new account.
5. `monitor.json`: drop the fixed `BudgetName` (or derive it from the stack name), so a second or replacement stack does not fail on "already exists".

**Non-blocking** (recorded for VEIN-072 and the story review): availability.sh does not refuse a month that has not ended (it would count the unelapsed hours as down; QA's tests use future months), counts the hours before the stack existed as down, prints a figure rounded to 2 decimals while comparing the unrounded one (QA pins this), and does not cap extra datapoints at 100%; a failing `aws` passes its own exit code through. The region check in the tests reads only lines that start an `aws` call.

### Round 2

QA round 2: PASS (`5e358ec` updates QA's deploy-call assertion to the decided flag). Verified by the orchestrator: items 2 to 5 are in `204a158` (the topic ARN and alarm name outputs, the required confirmation step and alarm drill, the wording, no fixed budget name); the held change matched the developer's saved diff, the full suite passes on it, and it is committed as `9912e0e`; the coverage check for VEIN-071 passes (AC-60 and AC-62 pass). No blocking items remain.

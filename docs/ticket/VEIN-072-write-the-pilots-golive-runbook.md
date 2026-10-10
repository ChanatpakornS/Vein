---
id: VEIN-072
title: Write the pilot's go-live runbook
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 9)
acs: [AC-60, AC-62]
deferred: []
depends_on: [VEIN-071]
status: qa
---

# VEIN-072 — Write the pilot's go-live runbook

## Goal

The go-live runbook in `src/deploy/README.md`. Every human step is marked **(human)**.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-60 | See the plan, Task 9 | Executing it is the human's |
| AC-62 | See the plan, Task 9 | — |

## Design notes

- Needs a user answer: Yes: the provider (plan question 1); executing it needs plan questions 1 to 5.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size S. The full steps and verified code are in the plan, Task 9.

## Implementation

### Round 1

The go-live runbook is written and committed, and every check passed. No change was held back, because no plan step clashed with a QA test. Nothing was pushed.

**Commits:** `7aed3ff` VEIN-072 docs: write the pilot's go-live runbook (with the two required trailers)

**Files:**
- /home/user/Vein/src/deploy/README.md
- /home/user/Vein/src/server/cmd/vein-api/deploy_test.go

**Held change:** None. No QA file was edited.

**Checks** (all run this round; Postgres was already up):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok
- `ac_coverage.py ... --ticket VEIN-072 --check` → exit 0, Check: PASS (AC-60: 214 tests pass; AC-62: 67 tests pass)
- Clean-up: no `vein_scratch_%` roles or databases are left, and there is no `dist/` directory.
- I also proved the tests catch mistakes. A misspelt `nothere.sh` in the README failed with "the runbook names nothere.sh, which is in no folder of src/deploy". Removing "(human)" from step 3 failed with "step 3 is not marked (human)". Both edits were reverted.

**What the runbook covers:**
- **Go live intro:** every step is (human). Each step is recorded in `docs/raw/<YYYY-MM-DD>-pilot-go-live.md`, and no record holds a secret, a presigned URL or a one-time code.
- **Before go live:** AWS Bangkok `ap-southeast-7` is stated as decided. Budget, domain, credentials, backup retention, CI (questions 6 and 7), Let's Encrypt, the AWS services and monthly measurement are each listed as an open question the user must answer, with its recommended default. None is assumed.
- **Decisions for go-live:** each item recorded for go-live in VEIN-065 to VEIN-071 is settled:
  - **Admin's `SET ROLE` membership:** kept. The restore drill needs it, and a role with `CREATEROLE` could grant it to itself again anyway.
  - **HSTS:** kept at two years from the first go-live. During staging, check with `curl -k` only.
  - **Plain HTTP on :8080 with Secure cookies:** no plain-HTTP interim. Go-live waits for the Let's Encrypt approval.
  - **Termination protection:** turned on and checked for both stacks.
  - **First backup:** started at once after install, then a restore drill.
  - **RDS minor upgrades:** checked every month.
  - **Server image:** the `ServerImageId` is pinned and recorded.
  - **Release:** built by hand with `build-release.sh arm64` until VEIN-069 lands.
  - **Roles:** `roles.sql` is run as `vein_admin` in Session Manager, with the operator's own credentials.
  - **Alerts:** the SNS subscription is confirmed and the alarm drilled.
- **Ten steps:** each marked (human). Step 2 records the AC-62 region evidence for RDS, S3 and EC2.
- **Every month:** `availability.sh` only after the month has ended. The result goes to `docs/raw/<YYYY-MM>-pilot-availability.md`, and the go-live month is marked partial. Also a by-hand `openssl s_client` certificate expiry check, a restore drill from the bucket, security updates, the RDS minor-version check, and pruning old releases.
- **When it goes wrong:** what to do in each case.

**Plan deviations:**
1. The plan expected `TestTheRunbookNamesOnlyFilesThatExist` to fail first with "found 14 file names". It passed before any edit, because earlier tickets brought the README to 23 names. I proved it still catches mistakes with the injected `nothere.sh`.
2. I added `TestAC60TheGoLiveRunbookPutsTheHumanStepsInOrder`, whose subtests are named AC-60 and AC-62. It checks:
   - each open question and its default;
   - exactly ten numbered steps, each marked (human);
   - the region evidence commands and the record paths;
   - the monthly items;
   - one marker for each settled go-live item.
3. The plan's runbook text was expanded beyond its diff to cover the items above, and it now has the subsections "Before go live", "Decisions for go-live" and "The steps". Other changes from the plan's text:
   - Every `aws` command carries `--region` (the plan's `get-bucket-location` had none).
   - The deliberate outage is 6 minutes, not 3, because the alarm takes about 4 minutes to fire (VEIN-071). The plan also gave an alarm drill.
   - The org setup, restore and migrate commands run through `systemd-run -p User=... -p EnvironmentFile=...`, because the env files are root-only with mode 0600.
4. Two things the plan does not say, now decided in the runbook:
   - **Getting the release onto the server.** There is no SSH, and the server's role can only write to the bucket. So the operator uploads the archive to `s3://<DumpBucket>/releases/` and hands the server a presigned link that expires in 15 minutes, and the server checks the SHA-256. The monthly restore drill fetches the newest dump the same way.
   - **The restore drill's password file.** It needs a second `owner.pgpass` line for `vein_restore`.

   Please review both.

**Not done:**
- Executing any step. They are all for the human, and none can run until the user answers open questions 2 to 5 and 8.
- Several AWS details in the runbook could not be checked here, because nothing may call AWS: the RDS CA bundle URL, `aws account get-region-opt-status`, and whether `ap-southeast-7` is opt-in. The runbook tells the operator to check the URL against AWS's documentation.
- Non-blocking follow-ups left for the story review, not this ticket:
  - a reproducible archive, and `build-release.sh` refusing a `-dirty` tree (the runbook only asks the operator to check);
  - `availability.sh` refusing a month that has not ended (the runbook covers it with an instruction);
  - the RDS maintenance window sitting next to the 02:30 dump (the runbook says to avoid 02:00 to 03:00 Bangkok time).


## QA

Pending.

## Feedback

None yet.

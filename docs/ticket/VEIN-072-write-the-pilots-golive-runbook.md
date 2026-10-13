---
id: VEIN-072
title: Write the pilot's go-live runbook
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 9)
acs: [AC-60, AC-62]
deferred: []
depends_on: [VEIN-071]
status: done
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


### Round 2

All 10 feedback items are fixed and committed. The three failing QA tests now pass, every other QA file (vein065 to vein072) still passes, and no QA file was edited. Nothing was pushed.

**Commits:** `c1c8b8f` VEIN-072 fix: migrate the drill database, list the bucket off the server, region every aws command, order a fresh server's setup (with both required trailers)

**Files:**
- /home/user/Vein/src/deploy/README.md
- /home/user/Vein/src/server/cmd/vein-api/deploy_test.go

**Held change:** None, and no diff was saved to the scratchpad. Item 1 does clash with a QA assertion if written literally; I fixed it without breaking the assertion (Plan deviations, item 1).

**Checks** (all run this round; Postgres was already up):
- `gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok
- `ac_coverage.py ... --ticket VEIN-072 --check` → exit 0, Check: PASS (AC-60: 246 tests pass; AC-62: 72 tests pass)
- A `-v` run of the three target tests: `TestAC62QAEveryAwsCommandInTheRunbookNamesItsRegion` passes, `TestAC62QAWhatTheServerRunsItsRoleAllows` passes with its subtest, and `TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay` passes with 5 subtests.
- Mutation check: I put the old migrate line back. Both QA's `.../AC-60/vein-api_migrate` and my new test failed, then I restored the file.
- Clean-up: 0 `vein_scratch_%` roles and 0 databases (counted as `vein` on `vein_test`), and no `dist/` directory.

**Feedback addressed:**
1. **The drill migrated production** → The drill now runs migrate as `sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass VEIN_MIGRATE_URL="$url" /opt/vein/current/bin/vein-api migrate`. This is in step 8 and the monthly drill, and "When it goes wrong" points to it. The runbook explains why `owner.env` must not be loaded for it.
2. **The bucket was listed from the server** → In Hosting's server steps and Go live step 8, `aws s3 ls` now runs on the operator's own machine with their own credentials. The local check is `sudo ls -l /var/backups/vein`.
3. **Four aws commands had no `--region`** → Fixed:
   - step 1: `get-region-opt-status --region us-east-1 --region-name ap-southeast-7`;
   - the termination-protection decision is now two full commands, one per stack, with their regions;
   - step 9 has the full `list-subscriptions-by-topic` and `set-alarm-state` commands with `--region us-east-1`.
4. **Step 4's order failed on a fresh server** → The order is now: unpack, `install.sh` (its first run stops by design), the CA bundle, the password files, `sudoedit` of the env files, `roles.sql`, unset the passwords, `install.sh` again. The passwords are read with a heredoc into `read`, and each password file is created empty with `install -m 0600 /dev/null`, then filled with `printf ... | sudo tee`. No password reaches argv, and the shell history holds only variable names. Hosting's server steps are renumbered 1 to 7 in the same order.
5. **Presigned links** → Both now use `--expires-in 900`. The link is read with echo off (`stty -echo; read -r link`) and handed to `curl -K -` on stdin, then unset. The release is checked with `echo '<the .sha256 line>' | sha256sum -c -` inside a `mktemp -d` folder.
6. **The monthly dump** → The drill is now spelled out in full. `vein-owner` fetches the dump with `umask 077` to `/var/backups/vein/drill.dump`, a name outside backup.sh's globs. The drill runs the restore, migrate, count and drop, then `sudo rm -f` removes the file. Both step 8 and the monthly drill say to drop `vein_restore` first if a drill stopped part way.
7. **The second `owner.pgpass` line** → Given exactly: `<DatabaseHost>:5432:vein_restore:vein_owner:<owner password>`, along with the other two lines.
8. **Point-in-time restore** → The subnet group and security group are looked up with `describe-stack-resource`. The restore passes `--db-subnet-group-name`, `--vpc-security-group-ids`, `--no-publicly-accessible` and `--deletion-protection`, plus `--no-auto-minor-version-upgrade`, `--copy-tags-to-snapshot` and `--db-instance-class`. The runbook says the new instance is outside the stack and that step 2's region evidence must be redone.
9. **deploy_test.go** →
   - `runbookSection` now uses a new fence-aware `markdownSection`, with its own unit test.
   - The steps are checked by title and order.
   - Each marker is checked inside its own decision or step, with whitespace normalised.
   - A new test, `TestAC60TheGoLiveRunbookRunsOnAFreshServer`, adds regressions for items 1 and 4 to 8, in 7 subtests named AC-60 or AC-62.
10. **First-backup wording** → It now says "before the ward imports its roster (step 10)".

**Plan deviations:**
1. **Item 1 is not done literally.** The literal fix (no `EnvironmentFile=` on any drill command) would fail QA's `TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay`, which fails on any `systemd-run` command without a unit's env file and wants at least 4 of them.
   - So `restore.sh` and the psql count keep `-p EnvironmentFile=/etc/vein/owner.env`. QA confirmed this is safe: owner.env sets neither `VEIN_RESTORE_URL` nor the psql URL.
   - Only migrate leaves `systemd-run`.
   - Because migrate no longer uses `systemd-run`, the subtest `.../AC-60/vein-api_migrate` no longer exists rather than passing. Its parent test passes with 5 subtests: create-org, plus restore and count in both step 8 and the monthly drill.
2. **Hosting's server steps** (from VEIN-070) were reordered and renumbered from 5 to 7 to fix item 4 there too. Go live step 4 refers to them as steps 1 to 6.
3. **The drills now pass `-v ON_ERROR_STOP=1` to `roles.sql`.** Step 8 also says to read the two passwords into the shell again, because `roles.sql` refuses to run without them.

**Not done:**
- Nothing can be checked here against AWS or a real systemd. That includes the PITR flag set, `--region us-east-1` for the Account API, and `sudo -u` with stdin on Amazon Linux 2023. The runbook still asks the operator to check the CA bundle URL against AWS's documentation.
- Earlier follow-ups are still open: a reproducible archive, and `build-release.sh` and `availability.sh` refusing to run when they should.

## QA

### Round 1

**Verdict:** FAIL. Three of the new acceptance tests fail. They find three real problems in the runbook: the restore drill's migrate step hits the production database, one step runs a command the server's role cannot run, and four aws commands have no `--region`. Everything else checked holds.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 1. Only my three tests below fail; the other 18 packages pass. A `-v` run found no skipped tests.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-072 --check` → exit 1
- Clean-up: no `vein_scratch_%` roles or databases left (0|0), and no `dist/` directory.

**Tests added:** commit `e13d980` (not pushed), in `/home/user/Vein/src/server/cmd/vein-api/vein072_qa_acceptance_test.go`:
`TestAC62QAEveryAwsCommandInTheRunbookNamesItsRegion`, `TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay`, `TestAC60QATheRunbooksCommandsMatchTheScriptsUsage`, `TestAC62QAWhatTheServerRunsItsRoleAllows`, `TestAC60QATheGoLiveRestoreDrillRunsAsWritten`, `TestAC60QATheOpenQuestionsComeFirstWithTheirDefaults`, `TestAC60QATheItemsLeftForGoLiveAreAddressed`, `TestAC60QATheMonthlyRecordIsWhereTheStoryReviewLooks`, `TestAC60QATheRunbookHoldsNoSecret`

| AC | Tests | Result |
|---|---|---|
| AC-60 | `TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay/AC-60/vein-api_migrate` | **fail** |
| AC-60 | `.../AC-60/vein-api_create-org`, `.../restore.sh_...`, `.../psql_$url` | pass |
| AC-60 | `TestAC60QATheRunbooksCommandsMatchTheScriptsUsage` (8 subtests: build-release, restore, availability, deploy-stack, deploy-monitor, create-org, roles.sql, install) | pass |
| AC-60 | `TestAC60QATheGoLiveRestoreDrillRunsAsWritten` (two monthly drills on the test DB) | pass |
| AC-60 | `TestAC60QATheOpenQuestionsComeFirstWithTheirDefaults` (+2 subtests) | pass |
| AC-60 | `TestAC60QATheItemsLeftForGoLiveAreAddressed` (+1 subtest) | pass |
| AC-60 | `TestAC60QATheMonthlyRecordIsWhereTheStoryReviewLooks`, `TestAC60QATheRunbookHoldsNoSecret` | pass |
| AC-60 | Developer's `TestTheRunbookNamesOnlyFilesThatExist`, `TestAC60TheGoLiveRunbookPutsTheHumanStepsInOrder` | pass |
| AC-62 | `TestAC62QAEveryAwsCommandInTheRunbookNamesItsRegion` | **fail** |
| AC-62 | `TestAC62QAWhatTheServerRunsItsRoleAllows` | **fail** (its presigned-link subtest passes) |

**Blocking findings:**
1. **AC-60 — the drill's migrate step migrates production, not `vein_restore`.** Step 8 runs `sudo systemd-run ... -p EnvironmentFile=/etc/vein/owner.env -E VEIN_MIGRATE_URL="$url" /opt/vein/current/bin/vein-api migrate`. `-E` sets `Environment=`, and systemd.exec(5) says a setting from `EnvironmentFile=` overrides one made with `Environment=`. `owner.env.example` sets `VEIN_MIGRATE_URL=postgres://vein_owner@<database host>:5432/vein?...`, so this step migrates the live `vein` database and leaves the restored one alone. The same applies if someone follows "as in step 8" in "When it goes wrong". — `TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay/AC-60/vein-api_migrate`
   - The restore step itself is fine, because `VEIN_RESTORE_URL` is not set in `owner.env`.
   - systemd reads the env file as root, so its mode 0600 is no problem in any of the four `systemd-run` commands, and the user/env-file pairs match the units.
   - I could not run this under systemd here (no init); the finding rests on the documented precedence.
2. **AC-62 — `aws s3 ls` in the server's shell is denied.**
   - Go live step 8 starts the backup with `sudo systemctl start vein-backup`, then checks `aws s3 ls --region ap-southeast-7 s3://<DumpBucket>/`. It never says to do that on the operator's machine.
   - `ServerRole` in `pilot.json` grants only `s3:PutObject` and `secretsmanager:GetSecretValue`. There is no `s3:ListBucket`, so on the server this fails with AccessDenied.
   - Hosting's server step 5 has the same flaw. That text predates this ticket (VEIN-070), and step 8 repeats it.
   - Test: `TestAC62QAWhatTheServerRunsItsRoleAllows`.
   - The presigned-link step itself is sound: the link is signed with the operator's credentials, and the server fetches it with `curl`, not `aws`.
3. **AC-62 — four aws commands have no `--region`.** — `TestAC62QAEveryAwsCommandInTheRunbookNamesItsRegion`
   - Step 1: `aws account get-region-opt-status --region-name ap-southeast-7`. This is a command the operator actually runs. `--region-name` is a parameter of the API call; the CLI's own `--region` is missing.
   - "Decisions for go-live": `aws cloudformation update-termination-protection --enable-termination-protection`.
   - Step 9: `aws sns list-subscriptions-by-topic` and `aws cloudwatch set-alarm-state --state-value ALARM`.
   - The last three are short references to full commands elsewhere that do carry the region. They still fail the "every aws command carries --region" check, and a copy-paste would run in the operator's default region. Every other aws command (31 found) has the right region: ap-southeast-7 for the pilot, us-east-1 for the monitor.

**Verified, no finding:**
- **Names and flags:**
  - Every script, unit, template and path the runbook names exists (the developer's test passes).
  - The flags match the usage lines: `build-release.sh arm64`; `restore.sh DUMP`; `availability.sh YYYY-MM HEALTH_CHECK_ID`; the create-org flags pass `parseCreateOrg`; and every Key=Value given to `deploy-stack.sh` or `deploy-monitor.sh` is a parameter of `pilot.json` or `monitor.json`.
  - roles.sql gets only `-v owner`, `database` or `ON_ERROR_STOP`, and `install.sh` gets no arguments.
- **Restore drill:** run on the test database, it works as written, twice in a row:
  - `roles.sql -v database=<new>` makes an empty database that `restore.sh` accepts;
  - the owner's count of `orgs` is 1 (no FORCE RLS on `orgs`);
  - the CREATEROLE/CREATEDB admin drops it with `SET ROLE <owner>` then `DROP DATABASE`.
- **(human) marks:** all ten steps are marked (human), and so are "Every month" and "When it goes wrong".
- **Open questions:** questions 2 to 10 are each listed with the default from `docs/raw/2026-10-10-plan-6-open-questions-defaults.md`. Only question 1 is shown as decided.
- **Go-live items:** every item VEIN-065 to VEIN-071 left for go-live is addressed.
- **Secrets:** none appears: no IP address, email, access key, account ID, presigned URL, resource ID, password, or URL with a password.
- **Monthly record:** `docs/raw/<YYYY-MM>-pilot-availability.md` is the same path in the open-questions file (Q10), the plan (Task 9 and the AC table, which the story review cites), and the runbook. It is keyed by the YYYY-MM month that `availability.sh` takes.

**Non-blocking observations:**
- If a drill stops halfway, `vein_restore` stays behind. The next month's `roles.sql` then keeps that database, and `restore.sh` refuses it as not empty. The runbook does not say to drop it first.
- `/var/backups/vein` is mode 0700 and owned by `vein-owner`, so the check in step 8 needs `sudo`.
- The monthly drill fetches the dump with `curl` but does not say where to put it, or that it holds every organisation's data and should not stay world-readable.
- The working folder `curl -fsSo` writes into in the Session Manager shell is not given.

**Regressions:** None. All 18 other packages pass, and the only `cmd/vein-api` failures are the three QA tests above.

**Coverage check:** `Check: FAIL (VEIN-072 AC-60 fail; VEIN-072 AC-62 fail)` (AC-60: 234 pass, 2 fail; AC-62: 68 pass, 2 fail)

**Line coverage (reported, not a gate):**

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.1% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 87.6% |
| line | 81.8% |
| names | 100.0% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 79.2% |
| roster | 90.0% |
| rosterimport | 90.1% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.2% |
| track | 95.2% |

Files: `/home/user/Vein/src/deploy/README.md` (reviewed, unchanged) and `/home/user/Vein/src/server/cmd/vein-api/vein072_qa_acceptance_test.go` (added).


## Feedback

### Round 1

QA: FAIL. Code review: `code-improver` over 0937adc..7aed3ff (notes kept outside the repo). Triage by the orchestrator:

**Blocking:**
1. QA FAIL: step 8's drill migrate loads `owner.env` with `EnvironmentFile=`, which overrides the `-E VEIN_MIGRATE_URL`, so the drill migrates production instead of `vein_restore`. Fix: the drill's commands pass only what they need (`-E PGPASSFILE=/etc/vein/owner.pgpass` and the drill's URL), with no `EnvironmentFile=`; the same in "When it goes wrong".
2. QA FAIL: step 8 (and Hosting's server step 5) lists the bucket from the server, whose role cannot list it. Fix: run the listing from the operator's machine with their own credentials, and say so; use `sudo` to look in `/var/backups/vein` (0700, vein-owner).
3. QA FAIL: four aws commands lack `--region` (step 1's `get-region-opt-status`, the termination-protection decision, step 9's `list-subscriptions-by-topic` and `set-alarm-state`). Fix: add the right region to each.
4. Step 4's order fails on a fresh server: the CA file and the password files need `/etc/vein` and the `vein` and `vein-owner` users, which only `install.sh`'s first run creates. Fix: unpack, run `install.sh` once (it stops by design), then the CA, the password files, the env files, `roles.sql`, then `install.sh` again. Give the command that writes each password file without putting the password in argv or history.
5. Presigned links: step 4 puts the link on `curl`'s command line (visible in `ps` and history), and the monthly drill's `aws s3 presign` has no `--expires-in`, so the dump link lives an hour. Fix: read the link silently and hand it to curl through stdin or a config on stdin; `--expires-in 900` for both links; check the release with `sha256sum -c` against the line from the operator's machine.
6. The monthly drill fetches the dump into the Session Manager user's directory, where `restore.sh` as `vein-owner` cannot read it, and never removes it. Fix: fetch as `vein-owner` with `umask 077` into `/var/backups/vein` under a name outside backup.sh's `vein-*.dump` glob; remove it and drop `vein_restore` afterwards; say that a drill that stopped halfway must drop `vein_restore` before it runs again.
7. Step 4's second `owner.pgpass` line is ambiguous. Fix: give it exactly, `<DatabaseHost>:5432:vein_restore:vein_owner:<owner password>`.
8. "When it goes wrong", point-in-time restore: `restore-db-instance-to-point-in-time` without network arguments can create a public database in the default VPC. Fix: give the stack's subnet group and database security group, `--no-publicly-accessible`, `--deletion-protection`; say the new instance is outside the stack and the step 2 region evidence must be redone.

**Ride-along:**
9. `deploy_test.go`: check each settled marker inside its own decision or step (whitespace-normalised), and check the steps' order, not only their numbering; skip headings inside fenced code in `runbookSection`.
10. Decisions: the first backup runs "before the ward imports its roster (step 10)", not "before the ward has data".

**Non-blocking:** none new.

### Round 2

Verified by the orchestrator on c1c8b8f: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` every package ok (QA's three failing tests now pass; no QA file edited), the coverage check for VEIN-072 passes (AC-60 and AC-62 pass), no `vein_scratch_%` roles or databases left. Read the drill's migrate lines (README step 8 and the monthly drill): they now run as `vein-owner` with only `PGPASSFILE` and the drill's `VEIN_MIGRATE_URL`, so `owner.env` can no longer point them at production. Blocking items 1 to 8 and ride-alongs 9 and 10 are fixed. No blocking items remain.

---
id: VEIN-070
title: Define the pilot's hosting in Bangkok
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 7)
acs: [AC-62, AC-60]
deferred: []
depends_on: [VEIN-069]
status: done
---

# VEIN-070 — Define the pilot's hosting in Bangkok

## Goal

Infrastructure as code for the pilot in Bangkok. Applying it is a human step.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-62 | See the plan, Task 7 | Watching → VEIN-071 |
| AC-60 | See the plan, Task 7 | — |

## Design notes

- Needs a user answer: Yes: the provider and region (plan question 1); budget (2) and retention (5) are parameters.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 7.

## Implementation

### Round 1

The hosting definition for Bangkok is written and committed, and both checks pass. Two of the plan's changes clash with QA's VEIN-068 acceptance tests, so I left them out. As a result the release archive does not yet include `aws/`. Details under Plan deviations and Not done.

**Commits:** `6777d7b` VEIN-070 feat: define the pilot's hosting in Bangkok (trailers as instructed; not pushed)

**Files:**
- /home/user/Vein/src/deploy/aws/pilot.json (new)
- /home/user/Vein/src/deploy/aws/deploy-stack.sh (new, mode 0755)
- /home/user/Vein/src/deploy/aws/upload-backup.sh (new, mode 0755)
- /home/user/Vein/src/server/cmd/vein-api/hosting_test.go (new)
- /home/user/Vein/src/deploy/README.md (new "Hosting" section added at the end)
- /home/user/Vein/src/deploy/owner.env.example (one comment changed)

**Checks:**
- Tests first: `go test ./cmd/vein-api -run 'TestAC62|TestAC60TheHosting'` → exit 1 before the code, as expected (`../../../deploy/aws/pilot.json` and `upload-backup.sh` missing). After the code → exit 0.
- Do the tests catch errors: I temporarily broke the template and script (public database, region changed to ap-southeast-1, `ec2:recover` changed to `ec2:stop`, `--region` removed from the upload). Each break failed the tests, and passed again once restored.
- `cd src/server && gofmt -l .` → prints nothing.
- `go vet ./...` → exit 0.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok, including all of QA's acceptance files.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-070 --check` → exit 0, "Check: PASS". AC-60 pass (132 tests), AC-62 pass (9 tests).
- Clean-up: no `vein_scratch_%` roles or databases left (0 and 0).
- `sh -n` on both scripts → ok.
- shellcheck, cfn-lint and the aws CLI are not installed, so they were not run and nothing was installed. They are in the README as checks to run by hand, and `aws cloudformation validate-template` is marked (human).

**Plan deviations:**
1. **`build-release.sh` is unchanged, so the release archive does not include `aws/`.** QA's `TestAC60QA068TheReleaseArchive` (in `vein068_qa_acceptance_test.go`) fails on any file in the archive beyond the ones it lists, and I may not edit that file. Instead, the README runbook has a (human) step to copy `upload-backup.sh` to `/usr/local/lib/vein/upload-backup.sh`. The example path in the `owner.env.example` comment was changed to match.
2. **`VEIN_BACKUP_BUCKET` is not in `owner.env.example`.** QA's `TestAC60QA068TheEnvTemplates` accepts only keys that the Go code or `backup.sh` read; this one is read by `aws/upload-backup.sh`. I chose not to add a comment to `backup.sh` just to satisfy the test. The README tells the human to add the line `VEIN_BACKUP_BUCKET=<the DumpBucket output>` to `owner.env`.
3. **`deploy-stack.sh` adds `--no-fail-on-empty-changeset`.** Without it, `set -e` stops the script when a re-run has nothing to change, before it prints the outputs.
4. **An extra test, `TestAC62UploadBackupCopiesADumpOnlyToTheBucketInBangkok`.** It runs `upload-backup.sh` with a stub `aws` on `PATH`, checks the exact `s3 cp --region ap-southeast-7` call, and checks that the script refuses to run with no bucket or without exactly one dump. Nothing reaches AWS.
5. **The README section goes at the end.** The plan's diff places it after a CI section, which only arrives with VEIN-069. The section also lists the open parameters:
   - retention: `DatabaseBackupDays` (default 14), `DumpRetentionDays` (default 35)
   - budget: `ServerInstanceType` (default t4g.small), `DatabaseInstanceClass` (default db.t4g.micro); the US$60 budget alarm itself belongs to Task 8
   - domain: not named in the stack
6. **Otherwise as the plan wrote it.** `pilot.json` and the plan's tests are copied from the plan word for word. The backup window `18:00-18:30` and maintenance window `sun:19:00` are in UTC, which is 01:00 and Monday 02:00 in Bangkok, as the plan says.

**Not done:**
- **Getting `aws/` into the release needs a decision.** QA would update `TestAC60QA068TheReleaseArchive` to expect `deploy/aws/{pilot.json,deploy-stack.sh,upload-backup.sh}` (the scripts executable), and `TestAC60QA068TheEnvTemplates` to accept keys read by `aws/upload-backup.sh`. The developer would then change `build-release.sh` (`cp -R .../aws` plus `chmod 0755` on the two scripts), point `owner.env.example` back to `/opt/vein/current/deploy/aws/upload-backup.sh` with a commented `#VEIN_BACKUP_BUCKET=` line, and drop the README's manual copy step.
- **For VEIN-069 (CI):** run `cfn-lint --regions ap-southeast-7 -- src/deploy/aws/pilot.json` and `shellcheck -s sh src/deploy/aws/*.sh` in CI. They are listed in the README as by-hand checks until then.
- **Unverified until a person runs it (all marked (human) in the README):**
  - creating the stack;
  - the `OnlyInThailand` rule, the t4g instance types and RDS PostgreSQL 17.10 being available in ap-southeast-7;
  - `aws s3 cp` working under `vein-backup.service`'s sandboxing (ProtectHome, ProtectSystem=strict) with the instance role. The README's step 6 has the human run one backup by hand and check the bucket.


### Round 2

All seven feedback items are fixed. Items 1, 3, 5, 6 and 7 are committed and every test passes on the commit. Items 2 and 4 are in the working tree, uncommitted, and fail exactly the two QA assertions you expected and nothing else.

**Commits:** `9b706e5` VEIN-070 fix: ship aws/ in the release, pin minor upgrades, retain secrets (with the two trailers you gave; not pushed)

**Files in the commit:**
- /home/user/Vein/src/deploy/build-release.sh
- /home/user/Vein/src/deploy/owner.env.example
- /home/user/Vein/src/deploy/README.md
- /home/user/Vein/src/deploy/aws/pilot.json
- /home/user/Vein/src/server/cmd/vein-api/hosting_test.go

**Held, uncommitted (items 2 and 4):**
- /home/user/Vein/src/deploy/aws/pilot.json
- /home/user/Vein/src/deploy/aws/deploy-stack.sh (usage comment only)
- /home/user/Vein/src/deploy/README.md
- /home/user/Vein/src/server/cmd/vein-api/hosting_test.go
- The diff is saved at /tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein070_held.diff. I compared it with `cmp` against the restored working tree and they are the same.

**Feedback addressed:**
1. **The release lacks `aws/`** → `build-release.sh` now copies `deploy/aws/` and sets both scripts to 0755. `owner.env.example` points `VEIN_BACKUP_UPLOAD` at `/opt/vein/current/deploy/aws/upload-backup.sh` and adds a commented `#VEIN_BACKUP_BUCKET=`. The README's manual copy step is gone, and its runbook steps are renumbered 1–5. QA's `TestAC60QA068TheReleaseArchive` passes again.
2. **(held) The image re-resolves on every update** → `ServerImageId` is now a plain `AWS::EC2::Image::Id` with no default. A README (human) step looks up the AL2023 arm64 image once in ap-southeast-7 with `aws ssm get-parameter` and passes `ServerImageId=ami-…` on every deploy. The README explains that a new ID replaces the server and its disk. The `deploy-stack.sh` usage comment shows the parameter. New test: `TestAC60TheStackSurvivesARoutineRedeploy/AC-60/the server's image is a fixed ID the human passes…`.
3. **A redeploy would ask RDS to downgrade** → `AutoMinorVersionUpgrade` is now false, and the `DatabaseEngineVersion` description says so. A new README (human) step covers deliberate minor upgrades: list the versions, redeploy with the same parameters plus `DatabaseEngineVersion=17.<n>`, and plan for some downtime. Regression test: `TestAC60TheStackSurvivesARoutineRedeploy/AC-60/RDS does not upgrade the minor version…`.
4. **(held) The server's role can read the master secret** → it is removed from the `ReadPasswords` grant. In the README, step 2 reads only the two roles' passwords. Step 3 is a new (human) step: the operator reads `DatabaseAdminSecret` on their own machine with their own credentials, then pastes it at psql's prompt in the Session Manager shell and stores it nowhere on the server. New test: `TestAC62TheBucketAndTheServerKeepNothingStray/AC-62/the server's role cannot read the database admin's password`.
5. **Secrets orphaned on stack deletion** → `OwnerPassword` and `AppPassword` now have `DeletionPolicy` and `UpdateReplacePolicy` set to Retain, and the README's resource table now says they are kept. Test: `TestAC60TheStackSurvivesARoutineRedeploy/AC-60/the roles' passwords outlive the stack…`.
6. **Incomplete uploads kept** → `AbortIncompleteMultipartUpload` `DaysAfterInitiation: 1`. Test: `TestAC62TheBucketAndTheServerKeepNothingStray/AC-62/the bucket aborts an incomplete upload after a day`.
7. **Metadata hop limit** → `HttpPutResponseHopLimit: 1`. Test: `TestAC62TheBucketAndTheServerKeepNothingStray/AC-62/the instance metadata answers one hop only`.

For each behaviour I watched the new test fail for the expected reason before changing `pilot.json`.

**Checks:**
- On the commit, with the held change stashed:
  - `gofmt -l .` → prints nothing.
  - `go vet ./...` → exit 0.
  - `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0; 19 of 19 packages ok, no FAIL, QA's vein068 and vein070 files included.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-070 --check` → exit 0, "Check: PASS". AC-60 has 157 passing tests, AC-62 has 49. I ran this on the tree just before committing, which is exactly what went into `9b706e5`.
- With the held change in place:
  - `gofmt -l .` → prints nothing.
  - `go vet ./...` → exit 0.
  - `go test -race -count=1 ./...` → exit 1. Only `cmd/vein-api` fails, and only on these two assertions:
    - `TestAC62QA070LeastPrivilege/AC-62/inline_grants_are_exactly_s3:PutObject_on_the_bucket's_objects_and_secretsmanager:GetSecretValue_on_the_three_passwords`, at `vein070_qa_acceptance_test.go:689`. The template now grants `s3:PutObject` on `${DumpBucket.Arn}/*` and GetSecretValue on `Ref AppPassword` and `Ref OwnerPassword`; the test still expects the `Fn::GetAtt [Database, MasterUserSecret.SecretArn]` grant as well.
    - `TestAC60QA070TheParametersHaveTheRecommendedDefaults/AC-60/ServerImageId`, at `vein070_qa_acceptance_test.go:867`: `Default = <nil>, want "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"`.
  - Every other test and package passes, my new held tests included.
- `sh -n` on `build-release.sh` and `deploy-stack.sh` → ok. `pilot.json` parses as JSON.
- Clean-up: 0 `vein_scratch_%` roles, 0 such databases, no `dist/`.

**Plan deviations:**
- The abort rule for incomplete uploads sits in the existing `expire-dumps` lifecycle rule rather than in a rule of its own. QA's expiry check still passes.
- The `DatabaseAdminSecret` output is kept so operators can find the ARN. Only the role's grant on it is gone.
- `aws`, cfn-lint and shellcheck are still not installed here, so none of them were run. No test reached AWS.

**Not done:**
- QA needs to update two assertions in `vein070_qa_acceptance_test.go` before the held change can be committed. The ServerImageId check should expect `Type: AWS::EC2::Image::Id` with no default. The least-privilege check should expect two passwords, not three. I did not edit QA's files.
- The non-blocking items are left alone, as asked.

The held change for items 2 and 4 was committed by the orchestrator as `e61b759`, after QA updated its own assertions in `a347d48`.

## QA

### Round 1

**Verdict:** FAIL. The only failure is the one you predicted. `build-release.sh` does not ship `deploy/aws/` yet, so the updated VEIN-068 archive test fails. Every check of the hosting itself passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 1. Only `cmd/vein-api` fails, and only in `TestAC60QA068TheReleaseArchive`. Every other package is ok.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-070 --check --list-tests` → exit 1
- Clean-up: 0 `vein_scratch_%` roles, 0 such databases, no `dist/`, working tree clean. The test database was already up.

**Tests added or changed:** commit `9bae7c6` "VEIN-070 test: acceptance tests for AC-62, AC-60", with the trailers you gave. Not pushed.

- **New: `/home/user/Vein/src/server/cmd/vein-api/vein070_qa_acceptance_test.go`**
  - `TestAC62QA070EveryRegionalResourceIsPinnedToBangkok`: the region rule is the only rule and has no condition; no other region or partition is named anywhere, ARNs included; no key replicates, copies or names a region; no global or cross-region resource type and no Transform; the only data stores are Database, DumpBucket and Server.
  - `TestAC62QA070TheScriptsCallAWSOnlyInBangkok`: runs both scripts with a stub `aws`, with `AWS_REGION` and `AWS_DEFAULT_REGION` set to other regions and no credentials.
    - `deploy-stack.sh`: the exact deploy and describe calls, run from the script's own directory, with and without parameters.
    - `upload-backup.sh`: the exact `s3 cp` call; refuses an unset bucket or two dumps without calling aws; exits non-zero when aws fails.
    - Neither script holds credentials or region variables, and both are executable.
  - `TestAC60QA070TheDatabase`: not public, only its own security group, encrypted PostgreSQL 17 on gp3, backups kept for `DatabaseBackupDays`, deletion protection, a final snapshot (Snapshot deletion and replace policies). Backups start at 01:00 and maintenance at Monday 02:00 Bangkok time, worked out from the UTC windows. RDS keeps the admin's password.
  - `TestAC62QA070TheDumpBucket`: all four public-access blocks, no ACL, website or CORS settings; default encryption; versioning on; a rule expiring every object after `DumpRetentionDays`; the only bucket policy denies `s3:*` without TLS on the bucket and its objects, and allows nothing.
  - `TestAC62QA070TheSecurityGroups`: the server group takes exactly 80 and 443, IPv4 and IPv6. The database group takes exactly 5432 from the server group. There are no separate ingress or egress resources, no SSH key pair, and no all-protocol rules.
  - `TestAC62QA070LeastPrivilege`: one role, assumable only by EC2. The only managed policy is `AmazonSSMManagedInstanceCore`. The inline grants are exactly `s3:PutObject` on `${DumpBucket.Arn}/*` and `secretsmanager:GetSecretValue` on the three passwords: no action wildcards, no `*` resource, no NotAction or NotResource. The instance profile holds only that role.
  - `TestAC60QA070TheServerAutoRecovers`: the recover and reboot alarms watch `Ref Server` in AWS/EC2 and fire on Maximum ≥ 1. The fixed address is attached to the server; its disk is encrypted gp3; IMDSv2 only.
  - `TestAC62QA070NoSecretInTheTemplate`: no secret-like key has a literal value; no access-key pattern, PEM block, `{{resolve:`, or long token; the two passwords are generated (length ≥ 32); outputs give secrets only by ARN.
  - `TestAC60QA070TheParametersHaveTheRecommendedDefaults`: t4g.small, db.t4g.micro, 20 GiB, `DatabaseBackupDays` 14 (7 to 35), `DumpRetentionDays` 35, the AL2023 arm64 image, and a PostgreSQL 17 version its pattern accepts. VpcId and the subnets have no default. Every Ref, GetAtt and Sub target exists, and every parameter is used.
  - I checked these tests catch real errors on a scratch copy of the repo: a public database, port 22 opened, `s3:*`, a `ReplicaRegions` entry, TLS-only flipped, a literal `MasterUserPassword`, a changed default, and a recovery alarm on the wrong instance. Each made tests fail. The scratch copy was deleted.
- **Changed: `/home/user/Vein/src/server/cmd/vein-api/vein068_qa_acceptance_test.go`**, as you decided:
  - `TestAC60QA068TheReleaseArchive` now expects `deploy/aws/pilot.json`, plus `deploy/aws/deploy-stack.sh` and `deploy/aws/upload-backup.sh` with mode 0111. The "no extra files" and "same as src/" checks still apply.
  - `TestAC60QA068TheEnvTemplates` now also accepts keys read by `src/deploy/aws/*.sh`.
  - Every other assertion is unchanged.

| AC | Tests | Result |
|---|---|---|
| AC-62 | `TestAC62QA070*` (6 functions), the developer's `TestAC62EveryStoreOfAnOrganisationsDataIsInThailand` and `TestAC62UploadBackupCopiesADumpOnlyToTheBucketInBangkok`: 46 tests | pass |
| AC-60 (this ticket's part) | `TestAC60QA070TheDatabase`, `TestAC60QA070TheServerAutoRecovers`, `TestAC60QA070TheParametersHaveTheRecommendedDefaults`, `TestAC60TheHostingRecoversFromAFailedServer` | pass |
| AC-60 (release carries aws/) | `TestAC60QA068TheReleaseArchive/AC-60/{amd64,arm64}/AC-60/the_archive_holds_bin/vein-api,_web/,_deploy/_and_VERSION,_the_scripts_executable` | **fail** (expected) |

**Blocking findings:**
1. AC-60, Plan 6 Task 7 ("The release now carries `aws/`"): the archive should hold `deploy/aws/{pilot.json,deploy-stack.sh,upload-backup.sh}` with the scripts executable. It holds none of them, because `build-release.sh` is unchanged (plan deviation 1). This is your decision applied, not a regression. Evidence, for both amd64 and arm64:
   `vein068_qa_acceptance_test.go:267: deploy/aws/pilot.json is missing or not a regular file`, the same for `deploy-stack.sh` and `upload-backup.sh`, plus the line-290 "differs from src/deploy/aws/..." follow-on for each.
   - For the developer's next round:
     - `build-release.sh`: copy `aws/` and `chmod 0755` the two scripts.
     - `owner.env.example`: point back to `/opt/vein/current/deploy/aws/upload-backup.sh` and add a commented `#VEIN_BACKUP_BUCKET=`.
     - README: drop the manual copy step.
   - `TestAC60QA068TheEnvTemplates` passes today only because that key is not in the template yet. It will accept the key once added.

**Regressions:** None.

**Coverage check:** `Check: FAIL (VEIN-070 AC-60 fail)`. AC-60 has 149 passing and 5 failing tests, all 5 in `TestAC60QA068TheReleaseArchive`; AC-62 has 46 passing. Nothing was skipped.

**Line coverage:** not a gate.
- vein-api: not reported, because its package failed.
- 74–80%: notice 74.3%, testdb 74.8%, rbac 79.2%.
- 80–90%: sheet 80.6%, line 81.8%, audit 83.3%, auth 84.3%, shifttype 86.4%, httpapi 87.6%.
- 90% and up: roster 90.0%, rosterimport 90.1%, db 90.5%, people 91.3%, org 94.0%, track 95.2%, eligibility 96.1%, names 100%, staffimport 100%.

**Things the plan does not define (reported, not asserted):**
- With versioning on, an expired dump stays as an old version for another 7 days (`NoncurrentVersionExpiration` 7), so it really lasts about `DumpRetentionDays` + 7 days. `DumpRetentionDays` allows 7 to 400.
- If the stack is deleted, the bucket and its dumps are kept (`DumpBucket` has DeletionPolicy and UpdateReplacePolicy Retain).
- Neither security group sets outbound rules, so all outbound traffic is allowed by default.
- The database is in one zone only (`MultiAZ: false`).
- The secrets use Secrets Manager's default AWS-managed key.
- `deploy-stack.sh`: reading the script, a failed deploy stops it before `describe-stacks` because of `set -e`. I did not test this.
- `pilot.json` matches the plan's JSON exactly; the only diff is the code-fence line.


## Feedback

### Round 1

QA: FAIL, on the one assertion the orchestrator asked QA to add (the release must carry `deploy/aws/`, as the plan says). Code review: `code-improver` over a289dc3..6777d7b (notes kept outside the repo). Triage by the orchestrator:

**Blocking:**
1. QA FAIL: `build-release.sh` does not ship `deploy/aws/`. Fix: copy `aws/` into the release with the two scripts 0755; point `owner.env.example` at `/opt/vein/current/deploy/aws/upload-backup.sh` with a commented `#VEIN_BACKUP_BUCKET=` line; drop the README's manual copy step.
2. `pilot.json` `ServerImageId` is an SSM "latest" parameter, which CloudFormation re-resolves on every update, so a routine redeploy after AWS publishes a new image replaces the only server and destroys its disk (local dumps, certificates, `/etc/vein`). Fix: a plain `AWS::EC2::Image::Id` parameter with no default; the runbook's (human) step looks the current AL2023 arm64 image up once in ap-southeast-7 and passes it on every deploy. This changes an assertion in QA's `vein070_qa_acceptance_test.go` (the image default), so the developer holds it uncommitted and QA updates its own test first.
3. `pilot.json` pins `DatabaseEngineVersion` 17.10 while `AutoMinorVersionUpgrade` is true, so after RDS upgrades the minor version the next stack update asks for a downgrade and fails. Fix: `AutoMinorVersionUpgrade: false`, and a runbook step for deliberate minor upgrades (change the parameter, redeploy).
4. `pilot.json` `ServerRole` can read the RDS master secret, so any process on the host, a compromised vein-api included, can fetch the admin's credentials through the instance metadata and bypass row-level security. Fix: drop the master secret from the role; the admin runs `sql/roles.sql` once with an operator's own credentials through Session Manager, as a (human) runbook step. This changes QA's least-privilege assertion (three passwords to two), so it is held with item 2.

**Ride-along:**
5. `OwnerPassword` and `AppPassword`: `DeletionPolicy` and `UpdateReplacePolicy` Retain, so a stack deletion does not orphan the retained database and bucket.
6. `DumpBucket` lifecycle: `AbortIncompleteMultipartUpload` after 1 day.
7. `Server.MetadataOptions`: `HttpPutResponseHopLimit: 1`.

**Non-blocking** (recorded for VEIN-072 and the story review): termination protection on the stack (a runbook step rather than a third call in `deploy-stack.sh`, whose calls QA pins); `--` before the dump path in `upload-backup.sh` (the path comes from `backup.sh`; QA pins the call); the maintenance window sits next to the nightly dump time; the region check in `hosting_test.go` reads only lines starting with `aws `. QA observations: an expired dump lingers 7 more days as a noncurrent version; outbound traffic is unrestricted; the database is single-zone; the secrets use the AWS-managed key.

### Round 2

QA round 2: PASS (`a347d48` updates QA's own two assertions to the decided behaviour; the full suite and the coverage check pass with the held change in place). Verified by the orchestrator: the held change matched the developer's saved diff, the full suite passes on it (`go test -race -count=1 ./...` every package ok), and it is committed as `e61b759`; the coverage check for VEIN-070 passes (AC-60 and AC-62 pass). Blocking items 1 to 4 and ride-alongs 5 to 7 are fixed. No blocking items remain.

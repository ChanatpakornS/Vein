---
id: VEIN-070
title: Define the pilot's hosting in Bangkok
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 7)
acs: [AC-62, AC-60]
deferred: []
depends_on: [VEIN-069]
status: qa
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


## QA

Pending.

## Feedback

None yet.

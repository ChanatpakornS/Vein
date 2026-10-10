---
id: VEIN-068
title: Package a release and run it under systemd
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 5)
acs: [AC-60]
deferred: []
depends_on: [VEIN-067]
status: qa
---

# VEIN-068 — Package a release and run it under systemd

## Goal

Package a release and run it under systemd.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-60 | See the plan, Task 5 | Host recovery and watching → VEIN-070, VEIN-071 |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 5.

## Implementation

### Round 1

VEIN-068 is built and committed, not pushed. All three checks pass, and VEIN-064 to VEIN-067's tests, QA's acceptance files included, still pass. Test first: `deploy_test.go` failed because the unit and template files did not exist yet, then passed once they were written.

**Commits:** `e1d3cf9` VEIN-068 feat: package a release and run it under systemd

**Files:**
- /home/user/Vein/.gitignore (adds `/dist/`)
- /home/user/Vein/src/deploy/README.md (Release and Install sections)
- /home/user/Vein/src/deploy/build-release.sh (mode 100755)
- /home/user/Vein/src/deploy/install.sh (mode 100755)
- /home/user/Vein/src/deploy/owner.env.example
- /home/user/Vein/src/deploy/vein.env.example
- /home/user/Vein/src/deploy/systemd/vein-api.service
- /home/user/Vein/src/deploy/systemd/vein-migrate.service
- /home/user/Vein/src/deploy/systemd/vein-backup.service
- /home/user/Vein/src/deploy/systemd/vein-backup.timer
- /home/user/Vein/src/server/cmd/vein-api/deploy_test.go (`TestAC60TheServiceRestartsWheneverItStops`, `TestAC60TheDatabaseIsBackedUpEveryNight`, `TestAC60TheShippedSettingsStartTheServer`, 7 subtests named `AC-60/...`)

**Checks:**
- `cd src/server && gofmt -l .` → printed nothing; `go vet ./...` → exit 0; `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-068 --check` → exit 0, AC-60 pass (53 tests), Check: PASS.
- `systemd-analyze verify --root=<scratch root>` (systemd 255) on all four units → exit 0, printed nothing. Nothing was installed or started. A deliberately broken copy did print a warning, so a clean run means something. `systemd-analyze calendar '*-*-* 02:30:00 Asia/Bangkok'` → next run 19:30 UTC, which is 02:30 in Bangkok.
- `dash -n` on all four `src/deploy/*.sh` → each parses. shellcheck is not installed.
- `src/deploy/build-release.sh amd64` → exit 0. `sha256sum -c` → OK. The archive holds `bin/`, `web/`, `deploy/` (scripts, `sql/`, `systemd/`, templates, README) and `VERSION`.
- The binary from the archive is static. `vein-api version` printed `vein-api f9603fd-dirty`. Served on 127.0.0.1:18089 with `PGPASSFILE` and the archive's `web/`: `/healthz` → 200 `{"status":"ok"}`, `/` → 200, JSON start-up line, clean exit on SIGTERM. Afterwards I removed `dist/` and the scratch files.
- Step 2 (web) skipped: no web file changed. The release build did regenerate `src/web/out`, which git ignores.
- No `vein_scratch_%` roles or databases are left (both counts 0).

**Plan deviations:**
1. **`deploy_test.go` cache directory:** in the HTTPS settings subtest, `readTLSSettings` creates and probes its cache directory. Run with the template's value as the plan has it, the test would have created `/var/lib/vein/tls` on this machine (we run as root). The test now checks that `VEIN_TLS_CACHE_DIR` is `/var/lib/<StateDirectory>/tls`, matching `vein-api.service`'s `StateDirectory=vein`, then points the probe at `t.TempDir()`. Every assertion the plan has is kept.
2. **README diff did not apply:** the README had changed in VEIN-066/067. I appended the plan's Release and Install text unchanged and added two things:
   - a paragraph in the human install step: keep the Let's Encrypt lines commented out until the user approves it, and set `VEIN_BACKUP_KEEP` as the Backups section says;
   - a paragraph naming the tests, the `systemd-analyze` check, and that no test runs `install.sh`.
3. **Comments added to the templates:**
   - `vein.env.example`: the `VEIN_TLS_CACHE_DIR` and `VEIN_ACME_EMAIL` lines stay set, because the test needs them, but a comment says to comment them out until Let's Encrypt is approved. Without this the template would contradict the README's HTTPS section.
   - `owner.env.example`: a comment marks `VEIN_BACKUP_KEEP=7` as the recommended default until the user decides retention. It stays a parameter.

   Everything else matches the plan's text exactly.

**Not done:**
- `install.sh` has never run, because it creates users and writes `/opt`, `/etc` and systemd's units. Its first run is a (human) step in the runbook, as the plan says.
- `build-release.sh arm64` was not built; only amd64 was.
- `shellcheck` was not run because it is not installed.


## QA

Pending.

## Feedback

None yet.

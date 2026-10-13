---
id: VEIN-068
title: Package a release and run it under systemd
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 5)
acs: [AC-60]
deferred: []
depends_on: [VEIN-067]
status: done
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


### Round 2

All six blocking items and all four ride-alongs (7–10) are fixed and committed in one commit, not pushed. Every check passes, QA's acceptance file included, and it is unedited. No fix conflicted with a QA test, so nothing was left uncommitted.

**Commits:** `0063296` VEIN-068 fix: roll back a failed migrate, keep the live release, refuse unfinished settings, bound the one-shots

**Files:**
- /home/user/Vein/src/deploy/install.sh
- /home/user/Vein/src/deploy/build-release.sh
- /home/user/Vein/src/deploy/systemd/vein-migrate.service
- /home/user/Vein/src/deploy/systemd/vein-backup.service
- /home/user/Vein/src/deploy/README.md (Release and Install sections, roll back, the test paragraph)
- /home/user/Vein/.gitignore (outside `src/`; feedback item 10 names it)
- /home/user/Vein/src/server/cmd/vein-api/install_test.go (new)
- /home/user/Vein/src/server/cmd/vein-api/build_release_test.go (new)

**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok. This includes `vein068_qa_acceptance_test.go`, which builds the real amd64 and arm64 releases and runs `sha256sum -c` and its `systemd-analyze verify`.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-068 --check` → exit 0. AC-60: 131 tests pass, 0 skipped. Check: PASS.
- `systemd-analyze verify --root=<scratch>` on all four units → exit 0, printed nothing. A control copy with a bad `TimeoutStartSec` was reported, so a clean run means something.
- `dash -n` on `install.sh` and `build-release.sh` → both parse. shellcheck is not installed.
- After the tests, nothing on the host changed:
  - there is no `/etc/vein`, `/opt/vein`, `/var/backups/vein` or `/etc/systemd/system/vein-*`;
  - there is no `vein` or `vein-owner` user;
  - there is no `dist/`;
  - 0 `vein_scratch_%` roles and 0 such databases.

**Feedback addressed:**
1. **Failed migrate** → `current` points back at the release it pointed at before. On a first install, `current` is removed. If a same-version release had been moved aside, it is put back. Tests: `TestAC60InstallShRollsBackAFailedMigrate`, 3 subtests.
2. **Same-version rerun or in-place rollback** → install.sh compares the release's real path (`pwd -P`) with the target and skips the copy when they match. Otherwise the old directory is moved to `.old` and removed only after migrate succeeds. Tests: `TestAC60InstallShKeepsTheLiveRelease`, 4 subtests (rerun from `releases/v1`, rerun through `current`, roll back to v1, a rebuilt v1).
3. **umask and env file modes** → `umask 022`, `/opt/vein` and `/opt/vein/releases` are created 0755, and the copied release gets `chmod -R u+rwX,go+rX,go-w`. Both env files are set to root:root 0600 on every run. Tests: `TestAC60InstallShIgnoresRootsUmask` (run under umask 077 from a release whose files are 0600/0700; a hand-made 0644 `vein.env` owned by vein is set back).
4. **Placeholders and pgpass files** → before `current` moves, install.sh refuses:
   - a `<...>` on a line that is not a comment;
   - each env file's `PGPASSFILE` when it is unset or missing, not owned by its unit's user, or not mode 600 or 400.
   
   Tests: `TestAC60InstallShRefusesUnfinishedSettings`. The cases are placeholders in each file, a placeholder in a comment, modes 0644, 0640 and 0604, the wrong owner (root, or vein for the owner's file), a missing file, and 0400 accepted.
5. **One-shot timeouts** → `TimeoutStartSec=15min` on migrate and `2h` on backup, plus `UMask=0077` on both. Test: `TestAC60TheOneShotsCannotHang`.
6. **sha256sum missing** → falls back to `shasum -a 256`, sets `COPYFILE_DISABLE=1` for tar, and an EXIT trap (with HUP, INT and TERM traps) removes the stage, plus the archive and checksum on failure. Tests: `TestAC60BuildReleaseOnAnyMaintainersMachine`. One subtest builds with `sha256sum` absent from PATH: the checksum line is exact and `sha256sum -c` accepts it. Another shows a failed build leaves `dist/` empty.
7. **Executable bits** → the stage gets `chmod 0755` on the binary and the three scripts, plus a mode normalisation. Test: scripts checked out 0644 still ship 0755.
8. **Restart check** → after the restart, install.sh runs `sleep 3`, then `systemctl is-active --quiet vein-api.service`. If it is not active, it exits 1 and points at `journalctl -u vein-api`. Test: a subtest in `TestAC60InstallShInstallsAndRunsARelease`.
9. **One-shot hardening** → empty `CapabilityBoundingSet=`, `PrivateDevices`, `ProtectKernelTunables`, `ProtectKernelModules`, `ProtectControlGroups` and `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`, all checked by the same unit test.
10. **Filled-in env files** → `.gitignore` adds `/src/deploy/*.env`. I checked that a stray `src/deploy/x.env` stays untracked.

The non-blocking items were left alone.

**Plan deviations:**
1. **How install.sh is tested.** A root prefix would have broken QA's pinned literal lines: `install -d -m 0700 -o vein-owner -g vein-owner /var/backups/vein` and `install -m 0600 -o root -g root "$release/deploy/$f.example" "/etc/vein/$f"`. A prefix also cannot make `install -o vein` work without the users existing on the host. So install.sh keeps its real paths, and the tests run it in `unshare --mount --propagation private`:
   - `/opt` and `/var/backups` are bind-mounted from scratch directories;
   - `/etc` is an overlay whose writes land in a scratch upper directory;
   - `systemctl`, `useradd` and `sleep` are stubs on PATH;
   - a guard exits 99, before install.sh runs, unless marker files show the scratch mounts are in place.
   
   These tests need Linux and root, and skip otherwise (for example on macOS). Here they run.
2. **`build_release_test.go` stubs the toolchain.** It runs the real `build-release.sh` with stub `go`, `pnpm` and `git`, so it takes seconds. QA's test still does the real builds.
3. **Small additions beyond the listed fixes, in the same spirit:**
   - `umask 022` and mode normalisation in `build-release.sh`. `cp -R` keeps a source file's 0600 whatever the umask, so a checkout made under umask 077 would otherwise ship files vein cannot read.
   - install.sh moves the env-file and pgpass checks before the release copy, so a refused run changes nothing under `/opt/vein`.

**Not done:**
- install.sh has still never run on a real systemd host. Its first real run is the (human) go-live step.
- shellcheck was not run because it is not installed. Only `dash -n` was.

## QA

### Round 1

**Verdict:** PASS

All of AC-60 that this ticket covers passes: the service restarts whenever it stops, the backup runs every night, and the shipped settings start the server. The developer's claims from plan Task 5 also hold, and this now includes an arm64 build, which the developer had not done. The full suite passes, no test is skipped, and the coverage check passes.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 19 packages ok
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-068 --check` → exit 0

**Tests added:** these are in `/home/user/Vein/src/server/cmd/vein-api/vein068_qa_acceptance_test.go`, commit `36e4f7b` (not pushed). It is the only file committed.
- `TestAC60QA068TheReleaseArchive`: builds the release for amd64 and arm64. Each build runs the real `build-release.sh` from a copy of `src/deploy` in a temp folder, so `dist/` never lands in the repo. It reads the actual git version through `GIT_DIR`/`GIT_WORK_TREE`.
- `TestAC60QA068TheUnits`
- `TestAC60QA068TheBackupTimer`
- `TestAC60QA068TheEnvTemplates`
- `TestAC60QA068BuildReleaseRefusesABadArchitecture`

| AC | Tests | Result |
|---|---|---|
| AC-60 restarts whenever it stops | `TestAC60QA068TheUnits/AC-60/vein-api restarts 2 seconds after any stop...`: `Restart=always`, `RestartSec=2`, `StartLimitIntervalSec=0` under `[Unit]` and no `StartLimitBurst`, `TimeoutStopSec=20` against the server's own 10s shutdown, `KillSignal=SIGTERM`. Plus the developer's `TestAC60TheServiceRestartsWheneverItStops` | pass |
| AC-60 hardening and users | `.../vein-api holds only CAP_NET_BIND_SERVICE under systemd's sandboxing`: `User`/`Group` are `vein`, only `CAP_NET_BIND_SERVICE` in both capability settings, all the Protect*/Private*/NoNewPrivileges settings, `UMask=0077`, `StateDirectory=vein`, no ReadWritePaths, and the TLS cache dir sits under `/var/lib/vein/`. Also `.../vein-api reads vein.env and connects as vein_app...`, `.../vein-migrate runs vein-api migrate once, as vein-owner...`, `.../vein-backup runs backup.sh once, as vein-owner...`, `.../the owner's settings connect as vein_owner, roles.sql's default owner`, `.../install.sh creates the users the units run as...` | pass |
| AC-60 nightly backup | `TestAC60QA068TheBackupTimer`: `OnCalendar` is exactly `*-*-* 02:30:00 Asia/Bangkok` and `Persistent=true`. Run under `TZ=UTC`, `systemd-analyze calendar --iterations=3` gives 19:30 UTC on three days in a row, each one 24h apart and each 02:30:00 in Bangkok. Plus the developer's `TestAC60TheDatabaseIsBackedUpEveryNight` | pass |
| AC-60 shipped settings start the server | `TestAC60QA068TheReleaseArchive/AC-60/amd64/AC-60/the release serves the app and the API with the shipped settings`. This runs the binary from the release archive with `vein.env.example` filled in, connected as `vein_app` to the test database. The password is only in a PGPASSFILE, not in the URL, and the TLS lines are commented out as the README says. Results: `/healthz` gives 200 `{"status":"ok"}`, `/` returns the release's own `web/index.html`, every log line is JSON, the start-up line carries the stamped version, SIGTERM exits 0, and the password never appears on stderr. Plus the developer's `TestAC60TheShippedSettingsStartTheServer` | pass |
| AC-60 archive and checksum (amd64, arm64) | `.../dist holds the archive and its checksum, and nothing else` (also checks git ignores `dist/`), `.../the checksum file is sha256sum's line... sha256sum -c accepts it`, `.../the archive holds bin/vein-api, web/, deploy/ and VERSION, the scripts executable`. That last one requires exactly the expected files, `deploy/*` identical to `src/deploy`, `web/` matching `src/web/out`, executable bits on `vein-api`, `backup.sh`, `restore.sh` and `install.sh`, and no symlinks | pass, both arches |
| AC-60 static binary and version stamp | `.../vein-api is a static, stripped Linux <arch> binary...`: ELF machine is x86-64 or AArch64, no `PT_INTERP`/`PT_DYNAMIC`, no `.symtab`, build info shows `GOOS=linux`, `GOARCH=<arch>`, `CGO_ENABLED=0`, `-trimpath=true`, and the repo path is not in the binary. `.../VERSION is git describe's version` and `.../the binary is stamped with git describe's version`: the version string is in the binary, and on amd64 `vein-api version` prints `vein-api <version>` | pass, both arches |
| AC-60 units are valid | `.../systemd-analyze verify accepts the units against the release's layout`: a temp root with `/opt/vein/current` pointing at the unpacked archive gives exit 0 and no output. A control unit with `Restart=sometimes` is reported, so a clean run means something | pass, both arches |
| AC-60 env templates | `TestAC60QA068TheEnvTemplates/AC-60/{vein,owner}.env.example`: plain `KEY=VALUE` lines with no quotes, `$`, backslashes or spaces, and no duplicate keys. Every key is read by vein-api's Go code or `backup.sh`. Secret-like keys are commented out and empty. No URL carries a password, hosts are placeholders, no long tokens, only the four known `<...>` placeholders, and the pgpass example lines say `<password>` | pass |
| AC-60 bad architecture | `TestAC60QA068BuildReleaseRefusesABadArchitecture`: no argument, `""`, `386`, `x86_64`, `aarch64`, `ARM64`, `arm`, `" amd64"`, `"amd64 "`, `amd64;true` and `../amd64` each exit 2 with exactly `usage: build-release.sh amd64\|arm64` on stderr, nothing on stdout, and no `dist/` created | pass |

**Blocking findings:** None.

**Regressions:** None.

**Coverage check:** `Check: PASS` (AC-60: 96 tests pass; pass 1 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0)

**Line coverage:**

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
| testdb | 74.8% |
| track | 95.2% |

**Not verified:**
- **arm64 binary not run.** There is no qemu on this machine, so for arm64 I checked the ELF machine type, the build info and the version string inside the binary only.
- **`install.sh` never ran.** Running it would touch the real system. I only checked its text: it creates the users the units run as, makes `/var/backups/vein` mode 0700 owned by vein-owner, and installs the env files as root's, mode 0600.
- **Migrate as the owner not run.** Locally the owner role is `vein`, not `vein_owner`, so the owner's settings were checked statically only, against `roles.sql`'s default owner name.

**Things the plan doesn't define (what actually happens):**
1. **Extra arguments are ignored.** `build-release.sh amd64 extra` starts a normal build. From reading the script; not run.
2. **The version-stamp flag isn't recorded in the binary.** `go build -trimpath` leaves `-ldflags` out of the build info, so you can't confirm the stamp that way. My test reads the version from the binary itself and from `vein-api version` instead.
3. **The migrate and backup units are much less sandboxed than the API.** `systemd-analyze security --offline` scores them 8.3 "EXPOSED", against 4.7 "OK" for the API. They have exactly the hardening the plan lists, so I'm reporting this, not counting it as a failure.
4. **Two consequences of the README's "comment out the TLS lines until Let's Encrypt is approved" step:**
   - The server then serves plain HTTP on its default `:8080`, not on 80.
   - With a real domain set, cookies are still marked Secure, which browsers won't send over plain HTTP. So sign-in probably won't work in that interim setup.

   Neither is in this ticket's scope. Worth a look before go-live.
5. **`vein-backup.service` doesn't set `VEIN_PG_BIN`.** So `backup.sh` takes `pg_dump`/`pg_restore` from the default PATH.

**Cleanup:** no `dist/` in the repo, 0 `vein_scratch_%` roles and databases, and the working tree is clean apart from the commit. The release builds regenerated `src/web/out`, which git ignores, as the real script does. Nothing was installed or started, and nothing was pushed.


## Feedback

### Round 1

QA: PASS. Code review: `code-improver` over f9603fd..e1d3cf9 (notes kept outside the repo). Triage by the orchestrator:

**Blocking** (correctness, with a realistic path):
1. `install.sh`: when migrate fails, `current` stays on the new release while the old process serves, so the next crash restart or reboot runs the new binary against an unmigrated schema. Fix: point `current` back at the previous release before exiting.
2. `install.sh`: reinstalling the same version, or running it from an installed release to roll back, deletes the live release (`rm -rf "$target"` while `current` points at it; a copy onto itself). Fix: skip the copy when the source is the target; otherwise move the old directory aside and remove it only after `current` is switched.
3. `install.sh`: depends on root's umask (under `umask 077` the release is root-only and the service cannot exec), and never repairs the mode of an env file that already exists. Fix: `umask 022`; create `/opt/vein` explicitly at 0755; set root:root 0600 on both env files on every run.
4. `install.sh`: a rerun with the placeholders still in the env files goes on to migrate (then hits item 1); a pgpass file that is not 0600 or not owned by its user is silently ignored by libpq. Fix: refuse env files that still hold a `<...>` placeholder, and check each pgpass file's owner and mode, before switching `current`.
5. `vein-migrate.service` and `vein-backup.service`: oneshots with no start timeout, so a migration stuck on a lock hangs `install.sh`, and a hung dump blocks every later nightly backup. Fix: `TimeoutStartSec=15min` (migrate) and `TimeoutStartSec=2h` (backup), plus `UMask=0077` on both.
6. `build-release.sh`: `sha256sum` is missing on stock macOS, the platform CLAUDE.md names, so the build aborts after the tarball and leaves the stage directory. Fix: fall back to `shasum -a 256` (same line format), set `COPYFILE_DISABLE=1` for tar, and remove the stage directory on exit with a trap.

**Ride-along:**
7. `build-release.sh`: `chmod 0755` the binary and the deploy scripts in the stage, so a lost executable bit in git cannot ship.
8. `install.sh`: after restarting, check `systemctl is-active vein-api.service` before saying it is running.
9. `vein-migrate.service` and `vein-backup.service`: add `PrivateDevices=yes`, an empty `CapabilityBoundingSet=`, `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`, and the kernel protections; neither needs a capability.
10. `.gitignore`: ignore `src/deploy/*.env` so a filled-in copy is never committed.

**Non-blocking** (recorded for the story review or VEIN-072): a reproducible archive (sorted entries, fixed mtimes, `gzip -n`) and refusing a `-dirty` tree; pruning old releases; further vein-api hardening (`SystemCallFilter` and the like), which needs a real start test; `Restart=always` with `RestartSec=2` and no start limit (QA pins this); the first backup after a fresh install is up to a day away; `vein-backup.service` sets no `VEIN_PG_BIN`. QA observation for go-live (VEIN-072): with the TLS lines commented out until Let's Encrypt is approved, the server serves plain HTTP on :8080 while cookies are still Secure, so sign-in would not work in that interim setup.

### Round 2

Verified by the orchestrator on 0063296: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` every package ok (QA's VEIN-068 tests unedited and passing), coverage check for VEIN-068 passes, and the host is unchanged afterwards (no `/etc/vein`, `/opt/vein`, `/var/backups/vein`, `vein` user or `dist/`; no `vein_scratch_%` roles or databases). Blocking items 1 to 6 and ride-alongs 7 to 10 are fixed. No blocking items remain. Recorded: the install.sh tests need Linux and root (they run it inside a private mount namespace) and skip elsewhere, so a non-root CI runner will not exercise them.

# Vein M1 Plan 6 — Pilot Hosting Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after VEIN-063. Steps use checkbox (`- [ ]`) syntax for tracking. Steps marked **(human)** touch real accounts, money, DNS or secrets: no agent runs them; the person who holds the credentials does.

**Goal:** Stage 1 can run for a pilot ward. The repository then holds
everything a person with the AWS account needs to put Vein live in
Bangkok and keep it there:
- CI runs every check on every push and builds each passing commit on
  `main` into a release;
- a release is one archive that installs on a Linux server under systemd,
  serves HTTPS with its own certificates and restarts whenever it stops;
- production database roles need no superuser, and the serving process
  never holds the owner's password;
- the database has point-in-time recovery, a nightly dump in the same
  region, and a restore that a test proves;
- a CloudFormation stack in `ap-southeast-7` (AWS Asia Pacific (Thailand),
  Bangkok) holds every store of an organisation's data, and a test fails
  if any of it could land in another region (AC-62);
- a health check from outside emails within two minutes of an outage, and
  a script reports each month's availability against 99.5% (AC-60);
- a go-live runbook puts the human steps in order.

Running the stacks, buying the domain, holding the credentials and
measuring the first month are the human's, and the plan marks each.

**Architecture:**
- **One server, one managed database, no proxy.** `vein-api` runs on one
  EC2 instance (`t4g.small`, arm64, Amazon Linux 2023) under systemd and
  terminates TLS itself. It gets a Let's Encrypt certificate for each
  organisation's address on first use, through
  `golang.org/x/crypto/acme/autocert`, a package of a module `go.mod`
  already requires. PostgreSQL 17 is RDS (`db.t4g.micro`, single zone,
  encrypted, not public). No load balancer, container or Node process.
- **Two roles, two system users.** `sql/roles.sql` creates the owner
  (`vein_owner`, no superuser) and `vein_app` as a managed server's admin
  can. The system user `vein` serves as `vein_app`. `vein-owner` migrates
  and backs up as the owner. Passwords live only in `PGPASSFILE` files, one
  per user, never in a URL or the serving process's environment.
- **Backups twice over.** RDS keeps point-in-time recovery
  (`DatabaseBackupDays`, default 14). `backup.sh` dumps nightly at 02:30
  Bangkok time, keeps 7 on the server and copies each to an encrypted S3
  bucket in the same region (`DumpRetentionDays`, default 35).
  `restore.sh` restores a dump into an empty database, and a test proves
  the round trip on a production-shaped database.
- **Availability by restart, recovery and watching.**
  - systemd restarts `vein-api` 2 seconds after any stop, with no limit;
  - CloudWatch alarms move the instance off a failed host and reboot a
    hung one;
  - a Route 53 health check of `/healthz`, which answers 503 without the
    database, emails within 2 minutes;
  - `availability.sh` turns the check's hourly averages into the month's
    percentage.
- **Region by construction.** `aws/pilot.json` refuses any region but
  `ap-southeast-7`; its scripts name `--region ap-southeast-7` on every
  call. A test fails on any other region, an unreviewed resource type, an
  unencrypted store or a cross-region copy. The one stack outside Bangkok,
  `aws/monitor.json` in `us-east-1` (Route 53's metrics live only there),
  holds a health check, an alarm, an email topic and the budget, and a test
  keeps it to those.
- **Infrastructure as reviewed files.** CloudFormation in JSON, so Go's
  standard library reads it in tests: no Terraform and no YAML library.
  Every script and unit is plain POSIX `sh` or systemd.

**Tech stack:** as Plan 5: Go 1.25, pgx v5 and PostgreSQL 16 or newer;
Next.js 16 static export, unchanged. **No Go or npm package is added**;
`go.mod` and `pnpm-lock.yaml` do not change. Each new outside dependency
needs the user's approval (open questions 6 to 9):
- four GitHub-owned Actions, pinned by commit SHA (Task 6):
  `actions/checkout`, `actions/setup-go`, `actions/setup-node`,
  `actions/upload-artifact`;
- the PostgreSQL project's apt repository in CI, for PostgreSQL 17's
  client programs (Task 6);
- Let's Encrypt, as the certificate authority (Task 4);
- AWS: EC2, RDS, S3, Secrets Manager, CloudWatch, Systems Manager, Route
  53 health checks, SNS and Budgets (Tasks 7 and 8).

**Read first:**
- Story: [`docs/stories/2026-10-03-vein-m1-design.md`](../stories/2026-10-03-vein-m1-design.md)
  (AC-60, AC-62; open risk 7, in-country data).
- Roadmap: [`docs/plans/2026-10-03-vein-m1-roadmap.md`](2026-10-03-vein-m1-roadmap.md).
- Plan 5, whose conventions this plan keeps:
  [`2026-10-09-vein-m1-plan-5-listing-line.md`](2026-10-09-vein-m1-plan-5-listing-line.md).
- The gate waiver: [`docs/raw/2026-10-04-m1-gate-waiver.md`](../raw/2026-10-04-m1-gate-waiver.md).
- `src/server/README.md`: the commands, the settings and the tenancy
  rules; `db.OpenApp` refuses any role row-level security does not
  restrict.
- Standards: `.claude/skills/go-standards/SKILL.md` and
  `.claude/skills/sql-standards/SKILL.md`. No skill file exists for shell,
  JSON, YAML or systemd units: follow the existing scripts' style, and run
  `shellcheck -s sh` where it is installed.

**Conventions:**
- Run Go commands from `src/server/` unless a step says otherwise.
- Database tests need PostgreSQL on `127.0.0.1:55432`, as
  `src/server/README.md` says. From Task 2, the tests of the deployment
  scripts also need PostgreSQL's client programs, `psql`, `pg_dump` and
  `pg_restore`, at least as new as the server: from `VEIN_PG_BIN`, such as
  `/usr/lib/postgresql/17/bin`, or `PATH`. Without them those tests skip.
  With `VEIN_TEST_REQUIRE_PG_TOOLS=1`, as CI sets, they fail. Run them
  with it, so a skip never passes for proof.
- A test that proves an AC carries its id: `TestAC60…` or a subtest
  `AC-60/…`.
- The tests of `src/deploy` live in `cmd/vein-api` and read the files by
  relative path (`../../../deploy`), as the error-text guard reads
  `src/web`.
- Every script is POSIX `sh`, `set -eu`, and executable (`chmod +x`, which
  git keeps).
- No secret in the repository, a URL, a command line or a log. The
  templates hold `<placeholders>`.
- New files are given in full. Changed files are given as the diff against
  the task before; it applies with `git apply` from the repository root.
- Commit after every task. Each commit subject starts with the task's
  ticket id, followed by the message the task gives.

**Branch:** the M1 story branch the session assigns. Never commit to
`main`.

**Verification:** every code block below was written and run in a
throwaway clone of the repository at VEIN-063's state, task by task, on
PostgreSQL 16.15 with its client programs
(`VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1`).
- **Go:** after each task, `gofmt -l`, `go vet ./cmd/vein-api` and
  `go test ./cmd/vein-api` passed. After Task 9 the whole suite passed
  with `-race`, 19 packages, no test skipped. `go.mod` and `go.sum` did not
  change.
- **Web:** no web file changes. At VEIN-063's state `pnpm format:check`,
  `lint`, `typecheck`, `test:json`, `build`, `check:api` and `test:e2e`
  (42 Playwright tests, Chromium 1194) passed.
- **Scripts and units:**
  - `shellcheck -s sh` (0.11, from a scratch virtualenv) passed on every
    script;
  - `systemd-analyze verify` (systemd 255), in a scratch root holding the
    system's units, passed on all four units;
  - the timer's `OnCalendar` was checked with `systemd-analyze calendar`.
- **Releases:** `build-release.sh amd64` and `arm64` built. The amd64
  binary from the archive, with `VEIN_WEB_DIR` at the archive's `web/` and
  `PGPASSFILE` holding the password, served the app and `/healthz` and
  reported its version.
- **CI:** `actionlint` 1.7.12, with shellcheck, passed on `ci.yml`. Its
  coverage step and its failed-test printer ran locally on the suite's
  `go test -json` output. The coverage step passed with stand-in Plan 6
  tickets marked done: AC-60 counted 27 passing tests, AC-62 counted 6.
  The action pins are the tags' commits from `git ls-remote`, and their
  inputs were read from each action's `action.yml` at that commit.
- **CloudFormation:** `cfn-lint` 1.57.2 passed on `pilot.json` for
  `ap-southeast-7` and on `monitor.json` for `us-east-1`. It checks
  resource schemas and engine versions for the region, not the rules.
- **Unverified**, because no agent may touch AWS, GitHub's runners, Let's
  Encrypt or a real server:
  - a run of `ci.yml` on GitHub, including the PostgreSQL apt repository
    script on `ubuntu-24.04` and `docker compose` there;
  - `install.sh` on a real server (it creates users and writes `/opt`,
    `/etc` and systemd's units);
  - deploying either stack, the `OnlyInThailand` rule with
    `Ref: AWS::Region`, `t4g` and RDS PostgreSQL `17.10` in
    `ap-southeast-7`, and `dnf install postgresql17` on Amazon Linux 2023;
  - getting a certificate from Let's Encrypt. The tests use a self-signed
    certificate, and a host policy that refuses before any ACME call;
  - the AWS CLI calls in the scripts. The tests replace `aws` with a
    stand-in that records its arguments.

  Each is a **(human)** step or the first CI run, and the runbook says
  what to check.
- **Reproduction:** applying this document's blocks in order to a fresh
  clone at VEIN-063 (new files written, `chmod +x` on the scripts, diffs
  through `git apply`) reproduced the verified tree exactly. The failing
  runs of each red step were not recorded; the expected failures are the
  compile errors that the missing names cause, or the missing files the
  tests read.

---

## Decisions

Under the gate waiver of 2026-10-04, the orchestrator adopts the
recommended answer of each decision and records it. The decisions marked
**user** wait for the product owner's answer before the tasks that depend
on them start (Tasks and tickets).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | Where does CI run? | **GitHub Actions, one job on `ubuntu-24.04`, on every push to any branch**, running exactly the checks the workflow runs by hand, with `docker compose` for PostgreSQL 17. GitHub's own actions only, pinned by commit SHA. **user** (open question 6) | The repository is on GitHub; one job needs no artifact passing; pinning by SHA stops a moved tag from changing what runs. |
| D2 | Does the error-text guard move to CI (Plan 4, open question 10)? | **No: it stays a Go test that reads `src/web/src/i18n`**, and CI runs it, since CI checks out the whole repository. | Moving it would change nothing that CI catches, and the guard stays in the suite every developer runs. |
| D3 | What does CI check of coverage? | **`ac_coverage.py --check` over the tickets whose status is `done`**, not the whole story, whose later plans have no tests yet. | A done ticket whose AC loses its passing test fails the push. |
| D4 | Which provider and region? | **AWS, Asia Pacific (Thailand), `ap-southeast-7`, in Bangkok.** **user** (open question 1) | AC-62 asks for the region nearest Thailand; this one is in it, which also answers risk 7 for hospitals that need in-country data. AWS has managed PostgreSQL, KMS-backed encryption and point-in-time recovery there. |
| D5 | What shape is the pilot's hosting? | **One EC2 server running `vein-api` under systemd, and RDS for PostgreSQL 17 in one zone.** No load balancer, container or Multi-AZ. **user** for the cost (open question 2) | The roadmap's single Go binary needs nothing more; at about US$40 a month (unverified estimate) it fits a pilot. 99.5% allows 3.6 hours down a month, which restart, host recovery and point-in-time recovery cover; Multi-AZ is one parameter away. |
| D6 | How is HTTPS served? | **By `vein-api` itself, with Let's Encrypt certificates per organisation address through `autocert`**, a package of the already-required `golang.org/x/crypto`; a wildcard DNS A record; HSTS on every answer. **user** for Let's Encrypt (open question 8) | No proxy to run or patch, no DNS API credentials (a per-host certificate needs none, unlike a wildcard one), and no new module. The host policy asks the database first, so wildcard DNS cannot spend the certificate quota. |
| D7 | Which roles and users run in production? | **`vein_owner` (no superuser) and `vein_app`, made by `sql/roles.sql`; the system users `vein` and `vein-owner`, each with its own password file.** | A managed server has no superuser; the serving process never holds the owner's password, which row-level security does not restrict (AC-58). |
| D8 | How are backups kept? | **RDS point-in-time recovery for 14 days, a nightly `pg_dump` kept 7 days on the server and 35 days in an in-region S3 bucket, and a monthly restore drill.** **user** for the retention (open question 5) | Two independent copies, both in Bangkok (AC-62); a dump also restores outside RDS. 35 days covers a month's audit before the next drill. |
| D9 | How is availability watched and measured? | **A Route 53 health check of `https://<pilot>/healthz` every 30 seconds, an alarm that emails after 2 failed minutes, and `availability.sh` for the month's percentage**, in a monitoring stack in `us-east-1`, which holds no organisation's data. **user** for the alert address (open question 4) | Route 53's checks are outside the server and publish their metrics only in `us-east-1`; an hour not measured counts as down, so the figure never flatters. |
| D10 | How is a release shipped? | **A tarball of `bin/vein-api`, `web/` and `deploy/`, built by `build-release.sh`, which CI builds for every passing commit on `main`.** The export is not embedded in the binary. | `VEIN_WEB_DIR` already serves it; embedding (Plan 2's "perhaps") would change `web.go` for no AC. |
| D11 | Which infrastructure-as-code tool? | **CloudFormation, in JSON**, applied by `deploy-stack.sh` and `deploy-monitor.sh`. | No new tool or state store, and Go's standard library can test the templates. |
| D12 | How is the budget held? | **An AWS Budget, US$60 a month by default, emailing at 80% spent and at 100% forecast**, in the monitoring stack. **user** for the amount (open question 2) | Budgets is not offered in `ap-southeast-7`'s CloudFormation; it holds no organisation's data. |
| D13 | Are LINE's secrets encrypted at rest (Plan 3, open question 2)? | **By the storage, not the application:** RDS storage, its backups, the dumps and the server's disk are all encrypted. App-level encryption is not in this plan. | No AC asks for more for the pilot, and key management in the application would need its own design. |
| D14 | What proves AC-60, which is measured monthly? | **Tests prove each mechanism: restart, host recovery, backups, the outside check and the monthly sum. The measured months are the pilot's evidence:** recorded under `docs/raw/` each month, and cited by the story review. | No test can wait a month; the measurement and its tooling can be built and tested now. Open question 10. |
| D15 | Where do logs go? | **JSON lines (`VEIN_LOG_FORMAT=json`) to the journal on the server**, so they stay in Bangkok with the data. | No log service to approve, and no personal data leaves the region. |

## Carry-overs

| From | Item | Task |
|---|---|---|
| Plan 1, "Not in this plan" | "Plan 6: CI and deployment" | 5, 6 |
| Plan 2, A1 and "Not in this plan" | Wildcard DNS and certificates for the subdomains, HTTPS | 4, 9 |
| Plan 2 (VEIN-024) and its review | A live LINE link with the pilot's channel | 9 (human) |
| Plan 3, open question 2 (VEIN-034) | LINE secrets at rest | D13 |
| Plan 4, open question 10 | The error-text guard and CI | D2, 6 |
| Plan 2 | Perhaps embedding the build in the binary | D10: not done |
| Found in system design | Migrations had only run as a superuser; production has none | 2 |
| Found in system design | No way to tell which build is running | 1 |

---

## Tasks and tickets

| Task | Title | ACs (deferred part → where) | Depends on | Size | Needs a user answer |
|---|---|---|---|---|---|
| 1 | Report the build version and log as JSON | — (enabler for Tasks 5 and 9) | VEIN-063 | S | No |
| 2 | Create the production database roles without a superuser | — (enabler for Tasks 3 and 9; also proves AC-58 for those roles) | 1 | M | No |
| 3 | Back up the database and prove a restore | AC-60 (nightly runs → 5; in-region copy → 7; the rest → 8) | 2 | M | No |
| 4 | Serve HTTPS with automatic certificates | — (enabler for Tasks 7 to 9) | 3 | M | No to build; Let's Encrypt approval before go-live (open question 8) |
| 5 | Package a release and run it under systemd | AC-60 (host recovery and watching → 7, 8) | 4 | M | No |
| 6 | Run every check on every push | — (enabler: guards every later ticket; builds the release Task 9 installs) | 5 | S | **Yes:** the Actions and the apt repository (open questions 6, 7) |
| 7 | Define the pilot's hosting in Bangkok | AC-62; AC-60 (watching → 8) | 6 | M | **Yes:** provider and region (1); budget (2) and retention (5) are parameters |
| 8 | Watch the pilot from outside and report its monthly availability | AC-60 finished; AC-62 for the monitor | 7 | M | **Yes:** provider (1); alert address (4) is a parameter |
| 9 | Write the pilot's go-live runbook | AC-60, AC-62 to go live (applying it is the human's) | 8 | S | **Yes:** provider (1); executing it needs all of 1 to 5 |

Tasks 1 to 5 need no answer and can start at once. Task 6 waits only for
the approval of four GitHub Actions and one apt repository. Tasks 7 to 9
are written for AWS: if open question 1 picks another provider, rewrite
them before they start. Every **(human)** step, the go-live itself
included, needs the answers to open questions 1 to 5.

The tickets run one at a time, in this order:
- `src/deploy/README.md`, the runbook, grows section by section;
- Tasks 1 and 4 both change `main.go`;
- Tasks 5 and 7 both change `build-release.sh` and `owner.env.example`;
- Task 6's workflow runs the scripts and tests of Tasks 2 to 5.

---

## File structure

| File | Responsibility | Task |
|---|---|---|
| `src/server/cmd/vein-api/ops.go` | The build's version, `vein-api version`, the log format | 1 |
| `src/server/cmd/vein-api/main.go` | The `version` command, the logger, the start-up line, HTTPS wiring | 1, 4 |
| `src/server/cmd/vein-api/tls.go` | HTTPS settings, the certificate manager, the host policy, HSTS, two listeners | 4 |
| `src/deploy/sql/roles.sql` | The production roles and database, made with no superuser | 2 |
| `src/deploy/backup.sh`, `restore.sh` | Nightly dumps and restores | 3 |
| `src/deploy/build-release.sh`, `install.sh` | Building a release; installing it on a server | 5, 7 |
| `src/deploy/vein.env.example`, `owner.env.example` | The two users' settings, with no passwords | 5, 7 |
| `src/deploy/systemd/vein-api.service`, `vein-migrate.service`, `vein-backup.service`, `vein-backup.timer` | Serving, migrating, backing up | 5 |
| `.github/workflows/ci.yml` | Every check on every push; the release on `main` | 6 |
| `src/deploy/aws/pilot.json`, `deploy-stack.sh`, `upload-backup.sh` | The Bangkok stack, its deploy, the dumps' copy | 7 |
| `src/deploy/aws/monitor.json`, `deploy-monitor.sh`, `availability.sh` | The health check, alarm and budget; the monthly figure | 8 |
| `src/deploy/README.md` | The runbook: roles, backups, HTTPS, release, install, CI, hosting, monitoring, go-live | 2–9 |
| `src/server/cmd/vein-api/pgtools_test.go` | Finding the client programs; a production-shaped scratch server | 2 |
| `src/server/cmd/vein-api/roles_test.go`, `backup_test.go`, `tls_test.go`, `deploy_test.go`, `hosting_test.go`, `monitor_test.go`, `ops_test.go` | The tests | 1–9 |
| `src/server/README.md`, `README.md`, `.gitignore` | Commands and settings; the layout; `dist/` and `test-results/` | 1, 2, 4–6 |

---
### Task 1: Report the build version and log as JSON

Whoever runs the pilot must know which build is serving, and read its
logs with a machine. Enabler: it delivers no AC; it enables Task 5, which
stamps the version into each release, and Task 9, whose runbook reads the
journal.

- **`vein-api version`** prints `vein-api <version>`. `version` is `dev`
  unless the build sets it with `-ldflags "-X main.version=…"`, as
  `build-release.sh` will. Like `migrate`, it refuses any argument after it.
- **`VEIN_LOG_FORMAT`:** `text` (the default, as now) or `json`, one object
  per line, for the journal. Any other value stops `main` before it runs a
  command.
- **Serving logs one line when it starts:** its version and address.

**Files:**
- Create: `src/server/cmd/vein-api/ops.go`
- Modify: `src/server/README.md`, `src/server/cmd/vein-api/main.go`
- Test: `src/server/cmd/vein-api/ops_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/ops_test.go`:

```go
package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionPrintsTheBuildsVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "v0.6.0-3-gabc1234"
	var out bytes.Buffer
	if err := printVersion(&out); err != nil || out.String() != "vein-api v0.6.0-3-gabc1234\n" {
		t.Errorf("printVersion = %q, %v; want the version line", out.String(), err)
	}
	if err := runBounded(t, []string{"version", "now"}, noEnv(t)); err == nil ||
		err.Error() != `unexpected argument "now" after version` {
		t.Errorf("run(version now) = %v, want the extra argument refused", err)
	}
}

func TestTheLogFormatIsTextOrJSON(t *testing.T) {
	for _, tc := range []struct{ format, want string }{
		{"", "level=INFO msg=hello n=1\n"},
		{"text", "level=INFO msg=hello n=1\n"},
		{"json", `{"level":"INFO","msg":"hello","n":1}` + "\n"},
	} {
		var out bytes.Buffer
		logger, err := newLogger(envOf(map[string]string{"VEIN_LOG_FORMAT": tc.format}), &out)
		if err != nil {
			t.Fatalf("VEIN_LOG_FORMAT=%q: %v", tc.format, err)
		}
		logger.Info("hello", "n", 1)
		got := out.String()
		if tc.format == "json" {
			var line map[string]any
			if err := json.Unmarshal([]byte(got), &line); err != nil {
				t.Fatalf("json line %q: %v", got, err)
			}
			delete(line, "time")
			b, _ := json.Marshal(line) // a map of plain values always marshals
			got = string(b) + "\n"
		} else {
			_, got, _ = strings.Cut(got, " ") // drop time=…
		}
		if got != tc.want {
			t.Errorf("VEIN_LOG_FORMAT=%q logs %q, want %q", tc.format, got, tc.want)
		}
	}
	if _, err := newLogger(envOf(map[string]string{"VEIN_LOG_FORMAT": "xml"}), &bytes.Buffer{}); err == nil {
		t.Error(`VEIN_LOG_FORMAT=xml was accepted`)
	}
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api` fails to compile: `printVersion`, `version` and `newLogger` are undefined.

- [ ] **Step 3: Implement**

Create `src/server/cmd/vein-api/ops.go`:

```go
package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// version is the build's version, set when a release is built with
// -ldflags "-X main.version=<version>" (src/deploy/build-release.sh); a
// build without it, such as go run, is "dev".
var version = "dev"

// printVersion writes the build's version to w, as vein-api version does.
func printVersion(w io.Writer) error {
	_, err := fmt.Fprintf(w, "vein-api %s\n", version)
	return err
}

// newLogger returns the logger VEIN_LOG_FORMAT asks for, writing to w: text
// lines when it is unset or "text", for a terminal, and one JSON object per
// line when it is "json", for a log collector. It returns an error for any
// other value.
func newLogger(getenv func(string) string, w io.Writer) (*slog.Logger, error) {
	switch strings.TrimSpace(getenv("VEIN_LOG_FORMAT")) {
	case "", "text":
		return slog.New(slog.NewTextHandler(w, nil)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, nil)), nil
	}
	return nil, errors.New(`VEIN_LOG_FORMAT must be "text" or "json"`)
}
```

Modify `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index a2e5c28..5d2a889 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -40,8 +40,12 @@ From another terminal, `curl localhost:8080/healthz` answers
 
 `vein-api` with no argument serves, `vein-api migrate` migrates, and
 `vein-api create-org` creates an organisation (see
-[Organisations and sign-in](#organisations-and-sign-in)); it refuses any
-other command. Serving never migrates. It connects through
+[Organisations and sign-in](#organisations-and-sign-in)), and
+`vein-api version` prints the build's version (`dev` unless the build set
+it, as `src/deploy/build-release.sh` does); it refuses any other command.
+Every command logs to stderr, as text lines, or as one JSON object per
+line with `VEIN_LOG_FORMAT=json`; serving logs its version and address
+when it starts. Serving never migrates. It connects through
 `db.OpenApp`, which refuses a role that row-level security does not
 restrict: a superuser, a role with `BYPASSRLS`, the owner of any table
 with row-level security, forced or not, or a role that is a member of one
```

Modify `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index 270c64a..d225fb7 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -17,6 +17,7 @@
 //	                  loopback address and defaults to 127.0.0.1:8080
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
+//	vein-api version  print the build's version
 //	vein-api create-org -name N -slug S -admin-staff-id ID -admin-name A [-track T] [-rank R]
 //	                  create an organisation at <S>.<VEIN_BASE_DOMAIN> with its
 //	                  first Org Admin, and print their one-time code; connects
@@ -26,6 +27,9 @@
 // the schema. Serving refuses a role that row-level security does not
 // restrict, and a database that has not been migrated (see db.OpenApp).
 //
+// Logs go to stderr, as text lines or, with VEIN_LOG_FORMAT=json, one JSON
+// object per line.
+//
 // On SIGINT or SIGTERM the server stops accepting connections and waits up
 // to 10 seconds for requests in flight. A second signal ends it at once.
 package main
@@ -34,6 +38,7 @@ import (
 	"context"
 	"errors"
 	"fmt"
+	"log/slog"
 	"net"
 	"net/http"
 	"net/url"
@@ -63,8 +68,14 @@ const defaultAddr = ":8080"
 const defaultDevAddr = "127.0.0.1:8080"
 
 func main() {
+	logger, err := newLogger(os.Getenv, os.Stderr)
+	if err != nil {
+		_, _ = fmt.Fprintln(os.Stderr, "vein-api:", err)
+		os.Exit(1)
+	}
+	slog.SetDefault(logger)
 	ctx, stop := notifyContext()
-	err := run(ctx, os.Args[1:], os.Getenv)
+	err = run(ctx, os.Args[1:], os.Getenv)
 	stop()
 	if err != nil {
 		// If stderr cannot be written, the exit status still reports the
@@ -113,8 +124,9 @@ func notifyContextWith(sigc chan os.Signal, release func(chan<- os.Signal)) (con
 
 // run runs the command args names, reading its settings with getenv. No
 // argument serves; "migrate" migrates; "create-org" creates an organisation
-// (see createOrg). It refuses any other command, and any argument after
-// "migrate", before it reads a setting.
+// (see createOrg); "version" prints the build's version. It refuses any
+// other command, and any argument after "migrate" or "version", before it
+// reads a setting.
 func run(ctx context.Context, args []string, getenv func(string) string) error {
 	if len(args) == 0 {
 		return serve(ctx, getenv, new(net.ListenConfig).Listen, nil)
@@ -122,11 +134,14 @@ func run(ctx context.Context, args []string, getenv func(string) string) error {
 	if args[0] == "create-org" {
 		return createOrg(ctx, args[1:], getenv, os.Stdout, time.Now())
 	}
-	if args[0] != "migrate" {
+	if args[0] != "migrate" && args[0] != "version" {
 		return fmt.Errorf("unknown command %s", shown(args[0]))
 	}
 	if len(args) > 1 {
-		return fmt.Errorf("unexpected argument %s after migrate", shown(args[1]))
+		return fmt.Errorf("unexpected argument %s after %s", shown(args[1]), args[0])
+	}
+	if args[0] == "version" {
+		return printVersion(os.Stdout)
 	}
 	return migrate(ctx, getenv)
 }
@@ -208,6 +223,7 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if ready != nil {
 		ready(ln.Addr().String())
 	}
+	slog.InfoContext(ctx, "vein-api: serving", "version", version, "addr", ln.Addr().String())
 	return serveOn(ctx, ln, httpapi.NewServer(deps), shutdownTimeout)
 }
 
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api && go test ./cmd/vein-api
go build -ldflags "-X main.version=v-test" -o /tmp/vein-api ./cmd/vein-api && /tmp/vein-api version
VEIN_LOG_FORMAT=yaml /tmp/vein-api version; echo $?
```

Expected: the tests pass; `vein-api v-test`; then
`vein-api: VEIN_LOG_FORMAT must be "text" or "json"` and `1`.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/server/README.md \
  src/server/cmd/vein-api/main.go \
  src/server/cmd/vein-api/ops.go \
  src/server/cmd/vein-api/ops_test.go
git commit -m "<ticket> feat: report the build version and log as JSON"
```

---

### Task 2: Create the production database roles without a superuser (AC-58 also proved)

A managed PostgreSQL has no superuser, and until now the migrations had
only run as one (`vein` in development). Enabler for Tasks 3 and 9. Its
test also proves AC-58 for the production roles.

- **`src/deploy/sql/roles.sql`**, run with psql 16 or newer by a role with
  only `CREATEROLE` and `CREATEDB`, such as RDS's admin user:
  - creates the owner (`-v owner=`, default `vein_owner`), a login role
    with no `SUPERUSER`, `CREATEDB`, `CREATEROLE`, `REPLICATION` or
    `BYPASSRLS`;
  - creates `vein_app` the same way;
  - grants itself `SET` (not `INHERIT`) on the owner, which PostgreSQL 16
    needs before it may create a database for another role;
  - creates the database (`-v database=`, default `vein`), UTF8 with the C
    locale, owned by the owner;
  - as the owner, revokes `PUBLIC`'s privileges on the database and grants
    `vein_app` only `CONNECT` and `TEMPORARY`.
- **Passwords from the environment** (`VEIN_OWNER_PASSWORD`,
  `VEIN_APP_PASSWORD`, through `\getenv`), never the command line. A
  missing one stops the script before it creates anything. A role or
  database that exists is left as it is, so a second run succeeds and
  changes nothing.
- **The test's scratch server** (`pgtools_test.go`) is shaped as
  production is:
  - a scratch admin with only `CREATEROLE CREATEDB`;
  - a scratch owner name;
  - each database made by running `roles.sql`.

  `pgTool` finds psql, pg_dump or pg_restore at least as new as the
  server, and skips the test without them, or fails it when
  `VEIN_TEST_REQUIRE_PG_TOOLS=1`. `vein_app` already exists on a test
  server, so the test runs the script's "leave it as it is" path for it.

**Files:**
- Create: `src/deploy/README.md`, `src/deploy/sql/roles.sql`
- Modify: `README.md`, `src/server/README.md`
- Test: `src/server/cmd/vein-api/pgtools_test.go`, `src/server/cmd/vein-api/roles_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/pgtools_test.go`:

```go
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// requirePGToolsEnv, set to 1, makes a test that needs PostgreSQL's client
// programs fail rather than skip without them. CI sets it (Plan 6, Task 6).
const requirePGToolsEnv = "VEIN_TEST_REQUIRE_PG_TOOLS"

// toolVersion finds the major version in a client program's --version line,
// such as "pg_dump (PostgreSQL) 17.6 (Ubuntu 17.6-1.pgdg24.04+1)".
var toolVersion = regexp.MustCompile(`\(PostgreSQL\) ([0-9]+)`)

// pgTool returns the path of PostgreSQL's client program name, such as psql
// or pg_dump, from the directory VEIN_PG_BIN names or else from PATH, if its
// major version is at least the server's, as pg_dump needs. Without one, it
// skips the test, or fails it when VEIN_TEST_REQUIRE_PG_TOOLS is 1.
func pgTool(t *testing.T, admin *pgxpool.Pool, name string) string {
	t.Helper()
	missing := func(why string) {
		t.Helper()
		if os.Getenv(requirePGToolsEnv) == "1" {
			t.Fatalf("%s: %s, and %s=1", name, why, requirePGToolsEnv)
		}
		t.Skipf("%s: %s; set VEIN_PG_BIN or install PostgreSQL's client programs", name, why)
	}
	path := name
	if dir := os.Getenv("VEIN_PG_BIN"); dir != "" {
		path = filepath.Join(dir, name)
	}
	path, err := exec.LookPath(path)
	if err != nil {
		missing("not found")
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		missing("--version failed: " + err.Error())
	}
	m := toolVersion.FindSubmatch(out)
	if m == nil {
		missing("cannot read the version in " + strconv.Quote(string(out)))
	}
	major, _ := strconv.Atoi(string(m[1])) // the pattern matched digits only
	var server int
	if err := admin.QueryRow(context.Background(), "SELECT current_setting('server_version_num')::int / 10000").Scan(&server); err != nil {
		t.Fatal(err)
	}
	if major < server {
		missing("version " + string(m[1]) + " is older than the server's " + strconv.Itoa(server))
	}
	return path
}

// rolesScript is src/deploy/sql/roles.sql, from this package's directory.
const rolesScript = "../../../deploy/sql/roles.sql"

// production is a server set up as production is: a scratch admin with
// only CREATEROLE and CREATEDB, as a managed server's admin user is, which
// runs roles.sql, and the owner that roles.sql creates, who is no
// superuser.
type production struct {
	psql                 string
	server               *url.URL // the test server, with no user or database
	admin, adminPassword string
	owner, ownerPassword string
	appPassword          string // vein_app's, from VEIN_TEST_APP_URL
}

// newProduction creates the scratch admin and picks the owner's name, and
// drops both when the test ends, after every database made with it.
func newProduction(t *testing.T, admin *pgxpool.Pool, app *db.AppPool) *production {
	t.Helper()
	p := &production{psql: pgTool(t, admin, "psql"), server: parseURL(t, admin.Config().ConnString())}
	p.server.User, p.server.Path = nil, ""
	p.admin, p.adminPassword = scratchRole(t, admin, "admin", "NOSUPERUSER CREATEROLE CREATEDB")
	p.owner, p.ownerPassword = freshName(t, "owner")
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{p.owner}.Sanitize()); err != nil {
			t.Errorf("drop scratch role %s: %v", p.owner, err)
		}
	})
	p.appPassword, _ = parseURL(t, app.Config().ConnString()).User.Password()
	return p
}

// roles runs roles.sql as the admin for database, with env added to the
// environment, and returns psql's output.
func (p *production) roles(database string, env ...string) (string, error) {
	u := *p.server
	u.User, u.Path = url.UserPassword(p.admin, p.adminPassword), "/postgres"
	cmd := exec.Command(p.psql, u.String(), "-X", "-q", "-v", "ON_ERROR_STOP=1",
		"-v", "owner="+p.owner, "-v", "database="+database, "-f", rolesScript)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// passwords is the environment roles.sql takes the passwords from.
func (p *production) passwords() []string {
	return []string{"VEIN_OWNER_PASSWORD=" + p.ownerPassword, "VEIN_APP_PASSWORD=" + p.appPassword}
}

// database makes a new database with roles.sql, owned by the owner, and
// drops it when the test ends. It returns its name.
func (p *production) database(t *testing.T, admin *pgxpool.Pool) string {
	t.Helper()
	name, _ := freshName(t, "db")
	if out, err := p.roles(name, p.passwords()...); err != nil {
		t.Fatalf("roles.sql: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
	return name
}

// ownerURL is the owner's URL for database.
func (p *production) ownerURL(database string) string {
	u := *p.server
	u.User, u.Path = url.UserPassword(p.owner, p.ownerPassword), "/"+database
	return u.String()
}

// appURL is vein_app's URL for database.
func (p *production) appURL(database string) string {
	u := *p.server
	u.User, u.Path = url.UserPassword("vein_app", p.appPassword), "/"+database
	return u.String()
}

// freshName returns a fresh name vein_scratch_<kind>_<hex>, and a random
// password.
func freshName(t *testing.T, kind string) (name, password string) {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "vein_scratch_" + kind + "_" + hex.EncodeToString(b[:6]), hex.EncodeToString(b[6:])
}

// scratchRole creates, as admin, a login role with a name from freshName
// and the attributes attrs, such as "CREATEROLE CREATEDB", and drops it when
// the test ends, after the cleanups registered later. It returns the name
// and the password.
func scratchRole(t *testing.T, admin *pgxpool.Pool, kind, attrs string) (name, password string) {
	t.Helper()
	name, password = freshName(t, kind)
	// CREATE ROLE takes no parameters; the name and password are hex.
	if _, err := admin.Exec(context.Background(),
		"CREATE ROLE "+pgx.Identifier{name}.Sanitize()+" LOGIN "+attrs+" PASSWORD '"+password+"'"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{name}.Sanitize()); err != nil {
			t.Errorf("drop scratch role %s: %v", name, err)
		}
	})
	return name, password
}
```

Create `src/server/cmd/vein-api/roles_test.go`:

```go
package main

import (
	"context"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 in production: src/deploy/sql/roles.sql, run by an admin with only
// CREATEROLE and CREATEDB, as a managed server's admin user is, makes a
// database that an owner who is no superuser migrates, and that vein-api
// serves as vein_app, which row-level security restricts.
func TestAC58TheProductionRolesNeedNoSuperuser(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))

	t.Run("AC-58/without a password the script stops and creates nothing", func(t *testing.T) {
		name, _ := freshName(t, "db")
		out, err := p.roles(name, "VEIN_APP_PASSWORD="+p.appPassword)
		if err == nil || !strings.Contains(out, "VEIN_OWNER_PASSWORD is not set") {
			t.Fatalf("roles.sql without VEIN_OWNER_PASSWORD = %v, %s; want it refused", err, out)
		}
		var n int
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM pg_roles WHERE rolname = $1", p.owner).Scan(&n); err != nil || n != 0 {
			t.Errorf("the owner exists (%d, %v) after the refusal", n, err)
		}
	})

	database := p.database(t, admin)

	t.Run("AC-58/the owner owns the database and is no superuser; only Vein's roles connect", func(t *testing.T) {
		var dbOwner string
		var super, createDB, createRole, bypass, publicConnects, appCreates bool
		err := admin.QueryRow(ctx, `
			SELECT pg_get_userbyid(d.datdba), r.rolsuper, r.rolcreatedb, r.rolcreaterole, r.rolbypassrls,
				has_database_privilege('public', d.datname, 'CONNECT'),
				has_database_privilege('vein_app', d.datname, 'CREATE')
			FROM pg_database d, pg_roles r WHERE d.datname = $1 AND r.rolname = $2`, database, p.owner).
			Scan(&dbOwner, &super, &createDB, &createRole, &bypass, &publicConnects, &appCreates)
		if err != nil {
			t.Fatal(err)
		}
		if dbOwner != p.owner || super || createDB || createRole || bypass || publicConnects || appCreates {
			t.Errorf("owner %s, superuser %v, createdb %v, createrole %v, bypassrls %v, PUBLIC connects %v, vein_app creates %v",
				dbOwner, super, createDB, createRole, bypass, publicConnects, appCreates)
		}
	})

	t.Run("AC-58/a second run changes nothing and succeeds", func(t *testing.T) {
		if out, err := p.roles(database, p.passwords()...); err != nil {
			t.Fatalf("second run: %v\n%s", err, out)
		}
	})

	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(database)})); err != nil {
		t.Fatalf("migrate as %s: %v", p.owner, err)
	}
	t.Run("AC-58/vein-api serves the migrated database as vein_app", func(t *testing.T) {
		pool, err := db.OpenApp(ctx, p.appURL(database))
		if err != nil {
			t.Fatalf("OpenApp as vein_app: %v", err)
		}
		pool.Close()
	})
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run TestAC58TheProductionRoles` fails: `src/deploy/sql/roles.sql` does not exist, so psql exits 1 (`No such file or directory`).

- [ ] **Step 3: Implement**

Create `src/deploy/README.md`:

````markdown
# Running Vein

How Vein is checked, built, hosted, backed up and watched, for the Stage 1
pilot (AC-60, AC-62). The plan is
[`docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md`](../../docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md).

Steps marked **(human)** touch real accounts, money, DNS or secrets. No
agent runs them; a person with the credentials does, and records the
result where the step says.

## Database roles

Production has no superuser. `sql/roles.sql` creates, as a role with only
`CREATEROLE` and `CREATEDB`, such as a managed server's admin user:

- the owner (`vein_owner` by default), which owns the database and runs
  `vein-api migrate`, with no `SUPERUSER`, `CREATEDB`, `CREATEROLE` or
  `BYPASSRLS`;
- `vein_app`, which `vein-api` serves as, and which row-level security
  restricts (AC-58);
- the database (`vein` by default), UTF8 with the C locale, which only
  these two roles may connect to.

**(human)** Run it once, with psql 16 or newer, with the passwords from
the secret store in the environment, never on the command line:

```sh
VEIN_OWNER_PASSWORD=... VEIN_APP_PASSWORD=... \
  psql "postgres://<admin>@<host>:5432/postgres?sslmode=verify-full" \
  -v ON_ERROR_STOP=1 -f src/deploy/sql/roles.sql
```

A role or database that already exists is left as it is. To change a
password, run `\password <role>` in psql as the admin.
`TestAC58TheProductionRolesNeedNoSuperuser` runs the script as such an
admin, migrates as the owner and opens the database as `vein_app`.

````

Create `src/deploy/sql/roles.sql`:

```sql
-- Creates Vein's production roles and database on a server where no one
-- needs to be a superuser, such as a managed PostgreSQL (Plan 6, Task 2):
--   - the owner (default vein_owner): owns the database and its schema and
--     runs vein-api migrate; not a superuser, and no CREATEDB or CREATEROLE;
--   - vein_app: the role vein-api serves as, which row-level security
--     restricts (AC-58); the migrations grant it its privileges by name.
--
-- Run it once, with psql 16 or newer, as a role with CREATEROLE and
-- CREATEDB, such as a managed server's admin user, connected to any
-- existing database (postgres):
--
--   VEIN_OWNER_PASSWORD=... VEIN_APP_PASSWORD=... \
--     psql "$ADMIN_URL" -v ON_ERROR_STOP=1 [-v owner=vein_owner] [-v database=vein] -f roles.sql
--
-- The passwords come from the environment, never the command line, which
-- other accounts on the machine can read. A role or database that already
-- exists is left as it is, password included: change a password with
-- ALTER ROLE … PASSWORD, or \password in psql.
\set ON_ERROR_STOP on
\if :{?owner}
\else
  \set owner vein_owner
\endif
\if :{?database}
\else
  \set database vein
\endif
\getenv owner_password VEIN_OWNER_PASSWORD
\getenv app_password VEIN_APP_PASSWORD
\if :{?owner_password}
\else
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_OWNER_PASSWORD is not set'; END $$;
\endif
\if :{?app_password}
\else
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_APP_PASSWORD is not set'; END $$;
\endif

SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L',
              :'owner', :'owner_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'owner') \gexec

SELECT format('CREATE ROLE vein_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L',
              :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'vein_app') \gexec

-- To create a database owned by another role, the admin must be able to
-- SET ROLE to it (PostgreSQL 16). It needs no more: no INHERIT, so the
-- admin's own sessions do not hold the owner's privileges.
SELECT format('GRANT %I TO CURRENT_USER WITH INHERIT FALSE, SET TRUE', :'owner')
WHERE NOT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) \gexec

-- UTF8 with the C locale, as dev/initdb makes vein_test: the migrations'
-- name checks need UTF8.
SELECT format('CREATE DATABASE %I OWNER %I ENCODING ''UTF8'' LOCALE_PROVIDER libc LOCALE ''C'' TEMPLATE template0',
              :'database', :'owner')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'database') \gexec

-- Only Vein's two roles may connect, and neither may create schemas in
-- it. As the owner, who holds the database's privileges.
SELECT format('SET ROLE %I', :'owner') \gexec
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', :'database') \gexec
SELECT format('GRANT CONNECT, TEMPORARY ON DATABASE %I TO vein_app', :'database') \gexec
RESET ROLE;
```

Modify `README.md`:

```diff
diff --git a/README.md b/README.md
index 44b2f04..7de498a 100644
--- a/README.md
+++ b/README.md
@@ -25,7 +25,7 @@ Target environment: Linux, macOS, or WSL.
 | `docs/plans/` | Roadmaps and implementation plans |
 | `docs/ticket/` | One file per ticket, `VEIN-001` onward |
 | `docs/index.md` | The documentation protocol itself |
-| `src/` | Project source code |
+| `src/` | Project source code; `src/deploy/README.md` says how it is checked, built and run |
 
 ## Capabilities layer
 
```

Modify `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 5d2a889..2a6b1f2 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -230,6 +230,13 @@ which `track.List` returns tracks by name. Its tests' order assertions use
 ASCII names that sort the same under C and en_US, so none of them checks
 an order that depends on the locale.
 
+The tests of the deployment scripts in `src/deploy` run PostgreSQL's
+client programs, `psql`, `pg_dump` and `pg_restore`, from the directory
+`VEIN_PG_BIN` names, such as `/usr/lib/postgresql/17/bin`, or else from
+`PATH`. Their major version must be at least the server's. Without them
+those tests skip; with `VEIN_TEST_REQUIRE_PG_TOOLS=1`, as CI sets, they
+fail instead.
+
 Some tests create databases and roles named `vein_scratch_…`, superuser
 and `BYPASSRLS` roles among them, and drop each when the test ends. A
 killed run leaves them behind: the `cmd/vein-api` tests drop their own
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api
psql -h 127.0.0.1 -p 55432 -U vein -d postgres -Atc "SELECT rolname FROM pg_roles WHERE rolname LIKE 'vein_scratch_%'"
```

Use your own client programs' directory for `VEIN_PG_BIN`. Expected: the
tests pass, and the last command prints nothing: the test drops its
scratch roles and databases.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add README.md \
  src/deploy/README.md \
  src/deploy/sql/roles.sql \
  src/server/README.md \
  src/server/cmd/vein-api/pgtools_test.go \
  src/server/cmd/vein-api/roles_test.go
git commit -m "<ticket> feat: create the production database roles without a superuser"
```

---

### Task 3: Back up the database and prove a restore (AC-60 in part)

A database lost is the longest outage there is. AC-60 in part: Task 5 runs
the backup nightly, Task 7 copies it out of the server within the region,
and Task 8 finishes AC-60.

- **`backup.sh`** dumps as the owner (`VEIN_MIGRATE_URL`), whom row-level
  security does not restrict, in pg_dump's custom format:
  - into `VEIN_BACKUP_DIR` (default `/var/backups/vein`) as
    `vein-<UTC time>.dump`, mode 0600;
  - it keeps the newest `VEIN_BACKUP_KEEP` (default 7);
  - it hands each new dump to the program `VEIN_BACKUP_UPLOAD` names, if
    set, and prints its path.

  A dump that fails leaves no file that looks whole, and exits non-zero.
- **`restore.sh DUMP`** restores into an empty database
  (`VEIN_RESTORE_URL`), as the role that owned the dumped one, in one
  transaction. It refuses a database that holds anything.
- **Passwords stay out of URLs:** libpq and pgx both read the file
  `PGPASSFILE` names. A URL in a command line is visible to every account
  on the machine.
- **The test** makes a production-shaped database (Task 2), migrates it,
  creates an organisation with `create-org`, and backs it up with two
  older dumps present and `KEEP=2`. It restores into a second
  production-shaped database, migrates that (a no-op), opens it with
  `db.OpenApp` as `vein_app`, and finds the organisation and its audit
  events.

**Files:**
- Create: `src/deploy/backup.sh`, `src/deploy/restore.sh`
- Modify: `src/deploy/README.md`
- Test: `src/server/cmd/vein-api/backup_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/backup_test.go`:

```go
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The deployment's backup scripts, from this package's directory.
const (
	backupScript  = "../../../deploy/backup.sh"
	restoreScript = "../../../deploy/restore.sh"
)

// runScript runs script with args and env added to the environment, and
// returns its standard output and its standard error.
func runScript(t *testing.T, script string, env []string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(script, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// AC-60: a night's backup restores into an empty database that vein-api
// serves at once, with the organisations and audit log the backup held, so
// a lost database is recovered from the last dump.
func TestAC60ABackupRestoresIntoAnEmptyDatabase(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	if filepath.Dir(pgTool(t, admin, "pg_restore")) != pgBin {
		t.Fatal("pg_dump and pg_restore come from different directories")
	}

	source := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(source)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := runBounded(t, []string{"create-org", "-name", "Wattana Hospital", "-slug", "wattana",
		"-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee"},
		envOf(map[string]string{"VEIN_DATABASE_URL": p.appURL(source)})); err != nil {
		t.Fatalf("create-org: %v", err)
	}

	dir := t.TempDir()
	// Two older dumps, of which VEIN_BACKUP_KEEP=2 keeps only the newer.
	for _, old := range []string{"vein-20260101T000000Z.dump", "vein-20260102T000000Z.dump"} {
		if err := os.WriteFile(filepath.Join(dir, old), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	uploaded := filepath.Join(t.TempDir(), "uploaded")
	upload := filepath.Join(t.TempDir(), "upload")
	if err := os.WriteFile(upload, []byte("#!/bin/sh\necho \"$1\" > "+uploaded+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_BACKUP_DIR=" + dir, "VEIN_BACKUP_KEEP=2",
		"VEIN_BACKUP_UPLOAD=" + upload, "VEIN_PG_BIN=" + pgBin}
	out, errOut, err := runScript(t, backupScript, env)
	if err != nil {
		t.Fatalf("backup.sh: %v\n%s", err, errOut)
	}
	dump := strings.TrimSpace(out)

	t.Run("AC-60/the dump is private, the oldest beyond the count go, and the dump is handed on", func(t *testing.T) {
		info, err := os.Stat(dump)
		if err != nil || info.Mode().Perm() != 0o600 || info.Size() == 0 {
			t.Fatalf("dump %s: %v, %v; want a non-empty file only its owner reads", dump, info, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if want := []string{"vein-20260102T000000Z.dump", filepath.Base(dump)}; !slices.Equal(names, want) {
			t.Errorf("backup dir holds %q, want %q", names, want)
		}
		if got, err := os.ReadFile(uploaded); err != nil || strings.TrimSpace(string(got)) != dump {
			t.Errorf("VEIN_BACKUP_UPLOAD got %q, %v; want %s", got, err, dump)
		}
	})

	t.Run("AC-60/a dump that fails leaves no file behind and says so", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad")
		_, errOut, err := runScript(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL("vein_scratch_missing"),
			"VEIN_BACKUP_DIR=" + bad, "VEIN_PG_BIN=" + pgBin})
		if err == nil || !strings.Contains(errOut, "vein_scratch_missing") {
			t.Fatalf("backup.sh of a missing database = %v, %s; want it to fail", err, errOut)
		}
		if entries, _ := os.ReadDir(bad); len(entries) != 0 {
			t.Errorf("a failed dump left %v", entries)
		}
	})

	restored := p.database(t, admin)
	restoreEnv := []string{"VEIN_RESTORE_URL=" + p.ownerURL(restored), "VEIN_PG_BIN=" + pgBin}
	if _, errOut, err := runScript(t, restoreScript, restoreEnv, dump); err != nil {
		t.Fatalf("restore.sh: %v\n%s", err, errOut)
	}

	t.Run("AC-60/vein-api serves the restored database, which holds what the backup held", func(t *testing.T) {
		if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(restored)})); err != nil {
			t.Fatalf("migrate on the restored database: %v", err)
		}
		owner, err := db.Open(ctx, p.ownerURL(restored))
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		if got := appliedVersions(t, owner); !slices.Equal(got, db.Versions()) {
			t.Errorf("restored migrations = %q, want %q", got, db.Versions())
		}
		var events int
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM audit_events").Scan(&events); err != nil || events == 0 {
			t.Errorf("restored audit events = %d, %v; want create-org's", events, err)
		}
		pool, err := db.OpenApp(ctx, p.appURL(restored))
		if err != nil {
			t.Fatalf("OpenApp on the restored database: %v", err)
		}
		defer pool.Close()
		if _, err := org.IDBySlug(ctx, pool, "wattana"); err != nil {
			t.Errorf("the restored database has no organisation at wattana: %v", err)
		}
	})

	t.Run("AC-60/a restore never merges into a database that holds anything", func(t *testing.T) {
		_, errOut, err := runScript(t, restoreScript, restoreEnv, dump)
		if err == nil || !strings.Contains(errOut, "not empty") {
			t.Errorf("a second restore = %v, %s; want it refused", err, errOut)
		}
	})
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run TestAC60` fails: `../../../deploy/backup.sh` does not exist (`fork/exec …: no such file or directory`).

- [ ] **Step 3: Implement**

Create `src/deploy/backup.sh`:

```sh
#!/bin/sh
# Dumps Vein's database into VEIN_BACKUP_DIR as one pg_dump custom-format
# file, keeps the newest VEIN_BACKUP_KEEP of them, and hands the new one to
# VEIN_BACKUP_UPLOAD, if set. It prints the new file's path. (Plan 6, Task 3;
# AC-60.) The vein-backup timer runs it every night (systemd/).
#
# Environment:
#   VEIN_MIGRATE_URL    the owner's URL: the owner reads every row, since
#                       row-level security does not restrict it. Keep its
#                       password in the PGPASSFILE file, not in the URL.
#   VEIN_BACKUP_DIR     where the dumps go; default /var/backups/vein
#   VEIN_BACKUP_KEEP    how many dumps to keep there; default 7
#   VEIN_BACKUP_UPLOAD  a program run with the new dump's path, such as one
#                       that copies it to storage in the same region (AC-62)
#   VEIN_PG_BIN         the directory of pg_dump; default: from PATH
set -eu
umask 077

: "${VEIN_MIGRATE_URL:?VEIN_MIGRATE_URL is required}"
dir=${VEIN_BACKUP_DIR:-/var/backups/vein}
keep=${VEIN_BACKUP_KEEP:-7}
case $keep in
'' | *[!0-9]* | 0)
	echo "backup: VEIN_BACKUP_KEEP must be a whole number of at least 1" >&2
	exit 2
	;;
esac
pg_dump=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_dump

mkdir -p "$dir"
file=$dir/vein-$(date -u +%Y%m%dT%H%M%SZ).dump
# A dump that fails part way leaves no file that looks whole.
trap 'rm -f "$file.partial"' EXIT
"$pg_dump" --format=custom --no-password --file="$file.partial" --dbname="$VEIN_MIGRATE_URL"
mv "$file.partial" "$file"

# The names sort by time, so all but the newest $keep go.
find "$dir" -maxdepth 1 -name 'vein-????????T??????Z.dump' | sort -r | tail -n "+$((keep + 1))" |
	while read -r old; do rm -f "$old"; done

if [ -n "${VEIN_BACKUP_UPLOAD:-}" ]; then
	"$VEIN_BACKUP_UPLOAD" "$file"
fi
echo "$file"
```

Create `src/deploy/restore.sh`:

```sh
#!/bin/sh
# Restores a dump that backup.sh made into an empty database, such as one
# that sql/roles.sql made with -v database=vein_restore. (Plan 6, Task 3;
# AC-60.) Run vein-api migrate on it afterwards, in case the dump is older
# than the release.
#
# Usage: restore.sh DUMP
#
# Environment:
#   VEIN_RESTORE_URL  the URL of the empty database, as the role that owned
#                     the dumped one: the dump sets that role's default
#                     privileges and grants vein_app its own. Keep the
#                     password in the PGPASSFILE file, not in the URL.
#   VEIN_PG_BIN       the directory of psql and pg_restore; default: PATH
set -eu

if [ $# -ne 1 ]; then
	echo "usage: restore.sh DUMP" >&2
	exit 2
fi
: "${VEIN_RESTORE_URL:?VEIN_RESTORE_URL is required}"
psql=${VEIN_PG_BIN:+$VEIN_PG_BIN/}psql
pg_restore=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_restore

# A restore never merges into a database that holds anything.
objects=$("$psql" -X -At --no-password --dbname="$VEIN_RESTORE_URL" -c "
	SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%'")
if [ "$objects" != 0 ]; then
	echo "restore: the database is not empty; restore into a new one" >&2
	exit 1
fi
"$pg_restore" --exit-on-error --single-transaction --no-password --dbname="$VEIN_RESTORE_URL" "$1"
```

Make the scripts executable:

```sh
chmod +x src/deploy/backup.sh src/deploy/restore.sh
```

Modify `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index e45738d..f25d260 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -35,3 +35,24 @@ password, run `\password <role>` in psql as the admin.
 `TestAC58TheProductionRolesNeedNoSuperuser` runs the script as such an
 admin, migrates as the owner and opens the database as `vein_app`.
 
+## Backups
+
+`backup.sh` dumps the database, as the owner, into `VEIN_BACKUP_DIR`
+(default `/var/backups/vein`) as `vein-<UTC time>.dump`, in pg_dump's
+custom format, readable only by its owner. It keeps the newest
+`VEIN_BACKUP_KEEP` (default 7) and hands each new dump to the program
+`VEIN_BACKUP_UPLOAD` names, if set, which copies it to storage in the same
+region (AC-62). A failed dump leaves no file and exits non-zero, so the
+timer's unit fails and the failure shows in the journal.
+
+`restore.sh DUMP` restores a dump into an empty database, as the role that
+owned the dumped one; it refuses a database that holds anything. Then run
+`vein-api migrate` on it, in case the dump is older than the release.
+
+Passwords never go in a URL here: libpq and pgx both read them from the
+file `PGPASSFILE` names (`host:port:database:user:password`, mode 0600).
+
+`TestAC60ABackupRestoresIntoAnEmptyDatabase` makes a production-shaped
+database with `sql/roles.sql`, backs it up, restores it into a second one,
+and serves that as `vein_app`.
+
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api
shellcheck -s sh ../deploy/backup.sh ../deploy/restore.sh   # if installed
```

Expected: the tests pass, including `TestAC60ABackupRestoresIntoAnEmptyDatabase`
and its four subtests; shellcheck reports nothing.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/deploy/backup.sh \
  src/deploy/restore.sh \
  src/server/cmd/vein-api/backup_test.go
git commit -m "<ticket> feat: back up the database and prove a restore"
```

---

### Task 4: Serve HTTPS with automatic certificates

Off `localhost` the session cookie is `Secure`, so the pilot needs HTTPS
at every organisation's subdomain (Plan 2, A1). Enabler for Tasks 7 to 9.

- **`VEIN_TLS_CACHE_DIR`** turns HTTPS on:
  - `vein-api` serves HTTPS on `VEIN_HTTPS_ADDR` (default `:443`), with a
    certificate for each organisation's address from the ACME directory
    `VEIN_ACME_DIRECTORY` (default Let's Encrypt), contact
    `VEIN_ACME_EMAIL`;
  - certificates and the account key are kept in the cache directory;
  - `VEIN_ADDR` (default `:80`) answers only the http-01 challenges and
    redirects every other `GET` and `HEAD` to HTTPS, path and query kept.

  HTTPS is refused with the base domain `localhost` and with the dev
  proxy.
- **The host policy** allows a certificate only for `<slug>.<base domain>`
  with a slug `org.IDBySlug` finds, case-insensitively. So wildcard DNS
  cannot make the server spend the domain's Let's Encrypt quota on random
  names. A database error refuses, too.
- **HSTS:** every HTTPS answer carries
  `Strict-Transport-Security: max-age=63072000`.
- **`serveTLSOn`** runs both listeners through the existing `serveOn`. When
  one fails, both shut down, and it returns every failure.
- **`golang.org/x/crypto/acme/autocert`** belongs to a module `go.mod`
  already requires, so `go.mod` and `go.sum` do not change (checked with
  `-mod=readonly`).
- **The tests** never call an ACME server:
  - a self-signed certificate stands in for the manager's in
    `serveTLSOn`'s test;
  - through `serve` itself, a handshake for an unknown organisation fails
    at the host policy, with the directory set to `https://acme.invalid`.

**Files:**
- Create: `src/server/cmd/vein-api/tls.go`
- Modify: `src/deploy/README.md`, `src/server/README.md`, `src/server/cmd/vein-api/main.go`
- Test: `src/server/cmd/vein-api/tls_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/tls_test.go`:

```go
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestReadTLSSettingsTurnsHTTPSOnWithACacheDirectory(t *testing.T) {
	t.Run("off without VEIN_TLS_CACHE_DIR", func(t *testing.T) {
		if s, err := readTLSSettings(envOf(nil), "vein.example"); s != nil || err != nil {
			t.Errorf("readTLSSettings = %+v, %v; want nil, nil", s, err)
		}
	})
	t.Run("on, with Let's Encrypt and the standard ports by default", func(t *testing.T) {
		s, err := readTLSSettings(envOf(map[string]string{"VEIN_TLS_CACHE_DIR": "/var/lib/vein/tls"}), "vein.example")
		want := tlsSettings{cacheDir: "/var/lib/vein/tls", httpsAddr: ":443", httpAddr: ":80",
			directory: autocert.DefaultACMEDirectory}
		if err != nil || s == nil || *s != want {
			t.Errorf("readTLSSettings = %+v, %v; want %+v", s, err, want)
		}
	})
	t.Run("on, with every setting given", func(t *testing.T) {
		s, err := readTLSSettings(envOf(map[string]string{
			"VEIN_TLS_CACHE_DIR": "/c", "VEIN_HTTPS_ADDR": ":8443", "VEIN_ADDR": ":8080",
			"VEIN_ACME_EMAIL": "ops@vein.example", "VEIN_ACME_DIRECTORY": "https://acme-staging-v02.api.letsencrypt.org/directory",
		}), "vein.example")
		want := tlsSettings{cacheDir: "/c", httpsAddr: ":8443", httpAddr: ":8080", email: "ops@vein.example",
			directory: "https://acme-staging-v02.api.letsencrypt.org/directory"}
		if err != nil || s == nil || *s != want {
			t.Errorf("readTLSSettings = %+v, %v; want %+v", s, err, want)
		}
	})
	for _, tc := range []struct {
		name, domain string
		env          map[string]string
		want         string
	}{
		{"on localhost", "localhost", map[string]string{"VEIN_TLS_CACHE_DIR": "/c"}, "needs VEIN_BASE_DOMAIN"},
		{"with the dev proxy", "vein.example", map[string]string{"VEIN_TLS_CACHE_DIR": "/c", "VEIN_WEB_DEV_URL": "http://127.0.0.1:3000"},
			"cannot be set with VEIN_WEB_DEV_URL"},
		{"with a plain-HTTP directory", "vein.example", map[string]string{"VEIN_TLS_CACHE_DIR": "/c", "VEIN_ACME_DIRECTORY": "http://acme.example/dir"},
			"must be an https URL"},
	} {
		t.Run("refused "+tc.name, func(t *testing.T) {
			if s, err := readTLSSettings(envOf(tc.env), tc.domain); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("readTLSSettings = %+v, %v; want an error containing %q", s, err, tc.want)
			}
		})
	}
}

func TestServeRefusesHTTPSOnLocalhostBeforeItConnects(t *testing.T) {
	err := serveRefused(t, envOf(map[string]string{"VEIN_TLS_CACHE_DIR": t.TempDir(), "VEIN_DATABASE_URL": "postgres://unused"}))
	if err == nil || !strings.Contains(err.Error(), "needs VEIN_BASE_DOMAIN") {
		t.Errorf("serve = %v, want HTTPS on localhost refused", err)
	}
}

func TestTheHostPolicyAllowsOnlyAnOrganisationsAddress(t *testing.T) {
	exists := func(_ context.Context, slug string) error {
		if slug == "wattana" {
			return nil
		}
		return db.ErrNotFound
	}
	policy := hostPolicy("vein.example", exists)
	for _, host := range []string{"wattana.vein.example", "Wattana.Vein.Example"} {
		if err := policy(context.Background(), host); err != nil {
			t.Errorf("policy(%q) = %v, want allowed", host, err)
		}
	}
	for _, host := range []string{"vein.example", "other.vein.example", "a.wattana.vein.example",
		"wattana.vein.example.evil", "wattana.other.example", ".vein.example"} {
		if err := policy(context.Background(), host); err == nil {
			t.Errorf("policy(%q) allowed it", host)
		}
	}
	failing := hostPolicy("vein.example", func(context.Context, string) error { return errors.New("database down") })
	if err := failing(context.Background(), "wattana.vein.example"); err == nil || !strings.Contains(err.Error(), "database down") {
		t.Errorf("policy with a failing lookup = %v, want the failure", err)
	}
}

// selfSigned returns a TLS configuration with a certificate for host that
// pool trusts.
func selfSigned(t *testing.T, host string) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, pool
}

func TestServeTLSOnServesHTTPSWithHSTSAndSendsHTTPThere(t *testing.T) {
	const host = "wattana.vein.example"
	config, roots := selfSigned(t, host)
	httpsLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "app "+r.URL.Path) })
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveTLSOn(ctx, httpLn, httpsLn, (&autocert.Manager{}).HTTPHandler(nil), app, config, time.Second)
	}()

	// Every name goes to the listener it names by port, as DNS would send it.
	dialer := &net.Dialer{Timeout: waitLimit}
	client := &http.Client{
		Timeout: waitLimit,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if strings.HasSuffix(addr, ":443") {
					return dialer.DialContext(ctx, network, httpsLn.Addr().String())
				}
				return dialer.DialContext(ctx, network, httpLn.Addr().String())
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)

	t.Run("HTTPS answers with the app and the HSTS header", func(t *testing.T) {
		resp, err := client.Get("https://" + host + "/calendar")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body) // a short body; a read error shows as a wrong body
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != "app /calendar" || resp.Header.Get("Strict-Transport-Security") != hstsValue {
			t.Errorf("GET https = %d %q, HSTS %q", resp.StatusCode, body, resp.Header.Get("Strict-Transport-Security"))
		}
	})
	t.Run("HTTP sends the browser to HTTPS, path and query kept", func(t *testing.T) {
		resp, err := client.Get("http://" + host + "/shifts?date=2026-11-02")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://"+host+"/shifts?date=2026-11-02" {
			t.Errorf("GET http = %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
		}
	})

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveTLSOn after its context ended = %v, want nil", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("serveTLSOn did not return after its context ended")
	}
	for _, ln := range []net.Listener{httpsLn, httpLn} {
		if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
			_ = conn.Close()
			t.Errorf("%s still accepts connections", ln.Addr())
		}
	}
}

func TestServeTLSOnStopsBothWhenOneFails(t *testing.T) {
	config, _ := selfSigned(t, "wattana.vein.example")
	httpsLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("accept failed")
	done := make(chan error, 1)
	go func() {
		done <- serveTLSOn(context.Background(), failingListener{err: failure}, httpsLn, http.NotFoundHandler(),
			http.NotFoundHandler(), config, time.Second)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, failure) {
			t.Errorf("serveTLSOn = %v, want the HTTP listener's failure", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("serveTLSOn kept serving HTTPS after the HTTP listener failed")
	}
	if conn, err := net.DialTimeout("tcp", httpsLn.Addr().String(), time.Second); err == nil {
		_ = conn.Close()
		t.Errorf("the HTTPS listener still accepts connections")
	}
}

// serve with HTTPS on asks the database whether a name is an
// organisation's address before it asks for a certificate, so a name that
// is not one fails the handshake at once, with no call to the authority.
func TestServeOverHTTPSRefusesACertificateForAnUnknownAddress(t *testing.T) {
	addr, stop, done := startServe(t, envOf(map[string]string{
		"VEIN_DATABASE_URL":   testdb.New(t).Config().ConnString(),
		"VEIN_BASE_DOMAIN":    "vein.example",
		"VEIN_TLS_CACHE_DIR":  t.TempDir(),
		"VEIN_HTTPS_ADDR":     "127.0.0.1:0",
		"VEIN_ADDR":           "127.0.0.1:0",
		"VEIN_ACME_DIRECTORY": "https://acme.invalid/directory",
	}))
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: waitLimit}, "tcp", addr,
		&tls.Config{ServerName: "nobody.vein.example", InsecureSkipVerify: true}) // it must fail before any check
	if err == nil {
		_ = conn.Close()
		t.Fatal("the handshake for nobody.vein.example succeeded")
	}
	stop()
	if err := waitServe(t, done); err != nil {
		t.Errorf("serve after its context ended = %v, want nil", err)
	}
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api` fails to compile: `readTLSSettings`, `tlsSettings`, `hostPolicy`, `serveTLSOn` and `hstsValue` are undefined.

- [ ] **Step 3: Implement**

Create `src/server/cmd/vein-api/tls.go`:

```go
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// defaultHTTPSAddr and defaultHTTPAddr are where serve listens with HTTPS on
// when VEIN_HTTPS_ADDR and VEIN_ADDR are unset: the standard ports, which
// Let's Encrypt's challenges reach.
const (
	defaultHTTPSAddr = ":443"
	defaultHTTPAddr  = ":80"
)

// hstsValue is the Strict-Transport-Security header every HTTPS answer
// carries: browsers then use only HTTPS for the host for two years.
const hstsValue = "max-age=63072000"

// tlsSettings says how serve runs HTTPS, from VEIN_TLS_CACHE_DIR and the
// variables beside it. It is nil when HTTPS is off.
type tlsSettings struct {
	// cacheDir holds the account key and the certificates, so a restart
	// asks Let's Encrypt for none it already has.
	cacheDir string
	// httpsAddr serves the app and the API; httpAddr answers Let's
	// Encrypt's http-01 challenges and sends everything else to HTTPS.
	httpsAddr, httpAddr string
	// email is the contact Let's Encrypt warns about expiring certificates.
	email string
	// directory is the ACME directory: Let's Encrypt's, or its staging one.
	directory string
}

// readTLSSettings returns the HTTPS settings: nil, serving plain HTTP, when
// VEIN_TLS_CACHE_DIR is unset. With it set, serve gets certificates for
// each organisation's address from the ACME directory VEIN_ACME_DIRECTORY
// names (default Let's Encrypt), with VEIN_ACME_EMAIL as the contact, and
// listens on VEIN_HTTPS_ADDR (default :443) and VEIN_ADDR (default :80). It
// returns an error with the base domain localhost, which no certificate
// authority issues for, or with the dev proxy on.
func readTLSSettings(getenv func(string) string, domain string) (*tlsSettings, error) {
	dir := strings.TrimSpace(getenv("VEIN_TLS_CACHE_DIR"))
	if dir == "" {
		return nil, nil
	}
	if domain == defaultBaseDomain {
		return nil, errors.New("VEIN_TLS_CACHE_DIR needs VEIN_BASE_DOMAIN: no certificate is issued for localhost")
	}
	if strings.TrimSpace(getenv("VEIN_WEB_DEV_URL")) != "" {
		return nil, errors.New("VEIN_TLS_CACHE_DIR is for production; it cannot be set with VEIN_WEB_DEV_URL")
	}
	s := &tlsSettings{
		cacheDir:  dir,
		httpsAddr: getenv("VEIN_HTTPS_ADDR"),
		httpAddr:  getenv("VEIN_ADDR"),
		email:     strings.TrimSpace(getenv("VEIN_ACME_EMAIL")),
		directory: strings.TrimSpace(getenv("VEIN_ACME_DIRECTORY")),
	}
	if s.httpsAddr == "" {
		s.httpsAddr = defaultHTTPSAddr
	}
	if s.httpAddr == "" {
		s.httpAddr = defaultHTTPAddr
	}
	if s.directory == "" {
		s.directory = autocert.DefaultACMEDirectory
	}
	if u, err := url.Parse(s.directory); err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("VEIN_ACME_DIRECTORY must be an https URL, such as Let's Encrypt's staging directory")
	}
	return s, nil
}

// manager returns the certificate manager: it accepts the authority's terms,
// keeps what it gets in the cache directory, and asks only for the hosts
// policy allows.
func (s *tlsSettings) manager(policy autocert.HostPolicy) *autocert.Manager {
	return &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(s.cacheDir),
		HostPolicy: policy,
		Email:      s.email,
		Client:     &acme.Client{DirectoryURL: s.directory},
	}
}

// hostPolicy allows a certificate only for an organisation's address,
// <slug>.<domain>, with a slug exists finds; exists returns an error for a
// slug no organisation has. Any other name is refused before the
// authority is asked, so a stranger cannot spend the domain's certificate
// quota on names that wildcard DNS sends here.
func hostPolicy(domain string, exists func(ctx context.Context, slug string) error) autocert.HostPolicy {
	return func(ctx context.Context, host string) error {
		slug, ok := strings.CutSuffix(strings.ToLower(host), "."+domain)
		if !ok || slug == "" || strings.Contains(slug, ".") {
			return fmt.Errorf("no certificate for %q: not an organisation's address", host)
		}
		if err := exists(ctx, slug); err != nil {
			return fmt.Errorf("no certificate for %q: %w", host, err)
		}
		return nil
	}
}

// withHSTS adds the Strict-Transport-Security header to every answer of h.
func withHSTS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", hstsValue)
		h.ServeHTTP(w, r)
	})
}

// serveTLSOn serves h over TLS on httpsLn, with config's certificates and
// the HSTS header, and challenge, plain, on httpLn, until ctx ends; then it
// shuts both down within timeout, as serveOn does. If either fails first,
// it shuts the other down too, and returns every failure. It closes both
// listeners.
func serveTLSOn(ctx context.Context, httpLn, httpsLn net.Listener, challenge, h http.Handler,
	config *tls.Config, timeout time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2)
	run := func(ln net.Listener, h http.Handler) {
		err := serveOn(ctx, ln, h, timeout)
		if err != nil {
			cancel()
		}
		errs <- err
	}
	go run(tls.NewListener(httpsLn, config), withHSTS(h))
	go run(httpLn, challenge)
	return errors.Join(<-errs, <-errs)
}
```

Modify `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index f25d260..70963ad 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -56,3 +56,22 @@ file `PGPASSFILE` names (`host:port:database:user:password`, mode 0600).
 database with `sql/roles.sql`, backs it up, restores it into a second one,
 and serves that as `vein_app`.
 
+## HTTPS
+
+`vein-api` terminates TLS itself, with no proxy in front: with
+`VEIN_TLS_CACHE_DIR` set it gets a Let's Encrypt certificate for each
+organisation's address, `<slug>.<base domain>`, the first time someone
+opens it, and renews it before it expires. It listens on `:443` for HTTPS
+and on `:80` for Let's Encrypt's challenges, sending every other request
+to HTTPS. A name that is not an organisation's address gets no
+certificate, so wildcard DNS cannot make it spend the domain's quota.
+
+DNS needs one wildcard record, `*.<base domain>`, pointing at the server
+(see Hosting). A new organisation needs no DNS or certificate step:
+`vein-api create-org`, then open its address.
+
+For a first deploy, set `VEIN_ACME_DIRECTORY` to Let's Encrypt's staging
+directory and check that `https://<slug>.<base domain>/healthz` answers
+(with `curl -k`); then unset it, delete the cache directory's contents and
+restart.
+
```

Modify `src/server/README.md`:

```diff
diff --git a/src/server/README.md b/src/server/README.md
index 2a6b1f2..87780ea 100644
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -93,6 +93,10 @@ and refuses to start on a bad one:
 | `VEIN_WEB_DIR` | unset: no app | The app's static export, `../web/out` after `pnpm build` in `src/web`, read once when the server starts, so restart the server after a new build. Every path that `/api` and `GET /healthz` do not take is the app's: the page `<path>.html` or `<path>/index.html`, else the file the path names, else `404.html` with status 404. A path with a segment starting with `.`, other than `.well-known`, is always the 404 page. Each page is sent under a Content-Security-Policy that allows its own inline scripts by their hashes and nothing else inline. |
 | `VEIN_WEB_DEV_URL` | unset | Development only: the address of `pnpm dev` (`next dev`) on this machine, `localhost`, `127.0.0.1` or `[::1]`, such as `http://127.0.0.1:3000`. The server passes the app's paths to it with the host unchanged. Not with `VEIN_WEB_DIR`, and only with the base domain `localhost`. While it is set, `VEIN_ADDR` defaults to `127.0.0.1:8080` and must be a loopback address, since the dev server runs whatever code it is sent. |
 | `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through at an organisation that has not connected its own LINE Official Account in Settings (`PUT /api/v1/settings/line`); once it has, linking uses the organisation's channel. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as each channel's callback URL. |
+| `VEIN_TLS_CACHE_DIR` | unset: plain HTTP | Production: serve HTTPS on `VEIN_HTTPS_ADDR` with a Let's Encrypt certificate for each organisation's address, kept in this directory, which must survive restarts. `VEIN_ADDR` then defaults to `:80` and only answers the certificate challenges and redirects to HTTPS. A certificate is asked for only for `<slug>.<base domain>` with a slug an organisation has. Every HTTPS answer carries `Strict-Transport-Security`. Not with the base domain `localhost` or `VEIN_WEB_DEV_URL`. |
+| `VEIN_HTTPS_ADDR` | `:443` | Where HTTPS listens, with `VEIN_TLS_CACHE_DIR`. |
+| `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates. |
+| `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
 
 Create an organisation with its first Org Admin, who gets a one-time code
 to sign in with (valid 72 hours). Like serving, `create-org` connects as
```

Modify `src/server/cmd/vein-api/main.go`:

```diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
index d225fb7..c5f9379 100644
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -14,7 +14,12 @@
 //	                  rebuild) or, in development, proxied to the Next dev
 //	                  server on this machine at VEIN_WEB_DEV_URL, if either
 //	                  is set; with the dev proxy, VEIN_ADDR must be a
-//	                  loopback address and defaults to 127.0.0.1:8080
+//	                  loopback address and defaults to 127.0.0.1:8080;
+//	                  with VEIN_TLS_CACHE_DIR set, it serves HTTPS on
+//	                  VEIN_HTTPS_ADDR (default :443) with Let's Encrypt
+//	                  certificates for each organisation's address, and
+//	                  VEIN_ADDR (default :80) only answers the certificate
+//	                  challenges and redirects to HTTPS
 //	vein-api migrate  apply the database migrations, connecting as the
 //	                  schema owner from VEIN_MIGRATE_URL
 //	vein-api version  print the build's version
@@ -54,6 +59,7 @@ import (
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/httpapi"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
+	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 )
 
 // shutdownTimeout bounds how long serve waits for requests in flight once
@@ -199,6 +205,10 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
 	}
+	tlsOn, err := readTLSSettings(getenv, deps.BaseDomain)
+	if err != nil {
+		return fmt.Errorf("serve: %w", err)
+	}
 	addr, err := listenAddr(getenv)
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
@@ -216,6 +226,9 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	// waits for requests using it.
 	defer pool.Close()
 
+	if tlsOn != nil {
+		return serveTLS(ctx, tlsOn, deps, listen, ready)
+	}
 	ln, err := listen(ctx, "tcp", addr)
 	if err != nil {
 		return fmt.Errorf("serve: %w", err)
@@ -227,6 +240,31 @@ func serve(ctx context.Context, getenv func(string) string, listen listenFunc, r
 	return serveOn(ctx, ln, httpapi.NewServer(deps), shutdownTimeout)
 }
 
+// serveTLS serves deps over HTTPS on s's addresses, with certificates for
+// each organisation's address (see hostPolicy), until ctx ends. ready, if
+// not nil, gets the HTTPS address.
+func serveTLS(ctx context.Context, s *tlsSettings, deps httpapi.Deps, listen listenFunc, ready func(addr string)) error {
+	m := s.manager(hostPolicy(deps.BaseDomain, func(ctx context.Context, slug string) error {
+		_, err := org.IDBySlug(ctx, deps.Pool, slug)
+		return err
+	}))
+	httpsLn, err := listen(ctx, "tcp", s.httpsAddr)
+	if err != nil {
+		return fmt.Errorf("serve: %w", err)
+	}
+	httpLn, err := listen(ctx, "tcp", s.httpAddr)
+	if err != nil {
+		_ = httpsLn.Close() // never served; the listen error is the one to report
+		return fmt.Errorf("serve: %w", err)
+	}
+	if ready != nil {
+		ready(httpsLn.Addr().String())
+	}
+	slog.InfoContext(ctx, "vein-api: serving", "version", version,
+		"https", httpsLn.Addr().String(), "http", httpLn.Addr().String())
+	return serveTLSOn(ctx, httpLn, httpsLn, m.HTTPHandler(nil), httpapi.NewServer(deps), m.TLSConfig(), shutdownTimeout)
+}
+
 // serverDeps returns the server's settings: the pool, the base domain from
 // VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
 // base domain, localhost, which development reaches over plain HTTP, and the
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
GOFLAGS=-mod=readonly go build ./...
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race ./cmd/vein-api
git diff --exit-code go.mod go.sum
```

Expected: every command exits 0.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/server/README.md \
  src/server/cmd/vein-api/main.go \
  src/server/cmd/vein-api/tls.go \
  src/server/cmd/vein-api/tls_test.go
git commit -m "<ticket> feat: serve HTTPS with automatic certificates"
```

---

### Task 5: Package a release and run it under systemd (AC-60 in part)

One archive to install, and systemd to keep it running. AC-60 in part:
systemd restarts the server whenever it stops, and the backup runs every
night. Host recovery and watching are Tasks 7 and 8.

- **`build-release.sh amd64|arm64`** builds, in
  `dist/vein-<version>-linux-<arch>.tar.gz` with its SHA-256 beside it:
  - the app's export;
  - a static `vein-api` (`CGO_ENABLED=0`, `-trimpath`), stamped with
    `git describe`;
  - `deploy/`, `VERSION` and the release layout the units expect.
- **`install.sh`**, run as root from the unpacked release:
  - creates the system users `vein` and `vein-owner` and the directories;
  - copies the release into `/opt/vein/releases/<version>` and the units
    into `/etc/systemd/system`;
  - on the first run, copies the two templates to `/etc/vein` and stops
    for them to be filled in;
  - then points `/opt/vein/current` at the release, runs
    `vein-migrate.service` and stops if it fails;
  - enables the backup timer and restarts `vein-api`.
- **The units:**
  - `vein-api.service`: as `vein`, with `Restart=always` after 2 seconds
    and `StartLimitIntervalSec=0`, so systemd never gives up. It waits 20
    seconds on a stop, longer than `vein-api`'s own 10, and holds only
    `CAP_NET_BIND_SERVICE`, under systemd's sandboxing.
  - `vein-migrate.service` and `vein-backup.service`: one-shots as
    `vein-owner`.
  - `vein-backup.timer`: 02:30 Bangkok time every night, and at boot after
    a missed night.
- **Two templates, no passwords:**
  - `vein.env` (serving) names `vein_app`'s password file and never the
    owner;
  - `owner.env` (migrating and backing up) names the owner's;
  - both connect with `sslmode=verify-full`.
- **The tests** read the units and templates, as systemd and `serve` would:
  - restarts, the stop timeout against `shutdownTimeout`, the paths of the
    release layout, and the users;
  - the timer and its directory;
  - that the filled-in `vein.env` passes `serverDeps` and
    `readTLSSettings`, with Secure cookies and HTTPS on 443 and 80;
  - that no URL carries a password.

**Files:**
- Create: `src/deploy/build-release.sh`, `src/deploy/install.sh`, `src/deploy/owner.env.example`, `src/deploy/systemd/vein-api.service`, `src/deploy/systemd/vein-backup.service`, `src/deploy/systemd/vein-backup.timer`, `src/deploy/systemd/vein-migrate.service`, `src/deploy/vein.env.example`
- Modify: `.gitignore`, `src/deploy/README.md`
- Test: `src/server/cmd/vein-api/deploy_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/deploy_test.go`:

```go
package main

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// deployDir is src/deploy, from this package's directory.
const deployDir = "../../../deploy"

// unit is a systemd unit file: its sections, each a map from a key to its
// values in order.
type unit map[string]map[string][]string

// readUnit reads the unit file name in src/deploy/systemd.
func readUnit(t *testing.T, name string) unit {
	t.Helper()
	f, err := os.Open(filepath.Join(deployDir, "systemd", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, section := unit{}, ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = line[1 : len(line)-1]
			u[section] = map[string][]string{}
		default:
			k, v, ok := strings.Cut(line, "=")
			if !ok || section == "" {
				t.Fatalf("%s: cannot read %q", name, line)
			}
			u[section][strings.TrimSpace(k)] = append(u[section][strings.TrimSpace(k)], strings.TrimSpace(v))
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return u
}

// one returns the single value of key in section, failing the test if it
// has none or several.
func (u unit) one(t *testing.T, section, key string) string {
	t.Helper()
	if v := u[section][key]; len(v) == 1 {
		return v[0]
	}
	t.Fatalf("[%s] %s = %q, want one value", section, key, u[section][key])
	return ""
}

// readEnvFile reads an environment file in src/deploy, as systemd's
// EnvironmentFile does for the plain KEY=VALUE lines these use.
func readEnvFile(t *testing.T, name string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, name))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s: cannot read %q", name, line)
		}
		env[k] = v
	}
	return env
}

// seconds reads a systemd time span given in plain seconds.
func seconds(t *testing.T, v string) time.Duration {
	t.Helper()
	n, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("time span %q: want plain seconds", v)
	}
	return time.Duration(n) * time.Second
}

// AC-60: systemd starts vein-api at boot and again whenever it stops, for
// ever, and gives it time to finish its requests when it is stopped.
func TestAC60TheServiceRestartsWheneverItStops(t *testing.T) {
	u := readUnit(t, "vein-api.service")
	t.Run("AC-60/restarts at once, whatever stopped it, and never gives up", func(t *testing.T) {
		if got := u.one(t, "Service", "Restart"); got != "always" {
			t.Errorf("Restart = %s, want always", got)
		}
		if got := seconds(t, u.one(t, "Service", "RestartSec")); got > 5*time.Second {
			t.Errorf("RestartSec = %v, want at most 5s", got)
		}
		if got := u.one(t, "Unit", "StartLimitIntervalSec"); got != "0" {
			t.Errorf("StartLimitIntervalSec = %s, want 0: no limit on restarts", got)
		}
		if got := u.one(t, "Install", "WantedBy"); got != "multi-user.target" {
			t.Errorf("WantedBy = %s, want multi-user.target, to start at boot", got)
		}
	})
	t.Run("AC-60/a stop waits longer than vein-api's own shutdown", func(t *testing.T) {
		if got := u.one(t, "Service", "KillSignal"); got != "SIGTERM" {
			t.Errorf("KillSignal = %s, want SIGTERM, which vein-api shuts down on", got)
		}
		if got := seconds(t, u.one(t, "Service", "TimeoutStopSec")); got <= shutdownTimeout {
			t.Errorf("TimeoutStopSec = %v, want more than vein-api's %v", got, shutdownTimeout)
		}
	})
	t.Run("AC-60/it serves, as vein, from the current release", func(t *testing.T) {
		if got := u.one(t, "Service", "ExecStart"); got != "/opt/vein/current/bin/vein-api" {
			t.Errorf("ExecStart = %s, want the binary with no argument: serving never migrates", got)
		}
		if got := u.one(t, "Service", "User"); got != "vein" {
			t.Errorf("User = %s, want vein", got)
		}
		if got := u.one(t, "Service", "EnvironmentFile"); got != "/etc/vein/vein.env" {
			t.Errorf("EnvironmentFile = %s", got)
		}
		if got := u.one(t, "Service", "AmbientCapabilities"); got != "CAP_NET_BIND_SERVICE" {
			t.Errorf("AmbientCapabilities = %s, want only ports below 1024", got)
		}
	})
}

// AC-60: the database is dumped every night, as the owner, into the
// directory the owner's settings name, and a missed night runs at boot.
func TestAC60TheDatabaseIsBackedUpEveryNight(t *testing.T) {
	timer := readUnit(t, "vein-backup.timer")
	backup := readUnit(t, "vein-backup.service")
	owner := readEnvFile(t, "owner.env.example")
	t.Run("AC-60/every night in Bangkok, and at boot after a missed one", func(t *testing.T) {
		if got := timer.one(t, "Timer", "OnCalendar"); !strings.HasPrefix(got, "*-*-* ") || !strings.HasSuffix(got, " Asia/Bangkok") {
			t.Errorf("OnCalendar = %s, want a time every day in Asia/Bangkok", got)
		}
		if got := timer.one(t, "Timer", "Persistent"); got != "true" {
			t.Errorf("Persistent = %s, want true", got)
		}
		if got := timer.one(t, "Timer", "Unit"); got != "vein-backup.service" {
			t.Errorf("Unit = %s", got)
		}
		if got := timer.one(t, "Install", "WantedBy"); got != "timers.target" {
			t.Errorf("WantedBy = %s", got)
		}
	})
	t.Run("AC-60/backup.sh, as the owner, into the owner's backup directory", func(t *testing.T) {
		if got := backup.one(t, "Service", "ExecStart"); got != "/opt/vein/current/deploy/backup.sh" {
			t.Errorf("ExecStart = %s", got)
		}
		if got := backup.one(t, "Service", "User"); got != "vein-owner" {
			t.Errorf("User = %s, want vein-owner", got)
		}
		if got := backup.one(t, "Service", "EnvironmentFile"); got != "/etc/vein/owner.env" {
			t.Errorf("EnvironmentFile = %s", got)
		}
		dir := owner["VEIN_BACKUP_DIR"]
		if dir == "" || !slices.Contains(backup["Service"]["ReadWritePaths"], dir) {
			t.Errorf("VEIN_BACKUP_DIR %q is not among ReadWritePaths %q", dir, backup["Service"]["ReadWritePaths"])
		}
	})
}

// AC-60: the settings a release ships start the server as production
// needs, with HTTPS on the standard ports, and keep every password and the
// owner's settings out of the serving process's environment.
func TestAC60TheShippedSettingsStartTheServer(t *testing.T) {
	app := readEnvFile(t, "vein.env.example")
	owner := readEnvFile(t, "owner.env.example")
	filled := func(env map[string]string) map[string]string {
		out := map[string]string{}
		r := strings.NewReplacer("<database host>", "db.vein.example", "<base domain>", "vein.example",
			"<operations email>", "ops@vein.example")
		for k, v := range env {
			out[k] = r.Replace(v)
		}
		return out
	}
	t.Run("AC-60/the settings are accepted, with Secure cookies and HTTPS on 443 and 80", func(t *testing.T) {
		env := filled(app)
		if env["VEIN_WEB_DIR"] != "/opt/vein/current/web" {
			t.Errorf("VEIN_WEB_DIR = %q, want the release's web/", env["VEIN_WEB_DIR"])
		}
		delete(env, "VEIN_WEB_DIR") // no build here; TestServerDepsReadsTheApp covers reading one
		deps, err := serverDeps(nil, envOf(env))
		if err != nil || !deps.SecureCookies || deps.BaseDomain != "vein.example" {
			t.Fatalf("serverDeps = %+v, %v", deps, err)
		}
		s, err := readTLSSettings(envOf(env), deps.BaseDomain)
		if err != nil || s == nil || s.httpsAddr != ":443" || s.httpAddr != ":80" || s.email != "ops@vein.example" {
			t.Errorf("readTLSSettings = %+v, %v", s, err)
		}
		if _, err := newLogger(envOf(env), os.Stderr); err != nil || env["VEIN_LOG_FORMAT"] != "json" {
			t.Errorf("VEIN_LOG_FORMAT = %q, %v; want json", env["VEIN_LOG_FORMAT"], err)
		}
	})
	t.Run("AC-60/no password in a URL, and each role's password file apart", func(t *testing.T) {
		for name, raw := range map[string]string{"VEIN_DATABASE_URL": app["VEIN_DATABASE_URL"], "VEIN_MIGRATE_URL": owner["VEIN_MIGRATE_URL"]} {
			u, err := url.Parse(filled(map[string]string{"u": raw})["u"])
			if err != nil || u.User == nil {
				t.Fatalf("%s = %q: %v", name, raw, err)
			}
			if _, set := u.User.Password(); set {
				t.Errorf("%s carries a password", name)
			}
			if u.Query().Get("sslmode") != "verify-full" {
				t.Errorf("%s: sslmode %q, want verify-full", name, u.Query().Get("sslmode"))
			}
		}
		if app["PGPASSFILE"] == "" || owner["PGPASSFILE"] == "" || app["PGPASSFILE"] == owner["PGPASSFILE"] {
			t.Errorf("PGPASSFILE = %q and %q, want two different files", app["PGPASSFILE"], owner["PGPASSFILE"])
		}
		if _, ok := app["VEIN_MIGRATE_URL"]; ok {
			t.Error("vein.env names the owner: the serving process must not reach it")
		}
	})
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run 'TestAC60The'` fails: `../../../deploy/systemd/vein-api.service` and the templates do not exist.

- [ ] **Step 3: Implement**

Create `src/deploy/build-release.sh`:

```sh
#!/bin/sh
# Builds a release of Vein for a Linux server: the app's static export, the
# vein-api binary for GOARCH, and this directory's scripts and units, in
# dist/vein-<version>-linux-<arch>.tar.gz with its SHA-256 beside it. The
# version is git describe's. (Plan 6, Task 5.)
#
# Usage: src/deploy/build-release.sh amd64|arm64
# Needs: Go, Node 22 with pnpm (corepack enable), git.
set -eu

case ${1:-} in
amd64 | arm64) arch=$1 ;;
*)
	echo "usage: build-release.sh amd64|arm64" >&2
	exit 2
	;;
esac
root=$(cd "$(dirname "$0")/../.." && pwd)
version=$(git -C "$root" describe --tags --always --dirty)
name=vein-$version-linux-$arch
stage=$root/dist/$name
rm -rf "$stage" "$stage.tar.gz" "$stage.tar.gz.sha256"
mkdir -p "$stage/bin" "$stage/deploy"

(cd "$root/src/web" && pnpm install --frozen-lockfile && pnpm build)
cp -R "$root/src/web/out" "$stage/web"

(cd "$root/src/server" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch \
	go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/bin/vein-api" ./cmd/vein-api)

cp "$root/src/deploy/backup.sh" "$root/src/deploy/restore.sh" "$root/src/deploy/install.sh" \
	"$root/src/deploy/vein.env.example" "$root/src/deploy/owner.env.example" "$root/src/deploy/README.md" "$stage/deploy/"
cp -R "$root/src/deploy/sql" "$root/src/deploy/systemd" "$stage/deploy/"
echo "$version" > "$stage/VERSION"

tar -C "$root/dist" -czf "$stage.tar.gz" "$name"
(cd "$root/dist" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
rm -rf "$stage"
echo "$stage.tar.gz"
```

Create `src/deploy/install.sh`:

```sh
#!/bin/sh
# Installs the release this script is in on the server, migrates the
# database and restarts vein-api. Run as root from the unpacked release:
#
#   tar -xzf vein-<version>-linux-<arch>.tar.gz
#   sudo vein-<version>-linux-<arch>/deploy/install.sh
#
# The first run creates the users vein, which serves, and vein-owner, which
# migrates and backs up, and copies the configuration templates to
# /etc/vein; fill them in (README, "Install") and run it again. A release
# already installed is replaced. (Plan 6, Task 5.)
set -eu

release=$(cd "$(dirname "$0")/.." && pwd)
version=$(cat "$release/VERSION")
case $version in
'' | */* | .*)
	echo "install: bad VERSION in $release" >&2
	exit 1
	;;
esac

for user in vein vein-owner; do
	if ! id "$user" > /dev/null 2>&1; then
		useradd --system --user-group --home-dir /nonexistent --shell /usr/sbin/nologin "$user"
	fi
done
install -d -m 0755 /opt/vein/releases
# Readable by all, so each user reaches its own password file, which
# only it reads; the env files are root's.
install -d -m 0755 -o root -g root /etc/vein
install -d -m 0700 -o vein-owner -g vein-owner /var/backups/vein

target=/opt/vein/releases/$version
rm -rf "$target.new"
cp -R "$release" "$target.new"
chown -R root:root "$target.new"
rm -rf "$target"
mv "$target.new" "$target"

for unit in "$release"/deploy/systemd/*; do
	install -m 0644 "$unit" /etc/systemd/system/
done
systemctl daemon-reload

missing=
for f in vein.env owner.env; do
	if [ ! -e "/etc/vein/$f" ]; then
		install -m 0600 -o root -g root "$release/deploy/$f.example" "/etc/vein/$f"
		missing="$missing /etc/vein/$f"
	fi
done
if [ -n "$missing" ]; then
	echo "install: fill in$missing and the password files they name, then run install.sh again" >&2
	exit 1
fi

previous=$(readlink /opt/vein/current || true)
ln -sfn "$target" /opt/vein/current.new
mv -T /opt/vein/current.new /opt/vein/current
if ! systemctl start vein-migrate.service; then
	echo "install: migrate failed; /opt/vein/current is $target, and the previous release was ${previous:-none}" >&2
	exit 1
fi
systemctl enable --now vein-backup.timer
systemctl enable vein-api.service
systemctl restart vein-api.service
echo "install: vein-api $version is running; the previous release was ${previous:-none}"
```

Create `src/deploy/owner.env.example`:

```sh
# /etc/vein/owner.env: the owner's settings, for vein-migrate.service and
# vein-backup.service, read as root (mode 0600). The owner's password is in
# /etc/vein/owner.pgpass, owned by vein-owner, mode 0600, one line:
#   <database host>:5432:vein:vein_owner:<password>
# vein-api's own process never reads this file or that one. (Plan 6, Task 5.)
VEIN_MIGRATE_URL=postgres://vein_owner@<database host>:5432/vein?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem
PGPASSFILE=/etc/vein/owner.pgpass
VEIN_BACKUP_DIR=/var/backups/vein
VEIN_BACKUP_KEEP=7
# A program that copies each dump to storage in the hosting region (AC-62),
# such as /opt/vein/current/deploy/aws/upload-backup.sh; unset keeps the
# dumps on this server only.
#VEIN_BACKUP_UPLOAD=
```

Create `src/deploy/systemd/vein-api.service`:

```ini
# vein-api, serving the app and the API over HTTPS (Plan 6, Task 5; AC-60).
[Unit]
Description=Vein API and app
After=network-online.target
Wants=network-online.target
# Never give up restarting: the default stops after 5 starts in 10 seconds.
StartLimitIntervalSec=0

[Service]
Type=simple
User=vein
Group=vein
EnvironmentFile=/etc/vein/vein.env
ExecStart=/opt/vein/current/bin/vein-api
Restart=always
RestartSec=2
# vein-api waits up to 10 seconds for requests in flight after SIGTERM.
KillSignal=SIGTERM
TimeoutStopSec=20
# Ports 80 and 443, and nothing else a root process could do.
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
StateDirectory=vein
UMask=0077
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

Create `src/deploy/systemd/vein-backup.service`:

```ini
# One backup of the database, as the owner (Plan 6, Tasks 3 and 5; AC-60).
[Unit]
Description=Vein database backup
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
User=vein-owner
Group=vein-owner
EnvironmentFile=/etc/vein/owner.env
ExecStart=/opt/vein/current/deploy/backup.sh
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
ReadWritePaths=/var/backups/vein
```

Create `src/deploy/systemd/vein-backup.timer`:

```ini
# Every night at 02:30 in Bangkok, when no ward changes rosters; a night
# the server was off runs at the next boot (Plan 6, Task 5; AC-60).
[Unit]
Description=Nightly Vein database backup

[Timer]
OnCalendar=*-*-* 02:30:00 Asia/Bangkok
Persistent=true
Unit=vein-backup.service

[Install]
WantedBy=timers.target
```

Create `src/deploy/systemd/vein-migrate.service`:

```ini
# vein-api migrate, as the owner; install.sh starts it before vein-api
# restarts on a new release (Plan 6, Task 5).
[Unit]
Description=Vein database migrations
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
User=vein-owner
Group=vein-owner
EnvironmentFile=/etc/vein/owner.env
ExecStart=/opt/vein/current/bin/vein-api migrate
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
```

Create `src/deploy/vein.env.example`:

```sh
# /etc/vein/vein.env: vein-api's settings, read by vein-api.service as root
# (mode 0600). No password goes here: vein_app's is in /etc/vein/app.pgpass,
# owned by vein, mode 0600, one line:
#   <database host>:5432:vein:vein_app:<password>
# Replace every <...>. (Plan 6, Task 5; src/server/README.md lists them all.)
VEIN_DATABASE_URL=postgres://vein_app@<database host>:5432/vein?sslmode=verify-full&sslrootcert=/etc/vein/database-ca.pem
PGPASSFILE=/etc/vein/app.pgpass
VEIN_BASE_DOMAIN=<base domain>
VEIN_WEB_DIR=/opt/vein/current/web
VEIN_TLS_CACHE_DIR=/var/lib/vein/tls
VEIN_ACME_EMAIL=<operations email>
VEIN_LOG_FORMAT=json
# The server's own LINE Login channel, until the pilot hospital connects its
# own in Settings (AC-08). Set both or neither.
#VEIN_LINE_CHANNEL_ID=
#VEIN_LINE_CHANNEL_SECRET=
```

Make the scripts executable:

```sh
chmod +x src/deploy/build-release.sh src/deploy/install.sh
```

Modify `.gitignore`:

```diff
diff --git a/.gitignore b/.gitignore
index c18dd8d..9d018c9 100644
--- a/.gitignore
+++ b/.gitignore
@@ -1 +1,2 @@
 __pycache__/
+/dist/
```

Modify `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 70963ad..3301bb2 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -75,3 +75,52 @@ directory and check that `https://<slug>.<base domain>/healthz` answers
 (with `curl -k`); then unset it, delete the cache directory's contents and
 restart.
 
+## Release
+
+`build-release.sh amd64|arm64` builds, from a clean checkout, the app's
+export and a static `vein-api` for Linux, stamped with `git describe`'s
+version, into `dist/vein-<version>-linux-<arch>.tar.gz`, with its SHA-256
+beside it. The archive holds `bin/vein-api`, `web/` (the export), `deploy/`
+(these scripts, the units and the templates) and `VERSION`.
+
+## Install
+
+On the server, one Linux machine with systemd, the release lives in
+`/opt/vein/releases/<version>`, and `/opt/vein/current` points at the one
+running. Two system users split the database roles:
+
+| User | Runs | Reads |
+|---|---|---|
+| `vein` | `vein-api.service`, serving on 80 and 443 | `/etc/vein/app.pgpass` (vein_app's password) |
+| `vein-owner` | `vein-migrate.service`, `vein-backup.service` | `/etc/vein/owner.pgpass` (the owner's password) |
+
+So the serving process never holds the owner's password, which row-level
+security does not restrict.
+
+**(human)** Copy the release to the server, check its SHA-256, unpack it
+and run `sudo vein-<version>-linux-<arch>/deploy/install.sh`. The first
+run creates the users and copies `vein.env.example` and
+`owner.env.example` to `/etc/vein/vein.env` and `/etc/vein/owner.env`,
+then stops. Fill them in, write the two password files (mode 0600, each
+owned by its user, one line `host:5432:vein:<role>:<password>`), put the
+database's CA certificate at `/etc/vein/database-ca.pem`, and run it
+again. It then:
+
+1. points `/opt/vein/current` at the release;
+2. runs `vein-migrate.service` (`vein-api migrate` as the owner) and stops
+   if it fails;
+3. enables `vein-backup.timer`, every night at 02:30 Bangkok time;
+4. enables and restarts `vein-api.service`.
+
+`vein-api.service` restarts vein-api 2 seconds after it stops, for any
+reason, with no limit on restarts, and gives it 20 seconds to finish its
+requests on a stop (AC-60). Check it with `systemctl status vein-api` and
+`journalctl -u vein-api`.
+
+**Roll back** by pointing `/opt/vein/current` at the previous release and
+restarting: `sudo ln -sfn /opt/vein/releases/<previous> /opt/vein/current
+&& sudo systemctl restart vein-api`. Migrations are forward-only, so roll
+back only to a release whose code runs on the migrated schema; when a
+release adds a migration, its ticket says whether the previous one still
+does.
+
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api
shellcheck -s sh ../deploy/*.sh   # if installed
cd ../.. && src/deploy/build-release.sh amd64 && (cd dist && sha256sum -c ./*.sha256)
```

To check the units the way systemd reads them, without installing them,
give `systemd-analyze` a scratch root that holds the system's own units:

```sh
root=$(mktemp -d) && mkdir -p "$root/usr/lib/systemd" "$root/etc/systemd/system" \
  "$root/opt/vein/current/bin" "$root/opt/vein/current/deploy" "$root/etc/vein"
cp -a /usr/lib/systemd/system "$root/usr/lib/systemd/" && cp src/deploy/systemd/* "$root/etc/systemd/system/"
cp /bin/true "$root/opt/vein/current/bin/vein-api" && cp src/deploy/backup.sh "$root/opt/vein/current/deploy/"
touch "$root/etc/vein/vein.env" "$root/etc/vein/owner.env"
systemd-analyze verify --root="$root" /etc/systemd/system/vein-api.service /etc/systemd/system/vein-migrate.service \
  /etc/systemd/system/vein-backup.service /etc/systemd/system/vein-backup.timer
```

Expected: the tests pass; the archive and its checksum are in `dist/`
and `sha256sum -c` says `OK`; `systemd-analyze verify` prints nothing.
**Unverified:** `install.sh` on a real server. Running it creates system
users and writes `/opt`, `/etc` and systemd's units, so the verification
copy only checked it with shellcheck. Task 9's step 4 is its first run.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add .gitignore \
  src/deploy/README.md \
  src/deploy/build-release.sh \
  src/deploy/install.sh \
  src/deploy/owner.env.example \
  src/deploy/systemd/vein-api.service \
  src/deploy/systemd/vein-backup.service \
  src/deploy/systemd/vein-backup.timer \
  src/deploy/systemd/vein-migrate.service \
  src/deploy/vein.env.example \
  src/server/cmd/vein-api/deploy_test.go
git commit -m "<ticket> feat: package a release and run it under systemd"
```

---

### Task 6: Run every check on every push

**Gated on open questions 6 and 7:** start this task only once the user
approves the four GitHub Actions and the PostgreSQL apt repository. If
they decline the Actions, close the ticket as won't do; every check stays
the developer's and QA's, run by hand as now. If they decline only the apt
repository, drop that step and `VEIN_TEST_REQUIRE_PG_TOOLS`; the tests of
Tasks 2 and 3 then skip in CI and run only on machines with the client
programs.

CI runs, on every push, what the workflow runs by hand. Enabler: it
guards every later ticket, and builds the releases Task 9 installs.

- **One job, `check`**, on `ubuntu-24.04`, 30 minutes at most, in this
  order:
  1. PostgreSQL 17 from `src/server/compose.yaml`, and PostgreSQL 17's
     client programs from the PostgreSQL project's apt repository;
  2. gofmt, vet and `go test -race`, with
     `VEIN_PG_BIN=/usr/lib/postgresql/17/bin` and
     `VEIN_TEST_REQUIRE_PG_TOOLS=1`, as `go test -json` into
     `test-results/go.json`, with each failed test's output printed (jq);
  3. the web install with `--frozen-lockfile`, and its checks and build;
  4. Playwright on the build;
  5. `ac_coverage.py --check` over every `done` ticket (D3).
- **A second job, `release`**, only on `main` after `check` passes, builds
  both architectures and uploads them as the artifact `vein-release`, kept
  90 days.
- **Least privilege:** `permissions: contents: read`, and
  `persist-credentials: false`. Each action is pinned to the commit of its
  tag, with the tag in a comment:
  - `actions/checkout` v7.0.1 (`3d3c42e5…`);
  - `actions/setup-go` v7.0.0 (`b7ad1dad…`);
  - `actions/setup-node` v7.1.0 (`949feb24…`);
  - `actions/upload-artifact` v7.0.2 (`cf430e03…`).
- **Concurrency:** a newer push to the same branch cancels the run before.
- The error-text guard stays in Go (D2).

**Files:**
- Create: `.github/workflows/ci.yml`
- Modify: `.gitignore`, `README.md`, `src/deploy/README.md`

- [ ] **Step 1: Write the workflow**

Create `.github/workflows/ci.yml`:

```yaml
# Every push runs every check the delivery workflow runs by hand: the Go
# suite with -race on PostgreSQL 17, the web checks, the build, Playwright on
# the build, and the AC coverage of every done ticket. See src/deploy/README.md.
name: ci

on:
  push:
  workflow_dispatch:

permissions:
  contents: read

concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true

jobs:
  check:
    runs-on: ubuntu-24.04
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0
        with:
          go-version-file: src/server/go.mod
          cache-dependency-path: src/server/go.sum
      - uses: actions/setup-node@949feb2413d6458794dcd2491c4babbbce0c15c1 # v7.1.0
        with:
          node-version: '22'
          package-manager-cache: false

      - name: Start PostgreSQL 17
        working-directory: src/server
        run: docker compose up -d --wait
      - name: PostgreSQL 17 client programs
        # psql, pg_dump and pg_restore for the deployment scripts' tests,
        # from the PostgreSQL project's apt repository: Ubuntu's own are 16,
        # and pg_dump refuses a newer server.
        run: |
          sudo apt-get update
          sudo apt-get install -y postgresql-common
          sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
          sudo apt-get install -y postgresql-client-17

      - name: Go formatting and vet
        working-directory: src/server
        run: |
          unformatted=$(gofmt -l .)
          if [ -n "$unformatted" ]; then echo "gofmt needed:"; echo "$unformatted"; exit 1; fi
          go vet ./...
      - name: Go tests
        working-directory: src/server
        env:
          VEIN_PG_BIN: /usr/lib/postgresql/17/bin
          VEIN_TEST_REQUIRE_PG_TOOLS: '1'
        run: |
          mkdir -p ../../test-results
          status=0
          go test -race -json ./... > ../../test-results/go.json || status=$?
          # Print the output of every failed test and package, as go test would.
          jq -js '[.[] | select(.Action == "fail") | [.Package, .Test]] as $failed
            | .[] | select(.Action == "output") | select([.Package, .Test] as $k | $failed | index([$k]))
            | .Output' ../../test-results/go.json
          exit "$status"

      - name: Web dependencies
        working-directory: src/web
        run: |
          corepack enable
          pnpm install --frozen-lockfile
      - name: Web checks
        working-directory: src/web
        run: |
          pnpm format:check
          pnpm lint
          pnpm typecheck
          pnpm test:json
          pnpm build
          pnpm check:api
      - name: Playwright on the build
        working-directory: src/web
        run: |
          pnpm exec playwright install --with-deps chromium
          pnpm test:e2e

      - name: AC coverage of the done tickets
        if: ${{ !cancelled() }}
        run: |
          # Only the done tickets: the story's later plans have no tests yet.
          mapfile -t finished < <(grep -l '^status: done' docs/ticket/VEIN-*.md | sed -E 's|.*/(VEIN-[0-9]+)-.*|\1|')
          set --
          for id in "${finished[@]}"; do set -- "$@" --ticket "$id"; done
          python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md \
            --results "$PWD/test-results/go.json" \
            --results "$PWD/src/web/test-results/vitest.json" \
            --results "$PWD/src/web/test-results/playwright.json" \
            --check "$@"

  release:
    # A release of every commit on main that passed, for the person who
    # deploys to download (src/deploy/README.md, Deploy).
    needs: check
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-24.04
    timeout-minutes: 20
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
          fetch-depth: 0 # git describe needs the tags
      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0
        with:
          go-version-file: src/server/go.mod
          cache-dependency-path: src/server/go.sum
      - uses: actions/setup-node@949feb2413d6458794dcd2491c4babbbce0c15c1 # v7.1.0
        with:
          node-version: '22'
          package-manager-cache: false
      - name: Build the release
        run: |
          corepack enable
          src/deploy/build-release.sh arm64
          src/deploy/build-release.sh amd64
      - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
        with:
          name: vein-release
          path: dist/vein-*.tar.gz*
          if-no-files-found: error
          retention-days: 90
```

- [ ] **Step 2: Document it**

Modify `.gitignore`:

```diff
diff --git a/.gitignore b/.gitignore
index 9d018c9..4ff3f98 100644
--- a/.gitignore
+++ b/.gitignore
@@ -1,2 +1,4 @@
 __pycache__/
 /dist/
+# CI and ac_coverage runs write test results here.
+/test-results/
```

Modify `README.md`:

```diff
diff --git a/README.md b/README.md
index 7de498a..60770fb 100644
--- a/README.md
+++ b/README.md
@@ -26,6 +26,7 @@ Target environment: Linux, macOS, or WSL.
 | `docs/ticket/` | One file per ticket, `VEIN-001` onward |
 | `docs/index.md` | The documentation protocol itself |
 | `src/` | Project source code; `src/deploy/README.md` says how it is checked, built and run |
+| `.github/workflows/` | CI: every check, on every push (`ci.yml`) |
 
 ## Capabilities layer
 
```

Modify `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 3301bb2..35d4051 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -81,7 +81,9 @@ restart.
 export and a static `vein-api` for Linux, stamped with `git describe`'s
 version, into `dist/vein-<version>-linux-<arch>.tar.gz`, with its SHA-256
 beside it. The archive holds `bin/vein-api`, `web/` (the export), `deploy/`
-(these scripts, the units and the templates) and `VERSION`.
+(these scripts, the units and the templates) and `VERSION`. CI builds both
+architectures for every commit on `main` that passes, as the artifact
+`vein-release`, kept 90 days.
 
 ## Install
 
@@ -124,3 +126,33 @@ back only to a release whose code runs on the migrated schema; when a
 release adds a migration, its ticket says whether the previous one still
 does.
 
+## CI
+
+`.github/workflows/ci.yml` runs on every push to any branch, in one job on
+`ubuntu-24.04`:
+
+1. PostgreSQL 17 from `src/server/compose.yaml` (`docker compose up -d --wait`),
+   and PostgreSQL 17's client programs from the PostgreSQL project's apt
+   repository, for the tests of the scripts here;
+2. `gofmt -l`, `go vet ./...` and `go test -race ./...`, with
+   `VEIN_TEST_REQUIRE_PG_TOOLS=1`, written as `go test -json` to
+   `test-results/go.json`, with the output of every failed test printed;
+3. `pnpm install --frozen-lockfile`, then `format:check`, `lint`,
+   `typecheck`, `test:json`, `build` and `check:api`;
+4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
+   `playwright install --with-deps`;
+5. `.claude/scripts/ac_coverage.py --check` over every ticket whose status
+   is `done`: an AC of a done ticket without a passing test, unless the
+   ticket defers it, fails the run.
+
+A second job builds the release (Release) for every commit on `main` that
+passes.
+
+The error-text guard (`TestEveryErrorCodeHasATextInBothLanguages`) stays a
+Go test that reads `src/web/src/i18n`; CI checks out the whole repository,
+so it runs there too (Plan 6, D2).
+
+Each action is pinned to a full commit SHA, with its version in a comment.
+To update one, look the new tag's commit up (`git ls-remote --tags
+https://github.com/actions/checkout`) and change both.
+
```

- [ ] **Step 3: Run each step's commands locally**

Run every step's command locally, in order, from the repository root, with
PostgreSQL running and your client programs' directory in `VEIN_PG_BIN`:

```sh
(cd src/server && test -z "$(gofmt -l .)" && go vet ./... && mkdir -p ../../test-results \
  && VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -json ./... > ../../test-results/go.json)
(cd src/web && pnpm install --frozen-lockfile && pnpm format:check && pnpm lint && pnpm typecheck \
  && pnpm test:json && pnpm build && pnpm check:api && pnpm test:e2e)
bash -c 'mapfile -t finished < <(grep -l "^status: done" docs/ticket/VEIN-*.md | sed -E "s|.*/(VEIN-[0-9]+)-.*|\1|")
  set --; for id in "${finished[@]}"; do set -- "$@" --ticket "$id"; done
  python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md \
    --results "$PWD/test-results/go.json" --results "$PWD/src/web/test-results/vitest.json" \
    --results "$PWD/src/web/test-results/playwright.json" --check "$@"'
actionlint .github/workflows/ci.yml   # if installed
```

Expected: every command exits 0, and the report ends `Check: PASS`.
**Unverified:** the workflow's first run on GitHub. After the push, open
the run under the repository's Actions tab: the `check` job must pass, and
on `main`, `release` must upload `vein-release`. If the apt repository
step fails on the runner image, it is that step to fix, not the tests.

- [ ] **Step 4: Commit**

From the repository root:

```sh
git add .github/workflows/ci.yml \
  .gitignore \
  README.md \
  src/deploy/README.md
git commit -m "<ticket> ci: run every check on every push"
```

---

### Task 7: Define the pilot's hosting in Bangkok (AC-62, AC-60 in part)

**Gated on open question 1:** written for AWS in `ap-southeast-7`. If the
user picks another provider or region, rewrite this task, Task 8 and Task
9 for it before they start; `TestAC62…` then pins that region instead.
Budget (open question 2) and retention (open question 5) are parameters
with defaults, so they do not hold the task up.

The stack that holds every store of an organisation's data, which can
only be made in Bangkok. AC-62, finished in the repository; applying it
is the human's (Task 9). AC-60 in part: the server moves off a failed
host, and the database keeps point-in-time recovery.

- **`aws/pilot.json`**, the stack `vein-pilot`:
  - the server: `t4g.small`, Amazon Linux 2023 arm64, an encrypted gp3
    disk, IMDSv2 only, a fixed address. It takes 80 and 443 from anywhere
    and nothing else; there is no SSH, Session Manager instead;
  - RDS PostgreSQL 17: `db.t4g.micro`, 20 GiB gp3, encrypted, not public,
    5432 from the server only, deletion protection and a final snapshot,
    with `DatabaseBackupDays` (7 to 35, default 14) of point-in-time
    recovery. Backups run at 01:00 and maintenance on Monday at 02:00,
    Bangkok time. RDS keeps the admin's password;
  - an S3 bucket for the dumps: encrypted, private, TLS only, versioned,
    expiring after `DumpRetentionDays` (default 35);
  - two generated passwords in Secrets Manager, for `vein_owner` and
    `vein_app`;
  - the server's role: Session Manager, putting objects in the bucket,
    reading the three passwords;
  - two alarms: `StatusCheckFailed_System` recovers the instance onto new
    hardware, and `StatusCheckFailed_Instance` reboots it.
- **The rule `OnlyInThailand`** asserts `AWS::Region` is `ap-southeast-7`.
  Every `aws` call in `deploy-stack.sh` and `upload-backup.sh` also names
  `--region ap-southeast-7`.
- **`TestAC62EveryStoreOfAnOrganisationsDataIsInThailand`** fails when:
  - the rule changes;
  - the stack or its scripts name any other region;
  - a resource is of a type not reviewed in `pilotTypes`;
  - a store of data is not encrypted;
  - anything sets replication or a source region;
  - the database is public;
  - the bucket's public-access block is not complete.
- **`upload-backup.sh`** is `VEIN_BACKUP_UPLOAD`: it copies one dump to
  `VEIN_BACKUP_BUCKET`, in the region. The release now carries `aws/`.

**Files:**
- Create: `src/deploy/aws/deploy-stack.sh`, `src/deploy/aws/pilot.json`, `src/deploy/aws/upload-backup.sh`
- Modify: `src/deploy/README.md`, `src/deploy/build-release.sh`, `src/deploy/owner.env.example`
- Test: `src/server/cmd/vein-api/hosting_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/hosting_test.go`:

```go
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// pilotRegion is the AWS region of the pilot's hosting: Asia Pacific
// (Thailand), in Bangkok (Plan 6, D4). Changing it is a decision, not an
// edit: AC-62 asks for the region nearest Thailand.
const pilotRegion = "ap-southeast-7"

// awsRegion matches an AWS region's name, such as us-east-1 or
// ap-southeast-7.
var awsRegion = regexp.MustCompile(`\b(?:af|ap|ca|cn|eu|il|me|mx|sa|us)(?:-gov|-iso[a-z]?)?-[a-z]+-[0-9]\b`)

// template is the part of a CloudFormation template these tests read.
type template struct {
	Parameters map[string]struct {
		MinValue *float64
	}
	Rules     map[string]struct{ Assertions []struct{ Assert any } }
	Resources map[string]struct {
		Type       string
		Properties map[string]any
	}
}

// readTemplate reads the CloudFormation template name in src/deploy/aws.
func readTemplate(t *testing.T, name string) (template, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, "aws", name))
	if err != nil {
		t.Fatal(err)
	}
	var tpl template
	if err := json.Unmarshal(raw, &tpl); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return tpl, string(raw)
}

// pilotTypes are the resource types the pilot's stack may hold, each
// reviewed for where it keeps data; true marks those that keep an
// organisation's data, which must be encrypted. A type not listed fails
// TestAC62EveryStoreOfAnOrganisationsDataIsInThailand until it is reviewed
// in.
var pilotTypes = map[string]bool{
	"AWS::RDS::DBInstance":        true, // the database, and its automated backups
	"AWS::S3::Bucket":             true, // the nightly dumps
	"AWS::EC2::Instance":          true, // its disk: the local dumps, the journal, the certificates
	"AWS::SecretsManager::Secret": false,
	"AWS::S3::BucketPolicy":       false,
	"AWS::RDS::DBSubnetGroup":     false,
	"AWS::EC2::SecurityGroup":     false,
	"AWS::EC2::EIP":               false,
	"AWS::EC2::EIPAssociation":    false,
	"AWS::IAM::Role":              false,
	"AWS::IAM::InstanceProfile":   false,
	"AWS::CloudWatch::Alarm":      false,
}

// AC-62: the stack that stores every organisation's data can only be made
// in Bangkok, its scripts name no other region, and nothing in it copies the
// data elsewhere.
func TestAC62EveryStoreOfAnOrganisationsDataIsInThailand(t *testing.T) {
	tpl, raw := readTemplate(t, "pilot.json")

	t.Run("AC-62/the stack refuses any region but Bangkok", func(t *testing.T) {
		want := map[string]any{"Fn::Equals": []any{map[string]any{"Ref": "AWS::Region"}, pilotRegion}}
		rule := tpl.Rules["OnlyInThailand"]
		if len(rule.Assertions) != 1 || !reflect.DeepEqual(rule.Assertions[0].Assert, want) {
			t.Errorf("rule OnlyInThailand = %+v, want the assertion %v", rule, want)
		}
	})

	t.Run("AC-62/no other region is named in the stack or the scripts that reach AWS", func(t *testing.T) {
		files := map[string]string{"pilot.json": raw}
		for _, name := range []string{"deploy-stack.sh", "upload-backup.sh"} {
			b, err := os.ReadFile(filepath.Join(deployDir, "aws", name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(b)
			for line := range strings.Lines(string(b)) {
				if strings.HasPrefix(strings.TrimSpace(line), "aws ") && !strings.Contains(line, "--region "+pilotRegion) {
					t.Errorf("%s: %q does not name --region %s", name, strings.TrimSpace(line), pilotRegion)
				}
			}
		}
		for name, text := range files {
			for _, r := range awsRegion.FindAllString(text, -1) {
				if r != pilotRegion {
					t.Errorf("%s names the region %s", name, r)
				}
			}
		}
	})

	t.Run("AC-62/every resource is of a reviewed type, and the data's stores are encrypted", func(t *testing.T) {
		for name, r := range tpl.Resources {
			holdsData, ok := pilotTypes[r.Type]
			if !ok {
				t.Errorf("%s is of type %s, which no one has reviewed for where it keeps data", name, r.Type)
				continue
			}
			if !holdsData {
				continue
			}
			switch r.Type {
			case "AWS::RDS::DBInstance":
				if r.Properties["StorageEncrypted"] != true {
					t.Errorf("%s is not encrypted", name)
				}
			case "AWS::S3::Bucket":
				if _, ok := r.Properties["BucketEncryption"]; !ok {
					t.Errorf("%s has no encryption", name)
				}
			case "AWS::EC2::Instance":
				disks, _ := r.Properties["BlockDeviceMappings"].([]any)
				for _, d := range disks {
					ebs, _ := d.(map[string]any)["Ebs"].(map[string]any)
					if ebs["Encrypted"] != true {
						t.Errorf("%s has a disk that is not encrypted", name)
					}
				}
				if len(disks) == 0 {
					t.Errorf("%s does not say its disk is encrypted", name)
				}
			}
		}
	})

	t.Run("AC-62/nothing copies the data out of the region or to the internet", func(t *testing.T) {
		for name, r := range tpl.Resources {
			for _, key := range []string{"ReplicationConfiguration", "SourceRegion", "SourceDBInstanceIdentifier", "ReplicaMode"} {
				if _, ok := r.Properties[key]; ok {
					t.Errorf("%s sets %s", name, key)
				}
			}
			if r.Type == "AWS::RDS::DBInstance" && r.Properties["PubliclyAccessible"] != false {
				t.Errorf("%s is reachable from the internet", name)
			}
			if r.Type == "AWS::S3::Bucket" {
				block, _ := r.Properties["PublicAccessBlockConfiguration"].(map[string]any)
				for _, k := range []string{"BlockPublicAcls", "BlockPublicPolicy", "IgnorePublicAcls", "RestrictPublicBuckets"} {
					if block[k] != true {
						t.Errorf("%s: %s is not true", name, k)
					}
				}
			}
		}
	})
}

// AC-60: AWS moves the server to healthy hardware when its host fails, and
// reboots it when its system stops answering; the database keeps at least a
// week of point-in-time recovery and cannot be deleted by accident.
func TestAC60TheHostingRecoversFromAFailedServer(t *testing.T) {
	tpl, _ := readTemplate(t, "pilot.json")
	actions := map[string]string{}
	for _, r := range tpl.Resources {
		if r.Type != "AWS::CloudWatch::Alarm" {
			continue
		}
		metric, _ := r.Properties["MetricName"].(string)
		list, _ := r.Properties["AlarmActions"].([]any)
		if len(list) == 1 {
			if sub, ok := list[0].(map[string]any)["Fn::Sub"].(string); ok {
				actions[metric] = sub
			}
		}
	}
	for metric, want := range map[string]string{
		"StatusCheckFailed_System":   "arn:aws:automate:${AWS::Region}:ec2:recover",
		"StatusCheckFailed_Instance": "arn:aws:automate:${AWS::Region}:ec2:reboot",
	} {
		if actions[metric] != want {
			t.Errorf("AC-60/the alarm on %s does %q, want %q", metric, actions[metric], want)
		}
	}
	db := tpl.Resources["Database"].Properties
	if db["DeletionProtection"] != true || !reflect.DeepEqual(db["BackupRetentionPeriod"], map[string]any{"Ref": "DatabaseBackupDays"}) {
		t.Errorf("AC-60/the database: DeletionProtection %v, BackupRetentionPeriod %v", db["DeletionProtection"], db["BackupRetentionPeriod"])
	}
	if p := tpl.Parameters["DatabaseBackupDays"]; p.MinValue == nil || *p.MinValue < 7 {
		t.Errorf("AC-60/DatabaseBackupDays may be under 7 days")
	}
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run 'TestAC62|TestAC60TheHosting'` fails: `../../../deploy/aws/pilot.json` does not exist.

- [ ] **Step 3: Implement**

Create `src/deploy/aws/deploy-stack.sh`:

```sh
#!/bin/sh
# (human) Creates or updates the pilot's stack, vein-pilot, from pilot.json,
# in ap-southeast-7 only (AC-62). Run with AWS credentials that may create
# its resources; pass the parameters as Key=Value:
#
#   src/deploy/aws/deploy-stack.sh VpcId=vpc-… ServerSubnetId=subnet-… \
#     DatabaseSubnetIds=subnet-…,subnet-…
#
# (Plan 6, Task 7.)
set -eu
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
	set -- --parameter-overrides "$@"
fi
aws cloudformation deploy --region ap-southeast-7 --stack-name vein-pilot \
	--template-file pilot.json --capabilities CAPABILITY_IAM "$@"
aws cloudformation describe-stacks --region ap-southeast-7 --stack-name vein-pilot \
	--query 'Stacks[0].Outputs' --output table
```

Create `src/deploy/aws/pilot.json`:

```json
{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Description": "Vein Stage 1 pilot in AWS Asia Pacific (Thailand), ap-southeast-7: one server, PostgreSQL 17, and an encrypted bucket for nightly dumps. Every store of an organisation's data is in this stack, in this region (AC-62). Plan 6, Task 7; apply with deploy-stack.sh.",
  "Parameters": {
    "VpcId": {
      "Type": "AWS::EC2::VPC::Id",
      "Description": "The VPC: the region's default VPC is enough for the pilot."
    },
    "ServerSubnetId": {
      "Type": "AWS::EC2::Subnet::Id",
      "Description": "A public subnet of the VPC, for the server."
    },
    "DatabaseSubnetIds": {
      "Type": "List<AWS::EC2::Subnet::Id>",
      "Description": "Two or more subnets of the VPC in different zones, for the database."
    },
    "ServerImageId": {
      "Type": "AWS::SSM::Parameter::Value<AWS::EC2::Image::Id>",
      "Default": "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64",
      "Description": "Amazon Linux 2023 for arm64."
    },
    "ServerInstanceType": {
      "Type": "String",
      "Default": "t4g.small",
      "Description": "The server: arm64, to match ServerImageId and the arm64 release."
    },
    "DatabaseInstanceClass": {
      "Type": "String",
      "Default": "db.t4g.micro"
    },
    "DatabaseEngineVersion": {
      "Type": "String",
      "Default": "17.10",
      "AllowedPattern": "^17\\.[0-9]+$",
      "Description": "PostgreSQL 17's minor version; aws rds describe-db-engine-versions --engine postgres --region ap-southeast-7 lists the region's. Minor upgrades then come automatically."
    },
    "DatabaseStorageGiB": {
      "Type": "Number",
      "Default": 20,
      "MinValue": 20,
      "MaxValue": 200
    },
    "DatabaseBackupDays": {
      "Type": "Number",
      "Default": 14,
      "MinValue": 7,
      "MaxValue": 35,
      "Description": "How many days of point-in-time recovery the database keeps (open question: backup retention)."
    },
    "DumpRetentionDays": {
      "Type": "Number",
      "Default": 35,
      "MinValue": 7,
      "MaxValue": 400,
      "Description": "How many days the bucket keeps each nightly dump (open question: backup retention)."
    }
  },
  "Rules": {
    "OnlyInThailand": {
      "Assertions": [
        {
          "Assert": {
            "Fn::Equals": [
              {
                "Ref": "AWS::Region"
              },
              "ap-southeast-7"
            ]
          },
          "AssertDescription": "AC-62: Vein's data is stored only in ap-southeast-7, Bangkok."
        }
      ]
    }
  },
  "Resources": {
    "ServerSecurityGroup": {
      "Type": "AWS::EC2::SecurityGroup",
      "Properties": {
        "GroupDescription": "vein-api: HTTPS, and HTTP for certificate challenges; no SSH (Session Manager instead)",
        "VpcId": {
          "Ref": "VpcId"
        },
        "SecurityGroupIngress": [
          {
            "IpProtocol": "tcp",
            "FromPort": 443,
            "ToPort": 443,
            "CidrIp": "0.0.0.0/0"
          },
          {
            "IpProtocol": "tcp",
            "FromPort": 443,
            "ToPort": 443,
            "CidrIpv6": "::/0"
          },
          {
            "IpProtocol": "tcp",
            "FromPort": 80,
            "ToPort": 80,
            "CidrIp": "0.0.0.0/0"
          },
          {
            "IpProtocol": "tcp",
            "FromPort": 80,
            "ToPort": 80,
            "CidrIpv6": "::/0"
          }
        ]
      }
    },
    "DatabaseSecurityGroup": {
      "Type": "AWS::EC2::SecurityGroup",
      "Properties": {
        "GroupDescription": "PostgreSQL, from the server only",
        "VpcId": {
          "Ref": "VpcId"
        },
        "SecurityGroupIngress": [
          {
            "IpProtocol": "tcp",
            "FromPort": 5432,
            "ToPort": 5432,
            "SourceSecurityGroupId": {
              "Fn::GetAtt": [
                "ServerSecurityGroup",
                "GroupId"
              ]
            }
          }
        ]
      }
    },
    "OwnerPassword": {
      "Type": "AWS::SecretsManager::Secret",
      "Properties": {
        "Description": "vein_owner's password, for /etc/vein/owner.pgpass",
        "GenerateSecretString": {
          "PasswordLength": 40,
          "ExcludePunctuation": true
        }
      }
    },
    "AppPassword": {
      "Type": "AWS::SecretsManager::Secret",
      "Properties": {
        "Description": "vein_app's password, for /etc/vein/app.pgpass",
        "GenerateSecretString": {
          "PasswordLength": 40,
          "ExcludePunctuation": true
        }
      }
    },
    "DumpBucket": {
      "Type": "AWS::S3::Bucket",
      "DeletionPolicy": "Retain",
      "UpdateReplacePolicy": "Retain",
      "Properties": {
        "BucketEncryption": {
          "ServerSideEncryptionConfiguration": [
            {
              "ServerSideEncryptionByDefault": {
                "SSEAlgorithm": "AES256"
              }
            }
          ]
        },
        "PublicAccessBlockConfiguration": {
          "BlockPublicAcls": true,
          "BlockPublicPolicy": true,
          "IgnorePublicAcls": true,
          "RestrictPublicBuckets": true
        },
        "OwnershipControls": {
          "Rules": [
            {
              "ObjectOwnership": "BucketOwnerEnforced"
            }
          ]
        },
        "VersioningConfiguration": {
          "Status": "Enabled"
        },
        "LifecycleConfiguration": {
          "Rules": [
            {
              "Id": "expire-dumps",
              "Status": "Enabled",
              "ExpirationInDays": {
                "Ref": "DumpRetentionDays"
              },
              "NoncurrentVersionExpiration": {
                "NoncurrentDays": 7
              }
            }
          ]
        }
      }
    },
    "DumpBucketPolicy": {
      "Type": "AWS::S3::BucketPolicy",
      "Properties": {
        "Bucket": {
          "Ref": "DumpBucket"
        },
        "PolicyDocument": {
          "Version": "2012-10-17",
          "Statement": [
            {
              "Sid": "TLSOnly",
              "Effect": "Deny",
              "Principal": "*",
              "Action": "s3:*",
              "Resource": [
                {
                  "Fn::GetAtt": [
                    "DumpBucket",
                    "Arn"
                  ]
                },
                {
                  "Fn::Sub": "${DumpBucket.Arn}/*"
                }
              ],
              "Condition": {
                "Bool": {
                  "aws:SecureTransport": "false"
                }
              }
            }
          ]
        }
      }
    },
    "DatabaseSubnetGroup": {
      "Type": "AWS::RDS::DBSubnetGroup",
      "Properties": {
        "DBSubnetGroupDescription": "Vein's database",
        "SubnetIds": {
          "Ref": "DatabaseSubnetIds"
        }
      }
    },
    "Database": {
      "Type": "AWS::RDS::DBInstance",
      "DeletionPolicy": "Snapshot",
      "UpdateReplacePolicy": "Snapshot",
      "Properties": {
        "Engine": "postgres",
        "EngineVersion": {
          "Ref": "DatabaseEngineVersion"
        },
        "DBInstanceClass": {
          "Ref": "DatabaseInstanceClass"
        },
        "AllocatedStorage": {
          "Ref": "DatabaseStorageGiB"
        },
        "StorageType": "gp3",
        "StorageEncrypted": true,
        "MasterUsername": "vein_admin",
        "ManageMasterUserPassword": true,
        "DBSubnetGroupName": {
          "Ref": "DatabaseSubnetGroup"
        },
        "VPCSecurityGroups": [
          {
            "Fn::GetAtt": [
              "DatabaseSecurityGroup",
              "GroupId"
            ]
          }
        ],
        "PubliclyAccessible": false,
        "MultiAZ": false,
        "BackupRetentionPeriod": {
          "Ref": "DatabaseBackupDays"
        },
        "PreferredBackupWindow": "18:00-18:30",
        "PreferredMaintenanceWindow": "sun:19:00-sun:19:30",
        "AutoMinorVersionUpgrade": true,
        "CopyTagsToSnapshot": true,
        "DeletionProtection": true
      }
    },
    "ServerRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "AssumeRolePolicyDocument": {
          "Version": "2012-10-17",
          "Statement": [
            {
              "Effect": "Allow",
              "Principal": {
                "Service": "ec2.amazonaws.com"
              },
              "Action": "sts:AssumeRole"
            }
          ]
        },
        "ManagedPolicyArns": [
          "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
        ],
        "Policies": [
          {
            "PolicyName": "vein-server",
            "PolicyDocument": {
              "Version": "2012-10-17",
              "Statement": [
                {
                  "Sid": "PutDumps",
                  "Effect": "Allow",
                  "Action": "s3:PutObject",
                  "Resource": {
                    "Fn::Sub": "${DumpBucket.Arn}/*"
                  }
                },
                {
                  "Sid": "ReadPasswords",
                  "Effect": "Allow",
                  "Action": "secretsmanager:GetSecretValue",
                  "Resource": [
                    {
                      "Ref": "OwnerPassword"
                    },
                    {
                      "Ref": "AppPassword"
                    },
                    {
                      "Fn::GetAtt": [
                        "Database",
                        "MasterUserSecret.SecretArn"
                      ]
                    }
                  ]
                }
              ]
            }
          }
        ]
      }
    },
    "ServerInstanceProfile": {
      "Type": "AWS::IAM::InstanceProfile",
      "Properties": {
        "Roles": [
          {
            "Ref": "ServerRole"
          }
        ]
      }
    },
    "Server": {
      "Type": "AWS::EC2::Instance",
      "Properties": {
        "ImageId": {
          "Ref": "ServerImageId"
        },
        "InstanceType": {
          "Ref": "ServerInstanceType"
        },
        "IamInstanceProfile": {
          "Ref": "ServerInstanceProfile"
        },
        "SubnetId": {
          "Ref": "ServerSubnetId"
        },
        "SecurityGroupIds": [
          {
            "Fn::GetAtt": [
              "ServerSecurityGroup",
              "GroupId"
            ]
          }
        ],
        "MetadataOptions": {
          "HttpTokens": "required"
        },
        "BlockDeviceMappings": [
          {
            "DeviceName": "/dev/xvda",
            "Ebs": {
              "VolumeSize": 20,
              "VolumeType": "gp3",
              "Encrypted": true,
              "DeleteOnTermination": true
            }
          }
        ],
        "Tags": [
          {
            "Key": "Name",
            "Value": "vein-pilot"
          }
        ]
      }
    },
    "ServerAddress": {
      "Type": "AWS::EC2::EIP",
      "Properties": {
        "Domain": "vpc"
      }
    },
    "ServerAddressAssociation": {
      "Type": "AWS::EC2::EIPAssociation",
      "Properties": {
        "AllocationId": {
          "Fn::GetAtt": [
            "ServerAddress",
            "AllocationId"
          ]
        },
        "InstanceId": {
          "Ref": "Server"
        }
      }
    },
    "ServerRecovery": {
      "Type": "AWS::CloudWatch::Alarm",
      "Properties": {
        "AlarmDescription": "AC-60: move the server to healthy hardware when AWS's own checks of its host fail",
        "Namespace": "AWS/EC2",
        "MetricName": "StatusCheckFailed_System",
        "Dimensions": [
          {
            "Name": "InstanceId",
            "Value": {
              "Ref": "Server"
            }
          }
        ],
        "Statistic": "Maximum",
        "Period": 60,
        "EvaluationPeriods": 2,
        "Threshold": 1,
        "ComparisonOperator": "GreaterThanOrEqualToThreshold",
        "AlarmActions": [
          {
            "Fn::Sub": "arn:aws:automate:${AWS::Region}:ec2:recover"
          }
        ]
      }
    },
    "ServerReboot": {
      "Type": "AWS::CloudWatch::Alarm",
      "Properties": {
        "AlarmDescription": "AC-60: reboot the server when its own operating system stops answering AWS's checks",
        "Namespace": "AWS/EC2",
        "MetricName": "StatusCheckFailed_Instance",
        "Dimensions": [
          {
            "Name": "InstanceId",
            "Value": {
              "Ref": "Server"
            }
          }
        ],
        "Statistic": "Maximum",
        "Period": 60,
        "EvaluationPeriods": 3,
        "Threshold": 1,
        "ComparisonOperator": "GreaterThanOrEqualToThreshold",
        "AlarmActions": [
          {
            "Fn::Sub": "arn:aws:automate:${AWS::Region}:ec2:reboot"
          }
        ]
      }
    }
  },
  "Outputs": {
    "ServerAddress": {
      "Description": "Point *.<base domain> here (an A record)",
      "Value": {
        "Ref": "ServerAddress"
      }
    },
    "ServerInstanceId": {
      "Description": "For Session Manager: aws ssm start-session --target <id>",
      "Value": {
        "Ref": "Server"
      }
    },
    "DatabaseHost": {
      "Value": {
        "Fn::GetAtt": [
          "Database",
          "Endpoint.Address"
        ]
      }
    },
    "DatabaseAdminSecret": {
      "Description": "vein_admin's password, kept by RDS; for running sql/roles.sql",
      "Value": {
        "Fn::GetAtt": [
          "Database",
          "MasterUserSecret.SecretArn"
        ]
      }
    },
    "OwnerPasswordSecret": {
      "Value": {
        "Ref": "OwnerPassword"
      }
    },
    "AppPasswordSecret": {
      "Value": {
        "Ref": "AppPassword"
      }
    },
    "DumpBucket": {
      "Description": "VEIN_BACKUP_BUCKET for upload-backup.sh",
      "Value": {
        "Ref": "DumpBucket"
      }
    }
  }
}
```

Create `src/deploy/aws/upload-backup.sh`:

```sh
#!/bin/sh
# Copies one dump to the pilot's dump bucket, in ap-southeast-7 only
# (AC-62): set VEIN_BACKUP_UPLOAD to this script, and VEIN_BACKUP_BUCKET to
# the stack's DumpBucket output, in /etc/vein/owner.env. The server's role
# may put objects there and nothing else; the bucket expires them. (Plan 6,
# Task 7.)
#
# Usage: upload-backup.sh DUMP
set -eu
if [ $# -ne 1 ]; then
	echo "usage: upload-backup.sh DUMP" >&2
	exit 2
fi
: "${VEIN_BACKUP_BUCKET:?VEIN_BACKUP_BUCKET is required}"
aws s3 cp --region ap-southeast-7 --only-show-errors "$1" "s3://$VEIN_BACKUP_BUCKET/$(basename "$1")"
```

Make the scripts executable:

```sh
chmod +x src/deploy/aws/deploy-stack.sh src/deploy/aws/upload-backup.sh
```

Modify `src/deploy/README.md`:

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index 35d4051..d17dd3e 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -156,3 +156,47 @@ Each action is pinned to a full commit SHA, with its version in a comment.
 To update one, look the new tag's commit up (`git ls-remote --tags
 https://github.com/actions/checkout`) and change both.
 
+## Hosting
+
+The pilot runs in **AWS Asia Pacific (Thailand), `ap-southeast-7`, in
+Bangkok** (AC-62; Plan 6, D4). `aws/pilot.json` is the CloudFormation stack
+`vein-pilot`, the only place an organisation's data is stored:
+
+| Resource | Holds | Kept |
+|---|---|---|
+| `Database`: RDS for PostgreSQL 17, `db.t4g.micro`, 20 GiB gp3, encrypted, not public | every organisation's data | point-in-time recovery for `DatabaseBackupDays` (default 14); a final snapshot if the stack is deleted; deletion protection on |
+| `DumpBucket`: S3, encrypted, private, TLS only, versioned | the nightly dumps from `upload-backup.sh` | `DumpRetentionDays` (default 35) |
+| `Server`: EC2 `t4g.small`, Amazon Linux 2023 arm64, encrypted disk, a fixed address | vein-api, the last 7 dumps, the journal, the certificates | while it runs |
+| `OwnerPassword`, `AppPassword`: Secrets Manager | the two roles' passwords; RDS keeps `vein_admin`'s itself | while the stack lives |
+
+The stack's rule refuses any other region, and
+`TestAC62EveryStoreOfAnOrganisationsDataIsInThailand` fails on a script
+that names another region, a resource type no one has reviewed, an
+unencrypted store, or a copy out of the region. Nothing in it replicates
+across regions. The server takes 80 and 443 from anywhere and nothing
+else: there is no SSH; reach it with Session Manager. The database takes
+5432 from the server only. Two alarms move the server to healthy hardware
+when its host fails and reboot it when its system stops answering (AC-60).
+
+**(human)** With credentials for the pilot's AWS account, from a machine
+with the AWS CLI v2:
+
+```sh
+aws ec2 describe-subnets --region ap-southeast-7 \
+  --query 'Subnets[].[VpcId,SubnetId,AvailabilityZone,DefaultForAz]' --output table
+src/deploy/aws/deploy-stack.sh VpcId=vpc-… ServerSubnetId=subnet-… \
+  DatabaseSubnetIds=subnet-…,subnet-…
+```
+
+The outputs give the server's address, its instance ID, the database host,
+the three secrets and the bucket. Then, in a Session Manager shell on the
+server (`aws ssm start-session --region ap-southeast-7 --target <id>`):
+
+1. `sudo dnf install -y postgresql17` for psql and pg_dump, and fetch the
+   RDS CA bundle for `ap-southeast-7` to `/etc/vein/database-ca.pem`;
+2. read the three passwords with
+   `aws secretsmanager get-secret-value --region ap-southeast-7 --secret-id <arn>`;
+3. run `sql/roles.sql` as `vein_admin` (Database roles);
+4. install the release (Install), with `VEIN_BACKUP_UPLOAD` and
+   `VEIN_BACKUP_BUCKET` set in `owner.env`.
+
````

Modify `src/deploy/build-release.sh`:

```diff
diff --git a/src/deploy/build-release.sh b/src/deploy/build-release.sh
index de94d79..b6b9f46 100755
--- a/src/deploy/build-release.sh
+++ b/src/deploy/build-release.sh
@@ -30,7 +30,7 @@ cp -R "$root/src/web/out" "$stage/web"
 
 cp "$root/src/deploy/backup.sh" "$root/src/deploy/restore.sh" "$root/src/deploy/install.sh" \
 	"$root/src/deploy/vein.env.example" "$root/src/deploy/owner.env.example" "$root/src/deploy/README.md" "$stage/deploy/"
-cp -R "$root/src/deploy/sql" "$root/src/deploy/systemd" "$stage/deploy/"
+cp -R "$root/src/deploy/sql" "$root/src/deploy/systemd" "$root/src/deploy/aws" "$stage/deploy/"
 echo "$version" > "$stage/VERSION"
 
 tar -C "$root/dist" -czf "$stage.tar.gz" "$name"
```

Modify `src/deploy/owner.env.example`:

```diff
diff --git a/src/deploy/owner.env.example b/src/deploy/owner.env.example
index 7d55006..7de37a3 100644
--- a/src/deploy/owner.env.example
+++ b/src/deploy/owner.env.example
@@ -11,3 +11,5 @@ VEIN_BACKUP_KEEP=7
 # such as /opt/vein/current/deploy/aws/upload-backup.sh; unset keeps the
 # dumps on this server only.
 #VEIN_BACKUP_UPLOAD=
+# The bucket upload-backup.sh copies to: the vein-pilot stack's DumpBucket.
+#VEIN_BACKUP_BUCKET=
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api
shellcheck -s sh ../deploy/aws/*.sh   # if installed
cfn-lint --regions ap-southeast-7 -- ../deploy/aws/pilot.json   # if installed
```

Expected: every command exits 0. **Unverified, (human) in Task 9:**
creating the stack. The `OnlyInThailand` rule, `t4g` and RDS PostgreSQL
`17.10` in `ap-southeast-7` are first checked when it is created; if
`17.10` is not offered there, pass `DatabaseEngineVersion` with a version
that `aws rds describe-db-engine-versions --engine postgres --region
ap-southeast-7` lists.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/deploy/aws/deploy-stack.sh \
  src/deploy/aws/pilot.json \
  src/deploy/aws/upload-backup.sh \
  src/deploy/build-release.sh \
  src/deploy/owner.env.example \
  src/server/cmd/vein-api/hosting_test.go
git commit -m "<ticket> feat: define the pilot's hosting in Bangkok"
```

---

### Task 8: Watch the pilot from outside and report its monthly availability (AC-60, AC-62)

**Gated on open question 1**, as Task 7. The alert address (open question
4) and the budget (open question 2) are parameters, so they do not hold
the task up.

AC-60 is a monthly figure, so the pilot needs an outside measurement and
a sum. This task finishes AC-60 in the repository (D14). For AC-62 it
proves that the one stack outside Bangkok holds no organisation's data.

- **`aws/monitor.json`**, the stack `vein-pilot-monitor`, in `us-east-1`,
  where Route 53 publishes its health checks' metrics:
  - a Route 53 HTTPS health check of `https://<PilotHost>/healthz`, every
    30 seconds, unhealthy after 3 failures;
  - a CloudWatch alarm on `HealthCheckStatus` below 1 for 2 minutes, with
    missing data counted as down, emailing an SNS topic on alarm and on
    recovery;
  - the email subscription for `AlertEmail`;
  - an AWS Budget of `MonthlyBudgetUSD` (default 60), emailing at 80%
    spent and at 100% forecast.

  Its rule asserts `us-east-1`.
- **`availability.sh YYYY-MM HEALTH_CHECK_ID`** reads the month's hourly
  averages of `HealthCheckStatus`, from midnight Bangkok time on the 1st
  to the next month's.
  - It divides their sum by the month's hours, so an hour not measured
    counts as down.
  - It prints `2026-11: 99.92% available over 720 hours (720 measured);
    target 99.50%`, and exits 1 under the target.
  - A failed read fails the script; it is never reported as 0%.
  - It needs only `sh`, `awk` and the AWS CLI, so it runs on macOS too.
- **The tests:**
  - the health check's and alarm's exact settings;
  - the monitor's resource types against a reviewed list;
  - `availability.sh` with a stand-in `aws` first on `PATH`, which records
    its arguments and prints fixed averages: November, a short February, a
    leap February, December into January, a month with no data, malformed
    months, and a failing `aws`.

**Files:**
- Create: `src/deploy/aws/availability.sh`, `src/deploy/aws/deploy-monitor.sh`, `src/deploy/aws/monitor.json`
- Modify: `src/deploy/README.md`
- Test: `src/server/cmd/vein-api/monitor_test.go`

- [ ] **Step 1: Write the failing tests**

Create `src/server/cmd/vein-api/monitor_test.go`:

```go
package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// monitorTypes are the resource types the monitoring stack may hold, which
// is outside Thailand: none of them keeps an organisation's data.
var monitorTypes = []string{"AWS::Route53::HealthCheck", "AWS::CloudWatch::Alarm", "AWS::SNS::Topic",
	"AWS::SNS::Subscription", "AWS::Budgets::Budget"}

// AC-60: Vein is watched from outside its region, by its own /healthz over
// HTTPS, and whoever runs it is emailed within minutes of it failing.
func TestAC60TheServiceIsWatchedFromOutside(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	check := tpl.Resources["PilotHealthCheck"]
	t.Run("AC-60/the health check opens https://<pilot>/healthz every 30 seconds", func(t *testing.T) {
		cfg, _ := check.Properties["HealthCheckConfig"].(map[string]any)
		want := map[string]any{"Type": "HTTPS", "FullyQualifiedDomainName": map[string]any{"Ref": "PilotHost"},
			"Port": float64(443), "ResourcePath": "/healthz", "EnableSNI": true, "RequestInterval": float64(30),
			"FailureThreshold": float64(3)}
		if check.Type != "AWS::Route53::HealthCheck" || !reflect.DeepEqual(cfg, want) {
			t.Errorf("PilotHealthCheck = %s %v, want %v", check.Type, cfg, want)
		}
	})
	t.Run("AC-60/two failed minutes, or none measured, email the alert address", func(t *testing.T) {
		p := tpl.Resources["PilotDown"].Properties
		topic := []any{map[string]any{"Ref": "Alerts"}}
		if p["MetricName"] != "HealthCheckStatus" ||
			!reflect.DeepEqual(p["Dimensions"], []any{map[string]any{"Name": "HealthCheckId", "Value": map[string]any{"Ref": "PilotHealthCheck"}}}) ||
			p["ComparisonOperator"] != "LessThanThreshold" || p["Threshold"] != float64(1) ||
			p["Period"] != float64(60) || p["EvaluationPeriods"] != float64(2) || p["TreatMissingData"] != "breaching" ||
			!reflect.DeepEqual(p["AlarmActions"], topic) || !reflect.DeepEqual(p["OKActions"], topic) {
			t.Errorf("PilotDown = %v", p)
		}
		sub := tpl.Resources["AlertEmailSubscription"].Properties
		if sub["Protocol"] != "email" || !reflect.DeepEqual(sub["TopicArn"], map[string]any{"Ref": "Alerts"}) {
			t.Errorf("AlertEmailSubscription = %v", sub)
		}
	})
}

// AC-62: the one stack outside Thailand, the monitor, holds only a health
// check, its alarm and the budget; no organisation's data.
func TestAC62TheMonitorOutsideThailandHoldsNoOrganisationsData(t *testing.T) {
	tpl, _ := readTemplate(t, "monitor.json")
	for name, r := range tpl.Resources {
		if !slices.Contains(monitorTypes, r.Type) {
			t.Errorf("AC-62/the monitor holds %s, of type %s, which is not reviewed as holding no data", name, r.Type)
		}
	}
	want := map[string]any{"Fn::Equals": []any{map[string]any{"Ref": "AWS::Region"}, "us-east-1"}}
	if rule := tpl.Rules["OnlyInUSEast1"]; len(rule.Assertions) != 1 || !reflect.DeepEqual(rule.Assertions[0].Assert, want) {
		t.Errorf("AC-62/rule OnlyInUSEast1 = %+v", rule)
	}
}

// fakeAWS puts a program named aws first on PATH that writes its arguments,
// one a line, to the file it returns, and prints out.
func fakeAWS(t *testing.T, out string) (args string) {
	t.Helper()
	dir := t.TempDir()
	args = filepath.Join(dir, "args")
	if err := os.WriteFile(filepath.Join(dir, "out"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + args + "\ncat " + filepath.Join(dir, "out") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return args
}

// averages returns n hourly averages of 1, then the extra ones, as aws
// prints them with --output text: tab-separated on one line.
func averages(n int, extra ...string) string {
	values := make([]string, 0, n+len(extra))
	for range n {
		values = append(values, "1.0")
	}
	return strings.Join(append(values, extra...), "\t") + "\n"
}

// AC-60: the month's availability is the health check's hourly averages
// over the month in Bangkok, with an hour not measured counted as down,
// against the target of 99.5%.
func TestAC60TheMonthlyAvailabilityIsMeasured(t *testing.T) {
	script := filepath.Join(deployDir, "aws", "availability.sh")
	for _, tc := range []struct {
		name, month, out, want string
		met                    bool
		start, end             string
	}{
		{"a November of 720 hours with one hour 40% up", "2026-11", averages(719, "0.4"),
			"2026-11: 99.92% available over 720 hours (720 measured); target 99.50%", true,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
		{"a February with four hours not measured", "2027-02", averages(668),
			"2027-02: 99.40% available over 672 hours (668 measured); target 99.50%", false,
			"2027-02-01T00:00:00+07:00", "2027-03-01T00:00:00+07:00"},
		{"a leap February", "2028-02", averages(696),
			"2028-02: 100.00% available over 696 hours (696 measured); target 99.50%", true,
			"2028-02-01T00:00:00+07:00", "2028-03-01T00:00:00+07:00"},
		{"a December, which ends in January", "2026-12", averages(741),
			"2026-12: 99.60% available over 744 hours (741 measured); target 99.50%", true,
			"2026-12-01T00:00:00+07:00", "2027-01-01T00:00:00+07:00"},
		{"a month with nothing measured", "2026-11", "\n",
			"2026-11: 0.00% available over 720 hours (0 measured); target 99.50%", false,
			"2026-11-01T00:00:00+07:00", "2026-12-01T00:00:00+07:00"},
	} {
		t.Run("AC-60/"+tc.name, func(t *testing.T) {
			args := fakeAWS(t, tc.out)
			out, err := exec.Command(script, tc.month, "hc-1234").Output()
			var exit *exec.ExitError
			switch {
			case tc.met && err != nil, !tc.met && (!errors.As(err, &exit) || exit.ExitCode() != 1):
				t.Errorf("availability.sh %s = %v, want the target met: %v", tc.month, err, tc.met)
			}
			if got := strings.TrimSpace(string(out)); got != tc.want {
				t.Errorf("availability.sh %s printed %q, want %q", tc.month, got, tc.want)
			}
			raw, err := os.ReadFile(args)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(strings.Fields(string(raw)), " ")
			want := "cloudwatch get-metric-statistics --region us-east-1 --namespace AWS/Route53 --metric-name HealthCheckStatus " +
				"--dimensions Name=HealthCheckId,Value=hc-1234 --start-time " + tc.start + " --end-time " + tc.end +
				" --period 3600 --statistics Average --query Datapoints[].Average --output text"
			if got != want {
				t.Errorf("aws was run as\n%s\nwant\n%s", got, want)
			}
		})
	}
	t.Run("AC-60/a malformed month is refused", func(t *testing.T) {
		fakeAWS(t, "")
		for _, month := range []string{"2026-13", "2026-00", "2026-1", "November"} {
			err := exec.Command(script, month, "hc-1234").Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Errorf("availability.sh %s = %v, want exit 2", month, err)
			}
		}
	})
	t.Run("AC-60/a failed read is reported as a failure, not as 0%", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "aws"), []byte("#!/bin/sh\necho 'expired token' >&2\nexit 255\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := exec.Command(script, "2026-11", "hc-1234").Output()
		if err == nil || strings.Contains(string(out), "available") {
			t.Errorf("availability.sh with a failing aws = %v, %q; want a failure and no figure", err, out)
		}
	})
}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run 'TestAC60TheService|TestAC60TheMonthly|TestAC62TheMonitor'` fails: `../../../deploy/aws/monitor.json` and `availability.sh` do not exist.

- [ ] **Step 3: Implement**

Create `src/deploy/aws/availability.sh`:

```sh
#!/bin/sh
# Reports Vein's availability over one month, Bangkok time, from the
# health check's hourly averages (AC-60: at least 99.5% a month). An hour
# with no measurement counts as down. It exits 1 under the target. Run it
# after the month has ended, with credentials that may read CloudWatch.
# (Plan 6, Task 8.)
#
# Usage: availability.sh YYYY-MM HEALTH_CHECK_ID
#   HEALTH_CHECK_ID is the vein-pilot-monitor stack's HealthCheckId output.
set -eu

usage() {
	echo "usage: availability.sh YYYY-MM HEALTH_CHECK_ID" >&2
	exit 2
}
[ $# -eq 2 ] || usage
case $1 in
[0-9][0-9][0-9][0-9]-[0-9][0-9]) ;;
*) usage ;;
esac
year=${1%-*}
month=${1#*-}
month=${month#0}
[ "$month" -ge 1 ] && [ "$month" -le 12 ] || usage

case $month in
4 | 6 | 9 | 11) days=30 ;;
2)
	if [ $((year % 4)) -eq 0 ] && { [ $((year % 100)) -ne 0 ] || [ $((year % 400)) -eq 0 ]; }; then
		days=29
	else
		days=28
	fi
	;;
*) days=31 ;;
esac
if [ "$month" -eq 12 ]; then
	next=$(printf '%04d-01' $((year + 1)))
else
	next=$(printf '%04d-%02d' "$year" $((month + 1)))
fi

# Read first, so a failed read stops here instead of reading as 0%.
averages=$(aws cloudwatch get-metric-statistics --region us-east-1 --namespace AWS/Route53 \
	--metric-name HealthCheckStatus --dimensions "Name=HealthCheckId,Value=$2" \
	--start-time "$1-01T00:00:00+07:00" --end-time "$next-01T00:00:00+07:00" \
	--period 3600 --statistics Average --query 'Datapoints[].Average' --output text)
printf '%s\n' "$averages" | awk -v month="$1" -v hours=$((days * 24)) '
	{
		for (i = 1; i <= NF; i++) {
			if ($i ~ /^[0-9.]+$/) { sum += $i; n++ }
		}
	}
	END {
		pct = 100 * sum / hours
		printf "%s: %.2f%% available over %d hours (%d measured); target 99.50%%\n", month, pct, hours, n
		exit (pct >= 99.5 ? 0 : 1)
	}'
```

Create `src/deploy/aws/deploy-monitor.sh`:

```sh
#!/bin/sh
# (human) Creates or updates the pilot's monitoring stack,
# vein-pilot-monitor, from monitor.json, in us-east-1, where Route 53's
# health-check metrics are. It holds no organisation's data (AC-62). Pass
# the parameters as Key=Value:
#
#   src/deploy/aws/deploy-monitor.sh PilotHost=wattana.vein.example \
#     AlertEmail=ops@vein.example MonthlyBudgetUSD=60
#
# Then confirm the subscription from the email AWS sends. (Plan 6, Task 8.)
set -eu
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
	set -- --parameter-overrides "$@"
fi
aws cloudformation deploy --region us-east-1 --stack-name vein-pilot-monitor \
	--template-file monitor.json "$@"
aws cloudformation describe-stacks --region us-east-1 --stack-name vein-pilot-monitor \
	--query 'Stacks[0].Outputs' --output table
```

Create `src/deploy/aws/monitor.json`:

```json
{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Description": "Vein pilot monitoring: a Route 53 health check of /healthz from outside AWS's Bangkok region, an alarm that emails when it fails, and the monthly cost budget. Route 53 publishes health-check metrics only in us-east-1, so this stack lives there; it holds no organisation's data (AC-62). Plan 6, Task 8; apply with deploy-monitor.sh.",
  "Parameters": {
    "PilotHost": {
      "Type": "String",
      "AllowedPattern": "^[a-z0-9-]+(\\.[a-z0-9-]+)+$",
      "Description": "The pilot hospital's address, <slug>.<base domain>."
    },
    "AlertEmail": {
      "Type": "String",
      "AllowedPattern": "^[^@\\s]+@[^@\\s]+$",
      "Description": "Who is told when Vein is down or the budget is spent (open question: who holds the credentials)."
    },
    "MonthlyBudgetUSD": {
      "Type": "Number",
      "Default": 60,
      "MinValue": 1,
      "Description": "The pilot's monthly AWS budget in US dollars (open question: budget)."
    }
  },
  "Rules": {
    "OnlyInUSEast1": {
      "Assertions": [
        {
          "Assert": {
            "Fn::Equals": [
              {
                "Ref": "AWS::Region"
              },
              "us-east-1"
            ]
          },
          "AssertDescription": "Route 53 health-check metrics, and alarms on them, exist only in us-east-1."
        }
      ]
    }
  },
  "Resources": {
    "Alerts": {
      "Type": "AWS::SNS::Topic",
      "Properties": {
        "DisplayName": "Vein pilot"
      }
    },
    "AlertEmailSubscription": {
      "Type": "AWS::SNS::Subscription",
      "Properties": {
        "TopicArn": {
          "Ref": "Alerts"
        },
        "Protocol": "email",
        "Endpoint": {
          "Ref": "AlertEmail"
        }
      }
    },
    "PilotHealthCheck": {
      "Type": "AWS::Route53::HealthCheck",
      "Properties": {
        "HealthCheckConfig": {
          "Type": "HTTPS",
          "FullyQualifiedDomainName": {
            "Ref": "PilotHost"
          },
          "Port": 443,
          "ResourcePath": "/healthz",
          "EnableSNI": true,
          "RequestInterval": 30,
          "FailureThreshold": 3
        },
        "HealthCheckTags": [
          {
            "Key": "Name",
            "Value": "vein-pilot"
          }
        ]
      }
    },
    "PilotDown": {
      "Type": "AWS::CloudWatch::Alarm",
      "Properties": {
        "AlarmDescription": "AC-60: Vein's /healthz has failed from outside for 2 minutes",
        "Namespace": "AWS/Route53",
        "MetricName": "HealthCheckStatus",
        "Dimensions": [
          {
            "Name": "HealthCheckId",
            "Value": {
              "Ref": "PilotHealthCheck"
            }
          }
        ],
        "Statistic": "Minimum",
        "Period": 60,
        "EvaluationPeriods": 2,
        "Threshold": 1,
        "ComparisonOperator": "LessThanThreshold",
        "TreatMissingData": "breaching",
        "AlarmActions": [
          {
            "Ref": "Alerts"
          }
        ],
        "OKActions": [
          {
            "Ref": "Alerts"
          }
        ]
      }
    },
    "MonthlyBudget": {
      "Type": "AWS::Budgets::Budget",
      "Properties": {
        "Budget": {
          "BudgetName": "vein-pilot",
          "BudgetType": "COST",
          "TimeUnit": "MONTHLY",
          "BudgetLimit": {
            "Amount": {
              "Ref": "MonthlyBudgetUSD"
            },
            "Unit": "USD"
          }
        },
        "NotificationsWithSubscribers": [
          {
            "Notification": {
              "NotificationType": "ACTUAL",
              "ComparisonOperator": "GREATER_THAN",
              "Threshold": 80,
              "ThresholdType": "PERCENTAGE"
            },
            "Subscribers": [
              {
                "SubscriptionType": "EMAIL",
                "Address": {
                  "Ref": "AlertEmail"
                }
              }
            ]
          },
          {
            "Notification": {
              "NotificationType": "FORECASTED",
              "ComparisonOperator": "GREATER_THAN",
              "Threshold": 100,
              "ThresholdType": "PERCENTAGE"
            },
            "Subscribers": [
              {
                "SubscriptionType": "EMAIL",
                "Address": {
                  "Ref": "AlertEmail"
                }
              }
            ]
          }
        ]
      }
    }
  },
  "Outputs": {
    "HealthCheckId": {
      "Description": "For availability.sh",
      "Value": {
        "Ref": "PilotHealthCheck"
      }
    }
  }
}
```

Make the scripts executable:

```sh
chmod +x src/deploy/aws/availability.sh src/deploy/aws/deploy-monitor.sh
```

Modify `src/deploy/README.md`:

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index d17dd3e..d8bf8d0 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -200,3 +200,44 @@ server (`aws ssm start-session --region ap-southeast-7 --target <id>`):
 4. install the release (Install), with `VEIN_BACKUP_UPLOAD` and
    `VEIN_BACKUP_BUCKET` set in `owner.env`.
 
+## Monitoring
+
+AC-60 asks for 99.5% a month: at most 3 hours 36 minutes down in a
+30-day month, 3 hours 43 minutes in a 31-day one.
+
+`aws/monitor.json` is the stack `vein-pilot-monitor`, in `us-east-1`,
+because Route 53 publishes its health checks' metrics only there. It holds
+no organisation's data: a health check, an alarm, an email topic and the
+budget (`TestAC62TheMonitorOutsideThailandHoldsNoOrganisationsData`).
+
+- **The health check** opens `https://<pilot host>/healthz` every 30
+  seconds from Route 53's checkers around the world; `/healthz` answers
+  503 when vein-api cannot reach the database, so a database outage counts
+  as down too.
+- **The alarm** emails `AlertEmail` when the check has failed for 2
+  minutes, or reports nothing, and again when it recovers.
+- **The budget** emails `AlertEmail` when the month's AWS cost passes 80%
+  of `MonthlyBudgetUSD`, or is forecast to pass it.
+
+**(human)** Once the pilot's address answers over HTTPS:
+
+```sh
+src/deploy/aws/deploy-monitor.sh PilotHost=<slug>.<base domain> \
+  AlertEmail=<operations email> MonthlyBudgetUSD=<budget>
+```
+
+and confirm the subscription from the email AWS sends.
+
+**(human)** After each month, Bangkok time, record the month's
+availability:
+
+```sh
+src/deploy/aws/availability.sh 2026-11 <HealthCheckId output>
+```
+
+It prints, for example, `2026-11: 99.92% available over 720 hours (720
+measured); target 99.50%`, from the check's hourly averages, counts an
+hour with no measurement as down, and exits 1 under the target. Add the
+line, with any outage and its cause, to a new file
+`docs/raw/<YYYY-MM>-pilot-availability.md`.
+
````

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test ./cmd/vein-api
shellcheck -s sh ../deploy/aws/*.sh   # if installed
cfn-lint --regions us-east-1 -- ../deploy/aws/monitor.json   # if installed
```

Expected: every command exits 0. **Unverified, (human) in Task 9:**
creating the stack, and `availability.sh` against CloudWatch itself.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/deploy/aws/availability.sh \
  src/deploy/aws/deploy-monitor.sh \
  src/deploy/aws/monitor.json \
  src/server/cmd/vein-api/monitor_test.go
git commit -m "<ticket> feat: watch the pilot from outside and report its monthly availability"
```

---

### Task 9: Write the pilot's go-live runbook (AC-60, AC-62)

**Gated on open question 1** for its AWS steps. Writing it needs no other
answer. Running it, the go-live itself, needs the answers to open
questions 1 to 5; it is the human's, and no agent runs any of its steps.

The human steps, in order, with what to record. With it the repository
holds everything AC-60 and AC-62 need. Applying it is the human's: the
region evidence goes into the go-live record, and each month's
availability into its own file (D14).

- **Go live**, ten steps, each **(human)**:
  1. the account and region;
  2. the stack, with region evidence for AC-62;
  3. DNS;
  4. the server: client programs, CA bundle, roles and release, first with
     Let's Encrypt's staging directory;
  5. the pilot organisation;
  6. the switch to real certificates;
  7. the first live LINE link (VEIN-024's carry-over);
  8. the first backup and restore drill, timed;
  9. the monitor, and a deliberate 3-minute outage to see the alarm;
  10. the hand-over to the ward.
- **Every month:** the availability figure, a restore drill and the
  security updates.
- **When it goes wrong:** a stopped process, a failed host, a lost
  database, a bad release.
- **Records** go in new files under `docs/raw/`, which is add-only:
  `<YYYY-MM-DD>-pilot-go-live.md` and `<YYYY-MM>-pilot-availability.md`.
- **`TestTheRunbookNamesOnlyFilesThatExist`** fails when the runbook names
  a script, template, unit or SQL file that `src/deploy` does not hold, so
  a rename cannot leave a step pointing at nothing.

**Files:**
- Modify: `src/deploy/README.md`
- Test: `src/server/cmd/vein-api/deploy_test.go`

- [ ] **Step 1: Write the failing tests**

Modify `src/server/cmd/vein-api/deploy_test.go`:

```diff
diff --git a/src/server/cmd/vein-api/deploy_test.go b/src/server/cmd/vein-api/deploy_test.go
index fd4220c..33b2923 100644
--- a/src/server/cmd/vein-api/deploy_test.go
+++ b/src/server/cmd/vein-api/deploy_test.go
@@ -5,6 +5,7 @@ import (
 	"net/url"
 	"os"
 	"path/filepath"
+	"regexp"
 	"slices"
 	"strconv"
 	"strings"
@@ -227,3 +228,39 @@ func TestAC60TheShippedSettingsStartTheServer(t *testing.T) {
 		}
 	})
 }
+
+// runbookFile matches a file of src/deploy the runbook names in backticks:
+// a script, a template, a unit or a SQL file, with or without its folder.
+var runbookFile = regexp.MustCompile("`(?:src/deploy/)?((?:aws/|sql/|systemd/)?[a-z-]+\\.(?:sh|json|sql|service|timer|example))`")
+
+// The runbook in src/deploy/README.md names only files that exist, so a
+// renamed script cannot leave a step pointing at nothing.
+func TestTheRunbookNamesOnlyFilesThatExist(t *testing.T) {
+	raw, err := os.ReadFile(filepath.Join(deployDir, "README.md"))
+	if err != nil {
+		t.Fatal(err)
+	}
+	names := runbookFile.FindAllStringSubmatch(string(raw), -1)
+	if len(names) < 15 {
+		t.Fatalf("found %d file names in the runbook; the pattern no longer matches how it names them", len(names))
+	}
+	for _, m := range names {
+		name := m[1]
+		if !strings.Contains(name, "/") {
+			// A bare name is in src/deploy itself or one of its folders.
+			found := false
+			for _, dir := range []string{"", "aws", "sql", "systemd"} {
+				if _, err := os.Stat(filepath.Join(deployDir, dir, name)); err == nil {
+					found = true
+				}
+			}
+			if !found {
+				t.Errorf("the runbook names %s, which is in no folder of src/deploy", name)
+			}
+			continue
+		}
+		if _, err := os.Stat(filepath.Join(deployDir, name)); err != nil {
+			t.Errorf("the runbook names %s: %v", name, err)
+		}
+	}
+}
```

- [ ] **Step 2: Run them and see them fail**

`go test ./cmd/vein-api -run TestTheRunbook` fails with `found 14 file names in the runbook; the pattern no longer matches how it names them`: the runbook has no Go live section yet. Once it has, check that the test bites: add a misspelt name such as `` `nothere.sh` `` to `src/deploy/README.md`, see `the runbook names nothere.sh, which is in no folder of src/deploy`, and remove it.

- [ ] **Step 3: Implement**

Modify `src/deploy/README.md`:

```diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
index d8bf8d0..477df29 100644
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -6,7 +6,7 @@ pilot (AC-60, AC-62). The plan is
 
 Steps marked **(human)** touch real accounts, money, DNS or secrets. No
 agent runs them; a person with the credentials does, and records the
-result where the step says.
+result where the step says. [Go live](#go-live) puts them in order.
 
 ## Database roles
 
@@ -241,3 +241,68 @@ hour with no measurement as down, and exits 1 under the target. Add the
 line, with any outage and its cause, to a new file
 `docs/raw/<YYYY-MM>-pilot-availability.md`.
 
+## Go live
+
+**(human)** every step. Before the first, the product owner has answered
+Plan 6's open questions: the AWS account and who holds its credentials,
+the base domain, the alert address, the budget and the backup retention.
+Record each step's result in a new file
+`docs/raw/<YYYY-MM-DD>-pilot-go-live.md`.
+
+1. **Account.** In the pilot's AWS account, enable the `ap-southeast-7`
+   region (it is opt-in), and give the person deploying credentials for it
+   and `us-east-1` only.
+2. **Hosting.** Deploy `vein-pilot` (Hosting). Record the outputs and the
+   region evidence:
+   `aws rds describe-db-instances --region ap-southeast-7 --query 'DBInstances[].[DBInstanceIdentifier,AvailabilityZone,StorageEncrypted]'`
+   and `aws s3api get-bucket-location --bucket <DumpBucket>` (AC-62).
+3. **DNS.** At the domain's DNS host, add `*.<base domain>` as an A record
+   to the `ServerAddress` output, with a TTL of 300.
+4. **Server.** In Session Manager, install psql, the CA bundle, the roles
+   and the release (Hosting, Database roles, Install), first with
+   `VEIN_ACME_DIRECTORY` set to Let's Encrypt's staging directory.
+5. **Organisation.** As `vein`, with `/etc/vein/vein.env` loaded, run
+   `vein-api create-org -name '<hospital>' -slug <slug> -admin-staff-id
+   <id> -admin-name '<name>'` and give the one-time code to the Org Admin
+   in person.
+6. **HTTPS.** Check `curl -k https://<slug>.<base domain>/healthz`
+   answers `{"status":"ok"}`; then unset `VEIN_ACME_DIRECTORY`, empty
+   `/var/lib/vein/tls`, restart `vein-api`, and check
+   `curl https://<slug>.<base domain>/healthz` with no `-k`.
+7. **LINE.** Register `https://<slug>.<base domain>/api/v1/line/callback`
+   as the pilot channel's callback URL, set the channel in Settings (or
+   `VEIN_LINE_CHANNEL_ID` and `VEIN_LINE_CHANNEL_SECRET`), and link one
+   real LINE account from the app: the first live LINE check (AC-09,
+   VEIN-024).
+8. **Backups.** Run `sudo systemctl start vein-backup` and check the dump
+   is in `/var/backups/vein` and in the bucket. Then the first restore
+   drill: create `vein_restore` with `sql/roles.sql -v database=vein_restore`,
+   restore the dump into it with `restore.sh` as the owner, run
+   `vein-api migrate` on it, count its organisations with psql, and drop
+   it. Record how long the restore took.
+9. **Monitoring.** Deploy `vein-pilot-monitor` (Monitoring), confirm the
+   email, and see the alarm go off and recover: `sudo systemctl stop
+   vein-api` for 3 minutes, then start it.
+10. **Hand over.** The pilot ward's Org Admin signs in, completes the setup
+    checklist, imports the month's roster and publishes it (Plans 3 and 4).
+
+### Every month
+
+- After the month ends, `availability.sh`, recorded as Monitoring says.
+- A restore drill, as in step 8, from the newest dump in the bucket.
+- `sudo dnf upgrade --security -y && sudo reboot` in a quiet hour; the
+  minutes it takes count against the month.
+
+### When it goes wrong
+
+- **vein-api stops:** systemd restarts it within 2 seconds; see
+  `journalctl -u vein-api`.
+- **The server's host fails:** the `ServerRecovery` alarm moves it to new
+  hardware with the same address and disk.
+- **The database is lost or damaged:** restore RDS to a point in time
+  (`aws rds restore-db-instance-to-point-in-time --region ap-southeast-7
+  …`) into a new instance, point `VEIN_DATABASE_URL` and
+  `VEIN_MIGRATE_URL` at its host, and restart `vein-api`; or, if RDS's own
+  backups are gone, restore the newest dump into a new database with
+  `restore.sh`.
+- **A release is bad:** roll back (Install).
```

- [ ] **Step 4: Run every check**

```sh
test -z "$(gofmt -l .)" && go vet ./cmd/vein-api
VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race ./...
```

Then from the repository root, with the client programs as above:

```sh
(cd src/web && pnpm test:json && pnpm build && pnpm test:e2e)
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --run \
  --results "$PWD/src/web/test-results/vitest.json" --results "$PWD/src/web/test-results/playwright.json" \
  --ticket <Task 3's id> --ticket <Task 5's id> --ticket <Task 7's id> --ticket <Task 8's id> --ticket <this id> --check
```

Run `--run` with `VEIN_PG_BIN` and `VEIN_TEST_REQUIRE_PG_TOOLS=1` in the
environment. Expected: every command exits 0, and the report shows AC-60
and AC-62 as pass.

- [ ] **Step 5: Commit**

From the repository root:

```sh
git add src/deploy/README.md \
  src/server/cmd/vein-api/deploy_test.go
git commit -m "<ticket> docs: write the pilot's go-live runbook"
```

---

## Spec coverage

`.claude/scripts/ac_coverage.py` counts tests named with each AC id, from
the Go tests through `--run` (with the client programs and
`VEIN_TEST_REQUIRE_PG_TOOLS=1`, so none skips). At the end of Task 9, in
the verification copy, it counted 27 passing tests naming AC-60, 6 naming
AC-62, and 5 more naming AC-58. Those counts include subtests.

| AC | Covered here | Tests named with it | Remaining |
|---|---|---|---|
| AC-60 Availability | systemd restarts vein-api at once, for ever, and lets it finish its requests (Task 5). A dump runs nightly, and a restore into an empty database serves at once (Tasks 3, 5). AWS moves the server off a failed host and reboots a hung one, and the database keeps point-in-time recovery with deletion protection (Task 7). A health check from outside emails within 2 minutes. The month's figure is computed against 99.5%, with an hour not measured counted as down (Task 8). The runbook puts it live and records each month (Task 9). | `TestAC60ABackupRestoresIntoAnEmptyDatabase`, `TestAC60TheServiceRestartsWheneverItStops`, `TestAC60TheDatabaseIsBackedUpEveryNight`, `TestAC60TheShippedSettingsStartTheServer`, `TestAC60TheHostingRecoversFromAFailedServer`, `TestAC60TheServiceIsWatchedFromOutside`, `TestAC60TheMonthlyAvailabilityIsMeasured` | No code. The measured months begin at go-live, **(human)**, recorded in `docs/raw/<YYYY-MM>-pilot-availability.md`, and the story review cites them (D14, open question 10) |
| AC-62 Hosting | Every store of an organisation's data is in one stack that can only be made in `ap-southeast-7`, Bangkok. Its scripts name no other region, and nothing copies the data out (Task 7). The one stack elsewhere, the monitor in `us-east-1`, holds no organisation's data (Task 8). Logs stay on the server (D15). | `TestAC62EveryStoreOfAnOrganisationsDataIsInThailand`, `TestAC62TheMonitorOutsideThailandHoldsNoOrganisationsData` | No code. Creating the stack, with its region evidence in the go-live record, is **(human)** (Task 9) |

Also proved along the way, though other plans own these ACs:
- AC-58, for the production roles: an owner who is no superuser migrates,
  and `vein-api` opens the database as `vein_app`, which row-level
  security restricts (Task 2);
- AC-09's live LINE link is a **(human)** go-live step (Task 9, step 7),
  as Plan 2 left it.

## Not in this plan

- **Plan 9:** the jobs table that would clear expired sessions and link
  requests, LINE messages, and PDPA export, deletion and anonymisation
  (AC-61). Its notices through LINE leave the region by nature; Plan 9
  must say so, under AC-61 and AC-62.
- **Plan 9's Stage 2 pilot:** this plan's hosting serves it unchanged.
  Multi-AZ, if Stage 2's load or the hospital asks for it, is one
  parameter.
- **Left out, not needed by an AC:**
  - application-level encryption of LINE's secrets (D13);
  - a load balancer, containers or a second server;
  - embedding the export in the binary (D10);
  - the `__Host-` cookie prefix (VEIN-022's review): every subdomain is
    Vein's own, and no tenant can serve a page there;
  - a nonce and local `iss` and `exp` checks on LINE's ID token
    (VEIN-024's review): worth a ticket after the live link works;
  - per-address sign-in limits;
  - a log service off the server.

## Open questions

Recommended answers are the decisions above. **User** marks the questions
only the product owner can answer.

1. **User. Provider and region:** AWS, `ap-southeast-7`, Bangkok (D4).
   Tasks 7 to 9 depend on it.
2. **User. Budget:** about US$40 a month for the pilot (unverified
   estimate), with a US$60 budget alarm (D5, D12). Multi-AZ roughly doubles
   the database's cost.
3. **User. Domain:** the base domain for `<slug>.<base domain>`, such as a
   new `vein.co.th` or a subdomain of the company's own, and who controls
   its DNS. It is a parameter and a template value, so no task waits on
   it; go-live does.
4. **User. Credentials:** who holds the AWS account's root and the
   deployer's access, the GitHub repository's admin, the DNS account, the
   LINE channel, and the alert address. Recommended: the product owner
   holds root and billing, one named operator deploys, and the alerts go
   to a shared operations mailbox.
5. **User. Backup retention:** 14 days of point-in-time recovery, 7 dumps
   on the server and 35 days in the bucket (D8). Any PDPA or hospital rule
   on how long backups may hold a deleted person's data would bound it.
6. **User. Approve four GitHub Actions** (Task 6): `actions/checkout`,
   `actions/setup-go`, `actions/setup-node`, `actions/upload-artifact`,
   all GitHub's own, pinned by SHA.
7. **User. Approve the PostgreSQL project's apt repository in CI** (Task
   6), for PostgreSQL 17's client programs.
8. **User. Approve Let's Encrypt** as the certificate authority (D6, Task
   4). It is free; the alternative is buying a wildcard certificate and
   adding a file setting.
9. **User. Approve the AWS services** the stacks use (Tasks 7, 8): EC2,
   RDS, S3, Secrets Manager, CloudWatch, Systems Manager, Route 53 health
   checks, SNS and Budgets.
10. **Is AC-60 met by tests now, with each month measured in the pilot?**
    Recommended: yes (D14). The tickets deliver AC-60 in full in the
    repository, and the story review cites the measured months. The
    alternative, holding AC-60 open until a month has been measured, would
    leave it partial in `ac_coverage.py` until after go-live.

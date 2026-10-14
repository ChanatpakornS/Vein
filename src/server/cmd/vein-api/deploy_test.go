package main

import (
	"bufio"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
		// The certificate cache is vein-api.service's state directory, which
		// systemd makes writable under ProtectSystem=strict. readTLSSettings
		// creates and probes it, so here it probes a scratch directory.
		if got, state := env["VEIN_TLS_CACHE_DIR"], readUnit(t, "vein-api.service").one(t, "Service", "StateDirectory"); got != "/var/lib/"+state+"/tls" {
			t.Errorf("VEIN_TLS_CACHE_DIR = %q, want tls/ under the StateDirectory /var/lib/%s", got, state)
		}
		env["VEIN_TLS_CACHE_DIR"] = t.TempDir()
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

// runbookFile matches a file of src/deploy the runbook names in backticks:
// a script, a template, a unit or a SQL file, with or without its folder.
var runbookFile = regexp.MustCompile("`(?:src/deploy/)?((?:aws/|sql/|systemd/)?[a-z-]+\\.(?:sh|json|sql|service|timer|example))`")

// The runbook in src/deploy/README.md names only files that exist, so a
// renamed script cannot leave a step pointing at nothing.
func TestTheRunbookNamesOnlyFilesThatExist(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(deployDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	names := runbookFile.FindAllStringSubmatch(string(raw), -1)
	if len(names) < 15 {
		t.Fatalf("found %d file names in the runbook; the pattern no longer matches how it names them", len(names))
	}
	for _, m := range names {
		name := m[1]
		if !strings.Contains(name, "/") {
			// A bare name is in src/deploy itself or one of its folders.
			found := false
			for _, dir := range []string{"", "aws", "sql", "systemd"} {
				if _, err := os.Stat(filepath.Join(deployDir, dir, name)); err == nil {
					found = true
				}
			}
			if !found {
				t.Errorf("the runbook names %s, which is in no folder of src/deploy", name)
			}
			continue
		}
		if _, err := os.Stat(filepath.Join(deployDir, name)); err != nil {
			t.Errorf("the runbook names %s: %v", name, err)
		}
	}
}

// runbookSection returns the text of the README section that starts with
// the heading line, up to the next heading of the same or a higher level.
func runbookSection(t *testing.T, heading string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	body, ok := markdownSection(string(raw), heading)
	if !ok {
		t.Fatalf("src/deploy/README.md has no %q section", heading)
	}
	return body
}

// markdownSection returns the text of doc's section that starts with the
// heading line, up to the next heading of the same or a higher level, and
// whether doc has that heading. A line in fenced code, such as a shell
// comment, is never a heading.
func markdownSection(doc, heading string) (string, bool) {
	level := len(strings.Fields(heading)[0])
	var b strings.Builder
	inFence, inSection := false, false
	for line := range strings.Lines(doc) {
		text := strings.TrimRight(line, "\n")
		if strings.HasPrefix(strings.TrimSpace(text), "```") {
			inFence = !inFence
		} else if !inFence {
			if hashes, _, ok := strings.Cut(text, " "); ok && hashes != "" && strings.Trim(hashes, "#") == "" {
				if inSection && len(hashes) <= level {
					break
				}
				if text == heading {
					inSection = true
					continue
				}
			}
		}
		if inSection {
			b.WriteString(line)
		}
	}
	return strings.TrimSuffix(b.String(), "\n"), inSection
}

func TestMarkdownSectionSkipsHeadingsInFencedCode(t *testing.T) {
	doc := "# Top\n\n## A\n\ntext\n\n```sh\n# a comment\n## not a heading\n```\n\n### A.1\n\nmore\n\n## B\n\nlast\n"
	for _, tc := range []struct{ heading, want string }{
		{"## A", "\ntext\n\n```sh\n# a comment\n## not a heading\n```\n\n### A.1\n\nmore\n"},
		{"### A.1", "\nmore\n"},
		{"## B", "\nlast"},
	} {
		got, ok := markdownSection(doc, tc.heading)
		if !ok || got != tc.want {
			t.Errorf("markdownSection(%q) = %q, %v; want %q", tc.heading, got, ok, tc.want)
		}
	}
	if _, ok := markdownSection(doc, "## not a heading"); ok {
		t.Error("a line in fenced code was read as a heading")
	}
}

// flat collapses every run of white space in s to one space.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// lineContinuation is a shell line's trailing backslash and newline.
var lineContinuation = regexp.MustCompile(`\\\n`)

// joined is s with its shell lines continued and its white space collapsed.
func joined(s string) string { return flat(lineContinuation.ReplaceAllString(s, " ")) }

// goLiveSteps returns the text of each numbered step of Go live's steps,
// in order, each from its number on.
func goLiveSteps(t *testing.T) []string {
	t.Helper()
	section := runbookSection(t, "### The steps")
	idx := goLiveStep.FindAllStringIndex(section, -1)
	steps := make([]string, len(idx))
	for i, m := range idx {
		end := len(section)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		steps[i] = section[m[0]:end]
	}
	return steps
}

// decisions returns each settled item of "Decisions for go-live", keyed
// by its bold title, with its white space collapsed.
func decisions(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, item := range regexp.MustCompile(`(?m)^- `).Split(runbookSection(t, "### Decisions for go-live"), -1)[1:] {
		title, _, ok := strings.Cut(strings.TrimPrefix(item, "**"), "**")
		if !ok {
			t.Fatalf("a decision has no bold title: %q", item)
		}
		out[flat(title)] = flat(item)
	}
	return out
}

// goLiveStep matches a numbered step of the Go live list.
var goLiveStep = regexp.MustCompile(`(?m)^(\d+)\. \*\*`)

// AC-60 and AC-62: the go-live runbook puts every human step in order,
// asks the user's open questions first without answering them, records
// the region evidence and each month's availability, and settles each item
// the earlier tickets left for go-live.
func TestAC60TheGoLiveRunbookPutsTheHumanStepsInOrder(t *testing.T) {
	prereq := runbookSection(t, "### Before go live")
	goLive := runbookSection(t, "## Go live")
	t.Run("AC-60/each open question is a prerequisite with its default, not an answer", func(t *testing.T) {
		for _, want := range []string{
			"**Budget**", "US$40", "US$60",
			"**Domain**",
			"**Credentials**", "shared operations",
			"**Backup retention**", "14 days", "7 dumps", "35 days",
			"**Let's Encrypt**",
			"**CI**", "VEIN-069",
			"**AWS services**",
			"open question",
		} {
			if !strings.Contains(prereq, want) {
				t.Errorf("Before go live does not carry %q", want)
			}
		}
		if !strings.Contains(prereq, "Decided") || !strings.Contains(prereq, "ap-southeast-7") {
			t.Error("Before go live does not state the decided provider and region")
		}
	})
	t.Run("AC-60/ten numbered steps in order, every one (human)", func(t *testing.T) {
		titles := []string{"Account", "Hosting", "DNS", "Server", "Organisation", "HTTPS", "LINE", "Backups", "Monitoring", "Hand over"}
		steps := goLiveSteps(t)
		if len(steps) != len(titles) {
			t.Fatalf("Go live has %d numbered steps, want %d", len(steps), len(titles))
		}
		for i, step := range steps {
			if want := strconv.Itoa(i+1) + ". **" + titles[i] + " (human).**"; !strings.HasPrefix(step, want) {
				t.Errorf("step %d starts %q, want %q", i+1, step[:min(len(step), len(want))], want)
			}
		}
	})
	t.Run("AC-62/the go-live record keeps the region evidence", func(t *testing.T) {
		for _, want := range []string{
			"docs/raw/<YYYY-MM-DD>-pilot-go-live.md",
			"aws rds describe-db-instances --region ap-southeast-7",
			"aws s3api get-bucket-location --region ap-southeast-7",
			"aws ec2 describe-instances --region ap-southeast-7",
		} {
			if !strings.Contains(goLive, want) {
				t.Errorf("Go live does not carry %q", want)
			}
		}
	})
	t.Run("AC-60/each month is measured and recorded", func(t *testing.T) {
		month := runbookSection(t, "### Every month")
		for _, want := range []string{"availability.sh", "docs/raw/<YYYY-MM>-pilot-availability.md", "openssl s_client", "restore drill"} {
			if !strings.Contains(month, want) {
				t.Errorf("Every month does not carry %q", want)
			}
		}
	})
	t.Run("AC-60/each item left for go-live is settled in its own decision", func(t *testing.T) {
		got := decisions(t)
		for title, wants := range map[string][]string{
			"The admin's `SET ROLE` membership": {"keeps its `SET ROLE` membership"},                                                    // VEIN-065
			"HSTS":                              {"max-age=63072000", "`curl -k`"},                                                      // VEIN-067
			"No plain-HTTP interim":             {":8080", "the pilot never serves that way"},                                           // VEIN-068
			"The first backup":                  {"`sudo systemctl start vein-backup`", "before the ward imports its roster (step 10)"}, // VEIN-068
			"RDS minor upgrades":                {"DatabaseEngineVersion=17.<n>"},                                                       // VEIN-070
			"The pinned server image":           {"`ServerImageId`"},                                                                    // VEIN-070
			"The release, from CI":              {"`vein-release`", "`v*` tag", "`build-release.sh arm64`"},                             // VEIN-069
			"Alerts proved to arrive":           {"`PendingConfirmation`", "drills the alarm"},                                          // VEIN-071
			"Termination protection": { // VEIN-070
				"`aws cloudformation update-termination-protection --region ap-southeast-7 --enable-termination-protection --stack-name vein-pilot`",
				"`aws cloudformation update-termination-protection --region us-east-1 --enable-termination-protection --stack-name vein-pilot-monitor`",
			},
		} {
			text, ok := got[title]
			if !ok {
				t.Errorf("Decisions for go-live has no %q", title)
				continue
			}
			for _, want := range wants {
				if !strings.Contains(text, want) {
					t.Errorf("the decision %q does not carry %q", title, want)
				}
			}
		}
	})
	t.Run("AC-60/each settled item is carried out in its own step", func(t *testing.T) {
		steps := goLiveSteps(t)
		if len(steps) != 10 {
			t.Fatalf("Go live has %d numbered steps, want 10", len(steps))
		}
		for n, wants := range map[int][]string{
			1: {"aws account get-region-opt-status --region us-east-1 --region-name ap-southeast-7"},
			2: {"--enable-termination-protection --stack-name vein-pilot", "--query 'Stacks[0].EnableTerminationProtection'", "`ServerImageId`"},
			4: {"`vein-release` artifact", "build-release.sh arm64", "no `-dirty`", "`VEIN_PG_BIN` stays unset"},
			8: {"sudo systemctl start vein-backup", "the first dump does not wait for 02:30"},
			9: {
				"--enable-termination-protection --stack-name vein-pilot-monitor",
				"aws sns list-subscriptions-by-topic --region us-east-1",
				"not `PendingConfirmation`",
				"aws cloudwatch set-alarm-state --region us-east-1",
				"--state-value ALARM",
			},
		} {
			text := joined(steps[n-1])
			for _, want := range wants {
				if !strings.Contains(text, want) {
					t.Errorf("step %d does not carry %q", n, want)
				}
			}
		}
	})

}

// AC-60 and AC-62: the go-live runbook runs as written on a fresh server:
// each file goes where install.sh's first run has made room for it, no
// password or presigned link reaches a command line, the restore drills
// restore, migrate and clean up the drill database and not the live one,
// and a point-in-time restore stays private and in Bangkok.
func TestAC60TheGoLiveRunbookRunsOnAFreshServer(t *testing.T) {
	steps := goLiveSteps(t)
	if len(steps) != 10 {
		t.Fatalf("Go live has %d numbered steps, want 10", len(steps))
	}
	step4, step8 := joined(steps[3]), joined(steps[7])
	month := joined(runbookSection(t, "### Every month"))
	wrong := joined(runbookSection(t, "### When it goes wrong"))
	t.Run("AC-60/step 4 runs install.sh once before it writes into /etc/vein, and again last", func(t *testing.T) {
		const install = "sudo vein-<version>-linux-arm64/deploy/install.sh"
		order := []string{
			install,
			"sudo curl -fsSo /etc/vein/database-ca.pem",
			"sudo tee /etc/vein/owner.pgpass",
			"sudo tee /etc/vein/app.pgpass",
			"sudoedit /etc/vein/vein.env /etc/vein/owner.env",
			"-f vein-<version>-linux-arm64/deploy/sql/roles.sql",
		}
		at := 0
		for _, want := range order {
			i := strings.Index(step4[at:], want)
			if i < 0 {
				t.Fatalf("step 4 does not carry %q after %q", want, step4[max(0, at-40):at])
			}
			at += i + len(want)
		}
		if !strings.Contains(step4[at:], install) {
			t.Error("step 4 does not run install.sh again after roles.sql")
		}
	})
	t.Run("AC-60/the password files are written with no password on a command line", func(t *testing.T) {
		for _, want := range []string{
			`read -r VEIN_OWNER_PASSWORD <<EOF $(secret <OwnerPasswordSecret>) EOF`,
			`read -r VEIN_APP_PASSWORD <<EOF $(secret <AppPasswordSecret>) EOF`,
			"sudo install -m 0600 -o vein-owner -g vein-owner /dev/null /etc/vein/owner.pgpass",
			"sudo install -m 0600 -o vein -g vein /dev/null /etc/vein/app.pgpass",
			`'<DatabaseHost>' "$VEIN_OWNER_PASSWORD" | sudo tee /etc/vein/owner.pgpass > /dev/null`,
			`'<DatabaseHost>' "$VEIN_APP_PASSWORD" | sudo tee /etc/vein/app.pgpass > /dev/null`,
			"unset VEIN_OWNER_PASSWORD VEIN_APP_PASSWORD",
		} {
			if !strings.Contains(step4, want) {
				t.Errorf("step 4 does not carry %q", want)
			}
		}
		if regexp.MustCompile(`PASSWORD=`).MatchString(step4 + step8 + month) {
			t.Error("a go-live step sets a password variable on its command line")
		}
	})
	t.Run("AC-60/owner.pgpass carries the restore drills' line exactly", func(t *testing.T) {
		for _, want := range []string{
			"`<DatabaseHost>:5432:vein:vein_owner:<owner password>`",
			"`<DatabaseHost>:5432:vein_restore:vein_owner:<owner password>`",
			"`<DatabaseHost>:5432:vein:vein_app:<app password>`",
			`'%s:5432:vein:vein_owner:%s\n%s:5432:vein_restore:vein_owner:%s\n'`,
		} {
			if !strings.Contains(step4, want) {
				t.Errorf("step 4 does not carry %q", want)
			}
		}
	})
	t.Run("AC-62/a presigned link lives 15 minutes and reaches curl on its standard input", func(t *testing.T) {
		readme := joined(runbookSection(t, "## Go live"))
		presigns := regexp.MustCompile(`aws s3 presign [^\n]*?--expires-in (\d+)`).FindAllStringSubmatch(readme, -1)
		if len(presigns) != 2 || strings.Count(readme, "aws s3 presign --region ap-southeast-7 s3://") != 2 {
			t.Fatalf("Go live presigns %d links with --expires-in; want the release's and the monthly dump's", len(presigns))
		}
		for _, m := range presigns {
			if m[1] != "900" {
				t.Errorf("a presigned link lives %s seconds, want 900", m[1])
			}
		}
		fetch := `stty -echo; read -r link; stty echo printf 'url = "%s"\n' "$link" |`
		for where, text := range map[string]string{"step 4": step4, "Every month": month} {
			if !strings.Contains(text, fetch) || !regexp.MustCompile(`-K -'? unset link`).MatchString(text) {
				t.Errorf("%s does not read the link silently and hand it to curl with -K -", where)
			}
		}
		if strings.Contains(readme, "<presigned URL>") {
			t.Error("Go live puts the presigned link on curl's command line")
		}
		if !strings.Contains(step4, "| sha256sum -c -") {
			t.Error("step 4 does not check the release with sha256sum -c")
		}
	})
	t.Run("AC-60/the drill migrates the drill database, with only what migrate needs", func(t *testing.T) {
		const migrate = `sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass VEIN_MIGRATE_URL="$url" /opt/vein/current/bin/vein-api migrate`
		for where, text := range map[string]string{"step 8": step8, "Every month": month} {
			if !strings.Contains(text, migrate) {
				t.Errorf("%s does not migrate with %q", where, migrate)
			}
		}
		for _, m := range regexp.MustCompile(`[^\n]*vein-api migrate`).FindAllString(lineContinuation.ReplaceAllString(runbookSection(t, "## Go live"), " "), -1) {
			if strings.Contains(m, "EnvironmentFile") {
				t.Errorf("Go live migrates with an env file loaded, which overrides the drill's URL: %q", flat(m))
			}
		}
		if !strings.Contains(wrong, "with step 8's migrate command") {
			t.Error("When it goes wrong does not migrate a restored database as step 8 does")
		}
	})
	t.Run("AC-60/the monthly drill's dump is vein-owner's alone, outside backup.sh's names, and removed", func(t *testing.T) {
		const dump = "/var/backups/vein/drill.dump"
		for _, glob := range []string{"vein-*.dump.partial", "vein-????????T??????Z.dump"} {
			if ok, _ := path.Match("/var/backups/vein/"+glob, dump); ok {
				t.Errorf("%s matches backup.sh's %s", dump, glob)
			}
		}
		for _, want := range []string{
			"sudo -u vein-owner sh -c 'umask 077 && exec curl -fsSo " + dump + " -K -'",
			`-E VEIN_RESTORE_URL="$url" /opt/vein/current/deploy/restore.sh ` + dump,
			"-c 'SET ROLE vein_owner' -c 'DROP DATABASE vein_restore' sudo rm -f " + dump,
			"drop `vein_restore` first",
		} {
			if !strings.Contains(month, want) {
				t.Errorf("Every month does not carry %q", want)
			}
		}
		if !strings.Contains(step8, "drop `vein_restore` first") {
			t.Error("step 8 does not say to drop a drill database left by a drill that stopped")
		}
	})
	t.Run("AC-62/a point-in-time restore stays private, protected and in the stack's network", func(t *testing.T) {
		for _, want := range []string{
			"aws rds restore-db-instance-to-point-in-time --region ap-southeast-7",
			"--db-subnet-group-name <DatabaseSubnetGroup>",
			"--vpc-security-group-ids <DatabaseSecurityGroup>",
			"--no-publicly-accessible",
			"--deletion-protection",
			"--logical-resource-id DatabaseSubnetGroup",
			"--logical-resource-id DatabaseSecurityGroup",
			"outside the stack",
			"step 2's region evidence",
		} {
			if !strings.Contains(wrong, want) {
				t.Errorf("When it goes wrong does not carry %q", want)
			}
		}
	})
}

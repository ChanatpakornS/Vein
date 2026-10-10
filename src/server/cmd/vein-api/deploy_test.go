package main

import (
	"bufio"
	"net/url"
	"os"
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
	doc := string(raw)
	start := strings.Index(doc, "\n"+heading+"\n")
	if start < 0 {
		t.Fatalf("src/deploy/README.md has no %q section", heading)
	}
	body := doc[start+len(heading)+2:]
	level := strings.Fields(heading)[0]
	for i := 0; i < len(body); {
		j := strings.Index(body[i:], "\n#")
		if j < 0 {
			break
		}
		line := body[i+j+1:]
		if hashes, _, ok := strings.Cut(line, " "); ok && strings.Trim(hashes, "#") == "" && len(hashes) <= len(level) {
			return body[:i+j]
		}
		i += j + 2
	}
	return body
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
	t.Run("AC-60/ten numbered steps, every one (human)", func(t *testing.T) {
		steps := goLiveStep.FindAllStringSubmatchIndex(goLive, -1)
		if len(steps) != 10 {
			t.Fatalf("Go live has %d numbered steps, want 10", len(steps))
		}
		for i, m := range steps {
			if n, _ := strconv.Atoi(goLive[m[2]:m[3]]); n != i+1 {
				t.Errorf("step %d is numbered %d", i+1, n)
			}
			end := len(goLive)
			if i+1 < len(steps) {
				end = steps[i+1][0]
			}
			if !strings.Contains(goLive[m[0]:end], "(human)") {
				t.Errorf("step %d is not marked (human)", i+1)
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
	t.Run("AC-60/the items left for go-live are settled", func(t *testing.T) {
		for _, want := range []string{
			"keeps its `SET ROLE` membership",                 // VEIN-065: the admin's SET ROLE membership
			"max-age=63072000",                                // VEIN-067: HSTS from the first go-live
			":8080",                                           // VEIN-068: no plain-HTTP interim
			"--enable-termination-protection",                 // VEIN-070: termination protection
			"systemctl start vein-backup",                     // VEIN-068: the first backup at once
			"DatabaseEngineVersion=17.<n>",                    // VEIN-070: deliberate minor upgrades
			"ServerImageId",                                   // VEIN-070: the pinned image
			"build-release.sh",                                // VEIN-069 not built: release by hand
			"PendingConfirmation",                             // VEIN-071: SNS confirmation
			"set-alarm-state",                                 // VEIN-071: alarm drill
			"--query 'Stacks[0].EnableTerminationProtection'", // termination protection checked
		} {
			if !strings.Contains(goLive, want) {
				t.Errorf("Go live does not carry %q", want)
			}
		}
	})
}

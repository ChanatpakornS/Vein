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

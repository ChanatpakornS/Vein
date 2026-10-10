package main

// QA acceptance tests for VEIN-072 (AC-60, AC-62; Plan 6, Task 9): the
// pilot's go-live runbook in src/deploy/README.md. The runbook is read as
// text and its commands are checked against the scripts, units, templates
// and env templates they name, as those are now. The restore drill runs
// against the test database only; no test reaches AWS, systemd or a real
// server.

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa072Readme returns src/deploy/README.md.
func qa072Readme(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

var (
	qa072Fence      = regexp.MustCompile("(?s)```sh\n(.*?)```")
	qa072AnyFence   = regexp.MustCompile("(?s)```.*?```")
	qa072Span       = regexp.MustCompile("`([^`]+)`")
	qa072Continued  = regexp.MustCompile(`\\\n\s*`)
	qa072AwsCommand = regexp.MustCompile(`^(?:sudo )?aws [a-z0-9-]+`)
)

// qa072Commands returns every command line of text: each line of its sh
// blocks, with continuations joined and comments dropped, and each inline
// code span, with its white space collapsed.
func qa072Commands(text string) []string {
	var cmds []string
	for _, m := range qa072Fence.FindAllStringSubmatch(text, -1) {
		for line := range strings.Lines(qa072Continued.ReplaceAllString(m[1], " ")) {
			line = strings.Join(strings.Fields(line), " ")
			if line != "" && !strings.HasPrefix(line, "#") {
				cmds = append(cmds, line)
			}
		}
	}
	for _, m := range qa072Span.FindAllStringSubmatch(qa072AnyFence.ReplaceAllString(text, ""), -1) {
		cmds = append(cmds, strings.Join(strings.Fields(m[1]), " "))
	}
	return cmds
}

// qa072Words splits a command line as sh does for the quoting the runbook
// uses: single and double quotes, no escapes inside them.
func qa072Words(line string) []string {
	var words []string
	var cur strings.Builder
	inWord, quote := false, rune(0)
	for _, r := range line {
		switch {
		case quote == 0 && r == '<':
			// A placeholder such as <base domain> is one word.
			quote, inWord = '>', true
			cur.WriteRune(r)
		case quote == '>' && r == '>':
			quote = 0
			cur.WriteRune(r)
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// qa072Flag returns the value of flag in words, as "--flag value" or
// "--flag=value", and whether it is there.
func qa072Flag(words []string, flag string) (string, bool) {
	for i, w := range words {
		if w == flag && i+1 < len(words) {
			return words[i+1], true
		}
		if v, ok := strings.CutPrefix(w, flag+"="); ok {
			return v, true
		}
	}
	return "", false
}

// qa072MonitorServices are the AWS services only the monitor's stack, in
// us-east-1, uses.
var qa072MonitorServices = map[string]bool{"sns": true, "cloudwatch": true, "route53": true, "budgets": true}

// AC-62: every aws command the runbook gives carries --region, us-east-1
// for the monitor and ap-southeast-7 for everything of the pilot's stack,
// so no command lands in the operator's default region.
func TestAC62QAEveryAwsCommandInTheRunbookNamesItsRegion(t *testing.T) {
	n := 0
	for _, line := range qa072Commands(qa072Readme(t)) {
		if !qa072AwsCommand.MatchString(line) {
			continue
		}
		n++
		words := qa072Words(line)
		if words[0] == "sudo" {
			words = words[1:]
		}
		want := pilotRegion
		if qa072MonitorServices[words[1]] || strings.Contains(line, "vein-pilot-monitor") || strings.Contains(line, "monitor.json") {
			want = "us-east-1"
		}
		got, ok := qa072Flag(words, "--region")
		switch {
		case !ok:
			t.Errorf("AC-62/the runbook's %q carries no --region; want --region %s", line, want)
		case words[1] == "account":
			// The Account API is global; either named region is the operator's choice.
			if got != pilotRegion && got != "us-east-1" {
				t.Errorf("AC-62/the runbook's %q runs in %s", line, got)
			}
		case got != want:
			t.Errorf("AC-62/the runbook's %q runs in %s, want %s", line, got, want)
		}
	}
	if n < 20 {
		t.Fatalf("found %d aws commands in the runbook; the pattern no longer matches how it writes them", n)
	}
}

// qa072SystemdRun is one sudo systemd-run command of the runbook.
type qa072SystemdRun struct {
	line, user, envFile string
	setenv              []string // the names given with -E
	command             []string
}

// qa072SystemdRuns returns every systemd-run command of the runbook.
func qa072SystemdRuns(t *testing.T) []qa072SystemdRun {
	t.Helper()
	var runs []qa072SystemdRun
	for _, line := range qa072Commands(qa072Readme(t)) {
		words := qa072Words(line)
		i := slices.Index(words, "systemd-run")
		if i < 0 || !strings.HasPrefix(line, "sudo systemd-run") && !strings.HasPrefix(line, "time sudo systemd-run") {
			continue
		}
		r := qa072SystemdRun{line: line}
		for i++; i < len(words); i++ {
			switch w := words[i]; {
			case w == "--pipe" || w == "--wait":
			case w == "-p" && i+1 < len(words):
				i++
				k, v, _ := strings.Cut(words[i], "=")
				switch k {
				case "User":
					r.user = v
				case "EnvironmentFile":
					r.envFile = v
				default:
					t.Errorf("%q sets -p %s, which this test does not know", line, k)
				}
			case w == "-E" && i+1 < len(words):
				i++
				k, _, _ := strings.Cut(words[i], "=")
				r.setenv = append(r.setenv, k)
			default:
				r.command = words[i:]
				i = len(words)
			}
		}
		runs = append(runs, r)
	}
	return runs
}

// AC-60: each systemd-run command of the runbook runs as the user whose
// unit reads that env file, runs a program the release holds, and passes
// with -E only what the env file does not set. systemd reads the
// EnvironmentFile as root, so its mode 0600 is no obstacle, but its
// settings override Environment=, which is what systemd-run's -E sets
// (systemd.exec(5), EnvironmentFile=: "Settings from these files override
// settings made with Environment="). A name set in both is the file's.
func TestAC60QATheRunbooksSystemdRunCommandsGetTheEnvironmentTheySay(t *testing.T) {
	runs := qa072SystemdRuns(t)
	if len(runs) < 4 {
		t.Fatalf("found %d systemd-run commands in the runbook, want the create-org and the three restore drill ones", len(runs))
	}
	// The user each env file is for, from the units that read it.
	userOf := map[string]string{}
	for _, name := range []string{"vein-api.service", "vein-migrate.service", "vein-backup.service"} {
		u := readUnit(t, name)
		userOf[u.one(t, "Service", "EnvironmentFile")] = u.one(t, "Service", "User")
	}
	release, err := os.ReadFile(filepath.Join(deployDir, "build-release.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		t.Run("AC-60/"+filepath.Base(r.command[0])+" "+strings.Join(r.command[1:min(2, len(r.command))], " "), func(t *testing.T) {
			want, ok := userOf[r.envFile]
			if !ok {
				t.Fatalf("%q loads %s, which no unit reads", r.line, r.envFile)
			}
			if r.user != want {
				t.Errorf("%q runs as %s with %s, which the units read as %s", r.line, r.user, r.envFile, want)
			}
			env := readEnvFile(t, filepath.Base(r.envFile)+".example")
			for _, name := range r.setenv {
				if v, set := env[name]; set {
					t.Errorf("%q passes -E %s, but %s sets %s=%s, which overrides it: the command runs against the env file's value, not the one the step gives",
						r.line, name, r.envFile, name, v)
				}
			}
			switch prog := r.command[0]; {
			case prog == "/opt/vein/current/bin/vein-api":
				if !slices.Contains([]string{"migrate", "create-org"}, r.command[1]) {
					t.Errorf("%q runs vein-api %s, which it does not take", r.line, r.command[1])
				}
			case strings.HasPrefix(prog, "/opt/vein/current/deploy/"):
				rel := strings.TrimPrefix(prog, "/opt/vein/current/deploy/")
				if _, err := os.Stat(filepath.Join(deployDir, rel)); err != nil {
					t.Errorf("%q runs %s: %v", r.line, rel, err)
				}
				if !strings.Contains(string(release), "src/deploy/"+rel) {
					t.Errorf("%q runs %s, which build-release.sh does not ship", r.line, rel)
				}
			case prog == "/usr/bin/psql":
			default:
				t.Errorf("%q runs %s, which the release does not hold", r.line, prog)
			}
		})
	}
}

// qa072Invocations returns the words of every command line of the runbook
// that runs script, from the script on.
func qa072Invocations(t *testing.T, script string) [][]string {
	t.Helper()
	var out [][]string
	for _, line := range qa072Commands(qa072Readme(t)) {
		words := qa072Words(line)
		for i, w := range words {
			if w == script || strings.HasSuffix(w, "/"+script) {
				out = append(out, words[i:])
				break
			}
		}
	}
	return out
}

// qa072Usage returns the usage line script prints, after "usage: ".
func qa072Usage(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(deployDir, rel))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`echo "usage: ([^"]+)"`).FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("%s prints no usage line", rel)
	}
	return m[1]
}

// AC-60: every script the runbook runs is run with the arguments its usage
// line takes, and every Key=Value given to a deploy script is a parameter
// of its template.
func TestAC60QATheRunbooksCommandsMatchTheScriptsUsage(t *testing.T) {
	t.Run("AC-60/build-release.sh takes an architecture its usage names", func(t *testing.T) {
		usage := qa072Usage(t, "build-release.sh") // build-release.sh amd64|arm64
		archs := strings.Split(strings.Fields(usage)[1], "|")
		calls := qa072Invocations(t, "build-release.sh")
		ran := 0
		for _, c := range calls {
			if len(c) == 1 || strings.HasPrefix(c[1], "amd64|") {
				continue // the name alone, or the usage itself
			}
			ran++
			if len(c) != 2 || !slices.Contains(archs, c[1]) {
				t.Errorf("the runbook runs %q; usage: %s", c, usage)
			}
			if c[1] != "arm64" {
				t.Errorf("the runbook builds %s for the t4g (arm64) server", c[1])
			}
		}
		if ran == 0 {
			t.Error("the runbook never runs build-release.sh with an architecture")
		}
	})
	t.Run("AC-60/restore.sh takes one dump", func(t *testing.T) {
		if usage := qa072Usage(t, "restore.sh"); usage != "restore.sh DUMP" {
			t.Fatalf("restore.sh usage is %q", usage)
		}
		for _, c := range qa072Invocations(t, "restore.sh") {
			if len(c) > 1 && len(c) != 2 {
				t.Errorf("the runbook runs %q; usage: restore.sh DUMP", c)
			}
		}
	})
	t.Run("AC-60/availability.sh takes a month and the health check", func(t *testing.T) {
		if usage := qa072Usage(t, "aws/availability.sh"); usage != "availability.sh YYYY-MM HEALTH_CHECK_ID" {
			t.Fatalf("availability.sh usage is %q", usage)
		}
		month := regexp.MustCompile(`^[0-9]{4}-[0-9]{2}$`)
		for _, c := range qa072Invocations(t, "availability.sh") {
			if len(c) == 1 {
				continue
			}
			if len(c) != 3 || !month.MatchString(c[1]) || !strings.Contains(c[2], "HealthCheckId") {
				t.Errorf("the runbook runs %q; usage: availability.sh YYYY-MM HEALTH_CHECK_ID", c)
			}
		}
	})
	for script, tpl := range map[string]string{"deploy-stack.sh": "pilot.json", "deploy-monitor.sh": "monitor.json"} {
		t.Run("AC-60/"+script+" is given only "+tpl+"'s parameters", func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(deployDir, "aws", tpl))
			if err != nil {
				t.Fatal(err)
			}
			var doc struct{ Parameters map[string]any }
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			for _, c := range qa072Invocations(t, script) {
				for _, kv := range c[1:] {
					k, _, ok := strings.Cut(kv, "=")
					if !ok {
						t.Errorf("the runbook runs %q with %q, which is not Key=Value", c, kv)
					} else if _, ok := doc.Parameters[k]; !ok {
						t.Errorf("the runbook passes %s to %s, which %s does not take", k, script, tpl)
					}
				}
			}
		})
	}
	t.Run("AC-60/create-org is given the flags it takes", func(t *testing.T) {
		calls := qa072Invocations(t, "vein-api")
		n := 0
		for _, c := range calls {
			if len(c) < 3 || c[1] != "create-org" {
				continue
			}
			n++
			if _, err := parseCreateOrg(c[2:]); err != nil {
				t.Errorf("the runbook's %q: %v", c, err)
			}
		}
		if n == 0 {
			t.Error("the runbook never runs vein-api create-org")
		}
	})
	t.Run("AC-60/roles.sql is given only the variables it reads", func(t *testing.T) {
		for _, line := range qa072Commands(qa072Readme(t)) {
			words := qa072Words(line)
			if !strings.Contains(line, "roles.sql") || !slices.Contains(words, "psql") {
				continue
			}
			for i, w := range words {
				if w == "-v" && i+1 < len(words) {
					k, _, _ := strings.Cut(words[i+1], "=")
					if !slices.Contains([]string{"owner", "database", "ON_ERROR_STOP"}, k) {
						t.Errorf("the runbook's %q sets -v %s, which roles.sql does not read", line, k)
					}
				}
			}
		}
	})
	t.Run("AC-60/install.sh takes no argument", func(t *testing.T) {
		for _, c := range qa072Invocations(t, "install.sh") {
			if len(c) > 1 && c[1] != "&&" {
				t.Errorf("the runbook runs %q; install.sh takes no argument", c)
			}
		}
	})
}

// qa072ServerActions are the IAM actions an aws command run on the
// server needs.
var qa072ServerActions = map[string]string{
	"s3 ls":                           "s3:ListBucket",
	"s3 cp":                           "s3:PutObject", // to the bucket, as upload-backup.sh does
	"s3 presign":                      "",             // signs locally, with the caller's own credentials
	"secretsmanager get-secret-value": "secretsmanager:GetSecretValue",
}

// AC-62 and AC-60: an aws command the runbook runs in the Session Manager
// shell on the server needs only what the server's role grants: putting
// dumps in the bucket and reading the two roles' passwords. Anything else,
// such as listing or reading the bucket, is the operator's, on their own
// machine.
func TestAC62QAWhatTheServerRunsItsRoleAllows(t *testing.T) {
	resources := readResources(t)
	role := resources["ServerRole"]["Properties"].(map[string]any)
	allowed := map[string]bool{}
	for _, p := range role["Policies"].([]any) {
		for _, s := range p.(map[string]any)["PolicyDocument"].(map[string]any)["Statement"].([]any) {
			switch a := s.(map[string]any)["Action"].(type) {
			case string:
				allowed[a] = true
			case []any:
				for _, x := range a {
					allowed[x.(string)] = true
				}
			}
		}
	}
	if allowed["s3:GetObject"] || allowed["s3:ListBucket"] {
		t.Fatalf("the server's role may read the bucket (%v); the runbook's presigned-link step assumes it cannot", allowed)
	}

	// The server's shell: Hosting's numbered steps in the Session Manager
	// shell, and Go live's step 8, whose first paragraph starts the backup
	// with sudo on the server.
	hosting := runbookSection(t, "## Hosting")
	loc := regexp.MustCompile(`in a Session\s+Manager shell\s+on the server`).FindStringIndex(hosting)
	if loc == nil {
		t.Fatal("Hosting has no Session Manager steps")
	}
	// From the first step on: the start-session before it opens the shell
	// from the operator's machine.
	_, server, _ := strings.Cut(hosting[loc[1]:], "\n1. ")
	steps := runbookSection(t, "### The steps")
	_, step8, _ := strings.Cut(steps, "\n8. ")
	step8, _, _ = strings.Cut(step8, "drill a restore of it")
	for where, text := range map[string]string{"Hosting's server steps": server, "Go live step 8": step8} {
		for _, para := range strings.Split(text, "\n\n") {
			for _, item := range regexp.MustCompile(`(?m)^\d+\. `).Split(para, -1) {
				if strings.Contains(item, "operator's own machine") || strings.Contains(item, "operator's machine") {
					continue // a command the step runs off the server
				}
				for _, line := range qa072Commands(item) {
					words := qa072Words(line)
					if len(words) < 3 || words[0] != "aws" {
						continue
					}
					action, known := qa072ServerActions[words[1]+" "+words[2]]
					if !known {
						t.Errorf("%s runs %q on the server, which this test does not map to an IAM action", where, line)
						continue
					}
					if action != "" && !allowed[action] {
						t.Errorf("AC-62/%s runs %q in the server's shell; it needs %s, which the server's role (ServerRole) does not grant, so it fails with AccessDenied",
							where, line, action)
					}
				}
			}
		}
	}

	t.Run("AC-62/the release reaches the server through a presigned link, fetched with curl", func(t *testing.T) {
		_, step4, _ := strings.Cut(steps, "\n4. ")
		step4, _, _ = strings.Cut(step4, "\n5. ")
		for _, want := range []string{"aws s3 presign --region ap-southeast-7", "--expires-in 900", "curl -fsSo", "sha256sum"} {
			if !strings.Contains(strings.Join(strings.Fields(step4), " "), want) {
				t.Errorf("step 4 does not carry %q", want)
			}
		}
	})
}

// AC-60: the restore drill of Go live step 8, run as it is written against
// the test database: an admin with only CREATEROLE and CREATEDB makes a new
// empty database with roles.sql, which restore.sh accepts; the restored
// database migrates and holds the pilot organisation; and the admin drops
// it through its SET ROLE membership, so the next month's drill starts
// empty again.
func TestAC60QATheGoLiveRestoreDrillRunsAsWritten(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))

	steps := runbookSection(t, "### The steps")
	for _, want := range []string{
		"-v database=vein_restore -f /opt/vein/current/deploy/sql/roles.sql",
		"VEIN_RESTORE_URL=\"$url\" /opt/vein/current/deploy/restore.sh",
		"-c 'SELECT count(*) FROM orgs'",
		"-c 'SET ROLE vein_owner' -c 'DROP DATABASE vein_restore'",
	} {
		if !strings.Contains(strings.Join(strings.Fields(qa072Continued.ReplaceAllString(steps, " ")), " "), want) {
			t.Fatalf("step 8 no longer carries %q; update this drill to match", want)
		}
	}

	live := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(live)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := runBounded(t, []string{"create-org", "-name", "Wattana Hospital", "-slug", "wattana",
		"-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee"},
		envOf(map[string]string{"VEIN_DATABASE_URL": p.appURL(live)})); err != nil {
		t.Fatalf("create-org: %v", err)
	}
	out, errOut, err := runScript(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL(live),
		"VEIN_BACKUP_DIR=" + t.TempDir(), "VEIN_PG_BIN=" + pgBin})
	if err != nil {
		t.Fatalf("backup.sh: %v\n%s", err, errOut)
	}
	dump := strings.TrimSpace(out)

	adminURL := func(database string) string {
		u := *p.server
		u.User, u.Path = url.User(p.admin), "/"+database
		return u.String()
	}
	adminPsql := func(args ...string) (string, error) {
		cmd := exec.Command(p.psql, append([]string{adminURL("postgres"), "-X", "-At"}, args...)...)
		cmd.Env = append(os.Environ(), "PGPASSWORD="+p.adminPassword)
		b, err := cmd.CombinedOutput()
		return string(b), err
	}

	for month := 1; month <= 2; month++ {
		drill, _ := freshName(t, "db")
		dropDatabase(t, admin, drill)
		if out, err := p.roles(drill, p.passwords()...); err != nil {
			t.Fatalf("drill %d: roles.sql -v database=%s: %v\n%s", month, drill, err, out)
		}
		if _, errOut, err := runScript(t, restoreScript, []string{"VEIN_RESTORE_URL=" + p.ownerURL(drill), "VEIN_PG_BIN=" + pgBin}, dump); err != nil {
			t.Fatalf("AC-60/drill %d: restore.sh refused the database roles.sql just made: %v\n%s", month, err, errOut)
		}
		if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(drill)})); err != nil {
			t.Fatalf("drill %d: migrate on the restored database: %v", month, err)
		}
		count, err := exec.Command(p.psql, p.ownerURL(drill), "-X", "-At", "-c", "SELECT count(*) FROM orgs").CombinedOutput()
		if err != nil || strings.TrimSpace(string(count)) != "1" {
			t.Errorf("AC-60/drill %d: the owner counts %q organisations (%v); the runbook says the count must be 1", month, count, err)
		}
		if out, err := adminPsql("-c", "SET ROLE "+p.owner, "-c", "DROP DATABASE "+drill); err != nil {
			t.Fatalf("AC-60/drill %d: the admin cannot drop the drill database through SET ROLE: %v\n%s", month, err, out)
		}
		var left bool
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", drill).Scan(&left); err != nil || left {
			t.Errorf("AC-60/drill %d: the drill database is still there after the drop (%v)", month, err)
		}
	}
}

// AC-60: every open question of Plan 6 but the decided first is listed
// before go-live with its recommended default, none is given as answered,
// and the go-live waits for the answers.
func TestAC60QATheOpenQuestionsComeFirstWithTheirDefaults(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/raw/2026-10-10-plan-6-open-questions-defaults.md")
	if err != nil {
		t.Fatal(err)
	}
	questions := regexp.MustCompile(`(?m)^(\d+)\. \*\*`).FindAllStringSubmatch(string(raw), -1)
	if len(questions) != 10 {
		t.Fatalf("the open questions file has %d questions, want 10", len(questions))
	}
	before := runbookSection(t, "### Before go live")
	flat := strings.Join(strings.Fields(before), " ")
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`open questions? (\d+)(?: and (\d+))?`).FindAllStringSubmatch(flat, -1) {
		listed[m[1]] = true
		if m[2] != "" {
			listed[m[2]] = true
		}
	}
	for _, q := range questions {
		if !listed[q[1]] {
			t.Errorf("AC-60/Before go live does not list open question %s", q[1])
		}
	}
	t.Run("AC-60/only question 1 is decided, and go-live waits for the rest", func(t *testing.T) {
		if strings.Count(flat, "Decided") != 1 || !strings.Contains(flat, "Decided**: AWS Asia Pacific (Thailand), `ap-southeast-7`") {
			t.Errorf("Before go live gives a decision other than the provider's")
		}
		for _, want := range []string{"still open", "Go-live waits until the user has answered each one", "recommendations, not answers"} {
			if !strings.Contains(flat, want) {
				t.Errorf("Before go live does not say %q", want)
			}
		}
	})
	t.Run("AC-60/each default is the open questions file's", func(t *testing.T) {
		for q, wants := range map[string][]string{
			"2":  {"US$40", "`t4g.small`", "single-zone `db.t4g.micro`", "US$60"},
			"4":  {"product owner holds the AWS root account and billing", "one named operator deploys", "shared operations mailbox", "GitHub repository's admin", "DNS account", "LINE channel"},
			"5":  {"14 days of point-in-time recovery", "7 dumps on the server", "35 days in the bucket", "PDPA"},
			"6":  {"four GitHub Actions", "pinned by commit SHA"},
			"7":  {"PostgreSQL project's apt repository"},
			"8":  {"recommended approving it"},
			"9":  {"EC2, RDS, S3, Secrets Manager, CloudWatch, Systems Manager, Route 53 health checks, SNS and Budgets"},
			"10": {"default yes"},
		} {
			for _, want := range wants {
				if !strings.Contains(flat, want) {
					t.Errorf("open question %s: Before go live does not carry %q", q, want)
				}
			}
		}
		if !strings.Contains(string(raw), "EC2, RDS, S3, Secrets Manager, CloudWatch, Systems Manager, Route 53 health checks, SNS and Budgets") {
			t.Error("the open questions file's list of services has changed; re-check open question 9")
		}
	})
}

// AC-60: each item VEIN-065 to VEIN-071 recorded for the go-live runbook
// is addressed in it.
func TestAC60QATheItemsLeftForGoLiveAreAddressed(t *testing.T) {
	goLive := strings.Join(strings.Fields(runbookSection(t, "## Go live")), " ")
	for item, want := range map[string]string{
		"VEIN-065: the admin's SET ROLE membership":       "keeps its `SET ROLE` membership",
		"VEIN-066: passwords in PGPASSFILE, not the URL":  "`owner.pgpass`",
		"VEIN-066: a restore drill is the stronger check": "This is the check that a dump is whole",
		"VEIN-067: HSTS from the first go-live":           "max-age=63072000",
		"VEIN-068: refusing a -dirty tree":                "no `-dirty`",
		"VEIN-068: pruning old releases":                  "`/opt/vein/releases`, and remove older ones",
		"VEIN-068: the first backup":                      "the first dump does not wait for 02:30",
		"VEIN-068: vein-backup sets no VEIN_PG_BIN":       "`VEIN_PG_BIN` stays unset",
		"VEIN-068: plain HTTP on :8080, Secure cookies":   "the pilot never serves that way",
		"VEIN-070: termination protection":                "--enable-termination-protection --stack-name vein-pilot",
		"VEIN-070: maintenance window next to the dump":   "outside 02:00 to 03:00 Bangkok time",
		"VEIN-071: a month not yet ended":                 "only once the month has ended",
		"VEIN-071: the hours before the monitor existed":  "marked partial",
		"VEIN-071: the 2-decimal rounding":                "rounded to 2 decimals",
		"VEIN-071: alarm drill and confirmation":          "not `PendingConfirmation`",
	} {
		if !strings.Contains(goLive, want) {
			t.Errorf("AC-60/%s: Go live does not carry %q", item, want)
		}
	}
	t.Run("AC-60/no postgres URL in the runbook carries a password (VEIN-066)", func(t *testing.T) {
		for _, m := range regexp.MustCompile(`postgres(?:ql)?://[^\s"'`+"`"+`]+`).FindAllString(qa072Readme(t), -1) {
			if u, err := url.Parse(m); err == nil && u.User != nil {
				if _, has := u.User.Password(); has {
					t.Errorf("the runbook's %s carries a password", m)
				}
			} else if regexp.MustCompile(`://[^/@]+:[^/@]+@`).MatchString(m) {
				t.Errorf("the runbook's %s carries a password", m)
			}
		}
	})
}

// AC-60: the monthly availability record is the path the open questions
// file, the plan and the story review expect, and the runbook records the
// line availability.sh prints for the month it is given.
func TestAC60QATheMonthlyRecordIsWhereTheStoryReviewLooks(t *testing.T) {
	const record = "docs/raw/<YYYY-MM>-pilot-availability.md"
	for _, doc := range []string{
		"../../../../docs/raw/2026-10-10-plan-6-open-questions-defaults.md",
		"../../../../docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md",
	} {
		raw, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), record) {
			t.Errorf("%s no longer names %s", doc, record)
		}
	}
	month := runbookSection(t, "### Every month")
	if !strings.Contains(month, "`"+record+"`") || !strings.Contains(month, "story review") {
		t.Errorf("AC-60/Every month does not record into %s for the story review", record)
	}
	other := regexp.MustCompile("docs/raw/[^`]*availability[^`]*").FindAllString(qa072Readme(t), -1)
	for _, p := range other {
		if p != record {
			t.Errorf("AC-60/the runbook names %s, not %s", p, record)
		}
	}
	if usage := qa072Usage(t, "aws/availability.sh"); !strings.HasPrefix(usage, "availability.sh YYYY-MM ") {
		t.Errorf("availability.sh takes %q; the record's <YYYY-MM> is its month", usage)
	}
}

// AC-60 and AC-62: the runbook names no secret, real address or
// credential: placeholders only.
func TestAC60QATheRunbookHoldsNoSecret(t *testing.T) {
	readme := qa072Readme(t)
	for what, re := range map[string]*regexp.Regexp{
		"an IPv4 address":      regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`),
		"an email address":     regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z.]{2,}`),
		"an AWS access key":    regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		"an AWS account ID":    regexp.MustCompile(`\b\d{12}\b`),
		"a presigned URL":      regexp.MustCompile(`X-Amz-(?:Signature|Credential)=`),
		"a real resource ID":   regexp.MustCompile(`\b(?:vpc|subnet|ami|i|sg)-[0-9a-f]{8,17}\b`),
		"a secret ARN":         regexp.MustCompile(`arn:aws:secretsmanager:[a-z0-9-]+:\d`),
		"a password on a line": regexp.MustCompile(`(?i)(?:PASSWORD|SECRET)=[^.\s<]+[^.\s]`),
		"a one-time code":      regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}\b`),
	} {
		for _, m := range re.FindAllString(readme, -1) {
			t.Errorf("the runbook holds %s: %q", what, m)
		}
	}
}

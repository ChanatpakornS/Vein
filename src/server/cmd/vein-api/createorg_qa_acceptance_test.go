package main

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// processRun is a finished run of main in a child process.
type processRun struct {
	stdout, stderr string
	exitCode       int
}

// runMainProcess runs the test binary as a child that runs main with args and
// only the VEIN_ variables in vars, and returns what it printed and its exit
// status.
func runMainProcess(t *testing.T, args []string, vars map[string]string) processRun {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "VEIN_") {
			env = append(env, kv)
		}
	}
	for k, v := range vars {
		env = append(env, k+"="+v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = append(env, mainChildEnv+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("vein-api %q did not exit within %v", args, waitLimit)
	}
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("vein-api %q: %v", args, err)
	}
	return processRun{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

// processCodeLine matches the code line of a real run, whose expiry depends
// on the clock.
var processCodeLine = regexp.MustCompile(`(?m)^One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5}) \(valid until (\S+)\)$`)

func TestAC09TheCreateOrgProcessPrintsTheCodeOnStdoutOnlyAndExitsZero(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	appURL := pool.Config().ConnString()
	slug := "qa-" + randomHexString(t, 5)
	args := []string{"create-org", "-name", "Wattana Hospital", "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", "Somchai Jaidee"}
	before := time.Now()
	r := runMainProcess(t, args, map[string]string{"VEIN_DATABASE_URL": appURL, "VEIN_BASE_DOMAIN": "vein.example"})
	if r.exitCode != 0 || r.stderr != "" {
		t.Fatalf("create-org exit %d, stderr %q; want exit 0 and nothing on stderr", r.exitCode, r.stderr)
	}
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if len(lines) != 3 || lines[0] != "Created Wattana Hospital at "+slug+".vein.example." ||
		lines[1] != "First Org Admin: Somchai Jaidee (staff ID A0001)" {
		t.Errorf("stdout = %q, want the address, the Org Admin and the code on three lines", r.stdout)
	}
	m := processCodeLine.FindStringSubmatch(r.stdout)
	if m == nil {
		t.Fatalf("stdout = %q, want a one-time code line", r.stdout)
	}
	expires, err := time.Parse(time.RFC3339, m[2])
	if err != nil {
		t.Fatalf("expiry %q: %v", m[2], err)
	}
	if lo, hi := before.Add(72*time.Hour-time.Second), time.Now().Add(72*time.Hour+time.Second); expires.Before(lo) || expires.After(hi) {
		t.Errorf("code valid until %v, want 72 hours after the run", expires)
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("AC-09/the code from the real process signs the first person in", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, orgID, func(tx pgx.Tx) error {
			_, err := auth.SignInWithCode(ctx, tx, auth.DefaultHasher, "A0001", m[1], time.Now())
			return err
		})
		if err != nil {
			t.Errorf("sign in with the printed code: %v", err)
		}
	})

	t.Run("AC-09/the code is stored only as a hash", func(t *testing.T) {
		testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
			bare := strings.ReplaceAll(m[1], "-", "")
			var n int
			err := tx.QueryRow(ctx, `SELECT count(*) FROM credentials c
				WHERE strpos(upper(row_to_json(c)::text), $1) > 0 OR strpos(upper(row_to_json(c)::text), $2) > 0`, m[1], bare).Scan(&n)
			if err != nil {
				return err
			}
			if n != 0 {
				t.Error("the credentials row holds the one-time code in plain text")
			}
			return nil
		})
	})

	t.Run("AC-09/a second run with the same slug exits 1 and prints no code", func(t *testing.T) {
		r := runMainProcess(t, args, map[string]string{"VEIN_DATABASE_URL": appURL})
		if r.exitCode != 1 || r.stdout != "" || r.stderr != "vein-api: create-org: -slug is already used by another organisation\n" {
			t.Errorf("rerun: exit %d, stdout %q, stderr %q; want exit 1, nothing on stdout, the taken-slug refusal",
				r.exitCode, r.stdout, r.stderr)
		}
	})
}

func TestAC09TheCreateOrgProcessRefusesWithoutEchoingTheConnectionURL(t *testing.T) {
	pool := testdb.New(t)
	appURL := pool.Config().ConnString()
	u, err := url.Parse(appURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(u.User.Username(), "s3cret-qa")
	wrongPassword := u.String()
	fresh := "qa-" + randomHexString(t, 5)
	ok := []string{"create-org", "-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann"}
	tests := []struct {
		name string
		args []string
		vars map[string]string
		want string // the start of stderr after "vein-api: "
	}{
		{"no VEIN_DATABASE_URL", ok, nil, "VEIN_DATABASE_URL is required\n"},
		{"a wrong database password", ok, map[string]string{"VEIN_DATABASE_URL": wrongPassword}, "open app database: "},
		{"a pasted URL as a flag", []string{"create-org", "-postgres://vein:s3cret-qa@db.example/vein"},
			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: argument 2 is not one of its flags, which are "},
		{"a pasted URL as the slug", []string{"create-org", "-name", "X", "-slug", "postgres://vein:s3cret-qa@db.example/vein", "-admin-staff-id", "A1", "-admin-name", "Ann"},
			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: -slug must be "},
		{"a pasted URL as an extra argument", append(append([]string{}, ok...), "postgres://vein:s3cret-qa@db.example/vein"),
			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: argument 10 is unexpected; create-org takes flags only"},
		{"-h", []string{"create-org", "-h"}, map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: usage: "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := runMainProcess(t, tc.args, tc.vars)
			if r.exitCode != 1 || r.stdout != "" {
				t.Errorf("exit %d, stdout %q; want exit 1 and nothing on stdout", r.exitCode, r.stdout)
			}
			if !strings.HasPrefix(r.stderr, "vein-api: "+tc.want) || strings.Count(r.stderr, "\n") != 1 {
				t.Errorf("stderr = %q, want one line starting %q", r.stderr, "vein-api: "+tc.want)
			}
			if strings.Contains(r.stderr, "s3cret") || strings.Contains(r.stderr, "postgres://") || strings.Contains(r.stderr, "postgresql://") {
				t.Errorf("stderr echoes a connection URL or password: %q", r.stderr)
			}
		})
	}
	if _, err := org.IDBySlug(context.Background(), pool, fresh); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("an organisation at %s exists after the refusals (%v)", fresh, err)
	}
}

func TestAC06CreateOrgRollsBackWhenALaterStepRefuses(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	long := func(n int) string { return strings.Repeat("x", n) }
	tests := []struct {
		name  string
		extra []string
		staff string
		want  string
	}{
		{"an empty -track, after the org is inserted", []string{"-track", ""}, "A1", "create-org: -name, -admin-name, -track and -rank need"},
		{"a -rank of 201 characters", []string{"-rank", long(201)}, "A1", "create-org: -name, -admin-name, -track and -rank need"},
		{"a staff ID of 65 characters, after the track is created", nil, long(65), "create-org: -admin-staff-id must be"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			slug := "qa-" + randomHexString(t, 5)
			args := append([]string{"-name", "X", "-slug", slug, "-admin-staff-id", tc.staff, "-admin-name", "Ann"}, tc.extra...)
			var out bytes.Buffer
			err := createOrg(ctx, args, env, &out, createdAt)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) || out.Len() != 0 {
				t.Errorf("create-org = %v, output %q; want an error starting %q and no output", err, out.String(), tc.want)
			}
			if _, err := org.IDBySlug(ctx, pool, slug); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("an organisation at %s exists after the refusal (%v)", slug, err)
			}
		})
	}

	t.Run("names of 200 characters and a staff ID of 64 are accepted", func(t *testing.T) {
		slug := "qa-" + randomHexString(t, 5)
		args := []string{"-name", long(200), "-slug", slug, "-admin-staff-id", long(64), "-admin-name", long(200),
			"-track", long(200), "-rank", long(200)}
		if err := createOrg(ctx, args, env, new(bytes.Buffer), createdAt); err != nil {
			t.Fatalf("create-org at the limits: %v", err)
		}
	})
}

func TestAC50CreateOrgEventsNameTheOperatorTargetsAndNoBefore(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slug := "qa-" + randomHexString(t, 5)
	env := envOf(map[string]string{"VEIN_DATABASE_URL": pool.Config().ConnString()})
	if err := createOrg(ctx, []string{"-name", "Audit Org", "-slug", slug, "-admin-staff-id", "B7", "-admin-name", "Ben",
		"-track", "Nursing", "-rank", "RN"}, env, new(bytes.Buffer), createdAt); err != nil {
		t.Fatal(err)
	}
	orgID, err := org.IDBySlug(ctx, pool, slug)
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		var root, trackID, personID, assignmentID string
		if err := tx.QueryRow(ctx, `SELECT u.id::text, t.id::text, p.id::text, ra.id::text
			FROM units u, tracks t, persons p, role_assignments ra WHERE u.parent_id IS NULL`).
			Scan(&root, &trackID, &personID, &assignmentID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT action, actor_kind, actor_person_id IS NULL, target_type, coalesce(target_id::text, ''),
			target_label, coalesce(scope_unit_id::text, ''), before IS NULL, after IS NOT NULL
			FROM audit_events ORDER BY occurred_at`)
		if err != nil {
			return err
		}
		type ev struct {
			action, actor            string
			noActorPerson            bool
			ttype, tid, label, scope string
			noBefore, hasAfter       bool
		}
		got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) {
			var e ev
			err := r.Scan(&e.action, &e.actor, &e.noActorPerson, &e.ttype, &e.tid, &e.label, &e.scope, &e.noBefore, &e.hasAfter)
			return e, err
		})
		if err != nil {
			return err
		}
		want := []ev{
			{"org.created", "operator", true, "org", orgID, "Audit Org", root, true, true},
			{"track.created", "operator", true, "track", trackID, "Nursing", root, true, true},
			{"person.created", "operator", true, "person", personID, "Ben", root, true, true},
			{"role.assigned", "operator", true, "role_assignment", assignmentID, "Ben", root, true, true},
			{"person.invited", "operator", true, "person", personID, "Ben", root, true, true},
		}
		if len(got) != len(want) {
			t.Fatalf("audit events = %+v, want %+v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("AC-50/event %d = %+v, want %+v", i, got[i], want[i])
			}
		}
		var ranks string
		if err := tx.QueryRow(ctx, "SELECT after->>'ranks' FROM audit_events WHERE action = 'track.created'").Scan(&ranks); err != nil {
			return err
		}
		if ranks != `["RN"]` {
			t.Errorf("AC-50/track.created ranks = %q, want %q", ranks, `["RN"]`)
		}
		return nil
	})
}

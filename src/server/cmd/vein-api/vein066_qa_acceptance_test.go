package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa066Snapshot is, per table of the public schema, a digest of every row,
// read as the owner, whom row-level security does not restrict.
func qa066Snapshot(t *testing.T, owner *pgxpool.Pool) map[string]string {
	t.Helper()
	ctx := context.Background()
	rows, err := owner.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	snap := map[string]string{}
	for _, table := range tables {
		id := pgx.Identifier{"public", table}.Sanitize()
		var n int
		var digest *string
		if err := owner.QueryRow(ctx, "SELECT count(*)::int, md5(string_agg(r::text, E'\\n' ORDER BY r::text)) FROM "+id+" r").
			Scan(&n, &digest); err != nil {
			t.Fatalf("snapshot %s: %v", table, err)
		}
		d := ""
		if digest != nil {
			d = *digest
		}
		snap[table] = fmt.Sprintf("%d rows, md5 %s", n, d)
	}
	return snap
}

// qa066Strings runs q as owner and returns its single text column.
func qa066Strings(t *testing.T, owner *pgxpool.Pool, q string) []string {
	t.Helper()
	rows, err := owner.Query(context.Background(), q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return out
}

// The security shape of a database: row-level security per table, the
// policies, the table owners, and every privilege on its tables, sequences,
// functions and schema, and the default privileges. Each privilege list is
// sorted, and a NULL list, which means the owner's default, is written out,
// so the same privileges compare equal however they are stored.
var qa066SecurityQueries = map[string]string{
	"rls": `SELECT c.relname || ' rls=' || c.relrowsecurity || ' force=' || c.relforcerowsecurity
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') ORDER BY 1`,
	"policies": `SELECT tablename || ' ' || policyname || ' ' || permissive || ' ' || array_to_string(roles, ',') || ' ' || cmd
			|| ' using=' || coalesce(qual, '') || ' check=' || coalesce(with_check, '')
		FROM pg_policies WHERE schemaname = 'public' ORDER BY 1`,
	"owners": `SELECT c.relname || ' ' || c.relkind::text || ' ' || pg_get_userbyid(c.relowner) || ' '
			|| (SELECT string_agg(a::text, ',' ORDER BY a::text) FROM unnest(coalesce(c.relacl, acldefault('r', c.relowner))) a)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' ORDER BY 1`,
	"functions": `SELECT p.oid::regprocedure::text || ' ' || pg_get_userbyid(p.proowner) || ' secdef=' || p.prosecdef
			|| ' ' || (SELECT string_agg(a::text, ',' ORDER BY a::text) FROM unnest(coalesce(p.proacl, acldefault('f', p.proowner))) a)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname = 'public' ORDER BY 1`,
	"schema": `SELECT nspname || ' ' || pg_get_userbyid(nspowner) || ' ' || (SELECT string_agg(a::text, ',' ORDER BY a::text) FROM unnest(coalesce(nspacl, acldefault('n', nspowner))) a)
		FROM pg_namespace WHERE nspname = 'public'`,
	"defaults": `SELECT pg_get_userbyid(defaclrole) || ' ' || defaclobjtype::text || ' '
			|| (SELECT string_agg(a::text, ',' ORDER BY a::text) FROM unnest(defaclacl) a)
		FROM pg_default_acl ORDER BY 1`,
}

// qa066Run runs a shell script and returns its exit code as well.
func qa066Run(t *testing.T, script string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	out, errOut, err := runScript(t, script, env, args...)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out, errOut, 0
	case errors.As(err, &exit):
		return out, errOut, exit.ExitCode()
	default:
		t.Fatalf("run %s: %v", script, err)
		return "", "", -1
	}
}

// qa066Names lists a directory's entry names, sorted.
func qa066Names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

// qa066Touch creates empty files named names in dir.
func qa066Touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// qa066Recorder writes a program that appends its first argument to a file
// and exits with code, and returns the program's path and the file's.
func qa066Recorder(t *testing.T, code string) (program, record string) {
	t.Helper()
	dir := t.TempDir()
	program, record = filepath.Join(dir, "upload"), filepath.Join(dir, "record")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho \"$1\" >> "+record+"\nexit "+code+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return program, record
}

// qa066Objects counts the relations outside the system schemas, as
// restore.sh's emptiness check does, plus the functions and schemas, so an
// empty database counts 0.
func qa066Objects(t *testing.T, ownerURL string) int {
	t.Helper()
	pool, err := db.Open(context.Background(), ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%')
		     + (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname NOT IN ('pg_catalog', 'information_schema'))`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// AC-60, the part VEIN-066 covers, as QA reads the plan's Task 3: a backup
// of a database holding two organisations restores into an empty one with
// every row and the same row-level security, privileges and policies;
// vein-api serves it, each organisation seeing only its own rows; and the
// scripts refuse what would lose or merge data, or report a broken dump as
// whole.
func TestAC60QABackupRestoresEveryOrganisationUnderRowLevelSecurity(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	for _, tool := range []string{"pg_restore", "psql"} {
		if filepath.Dir(pgTool(t, admin, tool)) != pgBin {
			t.Fatalf("pg_dump and %s come from different directories", tool)
		}
	}

	source := p.database(t, admin)
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(source)})); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	codeRE := regexp.MustCompile(`One-time code: ([0-9A-Z]{5}-[0-9A-Z]{5})`)
	sourceEnv := envOf(map[string]string{"VEIN_DATABASE_URL": p.appURL(source)})
	newOrg := func(name, slug, adminName string) string {
		var out bytes.Buffer
		if err := createOrg(ctx, []string{"-name", name, "-slug", slug, "-admin-staff-id", "A0001", "-admin-name", adminName},
			sourceEnv, &out, time.Now()); err != nil {
			t.Fatalf("create-org %s: %v", slug, err)
		}
		m := codeRE.FindStringSubmatch(out.String())
		if m == nil {
			t.Fatalf("create-org printed %q, want a one-time code", out.String())
		}
		return m[1]
	}
	codeA := newOrg("Wattana Hospital", "wattana", "Somchai Jaidee")
	codeB := newOrg("Siriraj Hospital", "siriraj", "Malee Srisuk")

	sourceOwner, err := db.Open(ctx, p.ownerURL(source))
	if err != nil {
		t.Fatal(err)
	}
	defer sourceOwner.Close()
	before := qa066Snapshot(t, sourceOwner)
	beforeSecurity := map[string][]string{}
	for k, q := range qa066SecurityQueries {
		beforeSecurity[k] = qa066Strings(t, sourceOwner, q)
	}

	dir := t.TempDir()
	// Eight older dumps and two files that are not dumps; the default
	// VEIN_BACKUP_KEEP of 7 keeps the six newest older ones and the new one.
	var olds []string
	for d := 1; d <= 8; d++ {
		olds = append(olds, fmt.Sprintf("vein-202601%02dT000000Z.dump", d))
	}
	qa066Touch(t, dir, olds...)
	qa066Touch(t, dir, "notes.txt", "vein-latest.dump")
	env := []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_BACKUP_DIR=" + dir, "VEIN_PG_BIN=" + pgBin, "VEIN_BACKUP_KEEP="}
	out, errOut, code := qa066Run(t, backupScript, env)
	if code != 0 {
		t.Fatalf("backup.sh = exit %d\n%s", code, errOut)
	}
	dump := strings.TrimSpace(out)

	t.Run("AC-60/the default VEIN_BACKUP_KEEP keeps the newest 7 dumps and leaves other files alone", func(t *testing.T) {
		want := append(append([]string{}, olds[2:]...), filepath.Base(dump), "notes.txt", "vein-latest.dump")
		slices.Sort(want)
		if got := qa066Names(t, dir); !slices.Equal(got, want) {
			t.Errorf("backup dir holds %q, want %q", got, want)
		}
		if filepath.Dir(dump) != dir || !regexp.MustCompile(`^vein-\d{8}T\d{6}Z\.dump$`).MatchString(filepath.Base(dump)) {
			t.Errorf("backup.sh printed %q, want %s/vein-<UTC time>.dump", dump, dir)
		}
	})

	restored := p.database(t, admin)
	if _, errOut, code := qa066Run(t, restoreScript, []string{"VEIN_RESTORE_URL=" + p.ownerURL(restored), "VEIN_PG_BIN=" + pgBin}, dump); code != 0 {
		t.Fatalf("restore.sh = exit %d\n%s", code, errOut)
	}
	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(restored)})); err != nil {
		t.Fatalf("migrate on the restored database: %v", err)
	}
	restoredOwner, err := db.Open(ctx, p.ownerURL(restored))
	if err != nil {
		t.Fatal(err)
	}
	defer restoredOwner.Close()

	t.Run("AC-60/every table holds exactly the rows of both organisations that the backup held", func(t *testing.T) {
		after := qa066Snapshot(t, restoredOwner)
		if len(after) == 0 || len(after) != len(before) {
			t.Errorf("restored %d tables, the source had %d", len(after), len(before))
		}
		for table, want := range before {
			if got := after[table]; got != want {
				t.Errorf("table %s restored as %s, want %s", table, got, want)
			}
		}
		var orgs int
		if err := restoredOwner.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&orgs); err != nil || orgs != 2 {
			t.Errorf("restored orgs = %d, %v; want 2", orgs, err)
		}
	})

	t.Run("AC-60/row-level security, policies, owners and privileges are as they were", func(t *testing.T) {
		for k, q := range qa066SecurityQueries {
			if got := qa066Strings(t, restoredOwner, q); !slices.Equal(got, beforeSecurity[k]) {
				t.Errorf("%s restored as\n%q\nwant\n%q", k, got, beforeSecurity[k])
			}
		}
		var unprotected []string
		for _, line := range qa066Strings(t, restoredOwner, qa066SecurityQueries["rls"]) {
			if strings.Contains(line, "rls=false") {
				unprotected = append(unprotected, line)
			}
		}
		t.Logf("tables without row-level security, in source and restore alike: %q", unprotected)
	})

	app, err := db.OpenApp(ctx, p.appURL(restored))
	if err != nil {
		t.Fatalf("OpenApp as vein_app on the restored database: %v", err)
	}
	defer app.Close()
	idA, errA := org.IDBySlug(ctx, app, "wattana")
	idB, errB := org.IDBySlug(ctx, app, "siriraj")
	if errA != nil || errB != nil {
		t.Fatalf("restored organisations: %v, %v", errA, errB)
	}

	t.Run("AC-60/as vein_app each organisation sees only its own rows, and no organisation sees none", func(t *testing.T) {
		for _, c := range []struct{ id, other, admin string }{{idA, idB, "Somchai Jaidee"}, {idB, idA, "Malee Srisuk"}} {
			testdb.InOrg(t, app, c.id, func(tx pgx.Tx) error {
				for _, table := range []string{"persons", "audit_events", "memberships"} {
					var own, foreign int
					if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE org_id = $1), count(*) FILTER (WHERE org_id <> $1) FROM "+table,
						c.id).Scan(&own, &foreign); err != nil {
						t.Errorf("%s in %s: %v", table, c.id, err)
						continue
					}
					if foreign != 0 {
						t.Errorf("%s: organisation %s sees %d rows of another", table, c.id, foreign)
					}
					if table != "memberships" && own == 0 {
						t.Errorf("%s: organisation %s sees none of its own rows", table, c.id)
					}
				}
				var orgs int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&orgs); err != nil || orgs != 1 {
					t.Errorf("orgs seen in %s = %d, %v; want 1", c.id, orgs, err)
				}
				var names []string
				rows, err := tx.Query(ctx, "SELECT name FROM persons ORDER BY name")
				if err == nil {
					names, err = pgx.CollectRows(rows, pgx.RowTo[string])
				}
				if err != nil || !slices.Equal(names, []string{c.admin}) {
					t.Errorf("persons seen in %s = %q, %v; want %q", c.id, names, err, c.admin)
				}
				return nil
			})
		}
		// Outside an organisation's transaction vein_app reads no row.
		var n int
		if err := app.QueryRow(ctx, "SELECT count(*) FROM persons").Scan(&n); err == nil && n != 0 {
			t.Errorf("vein_app outside an organisation reads %d persons; want none", n)
		}
		// And it cannot write another organisation's row from inside one.
		err := testdb.InOrgRolledBack(t, app, idA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE persons SET name = 'x' WHERE org_id = $1", idB)
			if err != nil {
				return err
			}
			var changed int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM persons WHERE name = 'x'").Scan(&changed); err != nil {
				return err
			}
			if changed != 0 {
				t.Errorf("organisation A changed %d of B's persons", changed)
			}
			return nil
		})
		_ = err // a refusal or zero rows are both isolation
	})

	t.Run("AC-60/vein-api serves the restored database: each admin signs in at their own subdomain only", func(t *testing.T) {
		addr, _, _ := startServe(t, envOf(map[string]string{
			"VEIN_DATABASE_URL": p.appURL(restored), "VEIN_BASE_DOMAIN": "vein.example", "VEIN_ADDR": "127.0.0.1:0",
		}))
		newBrowser := func(slug string) *browser {
			b := &browser{t: t, addr: addr, host: slug + ".vein.example", client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}}}
			t.Cleanup(b.client.CloseIdleConnections)
			return b
		}
		health := newBrowser("wattana")
		health.expect(http.MethodGet, "/healthz", nil, http.StatusOK)

		// The one-time code for one organisation does not sign in at the other.
		wrong := newBrowser("siriraj")
		if resp, raw := wrong.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": codeA}); resp.StatusCode == http.StatusOK {
			t.Errorf("wattana's code signed in at siriraj: %s", raw)
		}
		for _, c := range []struct{ slug, code, own, other string }{
			{"wattana", codeA, "Somchai Jaidee", "Malee Srisuk"}, {"siriraj", codeB, "Malee Srisuk", "Somchai Jaidee"},
		} {
			b := newBrowser(c.slug)
			b.expect(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "A0001", "code": c.code}, http.StatusOK)
			b.expect(http.MethodPut, "/api/v1/session/password", map[string]string{"password": "correct horse 1"}, http.StatusOK)
			_, raw := b.expect(http.MethodGet, "/api/v1/people", nil, http.StatusOK)
			if !strings.Contains(string(raw), c.own) || strings.Contains(string(raw), c.other) {
				t.Errorf("GET /api/v1/people at %s = %s; want %s and not %s", c.slug, raw, c.own, c.other)
			}
		}
	})

	restoreInto := func(t *testing.T, database, dumpFile string, env ...string) (string, int) {
		t.Helper()
		_, errOut, code := qa066Run(t, restoreScript,
			append([]string{"VEIN_RESTORE_URL=" + p.ownerURL(database), "VEIN_PG_BIN=" + pgBin}, env...), dumpFile)
		return errOut, code
	}

	t.Run("AC-60/a second restore into the restored database is refused and changes nothing", func(t *testing.T) {
		// Signing in above has written sessions, so compare with now.
		now := qa066Snapshot(t, restoredOwner)
		errOut, code := restoreInto(t, restored, dump)
		if code == 0 || !strings.Contains(errOut, "not empty") {
			t.Errorf("restore.sh into a full database = exit %d, %s; want it refused", code, errOut)
		}
		after := qa066Snapshot(t, restoredOwner)
		for table, want := range now {
			if after[table] != want {
				t.Errorf("table %s changed by a refused restore: %s, want %s", table, after[table], want)
			}
		}
	})

	t.Run("AC-60/a database holding one stray table is refused and the dump is not merged in", func(t *testing.T) {
		target := p.database(t, admin)
		owner, err := db.Open(ctx, p.ownerURL(target))
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		if _, err := owner.Exec(ctx, "CREATE TABLE stray (x int)"); err != nil {
			t.Fatal(err)
		}
		errOut, code := restoreInto(t, target, dump)
		if code == 0 || !strings.Contains(errOut, "not empty") {
			t.Errorf("restore.sh into a database with a table = exit %d, %s; want it refused", code, errOut)
		}
		var migrations *string
		if err := owner.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations')::text").Scan(&migrations); err != nil || migrations != nil {
			t.Errorf("schema_migrations after the refusal = %v, %v; want none", migrations, err)
		}
	})

	t.Run("AC-60/a database holding only a stray function is refused", func(t *testing.T) {
		target := p.database(t, admin)
		owner, err := db.Open(ctx, p.ownerURL(target))
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		if _, err := owner.Exec(ctx, "CREATE FUNCTION public.stray() RETURNS int LANGUAGE sql AS 'SELECT 1'"); err != nil {
			t.Fatal(err)
		}
		errOut, code := restoreInto(t, target, dump)
		if code == 0 {
			var tables int
			_ = owner.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tables)
			t.Errorf("restore.sh into a database holding a function = exit 0, and merged %d tables in beside it; "+
				"the plan says it refuses a database that holds anything", tables)
		} else if !strings.Contains(errOut, "not empty") {
			t.Logf("refused with exit %d: %s", code, errOut)
		}
	})

	t.Run("AC-60/a truncated dump fails the restore and leaves the target empty", func(t *testing.T) {
		raw, err := os.ReadFile(dump)
		if err != nil {
			t.Fatal(err)
		}
		cut := filepath.Join(t.TempDir(), "cut.dump")
		if err := os.WriteFile(cut, raw[:len(raw)*2/3], 0o600); err != nil {
			t.Fatal(err)
		}
		target := p.database(t, admin)
		errOut, code := restoreInto(t, target, cut)
		if code == 0 {
			t.Errorf("restore.sh of a truncated dump = exit 0, %s; want it to fail", errOut)
		}
		if n := qa066Objects(t, p.ownerURL(target)); n != 0 {
			t.Errorf("a failed restore left %d objects; want the target empty", n)
		}
	})

	t.Run("AC-60/a file that is not a dump, or no file, fails the restore and leaves the target empty", func(t *testing.T) {
		junk := filepath.Join(t.TempDir(), "junk.dump")
		if err := os.WriteFile(junk, []byte("PGDMP this is not a dump"), 0o600); err != nil {
			t.Fatal(err)
		}
		target := p.database(t, admin)
		for _, f := range []string{junk, filepath.Join(t.TempDir(), "missing.dump")} {
			if errOut, code := restoreInto(t, target, f); code == 0 {
				t.Errorf("restore.sh %s = exit 0, %s; want it to fail", filepath.Base(f), errOut)
			}
		}
		if n := qa066Objects(t, p.ownerURL(target)); n != 0 {
			t.Errorf("failed restores left %d objects; want the target empty", n)
		}
	})

	t.Run("AC-60/restore.sh without its dump argument or URL, or without psql, refuses", func(t *testing.T) {
		target := p.database(t, admin)
		if _, errOut, code := qa066Run(t, restoreScript, []string{"VEIN_RESTORE_URL=" + p.ownerURL(target), "VEIN_PG_BIN=" + pgBin}); code != 2 || !strings.Contains(errOut, "usage") {
			t.Errorf("restore.sh with no argument = exit %d, %s; want 2 and the usage", code, errOut)
		}
		if _, errOut, code := qa066Run(t, restoreScript, []string{"VEIN_RESTORE_URL=", "VEIN_PG_BIN=" + pgBin}, dump); code == 0 || !strings.Contains(errOut, "VEIN_RESTORE_URL") {
			t.Errorf("restore.sh without VEIN_RESTORE_URL = exit %d, %s; want it refused naming the variable", code, errOut)
		}
		empty := t.TempDir()
		if _, errOut, code := qa066Run(t, restoreScript, []string{"VEIN_RESTORE_URL=" + p.ownerURL(target), "VEIN_PG_BIN=" + empty}, dump); code == 0 || !strings.Contains(errOut, "psql") {
			t.Errorf("restore.sh without psql = exit %d, %s; want it to fail naming psql", code, errOut)
		}
		if n := qa066Objects(t, p.ownerURL(target)); n != 0 {
			t.Errorf("refused restores left %d objects", n)
		}
	})

	t.Run("AC-60/VEIN_BACKUP_KEEP=1 keeps only the new dump", func(t *testing.T) {
		d := t.TempDir()
		qa066Touch(t, d, "vein-20260101T000000Z.dump", "vein-20260102T000000Z.dump")
		out, errOut, code := qa066Run(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_BACKUP_DIR=" + d,
			"VEIN_PG_BIN=" + pgBin, "VEIN_BACKUP_KEEP=1"})
		if code != 0 {
			t.Fatalf("backup.sh = exit %d, %s", code, errOut)
		}
		if got := qa066Names(t, d); !slices.Equal(got, []string{filepath.Base(strings.TrimSpace(out))}) {
			t.Errorf("backup dir holds %q, want only the new dump", got)
		}
	})

	t.Run("AC-60/a failing upload is reported (behaviour the plan does not define)", func(t *testing.T) {
		d := t.TempDir()
		upload, record := qa066Recorder(t, "3")
		out, errOut, code := qa066Run(t, backupScript, []string{"VEIN_MIGRATE_URL=" + p.ownerURL(source), "VEIN_BACKUP_DIR=" + d,
			"VEIN_PG_BIN=" + pgBin, "VEIN_BACKUP_UPLOAD=" + upload, "VEIN_BACKUP_KEEP="})
		got, _ := os.ReadFile(record)
		t.Logf("backup.sh with an upload that exits 3: exit %d, stdout %q, stderr %q, upload called with %q, dir %q",
			code, out, errOut, got, qa066Names(t, d))
	})
}

// AC-60: backup.sh refuses, before or instead of dumping, what would leave
// a bad or missing backup looking good, and says why.
func TestAC60QABackupFailsClearlyAndLeavesNoDump(t *testing.T) {
	admin := testdb.Admin(t)
	pgBin := filepath.Dir(pgTool(t, admin, "pg_dump"))
	olds := []string{"vein-20260101T000000Z.dump", "vein-20260102T000000Z.dump", "vein-20260103T000000Z.dump"}

	// check runs backup.sh with KEEP=1 over three older dumps and an upload
	// that records its call, and asserts it fails, says want, leaves the
	// older dumps alone, writes nothing, and uploads nothing.
	check := func(t *testing.T, want string, env ...string) int {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "backups")
		qa066Touch(t, dir, olds...)
		upload, record := qa066Recorder(t, "0")
		base := []string{"VEIN_BACKUP_DIR=" + dir, "VEIN_BACKUP_KEEP=1", "VEIN_BACKUP_UPLOAD=" + upload, "VEIN_PG_BIN=" + pgBin}
		out, errOut, code := qa066Run(t, backupScript, append(base, env...))
		if code == 0 {
			t.Errorf("backup.sh = exit 0, stdout %q; want it to fail", out)
		}
		if !strings.Contains(errOut, want) {
			t.Errorf("backup.sh said %q; want it to mention %q", errOut, want)
		}
		if strings.TrimSpace(out) != "" {
			t.Errorf("backup.sh printed %q on stdout; a failure must not print a dump path", out)
		}
		if got := qa066Names(t, dir); !slices.Equal(got, olds) {
			t.Errorf("backup dir holds %q after the failure, want only the older dumps %q", got, olds)
		}
		if _, err := os.Stat(record); err == nil {
			got, _ := os.ReadFile(record)
			t.Errorf("a failed backup handed %q to VEIN_BACKUP_UPLOAD", got)
		}
		return code
	}

	t.Run("AC-60/without VEIN_MIGRATE_URL", func(t *testing.T) {
		check(t, "VEIN_MIGRATE_URL is required", "VEIN_MIGRATE_URL=")
	})

	t.Run("AC-60/a server that is not there", func(t *testing.T) {
		check(t, "127.0.0.1", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein?connect_timeout=5")
	})

	t.Run("AC-60/a URL that is not a URL", func(t *testing.T) {
		check(t, "pg_dump", "VEIN_MIGRATE_URL=postgres://[not a url")
	})

	t.Run("AC-60/without pg_dump", func(t *testing.T) {
		check(t, "pg_dump", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_PG_BIN="+t.TempDir())
	})

	for _, keep := range []string{"0", "-1", "abc", "1.5", "7 "} {
		t.Run("AC-60/VEIN_BACKUP_KEEP="+keep+" is refused before any dump", func(t *testing.T) {
			if code := check(t, "VEIN_BACKUP_KEEP", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_BACKUP_KEEP="+keep); code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
		})
	}

	t.Run("AC-60/a pg_dump that dies part way leaves no file that looks whole", func(t *testing.T) {
		fake := t.TempDir()
		script := "#!/bin/sh\nfor a; do case $a in --file=*) f=${a#--file=};; esac; done\n" +
			"printf 'PGDMP partial' > \"$f\"\necho 'pg_dump: error: connection lost' >&2\nexit 1\n"
		if err := os.WriteFile(filepath.Join(fake, "pg_dump"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		check(t, "connection lost", "VEIN_MIGRATE_URL=postgres://vein@127.0.0.1:1/vein", "VEIN_PG_BIN="+fake)
	})
}

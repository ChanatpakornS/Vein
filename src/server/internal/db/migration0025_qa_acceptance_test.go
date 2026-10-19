package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0025Cases is how many cases testdata/migration0025_cases.sql
// reports, besides its total: 1 to 39. Case 40 is this test's own.
const migration0025Cases = 39

// migration0025 is the migration under test.
const migration0025 = "0025_erase_audit_reasons"

// TestAC65Migration0025Cases runs the sql-tester's case list for
// 0025_erase_audit_reasons.sql in a scratch database: part one
// (testdata/migration0025_before.sql) at 0024, which commits fixtures and
// audit events from before 0025; then 0025 by the migrator; then part two
// (testdata/migration0025_cases.sql) on the same session, which reports
// every case of both parts and ends in ROLLBACK. Every case must report
// PASS, and each case's name starts with the acceptance criterion it proves.
func TestAC65Migration0025Cases(t *testing.T) {
	before, err := os.ReadFile("testdata/migration0025_before.sql")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := os.ReadFile("testdata/migration0025_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(db.Migrations, "migrations/"+migration0025+".sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	admin := testdb.Admin(t)
	pool, _ := scratchDatabase(t, admin, parseURL(t, admin.Config().ConnString()))
	if err := db.MigrateFS(ctx, pool, migrationsUpTo(t, "0024_roster_change_notices")); err != nil {
		t.Fatalf("migrate to 0024: %v", err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Conn().PgConn().Exec(ctx, string(before)).ReadAll(); err != nil {
		t.Fatalf("part one stopped: %v", err)
	}
	if err := db.MigrateFS(ctx, pool, db.Migrations); err != nil {
		t.Fatalf("migrate to the head: %v", err)
	}

	results, err := conn.Conn().PgConn().Exec(ctx, string(cases)).ReadAll()
	if err != nil {
		t.Fatalf("part two stopped: %v", err)
	}
	reported := 0
	names := map[string]int{}
	var total []string
	for _, r := range results {
		for _, row := range r.Rows {
			// n, name, expected, actual, result: the script's report.
			if len(row) != 5 {
				continue
			}
			n, name, expected, actual, verdict := string(row[0]), string(row[1]), string(row[2]), string(row[3]), string(row[4])
			if n == "9999" {
				total = []string{expected, actual, verdict}
				continue
			}
			reported++
			names[name]++
			ac, _, ok := strings.Cut(name, " ")
			if !ok || ac != "AC-65" {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0025 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	if reported != migration0025Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0025Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid part two's erasures, scratch tables and the role it
	// switched to.
	var unchanged bool
	var role string
	if err := conn.QueryRow(ctx, `SELECT (SELECT d FROM digest_before) = pg_temp.audit_digest()
		AND to_regclass('test_ao.audit_events') IS NULL, current_user::text`).Scan(&unchanged, &role); err != nil {
		t.Fatal(err)
	}
	if !unchanged || role == "vein_app" {
		t.Errorf("after the ROLLBACK: audit log as part one left it %v, role %q; want true and the owner's role", unchanged, role)
	}

	// Case 40: forward-only. 0025 is one file with no down migration, and
	// its pin is the embedded file's digest.
	t.Run("AC-65/0025 case 40 forward-only: no down file, and the pin matches", func(t *testing.T) {
		names, err := fs.Glob(db.Migrations, "migrations/*")
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir("migrations")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, "migrations/"+e.Name())
		}
		for _, name := range names {
			base := path.Base(name)
			if strings.HasPrefix(base, "0025") && base != migration0025+".sql" {
				t.Errorf("%s: want only %s.sql for 0025", base, migration0025)
			}
			if strings.Contains(strings.ToLower(base), "down") {
				t.Errorf("%s: migrations are forward-only", base)
			}
		}
		sum := sha256.Sum256(body)
		if pin := migrationPins[migration0025+".sql"]; pin != hex.EncodeToString(sum[:]) {
			t.Errorf("pin %q, want the file's digest %s", pin, hex.EncodeToString(sum[:]))
		}
	})
}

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
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0026Cases is how many cases testdata/migration0026_cases.sql
// reports, besides its total: 1 to 40. Case 41 is this test's own.
const migration0026Cases = 40

// migration0026 is the migration under test.
const migration0026 = "0026_check_time_zones"

// TestAC66Migration0026Cases runs the sql-tester's case list for
// 0026_check_time_zones.sql in a scratch database: part one
// (testdata/migration0026_before.sql) at 0025, which commits an organisation
// and two whose zones 0026 would refuse; then 0026 by the migrator; then
// part two (testdata/migration0026_cases.sql) on the same session, which
// reports every case of both parts and ends in ROLLBACK. Every case must
// report PASS, and each case's name starts with the acceptance criterion it
// proves.
func TestAC66Migration0026Cases(t *testing.T) {
	before, err := os.ReadFile("testdata/migration0026_before.sql")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := os.ReadFile("testdata/migration0026_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(db.Migrations, "migrations/"+migration0026+".sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	admin := testdb.Admin(t)
	pool, _ := scratchDatabase(t, admin, parseURL(t, admin.Config().ConnString()))
	if err := db.MigrateFS(ctx, pool, migrationsUpTo(t, "0025_erase_audit_reasons")); err != nil {
		t.Fatalf("migrate to 0025: %v", err)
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
			if !ok || ac != "AC-66" {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0026 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	if reported != migration0026Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0026Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid part two's writes and the role it switched to: the
	// legacy rows are as part one committed them.
	var zones, role string
	if err := conn.QueryRow(ctx, `SELECT string_agg(time_zone, ',' ORDER BY id), current_user::text
		FROM orgs WHERE id::text LIKE 'c0260000-%'`).Scan(&zones, &role); err != nil {
		t.Fatal(err)
	}
	if zones != "Asia/Bangkok,Not/A_Zone_Legacy,ICT" || role == "vein_app" {
		t.Errorf("after the ROLLBACK: zones %q, role %q; want part one's and the owner's role", zones, role)
	}

	// Case 41: forward-only. 0026 is one file with no down migration, and
	// its pin is the embedded file's digest.
	t.Run("AC-66/0026 case 41 forward-only: no down file, and the pin matches", func(t *testing.T) {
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
			if strings.HasPrefix(base, "0026") && base != migration0026+".sql" {
				t.Errorf("%s: want only %s.sql for 0026", base, migration0026)
			}
			if strings.Contains(strings.ToLower(base), "down") {
				t.Errorf("%s: migrations are forward-only", base)
			}
		}
		sum := sha256.Sum256(body)
		if pin := migrationPins[migration0026+".sql"]; pin != hex.EncodeToString(sum[:]) {
			t.Errorf("pin %q, want the file's digest %s", pin, hex.EncodeToString(sum[:]))
		}
	})
}

// TestAC66EveryZoneTheDatabaseAcceptsLoadsInTheServer writes an organisation
// in every zone pg_timezone_names lists, all of which 0026 must accept, and
// loads each with roster.Location, as the server's calendars, digest and
// expiry sweep do: a zone the database takes but the server cannot load is
// the stalled organisation AC-66 is about. localtime and posixrules are
// zoneinfo files, not zones; TestAC66Migration0026Cases requires 0026 to
// refuse them, so they are left out here.
func TestAC66EveryZoneTheDatabaseAcceptsLoadsInTheServer(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO orgs (id, name, time_zone)
		SELECT gen_random_uuid(), 'test-zone', name FROM pg_catalog.pg_timezone_names
		WHERE name NOT IN ('localtime', 'posixrules')`)
	if err != nil {
		t.Fatalf("the database refused one of its own zones: %v", err)
	}
	rows, err := tx.Query(ctx, `SELECT name FROM pg_catalog.pg_timezone_names
		WHERE name NOT IN ('localtime', 'posixrules') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var zones []string
	for rows.Next() {
		var z string
		if err := rows.Scan(&z); err != nil {
			t.Fatal(err)
		}
		zones = append(zones, z)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if int64(len(zones)) != tag.RowsAffected() || len(zones) < 300 {
		t.Fatalf("%d organisations written for %d zones; want one each, and the full tz database", tag.RowsAffected(), len(zones))
	}
	for _, z := range zones {
		t.Run("AC-66/the server loads "+z, func(t *testing.T) {
			if _, err := roster.Location(z); err != nil {
				t.Errorf("the database accepts %q, the server cannot load it: %v", z, err)
			}
		})
	}
}

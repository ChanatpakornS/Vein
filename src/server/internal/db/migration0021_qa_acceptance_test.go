package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0021Cases is how many cases testdata/migration0021_cases.sql
// reports, besides its total.
const migration0021Cases = 166

// TestAC47AC48AC49AC58Migration0021Cases runs the sql-tester's case list
// for 0021_notice_delivery.sql (testdata/migration0021_cases.sql) as the
// schema owner, in one transaction that ends in ROLLBACK. It runs in a
// scratch database of its own, migrated to the head, because one case
// compares the whole result of orgs_with_notice_work with the empty array,
// which only an empty schema guarantees. Every case of the list must report
// PASS, and each case's name starts with the acceptance criterion it proves.
func TestAC47AC48AC49AC58Migration0021Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0021_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool := testdb.Scratch(t)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	results, err := conn.Conn().PgConn().Exec(ctx, string(script)).ReadAll()
	if err != nil {
		t.Fatalf("case script stopped: %v", err)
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
			if !ok || (ac != "AC-47" && ac != "AC-48" && ac != "AC-49" && ac != "AC-58") {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0021 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	// Every case reports once; a script that stops early or loses cases fails.
	if reported != migration0021Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0021Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid the fixtures and the role the script switched to.
	var left int
	var role string
	if err := conn.QueryRow(ctx, "SELECT (SELECT count(*) FROM orgs WHERE id::text LIKE 'c0210000-%'), current_user::text").Scan(&left, &role); err != nil {
		t.Fatal(err)
	}
	if left != 0 || role == "vein_app" {
		t.Errorf("after the ROLLBACK: %d fixture organisations, role %q; want none and the owner's role", left, role)
	}
}

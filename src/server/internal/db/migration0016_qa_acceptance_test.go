package db_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC14AC58Migration0016Cases runs the sql-tester's case list for
// 0016_notifications.sql (testdata/migration0016_cases.sql), sections A to
// H, as the schema owner in one transaction that ends in ROLLBACK. Cases
// 16, 19, 21, 32 and 34 to 42 (each organisation's own notices, row-level
// security and privileges) prove the database's part of AC-58; the rest the
// database's part of AC-14's in-app notices. Rows marked INFO characterise
// what the schema does today and never fail.
func TestAC14AC58Migration0016Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0016_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := testdb.Admin(t).Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	results, err := conn.Conn().PgConn().Exec(ctx, string(script)).ReadAll()
	if err != nil {
		t.Fatalf("case script stopped: %v", err)
	}
	acOf := func(n int) string {
		switch {
		case n == 16 || n == 19 || n == 21 || n == 32 || (n >= 34 && n <= 42):
			return "AC-58"
		}
		return "AC-14"
	}
	seen := map[string]bool{}
	var reported int
	for _, r := range results {
		for _, row := range r.Rows {
			if len(row) != 1 {
				continue
			}
			line := string(row[0])
			verdict, rest, ok := strings.Cut(line, " ")
			if !ok || (verdict != "PASS" && verdict != "FAIL" && verdict != "INFO") {
				continue
			}
			reported++
			num, _, _ := strings.Cut(rest, " ")
			seen[num] = true
			n, _ := strconv.Atoi(num)
			t.Run(acOf(n)+"/0016 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
		}
	}
	// Every case of the list reports; a script that stops early fails.
	for n := 1; n <= 42; n++ {
		if k := strconv.Itoa(n); !seen[k] {
			t.Errorf("case %s of the list reported nothing", k)
		}
	}
	if want := 72; reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
	// The scope the script set last ended with its transaction, and so did
	// its role.
	var scope, role string
	if err := conn.QueryRow(ctx, "SELECT coalesce(current_setting('app.org_id', true), ''), current_user::text").Scan(&scope, &role); err != nil {
		t.Fatal(err)
	}
	if scope != "" || role == "vein_app" {
		t.Errorf("after the ROLLBACK: app.org_id %q, role %q; want no scope and the owner's role", scope, role)
	}
}

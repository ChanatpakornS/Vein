package db_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC13AC15AC57AC58Migration0015Cases runs the sql-tester's case list
// for 0015_rosters.sql (testdata/migration0015_cases.sql), sections A to H,
// as the schema owner in one transaction that ends in ROLLBACK. Cases 11
// (a shift lasts more than nothing and at most a day) prove the database's
// part of AC-57; 19, 20, 22 and 23 (a shift's track is its type's and its
// minimum rank a rank of that track) of AC-15; 15, 17 and 32 to 40 (each
// organisation's own rosters and shifts, row-level security and
// privileges) of AC-58; the rest the database's part of AC-13. Rows marked
// INFO characterise what the schema does today and never fail.
func TestAC13AC15AC57AC58Migration0015Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0015_cases.sql")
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
		case n == 11:
			return "AC-57"
		case n == 19 || n == 20 || n == 22 || n == 23:
			return "AC-15"
		case n == 15 || n == 17 || (n >= 32 && n <= 40):
			return "AC-58"
		}
		return "AC-13"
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
			t.Run(acOf(n)+"/0015 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
		}
	}
	// Case 37: the scope the script set last, with set_config(..., true),
	// ended with its transaction, and so did its role.
	t.Run("AC-58/0015 case 37 a local scope and role end with the transaction", func(t *testing.T) {
		var scope, role string
		if err := conn.QueryRow(ctx, "SELECT coalesce(current_setting('app.org_id', true), ''), current_user::text").Scan(&scope, &role); err != nil {
			t.Fatal(err)
		}
		if scope != "" || role == "vein_app" {
			t.Errorf("after the ROLLBACK: app.org_id %q, role %q; want no scope and the owner's role", scope, role)
		}
	})
	seen["37"] = true
	// Every case of the list reports; a script that stops early fails.
	for n := 1; n <= 40; n++ {
		if k := strconv.Itoa(n); !seen[k] {
			t.Errorf("case %s of the list reported nothing", k)
		}
	}
	if want := 139; reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
}

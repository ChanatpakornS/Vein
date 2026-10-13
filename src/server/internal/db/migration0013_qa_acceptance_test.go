package db_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC08AC58Migration0013Cases runs the sql-tester's case list for
// 0013_settings.sql (testdata/migration0013_cases.sql), sections A to G, as
// the schema owner in one transaction that ends in ROLLBACK. Cases 4, 13 and
// 18 to 29 (the organisation's own channel, row-level security and
// privileges) prove AC-58; the rest prove the database's part of AC-08: a
// new organisation's trade cutoff is 24 hours (1 to 720) and its language
// Thai (th or en), and it has at most one LINE channel whose ID, secret and
// token are in LINE's form.
func TestAC08AC58Migration0013Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0013_cases.sql")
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
			ac := "AC-08"
			if n, _ := strconv.Atoi(num); n == 4 || n == 13 || n >= 18 {
				ac = "AC-58"
			}
			t.Run(ac+"/0013 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
		}
	}
	// Every case of the list reports; a script that stops early fails. The
	// list has no case 3.
	for n := 1; n <= 29; n++ {
		if k := strconv.Itoa(n); n != 3 && !seen[k] {
			t.Errorf("case %s of the list reported nothing", k)
		}
	}
	if want := 101; reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
}

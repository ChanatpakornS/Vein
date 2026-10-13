package db_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC07AC58Migration0014Cases runs the sql-tester's case list for
// 0014_setup_steps.sql (testdata/migration0014_cases.sql), sections A to G,
// as the schema owner in one transaction that ends in ROLLBACK. Cases 2, 3,
// 5 and 14 to 20 (the organisation's own steps, row-level security and
// privileges) prove AC-58; the rest prove the database's part of AC-07: an
// organisation records each of the seven steps done at most once, marking
// it again keeps the first time, and reopening it deletes its row.
func TestAC07AC58Migration0014Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0014_cases.sql")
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
			ac := "AC-07"
			if n, _ := strconv.Atoi(num); n == 2 || n == 3 || n == 5 || (n >= 14 && n <= 20) {
				ac = "AC-58"
			}
			t.Run(ac+"/0014 case "+rest, func(t *testing.T) {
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
	for n := 1; n <= 23; n++ {
		if k := strconv.Itoa(n); !seen[k] {
			t.Errorf("case %s of the list reported nothing", k)
		}
	}
	if want := 71; reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
}

package db_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC04AC58Migration0012Cases runs the sql-tester's case list for
// 0012_shift_types.sql (testdata/migration0012_cases.sql), sections A to G,
// as the schema owner in one transaction that ends in ROLLBACK. Cases 21 and
// 24 to 44 (another organisation's tracks and units, row-level security and
// privileges) prove AC-58; the rest prove the database's part of AC-04: a
// shift type has a code, label, start, length, colour, track and optional
// unit, may cross midnight, and its code is unique per track and unit with an
// organisation-wide type counting as one unit. Case 14 documents what the
// database allows ("a b"); the one-word rule is shifttype.CleanCode's.
func TestAC04AC58Migration0012Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0012_cases.sql")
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
			ac := "AC-04"
			switch num {
			case "21", "24", "25", "26", "27", "28", "29", "30", "32", "33", "34", "35", "36", "37", "38", "39", "40", "41", "42", "43", "44":
				ac = "AC-58"
			}
			t.Run(ac+"/0012 case "+rest, func(t *testing.T) {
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
	for n := 1; n <= 51; n++ {
		if k := strconv.Itoa(n); !seen[k] {
			t.Errorf("case %s of the list reported nothing", k)
		}
	}
	if want := 110; reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
}

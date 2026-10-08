package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC06AC58Migration0009Cases runs the sql-tester's case list for
// 0009_rbac.sql (testdata/migration0009_cases.sql) as the schema owner, in
// one transaction that ends in ROLLBACK, with a savepoint around each case.
// Groups 1 (structure), 6 (composite foreign keys across organisations), 7
// (row-level security as vein_app) and 8 (privileges) prove AC-58; groups 2
// to 5 and 9 (roles, permissions, assignments, uniqueness, deletes) AC-06.
func TestAC06AC58Migration0009Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0009_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := testdb.Admin(t).Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	// The simple protocol runs the whole script and returns every result.
	results, err := conn.Conn().PgConn().Exec(ctx, string(script)).ReadAll()
	if err != nil {
		t.Fatalf("case script stopped: %v", err)
	}
	var passed int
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
			ac := "AC-06"
			switch rest[0] {
			case '1', '6', '7', '8':
				ac = "AC-58"
			}
			t.Run(ac+"/0009 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
			if verdict == "PASS" {
				passed++
			}
		}
	}
	// Every case reports; a script that stops early or loses cases fails.
	if passed < 168 {
		t.Errorf("%d cases passed, want all 168", passed)
	}
}

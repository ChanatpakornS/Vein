package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC09AC58Migration0010Cases runs the sql-tester's case list for
// 0010_line.sql (testdata/migration0010_cases.sql) as the schema owner, in
// one transaction that ends in ROLLBACK, with a savepoint around each case.
// Cases 41 to 56 (row-level security as vein_app, privileges) and the
// cross-organisation foreign keys (22 to 28) prove AC-58; the rest prove
// the LINE tables' part of AC-09: a request cannot exist without a consent
// time, states are unique, a LINE account links at most one person of an
// organisation, and ending a session or deleting a person ends their
// requests. Labels containing "documents" (17, 29, 39) assert what the
// schema allows, not a rule: the request lifetime, single use and binding a
// session to its person are rules of internal/line. Case 45 (an unscoped
// insert without org_id) must be refused; the error it gets is recorded.
func TestAC09AC58Migration0010Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0010_cases.sql")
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
	var passed, failed, info int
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
			num, _, _ := strings.Cut(rest, " ")
			ac := "AC-09"
			switch num {
			case "22", "23", "24", "25", "26", "27", "28", "41", "42", "44", "45", "46", "47", "48", "49", "50", "51", "52", "53", "54", "55", "56":
				ac = "AC-58"
			}
			t.Run(ac+"/0010 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
			switch verdict {
			case "PASS":
				passed++
			case "FAIL":
				failed++
			case "INFO":
				info++
			}
		}
	}
	// Every case reports; a script that stops early or loses cases fails.
	if want := 148; passed+failed+info != want {
		t.Errorf("%d cases reported, want %d", passed+failed+info, want)
	}
	t.Logf("%d cases passed, %d failed, %d recorded", passed, failed, info)
}

package db_test

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0018Sections are the case list's sections and how many cases
// each has, in testdata/migration0018_cases.sql.
var migration0018Sections = []struct {
	letter string
	cases  int
}{{"A", 10}, {"B", 9}, {"C", 17}, {"D", 3}, {"E", 7}, {"F", 10}, {"G", 14}, {"H", 17}}

// migration0018AC returns the acceptance criterion case id proves the
// database's part of: tenant isolation (each organisation's own tracks,
// units and settings, row-level security, privileges) is AC-58; a track's
// defaults is AC-44; the stored settings themselves AC-43.
func migration0018AC(id string) string {
	n, _ := strconv.Atoi(id[1:])
	switch {
	case id[0] == 'G' || id[0] == 'H' || id == "D3" || id == "E4" || id == "E5" || id == "F10":
		return "AC-58"
	case id[0] == 'F':
		return "AC-44"
	case id[0] == 'E' && n == 1:
		return "AC-58"
	}
	return "AC-43"
}

// TestAC43AC44AC58Migration0018Cases runs the sql-tester's case list for
// 0018_rule_settings.sql (testdata/migration0018_cases.sql), sections A to
// H, as the schema owner in one transaction that ends in ROLLBACK. Every
// case of the list must report PASS.
func TestAC43AC44AC58Migration0018Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0018_cases.sql")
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
	seen := map[string]int{}
	var reported int
	for _, r := range results {
		for _, row := range r.Rows {
			if len(row) != 1 {
				continue
			}
			line := string(row[0])
			verdict, rest, ok := strings.Cut(line, " ")
			if !ok || (verdict != "PASS" && verdict != "FAIL") {
				continue
			}
			reported++
			id, _, _ := strings.Cut(rest, " ")
			seen[id]++
			t.Run(migration0018AC(id)+"/0018 case "+rest, func(t *testing.T) {
				if verdict == "FAIL" {
					t.Error(line)
				}
			})
		}
	}
	// Every case of the list reports once; a script that stops early fails.
	want := 0
	for _, s := range migration0018Sections {
		for n := 1; n <= s.cases; n++ {
			id := fmt.Sprintf("%s%d", s.letter, n)
			if seen[id] != 1 {
				t.Errorf("case %s reported %d times, want once", id, seen[id])
			}
			want++
		}
	}
	if reported != want {
		t.Errorf("%d results reported, want %d", reported, want)
	}
	// The scope the script set ended with its sub-transactions and its
	// ROLLBACK, and so did its role.
	var scope, role string
	if err := conn.QueryRow(ctx, "SELECT coalesce(current_setting('app.org_id', true), ''), current_user::text").Scan(&scope, &role); err != nil {
		t.Fatal(err)
	}
	if scope != "" || role == "vein_app" {
		t.Errorf("after the ROLLBACK: app.org_id %q, role %q; want no scope and the owner's role", scope, role)
	}
	// Nothing of the fixtures is left.
	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id::text LIKE 'b0180000-%'").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d fixture organisations left after the ROLLBACK", left)
	}
}

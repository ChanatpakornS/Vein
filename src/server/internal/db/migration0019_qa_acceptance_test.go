package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0019Sections are the case list's sections and how many cases
// each reports, in testdata/migration0019_cases.sql. A case id may cover
// several rows (A2 is four bounds), so a label, not an id, is reported once.
var migration0019Sections = []struct {
	letter string
	cases  int
}{{"A", 31}, {"B", 42}, {"C", 30}, {"D", 30}, {"E", 35}, {"F", 8}, {"G", 30}, {"H", 50}, {"I", 34}}

// migration0019AC returns the acceptance criterion a case proves the
// database's part of. Tenant isolation (row-level security, grants, keys
// composite with org_id, another organisation's rows as targets) is AC-58;
// listings_one_active is AC-27; the listing's state invariants (a pick
// exactly while pending or approved, a pick on its own listing, closed_at
// exactly when closed, a vacancy never pending) are what makes a second,
// conflicting action fail (AC-52). The rest belongs to the ACs whose later
// actions write the rows: the listing's fields AC-26, requests AC-28,
// decisions AC-36, notices about a shift AC-29, and deleting a shift AC-17.
func migration0019AC(id, label string) string {
	switch {
	case id[0] == 'H' || id[0] == 'I' || strings.Contains(label, "org B") || id == "C1" || id == "C7" ||
		strings.Contains(label, "org that does not exist"):
		return "AC-58"
	case id == "A8" || id == "C3" || id == "C4" || id == "C5" || id == "C6" || strings.Contains(label, "listings_one_active"):
		return "AC-27"
	case id == "A3" || id == "A4" || id == "A5" || id == "A6" || id == "A7" || id == "B5" || id == "B6" ||
		id == "B7" || id == "B9" || id == "C12" || id == "C13" || id == "D7":
		return "AC-52"
	case id == "A9" || id == "A10" || id == "A11" || id == "C8" || id == "C9" || id == "C10" || id == "C11" ||
		id[0] == 'D':
		return "AC-28"
	case id == "A12" || id == "A13" || id[0] == 'E':
		return "AC-36"
	case id[0] == 'G':
		return "AC-29"
	case id[0] == 'F':
		return "AC-17"
	}
	return "AC-26"
}

// TestAC27AC52AC58Migration0019Cases runs the sql-tester's case list for
// 0019_trading.sql (testdata/migration0019_cases.sql), sections A to I, as
// the schema owner in one transaction that ends in ROLLBACK. Every case of
// the list must report PASS.
func TestAC27AC52AC58Migration0019Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0019_cases.sql")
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
	labels := map[string]int{}
	bySection := map[byte]int{}
	var summary string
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
			// The file's last line, "PASS all N cases" or "FAIL k of N cases";
			// every case's label starts with its section letter.
			if strings.HasPrefix(rest, "all ") || strings.IndexAny(rest[:1], "0123456789") == 0 {
				summary = line
				continue
			}
			label := rest
			if i := strings.Index(label, " ["); i >= 0 && verdict == "PASS" {
				label = label[:i]
			} else if i := strings.Index(label, ": "); i >= 0 && verdict == "FAIL" {
				label = label[:i]
			}
			labels[label]++
			bySection[label[0]]++
			id, _, _ := strings.Cut(label, " ")
			t.Run(migration0019AC(id, label)+"/0019 case "+label, func(t *testing.T) {
				if verdict == "FAIL" {
					t.Error(line)
				}
			})
		}
	}
	// Every case reports once; a script that stops early fails.
	want := 0
	for _, s := range migration0019Sections {
		if got := bySection[s.letter[0]]; got != s.cases {
			t.Errorf("section %s reported %d cases, want %d", s.letter, got, s.cases)
		}
		want += s.cases
	}
	for label, n := range labels {
		if n != 1 {
			t.Errorf("case %q reported %d times, want once", label, n)
		}
	}
	if wantSummary := "PASS all 290 cases"; want != 290 || summary != wantSummary {
		t.Errorf("summary %q (sections add to %d); want %q", summary, want, wantSummary)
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
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id::text LIKE 'c0190000-%'").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d fixture organisations left after the ROLLBACK", left)
	}
}

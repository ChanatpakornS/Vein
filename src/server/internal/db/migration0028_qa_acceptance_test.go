package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0028Cases is how many cases testdata/migration0028_cases.sql
// reports, besides its total: 1 to 48. Cases 49 to 51 are this test's own.
const migration0028Cases = 48

// migration0028 is the migration under test.
const migration0028 = "0028_expired_sign_ins"

// TestAC67Migration0028Cases runs the sql-tester's case list for
// 0028_expired_sign_ins.sql (testdata/migration0028_cases.sql) as the schema
// owner in a scratch database migrated to the head, in one transaction that
// ends in ROLLBACK. Every case must report PASS, and each case's name starts
// with the acceptance criterion it proves.
func TestAC67Migration0028Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0028_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(db.Migrations, "migrations/"+migration0028+".sql")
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
			if !ok || ac != "AC-67" {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0028 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	if reported != migration0028Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0028Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid the fixtures.
	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id::text LIKE 'c0280000-%'").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d fixture organisations left after the ROLLBACK, want 0", left)
	}

	// Case 49: M2, the whole file run again on a database that has it is
	// refused, and leaves the database as it was.
	t.Run("AC-67/0028 case 49 M2 replaying the whole migration is refused", func(t *testing.T) {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, string(body))
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42P07" {
			t.Errorf("replaying %s = %v, want 42P07 (sessions_expiry already exists)", migration0028, err)
		}
	})

	// Case 50: M3, migrating again applies nothing and records 0028 once.
	t.Run("AC-67/0028 case 50 M3 migrating again records 0028 once", func(t *testing.T) {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatalf("Migrate again = %v, want nil", err)
		}
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations WHERE version = $1", migration0028).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%s recorded %d times, want once", migration0028, n)
		}
	})

	// Case 51: M4, forward-only. 0028 is one file with no down migration,
	// and its pin is the embedded file's digest.
	t.Run("AC-67/0028 case 51 M4 forward-only: no down file, and the pin matches", func(t *testing.T) {
		names, err := fs.Glob(db.Migrations, "migrations/*")
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir("migrations")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, "migrations/"+e.Name())
		}
		for _, name := range names {
			base := path.Base(name)
			if strings.HasPrefix(base, "0028") && base != migration0028+".sql" {
				t.Errorf("%s: want only %s.sql for 0028", base, migration0028)
			}
			if strings.Contains(strings.ToLower(base), "down") {
				t.Errorf("%s: migrations are forward-only", base)
			}
		}
		sum := sha256.Sum256(body)
		if pin := migrationPins[migration0028+".sql"]; pin != hex.EncodeToString(sum[:]) {
			t.Errorf("pin %q, want the file's digest %s", pin, hex.EncodeToString(sum[:]))
		}
	})
}

package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// migration0024Cases is how many cases testdata/migration0024_cases.sql
// reports, besides its total: 1, 2 and 4 to 25. Cases 3 and 26 are this
// test's own.
const migration0024Cases = 24

// migration0024 is the migration under test.
const migration0024 = "0024_roster_change_notices"

// TestAC64Migration0024Cases runs the sql-tester's case list for
// 0024_roster_change_notices.sql in a scratch database: part one
// (testdata/migration0024_before.sql) at 0023, which commits fixtures and
// notices from before 0024; then 0024 by the migrator; then part two
// (testdata/migration0024_cases.sql) on the same session, which reports
// every case of both parts and ends in ROLLBACK. Every case must report
// PASS, and each case's name starts with the acceptance criterion it proves.
func TestAC64Migration0024Cases(t *testing.T) {
	before, err := os.ReadFile("testdata/migration0024_before.sql")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := os.ReadFile("testdata/migration0024_cases.sql")
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(db.Migrations, "migrations/"+migration0024+".sql")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	admin := testdb.Admin(t)
	pool, _ := scratchDatabase(t, admin, parseURL(t, admin.Config().ConnString()))
	if err := db.MigrateFS(ctx, pool, migrationsUpTo(t, "0023_keep_traded_shifts")); err != nil {
		t.Fatalf("migrate to 0023: %v", err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Conn().PgConn().Exec(ctx, string(before)).ReadAll(); err != nil {
		t.Fatalf("part one stopped: %v", err)
	}

	payloadCheck := func(q func(context.Context, string, ...any) (string, error)) string {
		t.Helper()
		def, err := q(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid = 'public.notifications'::regclass AND conname = 'notifications_payload_check'`)
		if err != nil {
			t.Fatal(err)
		}
		return def
	}

	// Case 3: 0024 runs inside the transaction its caller opened. It ends
	// with that transaction still open and the same one, and a ROLLBACK of
	// it undoes the change; then the migrator applies and records it.
	t.Run("AC-64/0024 case 3 0024 applies inside the caller's transaction", func(t *testing.T) {
		other, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Release()
		tx, err := other.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		var xid, after string
		if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&xid); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			t.Fatalf("apply 0024 in a transaction: %v", err)
		}
		if s := tx.Conn().PgConn().TxStatus(); s != 'T' {
			t.Fatalf("after 0024 the transaction status is %q, want still open", s)
		}
		if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&after); err != nil || after != xid {
			t.Fatalf("after 0024 transaction %q, %v; want the caller's %q", after, err, xid)
		}
		scan := func(ctx context.Context, sql string, args ...any) (s string, err error) {
			return s, tx.QueryRow(ctx, sql, args...).Scan(&s)
		}
		if def := payloadCheck(scan); !strings.Contains(def, "roster_changed") {
			t.Fatalf("inside the transaction payload_check is %s, want 0024's", def)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		poolScan := func(ctx context.Context, sql string, args ...any) (s string, err error) {
			return s, pool.QueryRow(ctx, sql, args...).Scan(&s)
		}
		if def := payloadCheck(poolScan); strings.Contains(def, "roster_changed") {
			t.Errorf("after the ROLLBACK payload_check is %s, want 0021's", def)
		}
	})
	if err := db.MigrateFS(ctx, pool, db.Migrations); err != nil {
		t.Fatalf("migrate to the head: %v", err)
	}
	t.Run("AC-64/0024 case 3 the migrator records 0024", func(t *testing.T) {
		var recorded bool
		if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", migration0024).Scan(&recorded); err != nil || !recorded {
			t.Errorf("0024 recorded = %v, %v; want recorded", recorded, err)
		}
	})

	results, err := conn.Conn().PgConn().Exec(ctx, string(cases)).ReadAll()
	if err != nil {
		t.Fatalf("part two stopped: %v", err)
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
			if !ok || ac != "AC-64" {
				t.Errorf("case %s %q names no acceptance criterion this list covers", n, name)
				continue
			}
			t.Run(ac+"/0024 case "+n+" "+name[len(ac)+1:], func(t *testing.T) {
				if verdict != "PASS" {
					t.Errorf("%s: expected %q, actual %q, %s", name, expected, actual, verdict)
				}
			})
		}
	}
	if reported != migration0024Cases {
		t.Errorf("%d cases reported, want %d", reported, migration0024Cases)
	}
	for name, k := range names {
		if k != 1 {
			t.Errorf("case %q reported %d times, want once", name, k)
		}
	}
	if len(total) != 3 || total[1] != "0" || total[2] != "PASS" {
		t.Errorf("total row %v, want no failures", total)
	}
	// The ROLLBACK undid part two's notices and the role it switched to.
	var left int
	var role string
	if err := conn.QueryRow(ctx, `SELECT (SELECT count(*) FROM notifications WHERE org_id::text LIKE 'c0240000-%'),
		current_user::text`).Scan(&left, &role); err != nil {
		t.Fatal(err)
	}
	if left != 3 || role == "vein_app" {
		t.Errorf("after the ROLLBACK: %d fixture notices, role %q; want part one's 3 and the owner's role", left, role)
	}

	// Case 26: forward-only. 0024 is one file with no down migration, and
	// its pin is the embedded file's digest.
	t.Run("AC-64/0024 case 26 forward-only: no down file, and the pin matches", func(t *testing.T) {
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
			if strings.HasPrefix(base, "0024") && base != migration0024+".sql" {
				t.Errorf("%s: want only %s.sql for 0024", base, migration0024)
			}
			if strings.Contains(strings.ToLower(base), "down") {
				t.Errorf("%s: migrations are forward-only", base)
			}
		}
		sum := sha256.Sum256(body)
		if pin := migrationPins[migration0024+".sql"]; pin != hex.EncodeToString(sum[:]) {
			t.Errorf("pin %q, want the file's digest %s", pin, hex.EncodeToString(sum[:]))
		}
	})
}

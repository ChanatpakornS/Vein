package db_test

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// TestAC05AC58Migration0011Cases runs the sql-tester's case list for
// 0011_staff_id_case.sql (testdata/migration0011_cases.sql), sections A to
// D, F and G, as the schema owner in one transaction that ends in ROLLBACK.
// Cases 35 to 43 (row-level security and privileges) prove AC-58; the rest
// prove the database's part of AC-05: staff IDs are unique ignoring the case
// of A to Z, kept as typed, and keyed by a column nobody can write.
func TestAC05AC58Migration0011Cases(t *testing.T) {
	script, err := os.ReadFile("testdata/migration0011_cases.sql")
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
			ac := "AC-05"
			switch num {
			case "35", "36", "37", "38", "39", "40", "41", "42", "43":
				ac = "AC-58"
			}
			t.Run(ac+"/0011 case "+rest, func(t *testing.T) {
				switch verdict {
				case "FAIL":
					t.Error(line)
				case "INFO":
					t.Log(line)
				}
			})
		}
	}
	// Every case reports; a script that stops early or loses cases fails.
	if want := 54; reported != want {
		t.Errorf("%d cases reported, want %d", reported, want)
	}
}

// The message 0011 refuses a database with case duplicates with.
const caseDuplicateMessage = "two people of one organisation have staff IDs that differ only in case; change one before migrating"

// TestAC05Migration0011OnA0010Database runs section E of the case list:
// migration 0011 applied by the migrator to a fresh database migrated only to
// 0010, as a deployment would meet it.
func TestAC05Migration0011OnA0010Database(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	pool, _ := scratchDatabase(t, admin, parseURL(t, admin.Config().ConnString()))
	upTo0010 := migrationsUpTo(t, "0010_line")
	if err := db.MigrateFS(ctx, pool, upTo0010); err != nil {
		t.Fatalf("migrate to 0010: %v", err)
	}
	migration, err := fs.ReadFile(db.Migrations, "migrations/0011_staff_id_case.sql")
	if err != nil {
		t.Fatal(err)
	}
	const (
		orgA = "a0110000-0000-4000-8000-00000000e001"
		orgB = "b0110000-0000-4000-8000-00000000e001"
	)
	exec := func(t *testing.T, q pgx.Tx, sql string, args ...any) {
		t.Helper()
		if _, err := q.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Two organisations with a root unit, a track and a rank each.
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []string{orgA, orgB} {
		p := o[:8]
		exec(t, setup, "INSERT INTO orgs (id, name) VALUES ($1, 'QA E '||$2)", o, p)
		exec(t, setup, "INSERT INTO units (id, org_id, name, is_trading_boundary) VALUES ($1, $2, 'Root', true)", p+"-0000-4000-8000-00000000e101", o)
		exec(t, setup, "INSERT INTO tracks (id, org_id, name) VALUES ($1, $2, 'Nursing')", p+"-0000-4000-8000-00000000e201", o)
		exec(t, setup, "INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ($1, $2, $3, 'RN', 1)", p+"-0000-4000-8000-00000000e301", o, p+"-0000-4000-8000-00000000e201")
	}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// addPerson adds a person with a home unit in org o, in tx, and runs
	// the deferred home-unit check at once, scoped to o as it needs, so that
	// no trigger event is left pending for the migration's ALTER TABLE.
	n := 0
	addPerson := func(t *testing.T, tx pgx.Tx, o, staffID string) {
		t.Helper()
		exec(t, tx, "SELECT set_config('app.org_id', $1, true)", o)
		defer exec(t, tx, "SET CONSTRAINTS ALL DEFERRED")
		defer exec(t, tx, "SELECT set_config('app.org_id', '', true)")
		defer exec(t, tx, "SET CONSTRAINTS ALL IMMEDIATE")
		n++
		p := o[:8]
		id := p + "-0000-4000-8000-" + strings.Repeat("0", 8) + hex.EncodeToString([]byte{byte(n >> 8), byte(n)})
		exec(t, tx, "INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES ($1, $2, $3, 'P', $4, $5)",
			id, o, staffID, p+"-0000-4000-8000-00000000e201", p+"-0000-4000-8000-00000000e301")
		exec(t, tx, "INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES ($1, $2, $3, true)", o, id, p+"-0000-4000-8000-00000000e101")
	}
	// applyRolledBack runs 0011 after setup in a transaction it rolls back.
	applyRolledBack := func(t *testing.T, setup func(tx pgx.Tx)) error {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		setup(tx)
		_, err = tx.Exec(ctx, string(migration))
		return err
	}

	t.Run("AC-05/33 with no people 0011 applies", func(t *testing.T) {
		if err := applyRolledBack(t, func(pgx.Tx) {}); err != nil {
			t.Errorf("0011 on an empty persons table: %v", err)
		}
	})
	t.Run("AC-05/30 the same staff ID in two organisations does not stop 0011", func(t *testing.T) {
		err := applyRolledBack(t, func(tx pgx.Tx) {
			addPerson(t, tx, orgA, "N001")
			addPerson(t, tx, orgB, "n001")
		})
		if err != nil {
			t.Errorf("0011 with N001 in A and n001 in B: %v", err)
		}
	})
	t.Run("AC-05/31 é1 and É1 in one organisation do not stop 0011", func(t *testing.T) {
		err := applyRolledBack(t, func(tx pgx.Tx) {
			addPerson(t, tx, orgA, "é1")
			addPerson(t, tx, orgA, "É1")
		})
		if err != nil {
			t.Errorf("0011 with é1 and É1 in A: %v", err)
		}
	})

	// Commit N001 and n001 in org A, then let the migrator try.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	addPerson(t, tx, orgA, "N001")
	addPerson(t, tx, orgA, "n001")
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	err = db.MigrateFS(ctx, pool, db.Migrations)

	t.Run("AC-05/28 N001 and n001 in one organisation refuse 0011 with the message", func(t *testing.T) {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("migrate with N001 and n001 in A: error = %v, want a PostgreSQL error", err)
		}
		if pgErr.Code != "23505" || pgErr.Message != caseDuplicateMessage {
			t.Errorf("refusal = %s %q, want 23505 %q", pgErr.Code, pgErr.Message, caseDuplicateMessage)
		}
		if pgErr.ConstraintName != "persons_staff_id_key_unique" {
			t.Errorf("refusal constraint = %q, want persons_staff_id_key_unique", pgErr.ConstraintName)
		}
	})
	t.Run("AC-05/29 the refusal names no rows", func(t *testing.T) {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("error = %v", err)
		}
		t.Logf("refusal recorded: code %s, message %q, detail %q, hint %q", pgErr.Code, pgErr.Message, pgErr.Detail, pgErr.Hint)
		all := pgErr.Message + pgErr.Detail + pgErr.Hint + pgErr.Where
		for _, s := range []string{"N001", "n001", orgA, orgA[:8]} {
			if strings.Contains(all, s) {
				t.Errorf("refusal mentions %q: %+v", s, pgErr)
			}
		}
	})
	t.Run("AC-05/32 after the refusal nothing of 0011 is left", func(t *testing.T) {
		var recorded, column, constraint bool
		if err := pool.QueryRow(ctx, `SELECT
			EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0011_staff_id_case'),
			EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = 'persons'::regclass AND attname = 'staff_id_key' AND NOT attisdropped),
			EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'persons'::regclass AND conname = 'persons_staff_id_key_unique')`,
		).Scan(&recorded, &column, &constraint); err != nil {
			t.Fatal(err)
		}
		if recorded || column || constraint {
			t.Errorf("after the refusal: recorded %v, staff_id_key column %v, constraint %v; want none", recorded, column, constraint)
		}
		var ids []string
		rows, err := pool.Query(ctx, "SELECT staff_id FROM persons WHERE org_id = $1 ORDER BY staff_id COLLATE \"C\"", orgA)
		if err != nil {
			t.Fatal(err)
		}
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
		if strings.Join(ids, ",") != "N001,n001" {
			t.Errorf("staff IDs after the refusal = %q, want both kept as typed", ids)
		}
	})
	t.Run("AC-05/28 once one is changed 0011 applies and keys both", func(t *testing.T) {
		if _, err := pool.Exec(ctx, "UPDATE persons SET staff_id = 'n002' WHERE org_id = $1 AND staff_id = 'n001'", orgA); err != nil {
			t.Fatal(err)
		}
		if err := db.MigrateFS(ctx, pool, db.Migrations); err != nil {
			t.Fatalf("migrate after the fix: %v", err)
		}
		var keys string
		if err := pool.QueryRow(ctx, "SELECT string_agg(staff_id_key, ',' ORDER BY staff_id_key) FROM persons WHERE org_id = $1", orgA).Scan(&keys); err != nil {
			t.Fatal(err)
		}
		if keys != "n001,n002" {
			t.Errorf("keys = %q, want n001,n002", keys)
		}
	})
}

// migrationsUpTo returns the embedded migrations up to and including last.
func migrationsUpTo(t *testing.T, last string) fs.FS {
	t.Helper()
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, name := range names {
		if strings.TrimSuffix(path.Base(name), ".sql") > last {
			continue
		}
		data, err := fs.ReadFile(db.Migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	if _, ok := out["migrations/"+last+".sql"]; !ok {
		t.Fatalf("no migration %s", last)
	}
	return out
}

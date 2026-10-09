package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa055Plan returns the plan of query, one line per row.
func qa055Plan(t *testing.T, tx pgx.Tx, query string) string {
	t.Helper()
	rows, err := tx.Query(context.Background(), "EXPLAIN "+query)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

// AC-21: migration 0017's index, the sql-tester's cases 1 to 4: on the
// columns a target's events are read by, valid, a plain b-tree, used by
// audit.About's query, and built over a table that already has rows. The
// cases run as the schema owner in a transaction that is rolled back.
func TestAC21Migration0017AuditTargetsIndex(t *testing.T) {
	ctx := context.Background()
	tx, err := testdb.Admin(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	t.Run("AC-21/case 1: on org_id, target_type, target_id, occurred_at, in that order", func(t *testing.T) {
		var cols []string
		if err := tx.QueryRow(ctx, `
			SELECT array_agg(a.attname::text ORDER BY k.n)
			FROM pg_index i
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, n)
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
			WHERE i.indexrelid = 'audit_events_target'::regclass`).Scan(&cols); err != nil {
			t.Fatal(err)
		}
		if strings.Join(cols, ",") != "org_id,target_type,target_id,occurred_at" {
			t.Errorf("columns = %v", cols)
		}
	})
	t.Run("AC-21/case 2: valid, ready, not unique, a b-tree on audit_events", func(t *testing.T) {
		var valid, ready, unique bool
		var method, table string
		if err := tx.QueryRow(ctx, `
			SELECT i.indisvalid, i.indisready, i.indisunique, am.amname::text, i.indrelid::regclass::text
			FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid JOIN pg_am am ON am.oid = c.relam
			WHERE i.indexrelid = 'audit_events_target'::regclass`).Scan(&valid, &ready, &unique, &method, &table); err != nil {
			t.Fatal(err)
		}
		if !valid || !ready || unique || method != "btree" || table != "audit_events" {
			t.Errorf("valid %v ready %v unique %v method %s table %s", valid, ready, unique, method, table)
		}
	})
	t.Run("AC-21/case 3: audit.About's query, as the application role, uses the index", func(t *testing.T) {
		for _, q := range []string{"SET LOCAL ROLE vein_app", "SET LOCAL enable_seqscan = off",
			"SELECT set_config('app.org_id', '05500000-0000-4000-8000-0000000000aa', true)"} {
			if _, err := tx.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		plan := qa055Plan(t, tx, `SELECT id::text, occurred_at, actor_name, action, coalesce(before, '{}'), coalesce(after, '{}')
			FROM audit_events
			WHERE target_type = 'shift' AND target_id = '05500000-0000-4000-8000-000000000101'
			ORDER BY occurred_at, id`)
		if !strings.Contains(plan, "audit_events_target") {
			t.Errorf("plan does not use audit_events_target:\n%s", plan)
		}
		if _, err := tx.Exec(ctx, "RESET ROLE"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("AC-21/case 4: the migration's statement over a populated copy keeps its rows and builds a valid, used index", func(t *testing.T) {
		src, err := os.ReadFile("migrations/0017_audit_targets.sql")
		if err != nil {
			t.Fatal(err)
		}
		stmt := string(src)
		if !strings.Contains(stmt, "ON audit_events (") {
			t.Fatalf("migration = %s", stmt)
		}
		stmt = strings.NewReplacer("audit_events_target", "qa055_copy_target", "ON audit_events (", "ON qa055_copy (").Replace(stmt)
		for _, q := range []string{
			"CREATE TEMP TABLE qa055_copy (LIKE audit_events INCLUDING DEFAULTS) ON COMMIT DROP",
			`INSERT INTO qa055_copy (org_id, actor_kind, actor_name, action, target_type, target_id)
			 SELECT gen_random_uuid(), 'system', 'Vein', 'shift.created', 'shift', gen_random_uuid() FROM generate_series(1, 2000)`,
			stmt,
			"ANALYZE qa055_copy",
			"SET LOCAL enable_seqscan = off",
		} {
			if _, err := tx.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		var n int
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM qa055_copy),
			(SELECT indisvalid FROM pg_index WHERE indexrelid = 'qa055_copy_target'::regclass)`).Scan(&n, &valid); err != nil {
			t.Fatal(err)
		}
		if n != 2000 || !valid {
			t.Errorf("rows %d, valid %v; want 2000 rows and a valid index", n, valid)
		}
		plan := qa055Plan(t, tx, `SELECT id FROM qa055_copy WHERE org_id = '05500000-0000-4000-8000-0000000000aa' AND target_type = 'shift'
			AND target_id = '05500000-0000-4000-8000-000000000101' ORDER BY occurred_at`)
		if !strings.Contains(plan, "qa055_copy_target") {
			t.Errorf("plan does not use the index:\n%s", plan)
		}
	})
}

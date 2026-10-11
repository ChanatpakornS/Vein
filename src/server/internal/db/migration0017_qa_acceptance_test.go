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
	// Case 3 plans on a copy of audit_events that it fills itself, so the
	// plan does not depend on the shared table's statistics (VEIN-098). On a
	// young shared table, which other packages fill while this one runs, the
	// planner's estimates for audit_events_target and audit_events_time tie,
	// and it sometimes picks the smaller one. The copy has audit_events'
	// columns, its other indexes under their own names, its tenant policy,
	// and migration 0017's index from the migration's own statement.
	t.Run("AC-21/case 3: audit.About's query, as the application role, uses the index", func(t *testing.T) {
		src, err := os.ReadFile("migrations/0017_audit_targets.sql")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), "ON audit_events (") {
			t.Fatalf("migration = %s", src)
		}
		target := strings.ReplaceAll(string(src), "ON audit_events (", "ON qa098_events (")
		rows, err := tx.Query(ctx, `SELECT indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = 'audit_events' AND indexname <> 'audit_events_target'
			ORDER BY indexname`)
		if err != nil {
			t.Fatal(err)
		}
		others, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(others) == 0 {
			t.Fatal("audit_events has no other index")
		}
		var policy string
		if err := tx.QueryRow(ctx, `SELECT qual FROM pg_policies
			WHERE schemaname = 'public' AND tablename = 'audit_events' AND policyname = 'tenant_isolation'`).Scan(&policy); err != nil {
			t.Fatal(err)
		}
		setup := []string{"CREATE TEMP TABLE qa098_events (LIKE audit_events INCLUDING DEFAULTS) ON COMMIT DROP"}
		for _, def := range others {
			if !strings.Contains(def, " ON public.audit_events USING ") {
				t.Fatalf("index definition = %s", def)
			}
			setup = append(setup, strings.Replace(def, " ON public.audit_events USING ", " ON qa098_events USING ", 1))
		}
		setup = append(setup,
			target,
			// Four organisations, each with 2000 events about 200 targets,
			// half of them shifts, ten events each, in time order; the
			// shift the query asks about is one of org ...aa's.
			`INSERT INTO qa098_events (org_id, occurred_at, actor_kind, actor_name, action, target_type, target_id)
			 SELECT ('05500000-0000-4000-8000-0000000000' || o.hex)::uuid,
			        timestamptz '2026-01-01' + (k.n * interval '1 minute'),
			        'system', 'Vein',
			        CASE WHEN k.n % 2 = 0 THEN 'shift.created' ELSE 'roster.published' END,
			        CASE WHEN k.n % 2 = 0 THEN 'shift' ELSE 'roster' END,
			        ('05500000-0000-4000-8000-' || lpad(to_hex(k.n % 200 + 257), 12, '0'))::uuid
			 FROM (VALUES ('aa'), ('ab'), ('ac'), ('ad')) AS o(hex), generate_series(0, 1999) AS k(n)`,
			"ALTER TABLE qa098_events ENABLE ROW LEVEL SECURITY",
			"CREATE POLICY tenant_isolation ON qa098_events USING ("+policy+") WITH CHECK ("+policy+")",
			"GRANT SELECT ON qa098_events TO vein_app",
			"ANALYZE qa098_events",
			"SET LOCAL ROLE vein_app",
			"SET LOCAL enable_seqscan = off",
			"SELECT set_config('app.org_id', '05500000-0000-4000-8000-0000000000aa', true)",
		)
		for _, q := range setup {
			if _, err := tx.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM qa098_events
			WHERE target_type = 'shift' AND target_id = '05500000-0000-4000-8000-000000000101'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 10 {
			t.Fatalf("the application role sees %d events about the shift; want 10, its own organisation's only", n)
		}
		plan := qa055Plan(t, tx, `SELECT id::text, occurred_at, actor_name, action, coalesce(before, '{}'), coalesce(after, '{}')
			FROM qa098_events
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

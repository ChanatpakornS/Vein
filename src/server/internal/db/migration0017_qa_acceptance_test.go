package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qa055Plan returns the plan of query, run with args, one line per row.
func qa055Plan(t *testing.T, tx pgx.Tx, query string, args ...any) string {
	t.Helper()
	rows, err := tx.Query(context.Background(), "EXPLAIN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

// genericPlan returns query's generic plan, the one a prepared statement
// reused with any arguments gets, one line per row. query's parameters are
// left unbound, so it is sent as is, outside pgx's argument handling.
func genericPlan(t *testing.T, tx pgx.Tx, query string) string {
	t.Helper()
	results, err := tx.Conn().PgConn().Exec(context.Background(), "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range results {
		for _, row := range r.Rows {
			lines = append(lines, string(row[0]))
		}
	}
	return strings.Join(lines, "\n")
}

// migration0017 returns migration 0017's statement with its table renamed
// to table and its index to index.
func migration0017(t *testing.T, table, index string) string {
	t.Helper()
	src, err := os.ReadFile("migrations/0017_audit_targets.sql")
	if err != nil {
		t.Fatal(err)
	}
	stmt := string(src)
	if !strings.Contains(stmt, "CREATE INDEX audit_events_target ON audit_events (") {
		t.Fatalf("migration = %s", stmt)
	}
	return strings.NewReplacer("audit_events_target", index, "ON audit_events (", "ON "+table+" (").Replace(stmt)
}

// execAll runs stmts in tx in order and stops the test at the first that
// fails.
func execAll(t *testing.T, tx pgx.Tx, stmts ...string) {
	t.Helper()
	for _, q := range stmts {
		if _, err := tx.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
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
	// and migration 0017's index from the migration's own statement. The
	// case runs in a savepoint that is rolled back when it ends, pass or
	// fail, which undoes its role, its settings and the copy before case 4.
	t.Run("AC-21/case 3: audit.About's query, as the application role, uses the index", func(t *testing.T) {
		execAll(t, tx, "SAVEPOINT qa098")
		t.Cleanup(func() { _, _ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT qa098") })

		// The source table's row-level security and its one policy, which
		// the copy takes as they are.
		var rls bool
		if err := tx.QueryRow(ctx, "SELECT relrowsecurity FROM pg_class WHERE oid = 'audit_events'::regclass").Scan(&rls); err != nil {
			t.Fatal(err)
		}
		if !rls {
			t.Fatal("audit_events does not have row-level security enabled")
		}
		type policy struct {
			Name, Cmd       string
			Roles           []string
			Qual, WithCheck *string
		}
		rows, err := tx.Query(ctx, `SELECT policyname::text, cmd, roles::text[], qual, with_check FROM pg_policies
			WHERE schemaname = 'public' AND tablename = 'audit_events'`)
		if err != nil {
			t.Fatal(err)
		}
		policies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[policy])
		if err != nil {
			t.Fatal(err)
		}
		if len(policies) != 1 {
			t.Fatalf("audit_events has %d policies; want tenant_isolation only: %+v", len(policies), policies)
		}
		p := policies[0]
		if p.Name != "tenant_isolation" || p.Cmd != "ALL" || strings.Join(p.Roles, ",") != "public" || p.Qual == nil || p.WithCheck == nil {
			t.Fatalf("audit_events' policy is not the tenant_isolation policy for ALL to public with USING and WITH CHECK: %s %s %v %v %v",
				p.Name, p.Cmd, p.Roles, p.Qual, p.WithCheck)
		}

		// The source table's other indexes; the ones the planner weighs
		// against audit_events_target must all be there.
		rows, err = tx.Query(ctx, `SELECT indexname::text, indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = 'audit_events' AND indexname <> 'audit_events_target'
			ORDER BY indexname`)
		if err != nil {
			t.Fatal(err)
		}
		type index struct{ Name, Def string }
		others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[index])
		if err != nil {
			t.Fatal(err)
		}
		copied := map[string]bool{}
		setup := []string{"CREATE TEMP TABLE qa098_events (LIKE audit_events INCLUDING DEFAULTS)"}
		for _, ix := range others {
			if !strings.Contains(ix.Def, " ON public.audit_events USING ") {
				t.Fatalf("index definition = %s", ix.Def)
			}
			setup = append(setup, strings.Replace(ix.Def, " ON public.audit_events USING ", " ON qa098_events USING ", 1))
			copied[ix.Name] = true
		}
		for _, want := range []string{"audit_events_pkey", "audit_events_time", "audit_events_actor", "audit_events_scope_unit"} {
			if !copied[want] {
				t.Fatalf("audit_events has no index %s to copy; it has %+v", want, others)
			}
		}

		setup = append(setup,
			migration0017(t, "qa098_events", "audit_events_target"),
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
			"CREATE POLICY tenant_isolation ON qa098_events USING ("+*p.Qual+") WITH CHECK ("+*p.WithCheck+")",
			"GRANT SELECT ON qa098_events TO vein_app",
			"ANALYZE qa098_events",
			"SET LOCAL ROLE vein_app",
			"SELECT set_config('app.org_id', '05500000-0000-4000-8000-0000000000aa', true)",
		)
		execAll(t, tx, setup...)

		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM qa098_events
			WHERE target_type = 'shift' AND target_id = '05500000-0000-4000-8000-000000000101'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 10 {
			t.Fatalf("the application role sees %d events about the shift; want 10, its own organisation's only", n)
		}

		// audit.About's own text, on the copy, planned both for the
		// arguments it is given and as the generic plan a reused prepared
		// statement gets.
		if !strings.Contains(audit.AboutSQL, "FROM audit_events\n") {
			t.Fatalf("audit.AboutSQL = %s", audit.AboutSQL)
		}
		about := strings.Replace(audit.AboutSQL, "FROM audit_events\n", "FROM qa098_events\n", 1)
		for name, plan := range map[string]string{
			"custom":  qa055Plan(t, tx, about, "shift", "05500000-0000-4000-8000-000000000101"),
			"generic": genericPlan(t, tx, about),
		} {
			if !strings.Contains(plan, "audit_events_target") {
				t.Errorf("%s plan does not use audit_events_target:\n%s", name, plan)
			}
		}
	})
	t.Run("AC-21/case 4: the migration's statement over a populated copy keeps its rows and builds a valid, used index", func(t *testing.T) {
		// Case 3's role and settings end with its savepoint, pass or fail.
		var role, org string
		if err := tx.QueryRow(ctx, "SELECT current_user::text, coalesce(current_setting('app.org_id', true), '')").Scan(&role, &org); err != nil {
			t.Fatal(err)
		}
		if role == "vein_app" || org != "" {
			t.Fatalf("case 3 left role %s and app.org_id %q behind", role, org)
		}
		execAll(t, tx,
			"CREATE TEMP TABLE qa055_copy (LIKE audit_events INCLUDING DEFAULTS)",
			`INSERT INTO qa055_copy (org_id, actor_kind, actor_name, action, target_type, target_id)
			 SELECT gen_random_uuid(), 'system', 'Vein', 'shift.created', 'shift', gen_random_uuid() FROM generate_series(1, 2000)`,
			migration0017(t, "qa055_copy", "qa055_copy_target"),
			"ANALYZE qa055_copy",
			"SET LOCAL enable_seqscan = off",
		)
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

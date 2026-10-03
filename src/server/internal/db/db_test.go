package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestMigrateIsRepeatable(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, admin); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	var applied bool
	err := admin.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0001_tenancy')").Scan(&applied)
	if err != nil || !applied {
		t.Errorf("0001_tenancy recorded = %v, err %v", applied, err)
	}
}

func TestAC58InOrgScopesRowsToTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgA, orgB := newOrgID(t, pool), newOrgID(t, pool)
	for _, id := range []string{orgA, orgB} {
		testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
			return err
		})
	}

	testdb.InOrg(t, pool, orgA, func(tx pgx.Tx) error {
		var visible []string
		rows, err := tx.Query(ctx, "SELECT id::text FROM orgs")
		if err != nil {
			return err
		}
		visible, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(visible) != 1 || visible[0] != orgA {
			t.Errorf("visible orgs = %v, want only %s", visible, orgA)
		}
		return nil
	})
}

func TestAC58OutsideInOrgNoTenantRowIsVisible(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("orgs visible without InOrg = %d, want 0", n)
	}
}

func TestAC58InOrgRejectsRowsForAnotherOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	err := db.InOrg(ctx, pool, newOrgID(t, pool), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES (gen_random_uuid(), 'Other')")
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("insert for another org: error = %v, want row-level security violation (42501)", err)
	}
}

// nonTenantTables hold no organisation's data, so they need no tenant policy,
// and the app role must hold no privilege on them. Review every entry.
var nonTenantTables = map[string]bool{"schema_migrations": true}

// reviewedRelations are the views, materialized views and foreign tables in
// schema public that a review has found to leak no organisation's rows. A
// view must also have security_invoker, or it reads tables as its owner,
// whom row-level security does not restrict. Empty: there are none yet.
var reviewedRelations = map[string]bool{}

// AC-58: a table without row-level security would show every organisation's
// rows, so every table the migrations create must carry the tenant policy.
// A view, materialized view, foreign table or SECURITY DEFINER function can
// also bypass it, so none may exist without review.
func TestAC58EveryTableHasTheTenantPolicy(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	leaks, tenantTables := tenantLeaks(t, admin, appRole, nonTenantTables, reviewedRelations)
	for _, leak := range leaks {
		t.Error(leak)
	}
	if tenantTables == 0 {
		t.Error("no tenant tables found; did the migrations run?")
	}
}

// catalog is a pool or transaction to read the system catalogs through.
type catalog interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// tenantLeaks returns each way the objects in schema public could show one
// organisation's rows to another, and the number of tenant tables it checked.
// appRole is the role the server connects as; nonTenant and reviewed are the
// allowlists above.
//
// A tenant table needs row-level security on and a tenant_isolation policy
// for all commands with both USING and WITH CHECK. A view, materialized view
// or foreign table is a leak unless reviewed, and a reviewed view needs
// security_invoker. A SECURITY DEFINER function runs as its owner, whom
// row-level security does not restrict, so none may exist.
func tenantLeaks(t *testing.T, q catalog, appRole string, nonTenant, reviewed map[string]bool) (leaks []string, tenantTables int) {
	t.Helper()
	ctx := context.Background()
	rows, err := q.Query(ctx, `
		SELECT c.relname, c.relkind::text, c.relrowsecurity,
		       p.oid IS NOT NULL, coalesce(p.polcmd::text, ''), p.polqual IS NOT NULL, p.polwithcheck IS NOT NULL,
		       has_table_privilege($1::name, c.oid, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		         OR has_any_column_privilege($1::name, c.oid, 'SELECT, INSERT, UPDATE, REFERENCES'),
		       coalesce((SELECT o.option_value::boolean FROM pg_options_to_table(c.reloptions) o
		                 WHERE o.option_name = 'security_invoker'), false)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_policy p ON p.polrelid = c.oid AND p.polname = 'tenant_isolation'
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		ORDER BY c.relname`, appRole)
	if err != nil {
		t.Fatal(err)
	}
	type relation struct {
		name, kind                    string
		rls, hasPolicy                bool
		command                       string
		hasUsing, hasCheck            bool
		appHasAccess, securityInvoker bool
	}
	relations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (relation, error) {
		var r relation
		err := row.Scan(&r.name, &r.kind, &r.rls, &r.hasPolicy, &r.command, &r.hasUsing, &r.hasCheck,
			&r.appHasAccess, &r.securityInvoker)
		return r, err
	})
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]string{"v": "view", "m": "materialized view", "f": "foreign table"}
	seen := map[string]bool{}
	for _, r := range relations {
		seen[r.name] = true
		switch {
		case kinds[r.kind] != "":
			switch {
			case !reviewed[r.name]:
				leaks = append(leaks, fmt.Sprintf("%s %s is not in reviewedRelations; it may show every organisation's rows",
					kinds[r.kind], r.name))
			case r.kind == "v" && !r.securityInvoker:
				leaks = append(leaks, fmt.Sprintf("view %s lacks security_invoker, so it reads tables as its owner, bypassing row-level security",
					r.name))
			}
		case nonTenant[r.name]:
			if r.appHasAccess {
				leaks = append(leaks, fmt.Sprintf("non-tenant table %s: role %s holds a privilege on it; want none", r.name, appRole))
			}
		default:
			tenantTables++
			if !r.rls || !r.hasPolicy || r.command != "*" || !r.hasUsing || !r.hasCheck {
				leaks = append(leaks, fmt.Sprintf("table %s: row-level security = %v, tenant_isolation policy = %v, "+
					"command = %q, USING = %v, WITH CHECK = %v; want true, true, \"*\" (ALL), true, true",
					r.name, r.rls, r.hasPolicy, r.command, r.hasUsing, r.hasCheck))
			}
		}
	}
	for _, allowlist := range []struct {
		name  string
		names map[string]bool
	}{{"nonTenantTables", nonTenant}, {"reviewedRelations", reviewed}} {
		for name := range allowlist.names {
			if !seen[name] {
				leaks = append(leaks, fmt.Sprintf("%s lists %s, which does not exist in schema public; remove it", allowlist.name, name))
			}
		}
	}

	rows, err = q.Query(ctx, `
		SELECT p.oid::regprocedure::text
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.prosecdef
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	definers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range definers {
		leaks = append(leaks, fmt.Sprintf("function %s is SECURITY DEFINER, so it runs as its owner, bypassing row-level security", fn))
	}
	return leaks, tenantTables
}

func newOrgID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

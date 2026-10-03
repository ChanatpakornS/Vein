package db_test

import (
	"context"
	"errors"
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

// nonTenantTables hold no organisation's data, so they need no tenant policy.
var nonTenantTables = map[string]bool{"schema_migrations": true}

// AC-58: a table without row-level security would show every organisation's
// rows, so every table the migrations create must carry the tenant policy.
func TestAC58EveryTableHasTheTenantPolicy(t *testing.T) {
	admin := testdb.Admin(t)
	rows, err := admin.Query(context.Background(), `
		SELECT c.relname, c.relrowsecurity,
		       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'tenant_isolation')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	type table struct {
		name      string
		rls       bool
		hasPolicy bool
	}
	tables, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (table, error) {
		var tb table
		err := row.Scan(&tb.name, &tb.rls, &tb.hasPolicy)
		return tb, err
	})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, tb := range tables {
		if nonTenantTables[tb.name] {
			continue
		}
		checked++
		if !tb.rls || !tb.hasPolicy {
			t.Errorf("table %s: row-level security = %v, tenant_isolation policy = %v; want both",
				tb.name, tb.rls, tb.hasPolicy)
		}
	}
	if checked == 0 {
		t.Error("no tenant tables found; did the migrations run?")
	}
}

func newOrgID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

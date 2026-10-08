package db_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): the owner of a table can turn its row-level security off,
// even when the table forces it, so OpenApp refuses a role that owns, or can
// SET ROLE to the owner of, any table with row-level security. And only a
// tenant_isolation policy, which migration 0001 creates, makes a database
// count as migrated.
func TestAC58OpenAppRefusesTheOwnerOfAForcedTable(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()
	adminURL := parseURL(t, admin.Config().ConnString())
	appURL := parseURL(t, app.Config().ConnString())

	t.Run("AC-58/refuses a role that owns a table that forces row-level security", func(t *testing.T) {
		owner := scratchRole(t, admin, "NOLOGIN")
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE tenant_scratch (org_id uuid NOT NULL);
			ALTER TABLE tenant_scratch ENABLE ROW LEVEL SECURITY;
			ALTER TABLE tenant_scratch FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON tenant_scratch USING (true);
			ALTER TABLE tenant_scratch OWNER TO `+owner); err != nil {
			t.Fatal(err)
		}
		_, roleURL := scratchLoginRole(t, admin, scratchURL, "NOINHERIT IN ROLE "+owner)
		expectRefused(t, roleURL, "which owns a table with row-level security")
	})

	// The README promises any membership: one that grants neither the role's
	// privileges nor SET ROLE today can be changed to grant both by whoever
	// administers the role, without the app role reconnecting.
	t.Run("AC-58/refuses a member of a superuser role granted WITH INHERIT FALSE, SET FALSE", func(t *testing.T) {
		super := scratchRole(t, admin, "NOLOGIN SUPERUSER")
		role, roleURL := scratchLoginRole(t, admin, adminURL, "")
		if _, err := admin.Exec(ctx, "GRANT "+super+" TO "+role+" WITH INHERIT FALSE, SET FALSE"); err != nil {
			t.Fatal(err)
		}
		// The role cannot SET ROLE to super, so the refusal says only that
		// it is a member.
		expectRefused(t, roleURL, fmt.Sprintf("role %q is a member of %q, which is a superuser", role, super))
	})

	t.Run("AC-58/treats a database with row-level security but no tenant_isolation policy as not migrated", func(t *testing.T) {
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE other_app (x int);
			ALTER TABLE other_app ENABLE ROW LEVEL SECURITY;`); err != nil {
			t.Fatal(err)
		}
		u := *appURL
		u.Path = scratchURL.Path
		pool, err := db.OpenApp(ctx, u.String())
		if err == nil {
			pool.Close()
			t.Fatal("OpenApp accepted a database without a tenant_isolation policy, want ErrNotMigrated")
		}
		if !errors.Is(err, db.ErrNotMigrated) {
			t.Errorf("error = %v, want ErrNotMigrated", err)
		}
	})
}

// AC-58 (VEIN-013): InOrg takes only a *db.AppPool, which only OpenApp and
// OpenAppConfig make, after the checks above, so a tenant transaction never
// runs on a pool those checks did not pass.
func TestAC58InOrgTakesOnlyTheCheckedPool(t *testing.T) {
	t.Run("AC-58/InOrg's pool is a *db.AppPool", func(t *testing.T) {
		if got, want := reflect.TypeOf(db.InOrg).In(1), reflect.TypeFor[*db.AppPool](); got != want {
			t.Errorf("InOrg takes its pool as %v, want %v", got, want)
		}
	})

	t.Run("AC-58/no other package can wrap a pool in an AppPool", func(t *testing.T) {
		typ := reflect.TypeFor[db.AppPool]()
		for i := range typ.NumField() {
			if f := typ.Field(i); f.IsExported() {
				t.Errorf("AppPool has the exported field %s, so another package could set its pool", f.Name)
			}
		}
	})

	t.Run("AC-58/OpenAppConfig returns an error for no configuration", func(t *testing.T) {
		pool, err := db.OpenAppConfig(context.Background(), nil)
		if err == nil {
			pool.Close()
			t.Fatal("OpenAppConfig(nil) succeeded, want an error")
		}
	})

	t.Run("AC-58/OpenAppConfig returns an error for a configuration with no connection settings", func(t *testing.T) {
		cfg := testdb.New(t).Config()
		cfg.ConnConfig = nil
		var pool *db.AppPool
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("OpenAppConfig with a nil ConnConfig panicked (%v), want an error", p)
				}
			}()
			pool, err = db.OpenAppConfig(context.Background(), cfg)
		}()
		if err == nil {
			pool.Close()
			t.Fatal("OpenAppConfig with a nil ConnConfig succeeded, want an error")
		}
	})

	t.Run("AC-58/OpenAppConfig refuses the schema owner, as OpenApp does", func(t *testing.T) {
		pool, err := db.OpenAppConfig(context.Background(), testdb.Admin(t).Config())
		if err == nil {
			pool.Close()
			t.Fatal("OpenAppConfig accepted the schema owner, want ErrRoleBypassesRLS")
		}
		if !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("error = %v, want ErrRoleBypassesRLS", err)
		}
	})
}

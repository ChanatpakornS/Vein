package main

import (
	"context"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 in production: src/deploy/sql/roles.sql, run by an admin with only
// CREATEROLE and CREATEDB, as a managed server's admin user is, makes a
// database that an owner who is no superuser migrates, and that vein-api
// serves as vein_app, which row-level security restricts.
func TestAC58TheProductionRolesNeedNoSuperuser(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))

	t.Run("AC-58/without a password the script stops and creates nothing", func(t *testing.T) {
		name, _ := freshName(t, "db")
		out, err := p.roles(name, "VEIN_APP_PASSWORD="+p.appPassword)
		if err == nil || !strings.Contains(out, "VEIN_OWNER_PASSWORD is not set") {
			t.Fatalf("roles.sql without VEIN_OWNER_PASSWORD = %v, %s; want it refused", err, out)
		}
		var n int
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM pg_roles WHERE rolname = $1", p.owner).Scan(&n); err != nil || n != 0 {
			t.Errorf("the owner exists (%d, %v) after the refusal", n, err)
		}
	})

	database := p.database(t, admin)

	t.Run("AC-58/the owner owns the database and is no superuser; only Vein's roles connect", func(t *testing.T) {
		var dbOwner string
		var super, createDB, createRole, bypass, publicConnects, appCreates bool
		err := admin.QueryRow(ctx, `
			SELECT pg_get_userbyid(d.datdba), r.rolsuper, r.rolcreatedb, r.rolcreaterole, r.rolbypassrls,
				has_database_privilege('public', d.datname, 'CONNECT'),
				has_database_privilege('vein_app', d.datname, 'CREATE')
			FROM pg_database d, pg_roles r WHERE d.datname = $1 AND r.rolname = $2`, database, p.owner).
			Scan(&dbOwner, &super, &createDB, &createRole, &bypass, &publicConnects, &appCreates)
		if err != nil {
			t.Fatal(err)
		}
		if dbOwner != p.owner || super || createDB || createRole || bypass || publicConnects || appCreates {
			t.Errorf("owner %s, superuser %v, createdb %v, createrole %v, bypassrls %v, PUBLIC connects %v, vein_app creates %v",
				dbOwner, super, createDB, createRole, bypass, publicConnects, appCreates)
		}
	})

	t.Run("AC-58/a second run changes nothing and succeeds", func(t *testing.T) {
		if out, err := p.roles(database, p.passwords()...); err != nil {
			t.Fatalf("second run: %v\n%s", err, out)
		}
	})

	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(database)})); err != nil {
		t.Fatalf("migrate as %s: %v", p.owner, err)
	}
	t.Run("AC-58/vein-api serves the migrated database as vein_app", func(t *testing.T) {
		pool, err := db.OpenApp(ctx, p.appURL(database))
		if err != nil {
			t.Fatalf("OpenApp as vein_app: %v", err)
		}
		pool.Close()
	})
}

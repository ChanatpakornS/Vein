package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 in production: roles.sql refuses what it cannot trust, an empty
// password, an owner that already holds an attribute that escapes
// row-level security or changes the cluster, or a database another role
// owns, with an error and a non-zero exit, before it changes anything.
func TestAC58TheRolesScriptRefusesWhatItCannotTrust(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	// refused runs roles.sql for a new database, which it drops when the
	// test ends, and checks that the script exits non-zero with want in its
	// output.
	refused := func(t *testing.T, p *production, name, want string, env ...string) {
		t.Helper()
		dropDatabase(t, admin, name)
		out, err := p.roles(name, env...)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() == 0 || !strings.Contains(out, want) {
			t.Fatalf("roles.sql = %v, %s; want a non-zero exit and %q", err, out, want)
		}
	}
	exists := func(t *testing.T, catalog, column, name string) bool {
		t.Helper()
		var ok bool
		// catalog and column are constants of this test.
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT FROM "+catalog+" WHERE "+column+" = $1)", name).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	for _, tc := range []struct {
		name, empty, other string
	}{
		{"AC-58/an empty VEIN_OWNER_PASSWORD is refused and creates nothing", "VEIN_OWNER_PASSWORD", "VEIN_APP_PASSWORD"},
		{"AC-58/an empty VEIN_APP_PASSWORD is refused and creates nothing", "VEIN_APP_PASSWORD", "VEIN_OWNER_PASSWORD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProduction(t, admin, app)
			name, _ := freshName(t, "db")
			refused(t, p, name, tc.empty+" is empty", tc.empty+"=", tc.other+"=not-empty")
			if exists(t, "pg_roles", "rolname", p.owner) || exists(t, "pg_database", "datname", name) {
				t.Errorf("the owner or the database exists after the refusal")
			}
		})
	}

	t.Run("AC-58/an owner that already exists with CREATEDB stops the script", func(t *testing.T) {
		p := newProduction(t, admin, app)
		if _, err := admin.Exec(ctx, "CREATE ROLE "+pgx.Identifier{p.owner}.Sanitize()+" LOGIN CREATEDB"); err != nil {
			t.Fatal(err)
		}
		name, _ := freshName(t, "db")
		refused(t, p, name, "role "+p.owner+" already exists with CREATEDB", p.passwords()...)
		if exists(t, "pg_database", "datname", name) {
			t.Errorf("the database %s exists after the refusal", name)
		}
	})

	t.Run("AC-58/a database that another role owns stops the script", func(t *testing.T) {
		p := newProduction(t, admin, app)
		name, _ := freshName(t, "db")
		dropDatabase(t, admin, name)
		if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" OWNER "+pgx.Identifier{p.admin}.Sanitize()); err != nil {
			t.Fatal(err)
		}
		refused(t, p, name, "database "+name+" already exists, owned by "+p.admin+", not "+p.owner, p.passwords()...)
		if exists(t, "pg_roles", "rolname", p.owner) {
			t.Errorf("the owner %s exists after the refusal", p.owner)
		}
	})
}

// dropDatabase drops the database name, if it exists, when the test ends.
// Register it before anything may create the database, so that a failure
// after the database is made cannot leak it.
func dropDatabase(t *testing.T, admin *pgxpool.Pool, name string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
}

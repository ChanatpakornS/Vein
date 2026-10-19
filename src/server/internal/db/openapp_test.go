package db_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58: row-level security does not restrict a superuser, a BYPASSRLS role
// or a role with the privileges of a table's owner, so the application's
// pool must never connect as one.
func TestAC58OpenAppRefusesARoleThatBypassesRowLevelSecurity(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()
	adminURL := parseURL(t, admin.Config().ConnString())

	t.Run("AC-58/accepts the app role", func(t *testing.T) {
		pool, err := db.OpenApp(ctx, app.Config().ConnString())
		if err != nil {
			t.Fatalf("OpenApp as the app role: %v", err)
		}
		pool.Close()
	})

	t.Run("AC-58/refuses the schema owner, a superuser", func(t *testing.T) {
		expectRefused(t, adminURL.String(), "is a superuser")
	})

	t.Run("AC-58/refuses a URL without a user when PGUSER names a superuser", func(t *testing.T) {
		password, _ := adminURL.User.Password()
		t.Setenv("PGUSER", adminURL.User.Username())
		t.Setenv("PGPASSWORD", password)
		noUser := *adminURL
		noUser.User = nil

		// The premise: pgx completes the URL from PGUSER and connects.
		pool, err := db.Open(ctx, noUser.String())
		if err != nil {
			t.Fatalf("precondition: Open without a user did not connect through PGUSER: %v", err)
		}
		pool.Close()

		expectRefused(t, noUser.String(), "is a superuser")
	})

	t.Run("AC-58/refuses a superuser session whose current role is the app role", func(t *testing.T) {
		var appRole string
		if err := app.QueryRow(ctx, "SELECT current_user").Scan(&appRole); err != nil {
			t.Fatal(err)
		}
		u := *adminURL
		// pgx does not read "+" in a query value as a space, so encode it as %20.
		options := strings.ReplaceAll(url.QueryEscape("-c role="+appRole), "+", "%20")
		u.RawQuery += "&options=" + options

		// The premise: the session's current role is the app role, but
		// RESET ROLE would return it to the superuser.
		pool, err := db.Open(ctx, u.String())
		if err != nil {
			t.Fatalf("precondition: Open with a role option: %v", err)
		}
		var current, session string
		err = pool.QueryRow(ctx, "SELECT current_user, session_user").Scan(&current, &session)
		pool.Close()
		if err != nil || current != appRole || session != adminURL.User.Username() {
			t.Fatalf("precondition: current_user %q, session_user %q, error %v; want %q and %q",
				current, session, err, appRole, adminURL.User.Username())
		}

		expectRefused(t, u.String(), "is a superuser")
	})

	t.Run("AC-58/refuses a BYPASSRLS role and closes its connections", func(t *testing.T) {
		role, roleURL := scratchLoginRole(t, admin, adminURL, "BYPASSRLS")
		expectRefused(t, roleURL, "has BYPASSRLS")
		waitForNoSessions(t, admin, role)
	})

	var owner string
	if err := admin.QueryRow(ctx,
		"SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'orgs'::regclass",
	).Scan(&owner); err != nil {
		t.Fatal(err)
	}

	t.Run("AC-58/refuses a role with the privileges of the orgs owner", func(t *testing.T) {
		_, roleURL := scratchLoginRole(t, admin, adminURL, "IN ROLE "+pgx.Identifier{owner}.Sanitize())
		expectRefused(t, roleURL, "which is a superuser")
	})

	// A role can SET ROLE to any role it is a member of, whether or not it
	// inherits that role's privileges, and role attributes such as SUPERUSER
	// and BYPASSRLS are never inherited, only taken on by SET ROLE.
	t.Run("AC-58/refuses a NOINHERIT member of the orgs owner, which can SET ROLE to it", func(t *testing.T) {
		_, roleURL := scratchLoginRole(t, admin, adminURL, "NOINHERIT IN ROLE "+pgx.Identifier{owner}.Sanitize())
		expectRefused(t, roleURL, "which is a superuser")
	})

	t.Run("AC-58/refuses a NOINHERIT member of a BYPASSRLS role", func(t *testing.T) {
		bypass := scratchRole(t, admin, "NOLOGIN BYPASSRLS")
		_, roleURL := scratchLoginRole(t, admin, adminURL, "NOINHERIT IN ROLE "+bypass)
		expectRefused(t, roleURL, "which has BYPASSRLS")
	})

	t.Run("AC-58/refuses a NOINHERIT member of a superuser role", func(t *testing.T) {
		super := scratchRole(t, admin, "NOLOGIN SUPERUSER")
		_, roleURL := scratchLoginRole(t, admin, adminURL, "NOINHERIT IN ROLE "+super)
		expectRefused(t, roleURL, "which is a superuser")
	})

	// orgs belongs to a superuser here, so the cases above would be refused
	// for that alone. This one has an owner that is no superuser, in a
	// scratch database, so the tenant guard never sees its table.
	t.Run("AC-58/refuses a NOINHERIT member of a table owner that is no superuser", func(t *testing.T) {
		tableOwner := scratchRole(t, admin, "NOLOGIN")
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE tenant_scratch (org_id uuid NOT NULL);
			ALTER TABLE tenant_scratch ENABLE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON tenant_scratch USING (true);
			ALTER TABLE tenant_scratch OWNER TO `+tableOwner); err != nil {
			t.Fatal(err)
		}
		_, roleURL := scratchLoginRole(t, admin, scratchURL, "NOINHERIT IN ROLE "+tableOwner)

		// The premise: the app role, which is no member of the owner, is
		// accepted on the same database.
		appURL := parseURL(t, app.Config().ConnString())
		appURL.Path = scratchURL.Path
		pool, err := db.OpenApp(ctx, appURL.String())
		if err != nil {
			t.Fatalf("precondition: OpenApp as the app role on the scratch database: %v", err)
		}
		pool.Close()

		expectRefused(t, roleURL, "which owns a table with row-level security")
	})

	// Until Migrate has run, no table has row-level security and no
	// tenant_isolation policy exists, so OpenApp cannot tell whether the role
	// owns a tenant table.
	t.Run("AC-58/refuses a database where no table has row-level security yet", func(t *testing.T) {
		_, scratchURL := scratchDatabase(t, admin, adminURL)
		appURL := parseURL(t, app.Config().ConnString())
		appURL.Path = scratchURL.Path

		pool, err := db.OpenApp(ctx, appURL.String())
		if err == nil {
			pool.Close()
			t.Fatal("OpenApp accepted a database without row-level security, want ErrNotMigrated")
		}
		if !errors.Is(err, db.ErrNotMigrated) || !strings.Contains(err.Error(), "run Migrate first") {
			t.Errorf("error = %v, want ErrNotMigrated saying to run Migrate first", err)
		}
	})
}

// expectRefused fails the test unless OpenApp refuses rawURL with
// ErrRoleBypassesRLS, giving a reason that contains reason.
func expectRefused(t *testing.T, rawURL, reason string) {
	t.Helper()
	pool, err := db.OpenApp(context.Background(), rawURL)
	if err == nil {
		pool.Close()
		t.Fatal("OpenApp succeeded, want ErrRoleBypassesRLS")
	}
	if !errors.Is(err, db.ErrRoleBypassesRLS) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("error = %v, want ErrRoleBypassesRLS because the role %s", err, reason)
	}
}

// scratchRole creates a role with a scratch name (testdb.ScratchName) and
// the given attributes, drops it when the test ends, and returns its name.
func scratchRole(t *testing.T, admin *pgxpool.Pool, attributes string) string {
	t.Helper()
	role := testdb.ScratchName(t, "role")
	// CREATE ROLE takes no parameters; the name is letters, digits and '_'.
	if _, err := admin.Exec(context.Background(), "CREATE ROLE "+role+" "+attributes); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+role); err != nil {
			t.Errorf("drop scratch role %s: %v", role, err)
		}
	})
	return role
}

// scratchDatabase creates an empty database with a scratch name
// (testdb.ScratchName) and returns a pool connected to it as admin's role
// and a URL like base for it. When the test ends it closes the pool and
// drops the database, so register the roles that own objects in it first:
// cleanup runs last-in, first-out.
func scratchDatabase(t *testing.T, admin *pgxpool.Pool, base *url.URL) (*pgxpool.Pool, *url.URL) {
	t.Helper()
	ctx := context.Background()
	name := testdb.ScratchName(t, "db")
	// CREATE DATABASE takes no parameters; the name is letters, digits and '_'.
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
	u := *base
	u.Path = "/" + name
	adminURL := parseURL(t, admin.Config().ConnString())
	adminURL.Path = u.Path
	pool, err := db.Open(ctx, adminURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, &u
}

// parseURL parses a test database connection string, which must be a URL.
func parseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil {
		t.Fatal("this test needs VEIN_TEST_ADMIN_URL as a postgres:// URL with a user")
	}
	return u
}

// scratchLoginRole creates a login role with a scratch name
// (testdb.ScratchName), a random password and the given attributes, drops it
// when the test ends, and returns its name and a URL like base that connects
// as it.
func scratchLoginRole(t *testing.T, admin *pgxpool.Pool, base *url.URL, attributes string) (role, roleURL string) {
	t.Helper()
	ctx := context.Background()
	role = testdb.ScratchName(t, "login")
	password := randomSuffix(t)
	// CREATE ROLE takes no parameters; the name is letters, digits and '_',
	// the password random hex.
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' "+attributes); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+role); err != nil {
			t.Errorf("drop scratch role %s: %v", role, err)
		}
	})
	u := *base
	u.User = url.UserPassword(role, password)
	return role, u.String()
}

// waitForNoSessions fails the test unless role's sessions end within a few
// seconds; the server ends a session shortly after its client closes it.
func waitForNoSessions(t *testing.T, admin *pgxpool.Pool, role string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int
		if err := admin.QueryRow(context.Background(),
			"SELECT count(*) FROM pg_stat_activity WHERE usename = $1", role,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions of %s still open 10s after OpenApp refused it; want the pool closed", n, role)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

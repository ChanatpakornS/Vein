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
		expectRefused(t, adminURL.String())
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

		expectRefused(t, noUser.String())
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

		expectRefused(t, u.String())
	})

	t.Run("AC-58/refuses a BYPASSRLS role and closes its connections", func(t *testing.T) {
		role, roleURL := scratchLoginRole(t, admin, adminURL, "BYPASSRLS")
		expectRefused(t, roleURL)
		waitForNoSessions(t, admin, role)
	})

	t.Run("AC-58/refuses a role with the privileges of the orgs owner", func(t *testing.T) {
		var owner string
		if err := admin.QueryRow(ctx,
			"SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'orgs'::regclass",
		).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		_, roleURL := scratchLoginRole(t, admin, adminURL, "IN ROLE "+pgx.Identifier{owner}.Sanitize())
		expectRefused(t, roleURL)
	})
}

// expectRefused fails the test unless OpenApp refuses rawURL with
// ErrRoleBypassesRLS.
func expectRefused(t *testing.T, rawURL string) {
	t.Helper()
	pool, err := db.OpenApp(context.Background(), rawURL)
	if err == nil {
		pool.Close()
		t.Fatal("OpenApp succeeded, want ErrRoleBypassesRLS")
	}
	if !errors.Is(err, db.ErrRoleBypassesRLS) {
		t.Fatalf("error = %v, want ErrRoleBypassesRLS", err)
	}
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

// scratchLoginRole creates a login role with a random name and password and
// the given attributes, drops it when the test ends, and returns its name and
// a URL like base that connects as it.
func scratchLoginRole(t *testing.T, admin *pgxpool.Pool, base *url.URL, attributes string) (role, roleURL string) {
	t.Helper()
	ctx := context.Background()
	role = "vein_scratch_" + randomSuffix(t)
	password := randomSuffix(t)
	// CREATE ROLE takes no parameters; both values are random hex.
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

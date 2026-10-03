// Package testdb gives tests a connection to a migrated PostgreSQL database.
//
// Tests share one database. They stay independent because each test creates
// its own organisations, and row-level security hides every other tenant.
package testdb

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Defaults match compose.yaml and dev/initdb/01-roles.sql.
const (
	defaultAdminURL = "postgres://vein:vein@localhost:55432/vein_test?sslmode=disable"
	defaultAppURL   = "postgres://vein_app:vein_app@localhost:55432/vein_test?sslmode=disable"
)

var (
	migrateOnce sync.Once
	migrateErr  error
)

// New returns a pool connected as the application role to the test database,
// migrating it first. It fails the test if row-level security would not
// restrict that role (see db.OpenApp). Override the URLs with
// VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	// db.OpenApp refuses a database that has not been migrated, since only
	// then can it check the role against the tenant tables' owners.
	migrated(t)
	return open(t, db.OpenApp, env("VEIN_TEST_APP_URL", defaultAppURL))
}

// Admin returns a pool connected as the schema owner, for tests of migrations.
// Row-level security does not apply to it.
func Admin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	migrated(t)
	return open(t, db.Open, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
}

// InOrg runs fn with db.InOrg and fails the test if it returns an error.
func InOrg(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) {
	t.Helper()
	if err := db.InOrg(context.Background(), pool, orgID, fn); err != nil {
		t.Fatal(err)
	}
}

// migrated migrates the test database once per test binary and fails the test
// if that failed.
func migrated(t *testing.T) {
	t.Helper()
	migrateOnce.Do(func() { migrateErr = migrate(context.Background()) })
	if migrateErr != nil {
		t.Fatalf("test database: %v (is PostgreSQL up on localhost:55432? see compose.yaml, or set VEIN_TEST_ADMIN_URL and VEIN_TEST_APP_URL)", migrateErr)
	}
}

// open connects with openFn and closes the pool when the test ends.
func open(t *testing.T, openFn func(context.Context, string) (*pgxpool.Pool, error), url string) *pgxpool.Pool {
	t.Helper()
	pool, err := openFn(context.Background(), url)
	if err != nil {
		t.Fatalf("test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func migrate(ctx context.Context) error {
	admin, err := db.Open(ctx, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
	if err != nil {
		return err
	}
	defer admin.Close()
	return db.Migrate(ctx, admin)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

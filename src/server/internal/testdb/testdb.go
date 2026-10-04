// Package testdb gives tests a connection to a migrated PostgreSQL database.
//
// Tests share one database. They stay independent because each test creates
// its own organisations, and row-level security hides every other tenant.
package testdb

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

var errRolledBack = errors.New("testdb: rolled back by the test")

// InOrgRolledBack runs fn through db.InOrg and then rolls the transaction
// back, so the case leaves nothing behind. It returns fn's error, or nil when
// fn succeeded.
func InOrgRolledBack(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
	t.Helper()
	err := db.InOrg(context.Background(), pool, orgID, func(tx pgx.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return errRolledBack
	})
	if errors.Is(err, errRolledBack) {
		return nil
	}
	return err
}

// BeginInOrg starts a transaction at isolation level iso, scoped to orgID as
// db.InOrg scopes one, for a test that ends it itself, or keeps it open while
// another transaction runs. It is rolled back when the test ends unless it
// was committed. Its first statement, which scopes it, takes the snapshot
// that repeatable read and serializable keep.
func BeginInOrg(t *testing.T, pool *pgxpool.Pool, orgID string, iso pgx.TxIsoLevel) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: iso})
	if err != nil {
		t.Fatal(err)
	}
	// After a commit, or on a closed connection, this does nothing; nothing
	// else in the transaction is kept.
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
	return tx
}

// NewID returns a fresh UUID that names nothing.
func NewID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// BackendPID returns the PostgreSQL backend process ID of tx's connection.
func BackendPID(t *testing.T, tx pgx.Tx) int32 {
	t.Helper()
	var pid int32
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// WaitUntilBlocked returns once backend pid waits for a lock. It fails the
// test if done delivers first, as the call it waits on then took no lock that
// another transaction held, or if pid has not waited within 30 seconds.
func WaitUntilBlocked(t *testing.T, pool *pgxpool.Pool, pid int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("the call finished (error %v) without waiting for a lock", err)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(context.Background(),
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid,
		).Scan(&waiting); err != nil {
			t.Fatalf("pg_stat_activity: %v", err)
		}
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the call did not wait for a lock within 30 seconds")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ErrNoDatabase is what a NoDatabaseTx returns from each call that would
// reach the database.
var ErrNoDatabase = errors.New("testdb: the database was reached")

// NoDatabaseTx returns a transaction that fails the test if anything reaches
// it, for a test that a call refuses its input before it asks the database
// anything. Begin, Exec, Query and QueryRow each fail the test and return
// ErrNoDatabase; its other methods panic.
func NoDatabaseTx(t *testing.T) pgx.Tx {
	return noDatabaseTx{t: t}
}

// noDatabaseTx overrides the methods through which a savepoint or a statement
// reaches the database. The others are the nil embedded interface's.
type noDatabaseTx struct {
	pgx.Tx
	t *testing.T
}

// Each method marks itself a helper, so the failure names the line of the
// call under test that reached the database.

func (tx noDatabaseTx) Begin(context.Context) (pgx.Tx, error) {
	tx.t.Helper()
	tx.t.Error("a savepoint was begun: the call under test reached the database")
	return nil, ErrNoDatabase
}

func (tx noDatabaseTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	tx.t.Helper()
	tx.t.Errorf("%q was run: the call under test reached the database", sql)
	return pgconn.CommandTag{}, ErrNoDatabase
}

func (tx noDatabaseTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	tx.t.Helper()
	tx.t.Errorf("%q was run: the call under test reached the database", sql)
	return nil, ErrNoDatabase
}

func (tx noDatabaseTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	tx.t.Helper()
	tx.t.Errorf("%q was run: the call under test reached the database", sql)
	return errRow{ErrNoDatabase}
}

// errRow is a row whose Scan fails with err.
type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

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

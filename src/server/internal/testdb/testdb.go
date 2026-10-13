// Package testdb gives tests a connection to a migrated PostgreSQL database.
//
// Tests share one database. They stay independent because each test creates
// its own organisations, and row-level security hides every other tenant.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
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
func New(t *testing.T) *db.AppPool {
	t.Helper()
	// db.OpenApp refuses a database that has not been migrated, since only
	// then can it check the role against the tenant tables' owners.
	migrated(t)
	pool, err := db.OpenApp(context.Background(), env("VEIN_TEST_APP_URL", defaultAppURL))
	if err != nil {
		t.Fatalf("test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Querier is a pool, connection or transaction that runs one query.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Admin returns a pool connected as the schema owner, for tests of migrations.
// Row-level security does not apply to it.
func Admin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	migrated(t)
	return open(t, db.Open, env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
}

// Scratch returns a pool connected as the schema owner to a migrated database
// of the test's own, named vein_scratch_ and 12 hex digits, which is dropped
// when the test ends. A test that changes the schema, even in a transaction
// it rolls back, uses it: on the shared database an ALTER TABLE holds its
// table against every other test binary's reads until the transaction ends,
// for as long as the shared table, which grows with every run, takes to
// rewrite.
func Scratch(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	admin := Admin(t)
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "vein_scratch_" + hex.EncodeToString(suffix)
	// CREATE DATABASE takes no parameters; the name is random hex.
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create scratch database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
	})
	u, err := url.Parse(env("VEIN_TEST_ADMIN_URL", defaultAdminURL))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("a scratch database needs VEIN_TEST_ADMIN_URL as a postgres:// URL")
	}
	u.Path = "/" + name
	// Registered after the drop, so the pool closes before the database is
	// dropped.
	pool := open(t, db.Open, u.String())
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate scratch database: %v", err)
	}
	return pool
}

// InOrg runs fn with db.InOrg and fails the test if it returns an error.
func InOrg(t *testing.T, pool *db.AppPool, orgID string, fn func(pgx.Tx) error) {
	t.Helper()
	if err := db.InOrg(context.Background(), pool, orgID, fn); err != nil {
		t.Fatal(err)
	}
}

var errRolledBack = errors.New("testdb: rolled back by the test")

// InOrgRolledBack runs fn through db.InOrg and then rolls the transaction
// back, so the case leaves nothing behind. It returns fn's error, or nil when
// fn succeeded.
func InOrgRolledBack(t *testing.T, pool *db.AppPool, orgID string, fn func(pgx.Tx) error) error {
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
//
// Like db.InOrg, it refuses an orgID that cannot name an organisation, such
// as "" or the nil UUID (see db.ValidOrgID): it fails the test before it
// begins a transaction, which no organisation would scope.
func BeginInOrg(t *testing.T, pool *db.AppPool, orgID string, iso pgx.TxIsoLevel) pgx.Tx {
	t.Helper()
	if !db.ValidOrgID(orgID) {
		t.Fatalf("BeginInOrg(%q): %v", orgID, db.ErrInvalidOrgID)
	}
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
func NewID(t *testing.T, pool Querier) string {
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

// waitLimit bounds each wait of the helpers below: for a backend to wait for
// a lock, and for a call to return once its context has ended.
var waitLimit = 30 * time.Second

// WaitUntilBlocked returns once backend pid waits for a lock. It fails the
// test if done delivers first, as the call it waits on then took no lock that
// another transaction held, or if pid has not waited within 30 seconds.
//
// Where the transaction that holds the lock is known, use WaitUntilBlockedBy,
// which also proves pid waits for that transaction and not another.
func WaitUntilBlocked(t *testing.T, pool Querier, pid int32, done <-chan error) {
	t.Helper()
	waitUntil(t, pool, done, "a lock",
		"SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1 AND wait_event_type = 'Lock')", pid)
}

// WaitUntilBlockedBy returns once backend pid waits for a lock that backend
// holder holds, as pg_blocking_pids reports. It fails the test if done
// delivers first, as the call it waits on then never waited for holder, or
// if pid has not waited for holder within 30 seconds.
func WaitUntilBlockedBy(t *testing.T, pool Querier, pid, holder int32, done <-chan error) {
	t.Helper()
	waitUntil(t, pool, done, fmt.Sprintf("a lock backend %d holds", holder),
		"SELECT $2::int4 = ANY (pg_blocking_pids($1))", pid, holder)
}

// WaitUntilWaitingOn returns once backend pid cannot go on until backend
// holder ends: holder blocks pid, or blocks a backend that blocks pid, and so
// on, as pg_blocking_pids reports. It fails the test as WaitUntilBlockedBy
// does.
//
// Use it where tests in other packages may queue for a lock on the same
// table between pid and holder: tests share one database, and a schema
// change queued behind holder makes pid wait behind the schema change, so
// holder blocks pid only through it. pid still cannot finish before holder
// ends, which is what a test that then ends holder relies on.
func WaitUntilWaitingOn(t *testing.T, pool Querier, pid, holder int32, done <-chan error) {
	t.Helper()
	waitUntil(t, pool, done, fmt.Sprintf("backend %d, directly or through other backends", holder), `
		WITH RECURSIVE blockers (pid) AS (
		    SELECT unnest(pg_blocking_pids($1::int4))
		    UNION
		    SELECT unnest(pg_blocking_pids(b.pid)) FROM blockers b
		)
		SELECT EXISTS (SELECT 1 FROM blockers WHERE pid = $2::int4)`, pid, holder)
}

// waitUntil polls query, which reports whether a backend waits for what, on
// pool until it reports true. It fails the test if done delivers first, or if
// waitLimit passes; the limit bounds each poll too, so a pool with no free
// connection fails the test instead of hanging it.
func waitUntil(t *testing.T, pool Querier, done <-chan error, what, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	for {
		select {
		case err := <-done:
			t.Fatalf("the call finished (error %v) without waiting for %s", err, what)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(ctx, query, args...).Scan(&waiting); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("the call did not wait for %s within %v (polling: %v)", what, waitLimit, err)
			}
			t.Fatalf("poll whether the call waits for %s: %v", what, err)
		}
		if waiting {
			return
		}
		select {
		case err := <-done:
			t.Fatalf("the call finished (error %v) without waiting for %s", err, what)
		case <-ctx.Done():
			t.Fatalf("the call did not wait for %s within %v", what, waitLimit)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// A ContextEnd is a way the context of a call that waits for a lock ends.
type ContextEnd struct {
	// Name says how the context ends, for a subtest's name.
	Name string
	// Timeout, if not zero, is the deadline the context gets when the call
	// starts, which passes while the call waits. Zero means the context is
	// cancelled once the call waits.
	Timeout time.Duration
	// Err is the context error the call's error must wrap, and Other the
	// other one, which it must not.
	Err, Other error
}

// ContextEnds returns the two ways a waiting call's context ends, in this
// order: it is cancelled once the call waits, and its 2-second deadline
// passes while the call waits.
func ContextEnds() []ContextEnd {
	return []ContextEnd{
		{Name: "cancelled while it waits", Err: context.Canceled, Other: context.DeadlineExceeded},
		{Name: "past its deadline while it waits", Timeout: 2 * time.Second, Err: context.DeadlineExceeded, Other: context.Canceled},
	}
}

// EndContextWhileBlocked runs call in a goroutine with a context that ends as
// end says while call waits for a lock holder holds, and returns call's
// error. tx is the transaction call runs in. When a context ends during a
// statement, pgx closes the connection, so a store's savepoint cannot be
// rolled back; this is the case it sets up.
//
// It fails the test if call does not wait for holder (see
// WaitUntilBlockedBy), if call does not return within 30 seconds of its
// context ending, if tx's connection is still open after call returns, as
// then this is not the case under test, if call's error does not wrap end.Err
// or wraps end.Other, and if it passes a PostgreSQL error on, whose detail may
// repeat a row's values. The caller checks the rest, such as that the error
// reads as none of its package's refusals.
func EndContextWhileBlocked(t *testing.T, pool Querier, holder, tx pgx.Tx, end ContextEnd, call func(ctx context.Context) error) error {
	t.Helper()
	pid, holderPID := BackendPID(t, tx), BackendPID(t, holder)
	ctx, cancel := context.WithCancel(context.Background())
	if end.Timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), end.Timeout)
	}
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	WaitUntilBlockedBy(t, pool, pid, holderPID, done)
	if end.Timeout == 0 {
		cancel()
	}

	var err error
	select {
	case err = <-done:
	case <-time.After(end.Timeout + waitLimit):
		t.Fatalf("the call did not return within %v of its context ending", waitLimit)
	}
	if !tx.Conn().IsClosed() {
		t.Fatalf("error = %v, but the connection is open: a savepoint could still be rolled back, so this is not the case under test", err)
	}
	if !errors.Is(err, end.Err) {
		t.Errorf("error = %v, want it to wrap %v", err, end.Err)
	}
	if errors.Is(err, end.Other) {
		t.Errorf("error = %v wraps %v too", err, end.Other)
	}
	NoDatabaseError(t, err)
	return err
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

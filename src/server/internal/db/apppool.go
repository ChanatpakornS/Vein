package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppPool is a connection pool whose every connection OpenApp's check has
// accepted when the pool opened it: row-level security restricts every role
// its session can act as. InOrg takes only an AppPool, so a tenant
// transaction can never run on the schema owner's pool. It destroys each
// connection released with the session state OpenApp lists: a cursor
// declared WITH HOLD, a temporary relation, type or function, a LISTEN, a
// session-level advisory lock, a statement prepared with SQL PREPARE or under
// any name but the one pgx derives from its text, a role other than the ones
// the connection started with, or app.org_id set for the session; it keeps
// one with other custom settings or ordinary settings, such as search_path,
// set for the session, or with a temporary operator, collation or
// text-search object. Only OpenApp and OpenAppConfig make one; the zero
// AppPool has no pool and must not be used.
//
// It hands out no connection of its own, only transactions and statements,
// so every connection it lends goes back through that check, and no hook of
// the configuration runs on a connection between the check and the next
// caller: OpenAppConfig refuses PrepareConn, BeforeAcquire, ShouldPing and
// a pgxpool.AcquireTracer. A transaction's
// Conn is the connection itself: using it after the transaction ends, when
// the connection may be another caller's, bypasses the check.
type AppPool struct {
	pool *pgxpool.Pool
	// afterConnect and afterRelease are the AfterConnect and AfterRelease
	// hooks of the configuration the pool was opened with, or nil. The pool
	// runs each in its own hook of that name, which adds a check.
	afterConnect func(context.Context, *pgx.Conn) error
	afterRelease func(*pgx.Conn) bool
}

// Begin starts a transaction that no organisation scopes; it sees no tenant
// row. Use InOrg for tenant work.
func (p *AppPool) Begin(ctx context.Context) (pgx.Tx, error) { return p.pool.Begin(ctx) }

// BeginTx is Begin with options.
func (p *AppPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return p.pool.BeginTx(ctx, opts)
}

// Exec runs sql outside any organisation's scope.
func (p *AppPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.pool.Exec(ctx, sql, args...)
}

// Query runs sql outside any organisation's scope.
func (p *AppPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.pool.Query(ctx, sql, args...)
}

// QueryRow runs sql outside any organisation's scope.
func (p *AppPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.pool.QueryRow(ctx, sql, args...)
}

// Ping checks that the database answers.
func (p *AppPool) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// Config returns a copy of the pool's settings, with the AfterConnect and
// AfterRelease hooks of the configuration it was opened with in place of the
// pool's own, which add the checks OpenAppConfig adds to every pool. A pool
// opened with the copy thus runs each check once.
func (p *AppPool) Config() *pgxpool.Config {
	cfg := p.pool.Config()
	cfg.AfterConnect = p.afterConnect
	cfg.AfterRelease = p.afterRelease
	return cfg
}

// Close closes every connection, waiting for those in use to be released.
func (p *AppPool) Close() { p.pool.Close() }

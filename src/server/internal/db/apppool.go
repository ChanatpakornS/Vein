package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppPool is a connection pool that OpenApp has checked: row-level security
// restricts every role its sessions can act as. InOrg takes only an AppPool,
// so a tenant transaction can never run on the schema owner's pool. Only
// OpenApp and OpenAppConfig make one; the zero AppPool has no pool and must
// not be used.
type AppPool struct {
	pool *pgxpool.Pool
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

// Acquire takes a connection from the pool; release it when done.
func (p *AppPool) Acquire(ctx context.Context) (*pgxpool.Conn, error) { return p.pool.Acquire(ctx) }

// Ping checks that the database answers.
func (p *AppPool) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// Config returns a copy of the pool's settings.
func (p *AppPool) Config() *pgxpool.Config { return p.pool.Config() }

// Close closes every connection, waiting for those in use to be released.
func (p *AppPool) Close() { p.pool.Close() }

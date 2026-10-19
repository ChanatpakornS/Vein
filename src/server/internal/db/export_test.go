package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrateFS runs the migrator on the files under migrations/ in fsys instead
// of the embedded migrations, so tests can make a migration fail.
var MigrateFS = migrate

// MigrateLockID is the advisory lock key the migrator holds while it runs.
const MigrateLockID = migrateLockID

// Migrations is the embedded migration files Migrate applies.
var Migrations = migrations

// MigrationsSumFS is MigrationsSum for the files under migrations/ in fsys.
var MigrationsSumFS = migrationsSum

// AppRoleCheck is the statement that selects the roles a session can act as,
// which a test finds among the statements a connection runs.
const AppRoleCheck = appRoleCheck

// SessionState is the statement that checks a released connection, which a
// test finds among the statements a connection runs.
const SessionState = sessionState

// ConnectCheckTimeout bounds the checks the pool runs on a new connection.
const ConnectCheckTimeout = connectCheckTimeout

// ErrStateAtConnect is the error a pool refuses a new connection with when
// the configuration's AfterConnect left session state on it.
var ErrStateAtConnect = errStateAtConnect

// Acquire takes a connection from the pool, for a test that must hold one;
// release it when done. AppPool has no Acquire outside tests: a connection
// taken out of the pool could be hijacked past the pool's release check.
func (p *AppPool) Acquire(ctx context.Context) (*pgxpool.Conn, error) { return p.pool.Acquire(ctx) }

// OpenAppConfigWithoutReleaseCheck is OpenAppConfig without the check that
// destroys a connection released with session state, so that a test can show
// the state would outlive the transaction, and reach InOrg's own defences.
func OpenAppConfigWithoutReleaseCheck(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
	return openAppWithoutReleaseCheck(ctx, cfg.Copy())
}

// OpenAppConfigWithReleaseTimeout is OpenAppConfig with timeout in place of
// the release check's own, so that a test can make the check fail. It
// refuses a timeout that is not positive.
func OpenAppConfigWithReleaseTimeout(ctx context.Context, cfg *pgxpool.Config, timeout time.Duration) (*AppPool, error) {
	return openApp(ctx, cfg.Copy(), timeout)
}
